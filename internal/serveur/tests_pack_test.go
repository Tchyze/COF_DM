package serveur

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

// packBrumes : le pack d'essai du dépôt, avec une compétence réservée au MJ en plus.
func packBrumes(t *testing.T) map[string]any {
	t.Helper()
	raw, err := os.ReadFile("../pack/testdata/brumes.json")
	if err != nil {
		t.Fatal(err)
	}
	var p map[string]any
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	p["champs"] = append(p["champs"].([]any), map[string]any{"cle": "ombre_mj", "nom": "SECRET-OMBRE", "genre": "nombre", "defaut": 0, "mj": true})
	p["competences"] = append(p["competences"].([]any), map[string]any{"cle": "flair", "nom": "SECRET-FLAIR", "carac": "acuite", "base": "champ.ombre_mj"})
	return p
}

type bancEssais struct {
	*banc
	t       *testing.T
	ael, bo float64
}

// bancDEssais : à la maison, page ouverte, deux PJ avec une feuille de brumes.json.
func bancDEssais(t *testing.T) bancEssais {
	b, _ := bancReseau(t)
	x := bancEssais{banc: b, t: t}
	if c, v := b.local("POST", "/api/pack/import", packBrumes(t)); c != 200 {
		t.Fatalf("pack : %d %v", c, v)
	}
	b.local("PUT", "/api/fonctionnalites", map[string]any{"feuilles": true, "page_joueurs": true, "des": true, "combat": true})
	b.local("POST", "/api/acces/joueurs", map[string]any{"active": true})
	x.ael, x.bo = b.fiche("pj", "Ael", map[string]any{"statut": "actif"}), b.fiche("pj", "Bo", map[string]any{"statut": "actif"})
	for _, id := range []float64{x.ael, x.bo} {
		if c, v := b.local("PUT", fmt.Sprintf("/api/entites/%v/feuille", id), feuilleBrumes()); c != 200 {
			t.Fatalf("feuille : %d %v", c, v)
		}
	}
	return x
}

func feuilleBrumes() map[string]any {
	return map[string]any{"carac": map[string]any{"vigueur": 10, "agilite": 10, "acuite": 5, "volonte": 10},
		"ressources":         map[string]any{"vie": jauge(20, 14), "veine": jauge(5, 2)},
		"competences_libres": []any{map[string]any{"nom": "Pêche", "valeur": 5}}}
}

func (b bancEssais) joueur(methode, url string, corps any, attendu int) (map[string]any, string) {
	b.t.Helper()
	b.s.debit.seaux = nil // la fréquence a son test
	c, brut := b.joueurLibre(methode, url, corps, true)
	if c != attendu {
		b.t.Fatalf("%s %s : %d %s", methode, url, c, brut)
	}
	var v map[string]any
	_ = json.Unmarshal([]byte(brut), &v)
	return v, brut
}

func (b bancEssais) mj(methode, url string, corps any, attendu int) map[string]any {
	b.t.Helper()
	b.s.debit.seaux = nil
	c, v := b.local(methode, url, corps)
	if c != attendu {
		b.t.Fatalf("MJ, %s %s : %d %v", methode, url, c, v)
	}
	return v
}

func (b bancEssais) veine(pj float64) any {
	v := b.mj("GET", fmt.Sprintf("/api/entites/%v/feuille", pj), nil, 200)
	return v["ressources"].(map[string]any)["veine"].(map[string]any)["actuel"]
}

func u(pj float64) string { return fmt.Sprintf("/api/joueur/pj/%v/test", pj) }

