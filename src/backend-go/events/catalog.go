package events

// Kind is the JSON type a property may hold. There is no free text: a
// property never carries message text, answers, reasons or passwords
// (PRD p.35, EVT).
type Kind int

const (
	KindString Kind = iota + 1 // a short code or an ID, never free text
	KindBool
	KindInt
	KindFloat
	KindStrings // a list of codes, e.g. the names of the fields changed
)

// Event names (PRD p.36–38, the event catalog).
const (
	UserLoggedIn          = "user_logged_in"
	UserLoginFailed       = "user_login_failed"
	UserLoggedOut         = "user_logged_out"
	PasswordChanged       = "password_changed"
	RegistrationSubmitted = "registration_submitted"
	RegistrationApproved  = "registration_approved"
	RegistrationRejected  = "registration_rejected"
	UserCreated           = "user_created"
	UserDeactivated       = "user_deactivated"
	UserReactivated       = "user_reactivated"
	PasswordResetByAdmin  = "password_reset_by_admin"

	ClassCreated            = "class_created"
	ClassCopied             = "class_copied"
	InvitationCodeGenerated = "invitation_code_generated"
	ClassJoined             = "class_joined"
	ClassJoinFailed         = "class_join_failed"
	StudentRemoved          = "student_removed"

	TaskCreated         = "task_created"
	TaskUpdated         = "task_updated"
	TaskDeleted         = "task_deleted"
	TaskOpened          = "task_opened"
	ChatStarted         = "chat_started"
	MessageSent         = "message_sent"
	TutorReplyCompleted = "tutor_reply_completed"
	TutorReplyFailed    = "tutor_reply_failed"
	TutorReplyStopped   = "tutor_reply_stopped"
	TaskCompleted       = "task_completed"
	TaskEnded           = "task_ended"

	MaterialUploaded   = "material_uploaded"
	MaterialDownloaded = "material_downloaded"

	ClassificationQueued  = "classification_queued"
	ClassificationReady   = "classification_ready"
	ClassificationFailed  = "classification_failed"
	ClassificationRevised = "classification_revised"

	LiteracyStarted    = "literacy_started"
	LiteracySubmitted  = "literacy_submitted"
	EssayGraded        = "essay_graded"
	EssayGradingFailed = "essay_grading_failed"
	EssayRevised       = "essay_revised"

	ProviderAdded  = "provider_added"
	ProviderTested = "provider_tested"
	SettingsSaved  = "settings_saved"
	PromptUpdated  = "prompt_updated"
)

// Shared property shapes.
var (
	accountProps = map[string]Kind{"by_admin": KindString, "target_user_id": KindString}
	taskProps    = map[string]Kind{"has_image": KindBool, "has_due_date": KindBool, "agent_visibility": KindString}
	replyFailure = map[string]Kind{"provider_type": KindString, "error_code": KindString}
	fileProps    = map[string]Kind{"file_type": KindString, "size_bucket": KindString}
	byRole       = map[string]Kind{"by_role": KindString}
)

