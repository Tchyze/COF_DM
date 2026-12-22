package pack

// PASSERELLE PROVISOIRE. La feuille et le combat ne passent aux tables qu'aux lots 2 et 3 de
// l'ADR 0001 ; d'ici là, ils lisent les structures de internal/pack/ancien, déduites ici du pack.
// FeuilleAncienne disparaît au lot 2, CombatAncien au lot 3, avec ce fichier et le paquet ancien.
//
// Elle ne vaut que pour un pack de la famille COF : caractéristiques for, dex, con, int, sag, cha ;
// ressources pv, pm, pc, pr ; champs carac_magie (et dv, rd, gain_pm) ; valeurs dérivées defense,
// initiative, att_contact, att_distance, att_magie ; attaques contact, distance, magie.
//
// Une formule n'est acceptée que si l'ancien code sait la calculer à l'identique. Elle est
// reconnue à sa forme (arbre syntaxique), ou, pour les coûts et niveaux des rangs, évaluée sur
// tout son domaine. Tout le reste est une erreur, jamais un chiffre approché.

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/expr-lang/expr/ast"
	"github.com/expr-lang/expr/parser"

	"github.com/Tchyze/cof_dm/internal/formules"
	"github.com/Tchyze/cof_dm/internal/pack/ancien"
)

var (
	caracsCOF   = []string{"for", "dex", "con", "int", "sag", "cha"}
	attaquesCOF = map[string]string{"contact": "C", "distance": "D", "magie": "M"}
	deriveesCOF = map[string]string{
		"defense": "", "initiative": "carac.dex",
		"att_contact": "niveau + mod.for", "att_distance": "niveau + mod.dex",
		"att_magie": "niveau + mod_de(champ.carac_magie)",
	}
)

const (
	siMagie   = "champ.carac_magie != ''"
	rangsSans = 20 // rangs sans rang_max, comme l'ancienne montée
)

func horsFamille(chemin, format string, args ...any) error {
	return &Erreur{Chemin: chemin, Msg: fmt.Sprintf(format, args...), NonJouable: true}
}

// arbre : l'arbre d'une formule ; nil si elle ne se lit pas (ou est vide).
func arbre(texte string) ast.Node {
	if texte == "" || len(texte) > 4*formules.LongueurMax {
		return nil
	}
	a, err := parser.Parse(texte)
	if err != nil {
		return nil
	}
	return a.Node
}

// forme : la formule, écrite de façon canonique.
func formeDe(texte string) string {
	if n := arbre(texte); n != nil {
		return n.String()
	}
	return ""
}

func memeForme(texte, modele string) bool { return formeDe(texte) == formeDe(modele) }

// somme reconnaît « nom + nom + … ± entiers » : les noms dans l'ordre et le total des entiers.
func somme(n ast.Node) (noms []string, fixe int, ok bool) {
	switch x := n.(type) {
	case *ast.IntegerNode:
		return nil, x.Value, true
	case *ast.UnaryNode:
		if i, est := x.Node.(*ast.IntegerNode); est && x.Operator == "-" {
			return nil, -i.Value, true
		}
	case *ast.IdentifierNode, *ast.MemberNode, *ast.CallNode:
		return []string{x.String()}, 0, true
	case *ast.BinaryNode:
		g, a, ok1 := somme(x.Left)
		d, b, ok2 := somme(x.Right)
		switch {
		case !ok1 || !ok2:
		case x.Operator == "+":
			return append(g, d...), a + b, true
		case x.Operator == "-" && len(d) == 0:
			return g, a - b, true
		}
	}
	return nil, 0, false
}

// constante : la valeur d'une formule qui ne lit rien.
func constante(texte string) (int, bool) {
	noms, n, ok := somme(arbre(texte))
	return n, ok && len(noms) == 0
}

func clesDe[T any](l []T, cle func(T) string) []string {
	out := make([]string, len(l))
	for i, x := range l {
		out[i] = cle(x)
	}
	slices.Sort(out)
	return out
}

func memes(cles []string, attendues ...string) bool {
	slices.Sort(attendues)
	return slices.Equal(cles, attendues)
}

