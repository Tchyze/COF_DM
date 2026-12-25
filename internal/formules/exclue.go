package formules

import "github.com/expr-lang/expr/ast"

// Exclue dit si ces seules valeurs, sans connaître les autres, suffisent à rendre la condition fausse :
// « arme.x && total > 10 » l'est dès que arme.x est faux. Dans le doute, non.
func (f *Formule) Exclue(valeurs map[string]any) bool {
	if f == nil || f.type_ != Booleen {
		return false
	}
	arbre, err := analyser(f.texte)
	if err != nil {
		return false
	}
	vrai, _ := f.issues(arbre, valeurs)
	return !vrai
}

// issues : ce que ce morceau de condition peut encore donner, vrai et faux.
func (f *Formule) issues(n ast.Node, valeurs map[string]any) (vrai, faux bool) {
	switch x := n.(type) {
	case *ast.UnaryNode:
		if x.Operator == "!" {
			v, w := f.issues(x.Node, valeurs)
			return w, v
		}
	case *ast.BinaryNode:
		if x.Operator == "&&" || x.Operator == "||" {
			v1, w1 := f.issues(x.Left, valeurs)
			v2, w2 := f.issues(x.Right, valeurs)
			if x.Operator == "&&" {
				return v1 && v2, w1 || w2
			}
			return v1 || v2, w1 && w2
		}
	case *ast.ConditionalNode:
		si, sinon := f.issues(x.Cond, valeurs)
		v1, w1 := f.issues(x.Exp1, valeurs)
		v2, w2 := f.issues(x.Exp2, valeurs)
		return si && v1 || sinon && v2, si && w1 || sinon && w2
	}
	c := compilateur{portee: f.portee, vus: map[ast.Node]bool{}, noms: map[string]bool{}}
	calcul, t, err := c.compiler(n)
	if err != nil || t != Booleen {
		return true, true
	}
	// une valeur absente, ou un appel qui dépend de la situation : l'un ou l'autre
	v, err := (&Formule{calcul: calcul, type_: t}).Booleen(Contexte{Valeurs: valeurs})
	if err != nil {
		return true, true
	}
	return v, !v
}
