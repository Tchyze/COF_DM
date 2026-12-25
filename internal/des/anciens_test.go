package des

import (
	"errors"
	"math/rand/v2"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// Les deux analyseurs d'avant la 1.8.0, gardés tels quels : celui de notation.go doit donner exactement
// les mêmes résultats (dés lancés, totaux, détails, refus) sur tout ce qu'ils lisaient.

var (
	ancienTerme = regexp.MustCompile(`[+-]?[^+-]+`)
	ancienDes   = regexp.MustCompile(`^(\d*)d(\d+)(?:k([hl]?)(\d*))?$`)
	ancienNb    = regexp.MustCompile(`^\d{1,6}$`)
)

// Lancer lit la formule et lance ses dés.
func ancienLancer(formule string) (Resultat, error) {
	s := strings.ToLower(strings.Join(strings.Fields(formule), ""))
	if s == "" || len(s) > 60 {
		return Resultat{}, ErrFormule
	}
	termes := ancienTerme.FindAllString(s, -1)
	if strings.Join(termes, "") != s || len(termes) > 12 {
		return Resultat{}, ErrFormule
	}
	var r Resultat
	var propre, detail []string
	nbDes, premier := 0, true
	for _, t := range termes {
		signe, sg := 1, "+"
		if t[0] == '-' {
			signe, sg = -1, "−"
		}
		corps := strings.TrimLeft(t, "+-")
		if corps == "" || len(t)-len(corps) > 1 {
			return Resultat{}, ErrFormule
		}
		sep := sg + " "
		if len(propre) == 0 && signe > 0 {
			sep = ""
		}
		if m := ancienDes.FindStringSubmatch(corps); m != nil {
			n := 1
			if m[1] != "" {
				n, _ = strconv.Atoi(m[1])
			}
			f, _ := strconv.Atoi(m[2])
			garde, haut := n, true
			if strings.Contains(corps, "k") {
				haut = m[3] != "l"
				garde = 1
				if m[4] != "" {
					garde, _ = strconv.Atoi(m[4])
				}
			}
			nbDes += n
			if n < 1 || f < 2 || f > 1000 || nbDes > 100 || garde < 1 || garde > n {
				return Resultat{}, ErrFormule
			}
			valeurs := make([]int, n)
			for i := range valeurs {
				valeurs[i] = De(f)
			}
			gardes := ancienGarder(valeurs, garde, haut)
			somme := 0
			parts := make([]string, n)
			for i, v := range valeurs {
				parts[i] = strconv.Itoa(v)
				if gardes[i] {
					somme += v
				} else {
					parts[i] = "(" + parts[i] + ")"
				}
			}
			r.Total += signe * somme
			ecrit := strconv.Itoa(n) + "d" + strconv.Itoa(f)
			if garde < n {
				ecrit += "k" + map[bool]string{true: "h", false: "l"}[haut] + strconv.Itoa(garde)
			}
			if premier && garde == 1 && signe > 0 {
				for i, v := range valeurs {
					if gardes[i] {
						r.Nat, r.Faces = v, f
					}
				}
			}
			premier = false
			propre = append(propre, sep+ecrit)
			detail = append(detail, sep+ecrit+"["+strings.Join(parts, ",")+"]")
		} else if ancienNb.MatchString(corps) {
			v, _ := strconv.Atoi(corps)
			r.Total += signe * v
			propre = append(propre, sep+corps)
			detail = append(detail, sep+corps)
		} else {
			return Resultat{}, ErrFormule
		}
	}
	if nbDes == 0 {
		return Resultat{}, errors.New("la formule ne lance aucun dé")
	}
	r.Formule = strings.ReplaceAll(strings.Join(propre, " "), "−", "-")
	r.Detail = strings.Join(detail, " ")
	return r, nil
}

// Garder marque les « garde » dés les plus hauts (ou les plus bas) ; à égalité, les premiers lancés.
func ancienGarder(valeurs []int, garde int, haut bool) []bool {
	idx := make([]int, len(valeurs))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool {
		if haut {
			return valeurs[idx[a]] > valeurs[idx[b]]
		}
		return valeurs[idx[a]] < valeurs[idx[b]]
	})
	out := make([]bool, len(valeurs))
	for _, i := range idx[:garde] {
		out[i] = true
	}
	return out
}

var (
	ancienTokenDm = regexp.MustCompile(`[+-]?[^+-]+`)
	ancienDeDm    = regexp.MustCompile(`^(\d*)d(\d+)$`)
	ancienNumDm   = regexp.MustCompile(`^\d+$`)
)

type ancienJet struct {
	Total  int
	Detail string
}

