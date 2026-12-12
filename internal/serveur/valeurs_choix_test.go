package serveur

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Côté écran (frontend/js/valeurs-choix.js) : une valeur touchée par des effets qui s'annulent
// (FOR −2 et +2) reste en évidence, et son survol donne chaque terme (« FOR 15 = 15 − 2 Venin + 2
// Potion »). Le module n'a pas de page : node le lance (testdata/valeurs_choix.mjs). Sans node, le
// test est sauté sur un poste, et échoue en CI.
func TestValeursChoixJS(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("node introuvable en CI : la mise en évidence des valeurs ne serait pas vérifiée")
		}
		t.Skip("node introuvable : mise en évidence non vérifiée")
	}
	src, err := os.ReadFile("../../frontend/js/valeurs-choix.js")
	if err != nil {
		t.Fatal(err)
	}
	module := filepath.Join(t.TempDir(), "valeurs-choix.mjs")
	if err := os.WriteFile(module, src, 0o644); err != nil {
		t.Fatal(err)
	}
	chemin := filepath.ToSlash(module)
	if !strings.HasPrefix(chemin, "/") {
		chemin = "/" + chemin // Windows : file:///C:/…
	}
	sortie, err := exec.Command(node, "testdata/valeurs_choix.mjs", "file://"+chemin).CombinedOutput()
	if err != nil {
		t.Fatalf("mise en évidence : %v\n%s", err, sortie)
	}
}
