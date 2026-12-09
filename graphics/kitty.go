package graphics

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"math/rand/v2"
	"strings"
	"sync"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"
)

// Placeholder is the character of the cells of an image (Unicode placeholder
// of the Kitty graphics protocol).
const Placeholder rune = 0x10EEEE

const (
	// kittyChunk is the size of the base64 data of one command.
	kittyChunk = 4096

	// kittyIdleFrames and kittyIdleTime: an image not drawn for as many
	// frames, and for as long, is deleted from the terminal.
	kittyIdleFrames = 30
	kittyIdleTime   = 30 * time.Second

	// The IDs are 24 bit (the color of the cells); they start at a random
	// place of the upper part, so that two ge in the same terminal hardly
	// ever use the same one.
	kittyIDMin = 0x100000
	kittyIDMax = 0xFFFFFF
)

type kittyKey struct {
	key        string
	cols, rows int
}

type kittyImage struct {
	id        ID
	key       kittyKey
	sent      bool   // the transmit command is written (or queued)
	lastFrame uint64 // the last frame (Flush) it was drawn in
	lastTime  time.Time
}

// Kitty is the backend of the Kitty graphics protocol with Unicode
// placeholders: every image is transmitted with a virtual placement (U=1) of
// its size in cells, and its cells are the placeholder character with the
// diacritics of their row and column, in the color of the image's ID.
type Kitty struct {
	mu      sync.Mutex
	images  map[kittyKey]*kittyImage
	byID    map[ID]*kittyImage
	nextID  ID
	frame   uint64
	drawn   map[ID]bool // drawn since the last Flush
	pending bytes.Buffer
	now     func() time.Time
}

// NewKitty returns a Kitty backend.
func NewKitty() *Kitty {
	return &Kitty{
		images: make(map[kittyKey]*kittyImage),
		byID:   make(map[ID]*kittyImage),
		drawn:  make(map[ID]bool),
		nextID: ID(kittyIDMin + rand.IntN((kittyIDMax-kittyIDMin)/2)),
		now:    time.Now,
	}
}

func (k *Kitty) Name() string { return "kitty" }

func (k *Kitty) allocID() ID {
	for {
		id := k.nextID
		k.nextID++
		if k.nextID > kittyIDMax {
			k.nextID = kittyIDMin
		}
		if _, used := k.byID[id]; !used {
			return id
		}
	}
}

func (k *Kitty) Acquire(src Source, cols, rows int) (ID, error) {
	if cols < 1 || rows < 1 {
		return 0, fmt.Errorf("graphics: empty image area %dx%d", cols, rows)
	}
	cols, rows = min(cols, MaxCells), min(rows, MaxCells)
	key := kittyKey{src.Key, cols, rows}

	k.mu.Lock()
	img, ok := k.images[key]
	k.mu.Unlock()
	if ok && img.sent {
		return img.id, nil
	}

	// The data is made outside of the lock: it may take a while.
	if src.PNG == nil {
		return 0, fmt.Errorf("graphics: no data for %s", src.Key)
	}
	data, err := src.PNG()
	if err != nil {
		return 0, err
	}

	k.mu.Lock()
	defer k.mu.Unlock()
	if img, ok := k.images[key]; ok && img.sent { // made meanwhile
		return img.id, nil
	}
	img = &kittyImage{id: k.allocID(), key: key, lastFrame: k.frame, lastTime: k.now()}
	k.images[key] = img
	k.byID[img.id] = img
	writeKittyTransmit(&k.pending, img.id, cols, rows, data)
	img.sent = true
	return img.id, nil
}

