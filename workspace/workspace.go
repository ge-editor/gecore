// Package workspace groups RootTrees (screen layouts) under named
// workspaces.
//
// Ownership: the tree package owns every RootTree (tree.RootTrees).
// Workspace.RootTrees only holds cross references to them, and
// RootTreeStruct.Owner points back to the Workspace. Closing a workspace
// removes its RootTrees from tree.RootTrees as well.
//
// All functions must be called from the main (UI) goroutine.
package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ge-editor/gecore/overlay"
	"github.com/ge-editor/gecore/pathscope"
	"github.com/ge-editor/gecore/screen"
	"github.com/ge-editor/gecore/tree"
	"github.com/ge-editor/utils"
)

type Workspace struct {
	// ID identifies the workspace for good (a UUID string). Unlike Name and
	// FilePath it never changes, so marks use it to find their workspace.
	ID string
	// Name is the name of the workspace. For a workspace whose file is
	// decided (PathDecided) it is the name of that file (NameOfFile): the
	// file does not store it, and Rename renames the file. A workspace whose
	// file is not decided has a provisional name (the directory of "ge DIR",
	// "default", the name typed in the menu), which its initial file keeps
	// and which names the file suggested for it. The default workspace
	// renamed to another name keeps default.ge-workspace until its file is
	// chosen (RenamedDefault).
	Name        string
	Directories []string
	// FilePath is the .ge-workspace file this workspace is saved to. A
	// workspace whose file the user did not choose has the initial value
	// <state dir>/workspaces/<ID>.ge-workspace. See PathDecided.
	FilePath string

	// idRegenerated is true when the ID was missing or invalid in the loaded
	// file and a new one was assigned: the file has to be written again, or
	// the next load would assign yet another ID.
	idRegenerated bool

	// inUse is true when another running ge had the file open first: that one
	// saves it, this one does not. See InUse.
	inUse bool
	// ownedKey is the file this workspace holds the lock of (owner.go), or "".
	ownedKey string

	// scope is the PathScope setting (settings.pathScope in the file). See
	// Scope, SetScope and NewMatcher.
	scope pathscope.Settings
	// extraSettings keeps the keys of settings that this version does not
	// know, so that saving the workspace does not drop them.
	extraSettings map[string]json.RawMessage

	// RootTrees are references only. The owner is tree.RootTrees.
	RootTrees []*tree.RootTreeStruct

	// lastFindFileDir is the directory of the file that Find file (C-x C-f)
	// opened last in this workspace; see LastFindFileDir. It is a state of
	// the running editor, not a setting: it is not saved to the file.
	lastFindFileDir string

	// lastRootTree is the RootTree of w that was displayed last (set by
	// Switch). NextWorkspace goes back to it. Like lastFindFileDir it is a
	// state of the running editor and is not saved.
	lastRootTree *tree.RootTreeStruct
}

// LastRootTree returns the RootTree of w that was displayed last, or the
// first RootTree of w when none of them was displayed yet (or the one that
// was has been removed). It returns nil when w has no RootTree.
func (w *Workspace) LastRootTree() *tree.RootTreeStruct {
	if w == nil || len(w.RootTrees) == 0 {
		return nil
	}
	if w.lastRootTree != nil && slices.Contains(w.RootTrees, w.lastRootTree) {
		return w.lastRootTree
	}
	return w.RootTrees[0]
}

// LastFindFileDir returns the directory of the file that Find file (C-x C-f)
// opened last in this workspace, or "" when it opened none yet. Find file
// starts there; each workspace has its own.
func (w *Workspace) LastFindFileDir() string {
	if w == nil {
		return ""
	}
	return w.lastFindFileDir
}

// SetLastFindFileDir records dir as the directory Find file started from
// last in this workspace (see LastFindFileDir).
func (w *Workspace) SetLastFindFileDir(dir string) {
	if w == nil {
		return
	}
	w.lastFindFileDir = dir
}

// Entry is one row of the switch menu.
type Entry struct {
	Workspace *Workspace
	RootTree  *tree.RootTreeStruct
}

var (
	workspaces       []*Workspace
	beforeCloseHooks []func(*Workspace)
	closeHooks       []func(*Workspace)
	attachHooks      []func(*Workspace, *tree.RootTreeStruct)
)

