package store

import (
	"encoding/json"
	"strconv"
)

// sync_base : sur une copie, la dernière valeur que le serveur a confirmée de chaque élément de
// parcours et du pack. sync_etat ne la garde pas : un changement local non encore envoyé y prend sa
// place. Un élément qui y figure est connu du serveur ; l'arbitrage ne le supprime jamais, il lui
// rend cette valeur. Table locale, hors synchronisation.
const schemaBase = `
CREATE TABLE IF NOT EXISTS sync_base (
	objet TEXT NOT NULL,
	cle TEXT NOT NULL,
	valeur TEXT NOT NULL,
	PRIMARY KEY (objet, cle)
);
`

// memoriser retient ce que le serveur a : les valeurs relevées jusqu'au numéro d'ordre envoye. À
// appeler avant un relevé, qui les remplacerait par les changements locaux.
func memoriser(tx execer, envoye int64) error {
	if _, err := tx.Exec(`INSERT OR REPLACE INTO sync_base (objet, cle, valeur)
		SELECT objet, cle, valeur FROM sync_etat WHERE objet=? AND champ='data' AND seq<=? AND valeur!='null'
		AND cle IN (SELECT cle FROM sync_etat WHERE objet=? AND champ='coll' AND valeur=?)`,
		ObjDocument, envoye, ObjDocument, `"`+CollParcours+`"`); err != nil {
		return err
	}
	_, err := tx.Exec(`INSERT OR REPLACE INTO sync_base (objet, cle, valeur)
		SELECT objet, cle, valeur FROM sync_etat WHERE objet=? AND cle=? AND champ='valeur' AND seq<=? AND valeur!='null'`,
		ObjReglage, MetaPack, envoye)
	return err
}

// noterServeur retient ce qu'une réponse dit du serveur.
func noterServeur(tx execer, rep Reponse) error {
	oublier := func(objet, cle string) error {
		_, err := tx.Exec(`DELETE FROM sync_base WHERE objet=? AND cle=?`, objet, cle)
		return err
	}
	noter := func(objet, cle string, v json.RawMessage) error {
		_, err := tx.Exec(`INSERT OR REPLACE INTO sync_base (objet, cle, valeur) VALUES (?,?,?)`, objet, cle, canoniqueJSON(string(v)))
		return err
	}
	for _, c := range rep.Conflits {
		// supprimé là-bas, ou un objet que le serveur a refusé en entier : il ne l'a pas
		if c.Genre == ConflitSupprimeLa || (c.Genre == ConflitRefus && c.Champ == ChampExiste) {
			if err := oublier(c.Objet, c.Cle); err != nil {
				return err
			}
		}
	}
	for _, c := range rep.Changements {
		var err error
		switch {
		case c.Champ == ChampExiste && c.Supprime():
			err = oublier(c.Objet, c.Cle)
		case c.Supprime():
		case c.Objet == ObjDocument && c.Champ == "data", c.Objet == ObjReglage && c.Cle == MetaPack:
			err = noter(c.Objet, c.Cle, c.Valeur)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// baseCopie : l'arbitre d'une copie, avec ce que le serveur a.
func baseCopie(tx execer, enCours map[int64]bool) (arbitre, error) {
	a := arbitre{copie: true, enCours: enCours, serveur: map[int64]string{}}
	rows, err := tx.Query(`SELECT objet, cle, valeur FROM sync_base`)
	if err != nil {
		return a, err
	}
	defer rows.Close()
	for rows.Next() {
		var objet, cle, v string
		if err := rows.Scan(&objet, &cle, &v); err != nil {
			return a, err
		}
		if objet == ObjReglage {
			a.packServeur = v
		} else if id, err := strconv.ParseInt(cle, 10, 64); err == nil {
			a.serveur[id] = v
		}
	}
	return a, rows.Err()
}

// conflitDe : ce qu'un écart laisse au MJ (faux : rien, les deux valeurs sont les mêmes).
func conflitDe(e ecart) (Conflit, bool) {
	c := Conflit{Genre: ConflitRefus, Objet: ObjDocument, Cle: strconv.FormatInt(e.id, 10), Champ: "data",
		Local: json.RawMessage(e.data), Serveur: jsonNull, Raison: e.raison}
	switch {
	case e.id == 0:
		c.Objet, c.Cle, c.Champ = ObjReglage, MetaPack, "valeur"
		if e.serveur != "" {
			c.Serveur = json.RawMessage(e.serveur)
		}
	case e.serveur != "":
		c.Serveur = json.RawMessage(e.serveur)
	case e.double != 0: // le même élément des deux côtés : il ne reste qu'à choisir son contenu
		if canoniqueJSON(e.data) == canoniqueJSON(e.garde) {
			return c, false
		}
		c.Genre, c.Cle, c.Serveur = ConflitChamp, strconv.FormatInt(e.double, 10), json.RawMessage(e.garde)
	}
	return c, true
}

func ajouterConflit(tx execer, c Conflit) error {
	local, serveur := string(c.Local), string(c.Serveur)
	if local == "" {
		local = "null"
	}
	if serveur == "" {
		serveur = "null"
	}
	res, err := tx.Exec(`INSERT INTO sync_conflits (quand, genre, objet, cle, champ, local, serveur, raison) VALUES (?,?,?,?,?,?,?,?)`,
		maintenant(), c.Genre, c.Objet, c.Cle, c.Champ, local, serveur, c.Raison)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	if err := marquer(tx, id, c); err != nil {
		return err
	}
	// la valeur du serveur est celle d'à présent ; les échanges suivants la tiennent à jour
	_, err = tx.Exec(`INSERT OR REPLACE INTO sync_actuel (objet, cle, champ, valeur) VALUES (?,?,?,?)`,
		c.Objet, c.Cle, c.Champ, canoniqueJSON(serveur))
	return err
}

// ToucheBibliotheque : ces changements touchent le pack ou un élément de parcours, dont l'échange
// relit toute la bibliothèque.
func (s *Store) ToucheBibliotheque(chs []Changement) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	vus := map[string]bool{}
	for _, c := range chs {
		switch {
		case c.Objet == ObjReglage && c.Cle == MetaPack:
			return true
		case c.Objet != ObjDocument:
		case c.Champ == "coll" && string(c.Valeur) == `"`+CollParcours+`"`:
			return true
		case !vus[c.Cle]:
			vus[c.Cle] = true
			var coll string
			if s.db.QueryRow(`SELECT coll FROM documents WHERE id=?`, c.Cle).Scan(&coll) == nil && coll == CollParcours {
				return true
			}
		}
	}
	return false
}
