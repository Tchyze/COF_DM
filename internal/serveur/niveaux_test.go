package serveur

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/comptes"
)

// Règles d'essai pour la montée de niveau, inventées : aucune valeur ne vient d'un livre.
var reglesMontee = packEssai(`{"champs":[{"cle":"dv","nom":"Dé de vie","genre":"de"},{"cle":"carac_magie","nom":"Magie","genre":"carac"},{"cle":"gain_pm","nom":"PM par niveau","genre":"nombre"}],
 "parcours":{"types":[{"cle":"voie","nom":"Voie","rang_max":4,"plusieurs":true},{"cle":"metier","nom":"Métier","champ_pj":"metier"},{"cle":"gens","nom":"Gens","champ_pj":"origine"}],
  "elements":[{"type":"metier","nom":"Sourcier","champs":{"gain_pm":2}}]},
 "progression":{"niveau_max":7,"gains":[{"cible":"ressource.pv.max","formule":"de_saisi + mod.con + 1","de":"champ.dv"},{"cible":"ressource.pm.max","formule":"champ.gain_pm"}],
  "points":3,"cout_rang":"origine == 'sang' ? 3 : min(rang, 2)","rang_permis":"niveau >= (rang == 4 ? 6 : 0)","report":true,
  "etapes":[{"cle":"don","nom":"Don rare","niveaux":[6]}]}}`)

func niveauFiche(b *banc, id string) any {
	_, v := b.local("GET", "/api/entites/"+id, nil)
	return v["data"].(map[string]any)["niveau"]
}

// Sans règles, la montée se fait en saisie libre ; l'annulation défait exactement la dernière.
func TestMonteeLibre(t *testing.T) {
	b := nouveau(t)
	poserPack(t, b)
	id := strconv.Itoa(int(b.fiche("pj", "Aldric", map[string]any{"niveau": 2})))
	u, un := "/api/feuilles/"+id+"/niveau", "/api/feuilles/"+id+"/niveau/annuler"
	if c, _ := b.local("POST", u, map[string]any{"vie": 4}); c != 422 {
		t.Fatalf("montée sans feuille : %d", c)
	}
	b.local("PUT", "/api/entites/"+id+"/feuille", map[string]any{"ressources": vie(10, 6),
		"voies": []any{map[string]any{"nom": "Voie du gué", "rang": 1, "capacites": []string{"Pied sûr", "Passeur", "Rive"}}}})
	if c, _ := b.local("POST", u, map[string]any{}); c != 422 {
		t.Fatalf("montée sans PV saisis ni formule : %d", c)
	}
	for nom, rangs := range map[string][]any{
		"voie inconnue":  {map[string]any{"voie": 3, "rang": 2}},
		"rang déjà pris": {map[string]any{"voie": 0, "rang": 1}},
		"voie en double": {map[string]any{"voie": 0, "rang": 2}, map[string]any{"voie": 0, "rang": 3}},
	} {
		if c, _ := b.local("POST", u, map[string]any{"vie": 4, "rangs": rangs}); c != 422 {
			t.Fatalf("%s acceptée : %d", nom, c)
		}
	}
	if niveauFiche(b, id) != float64(2) {
		t.Fatal("une montée refusée a changé le niveau")
	}
	// sans règles, les rangs sont libres : deux d'un coup
	c, v := b.local("POST", u, map[string]any{"vie": 4, "rangs": []any{map[string]any{"voie": 0, "rang": 3}}})
	if c != 200 || v["niveau"] != float64(3) || res(v, "pv", "max") != float64(14) || res(v, "pv", "actuel") != float64(10) || v["voies"].([]any)[0].(map[string]any)["rang"] != float64(3) {
		t.Fatalf("montée libre : %d %v", c, v)
	}
	m := v["montee"].(map[string]any)
	pris := m["rangs"].([]any)[0].(map[string]any)
	if m["niveau"] != float64(3) || gain(m, "pv")["valeur"] != float64(4) || gain(m, "pv")["jet"] != nil || pris["de"] != float64(1) || pris["a"] != float64(3) ||
		toJSON(pris["capacites"]) != `["Passeur","Rive"]` || len(v["niveaux"].([]any)) != 1 {
		t.Fatalf("ligne de l'historique : %v", v)
	}
	if niveauFiche(b, id) != float64(3) {
		t.Fatal("le niveau de la fiche n'a pas suivi")
	}
	// le journal note la montée
	if _, j := b.local("GET", "/api/journal", nil); !strings.Contains(toJSON(j), "montée de niveau") {
		t.Fatalf("journal : %v", j)
	}
	// annuler la dernière
	c, v = b.local("POST", un, map[string]any{})
	if c != 200 || v["niveau"] != float64(2) || res(v, "pv", "max") != float64(10) || res(v, "pv", "actuel") != float64(6) || v["voies"].([]any)[0].(map[string]any)["rang"] != float64(1) || v["niveaux"] != nil {
		t.Fatalf("annulation : %d %v", c, v)
	}
	if niveauFiche(b, id) != float64(2) {
		t.Fatal("le niveau de la fiche n'a pas été rendu")
	}
	if c, _ := b.local("POST", un, map[string]any{}); c != 422 {
		t.Fatalf("annulation sans montée : %d", c)
	}
	// une voie changée à la main depuis la montée : l'annulation est refusée, rien ne bouge
	b.local("POST", u, map[string]any{"vie": 2, "rangs": []any{map[string]any{"voie": 0, "rang": 2}}})
	_, f := b.local("GET", "/api/entites/"+id+"/feuille", nil)
	f["voies"].([]any)[0].(map[string]any)["rang"] = 1
	b.local("PUT", "/api/entites/"+id+"/feuille", f)
	if c, _ := b.local("POST", un, map[string]any{}); c != 422 || niveauFiche(b, id) != float64(3) {
		t.Fatalf("annulation après un changement de voie : %d", c)
	}
	// le niveau changé à la main sur la fiche : de même
	b.local("PATCH", "/api/entites/"+id, map[string]any{"data": map[string]any{"niveau": 5}})
	if c, _ := b.local("POST", un, map[string]any{}); c != 422 {
		t.Fatalf("annulation après un changement de niveau : %d", c)
	}
	// une feuille périmée est refusée
	if c, _ := b.local("POST", u, map[string]any{"vie": 1, "modifie": 1}); c != 409 {
		t.Fatalf("montée sur une feuille périmée : %d", c)
	}
}

