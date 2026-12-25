// Package combat déroule un combat : initiative, tours, attaques, dégâts, états,
// tests de caractéristique, récapitulatif. Il ne contient aucune donnée des livres ni aucune clé d'un
// jeu : attaques, valeurs, ressources, jets et états viennent du pack système de l'univers (regles.go).
// Sans pack, un pack minimal embarqué le remplace : ni état prédéfini, ni critique, ni point de
// chance, ni budget d'actions.
//
// L'état d'un combat est sérialisé en JSON. Le serveur est la seule source de vérité : les clients
// envoient des actions, le moteur les applique.
package combat

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Tchyze/cof_dm/internal/des"
	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/formules"
	"github.com/Tchyze/cof_dm/internal/jets"
	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/pack"
)

var rang = map[string]int{"pj": 0, "allie": 1, "ennemi": 2}

// ErrAction : action refusée, le message est affiché tel quel.
type ErrAction string

func (e ErrAction) Error() string { return string(e) }

// Duree d'un état : 0 = sans limite (sérialisé « true »).
type Duree int

func (d Duree) MarshalJSON() ([]byte, error) {
	if d <= 0 {
		return []byte("true"), nil
	}
	return []byte(strconv.Itoa(int(d))), nil
}

func (d *Duree) UnmarshalJSON(b []byte) error {
	s := string(b)
	if s == "true" || s == "false" || s == "null" {
		*d = 0
		return nil
	}
	n, err := strconv.Atoi(s)
	*d = Duree(n)
	return err
}

type Ref struct {
	Kind string `json:"kind"`
	ID   int64  `json:"id"`
}

type Combattant struct {
	ID   string `json:"id"`
	Nom  string `json:"nom"`
	Camp string `json:"camp"`
	Ref  *Ref   `json:"ref"`
	// PvMax, Pv : la ressource qui a le rôle « vie » ; Ressources : les autres, par clé du pack
	PvMax      int                 `json:"pvMax"`
	Pv         int                 `json:"pv"`
	Ressources map[string]Compteur `json:"ressources,omitempty"`
	// Valeurs : ce que les règles du combat lisent de lui, sous leur nom dans une formule (« v.x »,
	// « champ.x », « mod.x »…) ; Textes : ses champs qui ne sont pas des nombres
	Valeurs   map[string]int `json:"valeurs"`
	Textes    map[string]any `json:"textes,omitempty"`
	Crit      int            `json:"crit"`
	BonusCrit int            `json:"bonus_crit,omitempty"` // somme des bonus « crit » de sa feuille
	// Pertes : ce que le voir coûte, par clé de perte puis par palier, « reussite » ou « echec » (monstre)
	Pertes      map[string]map[string]string `json:"pertes,omitempty"`
	Superieures []string                     `json:"superieures,omitempty"`
	Attaques    []fiches.Attaque             `json:"attaques"`
	// ASaisir : ce que le pack demande et que la feuille de ce PJ n'a pas ; Inconnues : les valeurs qui en
	// dépendent, sous leur nom dans une formule. Rien ne les remplace (a_saisir.go).
	ASaisir   []Nomme  `json:"a_saisir,omitempty"`
	Inconnues []string `json:"inconnues,omitempty"`
	// Resistances : les modes de dégâts qui s'appliquent à lui (monstre, ou feuille d'un PJ)
	Resistances []modele.Resistance `json:"resistances,omitempty"`
	Capacites   string              `json:"capacites"`
	Voies       []string            `json:"voies,omitempty"`   // capacités acquises dans ses voies (PJ)
	Utilise     []string            `json:"utilise,omitempty"` // capacités à usage limité déjà utilisées ce combat
	Actives     []CapaciteActive    `json:"actives,omitempty"` // capacités de la bibliothèque qui agissent en combat (PJ)
	Usages      map[string]int      `json:"usages,omitempty"`  // utilisations de ces capacités dans ce combat, par clé
	Etats       map[string]Duree    `json:"etats"`
	Effets      []EffetCombat       `json:"effets,omitempty"` // effets temporaires (voir effets.go)
	Act         map[string]bool     `json:"act"`
	Init        *JetInitiative      `json:"init,omitempty"` // l'initiative lancée, quand le pack en demande une
	Cible       *string             `json:"cible"`
	// Ce que la table en voit (afficheur, page des joueurs) : le nom d'affichage (vide : son nom),
	// caché tant que le MJ ne l'a pas révélé, sbire : disparaît dès qu'il tombe au lieu de rester grisé.
	Alias string `json:"alias,omitempty"`
	Cache bool   `json:"cache,omitempty"`
	Sbire bool   `json:"sbire,omitempty"`
}

// NomVu : le nom que la table voit.
func (c *Combattant) NomVu() string {
	if a := strings.TrimSpace(c.Alias); a != "" {
		return a
	}
	return c.Nom
}

type LigneLog struct {
	R int    `json:"r"`
	K string `json:"k"`
	T string `json:"t"`
}

// Resultat : l'attaque en cours. Verdict : hit, crit (une réussite au-delà de la simple réussite) ou
// miss ; Palier : le nom que lui donne le pack. Type : la clé du type d'attaque.
type Resultat struct {
	Verdict     string `json:"verdict"`
	Palier      string `json:"palier"`
	CalcAffiche string `json:"calc"`
	Calc        string `json:"calc_base"`
	Total       int    `json:"total"`
	Seuil       int    `json:"seuil"`
	SeuilNom    string `json:"seuil_nom"` // « DEF »
	De          int    `json:"de"`
	DmExpr      string `json:"dm_expr"`
	// TypeDegats : le type de la part principale ; Parts : les dégâts en plus ; DegatsParts : le détail
	// part par part (avant les dés de la table : ce qu'il faut saisir, dans l'ordre)
	TypeDegats  string              `json:"type_degats,omitempty"`
	Parts       []modele.PartDegats `json:"parts,omitempty"`
	DegatsParts []PartSubie         `json:"degats_parts,omitempty"`
	AutoCrit    bool                `json:"auto_crit"`
	Type        string              `json:"type"`
	Nat         int                 `json:"nat"`
	Attaque     string              `json:"attaque"`
	// Depenses : ce qui a été payé après le jet ; Permises : ce qui peut encore l'être
	Depenses []string         `json:"depenses,omitempty"`
	Permises []DepensePermise `json:"permises,omitempty"`
	DmDetail *string          `json:"dm_detail"`
	Brut     *int             `json:"brut"`
	Final    *int             `json:"final"`
	Evt      int              `json:"evt"` // numéro de l'événement d'attaque (à partir de 1)
	Cible    string           `json:"cible"`
	Att      string           `json:"att"`
	Applique *int             `json:"applique"`
	SansDm   bool             `json:"sans_dm"`
	// Retire : ce que la cible retire à tous dégâts (« RD 2 »), quand la réduction est un nombre fixe
	Retire int `json:"retire,omitempty"`
	// Variantes appliquées au jet, et celles qui se sont annulées (leurs noms)
	Variantes []string `json:"variantes,omitempty"`
	Annulees  []string `json:"annulees,omitempty"`
	// Defense : ce que la cible oppose ; Contree : le jet était réussi, mais la défense l'emporte
	Defense *JetDefense `json:"defense,omitempty"`
	Contree bool        `json:"contree,omitempty"`
	// DmJet : ce que le jet ajoute aux dégâts, après le facteur du palier, dés saisis compris
	DmJet int `json:"dm_jet,omitempty"`
	// DmPlus : les dés que le palier ajoute, jamais multipliés ; leur total et leur détail
	DmPlus       string `json:"dm_plus,omitempty"`
	DmPlusTotal  int    `json:"dm_plus_total,omitempty"`
	DmPlusDetail string `json:"dm_plus_detail,omitempty"`
	// DmALancer : ce que la table lance, quand le palier relance les dés de l'arme
	DmALancer string `json:"dm_a_lancer,omitempty"`
	// Ressource : la jauge visée au lieu de la vie, et son nom
	Ressource string `json:"ressource,omitempty"`
	Jauge     string `json:"jauge,omitempty"`
	// Encaissement : ce que la cible peut faire avant de subir (nil : rien)
	Encaissement *EncaissementEnCours `json:"encaissement,omitempty"`
	// EffetsCoup : ce que change le coup lui-même, selon ce qui est subi ; il part avec les dégâts
	EffetsCoup   []EffetPret `json:"effets_coup,omitempty"`
	Localisation string      `json:"localisation,omitempty"`
	Mention      string      `json:"mention,omitempty"` // les variantes que le MJ a choisies, pour le journal
	DmReel       bool        `json:"dm_reel"`           // dés réels : les dégâts sont lancés à la table, puis saisis
	Jet          *JetEnCours `json:"jet,omitempty"`
	// Tables : palier → table, celles de l'arme et du type d'attaque ; Table : celle que propose le verdict
	Tables map[string]string `json:"tables,omitempty"`
	Table  *Nomme            `json:"table,omitempty"`
	// Effets : ce que le verdict change aux jauges ; il part avec les dégâts, ou seul
	Effets      []EffetPret `json:"effets,omitempty"`
	EffetsFaits bool        `json:"effets_faits,omitempty"`
}

