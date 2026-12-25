// Package jets lance les jets que décrit un pack système : un seul pipeline (lancer, relancer,
// exploser, garder, valoir, sommer, modifier, comparer au seuil, classer en palier), réglé par la
// section « jets » du pack. Aucune règle d'un jeu n'y est écrite. Voir docs/adr/0001-pack-systeme.md.
//
// Les dizaines en plus d'un d100, la localisation et l'opposition sont décrites dans le lot 5 de l'ADR.
package jets

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/Tchyze/cof_dm/internal/des"
	"github.com/Tchyze/cof_dm/internal/formules"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// Erreur : un jet refusé ; son message s'affiche tel quel.
type Erreur string

func (e Erreur) Error() string { return string(e) }

func refus(format string, a ...any) error { return Erreur(fmt.Sprintf(format, a...)) }

// relancesMax : relances ou explosions d'un même dé, ou dés ajoutés à un groupe.
const relancesMax = 20

// dizainesMax : dizaines lancées en plus d'un d100.
const dizainesMax = 10

// dizaines : un d100 (1 à 100) auquel on ajoute « plus » dizaines, chacune avec la même unité ; on
// garde la valeur finale la plus haute ou la plus basse. « 00 » avec l'unité 0 vaut 100.
func dizaines(v, plus int, haut bool, chiffre func() int) int {
	if plus <= 0 {
		return v
	}
	unite, garde := v%10, v
	for range plus {
		x := chiffre()*10 + unite
		if x == 0 {
			x = 100
		}
		if haut && x > garde || !haut && x < garde {
			garde = x
		}
	}
	return garde
}

// Jet : un jet du pack, prêt à être lancé. Il ne change plus et sert à plusieurs goroutines.
type Jet struct {
	Cle, Nom   string
	base       corps
	variantes  map[string]corps
	noms       map[string]string // variante → son nom
	ordre      []string          // les variantes, dans l'ordre du pack
	annule     map[string][]string
	depenses   []Depense
	parametres []parametre
	oppose     *pack.Opposition
	locale     *localisation
	resultats  []resultat
	compte     *formules.Formule
	symboles   []string       // ceux du pack
	zeros      map[string]any // tout ce que ses dés donnent à ses formules, à 0
}

type resultat struct {
	pack.ResultatJet
	formule *formules.Formule
}

type parametre struct {
	pack.Parametre
	defaut *formules.Formule
}

// localisation : où porte une réussite, d'après un nombre du jet.
type localisation struct {
	formule *formules.Formule
	zones   []pack.Zone
}

// corps : ce qu'une variante peut remplacer.
type corps struct {
	des                              []groupe
	garder                           *garde
	vaut, modificateur, seuil, marge *formules.Formule
	sens, saisie                     string
	paliers                          []palier
}

type groupe struct {
	cle                     string
	sorte                   *des.Sorte // un dé du pack ; nil : « faces »
	moins                   bool
	nombre, faces, dizaines *formules.Formule
	relance, explose        *relance
	garder                  *garde
	dizainesGarde           bool // dizaines en plus : garder la plus haute (sinon la plus basse)
}

type relance struct {
	si   *formules.Formule
	mode string
	max  int
	// apres : seulement pour les dés gardés, une fois gardés
	apres bool
}

type garde struct {
	haut   bool
	choix  bool // le joueur choisit, une fois les dés lancés
	nombre *formules.Formule
}

type palier struct {
	pack.Palier
	si     *formules.Formule
	effets []effet
}

type effet struct {
	pack.EffetJet
	valeur, si *formules.Formule
}

// Depense : ce qu'on peut payer après le jet.
type Depense struct {
	pack.Depense
	cout, valeur, si *formules.Formule
	min, max         *formules.Formule // du montant, s'il se choisit
}

// Preparer : les jets d'un pack compilé, par clé.
func Preparer(p *pack.Pack, prog *pack.Programmes) map[string]*Jet {
	out := map[string]*Jet{}
	for i := range p.Jets {
		d, ou := &p.Jets[i], "jets."+strconv.Itoa(i)
		j := &Jet{Cle: d.Cle, Nom: d.Nom, variantes: map[string]corps{}, noms: map[string]string{},
			base: lireCorps(prog, ou, d.Des, d.Garder, d.Paliers, d.Sens, d.Saisie)}
		for k, v := range d.Variantes {
			j.variantes[v.Cle] = lireCorps(prog, ou+".variantes."+strconv.Itoa(k), v.Des, v.Garder, v.Paliers, v.Sens, v.Saisie)
			j.noms[v.Cle] = v.Nom
			j.ordre = append(j.ordre, v.Cle)
			if len(v.Annule) > 0 {
				if j.annule == nil {
					j.annule = map[string][]string{}
				}
				j.annule[v.Cle] = v.Annule
			}
		}
		for k, x := range d.Parametres {
			j.parametres = append(j.parametres, parametre{x, prog.Formule(ou + ".parametres." + strconv.Itoa(k) + ".defaut")})
		}
		j.compte = prog.Formule(ou + ".compte")
		for k, x := range d.Resultats {
			j.resultats = append(j.resultats, resultat{x, prog.Formule(ou + ".resultats." + strconv.Itoa(k) + ".formule")})
		}
		j.nommer(prog.Jeu())
		j.oppose = d.Opposition
		if d.Localisation != nil {
			j.locale = &localisation{formule: prog.Formule(ou + ".localisation.formule"), zones: d.Localisation.Zones}
		}
		for k, x := range d.Depenses {
			o := ou + ".depenses." + strconv.Itoa(k)
			j.depenses = append(j.depenses, Depense{Depense: x, cout: prog.Formule(o + ".cout"), valeur: prog.Formule(o + ".valeur"), si: prog.Formule(o + ".si"),
				min: prog.Formule(o + ".montant.min"), max: prog.Formule(o + ".montant.max")})
		}
		out[d.Cle] = j
	}
	return out
}

