package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Tchyze/cof_dm/internal/pack"
	"github.com/Tchyze/cof_dm/internal/serveur"
	"github.com/Tchyze/cof_dm/internal/store"
)

// banc : un vrai serveur COF DM (univers vide) et le serveur MCP qui lui parle avec son jeton.
type banc struct {
	t   *testing.T
	mcp *Serveur
	st  *store.Store
	n   int
}

func nouveau(t *testing.T) *banc {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Ouvrir(filepath.Join(dir, "t.cofdm"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Fermer() })
	s := serveur.Nouveau(st, serveur.Options{Version: "test", DossierDon: dir,
		Frontend: fstest.MapFS{"index.html": {Data: []byte("<html>")}}})
	ts := httptest.NewServer(s)
	t.Cleanup(ts.Close)
	j, _ := st.Meta("api_jeton")
	return &banc{t: t, st: st, mcp: Nouveau(NouveauClient(ts.URL, j, ""), "test")}
}

// rpc envoie une requête et rend sa réponse décodée.
func (b *banc) rpc(methode string, params any) map[string]any {
	b.t.Helper()
	b.n++
	p, _ := json.Marshal(params)
	brut, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": b.n, "method": methode, "params": json.RawMessage(p)})
	r, ok := b.mcp.traiter(brut)
	if !ok {
		b.t.Fatalf("%s : pas de réponse", methode)
	}
	j, _ := json.Marshal(r)
	var v map[string]any
	_ = json.Unmarshal(j, &v)
	return v
}

// outil appelle un outil ; erreur dit si le résultat doit être en erreur. Rend le texte du résultat.
func (b *banc) outil(nom string, args map[string]any, erreur bool) string {
	b.t.Helper()
	v := b.rpc("tools/call", map[string]any{"name": nom, "arguments": args})
	res, ok := v["result"].(map[string]any)
	if !ok {
		b.t.Fatalf("%s : réponse sans résultat : %v", nom, v)
	}
	contenu := res["content"].([]any)[0].(map[string]any)["text"].(string)
	if enErreur, _ := res["isError"].(bool); enErreur != erreur {
		b.t.Fatalf("%s : isError = %v, attendu %v : %s", nom, enErreur, erreur, contenu)
	}
	return contenu
}

// json décode le texte d'un résultat.
func (b *banc) json(nom string, args map[string]any) map[string]any {
	b.t.Helper()
	var v map[string]any
	if err := json.Unmarshal([]byte(b.outil(nom, args, false)), &v); err != nil {
		b.t.Fatalf("%s : %v", nom, err)
	}
	return v
}

