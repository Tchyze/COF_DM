package store

import (
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// MotifReprise : le motif des sauvegardes faites avant la reprise d'un univers plus ancien
// (« <date>_reprise.cofdm »). Elles ne s'effacent jamais d'elles-mêmes ni pour un quota.
const MotifReprise = "reprise"

// OptionsOuverture : ce qu'Ouvrir ne peut pas deviner.
type OptionsOuverture struct {
	// Sauvegardes dit, pour l'identifiant d'un univers, le dossier de ses sauvegardes : la copie
	// d'avant une reprise y est rangée. Sans lui, un univers qu'il faut reprendre ne s'ouvre pas.
	Sauvegardes func(idUnivers string) string
	// SansSauvegarde : un fichier jetable (copie de travail, essai) qu'on lit sans y tenir.
	SansSauvegarde bool
}

// msgSauvegardeReprise : le refus d'ouvrir quand la sauvegarde d'avant la reprise a échoué.
func msgSauvegardeReprise(cause error) error {
	return invalide("Cet univers doit être mis à jour pour cette version de COF DM, et sa sauvegarde préalable a échoué (%v). Il n'a pas été ouvert ni modifié : libérez de la place, ou vérifiez le dossier des sauvegardes, puis réessayez.", cause)
}

// sauvegarderAvantReprise copie tout l'univers avant qu'Ouvrir y écrive quoi que ce soit, si sa forme
// est plus ancienne que versionDonnees. copie : une copie vérifiée est rangée ; Ouvrir ne reprend
// rien sans elle (exigerCopie). Ce qui empêche de savoir ou de copier refuse l'ouverture. Le fichier n'est
// lu qu'en lecture seule, sauf si une écriture y a été coupée : SQLite doit alors d'abord le ramener à
// son dernier état complet.
func sauvegarderAvantReprise(chemin string, o OptionsOuverture) (copie bool, err error) {
	if o.SansSauvegarde {
		return false, nil
	}
	info, err := os.Stat(chemin)
	if errors.Is(err, os.ErrNotExist) || (err == nil && info.Size() == 0 && info.Mode().IsRegular()) {
		return false, nil // univers neuf : rien à protéger
	}
	if err != nil {
		return false, msgSauvegardeReprise(err)
	}
	abs, err := filepath.Abs(chemin)
	if err != nil {
		return false, msgSauvegardeReprise(err)
	}
	// sans _query_only, qui interdit aussi VACUUM INTO : mode=ro garde le fichier d'une écriture
	adresse := strings.Replace(adresseLecture(abs), "_query_only=1&_busy_timeout=200", "_busy_timeout=5000", 1)
	db, v, err := lireVersion(adresse)
	if err != nil && !errors.Is(err, ErrPasUnivers) {
		if j, e := os.Stat(abs + "-journal"); e == nil && j.Size() > 0 {
			adresse = strings.Replace(adresse, "mode=ro", "mode=rw", 1)
			db, v, err = lireVersion(adresse)
		}
	}
	if errors.Is(err, ErrPasUnivers) {
		return false, err
	}
	if err != nil {
		return false, msgSauvegardeReprise(err)
	}
	defer db.Close()
	if !aReprendre(v) {
		return false, nil
	}
	var id string
	if err := db.QueryRow(`SELECT valeur FROM meta WHERE cle='univers_id'`).Scan(&id); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, msgSauvegardeReprise(err)
	}
	if o.Sauvegardes == nil || id == "" {
		return false, msgSauvegardeReprise(errors.New("aucun dossier de sauvegardes pour cet univers"))
	}
	// l'identifiant vient du fichier et nomme un dossier : il ne doit pas en désigner un autre
	if id != "" && !IdentifiantSur(id) {
		return false, msgSauvegardeReprise(errors.New("identifiant d'univers illisible"))
	}
	if err := rangerCopie(db, o.Sauvegardes(id)); err != nil {
		return false, msgSauvegardeReprise(err)
	}
	return true, nil
}

// lireVersion ouvre cette base et y lit la version des données. L'appelant ferme la base rendue.
func lireVersion(adresse string) (*sql.DB, string, error) {
	db, err := sql.Open(pilote, adresse)
	if err != nil {
		return nil, "", err
	}
	db.SetMaxOpenConns(1)
	v, err := versionRangee(db)
	if err != nil {
		db.Close()
		return nil, "", err
	}
	return db, v, nil
}

