// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	helpers "github.com/elcait/terraform-provider-youtrack/internal/helpers"

	youtrack "github.com/elcait/youtrack-api-client/client"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	testProjectRoleAssignmentId = "145-1"
	testProjectId               = "0-1"
	testGroupName               = "developers"
)

func projectScopedAssignment(holder youtrack.Holder) *youtrack.AssignedRole {
	return &youtrack.AssignedRole{
		Id:     testProjectRoleAssignmentId,
		Role:   youtrack.Role{Id: testRoleId, Name: testRoleName},
		Scope:  youtrack.Scope{Type: projectScopeType, Project: &youtrack.Project{ID: testProjectId}},
		Holder: holder,
	}
}

func TestMapAPIToProjectModel(t *testing.T) {
	userHolder := youtrack.Holder{Id: testHolderId, Login: testHolderLogin, Name: testHolderName, Type: assignedRoleHolderTypeUser}
	userWithoutLogin := youtrack.Holder{Id: testHolderId, Name: testHolderName, Type: assignedRoleHolderTypeUser}
	groupHolder := youtrack.Holder{Id: testHolderId, Name: testGroupName, Type: assignedRoleHolderTypeGroup}

	tests := []struct {
		name      string
		holder    youtrack.Holder
		current   types.String
		wantLogin string
		wantType  string
	}{
		{
			name:      "user holder takes the login the API reports",
			holder:    userHolder,
			current:   types.StringNull(),
			wantLogin: testHolderLogin,
			wantType:  holderTypeUser,
		},
		{
			name:      "user holder keeps the configured login when it only differs in case",
			holder:    userHolder,
			current:   types.StringValue("John.Doe"),
			wantLogin: "John.Doe",
			wantType:  holderTypeUser,
		},
		{
			name:      "user holder takes the API login when it differs from the configured one",
			holder:    userHolder,
			current:   types.StringValue("jane.doe"),
			wantLogin: testHolderLogin,
			wantType:  holderTypeUser,
		},
		{
			name:      "user holder without a login falls back to an empty login after an import",
			holder:    userWithoutLogin,
			current:   types.StringNull(),
			wantLogin: "",
			wantType:  holderTypeUser,
		},
		{
			name:      "user holder without a login keeps the configured login",
			holder:    userWithoutLogin,
			current:   types.StringValue(testHolderLogin),
			wantLogin: testHolderLogin,
			wantType:  holderTypeUser,
		},
		{
			name:      "group holder has no login, so its name stands in for it after an import",
			holder:    groupHolder,
			current:   types.StringNull(),
			wantLogin: testGroupName,
			wantType:  holderTypeGroup,
		},
		{
			name:      "group holder keeps the configured name when it only differs in case",
			holder:    groupHolder,
			current:   types.StringValue("Developers"),
			wantLogin: "Developers",
			wantType:  holderTypeGroup,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model := projectRoleAssignmentResourceModel{HolderLogin: tt.current}
			mapAPIToProjectModel(projectScopedAssignment(tt.holder), &model)

			helpers.AssertFieldEqual(t, "id", model.Id.ValueString(), testProjectRoleAssignmentId)
			helpers.AssertFieldEqual(t, "project_id", model.ProjectId.ValueString(), testProjectId)
			helpers.AssertFieldEqual(t, "role_id", model.RoleId.ValueString(), testRoleId)
			helpers.AssertFieldEqual(t, "role_name", model.RoleName.ValueString(), testRoleName)
			helpers.AssertFieldEqual(t, "holder_id", model.HolderId.ValueString(), testHolderId)
			helpers.AssertFieldEqual(t, "holder_login", model.HolderLogin.ValueString(), tt.wantLogin)
			helpers.AssertFieldEqual(t, "holder_type", model.HolderType.ValueString(), tt.wantType)
		})
	}
}

func TestMapAPIToProjectModelKeepsProjectWhenResponseOmitsIt(t *testing.T) {
	api := projectScopedAssignment(youtrack.Holder{Id: testHolderId, Login: testHolderLogin, Type: assignedRoleHolderTypeUser})
	api.Scope.Project = nil
	model := projectRoleAssignmentResourceModel{ProjectId: types.StringValue(testProjectId)}

	mapAPIToProjectModel(api, &model)

	helpers.AssertFieldEqual(t, "project_id", model.ProjectId.ValueString(), testProjectId)
}

func TestNewProjectAssignedRole(t *testing.T) {
	tests := []struct {
		name       string
		holder     youtrack.Holder
		requested  types.String
		wantHolder string
	}{
		{
			name:       "user holder",
			holder:     youtrack.Holder{Id: testHolderId, Type: assignedRoleHolderTypeUser},
			requested:  types.StringValue(holderTypeUser),
			wantHolder: assignedRoleHolderTypeUser,
		},
		{
			name:       "group holder",
			holder:     youtrack.Holder{Id: testHolderId, Type: assignedRoleHolderTypeGroup},
			requested:  types.StringValue(holderTypeGroup),
			wantHolder: assignedRoleHolderTypeGroup,
		},
		{
			name:       "holder without an API type follows the requested one",
			holder:     youtrack.Holder{Id: testHolderId},
			requested:  types.StringValue(holderTypeGroup),
			wantHolder: assignedRoleHolderTypeGroup,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := newProjectAssignedRole(testRoleId, testProjectId, &tt.holder, tt.requested)

			helpers.AssertFieldEqual(t, "role", got.Role.Id, testRoleId)
			helpers.AssertFieldEqual(t, "scope type", got.Scope.Type, projectScopeType)
			if got.Scope.Project == nil {
				t.Fatal("scope project is nil, want the project")
			}
			helpers.AssertFieldEqual(t, "scope project", got.Scope.Project.ID, testProjectId)
			helpers.AssertFieldEqual(t, "holder id", got.Holder.Id, testHolderId)
			helpers.AssertFieldEqual(t, "holder type", got.Holder.Type, tt.wantHolder)
		})
	}
}

