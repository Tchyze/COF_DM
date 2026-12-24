package des

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Les dés et les symboles que déclare un pack système : aucun n'est connu de l'application.

// Limites d'un jeu de dés.
const (
	SortesMax     = 30
	SymbolesMax   = 30
	FacesSorteMax = 100 // faces d'un dé, répétitions comprises
	symbolesFace  = 6   // symboles différents d'une face
	memeSymbole   = 10  // fois le même symbole sur une face
	valeurMax     = 1000
	cleMax        = 20
	nomMax        = 100
)

// Icones : les dessins neutres que l'application sait faire d'un symbole.
var Icones = []string{"cercle", "carre", "triangle", "losange", "croix", "coche", "etoile", "soleil", "lune", "eclair", "flamme", "goutte",
	"onde", "feuille", "coeur", "crane", "oeil", "main", "couronne", "bouclier", "epee", "clef", "spirale", "fleche"}

// Symbole d'un dé. Vaut : ce qu'il compte là où un nombre est attendu ; absent : il n'en donne pas.
type Symbole struct {
	Cle   string `json:"cle"`
	Nom   string `json:"nom"`
	Icone string `json:"icone,omitempty"`
	Vaut  *int   `json:"vaut,omitempty"`
}

// Face d'un dé : une valeur, des symboles, les deux, ou rien. Fois : combien de faces pareilles.
type Face struct {
	Valeur   *int           `json:"valeur,omitempty"`
	Symboles map[string]int `json:"symboles,omitempty"`
	Fois     int            `json:"fois,omitempty"`
}

// Sorte : un dé du pack.
type Sorte struct {
	Cle     string `json:"cle"`
	Nom     string `json:"nom"`
	Couleur string `json:"couleur,omitempty"` // « #rrggbb »
	Faces   []Face `json:"faces"`

	jeu       *Jeu
	depliees  []Face   // une par face du dé, dans l'ordre
	sansVaut  []string // les noms de ses symboles sans valeur
	valeurs   []int    // ce que compte chaque face
	meilleure int      // rang de la face qui compte le plus
}

// Jeu : les dés d'un pack. Le jeu nil n'a que des dés ordinaires.
type Jeu struct {
	symboles map[string]Symbole
	rangs    []string // les symboles, dans l'ordre du pack
	sortes   map[string]*Sorte
	ordre    []*Sorte
	libre    bool // tout dé nommé est admis : seule la forme d'une formule compte
}

var (
	reCle     = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	reCouleur = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	// une clé qui se lirait comme un dé ordinaire ou comme ce qu'on garde
	reCleDe     = regexp.MustCompile(`^d\d*$`)
	reCleGarder = regexp.MustCompile(`^k[hl]?\d*$`)
	reFin       = regexp.MustCompile(`^k[hl]?\d*$`)
)

func cleFausse(cle string) string {
	switch {
	case !reCle.MatchString(cle) || len(cle) > cleMax || cle == "constructor" || cle == "prototype":
		return "clé attendue : elle commence par une lettre (« veille »), puis lettres sans accent, chiffres et « _ », " + strconv.Itoa(cleMax) + " caractères au plus"
	}
	return ""
}

