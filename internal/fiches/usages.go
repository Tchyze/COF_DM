package fiches

import (
	"slices"
	"strings"

	"github.com/Tchyze/cof_dm/internal/modele"
)

// Utilisations d'objets et de capacités (1.7.0) : ce que la feuille garde de chaque utilisation
// pour pouvoir la défaire (consommation, effet posé, effets remplacés, PV et PM rendus), les
// recharges des charges, et le cumul de deux effets différents sur une même valeur. Le serveur
// applique (internal/serveur/utiliser.go) ; la feuille ne fait que tenir les comptes.

// usagesMax : les dernières utilisations gardées (les plus anciennes ne s'annulent plus).
const usagesMax = 20

// Usage : une utilisation faite, telle qu'il faut la défaire.
type Usage struct {
	ID     int    `json:"id"`
	Source string `json:"source"` // ligne:<id> ou capacite:<clé>
	Nom    string `json:"nom"`
	Texte  string `json:"texte,omitempty"` // ce qui s'est passé, en clair
	// Reserve : le texte cite une valeur réservée au MJ, le joueur ne le reçoit pas
	Reserve bool    `json:"reserve,omitempty"`
	Par     string  `json:"par,omitempty"`
	Le      float64 `json:"le,omitempty"`
	// Conso : exemplaire, charges ou capacite (vide : rien de consommé). Ligne : la ligne telle
	// qu'avant (pour la remettre si elle a disparu) ; Fiche : l'objet du monde dont une charge est
	// partie ; Capacite : la clé de la capacité comptée.
	Conso    string `json:"conso,omitempty"`
	Ligne    *Objet `json:"ligne,omitempty"`
	Fiche    int64  `json:"fiche,omitempty"`
	Capacite string `json:"capacite,omitempty"`
	// Effet : l'effet actif posé (0 : aucun) ; Remplaces : les effets tels qu'avant le cumul
	// (« le plus fort », « remplacer »), remis à l'annulation.
	Effet     int          `json:"effet,omitempty"`
	EffetLe   float64      `json:"effet_le,omitempty"`
	Remplaces []EffetActif `json:"remplaces,omitempty"`
	// Change : ce qui a vraiment changé, par ressource (après les bornes), retiré à l'annulation.
	Change map[string]int `json:"change,omitempty"`
}

// Noter range une utilisation et lui donne son identifiant ; seules les usagesMax dernières restent.
func (f *Feuille) Noter(u Usage) Usage {
	u.ID = 1
	for _, x := range f.Usages {
		u.ID = max(u.ID, x.ID+1)
	}
	f.Usages = append(f.Usages, u)
	if len(f.Usages) > usagesMax {
		f.Usages = slices.Clone(f.Usages[len(f.Usages)-usagesMax:])
	}
	return u
}

// Oublier retire l'utilisation n de la liste ; false si elle n'y est plus.
func (f *Feuille) Oublier(n int) (Usage, bool) {
	i := slices.IndexFunc(f.Usages, func(u Usage) bool { return u.ID == n })
	if i < 0 {
		return Usage{}, false
	}
	u := f.Usages[i]
	f.Usages = slices.Delete(f.Usages, i, i+1)
	if len(f.Usages) == 0 {
		f.Usages = nil
	}
	return u, true
}

func (f *Feuille) verifierUsages() error {
	if len(f.Usages) > usagesMax {
		f.Usages = f.Usages[len(f.Usages)-usagesMax:]
	}
	for _, u := range f.Usages {
		if (u.Conso == "exemplaire" || u.Conso == "charges") && u.Ligne == nil {
			return invalide("usages : utilisation n°%d sans sa ligne.", u.ID)
		}
		if len(u.Source) > 200 || len([]rune(u.Nom)) > 200 || len([]rune(u.Texte)) > 2000 || len(u.Remplaces) > effetsActifsMax {
			return invalide("usages : utilisation n°%d invalide.", u.ID)
		}
	}
	return nil
}

// Ligne : la ligne d'inventaire n (nil : absente).
func (f *Feuille) Ligne(n int) *Objet {
	i := slices.IndexFunc(f.Inventaire, func(o Objet) bool { return o.ID == n })
	if i < 0 {
		return nil
	}
	return &f.Inventaire[i]
}

