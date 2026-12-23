package serveur

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/comptes"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// Ni la valeur d'un champ « mj », ni ce qui le cite, ni le tableau des gains par métier ne
// parviennent aux joueurs, sur la page libre comme avec un compte.
func TestPackChampsMJDesJoueurs(t *testing.T) {
	surcharge := func(mj bool) string {
		return fmt.Sprintf(`{"champs":[{"cle":"carac_magie","nom":"Magie","genre":"carac","mj":true},{"cle":"gain_pm","nom":"Gain","genre":"nombre","mj":%v}],
		"progression":{"gains":[{"cible":"ressource.pm.max","formule":"champ.gain_pm"}]},
		"parcours":{`+typesEssai+`,"elements":[{"type":"metier","nom":"Passeur","champs":{"gain_pm":7}},{"type":"metier","nom":"Veilleur","champs":{"gain_pm":4}}]}}`, mj)
	}
	for _, mj := range []bool{true, false} {
		complet := packEssai(surcharge(mj))
		verifier := func(qui string, codeParcours int, parcours string, codeFeuille int, feuille, lePack string) {
			t.Helper()
			if codeParcours != 200 || codeFeuille != 200 || !strings.Contains(parcours, "Passeur") {
				t.Fatalf("%s : %d %s %d %s", qui, codeParcours, parcours, codeFeuille, feuille)
			}
			tout := parcours + feuille + lePack
			for _, x := range []string{`"pm":[`, "Veilleur", "champ.carac_magie", "att_magie\",\"nom"} {
				if strings.Contains(tout, x) {
					t.Fatalf("%s (mj=%v) : %s montré : %s", qui, mj, x, tout)
				}
			}
			if mj == strings.Contains(parcours, `"gain_pm"`) || mj == (pmPrevus(feuille) == float64(7)) {
				t.Fatalf("%s (mj=%v) : %s %s", qui, mj, parcours, feuille)
			}
		}
		data := map[string]any{"statut": "actif", "profil": "Passeur"}

		b, _ := bancReseau(t)
		if c, v := b.local("POST", "/api/pack/import", complet); c != 200 {
			t.Fatalf("import : %d %v", c, v)
		}
		pj := b.fiche("pj", "Aldric", data)
		b.local("POST", fmt.Sprintf("/api/entites/%v/partage", pj), map[string]any{"partage": true})
		b.local("PUT", fmt.Sprintf("/api/entites/%v/feuille", pj), map[string]any{"ressources": vie(10)})
		b.local("POST", "/api/acces/joueurs", map[string]any{"active": true})
		c1, parcours := b.joueurLibre("GET", fmt.Sprintf("/api/pack/parcours?pj=%v", pj), nil, false)
		c2, feuille := b.joueurLibre("GET", fmt.Sprintf("/api/entites/%v/feuille", pj), nil, false)
		_, lePack := b.joueurLibre("GET", "/api/pack", nil, false)
		verifier("page des joueurs", c1, parcours, c2, feuille, lePack)

		s, reg := bancServeur(t)
		m := s.connecter("meneur")
		if c, v, _ := s.proxy("POST", "/api/pack/import", json.RawMessage(complet), m); c != 200 {
			t.Fatalf("import : %d %v", c, v)
		}
		_, v, _ := s.proxy("POST", "/api/entites", map[string]any{"type": "pj", "nom": "Aldric", "data": data}, m)
		id := v["id"].(float64)
		s.proxy("POST", fmt.Sprintf("/api/entites/%v/partage", id), map[string]any{"partage": true}, m)
		s.proxy("PUT", fmt.Sprintf("/api/entites/%v/feuille", id), map[string]any{"ressources": vie(10)}, m)
		reg.Creer("joueuse", "mot-de-passe-esueuoj", false)
		reg.Modifier("joueuse", func(c *comptes.Compte) error {
			c.Admis = append(c.Admis, s.s.store.ID())
			c.Roles[s.s.store.ID()] = comptes.Joueur
			c.Persos[s.s.store.ID()] = int64(id)
			return nil
		})
		j := s.connecter("joueuse")
		lire := func(url string) (int, string) {
			c, v, _ := s.proxy("GET", url, nil, j)
			x, _ := json.Marshal(v)
			return c, string(x)
		}
		c1, parcours = lire(fmt.Sprintf("/api/pack/parcours?pj=%v", id))
		c2, feuille = lire(fmt.Sprintf("/api/entites/%v/feuille", id))
		_, lePack = lire("/api/pack")
		verifier("compte joueur", c1, parcours, c2, feuille, lePack)
	}
}

