package combat

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/des"
	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// Le combat du lot 5 (d100, défenses opposées, dégâts selon le jet, variantes, sauvegardes, pertes) sur
// les packs inventés d'exemples/. Chiffres calculés à la main.

func reglesExemple(t *testing.T, nom string) *Regles {
	t.Helper()
	raw, err := os.ReadFile("../../exemples/" + nom + ".json")
	if err != nil {
		t.Fatal(err)
	}
	p, err := pack.Lire(raw)
	if err != nil {
		t.Fatal(err)
	}
	rg, err := NouvellesRegles(p)
	if err != nil {
		t.Fatal(err)
	}
	return rg
}

func compagnie(t *testing.T) (st *Etat, a, b *Combattant) {
	t.Helper()
	x, y := De, des.De
	t.Cleanup(func() { De, des.De = x, y })
	De, des.De = func(int) int { return 4 }, func(int) int { return 4 }
	a = DepuisFiche(FicheCombat{Nom: "Ysée", Pv: 20, Valeurs: map[string]int{"comp.lames": 55, "carac.bras": 35, "carac.cran": 40, "carac.carcasse": 35, "v.allant": 9},
		Ressources: map[string]Compteur{"sel": {2, 2}, "aplomb": {3, 8}},
		Attaques:   []fiches.Attaque{{Nom: "Sabre", Type: "lame", Bonus: 55, Dm: "1d10+4"}, {Nom: "Fronde", Type: "trait", Bonus: 40, Dm: "1d6"}},
		Actives:    []CapaciteActive{{Cle: "braises", Nom: "Braises"}}}, "pj", "", "")
	b = DepuisFiche(FicheCombat{Nom: "Garde", Pv: 60, Valeurs: map[string]int{"comp.lames": 45, "comp.bouclier": 30, "comp.pas_de_cote": 62, "v.cuir": 3, "champ.armure": 2, "carac.bras": 35, "carac.carcasse": 50, "v.allant": 5}}, "ennemi", "", "")
	return Nouveau("Au gué", []*Combattant{a, b}, reglesExemple(t, "compagnie")), a, b
}

