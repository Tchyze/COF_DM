package serveur

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

// parcoursPack : le chemin d'un MJ de bout en bout, sur un univers neuf, pour un pack (ou sans pack).
// Tout ce qui est du jeu (clés de caractéristiques, de ressources, d'attaques, de repos) est lu dans
// GET /api/pack : le test n'écrit aucune clé de jeu.
type parcoursPack struct {
	t *testing.T
	b *bancAppli
}

func (p *parcoursPack) ok(attendu int, m, u string, corps any) map[string]any {
	p.t.Helper()
	c, v := p.b.local(m, u, corps)
	if c != attendu {
		p.t.Fatalf("%s %s : %d %v, attendu %d", m, u, c, v, attendu)
	}
	return v
}

func (p *parcoursPack) fiche(typ, nom string, data map[string]any) float64 {
	p.t.Helper()
	return p.ok(201, "POST", "/api/entites", map[string]any{"type": typ, "nom": nom, "data": data})["id"].(float64)
}

// valeurDansBornes : la valeur voulue, ramenée dans les bornes que le pack donne à une caractéristique.
func valeurDansBornes(c map[string]any, voulue int) int {
	if m, ok := c["min"].(float64); ok && float64(voulue) < m {
		voulue = int(m)
	}
	if m, ok := c["max"].(float64); ok && float64(voulue) > m {
		voulue = int(m)
	}
	return voulue
}

