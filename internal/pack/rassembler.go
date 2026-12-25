package pack

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// montage : l'arbre de plusieurs fichiers, et d'où vient chacun de ses endroits.
type montage struct {
	arbre  map[string]any
	source map[string]origine   // section (« combat », « parcours.types », « extras.0 ») → d'où elle vient
	listes map[string][]any     // listes en construction, par leur place dans l'arbre
	suites map[string][]morceau // et d'où en viennent les lignes
}

// origine : un fichier, et le chemin qu'y a cet endroit.
type origine struct{ fichier, ici string }

// morceau d'une liste : ses lignes, de debut à au, dans un fichier, où la première est à rang.
type morceau struct {
	origine
	debut, au int
	rang      int
}

func (m *montage) suivre(place string, l []any, o origine) {
	n := len(m.listes[place])
	m.suites[place] = append(m.suites[place], morceau{origine: o, debut: n, au: n + len(l)})
	m.listes[place] = append(m.listes[place], l...)
	if m.listes[place] == nil {
		m.listes[place] = []any{}
	}
}

// poser met les listes à leur place dans l'arbre, celles des extras après les extras eux-mêmes.
func (m *montage) poser() {
	places := slices.SortedFunc(maps.Keys(m.listes), func(a, b string) int {
		return strings.Count(a, ".") - strings.Count(b, ".")
	})
	for _, place := range places {
		var dans any = m.arbre
		l := strings.Split(place, ".")
		for _, x := range l[:len(l)-1] {
			switch y := dans.(type) {
			case map[string]any:
				if y[x] == nil {
					y[x] = map[string]any{}
				}
				dans = y[x]
			case []any:
				i, _ := strconv.Atoi(x)
				dans = y[i]
			}
		}
		if y, ok := dans.(map[string]any); ok {
			y[l[len(l)-1]] = m.listes[place]
		}
	}
}

// situer : le fichier et le chemin d'un endroit de l'arbre ; du plus précis au plus large.
func (m *montage) situer(chemin string) (fichier, ici string) {
	for place := chemin; ; {
		o, connu := m.source[place]
		suites := m.suites[place]
		reste := strings.TrimPrefix(strings.TrimPrefix(chemin, place), ".")
		if len(suites) > 0 {
			rang, suite, _ := strings.Cut(reste, ".")
			i, err := strconv.Atoi(rang)
			for _, x := range suites {
				if err == nil && i >= x.debut && i < x.au {
					ici = joindre(x.ici, x.rang+i-x.debut)
					if suite != "" {
						ici += "." + suite
					}
					return x.fichier, ici
				}
			}
			o, connu, reste = suites[0].origine, true, ""
		}
		if connu {
			if reste != "" {
				return o.fichier, strings.TrimPrefix(o.ici+"."+reste, ".")
			}
			return o.fichier, o.ici
		}
		i := strings.LastIndexByte(place, '.')
		if i < 0 {
			return m.source[""].fichier, chemin
		}
		place = place[:i]
	}
}

// sectionsListes : les sections d'un pack qui sont des listes : elles peuvent se suivre dans plusieurs
// fichiers.
var sectionsListes = func() map[string]bool {
	out := map[string]bool{}
	t := reflect.TypeFor[Pack]()
	for i := range t.NumField() {
		out[nomJSON(t.Field(i))] = t.Field(i).Type.Kind() == reflect.Slice
	}
	return out
}()

// arbreDe : l'arbre des règles installées.
func arbreDe(p *Pack) map[string]any {
	data, _ := json.Marshal(p.ReglesSeules())
	d := json.NewDecoder(strings.NewReader(string(data)))
	d.UseNumber()
	var out map[string]any
	_ = d.Decode(&out)
	return out
}

type noterFn func(f, chemin, attendu, recu, format string, args ...any)