// NouveauJeu vérifie et prépare les dés d'un pack. echec reçoit chaque faute avec son chemin ; le jeu
// rendu n'a alors aucun sens.
func NouveauJeu(symboles []Symbole, sortes []Sorte, echec func(chemin, format string, a ...any)) *Jeu {
	j := &Jeu{symboles: map[string]Symbole{}, sortes: map[string]*Sorte{}}
	if len(symboles) > SymbolesMax {
		echec("symboles", "%d entrées au plus", SymbolesMax)
		return j
	}
	if len(sortes) > SortesMax {
		echec("des", "%d entrées au plus", SortesMax)
		return j
	}
	nom := func(ou, s string) {
		if strings.TrimSpace(s) == "" {
			echec(ou, "nom manquant")
		} else if len([]rune(s)) > nomMax {
			echec(ou, "%d caractères au plus", nomMax)
		}
	}
	for i, x := range symboles {
		ou := "symboles." + strconv.Itoa(i)
		if m := cleFausse(x.Cle); m != "" {
			echec(ou+".cle", "%s", m)
		}
		if _, vu := j.symboles[x.Cle]; vu {
			echec(ou+".cle", "clé « %.40s » en double", x.Cle)
		}
		nom(ou+".nom", x.Nom)
		if x.Icone != "" && !slices.Contains(Icones, x.Icone) {
			echec(ou+".icone", "dessin « %.40s » inconnu ; ceux de l'application : %s", x.Icone, strings.Join(Icones, ", "))
		}
		if x.Vaut != nil && (*x.Vaut < -valeurMax || *x.Vaut > valeurMax) {
			echec(ou+".vaut", "entre -%d et %d", valeurMax, valeurMax)
		}
		j.symboles[x.Cle] = x
		j.rangs = append(j.rangs, x.Cle)
	}
	for i := range sortes {
		x := sortes[i]
		j.sorteNeuve("des."+strconv.Itoa(i), &x, nom, echec)
	}
	for i, x := range sortes { // deux clés que la notation confondrait
		for _, y := range sortes {
			fin, ok := strings.CutPrefix(x.Cle, y.Cle)
			if ok && fin != "" && reFin.MatchString(fin) {
				echec("des."+strconv.Itoa(i)+".cle", "« 2d%s » se lirait aussi « 2d%s », dont on garde des dés : changez cette clé, par exemple « %s_%s »", x.Cle, y.Cle, y.Cle, fin)
			}
			if x.Cle == "d"+y.Cle {
				echec("des."+strconv.Itoa(i)+".cle", "« %s » se lirait aussi comme un dé « %s » : changez cette clé, par exemple « autre_%s »", x.Cle, y.Cle, y.Cle)
			}
		}
	}
	return j
}

func (j *Jeu) sorteNeuve(ou string, x *Sorte, nom func(string, string), echec func(string, string, ...any)) {
	if m := cleFausse(x.Cle); m != "" {
		echec(ou+".cle", "%s", m)
	} else if reCleDe.MatchString(x.Cle) {
		echec(ou+".cle", "« %s » se lit comme un dé ordinaire : choisissez un nom, par exemple « veille »", x.Cle)
	} else if reCleGarder.MatchString(x.Cle) {
		echec(ou+".cle", "« %s » se lit comme les dés à garder (« 2d20kh1 ») : choisissez un nom, par exemple « veille »", x.Cle)
	}
	if j.sortes[x.Cle] != nil {
		echec(ou+".cle", "clé « %.40s » en double", x.Cle)
	}
	nom(ou+".nom", x.Nom)
	if x.Couleur != "" && !reCouleur.MatchString(x.Couleur) {
		echec(ou+".couleur", "couleur attendue sous la forme « #c9a227 »")
	}
	x.jeu = j
	sans := map[string]bool{}
	for k, f := range x.Faces {
		o := ou + ".faces." + strconv.Itoa(k)
		if f.Fois < 0 || f.Fois > FacesSorteMax || len(x.depliees)+max(1, f.Fois) > FacesSorteMax {
			echec(ou+".faces", "de 2 à %d faces, répétitions (« fois ») comprises", FacesSorteMax)
			return
		}
		if f.Valeur != nil && (*f.Valeur < -valeurMax || *f.Valeur > valeurMax) {
			echec(o+".valeur", "entre -%d et %d", valeurMax, valeurMax)
		}
		if len(f.Symboles) > symbolesFace {
			echec(o+".symboles", "%d symboles différents au plus par face", symbolesFace)
			return
		}
		v := 0
		if f.Valeur != nil {
			v = *f.Valeur
		}
		for s, n := range f.Symboles {
			y, ok := j.symboles[s]
			if !ok {
				echec(o+".symboles", "symbole « %.40s » inconnu ; ceux du pack : %s", s, cmp.Or(strings.Join(j.rangs, ", "), "aucun"))
				continue
			}
			if n < 1 || n > memeSymbole {
				echec(o+".symboles."+s, "de 1 à %d fois", memeSymbole)
			}
			if y.Vaut == nil {
				sans[s] = true
			} else {
				v += n * *y.Vaut
			}
		}
		for range max(1, f.Fois) {
			x.depliees, x.valeurs = append(x.depliees, f), append(x.valeurs, v)
		}
	}
	if len(x.depliees) < 2 {
		echec(ou+".faces", "de 2 à %d faces, répétitions (« fois ») comprises", FacesSorteMax)
		return
	}
	for _, s := range j.rangs {
		if sans[s] {
			x.sansVaut = append(x.sansVaut, j.symboles[s].Nom)
		}
	}
	for i, v := range x.valeurs {
		if x.meilleure == 0 || v > x.valeurs[x.meilleure-1] {
			x.meilleure = i + 1
		}
	}
	j.sortes[x.Cle] = x
	j.ordre = append(j.ordre, x)
}

