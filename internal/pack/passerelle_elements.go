package pack

// PASSERELLE PROVISOIRE, suite : les voies du pack, telles que la feuille et le combat les lisent
// encore (internal/pack/ancien). Comme le reste de la passerelle, elle refuse tout ce que l'ancien
// code ne sait pas calculer à l'identique : une erreur claire, jamais un chiffre faux.

import (
	"slices"
	"strings"

	"github.com/expr-lang/expr/ast"

	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/pack/ancien"
)

// Traduction : ce que la feuille, le combat et le serveur lisent d'un pack.
type Traduction struct {
	Personnage *ancien.Feuille // nil : le pack ne décrit pas de feuille
	Combat     *ancien.Combat  // nil : sans section « combat »
	Voies      []ancien.Voie
}

// aUneFeuille : le pack décrit une feuille chiffrée (sans cela, elle se saisit librement).
func (p *Pack) aUneFeuille() bool {
	return len(p.Caracteristiques)+len(p.Ressources)+len(p.Competences)+len(p.Champs)+len(p.Derivees)+
		len(p.Attaques)+len(p.Repos) > 0 || p.Progression != nil
}

// Traduire traduit tout le pack, éléments de parcours compris.
func (p *Pack) Traduire() (Traduction, error) {
	var t Traduction
	var err error
	switch {
	case p.aUneFeuille():
		if t.Personnage, err = p.FeuilleAncienne(); err != nil {
			return Traduction{}, err
		}
	case len(p.Emplacements) > 0 || len(p.Textes) > 0:
		t.Personnage = &ancien.Feuille{Emplacements: slices.Clone(p.Emplacements), Textes: p.Textes}
	}
	if t.Combat, err = p.CombatAncien(); err != nil {
		return Traduction{}, err
	}
	if t.Voies, err = p.VoiesAnciennes(); err != nil {
		return Traduction{}, err
	}
	return t, nil
}

// VoiesAnciennes : les éléments des types qui ne remplissent aucun champ de la fiche. Les autres
// (origines, métiers) ne portent rien qui se calcule : un rang qui ferait quelque chose y est refusé.
func (p *Pack) VoiesAnciennes() ([]ancien.Voie, error) {
	champs := map[string]string{}
	if p.Parcours != nil {
		for _, t := range p.Parcours.Types {
			champs[t.Cle] = t.ChampPJ
		}
	}
	out := []ancien.Voie{}
	for _, e := range p.Elements() {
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
		v := ancien.Voie{ID: e.ID, Ref: e.Ref, Nom: e.Nom, Type: e.Type, Rangs: make([]ancien.Capacite, len(e.Rangs))}
		for i, r := range e.Rangs {
			c, err := p.capaciteAncienne(joindre(ou+", rang", i+1), r)
			if err != nil {
				return nil, err
			}
			v.Rangs[i] = c
		}
		out = append(out, v)
	}
	return out, nil
}

func (p *Pack) capaciteAncienne(ou string, r Rang) (ancien.Capacite, error) {
	c := ancien.Capacite{Nom: r.Nom, Texte: r.Texte, Limitee: r.Limitee, Sort: r.Sort}
	for _, b := range r.Bonus {
		x, err := bonusAncien(ou, b, ciblesPermanentes, 100)
		if err != nil {
			return c, err
		}
		c.Bonus = append(c.Bonus, x)
	}
	c.Bonus = reunirAttaques(c.Bonus)
	if a := r.Action; a != nil {
		x, err := p.actionAncienne(ou+".action", a)
		if err != nil {
			return c, err
		}
		c.Action = x
	}
	if u := r.Utilisations; u != nil {
		c.Utilisations = &ancien.Utilisations{Fois: u.Fois, Par: u.Par}
	}
	if r.Effet != nil {
		x, err := effetAncien(ou+".effet", r.Effet)
		if err != nil {
			return c, err
		}
		c.Effet = x
	}
	return c, nil
}

// Les cibles d'un bonus du pack et leur nom ancien : permanent (capacité), puis temporaire (effet),
// qui peut en plus viser les dégâts et l'arme choisie.
var ciblesPermanentes = map[string]string{
	"ressource.pv.max": "pv", "ressource.pm.max": "pm", "v.defense": "def", "v.initiative": "init",
	"v.att_contact": "att_c", "v.att_distance": "att_d", "v.att_magie": "att_m", "champ.rd": "rd",
}

