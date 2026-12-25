package combat

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// Ce qu'un pack peut ajouter autour d'un coup (coups.go). Règles inventées ; les dés sont ceux que le test
// annonce, dans l'ordre, et les chiffres se calculent à la main.

// reglesCoups : le jet « vise » (d20 contre la défense ; marge 8 et plus : Fort), une jauge « blindage », un
// jet d'encaissement (d20, 12 et plus) ; change ajuste l'attaque et le combat.
func reglesCoups(change func(*pack.Pack, *pack.Attaque)) *Regles {
	return reglesDuPack(func(p *pack.Pack) {
		p.Ressources = append(p.Ressources, pack.Ressource{Cle: "blindage", Nom: "Blindage", Max: "3"})
		p.ValeursArme = []pack.ValeurArme{{Cle: "percement", Nom: "Percement", Genre: "nombre", Defaut: 1}, {Cle: "legere", Nom: "Légère", Genre: "coche"}}
		p.Jets = append(p.Jets,
			pack.Jet{Cle: "vise", Des: []pack.De{{Nombre: "1", Faces: "20"}}, Seuil: "defense", Sens: "au_moins",
				Paliers: []pack.Palier{{Cle: "fort", Nom: "Fort", Si: "reussi && marge >= 8", Reussite: true, Rang: 3, Degats: &pack.Degats{Facteur: 1, Sur: "max", Plus: "1d6!"}},
					{Cle: "touche", Nom: "Touche", Si: "reussi", Reussite: true, Rang: 1}, {Cle: "rate", Si: "true"}},
				Depenses: []pack.Depense{{Cle: "plus", Nom: "Élan", Ressource: "pc", Genre: "ajouter", Valeur: "5"}}},
			pack.Jet{Cle: "tient", Des: []pack.De{{Nombre: "1", Faces: "20"}}, Modificateur: "valeur + divers", Seuil: "12", Sens: "au_moins",
				Paliers:  []pack.Palier{{Cle: "bien", Nom: "Bien", Si: "marge >= 5", Reussite: true, Rang: 2}, {Cle: "juste", Nom: "Juste", Si: "reussi", Reussite: true, Rang: 1}, {Cle: "mal", Nom: "Mal", Si: "true"}},
				Depenses: []pack.Depense{{Cle: "plus", Nom: "Élan", Ressource: "pc", Genre: "ajouter", Valeur: "5"}}})
		p.Combat.Reduction = "max(0, degats - cible.champ.rd)"
		p.Combat.Etats = append(p.Combat.Etats, pack.Etat{Cle: "ebranle", Nom: "Ébranlé"})
		a := pack.Attaque{Cle: "arme", Nom: "Arme", Jet: "vise", Contre: "cible.v.defense"}
		if change != nil {
			change(p, &a)
		}
		p.Attaques = []pack.Attaque{a}
	})
}

// sceneCoups : A (PJ, 2 points de pc) face à O (défense 5, réduction 2, 30 points de vie, 3 de blindage).
func sceneCoups(rg *Regles, arme fiches.Attaque) (*Etat, *Combattant, *Combattant) {
	arme.Nom, arme.Type = "Lame", "arme"
	a := depuis(F{Nom: "A", Init: 9, Defense: 10, Pv: 20, Pc: 2, ID: 1, Attaques: []fiches.Attaque{arme}}, "pj", "", "pj")
	o := depuis(F{Nom: "O", Init: 1, Defense: 5, Pv: 30, Rd: 2, Pc: 2, ID: 2}, "pj", "", "pj")
	o.Ressources["blindage"] = Compteur{Actuel: 3, Max: 3}
	return Nouveau("Coups", []*Combattant{a, o}, rg), a, o
}

func porter(a, o *Combattant, plus func(*Action)) Action {
	p := Action{Type: "attaque", Att: a.ID, Cible: o.ID, Act: "G"}
	if plus != nil {
		plus(&p)
	}
	return p
}

func fini(t *testing.T, r *Resultat, final int) {
	t.Helper()
	if r.Final == nil || *r.Final != final {
		t.Fatalf("dégâts attendus %d : %s", final, mustJSON(r))
	}
}

func refusee(t *testing.T, st *Etat, p Action, dit string) {
	t.Helper()
	if err := st.Appliquer(p); err == nil || !strings.Contains(err.Error(), dit) {
		t.Fatalf("refus « %s » attendu : %v", dit, err)
	}
}

