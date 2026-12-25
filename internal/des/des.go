// Package des lit et lance une formule de dés : « 1d20+3 », « 2d6-1 », « 2d20kh1+5 » (garder le meilleur
// de deux dés), « 3d6kl2 » (garder les deux plus faibles), « 2d6! » (la plus haute face se relance), et
// les dés que déclare un pack système (« 2dveille »). Un seul analyseur (notation.go) sert partout : à la
// table, aux dégâts, aux effets. Aucune règle du jeu n'y est écrite : le résultat donne le dé « naturel »
// quand un seul dé compte, et l'écran en tire ce qu'il veut (réussite critique, échec).
package des

import (
	"cmp"
	"errors"
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"
)

// Bornes d'une formule lancée à la table : assez pour tout jet, trop peu pour encombrer.
const (
	LongueurMax = 60
	TermesMax   = 12
	DesMax      = 100
	FacesMax    = 1000
)

// De lance un dé à « faces » faces. Remplaçable dans les tests.
var De = func(faces int) int { return rand.IntN(faces) + 1 }

// Resultat : un jet.
type Resultat struct {
	Formule string `json:"formule"` // la formule, écrite proprement
	Total   int    `json:"total"`
	Detail  string `json:"detail"`          // « 2d20kh1[17,(4)] + 3 » : les dés écartés entre parenthèses
	Nat     int    `json:"nat,omitempty"`   // le dé qui compte, quand le premier groupe n'en garde qu'un
	Faces   int    `json:"faces,omitempty"` // … et son nombre de faces
	// Des : les dés du pack, un par un ; Symboles : combien de chacun, dés soustraits et écartés
	// déduits ; SansTotal : l'un d'eux ne donne pas de nombre, Total ne veut rien dire.
	Des       []DeSorti      `json:"des,omitempty"`
	Symboles  map[string]int `json:"symboles,omitempty"`
	SansTotal bool           `json:"sans_total,omitempty"`
}

// DeSorti : un dé du pack et la face qu'il montre (son rang, de 1 à son nombre de faces).
type DeSorti struct {
	De    string `json:"de"`
	Face  int    `json:"face"`
	Garde bool   `json:"garde"`
	Moins bool   `json:"moins,omitempty"`
}

// Lancer : une formule de dés ordinaires.
func Lancer(formule string) (Resultat, error) { return (*Jeu)(nil).Lancer(formule) }

// Lancer lit la formule et lance ses dés, à la table.
func (j *Jeu) Lancer(formule string) (Resultat, error) { return j.lancer(formule, De) }

func (j *Jeu) lancer(formule string, de func(int) int) (Resultat, error) {
	l, err := j.Lire(formule, Table)
	if err != nil {
		return Resultat{}, err
	}
	var r Resultat
	var propre, detail []string
	premier := true
	for i, t := range l {
		signe, sep := 1, "+ "
		if t.Moins {
			signe, sep = -1, "− "
		} else if i == 0 {
			sep = ""
		}
		if t.Nombre {
			r.Total += signe * t.N
			propre, detail = append(propre, sep+t.Texte), append(detail, sep+t.Texte)
			continue
		}
		if t.Sorte != nil && !t.Sorte.Chiffre() {
			if t.Garde < t.N {
				return Resultat{}, faux("« %s » n'a pas de valeur à comparer : on ne peut pas en garder les plus hauts ou les plus bas", t.Sorte.Nom)
			}
			r.SansTotal = true
		}
		tires := t.tirer(de, false)
		r.Total += signe * somme(tires)
		if t.Sorte != nil {
			r.noter(t, tires, signe)
		} else if premier && t.Garde == 1 && signe > 0 {
			for _, x := range tires {
				if x.Garde {
					r.Nat, r.Faces = x.Naturel, t.Faces
				}
			}
		}
		premier = false
		propre, detail = append(propre, sep+t.ecrit()), append(detail, sep+t.ecrit()+t.montre(tires))
	}
	if premier {
		return Resultat{}, errors.New("la formule ne lance aucun dé")
	}
	r.Formule = strings.ReplaceAll(strings.Join(propre, " "), "−", "-")
	r.Detail = strings.Join(detail, " ")
	return r, nil
}

func (r *Resultat) noter(t Terme, l []Tire, signe int) {
	for _, x := range l {
		r.Des = append(r.Des, DeSorti{De: t.Sorte.Cle, Face: x.Naturel, Garde: x.Garde, Moins: t.Moins})
		if !x.Garde {
			continue
		}
		symboles, _ := t.Sorte.Face(x.Naturel)
		for k, n := range symboles {
			if r.Symboles == nil {
				r.Symboles = map[string]int{}
			}
			r.Symboles[k] += signe * n
		}
	}
}

