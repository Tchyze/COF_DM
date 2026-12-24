package combat

import (
	"encoding/json"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/des"
	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// Effets de zone (projet 20). Tout est inventé. Les dés sont ceux que le test annonce ; chiffres calculés
// à la main.

func reglesZone(sur string) *Regles {
	return reglesDuPack(func(p *pack.Pack) {
		p.Jets = append(p.Jets,
			pack.Jet{Cle: "vise", Des: []pack.De{{Nombre: "1", Faces: "20"}}, Seuil: "defense", Sens: "au_moins",
				Opposition: &pack.Opposition{Jet: "tient", Compare: []string{"marge"}},
				Paliers: []pack.Palier{{Cle: "fort", Nom: "Fort", Si: "reussi && marge >= 8", Reussite: true, Rang: 2, Degats: &pack.Degats{Facteur: 2, Sur: sur}},
					{Cle: "touche", Nom: "Touche", Si: "reussi", Reussite: true, Rang: 1}, {Cle: "rate", Si: "true"}},
				Depenses: []pack.Depense{{Cle: "plus", Nom: "Élan", Ressource: "pc", Genre: "ajouter", Valeur: "5"}}},
			pack.Jet{Cle: "tient", Des: []pack.De{{Nombre: "1", Faces: "20"}}, Seuil: "valeur", Sens: "au_moins"},
			pack.Jet{Cle: "sauve", Des: []pack.De{{Nombre: "1", Faces: "20"}}, Modificateur: "bonus + divers", Seuil: "difficulte", Sens: "au_moins",
				Depenses: []pack.Depense{{Cle: "plus", Nom: "Élan", Ressource: "pc", Genre: "ajouter", Valeur: "5"}}})
		p.Attaques = []pack.Attaque{{Cle: "arme", Nom: "Arme", Jet: "vise", Contre: "cible.v.defense"}}
		p.Combat.TypesDegats = []pack.TypeDegats{{Cle: "sel", Nom: "Sel"}}
		p.Combat.ModesDegats = []pack.ModeDegats{{Cle: "amorti", Nom: "Amorti", Formule: "degats - valeur"},
			{Cle: "tenace", Nom: "Tenace", Formule: "div(degats, 2)"}}
		p.Combat.Reduction = "max(0, degats - 1)"
		p.Combat.ReductionSansJet = "max(0, degats - 2)"
		p.Combat.Sauvegardes = []pack.Sauvegarde{{Cle: "plonger", Nom: "Plonger", Jet: "sauve", Bonus: "carac.sag"}}
		p.Combat.Etats = append(p.Combat.Etats, pack.Etat{Cle: "fige", Nom: "Figé", CritiqueAuto: true})
	})
}

// desZone : les dés tombent dans l'ordre donné ; ensuite toujours 4.
func desZone(t *testing.T, l ...int) *[]int {
	t.Helper()
	reste := slices.Clone(l)
	x, y := De, des.De
	t.Cleanup(func() { De, des.De = x, y })
	f := func(int) int {
		if len(reste) == 0 {
			return 4
		}
		n := reste[0]
		reste = reste[1:]
		return n
	}
	De, des.De = f, f
	return &reste
}

func zn(jet, degats string, max int) *modele.Zone {
	z := &modele.Zone{Jet: jet, Degats: degats}
	if max > 0 {
		z.CiblesMax = &max
	}
	return z
}

func avecSauvegarde(z *modele.Zone, difficulte, si string) *modele.Zone {
	z.Sauvegarde, z.Difficulte, z.SiReussie = "plonger", difficulte, si
	return z
}

// sceneZone : un monstre qui souffle (bonus sans effet : le jet se compare au dé), et deux PJ, A (défense 5)
// et B (défense 15), puis les autres demandés.
func sceneZone(t *testing.T, sur string, zone *modele.Zone, autres int) (*Etat, *Combattant, *Combattant, *Combattant) {
	t.Helper()
	m := DepuisFiche(FicheCombat{Nom: "Brasier", Pv: 90, Valeurs: map[string]int{"v.defense": 10, "v.initiative": 30},
		Attaques: []fiches.Attaque{{Nom: "Souffle", Type: "arme", Dm: "2d6+1", Zone: zone}}}, "ennemi", "", "")
	a := depuis(F{Nom: "A", Init: 2, Defense: 5, Pv: 50, Pc: 2, ID: 1}, "pj", "", "pj")
	b := depuis(F{Nom: "B", Init: 1, Defense: 15, Pv: 50, Pc: 2, ID: 2}, "pj", "", "pj")
	l := []*Combattant{m, a, b}
	for range autres {
		l = append(l, depuis(F{Nom: "X", Init: 1, Defense: 5, Pv: 9}, "allie", "", ""))
	}
	return Nouveau("Zone", l, reglesZone(sur)), m, a, b
}

func souffler(m *Combattant, plus func(*Action), cibles ...*Combattant) Action {
	p := Action{Type: "attaque", Att: m.ID, Act: "G"}
	for _, c := range cibles {
		p.Cibles = append(p.Cibles, c.ID)
	}
	if plus != nil {
		plus(&p)
	}
	return p
}

func faire(t *testing.T, st *Etat, p Action) {
	t.Helper()
	if err := st.Appliquer(p); err != nil {
		t.Fatal(err)
	}
}

func voirLigne(t *testing.T, quoi string, st *Etat, c *Combattant, verdict string, final int) {
	t.Helper()
	l := st.Zone.ligne(c.ID)
	n := -1
	if l.Final != nil {
		n = *l.Final
	}
	if l.Verdict != verdict || n != final {
		t.Errorf("%s, %s : %s %d (attendu %s %d) %s", quoi, c.Nom, l.Verdict, n, verdict, final, mustJSON(l.DegatsParts))
	}
}

// Commun : un seul d20 et les mêmes dés de dégâts ; le critique d'une cible n'est pas celui de l'autre.
// d20 16 : A (5) marge 11, Fort ; B (15) marge 1, Touche. 2d6 : 3 et 5, +1 = 9 (B : 9-1 = 8) ; pour A,
// total ×2 = 18-1 = 17 ; dés ×2 : 8×2+1 = 17-1 = 16 ; au maximum ×2 : 12×2+1 = 25-1 = 24.
func TestZoneCommun(t *testing.T) {
	for _, x := range []struct {
		sur string
		a   int
	}{{"total", 17}, {"des", 16}, {"max", 24}} {
		reste := desZone(t, 16, 3, 5)
		st, m, a, b := sceneZone(t, x.sur, zn("commun", "", 0), 0)
		faire(t, st, souffler(m, nil, a, b))
		if len(*reste) != 0 || st.Zone.Jet != "commun" || st.Zone.Degats != "commun" || st.Resultat != nil {
			t.Fatalf("%s : reste %v, %s", x.sur, *reste, mustJSON(st.Zone))
		}
		voirLigne(t, x.sur, st, a, "crit", x.a)
		voirLigne(t, x.sur, st, b, "hit", 8)
		if a.Pv != 50 || b.Pv != 50 {
			t.Fatal("rien ne s'applique avant le MJ")
		}
		faire(t, st, Action{Type: "appliquer_dm"})
		if a.Pv != 50-x.a || b.Pv != 42 || !st.Zone.Applique || *st.Zone.ligne(a.ID).Applique != x.a {
			t.Fatalf("%s : %d %d", x.sur, a.Pv, b.Pv)
		}
		if err := st.Appliquer(Action{Type: "appliquer_dm"}); err == nil {
			t.Fatal("appliquée deux fois")
		}
	}
}

// Chaque : un d20 par cible ; dégâts communs ou par cible.
func TestZoneChaque(t *testing.T) {
	// A : 2 (raté contre 5), B : 17 (touché, marge 2) ; dés de B : 6 et 6 → 13 - 1
	desZone(t, 2, 17, 6, 6)
	st, m, a, b := sceneZone(t, "total", zn("", "chaque", 0), 0)
	faire(t, st, souffler(m, nil, a, b))
	voirLigne(t, "chaque", st, a, "miss", -1)
	voirLigne(t, "chaque", st, b, "hit", 12)
	if st.Zone.JetCommun != nil || st.Zone.Jet != "chaque" || st.Zone.Degats != "chaque" {
		t.Fatal(mustJSON(st.Zone))
	}
	// les deux touchés : chacun ses dés (A : 1+1+1 = 3-1 ; B : 6+6+1 = 13-1)
	desZone(t, 6, 17, 1, 1, 6, 6)
	st, m, a, b = sceneZone(t, "total", zn("", "chaque", 0), 0)
	faire(t, st, souffler(m, nil, a, b))
	voirLigne(t, "chaque dés", st, a, "hit", 2)
	voirLigne(t, "chaque dés", st, b, "hit", 12)
	// les mêmes jets, dés communs
	desZone(t, 6, 17, 1, 1)
	st, m, a, b = sceneZone(t, "total", zn("", "", 0), 0)
	faire(t, st, souffler(m, nil, a, b))
	voirLigne(t, "communs", st, a, "hit", 2)
	voirLigne(t, "communs", st, b, "hit", 2)
}

// Sauvegarde après une attaque réussie : moitié ou rien, avant les modes du type et la réduction ; l'état
// n'est pas posé à qui réussit quand il ne subit rien. A résiste au sel (amorti 2).
func TestZoneSauvegarde(t *testing.T) {
	for _, x := range []struct {
		si      string
		a, b    int
		etatDeA bool
	}{
		// 9 ; A réussit (d20 18 contre 12) : moitié 4, amorti 2 → 2, réduit 1 ; B rate (3) : 9 - 1 = 8
		{"tenace", 1, 8, true},
		{"aucun", 0, 8, false},
		{"", 0, 8, false},
	} {
		reste := desZone(t, 16, 18, 3, 3, 5)
		st, m, a, b := sceneZone(t, "total", avecSauvegarde(zn("commun", "", 0), "12", x.si), 0)
		m.Attaques[0].TypeDegats = "sel"
		a.Resistances = []res_{{Type: "sel", Mode: "amorti", Valeur: 2}}
		// les dés de sauvegarde suivent le jet commun ; la défense de A reste sous 10 pour ne pas tomber en « Fort »
		a.Valeurs["v.defense"] = 15
		faire(t, st, souffler(m, func(p *Action) { p.Etat, p.Duree = "Aveuglé", 2 }, a, b))
		if len(*reste) != 0 {
			t.Fatalf("reste %v", *reste)
		}
		voirLigne(t, "si "+x.si, st, a, "hit", x.a)
		voirLigne(t, "si "+x.si, st, b, "hit", x.b)
		l := st.Zone.ligne(a.ID)
		if !l.Sauvegarde.Reussi || st.Zone.ligne(b.ID).Sauvegarde.Reussi || st.Zone.Sauvegarde.Difficulte != 12 {
			t.Fatal(mustJSON(st.Zone))
		}
		faire(t, st, Action{Type: "appliquer_dm"})
		if _, ok := a.Etats["Aveuglé"]; ok != x.etatDeA || b.Etats["Aveuglé"] != 2 || a.Pv != 50-x.a {
			t.Errorf("%s : %v %v %d", x.si, a.Etats, b.Etats, a.Pv)
		}
	}
}

// Défenses opposées : chaque cible oppose la sienne au même jet. Jet 16 contre défense 15 : marge 1.
// A tient avec 1 de marge de plus (d20 17 contre valeur 15 → marge 2) ; B ne tient pas (d20 2).
func TestZoneDefenses(t *testing.T) {
	rg := reglesDuPack(func(p *pack.Pack) {
		p.Jets = reglesZone("total").Pack.Jets
		p.Attaques = []pack.Attaque{{Cle: "arme", Nom: "Arme", Jet: "vise", Contre: "cible.v.defense",
			Defenses: []pack.Defense{{Cle: "parade", Nom: "Parade", Valeur: "cible.v.defense"}, {Cle: "saut", Nom: "Saut", Valeur: "1"}}}}
	})
	desZone(t, 16, 17, 2, 3, 3)
	st, m, a, b := sceneZone(t, "total", zn("commun", "", 0), 0)
	st.Regler(rg)
	a.Valeurs["v.defense"] = 15
	faire(t, st, souffler(m, nil, a, b))
	la, lb := st.Zone.ligne(a.ID), st.Zone.ligne(b.ID)
	if !la.Contree || la.Verdict != "miss" || la.Defense.Nom != "Parade" || lb.Contree || lb.Verdict != "hit" || *lb.Final != 7 {
		t.Fatal(mustJSON(st.Zone))
	}
	// une défense par cible
	desZone(t, 16, 2, 3, 3)
	st, m, a, b = sceneZone(t, "total", zn("commun", "", 0), 0)
	st.Regler(rg)
	aucune, saut := "", "saut"
	faire(t, st, souffler(m, func(p *Action) {
		p.ParCible = map[string]SaisieCible{a.ID: {Defense: &aucune}, b.ID: {Defense: &saut}}
	}, a, b))
	if st.Zone.ligne(a.ID).Defense != nil || st.Zone.ligne(b.ID).Defense.Cle != "saut" {
		t.Fatal(mustJSON(st.Zone))
	}
}

// Une dépense sur le jet commun : payée une fois, toutes les cibles rejugées, les dés de dégâts gardés.
// Ici c'est un PJ qui souffle : A contre B (15) et C (12). d20 9 : raté partout ; +5 = 14 : C touché.
func TestZoneDepenseCommune(t *testing.T) {
	reste := desZone(t, 9, 18, 3, 3)
	st, m, a, b := sceneZone(t, "total", zn("commun", "", 0), 0)
	a.Attaques = []fiches.Attaque{{Nom: "Gerbe", Type: "arme", Dm: "2d6+1", Zone: zn("commun", "", 0)}}
	m.Valeurs["v.defense"], b.Valeurs["v.defense"] = 12, 15
	faire(t, st, souffler(a, nil, m, b))
	voirLigne(t, "avant", st, m, "miss", -1)
	if len(st.Zone.Permises) != 1 || len(*reste) != 3 {
		t.Fatal(mustJSON(st.Zone), *reste)
	}
	*reste = []int{3, 3}
	faire(t, st, Action{Type: "depense", Sur: "zone", Cle: "plus"})
	voirLigne(t, "après", st, m, "hit", 6)
	voirLigne(t, "après", st, b, "miss", -1)
	if a.Ressources["pc"].Actuel != 1 || len(*reste) != 0 || len(st.Zone.Permises) != 0 || st.Zone.Depenses[0] != "Élan" {
		t.Fatal(a.Ressources["pc"].Actuel, *reste, mustJSON(st.Zone))
	}
	if err := st.Appliquer(Action{Type: "depense", Cle: "plus"}); err == nil || a.Ressources["pc"].Actuel != 1 {
		t.Fatal("payée deux fois")
	}
}

// Un PJ paie sur sa sauvegarde : ses dégâts seuls se recalculent, sans relancer. d20 6 contre 10 raté ;
// +5 : réussi, moitié : 9 → 4, réduit 3.
func TestZoneDepenseSauvegarde(t *testing.T) {
	reste := desZone(t, 16, 6, 6, 3, 5)
	st, m, a, b := sceneZone(t, "total", avecSauvegarde(zn("commun", "", 0), "10", "tenace"), 0)
	a.Valeurs["v.defense"] = 15
	faire(t, st, souffler(m, nil, a, b))
	voirLigne(t, "avant", st, a, "hit", 8)
	faire(t, st, Action{Type: "depense", Sur: "sauvegarde", ID: a.ID, Cle: "plus"})
	voirLigne(t, "après", st, a, "hit", 3)
	voirLigne(t, "après", st, b, "hit", 8)
	if a.Ressources["pc"].Actuel != 1 || b.Ressources["pc"].Actuel != 2 || len(*reste) != 0 {
		t.Fatal(a.Ressources["pc"].Actuel, *reste)
	}
}

// Vrais dés : le jet commun, les sauvegardes, puis les dégâts une fois ; en « chaque », par cible.
func TestZoneVraisDes(t *testing.T) {
	desZone(t)
	scene := func(degats string) (*Etat, *Combattant, *Combattant, *Combattant) {
		return sceneZone(t, "total", avecSauvegarde(zn("commun", degats, 0), "10", "tenace"), 0)
	}
	seize := 16
	reel := func(m, a, b *Combattant, saisies map[string][]int) Action {
		return souffler(m, func(p *Action) { p.Mode, p.Nat, p.Saisies = "reel", &seize, saisies }, a, b)
	}
	st, m, a, b := scene("")
	a.Valeurs["v.defense"] = 15
	avant := mustJSON(st)
	err := st.Appliquer(reel(m, a, b, map[string][]int{a.ID: {18}}))
	if err == nil || !strings.Contains(err.Error(), " B,") || mustJSON(st) != avant {
		t.Fatalf("sauvegarde de B manquante : %v", err)
	}
	faire(t, st, reel(m, a, b, map[string][]int{a.ID: {18}, b.ID: {2}}))
	voirLigne(t, "attente", st, a, "hit", -1)
	if err := st.Appliquer(Action{Type: "appliquer_dm"}); err == nil || !strings.Contains(err.Error(), " A.") {
		t.Fatal("sans dés :", err)
	}
	if err := st.Appliquer(Action{Type: "appliquer_dm", Cle: "des"}); err == nil || a.Pv != 50 || b.Pv != 50 {
		t.Fatal("dés manquants :", err)
	}
	enorme := math.MaxInt
	for _, p := range []Action{{Type: "appliquer_dm", Cle: "des", Valeurs: []int{enorme}},
		{Type: "appliquer_dm", Cle: "des", Valeurs: []int{9}, ParCible: map[string]SaisieCible{b.ID: {Montant: &enorme}}}} {
		if err := st.Appliquer(p); err == nil || a.Pv != 50 || b.Pv != 50 {
			t.Fatal("nombre énorme accepté :", a.Pv, b.Pv)
		}
	}
	faire(t, st, Action{Type: "appliquer_dm", Cle: "des", Valeurs: []int{9}})
	if a.Pv != 50-3 || b.Pv != 50-8 || !st.Zone.Applique {
		t.Fatal(a.Pv, b.Pv, mustJSON(st.Zone))
	}

	st, m, a, b = scene("chaque")
	a.Valeurs["v.defense"] = 15
	faire(t, st, reel(m, a, b, map[string][]int{a.ID: {18}, b.ID: {2}}))
	err = st.Appliquer(Action{Type: "appliquer_dm", Cle: "des", Valeurs: []int{9}, ParCible: map[string]SaisieCible{a.ID: {Valeurs: []int{9}}}})
	if err == nil || !strings.Contains(err.Error(), " B.") || a.Pv != 50 {
		t.Fatal("chaque sans B :", err)
	}
	faire(t, st, Action{Type: "appliquer_dm", Cle: "des", ParCible: map[string]SaisieCible{a.ID: {Valeurs: []int{13}}, b.ID: {Valeurs: []int{5}}}})
	if a.Pv != 50-5 || b.Pv != 50-4 { // 13 → 6, réduit 5 ; 5 réduit 4
		t.Fatal(a.Pv, b.Pv)
	}

	// critique sur les dés : la table ne peut pas annoncer un seul total pour deux façons de compter
	desZone(t)
	st, m, a, b = sceneZone(t, "des", zn("commun", "", 0), 0)
	faire(t, st, reel(m, a, b, nil))
	if err := st.Appliquer(Action{Type: "appliquer_dm", Cle: "des", Valeurs: []int{9}}); err == nil || !strings.Contains(err.Error(), " A.") {
		t.Fatal("un seul total :", err)
	}
	faire(t, st, Action{Type: "appliquer_dm", Cle: "des", Valeurs: []int{9}, ParCible: map[string]SaisieCible{a.ID: {Valeurs: []int{15}}}})
	if a.Pv != 50-14 || b.Pv != 50-8 {
		t.Fatal(a.Pv, b.Pv)
	}

	// au maximum, même × 1 : pas les dés annoncés pour les autres
	desZone(t)
	st, m, a, b = sceneZone(t, "max", zn("commun", "", 0), 0)
	st.rg.jets["vise"] = reglesPalier(1, "max").jets["vise"]
	faire(t, st, reel(m, a, b, nil))
	if err := st.Appliquer(Action{Type: "appliquer_dm", Cle: "des", Valeurs: []int{4}}); err == nil || a.Pv != 50 || b.Pv != 50 {
		t.Fatal("total commun accepté pour un critique au maximum :", a.Pv, b.Pv)
	}

	// chaque jet : les dés d'attaque par cible, le manquant nommé
	st, m, a, b = sceneZone(t, "total", zn("chaque", "", 0), 0)
	p := souffler(m, func(p *Action) { p.Mode, p.ParCible = "manuel", map[string]SaisieCible{a.ID: {Nat: &seize}} }, a, b)
	if err := st.Appliquer(p); err == nil || !strings.Contains(err.Error(), "contre B") {
		t.Fatal("jet de B manquant :", err)
	}
}

// Une capacité sans jet d'attaque : immédiate, sauvegarde pour toutes, réduction sans jet, le lanceur peut
// en être. Le MJ ajuste par cible quand les dés viennent de la table.
func TestZoneCapacite(t *testing.T) {
	reste := desZone(t, 2, 18, 3, 5)
	st, _, a, b := sceneZone(t, "total", nil, 0)
	act := &pack.Action{Degats: "2d6+1", Zone: avecSauvegarde(zn("", "", 3), "10 + att.carac.sag", "tenace")}
	a.Actives = []CapaciteActive{{Cle: "v_1", Nom: "Onde", Fois: 1, Par: "combat", Action: act}}
	a.Valeurs["carac.sag"] = 3
	a.Pv = 40
	dm := "2d6+1"
	p := Action{Type: "capacite", ID: a.ID, Capacite: "v_1", Cibles: []string{a.ID, b.ID, a.ID}, Dm: &dm}
	faire(t, st, p)
	// difficulté 13 ; A : 2 + 3 raté, B : 18 réussi ; 3+5+1 = 9 : A 9-2 = 7, B 4-2 = 2
	if st.Zone.Applique || a.Pv != 40 || b.Pv != 50 {
		t.Fatal("une zone avec sauvegarde attend « Appliquer », même aux dés virtuels :", a.Pv, b.Pv)
	}
	faire(t, st, Action{Type: "appliquer_dm"})
	if st.Zone.Sauvegarde.Difficulte != 13 || len(st.Zone.Cibles) != 2 || !st.Zone.Applique || a.Pv != 33 || b.Pv != 48 || len(*reste) != 0 {
		t.Fatal(a.Pv, b.Pv, mustJSON(st.Zone))
	}
	if a.Usages["v_1"] != 1 {
		t.Fatal(a.Usages)
	}
	if err := st.Appliquer(Action{Type: "depense", Sur: "sauvegarde", ID: a.ID}); err == nil {
		t.Fatal("dépense après les dégâts")
	}
	if err := st.Appliquer(p); err == nil || a.Pv != 33 {
		t.Fatal("plus d'utilisation :", err)
	}
	// vrais dés : en attente, puis ajustée
	a.Usages = nil
	p.Mode, p.Saisies = "reel", map[string][]int{a.ID: {2}, b.ID: {18}}
	faire(t, st, p)
	if st.Zone.Applique || a.Pv != 33 {
		t.Fatal(mustJSON(st.Zone))
	}
	zero := 0
	faire(t, st, Action{Type: "appliquer_dm", Cle: "des", Valeurs: []int{9}, ParCible: map[string]SaisieCible{b.ID: {Montant: &zero}}})
	if a.Pv != 26 || b.Pv != 48 {
		t.Fatal(a.Pv, b.Pv)
	}
}

// Dés virtuels, sans jet d'attaque : un PJ dépense sur sa sauvegarde avant que les dégâts tombent. Sans
// sauvegarde, la capacité s'applique aussitôt.
func TestZoneCapaciteAttend(t *testing.T) {
	reste := desZone(t, 6, 3, 5)
	st, m, a, _ := sceneZone(t, "total", nil, 0)
	z := avecSauvegarde(zn("", "", 3), "10", "tenace")
	m.Actives = []CapaciteActive{{Cle: "v_1", Nom: "Onde", Action: &pack.Action{Degats: "2d6+1", Zone: z}}}
	dm := "2d6+1"
	p := Action{Type: "capacite", ID: m.ID, Capacite: "v_1", Cibles: []string{a.ID}, Dm: &dm}
	faire(t, st, p)
	l := st.Zone.ligne(a.ID)
	if st.Zone.Applique || a.Pv != 50 || *l.Final != 7 || len(l.Sauvegarde.Permises) != 1 {
		t.Fatal(a.Pv, mustJSON(st.Zone))
	}
	faire(t, st, Action{Type: "depense", Sur: "sauvegarde", ID: a.ID, Cle: "plus"})
	if l = st.Zone.ligne(a.ID); !l.Sauvegarde.Reussi || *l.Final != 2 || a.Pv != 50 || a.Ressources["pc"].Actuel != 1 {
		t.Fatal(a.Pv, mustJSON(l))
	}
	faire(t, st, Action{Type: "appliquer_dm"})
	if !st.Zone.Applique || a.Pv != 48 || len(*reste) != 0 {
		t.Fatal(a.Pv, *reste)
	}
	// sans sauvegarde : 4 + 4 + 1 = 9, réduits à 7, aussitôt
	m.Actives[0].Action.Zone = zn("", "", 3)
	faire(t, st, p)
	if !st.Zone.Applique || a.Pv != 41 {
		t.Fatal("sans sauvegarde, rien n'attend :", a.Pv, mustJSON(st.Zone))
	}
}

// Refus : rien n'est payé, écrit ni perdu. « cible » seule sans zone reste comme avant.
func TestZoneRefus(t *testing.T) {
	desZone(t)
	st, m, a, b := sceneZone(t, "total", zn("", "", 2), 19)
	a.Cache = false
	var tous []string
	for _, id := range st.Ordre {
		if id != m.ID {
			tous = append(tous, id)
		}
	}
	refus := func(quoi string, p Action) {
		t.Helper()
		avant := mustJSON(st)
		if err := st.Appliquer(p); err == nil || mustJSON(st) != avant {
			t.Errorf("%s : %v", quoi, err)
		}
	}
	base := souffler(m, func(p *Action) { p.Act = "A" })
	avec := func(cibles ...string) Action { p := base; p.Cibles = cibles; return p }
	refus("trois cibles", avec(tous[0], tous[1], tous[2]))
	refus("aucune", avec())
	refus("inconnue", avec(a.ID, "zzz"))
	refus("soi-même", avec(a.ID, m.ID))
	p := avec(a.ID, b.ID)
	p.Cout = map[string]int{"pc": 5}
	refus("coût", p)
	p = avec(a.ID, b.ID)
	p.ParCible = map[string]SaisieCible{"zzz": {}}
	refus("saisie d'un autre", p)
	p = avec(a.ID, b.ID)
	faux := "inconnue"
	p.ParCible = map[string]SaisieCible{b.ID: {Defense: &faux}}
	refus("défense inconnue", p)

	// 20 cibles, puis 21
	m.Attaques[0].Zone = zn("", "", 0)
	refus("21 cibles", avec(tous...))
	faire(t, st, avec(tous[:20]...))
	if len(st.Zone.Cibles) != 20 || len(st.Evts) != 20 {
		t.Fatal(len(st.Zone.Cibles), len(st.Evts))
	}
	// sans zone : plusieurs cibles refusées, « cible » seule et « cibles » d'une seule passent
	m.Attaques[0].Zone = nil
	refus("sans zone", souffler(m, nil, a, b))
	faire(t, st, souffler(m, nil, a))
	if st.Resultat == nil || st.Zone != nil || st.Resultat.Cible != a.ID || strings.Contains(mustJSON(st), `"zone"`) {
		t.Fatal(mustJSON(st.Resultat))
	}
	// une zone par « cible » seule
	m.Attaques[0].Zone = zn("", "", 0)
	faire(t, st, Action{Type: "attaque", Att: m.ID, Cible: a.ID, Act: "G"})
	if st.Zone == nil || st.Resultat != nil || len(st.Zone.Cibles) != 1 {
		t.Fatal(mustJSON(st))
	}
	faire(t, st, Action{Type: "retirer", ID: a.ID})
	if st.Zone != nil {
		t.Fatal("zone sans cible")
	}
	faire(t, st, souffler(m, nil, b))
	faire(t, st, Action{Type: "ignorer_dm"})
	if st.Zone != nil {
		t.Fatal("zone ignorée")
	}
}

// L'état se relit du JSON : on peut dépenser et appliquer après, et le récapitulatif compte chaque cible.
func TestZoneRelueEtRecap(t *testing.T) {
	desZone(t, 16, 3, 5)
	st, m, a, b := sceneZone(t, "total", zn("commun", "", 0), 0)
	faire(t, st, souffler(m, nil, a, b))
	var x Etat
	if err := json.Unmarshal([]byte(mustJSON(st)), &x); err != nil {
		t.Fatal(err)
	}
	x.Regler(reglesZone("total"))
	x.Normaliser()
	faire(t, &x, Action{Type: "appliquer_dm"})
	if x.Cbts[a.ID].Pv != 33 || x.Cbts[b.ID].Pv != 42 || len(x.Evts) != 2 || x.Evts[0].Perte != 17 || x.Evts[1].Perte != 8 {
		t.Fatal(mustJSON(x.Evts))
	}
	r := x.CalculerRecap()
	if !strings.Contains(mustJSON(r), "17 DM à A") {
		t.Fatal(mustJSON(r))
	}
}

// Une sauvegarde que le pack n'a plus : la zone reste, sans sauvegarde, et le dit.
func TestZoneSauvegardePerdue(t *testing.T) {
	desZone(t, 16, 3, 5)
	z := avecSauvegarde(zn("commun", "", 0), "10", "tenace")
	z.Sauvegarde = "disparue"
	st, m, a, b := sceneZone(t, "total", z, 0)
	faire(t, st, souffler(m, nil, a, b))
	if st.Zone.Sauvegarde != nil || st.Zone.Avertissement == "" || st.Zone.ligne(a.ID).Sauvegarde != nil {
		t.Fatal(mustJSON(st.Zone))
	}
	if l := st.rg.ZoneInconnues(z); len(l) != 1 || l[0] != "zone.sauvegarde.disparue" {
		t.Fatal(l)
	}
	for _, faux := range []*modele.Zone{z, avecSauvegarde(zn("", "", 0), "cible.v.defense", ""), avecSauvegarde(zn("", "", 0), "10", "double")} {
		if st.rg.VerifierZone(faux) == nil {
			t.Error(mustJSON(faux))
		}
	}
}

// reglesPalier : les mêmes règles, avec le facteur du palier « Fort », et une dépense qui achète « Touche ».
func reglesPalier(facteur int, sur string) *Regles {
	p := *reglesZone(sur).Pack
	p.Jets = slices.Clone(p.Jets)
	for i, j := range p.Jets {
		if j.Cle == "vise" {
			j.Paliers = slices.Clone(j.Paliers)
			j.Paliers[0].Degats = &pack.Degats{Facteur: facteur, Sur: sur}
			j.Depenses = []pack.Depense{{Cle: "achat", Nom: "Achat", Ressource: "pc", Genre: "palier", Palier: "touche"}}
			p.Jets[i] = j
		}
	}
	rg, err := NouvellesRegles(&p)
	if err != nil {
		panic(err)
	}
	return rg
}

// Un palier acheté sur un jet commun relève la cible ratée, sans rabaisser celle qui a mieux ; le
// récapitulatif ne le compte qu'à la première.
func TestZonePalierAchete(t *testing.T) {
	desZone(t, 14, 3, 5)
	st, m, a, b := sceneZone(t, "total", nil, 0)
	st.rg = reglesPalier(2, "total")
	a.Attaques = []fiches.Attaque{{Nom: "Gerbe", Type: "arme", Dm: "2d6+1", Zone: zn("commun", "", 0)}}
	m.Valeurs["v.defense"], b.Valeurs["v.defense"] = 5, 15
	faire(t, st, souffler(a, nil, m, b))
	voirLigne(t, "avant", st, m, "crit", 17)
	voirLigne(t, "avant", st, b, "miss", -1)
	faire(t, st, Action{Type: "depense", Cle: "achat"})
	voirLigne(t, "après", st, m, "crit", 17)
	voirLigne(t, "après", st, b, "hit", 8)
	if x, y := st.Evts[st.Zone.ligne(m.ID).Evt-1], st.Evts[st.Zone.ligne(b.ID).Evt-1]; x.Pc || !y.Pc {
		t.Error("dépense comptée à la mauvaise cible")
	}
}

// Une zone sans formule de dégâts accepte un montant à la main ; une difficulté qui lit ce qu'un monstre
// n'a pas le dit.
func TestZoneMontantALaMain(t *testing.T) {
	desZone(t, 16, 6, 6)
	st, m, a, b := sceneZone(t, "total", avecSauvegarde(zn("commun", "", 0), "10 + att.carac.for", "tenace"), 0)
	m.Attaques[0].Dm = ""
	faire(t, st, souffler(m, nil, a, b))
	if st.Zone.Sauvegarde == nil || !strings.Contains(st.Zone.Avertissement, "comptée 0") {
		t.Error("avertissement :", st.Zone.Avertissement)
	}
	six := 6
	faire(t, st, Action{Type: "appliquer_dm", ParCible: map[string]SaisieCible{a.ID: {Montant: &six}}})
	if a.Pv != 44 || b.Pv != 50 || !st.Zone.Applique {
		t.Fatal(a.Pv, b.Pv)
	}
}
