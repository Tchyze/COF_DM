package serveur

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/pack"
	"github.com/Tchyze/cof_dm/internal/store"
)

// Ce que le pack apporte à une feuille (bonus des voies, champs que posent le métier et l'origine), et
// ce qu'un joueur en voit.

// champFiche : le champ de la fiche PJ qui porte le nom d'un élément de ce champ du pack (les champs
// de la fiche ne changent de nom qu'au lot 4 de l'ADR 0001).
var champFiche = map[string]string{"origine": "peuple", "metier": "profil"}

// apportsDe : les bonus permanents des capacités atteintes dans les voies liées à la bibliothèque
// (même ref, sinon même nom ; une voie libre n'en donne aucun), et les champs que posent les éléments
// que désigne la fiche du PJ.
func (s *Serveur) apportsDe(e store.Entite, voies []fiches.Voie) fiches.Apports {
	lu := s.store.Pack()
	var a fiches.Apports
	for _, v := range voies {
		lib := voieLiee(lu.Voies, v)
		if lib == nil {
			continue
		}
		for r := 0; r < v.Rang && r < len(lib.Rangs); r++ {
			for _, b := range lu.Regles.BonusDuRang(lib.Element, r) {
				b.Rang, b.Capacite, b.Voie, b.RangCapa = v.Rang, lib.Rangs[r].Nom, lib.Nom, r+1
				a.Effets = append(a.Effets, b)
			}
		}
	}
	if lu.Pack != nil {
		for _, x := range lu.Pack.Elements() {
			if len(x.Champs) > 0 && designeParFiche(lu.Pack, x, e) {
				if a.Champs == nil {
					a.Champs = map[string]any{}
				}
				maps.Copy(a.Champs, x.Champs)
			}
		}
	}
	return a
}

// designeParFiche : la fiche du PJ porte le nom de cet élément (son métier, son origine).
func designeParFiche(p *pack.Pack, x pack.Element, e store.Entite) bool {
	v, _ := e.Data[champFiche[champPJ(p, x.Type)]].(string)
	return pack.Cle(v) != "" && pack.Cle(v) == pack.Cle(x.Nom)
}

// deriver : la feuille recalculée, avec ce que lui apportent ses voies et la fiche du PJ.
func (s *Serveur) deriver(e store.Entite, f *fiches.Feuille) {
	f.PrendreApports(s.apportsDe(e, f.Voies))
	f.Deriver(niveauDe(e), s.regles())
}

// normaliser valide une feuille reçue ou changée. voies : les siennes.
func (s *Serveur) normaliser(e store.Entite, raw []byte, voies []fiches.Voie) (*fiches.Feuille, error) {
	return fiches.NormaliserFeuille(raw, niveauDe(e), s.regles(), s.apportsDe(e, voies))
}

// ciblesConnues refuse un effet qui vise une valeur ou une ressource que le pack n'a pas ; sans pack,
// rien n'est refusé. deja : les cibles que la fiche portait déjà.
func ciblesConnues(rg *fiches.Regles, eff *modele.Effet, deja map[string]bool) error {
	if eff == nil || !rg.Chiffree() {
		return nil
	}
	for _, b := range eff.Bonus {
		if !rg.CibleConnue(b.Cible) && !deja[b.Cible] {
			return fmt.Errorf("le pack système n'a pas de valeur « %s »", b.Cible)
		}
	}
	for _, i := range append(slices.Clone(eff.Immediat), recurrents(eff)...) {
		if !rg.RessourceConnue(i.Cible) && !deja[i.Cible] {
			return fmt.Errorf("le pack système n'a pas de ressource « %s »", i.Cible)
		}
	}
	return nil
}

func recurrents(e *modele.Effet) []modele.Immediat {
	if e == nil || e.Recurrent == nil {
		return nil
	}
	return []modele.Immediat{*e.Recurrent}
}

