package serveur

import (
	"net/url"
	"os/exec"
	"path/filepath"
	"testing"
)

// Les choix de la fin d'un PJ, côté écran (frontend/js/fin-choix.js) : la case du partage n'est
// proposée qu'au passage réel à mort ou parti, « Plus tard » n'écrit rien, le message dit ce qui a
// été fait. Le module n'a pas de page : node le lance (testdata/fin_choix.mjs) ; sans node, le test
// est sauté.
func TestFinChoixJS(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node introuvable : choix de la fin non vérifiés")
	}
	module, err := filepath.Abs("../../frontend/js/fin-choix.js")
	if err != nil {
		t.Fatal(err)
	}
	sortie, err := exec.Command(node, "testdata/fin_choix.mjs", (&url.URL{Scheme: "file", Path: filepath.ToSlash(module)}).String()).CombinedOutput()
	if err != nil {
		t.Fatalf("choix de la fin : %v\n%s", err, sortie)
	}
}
