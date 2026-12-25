package serveur

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/comptes"
	"github.com/Tchyze/cof_dm/internal/fiches"
)

// La feuille suit le pack système : repos, champs réservés au MJ, compétences, voies libres, pack
// d'un autre système, pack retiré. Règles inventées pour ces tests.

// joueurDe crée le compte « joueuse », qui joue le PJ pj.
func joueurDe(t *testing.T, b *banc, reg *comptes.Registre, pj float64) func(*http.Request) {
	t.Helper()
	if _, err := reg.Creer("joueuse", mdpEssai("joueuse"), false); err != nil {
		t.Fatal(err)
	}
	reg.Modifier("joueuse", func(c *comptes.Compte) error {
		c.Admis = append(c.Admis, b.s.store.ID())
		c.Roles[b.s.store.ID()] = comptes.Joueur
		c.Persos[b.s.store.ID()] = int64(pj)
		return nil
	})
	return b.connecter("joueuse")
}

// pjPartage : un PJ créé et partagé par le MJ d'un serveur.
func pjPartage(t *testing.T, b *banc, mj func(*http.Request), nom string) float64 {
	t.Helper()
	c, v, _ := b.proxy("POST", "/api/entites", map[string]any{"type": "pj", "nom": nom, "data": map[string]any{"statut": "actif"}}, mj)
	if c != 201 {
		t.Fatalf("PJ : %d %v", c, v)
	}
	b.proxy("POST", fmt.Sprintf("/api/entites/%v/partage", v["id"]), map[string]any{"partage": true}, mj)
	return v["id"].(float64)
}

var reglesHalte = packEssai(`{"champs":[{"cle":"dv","nom":"Dé","genre":"de","defaut":"d8"},{"cle":"carac_magie","nom":"Magie","genre":"carac"}],
 "repos":[{"cle":"halte","nom":"Halte","cout":{"pr":"1"},"rend":{"pv":"de_lance"},"de":"champ.dv"}]}`)

func TestReposDroits(t *testing.T) {
	b, reg := bancServeur(t)
	mj, audit := b.connecter("meneur"), b.connecter("audit")
	if c, v, _ := b.proxy("POST", "/api/pack/import", json.RawMessage(reglesHalte), mj); c != 200 {
		t.Fatalf("pack : %d %v", c, v)
	}
	pj, autre := pjPartage(t, b, mj, "Aldric"), pjPartage(t, b, mj, "Brune")
	feuille := map[string]any{"ressources": map[string]any{"pv": jauge(30, 1), "pr": jauge(20, 20)},
		"inventaire": []any{map[string]any{"nom": "Sifflet", "quantite": 1, "utilisation": map[string]any{"conso": "charges",
			"charges": map[string]any{"restantes": 0, "max": 3, "recharge": "repos:halte"},
			"effet":   map[string]any{"immediat": []any{map[string]any{"cible": "pv", "formule": "1"}}}}}}}
	for _, id := range []float64{pj, autre} {
		if c, v, _ := b.proxy("PUT", fmt.Sprintf("/api/entites/%v/feuille", id), feuille, mj); c != 200 {
			t.Fatalf("feuille : %d %v", c, v)
		}
	}
	for nom, valeur := range map[string]int{"Sève claire": 1, "Brume de cendre": -1} {
		if c, v, _ := b.proxy("POST", fmt.Sprintf("/api/feuilles/%v/effets", pj), map[string]any{"origine": nom, "effet": map[string]any{
			"bonus": []any{map[string]any{"cible": "v.defense", "valeur": valeur}}, "duree": map[string]any{"genre": "repos", "repos": "halte"}}}, mj); c != 200 {
			t.Fatalf("effet : %d %v", c, v)
		}
	}
	joueuse := joueurDe(t, b, reg, pj)
	uj, umj := fmt.Sprintf("/api/joueur/pj/%v/repos", pj), fmt.Sprintf("/api/feuilles/%v/repos", pj)
	halte := map[string]any{"cle": "halte", "de": 3}
	if c, _, _ := b.proxy("POST", uj, halte, joueuse); c != 403 {
		t.Fatalf("repos, édition fermée : %d", c)
	}
	b.proxy("PUT", "/api/joueurs/edition", map[string]any{"active": true}, mj)
	for _, u := range []string{uj, umj} {
		if c, _, _ := b.proxy("POST", u, halte, audit); c != 403 {
			t.Fatalf("repos par l'auditeur (%s) : %d", u, c)
		}
	}
	if c, _, _ := b.proxy("POST", umj, halte, joueuse); c != 403 {
		t.Fatalf("route du MJ prise par le joueur : %d", c)
	}
	if c, _, _ := b.proxy("POST", fmt.Sprintf("/api/joueur/pj/%v/repos", autre), halte, joueuse); c != 404 {
		t.Fatalf("repos du PJ d'un autre : %d", c)
	}
	for _, de := range []int{0, 9} {
		if c, v, _ := b.proxy("POST", uj, map[string]any{"cle": "halte", "de": de}, joueuse); c != 422 {
			t.Fatalf("dé %d : %d %v", de, c, v)
		}
	}
	// le joueur : 3 PV rendus, l'effet bénéfique fini, le malus et les charges intacts
	c, v, _ := b.proxy("POST", uj, halte, joueuse)
	if c != 200 || res(v, "pv", "actuel") != float64(4) || res(v, "pr", "actuel") != float64(19) {
		t.Fatalf("repos du joueur : %d %v", c, v)
	}
	if l := toJSON(v["effets_actifs"]); strings.Contains(l, "Sève claire") || !strings.Contains(l, "Brume de cendre") {
		t.Fatalf("effets après le repos du joueur : %s", l)
	}
	if !strings.Contains(toJSON(v["inventaire"]), `"restantes":0`) {
		t.Fatalf("objet rechargé par le joueur : %v", v["inventaire"])
	}
	// sans dé saisi, le serveur lance : le gain reste dans les bornes du dé
	c, v, _ = b.proxy("POST", umj, map[string]any{"cle": "halte"}, mj)
	if n, _ := res(v, "pv", "actuel").(float64); c != 200 || n < 5 || n > 12 {
		t.Fatalf("repos du MJ, dé lancé : %d %v", c, res(v, "pv", "actuel"))
	}
	if l := toJSON(v["effets_actifs"]); strings.Contains(l, "Brume de cendre") || !strings.Contains(toJSON(v["inventaire"]), `"restantes":3`) {
		t.Fatalf("repos du MJ : %s %v", l, v["inventaire"])
	}
	// fonctionnalité « feuilles » coupée : plus de repos, ni au joueur ni au MJ
	b.proxy("PUT", "/api/fonctionnalites", map[string]any{"feuilles": false}, mj)
	if c, _, _ := b.proxy("POST", uj, halte, joueuse); c != 404 {
		t.Fatalf("repos du joueur, feuilles coupées : %d", c)
	}
	if c, _, _ := b.proxy("POST", umj, halte, mj); c != 404 {
		t.Fatalf("repos du MJ, feuilles coupées : %d", c)
	}
}

