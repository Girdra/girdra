package message

// The identifiers are part of the API: never change one, only its text. Each text is also in
// frontend/src/locales/en.json under "errors.api.<identifier>", where a language file translates it.
// TestEveryErrorCodeHasAnEnglishInterfaceMessage compares both.

var codes []Code

func define(id, text string) Code {
	code := Code{id, text}
	codes = append(codes, code)

	return code
}

// Codes lists every code.
func Codes() []Code { return codes }

// Any resource.
var (
	InvalidData       = define("invalid_data", "Some information is not valid. Check it, then try again.")
	Archived          = define("archived", "This item is archived. Restore it before you change it.")
	NotArchived       = define("not_archived", "This item is not archived.")
	InvalidTransition = define("invalid_transition", "This status change is not possible.")
	NotFound          = define("not_found", "Not found: this item may have been archived or deleted.")
	Conflict          = define("conflict", "This data was changed elsewhere. Reload the list, then try again.")
	ValueTooLarge     = define("value_too_large", "This value is too large.")
	Forbidden         = define("forbidden", "Only administrators and the people it is shared with can do this.")
	Unauthenticated   = define("unauthenticated", "Your session has expired. Sign in again to continue.")
	InternalError     = define("internal_error", "The server had a problem. Try again in a moment.")
	Unavailable       = define("unavailable", "This service is not available for now. Try again in a moment.")
	RequestTooLarge   = define("request_too_large", "The request is too large.")
	TooManyRequests   = define("too_many_requests", "Too many requests. Wait a moment, then try again.")
	FieldRequired     = define("field_required", "The field “{field}” is required.")
	FieldNegative     = define("field_negative", "The field “{field}” cannot be negative.")
	AuditUnavailable  = define(
		"audit_unavailable",
		"This action is not available while the security log does not respond.",
	)
	OriginMismatch = define("origin_mismatch", "The request does not come from the public address of Girdra.")
	VersionInvalid = define("version_invalid", "The version is not valid. Reload the page, then try again.")
	OrderInvalid   = define("order_invalid", "The position is not valid.")
	NameInvalid    = define(
		"name_invalid",
		"Enter a name of 80 characters or fewer, without spaces at the start or end.",
	)
	DescriptionTooLong = define("description_too_long", "The description is too long.")
	IconInvalid        = define("icon_invalid", "This icon is not available.")
	ColorInvalid       = define("color_invalid", "This color is not available.")
	OpenModeInvalid    = define("open_mode_invalid", "Open items in a panel, a modal window or full screen.")
)

var ServerDetail = define("server_detail", "{detail}")

// Members and access.
var (
	EmailInvalid        = define("email_invalid", "Enter a valid email address.")
	ViewNotShareable    = define("view_not_shareable", "Only the view of a list can be shared.")
	AdminSeesEverything = define("admin_sees_everything", "An administrator already sees everything.")
	ReaderCannotEdit    = define("reader_cannot_edit", "A read-only member cannot edit anything.")
	PermissionUnknown   = define("permission_unknown", "Choose “Can view” or “Can edit”.")
	ShareIncomplete     = define("share_incomplete", "Choose what to share and with whom.")
	MemberUnknown       = define("member_unknown", "This member does not exist.")
	MemberRevoked       = define("member_revoked", "{member} is no longer a member.")
	MemberWithoutAccess = define("member_without_access", "{member} does not have access to this item. Share it first.")
	OwnerAlreadyMember  = define("owner_already_member", "The owner is already a member.")
	RoleUnknown         = define("role_unknown", "Choose a role for this member.")
	EmailAlreadyMember  = define("email_already_member", "This email address already belongs to a member.")
	OwnerRoleFixed      = define("owner_role_fixed", "The role of the owner cannot change.")
	AccessNotRemovable  = define("access_not_removable", "This access cannot be removed.")
	MailNotConfigured   = define("mail_not_configured", "No email server is configured.")
	MailNotSent         = define("mail_not_sent", "The email could not be sent.")
)

// Sign-in, passwords and passkeys.
var (
	PasswordTooLong          = define("password_too_long", "The password cannot exceed {max} characters.")
	PasswordTooShort         = define("password_too_short", "The password must have at least {min} characters.")
	PasswordIsEmail          = define("password_is_email", "The password must be different from the email address.")
	PasswordLinkInvalid      = define("password_link_invalid", "This link is no longer valid. Ask for a new one.")
	RequestInvalid           = define("request_invalid", "The request is not valid.")
	PasswordAuditUnavailable = define(
		"password_audit_unavailable",
		"The password cannot change while the security log does not respond.",
	)
	PasswordSessionsLeft = define(
		"password_sessions_left",
		"The password has changed, but the other sessions could not be closed.",
	)
	CredentialsWrong        = define("credentials_wrong", "Incorrect email address or password.")
	PasswordWrong           = define("password_wrong", "The current password is incorrect.")
	AttemptsExceeded        = define("attempts_exceeded", "Too many attempts. Try again in {minutes} min.")
	SetupClosed             = define("setup_closed", "Girdra is already set up.")
	SetupCodeWrong          = define("setup_code_wrong", "This setup code is not the one in the API log.")
	SetupEmailTaken         = define("setup_email_taken", "This email address already has an account in the database.")
	SignInDisabled          = define("sign_in_disabled", "Sign-in is turned off on this instance.")
	PasswordRecentSignIn    = define("password_recent_sign_in", "Sign in again before you set a password.")
	SetupRequired           = define("setup_required", "Girdra is not set up yet.")
	PasskeyInvalid          = define("passkey_invalid", "The passkey information is not valid.")
	PasskeyChallengeExpired = define(
		"passkey_challenge_expired",
		"This security check has expired or was already used. Try again.",
	)
	PasskeyResponseInvalid = define("passkey_response_invalid", "The authenticator sent an invalid response.")
	PasskeyNotVerified     = define("passkey_not_verified", "The passkey could not be verified.")
	PasskeyAlreadyUsed     = define("passkey_already_used", "This passkey already belongs to an account.")
	PasskeyNameInvalid     = define("passkey_name_invalid", "Enter a passkey name of 1 to 80 characters.")
	PasskeyRecentSignIn    = define("passkey_recent_sign_in", "Sign in again before you delete this passkey.")
	PasskeyLastMethod      = define(
		"passkey_last_method",
		"Add another sign-in method before you delete this passkey.",
	)
	SessionsUnavailable = define("sessions_unavailable", "Session management is not configured.")
)

