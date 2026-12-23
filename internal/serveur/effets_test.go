package serveur

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/comptes"
)

// Règles d'essai des effets, inventées : deux repos, dont un qui vaut un nouveau jour.
var reglesEffets = packEssai(`{"derivees":[{"cle":"defense","nom":"DEF","formule":"10 + mod.dex","divers":true},{"cle":"initiative","nom":"Init","formule":"carac.dex","divers":true},
  {"cle":"att_contact","nom":"Contact","formule":"niveau + mod.for","divers":true},{"cle":"att_distance","nom":"Distance","formule":"niveau + mod.dex","divers":true},
  {"cle":"att_magie","nom":"Magie","si":"champ.carac_magie != ''","formule":"niveau + mod_de(champ.carac_magie)","divers":true}],
 "repos":[{"cle":"halte","nom":"Halte"},{"cle":"nuit","nom":"Nuit","nouveau_jour":true}]}`, groupeAttaques)

// feuilleEffets : un PJ avec sa feuille (PV 15, dont 8 restants ; une épée et un arc).
func feuilleEffets(t *testing.T, b *banc) (float64, string) {
	t.Helper()
	b.local("POST", "/api/pack/import", reglesEffets)
	pj := b.fiche("pj", "Aldric", map[string]any{"statut": "actif", "niveau": 2})
	u := fmt.Sprintf("/api/entites/%v/feuille", pj)
	if c, v := b.local("PUT", u, map[string]any{"ressources": map[string]any{"pv": jauge(15, 8), "pm": jauge(4, 4)},
		"carac":    map[string]any{"for": 12, "dex": 10, "con": 10, "int": 10, "sag": 10, "cha": 10},
		"attaques": []any{map[string]any{"nom": "Épée", "type": "contact", "dm": "1d8"}, map[string]any{"nom": "Arc", "type": "distance", "dm": "1d6"}}}); c != 200 {
		t.Fatalf("feuille : %d %v", c, v)
	}
	return pj, u
}

func effetsDe(v map[string]any) []map[string]any {
	var out []map[string]any
	l, _ := v["effets_actifs"].([]any)
	for _, x := range l {
		out = append(out, x.(map[string]any))
	}
	return out
}

func attaque(v map[string]any, nom string) map[string]any {
	for _, x := range v["attaques"].([]any) {
		if a := x.(map[string]any); a["nom"] == nom {
			return a
		}
	}
	return nil
}