func TestProtocole(t *testing.T) {
	b := nouveau(t)
	init := b.rpc("initialize", map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "essai", "version": "1"}})["result"].(map[string]any)
	if init["protocolVersion"] != "2025-06-18" || init["serverInfo"].(map[string]any)["name"] != "cof-dm" {
		t.Fatalf("initialize : %v", init)
	}
	if _, ok := init["capabilities"].(map[string]any)["tools"]; !ok {
		t.Fatal("initialize : l'outil n'est pas annoncé")
	}
	inconnue := b.rpc("initialize", map[string]any{"protocolVersion": "1999-01-01"})["result"].(map[string]any)
	if inconnue["protocolVersion"] != versions[0] {
		t.Fatalf("version inconnue : %v", inconnue["protocolVersion"])
	}
	if v := b.rpc("ping", nil); v["result"] == nil {
		t.Fatalf("ping : %v", v)
	}
	if v := b.rpc("resources/list", nil); v["error"].(map[string]any)["code"] != float64(-32601) {
		t.Fatalf("méthode inconnue : %v", v)
	}
	if v := b.rpc("tools/call", map[string]any{"name": "rien"}); v["error"] == nil {
		t.Fatalf("outil inconnu : %v", v)
	}

	// liste des outils : noms uniques, arguments requis décrits, lecture et écriture annoncées
	l := b.rpc("tools/list", nil)["result"].(map[string]any)["tools"].([]any)
	vus := map[string]bool{}
	for _, x := range l {
		o := x.(map[string]any)
		nom := o["name"].(string)
		if vus[nom] {
			t.Fatalf("outil en double : %s", nom)
		}
		vus[nom] = true
		schema := o["inputSchema"].(map[string]any)
		props := schema["properties"].(map[string]any)
		if req, ok := schema["required"].([]any); ok {
			for _, r := range req {
				if _, ok := props[r.(string)]; !ok {
					t.Fatalf("%s : argument requis %s non décrit", nom, r)
				}
			}
		}
		if o["description"] == "" || o["annotations"] == nil {
			t.Fatalf("%s : sans description ni annotations", nom)
		}
	}
	for _, n := range []string{"schema", "chercher", "lire_fiche", "creer_fiche", "modifier_fiche", "relier", "reveler_secret"} {
		if !vus[n] {
			t.Fatalf("outil manquant : %s", n)
		}
	}
	if vus["supprimer_fiche"] {
		t.Fatal("l'effacement définitif ne doit pas être offert")
	}

	// le transport : une ligne par message, une notification sans réponse, un lot
	entree := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"ping"}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		``,
		`pas du json`,
		`[{"jsonrpc":"2.0","id":"a","method":"ping"},{"jsonrpc":"2.0","method":"notifications/cancelled"}]`,
	}, "\n")
	var sortie bytes.Buffer
	if err := b.mcp.Servir(strings.NewReader(entree), &sortie); err != nil {
		t.Fatal(err)
	}
	lignes := strings.Split(strings.TrimSpace(sortie.String()), "\n")
	if len(lignes) != 3 || !strings.Contains(lignes[0], `"id":1`) || !strings.Contains(lignes[1], "-32700") ||
		!strings.HasPrefix(lignes[2], `[{"jsonrpc":"2.0","id":"a"`) {
		t.Fatalf("transport : %q", lignes)
	}
}

