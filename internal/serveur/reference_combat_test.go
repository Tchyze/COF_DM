package serveur

// Chiffres de référence d'un combat de bout en bout, figés au début du lot 3 de l'ADR 0001 sur le
// code d'avant internal/jets : des feuilles et un bestiaire au combat, puis du combat aux feuilles
// (PV, mana, chance, utilisations, effets), annulation, fin et réouverture comprises. Une fois avec le
// pack inventé « façon COF », une fois sans pack. « -maj » régénère ; données inventées.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/combat"
	"github.com/Tchyze/cof_dm/internal/des"
	"github.com/Tchyze/cof_dm/internal/fiches"
)

// projeterEtat : la seule fonction qui lit ici un combat.
func projeterEtat(t chiffres, st *combat.Etat) {
	nom := func(id string) string {
		if c := st.Cbts[id]; c != nil {
			return c.Nom
		}
		return "?"
	}
	var ordre []string
	for _, id := range st.Ordre {
		ordre = append(ordre, nom(id))
	}
	t["ordre"], t["round"], t["tour"], t["termine"], t["fin"] = strings.Join(ordre, ", "), st.Round, st.Tour, st.Termine, st.Fin
	for _, c := range st.Cbts {
		p := "c." + c.Nom + "."
		t[p+"def"], t[p+"init"], t[p+"rd"], t[p+"crit"] = c.Valeurs["v.defense"], c.Valeurs["v.initiative"], c.Valeurs["champ.rd"], c.Crit
		t[p+"pv"], t[p+"pc"], t[p+"pm"] = fmt.Sprintf("%d/%d", c.Pv, c.PvMax), c.Ressources["pc"].Actuel, fmt.Sprintf("%d/%d", c.Ressources["pm"].Actuel, c.Ressources["pm"].Max)
		for i, a := range c.Attaques {
			t[fmt.Sprintf("%satt.%d.%s", p, i, a.Nom)] = fmt.Sprintf("%s %+d %s", lettres[a.Type], a.Bonus, a.Dm)
		}
		for _, a := range c.Actives {
			t[p+"restantes."+a.Nom] = c.Restantes(a)
		}
		for e, d := range c.Etats {
			t[p+"etat."+e] = int(d)
		}
		for _, e := range c.Effets {
			t[p+"effet."+e.Origine] = e.Restant
		}
	}
	if r := st.Resultat; r != nil {
		projeter(t, "res.", r)
		t["res.nat"] = r.Nat
	}
	if r := st.Test; r != nil {
		t["test"] = fmt.Sprintf("nat %d mod %d total %d reussi %v", r.Jet.Nat, r.Jet.Mod, r.Jet.Total, r.Reussi)
	}
	if r := st.Recap; r != nil {
		t["recap"] = fmt.Sprintf("%s, %d rounds, %d vaincus sur %d, tombés : %s", r.Issue, r.Rounds, r.Vaincus, r.Ennemis, strings.Join(r.Tombes, ", "))
		for _, b := range r.Pjs {
			t["recap."+b.Nom] = fmt.Sprintf("infliges=%d subis=%d touches=%d/%d critiques=%d echecs=%d abattus=%d soins=%d tombe=%v",
				b.Infliges, b.Subis, b.Touches, b.Tentatives, b.Critiques, b.Echecs, b.Abattus, b.Soins, b.Tombe)
		}
	}
}

// partie : un combat joué par l'API, dont on note à chaque pas ce qui change, feuilles comprises.
type partie struct {
	t      *testing.T
	b      *banc
	id     int64
	url    string
	pjs    map[string]float64
	avant  chiffres
	sortie chiffres
	n      int
}

func (p *partie) photo() chiffres {
	p.t.Helper()
	d, err := p.b.s.store.LireDoc(collCombats, p.id)
	if err != nil {
		p.t.Fatal(err)
	}
	var st combat.Etat
	if err := json.Unmarshal(d.Data, &st); err != nil {
		p.t.Fatal(err)
	}
	t := chiffres{}
	projeterEtat(t, &st)
	for nom, id := range p.pjs {
		raw, _, err := p.b.s.store.LireFeuille(int64(id))
		if err != nil {
			p.t.Fatal(err)
		}
		var f fiches.Feuille
		if err := json.Unmarshal(raw, &f); err != nil {
			p.t.Fatal(err)
		}
		q := "feuille." + nom + "."
		for k, r := range f.Ressources {
			actuel := "plein"
			if r.Actuel != nil {
				actuel = fmt.Sprint(*r.Actuel)
			}
			t[q+k] = fmt.Sprintf("%s/%d", actuel, r.Max)
		}
		for _, u := range f.Utilisations {
			t[q+"utilisations."+u.Par] = u.N
		}
		for _, e := range f.EffetsActifs {
			t[q+"effet."+e.Origine] = e.Restant
		}
	}
	return t
}

