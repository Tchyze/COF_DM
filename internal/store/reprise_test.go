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
)

// universDix : un univers rangé comme à la version 10 des données, avec deux PJ dont la feuille a un
// « critique sur » de 20 et de 19. Rend son chemin et les identifiants des deux PJ.
func universDix(t *testing.T) (chemin string, vingt, dixneuf int64) {
	t.Helper()
	chemin = filepath.Join(t.TempDir(), "u.cofdm")
	s, err := Ouvrir(chemin)
	if err != nil {
		t.Fatal(err)
	}
	a := creer(t, s, "pj", "Aubin", map[string]any{})
	b := creer(t, s, "pj", "Brune", map[string]any{})
	for e, crit := range map[int64]string{a.ID: "20", b.ID: "19"} {
		if _, err := s.EcrireFeuille(e, []byte(`{"crit":`+crit+`,"ressources":{"pv":{"max":7}}}`), 0, "t"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.db.Exec(`UPDATE meta SET valeur='10' WHERE cle='version_donnees'`); err != nil {
		t.Fatal(err)
	}
	if err := s.Fermer(); err != nil {
		t.Fatal(err)
	}
	return chemin, a.ID, b.ID
}

func critDe(t *testing.T, s *Store, id int64) int {
	t.Helper()
	b, _, err := s.LireFeuille(id)
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Crit      int             `json:"crit"`
		Ressource json.RawMessage `json:"ressources"`
	}
	if err := json.Unmarshal(b, &f); err != nil || len(f.Ressource) == 0 {
		t.Fatalf("feuille %d : %s (%v)", id, b, err)
	}
	return f.Crit
}

func TestRepriseCritDeFeuille(t *testing.T) {
	chemin, vingt, dixneuf := universDix(t)
	dossier := filepath.Join(t.TempDir(), "sauvegardes")
	s, err := Ouvrir(chemin, OptionsOuverture{Sauvegardes: func(id string) string {
		if id == "" {
			t.Error("identifiant d'univers vide")
		}
		return dossier
	}})
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := s.Meta("version_donnees"); v != versionDonnees {
		t.Fatalf("version %q", v)
	}
	if n := critDe(t, s, vingt); n != 0 {
		t.Fatalf("20 devient 0 : %d", n)
	}
	if n := critDe(t, s, dixneuf); n != 19 {
		t.Fatalf("19 reste 19 : %d", n)
	}
	copies, _ := filepath.Glob(filepath.Join(dossier, "*_"+MotifReprise+Extension))
	if len(copies) != 1 {
		t.Fatalf("une sauvegarde d'avant la reprise attendue : %v", copies)
	}
	if info, _ := os.Stat(copies[0]); info.Mode().Perm() != 0o600 {
		t.Fatalf("droits de la copie : %v", info.Mode())
	}
	// la reprise est au journal, de l'auteur du système
	trace := false
	for _, j := range journalDe(t, s) {
		trace = trace || (strings.Contains(j, "20 devient 0") && strings.Contains(j, "cof-dm"))
	}
	if !trace {
		t.Error("la reprise de la feuille n'est pas au journal")
	}
	s.Fermer()

	// la copie redonne l'univers d'avant : version 10, critique sur 20 ; remise à la place, il se reprend de nouveau
	if err := os.WriteFile(chemin, mustLire(t, copies[0]), 0o600); err != nil {
		t.Fatal(err)
	}
	if v, data := lireBrut(t, chemin, vingt); v != "10" || !strings.Contains(data, `"crit":20`) {
		t.Fatalf("la copie n'est pas l'univers d'avant : version %q, feuille %s", v, data)
	}
	r, err := Ouvrir(chemin, OptionsOuverture{Sauvegardes: func(string) string { return dossier }})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Fermer()
	if n := critDe(t, r, vingt); n != 0 {
		t.Fatalf("après restauration et reprise : %d", n)
	}
}

// lireBrut lit la version des données et une feuille d'un fichier, sans l'ouvrir comme univers.
func lireBrut(t *testing.T, chemin string, id int64) (version, feuille string) {
	t.Helper()
	abs, _ := filepath.Abs(chemin)
	db, err := sql.Open(pilote, adresseLecture(abs))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.QueryRow(`SELECT valeur FROM meta WHERE cle='version_donnees'`).Scan(&version)
	db.QueryRow(`SELECT data FROM feuilles WHERE entite=?`, id).Scan(&feuille)
	return version, feuille
}

// Une sauvegarde qui échoue refuse l'ouverture : le fichier reste octet pour octet ce qu'il était.
func TestRepriseSansSauvegardeRefusee(t *testing.T) {
	chemin, vingt, _ := universDix(t)
	avant := mustLire(t, chemin)
	occupe := filepath.Join(t.TempDir(), "fichier")
	if err := os.WriteFile(occupe, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	cas := map[string]OptionsOuverture{
		"dossier impossible": {Sauvegardes: func(string) string { return filepath.Join(occupe, "sauvegardes") }},
		"aucun dossier":      {},
	}
	for nom, o := range cas {
		t.Run(nom, func(t *testing.T) {
			s, err := Ouvrir(chemin, o)
			if err == nil {
				s.Fermer()
				t.Fatal("l'univers s'est ouvert sans sauvegarde")
			}
			var v ErrValidation
			if !errors.As(err, &v) || !strings.Contains(v.Msg, "sauvegarde préalable a échoué") || !strings.Contains(v.Msg, "pas été ouvert ni modifié") {
				t.Fatalf("message : %v", err)
			}
			if !bytes.Equal(avant, mustLire(t, chemin)) {
				t.Fatal("le fichier a été modifié")
			}
			if _, err := os.Stat(chemin + "-journal"); err == nil {
				t.Fatal("un journal SQLite est resté")
			}
		})
	}
	if v, data := lireBrut(t, chemin, vingt); v != "10" || !strings.Contains(data, `"crit":20`) {
		t.Fatalf("univers changé : %q %s", v, data)
	}
}

// Un univers déjà à jour, ou neuf, ne se sauvegarde pas à l'ouverture.
func TestRepriseSansObjetPasDeCopie(t *testing.T) {
	dossier := t.TempDir()
	o := OptionsOuverture{Sauvegardes: func(string) string { return dossier }}
	chemin := filepath.Join(t.TempDir(), "n.cofdm")
	for range 2 {
		s, err := Ouvrir(chemin, o)
		if err != nil {
			t.Fatal(err)
		}
		s.Fermer()
	}
	if l, _ := os.ReadDir(dossier); len(l) != 0 {
		t.Fatalf("copies inutiles : %v", l)
	}
}

func mustLire(t *testing.T, f string) []byte {
	t.Helper()
	b, err := os.ReadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func journalDe(t *testing.T, s *Store) []string {
	t.Helper()
	rows, err := s.db.Query(`SELECT action || ' ' || detail || ' ' || auteur FROM journal`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var l string
		rows.Scan(&l)
		out = append(out, l)
	}
	return out
}