// Un joueur lance un test pour son PJ : public ; sa jauge ne bouge que si sa feuille est déverrouillée,
// sinon le MJ l'applique ; la réserve de la table est toujours au MJ.
func TestEssaiJoueur(t *testing.T) {
	b := bancDEssais(t)
	eclat := map[string]any{"test": "talent", "competence": "guet", "des": []int{3, 6, 3, 1}} // 3 lueurs, un écho
	v, brut := b.joueur("POST", u(b.ael), eclat, 201)
	test := v["test"].(map[string]any)
	if test["palier"] != "Éclat" || v["propose"] != true || test["effets"] != nil || b.veine(b.ael) != float64(2) {
		t.Fatalf("test, feuille verrouillée : %s ; veine %v", brut, b.veine(b.ael))
	}
	for _, x := range []string{`"prive"`, "eclats", "Coups d'éclat", "presages"} {
		if strings.Contains(brut, x) {
			t.Fatalf("le joueur reçoit « %s » : %s", x, brut)
		}
	}
	// le MJ voit ce qui attend, l'applique une fois
	l := b.mj("GET", "/api/des", nil, 200)["jets"].([]any)
	prive := l[len(l)-1].(map[string]any)["prive"].(map[string]any)
	if len(prive["effets"].([]any)) != 2 || prive["table"].(map[string]any)["cle"] != "eclats" {
		t.Fatalf("côté MJ : %v", prive)
	}
	appliquer := fmt.Sprintf("/api/tests/%v/effets", prive["essai"])
	b.mj("POST", appliquer, nil, 200)
	b.mj("POST", appliquer, nil, 409)
	if b.veine(b.ael) != float64(3) || b.s.store.Reserves()["presages"] != 1 {
		t.Fatalf("appliqué : veine %v, réserves %v", b.veine(b.ael), b.s.store.Reserves())
	}

	// feuille déverrouillée : sa jauge change seule, quand il a dit qu'il ne dépense plus ; la réserve attend
	b.mj("PUT", "/api/joueurs/edition", map[string]any{"active": true}, 200)
	v, _ = b.joueur("POST", u(b.ael), eclat, 201)
	if v["attend_fin"] != true || b.veine(b.ael) != float64(3) {
		t.Fatalf("avant la fin : %v", v)
	}
	v, _ = b.joueur("POST", u(b.ael), map[string]any{"essai": v["essai"], "depense": "fortune", "montant": 2}, 201)
	if b.veine(b.ael) != float64(2) || v["jet"].(map[string]any)["remplace"] == nil {
		t.Fatalf("dépense : veine %v, %v", b.veine(b.ael), v)
	}
	fini := map[string]any{"essai": v["essai"], "fin": true}
	b.joueur("POST", u(b.ael), fini, 201)
	b.joueur("POST", u(b.ael), fini, 201)
	if b.veine(b.ael) != float64(2) || b.s.store.Reserves()["presages"] != 1 {
		t.Fatalf("après la fin : veine %v, réserves %v", b.veine(b.ael), b.s.store.Reserves())
	}
	b.joueur("POST", u(b.ael), map[string]any{"essai": v["essai"], "depense": "fortune", "montant": 1}, 422)

	// le test d'un autre ne se reprend pas ; une compétence libre se teste ; un choix de dés attend
	b.joueur("POST", u(b.bo), fini, 404)
	b.joueur("POST", u(b.bo), map[string]any{"test": "talent", "competence": "Pêche", "des": []int{3, 1}}, 201)
	v, brut = b.joueur("POST", u(b.bo), map[string]any{"test": "souffle", "competence": "Pêche", "carac": "vigueur", "des": []int{1, 3, 4}}, 200)
	if v["attend"] != true || strings.Contains(brut, `"total"`) {
		t.Fatalf("choix de dés : %s", brut)
	}
	v, brut = b.joueur("POST", u(b.bo), map[string]any{"essai": v["essai"], "garde": []int{1, 2}}, 201)
	if x := v["test"].(map[string]any); x["total"] != float64(2) || x["juge"] != true || x["palier"] != nil || x["seuil"] != nil {
		t.Fatalf("difficulté jamais dite : le MJ tranche : %s", brut)
	}
}

