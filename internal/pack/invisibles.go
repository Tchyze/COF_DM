package pack

import (
	"strings"
	"unicode"
)

// Les caractères qu'on ne voit pas : ils cachent un texte dans un autre, ou en renversent l'ordre à
// l'affichage. Les emojis en portent de légitimes (liant, drapeaux) : admis à leur place seulement.

const (
	liant        = '\u200d' // lie deux emojis en un
	enTexte      = '\ufe0e' // montre l'emoji d'avant en noir et blanc
	enEmoji      = '\ufe0f' // … ou en couleurs
	drapeau      = '\U0001f3f4'
	premierSigne = '\U000e0020' // signes d'un drapeau régional : sept au plus, après drapeau
	finDrapeau   = '\U000e007f'
	signesMax    = 7
)

// trier rend s sans ses caractères invisibles, et le premier retiré. Chacun est jugé sur ce qui a été
// gardé avant lui : en retirer un ne rend pas le suivant légitime.
func trier(s string) (propre string, premier rune, vu bool) {
	l := []rune(s)
	garde := make([]rune, 0, len(l))
	signes := -1 // signes de drapeau gardés depuis drapeau ; -1 : pas dans un drapeau
	for i, r := range l {
		var avant, apres rune
		if len(garde) > 0 {
			avant = garde[len(garde)-1]
		}
		if i+1 < len(l) {
			apres = l[i+1]
		}
		ok := true
		switch {
		case r == '\n' || r == '\r' || r == '\t':
		case r == liant:
			ok = (symbole(avant) || avant == enEmoji || unicode.Is(unicode.Sk, avant) && avant > 0xffff) && symbole(apres)
		case r == enTexte || r == enEmoji:
			ok = symbole(avant) || avant != 0 && strings.ContainsRune("0123456789#*\u203c\u2049\u2139\u3030", avant)
		case r >= premierSigne && r <= finDrapeau:
			if ok = signes >= 0 && signes < signesMax; ok {
				signes++
			}
		default:
			ok = !unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp, unicode.Co,
				unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector) && r != '\u2800' // braille vide
		}
		if !ok {
			if !vu {
				premier, vu = r, true
			}
			continue
		}
		if r == drapeau {
			signes = 0
		} else if r < premierSigne || r > finDrapeau {
			signes = -1
		}
		garde = append(garde, r)
	}
	if !vu {
		return s, 0, false
	}
	return string(garde), premier, true
}

// symbole : un caractère qui peut être un emoji.
func symbole(r rune) bool { return r > 0x7f && unicode.In(r, unicode.So, unicode.Sm) }