// RetirerLigne ôte la ligne n de l'inventaire.
func (f *Feuille) RetirerLigne(n int) {
	f.Inventaire = slices.DeleteFunc(f.Inventaire, func(o Objet) bool { return o.ID == n })
}

// RemettreLigne remet une ligne disparue (son identifiant, s'il est libre ; sinon un nouveau).
func (f *Feuille) RemettreLigne(o Objet) *Objet {
	if f.Ligne(o.ID) != nil || o.ID <= 0 {
		o.ID = 1
		for _, x := range f.Inventaire {
			o.ID = max(o.ID, x.ID+1)
		}
	}
	o.Porte = false // remise sans être portée : sa place a pu être prise
	f.Inventaire = append(f.Inventaire, o)
	return &f.Inventaire[len(f.Inventaire)-1]
}

// RechargeA : une recharge (jour, repos, repos:<clé>) se fait-elle à cet événement (jour,
// repos:<clé>) ? nouveauJour : le repos vaut aussi un Nouveau jour.
func RechargeA(recharge, evenement string, nouveauJour bool) bool {
	cle, repos := strings.CutPrefix(evenement, "repos:")
	switch {
	case recharge == "jour":
		return evenement == "jour" || (repos && nouveauJour)
	case recharge == "repos":
		return repos
	case strings.HasPrefix(recharge, "repos:"):
		return repos && recharge == "repos:"+cle
	}
	return false
}

// Recharger remet au maximum les charges des lignes qui se rechargent à cet événement. Renvoie
// les noms des lignes rechargées et les objets du monde dont la fiche est à recharger (leur ligne
// est déjà mise à jour ici).
func (f *Feuille) Recharger(evenement string, nouveauJour bool) (noms []string, liees []int64) {
	for i := range f.Inventaire {
		o := &f.Inventaire[i]
		u := o.Utilisation
		if u == nil || u.Conso != "charges" || u.Charges == nil || u.Charges.Restantes >= u.Charges.Max {
			continue
		}
		if !RechargeA(u.Charges.Recharge, evenement, nouveauJour) {
			continue
		}
		c := *u.Charges
		c.Restantes = c.Max
		v := *u
		v.Charges = &c
		o.Utilisation = &v
		noms = append(noms, o.Nom)
		if o.Fiche != 0 {
			liees = append(liees, o.Fiche)
		}
	}
	return noms, liees
}

// Conflit : un bonus du nouvel effet sur une valeur que d'autres effets actifs changent déjà.
type Conflit struct {
	Cible   string         `json:"cible"`
	Libelle string         `json:"libelle"`
	Nouveau int            `json:"nouveau"`
	Actuels []BonusOrigine `json:"actuels"`
	// Oppose : un bonus face à un malus (signes contraires) ; la fenêtre propose alors « cumuler »
	Oppose bool `json:"oppose,omitempty"`
}

// BonusOrigine : un bonus actif et l'effet qui le donne.
type BonusOrigine struct {
	Origine string `json:"origine"`
	Valeur  int    `json:"valeur"`
}

// cibleEgale : deux bonus visent-ils la même valeur ? Pour l'arme choisie, la même arme.
func cibleEgale(a EffetActif, ca string, b EffetActif, cb string) bool {
	if _, _, resiste := modele.CibleResistance(ca); ca != cb || resiste {
		return false // deux résistances pareilles ne se cumulent pas : la plus grande compte, sans rien demander
	}
	return !strings.HasPrefix(ca, "arme.") || armeEgale(a.Arme, b.Arme)
}

