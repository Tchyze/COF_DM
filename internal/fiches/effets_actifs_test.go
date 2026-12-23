package fiches

import (
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/modele"
)

func reglesActifs(t testing.TB) *Regles { return essai{Defense: 10}.regles(t) }

// Feuille d'essai, inventée.
func feuilleEssai(t *testing.T) *Feuille {
	t.Helper()
	raw := []byte(`{"valeurs":{"FOR":12,"DEX":10,"CON":10,"INT":10,"SAG":14,"CHA":10},"pv":15,"pv_actuel":8,"pm":4,"pm_max":6,
		"attaques":[{"nom":"Épée longue","type":"C","dm":"1d8"},{"nom":"Arc","type":"D","dm":"1d6"}]}`)
	f, err := lire(raw, 2, reglesActifs(t))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func poser(t *testing.T, f *Feuille, e EffetActif) EffetActif {
	t.Helper()
	x, err := f.Poser(e)
	if err != nil {
		t.Fatal(err)
	}
	f.Deriver(2, reglesActifs(t))
	return x
}

// Un effet temporaire change la feuille sans toucher aux valeurs saisies, et son détail dit d'où il
// vient ; les DM d'une famille et de l'arme visée suivent.
func TestEffetsActifsCalcul(t *testing.T) {
	f := feuilleEssai(t)
	if f.Carac["for"] != 12 || f.mod("FOR") != 1 || f.Attaques[0].Bonus != 3 {
		t.Fatalf("départ : %+v", f.Valeurs)
	}
	bonus, err := f.FigerBonus([]modele.BonusEffet{{Cible: cible("FOR"), Valeur: 4}, {Cible: cible("def"), Valeur: 1, Niveau: true}, {Cible: cible("init"), Valeur: 1, ParRang: true}}, 2, 3, reglesActifs(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(bonus) != 3 || bonus[1].Valeur != 3 || bonus[2].Valeur != 3 {
		t.Fatalf("bonus figés : %+v", bonus)
	}
	renfort := poser(t, f, EffetActif{Origine: "Potion de renfort", Source: "objet:7", Bonus: bonus[:1], Duree: modele.DureeEffet{Genre: "repos"}})
	if f.Carac["for"] != 12 || f.valeur("FOR") != 16 || f.mod("FOR") != 3 || f.Attaques[0].Bonus != 2+3 {
		t.Fatalf("FOR +4 : valeur %d, mod. %d, attaque %d", f.valeur("FOR"), f.mod("FOR"), f.Attaques[0].Bonus)
	}
	d := f.Effets.Detail[0]
	if d.Actif != renfort.ID || d.Effet != "Potion de renfort" || f.Effets.Base["carac.for"] != 12 || f.Effets.Bonus["carac.for"] != 4 {
		t.Fatalf("détail : %+v %+v", d, f.Effets)
	}
	// DM d'une famille et d'une arme choisie, attaque de l'arme choisie
	poser(t, f, EffetActif{Origine: "Huile tranchante", Bonus: []BonusActif{{Cible: cible("dm_c"), Valeur: 2}}, Duree: modele.DureeEffet{Genre: "combat"}})
	poser(t, f, EffetActif{Origine: "Bénédiction", Source: "capacite:voie-x#2", Bonus: []BonusActif{{Cible: cible("arme_dm"), Valeur: 1}, {Cible: cible("arme_att"), Valeur: 1}},
		Arme: &ArmeVisee{Nom: "Arc"}, Duree: modele.DureeEffet{Genre: "rounds", Rounds: 3}})
	epee, arc := f.Attaques[0], f.Attaques[1]
	if epee.DmTotal != "1d8+2" || epee.DmTemp != 2 || !strings.Contains(epee.DmDetail, "Huile tranchante") {
		t.Fatalf("DM de la famille : %+v", epee)
	}
	if arc.DmTotal != "1d6+1" || arc.BonusTemp != 1 || arc.Bonus != 2+0+1 || len(arc.Temp) != 2 {
		t.Fatalf("arme visée : %+v", arc)
	}
	// rien de calculé n'est rangé
	var relue Feuille
	if err := decoder(f.Stockage(), &relue); err != nil || relue.Effets != nil || relue.Attaques[1].BonusTemp != 0 || relue.Attaques[1].Temp != nil || len(relue.EffetsActifs) != 3 {
		t.Fatalf("stockage : %v %+v", err, relue)
	}
	if f.EffetsActifs[2].Restant != 3 {
		t.Fatalf("rounds restants : %+v", f.EffetsActifs[2])
	}
}

// Le même effet utilisé deux fois renouvelle sa durée au lieu de s'ajouter.
func TestEffetsActifsRenouveles(t *testing.T) {
	f := feuilleEssai(t)
	a := poser(t, f, EffetActif{Origine: "Potion de renfort", Source: "objet:7", Bonus: []BonusActif{{Cible: cible("FOR"), Valeur: 2}}, Duree: modele.DureeEffet{Genre: "rounds", Rounds: 2}})
	f.EffetsActifs[0].Restant = 1
	b := poser(t, f, EffetActif{Origine: "Potion de renfort", Source: "objet:7", Bonus: []BonusActif{{Cible: cible("FOR"), Valeur: 2}}, Duree: modele.DureeEffet{Genre: "rounds", Rounds: 2}})
	if a.ID != b.ID || len(f.EffetsActifs) != 1 || f.EffetsActifs[0].Restant != 2 || f.valeur("FOR") != 14 {
		t.Fatalf("renouvelé : %+v", f.EffetsActifs)
	}
	if _, err := f.Poser(EffetActif{Origine: "Rien", Duree: modele.DureeEffet{Genre: "jour"}}); err == nil {
		t.Fatal("effet vide accepté")
	}
}

// Quand un effet sur les PV max ou les PM max prend fin, les PV et PM actuels sont plafonnés au
// nouveau maximum, jamais remontés : 8/20 avec +5 qui expire donne 8/15 ; 18/20 donne 15/15.
func TestEffetsActifsExpirationPlafonne(t *testing.T) {
	rg := reglesActifs(t)
	for _, cas := range []struct{ pv, attendu int }{{8, 8}, {18, 15}} {
		f := feuilleEssai(t)
		poser(t, f, EffetActif{Origine: "Vigueur", Bonus: []BonusActif{{Cible: cible("pv"), Valeur: 5}, {Cible: cible("pm"), Valeur: 2}}, Duree: modele.DureeEffet{Genre: "jour"}})
		pv, pm := cas.pv, 8
		f.Fixer("pv", &pv)
		f.Fixer("pm", &pm)
		f.Deriver(2, rg)
		if f.MaxDe("pv") != 20 || f.ActuelDe("pv") != cas.pv || f.MaxDe("pm") != 8 || f.ActuelDe("pm") != 8 {
			t.Fatalf("avec l'effet : %d/%d, PM %d/%d", f.ActuelDe("pv"), f.MaxDe("pv"), f.ActuelDe("pm"), f.MaxDe("pm"))
		}
		if finis := f.Expirer("jour", false, false); len(finis) != 1 {
			t.Fatalf("expiré : %+v", finis)
		}
		f.Deriver(2, rg)
		if f.MaxDe("pv") != 15 || f.ActuelDe("pv") != cas.attendu || f.ActuelDe("pm") != 6 {
			t.Fatalf("PV %d : après expiration %d/%d, PM %d", cas.pv, f.ActuelDe("pv"), f.MaxDe("pv"), f.ActuelDe("pm"))
		}
	}
}

// Chaque durée prend fin à son événement : repos choisi ou n'importe lequel, Nouveau jour (et repos
// qui en vaut un), fin du combat ; « jusqu'à ce que le MJ l'arrête » reste.
func TestEffetsActifsExpiration(t *testing.T) {
	duree := func(genre, repos string) modele.DureeEffet {
		return modele.DureeEffet{Genre: genre, Repos: repos, Rounds: 2}
	}
	tous := func() *Feuille {
		f := feuilleEssai(t)
		for _, x := range []struct {
			nom string
			d   modele.DureeEffet
		}{{"halte", duree("repos", "halte")}, {"repos", duree("repos", "")}, {"jour", duree("jour", "")}, {"combat", duree("combat", "")}, {"rounds", duree("rounds", "")}, {"main", duree("main", "")}} {
			poser(t, f, EffetActif{Origine: x.nom, Bonus: []BonusActif{{Cible: cible("def"), Valeur: 1}}, Duree: x.d})
		}
		return f
	}
	noms := func(l []EffetActif) string {
		var s []string
		for _, e := range l {
			s = append(s, e.Origine)
		}
		return strings.Join(s, ",")
	}
	for _, cas := range []struct {
		evt  string
		jour bool
		fin  string
	}{
		{"repos:halte", false, "halte,repos"},
		{"repos:nuit", false, "repos"},
		{"repos:nuit", true, "repos,jour"},
		{"jour", false, "jour"},
		{"combat", false, "combat,rounds"},
	} {
		f := tous()
		if got := noms(f.Expirer(cas.evt, cas.jour, false)); got != cas.fin {
			t.Fatalf("%s (jour %v) : %s, attendu %s", cas.evt, cas.jour, got, cas.fin)
		}
	}
	f := tous()
	if _, ok := f.Arreter(f.EffetsActifs[5].ID); !ok || len(f.EffetsActifs) != 5 {
		t.Fatal("arrêté par le MJ")
	}
}

// Un effet est bénéfique s'il n'apporte que du bon ; un effet mixte compte comme un malus. Le
// joueur (benefiquesSeuls) ne met fin qu'aux bénéfiques.
func TestEffetsActifsBenefiques(t *testing.T) {
	jour := modele.DureeEffet{Genre: "jour"}
	f := &Feuille{EffetsActifs: []EffetActif{
		{ID: 1, Origine: "bon", Bonus: []BonusActif{{Cible: cible("def"), Valeur: 1}}, Duree: jour},
		{ID: 2, Origine: "malus", Bonus: []BonusActif{{Cible: cible("def"), Valeur: -1}}, Duree: jour},
		{ID: 3, Origine: "mixte", Bonus: []BonusActif{{Cible: cible("FOR"), Valeur: 2}, {Cible: cible("def"), Valeur: -2}}, Duree: jour},
		{ID: 4, Origine: "soin", Recurrent: &modele.Recurrent{Cible: "pv", Formule: "1"}, Duree: jour},
		{ID: 5, Origine: "poison", Recurrent: &modele.Recurrent{Cible: "pv", Formule: "1", Perte: true}, Duree: jour},
	}}
	var fins []string
	for _, x := range f.Expirer("jour", false, true) {
		fins = append(fins, x.Origine)
	}
	if strings.Join(fins, ",") != "bon,soin" || len(f.EffetsActifs) != 3 {
		t.Fatalf("finis %v, restent %v", fins, f.EffetsActifs)
	}
	if len(f.Expirer("jour", false, false)) != 3 || len(f.EffetsActifs) != 0 {
		t.Fatalf("le MJ met fin à tous : %v", f.EffetsActifs)
	}
}

// Des effets qui s'annulent (FOR −2 et +2) : la valeur ne bouge pas, mais le détail garde les deux
// termes, que l'écran montre (mise en évidence et survol).
func TestEffetsActifsSommeNulle(t *testing.T) {
	f := feuilleEssai(t)
	poser(t, f, EffetActif{Origine: "Venin", Bonus: []BonusActif{{Cible: cible("FOR"), Valeur: -2}}, Duree: modele.DureeEffet{Genre: "jour"}})
	poser(t, f, EffetActif{Origine: "Renfort", Bonus: []BonusActif{{Cible: cible("FOR"), Valeur: 2}}, Duree: modele.DureeEffet{Genre: "jour"}})
	if f.Effets == nil {
		t.Fatal("effets absents")
	}
	if _, ok := f.Effets.Bonus["carac.for"]; ok || f.mod("FOR") != 1 {
		t.Fatalf("FOR changée : %v, mod. %d", f.Effets.Bonus, f.mod("FOR"))
	}
	n := 0
	for _, d := range f.Effets.Detail {
		if d.Cible == "carac.for" {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("détail de FOR : %d termes, 2 attendus (%+v)", n, f.Effets.Detail)
	}
}
