package pack

import "github.com/Tchyze/cof_dm/internal/pack/ancien"

// EmplacementsParDefaut : les emplacements d'une feuille quand le pack n'en donne pas.
var EmplacementsParDefaut = ancien.EmplacementsParDefaut

// CleEmplacement : la clé de l'emplacement que désigne s, par sa clé ou par son nom ; "" si aucun.
func CleEmplacement(liste []Emplacement, s string) string { return ancien.CleEmplacement(liste, s) }

// LesEmplacements : ceux du pack, sinon ceux par défaut (p peut être nil).
func (p *Pack) LesEmplacements() []Emplacement {
	if p == nil || len(p.Emplacements) == 0 {
		return EmplacementsParDefaut
	}
	return p.Emplacements
}