// La page libre : mêmes droits que pour un compte.
func TestReposPageLibre(t *testing.T) {
	b, _ := bancReseau(t)
	if c, v := b.local("POST", "/api/pack/import", reglesHalte); c != 200 {
		t.Fatalf("pack : %d %v", c, v)
	}
	pj := b.fiche("pj", "Aldric", map[string]any{"statut": "actif"})
	pnj := b.fiche("pnj", "Gautier", nil)
	b.local("PUT", fmt.Sprintf("/api/entites/%v/feuille", pj), map[string]any{"ressources": map[string]any{"pv": jauge(30, 1), "pr": jauge(4, 4)}})
	b.local("POST", "/api/acces/joueurs", map[string]any{"active": true})
	uj := fmt.Sprintf("/api/joueur/pj/%v/repos", pj)
	halte := map[string]any{"cle": "halte", "de": 2}
	if c, corps := b.joueurLibre("POST", uj, halte, true); c != 403 {
		t.Fatalf("repos, édition fermée : %d %s", c, corps)
	}
	b.local("PUT", "/api/joueurs/edition", map[string]any{"active": true})
	if c, _ := b.joueurLibre("POST", fmt.Sprintf("/api/feuilles/%v/repos", pj), halte, true); c != 401 {
		t.Fatalf("route du MJ depuis la page libre : %d", c)
	}
	if c, _ := b.joueurLibre("POST", fmt.Sprintf("/api/joueur/pj/%v/repos", pnj), halte, true); c != 404 {
		t.Fatalf("repos d'une fiche qui n'est pas un PJ : %d", c)
	}
	if c, corps := b.joueurLibre("POST", uj, halte, true); c != 200 || !strings.Contains(corps, `"actuel":3`) {
		t.Fatalf("repos : %d %s", c, corps)
	}
}

