package alert

import (
	"crypto/sha256"
	"encoding/hex"

	"sip/internal/model"
)

// Fingerprint 生成同一问题的稳定标识：host|item|instance|rule。
func Fingerprint(hostID string, key model.ItemKey, instance, ruleID string) string {
	sum := sha256.Sum256([]byte(hostID + "|" + string(key) + "|" + instance + "|" + ruleID))
	return hex.EncodeToString(sum[:])
}
