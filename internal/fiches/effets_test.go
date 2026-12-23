package fiches

import (
	"strings"
	"testing"
)

// Les bonus des capacités (inventées) s'ajoutent aux valeurs dérivées ; les valeurs saisies ne
// changent pas, et la feuille rangée n'en garde rien.
func TestEffetsCapacites(t *testing.T) {
	raw := []byte(`{"valeurs":{"FOR":12,"DEX":14,"CON":10,"INT":10,"SAG":12,"CHA":10},"pv":12,"pv_actuel":15,"pm":9,"pm_max":4,"rd":0,
		"attaques":[{"nom":"Bâton","type":"C"},{"nom":"Fronde","type":"D"}],"voies":[{"nom":"Voie du gué","rang":2,"capacites":["Pas sûr","Agile"]}]}`)
	effets := []EffetVoie{
		{Cible: "v.defense", formule: formuleBonus("rang"), Rang: 2, Capacite: "Pas sûr", Voie: "Voie du gué", RangCapa: 1}, // +2
		{Cible: "carac.dex", Valeur: 2, Rang: 2, Capacite: "Agile", Voie: "Voie du gué", RangCapa: 2},                       // 14 → 16 : mod. +2 → +3
		{Cible: "v.initiative", formule: formuleBonus("niveau + mod.sag"), Rang: 2, Capacite: "Agile", RangCapa: 2},         // + niveau 3 + mod. SAG 1
		{Cible: "ressource.pv.max", Valeur: 4, Rang: 2, Capacite: "Pas sûr", RangCapa: 1},
		{Cible: "ressource.pm.max", Valeur: 5, Rang: 2, Capacite: "Pas sûr", RangCapa: 1},
		{Cible: "v.att_distance", Valeur: 1, Rang: 2, Capacite: "Agile", RangCapa: 2},
	}
	f, err := lire(raw, 3, essai{Defense: 10}.regles(t), effets...)
	if err != nil {
		t.Fatal(err)
	}
	if f.Carac["dex"] != 14 || f.Ressources["pv"].Max != 12 || f.Ressources["pm"].Max != 4 {
		t.Fatalf("valeurs saisies changées : DEX %d, PV %d, PM %d", f.Carac["dex"], f.Ressources["pv"].Max, f.Ressources["pm"].Max)
	}
	if f.mod("DEX") != 3 || f.valeur("def") != 10+3+2 || f.valeur("init") != 16+3+1 {
		t.Fatalf("dérivées : mod. DEX %d, DEF %d, Init %d", f.mod("DEX"), f.valeur("def"), f.valeur("init"))
	}
	if f.Attaques[0].Bonus != 3+1 || f.Attaques[1].Bonus != 3+3+1 {
		t.Fatalf("attaques : %d %d", f.Attaques[0].Bonus, f.Attaques[1].Bonus)
	}
	if f.MaxDe("pv") != 16 || f.MaxDe("pm") != 9 || f.valeur("DEX") != 16 || f.ActuelDe("pv") != 15 || f.ActuelDe("pm") != 9 {
		t.Fatalf("totaux : PV %d/%d, PM %d/%d, DEX %d", f.ActuelDe("pv"), f.MaxDe("pv"), f.ActuelDe("pm"), f.MaxDe("pm"), f.valeur("DEX"))
	}
	e := f.Effets
	if e == nil || e.Base["v.defense"] != 12 || e.Bonus["v.defense"] != 3 || e.Base["carac.dex"] != 14 || e.Bonus["carac.dex"] != 2 || e.Bonus["v.att_distance"] != 2 ||
		e.Bonus["v.att_contact"] != 0 || e.Bonus["ressource.pv.max"] != 4 || len(e.Detail) != 6 {
		t.Fatalf("effets : %+v", e)
	}
	if strings.Contains(string(f.Stockage()), "effets") || !strings.Contains(string(f.JSON()), "effets") {
		t.Fatal("les effets se lisent, ils ne se rangent pas")
	}

	// sans les capacités, les PV actuels sont ramenés au maximum saisi
	g, _ := lire(raw, 3, essai{}.regles(t))
	if g.ActuelDe("pv") != 12 || g.ActuelDe("pm") != 4 || g.Effets != nil {
		t.Fatalf("sans effets : PV %d, PM %d, %+v", g.ActuelDe("pv"), g.ActuelDe("pm"), g.Effets)
	}
	// relue sans la bibliothèque (synchronisation, restauration), elle garde ce qui dépasse
	h, _ := relire(raw, 3, essai{}.regles(t))
	if h.ActuelDe("pv") != 15 || h.ActuelDe("pm") != 9 {
		t.Fatalf("relue : PV %d, PM %d", h.ActuelDe("pv"), h.ActuelDe("pm"))
	}
}

// L'historique des niveaux et les points gardés se rangent avec la feuille et se relisent tels quels
// (synchronisation, restauration).
func TestNiveauxRanges(t *testing.T) {
	raw := []byte(`{"pv":14,"points_capacite":2,"niveaux":[{"niveau":2,"quand":1,"gains":[{"ressource":"pv","valeur":4,"jet":"d6[3] + 1 (CON)"},{"ressource":"pm","valeur":2}],
		"rangs":[{"voie":"Voie du gué","de":0,"a":1,"capacites":["Pas sûr"]}],"points":1,"etapes":[{"cle":"don","libelle":"Don","texte":"Vue perçante"}]}]}`)
	f, err := relire(raw, 2, nil)
	if err != nil {
		t.Fatal(err)
	}
	g, err := RelireFeuille(f.Stockage(), 2, nil)
	if err != nil {
		t.Fatal(err)
	}
	if g.PointsCapacite != 2 || len(g.Niveaux) != 1 || g.Niveaux[0].Gains[0].Jet != "d6[3] + 1 (CON)" || g.Niveaux[0].Gain("pm") != 2 ||
		g.Niveaux[0].Rangs[0].Capacites[0] != "Pas sûr" || g.Niveaux[0].Etapes[0].Texte != "Vue perçante" {
		t.Fatalf("historique relu : %+v", g)
	}
	for _, mauvais := range []string{`{"points_capacite":-1}`, `{"niveaux":[{"niveau":0}]}`, `{"niveaux":[{"niveau":2,"rangs":[{"de":3,"a":1}]}]}`} {
		if _, err := lire([]byte(mauvais), 1, nil); err == nil {
			t.Fatalf("historique invalide accepté : %s", mauvais)
		}
	}
}