// OnBeforeClose registers fn to be called when a workspace is about to be
// closed: Close has checked that it can be closed, and its RootTrees and
// their panes are still there. (For example, to keep what its panes do not
// show.) The hooks of OnClose run after.
func OnBeforeClose(fn func(*Workspace)) {
	beforeCloseHooks = append(beforeCloseHooks, fn)
}

// OnClose registers fn to be called while a workspace is being closed,
// after its RootTrees were removed and before it is unregistered.
// (For example, to shut down the language servers of its directories.)
func OnClose(fn func(*Workspace)) {
	closeHooks = append(closeHooks, fn)
}

// OnAttach registers fn to be called when a RootTree gets its workspace
// (Attach: a RootTree created by NewRootTree, restored by LoadFile, or
// adopted at startup). Its panes may have been made before (a layout is
// restored before it is attached), so fn can set up what depends on the
// workspace of a pane. (For example, the scope of an explorer pane.)
func OnAttach(fn func(*Workspace, *tree.RootTreeStruct)) {
	attachHooks = append(attachHooks, fn)
}

// All returns the registered workspaces.
func All() []*Workspace {
	return slices.Clone(workspaces)
}

// Find returns the workspace named name, or nil.
func Find(name string) *Workspace {
	for _, w := range workspaces {
		if w.Name == name {
			return w
		}
	}
	return nil
}

// Of returns the workspace that owns rt, or nil.
func Of(rt *tree.RootTreeStruct) *Workspace {
	if rt == nil {
		return nil
	}
	w, _ := rt.Owner.(*Workspace)
	return w
}

// Current returns the workspace of the RootTree being displayed, or nil.
func Current() *Workspace {
	return Of(tree.CurrentRootTree())
}

// NameSeparator joins the workspace name and the RootTree name when they are
// shown or written together: "workspace-name.roottreename". Neither name may
// contain it, and there is no escape for it either ("\." is refused too, as
// it contains the separator).
const NameSeparator = "."

// nameSeparatorReplacement replaces NameSeparator when a name is made from
// something else: a directory name ("my.proj" -> "my_proj") or a name read
// from a workspace file. See SanitizeName.
const nameSeparatorReplacement = "_"

// ErrNameSeparator is what errors.Is finds in the error of ValidateName when
// the name was refused because it contains NameSeparator. The caller that
// asks the user for a name uses it to show the message and ask again.
var ErrNameSeparator = errors.New("name contains the name separator")

// nameSeparatorError is the error of a name that contains NameSeparator.
type nameSeparatorError struct{ kind, name string }

func (e *nameSeparatorError) Error() string {
	return fmt.Sprintf("workspace: %s name %q must not contain %q", e.kind, e.name, NameSeparator)
}

func (e *nameSeparatorError) Is(target error) bool { return target == ErrNameSeparator }

// InvalidNameChars are the characters that a name must not contain besides
// NameSeparator and control characters: the workspace name is the name of
// the file suggested for it ("<name>.ge-workspace"), so it must be usable as
// a file name, on Windows too.
const InvalidNameChars = `/\:*?"<>|`

// ErrInvalidNameChar is what errors.Is finds in the error of ValidateName when
// the name was refused because it contains one of InvalidNameChars or a
// control character. Like ErrNameSeparator, the caller asks again.
var ErrInvalidNameChar = errors.New("name contains a character that a file name cannot have")

// invalidNameCharError is the error of a name that contains a character of
// InvalidNameChars or a control character.
type invalidNameCharError struct {
	kind, name string
	char       rune
}

func (e *invalidNameCharError) Error() string {
	return fmt.Sprintf("workspace: %s name %q must not contain %q", e.kind, e.name, e.char)
}

func (e *invalidNameCharError) Is(target error) bool { return target == ErrInvalidNameChar }

// invalidNameChar reports whether r may not be in a name (NameSeparator
// aside).
func invalidNameChar(r rune) bool {
	return strings.ContainsRune(InvalidNameChars, r) || unicode.IsControl(r)
}

