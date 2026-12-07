package provider

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	youtrack "github.com/elcait/youtrack-api-client/client"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const (
	accIssueLinkTypeResource = "youtrack_issue_link_type.test"

	accNewOutwardFmt = "new out %d"
	accNewInwardFmt  = "new in %d"
)

func testAccIssueLinkTypeConfig(name, sourceToTarget, targetToSource string, directed, aggregation bool) string {
	return providerBlock() + fmt.Sprintf(`
resource "youtrack_issue_link_type" "test" {
  name             = %q
  source_to_target = %q
  target_to_source = %q
  directed         = %t
  aggregation      = %t
}
`, name, sourceToTarget, targetToSource, directed, aggregation)
}

func TestAccIssueLinkType(t *testing.T) {
	skipUnlessAcc(t)

	suffix := time.Now().UnixMilli()
	name := fmt.Sprintf("TF Acc Link Type %d", suffix)
	nameUpdated := fmt.Sprintf("TF Acc Link Type Updated %d", suffix)
	sourceToTarget := fmt.Sprintf("tf acc outward %d", suffix)
	targetToSource := fmt.Sprintf("tf acc inward %d", suffix)
	sourceToTargetUpdated := fmt.Sprintf("tf acc outward updated %d", suffix)
	targetToSourceUpdated := fmt.Sprintf("tf acc inward updated %d", suffix)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccIssueLinkTypeConfig(name, sourceToTarget, targetToSource, false, false),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(accIssueLinkTypeResource, "name", name),
					resource.TestCheckResourceAttr(accIssueLinkTypeResource, "source_to_target", sourceToTarget),
					resource.TestCheckResourceAttr(accIssueLinkTypeResource, "target_to_source", targetToSource),
					resource.TestCheckResourceAttrSet(accIssueLinkTypeResource, "id"),
				),
			},
			{
				Config: testAccIssueLinkTypeConfig(nameUpdated, sourceToTargetUpdated, targetToSourceUpdated, true, true),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(accIssueLinkTypeResource, "name", nameUpdated),
					resource.TestCheckResourceAttr(accIssueLinkTypeResource, "source_to_target", sourceToTargetUpdated),
					resource.TestCheckResourceAttr(accIssueLinkTypeResource, "target_to_source", targetToSourceUpdated),
					resource.TestCheckResourceAttr(accIssueLinkTypeResource, "directed", "true"),
					resource.TestCheckResourceAttr(accIssueLinkTypeResource, "aggregation", "true"),
				),
			},
			{
				// An update must turn both flags off again, not leave YouTrack's true.
				Config: testAccIssueLinkTypeConfig(nameUpdated, sourceToTargetUpdated, targetToSourceUpdated, false, false),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(accIssueLinkTypeResource, "directed", "false"),
					resource.TestCheckResourceAttr(accIssueLinkTypeResource, "aggregation", "false"),
				),
			},
			{
				ResourceName:      accIssueLinkTypeResource,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccIssueLinkTypeAdoptConfig(name, sourceToTarget, targetToSource string, directed bool) string {
	return providerBlock() + fmt.Sprintf(`
resource "youtrack_issue_link_type" "test" {
  name             = %q
  source_to_target = %q
  target_to_source = %q
  directed         = %t
  adopt_existing   = true
}
`, name, sourceToTarget, targetToSource, directed)
}

func testAccIssueLinkTypeClient(t *testing.T) *youtrack.Client {
	t.Helper()

	client, err := youtrack.NewClient(os.Getenv(envAccURL), os.Getenv(envAccToken))
	if err != nil {
		t.Fatalf("new client: %v", err)
	}

	return client
}

// testAccCreateLinkTypeOutOfBand creates a link type in YouTrack and registers
// its deletion, whether or not Terraform left it behind. The ID is stored in id.
func testAccCreateLinkTypeOutOfBand(t *testing.T, client *youtrack.Client, lt youtrack.IssueLinkType, id *string) {
	t.Helper()

	created, err := client.CreateIssueLinkType(context.Background(), lt)
	if err != nil {
		t.Fatalf("create link type out of band: %v", err)
	}
	*id = created.ID
	testAccCleanupLinkType(t, client, created.ID)
}

func testAccCleanupLinkType(t *testing.T, client *youtrack.Client, id string) {
	t.Helper()

	t.Cleanup(func() {
		if err := client.DeleteIssueLinkType(context.Background(), id); err != nil && !youtrack.IsNotFound(err) {
			t.Errorf("cleanup of link type %s: %v", id, err)
		}
	})
}

// testAccLinkTypeStillExists fails unless the link type with the captured
// ID is still in YouTrack. Used after a destroy, so it
// takes a pointer to the ID.
func testAccLinkTypeStillExists(t *testing.T, client *youtrack.Client, id *string) {
	t.Helper()

	got, err := client.GetIssueLinkTypeByID(context.Background(), *id)
	if err != nil {
		t.Fatalf("link type %s should have been left in YouTrack: %v", *id, err)
	}
	if got.ID != *id {
		t.Fatalf("got link type %q, want %q", got.ID, *id)
	}
}

func testAccCheckStateID(want *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[accIssueLinkTypeResource]
		if !ok {
			return fmt.Errorf("resource %q not found in state", accIssueLinkTypeResource)
		}
		if rs.Primary.ID != *want {
			return fmt.Errorf("resource ID %q, want the existing link type %q", rs.Primary.ID, *want)
		}
		return nil
	}
}

