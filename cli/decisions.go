package main

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

//go:embed templates/decision.md
var defaultDecision string

type decision struct {
	ID          string `json:"id"`
	Path        string `json:"path"`
	Title       string `json:"title"`
	Date        string `json:"date"`
	Status      string `json:"status"`
	Supersedes  string `json:"supersedes,omitempty"`
	Replacement string `json:"supersededBy,omitempty"`
	Text        string `json:"text,omitempty"`
	mode        os.FileMode
}

var header = regexp.MustCompile(`^---\nDecision: ([0-9]+)\nTitle: ([^\n]+)\nDate: ([0-9-]+)\nStatus: (Proposed|Accepted|Superseded)\nSupersedes: ([0-9]*)\nSuperseded by: ([0-9]*)\n---\n`)
var numberedMarkdown = regexp.MustCompile(`^([0-9]{3,})-.+\.md$`)
var separator = regexp.MustCompile(`[^\pL\pN]+`)

func slug(title string) string {
	return strings.Trim(separator.ReplaceAllString(strings.ToLower(title), "-"), "-")
}

func (c *config) decisionTemplate(root string) (string, error) {
	source := c.Conventions.Decisions.Template
	if source == "builtin:decision" {
		return defaultDecision, nil
	}
	p := strings.TrimPrefix(source, "./")
	if !safePath(p) {
		return "", fmt.Errorf("unsafe decision template")
	}
	info, err := checked(root, p)
	if err != nil || info == nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("missing or unsafe decision template: %s", p)
	}
	b, err := os.ReadFile(filepath.Join(root, p))
	if err != nil {
		return "", err
	}
	body := string(b)
	if !strings.Contains(body, "{number}") || !strings.Contains(body, "{title}") {
		return "", fmt.Errorf("template requires {number} and {title}")
	}
	return body, nil
}

func (d decision) render(body string) string {
	return fmt.Sprintf("---\nDecision: %s\nTitle: %s\nDate: %s\nStatus: %s\nSupersedes: %s\nSuperseded by: %s\n---\n%s", d.ID, d.Title, d.Date, d.Status, d.Supersedes, d.Replacement, body)
}

func decisions(root, dir string) (map[int]decision, error) {
	records := map[int]decision{}
	info, err := checked(root, dir)
	if err != nil || info == nil {
		return records, err
	}
	entries, err := os.ReadDir(filepath.Join(root, dir))
	if err != nil {
		return nil, err
	}
	for _, item := range entries {
		if !strings.HasSuffix(item.Name(), ".md") || item.IsDir() {
			continue
		}
		p := filepath.Join(dir, item.Name())
		info, err := checked(root, p)
		if err != nil || info == nil || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("unsafe decision: %s", p)
		}
		data, err := os.ReadFile(filepath.Join(root, p))
		if err != nil {
			return nil, err
		}
		text := string(data)
		if !strings.HasPrefix(text, "---\nDecision:") {
			match := numberedMarkdown.FindStringSubmatch(item.Name())
			if match == nil {
				continue
			}
			n, err := strconv.Atoi(match[1])
			if err != nil {
				return nil, fmt.Errorf("invalid decision number: %s", p)
			}
			if n == 0 {
				continue
			}
			if other, ok := records[n]; ok {
				return nil, fmt.Errorf("duplicate decision %d: %s and %s", n, p, other.Path)
			}
			records[n] = decision{ID: match[1], Path: p, Title: item.Name(), Status: "Legacy", Text: text}
			continue
		}
		fields := header.FindStringSubmatch(text)
		if fields == nil {
			return nil, fmt.Errorf("invalid decision metadata: %s", p)
		}
		n, err := strconv.Atoi(fields[1])
		if err != nil || n <= 0 || fields[1] != fmt.Sprintf("%03d", n) {
			return nil, fmt.Errorf("invalid decision ID: %s", p)
		}
		if other, ok := records[n]; ok {
			return nil, fmt.Errorf("duplicate decision %d: %s and %s", n, p, other.Path)
		}
		records[n] = decision{ID: fields[1], Path: p, Title: fields[2], Date: fields[3], Status: fields[4], Supersedes: fields[5], Replacement: fields[6], Text: text, mode: info.Mode().Perm()}
	}
	return records, nil
}