func TestDefenseOpposee(t *testing.T) {
	st, a, b := compagnie(t)
	frapper := func(nat, opp int, plus func(*Action)) *Resultat {
		t.Helper()
		p := Action{Type: "attaque", Att: a.ID, Cible: b.ID, Mode: "manuel", Nat: &nat, NatOpp: &opp, Act: "G"}
		if plus != nil {
			plus(&p)
		}
		if err := st.Appliquer(p); err != nil {
			t.Fatal(err)
		}
		return st.Resultat
	}
	defense := func(k string) func(*Action) { return func(p *Action) { p.Defense = &k } }
	voir := func(quoi string, r *Resultat, verdict, palier string, final int, zone string) {
		t.Helper()
		f := -1
		if r.Final != nil {
			f = *r.Final
		}
		if r.Verdict != verdict || r.Palier != palier || f != final || r.Localisation != zone {
			t.Errorf("%s : %s, %s, %d DM, « %s » (%s)", quoi, r.Verdict, r.Palier, f, r.Localisation, r.CalcAffiche)
		}
	}
	// marge 5 − 2 = 3 contre 4 − 4 = 0 ; dés doublés 4 × 2 + 4, plus 3 d'écart, moins 5
	r := frapper(22, 40, nil)
	voir("maître coup", r, "crit", "Maître coup", 10, "Bras")
	if d := r.Defense; d == nil || d.Cle != "parade" || d.Gagne || d.Ecart != 3 || r.DmJet != 3 || r.CalcAffiche != "22 = 22 vs seuil 55" {
		t.Errorf("défense par défaut : %+v, %s", d, r.CalcAffiche)
	}
	// réussie, mais la parade fait mieux
	r = frapper(50, 10, nil)
	voir("contrée", r, "miss", "Réussite", -1, "")
	if !r.Contree || !r.Defense.Gagne || r.echecDuDe() || !strings.Contains(st.Log[len(st.Log)-1].T, "contrée") {
		t.Errorf("contrée : %+v", r)
	}
	if err := st.Appliquer(Action{Type: "appliquer_dm", Valeur: []byte("5")}); err == nil {
		t.Error("dégâts d'une attaque contrée")
	}
	voir("égalité à l'attaquant", frapper(50, 40, nil), "hit", "Réussite", 3, "Tête")
	voir("autre défense", frapper(50, 60, defense("esquive")), "hit", "Réussite", 3, "Tête")
	r = frapper(31, 1, defense(""))
	voir("sans défense, l'écart est la marge", r, "hit", "Réussite", 5, "Bras")
	if r.Defense != nil {
		t.Error("aucune défense attendue")
	}
	r = frapper(80, 90, nil)
	voir("ratée", r, "miss", "Échec", -1, "")
	if r.Contree {
		t.Error("une attaque ratée n'est pas contrée")
	}
	// une dépense rejuge l'opposition : relance à 4, marge 5
	if err := st.Appliquer(Action{Type: "depense", Cle: "relance"}); err != nil {
		t.Fatal(err)
	}
	if r = st.Resultat; r.Verdict != "hit" || r.Defense.Ecart != 5-(4-9) {
		t.Errorf("après la relance : %s, écart %d", r.Verdict, r.Defense.Ecart)
	}
	// sans défense prévue par le pack
	voir("trait", frapper(35, 1, func(p *Action) { p.Attaque = 1 }), "hit", "Réussite", 1, "Torse")
	k := "parade"
	for _, i := range []int{0, 1} {
		k := map[int]string{0: "plongeon", 1: k}[i]
		if err := st.Appliquer(Action{Type: "attaque", Att: a.ID, Cible: b.ID, Attaque: i, Mode: "manuel", Nat: ptr(10), Act: "G", Defense: &k}); err == nil {
			t.Errorf("défense « %s » acceptée pour l'attaque %d", k, i)
		}
	}
	// dés réels : la défense aussi se saisit ; ce que donne le jet s'ajoute au total annoncé
	if err := st.Appliquer(Action{Type: "attaque", Att: a.ID, Cible: b.ID, Mode: "reel", Nat: ptr(10), Act: "G"}); err == nil {
		t.Error("jet de défense non saisi accepté")
	}
	frapper(31, 1, func(p *Action) { p.Mode, p.Defense = "reel", new(string) })
	if err := st.Appliquer(Action{Type: "appliquer_dm", Cle: "des", Valeur: []byte("8")}); err != nil {
		t.Fatal(err)
	}
	if r = st.Resultat; *r.Brut != 10 || *r.Final != 5 {
		t.Errorf("dés réels : %d puis %d", *r.Brut, *r.Final)
	}
	// un état qui fait toucher d'office n'oppose rien
	b.Etats["À terre, sonné"] = 0
	r = frapper(80, 1, nil)
	voir("d'office", r, "crit", "Maître coup", 7, "")
	if r.Defense != nil {
		t.Error("une cible sonnée ne se défend pas")
	}
}

func TestVariantesChoisies(t *testing.T) {
	st, a, b := compagnie(t)
	tirer := func(nat int, v []string) *Resultat {
		t.Helper()
		if err := st.Appliquer(Action{Type: "attaque", Att: a.ID, Cible: b.ID, Mode: "manuel", Nat: &nat, Act: "G", Defense: new(string), Variantes: v}); err != nil {
			t.Fatal(err)
		}
		return st.Resultat
	}
	if r := tirer(70, []string{"facile"}); r.Verdict == "miss" || r.Seuil != 75 || !slices.Equal(r.Variantes, []string{"Facile (+20)"}) || !strings.Contains(r.CalcAffiche, "avec Facile") {
		t.Errorf("facile : %+v", r)
	}
	if r := tirer(70, []string{"ardu", "facile"}); r.Verdict != "miss" || r.Seuil != 55 || len(r.Annulees) != 2 || len(r.Variantes) != 0 {
		t.Errorf("s'annulent : %+v", r)
	}
	a.Etats["En surplomb"] = 0
	if r := tirer(70, nil); r.Seuil != 75 || strings.Contains(r.CalcAffiche, "avec") {
		t.Errorf("état seul : %+v", r)
	}
	if r := tirer(70, []string{}); r.Seuil != 55 {
		t.Errorf("le MJ décoche : %+v", r)
	}
	a.Etats["À genoux"] = 0
	if r := tirer(70, nil); r.Seuil != 55 || len(r.Annulees) != 2 {
		t.Errorf("deux états qui s'annulent : %+v", r)
	}
	if err := st.Appliquer(Action{Type: "attaque", Att: a.ID, Cible: b.ID, Mode: "manuel", Nat: ptr(5), Act: "G", Variantes: []string{"inconnue"}}); err == nil {
		t.Error("variante inconnue acceptée")
	}
}