func TestAccIssueLinkTypeAdoptExistingUnchanged(t *testing.T) {
	skipUnlessAcc(t)

	suffix := time.Now().UnixMilli()
	name := fmt.Sprintf("TF Acc Adopt Same %d", suffix)
	out := fmt.Sprintf("tf adopt same out %d", suffix)
	in := fmt.Sprintf("tf adopt same in %d", suffix)
	client := testAccIssueLinkTypeClient(t)

	var existingID string
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories(),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					testAccCreateLinkTypeOutOfBand(t, client, youtrack.IssueLinkType{Name: name, SourceToTarget: out, TargetToSource: in, Directed: true}, &existingID)
				},
				Config: testAccIssueLinkTypeAdoptConfig(name, out, in, true),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckStateID(&existingID),
					resource.TestCheckResourceAttr(accIssueLinkTypeResource, "source_to_target", out),
					resource.TestCheckResourceAttr(accIssueLinkTypeResource, "directed", "true"),
					resource.TestCheckResourceAttr(accIssueLinkTypeResource, "adopt_existing", "true"),
				),
			},
			{
				// Destroy runs after the last step; the link type must survive it (checked below).
				Config: testAccIssueLinkTypeAdoptConfig(name, out, in, true),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})

	testAccLinkTypeStillExists(t, client, &existingID)
}

func TestAccIssueLinkTypeAdoptExistingUpdatesLabels(t *testing.T) {
	skipUnlessAcc(t)

	suffix := time.Now().UnixMilli()
	name := fmt.Sprintf("TF Acc Adopt Diff %d", suffix)
	client := testAccIssueLinkTypeClient(t)

	var existingID string
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories(),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					testAccCreateLinkTypeOutOfBand(t, client, youtrack.IssueLinkType{
						Name:           name,
						SourceToTarget: fmt.Sprintf("old out %d", suffix),
						TargetToSource: fmt.Sprintf("old in %d", suffix),
					}, &existingID)
				},
				Config: testAccIssueLinkTypeAdoptConfig(name, fmt.Sprintf(accNewOutwardFmt, suffix), fmt.Sprintf(accNewInwardFmt, suffix), true),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckStateID(&existingID),
					resource.TestCheckResourceAttr(accIssueLinkTypeResource, "source_to_target", fmt.Sprintf(accNewOutwardFmt, suffix)),
					resource.TestCheckResourceAttr(accIssueLinkTypeResource, "target_to_source", fmt.Sprintf(accNewInwardFmt, suffix)),
					resource.TestCheckResourceAttr(accIssueLinkTypeResource, "directed", "true"),
				),
			},
		},
	})

	got, err := client.GetIssueLinkTypeByID(context.Background(), existingID)
	if err != nil {
		t.Fatalf("link type should have been left in YouTrack: %v", err)
	}
	if got.SourceToTarget != fmt.Sprintf(accNewOutwardFmt, suffix) || !got.Directed {
		t.Fatalf("link type in YouTrack was not updated: %+v", got)
	}
}

