package workspace

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/ge-editor/gecore/tree"
)

func TestValidateNameSeparator(t *testing.T) {
	for _, name := range []string{"a.b", `a\.b`, ".", "a.", ".a"} {
		err := ValidateName("workspace", name)
		if !errors.Is(err, ErrNameSeparator) {
			t.Errorf("ValidateName(%q) = %v, want ErrNameSeparator", name, err)
		}
	}
	for _, name := range []string{"", "  ", "a\nb"} {
		err := ValidateName("workspace", name)
		if err == nil || errors.Is(err, ErrNameSeparator) {
			t.Errorf("ValidateName(%q) = %v, want an error other than ErrNameSeparator", name, err)
		}
	}
	for _, name := range []string{"a", "my_proj", "a-b", "日本語"} {
		if err := ValidateName("workspace", name); err != nil {
			t.Errorf("ValidateName(%q) = %v, want nil", name, err)
		}
	}
}

func TestSanitizeName(t *testing.T) {
	for in, want := range map[string]string{
		"my.proj": "my_proj",
		"a.b.c":   "a_b_c",
		"plain":   "plain",
		".hidden": "_hidden",
	} {
		if got := SanitizeName(in); got != want {
			t.Errorf("SanitizeName(%q) = %q, want %q", in, got, want)
		}
		if err := ValidateName("workspace", SanitizeName(in)); err != nil {
			t.Errorf("SanitizeName(%q) is not valid: %v", in, err)
		}
	}
}

func TestSanitizeRootTreeNames(t *testing.T) {
	layout := func() *tree.LayoutNode { return &tree.LayoutNode{} }
	f := File{
		RootTrees: map[string]*tree.LayoutNode{
			"a.b": layout(), "a_b": layout(), "x.y.z": layout(), "main": layout(),
		},
		Order:   []string{"main", "a.b", "a_b", "x.y.z", "unknown.name"},
		Current: "x.y.z",
	}
	sanitizeRootTreeNames(&f)

	// "a_b" keeps its name (it has no "."); "a.b" is converted to a free one.
	for _, name := range []string{"main", "a_b", "a_b_2", "x_y_z"} {
		if f.RootTrees[name] == nil {
			t.Errorf("RootTree %q is missing: %v", name, keys(f.RootTrees))
		}
	}
	if len(f.RootTrees) != 4 {
		t.Errorf("RootTrees = %v, want 4 entries", keys(f.RootTrees))
	}
	wantOrder := []string{"main", "a_b_2", "a_b", "x_y_z", "unknown.name"}
	if !reflect.DeepEqual(f.Order, wantOrder) {
		t.Errorf("Order = %v, want %v", f.Order, wantOrder)
	}
	if f.Current != "x_y_z" {
		t.Errorf("Current = %q, want x_y_z", f.Current)
	}
}

func keys(m map[string]*tree.LayoutNode) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	slices.Sort(ks)
	return ks
}

func TestValidateNameInvalidChar(t *testing.T) {
	for _, name := range []string{"a/b", `a\b`, "a:b", "a*b", "a?b", `a"b`, "a<b", "a>b", "a|b", "a\tb", "a\x00b"} {
		err := ValidateName("workspace", name)
		if !errors.Is(err, ErrInvalidNameChar) {
			t.Errorf("ValidateName(%q) = %v, want ErrInvalidNameChar", name, err)
		}
		if errors.Is(err, ErrNameSeparator) {
			t.Errorf("ValidateName(%q) = %v, must not be ErrNameSeparator", name, err)
		}
	}
}

func TestSanitizeNameInvalidChar(t *testing.T) {
	for in, want := range map[string]string{
		"/":       "_",
		"a/b":     "a_b",
		`a:b*c`:   "a_b_c",
		"a\tb":    "a_b",
		"":        "_",
		"  ":      "_",
		"a.b/c|d": "a_b_c_d",
	} {
		got := SanitizeName(in)
		if got != want {
			t.Errorf("SanitizeName(%q) = %q, want %q", in, got, want)
		}
		if err := ValidateName("workspace", got); err != nil {
			t.Errorf("SanitizeName(%q) = %q is not valid: %v", in, got, err)
		}
	}
}
