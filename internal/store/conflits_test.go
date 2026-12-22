package store

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// « Valeur du serveur » sur un refus ancien : la valeur notée est périmée, la copie doit garder
// celle que le serveur a maintenant.
func TestResoudreValeurServeurPerimee(t *testing.T) {
	var gue Entite
	l := nouvelleLiaison(t, func(s *Store) { gue = creer(t, s, "pnj", "Roussel", map[string]any{"statut": "vivant"}) })
	// une valeur que le serveur refuse, écrite directement dans le fichier de la copie
	if _, err := l.copie.db.Exec(`UPDATE entites SET data='{"statut":"envolé"}' WHERE id=?`, gue.ID); err != nil {
		t.Fatal(err)
	}
	l.echanger()
	c, _ := l.copie.Conflits()
	if len(c) != 1 || c[0].Genre != ConflitRefus {
		t.Fatalf("conflits : %+v", c)
	}
	// le serveur change de valeur après le conflit
	if _, err := l.serveur.Modifier(gue.ID, Maj{Data: map[string]any{"statut": "mort"}}, "mj"); err != nil {
		t.Fatal(err)
	}
	l.echanger()
	if err := l.copie.ResoudreConflit(c[0].ID, false, "mj"); err != nil {
		t.Fatal(err)
	}
	l.echanger()
	l.echanger()
	a, b := lireFiche(t, l.serveur, gue.ID), lireFiche(t, l.copie, gue.ID)
	if a.Data["statut"] != "mort" || b.Data["statut"] != "mort" {
		t.Fatalf("serveur %v, copie %v", a.Data["statut"], b.Data["statut"])
	}
}

// Quand le serveur a changé depuis le conflit, la liste le dit (« actuel »).
func TestConflitValeurActuelle(t *testing.T) {
	r := nouveauReseau(t, essaiPack)
	id := creerElement(t, r.serveur, voieEssai("P", "v0", ""))
	r.inscrire()
	modifier := func(s *Store, texte string) {
		t.Helper()
		if _, err := s.ModifierElement(id, []byte(voieEssai("P", texte, "")), "mj"); err != nil {
			t.Fatal(err)
		}
	}
	modifier(r.serveur, "v1")
	modifier(r.copies[0], "ma version")
	r.echanger(0, nil)
	c, _ := r.copies[0].Conflits()
	if len(c) != 1 || c[0].Actuel != nil {
		t.Fatalf("à la naissance du conflit : %+v", c)
	}
	modifier(r.serveur, "v2")
	r.echanger(0, nil)
	c, _ = r.copies[0].Conflits()
	if len(c) != 1 || !strings.Contains(string(c[0].Serveur), "v1") || !strings.Contains(string(c[0].Actuel), "v2") {
		t.Fatalf("après : %s / %s", c[0].Serveur, c[0].Actuel)
	}
	if err := r.copies[0].ResoudreConflit(c[0].ID, false, "mj"); err != nil {
		t.Fatal(err)
	}
	r.echanger(0, nil)
	r.pareils()
	if e := element(t, r.copies[0], "P"); e.Description != "v2" {
		t.Fatalf("%+v", e)
	}
}

func unConflit(t *testing.T, s *Store) Conflit {
	t.Helper()
	c, err := s.Conflits()
	if err != nil {
		t.Fatal(err)
	}
	if len(c) != 1 || strings.Contains(c[0].Raison, "collection inconnue") {
		b, _ := json.Marshal(c)
		t.Fatalf("un conflit et un seul : %s", b)
	}
	return c[0]
}

// Supprimé sur le serveur et modifié sur la copie pendant l'échange : un seul conflit, et les deux
// choix font converger.
func TestSupprimeLaPendantEchange(t *testing.T) {
	for _, garder := range []bool{true, false} {
		r := nouveauReseau(t, essaiPack)
		id := creerElement(t, r.serveur, voieEssai("P", "v0", ""))
		r.inscrire()
		if err := r.serveur.SupprimerElement(id, "mj"); err != nil {
			t.Fatal(err)
		}
		r.echanger(0, func() {
			if _, err := r.copies[0].ModifierElement(id, []byte(voieEssai("P", "v1", "")), "mj"); err != nil {
				t.Fatal(err)
			}
		})
		r.echanger(0, nil)
		r.echanger(0, nil)
		c := unConflit(t, r.copies[0])
		if !strings.Contains(string(c.Local), "v1") || c.Raison == "" {
			t.Fatalf("conflit : %+v", c)
		}
		if err := r.copies[0].ResoudreConflit(c.ID, garder, "mj"); err != nil {
			t.Fatal(err)
		}
		r.echanger(0, nil)
		r.echanger(0, nil)
		r.pareils()
		if n := compterNoms(r.serveur)["P"]; (n == 1) != garder {
			t.Fatalf("garder=%v : %d", garder, n)
		}
	}
}

