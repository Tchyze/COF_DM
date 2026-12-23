package fiches

// Chiffres de référence de la feuille, figés avant la refonte des packs (ADR 0001, préalable du
// lot 1) : entrées construites par quelques fonctions d'aide, sorties projetées vers une table plate
// clé → valeur (projeter). Quand les structures changent, seuls les aides et la projection se
// réécrivent : les fichiers de testdata/reference, eux, ne bougent pas. « -maj » les régénère.
// Règles, voies, objets et effets inventés.

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/modele"
)

var majReference = flag.Bool("maj", false, "régénérer les fichiers de référence")

type table = map[string]any

// ---------------------------------------------------------------- projection

// projeter : la seule fonction qui lit une feuille.
func projeter(f *Feuille) table {
	// une feuille neuve n'est pas encore dérivée : ses totaux sont ce qui est saisi
	rd, _ := valeurChamp("nombre", f.Champs["rd"]).(int)
	rdTotal := rd
	if n, ok := f.Valeurs["champ.rd"]; ok {
		rdTotal = n
	}
	magie, _ := f.Champs["carac_magie"].(string)
	t := table{
		"def": f.valeur("def"), "init": f.valeur("init"), "rd": rd, "rd_total": rdTotal, "crit": f.Crit,
		"pv": f.Ressources["pv"].Max, "pv_max": f.MaxDe("pv"), "pm": f.ActuelDe("pm"), "pm_max": f.Ressources["pm"].Max, "pm_max_total": f.MaxDe("pm"),
		"pc": f.ActuelDe("pc"), "pc_max": f.Ressources["pc"].Max, "pr": f.ActuelDe("pr"), "pr_max": f.Ressources["pr"].Max,
		"sans_magie": magie == "", "points_capacite": f.PointsCapacite, "niveaux": len(f.Niveaux),
	}
	if a := f.Ressources["pv"].Actuel; a != nil {
		t["pv_actuel"] = *a
	}
	for _, k := range caracsEssai {
		total, ok := f.Valeurs[cible(k)]
		if !ok {
			total = f.Carac[strings.ToLower(k)]
		}
		t["val."+k], t["mod."+k], t["tot."+k] = f.Carac[strings.ToLower(k)], f.mod(k), total
	}
	for i, a := range f.Attaques {
		p := fmt.Sprintf("att.%d.%s.", i, a.Nom)
		t[p+"type"], t[p+"bonus"], t[p+"dm_total"] = court(a.Type), a.Bonus, a.DmTotal
		if a.BonusTemp != 0 || a.DmTemp != 0 {
			t[p+"bonus_temp"], t[p+"dm_temp"] = a.BonusTemp, a.DmTemp
		}
	}
	if e := f.Effets; e != nil {
		// PC, PR et gain_pm : des valeurs que la feuille calcule désormais, sans équivalent avant
		neuves := map[string]bool{"ressource.pc.max": true, "ressource.pr.max": true, "champ.gain_pm": true}
		nom := func(k string) string {
			if k = court(k); strings.HasPrefix(k, "att_") {
				return "att_" + strings.ToUpper(k[4:])
			}
			return k
		}
		for k, v := range e.Base {
			if !neuves[k] {
				t["effets.base."+nom(k)] = v
			}
		}
		for k, v := range e.Bonus {
			t["effets.bonus."+nom(k)] = v
		}
		for i, d := range e.Detail {
			t[fmt.Sprintf("effets.detail.%02d", i)] = fmt.Sprintf("%s %+d", court(d.Cible), d.Valeur)
		}
	}
	for _, e := range f.EffetsActifs {
		p := fmt.Sprintf("actif.%d.", e.ID)
		t[p+"genre"], t[p+"restant"] = e.Duree.Genre, e.Restant
		for _, b := range e.Bonus {
			t[p+court(b.Cible)] = b.Valeur
		}
	}
	for i, v := range f.Voies {
		t[fmt.Sprintf("voie.%d.rang", i)] = v.Rang
	}
	for k, u := range f.Utilisations {
		t["utilisation."+k] = u.N
	}
	if n := len(f.Niveaux); n > 0 {
		m := f.Niveaux[n-1]
		t["montee.niveau"], t["montee.pv"], t["montee.pm"] = m.Niveau, m.Gain("pv"), m.Gain("pm")
		t["montee.points"], t["montee.reste"] = m.Points, m.Reste
		for _, r := range m.Rangs {
			t["montee.rang."+r.Voie] = fmt.Sprintf("%d>%d", r.De, r.A)
		}
	}
	return t
}

