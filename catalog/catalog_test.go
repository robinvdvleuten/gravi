package catalog

import "testing"

func TestTables(t *testing.T) {
	if n, ok := Name("C"); !ok || n != "Curve" {
		t.Fatalf("C = %q", n)
	}
	s, ok := SetByName("Starter Set")
	if !ok || s.ID != 1 {
		t.Fatal("starter set missing")
	}
	if len(Rules["S"]) != 4 || len(Rules["C"]) != 4 {
		t.Fatalf("rules S=%d C=%d", len(Rules["S"]), len(Rules["C"]))
	}
}
