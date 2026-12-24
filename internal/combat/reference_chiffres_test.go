package combat

// Chiffres de référence du combat, figés avant la refonte des packs (ADR 0001, préalable du lot 1) :
// des combats complets joués par Etat.Appliquer avec des dés fixés, chaque pas projeté vers une
// table plate clé → valeur (projeter), dont on ne garde que ce qui change. Ni identifiant, ni heure,
// ni texte du journal. Quand les structures changent, seuls les aides et la projection se
// réécrivent. « -maj » régénère testdata/reference. Règles et combattants inventés.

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

	"github.com/Tchyze/cof_dm/internal/des"
	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/modele"
)

var majReference = flag.Bool("maj", false, "régénérer les fichiers de référence")

type table = map[string]any

// ---------------------------------------------------------------- projection

// projeter : la seule fonction qui lit un combat.
func projeter(st *Etat) table {
	nom := func(id string) string {
		if c, ok := st.Cbts[id]; ok {
			return c.Nom
		}
		return ""
	}
	t := table{"round": st.Round, "tour": st.Tour, "termine": st.Termine, "fin": st.Fin, "issue": st.Issue()}
	var ordre []string
	for _, id := range st.Ordre {
		ordre = append(ordre, nom(id))
	}
	t["ordre"] = strings.Join(ordre, ", ")
	for _, c := range st.Cbts {
		p := "c." + c.Nom + "."
		t[p+"pv"], t[p+"pv_max"], t[p+"pm"], t[p+"pm_max"], t[p+"pc"] = c.Pv, c.PvMax, c.res("pm").Actuel, c.res("pm").Max, c.res("pc").Actuel
		t[p+"def"], t[p+"init"], t[p+"init_eff"], t[p+"rd"], t[p+"crit"] = c.val("v.defense"), c.val("v.initiative"), st.InitEffective(c), c.val("champ.rd"), c.Crit
		for e, d := range c.Etats {
			t[p+"etat."+e] = int(d)
		}
		for k, v := range c.Act {
			if v {
				t[p+"act."+k] = true
			}
		}
		for i, a := range c.Attaques {
			t[fmt.Sprintf("%satt.%d.bonus", p, i)], t[fmt.Sprintf("%satt.%d.dm", p, i)] = a.Bonus, a.Dm
		}
		for _, e := range c.Effets {
			t[fmt.Sprintf("%seffet.%d.%s", p, e.ID, e.Origine)] = e.Restant
		}
		for k, v := range c.Usages {
			t[p+"usage."+k] = v
		}
		for _, u := range c.Utilise {
			t[p+"utilise."+u] = true
		}
		if c.Cible != nil {
			t[p+"cible"] = nom(*c.Cible)
		}
	}
	entier := func(k string, v *int) {
		if v != nil {
			t[k] = *v
		}
	}
	if r := st.Resultat; r != nil {
		t["res.att"], t["res.cible"], t["res.verdict"], t["res.type"] = nom(r.Att), nom(r.Cible), r.Verdict, map[string]string{"contact": "C", "distance": "D", "magie": "M"}[r.Type]
		t["res.nat"], t["res.de"], t["res.total"], t["res.def"], t["res.rd"] = r.Nat, r.De, r.Total, r.Seuil, nombre(r.Jet.Lus["cible.champ.rd"])
		t["res.dm_expr"], t["res.auto_crit"], t["res.chance"] = r.DmExpr, r.AutoCrit, len(r.Depenses) > 0
		t["res.sans_dm"], t["res.dm_reel"] = r.SansDm, r.DmReel
		entier("res.brut", r.Brut)
		entier("res.final", r.Final)
		entier("res.applique", r.Applique)
	}
	if r := st.Test; r != nil {
		jet := func(p string, j JetTest) {
			t[p+"qui"], t[p+"carac"], t[p+"de"], t[p+"nat"], t[p+"mod"] = j.Nom, strings.ToUpper(j.Carac), j.De, j.Nat, j.Mod
			t[p+"des"], t[p+"divers"], t[p+"chance"], t[p+"total"], t[p+"critique"] = fmt.Sprint(j.Des), j.Divers, len(j.Depenses) > 0, j.Total, j.Critique
		}
		jet("test.", r.Jet)
		if r.Opposant != nil {
			jet("test.opp.", *r.Opposant)
		}
		t["test.difficulte"], t["test.reussi"], t["test.etat_applique"] = r.Difficulte, r.Reussi, r.EtatApplique
	}
	for i, e := range st.Evts {
		t[fmt.Sprintf("evt.%03d", i)] = fmt.Sprintf("r%d %s %s>%s %s nat=%d/d%d dm=%d perte=%d pv=%d pc=%v", e.R, e.T, e.AN, e.CN, e.V, e.Nat, e.De, e.Dm, e.Perte, e.PvC, e.Pc)
	}
	for _, j := range st.Jets {
		t[fmt.Sprintf("jet.%d", j.ID)] = fmt.Sprintf("%s %s %s perte=%v", nom(j.Cbt), j.Formule, j.Cible, j.Perte)
	}
	for _, p := range st.Courbe {
		t[fmt.Sprintf("courbe.%02d", p.R)] = fmt.Sprintf("%d/%d", p.Pv, p.Max)
	}
	if r := st.Recap; r != nil {
		t["recap.issue"], t["recap.rounds"], t["recap.vaincus"], t["recap.ennemis"] = r.Issue, r.Rounds, r.Vaincus, r.Ennemis
		t["recap.tombes"] = strings.Join(r.Tombes, ", ")
		if r.Heros != nil {
			t["recap.heros"] = r.Heros.Nom
		}
		for i, m := range r.Moments {
			t[fmt.Sprintf("recap.moment.%d", i)] = m.Cle + " " + m.Qui
		}
		for i, p := range r.Courbe {
			t[fmt.Sprintf("recap.courbe.%02d", i)] = fmt.Sprintf("r%d %d/%d", p.R, p.Pv, p.Max)
		}
		for _, b := range r.Pjs {
			t["recap.pj."+b.Nom] = fmt.Sprintf("infliges=%d subis=%d touches=%d tentatives=%d critiques=%d rates=%d echecs=%d abattus=%d soins=%d tombe=%v meilleur=%d titre=%s",
				b.Infliges, b.Subis, b.Touches, b.Tentatives, b.Critiques, b.Rates, b.Echecs, b.Abattus, b.Soins, b.Tombe, b.MeilleurCoup, b.Titre)
		}
	}
	return t
}