// Supprimé sur la copie pendant l'échange qui apporte un changement : le serveur tranche comme pour
// toute suppression d'un objet modifié là-bas.
func TestSupprimeIciPendantEchange(t *testing.T) {
	for _, garder := range []bool{true, false} {
		r := nouveauReseau(t, essaiPack)
		id := creerElement(t, r.serveur, voieEssai("P", "v0", ""))
		fiche := creer(t, r.serveur, "pnj", "Roussel", nil)
		r.inscrire()
		if _, err := r.serveur.ModifierElement(id, []byte(voieEssai("P", "srv", "")), "mj"); err != nil {
			t.Fatal(err)
		}
		if _, err := r.serveur.Modifier(fiche.ID, Maj{Data: map[string]any{"statut": "mort"}}, "mj"); err != nil {
			t.Fatal(err)
		}
		r.echanger(0, func() {
			if err := r.copies[0].SupprimerElement(id, "mj"); err != nil {
				t.Fatal(err)
			}
			if _, err := r.copies[0].Supprimer(fiche.ID, "mj"); err != nil {
				t.Fatal(err)
			}
		})
		r.echanger(0, nil)
		c, _ := r.copies[0].Conflits()
		if len(c) != 2 || c[0].Genre != ConflitSupprimeIci || c[1].Genre != ConflitSupprimeIci {
			t.Fatalf("conflits : %+v", c)
		}
		for _, x := range c {
			if err := r.copies[0].ResoudreConflit(x.ID, garder, "mj"); err != nil {
				t.Fatal(err)
			}
		}
		r.echanger(0, nil)
		r.echanger(0, nil)
		r.pareils()
		_, err := r.copies[0].Lire(fiche.ID)
		_, errServeur := r.serveur.Lire(fiche.ID)
		if (err == nil) == garder || (errServeur == nil) == garder || (compterNoms(r.serveur)["P"] == 0) != garder {
			t.Fatalf("garder=%v : %v %v %v", garder, err, errServeur, compterNoms(r.serveur))
		}
	}
}

// Un élément neuf que le serveur écarte, réécrit pendant l'échange : gardé et renvoyé s'il est devenu
// valide, sinon son texte actuel est au conflit.
func TestEcarteReecritPendant(t *testing.T) {
	for _, valide := range []bool{true, false} {
		r := nouveauReseau(t, avecEtats(brume+","+givre))
		r.inscrire()
		creerElement(t, r.serveur, voieEssai("A", "srv", ""))
		id := creerElement(t, r.copies[0], voieEssai("A", "envoye", ""))
		nom := "C"
		if !valide {
			nom = "A"
		}
		r.echanger(0, func() {
			// l'élément reçu porte le même nom : on le réécrit avant d'intégrer la réponse
			if _, err := r.copies[0].ModifierElement(id, []byte(voieEssai(nom, "RETOUCHE", "")), "mj"); err != nil {
				t.Fatal(err)
			}
		})
		r.echanger(0, nil)
		r.echanger(0, nil)
		r.pareils()
		c, _ := r.copies[0].Conflits()
		b, _ := json.Marshal(c)
		if valide {
			if e := element(t, r.serveur, "C"); e.Description != "RETOUCHE" {
				t.Fatalf("%+v", e)
			}
		} else if !strings.Contains(string(b), "RETOUCHE") {
			t.Fatal(fmt.Sprintf("texte perdu : %s", b))
		}
	}
}

// Un conflit de champ sur une fiche supprimée depuis : « valeur du serveur » le ferme, l'autre choix
// dit pourquoi il est impossible.
func TestResoudreFicheDisparue(t *testing.T) {
	r := nouveauReseau(t, essaiPack)
	fiche := creer(t, r.serveur, "pnj", "Roussel", nil)
	r.inscrire()
	renommer := func(s *Store, nom string) {
		t.Helper()
		if _, err := s.Modifier(fiche.ID, Maj{Nom: &nom}, "mj"); err != nil {
			t.Fatal(err)
		}
	}
	renommer(r.serveur, "Du serveur")
	renommer(r.copies[0], "De la copie")
	r.echanger(0, nil)
	if _, err := r.copies[0].Supprimer(fiche.ID, "mj"); err != nil {
		t.Fatal(err)
	}
	c := unConflit(t, r.copies[0])
	if err := r.copies[0].ResoudreConflit(c.ID, true, "mj"); err == nil || !strings.Contains(err.Error(), "n'existe plus") {
		t.Fatalf("garder la sienne : %v", err)
	}
	if err := r.copies[0].ResoudreConflit(c.ID, false, "mj"); err != nil {
		t.Fatal(err)
	}
	r.echanger(0, nil)
	r.pareils()
}

