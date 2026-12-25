package pack

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// Un pack en un ou plusieurs fichiers, vérifiés ensemble. Chacun est un cof-dm-pack de la même « cle » ;
// « partie » dit ce qu'il porte.

// Les parties d'un pack.
const (
	PartieRegles    = "regles"    // les règles : toute section, et les éléments s'ils y tiennent
	PartieElements  = "elements"  // la suite de parcours.elements
	PartieCreatures = "creatures" // des créatures du bestiaire
)

const (
	// FichiersMax : fichiers d'un même pack.
	FichiersMax = 20
	// CreaturesMax : créatures reçues avec un pack.
	CreaturesMax = 5000
)

// Fichier reçu.
type Fichier struct {
	Nom  string
	Data []byte
}

// creatureRecue : une créature d'un fichier « creatures », pas encore vérifiée contre le pack.
type creatureRecue struct {
	fichier, chemin string // « monstres.3 »
	objet           map[string]any
}

// Ensemble : ce que portent les fichiers reçus.
type Ensemble struct {
	Pack *Pack // nil : il est refusé
	// Lu : les règles telles qu'on a pu les lire, même en faute, pour y chercher ce que cite une créature ;
	// Sure dit à quelles sections s'y fier. Nil : rien ne s'est lu.
	Lu        *Pack
	fautes    []string
	creatures []creatureRecue
	r         *releve
}

// Erreurs de l'ensemble, dans l'ordre des fichiers.
func (e *Ensemble) Erreurs() []*Erreur { return e.r.liste }

// Sure : toutes les clés de cette section de Lu sont connues (« attaques », « combat.types_degats »).
func (e *Ensemble) Sure(section string) bool {
	return e.Lu != nil && !slices.ContainsFunc(e.fautes, func(f string) bool {
		if f == section || strings.HasPrefix(section, f+".") {
			return true
		}
		reste, ok := strings.CutPrefix(f, section+".")
		_, champ, _ := strings.Cut(reste, ".")
		return ok && (champ == "" || champ == "cle" || champ == "mod")
	})
}

// Intacte : aucune erreur dans cette section de Lu, ni dessous.
func (e *Ensemble) Intacte(section string) bool {
	return e.Lu != nil && !slices.ContainsFunc(e.fautes, func(f string) bool {
		return f == section || strings.HasPrefix(section, f+".") || strings.HasPrefix(f, section+".")
	})
}

// Creatures reçues avec le pack.
func (e *Ensemble) Creatures() int { return len(e.creatures) }

// Creature vérifie la forme de la créature i contre modele (une structure) et rend son texte, avec de quoi
// noter ses autres erreurs, dites par qui connaît les créatures : le chemin se compte depuis elle.
func (e *Ensemble) Creature(i int, modele reflect.Type) ([]byte, func(chemin, attendu, format string, args ...any)) {
	c, r := e.creatures[i], e.r
	r.brut, r.vus, r.retires = c.objet, map[string]bool{}, map[string]bool{}
	r.situer = func(chemin string) (string, string) {
		if chemin == "" {
			return c.fichier, c.chemin
		}
		return c.fichier, joindre(c.chemin, chemin)
	}
	v := r.forme(c.objet, modele, "")
	data, _ := json.Marshal(v)
	return data, func(chemin, attendu, format string, args ...any) {
		r.noter(&Erreur{Chemin: chemin, Msg: fmt.Sprintf(format, args...), Attendu: attendu}, false)
	}
}

// ResumeErreurs : une phrase pour les dire (« » : aucune).
func ResumeErreurs(l []*Erreur) string {
	if len(l) == 0 {
		return ""
	}
	premiere := l[0].Error()
	if l[0].Fichier != "" {
		premiere = l[0].Fichier + ", " + premiere
	}
	switch {
	case len(l) == 1:
		return premiere
	case len(l) >= ErreursMax:
		return fmt.Sprintf("Plus de %d erreurs dans ce pack. La première : %s", ErreursMax-1, premiere)
	}
	return fmt.Sprintf("%d erreurs dans ce pack. La première : %s", len(l), premiere)
}

