// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	youtrack "github.com/elcait/youtrack-api-client/client"
)

const (
	issueLinkTypeDescription = "YouTrack issue link type resource. This resource manages issue link types."

	errReadOnlyIssueLinkTypeFmt = "issue link type %q is read-only in YouTrack and differs from the configuration, so it cannot be adopted; make the configuration match it"
	errLookUpIssueLinkTypeFmt   = "could not look up issue link type %q: %w"

	adoptExistingDescription = "Take over the issue link type with the same `name` if one already exists, instead of failing " +
		"to create it. Its outward name, inward name, `directed` and `aggregation` are then updated to this configuration " +
		"if they differ, so the configuration must match the existing values exactly if they must not change. If no link " +
		"type has that name, it is created. The name is matched exactly, including case. " +
		"When `true`, destroying the resource only removes it from the state and leaves the link type in YouTrack, " +
		"because issues may be linked with it; this also applies to a link type this resource created. " +
		"YouTrack keeps link type names unique regardless of case, so a name that differs only in case from an existing " +
		"link type is not adopted and the create fails: use the name exactly as it exists. " +
		"The plan shows a create either way; when a link type will be adopted, it adds a warning that names it and lists " +
		"the values that will change. Only used on create and destroy. Defaults to `false`."
)

// adoptOrCreate returns the issue link type named like desired: an existing
// one, updated to desired when its labels or flags differ, or a new one when
// there is none.
//
// A missing link type is recognised with youtrack.IsNotFound, which also
// matches the not-found error of GetIssueLinkTypeByName (not only an HTTP 404).
func (r *issueLinkTypeResource) adoptOrCreate(ctx context.Context, desired youtrack.IssueLinkType) (*youtrack.IssueLinkType, error) {
	existing, err := r.client.GetIssueLinkTypeByName(ctx, desired.Name)
	if err != nil {
		if youtrack.IsNotFound(err) {
			return r.client.CreateIssueLinkType(ctx, desired)
		}
		return nil, fmt.Errorf(errLookUpIssueLinkTypeFmt, desired.Name, err)
	}

	if !issueLinkTypeNeedsUpdate(existing, desired) {
		return existing, nil
	}

	if existing.ReadOnly {
		return nil, fmt.Errorf(errReadOnlyIssueLinkTypeFmt, desired.Name)
	}

	updated, err := r.client.ReplaceIssueLinkType(ctx, existing.ID, desired)
	if err != nil {
		return nil, fmt.Errorf("could not update adopted issue link type %q: %w", desired.Name, err)
	}

	return updated, nil
}

// issueLinkTypeNeedsUpdate reports whether the existing link type differs from
// desired in a field the resource manages. Localized names are only compared
// when the configuration sets them.
func issueLinkTypeNeedsUpdate(existing *youtrack.IssueLinkType, desired youtrack.IssueLinkType) bool {
	if existing.SourceToTarget != desired.SourceToTarget ||
		existing.TargetToSource != desired.TargetToSource ||
		existing.Directed != desired.Directed ||
		existing.Aggregation != desired.Aggregation {
		return true
	}

	return differsWhenSet(existing.LocalizedName, desired.LocalizedName) ||
		differsWhenSet(existing.LocalizedSourceToTarget, desired.LocalizedSourceToTarget) ||
		differsWhenSet(existing.LocalizedTargetToSource, desired.LocalizedTargetToSource)
}

func differsWhenSet(existing, desired string) bool {
	return desired != "" && existing != desired
}

// resolveImportID turns an import ID into an issue link type ID. It accepts
// an ID or, when no link type has that ID, a name.
func (r *issueLinkTypeResource) resolveImportID(ctx context.Context, id string) (string, error) {
	byID, err := r.client.GetIssueLinkTypeByID(ctx, id)
	if err == nil {
		return byID.ID, nil
	}
	if !youtrack.IsNotFound(err) {
		return "", fmt.Errorf("could not read issue link type %q: %w", id, err)
	}

	byName, err := r.client.GetIssueLinkTypeByName(ctx, id)
	if err != nil {
		if youtrack.IsNotFound(err) {
			return "", fmt.Errorf("no issue link type with ID or name %q", id)
		}
		return "", fmt.Errorf(errLookUpIssueLinkTypeFmt, id, err)
	}

	return byName.ID, nil
}

// onlyAdoptExistingChanged reports whether the update changes nothing that is
// stored in YouTrack, which is the case when only adopt_existing differs, for
// instance after an import. Read errors are added to diags.
func (r *issueLinkTypeResource) onlyAdoptExistingChanged(ctx context.Context, req resource.UpdateRequest, planned youtrack.IssueLinkType, diags *diag.Diagnostics) bool {
	var state issueLinkTypeResourceModel
	diags.Append(req.State.Get(ctx, &state)...)
	if diags.HasError() {
		return false
	}

	return state.toAPIModel() == planned
}

// adoptionNotice looks up the link type that creating the resource would take
// over. found is false when there is nothing to adopt, when the configuration
// is not known yet, or when the lookup fails: the notice is informational and
// must never get in the way of the plan.
func (r *issueLinkTypeResource) adoptionNotice(ctx context.Context, plan issueLinkTypeResourceModel) (detail string, found bool) {
	if plan.Name.IsUnknown() || plan.SourceToTarget.IsUnknown() || plan.TargetToSource.IsUnknown() {
		return "", false
	}

	desired := plan.toAPIModel()
	existing, err := r.client.GetIssueLinkTypeByName(ctx, desired.Name)
	if err != nil {
		if !youtrack.IsNotFound(err) {
			tflog.Debug(ctx, "Could not look up the issue link type to adopt while planning", map[string]any{"name": desired.Name, "error": err.Error()})
		}
		return "", false
	}

	return adoptionDetail(existing, desired), true
}

// adoptionDetail describes what adopting existing means: the link type that
// is taken over and each value that apply will change.
func adoptionDetail(existing *youtrack.IssueLinkType, desired youtrack.IssueLinkType) string {
	detail := fmt.Sprintf("An issue link type named %q already exists (ID %s). Applying takes it over instead of creating it, and destroying this resource will leave it in YouTrack.", existing.Name, existing.ID)

	changes := issueLinkTypeChanges(existing, desired)
	if len(changes) == 0 {
		return detail + " Its values already match the configuration, so nothing changes in YouTrack."
	}

	return detail + " Applying also updates it to the configuration: " + strings.Join(changes, "; ") + "."
}

func issueLinkTypeChanges(existing *youtrack.IssueLinkType, desired youtrack.IssueLinkType) []string {
	var changes []string
	add := func(attribute, from, to string) {
		if from != to {
			changes = append(changes, fmt.Sprintf("%s from %q to %q", attribute, from, to))
		}
	}

	add("source_to_target", existing.SourceToTarget, desired.SourceToTarget)
	add("target_to_source", existing.TargetToSource, desired.TargetToSource)
	add("directed", strconv.FormatBool(existing.Directed), strconv.FormatBool(desired.Directed))
	add("aggregation", strconv.FormatBool(existing.Aggregation), strconv.FormatBool(desired.Aggregation))
	if desired.LocalizedName != "" {
		add("localized_name", existing.LocalizedName, desired.LocalizedName)
	}
	if desired.LocalizedSourceToTarget != "" {
		add("localized_source_to_target", existing.LocalizedSourceToTarget, desired.LocalizedSourceToTarget)
	}
	if desired.LocalizedTargetToSource != "" {
		add("localized_target_to_source", existing.LocalizedTargetToSource, desired.LocalizedTargetToSource)
	}

	return changes
}
