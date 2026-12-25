package pack

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"strings"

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
	unParUn := j.unParUn()
	if j.Saisie == "" {
		j.Saisie = "garde"
		if unParUn {
			j.Saisie = "chaque"
		}
	}
	v.choix(ou+".saisie", j.Saisie, "garde", "total", "valeur", "chaque")
	if unParUn && j.Saisie != "chaque" {
		v.echec(ou+".saisie", "« chaque » attendu (ou rien) : les vrais dés de ce jet se saisissent un par un")
	}
	if len(j.Des) == 0 {
		v.echec(ou+".des", "au moins un groupe de dés")
	}
	seuil := j.Seuil != "" || v.decoule(ou+".seuil")
	noms := v.desDuJet(ou, j)
	portee := v.parametres(ou, j, noms)
	s := portee(seuil)
	v.resultats(ou, j, noms, s)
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
		if unParUn && x.Saisie != "" && x.Saisie != "chaque" {
			v.echec(o+".saisie", "« chaque » attendu (ou rien) : les vrais dés de ce jet se saisissent un par un")
		}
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
		paye := s.classement
		if m := d.Montant; m != nil {
			v.compiler(o+".montant.min", m.Min, s.classement, formules.Nombre, true)
			v.obligatoire(o+".montant.max", m.Max)
			v.compiler(o+".montant.max", m.Max, s.classement, formules.Nombre, true)
			paye = plusNoms(paye, formules.Portee{"montant": formules.Nombre})
		}
		v.compiler(o+".cout", d.Cout, paye, formules.Nombre, true)
		if (d.Genre == "ajouter") != (d.Valeur != "") {
			v.echec(o+".valeur", "attendue pour « ajouter » seulement")
		}
		v.compiler(o+".valeur", d.Valeur, paye, formules.Nombre, true)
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
	resultatsMax   = 12
	parametreBorne = 1000
)

// plusNoms : p, avec ces noms.
func plusNoms(p, plus formules.Portee) formules.Portee {
	if len(plus) == 0 {
		return p
	}
	p = maps.Clone(p)
	maps.Copy(p, plus)
	return p
}

// groupes : tous les groupes de dés du jet, variantes comprises.
func (j *Jet) groupes() []De {
	l := slices.Clone(j.Des)
	for _, x := range j.Variantes {
		l = append(l, x.Des...)
	}
	return l
}

// unParUn : ses vrais dés se saisissent un par un (faces d'un dé du pack, groupe nommé, dés choisis,
// explosion ou soustraction qui en dépend).
func (j *Jet) unParUn() bool {
	choix := func(g *Garder) bool { return g != nil && g.Quoi == "choix" }
	apart := func(r *Relance) bool { return r != nil && (r.Quand == "garde" || r.Mode == "retranche") }
	return choix(j.Garder) || slices.ContainsFunc(j.Variantes, func(x Variante) bool { return choix(x.Garder) }) ||
		slices.ContainsFunc(j.groupes(), func(d De) bool {
			return d.Cle != "" || d.De != "" || d.Signe != "" || apart(d.Relance) || apart(d.Explose)
		})
}

// nomsDes : ce que les dés d'un jet donnent à ses formules.
type nomsDes struct {
	symboles formules.Portee // symb.x, sur un dé comme sur tous
	groupes  formules.Portee // des.x.…
	muets    bool            // un de ses dés ne donne pas de nombre
}