// rassembler fait un seul arbre des fichiers lus, et de quoi situer chacun de ses chemins. Les créatures
// restent à part. Nil : rien à vérifier.
func (e *Ensemble) rassembler(lus []fichierLu, installe *Pack) (map[string]any, func(string) (string, string)) {
	r := e.r
	r.brut, r.situer, r.vus, r.retires = nil, nil, map[string]bool{}, map[string]bool{}
	noter := func(f, chemin, attendu, recu, format string, args ...any) {
		r.noter(&Erreur{Fichier: f, Chemin: chemin, Msg: fmt.Sprintf(format, args...), Attendu: attendu, Recu: recu}, true)
	}
	m := &montage{arbre: map[string]any{}, source: map[string]origine{}, listes: map[string][]any{}, suites: map[string][]morceau{}}
	// les règles d'abord : leurs éléments et leurs extras viennent avant ceux des autres
	slices.SortStableFunc(lus, func(a, b fichierLu) int { return rangPartie(a) - rangPartie(b) })
	entete, ou := map[string]any{}, "les règles installées dans cet univers"
	switch {
	case lus[0].partie == PartieRegles:
		entete, ou = lus[0].racine, lus[0].nom
		m.source[""] = origine{lus[0].nom, ""}
		for _, k := range entetes {
			if v, ok := entete[k]; ok {
				m.arbre[k] = v
			}
		}
	case installe != nil:
		e.SansRegles = true
		m.arbre = arbreDe(installe)
		entete["cle"] = installe.Cle
		m.source[""] = origine{installees, ""}
	default:
		noter("", "", "le fichier des règles de ce jeu (« partie » : « regles »), dans le même import ou déjà installé", "",
			"il manque le fichier des règles : les autres se vérifient avec lui")
		return nil, nil
	}
	repris := false
	for _, f := range lus {
		if enClair(f.racine["cle"]) != enClair(entete["cle"]) {
			if e.SansRegles {
				noter(f.nom, "cle", "« "+installe.Cle+" », la clé du jeu installé ; pour changer de jeu, importez aussi ses règles", enClair(f.racine["cle"]), "ce fichier est celui d'un autre jeu que celui de l'univers (« %s »)", installe.Cle)
			} else {
				noter(f.nom, "cle", "la même que dans "+ou+" : "+enClair(entete["cle"]), enClair(f.racine["cle"]), "les fichiers d'un pack portent tous la même « cle »")
			}
		}
		if versionDe(f.racine) != Version && (e.SansRegles || f.nom != lus[0].nom) {
			noter(f.nom, "version", strconv.Itoa(Version), enClair(f.racine["version"]), "version %d attendue", Version)
		}
		switch f.partie {
		case PartieExtra:
			e.recevoirExtra(m, f, noter)
		case PartieBestiaire, PartieCreatures:
			if !repris {
				repris = true
				m.reprendre(lus)
			}
			e.recevoirBestiaire(m, f, noter)
		default:
			e.recevoirRegles(m, f, noter)
		}
	}
	m.poser()
	return m.arbre, m.situer
}

func rangPartie(f fichierLu) int {
	switch f.partie {
	case PartieRegles:
		return 0
	case PartieElements:
		return 1
	case PartieExtra:
		return 2
	}
	return 3
}

// recevoirRegles : un fichier de règles, ou la suite de ses éléments.
func (e *Ensemble) recevoirRegles(m *montage, f fichierLu, noter noterFn) {
	s := e.sorte(f.partie, "", "")
	s.recevoirAttendus(f, noter)
	e.Suite = e.Suite || f.partie == PartieElements && e.SansRegles
	for _, k := range slices.Sorted(maps.Keys(f.racine)) {
		v := f.racine[k]
		liste, estListe := v.([]any)
		switch {
		case slices.Contains(entetes, k):
		case k == "monstres":
			noter(f.nom, k, "un fichier à part, « partie » : « bestiaire »", "", "les créatures du bestiaire vont dans un fichier à part")
		case k == "extra":
			noter(f.nom, k, "« partie » : « extra », dans un fichier à part", "", "« extra » ne va qu'avec un fichier d'extra")
		case k != "parcours" && k != "equipement" && k != "exemples" && k != "a_la_main" && f.partie == PartieElements:
			noter(f.nom, k, "« parcours » : { « elements » : […] }, « equipement », « exemples » et « a_la_main », avec l'en-tête", "", "une partie « elements » ne porte que des éléments, de l'équipement et des exemples")
		case v == nil: // comme absent
			if k != "parcours" && m.source[k] == (origine{}) {
				m.arbre[k], m.source[k] = nil, origine{f.nom, k}
			}
		case k == "parcours":
			parcours, ok := v.(map[string]any)
			if !ok {
				noter(f.nom, k, "", enClair(v), "objet attendu")
				continue
			}
			if f.partie == PartieRegles && m.arbre["parcours"] == nil {
				m.arbre["parcours"], m.source["parcours"] = map[string]any{}, origine{f.nom, "parcours"}
			}
			for _, c := range slices.Sorted(maps.Keys(parcours)) {
				l, ok := parcours[c].([]any)
				place := "parcours." + c
				switch {
				case c != "elements" && f.partie == PartieElements:
					noter(f.nom, place, "« elements » seulement ; les types vont avec les règles", "", "une partie « elements » ne porte que « parcours.elements »")
				case parcours[c] == nil:
				case (c == "elements" || c == "types") && ok:
					m.suivre(place, l, origine{f.nom, place})
					if c == "elements" {
						s.Elements += len(l)
						s.parType(l)
					}
				case c == "elements":
					noter(f.nom, place, "une liste [ … ]", enClair(parcours[c]), "liste attendue")
				default:
					m.unique(place, parcours[c], f, noter)
				}
			}
		case sectionsListes[k] && estListe:
			if x, ok := m.source[k]; ok && m.arbre[k] != nil {
				noter(f.nom, k, "", "", "section illisible dans %s", x.fichier)
				continue
			}
			delete(m.source, k)
			m.suivre(k, liste, origine{f.nom, k})
			switch k {
			case "equipement":
				s.Objets += len(liste)
			case "exemples":
				s.Exemples += len(liste)
			case "a_la_main":
				s.ALaMain += len(liste)
			}
		default:
			m.unique(k, v, f, noter)
		}
	}
}

