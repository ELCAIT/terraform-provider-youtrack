package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	helpers "github.com/elcait/terraform-provider-youtrack/internal/helpers"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	youtrack "github.com/elcait/youtrack-api-client/client"
)

const (
	testAdoptLinkTypeName = "Depend"
	testAdoptLinkTypeID   = "80-1"
	testAdoptOutward      = "is required for"
	testAdoptInward       = "depends on"
	testOtherLabel        = "other"
)

func testAdoptDesired() youtrack.IssueLinkType {
	return youtrack.IssueLinkType{
		Name:           testAdoptLinkTypeName,
		SourceToTarget: testAdoptOutward,
		TargetToSource: testAdoptInward,
		Directed:       true,
	}
}

func TestIssueLinkTypeNeedsUpdate(t *testing.T) {
	t.Parallel()

	same := youtrack.IssueLinkType{ID: testAdoptLinkTypeID, Name: testAdoptLinkTypeName, SourceToTarget: testAdoptOutward, TargetToSource: testAdoptInward, Directed: true}

	tests := []struct {
		name   string
		mutate func(*youtrack.IssueLinkType)
		desire func(*youtrack.IssueLinkType)
		want   bool
	}{
		{name: "identical", mutate: func(*youtrack.IssueLinkType) {}, want: false},
		{name: "outward differs", mutate: func(e *youtrack.IssueLinkType) { e.SourceToTarget = testOtherLabel }, want: true},
		{name: "inward differs", mutate: func(e *youtrack.IssueLinkType) { e.TargetToSource = testOtherLabel }, want: true},
		{name: "directed differs", mutate: func(e *youtrack.IssueLinkType) { e.Directed = false }, want: true},
		{name: "aggregation differs", mutate: func(e *youtrack.IssueLinkType) { e.Aggregation = true }, want: true},
		{name: "localized name ignored when not configured", mutate: func(e *youtrack.IssueLinkType) { e.LocalizedName = testOtherLabel }, want: false},
		{
			name:   "localized name differs when configured",
			mutate: func(e *youtrack.IssueLinkType) { e.LocalizedName = testOtherLabel },
			desire: func(d *youtrack.IssueLinkType) { d.LocalizedName = "Abhängig" },
			want:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			existing := same
			tt.mutate(&existing)
			desired := testAdoptDesired()
			if tt.desire != nil {
				tt.desire(&desired)
			}

			helpers.AssertFieldEqual(t, "needsUpdate", issueLinkTypeNeedsUpdate(&existing, desired), tt.want)
		})
	}
}

// linkTypeServer serves a fixed list of link types and records writes.
type linkTypeServer struct {
	failLookup bool
	types      []youtrack.IssueLinkType
	creates    int
	updates    int
	deletes    int
	// lastUpdate is the raw body of the last update, so a test can tell a
	// flag sent as false from one left out.
	lastUpdate map[string]any
}

func (s *linkTypeServer) handler(t *testing.T) http.HandlerFunc {
	t.Helper()

	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if s.failLookup {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/issueLinkTypes":
			if r.URL.Query().Get("$skip") != "0" {
				_, _ = w.Write([]byte("[]"))
				return
			}
			_ = json.NewEncoder(w).Encode(s.types)
		case r.Method == http.MethodGet:
			id := strings.TrimPrefix(r.URL.Path, "/api/issueLinkTypes/")
			for _, lt := range s.types {
				if lt.ID == id {
					_ = json.NewEncoder(w).Encode(lt)
					return
				}
			}
			w.WriteHeader(http.StatusNotFound)
		case r.Method == http.MethodPost && r.URL.Path == "/api/issueLinkTypes":
			s.creates++
			var body youtrack.IssueLinkType
			_ = json.NewDecoder(r.Body).Decode(&body)
			body.ID = "80-new"
			_ = json.NewEncoder(w).Encode(body)
		case r.Method == http.MethodPost:
			s.updates++
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &s.lastUpdate)
			var body youtrack.IssueLinkType
			_ = json.Unmarshal(raw, &body)
			body.ID = strings.TrimPrefix(r.URL.Path, "/api/issueLinkTypes/")
			_ = json.NewEncoder(w).Encode(body)
		case r.Method == http.MethodDelete:
			s.deletes++
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusInternalServerError)
		}
	}
}

func newLinkTypeTestResource(t *testing.T, s *linkTypeServer) *issueLinkTypeResource {
	t.Helper()

	server := httptest.NewServer(s.handler(t))
	t.Cleanup(server.Close)

	client, err := youtrack.NewClient(server.URL, "token")
	if err != nil {
		t.Fatalf("new client: %v", err)
	}

	return &issueLinkTypeResource{client: client}
}

