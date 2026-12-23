package serveur

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/comptes"
)

// Règles d'essai pour la feuille de personnage, inventées : aucune valeur ne vient d'un livre.
var reglesFeuille = packEssai(`{"caracteristiques":[{"cle":"for","nom":"For","min":2,"max":24,"defaut":10,"mod":"div(valeur - 10, 2)"},
  {"cle":"dex","nom":"Dex","min":2,"max":24,"defaut":10,"mod":"div(valeur - 10, 2)"},
  {"cle":"con","nom":"Con","min":2,"max":24,"defaut":10,"mod":"div(valeur - 10, 2)"},
  {"cle":"int","nom":"Int","min":2,"max":24,"defaut":10,"mod":"div(valeur - 10, 2)"},
  {"cle":"sag","nom":"Sag","min":2,"max":24,"defaut":10,"mod":"div(valeur - 10, 2)"},
  {"cle":"cha","nom":"Cha","min":2,"max":24,"defaut":10,"mod":"div(valeur - 10, 2)"}],
 "ressources":[{"cle":"pv","nom":"PV","role":"vie","max_saisi":true},{"cle":"pm","nom":"PM","max_saisi":true},
  {"cle":"pc","nom":"PC","max_saisi":true,"defaut":2},{"cle":"pr","nom":"PR","max_saisi":true,"defaut":4}],
 "champs":[{"cle":"dv","nom":"Dé","genre":"de","options":["d6","d9"],"defaut":"d9"},{"cle":"carac_magie","nom":"Magie","genre":"carac","options":["sag","cha"],"defaut":"sag"}],
 "derivees":[{"cle":"defense","nom":"DEF","formule":"7 + mod.dex","divers":true},{"cle":"initiative","nom":"Init","formule":"carac.dex","divers":true},
  {"cle":"att_contact","nom":"Contact","formule":"niveau + mod.for","divers":true},{"cle":"att_distance","nom":"Distance","formule":"niveau + mod.dex","divers":true},
  {"cle":"att_magie","nom":"Magie","si":"champ.carac_magie != ''","formule":"niveau + mod_de(champ.carac_magie)","divers":true}],
 "parcours":{"types":[{"cle":"ecole","nom":"École","rang_max":3,"origine":true},{"cle":"sang","nom":"Sang","rang_max":3,"origine":true}]},
 "progression":{"niveau_max":9},
 "repos":[{"cle":"halte","nom":"Halte","cout":{"pr":"1"},"rend":{"pv":"de_lance + niveau"},"de":"champ.dv"}]}`)

