package selfupdate

import "testing"

func TestCompare(t *testing.T) {
	t.Parallel()

	if Compare("1.2.0", "1.1.9") <= 0 {
		t.Fatal("expected newer version to compare greater")
	}
	if Compare("1.2.0", "1.2.0") != 0 {
		t.Fatal("expected identical versions to compare equal")
	}
	if Compare("1.2.0", "1.2.1") >= 0 {
		t.Fatal("expected older version to compare lower")
	}
}
