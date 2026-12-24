package serveur

import (
	"encoding/json"
	"fmt"
	"log"
	"reflect"
	"slices"
	"strings"

	"github.com/Tchyze/cof_dm/internal/combat"
	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/store"
)

// Effets en combat (1.7.0) : sur un PJ, sa feuille porte les effets ; le combat en garde une copie
// et n'en prend que l'écart (une valeur que le MJ a changée en combat la garde). Ce qui suit fait
// suivre la feuille aux actions du combat, sous le verrou de la salle (jamais s.salles.recaler ni
// recalerFeuille, qui le reprendraient) : l'effet posé ou arrêté sur un PJ depuis le combat, la fin
// de son tour (un round de moins), la fin du combat (effets « fin du combat » et en rounds). Chaque
// action garde ce qu'elle a changé aux effets des feuilles : « Annuler » le défait.

// ecartEffets : les effets actifs de la feuille d'un PJ avant et après une action du combat.
type ecartEffets struct {
	Avant, Apres []fiches.EffetActif
}

func (sa *salle) empiler(instantane []byte, e map[int64]ecartEffets, r map[string]int) {
	if len(e) == 0 {
		e = nil
	}
	for len(sa.ecarts) < len(sa.hist) { // historique d'avant les écarts : sans écart
		sa.ecarts = append([]map[int64]ecartEffets{nil}, sa.ecarts...)
	}
	for len(sa.reserves) < len(sa.hist) {
		sa.reserves = append([]map[string]int{nil}, sa.reserves...)
	}
	sa.hist, sa.ecarts, sa.reserves = append(sa.hist, instantane), append(sa.ecarts, e), append(sa.reserves, r)
	if len(sa.hist) > histMax {
		sa.hist, sa.ecarts, sa.reserves = sa.hist[1:], sa.ecarts[1:], sa.reserves[1:]
	}
}

func (sa *salle) depiler() ([]byte, map[int64]ecartEffets, map[string]int) {
	n := len(sa.hist) - 1
	h := sa.hist[n]
	sa.hist = sa.hist[:n]
	var e map[int64]ecartEffets
	if len(sa.ecarts) > n {
		e = sa.ecarts[n]
		sa.ecarts = sa.ecarts[:n]
	}
	var r map[string]int
	if len(sa.reserves) > n {
		r = sa.reserves[n]
		sa.reserves = sa.reserves[:n]
	}
	return h, e, r
}

// noterEcart : l'action a fait passer les effets de la feuille de pj de avant à apres (le premier
// avant de l'action reste).
func noterEcart(ecarts map[int64]ecartEffets, pj int64, avant, apres []fiches.EffetActif) {
	x, ok := ecarts[pj]
	if !ok {
		x.Avant = slices.Clone(avant)
	}
	x.Apres = slices.Clone(apres)
	ecarts[pj] = x
}

// defaire : les effets actuels l, sans ce que l'action a changé (ajoutés retirés, retirés remis,
// changés rendus comme avant), ce qui a changé depuis sur la feuille gardé. Un effet se reconnaît
// à son numéro, sa pose et son origine : la feuille réutilise les numéros libérés, et un effet
// remis dont le numéro a été repris en prend un libre.
func (x ecartEffets) defaire(l []fiches.EffetActif) []fiches.EffetActif {
	meme := func(a, b fiches.EffetActif) bool { return a.ID == b.ID && a.Le == b.Le && a.Origine == b.Origine }
	trouve := func(l []fiches.EffetActif, e fiches.EffetActif) int {
		return slices.IndexFunc(l, func(x fiches.EffetActif) bool { return meme(x, e) })
	}
	out := slices.Clone(l)
	for _, e := range x.Apres {
		if trouve(x.Avant, e) < 0 {
			if i := trouve(out, e); i >= 0 {
				out = slices.Delete(out, i, i+1)
			}
		}
	}
	for _, e := range x.Avant {
		i, j := trouve(out, e), trouve(x.Apres, e)
		switch {
		case j < 0 && i < 0:
			if slices.ContainsFunc(out, func(y fiches.EffetActif) bool { return y.ID == e.ID }) {
				for _, y := range out {
					e.ID = max(e.ID, y.ID+1)
				}
			}
			out = append(out, e)
		case j >= 0 && i >= 0 && !reflect.DeepEqual(x.Apres[j], e):
			out[i] = e
		}
	}
	slices.SortFunc(out, func(a, b fiches.EffetActif) int { return a.ID - b.ID })
	if len(out) == 0 {
		return nil
	}
	return out
}

// pjsDuCombat : les PJ de l'univers qui se battent dans st.
func pjsDuCombat(st *combat.Etat) []int64 {
	var out []int64
	for _, c := range st.Cbts {
		if c.PorteParFeuille() && !slices.Contains(out, c.Ref.ID) {
			out = append(out, c.Ref.ID)
		}
	}
	return out
}

