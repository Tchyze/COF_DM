package jets

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/pack"
)

// Un dé inventé : 1 et 2 vides, 3 à 5 une lueur, 6 une lueur et un écho ; et un autre, chiffré.
const desInventes = `"symboles":[{"cle":"lueur","nom":"Lueur"},{"cle":"ombre","nom":"Ombre"},{"cle":"echo","nom":"Écho"}],
 "des":[{"cle":"veille","nom":"Veille","faces":[{"fois":2},{"symboles":{"lueur":1},"fois":3},{"symboles":{"lueur":1,"echo":1}}]},
  {"cle":"brume","nom":"Brume","faces":[{},{"symboles":{"ombre":1},"fois":2},{"symboles":{"ombre":2}}]},
  {"cle":"tiers","nom":"Tiers","faces":[{"valeur":1},{"valeur":2},{"valeur":3}]}]`

func packDe(jets string) (*pack.Pack, *pack.Programmes, error) {
	p := pack.Vide()
	p.Ressources = []pack.Ressource{{Cle: "veine", Nom: "Veine", MaxSais: true}}
	if err := json.Unmarshal([]byte("{"+desInventes+`,"jets":`+jets+"}"), p); err != nil {
		return nil, nil, err
	}
	prog, err := p.Compiler()
	return p, prog, err
}

func unJet(t *testing.T, jet string) *Jet {
	t.Helper()
	p, prog, err := packDe("[" + jet + "]")
	if err != nil {
		t.Fatal(err)
	}
	return Preparer(p, prog)[p.Jets[0].Cle]
}

func textes(r Resultat) string {
	var l []string
	for _, x := range r.Resultats {
		l = append(l, x.Texte)
	}
	return strings.Join(l, ", ")
}

const epreuve = `{"cle":"epreuve","parametres":[{"cle":"obstacles","nom":"Brume","defaut":"2","min":0,"max":8}],
 "des":[{"nombre":"valeur","de":"veille"},{"nombre":"p.obstacles","de":"brume"}],
 "resultats":[{"cle":"lueurs","nom":"Lueurs","negatif":"Ombres","formule":"symb.lueur - symb.ombre"},{"cle":"echos","nom":"Échos","formule":"symb.echo"}],
 "compte":"res.lueurs",
 "paliers":[{"cle":"eclat","si":"res.lueurs >= 3","reussite":true,"rang":2},{"cle":"reussite","si":"res.lueurs > 0","reussite":true,"rang":1},{"cle":"echec","si":"true","reussite":false,"rang":0}],
 "depenses":[{"cle":"fortune","ressource":"veine","genre":"ajouter","montant":{"min":"1","max":"ressource.veine.actuel"},"cout":"montant","valeur":"-montant"},{"cle":"encore","ressource":"veine","genre":"relancer"}]}`

func TestSymboles(t *testing.T) {
	j := unJet(t, epreuve)
	d := Demande{Valeurs: map[string]any{"valeur": 3, "ressource.veine.actuel": 4}}
	fin := file(t, 6, 3, 1, 4, 1)
	r, err := j.Lancer(d)
	fin()
	if err != nil || textes(r) != "Lueurs 0, Échos 1" || r.Verdict.Cle != "echec" || r.Total != 0 || r.Des[0].De != "veille" || r.Des[0].Face != 6 {
		t.Fatalf("%+v %v", r, err)
	}
	// les mêmes faces, touchées une à une
	d.Saisie, d.Parametres = []int{1, 1, 3, 4}, map[string]int{"obstacles": 1}
	r, err = j.Lancer(d)
	if err != nil || textes(r) != "Ombres 1, Échos 0" || r.Total != -1 {
		t.Fatalf("%+v %v", r, err)
	}
	for _, s := range [][]int{{1, 1, 3}, {1, 1, 3, 5}, {1, 1, 3, 4, 1}, {0, 1, 3, 4}} { // ce que les dés ne peuvent pas donner
		d.Saisie = s
		if _, err := j.Lancer(d); err == nil {
			t.Errorf("saisie %v admise", s)
		}
	}
	// une dépense dont on choisit le montant ; le jet rangé puis relu se relance sans rien perdre
	d.Saisie = nil
	data, _ := json.Marshal(r)
	r = Resultat{}
	if err := json.Unmarshal(data, &r); err != nil {
		t.Fatal(err)
	}
	if bas, haut, ok := j.Montants("fortune", d, r); !ok || bas != 1 || haut != 4 {
		t.Fatal(bas, haut, ok)
	}
	d.Montant = 5
	if _, _, err := j.Possible("fortune", d, r); err == nil {
		t.Error("montant trop haut admis")
	}
	fin = file(t, 6, 6, 6, 1)
	r, err = j.Depenser("encore", d, r)
	fin()
	if err != nil || r.Verdict.Cle != "eclat" || textes(r) != "Lueurs 3, Échos 3" {
		t.Fatalf("%+v %v", r, err)
	}
	d.Montant = 3
	if _, cout, err := j.Possible("fortune", d, r); err != nil || cout != 3 {
		t.Fatal(cout, err)
	}
	if r, err = j.Depenser("fortune", d, r); err != nil || r.Total != 0 || r.Ajout != -3 {
		t.Fatalf("%+v %v", r, err)
	}
}

