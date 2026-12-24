package combat

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Tchyze/cof_dm/internal/des"
	"github.com/Tchyze/cof_dm/internal/formules"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// Sauvegardes et pertes de ressource : un même jet que le MJ demande à un ou plusieurs combattants. Le
// pack dit lequel, et ce qu'il lit (combat.sauvegardes, combat.pertes).

const (
	genreSauvegarde = "sauvegarde"
	genrePerte      = "perte"
)

// Serie : la dernière demande, une ligne par combattant.
type Serie struct {
	Genre      string       `json:"genre"` // sauvegarde ou perte
	Cle        string       `json:"cle"`
	Nom        string       `json:"nom"`
	Difficulte int          `json:"difficulte,omitempty"`
	Ressource  string       `json:"ressource,omitempty"` // le nom de celle que coûte une perte
	Lignes     []LigneSerie `json:"lignes"`
}

// LigneSerie : le jet d'un combattant. Pour une perte : le montant prévu, ce qu'ont donné ses dés, ce
// qui est vraiment perdu et ce qui reste.
type LigneSerie struct {
	Lance
	Permises []DepensePermise `json:"permises,omitempty"`
	Montant  string           `json:"montant,omitempty"`
	Detail   string           `json:"detail,omitempty"`
	Perdu    int              `json:"perdu"`
	Reste    int              `json:"reste"`
}

// demandes : les combattants visés, chacun une fois, dans l'ordre reçu.
func (st *Etat) demandes(p Action) ([]*Combattant, error) {
	ids := p.Cibles
	if len(ids) == 0 && p.ID != "" {
		ids = []string{p.ID}
	}
	var out []*Combattant
	for _, id := range ids {
		c, err := st.get(id)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		return nil, ErrAction("Choisissez au moins un combattant.")
	}
	return out, nil
}

// valeurDe : une formule du pack évaluée sur c, ses états compris (0 : pas de formule).
func (st *Etat) valeurDe(c *Combattant, chemin string) (int, error) {
	f := st.rg.prog.Formule(chemin)
	if f == nil {
		return 0, nil
	}
	n, err := f.Entier(formules.Contexte{Valeurs: st.effectives(c), ModDe: st.rg.modDe(c)})
	if err != nil {
		return 0, ErrAction(c.Nom + " : " + refusDuJet(err).Error())
	}
	return n, nil
}

// sauvegarde : un jet contre une difficulté, demandé à un ou plusieurs combattants.
func (st *Etat) sauvegarde(p Action) error {
	i := -1
	if x := st.rg.Pack.Combat; x != nil {
		i = slices.IndexFunc(x.Sauvegardes, func(s pack.Sauvegarde) bool { return s.Cle == p.Cle })
	}
	if i < 0 {
		return ErrAction("Le pack système de cet univers n'a pas cette sauvegarde.")
	}
	x := st.rg.Pack.Combat.Sauvegardes[i]
	cibles, err := st.demandes(p)
	if err != nil {
		return err
	}
	s := &Serie{Genre: genreSauvegarde, Cle: x.Cle, Nom: x.Nom, Difficulte: p.Difficulte}
	for _, c := range cibles {
		n, err := st.valeurDe(c, fmt.Sprintf("combat.sauvegardes.%d.bonus", i))
		if err != nil {
			return err
		}
		l, err := st.lancerPour(c, nil, x.Jet, x.Nom, map[string]any{"bonus": n, "valeur": n, "divers": p.Divers, "difficulte": p.Difficulte}, p.Variantes, p.Parametres, p.Saisies[c.ID])
		if err != nil {
			return err
		}
		s.Lignes = append(s.Lignes, LigneSerie{Lance: l, Permises: st.permises(c, l.Jet)})
		st.log(fmt.Sprintf("%s de %s (difficulté %d) : %s → %s", x.Nom, gras(c.Nom), p.Difficulte, l.Calc, strings.ToLower(l.Palier)), "etat")
	}
	st.Serie, st.Test, st.Zone = s, nil, nil
	return nil
}

// depenseSerie : un PJ paie sur sa sauvegarde. Une perte, elle, est déjà retirée : on l'annule et on la
// redemande.
func (st *Etat) depenseSerie(p Action) error {
	id := p.ID
	if st.Serie == nil || st.Serie.Genre != genreSauvegarde {
		return ErrAction("Aucune sauvegarde en cours.")
	}
	for i := range st.Serie.Lignes {
		l := &st.Serie.Lignes[i]
		if l.ID != id || l.Jet == nil {
			continue
		}
		c := st.Cbts[id]
		if err := st.depenser(c, l.Jet, p); err != nil {
			return err
		}
		st.lireLance(&l.Lance)
		l.Permises = st.permises(c, l.Jet)
		st.log(fmt.Sprintf("%s dépense %s : %s → %s", gras(c.Nom), strings.Join(l.Depenses, ", "), l.Calc, strings.ToLower(l.Palier)), "etat")
		return nil
	}
	return ErrAction("Ce combattant n'a pas lancé cette sauvegarde.")
}

