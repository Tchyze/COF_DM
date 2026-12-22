package pack

import (
	"testing"

	"github.com/Tchyze/cof_dm/internal/pack/ancien"
)

// Éléments inventés : ce que la passerelle traduit, et ce qu'elle refuse plutôt que d'approcher.
func TestPasserelleElements(t *testing.T) {
	p := &Pack{
		Combat: &Combat{Etats: []Etat{{Cle: "embrume", Nom: "Embrumé"}}},
		Parcours: &Parcours{Types: []TypeParcours{{Cle: "voie", Nom: "Voie"}, {Cle: "metier", Nom: "Métier", ChampPJ: "metier"}},
			Elements: []Element{{ID: 7, Type: "voie", Nom: "Voie du gué", Rangs: []Rang{{Nom: "Pas sûr",
				Bonus: []Bonus{{Cible: "v.defense", Valeur: "2 * rang"}, {Cible: "v.att_contact", Valeur: "1 + niveau"},
					{Cible: "v.att_distance", Valeur: "1 + niveau"}, {Cible: "v.att_magie", Valeur: "1 + niveau"}},
				Action: &Action{Genre: "etat", Cout: map[string]int{"pm": 2}, Attaque: "magie", Etat: "embrume"}}}},
				{Type: "metier", Nom: "Passeur"}}},
	}
	l, err := p.VoiesAnciennes()
	if err != nil || len(l) != 1 || l[0].ID != 7 {
		t.Fatalf("voies : %+v %v", l, err)
	}
	c := l[0].Rangs[0]
	if len(c.Bonus) != 2 || c.Bonus[0] != (ancien.Bonus{Cible: "def", Valeur: 2, ParRang: true}) || c.Bonus[1] != (ancien.Bonus{Cible: "att", Valeur: 1, Niveau: true}) {
		t.Fatalf("bonus : %+v", c.Bonus)
	}
	if a := c.Action; a.CoutPm != 2 || a.Attaque != "M" || a.Etat != "Embrumé" {
		t.Fatalf("action : %+v", a)
	}
	for nom, r := range map[string]Rang{
		"cible inconnue":    {Bonus: []Bonus{{Cible: "v.autre", Valeur: "1"}}},
		"constante et rang": {Bonus: []Bonus{{Cible: "v.defense", Valeur: "1 + rang"}}},
		"formule":           {Bonus: []Bonus{{Cible: "v.defense", Valeur: "niveau * 2"}}},
		"coût hors pm":      {Action: &Action{Cout: map[string]int{"pc": 1}}},
		"état inconnu":      {Action: &Action{Etat: "absent"}},
		"attaque inconnue":  {Action: &Action{Attaque: "jet"}},
	} {
		p.Parcours.Elements = []Element{{Type: "voie", Nom: "Essai", Rangs: []Rang{r}}}
		if _, err := p.VoiesAnciennes(); err == nil {
			t.Errorf("%s : traduit", nom)
		}
	}
	p.Parcours.Elements = []Element{{Type: "metier", Nom: "Essai", Rangs: []Rang{{Bonus: []Bonus{{Cible: "v.defense", Valeur: "1"}}}}}}
	if _, err := p.VoiesAnciennes(); err == nil {
		t.Error("capacité agissante sur un métier : traduite")
	}
}
