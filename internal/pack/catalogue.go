package pack

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Tchyze/cof_dm/internal/des"
	"github.com/Tchyze/cof_dm/internal/modele"
)

// L'équipement d'un jeu : un catalogue d'armes, d'armures et d'objets, dans les règles et dans chaque extra.
// Une feuille en prend une copie, que le catalogue ne change plus ensuite.

const (
	// EquipementMax : objets d'un catalogue, règles et extras ensemble.
	EquipementMax = 3000
	// DescriptionMax : caractères de la description d'un objet.
	DescriptionMax = 600
	prixMax        = 1_000_000_000
	bonusObjetMax  = 10
	bonusObjetAbs  = 20
)

// ObjetCatalogue : un objet du catalogue. Ses chiffres ont la forme de ceux d'une ligne d'inventaire.
type ObjetCatalogue struct {
	Ref         string                   `json:"ref,omitempty"`
	Nom         string                   `json:"nom"`
	Categorie   string                   `json:"categorie,omitempty"`
	Prix        map[string]int           `json:"prix,omitempty"` // monnaie du pack → nombre
	Description string                   `json:"description,omitempty"`
	Livre       string                   `json:"livre,omitempty"`
	Page        int                      `json:"page,omitempty"`
	Emplacement string                   `json:"emplacement,omitempty"`
	Bonus       []modele.BonusObjet      `json:"bonus,omitempty"`
	Arme        *modele.ArmeObjet        `json:"arme,omitempty"`
	Utilisation *modele.UtilisationObjet `json:"utilisation,omitempty"`
}

// Ident : ce qui reconnaît un objet d'un fichier à l'autre.
func (o *ObjetCatalogue) Ident() string {
	if o.Ref != "" {
		return "ref:" + o.Ref
	}
	return "nom:" + Cle(o.Nom)
}

// Chiffres : ceux que prend une ligne d'inventaire.
func (o *ObjetCatalogue) Chiffres() modele.ChiffresObjet {
	return modele.ChiffresObjet{Emplacement: o.Emplacement, Bonus: o.Bonus, Arme: o.Arme, Utilisation: o.Utilisation}
}

func (p *Pack) nombreEquipement() int {
	n := len(p.Equipement)
	for _, x := range p.Extras {
		n += len(x.Equipement)
	}
	return n
}

// equipementDe : les objets des règles (« ») ou d'un extra.
func (p *Pack) equipementDe(extra string) []ObjetCatalogue {
	if extra == "" {
		return p.Equipement
	}
	if x := p.Extra(extra); x != nil {
		return x.Equipement
	}
	return nil
}

func (v *validation) catalogues() {
	if n := v.p.nombreEquipement(); n > EquipementMax {
		v.echec("equipement", "%d objets au plus, règles et extras ensemble (%d ici)", EquipementMax, n)
		return
	}
	v.clesObjets()
	v.catalogue("equipement", v.p.Equipement)
	for i := range v.p.Extras {
		v.catalogue(joindre("extras", i)+".equipement", v.p.Extras[i].Equipement)
	}
}

// clesObjets : ce qu'un objet cite et que les autres sections ne gardent pas.
func (v *validation) clesObjets() {
	v.monnaies, v.places = map[string]int{}, map[string]int{}
	monnaies := v.p.Monnaies
	if len(monnaies) == 0 {
		monnaies = monnaiesParDefaut
	}
	for i, m := range monnaies {
		v.monnaies[m.Cle] = i
	}
	for i, e := range v.p.LesEmplacements() {
		v.places[e.Cle] = i
	}
	if v.trous["monnaies"] || v.trouee("monnaies", len(v.p.Monnaies)) {
		v.monnaies[trou] = -1
	}
	if v.trous["emplacements"] || v.trouee("emplacements", len(v.p.Emplacements)) {
		v.places[trou] = -1
	}
}

func (v *validation) catalogue(chemin string, l []ObjetCatalogue) {
	vus := map[string]bool{}
	for i := range l {
		o, ou := &l[i], joindre(chemin, i)
		v.objet(ou, o)
		if vus[o.Ident()] && o.Nom != "" {
			v.echec(ou, "objet « %.80s » en double (même référence, ou même nom sans référence)", o.Nom)
		}
		vus[o.Ident()] = true
	}
}