// famille vérifie ce que la feuille et le combat supposent tous deux.
func (p *Pack) famille() error {
	if !memes(clesDe(p.Caracteristiques, func(c Caracteristique) string { return c.Cle }), slices.Clone(caracsCOF)...) {
		return horsFamille("caracteristiques", "%s attendues", strings.Join(caracsCOF, ", "))
	}
	if !memes(clesDe(p.Attaques, func(a Attaque) string { return a.Cle }), "contact", "distance", "magie") {
		return horsFamille("attaques", "contact, distance et magie attendues")
	}
	return nil
}

// ---------------------------------------------------------------- feuille

// FeuilleAncienne : ce que internal/fiches lit d'un pack. Les éléments de parcours doivent y être
// (les gains de PM viennent des métiers).
func (p *Pack) FeuilleAncienne() (*ancien.Feuille, error) {
	if err := p.famille(); err != nil {
		return nil, err
	}
	f := &ancien.Feuille{Emplacements: slices.Clone(p.Emplacements)}
	if len(p.Textes) > 0 {
		f.Textes = maps.Clone(p.Textes)
	}
	if len(p.Competences) > 0 {
		return nil, horsFamille("competences", "l'ancienne feuille n'en a pas")
	}
	for _, x := range []func(*ancien.Feuille) error{p.ancienCaracs, p.ancienRessources, p.ancienChamps, p.ancienDerivees,
		p.ancienDegats, p.ancienParcours, p.ancienneMontee, p.anciensRepos} {
		if err := x(f); err != nil {
			return nil, err
		}
	}
	return f, nil
}

// modificateur : celui que internal/fiches calcule.
func modificateur(v int) int {
	m := v - 10
	if m < 0 {
		return (m - 1) / 2
	}
	return m / 2
}

func (p *Pack) ancienCaracs(f *ancien.Feuille) error {
	verifiees := map[string]bool{}
	for i, c := range p.Caracteristiques {
		ou := joindre("caracteristiques", i)
		if i == 0 {
			f.ValeurMin, f.ValeurMax = c.Min, c.Max
		} else if c.Min != f.ValeurMin || c.Max != f.ValeurMax {
			return horsFamille(ou, "les six ont les mêmes bornes")
		}
		neutre := max(10, c.Min)
		if c.Max > 0 {
			neutre = min(neutre, c.Max)
		}
		if c.Defaut != 0 && c.Defaut != neutre {
			return horsFamille(ou+".defaut", "une feuille neuve part de %d", neutre)
		}
		if verifiees[c.Mod] {
			continue
		}
		m, err := formules.Compiler(c.Mod, formules.Portee{"valeur": formules.Nombre})
		if err != nil {
			return horsFamille(ou+".mod", "modificateur attendu")
		}
		for v := -200; v <= 1000; v++ {
			if n, err := m.Entier(formules.Contexte{Valeurs: map[string]any{"valeur": v}}); err != nil || n != modificateur(v) {
				return horsFamille(ou+".mod", "le modificateur de %d doit valoir %d", v, modificateur(v))
			}
		}
		verifiees[c.Mod] = true
	}
	return nil
}

func (p *Pack) ancienRessources(f *ancien.Feuille) error {
	if !memes(clesDe(p.Ressources, func(r Ressource) string { return r.Cle }), "pv", "pm", "pc", "pr") {
		return horsFamille("ressources", "pv, pm, pc et pr attendues")
	}
	for i, r := range p.Ressources {
		ou := joindre("ressources", i)
		if !r.MaxSais || (r.Cle == "pv") != (r.Role == RoleVie) {
			return horsFamille(ou, "maximum saisi, et rôle « vie » pour pv seulement")
		}
		switch {
		case r.Cle == "pc":
			f.PcMax = r.Defaut
		case r.Cle == "pr":
			f.PrMax = r.Defaut
		case r.Defaut != 0 && !(r.Cle == "pv" && r.Defaut == 1):
			return horsFamille(ou+".defaut", "une feuille neuve a 1 PV et 0 PM")
		}
		if r.Defaut < 0 {
			return horsFamille(ou+".defaut", "positif")
		}
	}
	return nil
}

func majuscules(l []string) []string {
	var out []string
	for _, s := range l {
		out = append(out, strings.ToUpper(s))
	}
	return out
}