// ValidateName checks a workspace or RootTree name (kind is used in the
// message). A name must not be empty, must be a single line, must not
// contain NameSeparator (errors.Is(err, ErrNameSeparator) tells that case)
// and must not contain a character of InvalidNameChars or a control character
// (errors.Is(err, ErrInvalidNameChar)).
func ValidateName(kind, name string) error {
	switch {
	case strings.TrimSpace(name) == "":
		return fmt.Errorf("workspace: %s name is empty", kind)
	case strings.ContainsAny(name, "\r\n"):
		return fmt.Errorf("workspace: %s name must be a single line", kind)
	case strings.Contains(name, NameSeparator):
		return &nameSeparatorError{kind: kind, name: name}
	}
	if i := strings.IndexFunc(name, invalidNameChar); i >= 0 {
		r, _ := utf8.DecodeRuneInString(name[i:])
		return &invalidNameCharError{kind: kind, name: name, char: r}
	}
	return nil
}

// SanitizeName makes a valid name of one that came from outside (a directory
// name, a workspace file) by replacing every NameSeparator, every character
// of InvalidNameChars and every control character with "_": "my.proj"
// becomes "my_proj", and "/" (the base name of the root) becomes "_". A name
// that is empty or only spaces becomes "_" too.
func SanitizeName(name string) string {
	name = strings.Map(func(r rune) rune {
		if invalidNameChar(r) || strings.ContainsRune(NameSeparator, r) {
			return '_'
		}
		return r
	}, name)
	if strings.TrimSpace(name) == "" {
		return nameSeparatorReplacement
	}
	return name
}

// QualifiedName returns "workspace-name.roottreename".
func QualifiedName(w *Workspace, rt *tree.RootTreeStruct) string {
	return w.Name + NameSeparator + rt.Name
}

// String returns the qualified name of the entry.
func (e Entry) String() string { return QualifiedName(e.Workspace, e.RootTree) }

// EnsureExt appends FileExt when path does not end with it.
func EnsureExt(path string) string {
	if strings.HasSuffix(strings.ToLower(path), FileExt) {
		return path
	}
	return path + FileExt
}

// nameConflict reports whether another workspace than self makes name
// unusable for a workspace saved to filePath. Names may repeat only when
// both workspaces have a file and the files differ.
func nameConflict(name, filePath string, self *Workspace) bool {
	for _, x := range workspaces {
		if x == self || x.Name != name {
			continue
		}
		// A file that was not chosen (the initial value) counts as no file.
		// Same file: on a file system that ignores case, "A.ge-workspace" and
		// "a.ge-workspace" are one file.
		if !x.PathDecided() || filePath == "" || isInitialPath(filePath) || utils.IsSameFile(x.FilePath, filePath) {
			return true
		}
	}
	return false
}

// New creates and registers a workspace that has no file yet. Its name must
// be valid (see ValidateName) and not used by another workspace.
func New(name string, dirs []string) (*Workspace, error) {
	return newWorkspace(name, dirs, "", "")
}

// newWorkspace is New for a workspace whose file and ID are known (LoadFile).
// A name that another workspace already has is accepted when both files
// differ. An ID that is missing, invalid, or already used by another workspace
// (a copied file) is replaced by a new one.
func newWorkspace(name string, dirs []string, filePath, id string) (*Workspace, error) {
	if err := ValidateName("workspace", name); err != nil {
		return nil, err
	}
	if nameConflict(name, filePath, nil) {
		return nil, fmt.Errorf("workspace: %q already exists", name)
	}
	regenerated := false
	if !validID(id) || idTaken(id, nil) {
		id = newID()
		regenerated = filePath != "" // loaded from a file that lacks a usable ID
	}
	if filePath == "" {
		// No file chosen: use the initial value.
		if p, err := initialFilePath(id); err == nil {
			filePath = p
		}
	}
	w := &Workspace{ID: id, Name: name, Directories: slices.Clone(dirs), idRegenerated: regenerated}
	workspaces = append(workspaces, w)
	w.setFilePath(filePath)
	return w, nil
}

// NameOfFile returns the name of the workspace whose file is path: the name
// of the file without FileExt, made a valid name (SanitizeName):
// "/p/ge-dev.ge-workspace" is "ge-dev", "my.proj.ge-workspace" is "my_proj".
func NameOfFile(path string) string {
	base := filepath.Base(path)
	if strings.HasSuffix(strings.ToLower(base), FileExt) {
		base = base[:len(base)-len(FileExt)]
	}
	return SanitizeName(base)
}

