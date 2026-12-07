## 1.8.0
FEATURES:
- Add `adopt_existing` to `youtrack_issue_link_type` (default `false`). When `true`, creating the resource takes over the link type with the same `name` if one exists, instead of failing, and creates it otherwise, so one configuration works on an empty YouTrack and on one where the link type already exists, with no `import` block and no ID per environment.
  - The name is matched exactly, including case. An existing link type is updated to the configuration (outward and inward name, `directed`, `aggregation`, and the localized names when set) if they differ, so the configuration must match the existing values exactly if they must not change.
  - Destroying a resource with `adopt_existing = true` only removes it from the state and leaves the link type in YouTrack, because issues may be linked with it. This also applies to a link type that the resource created itself.
  - The plan shows a create whether the link type exists or not. When it exists, the plan adds a warning that names the link type and lists the values that apply will change, so the take-over is visible before apply. The warning does not change or fail the plan.
  - Needs `youtrack-api-client` v1.18.0.
- `youtrack_issue_link_type` can be imported by name as well as by ID. The attribute `adopt_existing` is `false` after an import, so a configuration that sets it to `true` shows that one change on the next plan; it is harmless, since the attribute only matters on create and destroy.

BUG FIXES:
- `youtrack_issue_link_type` turns `directed` and `aggregation` off when the configuration sets them to `false`, and,
  on adoption, also when it leaves them out. The update used to leave a `false` flag out of the request, so YouTrack kept `true` and the apply
  failed with an inconsistent result. Updates and adoption now use `ReplaceIssueLinkType` of `youtrack-api-client`
  v1.18.0, which always sends both flags.

IMPROVEMENTS:
- Upgrade `youtrack-api-client` to v1.18.0.

## 1.7.0
FEATURES:
- Add `helpdesk` to `youtrack_project` (and to the `youtrack_project` data source): `helpdesk = true` creates the project from YouTrack's helpdesk template, with reporters, channels and customer groups. YouTrack only makes a project a helpdesk project when it is created, so changing `helpdesk` on an existing project fails the plan rather than recreating the project and deleting its issues; to recreate it deliberately, destroy it first. On a YouTrack without helpdesk projects, the create fails and the standard project YouTrack made is deleted again.
  - The helpdesk template attaches Priority, Type and State with bundles of the project's own, named after the project (`<name> priorities`, `<name> types`, `<name> states`). To set their values, attach your own `youtrack_enum_bundle`/`youtrack_state_bundle` with `youtrack_project_custom_field` and `bundle_name`: the template's attachment is taken over in place. Bundle names are unique, so do not give yours the template's names.
- `youtrack_project_custom_field` deletes the bundle a project template created when it moves the field to another bundle. YouTrack keeps such a bundle, unused, even after the project is deleted. Only an enum, state or owned bundle with exactly the name the template gives it is deleted (`<project> priorities`, `<project> types`, `<project> states`, `<project>: <field>`, or the project and field names followed by a UUID for scrum and kanban), so a bundle of yours that only starts with the project name is never touched. YouTrack refuses to delete a bundle still in use; a failed deletion is a warning.
- Add helpdesk customer groups (YouTrack 2026.2 or later), which decide which reporters of a helpdesk project see each other's tickets:
  - `is_customer_group` on `youtrack_nested_group` creates a customer group. A group's kind is fixed when it is created, so changing it replaces the group. Groups created with an earlier version are not replaced on upgrade, even with `-refresh=false`: their kind is read from YouTrack. A customer group cannot have subgroups, which is refused at plan time. On a YouTrack older than 2026.2, which ignores the flag, the create fails and the standard group YouTrack made is deleted again.
  - `youtrack_helpdesk_customer_group`: adds a customer group to the customer group catalog of a helpdesk project (`project_id`, its short name or entity ID, and `group_id`) and turns auto-share on or off (`auto_share`, default `false`), so that new tickets of a member are shared with the whole group. It imports by `{project_id}/{group_id}`. If setting auto-share fails on create, the group is removed from the catalog again, so it is not left there untracked. Destroying it removes the group from the catalog, which also turns auto-share off. A group removed from the catalog outside of Terraform is added again on the next apply.
  - Needs `youtrack-api-client` v1.17.0. The catalog and auto-share endpoints are the ones YouTrack's administration UI uses, not part of the documented REST API; verified against YouTrack 2026.2 and 2026.3.