// Applications and MCP clients.
var (
	AdminOnly          = define("admin_only", "Only an administrator can do this.")
	OwnerOnly          = define("owner_only", "Only the owner can do this.")
	ApplicationInvalid = define(
		"application_invalid",
		"Check the name, the key and the redirect URIs of the application.",
	)
	ApplicationNotFound  = define("application_not_found", "Application not found.")
	ApplicationRoleInUse = define("application_role_in_use", "This application role is still in use.")
	ApplicationConflict  = define(
		"application_conflict",
		"This application already exists or was changed elsewhere.",
	)
	ApplicationsUnavailable = define("applications_unavailable", "The applications are not available for now.")
	MCPGrantsUnavailable    = define(
		"mcp_grants_unavailable",
		"The management of MCP authorizations is not configured.",
	)
	MCPRevokeFailed = define("mcp_revoke_failed", "The access of the MCP client could not be revoked.")
)

// Security log.
var (
	AuditNotConfigured = define("audit_not_configured", "The security log is not configured.")
	AuditLimitInvalid  = define("audit_limit_invalid", "Ask for 1 to 100 events.")
	AuditDateInvalid   = define("audit_date_invalid", "Dates must follow the RFC 3339 format.")
	AuditFilterInvalid = define("audit_filter_invalid", "The filter of the security log is not valid.")
)

// Settings.
var (
	SettingsConflict = define(
		"settings_conflict",
		"The settings were changed elsewhere. Reload the page, then try again.",
	)
	SettingsUnavailable   = define("settings_unavailable", "The settings are not available for now.")
	SettingsRefreshFailed = define(
		"settings_refresh_failed",
		"The settings could not be refreshed. Girdra keeps the last valid ones.",
	)
	OIDCIssuerUnreachable = define(
		"oidc_issuer_unreachable",
		"The OIDC provider does not respond at this issuer address.",
	)
	OwnerPasswordRequired = define(
		"owner_password_required",
		"Without an OIDC provider, the owner must have a password first.",
	)
	SecretRequired         = define("secret_required", "Enter the new value of the secret.")
	SecretModeInvalid      = define("secret_mode_invalid", "The mode of a secret must be keep or replace.")
	FilesDirectoryReadOnly = define(
		"files_directory_read_only",
		"Girdra cannot write in the files directory, so S3 cannot be turned off: {reason}",
	)
	StorageDocumentsUnreadable = define(
		"storage_documents_unreadable",
		"Some files are on the current S3 storage and would no longer be readable with these settings. Copy them to the new storage first, with the same keys: {reason}",
	)
	StorageNotConfigured = define("storage_not_configured", "S3 storage is not configured.")
	SignInRequired       = define("sign_in_required", "Sign-in cannot be turned off in production.")
	SessionSecretShort   = define("session_secret_short", "The session secret must have at least 32 bytes.")
	ConnectorKeyShort    = define(
		"connector_key_short",
		"The connector encryption key must have at least 32 bytes.",
	)
	OwnerAndDomainRequired = define(
		"owner_and_domain_required",
		"Enter the email address of the owner and the domain of Girdra.",
	)
	DomainInvalid       = define("domain_invalid", "The domain must be a host name, such as girdra.example.com.")
	OIDCValuesMissing   = define("oidc_values_missing", "Complete the OIDC provider. Missing: {fields}.")
	OIDCRedirectInvalid = define("oidc_redirect_invalid", "The OIDC redirect address must be a full URL.")
	OIDCRedirectHTTPS   = define("oidc_redirect_https", "The OIDC redirect address must use HTTPS.")
	OIDCRedirectDomain  = define(
		"oidc_redirect_domain",
		"The OIDC redirect address must use the domain of Girdra.",
	)
	OIDCIssuerInvalid = define(
		"oidc_issuer_invalid",
		"The address of the OIDC issuer must be a full HTTP or HTTPS URL.",
	)
	OIDCIssuerHTTPS           = define("oidc_issuer_https", "The address of the OIDC issuer must use HTTPS.")
	SMTPHostRequired          = define("smtp_host_required", "Enter the SMTP host.")
	SMTPPortInvalid           = define("smtp_port_invalid", "The SMTP port must be between 1 and 65535.")
	SMTPTLSConflict           = define("smtp_tls_conflict", "Choose TLS or STARTTLS, not both.")
	SMTPSenderInvalid         = define("smtp_sender_invalid", "Enter a valid sender address.")
	AlertRecipientRequired    = define("alert_recipient_required", "Add at least one recipient for the alerts.")
	AlertRecipientInvalid     = define("alert_recipient_invalid", "The address of an alert recipient is not valid.")
	SMTPCredentialsIncomplete = define(
		"smtp_credentials_incomplete",
		"Enter both the SMTP user name and password, or neither.",
	)
	WebPushIncomplete = define("web_push_incomplete", "Web Push needs a contact and both VAPID keys.")
	MCPCodeTTLInvalid = define(
		"mcp_code_ttl_invalid",
		"The lifetime of the MCP code must be between 60 and 900 seconds.",
	)
	MCPAccessTTLInvalid = define(
		"mcp_access_ttl_invalid",
		"The lifetime of the MCP access token must be between 300 and 86400 seconds.",
	)
	MCPRefreshTTLInvalid = define(
		"mcp_refresh_ttl_invalid",
		"The lifetime of the MCP refresh token must be between 3600 and 31536000 seconds.",
	)
	MCPSessionTimeoutInvalid = define(
		"mcp_session_timeout_invalid",
		"The timeout of an MCP session must be between 60 and 86400 seconds.",
	)
	MCPTTLOrder = define(
		"mcp_ttl_order",
		"The MCP code must expire before the access token, and the access token before the refresh token.",
	)
	MCPAddressInvalid = define(
		"mcp_address_invalid",
		"The public MCP address must be a full address without a path, such as https://girdra.example.com.",
	)
	MCPAddressHTTPS   = define("mcp_address_https", "The public MCP address must use HTTPS.")
	MCPOriginRequired = define("mcp_origin_required", "Add at least one allowed MCP origin.")
	MCPOriginInvalid  = define(
		"mcp_origin_invalid",
		"Each allowed MCP origin must be a full address without a path, such as https://claude.ai.",
	)
	MCPOriginHTTPS = define(
		"mcp_origin_https",
		"The allowed MCP origins must use HTTPS, except on localhost.",
	)
	MCPOriginDuplicate     = define("mcp_origin_duplicate", "An allowed MCP origin appears twice.")
	StorageValueRequired   = define("storage_value_required", "S3 storage needs a value for “{field}”.")
	StorageEndpointInvalid = define("storage_endpoint_invalid", "The S3 endpoint must be a full HTTP or HTTPS URL.")
	StorageEndpointHTTPS   = define("storage_endpoint_https", "The S3 endpoint must use HTTPS.")
	StorageBucketInvalid   = define("storage_bucket_invalid", "The S3 bucket must be a name, not a path.")
	StoragePrefixInvalid   = define("storage_prefix_invalid", "The S3 prefix must not contain “..”.")
)

