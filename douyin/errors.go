package douyin

import "fmt"

// ErrorCode is the stable error identifier exposed by the SDK.
type ErrorCode string

const (
	ErrConnectionFailed      ErrorCode = "CONN_001"
	ErrConnectionTimeout     ErrorCode = "CONN_002"
	ErrConnectionInterrupted ErrorCode = "CONN_003"
	ErrConfigInvalid         ErrorCode = "CFG_001"
	ErrConfigMissing         ErrorCode = "CFG_002"
	ErrMessageSendFailed     ErrorCode = "MSG_001"
	ErrMessageFormat         ErrorCode = "MSG_002"
	ErrConversationCreate    ErrorCode = "MSG_003"
	ErrFileNotFound          ErrorCode = "FILE_001"
	ErrFileTooLarge          ErrorCode = "FILE_002"
	ErrFileFormatUnsupported ErrorCode = "FILE_003"
	ErrUploadAuthFailed      ErrorCode = "FILE_004"
	ErrUploadFailed          ErrorCode = "FILE_005"
	ErrNetwork               ErrorCode = "NET_001"
	ErrHTTP                  ErrorCode = "NET_002"
	ErrSystem                ErrorCode = "SYS_001"
	ErrThreadInterrupted     ErrorCode = "SYS_002"
	ErrAuthFailed            ErrorCode = "AUTH_001"
	ErrSessionExpired        ErrorCode = "AUTH_002"
	ErrAccessDenied          ErrorCode = "AUTH_003"
	ErrInvalidParameter      ErrorCode = "PARAM_001"
	ErrMissingParameter      ErrorCode = "PARAM_002"
	ErrConversationNotFound  ErrorCode = "BIZ_001"
	ErrMessageTooLong        ErrorCode = "BIZ_002"
	ErrRateLimitExceeded     ErrorCode = "BIZ_003"
	ErrServiceUnavailable    ErrorCode = "SVC_001"
	ErrTimeout               ErrorCode = "SVC_002"
	ErrUnknown               ErrorCode = "SVC_003"
	ErrCommentFailed         ErrorCode = "COMMENT_001"
	ErrVideoNotFound         ErrorCode = "COMMENT_002"
	ErrResponseFormat        ErrorCode = "COMMENT_003"
	ErrResponseParse         ErrorCode = "COMMENT_004"
	ErrAPI                   ErrorCode = "API_001"
	ErrParse                 ErrorCode = "API_002"
)

// Error is the SDK error type. It retains the originating error for callers
// that need to inspect network or decoding failures with errors.Is/As.
type Error struct {
	Code    ErrorCode
	Message string
	Err     error
}

func (e *Error) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.Err == nil || e.Message == "" {
		return fmt.Sprintf("%s: %s", e.Code, e.Message)
	}
	return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Err)
}

func (e *Error) Unwrap() error { return e.Err }

func newError(code ErrorCode, message string, cause error) *Error {
	return &Error{Code: code, Message: message, Err: cause}
}

func wrapError(code ErrorCode, message string, cause error) error {
	if cause == nil {
		return newError(code, message, nil)
	}
	return newError(code, message, cause)
}