// entetes : ce que tout fichier d'un pack porte ; celles des règles comptent.
var entetes = []string{"format", "version", "cle", "titre", "revision"}

// fichierLu : un fichier dont le JSON se lit.
type fichierLu struct {
	nom, partie string
	racine      map[string]any
}

// morceau : d'où viennent des éléments rassemblés.
type morceau struct {
	fichier   string
	debut, au int
}

// Examiner vérifie strictement les fichiers d'un pack, ensemble, et relève toutes leurs erreurs. Sans
// erreur, le pack rendu est celui que Lire rendrait d'un seul fichier.
func Examiner(fichiers []Fichier) *Ensemble {
	r := nouveauReleve(ErreursMax)
	e := &Ensemble{r: r}
	seul := func(format string, args ...any) *Ensemble {
		r.noter(&Erreur{Msg: fmt.Sprintf(format, args...)}, true)
		return e
	}
	if len(fichiers) == 0 {
		return seul("aucun fichier")
	}
	if len(fichiers) > FichiersMax {
		return seul("trop de fichiers (%d au plus)", FichiersMax)
	}
	total := 0
	for _, f := range fichiers {
		if total += len(f.Data); total > TailleMax {
			return seul("pack trop gros (%d Mo au plus, tous fichiers compris)", TailleMax>>20)
		}
	}
	lus := lireFichiers(fichiers, r)
	if len(r.liste) > 0 && len(lus) < len(fichiers) {
		return e // un fichier illisible manque aux autres : ce qu'on en dirait serait faux
	}
	arbre, situer := e.rassembler(lus)
	if arbre == nil {
		return e
	}
	r.brut, r.situer = arbre, situer
	r.vus, r.retires = map[string]bool{}, map[string]bool{}
	arbre, _ = r.forme(arbre, reflect.TypeFor[Pack](), "").(map[string]any)
	r.brut = arbre
	data, err := json.Marshal(arbre)
	p := &Pack{}
	if err == nil {
		err = json.Unmarshal(data, p)
	}
	if err != nil {
		return seul("JSON illisible")
	}
	e.Lu = p
	defer func() {
		e.fautes = slices.Collect(maps.Keys(r.retires))
		for _, x := range r.liste {
			e.fautes = append(e.fautes, x.Chemin)
		}
	}()
	prog, _ := p.compiler(r)
	if prog != nil && !r.plein {
		for _, x := range p.JamaisFournies(prog) {
			r.noter(x, true)
		}
		p.verifierVoies(r)
	}
	if len(r.liste) > 0 {
		return e
	}
	if e.Pack, err = canonique(p); err != nil {
		e.Pack = nil
		return seul("%v", err)
	}
	return e
}

// lireFichiers lit le JSON et l'en-tête de chacun.
func lireFichiers(fichiers []Fichier, r *releve) (lus []fichierLu) {
	valeurs, noms := 0, map[string]bool{}
	for i, f := range fichiers {
		nom := ""
		if len(fichiers) > 1 {
			nom = nomFichier(f.Nom, i, noms)
		}
		noter := func(e *Erreur, encore bool) {
			e.Fichier = nom
			r.noter(e, encore)
		}
		// Un relevé par fichier : les mêmes chemins s'y retrouvent.
		r.vus, r.retires, r.brut = map[string]bool{}, map[string]bool{}, nil
		r.situer = func(chemin string) (string, string) { return nom, chemin }
		v, _, err := arbreLu(retirerBOM(f.Data), false, r, &valeurs)
		if err != nil {
			var e *Erreur
			if !errors.As(err, &e) {
				e = &Erreur{Msg: err.Error()}
			}
			noter(e, true)
			continue
		}
		racine, _ := v.(map[string]any)
		r.brut = v
		switch {
		case racine["format"] != Format:
			noter(&Erreur{Chemin: "format", Msg: fmt.Sprintf("ce fichier n'est pas un pack système (« %s » attendu)", Format), Attendu: `"format": "` + Format + `"`}, true)
			continue
		case versionDe(racine) > Version:
			noter(&Erreur{Chemin: "version", Msg: fmt.Sprintf("version %d attendue (un nombre plus grand vient d'une version plus récente de COF DM)", Version)}, true)
			continue
		}
		x := fichierLu{nom: nom, partie: PartieRegles, racine: racine}
		if p, ok := racine["partie"]; ok {
			s, _ := p.(string)
			if s != PartieRegles && s != PartieElements && s != PartieCreatures {
				noter(&Erreur{Chemin: "partie", Msg: "partie inconnue", Attendu: "l'une de : regles, elements, creatures"}, true)
				continue
			}
			x.partie = s
			delete(racine, "partie")
		}
		lus = append(lus, x)
	}
	return lus
}

