package pack

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Tchyze/cof_dm/internal/des"
	"github.com/Tchyze/cof_dm/internal/formules"
	"github.com/Tchyze/cof_dm/internal/modele"
)

// Ce qui entoure un coup : valeurs d'arme, jauge visée, encaissement, effets, initiative lancée ; et les
// dés d'un repos ou d'un niveau.

const valeursArmeMax = 12

var reDes = regexp.MustCompile(`^([1-9]\d?)?d([1-9]\d{0,2})$`)

// LireDes : « d8 », « 2d6 » : combien de dés, de combien de faces (0 : ce n'en est pas).
func LireDes(s string) (nombre, faces int) {
	m := reDes.FindStringSubmatch(s)
	if m == nil {
		return 0, 0
	}
	nombre = 1
	if m[1] != "" {
		nombre, _ = strconv.Atoi(m[1])
	}
	faces, _ = strconv.Atoi(m[2])
	return nombre, faces
}

// ValeurDArme : la valeur d'arme de cette clé (faux : le pack ne l'a pas). p peut être nil.
func (p *Pack) ValeurDArme(cle string) (ValeurArme, bool) {
	if p != nil {
		for _, x := range p.ValeursArme {
			if x.Cle == cle {
				return x, true
			}
		}
	}
	return ValeurArme{}, false
}

// LireArme ajoute à m ce qu'une formule lit d'une arme : toutes les valeurs du pack, à leur défaut quand
// l'arme n'en dit rien.
func (p *Pack) LireArme(arme map[string]int, m map[string]any) {
	for _, x := range p.ValeursArme {
		n, ok := arme[x.Cle]
		if !ok {
			n = x.Defaut
		}
		if x.Genre == "coche" {
			m["arme."+x.Cle] = n != 0
		} else {
			m["arme."+x.Cle] = n
		}
	}
}

func (v *validation) lesValeursArme() {
	l := v.p.ValeursArme
	v.taille("valeurs_arme", len(l), valeursArmeMax)
	v.armes = v.section("valeurs_arme", len(l), func(i int) string { return l[i].Cle })
	for i := range l {
		x, ou := &l[i], joindre("valeurs_arme", i)
		v.nom(ou+".nom", &x.Nom)
		v.choix(ou+".genre", x.Genre, "nombre", "coche")
		if x.Cle == "attaque" || x.Cle == "degats" { // déjà les cibles d'un effet
			v.echec(ou+".cle", "« arme.%s » désigne déjà ce que change un effet : choisissez une autre clé", x.Cle)
		}
		if x.Defaut < -modele.ValeurArmeMax || x.Defaut > modele.ValeurArmeMax {
			v.echec(ou+".defaut", "de -%d à %d", modele.ValeurArmeMax, modele.ValeurArmeMax)
		}
		if x.Genre == "coche" && x.Defaut != 0 && x.Defaut != 1 {
			v.echec(ou+".defaut", "1 (cochée) ou 0")
		}
	}
}

// avecArme : p, avec les valeurs d'une arme.
func (v *validation) avecArme(p formules.Portee) formules.Portee {
	if len(v.p.ValeursArme) == 0 {
		return p
	}
	p = maps.Clone(p)
	for _, x := range v.p.ValeursArme {
		p["arme."+x.Cle] = formules.Nombre
		if x.Genre == "coche" {
			p["arme."+x.Cle] = formules.Booleen
		}
	}
	return p
}

// duCoup compile une formule qui lit le jet d'une attaque : rang_jet, total, et marge et ecart quand son
// jet a un seuil. plus : ce qu'elle lit de plus.
func (v *validation) duCoup(chemin, texte string, seuil bool, plus formules.Portee, t formules.Type) {
	if texte == "" || v.decoule(chemin) {
		return
	}
	portee := maps.Clone(v.attaque)
	maps.Copy(portee, plus)
	portee["rang_jet"], portee["total"] = formules.Nombre, formules.Nombre
	complete := maps.Clone(portee)
	complete["marge"], complete["ecart"] = formules.Nombre, formules.Nombre
	if seuil {
		portee = complete
	} else if f, err := formules.Compiler(texte, complete); err == nil &&
		slices.ContainsFunc(f.Noms(), func(n string) bool { return n == "marge" || n == "ecart" }) {
		v.echec(chemin, "sans seuil, ni « marge » ni « ecart »")
	}
	v.compiler(chemin, texte, portee, t, false)
}

