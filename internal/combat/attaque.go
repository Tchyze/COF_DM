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
	"github.com/Tchyze/cof_dm/internal/modele"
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
var entrees = []string{"bonus", "defense", "crit", "difficulte", "valeur", "carac", "mod", "comp", "bonus_des", "divers"}

// lus : les valeurs que lisent les formules d'un jet de a, face à t (nil : personne).
func (st *Etat) lus(a, t *Combattant, plus map[string]any) map[string]any {
	m := map[string]any{}
	for _, k := range entrees {
		m[k] = 0
	}
	st.rg.Pack.LireArme(nil, m) // hors d'une attaque (un pack rangé peut en lire), les valeurs par défaut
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
	return j, nil
}

// reglerVariantes : les variantes choisies par le MJ remplacent celles des états et de la fiche, déjà
// dans d ; absentes (nil), celles-ci restent. Deux variantes qui s'annulent ne s'appliquent ni l'une ni
// l'autre : annulees les donne.
func reglerVariantes(j *jets.Jet, d *jets.Demande, choisies []string) (annulees []string, err error) {
	if choisies != nil {
		d.Variantes, annulees, err = j.Resoudre(choisies)
		if err != nil {
			return nil, refusDuJet(err)
		}
		return annulees, nil
	}
	if _, annulees, err = j.Resoudre(d.Variantes); err != nil {
		return nil, nil // le lancer le dira
	}
	d.Variantes = slices.DeleteFunc(d.Variantes, func(k string) bool { return slices.Contains(annulees, k) })
	return annulees, nil
}

// nomsVariantes : leurs noms, pour l'écran et le journal.
func nomsVariantes(j *jets.Jet, cles []string) []string {
	var out []string
	for _, x := range j.Variantes() {
		if slices.Contains(cles, x[0]) {
			out = append(out, x[1])
		}
	}
	return out
}

// mention : « , avec Avantage » ; vide quand le MJ n'a rien choisi, ou rien coché.
func mention(noms []string, choisies []string) string {
	if choisies == nil || len(noms) == 0 {
		return ""
	}
	return ", avec " + strings.Join(noms, ", ")
}

// saisis : les vrais dés, donnés un par un ou en un seul nombre ; nil : rien n'est saisi.
func saisis(nat *int, des []int) []int {
	if des == nil && nat != nil {
		return []int{*nat}
	}
	return des
}

// montrerDes : ce que montrent les dés gardés : le dé quand il est seul, sinon tous, avec ce qu'ils valent.
func (rg *Regles) montrerDes(r jets.Resultat) string {
	if r.Attend() {
		return "dés à choisir"
	}
	var l []string
	avant := ""
	for _, d := range r.Des {
		if d.Garde {
			nom := rg.nomDe(d)
			if d.De != "" && d.De == avant { // la sorte ne se redit pas
				_, nom, _ = strings.Cut(nom, " : ")
			}
			l, avant = append(l, nom), d.De
		}
	}
	switch {
	case len(l) == 1 && r.Brut == r.Nat && !duPack(r):
		return strconv.Itoa(r.Nat)
	case len(l) == 0:
		return strconv.Itoa(r.Brut)
	}
	return "[" + strings.Join(l, ", ") + "] " + strconv.Itoa(r.Brut)
}

// contreSeuil : « = 14 vs DEF 12 » ; sans seuil, le total seul.
func contreSeuil(r jets.Resultat, nom string) string {
	if r.Seuil == nil {
		return fmt.Sprintf("= %d", r.Total)
	}
	return fmt.Sprintf("= %d vs %s %d", r.Total, nom, *r.Seuil)
}

