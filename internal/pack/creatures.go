package pack

import (
	"maps"
	"slices"
	"strings"

	"github.com/Tchyze/cof_dm/internal/formules"
)

// Creatures : le bestiaire et son créateur. Champs : les valeurs d'une créature (caractéristiques,
// ressources, dérivées ou champs de la feuille). Un modèle donne les valeurs de départ, les ajouts,
// réunis en groupes, les modifient par rangs.
type Creatures struct {
	Champs     []string `json:"champs,omitempty"`
	Tailles    []Choix  `json:"tailles,omitempty"`
	Categories []Choix  `json:"categories,omitempty"`
	Archetypes []Choix  `json:"archetypes,omitempty"`
	Modeles    []Modele `json:"modeles,omitempty"`
	Groupes    []Groupe `json:"groupes,omitempty"` // appliqués dans cet ordre
	Ajouts     []Ajout  `json:"ajouts,omitempty"`
	Options    []Option `json:"options,omitempty"`
	Alertes    []Alerte `json:"alertes,omitempty"`
	// Detail : les valeurs citées par la ligne de détail du modèle.
	Detail []Libelle `json:"detail,omitempty"`
	// Ce qui suit sert au créateur à l'écran, pas au calcul.
	Armes           []Arme            `json:"armes,omitempty"` // dé qui remplace celui du modèle
	TaillesSansArme []string          `json:"tailles_sans_arme,omitempty"`
	MotsCles        []GroupeMots      `json:"mots_cles,omitempty"`
	Textes          map[string]string `json:"textes,omitempty"`
}

// Choix d'une liste.
type Choix struct {
	Cle         string `json:"cle"`
	Nom         string `json:"nom"`
	Description string `json:"description,omitempty"`
}

// Modele de créature. Sans archétype, il est le seul de sa taille.
type Modele struct {
	Cle         string         `json:"cle"`
	Nom         string         `json:"nom,omitempty"`
	Taille      string         `json:"taille,omitempty"`
	Categorie   string         `json:"categorie,omitempty"`
	Archetype   string         `json:"archetype,omitempty"`
	Valeurs     map[string]int `json:"valeurs,omitempty"`
	Degats      string         `json:"degats,omitempty"`      // « 1d8+2 »
	Superieures []string       `json:"superieures,omitempty"` // caractéristiques supérieures
	Puissance   float64        `json:"puissance,omitempty"`
}

// Groupe d'ajouts. Exclusif : un seul à la fois (clé inconnue : le premier). RangMax : 0, sans
// limite. Puissance : ce qu'ajoute un ajout du groupe (formule de « rang », « puissance » du
// modèle et « rangs.<groupe> »). Detail : valeurs citées par la ligne de détail. Capacites : chaque
// ajout pris écrit ses capacités.
type Groupe struct {
	Cle       string    `json:"cle"`
	Nom       string    `json:"nom,omitempty"`
	Exclusif  bool      `json:"exclusif,omitempty"`
	RangMax   int       `json:"rang_max,omitempty"`
	Puissance string    `json:"puissance,omitempty"`
	Detail    []Libelle `json:"detail,omitempty"`
	Capacites bool      `json:"capacites,omitempty"`
}

// Libelle : une valeur citée dans un détail. Cible : comme un bonus. Signe : « +4 ».
type Libelle struct {
	Cible string `json:"cible"`
	Nom   string `json:"nom"`
	Signe bool   `json:"signe,omitempty"`
}

// Ajout à un modèle, par rangs. Bonus : formules de « rang » (« degats » : ajouté aux dégâts).
// Superieures : caractéristiques accordées ; SuperieuresChoix : une au choix (la première par
// défaut).
type Ajout struct {
	Cle              string   `json:"cle"`
	Nom              string   `json:"nom"`
	Groupe           string   `json:"groupe,omitempty"`
	Description      string   `json:"description,omitempty"`
	RangMax          int      `json:"rang_max,omitempty"`
	Puissance        string   `json:"puissance,omitempty"` // vide : celle du groupe
	Bonus            []Bonus  `json:"bonus,omitempty"`
	DesDegats        *DesPlus `json:"des_degats,omitempty"`
	Tables           []Table  `json:"tables,omitempty"`
	Superieures      []string `json:"superieures,omitempty"`
	SuperieuresChoix []string `json:"superieures_choix,omitempty"`
	Capacites        []string `json:"capacites,omitempty"` // noms, par rang
	Page             int      `json:"page,omitempty"`
	Remarque         string   `json:"remarque,omitempty"`
}

// DesPlus : des dés ajoutés aux dégâts, fondus avec ceux du modèle s'ils ont les mêmes faces.
type DesPlus struct {
	Nombre string `json:"nombre"`
	Faces  int    `json:"faces"`
}