// Rename changes the name of w. See ValidateName and nameConflict for the
// rules.
//
//   - A workspace whose file is decided (PathDecided) is named after its
//     file, so the file is renamed in its directory:
//     <dir>/<name>.ge-workspace. A file that exists there already is not
//     overwritten (an error). The marks of w follow (OnFilePathChanged).
//   - The provisional name of a workspace whose file is not decided changes
//     alone (the initial file is named after the ID).
//   - The default workspace keeps default.ge-workspace: renamed to another
//     name it is RenamedDefault, and its file is asked for when ge quits.
func (w *Workspace) Rename(name string) error {
	if err := ValidateName("workspace", name); err != nil {
		return err
	}
	if name == w.Name {
		return nil
	}
	if !w.PathDecided() || w.IsDefault() {
		if nameConflict(name, w.FilePath, w) {
			return fmt.Errorf("workspace: %q already exists", name)
		}
		w.Name = name
		return nil
	}
	return w.renameFile(name)
}

// renameFile renames the file of w (decided, not the default one) to
// <same dir>/<name>.ge-workspace and gives w that name.
func (w *Workspace) renameFile(name string) error {
	oldPath := w.FilePath
	if !w.ownable(oldPath) {
		return &InUseError{Path: oldPath}
	}
	w.own(oldPath)
	newPath := filepath.Join(filepath.Dir(oldPath), name+FileExt)
	if nameConflict(name, newPath, w) {
		return fmt.Errorf("workspace: another workspace named %q already uses %s", name, newPath)
	}
	// Only a change of case may name the same file (on a file system that
	// ignores case).
	if utils.ExistsFile(newPath) && !utils.IsSameFile(oldPath, newPath) {
		return fmt.Errorf("workspace: %s already exists", newPath)
	}
	if utils.ExistsFile(oldPath) {
		if err := os.Rename(oldPath, newPath); err != nil {
			return fmt.Errorf("workspace: rename %s: %w", oldPath, err)
		}
	}
	// Written at the next save with the new path (an unchanged workspace
	// would otherwise not be written to it).
	forgetSnapshot(oldPath)
	forgetSnapshot(newPath)
	w.Name = name
	w.setFilePath(newPath) // also updates the marks of w (OnFilePathChanged)
	return nil
}

// RenameRootTree changes the name of rt, a RootTree of w. Names must be valid
// and unique within w.
func (w *Workspace) RenameRootTree(rt *tree.RootTreeStruct, name string) error {
	if !slices.Contains(w.RootTrees, rt) {
		return errors.New("workspace: root tree does not belong to this workspace")
	}
	if err := ValidateName("RootTree", name); err != nil {
		return err
	}
	if name == rt.Name {
		return nil
	}
	if w.findRootTree(name) != nil {
		return fmt.Errorf("workspace: root tree %q already exists in %q", name, w.Name)
	}
	rt.Name = name
	return nil
}

// PathDecided reports whether the user chose the file of w (a workspace file
// that was loaded, or a file given to SetFile). It is false for a workspace
// that has no file, or only the initial file under InitialDir.
func (w *Workspace) PathDecided() bool {
	return w.FilePath != "" && !isInitialPath(w.FilePath)
}

// RenamedDefault reports whether w is the default workspace (IsDefault) but
// no longer has the name DefaultName: the user renamed it. It is then treated
// like a workspace whose file is not decided (NeedsFile): ge asks for its file
// when quitting. Renamed back to DefaultName it is the default workspace
// again.
func (w *Workspace) RenamedDefault() bool {
	return w.IsDefault() && w.Name != DefaultName
}

// NeedsFile reports whether ge asks for the file of w when quitting: its file
// is not decided (PathDecided), or its name is not the name of its file
// (NameOfFile). The second is the renamed default workspace
// (RenamedDefault); Rename keeps the name of any other workspace with a
// decided file equal to the name of its file.
func (w *Workspace) NeedsFile() bool {
	return !w.PathDecided() || w.Name != NameOfFile(w.FilePath)
}

