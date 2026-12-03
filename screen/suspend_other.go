//go:build !unix

package screen

// Suspend does nothing where there is no job control (Windows): the screen
// stays as it is. (It must exist: the screen would otherwise get tcell's
// Suspend, which gives the terminal back and never takes it again.)
func (screen *Screen) Suspend() {}
