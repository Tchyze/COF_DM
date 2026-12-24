package combat

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/des"
	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// Types de dégâts et résistances (projet 21). Dés toujours à 4 ; chiffres calculés à la main.

type (
	part = modele.PartDegats
	res_ = modele.Resistance
)

func reglesDegats(sur string) *Regles {
	return reglesDuPack(func(p *pack.Pack) {
		p.Jets = append(p.Jets, pack.Jet{Cle: "vise", Des: []pack.De{{Nombre: "1", Faces: "20"}}, Seuil: "defense", Sens: "au_moins",
			Paliers: []pack.Palier{{Cle: "fort", Nom: "Fort", Si: "nat >= 19", Reussite: true, Rang: 2, Degats: &pack.Degats{Facteur: 2, Sur: sur}},
				{Cle: "touche", Nom: "Touche", Si: "nat >= 5", Reussite: true, Rang: 1}, {Cle: "rate", Si: "true"}},
			Depenses: []pack.Depense{{Cle: "plus", Nom: "Élan", Ressource: "pc", Genre: "ajouter", Valeur: "10"}}})
		p.Attaques = []pack.Attaque{{Cle: "arme", Nom: "Arme", Jet: "vise", Contre: "cible.v.defense", TypeDegats: "sel"}}
		p.Combat.TypesDegats = []pack.TypeDegats{{Cle: "sel", Nom: "Sel"}, {Cle: "gel", Nom: "Gel"}, {Cle: "suie", Nom: "Suie"}}
		p.Combat.ModesDegats = []pack.ModeDegats{{Cle: "amorti", Nom: "Amorti", Formule: "degats - valeur"},
			{Cle: "tenace", Nom: "Tenace", Formule: "div(degats, 2)"}, {Cle: "fragile", Nom: "Fragile", Formule: "degats * 2"}}
		p.Combat.Reduction = "max(0, degats - 1)"
		p.Combat.ReductionSansJet = "max(0, degats - 2)"
		p.Combat.Etats = append(p.Combat.Etats, pack.Etat{Cle: "givre", Nom: "Givré", Bonus: []pack.Bonus{{Cible: "resiste.gel.fragile", Valeur: "0"}}})
	})
}

func duelDegats(t *testing.T, sur string, resistances []res_, attaque fiches.Attaque) (*Etat, *Combattant, *Combattant) {
	t.Helper()
	x, y := De, des.De
	t.Cleanup(func() { De, des.De = x, y })
	De, des.De = func(int) int { return 4 }, func(int) int { return 4 }
	attaque.Nom, attaque.Type = "Sabre", "arme"
	a := depuis(F{Nom: "A", Init: 2, Defense: 5, Pv: 90, Attaques: []fiches.Attaque{attaque}}, "pj", "", "")
	b := DepuisFiche(FicheCombat{Nom: "B", Pv: 90, Valeurs: map[string]int{"v.defense": 5, "v.initiative": 1}, Resistances: resistances}, "ennemi", "", "")
	return Nouveau("Essai", []*Combattant{a, b}, reglesDegats(sur)), a, b
}

func frapper(t *testing.T, st *Etat, a, b *Combattant, nat int, plus func(*Action)) *Resultat {
	t.Helper()
	p := Action{Type: "attaque", Att: a.ID, Cible: b.ID, Mode: "manuel", Nat: &nat, Act: "G"}
	if plus != nil {
		plus(&p)
	}
	if err := st.Appliquer(p); err != nil {
		t.Fatal(err)
	}
	return st.Resultat
}

// parts : « après » de chaque part.
func apres(r *Resultat) (l []int) {
	for _, x := range r.DegatsParts {
		n := -1
		if x.Apres != nil {
			n = *x.Apres
		}
		l = append(l, n)
	}
	return l
}

func voirDegats(t *testing.T, quoi string, r *Resultat, brut, final int, parts ...int) {
	t.Helper()
	got := apres(r)
	if r.Brut == nil || *r.Brut != brut || *r.Final != final || len(got) != len(parts) {
		t.Errorf("%s : %v %v, parts %v", quoi, r.Brut, r.Final, got)
		return
	}
	for i := range parts {
		if got[i] != parts[i] {
			t.Errorf("%s : parts %v, attendu %v", quoi, got, parts)
		}
	}
}

