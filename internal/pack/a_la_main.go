package pack

import "unicode/utf8"

// Les règles « à jouer à la main » : ce que le format ne décrit pas, dit au MJ en quelques mots. L'application
// ne les applique pas ; les joueurs ne les reçoivent jamais.

const (
	// ALaMainMax : règles à jouer à la main d'un jeu, tous fichiers ensemble.
	ALaMainMax      = 500
	texteALaMainMax = 2000
)

// ALaMain : une règle que la table applique elle-même.
type ALaMain struct {
	Titre string `json:"titre"`
	Texte string `json:"texte"`
	Livre string `json:"livre,omitempty"`
	Page  int    `json:"page,omitempty"`
}

func (v *validation) lesALaMain() {
	n := 0
	for _, f := range v.p.Porteurs() {
		n += len(f.ALaMain)
	}
	if n > ALaMainMax {
		v.echec("a_la_main", "%d règles à jouer à la main au plus, tous fichiers ensemble (%d ici)", ALaMainMax, n)
		return
	}
	for _, f := range v.p.Porteurs() {
		vus := map[string]bool{}
		for i := range f.ALaMain {
			x, ou := &f.ALaMain[i], joindre(f.chemin+"a_la_main", i)
			v.nom(ou+".titre", &x.Titre)
			if k := Cle(x.Titre); vus[k] && k != "" {
				v.echec(ou+".titre", "règle « %.80s » en double", x.Titre)
			} else {
				vus[k] = true
			}
			if n := utf8.RuneCountInString(x.Texte); n == 0 || n > texteALaMainMax {
				v.echec(ou+".texte", "un texte court : 1 à %d caractères", texteALaMainMax)
			}
			v.court(ou+".livre", x.Livre)
			if x.Page < 0 || x.Page > nombreAbsMax {
				v.echec(ou+".page", "un numéro de page")
			}
		}
	}
}

func titreALaMain(x *ALaMain) string { return x.Titre }

// RetirerALaMain : le pack sans cette règle ; nil : elle n'y est pas.
func (p *Pack) RetirerALaMain(sorte, extra, titre string) *Pack {
	return p.changerPorteur(sorte, extra, func(_ *[]Exemple, l *[]ALaMain) bool { return retirerNomme(l, titre, titreALaMain) })
}
