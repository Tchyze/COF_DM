package pack

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Tchyze/cof_dm/internal/formules"
)

// DemandeCreature : un modèle (Modele, ou taille et archétype), les valeurs que le MJ saisit, les
// ajouts pris et les options cochées.
type DemandeCreature struct {
	Modele     string         `json:"modele,omitempty"`
	Taille     string         `json:"taille"`
	Archetype  string         `json:"archetype"`
	Categorie  string         `json:"categorie"`
	Valeurs    map[string]int `json:"valeurs"`
	Ajouts     []Pris         `json:"ajouts"`
	Superieure string         `json:"superieure"` // le choix des ajouts « au choix »
	Options    []string       `json:"options"`
}

// Pris : un ajout et son rang.
type Pris struct {
	Groupe string `json:"groupe"`
	Cle    string `json:"cle"`
	Rang   int    `json:"rang"`
}

// Creature calculée.
type Creature struct {
	Puissance   float64        `json:"puissance"`
	Valeurs     map[string]int `json:"valeurs"`
	Superieures []string       `json:"superieures"`
	Degats      string         `json:"degats"`
	Conception  string         `json:"conception"`
	Capacites   string         `json:"capacites"`
	Detail      []string       `json:"detail"`
	Alertes     []string       `json:"alertes"`
}

// Rang au-delà duquel une demande est ramenée.
const rangDemandeMax = 1000

// ajoutPris : un ajout retenu, au rang retenu.
type ajoutPris struct {
	a    *Ajout
	rang int
}

func (c *Creatures) modele(d DemandeCreature) (*Modele, bool, error) {
	if d.Modele != "" {
		for i := range c.Modeles {
			if c.Modeles[i].Cle == d.Modele {
				return &c.Modeles[i], false, nil
			}
		}
		return nil, false, fmt.Errorf("modèle inconnu : %s", d.Modele)
	}
	var deLaTaille []*Modele
	for i := range c.Modeles {
		m := &c.Modeles[i]
		if m.Taille == d.Taille && (m.Categorie == "" || d.Categorie == "" || m.Categorie == d.Categorie) {
			deLaTaille = append(deLaTaille, m)
		}
	}
	if len(deLaTaille) == 0 {
		return nil, false, fmt.Errorf("taille inconnue : %s", d.Taille)
	}
	for _, m := range deLaTaille {
		if m.Archetype == "" {
			return m, true, nil
		}
	}
	for _, m := range deLaTaille {
		if m.Archetype == d.Archetype {
			return m, false, nil
		}
	}
	return nil, false, fmt.Errorf("archétype inconnu : %s", d.Archetype)
}

// pris : les ajouts demandés d'un groupe, dans l'ordre d'application.
func (c *Creatures) pris(g Groupe, d DemandeCreature) []ajoutPris {
	trouver := func(cle string) *Ajout {
		for i := range c.Ajouts {
			if c.Ajouts[i].Cle == cle && c.Ajouts[i].Groupe == g.Cle {
				return &c.Ajouts[i]
			}
		}
		return nil
	}
	var out []ajoutPris
	vus := map[*Ajout]bool{}
	for _, p := range d.Ajouts {
		if p.Groupe != g.Cle || p.Rang <= 0 {
			continue
		}
		a := trouver(p.Cle)
		if a == nil && g.Exclusif {
			if i := slices.IndexFunc(c.Ajouts, func(x Ajout) bool { return x.Groupe == g.Cle }); i >= 0 {
				a = &c.Ajouts[i]
			}
		}
		if a == nil || vus[a] {
			continue
		}
		vus[a] = true
		rang := min(p.Rang, rangDemandeMax)
		if g.RangMax > 0 {
			rang = min(rang, g.RangMax)
		}
		if a.RangMax > 0 {
			rang = min(rang, a.RangMax)
		}
		out = append(out, ajoutPris{a, rang})
		if g.Exclusif {
			break
		}
	}
	slices.SortStableFunc(out, func(x, y ajoutPris) int { return strings.Compare(x.a.Cle, y.a.Cle) })
	return out
}

// calculateur : compile au besoin, sans toucher au pack (partagé entre requêtes), et garde la
// première erreur.
type calculateur struct {
	err error
}

func (k *calculateur) compiler(texte string, portee formules.Portee) *formules.Formule {
	f, err := formules.Compiler(texte, portee)
	if err != nil && k.err == nil {
		k.err = err
	}
	return f
}

