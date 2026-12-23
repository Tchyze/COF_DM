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

// Opposition : l'échec naturel fait perdre des deux côtés ; s'il est double, les totaux départagent.
func TestOppositionEchecNaturel(t *testing.T) {
	for _, x := range []struct {
		id, contre  string
		nat, natOpp int
		reussi      bool
	}{
		{"Rat", "Brute", 4, 1, true},   // 4 − 3 = 1 contre 1 + 4 = 5
		{"Brute", "Rat", 1, 4, false},  // 5 contre 1
		{"Brute", "Rat", 1, 1, true},   // 5 contre −2
		{"Rat", "Brute", 1, 1, false},  // −2 contre 5
		{"Aldo", "Aldo2", 1, 1, false}, // égalité : le défenseur
	} {
		l := troupe("Aldo", "Brute", "Rat")
		double := *l[0]
		double.ID, double.Nom = "Aldo2", "Aldo2"
		st := &Etat{rg: reglesReference(), Cbts: map[string]*Combattant{"Aldo2": &double}, Round: 1}
		for _, c := range l {
			st.Cbts[c.ID] = c
		}
		nat, opp := x.nat, x.natOpp
		if err := st.test(Action{ID: x.id, Opposant: x.contre, Carac: "for", Nat: &nat, NatOpp: &opp}); err != nil {
			t.Fatal(err)
		}
		if st.Test.Reussi != x.reussi {
			t.Errorf("%s (%d) contre %s (%d) : %v, %s", x.id, nat, x.contre, opp, st.Test.Reussi, st.Test.Explication)
		}
	}
}