// objet : tout ce qu'il cite existe dans le pack.
func (v *validation) objet(ou string, o *ObjetCatalogue) {
	v.nom(ou+".nom", &o.Nom)
	v.court(ou+".ref", o.Ref)
	o.Categorie = strings.TrimSpace(o.Categorie)
	v.court(ou+".categorie", o.Categorie)
	v.court(ou+".livre", o.Livre)
	if o.Page < 0 || o.Page > nombreAbsMax {
		v.echec(ou+".page", "un numéro de page")
	}
	if utf8.RuneCountInString(o.Description) > DescriptionMax {
		v.echec(ou+".description", "%d caractères au plus : une phrase suffit, le livre dit le reste", DescriptionMax)
	}
	for _, k := range slices.Sorted(maps.Keys(o.Prix)) {
		v.connu(ou+".prix."+k, k, v.monnaies, "monnaie")
		if n := o.Prix[k]; n < 0 || n > prixMax {
			v.echec(ou+".prix."+k, "un nombre entier, de 0 à %d", prixMax)
		}
	}
	if o.Emplacement != "" {
		v.connu(ou+".emplacement", o.Emplacement, v.places, "emplacement")
	}
	v.taille(ou+".bonus", len(o.Bonus), bonusObjetMax)
	for i, b := range o.Bonus {
		c := joindre(ou+".bonus", i)
		v.cible(c+".cible", b.Cible)
		if !modele.CibleBonus(b.Cible) && b.Cible != "" && strings.HasPrefix(b.Cible, "degats") {
			v.echec(c+".cible", "un objet porté n'ajoute pas aux dégâts : écrivez-les dans « arme.bonus_dm »")
		}
		if b.Valeur < -bonusObjetAbs || b.Valeur > bonusObjetAbs {
			v.echec(c+".valeur", "de -%d à +%d", bonusObjetAbs, bonusObjetAbs)
		}
	}
	if len(o.Bonus)+boolN(o.Arme != nil) > 0 && o.Emplacement == "" {
		v.echec(ou+".emplacement", "une arme ou un bonus demande un emplacement : sans lui, l'objet ne se porte pas et ne change rien")
	}
	if o.Arme != nil {
		v.arme(ou+".arme", o.Arme)
	}
	v.utilisation(ou+".utilisation", o)
}