func TestAccIssueLinkTypeAdoptExistingCreatesWhenAbsent(t *testing.T) {
	skipUnlessAcc(t)

	suffix := time.Now().UnixMilli()
	name := fmt.Sprintf("TF Acc Adopt New %d", suffix)
	client := testAccIssueLinkTypeClient(t)

	// Registered up front, by name, so the link type does not leak when a step fails.
	t.Cleanup(func() {
		if lt, err := client.GetIssueLinkTypeByName(context.Background(), name); err == nil {
			_ = client.DeleteIssueLinkType(context.Background(), lt.ID)
		}
	})

	var createdID string
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccIssueLinkTypeAdoptConfig(name, fmt.Sprintf(accNewOutwardFmt, suffix), fmt.Sprintf(accNewInwardFmt, suffix), false),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet(accIssueLinkTypeResource, "id"),
					resource.TestCheckResourceAttr(accIssueLinkTypeResource, "adopt_existing", "true"),
					func(s *terraform.State) error {
						createdID = s.RootModule().Resources[accIssueLinkTypeResource].Primary.ID
						return nil
					},
				),
			},
		},
	})

	// A link type created with adopt_existing = true is left in YouTrack on destroy too.
	if createdID == "" {
		t.Fatal("the link type was not created")
	}
	testAccLinkTypeStillExists(t, client, &createdID)
}

func TestAccIssueLinkTypeImportByName(t *testing.T) {
	skipUnlessAcc(t)

	suffix := time.Now().UnixMilli()
	name := fmt.Sprintf("TF Acc Import Name %d", suffix)
	out := fmt.Sprintf("import out %d", suffix)
	in := fmt.Sprintf("import in %d", suffix)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccIssueLinkTypeConfig(name, out, in, false, false),
			},
			{
				ResourceName:      accIssueLinkTypeResource,
				ImportState:       true,
				ImportStateId:     name,
				ImportStateVerify: true,
			},
			{
				// Import sets adopt_existing to false, so a configuration that says
				// true shows that one change on the next plan. It is harmless: the
				// attribute only matters on create and destroy.
				ResourceName:  accIssueLinkTypeResource,
				ImportState:   true,
				ImportStateId: name,
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					if len(states) != 1 || states[0].Attributes["adopt_existing"] != "false" {
						return fmt.Errorf("adopt_existing after import = %v, want false", states)
					}
					return nil
				},
			},
		},
	})
}

func TestAccIssueLinkTypeAdoptExistingClearsFlags(t *testing.T) {
	skipUnlessAcc(t)

	suffix := time.Now().UnixMilli()
	name := fmt.Sprintf("TF Acc Adopt Flags %d", suffix)
	out := fmt.Sprintf(accNewOutwardFmt, suffix)
	in := fmt.Sprintf(accNewInwardFmt, suffix)
	client := testAccIssueLinkTypeClient(t)

	var existingID string
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories(),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					testAccCreateLinkTypeOutOfBand(t, client, youtrack.IssueLinkType{Name: name, SourceToTarget: out, TargetToSource: in, Directed: true, Aggregation: true}, &existingID)
				},
				Config: testAccIssueLinkTypeAdoptConfig(name, out, in, false),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckStateID(&existingID),
					resource.TestCheckResourceAttr(accIssueLinkTypeResource, "directed", "false"),
					resource.TestCheckResourceAttr(accIssueLinkTypeResource, "aggregation", "false"),
				),
			},
		},
	})
}

func TestAccIssueLinkTypeEnableAdoptExistingOnManagedType(t *testing.T) {
	skipUnlessAcc(t)

	suffix := time.Now().UnixMilli()
	name := fmt.Sprintf("TF Acc Toggle %d", suffix)
	out := fmt.Sprintf(accNewOutwardFmt, suffix)
	in := fmt.Sprintf(accNewInwardFmt, suffix)
	client := testAccIssueLinkTypeClient(t)

	// With adopt_existing = true the destroy leaves the link type behind.
	t.Cleanup(func() {
		if lt, err := client.GetIssueLinkTypeByName(context.Background(), name); err == nil {
			_ = client.DeleteIssueLinkType(context.Background(), lt.ID)
		}
	})

	var id string
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccIssueLinkTypeConfig(name, out, in, false, false),
				Check: func(s *terraform.State) error {
					id = s.RootModule().Resources[accIssueLinkTypeResource].Primary.ID
					return nil
				},
			},
			{
				// Only adopt_existing changes: an in-place update with no change to YouTrack.
				Config: testAccIssueLinkTypeAdoptConfig(name, out, in, false),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckStateID(&id),
					resource.TestCheckResourceAttr(accIssueLinkTypeResource, "adopt_existing", "true"),
				),
			},
		},
	})
}