// nommer relève tout ce que les dés de ce jet, variantes comprises, donnent à ses formules.
func (j *Jet) nommer(jeu *des.Jeu) {
	j.symboles, j.zeros = jeu.Symboles(), map[string]any{}
	for _, s := range j.symboles {
		j.zeros["symb."+s] = 0
	}
	noter := func(c corps) {
		for _, g := range c.des {
			for _, k := range g.cles() {
				for _, n := range []string{"total", "haut", "bas", "nombre"} {
					j.zeros["des."+k+"."+n] = 0
				}
			}
		}
	}
	noter(j.base)
	for _, c := range j.variantes {
		noter(c)
	}
	for _, x := range j.resultats {
		j.zeros["res."+x.Cle] = 0
	}
}

// cles : les noms sous lesquels une formule lit ce groupe.
func (g *groupe) cles() (l []string) {
	if g.sorte != nil {
		l = append(l, g.sorte.Cle)
	}
	if g.cle != "" && (g.sorte == nil || g.sorte.Cle != g.cle) {
		l = append(l, g.cle)
	}
	return l
}

func lireCorps(prog *pack.Programmes, ou string, l []pack.De, g *pack.Garder, paliers []pack.Palier, sens, saisie string) corps {
	garder := func(o string, g *pack.Garder) *garde {
		if g == nil {
			return nil
		}
		return &garde{haut: g.Quoi == "haut", choix: g.Quoi == "choix", nombre: prog.Formule(o + ".garder.nombre")}
	}
	relancer := func(o string, r *pack.Relance, vide string) *relance {
		if r == nil {
			return nil
		}
		x := &relance{si: prog.Formule(o + ".si"), mode: r.Mode, max: r.Max, apres: r.Quand == "garde"}
		if x.mode == "" {
			x.mode = vide
		}
		if x.max == 0 {
			x.max = relancesMax
		}
		return x
	}
	c := corps{garder: garder(ou, g), vaut: prog.Formule(ou + ".vaut"), modificateur: prog.Formule(ou + ".modificateur"),
		seuil: prog.Formule(ou + ".seuil"), marge: prog.Formule(ou + ".marge"), sens: sens, saisie: saisie}
	for i, d := range l {
		o := ou + ".des." + strconv.Itoa(i)
		garderDizaine := d.Dizaines != nil && d.Dizaines.Garder == "haut"
		c.des = append(c.des, groupe{cle: d.Cle, sorte: prog.Jeu().Sorte(d.De), moins: d.Signe == "moins", nombre: prog.Formule(o + ".nombre"), faces: prog.Formule(o + ".faces"), dizaines: prog.Formule(o + ".dizaines.plus"), dizainesGarde: garderDizaine,
			relance: relancer(o+".relance", d.Relance, "remplace"), explose: relancer(o+".explose", d.Explose, "cumule"), garder: garder(o, d.Garder)})
	}
	for i, p := range paliers {
		o := ou + ".paliers." + strconv.Itoa(i)
		x := palier{Palier: p, si: prog.Formule(o + ".si")}
		for k, e := range p.Effets {
			q := o + ".effets." + strconv.Itoa(k)
			x.effets = append(x.effets, effet{e, prog.Formule(q + ".valeur"), prog.Formule(q + ".si")})
		}
		c.paliers = append(c.paliers, x)
	}
	return c
}

// avec : le jet réglé par ces variantes, dans l'ordre ; chacune remplace les parties qu'elle donne.
func (j *Jet) avec(variantes []string) (corps, error) {
	c := j.base
	for _, k := range variantes {
		v, ok := j.variantes[k]
		if !ok {
			return c, refus("Ce jet n'a pas de variante « %s ».", k)
		}
		if v.des != nil {
			c.des = v.des
		}
		if v.paliers != nil {
			c.paliers = v.paliers
		}
		if v.garder != nil {
			c.garder = v.garder
		}
		for _, x := range []struct{ de, vers **formules.Formule }{{&v.vaut, &c.vaut}, {&v.modificateur, &c.modificateur}, {&v.seuil, &c.seuil}, {&v.marge, &c.marge}} {
			if *x.de != nil {
				*x.vers = *x.de
			}
		}
		if v.sens != "" {
			c.sens = v.sens
		}
		if v.saisie != "" {
			c.saisie = v.saisie
		}
	}
	return c, nil
}

// Variantes : les réglages que ce jet propose, clé puis nom, dans l'ordre du pack.
func (j *Jet) Variantes() [][2]string {
	var out [][2]string
	for _, k := range j.ordre {
		n := j.noms[k]
		if n == "" {
			n = k
		}
		out = append(out, [2]string{k, n})
	}
	return out
}

// Faces : les faces du premier dé, sans variante ni état.
func (j *Jet) Faces(d Demande) (int, error) {
	if len(j.base.des) == 0 || j.base.des[0].sorte != nil {
		return 0, nil
	}
	p, err := j.regler(d)
	if err != nil {
		return 0, err
	}
	d.Parametres = p
	return j.base.des[0].faces.Entier(d.contexte(nil, nil))
}

// ---------------------------------------------------------------- lancer

// Demande : la situation d'un jet.
type Demande struct {
	// Valeurs : ce que lisent les formules (bonus, defense, cible.v.x, …).
	Valeurs   map[string]any
	ModDe     func(cle string) (int, error)
	Variantes []string
	// Parametres : ceux du jet, tels que choisis ; un paramètre absent prend son défaut.
	Parametres map[string]int
	FacesMax   int // un état réduit les dés à ce nombre de faces (0 : non)
	Plus       int // ce qu'un état ajoute au modificateur
	// Saisie : les vrais dés lancés à la table, lus selon la « saisie » du jet ; nil : l'application lance.
	// La face d'un dé du pack est son rang, de 1 à son nombre de faces.
	Saisie []int
	// Montant : celui d'une dépense libre ; 0 : le plus petit permis.
	Montant int

	zeros map[string]any
}

// contexte : les valeurs de la demande, plus celles que le jet calcule.
func (d Demande) contexte(plus map[string]any, combien func(int) int) formules.Contexte {
	v := maps.Clone(d.Valeurs)
	if v == nil {
		v = map[string]any{}
	}
	maps.Copy(v, d.zeros)
	for k, n := range d.Parametres {
		v["p."+k] = n
	}
	maps.Copy(v, plus)
	return formules.Contexte{Valeurs: v, ModDe: d.ModDe, Combien: combien}
}