// Ce qui est au MJ ne part pas : une compétence réservée, la difficulté et les réglages d'un test non
// public, un jet caché, une table cachée.
func TestEssaiSansFuite(t *testing.T) {
	b := bancDEssais(t)
	for _, comp := range []string{"flair", "SECRET-FLAIR"} {
		if _, brut := b.joueur("POST", u(b.ael), map[string]any{"test": "talent", "competence": comp}, 422); strings.Contains(brut, "Flair") || strings.Contains(brut, "champ.") {
			t.Fatalf("compétence réservée : %s", brut)
		}
	}
	// ce que le joueur ajoute à sa demande n'est pas cru
	_, brut := b.joueur("POST", u(b.ael), map[string]any{"test": "souffle", "competence": "guet", "carac": "vigueur", "valeur": 99, "difficulte": 1, "cache": true, "des": []int{3, 3, 3}}, 200)
	if strings.Contains(brut, "99") {
		t.Fatalf("valeur du joueur crue : %s", brut)
	}

	demander := func(public bool, plus map[string]any) float64 {
		d := map[string]any{"pj": []float64{b.ael}, "test": "talent", "competence": "guet", "public": public, "texte": "Vous guettez."}
		for k, x := range plus {
			d[k] = x
		}
		return b.mj("POST", "/api/tests/demandes", d, 201)["id"].(float64)
	}
	regle := map[string]any{"parametres": map[string]int{"obstacles": 7}}
	secret := demander(false, regle)
	v, brut := b.joueur("GET", fmt.Sprintf("/api/joueur/tests?pj=%v", b.ael), nil, 200)
	for _, x := range []string{"symb.", "max(", "res.", `"seuil"`, `"paliers"`, `"depenses"`, "eclats"} { // le jet, sans ses formules
		if strings.Contains(brut, x) {
			t.Fatalf("un jet livre « %s » : %s", x, brut)
		}
	}
	if brut = toJSON(v["demandes"]); !strings.Contains(brut, "Vous guettez") || strings.Contains(brut, "obstacles") || strings.Contains(brut, "7") {
		t.Fatalf("demande non publique : %s", brut)
	}
	if _, brut = b.joueur("GET", fmt.Sprintf("/api/joueur/tests?pj=%v", b.bo), nil, 200); strings.Contains(brut, "guettez") {
		t.Fatalf("demande d'un autre PJ : %s", brut)
	}
	b.joueur("POST", u(b.bo), map[string]any{"demande": secret}, 404)
	for n := 1; n < 12; n++ { // le nombre de vrais dés attendus ne se devine pas
		des := make([]int, n)
		for i := range des {
			des[i] = 1
		}
		if _, brut = b.joueur("POST", u(b.ael), map[string]any{"demande": secret, "des": des}, 422); !strings.Contains(brut, "sans le montrer") {
			t.Fatalf("%d dés : %s", n, brut)
		}
	}
	v, brut = b.joueur("POST", u(b.ael), map[string]any{"demande": secret}, 201)
	if x := v["test"].(map[string]any); x["juge"] != true || x["des"] != nil || x["total"] != nil || strings.Contains(brut, "resultats") || strings.Contains(brut, `"detail":"d`) {
		t.Fatalf("réglage non public : %s", brut)
	}
	b.joueur("POST", u(b.ael), map[string]any{"demande": secret}, 404) // une seule fois

	public := demander(true, regle)
	if _, brut = b.joueur("GET", fmt.Sprintf("/api/joueur/tests?pj=%v", b.ael), nil, 200); !strings.Contains(brut, `"obstacles":7`) {
		t.Fatalf("demande publique : %s", brut)
	}
	if v, _ = b.joueur("POST", u(b.ael), map[string]any{"demande": public}, 201); v["test"].(map[string]any)["palier"] == nil {
		t.Fatalf("demande publique lancée : %v", v)
	}
	// des dés à choisir montreraient le réglage
	b.mj("POST", "/api/tests/demandes", map[string]any{"pj": []float64{b.ael}, "test": "souffle", "competence": "guet", "carac": "vigueur", "divers": 2}, 422)

	b.mj("POST", "/api/tests", map[string]any{"pj": b.ael, "test": "talent", "competence": "guet", "cache": true}, 201)
	b.mj("POST", "/api/tests", map[string]any{"pj": b.ael, "test": "talent", "competence": "flair"}, 201)
	b.mj("POST", "/api/tables/eclats", map[string]any{"total": 6}, 201)
	r := b.mj("POST", "/api/tables/meteo", map[string]any{"total": 9}, 201)
	if r["tirage"].(map[string]any)["suite"] == nil {
		t.Fatalf("table : %v", r)
	}
	_, brut = b.joueur("GET", "/api/joueur/des", nil, 200)
	for _, x := range []string{`"prive"`, "FLAIR", "Coups d'éclat", "porte deux fois", "bruits", "obstacles"} {
		if strings.Contains(brut, x) {
			t.Fatalf("les joueurs reçoivent « %s » : %s", x, brut)
		}
	}
	if !strings.Contains(brut, "Brume épaisse") {
		t.Fatalf("table montrée : %s", brut)
	}
	for _, x := range []string{"/api/tests/demandes", "/api/reserves"} {
		if c, _ := b.joueurLibre("GET", x, nil, true); c != 401 {
			t.Fatalf("GET %s par un joueur : %d", x, c)
		}
	}
	// page fermée, dés coupés : plus rien
	b.mj("PUT", "/api/fonctionnalites", map[string]any{"des": false}, 200)
	b.joueur("POST", u(b.ael), map[string]any{"test": "talent", "competence": "guet"}, 404)
	b.mj("PUT", "/api/fonctionnalites", map[string]any{"des": true}, 200)
	b.mj("POST", "/api/acces/joueurs", map[string]any{"active": false}, 200)
	b.joueur("POST", u(b.ael), map[string]any{"test": "talent", "competence": "guet"}, 401)
}