func (k *calculateur) noter(err error) {
	if err != nil && k.err == nil {
		k.err = err
	}
}

func (k *calculateur) entier(texte string, portee formules.Portee, valeurs map[string]any) int {
	n, err := k.compiler(texte, portee).Entier(formules.Contexte{Valeurs: valeurs})
	k.noter(err)
	return n
}

// CalculerCreature conçoit une créature d'un pack validé : son modèle, puis ce qu'ajoutent ses
// groupes d'ajouts, dans leur ordre, puis les options.
func (p *Pack) CalculerCreature(d DemandeCreature) (Creature, error) {
	t := p.Creatures
	if t == nil {
		return Creature{}, errors.New("ce pack n'a pas de créateur de créatures")
	}
	m, unique, err := t.modele(d)
	if err != nil {
		return Creature{}, err
	}
	nomDe := func(l []Choix, cle string) string {
		for _, x := range l {
			if x.Cle == cle {
				return x.Nom
			}
		}
		return cle
	}
	c := Creature{Puissance: m.Puissance, Degats: m.Degats, Valeurs: map[string]int{}, Superieures: []string{}, Detail: []string{}, Alertes: []string{}}
	for _, k := range t.Champs {
		if v, ok := m.Valeurs[k]; ok {
			c.Valeurs[k] = v
		} else {
			c.Valeurs[k] = d.Valeurs[k]
		}
	}
	sup := map[string]bool{}
	for _, k := range m.Superieures {
		sup[k] = true
	}

	nom := "Archétype " + nomDe(t.Archetypes, m.Archetype)
	if unique {
		nom = "Archétype " + nomDe(t.Tailles, m.Taille)
	}
	if d.Modele != "" && m.Nom != "" {
		nom = m.Nom
	}
	ligne := nom
	if m.Taille != "" {
		ligne += ", taille " + nomDe(t.Tailles, m.Taille)
	}
	ligne += " : NC " + FmtNC(m.Puissance)
	for _, x := range t.Detail {
		switch {
		case x.Cible == "degats":
			ligne += fmt.Sprintf(", %s %s", x.Nom, c.Degats)
		case x.Signe:
			ligne += fmt.Sprintf(", %s %s", x.Nom, signe(c.Valeurs[cleCible(x.Cible)]))
		default:
			ligne += fmt.Sprintf(", %s %d", x.Nom, c.Valeurs[cleCible(x.Cible)])
		}
	}
	c.Detail = append(c.Detail, ligne)
	conception := []string{nom}

	porteeP, porteeA := t.porteesCreature()
	porteeR := formules.Portee{"rang": formules.Nombre}
	groupes := append(slices.Clone(t.Groupes), Groupe{}) // le dernier : les ajouts sans groupe
	pris := make([][]ajoutPris, len(groupes))
	totaux := map[string]any{}
	for i, g := range groupes {
		pris[i] = t.pris(g, d)
		total := 0
		for _, x := range pris[i] {
			total += x.rang
		}
		if g.Cle != "" {
			totaux["rangs."+g.Cle], totaux["nombre."+g.Cle] = total, len(pris[i])
		}
	}

	var k calculateur
	var capacites []string
	type resume struct{ cle, texte string }
	var resumes []resume
	for i, g := range groupes {
		for _, x := range pris[i] {
			a, r := x.a, x.rang
			rang := map[string]any{"rang": r}
			formule := a.Puissance
			if formule == "" {
				formule = g.Puissance
			}
			delta := 0.0
			if formule != "" {
				valeurs := map[string]any{"rang": r, "puissance": m.Puissance}
				for n, v := range totaux {
					if strings.HasPrefix(n, "rangs.") {
						valeurs[n] = v
					}
				}
				delta, err = k.compiler(formule, porteeP).Decimal(formules.Contexte{Valeurs: valeurs})
				k.noter(err)
			}
			c.Puissance += delta

			ajoute := map[string]int{}
			degats, aDegats := 0, false
			for _, b := range a.Bonus {
				n := k.entier(b.Valeur, porteeR, rang)
				if b.Cible == "degats" {
					degats, aDegats = degats+n, true
					continue
				}
				ajoute[cleCible(b.Cible)] += n
			}
			for cle, n := range ajoute {
				c.Valeurs[cle] += n
			}
			des, faces := 0, 6
			if x := a.DesDegats; x != nil {
				des, faces, aDegats = k.entier(x.Nombre, porteeR, rang), x.Faces, true
			}
			if aDegats {
				c.Degats = ajouterDm(c.Degats, degats, des, faces)
			}
			for _, tb := range a.Tables {
				cle := cleCible(tb.Cible)
				v := 0
				if r <= len(tb.Valeurs) {
					v = tb.Valeurs[r-1]
				}
				if tb.Cumul == "max" {
					c.Valeurs[cle] = max(c.Valeurs[cle], v)
				} else {
					c.Valeurs[cle] += v
				}
				if tb.Resume != "" && !slices.ContainsFunc(resumes, func(y resume) bool { return y.cle == cle }) {
					resumes = append(resumes, resume{cle, tb.Resume})
				}
			}
			for _, s := range a.Superieures {
				sup[s] = true
			}
			if l := a.SuperieuresChoix; len(l) > 0 {
				s := d.Superieure
				if !slices.Contains(l, s) {
					s = l[0]
				}
				sup[s] = true
			}
			if g.Capacites {
				titre := fmt.Sprintf("%s rang %d", a.Nom, r)
				if a.Page > 0 {
					titre += fmt.Sprintf(" (livre p. %d)", a.Page)
				}
				capacites = append(capacites, titre+" : "+strings.Join(a.Capacites[:min(r, len(a.Capacites))], ", ")+".")
				if a.Remarque != "" {
					capacites = append(capacites, "  "+a.Remarque)
				}
			}
			ligne := fmt.Sprintf("%s rang %d : NC +%s", a.Nom, r, FmtNC(delta))
			for _, l := range g.Detail {
				if l.Cible == "degats" {
					ligne += fmt.Sprintf(", %s %s", l.Nom, c.Degats)
				} else {
					ligne += fmt.Sprintf(", %s +%d", l.Nom, ajoute[cleCible(l.Cible)])
				}
			}
			c.Detail = append(c.Detail, ligne)
			conception = append(conception, fmt.Sprintf("%s rang %d", a.Nom, r))
		}
	}
	for _, o := range t.Options {
		if !slices.Contains(d.Options, o.Cle) {
			continue
		}
		c.Puissance += o.Puissance
		c.Detail = append(c.Detail, fmt.Sprintf("%s : NC +%s", o.Nom, FmtNC(o.Puissance)))
		if o.Texte != "" {
			capacites = append(capacites, o.Texte)
		}
	}
	for _, r := range resumes {
		if n := c.Valeurs[r.cle]; n > 0 {
			c.Detail = append(c.Detail, strings.ReplaceAll(r.texte, "{n}", fmt.Sprint(n)))
		}
	}
	totaux["puissance"] = c.Puissance
	for _, a := range t.Alertes {
		vrai, err := k.compiler(a.Si, porteeA).Booleen(formules.Contexte{Valeurs: totaux})
		k.noter(err)
		if vrai {
			c.Alertes = append(c.Alertes, a.Texte)
		}
	}
	for _, x := range p.Caracteristiques {
		if sup[x.Cle] {
			c.Superieures = append(c.Superieures, x.Cle)
		}
	}
	c.Conception = strings.Join(conception, ", ")
	c.Capacites = strings.Join(capacites, "\n")
	return c, k.err
}

// ajouterDm : "2d6+5" + 2 → "2d6+7" ; + 1d6 → "3d6+7" quand le dé de base a les mêmes faces.
func ajouterDm(dm string, bonus, des, facesPlus int) string {
	nb, faces, fixe := 1, 0, 0
	var n1, f1, b1 int
	if k, _ := fmt.Sscanf(dm, "%dd%d%d", &n1, &f1, &b1); k >= 2 {
		nb, faces, fixe = n1, f1, b1
	} else if k, _ := fmt.Sscanf(dm, "%d", &b1); k == 1 && !strings.Contains(dm, "d") {
		fixe = b1
		faces = 0
	}
	fixe += bonus
	extra := ""
	if des > 0 {
		if faces == facesPlus {
			nb += des
		} else {
			extra = fmt.Sprintf("+%dd%d", des, facesPlus)
		}
	}
	var out string
	if faces == 0 {
		out = fmt.Sprintf("%d", max(1, fixe))
	} else {
		out = fmt.Sprintf("%dd%d", nb, faces)
		if fixe > 0 {
			out += fmt.Sprintf("+%d", fixe)
		} else if fixe < 0 {
			out += fmt.Sprintf("%d", fixe)
		}
	}
	return out + extra
}
