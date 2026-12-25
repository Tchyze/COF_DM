package pack

import (
	"fmt"
	"slices"
	"strings"
)

// Ce qu'un jet peut lire dépend de qui le lance : une attaque ne connaît pas de difficulté, un test n'a
// pas de « critique sur », et seul le jet d'une attaque connaît son arme (« arme.… »). Une formule qui lit une valeur que personne ne donne à cet endroit vaudrait 0
// sans que rien le dise : l'import d'un pack la refuse ; un pack déjà rangé garde ses résultats, et le MJ
// en est averti.

// place : un endroit du pack qui lance un jet, et les entrées qu'il lui donne.
type place struct {
	chemin, nom, jet string
	donne            []string
}

// arme : ce qu'une attaque donne à son jet, en plus de ce que dit « donne ».
const arme = "arme."

// manque : un nom que le moteur donne à certains jets, mais pas ici.
func (x place) manque(nom string) bool {
	if strings.HasPrefix(nom, arme) {
		return !slices.Contains(x.donne, arme)
	}
	return slices.Contains(entrees, nom) && !slices.Contains(x.donne, nom)
}

// places : tous les endroits du pack qui lancent un jet.
func (p *Pack) places() []place {
	attaque := []string{"bonus", "valeur", "divers", "crit", "defense", arme} // « defense » sans « contre » : refusé ailleurs
	defense := []string{"bonus", "valeur", "divers"}
	test := []string{"bonus", "valeur", "carac", "mod", "divers", "difficulte"}
	demande := []string{"bonus", "valeur", "divers", "difficulte"}
	seul := []string{"bonus", "valeur", "divers"}
	oppose := func(cle string) string {
		if i := p.placeJet(cle); i >= 0 && p.Jets[i].Opposition != nil {
			return p.Jets[i].Opposition.Jet
		}
		return ""
	}
	var l []place
	for i, a := range p.Attaques {
		if a.Jet == "" {
			continue
		}
		l = append(l, place{joindre("attaques", i), "une attaque", a.Jet, attaque})
		if x := oppose(a.Jet); x != "" && len(a.Defenses) > 0 {
			l = append(l, place{joindre("attaques", i) + ".defenses", "la défense opposée à une attaque", x, defense})
		}
		if e := a.Encaissement; e != nil && e.Jet != "" {
			l = append(l, place{joindre("attaques", i) + ".encaissement", "un encaissement", e.Jet, seul})
		}
	}
	for i, t := range p.Tests {
		donne := test
		if t.Sur != "caracteristiques" && (t.Avec == "" || t.Avec == "liee" && slices.ContainsFunc(p.Competences, func(c Competence) bool { return c.Carac == "" })) {
			donne = []string{"bonus", "valeur", "divers", "difficulte"} // pas de caractéristique associée
		}
		l = append(l, place{joindre("tests", i), "un test", t.Jet, donne})
		if x := oppose(t.Jet); x != "" {
			l = append(l, place{joindre("tests", i), "un test opposé", x, donne})
		}
	}
	if p.Combat == nil { // les attaques se jouent quand même, avec le combat du pack minimal
		return l
	}
	if t := p.Combat.Test; t != nil {
		l = append(l, place{"combat.test", "un test", t.Jet, test})
		if x := oppose(t.Jet); x != "" {
			l = append(l, place{"combat.test", "un test opposé", x, test})
		}
	}
	if x := p.Combat.InitiativeJet; x != nil {
		l = append(l, place{"combat.initiative_jet", "une initiative", x.Jet, seul})
	}
	for i, x := range p.Combat.Sauvegardes {
		l = append(l, place{joindre("combat.sauvegardes", i), "une sauvegarde", x.Jet, demande})
	}
	for i, x := range p.Combat.Pertes {
		l = append(l, place{joindre("combat.pertes", i), "une perte", x.Jet, demande})
	}
	return l
}

func (p *Pack) placeJet(cle string) int {
	return slices.IndexFunc(p.Jets, func(j Jet) bool { return j.Cle == cle })
}

// remplacer : par quoi écrire une valeur que rien ne donne à x.
func (x place) remplacer(nom string) string {
	switch {
	case strings.HasPrefix(nom, arme):
		return "les valeurs d'arme ne se lisent que dans le jet d'une attaque : écrivez un jet à part pour cet endroit"
	case nom == "bonus_des":
		return `pour des dés en plus, donnez au jet un paramètre, "parametres": [{"cle": "des_bonus", "nom": "Dés bonus", "min": 0, "max": 10}], et lisez « p.des_bonus »`
	case nom == "difficulte" && (x.nom == "un encaissement" || x.nom == "une initiative"):
		return "écrivez ce nombre dans le jet (« seuil »)"
	case nom == "defense" && !slices.Contains(x.donne, "difficulte"):
		return "écrivez ce nombre dans le jet (« seuil »)"
	case nom == "defense":
		return "lisez « difficulte »"
	case nom == "difficulte" && slices.Contains(x.donne, "defense"):
		return "dites ce que vise l'attaque (« contre ») et lisez « defense »"
	case (nom == "carac" || nom == "mod") && strings.HasPrefix(x.chemin, "tests."):
		return `donnez au test sa caractéristique ("avec": "choix", ou "liee" avec une « carac » sur chaque compétence), ou lisez « valeur »`
	case nom == "carac" || nom == "comp":
		return "lisez « valeur »"
	case nom == "mod":
		return "lisez « bonus »"
	case nom == "crit":
		return "écrivez le nombre lui-même"
	}
	return fmt.Sprintf(`donnez au jet un paramètre, "parametres": [{"cle": "%s", "nom": "…", "min": 0, "max": 100}], et lisez « p.%s »`, nom, nom)
}

// JamaisFournies : les valeurs qu'une formule lit là où rien ne les donne, une erreur par formule et par
// nom, dans l'ordre des endroits qui lancent un jet.
func (p *Pack) JamaisFournies(prog *Programmes) (out []*Erreur) {
	vues := map[string]bool{}
	for _, x := range p.places() {
		i := p.placeJet(x.jet)
		if i < 0 {
			continue
		}
		debuts := []string{joindre("jets", i) + "."}
		if p.Combat != nil {
			for k, e := range p.Combat.Etats {
				if _, ok := e.Jets[x.jet]; ok {
					debuts = append(debuts, fmt.Sprintf("combat.etats.%d.jets.%s.", k, x.jet))
				}
			}
		}
		for _, chemin := range prog.chemins(debuts...) {
			f := prog.formules[chemin]
			for _, n := range f.Noms() {
				if !x.manque(n) || vues[chemin+" "+n] {
					continue
				}
				vues[chemin+" "+n] = true
				out = append(out, &Erreur{Chemin: chemin, Msg: fmt.Sprintf(
					"la formule « %s » lit « %s », que rien ne donne à %s (%s). Ce jet peut y lire : %s. Pour la remplacer : %s",
					f.Texte(), n, x.nom, x.chemin, strings.ReplaceAll(strings.Join(x.donne, ", "), arme, arme+"…"), x.remplacer(n))})
			}
		}
	}
	return out
}