// Critique sur chaque part ; modes de son type ; somme ; réduction une seule fois.
func TestDegatsPartParPart(t *testing.T) {
	atk := fiches.Attaque{Dm: "1d8+3", Parts: []part{{Dm: "1d6+1", TypeDegats: "gel"}, {Dm: "5"}}}
	// sel : amorti 2 ; gel : fragile ; la troisième part n'a pas de type
	resist := []res_{{Type: "sel", Mode: "amorti", Valeur: 2}, {Type: "gel", Mode: "fragile"}}
	for _, x := range []struct {
		sur    string
		parts  []int
		brut   int
		normal bool
	}{
		// 4+3-2 = 5 ; (4+1)×2 = 10 ; 5 ; somme 20, réduite une fois à 19
		{"total", []int{5, 10, 5}, 20, true},
		// total ×2 : 14-2 = 12 ; 10×2 = 20 ; 10 → 42
		{"total", []int{12, 20, 10}, 42, false},
		// dés ×2 : 8+3-2 = 9 ; (8+1)×2 = 18 ; 5 → 32
		{"des", []int{9, 18, 5}, 32, false},
		// dés au maximum ×2 : 16+3-2 = 17 ; (12+1)×2 = 26 ; 5 → 48
		{"max", []int{17, 26, 5}, 48, false},
	} {
		st, a, b := duelDegats(t, x.sur, resist, atk)
		nat := 19
		if x.normal {
			nat = 10
		}
		r := frapper(t, st, a, b, nat, nil)
		voirDegats(t, x.sur, r, x.brut, x.brut-1, x.parts...)
		if r.TypeDegats != "sel" || r.DegatsParts[0].Nom != "Sel" || r.DegatsParts[2].Nom != "" || !r.DegatsParts[0].Principale {
			t.Errorf("%s : %+v", x.sur, r.DegatsParts)
		}
		if err := st.Appliquer(Action{Type: "appliquer_dm", Valeur: []byte("7")}); err != nil {
			t.Fatal(err)
		}
		if l := st.Log[len(st.Log)-1].T; !strings.Contains(l, "Amorti 2 → ") || !strings.Contains(l, "Gel ") || !strings.Contains(l, "sans type") {
			t.Errorf("journal : %s", l)
		}
	}
}

// Les modes s'appliquent dans l'ordre du pack, arrondis par leur formule, sans descendre sous 0 ; un même
// mode donné deux fois ne compte qu'avec la plus grande valeur.
func TestOrdreDesModes(t *testing.T) {
	// 4+4+1 = 9 ; amorti (2 et 4 : 4) → 5 ; tenace → 2 ; fragile → 4 ; part « aucun » : 4
	atk := fiches.Attaque{Dm: "2d8+1", Parts: []part{{Dm: "1d4", TypeDegats: "aucun"}}}
	resist := []res_{{Type: "sel", Mode: "fragile"}, {Type: "sel", Mode: "amorti", Valeur: 2}, {Type: "sel", Mode: "tenace"},
		{Type: "sel", Mode: "amorti", Valeur: 4}}
	st, a, b := duelDegats(t, "total", resist, atk)
	r := frapper(t, st, a, b, 10, nil)
	voirDegats(t, "ordre", r, 8, 7, 4, 4)
	if m := r.DegatsParts[0].Modes; len(m) != 3 || m[0].Mode != "amorti" || m[0].Valeur != 4 || m[0].Apres != 5 || m[1].Apres != 2 || m[2].Apres != 4 {
		t.Errorf("modes : %+v", m)
	}
	st, a, b = duelDegats(t, "total", []res_{{Type: "sel", Mode: "amorti", Valeur: 50}}, atk)
	voirDegats(t, "plancher", frapper(t, st, a, b, 10, nil), 4, 3, 0, 4)
	// « aucun » sur l'attaque : sans type, malgré le type par défaut ; comme avant
	st, a, b = duelDegats(t, "total", resist, fiches.Attaque{Dm: "1d8+3", TypeDegats: "aucun"})
	r = frapper(t, st, a, b, 10, nil)
	if r.TypeDegats != "" || r.DegatsParts != nil || *r.Brut != 7 || *r.DmDetail != "1d8[4] + 3" {
		t.Errorf("sans type : %+v %s", r.DegatsParts, *r.DmDetail)
	}
	// l'état du pack rend fragile au gel ; une clé que le pack n'a plus est sans effet
	st, a, b = duelDegats(t, "total", []res_{{Type: "sel", Mode: "disparu", Valeur: 9}}, fiches.Attaque{Dm: "1d8", TypeDegats: "poix",
		Parts: []part{{Dm: "1d6", TypeDegats: "gel"}}})
	b.Etats["Givré"] = 0
	r = frapper(t, st, a, b, 10, nil)
	voirDegats(t, "état et inconnu", r, 12, 11, 4, 8)
	if r.DegatsParts[0].Nom != "poix (inconnu)" {
		t.Errorf("inconnu : %+v", r.DegatsParts[0])
	}
}

