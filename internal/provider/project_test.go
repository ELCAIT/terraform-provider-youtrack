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
	testProjectID               = "0-6"
	testProjectName             = "TF Test Project"
	testProjectShortName        = "TTP"
	testProjectDescription      = "A test project"
	testProjectLeaderIDValue    = "1-1"
	testProjectLeaderLoginValue = "admin"
	testFromEmail               = "from@example.com"
	testReplyToEmail            = "reply@example.com"
)

func TestProjectModelToCreatePayload(t *testing.T) {
	t.Parallel()

	model := projectResourceModel{
		Name:        types.StringValue(testProjectName),
		ShortName:   types.StringValue(testProjectShortName),
		Description: types.StringValue(testProjectDescription),
		LeaderLogin: types.StringValue(testProjectLeaderLoginValue),
		Template:    types.BoolValue(false),
	}

	payload := model.toCreatePayload(testProjectLeaderIDValue)
	helpers.AssertFieldEqual(t, "Name", payload.Name, testProjectName)
	helpers.AssertFieldEqual(t, "ShortName", payload.ShortName, testProjectShortName)
	helpers.AssertFieldEqual(t, "Description", payload.Description, testProjectDescription)
	helpers.AssertFieldEqual(t, "Leader.ID", payload.Leader.ID, testProjectLeaderIDValue)
}

func TestProjectModelToCreatePayloadNullOptionals(t *testing.T) {
	t.Parallel()

	model := projectResourceModel{
		Name:        types.StringValue(testProjectName),
		ShortName:   types.StringValue(testProjectShortName),
		Description: types.StringNull(),
		LeaderLogin: types.StringValue(testProjectLeaderLoginValue),
		Template:    types.BoolNull(),
	}

	payload := model.toCreatePayload(testProjectLeaderIDValue)
	helpers.AssertFieldEqual(t, "Description", payload.Description, "")
	helpers.AssertFieldEqual(t, "Template is nil", payload.Template == nil, true)
}

func TestProjectModelToUpdatePayload(t *testing.T) {
	t.Parallel()

	model := projectResourceModel{
		ID:           types.StringValue(testProjectID),
		Name:         types.StringValue(testProjectName),
		Description:  types.StringValue(testProjectDescription),
		LeaderLogin:  types.StringValue(testProjectLeaderLoginValue),
		Archived:     types.BoolValue(true),
		FromEmail:    types.StringValue(testFromEmail),
		ReplyToEmail: types.StringValue(testReplyToEmail),
	}

	payload := model.toUpdatePayload(testProjectLeaderIDValue)
	helpers.AssertFieldEqual(t, "Name", payload.Name, testProjectName)
	helpers.AssertFieldEqual(t, "Description", payload.Description, testProjectDescription)
	helpers.AssertFieldEqual(t, "Leader.ID", payload.Leader.ID, testProjectLeaderIDValue)
	helpers.AssertFieldEqual(t, "Archived", *payload.Archived, true)
	helpers.AssertFieldEqual(t, "FromEmail", payload.FromEmail, testFromEmail)
	helpers.AssertFieldEqual(t, "ReplyToEmail", payload.ReplyToEmail, testReplyToEmail)
}

func TestProjectModelFromAPIModel(t *testing.T) {
	t.Parallel()

	apiModel := &youtrack.Project{
		ID:           testProjectID,
		Name:         testProjectName,
		ShortName:    testProjectShortName,
		Description:  testProjectDescription,
		Leader:       &youtrack.UserRef{ID: testProjectLeaderIDValue, Login: testProjectLeaderLoginValue, Name: "Admin User"},
		Archived:     false,
		Template:     false,
		FromEmail:    testFromEmail,
		ReplyToEmail: testReplyToEmail,
	}

	var model projectResourceModel
	model.fromAPIModel(apiModel)

	helpers.AssertFieldEqual(t, "ID", model.ID.ValueString(), testProjectID)
	helpers.AssertFieldEqual(t, "Name", model.Name.ValueString(), testProjectName)
	helpers.AssertFieldEqual(t, "ShortName", model.ShortName.ValueString(), testProjectShortName)
	helpers.AssertFieldEqual(t, "Description", model.Description.ValueString(), testProjectDescription)
	helpers.AssertFieldEqual(t, "LeaderLogin", model.LeaderLogin.ValueString(), testProjectLeaderLoginValue)
	helpers.AssertFieldEqual(t, "Archived", model.Archived.ValueBool(), false)
	helpers.AssertFieldEqual(t, "Template", model.Template.ValueBool(), false)
	helpers.AssertFieldEqual(t, "FromEmail", model.FromEmail.ValueString(), testFromEmail)
	helpers.AssertFieldEqual(t, "ReplyToEmail", model.ReplyToEmail.ValueString(), testReplyToEmail)
}

