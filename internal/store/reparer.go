package store

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/Tchyze/cof_dm/internal/modele"
)

// versionDonnees augmente quand des champs changent de forme (texte devenu liste, champ supprimé…).
// Version 8 : le pack système. Version 9 : la feuille rangée par clés du pack, les cibles des bonus et
// les caractéristiques des monstres aussi. Version 10 : les valeurs, les ressources et les attaques des
// monstres et des combattants par clés du pack. Rien d'antérieur à donneesMin ne s'ouvre plus.
const versionDonnees = "10"

// reparer remet les fiches au format du modèle après une mise à jour de l'application. Rien n'est
// perdu : une valeur qui n'a plus sa place est recopiée dans les notes du MJ de la fiche.
func (s *Store) reparer() error {
	v, _ := s.Meta("version_donnees")
	if v == versionDonnees {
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
	if _, err := tx.Exec(`INSERT OR REPLACE INTO meta (cle, valeur) VALUES ('version_donnees', ?)`, versionDonnees); err != nil {
		return err
	}
	return tx.Commit()
}
