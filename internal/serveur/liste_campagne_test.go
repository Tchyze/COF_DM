package serveur

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"testing"
)

// Listes filtrées par campagne : campagne=<id> garde les fiches rattachées (champ campagne ou
// campagnes) ; sans_campagne=1, celles qui n'en ont aucune ; les deux ensemble, campagne l'emporte.
func TestListeParCampagne(t *testing.T) {
	b := nouveau(t)
	marches := b.fiche("campagne", "Les Marches", nil)
	brumes := b.fiche("campagne", "Les Brumes", nil)
	b.fiche("pnj", "Aubin", map[string]any{"campagnes": []any{marches}})
	b.fiche("pnj", "Bérénice", map[string]any{"campagnes": []any{marches, brumes}})
	b.fiche("pnj", "Corentin", map[string]any{"campagnes": []any{brumes}})
	b.fiche("pnj", "Dalia", nil)
	b.fiche("quete", "Le phare", map[string]any{"campagne": marches})
	b.fiche("quete", "Sans attache", nil)
	ancien := b.fiche("pnj", "Éloi", nil)
	if c, _ := b.local("POST", fmt.Sprintf("/api/entites/%v/archive", ancien), map[string]any{"archive": true}); c != 200 {
		t.Fatal("archive")
	}
	noms := func(u string) string {
		c, v := b.local("GET", u, nil)
		if c != 200 {
			t.Fatalf("%s : %d %v", u, c, v)
		}
		var l []map[string]any
		if err := json.Unmarshal([]byte(v["_liste"].(string)), &l); err != nil {
			t.Fatalf("%s : %v", u, err)
		}
		out := []string{}
		for _, x := range l {
			out = append(out, x["nom"].(string))
		}
		sort.Strings(out)
		return strings.Join(out, ",")
	}
	for u, voulu := range map[string]string{
		"/api/entites?type=pnj":                                                  "Aubin,Bérénice,Corentin,Dalia",
		fmt.Sprintf("/api/entites?type=pnj&campagne=%v", marches):                "Aubin,Bérénice",
		fmt.Sprintf("/api/entites?type=pnj&campagne=%v", brumes):                 "Bérénice,Corentin",
		"/api/entites?type=pnj&sans_campagne=1":                                  "Dalia",
		fmt.Sprintf("/api/entites?type=quete&campagne=%v", marches):              "Le phare",
		"/api/entites?type=quete&sans_campagne=1":                                "Sans attache",
		fmt.Sprintf("/api/entites?type=pnj&campagne=%v&sans_campagne=1", brumes): "Bérénice,Corentin",
		"/api/entites?type=pnj&sans_campagne=1&q=Dalia":                          "Dalia",
		"/api/entites?type=pnj&sans_campagne=1&q=Aubin":                          "",
		"/api/entites?type=pnj&sans_campagne=1&archives=1":                       "Dalia,Éloi",
	} {
		if got := noms(u); got != voulu {
			t.Errorf("%s : %q, attendu %q", u, got, voulu)
		}
	}

	// une campagne archivée filtre comme les autres ; elle n'est listée qu'avec archives=1, marquée
	if c, _ := b.local("POST", fmt.Sprintf("/api/entites/%v/archive", brumes), map[string]any{"archive": true}); c != 200 {
		t.Fatal("archive de la campagne")
	}
	if got := noms(fmt.Sprintf("/api/entites?type=pnj&campagne=%v", brumes)); got != "Bérénice,Corentin" {
		t.Errorf("campagne archivée : %q", got)
	}
	if got := noms("/api/entites?type=campagne"); got != "Les Marches" {
		t.Errorf("campagnes sans archives : %q", got)
	}
	_, v := b.local("GET", "/api/entites?type=campagne&archives=1", nil)
	if l := v["_liste"].(string); !strings.Contains(l, `"nom":"Les Brumes"`) || !strings.Contains(l, `"archive":true`) {
		t.Errorf("campagnes avec archives : %s", l)
	}
}