// JetEnCours : un jet du pack, et ce que lisaient ses formules quand il a été lancé : une dépense, ou
// des dégâts saisis plus tard, se jugent sur la même situation.
type JetEnCours struct {
	jets.Resultat
	Lus      valeursLues `json:"lus"`
	FacesMax int         `json:"faces_max,omitempty"`
	Plus     int         `json:"plus,omitempty"`
}

// Lance : un jet du pack lancé pour un combattant (défense, sauvegarde, perte), tel qu'on le montre.
type Lance struct {
	ID        string      `json:"id"`
	Nom       string      `json:"nom"`
	Calc      string      `json:"calc"`
	De        int         `json:"de"`
	Nat       int         `json:"nat"`
	Total     int         `json:"total"`
	Seuil     *int        `json:"seuil,omitempty"`
	Palier    string      `json:"palier"`
	Reussi    bool        `json:"reussi"`
	Variantes []string    `json:"variantes,omitempty"`
	Annulees  []string    `json:"annulees,omitempty"`
	Depenses  []string    `json:"depenses,omitempty"`
	Jet       *JetEnCours `json:"jet,omitempty"`
	Mention   string      `json:"mention,omitempty"`
}

// JetDefense : ce qu'une cible oppose à une attaque. Gagne : elle l'emporte ; Ecart : la marge de
// l'attaquant moins la sienne.
type JetDefense struct {
	Cle   string `json:"cle"`
	Nom   string `json:"nom"`
	Gagne bool   `json:"gagne"`
	Ecart int    `json:"ecart"`
	Lance `json:"jet"`
}

func (j *JetEnCours) demande(rg *Regles, c *Combattant) jets.Demande {
	d := jets.Demande{Valeurs: j.Lus, FacesMax: j.FacesMax, Plus: j.Plus}
	// un pack importé depuis peut avoir une valeur d'arme de plus : son défaut
	arme := map[string]any{}
	rg.Pack.LireArme(nil, arme)
	for k, v := range arme {
		if _, ok := d.Valeurs[k]; !ok {
			d.Valeurs = maps.Clone(d.Valeurs)
			if d.Valeurs == nil {
				d.Valeurs = map[string]any{}
			}
			d.Valeurs[k] = v
		}
	}
	if c != nil {
		d.ModDe = rg.modDe(c)
	}
	return d
}

// DepensePermise : ce qu'un combattant peut payer sur le jet affiché.
type DepensePermise struct {
	Cle       string `json:"cle"`
	Nom       string `json:"nom"`
	Ressource string `json:"ressource"`
	Cout      int    `json:"cout"`
	// Max : le plus grand montant d'une dépense libre (0 : elle ne se choisit pas) ; Min : le plus petit
	Min int `json:"min,omitempty"`
	Max int `json:"max,omitempty"`
}

type Etat struct {
	Nom         string                 `json:"nom"`
	Round       int                    `json:"round"`
	Tour        int                    `json:"tour"`
	Ordre       []string               `json:"ordre"`
	Cbts        map[string]*Combattant `json:"cbts"`
	Log         []LigneLog             `json:"log"`
	Resultat    *Resultat              `json:"resultat"`
	Test        *ResultatTest          `json:"test"`
	Serie       *Serie                 `json:"serie,omitempty"` // sauvegarde ou perte demandée à des combattants
	Zone        *ResultatZone          `json:"zone,omitempty"`  // l'effet de zone en cours
	Termine     bool                   `json:"termine"`
	RencontreID *int64                 `json:"rencontre_id,omitempty"` // fiche de la rencontre jouée
	CampagneID  int64                  `json:"campagne,omitempty"`     // campagne dont viennent les PJ
	SeanceID    int64                  `json:"seance,omitempty"`       // séance à laquelle le combat est rattaché
	Evts        []Evenement            `json:"evts"`
	Debut       int64                  `json:"debut,omitempty"`
	FinA        int64                  `json:"fin_a,omitempty"`
	Fin         string                 `json:"fin"`         // fin proposée : victoire ou defaite
	FinIgnoree  string                 `json:"fin_ignoree"` // le MJ a choisi de continuer
	Recap       *Recap                 `json:"recap"`
	Courbe      []PointPv              `json:"courbe"`           // PV des PJ au début de chaque round
	Jets        []JetAttendu           `json:"jets,omitempty"`   // jets des effets récurrents à saisir (dés virtuels coupés)
	JetsN       int                    `json:"jets_n,omitempty"` // dernier numéro de jet donné (jamais repris)
	Vie         string                 `json:"vie,omitempty"`    // la ressource dont Pv est le compte, au lancement (le pack peut changer en plein combat)
	Tirage      *TirageTable           `json:"tirage,omitempty"` // la dernière ligne de table tirée
	reserves    map[string]int         // ce que l'action demande de changer aux réserves de la table
	source      string                 // auteur des dégâts en cours d'application
	rg          *Regles                // règles de l'univers
	saisie      bool                   // les jets des effets récurrents se saisissent (voir SaisirDes)
	// Tireur donne les dés des dégâts à la place du hasard (exemples de contrôle d'un pack).
	Tireur func(faces int) int `json:"-"`
}

func (st *Etat) de(hasard func(int) int) func(int) int {
	if st.Tireur != nil {
		return st.Tireur
	}
	return hasard
}

// Regler donne au combat les règles de l'univers. À appeler après chaque relecture : elles ne sont
// pas enregistrées avec lui. nil : celles d'un univers sans pack.
func (st *Etat) Regler(rg *Regles) {
	if rg == nil {
		rg = minimales()
	}
	st.rg = rg
}

// SaisirDes : vrai quand les dés virtuels sont coupés : le jet d'un effet récurrent (une formule
// de dés) n'est pas lancé par le serveur mais saisi par le MJ (Jets, action « jet_recurrent »).
// À appeler, comme Regler, avant chaque action.
func (st *Etat) SaisirDes(oui bool) { st.saisie = oui }

