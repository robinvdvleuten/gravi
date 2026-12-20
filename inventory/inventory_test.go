package inventory

import "testing"

// gravi's check_num_elements computes `$needed->{1} || 0 - $owned->{1}`,
// which hides a shortage of small height tiles. 14 small tiles with one
// Starter Set (12 small tiles) must be reported as 2 missing.
func TestSmallTileShortage(t *testing.T) {
	needed := Counts{"+": 14, "1": 30, "C": 5}
	c := Compare(needed, StarterSet().Owned())
	if c.Missing["+"] != 2 {
		t.Fatalf("missing small tiles = %d, want 2 (missing: %v)", c.Missing["+"], c.Missing)
	}
}

func TestSmallTilesReplaceLargeOnes(t *testing.T) {
	needed := Counts{"1": 42, "+": 2}
	c := Compare(needed, StarterSet().Owned())
	if len(c.Missing) != 0 {
		t.Fatalf("unexpected missing elements: %v", c.Missing)
	}
	if c.Needed["+"] != 6 {
		t.Fatalf("small tiles used = %d, want 6", c.Needed["+"])
	}
}

func TestDigitStacks(t *testing.T) {
	// a "4" stack is 4 large tiles; 11 of them need 44 large tiles: the
	// Starter Set has 40, and 8 of its 12 small tiles make up the rest
	c := Compare(Counts{"4": 11}, StarterSet().Owned())
	if len(c.Missing) != 0 || c.Needed["1"] != 44 || c.Needed["+"] != 8 {
		t.Fatalf("needed %v missing %v", c.Needed, c.Missing)
	}
}

func TestParseMaterial(t *testing.T) {
	m, errs := ParseMaterial("Owner Robin *\n1 Starter Set\n1 Trax\n-1 C\n")
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if m.Owner != "Robin" || !m.Main {
		t.Fatalf("owner %q main %v", m.Owner, m.Main)
	}
	o := m.Owned()
	if o["C"] != 21+7-1 || o["1"] != 56 {
		t.Fatalf("C=%d 1=%d", o["C"], o["1"])
	}
}
