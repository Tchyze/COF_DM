package combat

import (
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// « Critique sur » : 0 part du maximum du dé lancé, un bonus « crit » s'y ajoute, le résultat reste
// entre 2 et ce maximum. Règles et fiches inventées.
func TestCritiqueSurDeLaFeuille(t *testing.T) {
	for _, faces := range []string{"20", "100"} {
		rg := reglesDuPack(func(p *pack.Pack) {
			for i := range p.Jets {
				if p.Jets[i].Cle == "attaque" {
					p.Jets[i].Des[0].Faces = faces
					for k := range p.Jets[i].Paliers {
						p.Jets[i].Paliers[k].Si = strings.ReplaceAll(p.Jets[i].Paliers[k].Si, "faces == 20", "faces == "+faces)
					}
				}
			}
		})
		max := map[string]int{"20": 20, "100": 100}[faces]
		cas := []struct {
			nom         string
			crit, bonus int
			nat         int
			critique    bool
		}{
			{"0 : le maximum du dé", 0, 0, max, true},
			{"0 : pas sous le maximum", 0, 0, max - 1, false},
			{"0 et −1 : maximum moins un", 0, -1, max - 1, true},
			{"0 et −1 : pas moins", 0, -1, max - 2, false},
			{"0 et +3 : jamais au-delà du maximum", 0, 3, max, true},
			{"0 et −1000 : jamais sous 2", 0, -1000, 2, true},
			{"valeur saisie 18 et −1", 18, -1, 17, true},
			{"valeur saisie 18 sans bonus", 18, 0, 17, false},
			{"valeur saisie 18 +1", 18, 1, 19, true},
		}
		for _, c := range cas {
			pj := depuis(F{Nom: "Krush", Init: 11, Defense: 1, Pv: 16, Crit: c.crit, BonusCrit: c.bonus,
				Attaques: []fiches.Attaque{{Nom: "Épée", Type: "contact", Bonus: 0, Dm: "1d8"}}}, "pj", "", "")
			orc := depuis(F{Nom: "Orc", Init: 10, Defense: 1, Pv: 99}, "ennemi", "", "")
			st := Nouveau("Duel", []*Combattant{pj, orc}, rg)
			if r := attaque(t, st, pj, orc, 0, c.nat); (r.Verdict == "crit") != c.critique {
				t.Errorf("d%s, %s, dé à %d : verdict %q", faces, c.nom, c.nat, r.Verdict)
			}
		}
	}
}