// ---------------------------------------------------------------- entrées

// reglesReference : des règles de combat inventées ; aucune quand nil est voulu.
func reglesReference() *Regles { return reglesDuPack(nil) }

func attaqueEssai(nom, typ string, bonus int, dm string) fiches.Attaque {
	return fiches.Attaque{Nom: nom, Type: typ, Bonus: bonus, Dm: dm}
}

func carac(forc, dex, con, intel, sag, cha int) map[string]int {
	return map[string]int{"for": forc, "dex": dex, "con": con, "int": intel, "sag": sag, "cha": cha}
}

// troupe : les combattants de référence, sous leur nom.
func troupe(noms ...string) []*Combattant {
	atk := []fiches.Attaque{attaqueEssai("Lame", "contact", 4, "1d8+3"), attaqueEssai("Fronde", "distance", 1, "1d6"), attaqueEssai("Trait", "magie", 2, "2d4+1d6-1"), attaqueEssai("Geste", "contact", 0, "")}
	fiche := map[string]struct {
		f    F
		camp string
		kind string
	}{
		"Aldo": {F{ID: 1, Init: 14, Defense: 16, Pv: 30, Pc: 3, Pm: 6, PmMax: 8, Crit: 20, Attaques: atk, Carac: carac(3, 1, 2, 0, -1, 0), Sag: 8,
			Actives: []CapaciteActive{{Cle: "souffle", Nom: "Souffle", Fois: 2, Par: "combat"}, {Cle: "veille", Nom: "Veille", Fois: 2, Par: "jour", Deja: 1}, {Cle: "cri", Nom: "Cri"}}}, "pj", "pj"},
		"Zora":  {F{ID: 2, Init: 14, Defense: 13, Pv: 22, PvActuel: entierPtr(18), Pc: 1, Crit: 18, Attaques: atk, Carac: carac(0, 3, 1, 2, 2, -2), Superieures: []string{"dex"}, Sag: 15}, "pj", "pj"},
		"Brute": {F{ID: 3, Init: 14, Defense: 14, Pv: 40, Rd: 2, Attaques: atk, Carac: carac(4, -1, 3, -2, 0, -1), Superieures: []string{"for"}}, "ennemi", "monstre"},
		"Rat":   {F{ID: 4, Init: 9, Defense: 11, Pv: 6, Rd: 9, Crit: 19, Attaques: atk, Carac: carac(-3, 4, -2, -4, 1, -3), Sbire: true}, "ennemi", "monstre"},
		"Guide": {F{ID: 5, Init: 16, Defense: 12, Pv: 10, Pm: 3, Attaques: atk, Carac: carac(1, 1, 1, 1, 1, 1)}, "allie", "pnj"},
	}
	var out []*Combattant
	for _, n := range noms {
		x := fiche[n]
		x.f.Nom = n
		c := depuis(x.f, x.camp, "", x.kind)
		// identifiant fixe : le récapitulatif départage les ex æquo dans l'ordre des identifiants
		c.ID = n
		out = append(out, c)
	}
	return out
}

func entierPtr(n int) *int { return &n }

// a : une action ; les champs att, cible, id et opposant se donnent par le nom du combattant.
func a(type_ string, champs table) table {
	t := table{"type": type_}
	for k, v := range champs {
		t[k] = v
	}
	return t
}

// frappe : une attaque au mode donné ; nat ≠ 0 : le dé lancé à la table.
func frappe(att, cible string, idx int, mode string, nat int, reste ...table) table {
	t := a("attaque", table{"att": att, "cible": cible, "attaque": idx, "mode": mode, "act": "G"})
	if nat != 0 {
		t["nat"] = nat
	}
	for _, r := range reste {
		for k, v := range r {
			t[k] = v
		}
	}
	return t
}

type pas struct {
	nom    string
	action table
	des    []int // les dés que l'action doit lancer, dans l'ordre
	// libre : les dés lancés ne comptent pas (la pose d'un effet récurrent lance sa formule pour la
	// vérifier, sans rien en faire)
	libre bool
}

