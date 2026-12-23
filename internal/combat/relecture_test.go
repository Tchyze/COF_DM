package combat

import (
	"slices"
	"testing"

	"github.com/Tchyze/cof_dm/internal/pack"
)

// Payer un coût en vie peut faire tomber : le bilan le retient.
func TestPayerDeSaVie(t *testing.T) {
	st := &Etat{rg: reglesDuPack(nil), Cbts: map[string]*Combattant{"a": {ID: "a", Nom: "Nel", Camp: "pj", Pv: 3, PvMax: 9}}, Ordre: []string{"a"}, Round: 1}
	st.payer(st.Cbts["a"], map[string]int{st.rg.vie: 3})
	if st.Cbts["a"].Pv != 0 || !slices.ContainsFunc(st.Evts, func(e Evenement) bool { return e.T == "ko" }) {
		t.Fatalf("vie %d, événements %+v", st.Cbts["a"].Pv, st.Evts)
	}
}

// Sans « camp » dans les égalités, un ennemi entre deux PJ ne fait pas boucler l'ordre.
func TestEgalitesSansBoucle(t *testing.T) {
	rg := reglesDuPack(nil)
	c := *rg.Pack.Combat
	c.Egalite = slices.DeleteFunc(slices.Clone(c.Egalite), func(x string) bool { return x == "camp" })
	p := *rg.Pack
	p.Combat = &c
	r, err := compiler(&p)
	if err != nil {
		t.Fatal(err)
	}
	st := &Etat{rg: r}
	n := func(nom, camp string, sag int) *Combattant {
		return &Combattant{ID: nom, Nom: nom, Camp: camp, Valeurs: map[string]int{"carac.sag": sag}}
	}
	z, a, m := n("Z", "pj", 10), n("A", "pj", 5), n("M", "ennemi", 0)
	if !st.avant(z, a) || !st.avant(a, m) || !st.avant(z, m) || st.avant(m, z) {
		t.Fatal("ordre incohérent")
	}
}

// Un pack sans combat dont les valeurs ne vont pas au mini-pack : il le dit, et l'écran aussi.
func TestSansCombat(t *testing.T) {
	sans := reglesDuPack(func(p *pack.Pack) {
		p.Combat = nil
		for i := range p.Attaques {
			p.Attaques[i].Contre = "" // sans cible, pas de combat minimal
		}
	})
	if reglesDuPack(nil).SansCombat() || !sans.SansCombat() || sans.Vue().Regles {
		t.Fatal("combat absent mal annoncé")
	}
}
