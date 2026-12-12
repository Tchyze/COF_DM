package store

import "testing"

// Le déroulé d'une séance voyage dans la synchronisation, dans les deux sens, comme tout champ de
// fiche (aplatir / appliquer).
func TestSynchronisationDeroule(t *testing.T) {
	var seance Entite
	p := nouvellePaire(t, func(s *Store) {
		seance = creer(t, s, "seance", "Séance 1", map[string]any{"deroule": "## Le col"})
	})
	if d := lireFiche(t, p.copie, seance.ID).Data["deroule"]; d != "## Le col" {
		t.Fatalf("déroulé sur la copie : %v", d)
	}
	texte := "## Le col\n\n> Le vent tombe."
	if _, err := p.copie.Modifier(seance.ID, Maj{Data: map[string]any{"deroule": texte}}, "copie"); err != nil {
		t.Fatal(err)
	}
	if conflits, refus := p.synchroniser(); len(conflits) != 0 || len(refus) != 0 {
		t.Fatalf("conflits %v, refus %v", conflits, refus)
	}
	if d := lireFiche(t, p.serveur, seance.ID).Data["deroule"]; d != texte {
		t.Fatalf("déroulé reçu par le serveur : %v", d)
	}
	autre := creer(t, p.serveur, "seance", "Séance 2", map[string]any{"deroule": "## La crypte"})
	p.synchroniser()
	if d := lireFiche(t, p.copie, autre.ID).Data["deroule"]; d != "## La crypte" {
		t.Fatalf("déroulé reçu par la copie : %v", d)
	}
}