// Avec des règles : dés de vie saisis (dans les bornes du dé), points de capacité, coût et niveau
// minimal des rangs (par origine), report des points, PM du profil, étapes en plus, niveau maximum.
func TestMonteeRegles(t *testing.T) {
	b := nouveau(t)
	b.local("POST", "/api/pack/import", reglesMontee)
	id := strconv.Itoa(int(b.fiche("pj", "Bérénice", map[string]any{"niveau": 4, "profil": "sourcier"})))
	u := "/api/feuilles/" + id + "/niveau"
	b.local("PUT", "/api/entites/"+id+"/feuille", map[string]any{"ressources": map[string]any{"pv": jauge(20), "pm": jauge(5, 3)}, "capacites": "Nage",
		"carac": map[string]any{"for": 10, "dex": 10, "con": 14, "int": 10, "sag": 10, "cha": 10},
		"voies": []any{map[string]any{"nom": "Voie du gué", "rang": 0}, map[string]any{"nom": "Voie libre", "rang": 2}, map[string]any{"nom": "Voie du sang", "origine": "sang", "rang": 0}}})
	if c, v := b.local("POST", u, map[string]any{"des": []int{4}}); c != 422 || !strings.Contains(toJSON(v), "Dé de vie") {
		t.Fatalf("montée sans dé de vie : %d %v", c, v)
	}
	_, f := b.local("GET", "/api/entites/"+id+"/feuille", nil)
	if gain(f["montee_prevue"], "pm")["valeur"] != float64(2) {
		t.Fatalf("PM du profil annoncés : %v", f["montee_prevue"])
	}
	f["champs"].(map[string]any)["dv"] = "d9"
	b.local("PUT", "/api/entites/"+id+"/feuille", f)
	con := int(val(f, "mod.con").(float64))
	for nom, corps := range map[string]map[string]any{
		"dé absent":              {},
		"dé trop haut":           {"des": []int{10}},
		"dé nul":                 {"des": []int{0}},
		"trop de points":         {"des": []int{4}, "rangs": []any{map[string]any{"voie": 0, "rang": 2}, map[string]any{"voie": 1, "rang": 3}}}, // 1 + 2 + 2
		"rang au-delà du niveau": {"des": []int{4}, "rangs": []any{map[string]any{"voie": 1, "rang": 4}}},
		"rang au-delà du max":    {"des": []int{4}, "rangs": []any{map[string]any{"voie": 0, "rang": 5}}},
		"origine plus chère":     {"des": []int{4}, "rangs": []any{map[string]any{"voie": 2, "rang": 2}}}, // 3 + 3
	} {
		if c, _ := b.local("POST", u, corps); c != 422 {
			t.Fatalf("%s accepté : %d", nom, c)
		}
	}
	// les PV saisis sont ignorés quand les règles donnent la formule
	c, v := b.local("POST", u, map[string]any{"des": []int{4}, "vie": 99, "rangs": []any{map[string]any{"voie": 0, "rang": 1}}})
	attendu := 4 + con + 1
	if c != 200 || v["niveau"] != float64(5) || res(v, "pv", "max") != float64(20+attendu) || v["points_capacite"] != float64(2) || res(v, "pm", "max") != float64(7) || res(v, "pm", "actuel") != float64(5) {
		t.Fatalf("montée avec les règles : %d %v", c, v)
	}
	m := v["montee"].(map[string]any)
	if gain(m, "pv")["valeur"] != float64(attendu) || !strings.HasPrefix(fmt.Sprint(gain(m, "pv")["jet"]), "d9[4] + ") || m["points"] != float64(1) || gain(m, "pm")["valeur"] != float64(2) || v["jet"] != nil {
		t.Fatalf("ligne de l'historique : %v", m)
	}
	if _, j := b.local("GET", "/api/des", nil); len(j["jets"].([]any)) != 0 {
		t.Fatalf("le dé saisi est annoncé à la table : %v", j)
	}
	// niveau 6 : l'étape en plus est due ; les points gardés s'ajoutent : 2 + 3 = 5, dont 2 + 2 dépensés
	rangs := []any{map[string]any{"voie": 0, "rang": 2}, map[string]any{"voie": 1, "rang": 3}}
	if c, _ := b.local("POST", u, map[string]any{"des": []int{9}, "rangs": rangs}); c != 422 {
		t.Fatalf("étape en plus oubliée : %d", c)
	}
	c, v = b.local("POST", u, map[string]any{"des": []int{9}, "rangs": rangs, "etapes": map[string]any{"don": "Vue perçante"}})
	if c != 200 || v["niveau"] != float64(6) || v["points_capacite"] != float64(1) || v["capacites"] != "Nage\nDon rare (niveau 6) : Vue perçante" {
		t.Fatalf("seconde montée, étape en plus : %d %v", c, v)
	}
	// annuler rend les points gardés, les PM et les capacités d'avant
	if _, v = b.local("POST", u+"/annuler", map[string]any{}); v["points_capacite"] != float64(2) || v["niveau"] != float64(5) || v["capacites"] != "Nage" || res(v, "pm", "max") != float64(7) {
		t.Fatalf("annulation : %v", v)
	}
	if _, v = b.local("POST", u+"/annuler", map[string]any{}); res(v, "pm", "max") != float64(5) || res(v, "pm", "actuel") != float64(3) {
		t.Fatalf("annulation des PM : %v", v)
	}
	// le niveau maximum des règles
	b.local("PATCH", "/api/entites/"+id, map[string]any{"data": map[string]any{"niveau": 7}})
	if c, _ := b.local("POST", u, map[string]any{"des": []int{1}}); c != 422 {
		t.Fatalf("montée au-delà du niveau maximum : %d", c)
	}
	// fonctionnalité « feuilles » coupée : plus de montée
	b.local("PUT", "/api/fonctionnalites", map[string]any{"feuilles": false})
	if c, _ := b.local("POST", u+"/annuler", map[string]any{}); c != 404 {
		t.Fatalf("montée, feuilles coupées : %d", c)
	}
}

