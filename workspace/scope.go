package workspace

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"slices"

	"github.com/ge-editor/gecore/pathscope"
	"github.com/ge-editor/gelog"
)

// settingsKeyPathScope is the key of the PathScope setting in the settings
// object of the workspace file.
const settingsKeyPathScope = "pathScope"

// Scope returns the kind of the PathScope for feature f: the kind chosen in
// this run of ge (SessionScope), then the configured one (ConfiguredScope).
func (w *Workspace) Scope(f pathscope.Feature) pathscope.Kind {
	if k, ok := w.SessionScope(f); ok {
		return k
	}
	return w.ConfiguredScope(f)
}

// defaultWorkspaceAll are the features that are All in the default workspace
// when nothing is configured: it gathers the files of every project, so its
// own directories (often just the working directory) say little.
var defaultWorkspaceAll = map[pathscope.Feature]bool{
	pathscope.FeatureMark:   true,
	pathscope.FeatureRecent: true,
}

// ConfiguredScope returns the kind of the PathScope for feature f without
// the kind chosen in this run of ge: the entry of f in the setting of w, then
// the default of the setting, then All for the Mark list and recent-open of
// the default workspace (IsDefault), then the builtin default of f.
func (w *Workspace) ConfiguredScope(f pathscope.Feature) pathscope.Kind {
	if k, ok := w.scope.Explicit(f); ok {
		return k
	}
	if defaultWorkspaceAll[f] && w.IsDefault() {
		return pathscope.All
	}
	return pathscope.Builtin(f)
}

// sessionScopes holds the kinds chosen in this run of ge ("|current" in the
// Mark list, explorer-scope, ...), by workspace ID and feature. They are not
// saved: ge starts from the configured kinds again. Keyed by the ID, a kind
// survives closing and opening the workspace again, renaming it and moving
// its file. Like the rest of the package it is used from the UI goroutine.
var sessionScopes = map[string]map[pathscope.Feature]pathscope.Kind{}

// SessionScope returns the kind of feature f chosen in this run of ge. ok is
// false when none was chosen.
func (w *Workspace) SessionScope(f pathscope.Feature) (pathscope.Kind, bool) {
	k, ok := sessionScopes[w.ID][f]
	return k, ok
}

// SetSessionScope makes k the kind of feature f for the rest of this run of
// ge, over the configured one. An invalid kind or unknown feature is ignored.
func (w *Workspace) SetSessionScope(f pathscope.Feature, k pathscope.Kind) {
	if w.ID == "" || !f.Known() || !k.Valid() {
		return
	}
	m := sessionScopes[w.ID]
	if m == nil {
		m = map[pathscope.Feature]pathscope.Kind{}
		sessionScopes[w.ID] = m
	}
	m[f] = k
}

// ClearSessionScope drops the kind of feature f chosen in this run of ge, so
// that the configured one applies again. An empty f drops them all.
func (w *Workspace) ClearSessionScope(f pathscope.Feature) {
	if f == "" {
		delete(sessionScopes, w.ID)
		return
	}
	delete(sessionScopes[w.ID], f)
	if len(sessionScopes[w.ID]) == 0 {
		delete(sessionScopes, w.ID)
	}
}

// ScopeSettings returns a copy of the PathScope setting of w.
func (w *Workspace) ScopeSettings() pathscope.Settings {
	return w.scope.Clone()
}

// SetScope sets the PathScope of feature f. An empty f sets the default of
// the workspace; an empty k removes the entry (the feature inherits the
// default again). The change is saved by the next auto-save, because it is
// part of the serialization.
//
// A setting is the newer choice: it drops the kind chosen in this run of ge
// for f (SessionScope), or all of them when the default is set.
func (w *Workspace) SetScope(f pathscope.Feature, k pathscope.Kind) error {
	if k != "" && !k.Valid() {
		return fmt.Errorf("workspace: invalid scope %q (%s)", k, pathscope.KindNames())
	}
	if f != "" && !f.Known() {
		return fmt.Errorf("workspace: unknown scope feature %q", f)
	}
	w.scope.Set(f, k)
	w.ClearSessionScope(f)
	return nil
}

// ScopeDirectories returns the directories w brings to a scope: its
// Directories, or, when it has none, the working directory of ge (a plain
// "ge file.go" makes the first workspace without directories). The working
// directory does not change while ge runs.
func (w *Workspace) ScopeDirectories() []string {
	if len(w.Directories) > 0 {
		return slices.Clone(w.Directories)
	}
	if wd, err := os.Getwd(); err == nil {
		return []string{wd}
	}
	return nil
}

// scopeWorkspaces returns the workspaces that kind stands for. It is the one
// place that decides it, for the matchers (NewMatcher) and the directory
// lists (ScopeRoots) alike.
//
//   - Current: cur (none when cur is nil).
//   - Workspaces: every open workspace except the default one (IsDefault).
//   - All: every open workspace, the default one included. (A Matcher of All
//     restricts nothing; this list is for the features that need
//     directories to look in, where there is no "everything".)
func scopeWorkspaces(cur *Workspace, kind pathscope.Kind) []*Workspace {
	switch kind {
	case pathscope.Current:
		if cur == nil {
			return nil
		}
		return []*Workspace{cur}
	case pathscope.Workspaces:
		var ws []*Workspace
		for _, w := range workspaces {
			if !w.IsDefault() {
				ws = append(ws, w)
			}
		}
		return ws
	}
	return slices.Clone(workspaces)
}

