package pack

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/pack/ancien"
)

func faconCOF(t *testing.T) *Pack {
	data, err := os.ReadFile("testdata/facon-cof.json")
	if err != nil {
		t.Fatal(err)
	}
	p, err := Lire(data)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// Les mêmes structures que les règles inventées des tests de référence du combat.
func TestPasserelle(t *testing.T) {
	c, err := faconCOF(t).CombatAncien()
	if err != nil {
		t.Fatal(err)
	}
	combat := &ancien.Combat{De: 20, EchecNaturel: 1, CritiqueDm: 3, Chance: 6, BudgetActions: true, Caracs: c.Caracs, Etats: []ancien.EtatCombat{
		{Nom: "Fourbu", De: 12},
		{Nom: "Vaseux", De: 8},
		{Nom: "Ébloui", Att: -4, AttDistance: -9, Def: -3, Init: -6},
		{Nom: "Sonné", Def: -3, Bloque: true},
		{Nom: "Pétrifié", Bloque: true, CritiqueAuto: true},
		{Nom: "Pataud", UneAction: true},
		{Nom: "Ahuri", Def: -2, Bloque: true, Fin: "round"},
		{Nom: "En garde", Def: 2, Fin: "tour", Action: "A"},
		{Nom: "Retranché", Def: 5, Fin: "tour", Action: "L"},
	}}
	if !reflect.DeepEqual(c, combat) {
		t.Errorf("combat : %+v", c)
	}
	if n, ok := c.NomCarac("sag"); len(c.Caracs) != 6 || !ok || n == "" {
		t.Errorf("caractéristiques : %+v", c.Caracs)
	}
}

// Ce que l'ancien code ne sait pas calculer est refusé, jamais approché.
func TestPasserelleRefus(t *testing.T) {
	cas := map[string]func(*Pack){
		"jets.0.paliers":           func(p *Pack) { p.Jets[0].Paliers[2].Si = "total >= defense" },
		"jets.0.depenses.0.valeur": func(p *Pack) { p.Jets[0].Depenses[0].Valeur = "niveau" },
		"combat.reduction":         func(p *Pack) { p.Combat.Reduction = "degats - cible.champ.rd" },
		"combat.etats.2.bonus":     func(p *Pack) { p.Combat.Etats[2].Bonus[1].Valeur = "-1" },
		"ressources":               func(p *Pack) { p.Ressources = p.Ressources[:2] },
		"caracteristiques":         func(p *Pack) { p.Caracteristiques = p.Caracteristiques[:5] },
	}
	for chemin, casser := range cas {
		p := faconCOF(t)
		casser(p)
		x, err := p.Traduire()
		if err != nil || x.Combat != nil {
			t.Errorf("%s : %v, combat gardé", chemin, err)
		}
		err = x.CombatRefuse
		var e *Erreur
		if !errors.As(err, &e) || e.Chemin != chemin || !e.NonJouable {
			t.Errorf("%s : %v", chemin, err)
		}
	}
	// un pack d'une autre famille : sa feuille marche, pas ses combats
	if x, err := lu(t).Traduire(); err != nil || x.CombatRefuse == nil || x.Combat != nil {
		t.Errorf("autre famille : %+v %v", x, err)
	}
}

type casReference struct {
	Demande json.RawMessage `json:"demande"`
	Sortie  json.RawMessage `json:"sortie"`
}

func reference(t *testing.T, fichier string) []casReference {
	data, err := os.ReadFile("testdata/reference/" + fichier)
	if err != nil {
		t.Fatal(err)
	}
	var l []casReference
	if err := json.Unmarshal(data, &l); err != nil || len(l) == 0 {
		t.Fatal(fichier, err)
	}
	return l
}

func generiqueDe(t *testing.T, v any) any {
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// Sorties figées de l'ancien créateur (regles.Creation.Calculer), sur les mêmes tables inventées.
func TestCreaturesReference(t *testing.T) {
	p := faconCOF(t)
	for i, cas := range reference(t, "creatures.json") {
		var a struct {
			Taille, Archetype, Categorie string
			TypeBoss                     string         `json:"type_boss"`
			RangsBoss                    int            `json:"rangs_boss"`
			Voies                        map[string]int `json:"voies"`
			SupMagie                     string         `json:"sup_magie"`
			Int, Sag, Cha                int
			AttMultiple                  bool `json:"attaque_multiple"`
		}
		if err := json.Unmarshal(cas.Demande, &a); err != nil {
			t.Fatal(err)
		}
		d := DemandeCreature{Taille: strings.ToLower(a.Taille), Archetype: strings.ToLower(a.Archetype),
			Valeurs: map[string]int{"int": a.Int, "sag": a.Sag, "cha": a.Cha}, Superieure: strings.ToLower(a.SupMagie),
			Ajouts: []Pris{{Groupe: "boss", Cle: a.TypeBoss, Rang: a.RangsBoss}}}
		for k, r := range a.Voies {
			d.Ajouts = append(d.Ajouts, Pris{Groupe: "voie", Cle: k, Rang: r})
		}
		if a.AttMultiple {
			d.Options = []string{"attaque_multiple"}
		}
		c, err := p.CalculerCreature(d)
		if err != nil {
			t.Fatal(i, err)
		}
		carac := map[string]int{}
		for _, k := range caracsCOF {
			carac[strings.ToUpper(k)] = c.Valeurs[k]
		}
		sortie := map[string]any{
			"nc": c.Puissance, "carac": carac, "superieures": append([]string{}, majuscules(c.Superieures)...),
			"defense": c.Valeurs["defense"], "pv": c.Valeurs["pv"], "init": c.Valeurs["initiative"], "rd": c.Valeurs["rd"],
			"att": c.Valeurs["att_contact"], "dm": c.Degats, "conception": c.Conception, "capacites": c.Capacites,
			"detail": c.Detail, "alertes": c.Alertes,
		}
		var attendue any
		if err := json.Unmarshal(cas.Sortie, &attendue); err != nil {
			t.Fatal(err)
		}
		if obtenue := generiqueDe(t, sortie); !reflect.DeepEqual(obtenue, attendue) {
			b, _ := json.Marshal(obtenue)
			t.Errorf("créature %d :\n%s\n%s", i, b, cas.Sortie)
		}
	}
	for _, d := range []DemandeCreature{{Taille: "naine"}, {Taille: "moyenne", Archetype: "rond"}} {
		if _, err := p.CalculerCreature(d); err == nil {
			t.Errorf("acceptée : %+v", d)
		}
	}
}

// Sorties figées de l'ancienne évaluation des rencontres.
func TestRencontresReference(t *testing.T) {
	p := faconCOF(t)
	for i, cas := range reference(t, "rencontres.json") {
		var d DemandeRencontre
		var attendue any
		if err := json.Unmarshal(cas.Demande, &d); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(cas.Sortie, &attendue); err != nil {
			t.Fatal(err)
		}
		if obtenue := generiqueDe(t, p.Rencontre.Evaluer(d)); !reflect.DeepEqual(obtenue, attendue) {
			t.Errorf("rencontre %d : %v\n%s", i, obtenue, cas.Sortie)
		}
	}
}

func majuscules(l []string) []string {
	var out []string
	for _, x := range l {
		out = append(out, strings.ToUpper(x))
	}
	return out
}
