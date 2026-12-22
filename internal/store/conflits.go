package store

import (
	"database/sql"
	"encoding/json"
	"errors"
)

// Un conflit note la valeur du serveur au moment où il naît ; celui-ci continue de changer. La table
// sync_actuel suit, pour les seuls champs en conflit, la dernière valeur connue du serveur : c'est
// elle que « valeur du serveur » reprend. Table locale, hors synchronisation.
const schemaActuel = `
CREATE TABLE IF NOT EXISTS sync_actuel (
	objet TEXT NOT NULL,
	cle TEXT NOT NULL,
	champ TEXT NOT NULL,
	valeur TEXT NOT NULL,
	PRIMARY KEY (objet, cle, champ)
);
CREATE TABLE IF NOT EXISTS sync_marques (
	conflit INTEGER PRIMARY KEY,
	cree REAL NOT NULL
);
`

// Un numéro peut changer de main (supprimé puis repris ailleurs). sync_marques garde, par conflit, la
// date de création de l'objet visé (0 : il n'était pas là) : une réponse du MJ ne touche que lui.

// creeObjet : la date de création de l'objet d'un conflit, s'il est là. daté : ce genre d'objet en a une.
func creeObjet(q execer, objet, cle string) (cree float64, la, date bool, err error) {
	table := map[string]string{ObjFiche: "entites", ObjFeuille: "entites", ObjDocument: "documents"}[objet]
	if table == "" {
		return 0, false, false, nil
	}
	err = q.QueryRow(`SELECT cree FROM `+table+` WHERE id=?`, cle).Scan(&cree)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, true, nil
	}
	return cree, err == nil, true, err
}

// marquer retient quel objet vise le conflit qui vient d'être noté.
func marquer(tx execer, id int64, c Conflit) error {
	cree, _, date, err := creeObjet(tx, c.Objet, c.Cle)
	if err != nil || !date {
		return err
	}
	_, err = tx.Exec(`INSERT OR REPLACE INTO sync_marques (conflit, cree) VALUES (?, ?)`, id, cree)
	return err
}

// marquerArrives : les conflits notés depuis « depuis » dont l'objet n'est arrivé qu'ensuite.
func marquerArrives(tx execer, depuis int64) error {
	for table, objet := range map[string]string{"entites": ObjFiche, "documents": ObjDocument} {
		if _, err := tx.Exec(`UPDATE sync_marques SET cree=COALESCE((SELECT t.cree FROM sync_conflits c JOIN `+table+` t
			ON t.id=CAST(c.cle AS INTEGER) WHERE c.id=sync_marques.conflit AND c.objet=?), 0) WHERE cree=0 AND conflit>?
			AND conflit IN (SELECT id FROM sync_conflits WHERE objet=?)`, objet, depuis, objet); err != nil {
			return err
		}
	}
	return nil
}

// marqueDe : la marque d'un conflit, et si l'objet qui porte aujourd'hui son numéro est un autre.
func marqueDe(tx execer, id int64, c Conflit) (marque float64, autre bool, err error) {
	err = tx.QueryRow(`SELECT cree FROM sync_marques WHERE conflit=?`, id).Scan(&marque)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	cree, la, _, err := creeObjet(tx, c.Objet, c.Cle)
	return marque, la && cree != marque, err
}

