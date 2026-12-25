package pack

import (
	"github.com/Tchyze/cof_dm/internal/formules"
	"github.com/Tchyze/cof_dm/internal/modele"
)

// Effets de zone (projet 20) : ce que l'import vérifie d'une zone, et la difficulté telle qu'elle se
// compile, aussi pour l'attaque d'un monstre.

func (v *validation) zone(ou string, z *modele.Zone) {
	if z == nil {
		return
	}
	if e := z.Verifier(); e != nil {
		v.echec(joindre(ou, e.Champ), "%s", e.Msg)
		return
	}
	if z.Sauvegarde != "" {
		v.connu(ou+".sauvegarde", z.Sauvegarde, v.sauvegardes, "sauvegarde")
		v.nombre(ou+".difficulte", z.Difficulte, v.difficulte)
	}
	if z.SiReussie != "" && z.SiReussie != modele.SansType {
		v.connu(ou+".si_reussie", z.SiReussie, v.modesDegats, "mode de dégâts")
	}
	v.siPalier(ou, z)
}

// Difficultes : de quoi compiler la difficulté d'une zone contre ce pack, comme à l'import. La fonction
// rendue peut servir à plusieurs goroutines. p doit être un pack validé.
func (p *Pack) Difficultes() func(string) (*formules.Formule, error) {
	v := &validation{p: p, trous: map[string]bool{}, prog: map[string]*formules.Formule{}}
	v.cles()
	v.portees()
	portee := v.difficulte
	return func(texte string) (*formules.Formule, error) {
		f, err := formules.Compiler(texte, portee)
		if err != nil {
			return nil, err
		}
		if f.Type() != formules.Nombre {
			return nil, erreur("difficulte", "la formule doit donner un nombre")
		}
		if reCombien.MatchString(texte) {
			return nil, erreur("difficulte", "« combien » n'est pas permis ici")
		}
		return f, nil
	}
}
