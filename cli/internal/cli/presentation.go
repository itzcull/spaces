package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/itzcull/spaces/internal/app"
	"github.com/rogpeppe/go-internal/diff"
)

type result struct {
	Phase        string `json:"phase,omitempty"`
	Outcome      string `json:"outcome"`
	Recovery     string `json:"recovery,omitempty"`
	Details      any    `json:"details,omitempty"`
	changed      bool
	NotProcessed []string        `json:"notProcessed,omitempty"`
	ErrorCode    app.FailureCode `json:"errorCode,omitempty"`
	Retryable    bool            `json:"retryable,omitempty"`
	Code         int             `json:"code"`
	Error        string          `json:"error,omitempty"`
	Root         string          `json:"root,omitempty"`
	Source       string          `json:"source,omitempty"`
	Data         any             `json:"data,omitempty"`
	Items        []any           `json:"items"`
}

var recoveryActions = map[app.FailureCode]string{
	app.ResourceConflict: "review_local_changes", app.MigrationEndpoint: "review_endpoints",
	app.MigrationHistory: "review_history", app.RollbackBlocked: "preserve_edits",
	app.InvalidDecision: "review_decision_ids", app.InvalidDecisionLink: "review_decision_links",
	app.InvalidSelector: "correct_selector", app.LockBusy: "wait_and_recheck",
	app.RepoFetch: "verify_remote_branch", app.ChildConflict: "review_child_ownership",
	app.RepoClone: "verify_remote_branch", app.RepoIgnoredConflict: "preserve_ignored_file", app.SkillFetch: "verify_skill_source",
}

func (r *result) finish(code int, err error) {
	r.Code = code
	r.Outcome = "success"
	if code == 1 {
		r.Outcome = "drift"
	}
	if err == nil {
		return
	}
	r.Code = 2
	r.Outcome = "failure"
	if r.changed {
		r.Outcome = "partial"
	}
	var conflict *app.PathConflict
	var endpoint *app.EndpointConflict
	var preflight *app.PreflightError
	if r.Phase == "" && errors.As(err, &preflight) {
		r.Phase = "preflight"
	}
	var update *app.UpdateConflict
	var child *app.ChildLocationError
	switch {
	case errors.As(err, &child):
		r.Root = child.Path
		r.Details = map[string]string{"path": child.Path}
	case errors.As(err, &update) && !update.IsChildSpace():
		r.Details = map[string]string{"path": update.Path, "conflictPath": update.ConflictPath}
	case errors.As(err, &conflict):
		r.Details = map[string]string{"path": conflict.Path}
	case errors.As(err, &endpoint):
		r.Details = endpoint.Move
	}
	r.Error = err.Error()
	r.ErrorCode = app.FailureCodeOf(err)
	r.Recovery = recoveryActions[r.ErrorCode]
	if r.Recovery == "" {
		r.Recovery = "inspect_failure"
	}
	r.Retryable = r.ErrorCode == app.LockBusy
}

func (o options) render(report *app.Report) result {
	r := result{Root: report.Root, Source: report.Source, Phase: report.Phase, changed: report.Changed, NotProcessed: report.NotProcessed, Data: report.Data, Items: []any{}}
	for _, item := range report.Items {
		if child, ok := item.(*app.Report); ok {
			if !o.json {
				fmt.Println(child.Root)
			}
			nested := o.render(child)
			r.Items = append(r.Items, nested)
			if !o.json && child.Err != nil {
				fmt.Println("failed", child.Root)
			}
			continue
		}
		value, line := o.present(item, report.Root)
		if o.json {
			r.Items = append(r.Items, value)
		} else if line != "" {
			fmt.Println(line)
		}
	}
	if !o.json && report.Data != nil {
		o.printData(report)
	}
	code := 0
	if report.Drift {
		code = 1
	}
	r.finish(code, report.Err)
	return r
}

func (o options) printData(report *app.Report) {
	switch v := report.Data.(type) {
	case app.RollbackResult:
		for _, path := range v.Restored {
			fmt.Println("restored", path)
		}
		if report.Err == nil {
			fmt.Printf("rolled back v%d\n", v.Version)
		}
	case app.Decision:
		if o.Command == "decision show" {
			fmt.Println(v.ID, v.Path)
			fmt.Println(v.Text)
		}
	case map[string][]string:
	// Completed moves are part of the failure receipt only.
	case string:
		fmt.Println(v)
	default:
		if o.Command == "adopt" && o.DryRun {
			fmt.Println("Preview only:", report.Root)
			return
		}
		b, _ := json.MarshalIndent(v, "", "  ")
		fmt.Println(string(b))
	}
}

