package agenda

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Tchyze/cof_dm/internal/modele"
)

// Sondage de dates : le MJ propose plusieurs créneaux pour une séance d'une campagne ; chaque joueur
// répond oui, peut-être ou non à chacun, pour le PJ qu'il y joue ; le MJ retient un créneau, et la
// séance est créée dans l'agenda. Un document par sondage (collection « sondages ») ; plusieurs
// sondages peuvent être ouverts à la fois dans une campagne.

// VotesSondage : ce qu'on répond à un créneau proposé.
var VotesSondage = []string{"oui", "peut-être", "non"}

// Statuts d'un sondage.
const (
	SondageOuvert = "ouvert"
	SondageClos   = "clos" // retenu : le créneau choisi (0 : clos sans choisir)
)

// Limites d'un sondage.
const (
	MaxCreneaux    = 20
	maxTitreSond   = 200
	maxTexteSond   = 4000
	MsgSondageClos = "Ce sondage est clos."
)

// CreneauSondage : une date proposée, avec son heure et sa durée (facultatives, comme une séance).
type CreneauSondage struct {
	ID    int    `json:"id"`
	Date  string `json:"date"`
	Heure string `json:"heure,omitempty"`
	Duree string `json:"duree,omitempty"`
}

// VoteSondage : la réponse d'un PJ (de son joueur) à un créneau.
type VoteSondage struct {
	Creneau int     `json:"creneau"`
	PJ      int64   `json:"pj"`
	Reponse string  `json:"reponse"`
	Le      float64 `json:"le,omitempty"`
	Par     string  `json:"par,omitempty"` // « MJ » : noté par le MJ pour le joueur ; vide : le joueur lui-même
}

type Sondage struct {
	Campagne int64            `json:"campagne"`
	Titre    string           `json:"titre,omitempty"`
	Texte    string           `json:"texte,omitempty"`  // pour les joueurs ; repris dans la séance créée
	Limite   string           `json:"limite,omitempty"` // AAAA-MM-JJ, indicative : rien ne se ferme seul
	Creneaux []CreneauSondage `json:"creneaux"`
	Votes    []VoteSondage    `json:"votes"`
	Statut   string           `json:"statut"`
	Retenu   int              `json:"retenu,omitempty"`
	Seance   int64            `json:"seance,omitempty"` // la séance créée au choix du créneau
	Suivant  int              `json:"suivant"`          // dernier numéro de créneau donné
}

// NormaliserSondage relit un sondage (écriture, restauration, synchronisation) : refusé s'il est
// illisible ; les votes d'un créneau disparu ou en double sont écartés (le dernier l'emporte).
func NormaliserSondage(data []byte) (*Sondage, error) {
	var x Sondage
	if err := json.Unmarshal(data, &x); err != nil {
		return nil, fmt.Errorf("sondage illisible")
	}
	if err := x.Verifier(); err != nil {
		return nil, err
	}
	return &x, nil
}

// Verifier contrôle le sondage et le remet en forme.
func (x *Sondage) Verifier() error {
	if x.Campagne <= 0 {
		return fmt.Errorf("un sondage appartient à une campagne")
	}
	x.Titre, x.Texte, x.Limite = strings.TrimSpace(x.Titre), strings.TrimSpace(x.Texte), strings.TrimSpace(x.Limite)
	if utf8.RuneCountInString(x.Titre) > maxTitreSond {
		return fmt.Errorf("titre trop long (%d caractères au plus)", maxTitreSond)
	}
	if utf8.RuneCountInString(x.Texte) > maxTexteSond {
		return fmt.Errorf("texte trop long (%d caractères au plus)", maxTexteSond)
	}
	if x.Limite != "" {
		if _, err := time.Parse("2006-01-02", x.Limite); err != nil {
			return fmt.Errorf("date limite AAAA-MM-JJ attendue")
		}
	}
	if x.Statut == "" {
		x.Statut = SondageOuvert
	}
	if x.Statut != SondageOuvert && x.Statut != SondageClos {
		return fmt.Errorf("statut de sondage inconnu %q", x.Statut)
	}
	if len(x.Creneaux) == 0 {
		return fmt.Errorf("proposez au moins une date")
	}
	if len(x.Creneaux) > MaxCreneaux {
		return fmt.Errorf("%d dates au plus", MaxCreneaux)
	}
	ids := map[int]bool{}
	for i := range x.Creneaux {
		c := &x.Creneaux[i]
		if c.ID <= 0 || ids[c.ID] {
			return fmt.Errorf("date %d : numéro de créneau invalide", i+1)
		}
		ids[c.ID] = true
		if c.ID > x.Suivant {
			x.Suivant = c.ID
		}
		if err := c.verifier(); err != nil {
			return fmt.Errorf("date %d : %v", i+1, err)
		}
	}
	if x.Retenu != 0 && !ids[x.Retenu] {
		return fmt.Errorf("le créneau retenu n'est pas proposé")
	}
	votes, place := []VoteSondage{}, map[[2]int64]int{}
	for _, v := range x.Votes {
		if !ids[v.Creneau] || v.PJ <= 0 || !VotePermis(v.Reponse) || v.Reponse == "" {
			continue
		}
		cle := [2]int64{int64(v.Creneau), v.PJ}
		if j, deja := place[cle]; deja {
			votes[j] = v
			continue
		}
		place[cle] = len(votes)
		votes = append(votes, v)
	}
	x.Votes = votes
	return nil
}