// FicheCombat : ce qu'il faut d'une fiche (monstre, personnage ou saisie libre) pour combattre.
type FicheCombat struct {
	ID        int64  `json:"id"`
	Nom       string `json:"nom"`
	Pv        int    `json:"pv"`
	PvActuel  *int   `json:"pv_actuel"`
	Crit      int    `json:"crit"`
	BonusCrit int    `json:"bonus_crit,omitempty"`
	// Ressources, Valeurs, Textes : voir Combattant
	Ressources  map[string]Compteur          `json:"ressources"`
	Valeurs     map[string]int               `json:"valeurs"`
	Textes      map[string]any               `json:"textes"`
	Attaques    []fiches.Attaque             `json:"attaques"`
	Resistances []modele.Resistance          `json:"resistances,omitempty"`
	Capacites   string                       `json:"capacites"`
	Voies       []string                     `json:"voies"`
	Superieures []string                     `json:"superieures"`
	Pertes      map[string]map[string]string `json:"pertes,omitempty"`
	Actives     []CapaciteActive             `json:"actives"`
	ASaisir     []Nomme                      `json:"a_saisir,omitempty"`
	Inconnues   []string                     `json:"inconnues,omitempty"`
	Sbire       bool                         `json:"sbire,omitempty"` // monstre marqué « disparaît en tombant »
	// Effets : les effets actifs de la feuille d'un PJ (copiés sur son combattant, Feuille : vrai)
	Effets []fiches.EffetActif `json:"effets,omitempty"`
}

// CapaciteActive : une capacité de la bibliothèque, atteinte par un PJ, qui a une action en combat
// ou des utilisations comptées. Fois : 0 sans limite ; Par : combat, jour, repos:<clé> ou main ;
// Deja : utilisations déjà faites avant ce combat (période autre que le combat, lue sur la feuille).
type CapaciteActive struct {
	Cle     string       `json:"cle"`
	Nom     string       `json:"nom"`
	Voie    string       `json:"voie"`
	Rang    int          `json:"rang"`
	Texte   string       `json:"texte,omitempty"`
	Limitee bool         `json:"limitee,omitempty"`
	Action  *pack.Action `json:"action,omitempty"`
	Fois    int          `json:"fois,omitempty"`
	Par     string       `json:"par,omitempty"`
	Deja    int          `json:"deja,omitempty"`
}

// Restantes : les utilisations qui restent à c pour cette capacité (-1 : sans limite).
func (c *Combattant) Restantes(cap CapaciteActive) int {
	if cap.Fois <= 0 {
		return -1
	}
	n := c.Usages[cap.Cle]
	if cap.Par != "combat" {
		n += cap.Deja
	}
	return max(0, cap.Fois-n)
}

func (c *Combattant) active(cle string) (CapaciteActive, bool) {
	for _, x := range c.Actives {
		if x.Cle == cle {
			return x, true
		}
	}
	return CapaciteActive{}, false
}

// utilisable : c a cette capacité et peut encore l'employer.
func (st *Etat) utilisable(c *Combattant, cle string) (CapaciteActive, error) {
	cap, ok := c.active(cle)
	if !ok {
		return cap, ErrAction(c.Nom + " n'a pas cette capacité.")
	}
	if c.Restantes(cap) == 0 {
		return cap, ErrAction(fmt.Sprintf("%s n'a plus d'utilisation de « %s »%s.", c.Nom, cap.Nom, periode(cap.Par)))
	}
	return cap, nil
}

// utiliser compte une utilisation de la capacité cle par c (refusée quand il n'en reste plus).
func (st *Etat) utiliser(c *Combattant, cle string) (CapaciteActive, error) {
	cap, err := st.utilisable(c, cle)
	if err != nil {
		return cap, err
	}
	if c.Usages == nil {
		c.Usages = map[string]int{}
	}
	c.Usages[cle]++
	reste := ""
	if r := c.Restantes(cap); r >= 0 {
		reste = fmt.Sprintf(" (reste %d%s)", r, periode(cap.Par))
	}
	st.log(fmt.Sprintf("%s utilise « %s »%s.", gras(c.Nom), cap.Nom, reste), "")
	return cap, nil
}

// periode : « par combat », « par jour »…, pour le journal.
func periode(par string) string {
	switch {
	case par == "combat" || par == "jour":
		return " par " + par
	case strings.HasPrefix(par, "repos:"):
		return " avant le repos"
	case par == "main":
		return " avant remise à zéro"
	}
	return ""
}

func uid() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// ---------------------------------------------------------------- création

func DepuisFiche(f FicheCombat, camp, nom, kind string) *Combattant {
	pvMax := max(1, f.Pv)
	pv := pvMax
	if f.PvActuel != nil {
		pv = max(0, min(pvMax, *f.PvActuel))
	}
	if _, ok := rang[camp]; !ok {
		camp = "ennemi"
	}
	if nom == "" {
		nom = f.Nom
	}
	if nom == "" {
		nom = "Sans nom"
	}
	crit := f.Crit // 0 : seul le maximum du dé est un critique
	var ref *Ref
	if kind != "" {
		ref = &Ref{Kind: kind, ID: f.ID}
	}
	atks := append([]fiches.Attaque{}, f.Attaques...)
	ressources := map[string]Compteur{}
	for k, v := range f.Ressources {
		v.Max = max(v.Max, v.Actuel)
		ressources[k] = v.borner()
	}
	valeurs := maps.Clone(f.Valeurs)
	if valeurs == nil {
		valeurs = map[string]int{}
	}
	return &Combattant{
		ID: uid(), Nom: nom, Camp: camp, Ref: ref, PvMax: pvMax, Pv: pv,
		Crit: crit, BonusCrit: f.BonusCrit, Ressources: ressources, Valeurs: valeurs, Textes: maps.Clone(f.Textes), Voies: append([]string(nil), f.Voies...),
		Actives:  append([]CapaciteActive(nil), f.Actives...),
		Attaques: atks, Resistances: slices.Clone(f.Resistances), Capacites: f.Capacites,
		Superieures: append([]string{}, f.Superieures...),
		ASaisir:     slices.Clone(f.ASaisir), Inconnues: slices.Clone(f.Inconnues),
		Etats: map[string]Duree{}, Act: nouvellesActions(), Sbire: f.Sbire, Pertes: maps.Clone(f.Pertes), Effets: effetsDeFeuille(f.Effets),
	}
}

// InitEffective : l'initiative, états compris.
func (st *Etat) InitEffective(c *Combattant) int {
	n, _ := st.initiative(c)
	return n
}

// initiative : la même, et si elle est connue (la feuille d'un PJ peut ne pas la donner).
func (st *Etat) initiative(c *Combattant) (int, bool) {
	if st.rg.jetInitiative() != nil {
		if c.Init == nil {
			return 0, false
		}
		return c.Init.Total, true
	}
	f := st.rg.prog.Formule("combat.initiative")
	if f == nil {
		return 0, true
	}
	n, err := f.Entier(formules.Contexte{Valeurs: st.effectives(c), ModDe: st.rg.modDe(c)})
	var manque formules.Inconnue
	if err != nil {
		return 0, !errors.As(err, &manque)
	}
	return n, true
}