// Un coup Fort : l'arme à son maximum, plus 1d6 qui explose, jamais multiplié ; la réduction ne vaut pas
// contre un rang de 3, et lit la valeur de l'arme sinon.
func TestReductionPalierDesEnPlus(t *testing.T) {
	rg := reglesCoups(func(p *pack.Pack, _ *pack.Attaque) {
		p.Combat.Reduction = "rang_jet >= 3 ? degats : max(0, degats - max(0, cible.champ.rd - arme.percement))"
	})
	// d20 5 : touche. 1d8 = 6 ; percement 1 par défaut : 6 - (2-1) = 5
	desZone(t, 5, 6)
	st, a, o := sceneCoups(rg, fiches.Attaque{Dm: "1d8"})
	faire(t, st, porter(a, o, nil))
	fini(t, st.Resultat, 5)
	if st.Resultat.Retire != 1 {
		t.Fatalf("retire %d", st.Resultat.Retire)
	}
	// l'arme perce 2 : 6
	desZone(t, 5, 6)
	st, a, o = sceneCoups(rg, fiches.Attaque{Dm: "1d8", ValeursArme: map[string]int{"percement": 2}})
	faire(t, st, porter(a, o, nil))
	fini(t, st.Resultat, 6)
	// d20 18 : Fort. 1d8 au maximum : 8 ; 1d6! : 6 puis 6 puis 2 = 14 ; 22, sans réduction
	reste := desZone(t, 18, 6, 6, 2)
	st, a, o = sceneCoups(rg, fiches.Attaque{Dm: "1d8"})
	faire(t, st, porter(a, o, nil))
	fini(t, st.Resultat, 22)
	if len(*reste) != 0 || st.Resultat.DmPlus != "1d6!" || st.Resultat.DmPlusTotal != 14 || !strings.Contains(*st.Resultat.DmDetail, "(palier)") {
		t.Fatalf("dés en plus : %v %s", *reste, mustJSON(st.Resultat))
	}
	// aux vrais dés, ils s'annoncent à part : 8 à l'arme, 14 en plus
	st, a, o = sceneCoups(rg, fiches.Attaque{Dm: "1d8"})
	dix8 := 18
	faire(t, st, porter(a, o, func(p *Action) { p.Mode, p.Nat = "reel", &dix8 }))
	refusee(t, st, Action{Type: "appliquer_dm", Cle: "des", Valeurs: []int{8}}, "2 parts")
	faire(t, st, Action{Type: "appliquer_dm", Cle: "des", Valeurs: []int{8, 14}})
	if o.Pv != 8 {
		t.Fatalf("vrais dés : %d", o.Pv)
	}
}

// Un facteur sur le total ne multiplie pas les dés en plus : (4) × 2 + 3 = 11, moins 2 = 9, avec ou sans
// type de dégâts, aux dés de l'application comme à ceux de la table.
func TestDesEnPlusJamaisMultiplies(t *testing.T) {
	rg := reglesCoups(func(p *pack.Pack, _ *pack.Attaque) {
		p.Jets[len(p.Jets)-2].Paliers[0].Degats = &pack.Degats{Facteur: 2, Sur: "total", Plus: "1d4"}
		p.Combat.TypesDegats = []pack.TypeDegats{{Cle: "sel", Nom: "Sel"}}
	})
	for _, typ := range []string{"", "sel"} {
		desZone(t, 18, 3, 4)
		st, a, o := sceneCoups(rg, fiches.Attaque{Dm: "1d8", TypeDegats: typ})
		faire(t, st, porter(a, o, nil))
		fini(t, st.Resultat, 9)
		st, a, o = sceneCoups(rg, fiches.Attaque{Dm: "1d8", TypeDegats: typ})
		dix8 := 18
		faire(t, st, porter(a, o, func(p *Action) { p.Mode, p.Nat = "reel", &dix8 }))
		faire(t, st, Action{Type: "appliquer_dm", Cle: "des", Valeurs: []int{4, 3}})
		if o.Pv != 21 {
			t.Fatalf("type %q, vrais dés : %d", typ, o.Pv)
		}
	}
}

// Un palier relance les dés de l'arme : ceux de cette arme-là, bonus et parts en plus si le pack le dit.
func TestPalierRelance(t *testing.T) {
	dix8, x := 18, 0
	for _, c := range []struct {
		relance        pack.RelanceDegats
		des            []int
		final, typee   int
		lancer, partie string
	}{
		// 1d8+3 : 6, puis 5 ; 1d4 : 2 (puis 3) ; réduction 2 sur le tout
		{pack.RelanceDegats{Fois: 1}, []int{18, 6, 5, 2}, 12, 14, "2d8+3", ""},
		{pack.RelanceDegats{Fois: 1, Bonus: true}, []int{18, 6, 5, 2}, 15, 17, "2d8+6", ""},
		{pack.RelanceDegats{Fois: 1, Parts: true}, []int{18, 6, 5, 2, 3}, 12, 17, "2d8+3", "2d4"},
		{pack.RelanceDegats{Fois: 2}, []int{18, 6, 5, 1, 2}, 13, 15, "3d8+3", ""},
	} {
		rg := reglesCoups(func(p *pack.Pack, _ *pack.Attaque) {
			p.Jets[len(p.Jets)-2].Paliers[0].Degats = &pack.Degats{Facteur: 1, Sur: "total", Relance: &c.relance}
			p.Combat.TypesDegats = []pack.TypeDegats{{Cle: "sel", Nom: "Sel"}}
		})
		simple := fiches.Attaque{Dm: "1d8+3"}
		double := fiches.Attaque{Dm: "1d8+3", Parts: []modele.PartDegats{{Dm: "1d4", TypeDegats: "sel"}}}
		desZone(t, c.des...)
		st, a, o := sceneCoups(rg, simple)
		faire(t, st, porter(a, o, nil))
		fini(t, st.Resultat, c.final)
		reste := desZone(t, c.des...)
		st, a, o = sceneCoups(rg, double)
		faire(t, st, porter(a, o, nil))
		fini(t, st.Resultat, c.typee)
		if len(*reste) != 0 || st.Resultat.DmALancer != "" {
			t.Fatalf("%+v : reste %v, %s", c.relance, *reste, mustJSON(st.Resultat))
		}
		// aux vrais dés, l'écran dit quoi lancer ; le total annoncé n'est plus multiplié
		reel := func(p *Action) { p.Mode, p.Nat = "reel", &dix8 }
		st, a, o = sceneCoups(rg, simple)
		faire(t, st, porter(a, o, reel))
		if x = 10; st.Resultat.DmALancer != c.lancer {
			t.Fatalf("à lancer : %s", mustJSON(st.Resultat))
		}
		faire(t, st, Action{Type: "appliquer_dm", Cle: "des", Valeurs: []int{x}})
		if o.Pv != 22 {
			t.Fatalf("vrais dés : %d", o.Pv)
		}
		st, a, o = sceneCoups(rg, double)
		faire(t, st, porter(a, o, reel))
		if p := st.Resultat.DegatsParts; len(p) != 2 || p[0].ALancer != c.lancer || p[1].ALancer != c.partie {
			t.Fatalf("parts à lancer : %s", mustJSON(p))
		}
	}
	// un coup sans relance ne dit rien de plus
	st, a, o := sceneCoups(reglesCoups(nil), fiches.Attaque{Dm: "1d8+3"})
	faire(t, st, porter(a, o, func(p *Action) { p.Mode, p.Nat = "reel", &dix8 }))
	if strings.Contains(mustJSON(st.Resultat), "a_lancer") {
		t.Fatal(mustJSON(st.Resultat))
	}
}

