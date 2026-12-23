package combat

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// Les tests parlent d'un jeu inventé, façon COF (internal/pack/testdata/facon-cof.json) : ce fichier est
// le seul à passer des noms courts qu'ils emploient aux clés du pack.

// reglesDuPack : le pack d'exemple, changé si besoin, compilé pour le combat.
func reglesDuPack(change func(*pack.Pack)) *Regles {
	data, err := os.ReadFile("../pack/testdata/facon-cof.json")
	if err != nil {
		panic(err)
	}
	p, err := pack.Lire(data)
	if err != nil {
		panic(err)
	}
	if change != nil {
		change(p)
		if data, err = json.Marshal(p); err != nil {
			panic(err)
		}
		if p, err = pack.Lire(data); err != nil {
			panic(err)
		}
	}
	rg, err := NouvellesRegles(p)
	if err != nil {
		panic(err)
	}
	return rg
}

// F : une fiche sous les noms courts des tests.
type F struct {
	ID                              int64
	Nom                             string
	Init, Defense, Pv, Rd, Crit, Pc int
	BonusCrit                       int
	PvActuel                        *int
	Pm, PmMax, Sag                  int
	Attaques                        []fiches.Attaque
	Capacites                       string
	Voies, Superieures              []string
	Carac                           map[string]int
	Actives                         []CapaciteActive
	Sbire                           bool
	Effets                          []fiches.EffetActif
}

func (f F) fiche() *FicheCombat {
	v := map[string]int{"v.initiative": f.Init, "v.defense": f.Defense, "champ.rd": f.Rd, "carac.sag": f.Sag}
	for k, n := range f.Carac {
		v["mod."+k] = n
	}
	return &FicheCombat{ID: f.ID, Nom: f.Nom, Pv: f.Pv, PvActuel: f.PvActuel, Crit: f.Crit, BonusCrit: f.BonusCrit, Valeurs: v,
		Ressources: map[string]Compteur{"pm": {Actuel: f.Pm, Max: f.PmMax}, "pc": {Actuel: f.Pc}},
		Attaques:   f.Attaques, Capacites: f.Capacites, Voies: f.Voies, Superieures: f.Superieures, Actives: f.Actives,
		Sbire: f.Sbire, Effets: f.Effets}
}

func depuis(f F, camp, nom, kind string) *Combattant { return DepuisFiche(*f.fiche(), camp, nom, kind) }

func groupe(f F, qte int, camp, kind string, deja map[string]*Combattant) []*Combattant {
	return InstancierGroupe(*f.fiche(), qte, camp, kind, deja)
}

func (c *Combattant) val(k string) int { return c.Valeurs[k] }

func (c *Combattant) res(k string) Compteur { return c.Ressources[k] }

var nomsCourts = map[string]string{"pv": "ressource.pv.max", "pm": "ressource.pm.max", "def": "v.defense", "init": "v.initiative",
	"rd": "champ.rd", "att_c": "v.att_contact", "att_d": "v.att_distance", "att_m": "v.att_magie", "dm": "degats",
	"dm_c": "degats.contact", "dm_d": "degats.distance", "dm_m": "degats.magie", "arme_att": "arme.attaque", "arme_dm": "arme.degats"}

// bonus : un bonus figé, donné par le nom court de sa cible ; « att » est le groupe de toutes les
// attaques.
func bonus(cible string, valeur int) fiches.BonusActif {
	if cible == "att" {
		return fiches.BonusActif{Cible: "groupe.attaques", Valeur: valeur, Nom: "ATK", Vise: []string{"v.att_contact", "v.att_distance", "v.att_magie"}}
	}
	if k, ok := nomsCourts[cible]; ok {
		return fiches.BonusActif{Cible: k, Valeur: valeur, Nom: strings.ToUpper(cible)}
	}
	return fiches.BonusActif{Cible: "carac." + strings.ToLower(cible), Valeur: valeur}
}

// Le pack minimal embarqué se compile, et les cibles d'un effet viennent du pack.
func TestReglesDuPack(t *testing.T) {
	if rg, err := NouvellesRegles(nil); err != nil || rg.Vie() != "pv" || len(rg.Pack.Attaques) != 3 {
		t.Fatalf("minimal : %v", err)
	}
	l := strings.Join(essai.Cibles(), " ")
	if l != "ressource.pv.max ressource.pm.max ressource.pc.max v.initiative v.defense champ.rd v.att_contact v.att_distance v.att_magie degats degats.contact degats.distance degats.magie arme.attaque arme.degats" {
		t.Errorf("cibles : %s", l)
	}
	if v := strings.Join(essai.Valeurs(), " "); v != "v.initiative v.defense champ.rd" {
		t.Errorf("valeurs : %s", v)
	}
}
