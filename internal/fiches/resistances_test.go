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

// Deux effets qui donnent la même résistance n'ouvrent aucun choix de cumul : la plus grande compte.
func TestResistancesSansConflit(t *testing.T) {
	bonus := func(v int) []BonusActif {
		return []BonusActif{{Cible: "resiste.suie.amorti", Valeur: v}, {Cible: "v.defense", Valeur: v}}
	}
	f := &Feuille{EffetsActifs: []EffetActif{{ID: 1, Origine: "Baume", Bonus: bonus(3)}}}
	l := f.Conflits(EffetActif{Origine: "Onguent", Bonus: bonus(2)})
	if len(l) != 1 || l[0].Cible != "v.defense" {
		t.Fatalf("conflits : %+v", l)
	}
}