func (c *CreneauSondage) verifier() error {
	c.Date, c.Heure, c.Duree = strings.TrimSpace(c.Date), strings.TrimSpace(c.Heure), strings.TrimSpace(c.Duree)
	if _, err := time.Parse("2006-01-02", c.Date); err != nil {
		return fmt.Errorf("date AAAA-MM-JJ attendue")
	}
	if c.Heure != "" {
		h, ok := modele.LireHeure(c.Heure)
		if !ok {
			return fmt.Errorf("heure HH:MM attendue")
		}
		c.Heure = h
	}
	if c.Duree != "" {
		if _, ok := modele.MinutesDuree(c.Duree); !ok {
			return fmt.Errorf("durée illisible : %q", c.Duree)
		}
	}
	return nil
}

// VotePermis : une réponse permise (vide : retirer la sienne).
func VotePermis(r string) bool {
	if r == "" {
		return true
	}
	for _, o := range VotesSondage {
		if r == o {
			return true
		}
	}
	return false
}

// Creneau renvoie le créneau de ce numéro.
func (x *Sondage) Creneau(id int) (CreneauSondage, bool) {
	for _, c := range x.Creneaux {
		if c.ID == id {
			return c, true
		}
	}
	return CreneauSondage{}, false
}

// Voter range la réponse d'un PJ à un créneau (vide : la retire) ; renvoie la réponse d'avant.
func (x *Sondage) Voter(creneau int, pj int64, reponse, par string, le float64) (avant string, err error) {
	if x.Statut != SondageOuvert {
		return "", fmt.Errorf("%s", MsgSondageClos)
	}
	if _, ok := x.Creneau(creneau); !ok {
		return "", fmt.Errorf("ce créneau n'est pas proposé")
	}
	if !VotePermis(reponse) {
		return "", fmt.Errorf("réponse attendue : %s", strings.Join(VotesSondage, ", "))
	}
	l := x.Votes[:0:0]
	for _, v := range x.Votes {
		if v.Creneau == creneau && v.PJ == pj {
			avant = v.Reponse
			continue
		}
		l = append(l, v)
	}
	if reponse != "" {
		l = append(l, VoteSondage{Creneau: creneau, PJ: pj, Reponse: reponse, Le: le, Par: par})
	}
	x.Votes = l
	return avant, nil
}

// RemplacerCreneaux met les créneaux proposés à jour : un créneau sans numéro est nouveau, un créneau
// connu garde son numéro (et ses votes s'il ne change ni de date ni d'heure), un créneau absent est
// retiré avec ses votes.
func (x *Sondage) RemplacerCreneaux(l []CreneauSondage) error {
	avant := map[int]CreneauSondage{}
	for _, c := range x.Creneaux {
		avant[c.ID] = c
	}
	garde, out := map[int]bool{}, []CreneauSondage{}
	for _, c := range l {
		if c.ID != 0 {
			a, ok := avant[c.ID]
			if !ok || garde[c.ID] {
				return fmt.Errorf("créneau n°%d inconnu", c.ID)
			}
			if err := c.verifier(); err != nil {
				return err
			}
			if a.Date != c.Date || a.Heure != c.Heure {
				x.Suivant++ // autre moment : un autre créneau, les réponses d'avant n'y valent plus
				c.ID = x.Suivant
			}
		} else {
			x.Suivant++
			c.ID = x.Suivant
		}
		garde[c.ID] = true
		out = append(out, c)
	}
	x.Creneaux = out
	return x.Verifier()
}

// RetirerPJ efface les votes d'un PJ (fiche supprimée) ; vrai s'il en avait.
func (x *Sondage) RetirerPJ(pj int64) bool {
	l, change := x.Votes[:0:0], false
	for _, v := range x.Votes {
		if v.PJ == pj {
			change = true
			continue
		}
		l = append(l, v)
	}
	x.Votes = l
	return change
}

// JSON : le sondage tel qu'il est rangé.
func (x *Sondage) JSON() []byte {
	if x.Votes == nil {
		x.Votes = []VoteSondage{}
	}
	b, _ := json.Marshal(x)
	return b
}
