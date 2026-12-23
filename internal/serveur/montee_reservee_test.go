package serveur

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/comptes"
)

// Un pack dont le coût des rangs, ou le niveau qu'ils demandent, dépend d'un champ réservé au MJ : le
// joueur reçoit exactement la même chose quelle que soit la valeur du champ, refus compris.
func TestMonteeReserveeSansFuite(t *testing.T) {
	const secret, clair = "champ.penumbra", "niveau"
	regles := func(cout, permis string) string {
		return packEssai(fmt.Sprintf(`{"champs":[{"cle":"penumbra","nom":"Penumbra","genre":"nombre","mj":true},{"cle":"carac_magie","nom":"Magie","genre":"carac"}],
			"parcours":{"types":[{"cle":"voie","nom":"Voie","rang_max":5,"plusieurs":true}],"elements":[]},
			"progression":{"niveau_max":20,"points":3,"report":true,"cout_rang":"%s > 5 ? 2 : 1","rang_permis":"rang <= 3 && rang <= %s + 1"}}`, cout, permis))
	}
	voir := func(valeur int, cout, permis string) (montee map[string]any, feuille, refus, niveaux, essais string) {
		b, reg := bancServeur(t)
		mj := b.connecter("meneur")
		if c, v, _ := b.proxy("POST", "/api/pack/import", json.RawMessage(regles(cout, permis)), mj); c != 200 {
			t.Fatalf("pack : %d %v", c, v)
		}
		_, v, _ := b.proxy("POST", "/api/entites", map[string]any{"type": "pj", "nom": "Aldric", "data": map[string]any{"niveau": 2}}, mj)
		id := strconv.Itoa(int(v["id"].(float64)))
		b.proxy("POST", "/api/entites/"+id+"/partage", map[string]any{"partage": true}, mj)
		reg.Creer("joueuse", mdpEssai("joueuse"), false)
		reg.Modifier("joueuse", func(c *comptes.Compte) error {
			u := b.s.store.ID()
			c.Admis, c.Roles[u], c.Persos[u] = append(c.Admis, u), comptes.Joueur, int64(v["id"].(float64))
			return nil
		})
		j := b.connecter("joueuse")
		u := "/api/entites/" + id + "/feuille"
		if c, v, _ := b.proxy("PUT", u, map[string]any{"ressources": vie(8), "champs": map[string]any{"penumbra": valeur},
			"voies": []any{map[string]any{"nom": "Voie du gué", "origine": "voie", "rang": 0}}}, mj); c != 200 {
			t.Fatalf("feuille : %d %v", c, v)
		}
		b.proxy("POST", "/api/feuilles/"+id+"/niveau/accorder", map[string]any{"accorde": true}, mj)
		_, f, _ := b.proxy("GET", u, nil, j)
		montee = f["montee_prevue"].(map[string]any)
		delete(f, "modifie")
		monter := func(rang int) (int, map[string]any) {
			c, v, _ := b.proxy("POST", "/api/joueur/pj/"+id+"/niveau", map[string]any{"vie": 3, "rangs": []any{map[string]any{"voie": 0, "rang": rang}}}, j)
			return c, v
		}
		for _, rang := range []int{5, 4} {
			c, v := monter(rang)
			refus += fmt.Sprint(c, v["detail"], "\n")
		}
		// un envoi voué à l'échec ne dit pas si le rang serait passé
		for _, rang := range []int{1, 4, 5} {
			r := []any{map[string]any{"voie": 0, "rang": rang}}
			for _, x := range []map[string]any{
				{"vie": 3, "rangs": r, "modifie": 1},
				{"vie": -1, "rangs": r},
				{"vie": 3, "rangs": append(r, map[string]any{"voie": 9, "rang": 1})},
			} {
				c, v, _ := b.proxy("POST", "/api/joueur/pj/"+id+"/niveau", x, j)
				if c == 200 {
					t.Fatalf("montée acceptée : %v", x)
				}
				essais += fmt.Sprint(c, v["detail"], "\n")
			}
		}
		c, v := monter(1)
		if c != 200 {
			t.Fatalf("montée permise : %d %v", c, v)
		}
		// le reste de la montée ne change pas avec le champ, sauf l'heure
		for _, m := range []map[string]any{v["montee"].(map[string]any), v["niveaux"].([]any)[0].(map[string]any)} {
			delete(m, "quand")
		}
		x, _ := json.Marshal([]any{v["montee"], v["niveaux"], v["points_capacite"]})
		return montee, toJSON(f), refus, string(x), essais
	}
	for _, x := range []struct{ nom, cout, permis string }{{"coût", secret, clair}, {"permission", clair, secret}, {"les deux", secret, secret}} {
		m, f1, r1, n1, e1 := voir(3, x.cout, x.permis)
		_, f2, r2, n2, e2 := voir(9, x.cout, x.permis)
		if f1 != f2 || r1 != r2 || n1 != n2 {
			t.Errorf("%s : le joueur voit la valeur réservée\n%s\n%s\n%s%s%s\n%s", x.nom, f1, f2, r1, r2, n1, n2)
		}
		if e1 != e2 {
			t.Errorf("%s : un essai refusé dit la valeur réservée\n%s\n%s", x.nom, e1, e2)
		}
		if strings.Contains(r1, "niveau") && strings.Contains(r1, "rang") || !strings.Contains(r1, "voyez avec le MJ") {
			t.Errorf("%s : refus %s", x.nom, r1)
		}
		rang := m["rangs"].([]any)[0].([]any)[3].(map[string]any)
		if _, vu := rang["cout"]; vu != (x.cout == clair) {
			t.Errorf("%s : coût montré=%v", x.nom, vu)
		}
		if _, vu := rang["permis"]; vu != (x.permis == clair) || (rang["niveau"] != nil && !vu) {
			t.Errorf("%s : permission %v", x.nom, rang)
		}
	}
	// sans rien de réservé, le joueur garde le coût, la permission et le motif du refus
	m, _, r, n, _ := voir(3, clair, clair)
	rang := m["rangs"].([]any)[0].([]any)[3].(map[string]any)
	if rang["cout"] != 1.0 || rang["permis"] != false || !strings.Contains(r, "rang 4 n'est pas permis") || !strings.Contains(n, `"points":1`) {
		t.Fatalf("pack sans réserve : %v %s %s", rang, r, n)
	}
}