// Public address.
var (
	AddressIncomplete = define(
		"address_incomplete",
		"Enter a full public address without a path, such as https://girdra.example.com.",
	)
	AddressHostInvalid = define(
		"address_host_invalid",
		"The public address must contain a host name or an IPv4 address.",
	)
	AddressPortInvalid   = define("address_port_invalid", "The port of the public address is not valid.")
	AddressHTTPSRequired = define(
		"address_https_required",
		"The public address must use HTTPS. For a local network without HTTPS, set ALLOW_INSECURE_HTTP=true.",
	)
)

// Apps, calendar and notifications.
var (
	PinnedAppsLimit      = define("pinned_apps_limit", "You can pin at most {max} apps.")
	PinnedWorkflowsLimit = define("pinned_workflows_limit", "You can pin at most {max} workflows.")
	GitHubFilterTooLong  = define("github_filter_too_long", "The GitHub filter is too long.")
	CalendarListsLimit   = define("calendar_lists_limit", "A calendar subscription can contain at most {max} lists.")
	SnoozeInPast         = define("snooze_in_past", "Choose a time in the future.")
	PushEndpointInvalid  = define("push_endpoint_invalid", "This device sent an invalid notification address.")
)

// Options.
var (
	OptionTypeFixed   = define("option_type_fixed", "The type of an option cannot change.")
	OptionInUse       = define("option_in_use", "This option is still in use.")
	OptionUnavailable = define("option_unavailable", "The option “{option}” is not an active {type}.")
)

// Files.
var (
	FilesUnavailable  = define("files_unavailable", "The files are not available for now.")
	FileTypeRefused   = define("file_type_refused", "Choose a PDF, JPEG, PNG, WebP or GIF file.")
	FileRequired      = define("file_required", "Choose a file of 25 MiB or less.")
	FileStorageFailed = define("file_storage_failed", "The file storage had a problem. The API log gives the details.")
	FileEmpty         = define("file_empty", "This file is empty.")
	FileNameInvalid   = define("file_name_invalid", "Enter a valid file name.")
)

// Spaces, folders and lists.
var (
	SpaceRequired       = define("space_required", "Choose a space.")
	SpaceArchived       = define("space_archived", "This space is archived.")
	FolderArchived      = define("folder_archived", "This folder is archived.")
	FolderInOtherSpace  = define("folder_in_other_space", "This folder belongs to another space.")
	DestinationRequired = define("destination_required", "Choose a destination space or folder.")
	ListInOtherSpace    = define("list_in_other_space", "This list belongs to another space.")
	ReorderMixedPlaces  = define("reorder_mixed_places", "Only things in the same place can be reordered together.")
	PrefixMissing       = define("prefix_missing", "This list has no item prefix.")
	PrefixInvalid       = define(
		"prefix_invalid",
		"A prefix has 2 to 10 capital letters or digits and starts with a letter.",
	)
	SlugTooLong = define("slug_too_long", "This address is too long: {max} characters at most.")
	SlugInvalid = define(
		"slug_invalid",
		"An address only contains lowercase letters without accents, digits and hyphens.",
	)
	SlugLooksLikeID      = define("slug_looks_like_id", "This address looks like an identifier. Choose another one.")
	SlugTaken            = define("slug_taken", "The address “{slug}” is already used here.")
	ClosingStatusInvalid = define(
		"closing_status_invalid",
		"Choose a status of this list for the merged pull requests.",
	)
	VisibilityInvalid = define("visibility_invalid", "The visibility of the list is not valid.")
	DepthInvalid      = define("depth_invalid", "The maximum depth of sub-items is not valid.")
	ListRequired      = define("list_required", "Choose a list.")
	ListReadOnly      = define("list_read_only", "This list is read only.")
)

// Commands.
var (
	CommandInvalid         = define("command_invalid", "A command is not valid or appears twice.")
	CommandTypeRefused     = define("command_type_refused", "This action is not allowed in a command.")
	CommandTypeRequired    = define("command_type_required", "Choose the type of item to create.")
	CommandTargetRequired  = define("command_target_required", "Choose a destination for the command.")
	ShortcutInvalid        = define("shortcut_invalid", "This shortcut is not valid or is reserved.")
	ShortcutTaken          = define("shortcut_taken", "This shortcut is already used in this list.")
	ShortcutTakenElsewhere = define("shortcut_taken_elsewhere", "This shortcut is already used by another list.")
)

