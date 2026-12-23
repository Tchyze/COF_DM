package fiches

import "testing"

// Un pack qui annonce un million de niveaux ne fait pas chercher un million de fois, même s'il n'est
// pas passé par la validation : la recherche s'arrête cent niveaux plus haut.
func TestNiveauPourBorne(t *testing.T) {
	r := reglesReference
	r.Progression = `{"niveau_max":100,"rang_permis":"niveau >= 150"}`
	rg := r.regles(t)
	rg.Pack.Progression.NiveauMax = 1_000_000
	c := contexte{}
	for _, x := range [][2]int{{4, 0}, {49, 0}, {50, 150}, {150, 150}} {
		if n := rg.niveauPour(c, x[0], "", 1); n != x[1] {
			t.Errorf("depuis le niveau %d : %d, attendu %d", x[0], n, x[1])
		}
	}
	rg.Pack.Progression.NiveauMax = 60
	if n := rg.niveauPour(c, 55, "", 1); n != 0 {
		t.Errorf("au-delà de niveau_max : %d", n)
	}
}