func TestIssueLinkTypeAdoptOrCreate(t *testing.T) {
	t.Parallel()

	existing := youtrack.IssueLinkType{ID: testAdoptLinkTypeID, Name: testAdoptLinkTypeName, SourceToTarget: testAdoptOutward, TargetToSource: testAdoptInward, Directed: true}
	differing := existing
	differing.SourceToTarget = testOtherLabel
	differing.Directed = false

	tests := []struct {
		name        string
		server      *linkTypeServer
		wantID      string
		wantCreates int
		wantUpdates int
	}{
		{name: "adopts unchanged", server: &linkTypeServer{types: []youtrack.IssueLinkType{existing}}, wantID: testAdoptLinkTypeID},
		{name: "adopts and updates differing labels", server: &linkTypeServer{types: []youtrack.IssueLinkType{differing}}, wantID: testAdoptLinkTypeID, wantUpdates: 1},
		{name: "creates when absent", server: &linkTypeServer{types: []youtrack.IssueLinkType{{ID: "80-9", Name: "Relates"}}}, wantID: "80-new", wantCreates: 1},
		{name: "does not adopt a name differing in case", server: &linkTypeServer{types: []youtrack.IssueLinkType{{ID: "80-9", Name: "depend"}}}, wantID: "80-new", wantCreates: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := newLinkTypeTestResource(t, tt.server)

			got, err := r.adoptOrCreate(context.Background(), testAdoptDesired())
			if err != nil {
				t.Fatalf("adoptOrCreate: %v", err)
			}
			helpers.AssertFieldEqual(t, "ID", got.ID, tt.wantID)
			helpers.AssertFieldEqual(t, "creates", tt.server.creates, tt.wantCreates)
			helpers.AssertFieldEqual(t, "updates", tt.server.updates, tt.wantUpdates)
			if tt.wantUpdates == 1 {
				helpers.AssertFieldEqual(t, "SourceToTarget", got.SourceToTarget, testAdoptOutward)
				helpers.AssertFieldEqual(t, "Directed", got.Directed, true)
			}
		})
	}
}

// TestIssueLinkTypeAdoptTurnsFlagsOff checks that adopting a directed link
// type with a configuration that wants it undirected sends directed: false,
// rather than leaving the flag out, which YouTrack would ignore.
func TestIssueLinkTypeAdoptTurnsFlagsOff(t *testing.T) {
	t.Parallel()

	existing := youtrack.IssueLinkType{ID: testAdoptLinkTypeID, Name: testAdoptLinkTypeName, SourceToTarget: testAdoptOutward, TargetToSource: testAdoptInward, Directed: true, Aggregation: true}
	s := &linkTypeServer{types: []youtrack.IssueLinkType{existing}}
	r := newLinkTypeTestResource(t, s)

	desired := testAdoptDesired()
	desired.Directed = false
	if _, err := r.adoptOrCreate(context.Background(), desired); err != nil {
		t.Fatalf("adoptOrCreate: %v", err)
	}

	helpers.AssertFieldEqual(t, "updates", s.updates, 1)
	for _, key := range []string{"directed", "aggregation"} {
		value, ok := s.lastUpdate[key]
		if !ok || value != false {
			t.Errorf("update body %v: %s = %v (present: %t), want false", s.lastUpdate, key, value, ok)
		}
	}
}

func TestIssueLinkTypeResolveImportID(t *testing.T) {
	t.Parallel()

	s := &linkTypeServer{types: []youtrack.IssueLinkType{{ID: testAdoptLinkTypeID, Name: testAdoptLinkTypeName}}}

	tests := []struct {
		name    string
		input   string
		wantID  string
		wantErr bool
	}{
		{name: "by id", input: testAdoptLinkTypeID, wantID: testAdoptLinkTypeID},
		{name: "by name", input: testAdoptLinkTypeName, wantID: testAdoptLinkTypeID},
		{name: "unknown", input: "nothing", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := newLinkTypeTestResource(t, s)

			got, err := r.resolveImportID(context.Background(), tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			helpers.AssertFieldEqual(t, "ID", got, tt.wantID)
		})
	}
}

func TestIssueLinkTypeAdoptOrCreateErrors(t *testing.T) {
	t.Parallel()

	readOnly := youtrack.IssueLinkType{ID: testAdoptLinkTypeID, Name: testAdoptLinkTypeName, SourceToTarget: testOtherLabel, TargetToSource: testAdoptInward, ReadOnly: true}

	tests := []struct {
		name        string
		server      *linkTypeServer
		wantUpdates int
	}{
		{name: "lookup failure is not treated as absent", server: &linkTypeServer{failLookup: true}},
		{name: "read-only link type that differs is refused", server: &linkTypeServer{types: []youtrack.IssueLinkType{readOnly}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := newLinkTypeTestResource(t, tt.server)

			if _, err := r.adoptOrCreate(context.Background(), testAdoptDesired()); err == nil {
				t.Fatal("expected an error")
			}
			helpers.AssertFieldEqual(t, "creates", tt.server.creates, 0)
			helpers.AssertFieldEqual(t, "updates", tt.server.updates, tt.wantUpdates)
		})
	}
}