// ScopeWorkspaces returns the open workspaces that kind stands for, seen from
// cur: cur for Current, every open one but the default for Workspaces, every
// open one for All (and for a kind that is not valid). The buffer list uses
// it: a buffer is of the workspaces it was shown in, not of directories.
func ScopeWorkspaces(cur *Workspace, kind pathscope.Kind) []*Workspace {
	if !kind.Valid() {
		kind = pathscope.All
	}
	return scopeWorkspaces(cur, kind)
}

// NewMatcher snapshots the workspaces that kind stands for (see
// scopeWorkspaces). A workspace brings its ID and its directories
// (ScopeDirectories: the working directory for one without directories). All
// restricts nothing. Like the rest of the package it must be called from the
// UI goroutine; the Matcher it returns does not refer to the workspaces any
// more.
func NewMatcher(cur *Workspace, kind pathscope.Kind) *pathscope.Matcher {
	if !kind.Valid() || kind == pathscope.All {
		return pathscope.New(pathscope.All, nil, nil)
	}
	var ids, dirs []string
	for _, w := range scopeWorkspaces(cur, kind) {
		ids = append(ids, w.ID)
		dirs = append(dirs, w.ScopeDirectories()...)
	}
	return pathscope.New(kind, ids, dirs)
}

// ScopeRoots returns the directories to look in for kind (the explorer's file
// list and search): those of the workspaces it stands for (see
// scopeWorkspaces), the working directory for one without directories. It may
// be empty (workspaces when only the default one is open). An invalid kind is
// Current.
func ScopeRoots(cur *Workspace, kind pathscope.Kind) []string {
	if !kind.Valid() {
		kind = pathscope.Current
	}
	var dirs []string
	for _, w := range scopeWorkspaces(cur, kind) {
		dirs = append(dirs, w.ScopeDirectories()...)
	}
	return dirs
}

// NewSession starts the scope of one mode for feature f. It starts with the
// kind of w (Scope: the one chosen in this run of ge, or the setting). The
// Matcher is built from the current workspace whenever the kind changes.
func (w *Workspace) NewSession(f pathscope.Feature) *pathscope.Session {
	return pathscope.NewSession(w.Scope(f), func(k pathscope.Kind) *pathscope.Matcher {
		return NewMatcher(Current(), k)
	})
}

// marshalSettings is the settings object of the file: the keys this version
// does not know, then the PathScope when something is configured. Without
// either it is {}, exactly what files had before the PathScope existed. The
// keys are sorted, so the same settings always give the same bytes (the
// auto-save compares them).
func (w *Workspace) marshalSettings() json.RawMessage {
	m := make(map[string]json.RawMessage, len(w.extraSettings)+1)
	for k, v := range w.extraSettings {
		m[k] = v
	}
	if !w.scope.IsZero() {
		if b, err := json.Marshal(w.scope); err == nil {
			m[settingsKeyPathScope] = b
		}
	}
	b, err := json.Marshal(m)
	if err != nil {
		return json.RawMessage(`{}`)
	}
	return b
}

// loadSettings takes the settings object of a loaded file.
func (w *Workspace) loadSettings(raw json.RawMessage) {
	w.scope, w.extraSettings = parseSettings(raw)
	for _, v := range w.scope.Invalid() {
		gelog.Warn("workspace: unknown pathScope value, using the default", "workspace", w.Name, "value", v)
	}
}

// parseSettings splits a settings object into the PathScope and the other
// keys. A pathScope entry that cannot be read is kept with the other keys, so
// that saving does not destroy it.
func parseSettings(raw json.RawMessage) (pathscope.Settings, map[string]json.RawMessage) {
	var scope pathscope.Settings
	if len(bytes.TrimSpace(raw)) == 0 {
		return scope, nil
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		gelog.Warn("workspace: cannot read settings", "error", err)
		return scope, nil
	}
	extra := make(map[string]json.RawMessage, len(m))
	for k, v := range m {
		if k == settingsKeyPathScope {
			if err := json.Unmarshal(v, &scope); err != nil {
				gelog.Warn("workspace: cannot read pathScope", "error", err)
				extra[k] = v
			}
			continue
		}
		extra[k] = v
	}
	if len(extra) == 0 {
		extra = nil
	}
	return scope, extra
}

// readFileSettings reads the settings of a workspace file. ok is false when
// the file cannot be read.
func readFileSettings(path string) (scope pathscope.Settings, extra map[string]json.RawMessage, ok bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return scope, nil, false
	}
	var f struct {
		Settings json.RawMessage `json:"settings"`
	}
	if json.Unmarshal(b, &f) != nil {
		return scope, nil, false
	}
	scope, extra = parseSettings(f.Settings)
	return scope, extra, true
}
