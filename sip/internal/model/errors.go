package model

import "fmt"

// CollectErrorKind 采集错误分类（design §2.2.2）。
type CollectErrorKind string

const (
	KindNone            CollectErrorKind = ""
	KindTimeout         CollectErrorKind = "timeout"
	KindUnreachable     CollectErrorKind = "unreachable"
	KindAuth            CollectErrorKind = "auth"
	KindPermission      CollectErrorKind = "permission"
	KindBadData         CollectErrorKind = "bad_data"
	KindHostKeyMismatch CollectErrorKind = "hostkey_mismatch"
	KindWinNoSSHD       CollectErrorKind = "win_no_sshd"
	KindOSUnsupported   CollectErrorKind = "os_unsupported"
)

// 错误码常量（design §2.2.2 错误码表）。
const (
	CodeTimeout           = "E_TIMEOUT"
	CodeUnreachable       = "E_UNREACHABLE"
	CodeAuth              = "E_AUTH"
	CodePermission        = "E_PERMISSION"
	CodeBadData           = "E_BAD_DATA"
	CodeHostKeyMismatch   = "E_HOSTKEY_MISMATCH"
	CodeWinNoSSHD         = "E_WIN_NO_SSHD"
	CodeOSUnsupported     = "E_OS_UNSUPPORTED"
	CodeStoreWrite        = "E_STORE_WRITE"
	CodeStoreBusy         = "E_STORE_BUSY"
	CodeInternal          = "E_INTERNAL"
	CodeConfigMissing     = "E_CONFIG_MISSING"
	CodeConfigSyntax      = "E_CONFIG_SYNTAX"
	CodeConfigRequired    = "E_CONFIG_REQUIRED"
	CodeConfigInvalid     = "E_CONFIG_INVALID_VALUE"
	CodeExportUnsupported = "E_EXPORT_UNSUPPORTED"
	CodeNotifyNoChannel   = "E_NOTIFY_NO_CHANNEL"
	CodePortInUse         = "E_PORT_IN_USE"
	CodeDirPermission     = "E_DIR_PERMISSION"
)

// CollectError 携带分类、错误码与脱敏后的细节。
type CollectError struct {
	Kind   CollectErrorKind
	Code   string
	Detail string
	Err    error
}

func (e *CollectError) Error() string {
	if e == nil {
		return ""
	}
	if e.Detail != "" {
		return fmt.Sprintf("%s: %s", e.Code, e.Detail)
	}
	if e.Err != nil {
		return fmt.Sprintf("%s: %v", e.Code, e.Err)
	}
	return e.Code
}

func (e *CollectError) Unwrap() error { return e.Err }

// Retryable 仅网络类错误可重试（spec 4.2.2、design §5.5）。
func (e *CollectError) Retryable() bool {
	if e == nil {
		return false
	}
	return e.Kind == KindTimeout || e.Kind == KindUnreachable
}

// ErrorForKind 构造带标准错误码的 CollectError。
func ErrorForKind(kind CollectErrorKind, detail string) *CollectError {
	code := CodeBadData
	switch kind {
	case KindTimeout:
		code = CodeTimeout
	case KindUnreachable:
		code = CodeUnreachable
	case KindAuth:
		code = CodeAuth
	case KindPermission:
		code = CodePermission
	case KindBadData:
		code = CodeBadData
	case KindHostKeyMismatch:
		code = CodeHostKeyMismatch
	case KindWinNoSSHD:
		code = CodeWinNoSSHD
	case KindOSUnsupported:
		code = CodeOSUnsupported
	}
	return &CollectError{Kind: kind, Code: code, Detail: detail}
}

// IsCollectError 用于 errors.As 的便捷判断。
func IsCollectError(err error) (*CollectError, bool) {
	ce, ok := err.(*CollectError)
	return ce, ok
}
