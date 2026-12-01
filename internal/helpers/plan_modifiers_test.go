package helpers

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func TestPreserveStateWhenUnconfiguredBool(t *testing.T) {
	t.Parallel()

	existingResource := tfsdk.State{Raw: tftypes.NewValue(tftypes.Object{}, map[string]tftypes.Value{})}
	newResource := tfsdk.State{Raw: tftypes.NewValue(tftypes.Object{}, nil)}

	tests := []struct {
		name   string
		state  tfsdk.State
		config types.Bool
		prior  types.Bool
		want   types.Bool
	}{
		{name: "create keeps the default", state: newResource, config: types.BoolNull(), prior: types.BoolNull(), want: types.BoolValue(false)},
		{name: "unset keeps the prior value", state: existingResource, config: types.BoolNull(), prior: types.BoolValue(true), want: types.BoolValue(true)},
		{name: "configured value wins", state: existingResource, config: types.BoolValue(false), prior: types.BoolValue(true), want: types.BoolValue(false)},
		{name: "new nested element keeps the default", state: existingResource, config: types.BoolNull(), prior: types.BoolNull(), want: types.BoolValue(false)},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			req := planmodifier.BoolRequest{State: tc.state, ConfigValue: tc.config, StateValue: tc.prior, PlanValue: types.BoolValue(false)}
			resp := &planmodifier.BoolResponse{PlanValue: req.PlanValue}
			PreserveStateWhenUnconfiguredBool.PlanModifyBool(context.Background(), req, resp)

			AssertFieldEqual(t, "PlanValue", resp.PlanValue, tc.want)
		})
	}
}

func TestFixedAfterCreateBool(t *testing.T) {
	t.Parallel()

	existingResource := tfsdk.State{Raw: tftypes.NewValue(tftypes.Object{}, map[string]tftypes.Value{})}
	newResource := tfsdk.State{Raw: tftypes.NewValue(tftypes.Object{}, nil)}

	tests := []struct {
		name    string
		state   tfsdk.State
		prior   types.Bool
		plan    types.Bool
		wantErr bool
	}{
		{name: "create accepts true", state: newResource, prior: types.BoolNull(), plan: types.BoolValue(true)},
		{name: "unchanged", state: existingResource, prior: types.BoolValue(true), plan: types.BoolValue(true)},
		{name: "changed to true", state: existingResource, prior: types.BoolValue(false), plan: types.BoolValue(true), wantErr: true},
		{name: "changed to false", state: existingResource, prior: types.BoolValue(true), plan: types.BoolValue(false), wantErr: true},
		{name: "state from before the attribute existed", state: existingResource, prior: types.BoolNull(), plan: types.BoolValue(true)},
		{name: "unknown plan", state: existingResource, prior: types.BoolValue(false), plan: types.BoolUnknown()},
	}

	modifier := FixedAfterCreateBool("summary", "detail")
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			req := planmodifier.BoolRequest{State: tc.state, StateValue: tc.prior, PlanValue: tc.plan}
			resp := &planmodifier.BoolResponse{PlanValue: req.PlanValue}
			modifier.PlanModifyBool(context.Background(), req, resp)

			AssertFieldEqual(t, "has error", resp.Diagnostics.HasError(), tc.wantErr)
			AssertFieldEqual(t, "PlanValue", resp.PlanValue, tc.plan)
		})
	}
}

func TestRequiresReplaceBool(t *testing.T) {
	t.Parallel()

	existing := tftypes.NewValue(tftypes.Object{}, map[string]tftypes.Value{})
	absent := tftypes.NewValue(tftypes.Object{}, nil)

	tests := []struct {
		name        string
		state       tftypes.Value
		plan        tftypes.Value
		prior       types.Bool
		planned     types.Bool
		wantPlan    types.Bool
		wantReplace bool
	}{
		{name: "create", state: absent, plan: existing, prior: types.BoolNull(), planned: types.BoolValue(true), wantPlan: types.BoolValue(true)},
		{name: "destroy", state: existing, plan: absent, prior: types.BoolValue(true), planned: types.BoolNull(), wantPlan: types.BoolNull()},
		{name: "unchanged", state: existing, plan: existing, prior: types.BoolValue(false), planned: types.BoolValue(false), wantPlan: types.BoolValue(false)},
		{name: "changed", state: existing, plan: existing, prior: types.BoolValue(false), planned: types.BoolValue(true), wantPlan: types.BoolValue(true), wantReplace: true},
		{name: "unknown plan", state: existing, plan: existing, prior: types.BoolValue(false), planned: types.BoolUnknown(), wantPlan: types.BoolUnknown()},
		// A state from before the attribute existed, planned against its Default.
		{name: "state without the attribute", state: existing, plan: existing, prior: types.BoolNull(), planned: types.BoolValue(false), wantPlan: types.BoolUnknown()},
		{name: "state without the attribute, set in config", state: existing, plan: existing, prior: types.BoolNull(), planned: types.BoolValue(true), wantPlan: types.BoolUnknown()},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			req := planmodifier.BoolRequest{
				State:      tfsdk.State{Raw: tc.state},
				Plan:       tfsdk.Plan{Raw: tc.plan},
				StateValue: tc.prior,
				PlanValue:  tc.planned,
			}
			resp := &planmodifier.BoolResponse{PlanValue: req.PlanValue}
			RequiresReplaceBool.PlanModifyBool(context.Background(), req, resp)

			AssertFieldEqual(t, "PlanValue", resp.PlanValue, tc.wantPlan)
			AssertFieldEqual(t, "RequiresReplace", resp.RequiresReplace, tc.wantReplace)
		})
	}
}