// unique : une section qui tient en un seul fichier.
func (m *montage) unique(place string, v any, f fichierLu, noter noterFn) {
	deja, ok := m.source[place]
	if ok = ok && valeurOu(m.arbre, place) != nil; !ok && len(m.suites[place]) > 0 {
		deja, ok = m.suites[place][0].origine, true
	}
	if ok {
		noter(f.nom, place, "une section entière dans un seul fichier", "", "section déjà présente dans %s", deja.fichier)
		return
	}
	m.source[place] = origine{f.nom, place}
	if c, ok := strings.CutPrefix(place, "parcours."); ok {
		m.arbre["parcours"].(map[string]any)[c] = v
		return
	}
	m.arbre[place] = v
}

func valeurOu(arbre any, place string) any { v, _ := valeurA(arbre, place); return v }

// listeDe pose à cette place la liste k d'un fichier, et la compte.
func (m *montage) listeDe(place string, f fichierLu, k string, noter noterFn) int {
	l, ok := f.racine[k].([]any)
	if !ok && f.racine[k] != nil {
		noter(f.nom, k, "une liste [ … ]", enClair(f.racine[k]), "liste attendue")
		return 0
	}
	if len(l) > 0 {
		m.suivre(place, l, origine{f.nom, k})
	}
	return len(l)
}

// reprendre : le jeu exporté en un fichier porte déjà des exemples et des règles à la main pour le bestiaire ;
// ceux des fichiers de bestiaire passent devant, nom par nom, et le reste les précède.
func (m *montage) reprendre(lus []fichierLu) {
	b, _ := m.arbre["bestiaire"].(map[string]any)
	for k, nom := range map[string]string{"exemples": "nom", "a_la_main": "titre"} {
		la, _ := b[k].([]any)
		if len(la) == 0 {
			continue
		}
		cle := func(x any) string {
			o, _ := x.(map[string]any)
			s, _ := o[nom].(string)
			return Cle(s)
		}
		recus := map[string]bool{}
		for _, f := range lus {
			if f.partie == PartieBestiaire || f.partie == PartieCreatures {
				l, _ := f.racine[k].([]any)
				for _, x := range l {
					recus[cle(x)] = true
				}
			}
		}
		place := "bestiaire." + k
		fichier, ici := m.situer(place)
		for i, x := range la {
			if !recus[cle(x)] {
				m.suivre(place, []any{x}, origine{fichier, ici})
				m.suites[place][len(m.suites[place])-1].rang = i
			}
		}
		if m.listes[place] == nil {
			delete(b, k) // tout vient des autres fichiers
		}
	}
}

// recevoirBestiaire : les monstres, vérifiés à part.
func (e *Ensemble) recevoirBestiaire(m *montage, f fichierLu, noter noterFn) {
	s := e.sorte(f.partie, "", "")
	s.recevoirAttendus(f, noter)
	b, _ := m.arbre["bestiaire"].(map[string]any)
	if b == nil {
		b = map[string]any{}
		m.arbre["bestiaire"], m.source["bestiaire"] = b, origine{f.nom, ""}
	}
	if v := f.racine["revision"]; v != nil && b["revision"] == nil {
		b["revision"], m.source["bestiaire.revision"] = v, origine{f.nom, "revision"}
	}
	for _, k := range slices.Sorted(maps.Keys(f.racine)) {
		switch {
		case slices.Contains(entetes, k):
		case k == "monstres":
			avant := len(e.creatures)
			e.recevoirCreatures(f, f.racine[k], noter)
			s.Monstres += len(e.creatures) - avant
		case k == "exemples":
			s.Exemples += m.listeDe("bestiaire."+k, f, k, noter)
		case k == "a_la_main":
			s.ALaMain += m.listeDe("bestiaire."+k, f, k, noter)
		default:
			noter(f.nom, k, "« monstres », « exemples » et « a_la_main » seulement, avec l'en-tête ; une règle va dans le fichier des règles, un élément de parcours ou un objet dans les règles ou un extra", "", "un bestiaire ne porte que des monstres et leurs exemples")
		}
	}
}