func TestParcours(t *testing.T) {
	b := nouveau(t)
	if s := b.json("schema", nil); s["types"] == nil {
		t.Fatalf("schema : %v", s)
	}

	lieu := b.json("creer_fiche", map[string]any{"type": "lieu", "nom": "Mont-Veille", "data": map[string]any{"categorie": "ville"}})
	idLieu := lieu["id"].(float64)
	pnj := b.json("creer_fiche", map[string]any{"type": "pnj", "nom": "Hilde Ferrat", "tags": []string{"forge"},
		"data": map[string]any{"statut": "vivant", "lieu": idLieu, "resume": "Forgeronne de [[Mont-Veille]]."}})
	idPnj := pnj["id"].(float64)

	// une valeur refusée revient en erreur lisible, et rien n'est créé
	refus := b.outil("creer_fiche", map[string]any{"type": "pnj", "nom": "Zed", "data": map[string]any{"statut": "volant"}}, true)
	if !strings.Contains(refus, "422") || !strings.Contains(refus, "statut") {
		t.Fatalf("refus : %s", refus)
	}

	// lire par le nom ; la mention est résolue
	lu := b.json("lire_fiche", map[string]any{"nom": "hilde ferrat"})
	if lu["id"] != idPnj || !strings.Contains(fmt.Sprint(lu["mentions"]), "Mont-Veille") {
		t.Fatalf("lire_fiche : %v", lu)
	}
	if e := b.outil("lire_fiche", map[string]any{"nom": "Personne"}, true); !strings.Contains(e, "404") {
		t.Fatalf("fiche inconnue : %s", e)
	}

	// renommer le lieu réécrit la mention
	b.json("modifier_fiche", map[string]any{"id": idLieu, "nom": "Haute-Veille"})
	lu = b.json("lire_fiche", map[string]any{"id": idPnj})
	if r := lu["data"].(map[string]any)["resume"]; r != "Forgeronne de [[Haute-Veille]]." {
		t.Fatalf("mention après renommage : %v", r)
	}
	b.json("modifier_fiche", map[string]any{"id": idPnj, "data": map[string]any{"statut": "mort"}})
	if s := b.json("lire_fiche", map[string]any{"id": idPnj})["data"].(map[string]any)["statut"]; s != "mort" {
		t.Fatalf("modification partielle : %v", s)
	}
	b.outil("modifier_fiche", map[string]any{"id": idPnj}, true)

	// recherche (une liste)
	var trouves []map[string]any
	_ = json.Unmarshal([]byte(b.outil("chercher", map[string]any{"q": "forgeronne"}, false)), &trouves)
	if len(trouves) != 1 || trouves[0]["id"] != idPnj {
		t.Fatalf("chercher : %v", trouves)
	}

	// relations et secrets
	pj := b.json("creer_fiche", map[string]any{"type": "pj", "nom": "Aelis", "data": map[string]any{"niveau": 2}})
	idPj := pj["id"].(float64)
	b.json("relier", map[string]any{"a": idPj, "b": idPnj, "type": "allie", "note": "vieille amie"})
	secret := b.json("creer_fiche", map[string]any{"type": "secret", "nom": "La forge maudite", "data": map[string]any{"statut": "caché"}})
	b.outil("reveler_secret", map[string]any{"id": secret["id"], "qui": []any{idPj}}, false)
	qsq := b.json("qui_sait_quoi", nil)
	if c, _ := qsq["connaissances"].([]any); len(c) != 1 {
		t.Fatalf("qui_sait_quoi : %v", qsq)
	}

	// aide de jeu envoyée : l'indice compte dans « qui sait quoi », le secret est soupçonné
	b.json("modifier_fiche", map[string]any{"id": secret["id"], "data": map[string]any{"statut": "caché"}})
	aide := b.json("creer_fiche", map[string]any{"type": "aide", "nom": "Lettre brûlée", "data": map[string]any{"indice_de": secret["id"], "contenu": "Rendez-vous à la forge."}})
	if r := b.json("envoyer_aide", map[string]any{"id": aide["id"], "tous": true}); fmt.Sprint(r["envoyes"]) != fmt.Sprintf("[%v]", idPj) || r["statut_secret"] != "soupçonné" {
		t.Fatalf("envoyer_aide : %v", r)
	}
	var aides []map[string]any
	_ = json.Unmarshal([]byte(b.outil("aides_de_jeu", nil, false)), &aides)
	if len(aides) != 1 || len(aides[0]["envois"].([]any)) != 1 {
		t.Fatalf("aides_de_jeu : %v", aides)
	}
	if i, _ := b.json("qui_sait_quoi", nil)["indices"].([]any); len(i) != 1 {
		t.Fatalf("qui_sait_quoi, indices : %v", i)
	}
	b.outil("envoyer_aide", map[string]any{"id": idPnj, "tous": true}, true) // pas une aide
	if e := b.outil("relier", map[string]any{"a": idPj, "b": aide["id"], "type": "recu"}, true); !strings.Contains(e, "422") {
		t.Fatalf("relation réservée posée à la main : %s", e)
	}

	// feuille : seuls les champs donnés changent
	b.json("modifier_feuille", map[string]any{"id": idPj, "champs": map[string]any{"inventaire": []any{map[string]any{"nom": "Corde", "quantite": 2}}, "bourse": map[string]any{"po": 12}}})
	f := b.json("feuille_personnage", map[string]any{"nom": "Aelis"})
	if inv := f["inventaire"].([]any); len(inv) != 1 || inv[0].(map[string]any)["quantite"] != float64(2) || f["bourse"].(map[string]any)["po"] != float64(12) || f["niveau"] != float64(2) {
		t.Fatalf("feuille : %v", f)
	}
	b.outil("modifier_feuille", map[string]any{"id": idPj, "champs": map[string]any{"niveau": 5}}, true)
	// un pack avec une feuille : une ressource changée laisse les autres ; le repos passe par le serveur
	importerFeuilleEssai(t, b)
	f = b.json("modifier_feuille", map[string]any{"id": idPj, "champs": map[string]any{"ressources": map[string]any{"pv": map[string]any{"max": 9, "actuel": 2}, "pr": map[string]any{"max": 3, "actuel": 3}}}})
	f = b.json("modifier_feuille", map[string]any{"id": idPj, "champs": map[string]any{"ressources": map[string]any{"pr": map[string]any{"actuel": 1}}}})
	if toJSON(f["ressources"]) != `{"pr":{"actuel":1,"max":3},"pv":{"actuel":2,"max":9}}` {
		t.Fatalf("modifier_feuille, ressources : %v", f["ressources"])
	}
	if f = b.json("reposer", map[string]any{"id": idPj, "cle": "halte", "de": 4}); toJSON(f["ressources"]) != `{"pr":{"actuel":0,"max":3},"pv":{"actuel":6,"max":9}}` {
		t.Fatalf("reposer : %v", f["ressources"])
	}
	b.outil("reposer", map[string]any{"id": idPj, "cle": "halte", "de": 4}, true) // plus de quoi le payer
	// montée de niveau sans formule de points de vie, puis son annulation
	b.outil("monter_niveau", map[string]any{"id": idPj}, true)
	if m := b.json("monter_niveau", map[string]any{"id": idPj, "vie": 3}); m["niveau"] != float64(3) || toJSON(m["montee"].(map[string]any)["gains"]) != `[{"ressource":"pv","valeur":3}]` {
		t.Fatalf("monter_niveau : %v", m)
	}
	if m := b.json("annuler_montee", map[string]any{"id": idPj}); m["niveau"] != float64(2) {
		t.Fatalf("annuler_montee : %v", m)
	}
	b.outil("annuler_montee", map[string]any{"id": idPj}, true)
	if m := b.json("accorder_niveau", map[string]any{"id": idPj}); m["niveau_accorde"] != float64(3) {
		t.Fatalf("accorder_niveau : %v", m)
	}
	if m := b.json("accorder_niveau", map[string]any{"id": idPj, "accorde": false}); m["niveau_accorde"] != nil {
		t.Fatalf("accorder_niveau retiré : %v", m)
	}

	// archiver, puis restaurer
	b.json("archiver_fiche", map[string]any{"id": idLieu})
	if a := b.json("lire_fiche", map[string]any{"id": idLieu})["archive"]; a != true {
		t.Fatalf("archive : %v", a)
	}
	b.json("archiver_fiche", map[string]any{"id": idLieu, "archive": false})

	// préparation d'une séance (par son nom)
	b.json("creer_fiche", map[string]any{"type": "seance", "nom": "Séance 1"})
	if p := b.json("preparer_seance", map[string]any{"nom": "Séance 1"}); p["seance"] == nil {
		t.Fatalf("preparer_seance : %v", p)
	}

	if r := b.json("clore_seance", map[string]any{"id": b.json("lire_fiche", map[string]any{"nom": "Séance 1"})["id"], "resume": "Fin.", "suivante": true}); r["suivante"] == nil {
		t.Fatalf("clore_seance : %v", r)
	}

	// dés : caché par défaut, formule refusée lisible
	if j := b.json("lancer_des", map[string]any{"formule": "2d6+1", "libelle": "Moral"}); j["cache"] != true || j["formule"] != "2d6 + 1" {
		t.Fatalf("lancer_des : %v", j)
	}
	b.outil("lancer_des", map[string]any{"formule": "beaucoup"}, true)
	if j := b.json("jets", nil); len(j["jets"].([]any)) != 1 {
		t.Fatalf("jets : %v", j)
	}

	// le journal porte l'auteur
	var journal []map[string]any
	_ = json.Unmarshal([]byte(b.outil("journal", map[string]any{"limite": 5}, false)), &journal)
	if len(journal) == 0 || !strings.Contains(fmt.Sprint(journal[0]), "claude") {
		t.Fatalf("journal : %v", journal)
	}

	// parcours : sans pack, rien à créer ; puis créer une voie, la lire, la modifier ; un doublon et
	// un type inconnu refusés
	b.outil("ecrire_element_parcours", map[string]any{"element": map[string]any{"type": "voie", "nom": "Voie du gué"}}, true)
	importerPackEssai(t, b)
	cree := b.json("ecrire_element_parcours", map[string]any{"element": map[string]any{"type": "voie", "nom": "Voie du gué",
		"rangs": []any{map[string]any{"nom": "Pas sûr", "texte": "Pied ferme."}}}})
	voie := cree["element"].(map[string]any)
	if voie["etiquette"] != "maison" {
		t.Fatalf("voie créée : %v", voie)
	}
	b.outil("ecrire_element_parcours", map[string]any{"element": map[string]any{"type": "voie", "nom": "Voie du gué"}}, true)
	b.outil("ecrire_element_parcours", map[string]any{"element": map[string]any{"type": "monstre", "nom": "X"}}, true)
	voie["etiquette"] = "officielle"
	b.json("ecrire_element_parcours", map[string]any{"id": voie["id"], "element": voie})
	if lu := b.json("element_parcours", map[string]any{"id": voie["id"]}); lu["element"].(map[string]any)["etiquette"] != "officielle" {
		t.Fatalf("element_parcours : %v", lu)
	}
	resume := b.json("elements_parcours", map[string]any{"q": "pas sur", "etiquette": "officielle"})
	if v := resume["elements"].([]any); len(v) != 1 || v[0].(map[string]any)["capacites"].([]any)[0] != "Pas sûr" {
		t.Fatalf("elements_parcours : %v", resume)
	}
	if v := b.json("elements_parcours", map[string]any{"etiquette": "maison"})["elements"].([]any); len(v) != 0 {
		t.Fatalf("filtre par étiquette : %v", v)
	}

	if j := b.json("nouveau_jour", nil); j["feuilles"] != float64(0) {
		t.Fatalf("nouveau_jour : %v", j)
	}

	// lectures sans argument : aucune ne doit échouer sur un univers presque vide
	for _, n := range []string{"statistiques", "chronologie", "partie_en_cours", "bestiaire", "combats", "liens_morts"} {
		b.outil(n, nil, false)
	}
	b.outil("graphe", map[string]any{"id": idPnj, "profondeur": 2}, false)
	b.outil("organigramme", map[string]any{"id": "abc"}, true)
}