func (o options) present(item any, root string) (any, string) {
	switch v := item.(type) {
	case app.ResourceFinding:
		m := map[string]string{"path": v.Path, "status": v.Status}
		if v.Action != "" {
			m["action"] = v.Action
			if !o.json {
				fmt.Fprintf(os.Stderr, "Deferred %s %s; review with spaces plan at %s\n", v.Action, v.Path, root)
			}
			return m, ""
		}
		line := v.Status + " " + v.Path
		if v.Status == "conflict" {
			m["reason"] = "unsafe path, unmanaged content or local edits"
		}
		if o.diff && (v.Status == "create" || v.Status == "update") {
			m["diff"] = string(diff.Diff("current/"+v.Path, v.Current, "proposed/"+v.Path, []byte(v.Proposed)))
			line += "\n" + strings.TrimSuffix(m["diff"], "\n")
		}
		if v.Status == "retained" {
			line += " (not in the selected skill; review manually)"
		}
		return m, line
	case app.RegisteredSpace:
		return map[string]string{"name": v.Name, "path": v.Path}, v.Name + " " + v.Path
	case app.SpaceNode:
		line := v.Name + " " + v.Path
		if v.Missing {
			if o.Command != "list" {
				line = "missing child " + v.Path
			} else {
				line += " missing"
			}
		}
		return v, line
	case app.CheckoutFinding:
		return v, checkoutText(v)
	case app.SkillFinding:
		return map[string]string{"name": v.Name, "source": v.Source, "ref": v.Ref, "path": v.Path, "status": v.Status}, v.Name + " " + v.Source + " " + v.Ref + " " + v.Status
	case app.Decision:
		if o.Command == "decision create" {
			return v, v.ID + " " + v.Path
		}
		return v, strings.Join([]string{v.ID, v.Status, v.Title, v.Path}, " ")
	case app.Adoption:
		return map[string]string{"resource": v.Resource, "path": v.Path, "origin": v.Origin}, fmt.Sprintf("%s -> %s (%s)", v.Resource, v.Path, v.Origin)
	case app.Difference:
		return v, strings.Join([]string{v.Kind, v.Key, v.Before, "->", v.After}, " ")
	case app.AmbiguousChange:
		return map[string]string{"kind": "ambiguous"}, "ambiguous identity change; review manually"
	case app.PlannedMove:
		m := map[string]string{"from": v.From, "to": v.To}
		if v.Definition != "" {
			m["definition"] = v.Definition
		}
		return m, fmt.Sprintf("move v%d %s -> %s", v.Version, v.From, v.To)
	case app.ReviewReferences:
		return map[string]string{"status": "review_references"}, "Review the references from migration plan. Check does not validate Markdown links."
	case app.Reference:
		return map[string]any{"referrer": v.Referrer, "target": v.Target, "line": v.Line, "column": v.Column, "reason": "relative link changes"}, fmt.Sprintf("review reference %s:%d:%d -> %s", v.Referrer, v.Line, v.Column, v.Target)
	case app.MigrationStatus:
		m := map[string]any{"version": v.Version, "name": v.Name, "status": v.Status, "rollback": v.Rollback}
		line := fmt.Sprintf("%03d %s %s rollback=%t", v.Version, v.Name, v.Status, v.Rollback)
		if v.Reason != "" {
			m["rollbackReason"] = v.Reason
			line += ": " + v.Reason
		}
		if v.Transition != nil {
			m["transition"] = v.Transition
			b, _ := json.MarshalIndent(v.Transition, "", "  ")
			line += "\n" + string(b) + "\n"
		}
		return m, line
	case app.Diagnostic:
		return map[string]string{"path": v.Path, "severity": v.Severity, "reason": v.Reason, "action": v.Action}, v.Severity + " " + v.Path + ": " + v.Reason + "; " + v.Action
	default:
		panic(fmt.Sprintf("unhandled finding %T", item))
	}
}

func checkoutText(p app.CheckoutFinding) string {
	switch p.Status {
	case "":
		return strings.Join([]string{p.Name, p.Path, p.URL, p.Branch, p.Description, p.Purpose}, " ")
	case "deferred":
		return "deferred " + p.Path + " (repository not checked)"
	case "not_processed":
		return "not processed " + p.Path
	case "failed":
		return "failed " + p.Path
	}
	line := p.Status + " " + p.Path
	switch {
	case p.Status == "dirty":
		if p.Tracked {
			line += " (tracked)"
		}
		if p.Untracked {
			line += " (untracked)"
		}
		if p.Skipped {
			line += " (skipped)"
		}
	case strings.EqualFold(p.ConflictPath, "space.json"):
		line += " (incoming space declaration; manage separately)"
	case p.ConflictPath != "":
		line += fmt.Sprintf(" (preserve ignored file %q before retrying)", p.ConflictPath)
	case p.MayFastForward:
		line += " (offline preview; sync may fast-forward)"
	case p.Skipped:
		line += " (skipped)"
	case p.Status == "advanced":
		line += " " + p.Before + " -> " + p.After
	}
	return line
}
