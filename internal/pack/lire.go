package pack

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Erreur situe un refus dans le pack (« derivees.2.formule »).
type Erreur struct {
	// Fichier : celui où elle se trouve, quand le pack en a plusieurs.
	Fichier string `json:"fichier,omitempty"`
	Chemin  string `json:"chemin,omitempty"`
	Msg     string `json:"message"`
	// Attendu, Recu : ce qui convient à cet endroit, ce qui y a été lu ; vides quand le message suffit.
	Attendu string `json:"attendu,omitempty"`
	Recu    string `json:"recu,omitempty"`
	// Aussi : les autres endroits où la même erreur se répète.
	Aussi []string `json:"aussi,omitempty"`
	// NonJouable : le pack est bien formé, mais l'application ne sait pas encore le jouer.
	NonJouable bool `json:"-"`
}

func (e *Erreur) Error() string {
	if e.Chemin == "" {
		return e.Msg
	}
	return e.Chemin + " : " + e.Msg
}

func erreur(chemin, format string, args ...any) error {
	return &Erreur{Chemin: chemin, Msg: fmt.Sprintf(format, args...)}
}

func joindre(chemin string, partie any) string {
	s := fmt.Sprint(partie)
	if chemin == "" {
		return s
	}
	return chemin + "." + s
}

// Lire décode strictement un pack reçu et le valide. Le pack rendu est sous sa forme canonique.
func Lire(data []byte) (*Pack, error) { return lire(data, false) }

// LireRange lit un pack déjà rangé dans l'univers : comme Lire, mais les caractères invisibles, qu'une
// version plus ancienne acceptait, sont retirés au lieu de rendre l'univers illisible, et une formule qui
// lit une valeur que rien ne lui donne (JamaisFournies) garde son résultat au lieu d'être refusée.
func LireRange(data []byte) (*Pack, error) { return lire(data, true) }

func lire(data []byte, range_ bool) (*Pack, error) {
	if len(data) > TailleMax {
		return nil, fmt.Errorf("pack trop gros (%d Mo au plus)", TailleMax>>20)
	}
	data = bytes.TrimPrefix(data, []byte("\ufeff"))
	brut, data, err := generique(data, range_)
	if err != nil {
		return nil, err
	}
	racine, ok := brut.(map[string]any)
	if !ok || racine["format"] != Format {
		return nil, erreur("format", "ce fichier n'est pas un pack système (« %s » attendu)", Format)
	}
	p := &Pack{}
	if err := decoder(data, brut, p, ""); err != nil {
		return nil, err
	}
	if p.Version != Version {
		return nil, erreur("version", "version %d attendue (un nombre plus grand vient d'une version plus récente de COF DM)", Version)
	}
	prog, err := p.Compiler() // normalise aussi
	if err != nil {
		return nil, err
	}
	if !range_ {
		if l := p.JamaisFournies(prog); len(l) > 0 {
			return nil, l[0]
		}
	}
	return canonique(p)
}

// canonique : un aller-retour JSON, pour que les listes et tables vides soient toujours nil.
func canonique[T any](x *T) (*T, error) {
	data, err := ecrire(x, "")
	if err != nil {
		return nil, err
	}
	out := new(T)
	if err := json.Unmarshal(data, out); err != nil {
		return nil, err
	}
	return out, nil
}

func ecrire(x any, indentation string) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", indentation)
	if err := enc.Encode(x); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// Exporter écrit le pack en un fichier complet. Les éléments de parcours rangés à part se
// remettent d'abord avec AvecElements.
func (p *Pack) Exporter() ([]byte, error) {
	data, err := ecrire(p, "  ")
	if err == nil && len(data) > TailleMax {
		data, err = ecrire(p, "")
	}
	if err == nil && len(data) > TailleMax {
		err = fmt.Errorf("pack trop gros (%d Mo au plus)", TailleMax>>20)
	}
	return data, err
}

