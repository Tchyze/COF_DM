package serveur

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/comptes"
)

// Fiches et règles d'essai, inventées pour les tests : aucune valeur ne vient d'un livre.
const gobelin = `{"nom":"Rampant des dunes","source":"officiel","ref":"essai-rampant","livre":"Livre d'essai","page":12,"nc":0.5,"categorie":"de chair","taille":"nain",
	"pv":5,"valeurs":{"v.defense":13,"v.initiative":14,"mod.for":-1,"mod.dex":2},"attaques":[{"nom":"Dard","type":"contact","bonus":1,"dm":"1d6"}]}`

var reglesEssai = packEssai(`{"titre":"Pack d'essai","listes":{"peuples_pnj":["Spectre"]},
 "parcours":{` + typesEssai + `,"elements":[{"type":"gens","nom":"Sélénite"},{"type":"gens","nom":"Marcheur"},
  {"type":"metier","ref":"essai-veilleur","nom":"Veilleur","liens":["voie:Voie de la vigie"]},
  {"type":"voie","ref":"essai-vigie","nom":"Voie de la vigie","rangs":[{"nom":"Œil ouvert"}]}]},
 "creatures":{"champs":["for","dex","con","defense","pv","initiative","att_contact"],
  "tailles":[{"cle":"nain","nom":"nain"},{"cle":"geant","nom":"géant"}],"categories":[{"cle":"chair","nom":"de chair"}],
  "archetypes":[{"cle":"trapu","nom":"Trapu","description":"Solide."}],
  "modeles":[{"cle":"geant_trapu","taille":"geant","archetype":"trapu","puissance":4,"degats":"2d6+6","superieures":["for"],
    "valeurs":{"for":6,"dex":-1,"con":6,"defense":15,"pv":40,"initiative":8,"att_contact":7}}],
  "groupes":[{"cle":"boss","exclusif":true,"puissance":"rang * 1"}],
  "ajouts":[{"cle":"meneur","nom":"Meneur","groupe":"boss","bonus":[{"cible":"v.att_contact","valeur":"rang * 1"},{"cible":"v.defense","valeur":"rang * 1"},
    {"cible":"ressource.pv.max","valeur":"rang * 7"},{"cible":"degats","valeur":"rang * 1"}]}]}}`)