// ficheAvecEffets : la fiche de combat du PJ e si sa feuille fe portait les effets donnés.
func (s *Serveur) ficheAvecEffets(e store.Entite, fe *fiches.Feuille, effets []fiches.EffetActif) (combat.FicheCombat, error) {
	g, err := fiches.RelireFeuille(fe.Stockage(), niveauDe(e), nil)
	if err != nil {
		return combat.FicheCombat{}, err
	}
	g.EffetsActifs = effets
	s.deriver(e, g)
	return s.ficheDePJ(e, g), nil
}

// rafraichir : les combattants du PJ e dans st prennent l'écart entre leur copie des effets et
// ceux de sa feuille fe (apres : sa fiche de combat), et la nouvelle copie.
func (s *Serveur) rafraichir(st *combat.Etat, e store.Entite, fe *fiches.Feuille, apres combat.FicheCombat, avecPv bool) bool {
	copie, ok := st.EffetsPJ(e.ID)
	if !ok {
		return false
	}
	avant, err := s.ficheAvecEffets(e, fe, copie)
	if err != nil {
		return false
	}
	return st.RafraichirPJ(e.ID, avant, apres, avecPv)
}

// ecrireEffetsCombat : la feuille fe du PJ e, dont les effets sont passés de avant à fe.EffetsActifs
// par une action du combat, recalculée (PV et PM plafonnés), écrite avec sa ligne au journal ; le
// combat st suit, et l'écart est noté pour « Annuler ».
func (s *Serveur) ecrireEffetsCombat(st *combat.Etat, e store.Entite, fe *fiches.Feuille, avant []fiches.EffetActif, action, detail, auteur string, ecarts map[int64]ecartEffets, deja map[int64]string) error {
	s.deriver(e, fe)
	if _, err := s.store.EcrireFeuilleNotee(e.ID, fe.Stockage(), 0, action, detail, auteur); err != nil {
		return err
	}
	noterEcart(ecarts, e.ID, avant, fe.EffetsActifs)
	s.rafraichir(st, e, fe, s.ficheDePJ(e, fe), true)
	delete(deja, e.ID)
	s.joueurs.fiche(e.ID)
	return nil
}

// effetSurFeuille : l'action « effet » ou « arreter_effet » du combat sur le PJ c, faite sur sa
// feuille (bonus figés comme par POST /api/feuilles/{id}/effets, rang 0 ; arme : par son nom).
func (s *Serveur) effetSurFeuille(st *combat.Etat, c *combat.Combattant, a combat.Action, auteur string, ecarts map[int64]ecartEffets, deja map[int64]string) error {
	e, err := s.store.Lire(c.Ref.ID)
	if err != nil {
		return combat.ErrAction("PJ introuvable.")
	}
	if horsJeu(e) {
		return combat.ErrAction(msgHorsJeu)
	}
	fe, _, existe, err := s.feuilleDe(e)
	if err != nil || !existe {
		return combat.ErrAction(e.Nom + " n'a pas de feuille de personnage.")
	}
	avant := slices.Clone(fe.EffetsActifs)
	if a.Type == "arreter_effet" {
		fin, ok := fe.Arreter(a.Entier())
		if !ok {
			return combat.ErrAction("Cet effet n'est plus actif.")
		}
		if err := s.ecrireEffetsCombat(st, e, fe, avant, "effet arrêté", fin.Origine+" : "+fin.TexteBonus(), auteur, ecarts, deja); err != nil {
			return err
		}
		st.Noter(fmt.Sprintf("**%s** n'est plus sous %s (arrêté par le MJ).", c.Nom, fin.Origine))
		return nil
	}
	var arme *fiches.ArmeVisee
	if a.Arme != "" {
		arme = &fiches.ArmeVisee{Nom: a.Arme}
		for _, x := range fe.Attaques {
			if x.Nom == a.Arme {
				arme.Objet = x.Objet
				break
			}
		}
	}
	actif, err := s.poserSurFeuille(e, fe, strings.TrimSpace(a.Origine), a.Effet, arme, 0, a.Cache, auteur)
	if err != nil {
		return combat.ErrAction(err.Error())
	}
	if err := s.ecrireEffetsCombat(st, e, fe, avant, "effet posé", actif.Origine+" : "+s.texteEffet(actif), auteur, ecarts, deja); err != nil {
		return err
	}
	st.Noter(fmt.Sprintf("**%s** : %s (%s).", c.Nom, actif.Origine, s.texteEffet(actif)))
	return nil
}

