resource "youtrack_project" "support" {
  name         = "Support"
  short_name   = "SUP"
  leader_login = "john.doe"
  helpdesk     = true
}

# One customer group per customer company. Reporters whose email matches the
# domain join it automatically.
resource "youtrack_nested_group" "client_a" {
  name              = "Customer – Client A"
  auto_join_domain  = "@client-a.com"
  is_customer_group = true
}

# Add the group to the customer group catalog of the helpdesk project, and share
# every new ticket of a member with the whole group.
resource "youtrack_helpdesk_customer_group" "client_a" {
  project_id = youtrack_project.support.id
  group_id   = youtrack_nested_group.client_a.id
  auto_share = true
}
