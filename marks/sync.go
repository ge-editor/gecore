package marks

import (
	"encoding/json"

	"github.com/ge-editor/gecore/filestore"
	"github.com/ge-editor/gelog"
)

// markBytes is what tells whether a mark changed. json.Marshal compacts
// ExtraData, so the indentation of the file makes no difference.
func markBytes(s StoredMark) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// Sync writes the changes made here to marks.json and takes over those that
// other running ge made. It does nothing when there are neither. It runs
// periodically (StartAutoSave); a list of the marks calls it before it is
// shown.
//
// Only what was changed here is written: a mark that was only read never
// replaces the one of the file. A mark that is gone from the file was removed
// by another ge and goes here too, even when it was moved here since.
func (m *MarksStruct) Sync() error {
	m.syncMu.Lock()
	defer m.syncMu.Unlock()

	path, err := marksFilePath()
	if err != nil {
		return err
	}
	stamp := filestore.StampOf(path)
	m.mu.RLock()
	idle := !m.dirty && m.stamp.Same(stamp)
	dirty := m.dirty
	m.mu.RUnlock()
	if idle {
		return nil
	}

	if !dirty { // only read: no lock and no write
		if !stamp.Exists() {
			return nil // removed by hand: keep the marks
		}
		disk, err := marksLoad()
		if err != nil {
			return err
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		_, _, err = m.mergeLocked(disk, true)
		m.stamp = stamp
		return err
	}

	var written map[string]string
	var deleted int
	err = filestore.Update(path, func(old []byte) ([]byte, error) {
		// Without a file, or with a broken one, the marks here are all
		// there is: none of them was removed by another ge.
		var disk []StoredMark
		inFile := false
		if old != nil {
			parsed, err := parseMarks(old)
			if err != nil {
				gelog.Error("marks: "+path+" is broken, kept as .corrupt", "err", err)
				if err := filestore.SetAside(path); err != nil {
					return nil, err
				}
			} else {
				disk, inFile = parsed, true
			}
		}

		m.mu.Lock()
		defer m.mu.Unlock()
		list, bytes, err := m.mergeLocked(disk, inFile)
		if err != nil {
			return nil, err
		}
		written, deleted = bytes, len(m.deleted)
		m.dirty = false // what changes from here on is for the next time
		return json.MarshalIndent(list, "", "  ")
	})

	m.mu.Lock()
	defer m.mu.Unlock()
	if err != nil {
		gelog.Error("marks: save", "err", err)
		m.dirty = true
		return err
	}
	m.base = written
	m.deleted = m.deleted[deleted:]
	m.stamp = filestore.Stamp{} // see what is there at the next time
	return nil
}

// mergeLocked merges the marks of the file into m.marks, and returns the
// result, also as markBytes by ID. The order is that of the file, after the
// marks added here. The caller holds m.mu.
func (m *MarksStruct) mergeLocked(disk []StoredMark, inFile bool) ([]StoredMark, map[string]string, error) {
	deleted := make(map[string]bool, len(m.deleted))
	for _, id := range m.deleted {
		deleted[id] = true
	}

	type held struct {
		mark    Mark
		stored  StoredMark
		changed bool // here, since base
	}
	here := make(map[string]held, len(m.marks))
	marks := make([]Mark, 0, len(m.marks))
	list := make([]StoredMark, 0, len(m.marks))
	bytes := make(map[string]string, len(m.marks))
	add := func(mk Mark, s StoredMark) {
		if _, dup := bytes[s.ID]; dup {
			return
		}
		marks = append(marks, mk)
		list = append(list, s)
		bytes[s.ID] = markBytes(s)
	}

	for _, mk := range m.marks {
		s, err := mk.GetStoredMark()
		if err != nil {
			return nil, nil, err
		}
		base, known := m.base[s.ID]
		here[s.ID] = held{mark: mk, stored: s, changed: !known || markBytes(s) != base}
		if !known || !inFile { // added here, or there is no file
			add(mk, s)
		}
	}
	base := make(map[string]string, len(disk))
	for i := range disk {
		s := disk[i]
		base[s.ID] = markBytes(s)
		if deleted[s.ID] {
			continue
		}
		h, ok := here[s.ID]
		switch {
		case ok && (h.changed || markBytes(h.stored) == base[s.ID]):
			add(h.mark, h.stored)
		default: // new, or changed by another ge
			add(&s, s)
		}
	}

	same := len(marks) == len(m.marks)
	for i := 0; same && i < len(marks); i++ {
		same = marks[i] == m.marks[i]
	}
	if !same {
		m.marks = marks
		m.version.Add(1)
	}
	if inFile {
		m.base = base
	}
	return list, bytes, nil
}