// ---------------------------------------------------------------- jeu et comparaison

// jouer déroule les pas et note, à chacun, ce qui a changé dans la projection.
func jouer(t *testing.T, fichier string, rg *Regles, saisie bool, cbts []*Combattant, pasAPas []pas) {
	t.Helper()
	jouerAvec(t, fichier, rg, saisie, cbts, pasAPas, projeter)
}

// jouerAvec : le même déroulé, vu par une autre projection.
func jouerAvec(t *testing.T, fichier string, rg *Regles, saisie bool, cbts []*Combattant, pasAPas []pas, projeter func(*Etat) table) {
	t.Helper()
	ancienC, ancienD := De, des.De
	defer func() { De, des.De = ancienC, ancienD }()
	var file []int
	var faces []string
	var courant string
	tirer := func(f int) int {
		if len(file) == 0 {
			t.Fatalf("%s : dé d%d non prévu", courant, f)
		}
		v := file[0]
		file = file[1:]
		if v > f {
			t.Fatalf("%s : %d sur un d%d", courant, v, f)
		}
		faces = append(faces, fmt.Sprintf("d%d=%d", f, v))
		return v
	}
	De, des.De = tirer, tirer

	st := Nouveau("Référence", cbts, rg)
	st.SaisirDes(saisie)
	avant := projeter(st)
	journal := []table{{"pas": "depart", "change": avant}}
	for i, p := range pasAPas {
		courant = fmt.Sprintf("%02d %s", i+1, p.nom)
		file, faces = slices.Clone(p.des), nil
		ligne := table{"pas": courant}
		if p.libre {
			De, des.De = func(int) int { return 1 }, func(int) int { return 1 }
		}
		copie, err := json.Marshal(st)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.Appliquer(action(t, st, p.action)); err != nil {
			// comme le serveur : une action refusée ne laisse rien
			ligne["refus"] = true
			relu := &Etat{}
			if err := json.Unmarshal(copie, relu); err != nil {
				t.Fatal(err)
			}
			relu.Regler(rg)
			relu.SaisirDes(saisie)
			relu.Normaliser()
			st = relu
		}
		De, des.De = tirer, tirer
		if len(file) > 0 {
			t.Fatalf("%s : dés non lancés %v", courant, file)
		}
		if faces != nil {
			ligne["des"] = strings.Join(faces, " ")
		}
		apres := projeter(st)
		change := table{}
		for k, v := range apres {
			if w, ok := avant[k]; !ok || !reflect.DeepEqual(v, w) {
				change[k] = v
			}
		}
		for k := range avant {
			if _, ok := apres[k]; !ok {
				change[k] = nil
			}
		}
		ligne["change"] = change
		journal = append(journal, ligne)
		avant = apres
	}
	comparerReference(t, fichier, journal)
}

// action : l'action telle que l'écran l'envoie, les noms remplacés par les identifiants.
func action(t *testing.T, st *Etat, champs table) Action {
	t.Helper()
	m := table{}
	for k, v := range champs {
		if s, ok := v.(string); ok && (k == "att" || k == "cible" || k == "id" || k == "opposant") {
			for id, c := range st.Cbts {
				if c.Nom == s {
					v = id
				}
			}
		}
		m[k] = v
	}
	b, err := json.Marshal(traduire(m))
	if err != nil {
		t.Fatal(err)
	}
	var p Action
	if err := json.Unmarshal(b, &p); err != nil {
		t.Fatal(err)
	}
	if e, ok := champs["pose"].(fiches.EffetActif); ok {
		p.Pose = &e
	}
	return p
}

// nombre : un entier, relu ou non d'un combat enregistré.
func nombre(v any) int {
	if x, ok := v.(float64); ok {
		return int(x)
	}
	n, _ := v.(int)
	return n
}

// traduire : les actions des références sont écrites sous les noms courts des tests.
func traduire(m table) table {
	valeurs := func(de table) (v, r table) {
		v, r = table{}, table{}
		for k, cle := range map[string]string{"init": "v.initiative", "defense": "v.defense", "rd": "champ.rd", "sag": "carac.sag"} {
			if x, ok := de[k]; ok {
				v[cle] = x
			}
		}
		if x, ok := de["pc"]; ok {
			r["pc"] = table{"actuel": x, "max": x}
		}
		if len(r) > 0 {
			return v, table{"ressources": r}
		}
		return v, r
	}
	switch m["type"] {
	case "chance":
		m["type"], m["sur"] = "depense", m["cle"]
		delete(m, "cle")
	case "pm":
		m["type"], m["cle"] = "ressource", "pm"
	}
	if x, ok := m["cout_pm"]; ok {
		m["cout"] = table{"pm": x}
	}
	for _, k := range []string{"champs", "fiche"} {
		x, ok := m[k].(table)
		if !ok {
			continue
		}
		v, r := valeurs(x)
		y := table{"valeurs": v}
		for k, z := range x {
			y[k] = z
		}
		for k, z := range r {
			y[k] = z
		}
		m[k] = y
	}
	return m
}