// pmPrevus : les PM qu'annonce la montée prévue d'une feuille reçue (nil : aucun).
func pmPrevus(feuille string) any {
	var f map[string]any
	_ = json.Unmarshal([]byte(feuille), &f)
	return gain(f["montee_prevue"], "pm")["valeur"]
}

// Ce qui cite un champ « mj » est retiré de la mise en page, des formules et des bonus, sans toucher
// au pack gardé en mémoire.
func TestMasquePackMJ(t *testing.T) {
	p := &pack.Pack{
		Champs:     []pack.Champ{{Cle: "secret", MJ: true}, {Cle: "libre"}},
		Ressources: []pack.Ressource{{Cle: "pv", Max: "champ.secret * 2"}},
		Derivees: []pack.Derivee{{Cle: "a", Formule: "champ.secret + 1"}, {Cle: "b", Formule: "v.a + 1"},
			{Cle: "c", Formule: "champ.libre", Si: `champ["libre"] > 0`}},
		Feuille: &pack.Feuille{Pages: []pack.Page{{Colonnes: [][]pack.Bloc{{{Bloc: "champ", Champ: "secret"},
			{Bloc: "valeurs", Cles: []string{"a", "c"}}, {Bloc: "valeurs", Cles: []string{"secret"}}}}}},
			Masques: []pack.Bloc{{Bloc: "champs", Cles: []string{"secret"}}, {Bloc: "derivees", Cles: []string{"a"}}, {Bloc: "ressources", Cles: []string{"pv"}}}},
	}
	out, err := json.Marshal(packPourJoueurs(p, champsCaches(p)))
	if err != nil || strings.Contains(string(out), "secret") || strings.Contains(string(out), `"cle":"b"`) || !strings.Contains(string(out), `"cles":["c"]`) {
		t.Fatalf("%s %v", out, err)
	}
	if f := packPourJoueurs(p, champsCaches(p)).Feuille; len(f.Masques) != 1 || f.Masques[0].Bloc != "ressources" || len(p.Feuille.Masques) != 3 {
		t.Fatalf("masques : %+v", f.Masques)
	}
	e := pack.Element{Nom: "V", Champs: map[string]any{"secret": 1.0, "libre": 2.0}, Rangs: []pack.Rang{{
		Bonus: []pack.Bonus{{Cible: "v.a", Valeur: "1"}, {Cible: "v.c", Valeur: "champ.secret"}, {Cible: "v.c", Valeur: "2"}}}}}
	x := champsCaches(p).element(e)
	if len(x.Champs) != 1 || len(x.Rangs[0].Bonus) != 1 || len(e.Champs) != 2 || len(e.Rangs[0].Bonus) != 3 || p.Ressources[0].Max == "" {
		t.Fatalf("%+v %+v", x, e)
	}
}