func TestJetonInvalide(t *testing.T) {
	b := nouveau(t)
	b.mcp.api.Jeton = "faux"
	if e := b.outil("statistiques", nil, true); !strings.Contains(e, "401") {
		t.Fatalf("jeton invalide : %s", e)
	}
	b.mcp.api.Base = "http://127.0.0.1:1"
	if e := b.outil("statistiques", nil, true); !strings.Contains(e, "ne répond pas") {
		t.Fatalf("application éteinte : %s", e)
	}
}

func TestReponseCoupee(t *testing.T) {
	b := nouveau(t)
	o := &outil{Nom: "gros", Faire: func(*Client, arguments) (any, error) { return strings.Repeat("é", tailleMax+10), nil }}
	r := b.mcp.appeler(o, arguments{})
	txt := r["content"].([]map[string]any)[0]["text"].(string)
	if !strings.HasSuffix(txt, "affinez la demande, avec un filtre ou une limite)") || len([]rune(txt)) > tailleMax+100 {
		t.Fatalf("réponse non coupée : %d caractères", len([]rune(txt)))
	}
}

// Une fonctionnalité coupée dans l'univers : ses outils ne sont plus proposés, et s'ils sont appelés
// quand même, l'API les refuse.
func TestOutilsSelonFonctionnalites(t *testing.T) {
	b := nouveau(t)
	noms := func() map[string]bool {
		vus := map[string]bool{}
		for _, x := range b.rpc("tools/list", nil)["result"].(map[string]any)["tools"].([]any) {
			vus[x.(map[string]any)["name"].(string)] = true
		}
		return vus
	}
	if v := noms(); !v["lancer_des"] || !v["qui_sait_quoi"] {
		t.Fatalf("tout activé : %v", v)
	}
	if _, err := b.st.ReglerFonctionnalites(map[string]bool{"des": false, "secrets": false}, "test"); err != nil {
		t.Fatal(err)
	}
	v := noms()
	for _, n := range []string{"lancer_des", "jets", "qui_sait_quoi", "reveler_secret"} {
		if v[n] {
			t.Fatalf("outil %s proposé, fonctionnalité coupée", n)
		}
	}
	if !v["chercher"] || !v["combats"] {
		t.Fatalf("outils du cœur ou d'une fonctionnalité active retirés : %v", v)
	}
	if e := b.outil("lancer_des", map[string]any{"formule": "1d6"}, true); !strings.Contains(e, "404") || !strings.Contains(e, "Dés virtuels") {
		t.Fatalf("outil appelé quand même : %s", e)
	}
}