func TestIssueLinkTypeResolveImportIDLookupFailure(t *testing.T) {
	t.Parallel()

	r := newLinkTypeTestResource(t, &linkTypeServer{failLookup: true})

	if _, err := r.resolveImportID(context.Background(), testAdoptLinkTypeName); err == nil {
		t.Fatal("expected an error")
	}
}

func testAdoptPlan() issueLinkTypeResourceModel {
	return issueLinkTypeResourceModel{
		Name:                    types.StringValue(testAdoptLinkTypeName),
		SourceToTarget:          types.StringValue(testAdoptOutward),
		TargetToSource:          types.StringValue(testAdoptInward),
		Directed:                types.BoolValue(true),
		Aggregation:             types.BoolValue(false),
		AdoptExisting:           types.BoolValue(true),
		LocalizedName:           types.StringUnknown(),
		LocalizedSourceToTarget: types.StringNull(),
		LocalizedTargetToSource: types.StringNull(),
	}
}

func TestIssueLinkTypeAdoptionNotice(t *testing.T) {
	t.Parallel()

	existing := youtrack.IssueLinkType{ID: testAdoptLinkTypeID, Name: testAdoptLinkTypeName, SourceToTarget: testAdoptOutward, TargetToSource: testAdoptInward, Directed: true}
	differing := existing
	differing.SourceToTarget = testOtherLabel
	differing.Directed = false

	unknownName := testAdoptPlan()
	unknownName.Name = types.StringUnknown()

	tests := []struct {
		name         string
		server       *linkTypeServer
		plan         issueLinkTypeResourceModel
		wantFound    bool
		wantContains []string
	}{
		{
			name:         "existing and identical",
			server:       &linkTypeServer{types: []youtrack.IssueLinkType{existing}},
			plan:         testAdoptPlan(),
			wantFound:    true,
			wantContains: []string{testAdoptLinkTypeID, "nothing changes"},
		},
		{
			name:         "existing and different",
			server:       &linkTypeServer{types: []youtrack.IssueLinkType{differing}},
			plan:         testAdoptPlan(),
			wantFound:    true,
			wantContains: []string{testAdoptLinkTypeID, `source_to_target from "other" to "is required for"`, `directed from "false" to "true"`},
		},
		{name: "nothing to adopt", server: &linkTypeServer{types: []youtrack.IssueLinkType{{ID: "80-9", Name: "Relates"}}}, plan: testAdoptPlan()},
		{name: "unknown name is skipped", server: &linkTypeServer{types: []youtrack.IssueLinkType{existing}}, plan: unknownName},
		{name: "lookup failure is skipped", server: &linkTypeServer{failLookup: true}, plan: testAdoptPlan()},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := newLinkTypeTestResource(t, tt.server)

			detail, found := r.adoptionNotice(context.Background(), tt.plan)

			helpers.AssertFieldEqual(t, "found", found, tt.wantFound)
			for _, want := range tt.wantContains {
				if !strings.Contains(detail, want) {
					t.Errorf("detail %q does not contain %q", detail, want)
				}
			}
			helpers.AssertFieldEqual(t, "creates", tt.server.creates, 0)
			helpers.AssertFieldEqual(t, "updates", tt.server.updates, 0)
		})
	}
}

func testLinkTypeModel(adopt bool, mutate func(*issueLinkTypeResourceModel)) issueLinkTypeResourceModel {
	m := issueLinkTypeResourceModel{
		ID:                      types.StringValue(testAdoptLinkTypeID),
		Name:                    types.StringValue(testAdoptLinkTypeName),
		SourceToTarget:          types.StringValue(testAdoptOutward),
		TargetToSource:          types.StringValue(testAdoptInward),
		Directed:                types.BoolValue(true),
		Aggregation:             types.BoolValue(false),
		ReadOnly:                types.BoolValue(false),
		LocalizedName:           types.StringNull(),
		LocalizedSourceToTarget: types.StringNull(),
		LocalizedTargetToSource: types.StringNull(),
		AdoptExisting:           types.BoolValue(adopt),
	}
	if mutate != nil {
		mutate(&m)
	}

	return m
}

func testLinkTypeSchema(t *testing.T, r *issueLinkTypeResource) resource.SchemaResponse {
	t.Helper()

	var resp resource.SchemaResponse
	r.Schema(context.Background(), resource.SchemaRequest{}, &resp)

	return resp
}