// Un champ « mj » du pack, et tout ce qui en dépend, ne parvient dans aucune réponse à un joueur ;
// son écriture de la feuille n'y perd ni n'y change rien.
func TestFeuilleChampMJSansFuite(t *testing.T) {
	regles := packEssai(`{"champs":[{"cle":"dv","nom":"Dé","genre":"de","defaut":"d8"},{"cle":"ombre","nom":"SECRET-OMBRE","genre":"nombre","mj":true},{"cle":"carac_magie","nom":"Magie","genre":"carac"}],
	 "derivees":[{"cle":"defense","nom":"DEF","formule":"10 + mod.dex","divers":true},{"cle":"initiative","nom":"Init","formule":"carac.dex","divers":true},
	  {"cle":"att_contact","nom":"Contact","formule":"niveau + mod.for","divers":true},{"cle":"att_distance","nom":"Distance","formule":"niveau + mod.dex","divers":true},
	  {"cle":"att_magie","nom":"Magie","formule":"niveau","divers":true},{"cle":"secrete","nom":"SECRET-DERIVEE","formule":"champ.ombre + 1"}],
	 "competences":[{"cle":"flair","nom":"SECRET-FLAIR","carac":"sag","base":"champ.ombre * 2"},{"cle":"guet","nom":"Guet","carac":"sag","base":"mod.sag"}],
	 "jets":[{"cle":"attaque","des":[{"nombre":"1","faces":"20"}],"modificateur":"bonus","seuil":"defense","opposition":{"jet":"garde","compare":["marge"]},
	   "paliers":[{"cle":"touche","si":"reussi","reussite":true,"rang":1},{"cle":"rate","si":"true","reussite":false,"rang":0}]},
	  {"cle":"garde","des":[{"nombre":"1","faces":"20"}],"seuil":"valeur","sens":"au_plus",
	   "paliers":[{"cle":"tient","si":"reussi","reussite":true,"rang":1},{"cle":"cede","si":"true","reussite":false,"rang":0}]},
	  {"cle":"sauve","des":[{"nombre":"1","faces":"20"}],"seuil":"difficulte"},
	  {"cle":"essai","des":[{"nombre":"1","faces":"20"}],"seuil":"0","paliers":[{"cle":"fait","nom":"Fait","si":"true","reussite":true,"rang":1,"table":"cachee",
	   "effets":[{"ressource":"pr","valeur":"-1","si":"total < 5544"},{"reserve":"sombre","valeur":"1"}]}]}],
	 "tests":[{"cle":"essai","nom":"Essai","jet":"essai","sur":"competences"}],
	 "tables":[{"cle":"cachee","nom":"SECRET-TABLE","des":"1d4","lignes":[{"a":4,"texte":"SECRET-LIGNE"}]},{"cle":"temps","nom":"Le temps","des":"1d4","joueurs":true,"lignes":[{"a":4,"texte":"Pluie","table":"cachee","degats":"1d2+3322"}]}],
	 "attaques":[{"cle":"contact","nom":"Contact","tables":{"touche":"cachee"},"jet":"attaque","bonus":"v.att_contact","contre":"cible.champ.ombre + 3","degats_jet":"max(0, ecart) + 4321",
	  "ressource_si":{"ressource":"pr","si":"degats < 5533"},"effets":[{"qui":"cible","ressource":"pr","valeur":"-6644"}],
	  "encaissement":{"nom":"SECRET-ENCAISSE","jet":"garde","valeur":"8","degats":"max(0, degats - 9911)"},
	  "defenses":[{"cle":"parade","nom":"SECRET-PARADE","valeur":"cible.v.defense + 8765"}]}],
	 "groupes":[{"cle":"melange","nom":"Mélange","cibles":["v.secrete","v.defense"]}],
	 "repos":[{"cle":"halte","nom":"Halte","cout":{"pr":"1"},"rend":{"pv":"de_lance + champ.ombre"},"de":"champ.dv"},{"cle":"cher","nom":"Cher","cout":{"pr":"champ.ombre"}}],
	 "progression":{"niveau_max":9,"gains":[{"cible":"ressource.pv.max","formule":"1 + champ.ombre"}]},
	 "valeurs_arme":[{"cle":"percement","nom":"Percement","genre":"nombre"}],
	 "combat":{"initiative_jet":{"jet":"essai"},"reserves":[{"cle":"sombre","nom":"SECRET-RESERVE","max":9}],"types_degats":[{"cle":"sel","nom":"Sel"},{"cle":"gel","nom":"Gel"}],"modes_degats":[{"cle":"amorti","nom":"Amorti","formule":"degats - valeur - 6543"}],
	   "sauvegardes":[{"cle":"plonger","nom":"Plonger","jet":"sauve"}]}}`)
	b, reg := bancServeur(t)
	mj := b.connecter("meneur")
	// une monnaie que le pack n'a plus : la joueuse n'en voit rien, et ne l'efface pas
	avec := strings.Replace(regles, `{`, `{"monnaies":[{"cle":"tresor_cache","nom":"Trésor","vaut":1}],`, 1)
	if c, v, _ := b.proxy("POST", "/api/pack/import", json.RawMessage(avec), mj); c != 200 {
		t.Fatalf("pack : %d %v", c, v)
	}
	// types et résistances : un bonus qui lit le champ réservé, un mode dont la formule ne sort pas
	if c, v, _ := b.proxy("POST", "/api/pack/parcours", map[string]any{"type": "voie", "nom": "Voie du givre", "rangs": []any{map[string]any{"nom": "Écorce",
		"bonus": []any{map[string]any{"cible": "resiste.sel.amorti", "valeur": "champ.ombre + 2"}, map[string]any{"cible": "resiste.gel.amorti", "valeur": "4"}},
		"action": map[string]any{"genre": "attaque", "degats": "1d6", "type_degats": "sel", "parts": []any{map[string]any{"dm": "1d4", "type_degats": "gel"}},
			"zone": map[string]any{"sauvegarde": "plonger", "difficulte": "10 + att.champ.ombre"}}}}}, mj); c != 201 {
		t.Fatalf("voie : %d %v", c, v)
	}
	pj := pjPartage(t, b, mj, "Aldric")
	u := fmt.Sprintf("/api/entites/%v/feuille", pj)
	bonus := func(n int) []any { return []any{map[string]any{"cible": "champ.ombre", "valeur": n}} }
	if c, v, _ := b.proxy("PUT", u, map[string]any{"champs": map[string]any{"ombre": 37}, "ressources": map[string]any{"pv": jauge(30, 1), "pr": jauge(4, 4)},
		"voies":       []any{map[string]any{"nom": "Voie du givre", "rang": 1}},
		"resistances": []any{map[string]any{"type": "gel", "mode": "amorti", "valeur": 1}},
		"bourse":      map[string]any{"tresor_cache": 7777},
		"attaques":    []any{map[string]any{"nom": "Gaule", "type": "contact", "dm": "1d6", "tables": map[string]string{"touche": "cachee"}, "valeurs_arme": map[string]int{"percement": 3}}},
		"inventaire": []any{map[string]any{"nom": "Bague", "porte": true, "emplacement": "anneau", "bonus": bonus(2),
			"utilisation": map[string]any{"conso": "illimite", "effet": map[string]any{"bonus": bonus(1), "duree": map[string]any{"genre": "main"}}}}}}, mj); c != 200 {
		t.Fatalf("feuille : %d %v", c, v)
	}
	if c, v, _ := b.proxy("POST", fmt.Sprintf("/api/feuilles/%v/effets", pj), map[string]any{"origine": "Voile",
		"effet": map[string]any{"bonus": bonus(1), "duree": map[string]any{"genre": "main"}}}, mj); c != 200 {
		t.Fatalf("effet : %d %v", c, v)
	}
	if c, v, _ := b.proxy("POST", "/api/pack/import?confirmer=1", json.RawMessage(regles), mj); c != 200 {
		t.Fatalf("pack sans la monnaie : %d %v", c, v)
	}
	// le MJ, lui, voit tout
	_, vmj, _ := b.proxy("GET", u, nil, mj)
	if x := toJSON(vmj); !strings.Contains(x, "SECRET-OMBRE") || !strings.Contains(x, "SECRET-DERIVEE") || !strings.Contains(x, "champ.ombre") {
		t.Fatalf("feuille du MJ : %s", x)
	}
	joueuse := joueurDe(t, b, reg, pj)
	b.proxy("PUT", "/api/joueurs/edition", map[string]any{"active": true}, mj)
	fuite := regexp.MustCompile(`SECRET-|\bombre\b|\bsecrete\b|\bflair\b|"reserve"|"defenses"|"degats_jet"|"zone"|tresor_cache|cachee|sombre|"effets":\[\{"(qui|ressource|reserve)|3322|5544|4321|7777|8765|6543|5533|6644|9911|encaisse|ressource_si|initiative_jet`)
	heures := regexp.MustCompile(`"(le|quand|modifie)":[0-9.e+]+`) // une heure peut contenir ces chiffres par hasard
	lire := func(quoi, methode, url string, corps any) map[string]any {
		t.Helper()
		c, v, _ := b.proxy(methode, url, corps, joueuse)
		if c != 200 {
			t.Fatalf("%s : %d %v", quoi, c, v)
		}
		if x := heures.ReplaceAllString(toJSON(v), ""); fuite.MatchString(x) {
			t.Errorf("%s : fuite « %s » : %s", quoi, fuite.FindString(x), x)
		}
		return v
	}
	v := lire("feuille lue", "GET", u, nil)
	// seul le total : ni le montant du champ réservé, ni sa source
	if x := toJSON(v["resistances_effectives"]); x != `[{"mode":"amorti","type":"sel","valeur":42},{"mode":"amorti","type":"gel","valeur":4}]` {
		t.Fatalf("résistances du joueur : %s", x)
	}
	if x := toJSON(v); strings.Contains(x, "+42") || strings.Contains(x, `"montant":42`) {
		t.Fatalf("détail d'une résistance réservée : %s", x)
	}
	lire("pack", "GET", "/api/pack", nil)
	lire("état de la page", "GET", "/api/joueur/etat", nil)
	lire("parcours", "GET", fmt.Sprintf("/api/pack/parcours?pj=%v", pj), nil)
	ligne := v["inventaire"].([]any)[0].(map[string]any)["id"]
	lire("utilisation en essai", "POST", fmt.Sprintf("/api/joueur/pj/%v/utiliser", pj), map[string]any{"source": fmt.Sprintf("ligne:%v", ligne), "essai": true})

	garde := func(quand string) {
		t.Helper()
		_, f, _ := b.proxy("GET", u, nil, mj)
		champs, _ := f["champs"].(map[string]any)
		if !strings.Contains(toJSON(f["bourse"]), `"tresor_cache":7777`) {
			t.Fatalf("%s : bourse %v", quand, f["bourse"])
		}
		if !strings.Contains(toJSON(f["attaques"]), `"touche":"cachee"`) && !strings.Contains(quand, "retiré") {
			t.Fatalf("%s : table de l'arme perdue : %v", quand, f["attaques"])
		}
		if !strings.Contains(toJSON(f["attaques"]), `"percement":3`) {
			t.Fatalf("%s : valeur d'arme perdue : %v", quand, f["attaques"])
		}
		inv := toJSON(f["inventaire"])
		if champs["ombre"] != float64(37) || !strings.Contains(inv, `"bonus":[{"cible":"champ.ombre","valeur":2}]`) ||
			!strings.Contains(toJSON(f["effets_actifs"]), "champ.ombre") {
			t.Fatalf("%s : %v %s %v", quand, champs, inv, f["effets_actifs"])
		}
	}
	lire("feuille renvoyée", "PUT", u, v)
	garde("après le renvoi du joueur")
	v = lire("feuille lue", "GET", u, nil)
	v["champs"].(map[string]any)["ombre"] = 99
	lire("feuille forcée", "PUT", u, v)
	garde("après une valeur envoyée par le joueur")

	lire("repos", "POST", fmt.Sprintf("/api/joueur/pj/%v/repos", pj), map[string]any{"cle": "halte", "de": 2})
	b.proxy("POST", fmt.Sprintf("/api/feuilles/%v/niveau/accorder", pj), map[string]any{"accorde": true}, mj)
	lire("niveau accordé", "POST", fmt.Sprintf("/api/joueur/pj/%v/niveau", pj), map[string]any{})
	garde("après le repos et la montée")

	// les textes rangés d'une utilisation, faite par le MJ ou proposée par la joueuse puis validée
	src := map[string]any{"source": fmt.Sprintf("ligne:%v", ligne)}
	if c, v, _ := b.proxy("POST", fmt.Sprintf("/api/feuilles/%v/utiliser", pj), map[string]any{"source": src["source"], "cumul": "cumuler"}, mj); c != 200 || !strings.Contains(toJSON(v["usages"]), "SECRET-OMBRE") {
		t.Fatalf("utilisation du MJ : %d %v", c, v["usages"])
	}
	lire("feuille après une utilisation", "GET", u, nil)
	p := lire("proposition", "POST", fmt.Sprintf("/api/joueur/pj/%v/utiliser", pj), src)["propositions"].([]any)
	n := p[len(p)-1].(map[string]any)["id"]
	if c, v, _ := b.proxy("POST", fmt.Sprintf("/api/feuilles/%v/propositions/%v/valider", pj, n), map[string]any{"cumul": "cumuler"}, mj); c != 200 {
		t.Fatalf("validation : %d %v", c, v)
	}
	lire("feuille après une proposition validée", "GET", u, nil)
	// un effet sur un groupe qui mêle une valeur réservée et une autre
	if c, v, _ := b.proxy("POST", fmt.Sprintf("/api/feuilles/%v/effets", pj), map[string]any{"origine": "Halo",
		"effet": map[string]any{"bonus": []any{map[string]any{"cible": "groupe.melange", "valeur": 1}}, "duree": map[string]any{"genre": "main"}}}, mj); c != 200 {
		t.Fatalf("effet de groupe : %d %v", c, v)
	}
	if x := toJSON(lire("feuille après un effet de groupe", "GET", u, nil)["effets_actifs"]); !strings.Contains(x, "groupe.melange") {
		t.Fatalf("l'effet de groupe doit rester visible : %s", x)
	}
	// un test du pack : ni la table, ni les effets, ni la réserve, ni une compétence réservée
	if c, v, _ := b.proxy("POST", fmt.Sprintf("/api/joueur/pj/%v/test", pj), map[string]any{"test": "essai", "competence": "guet"}, joueuse); c != 201 || fuite.MatchString(heures.ReplaceAllString(toJSON(v), "")) {
		t.Fatalf("test : %d %v", c, v)
	}
	if c, v, _ := b.proxy("POST", fmt.Sprintf("/api/joueur/pj/%v/test", pj), map[string]any{"test": "essai", "competence": "flair"}, joueuse); c != 422 || v["detail"] != msgReserve {
		t.Fatalf("compétence réservée : %d %v", c, v)
	}
	lire("jets", "GET", "/api/joueur/des", nil)
	// un refus ne dit rien non plus
	if c, v, _ := b.proxy("POST", fmt.Sprintf("/api/joueur/pj/%v/repos", pj), map[string]any{"cle": "cher"}, joueuse); c != 422 || v["detail"] != msgReserve {
		t.Fatalf("repos trop cher : %d %v", c, v)
	}
	// le pack resserre les bornes du champ : la joueuse écrit toujours sa feuille
	if c, v, _ := b.proxy("POST", "/api/pack/import", json.RawMessage(strings.Replace(regles, `"mj":true`, `"mj":true,"max":5`, 1)), mj); c != 200 {
		t.Fatalf("pack resserré : %d %v", c, v)
	}
	lire("feuille écrite, bornes resserrées", "PUT", u, lire("feuille lue", "GET", u, nil))
	garde("après un pack resserré")
	// pack remplacé, puis retiré : les valeurs restent rangées, et restent cachées
	autre := packEssai(`{"cle":"autre_jeu","titre":"Autre jeu"}`)
	if c, v, _ := b.proxy("POST", "/api/pack/import?confirmer=1", json.RawMessage(autre), mj); c != 200 {
		t.Fatalf("autre pack : %d %v", c, v)
	}
	lire("feuille écrite, pack remplacé", "PUT", u, lire("feuille, pack remplacé", "GET", u, nil))
	garde("après un pack remplacé")
	if c, v, _ := b.proxy("DELETE", "/api/pack?confirmer=1", nil, mj); c != 200 {
		t.Fatalf("pack retiré : %d %v", c, v)
	}
	lire("feuille écrite, pack retiré", "PUT", u, lire("feuille, pack retiré", "GET", u, nil))
	garde("après un pack retiré")
}

