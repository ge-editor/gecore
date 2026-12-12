package tree

import "github.com/ge-editor/gecore"

type LeafContext struct {
	CancelManager *gecore.EventCancelManager
}

// LeafType is a set of factory and policy methods for creating and duplicating a Leaf.
type LeafType interface {
	NewLeaf() Leaf

	// Mainly used for splitting the screen.
	// In the new window created by splitting the screen,
	// a new tree.Leaf of the same type as the parent tree.Leaf before splitting is cloned.
	//
	// For editorleaf.Editor:
	// Create a new tree.Leaf (Editor) and make it the same as leaf *tree.Leaf
	// direction: "right", "bottom" are not referenced
	NewSiblingLeaf(direction string, leaf Leaf) Leaf

	RealName() string         // Immutable canonical name (e.g. "github.com/ge-editor/editorleaf")
	Name() string             // Mutable registered name (e.g. "editorleaf")
	SetRegisteredName(string) // Overrides Name()

	SetCtx(*LeafContext)
	CancelManager() *gecore.EventCancelManager

	// DispatchLeafRequest receives a request routed to this registered leaf type. The
	// request's concrete payload type determines the operation supported by
	// the implementation.
	DispatchLeafRequest(destination, behavior string, flag OpenerFlag, data any, f func(handled bool, err error))
}