// Table : une valeur selon le rang atteint (0 au-delà). Cumul : somme (défaut) ou max. Resume :
// ligne de détail finale quand la valeur est positive, « {n} » la remplaçant.
type Table struct {
	Cible   string `json:"cible"`
	Valeurs []int  `json:"valeurs"`
	Cumul   string `json:"cumul,omitempty"`
	Resume  string `json:"resume,omitempty"`
}

// Option : une case à cocher du créateur.
type Option struct {
	Cle       string  `json:"cle"`
	Nom       string  `json:"nom"`
	Puissance float64 `json:"puissance,omitempty"`
	Texte     string  `json:"texte,omitempty"` // ajouté aux capacités
}

// Alerte quand la condition est vraie (noms : « puissance », « rangs.<groupe> », « nombre.<groupe> »).
type Alerte struct {
	Si    string `json:"si"`
	Texte string `json:"texte"`
}

// Arme : De vide, celui du modèle.
type Arme struct {
	Cle string `json:"cle"`
	Nom string `json:"nom"`
	De  string `json:"de,omitempty"`
}

// GroupeMots : des mots-clés proposés pour les caractéristiques que le MJ saisit.
type GroupeMots struct {
	Cle  string   `json:"cle"`
	Nom  string   `json:"nom,omitempty"`
	Mots []MotCle `json:"mots,omitempty"`
}

// MotCle : un mot et la valeur qu'il propose.
type MotCle struct {
	Nom    string `json:"nom"`
	Valeur int    `json:"valeur"`
}

// cleCible : le champ de créature qu'une cible désigne (« ressource.x.max » : x).
func cleCible(c string) string {
	_, cle, ok := strings.Cut(c, ".")
	if !ok {
		return c
	}
	return strings.TrimSuffix(cle, ".max")
}

// porteesCreature : les noms d'une puissance de groupe ou d'ajout, et d'une alerte.
func (c *Creatures) porteesCreature() (puissance, alerte formules.Portee) {
	puissance = formules.Portee{"rang": formules.Nombre, "puissance": formules.Nombre}
	alerte = formules.Portee{"puissance": formules.Nombre}
	for _, g := range c.Groupes {
		puissance["rangs."+g.Cle] = formules.Nombre
		alerte["rangs."+g.Cle], alerte["nombre."+g.Cle] = formules.Nombre, formules.Nombre
	}
	return puissance, alerte
}

