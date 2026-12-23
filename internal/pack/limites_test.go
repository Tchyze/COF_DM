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

func TestInvisibles(t *testing.T) {
	permis := []string{"Épée à deux mains, cœur « naïf » — 3½", "ligne\nsuivante\tet tabulation\r\n", "🔥 ❤️ 1️⃣ 👍🏽", "👩‍🚀 👨‍👩‍👧‍👦 🏳️‍🌈 👩🏽‍⚕️",
		"🏴\U000e0067\U000e0062\U000e0073\U000e0063\U000e0074\U000e007f", "e\u0301", "Ωмега 漢字 שלום", "espace\u00a0insécable"}
	for _, s := range permis {
		if r, vu := invisible(s); vu || sansInvisibles(s) != s {
			t.Errorf("%q : U+%04X refusé", s, r)
		}
		if _, err := Lire(modifier(t, "titre", s)); err != nil && !strings.Contains(err.Error(), "titre") {
			t.Errorf("%q : %v", s, err)
		}
	}
	for _, r := range "\x00\x07\x1b\x7f\u0085\u00ad\u061c\u200b\u200c\u200d\u200e\u200f\u2028\u2029\u202a\u202e\u2060\u2066\u2069\ufeff\u3164\u2800\ue000\U000e0041\U000e0100" {
		s := "Bon" + string(r) + "jour"
		if x, vu := invisible(s); !vu || x != r {
			t.Errorf("U+%04X accepté", r)
		}
		if sansInvisibles(s) != "Bonjour" {
			t.Errorf("U+%04X : %q", r, sansInvisibles(s))
		}
		for _, chemin := range []string{"titre", "caracteristiques.0.nom", "progression.aide"} {
			if _, err := Lire(modifier(t, chemin, s)); err == nil || !strings.Contains(err.Error(), "invisible") {
				t.Errorf("%s avec U+%04X : %v", chemin, r, err)
			}
		}
		// déjà rangé, il se nettoie : l'univers reste lisible
		if p, err := LireRange(modifier(t, "titre", s)); err != nil || p.Titre != "Bonjour" {
			t.Errorf("relecture avec U+%04X : %v", r, err)
		}
	}
	e := []byte(`{"type":"voie","nom":"Gu\u202eé"}`)
	if _, err := LireElement(e); err == nil {
		t.Error("élément reçu avec un renversement accepté")
	}
	if x, err := LireElementRange(e); err != nil || x.Nom != "Gué" {
		t.Errorf("élément rangé : %v %v", x, err)
	}
}