// SetFile makes path (".ge-workspace" is appended when missing) the file of
// w, and gives w the name of that file (NameOfFile): "ws/foo.ge-workspace"
// makes it "foo". The file is written by the next save. The workspace of
// another file may keep the same name; the same file may not be used by two
// workspaces of one name.
func (w *Workspace) SetFile(path string) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("workspace: empty file name")
	}
	abs, err := filepath.Abs(EnsureExt(path))
	if err != nil {
		return err
	}
	name := NameOfFile(abs)
	if err := ValidateName("workspace", name); err != nil {
		return err
	}
	if nameConflict(name, abs, w) {
		return fmt.Errorf("workspace: another workspace named %q already uses %s", name, abs)
	}
	if !w.ownable(abs) {
		return &InUseError{Path: abs}
	}
	switch {
	case w.FilePath == abs:
	case w.inUse:
		// The file left behind belongs to another ge, and so does the ID:
		// this is a workspace of its own from now on.
		w.renewID()
	case isInitialPath(w.FilePath) || w.IsDefault():
		// The initial file is replaced by the chosen one. So is the default
		// workspace file when the default workspace (renamed, see
		// RenamedDefault) moves to a file of its own: the ID and the marks go
		// with it, and a copy left behind would have the same ID. The next
		// plain start makes a new default workspace with a new ID.
		forgetSnapshot(w.FilePath)
		_ = os.Remove(w.FilePath)
	}
	forgetSnapshot(abs) // write it at the next save
	w.Name = name
	w.setFilePath(abs) // also updates the marks of w (OnFilePathChanged)
	return nil
}

// DiscardInitialFile removes the initial file of w (the file under
// InitialDir that the user did not choose). A chosen file is never removed.
// Call it for a workspace that was closed without being used.
func (w *Workspace) DiscardInitialFile() {
	if w == nil || w.inUse || !isInitialPath(w.FilePath) {
		return
	}
	forgetSnapshot(w.FilePath)
	_ = os.Remove(w.FilePath)
}

// Save writes w now: to its file, or to the fallback file in the state
// directory when it has none. Call it from the UI goroutine.
//
// The error is an InUseError when another ge has the workspace open. When that
// one has closed it since, w is saved from now on: the user asked for it.
func (w *Workspace) Save() error {
	path, err := autoSavePath(w)
	if err != nil {
		return err
	}
	if !w.ownable(path) {
		return &InUseError{Path: path}
	}
	w.own(path)
	data, err := MarshalFile(w, path)
	if err != nil {
		return err
	}
	if err := writeFileAtomic(path, data); err != nil {
		return err
	}
	recordSnapshot(path, data)
	return nil
}

// InitDefault creates the first workspace and adopts the RootTree that
// already exists (created by tree.SetRootTree at startup).
// The name is the base name of the first directory, or DefaultName.
func InitDefault(dirs []string) (*Workspace, error) {
	rt := tree.CurrentRootTree()
	if rt == nil {
		return nil, errors.New("workspace: no current root tree")
	}

	name := DefaultName
	if len(dirs) > 0 {
		if abs, err := filepath.Abs(dirs[0]); err == nil {
			name = SanitizeName(filepath.Base(abs))
		}
	}
	w, err := New(name, dirs)
	if err != nil {
		return nil, err
	}
	rt.Name = "main"
	if err := w.Attach(rt); err != nil {
		return nil, err
	}
	return w, nil
}

// Attach makes w the owner of rt and registers rt in tree.RootTrees.
// RootTree names must be unique within a workspace.
func (w *Workspace) Attach(rt *tree.RootTreeStruct) error {
	if rt == nil {
		return errors.New("workspace: nil root tree")
	}
	if err := ValidateName("RootTree", rt.Name); err != nil {
		return err
	}
	if rt.Owner != nil && rt.Owner != any(w) {
		return errors.New("workspace: root tree already belongs to another workspace")
	}
	if slices.Contains(w.RootTrees, rt) {
		return nil
	}
	if w.findRootTree(rt.Name) != nil {
		return fmt.Errorf("workspace: root tree %q already exists in %q", rt.Name, w.Name)
	}
	rt.Owner = w
	tree.AddRootTree(rt)
	w.RootTrees = append(w.RootTrees, rt)
	for _, fn := range attachHooks {
		fn(w, rt)
	}
	return nil
}

// NewRootTree creates a RootTree with one window and attaches it.
// It is not displayed until Switch is called.
func (w *Workspace) NewRootTree(name string, lt tree.LeafType) (*tree.RootTreeStruct, error) {
	if err := ValidateName("RootTree", name); err != nil {
		return nil, err
	}
	if w.findRootTree(name) != nil {
		return nil, fmt.Errorf("workspace: root tree %q already exists in %q", name, w.Name)
	}
	root := tree.NewRootTree(lt)
	rt := &tree.RootTreeStruct{Name: name, Root: root, Active: root}
	if err := w.Attach(rt); err != nil {
		return nil, err
	}
	return rt, nil
}

