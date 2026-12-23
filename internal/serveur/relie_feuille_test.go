package serveur

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"regexp"
	"strconv"
	"testing"

	"github.com/Tchyze/cof_dm/internal/comptes"
)

// Une feuille touchée des deux côtés : le MJ sur la copie reliée de son bureau, le joueur sur le
// serveur. La clé que l'un seul a changée fusionne ; la clé changée des deux côtés est un conflit, dit
// et réglé par le MJ ; rien d'un champ du MJ n'arrive chez le joueur ; une fiche modifiée d'un côté et
// supprimée de l'autre ne se perd pas en silence.
func TestBureauRelieFeuilleConflit(t *testing.T) {
	a, reg, connecter := serveurMulti(t)
	univers := a.st.ID()
	ts := httptest.NewServer(a)
	defer ts.Close()
	meneur := connecter("meneur")
	reg.Modifier("meneur", func(c *comptes.Compte) error { c.Roles[univers] = comptes.MJ; return nil })
	ok := func(n *navigateur, attendu int, m, u string, corps any) map[string]any {
		t.Helper()
		c, v := n.faire(m, u, corps)
		if c != attendu {
			t.Fatalf("%s %s : %d %v, attendu %d", m, u, c, v, attendu)
		}
		return v
	}
	// un pack inventé dont un champ est réservé au MJ
	ok(meneur, 200, "POST", "/api/pack/import", json.RawMessage(packEssai(`{"champs":[{"cle":"carac_magie","nom":"Magie","genre":"carac"},
		{"cle":"ombre","nom":"SECRET-OMBRE","genre":"nombre","mj":true}]}`)))
	pj := ok(meneur, 201, "POST", "/api/entites", map[string]any{"type": "pj", "nom": "Aldric", "data": map[string]any{"statut": "actif", "niveau": 2}})["id"].(float64)
	ok(meneur, 200, "POST", fmt.Sprintf("/api/entites/%v/partage", pj), map[string]any{"partage": true})
	feuille := fmt.Sprintf("/api/entites/%v/feuille", pj)
	// la feuille, telle que chacun l'écrit : seules la valeur de « for », celle de « dex », l'ombre et les notes varient
	corps := func(force, dex, ombre int, notes string) map[string]any {
		champs := map[string]any{}
		if ombre >= 0 {
			champs["ombre"] = ombre
		}
		return map[string]any{"carac": map[string]any{"for": force, "dex": dex, "con": 12, "int": 12, "sag": 12, "cha": 12},
			"ressources": map[string]any{"pv": jauge(20, 20)}, "champs": champs, "notes": notes}
	}
	ok(meneur, 200, "PUT", feuille, corps(12, 12, 7, "départ"))

	// le compte joueur, sa feuille déverrouillée
	connecter("joueuse")
	reg.Modifier("joueuse", func(c *comptes.Compte) error {
		c.Admis = append(c.Admis, univers)
		c.Roles[univers] = comptes.Joueur
		c.Persos[univers] = int64(pj)
		return nil
	})
	joueuse := connecter("joueuse")
	ok(meneur, 200, "PUT", "/api/joueurs/edition", map[string]any{"active": true})

	// le bureau du MJ se relie et tire sa copie
	b := nouvelleAppli(t, t.TempDir())
	if c, v := b.local("POST", "/api/univers/serveur/connexion", map[string]any{"url": ts.URL, "nom": "meneur", "mdp": mdpEssai("meneur")}); c != 200 {
		t.Fatalf("connexion : %d %v", c, v)
	}
	if c, v := b.local("POST", "/api/univers/serveur/relier", map[string]any{"univers": univers, "copie": "Portable"}); c != 200 {
		t.Fatalf("relier : %d %v", c, v)
	}
	sync := func() map[string]any {
		t.Helper()
		c, v := b.local("POST", "/api/univers/serveur/synchroniser", nil)
		if c != 200 || v["etat"] != etatAJour {
			t.Fatalf("synchronisation : %d %v", c, v)
		}
		return v
	}
	bureau := func(attendu int, m, u string, corps any) map[string]any {
		t.Helper()
		c, v := b.local(m, u, corps)
		if c != attendu {
			t.Fatalf("bureau %s %s : %d %v, attendu %d", m, u, c, v, attendu)
		}
		return v
	}
	carac := func(f map[string]any, k string) any { return f["carac"].(map[string]any)[k] }
	// mêmes feuilles des deux côtés : ce que les règles en tirent, et ce que le MJ y a écrit
	pareilles := func(quand string) {
		t.Helper()
		_, serveur := meneur.faire("GET", feuille, nil)
		local := bureau(200, "GET", feuille, nil)
		for _, k := range []string{"carac", "champs", "ressources", "valeurs", "notes", "niveau"} {
			if toJSON(serveur[k]) != toJSON(local[k]) {
				t.Errorf("%s : « %s » diffère : serveur %s, bureau %s", quand, k, toJSON(serveur[k]), toJSON(local[k]))
			}
		}
	}
	pareilles("après la copie")

	// ---- 1. une même clé changée des deux côtés, une autre clé changée du côté du joueur
	bureau(200, "PUT", feuille, corps(14, 12, 7, "départ"))
	if c, v := joueuse.faire("PUT", feuille, corps(16, 15, -1, "départ")); c != 200 {
		t.Fatalf("feuille écrite par le joueur : %d %v", c, v)
	}
	if v := sync(); v["bilan"].(map[string]any)["conflits"] != 1.0 {
		t.Fatalf("une seule clé en conflit attendue : %v", v["bilan"])
	}
	cs := bureau(200, "GET", "/api/conflits", nil)["conflits"].([]any)
	if len(cs) != 1 {
		t.Fatalf("conflits : %v", cs)
	}
	c1 := cs[0].(map[string]any)
	// les deux valeurs sont gardées, la clé touchée d'un seul côté a fusionné
	if c1["objet"] != "feuille" || c1["champ"] != "data.carac.for" || c1["local"] != 14.0 || c1["serveur"] != 16.0 {
		t.Fatalf("conflit : %v", c1)
	}
	if f := bureau(200, "GET", feuille, nil); carac(f, "dex") != 15.0 || f["champs"].(map[string]any)["ombre"] != 7.0 {
		t.Fatalf("la clé sans conflit ne fusionne pas : dex %v, champs %v", carac(f, "dex"), f["champs"])
	}
	if _, sv := meneur.faire("GET", feuille, nil); carac(sv, "dex") != 15.0 || carac(sv, "for") != 16.0 {
		t.Fatalf("serveur : for %v, dex %v", carac(sv, "for"), carac(sv, "dex"))
	}
	// le joueur ne reçoit rien du MJ
	fuite := regexp.MustCompile(`SECRET-|\bombre\b`)
	lireJoueur := func(quoi, url string) {
		t.Helper()
		c, v := joueuse.faire("GET", url, nil)
		if c != 200 {
			t.Fatalf("%s : %d %v", quoi, c, v)
		}
		if x := toJSON(v); fuite.MatchString(x) {
			t.Errorf("%s : fuite « %s » : %s", quoi, fuite.FindString(x), x)
		}
	}
	lireJoueur("feuille du joueur", feuille)
	lireJoueur("pack du joueur", "/api/pack")
	lireJoueur("PJ du joueur", "/api/joueur/pj")
	if _, v := joueuse.faire("GET", feuille, nil); carac(v, "for") != 16.0 || carac(v, "dex") != 15.0 {
		t.Errorf("le joueur ne lit pas ses valeurs : %v", v["carac"])
	}
	// garder le local : la valeur du bureau repart sur le serveur, les deux côtés lisent la même feuille
	id := strconv.Itoa(int(c1["id"].(float64)))
	if v := bureau(200, "POST", "/api/conflits/"+id, map[string]any{"garder": "local"}); len(v["conflits"].([]any)) != 0 {
		t.Fatalf("après la résolution : %v", v)
	}
	sync()
	pareilles("conflit réglé par le local")
	if _, sv := meneur.faire("GET", feuille, nil); carac(sv, "for") != 14.0 || carac(sv, "dex") != 15.0 || sv["champs"].(map[string]any)["ombre"] != 7.0 {
		t.Fatalf("serveur après « local » : %v %v", sv["carac"], sv["champs"])
	}
	lireJoueur("feuille du joueur après la résolution", feuille)
	if _, v := joueuse.faire("GET", feuille, nil); carac(v, "for") != 14.0 {
		t.Errorf("le joueur ne reçoit pas la valeur gardée : %v", v["carac"])
	}

	// ---- 2. encore une clé en commun, réglée cette fois par la valeur du serveur
	bureau(200, "PUT", feuille, corps(18, 15, 7, "départ"))
	if c, v := joueuse.faire("PUT", feuille, corps(9, 15, -1, "départ")); c != 200 {
		t.Fatalf("feuille écrite par le joueur : %d %v", c, v)
	}
	if v := sync(); v["bilan"].(map[string]any)["conflits"] != 1.0 {
		t.Fatalf("second conflit : %v", v["bilan"])
	}
	cs = bureau(200, "GET", "/api/conflits", nil)["conflits"].([]any)
	if len(cs) != 1 || cs[0].(map[string]any)["local"] != 18.0 || cs[0].(map[string]any)["serveur"] != 9.0 {
		t.Fatalf("second conflit : %v", cs)
	}
	id = strconv.Itoa(int(cs[0].(map[string]any)["id"].(float64)))
	if v := bureau(200, "POST", "/api/conflits/"+id, map[string]any{"garder": "serveur"}); len(v["conflits"].([]any)) != 0 {
		t.Fatalf("après la résolution : %v", v)
	}
	sync()
	pareilles("conflit réglé par le serveur")
	if f := bureau(200, "GET", feuille, nil); carac(f, "for") != 9.0 {
		t.Fatalf("le bureau n'a pas repris la valeur du serveur : %v", f["carac"])
	}
	if _, sv := meneur.faire("GET", feuille, nil); carac(sv, "for") != 9.0 {
		t.Fatalf("serveur après « serveur » : %v", sv["carac"])
	}
	lireJoueur("feuille du joueur à la fin", feuille)

	// ---- 3. une fiche modifiée sur le bureau, retirée du serveur (archivée, ou supprimée pour de bon)
	for _, definitif := range []bool{false, true} {
		nom := map[bool]string{false: "fiche_archivee_sur_le_serveur", true: "fiche_supprimee_sur_le_serveur"}[definitif]
		t.Run(nom, func(t *testing.T) {
			gue := ok(meneur, 201, "POST", "/api/entites", map[string]any{"type": "lieu", "nom": "Le Gué " + nom})["id"]
			sync()
			url := fmt.Sprintf("/api/entites/%v", gue)
			bureau(200, "PATCH", url, map[string]any{"data": map[string]any{"rumeurs": "Écrit sur le portable."}})
			suppr := url
			if definitif {
				suppr += "?definitif=1"
			}
			ok(meneur, 200, "DELETE", suppr, nil)
			sync()
			cs := bureau(200, "GET", "/api/conflits", nil)["conflits"].([]any)
			cs2, sv := meneur.faire("GET", url, nil)
			cb, bu := b.local("GET", url, nil)
			t.Logf("conflits %v ; serveur %d %v ; bureau %d %v", cs, cs2, sv, cb, bu)
			if len(cs) > 0 {
				// un conflit dit la divergence ; garder le local rend la fiche, avec son texte, au serveur
				if cs[0].(map[string]any)["genre"] != "supprime_la" {
					t.Fatalf("conflit inattendu : %v", cs)
				}
				bureau(200, "POST", fmt.Sprintf("/api/conflits/%.0f", cs[0].(map[string]any)["id"]), map[string]any{"garder": "local"})
				sync()
				if c, sv := meneur.faire("GET", url, nil); c != 200 || sv["data"].(map[string]any)["rumeurs"] != "Écrit sur le portable." {
					t.Errorf("après « garder le local » : serveur %d %v", c, sv)
				}
				return
			}
			// sinon, la fiche et le texte du bureau sont encore là, des deux côtés, et d'accord
			if cs2 != 200 || cb != 200 {
				t.Fatalf("la fiche a disparu sans conflit : serveur %d, bureau %d", cs2, cb)
			}
			for lieu, f := range map[string]map[string]any{"serveur": sv, "bureau": bu} {
				if d, _ := f["data"].(map[string]any); d["rumeurs"] != "Écrit sur le portable." {
					t.Errorf("%s : le texte écrit sur le bureau est perdu : %v", lieu, f["data"])
				}
			}
			if sv["archive"] != bu["archive"] {
				t.Errorf("les deux côtés divergent : archive serveur %v, bureau %v", sv["archive"], bu["archive"])
			}
		})
	}
}