func comparerReference(t *testing.T, nom string, obtenu []table) {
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
	var attendu, relu []table
	if err := json.Unmarshal(brut, &attendu); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b.Bytes(), &relu); err != nil {
		t.Fatal(err)
	}
	if len(attendu) != len(relu) {
		t.Fatalf("%s : %d pas, attendu %d", nom, len(relu), len(attendu))
	}
	for i := range attendu {
		if !reflect.DeepEqual(attendu[i], relu[i]) {
			o, _ := json.Marshal(relu[i])
			w, _ := json.Marshal(attendu[i])
			t.Fatalf("%s, premier écart :\nobtenu  %s\nattendu %s", nom, o, w)
		}
	}
}

// ---------------------------------------------------------------- combats

func etat(id, nom string, duree int) table {
	return a("etat", table{"id": id, "etat": nom, "duree": duree})
}

func sansEtat(id, nom string) table { return a("retirer_etat", table{"id": id, "etat": nom}) }

func TestReferenceAttaques(t *testing.T) {
	jouer(t, "attaques", reglesReference(), false, troupe("Aldo", "Zora", "Brute", "Rat"), []pas{
		{nom: "touche_a_egalite", action: frappe("Aldo", "Brute", 0, "manuel", 10), des: []int{6}},
		{nom: "rate_de_un", action: frappe("Aldo", "Brute", 0, "manuel", 9)},
		{nom: "divers", action: frappe("Aldo", "Brute", 0, "manuel", 9, table{"divers": 1}), des: []int{1}},
		{nom: "critique_maximum", action: frappe("Aldo", "Brute", 0, "manuel", 20), des: []int{8}},
		{nom: "critique_etendu", action: frappe("Zora", "Brute", 0, "manuel", 18), des: []int{4}},
		{nom: "sous_le_critique_etendu", action: frappe("Zora", "Brute", 0, "manuel", 17), des: []int{4}},
		{nom: "echec_naturel_malgre_total", action: frappe("Zora", "Rat", 0, "manuel", 1, table{"divers": 30})},
		{nom: "rd_superieure_aux_dm", action: frappe("Aldo", "Rat", 1, "manuel", 15), des: []int{3}},
		{nom: "plusieurs_des_et_moins", action: frappe("Aldo", "Brute", 2, "manuel", 14), des: []int{4, 3, 6}},
		{nom: "appliquer", action: a("appliquer_dm", table{"valeur": 9})},
		{nom: "appliquer_deux_fois", action: a("appliquer_dm", table{"valeur": 9})},
		{nom: "sans_formule", action: frappe("Aldo", "Brute", 3, "manuel", 15)},
		{nom: "formule_remplacee", action: frappe("Aldo", "Brute", 0, "manuel", 15, table{"dm": "3d6+2"}), des: []int{1, 2, 3}},
		{nom: "ignorer", action: a("ignorer_dm", nil)},
		{nom: "nat_hors_du_de", action: frappe("Aldo", "Brute", 0, "manuel", 21)},
		{nom: "etat_attaquant", action: etat("Aldo", "Ébloui", 0)},
		{nom: "ebloui_contact", action: frappe("Aldo", "Brute", 0, "manuel", 10), des: []int{}},
		{nom: "ebloui_distance", action: frappe("Aldo", "Brute", 1, "manuel", 18), des: []int{}},
		{nom: "ebloui_cible", action: frappe("Brute", "Aldo", 0, "manuel", 9), des: []int{2}},
		{nom: "fin_ebloui", action: sansEtat("Aldo", "Ébloui")},
		{nom: "de_reduit", action: etat("Aldo", "Fourbu", 0)},
		{nom: "de_reduit_trop", action: frappe("Aldo", "Brute", 0, "manuel", 13)},
		{nom: "maximum_reduit_sans_critique", action: frappe("Aldo", "Brute", 0, "manuel", 12), des: []int{5}},
		{nom: "de_le_plus_petit", action: etat("Aldo", "Vaseux", 0)},
		{nom: "d8_automatique", action: frappe("Aldo", "Brute", 0, "", 0), des: []int{8}},
		{nom: "fin_fourbu", action: sansEtat("Aldo", "Fourbu")},
		{nom: "fin_vaseux", action: sansEtat("Aldo", "Vaseux")},
		{nom: "petrifie", action: etat("Brute", "Pétrifié", 0)},
		{nom: "critique_automatique", action: frappe("Aldo", "Brute", 0, "manuel", 2), des: []int{2}},
		{nom: "critique_automatique_sur_un", action: frappe("Aldo", "Brute", 0, "manuel", 1), des: []int{2}},
		{nom: "fin_petrifie", action: sansEtat("Brute", "Pétrifié")},
		{nom: "rate", action: frappe("Aldo", "Brute", 0, "manuel", 5)},
		{nom: "chance_qui_touche", action: a("chance", nil), des: []int{7}},
		{nom: "chance_deux_fois", action: a("chance", nil)},
		{nom: "rate_de_loin", action: frappe("Aldo", "Brute", 0, "manuel", 2)},
		{nom: "chance_insuffisante", action: a("chance", nil), des: []int{}},
		{nom: "chance_sur_echec_naturel", action: frappe("Aldo", "Brute", 0, "manuel", 1)},
		{nom: "chance_echec", action: a("chance", nil)},
		{nom: "plus_de_chance", action: frappe("Aldo", "Brute", 0, "manuel", 3)},
		{nom: "chance_encore_disponible", action: a("chance", nil)},
		{nom: "chance_d_un_ennemi", action: frappe("Brute", "Aldo", 0, "manuel", 3)},
		{nom: "chance_ennemi_refusee", action: a("chance", nil)},
		{nom: "de_et_dm_automatiques", action: frappe("Aldo", "Brute", 0, "", 0), des: []int{20, 7}},
		{nom: "attaque_de_soi", action: frappe("Aldo", "Aldo", 0, "", 0)},
		{nom: "reel_touche", action: frappe("Aldo", "Brute", 0, "reel", 15)},
		{nom: "reel_dm_saisis", action: a("appliquer_dm", table{"cle": "des", "valeur": 11})},
		{nom: "reel_critique", action: frappe("Aldo", "Brute", 0, "reel", 20)},
		{nom: "reel_critique_dm", action: a("appliquer_dm", table{"cle": "des", "valeur": 7})},
		{nom: "reel_rate", action: frappe("Aldo", "Brute", 0, "reel", 2)},
		{nom: "reel_rate_sans_dm", action: a("appliquer_dm", table{"cle": "des", "valeur": 7})},
		{nom: "reel_chance", action: frappe("Zora", "Brute", 0, "reel", 6)},
		{nom: "reel_chance_touche", action: a("chance", nil)},
		{nom: "reel_chance_dm", action: a("appliquer_dm", table{"cle": "des", "valeur": 4})},
	})
}

