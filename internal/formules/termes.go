package formules

import "github.com/expr-lang/expr/ast"

// Terme est une partie d'une somme, avec son signe.
type Terme struct {
	*Formule
	Negatif bool
}

// Termes découpe une formule numérique en les termes de sa somme (« a + b - c » : trois termes),
// pour en montrer le détail. Une formule qui n'est pas une somme est son seul terme.
func (f *Formule) Termes() []Terme {
	entiere := []Terme{{Formule: f}}
	if f == nil || f.type_ != Nombre {
		return entiere
	}
	arbre, err := analyser(f.texte)
	if err != nil {
		return entiere
	}
	var out []Terme
	var lire func(n ast.Node, negatif bool) bool
	lire = func(n ast.Node, negatif bool) bool {
		if x, ok := n.(*ast.BinaryNode); ok && (x.Operator == "+" || x.Operator == "-") {
			return lire(x.Left, negatif) && lire(x.Right, negatif != (x.Operator == "-"))
		}
		t, err := Compiler(n.String(), f.portee)
		if err != nil {
			return false
		}
		out = append(out, Terme{t, negatif})
		return true
	}
	if !lire(arbre, false) {
		return entiere
	}
	return out
}
