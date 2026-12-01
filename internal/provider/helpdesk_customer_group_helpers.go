// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"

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
	errHelpdeskCustomerGroupAutoShareFmt = "Customer group was added to the helpdesk project, but setting auto-share failed: %v"

	helpdeskCustomerGroupAttrProjectID = "project_id"
	helpdeskCustomerGroupAttrGroupID   = "group_id"
	helpdeskCustomerGroupAttrAutoShare = "auto_share"
)

func helpdeskCustomerGroupID(projectID, groupID string) string {
	return projectID + "/" + groupID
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
