package des

import (
	"fmt"
	"strings"
	"testing"
)

func n(v int) *int { return &v }

func jeuVeille(t *testing.T) *Jeu {
	t.Helper()
	return NouveauJeu([]Symbole{{Cle: "lueur", Nom: "Lueur", Vaut: n(1)}, {Cle: "ombre", Nom: "Ombre", Vaut: n(-1)}, {Cle: "echo", Nom: "Écho"}},
		[]Sorte{{Cle: "veille", Nom: "Dé de veille", Faces: []Face{{Fois: 2}, {Symboles: map[string]int{"lueur": 1}, Fois: 3}, {Symboles: map[string]int{"lueur": 1, "echo": 1}}}},
			{Cle: "brume", Nom: "Dé de brume", Faces: []Face{{}, {Symboles: map[string]int{"ombre": 1}, Fois: 2}, {Valeur: n(3), Symboles: map[string]int{"ombre": 2}}}}},
		func(ou, f string, a ...any) { t.Fatalf("%s : %s", ou, fmt.Sprintf(f, a...)) })
}

func TestDesDuPack(t *testing.T) {
	j := jeuVeille(t)
	suite(t, 5, 4, 6, 4)
	r, err := j.Lancer("1d8 + 2dVEILLE - 1dBrume")
	if err != nil || r.Formule != "1d8 + 2dveille - 1dbrume" || r.Detail != "1d8[5] + 2dveille[Lueur,Lueur Écho] − 1dbrume[3 Ombre×2]" ||
		r.Symboles["lueur"] != 2 || r.Symboles["echo"] != 1 || r.Symboles["ombre"] != -2 || !r.SansTotal || len(r.Des) != 3 || r.Nat != 5 {
		t.Fatalf("%+v %v", r, err)
	}
	suite(t, 1, 4)
	if r, err := j.Lancer("2dbrumekh1"); err != nil || r.Total != 1 || r.SansTotal || r.Detail != "2dbrumekh1[(–),3 Ombre×2]" {
		t.Fatalf("%+v %v", r, err)
	}
	// dégâts : une face compte sa valeur et ses symboles ; au maximum, la face qui compte le plus
	suite(t, 4, 2)
	if n, d, err := j.LancerDegats("2dbrume+4", 2, "des", Encore{}, De); err != nil || n != 4 || d != "2dbrume[3 Ombre×2,Ombre] + 4, dés × 2" {
		t.Fatalf("%d %s %v", n, d, err)
	}
	if n, _, err := j.LancerDegats("2dbrume+4", 2, "max", Encore{}, De); err != nil || n != 8 {
		t.Fatalf("%d %v", n, err)
	}
}

func TestExplose(t *testing.T) {
	suite(t, 6, 6, 2, 3)
	r, err := Lancer("2d6!+1")
	if err != nil || r.Total != 18 || r.Detail != "2d6![6+6+2,3] + 1" || r.Formule != "2d6! + 1" {
		t.Fatalf("%+v %v", r, err)
	}
	ancien := De
	defer func() { De = ancien }()
	De = func(f int) int { return f }
	if r, _ := Lancer("1d2!"); r.Total != 2*(explosionsMax+1) {
		t.Fatalf("explosion sans fin : %+v", r)
	}
	if n, _, _ := (*Jeu)(nil).LancerDegats("2d6!", 1, "max", Encore{}, De); n != 12 { // au maximum, sans exploser
		t.Fatal(n)
	}
}

// Toute écriture ambiguë ou inconnue est refusée, avec quoi écrire.
func TestNotationRefusee(t *testing.T) {
	j := jeuVeille(t)
	for f, dit := range map[string]string{
		"2veille":     "écrivez « 2dveille »",
		"veille":      "écrivez « 1dveille »",
		"2d6kh1!":     "écrivez « 2d6!kh1 »",
		"2dveile":     "ceux du pack système : veille, brume",
		"2dveille!":   "ne vaut que pour un dé ordinaire",
		"2dveillekh1": "pas de valeur à comparer",
	} {
		if _, err := j.Lancer(f); err == nil || !strings.Contains(err.Error(), dit) {
			t.Errorf("%s : %v", f, err)
		}
	}
	for f, dit := range map[string]string{"1dveille": "« Écho » n'a pas de valeur", "1d6+2dnul": "inconnu"} {
		if _, _, err := j.LancerDegats(f, 1, "", Encore{}, De); err == nil || !strings.Contains(err.Error(), dit) {
			t.Errorf("%s : %v", f, err)
		}
	}
	if _, err := Lancer("1dveille"); err == nil || !strings.Contains(err.Error(), "n'a pas de dé à lui") {
		t.Error(err)
	}
	if Syntaxe("2dveille+1") != nil || Syntaxe("2veille") == nil {
		t.Error("forme seule")
	}
}