// Le MJ pose un effet à la main et l'arrête ; le repos et le Nouveau jour retirent ceux qui y
// prennent fin, PV et PM plafonnés au nouveau maximum ; tout passe au journal.
func TestEffetsActifs(t *testing.T) {
	b := nouveau(t)
	pj, u := feuilleEffets(t, b)
	poser := func(corps map[string]any) (int, map[string]any) {
		return b.local("POST", fmt.Sprintf("/api/feuilles/%v/effets", pj), corps)
	}
	c, v := poser(map[string]any{"origine": "Potion de renfort", "effet": map[string]any{"bonus": []any{map[string]any{"cible": "carac.for", "valeur": 4}}, "duree": map[string]any{"genre": "repos", "repos": "halte"}}})
	if c != 200 || len(effetsDe(v)) != 1 || val(v, "mod.for") != float64(3) || v["carac"].(map[string]any)["for"] != float64(12) {
		t.Fatalf("effet posé : %d %v", c, v)
	}
	if d := v["effets"].(map[string]any)["detail"].([]any)[0].(map[string]any); d["actif"] != float64(1) || d["effet"] != "Potion de renfort" {
		t.Fatalf("détail de l'effet : %v", d)
	}
	// une arme à choisir
	arme := map[string]any{"origine": "Lame d'aube", "effet": map[string]any{"bonus": []any{map[string]any{"cible": "arme.degats", "valeur": 1}}, "duree": map[string]any{"genre": "combat"}}}
	if c, _ := poser(arme); c != 422 {
		t.Fatalf("arme non choisie : %d", c)
	}
	arme["arme"] = map[string]any{"nom": "Lance"}
	if c, _ := poser(arme); c != 422 {
		t.Fatalf("arme absente de la feuille : %d", c)
	}
	arme["arme"] = map[string]any{"nom": "Épée"}
	if c, v = poser(arme); c != 200 || attaque(v, "Épée")["dm_total"] != "1d8+1" || attaque(v, "Arc")["dm_total"] != "1d6" {
		t.Fatalf("arme bénie : %d %v", c, v["attaques"])
	}
	// effet immédiat seul, ou rien : refusé ici
	if c, _ := poser(map[string]any{"origine": "Soin", "effet": map[string]any{"immediat": []any{map[string]any{"cible": "pv", "formule": "3"}}}}); c != 422 {
		t.Fatalf("effet seulement immédiat : %d", c)
	}
	// rang hors bornes, ou bonus figé hors des bornes que la feuille relit : refusés, la feuille
	// reste lisible
	fort := map[string]any{"origine": "Écorce", "effet": map[string]any{"bonus": []any{map[string]any{"cible": "v.defense", "valeur": 20, "par_rang": true}}, "duree": map[string]any{"genre": "main"}}}
	for _, rang := range []int{21, -1, 5} {
		fort["rang"] = rang
		if c, _ := poser(fort); c != 422 {
			t.Fatalf("rang %d : %d", rang, c)
		}
	}
	if c, _ := b.local("GET", u, nil); c != 200 {
		t.Fatalf("feuille illisible : %d", c)
	}
	// PV max +5 jusqu'au Nouveau jour, PV à 18 : le Nouveau jour les plafonne à 15
	poser(map[string]any{"origine": "Vigueur", "effet": map[string]any{"bonus": []any{map[string]any{"cible": "ressource.pv.max", "valeur": 5}}, "duree": map[string]any{"genre": "jour"}}})
	_, v = b.local("GET", u, nil)
	v["ressources"].(map[string]any)["pv"].(map[string]any)["actuel"] = 18
	v["effets_actifs"] = []any{} // la feuille reçue ne touche pas aux effets actifs
	if c, v = b.local("PUT", u, v); c != 200 || res(v, "pv", "actuel") != float64(18) || len(effetsDe(v)) != 3 {
		t.Fatalf("feuille reçue sans effets : %d %v", c, v)
	}
	if c, v := b.local("POST", "/api/feuilles/nouveau-jour", map[string]any{"pj": []any{pj}}); c != 200 || v["feuilles"] != float64(1) {
		t.Fatalf("nouveau jour : %d %v", c, v)
	}
	_, v = b.local("GET", u, nil)
	if len(effetsDe(v)) != 2 || res(v, "pv", "actuel") != float64(15) {
		t.Fatalf("après le nouveau jour : %v %v", res(v, "pv", "actuel"), v["effets_actifs"])
	}
	// un repos : celui de l'effet le retire, un autre non
	v["evenement"] = "repos:nuit"
	if c, v = b.local("PUT", u, v); c != 200 || len(effetsDe(v)) != 2 {
		t.Fatalf("autre repos : %d %v", c, v["effets_actifs"])
	}
	v["evenement"] = "repos:halte"
	if c, v = b.local("PUT", u, v); c != 200 || len(effetsDe(v)) != 1 || val(v, "mod.for") != float64(1) {
		t.Fatalf("halte : %d %v", c, v["effets_actifs"])
	}
	// le MJ arrête le dernier
	n := effetsDe(v)[0]["id"]
	if c, v = b.local("POST", fmt.Sprintf("/api/feuilles/%v/effets/%v/arreter", pj, n), map[string]any{}); c != 200 || len(effetsDe(v)) != 0 || attaque(v, "Épée")["dm_total"] != "1d8" {
		t.Fatalf("arrêté : %d %v", c, v)
	}
	if c, _ := b.local("POST", fmt.Sprintf("/api/feuilles/%v/effets/%v/arreter", pj, n), map[string]any{}); c != 404 {
		t.Fatalf("arrêté deux fois : %d", c)
	}
	_, j := b.local("GET", "/api/journal", nil)
	for _, attendu := range []string{"effet posé", "Potion de renfort : For +4, jusqu'au repos « Halte »", "effets terminés", "Vigueur (PV max +5)", "effet arrêté"} {
		if !strings.Contains(j["_liste"].(string), attendu) {
			t.Fatalf("journal sans %q : %s", attendu, j["_liste"])
		}
	}
}

