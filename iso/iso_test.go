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
