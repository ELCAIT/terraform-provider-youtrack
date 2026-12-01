// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	helpers "github.com/elcait/terraform-provider-youtrack/internal/helpers"

	youtrack "github.com/elcait/youtrack-api-client/client"
)

const (
	testHelpdeskProject   = "0-32"
	testHelpdeskGroup     = "4-12"
	testHelpdeskGroupRing = "22c600f0-a829-45ee-941e-411236e364cf"
	testHelpdeskOther     = "4-99"
	testHelpdeskBasePath  = "/api/admin/projects/" + testHelpdeskProject + "/plugins/helpDeskSettings/"
	testHelpdeskCatalog   = "allowedCcGroups"
	testHelpdeskAutoShare = "autoCCedGroups"
)

// fakeHelpdeskAPI is an in-memory helpdesk settings API for one project. It
// behaves like YouTrack: auto-share needs the catalog, and removing a group
// from the catalog turns its auto-share off.
type fakeHelpdeskAPI struct {
	lists         map[string][]string // list name -> group IDs
	status        int                 // when not 0, answer every request with it
	failAutoShare bool                // answer 500 to enabling auto-share
	failRemove    bool                // answer 500 to removing a group from the catalog
	writes        []string
}

func (f *fakeHelpdeskAPI) handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if f.status != 0 {
			w.WriteHeader(f.status)
			return
		}

		list, groupID, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, testHelpdeskBasePath), "/")
		switch r.Method {
		case http.MethodGet:
			groups := make([]youtrack.HelpdeskGroup, 0, len(f.lists[list]))
			for _, id := range f.lists[list] {
				groups = append(groups, youtrack.HelpdeskGroup{ID: id, RingID: id + "-ring"})
			}
			writeJSON(t, w, groups)
		case http.MethodPost:
			var body youtrack.HelpdeskGroup
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			f.writes = append(f.writes, "add "+list+" "+body.ID)
			if list == testHelpdeskAutoShare && f.failAutoShare {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			if list == testHelpdeskAutoShare && !f.has(testHelpdeskCatalog, body.ID) {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if !f.has(list, body.ID) {
				f.lists[list] = append(f.lists[list], body.ID)
			}
			writeJSON(t, w, body)
		case http.MethodDelete:
			f.writes = append(f.writes, "remove "+list+" "+groupID)
			if list == testHelpdeskCatalog && f.failRemove {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			if !f.has(list, groupID) {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			f.remove(list, groupID)
			if list == testHelpdeskCatalog {
				f.remove(testHelpdeskAutoShare, groupID)
			}
		default:
			t.Fatalf("unexpected method %s", r.Method)
		}
	}
}

func (f *fakeHelpdeskAPI) has(list, groupID string) bool {
	for _, id := range f.lists[list] {
		if id == groupID {
			return true
		}
	}
	return false
}

func (f *fakeHelpdeskAPI) remove(list, groupID string) {
	kept := f.lists[list][:0]
	for _, id := range f.lists[list] {
		if id != groupID {
			kept = append(kept, id)
		}
	}
	f.lists[list] = kept
}

func newHelpdeskTestResource(t *testing.T, api *fakeHelpdeskAPI) *helpdeskCustomerGroupResource {
	t.Helper()

	server := httptest.NewServer(api.handler(t))
	t.Cleanup(server.Close)

	client, err := youtrack.NewClient(server.URL, "token")
	if err != nil {
		t.Fatalf("new client: %v", err)
	}

	return &helpdeskCustomerGroupResource{client: client}
}

func TestHelpdeskCustomerGroupReadMembership(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		catalog        []string
		autoShared     []string
		status         int
		wantInCatalog  bool
		wantAutoShared bool
		wantNotFound   bool
		wantErr        bool
	}{
		{name: "not in catalog", catalog: []string{testHelpdeskOther}},
		{name: "in catalog", catalog: []string{testHelpdeskOther, testHelpdeskGroup}, wantInCatalog: true},
		{name: "auto-shared", catalog: []string{testHelpdeskGroup}, autoShared: []string{testHelpdeskGroup}, wantInCatalog: true, wantAutoShared: true},
		{name: "project gone", status: http.StatusNotFound, wantErr: true, wantNotFound: true},
		{name: "server error", status: http.StatusInternalServerError, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			api := &fakeHelpdeskAPI{status: tc.status, lists: map[string][]string{
				testHelpdeskCatalog: tc.catalog, testHelpdeskAutoShare: tc.autoShared,
			}}
			r := newHelpdeskTestResource(t, api)

			inCatalog, autoShared, err := r.readMembership(context.Background(), testHelpdeskProject, testHelpdeskGroup)
			if tc.wantErr != (err != nil) {
				t.Fatalf("error = %v, want error: %v", err, tc.wantErr)
			}
			helpers.AssertFieldEqual(t, "not found", youtrack.IsNotFoundError(err), tc.wantNotFound)
			helpers.AssertFieldEqual(t, "inCatalog", inCatalog, tc.wantInCatalog)
			helpers.AssertFieldEqual(t, "autoShared", autoShared, tc.wantAutoShared)
		})
	}
}

