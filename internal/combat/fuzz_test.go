package combat

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"runtime/debug"
	"slices"
	"testing"

	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// TestActionsAleatoires enchaîne des milliers d'actions comme pendant une vraie partie :
// aucune ne doit faire planter le moteur, et l'état doit rester cohérent et sérialisable.
func TestActionsAleatoires(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	monstre := F{Nom: "Brigand", Init: 12, Defense: 13, Pv: 9, Attaques: []fiches.Attaque{{Nom: "Gourdin", Type: "contact", Bonus: 2, Dm: "1d6+1"}}}
	pj := F{Nom: "Sana", Init: 17, Defense: 15, Pv: 10, Pc: 3, Crit: 19, Pm: 4, PmMax: 6, Attaques: []fiches.Attaque{{Nom: "Dague", Type: "contact", Bonus: 1, Dm: "1d4+1"}}}
	types := []string{"suivant", "precedent", "trier", "deplacer", "ajouter", "retirer", "modifier", "pv", "attaque",
		"appliquer_dm", "ignorer_dm", "etat", "retirer_etat", "action_utilisee", "terminer", "rouvrir", "vider_journal", "ressource", "depense", "usage"}
	etats := []string{"Inconnu", ""}
	for _, e := range essai.Pack.Combat.Etats {
		etats = append(etats, e.Nom)
	}
	for partie := range 300 {
		st := Nouveau("Fuzz", append(groupe(monstre, 3, "ennemi", "monstre", nil), depuis(pj, "pj", "", "pj")), essai)
		for n := range 200 {
			ids := append([]string{"", "zzz"}, st.Ordre...)
			id := func() string { return ids[r.IntN(len(ids))] }
			nat := r.IntN(23) - 1
			dm := []string{"", "1d6", "abc", "2d8+3"}[r.IntN(4)]
			val, _ := json.Marshal([]any{r.IntN(15) - 2, true, false}[r.IntN(3)])
			a := Action{Type: types[r.IntN(len(types))], ID: id(), Att: id(), Cible: id(), Sens: []string{"haut", "bas", "degats", "soins"}[r.IntN(4)],
				Attaque: r.IntN(4) - 1, Mode: []string{"auto", "manuel"}[r.IntN(2)], Divers: r.IntN(5) - 2,
				Valeur: val, Etat: etats[r.IntN(len(etats))], Duree: r.IntN(4), Cle: []string{"A", "M", "L", "X"}[r.IntN(4)],
				Qte: r.IntN(4), Kind: []string{"monstre", "pj", ""}[r.IntN(3)], Camp: []string{"", "pj", "allie", "ennemi"}[r.IntN(4)],
				Cout: map[string]int{"pm": r.IntN(5) - 1}}
			if a.Type == "ressource" {
				a.Cle = []string{"pm", "pc", "or"}[r.IntN(3)]
				a.Sens = []string{"depense", "gain"}[r.IntN(2)]
			}
			if r.IntN(2) == 0 {
				a.Nat = &nat
			}
			if r.IntN(2) == 0 {
				a.Dm = &dm
			}
			if a.Type == "ajouter" && r.IntN(4) > 0 {
				a.Fiche = monstre.fiche()
			}
			if a.Type == "modifier" {
				a.Champs = map[string]json.RawMessage{"pv": json.RawMessage(fmt.Sprint(r.IntN(20) - 5)), "valeurs": json.RawMessage(`{"v.initiative":15}`), "nom": json.RawMessage(`"X"`)}
			}
			func() {
				defer func() {
					if e := recover(); e != nil {
						b, _ := json.Marshal(a)
						t.Fatalf("partie %d, action %d %s : panique %v\n%s\n%s", partie, n, b, e, debug.Stack(), mustJSON(st))
					}
				}()
				_ = st.Appliquer(a)
			}()
			if st.Tour < 0 || (len(st.Ordre) > 0 && st.Tour >= len(st.Ordre)) {
				t.Fatalf("tour hors limites : %d / %d après %s", st.Tour, len(st.Ordre), a.Type)
			}
			for _, c := range st.Cbts {
				if c.res("pm").Actuel < 0 || c.res("pm").Actuel > c.res("pm").Max {
					t.Fatalf("PM hors bornes après %s : %d / %d", a.Type, c.res("pm").Actuel, c.res("pm").Max)
				}
			}
			if len(st.Ordre) != len(st.Cbts) {
				t.Fatalf("ordre et combattants désynchronisés après %s", a.Type)
			}
			var copie Etat
			if err := json.Unmarshal([]byte(mustJSON(st)), &copie); err != nil {
				t.Fatalf("état non relisible après %s : %v", a.Type, err)
			}
		}
	}
}

