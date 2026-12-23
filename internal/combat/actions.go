package combat

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Budget d'actions d'un tour : le pack en donne les combinaisons permises (combat.budget), chacune
// une liste d'actions d'attaque (A), de mouvement (M) ou limitées (L).
// Un état « une_action » ne laisse qu'une action, attaque ou mouvement ; un état « bloque », aucune.
// Les actions gratuites (riposte, attaque offerte par une capacité…) ne consomment rien.
// Sans budget, seuls les états bloquants et l'inconscience empêchent d'agir.
//
// Clés de Combattant.Act : "A", "M", "L", suivies de 2, 3… pour la même action refaite, et "LA" (action
// limitée consommée par une attaque : les attaques suivantes de la même capacité restent permises).

func nouvellesActions() map[string]bool {
	return map[string]bool{"A": false, "M": false, "M2": false, "L": false, "LA": false}
}

// genreAction : une action du tour : sa lettre, sa clé dans le budget du pack, ses noms au journal.
type genreAction struct{ lettre, cle, nom, une, plusieurs string }

var actions = []genreAction{
	{"A", "attaque", "d'attaque", "une attaque", "attaques"},
	{"M", "mouvement", "de mouvement", "un mouvement", "mouvements"},
	{"L", "limitee", "limitée", "une action limitée", "actions limitées"},
}

func rangDe(k string, n int) string {
	if n == 1 {
		return k
	}
	return k + strconv.Itoa(n)
}

// faites : combien d'actions k le combattant a faites ce tour.
func (c *Combattant) faites(k string) int {
	n := 0
	for c.Act[rangDe(k, n+1)] {
		n++
	}
	return n
}

// empecheAgir : raison pour laquelle le combattant ne peut rien faire ce tour, ou "".
func (st *Etat) empecheAgir(c *Combattant) string {
	if c.Pv <= 0 {
		if c.Camp == "pj" {
			return c.Nom + " est inconscient : il ne peut pas agir."
		}
		return c.Nom + " est hors de combat."
	}
	for _, e := range st.etatsTries(c) {
		if x, _ := st.rg.etat(e); x.Bloque {
			return c.Nom + " est " + strings.ToLower(e) + " : aucune action possible ce tour."
		}
	}
	return ""
}

// Possible indique si le combattant courant peut encore faire l'action k ("A", "M" ou "L").
// Le message explique le refus.
func (st *Etat) Possible(c *Combattant, k string) (bool, string) {
	if r := st.empecheAgir(c); r != "" {
		return false, r
	}
	i := slices.IndexFunc(actions, func(x genreAction) bool { return x.lettre == k })
	if i < 0 {
		return false, "Type d'action inconnu."
	}
	budget := st.rg.budget()
	if len(budget) == 0 {
		return true, ""
	}
	total := 0
	for _, x := range actions {
		total += c.faites(x.lettre)
	}
	for e := range c.Etats {
		if x, _ := st.rg.etat(e); x.UneAction && (total > 0 || k == "L") {
			return false, c.Nom + " n'a qu'une action ce tour, attaque ou mouvement."
		}
	}
	for _, ligne := range budget {
		ok := true
		for _, x := range actions {
			n := c.faites(x.lettre)
			if x.lettre == k {
				n++
			}
			permises := 0
			for _, y := range ligne {
				if y == x.cle {
					permises++
				}
			}
			ok = ok && n <= permises
		}
		if ok {
			return true, ""
		}
	}
	return false, fmt.Sprintf("%s ne peut plus faire d'action %s ce tour (déjà fait : %s).", c.Nom, actions[i].nom, resumeActions(c))
}

func resumeActions(c *Combattant) string {
	var p []string
	for _, x := range actions {
		switch n := c.faites(x.lettre); {
		case n == 1:
			p = append(p, x.une)
		case n > 1:
			p = append(p, fmt.Sprintf("%d %s", n, x.plusieurs))
		}
	}
	if len(p) == 0 {
		return "rien"
	}
	return strings.Join(p, ", ")
}

// consommer réserve l'action k pour le combattant courant, ou renvoie une erreur.
func (st *Etat) consommer(c *Combattant, k string) error {
	if cur := st.Courant(); cur == nil || cur.ID != c.ID {
		return ErrAction("Ce n'est pas le tour de " + c.Nom + ".")
	}
	if ok, raison := st.Possible(c, k); !ok {
		return ErrAction(raison)
	}
	if len(st.rg.budget()) > 0 {
		c.Act[rangDe(k, c.faites(k)+1)] = true
	}
	return nil
}

// actionAttaque vérifie et consomme l'action correspondant à une attaque.
// mode : "A" (attaque normale), "L" (capacité limitée), "LS" (attaque suivante de la même capacité
// limitée, ex. Double attaque) ou "G" (action gratuite : riposte, capacité, hors de son tour).
func (st *Etat) actionAttaque(a *Combattant, mode string) (string, error) {
	if mode == "" {
		mode = "A"
	}
	if mode == "G" {
		if a.Pv <= 0 {
			return "", ErrAction(st.empecheAgir(a))
		}
		for _, e := range st.etatsTries(a) {
			if x, _ := st.rg.etat(e); x.Bloque {
				return "", ErrAction(a.Nom + " est " + strings.ToLower(e) + " : il ne peut pas attaquer, même en action gratuite.")
			}
		}
		return " (action gratuite)", nil
	}
	if cur := st.Courant(); cur == nil || cur.ID != a.ID {
		return "", ErrAction("Ce n'est pas le tour de " + a.Nom + ". Une attaque hors de son tour (riposte, capacité) se déclare en « action gratuite ».")
	}
	switch mode {
	case "A":
		return "", st.consommer(a, "A")
	case "L":
		if err := st.consommer(a, "L"); err != nil {
			return "", err
		}
		a.Act["LA"] = true
		return " (action limitée)", nil
	case "LS":
		if !a.Act["LA"] {
			return "", ErrAction("Aucune capacité limitée en cours : choisissez d'abord « Capacité limitée (L) » pour la première attaque.")
		}
		if r := st.empecheAgir(a); r != "" {
			return "", ErrAction(r)
		}
		return " (suite de l'action limitée)", nil
	}
	return "", ErrAction("Type d'action inconnu.")
}
