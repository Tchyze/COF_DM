package combat

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// Nomme : une clé du pack et son nom court.
type Nomme struct {
	Cle string `json:"cle"`
	Nom string `json:"nom"`
}

// VueAttaque : un type d'attaque, tel qu'un écran le propose.
type VueAttaque struct {
	Nomme
	Jet    string `json:"jet"`
	Contre string `json:"contre,omitempty"` // nom de ce qu'elle vise (« DEF »)
	Valeur string `json:"valeur,omitempty"` // et sa clé, sur la cible (« v.x »), quand c'est une valeur seule
	// Lit : les valeurs de l'attaquant que comprend son bonus ; Critique : le jet lit le « critique sur »
	Lit      []string `json:"lit"`
	Critique bool     `json:"critique"`
	// Defenses : ce que la cible peut opposer, au choix du MJ ; JetDefense : le jet qu'elle lance alors
	Defenses   []Nomme `json:"defenses"`
	JetDefense string  `json:"jet_defense,omitempty"`
	// Paliers : ceux de son jet, à qui une arme peut donner sa table
	Paliers []Nomme `json:"paliers,omitempty"`
	// Ressource : la jauge qu'elle vise au lieu de la vie ; Encaissement : ce que la cible peut faire
	// ensuite, et le jet qu'elle lance alors
	Ressource       *Nomme `json:"ressource,omitempty"`
	Encaissement    string `json:"encaissement,omitempty"`
	JetEncaissement string `json:"jet_encaissement,omitempty"`
}

// VueDemande : une sauvegarde ou une perte que le MJ peut demander. Ressource : celle que coûte une
// perte ; Paliers : ceux de son jet, à qui un montant peut être donné.
type VueDemande struct {
	Nomme
	Jet       string  `json:"jet"`
	Ressource *Nomme  `json:"ressource,omitempty"`
	Paliers   []Nomme `json:"paliers,omitempty"`
}

// VueTest : un test du pack ; Divers, Difficulte : son jet les lit, il y a donc de quoi les saisir.
type VueTest struct {
	pack.Test
	Divers     bool `json:"divers,omitempty"`
	Difficulte bool `json:"difficulte,omitempty"`
}

func (rg *Regles) vueTest(t pack.Test) VueTest {
	noms := rg.nomsDuJet(t.Jet)
	return VueTest{t, slices.Contains(noms, "divers"), slices.Contains(noms, "difficulte")}
}

// VueTable : une table que le MJ peut lancer. Joueurs : son résultat se montre à la table.
type VueTable struct {
	Nomme
	Des     string `json:"des"`
	Joueurs bool   `json:"joueurs,omitempty"`
}

// VueEtat : un état du pack ; Modifs : ce qu'il ajoute à chaque valeur, quand c'est un nombre.
type VueEtat struct {
	pack.Etat
	Modifs map[string]int `json:"modifs,omitempty"`
}