// Un joueur ne pose ni n'arrête aucun effet, et sa feuille ne les change pas ; il voit ceux de son
// PJ, mais rien de réservé au MJ sur l'objet qui les donne.
func TestEffetsActifsJoueurs(t *testing.T) {
	b, _ := bancReseau(t)
	pj, u := feuilleEffets(t, b)
	b.fiche("objet", "Fiole d'ambre", map[string]any{"detenteur": pj, "secrets": "MARQUEUR-SECRET-FIOLE",
		"equipement": map[string]any{"utilisation": map[string]any{"conso": "charges", "charges": map[string]any{"restantes": 2, "max": 3},
			"effet": map[string]any{"immediat": []any{map[string]any{"cible": "pv", "formule": "1d4"}}}}}})
	b.local("POST", fmt.Sprintf("/api/feuilles/%v/effets", pj), map[string]any{"origine": "Égide de saule", "effet": map[string]any{"bonus": []any{map[string]any{"cible": "v.defense", "valeur": 2}}, "duree": map[string]any{"genre": "main"}}})
	b.local("POST", "/api/acces/joueurs", map[string]any{"active": true})
	b.local("PUT", "/api/joueurs/edition", map[string]any{"active": true})
	if c, _ := b.joueurLibre("POST", fmt.Sprintf("/api/feuilles/%v/effets", pj), map[string]any{"origine": "Triche", "effet": map[string]any{"bonus": []any{map[string]any{"cible": "carac.for", "valeur": 9}}, "duree": map[string]any{"genre": "main"}}}, true); c == 200 {
		t.Fatal("effet posé par la page des joueurs")
	}
	if c, _ := b.joueurLibre("POST", fmt.Sprintf("/api/feuilles/%v/effets/1/arreter", pj), map[string]any{}, true); c == 200 {
		t.Fatal("effet arrêté par la page des joueurs")
	}
	c, corps := b.joueurLibre("GET", u, nil, true)
	if c != 200 || !strings.Contains(corps, "Égide de saule") || !strings.Contains(corps, `"restantes":2`) || strings.Contains(corps, "MARQUEUR-SECRET") {
		t.Fatalf("feuille du joueur : %d %s", c, corps)
	}
	for _, faux := range []any{[]any{}, []any{map[string]any{"id": 1, "origine": "Triche", "bonus": []any{map[string]any{"cible": "carac.for", "valeur": 9}}, "duree": map[string]any{"genre": "main"}}}} {
		c, corps = b.joueurLibre("PUT", u, map[string]any{"ressources": vie(15), "EFFETS_ACTIFS": faux, "effets_actifs": faux}, true)
		if c != 200 || strings.Contains(corps, "Triche") || !strings.Contains(corps, "Égide de saule") {
			t.Fatalf("effets changés par la feuille du joueur : %d %s", c, corps)
		}
	}
	// son repos ou son Nouveau jour met fin aux effets bénéfiques, jamais à un malus ni à un
	// effet mixte, qui restent au MJ
	poserMJ := func(origine, genre string, bonus ...map[string]any) {
		l := make([]any, len(bonus))
		for i, x := range bonus {
			l[i] = x
		}
		if c, v := b.local("POST", fmt.Sprintf("/api/feuilles/%v/effets", pj), map[string]any{"origine": origine, "effet": map[string]any{"bonus": l, "duree": map[string]any{"genre": genre}}}); c != 200 {
			t.Fatalf("%s : %d %v", origine, c, v)
		}
	}
	bonus := func(cible string, valeur int) map[string]any { return map[string]any{"cible": cible, "valeur": valeur} }
	poserMJ("Brume de cendre", "jour", bonus("v.defense", -3))
	poserMJ("Sève claire", "jour", bonus("v.defense", 1))
	poserMJ("Rage froide", "jour", bonus("carac.for", 2), bonus("v.defense", -2))
	poserMJ("Givre lent", "repos", bonus("v.initiative", -2))
	poserMJ("Souffle vif", "repos", bonus("v.initiative", 2))
	c, corps = b.joueurLibre("PUT", u, map[string]any{"ressources": vie(15), "evenement": "jour"}, true)
	if c != 200 || strings.Contains(corps, "Sève claire") || !strings.Contains(corps, "Brume de cendre") || !strings.Contains(corps, "Rage froide") || !strings.Contains(corps, "Souffle vif") {
		t.Fatalf("Nouveau jour du joueur : %d %s", c, corps)
	}
	c, corps = b.joueurLibre("PUT", u, map[string]any{"ressources": vie(15), "evenement": "repos:halte"}, true)
	if c != 200 || strings.Contains(corps, "Souffle vif") || !strings.Contains(corps, "Givre lent") || !strings.Contains(corps, "Brume de cendre") || !strings.Contains(corps, "Rage froide") {
		t.Fatalf("repos du joueur : %d %s", c, corps)
	}
	// le Nouveau jour du MJ, lui, met fin aux malus
	if c, corps = b.joueurLibre("GET", u, nil, true); c != 200 {
		t.Fatal(c)
	}
	b.local("POST", "/api/feuilles/nouveau-jour", map[string]any{"pj": []any{pj}})
	_, v := b.local("GET", u, nil)
	if txt := toJSON(v); strings.Contains(txt, "Brume de cendre") || strings.Contains(txt, "Rage froide") || !strings.Contains(txt, "Givre lent") {
		t.Fatalf("Nouveau jour du MJ : %s", txt)
	}
	// le joueur ne change pas l'utilisation d'un objet de sa feuille
	_, v = b.local("GET", u, nil)
	inv := v["inventaire"].([]any)
	inv[0].(map[string]any)["utilisation"] = map[string]any{"conso": "illimite"}
	if c, corps = b.joueurLibre("PUT", u, map[string]any{"ressources": vie(15), "inventaire": inv}, true); c != 200 || !strings.Contains(corps, `"restantes":2`) || strings.Contains(corps, "illimite") {
		t.Fatalf("utilisation changée par le joueur : %d %s", c, corps)
	}
	// ni une ligne qu'il ajoute
	inv = append(inv, map[string]any{"nom": "Pierre", "utilisation": map[string]any{"conso": "illimite", "effet": map[string]any{"immediat": []any{map[string]any{"cible": "pv", "formule": "9"}}}}})
	if c, corps = b.joueurLibre("PUT", u, map[string]any{"ressources": vie(15), "inventaire": inv}, true); c != 200 || strings.Contains(corps, "illimite") {
		t.Fatalf("utilisation ajoutée par le joueur : %d %s", c, corps)
	}
}

