package fiches

import (
	"errors"
	"testing"
)

func TestNormaliserMonstre(t *testing.T) {
	m, err := NormaliserMonstre([]byte(`{"nom":"  Bête d'essai ","pv":4,"superieures":["dex","dex"],"attaques":[{"nom":"","bonus":2}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if m.Nom != "Bête d'essai" || m.Source != "maison" || m.Crit != 20 || m.Defense != 10 || len(m.Superieures) != 1 || m.Attaques[0].Type != "C" || m.Attaques[0].Nom != "Attaque" || m.Verrouillee() {
		t.Fatalf("valeurs par défaut : %+v", m)
	}
	for _, mauvais := range []string{`{`, `{"nom":""}`, `{"nom":"x","pv":0}`, `{"nom":"x","rd":-1}`, `{"nom":"x","crit":1}`, `{"nom":"x","nc":-1}`,
		`{"nom":"x","source":"autre"}`, `{"nom":"x","attaques":[{"type":"Z"}]}`, `{"nom":"x","pv":"beaucoup"}`, `{"nom":"x","carac":{"Force d'essai":2}}`} {
		var ev ErrValidation
		if _, err := NormaliserMonstre([]byte(mauvais)); !errors.As(err, &ev) {
			t.Fatalf("monstre accepté : %s (%v)", mauvais, err)
		}
	}
	if m, _ := NormaliserMonstre([]byte(`{"nom":"x","source":"officiel","ref":" r1 "}`)); !m.Verrouillee() || m.Ref != "r1" {
		t.Fatalf("fiche officielle : %+v", m)
	}
}

// Une feuille vierge part de caractéristiques neutres (modificateur nul), ramenées dans les bornes.
func TestFeuilleNeuveNeutre(t *testing.T) {
	for _, c := range []struct {
		rg      essai
		attendu int
	}{
		{essai{}, 10},
		{essai{Min: 1, Max: 30}, 10},
		{essai{Min: 12}, 12},
		{essai{Min: 1, Max: 8}, 8},
	} {
		f := FeuilleNeuve(c.rg.regles(t))
		if f.Carac["for"] != c.attendu || f.Carac["cha"] != c.attendu {
			t.Fatalf("règles %+v : valeurs %+v, attendu %d", c.rg, f.Carac, c.attendu)
		}
	}
}
