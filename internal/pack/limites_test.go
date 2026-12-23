package pack

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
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
	permis := []string{"Épée à deux mains, cœur « naïf » — 3½", "ligne\nsuivante\tet tabulation\r\n", "🔥 ❤️ 1️⃣ 👍🏽 ‼️ ℹ️ ©️ ☎︎", "🙂‍↔️ 🙂‍↕️ 👁️‍🗨️", "👩‍🚀 👨‍👩‍👧‍👦 🏳️‍🌈 👩🏽‍⚕️",
		"🏴\U000e0067\U000e0062\U000e0073\U000e0063\U000e0074\U000e007f", "e\u0301", "Ωмега 漢字 שלום", "espace\u00a0insécable"}
	for _, s := range permis {
		if propre, r, vu := trier(s); vu || propre != s {
			t.Errorf("%q : U+%04X refusé", s, r)
		}
		if _, err := Lire(modifier(t, "titre", s)); err != nil && !strings.Contains(err.Error(), "titre") {
			t.Errorf("%q : %v", s, err)
		}
	}
	for _, r := range "\x00\x07\x1b\x7f\u0085\u00ad\u061c\u200b\u200c\u200d\u200e\u200f\u2028\u2029\u202a\u202e\u2060\u2066\u2069\ufeff\u3164\u2800\ue000\U000e0041\U000e0100\ufe00\ufe0e\ufe0f\u180b\u180f\u2065\ufff0\U000e0080" {
		s := "Bon" + string(r) + "jour"
		propre, x, vu := trier(s)
		if !vu || x != r {
			t.Errorf("U+%04X accepté", r)
		}
		if propre != "Bonjour" {
			t.Errorf("U+%04X : %q", r, propre)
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
	// des suites où chacun s'appuierait sur le précédent : il n'en reste rien
	for s, attendu := range map[string]string{
		"a\ufe0f\u200d\ufe0f\u200d\ufe0f":     "a",
		"a\ufe0f\u200d🔥":                      "a🔥",
		"🔥\ufe0f\ufe0f\ufe0e":                 "🔥\ufe0f",
		"🔥\u200d\u200b🔥":                      "🔥🔥",
		"🏴" + strings.Repeat("\U000e0061", 9): "🏴" + strings.Repeat("\U000e0061", 7),
	} {
		propre, _, vu := trier(s)
		if !vu || propre != attendu {
			t.Errorf("%q : %q", s, propre)
		}
		if _, _, encore := trier(propre); encore {
			t.Errorf("%q : nettoyé en deux fois", s)
		}
	}
	// et le coût reste proportionnel à la longueur
	debut := time.Now()
	trier("🏴" + strings.Repeat("\U000e0061", 2_000_000))
	if d := time.Since(debut); d > 2*time.Second {
		t.Errorf("deux millions de signes : %v", d)
	}
	e := []byte(`{"type":"voie","nom":"Gu\u202eé"}`)
	if _, err := LireElement(e); err == nil {
		t.Error("élément reçu avec un renversement accepté")
	}
	if x, err := LireElementRange(e); err != nil || x.Nom != "Gué" {
		t.Errorf("élément rangé : %v %v", x, err)
	}
}

func TestClesReservees(t *testing.T) {
	for _, cle := range []string{"constructor", "prototype", "__proto__"} {
		for _, chemin := range []string{"cle", "caracteristiques.0.cle", "ressources.0.cle", "champs.0.cle", "competences.0.cle", "derivees.0.cle", "attaques.0.cle",
			"jets.0.cle", "jets.0.paliers.0.cle", "parcours.types.0.cle", "combat.etats.0.cle", "repos.0.cle", "progression.etapes.0.cle", "emplacements.0.cle",
			"monnaies.0.cle", "creatures.tailles.0.cle", "rencontre.conditions.0.cle", "rencontre.verdicts.0.cle"} {
			if _, err := Lire(modifier(t, chemin, cle)); err == nil || !strings.Contains(err.Error(), "clé") {
				t.Errorf("%s = %s : %v", chemin, cle, err)
			}
		}
		for _, chemin := range []string{"textes", "listes", "termes"} {
			if _, err := Lire(modifier(t, chemin, map[string]any{cle: "x"})); err == nil || !strings.Contains(err.Error(), "réservés") {
				t.Errorf("%s.%s : %v", chemin, cle, err)
			}
		}
	}
	if _, err := Lire(modifier(t, "caracteristiques.0.nom", "constructor")); err != nil {
		t.Errorf("un nom n'est pas une clé : %v", err)
	}
}

// Le plafond des textes vaut à la lecture, et pour un pack assemblé élément par élément.
func TestTextesPlafonnes(t *testing.T) {
	textes := func(octets int) map[string]any {
		m := map[string]any{}
		for i := 0; octets > 0; i++ {
			n := min(octets, texteMax)
			m[fmt.Sprintf("t%d", i)] = strings.Repeat("a", n)
			octets -= n
		}
		return m
	}
	if _, err := Lire(modifier(t, "textes", textes(TextesRegles-50<<10))); err != nil {
		t.Errorf("sous le plafond : %v", err)
	}
	if _, err := Lire(modifier(t, "textes", textes(TextesRegles))); err == nil || !strings.Contains(err.Error(), "trop de texte hors") {
		t.Errorf("au-delà, hors des éléments : %v", err)
	}
	elements := func(n int) []Element {
		p := lu(t)
		l := slices.Clone(p.Elements())
		for i := range n {
			l = append(l, Element{Type: p.Parcours.Types[0].Cle, Nom: fmt.Sprintf("Élément %d", i), Description: strings.Repeat("a", 10_000)})
		}
		return l
	}
	if _, err := lu(t).AvecElements(elements(400)).Compiler(); err != nil {
		t.Errorf("quatre cents éléments de dix mille caractères : %v", err)
	}
	if _, err := lu(t).AvecElements(elements(430)).Compiler(); err == nil || !strings.Contains(err.Error(), "trop de texte : ") {
		t.Errorf("au-delà du total : %v", err)
	}
}
