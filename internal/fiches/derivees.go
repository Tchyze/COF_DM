package fiches

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/Tchyze/cof_dm/internal/formules"
	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// Valeurs calculées d'une feuille. Le pack système dit lesquelles et comment (caractéristiques,
// ressources, compétences, champs, valeurs dérivées, attaques) ; ce fichier empile les bonus et
// évalue les formules. Chaque valeur porte le nom qu'elle a dans une formule : « carac.x », « mod.x »,
// « comp.x », « champ.x », « v.x », « ressource.x.max ».

// Table : une valeur par clé.
type Table map[string]int

// Regles : un pack et ses formules compilées, tels que la feuille les lit. Partagées entre les
// lecteurs : rien ne les modifie. nil : l'univers n'a pas de pack ; les chiffres d'une feuille
// restent alors ceux qui sont rangés.
type Regles struct {
	Pack  *pack.Pack
	prog  *pack.Programmes
	place map[string]int // « carac.x », « ressource.x », « champ.x », « comp.x », « v.x », « attaque.x » → place dans sa section
	// bonifiees : les ressources dont une capacité du pack peut relever le maximum
	bonifiees map[string]bool
	groupes   map[string][]string
	origines  []string
	// critMax : la plus grande valeur du « critique sur » d'une feuille, le maximum du dé des jets
	// du pack qui lisent « crit » (1000 si aucun, ou si ses faces sont une formule)
	critMax int
}

// NouvellesRegles compile le pack (nil : pas de règles).
func NouvellesRegles(p *pack.Pack) (*Regles, error) {
	if p == nil {
		return nil, nil
	}
	prog, err := p.Compiler()
	if err != nil {
		return nil, err
	}
	rg := &Regles{Pack: p, prog: prog, place: map[string]int{}, bonifiees: map[string]bool{}, groupes: map[string][]string{}}
	for i, x := range p.Caracteristiques {
		rg.place["carac."+x.Cle] = i
	}
	for i, x := range p.Ressources {
		rg.place["ressource."+x.Cle] = i
	}
	for i, x := range p.Champs {
		rg.place["champ."+x.Cle] = i
	}
	for i, x := range p.Competences {
		rg.place["comp."+x.Cle] = i
	}
	for i, x := range p.Derivees {
		rg.place["v."+x.Cle] = i
	}
	for i, x := range p.Attaques {
		rg.place["attaque."+x.Cle] = i
	}
	for _, x := range p.Groupes {
		rg.groupes["groupe."+x.Cle] = x.Cibles
	}
	rg.critMax = critMax(p, prog)
	if p.Parcours != nil {
		for _, t := range p.Parcours.Types {
			if t.Origine {
				rg.origines = append(rg.origines, t.Cle)
			}
		}
	}
	for _, e := range p.Elements() {
		for _, r := range e.Rangs {
			for _, b := range r.Bonus {
				if k, ok := ressourceDe(b.Cible); ok {
					rg.bonifiees[k] = true
				}
			}
		}
	}
	return rg, nil
}

// Chiffree : le pack décrit une feuille chiffrée. Sans cela, rien ne se calcule.
func (rg *Regles) Chiffree() bool { return rg != nil && rg.Pack.AUneFeuille() }

// NomCible : le nom en clair d'une cible.
func (rg *Regles) NomCible(c string) string {
	if rg == nil {
		return (*pack.Pack)(nil).NomCible(c)
	}
	return rg.Pack.NomCible(c)
}

// NiveauMax : le niveau que les règles ne dépassent pas (0 : aucun).
func (rg *Regles) NiveauMax() int {
	if rg == nil || rg.Pack.Progression == nil {
		return 0
	}
	return rg.Pack.Progression.NiveauMax
}

func (rg *Regles) emplacements() []pack.Emplacement {
	if rg == nil {
		return pack.EmplacementsParDefaut
	}
	return rg.Pack.LesEmplacements()
}

// Vie : la clé de la ressource de rôle « vie » ("" : aucune).
func (rg *Regles) Vie() string {
	if rg != nil {
		for _, r := range rg.Pack.Ressources {
			if r.Role == pack.RoleVie {
				return r.Cle
			}
		}
	}
	return ""
}