// Dans une zone, les dés relancés pour la cible touchée fort suivent les dés communs, gardés d'un calcul à
// l'autre ; aux vrais dés, cette cible a son propre total.
func TestPalierRelanceZone(t *testing.T) {
	rg := reglesCoups(func(p *pack.Pack, _ *pack.Attaque) {
		p.Jets[len(p.Jets)-2].Paliers[0].Degats = &pack.Degats{Facteur: 1, Sur: "max", Relance: &pack.RelanceDegats{Fois: 2}}
	})
	scene := func() (*Etat, *Combattant, *Combattant, *Combattant) {
		m := DepuisFiche(FicheCombat{Nom: "Brasier", Pv: 90, Valeurs: map[string]int{"v.defense": 10, "v.initiative": 30},
			Attaques: []fiches.Attaque{{Nom: "Souffle", Type: "arme", Dm: "1d6+1", Zone: zn("commun", "", 0)}}}, "ennemi", "", "")
		b, c := depuis(F{Nom: "B", Defense: 14, Pv: 30, Pc: 2, ID: 1}, "pj", "", "pj"), depuis(F{Nom: "C", Defense: 5, Pv: 30, ID: 2}, "pj", "", "pj")
		return Nouveau("Zone", []*Combattant{m, b, c}, rg), m, b, c
	}
	// d20 15 pour toutes ; B : touche, 3+1 = 4 ; C : fort, 6+1, plus 3 et 5 = 15
	reste := desZone(t, 15, 3, 5)
	st, m, b, c := scene()
	faire(t, st, souffler(m, nil, b, c))
	if x, y := st.Zone.ligne(b.ID), st.Zone.ligne(c.ID); len(*reste) != 0 || *x.Final != 4 || *y.Final != 15 {
		t.Fatalf("reste %v ; %s", *reste, mustJSON(st.Zone))
	}
	n := 15
	st, m, b, c = scene()
	faire(t, st, souffler(m, func(p *Action) { p.Mode, p.Nat = "reel", &n }, b, c))
	if l := st.Zone.ligne(c.ID).DegatsParts[0]; l.ALancer != "1d6+1 (dés au maximum), plus 2d6" || st.Zone.ligne(b.ID).DegatsParts[0].ALancer != "" {
		t.Fatalf("à lancer : %s", mustJSON(st.Zone))
	}
	refusee(t, st, Action{Type: "appliquer_dm", Cle: "des", Valeurs: []int{4}}, "dégâts de C")
	faire(t, st, Action{Type: "appliquer_dm", Cle: "des", Valeurs: []int{4}, ParCible: map[string]SaisieCible{c.ID: {Valeurs: []int{14}}}})
	if b.Pv != 26 || c.Pv != 16 {
		t.Fatalf("B %d, C %d", b.Pv, c.Pv)
	}
}

