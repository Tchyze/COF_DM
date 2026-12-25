package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// L'import des fichiers d'un jeu : tout entre, ou rien. Il ajoute et met à jour, sans jamais rien retirer
// (sauf un changement de système confirmé), et ne remplace ce que le MJ a modifié qu'à sa demande.

// Import : ce qui est reçu, déjà vérifié, et ce que le MJ en a décidé.
type Import struct {
	Pack      *pack.Pack // nil : des monstres seuls
	Creatures []*fiches.Monstre
	// SansRegles, Suite : voir pack.Fusion.
	SansRegles, Suite bool
	// Entier : ces monstres sont un bestiaire ; ceux de l'univers qu'il n'a pas s'annoncent.
	Entier bool
	// Remplacer dit d'un élément (CollParcours) ou d'un monstre modifié par le MJ s'il prend la version du
	// fichier (nil : jamais).
	Remplacer func(coll string, id int64) bool
	Confirmer bool
	// Essai : tout se fait, puis s'annule ; rien n'est écrit, et ce qui demanderait confirmation est dit.
	Essai  bool
	Auteur string // vide : rien au journal
	// Controler dit ce que de nouvelles règles casseraient (nil : rien n'est contrôlé).
	Controler func(EtatImport) []string
}

// EtatImport : l'univers tel que l'import le laisserait, pour y chercher ce qui ne tiendrait plus.
type EtatImport struct {
	Avant, Apres *pack.Pack
	Monstres     []Document
	Feuilles     []FeuilleRangee
	// Recus : les monstres que l'import vient de ranger, tels que ses fichiers les donnent.
	Recus map[int64]bool
}

// FeuilleRangee : la feuille d'un PJ, telle qu'elle est rangée.
type FeuilleRangee struct {
	ID   int64
	Nom  string
	Data []byte
}

// BilanImport : ce qu'un import a fait, ou ferait.
type BilanImport struct {
	Elements pack.Bilan
	Monstres BilanCreatures
	Casse    []string
	// AConfirmer : à l'essai, ce que l'import réel demanderait de confirmer.
	AConfirmer []string
	Pack       PackLu
	// Bestiaire : les monstres tels que l'import les laisse, si le pack a des exemples à rejouer.
	Bestiaire []Document
}

// BilanCreatures : ce qu'un import a fait de ses créatures (voir pack.Bilan).
type BilanCreatures struct {
	Creees     int           `json:"crees"`
	MisesAJour int           `json:"mis_a_jour"`
	Identiques int           `json:"identiques"`
	Gardes     []pack.Touche `json:"gardes"`
	Remplaces  int           `json:"remplaces"`
	Absents    []pack.Touche `json:"absents"`
	recus      map[int64]bool
}

// ErrCasse : de nouvelles règles n'ont plus ce dont l'univers se sert ; pas encore confirmé.
type ErrCasse struct{ Casse []string }

func (e *ErrCasse) Error() string {
	return "Ces règles n'ont plus ce dont des fiches se servent. Rien n'est effacé, mais ces valeurs resteront sans effet : confirmez pour importer quand même."
}

// ImporterPack réimporte un pack déjà lu (pack.Lire) : les règles deviennent les siennes, ses éléments
// remplacent ceux de même identité que le MJ n'a pas modifiés, et les autres sont gardés. D'un autre
// système (autre « cle »), tout est remplacé, éléments compris : sans confirmer, c'est refusé
// (ErrChangementSysteme) dès que l'univers a de quoi s'en servir. auteur vide : rien au journal.
func (s *Store) ImporterPack(n *pack.Pack, confirmer bool, auteur string) (pack.Bilan, error) {
	b, err := s.Importer(Import{Pack: n, Confirmer: confirmer, Auteur: auteur})
	return b.Elements, err
}