// CibleConnue : le pack a cette cible (bonus permanent ou temporaire).
func (rg *Regles) CibleConnue(c string) bool {
	if rg == nil {
		return false
	}
	if _, ok := rg.groupes[c]; ok || c == "crit" || c == "degats" || c == "arme.attaque" || c == "arme.degats" {
		return true
	}
	if t, m, ok := modele.CibleResistance(c); ok {
		return rg.Pack.ResistanceConnue(t, m)
	}
	if k, ok := strings.CutPrefix(c, "degats."); ok {
		_, ok = rg.place["attaque."+k]
		return ok
	}
	if k, ok := ressourceDe(c); ok {
		_, ok = rg.place["ressource."+k]
		return ok
	}
	i, ok := rg.place[c]
	if ok && strings.HasPrefix(c, "champ.") {
		return rg.Pack.Champs[i].Genre == "nombre"
	}
	return ok && !strings.HasPrefix(c, "ressource.") && !strings.HasPrefix(c, "attaque.")
}

// RessourceConnue : le pack a cette ressource.
func (rg *Regles) RessourceConnue(k string) bool {
	if rg == nil {
		return false
	}
	_, ok := rg.place["ressource."+k]
	return ok
}

// AttaqueConnue : le pack a ce type d'attaque.
func (rg *Regles) AttaqueConnue(k string) bool {
	if rg == nil {
		return false
	}
	_, ok := rg.place["attaque."+k]
	return ok
}

// Cibles : les valeurs qu'une cible change : elle-même, ou celles de son groupe.
func (rg *Regles) Cibles(c string) []string {
	if rg != nil {
		if l, ok := rg.groupes[c]; ok {
			return l
		}
	}
	return []string{c}
}

// ressourceDe : « ressource.x.max » → x.
func ressourceDe(cible string) (string, bool) {
	k, ok := strings.CutPrefix(cible, "ressource.")
	if !ok {
		return "", false
	}
	return strings.CutSuffix(k, ".max")
}

// BonusDuRang : les bonus permanents du rang r (à partir de 0) de l'élément n du pack.
func (rg *Regles) BonusDuRang(n, r int) []EffetVoie {
	if rg == nil || n >= len(rg.Pack.Elements()) || r >= len(rg.Pack.Elements()[n].Rangs) {
		return nil
	}
	var out []EffetVoie
	for i, b := range rg.Pack.Elements()[n].Rangs[r].Bonus {
		out = append(out, EffetVoie{Cible: b.Cible, formule: rg.prog.Formule(fmt.Sprintf("parcours.elements.%d.rangs.%d.bonus.%d.valeur", n, r, i))})
	}
	return out
}

// typeVoie : le type de parcours d'une voie de la feuille, par son origine (nil : aucun).
func (rg *Regles) typeVoie(origine string) *pack.TypeParcours {
	if rg != nil && rg.Pack.Parcours != nil {
		for i, t := range rg.Pack.Parcours.Types {
			if t.Cle == origine {
				return &rg.Pack.Parcours.Types[i]
			}
		}
	}
	return nil
}

// rangMax : le rang le plus haut d'une voie de cette origine ; fixe : le pack le dit.
func (rg *Regles) rangMax(origine string) (n int, fixe bool) {
	if t := rg.typeVoie(origine); t != nil {
		n = t.RangMax
	} else if rg != nil && rg.Pack.Parcours != nil {
		for _, t := range rg.Pack.Parcours.Types {
			if t.ChampPJ == "" {
				n = max(n, t.RangMax)
			}
		}
	}
	if n == 0 {
		return pack.RangsMax, false
	}
	return n, true
}

// ---------------------------------------------------------------- calcul

// contexte : ce que lisent les formules de la feuille.
type contexte map[string]any

func (c contexte) evaluer() formules.Contexte {
	return formules.Contexte{Valeurs: c, ModDe: func(cle string) (int, error) {
		if cle == "" {
			return 0, nil
		}
		if n, ok := c["mod."+cle].(int); ok {
			return n, nil
		}
		return 0, fmt.Errorf("caractéristique « %s » inconnue", cle)
	}}
}

// entier évalue une formule ; une erreur (division par zéro…) vaut 0 et se note dans erreurs.
func (c contexte) entier(f *formules.Formule, nom string, erreurs map[string]string) int {
	if f == nil {
		return 0
	}
	n, err := f.Entier(c.evaluer())
	if err != nil {
		if erreurs != nil {
			erreurs[nom] = err.Error()
		}
		return 0
	}
	return n
}