// generique contrôle le texte avant tout décodage en structures : nombre de valeurs, imbrication,
// longueur des chaînes, noms des champs (minuscules, sans doublon : encoding/json les confondrait),
// puis le décode en valeurs génériques. Un caractère invisible est refusé ; avec nettoyer, il est retiré,
// et le texte rendu est celui, propre, qui reste à décoder.
func generique(data []byte, nettoyer bool) (any, []byte, error) {
	r := nouveauReleve(1)
	valeurs := 0
	v, data, err := arbreLu(data, nettoyer, r, &valeurs)
	if err == nil {
		err = r.premiere()
	}
	if err != nil {
		return nil, nil, err
	}
	return v, data, nil
}

var reValeurs = regexp.MustCompile(`^(monstres\.\d+\.valeurs|((bestiaire|extras\.\d+)\.)?exemples\.\d+\.(attendu|cible\.valeurs))$`)

// valeurNommee : « v.x », « ressource.x.max » : les valeurs d'une créature ou d'un exemple portent le nom
// qu'elles ont dans une formule.
func valeurNommee(chemin, cle string) bool {
	l := strings.Split(cle, ".")
	return len(l) > 1 && len(l) <= 3 && !slices.ContainsFunc(l, func(s string) bool { return !nomDeChamp(s) }) && reValeurs.MatchString(chemin)
}

// arbreLu : generique, avec tout ce qui ne va pas dans r. valeurs compte celles déjà lues. L'erreur rendue
// est celle qui empêche de lire la suite.
func arbreLu(data []byte, nettoyer bool, r *releve, valeurs *int) (any, []byte, error) {
	if !utf8.Valid(data) {
		return nil, nil, errors.New("fichier mal encodé (UTF-8 attendu)")
	}
	changes := false
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var lire func(chemin string, niveau int) (any, error)
	lire = func(chemin string, niveau int) (any, error) {
		t, err := d.Token()
		if err != nil {
			return nil, illisible(data, d, err, chemin)
		}
		if *valeurs++; *valeurs > valeursMax {
			return nil, erreur(chemin, "trop de valeurs dans le fichier")
		}
		if s, ok := t.(string); ok && utf8.RuneCountInString(s) > texteMax {
			r.noter(&Erreur{Chemin: chemin, Msg: fmt.Sprintf("texte trop long (%d caractères au plus)", texteMax)}, false)
			return s, nil
		} else if ok {
			if propre, x, vu := trier(s); vu {
				if !nettoyer {
					r.noter(&Erreur{Chemin: chemin, Msg: fmt.Sprintf("caractère invisible U+%04X : à retirer du texte", x), Recu: couper(propre, recuMax)}, false)
				}
				changes = true
				return propre, nil
			}
		}
		delim, ok := t.(json.Delim)
		if !ok {
			return t, nil
		}
		if niveau >= profondeur {
			return nil, erreur(chemin, "trop d'imbrications")
		}
		var objet map[string]any
		var liste []any
		if delim == '{' {
			objet = map[string]any{}
		} else {
			liste = []any{}
		}
		for d.More() && !(r.plein && r.max == 1) {
			if objet == nil {
				v, err := lire(joindre(chemin, len(liste)), niveau+1)
				if err != nil {
					return nil, err
				}
				liste = append(liste, v)
				continue
			}
			t, err := d.Token()
			cle, ok := t.(string)
			if err != nil || !ok {
				return nil, illisible(data, d, err, chemin)
			}
			ou, garder := joindre(chemin, cle), true
			if !nomDeChamp(cle) && !valeurNommee(chemin, cle) {
				r.noter(&Erreur{Chemin: chemin, Msg: fmt.Sprintf("champ %.40q : minuscules, chiffres et « _ » seulement (« constructor » et « prototype » sont réservés)", cle), Recu: couper(cle, recuMax)}, true)
				cle = strings.ToLower(cle)
				ou = joindre(chemin, couper(cle, 40)) // une clé géante ne se recopie pas dans chaque chemin
				_, vu := objet[cle]
				garder, changes = nomDeChamp(cle) && !vu, true
			} else if _, vu := objet[cle]; vu {
				r.noter(&Erreur{Chemin: ou, Msg: "champ en double"}, false)
				changes = true
			}
			v, err := lire(ou, niveau+1)
			if err != nil {
				return nil, err
			}
			if garder {
				objet[cle] = v
			}
		}
		if r.plein && r.max == 1 {
			return nil, r.premiere()
		}
		if _, err := d.Token(); err != nil {
			return nil, illisible(data, d, err, chemin)
		}
		if objet != nil {
			return objet, nil
		}
		return liste, nil
	}
	v, err := lire("", 0)
	if err != nil {
		return nil, nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, nil, errors.New("JSON illisible : du texte suit la fin du fichier")
	}
	if changes {
		if data, err = json.Marshal(v); err != nil {
			return nil, nil, err
		}
	}
	return v, data, nil
}

