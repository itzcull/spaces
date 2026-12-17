package app

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/itzcull/spaces/internal/resource"
)

type Activation struct {
	Name, Path  string
	Environment map[string]string
	digest      string
}

func (svc Service) selectManifest(selector string) (manifest, error) {
	var root, id string
	var err error
	switch {
	case selector == "":
		root, err = svc.resolveTarget(".")
		if err == nil {
			root, err = svc.enclosingRoot(root)
		}
	case explicitPath(selector):
		root, err = svc.resolveTarget(selector)
	case namePattern.MatchString(selector):
		id = selector
		root, err = svc.namedRoot(id)
	default:
		return manifest{}, SelectorError("invalid space ID %q; use ./ for a relative path", selector)
	}
	if err != nil {
		return manifest{}, err
	}
	m, err := loadManifest(root, execution{Service: svc})
	if err != nil {
		return manifest{}, err
	}
	if id != "" && m.Config.Name != id {
		return manifest{}, SelectorError("%s declares %q, expected %q", m.Source, m.Config.Name, id)
	}
	return m, nil
}

func (svc Service) ResolveActivation(selector string) (Activation, error) {
	m, err := svc.selectManifest(selector)
	if err != nil {
		return Activation{}, err
	}
	root := filepath.Dir(m.Source)
	for _, key := range sortedKeys(m.Config.Environment) {
		if protectedSetting(key) {
			return Activation{}, fmt.Errorf("environment.%s: cannot override a protected activation setting", key)
		}
	}
	return Activation{
		Name: m.Config.Name, Path: root,
		Environment: m.Config.activationEnvironment(root),
		digest:      resource.Digest(m.declaration),
	}, nil
}

func (svc Service) TrustedActivation(selector string) (Activation, error) {
	a, err := svc.ResolveActivation(selector)
	if err != nil {
		return Activation{}, err
	}
	approved, err := svc.Approvals.Approved(a.Path, a.digest)
	if err != nil {
		return Activation{}, err
	}
	if !approved {
		return Activation{}, errors.New("space is not trusted; review spaces.json and run spaces trust")
	}
	return a, nil
}

func (o execution) runTrusted() (bool, error) {
	a, err := o.TrustedActivation(o.Path)
	if err != nil {
		return false, err
	}
	if o.Command == "doctor --env" {
		return o.diagnoseEnvironment(a), nil
	}
	o.out.Root = a.Path
	switch o.Command {
	case "env":
		o.data(a.Environment)
	case "open":
		o.out.ChildExitCode, err = o.Processes.OpenShell(a)
	case "exec":
		o.out.ChildExitCode, err = o.Processes.RunProgram(a, o.Program[0], o.Program[1:])
	}
	return false, err
}

func (o execution) diagnoseEnvironment(a Activation) bool {
	active, drift := false, false
	for _, key := range sortedKeys(a.Environment) {
		value, present := o.LookupEnv(key)
		if present && (key == "SPACE_NAME" || key == "SPACE_ROOT") {
			active = true
		}
		if present && value == a.Environment[key] {
			continue
		}
		reason := "missing"
		if present {
			reason = "mismatched"
		}
		drift = true
		o.emit(EnvironmentFinding{Key: key, Reason: reason, Action: "use spaces open for the selected space from the parent shell"})
	}
	switch {
	case !active:
		o.data("inactive")
	case drift:
		o.data("conflicting")
	default:
		o.data("matching")
	}
	return drift
}

func (o execution) manageTrust() error {
	var a Activation
	var err error
	if o.Command == "untrust" && explicitPath(o.Path) {
		a.Path, err = o.resolveTarget(o.Path)
	} else {
		a, err = o.ResolveActivation(o.Path)
	}
	if err != nil {
		return err
	}
	o.out.Root = a.Path
	if o.Command == "untrust" {
		err = o.Approvals.Revoke(a.Path)
	} else {
		err = o.Approvals.Approve(a.Path, a.digest)
	}
	if err == nil {
		o.data(a.Path)
	}
	return err
}

var inheritedSettings = []string{"HOME", "PATH", "TERM", "LANG", "LC_CTYPE"}

func (a Activation) ChildEnvironment(lookup func(string) (string, bool)) map[string]string {
	values := maps.Clone(a.Environment)
	for _, key := range inheritedSettings {
		if value, ok := lookup(key); ok {
			values[key] = value
		}
	}
	return values
}

func protectedSetting(key string) bool {
	switch key {
	case "SHELL", "ENV", "SHELLOPTS", "INPUTRC", "PROMPT_COMMAND", "PS0", "PS1", "PS2", "PS3", "PS4",
		"IFS", "CDPATH", "GLOBIGNORE", "POSIXLY_CORRECT", "PWD", "OLDPWD", "SHLVL", "_", "TMOUT",
		"MAIL", "MAILPATH", "MAILCHECK", "HISTSIZE", "HISTFILESIZE", "HISTCONTROL", "HISTIGNORE",
		"TERMINFO", "TERMINFO_DIRS", "TERMCAP", "LOCPATH", "GCONV_PATH", "XDG_STATE_HOME", "SPACES_HOME":
		return true
	}
	return slices.Contains(inheritedSettings, key) || strings.HasPrefix(key, "BASH") ||
		strings.HasPrefix(key, "LD_") || strings.HasPrefix(key, "DYLD_")
}

func (c *config) activationEnvironment(root string) map[string]string {
	values := map[string]string{"SPACE_ROOT": root, "SPACE_NAME": c.Name}
	expand := strings.NewReplacer("${SPACE_ROOT}", root, "${SPACE_NAME}", c.Name)
	for key, value := range c.Environment {
		values[key] = expand.Replace(value)
	}
	return values
}

func (svc Service) namedRoot(id string) (string, error) {
	home, err := svc.Locations.SpacesHome()
	if err != nil {
		return "", err
	}
	base, err := svc.resolveTarget(home)
	if err != nil {
		return "", err
	}
	return svc.resolveTarget(filepath.Join(base, id))
}

func explicitPath(selector string) bool {
	return filepath.IsAbs(selector) || selector == "." || selector == ".." ||
		strings.HasPrefix(selector, "./") || strings.HasPrefix(selector, "../")
}
