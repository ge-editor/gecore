package excommand

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"

	"github.com/ge-editor/gecore/filestore"
)

// HistoryEntry is one executed ESC x input.
//
// Owner says where the command lives: the real name of the leaf type that
// provided it (e.g. "github.com/ge-editor/editorleaf"), or "" for a global
// command. An entry is offered again only where its owner is available, so a
// command of one leaf type does not show up in the history of another.
type HistoryEntry struct {
	Owner string `json:"owner"`
	Input string `json:"input"` // the raw input, command name included
}

type historyFile struct {
	Version int            `json:"version"`
	Entries []HistoryEntry `json:"entries"`
}

// History is the persistent ESC x history, newest first. It is safe for
// concurrent use. With an empty path it only lives in memory.
//
// The file is shared by the running ge. It is what counts: a change is made to
// what is in it at that time, and what the others changed is read again when
// the history is used (refresh).
type History struct {
	mu      sync.Mutex
	path    string
	max     int
	entries []HistoryEntry
	unsaved []HistoryEntry // entries that could not be written, newest first
	stamp   filestore.Stamp
}

// LoadHistory reads the history from path (a missing file is an empty
// history) and keeps at most max entries. The returned History is usable even
// when err != nil (an unreadable or corrupted file starts an empty history,
// which the next Add replaces; the file
// is kept as "<path>.corrupt").
func LoadHistory(path string, max int) (*History, error) {
	h := &History{path: path, max: max}
	if path == "" {
		return h, nil
	}
	stamp := filestore.StampOf(path)
	entries, err := readHistory(path)
	if err != nil {
		return h, err
	}
	h.stamp = stamp
	h.entries = capEntries(entries, max)
	return h, nil
}

// refresh reads the file again when another ge has written it. The caller
// holds the lock.
func (h *History) refresh() {
	if h.path == "" {
		return
	}
	stamp := filestore.StampOf(h.path)
	if h.stamp.Same(stamp) {
		return
	}
	disk, err := readHistory(h.path)
	if err != nil {
		return // keep what is in memory
	}
	h.stamp = stamp
	h.entries = mergeEntries(h.unsaved, disk, h.max)
}

// update makes a change to the entries of the file and writes them. The
// caller holds the lock.
func (h *History) update(change func([]HistoryEntry) []HistoryEntry) error {
	var entries []HistoryEntry
	err := filestore.Update(h.path, func(old []byte) ([]byte, error) {
		base, err := parseHistory(old)
		if err != nil {
			// Broken: keep it for the user, and go on with what was read
			// before.
			if err := filestore.SetAside(h.path); err != nil {
				return nil, err
			}
			base = h.entries
		} else if old == nil {
			base = h.entries // no file (any more)
		}
		entries = change(base)
		return json.MarshalIndent(historyFile{Version: 1, Entries: entries}, "", "  ")
	})
	if err != nil {
		return err
	}
	h.entries, h.unsaved = entries, nil
	h.stamp = filestore.Stamp{} // read what is there at the next use
	return nil
}

// Add records input as the newest entry of owner. An older identical entry
// (same owner and input) is dropped, the oldest entries beyond the limit are
// dropped, and the file is rewritten. Blank input is ignored.
//
// Entries another ge instance wrote in the meantime stay, and entries it
// removed do not come back. The in-memory history is updated even when the
// returned error says the file could not be written; the entry is then written
// with the next one.
func (h *History) Add(owner, input string) error {
	input = strings.TrimSpace(input)
	if input == "" {
		return nil
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	added := []HistoryEntry{{Owner: owner, Input: input}}
	if h.path == "" {
		h.entries = mergeEntries(added, h.entries, h.max)
		return nil
	}
	added = mergeEntries(added, h.unsaved, h.max)
	err := h.update(func(entries []HistoryEntry) []HistoryEntry {
		return mergeEntries(added, entries, h.max)
	})
	if err != nil {
		h.unsaved = added
		h.entries = mergeEntries(added, h.entries, h.max)
	}
	return err
}

// Remove deletes the entries with this input whose owner accept approves (nil:
// any owner), also from the file. Only the requested ones disappear, not what
// other ge instances wrote in the meantime.
func (h *History) Remove(input string, accept func(owner string) bool) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	without := func(entries []HistoryEntry) []HistoryEntry {
		kept := make([]HistoryEntry, 0, len(entries))
		for _, e := range entries {
			if e.Input == input && (accept == nil || accept(e.Owner)) {
				continue
			}
			kept = append(kept, e)
		}
		return kept
	}
	h.entries = without(h.entries)
	h.unsaved = without(h.unsaved)
	if h.path == "" {
		return nil
	}
	return h.update(func(entries []HistoryEntry) []HistoryEntry {
		return without(mergeEntries(h.unsaved, entries, h.max))
	})
}

// Inputs returns the inputs of the entries whose owner accept approves,
// newest first, without duplicates.
func (h *History) Inputs(accept func(owner string) bool) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.refresh()

	var inputs []string
	seen := map[string]bool{}
	for _, e := range h.entries {
		if accept != nil && !accept(e.Owner) {
			continue
		}
		if seen[e.Input] {
			continue
		}
		seen[e.Input] = true
		inputs = append(inputs, e.Input)
	}
	return inputs
}

// mergeEntries returns front followed by the entries of rest that are not in
// front already, cut to max entries (max <= 0: no limit).
func mergeEntries(front, rest []HistoryEntry, max int) []HistoryEntry {
	merged := make([]HistoryEntry, 0, len(front)+len(rest))
	seen := make(map[HistoryEntry]bool, len(front)+len(rest))
	for _, list := range [][]HistoryEntry{front, rest} {
		for _, e := range list {
			if seen[e] {
				continue
			}
			seen[e] = true
			merged = append(merged, e)
		}
	}
	return capEntries(merged, max)
}

func capEntries(entries []HistoryEntry, max int) []HistoryEntry {
	if max > 0 && len(entries) > max {
		return entries[:max]
	}
	return entries
}

func readHistory(path string) ([]HistoryEntry, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	return parseHistory(b)
}

func parseHistory(b []byte) ([]HistoryEntry, error) {
	if b == nil {
		return nil, nil
	}
	var f historyFile
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, err
	}
	return f.Entries, nil
}
