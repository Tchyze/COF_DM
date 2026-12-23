package pack

// PASSERELLE PROVISOIRE. Le combat ne passe aux tables qu'au lot 3 de l'ADR 0001 ; d'ici là, il lit
// les structures de internal/pack/ancien, déduites ici du pack. Elle disparaît au lot 3, avec le
// paquet ancien.
//
// Elle ne vaut que pour un pack de la famille COF : caractéristiques for, dex, con, int, sag, cha ;
// ressources pv, pm, pc ; champ rd, facultatif ; valeurs dérivées defense, initiative, att_contact, att_distance,
// att_magie ; attaques contact, distance, magie. Un autre pack a sa feuille, mais pas de combat
// (Traduction.CombatRefuse).
//
// Une formule n'est acceptée que si l'ancien code sait la calculer à l'identique : elle est reconnue
// à sa forme (arbre syntaxique). Tout le reste est une erreur, jamais un chiffre approché.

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
	deriveesCOF = []string{"defense", "initiative", "att_contact", "att_distance", "att_magie"}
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

// famille vérifie que la feuille d'un PJ a tout ce que le combat en lit.
func (p *Pack) famille() error {
	if !memes(clesDe(p.Caracteristiques, func(c Caracteristique) string { return c.Cle }), slices.Clone(caracsCOF)...) {
		return horsFamille("caracteristiques", "%s attendues", strings.Join(caracsCOF, ", "))
	}
	if !memes(clesDe(p.Attaques, func(a Attaque) string { return a.Cle }), "contact", "distance", "magie") {
		return horsFamille("attaques", "contact, distance et magie attendues")
	}
	for i, d := range deriveesCOF {
		if !slices.ContainsFunc(p.Derivees, func(x Derivee) bool { return x.Cle == d }) {
			return horsFamille("derivees", "« %s » attendue", deriveesCOF[i])
		}
	}
	for _, r := range []string{"pv", "pm", "pc"} {
		if !slices.ContainsFunc(p.Ressources, func(x Ressource) bool { return x.Cle == r && (r == "pv") == (x.Role == RoleVie) }) {
			return horsFamille("ressources", "pv (de rôle « vie »), pm et pc attendues")
		}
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
	for _, x := range p.Caracteristiques {
		out.Caracs = append(out.Caracs, ancien.CaracCombat{Cle: x.Cle, Nom: x.Court()})
	}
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
		copie := c.Etats[i]
		if t := c.Test; t != nil && t.Jet != jet { // l'ancien code applique aux tests ce que l'état fait à l'attaque
			copie.Jets = maps.Clone(copie.Jets)
			delete(copie.Jets, t.Jet)
		}
		e, err := etatAncien(joindre("combat.etats", i), &copie, jet)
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
		if !ok || !v || !slices.Contains(deriveesCOF, cle) {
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
