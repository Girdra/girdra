import { t } from '@/i18n'
import type { MessageParams } from '@/i18n'

/** English-led translations of server error codes. Unknown codes use the server detail. */
export function translateApiError(code: string, params: MessageParams): string | undefined {
  switch (code) {
    case 'invalid_data':
      return t('errors.api.invalid_data', params)
    case 'server_detail':
      return t('errors.api.server_detail', params)
    case 'archived':
      return t('errors.api.archived', params)
    case 'not_archived':
      return t('errors.api.not_archived', params)
    case 'invalid_transition':
      return t('errors.api.invalid_transition', params)
    case 'not_found':
      return t('errors.api.not_found', params)
    case 'conflict':
      return t('errors.api.conflict', params)
    case 'value_too_large':
      return t('errors.api.value_too_large', params)
    case 'forbidden':
      return t('errors.api.forbidden', params)
    case 'unauthenticated':
      return t('errors.api.unauthenticated', params)
    case 'internal_error':
      return t('errors.api.internal_error', params)
    case 'unavailable':
      return t('errors.api.unavailable', params)
    case 'request_too_large':
      return t('errors.api.request_too_large', params)
    case 'too_many_requests':
      return t('errors.api.too_many_requests', params)
    case 'field_required':
      return t('errors.api.field_required', params)
    case 'field_negative':
      return t('errors.api.field_negative', params)
    case 'audit_unavailable':
      return t('errors.api.audit_unavailable', params)
    case 'origin_mismatch':
      return t('errors.api.origin_mismatch', params)
    case 'version_invalid':
      return t('errors.api.version_invalid', params)
    case 'order_invalid':
      return t('errors.api.order_invalid', params)
    case 'name_invalid':
      return t('errors.api.name_invalid', params)
    case 'description_too_long':
      return t('errors.api.description_too_long', params)
    case 'icon_invalid':
      return t('errors.api.icon_invalid', params)
    case 'color_invalid':
      return t('errors.api.color_invalid', params)
    case 'open_mode_invalid':
      return t('errors.api.open_mode_invalid', params)
    case 'email_invalid':
      return t('errors.api.email_invalid', params)
    case 'view_not_shareable':
      return t('errors.api.view_not_shareable', params)
    case 'admin_sees_everything':
      return t('errors.api.admin_sees_everything', params)
    case 'reader_cannot_edit':
      return t('errors.api.reader_cannot_edit', params)
    case 'permission_unknown':
      return t('errors.api.permission_unknown', params)
    case 'share_incomplete':
      return t('errors.api.share_incomplete', params)
    case 'member_unknown':
      return t('errors.api.member_unknown', params)
    case 'member_revoked':
      return t('errors.api.member_revoked', params)
    case 'member_without_access':
      return t('errors.api.member_without_access', params)
    case 'owner_already_member':
      return t('errors.api.owner_already_member', params)
    case 'role_unknown':
      return t('errors.api.role_unknown', params)
    case 'email_already_member':
      return t('errors.api.email_already_member', params)
    case 'owner_role_fixed':
      return t('errors.api.owner_role_fixed', params)
    case 'access_not_removable':
      return t('errors.api.access_not_removable', params)
    case 'mail_not_configured':
      return t('errors.api.mail_not_configured', params)
    case 'mail_not_sent':
      return t('errors.api.mail_not_sent', params)
    case 'password_too_long':
      return t('errors.api.password_too_long', params)
    case 'password_too_short':
      return t('errors.api.password_too_short', params)
    case 'password_is_email':
      return t('errors.api.password_is_email', params)
    case 'password_link_invalid':
      return t('errors.api.password_link_invalid', params)
    case 'request_invalid':
      return t('errors.api.request_invalid', params)
    case 'password_audit_unavailable':
      return t('errors.api.password_audit_unavailable', params)
    case 'password_sessions_left':
      return t('errors.api.password_sessions_left', params)
    case 'credentials_wrong':
      return t('errors.api.credentials_wrong', params)
    case 'password_wrong':
      return t('errors.api.password_wrong', params)
    case 'attempts_exceeded':
      return t('errors.api.attempts_exceeded', params)
    case 'setup_closed':
      return t('errors.api.setup_closed', params)
    case 'setup_code_wrong':
      return t('errors.api.setup_code_wrong', params)
    case 'setup_email_taken':
      return t('errors.api.setup_email_taken', params)
    case 'sign_in_disabled':
      return t('errors.api.sign_in_disabled', params)
    case 'password_recent_sign_in':
      return t('errors.api.password_recent_sign_in', params)
    case 'setup_required':
      return t('errors.api.setup_required', params)
    case 'passkey_invalid':
      return t('errors.api.passkey_invalid', params)
    case 'passkey_challenge_expired':
      return t('errors.api.passkey_challenge_expired', params)
    case 'passkey_response_invalid':
      return t('errors.api.passkey_response_invalid', params)
    case 'passkey_not_verified':
      return t('errors.api.passkey_not_verified', params)
    case 'passkey_already_used':
      return t('errors.api.passkey_already_used', params)
    case 'passkey_name_invalid':
      return t('errors.api.passkey_name_invalid', params)
    case 'passkey_recent_sign_in':
      return t('errors.api.passkey_recent_sign_in', params)
    case 'passkey_last_method':
      return t('errors.api.passkey_last_method', params)
    case 'sessions_unavailable':
      return t('errors.api.sessions_unavailable', params)
    case 'admin_only':
      return t('errors.api.admin_only', params)
    case 'owner_only':
      return t('errors.api.owner_only', params)
    case 'application_invalid':
      return t('errors.api.application_invalid', params)
    case 'application_not_found':
      return t('errors.api.application_not_found', params)
    case 'application_role_in_use':
      return t('errors.api.application_role_in_use', params)
    case 'application_conflict':
      return t('errors.api.application_conflict', params)
    case 'applications_unavailable':
      return t('errors.api.applications_unavailable', params)
    case 'mcp_grants_unavailable':
      return t('errors.api.mcp_grants_unavailable', params)
    case 'mcp_revoke_failed':
      return t('errors.api.mcp_revoke_failed', params)
    case 'audit_not_configured':
      return t('errors.api.audit_not_configured', params)
    case 'audit_limit_invalid':
      return t('errors.api.audit_limit_invalid', params)
    case 'audit_date_invalid':
      return t('errors.api.audit_date_invalid', params)
    case 'audit_filter_invalid':
      return t('errors.api.audit_filter_invalid', params)
    case 'settings_conflict':
      return t('errors.api.settings_conflict', params)
    case 'settings_unavailable':
      return t('errors.api.settings_unavailable', params)
    case 'settings_refresh_failed':
      return t('errors.api.settings_refresh_failed', params)
    case 'oidc_issuer_unreachable':
      return t('errors.api.oidc_issuer_unreachable', params)
    case 'owner_password_required':
      return t('errors.api.owner_password_required', params)
    case 'secret_required':
      return t('errors.api.secret_required', params)
    case 'secret_mode_invalid':
      return t('errors.api.secret_mode_invalid', params)
    case 'files_directory_read_only':
      return t('errors.api.files_directory_read_only', params)
    case 'storage_documents_unreadable':
      return t('errors.api.storage_documents_unreadable', params)
    case 'storage_not_configured':
      return t('errors.api.storage_not_configured', params)
    case 'sign_in_required':
      return t('errors.api.sign_in_required', params)
    case 'session_secret_short':
      return t('errors.api.session_secret_short', params)
    case 'connector_key_short':
      return t('errors.api.connector_key_short', params)
    case 'owner_and_domain_required':
      return t('errors.api.owner_and_domain_required', params)
    case 'domain_invalid':
      return t('errors.api.domain_invalid', params)
    case 'oidc_values_missing':
      return t('errors.api.oidc_values_missing', params)
    case 'oidc_redirect_invalid':
      return t('errors.api.oidc_redirect_invalid', params)
    case 'oidc_redirect_https':
      return t('errors.api.oidc_redirect_https', params)
    case 'oidc_redirect_domain':
      return t('errors.api.oidc_redirect_domain', params)
    case 'oidc_issuer_invalid':
      return t('errors.api.oidc_issuer_invalid', params)
    case 'oidc_issuer_https':
      return t('errors.api.oidc_issuer_https', params)
    case 'smtp_host_required':
      return t('errors.api.smtp_host_required', params)
    case 'smtp_port_invalid':
      return t('errors.api.smtp_port_invalid', params)
    case 'smtp_tls_conflict':
      return t('errors.api.smtp_tls_conflict', params)
    case 'smtp_sender_invalid':
      return t('errors.api.smtp_sender_invalid', params)
    case 'alert_recipient_required':
      return t('errors.api.alert_recipient_required', params)
    case 'alert_recipient_invalid':
      return t('errors.api.alert_recipient_invalid', params)
    case 'smtp_credentials_incomplete':
      return t('errors.api.smtp_credentials_incomplete', params)
    case 'web_push_incomplete':
      return t('errors.api.web_push_incomplete', params)
    case 'mcp_code_ttl_invalid':
      return t('errors.api.mcp_code_ttl_invalid', params)
    case 'mcp_access_ttl_invalid':
      return t('errors.api.mcp_access_ttl_invalid', params)
    case 'mcp_refresh_ttl_invalid':
      return t('errors.api.mcp_refresh_ttl_invalid', params)
    case 'mcp_session_timeout_invalid':
      return t('errors.api.mcp_session_timeout_invalid', params)
    case 'mcp_ttl_order':
      return t('errors.api.mcp_ttl_order', params)
    case 'mcp_address_invalid':
      return t('errors.api.mcp_address_invalid', params)
    case 'mcp_address_https':
      return t('errors.api.mcp_address_https', params)
    case 'mcp_origin_required':
      return t('errors.api.mcp_origin_required', params)
    case 'mcp_origin_invalid':
      return t('errors.api.mcp_origin_invalid', params)
    case 'mcp_origin_https':
      return t('errors.api.mcp_origin_https', params)
    case 'mcp_origin_duplicate':
      return t('errors.api.mcp_origin_duplicate', params)
    case 'storage_value_required':
      return t('errors.api.storage_value_required', params)
    case 'storage_endpoint_invalid':
      return t('errors.api.storage_endpoint_invalid', params)
    case 'storage_endpoint_https':
      return t('errors.api.storage_endpoint_https', params)
    case 'storage_bucket_invalid':
      return t('errors.api.storage_bucket_invalid', params)
    case 'storage_prefix_invalid':
      return t('errors.api.storage_prefix_invalid', params)
    case 'address_incomplete':
      return t('errors.api.address_incomplete', params)
    case 'address_host_invalid':
      return t('errors.api.address_host_invalid', params)
    case 'address_port_invalid':
      return t('errors.api.address_port_invalid', params)
    case 'address_https_required':
      return t('errors.api.address_https_required', params)
    case 'pinned_apps_limit':
      return t('errors.api.pinned_apps_limit', params)
    case 'pinned_workflows_limit':
      return t('errors.api.pinned_workflows_limit', params)
    case 'github_filter_too_long':
      return t('errors.api.github_filter_too_long', params)
    case 'calendar_lists_limit':
      return t('errors.api.calendar_lists_limit', params)
    case 'snooze_in_past':
      return t('errors.api.snooze_in_past', params)
    case 'push_endpoint_invalid':
      return t('errors.api.push_endpoint_invalid', params)
    case 'option_type_fixed':
      return t('errors.api.option_type_fixed', params)
    case 'option_in_use':
      return t('errors.api.option_in_use', params)
    case 'option_unavailable':
      return t('errors.api.option_unavailable', params)
    case 'files_unavailable':
      return t('errors.api.files_unavailable', params)
    case 'file_type_refused':
      return t('errors.api.file_type_refused', params)
    case 'file_required':
      return t('errors.api.file_required', params)
    case 'file_storage_failed':
      return t('errors.api.file_storage_failed', params)
    case 'file_empty':
      return t('errors.api.file_empty', params)
    case 'file_name_invalid':
      return t('errors.api.file_name_invalid', params)
    case 'space_required':
      return t('errors.api.space_required', params)
    case 'space_archived':
      return t('errors.api.space_archived', params)
    case 'folder_archived':
      return t('errors.api.folder_archived', params)
    case 'folder_in_other_space':
      return t('errors.api.folder_in_other_space', params)
    case 'destination_required':
      return t('errors.api.destination_required', params)
    case 'list_in_other_space':
      return t('errors.api.list_in_other_space', params)
    case 'reorder_mixed_places':
      return t('errors.api.reorder_mixed_places', params)
    case 'prefix_missing':
      return t('errors.api.prefix_missing', params)
    case 'prefix_invalid':
      return t('errors.api.prefix_invalid', params)
    case 'slug_too_long':
      return t('errors.api.slug_too_long', params)
    case 'slug_invalid':
      return t('errors.api.slug_invalid', params)
    case 'slug_looks_like_id':
      return t('errors.api.slug_looks_like_id', params)
    case 'slug_taken':
      return t('errors.api.slug_taken', params)
    case 'closing_status_invalid':
      return t('errors.api.closing_status_invalid', params)
    case 'visibility_invalid':
      return t('errors.api.visibility_invalid', params)
    case 'depth_invalid':
      return t('errors.api.depth_invalid', params)
    case 'list_required':
      return t('errors.api.list_required', params)
    case 'list_read_only':
      return t('errors.api.list_read_only', params)
    case 'command_invalid':
      return t('errors.api.command_invalid', params)
    case 'command_type_refused':
      return t('errors.api.command_type_refused', params)
    case 'command_type_required':
      return t('errors.api.command_type_required', params)
    case 'command_target_required':
      return t('errors.api.command_target_required', params)
    case 'shortcut_invalid':
      return t('errors.api.shortcut_invalid', params)
    case 'shortcut_taken':
      return t('errors.api.shortcut_taken', params)
    case 'shortcut_taken_elsewhere':
      return t('errors.api.shortcut_taken_elsewhere', params)
    case 'status_not_in_list':
      return t('errors.api.status_not_in_list', params)
    case 'statuses_limit':
      return t('errors.api.statuses_limit', params)
    case 'status_name_invalid':
      return t('errors.api.status_name_invalid', params)
    case 'status_duplicate':
      return t('errors.api.status_duplicate', params)
    case 'status_group_invalid':
      return t('errors.api.status_group_invalid', params)
    case 'status_active_missing':
      return t('errors.api.status_active_missing', params)
    case 'status_final_missing':
      return t('errors.api.status_final_missing', params)
    case 'item_type_required':
      return t('errors.api.item_type_required', params)
    case 'parent_is_self':
      return t('errors.api.parent_is_self', params)
    case 'depth_exceeded':
      return t('errors.api.depth_exceeded', params)
    case 'parent_cycle':
      return t('errors.api.parent_cycle', params)
    case 'parent_not_found':
      return t('errors.api.parent_not_found', params)
    case 'parent_unavailable':
      return t('errors.api.parent_unavailable', params)
    case 'selection_invalid':
      return t('errors.api.selection_invalid', params)
    case 'selection_unchanged':
      return t('errors.api.selection_unchanged', params)
    case 'selection_read_only':
      return t('errors.api.selection_read_only', params)
    case 'recurring_due_date_required':
      return t('errors.api.recurring_due_date_required', params)
    case 'assignees_limit':
      return t('errors.api.assignees_limit', params)
    case 'assignee_invalid':
      return t('errors.api.assignee_invalid', params)
    case 'checklists_limit':
      return t('errors.api.checklists_limit', params)
    case 'checklist_name_too_long':
      return t('errors.api.checklist_name_too_long', params)
    case 'checklist_lines_limit':
      return t('errors.api.checklist_lines_limit', params)
    case 'checklist_line_invalid':
      return t('errors.api.checklist_line_invalid', params)
    case 'comment_invalid':
      return t('errors.api.comment_invalid', params)
    case 'comment_search_too_long':
      return t('errors.api.comment_search_too_long', params)
    case 'mentions_limit':
      return t('errors.api.mentions_limit', params)
    case 'link_title_too_long':
      return t('errors.api.link_title_too_long', params)
    case 'link_target_invalid':
      return t('errors.api.link_target_invalid', params)
    case 'link_type_invalid':
      return t('errors.api.link_type_invalid', params)
    case 'link_duplicate':
      return t('errors.api.link_duplicate', params)
    case 'relation_duplicate':
      return t('errors.api.relation_duplicate', params)
    case 'dependency_cycle':
      return t('errors.api.dependency_cycle', params)
    case 'url_invalid':
      return t('errors.api.url_invalid', params)
    case 'url_local':
      return t('errors.api.url_local', params)
    case 'url_with_credentials':
      return t('errors.api.url_with_credentials', params)
    case 'replacement_type_required':
      return t('errors.api.replacement_type_required', params)
    case 'replacement_type_unavailable':
      return t('errors.api.replacement_type_unavailable', params)
    case 'base_type_configured':
      return t('errors.api.base_type_configured', params)
    case 'item_template_invalid':
      return t('errors.api.item_template_invalid', params)
    case 'item_template_recurrence_invalid':
      return t('errors.api.item_template_recurrence_invalid', params)
    case 'item_template_frequency_required':
      return t('errors.api.item_template_frequency_required', params)
    case 'item_type_invalid':
      return t('errors.api.item_type_invalid', params)
    case 'space_fixed':
      return t('errors.api.space_fixed', params)
    case 'recurrence_end_before_start':
      return t('errors.api.recurrence_end_before_start', params)
    case 'recurrence_time_zone_invalid':
      return t('errors.api.recurrence_time_zone_invalid', params)
    case 'recurrence_weekday_required':
      return t('errors.api.recurrence_weekday_required', params)
    case 'recurrence_month_day_required':
      return t('errors.api.recurrence_month_day_required', params)
    case 'recurrence_year_day_required':
      return t('errors.api.recurrence_year_day_required', params)
    case 'field_definition_incomplete':
      return t('errors.api.field_definition_incomplete', params)
    case 'field_type_invalid':
      return t('errors.api.field_type_invalid', params)
    case 'field_options_required':
      return t('errors.api.field_options_required', params)
    case 'tag_name_invalid':
      return t('errors.api.tag_name_invalid', params)
    case 'tag_duplicate':
      return t('errors.api.tag_duplicate', params)
    case 'field_relation_invalid':
      return t('errors.api.field_relation_invalid', params)
    case 'field_value_type_invalid':
      return t('errors.api.field_value_type_invalid', params)
    case 'number_invalid':
      return t('errors.api.number_invalid', params)
    case 'amount_invalid':
      return t('errors.api.amount_invalid', params)
    case 'date_invalid':
      return t('errors.api.date_invalid', params)
    case 'option_invalid':
      return t('errors.api.option_invalid', params)
    case 'option_duplicate':
      return t('errors.api.option_duplicate', params)
    case 'field_relation_missing':
      return t('errors.api.field_relation_missing', params)
    case 'tag_invalid':
      return t('errors.api.tag_invalid', params)
    case 'field_unknown':
      return t('errors.api.field_unknown', params)
    case 'field_tags_standard':
      return t('errors.api.field_tags_standard', params)
    case 'field_priority_standard':
      return t('errors.api.field_priority_standard', params)
    case 'field_tags_invalid':
      return t('errors.api.field_tags_invalid', params)
    case 'tag_is_default':
      return t('errors.api.tag_is_default', params)
    case 'tag_in_use':
      return t('errors.api.tag_in_use', params)
    case 'field_standard_kept':
      return t('errors.api.field_standard_kept', params)
    case 'view_density_invalid':
      return t('errors.api.view_density_invalid', params)
    case 'view_place_invalid':
      return t('errors.api.view_place_invalid', params)
    case 'view_template_not_default':
      return t('errors.api.view_template_not_default', params)
    case 'view_default_place_required':
      return t('errors.api.view_default_place_required', params)
    case 'view_protected':
      return t('errors.api.view_protected', params)
    case 'view_standard_kept':
      return t('errors.api.view_standard_kept', params)
    case 'view_type_invalid':
      return t('errors.api.view_type_invalid', params)
    case 'view_one_list':
      return t('errors.api.view_one_list', params)
    case 'list_duplicate':
      return t('errors.api.list_duplicate', params)
    case 'view_too_large':
      return t('errors.api.view_too_large', params)
    case 'view_too_many_columns':
      return t('errors.api.view_too_many_columns', params)
    case 'view_filter_unsupported':
      return t('errors.api.view_filter_unsupported', params)
    case 'view_too_many_filters':
      return t('errors.api.view_too_many_filters', params)
    case 'view_column_unsupported':
      return t('errors.api.view_column_unsupported', params)
    case 'view_sort_unsupported':
      return t('errors.api.view_sort_unsupported', params)
    case 'view_sort_duplicate':
      return t('errors.api.view_sort_duplicate', params)
    case 'view_group_unsupported':
      return t('errors.api.view_group_unsupported', params)
    case 'view_subitems_unsupported':
      return t('errors.api.view_subitems_unsupported', params)
    case 'view_filter_group_invalid':
      return t('errors.api.view_filter_group_invalid', params)
    case 'view_filter_group_too_deep':
      return t('errors.api.view_filter_group_too_deep', params)
    case 'total_too_large':
      return t('errors.api.total_too_large', params)
    case 'formula_name_required':
      return t('errors.api.formula_name_required', params)
    case 'formula_too_complex':
      return t('errors.api.formula_too_complex', params)
    case 'formula_type_mismatch':
      return t('errors.api.formula_type_mismatch', params)
    case 'formula_field_unknown':
      return t('errors.api.formula_field_unknown', params)
    case 'formula_constant_invalid':
      return t('errors.api.formula_constant_invalid', params)
    case 'formula_constant_cents':
      return t('errors.api.formula_constant_cents', params)
    case 'formula_type_mixed':
      return t('errors.api.formula_type_mixed', params)
    case 'formula_amount_operation':
      return t('errors.api.formula_amount_operation', params)
    case 'formula_invalid':
      return t('errors.api.formula_invalid', params)
    case 'formula_operator_refused':
      return t('errors.api.formula_operator_refused', params)
    case 'formula_value_missing':
      return t('errors.api.formula_value_missing', params)
    case 'formula_division_by_zero':
      return t('errors.api.formula_division_by_zero', params)
    case 'formula_result_invalid':
      return t('errors.api.formula_result_invalid', params)
    case 'dashboard_incomplete':
      return t('errors.api.dashboard_incomplete', params)
    case 'dashboard_invalid':
      return t('errors.api.dashboard_invalid', params)
    case 'dashboard_list_invalid':
      return t('errors.api.dashboard_list_invalid', params)
    case 'widget_invalid':
      return t('errors.api.widget_invalid', params)
    case 'widget_field_required':
      return t('errors.api.widget_field_required', params)
    case 'widget_type_invalid':
      return t('errors.api.widget_type_invalid', params)
    case 'widget_number_required':
      return t('errors.api.widget_number_required', params)
    case 'widget_breakdown_unknown':
      return t('errors.api.widget_breakdown_unknown', params)
    case 'widget_formula_number':
      return t('errors.api.widget_formula_number', params)
    case 'widget_result_invalid':
      return t('errors.api.widget_result_invalid', params)
    case 'tool_input_required':
      return t('errors.api.tool_input_required', params)
    case 'tool_unknown':
      return t('errors.api.tool_unknown', params)
    case 'tool_forbidden':
      return t('errors.api.tool_forbidden', params)
    case 'space_not_found':
      return t('errors.api.space_not_found', params)
    case 'space_unavailable':
      return t('errors.api.space_unavailable', params)
    case 'request_canceled':
      return t('errors.api.request_canceled', params)
    case 'tool_failed':
      return t('errors.api.tool_failed', params)
    case 'workflow_not_found':
      return t('errors.api.workflow_not_found', params)
    case 'workflow_conflict':
      return t('errors.api.workflow_conflict', params)
    case 'workflow_invalid':
      return t('errors.api.workflow_invalid', params)
    case 'connectors_unavailable':
      return t('errors.api.connectors_unavailable', params)
    case 'connector_not_found':
      return t('errors.api.connector_not_found', params)
    case 'connector_conflict':
      return t('errors.api.connector_conflict', params)
    case 'connector_key_missing':
      return t('errors.api.connector_key_missing', params)
    case 'connector_invalid':
      return t('errors.api.connector_invalid', params)
    case 'github_field_required':
      return t('errors.api.github_field_required', params)
    case 'github_callback_invalid':
      return t('errors.api.github_callback_invalid', params)
    case 'github_callback_https':
      return t('errors.api.github_callback_https', params)
    case 'github_callback_path':
      return t('errors.api.github_callback_path', params)
    case 'github_callback_domain':
      return t('errors.api.github_callback_domain', params)
    case 'github_repository_refused':
      return t('errors.api.github_repository_refused', params)
    case 'github_mapping_invalid':
      return t('errors.api.github_mapping_invalid', params)
    case 'github_status_mapping_invalid':
      return t('errors.api.github_status_mapping_invalid', params)
    case 'github_rules_invalid':
      return t('errors.api.github_rules_invalid', params)
    case 'github_repository_not_linked':
      return t('errors.api.github_repository_not_linked', params)
    case 'github_log_unavailable':
      return t('errors.api.github_log_unavailable', params)
    case 'github_runs_unavailable':
      return t('errors.api.github_runs_unavailable', params)
    case 'github_workflows_pending':
      return t('errors.api.github_workflows_pending', params)
    case 'github_unreachable':
      return t('errors.api.github_unreachable', params)
    case 'github_app_key_missing':
      return t('errors.api.github_app_key_missing', params)
    case 'github_app_key_invalid':
      return t('errors.api.github_app_key_invalid', params)
    case 'github_app_unreadable':
      return t('errors.api.github_app_unreadable', params)
    case 'github_installation_unreadable':
      return t('errors.api.github_installation_unreadable', params)
    case 'github_installations_unavailable':
      return t('errors.api.github_installations_unavailable', params)
    case 'github_installation_missing':
      return t('errors.api.github_installation_missing', params)
    case 'github_repositories_unavailable':
      return t('errors.api.github_repositories_unavailable', params)
    case 'github_installation_refused':
      return t('errors.api.github_installation_refused', params)
    case 'updates_disabled':
      return t('errors.api.updates_disabled', params)
    case 'update_agent_missing':
      return t('errors.api.update_agent_missing', params)
    case 'update_in_progress':
      return t('errors.api.update_in_progress', params)
    case 'update_not_available':
      return t('errors.api.update_not_available', params)
    case 'update_status_invalid':
      return t('errors.api.update_status_invalid', params)
    case 'portal_host_invalid':
      return t('errors.api.portal_host_invalid', params)
    case 'portal_host_taken':
      return t('errors.api.portal_host_taken', params)
    case 'portal_kind_invalid':
      return t('errors.api.portal_kind_invalid', params)
    case 'portal_node_invalid':
      return t('errors.api.portal_node_invalid', params)
    case 'portal_selection_too_large':
      return t('errors.api.portal_selection_too_large', params)
    case 'portal_request_not_pending':
      return t('errors.api.portal_request_not_pending', params)
    case 'portal_pending_locked':
      return t('errors.api.portal_pending_locked', params)
    case 'portal_pending_status_in_use':
      return t('errors.api.portal_pending_status_in_use', params)
    case 'portal_requests_closed':
      return t('errors.api.portal_requests_closed', params)
    case 'portal_request_invalid':
      return t('errors.api.portal_request_invalid', params)
    case 'portal_rate_limited':
      return t('errors.api.portal_rate_limited', params)
    case 'portal_sign_in_required':
      return t('errors.api.portal_sign_in_required', params)
    case 'portal_cursor_invalid':
      return t('errors.api.portal_cursor_invalid', params)
    case 'comment_edit_window_closed':
      return t('errors.api.comment_edit_window_closed', params)
    case 'portal_comments_closed':
      return t('errors.api.portal_comments_closed', params)
    case 'portal_captcha_failed':
      return t('errors.api.portal_captcha_failed', params)
    case 'portal_rules_url_invalid':
      return t('errors.api.portal_rules_url_invalid', params)
    case 'portal_view_invalid':
      return t('errors.api.portal_view_invalid', params)
    case 'portal_view_unsupported':
      return t('errors.api.portal_view_unsupported', params)
    case 'portal_votes_closed':
      return t('errors.api.portal_votes_closed', params)
    case 'portal_reaction_invalid':
      return t('errors.api.portal_reaction_invalid', params)
    case 'portal_pending_not_publishable':
      return t('errors.api.portal_pending_not_publishable', params)
    case 'github_organization_invalid':
      return t('errors.api.github_organization_invalid', params)
    case 'github_repository_invalid':
      return t('errors.api.github_repository_invalid', params)
    case 'github_repository_not_installed':
      return t('errors.api.github_repository_not_installed', params)
    case 'github_repository_required':
      return t('errors.api.github_repository_required', params)
    case 'github_connector_unavailable':
      return t('errors.api.github_connector_unavailable', params)
    case 'github_connector_incomplete':
      return t('errors.api.github_connector_incomplete', params)
    case 'github_authorization_required':
      return t('errors.api.github_authorization_required', params)
    case 'github_token_not_saved':
      return t('errors.api.github_token_not_saved', params)
    case 'github_authorization_expired':
      return t('errors.api.github_authorization_expired', params)
    case 'return_address_invalid':
      return t('errors.api.return_address_invalid', params)
    case 'github_app_creation_failed':
      return t('errors.api.github_app_creation_failed', params)
    case 'github_connection_failed':
      return t('errors.api.github_connection_failed', params)
    case 'github_rate_limited':
      return t('errors.api.github_rate_limited', params)
    case 'github_rate_limited_until':
      return t('errors.api.github_rate_limited_until', params)
    case 'github_permission_missing':
      return t('errors.api.github_permission_missing', params)
    case 'github_access_refused':
      return t('errors.api.github_access_refused', params)
    case 'github_repository_missing':
      return t('errors.api.github_repository_missing', params)
    case 'github_call_failed':
      return t('errors.api.github_call_failed', params)
    case 'github_webhook_unavailable':
      return t('errors.api.github_webhook_unavailable', params)
    case 'github_webhook_too_large':
      return t('errors.api.github_webhook_too_large', params)
    case 'github_webhook_headers_missing':
      return t('errors.api.github_webhook_headers_missing', params)
    case 'github_webhook_repository_missing':
      return t('errors.api.github_webhook_repository_missing', params)
    case 'github_webhook_repository_refused':
      return t('errors.api.github_webhook_repository_refused', params)
    case 'github_webhook_signature_invalid':
      return t('errors.api.github_webhook_signature_invalid', params)
    case 'github_webhook_not_saved':
      return t('errors.api.github_webhook_not_saved', params)
    case 'github_item_ids_invalid':
      return t('errors.api.github_item_ids_invalid', params)
    case 'closing_status_missing':
      return t('errors.api.closing_status_missing', params)
    case 'github_issue_number_invalid':
      return t('errors.api.github_issue_number_invalid', params)
    case 'github_issue_unavailable':
      return t('errors.api.github_issue_unavailable', params)
    case 'github_issue_not_created':
      return t('errors.api.github_issue_not_created', params)
    case 'github_link_not_found':
      return t('errors.api.github_link_not_found', params)
    case 'github_link_duplicate':
      return t('errors.api.github_link_duplicate', params)
    case 'github_link_invalid':
      return t('errors.api.github_link_invalid', params)
    case 'github_links_unavailable':
      return t('errors.api.github_links_unavailable', params)
    case 'github_pull_request_link_incomplete':
      return t('errors.api.github_pull_request_link_incomplete', params)
    case 'github_issue_other_repository':
      return t('errors.api.github_issue_other_repository', params)
    case 'github_pull_request_unavailable':
      return t('errors.api.github_pull_request_unavailable', params)
    case 'github_pull_request_link_duplicate':
      return t('errors.api.github_pull_request_link_duplicate', params)
    case 'github_mapping_repository_invalid':
      return t('errors.api.github_mapping_repository_invalid', params)
    case 'github_mapping_repository_missing':
      return t('errors.api.github_mapping_repository_missing', params)
    case 'github_statuses_refused':
      return t('errors.api.github_statuses_refused', params)
    case 'github_rules_refused':
      return t('errors.api.github_rules_refused', params)
    case 'list_name_required':
      return t('errors.api.list_name_required', params)
    case 'lists_unavailable':
      return t('errors.api.lists_unavailable', params)
    case 'github_list_without_space':
      return t('errors.api.github_list_without_space', params)
    case 'github_list_refused':
      return t('errors.api.github_list_refused', params)
    case 'github_list_unavailable':
      return t('errors.api.github_list_unavailable', params)
    case 'github_state_unsupported':
      return t('errors.api.github_state_unsupported', params)
    case 'github_target_status_missing':
      return t('errors.api.github_target_status_missing', params)
    case 'github_target_status_deleted':
      return t('errors.api.github_target_status_deleted', params)
    case 'github_rule_workflow_required':
      return t('errors.api.github_rule_workflow_required', params)
    case 'github_rule_workflow_missing':
      return t('errors.api.github_rule_workflow_missing', params)
    case 'github_rule_source_required':
      return t('errors.api.github_rule_source_required', params)
    case 'github_rule_target_missing':
      return t('errors.api.github_rule_target_missing', params)
    case 'github_rule_source_missing':
      return t('errors.api.github_rule_source_missing', params)
    case 'github_rule_source_is_target':
      return t('errors.api.github_rule_source_is_target', params)
    case 'github_rule_backwards':
      return t('errors.api.github_rule_backwards', params)
    case 'github_sync_unavailable':
      return t('errors.api.github_sync_unavailable', params)
    case 'github_no_repository':
      return t('errors.api.github_no_repository', params)
    case 'github_sync_interrupted':
      return t('errors.api.github_sync_interrupted', params)
    case 'github_list_unreadable':
      return t('errors.api.github_list_unreadable', params)
    case 'github_list_archived':
      return t('errors.api.github_list_archived', params)
    case 'github_issue_not_updated':
      return t('errors.api.github_issue_not_updated', params)
    case 'github_issue_not_synced':
      return t('errors.api.github_issue_not_synced', params)
    case 'github_list_no_space':
      return t('errors.api.github_list_no_space', params)
    case 'github_item_not_created':
      return t('errors.api.github_item_not_created', params)
    case 'github_item_not_linked':
      return t('errors.api.github_item_not_linked', params)
    case 'github_item_unreadable':
      return t('errors.api.github_item_unreadable', params)
    case 'github_item_archived':
      return t('errors.api.github_item_archived', params)
    case 'github_item_list_unavailable':
      return t('errors.api.github_item_list_unavailable', params)
    case 'github_item_status_missing':
      return t('errors.api.github_item_status_missing', params)
    case 'github_link_not_updated':
      return t('errors.api.github_link_not_updated', params)
    case 'github_item_not_updated':
      return t('errors.api.github_item_not_updated', params)
    case 'github_recurrence_failed':
      return t('errors.api.github_recurrence_failed', params)
    case 'github_issues_unreadable':
      return t('errors.api.github_issues_unreadable', params)
    case 'github_pull_requests_unreadable':
      return t('errors.api.github_pull_requests_unreadable', params)
    case 'github_workflows_unreadable':
      return t('errors.api.github_workflows_unreadable', params)
    case 'github_runs_unreadable':
      return t('errors.api.github_runs_unreadable', params)
    case 'github_jobs_unreadable':
      return t('errors.api.github_jobs_unreadable', params)
    case 'github_projection_unreadable':
      return t('errors.api.github_projection_unreadable', params)
    case 'github_pull_request_not_saved':
      return t('errors.api.github_pull_request_not_saved', params)
    case 'github_reviews_unreadable':
      return t('errors.api.github_reviews_unreadable', params)
    case 'github_checks_unreadable':
      return t('errors.api.github_checks_unreadable', params)
    case 'github_run_not_saved':
      return t('errors.api.github_run_not_saved', params)
    case 'github_job_not_saved':
      return t('errors.api.github_job_not_saved', params)
    case 'github_transition_failed':
      return t('errors.api.github_transition_failed', params)
    case 'github_transition_status_missing':
      return t('errors.api.github_transition_status_missing', params)
    case 'github_transition_item_missing':
      return t('errors.api.github_transition_item_missing', params)
    case 'github_comparison_failed':
      return t('errors.api.github_comparison_failed', params)
    case 'sync_key_unavailable':
      return t('errors.api.sync_key_unavailable', params)
    case 'sync_cursor_invalid':
      return t('errors.api.sync_cursor_invalid', params)
    case 'sync_limit_invalid':
      return t('errors.api.sync_limit_invalid', params)
    case 'sync_cursor_expired':
      return t('errors.api.sync_cursor_expired', params)
    case 'sync_unreadable':
      return t('errors.api.sync_unreadable', params)
    case 'sync_preparing':
      return t('errors.api.sync_preparing', params)
    default:
      return undefined
  }
}

