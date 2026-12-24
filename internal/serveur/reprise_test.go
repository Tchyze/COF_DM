package serveur

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Tchyze/cof_dm/internal/store"
)

func universDix(t *testing.T, chemin string) []byte {
	t.Helper()
	st, err := store.Ouvrir(chemin)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Creer("pnj", "Roussel", map[string]any{"statut": "vivant"}, nil, "t"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetMeta("version_donnees", "10"); err != nil {
		t.Fatal(err)
	}
	st.Fermer()
	b, err := os.ReadFile(chemin)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func appliVide(dir string) *Application {
	return NouvelleApplication(Options{Version: "test", DossierDon: dir, Port: 8100, Frontend: fstest.MapFS{"index.html": {Data: []byte("<html>")}}})
}

// Un univers d'une forme de données plus ancienne est copié dans les sauvegardes de l'application avant
// sa reprise ; si la copie échoue, il ne s'ouvre pas et n'est pas modifié.
func TestRepriseSauvegardeeParLApplication(t *testing.T) {
	dir := t.TempDir()
	chemin := filepath.Join(t.TempDir(), "u.cofdm")
	avant := universDix(t, chemin)
	a := appliVide(dir)
	if err := a.Ouvrir(chemin, true); err != nil {
		t.Fatal(err)
	}
	copies, _ := filepath.Glob(filepath.Join(dir, "sauvegardes", a.st.ID(), "*_reprise.cofdm"))
	if len(copies) != 1 {
		t.Fatalf("sauvegarde d'avant la reprise : %v", copies)
	}
	vue := false
	for _, c := range listerSauvegardes(filepath.Dir(copies[0])) {
		vue = vue || c.Motif == motifReprise
	}
	if !vue {
		t.Fatal("la sauvegarde d'avant la reprise n'est pas listée")
	}
	a.Fermer()

	// sauvegardes impossibles : le dossier est pris par un fichier
	dir2 := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir2, "sauvegardes"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	chemin2 := filepath.Join(t.TempDir(), "v.cofdm")
	avant = universDix(t, chemin2)
	b := appliVide(dir2)
	err := b.Ouvrir(chemin2, true)
	if err == nil || !strings.Contains(err.Error(), "sauvegarde préalable a échoué") {
		t.Fatalf("ouverture sans sauvegarde : %v", err)
	}
	intact(t, chemin2, avant)
	b.Fermer()
}

// L'identifiant vient du fichier : il ne fait pas sortir du dossier des sauvegardes.
func TestSauvegardesIdentifiantHostile(t *testing.T) {
	dir, chemin := t.TempDir(), filepath.Join(t.TempDir(), "u.cofdm")
	a := appliVide(dir)
	for _, id := range []string{"", "../../ailleurs", "..", `c:\x`} { // "" : le sien
		st, err := store.Ouvrir(chemin)
		if err != nil {
			t.Fatal(err)
		}
		attendu := st.ID()
		if id != "" {
			attendu = "identifiant-illisible"
			err = st.SetMeta("univers_id", id)
			st.Fermer()
			if err != nil {
				t.Fatal(err)
			}
			if st, err = store.Ouvrir(chemin); err != nil {
				t.Fatal(err)
			}
		}
		if d := a.dossierSauvegardes(st); d != filepath.Join(dir, "sauvegardes", attendu) {
			t.Errorf("%q : %s", id, d)
		}
		st.Fermer()
	}
}