// champ : la valeur d'un champ : celle de la feuille, sinon celle que pose un élément du PJ (son
// métier, son origine), sinon celle du pack.
func (f *Feuille) champ(c pack.Champ) any {
	for _, v := range []any{f.Champs[c.Cle], f.apports.Champs[c.Cle], c.Defaut} {
		if v = valeurChamp(c.Genre, v); v != nil {
			return v
		}
	}
	return map[string]any{"nombre": 0, "coche": false}[c.Genre]
}

// valeurChamp : la valeur, dans le type de son genre ; nil si elle n'y convient pas.
func valeurChamp(genre string, v any) any {
	switch x := v.(type) {
	case int:
		if genre == "nombre" {
			return x
		}
	case float64:
		if genre == "nombre" && x == float64(int(x)) {
			return int(x)
		}
	case bool:
		if genre == "coche" {
			return x
		}
	case string:
		if genre != "nombre" && genre != "coche" {
			return x
		}
	}
	return nil
}

// Champ : la valeur effective du champ de cette clé, sans les bonus (nil : le pack ne l'a pas).
func (f *Feuille) Champ(rg *Regles, cle string) any {
	if rg != nil {
		if i, ok := rg.place["champ."+cle]; ok {
			c := rg.Pack.Champs[i]
			if v := f.champ(c); v != nil {
				return v
			}
			return ""
		}
	}
	return nil
}

// texteChamp : le texte de « champ.<clé> ».
func (f *Feuille) texteChamp(rg *Regles, ref string) string {
	s, _ := f.Champ(rg, strings.TrimPrefix(ref, "champ.")).(string)
	return s
}

// entrees : le contexte avant tout calcul : niveau, caractéristiques, modificateurs et champs, avec
// les bonus donnés ; inconnus : les valeurs dont un bonus ne se calcule pas (a_saisir.go).
func (f *Feuille) entrees(niveau int, rg *Regles, bonus Table, inconnus map[string]bool, erreurs map[string]string) contexte {
	c := contexte{"niveau": niveau, "rang": 0, cleManque: f.manques(rg, inconnus)}
	for _, x := range rg.Pack.Caracteristiques {
		c["carac."+x.Cle] = f.Carac[x.Cle] + bonus["carac."+x.Cle]
	}
	f.modificateurs(rg, c, erreurs)
	for _, x := range rg.Pack.Champs {
		v := f.champ(x)
		switch n := v.(type) {
		case int:
			v = n + bonus["champ."+x.Cle]
		case nil:
			v = ""
		}
		c["champ."+x.Cle] = v
	}
	return c
}

func (f *Feuille) modificateurs(rg *Regles, c contexte, erreurs map[string]string) {
	for i, x := range rg.Pack.Caracteristiques {
		if m := rg.prog.Formule(fmt.Sprintf("caracteristiques.%d.mod", i)); m != nil {
			e := erreurs
			if c.manque()["mod."+x.Cle] {
				e = nil
			}
			c["mod."+x.Cle] = contexte{"valeur": c["carac."+x.Cle]}.entier(m, "mod."+x.Cle, e)
		}
	}
}

