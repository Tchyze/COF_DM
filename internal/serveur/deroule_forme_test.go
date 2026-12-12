package serveur

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Côté écran (frontend/js/deroule-forme.js) : la mise en forme « livre » du déroulé d'une séance
// (répliques des PNJ, encadrés à lire aux joueurs), vérifiée sous node (testdata/deroule_forme.mjs).
func TestDerouleFormeJS(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("node introuvable en CI : la mise en forme du déroulé ne serait pas vérifiée")
		}
		t.Skip("node introuvable : mise en forme du déroulé non vérifiée")
	}
	src, err := os.ReadFile("../../frontend/js/deroule-forme.js")
	if err != nil {
		t.Fatal(err)
	}
	module := filepath.Join(t.TempDir(), "deroule-forme.mjs")
	if err := os.WriteFile(module, src, 0o644); err != nil {
		t.Fatal(err)
	}
	chemin := filepath.ToSlash(module)
	if !strings.HasPrefix(chemin, "/") {
		chemin = "/" + chemin // Windows : file:///C:/…
	}
	sortie, err := exec.Command(node, "testdata/deroule_forme.mjs", "file://"+chemin).CombinedOutput()
	if err != nil {
		t.Fatalf("mise en forme du déroulé : %v\n%s", err, sortie)
	}
}
