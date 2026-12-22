package formules

import (
	"errors"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Clés et valeurs inventées.
var porteeEssai = Portee{
	"niveau": Nombre, "rang": Nombre, "total": Nombre, "enorme": Nombre, "infini": Nombre,
	"carac.brume": Nombre, "carac.sel": Nombre, "mod.brume": Nombre, "mod.sel": Nombre,
	"v.abri": Nombre, "ressource.souffle.max": Nombre, "cible.champ.cuir": Nombre,
	"champ.don": Texte, "reussi": Booleen, "carac.not": Nombre,
}

func contexteEssai() Contexte {
	return Contexte{
		Valeurs: map[string]any{
			"niveau": 4, "rang": 2, "total": 7, "enorme": math.MaxInt64, "infini": math.Inf(1),
			"carac.brume": 15, "carac.sel": 9, "mod.brume": 1, "mod.sel": -1,
			"v.abri": 12.5, "ressource.souffle.max": 20, "cible.champ.cuir": 3,
			"champ.don": "brume", "reussi": true, "carac.not": 1,
		},
		ModDe: func(cle string) (int, error) {
			if cle != "brume" {
				return 0, errors.New("caractéristique inconnue")
			}
			return 3, nil
		},
		Combien: func(n int) int { return n * 2 },
	}
}

func TestNombres(t *testing.T) {
	cas := map[string]int{
		"11 + mod.brume":                            12,
		"div(carac.brume - 12, 3)":                  1,
		"div(mod.sel, 2)":                           -1,
		"div(-7, 2)":                                -4,
		"ceil(7 / 2)":                               4,
		"ceil(-7 / 2)":                              -3,
		"7 / 2":                                     3,
		"-7 / 2":                                    -4,
		"0.29 * 100":                                29,
		"min(niveau, rang, 9)":                      2,
		"max(niveau, rang)":                         4,
		"abs(mod.sel) + +rang":                      3,
		"rang <= 2 ? 1 : 2":                         1,
		"niveau + mod_de(champ.don)":                7,
		"niveau + mod_de('brume')":                  7,
		"combien(1) + 1":                            3,
		"v.abri":                                    12,
		"ressource.souffle.max - total":             13,
		"max(0, total - cible.champ.cuir)":          4,
		"carac.not + 1":                             2,
		"rang != 0 ? 10 / rang : 0":                 5,
		"total - (total / 10) * 10":                 0,
		"div(total, 10) * 10 + 0x10":                16,
		"champ.don == 'brume' ? 1 : 0":              1,
		"!reussi || rang > 1 && total >= 7 ? 1 : 0": 1,
		"1000000":                                   1000000,
		"-1000000":                                  -1000000,
	}
	for texte, attendu := range cas {
		f, err := Compiler(texte, porteeEssai)
		if err != nil {
			t.Errorf("%s : %v", texte, err)
			continue
		}
		obtenu, err := f.Entier(contexteEssai())
		if err != nil || obtenu != attendu {
			t.Errorf("%s = %d (%v), attendu %d", texte, obtenu, err, attendu)
		}
	}
}

func TestConditionsEtDecimaux(t *testing.T) {
	for texte, attendu := range map[string]bool{
		"total >= 7": true, "reussi == false": false, "champ.don != ''": true,
		"rang != 0 && total / rang > 3": true, "false && total / 0 > 1": false, "true || 1 / 0 > 0": true,
	} {
		f, err := Compiler(texte, porteeEssai)
		if err != nil {
			t.Errorf("%s : %v", texte, err)
			continue
		}
		if b, err := f.Booleen(contexteEssai()); err != nil || b != attendu {
			t.Errorf("%s = %v (%v)", texte, b, err)
		}
		if _, err := f.Entier(contexteEssai()); err == nil {
			t.Errorf("%s : lue comme un nombre", texte)
		}
	}
	f, err := Compiler("rang * 0.75", porteeEssai)
	if err != nil {
		t.Fatal(err)
	}
	if x, err := f.Decimal(contexteEssai()); err != nil || x != 1.5 {
		t.Errorf("décimal : %v %v", x, err)
	}
	if _, err := f.Booleen(contexteEssai()); err == nil {
		t.Error("un nombre lu comme une condition")
	}
}

func TestRefusALaCompilation(t *testing.T) {
	cas := map[string]string{
		"":                           "vide",
		"   ":                        "vide",
		"carac.inconnue":             "nom inconnu « carac.inconnue »",
		"carac":                      "nom inconnu",
		"$env":                       "",
		"niveau.x":                   "nom inconnu",
		"len('a')":                   "fonction inconnue",
		"count(rang)":                "nom inconnu",
		"map(rang, 1)":               "",
		"all(rang, # > 0)":           "non permis",
		"env()":                      "fonction inconnue",
		"carac.brume()":              "non permise",
		"rang | abs()":               "",
		"::min(1, 2)":                "non permis",
		"rang ** 2":                  "opérateur « ** »",
		"rang ^ 2":                   "opérateur « ^ »",
		"rang % 2":                   "opérateur « % »",
		"1..1000000000":              "opérateur « .. »",
		"'a' matches '(a+)+$'":       "opérateur « matches »",
		"rang in champ":              "",
		"champ.don contains 'a'":     "opérateur « contains »",
		"reussi and reussi":          "opérateur « and »",
		"reussi or reussi":           "opérateur « or »",
		"not reussi":                 "opérateur « not »",
		"rang ?? 1":                  "opérateur « ?? »",
		"'a' + 'b'":                  "attend un nombre",
		"champ.don + champ.don":      "attend un nombre",
		"champ.don":                  "pas un texte",
		"champ.don < 'b'":            "attend un nombre",
		"rang == 'b'":                "attend un nombre",
		"reussi + 1":                 "attend un nombre",
		"rang && reussi":             "attend un booléen",
		"rang ? 1 : 2":               "attend un booléen",
		"reussi ? 1 : 'a'":           "attend un nombre",
		"mod_de(rang)":               "attend un texte",
		"abs(1, 2)":                  "arguments",
		"min(1)":                     "arguments",
		"min()":                      "arguments",
		"nil":                        "non permise",
		"b'ab' == 'ab'":              "non permise",
		"[1, 2]":                     "non permis",
		"carac['brume']":             "non permis",
		"{a: 1}":                     "non permis",
		"let x = 1; x":               "",
		"1; 2":                       "non permise",
		"if reussi { 1 } else { 2 }": "non permis",
		"if reussi 1":                "",
		"carac?.brume":               "non permise",
		"rang ?: 1":                  "attend un booléen",
		"reussi ?: false":            "non permis",
		"(reussi ?: false) ?: false": "non permis",
		"1 < rang < 3":               "non permis",
		"total // 2":                 "commentaires",
		"total /* x */":              "commentaires",
		"`texte`":                    "non permis",
		"1 +":                        "syntaxe",
		"(1":                         "syntaxe",
		"1e999":                      "syntaxe",
		"99999999999999999999":       "syntaxe",
		"'ouvert":                    "syntaxe",
		"\xff":                       "encodé",
		strings.Repeat("1", 301):     "trop longue",
		strings.Repeat("(", 21) + "1" + strings.Repeat(")", 21): "imbriquées",
		strings.Repeat("(", 300):                                "imbriquées",
		"1" + strings.Repeat("+1", 60):                          "trop complexe",
		strings.Repeat("-", 200) + "1":                          "trop complexe",
		strings.Repeat("!", 200) + "reussi":                     "trop complexe",
	}
	for texte, attendu := range cas {
		f, err := Compiler(texte, porteeEssai)
		if err == nil || f != nil {
			t.Errorf("%q : acceptée", texte)
		} else if !strings.Contains(err.Error(), attendu) {
			t.Errorf("%q : %q ne contient pas %q", texte, err, attendu)
		}
	}
}

func TestLimitesAdmises(t *testing.T) {
	for _, texte := range []string{
		strings.Repeat("(", 20) + "1" + strings.Repeat(")", 20),
		"1" + strings.Repeat(" ", 299),
		"champ.don == '//[{`#::' ? 1 : 0",
		`champ.don == 'a\'(((((((((((((((((((((((' ? 1 : 0`,
	} {
		if _, err := Compiler(texte, porteeEssai); err != nil {
			t.Errorf("%q : %v", texte, err)
		}
	}
}

func TestRefusALEvaluation(t *testing.T) {
	cas := map[string]string{
		"1 / 0":               "division par zéro",
		"div(1, rang - 2)":    "division par zéro",
		"1 / (1 / 0)":         "division par zéro",
		"1000001":             "hors de",
		"-1000001":            "hors de",
		"enorme * enorme":     "hors de",
		"enorme + enorme":     "hors de",
		"1e300 * 1e300":       "non fini",
		"1 / (1e300 * 1e300)": "non fini",
		"infini":              "non fini",
		"mod_de('sel')":       "caractéristique inconnue",
		"combien(1.5)":        "entier",
		"combien(enorme)":     "entier",
	}
	for texte, attendu := range cas {
		f, err := Compiler(texte, porteeEssai)
		if err != nil {
			t.Errorf("%s : %v", texte, err)
			continue
		}
		if v, err := f.Entier(contexteEssai()); err == nil || !strings.Contains(err.Error(), attendu) {
			t.Errorf("%s : %d, %v (attendu %q)", texte, v, err, attendu)
		}
	}
}

func TestContexteIncomplet(t *testing.T) {
	for texte, ctx := range map[string]Contexte{
		"niveau":         {},
		"mod_de('x')":    {},
		"combien(1)":     {},
		"rang":           {Valeurs: map[string]any{"rang": "deux"}},
		"total":          {Valeurs: map[string]any{"total": int8(1)}},
		"mod_de('boum')": {ModDe: func(string) (int, error) { panic("boum") }},
	} {
		f, err := Compiler(texte, porteeEssai)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Entier(ctx); err == nil {
			t.Errorf("%s : acceptée", texte)
		}
	}
	var f *Formule
	if _, err := f.Entier(Contexte{}); err == nil {
		t.Error("formule nil acceptée")
	}
}

func TestNoms(t *testing.T) {
	f, err := Compiler("mod.sel + max(niveau, mod.sel) + mod_de(champ.don)", porteeEssai)
	if err != nil {
		t.Fatal(err)
	}
	if attendu := []string{"champ.don", "mod.sel", "niveau"}; !slices.Equal(f.Noms(), attendu) {
		t.Errorf("noms : %v", f.Noms())
	}
	if !f.AppelleModDe() || f.Type() != Nombre {
		t.Error("mod_de ou type mal relevé")
	}
}

func TestOrdonner(t *testing.T) {
	portee := Portee{"v.a": Nombre, "v.b": Nombre, "v.c": Nombre, "mod.sel": Nombre, "carac.sel": Nombre}
	compiler := func(table map[string]string) map[string]*Formule {
		m := map[string]*Formule{}
		for cle, texte := range table {
			f, err := Compiler(texte, portee)
			if err != nil {
				t.Fatal(err)
			}
			m[cle] = f
		}
		return m
	}
	ordre, err := Ordonner(compiler(map[string]string{
		"v.a": "v.b + v.c", "v.b": "v.c + 1", "v.c": "mod.sel", "mod.sel": "div(carac.sel, 2)",
	}))
	if attendu := []string{"mod.sel", "v.c", "v.b", "v.a"}; err != nil || !slices.Equal(ordre, attendu) {
		t.Errorf("ordre : %v %v", ordre, err)
	}
	ordre, err = Ordonner(compiler(map[string]string{"v.a": "mod_de('sel')", "mod.sel": "1"}))
	if err != nil || !slices.Equal(ordre, []string{"mod.sel", "v.a"}) {
		t.Errorf("mod_de : %v %v", ordre, err)
	}
	for _, cas := range []struct {
		table map[string]string
		cycle string
	}{
		{map[string]string{"v.a": "v.a"}, "v.a → v.a"},
		{map[string]string{"v.a": "v.b", "v.b": "v.c", "v.c": "v.b"}, "v.b → v.c → v.b"},
		{map[string]string{"mod.sel": "v.a", "v.a": "mod_de('sel')"}, "mod.sel → v.a → mod.sel"},
	} {
		if _, err := Ordonner(compiler(cas.table)); err == nil || !strings.HasSuffix(err.Error(), ": "+cas.cycle) {
			t.Errorf("cycle %s : %v", cas.cycle, err)
		}
	}
	if ordre, err := Ordonner(map[string]*Formule{"v.a": nil}); err != nil || len(ordre) != 1 {
		t.Errorf("formule nil : %v %v", ordre, err)
	}
}

func TestConcurrence(t *testing.T) {
	f, err := Compiler("niveau + mod_de(champ.don) + combien(rang) + v.abri", porteeEssai)
	if err != nil {
		t.Fatal(err)
	}
	ctx := contexteEssai()
	var attente sync.WaitGroup
	for range 8 {
		attente.Go(func() {
			for range 200 {
				if v, err := f.Entier(ctx); err != nil || v != 23 {
					t.Errorf("%d %v", v, err)
					return
				}
				if _, err := Compiler("niveau + 1", porteeEssai); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	attente.Wait()
}

func FuzzCompiler(f *testing.F) {
	for _, texte := range []string{
		"11 + mod.brume", "div(carac.brume - 12, 3)", "rang <= 2 ? 1 : 2", "mod_de(champ.don)",
		"combien(1) > 0 && total == 0", "a ?: b", "1 < rang < 3", "((((", "'x' + \"y\"", "if reussi {1} else {2}",
		"carac?.brume", "rang | abs()", "1e308*10", "::min(1,2)", "not in", "let a = 1; a",
	} {
		f.Add(texte)
	}
	f.Fuzz(func(t *testing.T, texte string) {
		formule, err := Compiler(texte, porteeEssai)
		if err != nil {
			// Une panique rattrapée reste un défaut à corriger.
			if strings.HasPrefix(err.Error(), "formule illisible :") && strings.Contains(err.Error(), "runtime error") {
				t.Fatalf("%q : %v", texte, err)
			}
			return
		}
		if formule.Type() == Booleen {
			_, err = formule.Booleen(contexteEssai())
		} else {
			var x float64
			x, err = formule.Decimal(contexteEssai())
			if err == nil && !(math.Abs(x) <= ResultatMax) {
				t.Fatalf("%q : %v", texte, x)
			}
		}
		if err != nil && strings.HasPrefix(err.Error(), "évaluation impossible") {
			t.Fatalf("%q : %v", texte, err)
		}
	})
}
