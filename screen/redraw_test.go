package screen

import "testing"

func TestPaneCellsIntact(t *testing.T) {
	f := BeginFrame()
	if PaneCellsIntact(0) {
		t.Fatal("a pane that was never drawn")
	}
	shown := f // the pane is drawn in frame f

	BeginFrame()
	if !PaneCellsIntact(shown) {
		t.Fatal("shown in the frame before, nothing over it")
	}

	// Not shown in the frame before (another RootTree was shown).
	BeginFrame()
	if PaneCellsIntact(shown) {
		t.Fatal("a frame was missed")
	}

	// Something drawn over the panes in the frame the pane was shown.
	shown = Frame()
	MarkOverdrawn()
	BeginFrame()
	if PaneCellsIntact(shown) {
		t.Fatal("a popup was drawn over it")
	}

	gen := RedrawGeneration()
	ForceRedraw()
	if RedrawGeneration() == gen {
		t.Fatal("ForceRedraw did not change the generation")
	}
}
