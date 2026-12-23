package pack

import (
	"strings"
	"unicode"
)

// Les caractères qu'on ne voit pas : ils cachent un texte dans un autre, ou en renversent l'ordre à
// l'affichage. Les emojis en portent de légitimes (liant, drapeaux) : admis à leur place seulement.

const (
	liant        = '\u200d' // lie deux emojis en un
	variante     = '\ufe0f' // montre le caractère d'avant en emoji
	drapeau      = '\U0001f3f4'
	finDrapeau   = '\U000e007f'
	premierSigne = '\U000e0020' // signes d'un drapeau régional, après drapeau
)

// blancs : visibles pour Unicode (lettres, signes), mais dessinés comme du vide.
const blancs = "\u115f\u1160\u3164\uffa0\u2800\u034f\u17b4\u17b5"

// invisible rend le premier caractère invisible de s qui n'est pas à sa place dans un emoji.
func invisible(s string) (rune, bool) {
	l := []rune(s)
	for i := range l {
		if !permis(l, i) {
			return l[i], true
		}
	}
	return 0, false
}

func sansInvisibles(s string) string {
	l := []rune(s)
	var b strings.Builder
	for i, r := range l {
		if permis(l, i) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func permis(l []rune, i int) bool {
	r := l[i]
	switch {
	case r == '\n' || r == '\r' || r == '\t':
		return true
	case r == liant:
		return i > 0 && i+1 < len(l) && emoji(l[i-1]) && emoji(l[i+1])
	case r >= premierSigne && r <= finDrapeau:
		k := i
		for k > 0 && l[k] >= premierSigne && l[k] <= finDrapeau {
			k--
		}
		return l[k] == drapeau && i-k <= 7
	}
	if r >= 0xe0100 && r <= 0xe01ef { // variantes d'idéogrammes : sans effet visible ailleurs
		return false
	}
	return !unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp, unicode.Co) && !strings.ContainsRune(blancs, r)
}

// emoji : un caractère que le liant peut joindre (symbole, teinte de peau, ou la variante qui le suit).
func emoji(r rune) bool {
	return r == variante || unicode.In(r, unicode.So, unicode.Sk) && r > 0xff
}
