package serveur

// Chiffres de référence, figés avant la refonte des packs (ADR 0001, préalable du lot 1) : le
// passage d'une feuille ou d'un monstre à son combattant (ficheDePJ, ficheDeMonstre), et, si
// COFDM_REFERENCE_MJ désigne un dossier, les vrais univers du MJ (*.cofdm, lus sur une copie), dont
// les références se rangent dans ce dossier, jamais dans le dépôt. « -maj » les régénère. Données du
// dépôt inventées.
//
// Les noms des chiffres sont ceux d'avant la refonte (FOR, def, att_C…) : seule la projection les
// traduit depuis les clés du pack. Les repos ont leur propre référence (reference_repos_test.go).

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/combat"
	"github.com/Tchyze/cof_dm/internal/des"
	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/store"
)

var majReference = flag.Bool("maj", false, "régénérer les fichiers de référence")

type chiffres = map[string]any

// nomsAvant : les cibles du pack d'essai, sous le nom qu'elles avaient dans les références.
var nomsAvant = map[string]string{"v.defense": "def", "v.initiative": "init", "v.att_contact": "att_C", "v.att_distance": "att_D", "v.att_magie": "att_M",
	"ressource.pv.max": "pv", "ressource.pm.max": "pm", "champ.rd": "rd", "degats": "dm", "degats.contact": "dm_c", "degats.distance": "dm_d", "degats.magie": "dm_m",
	"arme.attaque": "arme_att", "arme.degats": "arme_dm", "carac.for": "FOR", "carac.dex": "DEX", "carac.con": "CON", "carac.int": "INT", "carac.sag": "SAG", "carac.cha": "CHA"}

// lettres : ce que les références appellent les attaques du pack d'essai.
var lettres = map[string]string{"contact": "C", "distance": "D", "magie": "M"}

// monstreAvant, actionAvant : une fiche de monstre ou une action, écrites comme au temps des
// références, sous la forme qu'elles ont maintenant.
func monstreAvant(m map[string]any) map[string]any {
	n, v := map[string]any{"crit": 20}, map[string]any{"v.defense": 10, "v.initiative": 10}
	for k, x := range m {
		switch k {
		case "defense":
			v["v.defense"] = x
		case "init":
			v["v.initiative"] = x
		case "rd":
			v["champ.rd"] = x
		case "carac":
			for c, y := range x.(map[string]any) {
				v["mod."+c] = y
			}
		case "attaques":
			var l []any
			for _, a := range x.([]any) {
				b := maps.Clone(a.(map[string]any))
				for cle, lettre := range lettres {
					if b["type"] == lettre {
						b["type"] = cle
					}
				}
				l = append(l, b)
			}
			n[k] = l
		default:
			n[k] = x
		}
	}
	n["valeurs"] = v
	return n
}

func actionAvant(m map[string]any) map[string]any {
	m = maps.Clone(m)
	switch m["type"] {
	case "chance":
		m["type"], m["sur"] = "depense", m["cle"]
		delete(m, "cle")
	case "pm":
		m["type"], m["cle"] = "ressource", "pm"
	}
	if x, ok := m["cout_pm"]; ok {
		m["cout"] = map[string]any{"pm": x}
		delete(m, "cout_pm")
	}
	if f, ok := m["fiche"].(map[string]any); ok {
		n := monstreAvant(f)
		if f["crit"] == nil {
			delete(n, "crit")
		}
		n["ressources"] = map[string]any{"pc": map[string]any{"actuel": n["pc"], "max": n["pc"]}, "pm": map[string]any{"actuel": n["pm"], "max": n["pm_max"]}}
		for _, k := range []string{"pc", "pm", "pm_max"} {
			delete(n, k)
		}
		m["fiche"] = n
	}
	return m
}

