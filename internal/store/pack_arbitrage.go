package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strconv"

	"github.com/Tchyze/cof_dm/internal/pack"
)

// Après un échange, la bibliothèque entière (le pack et ses éléments) doit toujours se compiler et
// se traduire : chaque changement peut être bon à part et l'ensemble ne plus l'être (un élément créé
// des deux côtés, un état retiré ici et employé là, un plafond dépassé à deux). Ce qui la casserait
// est écarté et signalé en conflit. Le serveur fait foi : chez lui c'est ce qui arrive qui cède ; sur
// une copie, c'est ce qu'elle n'a pas encore envoyé.

// arbitre : qui cède.
type arbitre struct {
	copie   bool
	enCours map[int64]bool // sur une copie : les éléments changés ici pendant l'échange ; nil : tous ceux qui n'arrivent pas
	// sur une copie : ce que le serveur a (pack_base.go)
	serveur     map[int64]string
	packServeur string
}

// ecart : un changement écarté. id 0 : le pack lui-même, rendu à ce qu'il était.
type ecart struct {
	id      int64
	nouveau bool   // l'élément n'existait pas avant : retiré
	data    string // ce qui est écarté
	double  int64  // l'élément de même identité qui reste
	garde   string // et ce qu'il contient
	serveur string // la valeur du serveur, reprise : ni l'élément ni le pack n'ont été retirés
	raison  string
}

type rangee struct {
	data          string
	cree, modifie float64
}

type bibliotheque struct {
	meta     string
	avecMeta bool
	docs     map[int64]rangee
}

func photographier(q execer) (bibliotheque, error) {
	b := bibliotheque{docs: map[int64]rangee{}}
	switch err := q.QueryRow(`SELECT valeur FROM meta WHERE cle=?`, MetaPack).Scan(&b.meta); {
	case err == nil:
		b.avecMeta = true
	case !errors.Is(err, sql.ErrNoRows):
		return b, err
	}
	rows, err := q.Query(`SELECT id, data, cree, modifie FROM documents WHERE coll=?`, CollParcours)
	if err != nil {
		return b, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var r rangee
		if err := rows.Scan(&id, &r.data, &r.cree, &r.modifie); err != nil {
			return b, err
		}
		b.docs[id] = r
	}
	return b, rows.Err()
}

func (b bibliotheque) pack() *pack.Pack {
	if !b.avecMeta {
		return nil
	}
	p, err := pack.LireRange([]byte(b.meta))
	if err != nil {
		return nil
	}
	return p
}

// lisible : la bibliothèque photographiée s'assemblait.
func (b bibliotheque) lisible() bool {
	p := b.pack()
	if p == nil {
		return len(b.docs) == 0
	}
	l := []pack.Element{}
	for _, id := range slices.Sorted(maps.Keys(b.docs)) {
		var e pack.Element
		if json.Unmarshal([]byte(b.docs[id].data), &e) != nil {
			return false
		}
		l = append(l, e)
	}
	return verifierAssemble(p.AvecElements(l)) == nil
}

// verif : un pack et son vérificateur d'éléments, préparé une fois.
type verif struct {
	p    *pack.Pack
	norm func([]byte) ([]byte, error)
}

func nouvelleVerif(p *pack.Pack) *verif {
	v := &verif{p: p}
	if p != nil {
		v.norm = p.Normaliseur()
	}
	return v
}

// element : l'élément tel qu'il se range, s'il convient au pack et se lit.
func (v *verif) element(data []byte) ([]byte, error) {
	if v.p == nil {
		return nil, invalide("Aucun pack système : importez-en un avant d'ajouter des éléments.")
	}
	norm, err := v.norm(data)
	if err != nil {
		return nil, invalide("%s", majusculeInitiale(err.Error()))
	}
	var e pack.Element
	if err := json.Unmarshal(norm, &e); err != nil {
		return nil, err
	}
	_, err = v.p.AvecElements([]pack.Element{e}).Voies()
	if err != nil {
		return nil, invalide("%s", majusculeInitiale(err.Error()))
	}
	return norm, nil
}

func nomElement(data string) string {
	var e pack.Element
	_ = json.Unmarshal([]byte(data), &e)
	return e.Nom
}

