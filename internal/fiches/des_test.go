package fiches

import (
	"strings"
	"testing"
)

// Un repos et un niveau lancent plusieurs dés, écrits dans le pack ou pris sur la feuille : un seul total.
func TestPlusieursDes(t *testing.T) {
	rg := essai{Progression: `{"niveau_max":9,"gains":[{"cible":"ressource.pv.max","formule":"de_saisi + 1","de":"2d6"},{"cible":"ressource.pm.max","formule":"de_saisi","de":"champ.dv"}]}`,
		Plus: `{"repos":[{"cle":"halte","nom":"Halte","rend":{"pv":"de_lance"},"de":"3d4"},{"cle":"nuit","nom":"Nuit","rend":{"pv":"de_lance"},"de":"champ.dv"}]}`}.regles(t)
	un, quatre := 1, 4
	neuve := func(dv string) *Feuille {
		f := &Feuille{Champs: map[string]any{"dv": dv}, Ressources: map[string]Ressource{"pv": {Max: 40, Actuel: &un}, "pm": {Max: 4, Actuel: &quatre}}}
		f.Deriver(1, rg)
		return f
	}
	f, lances := neuve("2d8"), 0
	x, err := f.Reposer("halte", nil, func(n int) int { lances++; return n }, 1, rg)
	if err != nil || lances != 3 || x.Jet != 12 || x.De != "3d4" || *f.Ressources["pv"].Actuel != 13 {
		t.Fatalf("halte : %+v %v, %d dés, %v", x, err, lances, f.Ressources["pv"])
	}
	for _, faux := range []int{2, 13} {
		if _, err := f.Reposer("halte", &faux, nil, 1, rg); err == nil || !strings.Contains(err.Error(), "entre 3 et 12") {
			t.Fatalf("%d accepté : %v", faux, err)
		}
	}
	seize := 16
	if x, err = f.Reposer("nuit", &seize, nil, 1, rg); err != nil || x.De != "2d8" || *f.Ressources["pv"].Actuel != 29 {
		t.Fatalf("nuit : %+v %v", x, err)
	}
	if _, err = neuve("").Reposer("nuit", nil, func(int) int { return 1 }, 1, rg); err == nil || !strings.Contains(err.Error(), "choisissez d'abord un dé") {
		t.Fatalf("sans dé : %v", err)
	}
	p := f.Prevoir(2, rg)
	if len(p.Gains) != 2 || p.Gains[0].De != "2d6" || p.Gains[1].De != "2d8" {
		t.Fatalf("prévu : %+v", p.Gains)
	}
	if _, err := f.Monter(2, ChoixMontee{Des: []int{1, 5}}, rg, 1); err == nil || !strings.Contains(err.Error(), "entre 2 et 12") {
		t.Fatalf("1 à 2d6 : %v", err)
	}
	m, err := f.Monter(2, ChoixMontee{Des: []int{9, 5}}, rg, 1)
	if err != nil || m.Gain("pv") != 10 || m.Gain("pm") != 5 {
		t.Fatalf("montée : %+v %v", m, err)
	}
}