// avant : ordre d'initiative — la plus haute d'abord, une initiative inconnue en dernier ; à égalité, ce que dit le pack, dans l'ordre :
// le camp (PJ, alliés, adversaires) ou une formule, qui ne départage que deux PJ ; puis le nom.
func (st *Etat) avant(a, b *Combattant) bool {
	ia, oka := st.initiative(a)
	ib, okb := st.initiative(b)
	if oka != okb {
		return oka
	}
	if ia != ib {
		return ia > ib
	}
	var egalite []string
	if st.rg.Pack.Combat != nil {
		egalite = st.rg.Pack.Combat.Egalite
	}
	for i, e := range egalite {
		if e == "camp" {
			if rang[a.Camp] != rang[b.Camp] {
				return rang[a.Camp] < rang[b.Camp]
			}
			continue
		}
		f := st.rg.prog.Formule(fmt.Sprintf("combat.egalite.%d", i))
		if f == nil || a.Camp != "pj" || b.Camp != "pj" {
			continue
		}
		na, err1 := f.Entier(st.contexte(a))
		nb, err2 := f.Entier(st.contexte(b))
		if err1 == nil && err2 == nil && na != nb {
			return na > nb
		}
	}
	// une formule ne départage que deux PJ : sans le camp ici, l'ordre pourrait boucler
	if (a.Camp == "pj") != (b.Camp == "pj") {
		return a.Camp == "pj"
	}
	return strings.ToLower(a.Nom) < strings.ToLower(b.Nom)
}

// InstancierGroupe crée qte combattants depuis une fiche, numérotés si besoin.
func InstancierGroupe(f FicheCombat, qte int, camp, kind string, deja map[string]*Combattant) []*Combattant {
	noms := map[string]bool{}
	for _, c := range deja {
		noms[c.Nom] = true
	}
	base := f.Nom
	if base == "" {
		base = "Sans nom"
	}
	if qte == 1 && !noms[base] {
		return []*Combattant{DepuisFiche(f, camp, base, kind)}
	}
	var out []*Combattant
	for i := 1; len(out) < qte; i++ {
		n := fmt.Sprintf("%s %d", base, i)
		if !noms[n] {
			out = append(out, DepuisFiche(f, camp, n, kind))
			noms[n] = true
		}
	}
	return out
}

func Nouveau(nom string, cbts []*Combattant, rg *Regles) *Etat {
	return NouveauDe(nom, cbts, rg, false)
}

// NouveauDe : saisie dit que les dés virtuels sont coupés : une initiative lancée se saisit alors.
func NouveauDe(nom string, cbts []*Combattant, rg *Regles, saisie bool) *Etat {
	st := &Etat{Nom: nom, Round: 1, Ordre: []string{}, Cbts: map[string]*Combattant{}, Log: []LigneLog{}, Evts: []Evenement{}, Debut: time.Now().Unix()}
	st.Regler(rg)
	st.SaisirDes(saisie)
	st.Vie = st.rg.Vie()
	for _, c := range cbts {
		st.Cbts[c.ID] = c
		st.Ordre = append(st.Ordre, c.ID)
	}
	jets := st.lancerInitiatives(cbts)
	st.Trier()
	st.Tour = 0
	st.log("Le combat commence : "+nom+".", "turn")
	st.log(jets, "")
	st.noterCourbe()
	if len(st.Ordre) > 0 {
		st.debutTour()
	}
	return st
}

// Normaliser complète un état relu depuis la base (cartes nulles, etc.).
func (st *Etat) Normaliser() {
	if st.rg == nil {
		st.Regler(nil)
	}
	if st.Cbts == nil {
		st.Cbts = map[string]*Combattant{}
	}
	if st.Ordre == nil {
		st.Ordre = []string{}
	}
	if st.Log == nil {
		st.Log = []LigneLog{}
	}
	if st.Evts == nil {
		st.Evts = []Evenement{}
	}
	if st.Courbe == nil {
		st.Courbe = []PointPv{}
	}
	for _, c := range st.Cbts {
		if c.Etats == nil {
			c.Etats = map[string]Duree{}
		}
		if c.Act == nil {
			c.Act = nouvellesActions()
		}
		for k := range nouvellesActions() {
			if _, ok := c.Act[k]; !ok {
				c.Act[k] = false
			}
		}
		if c.Valeurs == nil {
			c.Valeurs = map[string]int{}
		}
		if c.Attaques == nil {
			c.Attaques = []fiches.Attaque{}
		}
	}
	if st.Tour >= len(st.Ordre) {
		st.Tour = 0
	}
}

// ---------------------------------------------------------------- utilitaires

func (st *Etat) log(texte, kind string) {
	if texte == "" {
		return
	}
	st.Log = append(st.Log, LigneLog{R: st.Round, K: kind, T: texte})
	if len(st.Log) > 2000 {
		st.Log = st.Log[200:]
	}
}

func (st *Etat) Courant() *Combattant {
	if len(st.Ordre) == 0 {
		return nil
	}
	return st.Cbts[st.Ordre[st.Tour%len(st.Ordre)]]
}

// enLice : à 0 PV, un combattant tombe inconscient et ne peut plus agir, PJ compris.
func enLice(c *Combattant) bool { return c != nil && c.Pv > 0 }

// etatsTries : les états d'un combattant, dans l'ordre des règles, puis les états libres par nom.
func (st *Etat) etatsTries(c *Combattant) []string {
	out := make([]string, 0, len(c.Etats))
	for e := range c.Etats {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		_, ri := st.rg.etat(out[i])
		if _, rj := st.rg.etat(out[j]); ri != rj {
			return ri < rj
		}
		return out[i] < out[j]
	})
	return out
}

func (st *Etat) get(id string) (*Combattant, error) {
	c, ok := st.Cbts[id]
	if !ok {
		return nil, ErrAction("Ce combattant n'existe plus.")
	}
	return c, nil
}

func gras(s string) string { return "**" + s + "**" }

func (st *Etat) Trier() {
	var cur string
	if len(st.Ordre) > 0 {
		cur = st.Ordre[st.Tour]
	}
	sort.SliceStable(st.Ordre, func(i, j int) bool {
		return st.avant(st.Cbts[st.Ordre[i]], st.Cbts[st.Ordre[j]])
	})
	st.Tour = 0
	for i, id := range st.Ordre {
		if id == cur {
			st.Tour = i
		}
	}
}

func (st *Etat) inserer(c *Combattant) {
	pos := len(st.Ordre)
	for i, id := range st.Ordre {
		if st.avant(c, st.Cbts[id]) {
			pos = i
			break
		}
	}
	vide := len(st.Ordre) == 0
	st.Cbts[c.ID] = c
	st.Ordre = append(st.Ordre[:pos], append([]string{c.ID}, st.Ordre[pos:]...)...)
	if !vide && pos <= st.Tour {
		st.Tour++
	}
}

// ---------------------------------------------------------------- tours

func (st *Etat) debutTour() {
	c := st.Courant()
	if c == nil {
		return
	}
	c.Act = nouvellesActions()
	st.Resultat, st.Zone = nil, nil
	st.log("Tour de "+gras(c.Nom), "turn")
	for _, e := range st.etatsTries(c) {
		if x, _ := st.rg.etat(e); x.Fin == "tour" {
			delete(c.Etats, e)
			st.log(gras(c.Nom)+" n'est plus en "+strings.ToLower(e)+".", "etat")
		}
	}
	var bloq []string
	for _, e := range st.etatsTries(c) {
		if x, _ := st.rg.etat(e); x.Bloque {
			bloq = append(bloq, strings.ToLower(e))
		}
	}
	if len(bloq) > 0 {
		st.log(gras(c.Nom)+" est "+strings.Join(bloq, ", ")+" et ne peut pas agir.", "etat")
	}
	if c.Camp == "pj" && c.Pv <= 0 {
		st.log(gras(c.Nom)+" est inconscient.", "etat")
	}
}