// Le pack changé pendant l'échange ne fait pas attendre ce que le serveur envoie : il cède tout de
// suite, sinon une retouche faite ensuite recouvrirait un texte jamais reçu.
func TestPackPendantNeRetientPas(t *testing.T) {
	r := nouveauReseau(t, avecEtats(brume+","+givre))
	id := creerElement(t, r.serveur, voieEssai("P", "v1", ""))
	r.inscrire()
	if _, err := r.serveur.ModifierElement(id, []byte(voieEssai("P", "du serveur", "brume")), "mj"); err != nil {
		t.Fatal(err)
	}
	r.echanger(0, func() {
		if _, err := r.copies[0].ImporterPack(lirePack(t, avecEtats(givre)), false, "mj"); err != nil {
			t.Fatal(err)
		}
	})
	if e := element(t, r.copies[0], "P"); e.Description != "du serveur" {
		t.Fatalf("le texte du serveur n'est pas arrivé : %q", e.Description)
	}
	if c := unConflit(t, r.copies[0]); c.Objet != ObjReglage {
		t.Fatalf("conflit : %+v", c)
	}
	r.echanger(0, nil)
	r.pareils()
}

// Le numéro d'un élément écarté reste à son conflit : un élément neuf ne le prend pas, et aucune des
// deux réponses n'est bloquée, qu'il y ait eu un échange entre-temps ou non.
func TestNumeroDUnConflit(t *testing.T) {
	for _, echange := range []bool{false, true} {
		for _, garder := range []bool{true, false} {
			r := nouveauReseau(t, avecEtats(brume+","+givre))
			r.inscrire()
			if _, err := r.serveur.ImporterPack(lirePack(t, avecEtats(brume)), false, "mj"); err != nil {
				t.Fatal(err)
			}
			a := creerElement(t, r.copies[0], voieEssai("Refusee", "ANCIEN", "givre"))
			r.echanger(0, nil)
			b := creerElement(t, r.copies[0], voieEssai("Autre", "NOUVEAU", ""))
			if a == b {
				t.Fatalf("numéro %d redonné", a)
			}
			if echange {
				r.echanger(0, nil)
			}
			if _, err := r.serveur.ImporterPack(lirePack(t, avecEtats(brume+","+givre)), false, "mj"); err != nil {
				t.Fatal(err)
			}
			r.echanger(0, nil)
			c := unConflit(t, r.copies[0])
			if err := r.copies[0].ResoudreConflit(c.ID, garder, "mj"); err != nil {
				t.Fatalf("echange=%v garder=%v : %v", echange, garder, err)
			}
			r.echanger(0, nil)
			r.pareils()
			if e := element(t, r.serveur, "Autre"); e.ID != b || e.Description != "NOUVEAU" {
				t.Fatalf("écrasé : %+v", e)
			}
			if garder {
				if e := element(t, r.serveur, "Refusee"); e.ID != a || e.Description != "ANCIEN" {
					t.Fatalf("pas repris : %+v", e)
				}
			}
		}
	}
}

