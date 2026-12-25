package serveur

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/combat"
	"github.com/Tchyze/cof_dm/internal/des"
)

// Les packs d'essai (internal/pack/testdata/jeux) : chacun a la forme des règles d'un jeu connu, avec des
// noms, des chiffres et des seuils inventés, réduits au strict nécessaire. Un seul parcours les joue tous :
// import, feuille, test, combat des deux côtés, repos. Les dés sont annoncés, dans l'ordre où ils tombent.
// Ce qu'aucun pack ne sait dire est relevé dans docs/adr/0001-pack-systeme.md (« Épreuve des grands jeux »).

// partieJeu : ce qu'on joue avec un pack. Feuille : ce que le MJ saisit ; Bete : l'adversaire du bestiaire.
type partieJeu struct {
	jeu, feuille, bete string
	etapes             []etapeJeu
}

// etapeJeu : une requête (« POST /chemin »), ou une action de combat ; $pj, $bete et $combat y désignent
// ceux de la partie. Attend : ce que la réponse contient au moins ; pour une action, elle est ramenée à
// {resultat, zone, test, serie, tirage, pj, bete, reserves}.
type etapeJeu struct {
	quoi, corps string
	des         []int
	attend      string
}

// lancer annonce les prochains dés ; en demander d'autres, ou en laisser, est une erreur.
func lancer(t *testing.T, l []int) *[]int {
	reste := append([]int{}, l...)
	tire := func(f int) int {
		if len(reste) == 0 {
			t.Errorf("un d%d de trop", f)
			return 1
		}
		n := reste[0]
		reste = reste[1:]
		if n < 1 || n > f {
			t.Errorf("%d sur un d%d", n, f)
			return 1
		}
		return n
	}
	combat.De, des.De = tire, tire
	return &reste
}

// manque : ce que recu ne contient pas d'attendu (vide : tout y est). Un tableau se compare en entier.
func manque(ou string, attendu, recu any) string {
	switch a := attendu.(type) {
	case map[string]any:
		r, ok := recu.(map[string]any)
		if !ok {
			return fmt.Sprintf("%s : objet attendu, reçu %.200s", ou, toJSON(recu))
		}
		for k, v := range a {
			if m := manque(ou+"."+k, v, r[k]); m != "" {
				return m
			}
		}
		return ""
	case []any:
		r, ok := recu.([]any)
		if !ok || len(r) != len(a) {
			return fmt.Sprintf("%s : %d éléments attendus, reçu %.300s", ou, len(a), toJSON(recu))
		}
		for i := range a {
			if m := manque(fmt.Sprintf("%s.%d", ou, i), a[i], r[i]); m != "" {
				return m
			}
		}
		return ""
	}
	if toJSON(attendu) != toJSON(recu) {
		return fmt.Sprintf("%s : %s attendu, reçu %.300s", ou, toJSON(attendu), toJSON(recu))
	}
	return ""
}

// resume : la réponse sans ce qui la rend illisible (pour écrire une partie, JEUX=1 l'affiche à chaque étape).
func resume(v any) string {
	var elaguer func(v any) any
	elaguer = func(v any) any {
		switch x := v.(type) {
		case map[string]any:
			m := map[string]any{}
			for k, y := range x {
				if y == nil || strings.Contains(" lus act regles emplacements attaques bourse monnaies valeurs ref inventaire jet nom_cible camp capacites crit etats_vus id pvMax att cible calc_base dm_reel sans_dm auto_crit evt seuil_nom type des permises ", " "+k+" ") {
					continue
				}
				m[k] = elaguer(y)
			}
			return m
		case []any:
			l := make([]any, len(x))
			for i := range x {
				l[i] = elaguer(x[i])
			}
			return l
		}
		return v
	}
	return toJSON(elaguer(v))
}

func TestJeux(t *testing.T) {
	joues := map[string]bool{}
	for _, p := range partiesJeux {
		joues[p.jeu+".json"] = true
		t.Run(p.jeu, func(t *testing.T) { jouer(t, p) })
	}
	l, err := filepath.Glob("../pack/testdata/jeux/*.json")
	if err != nil || len(l) == 0 {
		t.Fatal("aucun pack d'essai", err)
	}
	for _, f := range l {
		if !joues[filepath.Base(f)] {
			t.Errorf("%s n'est joué par aucune partie", f)
		}
	}
}

