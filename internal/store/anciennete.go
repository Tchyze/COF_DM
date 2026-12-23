package store

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strconv"
)

// donneesMin : la plus ancienne forme des données encore lue. Depuis la version 10 (le pack système
// remplace le fichier de règles et les profils, peuples et voies ; feuilles, monstres et combats sont
// rangés par ses clés), un univers ou un export plus ancien est refusé sans être modifié. Les versions
// 8 et 9, jamais publiées, le sont aussi : l'univers se convertit de nouveau depuis son fichier
// d'origine.
const donneesMin = 10

// MsgTropAncien : un univers ou un export d'avant cette forme.
const MsgTropAncien = "Cet univers vient d'une version plus ancienne de COF DM, que celle-ci ne sait plus lire. Il n'a pas été modifié : convertissez son fichier d'origine (outils/convertir_pack.py), ou ouvrez-le avec la version 1.7."

// ErrUniversAncien : le refus d'un univers d'avant les packs système.
var ErrUniversAncien = ErrValidation{Msg: MsgTropAncien}

// refuserAncien : ErrUniversAncien si cette base est un univers déjà rempli dans une forme d'avant
// donneesMin. Une base neuve (sans table, ou sans rien dedans ni version notée) passe.
func refuserAncien(q execer) error {
	tables := map[string]bool{}
	rows, err := q.Query(`SELECT name FROM sqlite_master WHERE type='table'`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var nom string
		if err := rows.Scan(&nom); err != nil {
			rows.Close()
			return err
		}
		tables[nom] = true
	}
	rows.Close()
	if !tables["entites"] {
		return nil
	}
	if tables["meta"] {
		var v string
		switch err := q.QueryRow(`SELECT valeur FROM meta WHERE cle='version_donnees'`).Scan(&v); {
		case err == nil:
			if n, _ := strconv.Atoi(v); n < donneesMin {
				return ErrUniversAncien
			}
			return nil
		case !errors.Is(err, sql.ErrNoRows):
			return err
		}
	}
	for _, t := range []string{"entites", "documents", "feuilles"} {
		if !tables[t] {
			continue
		}
		var n int
		if err := q.QueryRow(`SELECT EXISTS(SELECT 1 FROM ` + t + `)`).Scan(&n); err != nil {
			return err
		}
		if n != 0 {
			return ErrUniversAncien
		}
	}
	return nil
}

// verifierAnciennete regarde un fichier en lecture seule, avant qu'Ouvrir n'y écrive quoi que ce
// soit. Un fichier illisible de cette façon (pas une base, journal à rejouer) est laissé à Ouvrir,
// qui refait ce contrôle avant toute mise à jour.
func verifierAnciennete(chemin string) error {
	info, err := os.Stat(chemin)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return nil
	}
	abs, err := filepath.Abs(chemin)
	if err != nil {
		return nil
	}
	db, err := sql.Open(pilote, adresseLecture(abs))
	if err != nil {
		return nil
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := refuserAncien(db); errors.Is(err, ErrUniversAncien) {
		return err
	}
	return nil
}

// Ancien : ce fichier est un univers d'avant les packs système. Lu sans jamais y écrire.
func Ancien(chemin string) bool { return errors.Is(verifierAnciennete(chemin), ErrUniversAncien) }