// calculer : toutes les valeurs de la feuille avec les bonus donnés ; une valeur dérivée dont la
// condition est fausse est absente.
func (f *Feuille) calculer(niveau int, rg *Regles, bonus Table, inconnus map[string]bool) (contexte, map[string]string) {
	erreurs := map[string]string{}
	c := f.entrees(niveau, rg, bonus, inconnus, erreurs)
	absentes := []string{}
	actuel := func(cle string, max int) {
		n := max
		if a := f.Ressources[cle].Actuel; a != nil {
			n = *a
		} else if c.manque()["ressource."+cle+".max"] {
			c.manque()["ressource."+cle+".actuel"] = true
		}
		c["ressource."+cle+".max"], c["ressource."+cle+".actuel"] = max, n
	}
	competence := func(i int) {
		x := rg.Pack.Competences[i]
		s := f.Competences[x.Cle]
		n := bonus["comp."+x.Cle]
		switch x.Saisie {
		case "coche":
			c["saisie"] = 0
			if s.Coche {
				c["saisie"] = 1
			}
		case "points":
			n += s.Points
		}
		c["comp."+x.Cle] = n + c.calculee(rg.prog.Formule(fmt.Sprintf("competences.%d.base", i)), "comp."+x.Cle, erreurs)
	}
	for _, x := range rg.Pack.Ressources {
		if x.Max == "" {
			actuel(x.Cle, f.Ressources[x.Cle].Max+bonus["ressource."+x.Cle+".max"])
		}
	}
	for i, x := range rg.Pack.Competences {
		if x.Base == "" {
			competence(i)
		}
	}
	for _, nom := range rg.prog.Ordre {
		genre, cle, _ := strings.Cut(nom, ".")
		switch genre {
		case "comp":
			competence(rg.place[nom])
		case "ressource":
			k := strings.TrimSuffix(cle, ".max")
			i := rg.place["ressource."+k]
			actuel(k, c.calculee(rg.prog.Formule(fmt.Sprintf("ressources.%d.max", i)), nom, erreurs)+bonus[nom])
		case "v":
			i := rg.place[nom]
			c[nom] = 0
			if si := rg.prog.Formule(fmt.Sprintf("derivees.%d.si", i)); si != nil {
				if c.depend(si) {
					c.manque()[nom] = true
					continue
				}
				if ok, err := si.Booleen(c.evaluer()); err != nil || !ok {
					absentes = append(absentes, nom)
					continue
				}
			}
			n := c.calculee(rg.prog.Formule(fmt.Sprintf("derivees.%d.formule", i)), nom, erreurs)
			if rg.Pack.Derivees[i].Divers {
				n += f.Divers[cle]
			}
			c[nom] = n + bonus[nom]
		}
	}
	delete(c, "saisie")
	c["absentes"] = absentes
	return c, erreurs
}

func (c contexte) absente(nom string) bool {
	l, _ := c["absentes"].([]string)
	return slices.Contains(l, nom)
}

// table : les valeurs numériques, sans celles qui sont absentes ou inconnues ni les entrées qui ne se montrent pas.
func (c contexte) table() Table {
	t := Table{}
	for k, v := range c {
		if n, ok := v.(int); ok && k != "niveau" && k != "rang" && !strings.HasSuffix(k, ".actuel") && !c.absente(k) && !c.manque()[k] {
			t[k] = n
		}
	}
	return t
}

// valeur d'un bonus : un nombre, ou la formule d'une capacité.
func (e EffetVoie) valeur(c contexte) int {
	if e.formule == nil {
		return e.Valeur
	}
	c["rang"] = e.Rang
	return c.entier(e.formule, e.Cible, nil)
}

// resoudre : ce que valent les bonus de la feuille, par valeur changée, et leur détail. Ceux des
// caractéristiques d'abord, avec les modificateurs sans bonus ; puis ceux des champs, avec les
// caractéristiques changées ; puis les autres. Le détail garde les caractéristiques en tête, le reste
// dans l'ordre reçu. inconnus : les cibles dont un bonus dépend de ce qui reste à saisir.
func (f *Feuille) resoudre(niveau int, rg *Regles) (bonus Table, detail []EffetDetail, inconnus map[string]bool) {
	tous := append(append(slices.Clone(f.apports.Effets), f.effetsObjets()...), f.effetsTemporaires()...)
	tous = slices.DeleteFunc(tous, func(e EffetVoie) bool { return !rg.CibleConnue(e.Cible) })
	bonus, inconnus = Table{}, map[string]bool{}
	valeurs := make([]int, len(tous))
	passe := func(e EffetVoie) int {
		switch {
		case strings.HasPrefix(e.Cible, "carac."):
			return 0
		case strings.HasPrefix(e.Cible, "champ."):
			return 1
		}
		return 2
	}
	for n := range 3 {
		c := f.entrees(niveau, rg, bonus, inconnus, nil)
		for i, e := range tous {
			if passe(e) != n {
				continue
			}
			if c.depend(e.formule) {
				for _, k := range rg.Cibles(e.Cible) {
					inconnus[k] = true
				}
				continue // il ne vaut rien tant que ce qu'il lit manque
			}
			valeurs[i] = e.valeur(c)
		}
		for i, e := range tous {
			if passe(e) == n {
				for _, k := range rg.Cibles(e.Cible) {
					bonus[k] += valeurs[i]
				}
			}
		}
	}
	detail = []EffetDetail{}
	for _, tete := range []bool{true, false} {
		for i, e := range tous {
			if (passe(e) == 0) == tete {
				detail = append(detail, EffetDetail{Cible: e.Cible, Valeur: valeurs[i], Capacite: e.Capacite, Voie: e.Voie, Rang: e.RangCapa, Objet: e.Objet, Actif: e.Actif, Effet: e.Effet, Reserve: e.Reserve})
			}
		}
	}
	return bonus, detail, inconnus
}