func (st *Etat) finTour(c *Combattant) {
	if c == nil {
		return
	}
	for _, e := range st.etatsTries(c) {
		d := c.Etats[e]
		if d <= 0 {
			continue
		}
		if d <= 1 {
			delete(c.Etats, e)
			st.log(gras(c.Nom)+" n'est plus "+strings.ToLower(e)+".", "etat")
		} else {
			c.Etats[e] = d - 1
		}
	}
	st.effetsFinTour(c)
}

func (st *Etat) suivant() error {
	if len(st.Ordre) == 0 {
		return ErrAction("Aucun combattant.")
	}
	st.finTour(st.Courant())
	for range st.Ordre {
		st.Tour++
		if st.Tour >= len(st.Ordre) {
			st.Tour = 0
			st.Round++
			st.nouveauRound()
		}
		if enLice(st.Courant()) {
			break
		}
	}
	st.debutTour()
	return nil
}

// nouveauRound retire les états limités au premier round.
func (st *Etat) nouveauRound() {
	st.noterCourbe()
	for _, id := range st.Ordre {
		c := st.Cbts[id]
		for _, e := range st.etatsTries(c) {
			if x, _ := st.rg.etat(e); x.Fin == "round" {
				delete(c.Etats, e)
				st.log(gras(c.Nom)+" n'est plus "+strings.ToLower(e)+".", "etat")
			}
		}
	}
	if x := st.rg.jetInitiative(); x != nil && x.ChaqueRound {
		var l []*Combattant
		for _, id := range st.Ordre {
			l = append(l, st.Cbts[id])
		}
		st.log(st.lancerInitiatives(l), "")
		st.Trier()
		st.Tour = 0
	}
}

func (st *Etat) precedent() error {
	if len(st.Ordre) == 0 {
		return ErrAction("Aucun combattant.")
	}
	for range st.Ordre {
		st.Tour--
		if st.Tour < 0 {
			st.Tour = len(st.Ordre) - 1
			st.Round = max(1, st.Round-1)
		}
		if enLice(st.Courant()) {
			break
		}
	}
	st.Resultat, st.Zone = nil, nil
	return nil
}

// ---------------------------------------------------------------- PV

func (st *Etat) modifierPv(id string, delta int, pourquoi string) error {
	c, err := st.get(id)
	if err != nil {
		return err
	}
	pv := "PV"
	if st.rg.vie != "" {
		pv = st.rg.nomRessource(st.rg.vie)
	}
	avant := c.Pv
	c.Pv = max(0, min(c.PvMax, c.Pv+delta))
	src := st.Cbts[st.source]
	if delta < 0 && src == nil {
		e := st.evt("dm", nil, c)
		e.Dm, e.Perte, e.PvC = -delta, avant-c.Pv, c.Pv
	} else if delta > 0 {
		st.evt("soin", nil, c).Dm = c.Pv - avant
	}
	if avant > 0 && c.Pv == 0 {
		st.evt("ko", src, c)
	}
	if delta < 0 {
		if pourquoi == "" {
			pourquoi = fmt.Sprintf("%s subit %d DM", gras(c.Nom), -delta)
		}
		st.log(fmt.Sprintf("%s (%s %d → %d)", pourquoi, pv, avant, c.Pv), "")
	} else if pourquoi != "" {
		st.log(fmt.Sprintf("%s, %d %s rendus (%s %d → %d)", pourquoi, delta, pv, pv, avant, c.Pv), "")
	} else {
		st.log(fmt.Sprintf("%s récupère %d %s (%s %d → %d)", gras(c.Nom), delta, pv, pv, avant, c.Pv), "")
	}
	if avant > 0 && c.Pv == 0 {
		if c.Camp == "pj" {
			st.log(gras(c.Nom)+" tombe inconscient !", "ko")
		} else {
			st.log(gras(c.Nom)+" est hors de combat.", "ko")
		}
	}
	return nil
}

// ---------------------------------------------------------------- actions

type Action struct {
	Carac      string                     `json:"carac"`
	Difficulte int                        `json:"difficulte"`
	Opposant   string                     `json:"opposant"`
	CaracOpp   string                     `json:"carac_opp"`
	NatOpp     *int                       `json:"nat_opp"`
	EtatEchec  string                     `json:"etat_echec"`
	Type       string                     `json:"type"`
	ID         string                     `json:"id"`
	Sens       string                     `json:"sens"`
	Att        string                     `json:"att"`
	Cible      string                     `json:"cible"`
	Attaque    int                        `json:"attaque"`
	Mode       string                     `json:"mode"`
	Nat        *int                       `json:"nat"`
	Divers     int                        `json:"divers"`
	Dm         *string                    `json:"dm"`
	Valeur     json.RawMessage            `json:"valeur"`
	Etat       string                     `json:"etat"`
	Duree      int                        `json:"duree"`
	Cle        string                     `json:"cle"`
	Champs     map[string]json.RawMessage `json:"champs"`
	Kind       string                     `json:"kind"`
	RefID      int64                      `json:"ref_id"`
	Qte        int                        `json:"qte"`
	Camp       string                     `json:"camp"`
	Fiche      *FicheCombat               `json:"fiche"`
	Alias      string                     `json:"alias"`    // ajouter : nom d'affichage (numéroté pour un groupe)
	Cache      bool                       `json:"cache"`    // ajouter : caché aux joueurs (embuscade) ; effet : effet caché aux joueurs et à la table
	Act        string                     `json:"act"`      // attaque : "A", "L", "LS" (suite de la capacité) ou "G" (gratuite)
	Cout       map[string]int             `json:"cout"`     // attaque, capacite : ce qu'elle coûte, par ressource
	Sur        string                     `json:"sur"`      // depense : « test », ou l'attaque en cours
	Capacite   string                     `json:"capacite"` // attaque, capacite : la capacité utilisée (sa clé)
	Soin       string                     `json:"soin"`     // capacite : formule des PV rendus à la cible
	// effet : l'effet posé (Effet, sa description reçue ; Origine ; Arme : le nom de l'attaque visée
	// par arme_att et arme_dm). Pose : l'effet préparé par le serveur, jamais reçu de l'écran.
	Effet   map[string]any `json:"effet"`
	Origine string         `json:"origine"`
	Arme    string         `json:"arme"`
	// Variantes du jet, choisies par le MJ (clés ; absent : celles des états et de la fiche) ; Des : les
	// vrais dés quand le jet en garde plusieurs. …Opp : la défense de la cible, ou l'opposant d'un test.
	Variantes    []string `json:"variantes"`
	VariantesOpp []string `json:"variantes_opp"`
	// Parametres : ceux du jet, tels que réglés pour ce lancer (absent : leur défaut)
	Parametres    map[string]int `json:"parametres"`
	ParametresOpp map[string]int `json:"parametres_opp"`
	Des           []int          `json:"des"`
	Garde         []int          `json:"garde"`   // choisir : les rangs des dés gardés, à partir de 0
	Montant       int            `json:"montant"` // depense : le montant d'une dépense libre (0 : le plus petit)
	// test : le test du pack (vide : celui de combat.test), et la compétence qu'il vise
	Test       string `json:"test"`
	Competence string `json:"competence"`
	// test opposé : la compétence de l'opposant (absente : la même), et sa valeur à la main
	CompetenceOpp string          `json:"competence_opp"`
	ValeurOpp     json.RawMessage `json:"valeur_opp"`
	jet           string          // le jet à lancer à la place de celui du test
	DesOpp        []int           `json:"des_opp"`
	DiversOpp     int             `json:"divers_opp"`
	OppAuto       bool            `json:"opp_auto"` // l'application lance les dés de la cible, même en dés réels
	Defense       *string         `json:"defense"`  // attaque : la défense de la cible (absent : la première ; vide : aucune)
	// sauvegarde, perte : ceux qui lancent, leurs vrais dés par combattant ; Montants : ce que coûte une
	// perte, par palier du jet, ou « reussite » et « echec »
	Cibles   []string           `json:"cibles"`
	Saisies  map[string][]int   `json:"saisies"`
	Montants map[string]string  `json:"montants"`
	Pose     *fiches.EffetActif `json:"-"`
	// attaque, capacite d'une zone (« cibles ») : ce qui est propre à chaque cible, par identifiant
	ParCible map[string]SaisieCible `json:"par_cible"`
	// attaque, capacite : le type des dégâts et leurs parts, à la place de ceux de l'arme ou de la
	// capacité (absents : les siens) ; appliquer_dm avec « des » : Valeurs, un total par part
	TypeDegats *string              `json:"type_degats"`
	Parts      *[]modele.PartDegats `json:"parts"`
	Valeurs    []int                `json:"valeurs"`
}

