package pack

import (
	"errors"
	"fmt"
	"strings"

	"github.com/expr-lang/expr/ast"
	"github.com/expr-lang/expr/parser"

	"github.com/Tchyze/cof_dm/internal/formules"
	"github.com/Tchyze/cof_dm/internal/modele"
)

// Voie : un élément de parcours dont les rangs donnent des capacités, tel que le serveur le lit.
type Voie struct {
	ID      int64
	Ref     string
	Nom     string
	Type    string
	Element int // sa place parmi les éléments du pack
	Rangs   []Capacite
}

// Capacite : un rang d'une voie. L'état que pose son action est donné par son nom : c'est lui que porte
// un combattant.
type Capacite struct {
	Nom, Texte    string
	Limitee, Sort bool
	Action        *Action
	Utilisations  *Utilisations
	Effet         *modele.Effet
}

func refus(chemin, format string, args ...any) error {
	return &Erreur{Chemin: chemin, Msg: fmt.Sprintf(format, args...), NonJouable: true}
}

// Voies : les éléments des types qui ne remplissent aucun champ de la fiche.
func (p *Pack) Voies() ([]Voie, error) {
	var premiere error
	l := p.voies(func(_ int, e *Element) string { return e.Type + " « " + e.Nom + " »" },
		func(ou string, rang int) string { return joindre(ou+", rang", rang+1) },
		func(err error) {
			if premiere == nil {
				premiere = err
			}
		})
	if premiere != nil {
		return nil, premiere
	}
	return l, nil
}

// verifierVoies note dans r ce que Voies refuserait.
func (p *Pack) verifierVoies(r *releve) {
	p.voies(func(n int, _ *Element) string { return joindre("parcours.elements", n) },
		func(ou string, rang int) string { return joindre(ou+".rangs", rang) },
		func(err error) {
			var e *Erreur
			if errors.As(err, &e) && !r.sous(e.Chemin) {
				r.noter(e, false)
			}
		})
}

// voies : ou et rang nomment un élément et un de ses rangs ; echec reçoit chaque refus.
func (p *Pack) voies(ou func(int, *Element) string, rang func(string, int) string, echec func(error)) []Voie {
	champs := map[string]string{}
	if p.Parcours != nil {
		for _, t := range p.Parcours.Types {
			champs[t.Cle] = t.ChampPJ
		}
	}
	out := []Voie{}
	for n, e := range p.Elements() {
		ici := ou(n, &e)
		champ, connu := champs[e.Type]
		if !connu {
			echec(refus(ici, "type de parcours inconnu"))
			continue
		}
		if champ != "" {
			for i, r := range e.Rangs {
				if len(r.Bonus) > 0 || r.Action != nil || r.Utilisations != nil || r.Effet != nil {
					echec(refus(rang(ici, i), "seules les voies ont des capacités qui agissent"))
				}
			}
			continue
		}
		v := Voie{ID: e.ID, Ref: e.Ref, Nom: e.Nom, Type: e.Type, Element: n, Rangs: make([]Capacite, len(e.Rangs))}
		for i, r := range e.Rangs {
			c := Capacite{Nom: r.Nom, Texte: r.Texte, Limitee: r.Limitee, Sort: r.Sort, Utilisations: r.Utilisations}
			o := rang(ici, i)
			var err error
			if r.Action != nil {
				if c.Action, err = p.actionDe(o+".action", *r.Action); err != nil {
					echec(err)
				}
			}
			if r.Effet != nil {
				if c.Effet, err = effetDe(o+".effet", r.Effet); err != nil {
					echec(err)
				}
			}
			v.Rangs[i] = c
		}
		out = append(out, v)
	}
	return out
}

