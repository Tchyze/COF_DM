package pack

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"slices"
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

// Les mêmes structures que les règles inventées des tests de référence de fiches et de combat.
func TestPasserelle(t *testing.T) {
	f, err := faconCOF(t).FeuilleAncienne()
	if err != nil {
		t.Fatal(err)
	}
	attendue := &ancien.Feuille{
		DefenseBase: 9, ValeurMin: 1, ValeurMax: 25, PcMax: 3, PrMax: 4, RangMax: 4,
		DesDeVie: []string{"d6", "d8", "d12"}, DeDeVie: "d8",
		Degats: map[string]string{"C": "FOR", "D": "DEX", "M": "INT"},
		Montee: &ancien.Montee{
			Pv: []string{"dv", "con", "niveau"}, PvFixe: 1, PvMin: 3, Points: 3, Couts: []int{1, 2, 3},
			CoutsOrigine: map[string][]int{"rare": {2, 3}}, NiveauMin: []int{0, 0, 4, 6}, Report: true,
			Pm:     []ancien.GainPm{{Profils: []string{"Tisseur"}, Gain: 2}},
			Etapes: []ancien.Etape{{Cle: "don", Libelle: "Don", Niveaux: []int{4}}},
		},
	}
	if !reflect.DeepEqual(f, attendue) {
		t.Errorf("feuille :\n%+v\n%+v", f, f.Montee)
	}
	c, err := faconCOF(t).CombatAncien()
	if err != nil {
		t.Fatal(err)
	}
	combat := &ancien.Combat{De: 20, EchecNaturel: 1, CritiqueDm: 3, Chance: 6, BudgetActions: true, Etats: []ancien.EtatCombat{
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
}

func TestPasserelleReposEtOrigines(t *testing.T) {
	p := faconCOF(t)
	p.Repos = []Repos{
		{Cle: "halte", Nom: "Halte", Aide: "Une heure.", Cout: map[string]string{"pr": "1"}, De: "champ.dv",
			Rend: map[string]string{"pv": "de_lance + mod.con + niveau"}},
		{Cle: "nuit", Nom: "Nuit", NouveauJour: true, Rend: map[string]string{"pv": "ressource.pv.max", "pm": "ressource.pm.max", "pr": "1"}},
	}
	p.Parcours.Types = append(p.Parcours.Types, TypeParcours{Cle: "rare", Nom: "Rare", RangMax: 4, Origine: true})
	if _, err := p.Compiler(); err != nil {
		t.Fatal(err)
	}
	f, err := p.FeuilleAncienne()
	if err != nil {
		t.Fatal(err)
	}
	attendus := []ancien.Repos{
		{Cle: "halte", Libelle: "Halte", Aide: "Une heure.", CoutPr: 1, Pv: []string{"dv", "con", "niveau"}},
		{Cle: "nuit", Libelle: "Nuit", PvMax: true, PmMax: true, GainPr: 1, NouveauJour: true},
	}
	if !reflect.DeepEqual(f.Repos, attendus) || !slices.Equal(f.OriginesVoie, []string{"rare"}) {
		t.Errorf("repos %+v, origines %v", f.Repos, f.OriginesVoie)
	}
}

// Ce que l'ancien code ne sait pas calculer est refusé, jamais approché.
func TestPasserelleRefus(t *testing.T) {
	cas := map[string]func(*Pack){
		"derivees.0.formule":      func(p *Pack) { p.Derivees[0].Formule = "9 + mod.dex + div(niveau, 30)" },
		"derivees.2.formule":      func(p *Pack) { p.Derivees[2].Formule = "min(niveau, 10) + mod.for" },
		"caracteristiques.0.mod":  func(p *Pack) { p.Caracteristiques[0].Mod = "min(div(valeur - 10, 2), 7)" },
		"progression.cout_rang":   func(p *Pack) { p.Progression.CoutRang = "niveau > 90 ? 2 : 1" },
		"progression.rang_permis": func(p *Pack) { p.Progression.RangPermis = "niveau >= rang && niveau < 500" },
		"progression.gains.0.formule": func(p *Pack) {
			p.Progression.Gains[0].Formule = "max(1, de_saisi + mod.con)"
		},
		"attaques.2.degats_plus":   func(p *Pack) { p.Attaques[2].DegatsPlus = "mod_de(champ.carac_magie)" },
		"jets.0.paliers":           func(p *Pack) { p.Jets[0].Paliers[2].Si = "total >= defense" },
		"jets.0.depenses.0.valeur": func(p *Pack) { p.Jets[0].Depenses[0].Valeur = "niveau" },
		"combat.reduction":         func(p *Pack) { p.Combat.Reduction = "degats - cible.champ.rd" },
		"combat.etats.2.bonus":     func(p *Pack) { p.Combat.Etats[2].Bonus[1].Valeur = "-1" },
		"ressources":               func(p *Pack) { p.Ressources = p.Ressources[:3] },
		"caracteristiques":         func(p *Pack) { p.Caracteristiques = p.Caracteristiques[:5] },
	}
	for chemin, casser := range cas {
		p := faconCOF(t)
		casser(p)
		_, err := p.FeuilleAncienne()
		if err == nil {
			_, err = p.CombatAncien()
		}
		var e *Erreur
		if !errors.As(err, &e) || e.Chemin != chemin || !e.NonJouable {
			t.Errorf("%s : %v", chemin, err)
		}
	}
	if _, err := lu(t).FeuilleAncienne(); err == nil {
		t.Error("un pack d'une autre famille est accepté")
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