func (p Action) valeurInt() int {
	var f float64
	_ = json.Unmarshal(p.Valeur, &f)
	return int(f)
}

func (p Action) valeurBool() bool {
	var b bool
	_ = json.Unmarshal(p.Valeur, &b)
	return b
}

// Appliquer exécute une action sur l'état. En cas d'erreur, l'état peut être partiellement
// modifié : l'appelant doit restaurer sa copie.
func (st *Etat) Appliquer(p Action) error {
	st.reserves = nil
	if st.Termine && p.Type != "rouvrir" && p.Type != "vider_journal" {
		return ErrAction("Ce combat est terminé. Rouvrez-le pour le modifier.")
	}
	if err := st.appliquer(p); err != nil {
		return err
	}
	st.verifierFin()
	return nil
}

func (st *Etat) appliquer(p Action) error {
	switch p.Type {
	case "suivant":
		return st.suivant()
	case "precedent":
		return st.precedent()
	case "trier":
		st.Trier()
	case "initiative":
		return st.relancerInitiative(p)
	case "encaisser":
		return st.encaisser(p)
	case "deplacer":
		c, err := st.get(p.ID)
		if err != nil {
			return err
		}
		i := indexOf(st.Ordre, c.ID)
		j := i + 1
		if p.Sens == "haut" {
			j = i - 1
		}
		if j >= 0 && j < len(st.Ordre) {
			cur := st.Ordre[st.Tour]
			st.Ordre[i], st.Ordre[j] = st.Ordre[j], st.Ordre[i]
			st.Tour = indexOf(st.Ordre, cur)
		}
	case "ajouter":
		if p.Fiche == nil || strings.TrimSpace(p.Fiche.Nom) == "" {
			return ErrAction("Le combattant doit avoir un nom.")
		}
		qte := min(30, max(1, p.Qte))
		camp := p.Camp
		if camp == "" {
			camp = "ennemi"
			if p.Kind == "pj" {
				camp = "pj"
			}
		}
		vide := len(st.Ordre) == 0
		groupe := InstancierGroupe(*p.Fiche, qte, camp, p.Kind, st.Cbts)
		alias := strings.TrimSpace(p.Alias)
		for i, c := range groupe {
			if alias != "" {
				c.Alias = alias
				if len(groupe) > 1 {
					c.Alias = fmt.Sprintf("%s %d", alias, i+1)
				}
			}
			c.Cache = p.Cache
		}
		jets := st.lancerInitiatives(groupe)
		for _, c := range groupe {
			st.inserer(c)
		}
		txt := "Entrée en combat : " + gras(p.Fiche.Nom)
		if qte > 1 {
			txt += fmt.Sprintf(" ×%d", qte)
		}
		if p.Cache {
			txt += ", caché aux joueurs"
		}
		if jets != "" {
			txt += "."
		} else if n, ok := st.initiative(groupe[0]); ok {
			txt += fmt.Sprintf(" (initiative %d)", n)
		} else {
			txt += " (initiative à saisir : en dernier d'ici là)"
		}
		st.log(txt, "")
		st.log(jets, "")
		if vide {
			st.Tour = 0
			st.debutTour()
		}
	case "retirer":
		c, err := st.get(p.ID)
		if err != nil {
			return err
		}
		i := indexOf(st.Ordre, c.ID)
		etaitCourant := i == st.Tour
		st.Ordre = append(st.Ordre[:i], st.Ordre[i+1:]...)
		delete(st.Cbts, c.ID)
		st.retirerDeZone(c.ID)
		if t := st.Tirage; t != nil && t.ID == c.ID {
			st.Tirage = nil
		}
		// ses jets d'effets récurrents attendus partent avec lui
		if st.Jets = slices.DeleteFunc(st.Jets, func(j JetAttendu) bool { return j.Cbt == c.ID }); len(st.Jets) == 0 {
			st.Jets = nil
		}
		for _, o := range st.Cbts {
			if o.Cible != nil && *o.Cible == c.ID {
				o.Cible = nil
			}
		}
		if i < st.Tour {
			st.Tour--
		}
		if st.Tour >= len(st.Ordre) {
			st.Tour = 0
		}
		st.log(gras(c.Nom)+" quitte le combat.", "")
		if etaitCourant && len(st.Ordre) > 0 {
			st.debutTour()
		}
	case "modifier":
		c, err := st.get(p.ID)
		if err != nil {
			return err
		}
		cache := c.Cache
		if err := st.modifier(c, p.Champs); err != nil {
			return err
		}
		if cache && !c.Cache {
			st.log(gras(c.Nom)+" se révèle aux joueurs.", "")
		} else if !cache && c.Cache {
			st.log(gras(c.Nom)+" est caché aux joueurs.", "")
		}
		return nil
	case "pv":
		v := p.valeurInt()
		if v <= 0 {
			return ErrAction("Indiquez une valeur positive.")
		}
		if p.Sens == "degats" {
			v = -v
		}
		return st.modifierPv(p.ID, v, "")
	case "ressource":
		return st.ressource(p)
	case "usage":
		return st.usage(p)
	case "capacite":
		return st.capacite(p)
	case "attaque":
		return st.attaquer(p)
	case "sauvegarde":
		return st.sauvegarde(p)
	case "perte":
		return st.perte(p)
	case "depense":
		if p.Sur == "sauvegarde" {
			if st.Zone != nil {
				return st.depenseSauvegardeZone(p)
			}
			return st.depenseSerie(p)
		}
		if p.Sur == "test" {
			return st.depenseTest(p)
		}
		if p.Sur == "encaissement" {
			return st.depenseEncaissement(p)
		}
		if st.Zone != nil {
			return st.depenseZone(p)
		}
		return st.depenseAttaque(p)
	case "test":
		return st.test(p)
	case "choisir":
		return st.choisir(p)
	case "effets":
		return st.effets(p)
	case "table":
		return st.lancerTable(p)
	case "table_appliquer":
		return st.appliquerTable(p)
	case "table_fermer":
		st.Tirage = nil
	case "fermer_test":
		st.Test, st.Serie = nil, nil
	case "appliquer_dm":
		if st.Zone != nil {
			return st.appliquerZone(p)
		}
		if p.Cle == "des" {
			if p.Valeurs != nil {
				return st.appliquerDes(p.Valeurs)
			}
			return st.appliquerDes([]int{p.valeurInt()})
		}
		return st.appliquerDm(p.valeurInt())
	case "ignorer_dm":
		st.Resultat, st.Zone = nil, nil
	case "defense":
		return st.defense(p.Etat)
	case "etat":
		c, err := st.get(p.ID)
		if err != nil {
			return err
		}
		nom, err := nomEtat(p.Etat)
		if err != nil {
			return err
		}
		if x, _ := st.rg.etat(nom); x.Action != "" {
			if cur := st.Courant(); cur == nil || cur.ID != c.ID {
				return ErrAction("Cet état se prend à son propre tour.")
			}
			return st.defense(nom)
		}
		p.Etat = nom
		d := max(0, p.Duree)
		c.Etats[p.Etat] = Duree(d)
		suffixe := "."
		if d == 1 {
			suffixe = " (1 round)."
		} else if d > 1 {
			suffixe = fmt.Sprintf(" (%d rounds).", d)
		}
		st.log(gras(c.Nom)+" est "+strings.ToLower(p.Etat)+suffixe, "etat")
	case "jet_recurrent":
		return st.jetRecurrent(p)
	case "effet":
		return st.poserEffet(p)
	case "arreter_effet":
		return st.arreterEffet(p)
	case "retirer_etat":
		c, err := st.get(p.ID)
		if err != nil {
			return err
		}
		if _, ok := c.Etats[p.Etat]; ok {
			delete(c.Etats, p.Etat)
			st.log(gras(c.Nom)+" n'est plus "+strings.ToLower(p.Etat)+".", "etat")
		}
	case "action_utilisee":
		c := st.Courant()
		if c == nil || (p.Cle != "A" && p.Cle != "M" && p.Cle != "L") {
			return ErrAction("Action inconnue.")
		}
		if !p.valeurBool() {
			return ErrAction("Une action utilisée ne se rend pas : utilisez « Annuler » pour corriger une erreur.")
		}
		if err := st.consommer(c, p.Cle); err != nil {
			return err
		}
		st.log(gras(c.Nom)+" utilise "+map[string]string{"A": "son action d'attaque", "M": "une action de mouvement", "L": "une action limitée"}[p.Cle]+".", "")
	case "vider_journal":
		st.Log = []LigneLog{}
	case "terminer":
		st.terminer()
	case "continuer":
		if st.Fin == "" {
			return ErrAction("Aucune fin de combat proposée.")
		}
		st.FinIgnoree, st.Fin = st.Fin, ""
		st.log("Le combat continue.", "turn")
	case "rouvrir":
		st.Termine, st.FinA, st.Recap = false, 0, nil
		st.FinIgnoree = st.Issue()
		st.log("Combat rouvert.", "turn")
	default:
		return ErrAction("Action inconnue : " + p.Type)
	}
	return nil
}