func (o options) decision(root string, c *config) error {
	dir := c.Layout["decisions"]
	records, err := decisions(root, dir)
	if err != nil {
		return err
	}
	ids := sortedKeys(records)
	switch o.command {
	case "decision list":
		for _, id := range ids {
			d := records[id]
			d.Text = ""
			o.emit(d, strings.Join([]string{d.ID, d.Status, d.Title, d.Path}, " "))
		}
		return nil
	case "decision create":
		title := strings.TrimSpace(o.args[0])
		if strings.ContainsAny(title, "/\\") {
			return fmt.Errorf("decision title contains a slash; use a hyphen instead")
		}
		if slug(title) == "" || strings.IndexFunc(title, unicode.IsControl) >= 0 {
			return fmt.Errorf("invalid decision title")
		}
		next := 1
		if len(ids) > 0 {
			next = ids[len(ids)-1] + 1
		}
		if next <= 0 {
			return fmt.Errorf("decision number exhausted")
		}
		body, err := c.decisionTemplate(root)
		if err != nil {
			return err
		}
		d := decision{ID: fmt.Sprintf("%03d", next), Title: title, Date: time.Now().Format(time.DateOnly), Status: "Proposed"}
		render := strings.NewReplacer("{title}", title, "{number}", d.ID, "{date}", d.Date, "{slug}", slug(title))
		d.Path = filepath.Join(dir, render.Replace(c.Conventions.Decisions.Filename))
		if _, err := checked(root, d.Path); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Join(root, dir), os.ModePerm); err != nil {
			return err
		}
		if err := createFile(filepath.Join(root, d.Path), []byte(d.render(render.Replace(body)))); err != nil {
			return err
		}
		o.emit(d, d.ID+" "+d.Path)
		o.out.Data = d
		return nil
	}
	n, _ := strconv.Atoi(o.args[0])
	old, ok := records[n]
	if !ok {
		return fmt.Errorf("unknown decision: %s", o.args[0])
	}
	if o.command == "decision show" {
		if o.json {
			o.data(old)
		} else {
			o.data(old.Text)
		}
		return nil
	}
	num, _ := strconv.Atoi(o.with)
	next, ok := records[num]
	if !ok || num == n {
		return fmt.Errorf("specify a distinct existing decision with --with")
	}
	if old.Status == "Legacy" || next.Status == "Legacy" {
		return fmt.Errorf("preserve legacy decisions; review and add metadata before linking")
	}
	if old.Replacement == next.ID && next.Supersedes == old.ID {
		return nil
	}
	if old.Status == "Superseded" || next.Status == "Superseded" || old.Replacement != "" || next.Supersedes != "" {
		return fmt.Errorf("conflicting or circular replacement")
	}
	old.Status = "Superseded"
	old.Replacement = next.ID
	next.Supersedes = old.ID
	update := func(d decision) error {
		path := filepath.Join(root, d.Path)
		data, err := os.ReadFile(path)
		if err != nil || string(data) != d.Text {
			return fmt.Errorf("decision changed: %s", d.Path)
		}
		return replace(path, []byte(d.render(d.Text[header.FindStringIndex(d.Text)[1]:])), d.mode)
	}
	if err := update(old); err != nil {
		return err
	}
	if err := update(next); err != nil {
		path := filepath.Join(root, old.Path)
		if restore := replace(path, []byte(old.Text), old.mode); restore != nil {
			return fmt.Errorf("restore %s from backup: %w", old.Path, restore)
		}
		return err
	}
	o.data(old.ID + " superseded by " + next.ID)
	return nil
}