// illisible dit où le JSON ne se lit plus, avec la ligne en cause.
func illisible(data []byte, d *json.Decoder, err error, chemin string) error {
	e := &Erreur{Chemin: chemin, Msg: "JSON illisible"}
	ici := int(d.InputOffset())
	var s *json.SyntaxError
	if errors.As(err, &s) && int(s.Offset) > 0 {
		ici = int(s.Offset) - 1
	}
	ici = min(max(ici, 0), len(data))
	finie := func(i int) bool { return len(bytes.Trim(data[i:], " \t\r\n,:")) == 0 } // plus rien après
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || finie(ici) || finie(min(int(d.InputOffset()), len(data))) {
		e.Msg = "JSON illisible : le fichier s'arrête avant la fin (il a été coupé ?)"
		e.Attendu = "le fichier entier, toutes ses accolades et ses crochets refermés ; trop long, il se découpe en plusieurs fichiers"
		ici = len(data)
	} else {
		e.Attendu = "du JSON strict : une virgule entre deux valeurs et jamais après la dernière, des guillemets droits doubles, ni commentaire, ni texte autour"
	}
	ligne := bytes.Count(data[:ici], []byte("\n")) + 1
	debut := bytes.LastIndexByte(data[:ici], '\n') + 1
	fin := len(data)
	if i := bytes.IndexByte(data[ici:], '\n'); i >= 0 {
		fin = ici + i
	}
	colonne := utf8.RuneCount(data[debut:ici]) + 1
	e.Msg += fmt.Sprintf(" (ligne %d, colonne %d)", ligne, colonne)
	e.Recu = strings.TrimSpace(strings.ToValidUTF8(string(data[max(debut, ici-80):min(fin, ici+80)]), ""))
	return e
}

// clesReservees : des noms que tout objet JavaScript porte déjà ; un écran les confondrait avec une clé
// du pack.
var clesReservees = []string{"constructor", "prototype", "__proto__"}

func cleValide(s string) bool { return reCle.MatchString(s) && !slices.Contains(clesReservees, s) }

func nomDeChamp(s string) bool {
	if s == "" || len(s) > 40 || slices.Contains(clesReservees, s) {
		return false
	}
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '_' {
			return false
		}
	}
	return true
}

// decoder vérifie la forme de brut contre le type de cible, avec le chemin de l'erreur, puis décode.
func decoder(data []byte, brut, cible any, chemin string) error {
	r := nouveauReleve(1)
	r.forme(brut, reflect.TypeOf(cible).Elem(), chemin)
	if err := r.premiere(); err != nil {
		return err
	}
	if err := json.Unmarshal(data, cible); err != nil {
		return erreur(chemin, "JSON illisible")
	}
	return nil
}

