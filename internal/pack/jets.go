package pack

import (
	"maps"
	"slices"
	"strconv"

	"github.com/Tchyze/cof_dm/internal/formules"
)

// porteesJet : les noms qu'on peut lire à chaque étape d'un jet.
type porteesJet struct {
	avant, de, total, classement formules.Portee
}

// seuil : sans lui, ni « seuil », ni « marge », ni « reussi ».
func (v *validation) porteesJet(seuil bool) porteesJet {
	avec := func(p formules.Portee, t formules.Type, noms ...string) formules.Portee {
		p = maps.Clone(p)
		for _, n := range noms {
			p[n] = t
		}
		return p
	}
	x := porteesJet{avant: v.jet}
	x.de = avec(v.jet, formules.Nombre, "de", "faces")
	x.total = avec(v.jet, formules.Nombre, "total", "brut", "nat", "faces", "dizaine", "unite")
	x.classement = x.total
	if seuil {
		x.total = avec(x.total, formules.Nombre, "seuil")
		x.classement = avec(avec(x.total, formules.Nombre, "marge"), formules.Booleen, "reussi")
	}
	return x
}

func (v *validation) portee(seuil bool) porteesJet {
	if seuil {
		return v.avecSeuil
	}
	return v.sansSeuil
}

func (v *validation) unJet(ou string, j *Jet) {
	v.court(ou+".nom", j.Nom)
	if j.Sens == "" {
		j.Sens = "au_moins"
	}
	v.choix(ou+".sens", j.Sens, "au_moins", "au_plus")
	if j.Saisie == "" {
		j.Saisie = "garde"
	}
	v.choix(ou+".saisie", j.Saisie, "garde", "total", "valeur", "chaque")
	if len(j.Des) == 0 {
		v.echec(ou+".des", "au moins un groupe de dés")
	}
	seuil := j.Seuil != ""
	portee := v.parametres(ou, j)
	s := portee(seuil)
	v.corpsJet(ou, s, seuil, j.Des, j.Garder, j.Vaut, j.Modificateur, j.Seuil, j.Marge, j.Paliers)

	cles := v.section(ou+".variantes", len(j.Variantes), func(i int) string { return j.Variantes[i].Cle })
	for i := range j.Variantes {
		x, o := &j.Variantes[i], joindre(ou+".variantes", i)
		v.court(o+".nom", x.Nom)
		v.taille(o+".annule", len(x.Annule), ClesMax)
		for k, a := range x.Annule {
			c := joindre(o+".annule", k)
			v.connu(c, a, cles, "variante")
			if a == x.Cle {
				v.echec(c, "une variante ne s'annule pas elle-même")
			}
		}
		v.choix(o+".sens", x.Sens, "", "au_moins", "au_plus")
		v.choix(o+".saisie", x.Saisie, "", "garde", "total", "valeur", "chaque")
		avec := seuil || x.Seuil != ""
		v.corpsJet(o, portee(avec), avec, x.Des, x.Garder, x.Vaut, x.Modificateur, x.Seuil, x.Marge, x.Paliers)
	}

	v.localisation(ou+".localisation", j.Localisation, s.classement)

	paliers := map[string]int{}
	for i, p := range j.Paliers {
		paliers[p.Cle] = i
	}
	v.section(ou+".depenses", len(j.Depenses), func(i int) string { return j.Depenses[i].Cle })
	for i := range j.Depenses {
		d, o := &j.Depenses[i], joindre(ou+".depenses", i)
		v.court(o+".nom", d.Nom)
		v.connu(o+".ressource", d.Ressource, v.ressources, "ressource")
		v.choix(o+".genre", d.Genre, "ajouter", "relancer", "palier")
		v.compiler(o+".cout", d.Cout, s.classement, formules.Nombre, true)
		if (d.Genre == "ajouter") != (d.Valeur != "") {
			v.echec(o+".valeur", "attendue pour « ajouter » seulement")
		}
		v.compiler(o+".valeur", d.Valeur, s.classement, formules.Nombre, true)
		if d.Genre == "palier" {
			v.connu(o+".palier", d.Palier, paliers, "palier")
		} else if d.Palier != "" {
			v.echec(o+".palier", "réservé au genre « palier »")
		}
		v.compiler(o+".si", d.Si, s.classement, formules.Booleen, true)
	}

	if x := j.Opposition; x != nil {
		o := ou + ".opposition"
		v.connu(o+".jet", x.Jet, v.jets, "jet")
		if len(x.Compare) == 0 || len(x.Compare) > 3 {
			v.echec(o+".compare", "de 1 à 3 comparaisons")
		}
		for i, c := range x.Compare {
			v.choix(joindre(o+".compare", i), c, "rang", "marge", "total")
			if c == "marge" && !seuil {
				v.echec(joindre(o+".compare", i), "pas de marge sans seuil")
			}
		}
		v.choix(o+".egalite", x.Egalite, "", "attaquant", "defenseur")
	}
}