func TestEpreuveOpposeeParLePack(t *testing.T) {
	st, a, b := compagnie(t)
	opposer := func(nat, opp int) *ResultatTest {
		t.Helper()
		if err := st.Appliquer(Action{Type: "test", ID: a.ID, Carac: "bras", Opposant: b.ID, Nat: &nat, NatOpp: &opp}); err != nil {
			t.Fatal(err)
		}
		return st.Test
	}
	if r := opposer(30, 12); r.Reussi || !strings.Contains(r.Explication, "Garde l'emporte") {
		t.Errorf("marge 0 contre 2 : %+v", r)
	}
	if r := opposer(60, 91); !r.Reussi { // les deux ratent : la marge départage
		t.Errorf("marge −3 contre −6 : %+v", r)
	}
	if err := st.Appliquer(Action{Type: "test", ID: a.ID, Carac: "bras", Opposant: b.ID, Nat: ptr(30), NatOpp: ptr(40), Difficulte: 10}); err != nil || st.Test.Difficulte != 0 {
		t.Errorf("la difficulté ne compte pas dans un test opposé : %v", err)
	}
	if err := st.Appliquer(Action{Type: "test", ID: a.ID, Carac: "bras", Nat: ptr(30), Difficulte: 10}); err != nil {
		t.Fatal(err)
	}
	if r := st.Test; !r.Reussi || r.Explication != "Réussite : 30 contre 35." {
		t.Errorf("sous la valeur : %+v", r)
	}
}

func TestSauvegardesEtPertes(t *testing.T) {
	st, a, b := compagnie(t)
	// carcasse 35 et 50, moins 10
	if err := st.Appliquer(Action{Type: "sauvegarde", Cle: "tenir_bon", Cibles: []string{a.ID, b.ID, a.ID}, Difficulte: 10, Saisies: map[string][]int{a.ID: {30}, b.ID: {30}}}); err != nil {
		t.Fatal(err)
	}
	s := st.Serie
	if len(s.Lignes) != 2 || s.Lignes[0].Reussi || !s.Lignes[1].Reussi || *s.Lignes[0].Seuil != 25 {
		t.Fatalf("sauvegarde : %+v", s)
	}
	if n := len(st.Log); !strings.Contains(st.Log[n-2].T, "Ysée") || !strings.Contains(st.Log[n-1].T, "Garde") {
		t.Error("une ligne de journal par combattant")
	}
	perdre := func(nat int, m map[string]string, c *Combattant) error {
		return st.Appliquer(Action{Type: "perte", Cle: "terreur", ID: c.ID, Montants: m, Saisies: map[string][]int{c.ID: {nat}}})
	}
	m := map[string]string{"reussite": "0", "echec": "1d6-3", "deroute": "1d10"}
	for _, x := range []struct{ nat, perdu, reste int }{{40, 0, 3}, {60, 1, 2}, {98, 2, 0}, {98, 0, 0}} { // 4 − 3, puis 4 borné à ce qui reste
		if err := perdre(x.nat, m, a); err != nil {
			t.Fatal(err)
		}
		if l := st.Serie.Lignes[0]; l.Perdu != x.perdu || l.Reste != x.reste || a.Ressources["aplomb"].Actuel != x.reste {
			t.Fatalf("%d : %+v", x.nat, l)
		}
	}
	for nom, err := range map[string]error{
		"sans la ressource": perdre(50, m, b), "palier inconnu": perdre(50, map[string]string{"panique": "1"}, a), "formule": perdre(50, map[string]string{"echec": "beaucoup"}, a),
		"perte inconnue":      st.Appliquer(Action{Type: "perte", Cle: "ennui", ID: a.ID}),
		"sauvegarde inconnue": st.Appliquer(Action{Type: "sauvegarde", Cle: "ennui", ID: a.ID}),
		"personne":            st.Appliquer(Action{Type: "sauvegarde", Cle: "tenir_bon"}),
		"dépense":             st.Appliquer(Action{Type: "depense", Sur: "sauvegarde", ID: a.ID}),
	} {
		if err == nil {
			t.Errorf("%s : accepté", nom)
		}
	}
	if x, _ := json.Marshal(LigneSerie{}); !strings.Contains(string(x), `"reste":0`) {
		t.Error("ce qui reste doit partir même à 0")
	}
	// dégâts sans jet : seul le cuir protège
	dm := "10"
	if err := st.Appliquer(Action{Type: "capacite", ID: a.ID, Cible: b.ID, Capacite: "braises", Dm: &dm}); err != nil {
		t.Fatal(err)
	}
	if b.Pv != 53 {
		t.Errorf("réduction sans jet : %d PV", b.Pv)
	}
	// une ressource perdue mais que le pack ne met pas dans combat.ressources est suivie quand même
	if rg := reglesExemple(t, "veilleurs"); !slices.Contains(rg.Ressources(), "calme") || slices.Contains(rg.Pack.Combat.Ressources, "calme") {
		t.Errorf("ressources suivies : %v", rg.Ressources())
	}
}

