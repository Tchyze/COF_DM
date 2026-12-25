package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/Tchyze/cof_dm/internal/combat"
	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// Le pack système de l'univers : sans ses éléments de parcours dans le réglage « pack » ; les
// éléments un par un dans la collection « parcours » (champ « type »), pour que la synchronisation
// les fusionne un par un. Le pack assemblé est revérifié à chaque écriture.

// MetaPack : clé du réglage de l'univers qui garde le pack, sans ses éléments.
const MetaPack = "pack"

// CollParcours : la collection des éléments de parcours.
const CollParcours = "parcours"

// PackLu : le pack de l'univers, assemblé, et ce qu'en lisent la feuille, le combat et le serveur.
// Il est partagé entre les lecteurs : personne ne le modifie.
type PackLu struct {
	Pack   *pack.Pack // avec ses éléments, chacun avec son identifiant ; nil : pas de pack
	Voies  []pack.Voie
	Regles *fiches.Regles // le pack compilé, tel que la feuille le lit ; nil : pas de pack
	Combat *combat.Regles // et tel que le combat le lit ; jamais nil : sans pack, le pack minimal
	// Avertissements : les formules qui lisent une valeur que rien ne leur donne (elle vaut 0) ; l'import
	// les refuse, mais ce pack est déjà rangé et garde ses résultats.
	Avertissements []string
	// Err : le pack rangé ne se lit pas ou ne se traduit pas (jamais après une écriture vérifiée).
	// Rien n'en est alors lu, plutôt que des chiffres faux.
	Err error
}

// ErrChangementSysteme : un autre système que celui de l'univers, qui a déjà de quoi s'en servir, ou
// un pack rangé devenu illisible que l'import remplacerait.
type ErrChangementSysteme struct {
	Ancien, Nouveau string
	Illisible       bool
}

// ErrRetraitPack : le retrait d'un pack dont l'univers se sert, pas encore confirmé.
type ErrRetraitPack struct{}

func (e *ErrRetraitPack) Error() string {
	return "Des feuilles, des monstres ou un combat en cours se servent de ce système : confirmez son retrait."
}

func (e *ErrChangementSysteme) Error() string {
	if e.Illisible {
		return "Le pack système rangé dans l'univers est illisible : confirmez son remplacement (les éléments ne sont gardés que s'il est du même système)."
	}
	return fmt.Sprintf("Ce pack est celui d'un autre système (« %s ») que celui de l'univers (« %s »), qui a des feuilles, des monstres ou un combat en cours : confirmez pour en changer.", e.Nouveau, e.Ancien)
}

// Pack : le pack de l'univers, compilé une fois et gardé jusqu'à la prochaine écriture.
func (s *Store) Pack() PackLu {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.packLu != nil {
		return *s.packLu
	}
	lu := PackLu{}
	p, err := assembler(s.db)
	if err == nil && p != nil {
		lu.Pack = p
		if lu.Voies, err = p.Voies(); err == nil {
			lu.Regles, err = fiches.NouvellesRegles(p)
		}
		if err == nil {
			lu.Combat, err = combat.NouvellesRegles(p)
		}
		if err == nil {
			lu.Avertissements, err = avertissements(p)
		}
	}
	if err != nil {
		lu.Voies, lu.Regles, lu.Combat, lu.Err = nil, nil, nil, err
	}
	if lu.Voies == nil {
		lu.Voies = []pack.Voie{}
	}
	if lu.Combat == nil {
		lu.Combat, _ = combat.NouvellesRegles(nil)
	}
	s.packLu = &lu
	return lu
}

func avertissements(p *pack.Pack) (l []string, err error) {
	prog, err := p.SansElements().Compiler()
	if err != nil {
		return nil, err
	}
	for _, e := range p.JamaisFournies(prog) {
		l = append(l, e.Error())
	}
	return l, nil
}

// oublierPack : après toute écriture qui a pu toucher au pack (s.mu tenu).
func (s *Store) oublierPack() { s.packLu = nil }

