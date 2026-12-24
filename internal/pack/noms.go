package pack

import (
	"slices"
	"strings"

	"github.com/Tchyze/cof_dm/internal/modele"
)

// NomCible : le nom en clair d'une cible de bonus (« v.defense », « groupe.x », « degats.contact »),
// d'un modificateur (« mod.x ») ou d'une ressource (sa clé seule). p peut être nil.
func (p *Pack) NomCible(c string) string {
	if p == nil {
		return modele.NomSans(c)
	}
	if type_, mode, ok := modele.CibleResistance(c); ok {
		if p.Combat != nil {
			i := slices.IndexFunc(p.Combat.TypesDegats, func(x TypeDegats) bool { return x.Cle == type_ })
			j := slices.IndexFunc(p.Combat.ModesDegats, func(x ModeDegats) bool { return x.Cle == mode })
			if i >= 0 && j >= 0 {
				return p.Combat.ModesDegats[j].Nom + " (" + p.Combat.TypesDegats[i].Nom + ")"
			}
		}
		return modele.NomSans(c)
	}
	genre, cle, compose := strings.Cut(c, ".")
	if x, ok := p.TypeDegats(cle); ok && genre == "type_degats" {
		return x.Nom
	}
	if !compose {
		genre, cle = "", c
	}
	switch genre {
	case "arme":
		if x, ok := p.ValeurDArme(cle); ok {
			return x.Nom
		}
	case "carac", "mod":
		for _, x := range p.Caracteristiques {
			if x.Cle == cle {
				return x.Court()
			}
		}
	case "", "ressource":
		k, max := strings.CutSuffix(cle, ".max")
		for _, x := range p.Ressources {
			if x.Cle == k {
				if max {
					return x.Court() + " max"
				}
				return x.Court()
			}
		}
	case "v":
		for _, x := range p.Derivees {
			if x.Cle == cle {
				return x.Court()
			}
		}
	case "comp":
		for _, x := range p.Competences {
			if x.Cle == cle {
				return x.Nom
			}
		}
	case "champ":
		for _, x := range p.Champs {
			if x.Cle == cle {
				return x.Nom
			}
		}
	case "groupe":
		for _, x := range p.Groupes {
			if x.Cle == cle {
				return x.Nom
			}
		}
	case "attaque":
		for _, x := range p.Attaques {
			if x.Cle == cle {
				return x.Nom
			}
		}
	case "degats":
		for _, x := range p.Attaques {
			if x.Cle == cle {
				return "DM " + strings.ToLower(x.Nom)
			}
		}
	}
	return modele.NomSans(c)
}
