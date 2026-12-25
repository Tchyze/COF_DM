// Package formules compile et évalue les formules d'un pack système, dans un
// sous-langage restreint d'expr-lang/expr.
//
// expr ne sert qu'à l'analyse : l'arbre est ensuite vérifié (liste blanche des
// nœuds, des opérateurs et des noms, typage) puis traduit en fermetures Go. Ni
// l'optimiseur ni la machine virtuelle d'expr ne sont utilisés. Sans boucle, une
// formule s'évalue en un temps proportionnel à sa taille ; tout le calcul se
// fait en float64, sans débordement silencieux d'entiers.
//
// Une Formule compilée est immuable et sert à plusieurs goroutines à la fois.
package formules

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/expr-lang/expr/ast"
	"github.com/expr-lang/expr/builtin"
	"github.com/expr-lang/expr/conf"
	"github.com/expr-lang/expr/file"
	"github.com/expr-lang/expr/parser"
)

// Plafonds d'une formule et de ses résultats.
const (
	LongueurMax    = 300       // caractères
	NoeudsMax      = 100       // nœuds de l'arbre
	ImbricationMax = 20        // parenthèses ouvertes à la fois
	ResultatMax    = 1_000_000 // en valeur absolue
)

// Écart sous lequel un nombre est tenu pour entier avant un arrondi : sans lui,
// 0.29 * 100 s'arrondirait à 28.
const tolerance = 1e-9

// Type est le type d'un nom ou du résultat d'une formule.
type Type uint8

// Types permis.
const (
	Nombre Type = iota + 1
	Texte
	Booleen
)

func (t Type) String() string {
	switch t {
	case Nombre:
		return "nombre"
	case Texte:
		return "texte"
	case Booleen:
		return "booléen"
	}
	return "type inconnu"
}

// Portee déclare les noms permis dans une formule, avec leur type. Un nom est
// simple (« niveau ») ou groupé, ses parties séparées par des points
// (« carac.x », « ressource.x.max », « cible.champ.x »).
type Portee map[string]Type

// Contexte fournit à une évaluation les valeurs des noms et les fonctions qui
// dépendent de la situation. Il n'est que lu.
type Contexte struct {
	// Valeurs associe à chaque nom un int, un float64, un string ou un bool,
	// selon le type déclaré dans la portée.
	Valeurs map[string]any
	// ModDe rend le modificateur de la caractéristique désignée (mod_de).
	ModDe func(cle string) (int, error)
	// Combien rend le nombre de dés gardés montrant n (combien).
	Combien func(n int) int
}

// Formule est une formule compilée.
type Formule struct {
	texte  string
	type_  Type
	noms   []string
	modDe  bool
	calcul noeud
	portee Portee
}

// Texte rend le texte d'origine.
func (f *Formule) Texte() string { return f.texte }

// Type rend le type du résultat : Nombre ou Booleen.
func (f *Formule) Type() Type { return f.type_ }

// Noms rend les noms utilisés, triés et sans doublon.
func (f *Formule) Noms() []string { return slices.Clone(f.noms) }

// AppelleModDe dit si la formule appelle mod_de : elle dépend alors d'un
// modificateur connu seulement à l'évaluation.
func (f *Formule) AppelleModDe() bool { return f.modDe }

type valeur struct {
	n float64
	s string
	b bool
}

type noeud func(*Contexte) (valeur, error)

// NomInconnu : une formule lit un nom que sa portée n'a pas.
type NomInconnu string

func (n NomInconnu) Error() string { return "nom inconnu « " + string(n) + " »" }

// Compiler vérifie et compile une formule. L'erreur, en français, ne cite pas
// l'emplacement dans le pack : à l'appelant de le faire.
func Compiler(texte string, portee Portee) (f *Formule, err error) {
	defer func() {
		if r := recover(); r != nil {
			f, err = nil, fmt.Errorf("formule illisible : %v", r)
		}
	}()
	if err := examiner(texte); err != nil {
		return nil, err
	}
	arbre, err := analyser(texte)
	if err != nil {
		return nil, err
	}
	c := compilateur{portee: portee, vus: map[ast.Node]bool{}, noms: map[string]bool{}}
	calcul, t, err := c.compiler(arbre)
	if err != nil {
		return nil, err
	}
	if t == Texte {
		return nil, errors.New("une formule donne un nombre ou un booléen, pas un texte")
	}
	noms := make([]string, 0, len(c.noms))
	for nom := range c.noms {
		noms = append(noms, nom)
	}
	slices.Sort(noms)
	return &Formule{texte: texte, type_: t, noms: noms, modDe: c.modDe, calcul: calcul, portee: portee}, nil
}