// desDuJet relève les groupes de dés nommés d'un jet, variantes comprises.
func (v *validation) desDuJet(ou string, j *Jet) nomsDes {
	x := nomsDes{symboles: formules.Portee{}, groupes: formules.Portee{}}
	for _, s := range v.jeu.Symboles() {
		x.symboles["symb."+s] = formules.Nombre
	}
	noter := func(cle string, chiffre bool) {
		x.groupes["des."+cle+".nombre"] = formules.Nombre
		if chiffre {
			for _, n := range []string{"total", "haut", "bas"} {
				x.groupes["des."+cle+"."+n] = formules.Nombre
			}
		}
	}
	lire := func(ou string, l []De) {
		vues := map[string]bool{}
		for i, d := range l {
			o := joindre(ou+".des", i)
			sorte := v.jeu.Sorte(d.De)
			chiffre := sorte == nil || sorte.Chiffre()
			x.muets = x.muets || !chiffre
			if sorte != nil {
				noter(d.De, chiffre)
			}
			if d.Cle == "" {
				continue
			}
			switch {
			case !cleValide(d.Cle) || len(d.Cle) > 20:
				v.echec(o+".cle", "clé attendue (minuscules, chiffres et « _ », 20 au plus, commençant par une lettre)")
			case vues[d.Cle]:
				v.echec(o+".cle", "clé « %.40s » en double", d.Cle)
			case v.jeu.Sorte(d.Cle) != nil && d.Cle != d.De:
				v.echec(o+".cle", "« %s » est déjà la clé d'un dé du pack : donnez un autre nom à ce groupe", d.Cle)
			}
			vues[d.Cle] = true
			noter(d.Cle, chiffre)
		}
	}
	lire(ou, j.Des)
	for i, y := range j.Variantes {
		lire(joindre(ou+".variantes", i), y.Des)
	}
	return x
}

// resultats vérifie ce que le jet montre et compte. Chaque résultat lit ceux d'avant lui.
func (v *validation) resultats(ou string, j *Jet, noms nomsDes, s porteesJet) {
	v.taille(ou+".resultats", len(j.Resultats), resultatsMax)
	v.section(ou+".resultats", len(j.Resultats), func(i int) string { return j.Resultats[i].Cle })
	lus := formules.Portee{}
	for _, n := range []string{"brut", "nat", "faces", "dizaine", "unite"} {
		if !noms.muets || n == "faces" {
			lus[n] = formules.Nombre
		}
	}
	lus = plusNoms(plusNoms(plusNoms(s.avant, lus), noms.symboles), noms.groupes)
	for i := range j.Resultats {
		x, o := &j.Resultats[i], joindre(ou+".resultats", i)
		v.nom(o+".nom", &x.Nom)
		v.court(o+".negatif", x.Negatif)
		v.obligatoire(o+".formule", x.Formule)
		v.compiler(o+".formule", x.Formule, lus, formules.Nombre, true)
		lus["res."+x.Cle] = formules.Nombre
	}
	v.compiler(ou+".compte", j.Compte, lus, formules.Nombre, true)
	if noms.muets && j.Compte == "" && j.Vaut == "" {
		v.echec(ou, "un dé de ce jet a un symbole sans valeur (« vaut ») : dites ce que compte le jet, avec « compte » (ou « vaut »), par exemple « symb.%s »", v.jeu.Symboles()[0])
	}
}

