package serveur

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// Le pack nomme ou masque le peuple, le profil et le niveau d'un PJ. Masqué, le champ garde sa donnée,
// sert encore aux calculs et ne bloque aucune écriture.
func TestTermesDuPack(t *testing.T) {
	b, _ := bancReseau(t)
	pj := func() (champs map[string]map[string]any, carte string, termes map[string]any) {
		t.Helper()
		_, v := b.local("GET", "/api/schema", nil)
		champs = map[string]map[string]any{}
		for _, x := range v["types"].([]any) {
			if y := x.(map[string]any); y["cle"] == "pj" {
				for _, c := range y["champs"].([]any) {
					champs[c.(map[string]any)["cle"].(string)] = c.(map[string]any)
				}
				l, _ := json.Marshal(y["carte"])
				carte = string(l)
			}
		}
		return champs, carte, v["termes"].(map[string]any)
	}
	if c, carte, tm := pj(); c["profil"]["nom"] != "Profil" || c["niveau"]["masque"] != nil || !strings.Contains(carte, "niveau") || tm["origine"] != "Peuple" {
		t.Fatalf("sans pack : %v %s %v", c["profil"], carte, tm)
	}
	id := b.fiche("pj", "Aldric", map[string]any{"statut": "actif", "niveau": 7, "profil": "Veilleur"})
	pack := `{"format":"cof-dm-pack","version":1,"cle":"essai","titre":"Essai","termes":{"origine":"Lignée","metier":"","niveau":""},
		"ressources":[{"cle":"vie","nom":"Vie","role":"vie","max":"niveau * 2"}],"progression":{"niveau_max":5}}`
	if c, v := b.local("POST", "/api/pack/import", json.RawMessage(pack)); c != 200 {
		t.Fatalf("import : %d %v", c, v)
	}
	c, carte, tm := pj()
	if c["peuple"]["nom"] != "Lignée" || c["profil"]["masque"] != true || c["niveau"]["masque"] != true || carte != `["joueur"]` || tm["origine"] != "Lignée" || tm["niveau"] != "" {
		t.Fatalf("avec pack : %v %s %v", c, carte, tm)
	}
	// un niveau masqué au-delà du maximum ne bloque pas la fiche, et compte encore
	if c, v := b.local("PATCH", fmt.Sprintf("/api/entites/%v", id), map[string]any{"data": map[string]any{"niveau": 7, "peuple": "Sylve"}}); c != 200 {
		t.Fatalf("écriture : %d %v", c, v)
	}
	_, f := b.local("GET", fmt.Sprintf("/api/entites/%v/feuille", id), nil)
	if v := f["valeurs"].(map[string]any); v["ressource.vie.max"] != 14.0 {
		t.Fatalf("valeurs : %v", v)
	}
	_, e := b.local("GET", fmt.Sprintf("/api/entites/%v", id), nil)
	if d := e["data"].(map[string]any); d["profil"] != "Veilleur" || d["niveau"] != 7.0 {
		t.Fatalf("donnée perdue : %v", d)
	}
	if _, v := b.local("GET", "/api/joueur/etat", nil); v["termes"].(map[string]any)["origine"] != "Lignée" {
		t.Fatalf("page des joueurs : %v", v["termes"])
	}
}