func TestProjectModelFromAPIModelNullableFieldsAreNull(t *testing.T) {
	t.Parallel()

	apiModel := &youtrack.Project{
		ID:        testProjectID,
		Name:      testProjectName,
		ShortName: testProjectShortName,
	}

	var model projectResourceModel
	model.fromAPIModel(apiModel)

	helpers.AssertFieldEqual(t, "Description.IsNull", model.Description.IsNull(), true)
	helpers.AssertFieldEqual(t, "LeaderLogin.IsNull", model.LeaderLogin.IsNull(), true)
	helpers.AssertFieldEqual(t, "FromEmail.IsNull", model.FromEmail.IsNull(), true)
	helpers.AssertFieldEqual(t, "ReplyToEmail.IsNull", model.ReplyToEmail.IsNull(), true)
}

func helpdeskProject(enabled bool) *youtrack.Project {
	return &youtrack.Project{
		ID:      testProjectID,
		Plugins: &youtrack.ProjectPlugins{HelpDeskSettings: &youtrack.ProjectHelpDeskSettings{Enabled: enabled}},
	}
}

func TestProjectHelpdesk(t *testing.T) {
	t.Parallel()

	for _, enabled := range []bool{false, true} {
		model := projectResourceModel{Helpdesk: types.BoolValue(enabled)}
		wantTemplate := ""
		if enabled {
			wantTemplate = youtrack.ProjectTemplateHelpdesk
		}
		helpers.AssertFieldEqual(t, "creationTemplate", model.creationTemplate(), wantTemplate)

		var read projectResourceModel
		read.fromAPIModel(helpdeskProject(enabled))
		helpers.AssertFieldEqual(t, "Helpdesk", read.Helpdesk.ValueBool(), enabled)

		var data projectDataSourceModel
		data.fromAPIModel(helpdeskProject(enabled))
		helpers.AssertFieldEqual(t, "data source Helpdesk", data.Helpdesk.ValueBool(), enabled)
	}

	// A project read without the helpdesk setting, as from a YouTrack that
	// does not report it, is a standard project.
	var read projectResourceModel
	read.fromAPIModel(&youtrack.Project{ID: testProjectID})
	helpers.AssertFieldEqual(t, "Helpdesk without plugins", read.Helpdesk.ValueBool(), false)
}

// TestCheckHelpdeskCreated covers a YouTrack that creates a standard project
// from the helpdesk template: the project is deleted again.
func TestCheckHelpdeskCreated(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		want        bool
		created     bool
		deleteFails bool
		wantOK      bool
		wantDelete  bool
		wantDetail  string
	}{
		{name: "standard project", wantOK: true},
		{name: "helpdesk project", want: true, created: true, wantOK: true},
		{name: "helpdesk not supported", want: true, wantDelete: true, wantDetail: "does not support helpdesk"},
		{name: "cleanup fails", want: true, deleteFails: true, wantDelete: true, wantDetail: "removed by hand"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			deleted := false
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodDelete || !strings.HasSuffix(r.URL.Path, "/"+testProjectID) {
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				}
				deleted = true
				if tc.deleteFails {
					w.WriteHeader(http.StatusForbidden)
				}
			}))
			defer server.Close()

			client, err := youtrack.NewClient(server.URL, "token")
			if err != nil {
				t.Fatalf("new client: %v", err)
			}

			var diagnostics diag.Diagnostics
			ok := (&projectResource{client: client}).checkHelpdeskCreated(context.Background(), tc.want, helpdeskProject(tc.created), &diagnostics)

			helpers.AssertFieldEqual(t, "ok", ok, tc.wantOK)
			helpers.AssertFieldEqual(t, "deleted", deleted, tc.wantDelete)
			if tc.wantDetail != "" && !strings.Contains(diagnostics.Errors()[0].Detail(), tc.wantDetail) {
				t.Fatalf("diagnostic detail %q does not mention %q", diagnostics.Errors()[0].Detail(), tc.wantDetail)
			}
		})
	}
}
