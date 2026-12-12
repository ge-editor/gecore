package workspace

import (
	"path/filepath"
	"strings"

	"github.com/ge-editor/gecore/tree"
)

// Display names
//
// Workspaces may share a name when they are saved to different files
// ("~/a/ge.ge-workspace" and "~/b/ge.ge-workspace"). On the screen such
// workspaces are told apart by the folders their files are in, put before the
// name: "a/ge" and "b/ge". When the folder names are the same too, more
// folders are added, as few as tell the workspace apart:
// "w1/x/ge" and "w2/x/ge". A name that only one workspace has is shown as it
// is. The display name is made anew whenever it is shown, from the workspaces
// open at the time: it changes when a workspace of the same name is opened or
// closed. It is never written to a file; Name stays the name of the file.
//
// "/" cannot be in a name (InvalidNameChars), so a display name never looks
// like the name of another workspace. A folder name may contain "." (the name
// separator), so "dir/name.roottree" is split at its last ".".

// DisplaySeparator joins the folders and the name in a display name.
const DisplaySeparator = "/"

// NameRef is a workspace known by its name and its file: an open workspace,
// or one that the marks remember (the Mark list shows the workspaces of the
// marks, open or not).
type NameRef struct {
	Name     string
	FilePath string
}

// Ref returns the NameRef of w.
func (w *Workspace) Ref() NameRef { return NameRef{Name: w.Name, FilePath: w.FilePath} }

// OpenRefs returns the NameRefs of the open workspaces.
func OpenRefs() []NameRef {
	refs := make([]NameRef, len(workspaces))
	for i, w := range workspaces {
		refs[i] = w.Ref()
	}
	return refs
}

// DisplayNames returns the display names of refs, in the same order (see the
// comment at the top of this file). Refs with the same name and file are one
// workspace and get the same display name. Two files of a name make the name
// ambiguous; then every ref of that name gets its folders, except:
//
//   - the default workspace (its file is DefaultFilePath), which stays
//     "default" (its folder is the state directory of ge, which says
//     nothing), whatever its name;
//   - a ref whose file was not chosen (under InitialDir) or is unknown, which
//     has no folder that means something.
func DisplayNames(refs []NameRef) []string {
	out := make([]string, len(refs))
	byName := map[string][]int{}
	for i, r := range refs {
		out[i] = r.Name
		byName[r.Name] = append(byName[r.Name], i)
	}
	def, _ := DefaultFilePath()
	for _, idx := range byName {
		// The distinct files of the name.
		var paths []string
		seen := map[string]bool{}
		for _, i := range idx {
			p := cleanRefPath(refs[i].FilePath)
			if p != "" && !seen[p] {
				seen[p] = true
				paths = append(paths, p)
			}
		}
		if len(paths) < 2 {
			continue
		}
		// The folders of the files that take part.
		dirs := map[string][]string{}
		for _, p := range paths {
			if !decorated(p, def) {
				continue
			}
			dirs[p] = folderNames(filepath.Dir(p))
		}
		for _, i := range idx {
			p := cleanRefPath(refs[i].FilePath)
			own, ok := dirs[p]
			if !ok || len(own) == 0 {
				continue
			}
			k := foldersNeeded(p, own, dirs)
			out[i] = strings.Join(own[len(own)-k:], DisplaySeparator) + DisplaySeparator + refs[i].Name
		}
	}
	return out
}

// DisplayName returns the display name of w among the open workspaces.
func DisplayName(w *Workspace) string {
	if w == nil {
		return ""
	}
	refs := OpenRefs()
	names := DisplayNames(refs)
	for i, x := range workspaces {
		if x == w {
			return names[i]
		}
	}
	// Not registered (being loaded or closed): among the open ones.
	return DisplayNames(append(refs, w.Ref()))[len(refs)]
}

// QualifiedDisplayName returns "display-name.roottreename", the display form
// of QualifiedName.
func QualifiedDisplayName(w *Workspace, rt *tree.RootTreeStruct) string {
	return DisplayName(w) + NameSeparator + rt.Name
}

// cleanRefPath is the absolute, clean form of a file path, or "".
func cleanRefPath(p string) string {
	if strings.TrimSpace(p) == "" {
		return ""
	}
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return filepath.Clean(p)
}

// decorated reports whether the ref of the file p gets its folders when its
// name is ambiguous (see DisplayNames).
func decorated(p, def string) bool {
	if def != "" && p == filepath.Clean(def) {
		return false
	}
	return !isInitialPath(p)
}

// folderNames splits dir into its folder names, the top first:
// "/home/u/a" -> [home u a]. The root and a volume name are left out.
func folderNames(dir string) []string {
	dir = strings.TrimPrefix(dir, filepath.VolumeName(dir))
	var names []string
	for _, n := range strings.Split(filepath.ToSlash(dir), "/") {
		if n != "" && n != "." {
			names = append(names, n)
		}
	}
	return names
}

// foldersNeeded returns how many of the last folders of own (the folders of
// the file p) tell p apart from every other file of dirs: at least one, at
// most all of them.
func foldersNeeded(p string, own []string, dirs map[string][]string) int {
	for k := 1; k < len(own); k++ {
		suffix := strings.Join(own[len(own)-k:], "/")
		unique := true
		for q, other := range dirs {
			if q == p {
				continue
			}
			if suffix == strings.Join(other[max(len(other)-k, 0):], "/") {
				unique = false
				break
			}
		}
		if unique {
			return k
		}
	}
	return len(own)
}