func jouer(t *testing.T, p partieJeu) {
	c, d := combat.De, des.De
	t.Cleanup(func() { combat.De, des.De = c, d })
	b := nouveau(t)
	brut, err := os.ReadFile("../pack/testdata/jeux/" + p.jeu + ".json")
	if err != nil {
		t.Fatal(err)
	}
	// ce qu'une formule lit sans que rien le donne serait refusé ici ; l'avertissement d'un pack rangé, là
	if c, v := b.local("POST", "/api/pack/import", json.RawMessage(brut)); c != 200 {
		t.Fatalf("import : %d %v", c, v)
	}
	if _, v := b.local("GET", "/api/pack", nil); v["avertissements"] != nil {
		t.Fatalf("avertissements : %v", v["avertissements"])
	}
	creer := func(u string, corps any) string {
		t.Helper()
		c, v := b.local("POST", u, corps)
		if c != 201 {
			t.Fatalf("POST %s : %d %v", u, c, v)
		}
		return fmt.Sprint(v["id"])
	}
	pj := creer("/api/entites", map[string]any{"type": "pj", "nom": "Maud", "data": map[string]any{"statut": "actif", "niveau": 1}})
	c0, f := b.local("PUT", "/api/entites/"+pj+"/feuille", json.RawMessage(p.feuille))
	if err, _ := f["erreurs"].(map[string]any); c0 != 200 || len(err) > 0 {
		t.Fatalf("feuille : %d %v", c0, f)
	}
	bete := creer("/api/bestiaire", json.RawMessage(p.bete))
	combatID, dansPJ, dansBete := "", "", ""
	nommer := func(s string) string {
		return strings.NewReplacer("$pj", dansPJ, "$bete", dansBete, "$combat", combatID, "#pj", pj, "#bete", bete).Replace(s)
	}
	for i, e := range p.etapes {
		t.Logf("%d. %s %s", i+1, e.quoi, e.corps)
		reste := lancer(t, e.des)
		methode, url, route := strings.Cut(nommer(e.quoi), " ")
		corps := map[string]any{}
		if e.corps != "" {
			if err := json.Unmarshal([]byte(nommer(e.corps)), &corps); err != nil {
				t.Fatal(err)
			}
		}
		var recu map[string]any
		var code int
		switch {
		case route:
			if methode == "GET" {
				corps = nil
			}
			code, recu = b.local(methode, url, corps)
		case e.quoi == "combat": // Maud, puis la bête
			var v map[string]any
			if code, v = b.local("POST", "/api/combats", map[string]any{"nom": "Au gué", "pj": []any{json.Number(pj)}}); code == 201 {
				combatID = fmt.Sprint(v["combat"].(map[string]any)["id"])
				code, recu = b.local("POST", "/api/combats/"+combatID+"/actions", map[string]any{"type": "ajouter", "kind": "monstre", "ref_id": json.Number(bete), "camp": "ennemi", "qte": 1})
			}
		default:
			corps["type"] = e.quoi
			code, recu = b.local("POST", "/api/combats/"+combatID+"/actions", corps)
		}
		if code != 200 && code != 201 {
			t.Fatalf("étape %d (%s) : %d %v", i+1, e.quoi, code, recu)
		}
		if etat, ok := recu["etat"].(map[string]any); ok {
			for id, x := range etat["cbts"].(map[string]any) {
				if x.(map[string]any)["nom"] == "Maud" {
					dansPJ = id
				} else {
					dansBete = id
				}
			}
			l := etat["cbts"].(map[string]any)
			recu = map[string]any{"pj": l[dansPJ], "bete": l[dansBete], "ordre": etat["ordre"], "round": etat["round"]}
			for _, k := range []string{"resultat", "zone", "test", "serie", "tirage"} {
				recu[k] = etat[k]
			}
			if _, v := b.local("GET", "/api/reserves", nil); v != nil {
				n := map[string]any{}
				l, _ := v["reserves"].([]any)
				for _, x := range l {
					n[x.(map[string]any)["cle"].(string)] = x.(map[string]any)["valeur"]
				}
				recu["reserves"] = n
			}
		}
		if len(*reste) > 0 {
			t.Errorf("étape %d (%s) : dés non lancés : %v", i+1, e.quoi, *reste)
		}
		if os.Getenv("JEUX") != "" {
			t.Logf("   → %s", resume(recu))
		}
		if e.attend != "" {
			var a any
			if err := json.Unmarshal([]byte(nommer(e.attend)), &a); err != nil {
				t.Fatalf("étape %d : attendu illisible : %v", i+1, err)
			}
			if m := manque("réponse", a, recu); m != "" {
				t.Fatalf("étape %d (%s) : %s\nreçu : %s", i+1, e.quoi, m, resume(recu))
			}
		}
	}
}