// feuilleChange : la feuille du PJ pj change par le combat (décompte, fin du combat) ; finir
// change ses effets et renvoie ce qui prend fin, pour le journal.
func (s *Serveur) feuilleChange(st *combat.Etat, pj int64, deja map[int64]string, quand, auteur string, ecarts map[int64]ecartEffets, finir func(*fiches.Feuille) ([]fiches.EffetActif, bool)) {
	e, err := s.store.Lire(pj)
	if err != nil {
		return
	}
	f, _, existe, err := s.feuilleDe(e)
	if err != nil || !existe {
		return
	}
	avant := slices.Clone(f.EffetsActifs)
	finis, change := finir(f)
	if !change {
		return
	}
	action, detail := "feuille de personnage", ""
	if len(finis) > 0 {
		noms := make([]string, len(finis))
		for i, x := range finis {
			noms[i] = x.Origine + " (" + x.TexteBonus() + ")"
		}
		action, detail = "effets terminés", quand+" : "+strings.Join(noms, ", ")
	}
	if err := s.ecrireEffetsCombat(st, e, f, avant, action, detail, auteur, ecarts, deja); err != nil {
		log.Printf("effets du combat sur la feuille n°%d : %v", pj, err)
	}
}

// feuillesApres : ce que la feuille des PJ suit de l'action a, déjà appliquée à st (et ses PV
// reportés). fini : le combattant dont le tour vient de s'achever (« suivant »), ou nil.
func (s *Serveur) feuillesApres(st *combat.Etat, a combat.Action, fini *combat.Combattant, deja map[int64]string, auteur string, ecarts map[int64]ecartEffets) {
	switch a.Type {
	case "suivant":
		if fini == nil || !fini.PorteParFeuille() {
			return
		}
		s.feuilleChange(st, fini.Ref.ID, deja, "fin du tour en combat", auteur, ecarts, (*fiches.Feuille).DecompterRound)
	case "terminer":
		for _, pj := range pjsDuCombat(st) {
			s.feuilleChange(st, pj, deja, "fin du combat", auteur, ecarts, func(f *fiches.Feuille) ([]fiches.EffetActif, bool) {
				finis := f.Expirer("combat", false, false)
				return finis, len(finis) > 0
			})
		}
	}
}

// feuillesAnnuler : « Annuler » a remis l'instantané st ; ce que l'action annulée avait changé aux
// effets des feuilles est défait (journal : « effets rétablis »), et les combattants des PJ en
// prennent l'écart (les PV restent ceux de l'instantané, que le report écrit ensuite).
func (s *Serveur) feuillesAnnuler(st *combat.Etat, ecarts map[int64]ecartEffets, deja map[int64]string, auteur string) {
	for pj, x := range ecarts {
		e, err := s.store.Lire(pj)
		if err != nil {
			continue
		}
		f, _, existe, err := s.feuilleDe(e)
		if err != nil || !existe {
			continue
		}
		f.EffetsActifs = x.defaire(f.EffetsActifs)
		s.deriver(e, f)
		if _, err := s.store.EcrireFeuilleNotee(pj, f.Stockage(), 0, "effets rétablis", "annulation en combat", auteur); err != nil {
			log.Printf("annulation des effets sur la feuille n°%d : %v", pj, err)
			continue
		}
		delete(deja, pj)
		s.joueurs.fiche(pj)
	}
	for _, pj := range pjsDuCombat(st) {
		e, err := s.store.Lire(pj)
		if err != nil {
			continue
		}
		if f, _, existe, err := s.feuilleDe(e); err == nil && existe {
			s.rafraichir(st, e, f, s.ficheDePJ(e, f), false)
		}
	}
}

// recalerFeuille : le MJ vient de changer la feuille du PJ pj hors du combat (effet posé, arrêté
// ou terminé, objet utilisé, repos, Nouveau jour) ; les combats en cours où il se bat en prennent
// l'écart des effets, et avecPv ses ressources. L'historique des annulations suit : écart des
// effets, ressources décalées d'autant (un « Annuler » ne défait pas ce qui s'est passé hors du
// combat). Jamais pour une écriture d'un joueur : il n'agit pas sur un combat.
func (h *salles) recalerFeuille(pj int64, avecPv bool) { h.recalerSi(pj, avecPv, nil) }

// completerFeuille : le MJ vient d'enregistrer la feuille du PJ pj ; les combats qui attendaient ce qui
// lui manquait le prennent. Jamais pour une écriture d'un joueur.
func (h *salles) completerFeuille(pj int64) {
	h.recalerSi(pj, false, func(st *combat.Etat) bool { return st.PJASaisir(pj) })
}

