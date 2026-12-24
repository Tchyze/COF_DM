package combat

import (
	"math/rand/v2"
	"regexp"
	"strconv"
	"strings"

	"github.com/Tchyze/cof_dm/internal/formules"
)

var (
	reToken = regexp.MustCompile(`[+-]?[^+-]+`)
	reDe    = regexp.MustCompile(`^(\d*)d(\d+)$`)
	reNum   = regexp.MustCompile(`^\d+$`)
)

// De lance un dé à `faces` faces. Remplaçable dans les tests.
var De = func(faces int) int { return rand.IntN(faces) + 1 }

type Jet struct {
	Total  int
	Detail string
}

// Lancer évalue une formule comme « 2d6+3 » ou « 1d8+1d6-1 », et multiplie le total (dégâts d'un
// critique ; 1 ou moins : rien). ok=false si elle est illisible.
func Lancer(expr string, mult int) (Jet, bool) { return lancerDm(expr, mult, "total") }

// lancerDm : les dégâts d'un coup, multipliés comme le dit le verdict : sur le total, sur les seuls dés
// (les bonus fixes ne comptent qu'une fois), ou « max » : chaque dé vaut son maximum, puis le facteur
// multiplie les dés.
func lancerDm(expr string, mult int, sur string) (Jet, bool) {
	return lancerDmAvec(expr, mult, sur, De)
}

// lancerDmAvec : lancerDm, les faces tirées par de (une zone relit les mêmes).
func lancerDmAvec(expr string, mult int, sur string, de func(int) int) (Jet, bool) {
	s := strings.ToLower(strings.Join(strings.Fields(expr), ""))
	if s == "" {
		return Jet{}, false
	}
	toks := reToken.FindAllString(s, -1)
	if strings.Join(toks, "") != s {
		return Jet{}, false
	}
	total, fixe := 0, 0
	var parts []string
	for _, t := range toks {
		sg := 1
		if t[0] == '-' {
			sg = -1
		}
		corps := strings.TrimLeft(t, "+-")
		if m := reDe.FindStringSubmatch(corps); m != nil {
			n := 1
			if m[1] != "" {
				n, _ = strconv.Atoi(m[1])
			}
			f, _ := strconv.Atoi(m[2])
			if n < 1 || n > 40 || f < 2 || f > formules.ResultatMax {
				return Jet{}, false
			}
			rs := make([]string, n)
			somme := 0
			for i := range n {
				r := f
				if sur != "max" {
					r = de(f)
				}
				somme += r
				rs[i] = strconv.Itoa(r)
			}
			total += sg * somme
			prefixe := ""
			if sg < 0 {
				prefixe = "− "
			} else if len(parts) > 0 {
				prefixe = "+ "
			}
			parts = append(parts, prefixe+strconv.Itoa(n)+"d"+strconv.Itoa(f)+"["+strings.Join(rs, ",")+"]")
		} else if reNum.MatchString(corps) {
			v, err := strconv.Atoi(corps)
			if err != nil || v > formules.ResultatMax {
				return Jet{}, false
			}
			fixe += sg * v
			if sg < 0 {
				parts = append(parts, "− "+corps)
			} else {
				parts = append(parts, "+ "+corps)
			}
		} else {
			return Jet{}, false
		}
	}
	detail := strings.Join(parts, " ")
	switch {
	case mult <= 1:
		total += fixe
	case sur == "total" || sur == "":
		detail = "(" + detail + ") × " + strconv.Itoa(mult)
		total = (total + fixe) * mult
	default:
		detail += ", dés × " + strconv.Itoa(mult)
		total = total*mult + fixe
	}
	return Jet{Total: max(0, total), Detail: detail}, true
}