func TestBestiaire(t *testing.T) {
	b := nouveau(t)
	// création d'un monstre maison, validée
	c, v := b.local("POST", "/api/bestiaire", map[string]any{"nom": "Loup des brumes", "nc": 1, "pv": 12, "valeurs": map[string]any{"v.defense": 14}})
	if c != 201 || v["source"] != "maison" || v["id"] == nil || v["crit"] != float64(0) {
		t.Fatalf("création : %d %v", c, v)
	}
	loup := "/api/bestiaire/" + strconv.Itoa(int(v["id"].(float64)))
	for _, mauvais := range []map[string]any{{"nom": ""}, {"nom": "X", "pv": 0}, {"nom": "X", "source": "volé"}, {"nom": "X", "attaques": []any{map[string]any{"type": "Z"}}}} {
		if c, _ := b.local("POST", "/api/bestiaire", mauvais); c != 422 {
			t.Fatalf("monstre invalide %v accepté : %d", mauvais, c)
		}
	}
	if c, v := b.local("PUT", loup, map[string]any{"nom": "Loup des brumes", "pv": 20}); c != 200 || v["pv"] != float64(20) {
		t.Fatalf("modification : %d %v", c, v)
	}
	// import : les fiches officielles sont ajoutées, puis mises à jour par leur référence
	c, v = b.local("POST", "/api/bestiaire/import", `{"monstres":[`+gobelin+`,{"nom":""}]}`)
	if c != 200 || v["crees"] != float64(1) || len(v["rejets"].([]any)) != 1 {
		t.Fatalf("import : %d %v", c, v)
	}
	if c, v = b.local("POST", "/api/bestiaire/import", `[`+strings.Replace(gobelin, `"pv":5`, `"pv":7`, 1)+`]`); v["mis_a_jour"] != float64(1) || v["crees"] != float64(0) {
		t.Fatalf("réimport : %d %v", c, v)
	}
	_, l := b.local("GET", "/api/bestiaire", nil)
	var liste []map[string]any
	json.Unmarshal([]byte(l["_liste"].(string)), &liste)
	if len(liste) != 2 || liste[1]["pv"] != float64(7) {
		t.Fatalf("bestiaire : %v", liste)
	}
	gob := "/api/bestiaire/" + strconv.Itoa(int(liste[1]["id"].(float64)))
	// une fiche officielle est verrouillée : on la duplique
	if c, _ := b.local("PUT", gob, map[string]any{"nom": "Rampant des dunes", "pv": 99}); c != 409 {
		t.Fatalf("fiche officielle modifiée : %d", c)
	}
	if c, v := b.local("POST", gob+"/dupliquer", nil); c != 201 || v["source"] != "maison" || v["ref"] != nil || v["nom"] != "Rampant des dunes (maison)" {
		t.Fatalf("duplication : %d %v", c, v)
	}
	// sans pack : pas de créateur de monstre, et des champs en saisie libre
	if c, _ := b.local("POST", "/api/bestiaire/calculer", map[string]any{"taille": "géant", "archetype": "trapu"}); c != 404 {
		t.Fatalf("créateur sans règles : %d", c)
	}
	if c, _ := b.local("GET", "/api/bestiaire/tables", nil); c != 404 {
		t.Fatalf("tables sans règles : %d", c)
	}
	champ := func(typ, cle string) map[string]any {
		_, v := b.local("GET", "/api/schema", nil)
		for _, x := range v["types"].([]any) {
			if x.(map[string]any)["cle"] != typ {
				continue
			}
			for _, c := range x.(map[string]any)["champs"].([]any) {
				if c.(map[string]any)["cle"] == cle {
					return c.(map[string]any)
				}
			}
		}
		t.Fatalf("champ %s.%s absent du schéma", typ, cle)
		return nil
	}
	if c := champ("pj", "peuple"); c["genre"] != "texte" || c["options"] != nil {
		t.Fatalf("champ peuple sans règles : %v", c)
	}
	if c, _ := b.local("POST", "/api/entites", map[string]any{"type": "pj", "nom": "Aldric", "data": map[string]any{"peuple": "Peuple de mon cru"}}); c != 201 {
		t.Fatalf("peuple en saisie libre : %d", c)
	}
	// le pack (ici inventé : aucune valeur ne vient d'un livre) apporte listes et tables
	if c, _ := b.local("POST", "/api/pack/import", `{"format":"autre"}`); c != 422 {
		t.Fatalf("fichier d'un autre format : %d", c)
	}
	if c, v := b.local("POST", "/api/pack/import", reglesEssai); c != 200 || v["total"].(map[string]any)["gens"] != float64(2) {
		t.Fatalf("import du pack : %d %v", c, v)
	}
	if c := champ("pj", "peuple"); len(c["options"].([]any)) != 2 {
		t.Fatalf("champ peuple avec règles : %v", c)
	}
	if c := champ("pnj", "peuple"); len(c["options"].([]any)) != 3 {
		t.Fatalf("champ peuple des PNJ : %v", c)
	}
	// créateur de monstre : un calcul, rien n'est enregistré
	c, v = b.local("POST", "/api/bestiaire/calculer", map[string]any{"taille": "geant", "archetype": "trapu", "ajouts": []any{map[string]any{"groupe": "boss", "cle": "meneur", "rang": 1}}})
	if c != 200 || v["valeurs"].(map[string]any)["pv"] != float64(47) || v["puissance"] != float64(5) {
		t.Fatalf("calcul d'une créature : %d %v", c, v)
	}
	if c, v := b.local("GET", "/api/bestiaire/tables", nil); c != 200 || v["creatures"] == nil || len(v["listes"].(map[string]any)["tailles"].([]any)) != 2 {
		t.Fatalf("tables : %d %v", c, v)
	}
	// réimporter le même système remplace ses règles et garde les éléments déjà là
	if c, v := b.local("POST", "/api/pack/import", packEssai()); c != 200 {
		t.Fatalf("second import : %d %v", c, v)
	}
	if c, _ := b.local("GET", "/api/bestiaire/tables", nil); c != 404 {
		t.Fatalf("créateur gardé d'un pack remplacé : %d", c)
	}
	if _, v := b.local("GET", "/api/pack/parcours", nil); len(v["elements"].([]any)) != 4 {
		t.Fatalf("éléments perdus au réimport : %v", v)
	}
	if c, v := b.local("POST", "/api/pack/import", reglesEssai); c != 200 || v["bilan"].(map[string]any)["identiques"] != float64(4) {
		t.Fatalf("retour du pack complet : %d %v", c, v)
	}
	// l'export de l'univers emporte bestiaire et pack, et la restauration les rend
	x, err := b.s.store.Exporter()
	if err != nil || len(x.Documents) != 7 || len(x.Pack) == 0 { // 3 monstres, 4 éléments
		t.Fatalf("export : %d documents, %v", len(x.Documents), err)
	}
	b.local("DELETE", loup, nil)
	b.local("DELETE", "/api/pack?confirmer=1", nil)
	if c := champ("pj", "peuple"); c["options"] != nil {
		t.Fatalf("champ peuple après le retrait des règles : %v", c)
	}
	if err := b.s.store.Restaurer(x, "test"); err != nil {
		t.Fatal(err)
	}
	if c := champ("pj", "peuple"); len(c["options"].([]any)) != 2 {
		t.Fatalf("règles après restauration : %v", c)
	}
	if c, _ := b.local("GET", loup, nil); c != 200 {
		t.Fatalf("monstre après restauration : %d", c)
	}
	if _, v := b.local("GET", "/api/pack/parcours?type=voie", nil); len(v["elements"].([]any)) != 1 {
		t.Fatalf("éléments après restauration : %v", v)
	}
	// un document invalide dans un export est refusé, et rien n'est modifié
	x.Documents[0].Data = json.RawMessage(`{"nom":"","pv":-3}`)
	if err := b.s.store.Restaurer(x, "test"); err == nil {
		t.Fatal("export au monstre invalide accepté")
	}
	if c, _ := b.local("GET", loup, nil); c != 200 {
		t.Fatalf("monstre après une restauration refusée : %d", c)
	}
	if c, _ := b.local("DELETE", loup, nil); c != 200 {
		t.Fatalf("suppression : %d", c)
	}
	if c, _ := b.local("GET", loup, nil); c != 404 {
		t.Fatalf("monstre supprimé encore lu : %d", c)
	}
}