func (p *Pack) actionDe(ou string, a Action) (*Action, error) {
	a.Degats, a.Soin = strings.TrimSpace(a.Degats), strings.TrimSpace(a.Soin)
	for k, n := range a.Cout {
		if n < 0 || n > 100 {
			return nil, refus(ou+".cout."+k, "de 0 à 100")
		}
	}
	if a.Bonus < -100 || a.Bonus > 100 || len(a.Degats) > 60 || len(a.Soin) > 60 {
		return nil, refus(ou, "bonus entre −100 et 100, formules de 60 caractères au plus")
	}
	if a.Etat != "" && p.Combat != nil {
		for _, e := range p.Combat.Etats {
			if e.Cle == a.Etat {
				a.Etat = e.Nom
				break
			}
		}
	}
	return &a, nil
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

// bonusEffet : un bonus temporaire, en « [k | k * rang] + niveau + mod.x » quand sa formule s'y
// prête (il se lit alors en clair), sinon avec sa formule.
func bonusEffet(b Bonus) modele.BonusEffet {
	x := modele.BonusEffet{Cible: b.Cible}
	formule := modele.BonusEffet{Cible: b.Cible, Formule: b.Valeur}
	var fixe, parRang int
	var rang, constante bool
	var lire func(n ast.Node, signe int) bool
	lire = func(n ast.Node, signe int) bool {
		if k, ok := entierDe(n); ok {
			fixe, constante = fixe+signe*k, true
			return true
		}
		switch y := n.(type) {
		case *ast.IdentifierNode:
			switch {
			case y.Value == "rang":
				parRang, rang = parRang+signe, true
			case y.Value == "niveau" && signe == 1 && !x.Niveau:
				x.Niveau = true
			default:
				return false
			}
			return true
		case *ast.MemberNode:
			k, ok := strings.CutPrefix(y.String(), "mod.")
			if !ok || signe != 1 || x.Carac != "" {
				return false
			}
			x.Carac = k
			return true
		case *ast.BinaryNode:
			switch y.Operator {
			case "+":
				return lire(y.Left, signe) && lire(y.Right, signe)
			case "-":
				return lire(y.Left, signe) && lire(y.Right, -signe)
			case "*":
				for _, c := range [][2]ast.Node{{y.Left, y.Right}, {y.Right, y.Left}} {
					k, ok := entierDe(c[0])
					id, est := c[1].(*ast.IdentifierNode)
					if ok && est && id.Value == "rang" {
						parRang, rang = parRang+signe*k, true
						return true
					}
				}
			}
		}
		return false
	}
	n := arbre(b.Valeur)
	if n == nil || !lire(n, 1) || (rang && constante) {
		return formule
	}
	x.Valeur = fixe
	if rang {
		x.Valeur, x.ParRang = parRang, true
	}
	if x.Valeur < -20 || x.Valeur > 20 {
		return formule
	}
	return x
}

func entierDe(n ast.Node) (int, bool) {
	switch x := n.(type) {
	case *ast.IntegerNode:
		return x.Value, true
	case *ast.UnaryNode:
		if i, ok := x.Node.(*ast.IntegerNode); ok && x.Operator == "-" {
			return -i.Value, true
		}
	}
	return 0, false
}

// effetDe : l'effet d'une capacité, sous la forme que partagent les objets du monde.
func effetDe(ou string, e *Effet) (*modele.Effet, error) {
	x := &modele.Effet{}
	for _, m := range e.Immediat {
		x.Immediat = append(x.Immediat, modele.Immediat{Cible: m.Cible, Formule: m.Formule, Perte: m.Perte})
	}
	for _, b := range e.Bonus {
		x.Bonus = append(x.Bonus, bonusEffet(b))
	}
	if m := e.Recurrent; m != nil {
		x.Recurrent = &modele.Recurrent{Cible: m.Cible, Formule: m.Formule, Perte: m.Perte}
	}
	if d := e.Duree; d != nil {
		x.Duree = &modele.DureeEffet{Genre: d.Genre, Rounds: d.Rounds, Repos: d.Repos}
	}
	v, err := modele.ValiderEffet(x)
	if err != nil {
		return nil, refus(ou, "%v", err)
	}
	return v, nil
}
