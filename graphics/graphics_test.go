package graphics

import (
	"bytes"
	"encoding/base64"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"
)

func TestDiacritics(t *testing.T) {
	if MaxCells != 297 {
		t.Fatalf("MaxCells = %d, want 297", MaxCells)
	}
	if d, _ := diacritic(0); d != 0x0305 {
		t.Fatalf("diacritic(0) = %U", d)
	}
	if d, _ := diacritic(MaxCells - 1); d != 0x1D244 {
		t.Fatalf("last diacritic = %U", d)
	}
	if _, ok := diacritic(MaxCells); ok {
		t.Fatal("diacritic(MaxCells) should not exist")
	}
	seen := map[rune]bool{}
	for i, r := range rowColumnDiacritics {
		if seen[r] {
			t.Fatalf("duplicate %U at %d", r, i)
		}
		seen[r] = true
		if i > 0 && r <= rowColumnDiacritics[i-1] {
			t.Fatalf("not sorted at %d", i)
		}
	}
}

func TestParseProbe(t *testing.T) {
	cases := []struct {
		answer        string
		asked, gfx    bool
		name, version string
		placeholders  bool
	}{
		{"\x1b_Gi=31;OK\x1b\\\x1bP>|kitty(0.35.2)\x1b\\\x1b[?62;c", true, true, "kitty", "0.35.2", true},
		{"\x1b_Gi=31;OK\x1b\\\x1bP>|kitty(0.27.1)\x1b\\\x1b[?62;c", true, true, "kitty", "0.27.1", false},
		{"\x1b_Gi=31;OK\x1b\\\x1bP>|ghostty 1.1.3\x1b\\\x1b[?62;22c", true, true, "ghostty", "1.1.3", true},
		// WezTerm answers the graphics query but is not known for the placeholders.
		{"\x1b_Gi=31;OK\x1b\\\x1bP>|WezTerm 20240203-110809-5046fc22\x1b\\\x1b[?65;4;6;18;22c", true, true, "WezTerm", "20240203-110809-5046fc22", false},
		// No graphics answer: kitty name alone is not enough.
		{"\x1bP>|kitty(0.35.2)\x1b\\\x1b[?62;c", true, false, "kitty", "0.35.2", false},
		{"\x1b[?1;2c", true, false, "", "", false},
		{"", false, false, "", "", false},
		{"\x1b_Gi=31;ENOTSUPPORTED:x\x1b\\\x1b[?62;c", true, false, "", "", false},
	}
	for _, c := range cases {
		r := parseProbe([]byte(c.answer))
		if r.Asked != c.asked || r.Graphics != c.gfx || r.Name != c.name || r.Version != c.version {
			t.Errorf("parseProbe(%q) = %+v", c.answer, r)
		}
		if got := SupportsPlaceholders(r); got != c.placeholders {
			t.Errorf("SupportsPlaceholders(%+v) = %v, want %v", r, got, c.placeholders)
		}
	}
}

func TestSetup(t *testing.T) {
	defer SetBackend(nil, nil)
	var w bytes.Buffer
	set := func(r ProbeResult) { mu.Lock(); probeResult = r; mu.Unlock() }
	kitty := ProbeResult{Asked: true, Graphics: true, Name: "kitty", Version: "0.35.2"}

	t.Setenv("GE_GRAPHICS", "")
	t.Setenv("RUNEWIDTH_EASTASIAN", "")
	set(kitty)
	Setup(1<<24, &w)
	if Current() == nil || Unavailable() != "" {
		t.Fatalf("kitty: backend %v, reason %q", Current(), Unavailable())
	}
	Setup(256, &w)
	if Current() != nil || Unavailable() == "" {
		t.Fatal("256 colors should not use images")
	}
	Setup(1<<24, nil)
	if Current() != nil {
		t.Fatal("no tty should not use images")
	}
	set(ProbeResult{Asked: true, Graphics: true, Name: "WezTerm", Version: "20240203"})
	Setup(1<<24, &w)
	if Current() != nil || !strings.Contains(Unavailable(), "WezTerm") {
		t.Fatalf("WezTerm: reason %q", Unavailable())
	}
	t.Setenv("GE_GRAPHICS", "kitty")
	Setup(1<<24, &w)
	if Current() == nil {
		t.Fatal("GE_GRAPHICS=kitty should force the backend")
	}
	t.Setenv("GE_GRAPHICS", "off")
	set(kitty)
	Setup(1<<24, &w)
	if Current() != nil {
		t.Fatal("GE_GRAPHICS=off should disable images")
	}
	t.Setenv("GE_GRAPHICS", "")
	t.Setenv("RUNEWIDTH_EASTASIAN", "1")
	Setup(1<<24, &w)
	if Current() != nil {
		t.Fatal("RUNEWIDTH_EASTASIAN should disable images")
	}
	if w.Len() != 0 {
		t.Fatalf("Setup wrote to the terminal: %q", w.String())
	}
}