func TestReferenceMagieEtCapacites(t *testing.T) {
	jouer(t, "magie", reglesReference(), false, troupe("Aldo", "Brute", "Zora"), []pas{
		{nom: "sort", action: frappe("Aldo", "Brute", 2, "manuel", 15, table{"cout_pm": 2}), des: []int{1, 1, 1}},
		{nom: "sort_rate_paye", action: frappe("Aldo", "Brute", 2, "manuel", 2, table{"cout_pm": 3})},
		{nom: "sort_trop_cher", action: frappe("Aldo", "Brute", 2, "manuel", 15, table{"cout_pm": 9})},
		{nom: "sort_cout_negatif", action: frappe("Aldo", "Brute", 2, "manuel", 15, table{"cout_pm": -1})},
		{nom: "depense", action: a("pm", table{"id": "Aldo", "sens": "depense", "valeur": 1})},
		{nom: "depense_trop", action: a("pm", table{"id": "Aldo", "sens": "depense", "valeur": 1})},
		{nom: "recupere_au_maximum", action: a("pm", table{"id": "Aldo", "valeur": 20})},
		{nom: "sans_mana", action: a("pm", table{"id": "Brute", "valeur": 1})},
		{nom: "capacite_dm_et_etat", action: a("capacite", table{"id": "Aldo", "cible": "Brute", "capacite": "souffle", "dm": "2d6+1", "etat": "Ébloui", "duree": 2, "cout_pm": 2}), des: []int{3, 4}},
		{nom: "capacite_soin", action: a("capacite", table{"id": "Aldo", "cible": "Aldo", "capacite": "cri", "soin": "1d4"}), des: []int{3}},
		{nom: "blessure", action: a("pv", table{"id": "Zora", "sens": "degats", "valeur": 12})},
		{nom: "soin_fixe", action: a("capacite", table{"id": "Aldo", "cible": "Zora", "capacite": "cri", "soin": "50"})},
		{nom: "capacite_attaque", action: frappe("Aldo", "Brute", 0, "manuel", 15, table{"capacite": "souffle"}), des: []int{2}},
		{nom: "capacite_epuisee", action: frappe("Aldo", "Brute", 0, "manuel", 15, table{"capacite": "souffle"})},
		{nom: "capacite_par_jour", action: a("capacite", table{"id": "Aldo", "capacite": "veille"})},
		{nom: "capacite_par_jour_epuisee", action: a("capacite", table{"id": "Aldo", "capacite": "veille"})},
		{nom: "usage_note", action: a("usage", table{"id": "Brute", "cle": "Rugissement", "valeur": true})},
		{nom: "usage_deja", action: a("usage", table{"id": "Brute", "cle": "Rugissement", "valeur": true})},
		{nom: "usage_rendu", action: a("usage", table{"id": "Brute", "cle": "Rugissement", "valeur": false})},
	})
}

