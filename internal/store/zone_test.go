package store

import (
	"strings"
	"testing"
)

// La zone et les valeurs d'arme d'une attaque de monstre, et ses jauges, passent par l'échange et par l'export d'un univers. Tout est inventé.
func TestZoneVoyage(t *testing.T) {
	l := nouvelleLiaison(t, func(*Store) {})
	const zone = `"zone":{"cibles_max":4,"jet":"commun","degats":"chaque","sauvegarde":"plonger","difficulte":"12","si_reussie":"tenace","si_palier":{"net":"aucun"}}`
	const valeurs = `"valeurs_arme":{"percement":2}`
	const jauges = `"ressources":{"entrain":{"actuel":2,"max":5}}`
	const monstre = `{"nom":"Chose",` + jauges + `,"attaques":[{"nom":"Souffle","type":"contact",` + valeurs + `,` + zone + `}]}`
	if _, err := l.copie.CreerDoc("monstres", []byte(monstre), "Chose", "mj"); err != nil {
		t.Fatal(err)
	}
	if rep := l.echanger(); len(rep.Conflits) > 0 {
		t.Fatalf("conflits : %+v", rep.Conflits)
	}
	voir := func(quoi string, s *Store) {
		t.Helper()
		docs, err := s.ListerDocs("monstres")
		if err != nil || len(docs) != 1 || !strings.Contains(string(docs[0].Data), zone) || !strings.Contains(string(docs[0].Data), valeurs) || !strings.Contains(string(docs[0].Data), jauges) {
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
