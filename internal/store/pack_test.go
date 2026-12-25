package store

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/pack"
)

// essaiPack : un pack inventé, sans feuille : des parcours seulement.
const essaiPack = `{"format":"cof-dm-pack","version":1,"cle":"essai","titre":"Essai",
	"parcours":{"types":[{"cle":"voie","nom":"Voie","rang_max":5,"plusieurs":true},
		{"cle":"metier","nom":"Métier","champ_pj":"metier"},{"cle":"gens","nom":"Gens","champ_pj":"origine"}],
	"elements":[{"type":"metier","ref":"essai-passeur","nom":"Passeur","liens":["voie:Voie du gué"]},
		{"type":"gens","nom":"Gens des marais","modificateurs":{}},
		{"type":"voie","ref":"essai-gue","nom":"Voie du gué","rangs":[{"nom":"Pas sûr"}]},
		{"type":"voie","nom":"Voie de la lanterne"}]}}`

func lirePack(t *testing.T, s string) *pack.Pack {
	t.Helper()
	p, err := pack.Lire([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func compter(t *testing.T, s *Store) map[string]int {
	t.Helper()
	lu := s.Pack()
	if lu.Err != nil {
		t.Fatal(lu.Err)
	}
	n := map[string]int{}
	if lu.Pack != nil {
		for _, e := range lu.Pack.Elements() {
			n[e.Type]++
		}
	}
	return n
}

func element(t *testing.T, s *Store, nom string) pack.Element {
	t.Helper()
	for _, e := range s.Pack().Pack.Elements() {
		if e.Nom == nom {
			return e
		}
	}
	t.Fatalf("élément %q absent", nom)
	return pack.Element{}
}

func TestPackImport(t *testing.T) {
	s := ouvrir(t)
	b, err := s.ImporterPack(lirePack(t, essaiPack), false, "test")
	if err != nil || b.Nouveaux != 4 || b.MisAJour != 0 {
		t.Fatalf("premier import : %+v %v", b, err)
	}
	// les éléments vivent un par un, le réglage les ignore
	if v, _ := s.Meta(MetaPack); strings.Contains(v, "lanterne") || !strings.Contains(v, `"cle":"essai"`) {
		t.Fatalf("réglage : %s", v)
	}
	// un élément maison, puis un réimport : reconnus remplacés, le maison gardé
	if _, _, err := s.CreerElement([]byte(`{"type":"voie","nom":"Voie maison"}`), "test"); err != nil {
		t.Fatal(err)
	}
	avant := element(t, s, "Voie de la lanterne").ID
	n := lirePack(t, essaiPack)
	for i := range n.Parcours.Elements {
		if n.Parcours.Elements[i].Nom == "Voie de la lanterne" {
			n.Parcours.Elements[i].Description = "Une lueur."
		}
	}
	if b, err = s.ImporterPack(n, false, "test"); err != nil || b.Nouveaux != 0 || b.MisAJour != 1 || b.Identiques != 3 || len(b.Absents) != 1 {
		t.Fatalf("second import : %+v %v", b, err)
	}
	if c := compter(t, s); c["voie"] != 3 || c["metier"] != 1 || c["gens"] != 1 {
		t.Fatalf("après réimport : %v", c)
	}
	if e := element(t, s, "Voie de la lanterne"); e.ID != avant || e.Description != "Une lueur." || e.ID/taillePlage != 0 {
		t.Fatalf("élément réimporté : %+v", e)
	}
	// l'export le porte en entier, et se restaure
	x, err := s.Exporter()
	if err != nil || len(x.Pack) == 0 || len(x.Documents) != 5 {
		t.Fatalf("export : %d documents, %v", len(x.Documents), err)
	}
	autre := ouvrir(t)
	if err := autre.Restaurer(x, "test"); err != nil {
		t.Fatal(err)
	}
	if c := compter(t, autre); c["voie"] != 3 {
		t.Fatalf("après restauration : %v", c)
	}
	// des éléments sans pack ne se restaurent pas
	x.Pack = nil
	if err := ouvrir(t).Restaurer(x, "test"); err == nil {
		t.Fatal("éléments sans pack restaurés")
	}
	if err := s.ViderPack(false, "test"); err != nil {
		t.Fatal(err)
	}
	if lu := s.Pack(); lu.Pack != nil || lu.Err != nil {
		t.Fatalf("après retrait : %+v", lu)
	}
	if l, _ := s.ListerDocs(CollParcours); len(l) != 0 {
		t.Fatalf("éléments restés : %d", len(l))
	}
	if _, _, err := s.CreerElement([]byte(`{"type":"voie","nom":"Orpheline"}`), "test"); err == nil {
		t.Fatal("élément créé sans pack")
	}
}

func TestPackElements(t *testing.T) {
	s := ouvrir(t)
	if _, err := s.ImporterPack(lirePack(t, essaiPack), false, "test"); err != nil {
		t.Fatal(err)
	}
	for _, mauvais := range []string{
		`{"type":"voie","nom":"voie du gue","ref":""}{`,
		`{"type":"voie","nom":"Autre","ref":"essai-gue"}`,
		`{"type":"voie","nom":"voie de la lanterne"}`,
		`{"type":"inconnu","nom":"X"}`,
		`{"type":"voie","nom":"X","rangs":[{"bonus":[{"cible":"v.defense","valeur":"1"}]}]}`,
		`{"type":"metier","nom":"X","rangs":[{"utilisations":{"fois":1,"par":"jour"}}]}`,
	} {
		if _, _, err := s.CreerElement([]byte(mauvais), "test"); err == nil {
			t.Errorf("accepté : %s", mauvais)
		}
	}
	// renommer une voie suit sur les feuilles et dans les liens
	pj := creer(t, s, "pj", "Aldric", nil)
	if _, err := s.EcrireFeuille(pj.ID, []byte(`{"voies":[{"nom":"Voie du gué","rang":1}]}`), 0, "t"); err != nil {
		t.Fatal(err)
	}
	gue := element(t, s, "Voie du gué")
	if u, err := s.UtilisationsVoie(gue.ID); err != nil || len(u) != 1 || u[0].Rang != 1 {
		t.Fatalf("utilisations : %+v %v", u, err)
	}
	if _, err := s.ModifierElement(gue.ID, []byte(`{"type":"voie","ref":"essai-gue","nom":"Voie du bac"}`), "test"); err != nil {
		t.Fatal(err)
	}
	raw, _, _ := s.LireFeuille(pj.ID)
	if !strings.Contains(string(raw), "Voie du bac") {
		t.Fatalf("feuille : %s", raw)
	}
	if l := element(t, s, "Passeur").Liens; len(l) != 1 || l[0] != "voie:Voie du bac" {
		t.Fatalf("liens : %v", l)
	}
	if _, err := s.ModifierElement(gue.ID, []byte(`{"type":"metier","nom":"Voie du bac"}`), "test"); err == nil {
		t.Fatal("type changé")
	}
	if err := s.SupprimerElement(gue.ID, "test"); err != nil {
		t.Fatal(err)
	}
	if raw, _, _ = s.LireFeuille(pj.ID); !strings.Contains(string(raw), "Voie du bac") {
		t.Fatalf("feuille après suppression : %s", raw)
	}
}

func TestPackChangementDeSysteme(t *testing.T) {
	autre := `{"format":"cof-dm-pack","version":1,"cle":"autre","titre":"Autre"}`
	for nom, occuper := range map[string]func(s *Store){
		"feuille": func(s *Store) {
			pj := creer(t, s, "pj", "Aldric", nil)
			if _, err := s.EcrireFeuille(pj.ID, []byte(`{"ressources":{"pv":{"max":7}}}`), 0, "t"); err != nil {
				t.Fatal(err)
			}
		},
		"monstre": func(s *Store) {
			if _, err := s.CreerDoc("monstres", []byte(`{"nom":"Gluon"}`), "Gluon", "t"); err != nil {
				t.Fatal(err)
			}
		},
		"combat en cours": func(s *Store) {
			if _, err := s.CreerDoc("combats", []byte(`{"termine":false}`), "c", "t"); err != nil {
				t.Fatal(err)
			}
		},
	} {
		s := ouvrir(t)
		if _, err := s.ImporterPack(lirePack(t, essaiPack), false, "test"); err != nil {
			t.Fatal(err)
		}
		occuper(s)
		var c *ErrChangementSysteme
		if _, err := s.ImporterPack(lirePack(t, autre), false, "test"); !errors.As(err, &c) {
			t.Fatalf("%s : %v", nom, err)
		}
		if lu := s.Pack(); lu.Pack.Cle != "essai" || compter(t, s)["voie"] != 2 {
			t.Fatalf("%s : le refus a changé le pack", nom)
		}
		if _, err := s.ImporterPack(lirePack(t, autre), true, "test"); err != nil {
			t.Fatal(err)
		}
		if lu := s.Pack(); lu.Pack.Cle != "autre" || len(lu.Pack.Elements()) != 0 {
			t.Fatalf("%s : %+v", nom, lu.Pack)
		}
	}
	// un univers qui ne s'en sert pas en change sans confirmer ; un combat terminé ne compte pas
	s := ouvrir(t)
	_, _ = s.ImporterPack(lirePack(t, essaiPack), false, "test")
	_, _ = s.CreerDoc("combats", []byte(`{"termine":true}`), "c", "t")
	if _, err := s.ImporterPack(lirePack(t, autre), false, "test"); err != nil {
		t.Fatal(err)
	}
}

// Le pack et ses éléments voyagent entre le serveur et sa copie, un par un.
func TestPackSynchro(t *testing.T) {
	l := nouvelleLiaison(t, func(s *Store) {
		if _, err := s.ImporterPack(lirePack(t, essaiPack), false, "test"); err != nil {
			t.Fatal(err)
		}
	})
	if c := compter(t, l.copie); c["voie"] != 2 {
		t.Fatalf("copie : %v", c)
	}
	v := element(t, l.copie, "Voie de la lanterne")
	if _, err := l.copie.ModifierElement(v.ID, []byte(`{"type":"voie","nom":"Voie de la lanterne","description":"Revue."}`), "marion"); err != nil {
		t.Fatal(err)
	}
	l.echanger()
	l.stable()
	if e := element(t, l.serveur, "Voie de la lanterne"); e.Description != "Revue." || e.ID != v.ID {
		t.Fatalf("serveur : %+v", e)
	}
	if c, _ := l.serveur.Conflits(); len(c) != 0 {
		t.Fatalf("conflits : %v", c)
	}
	// un élément reçu que le pack n'accepte pas, ou un pack illisible, est refusé
	ch := []Changement{
		{Objet: ObjDocument, Cle: "999", Champ: "coll", Valeur: json.RawMessage(`"parcours"`)},
		{Objet: ObjDocument, Cle: "999", Champ: "data", Valeur: json.RawMessage(`{"type":"inconnu","nom":"X"}`)},
		{Objet: ObjReglage, Cle: MetaPack, Champ: "valeur", Valeur: json.RawMessage(`{"format":"cof-dm-regles"}`)},
	}
	refus, err := l.serveur.Appliquer(ch, nil, true)
	if err != nil || len(refus) != 3 {
		t.Fatalf("refus : %v %v", refus, err)
	}
	if c := compter(t, l.serveur); c["voie"] != 2 {
		t.Fatalf("après refus : %v", c)
	}
}

// Un univers d'avant les packs est refusé, sans qu'un seul octet change.
func TestUniversAncienRefuse(t *testing.T) {
	for nom, vieillir := range map[string][]string{
		"version 7":       {`UPDATE meta SET valeur='7' WHERE cle='version_donnees'`},
		"version 8":       {`UPDATE meta SET valeur='8' WHERE cle='version_donnees'`},
		"sans version":    {`DELETE FROM meta WHERE cle='version_donnees'`},
		"sans marque":     {`UPDATE meta SET valeur='4' WHERE cle='version_donnees'`, `PRAGMA application_id=0`},
		"vieux et ancien": {`UPDATE meta SET valeur='2' WHERE cle='version_donnees'`, `DROP TABLE feuilles`},
	} {
		chemin := filepath.Join(t.TempDir(), "u.cofdm")
		s, err := Ouvrir(chemin)
		if err != nil {
			t.Fatal(err)
		}
		creer(t, s, "pnj", "Roussel", nil)
		s.Fermer()
		db, err := sql.Open(pilote, chemin)
		if err != nil {
			t.Fatal(err)
		}
		for _, q := range vieillir {
			if _, err := db.Exec(q); err != nil {
				t.Fatal(err)
			}
		}
		db.Close()
		avant, _ := os.ReadFile(chemin)
		if _, err := Ouvrir(chemin); !errors.Is(err, ErrUniversAncien) {
			t.Fatalf("%s : %v", nom, err)
		}
		if apres, _ := os.ReadFile(chemin); !bytes.Equal(avant, apres) {
			t.Fatalf("%s : le fichier refusé a été modifié", nom)
		}
		if l, _ := filepath.Glob(chemin + "*"); len(l) != 1 {
			t.Fatalf("%s : fichiers : %v", nom, l)
		}
	}
	// un univers neuf est à la version 8
	s := ouvrir(t)
	if v, _ := s.Meta("version_donnees"); v != versionDonnees {
		t.Fatalf("univers neuf : version %q", v)
	}
	// et un export d'avant est refusé
	x, err := s.Exporter()
	if err != nil {
		t.Fatal(err)
	}
	x.Donnees = "7"
	if err := s.Restaurer(x, "test"); err == nil {
		t.Fatal("export ancien restauré")
	}
}