// Une autre copie libère et reprend un numéro que le conflit d'ici cite : ce qui le porte désormais
// n'est pas touché.
func TestNumeroReprisAilleurs(t *testing.T) {
	for _, garder := range []bool{true, false} {
		r := nouveauReseau(t, essaiPack)
		r.inscrire()
		r.inscrire()
		id := creerElement(t, r.copies[0], voieEssai("A", "v0", ""))
		r.echanger(0, nil)
		r.echanger(1, nil)
		modifier := func(s *Store, texte string) {
			t.Helper()
			if _, err := s.ModifierElement(id, []byte(voieEssai("A", texte, "")), "mj"); err != nil {
				t.Fatal(err)
			}
		}
		modifier(r.serveur, "du serveur")
		modifier(r.copies[1], "MON TEXTE")
		r.echanger(1, nil)
		r.echanger(0, nil)
		if err := r.copies[0].SupprimerElement(id, "mj"); err != nil {
			t.Fatal(err)
		}
		if n := creerElement(t, r.copies[0], voieEssai("Autre", "NOUVEAU", "")); n != id {
			t.Fatalf("le scénario suppose le numéro repris : %d et %d", n, id)
		}
		r.echanger(0, nil)
		r.echanger(1, nil)
		c := unConflit(t, r.copies[1])
		if err := r.copies[1].ResoudreConflit(c.ID, garder, "mj"); err != nil {
			t.Fatalf("garder=%v : %v", garder, err)
		}
		r.echanger(1, nil)
		r.echanger(0, nil)
		r.pareils()
		if e := element(t, r.serveur, "Autre"); e.ID != id || e.Description != "NOUVEAU" {
			t.Fatalf("garder=%v, écrasé : %+v", garder, e)
		}
		if garder {
			if e := element(t, r.serveur, "A"); e.ID == id || e.Description != "MON TEXTE" {
				t.Fatalf("pas repris : %+v", e)
			}
		}
	}
}

// Le conflit d'un doublon porte le texte de la copie : supprimer ou réécrire son jumeau pendant
// l'échange ne le fait pas perdre.
func TestDoublonPendantResteSignale(t *testing.T) {
	for _, supprimer := range []bool{true, false} {
		r := nouveauReseau(t, essaiPack)
		id := creerElement(t, r.serveur, voieEssai("A", "v0", ""))
		r.inscrire()
		if _, err := r.serveur.ModifierElement(id, []byte(voieEssai("B", "srv", "")), "mj"); err != nil {
			t.Fatal(err)
		}
		creerElement(t, r.copies[0], voieEssai("B", "MON TEXTE", ""))
		r.echanger(0, func() {
			var err error
			if supprimer {
				err = r.copies[0].SupprimerElement(id, "mj")
			} else {
				_, err = r.copies[0].ModifierElement(id, []byte(voieEssai("A", "retouche", "")), "mj")
			}
			if err != nil {
				t.Fatal(err)
			}
		})
		r.echanger(0, nil)
		c, err := r.copies[0].Conflits()
		if err != nil {
			t.Fatal(err)
		}
		if b, _ := json.Marshal(c); !strings.Contains(string(b), "MON TEXTE") {
			t.Fatalf("supprimer=%v, texte perdu : %s", supprimer, b)
		}
	}
}

// Une valeur du serveur que la copie ne sait pas encore reprendre, puis retouchée ici : la retouche
// ne l'écrase pas sans rien dire.
func TestRetoucheDUneValeurRefusee(t *testing.T) {
	for _, pendant := range []bool{false, true} {
		for _, garder := range []bool{true, false} {
			var f Entite
			l := nouvelleLiaison(t, func(s *Store) { f = creer(t, s, "pnj", "Roussel", map[string]any{"statut": "vivant"}) })
			if _, err := l.serveur.db.Exec(`UPDATE entites SET data='{"statut":"envolé"}' WHERE id=?`, f.ID); err != nil {
				t.Fatal(err)
			}
			statut := func(s *Store, v string) {
				t.Helper()
				if _, err := s.Modifier(f.ID, Maj{Data: map[string]any{"statut": v}}, "mj"); err != nil {
					t.Fatal(err)
				}
			}
			de := func(s *Store) any { return lireFiche(t, s, f.ID).Data["statut"] }
			l.echanger()
			statut(l.copie, "mort")
			if pendant {
				statut(l.copie, "disparu")
			}
			l.echanger()
			l.echanger()
			if v := de(l.serveur); v != "envolé" {
				t.Fatalf("serveur écrasé : %v", v)
			}
			c := unConflit(t, l.copie)
			if err := l.copie.ResoudreConflit(c.ID, garder, "mj"); err != nil {
				t.Fatalf("garder=%v : %v", garder, err)
			}
			l.echanger()
			if n, err := l.copie.Conflits(); err != nil || len(n) != 0 {
				t.Fatalf("garder=%v : %v %+v", garder, err, n)
			}
			if garder && (de(l.serveur) != de(l.copie) || de(l.copie) == "envolé") {
				t.Fatalf("garder : serveur %v, copie %v", de(l.serveur), de(l.copie))
			}
			if !garder && de(l.serveur) != "envolé" {
				t.Fatalf("serveur : %v", de(l.serveur))
			}
		}
	}
}