// Un test de joueur ne touche jamais un combat en cours, même feuille déverrouillée.
func TestEssaiHorsCombat(t *testing.T) {
	b := bancDEssais(t)
	b.mj("PUT", "/api/joueurs/edition", map[string]any{"active": true}, 200)
	v := b.mj("POST", "/api/combats", map[string]any{"nom": "Au gué"}, 201)
	combat := fmt.Sprintf("/api/combats/%v", idLance(v))
	b.mj("POST", combat+"/actions", map[string]any{"type": "ajouter", "kind": "pj", "ref_id": b.ael}, 200)
	avant := toJSON(b.mj("GET", combat, nil, 200))
	v, brut := b.joueur("POST", u(b.ael), map[string]any{"test": "talent", "competence": "guet", "des": []int{3, 6, 3, 1}}, 201)
	if v["propose"] != true || v["test"].(map[string]any)["permises"] != nil || b.veine(b.ael) != float64(2) {
		t.Fatalf("en combat : %s", brut)
	}
	b.joueur("POST", u(b.ael), map[string]any{"essai": v["essai"], "depense": "fortune", "montant": 1}, 422)
	if apres := toJSON(b.mj("GET", combat, nil, 200)); apres != avant {
		t.Fatalf("le combat a bougé :\n%s\n%s", avant, apres)
	}
}

// La fréquence des tests est celle des dés.
func TestEssaiLimite(t *testing.T) {
	b := bancDEssais(t)
	b.s.debit.seaux = nil
	for i := 0; ; i++ {
		c, brut := b.joueurLibre("POST", u(b.ael), map[string]any{"test": "talent", "competence": "guet"}, true)
		if c == 429 {
			return
		}
		if c != 201 || i > 200 {
			t.Fatalf("essai %d : %d %s", i, c, brut)
		}
	}
}