func (j *Jeu) sorte(cle string) *Sorte {
	if j == nil {
		return nil
	}
	return j.sortes[cle]
}

// Sorte : le dé de cette clé (nil : inconnu).
func (j *Jeu) Sorte(cle string) *Sorte { return j.sorte(cle) }

// Cles : celles des dés, dans l'ordre du pack.
func (j *Jeu) Cles() (l []string) {
	if j != nil {
		for _, x := range j.ordre {
			l = append(l, x.Cle)
		}
	}
	return l
}

// Symboles : leurs clés, dans l'ordre du pack.
func (j *Jeu) Symboles() []string {
	if j == nil {
		return nil
	}
	return j.rangs
}

// Combien de faces a ce dé.
func (x *Sorte) Combien() int { return len(x.depliees) }

// Chiffre : toutes ses faces donnent un nombre.
func (x *Sorte) Chiffre() bool { return len(x.sansVaut) == 0 }

// SansValeur : les noms de ses symboles sans « vaut ».
func (x *Sorte) SansValeur() []string { return x.sansVaut }

// Face : ses symboles et ce qu'elle compte (ses symboles sans valeur n'y sont pas), pour un rang de 1 à
// Combien.
func (x *Sorte) Face(rang int) (symboles map[string]int, valeur int) {
	if rang < 1 || rang > len(x.depliees) {
		return nil, 0
	}
	return x.depliees[rang-1].Symboles, x.valeurs[rang-1]
}

func (x *Sorte) valeur(rang int) int {
	_, n := x.Face(rang)
	return n
}

// texte : une face en clair (« 3 Lueur Écho×2 ») ; « – » : elle est vide.
func (x *Sorte) texte(rang int) string {
	if rang < 1 || rang > len(x.depliees) {
		return "–"
	}
	f := x.depliees[rang-1]
	var l []string
	if f.Valeur != nil {
		l = append(l, strconv.Itoa(*f.Valeur))
	}
	for _, s := range x.jeu.rangs {
		if n := f.Symboles[s]; n == 1 {
			l = append(l, x.jeu.symboles[s].Nom)
		} else if n > 1 {
			l = append(l, x.jeu.symboles[s].Nom+"×"+strconv.Itoa(n))
		}
	}
	if len(l) == 0 {
		return "–"
	}
	return strings.Join(l, " ")
}

// Texte : une face en clair, pour un rang de 1 à Combien.
func (x *Sorte) Texte(rang int) string { return x.texte(rang) }

// Syntaxe vérifie la forme d'une formule sans connaître les dés du pack.
func Syntaxe(formule string) error {
	_, err := (&Jeu{libre: true}).Lancer(formule)
	return err
}