// Le butin d'une rencontre au pot commun, puis le partage entre PJ, par les outils.
func TestPotCommun(t *testing.T) {
	b := nouveau(t)
	camp := b.json("creer_fiche", map[string]any{"type": "campagne", "nom": "Les Brumes"})["id"]
	pj := b.json("creer_fiche", map[string]any{"type": "pj", "nom": "Aldric", "data": map[string]any{"campagne": camp}})["id"]
	renc := b.json("creer_fiche", map[string]any{"type": "rencontre", "nom": "Pillards", "data": map[string]any{"campagne": camp,
		"butin_chiffre": map[string]any{"pieces": map[string]any{"po": 12}, "objets": []any{map[string]any{"nom": "Torche", "quantite": 2}}}}})["id"]
	if p := b.json("verser_butin", map[string]any{"id": renc}); p["pieces"].(map[string]any)["po"] != 12.0 {
		t.Fatalf("verser_butin : %v", p)
	}
	b.outil("verser_butin", map[string]any{"id": renc}, true) // déjà versé
	// une monnaie que l'univers n'a pas est refusée
	b.outil("ajouter_au_pot", map[string]any{"campagne": camp, "pieces": map[string]any{"ambre": 1}}, true)
	if x := b.json("pot_commun", map[string]any{"campagne": camp}); len(x["monnaies"].([]any)) != 3 {
		t.Fatalf("monnaies : %v", x["monnaies"])
	}
	if p := b.json("ajouter_au_pot", map[string]any{"campagne": camp, "pieces": map[string]any{"pa": 4}, "libelle": "Prime"}); p["pieces"].(map[string]any)["pa"] != 4.0 {
		t.Fatalf("ajouter_au_pot : %v", p)
	}
	p := b.json("pot_commun", map[string]any{"campagne": camp})
	ligne := p["objets"].([]any)[0].(map[string]any)["id"]
	p = b.json("partager_pot", map[string]any{"campagne": camp, "pj": pj, "pieces": map[string]any{"po": 10}, "objets": []any{map[string]any{"ligne": ligne, "quantite": 1}}})
	if p["pieces"].(map[string]any)["po"] != 2.0 {
		t.Fatalf("partager_pot : %v", p)
	}
	var partage any
	for _, m := range p["historique"].([]any) {
		if m.(map[string]any)["genre"] == "partage" {
			partage = m.(map[string]any)["id"]
		}
	}
	if p = b.json("annuler_partage", map[string]any{"campagne": camp, "partage": partage}); p["pieces"].(map[string]any)["po"] != 12.0 {
		t.Fatalf("annuler_partage : %v", p)
	}
	if p = b.json("retirer_du_pot", map[string]any{"campagne": camp, "pieces": map[string]any{"po": 2}}); p["pieces"].(map[string]any)["po"] != 10.0 {
		t.Fatalf("retirer_du_pot : %v", p)
	}
	// une proposition (faite par l'API) se refuse
	if _, err := b.mcp.api.appel("POST", fmt.Sprintf("/api/campagnes/%v/pot/propositions", camp), nil, map[string]any{"pj": pj, "pieces": map[string]any{"po": 1}}); err != nil {
		t.Fatal(err)
	}
	p = b.json("pot_commun", map[string]any{"campagne": camp})
	n := p["propositions"].([]any)[0].(map[string]any)["id"]
	if p = b.json("traiter_partage", map[string]any{"campagne": camp, "proposition": n, "decision": "refuser"}); len(p["propositions"].([]any)) != 0 {
		t.Fatalf("traiter_partage : %v", p)
	}
	b.outil("traiter_partage", map[string]any{"campagne": camp, "proposition": n, "decision": "oublier"}, true)
}