- Add `youtrack_project_role_assignment` resource for assigning a role to a user or group within one project. The existing `youtrack_role_assignment` only manages global assignments and is unchanged.
  - Attached to a template project, the assignment is inherited by every project created from that template. A project that already exists is not updated when the template changes.
  - `role_id`, `project_id`, `holder_login` and `holder_type` force a replacement. `holder_type` must be `user` or `group`. It imports by the ID of the role assignment.

BUG FIXES:
- `youtrack_project_custom_field` moving a field to another bundle no longer adds the field's previous default value to that bundle, which YouTrack did, for instance `Normal` when taking over the Priority field of a helpdesk project; the plan after the apply then wanted to remove it again.
- Replacing a `youtrack_nested_group` without changing its name no longer fails with `409 NestedUserGroup is not unique`: the client now waits for YouTrack to apply the delete of the old group.

IMPROVEMENTS:
- Upgrade `youtrack-api-client` to v1.17.0.

## 1.6.0
FEATURES:
- Add `color_id` to the values of `youtrack_enum_bundle` and `youtrack_state_bundle`: the color style of a value, a number from 0 to 35, from the fixed palette of YouTrack. An ID outside the palette is refused at plan time.
  - It defaults to `"0"`, the default style, which shows the value with no color. Removing `color_id` from the configuration resets the color of the value, and a color changed in YouTrack is reverted on the next apply.
  - Upgrading resets colors set outside of Terraform: the first plan after the upgrade shows `color_id` going back to `"0"` on every value colored in YouTrack whose configuration does not set it. Set `color_id` on these values to keep their colors.
  - Needs `youtrack-api-client` v1.16.0.

IMPROVEMENTS:
- Upgrade `youtrack-api-client` to v1.16.0.

## 1.5.0
FEATURES:
- Add mailbox integration, which turns the emails of a mail account into issues and comments:
  - `youtrack_mailbox`: an IMAP(S) or POP(S) account (`host`, `port`, `login`, `password`) or a Microsoft Exchange Online account (`protocol = "OFFICE365"` and the `microsoft_*` attributes), with its timeouts. It imports by mailbox ID. Changing `protocol` replaces the mailbox, and deleting it also deletes its mail rules.
    - `password` and `microsoft_client_secret` are sensitive and write-only: YouTrack never returns them, so a secret changed outside of Terraform is not detected, and the first apply after an import sends the value from the configuration. They are sent on every update, because YouTrack refuses to change the host, port, login or tenant without them.
  - `youtrack_mail_rule`: which emails of a mailbox become issues of which project, the reporter policy, the spam filter mode, subject/body filters and the commands applied to new issues and comments. It imports by rule ID. Changing `mailbox_id` replaces the rule. An optional attribute removed from the configuration is cleared in YouTrack.
  - `youtrack_mailbox_integration_settings`: the instance-wide schedule (Quartz `cron_expression`) on which YouTrack polls every mailbox. Destroying it restores the default, every two minutes.
  - Needs `youtrack-api-client` v1.15.0. The endpoints are the ones YouTrack's administration UI uses, not part of the documented REST API; verified against YouTrack 2026.2.
- Add `youtrack_project` data source, which looks up an existing project by its `short_name` and exposes its `id`, `name`, `description`, `leader_login`, `archived` and `template`, for instance to attach a `youtrack_mail_rule` to a project Terraform does not manage.