// ---------------------------------------------------------------- entrées

// reglesReference : des règles inventées. L'accès aux PM dépend du champ gain_pm, que pose le métier.
var reglesReference = essai{Defense: 9, Min: 1, Max: 25, Pc: 3, Pr: 4, Des: []string{"d6", "d8", "d12"}, De: "d8",
	Degats: map[string]string{"C": "FOR", "D": "DEX", "M": "INT"},
	Progression: `{"gains":[{"cible":"ressource.pv.max","formule":"de_saisi + mod.con + niveau + 1","de":"champ.dv","min":3},{"cible":"ressource.pm.max","formule":"champ.gain_pm"}],
		"points":3,"report":true,"cout_rang":"origine == 'rare' ? (rang == 1 ? 2 : 3) : (rang < 3 ? rang : 3)",
		"rang_permis":"niveau >= (rang < 3 ? 0 : rang == 3 ? 4 : 6)","etapes":[{"cle":"don","nom":"Don","niveaux":[4]}]}`}

// entree : le JSON d'une feuille, à partir des six valeurs (FOR DEX CON INT SAG CHA) et du reste.
func entree(valeurs [6]int, reste table) []byte {
	t := table{"pv": 17, "valeurs": table{"FOR": valeurs[0], "DEX": valeurs[1], "CON": valeurs[2], "INT": valeurs[3], "SAG": valeurs[4], "CHA": valeurs[5]}}
	for k, v := range reste {
		t[k] = v
	}
	b, err := json.Marshal(t)
	if err != nil {
		panic(err)
	}
	return traduire(b)
}

func attaque(nom, typ, dm string, mod, bonusDm int) table {
	return table{"nom": nom, "type": typ, "dm": dm, "mod": mod, "bonus_dm": bonusDm}
}

func troisAttaques() []table {
	return []table{attaque("Gourdin", "C", "1d6", 1, 2), attaque("Fronde", "D", "1d4", 0, -1), attaque("Étincelle", "M", "2d4", -2, 0), attaque("Cri", "C", "", 0, 3)}
}

// objet : une ligne d'inventaire ; bonus : des couples cible, valeur ; arme : nil ou attaque(…).
func objet(nom, emplacement string, porte bool, arme table, bonus ...any) table {
	o := table{"nom": nom, "emplacement": emplacement, "porte": porte}
	if arme != nil {
		o["arme"] = arme
	}
	var l []table
	for i := 0; i < len(bonus); i += 2 {
		l = append(l, table{"cible": bonus[i], "valeur": bonus[i+1]})
	}
	o["bonus"] = l
	return o
}

// actif : un effet temporaire ; bonus : des couples cible, valeur.
func actif(id int, origine, genre, arme string, restant int, bonus ...any) table {
	e := table{"id": id, "origine": origine, "duree": table{"genre": genre, "rounds": restant}, "restant": restant}
	if arme != "" {
		e["arme"] = table{"nom": arme}
	}
	var l []table
	for i := 0; i < len(bonus); i += 2 {
		l = append(l, table{"cible": bonus[i], "valeur": bonus[i+1]})
	}
	e["bonus"] = l
	return e
}

// capa : un bonus permanent d'une capacité ; options : « rang », « niveau » ou une caractéristique.
func capa(c string, valeur, rang int, options ...string) EffetVoie {
	texte := fmt.Sprint(valeur)
	for _, o := range options {
		switch o {
		case "rang":
			texte += " * rang"
		case "niveau":
			texte += " + niveau"
		default:
			texte += " + mod." + strings.ToLower(o)
		}
	}
	return EffetVoie{Cible: cible(c), formule: formuleBonus(texte), Rang: rang, Capacite: "Capacité " + c, Voie: "Voie du gué", RangCapa: 1}
}