// avancer_temps : la date de la campagne avance au calendrier du monde ; sans date actuelle, un refus
// clair ; un combat en cours de la campagne arrête l'outil tant que le MJ n'a pas confirmé.
func TestAvancerTemps(t *testing.T) {
	b := nouveau(t)
	sans := b.json("creer_fiche", map[string]any{"type": "campagne", "nom": "Sans date"})["id"]
	if txt := b.outil("avancer_temps", map[string]any{"campagne": sans, "jours": 1}, true); !strings.Contains(txt, "date actuelle") {
		t.Fatalf("sans date : %s", txt)
	}
	camp := b.json("creer_fiche", map[string]any{"type": "campagne", "nom": "Les Brumes",
		"data": map[string]any{"date_actuelle": map[string]any{"an": 1216, "mois": 1, "jour": 29}}})["id"]
	v := b.json("avancer_temps", map[string]any{"campagne": camp, "jours": 3})
	if d := v["apres"].(map[string]any); d["mois"] != 2.0 || d["jour"] != 2.0 {
		t.Fatalf("avancer_temps : %v", v)
	}
	// un combat en cours de la campagne (aucun outil n'en lance : il est rangé directement)
	if _, err := b.st.CreerDoc("combats", []byte(fmt.Sprintf(`{"nom":"Au gué","campagne":%v}`, camp)), "Au gué", "essai"); err != nil {
		t.Fatal(err)
	}
	if txt := b.outil("avancer_temps", map[string]any{"campagne": camp, "jours": 1}, true); !strings.Contains(txt, "combat") {
		t.Fatalf("combat en cours : %s", txt)
	}
	if v := b.json("avancer_temps", map[string]any{"campagne": camp, "jours": 1, "confirmer": true}); v["apres"].(map[string]any)["jour"] != 3.0 {
		t.Fatalf("confirmé : %v", v)
	}
}