// Sur un serveur, un joueur ne lance que pour son PJ.
func TestEssaiCompteJoueur(t *testing.T) {
	b, reg := bancServeur(t)
	mj := b.connecter("meneur")
	if c, v, _ := b.proxy("POST", "/api/pack/import", packBrumes(t), mj); c != 200 {
		t.Fatalf("pack : %d %v", c, v)
	}
	ael, bo := pjPartage(t, b, mj, "Ael"), pjPartage(t, b, mj, "Bo")
	for _, id := range []float64{ael, bo} {
		b.proxy("PUT", fmt.Sprintf("/api/entites/%v/feuille", id), feuilleBrumes(), mj)
	}
	joueuse := joueurDe(t, b, reg, ael)
	corps := map[string]any{"test": "talent", "competence": "guet"}
	if c, v, _ := b.proxy("POST", u(ael), corps, joueuse); c != 201 {
		t.Fatalf("son PJ : %d %v", c, v)
	}
	if c, _, _ := b.proxy("POST", u(bo), corps, joueuse); c != 404 {
		t.Fatalf("le PJ d'un autre : %d", c)
	}
	b.proxy("POST", "/api/tests/demandes", map[string]any{"pj": []float64{bo}, "test": "talent", "competence": "guet", "texte": "Pour Bo"}, mj)
	if c, v, _ := b.proxy("GET", fmt.Sprintf("/api/joueur/tests?pj=%v", bo), nil, joueuse); c != 200 || strings.Contains(toJSON(v), "Pour Bo") {
		t.Fatalf("demande faite à un autre : %d %v", c, v)
	}
	for _, x := range [][2]string{{"POST", "/api/tests"}, {"POST", "/api/tests/1/effets"}, {"GET", "/api/tests/demandes"}, {"POST", "/api/tests/demandes"}, {"POST", "/api/tables/meteo"}, {"GET", "/api/reserves"}, {"POST", "/api/reserves"}} {
		if c, _, _ := b.proxy(x[0], x[1], corps, joueuse); c != 403 {
			t.Fatalf("%s %s par une joueuse : %d", x[0], x[1], c)
		}
	}
	audit := b.connecter("audit")
	if c, _, _ := b.proxy("POST", "/api/reserves", map[string]any{"zero": true}, audit); c != 403 {
		t.Fatalf("auditeur qui écrit : %d", c)
	}
}

// Les réserves de la table : bornées, remises à zéro d'un geste, rendues par « Annuler », et les joueurs
// ne voient que les visibles.
// Un résultat du jet qui recopie un champ réservé au MJ ne part ni en réponse, ni avec les jets de la table.
func TestEssaiResultatReserve(t *testing.T) {
	b := bancDEssais(t)
	p := packBrumes(t)
	for _, x := range p["jets"].([]any) {
		if j := x.(map[string]any); j["cle"] == "epreuve" {
			j["resultats"] = append(j["resultats"].([]any), map[string]any{"cle": "poids", "nom": "Poids", "formule": "champ.ombre_mj + 0"})
		}
	}
	b.mj("POST", "/api/pack/import", p, 200)
	f := feuilleBrumes()
	f["champs"] = map[string]any{"ombre_mj": 7341}
	b.mj("PUT", fmt.Sprintf("/api/entites/%v/feuille", b.ael), f, 200)
	_, brut := b.joueur("POST", u(b.ael), map[string]any{"test": "talent", "competence": "guet"}, 201)
	_, jets := b.joueur("GET", "/api/joueur/des", nil, 200)
	if strings.Contains(brut+jets, "7341") || strings.Contains(brut+jets, "Poids") {
		t.Fatalf("champ réservé : %s %s", brut, jets)
	}
	if brut = toJSON(b.mj("GET", "/api/des", nil, 200)); !strings.Contains(brut, "Poids 7341") {
		t.Fatalf("le MJ ne le voit pas : %s", brut)
	}
}

// Un dé que le pack n'a pas est refusé à la saisie d'une arme ; ce qui était déjà rangé reste.
func TestDeInconnuSurUneArme(t *testing.T) {
	b := bancDEssais(t)
	url := fmt.Sprintf("/api/entites/%v/feuille", b.ael)
	f := feuilleBrumes()
	f["attaques"] = []any{map[string]any{"nom": "Lame", "dm": "2dinconnu"}}
	b.mj("PUT", url, f, 422)
	f["attaques"] = []any{map[string]any{"nom": "Lame", "dm": "selon la lune"}}
	b.mj("PUT", url, f, 200)
	arme := func(dm string) map[string]any {
		return map[string]any{"type": "objet", "nom": "Lame " + dm, "data": map[string]any{"equipement": map[string]any{"arme": map[string]any{"dm": dm}}}}
	}
	b.mj("POST", "/api/entites", arme("2dinconnu"), 422)
	b.mj("POST", "/api/entites", arme("1dveille"), 422) // son symbole « Écho » n'a pas de valeur
	b.mj("POST", "/api/entites", arme("1d8"), 201)
}

