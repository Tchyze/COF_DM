package serveur

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Tchyze/cof_dm/internal/des"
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
	var avant []fiches.Attaque
	if ancien != nil {
		avant = ancien.Attaques
	}
	if err := tablesConnues(s.store.Pack().Pack, m.Attaques, avant); err != nil {
		return store.ErrValidation{Msg: err.Error()}
	}
	return s.verifierDes(m, ancien)
}

// tablesConnues : les paliers, les tables et les valeurs que désignent ces armes sont ceux du pack. Ce que la fiche
// avait déjà (avant) passe tel quel : le pack a pu changer depuis.
func tablesConnues(p *pack.Pack, armes, avant []fiches.Attaque) error {
	for _, a := range armes {
		for _, k := range slices.Sorted(maps.Keys(a.ValeursArme)) {
			n := a.ValeursArme[k]
			if slices.ContainsFunc(avant, func(x fiches.Attaque) bool { v, ok := x.ValeursArme[k]; return ok && v == n }) {
				continue
			}
			x, ok := p.ValeurDArme(k)
			if !ok {
				return fmt.Errorf("« %s » : le pack système n'a pas de valeur d'arme « %s ».", a.Nom, k)
			}
			if x.Genre == "coche" && n != 0 && n != 1 {
				return fmt.Errorf("« %s » : « %s » est une case à cocher (1 ou 0).", a.Nom, x.Nom)
			}
		}
		if slices.ContainsFunc(avant, func(x fiches.Attaque) bool { return x.Type == a.Type && maps.Equal(x.Tables, a.Tables) }) {
			continue
		}
		if k := p.TableInconnue(a.Type, a.Tables); k != "" {
			return fmt.Errorf("« %s » : le pack système n'a pas de table ou de palier « %s » pour ce type d'attaque.", a.Nom, k)
		}
	}
	return nil
}

// armesDe : les lignes d'attaque d'une feuille et les armes de son inventaire, portées ou non.
func armesDe(f *fiches.Feuille) []fiches.Attaque {
	if f == nil {
		return nil
	}
	l := slices.Clone(f.Attaques)
	for _, o := range f.Inventaire {
		if o.Arme != nil {
			l = append(l, fiches.Attaque{Nom: o.Nom, Type: o.Arme.Type, Dm: o.Arme.Dm, Parts: o.Arme.Parts, Tables: o.Arme.Tables, ValeursArme: o.Arme.ValeursArme})
		}
	}
	return l
}

// desConnus refuse un dé que le pack n'a pas, sur l'arme d'une feuille ou d'un objet ; le reste de ce qu'on
// y écrit reste libre. Ce que la fiche avait déjà reste.
func (s *Serveur) desConnus(armes, avant []fiches.Attaque) error {
	if p := s.store.Pack().Pack; p == nil || len(p.Des) == 0 { // pas de dé à lui : la saisie reste libre
		return nil
	}
	jeu, deja := s.reglesCombat().Jeu(), map[string]bool{}
	lire := func(l []fiches.Attaque, f func(nom, dm string) error) error {
		for _, a := range l {
			if err := f(a.Nom, a.Dm); err != nil {
				return err
			}
			for _, p := range a.Parts {
				if err := f(a.Nom, p.Dm); err != nil {
					return err
				}
			}
		}
		return nil
	}
	_ = lire(avant, func(_, dm string) error { deja[dm] = true; return nil })
	return lire(armes, func(nom, dm string) error {
		precis := des.ErrDe("")
		if err := jeu.Verifier(dm, des.Degats); strings.TrimSpace(dm) != "" && !deja[dm] && errors.As(err, &precis) {
			return fmt.Errorf("Dégâts de « %s » : %v.", nom, err)
		}
		return nil
	})
}

// verifierDes refuse des dégâts qui ne se liraient pas en combat : une formule illisible, ou un dé que le
// pack n'a pas. Ceux que la fiche avait déjà restent.
func (s *Serveur) verifierDes(m, ancien *fiches.Monstre) error {
	formules := func(x *fiches.Monstre) (l [][2]string) {
		for _, a := range x.Attaques {
			l = append(l, [2]string{a.Nom, a.Dm})
			for _, p := range a.Parts {
				l = append(l, [2]string{a.Nom, p.Dm})
			}
		}
		return l
	}
	var deja [][2]string
	if ancien != nil {
		deja = formules(ancien)
	}
	for _, x := range formules(m) {
		if strings.TrimSpace(x[1]) == "" || slices.ContainsFunc(deja, func(y [2]string) bool { return y[1] == x[1] }) {
			continue
		}
		err := s.reglesCombat().Jeu().Verifier(x[1], des.Degats)
		if precis := des.ErrDe(""); errors.As(err, &precis) {
			return store.ErrValidation{Msg: fmt.Sprintf("Dégâts de « %s » : %v.", x[0], err)}
		} else if err != nil {
			return store.ErrValidation{Msg: fmt.Sprintf("Dégâts illisibles pour « %s » : « %.40s ». Écrivez une formule comme 1d8+2.", x[0], x[1])}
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
