package workspace

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/ge-editor/gecore/tree"
)

// File is the on-disk .ge-workspace representation.
type File struct {
	Version int `json:"version"`
	// ID is the UUID of the workspace. A file without a valid one gets a new
	// ID when it is loaded.
	ID string `json:"id,omitempty"`
	// Name is only written to an initial file (under InitialDir, named after
	// the ID): it keeps the provisional name of a workspace whose file is not
	// decided. The name of any other workspace is the name of its file
	// (NameOfFile), and a name found in such a file is ignored.
	Name      string                      `json:"name,omitempty"`
	Folders   []Folder                    `json:"folders"`
	RootTrees map[string]*tree.LayoutNode `json:"rootTrees"`
	// Order lists the RootTree names in menu order (a JSON object has no
	// order). Names missing from it follow in alphabetical order.
	Order []string `json:"order,omitempty"`
	// Current is the RootTree that was displayed when the file was saved. It
	// is only written when that RootTree belongs to this workspace.
	Current  string          `json:"current,omitempty"`
	Settings json.RawMessage `json:"settings,omitempty"`
}

type Folder struct {
	Path string `json:"path"`
}

// MarshalFile snapshots a workspace. Folder paths are written relative to the
// workspace file when possible, and RootTrees are serialized recursively.
func MarshalFile(w *Workspace, filePath string) ([]byte, error) {
	if w == nil {
		return nil, fmt.Errorf("workspace: nil workspace")
	}
	base, err := filepath.Abs(filepath.Dir(filePath))
	if err != nil {
		return nil, err
	}
	f := File{
		Version:   1,
		ID:        w.ID,
		RootTrees: make(map[string]*tree.LayoutNode, len(w.RootTrees)),
		Settings:  w.marshalSettings(),
	}
	if isInitialPath(filePath) {
		f.Name = w.Name
	}
	for _, dir := range w.Directories {
		p := dir
		if abs, e := filepath.Abs(dir); e == nil {
			if rel, e := filepath.Rel(base, abs); e == nil {
				p = rel
			}
		}
		f.Folders = append(f.Folders, Folder{Path: filepath.ToSlash(p)})
	}
	if cur := tree.CurrentRootTree(); cur != nil && Of(cur) == w {
		f.Current = cur.Name
	}
	for _, rt := range w.RootTrees {
		f.Order = append(f.Order, rt.Name)
		if rt.Root == nil {
			return nil, fmt.Errorf("workspace: RootTree %q has no layout", rt.Name)
		}
		layout, e := rt.Root.MarshalLayoutWithActive(rt.Active)
		if e != nil {
			return nil, fmt.Errorf("workspace: serialize RootTree %q: %w", rt.Name, e)
		}
		f.RootTrees[rt.Name] = layout
	}
	return json.MarshalIndent(f, "", "  ")
}

// SaveFile writes a workspace atomically as a .ge-workspace JSON file.
func SaveFile(w *Workspace, path string) error {
	if !w.ownable(path) {
		return &InUseError{Path: path}
	}
	b, err := MarshalFile(w, path)
	if err != nil {
		return err
	}
	if err = writeFileAtomic(path, b); err != nil {
		return err
	}
	if abs, err := filepath.Abs(path); err == nil {
		w.setFilePath(abs)
	}
	return nil
}