func feuille(t *testing.T, raw []byte, niveau int, rg *Regles, effets ...EffetVoie) *Feuille {
	t.Helper()
	f, err := NormaliserFeuille(raw, niveau, rg, Apports{Effets: effets})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// ---------------------------------------------------------------- comparaison

func comparerReference(t *testing.T, nom string, obtenu map[string]table) {
	t.Helper()
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	if err := enc.Encode(obtenu); err != nil {
		t.Fatal(err)
	}
	chemin := filepath.Join("testdata", "reference", nom+".json")
	if *majReference {
		if err := os.WriteFile(chemin, b.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	brut, err := os.ReadFile(chemin)
	if err != nil {
		t.Fatalf("référence absente (go test -maj) : %v", err)
	}
	var attendu, relu map[string]table
	if err := json.Unmarshal(brut, &attendu); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b.Bytes(), &relu); err != nil {
		t.Fatal(err)
	}
	for _, cas := range cles(attendu, relu) {
		for _, k := range cles(attendu[cas], relu[cas]) {
			a, okA := attendu[cas][k]
			o, okO := relu[cas][k]
			if okA != okO || !reflect.DeepEqual(a, o) {
				t.Errorf("%s / %s / %s : %v, attendu %v", nom, cas, k, o, a)
			}
		}
	}
}

func cles[V any](a, b map[string]V) []string {
	var l []string
	for k := range a {
		l = append(l, k)
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			l = append(l, k)
		}
	}
	slices.Sort(l)
	return l
}

// ---------------------------------------------------------------- cas

func TestReferenceValeursDerivees(t *testing.T) {
	rg := reglesReference.regles(t)
	magie := func(extra table) table {
		extra["carac_magie"] = "INT"
		if _, ok := extra["attaques"]; !ok {
			extra["attaques"] = troisAttaques()
		}
		return extra
	}
	paires := [6]int{14, 12, 16, 18, 10, 8}
	impaires := [6]int{13, 15, 11, 17, 19, 21}
	basses := [6]int{1, 3, 5, 7, 9, 8}
	c := map[string]table{}
	for niveau, v := range map[int][6]int{1: paires, 3: impaires, 2: basses} {
		c[fmt.Sprintf("valeurs_niveau_%d", niveau)] = projeter(feuille(t, entree(v, magie(table{})), niveau, rg))
	}
	c["divers"] = projeter(feuille(t, entree(impaires, magie(table{"def_divers": 3, "init_divers": -2, "att_divers": table{"C": 1, "D": -1, "M": 2}, "rd": 2, "crit": 19, "pm_max": 6, "pm": 5})), 4, rg))
	c["sans_magie"] = projeter(feuille(t, entree(paires, table{"carac_magie": "", "attaques": troisAttaques(), "att_divers": table{"M": 2}}), 3, rg, capa("att_m", 2, 1), capa("att", 1, 1)))
	c["sans_regles"] = projeter(feuille(t, entree(impaires, magie(table{})), 2, essai{}.regles(t)))
	c["sans_regles_de_degats"] = projeter(feuille(t, entree(basses, magie(table{})), 2, essai{Defense: 9}.regles(t)))
	comparerReference(t, "feuille_valeurs", c)
}

func TestReferenceBonus(t *testing.T) {
	rg := reglesReference.regles(t)
	valeurs := [6]int{13, 14, 12, 15, 11, 9}
	base := func(extra table) []byte {
		extra["carac_magie"], extra["pm_max"], extra["pm"], extra["rd"], extra["pv_actuel"] = "INT", 6, 6, 1, 17
		if _, ok := extra["attaques"]; !ok {
			extra["attaques"] = troisAttaques()
		}
		return entree(valeurs, extra)
	}
	voies := []EffetVoie{
		capa("def", 2, 3), capa("def", 1, 3, "rang"), capa("init", 0, 2, "niveau"), capa("pv", 2, 2, "rang", "niveau"),
		capa("pm", 1, 2, "SAG"), capa("rd", 1, 3, "rang"), capa("DEX", 3, 1), capa("FOR", 1, 3, "rang"),
		capa("att_d", 0, 1, "DEX"), capa("att_c", 1, 1), capa("att", 1, 1), capa("init", 0, 1, "DEX"), capa("INT", -2, 1),
	}
	objets := []table{
		objet("Casque de liège", "tete", true, nil, "def", 2, "init", -1),
		objet("Anneau de craie", "anneau", true, nil, "FOR", 2, "att_m", 1),
		objet("Second anneau", "anneau", true, nil, "pv", 5, "rd", 2),
		objet("Bottes rangées", "pieds", false, nil, "def", 9),
		objet("Serpe d'essai", "main_principale", true, table{"type": "C", "dm": "1d8", "mod": 2, "bonus_dm": 1}),
		objet("Arbalète d'essai", "main_secondaire", true, table{"type": "D", "dm": "2d6", "mod": -1, "bonus_dm": -3}),
		objet("Bâton rangé", "deux_mains", false, table{"type": "M", "dm": "1d4"}),
	}
	actifs := []table{
		actif(1, "Onguent", "combat", "", 0, "FOR", 2, "def", -2, "pv", 3, "pm", -1, "rd", 1, "init", 4),
		actif(2, "Brume", "rounds", "", 3, "att", -1, "dm", 2, "att_c", 2, "dm_d", -2),
		actif(3, "Fil d'argent", "main", "Gourdin", 0, "arme_att", 3, "arme_dm", -4),
		actif(4, "Veille", "jour", "", 0, "att_m", -3, "dm_m", 1, "DEX", -4),
	}
	c := map[string]table{}
	c["voies"] = projeter(feuille(t, base(table{}), 5, rg, voies...))
	c["objets"] = projeter(feuille(t, base(table{"inventaire": objets}), 5, rg))
	c["effets_actifs"] = projeter(feuille(t, base(table{"effets_actifs": actifs}), 5, rg))
	f := feuille(t, base(table{"inventaire": objets, "effets_actifs": actifs}), 5, rg, voies...)
	c["tout"] = projeter(f)
	// les bonus figés au moment de poser un effet, avec les modificateurs de cette feuille
	figes := table{}
	figer := []modele.BonusEffet{
		{Cible: "def", Valeur: 1, ParRang: true}, {Cible: "att", Niveau: true}, {Cible: "dm", Valeur: -1, Carac: "DEX"},
		{Cible: "init", Carac: "FOR", Niveau: true}, {Cible: "rd"},
	}
	for i := range figer {
		figer[i].Cible, figer[i].Carac = cible(figer[i].Cible), strings.ToLower(figer[i].Carac)
	}
	l, err := f.FigerBonus(figer, 5, 3, rg)
	if err != nil {
		t.Fatal(err)
	}
	for i, b := range l {
		figes[fmt.Sprintf("%d.%s", i, court(b.Cible))] = b.Valeur
	}
	c["figes"] = figes
	comparerReference(t, "feuille_bonus", c)
}

func TestReferenceExpirations(t *testing.T) {
	rg := reglesReference.regles(t)
	raw := entree([6]int{12, 12, 12, 12, 12, 12}, table{"carac_magie": "INT", "effets_actifs": []table{
		actif(1, "Un", "rounds", "", 1, "def", 1), actif(2, "Deux", "rounds", "", 2, "def", 2), actif(3, "Trois", "combat", "", 0, "def", 3),
		actif(4, "Quatre", "repos", "", 0, "def", -4), actif(5, "Cinq", "jour", "", 0, "def", 5), actif(6, "Six", "main", "", 0, "def", 6),
	}})
	c := map[string]table{}
	for nom, faire := range map[string]func(f *Feuille) []EffetActif{
		"round":       func(f *Feuille) []EffetActif { l, _ := f.DecompterRound(); return l },
		"combat":      func(f *Feuille) []EffetActif { return f.Expirer("combat", false, false) },
		"repos":       func(f *Feuille) []EffetActif { return f.Expirer("repos:halte", false, false) },
		"repos_jour":  func(f *Feuille) []EffetActif { return f.Expirer("repos:nuit", true, false) },
		"jour":        func(f *Feuille) []EffetActif { return f.Expirer("jour", true, false) },
		"jour_joueur": func(f *Feuille) []EffetActif { return f.Expirer("repos:nuit", true, true) },
	} {
		f := feuille(t, raw, 2, rg)
		var finis []string
		for _, e := range faire(f) {
			finis = append(finis, fmt.Sprint(e.ID))
		}
		f.Deriver(2, rg)
		p := projeter(f)
		p["finis"] = strings.Join(finis, ",")
		c[nom] = p
	}
	comparerReference(t, "feuille_expirations", c)
}

func TestReferenceBornes(t *testing.T) {
	rg := reglesReference.regles(t)
	v := [6]int{12, 12, 12, 12, 12, 12}
	trop := table{"pv_actuel": 99, "pm": 40, "pm_max": 5, "pc": 9, "pc_max": 2, "pr": 9, "pr_max": 3, "carac_magie": "INT"}
	bonus := []EffetVoie{capa("pv", 6, 1), capa("pm", 4, 1)}
	c := map[string]table{}
	c["plafond_saisi"] = projeter(feuille(t, entree(v, trop), 2, rg))
	c["plafond_avec_bonus"] = projeter(feuille(t, entree(v, trop), 2, rg, bonus...))
	c["plafond_abaisse"] = projeter(feuille(t, entree(v, trop), 2, rg, capa("pv", -20, 1), capa("pm", -9, 1)))
	c["pv_negatifs"] = projeter(feuille(t, entree(v, table{"pv_actuel": -5}), 2, rg))
	relue, err := RelireFeuille(entree(v, trop), 2, essai{}.regles(t))
	if err != nil {
		t.Fatal(err)
	}
	c["relue"] = projeter(relue)
	c["neuve"] = projeter(FeuilleNeuve(rg))
	haute := reglesReference
	haute.Min = 13
	c["neuve_valeur_min"] = projeter(FeuilleNeuve(haute.regles(t)))
	refus := table{}
	for nom, raw := range map[string][]byte{
		"valeur_haute": entree([6]int{26, 10, 10, 10, 10, 10}, nil), "valeur_basse": entree([6]int{0, 10, 10, 10, 10, 10}, nil),
		"pv_nuls": entree(v, table{"pv": 0}), "rd_negative": entree(v, table{"rd": -1}), "crit_1": entree(v, table{"crit": 1}),
		"crit_21": entree(v, table{"crit": 21}), "crit_2": entree(v, table{"crit": 2}), "pm_negatifs": entree(v, table{"pm": -1}),
		"de_inconnu": entree(v, table{"dv": "d10"}),
	} {
		_, err := NormaliserFeuille(raw, 1, rg, Apports{})
		refus[nom] = err != nil
	}
	c["refus"] = refus
	comparerReference(t, "feuille_bornes", c)
}

func TestReferenceMontees(t *testing.T) {
	rg := reglesReference.regles(t)
	f := feuille(t, entree([6]int{12, 12, 15, 12, 12, 12}, table{
		"dv": "d8", "pv_actuel": 9, "pm_max": 3, "pm": 1, "carac_magie": "INT", "capacites": "Note d'essai",
		"attaques": troisAttaques(),
		"voies":    []table{{"nom": "Voie du gué", "rang": 1, "capacites": []string{"Pas sûr", "Agile"}}, {"nom": "Voie des joncs", "origine": "rare", "rang": 0}},
	}), 2, rg)
	tisseur := map[string]any{"gain_pm": 2} // ce que pose le métier du PJ
	f.apports.Champs = tisseur
	c := map[string]table{"depart": projeter(f)}
	nombre := func(n int) *int { return &n }
	monter := func(nom string, f *Feuille, niveau int, rg *Regles, ch ChoixMontee) {
		_, err := f.Monter(niveau, ch, rg, 1)
		if err == nil {
			f.Deriver(niveau, rg)
		}
		p := projeter(f)
		p["refus"] = err != nil
		c[nom] = p
	}
	annuler := func(nom string, f *Feuille, niveau int) {
		_, err := f.Annuler(niveau, rg)
		if err == nil {
			f.Deriver(niveau-1, rg)
		}
		p := projeter(f)
		p["refus"] = err != nil
		c[nom] = p
	}
	monter("1_niveau_3", f, 3, rg, ChoixMontee{Des: []int{5}, Rangs: []ChoixRang{{Voie: 0, Rang: 2}}})
	monter("2_de_trop_grand", f, 4, rg, ChoixMontee{Des: []int{9}, Etapes: map[string]string{"don": "Vue"}})
	monter("3_trop_cher", f, 4, rg, ChoixMontee{Des: []int{1}, Rangs: []ChoixRang{{Voie: 1, Rang: 2}}, Etapes: map[string]string{"don": "Vue"}})
	monter("4_niveau_4", f, 4, rg, ChoixMontee{Des: []int{1}, Rangs: []ChoixRang{{Voie: 0, Rang: 3}}, Etapes: map[string]string{"don": "Vue"}})
	annuler("5_annuler_4", f, 4)
	annuler("6_annuler_3", f, 3)
	annuler("7_rien_a_annuler", f, 2)

	faible := feuille(t, entree([6]int{10, 10, 1, 10, 10, 10}, table{"dv": "d6"}), 1, rg)
	faible.apports.Champs = tisseur
	monter("pv_au_minimum", faible, 2, rg, ChoixMontee{Des: []int{1}})
	sans := reglesReference
	sans.Progression = ""
	libre := sans.regles(t)
	g := feuille(t, entree([6]int{10, 10, 10, 10, 10, 10}, table{"voies": []table{{"nom": "Voie du gué", "rang": 0}}}), 1, libre)
	monter("saisie_libre", g, 2, libre, ChoixMontee{Vie: nombre(7), Rangs: []ChoixRang{{Voie: 0, Rang: 2}}})
	comparerReference(t, "feuille_montees", c)
}
