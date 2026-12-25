package serveur

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/exemples"
	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// Le guide qu'on donne à une IA (exemples/GUIDE-IA.md) ne prend pas de retard sur le format : chacun de ses
// extraits s'importe, et toute clé d'un pack ou d'une créature y est montrée dans un extrait, et nommée.

// ajouterExtrait pose b sur a : les objets se mêlent, une ligne de même « cle » (ou « ref ») se complète.
func ajouterExtrait(a, b any) any {
	switch y := b.(type) {
	case map[string]any:
		x, ok := a.(map[string]any)
		if !ok {
			return b
		}
		x = maps.Clone(x)
		for k, v := range y {
			x[k] = ajouterExtrait(x[k], v)
		}
		return x
	case []any:
		x, ok := a.([]any)
		if !ok {
			return b
		}
		x = slices.Clone(x)
		for _, v := range y {
			i := -1
			if m, ok := v.(map[string]any); ok {
				i = slices.IndexFunc(x, func(z any) bool {
					n, ok := z.(map[string]any)
					return ok && (m["cle"] != nil && m["cle"] == n["cle"] || m["ref"] != nil && m["ref"] == n["ref"])
				})
			}
			if i >= 0 {
				x[i] = v
			} else {
				x = append(x, v)
			}
		}
		return x
	}
	return b
}

// clesMontrees note « Type.cle » pour toute clé de v, lue selon t.
func clesMontrees(v any, t reflect.Type, vues map[string]bool) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch x := v.(type) {
	case map[string]any:
		if t.Kind() == reflect.Map {
			for _, y := range x {
				clesMontrees(y, t.Elem(), vues)
			}
		} else if t.Kind() == reflect.Struct {
			for _, f := range reflect.VisibleFields(t) {
				k, _, _ := strings.Cut(f.Tag.Get("json"), ",")
				if y, ok := x[k]; ok && k != "" {
					vues[t.String()+"."+k] = true
					clesMontrees(y, f.Type, vues)
				}
			}
		}
	case []any:
		if t.Kind() == reflect.Slice {
			for _, y := range x {
				clesMontrees(y, t.Elem(), vues)
			}
		}
	}
}

// clesDuFormat : « Type.cle » de tout ce que t peut porter.
func clesDuFormat(t reflect.Type, out map[string]bool, deja map[reflect.Type]bool) {
	switch t.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Map:
		clesDuFormat(t.Elem(), out, deja)
	case reflect.Struct:
		if deja[t] {
			return
		}
		deja[t] = true
		for _, f := range reflect.VisibleFields(t) {
			if k, _, _ := strings.Cut(f.Tag.Get("json"), ","); f.IsExported() && k != "" && k != "-" {
				out[t.String()+"."+k] = true
				clesDuFormat(f.Type, out, deja)
			}
		}
	}
}

func TestGuideIA(t *testing.T) {
	var extraits []map[string]any
	for i, b := range regexp.MustCompile("(?s)```json\n(.*?)\n```").FindAllStringSubmatch(exemples.GuideIA, -1) {
		var x map[string]any
		if err := json.Unmarshal([]byte(b[1]), &x); err != nil {
			t.Fatalf("extrait %d : %v\n%.80s", i+1, err, b[1])
		}
		extraits = append(extraits, x)
	}
	if len(extraits) < 10 {
		t.Fatalf("%d extraits seulement", len(extraits))
	}
	base := extraits[0]
	vues := map[string]bool{}
	for i, x := range extraits {
		fichiers := []any{base}
		if x["format"] == nil {
			fichiers = []any{ajouterExtrait(base, x)}
		} else if i > 0 {
			fichiers = append(fichiers, x)
		}
		clesMontrees(x, reflect.TypeFor[pack.Pack](), vues)
		var monstres []any
		if monstres, _ = x["monstres"].([]any); monstres != nil {
			clesMontrees(monstres, reflect.TypeFor[[]fiches.Monstre](), vues)
		}
		var l []pack.Fichier
		for n, f := range fichiers {
			data, _ := json.Marshal(f)
			l = append(l, pack.Fichier{Nom: fmt.Sprintf("%d.json", n), Data: data})
		}
		e, creatures := examinerPack(l, nil)
		for _, err := range e.Erreurs() {
			t.Errorf("extrait %d : %s %s : %s (attendu : %s)", i+1, err.Fichier, err.Chemin, err.Msg, err.Attendu)
		}
		if len(creatures) != len(monstres) {
			t.Errorf("extrait %d : %d créatures, %d attendues", i+1, len(creatures), len(monstres))
		}
		if e.Pack != nil {
			if p := e.Pack.Problemes(); len(p) > 0 {
				t.Errorf("extrait %d : %v", i+1, p)
			}
		}
	}

	format := map[string]bool{}
	deja := map[reflect.Type]bool{}
	clesDuFormat(reflect.TypeFor[pack.Pack](), format, deja)
	clesDuFormat(reflect.TypeFor[fiches.Monstre](), format, deja)
	// calculé, ou propre aux feuilles de PJ : jamais dans un pack ni une créature
	for _, k := range []string{"pack.Element.id",
		// posé par le serveur, ou écrit par l'export du jeu entier en un seul fichier
		"pack.Element.recu", "fiches.Monstre.recu", "pack.Element.extra", "pack.Pack.extras", "pack.Extra.cle", "pack.Extra.nom", "pack.Extra.revision", "pack.Extra.equipement",
		"pack.Pack.bestiaire", "pack.Bestiaire.revision",
		"modele.BonusEffet.par_rang", "modele.BonusEffet.formule", // d'une capacité, refusés sur un objet
		"fiches.Attaque.mod", "fiches.Attaque.portee", "fiches.Attaque.objet", "fiches.Attaque.bonus_dm",
		"fiches.Attaque.dm_total", "fiches.Attaque.dm_detail", "fiches.Attaque.bonus_temp", "fiches.Attaque.dm_temp", "fiches.Attaque.temp", "fiches.Attaque.indisponible"} {
		if !format[k] {
			t.Errorf("%s n'existe plus", k)
		}
		delete(format, k)
	}
	// montrées dans le texte, pas dans un extrait : elles dépendent d'un autre
	texte := map[string]bool{"fiches.Monstre.resistances": true, "modele.Resistance.type": true, "modele.Resistance.mode": true, "modele.Resistance.valeur": true,
		"fiches.Monstre.pertes": true, "fiches.Attaque.type_degats": true, "fiches.Attaque.tables": true, "fiches.Attaque.valeurs_arme": true,
		"modele.ArmeObjet.type_degats": true, "modele.ArmeObjet.tables": true, "modele.ArmeObjet.valeurs_arme": true, "modele.BonusEffet.carac": true, "modele.DureeEffet.repos": true}
	hors := regexp.MustCompile("(?s)```json\n.*?\n```").ReplaceAllString(exemples.GuideIA, "")
	for _, k := range slices.Sorted(maps.Keys(format)) {
		nom := k[strings.LastIndex(k, ".")+1:]
		if !vues[k] && !texte[k] {
			t.Errorf("le guide ne montre pas « %s » dans un extrait", k)
		}
		if !regexp.MustCompile("[`\"{ ]" + nom + "[`\"]").MatchString(hors) {
			t.Errorf("le guide ne nomme pas « %s » (%s)", nom, k)
		}
	}
}