// Le jet d'une attaque lit son arme : modificateur, palier et dépense, relus tels quels après elle ; sans rien
// de dit sur l'arme, les valeurs par défaut.
func TestJetLitArme(t *testing.T) {
	propre := reglesCoups(func(p *pack.Pack, a *pack.Attaque) {
		j := &p.Jets[len(p.Jets)-2]
		j.Modificateur = "arme.percement"
		j.Paliers[0].Si, j.Paliers[0].Degats = "reussi && arme.legere", nil
		j.Depenses[0].Valeur = "arme.percement * 2"
		encaisseJet(a)
	})
	// un pack rangé dont l'encaissement lit une arme, refusé à l'import, se joue avec la valeur par défaut
	range_ := *propre.Pack
	range_.Jets = slices.Clone(range_.Jets)
	range_.Jets[len(range_.Jets)-1].Modificateur = "valeur + arme.percement"
	brut, _ := json.Marshal(range_)
	if _, err := pack.Lire(brut); err == nil || !strings.Contains(err.Error(), "un encaissement") {
		t.Fatalf("import : %v", err)
	}
	lu, err := pack.LireRange(brut)
	if err != nil {
		t.Fatal(err)
	}
	rg, err := NouvellesRegles(lu)
	if err != nil {
		t.Fatal(err)
	}
	// défense 5 ; percement 1 par défaut : 4 + 1 touche, 3 + 1 non
	for _, c := range []struct {
		arme   map[string]int
		de     int
		palier string
	}{{nil, 4, "Touche"}, {nil, 3, ""}, {map[string]int{"percement": 3}, 2, "Touche"}, {map[string]int{"legere": 1}, 4, "Fort"}, {map[string]int{"legere": 1}, 3, ""}} {
		desZone(t, c.de, 6, 10)
		st, a, o := sceneCoups(rg, fiches.Attaque{Dm: "1d8", ValeursArme: c.arme})
		faire(t, st, porter(a, o, nil))
		if r := st.Resultat; r.Palier != c.palier {
			t.Fatalf("%+v : %s", c, mustJSON(r))
		}
		if c.palier == "" {
			continue
		}
		faire(t, st, Action{Type: "encaisser"})
		if e := st.Resultat.Encaissement; e.Lance == nil || e.Lance.Jet.Modificateur != 3 { // 2 de champ.rd, 1 par défaut
			t.Fatalf("encaissement : %s", mustJSON(e))
		}
	}
	// 1 + 2 = 3 rate ; la dépense ajoute 2 × 2, après un passage par le JSON du combat rangé
	desZone(t, 1, 6)
	st, a, o := sceneCoups(rg, fiches.Attaque{Dm: "1d8", ValeursArme: map[string]int{"percement": 2, "legere": 1}})
	faire(t, st, porter(a, o, nil))
	if st.Resultat.Verdict != "miss" {
		t.Fatal(mustJSON(st.Resultat))
	}
	relu := &Etat{}
	if err := json.Unmarshal([]byte(mustJSON(st)), relu); err != nil {
		t.Fatal(err)
	}
	relu.Regler(rg)
	faire(t, relu, Action{Type: "depense", Cle: "plus"})
	if relu.Resultat.Palier != "Fort" {
		t.Fatal(mustJSON(relu.Resultat))
	}
}

// Un critique d'office ne donne jamais le palier d'une autre arme, même déclaré le premier.
func TestCritiqueDOfficeSelonArme(t *testing.T) {
	rg := reglesCoups(func(p *pack.Pack, _ *pack.Attaque) {
		j := &p.Jets[len(p.Jets)-2]
		j.Paliers[0].Degats = &pack.Degats{Facteur: 1, Sur: "max"}
		perce := j.Paliers[0]
		perce.Cle, perce.Nom, perce.Si = "perce", "Perce", "marge >= 8 && arme.legere"
		perce.Degats = &pack.Degats{Facteur: 1, Sur: "max", Relance: &pack.RelanceDegats{Fois: 1}}
		j.Paliers = slices.Insert(j.Paliers, 0, perce)
		p.Combat.Etats = append(p.Combat.Etats, pack.Etat{Cle: "fige", Nom: "Figé", CritiqueAuto: true})
	})
	for palier, c := range map[string]struct{ legere, final int }{"Fort": {0, 6}, "Perce": {1, 11}} {
		desZone(t, 10, 5) // d8 au maximum moins 2 de réduction ; 5 au dé relancé
		st, a, o := sceneCoups(rg, fiches.Attaque{Dm: "1d8", ValeursArme: map[string]int{"legere": c.legere}})
		o.Etats = map[string]Duree{"Figé": 0}
		faire(t, st, porter(a, o, nil))
		if r := st.Resultat; r.Palier != palier || !r.AutoCrit {
			t.Fatalf("%s : %s", palier, mustJSON(r))
		}
		fini(t, st.Resultat, c.final)
	}
}

// Un pack importé pendant que l'attaque est affichée, avec une valeur d'arme de plus : la dépense la lit à son défaut.
func TestDepenseValeurArmeNouvelle(t *testing.T) {
	desZone(t, 1, 6)
	st, a, o := sceneCoups(reglesCoups(nil), fiches.Attaque{Dm: "1d8"})
	faire(t, st, porter(a, o, nil))
	st.Regler(reglesCoups(func(p *pack.Pack, _ *pack.Attaque) {
		p.ValeursArme = append(p.ValeursArme, pack.ValeurArme{Cle: "neuve", Nom: "Neuve", Genre: "nombre", Defaut: 2})
		p.Jets[len(p.Jets)-2].Modificateur = "arme.neuve"
	}))
	faire(t, st, Action{Type: "depense", Cle: "plus"})
}

