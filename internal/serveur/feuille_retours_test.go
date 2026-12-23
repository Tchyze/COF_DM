package serveur

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/comptes"
)

// Règles de feuille incomplètes (seulement quand un pack est importé) : la feuille (du MJ comme de la page des joueurs) et GET /api/pack
// disent ce qui manque. DM d'une arme : la caractéristique que les règles ajoutent et le bonus de
// DM, lancés en combat ; sans caractéristique de magie, le combat ne propose pas d'attaque magique.
// Règles inventées pour le test.
func TestFeuilleReglesEtDegats(t *testing.T) {
	b, _ := bancReseau(t)
	camp := b.fiche("campagne", "Les Marches", map[string]any{"statut": "en cours"})
	pj := b.fiche("pj", "Odile", map[string]any{"campagne": camp, "statut": "actif", "niveau": 2})
	url := fmt.Sprintf("/api/entites/%v/feuille", pj)
	// les chiffres envoyés sans pack ne sont pas rangés
	saisie := map[string]any{"ressources": vie(12), "champs": map[string]any{"carac_magie": ""}, "carac": map[string]any{"for": 16, "dex": 12},
		"attaques": []any{map[string]any{"nom": "Hache", "type": "contact", "dm": "1d8", "mod": 1, "bonus_dm": 1},
			map[string]any{"nom": "Flammèche", "type": "magie", "dm": "1d6"}}}
	if c, v := b.local("PUT", url, saisie); c != 200 || toJSON(v["ressources"]) != "{}" || len(v["attaques"].([]any)) != 0 {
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
	// sans aucun pack : saisie libre, pas d'encart
	_, v := b.local("GET", url, nil)
	if _, ok := v["regles_manquent"]; ok {
		t.Fatalf("sans fichier de règles, manquent : %v", v["regles_manquent"])
	}
	if _, v := b.local("GET", "/api/pack", nil); len(v["manque"].([]any)) != 0 {
		t.Fatalf("GET /api/pack sans fichier : %v", v["manque"])
	}
	// un pack sans feuille : elle manque
	if c, v := b.local("POST", "/api/pack/import", map[string]any{"format": "cof-dm-pack", "version": 1, "cle": "essai", "titre": "Essai"}); c != 200 {
		t.Fatalf("import : %d %v", c, v)
	}
	_, v = b.local("GET", url, nil)
	if m := manquent(v); strings.Join(m, ",") != "feuille" {
		t.Fatalf("règles sans partie feuille, manquent : %v", m)
	}
	if _, v := b.local("GET", "/api/pack", nil); len(v["manque"].([]any)) != 1 {
		t.Fatalf("GET /api/pack : %v", v["manque"])
	}
	// … et sur la page des joueurs
	b.local("POST", "/api/acces/joueurs", map[string]any{"active": true})
	c, corps := b.joueurLibre("GET", url, nil, false)
	var vj map[string]any
	_ = json.Unmarshal([]byte(corps), &vj)
	if c != 200 || len(manquent(vj)) != 1 {
		t.Fatalf("page des joueurs : %d %s", c, corps)
	}

	poserPack(t, b, `{"champs":[{"cle":"dv","nom":"Dé","genre":"de","defaut":"d6"},{"cle":"carac_magie","nom":"Magie","genre":"carac","options":["int","sag"]}],
		"derivees":[{"cle":"defense","nom":"DEF","formule":"7 + mod.dex","divers":true},{"cle":"initiative","nom":"Init","formule":"carac.dex","divers":true},
		 {"cle":"att_contact","nom":"Contact","formule":"niveau + mod.for","divers":true},{"cle":"att_distance","nom":"Distance","formule":"niveau + mod.dex","divers":true},
		 {"cle":"att_magie","nom":"Magie","si":"champ.carac_magie != ''","formule":"niveau + mod_de(champ.carac_magie)","divers":true}],
		"attaques":[{"cle":"contact","nom":"Contact","jet":"attaque","bonus":"v.att_contact","contre":"cible.v.defense","degats_plus":"mod.for"},
		 {"cle":"distance","nom":"Distance","jet":"attaque","bonus":"v.att_distance"},{"cle":"magie","nom":"Magie","jet":"attaque","bonus":"v.att_magie"}]}`)
	if c, v := b.local("PUT", url, saisie); c != 200 {
		t.Fatalf("feuille : %d %v", c, v)
	}
	_, v = b.local("GET", url, nil)
	if m := manquent(v); len(m) != 0 || val(v, "v.defense") != float64(7+1) {
		t.Fatalf("règles complètes : manquent %v, DEF %v", m, val(v, "v.defense"))
	}
	hache := v["attaques"].([]any)[0].(map[string]any)
	if hache["dm_total"] != "1d8+4" || hache["dm_detail"] != "1d8 + For (+3) + 1" || hache["bonus"] != float64(2+3+1) {
		t.Fatalf("hache : %v", hache)
	}
	// la feuille est complète, mais deux attaques ne disent pas ce qu'elles visent : pas de combat
	if _, v := b.local("GET", "/api/pack", nil); len(v["manque"].([]any)) != 1 || v["manque"].([]any)[0].(map[string]any)["cle"] != "combat" {
		t.Fatalf("GET /api/pack, complètes : %v", v["manque"])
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
	// une vraie attaque : l'index 0 est la hache, qui lance ses DM entiers
	_, m := b.local("POST", "/api/bestiaire", map[string]any{"nom": "Pantin", "nc": 1, "pv": 30, "valeurs": map[string]any{"v.defense": 5, "v.initiative": 1}})
	c, v = b.local("POST", fmt.Sprintf("/api/combats/%v/actions", id), map[string]any{"type": "ajouter", "kind": "monstre", "ref_id": m["id"], "qte": 1})
	cible := cbts(v)["Pantin"]
	if c != 200 || cible == nil {
		t.Fatalf("pantin : %d %v", c, v)
	}
	c, v = b.local("POST", fmt.Sprintf("/api/combats/%v/actions", id), map[string]any{"type": "attaque", "att": odile["id"], "cible": cible["id"], "attaque": 0, "mode": "manuel", "nat": 15})
	res, _ := v["etat"].(map[string]any)["resultat"].(map[string]any)
	if c != 200 || res["dm_expr"] != "1d8+4" {
		t.Fatalf("attaque : %d %v", c, res)
	}

	// un objet du monde : son arme et son bonus de DM passent dans l'inventaire, puis dans les DM
	objet := b.fiche("objet", "Lance de chêne", map[string]any{"equipement": map[string]any{"emplacement": "deux_mains",
		"arme": map[string]any{"type": "contact", "dm": "1d10", "mod": 1, "bonus_dm": 2}}})
	if c, v := b.local("PUT", url, map[string]any{"ressources": vie(12), "carac": map[string]any{"for": 16},
		"inventaire": []any{map[string]any{"fiche": objet, "nom": "Lance de chêne", "porte": true, "emplacement": "deux_mains"}}}); c != 200 {
		t.Fatalf("lance : %d %v", c, v)
	} else if l := v["attaques"].([]any); len(l) != 1 || l[0].(map[string]any)["dm_total"] != "1d10+5" {
		t.Fatalf("lance : %v", l)
	}
	for _, mauvais := range []any{21, -21, 1.5} {
		c, _ := b.local("POST", "/api/entites", map[string]any{"type": "objet", "nom": fmt.Sprint("Faux ", mauvais), "data": map[string]any{"equipement": map[string]any{
			"arme": map[string]any{"type": "contact", "dm": "1d4", "bonus_dm": mauvais}}}})
		if c != 422 {
			t.Fatalf("bonus de DM %v : %d", mauvais, c)
		}
	}
}

// Sur un serveur, un compte joueur lit aussi ce que le pack ne définit pas pour la
// feuille.
func TestFeuilleReglesCompteJoueur(t *testing.T) {
	b, reg := bancServeur(t)
	mj := b.connecter("meneur")
	c, v, _ := b.proxy("POST", "/api/entites", map[string]any{"type": "pj", "nom": "Léandre"}, mj)
	if c != 201 {
		t.Fatalf("PJ : %d %v", c, v)
	}
	pj := v["id"].(float64)
	url := fmt.Sprintf("/api/entites/%v/feuille", pj)
	b.proxy("POST", fmt.Sprintf("/api/entites/%v/partage", pj), map[string]any{"partage": true}, mj)
	if c, v, _ := b.proxy("POST", "/api/pack/import", map[string]any{"format": "cof-dm-pack", "version": 1, "cle": "essai", "titre": "Essai"}, mj); c != 200 {
		t.Fatalf("import : %d %v", c, v)
	}
	if c, v, _ := b.proxy("PUT", url, map[string]any{"ressources": vie(8)}, mj); c != 200 {
		t.Fatalf("feuille : %d %v", c, v)
	}
	reg.Creer("joueuse", "mot-de-passe-esueuoj", false)
	reg.Modifier("joueuse", func(c *comptes.Compte) error {
		c.Admis = append(c.Admis, b.s.store.ID())
		c.Roles[b.s.store.ID()] = comptes.Joueur
		c.Persos[b.s.store.ID()] = int64(pj)
		return nil
	})
	c, v, _ = b.proxy("GET", url, nil, b.connecter("joueuse"))
	if l, _ := v["regles_manquent"].([]any); c != 200 || len(l) != 1 {
		t.Fatalf("feuille de la joueuse : %d %v", c, v)
	}
}
