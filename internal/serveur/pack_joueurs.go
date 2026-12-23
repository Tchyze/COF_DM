package serveur

import (
	"encoding/json"
	"net/http"
	"regexp"
	"slices"

	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/pack"
	"github.com/Tchyze/cof_dm/internal/store"
)

// Ce que les joueurs reçoivent du pack. Un champ « mj » ne leur parvient pas, ni par sa valeur dans
// un élément, ni par un bonus, une formule ou un bloc de feuille qui le cite.

// caches : les clés des champs réservés au MJ, et des valeurs dérivées qui en dépendent.
type caches struct {
	champs   map[string]bool
	derivees map[string]bool
}

var (
	citeChamp  = regexp.MustCompile(`\bchamp\s*(?:\.\s*([A-Za-z0-9_]+)|\[\s*(?:["']([^"']*)["']\s*\])?)`)
	citeValeur = regexp.MustCompile(`\bv\s*(?:\.\s*([A-Za-z0-9_]+)|\[\s*["']([^"']*)["']\s*\])`)
)

// cite : la formule lit un champ réservé, ou une valeur qui en dépend. Un accès à un champ dont la
// clé n'est pas écrite en toutes lettres compte pour réservé.
func (c caches) cite(formules ...string) bool {
	if len(c.champs) == 0 {
		return false
	}
	for _, f := range formules {
		for _, m := range citeChamp.FindAllStringSubmatch(f, -1) {
			if k := m[1] + m[2]; k == "" || c.champs[k] {
				return true
			}
		}
		for _, m := range citeValeur.FindAllStringSubmatch(f, -1) {
			if c.derivees[m[1]+m[2]] {
				return true
			}
		}
	}
	return false
}

func champsCaches(p *pack.Pack) caches {
	c := caches{champs: map[string]bool{}, derivees: map[string]bool{}}
	if p == nil {
		return c
	}
	for _, x := range p.Champs {
		if x.MJ {
			c.champs[x.Cle] = true
		}
	}
	for encore := true; encore; {
		encore = false
		for _, d := range p.Derivees {
			if !c.derivees[d.Cle] && c.cite(d.Formule, d.Si) {
				c.derivees[d.Cle], encore = true, true
			}
		}
	}
	return c
}

func packPourJoueurs(p *pack.Pack) *pack.Pack {
	if p == nil {
		return nil
	}
	c := champsCaches(p)
	out := &pack.Pack{Format: p.Format, Version: p.Version, Cle: p.Cle, Titre: p.Titre, Termes: p.Termes,
		Caracteristiques: p.Caracteristiques, CompetencesLibres: p.CompetencesLibres,
		Emplacements: p.Emplacements, Monnaies: p.Monnaies, Textes: p.Textes}
	for _, x := range p.Champs {
		if !x.MJ {
			out.Champs = append(out.Champs, x)
		}
	}
	for _, x := range p.Ressources {
		if c.cite(x.Max) {
			x.Max = ""
		}
		out.Ressources = append(out.Ressources, x)
	}
	for _, x := range p.Competences {
		if c.cite(x.Base) {
			x.Base = ""
		}
		out.Competences = append(out.Competences, x)
	}
	for _, x := range p.Derivees {
		if !c.derivees[x.Cle] {
			out.Derivees = append(out.Derivees, x)
		}
	}
	for _, x := range p.Attaques {
		if c.cite(x.Bonus) {
			x.Bonus = ""
		}
		if c.cite(x.DegatsPlus) {
			x.DegatsPlus = ""
		}
		out.Attaques = append(out.Attaques, x)
	}
	for _, x := range p.Groupes {
		if x.Cibles = slices.DeleteFunc(slices.Clone(x.Cibles), c.tue); len(x.Cibles) > 0 {
			out.Groupes = append(out.Groupes, x)
		}
	}
	for _, x := range p.Repos {
		x.Cout, x.Rend = c.formules(x.Cout), c.formules(x.Rend)
		if c.tue(x.De) {
			x.De = ""
		}
		out.Repos = append(out.Repos, x)
	}
	if p.Progression != nil {
		x := *p.Progression
		x.Gains = slices.DeleteFunc(slices.Clone(x.Gains), func(g pack.Gain) bool { return c.cite(g.Formule) && g.De == "" })
		for i := range x.Gains {
			if c.cite(x.Gains[i].Formule) {
				x.Gains[i].Formule = ""
			}
		}
		if c.cite(x.CoutRang) {
			x.CoutRang = ""
		}
		if c.cite(x.RangPermis) {
			x.RangPermis = ""
		}
		out.Progression = &x
	}
	out.Feuille = c.feuille(p.Feuille)
	if p.Parcours != nil && len(p.Parcours.Types) > 0 {
		out.Parcours = &pack.Parcours{Types: p.Parcours.Types}
	}
	return out
}

