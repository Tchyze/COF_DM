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
	nombre, faces, dizaines *formules.Formule
	relance, explose        *relance
	garder                  *garde
	dizainesGarde           bool // dizaines en plus : garder la plus haute (sinon la plus basse)
}

type relance struct {
	si   *formules.Formule
	mode string
	max  int
}

type garde struct {
	haut   bool
	nombre *formules.Formule
}

type palier struct {
	pack.Palier
	si *formules.Formule
}

// Depense : ce qu'on peut payer après le jet.
type Depense struct {
	pack.Depense
	cout, valeur, si *formules.Formule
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
		j.oppose = d.Opposition
		if d.Localisation != nil {
			j.locale = &localisation{formule: prog.Formule(ou + ".localisation.formule"), zones: d.Localisation.Zones}
		}
		for k, x := range d.Depenses {
			o := ou + ".depenses." + strconv.Itoa(k)
			j.depenses = append(j.depenses, Depense{Depense: x, cout: prog.Formule(o + ".cout"), valeur: prog.Formule(o + ".valeur"), si: prog.Formule(o + ".si")})
		}
		out[d.Cle] = j
	}
	return out
}

func lireCorps(prog *pack.Programmes, ou string, l []pack.De, g *pack.Garder, paliers []pack.Palier, sens, saisie string) corps {
	garder := func(o string, g *pack.Garder) *garde {
		if g == nil {
			return nil
		}
		return &garde{haut: g.Quoi == "haut", nombre: prog.Formule(o + ".garder.nombre")}
	}
	relancer := func(o string, r *pack.Relance, vide string) *relance {
		if r == nil {
			return nil
		}
		x := &relance{si: prog.Formule(o + ".si"), mode: r.Mode, max: r.Max}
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
		c.des = append(c.des, groupe{nombre: prog.Formule(o + ".nombre"), faces: prog.Formule(o + ".faces"), dizaines: prog.Formule(o + ".dizaines.plus"), dizainesGarde: garderDizaine,
			relance: relancer(o+".relance", d.Relance, "remplace"), explose: relancer(o+".explose", d.Explose, "cumule"), garder: garder(o, d.Garder)})
	}
	for i, p := range paliers {
		c.paliers = append(c.paliers, palier{Palier: p, si: prog.Formule(ou + ".paliers." + strconv.Itoa(i) + ".si")})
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
	if len(j.base.des) == 0 {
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
	Saisie []int
}

// contexte : les valeurs de la demande, plus celles que le jet calcule.
func (d Demande) contexte(plus map[string]any, combien func(int) int) formules.Contexte {
	v := maps.Clone(d.Valeurs)
	if v == nil {
		v = map[string]any{}
	}
	for k, n := range d.Parametres {
		v["p."+k] = n
	}
	maps.Copy(v, plus)
	return formules.Contexte{Valeurs: v, ModDe: d.ModDe, Combien: combien}
}

// De : un dé lancé.
type De struct {
	Faces   int  `json:"faces"`
	Naturel int  `json:"nat"`    // ce qu'il montre
	Valeur  int  `json:"valeur"` // avec ses explosions cumulées
	Garde   bool `json:"garde"`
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
}

// Resultat : un jet lancé et classé.
type Resultat struct {
	Jet       string   `json:"jet"`
	Variantes []string `json:"variantes,omitempty"`
	// Parametres : ceux du jet, défauts compris.
	Parametres   map[string]int `json:"parametres,omitempty"`
	Des          []De           `json:"des"`
	Nat          int            `json:"nat"` // le premier dé gardé ; 0 : aucun, ou saisi en total
	Faces        int            `json:"faces"`
	Brut         int            `json:"brut"` // la somme de ce que valent les dés gardés
	Modificateur int            `json:"modificateur"`
	Ajout        int            `json:"ajout,omitempty"` // ce que les dépenses ont ajouté
	Total        int            `json:"total"`
	Seuil        *int           `json:"seuil,omitempty"`
	Marge        int            `json:"marge"`
	Verdict      Verdict        `json:"verdict"`
	Depenses     []string       `json:"depenses,omitempty"`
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
	r.Parametres = d.Parametres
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
	if err = c.classer(d, &r); err == nil {
		err = j.localiser(d, &r)
	}
	return r, err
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
		f, err := g.faces.Entier(avant)
		if err != nil {
			return err
		}
		if d.FacesMax > 1 {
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
	reste, manque := d.Saisie, false
	chiffre := func() int { // le chiffre d'une dizaine : 0 à 9 (une face « 10 » du dé vaut 0)
		if d.Saisie == nil {
			return des.De(10) % 10
		}
		if len(reste) == 0 || reste[0] < 0 || reste[0] > 9 {
			manque = true
			return 0
		}
		v := reste[0]
		reste = reste[1:]
		return v
	}
	de := func(f int) int {
		if d.Saisie == nil {
			return des.De(f)
		}
		if len(reste) == 0 || reste[0] < 1 || reste[0] > f {
			manque = true
			return 1
		}
		v := reste[0]
		reste = reste[1:]
		return v
	}
	for i := range l {
		t := &l[i]
		t.debut = len(r.Des)
		if err := t.g.lancer(d, t.n, t.f, t.plus, de, chiffre, r); err != nil {
			return err
		}
		if manque {
			if t.plus > 0 {
				return refus("Saisissez chaque dé lancé à la table, dans l'ordre : le d100, puis le chiffre (0 à 9) de chaque dizaine en plus.")
			}
			return refus("Saisissez chaque dé lancé à la table, dans l'ordre, relances comprises.")
		}
		lances := r.Des[t.debut:]
		n := len(lances)
		if t.g.garder != nil {
			n = min(n, t.garde)
		}
		marquer(lances, n, t.g.garder == nil || t.g.garder.haut)
	}
	if len(reste) > 0 && d.Saisie != nil {
		return refus("Vous avez saisi trop de dés pour ce jet.")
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
	return c.compter(d, r)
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

// lancer : n dés à f faces, avec leurs relances et leurs explosions. Un dé ajouté passe à la suite,
// et peut à son tour en ajouter un.
func (g *groupe) lancer(d Demande, n, f, plus int, tirage func(int) int, chiffre func() int, r *Resultat) error {
	de := func(f int) int { return dizaines(tirage(f), plus, g.dizainesGarde, chiffre) }
	vrai := func(x *relance, v int) (bool, error) {
		return x.si.Booleen(d.contexte(map[string]any{"de": v, "faces": f}, nil))
	}
	ajoutes := map[*relance]int{}
	for k := 0; k < n; k++ {
		v := de(f)
		x := De{Faces: f, Naturel: v, Valeur: v}
		for _, y := range []*relance{g.relance, g.explose} {
			if y == nil {
				continue
			}
			v := x.Naturel
			for i := 0; i < y.max; i++ {
				ok, err := vrai(y, v)
				if err != nil {
					return err
				}
				if !ok {
					break
				}
				if y.mode == "ajoute" {
					if ajoutes[y] < y.max {
						ajoutes[y]++
						n++
					}
					break
				}
				v = de(f)
				if y.mode == "remplace" {
					x.Naturel, x.Valeur = v, v
				} else {
					x.Valeur += v
				}
			}
		}
		r.Des = append(r.Des, x)
	}
	return nil
}

// compter : ce que valent les dés gardés, et le premier d'entre eux.
func (c *corps) compter(d Demande, r *Resultat) error {
	r.Brut, r.Nat, r.Faces = 0, 0, 0
	for _, x := range r.Des {
		if !x.Garde {
			continue
		}
		if r.Faces == 0 {
			r.Nat, r.Faces = x.Naturel, x.Faces
		}
		if c.vaut == nil {
			r.Brut += x.Valeur
			continue
		}
		ctx := d.contexte(map[string]any{"de": x.Valeur, "faces": x.Faces}, nil)
		if c.vaut.Type() == formules.Booleen {
			ok, err := c.vaut.Booleen(ctx)
			if err != nil {
				return err
			}
			if ok {
				r.Brut++
			}
			continue
		}
		n, err := c.vaut.Entier(ctx)
		if err != nil {
			return err
		}
		r.Brut += n
	}
	return nil
}

// ---------------------------------------------------------------- classer

func (r *Resultat) contexte(d Demande) formules.Contexte {
	d.Parametres = r.Parametres
	return d.contexte(map[string]any{"total": r.Total, "brut": r.Brut, "nat": r.Nat, "faces": r.Faces,
		"dizaine": r.Nat % 100 / 10, "unite": r.Nat % 10}, func(n int) int {
		k := 0
		for _, x := range r.Des {
			if x.Garde && x.Naturel == n {
				k++
			}
		}
		return k
	})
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
	return Verdict{Cle: p.Cle, Nom: p.Nom, Reussite: p.Reussite, Rang: p.Rang, Degats: p.Degats}
}

// Meilleur : la plus belle réussite du jet (un état la donne d'office).
func (j *Jet) Meilleur() (v Verdict, ok bool) {
	for _, p := range j.base.paliers {
		if p.Reussite && (!ok || p.Rang > v.Rang) {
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
	ctx := r.complet(d)
	if x.si != nil {
		if ok, err := x.si.Booleen(ctx); err != nil {
			return x, 0, err
		} else if !ok {
			return x, 0, refus("Cette dépense n'est pas permise sur ce résultat.")
		}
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
	r.Depenses = append(slices.Clone(r.Depenses), cle)
	switch x.Genre {
	case "ajouter":
		n, err := x.valeur.Entier(r.complet(d))
		if err != nil {
			return r, err
		}
		r.Ajout += n
	case "relancer":
		r.Des = []De{}
		if err := c.tirer(d, &r); err != nil {
			return r, err
		}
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
	d.Variantes, d.Parametres = r.Variantes, r.Parametres
	r.Des = slices.Clone(r.Des)
	if len(r.Des) > 0 { // sinon le total a été saisi à la table : il reste
		if err := c.compter(d, &r); err != nil {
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