func TestDegatsSaisis(t *testing.T) {
	atk := fiches.Attaque{Dm: "1d8", Parts: []part{{Dm: "1d6", TypeDegats: "gel"}}}
	st, a, b := duelDegats(t, "total", []res_{{Type: "sel", Mode: "amorti", Valeur: 3}, {Type: "gel", Mode: "tenace"}}, atk)
	r := frapper(t, st, a, b, 19, func(p *Action) { p.Mode = "reel" })
	if len(r.DegatsParts) != 2 || r.DegatsParts[0].Dm != "1d8" || r.DegatsParts[1].Dm != "1d6" || r.DegatsParts[0].Apres != nil {
		t.Fatalf("à saisir : %+v", r.DegatsParts)
	}
	for _, x := range []Action{{Valeur: []byte("8")}, {Valeurs: []int{1, 2, 3}}, {Valeurs: []int{4, -1}}} {
		x.Type, x.Cle = "appliquer_dm", "des"
		if err := st.Appliquer(x); err == nil {
			t.Errorf("saisie acceptée : %+v", x)
		}
	}
	// total ×2 : 10-3 = 7 ; 14 → tenace 7 ; somme 14, réduite à 13
	if err := st.Appliquer(Action{Type: "appliquer_dm", Cle: "des", Valeurs: []int{5, 7}}); err != nil {
		t.Fatal(err)
	}
	voirDegats(t, "saisie", st.Resultat, 14, 13, 7, 7)
	if b.Pv != 77 {
		t.Errorf("PV : %d", b.Pv)
	}
	// une seule part : l'ancienne forme reste acceptée
	st, a, b = duelDegats(t, "total", []res_{{Type: "sel", Mode: "amorti", Valeur: 3}}, fiches.Attaque{Dm: "1d8"})
	frapper(t, st, a, b, 10, func(p *Action) { p.Mode = "reel" })
	if err := st.Appliquer(Action{Type: "appliquer_dm", Cle: "des", Valeur: []byte("9")}); err != nil {
		t.Fatal(err)
	}
	voirDegats(t, "une part", st.Resultat, 6, 5, 6)
}

