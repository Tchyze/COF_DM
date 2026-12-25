package formules

import "testing"

func TestExclue(t *testing.T) {
	p := Portee{"arme.fine": Booleen, "arme.poids": Nombre, "total": Nombre, "reussi": Booleen}
	for texte, attendu := range map[string]bool{
		"arme.fine && total > 10":                  true,
		"total > 10 && arme.fine":                  true,
		"reussi && (total > 10 && arme.fine)":      true,
		"arme.fine || total > 10":                  false,
		"!arme.fine && reussi":                     false,
		"!(arme.fine || !reussi)":                  false,
		"reussi && arme.poids >= 3":                true,
		"total >= arme.poids":                      false,
		"arme.fine ? reussi : total > 10 && false": true,
		"arme.fine ? reussi : total > 10":          false,
		"combien(3) > 1 && reussi":                 false,
		"true":                                     false,
	} {
		f, err := Compiler(texte, p)
		if err != nil {
			t.Fatalf("%s : %v", texte, err)
		}
		if f.Exclue(map[string]any{"arme.fine": false, "arme.poids": 2}) != attendu {
			t.Errorf("%s : %v attendu", texte, attendu)
		}
	}
}
