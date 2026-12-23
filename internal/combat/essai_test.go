package combat

import (
	"encoding/json"
	"testing"

	"github.com/Tchyze/cof_dm/internal/pack"
)

// Règles d'essai, inventées pour les tests : aucun état, aucune valeur ne vient d'un livre.
const etatsEssai = `[
  {"cle":"fourbu","nom":"Fourbu","jets":{"attaque":{"faces_max":10},"test":{"faces_max":10}}},
  {"cle":"ebloui","nom":"Ébloui","bonus":[{"cible":"v.att_contact","valeur":"-4"},{"cible":"v.att_magie","valeur":"-4"},
   {"cible":"v.att_distance","valeur":"-9"},{"cible":"v.defense","valeur":"-3"},{"cible":"v.initiative","valeur":"-6"}]},
  {"cle":"sonne","nom":"Sonné","bonus":[{"cible":"v.defense","valeur":"-3"}],"bloque":true},
  {"cle":"englue","nom":"Englué","jets":{"attaque":{"faces_max":10},"test":{"faces_max":10}}},
  {"cle":"petrifie","nom":"Pétrifié","bloque":true,"critique_automatique":true},
  {"cle":"pataud","nom":"Pataud","une_action":true},
  {"cle":"bouscule","nom":"Bousculé","bonus":[{"cible":"v.att_contact","valeur":"-4"},{"cible":"v.att_magie","valeur":"-4"},
   {"cible":"v.att_distance","valeur":"-4"},{"cible":"v.defense","valeur":"-3"}]},
  {"cle":"ahuri","nom":"Ahuri","bonus":[{"cible":"v.defense","valeur":"-3"}],"bloque":true,"fin":"round"},
  {"cle":"en_garde","nom":"En garde","bonus":[{"cible":"v.defense","valeur":"1"}],"fin":"tour","action":"attaque"},
  {"cle":"retranche","nom":"Retranché","bonus":[{"cible":"v.defense","valeur":"3"}],"fin":"tour","action":"limitee"}]`

// essai : un critique double, un point de chance vaut 7.
var essai = reglesDuPack(func(p *pack.Pack) {
	p.Combat.Etats = nil
	if err := json.Unmarshal([]byte(etatsEssai), &p.Combat.Etats); err != nil {
		panic(err)
	}
	p.Parcours = nil
	for i := range p.Jets {
		p.Jets[i].Depenses[0].Valeur = "7"
		for _, x := range p.Jets[i].Paliers {
			if x.Degats != nil {
				x.Degats.Facteur = 2
			}
		}
	}
})

// Sans règles, le combat reste jouable : initiative, PV, attaque contre la DEF, dégâts, états
// libres sans effet. Ni critique, ni échec automatique, ni point de chance, ni budget d'actions.
func TestCombatMinimal(t *testing.T) {
	pj := depuis(F{Nom: "Krush", Init: 11, Defense: 16, Pv: 16, Pc: 2}, "pj", "", "")
	orc := depuis(F{Nom: "Orc", Init: 10, Defense: 14, Pv: 12, Rd: 2}, "ennemi", "", "")
	st := Nouveau("Minimal", []*Combattant{pj, orc}, nil)
	ancien := De
	De = func(int) int { return 4 }
	defer func() { De = ancien }()
	att := func(nat int, dm string) *Resultat {
		t.Helper()
		if err := st.Appliquer(Action{Type: "attaque", Att: pj.ID, Cible: orc.ID, Attaque: -1, Mode: "manuel", Nat: ptr(nat), Divers: 4, Dm: &dm}); err != nil {
			t.Fatal(err)
		}
		return st.Resultat
	}
	// plusieurs attaques dans le même tour : pas de budget d'actions
	if r := att(20, "1d8+3"); r.Verdict != "hit" || *r.Brut != 7 || *r.Final != 5 {
		t.Fatalf("le maximum du dé n'est qu'une réussite, sans dégâts multipliés : %+v", r)
	}
	if r := att(1, "1d8"); r.Verdict != "miss" { // 1 + 4 < 14 : raté par le total, pas par le dé
		t.Fatalf("1 naturel : %+v", r)
	}
	orc.Valeurs["v.defense"] = 5
	if r := att(1, "1d8"); r.Verdict != "hit" {
		t.Fatalf("sans règles, un 1 naturel qui atteint la DEF touche : %+v", r)
	}
	if err := st.Appliquer(Action{Type: "depense"}); err == nil {
		t.Fatal("point de chance accepté sans règles")
	}
	// un état libre se pose et se retire, sans effet
	if err := st.Appliquer(Action{Type: "etat", ID: orc.ID, Etat: "  En   feu ", Duree: 2}); err != nil {
		t.Fatal(err)
	}
	if orc.Etats["En feu"] != 2 || st.InitEffective(orc) != 10 {
		t.Fatalf("état libre : %v", orc.Etats)
	}
	if err := st.Appliquer(Action{Type: "etat", ID: orc.ID, Etat: ""}); err == nil {
		t.Fatal("état sans nom accepté")
	}
	if err := st.Appliquer(Action{Type: "defense", Etat: "En garde"}); err == nil {
		t.Fatal("posture défensive acceptée sans règles")
	}
	if err := st.Appliquer(Action{Type: "retirer_etat", ID: orc.ID, Etat: "En feu"}); err != nil || len(orc.Etats) != 0 {
		t.Fatalf("retrait : %v %v", err, orc.Etats)
	}
	// un test de caractéristique : ni réussite ni échec critique
	if err := st.Appliquer(Action{Type: "test", ID: pj.ID, Carac: "for", Difficulte: 15, Nat: ptr(20)}); err != nil || !st.Test.Reussi || st.Test.Jet.Critique != "" {
		t.Fatalf("test : %v %+v", err, st.Test)
	}
}
