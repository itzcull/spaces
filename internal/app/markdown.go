package app

import (
	"bytes"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
	"go.yaml.in/yaml/v3"
)

func frontMatter(data []byte) (map[string]any, []byte, bool) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	first, rest, _ := bytes.Cut(data, []byte("\n"))
	if !delimiter(first) {
		return nil, data, true
	}
	for body := rest; len(body) > 0; {
		line, after, _ := bytes.Cut(body, []byte("\n"))
		if delimiter(line) {
			var fields map[string]any
			err := yaml.Unmarshal(rest[:len(rest)-len(body)], &fields)
			return fields, after, err == nil
		}
		body = after
	}
	return nil, nil, false
}

func delimiter(line []byte) bool {
	return string(bytes.TrimRight(line, " \t\r")) == "---"
}

func headings(body []byte) map[string]bool {
	names := map[string]bool{}
	doc := goldmark.DefaultParser().Parse(text.NewReader(body))
	var visit func(ast.Node)
	visit = func(parent ast.Node) {
		for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
			if h, ok := n.(*ast.Heading); ok {
				names[strings.TrimSpace(string(h.Lines().Value(body)))] = true
			} else if n.Type() == ast.TypeBlock {
				visit(n)
			}
		}
	}
	visit(doc)
	return names
}

func (r *requirements) check(path string, data []byte) []FileFinding {
	if r == nil {
		return nil
	}
	var findings []FileFinding
	fields, body, valid := frontMatter(data)
	if !valid {
		findings = append(findings, FileFinding{Path: path, Reason: "invalid_metadata"})
	} else {
		for _, name := range r.Fields {
			if _, ok := fields[name]; !ok {
				findings = append(findings, FileFinding{Path: path, Reason: "missing_field", Name: name})
			}
		}
	}
	if len(r.Sections) > 0 {
		found := headings(body)
		for _, name := range r.Sections {
			if !found[name] {
				findings = append(findings, FileFinding{Path: path, Reason: "missing_section", Name: name})
			}
		}
	}
	return findings
}
