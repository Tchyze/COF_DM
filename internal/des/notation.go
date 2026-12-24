package des

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// La notation des dés, lue ici et nulle part ailleurs : « 2d6+3 », « 2d20kh1 », « 2d6! » (chaque dé qui
// montre sa plus haute face se relance et s'ajoute), et les dés du pack système par leur clé
// (« 1d8+2dveille-1dbrume »). Majuscules, accents et espaces ne comptent pas.

// Bornes d'une formule, selon qui la lit ; 0 : aucune.
type Bornes struct {
	Longueur, Termes int
	DesTerme, Des    int // dés d'un groupe, et de toute la formule
	Faces            int
	Nombre, Chiffres int // la plus grande valeur fixe, et ses chiffres
}

// Table : un jet lancé à la table. Degats : ceux d'un coup.
var (
	Table  = Bornes{Longueur: LongueurMax, Termes: TermesMax, Des: DesMax, Faces: FacesMax, Chiffres: 6}
	Degats = Bornes{DesTerme: 40, Faces: 1_000_000, Nombre: 1_000_000}
)

// explosionsMax : relances d'un même dé qui explose.
const explosionsMax = 20

// Terme d'une formule : un nombre, ou un groupe de dés.
type Terme struct {
	Moins  bool
	Texte  string // tel qu'écrit, sans son signe
	Nombre bool
	N      int // la valeur du nombre, ou combien de dés
	Faces  int
	Sorte  *Sorte // un dé du pack ; nil : un dé ordinaire
	// Explose : la plus haute face se relance. Garde : combien de dés comptent (N : tous) ; Haut : les
	// plus hauts.
	Explose bool
	Garde   int
	Haut    bool
}

var (
	reTerme   = regexp.MustCompile(`[+-]?[^+-]+`)
	reGroupe  = regexp.MustCompile(`^(\d*)d(\d+)(!?)(?:k([hl]?)(\d*))?$`)
	reNomme   = regexp.MustCompile(`^(\d*)d([a-z][a-z0-9_]*)(!?)$`)
	reSuffixe = regexp.MustCompile(`^(.*[a-z0-9_])k([hl]?)(\d*)$`)
	// des écritures proches qui se lisent de deux façons, ou pas du tout
	reBangFin  = regexp.MustCompile(`^(\d*d\d+)(k[hl]?\d*)!$`)
	reSansD    = regexp.MustCompile(`^(\d*)([a-z][a-z0-9_]*)$`)
	reChiffres = regexp.MustCompile(`^\d+$`)
)

// ErrFormule : la formule ne se lit pas.
var ErrFormule = errors.New("formule illisible : par exemple 1d20+3, 2d6-1, 2d20kh1 (garder le meilleur), 2d20kl1 (le pire)")

// ErrDe : ce que la formule a de faux, dit précisément.
type ErrDe string

func (e ErrDe) Error() string { return string(e) }

func faux(format string, a ...any) error { return ErrDe(fmt.Sprintf(format, a...)) }

const avecAccents, sansAccents = "àâäáãåçéèêëíìîïñóòôöõúùûüýÿ", "aaaaaaceeeeiiiinooooouuuuyy"

var accents = func() *strings.Replacer {
	var l []string
	sans := []rune(sansAccents)
	for i, r := range []rune(avecAccents) {
		l = append(l, string(r), string(sans[i]))
	}
	return strings.NewReplacer(append(l, "œ", "oe", "æ", "ae")...)
}()

// Lire décompose une formule. L'erreur, en français, s'affiche telle quelle.
func (j *Jeu) Lire(formule string, b Bornes) ([]Terme, error) {
	s := strings.ToLower(strings.Join(strings.Fields(formule), ""))
	if s == "" || b.Longueur > 0 && len(s) > b.Longueur {
		return nil, ErrFormule
	}
	s = accents.Replace(s)
	textes := reTerme.FindAllString(s, -1)
	if strings.Join(textes, "") != s || b.Termes > 0 && len(textes) > b.Termes {
		return nil, ErrFormule
	}
	out, total := make([]Terme, 0, len(textes)), 0
	for _, x := range textes {
		t := Terme{Moins: x[0] == '-', Texte: strings.TrimLeft(x, "+-")}
		if err := j.terme(&t, b); err != nil {
			return nil, err
		}
		if !t.Nombre {
			if total += t.N; b.Des > 0 && total > b.Des {
				return nil, ErrFormule
			}
		}
		out = append(out, t)
	}
	return out, nil
}