// nomEtat nettoie le nom d'un état. Un état que les règles ne décrivent pas est permis : il
// n'a aucun effet, c'est une note sur le combattant.
func nomEtat(nom string) (string, error) {
	nom = strings.Join(strings.Fields(nom), " ")
	if nom == "" || len([]rune(nom)) > 40 {
		return "", ErrAction("Nommez l'état (40 caractères au plus).")
	}
	return nom, nil
}

// defense : le combattant qui a la main prend un état qui lui coûte une action (posture défensive
// décrite par les règles).
func (st *Etat) defense(etat string) error {
	c := st.Courant()
	if c == nil {
		return ErrAction("Aucun combattant n'a la main.")
	}
	ef, _ := st.rg.etat(etat)
	k, ok := map[string]string{"attaque": "A", "mouvement": "M", "limitee": "L"}[ef.Action]
	if !ok {
		return ErrAction("Action défensive inconnue.")
	}
	if err := st.consommer(c, k); err != nil {
		return err
	}
	c.Etats[etat] = 0
	effet := ""
	if len(ef.Bonus) == 1 {
		if n, err := strconv.Atoi(ef.Bonus[0].Valeur); err == nil {
			effet = fmt.Sprintf(" (%s %+d)", st.rg.Nom(ef.Bonus[0].Cible), n)
		}
	}
	st.log(gras(c.Nom)+" se met en "+strings.ToLower(etat)+effet+".", "etat")
	return nil
}

func (st *Etat) modifier(c *Combattant, champs map[string]json.RawMessage) error {
	entier := func(k string, dst *int) {
		if v, ok := champs[k]; ok {
			var f float64
			if json.Unmarshal(v, &f) == nil {
				*dst = int(f)
			}
		}
	}
	if v, ok := champs["nom"]; ok {
		var s string
		if json.Unmarshal(v, &s) == nil && strings.TrimSpace(s) != "" {
			c.Nom = strings.TrimSpace(s)
		}
	}
	if v, ok := champs["camp"]; ok {
		var s string
		if json.Unmarshal(v, &s) == nil {
			if _, ok := rang[s]; ok {
				c.Camp = s
			}
		}
	}
	if v, ok := champs["capacites"]; ok {
		_ = json.Unmarshal(v, &c.Capacites)
	}
	if v, ok := champs["alias"]; ok {
		var s string
		if json.Unmarshal(v, &s) == nil {
			c.Alias = strings.TrimSpace(s)
		}
	}
	for k, dst := range map[string]*bool{"cache": &c.Cache, "sbire": &c.Sbire} {
		if v, ok := champs[k]; ok {
			var b bool
			if json.Unmarshal(v, &b) == nil {
				*dst = b
			}
		}
	}
	if v, ok := champs["attaques"]; ok {
		var a []fiches.Attaque
		var brut []map[string]json.RawMessage
		if json.Unmarshal(v, &a) == nil && json.Unmarshal(v, &brut) == nil {
			if err := garderDegats(a, brut, c.Attaques); err != nil {
				return err
			}
			c.Attaques = a
		}
	}
	entier("pvMax", &c.PvMax)
	entier("pv", &c.Pv)
	entier("crit", &c.Crit)
	c.PvMax = max(1, c.PvMax)
	c.Pv = max(0, min(c.PvMax, c.Pv))
	// les valeurs que lisent les règles, et les ressources que le combat suit
	var valeurs map[string]float64
	_ = json.Unmarshal(champs["valeurs"], &valeurs)
	for k, v := range valeurs {
		if !slices.Contains(st.rg.valeurs, k) {
			return ErrAction(fmt.Sprintf("Le combat ne lit pas la valeur « %.40s ».", k))
		}
		n := int(v)
		if bas, ok := st.rg.plancher(k); ok {
			n = max(bas, n)
		}
		if c.Valeurs == nil {
			c.Valeurs = map[string]int{}
		}
		c.Valeurs[k] = n
		c.connaitre(k)
	}
	var ressources map[string]struct{ Actuel, Max *float64 }
	_ = json.Unmarshal(champs["ressources"], &ressources)
	for k, v := range ressources {
		if !slices.Contains(st.rg.suivi, k) {
			return ErrAction(fmt.Sprintf("Le combat ne suit pas la ressource « %.40s ».", k))
		}
		x := st.compteur(c, k)
		if v.Max != nil {
			x.Max = int(*v.Max)
			c.connaitre("ressource." + k + ".max")
		}
		if v.Actuel != nil {
			x.Actuel = int(*v.Actuel)
		}
		st.poserCompteur(c, k, x)
	}
	if c.Crit < 2 {
		c.Crit = 0
	}
	return nil
}

func indexOf(s []string, v string) int {
	for i, x := range s {
		if x == v {
			return i
		}
	}
	return -1
}

// Resume : ligne de la liste des combats.
type Resume struct {
	ID      int64   `json:"id"`
	Nom     string  `json:"nom"`
	Round   int     `json:"round"`
	Termine bool    `json:"termine"`
	Updated float64 `json:"updated"`
	Pj      int     `json:"pj"`
	Ennemis int     `json:"ennemis"`
	Total   int     `json:"total"`
	Issue   string  `json:"issue,omitempty"`
}