func retirerBOM(data []byte) []byte { return []byte(strings.TrimPrefix(string(data), "\ufeff")) }

func versionDe(racine map[string]any) int {
	n, _ := racine["version"].(json.Number)
	v, _ := strconv.Atoi(string(n))
	return v
}

// nomFichier : son nom, sans dossier, court, et différent des autres.
func nomFichier(nom string, i int, pris map[string]bool) string {
	nom, _, _ = trier(path.Base(strings.ReplaceAll(strings.TrimSpace(nom), `\`, "/")))
	nom = strings.Join(strings.Fields(nom), " ")
	if nom == "" || nom == "." || nom == "/" {
		nom = fmt.Sprintf("fichier %d", i+1)
	}
	nom = couper(nom, 80)
	seul := nom
	for n := 2; pris[nom]; n++ {
		nom = fmt.Sprintf("%s (%d)", seul, n)
	}
	pris[nom] = true
	return nom
}

// rassembler fait un seul arbre des fichiers lus, et de quoi situer chacun de ses chemins. Les créatures
// restent à part. Nil : rien à vérifier.
func (e *Ensemble) rassembler(lus []fichierLu) (map[string]any, func(string) (string, string)) {
	r := e.r
	r.brut, r.situer, r.vus, r.retires = nil, nil, map[string]bool{}, map[string]bool{}
	noter := func(f, chemin, attendu, recu, format string, args ...any) {
		r.noter(&Erreur{Fichier: f, Chemin: chemin, Msg: fmt.Sprintf(format, args...), Attendu: attendu, Recu: recu}, true)
	}
	n := slices.IndexFunc(lus, func(x fichierLu) bool { return x.partie == PartieRegles })
	if n < 0 {
		noter("", "", "un fichier « partie » : « regles », et ses éléments et ses créatures à côté", "", "il manque le fichier des règles : les autres se vérifient avec lui")
		return nil, nil
	}
	regles := lus[n]
	arbre, source, types := map[string]any{}, map[string]string{}, ""
	for _, k := range entetes {
		if v, ok := regles.racine[k]; ok {
			arbre[k], source[k] = v, regles.nom
		}
	}
	var elements []any
	var morceaux []morceau
	aElements := false
	for _, f := range lus {
		if enClair(f.racine["cle"]) != enClair(regles.racine["cle"]) {
			noter(f.nom, "cle", "la même que dans "+regles.nom+" : "+enClair(regles.racine["cle"]), enClair(f.racine["cle"]), "les fichiers d'un pack portent tous la même « cle »")
		}
		if versionDe(f.racine) != Version && f.nom != regles.nom {
			noter(f.nom, "version", strconv.Itoa(Version), enClair(f.racine["version"]), "version %d attendue", Version)
		}
		for _, k := range slices.Sorted(maps.Keys(f.racine)) {
			v := f.racine[k]
			switch {
			case slices.Contains(entetes, k):
			case k == "monstres" && f.partie == PartieCreatures:
				e.recevoirCreatures(f, v, noter)
			case f.partie == PartieCreatures:
				noter(f.nom, k, "« monstres » seulement, avec l'en-tête", "", "une partie « creatures » ne porte que « monstres »")
			case k == "monstres":
				noter(f.nom, k, "un fichier à part, « partie » : « creatures »", "", "les créatures du bestiaire vont dans un fichier à part")
			case k != "parcours" && f.partie == PartieElements:
				noter(f.nom, k, "« parcours » : { « elements » : […] } seulement, avec l'en-tête", "", "une partie « elements » ne porte que « parcours.elements »")
			case k == "parcours" && v == nil: // comme absent
			case k == "parcours":
				parcours, ok := v.(map[string]any)
				if !ok {
					noter(f.nom, k, "", enClair(v), "objet attendu")
					continue
				}
				for _, c := range slices.Sorted(maps.Keys(parcours)) {
					l, ok := parcours[c].([]any)
					switch {
					case c == "elements" && ok:
						morceaux = append(morceaux, morceau{f.nom, len(elements), len(elements) + len(l)})
						elements, aElements = append(elements, l...), true
					case c == "elements" && parcours[c] != nil:
						noter(f.nom, "parcours.elements", "une liste [ … ]", enClair(parcours[c]), "liste attendue")
					case c == "elements":
					case f.partie == PartieElements:
						noter(f.nom, "parcours."+c, "« elements » seulement ; les types vont avec les règles", "", "une partie « elements » ne porte que « parcours.elements »")
					case source["parcours."+c] != "":
						noter(f.nom, "parcours."+c, "une section entière dans un seul fichier", "", "section déjà présente dans %s", source["parcours."+c])
					default:
						if arbre["parcours"] == nil {
							arbre["parcours"] = map[string]any{}
						}
						arbre["parcours"].(map[string]any)[c] = parcours[c]
						source["parcours."+c], types = f.nom, f.nom
					}
				}
				if arbre["parcours"] == nil && f.partie == PartieRegles {
					arbre["parcours"] = map[string]any{}
				}
			default:
				if deja, ok := source[k]; ok {
					noter(f.nom, k, "une section entière dans un seul fichier", "", "section déjà présente dans %s", deja)
					continue
				}
				arbre[k], source[k] = v, f.nom
			}
		}
	}
	if aElements {
		if arbre["parcours"] == nil {
			arbre["parcours"] = map[string]any{}
		}
		arbre["parcours"].(map[string]any)["elements"] = elements
	}
	return arbre, func(chemin string) (string, string) {
		if reste, ok := strings.CutPrefix(chemin, "parcours.elements."); ok {
			rang, suite, _ := strings.Cut(reste, ".")
			i, err := strconv.Atoi(rang)
			for _, m := range morceaux {
				if err == nil && i >= m.debut && i < m.au {
					ici := joindre("parcours.elements", i-m.debut)
					if suite != "" {
						ici += "." + suite
					}
					return m.fichier, ici
				}
			}
		}
		section, _, _ := strings.Cut(chemin, ".")
		if section == "parcours" && types != "" {
			return types, chemin
		}
		if f, ok := source[section]; ok {
			return f, chemin
		}
		return regles.nom, chemin
	}
}

func (e *Ensemble) recevoirCreatures(f fichierLu, v any, noter func(f, chemin, attendu, recu, format string, args ...any)) {
	l, ok := v.([]any)
	if !ok {
		noter(f.nom, "monstres", "une liste [ … ]", enClair(v), "liste attendue")
		return
	}
	if len(e.creatures)+len(l) > CreaturesMax {
		noter(f.nom, "monstres", "", "", "trop de créatures (%d au plus, tous fichiers compris)", CreaturesMax)
		return
	}
	for i, x := range l {
		objet, ok := x.(map[string]any)
		if !ok {
			noter(f.nom, joindre("monstres", i), "un objet { … }", enClair(x), "objet attendu")
			continue
		}
		e.creatures = append(e.creatures, creatureRecue{f.nom, joindre("monstres", i), objet})
	}
}
