package store

import (
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/pack"
)

// Le serveur garde ce qu'il calcule d'un pack à côté de l'adresse que rend Pack() : toute écriture qui
// touche au pack doit donc en rendre un autre, et une lecture sans écriture le même.
func TestPackNeufApresEcriture(t *testing.T) {
	essai := strings.Replace(essaiEtats, "ETATS", "", 1)
	l := liaisonPack(t, essai)
	vu := map[*pack.Pack]bool{}
	neuf := func(quoi string, s *Store) {
		t.Helper()
		p := s.Pack().Pack
		if vu[p] {
			t.Errorf("%s : l'ancien pack est encore rendu", quoi)
		}
		if p != s.Pack().Pack {
			t.Errorf("%s : deux lectures, deux packs", quoi)
		}
		vu[p] = true
	}
	neuf("départ", l.serveur)
	neuf("départ de la copie", l.copie)
	id := creerElement(t, l.serveur, `{"type":"voie","nom":"Voie du quai"}`)
	neuf("élément créé", l.serveur)
	if _, err := l.serveur.ModifierElement(id, []byte(`{"type":"voie","nom":"Voie du môle"}`), "test"); err != nil {
		t.Fatal(err)
	}
	neuf("élément modifié", l.serveur)
	l.echanger()
	neuf("élément reçu par synchronisation", l.copie)
	if err := l.serveur.SupprimerElement(id, "test"); err != nil {
		t.Fatal(err)
	}
	neuf("élément supprimé", l.serveur)
	if _, err := l.copie.ImporterPack(lirePack(t, strings.Replace(essai, `"titre":"Essai"`, `"titre":"Essai 2"`, 1)), false, "test"); err != nil {
		t.Fatal(err)
	}
	neuf("pack importé", l.copie)
	l.echanger()
	neuf("pack reçu par synchronisation", l.serveur)
	x, err := l.serveur.Exporter()
	if err != nil {
		t.Fatal(err)
	}
	if err := l.serveur.Restaurer(x, "test"); err != nil {
		t.Fatal(err)
	}
	neuf("univers restauré", l.serveur)
}
