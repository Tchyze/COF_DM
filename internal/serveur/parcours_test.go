package serveur

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/comptes"
)

// bibliothequeEssai : un pack avec des profils, peuples et voies inventés.
var bibliothequeEssai = packEssai(`{"parcours":{` + typesEssai + `,"elements":[
	{"type":"metier","ref":"essai-passeur","nom":"Passeur"},{"type":"metier","nom":"Veilleur"},
	{"type":"gens","nom":"Gens des marais","modificateurs":{"sag":1}},{"type":"gens","nom":"Gens des cols"},
	{"type":"voie","ref":"essai-gue","nom":"Voie du gué","rangs":[{"nom":"Pas sûr"}]},{"type":"voie","nom":"Voie de la lanterne"},
	{"type":"voie","nom":"Voie cachée","description":"VOIE-MAISON-SECRETE"}]}}`)

// elements : les éléments d'une réponse de GET /api/pack/parcours, d'un type donné.
func elements(v map[string]any, typ string) []map[string]any {
	var out []map[string]any
	l, _ := v["elements"].([]any)
	for _, x := range l {
		if e := x.(map[string]any); e["type"] == typ {
			out = append(out, e)
		}
	}
	return out
}

// Import avec une étiquette, export sans les identifiants de l'univers, réimport sans doublon.
func TestPackImportExport(t *testing.T) {
	b := nouveau(t)
	if c, _ := b.local("GET", "/api/pack/export", nil); c != 404 {
		t.Fatalf("export sans pack : %d", c)
	}
	if c, v := b.local("POST", "/api/pack/import?etiquette=verrouillee", bibliothequeEssai); c != 422 {
		t.Fatalf("étiquette inconnue : %d %v", c, v)
	}
	if c, v := b.local("POST", "/api/pack/import", `{"format":"cof-dm-regles"}`); c != 422 {
		t.Fatalf("ancien format : %d %v", c, v)
	}
	c, v := b.local("POST", "/api/pack/import?etiquette=maison", bibliothequeEssai)
	if c != 200 || v["total"].(map[string]any)["voie"] != float64(3) {
		t.Fatalf("import : %d %v", c, v)
	}
	_, v = b.local("GET", "/api/pack/parcours?type=voie", nil)
	if len(elements(v, "voie")) != 3 || len(v["elements"].([]any)) != 3 {
		t.Fatalf("voies : %v", v)
	}
	for _, voie := range elements(v, "voie") {
		if voie["etiquette"] != "maison" || voie["id"] == nil {
			t.Fatalf("voie rangée : %v", voie)
		}
	}
	code, x := b.local("GET", "/api/pack/export", nil)
	corps, _ := json.Marshal(x)
	if code != 200 || x["format"] != "cof-dm-pack" || strings.Contains(string(corps), `"id"`) {
		t.Fatalf("export : %d %s", code, corps)
	}
	if c, v := b.local("POST", "/api/pack/import", string(corps)); c != 200 || v["bilan"].(map[string]any)["nouveaux"] != float64(0) {
		t.Fatalf("réimport de l'export : %d %v", c, v)
	}
	if c, _ := b.local("DELETE", "/api/pack", nil); c != 200 {
		t.Fatalf("retrait : %d", c)
	}
	if _, v := b.local("GET", "/api/pack", nil); v["pack"] != nil {
		t.Fatalf("après retrait : %v", v)
	}
	if c, v := b.local("POST", "/api/pack/parcours", map[string]any{"type": "voie", "nom": "Orpheline"}); c != 422 {
		t.Fatalf("élément sans pack : %d %v", c, v)
	}
}

// Changer de système (une autre clé) se confirme quand l'univers s'en sert.
func TestPackChangementDeSysteme(t *testing.T) {
	b := nouveau(t)
	poserPack(t, b)
	if c, v := b.local("POST", "/api/bestiaire", map[string]any{"nom": "Gluon", "pv": 3}); c != 201 {
		t.Fatalf("monstre : %d %v", c, v)
	}
	autre := `{"format":"cof-dm-pack","version":1,"cle":"autre","titre":"Autre"}`
	if c, v := b.local("POST", "/api/pack/import", autre); c != 409 || v["confirmer"] != true {
		t.Fatalf("sans confirmation : %d %v", c, v)
	}
	if _, v := b.local("GET", "/api/pack", nil); v["pack"].(map[string]any)["cle"] != "essai" {
		t.Fatalf("le refus a changé le pack : %v", v)
	}
	if c, v := b.local("POST", "/api/pack/import?confirmer=1", autre); c != 200 || v["cle"] != "autre" {
		t.Fatalf("confirmé : %d %v", c, v)
	}
}