func TestReferenceActions(t *testing.T) {
	att := func(cible, act string) table { // au tour d'Aldo ou du courant, sans action gratuite
		return frappe("Aldo", cible, 0, "manuel", 2, table{"act": act})
	}
	utilisee := func(cle string) table { return a("action_utilisee", table{"cle": cle, "valeur": true}) }
	suivant := a("suivant", nil)
	jouer(t, "actions", reglesReference(), false, troupe("Guide", "Aldo", "Zora", "Brute"), []pas{
		{nom: "pas_son_tour", action: att("Brute", "A")},
		{nom: "vers_zora", action: suivant},
		{nom: "vers_aldo", action: suivant},
		{nom: "attaque", action: att("Brute", "A")},
		{nom: "seconde_attaque", action: att("Brute", "A")},
		{nom: "gratuite", action: att("Brute", "G")},
		{nom: "mouvement", action: utilisee("M")},
		{nom: "second_mouvement", action: utilisee("M")},
		{nom: "limitee_refusee", action: utilisee("L")},
		{nom: "vers_brute", action: suivant},
		{nom: "vers_guide", action: suivant},
		{nom: "vers_zora_2", action: suivant},
		{nom: "vers_aldo_2", action: suivant},
		{nom: "limitee", action: att("Brute", "L")},
		{nom: "suite_limitee", action: att("Brute", "LS")},
		{nom: "apres_limitee", action: att("Brute", "A")},
		{nom: "mouvement_apres_limitee", action: utilisee("M")},
		{nom: "posture_refusee", action: a("defense", table{"etat": "En garde"})},
		{nom: "precedent", action: a("precedent", nil)},
		{nom: "suivant_rend", action: suivant},
		{nom: "suite_sans_limitee", action: att("Brute", "LS")},
		{nom: "posture", action: a("defense", table{"etat": "En garde"})},
		{nom: "def_en_garde_rate", action: frappe("Brute", "Aldo", 0, "manuel", 13)},
		{nom: "def_en_garde_touche", action: frappe("Brute", "Aldo", 0, "manuel", 14), des: []int{1}},
		{nom: "posture_limitee_refusee", action: a("defense", table{"etat": "Retranché"})},
		{nom: "pataud", action: etat("Brute", "Pataud", 0)},
		{nom: "vers_brute_2", action: suivant},
		{nom: "pataud_bouge", action: utilisee("M")},
		{nom: "pataud_attaque", action: frappe("Brute", "Aldo", 0, "manuel", 2, table{"act": "A"})},
		{nom: "pataud_limitee", action: utilisee("L")},
		{nom: "vers_guide_2", action: suivant},
		{nom: "sonne_zora", action: etat("Zora", "Sonné", 1)},
		{nom: "vers_zora_3", action: suivant},
		{nom: "sonne_bloque", action: utilisee("M")},
		{nom: "sonne_gratuite", action: frappe("Zora", "Brute", 0, "manuel", 15)},
		{nom: "vers_aldo_3_fin_posture", action: suivant},
		{nom: "retranche", action: a("defense", table{"etat": "Retranché"})},
		{nom: "apres_retranche", action: att("Brute", "A")},
		{nom: "a_terre", action: a("pv", table{"id": "Guide", "sens": "degats", "valeur": 99})},
		{nom: "gratuite_a_terre", action: frappe("Guide", "Brute", 0, "manuel", 15)},
		{nom: "vers_brute_3", action: suivant},
		{nom: "saute_le_tombe", action: suivant},
	})
}

func TestReferenceInitiative(t *testing.T) {
	jouer(t, "initiative", reglesReference(), false, troupe("Rat", "Brute", "Aldo", "Zora"), []pas{
		{nom: "ebloui", action: etat("Zora", "Ébloui", 0)},
		{nom: "trier", action: a("trier", nil)},
		{nom: "ahuri", action: etat("Rat", "Ahuri", 0)},
		{nom: "monter", action: a("deplacer", table{"id": "Rat", "sens": "haut"})},
		{nom: "descendre", action: a("deplacer", table{"id": "Aldo", "sens": "bas"})},
		{nom: "modifier", action: a("modifier", table{"id": "Rat", "champs": table{"init": 30, "defense": 17, "pv": 4}})},
		{nom: "trier_2", action: a("trier", nil)},
		{nom: "s1", action: a("suivant", nil)},
		{nom: "s2", action: a("suivant", nil)},
		{nom: "s3", action: a("suivant", nil)},
		{nom: "s4_nouveau_round", action: a("suivant", nil)},
		{nom: "ajouter", action: a("ajouter", table{"qte": 2, "camp": "ennemi", "fiche": table{"nom": "Loup", "init": 12, "pv": 5, "defense": 10}})},
		{nom: "retirer", action: a("retirer", table{"id": "Loup 1"})},
		{nom: "retirer_le_courant", action: a("retirer", table{"id": "Rat"})},
	})
}

