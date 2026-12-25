package pack

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Tchyze/cof_dm/internal/des"
	"github.com/Tchyze/cof_dm/internal/formules"
)

// Le relevé des erreurs d'un pack : toutes d'un coup à l'import (Examiner), la première seulement
// ailleurs. Une erreur qui découle d'une autre est tue : la corriger suffirait à la faire disparaître.

const (
	// ErreursMax : erreurs différentes rendues d'un coup.
	ErreursMax  = 200
	brutesMax   = 4000 // erreurs relevées, celles qui se répètent comprises
	aussiMax    = 20   // autres endroits cités pour une même erreur
	recuMax     = 200
	attendusMax = 40 // noms cités dans « attendu »
)

type releve struct {
	max     int
	liste   []*Erreur
	brutes  int
	vus     map[string]bool    // endroits déjà en faute
	retires map[string]bool    // endroits dont la valeur, illisible, n'est plus dans le pack lu
	groupes map[string]*Erreur // une même faute à plusieurs endroits
	plein   bool               // assez d'erreurs : la suite ne sert plus
	brut    any                // ce qui a été lu, pour citer ce qui est en faute
	situer  func(chemin string) (fichier, ici string)
}

func nouveauReleve(max int) *releve {
	return &releve{max: max, vus: map[string]bool{}, retires: map[string]bool{}, groupes: map[string]*Erreur{}}
}

func (r *releve) premiere() error {
	if len(r.liste) == 0 {
		return nil
	}
	return r.liste[0]
}

// deja : l'endroit est en faute, ou n'a pas pu être lu.
func (r *releve) deja(chemin string) bool { return r.vus[chemin] || r.retire(chemin) }

// retire : la valeur de cet endroit, ou de ce qui le contient, n'a pas pu être lue.
func (r *releve) retire(chemin string) bool {
	if len(r.retires) == 0 {
		return false
	}
	for {
		if r.retires[chemin] {
			return true
		}
		i := strings.LastIndexByte(chemin, '.')
		if i < 0 {
			return false
		}
		chemin = chemin[:i]
	}
}

// sous : quelque chose est déjà en faute sous cet endroit.
func (r *releve) sous(chemin string) bool {
	for _, m := range []map[string]bool{r.vus, r.retires} {
		for k := range m {
			if strings.HasPrefix(k, chemin+".") {
				return true
			}
		}
	}
	return false
}

// noter ajoute une erreur, une par endroit (encore : même si l'endroit est déjà en faute).
func (r *releve) noter(e *Erreur, encore bool) {
	if r.plein || r.retire(e.Chemin) || !encore && r.vus[e.Chemin] {
		return
	}
	r.vus[e.Chemin] = true
	if e.Recu == "" {
		if v, ok := valeurA(r.brut, e.Chemin); ok {
			e.Recu = enClair(v)
		}
	}
	if e.Fichier == "" && r.situer != nil {
		e.Fichier, e.Chemin = r.situer(e.Chemin)
	}
	r.brutes++
	cle := strings.Join([]string{e.Fichier, sansRangs(e.Chemin), e.Msg, e.Recu, e.Attendu}, "\x00")
	if g := r.groupes[cle]; g != nil {
		if len(g.Aussi) < aussiMax {
			g.Aussi = append(g.Aussi, e.Chemin)
		}
	} else {
		r.groupes[cle] = e
		r.liste = append(r.liste, e)
	}
	r.plein = len(r.liste) >= r.max || r.brutes >= brutesMax
}

// sansRangs : le chemin, ses numéros de ligne effacés.
func sansRangs(chemin string) string {
	l := strings.Split(chemin, ".")
	for i, x := range l {
		if _, err := strconv.Atoi(x); err == nil {
			l[i] = "#"
		}
	}
	return strings.Join(l, ".")
}

