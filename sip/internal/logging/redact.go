package logging

import (
	"regexp"
	"strings"
)

var sensitiveFragments = []string{
	"password", "passwd", "secret", "token", "private_key", "privatekey",
	"credential", "authorization", "api_key", "apikey", "master_key", "passphrase",
}

var kvPattern = regexp.MustCompile(`(?i)([A-Za-z0-9_]*(?:PASSWORD|PASSWD|SECRET|TOKEN|PRIVATE_KEY|CREDENTIAL|API_KEY|MASTER_KEY)[A-Za-z0-9_]*)\s*[=:]\s*([^\s,;]+)`)

// IsSensitiveKey 判断字段名是否可能携带敏感信息。
func IsSensitiveKey(key string) bool {
	k := strings.ToLower(key)
	for _, frag := range sensitiveFragments {
		if strings.Contains(k, frag) {
			return true
		}
	}
	return false
}

// RedactString 把 "SMTP_PASSWORD=xxx" 之类的键值对替换为 ***。
func RedactString(s string) string {
	return kvPattern.ReplaceAllString(s, "$1=***")
}

// RedactValue 脱敏单个值。
func RedactValue(v any) any {
	switch x := v.(type) {
	case string:
		return RedactString(x)
	case []string:
		out := make([]string, len(x))
		for i, s := range x {
			out[i] = RedactString(s)
		}
		return out
	}
	return v
}

// RedactAttrs 脱敏 slog 键值对。
func RedactAttrs(attrs ...any) []any {
	out := make([]any, 0, len(attrs))
	for i := 0; i+1 < len(attrs); i += 2 {
		key, _ := attrs[i].(string)
		if IsSensitiveKey(key) {
			out = append(out, key, "***")
			continue
		}
		out = append(out, key, RedactValue(attrs[i+1]))
	}
	if len(attrs)%2 == 1 {
		out = append(out, RedactValue(attrs[len(attrs)-1]))
	}
	return out
}