// Le joueur ne lit de la bibliothèque que les voies de la feuille de son PJ, son profil et son
// peuple : à la maison par la page des joueurs, sur un serveur par son compte.
func TestParcoursJoueurs(t *testing.T) {
	prepare := func(b *banc, ecrire func(methode, url string, corps any) (int, map[string]any), pj float64) {
		t.Helper()
		if c, v := ecrire("POST", "/api/pack/import", json.RawMessage(bibliothequeEssai)); c != 200 {
			t.Fatalf("import : %d %v", c, v)
		}
		if c, v := ecrire("PATCH", fmt.Sprintf("/api/entites/%v", pj), map[string]any{"data": map[string]any{"profil": "Passeur", "peuple": "Gens des marais"}}); c != 200 {
			t.Fatalf("profil du PJ : %d %v", c, v)
		}
		voies := []any{map[string]any{"nom": "Voie du gué", "ref": "essai-gue", "rang": 1, "capacites": []any{"Pas sûr"}},
			map[string]any{"nom": "voie de la LANTERNE", "rang": 0}}
		if c, v := ecrire("PUT", fmt.Sprintf("/api/entites/%v/feuille", pj), map[string]any{"ressources": vie(10), "voies": voies}); c != 200 {
			t.Fatalf("feuille : %d %v", c, v)
		}
	}
	verifier := func(qui string, code int, corps string) {
		t.Helper()
		if code != 200 || !strings.Contains(corps, "Voie du gué") || !strings.Contains(corps, "Voie de la lanterne") ||
			strings.Contains(corps, "VOIE-MAISON-SECRETE") || !strings.Contains(corps, "Passeur") || strings.Contains(corps, "Veilleur") ||
			!strings.Contains(corps, "Gens des marais") || strings.Contains(corps, "Gens des cols") {
			t.Fatalf("%s : %d %s", qui, code, corps)
		}
	}

	t.Run("maison", func(t *testing.T) {
		b, _ := bancReseau(t)
		aldric := b.fiche("pj", "Aldric", map[string]any{"statut": "actif"})
		prepare(b, b.local, aldric)
		if c, v := b.local("POST", "/api/acces/joueurs", map[string]any{"active": true}); c != 200 {
			t.Fatalf("ouverture : %d %v", c, v)
		}
		c, corps := b.joueurLibre("GET", fmt.Sprintf("/api/pack/parcours?pj=%v", aldric), nil, false)
		verifier("page des joueurs", c, corps)
		if c, corps := b.joueurLibre("GET", "/api/pack/parcours", nil, false); c != 200 || strings.Contains(corps, "Voie") {
			t.Fatalf("sans PJ : %d %s", c, corps)
		}
		lieu := b.fiche("lieu", "Le Gué", nil)
		if c, _ := b.joueurLibre("GET", fmt.Sprintf("/api/pack/parcours?pj=%v", lieu), nil, false); c != 404 {
			t.Fatalf("une fiche qui n'est pas un PJ : %d", c)
		}
		// le MJ lit tout
		if _, v := b.local("GET", "/api/pack/parcours", nil); len(elements(v, "voie")) != 3 {
			t.Fatalf("bibliothèque du MJ : %v", v)
		}
	})

	t.Run("serveur", func(t *testing.T) {
		b, reg := bancServeur(t)
		mj := b.connecter("meneur")
		ecrire := func(methode, url string, corps any) (int, map[string]any) {
			c, v, _ := b.proxy(methode, url, corps, mj)
			return c, v
		}
		creer := func(nom string) float64 {
			_, v := ecrire("POST", "/api/entites", map[string]any{"type": "pj", "nom": nom})
			id := v["id"].(float64)
			ecrire("POST", fmt.Sprintf("/api/entites/%v/partage", id), map[string]any{"partage": true})
			return id
		}
		lea, tom := creer("Léandre"), creer("Tomas")
		prepare(b, ecrire, lea)
		reg.Creer("joueuse", "mot-de-passe-esueuoj", false)
		reg.Modifier("joueuse", func(c *comptes.Compte) error {
			c.Admis = append(c.Admis, b.s.store.ID())
			c.Roles[b.s.store.ID()] = comptes.Joueur
			c.Persos[b.s.store.ID()] = int64(lea)
			return nil
		})
		joueuse := b.connecter("joueuse")
		c, v, _ := b.proxy("GET", fmt.Sprintf("/api/pack/parcours?pj=%v", lea), nil, joueuse)
		corps, _ := json.Marshal(v)
		verifier("compte joueur", c, string(corps))
		if c, _, _ := b.proxy("GET", fmt.Sprintf("/api/pack/parcours?pj=%v", tom), nil, joueuse); c != 404 {
			t.Fatalf("le PJ d'un autre : %d", c)
		}
		if c, v, _ := b.proxy("GET", "/api/pack/parcours", nil, joueuse); c != 200 || len(v["elements"].([]any)) != 0 {
			t.Fatalf("sans PJ : %d %v", c, v)
		}
	})
}