// valeurA : ce que l'arbre lu a à cet endroit.
func valeurA(v any, chemin string) (any, bool) {
	if chemin == "" {
		return nil, false
	}
	for x := range strings.SplitSeq(chemin, ".") {
		switch y := v.(type) {
		case map[string]any:
			z, ok := y[x]
			if !ok {
				return nil, false
			}
			v = z
		case []any:
			i, err := strconv.Atoi(x)
			if err != nil || i < 0 || i >= len(y) {
				return nil, false
			}
			v = y[i]
		default:
			return nil, false
		}
	}
	return v, true
}

// enClair : une valeur lue, en peu de mots.
func enClair(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case string:
		return couper(x, recuMax)
	case json.Number:
		return couper(string(x), recuMax)
	case bool:
		return strconv.FormatBool(x)
	case []any:
		return fmt.Sprintf("une liste de %d", len(x))
	case map[string]any:
		return couper("un objet : "+citer(slices.Sorted(maps.Keys(x))), recuMax)
	}
	return ""
}

func couper(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max]) + "…"
}

// citer : des noms à la suite, les premiers seulement s'il y en a trop.
func citer(l []string) string {
	l = slices.DeleteFunc(slices.Clone(l), func(s string) bool { return s == "" })
	if len(l) > attendusMax {
		return strings.Join(l[:attendusMax], ", ") + fmt.Sprintf("… (%d en tout)", len(l))
	}
	return strings.Join(l, ", ")
}

// refuser note une faute de forme ; la valeur ne se lit pas, ce qui en dépend se tait.
func (r *releve) refuser(chemin string, v any, attendu, format string, args ...any) {
	r.noter(&Erreur{Chemin: chemin, Msg: fmt.Sprintf(format, args...), Attendu: attendu, Recu: enClair(v)}, false)
	r.retires[chemin] = true
}

// ------------------------------------------------------------ ce que la validation relève

// trou marque, dans la table d'une section, qu'il lui manque des clés : une référence inconnue peut alors
// n'être que la suite d'une autre erreur.
const trou = "\x00"

func (v *validation) signaler(e *Erreur, encore bool) {
	switch {
	case v.err != nil:
	case v.releve == nil:
		v.err = e
	default:
		if v.releve.noter(e, encore); v.releve.plein {
			v.err = e // la suite ne coûte alors presque rien
		}
	}
}

func (v *validation) echec(chemin, format string, args ...any) {
	v.attendre(chemin, "", format, args...)
}

// attendre : echec, avec ce qui est attendu à cet endroit.
func (v *validation) attendre(chemin, attendu, format string, args ...any) {
	if v.err == nil {
		v.signaler(&Erreur{Chemin: chemin, Msg: fmt.Sprintf(format, args...), Attendu: attendu}, false)
	}
}

// decoule : cet endroit est déjà en faute ; ce qui s'y compile n'apprendrait rien.
func (v *validation) decoule(chemin string) bool { return v.releve != nil && v.releve.deja(chemin) }

// trouee : dans la section chemin, une entrée ou sa clé n'a pas pu être lue.
func (v *validation) trouee(chemin string, n int) bool {
	if v.releve == nil {
		return false
	}
	if v.releve.retire(chemin) {
		return true
	}
	if len(v.releve.retires) == 0 {
		return false
	}
	for i := range n {
		ou := joindre(chemin, i)
		if v.releve.retires[ou] || v.releve.retires[ou+".cle"] || v.releve.retires[ou+".genre"] || v.releve.retires[ou+".mod"] {
			return true
		}
	}
	return false
}

func aTrou(table map[string]int) bool { _, ok := table[trou]; return ok }

// inconnu : la section n'a pas cette clé, et aucune de ses entrées n'est illisible.
func (v *validation) inconnu(table map[string]int, cle string) bool {
	_, ok := table[cle]
	return !ok && !aTrou(table)
}

