package pack

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Tchyze/cof_dm/internal/des"
	"github.com/Tchyze/cof_dm/internal/formules"
	"github.com/Tchyze/cof_dm/internal/modele"
)

var reCle = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
var reCombien = regexp.MustCompile(`\bcombien\s*\(`)

// Programmes : les formules compilées d'un pack. Ils ne changent plus et servent à plusieurs
// goroutines ; le pack, lui, reste une simple donnée.
type Programmes struct {
	formules map[string]*formules.Formule
	// Ordre de calcul des valeurs : mod.x, comp.x, v.x, ressource.x.max.
	Ordre []string
	jeu   *des.Jeu
}

// Jeu : les dés que lance ce pack (nil, sans dé à lui, vaut les dés ordinaires).
func (p *Programmes) Jeu() *des.Jeu {
	if p == nil {
		return nil
	}
	return p.jeu
}

// Formule rend la formule du chemin donné (« derivees.2.formule »), nil s'il n'y en a pas.
func (p *Programmes) Formule(chemin string) *formules.Formule { return p.formules[chemin] }

// Noms : les noms que lisent les formules dont le chemin commence ainsi, triés.
func (p *Programmes) Noms(debuts ...string) []string {
	vus := map[string]bool{}
	for chemin, f := range p.formules {
		if f != nil && slices.ContainsFunc(debuts, func(d string) bool { return strings.HasPrefix(chemin, d) }) {
			for _, n := range f.Noms() {
				vus[n] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(vus))
}

// chemins : ceux des formules qui commencent ainsi, triés.
func (p *Programmes) chemins(debuts ...string) []string {
	var l []string
	for chemin, f := range p.formules {
		if f != nil && slices.ContainsFunc(debuts, func(d string) bool { return strings.HasPrefix(chemin, d) }) {
			l = append(l, chemin)
		}
	}
	slices.Sort(l)
	return l
}

// validation garde la première erreur ; la suite ne coûte alors presque rien. Avec un relevé, elle y note
// toutes les erreurs, et err ne se pose que lorsqu'il est plein.
type validation struct {
	p      *Pack
	err    error
	releve *releve
	// ce qu'une autre erreur empêche de connaître : sections, dés, champs au genre inconnu
	trous                  map[string]bool
	jeuFautif              bool
	douteux                []string
	armes, groupesCreature map[string]int
	tropDeFormules         bool

	prog  map[string]*formules.Formule
	jeu   *des.Jeu
	nb    int
	effet bool                         // les bonus lus sont ceux d'un effet temporaire
	sans  map[string]*formules.Formule // formules des valeurs, pour le graphe
	autre map[string][]*formules.Formule

	caracs, ressources, competences, champs, derivees, attaques, jets, types, etats, repos, groupes map[string]int
	typesDegats, modesDegats, sauvegardes                                                           map[string]int
	tables, reserves, monnaies, places                                                              map[string]int
	difficulte                                                                                      formules.Portee

	fiche, rang, combat, attaque, jet, bonusStable, bonusLibre formules.Portee
	bonusCarac, bonusChamp, progressionRang                    formules.Portee
	sansSeuil, avecSeuil                                       porteesJet
}

// Compiler valide le pack, le normalise (valeurs par défaut) et compile toutes ses formules.
func (p *Pack) Compiler() (*Programmes, error) { return p.compiler(nil) }

// compiler : Compiler ; avec r, toutes les erreurs y vont, et les formules justes sont rendues quand même.
func (p *Pack) compiler(r *releve) (*Programmes, error) {
	v := &validation{p: p, releve: r, trous: map[string]bool{}, prog: map[string]*formules.Formule{}, sans: map[string]*formules.Formule{},
		autre: map[string][]*formules.Formule{}}
	v.entete()
	v.textes()
	v.cles()
	if v.err != nil {
		return nil, v.err
	}
	v.portees()
	v.valeurs()
	ordre := v.graphe()
	v.lesValeursArme()
	v.attaquesEtJets()
	v.jetsDuCoup()
	v.progression()
	v.feuille()
	v.equipement()
	v.combats()
	v.tests()
	v.lesTables()
	v.jetsAuChoix()
	v.creatures()
	v.rencontre()
	v.parcours()
	v.lesExtras()
	v.catalogues()
	v.lesExemples()
	v.lesALaMain()
	if v.err != nil {
		return nil, v.err
	}
	return &Programmes{formules: v.prog, Ordre: ordre, jeu: v.jeu}, nil
}

// textes borne le poids des textes : les règles partent avec chaque feuille lue, et le pack entier avec
// chaque synchronisation.
func (v *validation) textes() {
	elements := poids(reflect.ValueOf(v.p.Elements()))
	total := poids(reflect.ValueOf(v.p).Elem())
	objets := poids(reflect.ValueOf(v.p.Equipement))
	for _, x := range v.p.Extras {
		objets += poids(reflect.ValueOf(x.Equipement))
	}
	for _, x := range v.p.Porteurs() {
		objets += poids(reflect.ValueOf(x.Exemples)) + poids(reflect.ValueOf(x.ALaMain))
	}
	if n := total - elements - objets; n > TextesRegles {
		v.echec("pack", "trop de texte hors des éléments de parcours, de l'équipement, des exemples et de « a_la_main » : %d Ko, %d au plus", n>>10, TextesRegles>>10)
	}
	if total > TextesMax {
		v.echec("pack", "trop de texte : %d Ko en tout, %d au plus", total>>10, TextesMax>>10)
	}
}

// poids : les octets de tous les textes de x, clés des tables comprises.
func poids(x reflect.Value) (n int) {
	switch x.Kind() {
	case reflect.String:
		return x.Len()
	case reflect.Pointer, reflect.Interface:
		if !x.IsNil() {
			return poids(x.Elem())
		}
	case reflect.Slice:
		for i := range x.Len() {
			n += poids(x.Index(i))
		}
	case reflect.Map:
		for i := x.MapRange(); i.Next(); {
			n += poids(i.Key()) + poids(i.Value())
		}
	case reflect.Struct:
		for i := range x.NumField() {
			n += poids(x.Field(i))
		}
	}
	return n
}

func (v *validation) entete() {
	p := v.p
	if p.Format != Format {
		v.echec("format", "« %s » attendu", Format)
	}
	if p.Version != Version {
		v.echec("version", "version %d attendue", Version)
	}
	if !cleValide(p.Cle) {
		v.echec("cle", "clé attendue (minuscules, chiffres et « _ », 40 au plus, commençant par une lettre ; ni « constructor » ni « prototype »)")
	}
	v.nom("titre", &p.Titre)
	v.court("revision", p.Revision)
	for _, k := range slices.Sorted(maps.Keys(p.Termes)) {
		if k != "origine" && k != "metier" && k != "niveau" {
			v.echec("termes."+k, "terme inconnu (origine, metier ou niveau)")
		}
		v.court("termes."+k, p.Termes[k])
	}
	v.taille("textes", len(p.Textes), ClesMax)
	for _, k := range slices.Sorted(maps.Keys(p.Listes)) {
		if k != "peuples_pnj" && k != "profils_pnj" {
			v.echec("listes."+k, "liste inconnue (peuples_pnj ou profils_pnj)")
		}
		v.taille("listes."+k, len(p.Listes[k]), ClesMax)
		for i, x := range p.Listes[k] {
			v.court(joindre("listes."+k, i), x)
		}
	}
}

// nom : obligatoire, sans espaces autour, borné.
func (v *validation) nom(chemin string, s *string) {
	*s = strings.TrimSpace(*s)
	if *s == "" {
		v.echec(chemin, "nom manquant")
	}
	v.court(chemin, *s)
}

func (v *validation) court(chemin, s string) {
	if utf8.RuneCountInString(s) > nomMax {
		v.echec(chemin, "%d caractères au plus", nomMax)
	}
}

func (v *validation) taille(chemin string, n, max int) {
	if n > max {
		v.echec(chemin, "%d entrées au plus", max)
	}
}

// section vérifie les clés d'une liste (format, unicité, nombre) et rend leur position.
func (v *validation) section(chemin string, n int, cle func(int) string) map[string]int {
	out := map[string]int{}
	v.taille(chemin, n, ClesMax)
	for i := range min(n, ClesMax) {
		k := cle(i)
		ou := joindre(joindre(chemin, i), "cle")
		if !cleValide(k) {
			v.echec(ou, "clé attendue (minuscules, chiffres et « _ », 40 au plus, commençant par une lettre ; ni « constructor » ni « prototype »)")
		}
		if _, vu := out[k]; vu {
			v.echec(ou, "clé « %.40s » en double", k)
		}
		out[k] = i
	}
	if _, sansCle := out[""]; v.releve != nil && (sansCle || n > ClesMax || v.trouee(chemin, n)) {
		out[trou], v.trous[chemin] = -1, true
	}
	return out
}

func (v *validation) choix(chemin, s string, permis ...string) {
	if !slices.Contains(permis, s) {
		l := strings.Join(slices.DeleteFunc(slices.Clone(permis), func(x string) bool { return x == "" }), ", ")
		attendu := "l'une de : " + l
		if slices.Contains(permis, "") {
			attendu += " (ou rien)"
		}
		v.attendre(chemin, attendu, "valeur « %.40s » inconnue (%s)", s, l)
	}
}

func (v *validation) connu(chemin, cle string, table map[string]int, quoi string) {
	if v.inconnu(table, cle) {
		v.attendre(chemin, clesDe(table), "%s « %.40s » inconnu(e)", quoi, cle)
	}
}

func (v *validation) cles() {
	p := v.p
	for i := range p.Symboles {
		p.Symboles[i].Nom = strings.TrimSpace(p.Symboles[i].Nom)
	}
	for i := range p.Des {
		p.Des[i].Nom = strings.TrimSpace(p.Des[i].Nom)
	}
	sansSymbole := v.releve != nil && (v.trouee("symboles", len(p.Symboles)) || slices.ContainsFunc(p.Symboles, func(x des.Symbole) bool { return x.Cle == "" }))
	v.jeu = des.NouveauJeu(p.Symboles, p.Des, func(chemin, format string, a ...any) {
		v.jeuFautif = true
		if sansSymbole && strings.HasSuffix(chemin, ".symboles") && strings.HasPrefix(format, "symbole ") {
			return // un symbole n'a pas pu être lu : c'est peut-être lui
		}
		v.echec(chemin, format, a...)
	})
	v.jeuFautif = v.jeuFautif || v.trouee("symboles", len(p.Symboles)) || v.trouee("des", len(p.Des))
	v.caracs = v.section("caracteristiques", len(p.Caracteristiques), func(i int) string { return p.Caracteristiques[i].Cle })
	v.ressources = v.section("ressources", len(p.Ressources), func(i int) string { return p.Ressources[i].Cle })
	v.competences = v.section("competences", len(p.Competences), func(i int) string { return p.Competences[i].Cle })
	v.champs = v.section("champs", len(p.Champs), func(i int) string { return p.Champs[i].Cle })
	v.derivees = v.section("derivees", len(p.Derivees), func(i int) string { return p.Derivees[i].Cle })
	v.groupes = v.section("groupes", len(p.Groupes), func(i int) string { return p.Groupes[i].Cle })
	v.attaques = v.section("attaques", len(p.Attaques), func(i int) string { return p.Attaques[i].Cle })
	v.jets = v.section("jets", len(p.Jets), func(i int) string { return p.Jets[i].Cle })
	v.section("tests", len(p.Tests), func(i int) string { return p.Tests[i].Cle })
	v.taille("tables", len(p.Tables), tablesMax)
	v.tables = v.section("tables", len(p.Tables), func(i int) string { return p.Tables[i].Cle })
	if p.Combat != nil {
		v.taille("combat.reserves", len(p.Combat.Reserves), reservesMax)
		v.reserves = v.section("combat.reserves", len(p.Combat.Reserves), func(i int) string { return p.Combat.Reserves[i].Cle })
	}
	v.repos = v.section("repos", len(p.Repos), func(i int) string { return p.Repos[i].Cle })
	v.types, v.etats = map[string]int{}, map[string]int{}
	if v.releve != nil && v.releve.retire("parcours") {
		v.types[trou] = -1
	}
	if v.releve != nil && v.releve.retire("combat") {
		illisible := map[string]int{trou: -1}
		v.etats, v.typesDegats, v.modesDegats, v.sauvegardes, v.reserves = illisible, illisible, illisible, illisible, illisible
	}
	if x := p.Parcours; x != nil {
		v.types = v.section("parcours.types", len(x.Types), func(i int) string { return x.Types[i].Cle })
	}
	if x := p.Combat; x != nil {
		v.etats = v.section("combat.etats", len(x.Etats), func(i int) string { return x.Etats[i].Cle })
		v.typesDegats = v.section("combat.types_degats", len(x.TypesDegats), func(i int) string { return x.TypesDegats[i].Cle })
		v.modesDegats = v.section("combat.modes_degats", len(x.ModesDegats), func(i int) string { return x.ModesDegats[i].Cle })
		v.sauvegardes = map[string]int{} // les doublons et les clés se disent avec les sauvegardes
		for i, s := range x.Sauvegardes {
			v.sauvegardes[s.Cle] = i
		}
		if _, sansCle := v.sauvegardes[""]; v.releve != nil && (sansCle || v.trouee("combat.sauvegardes", len(x.Sauvegardes))) {
			v.sauvegardes[trou] = -1
		}
	}
}

// Genres de champ et type qu'ils ont dans une formule.
var genresChamp = map[string]formules.Type{
	"nombre": formules.Nombre, "texte": formules.Texte, "choix": formules.Texte,
	"de": formules.Texte, "carac": formules.Texte, "coche": formules.Booleen,
}

// entrees : les paramètres qu'un jet reçoit du moteur, en plus du contexte commun.
var entrees = []string{"bonus", "defense", "crit", "difficulte", "valeur", "carac", "mod", "comp", "bonus_des", "divers"}

func (v *validation) portees() {
	p := v.p
	base := formules.Portee{"niveau": formules.Nombre}
	libre := formules.Portee{"niveau": formules.Nombre, "rang": formules.Nombre}
	v.bonusStable = maps.Clone(libre)
	for _, c := range p.Caracteristiques {
		base["carac."+c.Cle], libre["carac."+c.Cle] = formules.Nombre, formules.Nombre
		if c.Mod != "" {
			base["mod."+c.Cle], libre["mod."+c.Cle] = formules.Nombre, formules.Nombre
		}
	}
	for _, c := range p.Competences {
		base["comp."+c.Cle] = formules.Nombre
	}
	for _, d := range p.Derivees {
		base["v."+d.Cle] = formules.Nombre
	}
	for i, c := range p.Champs {
		t, ok := genresChamp[c.Genre]
		if !ok {
			v.echec(joindre(joindre("champs", i), "genre"), "genre « %.40s » inconnu (nombre, texte, choix, de, coche, carac)", c.Genre)
			t = formules.Texte
			v.douteux = append(v.douteux, "champ."+c.Cle)
		}
		base["champ."+c.Cle], libre["champ."+c.Cle] = t, t
	}
	for _, r := range p.Ressources {
		base["ressource."+r.Cle+".actuel"], base["ressource."+r.Cle+".max"] = formules.Nombre, formules.Nombre
	}
	v.fiche, v.bonusLibre = base, libre
	v.rang = maps.Clone(base)
	v.rang["rang"] = formules.Nombre
	v.progressionRang = maps.Clone(v.rang)
	v.progressionRang["origine"] = formules.Texte
	// Un bonus de caractéristique lit les modificateurs de base, sans effet : pas de cycle.
	v.bonusCarac = maps.Clone(v.bonusStable)
	for k, t := range libre {
		if strings.HasPrefix(k, "mod.") {
			v.bonusCarac[k] = t
		}
	}
	v.combat = maps.Clone(base)
	for k, t := range base {
		v.combat["att."+k], v.combat["cible."+k] = t, t
	}
	v.attaque = v.avecArme(v.combat)
	// La difficulté d'une zone ne lit que l'attaquant.
	v.difficulte = maps.Clone(v.combat)
	maps.DeleteFunc(v.difficulte, func(k string, _ formules.Type) bool { return strings.HasPrefix(k, "cible.") })
	v.jet = maps.Clone(v.attaque) // « arme.… » : donnée par une attaque seule (JamaisFournies)
	for _, k := range entrees {
		v.jet[k] = formules.Nombre
	}
	// Un bonus de champ lit les caractéristiques, mais aucun champ nombre.
	v.bonusChamp = maps.Clone(v.bonusLibre)
	for _, c := range p.Champs {
		if c.Genre == "nombre" {
			delete(v.bonusChamp, "champ."+c.Cle)
		}
	}
	// Une fois pour toutes : il peut y avoir des milliers de variantes.
	v.sansSeuil, v.avecSeuil = v.porteesJet(false), v.porteesJet(true)
}

// formule compile celle du chemin (vide : rien). Un type nul accepte un nombre ou un booléen ;
// combien n'est permis que dans le classement d'un jet.
func (v *validation) compiler(chemin, texte string, portee formules.Portee, t formules.Type, combien bool) *formules.Formule {
	if texte == "" || v.err != nil || v.decoule(chemin) {
		return nil
	}
	if v.nb++; v.nb > FormulesMax {
		if !v.tropDeFormules {
			v.tropDeFormules = true
			v.echec(chemin, "trop de formules (%d au plus par pack)", FormulesMax)
		}
		return nil
	}
	f, err := formules.Compiler(texte, portee)
	switch {
	case err != nil:
		v.formuleFausse(chemin, texte, portee, err)
	case t != 0 && f.Type() != t:
		if !v.litDouteux(texte) {
			v.attendre(chemin, "une formule qui donne un "+t.String(), "la formule doit donner un %s, pas un %s", t, f.Type())
		}
	case !combien && reCombien.MatchString(texte):
		v.echec(chemin, "« combien » ne s'emploie que dans les résultats, le compte, la marge, les paliers et les dépenses d'un jet")
	default:
		v.prog[chemin] = f
		return f
	}
	return nil
}

// formuleFausse : l'erreur d'une formule ; dans un relevé, chacun de ses noms inconnus.
func (v *validation) formuleFausse(chemin, texte string, portee formules.Portee, err error) {
	if v.releve == nil {
		v.echec(chemin, "%v", err)
		return
	}
	lue := portee
	if v.litDouteux(texte) { // un champ au genre inconnu : les autres noms se vérifient quand même
		lue = maps.Clone(portee)
		for _, t := range []formules.Type{formules.Nombre, formules.Texte, formules.Booleen} {
			for _, n := range v.douteux {
				for _, avant := range []string{"", "att.", "cible."} {
					lue[avant+n] = t
				}
			}
			var nom formules.NomInconnu
			if _, err = formules.Compiler(texte, lue); err == nil || errors.As(err, &nom) {
				break
			}
			err = nil
		}
		if err == nil {
			return
		}
	}
	premier := true
	for range 10 {
		var nom formules.NomInconnu
		if !errors.As(err, &nom) {
			break
		}
		if !v.nomDouteux(chemin, string(nom)) {
			v.signaler(&Erreur{Chemin: chemin, Msg: fmt.Sprintf("la formule « %s » lit un %v", couper(texte, recuMax), err), Attendu: nomsPermis(string(nom), portee), Recu: string(nom)}, !premier)
		}
		if premier {
			lue, premier = maps.Clone(lue), false
		}
		if _, vu := lue[string(nom)]; vu {
			return
		}
		lue[string(nom)] = formules.Nombre
		if _, err = formules.Compiler(texte, lue); err == nil {
			return
		}
	}
	if premier { // les autres fautes ne sont peut-être que la suite d'un nom inconnu
		v.echec(chemin, "%v", err)
	}
}

// citeNom : le nom entier figure dans la formule (« champ.q » n'est pas dans « champ.qualite »).
func citeNom(texte, nom string) bool {
	suite := func(c byte) bool {
		return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
	}
	for depuis := 0; ; {
		i := strings.Index(texte[depuis:], nom)
		if i < 0 {
			return false
		}
		i += depuis
		fin := i + len(nom)
		if (i == 0 || !suite(texte[i-1])) && (fin == len(texte) || !suite(texte[fin])) {
			return true
		}
		depuis = i + 1
	}
}

func (v *validation) litDouteux(texte string) bool {
	return slices.ContainsFunc(v.douteux, func(n string) bool { return citeNom(texte, n) })
}

func (v *validation) nombre(chemin, texte string, portee formules.Portee) *formules.Formule {
	return v.compiler(chemin, texte, portee, formules.Nombre, false)
}

func (v *validation) booleen(chemin, texte string, portee formules.Portee) {
	v.compiler(chemin, texte, portee, formules.Booleen, false)
}

func (v *validation) obligatoire(chemin, texte string) {
	if texte == "" {
		v.echec(chemin, "formule manquante")
	}
}

func (v *validation) valeurs() {
	p := v.p
	mod := formules.Portee{"valeur": formules.Nombre}
	for i := range p.Caracteristiques {
		c, ou := &p.Caracteristiques[i], joindre("caracteristiques", i)
		v.nom(ou+".nom", &c.Nom)
		v.court(ou+".abrege", c.Abrege)
		if c.Max != 0 && c.Min > c.Max {
			v.echec(ou+".max", "le maximum est sous le minimum")
		}
		if f := v.nombre(ou+".mod", c.Mod, mod); f != nil {
			if f.AppelleModDe() {
				v.echec(ou+".mod", "mod_de n'est pas permis ici")
			}
			v.sans["mod."+c.Cle] = f
		}
	}
	vie := false
	for i := range p.Ressources {
		r, ou := &p.Ressources[i], joindre("ressources", i)
		v.nom(ou+".nom", &r.Nom)
		v.court(ou+".abrege", r.Abrege)
		v.choix(ou+".role", r.Role, "", RoleVie)
		if r.Role == RoleVie {
			if vie {
				v.echec(ou+".role", "une seule ressource peut avoir le rôle « vie »")
			}
			vie = true
		}
		v.choix(ou+".depart", r.Depart, "", "max")
		if r.Max != "" && r.MaxSais {
			v.echec(ou+".max", "le maximum est saisi ou calculé, pas les deux")
		}
		if f := v.nombre(ou+".max", r.Max, v.fiche); f != nil {
			v.sans["ressource."+r.Cle+".max"] = f
		}
	}
	for i := range p.Competences {
		c, ou := &p.Competences[i], joindre("competences", i)
		v.nom(ou+".nom", &c.Nom)
		if c.Carac != "" {
			v.connu(ou+".carac", c.Carac, v.caracs, "caractéristique")
		}
		if c.Saisie == "" {
			c.Saisie = "points"
		}
		v.choix(ou+".saisie", c.Saisie, "points", "coche", "aucune")
		portee := v.fiche
		if c.Saisie == "coche" { // 1 si la case est cochée
			portee = maps.Clone(v.fiche)
			portee["saisie"] = formules.Nombre
		}
		if f := v.nombre(ou+".base", c.Base, portee); f != nil {
			v.sans["comp."+c.Cle] = f
		}
	}
	for i := range p.Champs {
		c, ou := &p.Champs[i], joindre("champs", i)
		v.nom(ou+".nom", &c.Nom)
		v.court(ou+".vide", c.Vide)
		v.taille(ou+".options", len(c.Options), ClesMax)
		for j, o := range c.Options {
			v.court(joindre(ou+".options", j), o)
		}
		if c.Genre == "carac" {
			for j, o := range c.Options {
				v.connu(joindre(ou+".options", j), o, v.caracs, "caractéristique")
			}
		}
		if c.Genre == "choix" && len(c.Options) == 0 {
			v.echec(ou+".options", "un choix demande des options")
		}
		if (c.Min != nil || c.Max != nil) && c.Genre != "nombre" {
			v.echec(ou, "min et max ne valent que pour le genre « nombre »")
		}
		if c.Min != nil && c.Max != nil && *c.Min > *c.Max {
			v.echec(ou+".max", "le maximum est sous le minimum")
		}
		if c.Defaut != nil {
			v.valeurChamp(ou+".defaut", *c, c.Defaut)
		}
	}
	for i := range p.Derivees {
		d, ou := &p.Derivees[i], joindre("derivees", i)
		v.nom(ou+".nom", &d.Nom)
		v.court(ou+".abrege", d.Abrege)
		v.obligatoire(ou+".formule", d.Formule)
		if f := v.nombre(ou+".formule", d.Formule, v.fiche); f != nil {
			v.sans["v."+d.Cle] = f
		}
		if f := v.compiler(ou+".si", d.Si, v.fiche, formules.Booleen, false); f != nil {
			v.autre["v."+d.Cle] = append(v.autre["v."+d.Cle], f)
		}
	}
	for i := range p.Groupes {
		g, ou := &p.Groupes[i], joindre("groupes", i)
		v.nom(ou+".nom", &g.Nom)
		if len(g.Cibles) == 0 {
			v.echec(ou+".cibles", "au moins une cible")
		}
		v.taille(ou+".cibles", len(g.Cibles), 40)
		vues := map[string]bool{}
		for j, c := range g.Cibles {
			x := joindre(ou+".cibles", j)
			if genre, _, _ := strings.Cut(c, "."); genre != "v" && genre != "comp" {
				v.echec(x, "une valeur dérivée (v.x) ou une compétence (comp.x) attendue")
			}
			v.cible(x, c)
			if vues[c] {
				v.echec(x, "cible « %.60s » en double", c)
			}
			vues[c] = true
		}
	}
}

// valeurChamp : la valeur convient au genre du champ.
func (v *validation) valeurChamp(chemin string, c Champ, val any) {
	switch x := val.(type) {
	case float64:
		if c.Genre == "nombre" && x == math.Trunc(x) && math.Abs(x) <= nombreAbsMax &&
			(c.Min == nil || int(x) >= *c.Min) && (c.Max == nil || int(x) <= *c.Max) {
			return
		}
	case bool:
		if c.Genre == "coche" {
			return
		}
	case string:
		v.court(chemin, x)
		switch c.Genre {
		case "texte":
			return
		case "choix", "de":
			if x == "" || len(c.Options) == 0 || slices.Contains(c.Options, x) {
				return
			}
		case "carac":
			if _, ok := v.caracs[x]; x == "" || ok && (len(c.Options) == 0 || slices.Contains(c.Options, x)) {
				return
			}
		}
	}
	v.echec(chemin, "valeur qui ne convient pas au genre « %s » (ou hors des options ou des bornes)", c.Genre)
}

// graphe refuse les cycles entre valeurs et rend leur ordre de calcul. formules.Ordonner ne prend
// qu'une formule par valeur ; une valeur dérivée en a deux (formule et si).
func (v *validation) graphe() []string {
	if v.err != nil {
		return nil
	}
	deps := map[string][]string{}
	var mods []string
	for _, k := range slices.Sorted(maps.Keys(v.sans)) {
		if strings.HasPrefix(k, "mod.") {
			mods = append(mods, k)
		}
	}
	for k, f := range v.sans {
		for _, g := range append([]*formules.Formule{f}, v.autre[k]...) {
			deps[k] = append(deps[k], g.Noms()...)
			if g.AppelleModDe() {
				deps[k] = append(deps[k], mods...)
			}
		}
		slices.Sort(deps[k])
		deps[k] = slices.Compact(deps[k])
	}
	etat := map[string]int{}
	var ordre, pile []string
	var visiter func(string)
	visiter = func(k string) {
		if v.err != nil || etat[k] == 2 {
			return
		}
		if etat[k] == 1 {
			cycle := append(slices.Clone(pile[slices.Index(pile, k):]), k)
			v.echec(v.cheminValeur(k), "les formules se renvoient l'une à l'autre : %s", strings.Join(cycle, " → "))
			return
		}
		etat[k] = 1
		pile = append(pile, k)
		for _, d := range deps[k] {
			// une jauge pleine vaut son maximum : son actuel en dépend
			if r, ok := strings.CutSuffix(d, ".actuel"); ok {
				d = r + ".max"
			}
			if _, ok := v.sans[d]; ok {
				visiter(d)
			}
		}
		pile = pile[:len(pile)-1]
		etat[k] = 2
		ordre = append(ordre, k)
	}
	for _, k := range slices.Sorted(maps.Keys(v.sans)) {
		visiter(k)
	}
	return ordre
}

func (v *validation) cheminValeur(k string) string {
	parties := strings.Split(k, ".")
	switch parties[0] {
	case "mod":
		return joindre("caracteristiques", v.caracs[parties[1]]) + ".mod"
	case "comp":
		return joindre("competences", v.competences[parties[1]]) + ".base"
	case "v":
		return joindre("derivees", v.derivees[parties[1]]) + ".formule"
	}
	return joindre("ressources", v.ressources[parties[1]]) + ".max"
}

func (v *validation) attaquesEtJets() {
	p := v.p
	for i := range p.Attaques {
		a, ou := &p.Attaques[i], joindre("attaques", i)
		v.nom(ou+".nom", &a.Nom)
		if a.Jet != "" {
			v.connu(ou+".jet", a.Jet, v.jets, "jet")
		}
		v.nombre(ou+".bonus", a.Bonus, v.attaque)
		v.nombre(ou+".degats_plus", a.DegatsPlus, v.attaque)
		v.nombre(ou+".contre", a.Contre, v.attaque)
		v.attaqueNeuve(ou, a)
		v.typeDegats(ou+".type_degats", a.TypeDegats)
		if _, ok := v.jets[a.Jet]; len(a.Tables) > 0 && (ok || a.Jet == "" || v.releve == nil) {
			paliers := p.PaliersDe(a.Jet)
			for _, k := range slices.Sorted(maps.Keys(a.Tables)) {
				if !slices.Contains(paliers, k) {
					v.echec(joindre(ou+".tables", k), "palier « %.40s » inconnu ; ceux du jet : %s", k, strings.Join(paliers, ", "))
				}
				v.obligatoire(joindre(ou+".tables", k), a.Tables[k])
				v.table(joindre(ou+".tables", k), a.Tables[k])
			}
		}
	}
	for i := range p.Jets {
		v.unJet(joindre("jets", i), &p.Jets[i])
	}
	if p.Combat == nil || v.err != nil {
		return
	}
	for i, a := range p.Attaques {
		if a.Jet != "" && a.Contre == "" && v.lit(v.jets[a.Jet], "defense") {
			v.echec(joindre("attaques", i)+".contre", "ce que vise l'attaque manque (« cible.v.… ») : son jet lit « defense »")
		}
	}
}

// attaqueNeuve : dégâts selon le jet et défenses opposées d'une attaque (lot 5).
func (v *validation) attaqueNeuve(ou string, a *Attaque) {
	j, aJet := v.jets[a.Jet]
	if a.Jet == "" {
		aJet = false
	}
	inconnu := !aJet && v.releve != nil && (a.Jet != "" || v.decoule(ou+".jet")) // déjà dit : rien à en conclure
	if a.DegatsJet != "" {
		if !aJet && !inconnu {
			v.echec(ou+".degats_jet", "l'attaque n'a pas de jet")
		}
	}
	seuil := inconnu || aJet && v.aSeuil(j)
	v.duCoup(ou+".degats_jet", a.DegatsJet, seuil, nil, formules.Nombre)
	v.touche(ou, a, seuil)
	v.taille(ou+".defenses", len(a.Defenses), ClesMax)
	if len(a.Defenses) == 0 {
		return
	}
	if !inconnu && (!aJet || v.p.Jets[j].Opposition == nil) {
		v.echec(ou+".defenses", "le jet de l'attaque doit avoir une « opposition »")
	}
	v.section(ou+".defenses", len(a.Defenses), func(i int) string { return a.Defenses[i].Cle })
	for i := range a.Defenses {
		d, o := &a.Defenses[i], joindre(ou+".defenses", i)
		v.nom(o+".nom", &d.Nom)
		v.obligatoire(o+".valeur", d.Valeur)
		v.nombre(o+".valeur", d.Valeur, v.attaque)
	}
}

// aSeuil : le jet n en a un, même illisible.
func (v *validation) aSeuil(n int) bool {
	return v.p.Jets[n].Seuil != "" || v.decoule(joindre("jets", n)+".seuil")
}

// lit : une formule du jet n lit ce nom.
func (v *validation) lit(n int, nom string) bool {
	ou := joindre("jets", n) + "."
	for chemin, f := range v.prog {
		if strings.HasPrefix(chemin, ou) && slices.Contains(f.Noms(), nom) {
			return true
		}
	}
	return false
}

// bonus vérifie cible et formule. Pour qu'aucun bonus ne puisse créer de cycle : celui qui porte
// sur une caractéristique lit niveau, rang et les modificateurs de base (sans effet) ; les autres
// lisent aussi les entrées et les modificateurs (sauf les champs nombre quand la cible en est un),
// jamais une valeur calculée. impose, s'il est donné, remplace la portée (créatures : rang seul).
func (v *validation) bonus(chemin string, liste []Bonus, impose formules.Portee) {
	v.taille(chemin, len(liste), 40)
	for i, b := range liste {
		ou := joindre(chemin, i)
		portee := v.bonusLibre
		genre := v.cible(ou+".cible", b.Cible)
		switch genre {
		case "carac":
			portee = v.bonusCarac
		case "champ":
			portee = v.bonusChamp
		}
		if impose != nil {
			portee = impose
		}
		v.obligatoire(ou+".valeur", b.Valeur)
		if f := v.nombre(ou+".valeur", b.Valeur, portee); f != nil && f.AppelleModDe() && impose != nil {
			v.echec(ou+".valeur", "mod_de n'est pas permis ici")
		}
	}
}

// cible vérifie la cible d'un bonus et rend son genre.
func (v *validation) cible(ou, c string) string {
	genre, cle, _ := strings.Cut(c, ".")
	// un effet temporaire vise aussi les dégâts d'une attaque et l'arme choisie
	if v.effet && ((genre == "degats" && cle != "") || genre == "arme") {
		if genre == "arme" && cle != "attaque" && cle != "degats" {
			v.echec(ou, "arme.attaque ou arme.degats attendu")
		} else if genre == "degats" {
			v.connu(ou, cle, v.attaques, "attaque")
		}
		return genre
	}
	switch genre {
	case "crit":
		if cle != "" {
			v.echec(ou, "cible inconnue")
		}
	case "degats":
		if cle != "" {
			v.echec(ou, "cible inconnue")
		}
	case "resiste":
		type_, mode, _ := strings.Cut(cle, ".")
		v.connu(ou, type_, v.typesDegats, "type de dégâts")
		v.connu(ou, mode, v.modesDegats, "mode de dégâts")
	case "carac":
		v.connu(ou, cle, v.caracs, "caractéristique")
	case "comp":
		v.connu(ou, cle, v.competences, "compétence")
	case "v":
		v.connu(ou, cle, v.derivees, "valeur dérivée")
	case "groupe":
		v.connu(ou, cle, v.groupes, "groupe de cibles")
	case "champ":
		if j, ok := v.champs[cle]; (!ok || v.p.Champs[j].Genre != "nombre") && !v.champDouteux(cle) {
			v.echec(ou, "champ de genre nombre attendu")
		}
	case "ressource":
		r, ok := strings.CutSuffix(cle, ".max")
		if !ok {
			v.echec(ou, "ressource.<clé>.max attendu")
		}
		v.connu(ou, r, v.ressources, "ressource")
	default:
		v.echec(ou, "cible « %.60s » inconnue (carac, comp, v, groupe, champ, ressource.x.max, resiste.type.mode, degats)", c)
	}
	return genre
}

// champDouteux : ce champ, ou son genre, n'a pas pu être lu.
func (v *validation) champDouteux(cle string) bool {
	_, ok := v.champs[cle]
	return !ok && aTrou(v.champs) || slices.Contains(v.douteux, "champ."+cle)
}

// champDe : « champ.<cle> » désignant un champ de genre « de ».
func (v *validation) champDe(chemin, ref string) {
	cle, ok := strings.CutPrefix(ref, "champ.")
	j, connu := v.champs[cle]
	if v.champDouteux(cle) {
		return
	}
	if !ok || !connu || v.p.Champs[j].Genre != "de" {
		v.echec(chemin, "« champ.<clé> » désignant un champ de genre « de » attendu, ou des dés (« 2d6 »)")
	} else if v.p.Champs[j].MJ {
		v.echec(chemin, "le joueur lance ce dé : son champ ne peut pas être réservé au MJ")
	}
}

func (v *validation) progression() {
	p := v.p
	if x := p.Progression; x != nil {
		if x.NiveauMax < 0 || x.Points < 0 {
			v.echec("progression", "niveau_max et points positifs attendus")
		}
		if x.NiveauMax > NiveauMax {
			v.echec("progression.niveau_max", "%d au plus", NiveauMax)
		}
		v.taille("progression.gains", len(x.Gains), ClesMax)
		for i, g := range x.Gains {
			ou := joindre("progression.gains", i)
			cle, ok := strings.CutPrefix(g.Cible, "ressource.")
			cle, ok2 := strings.CutSuffix(cle, ".max")
			j, connu := v.ressources[cle]
			if !ok || !ok2 || !connu && !aTrou(v.ressources) || connu && p.Ressources[j].Max != "" {
				v.echec(ou+".cible", "« ressource.<clé>.max » d'une ressource au maximum saisi attendu")
			}
			portee := v.fiche
			if g.De != "" {
				v.desDe(ou+".de", g.De)
				portee = maps.Clone(v.fiche)
				portee["de_saisi"] = formules.Nombre
			}
			v.obligatoire(ou+".formule", g.Formule)
			v.nombre(ou+".formule", g.Formule, portee)
		}
		v.nombre("progression.cout_rang", x.CoutRang, v.progressionRang)
		v.booleen("progression.rang_permis", x.RangPermis, v.progressionRang)
		v.section("progression.etapes", len(x.Etapes), func(i int) string { return x.Etapes[i].Cle })
		for i := range x.Etapes {
			e, ou := &x.Etapes[i], joindre("progression.etapes", i)
			v.nom(ou+".nom", &e.Nom)
			v.taille(ou+".niveaux", len(e.Niveaux), ClesMax)
			if len(e.Niveaux) == 0 || slices.Min(e.Niveaux) < 1 {
				v.echec(ou+".niveaux", "des niveaux à partir de 1 attendus")
			}
		}
	}
	for i := range p.Repos {
		r, ou := &p.Repos[i], joindre("repos", i)
		v.nom(ou+".nom", &r.Nom)
		portee := v.fiche
		if r.De != "" {
			v.desDe(ou+".de", r.De)
			portee = maps.Clone(v.fiche)
			portee["de_lance"] = formules.Nombre
		}
		for _, t := range []struct {
			nom   string
			table map[string]string
		}{{"cout", r.Cout}, {"rend", r.Rend}} {
			v.taille(ou+"."+t.nom, len(t.table), ClesMax)
			for _, k := range slices.Sorted(maps.Keys(t.table)) {
				c := joindre(ou+"."+t.nom, k)
				v.connu(c, k, v.ressources, "ressource")
				v.obligatoire(c, t.table[k])
				v.nombre(c, t.table[k], portee)
			}
		}
	}
}

func (v *validation) feuille() {
	p := v.p
	if p.Feuille == nil {
		return
	}
	v.taille("feuille.pages", len(p.Feuille.Pages), 20)
	places := map[string]bool{} // les blocs sans clés ne se placent qu'une fois
	for i, page := range p.Feuille.Pages {
		ou := joindre("feuille.pages", i)
		v.court(ou+".titre", page.Titre)
		v.taille(ou+".colonnes", len(page.Colonnes), 8)
		for j, colonne := range page.Colonnes {
			c := joindre(ou+".colonnes", j)
			v.taille(c, len(colonne), 50)
			for k, b := range colonne {
				v.bloc(joindre(c, k), b)
				if blocsSansCle[b.Bloc] {
					if places[b.Bloc] {
						v.echec(joindre(c, k)+".bloc", "bloc « %s » déjà placé", b.Bloc)
					}
					places[b.Bloc] = true
				}
			}
		}
	}
	v.taille("feuille.masques", len(p.Feuille.Masques), 50)
	if len(p.Feuille.Masques) > 0 && len(p.Feuille.Pages) == 0 {
		v.echec("feuille.masques", "demande une mise en page (« pages »)")
	}
	for i, b := range p.Feuille.Masques {
		v.bloc(joindre("feuille.masques", i), b)
	}
}

// blocsSansCle : les blocs que le code remplit seul.
var blocsSansCle = map[string]bool{"inventaire": true, "monnaies": true, "identite": true, "capacites": true, "effets": true,
	"utilisations": true, "niveaux": true, "repos": true, "notes": true}

func (v *validation) bloc(ou string, b Bloc) {
	v.court(ou+".titre", b.Titre)
	listes := map[string]map[string]int{
		"caracteristiques": v.caracs, "ressources": v.ressources, "derivees": v.derivees,
		"attaques": v.attaques, "competences": v.competences, "champs": v.champs,
	}
	table, aCles := listes[b.Bloc]
	if v.decoule(ou + ".bloc") {
		return
	}
	switch {
	case aCles:
		v.taille(ou+".cles", len(b.Cles), ClesMax)
		for i, k := range b.Cles {
			v.connu(joindre(ou+".cles", i), k, table, "clé")
		}
	case b.Bloc != "parcours" && b.Bloc != "texte" && !blocsSansCle[b.Bloc]:
		v.echec(ou+".bloc", "bloc « %.40s » inconnu", b.Bloc)
	case len(b.Cles) > 0:
		v.echec(ou+".cles", "ce bloc n'a pas de clés")
	}
	if b.Bloc == "parcours" {
		v.connu(ou+".type", b.Type, v.types, "type de parcours")
	} else if b.Type != "" {
		v.echec(ou+".type", "réservé au bloc « parcours »")
	}
	if b.Bloc == "texte" {
		if j, ok := v.champs[b.Champ]; (!ok || v.p.Champs[j].Genre != "texte") && !v.champDouteux(b.Champ) {
			v.echec(ou+".champ", "champ de genre texte attendu")
		}
	} else if b.Champ != "" {
		v.echec(ou+".champ", "réservé au bloc « texte »")
	}
}

func (v *validation) equipement() {
	p := v.p
	places := v.section("emplacements", len(p.Emplacements), func(i int) string { return p.Emplacements[i].Cle })
	for i := range p.Emplacements {
		e, ou := &p.Emplacements[i], joindre("emplacements", i)
		v.nom(ou+".nom", &e.Nom)
		if e.Nombre < 0 || e.Nombre > 10 {
			v.echec(ou+".nombre", "de 0 à 10")
		}
		v.taille(ou+".occupe", len(e.Occupe), 6)
		for j, o := range e.Occupe {
			v.connu(joindre(ou+".occupe", j), o, places, "emplacement")
		}
	}
	v.section("monnaies", len(p.Monnaies), func(i int) string { return p.Monnaies[i].Cle })
	for i := range p.Monnaies {
		m, ou := &p.Monnaies[i], joindre("monnaies", i)
		v.nom(ou+".nom", &m.Nom)
		m.Abrege = strings.TrimSpace(m.Abrege)
		v.court(ou+".abrege", m.Abrege)
		if m.Vaut < 1 {
			v.echec(ou+".vaut", "1 au moins")
		}
	}
}

func (v *validation) combats() {
	c := v.p.Combat
	if c == nil {
		return
	}
	v.nombre("combat.initiative", c.Initiative, v.fiche)
	v.taille("combat.egalite", len(c.Egalite), 10)
	for i, e := range c.Egalite {
		ou := joindre("combat.egalite", i)
		if e != "camp" {
			v.obligatoire(ou, e)
			v.nombre(ou, e, v.fiche)
		}
	}
	v.taille("combat.budget", len(c.Budget), 10)
	for i, ligne := range c.Budget {
		ou := joindre("combat.budget", i)
		if len(ligne) == 0 || len(ligne) > 5 {
			v.echec(ou, "de 1 à 5 actions")
		}
		for j, a := range ligne {
			v.choix(joindre(ou, j), a, "attaque", "mouvement", "limitee")
		}
	}
	if t := c.Test; t != nil {
		v.connu("combat.test.jet", t.Jet, v.jets, "jet")
		if j, ok := v.jets[t.Jet]; ok {
			if !v.aSeuil(j) {
				v.echec("combat.test.jet", "un jet qui a un seuil est attendu")
			}
			if v.lit(j, "defense") {
				v.echec("combat.test.jet", "un test n'a pas de « defense » : son jet lit « difficulte »")
			}
			if t.Superieure != "" && !slices.ContainsFunc(v.p.Jets[j].Variantes, func(x Variante) bool { return x.Cle == t.Superieure }) {
				v.echec("combat.test.superieure", "variante « %.40s » inconnue", t.Superieure)
			}
		}
	}
	for _, l := range []struct {
		nom  string
		cles []string
	}{{"combat.ressources", c.Ressources}, {"combat.afficheur", c.Afficheur}} {
		vues := map[string]bool{}
		for i, k := range l.cles {
			ou := joindre(l.nom, i)
			v.connu(ou, k, v.ressources, "ressource")
			if j, ok := v.ressources[k]; ok && v.p.Ressources[j].Role == RoleVie {
				v.echec(ou, "la vie y est toujours")
			}
			if vues[k] {
				v.echec(ou, "« %.40s » en double", k)
			}
			vues[k] = true
		}
	}
	for i, k := range c.Afficheur {
		if !slices.Contains(v.p.RessourcesCombat(), k) {
			v.echec(joindre("combat.afficheur", i), "« %.40s » n'est pas une ressource du combat", k)
		}
	}
	reduction := maps.Clone(v.combat)
	reduction["degats"] = formules.Nombre
	v.reductionDuCoup(c)
	v.nombre("combat.reduction_sans_jet", c.ReductionSansJet, reduction)
	v.lesReserves(c)
	v.sauvegardesEtPertes(c)
	v.degats(c)
	for i := range c.Etats {
		e, ou := &c.Etats[i], joindre("combat.etats", i)
		v.nom(ou+".nom", &e.Nom)
		v.bonus(ou+".bonus", e.Bonus, nil)
		v.choix(ou+".action", e.Action, "", "attaque", "limitee")
		v.choix(ou+".fin", e.Fin, "", "round", "tour")
		v.taille(ou+".jets", len(e.Jets), ClesMax)
		for _, k := range slices.Sorted(maps.Keys(e.Jets)) {
			x, o := e.Jets[k], joindre(ou+".jets", k)
			v.connu(o, k, v.jets, "jet")
			v.nombre(o+".modificateur", x.Modificateur, v.jet)
			if x.FacesMax != 0 && (x.FacesMax < 2 || x.FacesMax > 1000) {
				v.echec(o+".faces_max", "de 2 à 1000")
			}
			if j, ok := v.jets[k]; ok && x.Variante != "" &&
				!slices.ContainsFunc(v.p.Jets[j].Variantes, func(y Variante) bool { return y.Cle == x.Variante }) {
				v.echec(o+".variante", "variante « %.40s » inconnue", x.Variante)
			}
		}
	}
}

// degats : les types et les modes de dégâts (projet 21).
func (v *validation) degats(c *Combat) {
	for i := range c.TypesDegats {
		x, ou := &c.TypesDegats[i], joindre("combat.types_degats", i)
		if x.Cle == modele.SansType {
			v.echec(ou+".cle", "« %s » est réservée", modele.SansType)
		}
		v.nom(ou+".nom", &x.Nom)
	}
	portee := formules.Portee{"degats": formules.Nombre, "valeur": formules.Nombre}
	for i := range c.ModesDegats {
		x, ou := &c.ModesDegats[i], joindre("combat.modes_degats", i)
		if x.Cle == modele.SansType {
			v.echec(ou+".cle", "« %s » est réservée", modele.SansType)
		}
		v.nom(ou+".nom", &x.Nom)
		v.obligatoire(ou+".formule", x.Formule)
		if f := v.nombre(ou+".formule", x.Formule, portee); f != nil && f.AppelleModDe() {
			v.echec(ou+".formule", "mod_de n'est pas permis ici")
		}
	}
}

// typeDegats : vide, « aucun » (sans type) ou un type du pack.
func (v *validation) typeDegats(chemin, cle string) {
	if cle != "" && cle != modele.SansType {
		v.connu(chemin, cle, v.typesDegats, "type de dégâts")
	}
}

// sauvegardesEtPertes : les jets que le MJ demande à des combattants (lot 5).
func (v *validation) sauvegardesEtPertes(c *Combat) {
	v.section("combat.sauvegardes", len(c.Sauvegardes), func(i int) string { return c.Sauvegardes[i].Cle })
	for i := range c.Sauvegardes {
		x, ou := &c.Sauvegardes[i], joindre("combat.sauvegardes", i)
		v.nom(ou+".nom", &x.Nom)
		v.connu(ou+".jet", x.Jet, v.jets, "jet")
		v.nombre(ou+".bonus", x.Bonus, v.fiche)
		if j, ok := v.jets[x.Jet]; ok {
			if !v.aSeuil(j) {
				v.echec(ou+".jet", "un jet qui a un seuil est attendu (la difficulté)")
			}
			if v.lit(j, "defense") {
				v.echec(ou+".jet", "une sauvegarde n'a pas de « defense » : son jet lit « difficulte »")
			}
		}
	}
	v.section("combat.pertes", len(c.Pertes), func(i int) string { return c.Pertes[i].Cle })
	for i := range c.Pertes {
		x, ou := &c.Pertes[i], joindre("combat.pertes", i)
		v.nom(ou+".nom", &x.Nom)
		v.connu(ou+".ressource", x.Ressource, v.ressources, "ressource")
		v.connu(ou+".jet", x.Jet, v.jets, "jet")
		v.obligatoire(ou+".valeur", x.Valeur)
		v.nombre(ou+".valeur", x.Valeur, v.fiche)
		if j, ok := v.jets[x.Jet]; ok && v.lit(j, "defense") {
			v.echec(ou+".jet", "une perte n'a pas de « defense »")
		}
	}
}