func (j *Jeu) terme(t *Terme, b Bornes) (err error) {
	if reChiffres.MatchString(t.Texte) {
		t.Nombre = true
		if t.N, err = strconv.Atoi(t.Texte); err != nil || b.Nombre > 0 && t.N > b.Nombre || b.Chiffres > 0 && len(t.Texte) > b.Chiffres {
			return ErrFormule
		}
		return nil
	}
	combien, garde, quoi, combienGarde := "", false, "", ""
	if m := reGroupe.FindStringSubmatch(t.Texte); m != nil {
		combien, t.Explose = m[1], m[3] != ""
		if t.Faces, err = strconv.Atoi(m[2]); err != nil || t.Faces < 2 || t.Faces > b.Faces {
			return ErrFormule
		}
		garde, quoi, combienGarde = strings.Contains(t.Texte, "k"), m[4], m[5]
	} else if combien, garde, quoi, combienGarde, err = j.nomme(t); err != nil {
		return err
	}
	t.N = 1
	if combien != "" {
		if t.N, err = strconv.Atoi(combien); err != nil {
			return ErrFormule
		}
	}
	t.Garde, t.Haut = t.N, true
	if garde {
		t.Garde, t.Haut = 1, quoi != "l"
		if combienGarde != "" {
			if t.Garde, err = strconv.Atoi(combienGarde); err != nil {
				return ErrFormule
			}
		}
	}
	if t.N < 1 || b.DesTerme > 0 && t.N > b.DesTerme || b.Des > 0 && t.N > b.Des || t.Garde < 1 || t.Garde > t.N {
		return ErrFormule
	}
	return nil
}

// nomme : un dé du pack, par sa clé ; sinon, ce qu'il fallait écrire.
func (j *Jeu) nomme(t *Terme) (combien string, garde bool, quoi, combienGarde string, err error) {
	s := t.Texte
	if m := reBangFin.FindStringSubmatch(s); m != nil {
		return "", false, "", "", faux("« %s » se lit de deux façons : écrivez « %s!%s » (le dé explose, puis on garde)", s, m[1], m[2])
	}
	if m := reNomme.FindStringSubmatch(s); m != nil {
		combien = m[1]
		if x := j.sorte(m[2]); x != nil {
			t.Sorte = x
		} else if k := reSuffixe.FindStringSubmatch(m[2]); k != nil && j.sorte(k[1]) != nil {
			t.Sorte, garde, quoi, combienGarde = j.sorte(k[1]), true, k[2], k[3]
		}
		if t.Sorte != nil {
			if m[3] != "" {
				return "", false, "", "", faux("« ! » ne vaut que pour un dé ordinaire, comme « 2d6! » : « %s » n'explose pas", t.Sorte.Nom)
			}
			t.Faces = len(t.Sorte.depliees)
			return combien, garde, quoi, combienGarde, nil
		}
		if j != nil && j.libre { // seule la forme compte
			t.Sorte, t.Faces = &Sorte{Cle: m[2], Nom: m[2]}, 2
			return combien, false, "", "", nil
		}
		return "", false, "", "", j.inconnu(m[2])
	}
	if m := reSansD.FindStringSubmatch(s); m != nil && j.sorte(m[2]) != nil {
		n := m[1]
		if n == "" {
			n = "1"
		}
		return "", false, "", "", faux("« %s » : écrivez « %sd%s » (combien de dés, « d », puis lequel)", s, n, m[2])
	}
	return "", false, "", "", ErrFormule
}

func (j *Jeu) inconnu(cle string) error {
	if j == nil || len(j.sortes) == 0 {
		return faux("dé « %.40s » inconnu : le pack système de cet univers n'a pas de dé à lui, écrivez un nombre de faces, comme « 1d6 »", cle)
	}
	l := make([]string, 0, len(j.sortes))
	for _, x := range j.ordre {
		l = append(l, x.Cle)
	}
	return faux("dé « %.40s » inconnu ; ceux du pack système : %s (par exemple « 2d%s »)", cle, strings.Join(l, ", "), l[0])
}

