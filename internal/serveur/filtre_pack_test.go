package serveur

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Tchyze/cof_dm/internal/pack"
)

// Le filtre des joueurs est gardé d'une requête à l'autre : un pack remplacé par un autre, qui réserve
// un champ de plus, ne doit jamais laisser passer ce champ, même quand des joueurs lisent pendant l'import.
func TestPackRemplaceSansFuite(t *testing.T) {
	b, _ := bancReseau(t)
	leur := func(mj bool) string {
		return packEssai(fmt.Sprintf(`{"champs":[{"cle":"penumbra","nom":"Penumbra","genre":"nombre","mj":%v}],
			"derivees":[{"cle":"tulle","nom":"Tulle","formule":"champ.penumbra + 1"},{"cle":"defense","nom":"DEF","formule":"mod.dex"},{"cle":"initiative","nom":"Init","formule":"carac.dex"},
			 {"cle":"att_contact","nom":"C","formule":"niveau"},{"cle":"att_distance","nom":"D","formule":"niveau"},{"cle":"att_magie","nom":"M","formule":"niveau"}]}`, mj))
	}
	importer := func(mj bool) {
		t.Helper()
		if c, v := b.local("POST", "/api/pack/import", leur(mj)); c != 200 {
			t.Fatalf("import (mj=%v) : %d %v", mj, c, v)
		}
	}
	importer(false)
	pj := b.fiche("pj", "Aldric", map[string]any{"statut": "actif"})
	b.local("POST", fmt.Sprintf("/api/entites/%v/partage", pj), map[string]any{"partage": true})
	b.local("PUT", fmt.Sprintf("/api/entites/%v/feuille", pj), map[string]any{"ressources": vie(10), "champs": map[string]any{"penumbra": 6}})
	b.local("POST", "/api/acces/joueurs", map[string]any{"active": true})
	urls := []string{fmt.Sprintf("/api/entites/%v/feuille", pj), "/api/pack", fmt.Sprintf("/api/pack/parcours?pj=%v", pj)}
	lire := func(url string) string {
		c, corps := b.joueurLibre("GET", url, nil, false)
		if c != 200 {
			t.Errorf("%s : %d %s", url, c, corps)
		}
		return corps
	}
	for range 12 {
		importer(false)
		if x := lire(urls[0]); !strings.Contains(x, `"penumbra"`) || !strings.Contains(x, "tulle") {
			t.Fatalf("champ public absent : %s", x)
		}
		var g sync.WaitGroup
		for i := range 6 {
			g.Go(func() { lire(urls[i%len(urls)]) })
		}
		importer(true)
		for _, u := range urls {
			if x := strings.ToLower(lire(u)); strings.Contains(x, "penumbra") || strings.Contains(x, "tulle") {
				t.Fatalf("%s : le champ devenu réservé est montré : %s", u, x)
			}
		}
		g.Wait()
	}
	// retiré : plus rien ne dit ce qui était réservé
	if c, v := b.local("DELETE", "/api/pack?confirmer=1", nil); c != 200 && c != 204 {
		t.Fatalf("retrait : %d %v", c, v)
	}
	if x := lire(urls[0]); strings.Contains(x, "penumbra") {
		t.Fatalf("après le retrait : %s", x)
	}
}

// Une longue chaîne de valeurs qui dépendent d'un champ réservé est suivie jusqu'au bout, et calculée
// une seule fois par pack.
func TestFiltreChaineReservee(t *testing.T) {
	p := &pack.Pack{Champs: []pack.Champ{{Cle: "s", MJ: true}}}
	const n = 190
	for i := range n { // dans le pire ordre : la valeur qui lit le champ vient en dernier
		f := fmt.Sprintf("v.z%d", i+1) + strings.Repeat(fmt.Sprintf(" + v.z%d * 0", i+1), 12)
		if i == n-1 {
			f = "champ.s"
		}
		p.Derivees = append(p.Derivees, pack.Derivee{Cle: fmt.Sprintf("z%d", i), Nom: "Z", Formule: f})
	}
	s := &Serveur{}
	un := s.filtre(p)
	if len(un.caches.derivees) != n || len(un.vue.Derivees) != 0 {
		t.Fatalf("%d valeurs réservées, %d montrées", len(un.caches.derivees), len(un.vue.Derivees))
	}
	debut := time.Now()
	for range 1000 {
		if s.filtre(p) != un {
			t.Fatal("filtre recalculé pour le même pack")
		}
	}
	if d := time.Since(debut); d > time.Second {
		t.Fatalf("mille lectures du filtre : %v", d)
	}
	autre := *p
	if s.filtre(&autre) == un {
		t.Fatal("un autre pack reçoit le filtre du premier")
	}
}