## 1.4.0
FEATURES:
- Add `youtrack_project_app` resource for attaching an installed app, workflows included, to a project and enabling or disabling it there. Attached to a template project, the app is inherited by every project created from that template. It takes the app's package name (`app_name`, as listed by `GET /api/admin/apps`, e.g. `@jetbrains/youtrack-workflow-due-date`) and the project entity ID, and imports by `{project_id}/{app_name}`.
  - An app already attached to the project is adopted rather than attached a second time.
  - An app detached or disabled outside of Terraform is attached or enabled again on the next apply, and an app reinstalled under a new ID is found again by name.
  - An apply with `-refresh=false` after the app was reinstalled or its usage deleted outside of Terraform fails before writing anything, with an error that asks for a refresh.
  - Needs `youtrack-api-client` v1.14.0. Before v1.12.0 an app attached to more than 42 projects was reported as missing from the others, and the resource would plan to recreate it on every run.
- Add `youtrack_app_global_config` resource for configuring an installed app instance-wide: whether it is enabled (`enabled`), its global settings (`settings`, a JSON object whose keys the app declares in its `settings.json`, best built with `jsonencode()`) and the user groups allowed to use it (`permitted_group_ids`). It takes the app's package name (`app_name`) and imports by that name. Destroying it only removes it from Terraform: the app keeps its configuration.
  - `settings` is sensitive and written as a whole whenever it changes, so a setting left out is cleared. Changing another attribute, such as `enabled`, leaves it alone. YouTrack never returns the settings an app declares as secrets, such as an API token, so a secret changed outside of Terraform is not detected, and after an import the first apply writes the value from the configuration.
  - A setting written as `null`, `""`, `[]` or `{}` that YouTrack leaves out, and the order of a list of entities, which YouTrack sorts, do not show as changes. A key the app does not declare does, because YouTrack drops it.
  - The same `-refresh=false` check as `youtrack_project_app` applies after the app was reinstalled.
  - Needs `youtrack-api-client` v1.14.0.

IMPROVEMENTS:
- Upgrade `youtrack-api-client` to v1.14.0.

## 1.3.0
FEATURES:
- Add `youtrack_user` resource for managing local YouTrack accounts, such as service accounts used by integrations. It manages `login`, `full_name`, `email`, `password` and `banned`, and imports by user ID. Deleting it deletes the account and hands its content over to the guest user.
  - `password` is required: YouTrack refuses to create an account without one, even a service account that only authenticates with a token. YouTrack never returns it, so a password changed outside of Terraform is not detected, and the first apply after an import sets it.
  - An email address cannot be cleared once set; removing `email` from the configuration leaves the current address in place.

IMPROVEMENTS:
- Upgrade `youtrack-api-client` to v1.11.0.

BUG FIXES:

## 1.2.0
FEATURES:
- Add `youtrack_owned_bundle` resource for managing owned field bundles, the value sets behind `ownedField[1]` custom fields. Each value can have an owner, set with `owner_login`. Values are matched to existing ones by name, so renaming a value replaces it with a new one.

IMPROVEMENTS:
- `youtrack_custom_field` now accepts `field_defaults.bundle_name` and `field_defaults.default_value_names` for `ownedField[1]` fields.
- `youtrack_project_custom_field` now accepts `bundle_name` and `default_value_names` for `OwnedProjectCustomField`.

BUG FIXES:
- Fix `youtrack_enum_bundle` and `youtrack_state_bundle` deleting and recreating every value, under a new ID, on any update — even one that only renamed the bundle. YouTrack clears a recreated value on every issue that used it, so each apply emptied that field across the affected issues. Values are now matched to existing ones by name and edited in place, so they keep their IDs; renaming a value still replaces it.
- Fix adding a value to an existing enum or state bundle without setting `archived` (or `is_resolved`) failing with "Provider produced inconsistent result after apply". The same fix applies to every attribute that keeps its prior value when left unset.
- Fix destroying a bundle together with the custom field or project field that uses it intermittently failing with "This bundle has usages": YouTrack acknowledges the field's removal before it drops the reference.

## 1.1.1
FEATURES:

IMPROVEMENTS:

BUG FIXES:
- Fix `youtrack_service` silently reverting `trusted`, `consent_required`, and the OAuth grant flow attributes (`client_credentials_flow_enabled`, `auth_code_flow_enabled`, `pkce_required`, `implicit_flow_enabled`, `resource_owner_flow_enabled`) back to their schema defaults on any unrelated `apply` when left unset in configuration, which undid changes made directly in Hub.
- Fix `youtrack_issue_link_type` silently reverting `directed` and `aggregation` back to their schema defaults on any unrelated `apply` when left unset in configuration.
- Fix `youtrack_system_settings` silently reverting `administrator_email`, `max_export_items`, and `max_upload_file_size` back to their schema defaults on any unrelated `apply` when left unset in configuration, which wiped values set directly in the YouTrack UI.
- Fix `youtrack_project` being destroyed and recreated on an unrelated `apply` when `template` was changed outside of Terraform and left unset in configuration: the schema default was resolved before the `RequiresReplace` check, making an unchanged project look like it needed replacement.
- Fix global time tracking work item type deletion polling aborting on the first transient list error instead of retrying, and extend the post-mutation consistency wait to also cover work item type creates and updates, not just deletes.
- Fix the work item type list retry and post-mutation settle loops treating ordinary transient failures (5xx responses, `408`, `429`, and connection-level errors) as permanent, so a single bad-gateway response from a proxy in front of YouTrack no longer abandons a mutation that already succeeded. Only definitive client errors (e.g. `401`, `403`, `404`) now fail fast.