// clesDe : les clés d'une section, dans l'ordre du pack.
func clesDe(table map[string]int) string {
	l := slices.DeleteFunc(slices.Collect(maps.Keys(table)), func(k string) bool { return k == trou || k == "" })
	slices.SortFunc(l, func(a, b string) int { return table[a] - table[b] })
	if len(l) == 0 {
		return "aucune n'est déclarée dans ce pack : déclarez-la, ou retirez ce renvoi"
	}
	return "l'une de : " + citer(l)
}

// nomsPermis : ce qu'une formule peut lire à la place d'un nom inconnu : même fin d'abord, puis même début.
func nomsPermis(nom string, portee formules.Portee) string {
	debut, fin := "", nom
	if i := strings.LastIndexByte(nom, '.'); i >= 0 {
		debut, fin = nom[:i+1], nom[i+1:]
	}
	var proches, voisins, simples []string
	debuts := map[string]bool{}
	for _, k := range slices.Sorted(maps.Keys(portee)) {
		i := strings.LastIndexByte(k, '.')
		switch {
		case strings.HasSuffix(k, ".") || strings.Contains(k, ".."): // une clé manque : déjà dit
		case strings.HasSuffix(k, "."+fin) || k == fin:
			proches = append(proches, k)
		case debut != "" && strings.HasPrefix(k, debut):
			voisins = append(voisins, k)
		case i < 0:
			simples = append(simples, k)
		case strings.HasPrefix(k, "att.") || strings.HasPrefix(k, "cible."):
			debuts[k[:strings.IndexByte(k, '.')+1]+"…"] = true
		default:
			debuts[k[:i+1]+"…"] = true
		}
	}
	l := append(proches, voisins...)
	if len(voisins) == 0 {
		l = append(append(l, simples...), slices.Sorted(maps.Keys(debuts))...)
	}
	return "un nom lisible ici : " + citer(l)
}

// nomDouteux : le nom désigne ce qu'une autre erreur empêche de connaître.
func (v *validation) nomDouteux(chemin, nom string) bool {
	if v.releve == nil {
		return false
	}
	nom = strings.TrimPrefix(strings.TrimPrefix(nom, "att."), "cible.")
	genre, reste, _ := strings.Cut(nom, ".")
	table := map[string]map[string]int{"carac": v.caracs, "mod": v.caracs, "comp": v.competences, "v": v.derivees,
		"champ": v.champs, "ressource": v.ressources, "arme": v.armes, "encaisse": v.jets, "rangs": v.groupesCreature, "nombre": v.groupesCreature}[genre]
	if table != nil {
		cle, _, _ := strings.Cut(reste, ".")
		_, declare := table[cle]
		return aTrou(table) || declare && genre == "mod" && v.releve.retires[joindre("caracteristiques", table[cle])+".mod"]
	}
	switch genre {
	case "symb", "des":
		return v.jeuFautif || v.jetTroue(chemin, "des")
	case "p":
		return v.jetTroue(chemin, "parametres")
	case "res":
		return v.jetTroue(chemin, "resultats")
	}
	return false
}

// jetTroue : dans le jet où se trouve ce chemin, une entrée de cette liste n'a pas pu être lue.
func (v *validation) jetTroue(chemin, liste string) bool {
	l := strings.SplitN(chemin, ".", 3)
	if len(l) < 3 || l[0] != "jets" {
		return false
	}
	return v.trous[l[0]+"."+l[1]+"."+liste]
}

// deDouteux : ce dé du pack est déclaré mais en faute, ou une déclaration ne se lit pas.
func (v *validation) deDouteux(cle string) bool {
	return v.releve != nil && (v.trouee("des", len(v.p.Des)) || slices.ContainsFunc(v.p.Des, func(x des.Sorte) bool { return x.Cle == cle }))
}

// fautif : une erreur, au moins, dans cette section.
func (r *releve) fautif(section string) bool {
	return slices.ContainsFunc(r.liste, func(e *Erreur) bool {
		return e.Chemin == section || strings.HasPrefix(e.Chemin, section+".")
	})
}
