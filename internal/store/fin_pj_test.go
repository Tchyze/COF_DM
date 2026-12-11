package store

import (
	"strings"
	"testing"
)

// La fin d'un PJ (modèle 13) voyage comme les autres champs d'une fiche : écrite sur une copie, elle
// arrive au serveur ; le [[Nom]] de la circonstance suit un renommage fait sur le serveur ; une fiche
// sans ces champs (univers d'avant) reste lisible et se synchronise telle quelle.
func TestSynchronisationFinPJ(t *testing.T) {
	var pj, ancien, brom, seance Entite
	p := nouvellePaire(t, func(s *Store) {
		pj = creer(t, s, "pj", "Arwen", map[string]any{"statut": "actif"})
		ancien = creer(t, s, "pj", "Vieux", map[string]any{"statut": "mort"}) // mort avant le modèle 13
		brom = creer(t, s, "pnj", "Brom", nil)
		seance = creer(t, s, "seance", "Séance 7", nil)
	})
	fin := map[string]any{"statut": "mort", "fin_date": map[string]any{"an": 1205.0, "mois": 3.0, "jour": 12.0},
		"fin_seance": float64(seance.ID), "fin_circonstance": "Tombée sous la lame de [[Brom]]."}
	if _, err := p.copie.Modifier(pj.ID, Maj{Data: fin}, "copie"); err != nil {
		t.Fatal(err)
	}
	p.synchroniser()
	e := lireFiche(t, p.serveur, pj.ID)
	if e.Data["statut"] != "mort" || e.Data["fin_seance"] != float64(seance.ID) || e.Data["fin_circonstance"] != "Tombée sous la lame de [[Brom]]." {
		t.Fatalf("fin reçue par le serveur : %v", e.Data)
	}
	if d, _ := e.Data["fin_date"].(map[string]any); d == nil || d["an"] != 1205.0 || d["jour"] != 12.0 {
		t.Fatalf("date de la fin : %v", e.Data["fin_date"])
	}
	nom := "Brom le Rouge"
	if _, err := p.serveur.Modifier(brom.ID, Maj{Nom: &nom}, "srv"); err != nil {
		t.Fatal(err)
	}
	p.synchroniser()
	if c, _ := lireFiche(t, p.copie, pj.ID).Data["fin_circonstance"].(string); !strings.Contains(c, "[[Brom le Rouge]]") {
		t.Fatalf("circonstance après renommage : %q", c)
	}
	if v := lireFiche(t, p.copie, ancien.ID); v.Data["statut"] != "mort" || v.Data["fin_date"] != nil {
		t.Fatalf("PJ mort sans fin : %v", v.Data)
	}
}