// parametres vérifie ceux d'un jet et rend ce que ses formules peuvent lire, avec eux et ses dés.
func (v *validation) parametres(ou string, j *Jet, noms nomsDes) func(seuil bool) porteesJet {
	base := v.portee
	if len(j.Parametres)+len(j.Resultats)+len(noms.symboles)+len(noms.groupes) == 0 {
		return base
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
	unDe := plusNoms(plus, noms.symboles)
	tous := plusNoms(unDe, noms.groupes)
	for _, x := range j.Resultats {
		tous = plusNoms(tous, formules.Portee{"res." + x.Cle: formules.Nombre})
	}
	cumul := map[bool]porteesJet{}
	for _, seuil := range []bool{false, true} {
		s := base(seuil)
		cumul[seuil] = porteesJet{plusNoms(s.avant, plus), plusNoms(s.de, unDe), plusNoms(s.total, tous), plusNoms(s.classement, tous)}
		if noms.muets { // aucun nombre à lire sur un dé seul
			for _, p := range []formules.Portee{cumul[seuil].total, cumul[seuil].classement} {
				for _, n := range []string{"nat", "dizaine", "unite"} {
					delete(p, n)
				}
			}
		}
	}
	return func(seuil bool) porteesJet { return cumul[seuil] }
}

// corpsJet vérifie ce qu'un jet et ses variantes ont en commun.
func (v *validation) corpsJet(ou string, s porteesJet, seuil bool, des []De, garder *Garder, vaut, modificateur, valeurSeuil, marge string, paliers []Palier) {
	if v.taille(ou+".des", len(des), 10); len(des) > 0 && v.trouee(ou+".des", len(des)) {
		v.trous[ou+".des"] = true
	}
	muets := false // un de ces dés ne donne pas de nombre
	for i, d := range des {
		o := joindre(ou+".des", i)
		v.obligatoire(o+".nombre", d.Nombre)
		v.nombre(o+".nombre", d.Nombre, s.avant)
		sorte := v.jeu.Sorte(d.De)
		if d.De == "" && v.decoule(o+".de") {
			// déjà dit
		} else if d.De == "" {
			v.obligatoire(o+".faces", d.Faces)
		} else if sorte == nil && v.deDouteux(d.De) {
			// déclaré, mais en faute
		} else if sorte == nil {
			v.attendre(o+".de", "l'une de : "+cmp.Or(citer(v.jeu.Cles()), "aucune ; un dé ordinaire s'écrit avec « faces »"), "dé « %.40s » inconnu ; ceux du pack : %s", d.De, cmp.Or(strings.Join(v.jeu.Cles(), ", "), "aucun"))
		} else if d.Faces != "" {
			v.echec(o+".faces", "« faces » ou « de », pas les deux")
		}
		muet := sorte != nil && !sorte.Chiffre()
		v.choix(o+".signe", d.Signe, "", "moins")
		if d.Signe != "" && garder != nil {
			v.echec(o+".signe", "un groupe soustrait ne se mêle pas aux dés gardés sur tout le jet")
		}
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
			v.booleen(c+".si", r.x.Si, sansValeur(s.de, muet))
			v.choix(c+".mode", r.x.Mode, "", "cumule", "ajoute", "retranche")
			v.choix(c+".quand", r.x.Quand, "", "garde")
			if r.x.Quand != "" && r.nom == "relance" {
				v.echec(c+".quand", "réservé à « explose »")
			}
			if r.x.Max < 0 || r.x.Max > 20 {
				v.echec(c+".max", "20 au plus")
			}
		}
		v.garder(o+".garder", d.Garder, s.avant, muet, "haut", "bas")
		muets = muets || muet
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
	v.garder(ou+".garder", garder, s.avant, muets, "haut", "bas", "choix")
	v.compiler(ou+".vaut", vaut, sansValeur(s.de, muets), 0, false) // un nombre : somme ; une condition : décompte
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
		v.effets(o+".effets", p.Effets, s.classement, true)
		v.table(o+".table", p.Table)
		if d := p.Degats; d != nil {
			if d.Facteur < 0 || d.Facteur > 100 {
				v.echec(o+".degats.facteur", "de 0 à 100")
			}
			v.choix(o+".degats.sur", d.Sur, "total", "des", "max")
			v.degatsPlus(o+".degats.plus", d.Plus)
			if x := d.Relance; x != nil {
				if x.Fois < 1 || x.Fois > relancesMax {
					v.echec(o+".degats.relance.fois", "de 1 à %d", relancesMax)
				}
				if d.Sur == "total" && d.Facteur > 1 {
					v.echec(o+".degats.relance", "ne va pas avec un total multiplié : mettez « facteur » à 1, ou « sur » à « des » ou « max »")
				}
			}
		}
	}
}

// avecSeuil : p, avec les noms que seul un seuil donne.
func avecSeuil(p formules.Portee) formules.Portee {
	p = maps.Clone(p)
	p["seuil"], p["marge"], p["reussi"] = formules.Nombre, formules.Nombre, formules.Booleen
	return p
}

// sansValeur : p, sans « de » pour un dé qui ne donne pas de nombre.
func sansValeur(p formules.Portee, muet bool) formules.Portee {
	if muet {
		p = maps.Clone(p)
		delete(p, "de")
	}
	return p
}

func (v *validation) garder(ou string, g *Garder, portee formules.Portee, muet bool, permis ...string) {
	if g == nil {
		return
	}
	v.choix(ou+".quoi", g.Quoi, permis...)
	if muet && g.Quoi != "choix" {
		v.echec(ou+".quoi", "un de ces dés a un symbole sans valeur (« vaut ») : on ne peut pas dire lequel est le plus haut")
	}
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
