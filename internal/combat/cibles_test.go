package combat

import (
	"strings"

	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/pack/ancien"
)

// bonus : un bonus figé, donné par le nom court de sa cible (def, att_c, arme_dm…) ; « att » est le
// groupe de toutes les attaques.
func bonus(cible string, valeur int) fiches.BonusActif {
	if cible == "att" {
		return fiches.BonusActif{Cible: "groupe.attaques", Valeur: valeur, Nom: "ATK", Vise: []string{"v.att_contact", "v.att_distance", "v.att_magie"}}
	}
	for cle, c := range nomsCombat {
		if c == cible {
			return fiches.BonusActif{Cible: cle, Valeur: valeur, Nom: strings.ToUpper(c)}
		}
	}
	return fiches.BonusActif{Cible: "carac." + strings.ToLower(cible), Valeur: valeur}
}

var caracsEssai = []ancien.CaracCombat{{Cle: "for", Nom: "FOR"}, {Cle: "dex", Nom: "DEX"}, {Cle: "con", Nom: "CON"},
	{Cle: "int", Nom: "INT"}, {Cle: "sag", Nom: "SAG"}, {Cle: "cha", Nom: "CHA"}}
