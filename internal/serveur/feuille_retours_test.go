package serveur

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// Règles de feuille incomplètes : la feuille (du MJ comme de la page des joueurs) et GET /api/regles
// disent ce qui manque. DM d'une arme : la caractéristique que les règles ajoutent et le bonus de
// DM, lancés en combat ; sans caractéristique de magie, le combat ne propose pas d'attaque magique.
// Règles inventées pour le test.
func TestFeuilleReglesEtDegats(t *testing.T) {
	b, _ := bancReseau(t)
	camp := b.fiche("campagne", "Les Marches", map[string]any{"statut": "en cours"})
	pj := b.fiche("pj", "Odile", map[string]any{"campagne": camp, "statut": "actif", "niveau": 2})
	url := fmt.Sprintf("/api/entites/%v/feuille", pj)
	if c, v := b.local("PUT", url, map[string]any{"pv": 12, "carac_magie": "", "valeurs": map[string]any{"FOR": 16, "DEX": 12},
		"attaques": []any{map[string]any{"nom": "Hache", "type": "C", "dm": "1d8", "mod": 1, "bonus_dm": 1},
			map[string]any{"nom": "Flammèche", "type": "M", "dm": "1d6"}}}); c != 200 {
		t.Fatalf("feuille : %d %v", c, v)
	}
	manquent := func(v map[string]any) []string {
		var cles []string
		l, _ := v["regles_manquent"].([]any)
		for _, x := range l {
			cles = append(cles, x.(map[string]any)["cle"].(string))
		}
		return cles
	}
	_, v := b.local("GET", url, nil)
	if m := manquent(v); strings.Join(m, ",") != "defense_base,de_de_vie,carac_magie" {
		t.Fatalf("sans règles, manquent : %v", m)
	}
	if _, v := b.local("GET", "/api/regles", nil); len(v["personnage_manque"].([]any)) != 3 {
		t.Fatalf("GET /api/regles : %v", v["personnage_manque"])
	}
	// … et sur la page des joueurs
	b.local("POST", "/api/acces/joueurs", map[string]any{"active": true})
	c, corps := b.joueurLibre("GET", url, nil, false)
	var vj map[string]any
	_ = json.Unmarshal([]byte(corps), &vj)
	if c != 200 || len(manquent(vj)) != 3 {
		t.Fatalf("page des joueurs : %d %s", c, corps)
	}

	if c, v := b.local("POST", "/api/regles/import", map[string]any{"format": "cof-dm-regles",
		"personnage": map[string]any{"defense_base": 7, "de_de_vie": "d6", "caracs_magie": []any{"INT", "SAG"}, "degats": map[string]any{"C": "FOR"}}}); c != 200 {
		t.Fatalf("import : %d %v", c, v)
	}
	_, v = b.local("GET", url, nil)
	if m := manquent(v); len(m) != 0 || v["defense"] != float64(7+1) {
		t.Fatalf("règles complètes : manquent %v, DEF %v", m, v["defense"])
	}
	hache := v["attaques"].([]any)[0].(map[string]any)
	if hache["dm_total"] != "1d8+4" || hache["dm_detail"] != "1d8 + FOR (+3) + 1" || hache["bonus"] != float64(2+3+1) {
		t.Fatalf("hache : %v", hache)
	}
	if _, v := b.local("GET", "/api/regles", nil); len(v["personnage_manque"].([]any)) != 0 {
		t.Fatalf("GET /api/regles, complètes : %v", v["personnage_manque"])
	}

	// en combat : les DM entiers, pas d'attaque magique
	c, v = b.local("POST", "/api/combats", map[string]any{"nom": "Essai"})
	if c != 201 {
		t.Fatalf("combat : %d %v", c, v)
	}
	id := v["combat"].(map[string]any)["id"]
	c, v = b.local("POST", fmt.Sprintf("/api/combats/%v/actions", id), map[string]any{"type": "ajouter", "kind": "pj", "ref_id": pj})
	odile := cbts(v)["Odile"]
	if c != 200 || odile == nil {
		t.Fatalf("ajout : %d %v", c, v)
	}
	atks, _ := odile["attaques"].([]any)
	if len(atks) != 1 || atks[0].(map[string]any)["dm"] != "1d8+4" {
		t.Fatalf("attaques en combat : %v", atks)
	}
}