func boolN(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (v *validation) arme(ou string, a *modele.ArmeObjet) {
	a.Dm, a.Portee = strings.TrimSpace(a.Dm), strings.TrimSpace(a.Portee)
	v.connu(ou+".type", a.Type, v.attaques, "attaque")
	if utf8.RuneCountInString(a.Portee) > 40 {
		v.echec(ou+".portee", "40 caractères au plus")
	}
	for _, x := range []struct {
		nom string
		n   int
	}{{"mod", a.Mod}, {"bonus_dm", a.BonusDm}} {
		if x.n < -bonusObjetAbs || x.n > bonusObjetAbs {
			v.echec(ou+"."+x.nom, "de -%d à +%d", bonusObjetAbs, bonusObjetAbs)
		}
	}
	v.dm(ou+".dm", a.Dm)
	v.typeDegats(ou+".type_degats", a.TypeDegats)
	v.taille(ou+".parts", len(a.Parts), modele.PartsMax)
	for i := range a.Parts {
		c := joindre(ou+".parts", i)
		a.Parts[i].Dm = strings.TrimSpace(a.Parts[i].Dm)
		v.obligatoire(c+".dm", a.Parts[i].Dm)
		v.dm(c+".dm", a.Parts[i].Dm)
		v.typeDegats(c+".type_degats", a.Parts[i].TypeDegats)
	}
	if err := modele.VerifierTables(a.Tables); err != nil {
		v.echec(ou+".tables", "%v", err)
	} else if _, ok := v.attaques[a.Type]; ok && !(v.releve != nil && (v.releve.fautif("jets") || v.releve.fautif("tables") || v.releve.fautif("attaques"))) {
		if k := v.p.TableInconnue(a.Type, a.Tables); k != "" {
			v.echec(ou+".tables", "le pack n'a pas de table ou de palier « %.40s » pour ce type d'attaque", k)
		}
	}
	for _, k := range slices.Sorted(maps.Keys(a.ValeursArme)) {
		c, n := ou+".valeurs_arme."+k, a.ValeursArme[k]
		v.connu(c, k, v.armes, "valeur d'arme")
		if n < -modele.ValeurArmeMax || n > modele.ValeurArmeMax {
			v.echec(c, "de -%d à %d", modele.ValeurArmeMax, modele.ValeurArmeMax)
		} else if x, ok := v.p.ValeurDArme(k); ok && x.Genre == "coche" && n != 0 && n != 1 {
			v.echec(c, "« %s » est une case à cocher : 1 ou 0", x.Nom)
		}
	}
}

// dm : les dégâts d'une arme, ou rien.
func (v *validation) dm(ou, f string) {
	if len(f) > 40 {
		v.echec(ou, "40 caractères au plus")
	} else if f != "" {
		if err := v.jeu.Verifier(f, des.Degats); err != nil {
			v.echecDes(ou, f, err)
		}
	}
}

// utilisation : la forme d'abord, comme sur une feuille ; puis ce qu'elle cite.
func (v *validation) utilisation(ou string, o *ObjetCatalogue) {
	u, err := modele.ValiderUtilisation(o.Utilisation)
	if err != nil {
		v.echec(ou, "%v", err)
		return
	}
	if o.Utilisation = u; u == nil {
		return
	}
	if u.Charges != nil {
		if cle, ok := strings.CutPrefix(u.Charges.Recharge, "repos:"); ok {
			v.connu(ou+".charges.recharge", cle, v.repos, "repos")
		}
	}
	e := u.Effet
	if e == nil {
		return
	}
	for i, x := range e.Immediat {
		v.immediatObjet(joindre(ou+".effet.immediat", i), x)
	}
	if e.Recurrent != nil {
		v.immediatObjet(ou+".effet.recurrent", *e.Recurrent)
	}
	v.effet = true
	defer func() { v.effet = false }()
	for i, b := range e.Bonus {
		c := joindre(ou+".effet.bonus", i)
		v.cible(c+".cible", b.Cible)
		if b.Carac != "" {
			v.connu(c+".carac", b.Carac, v.caracs, "caractéristique")
		}
		if b.Formule != "" || b.ParRang {
			v.echec(c, "« formule » et « par_rang » ne valent que pour une capacité")
		}
	}
	if d := e.Duree; d != nil && d.Repos != "" {
		v.connu(ou+".effet.duree.repos", d.Repos, v.repos, "repos")
	}
}

func (v *validation) immediatObjet(ou string, x modele.Immediat) {
	v.connu(ou+".cible", x.Cible, v.ressources, "ressource")
	v.des(ou+".formule", x.Formule)
}

// BilanObjets : ce qu'un import a fait de ses objets. Le catalogue ne se modifie pas dans l'application :
// rien n'y est à garder contre le fichier.
type BilanObjets struct {
	Recus      int      `json:"recus"`
	Nouveaux   int      `json:"nouveaux"`
	MisAJour   int      `json:"mis_a_jour"`
	Identiques int      `json:"identiques"`
	Absents    []string `json:"absents"` // dans l'univers, pas dans le fichier : gardés
}

// fusionnerObjets : anciens complétés et mis à jour par recus ; entier : le fichier donne tout le catalogue.
func (b *BilanObjets) fusionnerObjets(anciens, recus []ObjetCatalogue, entier bool) []ObjetCatalogue {
	out, place, vus := slices.Clone(anciens), map[string]int{}, map[string]bool{}
	for i := range out {
		place[out[i].Ident()] = i
	}
	for _, o := range recus {
		b.Recus++
		vus[o.Ident()] = true
		i, ok := place[o.Ident()]
		switch {
		case !ok:
			b.Nouveaux++
			out = append(out, o)
		case Empreinte(out[i]) == Empreinte(o):
			b.Identiques++
		default:
			b.MisAJour++
			out[i] = o
		}
	}
	if entier {
		for i := range anciens {
			if !vus[anciens[i].Ident()] {
				b.Absents = append(b.Absents, anciens[i].Nom)
			}
		}
	}
	return out
}

// objetsRefuses : les objets gardés d'un import que ces règles n'acceptent plus.
func (p *Pack) objetsRefuses() (l []string) {
	v := p.validationSeule()
	if v.err != nil {
		return nil // le pack entier le dira
	}
	v.lesValeursArme()
	v.clesObjets()
	verifier := func(liste []ObjetCatalogue) {
		for _, o := range liste {
			v.err = nil
			v.objet("", &o)
			if v.err != nil {
				l = append(l, fmt.Sprintf("objet « %s » (%s)", o.Nom, strings.TrimPrefix(v.err.Error(), ".")))
			}
		}
	}
	verifier(p.Equipement)
	for _, x := range p.Extras {
		verifier(x.Equipement)
	}
	return l
}

// RetirerObjet : le pack sans cet objet du catalogue des règles (extra vide) ou d'un extra ; nil : il n'y est
// pas.
func (p *Pack) RetirerObjet(extra, ident string) (*Pack, string) {
	l := p.equipementDe(extra)
	i := slices.IndexFunc(l, func(o ObjetCatalogue) bool { return o.Ident() == ident })
	if i < 0 {
		return nil, ""
	}
	nom, reste := l[i].Nom, slices.Delete(slices.Clone(l), i, i+1)
	q := *p
	if extra == "" {
		q.Equipement = reste
	} else {
		q.Extras = slices.Clone(p.Extras)
		q.Extra(extra).Equipement = reste
	}
	return &q, nom
}
