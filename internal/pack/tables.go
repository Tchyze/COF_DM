package pack

import (
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Tchyze/cof_dm/internal/des"
	"github.com/Tchyze/cof_dm/internal/formules"
)

// Tests, tables, effets d'un verdict et réserves communes.

const (
	tablesMax   = 50
	effetsMax   = 6
	reservesMax = 12
	// RenvoisMax : tables lancées à la suite l'une de l'autre.
	RenvoisMax = 5
)

func (v *validation) tests() {
	for i := range v.p.Tests {
		x, ou := &v.p.Tests[i], joindre("tests", i)
		v.nom(ou+".nom", &x.Nom)
		v.connu(ou+".jet", x.Jet, v.jets, "jet")
		v.choix(ou+".sur", x.Sur, "competences", "caracteristiques")
		v.choix(ou+".avec", x.Avec, "", "choix", "liee")
		if x.Avec != "" && x.Sur == "caracteristiques" {
			v.echec(ou+".avec", "réservé à un test sur les compétences")
		}
		if x.Sur == "competences" && len(v.p.Competences) == 0 && !v.p.CompetencesLibres {
			v.echec(ou+".sur", "ce pack n'a pas de compétences")
		}
		if x.Sur == "caracteristiques" && len(v.p.Caracteristiques) == 0 {
			v.echec(ou+".sur", "ce pack n'a pas de caractéristiques")
		}
		if j, ok := v.jets[x.Jet]; ok && v.lit(j, "defense") {
			v.echec(ou+".jet", "un test n'a pas de « defense » : son jet lit « difficulte »")
		}
	}
}

// effets d'un palier ou d'une ligne de table.
func (v *validation) effets(ou string, l []EffetJet, portee formules.Portee, combien bool) {
	v.taille(ou, len(l), effetsMax)
	for i, x := range l {
		o := joindre(ou, i)
		v.viseEffet(o, x)
		v.compiler(o+".valeur", x.Valeur, portee, formules.Nombre, combien)
		v.compiler(o+".si", x.Si, portee, formules.Booleen, combien)
	}
}

// viseEffet : qui et quoi change un effet.
func (v *validation) viseEffet(o string, x EffetJet) {
	v.choix(o+".qui", x.Qui, "", "soi", "cible")
	switch {
	case (x.Ressource == "") == (x.Reserve == ""):
		v.echec(o, "« ressource » (une jauge) ou « reserve » (de la table), l'une des deux")
	case x.Reserve != "":
		v.connu(o+".reserve", x.Reserve, v.reserves, "réserve")
	default:
		v.connu(o+".ressource", x.Ressource, v.ressources, "ressource")
	}
	v.obligatoire(o+".valeur", x.Valeur)
}

func (v *validation) table(ou, cle string) {
	if cle != "" {
		v.connu(ou, cle, v.tables, "table")
	}
}

// PaliersDe : les clés des paliers de ce jet, variantes comprises.
func (p *Pack) PaliersDe(jet string) (l []string) {
	i := p.placeJet(jet)
	if i < 0 {
		return nil
	}
	noter := func(x []Palier) {
		for _, y := range x {
			if !slices.Contains(l, y.Cle) {
				l = append(l, y.Cle)
			}
		}
	}
	noter(p.Jets[i].Paliers)
	for _, x := range p.Jets[i].Variantes {
		noter(x.Paliers)
	}
	return l
}

// TableInconnue : dans « palier → table » d'une attaque de ce type, la clé que le pack n'a pas (« » :
// aucune).
func (p *Pack) TableInconnue(type_ string, tables map[string]string) string {
	if len(tables) == 0 {
		return ""
	}
	var paliers []string
	if p != nil {
		if i := slices.IndexFunc(p.Attaques, func(a Attaque) bool { return a.Cle == type_ }); i >= 0 {
			paliers = p.PaliersDe(p.Attaques[i].Jet)
		}
	}
	for _, k := range slices.Sorted(maps.Keys(tables)) {
		if !slices.Contains(paliers, k) {
			return k
		}
		if !slices.ContainsFunc(p.Tables, func(t TableTirage) bool { return t.Cle == tables[k] }) {
			return tables[k]
		}
	}
	return ""
}