// Le jet attend qu'on choisisse les dés ; les dés gardés seuls explosent, puis tout se juge.
func TestDesAuChoix(t *testing.T) {
	j := unJet(t, `{"cle":"souffle","des":[{"nombre":"valeur","de":"veille","explose":{"si":"symb.echo > 0","mode":"ajoute","quand":"garde"}}],
	 "garder":{"quoi":"choix","nombre":"2"},"compte":"symb.lueur","seuil":"2","paliers":[{"cle":"oui","si":"reussi","reussite":true,"rang":1},{"cle":"non","si":"true","reussite":false,"rang":0}],
	 "depenses":[{"cle":"encore","ressource":"veine","genre":"relancer"}]}`)
	d := Demande{Valeurs: map[string]any{"valeur": 3}}
	fin := file(t, 6, 1, 6)
	r, err := j.Lancer(d)
	fin()
	if err != nil || !r.Attend() || r.AChoisir != 2 || r.Verdict.Cle != "" || len(r.Des) != 3 || r.Des[0].Garde {
		t.Fatalf("%+v %v", r, err)
	}
	if _, _, err := j.Possible("encore", d, r); err == nil {
		t.Error("dépense admise avant le choix")
	}
	if _, err := j.Rejuger(d, r); err == nil {
		t.Error("jugé avant le choix")
	}
	for _, g := range [][]int{{0, 1, 2}, {0, 0}, {3}, {-1}} {
		if _, err := j.Choisir(d, r, g); err == nil {
			t.Errorf("choix %v admis", g)
		}
	}
	data, _ := json.Marshal(r)
	var relu Resultat
	_ = json.Unmarshal(data, &relu)
	fin = file(t, 6, 3) // le dé 0 explose, le nouveau aussi, puis plus rien
	fait, err := j.Choisir(d, relu, []int{0, 1})
	fin()
	if err != nil || fait.Attend() || fait.Total != 3 || fait.Verdict.Cle != "oui" || len(fait.Des) != 5 || fait.Des[2].Garde {
		t.Fatalf("%+v %v", fait, err)
	}
	if r.Des[0].Garde {
		t.Error("le jet d'avant a changé")
	}
	if fait, err = j.Rejuger(d, fait); err != nil || fait.Total != 3 {
		t.Fatalf("%+v %v", fait, err)
	}
	if _, err := j.Choisir(d, fait, nil); err == nil {
		t.Error("choisi deux fois")
	}
	d.Saisie = []int{1} // vrais dés : l'explosion se saisit aussi
	if x, err := j.Choisir(d, r, []int{0}); err != nil || x.Total != 1 {
		t.Fatalf("%+v %v", x, err)
	}
	d.Saisie = []int{}
	if _, err := j.Choisir(d, r, []int{0}); err == nil {
		t.Error("explosion oubliée")
	}
	if x, err := j.Choisir(d, r, nil); err != nil || x.Total != 0 || x.Verdict.Cle != "non" { // ne rien garder
		t.Fatalf("%+v %v", x, err)
	}
}

