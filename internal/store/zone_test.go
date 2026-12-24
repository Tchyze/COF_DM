package store

import (
	"strings"
	"testing"
)

// La zone d'une attaque de monstre passe par l'échange et par l'export d'un univers. Tout est inventé.
func TestZoneVoyage(t *testing.T) {
	l := nouvelleLiaison(t, func(*Store) {})
	const zone = `"zone":{"cibles_max":4,"jet":"commun","degats":"chaque","sauvegarde":"plonger","difficulte":"12","si_reussie":"tenace"}`
	const monstre = `{"nom":"Chose","attaques":[{"nom":"Souffle","type":"contact",` + zone + `}]}`
	if _, err := l.copie.CreerDoc("monstres", []byte(monstre), "Chose", "mj"); err != nil {
		t.Fatal(err)
	}
	if rep := l.echanger(); len(rep.Conflits) > 0 {
		t.Fatalf("conflits : %+v", rep.Conflits)
	}
	voir := func(quoi string, s *Store) {
		t.Helper()
		docs, err := s.ListerDocs("monstres")
		if err != nil || len(docs) != 1 || !strings.Contains(string(docs[0].Data), zone) {
			t.Fatalf("%s : %v %v", quoi, err, docs)
		}
	}
	voir("échange", l.serveur)
	x, err := l.serveur.Exporter()
	if err != nil {
		t.Fatal(err)
	}
	autre := ouvrir(t)
	if err := autre.Restaurer(x, "mj"); err != nil {
		t.Fatal(err)
	}
	voir("export", autre)
}
