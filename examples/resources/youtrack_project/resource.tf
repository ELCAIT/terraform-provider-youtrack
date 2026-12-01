resource "youtrack_project" "example" {
  name         = "My Project"
  short_name   = "MP"
  description  = "A project managed by Terraform"
  leader_login = "john.doe"
}

# A helpdesk project, with reporters, channels and customer groups. Helpdesk
# can only be chosen when the project is created.
resource "youtrack_project" "support" {
  name         = "Support"
  short_name   = "SUP"
  leader_login = "john.doe"
  helpdesk     = true
}

# The helpdesk template attaches Priority, Type and State with bundles of the
# project's own, named after the project ("Support priorities", "Support
# states"); bundle names are unique, so give yours other names. Attach your own
# bundles to set the values: the template's attachment is taken over, its
# default value is not copied into your bundle, and the template's bundle is
# deleted. Destroying the attachment detaches the field from the project.
resource "youtrack_enum_bundle" "support_priorities" {
  name = "Helpdesk priorities"
  values = [
    { name = "High" },
    { name = "Medium" },
    { name = "Low" },
  ]
}

resource "youtrack_project_custom_field" "support_priority" {
  project_id          = youtrack_project.support.id
  field_name          = "Priority"
  bundle_name         = youtrack_enum_bundle.support_priorities.name
  default_value_names = ["Medium"]
}

resource "youtrack_state_bundle" "support_states" {
  name = "Helpdesk states"
  values = [
    { name = "Waiting for support", is_resolved = false },
    { name = "In progress", is_resolved = false },
    { name = "Waiting for customer", is_resolved = false },
    { name = "Resolved", is_resolved = true },
    { name = "Closed", is_resolved = true },
  ]
}

resource "youtrack_project_custom_field" "support_state" {
  project_id          = youtrack_project.support.id
  field_name          = "State"
  bundle_name         = youtrack_state_bundle.support_states.name
  default_value_names = ["Waiting for support"]
}
