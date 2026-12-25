package combat

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/Tchyze/cof_dm/internal/des"
	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/formules"
	"github.com/Tchyze/cof_dm/internal/jets"
	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// Effets de zone (projet 20) : une attaque de monstre ou une capacité qui vise plusieurs combattants à
// la fois. Tout est calculé et jeté avant que rien ne soit payé ni écrit : une cible qui ne convient
// pas refuse l'ensemble.

// SaisieCible : ce qui est propre à une cible dans l'action (« par_cible »). Absent : ce que l'action dit
// pour toutes, ou ce que donnent les règles.
type SaisieCible struct {
	// Nat, Des : ses vrais dés d'attaque, quand la zone en jette un par cible
	Nat *int  `json:"nat"`
	Des []int `json:"des"`
	// Defense et ses dés : ce qu'elle oppose à l'attaque
	Defense      *string  `json:"defense"`
	NatOpp       *int     `json:"nat_opp"`
	DesOpp       []int    `json:"des_opp"`
	VariantesOpp []string `json:"variantes_opp"`
	DiversOpp    *int     `json:"divers_opp"`
	// ParametresOpp : les réglages du jet de défense
	ParametresOpp map[string]int `json:"parametres_opp"`
	// Sa sauvegarde (ses vrais dés vont dans « saisies »)
	VariantesSauvegarde  []string       `json:"variantes_sauvegarde"`
	DiversSauvegarde     int            `json:"divers_sauvegarde"`
	ParametresSauvegarde map[string]int `json:"parametres_sauvegarde"`
	// appliquer_dm : ses dégâts lancés à la table (un total par part), ou le montant que le MJ retient
	Valeurs []int `json:"valeurs"`
	Montant *int  `json:"montant"`
}

// SauvegardeZone : la sauvegarde que chaque cible lance, et ce que fait la réussir.
type SauvegardeZone struct {
	Cle          string `json:"cle"`
	Nom          string `json:"nom"`
	Difficulte   int    `json:"difficulte"`
	SiReussie    string `json:"si_reussie"`               // un mode de dégâts, ou « aucun »
	SiReussieNom string `json:"si_reussie_nom,omitempty"` // le nom du mode
	// SiPalier : ce que des paliers de la sauvegarde font à la place
	SiPalier []ModePalier `json:"si_palier,omitempty"`
}

// Tirage : les dés d'une part, gardés pour qu'une dépense recalcule sans relancer. Des : les faces d'une
// attaque ; Total et Detail : le lancer d'une capacité sans jet.
type Tirage struct {
	Des    []int  `json:"des,omitempty"`
	Lance  bool   `json:"lance,omitempty"`
	Total  int    `json:"total,omitempty"`
	Detail string `json:"detail,omitempty"`
	// Plus : les dés en plus d'un palier, et non une part
	Plus string `json:"plus,omitempty"`
}

// JetSauvegarde : la sauvegarde d'une cible.
type JetSauvegarde struct {
	Lance
	Permises []DepensePermise `json:"permises,omitempty"`
}

// LigneZone : ce que la zone fait à une cible : ce que la ligne unique d'une attaque donne, plus sa
// sauvegarde. Touche : l'effet l'atteint (toujours sans jet d'attaque).
type LigneZone struct {
	Resultat
	Nom        string         `json:"nom"`
	Touche     bool           `json:"touche"`
	Sauvegarde *JetSauvegarde `json:"sauvegarde,omitempty"`
	Tirages    []Tirage       `json:"tirages,omitempty"` // « degats » : chaque
	Soin       int            `json:"soin,omitempty"`
}

// ResultatZone : l'effet de zone en cours. Type : la clé de l'attaque du pack (vide : sans jet
// d'attaque) ; Jet, Degats : « commun » ou « chaque ».
type ResultatZone struct {
	Att        string          `json:"att"`
	Attaque    string          `json:"attaque"`
	Capacite   string          `json:"capacite,omitempty"`
	Type       string          `json:"type,omitempty"`
	Jet        string          `json:"jet,omitempty"`
	Degats     string          `json:"degats"`
	Sauvegarde *SauvegardeZone `json:"sauvegarde,omitempty"`
	// Avertissement : ce que la zone a de rangé que le pack n'a plus, ignoré
	Avertissement string              `json:"avertissement,omitempty"`
	DmExpr        string              `json:"dm_expr,omitempty"`
	TypeDegats    string              `json:"type_degats,omitempty"`
	Parts         []modele.PartDegats `json:"parts,omitempty"`
	Soin          string              `json:"soin,omitempty"`
	Etat          string              `json:"etat,omitempty"`
	Duree         int                 `json:"duree,omitempty"`
	DmReel        bool                `json:"dm_reel"`
	Applique      bool                `json:"applique"`
	// Depenses, Permises : sur le jet commun (en « chaque », elles sont sur les lignes)
	Depenses  []string         `json:"depenses,omitempty"`
	Permises  []DepensePermise `json:"permises,omitempty"`
	JetCommun *JetEnCours      `json:"jet_commun,omitempty"`
	Tirages   []Tirage         `json:"tirages,omitempty"` // « degats » : commun
	Cibles    []LigneZone      `json:"cibles"`
}

// copie : une copie dont les lignes peuvent être recalculées sans toucher à l'originale.
func (z *ResultatZone) copie() *ResultatZone {
	c := *z
	c.Tirages = slices.Clone(z.Tirages)
	c.Cibles = slices.Clone(z.Cibles)
	for i := range c.Cibles {
		l := &c.Cibles[i]
		l.Tirages = slices.Clone(l.Tirages)
		if l.Defense != nil {
			d := *l.Defense
			l.Defense = &d
		}
	}
	return &c
}

func (z *ResultatZone) ligne(id string) *LigneZone {
	for i := range z.Cibles {
		if z.Cibles[i].Cible == id {
			return &z.Cibles[i]
		}
	}
	return nil
}

func (z *ResultatZone) aDesDegats() bool {
	return strings.TrimSpace(z.DmExpr) != "" || len(z.Parts) > 0
}

// agit : appliquer la zone change quelque chose à cette cible.
func (z *ResultatZone) agit(l *LigneZone) bool {
	return l.Touche && (z.aDesDegats() || z.poseEtat(l) || z.Soin != "")
}

