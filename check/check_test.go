package check_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/robinvdvleuten/gravi/check"
	"github.com/robinvdvleuten/gravi/notation"
	"github.com/robinvdvleuten/gravi/sim"
)

func findings(t *testing.T, file string) []check.Finding {
	t.Helper()
	res, err := notation.ParseFile(file)
	if err != nil {
		t.Fatal(err)
	}
	s := sim.New(res.Run)
	s.Run()
	return check.Run(res.Run, s, false)
}

// The runs from the Ravensburger construction plan booklet are built and
// tested by many people: the checks must not complain about them.
func TestBookletRunsAreClean(t *testing.T) {
	files, _ := filepath.Glob("../testdata/runs/t_*_*")
	if len(files) == 0 {
		t.Fatal("no booklet runs")
	}
	for _, f := range files {
		for _, x := range findings(t, f) {
			if x.Severity > check.Hint {
				t.Errorf("%s: %s", f, x)
			}
		}
	}
}

// gravi's own example runs never let a marble step down from one tile to the
// next; a step is found in a run that does.
func TestSteps(t *testing.T) {
	files, _ := filepath.Glob("../testdata/runs/[tw]*_*")
	for _, f := range files {
		for _, x := range findings(t, f) {
			if x.Code == "step" {
				t.Errorf("%s: %s", f, x)
			}
		}
	}
	run := parse(t, "step\n11 1Ad\n21 +Za\n") // launch pad, landing one unit lower
	s := sim.New(run)
	s.Run()
	var found bool
	for _, x := range check.Run(run, s, false) {
		found = found || x.Code == "step"
	}
	if !found {
		t.Error("step from the launch pad to the landing not reported")
	}
}

// The example runs are meant to be built: no warnings, no short rails that
// only just reach, and cannons that shoot their marble well upwards.
func TestExamplesAreClean(t *testing.T) {
	files, _ := filepath.Glob("../examples/*.txt")
	for _, f := range files {
		for _, x := range findings(t, f) {
			if x.Severity > check.Hint || x.Code == "steep" || x.Code == "cannon" {
				t.Errorf("%s: %s", f, x)
			}
		}
	}
}

// codes returns the codes of the findings for a run written out.
func codes(t *testing.T, content string) map[string]int {
	t.Helper()
	run := parse(t, content)
	s := sim.New(run)
	s.Run()
	out := map[string]int{}
	for _, x := range check.Run(run, s, false) {
		out[x.Code]++
	}
	return out
}

func TestFlat(t *testing.T) {
	// five junctions in a row on one height, then a rail down to a landing
	if codes(t, "flat\n11 1Ad\n21 1Xa\n31 1Xa\n41 1Xa\n51 1Xa\n61 1Xa sd\n81 Za\n")["flat"] != 1 {
		t.Error("long flat stretch not reported")
	}
	if codes(t, "flat\n11 1Ad\n21 1Xa\n31 1Xa\n41 1Xa\n51 1Xa sd\n71 Za\n")["flat"] != 0 {
		t.Error("four positions on one height reported")
	}
}

// A marble falls through a vortex into a catcher at 43.
func TestSlowOutOfCatcher(t *testing.T) {
	const pillars, top = "catcher\n21 4\n25 4\n53 4\n", "Level 1\n33 ^\n23 +Ad sd\n43 Va\n"
	for _, c := range []struct {
		name, ground string
		found        bool
	}{
		{"switch next to the catcher", "43 1Gc\n44 1S-f\n45 1Mb\n", true},
		{"rail down to the switch", "43 2Gc sc\n55 1S-f\n46 1Mb\n", false},
		{"curves to the landing", "43 Gc\n44 Cb\n45 Ce\n46 Zc\n", false},
	} {
		if n := codes(t, pillars+c.ground+top)["catcher"]; (n > 0) != c.found {
			t.Errorf("%s: %d findings", c.name, n)
		}
	}
}

// Building De Grote Tocht, the marble stopped in the switch next to the
// catcher: Ravensburger never puts them side by side.
func TestUnprovenCombination(t *testing.T) {
	const pillars, top = "unproven\n21 4\n25 4\n53 4\n", "Level 1\n33 ^\n23 +Ad sd\n43 Va\n"
	next := codes(t, pillars+"43 1Gc\n44 1S-f\n"+top)["unproven"]
	rail := codes(t, pillars+"43 2Gc sc\n55 1S-f\n"+top)["unproven"]
	if next != rail+1 {
		t.Errorf("%d hints with the switch next to the catcher, %d with a rail between them; want one more", next, rail)
	}
}

func TestSteepShortRail(t *testing.T) {
	if codes(t, "steep\n11 2+Cd sd\n31 Za\n")["steep"] != 1 {
		t.Error("short rail bridging 5 units not reported")
	}
	if codes(t, "steep\n11 2Cd sd\n31 Za\n")["steep"] != 0 {
		t.Error("short rail bridging 4 units reported")
	}
}

// The warnings agree with what happened when the test runs were built.
func TestBuiltRuns(t *testing.T) {
	want := map[string]string{
		"1-launch-pad":    "flat",
		"2-switch":        "",
		"3-switch-cannon": "cannon", // it fires, onto the same level rail as in 4
		"4-cannon":        "cannon",
		"5-junctions":     "",
		"6-catcher":       "",
	}
	files, _ := filepath.Glob("../testdata/built/*.txt")
	if len(files) != len(want) {
		t.Errorf("%d built runs, want %d", len(files), len(want))
	}
	for name, code := range want {
		var got []string
		for _, x := range findings(t, "../testdata/built/"+name+".txt") {
			if x.Severity > check.Hint {
				got = append(got, x.Code)
			}
		}
		if s := strings.Join(got, " "); s != code {
			t.Errorf("%s: warnings %q, want %q", name, s, code)
		}
	}
}