// Verifier : la formule se lit, et tous ses dés donnent un nombre.
func (j *Jeu) Verifier(formule string, b Bornes) error {
	l, err := j.Lire(formule, b)
	if err != nil {
		return err
	}
	return nombres(l)
}

// nombres refuse un dé dont un symbole n'a pas de valeur, là où un nombre est attendu.
func nombres(l []Terme) error {
	for _, t := range l {
		if t.Sorte != nil && len(t.Sorte.sansVaut) > 0 {
			return faux("« %s » ne donne pas un nombre : son symbole « %s » n'a pas de valeur (« vaut ») dans le pack système", t.Sorte.Nom, t.Sorte.sansVaut[0])
		}
	}
	return nil
}

// ---------------------------------------------------------------- tirer

// Tire : un dé lancé. Naturel : ce qu'il montre (pour un dé du pack, le rang de la face).
type Tire struct {
	Naturel int
	Suite   []int // ses explosions
	Valeur  int
	Garde   bool
}

// tirer lance le groupe ; plein : chaque dé vaut son maximum, sans être lancé.
func (t Terme) tirer(de func(int) int, plein bool) []Tire {
	l, valeurs := make([]Tire, t.N), make([]int, t.N)
	for i := range l {
		x := &l[i]
		switch {
		case plein && t.Sorte != nil:
			x.Naturel = t.Sorte.meilleure
		case plein:
			x.Naturel = t.Faces
		default:
			x.Naturel = de(t.Faces)
		}
		if x.Valeur = x.Naturel; t.Sorte != nil {
			x.Valeur = t.Sorte.valeur(x.Naturel)
		}
		if t.Explose && !plein {
			for v := x.Naturel; v == t.Faces && len(x.Suite) < explosionsMax; {
				v = de(t.Faces)
				x.Suite = append(x.Suite, v)
				x.Valeur += v
			}
		}
		valeurs[i] = x.Valeur
	}
	for i, ok := range Garder(valeurs, t.Garde, t.Haut) {
		l[i].Garde = ok
	}
	return l
}

// ecrit : le groupe, proprement (« 2d20kh1 »).
func (t Terme) ecrit() string {
	s := strconv.Itoa(t.N) + "d"
	if t.Sorte != nil {
		s += t.Sorte.Cle
	} else {
		s += strconv.Itoa(t.Faces)
	}
	if t.Explose {
		s += "!"
	}
	if t.Garde < t.N {
		s += "k" + map[bool]string{true: "h", false: "l"}[t.Haut] + strconv.Itoa(t.Garde)
	}
	return s
}

// montre : ce que les dés ont donné (« [17,(4)] ») ; les dés écartés sont entre parenthèses.
func (t Terme) montre(l []Tire) string {
	parts := make([]string, len(l))
	for i, x := range l {
		if t.Sorte != nil {
			parts[i] = t.Sorte.texte(x.Naturel)
		} else {
			parts[i] = strconv.Itoa(x.Naturel)
			for _, v := range x.Suite {
				parts[i] += "+" + strconv.Itoa(v)
			}
		}
		if !x.Garde {
			parts[i] = "(" + parts[i] + ")"
		}
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func somme(l []Tire) (n int) {
	for _, x := range l {
		if x.Garde {
			n += x.Valeur
		}
	}
	return n
}

// Garder marque les « garde » dés les plus hauts (ou les plus bas) ; à égalité, les premiers lancés.
func Garder(valeurs []int, garde int, haut bool) []bool {
	idx := make([]int, len(valeurs))
	for i := range idx {
		idx[i] = i
	}
	slices.SortStableFunc(idx, func(a, b int) int {
		if haut {
			return valeurs[b] - valeurs[a]
		}
		return valeurs[a] - valeurs[b]
	})
	out := make([]bool, len(valeurs))
	for _, i := range idx[:garde] {
		out[i] = true
	}
	return out
}