// Copie reliée : serveur coupé, une réserve et une demande ne changent pas ici ; un test lancé ici y garde
// sa suite, et celle d'un essai du serveur n'en touche pas un autre.
func TestEssaisServeurCoupe(t *testing.T) {
	d := nouveauBancDirect(t)
	bureau := func(attendu int, m, url string, corps any) map[string]any {
		t.Helper()
		c, v := d.b.local(m, url, corps)
		if c != attendu {
			t.Fatalf("bureau %s %s : %d %v", m, url, c, v)
		}
		return v
	}
	bureau(200, "POST", "/api/pack/import", packBrumes(t))
	pj := int64(bureau(201, "POST", "/api/entites", map[string]any{"type": "pj", "nom": "Ael"})["id"].(float64))
	bureau(200, "PUT", fmt.Sprintf("/api/entites/%v/feuille", pj), feuilleBrumes())
	if _, err := d.b.a.echanger(); err != nil {
		t.Fatal(err)
	}
	lancer := map[string]any{"pj": pj, "test": "talent", "competence": "guet", "des": []int{3, 6, 3, 1}}
	essai := func(v map[string]any) int64 {
		return int64(v["prive"].(map[string]any)["essai"].(float64))
	}
	bureau(200, "POST", "/api/reserves", map[string]any{"cle": "presages", "ecart": 2})
	if n := d.a.st.Reserves()["presages"]; n != 2 {
		t.Fatalf("réserve du serveur : %d", n)
	}
	loin := essai(bureau(201, "POST", "/api/tests", lancer))
	d.couper()
	bureau(503, "POST", "/api/reserves", map[string]any{"cle": "presages", "ecart": 1})
	bureau(503, "POST", "/api/tests/demandes", map[string]any{"pj": []int64{pj}, "test": "talent", "competence": "guet"})
	ici := essai(bureau(201, "POST", "/api/tests", lancer))
	if loin >= essaisDIci || ici < essaisDIci {
		t.Fatalf("essais %d (serveur), %d (ici)", loin, ici)
	}
	bureau(503, "POST", fmt.Sprintf("/api/tests/%d/effets", loin), nil)
	bureau(200, "POST", fmt.Sprintf("/api/tests/%d/effets", ici), nil)
}

func TestReserves(t *testing.T) {
	b := bancDEssais(t)
	b.mj("POST", "/api/reserves", map[string]any{"cle": "presages", "ecart": 3}, 200)
	b.mj("POST", "/api/reserves", map[string]any{"cle": "menace", "valeur": 99}, 200)
	b.mj("POST", "/api/reserves", map[string]any{"cle": "inconnue", "valeur": 1}, 422)
	if m := b.s.store.Reserves(); m["presages"] != 3 || m["menace"] != 6 {
		t.Fatalf("réserves : %v", m)
	}
	_, brut := b.joueur("GET", "/api/joueur/etat", nil, 200)
	if !strings.Contains(brut, `"presages"`) || strings.Contains(brut, "enace") {
		t.Fatalf("réserves des joueurs : %s", brut)
	}

	v := b.mj("POST", "/api/combats", map[string]any{"nom": "Au gué"}, 201)
	agir := func(corps map[string]any) map[string]any {
		t.Helper()
		return b.mj("POST", fmt.Sprintf("/api/combats/%v/actions", idLance(v)), corps, 200)
	}
	e := agir(map[string]any{"type": "ajouter", "kind": "pj", "ref_id": b.ael})
	id := ""
	for k := range e["etat"].(map[string]any)["cbts"].(map[string]any) {
		id = k
	}
	agir(map[string]any{"type": "test", "id": id, "test": "talent", "competence": "guet", "des": []int{3, 6, 3, 1}})
	agir(map[string]any{"type": "effets", "sur": "test"})
	if m := b.s.store.Reserves(); m["presages"] != 4 {
		t.Fatalf("effet en combat : %v", m)
	}
	agir(map[string]any{"type": "annuler"})
	if m := b.s.store.Reserves(); m["presages"] != 3 {
		t.Fatalf("annulé : %v", m)
	}

	b.mj("POST", "/api/reserves", map[string]any{"zero": true}, 200)
	if m := b.s.store.Reserves(); len(m) != 0 {
		t.Fatalf("remises à zéro : %v", m)
	}
}