export interface ServerMessageDetail {
  code?: string
  message?: string
  params?: MessageParams
  reason?: { message?: string }
}

/** Translate a structured server message; preserve its English text as fallback. */
export function serverMessage(detail?: ServerMessageDetail, fallback = ''): string {
  if (!detail) return fallback
  const params = {
    ...detail.params,
    ...(detail.reason?.message && !detail.params?.reason ? { reason: detail.reason.message } : {}),
  }
  return (detail.code && translateApiError(detail.code, params)) || detail.message || fallback
}

/** Translate a notification stored by stable code, or keep person-written text. */
export function notificationText(
  code: string | undefined,
  field: 'title' | 'body',
  params: MessageParams = {},
  fallback = '',
): string {
  switch (`${code}:${field}`) {
    case 'assigned:title':
      return t('notification.assigned.title', params)
    case 'assigned:body':
      return t('notification.assigned.body', params)
    case 'assigned_by:title':
      return t('notification.assigned_by.title', params)
    case 'assigned_by:body':
      return t('notification.assigned_by.body', params)
    case 'portal_request:title':
      return t('notification.portal_request.title', params)
    case 'portal_request:body':
      return t('notification.portal_request.body', params)
    case 'mentioned:title':
      return t('notification.mentioned.title', params)
    case 'mentioned:body':
      return t('notification.mentioned.body', params)
    case 'mentioned_by:title':
      return t('notification.mentioned_by.title', params)
    case 'mentioned_by:body':
      return t('notification.mentioned_by.body', params)
    case 'mcp_authorized:title':
      return t('notification.mcp_authorized.title', params)
    case 'mcp_authorized:body':
      return t('notification.mcp_authorized.body', params)
    case 'new_device:title':
      return t('notification.new_device.title', params)
    case 'new_device:body':
      return t('notification.new_device.body', params)
    case 'new_device_address:title':
      return t('notification.new_device_address.title', params)
    case 'new_device_address:body':
      return t('notification.new_device_address.body', params)
    case 'passkey_added:title':
      return t('notification.passkey_added.title', params)
    case 'passkey_added:body':
      return t('notification.passkey_added.body', params)
    case 'passkey_deleted:title':
      return t('notification.passkey_deleted.title', params)
    case 'passkey_deleted:body':
      return t('notification.passkey_deleted.body', params)
    case 'passkey_renamed:title':
      return t('notification.passkey_renamed.title', params)
    case 'passkey_renamed:body':
      return t('notification.passkey_renamed.body', params)
    case 'passkeys_revoked:title':
      return t('notification.passkeys_revoked.title', params)
    case 'passkeys_revoked:body':
      return t('notification.passkeys_revoked.body', params)
    case 'password_changed:title':
      return t('notification.password_changed.title', params)
    case 'password_changed:body':
      return t('notification.password_changed.body', params)
    case 'still_blocked:title':
      return t('notification.still_blocked.title', params)
    case 'still_blocked:body':
      return t('notification.still_blocked.body', params)
    case 'unblocked:title':
      return t('notification.unblocked.title', params)
    case 'unblocked:body':
      return t('notification.unblocked.body', params)
    case 'test:title':
      return t('notification.test.title', params)
    case 'test:body':
      return t('notification.test.body', params)
    default:
      return fallback
  }
}