// Une dépense rejuge, parts comprises ; une capacité sans jet subit les mêmes modes, et la réduction sans
// jet une seule fois.
func TestDegatsDepenseEtCapacite(t *testing.T) {
	st, a, b := duelDegats(t, "total", []res_{{Type: "gel", Mode: "amorti", Valeur: 1}}, fiches.Attaque{Dm: "1d8", Parts: []part{{Dm: "1d6", TypeDegats: "gel"}}})
	a.Ressources = map[string]Compteur{"pc": {1, 1}}
	if r := frapper(t, st, a, b, 1, nil); r.Verdict != "miss" || r.DegatsParts != nil {
		t.Fatalf("raté : %+v", r)
	}
	a.Actives = []CapaciteActive{{Cle: "pluie", Nom: "Pluie", Action: &pack.Action{Degats: "1d6", TypeDegats: "suie", Parts: []part{{Dm: "2", TypeDegats: "gel"}}}}}
	// sans type envoyé : ceux de la capacité ; 4 + (2 − 1) = 5, réduits de 2
	dm := "1d6"
	avant := b.Pv
	if err := st.Appliquer(Action{Type: "capacite", ID: a.ID, Capacite: "pluie", Cible: b.ID, Dm: &dm}); err != nil {
		t.Fatal(err)
	}
	if l := st.Log[len(st.Log)-1].T; b.Pv != avant-3 || !strings.Contains(l, "Suie 1d6[4] = 4 ; Gel 2, Amorti 1 → 1 = 5, réduits") {
		t.Errorf("capacité : %d, %s", avant-b.Pv, l)
	}
	// l'écran retire les parts
	if err := st.Appliquer(Action{Type: "capacite", ID: a.ID, Capacite: "pluie", Cible: b.ID, Dm: &dm, Parts: &[]part{}}); err != nil {
		t.Fatal(err)
	}
	if b.Pv != avant-5 {
		t.Errorf("sans les parts : %d", avant-b.Pv)
	}
}

func TestDepenseRejugeLesParts(t *testing.T) {
	st, a, b := duelDegats(t, "total", []res_{{Type: "gel", Mode: "amorti", Valeur: 1}}, fiches.Attaque{Dm: "1d8", Parts: []part{{Dm: "1d6", TypeDegats: "gel"}}})
	a.Ressources = map[string]Compteur{"pc": {1, 1}}
	// 4 raté, +10 : 14, toujours sous le seuil de « nat » : on passe par une défense hors d'atteinte
	b.Valeurs["v.defense"] = 12
	r := frapper(t, st, a, b, 5, nil)
	if !r.typee() || r.Jet == nil {
		t.Fatalf("coup : %+v", r)
	}
	if err := st.Appliquer(Action{Type: "depense", Cle: "plus"}); err != nil {
		t.Fatal(err)
	}
	voirDegats(t, "après la dépense", st.Resultat, 7, 6, 4, 3)
}

// Une ligne renvoyée par un écran sans ses types les garde.
func TestModifierGardeLesParts(t *testing.T) {
	st, a, b := duelDegats(t, "total", nil, fiches.Attaque{Dm: "1d8", TypeDegats: "gel", Parts: []part{{Dm: "1d6"}}})
	poser := func(json_ string) fiches.Attaque {
		t.Helper()
		if err := st.Appliquer(Action{Type: "modifier", ID: a.ID, Champs: map[string]json.RawMessage{"attaques": json.RawMessage(json_)}}); err != nil {
			t.Fatal(err)
		}
		return a.Attaques[0]
	}
	if x := poser(`[{"nom":"Sabre","type":"arme","dm":"1d10"}]`); x.Dm != "1d10" || x.TypeDegats != "gel" || len(x.Parts) != 1 {
		t.Errorf("gardés : %+v", x)
	}
	if x := poser(`[{"nom":"Sabre","type":"arme","dm":"1d10","type_degats":"","parts":[]}]`); x.TypeDegats != "" || len(x.Parts) != 0 {
		t.Errorf("retirés : %+v", x)
	}
	_ = b
}

// Un effet porté par le combat donne une résistance à un combattant sans feuille, sans cumul.
func TestEffetResistance(t *testing.T) {
	st, a, b := duelDegats(t, "total", []res_{{Type: "sel", Mode: "amorti", Valeur: 1}}, fiches.Attaque{Dm: "1d8+4"})
	effet := func(origine string, v int) {
		t.Helper()
		e := &fiches.EffetActif{Origine: origine, Bonus: []fiches.BonusActif{{Cible: "resiste.sel.amorti", Valeur: v}}, Duree: modele.DureeEffet{Genre: "main"}}
		if err := st.Appliquer(Action{Type: "effet", ID: b.ID, Pose: e}); err != nil {
			t.Fatal(err)
		}
	}
	effet("Croûte", 3)
	effet("Écorce", 2)
	voirDegats(t, "la plus grande", frapper(t, st, a, b, 10, nil), 5, 4, 5)
	if l := b.Effets[0].Bonus[0].EnClair(); l != "Amorti (Sel)" {
		t.Errorf("nom : %s", l)
	}
}