// Un bonus sur une valeur visible, mais dont la formule lit un champ réservé : la joueuse a le total,
// jamais le montant, ni par une voie, ni par un effet temporaire, ni par un effet sur l'arme.
func TestFeuilleBonusReserve(t *testing.T) {
	b, reg := bancServeur(t)
	mj := b.connecter("meneur")
	oui := func(quoi string, c int, v map[string]any) map[string]any {
		t.Helper()
		if c >= 300 {
			t.Fatalf("%s : %d %v", quoi, c, v)
		}
		return v
	}
	appel := func(methode, url string, corps any, qui func(*http.Request)) map[string]any {
		t.Helper()
		c, v, _ := b.proxy(methode, url, corps, qui)
		return oui(methode+" "+url, c, v)
	}
	appel("POST", "/api/pack/import", json.RawMessage(packEssai(`{"champs":[{"cle":"dv","nom":"Dé","genre":"de"},{"cle":"carac_magie","nom":"Magie","genre":"carac"},{"cle":"ombre","nom":"SECRET-OMBRE","genre":"nombre","mj":true}]}`)), mj)
	duree := map[string]any{"genre": "main"}
	appel("POST", "/api/pack/parcours", map[string]any{"type": "voie", "nom": "Voie du gué", "rangs": []any{
		map[string]any{"nom": "Peau", "bonus": []any{map[string]any{"cible": "v.defense", "valeur": "champ.ombre"}, map[string]any{"cible": "crit", "valeur": "-champ.ombre"}, map[string]any{"cible": "v.initiative", "valeur": "2"}}},
		map[string]any{"nom": "Élan", "effet": map[string]any{"duree": duree, "bonus": []any{
			map[string]any{"cible": "v.initiative", "valeur": "champ.ombre + 40"}, map[string]any{"cible": "arme.attaque", "valeur": "champ.ombre + 50"}, map[string]any{"cible": "degats", "valeur": "champ.ombre + 60"}}}}}}, mj)
	pj := pjPartage(t, b, mj, "Aldric")
	u := fmt.Sprintf("/api/entites/%v/feuille", pj)
	appel("PUT", u, map[string]any{"champs": map[string]any{"ombre": 37}, "ressources": vie(10), "voies": []any{map[string]any{"nom": "Voie du gué", "rang": 2}},
		"attaques": []any{map[string]any{"nom": "Gaule", "type": "contact", "dm": "1d6"}}}, mj)
	joueuse := joueurDe(t, b, reg, pj)
	montant := regexp.MustCompile(`"reserve"|SECRET-|bonus\.crit|"crit"[^:]|[^0-9.](37|77|87)[^0-9]|\+97 |"(bonus_temp|dm_temp|temp)":[^0n]`)
	// la voie seule
	if x := toJSON(appel("GET", u, nil, joueuse)); montant.MatchString(x) {
		t.Fatalf("fuite par la voie « %s » : %s", montant.FindString(x), x)
	}
	v := appel("POST", fmt.Sprintf("/api/feuilles/%v/utiliser", pj), map[string]any{"source": "capacite:" + fiches.CleCapacite("Voie du gué", 2), "arme": map[string]any{"nom": "Gaule"}}, mj)
	if x := toJSON(v); !strings.Contains(x, "77") || !strings.Contains(x, "87") || !strings.Contains(x, "97") {
		t.Fatalf("le MJ voit les montants : %s", x)
	}
	b.proxy("PUT", "/api/joueurs/edition", map[string]any{"active": true}, mj)
	for range 2 {
		v = appel("GET", u, nil, joueuse)
		if x := toJSON(v); montant.MatchString(x) {
			t.Fatalf("fuite « %s » : %s", montant.FindString(x), x)
		}
		if d, _ := val(v, "v.defense").(float64); d < 30 {
			t.Fatalf("défense : %v", d)
		}
		v = appel("PUT", u, v, joueuse) // l'écriture de la joueuse n'efface pas la marque
		if x := toJSON(v); montant.MatchString(x) {
			t.Fatalf("fuite après écriture « %s »", montant.FindString(x))
		}
	}
	if x := toJSON(appel("GET", u, nil, mj)); !strings.Contains(x, "77") || !strings.Contains(x, `"ombre":37`) {
		t.Fatalf("feuille du MJ après la joueuse : %s", x)
	}
}