// Nombre : Lancer, là où il faut un nombre ; un dé qui n'en donne pas est refusé.
func (j *Jeu) Nombre(formule string) (Resultat, error) { return j.NombreDe(formule, De) }

// NombreDe : Nombre, les faces tirées par de.
func (j *Jeu) NombreDe(formule string, de func(int) int) (Resultat, error) {
	if err := j.Verifier(formule, Table); err != nil {
		return Resultat{}, err
	}
	return j.lancer(formule, de)
}

// LancerDegats : les dégâts d'un coup, les faces tirées par de. facteur (1 ou moins : rien) multiplie le
// total, les seuls dés (« des » : les nombres ne comptent qu'une fois), ou les dés pris à leur maximum,
// sans être lancés (« max »). encore : les dés relancés après cela, jamais multipliés. Jamais moins de 0.
func (j *Jeu) LancerDegats(formule string, facteur int, sur string, encore Encore, de func(int) int) (total int, detail string, err error) {
	l, err := j.Lire(formule, Degats)
	if err == nil {
		err = nombres(l)
	}
	if err != nil {
		return 0, "", err
	}
	fixe := 0
	var parts []string
	for _, t := range l {
		signe, sep := 1, "+ "
		if t.Moins {
			signe, sep = -1, "− "
		}
		if t.Nombre {
			fixe += signe * t.N
			parts = append(parts, sep+t.Texte)
			continue
		}
		if !t.Moins && len(parts) == 0 {
			sep = ""
		}
		tires := t.tirer(de, sur == "max")
		total += signe * somme(tires)
		parts = append(parts, sep+t.ecrit()+t.montre(tires))
	}
	detail = strings.Join(parts, " ")
	switch {
	case facteur <= 1:
		total += fixe
	case sur == "total" || sur == "":
		detail = "(" + detail + ") × " + strconv.Itoa(facteur)
		total = (total + fixe) * facteur
	default:
		detail += ", dés × " + strconv.Itoa(facteur)
		total = total*facteur + fixe
	}
	for range encore.Fois {
		for _, t := range l {
			signe, sep := 1, " + "
			if t.Moins {
				signe, sep = -1, " − "
			}
			if !t.Nombre {
				tires := t.tirer(de, false)
				total += signe * somme(tires)
				detail += sep + t.ecrit() + t.montre(tires)
			} else if encore.Bonus {
				total += signe * t.N
				detail += sep + t.Texte
			}
		}
	}
	if encore.Fois > 0 {
		detail += fmt.Sprintf(" (dés relancés × %d)", encore.Fois)
	}
	return max(0, total), detail, nil
}

// Encore : après le facteur, les dés d'un coup se relancent, tant de fois ; Bonus : ses nombres fixes comptent à chaque fois.
type Encore struct {
	Fois  int
	Bonus bool
}

// ALancer : ce que la table doit lancer, en un seul total (« 1d8+3 » relancé une fois : « 2d8+3 »). Des dés
// multipliés ou au maximum se comptent à part de ceux qui se relancent.
func (j *Jeu) ALancer(formule string, facteur int, sur string, encore Encore) string {
	l, err := j.Lire(formule, Degats)
	if err != nil || encore.Fois < 1 {
		return formule
	}
	fois, fixe, debut := encore.Fois, 0, ""
	switch {
	case sur == "max" && facteur > 1:
		debut = fmt.Sprintf("%s (dés au maximum, × %d)", formule, facteur)
	case sur == "max":
		debut = formule + " (dés au maximum)"
	case facteur > 1:
		debut = fmt.Sprintf("%s (dés × %d)", formule, facteur)
	default: // rien à compter à part : tout se lance ensemble
		fois++
	}
	s := ""
	ajouter := func(moins bool, texte string) {
		if moins {
			s += "-" + texte
		} else if s != "" {
			s += "+" + texte
		} else {
			s = texte
		}
	}
	for _, t := range l {
		switch {
		case t.Nombre:
			n := t.N
			if encore.Bonus {
				n *= fois
			} else if debut != "" {
				n = 0
			}
			if t.Moins {
				n = -n
			}
			fixe += n
		case t.Garde < t.N: // chaque fois garde les siens
			for range fois {
				ajouter(t.Moins, t.ecrit())
			}
		default:
			t.N *= fois
			t.Garde = t.N
			ajouter(t.Moins, t.ecrit())
		}
	}
	if fixe != 0 {
		ajouter(fixe < 0, strconv.Itoa(max(fixe, -fixe)))
	}
	if debut != "" && s != "" {
		return debut + ", plus " + s
	}
	return cmp.Or(debut, s, "0")
}