func (v *validation) creatures() {
	c := v.p.Creatures
	if c == nil {
		return
	}
	v.taille("creatures.champs", len(c.Champs), ClesMax)
	champs := map[string]int{}
	for i, k := range c.Champs {
		ou := joindre("creatures.champs", i)
		_, a := v.caracs[k]
		_, b := v.ressources[k]
		_, d := v.derivees[k]
		_, e := v.champs[k]
		if !a && !b && !d && !e && !aTrou(v.caracs) && !aTrou(v.ressources) && !aTrou(v.derivees) && !aTrou(v.champs) {
			v.echec(ou, "« %.40s » n'est ni une caractéristique, ni une ressource, ni une valeur dérivée, ni un champ", k)
		}
		if _, vu := champs[k]; vu {
			v.echec(ou, "en double")
		}
		champs[k] = i
	}
	if v.trouee("creatures.champs", len(c.Champs)) {
		champs[trou] = -1
	}
	champ := func(ou, cible string) {
		v.cible(ou, cible)
		if cible != "degats" {
			v.connu(ou, cleCible(cible), champs, "champ de créature")
		}
	}
	libelles := func(ou string, l []Libelle) {
		v.taille(ou, len(l), 20)
		for i, x := range l {
			o := joindre(ou, i)
			champ(o+".cible", x.Cible)
			v.court(o+".nom", x.Nom)
		}
	}
	liste := func(chemin string, l []Choix) map[string]int {
		out := v.section(chemin, len(l), func(i int) string { return l[i].Cle })
		for i := range l {
			v.nom(joindre(chemin, i)+".nom", &l[i].Nom)
		}
		return out
	}
	superieures := func(ou string, l []string) {
		v.taille(ou, len(l), ClesMax)
		for i, k := range l {
			v.connu(joindre(ou, i), k, v.caracs, "caractéristique")
		}
	}
	tailles := liste("creatures.tailles", c.Tailles)
	categories := liste("creatures.categories", c.Categories)
	archetypes := liste("creatures.archetypes", c.Archetypes)
	v.section("creatures.modeles", len(c.Modeles), func(i int) string { return c.Modeles[i].Cle })
	for i, m := range c.Modeles {
		ou := joindre("creatures.modeles", i)
		v.court(ou+".nom", m.Nom)
		// Sans liste de tailles, de catégories ou d'archétypes, la saisie est libre.
		for _, x := range []struct {
			nom, val string
			table    map[string]int
		}{{"taille", m.Taille, tailles}, {"categorie", m.Categorie, categories}, {"archetype", m.Archetype, archetypes}} {
			if x.val != "" && len(x.table) > 0 {
				v.connu(ou+"."+x.nom, x.val, x.table, x.nom)
			}
			v.court(ou+"."+x.nom, x.val)
		}
		v.taille(ou+".valeurs", len(m.Valeurs), ClesMax)
		for _, k := range slices.Sorted(maps.Keys(m.Valeurs)) {
			v.connu(joindre(ou+".valeurs", k), k, champs, "champ de créature")
		}
		v.court(ou+".degats", m.Degats)
		superieures(ou+".superieures", m.Superieures)
		if m.Puissance < 0 {
			v.echec(ou+".puissance", "positive")
		}
	}
	groupes := v.section("creatures.groupes", len(c.Groupes), func(i int) string { return c.Groupes[i].Cle })
	v.groupesCreature = groupes
	if v.err != nil {
		return
	}
	puissance, alerte := c.porteesCreature()
	for i, g := range c.Groupes {
		ou := joindre("creatures.groupes", i)
		v.court(ou+".nom", g.Nom)
		if g.RangMax < 0 || g.RangMax > RangsMax {
			v.echec(ou+".rang_max", "de 0 à %d", RangsMax)
		}
		v.nombre(ou+".puissance", g.Puissance, puissance)
		libelles(ou+".detail", g.Detail)
	}
	v.section("creatures.ajouts", len(c.Ajouts), func(i int) string { return c.Ajouts[i].Cle })
	rang := formules.Portee{"rang": formules.Nombre}
	for i := range c.Ajouts {
		a, ou := &c.Ajouts[i], joindre("creatures.ajouts", i)
		v.nom(ou+".nom", &a.Nom)
		if a.Groupe != "" {
			v.connu(ou+".groupe", a.Groupe, groupes, "groupe")
		}
		if a.RangMax < 0 || a.RangMax > RangsMax {
			v.echec(ou+".rang_max", "de 0 à %d", RangsMax)
		}
		v.nombre(ou+".puissance", a.Puissance, puissance)
		v.bonus(ou+".bonus", a.Bonus, rang)
		for j, b := range a.Bonus {
			champ(joindre(ou+".bonus", j)+".cible", b.Cible)
		}
		if d := a.DesDegats; d != nil {
			v.obligatoire(ou+".des_degats.nombre", d.Nombre)
			v.nombre(ou+".des_degats.nombre", d.Nombre, rang)
			if d.Faces < 2 || d.Faces > 1000 {
				v.echec(ou+".des_degats.faces", "de 2 à 1000")
			}
		}
		v.taille(ou+".tables", len(a.Tables), 20)
		for j, t := range a.Tables {
			o := joindre(ou+".tables", j)
			champ(o+".cible", t.Cible)
			if t.Cible == "degats" {
				v.echec(o+".cible", "les dégâts passent par « bonus » ou « des_degats »")
			}
			v.taille(o+".valeurs", len(t.Valeurs), RangsMax)
			v.choix(o+".cumul", t.Cumul, "", "somme", "max")
		}
		superieures(ou+".superieures", a.Superieures)
		superieures(ou+".superieures_choix", a.SuperieuresChoix)
		v.taille(ou+".capacites", len(a.Capacites), RangsMax)
	}
	v.section("creatures.options", len(c.Options), func(i int) string { return c.Options[i].Cle })
	for i := range c.Options {
		v.nom(joindre("creatures.options", i)+".nom", &c.Options[i].Nom)
	}
	v.taille("creatures.alertes", len(c.Alertes), 30)
	for i, a := range c.Alertes {
		ou := joindre("creatures.alertes", i)
		v.obligatoire(ou+".si", a.Si)
		v.booleen(ou+".si", a.Si, alerte)
		if a.Texte == "" {
			v.echec(ou+".texte", "texte manquant")
		}
	}
	libelles("creatures.detail", c.Detail)
	v.section("creatures.armes", len(c.Armes), func(i int) string { return c.Armes[i].Cle })
	v.taille("creatures.tailles_sans_arme", len(c.TaillesSansArme), ClesMax)
	for i, t := range c.TaillesSansArme {
		v.connu(joindre("creatures.tailles_sans_arme", i), t, tailles, "taille")
	}
	v.section("creatures.mots_cles", len(c.MotsCles), func(i int) string { return c.MotsCles[i].Cle })
	for i, g := range c.MotsCles {
		v.taille(joindre("creatures.mots_cles", i)+".mots", len(g.Mots), ClesMax)
	}
	v.taille("creatures.textes", len(c.Textes), ClesMax)
}