func (z *ResultatZone) poseEtat(l *LigneZone) bool {
	mode, _ := z.issue(l)
	return z.Etat != "" && mode != modele.SansType
}

// ---------------------------------------------------------------- ce que dit la zone

// zoneDe : la zone de la capacité employée, sinon celle de la ligne d'attaque.
func (c *Combattant) zoneDe(p Action, ligne *modele.Zone) *modele.Zone {
	if x, ok := c.active(p.Capacite); p.Capacite != "" && ok && x.Action != nil && x.Action.Zone != nil {
		return x.Action.Zone
	}
	return ligne
}

func sansDoublon(l []string) []string {
	var out []string
	for _, x := range l {
		if !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}

// uneCible : sans zone, une seule cible.
func uneCible(p Action) error {
	if len(sansDoublon(p.Cibles)) > 1 {
		return ErrAction("Seule une zone vise plusieurs cibles : choisissez-en une.")
	}
	return nil
}

// ciblesZone : les cibles de la zone, chacune une fois, dans l'ordre reçu.
func (st *Etat) ciblesZone(p Action, z *modele.Zone, a *Combattant, seul bool) ([]*Combattant, error) {
	ids := p.Cibles
	if len(ids) == 0 && p.Cible != "" {
		ids = []string{p.Cible}
	}
	ids = sansDoublon(ids)
	if len(ids) == 0 {
		return nil, ErrAction("Choisissez au moins une cible.")
	}
	if len(ids) > z.Max() {
		return nil, ErrAction(fmt.Sprintf("Cette zone vise %d cibles au plus.", z.Max()))
	}
	out := make([]*Combattant, len(ids))
	for i, id := range ids {
		c, err := st.get(id)
		if err != nil {
			return nil, err
		}
		if seul && c.ID == a.ID {
			return nil, ErrAction("Un combattant ne peut pas s'attaquer lui-même.")
		}
		out[i] = c
	}
	for _, m := range [][]string{cles(p.ParCible), cles(p.Saisies)} {
		for _, id := range m {
			if !slices.Contains(ids, id) {
				return nil, ErrAction("La saisie désigne un combattant qui n'est pas visé.")
			}
		}
	}
	return out, nil
}

func cles[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }

// compilerDifficulte : la difficulté d'une zone, compilée contre le pack comme à son import.
func (rg *Regles) compilerDifficulte(texte string) (*formules.Formule, error) {
	rg.difficulteFaite.Do(func() { rg.difficulte = rg.Pack.Difficultes() })
	return rg.difficulte(texte)
}

func (rg *Regles) sauvegardeDe(cle string) (pack.Sauvegarde, int) {
	if x := rg.Pack.Combat; x != nil {
		for i, s := range x.Sauvegardes {
			if s.Cle == cle {
				return s, i
			}
		}
	}
	return pack.Sauvegarde{}, -1
}

func (rg *Regles) modeDegats(cle string) (pack.ModeDegats, int) {
	if x := rg.Pack.Combat; x != nil {
		for i, m := range x.ModesDegats {
			if m.Cle == cle {
				return m, i
			}
		}
	}
	return pack.ModeDegats{}, -1
}

// ZoneInconnues : ce qu'une zone désigne et que le pack n'a pas (« zone.sauvegarde.x », « zone.difficulte »,
// « zone.si_reussie.x », « zone.si_palier.x »). Tant qu'il en reste, la zone se joue sans sauvegarde.
func (rg *Regles) ZoneInconnues(z *modele.Zone) []string {
	if z == nil || z.Sauvegarde == "" {
		return nil
	}
	var out []string
	x, i := rg.sauvegardeDe(z.Sauvegarde)
	if i < 0 {
		out = append(out, "zone.sauvegarde."+z.Sauvegarde)
	}
	if _, err := rg.compilerDifficulte(z.Difficulte); err != nil {
		out = append(out, "zone.difficulte")
	}
	if m := z.Effet(); m != modele.SansType {
		if _, i := rg.modeDegats(m); i < 0 {
			out = append(out, "zone.si_reussie."+m)
		}
	}
	paliers := rg.paliers(x.Jet)
	for _, k := range cles(z.SiPalier) {
		_, j := rg.modeDegats(z.SiPalier[k])
		if i >= 0 && !slices.ContainsFunc(paliers, func(n Nomme) bool { return n.Cle == k }) || j < 0 && z.SiPalier[k] != modele.SansType {
			out = append(out, "zone.si_palier."+k)
		}
	}
	return out
}

// VerifierZone : une zone saisie ne désigne que ce que le pack a, et sa difficulté se compile.
func (rg *Regles) VerifierZone(z *modele.Zone) error {
	if z == nil {
		return nil
	}
	if e := z.Verifier(); e != nil {
		return ErrAction(fmt.Sprintf("zone.%v.", e))
	}
	l := rg.ZoneInconnues(z)
	if len(l) == 0 {
		return nil
	}
	switch {
	case l[0] == "zone.difficulte":
		_, err := rg.compilerDifficulte(z.Difficulte)
		return ErrAction(fmt.Sprintf("zone.difficulte : %v.", err))
	case strings.HasPrefix(l[0], "zone.sauvegarde."):
		return ErrAction(fmt.Sprintf("Le pack système n'a pas la sauvegarde « %.40s ».", z.Sauvegarde))
	case strings.HasPrefix(l[0], "zone.si_palier."):
		k := strings.TrimPrefix(l[0], "zone.si_palier.")
		return ErrAction(fmt.Sprintf("Le pack système n'a pas le palier « %.40s » pour cette sauvegarde, ou pas le mode de dégâts « %.40s ».", k, z.SiPalier[k]))
	}
	return ErrAction(fmt.Sprintf("Le pack système n'a pas le mode de dégâts « %.40s ».", z.SiReussie))
}

// preparerSauvegarde : la sauvegarde de la zone et sa difficulté, lue sur l'attaquant.
func (st *Etat) preparerSauvegarde(a *Combattant, z *modele.Zone, r *ResultatZone) error {
	if z.Sauvegarde == "" {
		return nil
	}
	if len(st.rg.ZoneInconnues(z)) > 0 {
		r.Avertissement = "La sauvegarde de cette zone désigne ce que le pack système n'a plus : elle est ignorée."
		return nil
	}
	x, _ := st.rg.sauvegardeDe(z.Sauvegarde)
	f, err := st.rg.compilerDifficulte(z.Difficulte)
	if err != nil {
		return refusDuJet(err)
	}
	var noms []string
	for _, n := range f.Noms() {
		noms = append(noms, strings.TrimPrefix(n, "att."))
	}
	v := st.effectivesDe(a, noms)
	for k, x := range maps.Clone(v) {
		v["att."+k] = x
	}
	if a.Ref == nil || a.Ref.Kind != "pj" { // une feuille porte tout ; un monstre, ce que sa fiche a
		for _, n := range deFiche(f.Noms()) {
			_, k, _ := strings.Cut(n, ".")
			_, ok := a.Valeurs[n]
			if _, parCarac := a.Valeurs["carac."+k]; ok || strings.HasPrefix(n, "mod.") && parCarac || strings.HasPrefix(n, "ressource.") || !st.rg.entiere(n) {
				continue
			}
			r.Avertissement = fmt.Sprintf("La difficulté lit « %s », que %s n'a pas : comptée 0.", st.rg.Nom(n), a.Nom)
		}
	}
	d, err := f.Entier(formules.Contexte{Valeurs: v, ModDe: st.rg.modDe(a)})
	if err != nil {
		return ErrAction("Difficulté de la zone : " + refusDuJet(err).Error())
	}
	r.Sauvegarde = &SauvegardeZone{Cle: x.Cle, Nom: x.Nom, Difficulte: d, SiReussie: z.Effet(), SiPalier: st.rg.siPalier(z, x.Jet)}
	if m, i := st.rg.modeDegats(z.Effet()); i >= 0 {
		r.Sauvegarde.SiReussieNom = m.Nom
	}
	return nil
}

// sauvegarderZone : la cible t lance sa sauvegarde, si la zone en demande une et qu'elle est atteinte.
func (st *Etat) sauvegarderZone(p Action, a, t *Combattant, z *ResultatZone, l *LigneZone) error {
	if z.Sauvegarde == nil || !l.Touche || l.Sauvegarde != nil {
		return nil
	}
	x, i := st.rg.sauvegardeDe(z.Sauvegarde.Cle)
	if i < 0 {
		return ErrAction("Le pack système de cet univers n'a plus cette sauvegarde.")
	}
	saisie := p.Saisies[t.ID]
	if z.DmReel && !p.OppAuto && saisie == nil {
		return ErrAction(fmt.Sprintf("Saisissez aussi la sauvegarde (%s) de %s, lancée à la table.", x.Nom, t.Nom))
	}
	n, err := st.valeurDe(t, fmt.Sprintf("combat.sauvegardes.%d.bonus", i))
	if err != nil {
		return err
	}
	s := p.ParCible[t.ID]
	lance, err := st.lancerPour(t, a, x.Jet, x.Nom, map[string]any{"bonus": n, "valeur": n, "divers": s.DiversSauvegarde,
		"difficulte": z.Sauvegarde.Difficulte}, s.VariantesSauvegarde, s.ParametresSauvegarde, saisie)
	if err != nil {
		return err
	}
	l.Sauvegarde = &JetSauvegarde{Lance: lance}
	return nil
}

// ---------------------------------------------------------------- attaque de zone

// pourCible : l'action telle qu'elle vaut pour une cible.
func (p Action) pourCible(id string, seule bool) Action {
	s := p.ParCible[id]
	if !seule { // les dés donnés pour une seule cible ne valent pas pour toutes
		p.NatOpp, p.DesOpp = nil, nil
	}
	if s.Defense != nil {
		p.Defense = s.Defense
	}
	if s.NatOpp != nil || s.DesOpp != nil {
		p.NatOpp, p.DesOpp = s.NatOpp, s.DesOpp
	}
	if s.VariantesOpp != nil {
		p.VariantesOpp = s.VariantesOpp
	}
	if s.ParametresOpp != nil {
		p.ParametresOpp = s.ParametresOpp
	}
	if s.DiversOpp != nil {
		p.DiversOpp = *s.DiversOpp
	}
	return p
}

func (st *Etat) attaquerZone(p Action, a *Combattant, atk fiches.Attaque, zone *modele.Zone) error {
	z := *zone
	if e := z.Verifier(); e != nil {
		return ErrAction(fmt.Sprintf("zone.%v.", e))
	}
	cibles, err := st.ciblesZone(p, &z, a, true)
	if err != nil {
		return err
	}
	if err := st.solde(a, p.Cout); err != nil {
		return err
	}
	k, err := st.preparerCoup(atk)
	if err != nil {
		return err
	}
	if p.Capacite != "" {
		if _, err := st.utilisable(a, p.Capacite); err != nil {
			return err
		}
	}
	// l'action se vérifie ici et ne se consomme qu'à la fin
	act := maps.Clone(a.Act)
	suffixe, err := st.actionAttaque(a, p.Act)
	a.Act = act
	if err != nil {
		return err
	}
	if err := st.degatsDuCoup(a, p, &k); err != nil {
		return err
	}
	r := &ResultatZone{Att: a.ID, Attaque: k.nom + suffixe, Capacite: p.Capacite, Type: k.def.Cle, Jet: modele.ZoneChaque,
		Degats: modele.ZoneCommun, DmExpr: k.exprDm, TypeDegats: typeEffectif(k.typeDegats), Parts: k.parts, DmReel: p.Mode == "reel",
		Duree: max(0, p.Duree)}
	if z.JetCommun() {
		r.Jet = modele.ZoneCommun
	}
	if !z.DegatsCommuns() {
		r.Degats = modele.ZoneChaque
	}
	if e := strings.TrimSpace(p.Etat); e != "" {
		if r.Etat, err = nomEtat(e); err != nil {
			return err
		}
	}
	if err := st.preparerSauvegarde(a, &z, r); err != nil {
		return err
	}
	for _, t := range cibles {
		if err := st.jaugesVisees(k, t); err != nil {
			return err
		}
	}
	for i, t := range cibles {
		pt := p.pourCible(t.ID, len(cibles) == 1)
		d, annulees, faces, err := st.demandeAttaque(a, t, k, pt)
		if err != nil {
			return err
		}
		var lance jets.Resultat
		switch {
		case z.JetCommun() && i > 0:
			lance, err = k.jet.Rejuger(d, r.JetCommun.Resultat)
		case z.JetCommun():
			d.Saisie = saisieAttaque(p.Mode, p.Nat, p.Des)
			if lance, err = k.jet.Lancer(d); err == nil {
				r.JetCommun = &JetEnCours{Resultat: lance, Lus: d.Valeurs, FacesMax: d.FacesMax, Plus: d.Plus}
			}
		default:
			nat, des := p.ParCible[t.ID].Nat, p.ParCible[t.ID].Des
			if len(cibles) == 1 && nat == nil && des == nil {
				nat, des = p.Nat, p.Des
			}
			d.Saisie = saisieAttaque(p.Mode, nat, des)
			if lance, err = k.jet.Lancer(d); err != nil {
				return ErrAction("Jet d'attaque contre " + t.Nom + " : " + refusDuJet(err).Error())
			}
		}
		if err != nil {
			return refusDuJet(err)
		}
		if lance.Attend() {
			return ErrAction("Ce jet laisse choisir ses dés : il ne sert pas à un effet de zone.")
		}
		res := st.resultatAttaque(a, t, k, pt, d, annulees, faces, lance)
		res.Attaque = r.Attaque
		if !res.AutoCrit {
			if res.Defense, err = st.opposerDefense(pt, a, t, k); err != nil {
				return err
			}
		}
		r.Cibles = append(r.Cibles, LigneZone{Resultat: *res, Nom: t.Nom})
	}
	for i, t := range cibles {
		l := &r.Cibles[i]
		if _, l.Touche, err = st.juger(&l.Resultat); err != nil {
			return err
		}
		if err := st.sauvegarderZone(p, a, t, r, l); err != nil {
			return err
		}
	}
	if err := st.calculerZone(r); err != nil {
		return err
	}
	// tout est jeté : l'action, l'utilisation et les ressources se paient une fois
	if _, err := st.actionAttaque(a, p.Act); err != nil {
		return err
	}
	if p.Capacite != "" {
		if _, err := st.utiliser(a, p.Capacite); err != nil {
			return err
		}
	}
	st.payer(a, p.Cout)
	for i, t := range cibles {
		l := &r.Cibles[i]
		l.Evt = st.noterAttaque(a, t, atk, &l.Resultat)
		st.journalLigne(r, l)
	}
	premiere := cibles[0].ID
	a.Cible = &premiere
	st.noterPermises(r)
	st.Zone, st.Resultat, st.Test, st.Serie = r, nil, nil, nil
	return nil
}

// journalLigne : le jet contre une cible, et sa sauvegarde.
func (st *Etat) journalLigne(z *ResultatZone, l *LigneZone) {
	nomA := "?"
	if a, ok := st.Cbts[z.Att]; ok {
		nomA = a.Nom
	}
	if z.Type != "" {
		libelle := st.libelle(&l.Resultat, l.Jet.Verdict)
		st.log(fmt.Sprintf("%s attaque %s (%s, %s) : %s → %s", gras(nomA), gras(l.Nom), l.Attaque, st.nomType(z.Type), l.CalcAffiche, libelle), "atk")
	}
	if s := l.Sauvegarde; s != nil && l.Touche {
		st.log(fmt.Sprintf("%s de %s (difficulté %d) : %s → %s", z.Sauvegarde.Nom, gras(l.Nom), z.Sauvegarde.Difficulte, s.Calc, strings.ToLower(s.Palier)), "etat")
	}
}

// noterPermises : ce qui peut encore se payer, sur le jet et sur les sauvegardes.
func (st *Etat) noterPermises(z *ResultatZone) {
	z.suites(st)
	a := st.Cbts[z.Att]
	z.Permises, z.Depenses = nil, nil
	if z.JetCommun != nil {
		z.Depenses = st.nomsDepenses(z.JetCommun)
	}
	for i := range z.Cibles {
		l := &z.Cibles[i]
		l.Permises = nil
		if z.Type != "" {
			l.Depenses = st.nomsDepenses(l.Jet)
			switch {
			case z.JetCommun == nil:
				l.Permises = st.permises(a, l.Jet)
			case !l.AutoCrit:
				for _, x := range st.permises(a, l.Jet) {
					if !slices.ContainsFunc(z.Permises, func(y DepensePermise) bool { return y.Cle == x.Cle }) {
						z.Permises = append(z.Permises, x)
					}
				}
			}
		}
		if s := l.Sauvegarde; s != nil && s.Jet != nil {
			x := *s
			x.Permises = st.permises(st.Cbts[l.Cible], s.Jet)
			l.Sauvegarde = &x
		}
	}
}

// suites : ce que chaque verdict change aux jauges. Un jet commun ne le fait qu'une fois à l'attaquant et
// aux réserves de la table. Sans jet lisible, rien.
func (z *ResultatZone) suites(st *Etat) {
	if z.Type == "" {
		return
	}
	faits := map[string]bool{}
	for i := range z.Cibles {
		l := &z.Cibles[i]
		if err := st.suites(&l.Resultat); err != nil {
			st.log("Effets du jet : "+err.Error(), "")
			continue
		}
		if z.JetCommun == nil {
			continue
		}
		l.Effets = slices.DeleteFunc(l.Effets, func(e EffetPret) bool {
			if e.ID == l.Cible {
				return false
			}
			k := fmt.Sprintf("%s %s %v %s %d", l.Jet.Verdict.Cle, e.ID, e.Reserve, e.Cle, e.Valeur)
			deja := faits[k]
			faits[k] = true
			return deja
		})
	}
}

// ---------------------------------------------------------------- dégâts

// partSauvee : une part de brut points, après la sauvegarde de la cible (le mode qu'elle lui donne, avant
// ceux de son type), puis les résistances.
func (st *Etat) partSauvee(z *ResultatZone, l *LigneZone, x *PartSubie, resistances []modele.Resistance, brut int) error {
	cle, titre := z.issue(l)
	if cle == "" {
		return st.subir(x, resistances, brut)
	}
	m := ModeApplique{Mode: cle, Nom: titre, Avant: brut}
	if cle == modele.SansType {
		resistances = nil
	} else {
		mode, i := st.rg.modeDegats(cle)
		f := st.rg.prog.Formule(fmt.Sprintf("combat.modes_degats.%d.formule", i))
		if i < 0 || f == nil {
			return ErrAction("Le pack système de cet univers n'a plus le mode de la sauvegarde.")
		}
		n, err := f.Entier(formules.Contexte{Valeurs: map[string]any{"degats": brut, "valeur": 0}})
		if err != nil {
			return refusDuJet(err)
		}
		m.Nom, m.Apres = titre+" : "+mode.Nom, max(0, n)
	}
	if err := st.subir(x, resistances, m.Apres); err != nil {
		return err
	}
	x.Brut, x.Modes = &brut, append([]ModeApplique{m}, x.Modes...)
	return nil
}

// totaliser : la somme des parts, réduite une fois ; aucun dégât pour qui réussit quand la zone le dit.
func (st *Etat) totaliser(z *ResultatZone, l *LigneZone, parts []PartSubie) error {
	brut := 0
	for _, x := range parts {
		brut += *x.Apres
	}
	detail := texteParts(parts)
	if len(parts) == 1 && parts[0].TypeDegats == "" && len(parts[0].Modes) == 0 {
		detail = parts[0].Des
	}
	final := brut
	var err error
	mode, _ := z.issue(l)
	switch {
	case mode == modele.SansType:
		final = 0
	case z.Type != "":
		if final, err = st.reduire(&l.Resultat, brut); err != nil {
			return err
		}
	default:
		if f := st.rg.prog.Formule("combat.reduction_sans_jet"); f != nil {
			a, t := st.Cbts[z.Att], st.Cbts[l.Cible]
			if a == nil { // le lanceur a quitté le combat
				a = t
			}
			n, err := f.Entier(formules.Contexte{Valeurs: st.lus(a, t, map[string]any{"degats": brut}), ModDe: st.rg.modDe(a)})
			if err != nil {
				return refusDuJet(err)
			}
			if final = max(0, n); final != brut {
				detail += fmt.Sprintf(" = %d, réduits", brut)
			}
		}
	}
	l.DegatsParts, l.Brut, l.Final, l.DmDetail = parts, &brut, &final, &detail
	if z.Type != "" {
		return st.recevoir(&l.Resultat)
	}
	return nil
}

// lancerPart : les dés d'une part (rang 0 : la principale), lancés une fois puis relus.
func lancerPart(jeu *des.Jeu, z *ResultatZone, tirages *[]Tirage, rang int, dm string, x dosage) (brut int, detail string, err error) {
	for len(*tirages) <= rang {
		*tirages = append(*tirages, Tirage{})
	}
	t := (*tirages)[rang]
	switch {
	case strings.TrimSpace(dm) == "":
		return 0, "0", nil
	case z.Type != "": // une attaque : le facteur du palier s'applique aux mêmes dés
		lus := 0
		t.Des = slices.Clone(t.Des)
		j, err := lancerDm(jeu, dm, x, func(faces int) int {
			if lus == len(t.Des) {
				t.Des = append(t.Des, De(faces))
			}
			lus++
			return t.Des[lus-1]
		})
		if err != nil {
			return 0, "", err
		}
		brut, detail = j.Total, j.Detail
	case !t.Lance:
		r, err := lancerOuNombre(jeu, dm)
		if err != nil {
			return 0, "", ErrAction("Dégâts : " + err.Error())
		}
		t = Tirage{Lance: true, Total: max(0, r.Total), Detail: r.Detail}
		fallthrough
	default:
		brut, detail = t.Total, t.Detail
	}
	(*tirages)[rang] = t
	return brut, detail, nil
}

// calculerZone : les dégâts de chaque cible, depuis les dés gardés. Avec les vrais dés, les parts
// attendent la table. Une cible qui a déjà encaissé (ou passé) garde son coup tel qu'elle l'a réglé.
func (st *Etat) calculerZone(z *ResultatZone) error {
	plus := 0 // la part principale, même vide, dès que le jet ajoute à une cible : les parts restent les mêmes
	for i := range z.Cibles {
		if z.Cibles[i].DmJet != 0 {
			plus = 1
		}
	}
	for i := range z.Cibles {
		l := &z.Cibles[i]
		if l.Encaissement.decide() {
			continue
		}
		l.DmDetail, l.Brut, l.Final, l.DegatsParts, l.SansDm, l.Retire = nil, nil, nil, nil, false, 0
		l.oublierSuites()
		if !l.Touche || !z.aDesDegats() {
			l.SansDm = l.Touche
			continue
		}
		parts := st.partsDuCoup(z.TypeDegats, z.DmExpr, plus, z.Parts)
		mode, _ := z.issue(l)
		aucun := mode == modele.SansType
		if z.Type != "" && !aucun && l.Jet.Verdict.Degats != nil && strings.TrimSpace(z.DmExpr) != "" {
			l.DmPlus = l.Jet.Verdict.Degats.Plus
		}
		if z.DmReel && !aucun {
			l.DegatsParts = parts
			if z.Type != "" {
				st.direDes(parts, l.Jet.Verdict.Degats)
				l.Retire = st.retire(&l.Resultat)
			}
			continue
		}
		var palier *pack.Degats
		if z.Type != "" {
			palier = l.Jet.Verdict.Degats
		}
		tirages := &z.Tirages
		if z.Degats == modele.ZoneChaque {
			tirages = &l.Tirages
		}
		res := st.resistances(st.Cbts[l.Cible])
		autres := 0
		for k := range parts {
			x := &parts[k]
			rang := 0
			if !x.Principale {
				autres++
				rang = autres
			}
			brut, detail := 0, "0"
			if !aucun {
				var err error
				if brut, detail, err = lancerPart(st.rg.jeu(), z, tirages, rang, x.Dm, doser(palier, x.Principale)); err != nil {
					return err
				}
				if x.Principale {
					if l.DmPlus != "" {
						n, d, err := lancerPart(st.rg.jeu(), z, tirages, tiragePlus(tirages, len(z.Parts), l.DmPlus), l.DmPlus, dosage{facteur: 1})
						if err != nil {
							return err
						}
						l.DmPlusTotal, l.DmPlusDetail = n, strings.TrimPrefix(d, "+ ")
						brut, detail = plusDes(brut, n, detail, l.DmPlusDetail)
					}
					brut, detail = plusJet(brut, l.DmJet, detail)
				}
			}
			x.Des = strings.TrimPrefix(detail, "+ ")
			if err := st.partSauvee(z, l, x, res, brut); err != nil {
				return err
			}
		}
		if err := st.totaliser(z, l, parts); err != nil {
			return err
		}
	}
	return nil
}

// facteurTable : par quoi l'application multiplie le total annoncé (total) et ce que la table a déjà dû
// compter dans ses dés (des, vide : rien) pour cette cible.
func facteurTable(z *ResultatZone, l *LigneZone) (total int, des string) {
	total = 1
	if z.Type == "" {
		return
	}
	if d := l.Jet.Verdict.Degats; d != nil {
		switch {
		case d.Sur == "max" || d.Sur == "des" && d.Facteur != 1:
			des = fmt.Sprintf("%s × %d", d.Sur, d.Facteur)
		case d.Sur != "des" && d.Facteur > 1:
			total = d.Facteur
		}
		if d.Relance != nil { // la table lance plus de dés pour cette cible
			des = strings.TrimSpace(fmt.Sprintf("%s relance %v", des, *d.Relance))
		}
		if l.DmPlus != "" { // à annoncer en plus : cette cible ne partage pas le total des autres
			des = strings.TrimSpace(des + " + " + l.DmPlus)
		}
	}
	return
}

// saisirZone : les vrais dés de dégâts, un total par part : les mêmes pour toutes les cibles en
// « commun » (« valeurs »), sauf celle qui a les siens (« par_cible »).
func (st *Etat) saisirZone(p Action, z *ResultatZone) error {
	var attentes []*LigneZone
	differents := map[string]bool{}
	for i := range z.Cibles {
		if l := &z.Cibles[i]; len(l.DegatsParts) > 0 && l.Final == nil {
			attentes = append(attentes, l)
			_, des := facteurTable(z, l)
			differents[des] = true
		}
	}
	if len(attentes) == 0 {
		return ErrAction("Aucun dégât à saisir.")
	}
	for _, l := range attentes {
		valeurs := p.ParCible[l.Cible].Valeurs
		facteur, des := facteurTable(z, l)
		// un critique sur les dés est dans le total annoncé : la cible qui l'a ne partage pas celui des autres
		if valeurs == nil && z.Degats == modele.ZoneCommun && (len(differents) == 1 || des == "") {
			valeurs = p.Valeurs
		}
		if valeurs == nil {
			return ErrAction("Saisissez les dégâts de " + l.Nom + ".")
		}
		if slices.ContainsFunc(valeurs, func(v int) bool { return v > formules.ResultatMax }) {
			return ErrAction("Le total de dégâts de " + l.Nom + " est trop grand.")
		}
		attendues := len(l.DegatsParts)
		if l.DmPlus != "" {
			attendues++
		}
		if len(valeurs) != attendues || slices.ContainsFunc(valeurs, func(v int) bool { return v < 0 }) {
			return ErrAction(fmt.Sprintf("Saisissez le total de chacune des %d parts de dégâts de %s.", attendues, l.Nom))
		}
		parts := slices.Clone(l.DegatsParts)
		res := st.resistances(st.Cbts[l.Cible])
		for k := range parts {
			x, v := &parts[k], valeurs[k]
			brut, detail := v, strconv.Itoa(v)
			if facteur > 1 {
				brut, detail = facteur*v, fmt.Sprintf("(%d) × %d", v, facteur)
			}
			if x.Principale {
				if l.DmPlus != "" {
					n := valeurs[len(parts)]
					brut, detail = plusDes(brut, n, detail, strconv.Itoa(n))
				}
				brut, detail = plusJet(brut, l.DmJet, detail)
			}
			x.Des = detail
			if err := st.partSauvee(z, l, x, res, brut); err != nil {
				return err
			}
		}
		if err := st.totaliser(z, l, parts); err != nil {
			return err
		}
	}
	return nil
}

// appliquerZone : « appliquer_dm » d'une zone : toutes les cibles d'un coup.
func (st *Etat) appliquerZone(p Action) error {
	if st.Zone.Applique {
		return ErrAction("Aucun dégât en attente.")
	}
	z := st.Zone.copie()
	for _, id := range cles(p.ParCible) {
		l := z.ligne(id)
		if l == nil {
			return ErrAction("La saisie désigne un combattant qui n'est pas visé.")
		}
		if p.ParCible[id].Montant != nil && !l.Touche {
			return ErrAction("Rien ne s'applique à " + l.Nom + ".")
		}
	}
	if p.Cle == "des" {
		if !z.DmReel {
			return ErrAction("Aucun dégât à saisir.")
		}
		if err := st.saisirZone(p, z); err != nil {
			return err
		}
		if slices.ContainsFunc(z.Cibles, func(l LigneZone) bool { return l.Encaissement.attend() }) {
			st.noterPermises(z)
			st.Zone = z
			return nil
		}
	}
	return st.terminerZone(p, z)
}

// terminerZone applique la zone z à toutes ses cibles.
func (st *Etat) terminerZone(p Action, z *ResultatZone) error {
	montants := make([]int, len(z.Cibles))
	agit := false
	for i := range z.Cibles {
		l := &z.Cibles[i]
		m := p.ParCible[l.Cible].Montant
		agit = agit || len(l.Effets) > 0
		if l.Encaissement.attend() {
			return l.Encaissement.refus(l.Nom)
		}
		if !z.agit(l) && m == nil {
			continue
		}
		agit = true
		switch {
		case m != nil && *m < 0:
			return ErrAction("Les dégâts de " + l.Nom + " ne peuvent pas être négatifs.")
		case m != nil && *m > formules.ResultatMax:
			return ErrAction("Les dégâts de " + l.Nom + " sont trop grands.")
		case m != nil:
			montants[i] = *m
		case l.Final != nil:
			montants[i] = *l.Final
		case len(l.DegatsParts) > 0:
			return ErrAction("Saisissez les dégâts de " + l.Nom + ".")
		}
		if _, err := st.get(l.Cible); err != nil {
			return err
		}
	}
	if !agit {
		return ErrAction("Aucun dégât en attente.")
	}
	nomA := "?"
	if a, ok := st.Cbts[z.Att]; ok {
		nomA = a.Nom
	}
	st.Zone = z
	for i := range z.Cibles {
		l, v := &z.Cibles[i], montants[i]
		l.Permises = nil
		if l.Sauvegarde != nil {
			x := *l.Sauvegarde
			x.Permises = nil
			l.Sauvegarde = &x
		}
		// une zone sans formule de dégâts : le montant que le MJ donne à la main
		saisi := p.ParCible[l.Cible].Montant != nil
		if len(l.Effets) > 0 {
			if err := st.appliquerEffets(l.Effets); err != nil {
				return err
			}
			l.EffetsFaits = true
		}
		if !z.agit(l) && !saisi {
			continue
		}
		t := st.Cbts[l.Cible]
		if z.aDesDegats() || saisi {
			avant := t.Pv
			if z.Type != "" {
				if err := st.viser(&l.Resultat, v); err != nil {
					return err
				}
			}
			if v == 0 {
				st.log(fmt.Sprintf("%s ne subit aucun DM de %s.", gras(t.Nom), gras(nomA)), "")
			} else {
				pourquoi := fmt.Sprintf("%s subit %d DM de %s", gras(t.Nom), v, gras(nomA))
				if l.DmDetail != nil {
					pourquoi += " (" + *l.DmDetail
					if l.Brut != nil && l.Final != nil && *l.Brut != *l.Final {
						pourquoi += fmt.Sprintf(" ; total %d, réduit à %d", *l.Brut, *l.Final)
					}
					pourquoi += ")"
				}
				// sans jet d'attaque, comme une capacité : les dégâts ne sont comptés qu'à qui les subit
				if z.Type != "" {
					st.source = z.Att
				}
				err := st.subirCoup(&l.Resultat, t, v, pourquoi)
				st.source = ""
				if err != nil {
					return err
				}
			}
			if l.Ressource == "" && l.Evt > 0 && l.Evt <= len(st.Evts) {
				st.Evts[l.Evt-1].Dm, st.Evts[l.Evt-1].Perte, st.Evts[l.Evt-1].PvC = v, avant-t.Pv, t.Pv
			}
			l.Applique = &v
			if z.Type != "" {
				if err := st.finirCoup(&l.Resultat, t, v); err != nil {
					return err
				}
				if err := st.appliquerEffets(l.EffetsCoup); err != nil {
					return err
				}
			}
		}
		if z.Soin != "" {
			if err := st.modifierPv(t.ID, l.Soin, ""); err != nil {
				return err
			}
		}
		if z.poseEtat(l) {
			st.poserEtatCapacite(t, z.Etat, z.Duree)
		}
	}
	z.Applique, z.Permises = true, nil
	return nil
}

func (st *Etat) poserEtatCapacite(t *Combattant, etat string, duree int) {
	d := max(0, duree)
	t.Etats[etat] = Duree(d)
	s := ""
	if d > 0 {
		s = fmt.Sprintf(" (%d round%s)", d, map[bool]string{true: "s"}[d > 1])
	}
	st.log(fmt.Sprintf("%s : %s%s.", gras(t.Nom), etat, s), "")
}

// ---------------------------------------------------------------- capacité sans jet d'attaque

func (st *Etat) capaciteZone(p Action, c *Combattant, zone *modele.Zone) error {
	z := *zone
	if e := z.Verifier(); e != nil {
		return ErrAction(fmt.Sprintf("zone.%v.", e))
	}
	cibles, err := st.ciblesZone(p, &z, c, false)
	if err != nil {
		return err
	}
	if err := st.solde(c, p.Cout); err != nil {
		return err
	}
	cap, err := st.utilisable(c, p.Capacite)
	if err != nil {
		return err
	}
	dm := ""
	if p.Dm != nil {
		dm = strings.TrimSpace(*p.Dm)
	}
	typeDegats, parts, err := st.degatsDemandes(c, p, dm, "", nil)
	if err != nil {
		return err
	}
	r := &ResultatZone{Att: c.ID, Attaque: cap.Nom, Capacite: p.Capacite, Degats: modele.ZoneCommun, DmExpr: dm,
		TypeDegats: typeEffectif(typeDegats), Parts: parts, Soin: strings.TrimSpace(p.Soin), DmReel: p.Mode == "reel", Duree: max(0, p.Duree)}
	if !z.DegatsCommuns() {
		r.Degats = modele.ZoneChaque
	}
	if e := strings.TrimSpace(p.Etat); e != "" {
		if r.Etat, err = nomEtat(e); err != nil {
			return err
		}
	}
	if err := st.preparerSauvegarde(c, &z, r); err != nil {
		return err
	}
	for _, t := range cibles {
		r.Cibles = append(r.Cibles, LigneZone{Resultat: Resultat{Att: c.ID, Cible: t.ID, Attaque: cap.Nom, DmExpr: dm,
			TypeDegats: r.TypeDegats, Parts: parts, DmReel: r.DmReel}, Nom: t.Nom, Touche: true})
	}
	for i, t := range cibles {
		if err := st.sauvegarderZone(p, c, t, r, &r.Cibles[i]); err != nil {
			return err
		}
	}
	if err := st.calculerZone(r); err != nil {
		return err
	}
	if r.Soin != "" {
		soin := 0
		for i := range r.Cibles {
			if i == 0 || r.Degats == modele.ZoneChaque {
				x, err := lancerOuNombre(st.rg.jeu(), r.Soin)
				if err != nil {
					return ErrAction("Soin : " + err.Error())
				}
				soin = max(0, x.Total)
			}
			r.Cibles[i].Soin = soin
		}
	}
	if _, err := st.utiliser(c, p.Capacite); err != nil {
		return err
	}
	st.payer(c, p.Cout)
	for i := range r.Cibles {
		st.journalLigne(r, &r.Cibles[i])
	}
	st.noterPermises(r)
	st.Zone, st.Resultat, st.Test, st.Serie = r, nil, nil, nil
	// rien à saisir : la capacité s'applique aussitôt, comme sans zone ; avec une sauvegarde, elle attend
	// « Appliquer », même aux dés virtuels : un PJ peut encore dépenser sur la sienne
	attend := r.Sauvegarde != nil || slices.ContainsFunc(r.Cibles, func(l LigneZone) bool { return len(l.DegatsParts) > 0 && l.Final == nil })
	if !attend && slices.ContainsFunc(r.Cibles, func(l LigneZone) bool { return r.agit(&l) }) {
		return st.terminerZone(Action{}, r.copie())
	}
	return nil
}

// ---------------------------------------------------------------- dépenses

// depenseZone : une dépense sur le jet d'attaque de la zone : commun, elle recalcule toutes les cibles ;
// par cible (id), la sienne.
func (st *Etat) depenseZone(p Action) error {
	if st.Zone.Applique || st.Zone.Type == "" {
		return ErrAction("Aucune attaque en cours.")
	}
	z := st.Zone.copie()
	a, err := st.get(z.Att)
	if err != nil {
		return err
	}
	var (
		ressource string
		cout      int
		changees  []int
		depenses  []string
	)
	if z.JetCommun != nil {
		jet := st.rg.jets[z.JetCommun.Jet]
		if jet == nil {
			return ErrAction("Le pack système de cet univers n'a plus ce jet.")
		}
		var base JetEnCours
		var refus error = ErrAction("Rien à dépenser sur ce jet.")
		premier := true
		for _, l := range z.Cibles { // la dépense se paie sur la première cible qui la permet
			if l.AutoCrit {
				continue
			}
			x := *l.Jet
			if x.Resultat, err = jet.Rejuger(x.demande(st.rg, a), z.JetCommun.Resultat); err != nil {
				return refusDuJet(err)
			}
			r, res, n, err := st.essaiDepense(a, &x, p)
			if err != nil {
				if premier {
					refus, premier = err, false
				}
				continue
			}
			x.Resultat = r
			base, ressource, cout, refus = x, res, n, nil
			break
		}
		if refus != nil {
			return refus
		}
		z.JetCommun = &base
		for i := range z.Cibles {
			x := *z.Cibles[i].Jet
			if x.Resultat, err = jet.Rejuger(x.demande(st.rg, a), base.Resultat); err != nil {
				return refusDuJet(err)
			}
			z.Cibles[i].Jet = &x
			changees = append(changees, i)
		}
		depenses = st.nomsDepenses(&base)
	} else {
		id := p.ID
		if id == "" && len(z.Cibles) == 1 {
			id = z.Cibles[0].Cible
		}
		i := slices.IndexFunc(z.Cibles, func(l LigneZone) bool { return l.Cible == id })
		if i < 0 {
			return ErrAction("Choisissez la cible dont vous reprenez le jet.")
		}
		x := *z.Cibles[i].Jet
		if x.Resultat, ressource, cout, err = st.essaiDepense(a, &x, p); err != nil {
			return err
		}
		z.Cibles[i].Jet = &x
		changees = []int{i}
		depenses = st.nomsDepenses(&x)
	}
	for _, i := range changees {
		l := &z.Cibles[i]
		if l.Encaissement.decide() {
			return ErrAction(msgEncaisse)
		}
		t, err := st.get(l.Cible)
		if err != nil {
			return err
		}
		if _, l.Touche, err = st.juger(&l.Resultat); err != nil {
			return err
		}
		if err := st.sauvegarderZone(p, a, t, z, l); err != nil {
			return err
		}
	}
	if err := st.calculerZone(z); err != nil {
		return err
	}
	st.payerDepense(a, ressource, cout)
	st.log(fmt.Sprintf("%s dépense %s.", gras(a.Nom), strings.Join(depenses, ", ")), "atk")
	for _, i := range changees {
		l := &z.Cibles[i]
		st.journalLigne(z, l)
		if l.Evt > 0 && l.Evt <= len(st.Evts) {
			e := &st.Evts[l.Evt-1]
			if z.JetCommun == nil || e.V != l.Verdict { // commun : à la cible que la dépense a changée
				e.Pc, e.Dep = true, strings.Join(depenses, ", ")
			}
			e.V, e.Ec = l.Verdict, l.echecDuDe()
		}
	}
	st.noterPermises(z)
	st.Zone = z
	return nil
}

// depenseSauvegardeZone : un PJ paie sur sa propre sauvegarde ; ses dégâts se recalculent.
func (st *Etat) depenseSauvegardeZone(p Action) error {
	if st.Zone.Applique {
		return ErrAction("La zone est déjà appliquée : « Annuler » d'abord.")
	}
	z := st.Zone.copie()
	l := z.ligne(p.ID)
	if l == nil || l.Sauvegarde == nil || l.Sauvegarde.Jet == nil || !l.Touche {
		return ErrAction("Ce combattant n'a pas lancé cette sauvegarde.")
	}
	if l.Encaissement.decide() {
		return ErrAction(msgEncaisse)
	}
	c, err := st.get(p.ID)
	if err != nil {
		return err
	}
	j := *l.Sauvegarde.Jet
	r, ressource, cout, err := st.essaiDepense(c, &j, p)
	if err != nil {
		return err
	}
	j.Resultat = r
	s := *l.Sauvegarde
	s.Jet = &j
	st.lireLance(&s.Lance)
	l.Sauvegarde = &s
	if err := st.calculerZone(z); err != nil {
		return err
	}
	st.payerDepense(c, ressource, cout)
	st.log(fmt.Sprintf("%s dépense %s : %s → %s", gras(c.Nom), strings.Join(s.Depenses, ", "), s.Calc, strings.ToLower(s.Palier)), "etat")
	st.noterPermises(z)
	st.Zone = z
	return nil
}

// retirerDeZone : un combattant qui quitte le combat quitte la zone en cours.
func (st *Etat) retirerDeZone(id string) {
	if st.Zone == nil || st.Zone.ligne(id) == nil {
		return
	}
	z := st.Zone.copie()
	z.Cibles = slices.DeleteFunc(z.Cibles, func(l LigneZone) bool { return l.Cible == id })
	if len(z.Cibles) == 0 {
		z = nil
	}
	st.Zone = z
}
