package serveur

import (
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"
	"testing"
)

// L'aperçu des liens (frontend/js/apercu.js) montre les champs réservés au MJ : aucune page des
// joueurs, ni l'afficheur de table, ni la page de l'administrateur ne doit le charger, même de
// loin (import d'un import, import dynamique). Le test suit le graphe des modules depuis chaque
// page ; il vérifie aussi que l'interface du MJ le charge bien, pour que le parcours ne passe pas
// à côté sans rien dire.
func TestApercuHorsPagesJoueurs(t *testing.T) {
	front := os.DirFS("../../frontend")
	const apercu = "js/apercu.js"
	if _, err := fs.Stat(front, apercu); err != nil {
		t.Fatalf("%s introuvable : %v", apercu, err)
	}
	for _, page := range []string{"joueur.html", "afficheur.html", "admin.html"} {
		atteints := modulesAtteints(t, front, page)
		if len(atteints) < 2 {
			t.Fatalf("%s : %d fichier(s) atteint(s), le parcours des modules ne trouve rien", page, len(atteints))
		}
		if chemin, ok := atteints[apercu]; ok {
			t.Errorf("%s charge %s (par %s) : la mini-fiche montrerait des champs réservés au MJ", page, apercu, chemin)
		}
	}
	if _, ok := modulesAtteints(t, front, "index.html")[apercu]; !ok {
		t.Errorf("index.html ne charge pas %s : le parcours des modules est-il encore juste ?", apercu)
	}
}

// reScript : un script d'une page HTML ; reImport : un module importé (statique, nu ou dynamique).
var (
	reScript = regexp.MustCompile(`<script[^>]*\ssrc=["']([^"']+\.js)["']`)
	reImport = regexp.MustCompile(`(?:\bfrom|\bimport)\s*\(?\s*["']([^"']+\.js)["']`)
)

// modulesAtteints : les fichiers JS chargés par la page, directement ou par import, chacun avec le
// fichier qui l'importe.
func modulesAtteints(t *testing.T, front fs.FS, page string) map[string]string {
	t.Helper()
	atteints := map[string]string{page: ""}
	file := []string{page}
	for len(file) > 0 {
		cur := file[0]
		file = file[1:]
		src, err := fs.ReadFile(front, cur)
		if err != nil {
			t.Fatalf("%s (importé par %s) : %v", cur, atteints[cur], err)
		}
		re := reImport
		if strings.HasSuffix(cur, ".html") {
			re = reScript
		}
		for _, m := range re.FindAllStringSubmatch(string(src), -1) {
			cible := m[1]
			if strings.HasPrefix(cible, "/") {
				cible = strings.TrimPrefix(cible, "/")
			} else {
				cible = path.Join(path.Dir(cur), cible)
			}
			if _, vu := atteints[cible]; vu {
				continue
			}
			atteints[cible] = cur
			file = append(file, cible)
		}
	}
	return atteints
}
