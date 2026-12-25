package serveur

import (
	"encoding/json"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/pack"
	"github.com/Tchyze/cof_dm/internal/store"
)

// Ce que les joueurs reçoivent du pack. Un champ « mj » ne leur parvient pas, ni par sa valeur dans
// un élément, ni par un bonus, une formule ou un bloc de feuille qui le cite.

// caches : ce qui, d'une feuille, ne se montre pas aux joueurs : les champs réservés au MJ, les
// valeurs dérivées et les compétences qui en dépendent, et tout ce que le pack ne déclare pas (une
// feuille garde les valeurs d'un pack retiré ou remplacé : rien ne dit plus si l'une était réservée).
// La valeur zéro ne cache rien : c'est la vue du MJ.
// Le total d'une ressource ou d'une attaque se montre, même calculé avec un champ réservé, puisqu'il
// faut le connaître pour jouer ; sa formule et son détail, non.
type caches struct {
	joueurs     bool
	champs      map[string]bool
	derivees    map[string]bool
	competences map[string]bool
	groupes     map[string]bool
	// montrees : les valeurs (« champ.x », « v.x », « comp.x », « groupe.x ») que le pack déclare
	montrees map[string]bool
	// types, modes : les types et les modes de dégâts que le pack déclare ; monnaies : les monnaies en
	// vigueur
	types, modes, monnaies map[string]bool
	// noms : les noms des champs et des valeurs réservés, qu'aucun texte envoyé ne doit citer
	noms []string
}

var (
	citeChamp  = regexp.MustCompile(`\bchamp\s*(?:\.\s*([A-Za-z0-9_]+)|\[\s*(?:["']([^"']*)["']\s*\])?)`)
	citeValeur = regexp.MustCompile(`\b(v|comp)\s*(?:\.\s*([A-Za-z0-9_]+)|\[\s*["']([^"']*)["']\s*\])`)
)

// citations : les valeurs que lit une formule (« champ.x », « v.x », « comp.x »). « champ. » : un champ
// dont la clé n'est pas écrite en toutes lettres.
func citations(formules ...string) (l []string) {
	for _, f := range formules {
		for _, m := range citeChamp.FindAllStringSubmatch(f, -1) {
			l = append(l, "champ."+m[1]+m[2])
		}
		for _, m := range citeValeur.FindAllStringSubmatch(f, -1) {
			l = append(l, m[1]+"."+m[2]+m[3])
		}
	}
	return l
}

// cite : la formule lit un champ réservé, ou une valeur qui en dépend. Un accès à un champ dont la
// clé n'est pas écrite en toutes lettres compte pour réservé.
func (c caches) cite(formules ...string) bool {
	return c.joueurs && c.reserve(citations(formules...))
}

func (c caches) reserve(lues []string) bool {
	return slices.ContainsFunc(lues, func(x string) bool {
		if x == "champ." {
			return len(c.champs) > 0 || len(c.montrees) == 0
		}
		return c.tue(x)
	})
}

// tue : cette valeur (« champ.x », « v.x », « comp.x », « groupe.x ») n'est pas montrée aux joueurs.
func (c caches) tue(cible string) bool {
	if !c.joueurs {
		return false
	}
	genre, cle, _ := strings.Cut(cible, ".")
	switch genre {
	case "champ":
		return c.champs[cle] || !c.montrees[cible]
	case "v":
		return c.derivees[cle] || !c.montrees[cible]
	case "comp":
		return c.competences[cle] || !c.montrees[cible]
	case "groupe":
		return c.groupes[cle] || !c.montrees[cible]
	case "monnaie":
		return !c.monnaies[cle]
	case "type_degats":
		return !c.types[cle]
	case "resiste":
		t, m, _ := strings.Cut(cle, ".")
		return !c.types[t] || !c.modes[m]
	}
	return false
}

// nomme : ce texte cite une valeur réservée.
func (c caches) nomme(texte string) bool {
	return slices.ContainsFunc(c.noms, func(n string) bool { return strings.Contains(texte, n) })
}