// Statuses.
var (
	StatusNotInList     = define("status_not_in_list", "The status “{status}” does not exist in the list “{list}”.")
	StatusesLimit       = define("statuses_limit", "A list can have at most {max} statuses.")
	StatusNameInvalid   = define("status_name_invalid", "Enter a status name of {max} characters or fewer.")
	StatusDuplicate     = define("status_duplicate", "The status “{status}” already exists.")
	StatusGroupInvalid  = define("status_group_invalid", "The group of a status must be active, done or closed.")
	StatusActiveMissing = define("status_active_missing", "This list has no active status. Add one, then try again.")
	StatusFinalMissing  = define(
		"status_final_missing",
		"This list has no done or closed status. Add one, then try again.",
	)
)

// Items.
var (
	ItemTypeRequired  = define("item_type_required", "Choose an item type.")
	ParentIsSelf      = define("parent_is_self", "An item cannot be its own parent.")
	DepthExceeded     = define("depth_exceeded", "This item would be too deep in the hierarchy.")
	ParentCycle       = define("parent_cycle", "An item cannot be placed under one of its own sub-items.")
	ParentNotFound    = define("parent_not_found", "The parent item was not found.")
	ParentUnavailable = define("parent_unavailable", "The parent item is archived or in another list.")
	SelectionInvalid  = define(
		"selection_invalid",
		"The selection is not valid. Reload the list, then try again.",
	)
	SelectionUnchanged       = define("selection_unchanged", "There is nothing to change.")
	SelectionReadOnly        = define("selection_read_only", "The selection contains an item that cannot be changed.")
	RecurringDueDateRequired = define("recurring_due_date_required", "A recurring item must keep a due date.")
	AssigneesLimit           = define("assignees_limit", "An item can have at most {max} assignees.")
	AssigneeInvalid          = define("assignee_invalid", "An assignee is not valid.")
	ChecklistsLimit          = define("checklists_limit", "An item can have at most {max} checklists.")
	ChecklistNameTooLong     = define("checklist_name_too_long", "The name of the checklist is too long.")
	ChecklistLinesLimit      = define("checklist_lines_limit", "A checklist can have at most {max} lines.")
	ChecklistLineInvalid     = define("checklist_line_invalid", "A line of the checklist is empty or too long.")
	CommentInvalid           = define("comment_invalid", "The comment is empty or too long.")
	CommentSearchTooLong     = define("comment_search_too_long", "The search is too long.")
	MentionsLimit            = define("mentions_limit", "A comment can mention at most {max} people.")
)

// Links between items.
var (
	LinkTitleTooLong   = define("link_title_too_long", "The title of the link is too long.")
	LinkTargetInvalid  = define("link_target_invalid", "Choose another item to link.")
	LinkTypeInvalid    = define("link_type_invalid", "This type of link is not available.")
	LinkDuplicate      = define("link_duplicate", "This link already exists.")
	RelationDuplicate  = define("relation_duplicate", "These items are already linked.")
	DependencyCycle    = define("dependency_cycle", "These items would block each other.")
	URLInvalid         = define("url_invalid", "Enter a full address that starts with http:// or https://.")
	URLLocal           = define("url_local", "Addresses of the local network are not allowed.")
	URLWithCredentials = define("url_with_credentials", "The address must not contain a password or an access token.")
)

// Item types and templates.
var (
	ReplacementTypeRequired    = define("replacement_type_required", "Choose another item type.")
	ReplacementTypeUnavailable = define(
		"replacement_type_unavailable",
		"The replacement type must be active in the same space.",
	)
	BaseTypeConfigured = define(
		"base_type_configured",
		"The type “task” is configured: remove it from the item types.",
	)
	ItemTemplateInvalid           = define("item_template_invalid", "The item template is not valid.")
	ItemTemplateRecurrenceInvalid = define(
		"item_template_recurrence_invalid",
		"The recurrence of the item template is not valid.",
	)
	ItemTemplateFrequencyRequired = define(
		"item_template_frequency_required",
		"Choose a frequency for the item template.",
	)
	ItemTypeInvalid = define("item_type_invalid", "The item type is not valid.")
	SpaceFixed      = define("space_fixed", "The space cannot change.")
)

// Recurrence.
var (
	RecurrenceEndBeforeStart   = define("recurrence_end_before_start", "The recurrence must end after it starts.")
	RecurrenceTimeZoneInvalid  = define("recurrence_time_zone_invalid", "The time zone of the recurrence is not valid.")
	RecurrenceWeekdayRequired  = define("recurrence_weekday_required", "Choose at least one day of the week.")
	RecurrenceMonthDayRequired = define("recurrence_month_day_required", "Choose a day of the month.")
	RecurrenceYearDayRequired  = define("recurrence_year_day_required", "Choose a day and a month.")
)

// Fields.
var (
	FieldDefinitionIncomplete = define("field_definition_incomplete", "Enter a name and a type for the field.")
	FieldTypeInvalid          = define("field_type_invalid", "This type of field is not available.")
	FieldOptionsRequired      = define("field_options_required", "Add at least one option to this field.")
	TagNameInvalid            = define("tag_name_invalid", "The name of the tag is not valid.")
	TagDuplicate              = define("tag_duplicate", "This tag appears twice.")
	FieldRelationInvalid      = define("field_relation_invalid", "The linked item of this field is not valid.")
	FieldValueTypeInvalid     = define("field_value_type_invalid", "This value does not match the type of the field.")
	NumberInvalid             = define("number_invalid", "Enter a valid number.")
	AmountInvalid             = define("amount_invalid", "Enter a valid amount.")
	DateInvalid               = define("date_invalid", "Enter a valid date.")
	OptionInvalid             = define("option_invalid", "Choose an option of the field.")
	OptionDuplicate           = define("option_duplicate", "This option appears twice.")
	FieldRelationMissing      = define("field_relation_missing", "The linked item of this field no longer exists.")
	TagInvalid                = define("tag_invalid", "Choose a tag of the list.")
	FieldUnknown              = define("field_unknown", "This field does not exist in the list.")
	FieldTagsStandard         = define("field_tags_standard", "The field “Tags” already exists in every list.")
	FieldPriorityStandard     = define("field_priority_standard", "The standard field “Priority” cannot be changed.")
	FieldTagsInvalid          = define("field_tags_invalid", "The standard field “Tags” can only hold tags.")
	TagIsDefault              = define("tag_is_default", "The tag “{tag}” is a default value.")
	TagInUse                  = define("tag_in_use", "The tag “{tag}” is still in use.")
	FieldStandardKept         = define("field_standard_kept", "A standard field cannot be archived.")
)