func TestReferenceTests(t *testing.T) {
	test := func(id, c string, diff int, reste table) table {
		t := a("test", table{"id": id, "carac": strings.ToLower(c), "difficulte": diff})
		for k, v := range reste {
			t[k] = v
		}
		return t
	}
	opp := func(id string) table { return table{"opposant": id} }
	chance := a("chance", table{"cle": "test"})
	jouer(t, "tests", reglesReference(), false, troupe("Aldo", "Zora", "Brute", "Rat"), []pas{
		{nom: "reussi_egalite", action: test("Aldo", "FOR", 13, nil), des: []int{10}},
		{nom: "rate", action: test("Aldo", "FOR", 14, nil), des: []int{10}},
		{nom: "divers", action: test("Aldo", "SAG", 10, table{"divers": 2}), des: []int{9}},
		{nom: "reussite_critique", action: test("Aldo", "SAG", 40, nil), des: []int{20}},
		{nom: "echec_critique", action: test("Aldo", "FOR", 2, nil), des: []int{1}},
		{nom: "saisi", action: test("Aldo", "CON", 12, table{"nat": 11})},
		{nom: "saisi_hors_du_de", action: test("Aldo", "CON", 12, table{"nat": 21})},
		{nom: "carac_inconnue", action: test("Aldo", "XXX", 12, nil)},
		{nom: "superieure", action: test("Zora", "DEX", 15, nil), des: []int{4, 13}},
		{nom: "superieure_saisie", action: test("Zora", "DEX", 15, table{"nat": 7})},
		{nom: "opposition_gagnee", action: test("Aldo", "FOR", 0, opp("Rat")), des: []int{9, 14}},
		{nom: "opposition_egalite", action: test("Aldo", "FOR", 0, opp("Rat")), des: []int{2, 8}},
		{nom: "opposition_perdue", action: test("Aldo", "FOR", 0, opp("Brute")), des: []int{5, 3, 12}},
		{nom: "opposition_autre_carac", action: test("Aldo", "FOR", 0, table{"opposant": "Brute", "carac_opp": "dex"}), des: []int{5, 12}},
		{nom: "opposition_critique_contre_total", action: test("Aldo", "SAG", 0, opp("Brute")), des: []int{20, 19}},
		{nom: "opposant_critique", action: test("Aldo", "FOR", 0, table{"opposant": "Rat"}), des: []int{19, 20}},
		{nom: "deux_critiques", action: test("Aldo", "FOR", 0, table{"opposant": "Rat"}), des: []int{20, 20}},
		{nom: "echec_critique_oppose", action: test("Aldo", "FOR", 0, table{"opposant": "Rat"}), des: []int{1, 2}},
		{nom: "opposant_soi", action: test("Aldo", "FOR", 0, opp("Aldo")), des: []int{5}},
		{nom: "rate_avec_etat", action: test("Aldo", "FOR", 18, table{"etat_echec": "Sonné", "duree": 2}), des: []int{10}},
		{nom: "chance_evite_etat", action: chance},
		{nom: "chance_deux_fois", action: chance},
		{nom: "rate_de_loin", action: test("Aldo", "FOR", 30, table{"etat_echec": "Ébloui"}), des: []int{10}},
		{nom: "chance_insuffisante", action: chance},
		{nom: "echec_critique_sans_chance", action: test("Aldo", "FOR", 5, nil), des: []int{1}},
		{nom: "chance_refusee", action: chance},
		{nom: "ennemi_rate", action: test("Brute", "INT", 18, nil), des: []int{10}},
		{nom: "chance_ennemi", action: chance},
		{nom: "de_reduit", action: etat("Zora", "Fourbu", 0)},
		{nom: "de_reduit_superieure", action: test("Zora", "DEX", 12, nil), des: []int{12, 3}},
		{nom: "fermer", action: a("fermer_test", nil)},
	})
}

func pose(cible, origine, genre, arme string, rounds int, rec *modele.Recurrent, couples ...any) table {
	e := fiches.EffetActif{Origine: origine, Duree: modele.DureeEffet{Genre: genre, Rounds: rounds}, Recurrent: rec}
	if arme != "" {
		e.Arme = &fiches.ArmeVisee{Nom: arme}
	}
	for i := 0; i < len(couples); i += 2 {
		e.Bonus = append(e.Bonus, bonus(couples[i].(string), couples[i+1].(int)))
	}
	return a("effet", table{"id": cible, "pose": e})
}

func TestReferenceEffets(t *testing.T) {
	suivant := a("suivant", nil)
	poison := &modele.Recurrent{Cible: "pv", Formule: "1d4", Perte: true}
	seve := &modele.Recurrent{Cible: "pv", Formule: "3"}
	pompe := &modele.Recurrent{Cible: "pm", Formule: "2", Perte: true}
	debut := []pas{
		{nom: "bonus", action: pose("Brute", "Carapace", "rounds", "", 2, nil, "def", 4, "rd", 3, "pv", 10, "init", -5, "att", 2, "dm_c", 3)},
		{nom: "malus", action: pose("Brute", "Rouille", "combat", "Lame", 0, nil, "arme_att", -3, "arme_dm", -2, "rd", -9, "dm", 1, "att_d", -1, "pm", 4)},
		{nom: "renouvele", action: pose("Brute", "Carapace", "rounds", "", 3, nil, "def", 2, "pv", -12)},
		{nom: "cible_refusee", action: pose("Brute", "Force", "combat", "", 0, nil, "FOR", 2)},
		{nom: "poison", action: pose("Brute", "Venin", "rounds", "", 2, poison), libre: true},
		{nom: "regeneration", action: pose("Guide", "Sève", "main", "", 0, seve), libre: true},
		{nom: "fuite_de_mana", action: pose("Guide", "Siphon", "rounds", "", 1, pompe), libre: true},
		{nom: "blesse_guide", action: a("pv", table{"id": "Guide", "sens": "degats", "valeur": 7})},
		{nom: "frappe_sous_effets", action: frappe("Brute", "Guide", 0, "manuel", 15), des: []int{2}},
		{nom: "etat_en_rounds", action: etat("Brute", "Ébloui", 2)},
	}
	tours := func(n int, lancers map[int][]int) []pas {
		var l []pas
		for i := 1; i <= n; i++ {
			l = append(l, pas{nom: fmt.Sprintf("tour_%d", i), action: suivant, des: lancers[i]})
		}
		return l
	}
	fin := []pas{
		{nom: "arreter", action: a("arreter_effet", table{"id": "Brute", "valeur": 2})},
		{nom: "arreter_absent", action: a("arreter_effet", table{"id": "Brute", "valeur": 2})},
		{nom: "nouveau_bonus", action: pose("Brute", "Écorce", "combat", "", 0, nil, "def", 6, "pv", 5)},
		{nom: "terminer", action: a("terminer", nil)},
		{nom: "apres_la_fin", action: suivant},
		{nom: "rouvrir", action: a("rouvrir", nil)},
	}
	// Guide, Aldo, Brute : la Brute finit ses tours aux pas 3, 6 et 9
	jouer(t, "effets", reglesReference(), false, troupe("Guide", "Aldo", "Brute"),
		slices.Concat(debut, tours(7, map[int][]int{3: {3}, 6: {2}}), fin))
	saisi := slices.Concat(debut, tours(3, nil), []pas{
		{nom: "jet_saisi", action: a("jet_recurrent", table{"cle": "1", "valeur": 4})},
		{nom: "jet_deja_saisi", action: a("jet_recurrent", table{"cle": "1", "valeur": 4})},
	})
	jouer(t, "effets_saisis", reglesReference(), true, troupe("Guide", "Aldo", "Brute"), saisi)
}

