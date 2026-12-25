package modele

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Tchyze/cof_dm/internal/formules"
)

// Effets de zone (projet 20) : la forme d'une zone, portée par l'action d'une capacité ou par une attaque
// de monstre. La sauvegarde, la difficulté et « si_reussie » se vérifient contre le pack ailleurs.

// CiblesZoneMax : les cibles d'une zone, au plus.
const CiblesZoneMax = 20

// Façons de jeter les dés d'une zone.
const (
	ZoneCommun = "commun"
	ZoneChaque = "chaque"
)

// Zone : une attaque ou une capacité qui vise plusieurs combattants à la fois. Tout est facultatif.
type Zone struct {
	// CiblesMax : de 1 à 20 (absent : 20)
	CiblesMax *int `json:"cibles_max,omitempty"`
	// Jet : « commun » (un jet d'attaque, comparé à chaque cible) ou « chaque » (défaut) ; sans attaque, ignoré
	Jet string `json:"jet,omitempty"`
	// Degats : « commun » (défaut : un seul lancer) ou « chaque »
	Degats string `json:"degats,omitempty"`
	// Sauvegarde : la clé d'une sauvegarde du pack, contre Difficulte, formule du contexte de l'attaquant
	Sauvegarde string `json:"sauvegarde,omitempty"`
	Difficulte string `json:"difficulte,omitempty"`
	// SiReussie : un mode de dégâts du pack pour qui réussit sa sauvegarde, ou « aucun » (défaut)
	SiReussie string `json:"si_reussie,omitempty"`
	// SiPalier : un mode par palier de la sauvegarde (ou « aucun »), avant SiReussie
	SiPalier map[string]string `json:"si_palier,omitempty"`
}

// Max : les cibles permises.
func (z *Zone) Max() int {
	if z.CiblesMax == nil {
		return CiblesZoneMax
	}
	return *z.CiblesMax
}

// JetCommun : un seul jet d'attaque pour toutes les cibles.
func (z *Zone) JetCommun() bool { return z.Jet == ZoneCommun }

// DegatsCommuns : un seul lancer des dés de dégâts.
func (z *Zone) DegatsCommuns() bool { return z.Degats != ZoneChaque }

// Effet : « si_reussie », « aucun » par défaut.
func (z *Zone) Effet() string {
	if z.SiReussie == "" {
		return SansType
	}
	return z.SiReussie
}

// ErreurZone : ce qu'une zone a de mal formé, et dans quel champ.
type ErreurZone struct{ Champ, Msg string }

func (e *ErreurZone) Error() string { return e.Champ + " : " + e.Msg }

// Verifier : la forme d'une zone (z nil : rien). La difficulté est rognée.
func (z *Zone) Verifier() *ErreurZone {
	if z == nil {
		return nil
	}
	refus := func(champ, format string, a ...any) *ErreurZone { return &ErreurZone{champ, fmt.Sprintf(format, a...)} }
	z.Difficulte = strings.TrimSpace(z.Difficulte)
	switch {
	case z.Max() < 1 || z.Max() > CiblesZoneMax:
		return refus("cibles_max", "de 1 à %d", CiblesZoneMax)
	case z.Jet != "" && z.Jet != ZoneCommun && z.Jet != ZoneChaque:
		return refus("jet", "commun ou chaque")
	case z.Degats != "" && z.Degats != ZoneCommun && z.Degats != ZoneChaque:
		return refus("degats", "commun ou chaque")
	case z.Sauvegarde != "" && !CleValide(z.Sauvegarde):
		return refus("sauvegarde", "la clé d'une sauvegarde du pack")
	case z.Sauvegarde != "" && z.Difficulte == "":
		return refus("difficulte", "obligatoire avec une sauvegarde")
	case z.Sauvegarde == "" && z.Difficulte != "":
		return refus("difficulte", "sans sauvegarde, pas de difficulté")
	case utf8.RuneCountInString(z.Difficulte) > formules.LongueurMax:
		return refus("difficulte", "%d caractères au plus", formules.LongueurMax)
	case z.SiReussie != "" && !CleValide(z.SiReussie):
		return refus("si_reussie", "la clé d'un mode de dégâts du pack, ou « %s »", SansType)
	case z.SiReussie != "" && z.Sauvegarde == "":
		return refus("si_reussie", "sans sauvegarde, rien à réussir")
	case len(z.SiPalier) > 0 && z.Sauvegarde == "":
		return refus("si_palier", "sans sauvegarde, pas de palier")
	case len(z.SiPalier) > 20:
		return refus("si_palier", "20 au plus")
	}
	for k, m := range z.SiPalier {
		if !CleValide(k) || !CleValide(m) {
			return refus("si_palier", "« %.40s » → « %.40s » : la clé d'un palier et celle d'un mode de dégâts (ou « %s ») sont attendues", k, m, SansType)
		}
	}
	if len(z.SiPalier) == 0 {
		z.SiPalier = nil
	}
	return nil
}
