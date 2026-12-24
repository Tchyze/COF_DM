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
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Erreur situe un refus dans le pack (« derivees.2.formule »).
type Erreur struct {
	Chemin string
	Msg    string
	// NonJouable : le pack est bien formé, mais l'application ne sait pas encore le jouer.
	NonJouable bool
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
	if !utf8.Valid(data) {
		return nil, nil, errors.New("fichier mal encodé (UTF-8 attendu)")
	}
	retires := false
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	n := 0
	var lire func(chemin string, niveau int) (any, error)
	lire = func(chemin string, niveau int) (any, error) {
		t, err := d.Token()
		if err != nil {
			return nil, erreur(chemin, "JSON illisible")
		}
		if n++; n > valeursMax {
			return nil, erreur(chemin, "trop de valeurs dans le fichier")
		}
		if s, ok := t.(string); ok && utf8.RuneCountInString(s) > texteMax {
			return nil, erreur(chemin, "texte trop long (%d caractères au plus)", texteMax)
		} else if ok {
			if propre, r, vu := trier(s); vu && !nettoyer {
				return nil, erreur(chemin, "caractère invisible U+%04X : à retirer du texte", r)
			} else if vu {
				retires = true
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
		for d.More() {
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
				return nil, erreur(chemin, "JSON illisible")
			}
			if !nomDeChamp(cle) {
				return nil, erreur(chemin, "champ %.40q : minuscules, chiffres et « _ » seulement (« constructor » et « prototype » sont réservés)", cle)
			}
			if _, vu := objet[cle]; vu {
				return nil, erreur(joindre(chemin, cle), "champ en double")
			}
			v, err := lire(joindre(chemin, cle), niveau+1)
			if err != nil {
				return nil, err
			}
			objet[cle] = v
		}
		if _, err := d.Token(); err != nil {
			return nil, erreur(chemin, "JSON illisible")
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
	if retires {
		if data, err = json.Marshal(v); err != nil {
			return nil, nil, err
		}
	}
	return v, data, nil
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
	if err := forme(brut, reflect.TypeOf(cible).Elem(), chemin); err != nil {
		return err
	}
	if err := json.Unmarshal(data, cible); err != nil {
		return erreur(chemin, "JSON illisible")
	}
	return nil
}

func forme(v any, t reflect.Type, chemin string) error {
	if v == nil {
		return nil
	}
	switch t.Kind() {
	case reflect.Pointer:
		return forme(v, t.Elem(), chemin)
	case reflect.Interface:
		switch v.(type) {
		case string, bool, json.Number:
			return nil
		}
		return erreur(chemin, "nombre, texte ou booléen attendu")
	case reflect.Struct:
		objet, ok := v.(map[string]any)
		if !ok {
			return erreur(chemin, "objet attendu")
		}
		champs := map[string]reflect.Type{}
		for i := range t.NumField() {
			f := t.Field(i)
			nom, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			champs[nom] = f.Type
		}
		for _, k := range slices.Sorted(maps.Keys(objet)) {
			ft, ok := champs[k]
			if !ok {
				return erreur(joindre(chemin, k), "champ inconnu")
			}
			if err := forme(objet[k], ft, joindre(chemin, k)); err != nil {
				return err
			}
		}
	case reflect.Map:
		objet, ok := v.(map[string]any)
		if !ok {
			return erreur(chemin, "objet attendu")
		}
		for _, k := range slices.Sorted(maps.Keys(objet)) {
			if err := forme(objet[k], t.Elem(), joindre(chemin, k)); err != nil {
				return err
			}
		}
	case reflect.Slice:
		liste, ok := v.([]any)
		if !ok {
			return erreur(chemin, "liste attendue")
		}
		for i, x := range liste {
			if err := forme(x, t.Elem(), joindre(chemin, i)); err != nil {
				return err
			}
		}
	case reflect.String:
		if _, ok := v.(string); !ok {
			return erreur(chemin, "texte attendu")
		}
	case reflect.Bool:
		if _, ok := v.(bool); !ok {
			return erreur(chemin, "booléen attendu")
		}
	case reflect.Int, reflect.Int64:
		n, ok := v.(json.Number)
		i, err := strconv.ParseInt(string(n), 10, 64)
		if !ok || err != nil || i < -nombreAbsMax || i > nombreAbsMax {
			return erreur(chemin, "nombre entier attendu, entre ±%d", nombreAbsMax)
		}
	case reflect.Float64:
		n, ok := v.(json.Number)
		x, err := n.Float64()
		if !ok || err != nil || math.Abs(x) > nombreAbsMax {
			return erreur(chemin, "nombre attendu, entre ±%d", nombreAbsMax)
		}
	default:
		return erreur(chemin, "champ non permis")
	}
	return nil
}