// ciblesDe : toutes les cibles et tous les types d'attaque des chiffres d'un objet.
func ciblesDe(c modele.ChiffresObjet) map[string]bool {
	out := map[string]bool{}
	for _, b := range c.Bonus {
		out[b.Cible] = true
	}
	if c.Arme != nil {
		out["attaque."+c.Arme.Type] = true
	}
	if u := c.Utilisation; u != nil && u.Effet != nil {
		for _, b := range u.Effet.Bonus {
			out[b.Cible] = true
		}
		for _, i := range append(slices.Clone(u.Effet.Immediat), recurrents(u.Effet)...) {
			out[i.Cible] = true
		}
	}
	return out
}

// objetConnu refuse sur une fiche « Objet » un chiffre dont le pack n'a pas la valeur, sauf si la
// fiche le portait déjà (avant : ses données ; nil : une fiche neuve).
func (s *Serveur) objetConnu(data, avant map[string]any) error {
	rg := s.regles()
	if data["equipement"] == nil || !rg.Chiffree() {
		return nil
	}
	v, err := modele.NormaliserEquipement(data["equipement"])
	if err != nil {
		return nil // la validation de la fiche le dira
	}
	c, deja := fiches.ChiffresDe(v), ciblesDe(fiches.ChiffresDe(avant["equipement"]))
	for _, b := range c.Bonus {
		if !rg.CibleConnue(b.Cible) && !deja[b.Cible] {
			return fmt.Errorf("Chiffres : le pack système n'a pas de valeur « %s ».", b.Cible)
		}
	}
	if a := c.Arme; a != nil && a.Type != "" && !rg.AttaqueConnue(a.Type) && !deja["attaque."+a.Type] {
		return fmt.Errorf("Chiffres : le pack système n'a pas de type d'attaque « %s ».", a.Type)
	}
	if c.Utilisation != nil {
		if err := ciblesConnues(rg, c.Utilisation.Effet, deja); err != nil {
			return fmt.Errorf("Utilisation : %v.", err)
		}
	}
	return nil
}

// ---------------------------------------------------------------- vue

// reglesDeFeuille : les parties du pack dont l'écran de la feuille se sert (nil : pas de pack).
func reglesDeFeuille(p *pack.Pack) *pack.Pack {
	if p == nil {
		return nil
	}
	x := *p.SansElements()
	x.Combat, x.Creatures, x.Rencontre, x.Jets, x.Listes = nil, nil, nil, nil, nil
	return &x
}