// Conflits : les valeurs que le nouvel effet changerait alors que d'autres effets (pas le même,
// qui se renouvelle) les changent déjà.
func (f *Feuille) Conflits(e EffetActif) []Conflit {
	meme := f.indexMeme(e)
	var out []Conflit
	for _, b := range e.Bonus {
		c := Conflit{Cible: b.Cible, Libelle: b.EnClair(), Nouveau: b.Valeur}
		for i, x := range f.EffetsActifs {
			if i == meme {
				continue
			}
			for _, y := range x.Bonus {
				if cibleEgale(e, b.Cible, x, y.Cible) {
					c.Actuels = append(c.Actuels, BonusOrigine{Origine: x.Origine, Valeur: y.Valeur})
					c.Oppose = c.Oppose || (y.Valeur > 0) != (b.Valeur > 0)
				}
			}
		}
		if len(c.Actuels) > 0 {
			out = append(out, c)
		}
	}
	return out
}

// ModesCumul : ce que le MJ choisit quand deux effets différents changent la même valeur.
var ModesCumul = []string{"cumuler", "fort", "remplacer"}

// Cumuler règle les conflits du nouvel effet e selon le mode : « cumuler » garde tout ;
// « remplacer » retire des autres effets leurs bonus sur ces valeurs ; « fort » garde, valeur par
// valeur, le bonus le plus fort (en valeur absolue ; à égalité, celui déjà là) et retire l'autre.
// Un effet qui n'a plus rien est retiré. Renvoie les effets tels qu'avant qu'il les change.
func (f *Feuille) Cumuler(e *EffetActif, mode string) []EffetActif {
	if mode == "cumuler" {
		return nil
	}
	meme := f.indexMeme(*e)
	var avant []EffetActif
	var garder []BonusActif
	touche := map[int]bool{}
	for _, b := range e.Bonus {
		nouveauGarde := true
		for i := range f.EffetsActifs {
			if i == meme {
				continue
			}
			x := &f.EffetsActifs[i]
			for _, y := range x.Bonus {
				if !cibleEgale(*e, b.Cible, *x, y.Cible) {
					continue
				}
				if mode == "fort" && abs(y.Valeur) >= abs(b.Valeur) {
					nouveauGarde = false
				}
			}
		}
		for i := range f.EffetsActifs {
			if i == meme {
				continue
			}
			x := &f.EffetsActifs[i]
			var reste []BonusActif
			for _, y := range x.Bonus {
				if cibleEgale(*e, b.Cible, *x, y.Cible) && (mode == "remplacer" || nouveauGarde) {
					if !touche[x.ID] {
						touche[x.ID] = true
						avant = append(avant, copieEffet(*x))
					}
					continue
				}
				reste = append(reste, y)
			}
			x.Bonus = reste
		}
		if nouveauGarde || mode == "remplacer" {
			garder = append(garder, b)
		}
	}
	e.Bonus = garder
	f.EffetsActifs = slices.DeleteFunc(f.EffetsActifs, func(x EffetActif) bool { return len(x.Bonus) == 0 && x.Recurrent == nil })
	return avant
}

func copieEffet(x EffetActif) EffetActif {
	x.Bonus = slices.Clone(x.Bonus)
	return x
}

// Remettre rend aux effets actifs ce qu'ils étaient avant un cumul : un effet encore là reprend
// ses bonus, un effet retiré revient.
func (f *Feuille) Remettre(l []EffetActif) {
	for _, x := range l {
		if i := slices.IndexFunc(f.EffetsActifs, func(y EffetActif) bool { return y.ID == x.ID && y.Le == x.Le }); i >= 0 {
			f.EffetsActifs[i] = x
			continue
		}
		if len(f.EffetsActifs) < effetsActifsMax && !slices.ContainsFunc(f.EffetsActifs, func(y EffetActif) bool { return y.ID == x.ID }) {
			f.EffetsActifs = append(f.EffetsActifs, x)
		}
	}
}

// ArreterPose retire l'effet n s'il est bien celui posé à ce moment (le) ; false sinon.
func (f *Feuille) ArreterPose(n int, le float64) bool {
	i := slices.IndexFunc(f.EffetsActifs, func(x EffetActif) bool { return x.ID == n && x.Le == le })
	if i < 0 {
		return false
	}
	f.EffetsActifs = slices.Delete(f.EffetsActifs, i, i+1)
	return true
}

// ChargesDe : les charges d'une utilisation (nil : pas de charges).
func ChargesDe(u *modele.UtilisationObjet) *modele.Charges {
	if u == nil || u.Conso != "charges" {
		return nil
	}
	return u.Charges
}