func TestDesSoustraits(t *testing.T) {
	j := unJet(t, `{"cle":"x","parametres":[{"cle":"genes","nom":"Gênes","min":0,"max":3}],
	 "des":[{"cle":"franc","nombre":"1","faces":"10","relance":{"si":"de == 2","mode":"retranche","max":1}},{"nombre":"p.genes","faces":"4","signe":"moins"}],
	 "modificateur":"1","resultats":[{"cle":"f","nom":"F","formule":"des.franc.total"}]}`)
	fin := file(t, 2, 7, 3, 4)
	r, err := j.Lancer(Demande{Parametres: map[string]int{"genes": 2}})
	fin()
	if err != nil || r.Total != 2-7-3-4+1 || r.Nat != 2 || textes(r) != "F -5" || !r.Des[1].Moins {
		t.Fatalf("%+v %v", r, err)
	}
}

// « des.<clé>.… » distingue deux groupes de mêmes faces ; « compte » lit la somme.
func TestGroupesNommes(t *testing.T) {
	j := unJet(t, `{"cle":"x","des":[{"cle":"a","nombre":"3","faces":"6","garder":{"quoi":"haut","nombre":"2"}},{"cle":"b","nombre":"2","faces":"6"},{"nombre":"1","de":"tiers"}],
	 "resultats":[{"cle":"h","nom":"H","formule":"des.a.haut * 100 + des.a.bas * 10 + des.b.nombre"},{"cle":"t","nom":"T","formule":"des.tiers.total + res.h"}],"compte":"min(brut, 12)"}`)
	fin := file(t, 1, 5, 4, 6, 2, 3)
	r, err := j.Lancer(Demande{})
	fin()
	if err != nil || textes(r) != "H 542, T 545" || r.Total != 12 {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestJetsASymbolesRefuses(t *testing.T) {
	for dit, jet := range map[string]string{
		"dé « nul » inconnu ; ceux du pack : veille, brume, tiers": `{"des":[{"nombre":"1","de":"nul"}],"compte":"1"}`,
		"pas les deux":               `{"des":[{"nombre":"1","de":"tiers","faces":"6"}]}`,
		"formule manquante":          `{"des":[{"nombre":"1"}]}`,
		"dites ce que compte le jet": `{"des":[{"nombre":"1","de":"veille"}]}`,
		"lequel est le plus haut":    `{"des":[{"nombre":"2","de":"veille","garder":{"quoi":"haut","nombre":"1"}}],"compte":"symb.lueur"}`,
		"« chaque » attendu":         `{"des":[{"nombre":"1","de":"tiers"}],"saisie":"total"}`,
		"nom inconnu « nat »":        `{"des":[{"nombre":"1","de":"veille"}],"compte":"nat"}`,
		"nom inconnu « de »":         `{"des":[{"nombre":"1","de":"veille","explose":{"si":"de > 1"}}],"compte":"symb.lueur"}`,
		"nom inconnu « symb.nul »":   `{"des":[{"nombre":"1","de":"veille"}],"compte":"symb.nul"}`,
		"nom inconnu « res.b »":      `{"des":[{"nombre":"1","de":"tiers"}],"resultats":[{"cle":"a","nom":"A","formule":"res.b"},{"cle":"b","nom":"B","formule":"1"}]}`,
		"déjà la clé d'un dé":        `{"des":[{"cle":"veille","nombre":"1","faces":"6"}]}`,
		"en double":                  `{"des":[{"cle":"a","nombre":"1","faces":"6"},{"cle":"a","nombre":"1","faces":"6"}]}`,
		"ne se mêle pas":             `{"des":[{"nombre":"1","faces":"6"},{"nombre":"1","faces":"6","signe":"moins"}],"garder":{"quoi":"haut","nombre":"1"}}`,
		"valeur « choix » inconnue":  `{"des":[{"nombre":"2","faces":"6","garder":{"quoi":"choix","nombre":"1"}}]}`,
		"réservé à « explose »":      `{"des":[{"nombre":"2","faces":"6","relance":{"si":"de == 1","quand":"garde"}}]}`,
		"nom inconnu « montant »":    `{"des":[{"nombre":"2","faces":"6"}],"depenses":[{"cle":"d","ressource":"veine","genre":"relancer","cout":"montant"}]}`,
		"12 entrées au plus":         `{"des":[{"nombre":"2","faces":"6"}],"resultats":[` + strings.TrimSuffix(strings.Repeat(`{"cle":"a","nom":"A","formule":"1"},`, 13), ",") + `]}`,
	} {
		_, _, err := packDe(`[{"cle":"x",` + jet[1:] + `]`)
		if err == nil || !strings.Contains(fmt.Sprint(err), dit) {
			t.Errorf("attendu « %s » : %v", dit, err)
		}
	}
}
