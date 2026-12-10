package serveur

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Les choix de la fin d'un PJ, côté écran (frontend/js/fin-choix.js), par lesquels passent le
// dialogue de la fin, le formulaire de la fiche et le bilan des combats : la case du partage n'est
// proposée qu'au passage réel à mort ou parti ; « Plus tard » n'écrit rien ; « Marquer mort sans
// détails » ne pose que le statut ; le message dit ce qui a été fait. Le module n'a pas de page :
// node le lance (testdata/fin_choix.mjs). Sans node, le test est sauté sur un poste, et échoue en CI.
func TestFinChoixJS(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("node introuvable en CI : les choix de la fin d'un PJ ne seraient pas vérifiés")
		}
		t.Skip("node introuvable : choix de la fin non vérifiés")
	}
	// le module en .mjs le temps du test : node le lit comme un module ES quelle que soit sa version
	src, err := os.ReadFile("../../frontend/js/fin-choix.js")
	if err != nil {
		t.Fatal(err)
	}
	module := filepath.Join(t.TempDir(), "fin-choix.mjs")
	if err := os.WriteFile(module, src, 0o644); err != nil {
		t.Fatal(err)
	}
	chemin := filepath.ToSlash(module)
	if !strings.HasPrefix(chemin, "/") {
		chemin = "/" + chemin // Windows : file:///C:/…
	}
	sortie, err := exec.Command(node, "testdata/fin_choix.mjs", "file://"+chemin).CombinedOutput()
	if err != nil {
		t.Fatalf("choix de la fin : %v\n%s", err, sortie)
	}
}