func TestCheckProjectScope(t *testing.T) {
	tests := []struct {
		name  string
		scope youtrack.Scope
		want  bool
	}{
		{name: "project scope", scope: youtrack.Scope{Type: projectScopeType, Project: &youtrack.Project{ID: testProjectId}}, want: true},
		{name: "project scope without a project in the response", scope: youtrack.Scope{Type: projectScopeType}, want: true},
		{name: "global scope", scope: youtrack.Scope{Type: globalScopeType}, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var diagnostics diag.Diagnostics
			got := checkProjectScope(&youtrack.AssignedRole{Scope: tt.scope}, &diagnostics)

			helpers.AssertFieldEqual(t, "checkProjectScope", got, tt.want)
			helpers.AssertFieldEqual(t, "HasError", diagnostics.HasError(), !tt.want)
		})
	}
}

func TestValidateHolderType(t *testing.T) {
	tests := []struct {
		name       string
		holderType types.String
		wantError  bool
	}{
		{name: "not set", holderType: types.StringNull()},
		{name: "unknown", holderType: types.StringUnknown()},
		{name: "user", holderType: types.StringValue(holderTypeUser)},
		{name: "group", holderType: types.StringValue(holderTypeGroup)},
		{name: "capitalised user", holderType: types.StringValue("User"), wantError: true},
		{name: "unsupported type", holderType: types.StringValue("team"), wantError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var diagnostics diag.Diagnostics
			validateHolderType(tt.holderType, &diagnostics)

			helpers.AssertFieldEqual(t, "HasError", diagnostics.HasError(), tt.wantError)
		})
	}
}

func TestResolveProjectHolderType(t *testing.T) {
	tests := []struct {
		name    string
		holder  youtrack.Holder
		current types.String
		want    string
	}{
		{"user type", youtrack.Holder{Type: "User"}, types.StringValue(holderTypeGroup), holderTypeUser},
		{"group type", youtrack.Holder{Type: "UserGroup"}, types.StringValue(holderTypeUser), holderTypeGroup},
		{"empty type keeps the configured user", youtrack.Holder{Name: "John"}, types.StringValue(holderTypeUser), holderTypeUser},
		{"unknown type keeps the configured user", youtrack.Holder{Type: "Me"}, types.StringValue(holderTypeUser), holderTypeUser},
		{"empty type keeps the configured group", youtrack.Holder{Name: testGroupName}, types.StringValue(holderTypeGroup), holderTypeGroup},
		{"empty type without a current value and a login is a user", youtrack.Holder{Login: testHolderLogin}, types.StringNull(), holderTypeUser},
		{"empty type without a current value or a login is a group", youtrack.Holder{Name: testGroupName}, types.StringNull(), holderTypeGroup},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			helpers.AssertFieldEqual(t, "holder_type", resolveProjectHolderType(tt.current, tt.holder), tt.want)
		})
	}
}

func TestMapAPIToProjectModelKeepsHolderTypeForUnknownType(t *testing.T) {
	api := projectScopedAssignment(youtrack.Holder{Id: testHolderId, Name: "John Doe", Type: "Me"})
	model := projectRoleAssignmentResourceModel{
		HolderLogin: types.StringValue(testHolderLogin),
		HolderType:  types.StringValue(holderTypeUser),
	}

	mapAPIToProjectModel(api, &model)

	helpers.AssertFieldEqual(t, "holder_type", model.HolderType.ValueString(), holderTypeUser)
	helpers.AssertFieldEqual(t, "holder_login", model.HolderLogin.ValueString(), testHolderLogin)
}

func TestCheckCreatedProjectScope(t *testing.T) {
	tests := []struct {
		name        string
		scopeType   string
		deleteCode  int
		wantOK      bool
		wantDeletes int
		wantErrors  int
	}{
		{name: "project scope is kept", scopeType: projectScopeType, wantOK: true},
		{name: "other scope is deleted again", scopeType: "GlobalScope", deleteCode: http.StatusOK, wantDeletes: 1, wantErrors: 1},
		{name: "failed delete is reported", scopeType: "GlobalScope", deleteCode: http.StatusInternalServerError, wantDeletes: 1, wantErrors: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			deletes := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodDelete || !strings.HasSuffix(r.URL.Path, "/"+testProjectRoleAssignmentId) {
					t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
				}
				deletes++
				w.WriteHeader(tt.deleteCode)
			}))
			t.Cleanup(server.Close)

			client, err := youtrack.NewClient(server.URL, "token")
			if err != nil {
				t.Fatalf("new client: %v", err)
			}
			r := &projectRoleAssignmentResource{client: client}

			created := projectScopedAssignment(youtrack.Holder{Id: testHolderId})
			created.Scope.Type = tt.scopeType
			var diags diag.Diagnostics

			ok := r.checkCreatedProjectScope(context.Background(), created, &diags)

			if ok != tt.wantOK {
				t.Errorf("ok = %v, want %v", ok, tt.wantOK)
			}
			if deletes != tt.wantDeletes {
				t.Errorf("deletes = %d, want %d", deletes, tt.wantDeletes)
			}
			if diags.ErrorsCount() != tt.wantErrors {
				t.Errorf("errors = %d, want %d: %v", diags.ErrorsCount(), tt.wantErrors, diags)
			}
		})
	}
}
