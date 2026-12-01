// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	youtrack "github.com/elcait/youtrack-api-client/client"

	"github.com/hashicorp/terraform-plugin-framework/diag"
)

const (
	warnTemplateBundleNotDeleted    = "Template bundle not deleted"
	warnTemplateBundleNotDeletedFmt = "The field was attached with the new bundle, but the bundle %q that the project template " +
		"had attached could not be deleted and is left unused: %v"
)

// previousAttachment returns the attachment of the field to the project that
// exists before Terraform attaches it, as made by a project template, or nil
// when the field is not attached yet.
func (r *projectCustomFieldResource) previousAttachment(ctx context.Context, projectID, fieldName string) (*youtrack.ProjectCustomField, error) {
	attached, err := r.client.GetProjectCustomFieldByName(ctx, projectID, fieldName)
	if youtrack.IsNotFound(err) {
		return nil, nil
	}

	return attached, err
}

// replacedTemplateBundle returns the bundle that a template attachment used
// before it was moved to another bundle, when that bundle belongs to the
// project's template: an enum, state or owned bundle whose name starts with
// the project's name, as YouTrack names the bundles a template creates
// ("Support priorities", "Support: Subsystem"). It returns nil otherwise, and
// for a bundle shared with other projects such as "Priorities".
func replacedTemplateBundle(previous, current *youtrack.ProjectCustomField, projectName string) *youtrack.BundleRef {
	if previous == nil || previous.Bundle == nil || current == nil || current.Bundle == nil || projectName == "" {
		return nil
	}

	old := previous.Bundle
	if old.ID == "" || old.ID == current.Bundle.ID || !strings.HasPrefix(old.Name, projectName) {
		return nil
	}

	switch old.Type {
	case bundleTypeEnum, bundleTypeState, bundleTypeOwned:
		return old
	default:
		return nil
	}
}

// deleteReplacedTemplateBundle deletes the template bundle a field was moved
// away from. Once unused, YouTrack keeps it even when the project is deleted.
// YouTrack refuses to delete a bundle that is still used anywhere (400), which
// is left alone; any other failure is a warning, since the field itself was
// attached.
func (r *projectCustomFieldResource) deleteReplacedTemplateBundle(
	ctx context.Context,
	projectID string,
	previous, current *youtrack.ProjectCustomField,
	diagnostics *diag.Diagnostics,
) {
	if previous == nil || previous.Bundle == nil || current == nil || current.Bundle == nil || previous.Bundle.ID == current.Bundle.ID {
		return
	}

	project, err := r.client.GetProject(ctx, projectID)
	if err != nil {
		diagnostics.AddWarning(warnTemplateBundleNotDeleted, fmt.Sprintf(warnTemplateBundleNotDeletedFmt, previous.Bundle.Name, err))
		return
	}

	bundle := replacedTemplateBundle(previous, current, project.Name)
	if bundle == nil {
		return
	}

	if err := r.deleteBundle(ctx, bundle); err != nil && !youtrack.IsNotFoundError(err) && !isBundleInUseError(err) {
		diagnostics.AddWarning(warnTemplateBundleNotDeleted, fmt.Sprintf(warnTemplateBundleNotDeletedFmt, bundle.Name, err))
	}
}

func (r *projectCustomFieldResource) deleteBundle(ctx context.Context, bundle *youtrack.BundleRef) error {
	switch bundle.Type {
	case bundleTypeEnum:
		return r.client.DeleteEnumBundle(ctx, bundle.ID)
	case bundleTypeState:
		return r.client.DeleteStateBundle(ctx, bundle.ID)
	default:
		return r.client.DeleteOwnedBundle(ctx, bundle.ID)
	}
}

// isBundleInUseError reports whether YouTrack refused to delete a bundle
// because it is still used ("This bundle has usages you are not allowed to
// delete it", 400).
func isBundleInUseError(err error) bool {
	var httpErr *youtrack.HTTPError
	return errors.As(err, &httpErr) && httpErr.StatusCode == http.StatusBadRequest
}
