package fiches

import (
	"testing"

	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// « Critique sur » d'une feuille : 0 (le maximum du dé) ou de 2 au maximum du dé des jets qui lisent
// « crit » (tous les jets si aucun ne le lit) ; la cible de bonus « crit » s'y ajoute. Règles inventées.
func TestCritiqueSurDeLaFeuille(t *testing.T) {
	rg := reglesReference.regles(t)
	valeurs := [6]int{10, 10, 10, 10, 10, 10}
	if f := FeuilleNeuve(rg); f.Crit != 0 {
		t.Errorf("feuille neuve : %d, attendu 0 (le maximum du dé)", f.Crit)
	}
	for crit, permis := range map[int]bool{-1: false, 0: true, 1: false, 2: true, 19: true, 20: true, 21: false, 100: false} {
		_, err := NormaliserFeuille(entree(valeurs, table{"crit": crit}), 1, rg, Apports{})
		if (err == nil) != permis {
			t.Errorf("crit %d : permis %v, erreur %v", crit, permis, err)
		}
	}
}

// La borne haute suit le dé du pack : 100 pour un jet d100 qui lit « crit ».
func TestCritiqueSurBorneParLeDe(t *testing.T) {
	for _, c := range []struct {
		jets string
		haut int
	}{
		{`[{"cle":"j","des":[{"nombre":"1","faces":"100"}],"seuil":"crit","sens":"au_plus"}]`, 100},
		{`[{"cle":"j","des":[{"nombre":"1","faces":"20"}],"seuil":"crit"},{"cle":"k","des":[{"nombre":"1","faces":"100"}],"seuil":"10"}]`, 20},
		{`[{"cle":"k","des":[{"nombre":"1","faces":"12"}],"seuil":"10"}]`, 12},
		{`[]`, 1000},
	} {
		p, err := pack.Lire([]byte(`{"format":"cof-dm-pack","version":1,"cle":"essai","titre":"Essai","jets":` + c.jets + `}`))
		if err != nil {
			t.Fatal(err)
		}
		rg, err := NouvellesRegles(p)
		if err != nil {
			t.Fatal(err)
		}
		if rg.critMax != c.haut {
			t.Errorf("%s : borne %d, attendu %d", c.jets, rg.critMax, c.haut)
		}
	}
}

func TestBonusCritDeLaFeuille(t *testing.T) {
	rg := reglesReference.regles(t)
	valeurs := [6]int{10, 10, 10, 10, 10, 10}
	if !modele.CibleBonus("crit") || modele.CibleBonus("crit.x") || !rg.CibleConnue("crit") {
		t.Fatal("« crit » est une cible de bonus connue, sans clé")
	}
	for _, crit := range []int{0, 17} {
		f := feuille(t, entree(valeurs, table{"crit": crit}), 1, rg,
			EffetVoie{Cible: "crit", Valeur: -1, Capacite: "Œil exercé", Voie: "Voie d'essai", RangCapa: 1},
			EffetVoie{Cible: "crit", Valeur: -2, Objet: "Lentille"})
		if f.Crit != crit {
			t.Errorf("la valeur saisie ne change pas : %d, attendu %d", f.Crit, crit)
		}
		if n := f.Valeurs[CleBonusCrit]; n != -3 {
			t.Errorf("somme des bonus « crit » : %d, attendu −3", n)
		}
	}
	if f := feuille(t, entree(valeurs, table{}), 1, rg); f.Valeurs[CleBonusCrit] != 0 {
		t.Error("sans bonus, rien n'est noté")
	}
}