// Propositions (1.7.0) : un joueur propose d'utiliser un objet ou une capacité de son PJ ; le MJ
// valide (l'utilisation se fait alors, avec les jets qu'il a pu corriger) ou refuse. La feuille
// garde celles en attente et les dernières tranchées, que le joueur voit.

// Bornes des propositions : en attente à la fois, et tranchées gardées.
const (
	propositionsAttente = 5
	propositionsGardees = 10
)

// PropositionUsage : une utilisation proposée par le joueur.
type PropositionUsage struct {
	ID     int        `json:"id"`
	Source string     `json:"source"`
	Nom    string     `json:"nom"`
	Jets   []int      `json:"jets,omitempty"`
	Arme   *ArmeVisee `json:"arme,omitempty"`
	Par    string     `json:"par,omitempty"`
	Le     float64    `json:"le,omitempty"`
	// Statut : vide tant que le MJ n'a pas tranché ; validee ou refusee ensuite, avec Texte (ce
	// qui s'est passé, ou le motif du refus) et Usage (l'utilisation faite).
	Statut string `json:"statut,omitempty"`
	Texte  string `json:"texte,omitempty"`
	Usage  int    `json:"usage,omitempty"`
	// Reserve : le texte cite une valeur réservée au MJ, le joueur ne le reçoit pas
	Reserve bool `json:"reserve,omitempty"`
}

// Proposer range une proposition en attente et lui donne son identifiant.
func (f *Feuille) Proposer(p PropositionUsage) (PropositionUsage, error) {
	n := 0
	p.ID = 1
	for _, x := range f.Propositions {
		p.ID = max(p.ID, x.ID+1)
		if x.Statut == "" {
			n++
		}
	}
	if n >= propositionsAttente {
		return p, invalide("%d propositions attendent déjà le MJ.", n)
	}
	p.Statut, p.Texte, p.Usage = "", "", 0
	f.Propositions = append(f.Propositions, p)
	return p, nil
}

// EnAttente : la proposition n, si le MJ ne l'a pas encore tranchée.
func (f *Feuille) EnAttente(n int) (PropositionUsage, bool) {
	for _, x := range f.Propositions {
		if x.ID == n && x.Statut == "" {
			return x, true
		}
	}
	return PropositionUsage{}, false
}

// Trancher note la décision du MJ sur la proposition n (statut vide : elle est retirée) ; seules
// les propositionsGardees dernières tranchées restent.
func (f *Feuille) Trancher(n int, statut, texte string, usage int, reserve bool) {
	i := slices.IndexFunc(f.Propositions, func(x PropositionUsage) bool { return x.ID == n })
	if i < 0 {
		return
	}
	if statut == "" {
		f.Propositions = slices.Delete(f.Propositions, i, i+1)
	} else {
		f.Propositions[i].Statut, f.Propositions[i].Texte, f.Propositions[i].Usage, f.Propositions[i].Reserve = statut, texte, usage, reserve
	}
	tranchees := 0
	for j := len(f.Propositions) - 1; j >= 0; j-- {
		if f.Propositions[j].Statut == "" {
			continue
		}
		if tranchees++; tranchees > propositionsGardees {
			f.Propositions = slices.Delete(f.Propositions, j, j+1)
		}
	}
	if len(f.Propositions) == 0 {
		f.Propositions = nil
	}
}

func (f *Feuille) verifierPropositions() error {
	if len(f.Propositions) > propositionsAttente+propositionsGardees {
		return invalide("propositions : %d au plus.", propositionsAttente+propositionsGardees)
	}
	for _, p := range f.Propositions {
		if len(p.Source) > 200 || len([]rune(p.Nom)) > 200 || len([]rune(p.Texte)) > 2000 || len(p.Jets) > 4 || len([]rune(p.Par)) > 300 ||
			(p.Arme != nil && len([]rune(p.Arme.Nom)) > 200) ||
			(p.Statut != "" && p.Statut != "validee" && p.Statut != "refusee") {
			return invalide("propositions : proposition n°%d invalide.", p.ID)
		}
	}
	return nil
}