// Vue : ce qu'un écran montre des règles du combat. Rien n'y est à calculer : le serveur fait foi.
type Vue struct {
	// Regles : le pack parle du combat ; sinon le combat est minimal
	Regles    bool         `json:"regles"`
	Vie       Nomme        `json:"vie"`
	De        int          `json:"de"` // faces du dé d'une attaque (0 : le pack ne le dit pas d'avance)
	Attaques  []VueAttaque `json:"attaques"`
	NonGerees []string     `json:"non_gerees"`
	// Ressources : celles que le combat suit, sans la vie ; Afficheur : celles que voit la table
	Ressources []Nomme `json:"ressources"`
	Afficheur  []Nomme `json:"afficheur"`
	// Valeurs : celles d'un combattant sans feuille, à montrer et à saisir ; Caracs : celles qui se
	// testent, sous le nom de la valeur que lit le test (« mod.x » ou « carac.x »)
	Valeurs     []Nomme      `json:"valeurs"`
	Caracs      []Nomme      `json:"caracs"`
	Test        string       `json:"test"` // jet du test de caractéristique (vide : aucun)
	Superieures bool         `json:"superieures"`
	Superieure  string       `json:"superieure,omitempty"` // la variante d'une caractéristique supérieure
	Sauvegardes []VueDemande `json:"sauvegardes"`
	Pertes      []VueDemande `json:"pertes"`
	Initiative  string       `json:"initiative"` // la valeur qui sert d'initiative (vide : une formule)
	// JetInitiative : le jet qui donne l'ordre (vide : l'initiative est calculée)
	JetInitiative string     `json:"jet_initiative,omitempty"`
	Egalite       []string   `json:"egalite"`   // comment elle se départage, en clair
	Budget        [][]string `json:"budget"`    // vide : libre
	Reduction     string     `json:"reduction"` // la valeur que lit la réduction des dégâts (« RD »), si elle est seule
	Etats         []VueEtat  `json:"etats"`
	Jets          []pack.Jet `json:"jets"`
	// Tests, Tables, Reserves : ceux du pack ; Competences : ce que visent les tests
	Tests       []VueTest         `json:"tests,omitempty"`
	Competences []pack.Competence `json:"competences,omitempty"`
	Tables      []VueTable        `json:"tables,omitempty"`
	Reserves    []pack.Reserve    `json:"reserves,omitempty"`
	Cibles      []Nomme           `json:"cibles"` // ce qu'un effet peut viser en combat
	// TypesDegats, ModesDegats : ceux du pack ; une résistance est « resiste.<type>.<mode> »
	TypesDegats []Nomme `json:"types_degats,omitempty"`
	ModesDegats []Nomme `json:"modes_degats,omitempty"`
	// ValeursArme : ce que porte une arme et que lisent les règles
	ValeursArme []pack.ValeurArme `json:"valeurs_arme,omitempty"`
}

// SansCombat : le pack n'a pas de section « combat », et celle du mini-pack ne va pas à ses valeurs.
func (rg *Regles) SansCombat() bool { return rg.Pack.Combat == nil }

// Vue des règles, pour les écrans du MJ : faite une fois, à ne pas modifier.
func (rg *Regles) Vue() Vue {
	rg.vueFaite.Do(func() { rg.vue = rg.faireVue() })
	return rg.vue
}

