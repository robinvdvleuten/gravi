package check_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/robinvdvleuten/knikkerbaan/check"
	"github.com/robinvdvleuten/knikkerbaan/notation"
	"github.com/robinvdvleuten/knikkerbaan/sim"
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
	files, _ := filepath.Glob("../testdata/runs/t_basic_*")
	if len(files) == 0 {
		t.Fatal("no booklet runs")
	}
	for _, f := range files {
		for _, x := range findings(t, f) {
			if x.Severity > check.Info {
				t.Errorf("%s: %s", f, x)
			}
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