// parametresMax, parametreBorne : paramètres d'un jet, et leurs valeurs.
const (
	parametresMax  = 12
	parametreBorne = 1000
)

// parametres vérifie ceux d'un jet et rend ce que ses formules peuvent lire, avec eux.
func (v *validation) parametres(ou string, j *Jet) func(seuil bool) porteesJet {
	if len(j.Parametres) == 0 {
		return v.portee
	}
	ou += ".parametres"
	v.taille(ou, len(j.Parametres), parametresMax)
	v.section(ou, len(j.Parametres), func(i int) string { return j.Parametres[i].Cle })
	plus := formules.Portee{}
	for i := range j.Parametres {
		x, o := &j.Parametres[i], joindre(ou, i)
		v.nom(o+".nom", &x.Nom)
		if x.Min < -parametreBorne || x.Max > parametreBorne || x.Min >= x.Max {
			v.echec(o+".max", "« min » plus petit que « max », entre -%d et %d", parametreBorne, parametreBorne)
		}
		v.nombre(o+".defaut", x.Defaut, v.jet)
		if n, err := strconv.Atoi(x.Defaut); err == nil && (n < x.Min || n > x.Max) {
			v.echec(o+".defaut", "entre « min » et « max »")
		}
		plus["p."+x.Cle] = formules.Nombre
	}
	avec := func(p formules.Portee) formules.Portee {
		p = maps.Clone(p)
		maps.Copy(p, plus)
		return p
	}
	cumul := map[bool]porteesJet{}
	for _, seuil := range []bool{false, true} {
		s := v.portee(seuil)
		cumul[seuil] = porteesJet{avec(s.avant), avec(s.de), avec(s.total), avec(s.classement)}
	}
	return func(seuil bool) porteesJet { return cumul[seuil] }
}

