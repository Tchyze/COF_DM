package combat

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/formules"
	"github.com/Tchyze/cof_dm/internal/jets"
	"github.com/Tchyze/cof_dm/internal/pack"
)

func signe(n int) string {
	if n < 0 {
		return "− " + strconv.Itoa(-n)
	}
	return "+ " + strconv.Itoa(n)
}

// refusDuJet : l'erreur du moteur de jet, telle que l'écran l'affiche.
func refusDuJet(err error) error { return ErrAction(strings.TrimSuffix(err.Error(), ".") + ".") }

// entrees : ce qu'un jet peut lire en plus des valeurs des combattants ; 0 quand le combat ne les donne
// pas.
var entrees = []string{"bonus", "defense", "crit", "difficulte", "valeur", "carac", "comp", "bonus_des", "divers"}

// lus : les valeurs que lisent les formules d'un jet de a, face à t (nil : personne).
func (st *Etat) lus(a, t *Combattant, plus map[string]any) map[string]any {
	m := map[string]any{}
	for _, k := range entrees {
		m[k] = 0
	}
	for k, v := range st.effectives(a) {
		m[k], m["att."+k] = v, v
	}
	if t == nil {
		t = a
	}
	for k, v := range st.effectives(t) {
		m["cible."+k] = v
	}
	maps.Copy(m, plus)
	return m
}

// reglerJet : ce que les états de c changent à ce jet.
func (st *Etat) reglerJet(c *Combattant, cle string, d *jets.Demande) error {
	for _, nom := range st.etatsTries(c) {
		e, i := st.rg.etat(nom)
		x, ok := e.Jets[cle]
		if !ok {
			continue
		}
		if x.FacesMax != 0 && (d.FacesMax == 0 || x.FacesMax < d.FacesMax) {
			d.FacesMax = x.FacesMax
		}
		if x.Variante != "" && !slices.Contains(d.Variantes, x.Variante) {
			d.Variantes = append(d.Variantes, x.Variante)
		}
		if f := st.rg.prog.Formule(fmt.Sprintf("combat.etats.%d.jets.%s.modificateur", i, cle)); f != nil {
			n, err := f.Entier(formules.Contexte{Valeurs: d.Valeurs, ModDe: d.ModDe})
			if err != nil {
				return refusDuJet(err)
			}
			d.Plus += n
		}
	}
	return nil
}

// jetDe : le jet cle du pack, s'il peut se jouer en combat.
func (st *Etat) jetDe(cle, quoi string) (*jets.Jet, error) {
	j := st.rg.jets[cle]
	if j == nil {
		return nil, ErrAction(quoi + " : le pack système ne dit pas quel jet lancer.")
	}
	if p := j.EnCombat(); p != "" {
		return nil, ErrAction(quoi + " : le combat ne sait pas lancer ce jet (" + p + ").")
	}
	return j, nil
}

// classe : hit, crit ou miss. Une réussite d'un rang au-dessus de la plus simple est un critique.
func (st *Etat) classe(jet string, v jets.Verdict) string {
	if !v.Reussite {
		return "miss"
	}
	for _, j := range st.rg.Pack.Jets {
		if j.Cle != jet {
			continue
		}
		for _, p := range j.Paliers {
			if p.Reussite && p.Rang < v.Rang {
				return "crit"
			}
		}
	}
	return "hit"
}