// arbitrer : après application, écarte ce qui rendrait la bibliothèque illisible. recus : les
// documents que l'échange apporte ; v : le vérificateur du pack tel qu'il est après les réglages.
func arbitrer(tx execer, avant bibliotheque, a arbitre, recus map[int64]bool, v *verif) ([]ecart, error) {
	apres, err := photographier(tx)
	if err != nil {
		return nil, err
	}
	packChange := apres.meta != avant.meta || apres.avecMeta != avant.avecMeta
	memeDocs := maps.EqualFunc(apres.docs, avant.docs, func(x, y rangee) bool { return x.data == y.data })
	if !packChange && memeDocs && a.enCours == nil {
		return nil, nil
	}
	arrive := func(id int64) bool {
		x, ok := apres.docs[id]
		y, etait := avant.docs[id]
		return recus[id] && ok && (!etait || x.data != y.data)
	}
	var ecarts []ecart

	// 1. le pack reçu par le serveur cède s'il rend illisible un élément qui se lisait
	rendrePack := func(raison string) error {
		var err error
		if avant.avecMeta {
			_, err = tx.Exec(`INSERT OR REPLACE INTO meta (cle, valeur) VALUES (?, ?)`, MetaPack, avant.meta)
		} else {
			_, err = tx.Exec(`DELETE FROM meta WHERE cle=?`, MetaPack)
		}
		ecarts = append(ecarts, ecart{data: apres.meta, raison: raison})
		packChange, v = false, nouvelleVerif(avant.pack())
		return err
	}
	if !a.copie && packChange && avant.avecMeta {
		ancien := nouvelleVerif(avant.pack())
		for _, id := range slices.Sorted(maps.Keys(avant.docs)) {
			x, reste := apres.docs[id]
			if !reste {
				continue
			}
			_, errNeuf := v.element([]byte(x.data))
			if errNeuf == nil {
				continue
			}
			if _, errAncien := ancien.element([]byte(avant.docs[id].data)); errAncien == nil {
				if err := rendrePack("Ce pack rendrait illisible « " + nomElement(x.data) + " » : " + errNeuf.Error()); err != nil {
					return nil, err
				}
				break
			}
		}
	}

	// sur une copie, le pack changé ici cède aussi, s'il rend illisible ce que le serveur a
	packLocal := a.copie && a.packServeur != "" && apres.avecMeta && canoniqueJSON(apres.meta) != canoniqueJSON(a.packServeur)
	rendreServeur := func(raison string) error {
		p, err := pack.LireRange([]byte(a.packServeur))
		if err != nil {
			return nil
		}
		texte := canonique(p.SansElements())
		if _, err := tx.Exec(`INSERT OR REPLACE INTO meta (cle, valeur) VALUES (?, ?)`, MetaPack, texte); err != nil {
			return err
		}
		ecarts = append(ecarts, ecart{data: apres.meta, serveur: a.packServeur, raison: raison})
		packLocal, v = false, nouvelleVerif(p)
		_, err = tx.Exec(`UPDATE sync_etat SET valeur=?, seq=0 WHERE objet=? AND cle=? AND champ='valeur'`, a.packServeur, ObjReglage, MetaPack)
		return err
	}
	if packLocal {
		if p, err := pack.LireRange([]byte(a.packServeur)); err == nil {
			ancien := nouvelleVerif(p)
			for _, id := range slices.Sorted(maps.Keys(apres.docs)) {
				data, connu := a.serveur[id]
				if recus[id] {
					data, connu = apres.docs[id].data, true
				}
				if !connu {
					continue
				}
				if _, errLocal := v.element([]byte(data)); errLocal != nil {
					if _, err := ancien.element([]byte(data)); err == nil {
						if err := rendreServeur("Ce pack rendrait illisible « " + nomElement(data) + " » : " + errLocal.Error()); err != nil {
							return nil, err
						}
						break
					}
				}
			}
		}
	}

	courants := maps.Clone(apres.docs)
	// au serveur : la valeur que le serveur a de cet élément, ou "" s'il ne l'a jamais reçu
	connu := func(id int64) string { return a.serveur[id] }
	cede := func(id int64) bool {
		if !a.copie {
			return arrive(id)
		}
		if recus[id] || (a.enCours != nil && !a.enCours[id]) {
			return false
		}
		s := connu(id)
		return s == "" || canoniqueJSON(courants[id].data) != canoniqueJSON(s)
	}
	ecarter := func(id int64, raison string, double int64) error {
		x := courants[id]
		y, etait := avant.docs[id]
		e := ecart{id: id, data: x.data, raison: raison, double: double, nouveau: !etait}
		if double != 0 {
			e.garde = courants[double].data
		}
		if a.copie {
			if s := connu(id); s != "" { // le serveur l'a : sa valeur revient, rien n'est supprimé
				e.serveur, e.double, e.garde = s, 0, ""
				ecarts = append(ecarts, e)
				x.data = s
				courants[id] = x
				if _, err := tx.Exec(`UPDATE documents SET data=? WHERE id=?`, s, id); err != nil {
					return err
				}
				_, err := tx.Exec(`UPDATE sync_etat SET valeur=?, seq=0 WHERE objet=? AND cle=? AND champ='data'`, s, ObjDocument, strconv.FormatInt(id, 10))
				return err
			}
			// jamais envoyé : retiré, sans qu'une suppression parte
			ecarts = append(ecarts, e)
			delete(courants, id)
			if _, err := tx.Exec(`DELETE FROM sync_etat WHERE objet=? AND cle=?`, ObjDocument, strconv.FormatInt(id, 10)); err != nil {
				return err
			}
			_, err := tx.Exec(`DELETE FROM documents WHERE id=?`, id)
			return err
		}
		ecarts = append(ecarts, e)
		if etait && y.data != x.data {
			courants[id] = y
			_, err := tx.Exec(`UPDATE documents SET data=?, cree=?, modifie=? WHERE id=?`, y.data, y.cree, y.modifie, id)
			return err
		}
		delete(courants, id)
		_, err := tx.Exec(`DELETE FROM documents WHERE id=?`, id)
		return err
	}

	// un élément rendu à sa valeur du serveur peut en heurter un autre : jusqu'à ce que rien ne bouge
	for avantTour := -1; avantTour != len(ecarts); {
		avantTour = len(ecarts)
		// 2. les éléments que le pack ne prend pas
		for _, id := range slices.Sorted(maps.Keys(courants)) {
			if !cede(id) {
				continue
			}
			if _, err := v.element([]byte(courants[id].data)); err != nil {
				if err := ecarter(id, "« "+nomElement(courants[id].data)+" » : "+err.Error(), 0); err != nil {
					return nil, err
				}
			}
		}

		// 3. les éléments de même identité : celui qui ne cède pas (puis le plus ancien) reste
		ids := slices.Sorted(maps.Keys(courants))
		rang := func(id int64) int {
			switch _, etait := avant.docs[id]; {
			case !cede(id):
				return 0
			case etait:
				return 1
			}
			return 2
		}
		slices.SortStableFunc(ids, func(x, y int64) int { return rang(x) - rang(y) })
		vus := map[string]int64{}
		for _, id := range ids {
			var e pack.Element
			if json.Unmarshal([]byte(courants[id].data), &e) != nil {
				continue
			}
			garde, pris := vus[e.Ident()]
			if !pris {
				vus[e.Ident()] = id
			} else if cede(id) {
				if err := ecarter(id, "« "+e.Nom+" » existe déjà dans la bibliothèque.", garde); err != nil {
					return nil, err
				}
			}
		}

		// 4. l'ensemble (plafonds) : ce qui cède est écarté d'un bloc, puis le pack
		entier := func() error {
			p, err := assembler(tx)
			switch {
			case err != nil:
				return err
			case p != nil:
				return verifierAssemble(p)
			case len(courants) > 0:
				return invalide("Des éléments resteraient sans pack système.")
			}
			return nil
		}
		if err := entier(); err != nil && (a.copie || avant.lisible()) {
			for _, id := range slices.Sorted(maps.Keys(courants)) {
				y, etait := avant.docs[id]
				if !cede(id) || (!a.copie && etait && y.data == courants[id].data) {
					continue
				}
				if err2 := ecarter(id, "« "+nomElement(courants[id].data)+" » : "+err.Error(), 0); err2 != nil {
					return nil, err2
				}
			}
			switch err := entier(); {
			case err != nil && !a.copie && packChange:
				if err2 := rendrePack(err.Error()); err2 != nil {
					return nil, err2
				}
			case err != nil && packLocal:
				if err2 := rendreServeur(err.Error()); err2 != nil {
					return nil, err2
				}
			}
		}
	}
	return ecarts, nil
}

// idDocument : l'identifiant d'un objet document reçu (0 : ce n'en est pas un).
func idDocument(c Changement) int64 {
	if c.Objet != ObjDocument {
		return 0
	}
	id, _ := strconv.ParseInt(c.Cle, 10, 64)
	return id
}

// refusDe : les écarts sous la forme des refus d'un échange.
func refusDe(ecarts []ecart) []Refus {
	var out []Refus
	for _, e := range ecarts {
		c := Changement{Objet: ObjReglage, Cle: MetaPack, Champ: "valeur", Valeur: json.RawMessage(e.data)}
		if e.id != 0 {
			c = Changement{Objet: ObjDocument, Cle: strconv.FormatInt(e.id, 10), Champ: "data", Valeur: json.RawMessage(e.data)}
		}
		out = append(out, Refus{c, e.raison})
	}
	return out
}
