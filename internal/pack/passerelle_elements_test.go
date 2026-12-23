package pack

import (
	"testing"

	"github.com/Tchyze/cof_dm/internal/modele"
)

// Éléments inventés : ce que la passerelle traduit, et ce qu'elle refuse plutôt que d'approcher.
func TestPasserelleElements(t *testing.T) {
	p := faconCOF(t)
	p.Combat.Etats = append(p.Combat.Etats, Etat{Cle: "embrume", Nom: "Embrumé"})
	p.Parcours = &Parcours{Types: []TypeParcours{{Cle: "voie", Nom: "Voie"}, {Cle: "metier", Nom: "Métier", ChampPJ: "metier"}},
		Elements: []Element{{Type: "metier", Nom: "Passeur"}, {ID: 7, Type: "voie", Nom: "Voie du gué", Rangs: []Rang{{Nom: "Pas sûr",
			Bonus:  []Bonus{{Cible: "v.defense", Valeur: "2 * rang"}},
			Action: &Action{Genre: "etat", Cout: map[string]int{"pm": 2}, Attaque: "magie", Etat: "embrume"}}}}}}
	x, err := p.Traduire()
	if err != nil || x.CombatRefuse != nil || x.Combat == nil || len(x.Voies) != 1 || x.Voies[0].ID != 7 || x.Voies[0].Element != 1 {
		t.Fatalf("traduction : %+v %v", x, err)
	}
	if a := x.Voies[0].Rangs[0].Action; a.CoutPm != 2 || a.Attaque != "M" || a.Etat != "Embrumé" {
		t.Fatalf("action : %+v", a)
	}
	// une action que le combat ne sait pas mener : pas de combat, mais la feuille garde ses voies
	for nom, a := range map[string]*Action{
		"coût hors pm": {Cout: map[string]int{"pc": 1}}, "état inconnu": {Etat: "absent"}, "attaque inconnue": {Attaque: "jet"},
	} {
		p.Parcours.Elements = []Element{{Type: "voie", Nom: "Essai", Rangs: []Rang{{Action: a}}}}
		if x, err := p.Traduire(); err != nil || x.CombatRefuse == nil || x.Combat != nil || len(x.Voies) != 1 || x.Voies[0].Rangs[0].Action != nil {
			t.Errorf("%s : %+v %v", nom, x, err)
		}
	}
	p.Parcours.Elements = []Element{{Type: "metier", Nom: "Essai", Rangs: []Rang{{Bonus: []Bonus{{Cible: "v.defense", Valeur: "1"}}}}}}
	if _, err := p.Traduire(); err == nil {
		t.Error("capacité agissante sur un métier : traduite")
	}
}

// Un bonus temporaire se dit en « k × rang + niveau + mod.x » quand sa formule s'y prête, sinon il la garde.
func TestBonusEffet(t *testing.T) {
	for valeur, attendu := range map[string]modele.BonusEffet{
		"2":                  {Valeur: 2},
		"-3 + niveau":        {Valeur: -3, Niveau: true},
		"rang * 2 + mod.sag": {Valeur: 2, ParRang: true, Carac: "sag"},
		"rang":               {Valeur: 1, ParRang: true},
		"1 + rang":           {Formule: "1 + rang"},
		"niveau * 2":         {Formule: "niveau * 2"},
		"mod.sag + mod.for":  {Formule: "mod.sag + mod.for"},
		"max(1, mod.sag)":    {Formule: "max(1, mod.sag)"},
		"400":                {Formule: "400"},
	} {
		attendu.Cible = "v.defense"
		if x := bonusEffet(Bonus{Cible: "v.defense", Valeur: valeur}); x != attendu {
			t.Errorf("%s : %+v", valeur, x)
		}
	}
}
