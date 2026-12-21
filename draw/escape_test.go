package draw_test

import (
	"encoding/xml"
	"io"
	"strings"
	"testing"

	"github.com/robinvdvleuten/gravi/draw"
	"github.com/robinvdvleuten/gravi/notation"
)

// A run name with & and < must not break the SVG, nor add tags to it.
func TestRunNameIsEscaped(t *testing.T) {
	res := notation.Parse("Name Tom & Jerry <b>\n11 Za\n", "amp")
	files, err := draw.Render(res.Run, draw.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		d := xml.NewDecoder(strings.NewReader(f.SVG))
		d.Strict = true
		for {
			tok, err := d.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatalf("invalid SVG: %v", err)
			}
			if e, ok := tok.(xml.StartElement); ok && e.Name.Local == "b" {
				t.Fatal("run name added a <b> tag")
			}
		}
	}
}