// CleBonusCrit : dans Valeurs, la somme des bonus de la cible « crit », ajoutée au « critique sur ».
const CleBonusCrit = "bonus.crit"

// Deriver recalcule toutes les valeurs de la feuille, bonus compris, ses attaques, et borne les
// ressources. Ce qui est saisi ne change pas : les totaux se lisent dans Valeurs. Sans règles, les
// chiffres rangés restent tels quels.
func (f *Feuille) Deriver(niveau int, rg *Regles) {
	f.Attaques = append(sansAttaquesObjets(f.Attaques), f.attaquesObjets()...)
	f.Effets, f.Erreurs, f.ResistancesEffectives, f.manque = nil, nil, nil, nil
	if rg != nil {
		f.ResistancesEffectives = rg.Pack.Resistances(f.Resistances)
	}
	if !rg.Chiffree() {
		for i := range f.Attaques {
			if a := &f.Attaques[i]; a.Objet != 0 {
				a.Bonus = a.Mod
				a.DmTotal, a.DmDetail = degats(a, nil, nil)
			}
		}
		return
	}
	bonus, detail, inconnus := f.resoudre(niveau, rg)
	// les résistances ne se cumulent pas : saisies comprises, la plus grande valeur d'un même mode
	sources := slices.Clone(f.Resistances)
	for _, x := range detail {
		if t, m, ok := modele.CibleResistance(x.Cible); ok {
			sources = append(sources, modele.Resistance{Type: t, Mode: m, Valeur: x.Valeur})
		}
	}
	f.ResistancesEffectives = rg.Pack.Resistances(sources)
	c, erreurs := f.calculer(niveau, rg, bonus, inconnus)
	f.Valeurs = c.table()
	for i := range f.Attaques {
		f.attaque(&f.Attaques[i], rg, c, erreurs)
	}
	f.manque = c.manque()
	if len(erreurs) > 0 {
		f.Erreurs = erreurs
	}
	if len(detail) > 0 {
		sans, _ := f.calculer(niveau, rg, nil, nil)
		base, ecarts := sans.table(), Table{}
		maps.DeleteFunc(base, func(k string, _ int) bool { return strings.HasPrefix(k, "mod.") })
		for k, v := range f.Valeurs {
			if d := v - base[k]; d != 0 && !strings.HasPrefix(k, "mod.") {
				ecarts[k] = d
			}
		}
		f.Effets = &Effets{Base: base, Bonus: ecarts, Detail: detail, Sources: rg.sources(f, detail)}
	}
	// la somme des bonus « crit » : le dé lancé seul dit ce qu'elle donne (combat)
	if n := bonus["crit"]; n != 0 {
		f.Valeurs[CleBonusCrit] = n
	}
	// relue sans les capacités du PJ, une feuille garde ses ressources actuelles : elles peuvent
	// dépasser le maximum connu, grâce à elles
	for _, x := range rg.Pack.Ressources {
		r := f.Ressources[x.Cle]
		if r.Actuel == nil || f.manque["ressource."+x.Cle+".max"] { // maximum inconnu : rien à borner
			continue
		}
		v := max(0, *r.Actuel)
		if f.apportsConnus || !rg.bonifiees[x.Cle] {
			v = min(f.Valeurs["ressource."+x.Cle+".max"], v)
		}
		r.Actuel = &v
		f.Ressources[x.Cle] = r
	}
}