// writeKittyTransmit writes the commands that transmit the PNG data as the
// image id and make a virtual placement of cols x rows cells for it. q=2:
// the terminal answers nothing (tcell would not pass the answer on).
func writeKittyTransmit(w *bytes.Buffer, id ID, cols, rows int, data []byte) {
	enc := base64.StdEncoding.EncodeToString(data)
	first := true
	for first || len(enc) > 0 {
		n := min(len(enc), kittyChunk)
		chunk := enc[:n]
		enc = enc[n:]
		more := 0
		if len(enc) > 0 {
			more = 1
		}
		if first {
			fmt.Fprintf(w, "\x1b_Ga=T,U=1,f=100,t=d,i=%d,c=%d,r=%d,q=2,m=%d;%s\x1b\\", id, cols, rows, more, chunk)
			first = false
		} else {
			fmt.Fprintf(w, "\x1b_Gm=%d;%s\x1b\\", more, chunk)
		}
	}
}

func writeKittyDelete(w *bytes.Buffer, id ID) {
	// d=I: delete the image and free its data.
	fmt.Fprintf(w, "\x1b_Ga=d,d=I,i=%d,q=2\x1b\\", id)
}

// placeholderStyle is style with the color of the image id (24 bit).
func placeholderStyle(style tcell.Style, id ID) tcell.Style {
	return style.Foreground(color.NewRGBColor(int32(id>>16&0xff), int32(id>>8&0xff), int32(id&0xff)))
}

func (k *Kitty) DrawRegion(set CellSetter, x, y int, id ID, srcCol, srcRow, w, h int, style tcell.Style) {
	k.mu.Lock()
	img, ok := k.byID[id]
	if ok {
		k.drawn[id] = true
	}
	k.mu.Unlock()
	if !ok {
		return
	}
	w = min(w, img.key.cols-srcCol)
	h = min(h, img.key.rows-srcRow)
	st := placeholderStyle(style, id)
	for r := range max(h, 0) {
		rd, ok := diacritic(srcRow + r)
		if !ok {
			break
		}
		for c := range max(w, 0) {
			cd, ok := diacritic(srcCol + c)
			if !ok {
				break
			}
			// Both the row and the column are given in every cell (no
			// diacritic is left for the terminal to guess).
			set(x+c, y+r, Placeholder, []rune{rd, cd}, st)
		}
	}
}

func (k *Kitty) Touch(ids ...ID) {
	k.mu.Lock()
	defer k.mu.Unlock()
	for _, id := range ids {
		if _, ok := k.byID[id]; ok {
			k.drawn[id] = true
		}
	}
}

func (k *Kitty) ReleaseKey(key string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	for kk, img := range k.images {
		if kk.key == key {
			k.deleteLocked(img)
		}
	}
}

func (k *Kitty) deleteLocked(img *kittyImage) {
	delete(k.images, img.key)
	delete(k.byID, img.id)
	delete(k.drawn, img.id)
	writeKittyDelete(&k.pending, img.id)
}

func (k *Kitty) Flush(w io.Writer) error {
	k.mu.Lock()
	k.frame++
	now := k.now()
	for id := range k.drawn {
		if img, ok := k.byID[id]; ok {
			img.lastFrame, img.lastTime = k.frame, now
		}
	}
	clear(k.drawn)
	for _, img := range k.images {
		if k.frame-img.lastFrame > kittyIdleFrames && now.Sub(img.lastTime) > kittyIdleTime {
			k.deleteLocked(img)
		}
	}
	if k.pending.Len() == 0 {
		k.mu.Unlock()
		return nil
	}
	out := bytes.Clone(k.pending.Bytes())
	k.pending.Reset()
	k.mu.Unlock()

	_, err := w.Write(out)
	return err
}

func (k *Kitty) ReleaseAll(w io.Writer) error {
	k.mu.Lock()
	var b strings.Builder
	for _, img := range k.images {
		fmt.Fprintf(&b, "\x1b_Ga=d,d=I,i=%d,q=2\x1b\\", img.id)
	}
	clear(k.images)
	clear(k.byID)
	clear(k.drawn)
	k.pending.Reset()
	k.mu.Unlock()
	if b.Len() == 0 {
		return nil
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// Images returns the number of images in the terminal (tests, the F1 info).
func (k *Kitty) Images() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return len(k.images)
}
