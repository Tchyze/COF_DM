package formules

import (
	"errors"
	"maps"
	"slices"
	"strings"
)

// Ordonner rend l'ordre de calcul de valeurs définies par des formules : chaque
// clé, le nom sous lequel les autres la désignent (« v.x »), vient après celles
// qu'elle utilise. Un nom sans formule dans la table est une donnée d'entrée ;
// une formule nil ne dépend de rien. Une formule qui appelle mod_de dépend de
// toutes les clés « mod.… ». Un cycle est refusé, l'erreur le citant.
//
// L'ordre ne dépend que du contenu de la table.
func Ordonner(formules map[string]*Formule) ([]string, error) {
	cles := slices.Sorted(maps.Keys(formules))
	var modificateurs []string
	for _, cle := range cles {
		if strings.HasPrefix(cle, "mod.") {
			modificateurs = append(modificateurs, cle)
		}
	}

	const enCours, fait = 1, 2
	etat := make(map[string]int, len(cles))
	ordre := make([]string, 0, len(cles))
	var pile []string
	var visiter func(string) error
	visiter = func(cle string) error {
		switch etat[cle] {
		case fait:
			return nil
		case enCours:
			cycle := append(slices.Clone(pile[slices.Index(pile, cle):]), cle)
			return errors.New("les formules se renvoient l'une à l'autre : " + strings.Join(cycle, " → "))
		}
		etat[cle] = enCours
		pile = append(pile, cle)
		if f := formules[cle]; f != nil {
			for _, nom := range f.noms {
				if _, ok := formules[nom]; ok {
					if err := visiter(nom); err != nil {
						return err
					}
				}
			}
			if f.modDe {
				for _, nom := range modificateurs {
					if err := visiter(nom); err != nil {
						return err
					}
				}
			}
		}
		pile = pile[:len(pile)-1]
		etat[cle] = fait
		ordre = append(ordre, cle)
		return nil
	}
	for _, cle := range cles {
		if err := visiter(cle); err != nil {
			return nil, err
		}
	}
	return ordre, nil
}