// examiner écarte, avant toute analyse, ce que l'arbre ne montrerait pas ou ce
// qui ferait descendre l'analyseur trop profond : longueur, imbrication (les
// parenthèses ne créent pas de nœud), commentaires (« a // b » vaudrait « a »
// en silence), crochets et accolades.
func examiner(texte string) error {
	if len(texte) > LongueurMax*utf8.UTFMax || utf8.RuneCountInString(texte) > LongueurMax {
		return fmt.Errorf("formule trop longue (%d caractères au plus)", LongueurMax)
	}
	if !utf8.ValidString(texte) {
		return errors.New("formule illisible : texte mal encodé")
	}
	if strings.TrimSpace(texte) == "" {
		return errors.New("formule vide")
	}
	var guillemet byte
	profondeur := 0
	for i := 0; i < len(texte); i++ {
		o := texte[i]
		if guillemet != 0 {
			switch o {
			case '\\':
				i++
			case guillemet:
				guillemet = 0
			}
			continue
		}
		var suivant byte
		if i+1 < len(texte) {
			suivant = texte[i+1]
		}
		switch {
		case o == '\'' || o == '"':
			guillemet = o
		case o == '(':
			profondeur++
			if profondeur > ImbricationMax {
				return fmt.Errorf("trop de parenthèses imbriquées (%d au plus)", ImbricationMax)
			}
		case o == ')':
			profondeur--
		case o == '/' && (suivant == '/' || suivant == '*'):
			return errors.New("commentaires non permis (pour la division entière : div)")
		case o == '|':
			// « a | f() » donne le même arbre que « f(a) » : à écarter ici.
			if suivant != '|' {
				return errors.New("« | » non permis")
			}
			i++
		case o == ':' && suivant == ':':
			return errors.New("« :: » non permis")
		case strings.IndexByte("[]{}`#", o) >= 0:
			return fmt.Errorf("« %c » non permis", o)
		}
	}
	return nil
}

// analyser rend l'arbre d'expr, toutes ses fonctions intégrées désactivées.
func analyser(texte string) (ast.Node, error) {
	reglage := conf.CreateNew()
	reglage.MaxNodes = NoeudsMax
	for _, fonction := range builtin.Builtins {
		reglage.Disabled[fonction.Name] = true
	}
	arbre, err := parser.ParseWithConfig(texte, reglage)
	if err == nil {
		return arbre.Node, nil
	}
	var e *file.Error
	if !errors.As(err, &e) {
		return nil, errors.New("syntaxe invalide")
	}
	switch {
	case strings.Contains(e.Message, "maximum allowed nodes"):
		return nil, fmt.Errorf("formule trop complexe (%d nœuds au plus)", NoeudsMax)
	case strings.HasPrefix(e.Message, "unknown name "):
		return nil, NomInconnu(strings.TrimPrefix(e.Message, "unknown name "))
	}
	return nil, fmt.Errorf("syntaxe invalide (colonne %d)", e.Column+1)
}

type compilateur struct {
	portee Portee
	vus    map[ast.Node]bool
	noms   map[string]bool
	modDe  bool
}

var errForme = errors.New("construction non permise")

// compiler traduit un nœud de la liste blanche ; tout autre est refusé.
func (c *compilateur) compiler(n ast.Node) (noeud, Type, error) {
	if n == nil {
		return nil, 0, errForme
	}
	// « a ?: b » et « a < b < c » font partager un sous-arbre à deux parents :
	// imbriqués, ils coûteraient un temps exponentiel.
	if c.vus[n] {
		return nil, 0, errors.New("comparaisons enchaînées et « ?: » non permis")
	}
	c.vus[n] = true

	switch n := n.(type) {
	case *ast.IntegerNode:
		return constante(valeur{n: float64(n.Value)}), Nombre, nil
	case *ast.FloatNode:
		if !fini(n.Value) {
			return nil, 0, errNonFini
		}
		return constante(valeur{n: n.Value}), Nombre, nil
	case *ast.BoolNode:
		return constante(valeur{b: n.Value}), Booleen, nil
	case *ast.StringNode:
		return constante(valeur{s: n.Value}), Texte, nil
	case *ast.IdentifierNode:
		return c.nom(n.Value)
	case *ast.MemberNode:
		chemin, ok := cheminDe(n)
		if !ok {
			return nil, 0, errForme
		}
		return c.nom(chemin)
	case *ast.UnaryNode:
		return c.unaire(n)
	case *ast.BinaryNode:
		return c.binaire(n)
	case *ast.ConditionalNode:
		return c.condition(n)
	case *ast.CallNode:
		return c.appel(n)
	}
	return nil, 0, errForme
}