// ancienDegats : celui des dégâts (internal/combat).
func ancienDegats(expr string, mult int, sur string, de func(int) int) (ancienJet, bool) {
	s := strings.ToLower(strings.Join(strings.Fields(expr), ""))
	if s == "" {
		return ancienJet{}, false
	}
	toks := ancienTokenDm.FindAllString(s, -1)
	if strings.Join(toks, "") != s {
		return ancienJet{}, false
	}
	total, fixe := 0, 0
	var parts []string
	for _, t := range toks {
		sg := 1
		if t[0] == '-' {
			sg = -1
		}
		corps := strings.TrimLeft(t, "+-")
		if m := ancienDeDm.FindStringSubmatch(corps); m != nil {
			n := 1
			if m[1] != "" {
				n, _ = strconv.Atoi(m[1])
			}
			f, _ := strconv.Atoi(m[2])
			if n < 1 || n > 40 || f < 2 || f > 1_000_000 {
				return ancienJet{}, false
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
		} else if ancienNumDm.MatchString(corps) {
			v, err := strconv.Atoi(corps)
			if err != nil || v > 1_000_000 {
				return ancienJet{}, false
			}
			fixe += sg * v
			if sg < 0 {
				parts = append(parts, "− "+corps)
			} else {
				parts = append(parts, "+ "+corps)
			}
		} else {
			return ancienJet{}, false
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
	return ancienJet{Total: max(0, total), Detail: detail}, true
}

// tirage : un hasard qui se rejoue, et la liste des dés demandés.
func tirage(graine uint64) (func(int) int, *[]int) {
	r, l := rand.New(rand.NewPCG(graine, 7)), &[]int{}
	return func(f int) int { *l = append(*l, f); return r.IntN(f) + 1 }, l
}

// formulesHasard : des formules bonnes et fausses, faites des morceaux que les anciens connaissaient.
func formulesHasard(r *rand.Rand) string {
	bons := []string{"d6", "1d20", "2d6", "3D8", "2d20kh1", "2d20KL1", "4d6k3", "4d6kh", "10d10kl9", "3", "12", "0", "007", "1d1000", "1d1001", "40d4", "41d4", "100d2", "2d1000000"}
	faux := []string{"", "d", "1d1", "0d6", "2d6kh0", "2d6kh3", "999999", "1000000", "1000001", "12345678901234567890", "1d99999999999999999999", "x", "2x6", "1.5", "2d", "d6kh2", "2d6k-1", "é"}
	signes := []string{"+", "-", " + ", " - ", "+", "-", "++", "+-", "--", "", "*"}
	var b strings.Builder
	if r.IntN(4) == 0 {
		b.WriteString(signes[r.IntN(len(signes))])
	}
	for i := range 1 + r.IntN(4) + 11*(r.IntN(20)/19) {
		if i > 0 {
			b.WriteString(signes[r.IntN(6+r.IntN(len(signes)-5))])
		}
		if r.IntN(12) == 0 {
			b.WriteString(faux[r.IntN(len(faux))])
		} else {
			b.WriteString(bons[r.IntN(len(bons))])
		}
	}
	return b.String()
}

func TestMemesResultatsQueLesAnciens(t *testing.T) {
	garde := De
	defer func() { De = garde }()
	r := rand.New(rand.NewPCG(1, 2))
	formules := []string{"", " ", "+", "-", "5", "+5", "-5", "1d6", "+1d6", "-1d6+3", "3-1d4", "1d6++3", "1d6+-3", "+2+1d6", strings.Repeat("1+", 29) + "d6", strings.Repeat("1+", 11) + "d6", strings.Repeat("1+", 12) + "d6"}
	for range 15000 {
		formules = append(formules, formulesHasard(r))
	}
	lus, refuses := 0, 0
	demesure := regexp.MustCompile(`\d{10,}[dD]`)
	for i, f := range formules {
		if demesure.MatchString(f) { // l'ancien plantait : TestDesDemesures
			continue
		}
		var a, b *[]int
		De, a = tirage(uint64(i))
		vieux, e1 := ancienLancer(f)
		De, b = tirage(uint64(i))
		neuf, e2 := Lancer(f)
		if (e1 == nil) != (e2 == nil) || e1 != nil && !errors.As(e2, new(ErrDe)) && e1.Error() != e2.Error() {
			t.Fatalf("%q : %v, attendu %v", f, e2, e1)
		}
		if e1 == nil && (!reflect.DeepEqual(vieux, neuf) || !reflect.DeepEqual(*a, *b)) {
			t.Fatalf("%q : %+v %v, attendu %+v %v", f, neuf, *b, vieux, *a)
		}
		for _, sur := range []string{"total", "", "des", "max"} {
			for _, facteur := range []int{0, 1, 2, 3} {
				de1, a := tirage(uint64(i))
				vieux, ok := ancienDegats(f, facteur, sur, de1)
				de2, b := tirage(uint64(i))
				total, detail, err := (*Jeu)(nil).LancerDegats(f, facteur, sur, Encore{}, de2)
				if !ok && strings.ContainsAny(f, "kK") { // garder des dés : nouveau dans les dégâts
					continue
				}
				if ok != (err == nil) {
					t.Fatalf("%q : %v, attendu ok=%v", f, err, ok)
				}
				if ok && (vieux.Total != total || vieux.Detail != detail || !reflect.DeepEqual(*a, *b)) {
					t.Fatalf("%q × %d (%s) : %d %s, attendu %+v", f, facteur, sur, total, detail, vieux)
				}
				if ok {
					lus++
				} else {
					refuses++
				}
			}
		}
	}
	if lus < 30000 || refuses < 20000 {
		t.Fatalf("comparaison trop maigre : %d lues, %d refusées", lus, refuses)
	}
}

// L'ancien plantait sur un nombre de dés démesuré après un premier groupe ; il est refusé.
func TestDesDemesures(t *testing.T) {
	for _, f := range []string{"1d6+99999999999999999999d6", "99999999999999999999d6", "1d6+1d99999999999999999999"} {
		if _, err := Lancer(f); err != ErrFormule {
			t.Fatalf("%q : %v", f, err)
		}
		if _, _, err := (*Jeu)(nil).LancerDegats(f, 1, "", Encore{}, De); err != ErrFormule {
			t.Fatalf("%q (dégâts) : %v", f, err)
		}
	}
}
