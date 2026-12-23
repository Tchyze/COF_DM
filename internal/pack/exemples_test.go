package pack

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// Les packs d'exemples/ et ceux que montre leur README se lisent comme ceux d'un utilisateur.
func TestExemples(t *testing.T) {
	l, _ := filepath.Glob("../../exemples/*.json")
	if len(l) == 0 {
		t.Fatal("aucun pack dans exemples/")
	}
	for _, f := range l {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		p, err := Lire(data)
		if err != nil {
			t.Fatalf("%s : %v", f, err)
		}
		if !p.AUneFeuille() || p.Combat == nil || p.Feuille == nil || len(p.Elements()) == 0 {
			t.Fatalf("%s : un exemple montre une feuille, sa mise en page, un combat et des parcours", f)
		}
	}
	lisez, err := os.ReadFile("../../exemples/README.md")
	if err != nil {
		t.Fatal(err)
	}
	blocs := regexp.MustCompile("(?s)```json\n(.*?)\n```").FindAllStringSubmatch(string(lisez), -1)
	if len(blocs) == 0 {
		t.Fatal("README : aucun pack montré")
	}
	for i, b := range blocs {
		if _, err := Lire([]byte(b[1])); err != nil {
			t.Fatalf("README, exemple %d : %v", i+1, err)
		}
	}
}
