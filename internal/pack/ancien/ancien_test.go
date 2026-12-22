package ancien

import "testing"

// Montée de niveau, valeurs inventées : coût des rangs (par origine), niveau minimal, PV, PM par
// profil, étapes.
func TestMontee(t *testing.T) {
	m := &Montee{Pv: []string{"dv", "con", "dv"}, Points: 2, Couts: []int{1, 3}, CoutsOrigine: map[string][]int{"sang": {4}},
		NiveauMin: []int{0, 4}, Pm: []GainPm{{Profils: []string{"Sourcier"}, Gain: 3}},
		Etapes: []Etape{{Cle: "don", Libelle: "Don", Niveaux: []int{3, 6}}}}
	if !m.Formule() || m.NbDes() != 2 || m.Cout("", 1) != 1 || m.Cout("métier", 2) != 3 || m.Cout("", 5) != 3 || m.Cout("sang", 1) != 4 ||
		m.NiveauPour(2) != 4 || m.NiveauPour(3) != 0 || m.GainPmDe(" sourcier") != 3 || m.GainPmDe("Autre") != 0 || len(m.EtapesDu(6)) != 1 || len(m.EtapesDu(4)) != 0 {
		t.Fatalf("montée : %+v", m)
	}
	var rien *Montee
	if rien.Formule() || rien.Cout("", 4) != 1 || rien.NiveauPour(1) != 0 || rien.GainPmDe("x") != 0 || rien.EtapesDu(2) != nil {
		t.Fatal("sans montée : saisie libre, rangs à 1 point")
	}
}

// Ce que la feuille ne définit pas : défense de base, dé de vie, caractéristique de magie.
func TestManques(t *testing.T) {
	var absente *Feuille
	if l := absente.Manques(); len(l) != 3 || l[0].Cle != "defense_base" || l[1].Cle != "de_de_vie" || l[2].Cle != "carac_magie" {
		t.Fatalf("feuille absente : %+v", l)
	}
	complete := &Feuille{DefenseBase: 7, DesDeVie: []string{"d6"}, CaracsMagie: []string{"SAG"}}
	if l := complete.Manques(); len(l) != 0 {
		t.Fatalf("feuille complète : %+v", l)
	}
	if l := (&Feuille{DefenseBase: 7, DeDeVie: "d6"}).Manques(); len(l) != 1 || l[0].Cle != "carac_magie" {
		t.Fatalf("sans magie : %+v", l)
	}
}

func TestEtats(t *testing.T) {
	c := &Combat{De: 12, Etats: []EtatCombat{{Nom: "Ébloui", Att: -4, De: 8}, {Nom: "Retranché", Def: 3, Action: "L"}}}
	if c.DeNormal() != 12 || !c.Connu("Ébloui") || c.Etat("Ébloui").De != 8 || c.Etat("Retranché").Action != "L" || c.Rang("Retranché") != 1 {
		t.Fatalf("états : %+v", c.Etats)
	}
	// un état que le pack ne décrit pas n'a aucun effet et vient après les autres
	if e := c.Etat("Trempé"); c.Connu("Trempé") || e.Def != 0 || e.Bloque || c.Rang("Trempé") != 2 {
		t.Fatalf("état libre : %+v", e)
	}
	var sans *Combat
	if sans.DeNormal() != 20 || sans.Connu("Ébloui") || sans.Etat("Ébloui").Att != 0 || sans.Rang("x") != 0 {
		t.Fatal("combat sans pack")
	}
}