// Une perte de vie : prise sur les PV, elle peut faire tomber ; le MJ décoche ce que donne un état.
func TestPerteDeVie(t *testing.T) {
	raw, err := os.ReadFile("../../exemples/compagnie.json")
	if err != nil {
		t.Fatal(err)
	}
	p, err := pack.Lire([]byte(strings.Replace(string(raw), `{"cle": "terreur",`, `{"cle": "saignee", "nom": "Saignée", "ressource": "entrain", "jet": "degres", "valeur": "carac.carcasse"}, {"cle": "terreur",`, 1)))
	if err != nil {
		t.Fatal(err)
	}
	st, a, _ := compagnie(t)
	if st.rg, err = NouvellesRegles(p); err != nil {
		t.Fatal(err)
	}
	saigner := func(m string, v []string) LigneSerie {
		t.Helper()
		if err := st.Appliquer(Action{Type: "perte", Cle: "saignee", ID: a.ID, Montants: map[string]string{"echec": m}, Variantes: v, Saisies: map[string][]int{a.ID: {50}}}); err != nil {
			t.Fatal(err)
		}
		return st.Serie.Lignes[0]
	}
	if l := saigner("6", nil); l.Perdu != 6 || l.Reste != 14 || a.Pv != 14 {
		t.Fatalf("50 contre 35 : %+v, %d PV", l, a.Pv)
	}
	a.Etats["En surplomb"] = 0 // +20 : 50 contre 55
	if l := saigner("6", nil); !l.Reussi || a.Pv != 14 {
		t.Fatalf("l'état aide : %+v", l)
	}
	if l := saigner("99", []string{}); l.Reussi || l.Perdu != 14 || l.Reste != 0 || a.Pv != 0 {
		t.Fatalf("l'état décoché, à terre : %+v, %d PV", l, a.Pv)
	}
}

// Une valeur que seul « degats_jet » lit arrive au combat : un monstre peut la donner.
func TestValeurLueParDegatsJet(t *testing.T) {
	raw, err := os.ReadFile("../../exemples/compagnie.json")
	if err != nil {
		t.Fatal(err)
	}
	texte := string(raw)
	for avant, apres := range map[string]string{`"champs": [`: `"champs": [{"cle": "elan_jet", "nom": "Élan", "genre": "nombre"}, `, `"degats_jet": "`: `"degats_jet": "att.champ.elan_jet + `} {
		if !strings.Contains(texte, avant) {
			t.Fatalf("%s n'est plus dans l'exemple", avant)
		}
		texte = strings.Replace(texte, avant, apres, 1)
	}
	p, err := pack.Lire([]byte(texte))
	if err != nil {
		t.Fatal(err)
	}
	rg, err := NouvellesRegles(p)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(rg.valeurs, "champ.elan_jet") {
		t.Errorf("valeurs d'un combattant : %v", rg.valeurs)
	}
}
