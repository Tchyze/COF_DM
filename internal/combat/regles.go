package combat

import (
	"errors"
	"fmt"
	"github.com/Tchyze/cof_dm/internal/des"
	"slices"
	"strings"
	"sync"

	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/formules"
	"github.com/Tchyze/cof_dm/internal/jets"
	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// Regles : ce que le combat lit d'un pack système, compilé. Partagées entre les lecteurs : rien ne les
// modifie. Le combat ne connaît aucune clé du jeu : attaques, valeurs, ressources, jets et états
// viennent tous d'ici.
type Regles struct {
	vueFaite sync.Once
	vue      Vue
	Pack     *pack.Pack
	prog     *pack.Programmes
	jets     map[string]*jets.Jet
	place    map[string]int // « attaque.x », « ressource.x », « champ.x », « carac.x », « v.x », « etat.<nom> »
	vie      string
	suivi    []string // ressources du combat, sans la vie
	lus      []string // les valeurs d'un combattant que lisent les formules du combat, sans att. ni cible.
	// valeurs : parmi elles, celles d'un combattant sans feuille (les lignes d'attaque portent déjà la
	// leur)
	valeurs []string
	// libre : les règles ne disent pas quelles caractéristiques existent ; toutes les clés sont permises
	libre bool
	// minimal : le pack ne dit rien du combat, qui prend celui du pack minimal
	minimal bool
	// difficulte : de quoi compiler la difficulté d'une zone (voir compilerDifficulte)
	difficulteFaite sync.Once
	difficulte      func(string) (*formules.Formule, error)
}

var minimales = sync.OnceValue(func() *Regles {
	rg, err := compiler(pack.Minimal())
	if err != nil {
		panic("pack minimal : " + err.Error()) // fichier embarqué, essayé par les tests
	}
	rg.libre, rg.minimal = true, true
	return rg
})

// NouvellesRegles : les règles du combat de ce pack. Sans pack, ou avec un pack qui ne décrit ni combat
// ni feuille : celles du pack minimal embarqué.
func NouvellesRegles(p *pack.Pack) (*Regles, error) {
	if p == nil || (p.Combat == nil && !p.AUneFeuille()) {
		return minimales(), nil
	}
	if p.Combat == nil {
		if rg := completer(p); rg != nil {
			return rg, nil
		}
	}
	return compiler(p)
}

// completer : un pack qui a une feuille mais rien sur le combat prend le combat du pack minimal, si sa
// feuille a de quoi le jouer (nil : elle ne l'a pas).
func completer(p *pack.Pack) *Regles {
	m := pack.Minimal()
	c := *m.Combat
	connue := func(k string) bool {
		return slices.ContainsFunc(p.Ressources, func(r pack.Ressource) bool { return r.Cle == k })
	}
	garder := func(l []string) []string {
		return slices.DeleteFunc(slices.Clone(l), func(k string) bool { return !connue(k) })
	}
	c.Ressources, c.Afficheur = garder(c.Ressources), garder(c.Afficheur)
	q := *p
	q.Jets = slices.Clone(p.Jets)
	for _, j := range m.Jets {
		if !slices.ContainsFunc(q.Jets, func(x pack.Jet) bool { return x.Cle == j.Cle }) {
			q.Jets = append(q.Jets, j)
		}
	}
	for _, reduction := range []string{c.Reduction, ""} {
		essai := c
		essai.Reduction = reduction
		q.Combat = &essai
		if rg, err := compiler(&q); err == nil {
			rg.minimal = true
			return rg
		}
	}
	return nil
}

func compiler(p *pack.Pack) (*Regles, error) {
	prog, err := p.Compiler()
	if err != nil {
		return nil, err
	}
	rg := &Regles{Pack: p, prog: prog, libre: len(p.Caracteristiques) == 0, jets: jets.Preparer(p, prog), place: map[string]int{}, suivi: p.RessourcesCombat()}
	for i, x := range p.Attaques {
		rg.place["attaque."+x.Cle] = i
	}
	for i, x := range p.Ressources {
		rg.place["ressource."+x.Cle] = i
		if x.Role == pack.RoleVie {
			rg.vie = x.Cle
		}
	}
	for i, x := range p.Champs {
		rg.place["champ."+x.Cle] = i
	}
	for i, x := range p.Caracteristiques {
		rg.place["carac."+x.Cle] = i
	}
	for i, x := range p.Derivees {
		rg.place["v."+x.Cle] = i
	}
	for i, x := range p.Competences {
		rg.place["comp."+x.Cle] = i
	}
	if p.Combat != nil {
		for _, x := range p.Combat.Pertes { // suivie même si le pack ne la met pas dans combat.ressources
			if x.Ressource != rg.vie && !slices.Contains(rg.suivi, x.Ressource) {
				rg.suivi = append(slices.Clone(rg.suivi), x.Ressource)
			}
		}
		for i, x := range p.Combat.Etats {
			if _, ok := rg.place["etat."+x.Nom]; !ok {
				rg.place["etat."+x.Nom] = i
			}
		}
	}
	for _, l := range [][]pack.EffetJet{p.EffetsDesJets(), p.EffetsDesTables(), p.EffetsDesCoups()} {
		for _, x := range l { // une jauge qu'un jet, une table ou une attaque change est suivie
			if x.Ressource != "" && x.Ressource != rg.vie && !slices.Contains(rg.suivi, x.Ressource) {
				rg.suivi = append(slices.Clone(rg.suivi), x.Ressource)
			}
		}
	}
	rg.lus = deFiche(prog.Noms("attaques.", "jets.", "combat.", "tables."))
	if slices.ContainsFunc(p.Tests, func(t pack.Test) bool { return t.Sur == "competences" }) {
		for _, x := range p.Competences {
			if n := "comp." + x.Cle; !slices.Contains(rg.lus, n) {
				rg.lus = append(rg.lus, n)
			}
		}
	}
	for _, l := range [][]string{prog.Noms("combat.initiative"), rg.contres(), prog.Noms("combat.reduction"), prog.Noms("jets."),
		rg.lusParDegatsJet(), prog.Noms("combat.sauvegardes."), prog.Noms("combat.pertes."), prog.Noms("tables."), rg.lusParCoups()} {
		for _, n := range deFiche(l) {
			if !strings.HasPrefix(n, "ressource.") && n != "niveau" && !slices.Contains(rg.valeurs, n) && rg.entiere(n) {
				rg.valeurs = append(rg.valeurs, n)
			}
		}
	}
	// les difficultés des zones de capacités : ce qu'elles lisent d'une feuille suit le combattant
	for _, e := range p.Elements() {
		for _, r := range e.Rangs {
			if r.Action == nil || r.Action.Zone == nil || r.Action.Zone.Difficulte == "" {
				continue
			}
			if f, err := rg.compilerDifficulte(r.Action.Zone.Difficulte); err == nil {
				for _, n := range deFiche(f.Noms()) {
					if !slices.Contains(rg.lus, n) {
						rg.lus = append(rg.lus, n)
					}
				}
			}
		}
	}
	return rg, nil
}

func (rg *Regles) contres() []string {
	var out []string
	for i := range rg.Pack.Attaques {
		out = append(out, rg.prog.Noms(fmt.Sprintf("attaques.%d.contre", i))...)
		out = append(out, rg.prog.Noms(fmt.Sprintf("attaques.%d.defenses.", i))...)
	}
	return out
}

func (rg *Regles) lusParDegatsJet() []string {
	var out []string
	for i := range rg.Pack.Attaques {
		out = append(out, rg.prog.Noms(fmt.Sprintf("attaques.%d.degats_jet", i))...)
	}
	return out
}

// lusParCoups : ce que lisent la jauge visée, l'encaissement et les effets des attaques.
func (rg *Regles) lusParCoups() []string {
	var out []string
	for i := range rg.Pack.Attaques {
		out = append(out, rg.prog.Noms(fmt.Sprintf("attaques.%d.ressource_si.", i), fmt.Sprintf("attaques.%d.encaissement.", i), fmt.Sprintf("attaques.%d.effets.", i))...)
	}
	return out
}

// deFiche : parmi ces noms, ceux qui désignent une valeur d'un combattant, sans att. ni cible.
func deFiche(noms []string) []string {
	var out []string
	for _, n := range noms {
		n = strings.TrimPrefix(strings.TrimPrefix(n, "att."), "cible.")
		genre, _, groupe := strings.Cut(n, ".")
		if (groupe && slices.Contains([]string{"carac", "mod", "comp", "v", "champ", "ressource"}, genre)) || n == "niveau" {
			if !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
	}
	return out
}

// entiere : la valeur est un nombre (un champ peut être un texte ou une coche).
func (rg *Regles) entiere(n string) bool {
	if i, ok := rg.place[n]; ok && strings.HasPrefix(n, "champ.") {
		return rg.Pack.Champs[i].Genre == "nombre"
	}
	return true
}

// Lues : les valeurs d'une feuille que le combat lit, sous leur nom dans une formule.
func (rg *Regles) Lues() []string { return rg.lus }

// Valeurs : celles que porte un combattant sans feuille (monstre, PNJ, saisie libre), dans l'ordre où
// les montrer.
func (rg *Regles) Valeurs() []string { return rg.valeurs }

// Ressources : celles que le combat suit, sans la vie.
func (rg *Regles) Ressources() []string { return rg.suivi }

// De : le nombre de faces du dé que lance une attaque (0 : le pack ne le dit pas d'avance).
func (rg *Regles) De() int {
	for _, a := range rg.Pack.Attaques {
		if j := rg.jets[a.Jet]; j != nil {
			if n, err := j.Faces(jets.Demande{Valeurs: map[string]any{}}); err == nil {
				return n
			}
		}
	}
	return 0
}

// Vie : la clé de la ressource de vie (vide : aucune).
func (rg *Regles) Vie() string { return rg.vie }

// Attaque : le type d'attaque de cette clé ; nil : le pack ne l'a pas.
func (rg *Regles) Attaque(cle string) *pack.Attaque {
	if i, ok := rg.place["attaque."+cle]; ok {
		return &rg.Pack.Attaques[i]
	}
	return nil
}

// NonGerees : les types d'attaque que le combat refuse, et pourquoi.
func (rg *Regles) NonGerees() []string {
	var out []string
	for i, a := range rg.Pack.Attaques {
		p := "aucun jet"
		if j := rg.jets[a.Jet]; j != nil {
			p = ""
			if rg.prog.Formule(fmt.Sprintf("attaques.%d.contre", i)) == nil && slices.Contains(rg.nomsDuJet(a.Jet), "defense") {
				p = "le pack ne dit pas ce qu'elle vise"
			}
		}
		if p != "" {
			out = append(out, a.Nom+" ("+p+")")
		}
	}
	return out
}

func court(abrege, nom, cle string) string {
	for _, s := range []string{abrege, nom} {
		if s != "" {
			return s
		}
	}
	return cle
}

// nomRessource : son nom court, pour le journal (« PV »).
func (rg *Regles) nomRessource(cle string) string {
	if i, ok := rg.place["ressource."+cle]; ok {
		return court(rg.Pack.Ressources[i].Abrege, rg.Pack.Ressources[i].Nom, cle)
	}
	return cle
}

// Nom : le nom court d'une valeur.
func (rg *Regles) Nom(cle string) string {
	i, ok := rg.place[cle]
	_, k, _ := strings.Cut(cle, ".")
	switch {
	case !ok:
	case strings.HasPrefix(cle, "v."):
		return court(rg.Pack.Derivees[i].Abrege, rg.Pack.Derivees[i].Nom, k)
	case strings.HasPrefix(cle, "champ."):
		return court("", rg.Pack.Champs[i].Nom, k)
	case strings.HasPrefix(cle, "comp."):
		return court("", rg.Pack.Competences[i].Nom, k)
	case strings.HasPrefix(cle, "carac."):
		return court(rg.Pack.Caracteristiques[i].Abrege, rg.Pack.Caracteristiques[i].Nom, k)
	}
	if n, ok := strings.CutPrefix(cle, "mod."); ok {
		return rg.Nom("carac." + n)
	}
	return k
}

// nomCarac : son nom court ; faux : ce n'est pas une caractéristique des règles.
func (rg *Regles) nomCarac(cle string) (string, bool) {
	if _, ok := rg.place["carac."+cle]; ok {
		return rg.Nom("carac." + cle), true
	}
	return strings.ToUpper(cle), rg.libre && cle != ""
}

// etat : les effets d'un état ; celui que les règles ne connaissent pas (saisie libre) n'en a aucun.
func (rg *Regles) etat(nom string) (pack.Etat, int) {
	if i, ok := rg.place["etat."+nom]; ok {
		return rg.Pack.Combat.Etats[i], i
	}
	n := 0
	if rg.Pack.Combat != nil {
		n = len(rg.Pack.Combat.Etats)
	}
	return pack.Etat{Nom: nom}, n
}

func (rg *Regles) budget() [][]string {
	if rg.Pack.Combat == nil {
		return nil
	}
	return rg.Pack.Combat.Budget
}

// cibles : les valeurs qu'une cible change : elle-même, ou celles de son groupe.
func (rg *Regles) cibles(c string) []string {
	if k, ok := strings.CutPrefix(c, "groupe."); ok {
		for _, g := range rg.Pack.Groupes {
			if g.Cle == k {
				return g.Cibles
			}
		}
	}
	return []string{c}
}

// ---------------------------------------------------------------- valeurs d'un combattant

// Compteur : une ressource d'un combattant. Max 0 : il n'en a pas.
type Compteur struct {
	Actuel int `json:"actuel"`
	Max    int `json:"max"`
}

func (k Compteur) borner() Compteur {
	k.Max = max(0, k.Max)
	k.Actuel = max(0, min(k.Max, k.Actuel))
	return k
}

// compteur : la ressource cle de c, la vie comprise.
func (st *Etat) compteur(c *Combattant, cle string) Compteur {
	if cle == st.rg.vie {
		return Compteur{Actuel: c.Pv, Max: c.PvMax}
	}
	return c.Ressources[cle]
}

func (st *Etat) poserCompteur(c *Combattant, cle string, k Compteur) {
	if cle == st.rg.vie {
		c.PvMax = max(1, k.Max)
		c.Pv = max(0, min(c.PvMax, k.Actuel))
		return
	}
	if c.Ressources == nil {
		c.Ressources = map[string]Compteur{}
	}
	c.Ressources[cle] = k.borner()
}

func (rg *Regles) suivie(cle string) bool {
	return cle != "" && (cle == rg.vie || slices.Contains(rg.suivi, cle))
}

type bonusEtat struct {
	cible    string
	n        int
	inconnue formules.Inconnue // il lit une valeur que la feuille n'a pas : ce qu'il vise n'est pas connu non plus
}

// bonusEtats : ce que les états de c ajoutent à ses valeurs.
func (st *Etat) bonusEtats(c *Combattant) []bonusEtat {
	var out []bonusEtat
	var ctx formules.Contexte
	for _, nom := range st.etatsTries(c) {
		e, i := st.rg.etat(nom)
		for j, b := range e.Bonus {
			if ctx.Valeurs == nil {
				ctx = st.contexte(c)
			}
			f := st.rg.prog.Formule(fmt.Sprintf("combat.etats.%d.bonus.%d.valeur", i, j))
			if f == nil {
				continue
			}
			n, err := f.Entier(ctx)
			var manque formules.Inconnue
			if errors.As(err, &manque) {
				for _, k := range st.rg.cibles(b.Cible) {
					out = append(out, bonusEtat{cible: k, inconnue: manque})
				}
				continue
			}
			if err != nil || n == 0 {
				continue // une formule impossible ici (division par zéro) ne donne rien
			}
			for _, k := range st.rg.cibles(b.Cible) {
				out = append(out, bonusEtat{cible: k, n: n})
			}
		}
	}
	return out
}

// brutes : les valeurs de c que lisent les formules, sans ses états.
func (st *Etat) brutes(c *Combattant) map[string]any { return st.brutesDe(c, st.rg.lus) }

func (st *Etat) brutesDe(c *Combattant, noms []string) map[string]any {
	m := make(map[string]any, len(noms)+2)
	for _, n := range noms {
		if c.Inconnue(n) {
			m[n] = st.rg.aSaisir(c, n)
			continue
		}
		if k, ok := strings.CutPrefix(n, "ressource."); ok {
			if r, ok := strings.CutSuffix(k, ".max"); ok {
				m[n] = st.compteur(c, r).Max
			} else {
				m[n] = st.compteur(c, strings.TrimSuffix(k, ".actuel")).Actuel
			}
			continue
		}
		if !st.rg.entiere(n) {
			var defaut any = ""
			if st.rg.Pack.Champs[st.rg.place[n]].Genre == "coche" {
				defaut = false
			}
			if v, ok := c.Textes[n]; ok {
				defaut = v
			}
			m[n] = defaut
			continue
		}
		m[n] = c.Valeurs[n]
	}
	m["niveau"], m["rang"] = c.Valeurs["niveau"], 0
	return m
}

// contexte : ce que lisent les formules qui portent sur c seul, sans ses états.
func (st *Etat) contexte(c *Combattant) formules.Contexte {
	return formules.Contexte{Valeurs: st.brutes(c), ModDe: st.rg.modDe(c)}
}

func (rg *Regles) modDe(c *Combattant) func(string) (int, error) {
	return func(cle string) (int, error) {
		if c.Inconnue("mod." + cle) {
			return 0, rg.aSaisir(c, "mod."+cle)
		}
		return c.Valeurs["mod."+cle], nil
	}
}

// effectives : les mêmes, avec ses états. Un état qui change une valeur ne change qu'elle, et le
// modificateur quand c'est une caractéristique.
func (st *Etat) effectives(c *Combattant) map[string]any { return st.effectivesDe(c, st.rg.lus) }

func (st *Etat) effectivesDe(c *Combattant, noms []string) map[string]any {
	m := st.brutesDe(c, noms)
	for _, b := range st.bonusEtats(c) {
		if b.inconnue != "" {
			for _, k := range []string{b.cible, strings.Replace(b.cible, "carac.", "mod.", 1)} {
				if _, ok := m[k].(int); ok {
					m[k] = b.inconnue
				}
			}
			continue
		}
		if v, ok := m[b.cible].(int); ok {
			m[b.cible] = v + b.n
		}
		if k, ok := strings.CutPrefix(b.cible, "carac."); ok {
			if v, ok := m["mod."+k].(int); ok {
				m["mod."+k] = v + st.rg.ecartMod(c, k, b.n)
			}
		}
	}
	return m
}

// mod : le modificateur de base d'une caractéristique ; elle-même quand le pack ne lui en donne pas.
func (rg *Regles) mod(c *Combattant, k string) int {
	if v, ok := c.Valeurs["mod."+k]; ok {
		return v
	}
	if i, ok := rg.place["carac."+k]; ok && rg.Pack.Caracteristiques[i].Mod != "" {
		return 0
	}
	return c.Valeurs["carac."+k]
}

// ecartMod : ce que n points de plus dans une caractéristique changent à son modificateur.
func (rg *Regles) ecartMod(c *Combattant, k string, n int) int {
	i, ok := rg.place["carac."+k]
	if !ok || rg.Pack.Caracteristiques[i].Mod == "" {
		return n
	}
	f := rg.prog.Formule(fmt.Sprintf("caracteristiques.%d.mod", i))
	base, connue := c.Valeurs["carac."+k]
	if f == nil || !connue { // un monstre n'a que le modificateur
		return 0
	}
	un, err1 := f.Entier(formules.Contexte{Valeurs: map[string]any{"valeur": base}})
	deux, err2 := f.Entier(formules.Contexte{Valeurs: map[string]any{"valeur": base + n}})
	if err1 != nil || err2 != nil {
		return 0
	}
	return deux - un
}

// ecartAttaque : ce que ces bonus changent au bonus d'une attaque avec cette arme.
func (st *Etat) ecartAttaque(c *Combattant, atk fiches.Attaque, l []bonusEtat) int {
	i, ok := st.rg.place["attaque."+atk.Type]
	if !ok || len(l) == 0 {
		return 0
	}
	f := st.rg.prog.Formule(fmt.Sprintf("attaques.%d.bonus", i))
	if f == nil {
		return 0
	}
	v := map[string]any{}
	for k, x := range st.brutes(c) {
		v[k], v["att."+k], v["cible."+k] = x, x, x
	}
	st.rg.Pack.LireArme(atk.ValeursArme, v)
	ctx := formules.Contexte{Valeurs: v, ModDe: st.rg.modDe(c)}
	avant, err1 := f.Entier(ctx)
	for _, b := range l {
		for _, k := range []string{b.cible, "att." + b.cible} {
			if x, ok := v[k].(int); ok {
				v[k] = x + b.n
			}
		}
	}
	apres, err2 := f.Entier(ctx)
	if err1 != nil || err2 != nil {
		return 0
	}
	return apres - avant
}

// viseAttaque : le bonus d'une attaque de ce type lit cette valeur.
func (rg *Regles) viseAttaque(type_, cible string) bool {
	i, ok := rg.place["attaque."+type_]
	return ok && slices.Contains(deFiche(rg.prog.Noms(fmt.Sprintf("attaques.%d.bonus", i))), cible)
}

// plancher : la plus petite valeur permise (un champ du pack peut en avoir une).
func (rg *Regles) plancher(cible string) (int, bool) {
	if i, ok := rg.place[cible]; ok && strings.HasPrefix(cible, "champ.") && rg.Pack.Champs[i].Min != nil {
		return *rg.Pack.Champs[i].Min, true
	}
	return 0, false
}

// ---------------------------------------------------------------- cibles des effets

// Cibles : ce qu'un effet porté par le combat peut changer, dans l'ordre d'affichage. Une
// caractéristique n'y est pas : un PNJ ou un monstre n'en a que le modificateur ; le bonus se met sur
// ce qu'elle change. Un groupe du pack y vaut par les valeurs qu'il vise.
func (rg *Regles) Cibles() []string {
	var out []string
	if rg.vie != "" {
		out = append(out, "ressource."+rg.vie+".max")
	}
	for _, k := range rg.suivi {
		out = append(out, "ressource."+k+".max")
	}
	for _, n := range rg.valeurs {
		if strings.HasPrefix(n, "v.") || strings.HasPrefix(n, "champ.") {
			out = append(out, n)
		}
	}
	for i := range rg.Pack.Attaques {
		for _, n := range deFiche(rg.prog.Noms(fmt.Sprintf("attaques.%d.bonus", i))) {
			if strings.HasPrefix(n, "v.") && !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
	}
	out = append(out, "degats")
	for _, a := range rg.Pack.Attaques {
		out = append(out, "degats."+a.Cle)
	}
	return append(out, "arme.attaque", "arme.degats")
}

// ciblesDe : les valeurs que change un bonus ; faux si le combat ne sait pas en tenir compte.
func (rg *Regles) ciblesDe(b fiches.BonusActif) ([]string, bool) {
	l := b.Vise
	if len(l) == 0 {
		l = rg.cibles(b.Cible)
	}
	permises := rg.Cibles()
	for _, c := range l {
		// les résistances ne sont pas dans Cibles : type et mode se combinent à l'écran
		if t, m, ok := modele.CibleResistance(c); ok && rg.Pack.ResistanceConnue(t, m) {
			continue
		}
		if !slices.Contains(permises, c) {
			return nil, false
		}
	}
	return l, true
}

// BonusApplicable : le combat sait appliquer ce bonus à un combattant sans feuille.
func (rg *Regles) BonusApplicable(b fiches.BonusActif) bool { _, ok := rg.ciblesDe(b); return ok }

func surArme(cible string) bool { return strings.HasPrefix(cible, "arme.") }

func surDegats(cible string) bool {
	return cible == "degats" || cible == "arme.degats" || strings.HasPrefix(cible, "degats.")
}

// Jeu : les dés du pack, que toute formule peut lancer.
func (rg *Regles) Jeu() *des.Jeu { return rg.jeu() }

func (rg *Regles) jeu() *des.Jeu { return rg.prog.Jeu() }
