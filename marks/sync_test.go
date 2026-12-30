package marks

import (
	"os"
	"slices"
	"testing"
)

func newStore(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("LOCALAPPDATA", t.TempDir())
}

func labels(m *MarksStruct) (out []string) {
	for _, mk := range m.Items() {
		s, _ := mk.GetStoredMark()
		out = append(out, s.ID+"="+s.Label)
	}
	return out
}

func setLabel(m *MarksStruct, id, label string) {
	m.Update(func(list []Mark) ([]Mark, bool) {
		for i, mk := range list {
			if mk.GetID() == id {
				list[i] = &StoredMark{ID: id, Label: label}
			}
		}
		return list, true
	})
}

func syncAll(t *testing.T, ms ...*MarksStruct) {
	t.Helper()
	for _, m := range ms {
		if err := m.Sync(); err != nil {
			t.Fatal(err)
		}
	}
}

func want(t *testing.T, m *MarksStruct, w ...string) {
	t.Helper()
	if got := labels(m); !slices.Equal(got, w) {
		t.Fatalf("got %v, want %v", got, w)
	}
}

func TestMarksAreSharedByRunningEditors(t *testing.T) {
	newStore(t)
	first := NewMarks()
	first.Add(&StoredMark{ID: "1", Label: "old"})
	first.Add(&StoredMark{ID: "2", Label: "x"})
	syncAll(t, first)

	a, b := NewMarks(), NewMarks()
	b.RemoveByIDs("1")
	setLabel(b, "2", "new")
	b.Add(&StoredMark{ID: "3", Label: "b"})
	syncAll(t, b)

	a.Add(&StoredMark{ID: "4", Label: "a"})
	syncAll(t, a, b)
	for _, m := range []*MarksStruct{a, b, NewMarks()} {
		want(t, m, "4=a", "3=b", "2=new")
	}
}

func TestMarksChangedHereWin(t *testing.T) {
	newStore(t)
	a := NewMarks()
	a.Add(&StoredMark{ID: "1", Label: "one"})
	a.Add(&StoredMark{ID: "2", Label: "two"})
	syncAll(t, a)
	b := NewMarks()
	setLabel(b, "1", "b")
	setLabel(a, "2", "a")
	syncAll(t, a, b, a)
	want(t, a, "2=a", "1=b")
	want(t, b, "2=a", "1=b")
}

func TestMarksMissingOrBrokenFile(t *testing.T) {
	newStore(t)
	a := NewMarks()
	a.Add(&StoredMark{ID: "1", Label: "one"})
	syncAll(t, a)
	path, _ := marksFilePath()

	_ = os.Remove(path)
	syncAll(t, a)
	want(t, a, "1=one")
	a.Add(&StoredMark{ID: "2", Label: "two"})
	syncAll(t, a)
	want(t, NewMarks(), "2=two", "1=one")

	_ = os.WriteFile(path, []byte("[{"), 0o644)
	a.Add(&StoredMark{ID: "3", Label: "three"})
	syncAll(t, a)
	want(t, NewMarks(), "3=three", "2=two", "1=one")
	if _, err := os.Stat(path + ".corrupt"); err != nil {
		t.Error("the broken file was not kept")
	}
}