// A marble from the cannon at 51 climbs to a wide bend at 21.
func TestClimbAfterCannon(t *testing.T) {
	for height, want := range map[string]int{"2": 1, "3": 0} {
		run := "climb\n71 +Aa sa\n51 Ma oSa oSa ma\n21 " + height + "Cd\n12 " + height + "Za\n"
		if n := codes(t, run)["cannon"]; n != want {
			t.Errorf("curve on %s large tiles: %d findings, want %d", height, n, want)
		}
	}
}

func TestSplashSides(t *testing.T) {
	if n := codes(t, "splash\n11 Pa\n")["splash"]; n != 3 {
		t.Errorf("%d open sides of a lone splash reported, want 3", n)
	}
}

// The cannon shoots its marble along a long rail into the narrow track of
// the curve at 61. The examples, which pass, take the wide track instead.
func TestSharpBendAfterCannon(t *testing.T) {
	run := "cannon\n86 1Af of\n85 1Mf lf oSf oSf\n61 2Cb ld\na1 1Cf sb\n93 1Ce sc\na5 1Cb\n96 1Za\n"
	if n := codes(t, run)["cannon"]; n != 1 {
		t.Errorf("%d sharp bends after the cannon reported, want 1", n)
	}
}

// A typo in a base plate line puts the landing eight plates away from the
// rest; the next plate over is fine.
func TestFarBasePlate(t *testing.T) {
	if n := codes(t, "far\n11 Ad\n21 Cd\n_ 1 9\n31 Za\n")["board"]; n != 1 {
		t.Errorf("%d far base plates reported, want 1", n)
	}
	if n := codes(t, "near\n11 Ad\n21 Cd\n_ 1 2\n31 Za\n")["board"]; n != 0 {
		t.Errorf("%d far base plates reported for the next plate, want 0", n)
	}
}

// Row 5 is cut in half in column 2, but not in column 1. A tile below makes
// the board one plate higher, which gives the position its other half.
func TestHalfPosition(t *testing.T) {
	for run, want := range map[string]int{"52 Za": 1, "51 Za": 0, "52 Za\n61 Za": 0} {
		if n := codes(t, "edge\n"+run+"\n")["edge"]; n != want {
			t.Errorf("%q: %d tiles on half a position reported, want %d", run, n, want)
		}
	}
}

func TestCannonHeadroom(t *testing.T) {
	// level 1 on stacks of 3 large tiles: 5 units above a cannon on a small tile
	for _, x := range check.Run(parse(t, "room\n24 3\n44 3\n35 3\n33 +Mb\nLevel 1\n34 ^\n"), nil, false) {
		if x.Code == "headroom" && strings.Contains(x.Message, "Cannon") {
			return
		}
	}
	t.Error("cannon without room for its arch not reported")
}

// Building De Kettingreactie, the rail from the cannon up to level 1 lay on
// the edge of the level and did not click into its tiles.
func TestRailHitsLevel(t *testing.T) {
	const level = "Level 1\n67 ^\n56 "
	for _, c := range []struct {
		name, run string
		found     bool
	}{
		{"edge above the rail", "rails\n55 2+\n59 2+\n87 2+\n26 1Md md oSd oSd\n" + level + "1Cc\n", true},
		{"rail over the edge", "rails\n55 2+\n59 2+\n87 2+\n26 2Md md oSd oSd\n" + level + "2Cc\n", false},
	} {
		if n := codes(t, c.run)["collision"]; (n > 0) != c.found {
			t.Errorf("%s: %d findings", c.name, n)
		}
	}
}

func TestRailThroughPillar(t *testing.T) {
	var found bool
	for _, x := range findings(t, "../testdata/runs/wf_max_elems") {
		if x.Code == "collision" && strings.Contains(x.Message, "pos 77") {
			found = true
		}
	}
	if !found {
		t.Error("rail through the pillar at pos 77 not found")
	}
}

func parse(t *testing.T, content string) *notation.Run {
	t.Helper()
	res := notation.Parse(content, "test")
	if res.Errors > 0 || res.Run == nil {
		t.Fatalf("parse errors: %v", res.Diagnostics)
	}
	return res.Run
}

func TestImpossibleClimb(t *testing.T) {
	// a launch pad on 1 large tile, then a rail up to a curve on 3 large tiles
	run := parse(t, "climb\n11 1Ad sd\n31 3Ca\n")
	s := sim.New(run)
	s.Run()
	var found bool
	for _, x := range check.Run(run, s, false) {
		if x.Code == "uphill" && x.Severity == check.Error {
			found = true
		}
	}
	if !found {
		t.Error("impossible climb not reported")
	}
}

func TestHeadroom(t *testing.T) {
	// level 1 on stacks of 1 large tile, a curve below it on the base plate
	run := parse(t, "room\n24 1\n44 1\n35 1\n33 Ca\nLevel 1\n34 ^\n")
	var found bool
	for _, x := range check.Run(run, nil, false) {
		if x.Code == "headroom" && strings.Contains(x.Message, "pos 33") {
			found = true
		}
	}
	if !found {
		t.Error("missing head room not reported")
	}
}