// Catalog is every event the platform records and the properties each may
// carry, as the PRD lists them. by_admin is the acting admin's user ID;
// target_user_id names the account an admin acted on (PRD: "Key
// properties", so the list is the minimum, not a ceiling).
var Catalog = map[string]map[string]Kind{
	UserLoggedIn:          {"role": KindString},
	UserLoginFailed:       {"reason": KindString},
	UserLoggedOut:         {"session_minutes": KindInt},
	PasswordChanged:       {"forced": KindBool},
	RegistrationSubmitted: {"requested_role": KindString},
	RegistrationApproved:  merge(accountProps, map[string]Kind{"final_role": KindString}),
	RegistrationRejected:  accountProps,
	UserCreated:           merge(accountProps, map[string]Kind{"role": KindString, "source": KindString}),
	UserDeactivated:       accountProps,
	UserReactivated:       accountProps,
	PasswordResetByAdmin:  accountProps,

	ClassCreated:            byRole,
	ClassCopied:             merge(byRole, map[string]Kind{"source_class_id": KindString}),
	InvitationCodeGenerated: byRole,
	ClassJoined:             {"class_state": KindString},
	ClassJoinFailed:         {"reason": KindString},
	StudentRemoved:          byRole,

	TaskCreated:         taskProps,
	TaskUpdated:         taskProps,
	TaskDeleted:         taskProps,
	TaskOpened:          {"status": KindString},
	ChatStarted:         {"task_id": KindString},
	MessageSent:         {"length_bucket": KindString, "has_image": KindBool},
	TutorReplyCompleted: {"first_token_ms": KindInt, "total_ms": KindInt},
	TutorReplyFailed:    replyFailure,
	TutorReplyStopped:   replyFailure,
	TaskCompleted:       {"prompts": KindInt, "minutes_active": KindInt},
	TaskEnded:           {"chats_locked": KindInt},

	MaterialUploaded:   fileProps,
	MaterialDownloaded: fileProps,

	ClassificationQueued:  {"trigger": KindString},
	ClassificationReady:   {"level": KindString, "seconds_since_queued": KindInt, "prompt_version": KindInt},
	ClassificationFailed:  {"attempts": KindInt, "error_code": KindString},
	ClassificationRevised: {"from_level": KindString, "to_level": KindString},

	LiteracyStarted:    {},
	LiteracySubmitted:  {"minutes": KindInt},
	EssayGraded:        {"score": KindInt, "attempts": KindInt},
	EssayGradingFailed: {"attempts": KindInt},
	EssayRevised:       {"from_score": KindInt, "to_score": KindInt},

	ProviderAdded:  {"provider_type": KindString},
	ProviderTested: {"provider_type": KindString, "result": KindString},
	SettingsSaved:  {"fields_changed": KindStrings},
	PromptUpdated:  {"prompt": KindString, "version": KindInt},
}

func merge(maps ...map[string]Kind) map[string]Kind {
	out := map[string]Kind{}
	for _, m := range maps {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}

// Values of the coded properties.
const (
	LoginWrongPassword = "wrong_password"
	LoginDeactivated   = "deactivated" // the SUSPENDED state (PRD: Deactivated, D-038)
	LoginPending       = "pending"
	LoginRejected      = "rejected"
	LoginUnknownEmail  = "unknown_email"

	JoinInvalidCode = "invalid_code"
	JoinExpiredCode = "expired_code"
	JoinClassEnded  = "class_ended"

	TriggerCompleteTask   = "complete_task"
	TriggerEndedTaskCheck = "ended_task_check"

	SourceForm = "form"
	SourceCSV  = "csv"

	PromptICAP  = "icap"
	PromptEssay = "essay"

	ResultOK     = "ok"
	ResultFailed = "failed"

	ReplyTimeout       = "timeout"
	ReplyProviderError = "provider_error"
	ReplyClientGone    = "client_gone"
)

// Codes closes the value set of the coded properties that Validate checks
// value by value. A property named like content (reason, prompt) is
// allowed only with a closed set, so it can never carry free text.
var Codes = map[string]map[string][]string{
	UserLoginFailed:      {"reason": {LoginWrongPassword, LoginDeactivated, LoginPending, LoginRejected, LoginUnknownEmail}},
	ClassJoinFailed:      {"reason": {JoinInvalidCode, JoinExpiredCode, JoinClassEnded}},
	PromptUpdated:        {"prompt": {PromptICAP, PromptEssay}},
	ProviderTested:       {"result": {ResultOK, ResultFailed}},
	UserCreated:          {"source": {SourceForm, SourceCSV}},
	ClassificationQueued: {"trigger": {TriggerCompleteTask, TriggerEndedTaskCheck}},
	MessageSent:          {"length_bucket": lengthBuckets()},
	TutorReplyFailed:     {"error_code": {ReplyTimeout, ReplyProviderError}},
	TutorReplyStopped:    {"error_code": {ReplyClientGone}},
	MaterialUploaded:     {"size_bucket": sizeBuckets()},
	MaterialDownloaded:   {"size_bucket": sizeBuckets()},
}
