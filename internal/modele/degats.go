package modele

import (
	"fmt"
	"regexp"
	"strings"
)

// Types de dégâts, résistances et parts de dégâts (projet 21). Les types et les modes viennent du pack
// système : ici, seulement leur forme.

// SansType : « type_degats » qui dit explicitement « sans type », même si l'attaque du pack en donne
// un par défaut. Aucun type ni mode du pack ne porte cette clé.
const SansType = "aucun"

// Plafonds d'une attaque et d'un combattant.
const (
	PartsMax       = 10
	ResistancesMax = 100
	ResistanceMax  = 9999 // la plus grande valeur saisie
)

// PartDegats : des dégâts en plus de la part principale, avec leur type (vide : sans type).
type PartDegats struct {
	Dm         string `json:"dm"`
	TypeDegats string `json:"type_degats,omitempty"`
}

// Resistance : un mode du pack appliqué aux dégâts d'un type ; Valeur : 0 si le mode ne la lit pas.
type Resistance struct {
	Type   string `json:"type"`
	Mode   string `json:"mode"`
	Valeur int    `json:"valeur"`
}

var reResistance = regexp.MustCompile(`^resiste\.([a-z][a-z0-9_]{0,39})\.([a-z][a-z0-9_]{0,39})$`)

// CibleResistance : le type et le mode d'une cible « resiste.<type>.<mode> ».
func CibleResistance(c string) (type_, mode string, ok bool) {
	m := reResistance.FindStringSubmatch(c)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

// VerifierParts : la forme des parts d'une attaque ; les clés se vérifient contre le pack ailleurs. Les
// formules sont rognées.
func VerifierParts(typeDegats string, parts []PartDegats) error {
	if typeDegats != "" && !CleValide(typeDegats) {
		return fmt.Errorf("type_degats : « %.40s » n'est pas la clé d'un type de dégâts", typeDegats)
	}
	if len(parts) > PartsMax {
		return fmt.Errorf("parts : %d au plus", PartsMax)
	}
	for i := range parts {
		p := &parts[i]
		if p.Dm = strings.TrimSpace(p.Dm); p.Dm == "" || len([]rune(p.Dm)) > 40 {
			return fmt.Errorf("parts.%d.dm : des dés ou un nombre, 40 caractères au plus", i)
		}
		if p.TypeDegats != "" && !CleValide(p.TypeDegats) {
			return fmt.Errorf("parts.%d.type_degats : « %.40s » n'est pas la clé d'un type de dégâts", i, p.TypeDegats)
		}
	}
	return nil
}

// VerifierTables : la forme des tables d'une arme (palier du jet → table du pack).
func VerifierTables(t map[string]string) error {
	if len(t) > 20 {
		return fmt.Errorf("tables : 20 au plus")
	}
	for k, v := range t {
		if !CleValide(k) || !CleValide(v) {
			return fmt.Errorf("tables : « %.40s » → « %.40s » : la clé d'un palier et celle d'une table sont attendues", k, v)
		}
	}
	return nil
}

// ValeurArmeMax : la plus grande valeur d'arme, en plus ou en moins.
const ValeurArmeMax = 9999

// VerifierValeursArme : la forme des valeurs d'une arme (clé du pack → nombre, 1 ou 0 pour une case).
func VerifierValeursArme(l map[string]int) error {
	if len(l) > 20 {
		return fmt.Errorf("valeurs_arme : 20 au plus")
	}
	for k, n := range l {
		if !CleValide(k) {
			return fmt.Errorf("valeurs_arme : « %.40s » n'est pas la clé d'une valeur d'arme", k)
		}
		if n < -ValeurArmeMax || n > ValeurArmeMax {
			return fmt.Errorf("valeurs_arme.%s : de -%d à %d", k, ValeurArmeMax, ValeurArmeMax)
		}
	}
	return nil
}

// VerifierResistances : la forme d'une liste de résistances.
func VerifierResistances(l []Resistance) error {
	if len(l) > ResistancesMax {
		return fmt.Errorf("resistances : %d au plus", ResistancesMax)
	}
	for i, r := range l {
		if !CleValide(r.Type) || !CleValide(r.Mode) {
			return fmt.Errorf("resistances.%d : la clé d'un type de dégâts et celle d'un mode", i)
		}
		if r.Valeur < 0 || r.Valeur > ResistanceMax {
			return fmt.Errorf("resistances.%d.valeur : de 0 à %d", i, ResistanceMax)
		}
	}
	return nil
}
