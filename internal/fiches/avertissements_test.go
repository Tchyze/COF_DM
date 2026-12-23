package fiches

import (
	"slices"
	"testing"

	"github.com/Tchyze/cof_dm/internal/modele"
)

// Avertissements : PV ou PM déjà au maximum (une perte n'en dit rien), effet déjà actif (« ne fait
// que renouveler » s'il n'y a rien d'autre d'utile, « sera renouvelée » sinon) ; un effet caché
// n'est jamais cité au joueur.
func TestAvertissements(t *testing.T) {
	pv := 10
	un := 1
	rg := essai{}.regles(t)
	f := &Feuille{Ressources: map[string]Ressource{"pv": {Actuel: &pv, Max: 10}, "pm": {Actuel: &un, Max: 4}}}
	soin := []modele.Immediat{{Cible: "pv", Formule: "1d4"}}
	duree := &modele.DureeEffet{Genre: "jour"}
	actif := &EffetActif{Origine: "Onguent", Source: "ligne:3"}
	cas := []struct {
		quoi       string
		eff        *modele.Effet
		actif      *EffetActif
		actifs     []EffetActif
		pourJoueur bool
		attendu    []string
	}{
		{"sans effet", nil, nil, nil, false, nil},
		{"PV au maximum", &modele.Effet{Immediat: soin}, nil, nil, false, []string{"PV déjà au maximum"}},
		{"une perte ne dit rien", &modele.Effet{Immediat: []modele.Immediat{{Cible: "pv", Formule: "2", Perte: true}}}, nil, nil, false, nil},
		{"PM utiles", &modele.Effet{Immediat: []modele.Immediat{{Cible: "pm", Formule: "2"}}}, nil, nil, false, nil},
		{"rien d'actif", &modele.Effet{Bonus: []modele.BonusEffet{{Cible: "v.defense", Valeur: 1}}, Duree: duree}, actif, nil, false, nil},
		{"déjà actif", &modele.Effet{Immediat: soin, Bonus: []modele.BonusEffet{{Cible: "v.defense", Valeur: 1}}, Duree: duree}, actif,
			[]EffetActif{{ID: 1, Origine: "Onguent", Source: "ligne:3"}}, false,
			[]string{"PV déjà au maximum", "Effet déjà actif : ne fait que renouveler sa durée"}},
		{"déjà actif, PM utiles", &modele.Effet{Immediat: []modele.Immediat{{Cible: "pm", Formule: "2"}}, Bonus: []modele.BonusEffet{{Cible: "v.defense", Valeur: 1}}, Duree: duree}, actif,
			[]EffetActif{{ID: 1, Origine: "Onguent", Source: "ligne:3"}}, false,
			[]string{"Effet déjà actif : sa durée sera renouvelée"}},
		{"caché : le MJ", &modele.Effet{Bonus: []modele.BonusEffet{{Cible: "v.defense", Valeur: 1}}, Duree: duree}, actif,
			[]EffetActif{{ID: 1, Origine: "Onguent", Source: "ligne:3", Cache: true}}, false,
			[]string{"Effet déjà actif : ne fait que renouveler sa durée"}},
		{"caché : le joueur", &modele.Effet{Bonus: []modele.BonusEffet{{Cible: "v.defense", Valeur: 1}}, Duree: duree}, actif,
			[]EffetActif{{ID: 1, Origine: "Onguent", Source: "ligne:3", Cache: true}}, true, nil},
	}
	for _, c := range cas {
		f.EffetsActifs = c.actifs
		if a := f.Avertissements(c.eff, c.actif, c.pourJoueur, rg); !slices.Equal(a, c.attendu) {
			t.Errorf("%s : %v, attendu %v", c.quoi, a, c.attendu)
		}
	}
}
