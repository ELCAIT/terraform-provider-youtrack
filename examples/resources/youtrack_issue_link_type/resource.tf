resource "youtrack_issue_link_type" "depends" {
  name             = "Depend"
  source_to_target = "is required for"
  target_to_source = "depends on"
  directed         = true
  aggregation      = false
}

# Take over the link type if it already exists (matched by exact name), create it
# otherwise. The same configuration then works on an empty instance and on one
# where the link type exists. An existing link type is updated to these values,
# so they must match it exactly if its labels must not change. Destroying the
# resource leaves the link type in YouTrack, because issues may be linked with it.
resource "youtrack_issue_link_type" "tests" {
  name             = "Tests"
  source_to_target = "tests"
  target_to_source = "is tested by"
  directed         = true
  adopt_existing   = true
}