func TestJeuRefuse(t *testing.T) {
	deux := []Face{{Fois: 2}}
	for dit, x := range map[string]struct {
		s []Symbole
		d []Sorte
	}{
		"commence par une lettre":     {d: []Sorte{{Cle: "8veille", Nom: "V", Faces: deux}}},
		"dé ordinaire":                {d: []Sorte{{Cle: "d8", Nom: "V", Faces: deux}}},
		"dés à garder":                {d: []Sorte{{Cle: "kh1", Nom: "V", Faces: deux}}},
		"se lirait aussi « 2dv »":     {d: []Sorte{{Cle: "v", Nom: "V", Faces: deux}, {Cle: "vkh", Nom: "W", Faces: deux}}},
		"se lirait aussi comme un dé": {d: []Sorte{{Cle: "v", Nom: "V", Faces: deux}, {Cle: "dv", Nom: "W", Faces: deux}}},
		"en double":                   {d: []Sorte{{Cle: "v", Nom: "V", Faces: deux}, {Cle: "v", Nom: "W", Faces: deux}}},
		"de 2 à 100 faces":            {d: []Sorte{{Cle: "v", Nom: "V", Faces: []Face{{}}}}},
		"symbole « nul » inconnu":     {d: []Sorte{{Cle: "v", Nom: "V", Faces: []Face{{Fois: 2, Symboles: map[string]int{"nul": 1}}}}}},
		"couleur attendue":            {d: []Sorte{{Cle: "v", Nom: "V", Couleur: "red;x", Faces: deux}}},
		"ceux de l'application":       {s: []Symbole{{Cle: "a", Nom: "A", Icone: "licorne"}}},
		"entre -1000 et 1000":         {s: []Symbole{{Cle: "a", Nom: "A", Vaut: n(1001)}}},
		"20 caractères au plus":       {s: []Symbole{{Cle: strings.Repeat("a", 21), Nom: "A"}}},
		"de 1 à 10 fois":              {s: []Symbole{{Cle: "a", Nom: "A"}}, d: []Sorte{{Cle: "v", Nom: "V", Faces: []Face{{Fois: 2, Symboles: map[string]int{"a": 11}}}}}},
	} {
		var l []string
		NouveauJeu(x.s, x.d, func(ou, f string, a ...any) { l = append(l, ou+" : "+fmt.Sprintf(f, a...)) })
		if !strings.Contains(strings.Join(l, "\n"), dit) {
			t.Errorf("%s : %v", dit, l)
		}
	}
}

// Des dés relancés s'ajoutent après le facteur ; leurs nombres fixes seulement si on le dit.
func TestDegatsRelances(t *testing.T) {
	quatre := func(int) int { return 4 }
	for _, x := range []struct {
		dm, sur string
		facteur int
		encore  Encore
		total   int
		lancer  string
	}{
		{"1d8+3", "total", 1, Encore{}, 7, "1d8+3"},
		{"1d8+3", "total", 1, Encore{Fois: 1}, 11, "2d8+3"},
		{"1d8+3", "total", 1, Encore{Fois: 2, Bonus: true}, 21, "3d8+9"},
		{"1d8+3", "max", 1, Encore{Fois: 1}, 15, "1d8+3 (dés au maximum), plus 1d8"},
		{"1d8+3", "max", 1, Encore{Fois: 1, Bonus: true}, 18, "1d8+3 (dés au maximum), plus 1d8+3"},
		{"1d8+3", "des", 2, Encore{Fois: 1}, 15, "1d8+3 (dés × 2), plus 1d8"},
		{"2d6+1d4-1", "des", 1, Encore{Fois: 1}, 23, "4d6+2d4-1"},
		{"2d6kh1-1d4", "des", 1, Encore{Fois: 1}, 0, "2d6kh1+2d6kh1-2d4"},
		{"5", "max", 1, Encore{Fois: 1}, 5, "5 (dés au maximum)"},
		{"5", "total", 1, Encore{Fois: 1}, 5, "5"},
	} {
		n, d, err := (*Jeu)(nil).LancerDegats(x.dm, x.facteur, x.sur, x.encore, quatre)
		if err != nil || n != x.total {
			t.Errorf("%s %+v : %d (%s) %v, attendu %d", x.dm, x, n, d, err, x.total)
		}
		if l := (*Jeu)(nil).ALancer(x.dm, x.facteur, x.sur, x.encore); l != x.lancer {
			t.Errorf("%s %+v : à lancer « %s », attendu « %s »", x.dm, x, l, x.lancer)
		}
	}
}