func (st *Etat) Resume(id int64, updated float64) Resume {
	r := Resume{ID: id, Nom: st.Nom, Round: st.Round, Termine: st.Termine, Updated: updated, Total: len(st.Cbts)}
	if st.Recap != nil {
		r.Issue = st.Recap.Issue
	}
	for _, c := range st.Cbts {
		if c.Camp == "pj" {
			r.Pj++
		}
		if c.Camp == "ennemi" && c.Pv > 0 {
			r.Ennemis++
		}
	}
	return r
}

// ---------------------------------------------------------------- ressources et capacités

// ressource : un combattant dépense (sens « depense ») ou récupère une ressource du pack (cle), dans
// ses bornes.
func (st *Etat) ressource(p Action) error {
	c, err := st.get(p.ID)
	if err != nil {
		return err
	}
	if !st.rg.suivie(p.Cle) || p.Cle == st.rg.vie {
		return ErrAction("Choisissez une ressource du combat.")
	}
	v := p.valeurInt()
	if v <= 0 {
		return ErrAction("Indiquez une valeur positive.")
	}
	if err := st.exiger(c, "ressource."+p.Cle+".max"); err != nil {
		return err
	}
	nom, k := st.rg.nomRessource(p.Cle), st.compteur(c, p.Cle)
	if k.Max == 0 {
		return ErrAction(fmt.Sprintf("%s n'a pas de %s.", c.Nom, nom))
	}
	if p.Sens == "depense" {
		if err := st.solde(c, map[string]int{p.Cle: v}); err != nil {
			return err
		}
		st.payer(c, map[string]int{p.Cle: v})
		return nil
	}
	gagne := min(v, k.Max-k.Actuel)
	k.Actuel += gagne
	st.poserCompteur(c, p.Cle, k)
	st.log(fmt.Sprintf("%s récupère %d %s (%d / %d).", gras(c.Nom), gagne, nom, k.Actuel, k.Max), "")
	return nil
}

// capacite : un PJ utilise une capacité de la bibliothèque sans jet d'attaque, telle que le MJ l'a
// validée (les valeurs viennent de la capacité, modifiables à l'écran) : coût payé, utilisation
// comptée, dégâts ou soins lancés sur la cible, état posé.
func (st *Etat) capacite(p Action) error {
	c, err := st.get(p.ID)
	if err != nil {
		return err
	}
	if z := c.zoneDe(p, nil); z != nil {
		return st.capaciteZone(p, c, z)
	}
	if err := uneCible(p); err != nil {
		return err
	}
	if p.Cible == "" && len(p.Cibles) == 1 {
		p.Cible = p.Cibles[0]
	}
	if err := st.solde(c, p.Cout); err != nil {
		return err
	}
	dm, soin := "", strings.TrimSpace(p.Soin)
	if p.Dm != nil {
		dm = strings.TrimSpace(*p.Dm)
	}
	etat := strings.TrimSpace(p.Etat)
	typeDegats, parts, err := st.degatsDemandes(c, p, dm, "", nil)
	if err != nil {
		return err
	}
	typeDegats = typeEffectif(typeDegats)
	typee := (typeDegats != "" && dm != "") || len(parts) > 0
	touche := dm != "" || len(parts) > 0
	var t *Combattant
	if touche || soin != "" || etat != "" {
		if t, err = st.get(p.Cible); err != nil {
			return ErrAction("Choisissez la cible de la capacité.")
		}
	}
	if etat != "" {
		if etat, err = nomEtat(etat); err != nil {
			return err
		}
	}
	// les formules d'abord : une formule refusée ne doit rien dépenser
	var rdm, rsoin des.Resultat
	if dm != "" && !typee {
		if rdm, err = tirerOuNombre(st.rg.jeu(), dm, st.de(des.De)); err != nil {
			return ErrAction("Dégâts : " + err.Error())
		}
	}
	if soin != "" {
		if rsoin, err = lancerOuNombre(st.rg.jeu(), soin); err != nil {
			return ErrAction("Soin : " + err.Error())
		}
	}
	// ce que la cible retire à des dégâts sans jet d'attaque, si le pack le dit
	subis, detail := max(0, rdm.Total), rdm.Detail
	if typee { // part par part, avant toute dépense
		l := st.partsDuCoup(typeDegats, dm, 0, parts)
		res := st.resistances(t)
		subis = 0
		for i := range l {
			r, err := tirerOuNombre(st.rg.jeu(), l[i].Dm, st.de(des.De))
			if err != nil {
				return ErrAction("Dégâts : " + err.Error())
			}
			l[i].Des = r.Detail
			if err := st.subir(&l[i], res, max(0, r.Total)); err != nil {
				return err
			}
			subis += *l[i].Apres
		}
		detail = texteParts(l)
	}
	if f := st.rg.prog.Formule("combat.reduction_sans_jet"); f != nil && touche {
		n, err := f.Entier(formules.Contexte{Valeurs: st.lus(c, t, map[string]any{"degats": subis}), ModDe: st.rg.modDe(c)})
		if err != nil {
			return refusDuJet(err)
		}
		if n = max(0, n); n != subis {
			detail += fmt.Sprintf(" = %d, réduits", subis)
		}
		subis = n
	}
	if _, err := st.utiliser(c, p.Capacite); err != nil {
		return err
	}
	st.payer(c, p.Cout)
	if touche {
		if err := st.modifierPv(t.ID, -subis, fmt.Sprintf("%s subit %d DM (%s)", gras(t.Nom), subis, detail)); err != nil {
			return err
		}
	}
	if soin != "" {
		if err := st.modifierPv(t.ID, max(0, rsoin.Total), ""); err != nil {
			return err
		}
	}
	if etat != "" {
		st.poserEtatCapacite(t, etat, p.Duree)
	}
	return nil
}

// lancerOuNombre : une formule de dés, ou un simple nombre (« 5 » : 5 PV rendus).
func lancerOuNombre(jeu *des.Jeu, f string) (des.Resultat, error) {
	return tirerOuNombre(jeu, f, des.De)
}

func tirerOuNombre(jeu *des.Jeu, f string, de func(int) int) (des.Resultat, error) {
	if n, err := strconv.Atoi(strings.TrimSpace(f)); err == nil && n >= 0 {
		if n > formules.ResultatMax {
			return des.Resultat{}, ErrAction("ce nombre est trop grand.")
		}
		return des.Resultat{Formule: f, Total: n, Detail: strconv.Itoa(n)}, nil
	}
	return jeu.NombreDe(f, de)
}

// usage : une capacité à usage limité (« une fois par combat ») est marquée utilisée, ou rendue.
func (st *Etat) usage(p Action) error {
	c, err := st.get(p.ID)
	if err != nil {
		return err
	}
	nom := strings.Join(strings.Fields(p.Cle), " ")
	if nom == "" || len([]rune(nom)) > 80 {
		return ErrAction("Nommez la capacité (80 caractères au plus).")
	}
	i := slices.Index(c.Utilise, nom)
	if p.valeurBool() {
		if i >= 0 {
			return ErrAction(fmt.Sprintf("%s a déjà utilisé « %s » dans ce combat.", c.Nom, nom))
		}
		if len(c.Utilise) >= 40 {
			return ErrAction("Trop de capacités notées.")
		}
		c.Utilise = append(c.Utilise, nom)
		st.log(fmt.Sprintf("%s utilise « %s ».", gras(c.Nom), nom), "")
		return nil
	}
	if i >= 0 {
		c.Utilise = slices.Delete(c.Utilise, i, i+1)
		st.log(fmt.Sprintf("%s peut de nouveau utiliser « %s ».", gras(c.Nom), nom), "")
	}
	return nil
}