// Une valeur du serveur que la copie ne sait pas appliquer attend dans sync_recus. Si le champ est
// retouché ici entre-temps, l'envoyer écraserait le serveur sans que personne ait vu sa valeur : la
// retouche ne part pas et devient un conflit. envoye : le dernier numéro d'ordre parti.
func retenirRefuses(tx execer, envoye int64) error {
	rows, err := tx.Query(`SELECT r.objet, r.cle, r.champ, r.valeur, r.raison, e.valeur FROM sync_recus r
		JOIN sync_etat e ON e.objet=r.objet AND e.cle=r.cle AND e.champ=r.champ
		WHERE e.seq>? AND r.champ<>? AND NOT EXISTS (SELECT 1 FROM sync_etat x WHERE x.objet=r.objet AND x.cle=r.cle
		AND x.champ=? AND x.valeur='null')`, envoye, ChampExiste, ChampExiste)
	if err != nil {
		return err
	}
	var l []Conflit
	for rows.Next() {
		c := Conflit{Genre: ConflitChamp}
		var serveur, raison, local string
		if err := rows.Scan(&c.Objet, &c.Cle, &c.Champ, &serveur, &raison, &local); err != nil {
			rows.Close()
			return err
		}
		c.Local, c.Serveur = json.RawMessage(local), json.RawMessage(serveur)
		c.Raison = "La valeur du serveur ne peut pas encore être reprise sur cette copie (" + raison + ") : votre retouche n'est pas partie."
		l = append(l, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, c := range l {
		if _, err := tx.Exec(`UPDATE sync_etat SET seq=0 WHERE objet=? AND cle=? AND champ=?`, c.Objet, c.Cle, c.Champ); err != nil {
			return err
		}
		if canoniqueJSON(string(c.Local)) == canoniqueJSON(string(c.Serveur)) {
			continue
		}
		// une retouche plus récente remplace la précédente
		if _, err := tx.Exec(`DELETE FROM sync_conflits WHERE genre=? AND objet=? AND cle=? AND champ=? AND raison=?`,
			c.Genre, c.Objet, c.Cle, c.Champ, c.Raison); err != nil {
			return err
		}
		if err := ajouterConflit(tx, c); err != nil {
			return err
		}
	}
	return nil
}

// enRefus : la valeur du serveur de ce champ attend encore d'être applicable.
func enRefus(q execer, c Conflit) bool {
	var n int
	return q.QueryRow(`SELECT COUNT(*) FROM sync_recus WHERE objet=? AND cle=? AND champ=?`, c.Objet, c.Cle, c.Champ).Scan(&n) == nil && n > 0
}

// actualiser : ce que le serveur a maintenant, d'après des changements qu'il a pris ou envoyés. Pour
// un objet en conflit tout entier (champ « * »), la valeur dit seulement s'il l'a.
func actualiser(tx execer, chs []Changement) error {
	for _, c := range chs {
		if c.Champ == ChampExiste && c.Supprime() {
			if _, err := tx.Exec(`UPDATE sync_actuel SET valeur='null' WHERE objet=? AND cle=?`, c.Objet, c.Cle); err != nil {
				return err
			}
			continue
		}
		v := "null"
		if !c.Supprime() {
			v = canoniqueJSON(string(c.Valeur))
		}
		if _, err := tx.Exec(`UPDATE sync_actuel SET valeur=? WHERE objet=? AND cle=? AND champ=?`, v, c.Objet, c.Cle, c.Champ); err != nil {
			return err
		}
		if c.Champ != ChampExiste {
			if _, err := tx.Exec(`UPDATE sync_actuel SET valeur='true' WHERE objet=? AND cle=? AND champ=?`, c.Objet, c.Cle, ChampExiste); err != nil {
				return err
			}
		}
	}
	return nil
}

// concilier : ce qui a été supprimé d'un côté et changé de l'autre pendant l'échange, que le serveur
// n'a pas pu voir. La réponse est ajustée avant d'être appliquée. avant : l'état relevé d'avant
// l'échange ; connus : les éléments de parcours que le serveur avait déjà ; pendants : ce qui a changé
// ici pendant l'échange. muets : les objets dont les conflits de champ sont remplacés par ceux rendus.
func concilier(tx execer, rep *Reponse, avant map[string]Changement, connus map[string]bool, pendants []Changement) (conflits []Conflit, muets map[string]bool, err error) {
	ici := map[string]map[string]Changement{} // objet → champ → changement local
	for _, c := range pendants {
		if ici[c.objet()] == nil {
			ici[c.objet()] = map[string]Changement{}
		}
		ici[c.objet()][c.Champ] = c
	}
	// ce que la réponse répète de ce que la copie vient d'envoyer n'est pas une nouvelle : le
	// changement local plus récent ne doit pas être recouvert
	var recus []Changement
	supprimeLa, changeLa := map[string]Changement{}, map[string]bool{}
	for _, c := range rep.Changements {
		ancien, avait := avant[c.adresse()]
		nouvelle := !avait || canoniqueJSON(string(ancien.Valeur)) != canoniqueJSON(string(c.Valeur))
		if _, local := ici[c.objet()][c.Champ]; local && !nouvelle {
			continue
		}
		switch {
		case c.Champ == ChampExiste && c.Supprime():
			supprimeLa[c.objet()] = c
		case nouvelle && c.Champ != ChampExiste:
			changeLa[c.objet()] = true
		}
		recus = append(recus, c)
	}
	ecartes := map[string]bool{} // objets dont la réponse ne s'applique pas
	oublies := map[string]bool{} // objets dont les changements en attente sont effacés
	muets = map[string]bool{}
	var restaures []Changement // objets supprimés ici, rétablis
	for _, l := range pendants {
		o := l.objet()
		if ecartes[o] || oublies[o] || muets[o] {
			continue
		}
		champs := ici[o]
		existe, touche := champs[ChampExiste]
		supprimeIci := touche && existe.Supprime()
		_, la := supprimeLa[o]
		switch {
		case la && supprimeIci:
		case la:
			var data string
			element := l.Objet == ObjDocument && tx.QueryRow(`SELECT data FROM documents WHERE id=? AND coll=?`, l.Cle, CollParcours).Scan(&data) == nil
			switch {
			case element && connus[l.Cle]: // supprimé sur le serveur : retiré ici, le texte au conflit
				oublies[o], muets[o] = true, true
				conflits = append(conflits, Conflit{Genre: ConflitRefus, Objet: l.Objet, Cle: l.Cle, Champ: "data", Local: json.RawMessage(data),
					Serveur: jsonNull, Raison: "« " + nomElement(data) + " » a été supprimé sur le serveur pendant que vous le modifiiez. Garder votre version le recrée."})
			case element: // jamais pris par le serveur, et réécrit depuis : il repart entier, s'il convient
				ecartes[o], oublies[o], muets[o] = true, true, true
				var reste []Conflit
				for _, c := range rep.Conflits {
					if c.Objet != l.Objet || c.Cle != l.Cle {
						reste = append(reste, c)
					}
				}
				rep.Conflits = reste
			case l.Objet == ObjFiche || l.Objet == ObjDocument: // gardé : comme quand le serveur le voit lui-même
				ecartes[o], muets[o] = true, true
				conflits = append(conflits, Conflit{Genre: ConflitSupprimeLa, Objet: l.Objet, Cle: l.Cle})
			}
		case supprimeIci && changeLa[o] && (l.Objet == ObjFiche || l.Objet == ObjDocument):
			// changé sur le serveur : rétabli tel qu'il est là-bas, le MJ décide de le supprimer
			entier := map[string]Changement{}
			for _, c := range avant {
				if c.objet() == o && !c.Supprime() {
					entier[c.Champ] = c
				}
			}
			if _, ok := entier[ChampExiste]; !ok {
				continue
			}
			for _, c := range recus {
				if c.objet() == o {
					entier[c.Champ] = c
				}
			}
			for _, c := range entier {
				if !c.Supprime() {
					restaures = append(restaures, c)
				}
			}
			ecartes[o], muets[o] = true, true
			conflits = append(conflits, Conflit{Genre: ConflitSupprimeIci, Objet: l.Objet, Cle: l.Cle})
		}
	}
	rep.Changements = nil
	for _, c := range recus {
		if !ecartes[c.objet()] {
			rep.Changements = append(rep.Changements, c)
		}
	}
	rep.Changements = append(rep.Changements, restaures...)
	var reste []Conflit
	for _, c := range rep.Conflits {
		// un doublon (conflit de champ avec sa raison) porte le texte de la copie : il reste
		if o := (Changement{Objet: c.Objet, Cle: c.Cle}).objet(); !muets[o] || (c.Genre == ConflitChamp && c.Raison != "") {
			reste = append(reste, c)
		}
	}
	rep.Conflits = reste
	for o := range oublies {
		l := ici[o]
		for _, c := range l {
			if _, err := tx.Exec(`DELETE FROM sync_etat WHERE objet=? AND cle=?`, c.Objet, c.Cle); err != nil {
				return nil, nil, err
			}
			break
		}
	}
	return conflits, muets, nil
}

// elementsConnus : les éléments de parcours que le serveur a.
func elementsConnus(tx execer) (map[string]bool, error) {
	rows, err := tx.Query(`SELECT cle FROM sync_base WHERE objet=?`, ObjDocument)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var cle string
		if err := rows.Scan(&cle); err != nil {
			return nil, err
		}
		out[cle] = true
	}
	return out, rows.Err()
}

// valeurServeur : « valeur du serveur » d'un conflit de champ ou de refus : la dernière connue, et
// non celle notée à sa naissance.
func valeurServeur(tx execer, id int64) (json.RawMessage, error) {
	var v string
	err := tx.QueryRow(`SELECT COALESCE(a.valeur, c.serveur) FROM sync_conflits c LEFT JOIN sync_actuel a
		ON a.objet=c.objet AND a.cle=c.cle AND a.champ=c.champ WHERE c.id=?`, id).Scan(&v)
	return json.RawMessage(v), err
}

// valeurIci : la valeur d'un champ sur cette copie, sous la forme de la synchronisation.
func valeurIci(tx execer, c Conflit) (string, error) {
	actuel, _, err := aplatir(tx)
	if err != nil {
		return "", err
	}
	if v, ok := actuel[Changement{Objet: c.Objet, Cle: c.Cle, Champ: c.Champ}.adresse()]; ok {
		return canoniqueJSON(v), nil
	}
	return "null", nil
}

// releverCopie : relève une copie avant d'y écrire un choix : ce qui attendait d'être envoyé le reste.
func releverCopie(tx execer) error {
	if err := memoriser(tx, metaEntier(tx, MetaSyncEnvoye)); err != nil {
		return err
	}
	_, err := relever(tx)
	return err
}