// Sans pack, un choix refusé rend un message, au joueur comme au MJ.
func TestMonteeLibreRefuseeAuJoueur(t *testing.T) {
	b, reg := bancServeur(t)
	mj := b.connecter("meneur")
	_, v, _ := b.proxy("POST", "/api/entites", map[string]any{"type": "pj", "nom": "Aldric", "data": map[string]any{"niveau": 2}}, mj)
	id := strconv.Itoa(int(v["id"].(float64)))
	b.proxy("POST", "/api/entites/"+id+"/partage", map[string]any{"partage": true}, mj)
	reg.Creer("joueuse", mdpEssai("joueuse"), false)
	reg.Modifier("joueuse", func(c *comptes.Compte) error {
		u := b.s.store.ID()
		c.Admis, c.Roles[u], c.Persos[u] = append(c.Admis, u), comptes.Joueur, int64(v["id"].(float64))
		return nil
	})
	b.proxy("PUT", "/api/entites/"+id+"/feuille", map[string]any{"notes": "x"}, mj)
	if c, v, _ := b.proxy("POST", "/api/feuilles/"+id+"/niveau/accorder", map[string]any{"accorde": true}, mj); c != 200 {
		t.Fatalf("accord : %d %v", c, v)
	}
	c, v, _ := b.proxy("POST", "/api/joueur/pj/"+id+"/niveau", map[string]any{"vie": 3, "rangs": []any{map[string]any{"voie": 9, "rang": 1}}}, b.connecter("joueuse"))
	if c != 422 || v["detail"] == nil {
		t.Fatalf("voie inconnue sans pack : %d %v", c, v)
	}
}