func constante(v valeur) noeud {
	return func(*Contexte) (valeur, error) { return v, nil }
}

// cheminDe rend le nom groupé d'un accès à un champ (« a.b.c »).
func cheminDe(n ast.Node) (string, bool) {
	switch n := n.(type) {
	case *ast.IdentifierNode:
		return n.Value, true
	case *ast.MemberNode:
		champ, ok := n.Property.(*ast.StringNode)
		if !ok || n.Optional || n.Method {
			return "", false
		}
		base, ok := cheminDe(n.Node)
		return base + "." + champ.Value, ok
	}
	return "", false
}

// Inconnue : dans Contexte.Valeurs, une valeur que personne n'a donnée. La formule qui la lit échoue avec
// ce texte, au lieu de compter 0.
type Inconnue string

func (i Inconnue) Error() string { return string(i) }

// MarshalJSON la distingue d'un texte dans ce qui se range.
func (i Inconnue) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]string{"inconnue": string(i)})
}

func (c *compilateur) nom(nom string) (noeud, Type, error) {
	t, ok := c.portee[nom]
	if !ok {
		return nil, 0, NomInconnu(nom)
	}
	if t != Nombre && t != Texte && t != Booleen {
		return nil, 0, fmt.Errorf("« %s » : type inconnu dans la portée", nom)
	}
	c.noms[nom] = true
	return func(ctx *Contexte) (valeur, error) {
		brute, ok := ctx.Valeurs[nom]
		if !ok {
			return valeur{}, fmt.Errorf("« %s » n'a pas de valeur", nom)
		}
		switch v := brute.(type) {
		case Inconnue:
			return valeur{}, v
		case int:
			if t == Nombre {
				return valeur{n: float64(v)}, nil
			}
		case float64:
			if t == Nombre {
				if !fini(v) {
					return valeur{}, errNonFini
				}
				return valeur{n: v}, nil
			}
		case string:
			if t == Texte {
				return valeur{s: v}, nil
			}
		case bool:
			if t == Booleen {
				return valeur{b: v}, nil
			}
		}
		return valeur{}, fmt.Errorf("« %s » : la valeur n'est pas un %s", nom, t)
	}, t, nil
}

// operande compile un nœud et exige son type.
func (c *compilateur) operande(n ast.Node, attendu Type, ou string) (noeud, error) {
	f, t, err := c.compiler(n)
	if err != nil {
		return nil, err
	}
	if t != attendu {
		return nil, fmt.Errorf("%s attend un %s, pas un %s", ou, attendu, t)
	}
	return f, nil
}

func (c *compilateur) unaire(n *ast.UnaryNode) (noeud, Type, error) {
	var t Type
	switch n.Operator {
	case "!":
		t = Booleen
	case "-", "+":
		t = Nombre
	default:
		return nil, 0, fmt.Errorf("opérateur « %s » non permis", n.Operator)
	}
	f, err := c.operande(n.Node, t, "« "+n.Operator+" »")
	if err != nil {
		return nil, 0, err
	}
	if n.Operator == "+" {
		return f, t, nil
	}
	oppose := n.Operator == "-"
	return func(ctx *Contexte) (valeur, error) {
		v, err := f(ctx)
		if oppose {
			v.n = -v.n
		} else {
			v.b = !v.b
		}
		return v, err
	}, t, nil
}