func (p *Pack) ancienChamps(f *ancien.Feuille) error {
	genres := map[string]string{"dv": "de", "carac_magie": "carac", "rd": "nombre", "gain_pm": "nombre"}
	magie := false
	for i, c := range p.Champs {
		ou := joindre("champs", i)
		if genres[c.Cle] != c.Genre {
			return horsFamille(ou, "champ « %s » de genre « %s » inattendu", c.Cle, c.Genre)
		}
		defaut, _ := c.Defaut.(string)
		switch c.Cle {
		case "dv":
			f.DeDeVie = defaut
			if len(c.Options) > 0 {
				f.DesDeVie = slices.Clone(c.Options)
			}
		case "carac_magie":
			magie = true
			f.CaracMagie = strings.ToUpper(defaut)
			f.CaracsMagie = majuscules(c.Options)
		default:
			if c.Defaut != nil && c.Defaut != float64(0) {
				return horsFamille(ou+".defaut", "une feuille neuve part de 0")
			}
		}
	}
	if !magie {
		return horsFamille("champs", "champ « carac_magie » attendu")
	}
	return nil
}

func (p *Pack) ancienDerivees(f *ancien.Feuille) error {
	if !memes(clesDe(p.Derivees, func(d Derivee) string { return d.Cle }), slices.Collect(maps.Keys(deriveesCOF))...) {
		return horsFamille("derivees", "defense, initiative, att_contact, att_distance et att_magie attendues")
	}
	for i, d := range p.Derivees {
		ou := joindre("derivees", i)
		if d.Cle == "att_magie" {
			if !memeForme(d.Si, siMagie) {
				return horsFamille(ou+".si", "« %s » attendu", siMagie)
			}
		} else if d.Si != "" {
			return horsFamille(ou+".si", "pas de condition ici")
		}
		if d.Cle == "defense" {
			noms, fixe, ok := somme(arbre(d.Formule))
			if !ok || !slices.Equal(noms, []string{"mod.dex"}) || fixe < 0 {
				return horsFamille(ou+".formule", "« base + mod.dex » attendu")
			}
			f.DefenseBase = fixe
		} else if !memeForme(d.Formule, deriveesCOF[d.Cle]) {
			return horsFamille(ou+".formule", "« %s » attendu", deriveesCOF[d.Cle])
		}
	}
	return nil
}

func (p *Pack) ancienDegats(f *ancien.Feuille) error {
	for i, a := range p.Attaques {
		ou := joindre("attaques", i)
		bonus := map[string]string{"contact": "v.att_contact", "distance": "v.att_distance", "magie": "v.att_magie"}[a.Cle]
		if !memeForme(a.Bonus, bonus) {
			return horsFamille(ou+".bonus", "« %s » attendu", bonus)
		}
		if a.DegatsPlus == "" {
			continue
		}
		k, ok := strings.CutPrefix(formeDe(a.DegatsPlus), "mod.")
		if !ok || !slices.Contains(caracsCOF, k) {
			return horsFamille(ou+".degats_plus", "« mod.<caractéristique> » attendu")
		}
		if f.Degats == nil {
			f.Degats = map[string]string{}
		}
		f.Degats[attaquesCOF[a.Cle]] = strings.ToUpper(k)
	}
	return nil
}

// ancienParcours : rang maximum et origines des voies (les types sans champ de fiche).
func (p *Pack) ancienParcours(f *ancien.Feuille) error {
	if p.Parcours == nil {
		return nil
	}
	premier := true
	for i, t := range p.Parcours.Types {
		if t.ChampPJ != "" {
			continue
		}
		if !premier && t.RangMax != f.RangMax {
			return horsFamille(joindre("parcours.types", i)+".rang_max", "toutes les voies ont le même rang maximum")
		}
		premier, f.RangMax = false, t.RangMax
		if t.Origine {
			f.OriginesVoie = append(f.OriginesVoie, t.Cle)
		}
	}
	return nil
}

