package pack

import (
	"slices"

	"github.com/Tchyze/cof_dm/internal/modele"
)

// TypeDegats : le type de dégâts de cette clé (faux : le pack ne l'a pas). p peut être nil.
func (p *Pack) TypeDegats(cle string) (TypeDegats, bool) {
	if p != nil && p.Combat != nil {
		for _, x := range p.Combat.TypesDegats {
			if x.Cle == cle {
				return x, true
			}
		}
	}
	return TypeDegats{}, false
}

// ResistanceConnue : le pack a ce type de dégâts et ce mode.
func (p *Pack) ResistanceConnue(type_, mode string) bool {
	_, ok := p.TypeDegats(type_)
	return ok && slices.ContainsFunc(p.Combat.ModesDegats, func(x ModeDegats) bool { return x.Cle == mode })
}

// Resistances : les résistances effectives tirées de toutes les sources données. Un même mode sur un même
// type ne compte qu'une fois, avec la plus grande valeur ; elles sont rangées dans l'ordre des types,
// puis des modes du pack. Ce que le pack ne connaît pas est laissé de côté.
func (p *Pack) Resistances(sources []modele.Resistance) []modele.Resistance {
	if p == nil || p.Combat == nil || len(sources) == 0 {
		return nil
	}
	max_ := map[[2]string]int{}
	for _, r := range sources {
		k := [2]string{r.Type, r.Mode}
		if v, vu := max_[k]; !vu || r.Valeur > v {
			max_[k] = r.Valeur
		}
	}
	var out []modele.Resistance
	for _, t := range p.Combat.TypesDegats {
		for _, m := range p.Combat.ModesDegats {
			if v, ok := max_[[2]string{t.Cle, m.Cle}]; ok {
				out = append(out, modele.Resistance{Type: t.Cle, Mode: m.Cle, Valeur: v})
			}
		}
	}
	return out
}