func (c *compilateur) binaire(n *ast.BinaryNode) (noeud, Type, error) {
	op := n.Operator
	var entree, sortie Type
	switch op {
	case "+", "-", "*", "/":
		entree, sortie = Nombre, Nombre
	case "<", "<=", ">", ">=":
		entree, sortie = Nombre, Booleen
	case "&&", "||":
		entree, sortie = Booleen, Booleen
	case "==", "!=":
		sortie = Booleen // entrée : le type du membre de gauche
	default:
		return nil, 0, fmt.Errorf("opérateur « %s » non permis", op)
	}
	var g noeud
	var err error
	if entree == 0 {
		g, entree, err = c.compiler(n.Left)
	} else {
		g, err = c.operande(n.Left, entree, "« "+op+" »")
	}
	if err != nil {
		return nil, 0, err
	}
	d, err := c.operande(n.Right, entree, "« "+op+" »")
	if err != nil {
		return nil, 0, err
	}

	if op == "&&" || op == "||" {
		court := op == "||" // valeur de gauche qui dispense de la droite
		return func(ctx *Contexte) (valeur, error) {
			v, err := g(ctx)
			if err != nil || v.b == court {
				return v, err
			}
			return d(ctx)
		}, sortie, nil
	}

	var calcul func(a, b valeur) (valeur, error)
	switch op {
	case "+":
		calcul = func(a, b valeur) (valeur, error) { return nombre(a.n + b.n) }
	case "-":
		calcul = func(a, b valeur) (valeur, error) { return nombre(a.n - b.n) }
	case "*":
		calcul = func(a, b valeur) (valeur, error) { return nombre(a.n * b.n) }
	case "/":
		calcul = func(a, b valeur) (valeur, error) { return quotient(a.n, b.n) }
	case "<":
		calcul = func(a, b valeur) (valeur, error) { return valeur{b: a.n < b.n}, nil }
	case "<=":
		calcul = func(a, b valeur) (valeur, error) { return valeur{b: a.n <= b.n}, nil }
	case ">":
		calcul = func(a, b valeur) (valeur, error) { return valeur{b: a.n > b.n}, nil }
	case ">=":
		calcul = func(a, b valeur) (valeur, error) { return valeur{b: a.n >= b.n}, nil }
	case "==":
		calcul = func(a, b valeur) (valeur, error) { return valeur{b: a == b}, nil }
	case "!=":
		calcul = func(a, b valeur) (valeur, error) { return valeur{b: a != b}, nil }
	}
	return func(ctx *Contexte) (valeur, error) {
		a, err := g(ctx)
		if err != nil {
			return a, err
		}
		b, err := d(ctx)
		if err != nil {
			return b, err
		}
		return calcul(a, b)
	}, sortie, nil
}

func (c *compilateur) condition(n *ast.ConditionalNode) (noeud, Type, error) {
	if !n.Ternary {
		return nil, 0, errors.New("« if » non permis : écrire « condition ? a : b »")
	}
	si, err := c.operande(n.Cond, Booleen, "la condition")
	if err != nil {
		return nil, 0, err
	}
	alors, t, err := c.compiler(n.Exp1)
	if err != nil {
		return nil, 0, err
	}
	sinon, err := c.operande(n.Exp2, t, "la seconde branche")
	if err != nil {
		return nil, 0, err
	}
	return func(ctx *Contexte) (valeur, error) {
		v, err := si(ctx)
		if err != nil {
			return v, err
		}
		if v.b {
			return alors(ctx)
		}
		return sinon(ctx)
	}, t, nil
}

// Fonctions permises : type des arguments et leur nombre (max 0 : sans limite).
var fonctions = map[string]struct {
	arg      Type
	min, max int
}{
	"min":     {Nombre, 2, 0},
	"max":     {Nombre, 2, 0},
	"abs":     {Nombre, 1, 1},
	"div":     {Nombre, 2, 2},
	"ceil":    {Nombre, 1, 1},
	"mod_de":  {Texte, 1, 1},
	"combien": {Nombre, 1, 1},
}

