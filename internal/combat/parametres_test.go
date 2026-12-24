package combat

import (
	"os"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/des"
	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// brumesAvec : le pack inventé « Brumes », dont le texte est changé, lu comme un pack déjà rangé.
func brumesAvec(t *testing.T, avant, apres string) *Regles {
	t.Helper()
	data, err := os.ReadFile("../pack/testdata/brumes.json")
	if err != nil {
		t.Fatal(err)
	}
	if avant != "" && !strings.Contains(string(data), avant) {
		t.Fatalf("« %s » introuvable", avant)
	}
	p, err := pack.LireRange([]byte(strings.ReplaceAll(string(data), avant, apres)))
	if err != nil {
		t.Fatal(err)
	}
	rg, err := NouvellesRegles(p)
	if err != nil {
		t.Fatal(err)
	}
	return rg
}

func sortilege(t *testing.T, rg *Regles, parametres map[string]int, des_ ...int) (*Resultat, error) {
	t.Helper()
	avant := des.De
	defer func() { des.De = avant }()
	des.De = func(int) int {
		if len(des_) == 0 {
			t.Fatal("un dé de trop")
		}
		d := des_[0]
		des_ = des_[1:]
		return d
	}
	a, c := &Combattant{ID: "a", Nom: "Ael", Camp: "pj", Pv: 9, PvMax: 9}, &Combattant{ID: "c", Nom: "Cor", Camp: "ennemi", Pv: 9, PvMax: 9}
	st := Nouveau("E", []*Combattant{a, c}, rg)
	i := 0
	for k := range rg.Pack.Attaques {
		if rg.Pack.Attaques[k].Cle == "sortilege" {
			i = k
		}
	}
	a.Attaques = []fiches.Attaque{{Nom: "Trait", Type: rg.Pack.Attaques[i].Cle, Bonus: 60}}
	err := st.Appliquer(Action{Type: "attaque", Att: "a", Cible: "c", Attaque: 0, Parametres: parametres})
	if err == nil && len(des_) > 0 {
		t.Fatalf("%d dés n'ont pas servi", len(des_))
	}
	return st.Resultat, err
}

// Un pack rangé qui lisait « bonus_des » lance exactement les mêmes dés qu'avant ; corrigé, il lance
// vraiment les dizaines demandées.
func TestParametreDuJetEnCombat(t *testing.T) {
	ancien := brumesAvec(t, "p.des_bonus", "bonus_des")
	r, err := sortilege(t, ancien, nil, 74)
	if err != nil || r.Total != 74 || r.Verdict != "miss" {
		t.Fatalf("pack rangé : %+v %v", r, err)
	}
	rg := brumesAvec(t, "", "")
	if r, err = sortilege(t, rg, nil, 74); err != nil || r.Total != 74 || r.Verdict != "miss" {
		t.Fatalf("sans réglage : %+v %v", r, err)
	}
	if r, err = sortilege(t, rg, map[string]int{"des_bonus": 1}, 74, 2); err != nil || r.Total != 24 || r.Verdict == "miss" {
		t.Fatalf("une dizaine en plus : %+v %v", r, err)
	}
	for _, faux := range []map[string]int{{"des_bonus": 11}, {"des_bonus": -1}, {"autre": 1}} {
		if _, err := sortilege(t, rg, faux, 74, 2, 2); err == nil {
			t.Errorf("réglage %v accepté", faux)
		}
	}
}