// recalerSi : recalerFeuille dans les combats retenus (nil : tous).
func (h *salles) recalerSi(pj int64, avecPv bool, si func(*combat.Etat) bool) {
	docs, err := h.s.store.ListerDocs(collCombats)
	if err != nil {
		return
	}
	for _, d := range docs {
		var st combat.Etat
		if json.Unmarshal(d.Data, &st) != nil || st.Termine {
			continue
		}
		if _, ok := st.EffetsPJ(pj); !ok || si != nil && !si(&st) {
			continue
		}
		sa, err := h.salle(d.ID)
		if err != nil {
			continue
		}
		sa.mu.Lock()
		h.recalerSalle(sa, d.ID, pj, avecPv)
		sa.mu.Unlock()
	}
}

// packChange : le pack de l'univers vient d'être reçu ; les combats en cours le suivent aussitôt.
func (h *salles) packChange() {
	docs, err := h.s.store.ListerDocs(collCombats)
	if err != nil {
		return
	}
	for _, d := range docs {
		var st combat.Etat
		if json.Unmarshal(d.Data, &st) != nil || st.Termine {
			continue
		}
		if sa, err := h.salle(d.ID); err == nil {
			sa.mu.Lock()
			h.suivrePack(sa, d.ID)
			sa.mu.Unlock()
		}
	}
}

// suivrePack règle le combat sur le pack de l'univers, sous le verrou de la salle. S'il a changé depuis
// (ou si le combat vient d'être rouvert), ce que les PJ n'avaient pas se prend sur leur feuille, ou se dit
// à saisir, historique des annulations compris : jamais compté 0.
func (h *salles) suivrePack(sa *salle, id int64) {
	rg := h.s.reglesCombat()
	sa.etat.Regler(rg)
	change := sa.regles != nil
	if sa.regles == rg {
		return
	}
	sa.regles = rg
	if sa.etat.Termine || !h.s.regles().Chiffree() {
		return
	}
	fiches := map[int64]combat.FicheCombat{}
	for _, pj := range pjsDuCombat(sa.etat) {
		e, err := h.s.store.Lire(pj)
		if err != nil {
			continue
		}
		if fe, _, existe, err := h.s.feuilleDe(e); err == nil && existe {
			fiches[pj] = h.s.ficheDePJ(e, fe)
		}
	}
	suivre := func(st *combat.Etat) (fait bool) {
		for pj, f := range fiches {
			fait = st.SuivrePack(pj, f, change) || fait
		}
		return fait
	}
	if !suivre(sa.etat) {
		return
	}
	for i, instantane := range sa.hist {
		if ancien := h.restaurer(instantane); suivre(ancien) {
			sa.hist[i], _ = json.Marshal(ancien)
		}
	}
	data, _ := json.Marshal(sa.etat)
	if _, err := h.s.store.MajDoc(collCombats, id, data, sa.etat.Nom, ""); err != nil {
		log.Printf("nouveau pack dans le combat %d : %v", id, err)
	}
	sa.diffuser(sa.message(id))
}

// recalerSalle : recalerFeuille pour une salle, sous son verrou (feuille lue sous le verrou).
func (h *salles) recalerSalle(sa *salle, id, pj int64, avecPv bool) {
	e, err := h.s.store.Lire(pj)
	if err != nil {
		return
	}
	fe, _, existe, err := h.s.feuilleDe(e)
	if err != nil || !existe {
		return
	}
	apres := h.s.ficheDePJ(e, fe)
	h.suivrePack(sa, id)
	avant, ok := sa.etat.RessourcesPJ(pj)
	if !ok || !h.s.rafraichir(sa.etat, e, fe, apres, avecPv) {
		return
	}
	ecarts, _ := sa.etat.RessourcesPJ(pj)
	for k := range ecarts {
		if _, ok := avant[k]; !ok { // elle vient d'être saisie : chaque instantané la prend de la feuille
			delete(ecarts, k)
			continue
		}
		ecarts[k] -= avant[k]
	}
	for i, instantane := range sa.hist {
		ancien := h.restaurer(instantane)
		h.s.rafraichir(ancien, e, fe, apres, false)
		ancien.DecalerPJ(pj, ecarts)
		sa.hist[i], _ = json.Marshal(ancien)
	}
	delete(sa.reporte, pj)
	data, _ := json.Marshal(sa.etat)
	if _, err := h.s.store.MajDoc(collCombats, id, data, sa.etat.Nom, ""); err != nil {
		log.Printf("recalage du combat %d : %v", id, err)
	}
	sa.diffuser(sa.message(id))
}

// nomEffetVu : ce que la table voit d'un effet en combat : son origine, et les rounds qui lui
// restent (« effet » s'il est caché) ; jamais ses valeurs (le bonus d'un adversaire en dirait trop).
func nomEffetVu(e combat.EffetCombat) string {
	nom := e.Origine
	if e.Cache {
		nom = fiches.NomCache
	}
	if e.Duree.Genre == "rounds" && e.Restant > 0 {
		return fmt.Sprintf("%s (%d r.)", nom, e.Restant)
	}
	return nom
}
