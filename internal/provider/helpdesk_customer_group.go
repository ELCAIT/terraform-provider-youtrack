// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"

	helpers "github.com/elcait/terraform-provider-youtrack/internal/helpers"

	youtrack "github.com/elcait/youtrack-api-client/client"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                   = &helpdeskCustomerGroupResource{}
	_ resource.ResourceWithConfigure      = &helpdeskCustomerGroupResource{}
	_ resource.ResourceWithImportState    = &helpdeskCustomerGroupResource{}
	_ resource.ResourceWithValidateConfig = &helpdeskCustomerGroupResource{}
)

// NewHelpdeskCustomerGroupResource is a helper function to simplify the provider implementation.
func NewHelpdeskCustomerGroupResource() resource.Resource {
	return &helpdeskCustomerGroupResource{}
}

type helpdeskCustomerGroupResource struct {
	client *youtrack.Client
}

type helpdeskCustomerGroupResourceModel struct {
	ID        types.String `tfsdk:"id"`
	ProjectID types.String `tfsdk:"project_id"`
	GroupID   types.String `tfsdk:"group_id"`
	AutoShare types.Bool   `tfsdk:"auto_share"`
}

func (r *helpdeskCustomerGroupResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_helpdesk_customer_group"
}

func (r *helpdeskCustomerGroupResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "YouTrack helpdesk customer group resource (YouTrack 2026.2 or later). Adds a customer group " +
			"(a `youtrack_nested_group` with `is_customer_group = true`) to the customer group catalog of a helpdesk project, " +
			"so that tickets of the project can be shared with the group, and optionally turns auto-share on, so that new " +
			"tickets of a member are shared with the whole group. Members of the group see the tickets shared with it and " +
			"can comment on them; they are not notified. " +
			"This uses the endpoints of YouTrack's administration UI, which are not part of the documented REST API.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Identifier of the resource, `{project_id}/{group_id}`.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			helpdeskCustomerGroupAttrProjectID: schema.StringAttribute{
				Required:    true,
				Description: "The entity ID (for example `0-1`) or the short name of the helpdesk project.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			helpdeskCustomerGroupAttrGroupID: schema.StringAttribute{
				Required:    true,
				Description: "The ID of the customer group (for example `youtrack_nested_group.client_a.id`). Only customer groups can be added.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			helpdeskCustomerGroupAttrAutoShare: schema.BoolAttribute{
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(false),
				Description: "Whether new tickets of a member of the group are shared with the whole group automatically. " +
					"Defaults to `false`; a change made outside of Terraform is reverted on the next apply.",
			},
		},
	}
}

func (r *helpdeskCustomerGroupResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if client, ok := helpers.GetClientFromConfigure(req, resp); ok {
		r.client = client
	}
}

func (r *helpdeskCustomerGroupResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan helpdeskCustomerGroupResourceModel
	if !helpers.GetPlanAndCheckError(ctx, req, resp, &plan) {
		return
	}

	projectID, groupID := plan.ProjectID.ValueString(), plan.GroupID.ValueString()
	if err := r.client.AddHelpdeskCustomerGroup(ctx, projectID, groupID); err != nil {
		resp.Diagnostics.AddError(errCreatingHelpdeskCustomerGroup, fmt.Sprintf(errHelpdeskCustomerGroupAddFmt, err))
		return
	}

	if err := r.setAutoShare(ctx, projectID, groupID, plan.AutoShare.ValueBool()); err != nil {
		resp.Diagnostics.AddError(errCreatingHelpdeskCustomerGroup, fmt.Sprintf(errHelpdeskCustomerGroupAutoShareFmt, err))
		return
	}

	plan.ID = types.StringValue(helpdeskCustomerGroupID(projectID, groupID))
	helpers.SetStateAndCheckError(ctx, resp, &plan)
}

func (r *helpdeskCustomerGroupResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state helpdeskCustomerGroupResourceModel
	if !helpers.GetStateAndCheckError(ctx, req, resp, &state) {
		return
	}

	if !helpers.ValidateResourceID(state.ProjectID, &resp.Diagnostics, errMissingHelpdeskCustomerGroupID, errHelpdeskCustomerGroupIDRequired) ||
		!helpers.ValidateResourceID(state.GroupID, &resp.Diagnostics, errMissingHelpdeskCustomerGroupID, errHelpdeskCustomerGroupIDRequired) {
		return
	}

	inCatalog, autoShared, err := r.readMembership(ctx, state.ProjectID.ValueString(), state.GroupID.ValueString())
	if err != nil {
		if youtrack.IsNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError(errReadingHelpdeskCustomerGroup, fmt.Sprintf("Could not read helpdesk customer group: %v", err))
		return
	}

	if !inCatalog {
		resp.State.RemoveResource(ctx)
		return
	}

	state.ID = types.StringValue(helpdeskCustomerGroupID(state.ProjectID.ValueString(), state.GroupID.ValueString()))
	state.AutoShare = types.BoolValue(autoShared)
	helpers.SetStateAndCheckError(ctx, resp, &state)
}

func (r *helpdeskCustomerGroupResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan helpdeskCustomerGroupResourceModel
	if !helpers.GetPlanAndCheckErrorUpdate(ctx, req, resp, &plan) {
		return
	}

	// project_id and group_id force a replacement, so only auto_share can change here.
	if err := r.setAutoShare(ctx, plan.ProjectID.ValueString(), plan.GroupID.ValueString(), plan.AutoShare.ValueBool()); err != nil {
		resp.Diagnostics.AddError(errUpdatingHelpdeskCustomerGroup, fmt.Sprintf(helpers.ErrCouldNotUpdateFmt, "helpdesk customer group", err))
		return
	}

	helpers.SetStateAndCheckError(ctx, resp, &plan)
}

func (r *helpdeskCustomerGroupResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state helpdeskCustomerGroupResourceModel
	if !helpers.GetStateAndCheckErrorDelete(ctx, req, resp, &state) {
		return
	}

	if !helpers.HasResourceID(state.ProjectID) || !helpers.HasResourceID(state.GroupID) {
		return
	}

	// Removing the group from the catalog also turns its auto-share off.
	err := r.client.RemoveHelpdeskCustomerGroup(ctx, state.ProjectID.ValueString(), state.GroupID.ValueString())
	if err != nil && !youtrack.IsNotFoundError(err) {
		resp.Diagnostics.AddError(errDeletingHelpdeskCustomerGroup, fmt.Sprintf("Could not remove customer group from helpdesk project: %v", err))
	}
}

// ValidateConfig rejects a blank project_id or group_id before any API call is made.
func (r *helpdeskCustomerGroupResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config helpdeskCustomerGroupResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	helpers.ValidateNotBlank(map[string]types.String{
		helpdeskCustomerGroupAttrProjectID: config.ProjectID,
		helpdeskCustomerGroupAttrGroupID:   config.GroupID,
	}, errInvalidHelpdeskCustomerGroupConfig, &resp.Diagnostics)
}

func (r *helpdeskCustomerGroupResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	projectID, groupID, ok := helpers.SplitImportID(req.ID)
	if !ok {
		resp.Diagnostics.AddError(errInvalidHelpdeskCustomerGroupConfig, errHelpdeskCustomerGroupImportIDInvalid)
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(helpdeskCustomerGroupAttrProjectID), projectID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(helpdeskCustomerGroupAttrGroupID), groupID)...)
}
