package combat

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/formules"
	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// Types de dégâts, résistances et vulnérabilités (projet 21). Une attaque a sa part principale et des
// parts en plus, chacune avec son type ; chaque part subit les modes que la cible oppose à son type, puis
// la somme est réduite une fois (combat.reduction). Sans type ni part, rien ne change.

// PartSubie : une part de dégâts, telle que le MJ la voit. Sans Apres, elle attend les dés de la table.
type PartSubie struct {
	TypeDegats string         `json:"type_degats,omitempty"`
	Nom        string         `json:"nom,omitempty"` // le nom du type
	Dm         string         `json:"dm,omitempty"`
	Principale bool           `json:"principale,omitempty"`
	ALancer    string         `json:"a_lancer,omitempty"` // vrais dés que le palier relance : ce que la table lance
	Des        string         `json:"des,omitempty"`      // le détail des dés, ou le total saisi
	Brut       *int           `json:"brut,omitempty"`
	Modes      []ModeApplique `json:"modes,omitempty"`
	Apres      *int           `json:"apres,omitempty"`
}

// ModeApplique : ce qu'un mode a fait d'une part.
type ModeApplique struct {
	Mode   string `json:"mode"`
	Nom    string `json:"nom"`
	Valeur int    `json:"valeur"`
	Avant  int    `json:"avant"`
	Apres  int    `json:"apres"`
}

func typeEffectif(t string) string {
	if t == modele.SansType {
		return ""
	}
	return t
}

// degatsDemandes : le type et les parts d'un coup : ceux de l'arme, ce qu'en dit la capacité employée,
// puis ce que le MJ envoie. dm : les dégâts principaux retenus.
func (st *Etat) degatsDemandes(c *Combattant, p Action, dm, typ string, parts []modele.PartDegats) (string, []modele.PartDegats, error) {
	if x, ok := c.active(p.Capacite); p.Capacite != "" && ok && x.Action != nil {
		a := x.Action
		if strings.TrimSpace(a.Degats) != "" {
			typ, parts = a.TypeDegats, a.Parts
			if strings.TrimSpace(dm) == "" { // le MJ a retiré les dégâts de la capacité
				parts = nil
			}
		} else {
			if a.TypeDegats != "" {
				typ = a.TypeDegats
			}
			parts = append(slices.Clone(parts), a.Parts...)
		}
	}
	if p.TypeDegats == nil && p.Parts == nil {
		return typ, parts, nil
	}
	// ce que l'arme ou la capacité avait déjà passe, même si le pack ne l'a plus
	deja := []string{"", modele.SansType, typ}
	for _, x := range parts {
		deja = append(deja, x.TypeDegats)
	}
	if p.TypeDegats != nil {
		typ = *p.TypeDegats
	}
	if p.Parts != nil {
		parts = slices.Clone(*p.Parts)
	}
	if err := modele.VerifierParts(typ, parts); err != nil {
		return "", nil, ErrAction("Dégâts. " + err.Error() + ".")
	}
	for _, x := range append([]modele.PartDegats{{TypeDegats: typ}}, parts...) {
		if _, ok := st.rg.Pack.TypeDegats(x.TypeDegats); !ok && !slices.Contains(deja, x.TypeDegats) {
			return "", nil, ErrAction(fmt.Sprintf("Dégâts. Le pack système n'a pas le type « %s ».", x.TypeDegats))
		}
	}
	return typ, parts, nil
}

// typee : le coup a un type ou des parts.
func (r *Resultat) typee() bool { return r.TypeDegats != "" || len(r.Parts) > 0 }

// partsDuCoup : la part principale (absente quand l'attaque n'a que des parts), puis les autres.
func (st *Etat) partsDuCoup(typ, dm string, plus int, parts []modele.PartDegats) []PartSubie {
	var out []PartSubie
	ajouter := func(t, dm string, principale bool) {
		x := PartSubie{TypeDegats: typeEffectif(t), Dm: dm, Principale: principale}
		if d, ok := st.rg.Pack.TypeDegats(x.TypeDegats); ok {
			x.Nom = d.Nom
		} else if x.TypeDegats != "" {
			x.Nom = x.TypeDegats + " (inconnu)"
		}
		out = append(out, x)
	}
	if strings.TrimSpace(dm) != "" || plus != 0 || len(parts) == 0 {
		ajouter(typ, dm, true)
	}
	for _, p := range parts {
		ajouter(p.TypeDegats, p.Dm, false)
	}
	return out
}

// resistances : celles de c, effets du combat et états compris (ceux de la feuille d'un PJ y sont
// déjà). Un même mode sur un même type ne compte qu'une fois, avec la plus grande valeur.
func (st *Etat) resistances(c *Combattant) []modele.Resistance {
	sources := slices.Clone(c.Resistances)
	ajouter := func(cible string, v int) {
		if t, m, ok := modele.CibleResistance(cible); ok {
			sources = append(sources, modele.Resistance{Type: t, Mode: m, Valeur: v})
		}
	}
	for _, e := range c.Effets {
		if !e.Feuille {
			for _, b := range e.Bonus {
				ajouter(b.Cible, b.Valeur)
			}
		}
	}
	for _, nom := range st.etatsTries(c) {
		e, i := st.rg.etat(nom)
		for j, b := range e.Bonus {
			if f := st.rg.prog.Formule(fmt.Sprintf("combat.etats.%d.bonus.%d.valeur", i, j)); f != nil {
				if n, err := f.Entier(st.contexte(c)); err == nil {
					ajouter(b.Cible, n)
				}
			}
		}
	}
	return st.rg.Pack.Resistances(sources)
}