// forme compare v au type attendu et rend ce qui s'en décode : v quand tout va, sinon v corrigé quand le
// sens est clair (un nombre écrit en texte), ou nil. La faute est notée dans tous les cas : la correction
// ne sert qu'à vérifier la suite.
func (r *releve) forme(v any, t reflect.Type, chemin string) any {
	if v == nil || r.plein {
		return v
	}
	refus := func(attendu, format string, args ...any) any {
		r.refuser(chemin, v, attendu, format, args...)
		return nil
	}
	corrige := func(x any, attendu, format string, args ...any) any {
		r.noter(&Erreur{Chemin: chemin, Msg: fmt.Sprintf(format, args...), Attendu: attendu, Recu: enClair(v)}, false)
		return x
	}
	switch t.Kind() {
	case reflect.Pointer:
		return r.forme(v, t.Elem(), chemin)
	case reflect.Interface:
		switch v.(type) {
		case string, bool, json.Number:
			return v
		}
		return refus("", "nombre, texte ou booléen attendu")
	case reflect.Struct:
		objet, ok := v.(map[string]any)
		if !ok {
			return refus("un objet { … } avec : "+citer(champsDe(t)), "objet attendu")
		}
		champs := map[string]reflect.Type{}
		for i := range t.NumField() {
			champs[nomJSON(t.Field(i))] = t.Field(i).Type
		}
		for _, k := range slices.Sorted(maps.Keys(objet)) {
			ft, ok := champs[k]
			if !ok {
				r.noter(&Erreur{Chemin: joindre(chemin, k), Msg: "champ inconnu", Attendu: "l'un de ces champs : " + citer(champsDe(t)), Recu: enClair(objet[k])}, false)
				delete(objet, k)
				continue
			}
			objet[k] = r.forme(objet[k], ft, joindre(chemin, k))
		}
	case reflect.Map:
		objet, ok := v.(map[string]any)
		if !ok {
			return refus("un objet { \"clé\": valeur }", "objet attendu")
		}
		for _, k := range slices.Sorted(maps.Keys(objet)) {
			objet[k] = r.forme(objet[k], t.Elem(), joindre(chemin, k))
		}
	case reflect.Slice:
		liste, ok := v.([]any)
		if !ok {
			return refus("une liste [ … ], même pour un seul élément", "liste attendue")
		}
		for i, x := range liste {
			liste[i] = r.forme(x, t.Elem(), joindre(chemin, i))
		}
	case reflect.String:
		switch x := v.(type) {
		case string:
		case json.Number:
			return corrige(string(x), "le même entre guillemets : \""+string(x)+"\"", "texte attendu")
		case bool:
			return corrige(strconv.FormatBool(x), "le même entre guillemets", "texte attendu")
		default:
			return refus("", "texte attendu")
		}
	case reflect.Bool:
		if _, ok := v.(bool); !ok {
			return refus("true ou false, sans guillemets", "booléen attendu")
		}
	case reflect.Int, reflect.Int64:
		n, ok := v.(json.Number)
		i, err := strconv.ParseInt(string(n), 10, 64)
		if ok && err == nil && i >= -nombreAbsMax && i <= nombreAbsMax {
			return v
		}
		s, _ := v.(string)
		if i, err := strconv.Atoi(strings.TrimSpace(s)); err == nil && i >= -nombreAbsMax && i <= nombreAbsMax {
			return corrige(json.Number(strconv.Itoa(i)), "le même sans guillemets : "+strconv.Itoa(i), "nombre entier attendu, entre ±%d", nombreAbsMax)
		}
		return refus("", "nombre entier attendu, entre ±%d", nombreAbsMax)
	case reflect.Float64:
		n, ok := v.(json.Number)
		x, err := n.Float64()
		if !ok || err != nil || math.Abs(x) > nombreAbsMax {
			return refus("", "nombre attendu, entre ±%d", nombreAbsMax)
		}
	default:
		return refus("", "champ non permis")
	}
	return v
}

func nomJSON(f reflect.StructField) string {
	nom, _, _ := strings.Cut(f.Tag.Get("json"), ",")
	return nom
}

// champsDe : ceux d'une structure du format, dans leur ordre.
func champsDe(t reflect.Type) (l []string) {
	for i := range t.NumField() {
		if n := nomJSON(t.Field(i)); n != "" && n != "-" {
			l = append(l, n)
		}
	}
	return l
}