func (p *Pack) ancienneMontee(f *ancien.Feuille) error {
	x := p.Progression
	if x == nil {
		return nil
	}
	f.NiveauMax = x.NiveauMax
	if len(x.Gains) == 0 && x.Points == 0 && x.CoutRang == "" && x.RangPermis == "" && !x.Report && x.Aide == "" && len(x.Etapes) == 0 {
		return nil
	}
	m := &ancien.Montee{Points: x.Points, Report: x.Report, Aide: x.Aide}
	for _, e := range x.Etapes {
		m.Etapes = append(m.Etapes, ancien.Etape{Cle: e.Cle, Libelle: e.Nom, Aide: e.Aide, Niveaux: slices.Clone(e.Niveaux)})
	}
	vus := map[string]bool{}
	for i, g := range x.Gains {
		ou := joindre("progression.gains", i)
		if vus[g.Cible] {
			return horsFamille(ou+".cible", "un seul gain par ressource")
		}
		vus[g.Cible] = true
		switch g.Cible {
		case "ressource.pv.max":
			if g.De != "" && g.De != "champ.dv" {
				return horsFamille(ou+".de", "« champ.dv » attendu")
			}
			termes, fixe, ok := termesPv(g.Formule, "de_saisi")
			if !ok || g.Min < 0 {
				return horsFamille(ou+".formule", "somme de de_saisi, mod.con, niveau et d'un entier attendue")
			}
			m.Pv, m.PvFixe, m.PvMin = termes, fixe, g.Min
		case "ressource.pm.max":
			if !memeForme(g.Formule, "champ.gain_pm") || g.Min != 0 {
				return horsFamille(ou+".formule", "« champ.gain_pm » attendu, sans minimum")
			}
			pm, err := p.gainsPm()
			if err != nil {
				return err
			}
			m.Pm = pm
		default:
			return horsFamille(ou+".cible", "seuls les PV et les PM se gagnent")
		}
	}
	rangs := f.RangMax
	if rangs == 0 {
		rangs = rangsSans
	}
	if err := p.anciensCouts(m, rangs); err != nil {
		return err
	}
	if err := p.anciensNiveaux(m, rangs); err != nil {
		return err
	}
	f.Montee = m
	return nil
}

// termesPv traduit une somme en termes « dv », « con », « niveau » et en partie fixe.
func termesPv(formule, de string) ([]string, int, bool) {
	noms, fixe, ok := somme(arbre(formule))
	noms2 := map[string]string{de: "dv", "mod.con": "con", "niveau": "niveau"}
	var out []string
	for _, n := range noms {
		t, connu := noms2[n]
		if !connu {
			return nil, 0, false
		}
		out = append(out, t)
	}
	return out, fixe, ok
}

// gainsPm : les métiers qui donnent des PM par niveau, réunis par gain.
func (p *Pack) gainsPm() ([]ancien.GainPm, error) {
	metiers := map[string]bool{}
	if p.Parcours != nil {
		for _, t := range p.Parcours.Types {
			metiers[t.Cle] = t.ChampPJ == "metier"
		}
	}
	var out []ancien.GainPm
	for i, e := range p.Elements() {
		v, ok := e.Champs["gain_pm"]
		if !ok {
			continue
		}
		ou := joindre("parcours.elements", i) + ".champs.gain_pm"
		n, ok := v.(float64)
		if !ok || n < 0 || n > 99 || n != float64(int(n)) || !metiers[e.Type] {
			return nil, horsFamille(ou, "un gain de 0 à 99, sur un métier")
		}
		if n == 0 {
			continue
		}
		j := slices.IndexFunc(out, func(g ancien.GainPm) bool { return g.Gain == int(n) })
		if j < 0 {
			j, out = len(out), append(out, ancien.GainPm{Gain: int(n)})
		}
		out[j].Profils = append(out[j].Profils, e.Nom)
	}
	return out, nil
}

// originesLues : les textes auxquels la formule compare « origine » ; faux si elle la lit
// autrement.
func originesLues(n ast.Node) ([]string, bool) {
	l := &lecteurOrigine{}
	ast.Walk(&n, l)
	slices.Sort(l.textes)
	return slices.Compact(l.textes), l.lues == l.comparees
}

type lecteurOrigine struct {
	textes          []string
	lues, comparees int
}

func (l *lecteurOrigine) Visit(n *ast.Node) {
	switch x := (*n).(type) {
	case *ast.IdentifierNode:
		if x.Value == "origine" {
			l.lues++
		}
	case *ast.BinaryNode:
		if x.Operator != "==" && x.Operator != "!=" {
			return
		}
		for _, c := range [][2]ast.Node{{x.Left, x.Right}, {x.Right, x.Left}} {
			id, ok1 := c[0].(*ast.IdentifierNode)
			s, ok2 := c[1].(*ast.StringNode)
			if ok1 && ok2 && id.Value == "origine" {
				l.comparees++
				l.textes = append(l.textes, s.Value)
			}
		}
	}
}

