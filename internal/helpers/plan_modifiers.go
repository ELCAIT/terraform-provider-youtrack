package helpers

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// PreserveStateWhenUnconfiguredDescription is the description shared by every
// preserve-state-when-unconfigured plan modifier below.
const PreserveStateWhenUnconfiguredDescription = "Once set, preserves the prior state value when this attribute is left unset in " +
	"configuration, instead of resetting it to the default on every apply."

// PreserveStateWhenUnconfiguredBool is a planmodifier.Bool for an Optional+Computed+Default bool
// attribute. It keeps the prior state value when the attribute is left unset in configuration,
// instead of resending the schema Default on every apply. Without this, an unrelated apply
// silently reverts a value that was changed out-of-band (e.g. directly in Hub or the YouTrack UI),
// because the framework resolves Default from the raw config value alone, before any plan modifier
// runs, regardless of what is already in state.
var PreserveStateWhenUnconfiguredBool planmodifier.Bool = preserveStateWhenUnconfiguredBoolModifier{}

type preserveStateWhenUnconfiguredBoolModifier struct{}

func (m preserveStateWhenUnconfiguredBoolModifier) Description(_ context.Context) string {
	return PreserveStateWhenUnconfiguredDescription
}

func (m preserveStateWhenUnconfiguredBoolModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m preserveStateWhenUnconfiguredBoolModifier) PlanModifyBool(_ context.Context, req planmodifier.BoolRequest, resp *planmodifier.BoolResponse) {
	if req.State.Raw.IsNull() {
		// Resource creation: let the schema Default apply.
		return
	}

	// A null state value has nothing to preserve: the attribute belongs to a
	// nested object that is new in this plan, such as a value added to a
	// bundle's list, so the schema Default must stand.
	if req.ConfigValue.IsNull() && !req.StateValue.IsNull() {
		resp.PlanValue = req.StateValue
	}
}

// PreserveStateWhenUnconfiguredString is the string counterpart of
// PreserveStateWhenUnconfiguredBool, for Optional+Computed+Default string attributes.
var PreserveStateWhenUnconfiguredString planmodifier.String = preserveStateWhenUnconfiguredStringModifier{}

type preserveStateWhenUnconfiguredStringModifier struct{}

func (m preserveStateWhenUnconfiguredStringModifier) Description(_ context.Context) string {
	return PreserveStateWhenUnconfiguredDescription
}

func (m preserveStateWhenUnconfiguredStringModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m preserveStateWhenUnconfiguredStringModifier) PlanModifyString(_ context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.State.Raw.IsNull() {
		// Resource creation: let the schema Default apply.
		return
	}

	// A null state value has nothing to preserve: the attribute belongs to a
	// nested object that is new in this plan, such as a value added to a
	// bundle's list, so the schema Default must stand.
	if req.ConfigValue.IsNull() && !req.StateValue.IsNull() {
		resp.PlanValue = req.StateValue
	}
}

// PreserveStateWhenUnconfiguredInt64 is the int64 counterpart of
// PreserveStateWhenUnconfiguredBool, for Optional+Computed+Default int64 attributes.
var PreserveStateWhenUnconfiguredInt64 planmodifier.Int64 = preserveStateWhenUnconfiguredInt64Modifier{}

type preserveStateWhenUnconfiguredInt64Modifier struct{}

func (m preserveStateWhenUnconfiguredInt64Modifier) Description(_ context.Context) string {
	return PreserveStateWhenUnconfiguredDescription
}

func (m preserveStateWhenUnconfiguredInt64Modifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m preserveStateWhenUnconfiguredInt64Modifier) PlanModifyInt64(_ context.Context, req planmodifier.Int64Request, resp *planmodifier.Int64Response) {
	if req.State.Raw.IsNull() {
		// Resource creation: let the schema Default apply.
		return
	}

	// A null state value has nothing to preserve: the attribute belongs to a
	// nested object that is new in this plan, such as a value added to a
	// bundle's list, so the schema Default must stand.
	if req.ConfigValue.IsNull() && !req.StateValue.IsNull() {
		resp.PlanValue = req.StateValue
	}
}

// FixedAfterCreateBool returns a planmodifier.Bool for an attribute YouTrack
// only accepts when the resource is created and that cannot be changed later,
// where a replacement would destroy data (a project and its issues). Instead
// of planning that replacement, a change fails the plan with an attribute
// error whose detail is given. Use it on an Optional+Computed+Default
// attribute that the API cannot change out of band.
//
// The error also blocks `terraform apply -replace`, whose first plan still
// carries the prior state, so the detail should explain how to recreate the
// resource deliberately (destroy it first).
func FixedAfterCreateBool(summary, detail string) planmodifier.Bool {
	return fixedAfterCreateBoolModifier{summary: summary, detail: detail}
}

type fixedAfterCreateBoolModifier struct {
	summary string
	detail  string
}

func (m fixedAfterCreateBoolModifier) Description(_ context.Context) string {
	return "Fails the plan when the value changes after the resource is created."
}

func (m fixedAfterCreateBoolModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m fixedAfterCreateBoolModifier) PlanModifyBool(_ context.Context, req planmodifier.BoolRequest, resp *planmodifier.BoolResponse) {
	if req.State.Raw.IsNull() {
		// Resource creation, or the second plan of a replacement forced by
		// another attribute: any value is accepted.
		return
	}

	// A null prior value comes from a state written before the attribute
	// existed; an unknown plan value is only known at apply time.
	if req.StateValue.IsNull() || req.StateValue.IsUnknown() || req.PlanValue.IsUnknown() {
		return
	}

	if !req.PlanValue.Equal(req.StateValue) {
		resp.Diagnostics.AddAttributeError(req.Path, m.summary, m.detail)
	}
}

// RequiresReplaceBool is boolplanmodifier.RequiresReplace for an attribute
// added in a later provider version. A state written before the attribute
// existed holds null for it; boolplanmodifier.RequiresReplace would plan a
// replacement of every such resource when it is compared with the schema
// Default, as on an apply with -refresh=false right after an upgrade. Instead,
// the value is left to the apply (unknown), which reads it from the API, and
// no replacement is planned. Any other change requires a replacement.
var RequiresReplaceBool planmodifier.Bool = requiresReplaceBoolModifier{}

type requiresReplaceBoolModifier struct{}

func (m requiresReplaceBoolModifier) Description(_ context.Context) string {
	return "Changing this value replaces the resource, except to fill it in on a state written before it existed."
}

func (m requiresReplaceBoolModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m requiresReplaceBoolModifier) PlanModifyBool(_ context.Context, req planmodifier.BoolRequest, resp *planmodifier.BoolResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		// Create, or destroy: nothing to replace.
		return
	}

	if req.StateValue.IsNull() {
		resp.PlanValue = types.BoolUnknown()
		return
	}

	if req.PlanValue.IsUnknown() || req.PlanValue.Equal(req.StateValue) {
		return
	}

	resp.RequiresReplace = true
}