// L'export Obsidian « joueurs » ne cite ni un champ réservé, ni ce qui en dépend.
func TestObsidianChampMJ(t *testing.T) {
	b := nouveau(t)
	poserPack(t, b, `{"champs":[{"cle":"dv","nom":"Dé","genre":"de"},{"cle":"carac_magie","nom":"Magie","genre":"carac"},{"cle":"ombre","nom":"SECRET-OMBRE","genre":"nombre","mj":true}]}`,
		`{"derivees":[{"cle":"defense","nom":"DEF","formule":"10 + mod.dex"},{"cle":"initiative","nom":"Init","formule":"carac.dex"},{"cle":"att_contact","nom":"Contact","formule":"niveau"},
		 {"cle":"att_distance","nom":"Distance","formule":"niveau"},{"cle":"att_magie","nom":"Magie","formule":"niveau"},{"cle":"secrete","nom":"SECRET-DERIVEE","formule":"champ.ombre + 1"}]}`)
	bonus := []any{map[string]any{"cible": "v.secrete", "valeur": 1}, map[string]any{"cible": "champ.ombre", "valeur": 1}, map[string]any{"cible": "v.defense", "valeur": 2}}
	o := b.fiche("objet", "Bague du passeur", map[string]any{"equipement": map[string]any{"emplacement": "anneau", "bonus": bonus,
		"utilisation": map[string]any{"conso": "illimite", "effet": map[string]any{"bonus": bonus, "duree": map[string]any{"genre": "main"}}}}})
	b.local("POST", fmt.Sprintf("/api/entites/%v/partage", o), map[string]any{"partage": true})
	lire := func(secrets string) string {
		t.Helper()
		return fmt.Sprint(zipObsidian(t, b, "/api/export/obsidian?secrets="+secrets))
	}
	if x := lire("1"); !strings.Contains(x, "SECRET-DERIVEE") || !strings.Contains(x, "SECRET-OMBRE") {
		t.Fatalf("export du MJ : %s", x)
	}
	if x := lire("0"); !strings.Contains(x, "Bague du passeur") || strings.Contains(x, "SECRET-") {
		t.Fatalf("export des joueurs : %s", x)
	}
}