// attaque calcule une ligne d'attaque : son bonus, ses DM et leur détail. Un type dont une valeur
// est absente (magie sans caractéristique de magie) ne s'emploie pas.
func (f *Feuille) attaque(a *Attaque, rg *Regles, c contexte, erreurs map[string]string) {
	a.Bonus, a.BonusTemp, a.DmTemp, a.Temp, a.Indisponible = 0, 0, 0, nil, false
	var plus *termeDm
	if len(rg.Pack.ValeursArme) > 0 {
		c = maps.Clone(c)
		rg.Pack.LireArme(a.ValeursArme, c)
	}
	if i, ok := rg.place["attaque."+a.Type]; ok {
		b := rg.prog.Formule(fmt.Sprintf("attaques.%d.bonus", i))
		if b != nil {
			a.Indisponible = slices.ContainsFunc(b.Noms(), c.absente)
		}
		if c.depend(b) || c.depend(rg.prog.Formule(fmt.Sprintf("attaques.%d.degats_plus", i))) {
			a.Indisponible = true
			c.manque()["attaque."+a.Type] = true
		}
		if !a.Indisponible {
			a.Bonus = c.entier(b, "attaque."+a.Type, erreurs) + a.Mod
			if d := rg.prog.Formule(fmt.Sprintf("attaques.%d.degats_plus", i)); d != nil {
				plus = &termeDm{Valeur: c.entier(d, "attaque."+a.Type, erreurs)}
				if n := d.Noms(); len(n) == 1 && strings.TrimSpace(d.Texte()) == n[0] {
					plus.Origine = rg.NomCible(n[0])
				}
			}
		}
	}
	dm := f.temporairesArme(a)
	a.Bonus += a.BonusTemp
	a.DmTotal, a.DmDetail = degats(a, plus, dm)
}

// sources : pour chaque valeur que change un bonus de caractéristique, les caractéristiques qu'elle
// lit et qui en ont un (« DEF +1 par DEX »).
func (rg *Regles) sources(f *Feuille, detail []EffetDetail) map[string][]string {
	touchees := map[string]bool{}
	for _, d := range detail {
		if strings.HasPrefix(d.Cible, "carac.") {
			touchees[d.Cible] = true
		}
	}
	if len(touchees) == 0 {
		return nil
	}
	lues := map[string][]string{}
	var lit func(nom string) []string
	lit = func(nom string) []string {
		if k, ok := strings.CutPrefix(nom, "mod."); ok {
			nom = "carac." + k
		}
		if touchees[nom] {
			return []string{nom}
		}
		return lues[nom]
	}
	for _, nom := range rg.prog.Ordre {
		genre, _, _ := strings.Cut(nom, ".")
		if genre == "mod" {
			continue
		}
		var chemin string
		switch genre {
		case "v":
			chemin = fmt.Sprintf("derivees.%d.formule", rg.place[nom])
		case "comp":
			chemin = fmt.Sprintf("competences.%d.base", rg.place[nom])
		default:
			k, _ := ressourceDe(nom)
			chemin = fmt.Sprintf("ressources.%d.max", rg.place["ressource."+k])
		}
		x := rg.prog.Formule(chemin)
		noms := x.Noms()
		if x.AppelleModDe() {
			// mod_de(champ.x) : la caractéristique que désigne ce champ
			for _, n := range x.Noms() {
				if i, ok := rg.place[n]; ok && strings.HasPrefix(n, "champ.") && rg.Pack.Champs[i].Genre == "carac" {
					noms = append(noms, "carac."+f.texteChamp(rg, n))
				}
			}
		}
		for _, n := range noms {
			for _, s := range lit(n) {
				if !slices.Contains(lues[nom], s) {
					lues[nom] = append(lues[nom], s)
				}
			}
		}
	}
	if len(lues) == 0 {
		return nil
	}
	return lues
}

// Inconnues : ce que la feuille porte et que le pack ne connaît plus : gardé, jamais effacé, mais
// sans effet.
func (f *Feuille) Inconnues(rg *Regles) []string {
	if !rg.Chiffree() {
		return nil
	}
	vues := map[string]bool{}
	noter := func(prefixe string, cles []string) {
		for _, k := range cles {
			if _, ok := rg.place[prefixe+k]; !ok {
				vues[prefixe+k] = true
			}
		}
	}
	noter("carac.", slices.Collect(maps.Keys(f.Carac)))
	noter("ressource.", slices.Collect(maps.Keys(f.Ressources)))
	noter("champ.", slices.Collect(maps.Keys(f.Champs)))
	noter("comp.", slices.Collect(maps.Keys(f.Competences)))
	noter("v.", slices.Collect(maps.Keys(f.Divers)))
	// les types de dégâts et les résistances que le pack n'a plus
	type_ := func(k string) {
		if k != "" && k != modele.SansType {
			if _, ok := rg.Pack.TypeDegats(k); !ok {
				vues["type_degats."+k] = true
			}
		}
	}
	degatsDe := func(t string, parts []modele.PartDegats) {
		type_(t)
		for _, p := range parts {
			type_(p.TypeDegats)
		}
	}
	for _, a := range f.Attaques {
		noter("attaque.", []string{a.Type})
		degatsDe(a.TypeDegats, a.Parts)
	}
	for _, o := range f.Inventaire {
		if o.Arme != nil {
			degatsDe(o.Arme.TypeDegats, o.Arme.Parts)
		}
	}
	for _, r := range f.Resistances {
		if !rg.Pack.ResistanceConnue(r.Type, r.Mode) {
			vues["resiste."+r.Type+"."+r.Mode] = true
		}
	}
	cible := func(c string) {
		if !rg.CibleConnue(c) {
			vues[c] = true
		}
	}
	for _, o := range f.Inventaire {
		for _, b := range o.Bonus {
			cible(b.Cible)
		}
	}
	for _, e := range f.EffetsActifs {
		for _, b := range e.Bonus {
			cible(b.Cible)
		}
	}
	return slices.Sorted(maps.Keys(vues))
}