// L'éditeur : créer, refuser un doublon, renommer (suivi par les feuilles et les profils),
// prévenir des « divers » qui compteraient deux fois, retirer (les feuilles gardent leur copie).
func TestParcoursEditeur(t *testing.T) {
	b := nouveau(t)
	poserPack(t, b)
	if c, v := b.local("POST", "/api/pack/parcours", map[string]any{"type": "monstre", "nom": "X"}); c != 422 {
		t.Fatalf("type inconnu : %d %v", c, v)
	}
	c, v := b.local("POST", "/api/pack/parcours", map[string]any{"type": "voie", "nom": "Voie du gué", "rangs": []any{
		map[string]any{"nom": "Pas sûr", "bonus": []any{map[string]any{"cible": "v.defense", "valeur": "1"}}},
		map[string]any{"nom": "Trait d'eau", "action": map[string]any{"genre": "sort", "cout": map[string]any{"pm": 1}}}}})
	if c != 201 {
		t.Fatalf("création : %d %v", c, v)
	}
	voie := v["element"].(map[string]any)
	id := voie["id"]
	if voie["etiquette"] != "maison" || len(voie["rangs"].([]any)) != 2 {
		t.Fatalf("voie créée : %v", voie)
	}
	if c, v := b.local("POST", "/api/pack/parcours", map[string]any{"type": "voie", "nom": "voie du GUÉ"}); c != 422 || !strings.Contains(v["detail"].(string), "existe déjà") {
		t.Fatalf("doublon : %d %v", c, v)
	}
	if c, v := b.local("POST", "/api/pack/parcours", map[string]any{"type": "voie", "nom": " "}); c != 422 || v["detail"] == "" {
		t.Fatalf("sans nom : %d %v", c, v)
	}
	b.local("POST", "/api/pack/parcours", map[string]any{"type": "metier", "nom": "Passeur", "liens": []any{"voie:Voie du gué"}})
	pj := b.fiche("pj", "Aldric", map[string]any{"profil": "Passeur"})
	if c, v := b.local("PUT", fmt.Sprintf("/api/entites/%v/feuille", pj), map[string]any{"ressources": vie(10), "divers": map[string]any{"defense": 2},
		"voies": []any{map[string]any{"nom": "Voie du gué", "rang": 1, "capacites": []any{"Pas sûr"}}}}); c != 200 {
		t.Fatalf("feuille : %d %v", c, v)
	}
	url := fmt.Sprintf("/api/pack/parcours/%v", id)
	if c, v := b.local("GET", url, nil); c != 200 || len(v["utilisee_par"].([]any)) != 1 {
		t.Fatalf("lecture : %d %v", c, v)
	}
	voie["nom"] = "Voie du grand gué"
	c, v = b.local("PUT", url, voie)
	if c != 200 {
		t.Fatalf("modification : %d %v", c, v)
	}
	if a := v["avertissements"].([]any); len(a) != 1 || a[0].(map[string]any)["champ"] != "DEF, divers" {
		t.Fatalf("avertissements : %v", a)
	}
	_, f := b.local("GET", fmt.Sprintf("/api/entites/%v/feuille", pj), nil)
	if f["voies"].([]any)[0].(map[string]any)["nom"] != "Voie du grand gué" {
		t.Fatalf("feuille après renommage : %v", f["voies"])
	}
	_, ref := b.local("GET", "/api/pack/parcours?type=metier", nil)
	p := elements(ref, "metier")[0]
	if p["liens"].([]any)[0] != "voie:Voie du grand gué" {
		t.Fatalf("profil après renommage : %v", p)
	}
	_, v = b.local("GET", fmt.Sprintf("/api/pack/parcours/%v", p["id"]), nil)
	if len(v["utilisee_par"].([]any)) != 1 {
		t.Fatalf("profil utilisé par : %v", v)
	}
	if c, _ := b.local("DELETE", url, nil); c != 200 {
		t.Fatalf("retrait : %d", c)
	}
	if c, _ := b.local("GET", url, nil); c != 404 {
		t.Fatalf("voie retirée encore lue : %d", c)
	}
	_, f = b.local("GET", fmt.Sprintf("/api/entites/%v/feuille", pj), nil)
	if v := f["voies"].([]any)[0].(map[string]any); v["nom"] != "Voie du grand gué" || v["capacites"].([]any)[0] != "Pas sûr" {
		t.Fatalf("la feuille garde sa copie : %v", v)
	}
}

