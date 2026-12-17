package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/itzcull/spaces/internal/app"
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
	app.InvalidSelector: "correct_selector", app.LockBusy: "wait_and_recheck",
	app.ChildConflict: "review_child_ownership", app.InvalidImport: "review_import",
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
	var imported *app.ImportError
	switch {
	case errors.As(err, &imported):
		r.Details = map[string]string{"source": imported.Source, "chain": imported.Chain, "reason": imported.Unwrap().Error()}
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
		value, line := present(item)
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
	case map[string]string:
		for _, key := range slices.Sorted(maps.Keys(v)) {
			value, _ := json.Marshal(v[key])
			fmt.Printf("%s=%s\n", key, value)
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

func present(item any) (any, string) {
	switch v := item.(type) {
	case app.PermissionFinding:
		m := map[string]string{"path": v.Path, "reason": "excess_permissions", "expected": v.Expected, "observed": v.Observed}
		line := fmt.Sprintf("%s: expected at most %s, observed %s", v.Path, v.Expected, v.Observed)
		if v.Action != "" {
			m["severity"], m["action"] = "warning", v.Action
			line = "warning " + line + "; " + v.Action
		}
		return m, line
	case app.FileFinding:
		return v, v.Path + ": " + v.Message()
	case app.ResourceFinding:
		m := map[string]string{"path": v.Path, "status": v.Status}
		line := v.Status + " " + v.Path
		if v.Status == "conflict" {
			m["reason"] = "unsafe path or expected a folder"
		}
		return m, line
	case app.SpaceNode:
		return v, v.Name + " " + v.Path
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
	case app.MissingProperty:
		return map[string]string{"property": v.Property, "reason": "missing_property"}, v.Property + ": missing_property"
	case app.EnvironmentFinding:
		return v, v.Key + ": " + v.Reason + "; " + v.Action
	case app.Diagnostic:
		return map[string]string{"path": v.Path, "severity": v.Severity, "reason": v.Reason, "action": v.Action}, v.Severity + " " + v.Path + ": " + v.Reason + "; " + v.Action
	default:
		panic(fmt.Sprintf("unhandled finding %T", item))
	}
}
