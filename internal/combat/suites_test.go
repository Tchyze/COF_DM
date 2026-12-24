package combat

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/fiches"
)

func deux() (a, c *Combattant) {
	a = &Combattant{ID: "a", Nom: "Ael", Camp: "pj", Pv: 9, PvMax: 9, Etats: map[string]Duree{}, Valeurs: map[string]int{"comp.guet": 10, "carac.acuite": 15, "mod.acuite": 1, "carac.vigueur": 10, "libre.Pêche": 5},
		Ressources: map[string]Compteur{"veine": {1, 3}}}
	c = &Combattant{ID: "c", Nom: "Cor", Camp: "ennemi", Pv: 9, PvMax: 9, Etats: map[string]Duree{}, Valeurs: map[string]int{}, Ressources: map[string]Compteur{"sang_froid": {5, 5}}}
	return a, c
}

func agirOk(t *testing.T, st *Etat, p Action) {
	t.Helper()
	if err := st.Appliquer(p); err != nil {
		t.Fatalf("%+v : %v", p, err)
	}
}

func refuse(t *testing.T, st *Etat, p Action, mot string) {
	t.Helper()
	if err := st.Appliquer(p); err == nil || !strings.Contains(err.Error(), mot) {
		t.Fatalf("%+v : « %s » attendu, reçu %v", p, mot, err)
	}
}

func brut(n int) json.RawMessage { b, _ := json.Marshal(n); return b }

// Un test du pack sur une compétence : symboles, palier, effets aux jauges et à une réserve, table
// proposée, ligne tirée puis validée.
func TestTestDuPack(t *testing.T) {
	a, c := deux()
	st := Nouveau("E", []*Combattant{a, c}, brumesAvec(t, "", ""))
	// guet 10 : deux veilles et une brume
	agirOk(t, st, Action{Type: "test", Test: "talent", ID: "a", Competence: "guet", Des: []int{3, 3, 1}})
	r := st.Test
	if r.Jet.NomCarac != "Guet (Acuité)" || r.Jet.Jet.Lus["valeur"] != 10 || r.Jet.Jet.Lus["carac"] != 15 || r.Jet.Jet.Lus["mod"] != 1 {
		t.Fatalf("lu : %+v", r.Jet)
	}
	t.Logf("%s", st.Log[len(st.Log)-1].T)
	if r.Jet.Palier != "Éclat" || r.Table == nil || r.Table.Cle != "eclats" || len(r.Effets) == 0 || a.Ressources["veine"].Actuel != 1 {
		t.Fatalf("verdict : %+v", r)
	}
	agirOk(t, st, Action{Type: "effets", Sur: "test"})
	if a.Ressources["veine"].Actuel != 2 {
		t.Errorf("veine : %+v", a.Ressources)
	}
	refuse(t, st, Action{Type: "effets", Sur: "test"}, "Rien")
	refuse(t, st, Action{Type: "depense", Sur: "test", Cle: "fortune", Montant: 1}, "déjà")

	six := 6
	agirOk(t, st, Action{Type: "table", Cle: "eclats", ID: "c", Att: "a", Nat: &six, Mode: "reel"})
	if x := st.Tirage; x.Plage != "6 ou plus" || x.Montant != nil || len(x.Effets) != 1 || c.Pv != 9 {
		t.Fatalf("tirage : %+v", x)
	}
	refuse(t, st, Action{Type: "table_appliquer"}, "Saisissez")
	agirOk(t, st, Action{Type: "table_appliquer", Valeur: brut(4)})
	if c.Pv != 5 || c.Ressources["sang_froid"].Actuel != 3 {
		t.Errorf("appliquée : %d %+v", c.Pv, c.Ressources)
	}
	refuse(t, st, Action{Type: "table_appliquer"}, "Aucune")
	quatre := 4
	agirOk(t, st, Action{Type: "table", Cle: "eclats", ID: "c", Nat: &quatre})
	agirOk(t, st, Action{Type: "table_appliquer"})
	if _, ok := c.Etats["Sonné"]; !ok {
		t.Errorf("états : %+v", c.Etats)
	}
	agirOk(t, st, Action{Type: "table", Cle: "meteo", Nat: &six, Divers: 5})
	if x := st.Tirage; x.Suite == nil || x.Suite.Cle != "bruits" {
		t.Errorf("renvoi : %+v", x)
	}
	refuse(t, st, Action{Type: "table", Cle: "nulle"}, "pas cette table")
}

func TestTestDuPackSansFeuille(t *testing.T) {
	a, c := deux()
	st := Nouveau("E", []*Combattant{a, c}, brumesAvec(t, "", ""))
	refuse(t, st, Action{Type: "test", Test: "talent", ID: "c", Competence: "guet", Des: []int{1, 1}}, "saisissez sa valeur")
	agirOk(t, st, Action{Type: "test", Test: "talent", ID: "c", Competence: "guet", Valeur: brut(5), Des: []int{1, 1}})
	agirOk(t, st, Action{Type: "test", Test: "talent", ID: "a", Competence: "Pêche", Des: []int{1, 1}})
	refuse(t, st, Action{Type: "test", Test: "nul", ID: "a", Competence: "guet"}, "pas ce test")
	refuse(t, st, Action{Type: "test", Test: "nerf", ID: "a", Carac: "nulle"}, "caractéristique")
	refuse(t, st, Action{Type: "test", Test: "souffle", ID: "a", Competence: "guet"}, "caractéristique")
}