func TestFeuille(t *testing.T) {
	b := nouveau(t)
	pj := b.fiche("pj", "Aldric", map[string]any{"niveau": 3})
	pnj := b.fiche("pnj", "Gautier", nil)
	u := "/api/entites/" + strconv.Itoa(int(pj)) + "/feuille"
	if c, _ := b.local("GET", "/api/entites/"+strconv.Itoa(int(pnj))+"/feuille", nil); c != 422 {
		t.Fatalf("feuille d'un PNJ : %d", c)
	}
	// sans règles : une feuille vierge, qui ne calcule rien
	c, v := b.local("GET", u, nil)
	if c != 200 || v["existe"] != false || v["niveau"] != float64(3) || v["chiffree"] != false || toJSON(v["champs"]) != "{}" || toJSON(v["ressources"]) != "{}" {
		t.Fatalf("feuille vierge sans règles : %d %v", c, v)
	}
	// les chiffres ne se saisissent pas ; les textes, voies, inventaire, bourse et notes s'enregistrent
	c, v = b.local("PUT", u, map[string]any{"ressources": vie(30), "champs": map[string]any{"dv": "d20"}, "carac": map[string]any{"for": 99},
		"sexe": "F", "notes": "note libre", "bourse": map[string]any{"po": 4}, "inventaire": []any{map[string]any{"nom": "Corde"}},
		"voies": []any{map[string]any{"nom": "Voie libre", "origine": "ce que je veux", "rang": 2, "capacites": []string{"a", "b"}}}})
	if c != 200 || v["existe"] != true || v["chiffree"] != false || toJSON(v["ressources"]) != "{}" || toJSON(v["champs"]) != "{}" || toJSON(v["carac"]) != "{}" ||
		v["sexe"] != "F" || v["notes"] != "note libre" || v["bourse"].(map[string]any)["po"] != float64(4) || len(v["inventaire"].([]any)) != 1 || len(v["voies"].([]any)) != 1 {
		t.Fatalf("feuille libre sans règles : %d %v", c, v)
	}
	// avec des règles : valeurs de départ (caractéristiques neutres, dans les bornes) et bornes
	b.local("POST", "/api/pack/import", reglesFeuille)
	autre := b.fiche("pj", "Bérénice", map[string]any{"niveau": 2})
	ua := "/api/entites/" + strconv.Itoa(int(autre)) + "/feuille"
	if _, v := b.local("GET", ua, nil); v["chiffree"] != true || v["champs_effectifs"].(map[string]any)["dv"] != "d9" || v["champs_effectifs"].(map[string]any)["carac_magie"] != "sag" ||
		res(v, "pc", "max") != float64(2) || res(v, "pr", "actuel") != float64(4) || v["carac"].(map[string]any)["for"] != float64(10) {
		t.Fatalf("feuille vierge avec règles : %v", v)
	}
	// le niveau, saisi sur la fiche, suit lui aussi les règles
	if c, _ := b.local("POST", "/api/entites", map[string]any{"type": "pj", "nom": "Trop fort", "data": map[string]any{"niveau": 10}}); c != 422 {
		t.Fatalf("PJ créé au-delà du niveau maximum : %d", c)
	}
	if c, _ := b.local("PATCH", "/api/entites/"+strconv.Itoa(int(autre)), map[string]any{"data": map[string]any{"niveau": 10}}); c != 422 {
		t.Fatalf("niveau au-delà du maximum : %d", c)
	}
	if c, _ := b.local("POST", "/api/entites", map[string]any{"type": "pnj", "nom": "Hors règles", "data": map[string]any{}}); c != 201 {
		t.Fatalf("la borne de niveau gêne les autres fiches : %d", c)
	}
	if _, v := b.local("GET", ua, nil); len(v["regles"].(map[string]any)["repos"].([]any)) != 1 {
		t.Fatalf("règles jointes à la feuille : %v", v["regles"])
	}
	// la feuille libre d'avant reste lisible, même hors des nouvelles bornes
	if c, v := b.local("GET", u, nil); c != 200 || v["voies"].([]any)[0].(map[string]any)["origine"] != "ce que je veux" || v["notes"] != "note libre" {
		t.Fatalf("feuille d'avant les règles : %d %v", c, v)
	}
	objet := func(nom, emplacement string, def int) map[string]any {
		return map[string]any{"nom": nom, "porte": true, "emplacement": emplacement, "bonus": []any{map[string]any{"cible": "v.defense", "valeur": def}}}
	}
	bonne := map[string]any{"carac": map[string]any{"for": 16, "dex": 14, "con": 12, "int": 8, "sag": 10, "cha": 11},
		"champs": map[string]any{"dv": "d6", "carac_magie": "cha"}, "inventaire": []any{objet("Cuir", "corps", 2), objet("Rondache", "main_secondaire", 1)},
		"divers":     map[string]any{"defense": 1, "initiative": -1, "att_distance": 1},
		"ressources": map[string]any{"pv": jauge(21, 99), "pc": jauge(2, 9), "pr": jauge(4, 1)}, "notes": "note du MJ",
		"attaques": []any{map[string]any{"nom": "Épée", "type": "contact", "mod": 1, "dm": "1d8+3"}, map[string]any{"nom": "Arc", "type": "distance"}, map[string]any{"nom": "Trait", "type": "magie"}},
		"voies":    []any{map[string]any{"nom": "Voie de la vigie", "origine": "sang", "rang": 2, "capacites": []string{"Œil ouvert"}}}}
	c, v = b.local("PUT", ua, bonne)
	if c != 200 {
		t.Fatalf("feuille valide : %d %v", c, v)
	}
	// valeurs dérivées : modificateurs, initiative, DEF, bonus d'attaque (niveau 2), ressources bornées
	att := v["attaques"].([]any)
	bonus := func(i int) any { return att[i].(map[string]any)["bonus"] }
	if val(v, "mod.for") != float64(3) || val(v, "mod.int") != float64(-1) || val(v, "v.initiative") != float64(13) || val(v, "v.defense") != float64(7+2+2+1+1) ||
		bonus(0) != float64(2+3+1) || bonus(1) != float64(2+2+1) || bonus(2) != float64(2+0) || res(v, "pv", "actuel") != float64(21) || res(v, "pc", "actuel") != float64(2) {
		t.Fatalf("valeurs dérivées : %v", v)
	}
	if caps := v["voies"].([]any)[0].(map[string]any)["capacites"].([]any); len(caps) != 3 {
		t.Fatalf("capacités d'une voie : %v", caps)
	}
	// le niveau vient de la fiche : le changer recalcule les attaques
	b.local("PATCH", "/api/entites/"+strconv.Itoa(int(autre)), map[string]any{"data": map[string]any{"niveau": 5}})
	if _, v := b.local("GET", ua, nil); v["niveau"] != float64(5) || v["attaques"].([]any)[0].(map[string]any)["bonus"] != float64(5+3+1) {
		t.Fatalf("attaques après un changement de niveau : %v", v)
	}
	// bornes des règles
	for nom, mauvais := range map[string]map[string]any{
		"valeur trop haute": {"carac": map[string]any{"for": 25}},
		"valeur trop basse": {"carac": map[string]any{"for": 1}},
		"dé de vie":         {"champs": map[string]any{"dv": "d8"}}, "carac de magie": {"champs": map[string]any{"carac_magie": "int"}},
		"pv": {"ressources": vie(0)}, "ressource négative": {"ressources": map[string]any{"pm": jauge(-1)}},
		"origine de voie": {"voies": []any{map[string]any{"nom": "x", "origine": "autre"}}},
		"rang de voie":    {"voies": []any{map[string]any{"nom": "x", "rang": 4}}},
		"type d'attaque":  {"attaques": []any{map[string]any{"type": "Z"}}},
	} {
		if c, v := b.local("PUT", ua, mauvais); c != 422 {
			t.Fatalf("%s acceptée : %d %v", nom, c, v)
		}
	}
	// deux enregistrements concurrents : le second, parti d'une feuille périmée, est refusé
	_, v = b.local("GET", ua, nil)
	bonne["modifie"] = v["modifie"]
	if c, _ := b.local("PUT", ua, bonne); c != 200 {
		t.Fatalf("enregistrement à jour : %d", c)
	}
	if c, _ := b.local("PUT", ua, bonne); c != 409 {
		t.Fatalf("enregistrement périmé : %d", c)
	}
	// l'export emporte les feuilles ; un export qui n'en porte pas (ancien) laisse celles de l'univers
	x, _ := b.s.store.Exporter()
	if len(x.Feuilles) != 2 {
		t.Fatalf("feuilles exportées : %d", len(x.Feuilles))
	}
	x.Feuilles = nil
	if err := b.s.store.Restaurer(x, "test"); err != nil {
		t.Fatal(err)
	}
	if _, v := b.local("GET", ua, nil); v["existe"] != true || res(v, "pv", "max") != float64(21) {
		t.Fatalf("feuille après la restauration d'un ancien export : %v", v)
	}
	// supprimer la fiche emporte sa feuille
	b.local("DELETE", "/api/entites/"+strconv.Itoa(int(autre))+"?definitif=1", nil)
	if _, _, err := b.s.store.LireFeuille(int64(autre)); err == nil {
		t.Fatal("la feuille a survécu à sa fiche")
	}
}