var ciblesTemporaires = map[string]string{
	"degats": "dm", "degats.contact": "dm_c", "degats.distance": "dm_d", "degats.magie": "dm_m",
	"arme.attaque": "arme_att", "arme.degats": "arme_dm",
}

func cibleAncienne(cible string, table map[string]string) (string, bool) {
	if c, ok := table[cible]; ok {
		return c, true
	}
	if k, ok := strings.CutPrefix(cible, "carac."); ok && slices.Contains(caracsCOF, k) {
		return strings.ToUpper(k), true
	}
	return "", false
}

// bonusAncien lit « [k | k * rang] + niveau + mod.x », chaque partie facultative.
func bonusAncien(ou string, b Bonus, table map[string]string, borne int) (ancien.Bonus, error) {
	var x ancien.Bonus
	cible, ok := cibleAncienne(b.Cible, table)
	if !ok {
		return x, horsFamille(ou+".bonus", "cible « %s » que la feuille ne calcule pas", b.Cible)
	}
	x.Cible = cible
	refus := func() (ancien.Bonus, error) {
		return ancien.Bonus{}, horsFamille(ou+".bonus", "« %s » : la formule accepte seulement un nombre ou un nombre × rang (« 2 * rang ») pour l'instant, avec au besoin « + niveau » ou « + mod.<caractéristique> »", b.Valeur)
	}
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
			if !ok || signe != 1 || x.Carac != "" || !slices.Contains(caracsCOF, k) {
				return false
			}
			x.Carac = strings.ToUpper(k)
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
		return refus()
	}
	x.Valeur = fixe
	if rang {
		x.Valeur, x.ParRang = parRang, true
	}
	if x.Valeur < -borne || x.Valeur > borne {
		return ancien.Bonus{}, horsFamille(ou+".bonus", "valeur entre −%d et %d", borne, borne)
	}
	return x, nil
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

// reunirAttaques : trois bonus identiques au contact, à distance et en magie sont le bonus « att ».
func reunirAttaques(l []ancien.Bonus) []ancien.Bonus {
	for i, b := range l {
		if b.Cible != "att_c" {
			continue
		}
		d, m := b, b
		d.Cible, m.Cible = "att_d", "att_m"
		id, im := slices.Index(l, d), slices.Index(l, m)
		if id < 0 || im < 0 {
			continue
		}
		l = slices.Clone(l)
		l[i].Cible = "att"
		return slices.DeleteFunc(l, func(x ancien.Bonus) bool { return x == d || x == m })
	}
	return l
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

func effetAncien(ou string, e *Effet) (*modele.Effet, error) {
	x := &modele.Effet{}
	immediat := func(m Immediat) (modele.Immediat, error) {
		if m.Cible != "pv" && m.Cible != "pm" {
			return modele.Immediat{}, horsFamille(ou, "seuls les PV et les PM se rendent ou se perdent")
		}
		return modele.Immediat{Cible: m.Cible, Formule: m.Formule, Perte: m.Perte}, nil
	}
	for _, m := range e.Immediat {
		y, err := immediat(m)
		if err != nil {
			return nil, err
		}
		x.Immediat = append(x.Immediat, y)
	}
	table := map[string]string{}
	for k, v := range ciblesPermanentes {
		table[k] = v
	}
	for k, v := range ciblesTemporaires {
		table[k] = v
	}
	var bonus []ancien.Bonus
	for _, b := range e.Bonus {
		y, err := bonusAncien(ou, b, table, 20)
		if err != nil {
			return nil, err
		}
		bonus = append(bonus, y)
	}
	for _, b := range reunirAttaques(bonus) {
		x.Bonus = append(x.Bonus, modele.BonusEffet{Cible: b.Cible, Valeur: b.Valeur, ParRang: b.ParRang, Niveau: b.Niveau, Carac: b.Carac})
	}
	if e.Recurrent != nil {
		y, err := immediat(*e.Recurrent)
		if err != nil {
			return nil, err
		}
		x.Recurrent = &y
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
