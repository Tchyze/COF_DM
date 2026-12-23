package pack

import "strings"

// Emplacement : où se porte un objet de l'inventaire. Nombre : combien d'objets s'y portent à la
// fois (0 : un). Occupe : les emplacements que prend en fait un objet porté là (une arme à deux
// mains prend les deux mains) ; vide : lui-même.
type Emplacement struct {
	Cle    string   `json:"cle"`
	Nom    string   `json:"nom"`
	Nombre int      `json:"nombre,omitempty"`
	Occupe []string `json:"occupe,omitempty"`
}

// EmplacementsParDefaut : les emplacements d'une feuille quand le pack n'en donne pas.
// Rien d'un livre : les parties du corps où l'on porte quelque chose.
var EmplacementsParDefaut = []Emplacement{
	{Cle: "tete", Nom: "Tête"}, {Cle: "cou", Nom: "Cou"}, {Cle: "epaules", Nom: "Épaules"},
	{Cle: "corps", Nom: "Corps"}, {Cle: "mains", Nom: "Mains"}, {Cle: "taille", Nom: "Taille"},
	{Cle: "pieds", Nom: "Pieds"}, {Cle: "anneau", Nom: "Anneau", Nombre: 2},
	{Cle: "main_principale", Nom: "Main principale"}, {Cle: "main_secondaire", Nom: "Main secondaire"},
	{Cle: "deux_mains", Nom: "Deux mains", Occupe: []string{"main_principale", "main_secondaire"}},
}

// CleEmplacement : la clé de l'emplacement que désigne s, par sa clé ou par son nom, sans tenir
// compte des majuscules, des accents ni des espaces (« Tête », « deux mains ») ; "" si aucun.
func CleEmplacement(liste []Emplacement, s string) string {
	norme := func(x string) string { return strings.ReplaceAll(Cle(x), " ", "_") }
	n := norme(s)
	if n == "" {
		return ""
	}
	for _, e := range liste {
		if norme(e.Cle) == n || norme(e.Nom) == n {
			return e.Cle
		}
	}
	return ""
}

// LesEmplacements : ceux du pack, sinon ceux par défaut (p peut être nil).
func (p *Pack) LesEmplacements() []Emplacement {
	if p == nil || len(p.Emplacements) == 0 {
		return EmplacementsParDefaut
	}
	return p.Emplacements
}