// Le bestiaire suit les rôles : le MJ le modifie, l'auditeur le lit, le joueur ne le voit pas.
func TestBestiaireRoles(t *testing.T) {
	b, reg := bancServeur(t)
	reg.Creer("joueuse", "mot-de-passe-esueuoj", false)
	reg.Modifier("joueuse", func(c *comptes.Compte) error {
		c.Admis = append(c.Admis, b.s.store.ID())
		c.Roles[b.s.store.ID()] = comptes.Joueur
		return nil
	})
	mj, audit, joueuse, passant := b.connecter("meneur"), b.connecter("audit"), b.connecter("joueuse"), b.connecter("passant")
	monstre := map[string]any{"nom": "Ogre", "pv": 30}
	if c, _, _ := b.proxy("POST", "/api/bestiaire", monstre, mj); c != 201 {
		t.Fatalf("création par le MJ : %d", c)
	}
	for nom, qui := range map[string]func(*http.Request){"audit": audit, "joueuse": joueuse, "passant": passant} {
		for _, x := range [][2]string{{"POST", "/api/bestiaire"}, {"POST", "/api/bestiaire/import"}, {"DELETE", "/api/bestiaire/1"}, {"POST", "/api/pack/import"}, {"DELETE", "/api/pack"},
			{"POST", "/api/pack/parcours"}, {"PUT", "/api/pack/parcours/1"}, {"DELETE", "/api/pack/parcours/1"}, {"POST", "/api/bibliotheque"}, {"DELETE", "/api/pack/exemples?sorte=regles&nom=x"}, {"DELETE", "/api/pack/a-la-main?sorte=regles&titre=x"}, {"DELETE", "/api/pack/equipement?ident=x"}, {"DELETE", "/api/pack/extras/x"}} {
			if c, _, _ := b.proxy(x[0], x[1], monstre, qui); c != 403 {
				t.Fatalf("%s %s par %s : %d", x[0], x[1], nom, c)
			}
		}
	}
	// pack et parcours : lus aussi par le joueur (réduits), qui en a besoin pour tenir sa feuille
	for _, u := range []string{"/api/pack", "/api/pack/parcours"} {
		if c, _, _ := b.proxy("GET", u, nil, joueuse); c != 200 {
			t.Fatalf("GET %s par le joueur : %d", u, c)
		}
		if c, _, _ := b.proxy("GET", u, nil, passant); c != 403 {
			t.Fatalf("GET %s sans rôle : %d", u, c)
		}
	}
	if c, v, _ := b.proxy("POST", "/api/pack/import", json.RawMessage(reglesEssai), mj); c != 200 {
		t.Fatalf("pack : %d %v", c, v)
	}
	for _, u := range []string{"/api/bestiaire", "/api/bestiaire/1", "/api/bibliotheque", "/api/pack/export", "/api/pack/export/regles", "/api/pack/export/bestiaire", "/api/pack/jeu", "/api/pack/equipement", "/api/pack/controle", "/api/pack/a-la-main"} {
		if c, _, _ := b.proxy("GET", u, nil, audit); c != 200 {
			t.Fatalf("GET %s par l'auditeur : %d", u, c)
		}
		for nom, qui := range map[string]func(*http.Request){"joueuse": joueuse, "passant": passant} {
			if c, _, _ := b.proxy("GET", u, nil, qui); c != 403 {
				t.Fatalf("GET %s par %s : %d", u, nom, c)
			}
		}
	}
}

