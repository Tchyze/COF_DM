package combat

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/Tchyze/cof_dm/internal/formules"
)

// Le PJ dont la feuille n'a pas tout ce que demande le pack (importé après elle) : il se bat quand même,
// et une formule qui lit ce qu'il n'a pas est refusée en le nommant, au lieu de compter 0. Sans sa vie, il
// n'entre pas (internal/serveur, ficheCombat).

// valeursLues : les valeurs d'un jet en cours, telles qu'elles se rangent, inconnues comprises.
type valeursLues map[string]any

func (v *valeursLues) UnmarshalJSON(raw []byte) error {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return err
	}
	for k, x := range m {
		if o, ok := x.(map[string]any); ok {
			t, _ := o["inconnue"].(string)
			m[k] = formules.Inconnue(t)
		}
	}
	*v = m
	return nil
}

// Inconnue : cette valeur de c, sous son nom dans une formule, n'est pas connue.
func (c *Combattant) Inconnue(nom string) bool {
	if r, ok := strings.CutSuffix(nom, ".actuel"); ok {
		nom = r + ".max"
	}
	return slices.Contains(c.Inconnues, nom)
}

// connaitre : le MJ vient de donner cette valeur dans le combat.
func (c *Combattant) connaitre(nom string) {
	c.Inconnues = slices.DeleteFunc(slices.Clone(c.Inconnues), func(k string) bool { return k == nom })
	saisie := strings.TrimSuffix(nom, ".max")
	c.ASaisir = slices.DeleteFunc(slices.Clone(c.ASaisir), func(x Nomme) bool { return x.Cle == saisie })
	if len(c.Inconnues) == 0 {
		c.ASaisir = nil
	}
}

// aSaisir : ce que répond une formule qui lit cette valeur inconnue de c.
func (rg *Regles) aSaisir(c *Combattant, nom string) formules.Inconnue {
	quoi := ""
	if r, ok := strings.CutPrefix(nom, "ressource."); ok {
		quoi = rg.nomRessource(strings.TrimSuffix(strings.TrimSuffix(r, ".max"), ".actuel"))
	} else {
		quoi = rg.Nom(nom)
	}
	var noms []string
	for _, x := range c.ASaisir {
		noms = append(noms, x.Nom)
	}
	return formules.Inconnue(fmt.Sprintf("%s manque à %s : à saisir sur sa feuille (%s)", quoi, c.Nom, strings.Join(noms, ", ")))
}

// exiger refuse si l'une de ces valeurs de c n'est pas connue.
func (st *Etat) exiger(c *Combattant, noms ...string) error {
	for _, n := range noms {
		if c.Inconnue(n) {
			return refusDuJet(st.rg.aSaisir(c, n))
		}
	}
	return nil
}

// completer : ce que la feuille complétée fait connaître à c. Ce qu'un effet du combat y ajoutait déjà
// reste ; la vie, elle, était connue. Rend les noms qui ne le sont plus.
func (c *Combattant) completer(apres FicheCombat) (connues []string) {
	for _, k := range c.Inconnues {
		if !slices.Contains(apres.Inconnues, k) {
			connues = append(connues, k)
		}
	}
	for _, k := range connues {
		if t, ok := strings.CutPrefix(k, "attaque."); ok {
			for _, a := range apres.Attaques {
				if a.Type == t {
					c.Attaques = append(slices.Clone(c.Attaques), a)
				}
			}
			continue
		}
		if r, ok := strings.CutPrefix(k, "ressource."); ok {
			r = strings.TrimSuffix(r, ".max")
			if x, ok := apres.Ressources[r]; ok {
				x.Max += c.Ressources[r].Max
				x.Actuel += c.Ressources[r].Actuel
				c.Ressources[r] = x.borner()
			}
			continue
		}
		if v, ok := apres.Valeurs[k]; ok {
			c.Valeurs[k] += v
		}
	}
	c.Inconnues = slices.DeleteFunc(slices.Clone(c.Inconnues), func(k string) bool { return slices.Contains(connues, k) })
	c.ASaisir = slices.DeleteFunc(slices.Clone(c.ASaisir), func(x Nomme) bool {
		return len(c.Inconnues) == 0 || !slices.ContainsFunc(apres.ASaisir, func(y Nomme) bool { return y.Cle == x.Cle })
	})
	return connues
}