// Un joueur lit la feuille de son PJ, sans les notes du MJ ; il ne l'écrit que si l'édition est
// ouverte, et jamais celle d'un autre.
func TestFeuilleRoles(t *testing.T) {
	b, reg := bancServeur(t)
	for _, nom := range []string{"joueuse", "autre"} {
		reg.Creer(nom, mdpEssai(nom), false)
		reg.Modifier(nom, func(c *comptes.Compte) error {
			c.Admis = append(c.Admis, b.s.store.ID())
			c.Roles[b.s.store.ID()] = comptes.Joueur
			return nil
		})
	}
	chef, mj, audit, joueuse, autre := b.connecter("chef"), b.connecter("meneur"), b.connecter("audit"), b.connecter("joueuse"), b.connecter("autre")
	_, v, _ := b.proxy("POST", "/api/entites", map[string]any{"type": "pj", "nom": "Aldric"}, mj)
	id := strconv.Itoa(int(v["id"].(float64)))
	u := "/api/entites/" + id + "/feuille"
	b.proxy("POST", "/api/pack/import", json.RawMessage(packEssai()), mj)
	feuille := map[string]any{"ressources": vie(12), "notes": "SECRET-MJ : il est maudit"}
	if c, _, _ := b.proxy("PUT", u, feuille, mj); c != 200 {
		t.Fatalf("feuille écrite par le MJ : %d", c)
	}
	if c, v, _ := b.proxy("GET", u, nil, audit); c != 200 || v["notes"] == "" {
		t.Fatalf("feuille lue par l'auditeur : %d %v", c, v)
	}
	if c, _, _ := b.proxy("PUT", u, feuille, audit); c != 403 {
		t.Fatalf("feuille écrite par l'auditeur : %d", c)
	}
	if c, _, _ := b.proxy("GET", u, nil, chef); c != 403 {
		t.Fatalf("feuille lue par l'administrateur : %d", c)
	}
	b.proxy("PATCH", "/api/joueurs/comptes/joueuse", map[string]any{"pj": v["id"]}, mj)
	// tant que la fiche n'est pas partagée, le joueur ne voit rien
	if c, _, _ := b.proxy("GET", u, nil, joueuse); c != 404 {
		t.Fatalf("feuille d'un PJ non partagé : %d", c)
	}
	b.proxy("POST", "/api/entites/"+id+"/partage", map[string]any{"partage": true}, mj)
	c, v, _ := b.proxy("GET", u, nil, joueuse)
	if c != 200 || res(v, "pv", "max") != float64(12) || strings.Contains(toJSON(v), "SECRET-MJ") {
		t.Fatalf("feuille lue par le joueur : %d %v", c, v)
	}
	if c, _, _ := b.proxy("GET", u, nil, autre); c != 404 {
		t.Fatalf("feuille lue par un autre joueur : %d", c)
	}
	// édition fermée par défaut
	if c, _, _ := b.proxy("PUT", u, map[string]any{"ressources": vie(50)}, joueuse); c != 403 {
		t.Fatalf("feuille écrite par le joueur, édition fermée : %d", c)
	}
	b.proxy("PUT", "/api/joueurs/edition", map[string]any{"active": true}, mj)
	c, v, _ = b.proxy("PUT", u, map[string]any{"ressources": vie(15), "notes": "j'efface les notes", "inventaire": []any{map[string]any{"nom": "Une lanterne"}}}, joueuse)
	if c != 200 || res(v, "pv", "max") != float64(15) || v["notes"] != "" {
		t.Fatalf("feuille écrite par le joueur : %d %v", c, v)
	}
	if c, _, _ := b.proxy("PUT", u, map[string]any{"ressources": vie(1)}, autre); c != 404 {
		t.Fatalf("feuille écrite par un autre joueur : %d", c)
	}
	// les chiffres d'un objet restent ceux du MJ : le joueur porte le casque, sans gonfler son bonus
	b.proxy("PUT", u, map[string]any{"ressources": vie(15), "notes": "SECRET-MJ : il est maudit", "inventaire": []any{map[string]any{"nom": "Casque", "emplacement": "tete", "bonus": []any{map[string]any{"cible": "v.defense", "valeur": 2}}}}}, mj)
	c, v, _ = b.proxy("PUT", u, map[string]any{"ressources": vie(15), "inventaire": []any{map[string]any{"id": 1, "nom": "Casque", "porte": true, "emplacement": "corps", "bonus": []any{map[string]any{"cible": "v.defense", "valeur": 20}}}}}, joueuse)
	if o, _ := v["inventaire"].([]any); c != 200 || len(o) != 1 || fmt.Sprint(o[0].(map[string]any)["bonus"]) != "[map[cible:v.defense valeur:2]]" || o[0].(map[string]any)["emplacement"] != "tete" || o[0].(map[string]any)["porte"] != true {
		t.Fatalf("objet modifié par le joueur : %d %v", c, v["inventaire"])
	}
	// une ligne ajoutée sans identifiant n'hérite pas des chiffres du casque qu'elle remplace
	b.proxy("PUT", u, map[string]any{"ressources": vie(15), "inventaire": []any{map[string]any{"nom": "Une lanterne"}}}, joueuse)
	// les notes du MJ sont intactes
	_, v, _ = b.proxy("GET", u, nil, mj)
	if inv, _ := v["inventaire"].([]any); v["notes"] != "SECRET-MJ : il est maudit" || res(v, "pv", "max") != float64(15) || len(inv) != 1 || inv[0].(map[string]any)["nom"] != "Une lanterne" || inv[0].(map[string]any)["bonus"] != nil {
		t.Fatalf("feuille après l'édition du joueur : %v", v)
	}
}