// La jauge visée reçoit les dégâts à la place de la vie ; qui ne l'a pas refuse l'attaque.
func TestJaugeVisee(t *testing.T) {
	rg := reglesCoups(func(_ *pack.Pack, a *pack.Attaque) { a.Ressource = "blindage" })
	desZone(t, 5, 4)
	st, a, o := sceneCoups(rg, fiches.Attaque{Dm: "1d8"})
	faire(t, st, porter(a, o, nil))
	if st.Resultat.Ressource != "blindage" || st.Resultat.Jauge != "Blindage" {
		t.Fatalf("jauge : %s", mustJSON(st.Resultat))
	}
	faire(t, st, Action{Type: "appliquer_dm", Valeur: json.RawMessage("2")})
	if o.Pv != 30 || o.Ressources["blindage"].Actuel != 1 {
		t.Fatalf("vie %d, blindage %v", o.Pv, o.Ressources["blindage"])
	}
	delete(o.Ressources, "blindage")
	refusee(t, st, porter(a, o, nil), "Blindage")

	// au choix d'une condition : 4 - 2 = 2 points, sous le blindage de 3 : c'est lui ; 8 - 2 = 6 : la vie
	rg = reglesCoups(func(_ *pack.Pack, a *pack.Attaque) {
		a.RessourceSi = &pack.RessourceSi{Ressource: "blindage", Si: "degats < cible.ressource.blindage.actuel"}
	})
	desZone(t, 5, 4, 5, 8)
	st, a, o = sceneCoups(rg, fiches.Attaque{Dm: "1d8"})
	for range 2 {
		faire(t, st, porter(a, o, nil))
		faire(t, st, Action{Type: "appliquer_dm", Valeur: json.RawMessage(mustJSON(*st.Resultat.Final))})
	}
	if o.Pv != 24 || o.Ressources["blindage"].Actuel != 1 {
		t.Fatalf("vie %d, blindage %v", o.Pv, o.Ressources["blindage"])
	}
}

// Les effets d'un coup lisent ce qui est vraiment subi, et partent avec les dégâts.
func TestEffetsDuCoup(t *testing.T) {
	rg := reglesCoups(func(_ *pack.Pack, a *pack.Attaque) {
		a.Effets = []pack.EffetJet{{Qui: "cible", Ressource: "blindage", Valeur: "-1", Si: "subis > 0"}, {Ressource: "pc", Valeur: "-1", Si: "subis >= 6"}}
	})
	desZone(t, 5, 8, 5, 8)
	st, a, o := sceneCoups(rg, fiches.Attaque{Dm: "1d8"})
	faire(t, st, porter(a, o, nil))
	if len(st.Resultat.EffetsCoup) != 2 || o.Ressources["blindage"].Actuel != 3 {
		t.Fatalf("prévu : %s", mustJSON(st.Resultat.EffetsCoup))
	}
	faire(t, st, Action{Type: "appliquer_dm", Valeur: json.RawMessage("4")}) // le MJ en retient 4
	if o.Ressources["blindage"].Actuel != 2 || a.Ressources["pc"].Actuel != 2 {
		t.Fatalf("4 subis : %v %v", o.Ressources, a.Ressources)
	}
	faire(t, st, porter(a, o, nil))
	faire(t, st, Action{Type: "appliquer_dm", Valeur: json.RawMessage("0")})
	if o.Ressources["blindage"].Actuel != 2 {
		t.Fatalf("rien subi : %v", o.Ressources)
	}
}

func encaisseJet(a *pack.Attaque) {
	a.Encaissement = &pack.Encaissement{Nom: "Tenir bon", Jet: "tient", Valeur: "cible.champ.rd", Si: "degats > 0",
		Degats: "encaisse.rang >= 2 ? 0 : encaisse.reussi ? div(degats, 2) : degats", Echec: &pack.EtatPose{Etat: "ebranle", Duree: 1}}
}

// Encaissement par un jet : le coup attend, puis se réduit ; raté, il pose l'état avec les dégâts.
func TestEncaissementJet(t *testing.T) {
	rg := reglesCoups(func(_ *pack.Pack, a *pack.Attaque) { encaisseJet(a) })
	cas := func(d20 int) (*Etat, *Combattant, *Combattant) {
		desZone(t, 5, 8, d20) // 8 - 2 = 6 à encaisser
		st, a, o := sceneCoups(rg, fiches.Attaque{Dm: "1d8"})
		faire(t, st, porter(a, o, nil))
		fini(t, st.Resultat, 6)
		refusee(t, st, Action{Type: "appliquer_dm", Valeur: json.RawMessage("6")}, "Tenir bon")
		faire(t, st, Action{Type: "encaisser"})
		return st, a, o
	}
	st, _, _ := cas(15) // 15 + 2 = 17 : marge 5, Bien
	fini(t, st.Resultat, 0)
	st, _, _ = cas(10) // 12 : Juste
	fini(t, st.Resultat, 3)
	refusee(t, st, Action{Type: "encaisser"}, "déjà réglé")
	refusee(t, st, Action{Type: "depense", Cle: "plus"}, "déjà encaissé")
	st, _, o := cas(6) // 8 : Mal
	fini(t, st.Resultat, 6)
	if len(o.Etats) != 0 {
		t.Fatal("l'état ne vient qu'avec les dégâts")
	}
	// la cible dépense sur son jet : 8 + 5 = 13, Juste
	faire(t, st, Action{Type: "depense", Sur: "encaissement", Cle: "plus"})
	fini(t, st.Resultat, 3)
	if o.Ressources["pc"].Actuel != 1 {
		t.Fatal("dépense non payée")
	}
	st, _, o = cas(6)
	faire(t, st, Action{Type: "appliquer_dm", Valeur: json.RawMessage("6")})
	if d, ok := o.Etats["Ébranlé"]; !ok || d != 1 || o.Pv != 24 {
		t.Fatalf("échec : %v, vie %d", o.Etats, o.Pv)
	}
	// relu depuis la base, l'encaissement garde tout
	var relu Etat
	if err := json.Unmarshal([]byte(mustJSON(st)), &relu); err != nil || mustJSON(relu.Resultat) != mustJSON(st.Resultat) {
		t.Fatalf("relecture : %v\n%s\n%s", err, mustJSON(relu.Resultat), mustJSON(st.Resultat))
	}
}