// Deux attaques du même nom gardent chacune la sienne : au rafraîchissement d'un PJ comme à la saisie.
func TestAttaquesHomonymes(t *testing.T) {
	l := []fiches.Attaque{{Nom: "Lame", Type: "arme", Dm: "1d8", TypeDegats: "sel"}, {Nom: "Lame", Type: "arme", Dm: "1d8", TypeDegats: "gel", Objet: 3}, {Nom: "Lame", Type: "arme", Dm: "1d8", TypeDegats: "sel", Objet: 3}}
	a := depuis(F{Nom: "A", Init: 2, Defense: 5, Pv: 90, Attaques: l}, "pj", "", "")
	a.Ref = &Ref{Kind: "pj", ID: 7}
	st := Nouveau("Essai", []*Combattant{a}, reglesDegats("total"))
	f := FicheCombat{Nom: "A", Pv: 90, Attaques: l}
	st.RafraichirPJ(7, f, f, false)
	voir := func(quand string) {
		t.Helper()
		if x := a.Attaques; x[0].TypeDegats != "sel" || x[1].TypeDegats != "gel" || x[2].TypeDegats != "sel" {
			t.Errorf("%s : %+v", quand, x)
		}
	}
	voir("rafraîchi")
	if err := st.Appliquer(Action{Type: "modifier", ID: a.ID, Champs: map[string]json.RawMessage{"attaques": json.RawMessage(`[{"nom":"Lame","type":"arme"},{"nom":"Lame","type":"arme"},{"nom":"Lame","type":"arme"}]`)}}); err != nil {
		t.Fatal(err)
	}
	voir("modifié")
}

// Un nombre énorme ne déborde pas en soin ; un type que le pack n'a pas est refusé.
func TestDegatsBornes(t *testing.T) {
	enorme := "9223372036854775807"
	st, a, b := duelDegats(t, "total", nil, fiches.Attaque{Dm: "1d8", TypeDegats: "gel", Parts: []part{{Dm: "1d6"}}})
	nat, sel, faux := 15, "sel", "Pas un type <b>"
	parts := []part{{Dm: enorme, TypeDegats: "sel"}}
	for quoi, p := range map[string]Action{
		"part d'une attaque":   {Type: "attaque", Att: a.ID, Cible: b.ID, Mode: "manuel", Nat: &nat, Act: "G", Parts: &parts},
		"dégâts d'une attaque": {Type: "attaque", Att: a.ID, Cible: b.ID, Mode: "manuel", Nat: &nat, Act: "G", Dm: &enorme},
		"capacité":             {Type: "capacite", ID: a.ID, Cible: b.ID, Dm: &enorme, TypeDegats: &sel, Parts: &parts},
		"type illisible":       {Type: "attaque", Att: a.ID, Cible: b.ID, Mode: "manuel", Nat: &nat, Act: "G", TypeDegats: &faux},
	} {
		if err := st.Appliquer(p); err == nil || b.Pv != 90 {
			t.Errorf("%s : accepté, %d PV", quoi, b.Pv)
		}
	}
	inconnu := "poix"
	if err := st.Appliquer(Action{Type: "attaque", Att: a.ID, Cible: b.ID, Mode: "manuel", Nat: &nat, Act: "G", TypeDegats: &inconnu}); err == nil {
		t.Error("type que le pack n'a pas : accepté")
	}
	frapper(t, st, a, b, 15, func(p *Action) { p.Mode = "reel" })
	if err := st.Appliquer(Action{Type: "appliquer_dm", Cle: "des", Valeurs: []int{math.MaxInt, math.MaxInt}}); err == nil || b.Pv != 90 {
		t.Errorf("total énorme accepté : %d PV", b.Pv)
	}
}