func TestReferenceFinDeCombat(t *testing.T) {
	suivant := a("suivant", nil)
	jouer(t, "victoire", reglesReference(), false, troupe("Aldo", "Zora", "Brute", "Rat"), []pas{
		{nom: "zora_rate", action: frappe("Zora", "Brute", 0, "manuel", 2)},
		{nom: "vers_aldo", action: suivant},
		{nom: "aldo_critique", action: frappe("Aldo", "Brute", 0, "", 0, table{"act": "A"}), des: []int{20, 8}},
		{nom: "applique", action: a("appliquer_dm", table{"valeur": 31})},
		{nom: "vers_brute", action: suivant},
		{nom: "brute_critique", action: frappe("Brute", "Zora", 0, "manuel", 20), des: []int{5}},
		{nom: "brute_blesse", action: a("appliquer_dm", table{"valeur": 16})},
		{nom: "vers_rat", action: suivant},
		{nom: "rat_echec", action: frappe("Rat", "Aldo", 0, "manuel", 1)},
		{nom: "round_2", action: suivant},
		{nom: "zora_rate_encore", action: frappe("Zora", "Rat", 0, "manuel", 2)},
		{nom: "zora_chance", action: frappe("Zora", "Rat", 0, "manuel", 5)},
		{nom: "chance", action: a("chance", nil), des: []int{8}},
		{nom: "applique_chance", action: a("appliquer_dm", table{"valeur": 2})},
		{nom: "vers_aldo_2", action: suivant},
		{nom: "aldo_acheve", action: frappe("Aldo", "Brute", 0, "manuel", 15), des: []int{8}},
		{nom: "brute_tombe", action: a("appliquer_dm", table{"valeur": 9})},
		{nom: "soin", action: a("pv", table{"id": "Zora", "sens": "soin", "valeur": 5})},
		{nom: "rat_tombe", action: a("pv", table{"id": "Rat", "sens": "degats", "valeur": 99})},
		{nom: "continuer", action: a("continuer", nil)},
		{nom: "continuer_deux_fois", action: a("continuer", nil)},
		{nom: "terminer", action: a("terminer", nil)},
	})
	jouer(t, "defaite", reglesReference(), false, troupe("Aldo", "Zora", "Brute"), []pas{
		{nom: "brute_frappe_zora", action: frappe("Brute", "Zora", 0, "manuel", 15), des: []int{8}},
		{nom: "applique", action: a("appliquer_dm", table{"valeur": 18})},
		{nom: "brute_frappe_aldo", action: frappe("Brute", "Aldo", 0, "manuel", 20), des: []int{8}},
		{nom: "aldo_tombe", action: a("appliquer_dm", table{"valeur": 99})},
		{nom: "terminer", action: a("terminer", nil)},
	})
}

// Sans règles : ni critique, ni échec naturel, ni chance, ni budget ; un état n'a aucun effet.
func TestReferenceSansRegles(t *testing.T) {
	jouer(t, "sans_regles", nil, false, troupe("Aldo", "Brute"), []pas{
		{nom: "maximum", action: frappe("Aldo", "Brute", 0, "manuel", 20), des: []int{5}},
		{nom: "un_qui_touche", action: frappe("Aldo", "Brute", 0, "manuel", 1, table{"divers": 20}), des: []int{5}},
		{nom: "rate", action: frappe("Aldo", "Brute", 0, "manuel", 9)},
		{nom: "chance", action: a("chance", nil)},
		{nom: "etat_libre", action: etat("Aldo", "Fourbu", 1)},
		{nom: "de_normal", action: frappe("Aldo", "Brute", 0, "", 0, table{"act": "A"}), des: []int{14, 3}},
		{nom: "pas_de_budget", action: frappe("Aldo", "Brute", 0, "", 0, table{"act": "A"}), des: []int{2}},
		{nom: "test", action: a("test", table{"id": "Aldo", "carac": "for", "difficulte": 30}), des: []int{20}},
		{nom: "suivant", action: a("suivant", nil)},
		{nom: "suivant_2", action: a("suivant", nil)},
	})
}
