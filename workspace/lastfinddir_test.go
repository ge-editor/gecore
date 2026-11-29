package workspace

import "testing"

func TestLastFindFileDirIsPerWorkspace(t *testing.T) {
	a, b := &Workspace{Name: "a"}, &Workspace{Name: "b"}
	if a.LastFindFileDir() != "" {
		t.Errorf("a new workspace has a last directory: %q", a.LastFindFileDir())
	}

	a.SetLastFindFileDir("/home/user/project-a")
	if a.LastFindFileDir() != "/home/user/project-a" || b.LastFindFileDir() != "" {
		t.Errorf("a=%q b=%q", a.LastFindFileDir(), b.LastFindFileDir())
	}

	b.SetLastFindFileDir("/home/user/project-b")
	if a.LastFindFileDir() != "/home/user/project-a" {
		t.Errorf("setting b changed a: %q", a.LastFindFileDir())
	}

	var none *Workspace // no current workspace
	none.SetLastFindFileDir("/x")
	if none.LastFindFileDir() != "" {
		t.Errorf("nil workspace: %q", none.LastFindFileDir())
	}
}
