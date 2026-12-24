package combat

import (
	"errors"
	"fmt"
	"math/rand/v2"

	"github.com/Tchyze/cof_dm/internal/des"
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
	j, err := lancerDm(nil, expr, mult, "total", De)
	return j, err == nil
}

// lancerDm : les dégâts d'un coup, multipliés comme le dit le verdict (voir des.LancerDegats), les faces
// tirées par de (une zone relit les mêmes). L'erreur s'affiche telle quelle.
func lancerDm(jeu *des.Jeu, expr string, mult int, sur string, de func(int) int) (Jet, error) {
	total, detail, err := jeu.LancerDegats(expr, mult, sur, de)
	var precis des.ErrDe
	switch {
	case errors.As(err, &precis):
		return Jet{}, ErrAction(fmt.Sprintf("Dégâts « %s » : %v.", expr, precis))
	case err != nil:
		return Jet{}, ErrAction(fmt.Sprintf("Formule de dégâts illisible : « %s ». Exemple : 1d8+2.", expr))
	}
	return Jet{Total: total, Detail: detail}, nil
}
