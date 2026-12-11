package modele

import (
	"slices"
	"testing"
)

// Une condition d'affichage désigne un champ « choix » du même type, et des valeurs de ses options :
// sinon le champ ne s'afficherait jamais.
func TestConditionsAffichage(t *testing.T) {
	for _, ty := range Types {
		for _, c := range ty.Champs {
			if c.Si == nil {
				continue
			}
			autre, ok := ty.Champ(c.Si.Champ)
			if !ok || autre.Genre != Choix || len(c.Si.Valeurs) == 0 {
				t.Errorf("%s.%s : condition sur %q, qui n'est pas un choix du type", ty.Cle, c.Cle, c.Si.Champ)
				continue
			}
			for _, v := range c.Si.Valeurs {
				if !slices.Contains(autre.Options, v) {
					t.Errorf("%s.%s : %q n'est pas une option de %s", ty.Cle, c.Cle, v, autre.Cle)
				}
			}
		}
	}
	pj, _ := TypeDe("pj")
	for _, k := range []string{"fin_date", "fin_seance", "fin_circonstance"} {
		c, ok := pj.Champ(k)
		if !ok || c.Si == nil || c.Secret || c.Joueur {
			t.Errorf("pj.%s : champ de fin attendu, ni secret ni tenu par le joueur : %+v", k, c)
		}
	}
	if !HorsJeu("mort") || !HorsJeu("parti") || HorsJeu("absent") || HorsJeu(nil) {
		t.Error("HorsJeu")
	}
}