// Un encaissement payé, qu'on peut passer ; sans de quoi payer, le coup n'attend rien. Sans jet ni choix,
// il se règle aussitôt et se paie avec les dégâts.
func TestEncaissementPaye(t *testing.T) {
	paye := func(facultatif bool) *Regles {
		return reglesCoups(func(_ *pack.Pack, a *pack.Attaque) {
			a.Encaissement = &pack.Encaissement{Nom: "Encaisser", Facultatif: facultatif, Cout: map[string]string{"blindage": "min(degats, 2)"}, Degats: "max(0, degats - 4)"}
		})
	}
	desZone(t, 5, 8, 5, 8, 5, 8)
	st, a, o := sceneCoups(paye(true), fiches.Attaque{Dm: "1d8"})
	faire(t, st, porter(a, o, nil))
	faire(t, st, Action{Type: "encaisser", Cle: "passer"})
	fini(t, st.Resultat, 6)
	faire(t, st, porter(a, o, nil))
	faire(t, st, Action{Type: "encaisser"})
	fini(t, st.Resultat, 2)
	if o.Ressources["blindage"].Actuel != 1 {
		t.Fatalf("coût : %v", o.Ressources)
	}
	faire(t, st, porter(a, o, nil))
	if e := st.Resultat.Encaissement; e == nil || e.Impossible == "" || e.attend() {
		t.Fatalf("de quoi payer : %s", mustJSON(st.Resultat))
	}
	fini(t, st.Resultat, 6)

	desZone(t, 5, 8)
	st, a, o = sceneCoups(paye(false), fiches.Attaque{Dm: "1d8"})
	faire(t, st, porter(a, o, nil))
	fini(t, st.Resultat, 2)
	if o.Ressources["blindage"].Actuel != 3 {
		t.Fatal("payé avant les dégâts")
	}
	faire(t, st, Action{Type: "appliquer_dm", Valeur: json.RawMessage("2")})
	if o.Ressources["blindage"].Actuel != 1 || o.Pv != 28 {
		t.Fatalf("aussitôt : %v, vie %d", o.Ressources, o.Pv)
	}
}

// Aux vrais dés, le jet d'encaissement se saisit, et les dégâts saisis attendent qu'il soit réglé.
func TestEncaissementVraisDes(t *testing.T) {
	st, a, o := sceneCoups(reglesCoups(func(_ *pack.Pack, a *pack.Attaque) { encaisseJet(a) }), fiches.Attaque{Dm: "1d8"})
	cinq, dix := 5, 10
	faire(t, st, porter(a, o, func(p *Action) { p.Mode, p.Nat = "reel", &cinq }))
	faire(t, st, Action{Type: "appliquer_dm", Cle: "des", Valeurs: []int{8}})
	if o.Pv != 30 || !st.Resultat.Encaissement.attend() {
		t.Fatalf("les dégâts n'ont pas attendu : %d", o.Pv)
	}
	refusee(t, st, Action{Type: "encaisser"}, "Saisissez")
	faire(t, st, Action{Type: "encaisser", Nat: &dix})
	faire(t, st, Action{Type: "appliquer_dm", Valeur: json.RawMessage("3")})
	if o.Pv != 27 {
		t.Fatalf("vie %d", o.Pv)
	}
}

// Une zone : chaque cible encaisse pour elle ; rien ne s'applique avant la dernière.
func TestEncaissementZone(t *testing.T) {
	rg := reglesCoups(func(_ *pack.Pack, a *pack.Attaque) {
		encaisseJet(a)
		a.Effets = []pack.EffetJet{{Qui: "cible", Ressource: "blindage", Valeur: "-1", Si: "subis > 0"}}
	})
	desZone(t, 5, 4, 4, 15, 6) // un d20, 2d6+1 = 9 ; B : 17, Bien ; C : 6, Mal
	m := DepuisFiche(FicheCombat{Nom: "Brasier", Pv: 90, Valeurs: map[string]int{"v.defense": 10, "v.initiative": 30},
		Attaques: []fiches.Attaque{{Nom: "Souffle", Type: "arme", Dm: "2d6+1", Zone: zn("commun", "", 0)}}}, "ennemi", "", "")
	b, c := depuis(F{Nom: "B", Defense: 5, Pv: 30, Rd: 2, ID: 1}, "pj", "", "pj"), depuis(F{Nom: "C", Defense: 5, Pv: 30, ID: 2}, "pj", "", "pj")
	for _, x := range []*Combattant{b, c} {
		x.Ressources["blindage"] = Compteur{Actuel: 3, Max: 3}
	}
	st := Nouveau("Zone", []*Combattant{m, b, c}, rg)
	faire(t, st, souffler(m, nil, b, c))
	faire(t, st, Action{Type: "encaisser", ID: b.ID})
	refusee(t, st, Action{Type: "appliquer_dm"}, "pour C")
	faire(t, st, Action{Type: "encaisser", ID: c.ID})
	faire(t, st, Action{Type: "appliquer_dm"})
	if b.Pv != 30 || c.Pv != 21 || b.Ressources["blindage"].Actuel != 3 || c.Ressources["blindage"].Actuel != 2 || len(b.Etats) != 0 || len(c.Etats) != 1 {
		t.Fatalf("B %d %v %v ; C %d %v %v", b.Pv, b.Ressources, b.Etats, c.Pv, c.Ressources, c.Etats)
	}
}