func listeDe(v any) []map[string]any {
	var out []map[string]any
	l, _ := v.([]any)
	for _, x := range l {
		if m, ok := x.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// vieSaisie : le maximum de la ressource de vie se saisit (sinon une formule le calcule).
func vieSaisie(pk map[string]any) bool {
	for _, r := range listeDe(pk["ressources"]) {
		if r["role"] == "vie" {
			return r["max_saisi"] == true
		}
	}
	return false
}

func TestParcoursCompletPacks(t *testing.T) {
	cas := []struct{ nom, fichier string }{
		{"lanternes", "../../exemples/lanternes.json"},
		{"veilleurs", "../../exemples/veilleurs.json"},
		{"compagnie", "../../exemples/compagnie.json"},
		{"etincelles", "testdata/etincelles.json"},
		{"facon-cof", "../pack/testdata/facon-cof.json"},
		{"brumes", "../pack/testdata/brumes.json"},
		{"libre", ""},
	}
	for _, c := range cas {
		t.Run(c.nom, func(t *testing.T) {
			desFixes(t)
			p := &parcoursPack{t: t, b: nouvelleAppli(t, t.TempDir())}
			corps := map[string]any{"nom": "Univers " + c.nom}
			if c.fichier == "" {
				corps["libre"] = true
			} else {
				raw, err := os.ReadFile(c.fichier)
				if err != nil {
					t.Fatal(err)
				}
				corps["pack"] = json.RawMessage(raw)
			}
			p.ok(200, "POST", "/api/univers/nouveau", corps)
			p.ok(200, "PUT", "/api/fonctionnalites", map[string]any{"feuilles": true, "des": true})
			p.parcours(c.fichier == "")
		})
	}
}

func (p *parcoursPack) parcours(libre bool) {
	t := p.t
	v := p.ok(200, "GET", "/api/pack", nil)
	pk, _ := v["pack"].(map[string]any)
	if libre != (pk == nil) {
		t.Fatalf("pack lu : %v, libre %v", pk != nil, libre)
	}
	cb, _ := v["combat"].(map[string]any)

	// ce que le pack déclare : tout vient de là
	var caracs, derivees []string
	carac0 := map[string]any{}
	feuille := map[string]any{}
	attaque := "" // la première attaque qui vise une valeur de la cible
	if pk != nil {
		carac := map[string]any{}
		for _, c := range listeDe(pk["caracteristiques"]) {
			carac[c["cle"].(string)] = valeurDansBornes(c, 12)
			carac0[c["cle"].(string)] = float64(valeurDansBornes(c, 12))
			caracs = append(caracs, c["cle"].(string))
		}
		ress, champs := map[string]any{}, map[string]any{}
		for _, r := range listeDe(pk["ressources"]) {
			if r["max_saisi"] != true {
				continue
			}
			if r["role"] == "vie" {
				ress[r["cle"].(string)] = jauge(20, 14)
			} else {
				ress[r["cle"].(string)] = jauge(5)
			}
		}
		for _, c := range listeDe(pk["champs"]) {
			if o, _ := c["options"].([]any); len(o) > 0 {
				champs[c["cle"].(string)] = o[0]
			}
		}
		for _, d := range listeDe(pk["derivees"]) {
			derivees = append(derivees, d["cle"].(string))
		}
		feuille = map[string]any{"carac": carac, "ressources": ress, "champs": champs}
	}
	for _, a := range listeDe(cb["attaques"]) {
		if a["valeur"] != nil && a["valeur"] != "" && attaque == "" {
			attaque, _ = a["cle"].(string)
		}
	}
	bonus, nat := 4, 15
	if x := listeDe(cb["attaques"]); attaque == "" && len(x) > 0 && cb["de"] == 100.0 {
		attaque, _ = x[0]["cle"].(string) // un jet sous la valeur ne vise rien
		bonus, nat = 60, 10
	}
	if attaque == "" {
		t.Fatalf("aucune attaque du pack ne vise une valeur : %v", cb["attaques"])
	}
	vie := ""
	if x, _ := cb["vie"].(map[string]any); x != nil {
		vie, _ = x["cle"].(string)
	}

	// PJ et feuille
	camp := p.fiche("campagne", "Campagne d'essai", map[string]any{"statut": "en cours"})
	pj := p.fiche("pj", "Ysolde", map[string]any{"campagne": camp, "statut": "actif", "niveau": 2})
	url := fmt.Sprintf("/api/entites/%v/feuille", pj)
	if !libre {
		feuille["attaques"] = []any{map[string]any{"nom": "Coup d'essai", "type": attaque, "dm": "1d6"}}
	}
	feuille["notes"] = "Une note d'essai."
	f := p.ok(200, "PUT", url, feuille)
	if f["erreurs"] != nil || f["inconnues"] != nil || f["niveau"] != 2.0 || f["chiffree"] != !libre {
		t.Fatalf("feuille : erreurs %v inconnues %v niveau %v chiffree %v", f["erreurs"], f["inconnues"], f["niveau"], f["chiffree"])
	}
	if libre != (f["valeurs"] == nil || len(f["valeurs"].(map[string]any)) == 0) {
		t.Fatalf("valeurs calculées : %v (libre %v)", f["valeurs"], libre)
	}
	for _, k := range caracs {
		if f["carac"].(map[string]any)[k] != carac0[k] {
			t.Fatalf("caractéristique %s : %v", k, f["carac"])
		}
	}

	// montée de niveau : si le pack en a une ; sinon elle est refusée, et le niveau ne bouge pas
	montee := fmt.Sprintf("/api/feuilles/%v/niveau", pj)
	prog, _ := pk["progression"].(map[string]any)
	if prog != nil {
		corps := map[string]any{"modifie": f["modifie"]}
		for _, g := range listeDe(prog["gains"]) {
			if g["de"] != nil {
				corps["des"] = []int{1}
			}
		}
		etapes := map[string]any{}
		for _, e := range listeDe(prog["etapes"]) {
			for _, n := range e["niveaux"].([]any) {
				if n == 3.0 {
					etapes[e["cle"].(string)] = "Choix d'essai"
				}
			}
		}
		corps["etapes"] = etapes
		f = p.ok(200, "POST", montee, corps)
		if f["niveau"] != 3.0 {
			t.Fatalf("niveau après la montée : %v", f["niveau"])
		}
		if _, e := p.b.local("GET", fmt.Sprintf("/api/entites/%v", pj), nil); e["data"].(map[string]any)["niveau"] != 3.0 {
			t.Fatalf("niveau de la fiche : %v", e["data"])
		}
	} else if !libre && !vieSaisie(pk) {
		// un maximum de vie calculé suit seul le niveau
		if f = p.ok(200, "POST", montee, map[string]any{"modifie": f["modifie"]}); f["niveau"] != 3.0 {
			t.Fatalf("niveau après la montée, vie calculée : %v", f["niveau"])
		}
	} else if !libre {
		// un pack sans progression ne dit rien des gains : la montée est refusée tant que le gain de vie
		// n'est pas saisi à la main, puis passe
		c, v := p.b.local("POST", montee, map[string]any{"modifie": f["modifie"]})
		if c != 422 {
			t.Fatalf("montée sans gain saisi : %d %v, un refus attendu", c, v)
		}
		if _, e := p.b.local("GET", fmt.Sprintf("/api/entites/%v", pj), nil); e["data"].(map[string]any)["niveau"] != 2.0 {
			t.Fatalf("niveau changé malgré le refus : %v", e["data"])
		}
		f = p.ok(200, "POST", montee, map[string]any{"vie": 3, "modifie": f["modifie"]})
		if f["niveau"] != 3.0 {
			t.Fatalf("niveau après la montée à la main : %v", f["niveau"])
		}
	} else {
		// sans pack, rien ne se calcule : le niveau monte, la feuille reste de textes
		f = p.ok(200, "POST", montee, map[string]any{"modifie": f["modifie"]})
		if f["niveau"] != 3.0 || f["chiffree"] != false {
			t.Fatalf("montée en mode libre : niveau %v, chiffrée %v", f["niveau"], f["chiffree"])
		}
	}

	// repos : si le pack en a ; sinon refusé
	repos := fmt.Sprintf("/api/feuilles/%v/repos", pj)
	lesRepos := listeDe(pk["repos"])
	if len(lesRepos) > 0 {
		avant := res(f, vie, "actuel")
		demande := map[string]any{"cle": lesRepos[0]["cle"], "modifie": f["modifie"]}
		if lesRepos[0]["de"] != nil {
			demande["de"] = 3
		}
		f = p.ok(200, "POST", repos, demande)
		if f["message"] == nil || f["message"] == "" {
			t.Fatalf("repos sans compte rendu : %v", f)
		}
		t.Logf("repos : %v (vie %v → %v)", f["message"], avant, res(f, vie, "actuel"))
	} else {
		c, v := p.b.local("POST", repos, map[string]any{"cle": "repos_inconnu", "modifie": f["modifie"]})
		if c < 400 || c >= 500 {
			t.Fatalf("repos sans règle : %d %v, un refus attendu", c, v)
		}
		t.Logf("repos refusé : %d %v", c, v["detail"])
	}

	// monstre du bestiaire
	monstre := map[string]any{"nom": "Bête d'essai", "pv": 12}
	{
		vals := map[string]any{}
		for _, d := range derivees {
			vals["v."+d] = 10
		}
		monstre["valeurs"] = vals
		monstre["attaques"] = []any{map[string]any{"nom": "Morsure d'essai", "type": attaque, "bonus": bonus, "dm": "1d6"}}
	}
	m := p.ok(201, "POST", "/api/bestiaire", monstre)["id"]
	renc := p.fiche("rencontre", "Au détour", map[string]any{"campagne": camp, "adversaires": []any{map[string]any{"monstre": m, "nom": "Bête d'essai", "qte": 1}}})

	// combat : lancement, un coup du PJ, un coup du monstre, fin
	c := p.ok(201, "POST", "/api/combats", map[string]any{"rencontre": renc, "pj": []any{pj}})
	id := c["combat"].(map[string]any)["id"]
	u := fmt.Sprintf("/api/combats/%v", id)
	etat := func() map[string]any { _, v := p.b.local("GET", u, nil); return v }
	l := cbts(etat())
	idPJ, idBete := l["Ysolde"]["id"].(string), l["Bête d'essai"]["id"].(string)
	agir := func(a map[string]any) map[string]any {
		t.Helper()
		if c, v := p.b.local("POST", u+"/actions", a); c != 200 {
			t.Fatalf("action %v : %d %v", a, c, v)
		}
		r, _ := etat()["etat"].(map[string]any)["resultat"].(map[string]any)
		return r
	}
	pv := func(nom string) float64 { return cbts(etat())[nom]["pv"].(float64) }
	// un coup du PJ (s'il a une attaque : sans pack, sa feuille n'en range pas), puis un coup du monstre
	if len(listeDe(l["Ysolde"]["attaques"])) > 0 {
		avant := pv("Bête d'essai")
		r := agir(coup(idPJ, idBete, 0, nat, "G"))
		if r == nil || r["palier"] == nil || r["final"] == nil {
			t.Fatalf("coup du PJ : %v", r)
		}
		agir(map[string]any{"type": "appliquer_dm", "valeur": r["final"]})
		if pv("Bête d'essai") != avant-r["final"].(float64) || r["final"].(float64) <= 0 {
			t.Fatalf("la bête : %v → %v pour %v DM", avant, pv("Bête d'essai"), r["final"])
		}
	} else if !libre {
		t.Fatal("le PJ n'a aucune attaque en combat")
	}
	avant := pv("Ysolde")
	r := agir(coup(idBete, idPJ, 0, nat, "G"))
	if r == nil || r["palier"] == nil || r["final"] == nil {
		t.Fatalf("coup de la bête : %v", r)
	}
	agir(map[string]any{"type": "appliquer_dm", "valeur": r["final"]})
	reste := pv("Ysolde")
	if reste != max(0, avant-r["final"].(float64)) || (!libre && reste >= avant) {
		t.Fatalf("le PJ : %v → %v pour %v DM", avant, reste, r["final"])
	}

	// la fin : le bilan nomme le PJ, la feuille rouverte porte ce qui reste
	agir(map[string]any{"type": "terminer"})
	fin := etat()["etat"].(map[string]any)
	if fin["termine"] != true || fin["recap"] == nil {
		t.Fatalf("fin : termine %v, bilan %v", fin["termine"], fin["recap"])
	}
	if bilan, _ := json.Marshal(fin["recap"]); !strings.Contains(string(bilan), "Ysolde") {
		t.Fatalf("le bilan ne nomme pas le PJ : %s", bilan)
	}
	f = p.ok(200, "GET", url, nil)
	if libre {
		// sans pack, la feuille n'a aucune ressource, et la fin du combat minimal n'y en écrit pas
		// (reporterSurFeuilles, combats.go)
		t.Run("libre_le_combat_n_ecrit_pas_de_ressource_sur_la_feuille", func(t *testing.T) {
			if len(f["ressources"].(map[string]any)) != 0 {
				t.Errorf("la feuille d'un univers libre a reçu des ressources du combat : %v", f["ressources"])
			}
		})
	} else if res(f, vie, "actuel") != reste {
		t.Fatalf("PV de la feuille rouverte : %v, le combat finissait à %v", res(f, vie, "actuel"), reste)
	}
	if f["erreurs"] != nil || f["notes"] != "Une note d'essai." {
		t.Fatalf("feuille rouverte : %v %v", f["erreurs"], f["notes"])
	}
	// le combat terminé reste lisible, avec son bilan, dans la liste
	if x := p.ok(200, "GET", "/api/combats", nil); x["_liste"] != nil && !strings.Contains(fmt.Sprint(x), "Au détour") {
		t.Fatalf("liste des combats : %v", x)
	}
}