// anciensCouts évalue cout_rang pour chaque rang et chaque origine.
func (p *Pack) anciensCouts(m *ancien.Montee, rangs int) error {
	const ou = "progression.cout_rang"
	texte := p.Progression.CoutRang
	if texte == "" {
		return nil
	}
	f, err := formules.Compiler(texte, formules.Portee{"rang": formules.Nombre, "origine": formules.Texte})
	if err != nil {
		return horsFamille(ou, "formule de « rang » et « origine » seulement (%v)", err)
	}
	origines, ok := originesLues(arbre(texte))
	if !ok {
		return horsFamille(ou, "« origine » ne se lit que comparée à un texte")
	}
	couts := func(origine string) ([]int, error) {
		l := make([]int, rangs)
		for r := range l {
			n, err := f.Entier(formules.Contexte{Valeurs: map[string]any{"rang": r + 1, "origine": origine}})
			if err != nil || n < 1 || n > 99 {
				return nil, horsFamille(ou, "un coût de 1 à 99 à chaque rang")
			}
			l[r] = n
		}
		// La liste ancienne répète son dernier coût.
		for len(l) > 1 && l[len(l)-1] == l[len(l)-2] {
			l = l[:len(l)-1]
		}
		return l, nil
	}
	defaut, err := couts("") // aucune origine ne s'écrit ainsi
	if err != nil {
		return err
	}
	if !slices.Equal(defaut, []int{1}) {
		m.Couts = defaut
	}
	for _, o := range origines {
		if o == "" {
			return horsFamille(ou, "origine vide")
		}
		l, err := couts(o)
		if err != nil {
			return err
		}
		if !slices.Equal(l, defaut) {
			if m.CoutsOrigine == nil {
				m.CoutsOrigine = map[string][]int{}
			}
			m.CoutsOrigine[o] = l
		}
	}
	return nil
}

// anciensNiveaux : rang_permis de la forme « niveau >= seuil(rang) ».
func (p *Pack) anciensNiveaux(m *ancien.Montee, rangs int) error {
	const ou = "progression.rang_permis"
	texte := p.Progression.RangPermis
	if texte == "" {
		return nil
	}
	var seuil ast.Node
	if x, ok := arbre(texte).(*ast.BinaryNode); ok {
		switch {
		case x.Operator == ">=" && x.Left.String() == "niveau":
			seuil = x.Right
		case x.Operator == "<=" && x.Right.String() == "niveau":
			seuil = x.Left
		}
	}
	var f *formules.Formule
	if seuil != nil {
		f, _ = formules.Compiler(seuil.String(), formules.Portee{"rang": formules.Nombre})
	}
	if f == nil {
		return horsFamille(ou, "« niveau >= seuil » attendu, le seuil ne lisant que « rang »")
	}
	l := make([]int, rangs)
	for r := range l {
		n, err := f.Decimal(formules.Contexte{Valeurs: map[string]any{"rang": r + 1}})
		if err != nil || n != float64(int(n)) {
			return horsFamille(ou, "un niveau entier à chaque rang")
		}
		l[r] = max(0, int(n))
	}
	for len(l) > 0 && l[len(l)-1] == 0 {
		l = l[:len(l)-1]
	}
	if len(l) > 0 {
		m.NiveauMin = l
	}
	return nil
}

func (p *Pack) anciensRepos(f *ancien.Feuille) error {
	if len(p.Repos) > 12 {
		return horsFamille("repos", "douze au plus")
	}
	for i, r := range p.Repos {
		ou := joindre("repos", i)
		x := ancien.Repos{Cle: r.Cle, Libelle: r.Nom, Aide: r.Aide, NouveauJour: r.NouveauJour}
		if r.De != "" && r.De != "champ.dv" {
			return horsFamille(ou+".de", "« champ.dv » attendu")
		}
		for k, t := range r.Cout {
			n, ok := constante(t)
			if k != "pr" || !ok || n < 0 {
				return horsFamille(joindre(ou+".cout", k), "un nombre fixe de points de récupération")
			}
			x.CoutPr = n
		}
		for _, k := range slices.Sorted(maps.Keys(r.Rend)) {
			t, c := r.Rend[k], joindre(ou+".rend", k)
			switch {
			case k == "pr":
				n, ok := constante(t)
				if !ok || n < 0 {
					return horsFamille(c, "un nombre fixe")
				}
				x.GainPr = n
			case k == "pm" && memeForme(t, "ressource.pm.max"):
				x.PmMax = true
			case k == "pv" && memeForme(t, "ressource.pv.max"):
				x.PvMax = true
			case k == "pv":
				termes, fixe, ok := termesPv(t, "de_lance")
				if !ok || fixe != 0 {
					return horsFamille(c, "somme de de_lance, mod.con et niveau attendue")
				}
				x.Pv = termes
			default:
				return horsFamille(c, "« ressource.%s.max » attendu", k)
			}
		}
		f.Repos = append(f.Repos, x)
	}
	return nil
}

