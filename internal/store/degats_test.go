package store

import (
	"strings"
	"testing"
)

// Les champs des types de dégâts (feuille et monstre : resistances, parts, type_degats) passent par
// l'échange et par l'export d'un univers. Tout est inventé.
func TestDegatsVoyagent(t *testing.T) {
	var pj int64
	l := nouvelleLiaison(t, func(s *Store) {
		e, err := s.Creer("pj", "Maud", nil, nil, "mj")
		if err != nil {
			t.Fatal(err)
		}
		pj = e.ID
	})
	const feuille = `{"attaques":[{"nom":"Gaffe","type_degats":"choc","parts":[{"dm":"1d6","type_degats":"suie"}]}],"resistances":[{"type":"suie","mode":"amorti","valeur":2}]}`
	const monstre = `{"nom":"Chose","attaques":[{"nom":"Pince","type":"contact","type_degats":"choc","parts":[{"dm":"2","type_degats":"suie"}]}],"resistances":[{"type":"choc","mode":"tenace","valeur":0}]}`
	if _, err := l.copie.EcrireFeuille(pj, []byte(feuille), 0, "mj"); err != nil {
		t.Fatal(err)
	}
	if _, err := l.copie.CreerDoc("monstres", []byte(monstre), "Chose", "mj"); err != nil {
		t.Fatal(err)
	}
	if rep := l.echanger(); len(rep.Conflits) > 0 {
		t.Fatalf("conflits : %+v", rep.Conflits)
	}
	voir := func(quoi string, s *Store) {
		t.Helper()
		f, _, err := s.LireFeuille(pj)
		for _, x := range []string{`"type_degats":"choc"`, `"parts":[{"dm":"1d6","type_degats":"suie"}]`, `"resistances":[{"type":"suie","mode":"amorti","valeur":2}]`} {
			if err != nil || !strings.Contains(string(f), x) {
				t.Errorf("%s, feuille sans %s : %v %s", quoi, x, err, f)
			}
		}
		docs, err := s.ListerDocs("monstres")
		if err != nil || len(docs) != 1 {
			t.Fatalf("%s, bestiaire : %v %d", quoi, err, len(docs))
		}
		for _, x := range []string{`"parts"`, `"resistances"`, `"type_degats"`} {
			if !strings.Contains(string(docs[0].Data), x) {
				t.Errorf("%s, monstre sans %s : %s", quoi, x, docs[0].Data)
			}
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