func testLinkTypeState(t *testing.T, r *issueLinkTypeResource, m issueLinkTypeResourceModel) tfsdk.State {
	t.Helper()

	schemaResp := testLinkTypeSchema(t, r)
	state := tfsdk.State{Schema: schemaResp.Schema}
	if diags := state.Set(context.Background(), &m); diags.HasError() {
		t.Fatalf("set state: %v", diags)
	}

	return state
}

func testLinkTypePlan(t *testing.T, r *issueLinkTypeResource, m issueLinkTypeResourceModel) tfsdk.Plan {
	t.Helper()

	schemaResp := testLinkTypeSchema(t, r)
	state := testLinkTypeState(t, r, m)

	return tfsdk.Plan{Schema: schemaResp.Schema, Raw: state.Raw}
}

func TestIssueLinkTypeDelete(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		adopt       bool
		wantDeletes int
	}{
		{name: "leaves an adopted link type in YouTrack", adopt: true, wantDeletes: 0},
		{name: "deletes a managed link type", adopt: false, wantDeletes: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := &linkTypeServer{}
			r := newLinkTypeTestResource(t, s)

			resp := resource.DeleteResponse{}
			r.Delete(context.Background(), resource.DeleteRequest{State: testLinkTypeState(t, r, testLinkTypeModel(tt.adopt, nil))}, &resp)

			if resp.Diagnostics.HasError() {
				t.Fatalf("delete: %v", resp.Diagnostics)
			}
			helpers.AssertFieldEqual(t, "deletes", s.deletes, tt.wantDeletes)
		})
	}
}

func TestIssueLinkTypeUpdateWrites(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		plan        issueLinkTypeResourceModel
		state       issueLinkTypeResourceModel
		wantUpdates int
	}{
		{
			name:  "skips the write when only adopt_existing changed",
			state: testLinkTypeModel(false, nil),
			plan:  testLinkTypeModel(true, nil),
		},
		{
			name:        "writes when a stored field changed",
			state:       testLinkTypeModel(false, nil),
			plan:        testLinkTypeModel(true, func(m *issueLinkTypeResourceModel) { m.Directed = types.BoolValue(false) }),
			wantUpdates: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := &linkTypeServer{}
			r := newLinkTypeTestResource(t, s)

			schemaResp := testLinkTypeSchema(t, r)
			resp := resource.UpdateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
			r.Update(context.Background(), resource.UpdateRequest{
				Plan:  testLinkTypePlan(t, r, tt.plan),
				State: testLinkTypeState(t, r, tt.state),
			}, &resp)

			if resp.Diagnostics.HasError() {
				t.Fatalf("update: %v", resp.Diagnostics)
			}
			helpers.AssertFieldEqual(t, "updates", s.updates, tt.wantUpdates)
		})
	}
}

func TestIssueLinkTypeModifyPlanWarnsOnlyWhenAdopting(t *testing.T) {
	t.Parallel()

	existing := youtrack.IssueLinkType{ID: testAdoptLinkTypeID, Name: testAdoptLinkTypeName, SourceToTarget: testOtherLabel, TargetToSource: testAdoptInward}

	tests := []struct {
		name         string
		adopt        bool
		types        []youtrack.IssueLinkType
		wantWarnings int
	}{
		{name: "warns when adopting an existing type", adopt: true, types: []youtrack.IssueLinkType{existing}, wantWarnings: 1},
		{name: "no warning when nothing to adopt", adopt: true, wantWarnings: 0},
		{name: "no warning without adopt_existing", adopt: false, types: []youtrack.IssueLinkType{existing}, wantWarnings: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := newLinkTypeTestResource(t, &linkTypeServer{types: tt.types})
			schemaResp := testLinkTypeSchema(t, r)

			plan := testLinkTypePlan(t, r, testLinkTypeModel(tt.adopt, nil))
			// A create has no prior state: a null object of the same type.
			empty := tfsdk.State{Schema: schemaResp.Schema, Raw: tftypesNullOf(plan)}

			resp := resource.ModifyPlanResponse{Plan: plan}
			r.ModifyPlan(context.Background(), resource.ModifyPlanRequest{Plan: plan, State: empty}, &resp)

			if resp.Diagnostics.HasError() {
				t.Fatalf("modify plan: %v", resp.Diagnostics)
			}
			helpers.AssertFieldEqual(t, "warnings", resp.Diagnostics.WarningsCount(), tt.wantWarnings)
		})
	}
}

func tftypesNullOf(plan tfsdk.Plan) tftypes.Value {
	return tftypes.NewValue(plan.Raw.Type(), nil)
}
