// Package graphics shows images in the terminal: the drawing backend of the
// embedded contents (images, and later the pages of documents and videos).
//
// The editor lays an image out in cells and draws, for every cell of it, what
// the backend gives (DrawRegion). The backend alone knows how the terminal is
// told about the image: the Kitty graphics protocol with Unicode placeholders
// for now (kitty.go), where every cell of an image is an ordinary character
// cell of tcell, so that the image moves, is clipped and is overwritten with
// the cells.
//
// The backend is chosen once, at startup: Probe asks the terminal before tcell
// takes it, Setup decides with what tcell then knows. Without a backend
// (Current() == nil) nothing is ever sent to the terminal for an image.
//
// The images given to the terminal are kept by a key (the file and its size in
// cells): Acquire gives the same ID while the image is drawn, and an image not
// drawn for a while is deleted from the terminal (Flush). ReleaseKey deletes
// the images of a file at once, ReleaseAll all of them (at the end).
package graphics

import (
	"io"
	"sync"

	"github.com/gdamore/tcell/v3"
)

// ID is the number of an image given to the terminal.
type ID uint32

// CellSetter puts a cell on the screen (tcell.Screen.SetContent, or the
// editor's own function that keeps the cells inside its pane).
type CellSetter func(x, y int, primary rune, combining []rune, style tcell.Style)

// Source is an image to give to the terminal. PNG is called only when the
// image is not in the terminal yet.
type Source struct {
	// Key names the image: the same Key is the same picture (a path and its
	// modification time, say).
	Key string
	// PNG gives the image as PNG data.
	PNG func() ([]byte, error)
}

// Backend is a way to show images in the terminal.
type Backend interface {
	// Name is the name of the backend ("kitty").
	Name() string

	// Acquire makes the image src available in cols x rows cells, and
	// returns its ID. It is called for every draw of the image: an image
	// already given to the terminal is not given again.
	Acquire(src Source, cols, rows int) (ID, error)

	// DrawRegion draws the cells of the image id from (srcCol, srcRow), w
	// columns and h rows of them, with their top left cell at (x, y).
	DrawRegion(set CellSetter, x, y int, id ID, srcCol, srcRow, w, h int, style tcell.Style)

	// Touch tells that the images ids are still on the screen, drawn in an
	// earlier frame (a pane that did not draw itself again keeps its cells).
	Touch(ids ...ID)

	// ReleaseKey deletes from the terminal the images of src.Key (at every
	// size), when the file is closed.
	ReleaseKey(key string)

	// Flush writes to the terminal what the images drawn since the last
	// Flush need, and deletes the ones that were not drawn for a while. It is
	// called once per frame, before tcell's Show.
	Flush(w io.Writer) error

	// ReleaseAll deletes all the images given to the terminal.
	ReleaseAll(w io.Writer) error
}

var (
	mu      sync.Mutex
	current Backend
	tty     io.Writer
)

// Current returns the backend in use, or nil when images cannot be shown.
func Current() Backend {
	mu.Lock()
	defer mu.Unlock()
	return current
}

// SetBackend sets the backend in use and where it writes (nil b: none).
// Tests may use it.
func SetBackend(b Backend, w io.Writer) {
	mu.Lock()
	defer mu.Unlock()
	current, tty = b, w
}

// FlushFrame writes to the terminal what the images of the frame need
// (Backend.Flush). It is called before tcell's Show.
func FlushFrame() {
	mu.Lock()
	b, w := current, tty
	mu.Unlock()
	if b == nil || w == nil {
		return
	}
	_ = b.Flush(w)
}

// Shutdown deletes all the images from the terminal: at the end, before
// tcell gives the terminal back.
func Shutdown() {
	mu.Lock()
	b, w := current, tty
	mu.Unlock()
	if b == nil || w == nil {
		return
	}
	_ = b.ReleaseAll(w)
}