func (st *Etat) attaquer(p Action) error {
	a, okA := st.Cbts[p.Att]
	t, okT := st.Cbts[p.Cible]
	if !okA || !okT {
		return ErrAction("Choisissez un attaquant et une cible.")
	}
	if a.ID == t.ID {
		return ErrAction("Un combattant ne peut pas s'attaquer lui-même.")
	}
	if err := st.solde(a, p.Cout); err != nil {
		return err
	}
	// sans ligne d'attaque : le premier type d'attaque du pack
	atk := fiches.Attaque{Nom: "Attaque"}
	if len(st.rg.Pack.Attaques) > 0 {
		atk.Type = st.rg.Pack.Attaques[0].Cle
	}
	if p.Attaque >= 0 && p.Attaque < len(a.Attaques) {
		atk = a.Attaques[p.Attaque]
	}
	nomAtk := atk.Nom
	if nomAtk == "" {
		nomAtk = "Attaque"
	}
	def := st.rg.Attaque(atk.Type)
	if def == nil {
		return ErrAction(fmt.Sprintf("« %s » : le pack système n'a pas ce type d'attaque.", nomAtk))
	}
	jet, err := st.jetDe(def.Jet, "« "+nomAtk+" »")
	if err != nil {
		return err
	}
	suffixe, err := st.actionAttaque(a, p.Act)
	if err != nil {
		return err
	}
	if p.Capacite != "" {
		if _, err := st.utiliser(a, p.Capacite); err != nil {
			return err
		}
	}
	st.payer(a, p.Cout) // même si l'attaque rate ; « Annuler » rend tout

	etats := st.bonusEtats(a)
	exprDm := atk.Dm
	if p.Dm != nil {
		exprDm = *p.Dm
	}
	for _, b := range etats {
		if (b.cible == "degats" || b.cible == "degats."+atk.Type) && strings.TrimSpace(exprDm) != "" {
			exprDm = ajouterDm(exprDm, b.n)
		}
	}
	modAtt := st.ecartAttaque(a, atk.Type, etats)
	d := jets.Demande{Valeurs: st.lus(a, t, nil), ModDe: modDe(a)}
	d.Valeurs["bonus"], d.Valeurs["valeur"], d.Valeurs["divers"] = atk.Bonus+modAtt, atk.Bonus+modAtt, p.Divers
	if f := st.rg.prog.Formule(fmt.Sprintf("attaques.%d.contre", st.rg.place["attaque."+def.Cle])); f != nil {
		n, err := f.Entier(formules.Contexte{Valeurs: d.Valeurs, ModDe: d.ModDe})
		if err != nil {
			return refusDuJet(err)
		}
		d.Valeurs["defense"] = n
	} else if slices.Contains(st.rg.nomsDuJet(def.Jet), "defense") {
		return ErrAction(fmt.Sprintf("« %s » : le pack système ne dit pas ce que vise ce type d'attaque (« contre »).", nomAtk))
	}
	// crit : le plus petit résultat du dé qui est un critique ; par défaut, son maximum
	faces, err := jet.Faces(d)
	if err != nil {
		return refusDuJet(err)
	}
	// « critique sur » : 0 part du maximum du dé, les bonus « crit » s'y ajoutent, entre 2 et ce maximum
	crit := faces
	if a.Crit >= 2 && a.Crit < faces {
		crit = a.Crit
	}
	crit = min(faces, max(2, crit+a.BonusCrit))
	d.Valeurs["crit"] = crit
	if err := st.reglerJet(a, def.Jet, &d); err != nil {
		return err
	}
	// Qui lance les dés : l'application (mode par défaut), le joueur pour le dé d'attaque seulement
	// (« manuel » : les dégâts sont tirés ici), ou la table pour tout (« reel » : dé et dégâts saisis).
	if p.Mode == "manuel" || p.Mode == "reel" {
		d.Saisie = []int{}
		if p.Nat != nil {
			d.Saisie = []int{*p.Nat}
		}
	}
	lance, err := jet.Lancer(d)
	if err != nil {
		return refusDuJet(err)
	}
	morceaux := []string{strconv.Itoa(lance.Nat)}
	if lance.Faces != faces {
		morceaux[0] += fmt.Sprintf(" (d%d)", lance.Faces)
	}
	if lance.Modificateur == atk.Bonus+modAtt+p.Divers {
		morceaux = append(morceaux, signe(atk.Bonus))
		for _, n := range []int{modAtt, p.Divers} {
			if n != 0 {
				morceaux = append(morceaux, signe(n))
			}
		}
	} else {
		morceaux = append(morceaux, signe(lance.Modificateur))
	}
	autoCrit := false
	for e := range t.Etats {
		x, _ := st.rg.etat(e)
		autoCrit = autoCrit || x.CritiqueAuto
	}
	r := &Resultat{Calc: strings.Join(morceaux, " "), Nat: lance.Nat, Attaque: nomAtk + suffixe, Cible: t.ID, Att: a.ID,
		De: lance.Faces, SeuilNom: st.rg.nomContre(def), DmExpr: exprDm, AutoCrit: autoCrit, Type: def.Cle, DmReel: p.Mode == "reel",
		Jet: &JetEnCours{Resultat: lance, Lus: d.Valeurs, FacesMax: d.FacesMax, Plus: d.Plus}}
	if err := st.resoudre(r); err != nil {
		return err
	}
	ev := st.evt("atk", a, t)
	ev.V, ev.Nat, ev.De, ev.Ec, ev.Atk = r.Verdict, r.Nat, r.De, r.echecDuDe(), atk.Nom
	if ev.Atk == "" {
		ev.Atk = "une attaque"
	}
	r.Evt = len(st.Evts)
	cible := t.ID
	a.Cible = &cible
	st.Resultat = r
	return nil
}