func TestHelpdeskCustomerGroupSetAutoShare(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		catalog    []string
		autoShared []string
		enabled    bool
		wantShared bool
		wantErr    bool
	}{
		{name: "enable", catalog: []string{testHelpdeskGroup}, enabled: true, wantShared: true},
		{name: "enable again", catalog: []string{testHelpdeskGroup}, autoShared: []string{testHelpdeskGroup}, enabled: true, wantShared: true},
		{name: "disable", catalog: []string{testHelpdeskGroup}, autoShared: []string{testHelpdeskGroup}},
		{name: "disable when off", catalog: []string{testHelpdeskGroup}},
		{name: "enable outside catalog", enabled: true, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			api := &fakeHelpdeskAPI{lists: map[string][]string{
				testHelpdeskCatalog: tc.catalog, testHelpdeskAutoShare: tc.autoShared,
			}}
			r := newHelpdeskTestResource(t, api)

			err := r.setAutoShare(context.Background(), testHelpdeskProject, testHelpdeskGroup, tc.enabled)
			if tc.wantErr != (err != nil) {
				t.Fatalf("error = %v, want error: %v", err, tc.wantErr)
			}
			helpers.AssertFieldEqual(t, "auto-shared", api.has(testHelpdeskAutoShare, testHelpdeskGroup), tc.wantShared)
		})
	}
}

func TestContainsHelpdeskGroup(t *testing.T) {
	t.Parallel()

	groups := []youtrack.HelpdeskGroup{{ID: testHelpdeskOther}, {ID: testHelpdeskGroup, RingID: testHelpdeskGroupRing}}

	tests := []struct {
		name    string
		groups  []youtrack.HelpdeskGroup
		groupID string
		want    bool
	}{
		{name: "youtrack id", groups: groups, groupID: testHelpdeskGroup, want: true},
		{name: "hub id", groups: groups, groupID: testHelpdeskGroupRing, want: true},
		{name: "absent", groups: groups, groupID: "4-1"},
		{name: "empty list", groupID: testHelpdeskGroup},
		{name: "empty ring id does not match an empty group id", groups: []youtrack.HelpdeskGroup{{ID: testHelpdeskOther}}, groupID: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			helpers.AssertFieldEqual(t, "contains", containsHelpdeskGroup(tc.groups, tc.groupID), tc.want)
		})
	}
}

func TestHelpdeskCustomerGroupID(t *testing.T) {
	t.Parallel()

	id := helpdeskCustomerGroupID(testHelpdeskProject, testHelpdeskGroup)
	helpers.AssertFieldEqual(t, "id", id, testHelpdeskProject+"/"+testHelpdeskGroup)

	projectID, groupID, ok := helpers.SplitImportID(id)
	helpers.AssertFieldEqual(t, "split ok", ok, true)
	helpers.AssertFieldEqual(t, "project", projectID, testHelpdeskProject)
	helpers.AssertFieldEqual(t, "group", groupID, testHelpdeskGroup)
}

func TestHelpdeskCustomerGroupAddToCatalog(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		autoShare     bool
		failAutoShare bool
		failRemove    bool
		wantInCatalog bool
		wantShared    bool
		wantDetail    string
	}{
		{name: "without auto-share", wantInCatalog: true},
		{name: "with auto-share", autoShare: true, wantInCatalog: true, wantShared: true},
		// Create saves no state on error, so the group must not stay behind.
		{name: "auto-share fails", autoShare: true, failAutoShare: true, wantDetail: "removed from the helpdesk project again"},
		{name: "auto-share and rollback fail", autoShare: true, failAutoShare: true, failRemove: true, wantInCatalog: true, wantDetail: "remove it in YouTrack"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			api := &fakeHelpdeskAPI{failAutoShare: tc.failAutoShare, failRemove: tc.failRemove, lists: map[string][]string{}}
			r := newHelpdeskTestResource(t, api)

			detail := r.addToCatalog(context.Background(), testHelpdeskProject, testHelpdeskGroup, tc.autoShare)

			if (detail == "") != (tc.wantDetail == "") || !strings.Contains(detail, tc.wantDetail) {
				t.Fatalf("detail = %q, want it to mention %q", detail, tc.wantDetail)
			}
			helpers.AssertFieldEqual(t, "in catalog", api.has(testHelpdeskCatalog, testHelpdeskGroup), tc.wantInCatalog)
			helpers.AssertFieldEqual(t, "auto-shared", api.has(testHelpdeskAutoShare, testHelpdeskGroup), tc.wantShared)
		})
	}
}
