package serveur

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Tchyze/cof_dm/internal/comptes"
	"github.com/Tchyze/cof_dm/internal/store"
)

// universAncien écrit un univers marqué d'avant les packs système, et rend son contenu.
func universAncien(t *testing.T, chemin string) []byte {
	t.Helper()
	st, err := store.Ouvrir(chemin)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetMeta("version_donnees", "7"); err != nil {
		t.Fatal(err)
	}
	st.Fermer()
	b, err := os.ReadFile(chemin)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func intact(t *testing.T, chemin string, avant []byte) {
	t.Helper()
	if apres, err := os.ReadFile(chemin); err != nil || !bytes.Equal(avant, apres) {
		t.Fatalf("%s : univers refusé modifié (%v)", chemin, err)
	}
}

// Un univers d'avant les packs n'empêche pas l'application de démarrer : un autre est ouvert, le MJ
// est averti, et le fichier refusé ne change pas.
func TestUniversAncienAuDemarrage(t *testing.T) {
	dir := t.TempDir()
	ancien := filepath.Join(dir, "univers", nomParDefaut+store.Extension)
	avant := universAncien(t, ancien)

	b := nouvelleAppli(t, dir) // le défaut est ancien
	if b.courant()["nom"] != nomParDefaut+" 2" {
		t.Fatalf("univers ouvert : %v", b.courant())
	}
	if _, v := b.appel(false, "GET", "/api/univers", nil); !strings.Contains(v["avertissement"].(string), "plus ancienne") {
		t.Fatalf("avertissement : %v", v)
	}
	if c, v := b.appel(false, "POST", "/api/univers/bibliotheque", map[string]any{"source": ancien}); c != 422 || !strings.Contains(v["detail"].(string), "plus ancienne") {
		t.Fatalf("reprise depuis un univers ancien : %d %v", c, v)
	}
	intact(t, ancien, avant)
	b.a.Fermer()

	// désigné au lancement, ou noté comme dernier ouvert : de même
	for _, demande := range []string{"", ancien} {
		a := NouvelleApplication(Options{Version: "test", DossierDon: dir, Port: 8100, Frontend: fstest.MapFS{"index.html": {Data: []byte("<html>")}}})
		if err := a.reg.SetMeta(regUnivers, ancien); err != nil {
			t.Fatal(err)
		}
		if err := a.Demarrer(demande); err != nil {
			t.Fatalf("démarrage (%q) : %v", demande, err)
		}
		if a.st == nil || a.st.Chemin() == ancien {
			t.Fatalf("démarrage (%q) : aucun univers lisible ouvert", demande)
		}
		a.Fermer()
	}
	intact(t, ancien, avant)
}

// Un serveur sert les autres univers de son dossier.
func TestServeurAvecUniversAncien(t *testing.T) {
	dir := t.TempDir()
	ancien := filepath.Join(dir, "univers", nomParDefaut+store.Extension)
	avant := universAncien(t, ancien)
	bon, err := store.Ouvrir(filepath.Join(dir, "univers", "Autre"+store.Extension))
	if err != nil {
		t.Fatal(err)
	}
	id := bon.ID()
	bon.Fermer()
	reg, err := comptes.Ouvrir(filepath.Join(t.TempDir(), "comptes.json"))
	if err != nil {
		t.Fatal(err)
	}
	a := NouvelleApplication(Options{Version: "test", DossierDon: dir, Port: 8100, Comptes: reg,
		Frontend: fstest.MapFS{"index.html": {Data: []byte("<html>")}}})
	if err := a.Demarrer(""); err != nil {
		t.Fatal(err)
	}
	defer a.Fermer()
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.tous[id] == nil {
		t.Fatalf("l'autre univers n'est pas servi : %d ouverts", len(a.tous))
	}
	for _, o := range a.tous {
		if o.st.Chemin() == ancien {
			t.Fatal("univers ancien servi")
		}
	}
	intact(t, ancien, avant)
}

// Un univers refusé est signalé même si un autre s'ouvre, et le reste à chaque lancement tant que son
// fichier est connu.
func TestUniversAncienResteSignale(t *testing.T) {
	dir := t.TempDir()
	ailleurs := filepath.Join(t.TempDir(), "Vieux"+store.Extension)
	avant := universAncien(t, ailleurs)
	nouvelle := func(demande string) string {
		t.Helper()
		a := NouvelleApplication(Options{Version: "test", DossierDon: dir, Port: 8100, Frontend: fstest.MapFS{"index.html": {Data: []byte("<html>")}}})
		if err := a.Demarrer(demande); err != nil {
			t.Fatalf("démarrage (%q) : %v", demande, err)
		}
		defer a.Fermer()
		a.mu.RLock()
		defer a.mu.RUnlock()
		if a.st == nil || a.st.Chemin() == ailleurs {
			t.Fatal("aucun univers lisible ouvert")
		}
		return a.avertissement
	}
	nouvelle("")
	// désigné au lancement : un autre s'ouvre (le dernier), et le refus est dit
	if m := nouvelle(ailleurs); !strings.Contains(m, "Vieux") || !strings.Contains(m, "plus ancienne") {
		t.Fatalf("au refus : %q", m)
	}
	if m := nouvelle(""); !strings.Contains(m, "Vieux") {
		t.Fatalf("au lancement suivant : %q", m)
	}
	intact(t, ailleurs, avant)
	if err := os.Remove(ailleurs); err != nil {
		t.Fatal(err)
	}
	if m := nouvelle(""); m != "" {
		t.Fatalf("fichier disparu : %q", m)
	}
}

// Un serveur qui sert déjà un univers n'en crée pas un neuf quand le dernier est refusé.
func TestServeurNeCreePasDeNeuf(t *testing.T) {
	dir := t.TempDir()
	ancien := filepath.Join(t.TempDir(), "Vieux"+store.Extension)
	universAncien(t, ancien)
	bon, err := store.Ouvrir(filepath.Join(dir, "univers", "Autre"+store.Extension))
	if err != nil {
		t.Fatal(err)
	}
	bon.Fermer()
	reg, err := comptes.Ouvrir(filepath.Join(t.TempDir(), "comptes.json"))
	if err != nil {
		t.Fatal(err)
	}
	a := NouvelleApplication(Options{Version: "test", DossierDon: dir, Port: 8100, Comptes: reg,
		Frontend: fstest.MapFS{"index.html": {Data: []byte("<html>")}}})
	if err := a.reg.SetMeta(regUnivers, ancien); err != nil {
		t.Fatal(err)
	}
	if err := a.Demarrer(""); err != nil {
		t.Fatal(err)
	}
	defer a.Fermer()
	l, _ := filepath.Glob(filepath.Join(dir, "univers", "*"+store.Extension))
	a.mu.RLock()
	defer a.mu.RUnlock()
	if len(a.tous) != 1 || len(l) != 1 || !strings.Contains(a.avertissement, "Vieux") {
		t.Fatalf("univers : %v, avertissement %q", l, a.avertissement)
	}
}