func (v *validation) lesTables() {
	portee := maps.Clone(v.combat)
	portee["total"] = formules.Nombre
	for i := range v.p.Tables {
		t, ou := &v.p.Tables[i], joindre("tables", i)
		v.nom(ou+".nom", &t.Nom)
		if err := v.jeu.Verifier(t.Des, des.Table); err != nil {
			v.echecDes(ou+".des", t.Des, err)
		} else if _, err := v.jeu.Lancer(t.Des); err != nil {
			v.echecDes(ou+".des", t.Des, err)
		}
		v.nombre(ou+".modificateur", t.Modificateur, v.combat)
		if len(t.Lignes) == 0 {
			v.echec(ou+".lignes", "au moins une ligne")
		}
		v.taille(ou+".lignes", len(t.Lignes), ClesMax)
		if v.err != nil {
			return
		}
		if len(t.Lignes) > ClesMax {
			continue
		}
		v.plages(ou+".lignes", t.Lignes)
		for k := range t.Lignes {
			l, o := &t.Lignes[k], joindre(ou+".lignes", k)
			if l.Texte = strings.TrimSpace(l.Texte); l.Texte == "" {
				v.echec(o+".texte", "texte manquant")
			}
			if l.Etat != "" {
				v.connu(o+".etat", l.Etat, v.etats, "état")
			} else if l.Duree != 0 {
				v.echec(o+".duree", "réservée à une ligne qui pose un état")
			}
			if l.Duree < 0 || l.Duree > 1000 {
				v.echec(o+".duree", "de 0 à 1000 rounds")
			}
			if l.Degats != "" {
				if err := v.jeu.Verifier(l.Degats, des.Degats); err != nil {
					v.echecDes(o+".degats", l.Degats, err)
				}
			}
			v.effets(o+".effets", l.Effets, portee, false)
			v.table(o+".table", l.Table)
		}
	}
	if v.trous["tables"] {
		return
	}
	fautives := map[int]bool{}
	for i := range v.p.Tables {
		if v.err == nil && !fautives[i] {
			v.renvois(i, i, nil, fautives)
		}
	}
}

var reDeDuPack = regexp.MustCompile(`(^|[^a-z0-9_.])\d*d[a-z]`)

// echecDes : une formule de dés illisible ; quand elle cite un dé du pack et que ces dés sont eux-mêmes en
// faute, elle n'apprend rien.
func (v *validation) echecDes(chemin, texte string, err error) {
	if v.releve == nil || !v.jeuFautif || !reDeDuPack.MatchString(texte) {
		v.echec(chemin, "%v", err)
	}
}

// renvois refuse une table qui revient sur elle-même, ou plus de RenvoisMax à la suite. fautives : les
// tables d'une suite déjà refusée. Faux : la suite est refusée.
func (v *validation) renvois(depart, i int, suite []int, fautives map[int]bool) bool {
	refuser := func(l []int) bool {
		for _, x := range l {
			fautives[x] = true
		}
		return false
	}
	switch {
	case fautives[i]:
		return refuser(suite)
	case slices.Contains(suite, i):
		v.echec(joindre("tables", depart), "les renvois tournent en rond : %s", v.chemin(append(suite, i)))
		return refuser(suite)
	}
	if suite = append(slices.Clone(suite), i); len(suite) > RenvoisMax+1 {
		v.echec(joindre("tables", depart), "%d renvois à la suite au plus : %s", RenvoisMax, v.chemin(suite))
		return refuser(suite)
	}
	vues := map[string]bool{}
	for _, l := range v.p.Tables[i].Lignes {
		if v.err != nil {
			return false
		}
		if n, ok := v.tables[l.Table]; ok && l.Table != "" && !vues[l.Table] {
			vues[l.Table] = true
			if !v.renvois(depart, n, suite, fautives) {
				return false
			}
		}
	}
	return true
}

func (v *validation) chemin(l []int) string {
	noms := make([]string, len(l))
	for k, i := range l {
		noms[k] = "« " + v.p.Tables[i].Nom + " »"
	}
	return strings.Join(noms, " → ")
}

// Bornes d'une ligne ; la première et la dernière s'ouvrent.
func (l LigneTable) Bornes() (de, a int) {
	de, a = -bornesMax, bornesMax
	if l.De != nil {
		de = *l.De
	}
	if l.A != nil {
		a = *l.A
	}
	return de, a
}

// plages : des lignes sans trou ni chevauchement.
func (v *validation) plages(ou string, l []LigneTable) {
	ordre := make([]int, len(l))
	for i, x := range l {
		ordre[i] = i
		if de, a := x.Bornes(); de > a || de < -bornesMax || a > bornesMax {
			v.echec(joindre(ou, i), "« de » ne dépasse pas « a », entre -%d et %d", bornesMax, bornesMax)
		}
	}
	slices.SortStableFunc(ordre, func(i, k int) int {
		a, _ := l[i].Bornes()
		b, _ := l[k].Bornes()
		return a - b
	})
	for k := 1; k < len(ordre); k++ {
		_, avant := l[ordre[k-1]].Bornes()
		de, _ := l[ordre[k]].Bornes()
		o := joindre(ou, ordre[k])
		switch {
		case de <= avant:
			v.echec(o, "chevauche une autre ligne (« de » et « a » ne s'omettent qu'à un bout de la table)")
		case de == avant+2:
			v.echec(o, "trou entre les lignes : rien pour %d", avant+1)
		case de > avant+1:
			v.echec(o, "trou entre les lignes (%d à %d)", avant+1, de-1)
		}
	}
}