// Importer range les fichiers d'un jeu. Tout entre, ou rien.
func (s *Store) Importer(im Import) (BilanImport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.oublierPack()
	b := BilanImport{Casse: []string{}, AConfirmer: []string{}}
	tx, err := s.db.Begin()
	if err != nil {
		return b, err
	}
	defer func() { _ = tx.Rollback() }()
	demander := func(err error) error {
		switch {
		case im.Confirmer:
			return nil
		case im.Essai:
			b.AConfirmer = append(b.AConfirmer, err.Error())
			return nil
		}
		return err
	}
	var avant *pack.Pack
	if im.Pack != nil {
		if avant, err = lirePackMeta(tx); err != nil {
			avant = nil // illisible : importerPack en décide
		}
		if b.Elements, err = importerPack(tx, im, demander); err != nil {
			return b, err
		}
	}
	if b.Monstres, err = rangerCreatures(tx, im); err != nil {
		return b, err
	}
	if len(im.Creatures) > 0 && im.Auteur != "" {
		m := b.Monstres
		noter(tx, "bestiaire", 0, "", fmt.Sprintf("import de monstres : %d ajoutés, %d mis à jour, %d gardés tels que le MJ les a modifiés", m.Creees, m.MisesAJour, len(m.Gardes)), im.Auteur)
	}
	apres, err := assembler(tx)
	if err != nil {
		return b, err
	}
	b.Pack = preparerPack(apres, nil)
	if apres != nil && apres.NombreExemples() > 0 {
		if b.Bestiaire, err = lireDocs(tx, "monstres"); err != nil {
			return b, err
		}
	}
	if im.Controler != nil && !im.SansRegles && avant != nil && apres != nil && avant.Cle == apres.Cle {
		etat := EtatImport{Avant: avant, Apres: apres, Recus: b.Monstres.recus}
		if etat.Monstres, err = lireDocs(tx, "monstres"); err != nil {
			return b, err
		}
		if etat.Feuilles, err = lireFeuilles(tx); err != nil {
			return b, err
		}
		if b.Casse = im.Controler(etat); len(b.Casse) > 0 {
			if err := demander(&ErrCasse{b.Casse}); err != nil {
				return b, err
			}
		} else {
			b.Casse = []string{}
		}
	}
	if im.Essai {
		return b, nil
	}
	return b, tx.Commit()
}