// De : un dé lancé.
type De struct {
	Faces   int  `json:"faces"`
	Naturel int  `json:"nat"`    // ce qu'il montre (un dé du pack : ce que compte sa face)
	Valeur  int  `json:"valeur"` // avec ses explosions cumulées
	Garde   bool `json:"garde"`
	Moins   bool `json:"moins,omitempty"` // il se soustrait
	// De, Face, Symboles : un dé du pack, le rang de la face qu'il montre, et ses symboles, explosions
	// comprises.
	De       string         `json:"de,omitempty"`
	Face     int            `json:"face,omitempty"`
	Symboles map[string]int `json:"symboles,omitempty"`

	// Groupe : celui dont il vient, à partir de 1, quand le jet a besoin de le savoir.
	Groupe int `json:"groupe,omitempty"`

	cles []string // ses noms dans les formules
}

// Montre : un résultat calculé du jet. Texte : « Ombres 2 » pour −2, si le pack donne ce nom.
type Montre struct {
	Cle    string `json:"cle"`
	Valeur int    `json:"valeur"`
	Texte  string `json:"texte"`
}

// Verdict : le palier atteint.
type Verdict struct {
	Cle      string       `json:"cle"`
	Nom      string       `json:"nom,omitempty"`
	Reussite bool         `json:"reussite"`
	Rang     int          `json:"rang"`
	Degats   *pack.Degats `json:"degats,omitempty"`
	// DuDe : le verdict ne tient qu'aux dés ; ajouter au total ne le changera pas.
	DuDe bool `json:"du_de,omitempty"`
	// Table : celle que ce palier propose de lancer.
	Table string `json:"table,omitempty"`
}

// Resultat : un jet lancé et classé.
type Resultat struct {
	Jet       string   `json:"jet"`
	Variantes []string `json:"variantes,omitempty"`
	// Parametres : ceux du jet, défauts compris.
	Parametres map[string]int `json:"parametres,omitempty"`
	Des        []De           `json:"des"`
	// AChoisir : combien de dés garder au plus ; tant qu'ils ne sont pas choisis, rien n'est jugé.
	AChoisir int `json:"a_choisir,omitempty"`
	// Resultats : ce que le jet montre en plus de son total.
	Resultats    []Montre `json:"resultats,omitempty"`
	Nat          int      `json:"nat"` // le premier dé gardé ; 0 : aucun, ou saisi en total
	Faces        int      `json:"faces"`
	Brut         int      `json:"brut"` // la somme de ce que valent les dés gardés
	Modificateur int      `json:"modificateur"`
	Ajout        int      `json:"ajout,omitempty"` // ce que les dépenses ont ajouté
	Total        int      `json:"total"`
	Seuil        *int     `json:"seuil,omitempty"`
	Marge        int      `json:"marge"`
	Verdict      Verdict  `json:"verdict"`
	Depenses     []string `json:"depenses,omitempty"`
	// Localisation : la zone touchée, seulement après une réussite.
	Localisation string `json:"localisation,omitempty"`
}

// Lancer lance le jet, ou lit les vrais dés saisis, puis le classe.
func (j *Jet) Lancer(d Demande) (Resultat, error) {
	r := Resultat{Jet: j.Cle, Variantes: slices.Clone(d.Variantes), Des: []De{}}
	c, err := j.avec(d.Variantes)
	if err != nil {
		return r, err
	}
	if d.Parametres, err = j.regler(d); err != nil {
		return r, err
	}
	r.Parametres, d.zeros = d.Parametres, j.zeros
	if err := c.tirer(d, &r); err != nil {
		return r, err
	}
	avant := d.contexte(nil, nil)
	if c.modificateur != nil {
		if r.Modificateur, err = c.modificateur.Entier(avant); err != nil {
			return r, err
		}
	}
	r.Modificateur += d.Plus
	if c.seuil != nil {
		n, err := c.seuil.Entier(avant)
		if err != nil {
			return r, err
		}
		r.Seuil = &n
	}
	return r, j.conclure(&c, d, &r)
}

// conclure juge le jet, sauf s'il attend qu'on choisisse ses dés.
func (j *Jet) conclure(c *corps, d Demande, r *Resultat) error {
	if r.AChoisir > 0 {
		r.Verdict, r.Localisation, r.Total, r.Marge = Verdict{}, "", 0, 0
		return nil
	}
	if err := j.calculer(d, r); err != nil {
		return err
	}
	if err := c.classer(d, r); err != nil {
		return err
	}
	return j.localiser(d, r)
}

// Attend : des dés sont lancés, et le joueur n'a pas encore choisi ceux qu'il garde.
func (r *Resultat) Attend() bool { return r.AChoisir > 0 }

// Choisir garde ces dés (leurs rangs, à partir de 0), lance leurs explosions s'il y en a, et juge le jet.
func (j *Jet) Choisir(d Demande, r Resultat, garde []int) (Resultat, error) {
	if !r.Attend() {
		return r, refus("Ce jet n'attend pas de choix.")
	}
	if len(garde) > r.AChoisir {
		return r, refus("Gardez %d dé%s au plus.", r.AChoisir, map[bool]string{true: "s"}[r.AChoisir > 1])
	}
	c, err := j.avec(r.Variantes)
	if err != nil {
		return r, err
	}
	d.Variantes, d.Parametres, d.zeros = r.Variantes, r.Parametres, j.zeros
	r.Des = slices.Clone(r.Des)
	for i := range r.Des {
		r.Des[i].Garde = false
	}
	for _, i := range garde {
		if i < 0 || i >= len(r.Des) || r.Des[i].Garde {
			return r, refus("Ces dés ne sont pas ceux du jet.")
		}
		r.Des[i].Garde = true
	}
	c.situer(&r)
	r.AChoisir = 0
	l := &lecteur{saisie: d.Saisie}
	if err := c.exploserGardes(d, l, &r); err != nil {
		return r, err
	}
	if err := l.fin(); err != nil {
		return r, err
	}
	if err := c.compter(d, &r); err != nil {
		return r, err
	}
	return r, j.conclure(&c, d, &r)
}