// projeter : la seule fonction qui lit les structures du jeu.
func projeter(t chiffres, p string, v any) {
	switch x := v.(type) {
	case *fiches.Feuille:
		t[p+"def"], t[p+"init"], t[p+"rd"], t[p+"crit"] = x.Valeurs["v.defense"], x.Valeurs["v.initiative"], x.Valeurs["champ.rd"], x.Crit
		t[p+"pv_max"], t[p+"pm"], t[p+"pm_max"], t[p+"pc"], t[p+"pr"] = x.MaxDe("pv"), x.ActuelDe("pm"), x.MaxDe("pm"), x.ActuelDe("pc"), x.ActuelDe("pr")
		if a := x.Ressources["pv"].Actuel; a != nil {
			t[p+"pv_actuel"] = *a
		}
		for _, k := range []string{"FOR", "DEX", "CON", "INT", "SAG", "CHA"} {
			t[p+"val."+k], t[p+"mod."+k], t[p+"tot."+k] = x.Carac[strings.ToLower(k)], x.Valeurs["mod."+strings.ToLower(k)], x.Valeurs["carac."+strings.ToLower(k)]
		}
		for i, a := range x.Attaques {
			q := fmt.Sprintf("%satt.%d.%s.", p, i, a.Nom)
			t[q+"bonus"], t[q+"dm_total"] = a.Bonus, a.DmTotal
		}
		if e := x.Effets; e != nil {
			for k, n := range e.Bonus {
				if nom, ok := nomsAvant[k]; ok {
					k = nom
				}
				t[p+"bonus."+k] = n
			}
		}
	case combat.FicheCombat:
		t[p+"def"], t[p+"init"], t[p+"rd"], t[p+"crit"] = x.Valeurs["v.defense"], x.Valeurs["v.initiative"], x.Valeurs["champ.rd"], x.Crit
		t[p+"pv"], t[p+"pc"], t[p+"pm"], t[p+"pm_max"] = x.Pv, x.Ressources["pc"].Actuel, x.Ressources["pm"].Actuel, x.Ressources["pm"].Max
		if x.PvActuel != nil {
			t[p+"pv_actuel"] = *x.PvActuel
		}
		if !strings.HasPrefix(p, "monstre.") {
			t[p+"depart_init"] = x.Valeurs["carac.sag"]
		}
		for _, k := range []string{"FOR", "DEX", "CON", "INT", "SAG", "CHA"} {
			t[p+"mod."+k] = x.Valeurs["mod."+strings.ToLower(k)]
		}
		t[p+"superieures"] = strings.ToUpper(strings.Join(x.Superieures, ","))
		for i, a := range x.Attaques {
			t[fmt.Sprintf("%satt.%d.%s", p, i, a.Nom)] = fmt.Sprintf("%s %+d %s", lettres[a.Type], a.Bonus, a.Dm)
		}
	case *combat.Resultat:
		t[p+"verdict"], t[p+"total"], t[p+"def"], t[p+"rd"] = x.Verdict, x.Total, x.Seuil, x.Jet.Lus["cible.champ.rd"]
		if x.Brut != nil {
			t[p+"brut"], t[p+"final"] = *x.Brut, *x.Final
		}
	default:
		panic(fmt.Sprintf("projection inconnue : %T", v))
	}
}

// comparerChiffres : creer : un fichier absent est écrit au lieu d'être une erreur.
func comparerChiffres(t *testing.T, chemin string, obtenu chiffres, creer bool) {
	t.Helper()
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	if err := enc.Encode(obtenu); err != nil {
		t.Fatal(err)
	}
	brut, err := os.ReadFile(chemin)
	if *majReference || (creer && errors.Is(err, os.ErrNotExist)) {
		if err := os.WriteFile(chemin, b.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Logf("référence écrite : %s", chemin)
		return
	}
	if err != nil {
		t.Fatalf("référence absente (go test -maj) : %v", err)
	}
	var attendu, relu chiffres
	if err := json.Unmarshal(brut, &attendu); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b.Bytes(), &relu); err != nil {
		t.Fatal(err)
	}
	var cles []string
	for k := range attendu {
		cles = append(cles, k)
	}
	for k := range relu {
		if _, ok := attendu[k]; !ok {
			cles = append(cles, k)
		}
	}
	slices.Sort(cles)
	ecarts := 0
	for _, k := range cles {
		a, okA := attendu[k]
		o, okO := relu[k]
		if (okA != okO || a != o) && ecarts < 40 {
			ecarts++
			t.Errorf("%s : %v, attendu %v", k, o, a)
		}
	}
}