func champsCaches(p *pack.Pack) caches {
	c := caches{joueurs: true, champs: map[string]bool{}, derivees: map[string]bool{}, competences: map[string]bool{},
		groupes: map[string]bool{}, montrees: map[string]bool{}, types: map[string]bool{}, modes: map[string]bool{}, monnaies: map[string]bool{}}
	for _, k := range pack.ClesMonnaies(p.LesMonnaies()) {
		c.monnaies[k] = true
	}
	if p == nil {
		return c
	}
	reserve := func(noms ...string) {
		for _, n := range noms {
			if n != "" {
				c.noms = append(c.noms, n)
			}
		}
	}
	if p.Combat != nil {
		for _, x := range p.Combat.TypesDegats {
			c.types[x.Cle] = true
		}
		for _, x := range p.Combat.ModesDegats {
			c.modes[x.Cle] = true
		}
	}
	for _, x := range p.Champs {
		c.montrees["champ."+x.Cle] = true
		if x.MJ {
			c.champs[x.Cle] = true
			reserve(x.Nom, "champ."+x.Cle)
		}
	}
	for _, x := range p.Derivees {
		c.montrees["v."+x.Cle] = true
	}
	for _, x := range p.Competences {
		c.montrees["comp."+x.Cle] = true
	}
	for _, x := range p.Groupes {
		c.montrees["groupe."+x.Cle] = true
	}
	// ce que lit chaque formule, relevé une fois : le tour se refait tant qu'il trouve du nouveau
	lues, basees := make([][]string, len(p.Derivees)), make([][]string, len(p.Competences))
	for i, d := range p.Derivees {
		lues[i] = citations(d.Formule, d.Si)
	}
	for i, x := range p.Competences {
		basees[i] = citations(x.Base)
	}
	for encore := true; encore; {
		encore = false
		for i, d := range p.Derivees {
			if !c.derivees[d.Cle] && c.reserve(lues[i]) {
				c.derivees[d.Cle], encore = true, true
				reserve(d.Nom, d.Abrege, "v."+d.Cle)
			}
		}
		for i, x := range p.Competences {
			if !c.competences[x.Cle] && c.reserve(basees[i]) {
				c.competences[x.Cle], encore = true, true
				reserve(x.Nom, "comp."+x.Cle)
			}
		}
	}
	for _, x := range p.Groupes {
		if len(x.Cibles) > 0 && !slices.ContainsFunc(x.Cibles, func(k string) bool { return !c.tue(k) }) {
			c.groupes[x.Cle] = true
			reserve(x.Nom)
		}
	}
	return c
}

// filtrePack : ce qui se tait d'un pack et ce que les joueurs en reçoivent, calculés une fois.
type filtrePack struct {
	pack   *pack.Pack
	caches caches
	vue    *pack.Pack
}

// filtre : le filtre de ce pack. Le store donne un nouveau *pack.Pack après chaque import, changement,
// retrait ou synchronisation, et ne modifie jamais celui qu'il a donné : le filtre gardé vaut pour ce
// pack-là, reconnu à son adresse, et ne sert jamais à un autre. Personne ne modifie ce qu'il rend.
func (s *Serveur) filtre(p *pack.Pack) *filtrePack {
	s.filtreMu.Lock()
	defer s.filtreMu.Unlock()
	if s.filtreLu == nil || s.filtreLu.pack != p {
		c := champsCaches(p)
		s.filtreLu = &filtrePack{pack: p, caches: c, vue: packPourJoueurs(p, c)}
	}
	return s.filtreLu
}

// cachesDe : ce qui, de ce pack, ne se montre pas aux joueurs.
func (s *Serveur) cachesDe(p *pack.Pack) caches { return s.filtre(p).caches }

