// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"

	youtrack "github.com/elcait/youtrack-api-client/client"
)

const (
	errCreatingHelpdeskCustomerGroup      = "Error adding helpdesk customer group"
	errReadingHelpdeskCustomerGroup       = "Error reading helpdesk customer group"
	errUpdatingHelpdeskCustomerGroup      = "Error updating helpdesk customer group"
	errDeletingHelpdeskCustomerGroup      = "Error removing helpdesk customer group"
	errMissingHelpdeskCustomerGroupID     = "Missing helpdesk customer group ID"
	errInvalidHelpdeskCustomerGroupConfig = "Invalid helpdesk customer group configuration"

	errHelpdeskCustomerGroupIDRequired      = "Project ID and group ID are required to read the helpdesk customer group"
	errHelpdeskCustomerGroupImportIDInvalid = "Invalid import ID format. Expected: {project_id}/{group_id}"
	errHelpdeskCustomerGroupAddFmt          = "Could not add customer group to helpdesk project " +
		"(the project must be a helpdesk project and the group a customer group): %v"
	errHelpdeskCustomerGroupAutoShareFmt = "Setting auto-share of the customer group failed, so it was removed from the helpdesk project again: %v"
	errHelpdeskCustomerGroupRollbackFmt  = "Setting auto-share of the customer group failed: %v. Removing the group from the helpdesk project " +
		"again failed too, so it is left in the project's customer groups without Terraform tracking it; remove it in YouTrack: %v"

	helpdeskCustomerGroupAttrProjectID = "project_id"
	helpdeskCustomerGroupAttrGroupID   = "group_id"
	helpdeskCustomerGroupAttrAutoShare = "auto_share"
)

func helpdeskCustomerGroupID(projectID, groupID string) string {
	return projectID + "/" + groupID
}

// addToCatalog adds a customer group to the catalog of a helpdesk project and
// sets its auto-share, and returns the detail of an error, or "" on success.
// When setting auto-share fails, the group is removed from the catalog again:
// Create saves no state on error, so a group left there would be untracked.
func (r *helpdeskCustomerGroupResource) addToCatalog(ctx context.Context, projectID, groupID string, autoShare bool) string {
	if err := r.client.AddHelpdeskCustomerGroup(ctx, projectID, groupID); err != nil {
		return fmt.Sprintf(errHelpdeskCustomerGroupAddFmt, err)
	}

	err := r.setAutoShare(ctx, projectID, groupID, autoShare)
	if err == nil {
		return ""
	}

	// Removing the group from the catalog also turns its auto-share off.
	if rollbackErr := r.client.RemoveHelpdeskCustomerGroup(ctx, projectID, groupID); rollbackErr != nil {
		return fmt.Sprintf(errHelpdeskCustomerGroupRollbackFmt, err, rollbackErr)
	}

	return fmt.Sprintf(errHelpdeskCustomerGroupAutoShareFmt, err)
}

// setAutoShare turns auto-share of a customer group of a helpdesk project on or
// off. Both calls are idempotent, so the current setting need not be read first.
func (r *helpdeskCustomerGroupResource) setAutoShare(ctx context.Context, projectID, groupID string, enabled bool) error {
	if enabled {
		return r.client.EnableHelpdeskAutoShare(ctx, projectID, groupID)
	}

	return r.client.DisableHelpdeskAutoShare(ctx, projectID, groupID)
}

// readMembership reports whether a group is in the customer group catalog of a
// helpdesk project, and whether it is auto-shared there.
func (r *helpdeskCustomerGroupResource) readMembership(ctx context.Context, projectID, groupID string) (inCatalog, autoShared bool, err error) {
	catalog, err := r.client.ListHelpdeskCustomerGroups(ctx, projectID)
	if err != nil {
		return false, false, err
	}
	if !containsHelpdeskGroup(catalog, groupID) {
		return false, false, nil
	}

	shared, err := r.client.ListHelpdeskAutoSharedGroups(ctx, projectID)
	if err != nil {
		return false, false, err
	}

	return true, containsHelpdeskGroup(shared, groupID), nil
}

// containsHelpdeskGroup reports whether groups contains the group with the
// given ID, matched by YouTrack ID or by Hub ID (ringId).
func containsHelpdeskGroup(groups []youtrack.HelpdeskGroup, groupID string) bool {
	for _, group := range groups {
		if group.ID == groupID || (group.RingID != "" && group.RingID == groupID) {
			return true
		}
	}

	return false
}
