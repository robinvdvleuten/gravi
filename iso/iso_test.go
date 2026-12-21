package iso

import (
	"encoding/xml"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/robinvdvleuten/gravi/notation"
	"github.com/robinvdvleuten/gravi/scene"
	"github.com/robinvdvleuten/gravi/sim"
)

// TestRender checks that every run gives a well-formed picture with finite
// coordinates, the same one each time.
func TestRender(t *testing.T) {
	files, _ := filepath.Glob("../testdata/runs/*")
	for _, f := range files {
		res, err := notation.ParseFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if res.Run == nil || res.Died != "" {
			continue
		}
		s := sim.New(res.Run)
		s.Run()
		shapes := scene.Build(res.Run, s)
		all := func(scene.Shape) Style { return Shown }
		svg := Render(res.Run, shapes, all)
		if strings.Contains(svg, "NaN") || strings.Contains(svg, "Inf") {
			t.Errorf("%s: picture has a NaN or Inf coordinate", f)
		}
		d := xml.NewDecoder(strings.NewReader(svg))
		d.Strict = false
		for {
			if _, err := d.Token(); err != nil {
				if err != io.EOF {
					t.Errorf("%s: %v", f, err)
				}
				break
			}
		}
		if Render(res.Run, shapes, all) != svg {
			t.Errorf("%s: two pictures of the same run differ", f)
		}
	}
}

// TestWholePlates checks that the board is drawn up to the edge of its base
// plates, also when the last row and column have no tiles: a plate has 6
// columns of 5 positions, so four plates have 10 rows of 12. In the even
// columns the last row is cut in half at the bottom edge, and the other half
// of such a position is at the top edge: 6 polygons more.
func TestWholePlates(t *testing.T) {
	res := notation.Parse("x\n11 Za\n9b Za\n", "x") // row 9, column 11
	if res.Run == nil {
		t.Fatal(res.Diagnostics)
	}
	svg := Render(res.Run, scene.Build(res.Run, nil), func(scene.Shape) Style { return Shown })
	holes := svg[strings.Index(svg, `stroke="#a8a8a8"`):]
	holes = holes[:strings.Index(holes, "</g>")]
	if n := strings.Count(holes, "<polygon"); n != 120+6 {
		t.Errorf("%d positions drawn, want 126", n)
	}
	if n := strings.Count(svg, `fill="#b8d45a"`); n != 24 {
		t.Errorf("%d green positions drawn, want 24", n)
	}
	for _, l := range []string{">a</text>", ">c</text>"} { // row 10 and column 12
		if !strings.Contains(svg, l) {
			t.Errorf("label %s missing", l)
		}
	}
}
