package store

import (
	"strings"
	"testing"
)

// Des monnaies inventées voyagent avec la feuille, le pot et le butin : synchronisation, export,
// restauration.
func TestMonnaiesVoyagent(t *testing.T) {
	l := liaisonPack(t, avecEtats(""))
	c := l.copie
	pj, err := c.Creer("pj", "Aldric", nil, nil, "test")
	if err != nil {
		t.Fatal(err)
	}
	renc, err := c.Creer("rencontre", "Gué", map[string]any{"butin_chiffre": map[string]any{"pieces": map[string]any{"ambre": 3.0, "sel": 0.0}}}, nil, "test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.EcrireFeuille(pj.ID, []byte(`{"bourse":{"ambre":5,"grain":0}}`), 0, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreerDoc("pots", []byte(`{"campagne":1,"pieces":{"ambre":9,"nacre":1}}`), "Pot", "test"); err != nil {
		t.Fatal(err)
	}
	if rep := l.echanger(); len(rep.Conflits) > 0 {
		t.Fatalf("conflits : %+v", rep.Conflits)
	}
	l.echanger()
	l.memes()
	verifier := func(quoi string, s *Store) {
		t.Helper()
		f, _, err := s.LireFeuille(pj.ID)
		if err != nil || !strings.Contains(string(f), `"bourse":{"ambre":5,"grain":0}`) {
			t.Errorf("%s, feuille : %v %s", quoi, err, f)
		}
		pots, _ := s.ListerDocs("pots")
		if len(pots) != 1 || !strings.Contains(string(pots[0].Data), `"pieces":{"ambre":9,"nacre":1}`) {
			t.Errorf("%s, pot : %v", quoi, pots)
		}
		if e, err := s.Lire(renc.ID); err != nil || canonique(e.Data["butin_chiffre"]) != `{"pieces":{"ambre":3,"sel":0}}` {
			t.Errorf("%s, butin : %v %v", quoi, err, e.Data)
		}
	}
	verifier("serveur", l.serveur)
	x, err := l.serveur.Exporter()
	if err != nil {
		t.Fatal(err)
	}
	if err := l.serveur.Restaurer(x, "test"); err != nil {
		t.Fatal(err)
	}
	verifier("restauré", l.serveur)
}