// versionRangee : la version des données notée dans cette base ; vide si elle n'en a pas.
func versionRangee(q execer) (v string, err error) {
	var meta int
	err = q.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='meta'`).Scan(&meta)
	if err == nil && meta > 0 {
		err = q.QueryRow(`SELECT valeur FROM meta WHERE cle='version_donnees'`).Scan(&v)
	}
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "", nil
	case err != nil && strings.Contains(err.Error(), "not a database"):
		return "", ErrPasUnivers
	}
	return v, err
}

// aReprendre : cette version se reprend. Plus ancienne que donneesMin, ou plus récente que
// l'application, Ouvrir la refuse.
func aReprendre(version string) bool {
	n, err := strconv.ParseInt(version, 10, 64)
	return err == nil && n >= donneesMin && n < donneesCourantes()
}

// exigerCopie est le dernier contrôle, sur la base même qu'Ouvrir va modifier : un univers à reprendre
// sans copie vérifiée est refusé, quelle que soit la raison.
func exigerCopie(db *sql.DB, copie bool, o OptionsOuverture) error {
	if copie || o.SansSauvegarde {
		return nil
	}
	v, err := versionRangee(db)
	if errors.Is(err, ErrPasUnivers) {
		return err
	}
	if err == nil && aReprendre(v) {
		err = errors.New("aucune copie vérifiée")
	}
	if err != nil {
		return msgSauvegardeReprise(err)
	}
	return nil
}

// copierBase copie toute la base dans un fichier neuf. Une variable pour que les tests la fassent mentir.
var copierBase = func(db *sql.DB, f string) error {
	_, err := db.Exec(`VACUUM INTO ?`, f)
	return err
}

// rangerCopie copie la base dans ce dossier et ne donne son nom à la copie qu'une fois relue, comparée
// et écrite sur le disque.
func rangerCopie(db *sql.DB, dossier string) error {
	if err := os.MkdirAll(dossier, 0o700); err != nil {
		return err
	}
	var f string
	for quand := time.Now(); ; quand = quand.Add(time.Second) {
		f = filepath.Join(dossier, quand.Format("2006-01-02_15-04-05")+"_"+MotifReprise+Extension)
		if _, err := os.Lstat(f); errors.Is(err, os.ErrNotExist) {
			break
		} else if err != nil {
			return err
		}
	}
	partiel := f + ".partiel"
	defer os.Remove(partiel) // sans effet une fois la copie à sa place
	if err := os.Remove(partiel); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := copierBase(db, partiel); err != nil {
		return err
	}
	if err := os.Chmod(partiel, 0o600); err != nil {
		return err
	}
	if err := comparerCopie(db, partiel); err != nil {
		return err
	}
	d, err := os.OpenFile(partiel, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	if err := errors.Join(d.Sync(), d.Close()); err != nil {
		return err
	}
	return os.Rename(partiel, f)
}

// comparerCopie relit la copie : saine, avec les mêmes tables et autant de lignes dans chacune, la même
// version et le même identifiant.
func comparerCopie(db *sql.DB, f string) error {
	abs, err := filepath.Abs(f)
	if err != nil {
		return err
	}
	c, err := sql.Open(pilote, adresseLecture(abs))
	if err != nil {
		return err
	}
	defer c.Close()
	c.SetMaxOpenConns(1)
	var etat string
	if err := c.QueryRow(`PRAGMA integrity_check`).Scan(&etat); err != nil {
		return err
	}
	if etat != "ok" {
		return fmt.Errorf("copie abîmée : %s", etat)
	}
	source, err := inventaireBase(db)
	if err != nil {
		return err
	}
	copie, err := inventaireBase(c)
	if err != nil {
		return err
	}
	if !maps.Equal(source, copie) {
		return errors.New("la copie n'a pas tout ce que contient l'univers")
	}
	return nil
}

// inventaireBase : le nombre de lignes de chaque table, et ce qui identifie l'univers.
func inventaireBase(db *sql.DB) (map[string]string, error) {
	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type='table'`)
	if err != nil {
		return nil, err
	}
	var tables []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			rows.Close()
			return nil, err
		}
		tables = append(tables, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, t := range tables {
		var n string
		if err := db.QueryRow(`SELECT COUNT(*) FROM "` + strings.ReplaceAll(t, `"`, `""`) + `"`).Scan(&n); err != nil {
			return nil, err
		}
		out["table "+t] = n
	}
	for _, k := range []string{"version_donnees", "univers_id"} {
		var v string
		if err := db.QueryRow(`SELECT valeur FROM meta WHERE cle=?`, k).Scan(&v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, nil
}

// IdentifiantSur : cet identifiant d'univers peut nommer un dossier (ni séparateur, ni « .. »).
func IdentifiantSur(id string) bool {
	return id != "" && len(id) <= 64 && !strings.ContainsFunc(id, func(r rune) bool {
		return r != '-' && r != '_' && (r < '0' || r > '9') && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z')
	})
}
