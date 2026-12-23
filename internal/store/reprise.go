package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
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
// est plus ancienne que versionDonnees. Le fichier n'est lu qu'en lecture seule. Une erreur refuse
// l'ouverture.
func sauvegarderAvantReprise(chemin string, o OptionsOuverture) error {
	info, err := os.Stat(chemin)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return nil // univers neuf : rien à protéger
	}
	abs, err := filepath.Abs(chemin)
	if err != nil {
		return nil
	}
	db, err := sql.Open(pilote, "file:"+filepath.ToSlash(abs)+"?mode=ro&_busy_timeout=5000")
	if err != nil {
		return nil
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var v, id string
	if db.QueryRow(`SELECT valeur FROM meta WHERE cle='version_donnees'`).Scan(&v) != nil {
		return nil // pas un univers rangé, ou sans version : Ouvrir le dira
	}
	if n, err := strconv.ParseInt(v, 10, 64); err != nil || n >= donneesCourantes() || n < donneesMin {
		return nil
	}
	if o.SansSauvegarde {
		return nil
	}
	_ = db.QueryRow(`SELECT valeur FROM meta WHERE cle='univers_id'`).Scan(&id)
	if o.Sauvegardes == nil || id == "" {
		return msgSauvegardeReprise(fmt.Errorf("aucun dossier de sauvegardes pour cet univers"))
	}
	dossier := o.Sauvegardes(id)
	if err := os.MkdirAll(dossier, 0o700); err != nil {
		return msgSauvegardeReprise(err)
	}
	f := filepath.Join(dossier, time.Now().Format("2006-01-02_15-04-05")+"_"+MotifReprise+Extension)
	if _, err := os.Stat(f); err == nil {
		return nil // faite dans la même seconde
	}
	if _, err := db.Exec(`VACUUM INTO ?`, f); err != nil {
		_ = os.Remove(f)
		return msgSauvegardeReprise(err)
	}
	if err := os.Chmod(f, 0o600); err != nil {
		_ = os.Remove(f)
		return msgSauvegardeReprise(err)
	}
	return nil
}
