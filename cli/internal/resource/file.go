package resource

import (
	"crypto/sha256"
	"fmt"
)

func Digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