// nomContre : le nom court de ce que vise une attaque (« DEF »).
func (rg *Regles) nomContre(a *pack.Attaque) string {
	if k, ok := strings.CutPrefix(a.Contre, "cible."); ok {
		if _, ok := rg.place[k]; ok {
			return rg.Nom(k)
		}
	}
	return "seuil"
}

func (rg *Regles) nomsDuJet(cle string) []string {
	i := slices.IndexFunc(rg.Pack.Jets, func(j pack.Jet) bool { return j.Cle == cle })
	return rg.prog.Noms(fmt.Sprintf("jets.%d.", i))
}

// echecDuDe : raté quel que soit le total (« échec critique »).
func (r *Resultat) echecDuDe() bool {
	return r.Verdict == "miss" && r.Jet != nil && r.Jet.Verdict.DuDe
}

// retire : ce que la réduction enlève à tous dégâts, si c'est un nombre fixe (0 : rien, ou autre chose).
func (st *Etat) retire(r *Resultat) int {
	const grand = 10000
	n, err := st.reduire(r, grand)
	d := grand - n
	if err != nil || d <= 0 || d >= grand {
		return 0
	}
	juste, err1 := st.reduire(r, d)
	apres, err2 := st.reduire(r, d+1)
	if err1 != nil || err2 != nil || juste != 0 || apres != 1 {
		return 0
	}
	return d
}

// reduire : les dégâts que la cible reçoit vraiment, réduits comme le dit le pack.
func (st *Etat) reduire(r *Resultat, brut int) (int, error) {
	f := st.rg.prog.Formule("combat.reduction")
	if f == nil {
		return brut, nil
	}
	v := maps.Clone(r.Jet.Lus)
	v["degats"] = brut
	n, err := f.Entier(formules.Contexte{Valeurs: v, ModDe: r.Jet.demande(st.Cbts[r.Att]).ModDe})
	if err != nil {
		return 0, refusDuJet(err)
	}
	return max(0, n), nil
}

// resoudre fixe le verdict d'une attaque et lance les dégâts.
func (st *Etat) resoudre(r *Resultat) error {
	v := r.Jet.Verdict
	if r.AutoCrit { // l'état de la cible : touchée d'office, au mieux
		if m, ok := st.rg.jets[r.Jet.Jet].Meilleur(); ok {
			v = m
		} else {
			v = jets.Verdict{Reussite: true, Rang: 1}
		}
		r.Jet.Verdict = v
	}
	r.Total, r.Seuil, r.Nat, r.De = r.Jet.Total, 0, r.Jet.Nat, r.Jet.Faces
	if r.Jet.Seuil != nil {
		r.Seuil = *r.Jet.Seuil
	}
	r.Verdict, r.Palier = st.classe(r.Jet.Jet, v), v.Nom
	r.DmDetail, r.Brut, r.Final, r.Retire = nil, nil, nil, st.retire(r)
	if v.Reussite && !r.DmReel && strings.TrimSpace(r.DmExpr) != "" {
		facteur, sur := 1, ""
		if v.Degats != nil {
			facteur, sur = v.Degats.Facteur, v.Degats.Sur
		}
		j, ok := lancerDm(r.DmExpr, facteur, sur)
		if !ok {
			return ErrAction(fmt.Sprintf("Formule de dégâts illisible : « %s ». Exemple : 1d8+2.", r.DmExpr))
		}
		brut := j.Total
		final, err := st.reduire(r, brut)
		if err != nil {
			return err
		}
		d := j.Detail
		r.Brut, r.Final, r.DmDetail = &brut, &final, &d
	}
	r.SansDm = v.Reussite && r.Brut == nil && !r.DmReel
	ajout := ""
	if r.Jet.Ajout != 0 {
		ajout = " " + signe(r.Jet.Ajout) + " (" + strings.Join(st.nomsDepenses(r.Jet), ", ") + ")"
	}
	r.CalcAffiche = fmt.Sprintf("%s%s = %d vs %s %d", r.Calc, ajout, r.Total, r.SeuilNom, r.Seuil)
	libelle := map[string]string{"hit": "touché", "crit": "critique", "miss": "raté"}[r.Verdict]
	if r.echecDuDe() {
		libelle = "échec critique"
	}
	if r.Palier != "" {
		libelle = strings.ToLower(r.Palier)
	}
	if r.AutoCrit {
		libelle += " d'office par l'état de la cible"
	}
	nomA, nomT := "?", "?"
	if a, ok := st.Cbts[r.Att]; ok {
		nomA = a.Nom
	}
	if t, ok := st.Cbts[r.Cible]; ok {
		nomT = t.Nom
	}
	if len(r.Jet.Depenses) > 0 {
		st.log(fmt.Sprintf("%s dépense %s : %s → %s", gras(nomA), strings.Join(st.nomsDepenses(r.Jet), ", "), r.CalcAffiche, libelle), "atk")
	} else {
		typ := r.Type
		if x := st.rg.Attaque(r.Type); x != nil && x.Nom != "" {
			typ = strings.ToLower(x.Nom)
		}
		st.log(fmt.Sprintf("%s attaque %s (%s, %s) : %s → %s", gras(nomA), gras(nomT), r.Attaque, typ, r.CalcAffiche, libelle), "atk")
	}
	r.Depenses, r.Permises = st.nomsDepenses(r.Jet), st.permises(st.Cbts[r.Att], r.Jet)
	return nil
}