// L'éditeur suit les rôles : le MJ écrit, l'auditeur lit, le joueur n'y a pas accès.
func TestParcoursRoles(t *testing.T) {
	b, reg := bancServeur(t)
	reg.Creer("joueuse", "mot-de-passe-esueuoj", false)
	reg.Modifier("joueuse", func(c *comptes.Compte) error {
		c.Admis = append(c.Admis, b.s.store.ID())
		c.Roles[b.s.store.ID()] = comptes.Joueur
		return nil
	})
	mj, audit, joueuse := b.connecter("meneur"), b.connecter("audit"), b.connecter("joueuse")
	if c, v, _ := b.proxy("POST", "/api/pack/import", json.RawMessage(packEssai()), mj); c != 200 {
		t.Fatalf("pack : %d %v", c, v)
	}
	c, v, _ := b.proxy("POST", "/api/pack/parcours", map[string]any{"type": "gens", "nom": "Gens du gué"}, mj)
	if c != 201 {
		t.Fatalf("création par le MJ : %d %v", c, v)
	}
	url := fmt.Sprintf("/api/pack/parcours/%v", v["element"].(map[string]any)["id"])
	for nom, qui := range map[string]func(*http.Request){"audit": audit, "joueuse": joueuse} {
		for _, x := range [][2]string{{"POST", "/api/pack/parcours"}, {"PUT", url}, {"DELETE", url}, {"POST", "/api/pack/import"}, {"DELETE", "/api/pack"}} {
			if c, _, _ := b.proxy(x[0], x[1], map[string]any{"type": "gens", "nom": "Autre"}, qui); c != 403 {
				t.Fatalf("%s %s par %s : %d", x[0], x[1], nom, c)
			}
		}
	}
	if c, _, _ := b.proxy("GET", url, nil, audit); c != 200 {
		t.Fatalf("lecture par l'auditeur : %d", c)
	}
	if c, _, _ := b.proxy("GET", url, nil, joueuse); c != 403 {
		t.Fatalf("lecture par le joueur : %d", c)
	}
}