// Le joueur lance ce dé : un pack ne peut pas le prendre dans un champ réservé au MJ.
func TestPackDeReserve(t *testing.T) {
	b := nouveau(t)
	c, v := b.local("POST", "/api/pack/import", strings.Replace(reglesHalte, `"genre":"de"`, `"genre":"de","mj":true`, 1))
	if c != 422 || !strings.Contains(fmt.Sprint(v), "réservé au MJ") {
		t.Fatalf("dé réservé : %d %v", c, v)
	}
}

// Le pack change en plein combat pour un autre système : le combat continue, et rien d'étranger ne
// s'écrit sur la feuille.
func TestCombatPackChange(t *testing.T) {
	b := nouveau(t)
	poserPack(t, b)
	pj := b.fiche("pj", "Aldric", map[string]any{"statut": "actif"})
	fu := fmt.Sprintf("/api/entites/%v/feuille", pj)
	if c, v := b.local("PUT", fu, map[string]any{"ressources": vie(10)}); c != 200 {
		t.Fatalf("feuille : %d %v", c, v)
	}
	c, v := b.local("POST", "/api/combats", map[string]any{"nom": "Au gué", "pj": []any{pj}})
	if c != 201 {
		t.Fatalf("combat : %d %v", c, v)
	}
	if c, x := b.local("POST", "/api/pack/import?confirmer=1", packEssai(`{"cle":"autre_jeu","caracteristiques":[{"cle":"force","nom":"Force"}],"champs":[],"derivees":[],"attaques":[],"jets":[],
		"ressources":[{"cle":"sang","nom":"Sang","role":"vie","defaut":5}]}`)); c != 200 {
		t.Fatalf("autre pack : %d %v", c, x)
	}
	u := fmt.Sprintf("/api/combats/%v", v["combat"].(map[string]any)["id"])
	_, x := b.local("GET", u, nil)
	c, x = b.local("POST", u+"/actions", map[string]any{"type": "pv", "id": cbts(x)["Aldric"]["id"], "sens": "degats", "valeur": 4})
	if c != 200 || cbts(x)["Aldric"]["pv"] != float64(6) {
		t.Fatalf("dégâts après le changement : %d %v", c, x)
	}
	if _, f := b.local("GET", fu, nil); res(f, "sang", "actuel") == float64(6) {
		t.Fatalf("PV de l'ancien système écrits sous la ressource du nouveau : %v", f["ressources"])
	}
}

