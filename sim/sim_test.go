package sim_test

import (
	"testing"

	"github.com/robinvdvleuten/gravi/notation"
	"github.com/robinvdvleuten/gravi/sim"
)

// A launch pad sends its marble into a closed ring of six curves: the
// simulation must end and name the marble that keeps rolling.
func TestEndlessLoop(t *testing.T) {
	res := notation.Parse("ring\n23 Aa oc\n24 Cf\n34 Ca\n43 Cb\n32 Cc\n22 Cd\n", "ring")
	if res.Run == nil || res.Errors > 0 {
		t.Fatalf("ring does not parse: %v", res.Diagnostics)
	}
	s := sim.New(res.Run)
	s.Run()
	if len(s.Endless) != 1 {
		t.Errorf("endless marbles %v, want one", s.Endless)
	}
}