// Une voie liée à la bibliothèque ajoute ses bonus à la feuille, jusqu'au rang atteint ; une voie
// libre n'en donne pas. Le combat prend les totaux.
func TestParcoursEffetsFeuille(t *testing.T) {
	b := nouveau(t)
	poserPack(t, b)
	c, v := b.local("POST", "/api/pack/parcours", map[string]any{"type": "voie", "nom": "Voie du gué", "rangs": []any{
		map[string]any{"nom": "Pas sûr", "bonus": []any{map[string]any{"cible": "v.defense", "valeur": "1 * rang"}}},
		map[string]any{"nom": "Endurant", "bonus": []any{map[string]any{"cible": "ressource.pv.max", "valeur": "5"}}},
		map[string]any{"nom": "Hors d'atteinte", "bonus": []any{map[string]any{"cible": "v.defense", "valeur": "10"}}}}})
	if c != 201 {
		t.Fatalf("voie : %d %v", c, v)
	}
	pj := b.fiche("pj", "Aldric", map[string]any{"niveau": 2})
	url := fmt.Sprintf("/api/entites/%v/feuille", pj)
	sans := func(rang int, nom string) map[string]any {
		// une voie liée peut arriver sans ses capacités : les règles en complètent les rangs
		poserPack(t, b)
		_, f := b.local("PUT", url, map[string]any{"ressources": vie(10, 14), "voies": []any{map[string]any{"nom": nom, "rang": rang, "capacites": []any{}}}})
		return f
	}
	f := sans(2, "Voie libre")
	if f["effets"] != nil || res(f, "pv", "actuel") != float64(10) {
		t.Fatalf("voie libre : %v %v", f["effets"], res(f, "pv", "actuel"))
	}
	f = sans(2, "voie du GUÉ") // liée par son nom : rangs 1 et 2, pas le 3
	e := f["effets"].(map[string]any)
	if e["bonus"].(map[string]any)["v.defense"] != float64(2) || e["bonus"].(map[string]any)["ressource.pv.max"] != float64(5) || res(f, "pv", "actuel") != float64(14) || res(f, "pv", "max") != float64(10) {
		t.Fatalf("voie liée : %v, PV %v/%v", e, res(f, "pv", "actuel"), res(f, "pv", "max"))
	}
	if base := e["base"].(map[string]any)["v.defense"].(float64); val(f, "v.defense") != base+2 {
		t.Fatalf("DEF : %v, base %v", val(f, "v.defense"), base)
	}
	// rangée sans les effets, relue avec
	raw, _, _ := b.s.store.LireFeuille(int64(pj))
	if strings.Contains(string(raw), "effets") {
		t.Fatalf("effets rangés : %s", raw)
	}
	if _, f = b.local("GET", url, nil); f["effets"] == nil {
		t.Fatal("effets absents à la lecture")
	}
	fc, err := b.s.ficheCombat("pj", int64(pj))
	if err != nil || fc.Pv != 15 || *fc.PvActuel != 14 {
		t.Fatalf("fiche de combat : %+v %v", fc, err)
	}
}