func packPourJoueurs(p *pack.Pack, c caches) *pack.Pack {
	if p == nil {
		return nil
	}
	out := &pack.Pack{Format: p.Format, Version: p.Version, Cle: p.Cle, Titre: p.Titre, Termes: p.Termes,
		Symboles: p.Symboles, Des: p.Des,
		Caracteristiques: p.Caracteristiques, CompetencesLibres: p.CompetencesLibres,
		ValeursArme: p.ValeursArme, Emplacements: p.Emplacements, Monnaies: p.Monnaies, Textes: p.Textes}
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
		if !c.competences[x.Cle] {
			out.Competences = append(out.Competences, x)
		}
	}
	for _, x := range p.Derivees {
		if !c.derivees[x.Cle] {
			out.Derivees = append(out.Derivees, x)
		}
	}
	for _, x := range p.Attaques {
		// ce que vise l'attaque, ce qu'on lui oppose et ce que le jet ajoute aux dégâts ne servent qu'au
		// combat, que mène le MJ
		x.Contre, x.Defenses, x.DegatsJet, x.Tables = "", nil, "", nil
		x.Ressource, x.RessourceSi, x.Encaissement, x.Effets = "", nil, nil, nil
		if c.cite(x.Bonus) {
			x.Bonus = ""
		}
		if c.cite(x.DegatsPlus) {
			x.DegatsPlus = ""
		}
		out.Attaques = append(out.Attaques, x)
	}
	for _, x := range p.Tests { // un test sur les compétences, sans aucune à montrer, ne se lance pas
		if x.Sur != "competences" || len(out.Competences) > 0 || p.CompetencesLibres {
			out.Tests = append(out.Tests, x)
		}
	}
	for _, x := range p.Tables { // des tables qui leur sont montrées, ce qui se lit
		if x.Joueurs {
			t := pack.TableTirage{Cle: x.Cle, Nom: x.Nom, Des: x.Des, Joueurs: true}
			for _, l := range x.Lignes {
				t.Lignes = append(t.Lignes, pack.LigneTable{De: l.De, A: l.A, Texte: l.Texte})
			}
			out.Tables = append(out.Tables, t)
		}
	}
	for _, x := range p.Groupes {
		if x.Cibles = slices.DeleteFunc(slices.Clone(x.Cibles), c.tue); len(x.Cibles) > 0 {
			out.Groupes = append(out.Groupes, x)
		}
	}
	for _, x := range p.Repos {
		x.Cout, x.Rend = c.formules(x.Cout), c.formules(x.Rend)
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
	out.Combat = degatsDuPack(p, true)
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

// feuille : la mise en page sans les blocs, les clés ni les titres réservés.
func (c caches) feuille(f *pack.Feuille) *pack.Feuille {
	if f == nil || len(c.champs) == 0 {
		return f
	}
	reserve := func(bloc, k string) bool {
		switch bloc {
		case "champs":
			return c.champs[k]
		case "derivees":
			return c.derivees[k]
		case "competences":
			return c.competences[k]
		case "ressources", "caracteristiques", "attaques":
			return false
		}
		return c.champs[k] || c.derivees[k] || c.competences[k]
	}
	titre := func(t string) string {
		if c.nomme(t) {
			return ""
		}
		return t
	}
	filtrer := func(l []pack.Bloc) []pack.Bloc {
		blocs := []pack.Bloc{}
		for _, b := range l {
			if c.champs[b.Champ] {
				continue
			}
			if len(b.Cles) > 0 {
				b.Cles = slices.DeleteFunc(slices.Clone(b.Cles), func(k string) bool { return reserve(b.Bloc, k) })
				if len(b.Cles) == 0 {
					continue
				}
			}
			b.Titre = titre(b.Titre)
			blocs = append(blocs, b)
		}
		return blocs
	}
	out := &pack.Feuille{Masques: filtrer(f.Masques)}
	for _, page := range f.Pages {
		n := pack.Page{Titre: titre(page.Titre), Colonnes: [][]pack.Bloc{}}
		for _, col := range page.Colonnes {
			n.Colonnes = append(n.Colonnes, filtrer(col))
		}
		out.Pages = append(out.Pages, n)
	}
	return out
}

// element : une copie de l'élément sans rien de réservé (l'original, gardé en mémoire, ne change pas).
func (c caches) element(e pack.Element) pack.Element {
	var x pack.Element
	data, err := json.Marshal(e)
	if err != nil || json.Unmarshal(data, &x) != nil {
		return pack.Element{ID: e.ID, Type: e.Type, Nom: e.Nom}
	}
	if c.joueurs {
		x.Extra, x.Recu = "", "" // d'où vient un élément ne regarde que le MJ
	}
	maps.DeleteFunc(x.Champs, func(k string, _ any) bool { return c.tue("champ." + k) })
	bonus := func(l []pack.Bonus) []pack.Bonus {
		return slices.DeleteFunc(l, func(b pack.Bonus) bool {
			// les clés d'une résistance ne sont pas des formules : « resiste.v.x » ne cite rien
			if _, _, resiste := modele.CibleResistance(b.Cible); resiste {
				return c.cite(b.Valeur)
			}
			return c.tue(b.Cible) || c.cite(b.Cible, b.Valeur)
		})
	}
	for i := range x.Rangs {
		r := &x.Rangs[i]
		r.Bonus = bonus(r.Bonus)
		if a := r.Action; a != nil {
			if c.joueurs { // la zone, sa sauvegarde et sa difficulté ne servent qu'au combat, que mène le MJ
				a.Zone = nil
			}
			if c.cite(a.Degats) {
				a.Degats = ""
			}
			if c.cite(a.Soin) {
				a.Soin = ""
			}
			for k := range a.Parts {
				if c.cite(a.Parts[k].Dm) {
					a.Parts[k].Dm = ""
				}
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
	if p != nil {
		m["regles"] = s.filtre(p).vue
	}
	c := s.cachesDe(p)
	c.joueur(m, p)
	m["utilisables"] = s.utilisables(&f, c)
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