// Le bestiaire et le pack d'un univers se reprennent dans un autre, sans doublon.
func TestBibliothequeEntreUnivers(t *testing.T) {
	b := nouvelleAppli(t, t.TempDir())
	b.appel(false, "POST", "/api/bestiaire/import", json.RawMessage(`[`+gobelin+`,{"nom":"Loup des brumes","valeurs":{}}]`))
	b.appel(false, "POST", "/api/pack/import", json.RawMessage(reglesEssai))
	premier := b.a.st.Chemin()
	if c, v := b.appel(false, "POST", "/api/univers/nouveau", map[string]any{"nom": "Second"}); c != 200 {
		t.Fatalf("second univers : %d %v", c, v)
	}
	if c, v := b.appel(false, "POST", "/api/univers/bibliotheque", map[string]any{"source": b.a.st.Chemin()}); c != 422 {
		t.Fatalf("reprise depuis l'univers ouvert : %d %v", c, v)
	}
	if c, v := b.appel(false, "POST", "/api/univers/bibliotheque", map[string]any{"source": filepath.Join(b.dir, "absent.cofdm")}); c != 422 {
		t.Fatalf("reprise depuis un fichier absent : %d %v", c, v)
	}
	b.appel(false, "POST", "/api/bestiaire", map[string]any{"nom": "loup des brumes", "pv": 3}) // déjà là, version de cet univers
	c, v := b.appel(false, "POST", "/api/univers/bibliotheque", map[string]any{"source": premier})
	if c != 200 || v["monstres"].(map[string]any)["crees"] != float64(1) || len(v["monstres"].(map[string]any)["gardes"].([]any)) != 1 || v["total"].(map[string]any)["voie"] != float64(1) || v["bilan"].(map[string]any)["elements"] != float64(4) {
		t.Fatalf("reprise : %d %v", c, v)
	}
	if _, v := b.appel(false, "GET", "/api/pack", nil); v["pack"].(map[string]any)["creatures"] == nil {
		t.Fatalf("pack repris sans son créateur : %v", v)
	}
	// une seconde reprise ne double rien
	if _, v := b.appel(false, "POST", "/api/univers/bibliotheque", map[string]any{"source": premier}); v["monstres"].(map[string]any)["crees"] != float64(0) {
		t.Fatalf("seconde reprise : %v", v)
	}
	if l, _ := b.a.st.ListerDocs("monstres"); len(l) != 2 {
		t.Fatalf("bestiaire du second univers : %d monstres", len(l))
	}
	if c, _ := b.appel(true, "POST", "/api/univers/bibliotheque", map[string]any{"source": premier}); c != 403 {
		t.Fatalf("reprise depuis le réseau : %d", c)
	}
}

// Un fichier de monstres d'avant le pack système perdrait ses chiffres en silence : il est rejeté.
func TestBestiaireImportAncien(t *testing.T) {
	b := nouveau(t)
	c, v := b.local("POST", "/api/bestiaire/import", `[{"nom":"Vieille bête","defense":15,"pv":9}]`)
	if c != 200 || v["crees"] != float64(0) || !strings.Contains(toJSON(v["rejets"]), "convertir_pack") {
		t.Fatalf("import d'un ancien fichier : %d %v", c, v)
	}
}