// calculer : les résultats que montre le jet, puis ce qu'il compte.
func (j *Jet) calculer(d Demande, r *Resultat) error {
	if len(j.resultats) == 0 && j.compte == nil {
		return nil
	}
	d.zeros = j.zeros
	r.Resultats = nil
	ctx := r.contexte(d)
	for _, x := range j.resultats {
		n, err := x.formule.Entier(ctx)
		if err != nil {
			return err
		}
		m := Montre{Cle: x.Cle, Valeur: n, Texte: x.Nom + " " + strconv.Itoa(n)}
		if n < 0 && x.Negatif != "" {
			m.Texte = x.Negatif + " " + strconv.Itoa(-n)
		}
		r.Resultats = append(r.Resultats, m)
		ctx.Valeurs["res."+x.Cle] = n
	}
	if j.compte == nil {
		return nil
	}
	n, err := j.compte.Entier(ctx)
	r.Brut = n
	return err
}

// regler : la valeur de chaque paramètre du jet : celle de la demande, sinon son défaut.
func (j *Jet) regler(d Demande) (map[string]int, error) {
	for k := range d.Parametres {
		if !slices.ContainsFunc(j.parametres, func(x parametre) bool { return x.Cle == k }) {
			return nil, refus("Ce jet n'a pas de réglage « %.40s ».", k)
		}
	}
	if len(j.parametres) == 0 {
		return nil, nil
	}
	sans, out := d, map[string]int{}
	sans.Parametres = nil
	for _, x := range j.parametres {
		if n, ok := d.Parametres[x.Cle]; ok {
			if n < x.Min || n > x.Max {
				return nil, refus("« %s » : de %d à %d.", x.Nom, x.Min, x.Max)
			}
			out[x.Cle] = n
			continue
		}
		n := 0
		if x.defaut != nil {
			var err error
			if n, err = x.defaut.Entier(sans.contexte(nil, nil)); err != nil {
				return nil, err
			}
		}
		out[x.Cle] = min(max(n, x.Min), x.Max)
	}
	return out, nil
}

// tirer remplit les dés, Nat, Faces et Brut.
func (c *corps) tirer(d Demande, r *Resultat) error {
	avant := d.contexte(nil, nil)
	type tirage struct {
		g           *groupe
		n, f, garde int // garde : dés gardés du groupe
		debut, plus int // plus : dizaines lancées en plus de chaque d100
	}
	var l []tirage
	total := 0
	for i := range c.des {
		g := &c.des[i]
		n, err := g.nombre.Entier(avant)
		if err != nil {
			return err
		}
		f := 0
		if g.sorte != nil {
			f = g.sorte.Combien()
		} else if f, err = g.faces.Entier(avant); err != nil {
			return err
		}
		if d.FacesMax > 1 && g.sorte == nil {
			f = min(f, d.FacesMax)
		}
		if n = max(0, n); f < 2 || f > des.FacesMax || total+n > des.DesMax {
			return refus("Ce jet lance %dd%d : de 0 à %d dés, de 2 à %d faces.", n, f, des.DesMax, des.FacesMax)
		}
		plus := 0
		if g.dizaines != nil && f == 100 { // un dé réduit par un état n'est plus un d100
			if plus, err = g.dizaines.Entier(avant); err != nil {
				return err
			}
			if plus = max(0, plus); plus > dizainesMax {
				return refus("Ce jet lance %d dizaines en plus : %d au plus.", plus, dizainesMax)
			}
		}
		total += n
		t := tirage{g: g, n: n, f: f, garde: n, plus: plus}
		if g.garder != nil {
			k, err := g.garder.nombre.Entier(avant)
			if err != nil {
				return err
			}
			t.garde = max(0, min(n, k))
		}
		l = append(l, t)
	}
	gardes := -1 // sur l'ensemble des groupes
	if c.garder != nil {
		n, err := c.garder.nombre.Entier(avant)
		if err != nil {
			return err
		}
		gardes = max(0, n)
	}

	if d.Saisie != nil && c.saisie != "chaque" {
		if c.saisie == "total" || c.saisie == "valeur" {
			if len(d.Saisie) != 1 {
				return refus("Saisissez le résultat lancé à la table.")
			}
			r.Brut = d.Saisie[0]
			if total == 1 { // un seul dé : son total est ce qu'il montre
				i := slices.IndexFunc(l, func(t tirage) bool { return t.n == 1 })
				if c.saisie == "total" && l[i].g.explose == nil && (r.Brut < 1 || r.Brut > l[i].f) {
					return refus("Saisissez le résultat du d%d lancé à la table (1 à %d).", l[i].f, l[i].f)
				}
				r.Nat, r.Faces = r.Brut, l[i].f
			}
			return nil
		}
		// les dés gardés, dans l'ordre des groupes
		var faces []int
		for _, t := range l {
			for range t.garde {
				faces = append(faces, t.f)
			}
		}
		if gardes >= 0 && gardes < len(faces) {
			slices.Sort(faces)
			slices.Reverse(faces)
			faces = faces[:gardes]
		}
		if len(d.Saisie) != len(faces) {
			if len(faces) == 1 {
				return refus("Saisissez le résultat du d%d lancé à la table (1 à %d).", faces[0], faces[0])
			}
			return refus("Saisissez les %d dés gardés, lancés à la table.", len(faces))
		}
		for i, v := range d.Saisie {
			if v < 1 || v > faces[i] {
				return refus("Saisissez le résultat du d%d lancé à la table (1 à %d).", faces[i], faces[i])
			}
			r.Des = append(r.Des, De{Faces: faces[i], Naturel: v, Valeur: v, Garde: true})
		}
		return c.compter(d, r)
	}

	// Vrais dés un par un : ils se lisent dans l'ordre où l'application les aurait lancés.
	lit := &lecteur{saisie: d.Saisie}
	for i := range l {
		t := &l[i]
		t.debut = len(r.Des)
		if err := t.g.lancer(d, t.n, t.f, t.plus, lit, r); err != nil {
			return err
		}
		if lit.manque && t.plus > 0 {
			return refus("Saisissez chaque dé lancé à la table, dans l'ordre : le d100, puis le chiffre (0 à 9) de chaque dizaine en plus.")
		} else if lit.manque {
			return lit.fin()
		}
		lances := r.Des[t.debut:]
		n := len(lances)
		if t.g.garder != nil {
			n = min(n, t.garde)
		}
		marquer(lances, n, t.g.garder == nil || t.g.garder.haut)
		if t.g.situe() {
			for k := range lances {
				lances[k].Groupe = i + 1
			}
		}
	}
	c.situer(r)
	if r.AChoisir = 0; c.garder != nil && c.garder.choix {
		if r.AChoisir = min(gardes, len(r.Des)); r.AChoisir > 0 {
			for i := range r.Des {
				r.Des[i].Garde = false
			}
			r.Brut, r.Nat, r.Faces, r.Resultats = 0, 0, 0, nil
			return lit.fin()
		}
	}
	if gardes >= 0 {
		var idx []int
		var restants []De
		for i, x := range r.Des {
			if x.Garde {
				idx, restants = append(idx, i), append(restants, x)
			}
		}
		marquer(restants, min(gardes, len(restants)), c.garder.haut)
		for k, i := range idx {
			r.Des[i].Garde = restants[k].Garde
		}
	}
	if err := c.exploserGardes(d, lit, r); err != nil {
		return err
	}
	if err := lit.fin(); err != nil {
		return err
	}
	return c.compter(d, r)
}