func (v *validation) lesReserves(c *Combat) {
	for i := range c.Reserves {
		x, ou := &c.Reserves[i], joindre("combat.reserves", i)
		v.nom(ou+".nom", &x.Nom)
		if x.Max < 1 || x.Max > 1000 {
			v.echec(ou+".max", "de 1 à 1000")
		}
	}
}

// jetsAuChoix : un jet dont on choisit les dés se lance pour une attaque ou un test simple ; ailleurs,
// personne n'est là pour choisir.
func (v *validation) jetsAuChoix() {
	refuser := func(ou, jet, quoi string) {
		if j, ok := v.jets[jet]; ok && v.p.Jets[j].AuChoix() {
			v.echec(ou, "les dés du jet « %.40s » se choisissent (« garder » : « choix ») : il ne sert pas à %s", jet, quoi)
		}
	}
	for i, j := range v.p.Jets {
		if j.Opposition != nil {
			refuser(joindre("jets", i)+".opposition.jet", j.Opposition.Jet, "s'opposer à un autre")
		}
	}
	if c := v.p.Combat; c != nil {
		for i, x := range c.Sauvegardes {
			refuser(joindre("combat.sauvegardes", i)+".jet", x.Jet, "une sauvegarde")
		}
		for i, x := range c.Pertes {
			refuser(joindre("combat.pertes", i)+".jet", x.Jet, "une perte")
		}
		if x := c.InitiativeJet; x != nil {
			refuser("combat.initiative_jet.jet", x.Jet, "une initiative")
		}
	}
	for i, a := range v.p.Attaques {
		if a.Encaissement != nil {
			refuser(joindre("attaques", i)+".encaissement.jet", a.Encaissement.Jet, "un encaissement")
		}
	}
}

// AuChoix : le joueur choisit les dés qu'il garde.
func (j *Jet) AuChoix() bool {
	return j.Garder != nil && j.Garder.Quoi == "choix" ||
		slices.ContainsFunc(j.Variantes, func(x Variante) bool { return x.Garder != nil && x.Garder.Quoi == "choix" })
}

// LigneDe : la ligne de la table où tombe ce total.
func (t *TableTirage) LigneDe(total int) int {
	return max(0, slices.IndexFunc(t.Lignes, func(l LigneTable) bool {
		de, a := l.Bornes()
		return total >= de && total <= a
	}))
}

// Plage : « 4 à 5 », « 6 ou plus ».
func (l LigneTable) Plage() string {
	switch {
	case l.De == nil && l.A == nil:
		return "tout"
	case l.De == nil:
		return strconv.Itoa(*l.A) + " ou moins"
	case l.A == nil:
		return strconv.Itoa(*l.De) + " ou plus"
	case *l.De == *l.A:
		return strconv.Itoa(*l.De)
	}
	return strconv.Itoa(*l.De) + " à " + strconv.Itoa(*l.A)
}

// EffetsDesJets, EffetsDesTables : tout ce que leurs verdicts et leurs lignes changent.
func (p *Pack) EffetsDesJets() (l []EffetJet) {
	for _, j := range p.Jets {
		for _, x := range j.Paliers {
			l = append(l, x.Effets...)
		}
		for _, v := range j.Variantes {
			for _, x := range v.Paliers {
				l = append(l, x.Effets...)
			}
		}
	}
	return l
}

// EffetsDesCoups : ce que changent les attaques, et les jauges qu'elles visent ou font payer.
func (p *Pack) EffetsDesCoups() (l []EffetJet) {
	for _, a := range p.Attaques {
		l = append(l, a.Effets...)
		if a.Ressource != "" {
			l = append(l, EffetJet{Ressource: a.Ressource})
		}
		if a.RessourceSi != nil {
			l = append(l, EffetJet{Ressource: a.RessourceSi.Ressource})
		}
		if a.Encaissement != nil {
			for _, k := range slices.Sorted(maps.Keys(a.Encaissement.Cout)) {
				l = append(l, EffetJet{Ressource: k})
			}
		}
	}
	return l
}

func (p *Pack) EffetsDesTables() (l []EffetJet) {
	for _, t := range p.Tables {
		for _, x := range t.Lignes {
			l = append(l, x.Effets...)
		}
	}
	return l
}