## 1.1.0
FEATURES:
- Add `youtrack_service` resource for managing Hub services (external application registrations), supporting use cases such as registering an MCP server as a Hub-authenticated OAuth client (#41).

IMPROVEMENTS:
- Add OAuth grant flow attributes to `youtrack_service`: `client_credentials_flow_enabled`, `auth_code_flow_enabled`, `pkce_required`, `implicit_flow_enabled`, and `resource_owner_flow_enabled`.
- Harden global time tracking acceptance tests against YouTrack's transient `WorkItemType[...] was removed` error following a deletion.

BUG FIXES:

## 1.0.8
FEATURES:
- Add `youtrack_auth_module_azure` resource for managing Hub Microsoft Entra ID (formerly Azure AD) authentication modules.

IMPROVEMENTS:

BUG FIXES:
- Fix `youtrack_auth_module_oauth2` producing "provider produced inconsistent result after apply" when `allowed_create_new_users` is explicitly set to `false` on create: Hub always creates OAuth2 auth modules with it set to `true` regardless of the request, so the provider now corrects it with a follow-up update. The same fix applies to the new `youtrack_auth_module_azure` resource.
- Fix `youtrack_auth_module_oauth2` never actually clearing optional attributes (e.g. `extension_grant_type`, `user_picture_id_path`, `user_email_verified_path`) back to null once set outside of Terraform: the underlying API client was silently omitting cleared fields from the update request instead of sending an explicit clear.

## 1.0.7
FEATURES:

IMPROVEMENTS:

BUG FIXES:
- Fix bundle management for custom fields, ensuring that the provider correctly handles the creation, update, and deletion of bundle values without causing errors or inconsistencies in the YouTrack instance.
- Fix time tracking settings acceptance tests
- Fix global time tracking refresh drift by always reading work item types from the dedicated endpoint before writing Terraform state.
- Fix transient YouTrack `WorkItemType[...] was removed` server errors by retrying work item type list reads during global time tracking read/sync flows.

## 1.0.6
FEATURES:

IMPROVEMENTS:
- Refactor role management to support implied and dependent permissions, allowing for more flexible and granular permission assignments.

BUG FIXES:
- Fix role drift between UI and terraform manifest, ensuring that the state of roles in YouTrack matches the desired configuration defined in Terraform.

## 1.0.5
FEATURES:

IMPROVEMENTS:

BUG FIXES:
- Reverted commit 2ea27f5285913d0292e0714cf0b11a3d5d6c78aa as it caused issues when overriding bundles values.

## 1.0.4
FEATURES:

IMPROVEMENTS:
- Add default values for project customfield bundles
- Add default values for bundle customfields
- Update dependencies.

BUG FIXES:

## 1.0.3
FEATURES:

IMPROVEMENTS:
- Remove mandatory field_type parameter for project custom field resource. It is now derived from the global custom field type.
- Update dependencies.

BUG FIXES:
- Fix error when removing a bundle value.

## 1.0.2
FEATURES:

IMPROVEMENTS:
- Update dependencies.

BUG FIXES:
- Fix clearing of customfield empty_field_text attribute.
- Fix notification settings acceptance test when mail server not configured in the youtrack instance.

## 1.0.1
FEATURES:

IMPROVEMENTS:
- Changed licence from GPL-3 to MPL-2.0

BUG FIXES:

## 1.0.0
FEATURES:

IMPROVEMENTS:
- Refactor codebase to be public
- Extract client to a dedicated public go library (youtrack-api-client)

BUG FIXES:

## 0.5.0
FEATURES:
- Add support for issue link type
- Add support for customfields
- Add support for Enum and State bundles (templates for custom fields that can be used in multiple projects)
- Add support for project management (to create project templates)

IMPROVEMENTS:

BUG FIXES:

## 0.4.0
FEATURES:
- Add support for Time Tracking settings, allowing users to manage time tracking related configurations such as work item types, time tracking modes, and other related settings.
- Add support for Youtrack OAuth2 authentication module, allowing users to manage OAuth2 auth modules and their configurations.

IMPROVEMENTS:
- Refined github copilot instructions.
- Refactor codebase to improve maintainability and readability, including splitting large functions into smaller ones, improving error handling, and adding more comments for clarity.
- Add integration tests to cover the new features and ensure the stability of the provider.
- Update dependencies.

BUG FIXES:
- Fix role management after upgrade to youtrack 2026.1, which split role management into HUB and youtrack API.
- Fix acceptance tests

## 0.3.0
FEATURES:
- Add support for role Assignment only for global scope. Project-specific role assignments are not supported.
- Add support for database backup settings.

## 0.2.1
IMPROVEMENTS:
- Use artifactory as distribution platform for the provider, allowing users to easily download and install the provider from a central repository.
- Update dependencies.

BUG FIXES:
- Fix license management for youtrack 2026.1

## 0.2.0
FEATURES:
- Add system settings resource to manage global settings of YouTrack, including license information, appearance settings, and other global configurations.
- Implement REST API settings resource to manage REST API related settings, such as allowed origins and CORS configuration.

IMPROVEMENTS:
- Refactor codebase to improve maintainability and readability, including splitting large functions into smaller ones, improving error handling, and adding more comments for clarity.
- Add more unit tests to cover edge cases and ensure the stability of the provider.
- Update documentation to reflect the new resources and provide clear examples for users.

## 0.1.1
BUG FIXES:
- Role management: Fix new role creation. The new role was considered as updated instead of created.
- Mail server: Remove unneeded multiple mail server management as there is only one mail server configuration in YouTrack.
- Fix various code smells
- Fix cyclomatic complexity in role management by splitting the code into smaller functions and improving error handling.

IMPROVEMENTS:
- Role management: switch from a resource per role instead of a single resource for all roles. This allows to manage each role independently and avoid issues with concurrent updates. This allows single role import in the state.
- Add copilot instruction to ensure that the generated code is clean, maintenable and follows best practices for Terraform provider development.
- Add more unit tests to cover edge cases and ensure the stability of the provider.
- Update documentation to reflect the changes in the provider and provide clear examples for users.

## 0.1.0

FEATURES:
- Initial provider implementation
- Add provider schema with base_url and token configuration
- Implement youtrack_role resource with create, read, update, delete operations
- Implement youtrack_mail_server resource with create, read, update, delete operations