// Seul le MJ fait monter un PJ de niveau ; le joueur voit l'historique et ne peut pas le réécrire.
func TestMonteeRoles(t *testing.T) {
	b, reg := bancServeur(t)
	reg.Creer("joueuse", "mot-de-passe-esueuoj", false)
	reg.Modifier("joueuse", func(c *comptes.Compte) error {
		c.Admis = append(c.Admis, b.s.store.ID())
		c.Roles[b.s.store.ID()] = comptes.Joueur
		return nil
	})
	mj, audit, joueuse := b.connecter("meneur"), b.connecter("audit"), b.connecter("joueuse")
	_, v, _ := b.proxy("POST", "/api/entites", map[string]any{"type": "pj", "nom": "Aldric", "data": map[string]any{"niveau": 1}}, mj)
	id := strconv.Itoa(int(v["id"].(float64)))
	b.proxy("PATCH", "/api/joueurs/comptes/joueuse", map[string]any{"pj": v["id"]}, mj)
	b.proxy("POST", "/api/entites/"+id+"/partage", map[string]any{"partage": true}, mj)
	b.proxy("PUT", "/api/joueurs/edition", map[string]any{"active": true}, mj)
	u := "/api/entites/" + id + "/feuille"
	b.proxy("POST", "/api/pack/import", json.RawMessage(packEssai()), mj)
	b.proxy("PUT", u, map[string]any{"ressources": vie(8), "voies": []any{map[string]any{"nom": "Voie du gué", "rang": 0, "capacites": []string{"Pied sûr"}}}}, mj)
	for nom, qui := range map[string]func(*http.Request){"auditeur": audit, "joueur": joueuse} {
		if c, _, _ := b.proxy("POST", "/api/feuilles/"+id+"/niveau", map[string]any{"vie": 3}, qui); c != 403 {
			t.Fatalf("montée par le %s : %d", nom, c)
		}
	}
	if c, _, _ := b.proxy("POST", "/api/feuilles/"+id+"/niveau", map[string]any{"vie": 3, "rangs": []any{map[string]any{"voie": 0, "rang": 1}}}, mj); c != 200 {
		t.Fatalf("montée par le MJ : %d", c)
	}
	c, v, _ := b.proxy("GET", u, nil, joueuse)
	if c != 200 || len(v["niveaux"].([]any)) != 1 {
		t.Fatalf("historique vu par le joueur : %d %v", c, v)
	}
	// le joueur réécrit sa feuille : l'historique et les points restent ceux du MJ
	v["niveaux"], v["points_capacite"] = []any{}, 50
	if c, v, _ = b.proxy("PUT", u, v, joueuse); c != 200 || len(v["niveaux"].([]any)) != 1 || v["points_capacite"] != nil {
		t.Fatalf("historique réécrit par le joueur : %d %v", c, v)
	}
	if _, v, _ = b.proxy("GET", u, nil, mj); gain(v["niveaux"].([]any)[0], "pv")["valeur"] != float64(3) {
		t.Fatalf("historique après l'écriture du joueur : %v", v)
	}
}