func lirePackMeta(q execer) (*pack.Pack, error) {
	var v string
	err := q.QueryRow(`SELECT valeur FROM meta WHERE cle=?`, MetaPack).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && v == "") {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return pack.LireRange([]byte(v))
}

// departager renomme (« Voie du gué (2) ») un élément nettoyé qui porterait le nom d'un autre : deux
// éléments de même nom rendraient toute la bibliothèque illisible.
func departager(l []pack.Element, nettoyes map[int]bool) {
	if len(nettoyes) == 0 {
		return
	}
	vus := map[string]bool{}
	for i := range l {
		if !nettoyes[i] {
			vus[l[i].Ident()] = true
		}
	}
	for i := range l {
		if !nettoyes[i] {
			continue
		}
		nom := l[i].Nom
		for n := 2; l[i].Ref == "" && vus[l[i].Ident()]; n++ {
			l[i].Nom = fmt.Sprintf("%s (%d)", nom, n)
		}
		vus[l[i].Ident()] = true
	}
}

// lireElements : les éléments rangés, par nom, avec leur identifiant.
func lireElements(q execer) ([]pack.Element, error) {
	rows, err := q.Query(`SELECT id, data FROM documents WHERE coll=? ORDER BY id`, CollParcours)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []pack.Element{}
	nettoyes := map[int]bool{} // ceux dont des caractères invisibles ont été retirés
	octets := 0
	for rows.Next() {
		var id int64
		var data string
		if err := rows.Scan(&id, &data); err != nil {
			return nil, err
		}
		if octets += len(data); len(out) >= pack.ElementsMax || octets > 2*pack.TailleMax {
			return nil, invalide("Bibliothèque trop grosse : %d éléments et %d Mo au plus.", pack.ElementsMax, pack.TailleMax>>20)
		}
		// relu avec les mêmes bornes qu'à la réception : un univers ouvert peut venir d'ailleurs
		if e, err := pack.LireElementRange([]byte(data)); err == nil {
			e.ID = id
			if _, err := pack.LireElement([]byte(data)); err != nil {
				nettoyes[len(out)] = true
			}
			out = append(out, *e)
		}
	}
	departager(out, nettoyes)
	sort.SliceStable(out, func(i, j int) bool { return pack.Cle(out[i].Nom) < pack.Cle(out[j].Nom) })
	return out, rows.Err()
}

func assembler(q execer) (*pack.Pack, error) {
	p, err := lirePackMeta(q)
	if err != nil || p == nil {
		return nil, err
	}
	elements, err := lireElements(q)
	if err != nil {
		return nil, err
	}
	return p.AvecElements(elements), nil
}

// verifierAssemble : le pack entier se compile, tient dans un fichier, et ses voies se lisent.
func verifierAssemble(p *pack.Pack) error {
	_, err := p.Compiler()
	if err == nil {
		_, err = p.Exporter()
	}
	if err == nil {
		_, err = p.Voies()
	}
	if err != nil {
		return invalide("%s", majusculeInitiale(err.Error()))
	}
	return nil
}

// VerifierPack : ce qu'ImporterPack exigerait de ce pack dans un univers neuf, sans rien écrire.
func VerifierPack(p *pack.Pack) error { return verifierAssemble(p) }

// ecrireMetaPack range le pack sans ses éléments.
func ecrireMetaPack(q execer, p *pack.Pack) error {
	b, err := json.Marshal(p.SansElements())
	if err != nil {
		return err
	}
	_, err = q.Exec(`INSERT OR REPLACE INTO meta (cle, valeur) VALUES (?, ?)`, MetaPack, string(b))
	return err
}

// cleRangee : la clé du système d'un pack rangé qu'on ne sait plus lire (vide : illisible aussi).
func cleRangee(q execer) (string, error) {
	var texte string
	if err := q.QueryRow(`SELECT valeur FROM meta WHERE cle=?`, MetaPack).Scan(&texte); err != nil {
		return "", err
	}
	var x struct {
		Cle string `json:"cle"`
	}
	_ = json.Unmarshal([]byte(texte), &x)
	return x.Cle, nil
}