// joueur retire de la vue m de la feuille f tout ce qui montre un champ réservé au MJ, ou une valeur
// dérivée qui en dépend : sa valeur, ses bonus, ses textes, et le détail des valeurs qui le lisent.
func (c caches) joueur(m map[string]any, f *fiches.Feuille, p *pack.Pack) {
	if len(c.champs) == 0 {
		return
	}
	table := func(v any, prefixe string) {
		t, _ := v.(map[string]any)
		for k := range t {
			if c.tue(prefixe + k) {
				delete(t, k)
			}
		}
	}
	table(m["champs"], "champ.")
	table(m["champs_effectifs"], "champ.")
	table(m["divers"], "v.")
	table(m["valeurs"], "")
	table(m["erreurs"], "")
	if l, ok := m["inconnues"].([]string); ok {
		m["inconnues"] = slices.DeleteFunc(l, c.tue)
	}
	liste := func(v any) []any {
		l, _ := v.([]any)
		return slices.DeleteFunc(l, func(x any) bool {
			b, _ := x.(map[string]any)
			s, _ := b["cible"].(string)
			return c.tue(s)
		})
	}
	bonus := func(v any) {
		if x, _ := v.(map[string]any); x["bonus"] != nil {
			x["bonus"] = liste(x["bonus"])
		}
	}
	effetDe := func(x map[string]any) {
		u, _ := x["utilisation"].(map[string]any)
		bonus(u["effet"])
	}
	if e, _ := m["effets"].(map[string]any); e != nil {
		table(e["base"], "")
		table(e["bonus"], "")
		table(e["sources"], "")
		e["detail"] = liste(e["detail"])
	}
	lignes := func(v any, faire func(map[string]any)) {
		l, _ := v.([]any)
		for _, x := range l {
			if y, ok := x.(map[string]any); ok {
				faire(y)
			}
		}
	}
	lignes(m["inventaire"], func(o map[string]any) { bonus(o); effetDe(o) })
	lignes(m["effets_actifs"], func(o map[string]any) { bonus(o) })
	lignes(m["usages"], func(o map[string]any) {
		if x, _ := o["ligne"].(map[string]any); x != nil {
			bonus(x)
			effetDe(x)
		}
		lignes(o["remplaces"], func(y map[string]any) { bonus(y) })
	})
	// le détail des DM nomme la valeur qu'ajoute le type d'attaque
	muets := map[string]bool{}
	for _, a := range p.Attaques {
		muets[a.Cle] = c.cite(a.DegatsPlus)
	}
	lignes(m["attaques"], func(a map[string]any) {
		if t, _ := a["type"].(string); muets[t] {
			delete(a, "dm_detail")
		}
	})
	// de même, le détail des gains d'une montée
	secrets := c.gains(p)
	lignes(m["niveaux"], func(n map[string]any) {
		lignes(n["gains"], func(g map[string]any) {
			if k, _ := g["ressource"].(string); secrets[k] {
				delete(g, "jet")
			}
		})
	})
	if x, ok := m["montee_prevue"].(*fiches.MonteePrevue); ok && x != nil {
		y := *x
		y.Gains = nil
		for _, g := range x.Gains {
			if secrets[g.Ressource] {
				if !g.Demande {
					continue
				}
				g.Formule = ""
			}
			y.Gains = append(y.Gains, g)
		}
		if y.Gains == nil {
			y.Gains = []fiches.GainPrevu{}
		}
		m["montee_prevue"] = &y
	}
}

// gains : les ressources dont un gain de niveau lit un champ réservé.
func (c caches) gains(p *pack.Pack) map[string]bool {
	out := map[string]bool{}
	if p != nil && p.Progression != nil {
		for _, g := range p.Progression.Gains {
			if c.cite(g.Formule) {
				out[strings.TrimSuffix(strings.TrimPrefix(g.Cible, "ressource."), ".max")] = true
			}
		}
	}
	return out
}

// tue : cette valeur (« champ.x », « v.x ») n'est pas montrée aux joueurs.
func (c caches) tue(cible string) bool {
	genre, cle, _ := strings.Cut(cible, ".")
	return (genre == "champ" && c.champs[cle]) || (genre == "v" && c.derivees[cle])
}

// effetVisible : l'effet sans ses bonus sur une valeur réservée (eff ne change pas).
func (c caches) effetVisible(eff *modele.Effet) *modele.Effet {
	if eff == nil || len(c.champs) == 0 || !slices.ContainsFunc(eff.Bonus, func(b modele.BonusEffet) bool { return c.tue(b.Cible) || c.cite(b.Formule) }) {
		return eff
	}
	x := *eff
	x.Bonus = slices.DeleteFunc(slices.Clone(eff.Bonus), func(b modele.BonusEffet) bool { return c.tue(b.Cible) || c.cite(b.Formule) })
	return &x
}

// garderReserves : ce qu'un joueur ne voit pas de sa feuille y reste tel qu'avant quand il l'écrit.
func (c caches) garderReserves(f, avant *fiches.Feuille, neuve *fiches.Feuille) {
	if avant == nil {
		avant = neuve
	}
	for k := range c.champs {
		if v, ok := avant.Champs[k]; ok {
			f.Champs[k] = v
		} else {
			delete(f.Champs, k)
		}
	}
	for k := range c.derivees {
		if v, ok := avant.Divers[k]; ok {
			if f.Divers == nil {
				f.Divers = fiches.Table{}
			}
			f.Divers[k] = v
		} else {
			delete(f.Divers, k)
		}
	}
}