type cell struct {
	r    rune
	comb []rune
	st   tcell.Style
}

func collect(cells map[[2]int]cell) CellSetter {
	return func(x, y int, r rune, comb []rune, st tcell.Style) {
		cells[[2]int{x, y}] = cell{r, append([]rune(nil), comb...), st}
	}
}

var reTransmit = regexp.MustCompile(`\x1b_Ga=T,U=1,f=100,t=d,i=(\d+),c=(\d+),r=(\d+),q=2,m=([01]);`)

func TestKittyAcquireDrawFlush(t *testing.T) {
	k := NewKitty()
	calls := 0
	data := bytes.Repeat([]byte{0x89, 'P', 'N', 'G'}, 2000) // 8000 bytes: > 1 chunk of base64
	src := Source{Key: "/a.png", PNG: func() ([]byte, error) { calls++; return data, nil }}

	id, err := k.Acquire(src, 4, 3)
	if err != nil {
		t.Fatal(err)
	}
	id2, _ := k.Acquire(src, 4, 3)
	if id2 != id || calls != 1 {
		t.Fatalf("second Acquire: id %d/%d, PNG calls %d", id, id2, calls)
	}
	if id < kittyIDMin || id > kittyIDMax {
		t.Fatalf("id %x out of range", id)
	}

	var out bytes.Buffer
	if err := k.Flush(&out); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	m := reTransmit.FindStringSubmatch(s)
	if m == nil || m[2] != "4" || m[3] != "3" || m[4] != "1" {
		t.Fatalf("transmit command: %q", s[:min(len(s), 120)])
	}
	// The chunks put back together are the data.
	var enc strings.Builder
	for _, part := range regexp.MustCompile(`;([A-Za-z0-9+/=]*)\x1b\\`).FindAllStringSubmatch(s, -1) {
		enc.WriteString(part[1])
	}
	got, err := base64.StdEncoding.DecodeString(enc.String())
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("data not transmitted whole (err %v, %d bytes)", err, len(got))
	}
	if !strings.HasSuffix(s, "\x1b_Gm=0;"+s[strings.LastIndex(s, ";")+1:]) {
		t.Fatalf("last chunk should have m=0")
	}
	out.Reset()
	if k.Flush(&out); out.Len() != 0 {
		t.Fatalf("nothing more to write, got %q", out.String())
	}

	// A region: columns 1..2 of rows 1..2, at (10, 20).
	cells := map[[2]int]cell{}
	k.DrawRegion(collect(cells), 10, 20, id, 1, 1, 2, 5, tcell.StyleDefault)
	if len(cells) != 4 { // the rows are clipped to the image (3)
		t.Fatalf("cells drawn: %d", len(cells))
	}
	c := cells[[2]int{11, 21}] // row 2, column 2 of the image
	if c.r != Placeholder || len(c.comb) != 2 || c.comb[0] != rowColumnDiacritics[2] || c.comb[1] != rowColumnDiacritics[2] {
		t.Fatalf("cell (11,21): %+v", c)
	}
	c = cells[[2]int{10, 20}] // row 1, column 1
	if c.comb[0] != rowColumnDiacritics[1] || c.comb[1] != rowColumnDiacritics[1] {
		t.Fatalf("cell (10,20): %+v", c)
	}
	if fg := c.st.GetForeground(); fg != color.NewRGBColor(int32(id>>16&0xff), int32(id>>8&0xff), int32(id&0xff)) {
		t.Fatalf("color of the id: %v", fg)
	}

	// Another size is another image.
	id3, _ := k.Acquire(src, 8, 6)
	if id3 == id || calls != 2 {
		t.Fatalf("other size: id %d (first %d), PNG calls %d", id3, id, calls)
	}

	// ReleaseKey deletes both.
	out.Reset()
	k.ReleaseKey("/a.png")
	k.Flush(&out)
	for _, i := range []ID{id, id3} {
		if !strings.Contains(out.String(), "\x1b_Ga=d,d=I,i="+itoa(i)+",q=2\x1b\\") {
			t.Fatalf("image %d not deleted: %q", i, out.String())
		}
	}
	if k.Images() != 0 {
		t.Fatalf("images left: %d", k.Images())
	}
	// A deleted image is not drawn.
	clear(cells)
	k.DrawRegion(collect(cells), 0, 0, id, 0, 0, 4, 3, tcell.StyleDefault)
	if len(cells) != 0 {
		t.Fatal("a deleted image was drawn")
	}
}

