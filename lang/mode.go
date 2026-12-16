package lang

import (
	"github.com/gdamore/tcell/v3"
)

// Event is a highlight event.
type Event struct {
	Row       uint32      // row number (0-based)
	Column    uint32      // column number (0-based) byte column
	EventType string      // event kind ("start" or "end")
	Color     tcell.Style // associated color
	NodeType  string      // node kind
}

type Mode interface {
	Name() string

	HasMatchingExtension(filePath string) bool

	// Format formats source code and restores the cursor position.
	// The cursor position based on byte indices
	// Format(source [][]byte, cursorRow, cursorCol int) ([][]byte, int, int, error)

	IsFormattingBeforeSave() bool
	Formatting(source []byte) ([]byte, error)

	GetDefaultTabWidth() int
	GetTabWidth() int
	SetTabWidth(int)

	GetDefaultSoftTab() bool
	GetSoftTab() bool
	SetSoftTab(bool)

	RecommendedColumnWidth() int
	PageLineCount() int

	// ShowTrailingWhitespace reports whether spaces and tabs at the end of
	// a line are drawn with a background color in this mode.
	ShowTrailingWhitespace() bool
}

// FileFormatter is implemented by a Mode whose formatter needs the path of
// the file (optional): clang-format finds the .clang-format of the project
// from it. When the Mode implements it, the buffer is formatted before saving
// (IsFormattingBeforeSave) with FormattingFile instead of Formatting.
type FileFormatter interface {
	FormattingFile(path string, source []byte) ([]byte, error)
}

// LanguageServerFormatter is implemented by a Mode whose buffers are
// formatted by the language server before they are saved (optional), as
// ESC x lsp-format does. The request is answered later, so it is not done
// by Formatting (IsFormattingBeforeSave stays false): the editor asks the
// server, applies its edits, and saves then. Where no language server has the
// buffer, or it does not answer in time, the buffer is saved as it is.
type LanguageServerFormatter interface {
	FormatOnSaveWithLanguageServer() bool
}