// noter : ce qui a changé depuis le pas d'avant.
func (p *partie) noter(nom string, code int) {
	p.t.Helper()
	apres := p.photo()
	q := fmt.Sprintf("%02d %s | ", p.n, nom)
	p.n++
	p.sortie[q+"code"] = code
	for k, v := range apres {
		if w, ok := p.avant[k]; !ok || !reflect.DeepEqual(v, w) {
			p.sortie[q+k] = v
		}
	}
	for k := range p.avant {
		if _, ok := apres[k]; !ok {
			p.sortie[q+k] = "retiré"
		}
	}
	p.avant = apres
}

// agir joue une action ; att, cible, id et opposant se donnent par le nom.
func (p *partie) agir(nom string, action map[string]any) {
	p.t.Helper()
	_, v := p.b.local("GET", p.url, nil)
	l := cbts(v)
	m := map[string]any{}
	for k, x := range actionAvant(action) {
		if s, ok := x.(string); ok && (k == "att" || k == "cible" || k == "id" || k == "opposant") && l[s] != nil {
			x = l[s]["id"]
		}
		m[k] = x
	}
	code, v := p.b.local("POST", p.url+"/actions", m)
	if code >= 500 {
		p.t.Fatalf("%s : %d %v", nom, code, v)
	}
	p.noter(nom, code)
}

func (p *partie) lancer(corps map[string]any) {
	p.t.Helper()
	c, v := p.b.local("POST", "/api/combats", corps)
	if c != 201 {
		p.t.Fatalf("lancement : %d %v", c, v)
	}
	p.id = int64(v["combat"].(map[string]any)["id"].(float64))
	p.url = fmt.Sprintf("/api/combats/%d", p.id)
	p.avant, p.sortie = chiffres{}, chiffres{}
	p.noter("lancement", c)
}

func desFixes(t *testing.T) {
	c, d := combat.De, des.De
	t.Cleanup(func() { combat.De, des.De = c, d })
	milieu := func(f int) int { return f/2 + 1 }
	combat.De, des.De = milieu, milieu
}

func coup(att, cible string, idx, nat int, act string, reste ...map[string]any) map[string]any {
	m := map[string]any{"type": "attaque", "att": att, "cible": cible, "attaque": idx, "mode": "manuel", "nat": nat, "act": act}
	for _, r := range reste {
		for k, v := range r {
			m[k] = v
		}
	}
	return m
}