// writeFileAtomic writes b to a temporary file in the same directory, syncs
// it and renames it over path, so a crash never leaves a half-written file.
func writeFileAtomic(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".ge-workspace-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err = tmp.Write(b); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// LoadFile reads a workspace file, registers the workspace and its RootTrees,
// then switches to its first RootTree. Paths in folders resolve relative to the
// file. On failure, all partially registered state is rolled back.
func LoadFile(path string) (*Workspace, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f File
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("workspace: parse %s: %w", path, err)
	}
	if f.Version != 1 {
		return nil, fmt.Errorf("workspace: unsupported file version %d", f.Version)
	}
	// The name is the name of the file. Only an initial file keeps the
	// provisional name of its workspace (see File.Name). A name in the file
	// may contain NameSeparator (an older file, or one written by hand): it
	// is converted ("my.proj" -> "my_proj"), as the name made from a
	// directory name is.
	name := NameOfFile(path)
	if isInitialPath(path) && f.Name != "" {
		name = SanitizeName(f.Name)
	}
	sanitizeRootTreeNames(&f)
	base, err := filepath.Abs(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	dirs := make([]string, 0, len(f.Folders))
	for _, folder := range f.Folders {
		p := folder.Path
		if p == "" {
			return nil, fmt.Errorf("workspace: folder path is empty")
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(base, filepath.FromSlash(p))
		}
		abs, e := filepath.Abs(p)
		if e != nil {
			return nil, e
		}
		dirs = append(dirs, abs)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	w, err := newWorkspace(name, dirs, abs, f.ID)
	if err != nil {
		return nil, err
	}
	w.loadSettings(f.Settings)
	names := orderedNames(f)
	rollback := func(cause error) (*Workspace, error) {
		for _, rt := range w.RootTrees {
			_ = tree.RemoveRootTree(rt)
			rt.Owner = nil
		}
		w.RootTrees = nil
		w.disown()
		for _, fn := range closeHooks {
			fn(w)
		}
		for i, x := range workspaces {
			if x == w {
				workspaces = append(workspaces[:i], workspaces[i+1:]...)
				break
			}
		}
		return nil, cause
	}
	for _, name := range names {
		layout := f.RootTrees[name]
		if layout == nil {
			return rollback(fmt.Errorf("workspace: RootTree %q has no layout", name))
		}
		root, e := tree.UnmarshalLayout(layout)
		if e != nil {
			return rollback(fmt.Errorf("workspace: restore RootTree %q: %w", name, e))
		}
		active := root.ActiveLeaf()
		if active == nil {
			active = root.FirstLeaf()
		}
		rt := &tree.RootTreeStruct{Name: name, Root: root, Active: active}
		if e = w.Attach(rt); e != nil {
			return rollback(e)
		}
	}
	if len(w.RootTrees) == 0 {
		if _, err = w.NewRootTree("main", tree.LeafTypes.GetDefaultLeafType()); err != nil {
			return rollback(err)
		}
	}
	show := w.RootTrees[0]
	if f.Current != "" {
		if rt := w.findRootTree(f.Current); rt != nil {
			show = rt
		}
	}
	if err := Switch(Entry{Workspace: w, RootTree: show}); err != nil {
		return rollback(err)
	}
	return w, nil
}

// sanitizeRootTreeNames converts the RootTree names of f (the keys of
// RootTrees, and the names in Order and Current) that are not valid names
// (NameSeparator, a character of InvalidNameChars) with SanitizeName. A
// converted name that is already taken by another RootTree of the file ("a.b"
// and "a_b") gets "_2", "_3", ... added, so that no RootTree is lost. Names
// that SanitizeName keeps never change.
func sanitizeRootTreeNames(f *File) {
	used := make(map[string]bool, len(f.RootTrees))
	var changed []string
	for name := range f.RootTrees {
		if SanitizeName(name) != name {
			changed = append(changed, name)
		} else {
			used[name] = true
		}
	}
	if len(changed) == 0 {
		return
	}
	sort.Strings(changed) // the same result at every load
	renamed := make(map[string]string, len(changed))
	for _, old := range changed {
		base := SanitizeName(old)
		name := base
		for i := 2; used[name]; i++ {
			name = fmt.Sprintf("%s_%d", base, i)
		}
		used[name] = true
		renamed[old] = name
	}
	layouts := make(map[string]*tree.LayoutNode, len(f.RootTrees))
	for name, layout := range f.RootTrees {
		if n, ok := renamed[name]; ok {
			name = n
		}
		layouts[name] = layout
	}
	f.RootTrees = layouts
	for i, name := range f.Order {
		if n, ok := renamed[name]; ok {
			f.Order[i] = n
		}
	}
	if n, ok := renamed[f.Current]; ok {
		f.Current = n
	}
}

// orderedNames returns the RootTree names of f: first those listed in
// f.Order (ignoring unknown and duplicate names), then the others sorted.
func orderedNames(f File) []string {
	names := make([]string, 0, len(f.RootTrees))
	seen := make(map[string]bool, len(f.RootTrees))
	for _, name := range f.Order {
		if _, ok := f.RootTrees[name]; ok && !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	var rest []string
	for name := range f.RootTrees {
		if !seen[name] {
			rest = append(rest, name)
		}
	}
	sort.Strings(rest)
	return append(names, rest...)
}
