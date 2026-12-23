package serveur

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// Le pack d'exemple (exemples/lanternes.json), par l'import de tout le monde : une feuille à maîtrise,
// sauvegardes, classe et emplacements de sorts, une montée, des repos et un combat. Chiffres calculés
// à la main.
func TestPackExemple(t *testing.T) {
	b, _ := bancReseau(t)
	desFixes(t) // d6 : 4, d8 : 5
	raw, err := os.ReadFile("../../exemples/lanternes.json")
	if err != nil {
		t.Fatal(err)
	}
	ok := func(attendu int, m, u string, corps any) map[string]any {
		t.Helper()
		c, v := b.local(m, u, corps)
		if c != attendu {
			t.Fatalf("%s %s : %d %v", m, u, c, v)
		}
		return v
	}
	for range 2 { // le réimport ne double rien
		v := ok(200, "POST", "/api/pack/import", string(raw))
		if tot := v["total"].(map[string]any); tot["classe"] != 3.0 || tot["savoir_faire"] != 3.0 || len(v["manque"].([]any)) != 0 {
			t.Fatalf("import : %v", v)
		}
	}
	camp := b.fiche("campagne", "La Digue", map[string]any{"statut": "en cours"})
	pj := b.fiche("pj", "Ondine", map[string]any{"campagne": camp, "statut": "actif", "niveau": 3, "profil": "Allumeuse", "peuple": "Gens des digues"})
	url := fmt.Sprintf("/api/entites/%v/feuille", pj)
	f := ok(200, "PUT", url, map[string]any{
		"carac":       map[string]any{"carrure": 10, "souplesse": 14, "souffle": 12, "savoir": 16, "flair": 12, "verve": 8},
		"ressources":  map[string]any{"vie": jauge(17, 6), "eclat": jauge(1, 1)},
		"champs":      map[string]any{"ombre": 4},
		"competences": map[string]any{"guet": map[string]any{"coche": true}},
		"voies":       []any{map[string]any{"nom": "Parler aux flammes", "ref": "lanternes-flamme", "origine": "savoir_faire", "rang": 2}},
		"attaques":    []any{map[string]any{"nom": "Trait de feu", "type": "flamme", "dm": "3d8"}, map[string]any{"nom": "Canne", "type": "melee", "dm": "1d6"}},
	})
	valeurs := func(f map[string]any, attendu map[string]float64) {
		t.Helper()
		if f["erreurs"] != nil || f["inconnues"] != nil {
			t.Fatalf("feuille : %v %v", f["erreurs"], f["inconnues"])
		}
		v := f["valeurs"].(map[string]any)
		for k, n := range attendu {
			if v[k] != n {
				t.Errorf("%s : %v, attendu %v", k, v[k], n)
			}
		}
	}
	// la classe donne ses sauvegardes, son huile et sa caractéristique de flamme
	valeurs(f, map[string]float64{"v.maitrise": 2, "v.defense": 12, "comp.sauv_savoir": 5, "comp.sauv_flair": 3, "comp.sauv_carrure": 0,
		"comp.guet": 3, "comp.escalade": 0, "v.guet_passif": 13, "v.difficulte_flamme": 13, "v.att_flamme": 5, "v.att_melee": 2,
		"ressource.huile_1.max": 4, "ressource.huile_2.max": 1, "ressource.huile_3.max": 0, "ressource.treve.max": 3})

	// montée au niveau 4 : le dé de vie de la classe (d6), la maîtrise et l'huile suivent
	f = ok(200, "POST", fmt.Sprintf("/api/feuilles/%v/niveau", pj), map[string]any{"des": []int{4}, "modifie": f["modifie"],
		"rangs": []any{map[string]any{"voie": 0, "rang": 3}}, "etapes": map[string]any{"progres": "Savoir +2"}})
	valeurs(f, map[string]float64{"v.maitrise": 3, "ressource.vie.max": 22, "ressource.huile_1.max": 4, "ressource.huile_2.max": 2, "comp.sauv_savoir": 6, "v.difficulte_flamme": 14})
	if c, _ := b.local("POST", fmt.Sprintf("/api/feuilles/%v/niveau", pj), map[string]any{"des": []int{7}, "modifie": f["modifie"]}); c != 422 {
		t.Fatalf("un 7 sur un d6 : %d", c)
	}

	// une pause coûte un des quatre dés de trêve et rend 4 + 1 ; une nuit rend tout
	actuel := func(f map[string]any, k string) any {
		r, _ := f["ressources"].(map[string]any)[k].(map[string]any)
		return r["actuel"]
	}
	avant := actuel(f, "vie").(float64)
	f = ok(200, "POST", fmt.Sprintf("/api/feuilles/%v/repos", pj), map[string]any{"cle": "pause", "de": 4, "modifie": f["modifie"]})
	if actuel(f, "vie") != avant+5 || actuel(f, "treve") != 3.0 {
		t.Fatalf("pause : vie %v → %v, trêve %v", avant, actuel(f, "vie"), actuel(f, "treve"))
	}

	f = ok(200, "POST", fmt.Sprintf("/api/feuilles/%v/repos", pj), map[string]any{"cle": "nuit", "modifie": f["modifie"]})
	if actuel(f, "vie") != nil || // rien de rangé : au maximum
		actuel(f, "treve") != 4.0 || actuel(f, "huile_2") != 2.0 {
		t.Fatalf("nuit : %v", f["ressources"])
	}

	// le joueur ne reçoit rien du champ réservé, mise en page comprise
	b.local("POST", "/api/acces/mdp", map[string]any{"nouveau": "dragon-vert"})
	b.local("POST", "/api/acces/joueurs", map[string]any{"active": true})
	if _, corps := b.joueurLibre("GET", url, nil, false); strings.Contains(corps, `"ombre"`) || strings.Contains(corps, "Ombre") || !strings.Contains(corps, "Flammes et savoir-faire") {
		t.Fatalf("feuille du joueur : %s", corps)
	}

	// combat : 11 + 6 contre 13 touche ; un 20 double les dés seuls ; un 1 rate toujours
	m := ok(201, "POST", "/api/bestiaire", map[string]any{"nom": "Noyé", "pv": 60, "valeurs": map[string]any{"v.defense": 13, "v.initiative": 0}})
	renc := b.fiche("rencontre", "Sur la digue", map[string]any{"campagne": camp, "adversaires": []any{map[string]any{"monstre": m["id"], "nom": "Noyé", "qte": 1}}})
	c := ok(201, "POST", "/api/combats", map[string]any{"rencontre": renc})
	u := fmt.Sprintf("/api/combats/%v", c["combat"].(map[string]any)["id"])
	etat := func() map[string]any { return ok(200, "GET", u, nil) }
	l := cbts(etat())
	att, cible := l["Ondine"]["id"].(string), l["Noyé"]["id"].(string)
	frapper := func(idx, nat int, plus ...map[string]any) map[string]any {
		t.Helper()
		ok(200, "POST", u+"/actions", coup(att, cible, idx, nat, "G", plus...))
		r, _ := etat()["etat"].(map[string]any)["resultat"].(map[string]any)
		return r
	}
	for _, x := range []struct {
		idx, nat int
		palier   string
		final    any
	}{{0, 11, "Touché", 15.0}, {0, 20, "Coup critique", 30.0}, {1, 20, "Coup critique", 8.0}, {0, 1, "Faux pas", nil}, {0, 6, "Raté", nil}} {
		r := frapper(x.idx, x.nat)
		if r["palier"] != x.palier || r["final"] != x.final {
			t.Fatalf("attaque %d, dé %d : %v, %v DM ; attendu %s, %v", x.idx, x.nat, r["palier"], r["final"], x.palier, x.final)
		}
	}
	// l'éclat relance le jet raté
	if r := ok(200, "POST", u+"/actions", map[string]any{"type": "depense", "cle": "eclat", "nat": 15}); r == nil {
		t.Fatal("éclat")
	}
	if r := cbts(etat())["Ondine"]["ressources"].(map[string]any); r["eclat"].(map[string]any)["actuel"] != 0.0 || r["huile_1"].(map[string]any)["max"] != 4.0 {
		t.Fatalf("ressources en combat : %v", r)
	}
	// l'avantage est un état du pack : le jet prend sa variante (dé réel : le meilleur des deux)
	ok(200, "POST", u+"/actions", map[string]any{"type": "etat", "id": att, "etat": "Avantagé", "duree": 1})
	if r := frapper(0, 8); r["palier"] != "Touché" || fmt.Sprint(r["jet"].(map[string]any)["variantes"]) != "[avantage]" {
		t.Fatalf("avec l'avantage : %v, %v", r["palier"], r["jet"])
	}
	ok(200, "POST", u+"/actions", map[string]any{"type": "test", "id": att, "carac": "savoir", "difficulte": 12, "mode": "manuel", "nat": 9})
}