// Views.
var (
	ViewDensityInvalid       = define("view_density_invalid", "The density of the view is not valid.")
	ViewPlaceInvalid         = define("view_place_invalid", "The place of the view is not valid.")
	ViewTemplateNotDefault   = define("view_template_not_default", "A view template cannot be pinned or opened first.")
	ViewDefaultPlaceRequired = define("view_default_place_required", "Choose the list that opens this view first.")
	ViewProtected            = define(
		"view_protected",
		"This view is protected. Remove the protection before you change it.",
	)
	ViewStandardKept        = define("view_standard_kept", "A standard view cannot be archived.")
	ViewTypeInvalid         = define("view_type_invalid", "This type of view is not available.")
	ViewOneList             = define("view_one_list", "A view shows a single list.")
	ListDuplicate           = define("list_duplicate", "A list appears twice.")
	ViewTooLarge            = define("view_too_large", "This view has too many settings.")
	ViewTooManyColumns      = define("view_too_many_columns", "Too many columns are visible on the board.")
	ViewFilterUnsupported   = define("view_filter_unsupported", "A filter of this view is not supported.")
	ViewTooManyFilters      = define("view_too_many_filters", "This view has too many filters.")
	ViewColumnUnsupported   = define("view_column_unsupported", "A column of this view is not supported.")
	ViewSortUnsupported     = define("view_sort_unsupported", "This view cannot be sorted by this field.")
	ViewSortDuplicate       = define("view_sort_duplicate", "This view is sorted twice by the same field.")
	ViewGroupUnsupported    = define("view_group_unsupported", "This view cannot be grouped by this field.")
	ViewSubitemsUnsupported = define("view_subitems_unsupported", "This way to show sub-items is not supported.")
	ViewFilterGroupInvalid  = define("view_filter_group_invalid", "A group of filters is not valid.")
	ViewFilterGroupTooDeep  = define("view_filter_group_too_deep", "The groups of filters are nested too deeply.")
	TotalTooLarge           = define("total_too_large", "The total is too large.")
)

// Formulas.
var (
	FormulaNameRequired    = define("formula_name_required", "Enter a name and a type for the formula.")
	FormulaTooComplex      = define("formula_too_complex", "This formula is too complex.")
	FormulaTypeMismatch    = define("formula_type_mismatch", "The result of the formula does not match its type.")
	FormulaFieldUnknown    = define("formula_field_unknown", "The formula uses an unknown field.")
	FormulaConstantInvalid = define("formula_constant_invalid", "A constant of the formula is not valid.")
	FormulaConstantCents   = define("formula_constant_cents", "An amount in a formula must be a whole number of cents.")
	FormulaTypeMixed       = define("formula_type_mixed", "The formula mixes amounts with other values.")
	FormulaAmountOperation = define("formula_amount_operation", "Amounts can only be added or subtracted.")
	FormulaInvalid         = define("formula_invalid", "The formula is not valid.")
	FormulaOperatorRefused = define("formula_operator_refused", "The formula uses an operator that is not allowed.")
	FormulaValueMissing    = define("formula_value_missing", "A field of the formula has no value.")
	FormulaDivisionByZero  = define("formula_division_by_zero", "The formula divides by zero.")
	FormulaResultInvalid   = define("formula_result_invalid", "The formula does not give a valid number.")
)

// Dashboards.
var (
	DashboardIncomplete    = define("dashboard_incomplete", "Enter a name for the dashboard.")
	DashboardInvalid       = define("dashboard_invalid", "The lists or widgets of the dashboard are not valid.")
	DashboardListInvalid   = define("dashboard_list_invalid", "A list of the dashboard is missing or appears twice.")
	WidgetInvalid          = define("widget_invalid", "A widget is incomplete or appears twice.")
	WidgetFieldRequired    = define("widget_field_required", "Choose the field of the widget.")
	WidgetTypeInvalid      = define("widget_type_invalid", "This type of widget is not available.")
	WidgetNumberRequired   = define("widget_number_required", "Choose a number field for this widget.")
	WidgetBreakdownUnknown = define("widget_breakdown_unknown", "Choose another field to split the widget.")
	WidgetFormulaNumber    = define("widget_formula_number", "Only number widgets can use a formula.")
	WidgetResultInvalid    = define("widget_result_invalid", "The result of the widget is not valid.")
)

// Workflows and tools.
var (
	ToolInputRequired = define("tool_input_required", "The space and the idempotency key are required.")
	ToolUnknown       = define("tool_unknown", "This tool does not exist.")
	ToolForbidden     = define("tool_forbidden", "This tool needs an authorization that you do not have.")
	SpaceNotFound     = define("space_not_found", "Space not found.")
	SpaceUnavailable  = define("space_unavailable", "This space is not accessible.")
	RequestCanceled   = define("request_canceled", "The request was interrupted.")
	ToolFailed        = define(
		"tool_failed",
		"The tool could not run: a value is not valid or an item is not accessible.",
	)
	WorkflowNotFound = define("workflow_not_found", "Workflow not found.")
	WorkflowConflict = define("workflow_conflict", "This workflow was changed elsewhere. Reload it, then try again.")
	WorkflowInvalid  = define("workflow_invalid", "This workflow is not valid or cannot run.")
)