func TestReferenceCombatComplet(t *testing.T) {
	b := nouveau(t)
	desFixes(t)
	raw, err := os.ReadFile(filepath.Join("..", "pack", "testdata", "facon-cof.json"))
	if err != nil {
		t.Fatal(err)
	}
	p := map[string]any{}
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	parcours := p["parcours"].(map[string]any)
	parcours["elements"] = append(parcours["elements"].([]any), map[string]any{"type": "voie", "nom": "Voie des lueurs", "rangs": []any{
		map[string]any{"nom": "Lueur", "texte": "Un trait de lumière.", "sort": true, "action": map[string]any{"genre": "attaque", "attaque": "magie", "cout": map[string]any{"pm": 2}, "degats": "2d6"},
			"utilisations": map[string]any{"fois": 2, "par": "jour"}},
		map[string]any{"nom": "Halo", "texte": "Un halo.", "action": map[string]any{"genre": "etat", "etat": "ebloui"}, "utilisations": map[string]any{"fois": 1, "par": "combat"}},
	}})
	pack, _ := json.Marshal(p)
	if c, v := b.local("POST", "/api/pack/import", string(pack)); c != 200 {
		t.Fatalf("pack : %d %v", c, v)
	}
	monstre := func(m map[string]any) float64 {
		c, v := b.local("POST", "/api/bestiaire", monstreAvant(m))
		if c != 201 {
			t.Fatalf("monstre : %d %v", c, v)
		}
		return v["id"].(float64)
	}
	hydre := monstre(map[string]any{"nom": "Hydre d'essai", "nc": 3, "pv": 34, "defense": 15, "init": 13, "rd": 2, "crit": 19, "superieures": []any{"con"},
		"carac": map[string]any{"for": 4, "dex": 1, "con": 3, "int": -3, "sag": 0, "cha": -2}, "attaques": []any{
			map[string]any{"nom": "Morsure", "type": "C", "bonus": 6, "dm": "1d8+4"}, map[string]any{"nom": "Crachat", "type": "D", "bonus": 3, "dm": "1d6"},
			map[string]any{"nom": "Regard", "type": "M", "bonus": 2, "dm": "2d4"}, map[string]any{"nom": "Cri", "type": "C", "bonus": 0, "dm": ""}}})
	rat := monstre(map[string]any{"nom": "Rat d'essai", "pv": 4, "defense": 11, "init": 13, "sbire": true})
	garde := monstre(map[string]any{"nom": "Garde d'essai", "pv": 12, "defense": 13, "init": 16, "attaques": []any{map[string]any{"nom": "Pique", "type": "C", "bonus": 2, "dm": "1d6"}}})
	camp := b.fiche("campagne", "Les Lueurs", map[string]any{"statut": "en cours"})
	voie := map[string]any{"nom": "Voie des lueurs", "rang": 2, "capacites": []any{"Lueur", "Halo"}}
	pjs := map[string]float64{}
	for nom, f := range map[string]map[string]any{
		"Ilda": {"carac": map[string]any{"for": 9, "dex": 16, "con": 12, "int": 17, "sag": 13, "cha": 10}, "champs": map[string]any{"carac_magie": "int", "rd": 1},
			"ressources": map[string]any{"pv": jauge(19, 16), "pm": jauge(8, 7), "pc": jauge(3, 2), "pr": jauge(4, 4)}, "crit": 20, "voies": []any{voie},
			"attaques":   []any{map[string]any{"nom": "Dague", "type": "contact", "dm": "1d4"}, map[string]any{"nom": "Trait", "type": "magie", "dm": "2d6"}},
			"inventaire": []any{map[string]any{"nom": "Cape d'essai", "porte": true, "emplacement": "epaules", "bonus": []any{map[string]any{"cible": "ressource.pv.max", "valeur": 3}, map[string]any{"cible": "v.defense", "valeur": 1}}}}},
		"Oswin": {"carac": map[string]any{"for": 16, "dex": 13, "con": 14, "int": 8, "sag": 9, "cha": 11}, "champs": map[string]any{"rd": 3},
			"ressources": map[string]any{"pv": jauge(27), "pc": jauge(3, 3), "pr": jauge(4, 4)}, "crit": 19,
			"attaques": []any{map[string]any{"nom": "Hache", "type": "contact", "dm": "1d8", "mod": 1}, map[string]any{"nom": "Fronde", "type": "distance", "dm": "1d4"}}},
	} {
		pjs[nom] = b.fiche("pj", nom, map[string]any{"campagne": camp, "statut": "actif", "niveau": 3})
		if c, v := b.local("PUT", fmt.Sprintf("/api/entites/%v/feuille", pjs[nom]), f); c != 200 {
			t.Fatalf("feuille de %s : %d %v", nom, c, v)
		}
	}
	capitaine := b.fiche("pnj", "Capitaine d'essai", map[string]any{"profil_combat": garde})
	renc := b.fiche("rencontre", "Au marais", map[string]any{"campagne": camp, "pnj": []any{capitaine},
		"adversaires": []any{map[string]any{"monstre": hydre, "nom": "Hydre d'essai", "qte": 1}, map[string]any{"monstre": rat, "nom": "Rat d'essai", "qte": 2},
			map[string]any{"monstre": garde, "nom": "Garde d'essai", "qte": 1, "camp": "allie"}}})

	x := &partie{t: t, b: b, pjs: pjs}
	x.lancer(map[string]any{"rencontre": renc})
	lueur := func(cout int) map[string]any {
		_, v := b.local("GET", x.url, nil)
		for _, a := range cbts(v)["Ilda"]["actives"].([]any) {
			if c := a.(map[string]any); c["nom"] == "Lueur" {
				return map[string]any{"cout_pm": cout, "capacite": c["cle"]}
			}
		}
		t.Fatal("capacité absente")
		return nil
	}
	suivant, annuler := map[string]any{"type": "suivant"}, map[string]any{"type": "annuler"}
	dm := func(v int) map[string]any { return map[string]any{"type": "appliquer_dm", "valeur": v} }
	effet := func(cible, origine string, duree map[string]any, bonus ...any) map[string]any {
		return map[string]any{"type": "effet", "id": cible, "origine": origine, "effet": map[string]any{"bonus": bonus, "duree": duree}}
	}
	un := func(cible string, v int) map[string]any { return map[string]any{"cible": cible, "valeur": v} }

	x.agir("sort touche", coup("Ilda", "Hydre d'essai", 1, 12, "G", lueur(2)))
	x.agir("dm du sort", dm(6))
	x.agir("sort annulé", annuler)
	x.agir("dm annulés", annuler)
	x.agir("sort rejoué", coup("Ilda", "Hydre d'essai", 1, 12, "G", lueur(2)))
	x.agir("dm rejoués", dm(6))
	x.agir("sort raté", coup("Ilda", "Hydre d'essai", 1, 4, "G", lueur(3)))
	x.agir("chance", map[string]any{"type": "chance"})
	x.agir("sort épuisé", coup("Ilda", "Hydre d'essai", 1, 12, "G", lueur(1)))
	x.agir("sort trop cher", coup("Ilda", "Hydre d'essai", 1, 12, "G", map[string]any{"cout_pm": 9}))
	x.agir("un naturel", coup("Oswin", "Hydre d'essai", 0, 1, "G"))
	x.agir("chance refusée", map[string]any{"type": "chance"})
	x.agir("critique étendu", coup("Oswin", "Hydre d'essai", 0, 19, "G"))
	x.agir("dm critiques", dm(22))
	x.agir("morsure", coup("Hydre d'essai", "Oswin", 0, 12, "G"))
	x.agir("dm morsure", dm(6))
	x.agir("crachat", coup("Hydre d'essai", "Ilda", 1, 13, "G"))
	x.agir("dm crachat", dm(3))
	x.agir("regard", coup("Hydre d'essai", "Ilda", 2, 5, "G"))
	x.agir("vrai dé", coup("Oswin", "Rat d'essai 1", 1, 14, "G", map[string]any{"mode": "reel"}))
	x.agir("vrais dm", map[string]any{"type": "appliquer_dm", "cle": "des", "valeur": 9})
	x.agir("effet sur un PJ", effet("Oswin", "Écorce", map[string]any{"genre": "rounds", "rounds": 2}, un("v.defense", 3), un("ressource.pv.max", 5), un("degats", 2)))
	x.agir("effet sur un monstre", effet("Hydre d'essai", "Rouille", map[string]any{"genre": "rounds", "rounds": 1}, un("v.defense", -2), un("champ.rd", -1), un("v.att_contact", -1)))
	x.agir("effet en combat", effet("Ilda", "Chant", map[string]any{"genre": "combat"}, un("v.att_magie", 2), un("v.initiative", 1)))
	x.agir("sort sous effet", coup("Ilda", "Hydre d'essai", 1, 5, "G", map[string]any{"cout_pm": 1}))
	x.agir("test", map[string]any{"type": "test", "id": "Ilda", "carac": "int", "difficulte": 14, "nat": 10})
	x.agir("chance de test", map[string]any{"type": "chance", "cle": "test"})
	x.agir("test oppose", map[string]any{"type": "test", "id": "Oswin", "opposant": "Hydre d'essai", "carac": "con", "nat": 14})
	x.agir("ebloui", map[string]any{"type": "etat", "id": "Oswin", "etat": "Ébloui", "duree": 1})
	x.agir("oswin ebloui", coup("Oswin", "Hydre d'essai", 1, 18, "G"))
	for i := 1; i <= 14; i++ {
		x.agir(fmt.Sprintf("suivant %d", i), suivant)
	}
	x.agir("mana rendu", map[string]any{"type": "pm", "id": "Ilda", "valeur": 2})
	x.agir("ilda tombe", map[string]any{"type": "pv", "id": "Ilda", "sens": "degats", "valeur": 99})
	x.agir("ilda soignée", map[string]any{"type": "pv", "id": "Ilda", "sens": "soin", "valeur": 7})
	x.agir("hydre achevée", map[string]any{"type": "pv", "id": "Hydre d'essai", "sens": "degats", "valeur": 99})
	x.agir("rat achevé", map[string]any{"type": "pv", "id": "Rat d'essai 2", "sens": "degats", "valeur": 99})
	x.agir("capitaine achevé", map[string]any{"type": "pv", "id": "Capitaine d'essai", "sens": "degats", "valeur": 99})
	x.agir("terminer", map[string]any{"type": "terminer"})
	x.agir("après la fin", suivant)
	x.agir("rouvrir", map[string]any{"type": "rouvrir"})
	x.agir("encore un coup", map[string]any{"type": "pv", "id": "Oswin", "sens": "degats", "valeur": 2})
	x.agir("terminer encore", map[string]any{"type": "terminer"})
	comparerChiffres(t, filepath.Join("testdata", "reference", "combat_complet.json"), x.sortie, false)
}