// En combat, un PJ arrive avec ses capacités de la bibliothèque : une attaque de capacité compte
// une utilisation ; une capacité sans jet se valide (PM, soin, dégâts, état) ; les utilisations
// « par jour » vont sur la feuille et repartent avec un nouveau jour.
func TestCapacitesEnCombat(t *testing.T) {
	b := nouveau(t)
	poserPack(t, b, `{"combat":{"etats":[{"cle":"embrume","nom":"Embrumé"}]}}`)
	if c, v := b.local("POST", "/api/pack/parcours", map[string]any{"type": "voie", "nom": "Voie du gué", "rangs": []any{
		map[string]any{"nom": "Trait d'eau", "action": map[string]any{"genre": "sort", "cout": map[string]any{"pm": 1}, "attaque": "magie", "degats": "1d6"}, "utilisations": map[string]any{"fois": 2, "par": "combat"}},
		map[string]any{"nom": "Halte", "action": map[string]any{"genre": "soin", "soin": "3"}, "utilisations": map[string]any{"fois": 1, "par": "jour"}},
		map[string]any{"nom": "Brume", "action": map[string]any{"genre": "etat", "cout": map[string]any{"pm": 2}, "etat": "embrume"}}}}); c != 201 {
		t.Fatalf("voie : %d %v", c, v)
	}
	pj := b.fiche("pj", "Aldric", map[string]any{"statut": "actif"})
	feuille := fmt.Sprintf("/api/entites/%v/feuille", pj)
	b.local("PUT", feuille, map[string]any{"ressources": map[string]any{"pv": jauge(10, 5), "pm": jauge(5, 5)}, "voies": []any{map[string]any{"nom": "Voie du gué", "rang": 3, "capacites": []any{"Trait d'eau", "Halte", "Brume"}}}})
	c, v := b.local("POST", "/api/combats", map[string]any{"nom": "Au gué", "pj": []any{pj}})
	if c != 201 {
		t.Fatalf("combat : %d %v", c, v)
	}
	u := fmt.Sprintf("/api/combats/%v/actions", v["combat"].(map[string]any)["id"])
	_, v = b.local("POST", u, map[string]any{"type": "ajouter", "fiche": map[string]any{"nom": "Gobelin", "pv": 30, "valeurs": map[string]any{"v.defense": 5}}, "camp": "ennemi"})
	l := cbts(v)
	aldric, gob := l["Aldric"]["id"], l["Gobelin"]["id"]
	if a := l["Aldric"]["actives"].([]any); len(a) != 3 || a[0].(map[string]any)["cle"] != "voie du gue#1" {
		t.Fatalf("capacités actives : %v", a)
	}
	attaque := map[string]any{"type": "attaque", "att": aldric, "cible": gob, "attaque": -1, "mode": "manuel", "nat": 15, "dm": "1", "act": "G", "cout": map[string]any{"pm": 1}, "capacite": "voie du gue#1"}
	for i := range 2 {
		if c, v := b.local("POST", u, attaque); c != 200 {
			t.Fatalf("attaque de capacité n° %d : %d %v", i+1, c, v)
		}
	}
	if c, v := b.local("POST", u, attaque); c != 422 || !strings.Contains(fmt.Sprint(v["detail"]), "plus d'utilisation") {
		t.Fatalf("troisième attaque : %d %v", c, v)
	}
	// soin sur soi : 3 PV, une fois par jour, compté sur la feuille
	c, v = b.local("POST", u, map[string]any{"type": "capacite", "id": aldric, "cible": aldric, "capacite": "voie du gue#2", "soin": "3"})
	if pv := cbts(v)["Aldric"]["pv"]; c != 200 || pv != float64(8) {
		t.Fatalf("soin : %d %v %v", c, pv, v)
	}
	_, f := b.local("GET", feuille, nil)
	if us := f["utilisations"].(map[string]any)["voie du gue#2"].(map[string]any); us["n"] != float64(1) || us["par"] != "jour" || res(f, "pv", "actuel") != float64(8) {
		t.Fatalf("utilisation reportée : %v, PV %v", f["utilisations"], res(f, "pv", "actuel"))
	}
	if c, _ := b.local("POST", u, map[string]any{"type": "capacite", "id": aldric, "cible": aldric, "capacite": "voie du gue#2", "soin": "3"}); c != 422 {
		t.Fatalf("second soin du jour : %d", c)
	}
	// annuler rend l'utilisation, sur la feuille aussi
	b.local("POST", u, map[string]any{"type": "annuler"})
	if _, f = b.local("GET", feuille, nil); f["utilisations"] != nil {
		t.Fatalf("après annulation : %v", f["utilisations"])
	}
	b.local("POST", u, map[string]any{"type": "capacite", "id": aldric, "cible": aldric, "capacite": "voie du gue#2", "soin": "3"})
	// état, PM dépensés ; PM manquants et formule refusée : rien n'est dépensé
	_, v = b.local("POST", u, map[string]any{"type": "capacite", "id": aldric, "cible": gob, "capacite": "voie du gue#3", "cout": map[string]any{"pm": 2}, "etat": "Embrumé", "duree": 2})
	if l := cbts(v); l["Gobelin"]["etats"].(map[string]any)["Embrumé"] == nil || res(l["Aldric"], "pm", "actuel") != float64(1) {
		t.Fatalf("état : %v, PM %v", l["Gobelin"]["etats"], res(l["Aldric"], "pm", "actuel"))
	}
	if c, _ := b.local("POST", u, map[string]any{"type": "capacite", "id": aldric, "cible": gob, "capacite": "voie du gue#3", "cout": map[string]any{"pm": 2}, "etat": "Embrumé"}); c != 422 {
		t.Fatalf("PM manquants : %d", c)
	}
	if c, _ := b.local("POST", u, map[string]any{"type": "capacite", "id": aldric, "cible": gob, "capacite": "voie du gue#3", "dm": "beaucoup"}); c != 422 {
		t.Fatalf("formule refusée : %d", c)
	}
	// un nouveau jour : « Halte » redevient utilisable
	if c, v := b.local("POST", "/api/feuilles/nouveau-jour", map[string]any{}); c != 200 || v["feuilles"] != float64(1) {
		t.Fatalf("nouveau jour : %d %v", c, v)
	}
	if _, f = b.local("GET", feuille, nil); f["utilisations"] != nil {
		t.Fatalf("après un nouveau jour : %v", f["utilisations"])
	}
	// le combat en cours l'a appris : l'action suivante, ni une annulation, ne le défont
	b.local("POST", u, map[string]any{"type": "attaque", "att": aldric, "cible": gob, "attaque": -1, "mode": "manuel", "nat": 15, "dm": "1", "act": "G"})
	if _, f = b.local("GET", feuille, nil); f["utilisations"] != nil {
		t.Fatalf("nouveau jour défait par l'action suivante : %v", f["utilisations"])
	}
	b.local("POST", u, map[string]any{"type": "annuler"})
	b.local("POST", u, map[string]any{"type": "annuler"})
	if _, f = b.local("GET", feuille, nil); f["utilisations"] != nil {
		t.Fatalf("nouveau jour défait par une annulation : %v", f["utilisations"])
	}
	if c, v := b.local("POST", u, map[string]any{"type": "capacite", "id": aldric, "cible": aldric, "capacite": "voie du gue#2", "soin": "3"}); c != 200 {
		t.Fatalf("« Halte » après un nouveau jour : %d %v", c, v)
	}
}