// Connectors.
var (
	ConnectorsUnavailable = define("connectors_unavailable", "The connectors are not available for now.")
	ConnectorNotFound     = define("connector_not_found", "Connector not found.")
	ConnectorConflict     = define(
		"connector_conflict",
		"The connector was changed elsewhere. Reload it, then try again.",
	)
	ConnectorKeyMissing = define(
		"connector_key_missing",
		"The encryption of connectors is not configured. Enter the master key in Settings, in the section about connector encryption.",
	)
	ConnectorInvalid      = define("connector_invalid", "The information of the connector is not valid.")
	GitHubFieldRequired   = define("github_field_required", "The GitHub field “{field}” is required.")
	GitHubCallbackInvalid = define("github_callback_invalid", "The GitHub callback address is not valid.")
	GitHubCallbackHTTPS   = define("github_callback_https", "The GitHub callback address must use HTTPS.")
	GitHubCallbackPath    = define(
		"github_callback_path",
		"The GitHub callback address must end with /api/sso/callback or /api/github/callback.",
	)
	GitHubCallbackDomain = define(
		"github_callback_domain",
		"The GitHub callback address must use the domain of Girdra.",
	)
)

// GitHub connection.
var (
	GitHubRepositoryRefused = define(
		"github_repository_refused",
		"This connector does not have access to this repository.",
	)
	GitHubMappingInvalid = define(
		"github_mapping_invalid",
		"The links between repositories and lists are not valid. Save them again.",
	)
	GitHubStatusMappingInvalid = define(
		"github_status_mapping_invalid",
		"The saved statuses of the repositories are not valid. Save them again.",
	)
	GitHubRulesInvalid = define(
		"github_rules_invalid",
		"The saved GitHub Actions rules are not valid. Save them again.",
	)
	GitHubRepositoryNotLinked = define(
		"github_repository_not_linked",
		"This repository is not linked to this list.",
	)
	GitHubLogUnavailable   = define("github_log_unavailable", "The GitHub log is not available for now.")
	GitHubRunsUnavailable  = define("github_runs_unavailable", "The GitHub runs are not available for now.")
	GitHubWorkflowsPending = define(
		"github_workflows_pending",
		"The workflows could not be read from GitHub yet. These runs come from the webhooks.",
	)
	GitHubUnreachable = define(
		"github_unreachable",
		"GitHub cannot be reached. These are the last runs received by webhook.",
	)
	GitHubAppKeyMissing = define(
		"github_app_key_missing",
		"This connector has no key for the GitHub App, so Girdra cannot read its permissions.",
	)
	GitHubAppKeyInvalid          = define("github_app_key_invalid", "The saved key of the GitHub App cannot be read.")
	GitHubAppUnreadable          = define("github_app_unreadable", "The GitHub App cannot be read: {reason}")
	GitHubInstallationUnreadable = define(
		"github_installation_unreadable",
		"The GitHub installation cannot be read: {reason}",
	)
	GitHubInstallationsUnavailable = define(
		"github_installations_unavailable",
		"The GitHub installations cannot be read. Try again in a moment.",
	)
	GitHubInstallationMissing = define(
		"github_installation_missing",
		"No installation of the GitHub App is accessible.",
	)
	GitHubRepositoriesUnavailable = define(
		"github_repositories_unavailable",
		"The GitHub repositories cannot be read. Try again in a moment.",
	)
	GitHubInstallationRefused = define(
		"github_installation_refused",
		"This GitHub installation is not accessible.",
	)
	GitHubOrganizationInvalid = define(
		"github_organization_invalid",
		"The name of a GitHub organization is not valid.",
	)
	UpdatesDisabled    = define("updates_disabled", "Updates from the app are not enabled on this server.")
	UpdateAgentMissing = define(
		"update_agent_missing",
		"No update agent is configured on this server: set UPDATES_AGENT_TOKEN.",
	)
	UpdateInProgress    = define("update_in_progress", "An update is already requested or running.")
	UpdateNotAvailable  = define("update_not_available", "There is no newer release to deploy.")
	UpdateStatusInvalid = define("update_status_invalid", "The update status is not valid.")
	PortalHostInvalid   = define(
		"portal_host_invalid",
		"Enter a domain name such as community.example.com, without scheme, port or path.",
	)
	PortalHostTaken   = define("portal_host_taken", "This domain already serves a portal on this instance.")
	PortalKindInvalid = define(
		"portal_kind_invalid",
		"A publication setting applies to a space, a folder or a list.",
	)
	PortalNodeInvalid       = define("portal_node_invalid", "The space, folder or list to publish is not valid.")
	PortalSelectionTooLarge = define(
		"portal_selection_too_large",
		"Too many statuses, types, fields or publication settings.",
	)
	PortalPendingNotPublishable = define(
		"portal_pending_not_publishable",
		"Requests that wait for moderation are never published.",
	)
	CommentEditWindowClosed = define(
		"comment_edit_window_closed",
		"A comment can only be changed for a few minutes after it is posted.",
	)
	PortalCaptchaFailed = define(
		"portal_captcha_failed",
		"The anti-spam check failed. Try again.",
	)
	PortalRulesURLInvalid = define(
		"portal_rules_url_invalid",
		"The address of the rules must be a plain https address.",
	)
	PortalViewInvalid = define(
		"portal_view_invalid",
		"This view cannot be shared: it must be a list, board or table view of one list.",
	)
	PortalViewUnsupported = define(
		"portal_view_unsupported",
		"This view filters or sorts on something the portal does not publish.",
	)
	PortalVotesClosed       = define("portal_votes_closed", "Votes are closed on this item.")
	PortalReactionInvalid   = define("portal_reaction_invalid", "This reaction is not available.")
	PortalCommentsClosed    = define("portal_comments_closed", "Comments are closed on this item.")
	PortalRequestNotPending = define(
		"portal_request_not_pending",
		"This request is not waiting for moderation.",
	)
	PortalPendingLocked = define(
		"portal_pending_locked",
		"A request that waits for moderation can only be accepted, rejected or merged from the moderation queue.",
	)
	PortalPendingStatusInUse = define(
		"portal_pending_status_in_use",
		"The status for moderation cannot be removed or renamed while requests wait in it or the portal accepts requests on this list.",
	)
	PortalRequestsClosed = define("portal_requests_closed", "This list does not accept requests.")
	PortalRequestInvalid = define(
		"portal_request_invalid",
		"Enter a title, and keep the description and the contact address within their limits.",
	)
	PortalRateLimited    = define("portal_rate_limited", "Too many requests. Try again later.")
	PortalSignInRequired = define("portal_sign_in_required", "Sign in with GitHub to do this.")
	PortalCursorInvalid  = define(
		"portal_cursor_invalid",
		"The page of the portal is not valid. Load the list again.",
	)
	GitHubRepositoryInvalid = define(
		"github_repository_invalid",
		"The name of a GitHub repository is not valid.",
	)
	GitHubRepositoryNotInstalled = define(
		"github_repository_not_installed",
		"The GitHub installation does not have access to a selected repository.",
	)
	GitHubRepositoryRequired   = define("github_repository_required", "Choose at least one GitHub repository.")
	GitHubConnectorUnavailable = define("github_connector_unavailable", "The GitHub connector is not available.")
	GitHubConnectorIncomplete  = define(
		"github_connector_incomplete",
		"The GitHub connector is incomplete. Check its settings.",
	)
	GitHubAuthorizationRequired = define(
		"github_authorization_required",
		"Authorize the GitHub connector before you configure it.",
	)
	GitHubTokenNotSaved = define(
		"github_token_not_saved",
		"The new GitHub token could not be saved. Try again.",
	)
	GitHubAuthorizationExpired = define(
		"github_authorization_expired",
		"The GitHub authorization has expired. Reconnect the GitHub connector in the settings.",
	)
	ReturnAddressInvalid    = define("return_address_invalid", "The return address is not valid.")
	GitHubAppCreationFailed = define(
		"github_app_creation_failed",
		"The creation of the GitHub App could not start. Try again.",
	)
	GitHubConnectionFailed = define(
		"github_connection_failed",
		"The GitHub connection could not start. Try again.",
	)
	GitHubRateLimited      = define("github_rate_limited", "The limit of GitHub calls is reached.")
	GitHubRateLimitedUntil = define(
		"github_rate_limited_until",
		"The limit of GitHub calls is reached. Girdra can try again after {time} UTC.",
	)
	GitHubPermissionMissing = define(
		"github_permission_missing",
		"The GitHub App lacks the permission “{permission}” on this repository. Add it in the settings of the App (Permissions & events), then accept it on the installation: GitHub → Settings → Applications → Installed GitHub Apps → Configure.",
	)
	GitHubAccessRefused = define(
		"github_access_refused",
		"GitHub refuses access to this repository with this account.",
	)
	GitHubRepositoryMissing = define(
		"github_repository_missing",
		"This repository does not exist or the installation of the GitHub App does not include it.",
	)
	GitHubCallFailed = define("github_call_failed", "GitHub answered with an error: {detail}")
)