// Un champ qui a un défaut : ce que pose le métier passe devant, même une fois la feuille écrite.
func TestFeuilleDefautEtMetier(t *testing.T) {
	b := nouveau(t)
	poserPack(t, b, `{"champs":[{"cle":"dv","nom":"Dé","genre":"de"},{"cle":"carac_magie","nom":"Magie","genre":"carac"},{"cle":"souffle","nom":"Souffle","genre":"nombre","defaut":3}],"parcours":{"types":[{"cle":"metier","nom":"Métier","champ_pj":"metier"}]}}`)
	if c, v := b.local("POST", "/api/pack/parcours", map[string]any{"type": "metier", "nom": "Passeur", "champs": map[string]any{"souffle": 7}}); c != 201 {
		t.Fatalf("métier : %d %v", c, v)
	}
	pj := b.fiche("pj", "Aldric", map[string]any{"profil": "Passeur"})
	u := fmt.Sprintf("/api/entites/%v/feuille", pj)
	b.local("PUT", u, map[string]any{"ressources": vie(10)})
	_, v := b.local("GET", u, nil)
	if x := v["champs_effectifs"].(map[string]any)["souffle"]; x != float64(7) {
		t.Fatalf("souffle : %v", x)
	}
}

// Les compétences du pack et celles ajoutées sur la feuille se rangent ; la valeur se calcule, un
// groupe du pack s'applique à un bonus d'objet.
func TestFeuilleCompetences(t *testing.T) {
	b := nouveau(t)
	poserPack(t, b, `{"competences":[{"cle":"grimpe","nom":"Grimpe","saisie":"points","base":"mod.for"},{"cle":"guet","nom":"Guet","saisie":"coche","base":"saisie * 5"}],
		"competences_libres":true,"groupes":[{"cle":"agilite","nom":"Agilité","cibles":["comp.grimpe","comp.guet"]}]}`)
	pj := b.fiche("pj", "Aldric", nil)
	u := fmt.Sprintf("/api/entites/%v/feuille", pj)
	c, v := b.local("PUT", u, map[string]any{"carac": map[string]any{"for": 14},
		"competences":        map[string]any{"grimpe": map[string]any{"points": 3}, "guet": map[string]any{"coche": true}},
		"competences_libres": []any{map[string]any{"nom": "Cuisine d'auberge", "valeur": 4}},
		"inventaire": []any{map[string]any{"nom": "Gants", "porte": true, "emplacement": "corps",
			"bonus": []any{map[string]any{"cible": "groupe.agilite", "valeur": 1}}}}})
	if c != 200 {
		t.Fatalf("feuille : %d %v", c, v)
	}
	_, v = b.local("GET", u, nil)
	comp, libres := toJSON(v["competences"]), toJSON(v["competences_libres"])
	if !strings.Contains(comp, `"grimpe":{"points":3}`) || !strings.Contains(comp, `"guet":{"coche":true}`) || !strings.Contains(libres, "Cuisine d'auberge") {
		t.Fatalf("rangées : %s %s", comp, libres)
	}
	if val(v, "comp.grimpe") != float64(3+2+1) || val(v, "comp.guet") != float64(5+1) {
		t.Fatalf("valeurs : %v %v", val(v, "comp.grimpe"), val(v, "comp.guet"))
	}
}

