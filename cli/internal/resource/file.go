package resource

import (
	"crypto/sha256"
	"fmt"
)

func Digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func FileAction(desired string, current []byte, saved string) string {
	if desired == string(current) {
		return ""
	}
	if Digest(current) == saved {
		return "update"
	}
	return "conflict"
}
