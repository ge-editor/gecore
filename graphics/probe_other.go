//go:build !unix

package graphics

import "time"

// probeTerminal asks nothing where there is no /dev/tty: images are not shown
// unless GE_GRAPHICS=kitty.
func probeTerminal(time.Duration) ProbeResult { return ProbeResult{} }