// TestActionsZoneAleatoires : de même avec les zones : capacités et attaques, vrais dés, saisies par cible,
// dépenses, application et combattants qui partent. Une action refusée ne change rien.
func TestActionsZoneAleatoires(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	rg := reglesZone("des")
	types := []string{"attaque", "attaque", "capacite", "capacite", "depense", "depense", "appliquer_dm", "appliquer_dm", "ignorer_dm", "suivant", "retirer", "etat", "sauvegarde"}
	hasard := func(l ...string) string { return l[r.IntN(len(l))] }
	des := func() []int {
		if r.IntN(3) == 0 {
			return nil
		}
		return []int{r.IntN(22)}
	}
	for partie := range 200 {
		_, m, a, b := sceneZone(t, "des", zn(hasard("", "commun"), hasard("", "chaque"), r.IntN(4)), 0)
		if partie%2 == 0 {
			avecSauvegarde(m.Attaques[0].Zone, hasard("10", "10 + att.niveau"), hasard("", "tenace", "amorti"))
		}
		act := &pack.Action{Degats: "1d6", Zone: avecSauvegarde(zn("", hasard("", "chaque"), 0), "10", hasard("", "tenace"))}
		a.Actives = []CapaciteActive{{Cle: "v_1", Nom: "Onde", Action: act}}
		a.Ressources["pc"] = Compteur{Actuel: 20, Max: 20}
		a.Attaques = []fiches.Attaque{{Nom: "Gerbe", Type: "arme", Dm: hasard("2d6", "", "x")}}
		st := Nouveau("Fuzz", []*Combattant{m, a, b}, rg)
		for n := range 100 {
			ids := append([]string{"zzz"}, st.Ordre...)
			id := func() string { return ids[r.IntN(len(ids))] }
			cibles := []string{id(), id(), id()}[:r.IntN(4)]
			nat := r.IntN(23) - 1
			dm := hasard("", "1d6", "abc", "2d8+3")
			p := Action{Type: hasard(types...), ID: id(), Att: id(), Cible: hasard("", id()), Cibles: cibles, Act: "G", Capacite: hasard("", "v_1"),
				Mode: hasard("", "manuel", "reel"), Sur: hasard("", "zone", "sauvegarde", "test"), Cle: hasard("", "plus", "des"),
				OppAuto: r.IntN(2) == 0, Etat: hasard("", "Gris"), Soin: hasard("", "", "1d4")}
			if r.IntN(2) == 0 {
				p.Nat = &nat
			}
			if r.IntN(2) == 0 {
				p.Dm = &dm
			}
			if r.IntN(2) == 0 {
				p.Valeurs = des()
			}
			if r.IntN(3) == 0 {
				x := id()
				montant := r.IntN(12) - 2
				p.Saisies = map[string][]int{x: des()}
				p.ParCible = map[string]SaisieCible{x: {Nat: &nat, DesOpp: des(), Valeurs: des()}}
				if r.IntN(2) == 0 {
					p.ParCible = map[string]SaisieCible{x: {Montant: &montant}}
				}
			}
			avant := mustJSON(st)
			func() {
				defer func() {
					if e := recover(); e != nil {
						t.Fatalf("partie %d, action %d %s : panique %v\n%s\n%s", partie, n, mustJSON(p), e, debug.Stack(), avant)
					}
				}()
				zone := st.Zone != nil && (p.Type == "depense" || p.Type == "appliquer_dm") || (p.Type == "attaque" || p.Type == "capacite") && len(slices.Compact(slices.Clone(cibles))) > 1
				if err := st.Appliquer(p); err != nil && zone && mustJSON(st) != avant {
					t.Fatalf("partie %d, action %d %s refusée (%v) mais l'état a changé\n%s\n%s", partie, n, mustJSON(p), err, avant, mustJSON(st))
				}
			}()
			var copie Etat
			if err := json.Unmarshal([]byte(mustJSON(st)), &copie); err != nil {
				t.Fatalf("état non relisible après %s : %v", p.Type, err)
			}
			for _, c := range st.Cbts {
				if c.Pv < 0 || c.Pv > c.PvMax || c.res("pc").Actuel < 0 {
					t.Fatalf("hors bornes après %s : %s", p.Type, mustJSON(c))
				}
			}
		}
	}
}

func mustJSON(v any) string { b, _ := json.Marshal(v); return string(b) }