// Les effets par les outils : poser un effet sur un PJ, le lire avec ce qu'il peut utiliser,
// l'arrêter ; les propositions des joueurs se lisent, aucun outil ne les tranche ; coupées avec
// les feuilles.
func TestEffetsOutils(t *testing.T) {
	b := nouveau(t)
	importerFeuilleEssai(t, b)
	pj := b.json("creer_fiche", map[string]any{"type": "pj", "nom": "Aldric"})["id"]
	b.json("modifier_feuille", map[string]any{"id": pj, "champs": map[string]any{"ressources": map[string]any{"pv": map[string]any{"actuel": nil, "max": 20}}, "inventaire": []any{map[string]any{"nom": "Fiole d'ambre", "quantite": 2,
		"utilisation": map[string]any{"conso": "exemplaire", "effet": map[string]any{"immediat": []any{map[string]any{"cible": "pv", "formule": "1d4"}}}}}}}})
	f := b.json("poser_effet", map[string]any{"id": pj, "origine": "Sève claire",
		"effet": map[string]any{"bonus": []any{map[string]any{"cible": "v.garde", "valeur": 2}}, "duree": map[string]any{"genre": "jour"}}})
	if l, _ := f["effets_actifs"].([]any); len(l) != 1 {
		t.Fatalf("poser_effet : %v", f["effets_actifs"])
	}
	b.outil("poser_effet", map[string]any{"id": pj, "origine": "Vide", "effet": map[string]any{"immediat": []any{map[string]any{"cible": "pv", "formule": "3"}}}}, true)
	e := b.json("effets_actifs", map[string]any{"nom": "Aldric"})
	actifs, _ := e["effets_actifs"].([]any)
	utilisables, _ := e["utilisables"].([]any)
	if len(actifs) != 1 || len(utilisables) != 1 || utilisables[0].(map[string]any)["nom"] != "Fiole d'ambre" {
		t.Fatalf("effets_actifs : %v", e)
	}
	n := actifs[0].(map[string]any)["id"]
	if f := b.json("arreter_effet", map[string]any{"id": pj, "effet": n}); f["effets_actifs"] != nil {
		t.Fatalf("arreter_effet : %v", f["effets_actifs"])
	}
	b.outil("arreter_effet", map[string]any{"id": pj, "effet": n}, true) // plus actif
	if p := b.json("propositions_en_attente", nil); p["propositions"] == nil {
		t.Fatalf("propositions_en_attente : %v", p)
	}
	// une proposition du joueur (faite par l'API) : en attente, puis refusée par le MJ, elle n'y est plus
	if _, err := b.mcp.api.appel("POST", fmt.Sprintf("/api/joueur/pj/%v/utiliser", pj), nil, map[string]any{"source": "ligne:1", "jets": []int{3}}); err != nil {
		t.Fatal(err)
	}
	if l, _ := b.json("propositions_en_attente", nil)["propositions"].([]any); len(l) != 1 {
		t.Fatalf("propositions_en_attente : %v", l)
	}
	e = b.json("effets_actifs", map[string]any{"id": pj})
	attente, _ := e["propositions_en_attente"].([]any)
	if len(attente) != 1 {
		t.Fatalf("effets_actifs, proposition en attente : %v", e)
	}
	np := attente[0].(map[string]any)["id"]
	if _, err := b.mcp.api.appel("POST", fmt.Sprintf("/api/feuilles/%v/propositions/%v/refuser", pj, np), nil, map[string]any{"motif": "Pas maintenant"}); err != nil {
		t.Fatal(err)
	}
	if e = b.json("effets_actifs", map[string]any{"id": pj}); e["propositions_en_attente"] != nil {
		t.Fatalf("proposition refusée encore en attente : %v", e)
	}
	// aucun outil ne valide ni ne refuse une proposition d'utilisation
	for _, x := range b.rpc("tools/list", nil)["result"].(map[string]any)["tools"].([]any) {
		nom := x.(map[string]any)["name"].(string)
		if strings.Contains(nom, "valider") || strings.Contains(nom, "utiliser") || (strings.Contains(nom, "proposition") && nom != "propositions_en_attente") {
			t.Fatalf("outil qui tranche à la place du MJ : %s", nom)
		}
	}
	if _, err := b.st.ReglerFonctionnalites(map[string]bool{"feuilles": false}, "test"); err != nil {
		t.Fatal(err)
	}
	for _, x := range b.rpc("tools/list", nil)["result"].(map[string]any)["tools"].([]any) {
		if nom := x.(map[string]any)["name"].(string); nom == "effets_actifs" || nom == "poser_effet" || nom == "arreter_effet" || nom == "propositions_en_attente" {
			t.Fatalf("outil %s proposé, feuilles coupées", nom)
		}
	}
}

func toJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// importerFeuilleEssai : un pack inventé avec une petite feuille.
func importerFeuilleEssai(t *testing.T, b *banc) {
	t.Helper()
	p, err := pack.Lire([]byte(`{"format":"cof-dm-pack","version":1,"cle":"essai","titre":"Essai",
		"caracteristiques":[{"cle":"vif","nom":"Vif"}],
		"ressources":[{"cle":"pv","nom":"PV","role":"vie","max_saisi":true},{"cle":"pr","nom":"PR","max_saisi":true}],
		"champs":[{"cle":"dv","nom":"Dé","genre":"de","defaut":"d6"}],
		"derivees":[{"cle":"garde","nom":"Garde","formule":"carac.vif"}],
		"repos":[{"cle":"halte","nom":"Halte","cout":{"pr":"1"},"rend":{"pv":"de_lance"},"de":"champ.dv"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.st.ImporterPack(p, true, "test"); err != nil {
		t.Fatal(err)
	}
}

// importerPackEssai : un pack inventé, sans feuille : des voies seulement.
func importerPackEssai(t *testing.T, b *banc) {
	t.Helper()
	p, err := pack.Lire([]byte(`{"format":"cof-dm-pack","version":1,"cle":"essai","titre":"Essai",
		"parcours":{"types":[{"cle":"voie","nom":"Voie","rang_max":5,"plusieurs":true}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.st.ImporterPack(p, false, "test"); err != nil {
		t.Fatal(err)
	}
}