// corpsJet vérifie ce qu'un jet et ses variantes ont en commun.
func (v *validation) corpsJet(ou string, s porteesJet, seuil bool, des []De, garder *Garder, vaut, modificateur, valeurSeuil, marge string, paliers []Palier) {
	v.taille(ou+".des", len(des), 10)
	for i, d := range des {
		o := joindre(ou+".des", i)
		v.obligatoire(o+".nombre", d.Nombre)
		v.nombre(o+".nombre", d.Nombre, s.avant)
		v.obligatoire(o+".faces", d.Faces)
		v.nombre(o+".faces", d.Faces, s.avant)
		// Une constante hors bornes se voit dès l'import ; une formule se borne au lancer.
		if n, err := strconv.Atoi(d.Nombre); err == nil && (n < 0 || n > 100) {
			v.echec(o+".nombre", "de 0 à 100 dés")
		}
		if n, err := strconv.Atoi(d.Faces); err == nil && (n < 2 || n > 1000) {
			v.echec(o+".faces", "de 2 à 1000 faces")
		}
		for _, r := range []struct {
			nom string
			x   *Relance
		}{{"relance", d.Relance}, {"explose", d.Explose}} {
			if r.x == nil {
				continue
			}
			c := o + "." + r.nom
			v.obligatoire(c+".si", r.x.Si)
			v.booleen(c+".si", r.x.Si, s.de)
			v.choix(c+".mode", r.x.Mode, "", "cumule", "ajoute")
			if r.x.Max < 0 || r.x.Max > 20 {
				v.echec(c+".max", "20 au plus")
			}
		}
		v.garder(o+".garder", d.Garder, s.avant)
		if x := d.Dizaines; x != nil {
			c := o + ".dizaines"
			if d.Faces != "100" {
				v.echec(c, "réservé au d100")
			}
			v.obligatoire(c+".plus", x.Plus)
			v.nombre(c+".plus", x.Plus, s.avant)
			v.choix(c+".garder", x.Garder, "haut", "bas")
		}
	}
	v.garder(ou+".garder", garder, s.avant)
	v.compiler(ou+".vaut", vaut, s.de, 0, false) // un nombre : somme ; une condition : décompte
	v.nombre(ou+".modificateur", modificateur, s.avant)
	v.nombre(ou+".seuil", valeurSeuil, s.avant)
	if marge != "" && !seuil {
		v.echec(ou+".marge", "pas de marge sans seuil")
	}
	v.compiler(ou+".marge", marge, s.total, formules.Nombre, true)
	v.section(ou+".paliers", len(paliers), func(i int) string { return paliers[i].Cle })
	for i, p := range paliers {
		o := joindre(ou+".paliers", i)
		v.court(o+".nom", p.Nom)
		v.obligatoire(o+".si", p.Si)
		if !seuil && v.err == nil {
			// Message plus clair que « nom inconnu ».
			if f, err := formules.Compiler(p.Si, avecSeuil(s.classement)); err == nil &&
				slices.ContainsFunc(f.Noms(), func(n string) bool { return n == "marge" || n == "reussi" || n == "seuil" }) {
				v.echec(o+".si", "sans seuil, ni « seuil », ni « marge », ni « reussi »")
			}
		}
		v.compiler(o+".si", p.Si, s.classement, formules.Booleen, true)
		if d := p.Degats; d != nil {
			if d.Facteur < 0 || d.Facteur > 100 {
				v.echec(o+".degats.facteur", "de 0 à 100")
			}
			v.choix(o+".degats.sur", d.Sur, "total", "des", "max")
		}
	}
}

// avecSeuil : p, avec les noms que seul un seuil donne.
func avecSeuil(p formules.Portee) formules.Portee {
	p = maps.Clone(p)
	p["seuil"], p["marge"], p["reussi"] = formules.Nombre, formules.Nombre, formules.Booleen
	return p
}

func (v *validation) garder(ou string, g *Garder, portee formules.Portee) {
	if g == nil {
		return
	}
	v.choix(ou+".quoi", g.Quoi, "haut", "bas")
	v.obligatoire(ou+".nombre", g.Nombre)
	v.nombre(ou+".nombre", g.Nombre, portee)
}

// zonesMax : zones d'une localisation ; bornes : de -100 000 à 100 000.
const (
	zonesMax  = 50
	bornesMax = 100000
)

// localisation : une formule du jet et des zones par plage, sans trou ni chevauchement.
func (v *validation) localisation(ou string, l *Localisation, portee formules.Portee) {
	if l == nil {
		return
	}
	v.obligatoire(ou+".formule", l.Formule)
	v.nombre(ou+".formule", l.Formule, portee)
	v.taille(ou+".zones", len(l.Zones), zonesMax)
	if len(l.Zones) == 0 {
		v.echec(ou+".zones", "au moins une zone")
	}
	if len(l.Zones) > zonesMax {
		return
	}
	ordre := make([]int, len(l.Zones))
	for i, z := range l.Zones {
		ordre[i] = i
		o := joindre(ou+".zones", i)
		v.nom(o+".nom", &l.Zones[i].Nom)
		if z.De < -bornesMax || z.A > bornesMax {
			v.echec(o, "bornes de %d à %d", -bornesMax, bornesMax)
		}
		if z.De > z.A {
			v.echec(o, "« de » ne dépasse pas « a »")
		}
	}
	slices.SortFunc(ordre, func(a, b int) int { return l.Zones[a].De - l.Zones[b].De })
	for k := 1; k < len(ordre); k++ {
		avant, z := l.Zones[ordre[k-1]], l.Zones[ordre[k]]
		switch {
		case z.De <= avant.A:
			v.echec(joindre(ou+".zones", ordre[k]), "chevauche une autre zone")
		case z.De > avant.A+1:
			v.echec(joindre(ou+".zones", ordre[k]), "trou entre les zones (%d à %d)", avant.A+1, z.De-1)
		}
	}
}