// lecteur donne les dés un par un : tirés au hasard, ou lus dans ce qui a été saisi à la table.
type lecteur struct {
	saisie []int // nil : au hasard
	lus    int
	manque bool
}

func (l *lecteur) lire(min, max int) int {
	if l.lus >= len(l.saisie) || l.saisie[l.lus] < min || l.saisie[l.lus] > max {
		l.manque = true
		return min
	}
	l.lus++
	return l.saisie[l.lus-1]
}

// de : un dé à f faces.
func (l *lecteur) de(f int) int {
	if l.saisie == nil {
		return des.De(f)
	}
	return l.lire(1, f)
}

// chiffre : celui d'une dizaine, 0 à 9 (une face « 10 » du dé vaut 0).
func (l *lecteur) chiffre() int {
	if l.saisie == nil {
		return des.De(10) % 10
	}
	return l.lire(0, 9)
}

// fin : tout ce qui devait être saisi l'a été, et rien de plus.
func (l *lecteur) fin() error {
	switch {
	case l.manque:
		return refus("Saisissez chaque dé lancé à la table, dans l'ordre, relances comprises.")
	case l.saisie != nil && l.lus < len(l.saisie):
		return refus("Vous avez saisi trop de dés pour ce jet.")
	}
	return nil
}

// situe : le jet a besoin de savoir quels dés viennent de ce groupe.
func (g *groupe) situe() bool {
	return g.cle != "" || g.sorte != nil || g.explose != nil && g.explose.apres
}

// situer rend à chaque dé les noms de son groupe, que le jet rangé n'a pas gardés.
func (c *corps) situer(r *Resultat) {
	for i := range r.Des {
		if g := c.groupeDe(r.Des[i]); g != nil {
			r.Des[i].cles = g.cles()
		}
	}
}

func (c *corps) groupeDe(x De) *groupe {
	if x.Groupe < 1 || x.Groupe > len(c.des) {
		return nil
	}
	return &c.des[x.Groupe-1]
}

// exploserGardes : les explosions qui attendaient qu'on ait gardé les dés.
func (c *corps) exploserGardes(d Demande, lit *lecteur, r *Resultat) error {
	ajoutes := map[*groupe]int{}
	for i := 0; i < len(r.Des); i++ {
		g := c.groupeDe(r.Des[i])
		if g == nil || g.explose == nil || !g.explose.apres || !r.Des[i].Garde {
			continue
		}
		plus, err := g.suite(d, &r.Des[i], g.explose, lit)
		if err != nil {
			return err
		}
		if plus && ajoutes[g] < g.explose.max && len(r.Des) < des.DesMax+relancesMax {
			ajoutes[g]++
			x := g.neuf(r.Des[i].Faces, lit.de(r.Des[i].Faces))
			x.Garde, x.Groupe, x.cles = true, r.Des[i].Groupe, r.Des[i].cles
			r.Des = append(r.Des, x)
		}
		if lit.manque {
			return lit.fin()
		}
	}
	return nil
}

func marquer(l []De, n int, haut bool) {
	v := make([]int, len(l))
	for i, x := range l {
		v[i] = x.Valeur
	}
	for i, ok := range des.Garder(v, n, haut) {
		l[i].Garde = ok
	}
}

// neuf : un dé de ce groupe qui montre v.
func (g *groupe) neuf(f, v int) De {
	x := De{Faces: f, Naturel: v, Valeur: v, Moins: g.moins}
	if g.sorte != nil {
		x.De, x.Face = g.sorte.Cle, v
		s, n := g.sorte.Face(v)
		x.Naturel, x.Valeur, x.Symboles = n, n, maps.Clone(s)
	}
	return x
}

// ajouter mêle au dé x une autre de ses faces (signe : 1 ou -1).
func (x *De) ajouter(y De, signe int) {
	x.Valeur += signe * y.Valeur
	for k, n := range y.Symboles {
		if x.Symboles == nil {
			x.Symboles = map[string]int{}
		}
		if x.Symboles[k] += signe * n; x.Symboles[k] == 0 {
			delete(x.Symboles, k)
		}
	}
}

// lancer : n dés à f faces, avec leurs relances et leurs explosions. Un dé ajouté passe à la suite,
// et peut à son tour en ajouter un.
func (g *groupe) lancer(d Demande, n, f, plus int, lit *lecteur, r *Resultat) error {
	ajoutes := map[*relance]int{}
	for k := 0; k < n; k++ {
		x := g.neuf(f, dizaines(lit.de(f), plus, g.dizainesGarde, lit.chiffre))
		for _, y := range []*relance{g.relance, g.explose} {
			if y == nil || y.apres {
				continue
			}
			un, err := g.suiteDe(d, &x, y, func() int { return dizaines(lit.de(f), plus, g.dizainesGarde, lit.chiffre) })
			if err != nil {
				return err
			}
			if un && ajoutes[y] < y.max {
				ajoutes[y]++
				n++
			}
		}
		r.Des = append(r.Des, x)
	}
	return nil
}

func (g *groupe) suite(d Demande, x *De, y *relance, lit *lecteur) (ajoute bool, err error) {
	return g.suiteDe(d, x, y, func() int { return lit.de(x.Faces) })
}