// ---------------------------------------------------------------- dépenses

func nomDepense(x pack.Depense) string {
	if x.Nom != "" {
		return x.Nom
	}
	return x.Cle
}

// nomsDepenses : les noms de ce qui a été payé sur ce jet.
func (st *Etat) nomsDepenses(j *JetEnCours) []string {
	var out []string
	if jet := st.rg.jets[j.Jet]; jet != nil {
		for _, k := range j.Depenses {
			for _, x := range jet.Depenses() {
				if x.Cle == k {
					out = append(out, nomDepense(x.Depense))
				}
			}
		}
	}
	return out
}

// permises : ce que c peut payer sur ce jet.
func (st *Etat) permises(c *Combattant, j *JetEnCours) []DepensePermise {
	jet := st.rg.jets[j.Jet]
	if jet == nil || c == nil || c.Camp != "pj" {
		return nil
	}
	var out []DepensePermise
	for _, x := range jet.Depenses() {
		if _, cout, err := jet.Possible(x.Cle, j.demande(c), j.Resultat); err == nil && st.solde(c, map[string]int{x.Ressource: cout}) == nil {
			out = append(out, DepensePermise{Cle: x.Cle, Nom: nomDepense(x.Depense), Ressource: x.Ressource, Cout: cout})
		}
	}
	return out
}

// depenser : un PJ paie, après avoir vu son jet, ce que le pack permet (un point de chance…).
func (st *Etat) depenser(c *Combattant, j *JetEnCours, cle string) error {
	jet := st.rg.jets[j.Jet]
	if jet == nil || len(jet.Depenses()) == 0 {
		return ErrAction("Les règles de cet univers ne prévoient rien à dépenser sur ce jet.")
	}
	if cle == "" {
		cle = jet.Depenses()[0].Cle
	}
	d := j.demande(c)
	x, cout, err := jet.Possible(cle, d, j.Resultat)
	if err != nil {
		return refusDuJet(err)
	}
	if c == nil || c.Camp != "pj" || st.compteur(c, x.Ressource).Actuel < cout {
		return ErrAction(fmt.Sprintf("Seul un PJ qui a encore de quoi payer (%s) peut le faire.", st.rg.nomRessource(x.Ressource)))
	}
	r, err := jet.Depenser(cle, d, j.Resultat)
	if err != nil {
		return refusDuJet(err)
	}
	k := st.compteur(c, x.Ressource)
	k.Actuel -= cout
	st.poserCompteur(c, x.Ressource, k)
	j.Resultat = r
	return nil
}

