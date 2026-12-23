package pack

import (
	"strings"
	"testing"
)

func TestNiveauMaxPlafonne(t *testing.T) {
	if _, err := Lire(modifier(t, "progression.niveau_max", 100)); err != nil {
		t.Fatalf("100 niveaux : %v", err)
	}
	for _, n := range []int{101, 1_000_000} {
		if _, err := Lire(modifier(t, "progression.niveau_max", n)); err == nil || !strings.Contains(err.Error(), "progression.niveau_max") {
			t.Errorf("%d niveaux : %v", n, err)
		}
	}
}
