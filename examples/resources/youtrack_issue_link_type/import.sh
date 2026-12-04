# By ID
terraform import youtrack_issue_link_type.depends <ISSUE_LINK_TYPE_ID>

# By name, when no link type has that ID. The attribute adopt_existing is
# false after an import.
terraform import youtrack_issue_link_type.depends Depend