func itoa(id ID) string { return strconv.FormatUint(uint64(id), 10) }

func TestKittyIdleImagesAreDeleted(t *testing.T) {
	k := NewKitty()
	now := time.Unix(1000, 0)
	k.now = func() time.Time { return now }
	src := Source{Key: "/b.png", PNG: func() ([]byte, error) { return []byte("x"), nil }}
	keep := Source{Key: "/c.png", PNG: func() ([]byte, error) { return []byte("y"), nil }}
	id, _ := k.Acquire(src, 1, 1)
	idKeep, _ := k.Acquire(keep, 1, 1)
	var out bytes.Buffer
	nop := func(int, int, rune, []rune, tcell.Style) {}
	for i := range kittyIdleFrames + 5 {
		if i%2 == 0 {
			k.DrawRegion(nop, 0, 0, idKeep, 0, 0, 1, 1, tcell.StyleDefault)
		} else {
			k.Touch(idKeep) // a pane that kept its cells
		}
		k.Flush(&out)
	}
	if k.Images() != 2 {
		t.Fatal("deleted before the idle time")
	}
	now = now.Add(kittyIdleTime + time.Second)
	out.Reset()
	k.Touch(idKeep)
	k.Flush(&out)
	if k.Images() != 1 || !strings.Contains(out.String(), "i="+itoa(id)+",") {
		t.Fatalf("idle image not deleted: %d images, %q", k.Images(), out.String())
	}
	// Acquired again: given again.
	id2, _ := k.Acquire(src, 1, 1)
	out.Reset()
	k.Flush(&out)
	if !reTransmit.MatchString(out.String()) || id2 == idKeep {
		t.Fatalf("not transmitted again: %q", out.String())
	}
}

func TestKittyReleaseAll(t *testing.T) {
	k := NewKitty()
	k.Acquire(Source{Key: "a", PNG: func() ([]byte, error) { return []byte("a"), nil }}, 1, 1)
	k.Acquire(Source{Key: "b", PNG: func() ([]byte, error) { return []byte("b"), nil }}, 2, 2)
	var out bytes.Buffer
	k.ReleaseAll(&out)
	if n := strings.Count(out.String(), "a=d,d=I"); n != 2 || k.Images() != 0 {
		t.Fatalf("ReleaseAll: %d deletes, %d images left", n, k.Images())
	}
	// The transmissions that were not written are dropped.
	if strings.Contains(out.String(), "a=T") {
		t.Fatal("ReleaseAll wrote a transmission")
	}
}

func TestParseVersion(t *testing.T) {
	for s, want := range map[string][3]int{"0.28.0": {0, 28, 0}, "1.2": {1, 2, 0}, "v1.0.1-dev+abc": {1, 0, 1}} {
		if v, ok := parseVersion(s); !ok || v != want {
			t.Errorf("parseVersion(%q) = %v %v", s, v, ok)
		}
	}
	for _, s := range []string{"", "20240203-110809-5046fc22", "a.b", "1"} {
		if _, ok := parseVersion(s); ok {
			t.Errorf("parseVersion(%q) should fail", s)
		}
	}
}
