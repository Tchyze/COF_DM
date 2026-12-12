package serveur

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Côté écran (frontend/js/jets-choix.js) : le libellé d'un jet saisi, le même partout (« Total du
// jet (1d8+2) » : le MJ, le joueur et le bandeau des jets récurrents), les compteurs (ce qui
// reste), les avertissements d'un aperçu, et la fenêtre d'une proposition tranchée ailleurs, qui se
// ferme quand la liste relue ne la porte plus (sauf pendant la décision du MJ lui-même). Le module
// n'a pas de page : node le lance (testdata/jets_choix.mjs). Sans node, le test est sauté sur un
// poste, et échoue en CI.
func TestJetsChoixJS(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("node introuvable en CI : les jets saisis ne seraient pas vérifiés")
		}
		t.Skip("node introuvable : jets saisis non vérifiés")
	}
	src, err := os.ReadFile("../../frontend/js/jets-choix.js")
	if err != nil {
		t.Fatal(err)
	}
	module := filepath.Join(t.TempDir(), "jets-choix.mjs")
	if err := os.WriteFile(module, src, 0o644); err != nil {
		t.Fatal(err)
	}
	chemin := filepath.ToSlash(module)
	if !strings.HasPrefix(chemin, "/") {
		chemin = "/" + chemin // Windows : file:///C:/…
	}
	sortie, err := exec.Command(node, "testdata/jets_choix.mjs", "file://"+chemin).CombinedOutput()
	if err != nil {
		t.Fatalf("jets saisis : %v\n%s", err, sortie)
	}
}