// suiteDe relance ou fait exploser le dé x tant que la règle y le dit ; ajoute : un dé de plus.
func (g *groupe) suiteDe(d Demande, x *De, y *relance, tirer func() int) (ajoute bool, err error) {
	v := g.neuf(x.Faces, x.Naturel)
	if g.sorte != nil {
		v = g.neuf(x.Faces, x.Face)
	}
	for i := 0; i < y.max; i++ {
		plus := map[string]any{"de": v.Naturel, "faces": x.Faces}
		for k, n := range v.Symboles {
			plus["symb."+k] = n
		}
		ok, err := y.si.Booleen(d.contexte(plus, nil))
		if err != nil || !ok {
			return false, err
		}
		if y.mode == "ajoute" {
			return true, nil
		}
		v = g.neuf(x.Faces, tirer())
		switch y.mode {
		case "remplace":
			*x = v
		case "retranche":
			x.ajouter(v, -1)
		default:
			x.ajouter(v, 1)
		}
	}
	return false, nil
}

// compter : ce que valent les dés gardés, et le premier d'entre eux.
func (c *corps) compter(d Demande, r *Resultat) error {
	r.Brut, r.Nat, r.Faces = 0, 0, 0
	for _, x := range r.Des {
		if !x.Garde {
			continue
		}
		signe := 1
		if x.Moins {
			signe = -1
		} else if r.Faces == 0 {
			r.Nat, r.Faces = x.Naturel, x.Faces
		}
		if c.vaut == nil {
			r.Brut += signe * x.Valeur
			continue
		}
		plus := map[string]any{"de": x.Valeur, "faces": x.Faces}
		for k, n := range x.Symboles {
			plus["symb."+k] = n
		}
		ctx := d.contexte(plus, nil)
		if c.vaut.Type() == formules.Booleen {
			ok, err := c.vaut.Booleen(ctx)
			if err != nil {
				return err
			}
			if ok {
				r.Brut += signe
			}
			continue
		}
		n, err := c.vaut.Entier(ctx)
		if err != nil {
			return err
		}
		r.Brut += signe * n
	}
	return nil
}

// ---------------------------------------------------------------- classer

func (r *Resultat) contexte(d Demande) formules.Contexte {
	d.Parametres = r.Parametres
	plus := map[string]any{"total": r.Total, "brut": r.Brut, "nat": r.Nat, "faces": r.Faces,
		"dizaine": r.Nat % 100 / 10, "unite": r.Nat % 10}
	if len(d.zeros) > 0 {
		r.nommes(plus)
	}
	return d.contexte(plus, func(n int) int {
		k := 0
		for _, x := range r.Des {
			if x.Garde && x.Naturel == n {
				k++
			}
		}
		return k
	})
}

// nommes ajoute à v ce que les dés gardés donnent : symboles (les dés soustraits en moins), groupes, et
// résultats déjà calculés.
func (r *Resultat) nommes(v map[string]any) {
	compte := map[string]int{}
	vus := map[string]bool{}
	for _, x := range r.Des {
		if !x.Garde {
			continue
		}
		signe := 1
		if x.Moins {
			signe = -1
		}
		for k, n := range x.Symboles {
			compte["symb."+k] += signe * n
		}
		for _, k := range x.cles {
			o := "des." + k + "."
			compte[o+"nombre"]++
			compte[o+"total"] += x.Valeur
			if !vus[k] {
				vus[k], compte[o+"haut"], compte[o+"bas"] = true, x.Valeur, x.Valeur
			}
			compte[o+"haut"], compte[o+"bas"] = max(compte[o+"haut"], x.Valeur), min(compte[o+"bas"], x.Valeur)
		}
	}
	for k, n := range compte {
		v[k] = n
	}
	for _, x := range r.Resultats {
		v["res."+x.Cle] = x.Valeur
	}
}

// classer : total, marge et palier.
func (c *corps) classer(d Demande, r *Resultat) error {
	r.Total = r.Brut + r.Modificateur + r.Ajout
	ctx, reussi := r.contexte(d), false
	if r.Seuil != nil {
		s := *r.Seuil
		ctx.Valeurs["seuil"] = s
		r.Marge, reussi = r.Total-s, r.Total >= s
		if c.sens == "au_plus" {
			r.Marge, reussi = s-r.Total, r.Total <= s
		}
		if c.marge != nil {
			n, err := c.marge.Entier(ctx)
			if err != nil {
				return err
			}
			r.Marge = n
		}
		ctx.Valeurs["marge"], ctx.Valeurs["reussi"] = r.Marge, reussi
	}
	r.Verdict = Verdict{Reussite: reussi}
	if reussi {
		r.Verdict.Rang = 1
	}
	duDe := true
	for _, p := range c.paliers {
		for _, n := range p.si.Noms() {
			if n == "total" || n == "marge" || n == "reussi" {
				duDe = false
			}
		}
		ok, err := p.si.Booleen(ctx)
		if err != nil {
			return err
		}
		if ok {
			r.Verdict = p.verdict()
			r.Verdict.DuDe = duDe
			break
		}
	}
	return nil
}

func (p *palier) verdict() Verdict {
	return Verdict{Cle: p.Cle, Nom: p.Nom, Reussite: p.Reussite, Rang: p.Rang, Degats: p.Degats, Table: p.Table}
}

// Effet : ce que le verdict change, chiffré.
type Effet struct {
	Cible     bool // chez la cible ; sinon chez celui qui a lancé
	Ressource string
	Reserve   string
	Valeur    int
}

// Effets : ce que change le verdict de r ; ceux dont la condition est fausse, ou qui valent 0, n'y sont
// pas.
func (j *Jet) Effets(d Demande, r Resultat) (out []Effet, err error) {
	if r.Attend() || r.Verdict.Cle == "" {
		return nil, nil
	}
	c, err := j.avec(r.Variantes)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(c.paliers, func(p palier) bool { return p.Cle == r.Verdict.Cle })
	if i < 0 || len(c.paliers[i].effets) == 0 {
		return nil, nil
	}
	d.zeros = j.zeros
	r.Des = slices.Clone(r.Des)
	c.situer(&r)
	ctx := r.complet(d)
	for _, x := range c.paliers[i].effets {
		if x.si != nil {
			if ok, err := x.si.Booleen(ctx); err != nil {
				return nil, err
			} else if !ok {
				continue
			}
		}
		n, err := x.valeur.Entier(ctx)
		if err != nil {
			return nil, err
		}
		if n != 0 {
			out = append(out, Effet{Cible: x.Qui == "cible", Ressource: x.Ressource, Reserve: x.Reserve, Valeur: n})
		}
	}
	return out, nil
}

