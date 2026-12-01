// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"testing"
	"time"

	youtrack "github.com/elcait/youtrack-api-client/client"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const (
	accHelpdeskCustomerGroupResource = "youtrack_helpdesk_customer_group.test"
	accCustomerGroupResource         = "youtrack_nested_group.customer"
	accHelpdeskProjectResource       = "youtrack_project.helpdesk"
)

// testAccHelpdeskProjectConfig is a project, a helpdesk project when helpdesk
// is true.
func testAccHelpdeskProjectConfig(suffix int64, leaderLogin string, helpdesk bool) string {
	return fmt.Sprintf(`
resource "youtrack_project" "helpdesk" {
  name         = "TF Acc Helpdesk %[1]d"
  short_name   = "TAH%[2]d"
  leader_login = %[3]q
  helpdesk     = %[4]t
}
`, suffix, suffix%100000, leaderLogin, helpdesk)
}

// testAccCustomerGroupConfig is a customer group alone, or a standard group
// when isCustomerGroup is false.
func testAccCustomerGroupConfig(name string, isCustomerGroup bool) string {
	return fmt.Sprintf(`
resource "youtrack_nested_group" "customer" {
  name              = %q
  auto_join_domain  = "@client-a.example.com"
  is_customer_group = %t
}
`, name, isCustomerGroup)
}

// testAccHelpdeskCustomerGroupConfig adds a customer group to a helpdesk
// project. A nil autoShare leaves the attribute unset so its default applies.
func testAccHelpdeskCustomerGroupConfig(suffix int64, leaderLogin string, autoShare *bool) string {
	autoShareLine := ""
	if autoShare != nil {
		autoShareLine = fmt.Sprintf("auto_share = %t", *autoShare)
	}

	return providerBlock() +
		testAccHelpdeskProjectConfig(suffix, leaderLogin, true) +
		testAccCustomerGroupConfig(fmt.Sprintf("tf-acc-helpdesk-customer-%d", suffix), true) + fmt.Sprintf(`
resource "youtrack_helpdesk_customer_group" "test" {
  project_id = youtrack_project.helpdesk.id
  group_id   = youtrack_nested_group.customer.id
  %s
}
`, autoShareLine)
}

// TestAccNestedGroupCustomerGroup covers the kind of a group: a customer group
// is created and imported as one, cannot have subgroups, and changing its kind
// replaces it.
func TestAccNestedGroupCustomerGroup(t *testing.T) {
	skipUnlessAcc(t)

	name := fmt.Sprintf("tf-acc-customer-%d", time.Now().UnixMilli())

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: providerBlock() + testAccCustomerGroupConfig(name, true),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(accCustomerGroupResource, nestedGroupAttrIsCustomerGroup, "true"),
					resource.TestCheckResourceAttr(accCustomerGroupResource, "auto_join_domain", "@client-a.example.com"),
				),
			},
			{
				ResourceName:      accCustomerGroupResource,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: providerBlock() + fmt.Sprintf(`
resource "youtrack_nested_group" "customer" {
  name              = %q
  is_customer_group = true
  sub_group_names   = ["Registered Users"]
}
`, name),
				ExpectError: regexp.MustCompile(errCustomerGroupSubGroups),
			},
			{
				Config: providerBlock() + testAccCustomerGroupConfig(name, false),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(accCustomerGroupResource, plancheck.ResourceActionReplace)},
				},
				Check: resource.TestCheckResourceAttr(accCustomerGroupResource, nestedGroupAttrIsCustomerGroup, "false"),
			},
		},
	})
}

// TestAccHelpdeskCustomerGroup adds a customer group to a helpdesk project it
// creates, turns auto-share on and off, and imports the result.
func TestAccHelpdeskCustomerGroup(t *testing.T) {
	skipUnlessAcc(t)

	leaderLogin := testProjectLeaderLogin(t)
	suffix := time.Now().UnixMilli()
	enabled, disabled := true, false

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccHelpdeskCustomerGroupConfig(suffix, leaderLogin, nil),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(accHelpdeskCustomerGroupResource, helpdeskCustomerGroupAttrProjectID, accHelpdeskProjectResource, "id"),
					resource.TestCheckResourceAttrPair(accHelpdeskCustomerGroupResource, helpdeskCustomerGroupAttrGroupID, accCustomerGroupResource, "id"),
					resource.TestCheckResourceAttr(accHelpdeskCustomerGroupResource, helpdeskCustomerGroupAttrAutoShare, "false"),
				),
			},
			{
				Config: testAccHelpdeskCustomerGroupConfig(suffix, leaderLogin, &enabled),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(accHelpdeskCustomerGroupResource, plancheck.ResourceActionUpdate)},
				},
				Check: resource.TestCheckResourceAttr(accHelpdeskCustomerGroupResource, helpdeskCustomerGroupAttrAutoShare, "true"),
			},
			{
				ResourceName:      accHelpdeskCustomerGroupResource,
				ImportState:       true,
				ImportStateIdFunc: importStateID(accHelpdeskCustomerGroupResource),
				ImportStateVerify: true,
			},
			{
				Config: testAccHelpdeskCustomerGroupConfig(suffix, leaderLogin, &disabled),
				Check:  resource.TestCheckResourceAttr(accHelpdeskCustomerGroupResource, helpdeskCustomerGroupAttrAutoShare, "false"),
			},
			{
				// A standard group cannot be added to the catalog.
				Config: testAccHelpdeskCustomerGroupConfig(suffix, leaderLogin, &disabled) + fmt.Sprintf(`
resource "youtrack_nested_group" "standard" {
  name = "tf-acc-helpdesk-standard-%d"
}

resource "youtrack_helpdesk_customer_group" "standard" {
  project_id = youtrack_project.helpdesk.id
  group_id   = youtrack_nested_group.standard.id
}
`, suffix),
				ExpectError: regexp.MustCompile("Could not add customer group to helpdesk project"),
			},
		},
	})
}