// Le MJ accorde un niveau ; le joueur le prend lui-même (PV, rangs), une seule fois, même feuilles
// verrouillées. Il ne peut ni s'accorder un niveau, ni prendre celui d'un autre.
func TestMonteeAccordee(t *testing.T) {
	b, reg := bancServeur(t)
	for _, nom := range []string{"joueuse", "autre"} {
		reg.Creer(nom, mdpEssai(nom), false)
		reg.Modifier(nom, func(c *comptes.Compte) error {
			c.Admis = append(c.Admis, b.s.store.ID())
			c.Roles[b.s.store.ID()] = comptes.Joueur
			return nil
		})
	}
	mj, joueuse, autre := b.connecter("meneur"), b.connecter("joueuse"), b.connecter("autre")
	_, v, _ := b.proxy("POST", "/api/entites", map[string]any{"type": "pj", "nom": "Aldric", "data": map[string]any{"niveau": 2}}, mj)
	id := strconv.Itoa(int(v["id"].(float64)))
	b.proxy("PATCH", "/api/joueurs/comptes/joueuse", map[string]any{"pj": v["id"]}, mj)
	b.proxy("POST", "/api/entites/"+id+"/partage", map[string]any{"partage": true}, mj)
	u, uj := "/api/entites/"+id+"/feuille", "/api/joueur/pj/"+id+"/niveau"
	b.proxy("POST", "/api/pack/import", json.RawMessage(packEssai()), mj)
	b.proxy("PUT", u, map[string]any{"ressources": vie(8), "notes": "SECRET-MJ", "voies": []any{map[string]any{"nom": "Voie du gué", "rang": 1, "capacites": []string{"Pied sûr", "Passeur"}}}}, mj)
	monter := map[string]any{"vie": 3, "rangs": []any{map[string]any{"voie": 0, "rang": 2}}}
	if c, _, _ := b.proxy("POST", uj, monter, joueuse); c != 403 {
		t.Fatalf("montée sans accord du MJ : %d", c)
	}
	if c, _, _ := b.proxy("POST", "/api/feuilles/"+id+"/niveau/accorder", map[string]any{"accorde": true}, joueuse); c != 403 {
		t.Fatalf("niveau accordé par le joueur lui-même : %d", c)
	}
	if c, v, _ := b.proxy("POST", "/api/feuilles/"+id+"/niveau/accorder", map[string]any{"accorde": true}, mj); c != 200 || v["niveau_accorde"] != float64(3) || v["niveau"] != float64(2) {
		t.Fatalf("niveau accordé : %d %v", c, v)
	}
	// le joueur ne peut pas réécrire l'accord par sa feuille
	b.proxy("PUT", "/api/joueurs/edition", map[string]any{"active": true}, mj)
	_, f, _ := b.proxy("GET", u, nil, joueuse)
	if f["niveau_accorde"] != float64(3) {
		t.Fatalf("accord vu par le joueur : %v", f)
	}
	f["niveau_accorde"] = 9
	if _, f, _ = b.proxy("PUT", u, f, joueuse); f["niveau_accorde"] != float64(3) {
		t.Fatalf("accord réécrit par le joueur : %v", f)
	}
	b.proxy("PUT", "/api/joueurs/edition", map[string]any{"active": false}, mj)
	if c, _, _ := b.proxy("POST", uj, monter, autre); c != 404 {
		t.Fatalf("montée prise par un autre joueur : %d", c)
	}
	// feuilles verrouillées : l'accord suffit ; les notes restent au MJ
	c, v, _ := b.proxy("POST", uj, monter, joueuse)
	if c != 200 || v["niveau"] != float64(3) || res(v, "pv", "max") != float64(11) || v["niveau_accorde"] != nil || strings.Contains(toJSON(v), "SECRET-MJ") {
		t.Fatalf("montée par le joueur : %d %v", c, v)
	}
	if c, _, _ := b.proxy("POST", uj, monter, joueuse); c != 403 {
		t.Fatalf("niveau accordé pris deux fois : %d", c)
	}
	// le MJ peut retirer un accord qu'il a donné
	b.proxy("POST", "/api/feuilles/"+id+"/niveau/accorder", map[string]any{"accorde": true}, mj)
	if _, v, _ := b.proxy("POST", "/api/feuilles/"+id+"/niveau/accorder", map[string]any{"accorde": false}, mj); v["niveau_accorde"] != nil {
		t.Fatalf("accord retiré : %v", v)
	}
	if c, _, _ := b.proxy("POST", uj, monter, joueuse); c != 403 {
		t.Fatalf("montée après le retrait de l'accord : %d", c)
	}
}