// Feuille déverrouillée : le joueur monte de rang dans ses voies et écrit une voie libre ; ajouter
// une voie de la bibliothèque (même en tapant son nom) reste au MJ.
func TestVoiesAjouteesParLeJoueur(t *testing.T) {
	b, _ := bancReseau(t)
	b.local("POST", "/api/pack/import", bibliothequeEssai)
	pj := b.fiche("pj", "Aldric", map[string]any{"statut": "actif"})
	url := fmt.Sprintf("/api/entites/%v/feuille", pj)
	cinq := []any{"I", "II", "III", "IV", "V"} // comme l'écran envoie une voie liée : tous ses rangs
	gue := map[string]any{"nom": "Voie du gué", "ref": "essai-gue", "rang": 1, "capacites": cinq}
	b.local("PUT", url, map[string]any{"ressources": vie(10), "voies": []any{gue}})
	b.local("POST", "/api/acces/joueurs", map[string]any{"active": true})
	b.local("PUT", "/api/joueurs/edition", map[string]any{"active": true})
	ecrire := func(voies ...any) (int, string) {
		return b.joueurLibre("PUT", url, map[string]any{"ressources": vie(10), "voies": voies}, true)
	}
	gue["rang"] = 2
	libre := map[string]any{"nom": "Voie des haies", "rang": 1, "capacites": []any{"Saut"}}
	if c, corps := ecrire(gue, libre); c != 200 {
		t.Fatalf("rang monté et voie libre : %d %s", c, corps)
	}
	lanterne := map[string]any{"nom": "voie de la LANTERNE", "rang": 0, "capacites": cinq}
	if c, corps := ecrire(gue, libre, lanterne); c != 403 || !strings.Contains(corps, "Voie de la lanterne") {
		t.Fatalf("voie de la bibliothèque ajoutée par le joueur : %d %s", c, corps)
	}
	// le MJ, lui, l'ajoute
	if c, _ := b.local("PUT", url, map[string]any{"ressources": vie(10), "voies": []any{gue, libre, lanterne}}); c != 200 {
		t.Fatalf("voie ajoutée par le MJ : %d", c)
	}
	lanterne["rang"] = 1
	if c, corps := ecrire(gue, libre, lanterne); c != 200 {
		t.Fatalf("rang monté dans la voie ajoutée par le MJ : %d %s", c, corps)
	}
}