// Les dés choisis : rien n'est jugé avant le choix.
func TestDesChoisis(t *testing.T) {
	a, c := deux()
	st := Nouveau("E", []*Combattant{a, c}, brumesAvec(t, "", ""))
	agirOk(t, st, Action{Type: "test", Test: "souffle", ID: "a", Competence: "guet", Carac: "vigueur", Difficulte: 1, Des: []int{3, 3, 1}})
	if !st.Test.Jet.Jet.Attend() || st.Test.Effets != nil {
		t.Fatalf("attente : %+v", st.Test)
	}
	refuse(t, st, Action{Type: "choisir", Sur: "test", Garde: []int{0, 1, 2}}, "Gardez")
	refuse(t, st, Action{Type: "choisir", Garde: []int{0}}, "Aucun")
	agirOk(t, st, Action{Type: "choisir", Sur: "test", Garde: []int{0, 1}})
	if st.Test.Jet.Jet.Attend() || st.Test.Jet.Palier == "" {
		t.Errorf("choisi : %+v", st.Test.Jet)
	}
	t.Logf("%s", st.Log[len(st.Log)-1].T)
	refuse(t, st, Action{Type: "test", Test: "souffle", ID: "a", Competence: "guet", Carac: "vigueur", Opposant: "c"}, "opposé")
}

// Une attaque : dés à choisir, puis table de l'arme avant celle du type d'attaque, et effets qui partent
// avec les dégâts.
func TestAttaqueSuites(t *testing.T) {
	rg := brumesAvec(t, `"sortilege", "nom": "Sortilège", "jet": "sous100"`, `"sortilege", "nom": "Sortilège", "jet": "epreuve", "tables": {"eclat": "meteo"}`)
	for arme, veut := range map[string]string{"": "meteo", "bruits": "bruits"} {
		a, c := deux()
		a.Attaques = []fiches.Attaque{{Nom: "Trait", Type: "sortilege", Bonus: 10, Dm: "3"}}
		if arme != "" {
			a.Attaques[0].Tables = map[string]string{"eclat": arme}
		}
		st := Nouveau("E", []*Combattant{a, c}, rg)
		agirOk(t, st, Action{Type: "attaque", Att: "a", Cible: "c", Mode: "manuel", Des: []int{3, 3, 1}})
		r := st.Resultat
		if r.Table == nil || r.Table.Cle != veut {
			t.Fatalf("%s : %+v", veut, r.Table)
		}
		agirOk(t, st, Action{Type: "appliquer_dm", Valeur: brut(*r.Final)})
		if a.Ressources["veine"].Actuel != 2 || !r.EffetsFaits {
			t.Errorf("effets : %+v", a.Ressources)
		}
		refuse(t, st, Action{Type: "effets"}, "Rien")
	}
	choix := brumesAvec(t, `"sortilege", "nom": "Sortilège", "jet": "sous100"`, `"sortilege", "nom": "Sortilège", "jet": "souffle"`)
	a, c := deux()
	a.Attaques = []fiches.Attaque{{Nom: "Trait", Type: "sortilege", Dm: "3"}}
	st := Nouveau("E", []*Combattant{a, c}, choix)
	agirOk(t, st, Action{Type: "attaque", Att: "a", Cible: "c", Mode: "manuel", Des: []int{3, 3, 1}})
	refuse(t, st, Action{Type: "appliquer_dm", Valeur: brut(3)}, "Choisissez")
	agirOk(t, st, Action{Type: "choisir", Garde: []int{0, 1}})
	if st.Resultat.Verdict != "hit" || st.Evts[st.Resultat.Evt-1].V != "hit" {
		t.Errorf("après le choix : %+v", st.Resultat)
	}
	agirOk(t, st, Action{Type: "appliquer_dm", Valeur: brut(3)})
	if c.Pv != 6 {
		t.Errorf("PV %d", c.Pv)
	}
}

// Un écho change la réserve de la table : le combat le demande, il ne la garde pas.
func TestReserveDemandee(t *testing.T) {
	a, _ := deux()
	st := Nouveau("E", []*Combattant{a}, brumesAvec(t, `"symb.echo", "si": "symb.echo > 0"`, `"2"`))
	agirOk(t, st, Action{Type: "test", Test: "talent", ID: "a", Competence: "guet", Des: []int{3, 3, 1}})
	agirOk(t, st, Action{Type: "effets", Sur: "test"})
	if st.Reserves()["presages"] != 2 {
		t.Errorf("réserves : %v", st.Reserves())
	}
	agirOk(t, st, Action{Type: "fermer_test"})
	if len(st.Reserves()) != 0 {
		t.Error("la demande reste d'une action à l'autre")
	}
}

func TestTirerHorsCombat(t *testing.T) {
	huit := 8
	r, saut, err := brumesAvec(t, "", "").Tirer("meteo", 0, &huit)
	if err != nil || saut || r.Texte != "Brume épaisse." || r.Suite == nil || r.agit() {
		t.Fatalf("%+v %v %v", r, saut, err)
	}
	if _, saut, err = brumesAvec(t, `"modificateur": "0"`, `"modificateur": "carac.vigueur"`).Tirer("meteo", 0, &huit); err != nil || !saut {
		t.Errorf("modificateur d'un combattant : %v %v", saut, err)
	}
}