// RemoveRootTree removes rt from tree.RootTrees and from w.
// The RootTree being displayed cannot be removed.
func (w *Workspace) RemoveRootTree(rt *tree.RootTreeStruct) error {
	i := slices.Index(w.RootTrees, rt)
	if i < 0 {
		return errors.New("workspace: root tree does not belong to this workspace")
	}
	if err := tree.RemoveRootTree(rt); err != nil {
		return err
	}
	w.RootTrees = slices.Delete(w.RootTrees, i, i+1)
	rt.Owner = nil
	return nil
}

// Close removes all RootTrees of w from tree.RootTrees and unregisters w.
// If a RootTree of w is being displayed, it first switches to a RootTree
// of another workspace. The last workspace cannot be closed.
// Buffers stay open (editorleaf.BufferSets is shared).
func (w *Workspace) Close() error {
	i := slices.Index(workspaces, w)
	if i < 0 {
		return errors.New("workspace: not registered")
	}

	if Of(tree.CurrentRootTree()) == w {
		var next *tree.RootTreeStruct
		for _, rt := range tree.RootTrees {
			if Of(rt) != w {
				next = rt
				break
			}
		}
		if next == nil {
			return errors.New("workspace: cannot close the last workspace")
		}
		if err := Switch(Entry{Workspace: Of(next), RootTree: next}); err != nil {
			return err
		}
	}

	// Everything RemoveRootTree checks is checked first, so that a failure
	// leaves the workspace whole, not with some RootTrees removed, its close
	// hooks not run and itself still registered.
	for _, rt := range w.RootTrees {
		switch {
		case !slices.Contains(tree.RootTrees, rt):
			return errors.New("workspace: a root tree of the workspace is not registered")
		case tree.CurrentRootTree() == rt:
			return errors.New("workspace: a root tree of the workspace is still shown")
		}
	}
	for _, fn := range beforeCloseHooks {
		fn(w)
	}
	for _, rt := range slices.Clone(w.RootTrees) {
		if err := w.RemoveRootTree(rt); err != nil {
			return err // not expected: checked above
		}
	}
	for _, fn := range closeHooks {
		fn(w)
	}
	workspaces = slices.Delete(workspaces, i, i+1)
	w.disown()
	return nil
}

func (w *Workspace) findRootTree(name string) *tree.RootTreeStruct {
	for _, rt := range w.RootTrees {
		if rt.Name == name {
			return rt
		}
	}
	return nil
}

// Entries returns every (workspace, RootTree) pair in menu order.
func Entries() []Entry {
	var es []Entry
	for _, w := range workspaces {
		for _, rt := range w.RootTrees {
			es = append(es, Entry{Workspace: w, RootTree: rt})
		}
	}
	return es
}

// Switch displays e.RootTree and lays out the screen again.
func Switch(e Entry) error {
	if err := tree.SwitchRootTree(e.RootTree); err != nil {
		return err
	}
	if w := Of(e.RootTree); w != nil {
		w.lastRootTree = e.RootTree
	}
	overlay.OverlayManager().Layout(screen.Get().Rect)
	return nil
}

// NextRootTree returns the entry of the RootTree after the one being
// displayed, in the order of its workspace (the last one is followed by the
// first). ok is false when the workspace has no other RootTree.
func NextRootTree() (e Entry, ok bool) {
	cur := tree.CurrentRootTree()
	w := Of(cur)
	if w == nil || len(w.RootTrees) <= 1 {
		return Entry{}, false
	}
	i := slices.Index(w.RootTrees, cur)
	next := w.RootTrees[(i+1)%len(w.RootTrees)]
	return Entry{Workspace: w, RootTree: next}, true
}

// NextWorkspace returns the entry of the workspace after the one being
// displayed (the last one is followed by the first), with the RootTree that
// was displayed last in it (LastRootTree). Workspaces without a RootTree are
// skipped. ok is false when there is no other workspace to go to.
func NextWorkspace() (e Entry, ok bool) {
	cur := Current()
	n := len(workspaces)
	if n == 0 {
		return Entry{}, false
	}
	start := slices.Index(workspaces, cur) // -1: begins from the first
	for k := 1; k <= n; k++ {
		w := workspaces[(start+k+n)%n]
		if w == cur {
			break
		}
		if rt := w.LastRootTree(); rt != nil {
			return Entry{Workspace: w, RootTree: rt}, true
		}
	}
	return Entry{}, false
}