// desLus : « d8 » ou « 2d6 ».
func desLus(s string) bool { _, n := pack.LireDes(s); return n > 0 }

// desDe : les dés d'un repos ou d'un gain : ceux du champ de la feuille que désigne ref, ou écrits dans le
// pack. nom : comment les demander.
func (f *Feuille) desDe(rg *Regles, ref string) (texte, nom string) {
	if desLus(ref) {
		return ref, "Dés"
	}
	return f.texteChamp(rg, ref), rg.NomCible(ref)
}

// jetDe : le total de ces dés : saisi (vérifié), sinon tiré. Des dés illisibles : le champ est vide.
func jetDe(texte, nom string, saisi *int, tirer func(faces int) int) (int, error) {
	n, faces := pack.LireDes(texte)
	switch {
	case faces == 0:
		return 0, invalide("%s : choisissez d'abord un dé sur la feuille.", nom)
	case saisi == nil:
		total := 0
		for range n {
			total += tirer(faces)
		}
		return total, nil
	case *saisi < n || *saisi > n*faces:
		return 0, invalide("%s (%s) : entre %d et %d.", nom, texte, n, n*faces)
	}
	return *saisi, nil
}

// detailSomme : une formule évaluée terme par terme (« d8[5] + 2 (CON) + 3 (niveau) »). de : le dé
// et son résultat, que la formule lit sous le nom nomDe.
func (rg *Regles) detailSomme(f *formules.Formule, c contexte, nomDe, de string) string {
	var b strings.Builder
	for i, t := range f.Termes() {
		n, err := t.Entier(c.evaluer())
		if err != nil {
			return ""
		}
		if t.Negatif {
			n = -n
		}
		noms := t.Noms()
		seul := len(noms) == 1 && strings.TrimSpace(t.Texte()) == noms[0]
		texte, suffixe := strconv.Itoa(abs(n)), ""
		switch {
		case seul && noms[0] == nomDe:
			texte = fmt.Sprintf("%s[%d]", de, abs(n))
		case seul && noms[0] == "niveau":
			suffixe = " (niveau)"
		case seul:
			suffixe = " (" + rg.NomCible(noms[0]) + ")"
		}
		switch {
		case i == 0 && n < 0:
			b.WriteString("−")
		case i > 0 && n < 0:
			b.WriteString(" − ")
		case i > 0:
			b.WriteString(" + ")
		}
		b.WriteString(texte + suffixe)
	}
	return b.String()
}

// critMax : le maximum du dé des jets qui lisent « crit » (variantes comprises), ou de tous les jets
// si aucun ne le lit ; 1000 sans jet, ou si des faces sont une formule.
func critMax(p *pack.Pack, prog *pack.Programmes) int {
	faces := func(lit bool) (int, bool) {
		m := 0
		for i, j := range p.Jets {
			if lit && !slices.Contains(prog.Noms(fmt.Sprintf("jets.%d.", i)), "crit") {
				continue
			}
			des := slices.Clone(j.Des)
			for _, v := range j.Variantes {
				des = append(des, v.Des...)
			}
			for _, d := range des {
				n, err := strconv.Atoi(strings.TrimSpace(d.Faces))
				if err != nil {
					return 1000, true
				}
				m = max(m, n)
			}
		}
		return m, m >= 2
	}
	m, ok := faces(true)
	if !ok {
		m, ok = faces(false)
	}
	if !ok {
		return 1000
	}
	return min(m, 1000)
}