// Sans pack : bestiaire et saisie libre, du lancement au bilan.
func TestReferenceCombatSansPack(t *testing.T) {
	b := nouveau(t)
	desFixes(t)
	c, v := b.local("POST", "/api/bestiaire", monstreAvant(map[string]any{"nom": "Loup d'essai", "pv": 11, "defense": 13, "init": 12, "rd": 1, "crit": 18,
		"attaques": []any{map[string]any{"nom": "Croc", "type": "C", "bonus": 3, "dm": "1d6+1"}, map[string]any{"nom": "Hurlement", "type": "M", "bonus": 1, "dm": "1d4"}}}))
	if c != 201 {
		t.Fatalf("monstre : %d %v", c, v)
	}
	x := &partie{t: t, b: b}
	x.lancer(map[string]any{"nom": "Sans règles"})
	x.agir("loup", map[string]any{"type": "ajouter", "kind": "monstre", "ref_id": v["id"], "qte": 2, "camp": "ennemi"})
	x.agir("libre", map[string]any{"type": "ajouter", "camp": "pj", "fiche": map[string]any{"nom": "Nel", "init": 12, "defense": 12, "pv": 14, "pc": 2, "pm": 3, "pm_max": 4,
		"attaques": []any{map[string]any{"nom": "Bâton", "type": "C", "bonus": 2, "dm": "1d6"}}}})
	x.agir("vingt", coup("Nel", "Loup d'essai 1", 0, 20, "G"))
	x.agir("dm", map[string]any{"type": "appliquer_dm", "valeur": 3})
	x.agir("croc sur dix-huit", coup("Loup d'essai 2", "Nel", 0, 18, "G"))
	x.agir("dm croc", map[string]any{"type": "appliquer_dm", "valeur": 5})
	x.agir("un naturel", coup("Loup d'essai 2", "Nel", 1, 1, "G", map[string]any{"divers": 10}))
	x.agir("vrai dé", coup("Nel", "Loup d'essai 1", 0, 11, "G", map[string]any{"mode": "reel"}))
	x.agir("vrais dm", map[string]any{"type": "appliquer_dm", "cle": "des", "valeur": 6})
	x.agir("chance", map[string]any{"type": "chance"})
	x.agir("mana", coup("Nel", "Loup d'essai 1", 0, 2, "G", map[string]any{"cout_pm": 2}))
	x.agir("état libre", map[string]any{"type": "etat", "id": "Nel", "etat": "Trempé", "duree": 1})
	x.agir("test", map[string]any{"type": "test", "id": "Nel", "carac": "for", "difficulte": 12, "nat": 12})
	for i := 1; i <= 4; i++ {
		x.agir(fmt.Sprintf("suivant %d", i), map[string]any{"type": "suivant"})
	}
	x.agir("loup 1 achevé", map[string]any{"type": "pv", "id": "Loup d'essai 1", "sens": "degats", "valeur": 99})
	x.agir("loup 2 achevé", map[string]any{"type": "pv", "id": "Loup d'essai 2", "sens": "degats", "valeur": 99})
	x.agir("terminer", map[string]any{"type": "terminer"})
	comparerChiffres(t, filepath.Join("testdata", "reference", "combat_sans_pack.json"), x.sortie, false)
}