func (rg *Regles) faireVue() Vue {
	p := rg.Pack
	v := Vue{Regles: !rg.minimal && !rg.SansCombat(), Vie: Nomme{rg.vie, rg.nomRessource(rg.vie)}, De: rg.De(), Attaques: []VueAttaque{}, NonGerees: rg.NonGerees(),
		Ressources: []Nomme{}, Afficheur: []Nomme{}, Valeurs: []Nomme{}, Caracs: []Nomme{}, Egalite: []string{}, Budget: rg.budget(), Etats: []VueEtat{}, Jets: p.Jets, Cibles: []Nomme{},
		Sauvegardes: []VueDemande{}, Pertes: []VueDemande{}}
	if v.NonGerees == nil {
		v.NonGerees = []string{}
	}
	if v.Budget == nil {
		v.Budget = [][]string{}
	}
	for i := range p.Attaques {
		a := &p.Attaques[i]
		x := VueAttaque{Nomme: Nomme{a.Cle, a.Nom}, Jet: a.Jet, Contre: rg.nomContre(a)}
		if n, ok := strings.CutPrefix(strings.TrimSpace(a.Contre), "cible."); ok && slices.Contains(rg.valeurs, n) {
			x.Valeur = n
		}
		x.Lit = []string{}
		for _, d := range p.Derivees {
			if rg.viseAttaque(a.Cle, "v."+d.Cle) {
				x.Lit = append(x.Lit, "v."+d.Cle)
			}
		}
		x.Critique = slices.Contains(rg.nomsDuJet(a.Jet), "crit")
		x.Defenses = []Nomme{}
		for _, d := range a.Defenses {
			x.Defenses = append(x.Defenses, Nomme{d.Cle, d.Nom})
		}
		if j := rg.jets[a.Jet]; j != nil && len(a.Defenses) > 0 {
			x.JetDefense = j.Opposant()
		}
		if len(p.Tables) > 0 {
			x.Paliers = rg.paliers(a.Jet)
		}
		if a.Ressource != "" && a.Ressource != rg.vie {
			x.Ressource = &Nomme{a.Ressource, rg.nomRessource(a.Ressource)}
		}
		if a.Encaissement != nil {
			x.Encaissement, x.JetEncaissement = a.Encaissement.Nom, a.Encaissement.Jet
		}
		v.Attaques = append(v.Attaques, x)
	}
	for _, k := range rg.suivi {
		v.Ressources = append(v.Ressources, Nomme{k, rg.nomRessource(k)})
	}
	for _, n := range rg.valeurs {
		v.Valeurs = append(v.Valeurs, Nomme{n, rg.Nom(n)})
	}
	for _, c := range p.Caracteristiques {
		if rg.libre {
			break // celle du pack minimal ne sert qu'à départager
		}
		k := "carac." + c.Cle
		if c.Mod != "" {
			k = "mod." + c.Cle
		}
		v.Caracs = append(v.Caracs, Nomme{k, rg.Nom(k)})
	}
	for _, c := range rg.Cibles() {
		v.Cibles = append(v.Cibles, Nomme{c, p.NomCible(c)})
	}
	for _, t := range p.Tests {
		v.Tests = append(v.Tests, rg.vueTest(t))
	}
	if rg.TesteCompetences() {
		v.Competences = p.Competences
	}
	for _, t := range p.Tables {
		v.Tables = append(v.Tables, VueTable{Nomme{t.Cle, t.Nom}, t.Des, t.Joueurs})
	}
	v.ValeursArme = p.ValeursArme
	if x := rg.jetInitiative(); x != nil {
		v.JetInitiative = x.Jet
	}
	if c := p.Combat; c != nil {
		v.Reserves = c.Reserves
		for _, x := range c.TypesDegats {
			v.TypesDegats = append(v.TypesDegats, Nomme{x.Cle, x.Nom})
		}
		for _, x := range c.ModesDegats {
			v.ModesDegats = append(v.ModesDegats, Nomme{x.Cle, x.Nom})
		}
		for _, k := range c.Afficheur {
			v.Afficheur = append(v.Afficheur, Nomme{k, rg.nomRessource(k)})
		}
		if n := strings.TrimSpace(c.Initiative); slices.Contains(rg.valeurs, n) {
			v.Initiative = n
		}
		for i, x := range c.Egalite {
			if x == "camp" {
				v.Egalite = append(v.Egalite, "les PJ agissent avant les autres")
				continue
			}
			nom := x
			if l := deFiche(rg.prog.Noms(fmt.Sprintf("combat.egalite.%d", i))); len(l) == 1 {
				nom = rg.Nom(l[0])
			}
			v.Egalite = append(v.Egalite, "entre deux PJ, la plus haute valeur de "+nom)
		}
		if l := deFiche(rg.prog.Noms("combat.reduction")); len(l) == 1 {
			v.Reduction = rg.Nom(l[0])
		}
		for _, e := range c.Etats {
			x := VueEtat{Etat: e, Modifs: map[string]int{}}
			for _, b := range e.Bonus {
				if n, err := strconv.Atoi(strings.TrimSpace(b.Valeur)); err == nil {
					if _, _, resiste := modele.CibleResistance(b.Cible); resiste {
						continue
					}
					for _, k := range rg.cibles(b.Cible) {
						x.Modifs[k] += n
					}
				}
			}
			v.Etats = append(v.Etats, x)
		}
		if c.Test != nil {
			v.Test, v.Superieures, v.Superieure = c.Test.Jet, c.Test.Superieure != "", c.Test.Superieure
		}
		for _, x := range c.Sauvegardes {
			v.Sauvegardes = append(v.Sauvegardes, VueDemande{Nomme: Nomme{x.Cle, x.Nom}, Jet: x.Jet})
		}
		for _, x := range c.Pertes {
			v.Pertes = append(v.Pertes, VueDemande{Nomme: Nomme{x.Cle, x.Nom}, Jet: x.Jet, Ressource: &Nomme{x.Ressource, rg.nomRessource(x.Ressource)}, Paliers: rg.paliers(x.Jet)})
		}
	}
	return v
}