func lireDocs(q execer, coll string) ([]Document, error) {
	rows, err := q.Query(`SELECT id, coll, data, cree, modifie FROM documents WHERE coll=? ORDER BY id`, coll)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Document
	for rows.Next() {
		var d Document
		if err := rows.Scan(&d.ID, &d.Coll, &d.Data, &d.Cree, &d.Modifie); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func lireFeuilles(q execer) ([]FeuilleRangee, error) {
	rows, err := q.Query(`SELECT f.entite, e.nom, f.data FROM feuilles f JOIN entites e ON e.id = f.entite ORDER BY e.nom`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FeuilleRangee
	for rows.Next() {
		var f FeuilleRangee
		if err := rows.Scan(&f.ID, &f.Nom, &f.Data); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// rangerCreatures ajoute ces créatures au bestiaire. Celles qui y sont déjà (même référence, sinon même
// nom, ou ce qu'un import précédent avait apporté sous ce nom) sont mises à jour, la case « disparaît en
// tombant » du MJ gardée ; celles que le MJ a modifiées ne le sont qu'à sa demande.
func rangerCreatures(tx execer, im Import) (b BilanCreatures, err error) {
	b.Gardes, b.Absents, b.recus = []pack.Touche{}, []pack.Touche{}, map[int64]bool{}
	if len(im.Creatures) == 0 && !im.Entier {
		return b, nil
	}
	docs, err := lireDocs(tx, "monstres")
	if err != nil {
		return b, err
	}
	type rangee struct {
		id   int64
		m    fiches.Monstre
		pris bool
	}
	var rangees []*rangee
	parMarque, parIdent := map[string]*rangee{}, map[string][]*rangee{}
	for _, d := range docs {
		x := &rangee{id: d.ID}
		if json.Unmarshal(d.Data, &x.m) != nil {
			continue
		}
		rangees = append(rangees, x)
		if _, ident := pack.LireMarque(x.m.Recu); ident != "" && parMarque[ident] == nil {
			parMarque[ident] = x
		}
		parIdent[x.m.Ident()] = append(parIdent[x.m.Ident()], x)
	}
	// d'abord ce que chaque marque désigne, puis les noms : deux créatures du même nom restent deux
	idents, fois := make([]string, len(im.Creatures)), map[string]int{}
	trouvees := make([]*rangee, len(im.Creatures))
	for i, m := range im.Creatures {
		k := m.Ident()
		if fois[k]++; fois[k] > 1 {
			k = fmt.Sprintf("%s#%d", k, fois[k])
		}
		idents[i] = k
		if x := parMarque[k]; x != nil && !x.pris {
			trouvees[i], x.pris = x, true
		}
	}
	now := maintenant()
	for i, m := range im.Creatures {
		x := *m
		empreinte := x.Empreinte()
		x.Recu = pack.Marque(empreinte, idents[i])
		la := trouvees[i]
		if la == nil {
			if j := slices.IndexFunc(parIdent[m.Ident()], func(y *rangee) bool { return !y.pris }); j >= 0 {
				la = parIdent[m.Ident()][j]
				la.pris = true
			}
		}
		if la != nil {
			x.Sbire = x.Sbire || la.m.Sbire
			rangee := la.m.Empreinte()
			recue, _ := pack.LireMarque(la.m.Recu)
			modifie := recue != rangee && !la.m.Verrouillee()
			switch {
			case rangee == empreinte:
				b.Identiques++
				b.recus[la.id] = true
				// la version du MJ, exportée puis reprise, reste la sienne : l'ancienne marque le dit encore
				if la.m.Recu != "" || la.m.Source == pack.Maison {
					continue
				}
			case modifie && (im.Remplacer == nil || !im.Remplacer("monstres", la.id)):
				b.Gardes = append(b.Gardes, pack.Touche{ID: la.id, Nom: la.m.Nom, Incertain: la.m.Recu == ""})
				continue
			default:
				b.MisesAJour++
				b.recus[la.id] = true
				if modifie {
					b.Remplaces++
				}
			}
		}
		data, err := json.Marshal(x)
		if err != nil {
			return b, err
		}
		if la != nil {
			if _, err := tx.Exec(`UPDATE documents SET data=?, modifie=? WHERE id=?`, string(data), now, la.id); err != nil {
				return b, err
			}
			continue
		}
		id, err := prochainID(tx, "documents")
		if err != nil {
			return b, err
		}
		if _, err := tx.Exec(`INSERT INTO documents (id, coll, data, cree, modifie) VALUES (?,'monstres',?,?,?)`, id, string(data), now, now); err != nil {
			return b, err
		}
		b.recus[id] = true
		b.Creees++
	}
	if im.Entier {
		for _, x := range rangees {
			if !x.pris {
				b.Absents = append(b.Absents, pack.Touche{ID: x.id, Nom: x.m.Nom, Incertain: x.m.Recu == ""})
			}
		}
	}
	return b, nil
}

// importerPack range le pack d'un import dans une transaction déjà ouverte.
func importerPack(tx *sql.Tx, im Import, demander func(error) error) (pack.Bilan, error) {
	n := im.Pack
	var bilan pack.Bilan
	// un pack rangé illisible ne doit pas empêcher d'en importer un sain
	actuel, err := lirePackMeta(tx)
	var illisible *pack.Erreur
	if err != nil && !errors.As(err, &illisible) {
		return bilan, err
	}
	base := pack.Vide()
	switch {
	case im.SansRegles && (actuel == nil || actuel.Cle != n.Cle):
		return bilan, invalide("Les règles de ce jeu ne sont plus installées dans l'univers : importez-les avec ce fichier.")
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
		if utilise || elements > 0 {
			if err := demander(&ErrChangementSysteme{Nouveau: n.Cle, Illisible: true}); err != nil {
				return bilan, err
			}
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
		if utilise {
			if err := demander(&ErrChangementSysteme{Ancien: actuel.Cle, Nouveau: n.Cle}); err != nil {
				return bilan, err
			}
		}
	case actuel != nil:
		elements, err := lireElements(tx)
		if err != nil {
			return bilan, err
		}
		base = actuel.AvecElements(elements)
	}
	fusion := pack.Fusion{SansRegles: im.SansRegles, Suite: im.Suite}
	if im.Remplacer != nil {
		fusion.Remplacer = func(e *pack.Element) bool { return im.Remplacer(CollParcours, e.ID) }
	}
	if bilan, err = base.FusionnerAvec(n, fusion); err != nil {
		var refus *pack.ErreurElements
		if errors.As(err, &refus) {
			return bilan, &ErrElementsRefuses{refus.Elements}
		}
		return bilan, invalide("%s", majusculeInitiale(err.Error()))
	}
	if err := verifierAssemble(base); err != nil {
		return pack.Bilan{}, err
	}
	docs, err := lireDocs(tx, CollParcours)
	if err != nil {
		return bilan, err
	}
	anciens := map[int64]string{}
	for _, d := range docs {
		anciens[d.ID] = string(d.Data)
	}
	now := maintenant()
	for _, e := range base.Elements() {
		id := e.ID
		e.ID = 0
		b, err := json.Marshal(e)
		if err != nil {
			return bilan, err
		}
		if data, ok := anciens[id]; ok {
			delete(anciens, id)
			if data == string(b) {
				continue
			}
			if _, err := tx.Exec(`UPDATE documents SET data=?, modifie=? WHERE id=?`, string(b), now, id); err != nil {
				return bilan, err
			}
			// renommé par le MJ, puis rendu au nom du fichier : les feuilles suivent
			var avant pack.Element
			if json.Unmarshal([]byte(data), &avant) == nil && avant.Ident() != e.Ident() && estVoie(base, e.Type) {
				if _, err := renommerVoie(tx, identite{avant.Ref, avant.Nom}, identite{e.Ref, e.Nom}); err != nil {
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
	if im.Auteur != "" {
		noter(tx, "règles", 0, "", fmt.Sprintf("pack « %s » importé : %d éléments nouveaux, %d mis à jour, %d gardés tels que le MJ les a modifiés", base.Titre, bilan.Nouveaux, bilan.MisAJour, len(bilan.Gardes)), im.Auteur)
	}
	return bilan, nil
}

// ErrElementsRefuses : ce que l'univers garde et que les règles reçues n'acceptent plus.
type ErrElementsRefuses struct{ Elements []string }

func (e *ErrElementsRefuses) Error() string {
	return majusculeInitiale((&pack.ErreurElements{Elements: e.Elements}).Error())
}

// RetirerExtra retire un supplément et ses éléments. L'appelant s'est assuré qu'aucun PJ ne s'en sert.
func (s *Store) RetirerExtra(cle, auteur string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.oublierPack()
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	p, err := assembler(tx)
	if err != nil {
		return 0, err
	}
	if p == nil {
		return 0, ErrIntrouvable
	}
	nom := cle
	if x := p.Extra(cle); x != nil {
		nom = x.Nom
	}
	q, n := p.RetirerExtra(cle)
	if n == 0 && p.Extra(cle) == nil {
		return 0, ErrIntrouvable
	}
	for _, e := range p.ElementsDe(cle) {
		if _, err := tx.Exec(`DELETE FROM documents WHERE id=? AND coll=?`, e.ID, CollParcours); err != nil {
			return 0, err
		}
	}
	if err := ecrireMetaPack(tx, q); err != nil {
		return 0, err
	}
	noter(tx, "règles", 0, "", fmt.Sprintf("extra « %s » retiré (%d éléments)", nom, n), auteur)
	return n, tx.Commit()
}

// ChangerPack range le pack que rend f (nil : ce qu'il devait changer n'y est pas), et note texte au journal.
func (s *Store) ChangerPack(f func(*pack.Pack) *pack.Pack, texte, auteur string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.oublierPack()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	p, err := lirePackMeta(tx)
	if err != nil {
		return err
	}
	if p == nil {
		return ErrIntrouvable
	}
	if p = f(p); p == nil {
		return ErrIntrouvable
	}
	if err := ecrireMetaPack(tx, p); err != nil {
		return err
	}
	noter(tx, "règles", 0, "", texte, auteur)
	return tx.Commit()
}

// RetirerObjet ôte un objet du catalogue des règles (extra vide) ou d'un extra ; les feuilles gardent leur
// copie.
func (s *Store) RetirerObjet(extra, ident, auteur string) error {
	return s.ChangerPack(func(p *pack.Pack) *pack.Pack {
		q, _ := p.RetirerObjet(extra, ident)
		return q
	}, "objet « "+ident[strings.IndexByte(ident, ':')+1:]+" » retiré du catalogue", auteur)
}
