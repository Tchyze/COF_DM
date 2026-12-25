package combat

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"

	"github.com/Tchyze/cof_dm/internal/des"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// De lance un dé à `faces` faces. Remplaçable dans les tests.
var De = func(faces int) int { return rand.IntN(faces) + 1 }

type Jet struct {
	Total  int
	Detail string
}

// Lancer évalue une formule de dés ordinaires comme « 2d6+3 » ou « 1d8+1d6-1 », et multiplie le total
// (dégâts d'un critique ; 1 ou moins : rien). ok=false si elle est illisible.
func Lancer(expr string, mult int) (Jet, bool) {
	j, err := lancerDm(nil, expr, dosage{facteur: mult, sur: "total"}, De)
	return j, err == nil
}

// dosage : ce que le palier fait des dés d'une part de dégâts.
type dosage struct {
	facteur int
	sur     string
	encore  des.Encore
}

// doser : celui d'une part, la principale (l'arme) ou une autre.
func doser(d *pack.Degats, principale bool) dosage {
	if d == nil {
		return dosage{facteur: 1}
	}
	x := dosage{facteur: d.Facteur, sur: d.Sur}
	if r := d.Relance; r != nil && (principale || r.Parts) {
		x.encore = des.Encore{Fois: r.Fois, Bonus: r.Bonus}
	}
	return x
}

// aLancer : ce que la table lance pour cette part, quand le palier en relance les dés ; vide : ce qu'elle dit.
func (st *Etat) aLancer(d *pack.Degats, principale bool, dm string) string {
	x := doser(d, principale)
	if x.encore.Fois == 0 || strings.TrimSpace(dm) == "" {
		return ""
	}
	return st.rg.jeu().ALancer(dm, x.facteur, x.sur, x.encore)
}

// lancerDm : les dégâts d'un coup, multipliés comme le dit le verdict (voir des.LancerDegats), les faces
// tirées par de (une zone relit les mêmes). L'erreur s'affiche telle quelle.
func lancerDm(jeu *des.Jeu, expr string, x dosage, de func(int) int) (Jet, error) {
	total, detail, err := jeu.LancerDegats(expr, x.facteur, x.sur, x.encore, de)
	var precis des.ErrDe
	switch {
	case errors.As(err, &precis):
		return Jet{}, ErrAction(fmt.Sprintf("Dégâts « %s » : %v.", expr, precis))
	case err != nil:
		return Jet{}, ErrAction(fmt.Sprintf("Formule de dégâts illisible : « %s ». Exemple : 1d8+2.", expr))
	}
	return Jet{Total: total, Detail: detail}, nil
}
