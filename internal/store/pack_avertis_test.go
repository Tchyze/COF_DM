package store

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/pack"
)

// Une formule qui lit une valeur que rien ne lui donne : l'import la refuse ; un pack déjà rangé passe
// par tous les autres chemins, garde ses résultats et ses octets, et avertit le MJ.

func packJamaisFourni(t *testing.T) string {
	return packFautif(t, func(p map[string]any) { jet(p)["modificateur"] = "bonus + difficulte" })
}

// avertit : le pack rangé se lit et se joue comme avant, avec un seul avertissement.
func avertit(t *testing.T, s *Store, attendu string) {
	t.Helper()
	lu := s.Pack()
	if lu.Err != nil || lu.Regles == nil || lu.Combat == nil {
		t.Fatalf("pack rangé refusé : %v", lu.Err)
	}
	if len(lu.Avertissements) != 1 || !strings.Contains(lu.Avertissements[0], "« difficulte »") {
		t.Fatalf("avertissements : %q", lu.Avertissements)
	}
	if lu.Pack.Jets[0].Modificateur != "bonus + difficulte" {
		t.Fatalf("la formule a changé : %s", lu.Pack.Jets[0].Modificateur)
	}
	if attendu != "" && brutPack(t, s) != attendu {
		t.Fatal("les octets rangés ont changé")
	}
}

func TestPackAvertiImport(t *testing.T) {
	_, err := pack.Lire([]byte(packJamaisFourni(t)))
	if err == nil {
		t.Fatal("formule acceptée à l'import")
	}
	for _, x := range []string{"jets.0.modificateur", "« bonus + difficulte »", "« difficulte »", "une attaque (attaques.0)", "bonus, valeur, divers, crit, defense", "« contre »"} {
		if !strings.Contains(err.Error(), x) {
			t.Errorf("le refus ne dit pas %q : %v", x, err)
		}
	}
}

// Un défaut des règles déjà installées n'empêche pas d'importer un extra juste.
func TestPackAvertiExtra(t *testing.T) {
	p, err := pack.LireRange([]byte(packJamaisFourni(t)))
	if err != nil {
		t.Fatal(err)
	}
	examiner(t, p, extraEssai("ile", ""))
}

func TestPackAvertiOuverture(t *testing.T) {
	chemin := filepath.Join(t.TempDir(), "monde.cofdm")
	s, err := Ouvrir(chemin)
	if err != nil {
		t.Fatal(err)
	}
	p := packJamaisFourni(t)
	glisser(t, s, p)
	s.Fermer()
	if s, err = Ouvrir(chemin); err != nil {
		t.Fatal(err)
	}
	defer s.Fermer()
	avertit(t, s, p)
}

func TestPackAvertiSauvegardeRestauree(t *testing.T) {
	s := ouvrir(t)
	glisser(t, s, packJamaisFourni(t))
	copie := filepath.Join(t.TempDir(), "sauvegarde.cofdm")
	if err := s.Sauvegarder(copie); err != nil {
		t.Fatal(err)
	}
	source, err := Ouvrir(copie)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Fermer()
	autre := ouvrir(t)
	if _, _, err := autre.RestaurerDepuis(source, "test"); err != nil {
		t.Fatal(err)
	}
	avertit(t, autre, "")
}

func TestPackAvertiExportRestaure(t *testing.T) {
	s := ouvrir(t)
	glisser(t, s, packJamaisFourni(t))
	x, err := s.Exporter()
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(x)
	if err != nil {
		t.Fatal(err)
	}
	relu, err := LireExport(strings.NewReader(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	autre := ouvrir(t)
	if err := autre.Restaurer(relu, "test"); err != nil {
		t.Fatal(err)
	}
	avertit(t, autre, "")
}

func TestPackAvertiSynchro(t *testing.T) {
	// de la copie vers le serveur, puis du serveur vers une copie
	for _, sens := range []string{"montant", "descendant"} {
		t.Run(sens, func(t *testing.T) {
			l := liaisonPack(t, avecEtats(""))
			de, vers := l.copie, l.serveur
			if sens == "descendant" {
				de, vers = vers, de
			}
			p, err := pack.LireRange([]byte(packJamaisFourni(t)))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := de.ImporterPack(p, true, "test"); err != nil { // comme une version d'avant le contrôle
				t.Fatal(err)
			}
			l.echanger()
			avertit(t, vers, brutPack(t, de))
			avertit(t, de, "")
		})
	}
}
