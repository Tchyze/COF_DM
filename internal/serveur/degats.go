package serveur

import (
	"fmt"
	"slices"

	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/pack"
	"github.com/Tchyze/cof_dm/internal/store"
)

// Types de dégâts et résistances (projet 21) : ce que le serveur vérifie contre le pack, et ce que les
// joueurs en reçoivent.

// typesDeMonstre : les types de dégâts et les résistances d'un monstre, sous les noms « type_degats.x » et
// « resiste.x.y ».
func typesDeMonstre(m *fiches.Monstre) []string {
	var out []string
	noter := func(t string) {
		if t != "" && t != modele.SansType && !slices.Contains(out, "type_degats."+t) {
			out = append(out, "type_degats."+t)
		}
	}
	for _, a := range m.Attaques {
		noter(a.TypeDegats)
		for _, x := range a.Parts {
			noter(x.TypeDegats)
		}
	}
	for _, r := range m.Resistances {
		out = append(out, "resiste."+r.Type+"."+r.Mode)
	}
	return out
}

// degatsInconnus : parmi ceux d'un monstre, ce que le pack n'a pas.
func degatsInconnus(p *pack.Pack, m *fiches.Monstre) []string {
	var out []string
	for _, k := range typesDeMonstre(m) {
		if t, mode, ok := modele.CibleResistance(k); ok {
			if !p.ResistanceConnue(t, mode) {
				out = append(out, k)
			}
		} else if _, ok := p.TypeDegats(k[len("type_degats."):]); !ok {
			out = append(out, k)
		}
	}
	return out
}

// verifierDegats : les types de dégâts et les résistances saisis sur une créature sont ceux du pack. Ce
// que la fiche avait déjà passe tel quel : le pack a pu changer depuis.
func (s *Serveur) verifierDegats(m, ancien *fiches.Monstre) error {
	var deja []string
	if ancien != nil {
		deja = typesDeMonstre(ancien)
	}
	for _, k := range degatsInconnus(s.store.Pack().Pack, m) {
		if !slices.Contains(deja, k) {
			quoi := "de type de dégâts"
			if _, _, ok := modele.CibleResistance(k); ok {
				quoi = "de résistance"
			}
			return store.ErrValidation{Msg: fmt.Sprintf("Dégâts. Le pack système n'a pas %s « %s ».", quoi, k)}
		}
	}
	return nil
}

// degatsDuPack : les types et les modes de dégâts du pack, et rien d'autre du combat (nil : aucun) ;
// sans formule pour les joueurs.
func degatsDuPack(p *pack.Pack, joueurs bool) *pack.Combat {
	if p == nil || p.Combat == nil || len(p.Combat.TypesDegats)+len(p.Combat.ModesDegats) == 0 {
		return nil
	}
	c := &pack.Combat{TypesDegats: p.Combat.TypesDegats, ModesDegats: slices.Clone(p.Combat.ModesDegats)}
	if joueurs {
		for i := range c.ModesDegats {
			c.ModesDegats[i].Formule = ""
		}
	}
	return c
}
