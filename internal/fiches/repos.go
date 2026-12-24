package fiches

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Tchyze/cof_dm/internal/pack"
)

// Repos : ce qu'il coûte et ce qu'il rend vient du pack (section « repos »).

// ReposFait : ce qu'un repos a changé.
type ReposFait struct {
	Cle     string            `json:"cle"`
	Nom     string            `json:"nom"`
	De      string            `json:"de,omitempty"` // le dé lancé (« d8 »), et son résultat
	Jet     int               `json:"jet,omitempty"`
	Change  []RessourceChange `json:"change"`
	Rendues int               `json:"rendues"` // capacités de nouveau utilisables

	NouveauJour bool `json:"nouveau_jour,omitempty"`
}

// RessourceChange : une ressource avant et après. Detail : ce qu'elle a reçu (« d8[5] + 2 (CON) = 7 »).
type RessourceChange struct {
	Cle    string `json:"cle"`
	Nom    string `json:"nom"`
	Avant  int    `json:"avant"`
	Apres  int    `json:"apres"`
	Rendu  int    `json:"rendu"`
	Cout   int    `json:"cout,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// Texte : le repos en clair, pour le journal et le message à l'écran.
func (x *ReposFait) Texte() string {
	var l []string
	for _, c := range x.Change {
		s := fmt.Sprintf("%s %d → %d", c.Nom, c.Avant, c.Apres)
		if c.Detail != "" {
			s = c.Detail + " " + c.Nom + fmt.Sprintf(" (%d → %d)", c.Avant, c.Apres)
		}
		l = append(l, s)
	}
	if x.Rendues > 0 {
		l = append(l, fmt.Sprintf("%d capacité%s de nouveau utilisable%s", x.Rendues, pluriel(x.Rendues), pluriel(x.Rendues)))
	}
	if len(l) == 0 {
		return x.Nom
	}
	return x.Nom + " : " + strings.Join(l, " ; ")
}

// Reposer applique le repos de cette clé à une feuille dérivée : son coût, ce qu'il rend (jamais
// moins que 0, jamais plus que le maximum), les utilisations qu'il remet à zéro. de : le résultat d'un
// dé lancé en vrai (nil : tirer(faces) le lance). En cas d'erreur, la feuille n'a pas changé. Les
// effets qui prennent fin à ce repos restent à retirer (Expirer).
func (f *Feuille) Reposer(cle string, de *int, tirer func(faces int) int, niveau int, rg *Regles) (*ReposFait, error) {
	i := -1
	if rg.Chiffree() {
		i = slices.IndexFunc(rg.Pack.Repos, func(r pack.Repos) bool { return r.Cle == cle })
	}
	if i < 0 {
		return nil, invalide("Ce repos n'est pas dans le pack système.")
	}
	r, c := rg.Pack.Repos[i], f.contexteAu(niveau, rg)
	for _, res := range rg.Pack.Ressources { // un repos qui touche à ce qui n'est pas connu attend la saisie
		_, coute := r.Cout[res.Cle]
		_, rend := r.Rend[res.Cle]
		if (coute || rend) && c.manque()["ressource."+res.Cle+".max"] || c.depend(rg.prog.Formule(fmt.Sprintf("repos.%d.cout.%s", i, res.Cle))) ||
			c.depend(rg.prog.Formule(fmt.Sprintf("repos.%d.rend.%s", i, res.Cle))) {
			return nil, f.exigerSaisie(rg)
		}
	}
	x := &ReposFait{Cle: r.Cle, Nom: r.Nom, Change: []RessourceChange{}, NouveauJour: r.NouveauJour}
	if r.De != "" {
		x.De = f.texteChamp(rg, r.De)
		n := faces(x.De)
		switch {
		case n == 0:
			return nil, invalide("%s : choisissez d'abord un dé sur la feuille.", rg.NomCible(r.De))
		case de == nil:
			x.Jet = tirer(n)
		case *de < 1 || *de > n:
			return nil, invalide("%s (%s) : entre 1 et %d.", rg.NomCible(r.De), x.De, n)
		default:
			x.Jet = *de
		}
		c["de_lance"] = x.Jet
	} else if de != nil {
		return nil, invalide("%s : ce repos ne demande pas de dé.", r.Nom)
	}
	valeur := func(genre, k string) (int, error) {
		n, err := rg.prog.Formule(fmt.Sprintf("repos.%d.%s.%s", i, genre, k)).Entier(c.evaluer())
		if err != nil {
			return 0, invalide("%s, %s : %v.", r.Nom, rg.NomCible(k), err)
		}
		return max(0, n), nil
	}
	for _, res := range rg.Pack.Ressources {
		k := res.Cle
		_, coute := r.Cout[k]
		_, rend := r.Rend[k]
		if !coute && !rend {
			continue
		}
		y := RessourceChange{Cle: k, Nom: res.Court(), Avant: f.ActuelDe(k)}
		var err error
		if coute {
			if y.Cout, err = valeur("cout", k); err != nil {
				return nil, err
			}
			if y.Cout > y.Avant {
				return nil, invalide("%s : il en faut %d, il en reste %d.", res.Nom, y.Cout, y.Avant)
			}
		}
		if rend {
			if y.Rendu, err = valeur("rend", k); err != nil {
				return nil, err
			}
			if r.De != "" && slices.Contains(rg.prog.Formule(fmt.Sprintf("repos.%d.rend.%s", i, k)).Noms(), "de_lance") {
				y.Detail = fmt.Sprintf("%s = %d", rg.detailSomme(rg.prog.Formule(fmt.Sprintf("repos.%d.rend.%s", i, k)), c, "de_lance", x.De), y.Rendu)
			}
		}
		y.Apres = max(0, min(f.MaxDe(k), y.Avant-y.Cout+y.Rendu))
		x.Change = append(x.Change, y)
	}
	f.Ressources = maps.Clone(f.Ressources)
	for _, y := range x.Change {
		n := y.Apres
		if y.Cle == rg.Vie() && y.Cout == 0 && y.Rendu > 0 && y.Rendu >= f.MaxDe(y.Cle) {
			f.Fixer(y.Cle, nil) // pleine : elle suit son maximum
			continue
		}
		f.Fixer(y.Cle, &n)
	}
	pars := []string{"repos:" + r.Cle}
	if r.NouveauJour {
		pars = append(pars, "jour")
	}
	x.Rendues = f.RemettreAZero(pars...)
	return x, nil
}