// recevoirExtra : un supplément ; ses morceaux se reconnaissent à sa clé.
func (e *Ensemble) recevoirExtra(m *montage, f fichierLu, noter noterFn) {
	objet, ok := f.racine["extra"].(map[string]any)
	cle, _ := objet["cle"].(string)
	if !ok || cle == "" {
		noter(f.nom, "extra", `"extra": {"cle": "…", "nom": "…"}, la clé et le nom de ce supplément`, enClair(f.racine["extra"]), "un extra dit sa clé et son nom")
		return
	}
	for _, k := range slices.Sorted(maps.Keys(objet)) {
		if k != "cle" && k != "nom" {
			noter(f.nom, "extra."+k, "« cle » et « nom » ; le reste se met à côté de « extra »", "", "champ inconnu")
			delete(objet, k)
		}
	}
	nom, _ := objet["nom"].(string)
	i := slices.IndexFunc(m.listes["extras"], func(x any) bool {
		o, _ := x.(map[string]any)
		return o["cle"] == cle
	})
	switch {
	case i < 0:
		i = len(m.listes["extras"])
		if v := f.racine["revision"]; v != nil {
			objet["revision"] = v
		}
		m.suivre("extras", []any{objet}, origine{f.nom, "extra"})
		m.source[fmt.Sprintf("extras.%d", i)] = origine{f.nom, "extra"}
		m.source[fmt.Sprintf("extras.%d.revision", i)] = origine{f.nom, "revision"}
	case !slices.ContainsFunc(e.Sortes, func(x Sorte) bool { return x.Sorte == PartieExtra && x.Extra == cle }):
		noter(f.nom, "extra.cle", "une clé différente pour chaque extra", "", "cet extra est déjà dans le fichier des règles")
		return
	default:
		if la, _ := m.listes["extras"][i].(map[string]any); nom != "" && la["nom"] != nom {
			noter(f.nom, "extra.nom", "le même que dans son autre morceau : "+enClair(la["nom"]), nom, "les morceaux d'un extra portent la même clé et le même nom")
		}
	}
	s := e.sorte(PartieExtra, cle, nom)
	s.recevoirAttendus(f, noter)
	for _, k := range slices.Sorted(maps.Keys(f.racine)) {
		v := f.racine[k]
		switch {
		case slices.Contains(entetes, k) || k == "extra" || v == nil:
		case k == "equipement":
			s.Objets += m.listeDe(fmt.Sprintf("extras.%d.%s", i, k), f, k, noter)
		case k == "exemples":
			s.Exemples += m.listeDe(fmt.Sprintf("extras.%d.%s", i, k), f, k, noter)
		case k == "a_la_main":
			s.ALaMain += m.listeDe(fmt.Sprintf("extras.%d.%s", i, k), f, k, noter)
		case k == "monstres":
			noter(f.nom, k, "les monstres d'un supplément s'ajoutent au fichier du bestiaire du jeu", "", "un extra ne porte jamais de monstre")
		case k == "parcours":
			parcours, ok := v.(map[string]any)
			if !ok {
				noter(f.nom, k, "", enClair(v), "objet attendu")
				continue
			}
			for _, c := range slices.Sorted(maps.Keys(parcours)) {
				l, ok := parcours[c].([]any)
				switch {
				case c != "elements":
					noter(f.nom, "parcours."+c, "« elements » seulement ; un type nouveau s'ajoute au fichier des règles", "", "un extra ne porte jamais de règle nouvelle")
				case parcours[c] == nil:
				case !ok:
					noter(f.nom, "parcours.elements", "une liste [ … ]", enClair(parcours[c]), "liste attendue")
				default:
					for j, x := range l {
						o, ok := x.(map[string]any)
						if !ok {
							continue // la forme le dira
						}
						if y, vu := o["extra"]; vu && y != cle {
							noter(f.nom, fmt.Sprintf("parcours.elements.%d.extra", j), "", "", "les éléments de ce fichier sont tous de l'extra « %s » : retirez ce champ", couper(cle, 40))
						}
						o["extra"] = cle
					}
					m.suivre("parcours.elements", l, origine{f.nom, "parcours.elements"})
					s.Elements += len(l)
					s.parType(l)
				}
			}
		default:
			noter(f.nom, k, "« extra », « parcours.elements », « equipement », « exemples » et « a_la_main », avec l'en-tête ; une règle nouvelle s'ajoute au fichier des règles", "", "un extra ne porte jamais de règle nouvelle")
		}
	}
}