func (c *compilateur) appel(n *ast.CallNode) (noeud, Type, error) {
	appele, ok := n.Callee.(*ast.IdentifierNode)
	if !ok {
		return nil, 0, errForme
	}
	nom := appele.Value
	forme, ok := fonctions[nom]
	if !ok {
		return nil, 0, fmt.Errorf("fonction inconnue « %s »", nom)
	}
	if len(n.Arguments) < forme.min || (forme.max > 0 && len(n.Arguments) > forme.max) {
		return nil, 0, fmt.Errorf("« %s » : nombre d'arguments incorrect", nom)
	}
	args := make([]noeud, len(n.Arguments))
	for i, a := range n.Arguments {
		f, err := c.operande(a, forme.arg, "« "+nom+" »")
		if err != nil {
			return nil, 0, err
		}
		args[i] = f
	}

	switch nom {
	case "min", "max":
		choisir := math.Min
		if nom == "max" {
			choisir = math.Max
		}
		return func(ctx *Contexte) (valeur, error) {
			r, err := args[0](ctx)
			if err != nil {
				return r, err
			}
			for _, a := range args[1:] {
				v, err := a(ctx)
				if err != nil {
					return v, err
				}
				r.n = choisir(r.n, v.n)
			}
			return r, nil
		}, Nombre, nil
	case "div":
		return func(ctx *Contexte) (valeur, error) {
			a, err := args[0](ctx)
			if err != nil {
				return a, err
			}
			b, err := args[1](ctx)
			if err != nil {
				return b, err
			}
			q, err := quotient(a.n, b.n)
			q.n = plancher(q.n)
			return q, err
		}, Nombre, nil
	}

	var calcul func(*Contexte, valeur) (valeur, error)
	switch nom {
	case "abs":
		calcul = func(_ *Contexte, v valeur) (valeur, error) { return valeur{n: math.Abs(v.n)}, nil }
	case "ceil":
		calcul = func(_ *Contexte, v valeur) (valeur, error) { return valeur{n: -plancher(-v.n)}, nil }
	case "mod_de":
		c.modDe = true
		calcul = func(ctx *Contexte, v valeur) (valeur, error) {
			if ctx.ModDe == nil {
				return valeur{}, errors.New("mod_de n'est pas disponible ici")
			}
			m, err := ctx.ModDe(v.s)
			return valeur{n: float64(m)}, err
		}
	case "combien":
		calcul = func(ctx *Contexte, v valeur) (valeur, error) {
			if ctx.Combien == nil {
				return valeur{}, errors.New("combien n'est disponible que dans un jet")
			}
			if v.n != math.Trunc(v.n) || math.Abs(v.n) > ResultatMax {
				return valeur{}, errors.New("combien attend un entier")
			}
			return valeur{n: float64(ctx.Combien(int(v.n)))}, nil
		}
	}
	return func(ctx *Contexte) (valeur, error) {
		v, err := args[0](ctx)
		if err != nil {
			return v, err
		}
		return calcul(ctx, v)
	}, Nombre, nil
}

var (
	errNonFini = errors.New("résultat non fini")
	errZero    = errors.New("division par zéro")
)

func fini(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }

// nombre refuse dès le calcul intermédiaire : 1 / (x * x) ne doit pas rendre 0
// quand x * x déborde.
func nombre(x float64) (valeur, error) {
	if !fini(x) {
		return valeur{}, errNonFini
	}
	return valeur{n: x}, nil
}

func quotient(a, b float64) (valeur, error) {
	if b == 0 {
		return valeur{}, errZero
	}
	return nombre(a / b)
}

func plancher(x float64) float64 {
	if r := math.Round(x); math.Abs(x-r) < tolerance {
		return r
	}
	return math.Floor(x)
}

func (f *Formule) evaluer(ctx Contexte, attendu Type) (v valeur, err error) {
	if f == nil || f.calcul == nil {
		return v, errors.New("formule absente")
	}
	if f.type_ != attendu {
		return v, fmt.Errorf("la formule donne un %s, pas un %s", f.type_, attendu)
	}
	// ModDe et Combien viennent de l'appelant : leur panique s'arrête ici.
	defer func() {
		if r := recover(); r != nil {
			v, err = valeur{}, fmt.Errorf("évaluation impossible : %v", r)
		}
	}()
	return f.calcul(&ctx)
}

// Decimal évalue une formule numérique sans l'arrondir.
func (f *Formule) Decimal(ctx Contexte) (float64, error) {
	v, err := f.evaluer(ctx, Nombre)
	if err != nil {
		return 0, err
	}
	if !fini(v.n) {
		return 0, errNonFini
	}
	if math.Abs(v.n) > ResultatMax {
		return 0, fmt.Errorf("résultat hors de ±%d", ResultatMax)
	}
	return v.n, nil
}

// Entier évalue une formule numérique, arrondie vers le bas.
func (f *Formule) Entier(ctx Contexte) (int, error) {
	x, err := f.Decimal(ctx)
	if err != nil {
		return 0, err
	}
	return int(plancher(x)), nil
}

// Booleen évalue une condition.
func (f *Formule) Booleen(ctx Contexte) (bool, error) {
	v, err := f.evaluer(ctx, Booleen)
	return v.b, err
}