// sansModificateur : ce jet n'ajoute rien à ses dés (il se compare à une valeur, par exemple).
func (rg *Regles) sansModificateur(cle string) bool {
	i := slices.IndexFunc(rg.Pack.Jets, func(j pack.Jet) bool { return j.Cle == cle })
	return i >= 0 && slices.Contains([]string{"", "0"}, strings.TrimSpace(rg.Pack.Jets[i].Modificateur))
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

// coup : l'attaque demandée, avant tout jet : sa ligne, son type et ce qu'elle inflige.
type coup struct {
	atk        fiches.Attaque
	nom        string
	def        *pack.Attaque
	jet        *jets.Jet
	exprDm     string
	typeDegats string
	parts      []modele.PartDegats
	modAtt     int
}

// ligneAttaque : la ligne d'attaque de a que désigne l'action.
func (st *Etat) ligneAttaque(a *Combattant, rang int) fiches.Attaque {
	// sans ligne d'attaque : le premier type d'attaque du pack
	atk := fiches.Attaque{Nom: "Attaque"}
	if len(st.rg.Pack.Attaques) > 0 {
		atk.Type = st.rg.Pack.Attaques[0].Cle
	}
	if rang >= 0 && rang < len(a.Attaques) {
		atk = a.Attaques[rang]
	}
	return atk
}

func (st *Etat) preparerCoup(atk fiches.Attaque) (coup, error) {
	k := coup{atk: atk, nom: atk.Nom}
	if k.nom == "" {
		k.nom = "Attaque"
	}
	if k.def = st.rg.Attaque(atk.Type); k.def == nil {
		return k, ErrAction(fmt.Sprintf("« %s » : le pack système n'a pas ce type d'attaque.", k.nom))
	}
	var err error
	k.jet, err = st.jetDe(k.def.Jet, "« "+k.nom+" »")
	return k, err
}

// degatsDuCoup : les dégâts, leurs types et le bonus d'attaque, états de l'attaquant compris.
func (st *Etat) degatsDuCoup(a *Combattant, p Action, k *coup) error {
	etats := st.bonusEtats(a)
	k.exprDm = k.atk.Dm
	if p.Dm != nil {
		k.exprDm = *p.Dm
	}
	var err error
	k.typeDegats, k.parts, err = st.degatsDemandes(a, p, k.exprDm, k.atk.TypeDegats, k.atk.Parts)
	if err != nil {
		return err
	}
	if k.typeDegats == "" {
		k.typeDegats = k.def.TypeDegats
	}
	for _, b := range etats {
		if b.inconnue != "" {
			if slices.Contains([]string{"degats", "degats." + k.atk.Type, "attaque." + k.atk.Type}, b.cible) {
				return refusDuJet(b.inconnue)
			}
			continue // une autre valeur : le jet qui la lit est refusé
		}
		if (b.cible == "degats" || b.cible == "degats."+k.atk.Type) && strings.TrimSpace(k.exprDm) != "" {
			k.exprDm = ajouterDm(k.exprDm, b.n)
		}
	}
	k.modAtt = st.ecartAttaque(a, k.atk, etats)
	return nil
}

// demandeAttaque : la situation du jet de a contre t ; faces : celles du dé, avant les états.
func (st *Etat) demandeAttaque(a, t *Combattant, k coup, p Action) (d jets.Demande, annulees []string, faces int, err error) {
	d = jets.Demande{Valeurs: st.lus(a, t, nil), ModDe: st.rg.modDe(a), Parametres: p.Parametres}
	st.rg.Pack.LireArme(k.atk.ValeursArme, d.Valeurs)
	d.Valeurs["bonus"], d.Valeurs["valeur"], d.Valeurs["divers"] = k.atk.Bonus+k.modAtt, k.atk.Bonus+k.modAtt, p.Divers
	if f := st.rg.prog.Formule(fmt.Sprintf("attaques.%d.contre", st.rg.place["attaque."+k.def.Cle])); f != nil {
		n, err := f.Entier(formules.Contexte{Valeurs: d.Valeurs, ModDe: d.ModDe})
		if err != nil {
			return d, nil, 0, refusDuJet(err)
		}
		d.Valeurs["defense"] = n
	} else if slices.Contains(st.rg.nomsDuJet(k.def.Jet), "defense") {
		return d, nil, 0, ErrAction(fmt.Sprintf("« %s » : le pack système ne dit pas ce que vise ce type d'attaque (« contre »).", k.nom))
	}
	// crit : le plus petit résultat du dé qui est un critique ; par défaut, son maximum
	if faces, err = k.jet.Faces(d); err != nil {
		return d, nil, 0, refusDuJet(err)
	}
	// « critique sur » : 0 part du maximum du dé, les bonus « crit » s'y ajoutent, entre 2 et ce maximum
	crit := faces
	if a.Crit >= 2 && a.Crit < faces {
		crit = a.Crit
	}
	d.Valeurs["crit"] = min(faces, max(2, crit+a.BonusCrit))
	if err := st.reglerJet(a, k.def.Jet, &d); err != nil {
		return d, nil, 0, err
	}
	annulees, err = reglerVariantes(k.jet, &d, p.Variantes)
	return d, annulees, faces, err
}

// resultatAttaque : ce que montre l'écran du jet « lance » de a contre t, avant de le juger.
func (st *Etat) resultatAttaque(a, t *Combattant, k coup, p Action, d jets.Demande, annulees []string, faces int, lance jets.Resultat) *Resultat {
	morceaux := []string{st.rg.montrerDes(lance)}
	if lance.Faces != faces && !duPack(lance) {
		morceaux[0] += fmt.Sprintf(" (d%d)", lance.Faces)
	}
	if lance.Modificateur == 0 && st.rg.sansModificateur(k.def.Jet) {
		// rien à ajouter au dé
	} else if lance.Modificateur == k.atk.Bonus+k.modAtt+p.Divers {
		morceaux = append(morceaux, signe(k.atk.Bonus))
		for _, n := range []int{k.modAtt, p.Divers} {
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
	r := &Resultat{Calc: strings.Join(morceaux, " "), Nat: lance.Nat, Attaque: k.nom, Cible: t.ID, Att: a.ID,
		TypeDegats: typeEffectif(k.typeDegats), Parts: k.parts,
		De: lance.Faces, SeuilNom: st.rg.nomContre(k.def), DmExpr: k.exprDm, AutoCrit: autoCrit, Type: k.def.Cle, DmReel: p.Mode == "reel",
		Variantes: nomsVariantes(k.jet, lance.Variantes), Annulees: nomsVariantes(k.jet, annulees),
		Tables: tablesDuCoup(k.def, k.atk.Tables),
		Jet:    &JetEnCours{Resultat: lance, Lus: d.Valeurs, FacesMax: d.FacesMax, Plus: d.Plus}}
	r.Mention = mention(r.Variantes, p.Variantes)
	return r
}

// saisieAttaque : qui lance les dés : l'application (mode par défaut), le joueur pour le dé d'attaque
// seulement (« manuel » : les dégâts sont tirés ici), ou la table pour tout (« reel » : dé et dégâts saisis).
func saisieAttaque(mode string, nat *int, des []int) []int {
	if mode != "manuel" && mode != "reel" {
		return nil
	}
	if s := saisis(nat, des); s != nil {
		return s
	}
	return []int{}
}

func (st *Etat) attaquer(p Action) error {
	cible := p.Cible
	if cible == "" && len(p.Cibles) > 0 {
		cible = p.Cibles[0]
	}
	a, okA := st.Cbts[p.Att]
	if !okA {
		return ErrAction("Choisissez un attaquant et une cible.")
	}
	atk := st.ligneAttaque(a, p.Attaque)
	if z := a.zoneDe(p, atk.Zone); z != nil {
		return st.attaquerZone(p, a, atk, z)
	}
	if err := uneCible(p); err != nil {
		return err
	}
	t, okT := st.Cbts[cible]
	if !okT {
		return ErrAction("Choisissez un attaquant et une cible.")
	}
	if a.ID == t.ID {
		return ErrAction("Un combattant ne peut pas s'attaquer lui-même.")
	}
	if err := st.solde(a, p.Cout); err != nil {
		return err
	}
	k, err := st.preparerCoup(atk)
	if err != nil {
		return err
	}
	if err := st.jaugesVisees(k, t); err != nil {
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

	if err := st.degatsDuCoup(a, p, &k); err != nil {
		return err
	}
	d, annulees, faces, err := st.demandeAttaque(a, t, k, p)
	if err != nil {
		return err
	}
	d.Saisie = saisieAttaque(p.Mode, p.Nat, p.Des)
	lance, err := k.jet.Lancer(d)
	if err != nil {
		return refusDuJet(err)
	}
	r := st.resultatAttaque(a, t, k, p, d, annulees, faces, lance)
	r.Attaque += suffixe
	if !r.AutoCrit { // touchée d'office : la cible n'oppose rien
		if r.Defense, err = st.opposerDefense(p, a, t, k); err != nil {
			return err
		}
	}
	if err := st.resoudre(r); err != nil {
		return err
	}
	r.Evt = st.noterAttaque(a, t, atk, r)
	cible = t.ID
	a.Cible = &cible
	st.Resultat, st.Zone = r, nil
	return nil
}

// noterAttaque : l'événement d'une attaque, pour le récapitulatif ; rend son numéro.
func (st *Etat) noterAttaque(a, t *Combattant, atk fiches.Attaque, r *Resultat) int {
	ev := st.evt("atk", a, t)
	ev.V, ev.Nat, ev.De, ev.Ec, ev.Atk = r.Verdict, r.Nat, r.De, r.echecDuDe(), atk.Nom
	if ev.Atk == "" {
		ev.Atk = "une attaque"
	}
	return len(st.Evts)
}

// opposerDefense : le jet que la cible oppose à l'attaque, au choix du MJ (absent : la première défense
// que donne le pack ; vide : aucune).
func (st *Etat) opposerDefense(p Action, a, t *Combattant, k coup) (*JetDefense, error) {
	def := k.def
	i := 0
	if p.Defense != nil {
		if *p.Defense == "" {
			return nil, nil
		}
		i = slices.IndexFunc(def.Defenses, func(x pack.Defense) bool { return x.Cle == *p.Defense })
	}
	if len(def.Defenses) == 0 && p.Defense == nil {
		return nil, nil
	}
	if i < 0 {
		return nil, ErrAction("Ce type d'attaque n'a pas cette défense.")
	}
	x := def.Defenses[i]
	f := st.rg.prog.Formule(fmt.Sprintf("attaques.%d.defenses.%d.valeur", st.rg.place["attaque."+def.Cle], i))
	lus := st.lus(a, t, nil)
	st.rg.Pack.LireArme(k.atk.ValeursArme, lus)
	n, err := f.Entier(formules.Contexte{Valeurs: lus, ModDe: st.rg.modDe(a)})
	if err != nil {
		return nil, refusDuJet(err)
	}
	saisie := saisis(p.NatOpp, p.DesOpp)
	if p.Mode == "reel" && !p.OppAuto && saisie == nil {
		return nil, ErrAction(fmt.Sprintf("Saisissez aussi le jet de %s de %s, lancé à la table.", x.Nom, t.Nom))
	}
	l, err := st.lancerPour(t, a, k.jet.Opposant(), x.Nom, map[string]any{"valeur": n, "bonus": n, "divers": p.DiversOpp}, p.VariantesOpp, p.ParametresOpp, saisie)
	if err != nil {
		return nil, err
	}
	return &JetDefense{Cle: x.Cle, Nom: x.Nom, Lance: l}, nil
}

// lancerPour : un jet du pack lancé par c (face à autre, ou seul), réglé par ses états.
func (st *Etat) lancerPour(c, autre *Combattant, cle, quoi string, plus map[string]any, variantes []string, parametres map[string]int, saisie []int) (Lance, error) {
	l := Lance{ID: c.ID, Nom: c.Nom}
	jet, err := st.jetDe(cle, "« "+quoi+" »")
	if err != nil {
		return l, err
	}
	d := jets.Demande{Valeurs: st.lus(c, autre, plus), ModDe: st.rg.modDe(c), Parametres: parametres, Saisie: saisie}
	if err := st.reglerJet(c, cle, &d); err != nil {
		return l, err
	}
	annulees, err := reglerVariantes(jet, &d, variantes)
	if err != nil {
		return l, err
	}
	r, err := jet.Lancer(d)
	if err != nil {
		return l, ErrAction(c.Nom + " : " + refusDuJet(err).Error())
	}
	l.Variantes, l.Annulees = nomsVariantes(jet, r.Variantes), nomsVariantes(jet, annulees)
	l.Mention = mention(l.Variantes, variantes)
	l.Jet = &JetEnCours{Resultat: r, Lus: d.Valeurs, FacesMax: d.FacesMax, Plus: d.Plus}
	st.lireLance(&l)
	return l, nil
}

// lireLance recopie le jet dans ce que montre l'écran.
func (st *Etat) lireLance(l *Lance) {
	r := l.Jet.Resultat
	l.De, l.Nat, l.Total, l.Seuil, l.Reussi = r.Faces, r.Nat, r.Total, r.Seuil, r.Verdict.Reussite
	if l.Palier = r.Verdict.Nom; l.Palier == "" {
		l.Palier = map[bool]string{true: "Réussi", false: "Raté"}[l.Reussi]
	}
	l.Depenses = st.nomsDepenses(l.Jet)
	calc := st.rg.montrerDes(r)
	if r.Modificateur != 0 || !st.rg.sansModificateur(r.Jet) {
		calc += " " + signe(r.Modificateur)
	}
	if r.Ajout != 0 {
		calc += " " + signe(r.Ajout) + " (" + strings.Join(l.Depenses, ", ") + ")"
	}
	l.Calc = calc + " " + contreSeuil(r, "seuil") + suiteResultats(r) + l.Mention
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
	return r.Verdict == "miss" && r.Jet != nil && r.Jet.Verdict.DuDe && !r.Jet.Verdict.Reussite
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
	v := r.lireCoup()
	v["degats"] = brut
	n, err := f.Entier(formules.Contexte{Valeurs: v, ModDe: r.Jet.demande(st.rg, st.Cbts[r.Att]).ModDe})
	if err != nil {
		return 0, refusDuJet(err)
	}
	return max(0, n), nil
}

// degatsJet : ce que le jet ajoute aux dégâts (« degats_jet » du type d'attaque), après le facteur du
// palier ; 0 quand le pack n'en dit rien.
func (st *Etat) degatsJet(r *Resultat) (int, error) {
	f := st.rg.prog.Formule(fmt.Sprintf("attaques.%d.degats_jet", st.rg.place["attaque."+r.Type]))
	if f == nil {
		return 0, nil
	}
	n, err := f.Entier(formules.Contexte{Valeurs: r.lireCoup(), ModDe: r.Jet.demande(st.rg, st.Cbts[r.Att]).ModDe})
	if err != nil {
		return 0, refusDuJet(err)
	}
	return n, nil
}

// plusJet ajoute aux dégâts ce que donne le jet.
func plusJet(brut, n int, detail string) (int, string) {
	if n == 0 {
		return brut, detail
	}
	return max(0, brut+n), detail + " " + signe(n) + " (jet)"
}

// juger fixe le verdict d'une attaque : critique d'office, seuil, défense, et ce que le jet ajoute aux
// dégâts. touche : l'attaque porte.
func (st *Etat) juger(r *Resultat) (v jets.Verdict, touche bool, err error) {
	v = r.Jet.Verdict
	if r.AutoCrit { // l'état de la cible : touchée d'office, au mieux
		if m, ok := st.rg.jets[r.Jet.Jet].Meilleur(r.Jet.Lus); ok {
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
	r.Verdict, r.Palier, r.Contree, r.Localisation = st.classe(r.Jet.Jet, v), v.Nom, false, ""
	if r.Defense != nil { // il faut réussir son jet et l'emporter sur la défense
		issue, err := st.rg.jets[r.Jet.Jet].Opposer(r.Jet.Resultat, r.Defense.Jet.Resultat)
		if err != nil {
			return v, false, refusDuJet(err)
		}
		r.Defense.Ecart, r.Defense.Gagne = issue.Ecart, issue.Gagnant == "defenseur"
		if v.Reussite && r.Defense.Gagne {
			r.Verdict, r.Contree = "miss", true
		}
	}
	touche = v.Reussite && !r.Contree
	if touche {
		r.Localisation = r.Jet.Localisation
	}
	r.DmJet = 0
	if touche {
		n, err := st.degatsJet(r)
		if err != nil {
			return v, false, err
		}
		r.DmJet = n
	}
	return v, touche, nil
}

// resoudre fixe le verdict d'une attaque et lance les dégâts.
func (st *Etat) resoudre(r *Resultat) error {
	if r.Jet.Attend() { // rien n'est jugé tant qu'il n'a pas choisi ses dés
		r.CalcAffiche = r.Calc + r.Mention
		nom := "?"
		if a, ok := st.Cbts[r.Att]; ok {
			nom = a.Nom
		}
		st.log(fmt.Sprintf("%s attaque (%s) : dés à choisir.", gras(nom), r.Attaque), "atk")
		return nil
	}
	v, touche, err := st.juger(r)
	if err != nil {
		return err
	}
	r.DmDetail, r.Brut, r.Final, r.Retire, r.DegatsParts = nil, nil, nil, st.retire(r), nil
	r.oublierSuites()
	if v.Degats != nil && strings.TrimSpace(r.DmExpr) != "" {
		r.DmPlus = v.Degats.Plus
	}
	if touche && r.typee() && r.DmReel {
		r.DegatsParts = st.partsDuCoup(r.TypeDegats, r.DmExpr, r.DmJet, r.Parts)
		st.direDes(r.DegatsParts, v.Degats)
	} else if touche && r.DmReel {
		r.DmALancer = st.aLancer(v.Degats, true, r.DmExpr)
	}
	plus := ""
	if touche && !r.DmReel {
		if err := st.lancerPlus(r); err != nil {
			return err
		}
		plus = r.DmPlusDetail
	}
	if touche && !r.DmReel && (strings.TrimSpace(r.DmExpr) != "" || len(r.Parts) > 0) {
		var brut int
		var d string
		if r.typee() {
			l := st.partsDuCoup(r.TypeDegats, r.DmExpr, r.DmJet, r.Parts)
			total, err := st.lancerParts(l, st.Cbts[r.Cible], v.Degats, r.DmJet, r.DmPlusTotal, plus)
			if err != nil {
				return err
			}
			r.DegatsParts, brut, d = l, total, texteParts(l)
		} else {
			j, err := lancerDm(st.rg.jeu(), r.DmExpr, doser(v.Degats, true), st.de(De))
			if err != nil {
				return err
			}
			brut, d = plusDes(j.Total, r.DmPlusTotal, j.Detail, plus)
			brut, d = plusJet(brut, r.DmJet, d)
		}
		final, err := st.reduire(r, brut)
		if err != nil {
			return err
		}
		r.Brut, r.Final, r.DmDetail = &brut, &final, &d
		if err := st.recevoir(r); err != nil {
			return err
		}
	}
	r.SansDm = touche && r.Brut == nil && !r.DmReel
	libelle := st.libelle(r, v)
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
		st.log(fmt.Sprintf("%s attaque %s (%s, %s) : %s → %s", gras(nomA), gras(nomT), r.Attaque, st.nomType(r.Type), r.CalcAffiche, libelle), "atk")
	}
	r.Depenses, r.Permises = st.nomsDepenses(r.Jet), st.permises(st.Cbts[r.Att], r.Jet)
	return st.suites(r)
}

// nomType : le nom d'un type d'attaque, pour le journal.
func (st *Etat) nomType(cle string) string {
	if x := st.rg.Attaque(cle); x != nil && x.Nom != "" {
		return strings.ToLower(x.Nom)
	}
	return cle
}

// libelle : ce que le journal dit d'une attaque jugée ; fixe aussi le calcul qu'affiche l'écran.
func (st *Etat) libelle(r *Resultat, v jets.Verdict) string {
	ajout := ""
	if r.Jet.Ajout != 0 {
		ajout = " " + signe(r.Jet.Ajout) + " (" + strings.Join(st.nomsDepenses(r.Jet), ", ") + ")"
	}
	r.CalcAffiche = r.Calc + ajout + " " + contreSeuil(r.Jet.Resultat, r.SeuilNom) + suiteResultats(r.Jet.Resultat) + r.Mention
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
	if r.Defense != nil {
		libelle += fmt.Sprintf(" ; %s : %s → %s", r.Defense.Nom, r.Defense.Calc, strings.ToLower(r.Defense.Palier))
		if v.Reussite {
			libelle += map[bool]string{true: " ; l'attaque est contrée", false: " ; l'attaque passe"}[r.Contree]
		}
	}
	if r.Localisation != "" {
		libelle += " (" + r.Localisation + ")"
	}
	return libelle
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
		if _, cout, err := jet.Possible(x.Cle, j.demande(st.rg, c), j.Resultat); err == nil && st.solde(c, map[string]int{x.Ressource: cout}) == nil {
			y := DepensePermise{Cle: x.Cle, Nom: nomDepense(x.Depense), Ressource: x.Ressource, Cout: cout}
			if bas, haut, libre := jet.Montants(x.Cle, j.demande(st.rg, c), j.Resultat); libre {
				y.Min, y.Max = bas, haut
			}
			out = append(out, y)
		}
	}
	return out
}

// depenser : un PJ paie, après avoir vu son jet, ce que le pack permet (un point de chance…).
func (st *Etat) depenser(c *Combattant, j *JetEnCours, p Action) error {
	r, ressource, cout, err := st.essaiDepense(c, j, p)
	if err != nil {
		return err
	}
	st.payerDepense(c, ressource, cout)
	j.Resultat = r
	return nil
}

// essaiDepense : ce que donnerait la dépense cle de c sur ce jet, sans rien payer ni changer.
func (st *Etat) essaiDepense(c *Combattant, j *JetEnCours, p Action) (r jets.Resultat, ressource string, cout int, err error) {
	jet := st.rg.jets[j.Jet]
	if jet == nil || len(jet.Depenses()) == 0 {
		return r, "", 0, ErrAction("Les règles de cet univers ne prévoient rien à dépenser sur ce jet.")
	}
	cle := p.Cle
	if cle == "" {
		cle = jet.Depenses()[0].Cle
	}
	d := j.demande(st.rg, c)
	d.Montant = p.Montant
	x, cout, err := jet.Possible(cle, d, j.Resultat)
	if err != nil {
		return r, "", 0, refusDuJet(err)
	}
	if c == nil || c.Camp != "pj" || st.compteur(c, x.Ressource).Actuel < cout {
		return r, "", 0, ErrAction(fmt.Sprintf("Seul un PJ qui a encore de quoi payer (%s) peut le faire.", st.rg.nomRessource(x.Ressource)))
	}
	if r, err = jet.Depenser(cle, d, j.Resultat); err != nil {
		return r, "", 0, refusDuJet(err)
	}
	return r, x.Ressource, cout, nil
}

func (st *Etat) payerDepense(c *Combattant, ressource string, cout int) {
	k := st.compteur(c, ressource)
	k.Actuel -= cout
	st.poserCompteur(c, ressource, k)
}

// depenseAttaque : une dépense sur l'attaque en cours.
func (st *Etat) depenseAttaque(p Action) error {
	r := st.Resultat
	if r == nil || r.Applique != nil || r.EffetsFaits || r.Jet == nil {
		return ErrAction("Aucune attaque en cours.")
	}
	if r.Encaissement.decide() {
		return ErrAction(msgEncaisse)
	}
	if err := st.depenser(st.Cbts[r.Att], r.Jet, p); err != nil {
		return err
	}
	if err := st.resoudre(r); err != nil {
		return err
	}
	st.recalerEvt(r, strings.Join(r.Depenses, ", "))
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
		case c.Inconnue("ressource." + k + ".max"):
			return st.exiger(c, "ressource."+k+".max")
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

// appliquerDes : dés réels. valeurs : le total annoncé à la table (dés + bonus) de chaque part, dans
// l'ordre de « degats_parts » (une seule pour un coup sans type ni part) ; un critique qui porte sur le
// total le multiplie, et la cible le réduit, comme pour des dés lancés ici. Un critique qui ne porte que
// sur les dés est déjà compté dans ce que la table annonce.
func (st *Etat) appliquerDes(valeurs []int) error {
	r := st.Resultat
	if r == nil || r.Applique != nil || r.Verdict == "miss" || !r.DmReel || r.Jet == nil || r.Jet.Attend() {
		return ErrAction("Aucun dégât à saisir.")
	}
	if r.Encaissement.decide() {
		return ErrAction(msgEncaisse)
	}
	attendues := 1
	if r.typee() {
		attendues = len(r.DegatsParts)
	}
	if r.DmPlus != "" {
		attendues++
	}
	if len(valeurs) != attendues {
		if attendues > 1 {
			return ErrAction(fmt.Sprintf("Saisissez le total de chacune des %d parts de dégâts.", attendues))
		}
		return ErrAction("Saisissez le total des dés de dégâts.")
	}
	if slices.ContainsFunc(valeurs, func(v int) bool { return v > formules.ResultatMax }) {
		return ErrAction("Ce total de dégâts est trop grand.")
	}
	if slices.ContainsFunc(valeurs, func(v int) bool { return v < 0 }) {
		return ErrAction("Saisissez le total des dés de dégâts.")
	}
	plus, detailPlus := 0, ""
	if r.DmPlus != "" { // les dés en plus du palier, annoncés à part : ils ne se multiplient pas
		plus = valeurs[attendues-1]
		valeurs, detailPlus = valeurs[:attendues-1], strconv.Itoa(plus)
	}
	facteur := 1
	if d := r.Jet.Verdict.Degats; d != nil && d.Sur == "total" && d.Facteur > 1 {
		facteur = d.Facteur
	}
	var brut int
	var detail string
	if r.typee() {
		t, err := st.get(r.Cible)
		if err != nil {
			return err
		}
		if brut, err = st.saisirParts(r.DegatsParts, t, valeurs, facteur, r.DmJet, plus, detailPlus); err != nil {
			return err
		}
		detail = texteParts(r.DegatsParts)
	} else {
		v := valeurs[0]
		brut, detail = v, strconv.Itoa(v)
		if facteur > 1 {
			brut, detail = facteur*v, fmt.Sprintf("(%d) × %d", v, facteur)
		}
		brut, detail = plusDes(brut, plus, detail, detailPlus)
		brut, detail = plusJet(brut, r.DmJet, detail)
	}
	final, err := st.reduire(r, brut)
	if err != nil {
		return err
	}
	r.Brut, r.Final, r.DmDetail = &brut, &final, &detail
	if err := st.recevoir(r); err != nil {
		return err
	}
	if r.Encaissement.attend() {
		return nil
	}
	return st.appliquerDm(*r.Final)
}

func (st *Etat) appliquerDm(v int) error {
	r := st.Resultat
	if r == nil || r.Applique != nil || r.Verdict == "miss" {
		return ErrAction("Aucun dégât en attente.")
	}
	if r.Jet != nil && r.Jet.Attend() {
		return ErrAction("Choisissez d'abord les dés gardés.")
	}
	if r.Encaissement.attend() {
		return r.Encaissement.refus(st.nomDe(r.Cible))
	}
	t, err := st.get(r.Cible)
	if err != nil {
		return err
	}
	v = max(0, v)
	if r.Jet != nil {
		if err := st.viser(r, v); err != nil {
			return err
		}
	}
	nomA := "?"
	if a, ok := st.Cbts[r.Att]; ok {
		nomA = a.Nom
	}
	st.source = r.Att
	avant := t.Pv
	pourquoi := fmt.Sprintf("%s subit %d DM de %s", gras(t.Nom), v, gras(nomA))
	if len(r.DegatsParts) > 0 && r.DmDetail != nil {
		pourquoi += " (" + *r.DmDetail
		if r.Brut != nil && r.Final != nil && *r.Brut != *r.Final {
			pourquoi += fmt.Sprintf(" ; total %d, réduit à %d", *r.Brut, *r.Final)
		}
		pourquoi += ")"
	}
	err = st.subirCoup(r, t, v, pourquoi)
	st.source = ""
	if err != nil {
		return err
	}
	if r.Ressource == "" && r.Evt > 0 && r.Evt <= len(st.Evts) {
		st.Evts[r.Evt-1].Dm, st.Evts[r.Evt-1].Perte, st.Evts[r.Evt-1].PvC = v, avant-t.Pv, t.Pv
	}
	r.Applique, r.Permises = &v, nil
	if err := st.finirCoup(r, t, v); err != nil {
		return err
	}
	if r.EffetsFaits {
		return st.appliquerEffets(r.EffetsCoup)
	}
	r.EffetsFaits = true
	return st.appliquerEffets(slices.Concat(r.Effets, r.EffetsCoup))
}
