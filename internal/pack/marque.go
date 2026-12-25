package pack

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
)

// Une marque dit d'un élément ou d'un monstre rangé ce qu'il était dans le dernier fichier importé : son
// empreinte, puis son identité dans ce fichier. Un réimport reconnaît ainsi ce que le MJ a modifié, et ce
// qu'il a renommé.

// MarqueMax : caractères d'une marque.
const MarqueMax = 400

const longueurEmpreinte = 24

// Empreinte de x, sans les champs cités ni ceux qui sont vides : un champ ajouté au format ne la change pas.
func Empreinte(x any, sauf ...string) string {
	data, _ := json.Marshal(x)
	var v any
	_ = json.Unmarshal(data, &v)
	if objet, ok := v.(map[string]any); ok {
		for _, k := range sauf {
			delete(objet, k)
		}
	}
	data, _ = json.Marshal(sansVides(v))
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])[:longueurEmpreinte]
}

func sansVides(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, y := range x {
			if y = sansVides(y); y == nil {
				delete(x, k)
			} else {
				x[k] = y
			}
		}
		if len(x) == 0 {
			return nil
		}
	case []any:
		if len(x) == 0 {
			return nil
		}
		for i := range x {
			x[i] = sansVides(x[i]) // une ligne vide garde sa place
		}
	case string:
		if x == "" {
			return nil
		}
	case float64:
		if x == 0 {
			return nil
		}
	case bool:
		if !x {
			return nil
		}
	}
	return v
}

// Marque : ce qui se range avec ce qu'un fichier apporte sous cette identité.
func Marque(empreinte, ident string) string { return couper(empreinte+" "+ident, MarqueMax-1) }

// LireMarque : l'empreinte et l'identité d'une marque.
func LireMarque(m string) (empreinte, ident string) {
	empreinte, ident, _ = strings.Cut(m, " ")
	return empreinte, ident
}

func (e *Element) empreinte() string { return Empreinte(e, "id", "recu", "extra") }