// formules : ces formules, vides pour celles qui lisent une valeur réservée.
func (c caches) formules(t map[string]string) map[string]string {
	if len(t) == 0 || len(c.champs) == 0 {
		return t
	}
	out := map[string]string{}
	for k, f := range t {
		if c.cite(f) {
			f = ""
		}
		out[k] = f
	}
	return out
}

// feuille : la mise en page sans les blocs ni les clés réservés.
func (c caches) feuille(f *pack.Feuille) *pack.Feuille {
	if f == nil || len(c.champs) == 0 {
		return f
	}
	out := &pack.Feuille{}
	for _, page := range f.Pages {
		n := pack.Page{Titre: page.Titre, Colonnes: [][]pack.Bloc{}}
		for _, col := range page.Colonnes {
			blocs := []pack.Bloc{}
			for _, b := range col {
				if c.champs[b.Champ] {
					continue
				}
				if len(b.Cles) > 0 {
					b.Cles = slices.DeleteFunc(slices.Clone(b.Cles), func(k string) bool { return c.champs[k] || c.derivees[k] })
					if len(b.Cles) == 0 {
						continue
					}
				}
				blocs = append(blocs, b)
			}
			n.Colonnes = append(n.Colonnes, blocs)
		}
		out.Pages = append(out.Pages, n)
	}
	return out
}

// element : une copie de l'élément sans rien de réservé (l'original, gardé en mémoire, ne change pas).
func (c caches) element(e pack.Element) pack.Element {
	if len(c.champs) == 0 {
		return e
	}
	var x pack.Element
	data, err := json.Marshal(e)
	if err != nil || json.Unmarshal(data, &x) != nil {
		return pack.Element{ID: e.ID, Type: e.Type, Nom: e.Nom}
	}
	for k := range c.champs {
		delete(x.Champs, k)
	}
	bonus := func(l []pack.Bonus) []pack.Bonus {
		return slices.DeleteFunc(l, func(b pack.Bonus) bool {
			return c.tue(b.Cible) || c.cite(b.Cible, b.Valeur)
		})
	}
	for i := range x.Rangs {
		r := &x.Rangs[i]
		r.Bonus = bonus(r.Bonus)
		if a := r.Action; a != nil {
			if c.cite(a.Degats) {
				a.Degats = ""
			}
			if c.cite(a.Soin) {
				a.Soin = ""
			}
		}
		if f := r.Effet; f != nil {
			f.Bonus = bonus(f.Bonus)
			f.Immediat = slices.DeleteFunc(f.Immediat, func(i pack.Immediat) bool { return c.cite(i.Formule) })
			if f.Recurrent != nil && c.cite(f.Recurrent.Formule) {
				f.Recurrent = nil
			}
		}
	}
	return x
}

// vueFeuilleJoueur : la feuille telle qu'elle part chez un joueur (compte ou page des joueurs).
func (s *Serveur) vueFeuilleJoueur(e store.Entite, f fiches.Feuille, modifie float64, existe bool) map[string]any {
	m := s.vueFeuille(e, f, modifie, existe)
	p := s.store.Pack().Pack
	if p == nil {
		return m
	}
	m["regles"] = packPourJoueurs(p)
	if c := champsCaches(p); len(c.champs) > 0 {
		c.joueur(m, &f, p)
		m["utilisables"] = s.utilisables(&f, c)
	}
	return m
}

// nomEtat : un état de combat tel que l'écran « Mes voies » le reçoit.
type nomEtat struct {
	Cle string `json:"cle"`
	Nom string `json:"nom"`
}

// etatsDesPJ : les états que citent les voies (et autres éléments) des PJ de qui demande : ceux de
// son compte, ou sur la page des joueurs ceux qu'elle laisse choisir.
func (s *Serveur) etatsDesPJ(r *http.Request) []nomEtat {
	out := []nomEtat{}
	p := s.store.Pack().Pack
	if p == nil || p.Combat == nil || len(p.Combat.Etats) == 0 {
		return out
	}
	_, restreint := s.pjDuCompte(r)
	liste, err := s.store.Lister(store.Filtre{Type: "pj"})
	if err != nil {
		return out
	}
	cites := map[string]bool{}
	for _, x := range liste {
		e, err := s.store.Lire(x.ID)
		if err != nil || e.Archive || (restreint && !s.aJoue(r, e)) {
			continue
		}
		v, err := s.parcoursDuPJ(e)
		if err != nil {
			continue
		}
		elements, _ := v["elements"].([]pack.Element)
		for _, el := range elements {
			for _, rang := range el.Rangs {
				if rang.Action != nil {
					cites[rang.Action.Etat] = true
				}
			}
		}
	}
	for _, e := range p.Combat.Etats {
		if cites[e.Cle] {
			out = append(out, nomEtat{e.Cle, e.Nom})
		}
	}
	return out
}
