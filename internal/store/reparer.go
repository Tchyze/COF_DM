package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/Tchyze/cof_dm/internal/modele"
)

// versionDonnees augmente quand des champs changent de forme (texte devenu liste, champ supprimé…).
// Version 8 : le pack système. Version 9 : la feuille rangée par clés du pack, les cibles des bonus et
// les caractéristiques des monstres aussi. Version 10 : les valeurs, les ressources et les attaques des
// monstres et des combattants par clés du pack. Rien d'antérieur à donneesMin ne s'ouvre plus.
// Version 11 : le « critique sur » d'une feuille vaut 0 pour le maximum du dé (20 devient 0), sans borne à 20.
const versionDonnees = "11"

// reparer remet les fiches au format du modèle après une mise à jour de l'application. Rien n'est
// perdu : une valeur qui n'a plus sa place est recopiée dans les notes du MJ de la fiche.
func (s *Store) reparer() error {
	avant, _ := s.Meta("version_donnees")
	if avant == versionDonnees {
		return nil
	}
	tout, err := s.Toutes()
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, e := range tout {
		t, ok := modele.TypeDe(e.Type)
		if !ok {
			continue
		}
		garde := map[string]any{}
		perdus := []string{}
		cles := make([]string, 0, len(e.Data))
		for k := range e.Data {
			cles = append(cles, k)
		}
		sort.Strings(cles)
		for _, k := range cles {
			v := e.Data[k]
			if _, err := modele.Normaliser(t, map[string]any{k: v}, s.cal, accesFiches{tx}); err != nil {
				nom := k
				if c, ok := t.Champ(k); ok {
					nom = c.Nom
				}
				b, _ := json.Marshal(v)
				texte := string(b)
				if str, ok := v.(string); ok {
					texte = str
				}
				perdus = append(perdus, fmt.Sprintf("- %s : %s", nom, texte))
				continue
			}
			garde[k] = v
		}
		if len(perdus) == 0 {
			continue
		}
		cible := ""
		for _, c := range t.Champs {
			if c.Genre == modele.Long && c.Secret {
				cible = c.Cle // notes ou secrets du MJ
			}
		}
		if cible != "" && len(perdus) > 0 {
			ancien, _ := garde[cible].(string)
			garde[cible] = strings.TrimSpace(ancien + "\n\n**Ancien format (mise à jour de COF DM)**\n" + strings.Join(perdus, "\n"))
		}
		dj, _ := json.Marshal(garde)
		if _, err := tx.Exec(`UPDATE entites SET data=? WHERE id=?`, string(dj), e.ID); err != nil {
			return err
		}
		e.Data = garde
		if err := indexer(tx, e); err != nil {
			return err
		}
		noter(tx, "mise à jour", e.ID, e.Nom, "champs recopiés dans les notes : "+strings.Join(perdus, " ; "), "cof-dm")
	}
	if n, _ := strconv.Atoi(avant); n < 11 {
		if err := critDeFeuilles(tx); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`INSERT OR REPLACE INTO meta (cle, valeur) VALUES ('version_donnees', ?)`, versionDonnees); err != nil {
		return err
	}
	return tx.Commit()
}

// critDeFeuilles : reprise 10 → 11. Le « critique sur » d'une feuille à 20 (le maximum d'un d20) passe
// à 0 (le maximum du dé, quel qu'il soit) ; les autres valeurs ne changent pas.
func critDeFeuilles(tx *sql.Tx) error {
	type ligne struct {
		id   int64
		data string
	}
	var lignes []ligne
	rows, err := tx.Query(`SELECT entite, data FROM feuilles ORDER BY entite`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var l ligne
		if err := rows.Scan(&l.id, &l.data); err != nil {
			rows.Close()
			return err
		}
		lignes = append(lignes, l)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, l := range lignes {
		var f map[string]json.RawMessage
		if json.Unmarshal([]byte(l.data), &f) != nil || string(f["crit"]) != "20" {
			continue
		}
		f["crit"] = json.RawMessage("0")
		b, err := json.Marshal(f)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE feuilles SET data=? WHERE entite=?`, string(b), l.id); err != nil {
			return err
		}
		var nom string
		_ = tx.QueryRow(`SELECT nom FROM entites WHERE id=?`, l.id).Scan(&nom)
		noter(tx, "mise à jour", l.id, nom, "critique sur : 20 devient 0 (le maximum du dé)", "cof-dm")
	}
	return nil
}