// GitHub webhooks.
var (
	GitHubWebhookUnavailable       = define("github_webhook_unavailable", "The GitHub events cannot be saved for now.")
	GitHubWebhookTooLarge          = define("github_webhook_too_large", "The GitHub payload is too large.")
	GitHubWebhookHeadersMissing    = define("github_webhook_headers_missing", "GitHub headers are missing.")
	GitHubWebhookRepositoryMissing = define(
		"github_webhook_repository_missing",
		"The GitHub repository or installation is missing.",
	)
	GitHubWebhookRepositoryRefused = define(
		"github_webhook_repository_refused",
		"No active GitHub connector has access to this repository.",
	)
	GitHubWebhookSignatureInvalid = define(
		"github_webhook_signature_invalid",
		"The signature of the GitHub webhook is not valid.",
	)
	GitHubWebhookNotSaved = define("github_webhook_not_saved", "The GitHub webhook could not be saved.")
)

// GitHub links with items.
var (
	GitHubItemIDsInvalid = define("github_item_ids_invalid", "The list of item identifiers is not valid.")
	ClosingStatusMissing = define(
		"closing_status_missing",
		"The status that closes items after a pull request is no longer in the list.",
	)
	GitHubIssueNumberInvalid        = define("github_issue_number_invalid", "Enter a valid issue number.")
	GitHubIssueUnavailable          = define("github_issue_unavailable", "This GitHub issue cannot be read.")
	GitHubIssueNotCreated           = define("github_issue_not_created", "The GitHub issue could not be created.")
	GitHubLinkNotFound              = define("github_link_not_found", "GitHub link not found.")
	GitHubLinkDuplicate             = define("github_link_duplicate", "This item already has a GitHub link.")
	GitHubLinkInvalid               = define("github_link_invalid", "The GitHub link is not valid.")
	GitHubLinksUnavailable          = define("github_links_unavailable", "The GitHub links are not available for now.")
	GitHubPullRequestLinkIncomplete = define(
		"github_pull_request_link_incomplete",
		"Enter a pull request and at least one issue.",
	)
	GitHubIssueOtherRepository = define(
		"github_issue_other_repository",
		"Each issue must belong to the repository of the pull request.",
	)
	GitHubPullRequestUnavailable = define(
		"github_pull_request_unavailable",
		"This GitHub pull request cannot be read.",
	)
	GitHubPullRequestLinkDuplicate = define(
		"github_pull_request_link_duplicate",
		"This pull request is already linked to this issue.",
	)
)

