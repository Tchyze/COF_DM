package fiches

import (
	"testing"

	"github.com/Tchyze/cof_dm/internal/modele"
)

func TestRechargeA(t *testing.T) {
	for _, c := range []struct {
		recharge, evt string
		jour, veut    bool
	}{
		{"jour", "jour", false, true},
		{"jour", "repos:nuit", true, true},
		{"jour", "repos:halte", false, false},
		{"repos", "repos:halte", false, true},
		{"repos", "jour", false, false},
		{"repos:nuit", "repos:nuit", false, true},
		{"repos:nuit", "repos:halte", false, false},
		{"", "jour", false, false},
	} {
		if got := RechargeA(c.recharge, c.evt, c.jour); got != c.veut {
			t.Errorf("RechargeA(%q, %q, %v) = %v", c.recharge, c.evt, c.jour, got)
		}
	}
	f := &Feuille{Inventaire: []Objet{
		{ID: 1, Nom: "a", Utilisation: &modele.UtilisationObjet{Conso: "charges", Charges: &modele.Charges{Restantes: 0, Max: 3, Recharge: "jour"}}},
		{ID: 2, Nom: "b", Fiche: 7, Utilisation: &modele.UtilisationObjet{Conso: "charges", Charges: &modele.Charges{Restantes: 1, Max: 2, Recharge: "repos"}}},
		{ID: 3, Nom: "c", Utilisation: &modele.UtilisationObjet{Conso: "charges", Charges: &modele.Charges{Restantes: 0, Max: 2}}},
	}}
	noms, liees := f.Recharger("repos:nuit", true)
	if len(noms) != 2 || len(liees) != 1 || liees[0] != 7 || f.Inventaire[0].Utilisation.Charges.Restantes != 3 || f.Inventaire[2].Utilisation.Charges.Restantes != 0 {
		t.Fatalf("recharge : %v %v %+v", noms, liees, f.Inventaire)
	}
}

// Cumul de deux effets différents sur une même valeur : le plus fort (en valeur absolue, celui
// déjà là à égalité), remplacer, cumuler ; Remettre rend ce qui a été retiré.
func TestCumuler(t *testing.T) {
	jour := modele.DureeEffet{Genre: "jour"}
	base := func() *Feuille {
		return &Feuille{EffetsActifs: []EffetActif{
			{ID: 1, Origine: "a", Bonus: []BonusActif{{Cible: cible("def"), Valeur: 2}, {Cible: cible("FOR"), Valeur: 1}}, Duree: jour, Le: 1},
			{ID: 2, Origine: "b", Bonus: []BonusActif{{Cible: cible("init"), Valeur: 1}}, Duree: jour, Le: 2},
		}}
	}
	nouveau := func(v int) EffetActif {
		return EffetActif{Origine: "n", Source: "ligne:9", Bonus: []BonusActif{{Cible: cible("def"), Valeur: v}, {Cible: cible("rd"), Valeur: 1}}, Duree: jour}
	}
	f := base()
	if c := f.Conflits(nouveau(3)); len(c) != 1 || c[0].Cible != "v.defense" || c[0].Actuels[0].Origine != "a" || c[0].Oppose {
		t.Fatalf("conflits : %+v", c)
	}
	// un malus face à un bonus : signalé (la fenêtre propose « cumuler »), « cumuler » est le premier mode
	if c := f.Conflits(nouveau(-2)); len(c) != 1 || !c[0].Oppose || ModesCumul[0] != "cumuler" {
		t.Fatalf("bonus face à un malus : %+v %v", c, ModesCumul)
	}
	// plus fort, nouveau gagne : « a » perd sa DEF
	e := nouveau(3)
	avant := f.Cumuler(&e, "fort")
	if len(e.Bonus) != 2 || len(f.EffetsActifs[0].Bonus) != 1 || len(avant) != 1 || len(avant[0].Bonus) != 2 {
		t.Fatalf("fort (nouveau) : %+v %+v %+v", e.Bonus, f.EffetsActifs, avant)
	}
	f.Remettre(avant)
	if len(f.EffetsActifs[0].Bonus) != 2 {
		t.Fatalf("remis : %+v", f.EffetsActifs)
	}
	// plus fort, à égalité : l'ancien reste, le nouveau perd sa DEF
	e = nouveau(-2)
	if f.Cumuler(&e, "fort"); len(e.Bonus) != 1 || e.Bonus[0].Cible != "champ.rd" || len(f.EffetsActifs[0].Bonus) != 2 {
		t.Fatalf("fort (ancien) : %+v %+v", e.Bonus, f.EffetsActifs)
	}
	// remplacer : un effet qui n'a plus rien est retiré, et revient
	f = &Feuille{EffetsActifs: []EffetActif{{ID: 1, Origine: "a", Bonus: []BonusActif{{Cible: cible("def"), Valeur: 5}}, Duree: jour, Le: 1}}}
	e = nouveau(1)
	avant = f.Cumuler(&e, "remplacer")
	if len(f.EffetsActifs) != 0 || len(e.Bonus) != 2 {
		t.Fatalf("remplacer : %+v", f.EffetsActifs)
	}
	f.Remettre(avant)
	if len(f.EffetsActifs) != 1 || f.EffetsActifs[0].Bonus[0].Valeur != 5 {
		t.Fatalf("remis : %+v", f.EffetsActifs)
	}
	// cumuler : rien ne change
	e = nouveau(1)
	if avant = f.Cumuler(&e, "cumuler"); avant != nil || len(e.Bonus) != 2 || len(f.EffetsActifs) != 1 {
		t.Fatalf("cumuler : %+v", f.EffetsActifs)
	}
	// l'arme choisie : un conflit seulement sur la même arme
	f = &Feuille{EffetsActifs: []EffetActif{{ID: 1, Origine: "a", Arme: &ArmeVisee{Nom: "Épée"}, Bonus: []BonusActif{{Cible: cible("arme_dm"), Valeur: 1}}, Duree: jour}}}
	if c := f.Conflits(EffetActif{Origine: "n", Arme: &ArmeVisee{Nom: "Arc"}, Bonus: []BonusActif{{Cible: cible("arme_dm"), Valeur: 1}}, Duree: jour}); len(c) != 0 {
		t.Fatalf("autre arme : %+v", c)
	}
}