// reglesReference : DEF de base et caractéristiques des DM de la référence.
const reglesReference = `{"champs":[{"cle":"carac_magie","nom":"Magie","genre":"carac"},{"cle":"rd","nom":"RD","genre":"nombre","min":0}],
 "derivees":[{"cle":"defense","nom":"DEF","formule":"9 + mod.dex","divers":true},{"cle":"initiative","nom":"Init","formule":"carac.dex","divers":true},
  {"cle":"att_contact","nom":"Contact","formule":"niveau + mod.for","divers":true},{"cle":"att_distance","nom":"Distance","formule":"niveau + mod.dex","divers":true},
  {"cle":"att_magie","nom":"Magie","si":"champ.carac_magie != ''","formule":"niveau + mod_de(champ.carac_magie)","divers":true}],
 "attaques":[{"cle":"contact","nom":"Contact","jet":"attaque","bonus":"v.att_contact","contre":"cible.v.defense","degats_plus":"mod.for"},{"cle":"distance","nom":"Distance","jet":"attaque","bonus":"v.att_distance","contre":"cible.v.defense","degats_plus":"mod.dex"},
  {"cle":"magie","nom":"Magie","jet":"attaque","bonus":"v.att_magie","contre":"cible.v.defense"}]}`

func TestReferenceFichesDeCombat(t *testing.T) {
	b := nouveau(t)
	poserPack(t, b, reglesReference)
	s := b.s
	sortie := chiffres{}
	for nom, magie := range map[string]string{"avec_magie": "int", "sans_magie": ""} {
		fe, err := fiches.NormaliserFeuille([]byte(`{"carac":{"for":15,"dex":13,"con":8,"int":17,"sag":12,"cha":9},"crit":19,
			"ressources":{"pv":{"actuel":11,"max":19},"pc":{"actuel":2,"max":3},"pm":{"actuel":4,"max":7}},"champs":{"rd":1,"carac_magie":"`+magie+`"},
			"attaques":[{"nom":"Gourdin","type":"contact","dm":"1d6","mod":1,"bonus_dm":2},{"nom":"Étincelle","type":"magie","dm":"2d4"},{"nom":"Cri","type":"contact"}],
			"inventaire":[{"nom":"Cape d'essai","porte":true,"emplacement":"epaules","bonus":[{"cible":"ressource.pv.max","valeur":3},{"cible":"carac.sag","valeur":2},{"cible":"champ.rd","valeur":1},{"cible":"ressource.pm.max","valeur":2}]},
				{"nom":"Fronde d'essai","porte":true,"emplacement":"mains","arme":{"type":"distance","dm":"1d4","mod":2}}],
			"effets_actifs":[{"id":1,"origine":"Onguent","duree":{"genre":"combat"},"bonus":[{"cible":"v.defense","valeur":2},{"cible":"degats","valeur":1}]}]}`), 3, s.regles(), fiches.Apports{})
		if err != nil {
			t.Fatal(err)
		}
		projeter(sortie, nom+".", s.ficheDePJ(store.Entite{ID: 1, Nom: "Aldo"}, fe))
	}
	m, err := fiches.NormaliserMonstre([]byte(`{"nom":"Bête d'essai","pv":21,"crit":19,
		"valeurs":{"v.defense":13,"v.initiative":12,"champ.rd":2,"mod.for":3,"mod.dex":-1,"mod.con":2,"mod.int":-3,"mod.sag":0,"mod.cha":-2},
		"superieures":["for"],"attaques":[{"nom":"Croc","type":"contact","bonus":5,"dm":"1d8+3"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	projeter(sortie, "monstre.", ficheDeMonstre(s.reglesCombat(), 2, m))
	comparerChiffres(t, filepath.Join("testdata", "reference", "fiches_combat.json"), sortie, false)
}

// TestReferenceMJ : les univers du MJ. Pour chaque PJ qui a une feuille : la feuille recalculée et
// son combattant ; pour chaque monstre : son combattant ; puis chaque PJ frappe le premier monstre,
// et en est frappé, à dés fixés, avec les règles de l'univers.
func TestReferenceMJ(t *testing.T) {
	dossier := os.Getenv("COFDM_REFERENCE_MJ")
	if dossier == "" {
		t.Skip("COFDM_REFERENCE_MJ non défini")
	}
	univers, err := filepath.Glob(filepath.Join(dossier, "*.cofdm"))
	if err != nil || len(univers) == 0 {
		t.Fatalf("aucun univers .cofdm dans %s : %v", dossier, err)
	}
	if err := os.MkdirAll(filepath.Join(dossier, "references"), 0o700); err != nil {
		t.Fatal(err)
	}
	ancienC, ancienD := combat.De, des.De
	defer func() { combat.De, des.De = ancienC, ancienD }()
	milieu := func(f int) int { return f/2 + 1 }
	combat.De, des.De = milieu, milieu
	for _, chemin := range univers {
		nom := strings.TrimSuffix(filepath.Base(chemin), ".cofdm")
		t.Run(nom, func(t *testing.T) {
			raw, err := os.ReadFile(chemin)
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			copie := filepath.Join(dir, "copie.cofdm")
			if err := os.WriteFile(copie, raw, 0o600); err != nil {
				t.Fatal(err)
			}
			st, err := store.Ouvrir(copie)
			if err != nil {
				t.Fatal(err)
			}
			defer st.Fermer()
			chiffresUnivers(t, Nouveau(st, Options{DossierDon: dir}), filepath.Join(dossier, "references", nom+".json"))
		})
	}
}

func chiffresUnivers(t *testing.T, s *Serveur, reference string) {
	t.Helper()
	sortie := chiffres{}
	noms := map[string]bool{}
	unique := func(n string, id int64) string {
		if noms[n] {
			n = fmt.Sprintf("%s#%d", n, id)
		}
		noms[n] = true
		return n
	}
	docs, err := s.store.ListerDocs(collMonstres)
	if err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(docs, func(a, b store.Document) int { return int(a.ID - b.ID) })
	var adversaire *combat.FicheCombat
	for _, d := range docs {
		m, err := s.monstre(d.ID)
		if err != nil {
			t.Fatal(err)
		}
		f := ficheDeMonstre(s.reglesCombat(), d.ID, m)
		f.Nom = unique(f.Nom, d.ID)
		projeter(sortie, "monstre."+f.Nom+".", f)
		if adversaire == nil {
			adversaire = &f
		}
	}
	pjs, err := s.store.Lister(store.Filtre{Type: "pj"})
	if err != nil {
		t.Fatal(err)
	}
	rg := s.reglesCombat()
	for _, x := range pjs {
		e, err := s.store.Lire(x.ID)
		if err != nil {
			t.Fatal(err)
		}
		fe, _, existe, err := s.feuilleDe(e)
		if err != nil {
			t.Fatal(err)
		}
		if !existe {
			continue
		}
		n := unique(e.Nom, e.ID)
		projeter(sortie, "feuille."+n+".", fe)
		f := s.ficheDePJ(e, fe)
		projeter(sortie, "combat."+n+".", f)
		if adversaire == nil {
			continue
		}
		pj := combat.DepuisFiche(f, "pj", "", "")
		adv := combat.DepuisFiche(*adversaire, "ennemi", "", "")
		st := combat.Nouveau("Référence", []*combat.Combattant{pj, adv}, rg)
		for _, duel := range []struct {
			sens string
			a, c *combat.Combattant
		}{{"porte", pj, adv}, {"recu", adv, pj}} {
			for i := range duel.a.Attaques {
				for _, nat := range []int{1, rg.De()/2 + 1, rg.De()} {
					p := fmt.Sprintf("duel.%s.%s.%d.%d.", n, duel.sens, i, nat)
					if err := st.Appliquer(combat.Action{Type: "attaque", Att: duel.a.ID, Cible: duel.c.ID, Attaque: i, Mode: "manuel", Nat: &nat, Act: "G"}); err != nil {
						sortie[p+"refus"] = true
						continue
					}
					projeter(sortie, p, st.Resultat)
				}
			}
		}
	}
	comparerChiffres(t, reference, sortie, true)
}
