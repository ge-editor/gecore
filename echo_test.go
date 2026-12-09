package gecore

import "testing"

func echoTexts(e *EchoStruct) []string {
	var out []string
	for _, t := range e.textArray {
		out = append(out, t.text)
	}
	return out
}

// markShown is what Draw does to the text.
func markShown(e *EchoStruct) {
	for i := range e.textArray {
		e.textArray[i].shown = true
	}
}

func TestEchoClearShown(t *testing.T) {
	e := NewEcho()
	e.AddText("ge 1.0")

	// Not drawn yet: an input keeps it.
	e.ClearShown()
	if got := echoTexts(e); len(got) != 1 {
		t.Fatalf("before a draw: %v", got)
	}

	// Drawn; a background job adds a message; the next draw has not come.
	markShown(e)
	e.AddText("lint: 1 problem")
	e.ClearShown()
	if got := echoTexts(e); len(got) != 1 || got[0] != "lint: 1 problem" {
		t.Fatalf("after an input: %v", got)
	}

	// The same message again after it was drawn: it is new.
	markShown(e)
	e.AddText("lint: 1 problem")
	e.ClearShown()
	if got := echoTexts(e); len(got) != 1 {
		t.Fatalf("a repeated message: %v", got)
	}

	markShown(e)
	e.ClearShown()
	if got := echoTexts(e); len(got) != 0 {
		t.Fatalf("all shown: %v", got)
	}
}