// Une voie libre, sans lien avec la bibliothèque ni texte de capacité, accepte un rang.
func TestFeuilleVoieLibreSansTexte(t *testing.T) {
	b := nouveau(t)
	poserPack(t, b)
	pj := b.fiche("pj", "Aldric", nil)
	c, v := b.local("PUT", fmt.Sprintf("/api/entites/%v/feuille", pj), map[string]any{"ressources": vie(10),
		"voies": []any{map[string]any{"nom": "Voie des haies", "rang": 1}}})
	if c != 200 || v["voies"].([]any)[0].(map[string]any)["rang"] != float64(1) {
		t.Fatalf("voie libre au rang 1 : %d %v", c, v)
	}
}

// Un système d'une autre famille : la feuille se calcule, et le combat s'ouvre.
func TestFeuilleAutreSysteme(t *testing.T) {
	b := nouveau(t)
	poserPack(t, b, `{"caracteristiques":[{"cle":"force","nom":"Force"},{"cle":"adresse","nom":"Adresse","mod":"valeur - 3"}],"champs":[],
		"derivees":[{"cle":"garde","nom":"Garde","formule":"7 + mod.adresse"}],"attaques":[],"jets":[]}`)
	pj := b.fiche("pj", "Aldric", map[string]any{"statut": "actif"})
	c, v := b.local("PUT", fmt.Sprintf("/api/entites/%v/feuille", pj), map[string]any{"carac": map[string]any{"force": 2, "adresse": 5}, "ressources": vie(10)})
	if c != 200 || v["chiffree"] != true || val(v, "v.garde") != float64(7+2) {
		t.Fatalf("feuille : %d %v", c, v)
	}
	if c, v := b.local("POST", "/api/combats", map[string]any{"nom": "Au gué", "pj": []any{pj}}); c != 201 || len(v["absents"].([]any)) != 0 {
		t.Fatalf("combat d'un autre système : %d %v", c, v)
	}
}

// Le pack retiré : les chiffres rangés restent et ne se saisissent plus.
func TestFeuillePackRetire(t *testing.T) {
	b := nouveau(t)
	poserPack(t, b)
	pj := b.fiche("pj", "Aldric", nil)
	u := fmt.Sprintf("/api/entites/%v/feuille", pj)
	if c, v := b.local("PUT", u, map[string]any{"carac": map[string]any{"for": 14}, "ressources": vie(21, 9)}); c != 200 {
		t.Fatalf("feuille : %d %v", c, v)
	}
	if c, v := b.local("DELETE", "/api/pack?confirmer=1", nil); c != 200 {
		t.Fatalf("retrait du pack : %d %v", c, v)
	}
	verifier := func(quand string, v map[string]any) {
		t.Helper()
		f, _ := v["carac"].(map[string]any)
		if v["chiffree"] != false || f["for"] != float64(14) || res(v, "pv", "max") != float64(21) || res(v, "pv", "actuel") != float64(9) || val(v, "mod.for") != float64(2) {
			t.Fatalf("%s : %v", quand, v)
		}
	}
	_, v := b.local("GET", u, nil)
	verifier("lue sans pack", v)
	v["carac"], v["ressources"], v["notes"] = map[string]any{"for": 3}, vie(99, 99), "note d'après"
	c, v := b.local("PUT", u, v)
	if c != 200 || v["notes"] != "note d'après" {
		t.Fatalf("écriture sans pack : %d %v", c, v)
	}
	_, v = b.local("GET", u, nil)
	verifier("après une écriture", v)
}
