# API error codes

Every API error includes a stable `code` and an English `detail`. The interface uses `code` to select `errors.api.<code>` from its language file. `params` contains the values for placeholders; clients should use the server English `detail` when they do not recognize a code.

Never rename or reuse a code. Add a new code when the meaning changes, and keep the English message and the interface entry in sync.

| Code | English message |
| --- | --- |
| `invalid_data` | Some information is not valid. Check it, then try again. |
| `server_detail` | {detail} |
| `archived` | This item is archived. Restore it before you change it. |
| `not_archived` | This item is not archived. |
| `invalid_transition` | This status change is not possible. |
| `not_found` | Not found: this item may have been archived or deleted. |
| `conflict` | This data was changed elsewhere. Reload the list, then try again. |
| `value_too_large` | This value is too large. |
| `forbidden` | Only administrators and the people it is shared with can do this. |
| `unauthenticated` | Your session has expired. Sign in again to continue. |
| `internal_error` | The server had a problem. Try again in a moment. |
| `unavailable` | This service is not available for now. Try again in a moment. |
| `request_too_large` | The request is too large. |
| `too_many_requests` | Too many requests. Wait a moment, then try again. |
| `field_required` | The field “{field}” is required. |
| `field_negative` | The field “{field}” cannot be negative. |
| `audit_unavailable` | This action is not available while the security log does not respond. |
| `origin_mismatch` | The request does not come from the public address of Girdra. |
| `version_invalid` | The version is not valid. Reload the page, then try again. |
| `order_invalid` | The position is not valid. |
| `name_invalid` | Enter a name of 80 characters or fewer, without spaces at the start or end. |
| `description_too_long` | The description is too long. |
| `icon_invalid` | This icon is not available. |
| `color_invalid` | This color is not available. |
| `open_mode_invalid` | Open items in a panel, a modal window or full screen. |
| `email_invalid` | Enter a valid email address. |
| `view_not_shareable` | Only the view of a list can be shared. |
| `admin_sees_everything` | An administrator already sees everything. |
| `reader_cannot_edit` | A read-only member cannot edit anything. |
| `permission_unknown` | Choose “Can view” or “Can edit”. |
| `share_incomplete` | Choose what to share and with whom. |
| `member_unknown` | This member does not exist. |
| `member_revoked` | {member} is no longer a member. |
| `member_without_access` | {member} does not have access to this item. Share it first. |
| `owner_already_member` | The owner is already a member. |
| `role_unknown` | Choose a role for this member. |
| `email_already_member` | This email address already belongs to a member. |
| `owner_role_fixed` | The role of the owner cannot change. |
| `access_not_removable` | This access cannot be removed. |
| `mail_not_configured` | No email server is configured. |
| `mail_not_sent` | The email could not be sent. |
| `password_too_long` | The password cannot exceed {max} characters. |
| `password_too_short` | The password must have at least {min} characters. |
| `password_is_email` | The password must be different from the email address. |
| `password_link_invalid` | This link is no longer valid. Ask for a new one. |
| `request_invalid` | The request is not valid. |
| `password_audit_unavailable` | The password cannot change while the security log does not respond. |
| `password_sessions_left` | The password has changed, but the other sessions could not be closed. |
| `credentials_wrong` | Incorrect email address or password. |
| `password_wrong` | The current password is incorrect. |
| `attempts_exceeded` | Too many attempts. Try again in {minutes} min. |
| `setup_closed` | Girdra is already set up. |
| `setup_code_wrong` | This setup code is not the one in the API log. |
| `setup_email_taken` | This email address already has an account in the database. |
| `sign_in_disabled` | Sign-in is turned off on this instance. |
| `password_recent_sign_in` | Sign in again before you set a password. |
| `setup_required` | Girdra is not set up yet. |
| `passkey_invalid` | The passkey information is not valid. |
| `passkey_challenge_expired` | This security check has expired or was already used. Try again. |
| `passkey_response_invalid` | The authenticator sent an invalid response. |
| `passkey_not_verified` | The passkey could not be verified. |
| `passkey_already_used` | This passkey already belongs to an account. |
| `passkey_name_invalid` | Enter a passkey name of 1 to 80 characters. |
| `passkey_recent_sign_in` | Sign in again before you delete this passkey. |
| `passkey_last_method` | Add another sign-in method before you delete this passkey. |
| `sessions_unavailable` | Session management is not configured. |
| `admin_only` | Only an administrator can do this. |
| `owner_only` | Only the owner can do this. |
| `application_invalid` | Check the name, the key and the redirect URIs of the application. |
| `application_not_found` | Application not found. |
| `application_role_in_use` | This application role is still in use. |
| `application_conflict` | This application already exists or was changed elsewhere. |
| `applications_unavailable` | The applications are not available for now. |
| `mcp_grants_unavailable` | The management of MCP authorizations is not configured. |
| `mcp_revoke_failed` | The access of the MCP client could not be revoked. |
| `audit_not_configured` | The security log is not configured. |
| `audit_limit_invalid` | Ask for 1 to 100 events. |
| `audit_date_invalid` | Dates must follow the RFC 3339 format. |
| `audit_filter_invalid` | The filter of the security log is not valid. |
| `settings_conflict` | The settings were changed elsewhere. Reload the page, then try again. |
| `settings_unavailable` | The settings are not available for now. |
| `settings_refresh_failed` | The settings could not be refreshed. Girdra keeps the last valid ones. |
| `oidc_issuer_unreachable` | The OIDC provider does not respond at this issuer address. |
| `owner_password_required` | Without an OIDC provider, the owner must have a password first. |
| `secret_required` | Enter the new value of the secret. |
| `secret_mode_invalid` | The mode of a secret must be keep or replace. |
| `files_directory_read_only` | Girdra cannot write in the files directory, so S3 cannot be turned off: {reason} |
| `storage_documents_unreadable` | Some files are on the current S3 storage and would no longer be readable with these settings. Copy them to the new storage first, with the same keys: {reason} |
| `storage_not_configured` | S3 storage is not configured. |
| `sign_in_required` | Sign-in cannot be turned off in production. |
| `session_secret_short` | The session secret must have at least 32 bytes. |
| `connector_key_short` | The connector encryption key must have at least 32 bytes. |
| `owner_and_domain_required` | Enter the email address of the owner and the domain of Girdra. |
| `domain_invalid` | The domain must be a host name, such as girdra.example.com. |
| `oidc_values_missing` | Complete the OIDC provider. Missing: {fields}. |
| `oidc_redirect_invalid` | The OIDC redirect address must be a full URL. |
| `oidc_redirect_https` | The OIDC redirect address must use HTTPS. |
| `oidc_redirect_domain` | The OIDC redirect address must use the domain of Girdra. |
| `oidc_issuer_invalid` | The address of the OIDC issuer must be a full HTTP or HTTPS URL. |
| `oidc_issuer_https` | The address of the OIDC issuer must use HTTPS. |
| `smtp_host_required` | Enter the SMTP host. |
| `smtp_port_invalid` | The SMTP port must be between 1 and 65535. |
| `smtp_tls_conflict` | Choose TLS or STARTTLS, not both. |
| `smtp_sender_invalid` | Enter a valid sender address. |
| `alert_recipient_required` | Add at least one recipient for the alerts. |
| `alert_recipient_invalid` | The address of an alert recipient is not valid. |
| `smtp_credentials_incomplete` | Enter both the SMTP user name and password, or neither. |
| `web_push_incomplete` | Web Push needs a contact and both VAPID keys. |
| `mcp_code_ttl_invalid` | The lifetime of the MCP code must be between 60 and 900 seconds. |
| `mcp_access_ttl_invalid` | The lifetime of the MCP access token must be between 300 and 86400 seconds. |
| `mcp_refresh_ttl_invalid` | The lifetime of the MCP refresh token must be between 3600 and 31536000 seconds. |
| `mcp_session_timeout_invalid` | The timeout of an MCP session must be between 60 and 86400 seconds. |
| `mcp_ttl_order` | The MCP code must expire before the access token, and the access token before the refresh token. |
| `mcp_address_invalid` | The public MCP address must be a full address without a path, such as https://girdra.example.com. |
| `mcp_address_https` | The public MCP address must use HTTPS. |
| `mcp_origin_required` | Add at least one allowed MCP origin. |
| `mcp_origin_invalid` | Each allowed MCP origin must be a full address without a path, such as https://claude.ai. |
| `mcp_origin_https` | The allowed MCP origins must use HTTPS, except on localhost. |
| `mcp_origin_duplicate` | An allowed MCP origin appears twice. |
| `storage_value_required` | S3 storage needs a value for “{field}”. |
| `storage_endpoint_invalid` | The S3 endpoint must be a full HTTP or HTTPS URL. |
| `storage_endpoint_https` | The S3 endpoint must use HTTPS. |
| `storage_bucket_invalid` | The S3 bucket must be a name, not a path. |
| `storage_prefix_invalid` | The S3 prefix must not contain “..”. |
| `address_incomplete` | Enter a full public address without a path, such as https://girdra.example.com. |
| `address_host_invalid` | The public address must contain a host name or an IPv4 address. |
| `address_port_invalid` | The port of the public address is not valid. |
| `address_https_required` | The public address must use HTTPS. For a local network without HTTPS, set ALLOW_INSECURE_HTTP=true. |
| `pinned_apps_limit` | You can pin at most {max} apps. |
| `pinned_workflows_limit` | You can pin at most {max} workflows. |
| `github_filter_too_long` | The GitHub filter is too long. |
| `calendar_lists_limit` | A calendar subscription can contain at most {max} lists. |
| `snooze_in_past` | Choose a time in the future. |
| `push_endpoint_invalid` | This device sent an invalid notification address. |
| `option_type_fixed` | The type of an option cannot change. |
| `option_in_use` | This option is still in use. |
| `option_unavailable` | The option “{option}” is not an active {type}. |
| `files_unavailable` | The files are not available for now. |
| `file_type_refused` | Choose a PDF, JPEG, PNG, WebP or GIF file. |
| `file_required` | Choose a file of 25 MiB or less. |
| `file_storage_failed` | The file storage had a problem. The API log gives the details. |
| `file_empty` | This file is empty. |
| `file_name_invalid` | Enter a valid file name. |
| `space_required` | Choose a space. |
| `space_archived` | This space is archived. |
| `folder_archived` | This folder is archived. |
| `folder_in_other_space` | This folder belongs to another space. |
| `destination_required` | Choose a destination space or folder. |
| `list_in_other_space` | This list belongs to another space. |
| `reorder_mixed_places` | Only things in the same place can be reordered together. |
| `prefix_missing` | This list has no item prefix. |
| `prefix_invalid` | A prefix has 2 to 10 capital letters or digits and starts with a letter. |
| `slug_too_long` | This address is too long: {max} characters at most. |
| `slug_invalid` | An address only contains lowercase letters without accents, digits and hyphens. |
| `slug_looks_like_id` | This address looks like an identifier. Choose another one. |
| `slug_taken` | The address “{slug}” is already used here. |
| `closing_status_invalid` | Choose a status of this list for the merged pull requests. |
| `visibility_invalid` | The visibility of the list is not valid. |
| `depth_invalid` | The maximum depth of sub-items is not valid. |
| `list_required` | Choose a list. |
| `list_read_only` | This list is read only. |
| `command_invalid` | A command is not valid or appears twice. |
| `command_type_refused` | This action is not allowed in a command. |
| `command_type_required` | Choose the type of item to create. |
| `command_target_required` | Choose a destination for the command. |
| `shortcut_invalid` | This shortcut is not valid or is reserved. |
| `shortcut_taken` | This shortcut is already used in this list. |
| `shortcut_taken_elsewhere` | This shortcut is already used by another list. |
| `status_not_in_list` | The status “{status}” does not exist in the list “{list}”. |
| `statuses_limit` | A list can have at most {max} statuses. |
| `status_name_invalid` | Enter a status name of {max} characters or fewer. |
| `status_duplicate` | The status “{status}” already exists. |
| `status_group_invalid` | The group of a status must be active, done or closed. |
| `status_active_missing` | This list has no active status. Add one, then try again. |
| `status_final_missing` | This list has no done or closed status. Add one, then try again. |
| `item_type_required` | Choose an item type. |
| `parent_is_self` | An item cannot be its own parent. |
| `depth_exceeded` | This item would be too deep in the hierarchy. |
| `parent_cycle` | An item cannot be placed under one of its own sub-items. |
| `parent_not_found` | The parent item was not found. |
| `parent_unavailable` | The parent item is archived or in another list. |
| `selection_invalid` | The selection is not valid. Reload the list, then try again. |
| `selection_unchanged` | There is nothing to change. |
| `selection_read_only` | The selection contains an item that cannot be changed. |
| `recurring_due_date_required` | A recurring item must keep a due date. |
| `assignees_limit` | An item can have at most {max} assignees. |
| `assignee_invalid` | An assignee is not valid. |
| `checklists_limit` | An item can have at most {max} checklists. |
| `checklist_name_too_long` | The name of the checklist is too long. |
| `checklist_lines_limit` | A checklist can have at most {max} lines. |
| `checklist_line_invalid` | A line of the checklist is empty or too long. |
| `comment_invalid` | The comment is empty or too long. |
| `comment_search_too_long` | The search is too long. |
| `mentions_limit` | A comment can mention at most {max} people. |
| `link_title_too_long` | The title of the link is too long. |
| `link_target_invalid` | Choose another item to link. |
| `link_type_invalid` | This type of link is not available. |
| `link_duplicate` | This link already exists. |
| `relation_duplicate` | These items are already linked. |
| `dependency_cycle` | These items would block each other. |
| `url_invalid` | Enter a full address that starts with http:// or https://. |
| `url_local` | Addresses of the local network are not allowed. |
| `url_with_credentials` | The address must not contain a password or an access token. |
| `replacement_type_required` | Choose another item type. |
| `replacement_type_unavailable` | The replacement type must be active in the same space. |
| `base_type_configured` | The type “task” is configured: remove it from the item types. |
| `item_template_invalid` | The item template is not valid. |
| `item_template_recurrence_invalid` | The recurrence of the item template is not valid. |
| `item_template_frequency_required` | Choose a frequency for the item template. |
| `item_type_invalid` | The item type is not valid. |
| `space_fixed` | The space cannot change. |
| `recurrence_end_before_start` | The recurrence must end after it starts. |
| `recurrence_time_zone_invalid` | The time zone of the recurrence is not valid. |
| `recurrence_weekday_required` | Choose at least one day of the week. |
| `recurrence_month_day_required` | Choose a day of the month. |
| `recurrence_year_day_required` | Choose a day and a month. |
| `field_definition_incomplete` | Enter a name and a type for the field. |
| `field_type_invalid` | This type of field is not available. |
| `field_options_required` | Add at least one option to this field. |
| `tag_name_invalid` | The name of the tag is not valid. |
| `tag_duplicate` | This tag appears twice. |
| `field_relation_invalid` | The linked item of this field is not valid. |
| `field_value_type_invalid` | This value does not match the type of the field. |
| `number_invalid` | Enter a valid number. |
| `amount_invalid` | Enter a valid amount. |
| `date_invalid` | Enter a valid date. |
| `option_invalid` | Choose an option of the field. |
| `option_duplicate` | This option appears twice. |
| `field_relation_missing` | The linked item of this field no longer exists. |
| `tag_invalid` | Choose a tag of the list. |
| `field_unknown` | This field does not exist in the list. |
| `field_tags_standard` | The field “Tags” already exists in every list. |
| `field_priority_standard` | The standard field “Priority” cannot be changed. |
| `field_tags_invalid` | The standard field “Tags” can only hold tags. |
| `tag_is_default` | The tag “{tag}” is a default value. |
| `tag_in_use` | The tag “{tag}” is still in use. |
| `field_standard_kept` | A standard field cannot be archived. |
| `view_density_invalid` | The density of the view is not valid. |
| `view_place_invalid` | The place of the view is not valid. |
| `view_template_not_default` | A view template cannot be pinned or opened first. |
| `view_default_place_required` | Choose the list that opens this view first. |
| `view_protected` | This view is protected. Remove the protection before you change it. |
| `view_standard_kept` | A standard view cannot be archived. |
| `view_type_invalid` | This type of view is not available. |
| `view_one_list` | A view shows a single list. |
| `list_duplicate` | A list appears twice. |
| `view_too_large` | This view has too many settings. |
| `view_too_many_columns` | Too many columns are visible on the board. |
| `view_filter_unsupported` | A filter of this view is not supported. |
| `view_too_many_filters` | This view has too many filters. |
| `view_column_unsupported` | A column of this view is not supported. |
| `view_sort_unsupported` | This view cannot be sorted by this field. |
| `view_sort_duplicate` | This view is sorted twice by the same field. |
| `view_group_unsupported` | This view cannot be grouped by this field. |
| `view_subitems_unsupported` | This way to show sub-items is not supported. |
| `view_filter_group_invalid` | A group of filters is not valid. |
| `view_filter_group_too_deep` | The groups of filters are nested too deeply. |
| `total_too_large` | The total is too large. |
| `formula_name_required` | Enter a name and a type for the formula. |
| `formula_too_complex` | This formula is too complex. |
| `formula_type_mismatch` | The result of the formula does not match its type. |
| `formula_field_unknown` | The formula uses an unknown field. |
| `formula_constant_invalid` | A constant of the formula is not valid. |
| `formula_constant_cents` | An amount in a formula must be a whole number of cents. |
| `formula_type_mixed` | The formula mixes amounts with other values. |
| `formula_amount_operation` | Amounts can only be added or subtracted. |
| `formula_invalid` | The formula is not valid. |
| `formula_operator_refused` | The formula uses an operator that is not allowed. |
| `formula_value_missing` | A field of the formula has no value. |
| `formula_division_by_zero` | The formula divides by zero. |
| `formula_result_invalid` | The formula does not give a valid number. |
| `dashboard_incomplete` | Enter a name for the dashboard. |
| `dashboard_invalid` | The lists or widgets of the dashboard are not valid. |
| `dashboard_list_invalid` | A list of the dashboard is missing or appears twice. |
| `widget_invalid` | A widget is incomplete or appears twice. |
| `widget_field_required` | Choose the field of the widget. |
| `widget_type_invalid` | This type of widget is not available. |
| `widget_number_required` | Choose a number field for this widget. |
| `widget_breakdown_unknown` | Choose another field to split the widget. |
| `widget_formula_number` | Only number widgets can use a formula. |
| `widget_result_invalid` | The result of the widget is not valid. |
| `tool_input_required` | The space and the idempotency key are required. |
| `tool_unknown` | This tool does not exist. |
| `tool_forbidden` | This tool needs an authorization that you do not have. |
| `space_not_found` | Space not found. |
| `space_unavailable` | This space is not accessible. |
| `request_canceled` | The request was interrupted. |
| `tool_failed` | The tool could not run: a value is not valid or an item is not accessible. |
| `workflow_not_found` | Workflow not found. |
| `workflow_conflict` | This workflow was changed elsewhere. Reload it, then try again. |
| `workflow_invalid` | This workflow is not valid or cannot run. |
| `connectors_unavailable` | The connectors are not available for now. |
| `connector_not_found` | Connector not found. |
| `connector_conflict` | The connector was changed elsewhere. Reload it, then try again. |
| `connector_key_missing` | The encryption of connectors is not configured. Enter the master key in Settings, in the section about connector encryption. |
| `connector_invalid` | The information of the connector is not valid. |
| `github_field_required` | The GitHub field “{field}” is required. |
| `github_callback_invalid` | The GitHub callback address is not valid. |
| `github_callback_https` | The GitHub callback address must use HTTPS. |
| `github_callback_path` | The GitHub callback address must end with /api/sso/callback or /api/github/callback. |
| `github_callback_domain` | The GitHub callback address must use the domain of Girdra. |
| `github_repository_refused` | This connector does not have access to this repository. |
| `github_mapping_invalid` | The links between repositories and lists are not valid. Save them again. |
| `github_status_mapping_invalid` | The saved statuses of the repositories are not valid. Save them again. |
| `github_rules_invalid` | The saved GitHub Actions rules are not valid. Save them again. |
| `github_repository_not_linked` | This repository is not linked to this list. |
| `github_log_unavailable` | The GitHub log is not available for now. |
| `github_runs_unavailable` | The GitHub runs are not available for now. |
| `github_workflows_pending` | The workflows could not be read from GitHub yet. These runs come from the webhooks. |
| `github_unreachable` | GitHub cannot be reached. These are the last runs received by webhook. |
| `github_app_key_missing` | This connector has no key for the GitHub App, so Girdra cannot read its permissions. |
| `github_app_key_invalid` | The saved key of the GitHub App cannot be read. |
| `github_app_unreadable` | The GitHub App cannot be read: {reason} |
| `github_installation_unreadable` | The GitHub installation cannot be read: {reason} |
| `github_installations_unavailable` | The GitHub installations cannot be read. Try again in a moment. |
| `github_installation_missing` | No installation of the GitHub App is accessible. |
| `github_repositories_unavailable` | The GitHub repositories cannot be read. Try again in a moment. |
| `github_installation_refused` | This GitHub installation is not accessible. |
| `updates_disabled` | Updates from the app are not enabled on this server. |
| `update_agent_missing` | No update agent is configured on this server: set UPDATES_AGENT_TOKEN. |
| `update_in_progress` | An update is already requested or running. |
| `update_not_available` | There is no newer release to deploy. |
| `update_status_invalid` | The update status is not valid. |
| `portal_host_invalid` | Enter a domain name such as community.example.com, without scheme, port or path. |
| `portal_host_taken` | This domain already serves a portal on this instance. |
| `portal_kind_invalid` | A publication setting applies to a space, a folder or a list. |
| `portal_node_invalid` | The space, folder or list to publish is not valid. |
| `portal_selection_too_large` | Too many statuses, types, fields or publication settings. |
| `portal_pending_not_publishable` | Requests that wait for moderation are never published. |
| `portal_request_not_pending` | This request is not waiting for moderation. |
| `portal_pending_locked` | A request that waits for moderation can only be accepted, rejected or merged from the moderation queue. |
| `portal_pending_status_in_use` | The status for moderation cannot be removed or renamed while requests wait in it or the portal accepts requests on this list. |
| `portal_requests_closed` | This list does not accept requests. |
| `portal_request_invalid` | Enter a title, and keep the description and the contact address within their limits. |
| `portal_rate_limited` | Too many requests. Try again later. |
| `portal_sign_in_required` | Sign in with GitHub to do this. |
| `portal_cursor_invalid` | The page of the portal is not valid. Load the list again. |
| `comment_edit_window_closed` | A comment can only be changed for a few minutes after it is posted. |
| `portal_comments_closed` | Comments are closed on this item. |
| `portal_captcha_failed` | The anti-spam check failed. Try again. |
| `portal_rules_url_invalid` | The address of the rules must be a plain https address. |
| `portal_view_invalid` | This view cannot be shared: it must be a list, board or table view of one list. |
| `portal_view_unsupported` | This view filters or sorts on something the portal does not publish. |
| `portal_votes_closed` | Votes are closed on this item. |
| `portal_reaction_invalid` | This reaction is not available. |
| `github_organization_invalid` | The name of a GitHub organization is not valid. |
| `github_repository_invalid` | The name of a GitHub repository is not valid. |
| `github_repository_not_installed` | The GitHub installation does not have access to a selected repository. |
| `github_repository_required` | Choose at least one GitHub repository. |
| `github_connector_unavailable` | The GitHub connector is not available. |
| `github_connector_incomplete` | The GitHub connector is incomplete. Check its settings. |
| `github_authorization_required` | Authorize the GitHub connector before you configure it. |
| `github_token_not_saved` | The new GitHub token could not be saved. Try again. |
| `github_authorization_expired` | The GitHub authorization has expired. Reconnect the GitHub connector in the settings. |
| `return_address_invalid` | The return address is not valid. |
| `github_app_creation_failed` | The creation of the GitHub App could not start. Try again. |
| `github_connection_failed` | The GitHub connection could not start. Try again. |
| `github_rate_limited` | The limit of GitHub calls is reached. |
| `github_rate_limited_until` | The limit of GitHub calls is reached. Girdra can try again after {time} UTC. |
| `github_permission_missing` | The GitHub App lacks the permission “{permission}” on this repository. Add it in the settings of the App (Permissions & events), then accept it on the installation: GitHub → Settings → Applications → Installed GitHub Apps → Configure. |
| `github_access_refused` | GitHub refuses access to this repository with this account. |
| `github_repository_missing` | This repository does not exist or the installation of the GitHub App does not include it. |
| `github_call_failed` | GitHub answered with an error: {detail} |
| `github_webhook_unavailable` | The GitHub events cannot be saved for now. |
| `github_webhook_too_large` | The GitHub payload is too large. |
| `github_webhook_headers_missing` | GitHub headers are missing. |
| `github_webhook_repository_missing` | The GitHub repository or installation is missing. |
| `github_webhook_repository_refused` | No active GitHub connector has access to this repository. |
| `github_webhook_signature_invalid` | The signature of the GitHub webhook is not valid. |
| `github_webhook_not_saved` | The GitHub webhook could not be saved. |
| `github_item_ids_invalid` | The list of item identifiers is not valid. |
| `closing_status_missing` | The status that closes items after a pull request is no longer in the list. |
| `github_issue_number_invalid` | Enter a valid issue number. |
| `github_issue_unavailable` | This GitHub issue cannot be read. |
| `github_issue_not_created` | The GitHub issue could not be created. |
| `github_link_not_found` | GitHub link not found. |
| `github_link_duplicate` | This item already has a GitHub link. |
| `github_link_invalid` | The GitHub link is not valid. |
| `github_links_unavailable` | The GitHub links are not available for now. |
| `github_pull_request_link_incomplete` | Enter a pull request and at least one issue. |
| `github_issue_other_repository` | Each issue must belong to the repository of the pull request. |
| `github_pull_request_unavailable` | This GitHub pull request cannot be read. |
| `github_pull_request_link_duplicate` | This pull request is already linked to this issue. |
| `github_mapping_repository_invalid` | A repository is not valid or appears twice. |
| `github_mapping_repository_missing` | The repository to save is missing. |
| `github_statuses_refused` | Check the statuses of {repository}: {reason} |
| `github_rules_refused` | Check the GitHub Actions rules of {repository}: {reason} |
| `list_name_required` | Enter a name for the list. |
| `lists_unavailable` | The lists are not available for now. |
| `github_list_without_space` | The new list has no space, so the repository was not linked to it. |
| `github_list_refused` | This list is not available for this connector. |
| `github_list_unavailable` | The linked list is archived or no longer available. |
| `github_state_unsupported` | Girdra does not support this GitHub state. |
| `github_target_status_missing` | Choose the statuses of the open and closed issues. |
| `github_target_status_deleted` | A chosen status no longer exists in the list. |
| `github_rule_workflow_required` | Choose at least one workflow, or the merge of a pull request. |
| `github_rule_workflow_missing` | A chosen workflow is no longer available. |
| `github_rule_source_required` | Choose at least one starting status. |
| `github_rule_target_missing` | The target status is not in the list. |
| `github_rule_source_missing` | A starting status is not in the list. |
| `github_rule_source_is_target` | A starting status cannot also be the target status. |
| `github_rule_backwards` | A rule can only move an item forward: the target status must come after the starting statuses. |
| `github_sync_unavailable` | The GitHub synchronization is not available for now. |
| `github_no_repository` | This connector has no authorized repository. |
| `github_sync_interrupted` | The synchronization was interrupted: {reason} |
| `github_list_unreadable` | The linked list cannot be read: {reason} |
| `github_list_archived` | The list “{list}” is archived. Link the repository to another list. |
| `github_issue_not_updated` | Issue #{number} was not updated: {reason} |
| `github_issue_not_synced` | Issue #{number} was not synchronized: {reason} |
| `github_list_no_space` | The linked list has no space, so no item was created. |
| `github_item_not_created` | The item could not be created: {reason} |
| `github_item_not_linked` | The item was created but could not be linked to the issue: {reason} |
| `github_item_unreadable` | The linked item cannot be read: {reason} |
| `github_item_archived` | The linked item is archived. |
| `github_item_list_unavailable` | The list of the linked item is archived or cannot be read. |
| `github_item_status_missing` | The status “{status}” does not exist in the list of the linked item. |
| `github_link_not_updated` | The GitHub information of the item could not be saved: {reason} |
| `github_item_not_updated` | The linked item could not be updated: {reason} |
| `github_recurrence_failed` | The recurrence of the linked item could not continue: {reason} |
| `github_issues_unreadable` | The GitHub issues cannot be read: {reason} |
| `github_pull_requests_unreadable` | The GitHub pull requests cannot be read: {reason} |
| `github_workflows_unreadable` | The GitHub workflows cannot be read: {reason} |
| `github_runs_unreadable` | The GitHub runs cannot be read: {reason} |
| `github_jobs_unreadable` | The GitHub jobs cannot be read: {reason} |
| `github_projection_unreadable` | The saved pull requests cannot be read: {reason} |
| `github_pull_request_not_saved` | Pull request #{number} could not be saved: {reason} |
| `github_reviews_unreadable` | The reviews of pull request #{number} cannot be read: {reason} |
| `github_checks_unreadable` | The checks of pull request #{number} cannot be read: {reason} |
| `github_run_not_saved` | A GitHub run could not be saved: {reason} |
| `github_job_not_saved` | A GitHub job could not be saved: {reason} |
| `github_transition_failed` | The item {item} could not be moved: {reason} |
| `github_transition_status_missing` | The item {item} could not be moved: the target status is no longer in the list. |
| `github_transition_item_missing` | Pull request #{number} mentions the item {item}, which does not exist. |
| `github_comparison_failed` | GitHub could not compare the commits of the run and the pull request: {reason} |
| `sync_key_unavailable` | The key of the local copy is not available. |
| `sync_cursor_invalid` | The synchronization cursor is not valid. |
| `sync_limit_invalid` | The limit must be between 1 and 500. |
| `sync_cursor_expired` | The requested history is no longer available. Reload the data. |
| `sync_unreadable` | The synchronization data cannot be read. |
| `sync_preparing` | The data is being prepared. Try again in a moment. |