// Meilleur : la plus belle réussite du jet (un état la donne d'office), parmi celles que l'arme permet (ses
// valeurs, « arme.… », dans lus).
func (j *Jet) Meilleur(lus map[string]any) (v Verdict, ok bool) {
	arme := map[string]any{}
	for k, x := range lus {
		if strings.HasPrefix(k, "arme.") {
			arme[k] = x
		}
	}
	for _, p := range j.base.paliers {
		if p.Reussite && (!ok || p.Rang > v.Rang) && (len(arme) == 0 || !p.si.Exclue(arme)) {
			v, ok = p.verdict(), true
		}
	}
	return v, ok
}

// ---------------------------------------------------------------- dépenses

// Depenses : ce que ce jet permet de payer après l'avoir lancé.
func (j *Jet) Depenses() []Depense { return j.depenses }

// Possible : le coût de la dépense cle sur ce résultat, ou pourquoi elle est refusée. Une dépense
// qui ajoute au total est refusée quand l'échec ne tient qu'au dé : elle ne pourrait rien changer.
func (j *Jet) Possible(cle string, d Demande, r Resultat) (x Depense, cout int, err error) {
	i := slices.IndexFunc(j.depenses, func(x Depense) bool { return x.Cle == cle })
	if i < 0 {
		return x, 0, refus("Ce jet ne prévoit pas cette dépense.")
	}
	x = j.depenses[i]
	if slices.Contains(r.Depenses, cle) {
		return x, 0, refus("Cette dépense a déjà été faite sur ce jet.")
	}
	if x.Genre == "ajouter" && r.Verdict.DuDe && !r.Verdict.Reussite {
		return x, 0, refus("Rien ne rattrape cet échec : il ne tient qu'au dé.")
	}
	if r.Attend() {
		return x, 0, refus("Choisissez d'abord les dés que vous gardez.")
	}
	d.zeros = j.zeros
	c, err := j.avec(r.Variantes)
	if err != nil {
		return x, 0, err
	}
	r.Des = slices.Clone(r.Des)
	c.situer(&r)
	ctx := r.complet(d)
	if x.si != nil {
		if ok, err := x.si.Booleen(ctx); err != nil {
			return x, 0, err
		} else if !ok {
			return x, 0, refus("Cette dépense n'est pas permise sur ce résultat.")
		}
	}
	if x.max != nil {
		n, bas, haut, err := x.bornes(ctx, d.Montant)
		if err != nil {
			return x, 0, err
		}
		if n < bas || n > haut {
			return x, 0, refus("Montant : de %d à %d.", bas, haut)
		}
		ctx.Valeurs["montant"] = n
	}
	cout = 1
	if x.cout != nil {
		if cout, err = x.cout.Entier(ctx); err != nil {
			return x, 0, err
		}
		cout = max(0, cout)
	}
	return x, cout, nil
}

// bornes d'un montant libre ; n : celui demandé, ou le plus petit.
func (x *Depense) bornes(ctx formules.Contexte, demande int) (n, bas, haut int, err error) {
	bas = 1
	if x.min != nil {
		if bas, err = x.min.Entier(ctx); err != nil {
			return
		}
	}
	if haut, err = x.max.Entier(ctx); err != nil {
		return
	}
	if bas = max(0, bas); haut < bas {
		return 0, bas, haut, refus("Vous n'avez pas de quoi faire cette dépense.")
	}
	if n = demande; n == 0 {
		n = bas
	}
	return n, bas, haut, nil
}

// Montants : ce qu'on peut mettre dans la dépense cle sur ce résultat ; ok : elle se choisit.
func (j *Jet) Montants(cle string, d Demande, r Resultat) (bas, haut int, ok bool) {
	i := slices.IndexFunc(j.depenses, func(x Depense) bool { return x.Cle == cle })
	if i < 0 || j.depenses[i].max == nil {
		return 0, 0, false
	}
	d.zeros = j.zeros
	if c, err := j.avec(r.Variantes); err == nil {
		r.Des = slices.Clone(r.Des)
		c.situer(&r)
	}
	_, bas, haut, err := j.depenses[i].bornes(r.complet(d), 0)
	return bas, haut, err == nil
}

// complet : le contexte d'un jet classé.
func (r *Resultat) complet(d Demande) formules.Contexte {
	ctx := r.contexte(d)
	if r.Seuil != nil {
		ctx.Valeurs["seuil"], ctx.Valeurs["marge"], ctx.Valeurs["reussi"] = *r.Seuil, r.Marge, r.Verdict.Reussite
	}
	return ctx
}

// Depenser applique la dépense cle, une fois payée : le total augmente, les dés se relancent, ou le
// palier change. Le seuil reste celui du jet.
func (j *Jet) Depenser(cle string, d Demande, r Resultat) (Resultat, error) {
	x, _, err := j.Possible(cle, d, r)
	if err != nil {
		return r, err
	}
	d.Variantes, d.Parametres = r.Variantes, r.Parametres
	c, err := j.avec(r.Variantes)
	if err != nil {
		return r, err
	}
	d.zeros = j.zeros
	r.Des = slices.Clone(r.Des)
	c.situer(&r)
	r.Depenses = append(slices.Clone(r.Depenses), cle)
	switch x.Genre {
	case "ajouter":
		ctx := r.complet(d)
		if x.max != nil {
			n, _, _, err := x.bornes(ctx, d.Montant)
			if err != nil {
				return r, err
			}
			ctx.Valeurs["montant"] = n
		}
		n, err := x.valeur.Entier(ctx)
		if err != nil {
			return r, err
		}
		r.Ajout += n
	case "relancer":
		r.Des = []De{}
		if err := c.tirer(d, &r); err != nil {
			return r, err
		}
		return r, j.conclure(&c, d, &r)
	case "palier":
		for _, p := range c.paliers {
			if p.Cle == x.Palier {
				r.Verdict = p.verdict()
				return r, j.localiser(d, &r)
			}
		}
		return r, refus("Ce jet n'a plus ce palier.")
	}
	if err = c.classer(d, &r); err == nil {
		err = j.localiser(d, &r)
	}
	return r, err
}

