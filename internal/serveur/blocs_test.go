package serveur

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Côté écran (frontend/js/blocs.js) : la mise en page de la feuille par le pack. Ce qu'il ne place pas
// revient à la fin, ce qu'il masque disparaît, et le MJ sait ce qui est masqué mais rempli. Le module
// n'a pas de page : node le lance (testdata/blocs.mjs). Sans node, le test est sauté sur un poste, et
// échoue en CI.
func TestBlocsJS(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("node introuvable en CI : la mise en page ne serait pas vérifiée")
		}
		t.Skip("node introuvable : mise en page non vérifiée")
	}
	src, err := os.ReadFile("../../frontend/js/blocs.js")
	if err != nil {
		t.Fatal(err)
	}
	module := filepath.Join(t.TempDir(), "blocs.mjs")
	if err := os.WriteFile(module, src, 0o644); err != nil {
		t.Fatal(err)
	}
	chemin := filepath.ToSlash(module)
	if !strings.HasPrefix(chemin, "/") {
		chemin = "/" + chemin // Windows : file:///C:/…
	}
	sortie, err := exec.Command(node, "testdata/blocs.mjs", "file://"+chemin).CombinedOutput()
	if err != nil {
		t.Fatalf("mise en page : %v\n%s", err, sortie)
	}
}