// Compte joueur d'un serveur : mêmes refus.
func TestEffetsActifsCompteJoueur(t *testing.T) {
	b, reg := bancServeur(t)
	mj := b.connecter("meneur")
	c, v, _ := b.proxy("POST", "/api/entites", map[string]any{"type": "pj", "nom": "Aldric", "data": map[string]any{}}, mj)
	if c != 201 {
		t.Fatalf("PJ : %d %v", c, v)
	}
	b.proxy("POST", "/api/pack/import", json.RawMessage(reglesEffets), mj)
	pj := v["id"].(float64)
	b.proxy("PUT", fmt.Sprintf("/api/entites/%v/feuille", pj), map[string]any{"ressources": vie(10)}, mj)
	b.proxy("POST", fmt.Sprintf("/api/entites/%v/partage", pj), map[string]any{"partage": true}, mj)
	effet := map[string]any{"origine": "Égide de saule", "effet": map[string]any{"bonus": []any{map[string]any{"cible": "v.defense", "valeur": 2}}, "duree": map[string]any{"genre": "jour"}}}
	if c, v, _ := b.proxy("POST", fmt.Sprintf("/api/feuilles/%v/effets", pj), effet, mj); c != 200 {
		t.Fatalf("effet posé par le MJ : %d %v", c, v)
	}
	if _, err := reg.Creer("joueuse", "mot-de-passe-esueuoj", false); err != nil {
		t.Fatal(err)
	}
	reg.Modifier("joueuse", func(c *comptes.Compte) error {
		c.Admis = append(c.Admis, b.s.store.ID())
		c.Roles[b.s.store.ID()] = comptes.Joueur
		c.Persos[b.s.store.ID()] = int64(pj)
		return nil
	})
	joueuse := b.connecter("joueuse")
	b.proxy("PUT", "/api/joueurs/edition", map[string]any{"active": true}, mj)
	if c, _, _ := b.proxy("POST", fmt.Sprintf("/api/feuilles/%v/effets", pj), effet, joueuse); c != 403 {
		t.Fatalf("effet posé par le compte joueur : %d", c)
	}
	if c, _, _ := b.proxy("POST", fmt.Sprintf("/api/feuilles/%v/effets/1/arreter", pj), map[string]any{}, joueuse); c != 403 {
		t.Fatalf("effet arrêté par le compte joueur : %d", c)
	}
	c, v, _ = b.proxy("PUT", fmt.Sprintf("/api/entites/%v/feuille", pj), map[string]any{"ressources": vie(10), "effets_actifs": []any{}}, joueuse)
	if c != 200 || !strings.Contains(toJSON(v), "Égide de saule") {
		t.Fatalf("effets retirés par le compte joueur : %d %v", c, v)
	}
	// son Nouveau jour : l'effet bénéfique prend fin, le malus et l'effet mixte restent
	for _, x := range []map[string]any{
		{"origine": "Brume de cendre", "effet": map[string]any{"bonus": []any{map[string]any{"cible": "v.defense", "valeur": -3}}, "duree": map[string]any{"genre": "jour"}}},
		{"origine": "Rage froide", "effet": map[string]any{"bonus": []any{map[string]any{"cible": "carac.for", "valeur": 2}, map[string]any{"cible": "v.defense", "valeur": -2}}, "duree": map[string]any{"genre": "jour"}}},
	} {
		if c, v, _ := b.proxy("POST", fmt.Sprintf("/api/feuilles/%v/effets", pj), x, mj); c != 200 {
			t.Fatalf("%v : %d %v", x["origine"], c, v)
		}
	}
	c, v, _ = b.proxy("PUT", fmt.Sprintf("/api/entites/%v/feuille", pj), map[string]any{"ressources": vie(10), "evenement": "jour"}, joueuse)
	if txt := toJSON(v); c != 200 || strings.Contains(txt, "Égide de saule") || !strings.Contains(txt, "Brume de cendre") || !strings.Contains(txt, "Rage froide") {
		t.Fatalf("Nouveau jour du compte joueur : %d %s", c, txt)
	}
}

// Feuilles coupées : les routes des effets répondent 404, sans rien casser d'autre.
func TestEffetsActifsCoupes(t *testing.T) {
	b := nouveau(t)
	pj, _ := feuilleEffets(t, b)
	if c, v := b.local("PUT", "/api/fonctionnalites", map[string]any{"feuilles": false}); c != 200 {
		t.Fatalf("coupure : %d %v", c, v)
	}
	if c, _ := b.local("POST", fmt.Sprintf("/api/feuilles/%v/effets", pj), map[string]any{"origine": "X", "effet": map[string]any{"bonus": []any{map[string]any{"cible": "v.defense", "valeur": 1}}, "duree": map[string]any{"genre": "main"}}}); c != 404 {
		t.Fatalf("poser, feuilles coupées : %d", c)
	}
	if c, _ := b.local("POST", fmt.Sprintf("/api/feuilles/%v/effets/1/arreter", pj), map[string]any{}); c != 404 {
		t.Fatalf("arrêter, feuilles coupées : %d", c)
	}
	if c, _ := b.local("GET", fmt.Sprintf("/api/entites/%v", pj), nil); c != 200 {
		t.Fatalf("la fiche du PJ, feuilles coupées : %d", c)
	}
}