// touche : ce qui suit une attaque qui porte.
func (v *validation) touche(ou string, a *Attaque, seuil bool) {
	degats := formules.Portee{"degats": formules.Nombre}
	if a.Ressource != "" {
		v.connu(ou+".ressource", a.Ressource, v.ressources, "ressource")
	}
	if x := a.RessourceSi; x != nil {
		v.connu(ou+".ressource_si.ressource", x.Ressource, v.ressources, "ressource")
		v.obligatoire(ou+".ressource_si.si", x.Si)
		v.duCoup(ou+".ressource_si.si", x.Si, seuil, degats, formules.Booleen)
	}
	v.taille(ou+".effets", len(a.Effets), effetsMax)
	subis := formules.Portee{"subis": formules.Nombre}
	for i, x := range a.Effets {
		o := joindre(ou+".effets", i)
		v.viseEffet(o, x)
		v.duCoup(o+".valeur", x.Valeur, seuil, subis, formules.Nombre)
		v.duCoup(o+".si", x.Si, seuil, subis, formules.Booleen)
	}
	x, o := a.Encaissement, ou+".encaissement"
	if x == nil {
		return
	}
	v.nom(o+".nom", &x.Nom)
	reste := maps.Clone(degats)
	if x.Jet != "" {
		v.connu(o+".jet", x.Jet, v.jets, "jet")
		reste["encaisse.total"], reste["encaisse.rang"], reste["encaisse.reussi"] = formules.Nombre, formules.Nombre, formules.Booleen
	} else if x.Valeur != "" {
		v.echec(o+".valeur", "réservée à un encaissement qui a un « jet »")
	}
	v.duCoup(o+".valeur", x.Valeur, seuil, degats, formules.Nombre)
	v.duCoup(o+".si", x.Si, seuil, degats, formules.Booleen)
	v.obligatoire(o+".degats", x.Degats)
	v.duCoup(o+".degats", x.Degats, seuil, reste, formules.Nombre)
	v.taille(o+".cout", len(x.Cout), ClesMax)
	for _, k := range slices.Sorted(maps.Keys(x.Cout)) {
		c := joindre(o+".cout", k)
		v.connu(c, k, v.ressources, "ressource")
		v.obligatoire(c, x.Cout[k])
		v.duCoup(c, x.Cout[k], seuil, degats, formules.Nombre)
	}
	if e := x.Echec; e != nil {
		if x.Jet == "" {
			v.echec(o+".echec", "réservé à un encaissement qui a un « jet »")
		}
		v.connu(o+".echec.etat", e.Etat, v.etats, "état")
		if e.Duree < 0 || e.Duree > 1000 {
			v.echec(o+".echec.duree", "de 0 à 1000 rounds")
		}
	}
}

// jetsDuCoup, une fois les jets compilés : ceux qu'on lance pour une cible ou pour l'initiative.
func (v *validation) jetsDuCoup() {
	for i, a := range v.p.Attaques {
		x := a.Encaissement
		if x == nil || x.Jet == "" {
			continue
		}
		ou := joindre("attaques", i) + ".encaissement"
		if j, ok := v.jets[x.Jet]; ok {
			if v.lit(j, "defense") {
				v.echec(ou+".jet", "un encaissement n'a pas de « defense »")
			}
			if y := v.p.Jets[j]; x.Echec != nil && y.Seuil == "" && len(y.Paliers) == 0 {
				v.echec(ou+".echec", "le jet « %s » n'a ni seuil ni palier : rien ne dit qu'il est raté", x.Jet)
			}
		}
	}
	if v.p.Combat == nil || v.p.Combat.InitiativeJet == nil {
		return
	}
	x := v.p.Combat.InitiativeJet
	v.connu("combat.initiative_jet.jet", x.Jet, v.jets, "jet")
	if j, ok := v.jets[x.Jet]; ok && v.lit(j, "defense") {
		v.echec("combat.initiative_jet.jet", "une initiative n'a pas de « defense »")
	}
}

// reductionDuCoup : combat.reduction, qui sert à toutes les attaques.
func (v *validation) reductionDuCoup(c *Combat) {
	seuil := true
	for _, a := range v.p.Attaques {
		if j, ok := v.jets[a.Jet]; a.Jet != "" && ok && !v.aSeuil(j) {
			seuil = false
		}
	}
	v.duCoup("combat.reduction", c.Reduction, seuil, formules.Portee{"degats": formules.Nombre}, formules.Nombre)
}

// desDe : « champ.<cle> » d'un champ de genre « de », ou des dés (« 2d6 »).
func (v *validation) desDe(chemin, ref string) {
	switch _, faces := LireDes(ref); faces {
	case 0:
		v.champDe(chemin, ref)
	case 1:
		v.echec(chemin, "un dé a au moins 2 faces")
	}
}

func (v *validation) degatsPlus(chemin, texte string) {
	if texte == "" {
		return
	}
	if err := v.jeu.Verifier(texte, des.Degats); err != nil {
		v.echecDes(chemin, texte, err)
	}
}

// siPalier : les paliers que cite une zone sont ceux du jet de sa sauvegarde.
func (v *validation) siPalier(ou string, z *modele.Zone) {
	i, ok := v.sauvegardes[z.Sauvegarde]
	if !ok {
		return
	}
	if _, ok := v.jets[v.p.Combat.Sauvegardes[i].Jet]; !ok && v.releve != nil {
		return // déjà dit
	}
	paliers := v.p.PaliersDe(v.p.Combat.Sauvegardes[i].Jet)
	for _, k := range slices.Sorted(maps.Keys(z.SiPalier)) {
		o := joindre(ou+".si_palier", k)
		if !slices.Contains(paliers, k) {
			v.echec(o, "palier « %.40s » inconnu ; ceux de la sauvegarde : %s", k, cmp.Or(strings.Join(paliers, ", "), "aucun"))
		}
		if m := z.SiPalier[k]; m != modele.SansType {
			v.connu(o, m, v.modesDegats, "mode de dégâts")
		}
	}
}
