package resource

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf16"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

const Declaration = "spaces.json"

func PathKey(relative string) string {
	return norm.NFD.String(cases.Fold().String(relative))
}

var drivePath = regexp.MustCompile(`^[a-zA-Z]:/`)

func SafePath(p string) bool {
	if p == "." || strings.Contains(p, "\\") || drivePath.MatchString(p) || !filepath.IsLocal(p) || filepath.Clean(p) != p {
		return false
	}
	if strings.IndexFunc(p, unicode.IsControl) >= 0 {
		return false
	}
	for _, part := range strings.Split(PathKey(p), "/") {
		switch part {
		case ".git", ".spaces", Declaration:
			return false
		}
	}
	return true
}

// Old checkout keys and tree fingerprints hash Python's ASCII JSON, including its spaces.
func Quoted(text string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range text {
		switch r {
		case '"', '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r >= 32 && r < 127 {
				b.WriteRune(r)
			} else {
				for _, u := range utf16.Encode([]rune{r}) {
					fmt.Fprintf(&b, "\\u%04x", u)
				}
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}