// ---------------------------------------------------------------- combat

// CombatAncien : ce que internal/combat lit d'un pack ; nil sans section « combat ».
func (p *Pack) CombatAncien() (*ancien.Combat, error) {
	c := p.Combat
	if c == nil {
		return nil, nil
	}
	if err := p.famille(); err != nil {
		return nil, err
	}
	if c.Initiative != "" && !memeForme(c.Initiative, "v.initiative") {
		return nil, horsFamille("combat.initiative", "« v.initiative » attendu")
	}
	if len(c.Egalite) > 0 && !(len(c.Egalite) == 2 && c.Egalite[0] == "camp" && memeForme(c.Egalite[1], "carac.sag")) {
		return nil, horsFamille("combat.egalite", "[« camp », « carac.sag »] attendu")
	}
	if c.Reduction != "" && !memeForme(c.Reduction, "max(0, degats - cible.champ.rd)") {
		return nil, horsFamille("combat.reduction", "« max(0, degats - cible.champ.rd) » attendu")
	}
	out := &ancien.Combat{}
	if len(c.Budget) > 0 {
		attendu := [][]string{{"limitee"}, {"mouvement", "attaque"}, {"mouvement", "mouvement"}}
		if !slices.EqualFunc(c.Budget, attendu, slices.Equal) {
			return nil, horsFamille("combat.budget", "%v attendu", attendu)
		}
		out.BudgetActions = true
	}
	jet, err := p.jetAncien(out)
	if err != nil {
		return nil, err
	}
	if len(c.Etats) > 60 {
		return nil, horsFamille("combat.etats", "soixante au plus")
	}
	noms := map[string]bool{}
	for i := range c.Etats {
		e, err := etatAncien(joindre("combat.etats", i), &c.Etats[i], jet)
		if err != nil {
			return nil, err
		}
		if noms[strings.ToLower(e.Nom)] || len([]rune(e.Nom)) > 40 {
			return nil, horsFamille(joindre("combat.etats", i)+".nom", "nom de 40 caractères au plus, sans doublon")
		}
		noms[strings.ToLower(e.Nom)] = true
		out.Etats = append(out.Etats, e)
	}
	return out, nil
}

