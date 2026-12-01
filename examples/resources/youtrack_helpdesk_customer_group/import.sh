#!/bin/sh
# Import a customer group of a helpdesk project using the composite ID:
# {project_id}/{group_id}, where project_id is the value the configuration uses
# (the project's short name or entity ID).
terraform import youtrack_helpdesk_customer_group.client_a SUP/<GROUP_ID>
