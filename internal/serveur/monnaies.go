package serveur

import (
	"fmt"
	"slices"

	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/pack"
	"github.com/Tchyze/cof_dm/internal/store"
)

// Les monnaies : le pack dit lesquelles (sans pack, celles du pack minimal). Un montant rangé sous une
// monnaie qu'il ne déclare pas (pack changé ou retiré) est gardé et signalé au MJ, jamais montré à un
// joueur ; un écran ne peut ni en ajouter ni en changer un, seulement le mettre à zéro (MJ).

func (s *Serveur) monnaies() []pack.Monnaie { return s.store.Pack().Pack.LesMonnaies() }

func (s *Serveur) clesMonnaies() []string { return pack.ClesMonnaies(s.monnaies()) }

// monnaiesInconnues : « monnaie.<clé> », pour chaque montant d'une monnaie que le pack ne déclare pas.
func monnaiesInconnues(cles []string, montants ...modele.Pieces) []string {
	var l []string
	for _, p := range montants {
		for _, k := range p.Hors(cles) {
			if x := "monnaie." + k; !slices.Contains(l, x) {
				l = append(l, x)
			}
		}
	}
	slices.Sort(l)
	return l
}

// refusMonnaie : des pièces saisies d'une monnaie que le pack n'a pas.
func refusMonnaie(cles []string, p modele.Pieces) error {
	if h := p.Hors(cles); len(h) > 0 {
		return store.ErrValidation{Msg: fmt.Sprintf("Monnaie inconnue : « %.40s ».", h[0])}
	}
	return nil
}

// monnaiesSaisies : ce que devient une bourse (ou les pièces d'un butin) rangée « avant » quand un
// écran envoie « recue ». Une monnaie du pack prend la valeur reçue ; absente, elle garde celle d'avant
// (un écran ouvert avant un changement de pack ne la connaît pas) : seul un zéro écrit l'efface. Une autre garde
// celle d'avant ; le MJ peut l'envoyer inchangée, ou à zéro pour la retirer, rien d'autre. Un joueur,
// qui ne la voit pas, n'en envoie aucune.
func monnaiesSaisies(cles []string, recue, avant modele.Pieces, joueur bool) (modele.Pieces, error) {
	out := modele.Pieces{}
	for _, k := range cles {
		n, envoyee := recue[k]
		if !envoyee {
			n = avant[k]
		}
		out[k] = n
		if recue[k] > modele.MaxTotal && recue[k] != avant[k] {
			return nil, store.ErrValidation{Msg: "Trop de pièces."}
		}
	}
	for _, k := range recue.Hors(cles) {
		if joueur || recue[k] != avant[k] {
			return nil, store.ErrValidation{Msg: fmt.Sprintf("Monnaie inconnue : « %.40s ».", k)}
		}
	}
	for _, k := range avant.Hors(cles) {
		if n, envoyee := recue[k]; joueur || !envoyee || n != 0 {
			out[k] = avant[k]
		}
	}
	return out, nil
}

// monnaiesDesButins vérifie, contre le pack, les pièces des butins qu'une écriture de fiche apporte,
// et les met sous leur forme rangée. avant : les données de la fiche (nil : création) ; remplacer : un
// champ absent est effacé.
func (s *Serveur) monnaiesDesButins(typ string, data, avant map[string]any, remplacer bool) error {
	t, ok := modele.TypeDe(typ)
	if !ok || data == nil {
		return nil
	}
	cles := s.clesMonnaies()
	for _, ch := range t.Champs {
		if ch.Genre != modele.Butin {
			continue
		}
		v, present := data[ch.Cle]
		if !present && !remplacer {
			continue
		}
		rangees := modele.LireButin(avant[ch.Cle]).Pieces
		m, estButin := v.(map[string]any)
		if !estButin {
			// effacé, ou vidé par un écran : les monnaies qu'il ne montre pas restent
			if v != nil && v != "" {
				continue // le schéma le refuse
			}
			if len(rangees.Hors(cles)) == 0 {
				continue
			}
			m = map[string]any{}
		}
		brut, _ := m["pieces"].(map[string]any)
		recue, err := modele.PiecesSaisies(brut)
		if err != nil {
			return store.ErrValidation{Msg: ch.Nom + " : " + err.Error() + "."}
		}
		for _, k := range cles { // un butin s'envoie entier : ce qui n'y est pas vaut zéro
			recue[k] += 0
		}
		pieces, err := monnaiesSaisies(cles, recue, rangees, false)
		if err != nil {
			return err
		}
		x := map[string]any{}
		for k, n := range pieces {
			x[k] = float64(n)
		}
		m["pieces"] = x
		data[ch.Cle] = m
	}
	return nil
}

// butinsInconnus : les monnaies des butins d'une fiche que le pack ne déclare pas.
func (s *Serveur) butinsInconnus(e store.Entite) []string {
	t, _ := modele.TypeDe(e.Type)
	var montants []modele.Pieces
	for _, ch := range t.Champs {
		if v, ok := e.Data[ch.Cle]; ok && ch.Genre == modele.Butin {
			montants = append(montants, modele.LireButin(v).Pieces)
		}
	}
	if montants == nil {
		return nil
	}
	return monnaiesInconnues(s.clesMonnaies(), montants...)
}
