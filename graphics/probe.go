package graphics

import (
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ProbeResult is what the terminal answered at startup (Probe).
type ProbeResult struct {
	// Asked: the terminal was asked (there is one, and it answered the
	// device attributes, which every terminal does).
	Asked bool
	// Graphics: the terminal answered OK to a query of the Kitty graphics
	// protocol (a=q).
	Graphics bool
	// Name and Version of the terminal (XTVERSION), when it gave them.
	Name, Version string
}

// The queries of Probe. The graphics query transmits a 1x1 image as id 31
// (a=q: nothing is kept); the device attributes come last, so that their
// answer means that the others were answered if they ever will be.
const (
	queryGraphics = "\x1b_Gi=31,s=1,v=1,a=q,t=d,f=24;AAAA\x1b\\"
	queryVersion  = "\x1b[>0q"
	queryDA1      = "\x1b[c"

	probeTimeout = 500 * time.Millisecond
)

var (
	reGraphicsOK = regexp.MustCompile(`\x1b_Gi=31;OK\x1b\\`)
	reVersion    = regexp.MustCompile(`\x1bP>\|([^\x1b]*)\x1b\\`)
	reDA1        = regexp.MustCompile(`\x1b\[\?[0-9;]*c`)
)

// parseProbe reads the answers of the terminal (all the bytes it sent).
func parseProbe(answer []byte) ProbeResult {
	var r ProbeResult
	r.Asked = reDA1.Match(answer)
	r.Graphics = reGraphicsOK.Match(answer)
	if m := reVersion.FindSubmatch(answer); m != nil {
		r.Name, r.Version = splitTermVersion(string(m[1]))
	}
	return r
}

// splitTermVersion splits the XTVERSION text: "kitty(0.35.2)",
// "ghostty 1.1.3", "WezTerm 20240203-110809-5046fc22".
func splitTermVersion(s string) (name, version string) {
	s = strings.TrimSpace(s)
	if n, v, ok := strings.Cut(s, "("); ok && strings.HasSuffix(v, ")") {
		return strings.TrimSpace(n), strings.TrimSpace(strings.TrimSuffix(v, ")"))
	}
	if n, v, ok := strings.Cut(s, " "); ok {
		return n, strings.TrimSpace(v)
	}
	return s, ""
}

// placeholderTerminals are the terminals known to show the Unicode
// placeholders of the Kitty graphics protocol, from the version given.
// Answering the graphics query is not enough: a terminal can show images
// placed at the cursor without knowing the placeholders.
var placeholderTerminals = map[string][3]int{
	"kitty":   {0, 28, 0},
	"ghostty": {1, 0, 0},
}

// SupportsPlaceholders tells whether the terminal of r is known to show
// Unicode placeholders.
func SupportsPlaceholders(r ProbeResult) bool {
	if !r.Graphics {
		return false
	}
	least, ok := placeholderTerminals[strings.ToLower(r.Name)]
	if !ok {
		return false
	}
	v, ok := parseVersion(r.Version)
	if !ok {
		return false
	}
	for i := range 3 {
		if v[i] != least[i] {
			return v[i] > least[i]
		}
	}
	return true
}

// parseVersion reads "1.2.3" (or "1.2", or "1.2.3-dev...") as three numbers.
func parseVersion(s string) ([3]int, bool) {
	var v [3]int
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	if i := strings.IndexAny(s, "-+ "); i >= 0 {
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

// Mode is how GE_GRAPHICS sets the use of images.
type Mode int

const (
	ModeAuto  Mode = iota // decide with the answers of the terminal
	ModeOff               // never send anything for an image
	ModeKitty             // use the Kitty backend without asking
)

// EnvMode reads GE_GRAPHICS: "off" (or "none", "0"), "kitty", or anything
// else for the automatic choice.
func EnvMode() Mode {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("GE_GRAPHICS"))) {
	case "off", "none", "0", "false", "no":
		return ModeOff
	case "kitty":
		return ModeKitty
	}
	return ModeAuto
}

// eastAsianWide tells whether tcell measures the ambiguous characters as
// two cells (RUNEWIDTH_EASTASIAN): the placeholder is one of them, and the
// terminal draws it in one cell.
func eastAsianWide() bool {
	switch strings.ToLower(os.Getenv("RUNEWIDTH_EASTASIAN")) {
	case "1", "true", "yes":
		return true
	}
	return false
}

// probeResult is what Probe found, for Setup and the F1 information.
var probeResult ProbeResult

// LastProbe returns what Probe found.
func LastProbe() ProbeResult {
	mu.Lock()
	defer mu.Unlock()
	return probeResult
}

// Probe asks the terminal what it can do, before tcell takes it (tcell
// discards the answers of the graphics protocol). It does nothing with
// GE_GRAPHICS=off.
func Probe() ProbeResult {
	if EnvMode() == ModeOff {
		return ProbeResult{}
	}
	r := probeTerminal(probeTimeout)
	mu.Lock()
	probeResult = r
	mu.Unlock()
	return r
}

// Reason tells why images cannot be shown (Setup), for the information
// shown to the user; "" when they can.
var reason string

// Unavailable returns why images cannot be shown, "" when they can.
func Unavailable() string {
	mu.Lock()
	defer mu.Unlock()
	return reason
}

// Setup chooses the backend once tcell has the terminal: colors is the
// number of colors of the screen, w where the commands are written (tcell's
// Tty; nil: none).
func Setup(colors int, w io.Writer) {
	mode := EnvMode()
	why := ""
	r := LastProbe()
	switch {
	case mode == ModeOff:
		why = "GE_GRAPHICS=off"
	case w == nil:
		why = "no terminal"
	case eastAsianWide():
		why = "RUNEWIDTH_EASTASIAN is set (the placeholder cells would be two cells wide)"
	case colors < 1<<24:
		why = "the terminal has no 24-bit color"
	case mode == ModeKitty:
	case !r.Asked:
		why = "the terminal did not answer"
	case !r.Graphics:
		why = "the terminal does not support the Kitty graphics protocol"
	case !SupportsPlaceholders(r):
		name := r.Name
		if name == "" {
			name = "unknown terminal"
		}
		why = "Unicode placeholders are not known to be supported by " + strings.TrimSpace(name+" "+r.Version)
	}
	var b Backend
	if why == "" {
		b = NewKitty()
	}
	mu.Lock()
	current, tty, reason = b, w, why
	mu.Unlock()
}
