package booklet

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/robinvdvleuten/gravi/instructions"
	"github.com/robinvdvleuten/gravi/inventory"
	"github.com/robinvdvleuten/gravi/notation"
	"github.com/robinvdvleuten/gravi/scene"
)

// TestSteps checks that the steps hold every instruction line once, that
// their parts add up to the parts of the run, and that every shape of the 3D
// picture is placed in a step.
func TestSteps(t *testing.T) {
	files, _ := filepath.Glob("../testdata/runs/*")
	ex, _ := filepath.Glob("../examples/*.txt")
	for _, f := range append(files, ex...) {
		res, err := notation.ParseFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if res.Run == nil || res.Died != "" {
			continue
		}
		run := res.Run
		var want bytes.Buffer
		if err := instructions.Write(&want, run, instructions.Options{}); err != nil {
			continue
		}
		r, err := record(run, Options{})
		if err != nil {
			t.Fatal(err)
		}
		got := append([]string(nil), r.header...)
		parts := inventory.Counts{}
		placed := map[piece]bool{}
		for _, s := range steps(r.units) {
			for k := range s.pieces {
				placed[k] = true
			}
			if len(s.draws) == 0 || len(s.lines) == 0 {
				t.Errorf("%s: step without picture or text: %q", f, s.lines)
			}
			got = append(got, s.lines...)
			for k, v := range s.parts {
				parts[k] += v
			}
		}
		got = append(got, r.tail...)
		var lines []string
		for _, l := range strings.Split(want.String(), "\n") {
			if l = strings.TrimSpace(l); l != "" {
				lines = append(lines, l)
			}
		}
		if strings.Join(got, "\n") != strings.Join(lines, "\n") {
			t.Errorf("%s: step lines differ from the instructions", f)
		}
		for _, sh := range scene.Build(run, nil) {
			if sh.Kind != scene.Ground && !placed[piece{sh.Kind == scene.Rail, sh.ID}] {
				t.Errorf("%s: %s is in no step", f, sh.Name)
			}
		}
		if a, b := fmt.Sprint(partList(parts)), fmt.Sprint(partList(inventory.Needed(run))); a != b {
			t.Errorf("%s: parts of the steps\n%s\nparts of the run\n%s", f, a, b)
		}
	}
}

func TestWrite(t *testing.T) {
	res, err := notation.ParseFile("../examples/little-run.txt")
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := Write(&b, res.Run, Options{}); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(b.String(), "<svg viewBox="); n < 3 {
		t.Errorf("%d scalable pictures, want one per step and the cover", n)
	}
}

// A basic tile is the frame a catcher sits in: the booklet names it with the
// catcher, not as a part of its own that the pictures do not show.
func TestBasicTileWithInsert(t *testing.T) {
	parts := partList(inventory.Counts{"G": 2, "xG": 2, "C": 1})
	if len(parts) != 2 {
		t.Fatalf("parts %v, want a curve and a catcher", parts)
	}
	for _, p := range parts {
		if strings.Contains(p.Name, "Catcher") && (p.Count != 2 || !strings.Contains(p.Name, "Basic Tile")) {
			t.Errorf("catcher listed as %d× %q", p.Count, p.Name)
		}
	}
}