// zoneEncaissee : un souffle sur B et C, sauvegardes ratées ; B a payé 1 blindage pour n'en subir que la moitié.
func zoneEncaissee(t *testing.T) (st *Etat, b, c *Combattant) {
	t.Helper()
	rg := reglesDuPack(func(p *pack.Pack) {
		*p = *reglesZone("total").Pack
		p.Ressources = append(slices.Clone(p.Ressources), pack.Ressource{Cle: "blindage", Nom: "Blindage", Max: "3"})
		p.Attaques = []pack.Attaque{{Cle: "arme", Nom: "Arme", Jet: "vise", Contre: "cible.v.defense", Encaissement: &pack.Encaissement{
			Nom: "Tenir", Si: "degats > 0", Facultatif: true, Cout: map[string]string{"blindage": "1"}, Degats: "div(degats, 2)"}}}
	})
	desZone(t, 6, 3, 9, 4, 4)
	m := DepuisFiche(FicheCombat{Nom: "Brasier", Pv: 90, Valeurs: map[string]int{"v.defense": 10, "v.initiative": 30},
		Attaques: []fiches.Attaque{{Nom: "Souffle", Type: "arme", Dm: "2d6+1", Zone: avecSauvegarde(zn("commun", "", 0), "12", "tenace")}}}, "ennemi", "", "")
	b, c = depuis(F{Nom: "B", Defense: 5, Pv: 30, Pc: 2, ID: 1}, "pj", "", "pj"), depuis(F{Nom: "C", Defense: 5, Pv: 30, Pc: 2, ID: 2}, "pj", "", "pj")
	for _, x := range []*Combattant{b, c} {
		x.Ressources["blindage"] = Compteur{Actuel: 3, Max: 3}
	}
	st = Nouveau("Zone", []*Combattant{m, b, c}, rg)
	faire(t, st, souffler(m, nil, b, c))
	faire(t, st, Action{Type: "encaisser", ID: b.ID})
	return st, b, c
}

// Dans une zone, une dépense sur une cible ne rouvre pas l'encaissement réglé d'une autre.
func TestEncaissementZoneDepense(t *testing.T) {
	st, b, c := zoneEncaissee(t)
	avant := mustJSON(st.Zone.ligne(b.ID).Encaissement)
	faire(t, st, Action{Type: "depense", Sur: "sauvegarde", ID: c.ID, Cle: "plus"})
	if x := st.Zone.ligne(b.ID); mustJSON(x.Encaissement) != avant || b.Ressources["blindage"].Actuel != 2 {
		t.Fatalf("B : %s, puis %s ; %v", avant, mustJSON(x.Encaissement), b.Ressources)
	}
	refusee(t, st, Action{Type: "encaisser", ID: b.ID}, "déjà réglé")
	refusee(t, st, Action{Type: "depense", Sur: "sauvegarde", ID: b.ID, Cle: "plus"}, "déjà encaissé")
}

// Un pack importé pendant qu'un coup attend son encaissement ne le bloque pas, et n'en prend pas un autre.
func TestEncaissementPackChange(t *testing.T) {
	st, b, _ := zoneEncaissee(t)
	st.Zone.ligne(b.ID).Encaissement = &EncaissementEnCours{Nom: "Tenir", Avant: 6}
	st.Regler(reglesCoups(func(p *pack.Pack, a *pack.Attaque) { a.Encaissement = nil }))
	faire(t, st, Action{Type: "encaisser", ID: b.ID})
	if e := st.Zone.ligne(b.ID).Encaissement; !e.Passe || b.Ressources["blindage"].Actuel != 2 {
		t.Fatalf("%s %v", mustJSON(e), b.Ressources)
	}
	if st.duCoup("disparu", "encaissement.degats") != nil {
		t.Fatal("un type inconnu prend la formule d'un autre")
	}
}

