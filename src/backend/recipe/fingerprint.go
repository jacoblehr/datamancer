package recipe

import (
	"crypto/sha256"
	"fmt"

	"datamancer/src/backend/domain"
)

// Fingerprint is the SHA-256 of the workflow's recipe text, the value a run
// records as its provenance recipeSha256. A run whose fingerprint differs
// from the workflow's current one ran an earlier recipe. It is empty when
// the workflow cannot be encoded.
func Fingerprint(wf *domain.Workflow) string {
	text, err := Encode(wf)
	if err != nil {
		return ""
	}
	return TextFingerprint(text)
}

// TextFingerprint is the SHA-256 of recipe text, in lower-case hex.
func TextFingerprint(text string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(text)))
}
