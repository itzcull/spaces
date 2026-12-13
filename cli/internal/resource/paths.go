package resource

import (
	"fmt"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf16"
)

func PathKey(relative string) string {
	return norm.NFD.String(cases.Fold().String(relative))
}

func SafePath(p string) bool {
	if p == "." || !filepath.IsLocal(p) || filepath.Clean(p) != p || strings.IndexFunc(p, unicode.IsControl) >= 0 {
		return false
	}
	for _, part := range strings.Split(PathKey(p), "/") {
		switch part {
		case ".git", ".spaces", "space.json":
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
