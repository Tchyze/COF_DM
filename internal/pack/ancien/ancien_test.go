package ancien

import "testing"

func TestEtats(t *testing.T) {
	c := &Combat{De: 12, Etats: []EtatCombat{{Nom: "Ébloui", Att: -4, De: 8}, {Nom: "Retranché", Def: 3, Action: "L"}}}
	if c.DeNormal() != 12 || !c.Connu("Ébloui") || c.Etat("Ébloui").De != 8 || c.Etat("Retranché").Action != "L" || c.Rang("Retranché") != 1 {
		t.Fatalf("états : %+v", c.Etats)
	}
	// un état que le pack ne décrit pas n'a aucun effet et vient après les autres
	if e := c.Etat("Trempé"); c.Connu("Trempé") || e.Def != 0 || e.Bloque || c.Rang("Trempé") != 2 {
		t.Fatalf("état libre : %+v", e)
	}
	var sans *Combat
	if sans.DeNormal() != 20 || sans.Connu("Ébloui") || sans.Etat("Ébloui").Att != 0 || sans.Rang("x") != 0 {
		t.Fatal("combat sans pack")
	}
}
