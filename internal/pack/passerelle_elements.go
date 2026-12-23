package pack

// PASSERELLE PROVISOIRE, suite : les voies du pack, telles que la feuille et le combat les lisent
// encore (internal/pack/ancien). Comme le reste de la passerelle, elle refuse tout ce que l'ancien
// code ne sait pas calculer à l'identique : une erreur claire, jamais un chiffre faux.

import (
	"strings"

	"github.com/expr-lang/expr/ast"

	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/pack/ancien"
)

// Traduction : ce que le combat et le serveur lisent d'un pack.
type Traduction struct {
	Combat *ancien.Combat // nil : sans section « combat », ou combat refusé
	Voies  []ancien.Voie
	// CombatRefuse : pourquoi l'application ne sait pas encore mener les combats de ce système (nil :
	// elle le sait). Sa feuille, elle, marche.
	CombatRefuse error
}

// AUneFeuille : le pack décrit une feuille chiffrée ; sans cela, la feuille n'a que ses textes, son
// inventaire et sa bourse.
func (p *Pack) AUneFeuille() bool {
	return p != nil && len(p.Caracteristiques)+len(p.Ressources)+len(p.Competences)+len(p.Champs)+len(p.Derivees)+len(p.Attaques) > 0
}

// Traduire traduit tout le pack, éléments de parcours compris.
func (p *Pack) Traduire() (Traduction, error) {
	var t Traduction
	if t.Combat, t.CombatRefuse = p.CombatAncien(); t.CombatRefuse == nil && p.AUneFeuille() {
		t.CombatRefuse = p.famille()
	}
	var err error
	if t.Voies, err = p.voies(&t.CombatRefuse); err != nil {
		return Traduction{}, err
	}
	if t.CombatRefuse != nil {
		t.Combat = nil
		for i := range t.Voies {
			for j := range t.Voies[i].Rangs {
				t.Voies[i].Rangs[j].Action = nil
			}
		}
	}
	return t, nil
}

// voies : les éléments des types qui ne remplissent aucun champ de la fiche. Une action que le
// combat ne sait pas mener se note dans refus.
func (p *Pack) voies(refus *error) ([]ancien.Voie, error) {
	champs := map[string]string{}
	if p.Parcours != nil {
		for _, t := range p.Parcours.Types {
			champs[t.Cle] = t.ChampPJ
		}
	}
	out := []ancien.Voie{}
	for n, e := range p.Elements() {
		ou := e.Type + " « " + e.Nom + " »"
		champ, connu := champs[e.Type]
		if !connu {
			return nil, horsFamille(ou, "type de parcours inconnu")
		}
		if champ != "" {
			for i, r := range e.Rangs {
				if len(r.Bonus) > 0 || r.Action != nil || r.Utilisations != nil || r.Effet != nil {
					return nil, horsFamille(joindre(ou+", rang", i+1), "seules les voies ont des capacités qui agissent")
				}
			}
			continue
		}
		v := ancien.Voie{ID: e.ID, Ref: e.Ref, Nom: e.Nom, Type: e.Type, Element: n, Rangs: make([]ancien.Capacite, len(e.Rangs))}
		for i, r := range e.Rangs {
			c, err := p.capacite(joindre(ou+", rang", i+1), r, refus)
			if err != nil {
				return nil, err
			}
			v.Rangs[i] = c
		}
		out = append(out, v)
	}
	return out, nil
}

func (p *Pack) capacite(ou string, r Rang, refus *error) (ancien.Capacite, error) {
	c := ancien.Capacite{Nom: r.Nom, Texte: r.Texte, Limitee: r.Limitee, Sort: r.Sort}
	if a := r.Action; a != nil && *refus == nil {
		x, err := p.actionAncienne(ou+".action", a)
		if err != nil {
			*refus = err
		}
		c.Action = x
	}
	if u := r.Utilisations; u != nil {
		c.Utilisations = &ancien.Utilisations{Fois: u.Fois, Par: u.Par}
	}
	if r.Effet != nil {
		x, err := effetDe(ou+".effet", r.Effet)
		if err != nil {
			return c, err
		}
		c.Effet = x
	}
	return c, nil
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

func (p *Pack) actionAncienne(ou string, a *Action) (*ancien.Action, error) {
	x := &ancien.Action{Genre: a.Genre, Bonus: a.Bonus, Degats: strings.TrimSpace(a.Degats), Soin: strings.TrimSpace(a.Soin)}
	for k, n := range a.Cout {
		if k != "pm" || n < 0 || n > 100 {
			return nil, horsFamille(ou+".cout", "un coût de 0 à 100 points de « pm » seulement")
		}
		x.CoutPm = n
	}
	if a.Attaque != "" {
		t, ok := attaquesCOF[a.Attaque]
		if !ok {
			return nil, horsFamille(ou+".attaque", "contact, distance ou magie")
		}
		x.Attaque = t
	}
	if a.Etat != "" {
		if p.Combat != nil {
			for _, e := range p.Combat.Etats {
				if e.Cle == a.Etat {
					x.Etat = e.Nom
				}
			}
		}
		if x.Etat == "" {
			return nil, horsFamille(ou+".etat", "état « %s » inconnu", a.Etat)
		}
	}
	if a.Bonus < -100 || a.Bonus > 100 || len(x.Degats) > 60 || len(x.Soin) > 60 {
		return nil, horsFamille(ou, "bonus entre −100 et 100, formules de 60 caractères au plus")
	}
	return x, nil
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
		return nil, horsFamille(ou, "%v", err)
	}
	return v, nil
}
