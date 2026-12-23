package combat

import (
	"strings"

	"github.com/Tchyze/cof_dm/internal/fiches"
)

// Cibles des effets en combat. PROVISOIRE (lot 3 de l'ADR 0001) : le combat ne connaît encore que
// les valeurs de la famille COF, sous des noms à lui ; un effet, lui, désigne ses cibles par les clés
// du pack. Ce fichier est le seul à passer de l'une à l'autre.

// nomsCombat : la clé du pack → la valeur du combat.
var nomsCombat = map[string]string{"ressource.pv.max": "pv", "ressource.pm.max": "pm", "v.defense": "def", "v.initiative": "init",
	"champ.rd": "rd", "v.att_contact": "att_c", "v.att_distance": "att_d", "v.att_magie": "att_m", "degats": "dm",
	"degats.contact": "dm_c", "degats.distance": "dm_d", "degats.magie": "dm_m", "arme.attaque": "arme_att", "arme.degats": "arme_dm"}

// TypesAttaque : la clé d'une attaque du pack → le type d'une attaque en combat.
var TypesAttaque = map[string]string{"contact": "C", "distance": "D", "magie": "M"}

// CiblesCombat : ce qu'un effet porté par le combat peut changer, dans l'ordre d'affichage. Une
// caractéristique n'y est pas : un PNJ ou un monstre n'en a que le modificateur ; le bonus se met sur
// ce qu'elle change. Un groupe du pack y vaut par les valeurs qu'il vise.
var CiblesCombat = []string{"ressource.pv.max", "ressource.pm.max", "v.defense", "v.initiative", "champ.rd", "v.att_contact", "v.att_distance",
	"v.att_magie", "degats", "degats.contact", "degats.distance", "degats.magie", "arme.attaque", "arme.degats"}

// ciblesDe : ce que change un bonus, sous les noms du combat ; faux si le combat ne sait pas en
// tenir compte.
func ciblesDe(b fiches.BonusActif) ([]string, bool) {
	l := b.Vise
	if len(l) == 0 {
		l = []string{b.Cible}
	}
	var out []string
	for _, c := range l {
		n, ok := nomsCombat[c]
		if !ok {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}

// BonusApplicable : le combat sait appliquer ce bonus à un combattant sans feuille.
func BonusApplicable(b fiches.BonusActif) bool { _, ok := ciblesDe(b); return ok }

func surArme(cible string) bool { return strings.HasPrefix(cible, "arme_") }