// depenseAttaque : une dépense sur l'attaque en cours.
func (st *Etat) depenseAttaque(cle string) error {
	r := st.Resultat
	if r == nil || r.Applique != nil || r.Jet == nil {
		return ErrAction("Aucune attaque en cours.")
	}
	if err := st.depenser(st.Cbts[r.Att], r.Jet, cle); err != nil {
		return err
	}
	if err := st.resoudre(r); err != nil {
		return err
	}
	if r.Evt > 0 && r.Evt <= len(st.Evts) {
		e := &st.Evts[r.Evt-1]
		e.V, e.Ec, e.Pc, e.Dep = r.Verdict, r.echecDuDe(), true, strings.Join(r.Depenses, ", ")
	}
	return nil
}

// solde : c a de quoi payer ces coûts.
func (st *Etat) solde(c *Combattant, cout map[string]int) error {
	for _, k := range slices.Sorted(maps.Keys(cout)) {
		n := cout[k]
		switch {
		case n < 0:
			return ErrAction("Un coût ne peut pas être négatif.")
		case n == 0:
		case !st.rg.suivie(k):
			return ErrAction(fmt.Sprintf("Le combat ne suit pas la ressource « %s ».", st.rg.nomRessource(k)))
		case n > st.compteur(c, k).Actuel:
			return ErrAction(fmt.Sprintf("%s n'a que %d %s : il en faut %d.", c.Nom, st.compteur(c, k).Actuel, st.rg.nomRessource(k), n))
		}
	}
	return nil
}

// payer retire ces coûts, que solde a vérifiés.
func (st *Etat) payer(c *Combattant, cout map[string]int) {
	for _, k := range slices.Sorted(maps.Keys(cout)) {
		if cout[k] <= 0 {
			continue
		}
		if k == st.rg.vie { // payer de sa vie peut faire tomber : le bilan doit le savoir
			source := st.source
			st.source = ""
			st.modifierPv(c.ID, -cout[k], fmt.Sprintf("%s dépense %d %s", gras(c.Nom), cout[k], st.rg.nomRessource(k)))
			st.source = source
			continue
		}
		x := st.compteur(c, k)
		x.Actuel -= cout[k]
		st.poserCompteur(c, k, x)
		st.log(fmt.Sprintf("%s dépense %d %s (reste %d).", gras(c.Nom), cout[k], st.rg.nomRessource(k), x.Actuel), "")
	}
}

// ---------------------------------------------------------------- dégâts

// appliquerDes : dés réels. v est le total annoncé à la table (dés + bonus) ; un critique qui porte sur
// le total le multiplie, et la cible le réduit, comme pour des dés lancés ici. Un critique qui ne porte
// que sur les dés est déjà compté dans ce que la table annonce.
func (st *Etat) appliquerDes(v int) error {
	r := st.Resultat
	if r == nil || r.Applique != nil || r.Verdict == "miss" || !r.DmReel || r.Jet == nil {
		return ErrAction("Aucun dégât à saisir.")
	}
	if v < 0 {
		return ErrAction("Saisissez le total des dés de dégâts.")
	}
	brut, detail := v, strconv.Itoa(v)
	if d := r.Jet.Verdict.Degats; d != nil && d.Sur == "total" && d.Facteur > 1 {
		brut, detail = d.Facteur*v, fmt.Sprintf("(%d) × %d", v, d.Facteur)
	}
	final, err := st.reduire(r, brut)
	if err != nil {
		return err
	}
	if err := st.appliquerDm(final); err != nil {
		return err
	}
	r.Brut, r.Final, r.DmDetail = &brut, &final, &detail
	return nil
}

func (st *Etat) appliquerDm(v int) error {
	r := st.Resultat
	if r == nil || r.Applique != nil || r.Verdict == "miss" {
		return ErrAction("Aucun dégât en attente.")
	}
	t, err := st.get(r.Cible)
	if err != nil {
		return err
	}
	v = max(0, v)
	nomA := "?"
	if a, ok := st.Cbts[r.Att]; ok {
		nomA = a.Nom
	}
	st.source = r.Att
	avant := t.Pv
	err = st.modifierPv(t.ID, -v, fmt.Sprintf("%s subit %d DM de %s", gras(t.Nom), v, gras(nomA)))
	st.source = ""
	if err != nil {
		return err
	}
	if r.Evt > 0 && r.Evt <= len(st.Evts) {
		st.Evts[r.Evt-1].Dm, st.Evts[r.Evt-1].Perte, st.Evts[r.Evt-1].PvC = v, avant-t.Pv, t.Pv
	}
	r.Applique, r.Permises = &v, nil
	return nil
}