// paliers : les verdicts possibles d'un jet, variantes comprises, dans l'ordre du pack.
func (rg *Regles) paliers(jet string) []Nomme {
	var out []Nomme
	ajouter := func(l []pack.Palier) {
		for _, x := range l {
			if !slices.ContainsFunc(out, func(n Nomme) bool { return n.Cle == x.Cle }) {
				out = append(out, Nomme{x.Cle, court("", x.Nom, x.Cle)})
			}
		}
	}
	for _, j := range rg.Pack.Jets {
		if j.Cle == jet {
			ajouter(j.Paliers)
			for _, v := range j.Variantes {
				ajouter(v.Paliers)
			}
		}
	}
	return out
}

// VerifierMontants : les montants d'une perte du pack (une clé de palier inconnue, ou une formule
// illisible, est refusée).
func (rg *Regles) VerifierMontants(perte string, montants map[string]string) error {
	i := -1
	if x := rg.Pack.Combat; x != nil {
		i = slices.IndexFunc(x.Pertes, func(p pack.Perte) bool { return p.Cle == perte })
	}
	if i < 0 {
		return ErrAction(fmt.Sprintf("Le pack système de cet univers n'a pas la perte « %.40s ».", perte))
	}
	paliers := rg.paliers(rg.Pack.Combat.Pertes[i].Jet)
	for _, k := range triees(montants) {
		if k != "reussite" && k != "echec" && !slices.ContainsFunc(paliers, func(n Nomme) bool { return n.Cle == k }) {
			return ErrAction(fmt.Sprintf("« %.40s » : ce n'est ni « reussite », ni « echec », ni un palier du jet de cette perte.", k))
		}
		if f := strings.TrimSpace(montants[k]); f != "" {
			if _, err := lancerOuNombre(rg.jeu(), f); err != nil {
				return ErrAction("Montant : " + err.Error())
			}
		}
	}
	return nil
}

func triees(m map[string]string) []string {
	l := make([]string, 0, len(m))
	for k := range m {
		l = append(l, k)
	}
	slices.Sort(l)
	return l
}

// perte : un jet qui fait perdre une ressource selon son verdict ; jamais sous 0.
func (st *Etat) perte(p Action) error {
	if err := st.rg.VerifierMontants(p.Cle, p.Montants); err != nil {
		return err
	}
	i := slices.IndexFunc(st.rg.Pack.Combat.Pertes, func(x pack.Perte) bool { return x.Cle == p.Cle })
	x := st.rg.Pack.Combat.Pertes[i]
	cibles, err := st.demandes(p)
	if err != nil {
		return err
	}
	nom := st.rg.nomRessource(x.Ressource)
	for _, c := range cibles { // avant tout jet : personne ne perd rien si l'un d'eux ne peut pas
		if err := st.exiger(c, "ressource."+x.Ressource+".max"); err != nil {
			return err
		}
		if st.compteur(c, x.Ressource).Max == 0 {
			return ErrAction(fmt.Sprintf("%s n'a pas de %s.", c.Nom, nom))
		}
	}
	s := &Serie{Genre: genrePerte, Cle: x.Cle, Nom: x.Nom, Ressource: nom}
	for _, c := range cibles {
		n, err := st.valeurDe(c, fmt.Sprintf("combat.pertes.%d.valeur", i))
		if err != nil {
			return err
		}
		l, err := st.lancerPour(c, nil, x.Jet, x.Nom, map[string]any{"bonus": n, "valeur": n, "divers": p.Divers, "difficulte": p.Difficulte}, p.Variantes, p.Parametres, p.Saisies[c.ID])
		if err != nil {
			return err
		}
		ligne := LigneSerie{Lance: l}
		montant, ok := p.Montants[l.Jet.Verdict.Cle]
		if !ok || l.Jet.Verdict.Cle == "" {
			montant = p.Montants[map[bool]string{true: "reussite", false: "echec"}[l.Reussi]]
		}
		var tire des.Resultat
		if ligne.Montant = strings.TrimSpace(montant); ligne.Montant != "" {
			if tire, err = lancerOuNombre(st.rg.jeu(), ligne.Montant); err != nil {
				return ErrAction("Montant : " + err.Error())
			}
			ligne.Detail = tire.Detail
		}
		k := st.compteur(c, x.Ressource)
		ligne.Perdu = min(k.Actuel, max(0, tire.Total))
		ligne.Reste = k.Actuel - ligne.Perdu
		texte := fmt.Sprintf("%s de %s : %s → %s", x.Nom, gras(c.Nom), l.Calc, strings.ToLower(l.Palier))
		if ligne.Perdu == 0 {
			st.log(texte+", rien de perdu.", "etat")
		} else if x.Ressource == st.rg.vie { // elle peut faire tomber : le bilan doit le savoir
			if err := st.modifierPv(c.ID, -ligne.Perdu, texte+fmt.Sprintf(", perd %d %s", ligne.Perdu, nom)); err != nil {
				return err
			}
		} else {
			k.Actuel = ligne.Reste
			st.poserCompteur(c, x.Ressource, k)
			st.log(fmt.Sprintf("%s, perd %d %s (reste %d).", texte, ligne.Perdu, nom, ligne.Reste), "etat")
		}
		s.Lignes = append(s.Lignes, ligne)
	}
	st.Serie, st.Test, st.Zone = s, nil, nil
	return nil
}
