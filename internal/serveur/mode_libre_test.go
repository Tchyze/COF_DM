package serveur

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/modele"
)

// Le système choisi à la création d'un univers : mode libre, pack, ou rien de dit.
func TestSystemeALaCreation(t *testing.T) {
	// les défauts d'un vrai univers neuf (main_test.go active tout)
	for i := range modele.Fonctionnalites {
		if f := &modele.Fonctionnalites[i]; f.Cle == "des" || f.Cle == "feuilles" {
			f.Defaut = false
			defer func() { f.Defaut = true }()
		}
	}
	b := nouvelleAppli(t, t.TempDir())
	creer := func(attendu int, corps map[string]any) map[string]any {
		t.Helper()
		c, v := b.local("POST", "/api/univers/nouveau", corps)
		if c != attendu {
			t.Fatalf("création %v : %d %v", corps["nom"], c, v)
		}
		return v
	}
	actives := func() map[string]any {
		_, v := b.local("GET", "/api/schema", nil)
		return v["fonctionnalites"].(map[string]any)
	}
	lePack := func() any { _, v := b.local("GET", "/api/pack", nil); return v["pack"] }

	creer(200, map[string]any{"nom": "Libre", "libre": true})
	if f := actives(); f["des"] != true || f["feuilles"] != false || lePack() != nil {
		t.Fatalf("mode libre : %v, pack %v", f, lePack())
	}
	creer(200, map[string]any{"nom": "Chiffré", "pack": json.RawMessage(packEssai())})
	if f := actives(); f["feuilles"] != true || lePack() == nil {
		t.Fatalf("avec un pack : %v", f)
	}
	creer(200, map[string]any{"nom": "Nu"})
	if f := actives(); f["des"] != false || f["feuilles"] != false {
		t.Fatalf("rien de dit : %v", f)
	}

	// un pack refusé ne laisse ni fichier ni changement d'univers
	v := creer(422, map[string]any{"nom": "Raté", "pack": map[string]any{"format": "cof-dm-pack", "version": 1, "cle": "x", "titre": "X", "derivees": []any{map[string]any{"cle": "a", "nom": "A", "formule": "nul"}}}})
	if d := v["detail"].(string); !strings.Contains(d, "derivees.0.formule") || b.courant()["nom"] != "Nu" {
		t.Fatalf("pack refusé : %v, univers %v", v, b.courant()["nom"])
	}
	// valide seul, mais que l'univers refuserait à l'import (une classe dont un rang donne un bonus)
	classe := `{"format":"cof-dm-pack","version":1,"cle":"x","titre":"X","derivees":[{"cle":"a","nom":"A","formule":"1"}],
		"parcours":{"types":[{"cle":"classe","nom":"Classe","champ_pj":"metier"}],
		"elements":[{"type":"classe","nom":"Veilleur","rangs":[{"nom":"Guet","bonus":[{"cible":"v.a","valeur":"1"}]}]}]}}`
	creer(422, map[string]any{"nom": "Raté", "pack": json.RawMessage(classe)})
	if b.courant()["nom"] != "Nu" {
		t.Fatalf("un pack refusé a changé d'univers : %v", b.courant()["nom"])
	}
	creer(200, map[string]any{"nom": "Raté", "libre": true})
	creer(422, map[string]any{"nom": "Double", "libre": true, "pack": json.RawMessage(packEssai())})
}

// Un univers en mode libre se joue : fiches, feuille de textes, niveau, dés, combat minimal.
func TestModeLibre(t *testing.T) {
	b := nouvelleAppli(t, t.TempDir())
	ok := func(attendu int, m, u string, corps any) map[string]any {
		t.Helper()
		c, v := b.local(m, u, corps)
		if c != attendu {
			t.Fatalf("%s %s : %d %v", m, u, c, v)
		}
		return v
	}
	ok(200, "POST", "/api/univers/nouveau", map[string]any{"nom": "Libre", "libre": true})
	ok(200, "PUT", "/api/fonctionnalites", map[string]any{"feuilles": true})
	id := ok(201, "POST", "/api/entites", map[string]any{"type": "pj", "nom": "Aldric", "data": map[string]any{"statut": "actif", "niveau": 3, "peuple": "Ce que je veux"}})["id"]
	url := fmt.Sprintf("/api/entites/%v/feuille", id)
	f := ok(200, "PUT", url, map[string]any{"langues": "commun", "capacites": "Sait nager.", "notes": "à suivre", "bourse": map[string]any{"po": 4},
		"inventaire": []any{map[string]any{"nom": "Corde", "quantite": 2}}, "voies": []any{map[string]any{"nom": "Marin", "rang": 1, "capacites": []any{"Nœuds"}}}})
	if f["chiffree"] != false || f["langues"] != "commun" || f["niveau"] != 3.0 || f["regles_manquent"] != nil || len(f["inventaire"].([]any)) != 1 {
		t.Fatalf("feuille : %v", f)
	}
	if r := ok(201, "POST", "/api/des", map[string]any{"formule": "2d6+1"}); r["total"].(float64) < 3 {
		t.Fatalf("dés : %v", r)
	}
	c := ok(201, "POST", "/api/combats", map[string]any{"nom": "Rixe", "pj": []any{id}})
	if x, _ := c["combat"].(map[string]any); x["id"] == nil {
		t.Fatalf("combat minimal : %v", c)
	}
	ok(200, "GET", "/api/table", nil)
}