// systemeUtilise : l'univers a des feuilles, des monstres ou un combat en cours.
func systemeUtilise(q execer) (bool, error) {
	var n int
	if err := q.QueryRow(`SELECT EXISTS(SELECT 1 FROM feuilles) OR EXISTS(SELECT 1 FROM documents WHERE coll='monstres')`).Scan(&n); err != nil || n != 0 {
		return n != 0, err
	}
	rows, err := q.Query(`SELECT data FROM documents WHERE coll='combats'`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return false, err
		}
		if !combatTermine(data) {
			return true, nil
		}
	}
	return false, rows.Err()
}

// ImporterPack réimporte un pack déjà lu (pack.Lire) : les règles deviennent les siennes, ses
// éléments remplacent ceux de même identité et les autres sont gardés. D'un autre système (autre
// « cle »), tout est remplacé, éléments compris : sans confirmer, c'est refusé
// (ErrChangementSysteme) dès que l'univers a de quoi s'en servir. auteur vide : rien au journal.
func (s *Store) ImporterPack(n *pack.Pack, confirmer bool, auteur string) (pack.Bilan, error) {
	bilan, _, err := s.ImporterEnsemble(n, nil, confirmer, auteur)
	return bilan, err
}

// BilanCreatures : ce qu'un import a fait de ses créatures. Presentes : celles, sans référence, dont le nom
// était déjà pris ; elles ne sont pas ajoutées une seconde fois.
type BilanCreatures struct {
	Creees     int `json:"crees"`
	MisesAJour int `json:"mis_a_jour"`
	Presentes  int `json:"deja_presents"`
}

// ImporterEnsemble : ImporterPack, avec des créatures déjà vérifiées contre ce pack. Tout entre, ou rien.
func (s *Store) ImporterEnsemble(n *pack.Pack, creatures []*fiches.Monstre, confirmer bool, auteur string) (pack.Bilan, BilanCreatures, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.oublierPack()
	tx, err := s.db.Begin()
	if err != nil {
		return pack.Bilan{}, BilanCreatures{}, err
	}
	defer func() { _ = tx.Rollback() }()
	bilan, err := importerPack(tx, n, confirmer, auteur)
	if err != nil {
		return bilan, BilanCreatures{}, err
	}
	recues, err := rangerCreatures(tx, creatures)
	if err != nil {
		return bilan, recues, err
	}
	if len(creatures) > 0 && auteur != "" {
		noter(tx, "bestiaire", 0, "", fmt.Sprintf("créatures du pack : %d ajoutées, %d mises à jour, %d déjà là", recues.Creees, recues.MisesAJour, recues.Presentes), auteur)
	}
	return bilan, recues, tx.Commit()
}