// subir applique à une part de brut points les modes de son type, dans l'ordre du pack.
func (st *Etat) subir(x *PartSubie, resistances []modele.Resistance, brut int) error {
	brut = max(-formules.ResultatMax, min(brut, formules.ResultatMax)) // une somme de parts ne déborde pas
	n := brut
	x.Brut = &brut
	if x.TypeDegats != "" && st.rg.Pack.Combat != nil {
		for i, m := range st.rg.Pack.Combat.ModesDegats {
			k := slices.IndexFunc(resistances, func(r modele.Resistance) bool { return r.Type == x.TypeDegats && r.Mode == m.Cle })
			f := st.rg.prog.Formule(fmt.Sprintf("combat.modes_degats.%d.formule", i))
			if k < 0 || f == nil {
				continue
			}
			v := resistances[k].Valeur
			apres, err := f.Entier(formules.Contexte{Valeurs: map[string]any{"degats": n, "valeur": v}})
			if err != nil {
				return refusDuJet(err)
			}
			apres = max(0, apres)
			x.Modes = append(x.Modes, ModeApplique{Mode: m.Cle, Nom: m.Nom, Valeur: v, Avant: n, Apres: apres})
			n = apres
		}
	}
	x.Apres = &n
	return nil
}

// texteParts : le détail pour le MJ (« Braise 1d6[4] = 4, Fragile → 8 ; … »).
func texteParts(l []PartSubie) string {
	var out []string
	for _, x := range l {
		nom := x.Nom
		if nom == "" {
			nom = "sans type"
		}
		s := nom + " " + x.Des
		if x.Brut != nil && x.Des != strconv.Itoa(*x.Brut) {
			s += " = " + strconv.Itoa(*x.Brut)
		}
		for _, m := range x.Modes {
			s += ", " + m.Nom
			if m.Valeur != 0 {
				s += " " + strconv.Itoa(m.Valeur)
			}
			s += " → " + strconv.Itoa(m.Apres)
		}
		out = append(out, s)
	}
	return strings.Join(out, " ; ")
}

// lancerParts : chaque part est lancée, multipliée comme le dit le verdict, augmentée (principale : de ce
// que donne le jet), puis subit les modes de son type ; total : leur somme.
func (st *Etat) lancerParts(l []PartSubie, cible *Combattant, d *pack.Degats, plus, des int, detailDes string) (total int, err error) {
	res := st.resistances(cible)
	for i := range l {
		x := &l[i]
		brut, detail := 0, "0"
		if strings.TrimSpace(x.Dm) != "" {
			j, err := lancerDm(st.rg.jeu(), x.Dm, doser(d, x.Principale), st.de(De))
			if err != nil {
				return 0, err
			}
			brut, detail = j.Total, j.Detail
		}
		if x.Principale {
			brut, detail = plusDes(brut, des, detail, detailDes)
			brut, detail = plusJet(brut, plus, detail)
		}
		x.Des = strings.TrimPrefix(detail, "+ ")
		if err := st.subir(x, res, brut); err != nil {
			return 0, err
		}
		total += *x.Apres
	}
	return total, nil
}

// saisirParts : les totaux annoncés à la table, part par part. Un critique qui porte sur le total
// multiplie chaque part.
func (st *Etat) saisirParts(l []PartSubie, cible *Combattant, valeurs []int, facteur, plus, des int, detailDes string) (total int, err error) {
	res := st.resistances(cible)
	for i := range l {
		x, v := &l[i], valeurs[i]
		brut, detail := v, strconv.Itoa(v)
		if facteur > 1 {
			brut, detail = facteur*v, fmt.Sprintf("(%d) × %d", v, facteur)
		}
		if x.Principale {
			brut, detail = plusDes(brut, des, detail, detailDes)
			brut, detail = plusJet(brut, plus, detail)
		}
		x.Des = detail
		if err := st.subir(x, res, brut); err != nil {
			return 0, err
		}
		total += *x.Apres
	}
	return total, nil
}

// garderDegats : une ligne d'attaque que l'écran renvoie sans « type_degats », « parts » ou « valeurs_arme » les garde.
func garderDegats(recues []fiches.Attaque, brut []map[string]json.RawMessage, avant []fiches.Attaque) error {
	for i := range recues {
		a := &recues[i]
		j := i // la même ligne d'abord : deux attaques peuvent porter le même nom
		if i >= len(avant) || avant[i].Nom != a.Nom {
			if j = memeAttaque(avant, recues, i); j < 0 && len(avant) == len(recues) {
				j = i
			}
		}
		if j >= 0 {
			if _, ok := brut[i]["type_degats"]; !ok {
				a.TypeDegats = avant[j].TypeDegats
			}
			if _, ok := brut[i]["parts"]; !ok {
				a.Parts = avant[j].Parts
			}
			if _, ok := brut[i]["valeurs_arme"]; !ok {
				a.ValeursArme = avant[j].ValeursArme
			}
		}
		if _, ok := brut[i]["zone"]; !ok && j >= 0 {
			a.Zone = avant[j].Zone
		}
		if err := modele.VerifierParts(a.TypeDegats, a.Parts); err != nil {
			return ErrAction(fmt.Sprintf("« %s » : %v.", a.Nom, err))
		}
		if err := modele.VerifierValeursArme(a.ValeursArme); err != nil {
			return ErrAction(fmt.Sprintf("« %s » : %v.", a.Nom, err))
		}
		if e := a.Zone.Verifier(); e != nil {
			return ErrAction(fmt.Sprintf("« %s » : zone.%v.", a.Nom, e))
		}
	}
	return nil
}