// Retirer le pack se confirme comme un changement de système.
func TestPackRetraitConfirme(t *testing.T) {
	for nom, occuper := range map[string]func(b *banc){
		"feuille": func(b *banc) {
			pj := b.fiche("pj", "Aldric", nil)
			if c, v := b.local("PUT", fmt.Sprintf("/api/entites/%v/feuille", pj), map[string]any{"ressources": vie(7)}); c != 200 {
				t.Fatalf("feuille : %d %v", c, v)
			}
		},
		"monstre": func(b *banc) {
			if c, v := b.local("POST", "/api/bestiaire", map[string]any{"nom": "Gluon", "pv": 3}); c != 201 {
				t.Fatalf("monstre : %d %v", c, v)
			}
		},
		"combat en cours": func(b *banc) {
			if c, v := b.local("POST", "/api/combats", map[string]any{"nom": "Au gué"}); c != 201 {
				t.Fatalf("combat : %d %v", c, v)
			}
		},
	} {
		b := nouveau(t)
		poserPack(t, b)
		occuper(b)
		if c, v := b.local("DELETE", "/api/pack", nil); c != 409 || v["confirmer"] != true || v["detail"] == "" {
			t.Fatalf("%s, sans confirmation : %d %v", nom, c, v)
		}
		if _, v := b.local("GET", "/api/pack", nil); v["pack"] == nil {
			t.Fatalf("%s : le refus a retiré le pack", nom)
		}
		if c, v := b.local("DELETE", "/api/pack?confirmer=1", nil); c != 200 {
			t.Fatalf("%s, confirmé : %d %v", nom, c, v)
		}
		if _, v := b.local("GET", "/api/pack", nil); v["pack"] != nil {
			t.Fatalf("%s : pack gardé : %v", nom, v)
		}
	}
}

// GET /api/pack d'un joueur (page à la maison, compte sur un serveur) : de quoi tenir sa feuille,
// jamais les créatures, le combat, les rencontres, les listes ni un champ réservé au MJ.
func TestPackReduitDesJoueurs(t *testing.T) {
	complet := packEssai(`{"listes":{"peuples_pnj":["SECRET-SPECTRE"]},
		"champs":[{"cle":"carac_magie","nom":"Magie","genre":"carac"},{"cle":"gain_pm","nom":"SECRET-CHAMP","genre":"nombre","mj":true}],
		"parcours":{` + typesEssai + `,"elements":[{"type":"voie","nom":"SECRET-VOIE"}]},
		"combat":{"etats":[{"cle":"secret","nom":"SECRET-ETAT"}]},
		"creatures":{"tailles":[{"cle":"t","nom":"SECRET-TAILLE"}],"modeles":[{"cle":"m","taille":"t"}]}}`)
	verifier := func(qui string, code int, corps string) {
		t.Helper()
		if code != 200 || strings.Contains(corps, "SECRET") || !strings.Contains(corps, `"caracteristiques"`) {
			t.Fatalf("%s : %d %s", qui, code, corps)
		}
		for _, cle := range []string{`"creatures"`, `"rencontre"`, `"listes"`, `"jets"`} {
			if strings.Contains(corps, cle) {
				t.Fatalf("%s : %s montré : %s", qui, cle, corps)
			}
		}
	}

	b, _ := bancReseau(t)
	if c, v := b.local("POST", "/api/pack/import", complet); c != 200 {
		t.Fatalf("import : %d %v", c, v)
	}
	b.local("POST", "/api/acces/joueurs", map[string]any{"active": true})
	c, corps := b.joueurLibre("GET", "/api/pack", nil, false)
	verifier("page des joueurs", c, corps)
	if c, _ := b.joueurLibre("POST", "/api/pack/import", map[string]any{}, true); c != 401 && c != 403 {
		t.Fatalf("import par la page des joueurs : %d", c)
	}

	s, reg := bancServeur(t)
	mj := s.connecter("meneur")
	if c, v, _ := s.proxy("POST", "/api/pack/import", json.RawMessage(complet), mj); c != 200 {
		t.Fatalf("import : %d %v", c, v)
	}
	reg.Creer("joueuse", "mot-de-passe-esueuoj", false)
	reg.Modifier("joueuse", func(c *comptes.Compte) error {
		c.Admis = append(c.Admis, s.s.store.ID())
		c.Roles[s.s.store.ID()] = comptes.Joueur
		return nil
	})
	code, v, _ := s.proxy("GET", "/api/pack", nil, s.connecter("joueuse"))
	j, _ := json.Marshal(v)
	verifier("compte joueur", code, string(j))
}