// À la maison, la page des joueurs ouverte : le joueur prend le niveau accordé, et rien d'autre.
func TestMonteeAccordeeMaison(t *testing.T) {
	b, _ := bancReseau(t)
	poserPack(t, b)
	id := strconv.Itoa(int(b.fiche("pj", "Bérénice", map[string]any{"niveau": 1})))
	b.local("PUT", "/api/entites/"+id+"/feuille", map[string]any{"ressources": vie(6)})
	b.local("POST", "/api/acces/joueurs", map[string]any{"active": true})
	uj := "/api/joueur/pj/" + id + "/niveau"
	if c, _ := b.joueurLibre("POST", uj, map[string]any{"vie": 2}, true); c != 403 {
		t.Fatalf("montée libre sans accord : %d", c)
	}
	if c, _ := b.joueurLibre("POST", "/api/feuilles/"+id+"/niveau/accorder", map[string]any{"accorde": true}, true); c != 401 {
		t.Fatalf("accord depuis la page libre : %d", c)
	}
	b.local("POST", "/api/feuilles/"+id+"/niveau/accorder", map[string]any{"accorde": true})
	if c, corps := b.joueurLibre("POST", uj, map[string]any{"vie": 2}, true); c != 200 || !strings.Contains(corps, `"niveau":2`) {
		t.Fatalf("montée libre : %d %s", c, corps)
	}
}