// GitHub repositories, lists and rules.
var (
	GitHubMappingRepositoryInvalid = define(
		"github_mapping_repository_invalid",
		"A repository is not valid or appears twice.",
	)
	GitHubMappingRepositoryMissing = define("github_mapping_repository_missing", "The repository to save is missing.")
	GitHubStatusesRefused          = define("github_statuses_refused", "Check the statuses of {repository}: {reason}")
	GitHubRulesRefused             = define(
		"github_rules_refused",
		"Check the GitHub Actions rules of {repository}: {reason}",
	)
	ListNameRequired       = define("list_name_required", "Enter a name for the list.")
	ListsUnavailable       = define("lists_unavailable", "The lists are not available for now.")
	GitHubListWithoutSpace = define(
		"github_list_without_space",
		"The new list has no space, so the repository was not linked to it.",
	)
	GitHubListRefused     = define("github_list_refused", "This list is not available for this connector.")
	GitHubListUnavailable = define(
		"github_list_unavailable",
		"The linked list is archived or no longer available.",
	)
	GitHubStateUnsupported    = define("github_state_unsupported", "Girdra does not support this GitHub state.")
	GitHubTargetStatusMissing = define(
		"github_target_status_missing",
		"Choose the statuses of the open and closed issues.",
	)
	GitHubTargetStatusDeleted = define(
		"github_target_status_deleted",
		"A chosen status no longer exists in the list.",
	)
	GitHubRuleWorkflowRequired = define(
		"github_rule_workflow_required",
		"Choose at least one workflow, or the merge of a pull request.",
	)
	GitHubRuleWorkflowMissing = define("github_rule_workflow_missing", "A chosen workflow is no longer available.")
	GitHubRuleSourceRequired  = define("github_rule_source_required", "Choose at least one starting status.")
	GitHubRuleTargetMissing   = define("github_rule_target_missing", "The target status is not in the list.")
	GitHubRuleSourceMissing   = define("github_rule_source_missing", "A starting status is not in the list.")
	GitHubRuleSourceIsTarget  = define(
		"github_rule_source_is_target",
		"A starting status cannot also be the target status.",
	)
	GitHubRuleBackwards = define(
		"github_rule_backwards",
		"A rule can only move an item forward: the target status must come after the starting statuses.",
	)
)

// GitHub synchronization.
var (
	GitHubSyncUnavailable = define(
		"github_sync_unavailable",
		"The GitHub synchronization is not available for now.",
	)
	GitHubNoRepository    = define("github_no_repository", "This connector has no authorized repository.")
	GitHubSyncInterrupted = define("github_sync_interrupted", "The synchronization was interrupted: {reason}")
	GitHubListUnreadable  = define("github_list_unreadable", "The linked list cannot be read: {reason}")
	GitHubListArchived    = define(
		"github_list_archived",
		"The list “{list}” is archived. Link the repository to another list.",
	)
	GitHubIssueNotUpdated = define("github_issue_not_updated", "Issue #{number} was not updated: {reason}")
	GitHubIssueNotSynced  = define("github_issue_not_synced", "Issue #{number} was not synchronized: {reason}")
	GitHubListNoSpace     = define(
		"github_list_no_space",
		"The linked list has no space, so no item was created.",
	)
	GitHubItemNotCreated = define("github_item_not_created", "The item could not be created: {reason}")
	GitHubItemNotLinked  = define(
		"github_item_not_linked",
		"The item was created but could not be linked to the issue: {reason}",
	)
	GitHubItemUnreadable      = define("github_item_unreadable", "The linked item cannot be read: {reason}")
	GitHubItemArchived        = define("github_item_archived", "The linked item is archived.")
	GitHubItemListUnavailable = define(
		"github_item_list_unavailable",
		"The list of the linked item is archived or cannot be read.",
	)
	GitHubItemStatusMissing = define(
		"github_item_status_missing",
		"The status “{status}” does not exist in the list of the linked item.",
	)
	GitHubLinkNotUpdated = define(
		"github_link_not_updated",
		"The GitHub information of the item could not be saved: {reason}",
	)
	GitHubItemNotUpdated   = define("github_item_not_updated", "The linked item could not be updated: {reason}")
	GitHubRecurrenceFailed = define(
		"github_recurrence_failed",
		"The recurrence of the linked item could not continue: {reason}",
	)
	GitHubIssuesUnreadable       = define("github_issues_unreadable", "The GitHub issues cannot be read: {reason}")
	GitHubPullRequestsUnreadable = define(
		"github_pull_requests_unreadable",
		"The GitHub pull requests cannot be read: {reason}",
	)
	GitHubWorkflowsUnreadable = define(
		"github_workflows_unreadable",
		"The GitHub workflows cannot be read: {reason}",
	)
	GitHubRunsUnreadable       = define("github_runs_unreadable", "The GitHub runs cannot be read: {reason}")
	GitHubJobsUnreadable       = define("github_jobs_unreadable", "The GitHub jobs cannot be read: {reason}")
	GitHubProjectionUnreadable = define(
		"github_projection_unreadable",
		"The saved pull requests cannot be read: {reason}",
	)
	GitHubPullRequestNotSaved = define(
		"github_pull_request_not_saved",
		"Pull request #{number} could not be saved: {reason}",
	)
	GitHubReviewsUnreadable = define(
		"github_reviews_unreadable",
		"The reviews of pull request #{number} cannot be read: {reason}",
	)
	GitHubChecksUnreadable = define(
		"github_checks_unreadable",
		"The checks of pull request #{number} cannot be read: {reason}",
	)
	GitHubRunNotSaved             = define("github_run_not_saved", "A GitHub run could not be saved: {reason}")
	GitHubJobNotSaved             = define("github_job_not_saved", "A GitHub job could not be saved: {reason}")
	GitHubTransitionFailed        = define("github_transition_failed", "The item {item} could not be moved: {reason}")
	GitHubTransitionStatusMissing = define(
		"github_transition_status_missing",
		"The item {item} could not be moved: the target status is no longer in the list.",
	)
	GitHubTransitionItemMissing = define(
		"github_transition_item_missing",
		"Pull request #{number} mentions the item {item}, which does not exist.",
	)
	GitHubComparisonFailed = define(
		"github_comparison_failed",
		"GitHub could not compare the commits of the run and the pull request: {reason}",
	)
)

// Synchronization of the interface.
var (
	SyncKeyUnavailable = define("sync_key_unavailable", "The key of the local copy is not available.")
	SyncCursorInvalid  = define("sync_cursor_invalid", "The synchronization cursor is not valid.")
	SyncLimitInvalid   = define("sync_limit_invalid", "The limit must be between 1 and 500.")
	SyncCursorExpired  = define("sync_cursor_expired", "The requested history is no longer available. Reload the data.")
	SyncUnreadable     = define("sync_unreadable", "The synchronization data cannot be read.")
	SyncPreparing      = define("sync_preparing", "The data is being prepared. Try again in a moment.")
)