// GET /api/pack d'un joueur : les noms des états que citent les voies de ses PJ, et eux seuls.
func TestPackEtatsDesJoueurs(t *testing.T) {
	complet := packEssai(`{"combat":{"etats":[{"cle":"brume","nom":"Embrumé"},{"cle":"givre","nom":"SECRET-GIVRE"}]},
		"parcours":{` + typesEssai + `,"elements":[{"type":"voie","nom":"Voie des brumes","rangs":[{"nom":"Voile","action":{"genre":"etat","etat":"brume"}}]},
		{"type":"voie","nom":"SECRET-VOIE","rangs":[{"nom":"Gel","action":{"genre":"etat","etat":"givre"}}]}]}}`)
	feuille := map[string]any{"ressources": vie(10), "voies": []any{map[string]any{"nom": "Voie des brumes", "rang": 1}}}
	data := map[string]any{"statut": "actif"}
	verifier := func(qui, corps string) {
		t.Helper()
		if !strings.Contains(corps, `"etats":[{"cle":"brume","nom":"Embrumé"}]`) || strings.Contains(corps, "SECRET") {
			t.Fatalf("%s : %s", qui, corps)
		}
	}
	b, _ := bancReseau(t)
	if c, v := b.local("POST", "/api/pack/import", complet); c != 200 {
		t.Fatalf("import : %d %v", c, v)
	}
	pj := b.fiche("pj", "Aldric", data)
	b.local("POST", fmt.Sprintf("/api/entites/%v/partage", pj), map[string]any{"partage": true})
	b.local("PUT", fmt.Sprintf("/api/entites/%v/feuille", pj), feuille)
	b.local("POST", "/api/acces/joueurs", map[string]any{"active": true})
	_, corps := b.joueurLibre("GET", "/api/pack", nil, false)
	verifier("page des joueurs", corps)

	s, reg := bancServeur(t)
	m := s.connecter("meneur")
	if c, v, _ := s.proxy("POST", "/api/pack/import", json.RawMessage(complet), m); c != 200 {
		t.Fatalf("import : %d %v", c, v)
	}
	_, v, _ := s.proxy("POST", "/api/entites", map[string]any{"type": "pj", "nom": "Aldric", "data": data}, m)
	id := v["id"].(float64)
	s.proxy("POST", fmt.Sprintf("/api/entites/%v/partage", id), map[string]any{"partage": true}, m)
	s.proxy("PUT", fmt.Sprintf("/api/entites/%v/feuille", id), feuille, m)
	reg.Creer("joueuse", "mot-de-passe-esueuoj", false)
	reg.Modifier("joueuse", func(c *comptes.Compte) error {
		c.Admis = append(c.Admis, s.s.store.ID())
		c.Roles[s.s.store.ID()] = comptes.Joueur
		c.Persos[s.s.store.ID()] = int64(id)
		return nil
	})
	_, v, _ = s.proxy("GET", "/api/pack", nil, s.connecter("joueuse"))
	x, _ := json.Marshal(v)
	verifier("compte joueur", string(x))
}

// Le pack apporté par une reprise de bibliothèque est au journal, avec son auteur, avant les monstres.
func TestBibliothequePackAuJournal(t *testing.T) {
	b, _ := bancReseau(t)
	corps := map[string]any{"format": formatBiblio, "version": versionBiblio, "pack": json.RawMessage(packEssai()),
		"monstres": []any{map[string]any{"nom": "Gobe-lueur", "nc": 1}}}
	if c, v := b.local("POST", "/api/bibliotheque", corps); c != 200 {
		t.Fatalf("reprise : %d %v", c, v)
	}
	lignes, err := b.s.store.Journal(100)
	if err != nil {
		t.Fatal(err)
	}
	pack, premierApres := -1, false
	for i := len(lignes) - 1; i >= 0; i-- { // du plus ancien au plus récent
		x, _ := json.Marshal(lignes[i])
		if strings.Contains(string(x), "pack « Essai » importé") {
			pack = i
			premierApres = lignes[i].Auteur != ""
			break
		}
		if strings.Contains(string(x), "Gobe-lueur") || strings.Contains(string(x), "monstre") {
			t.Fatalf("les monstres passent avant le pack : %s", x)
		}
	}
	if pack < 0 || !premierApres {
		x, _ := json.Marshal(lignes)
		t.Fatalf("journal : %s", x)
	}
}
