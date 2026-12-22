package pack

import "testing"

func TestAjouterDm(t *testing.T) {
	for _, c := range []struct {
		dm         string
		bonus, des int
		attendu    string
	}{{"2d6+5", 2, 0, "2d6+7"}, {"2d6+5", 0, 1, "3d6+5"}, {"1d8", 1, 1, "1d8+1+1d6"}, {"1", 2, 0, "3"}, {"1d4-2", 1, 0, "1d4-1"}, {"1d4-1", 1, 0, "1d4"}} {
		if g := ajouterDm(c.dm, c.bonus, c.des, 6); g != c.attendu {
			t.Fatalf("ajouterDm(%v, %v, %v) = %s, attendu %v", c.dm, c.bonus, c.des, g, c.attendu)
		}
	}
}

// Difficulté des rencontres, sur une table inventée.
func TestRencontres(t *testing.T) {
	borne := func(v float64) *float64 { return &v }
	x := &Rencontres{
		Points: []PointsNC{{3, 40}, {0, 2}, {1, 10}, {2, 20}}, PointsAuDela: 30, GroupeReference: 2,
		Conditions: []Condition{{Cle: "brume", Libelle: "Brume", Niveau: 1, Detail: "On n'y voit rien."}, {Cle: "vent", Detail: "Sans effet sur le niveau."}},
		Verdicts: []Verdict{{Cle: "promenade", Texte: "Une promenade.", JusquA: borne(-1), Inclus: true, Ton: "ok"},
			{Cle: "serre", Texte: "Serré.", JusquA: borne(1), Ton: "warn"}, {Cle: "fuite", Texte: "Fuyez.", Ton: "danger"}},
		Alertes: []AlerteRencontre{{Quand: "nc", Seuil: 3, Texte: "Gros morceau."}, {Quand: "ecart_nc", Seuil: 2, Texte: "Groupe mal assorti."}},
	}
	if err := x.normaliser(); err != nil {
		t.Fatal(err)
	}
	if x.Points[0].Nc != 0 || x.Conditions[1].Libelle != "vent" {
		t.Fatalf("mise en ordre : %+v", x)
	}
	// points d'une créature : la ligne la plus proche, puis l'extrapolation
	for nc, p := range map[float64]int{0: 2, 0.4: 2, 1: 10, 2.6: 40, 3: 40, 5: 100} {
		if got := x.PointsDe(nc); got != p {
			t.Fatalf("points du NC %v : %d, attendu %d", nc, got, p)
		}
	}
	for p, n := range map[float64]float64{0: 0, 14: 1, 31: 3, 40: 3, 100: 5} {
		if got := x.NiveauDe(p); got != n {
			t.Fatalf("niveau pour %v points : %v, attendu %v", p, got, n)
		}
	}
	gluons := func(qte int) []GroupeRencontre { return []GroupeRencontre{{Nom: "Gluon", Nc: 1, Qte: qte}} }
	// 2 créatures de NC 1 pour 2 PJ de niveau 2 : 20 points, niveau 2, écart 0
	e := x.Evaluer(DemandeRencontre{Groupes: append(gluons(2), GroupeRencontre{Nom: "Absent", Nc: 3}), NbPj: 2, NiveauPj: 2})
	if e.Points != 20 || e.Niveau != 2 || e.Ecart != 0 || e.Cle != "serre" || e.Ton != "warn" || len(e.Alertes) != 0 || len(e.Detail) != 1 {
		t.Fatalf("évaluation : %+v", e)
	}
	// groupe de 4 : les points sont ramenés au groupe de référence
	e = x.Evaluer(DemandeRencontre{Groupes: gluons(2), NbPj: 4, NiveauPj: 2})
	if e.PointsAjustes != 10 || e.Niveau != 1 || e.Cle != "promenade" || len(e.Detail) != 2 {
		t.Fatalf("groupe de 4 : %+v", e)
	}
	// la borne exclue : un écart de 1 n'est plus « serré »
	if e = x.Evaluer(DemandeRencontre{Groupes: gluons(2), NbPj: 2, NiveauPj: 1}); e.Ecart != 1 || e.Cle != "fuite" {
		t.Fatalf("borne exclue : %+v", e)
	}
	// condition, alertes, NC au-delà de la table
	e = x.Evaluer(DemandeRencontre{Groupes: append(gluons(1), GroupeRencontre{Nom: "Titan", Nc: 4, Qte: 1}), NiveauPj: 9, Condition: "brume"})
	if e.Points != 80 || e.Niveau != 4+1 || e.Cle != "promenade" || len(e.Alertes) != 3 {
		t.Fatalf("condition et alertes : %+v", e)
	}
	if e = x.Evaluer(DemandeRencontre{Groupes: gluons(1)}); e.Cle != "inconnu" || e.Niveau != 1 {
		t.Fatalf("sans niveau de groupe : %+v", e)
	}
	if e = x.Evaluer(DemandeRencontre{NiveauPj: 3}); e.Cle != "vide" {
		t.Fatalf("sans créature : %+v", e)
	}
	for nom, mauvais := range map[string]Rencontres{
		"NC en double":         {Points: []PointsNC{{1, 10}, {1, 20}}},
		"points décroissants":  {Points: []PointsNC{{1, 10}, {2, 5}}},
		"ton inconnu":          {Verdicts: []Verdict{{Cle: "x", Ton: "rose"}}},
		"alerte jamais lancée": {Alertes: []AlerteRencontre{{Quand: "jamais", Texte: "x"}}},
	} {
		if err := mauvais.normaliser(); err == nil {
			t.Errorf("%s : acceptée", nom)
		}
	}
}
