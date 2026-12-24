package fiches

import (
	"testing"

	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// Un mode qui ne lit pas la valeur se donne avec 0 : la capacité compte quand même.
func TestResistanceAZeroParCapacite(t *testing.T) {
	rg := essai{}.regles(t)
	p := *rg.Pack
	p.Combat = &pack.Combat{TypesDegats: []pack.TypeDegats{{Cle: "suie", Nom: "Suie"}}, ModesDegats: []pack.ModeDegats{{Cle: "insensible", Nom: "Insensible", Formule: "0"}}}
	x := *rg
	x.Pack = &p
	f, err := lire([]byte(`{}`), 1, &x, EffetVoie{Cible: "resiste.suie.insensible", formule: formuleBonus("0"), Rang: 1, Capacite: "Encrassé", RangCapa: 1})
	if err != nil {
		t.Fatal(err)
	}
	if l := f.ResistancesEffectives; len(l) != 1 || l[0] != (modele.Resistance{Type: "suie", Mode: "insensible"}) {
		t.Fatalf("résistances : %v", l)
	}
}