// jetAncien lit dé, échec naturel, critique et chance du jet des trois attaques, et rend sa clé.
func (p *Pack) jetAncien(out *ancien.Combat) (string, error) {
	cle := p.Attaques[0].Jet
	for _, a := range p.Attaques {
		if a.Jet != cle {
			return "", horsFamille("attaques", "les trois attaques ont le même jet")
		}
	}
	i := slices.IndexFunc(p.Jets, func(j Jet) bool { return j.Cle == cle })
	if i < 0 {
		return "", horsFamille("attaques.0.jet", "jet d'attaque attendu")
	}
	j, ou := p.Jets[i], joindre("jets", i)
	de := j.Des
	if len(de) != 1 || de[0].Nombre != "1" || de[0].Relance != nil || de[0].Explose != nil || de[0].Garder != nil || de[0].Dizaines != nil ||
		j.Garder != nil || j.Marge != "" || j.Opposition != nil || len(j.Variantes) > 0 || (j.Vaut != "" && !memeForme(j.Vaut, "de")) ||
		(j.Sens != "" && j.Sens != "au_moins") || (j.Saisie != "" && j.Saisie != "garde") {
		return "", horsFamille(ou, "un seul dé, sans relance, explosion, réserve, variante ni opposition")
	}
	faces, ok := constante(de[0].Faces)
	if !ok || faces < 2 || faces > 1000 {
		return "", horsFamille(ou+".des.0.faces", "un nombre de faces fixe")
	}
	out.De = faces
	if !memeForme(j.Seuil, "defense") || !(memeForme(j.Modificateur, "bonus") || memeForme(j.Modificateur, "bonus + divers")) {
		return "", horsFamille(ou, "« bonus + divers » contre « defense » attendu")
	}

	// Les paliers, dans cet ordre : échec naturel, critique (facultatifs), réussite, échec.
	l := j.Paliers
	if len(l) > 0 && !l[0].Reussite && l[0].Degats == nil {
		if x, est := arbre(l[0].Si).(*ast.BinaryNode); est && x.Operator == "==" && x.Left.String() == "nat" {
			n, entier := x.Right.(*ast.IntegerNode)
			if !entier || n.Value < 1 {
				return "", horsFamille(ou+".paliers.0.si", "« nat == <entier> » attendu")
			}
			out.EchecNaturel, l = n.Value, l[1:]
		}
	}
	if len(l) == 3 {
		c := l[0]
		modele := "faces == " + strconv.Itoa(faces) + " && nat >= crit"
		if !memeForme(c.Si, modele) || !c.Reussite || c.Degats == nil || c.Degats.Sur != "total" || c.Degats.Facteur < 1 || c.Degats.Facteur > 10 {
			return "", horsFamille(ou+".paliers", "critique : « %s », dégâts totaux multipliés", modele)
		}
		out.CritiqueDm, l = c.Degats.Facteur, l[1:]
	}
	if len(l) != 2 || !memeForme(l[0].Si, "reussi") || !l[0].Reussite || l[0].Degats != nil ||
		!memeForme(l[1].Si, "true") || l[1].Reussite || l[1].Degats != nil {
		return "", horsFamille(ou+".paliers", "échec naturel, critique, réussite (« reussi ») puis échec (« true »)")
	}

	switch d := j.Depenses; {
	case len(d) == 0:
	case len(d) == 1 && d[0].Genre == "ajouter" && d[0].Ressource == "pc" && d[0].Si == "" && (d[0].Cout == "" || memeForme(d[0].Cout, "1")):
		n, ok := constante(d[0].Valeur)
		if !ok || n < 1 {
			return "", horsFamille(ou+".depenses.0.valeur", "un bonus fixe")
		}
		out.Chance = n
	default:
		return "", horsFamille(ou+".depenses", "au plus un point de chance (pc) qui ajoute au jet")
	}
	return cle, nil
}

func etatAncien(ou string, e *Etat, jet string) (ancien.EtatCombat, error) {
	x := ancien.EtatCombat{Nom: e.Nom, Description: e.Description, Bloque: e.Bloque, CritiqueAuto: e.CritiqueAuto,
		UneAction: e.UneAction, Fin: e.Fin}
	switch e.Action {
	case "attaque":
		x.Action = "A"
	case "limitee":
		x.Action = "L"
	}
	total := map[string]int{}
	for i, b := range e.Bonus {
		n, ok := constante(b.Valeur)
		cle, v := strings.CutPrefix(b.Cible, "v.")
		if _, connue := deriveesCOF[cle]; !ok || !v || !connue {
			return x, horsFamille(joindre(ou+".bonus", i), "un nombre fixe sur une valeur dérivée")
		}
		total[cle] += n
	}
	for k, j := range e.Jets {
		c := joindre(ou+".jets", k)
		if k != jet || j.Variante != "" {
			return x, horsFamille(c, "seul le jet d'attaque change, sans variante")
		}
		x.De = j.FacesMax
		if j.Modificateur != "" {
			n, ok := constante(j.Modificateur)
			if !ok {
				return x, horsFamille(c+".modificateur", "un nombre fixe")
			}
			for _, a := range []string{"att_contact", "att_distance", "att_magie"} {
				total[a] += n
			}
		}
	}
	x.Def, x.Init = total["defense"], total["initiative"]
	x.Att = total["att_contact"]
	if total["att_magie"] != x.Att {
		return x, horsFamille(ou+".bonus", "contact et magie changent ensemble")
	}
	if d := total["att_distance"]; d != x.Att {
		if d == 0 { // l'ancien « att_distance » nul veut dire « comme att »
			return x, horsFamille(ou+".bonus", "à distance, l'état ne peut pas annuler le modificateur des autres attaques")
		}
		x.AttDistance = d
	}
	return x, nil
}