// rangerCreatures ajoute ces créatures au bestiaire ; celles dont la référence (« ref ») y est déjà sont
// mises à jour, la case « disparaît en tombant » du MJ gardée.
func rangerCreatures(tx execer, creatures []*fiches.Monstre) (b BilanCreatures, err error) {
	if len(creatures) == 0 {
		return b, nil
	}
	type rangee struct {
		id    int64
		sbire bool
	}
	parRef, parNom := map[string]rangee{}, map[string]bool{}
	rows, err := tx.Query(`SELECT id, data FROM documents WHERE coll='monstres' ORDER BY id`)
	if err != nil {
		return b, err
	}
	for rows.Next() {
		var id int64
		var data string
		if err := rows.Scan(&id, &data); err != nil {
			rows.Close()
			return b, err
		}
		var m fiches.Monstre
		if json.Unmarshal([]byte(data), &m) == nil {
			if m.Ref != "" {
				parRef[m.Ref] = rangee{id, m.Sbire}
			} else {
				parNom[Plier(m.Nom)] = true
			}
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return b, err
	}
	now := maintenant()
	for _, m := range creatures {
		x := *m
		ancienne, vue := parRef[x.Ref]
		if vue = vue && x.Ref != ""; vue && ancienne.sbire {
			x.Sbire = true
		}
		data, err := json.Marshal(x)
		if err != nil {
			return b, err
		}
		switch {
		case vue:
			if _, err := tx.Exec(`UPDATE documents SET data=?, modifie=? WHERE id=?`, string(data), now, ancienne.id); err != nil {
				return b, err
			}
			b.MisesAJour++
			continue
		case x.Ref == "" && parNom[Plier(x.Nom)]:
			b.Presentes++
			continue
		}
		id, err := prochainID(tx, "documents")
		if err != nil {
			return b, err
		}
		if _, err := tx.Exec(`INSERT INTO documents (id, coll, data, cree, modifie) VALUES (?,'monstres',?,?,?)`, id, string(data), now, now); err != nil {
			return b, err
		}
		b.Creees++
	}
	return b, nil
}

// importerPack : ImporterPack, dans une transaction déjà ouverte.
func importerPack(tx *sql.Tx, n *pack.Pack, confirmer bool, auteur string) (pack.Bilan, error) {
	var bilan pack.Bilan
	// un pack rangé illisible ne doit pas empêcher d'en importer un sain
	actuel, err := lirePackMeta(tx)
	var illisible *pack.Erreur
	if err != nil && !errors.As(err, &illisible) {
		return bilan, err
	}
	base := pack.Vide()
	switch {
	case illisible != nil && err != nil:
		var elements int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM documents WHERE coll=?`, CollParcours).Scan(&elements); err != nil {
			return bilan, err
		}
		utilise, err := systemeUtilise(tx)
		if err != nil {
			return bilan, err
		}
		cle, err := cleRangee(tx)
		if err != nil {
			return bilan, err
		}
		if cle != n.Cle {
			if err := verifierAssemble(n); err != nil {
				return bilan, err
			}
		}
		if (utilise || elements > 0) && !confirmer {
			return bilan, &ErrChangementSysteme{Nouveau: n.Cle, Illisible: true}
		}
		if cle == n.Cle {
			l, err := lireElements(tx)
			if err != nil {
				return bilan, err
			}
			base = base.AvecElements(l)
		}
	case actuel != nil && actuel.Cle != n.Cle:
		if err := verifierAssemble(n); err != nil { // refusé avant de demander quoi que ce soit
			return bilan, err
		}
		utilise, err := systemeUtilise(tx)
		if err != nil {
			return bilan, err
		}
		if utilise && !confirmer {
			return bilan, &ErrChangementSysteme{Ancien: actuel.Cle, Nouveau: n.Cle}
		}
	case actuel != nil:
		elements, err := lireElements(tx)
		if err != nil {
			return bilan, err
		}
		base = actuel.AvecElements(elements)
	}
	recu := slices.Clone(n.Elements())
	for i := range recu {
		recu[i].ID = 0
	}
	if bilan, err = base.Fusionner(n.AvecElements(recu)); err != nil {
		return bilan, invalide("%s", majusculeInitiale(err.Error()))
	}
	if err := verifierAssemble(base); err != nil {
		return pack.Bilan{}, err
	}
	anciens := map[int64]string{}
	rows, err := tx.Query(`SELECT id, data FROM documents WHERE coll=?`, CollParcours)
	if err != nil {
		return bilan, err
	}
	for rows.Next() {
		var id int64
		var data string
		if err := rows.Scan(&id, &data); err != nil {
			rows.Close()
			return bilan, err
		}
		anciens[id] = data
	}
	rows.Close()
	now := maintenant()
	for _, e := range base.Elements() {
		id := e.ID
		e.ID = 0
		b, err := json.Marshal(e)
		if err != nil {
			return bilan, err
		}
		if avant, ok := anciens[id]; ok {
			delete(anciens, id)
			if avant != string(b) {
				if _, err := tx.Exec(`UPDATE documents SET data=?, modifie=? WHERE id=?`, string(b), now, id); err != nil {
					return bilan, err
				}
			}
			continue
		}
		if id, err = prochainID(tx, "documents"); err != nil {
			return bilan, err
		}
		if _, err := tx.Exec(`INSERT INTO documents (id, coll, data, cree, modifie) VALUES (?,?,?,?,?)`, id, CollParcours, string(b), now, now); err != nil {
			return bilan, err
		}
	}
	for id := range anciens {
		if _, err := tx.Exec(`DELETE FROM documents WHERE id=?`, id); err != nil {
			return bilan, err
		}
	}
	if err := ecrireMetaPack(tx, base); err != nil {
		return bilan, err
	}
	if auteur != "" {
		noter(tx, "règles", 0, "", fmt.Sprintf("pack « %s » importé : %d éléments nouveaux, %d mis à jour", base.Titre, bilan.Nouveaux, bilan.MisAJour), auteur)
	}
	if bilan.Problemes == nil {
		bilan.Problemes = []string{}
	}
	return bilan, nil
}

// ViderPack retire le pack et ses éléments (les fiches et les feuilles gardent leurs valeurs).
func (s *Store) ViderPack(confirmer bool, auteur string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.oublierPack()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if !confirmer {
		var la int
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM meta WHERE cle=?) OR EXISTS(SELECT 1 FROM documents WHERE coll=?)`, MetaPack, CollParcours).Scan(&la); err != nil {
			return err
		}
		utilise, err := systemeUtilise(tx)
		if err != nil {
			return err
		}
		if la != 0 && utilise {
			return &ErrRetraitPack{}
		}
	}
	if _, err := tx.Exec(`DELETE FROM documents WHERE coll=?`, CollParcours); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM meta WHERE cle=?`, MetaPack); err != nil {
		return err
	}
	noter(tx, "règles", 0, "", "pack système retiré", auteur)
	return tx.Commit()
}

// majusculeInitiale : un message d'erreur qui commence par une majuscule et finit par un point.
func majusculeInitiale(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	return strings.TrimSuffix(strings.ToUpper(string(r[0]))+string(r[1:]), ".") + "."
}

// verifierUnique refuse un élément qui a la même identité (référence, ou nom sans référence)
// qu'un autre de son type.
func verifierUnique(elements []pack.Element, x pack.Element) error {
	for _, y := range elements {
		if y.ID != x.ID && y.Type == x.Type && (y.Ident() == x.Ident() || (x.Ref != "" && y.Ref == x.Ref)) {
			return invalide("« %s » existe déjà dans la bibliothèque.", y.Nom)
		}
	}
	return nil
}

// preparerElement valide un élément reçu contre le pack de l'univers et le renvoie tel qu'il se
// range.
func preparerElement(p *pack.Pack, data []byte) (pack.Element, []byte, error) {
	var e pack.Element
	if p == nil {
		return e, nil, invalide("Aucun pack système : importez-en un avant d'ajouter des éléments.")
	}
	norm, err := p.NormaliserElement(data)
	if err != nil {
		return e, nil, invalide("%s", majusculeInitiale(err.Error()))
	}
	return e, norm, json.Unmarshal(norm, &e)
}

// CreerElement ajoute un élément de parcours.
func (s *Store) CreerElement(data []byte, auteur string) (int64, []byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.oublierPack()
	tx, err := s.db.Begin()
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = tx.Rollback() }()
	p, err := lirePackMeta(tx)
	if err != nil {
		return 0, nil, err
	}
	e, norm, err := preparerElement(p, data)
	if err != nil {
		return 0, nil, err
	}
	elements, err := lireElements(tx)
	if err != nil {
		return 0, nil, err
	}
	if err := verifierUnique(elements, e); err != nil {
		return 0, nil, err
	}
	id, err := prochainID(tx, "documents")
	if err != nil {
		return 0, nil, err
	}
	e.ID = id
	if err := verifierAssemble(p.AvecElements(append(elements, e))); err != nil {
		return 0, nil, err
	}
	t := maintenant()
	if _, err := tx.Exec(`INSERT INTO documents (id, coll, data, cree, modifie) VALUES (?,?,?,?,?)`, id, CollParcours, string(norm), t, t); err != nil {
		return 0, nil, err
	}
	noter(tx, e.Type+" : création", 0, e.Nom, "", auteur)
	return id, norm, tx.Commit()
}

// ModifierElement remplace un élément, sans en changer le type. Renommé, il l'est aussi dans les
// liens des autres éléments et, pour une voie, sur les feuilles qui la désignaient par son nom.
func (s *Store) ModifierElement(id int64, data []byte, auteur string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.oublierPack()
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	doc, err := lireDoc(tx, CollParcours, id)
	if err != nil {
		return nil, err
	}
	p, err := lirePackMeta(tx)
	if err != nil {
		return nil, err
	}
	e, norm, err := preparerElement(p, data)
	if err != nil {
		return nil, err
	}
	var avant pack.Element
	if err := json.Unmarshal(doc.Data, &avant); err != nil {
		return nil, err
	}
	if e.Type != avant.Type {
		return nil, invalide("Le type d'un élément ne change pas.")
	}
	elements, err := lireElements(tx)
	if err != nil {
		return nil, err
	}
	e.ID = id
	if err := verifierUnique(elements, e); err != nil {
		return nil, err
	}
	renomme := pack.Cle(avant.Nom) != pack.Cle(e.Nom)
	// les liens et les feuilles suivent aussi un changement de référence
	deplace := avant.Ref != "" && avant.Ref != e.Ref
	touches := map[int64]bool{}
	for i := range elements {
		if elements[i].ID == id {
			elements[i] = e
			continue
		}
		if !renomme && !deplace {
			continue
		}
		for j, l := range elements[i].Liens {
			typ, cible, _ := strings.Cut(l, ":")
			suite := ""
			switch {
			case typ != avant.Type:
				continue
			case avant.Ref != "" && cible == avant.Ref:
				if suite = e.Ref; suite == "" {
					suite = e.Nom
				}
			case renomme && pack.Cle(cible) == pack.Cle(avant.Nom):
				suite = e.Nom
			}
			if suite != "" && suite != cible {
				elements[i].Liens[j] = typ + ":" + suite
				touches[elements[i].ID] = true
			}
		}
	}
	for i := range elements { // le lien d'un élément vers lui-même suit aussi
		if elements[i].ID != id && !touches[elements[i].ID] {
			continue
		}
		x := elements[i]
		x.ID = 0
		b, err := json.Marshal(x)
		if err != nil {
			return nil, err
		}
		if elements[i].ID == id {
			b = norm
		}
		if _, err := tx.Exec(`UPDATE documents SET data=?, modifie=? WHERE id=?`, string(b), maintenant(), elements[i].ID); err != nil {
			return nil, err
		}
	}
	if err := verifierAssemble(p.AvecElements(elements)); err != nil {
		return nil, err
	}
	detail := ""
	if (renomme || deplace) && estVoie(p, e.Type) {
		n, err := renommerVoie(tx, identite{avant.Ref, avant.Nom}, identite{e.Ref, e.Nom})
		if err != nil {
			return nil, err
		}
		detail = fmt.Sprintf("renommée « %s » → « %s » (%d feuilles)", avant.Nom, e.Nom, n)
		if !renomme {
			detail = fmt.Sprintf("référence changée (%d feuilles)", n)
		}
	}
	noter(tx, e.Type+" : modification", 0, e.Nom, detail, auteur)
	return norm, tx.Commit()
}

// estVoie : un type qui ne remplit aucun champ de la fiche se prend rang par rang sur la feuille.
func estVoie(p *pack.Pack, typ string) bool {
	if p.Parcours == nil {
		return false
	}
	return slices.ContainsFunc(p.Parcours.Types, func(t pack.TypeParcours) bool { return t.Cle == typ && t.ChampPJ == "" })
}

// SupprimerElement retire un élément. Les feuilles gardent leur copie des noms : la voie y devient
// une voie libre.
func (s *Store) SupprimerElement(id int64, auteur string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.oublierPack()
	d, err := lireDoc(s.db, CollParcours, id)
	if err != nil {
		return err
	}
	if _, err := s.db.Exec(`DELETE FROM documents WHERE id=? AND coll=?`, id, CollParcours); err != nil {
		return err
	}
	var e pack.Element
	_ = json.Unmarshal(d.Data, &e)
	noter(s.db, e.Type+" : suppression", 0, e.Nom, "", auteur)
	return nil
}

// identite : la référence et le nom d'un élément rangé.
type identite struct{ Ref, Nom string }

// designe : la voie d'une feuille (nom, ref) désigne-t-elle la voie x de la bibliothèque ?
func designe(nom, ref string, x identite) bool {
	if ref != "" && x.Ref != "" {
		return ref == x.Ref
	}
	return pack.Cle(nom) == pack.Cle(x.Nom)
}

// renommerVoie suit le renommage d'une voie sur les feuilles.
func renommerVoie(tx execer, avant, apres identite) (int, error) {
	rows, err := tx.Query(`SELECT entite, data FROM feuilles`)
	if err != nil {
		return 0, err
	}
	maj := map[int64]string{}
	for rows.Next() {
		var id int64
		var data string
		if err := rows.Scan(&id, &data); err != nil {
			rows.Close()
			return 0, err
		}
		var f map[string]any
		if json.Unmarshal([]byte(data), &f) != nil {
			continue
		}
		voies, _ := f["voies"].([]any)
		change := false
		for _, x := range voies {
			v, _ := x.(map[string]any)
			nom, _ := v["nom"].(string)
			ref, _ := v["ref"].(string)
			if v != nil && designe(nom, ref, avant) {
				v["nom"], change = apres.Nom, true
				if ref != "" && apres.Ref == "" {
					delete(v, "ref")
				} else if ref != "" {
					v["ref"] = apres.Ref
				}
			}
		}
		if change {
			b, _ := json.Marshal(f)
			maj[id] = string(b)
		}
	}
	rows.Close()
	for id, data := range maj {
		if _, err := tx.Exec(`UPDATE feuilles SET data=?, modifie=? WHERE entite=?`, data, maintenant(), id); err != nil {
			return 0, err
		}
	}
	return len(maj), nil
}

// Utilisation : un PJ dont la feuille a une voie de la bibliothèque, à tel rang, avec ses
// « divers » (bonus saisis à la main).
type Utilisation struct {
	ID     int64          `json:"id"`
	Nom    string         `json:"nom"`
	Rang   int            `json:"rang"`
	Divers map[string]int `json:"divers"`
}

// UtilisationsVoie : les PJ dont la feuille a la voie id.
func (s *Store) UtilisationsVoie(id int64) ([]Utilisation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, err := lireDoc(s.db, CollParcours, id)
	if err != nil {
		return nil, err
	}
	var x identite
	_ = json.Unmarshal(d.Data, &x)
	rows, err := s.db.Query(`SELECT f.entite, e.nom, f.data FROM feuilles f JOIN entites e ON e.id = f.entite ORDER BY e.nom`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Utilisation{}
	for rows.Next() {
		var u Utilisation
		var data string
		if err := rows.Scan(&u.ID, &u.Nom, &data); err != nil {
			return nil, err
		}
		var f struct {
			Voies []struct {
				Nom, Ref string
				Rang     int
			} `json:"voies"`
			Divers map[string]int `json:"divers"`
		}
		if json.Unmarshal([]byte(data), &f) != nil {
			continue
		}
		for _, v := range f.Voies {
			if designe(v.Nom, v.Ref, x) {
				u.Rang, u.Divers = v.Rang, f.Divers
				out = append(out, u)
				break
			}
		}
	}
	return out, rows.Err()
}
