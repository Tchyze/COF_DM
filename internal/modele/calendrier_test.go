package modele

import "testing"

// Avancer une date : mois de longueurs différentes, jours complémentaires, changement d'année, et
// beaucoup de jours d'un coup ; l'écart compté par Absolu est toujours celui demandé.
func TestCalendrierAjouter(t *testing.T) {
	c := Calendrier{Mois: []Mois{{"Premier", 30}, {"Court", 3}, {"Long", 45}, {"Fête", 1}}} // 79 jours
	for _, x := range []struct {
		d     DateJeu
		n     int
		voulu DateJeu
	}{
		{DateJeu{10, 1, 5}, 0, DateJeu{10, 1, 5}},
		{DateJeu{10, 1, 5}, 1, DateJeu{10, 1, 6}},
		{DateJeu{10, 1, 30}, 1, DateJeu{10, 2, 1}},
		{DateJeu{10, 1, 29}, 5, DateJeu{10, 3, 1}},      // traverse le mois court
		{DateJeu{10, 3, 45}, 1, DateJeu{10, 4, 1}},      // le jour de fête
		{DateJeu{10, 4, 1}, 1, DateJeu{11, 1, 1}},       // nouvelle année
		{DateJeu{10, 3, 40}, 10, DateJeu{11, 1, 4}},     // traverse la fin d'année
		{DateJeu{10, 2, 2}, 79, DateJeu{11, 2, 2}},      // une année pile
		{DateJeu{-1, 1, 1}, 79*3 + 2, DateJeu{2, 1, 3}}, // plusieurs années, depuis une ère négative
	} {
		got, err := c.Ajouter(x.d, x.n)
		if err != nil || got != x.voulu {
			t.Errorf("%v + %d : %v (%v), attendu %v", x.d, x.n, got, err, x.voulu)
		}
		if c.Absolu(got)-c.Absolu(x.d) != x.n {
			t.Errorf("%v + %d : écart %d", x.d, x.n, c.Absolu(got)-c.Absolu(x.d))
		}
	}
	for d := (DateJeu{3, 1, 1}); d.An < 6; {
		suivant, _ := c.Ajouter(d, 1)
		if c.Absolu(suivant)-c.Absolu(d) != 1 || c.VerifierDate(suivant) != nil {
			t.Fatalf("%v + 1 : %v", d, suivant)
		}
		d = suivant
	}
	if _, err := c.Ajouter(DateJeu{10, 2, 4}, 1); err == nil {
		t.Error("date invalide acceptée")
	}
	if _, err := c.Ajouter(DateJeu{10, 1, 1}, -1); err == nil {
		t.Error("recul accepté")
	}
	// très grand nombre de jours : pas de débordement, la date reste valide
	if got, err := c.Ajouter(DateJeu{10, 3, 40}, 1<<60); err != nil || c.VerifierDate(got) != nil {
		t.Errorf("grand saut : %v %v", got, err)
	}
	if got, _ := CalendrierParDefaut().Ajouter(DateJeu{1205, 13, 5}, 1); got != (DateJeu{1206, 1, 1}) {
		t.Errorf("après les jours complémentaires : %v", got)
	}
}