// TestAccProjectHelpdesk creates a helpdesk project, imports it, refuses to
// change its kind, and replaces the Priority and State bundles the helpdesk
// template attached with ones Terraform manages, the way a helpdesk project
// gets its own field values. The template's default values (Normal, New) must
// not leak into the Terraform bundles, and the template's own bundles, left
// unused, are deleted.
func TestAccProjectHelpdesk(t *testing.T) {
	skipUnlessAcc(t)

	leaderLogin := testProjectLeaderLogin(t)
	suffix := time.Now().UnixMilli()
	project := testAccHelpdeskProjectConfig(suffix, leaderLogin, true)
	priorities := fmt.Sprintf(`
resource "youtrack_enum_bundle" "priorities" {
  name = "TF Acc Helpdesk priorities %[1]d"
  values = [
    { name = "High" },
    { name = "Medium" },
    { name = "Low" },
  ]
}

resource "youtrack_project_custom_field" "priority" {
  project_id  = youtrack_project.helpdesk.id
  field_name  = "Priority"
  bundle_name = youtrack_enum_bundle.priorities.name
}

resource "youtrack_state_bundle" "states" {
  name = "TF Acc Helpdesk states %[1]d"
  values = [
    { name = "Waiting for support", is_resolved = false },
    { name = "Waiting for customer", is_resolved = false },
    { name = "Resolved", is_resolved = true },
  ]
}

resource "youtrack_project_custom_field" "state" {
  project_id     = youtrack_project.helpdesk.id
  field_name     = "State"
  bundle_name    = youtrack_state_bundle.states.name
  default_value_names = ["Waiting for support"]
}
`, suffix)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: providerBlock() + project,
				Check:  resource.TestCheckResourceAttr(accHelpdeskProjectResource, projectAttrHelpdesk, "true"),
			},
			{
				ResourceName:      accHelpdeskProjectResource,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				// Helpdesk is fixed at creation; the plan fails instead of
				// recreating the project.
				Config:      providerBlock() + testAccHelpdeskProjectConfig(suffix, leaderLogin, false),
				ExpectError: regexp.MustCompile(errProjectHelpdeskFixed),
			},
			{
				// The template attached Priority already; the attachment is
				// taken over and pointed at the Terraform bundle.
				Config: providerBlock() + project + priorities,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("youtrack_project_custom_field.priority", "bundle_name", fmt.Sprintf("TF Acc Helpdesk priorities %d", suffix)),
					resource.TestCheckResourceAttr("youtrack_project_custom_field.state", "default_value_names.#", "1"),
					resource.TestCheckResourceAttr("youtrack_state_bundle.states", "values.#", "3"),
					resource.TestCheckResourceAttr(accHelpdeskProjectResource, projectAttrHelpdesk, "true"),
					testAccCheckTemplateBundlesDeleted(fmt.Sprintf("TF Acc Helpdesk %d", suffix)),
				),
			},
			{
				Config:   providerBlock() + project + priorities,
				PlanOnly: true,
			},
		},
	})
}

// testAccCheckTemplateBundlesDeleted checks that the Priority and State bundles
// the helpdesk template created for the project named projectName are gone.
func testAccCheckTemplateBundlesDeleted(projectName string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		client, err := youtrack.NewClient(os.Getenv(envAccURL), os.Getenv(envAccToken))
		if err != nil {
			return err
		}

		ctx := context.Background()
		if _, err := client.GetEnumBundleByName(ctx, projectName+" priorities"); !youtrack.IsEnumBundleNotFoundError(err) {
			return fmt.Errorf("template bundle %q: want it deleted, got error %v", projectName+" priorities", err)
		}
		if _, err := client.GetStateBundleByName(ctx, projectName+" states"); !youtrack.IsStateBundleNotFoundError(err) {
			return fmt.Errorf("template bundle %q: want it deleted, got error %v", projectName+" states", err)
		}

		return nil
	}
}