// Rejuger : les mêmes dés, jugés sur une autre situation (une autre cible d'une zone) : total, seuil,
// marge, palier et localisation. Ce que les dépenses ont fait à r reste.
func (j *Jet) Rejuger(d Demande, r Resultat) (Resultat, error) {
	c, err := j.avec(r.Variantes)
	if err != nil {
		return r, err
	}
	d.Variantes, d.Parametres, d.zeros = r.Variantes, r.Parametres, j.zeros
	r.Des = slices.Clone(r.Des)
	c.situer(&r)
	if r.Attend() {
		return r, refus("Choisissez d'abord les dés que vous gardez.")
	}
	if len(r.Des) > 0 { // sinon le total a été saisi à la table : il reste
		if err := c.compter(d, &r); err != nil {
			return r, err
		}
		if err := j.calculer(d, &r); err != nil {
			return r, err
		}
	}
	avant := d.contexte(nil, nil)
	r.Modificateur = 0
	if c.modificateur != nil {
		if r.Modificateur, err = c.modificateur.Entier(avant); err != nil {
			return r, err
		}
	}
	r.Modificateur += d.Plus
	r.Seuil, r.Marge = nil, 0
	if c.seuil != nil {
		n, err := c.seuil.Entier(avant)
		if err != nil {
			return r, err
		}
		r.Seuil = &n
	}
	if err = c.classer(d, &r); err != nil {
		return r, err
	}
	for _, cle := range r.Depenses { // un palier acheté vaut pour toutes les situations, sans en rabaisser une meilleure
		i := slices.IndexFunc(j.depenses, func(x Depense) bool { return x.Cle == cle })
		if i < 0 || j.depenses[i].Genre != "palier" {
			continue
		}
		for _, p := range c.paliers {
			mieux := p.Reussite && !r.Verdict.Reussite || p.Reussite == r.Verdict.Reussite && p.Rang > r.Verdict.Rang
			if p.Cle == j.depenses[i].Palier && mieux {
				r.Verdict = p.verdict()
			}
		}
	}
	return r, j.localiser(d, &r)
}

// ---------------------------------------------------------------- localisation

// localiser : la zone que le jet désigne, si le jet a une localisation et que le verdict est une
// réussite. Un nombre qui tombe hors de toute zone ne dit rien.
func (j *Jet) localiser(d Demande, r *Resultat) error {
	r.Localisation = ""
	if j.locale == nil || !r.Verdict.Reussite {
		return nil
	}
	n, err := j.locale.formule.Entier(r.complet(d))
	if err != nil {
		return err
	}
	for _, z := range j.locale.zones {
		if n >= z.De && n <= z.A {
			r.Localisation = z.Nom
			break
		}
	}
	return nil
}

// ---------------------------------------------------------------- opposition

// Issue : qui l'emporte dans un jet opposé.
type Issue struct {
	Gagnant string `json:"gagnant"` // « attaquant » ou « defenseur »
	Ecart   int    `json:"ecart"`   // la marge de l'attaquant moins celle du défenseur
}

// Opposant : la clé du jet que lance celui à qui ce jet s'oppose (vide : ce jet n'a pas d'opposition).
func (j *Jet) Opposant() string {
	if j.oppose == nil {
		return ""
	}
	return j.oppose.Jet
}

// Opposer tranche le jet de l'attaquant (celui-ci) contre celui du défenseur, comparaison après
// comparaison dans l'ordre de « opposition.compare » : le rang et la marge, le plus grand l'emporte ;
// le total, le plus grand en « au_moins », le plus petit en « au_plus » (selon le sens de ce jet).
// À égalité sur toutes : « opposition.egalite », le défenseur par défaut. Le verdict de chacun
// (réussite ou échec) n'est pas jugé ici.
func (j *Jet) Opposer(attaquant, defenseur Resultat) (Issue, error) {
	if j.oppose == nil {
		return Issue{}, refus("Ce jet n'a pas d'opposition.")
	}
	sortie := Issue{Ecart: attaquant.Marge - defenseur.Marge}
	for _, c := range j.oppose.Compare {
		a, d := 0, 0
		switch c {
		case "rang":
			a, d = attaquant.Verdict.Rang, defenseur.Verdict.Rang
		case "marge":
			a, d = attaquant.Marge, defenseur.Marge
		case "total":
			a, d = attaquant.Total, defenseur.Total
			if j.base.sens == "au_plus" {
				a, d = -a, -d
			}
		default:
			return Issue{}, refus("Comparaison « %s » inconnue.", c)
		}
		switch {
		case a > d:
			sortie.Gagnant = "attaquant"
			return sortie, nil
		case a < d:
			sortie.Gagnant = "defenseur"
			return sortie, nil
		}
	}
	sortie.Gagnant = "defenseur"
	if j.oppose.Egalite == "attaquant" {
		sortie.Gagnant = "attaquant"
	}
	return sortie, nil
}

// ---------------------------------------------------------------- variantes qui s'annulent

// Resoudre : les variantes choisies (clés) qui s'appliquent, dans l'ordre du pack, et celles que
// retire une annulation. Deux variantes dont l'une annule l'autre disparaissent ensemble (il suffit
// que le pack le dise d'un côté) ; une clé inconnue du jet est refusée, une clé répétée compte une fois.
func (j *Jet) Resoudre(choisies []string) (appliquees, annulees []string, err error) {
	choix := map[string]bool{}
	for _, k := range choisies {
		if _, ok := j.variantes[k]; !ok {
			return nil, nil, refus("Ce jet n'a pas de variante « %s ».", k)
		}
		choix[k] = true
	}
	retirees := map[string]bool{}
	for a, l := range j.annule {
		for _, b := range l {
			if choix[a] && choix[b] {
				retirees[a], retirees[b] = true, true
			}
		}
	}
	for _, k := range j.ordre {
		switch {
		case retirees[k]:
			annulees = append(annulees, k)
		case choix[k]:
			appliquees = append(appliquees, k)
		}
	}
	return appliquees, annulees, nil
}