// Une zone à trois issues : un mode par palier de la sauvegarde, « si_reussie » pour les autres réussites.
func TestZoneSiPalier(t *testing.T) {
	rg := reglesDuPack(func(p *pack.Pack) {
		z := reglesZone("total").Pack
		*p = *z
		p.Jets = slices.Clone(z.Jets)
		for i := range p.Jets {
			if p.Jets[i].Cle == "sauve" {
				p.Jets[i].Paliers = []pack.Palier{{Cle: "parfaite", Nom: "Parfaite", Si: "marge >= 10", Reussite: true, Rang: 2}, {Cle: "reussie", Nom: "Réussie", Si: "reussi", Reussite: true, Rang: 1},
					{Cle: "ratee_net", Nom: "Ratée de loin", Si: "marge <= -10"}, {Cle: "ratee", Nom: "Ratée", Si: "true"}}
			}
		}
		c := *z.Combat
		c.ModesDegats = append(slices.Clone(c.ModesDegats), pack.ModeDegats{Cle: "fragile", Nom: "Fragile", Formule: "degats * 2"})
		p.Combat = &c
	})
	zone := avecSauvegarde(zn("commun", "", 0), "12", "tenace")
	zone.SiPalier = map[string]string{"parfaite": modele.SansType, "ratee_net": "fragile"}
	for _, x := range []struct{ d20, final int }{{19 + 3, 0}, {15, 3}, {5, 8}, {2, 17}} { // 9 : ÷2 = 4 - 1 ; 9 - 1 ; 18 - 1
		desZone(t, 6, x.d20, 4, 4)
		m := DepuisFiche(FicheCombat{Nom: "Brasier", Pv: 90, Valeurs: map[string]int{"v.defense": 10, "v.initiative": 30},
			Attaques: []fiches.Attaque{{Nom: "Souffle", Type: "arme", Dm: "2d6+1", Zone: zone}}}, "ennemi", "", "")
		b := depuis(F{Nom: "B", Defense: 5, Pv: 50, ID: 1}, "pj", "", "pj")
		st := Nouveau("Zone", []*Combattant{m, b}, rg)
		faire(t, st, souffler(m, func(p *Action) { p.Etat = "Roussi" }, b))
		voirLigne(t, "par palier", st, b, "hit", x.final)
		faire(t, st, Action{Type: "appliquer_dm"})
		if _, etat := b.Etats["Roussi"]; b.Pv != 50-x.final || etat != (x.d20 < 20) {
			t.Fatalf("d20 %d : vie %d, états %v", x.d20, b.Pv, b.Etats)
		}
	}
	zone.SiPalier = map[string]string{"nulle": "fragile"}
	if err := rg.VerifierZone(zone); err == nil || !strings.Contains(err.Error(), "nulle") {
		t.Fatalf("palier inconnu : %v", err)
	}
}

func reglesInitiative(chaque bool) *Regles {
	return reglesCoups(func(p *pack.Pack, _ *pack.Attaque) {
		p.Jets = append(p.Jets, pack.Jet{Cle: "eveil", Des: []pack.De{{Nombre: "1", Faces: "20"}}, Modificateur: "bonus + divers"})
		p.Combat.InitiativeJet = &pack.InitiativeJet{Jet: "eveil", ChaqueRound: chaque}
	})
}

// L'initiative lancée range les combattants, une fois ou à chaque round ; le MJ la relance ou la donne.
func TestInitiativeLancee(t *testing.T) {
	desZone(t, 3, 15, 2, 18)
	st, a, o := sceneCoups(reglesInitiative(true), fiches.Attaque{Dm: "1d8"})
	if a.Init.Total != 12 || o.Init.Total != 16 || st.Courant() != o || !strings.Contains(st.Log[1].T, "**A** 12 (3 + 9)") {
		t.Fatalf("premier round : %s %s %s", mustJSON(a.Init), mustJSON(o.Init), mustJSON(st.Log))
	}
	faire(t, st, Action{Type: "suivant"})
	if st.Courant() != a || st.Round != 1 {
		t.Fatal("tour de A")
	}
	faire(t, st, Action{Type: "suivant"}) // 18 + 9 = 27 ; 2 + 1 = 3
	if st.Round != 2 || st.Courant() != a || st.InitEffective(o) != 3 {
		t.Fatalf("deuxième round : %d %s", st.Round, st.Courant().Nom)
	}
	faire(t, st, Action{Type: "initiative", ID: o.ID, Valeur: json.RawMessage("30")})
	if st.Ordre[0] != o.ID || st.Courant() != a {
		t.Fatal("l'ordre suit, le tour reste")
	}
	seize := 16
	faire(t, st, Action{Type: "initiative", ID: o.ID, Nat: &seize})
	if o.Init.Total != 17 {
		t.Fatalf("vrai dé : %d", o.Init.Total)
	}
	// une seule fois, sinon
	desZone(t, 3, 15)
	st, a, _ = sceneCoups(reglesInitiative(false), fiches.Attaque{Dm: "1d8"})
	for range 2 {
		faire(t, st, Action{Type: "suivant"})
	}
	if st.Round != 2 || a.Init.Total != 12 {
		t.Fatal("relancée")
	}
	// dés virtuels coupés : à saisir ; et sans jet dans le pack, rien à lancer
	st = NouveauDe("Saisie", []*Combattant{depuis(F{Nom: "A", ID: 1}, "pj", "", "pj")}, reglesInitiative(false), true)
	if !strings.Contains(st.Log[1].T, "à saisir") {
		t.Fatalf("dés coupés : %s", mustJSON(st.Log))
	}
	refusee(t, st, Action{Type: "initiative"}, "Saisissez")
	st, _, _ = sceneCoups(reglesCoups(nil), fiches.Attaque{})
	refusee(t, st, Action{Type: "initiative"}, "ne se lance pas")
}

// Une ligne d'attaque renvoyée sans ses valeurs d'arme les garde.
func TestValeursArmeGardees(t *testing.T) {
	st, a, _ := sceneCoups(reglesCoups(nil), fiches.Attaque{Dm: "1d8", ValeursArme: map[string]int{"percement": 2}})
	faire(t, st, Action{Type: "modifier", ID: a.ID, Champs: map[string]json.RawMessage{"attaques": json.RawMessage(`[{"nom":"Lame","type":"arme","dm":"1d10"}]`)}})
	if a.Attaques[0].Dm != "1d10" || a.Attaques[0].ValeursArme["percement"] != 2 {
		t.Fatalf("%+v", a.Attaques)
	}
}
