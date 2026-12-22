package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/pack"
)

// liaisonPack : un serveur et sa copie, avec le même pack essai, dont les états sont donnés.
func liaisonPack(t *testing.T, p string) *liaison {
	t.Helper()
	return nouvelleLiaison(t, func(s *Store) {
		if _, err := s.ImporterPack(lirePack(t, p), false, "test"); err != nil {
			t.Fatal(err)
		}
	})
}

// memes vérifie que les deux côtés ont la même bibliothèque, lisible.
func (l *liaison) memes() {
	l.t.Helper()
	a, b := l.serveur.Pack(), l.copie.Pack()
	if a.Err != nil || b.Err != nil {
		l.t.Fatalf("pack illisible : %v / %v", a.Err, b.Err)
	}
	x, _ := json.Marshal(a.Pack)
	y, _ := json.Marshal(b.Pack)
	if string(x) != string(y) {
		l.t.Fatalf("serveur et copie diffèrent :\n%s\n%s", x, y)
	}
}

func creerElement(t *testing.T, s *Store, data string) int64 {
	t.Helper()
	id, _, err := s.CreerElement([]byte(data), "test")
	if err != nil {
		t.Fatal(err)
	}
	return id
}

const essaiEtats = `{"format":"cof-dm-pack","version":1,"cle":"essai","titre":"Essai",
	"caracteristiques":[{"cle":"for","nom":"For","mod":"div(valeur - 10, 2)"},{"cle":"dex","nom":"Dex","mod":"div(valeur - 10, 2)"},
	 {"cle":"con","nom":"Con","mod":"div(valeur - 10, 2)"},{"cle":"int","nom":"Int","mod":"div(valeur - 10, 2)"},
	 {"cle":"sag","nom":"Sag","mod":"div(valeur - 10, 2)"},{"cle":"cha","nom":"Cha","mod":"div(valeur - 10, 2)"}],
	"attaques":[{"nom":"C","cle":"contact","jet":"attaque","bonus":"v.att_contact"},{"nom":"D","cle":"distance","jet":"attaque","bonus":"v.att_distance"},
	 {"nom":"M","cle":"magie","jet":"attaque","bonus":"v.att_magie"}],
	"jets":[{"cle":"attaque","des":[{"nombre":"1","faces":"20"}],"modificateur":"bonus","seuil":"defense",
	 "paliers":[{"cle":"touche","si":"reussi","reussite":true,"rang":1},{"cle":"rate","si":"true","reussite":false,"rang":0}]}],
	"ressources":[{"cle":"pv","nom":"PV","role":"vie","max_saisi":true},{"cle":"pm","nom":"PM","max_saisi":true},
	 {"cle":"pc","nom":"PC","max_saisi":true},{"cle":"pr","nom":"PR","max_saisi":true}],
	"champs":[{"cle":"carac_magie","nom":"Magie","genre":"carac"}],
	"derivees":[{"cle":"defense","nom":"DEF","formule":"mod.dex"},{"cle":"initiative","nom":"Init","formule":"carac.dex"},
	 {"cle":"att_contact","nom":"C","formule":"niveau + mod.for"},{"cle":"att_distance","nom":"D","formule":"niveau + mod.dex"},
	 {"cle":"att_magie","nom":"M","si":"champ.carac_magie != ''","formule":"niveau + mod_de(champ.carac_magie)"}],
	"combat":{"etats":[ETATS]},
	"parcours":{"types":[{"cle":"voie","nom":"Voie","rang_max":5,"plusieurs":true}]}}`

func avecEtats(etats string) string { return strings.Replace(essaiEtats, "ETATS", etats, 1) }

const (
	brume     = `{"cle":"brume","nom":"Brume"}`
	givre     = `{"cle":"givre","nom":"Givre"}`
	voieBrume = `{"type":"voie","nom":"Voie des brumes","rangs":[{"nom":"Voile","action":{"genre":"etat","etat":"brume"}}]}`
	voieNeuve = `{"type":"voie","nom":"Voie neuve","description":"CÔTÉ"}`
)

// La copie voit ce que l'échange apporte, même si son pack était déjà lu.
func TestPackSynchroRelu(t *testing.T) {
	l := liaisonPack(t, essaiPack)
	id := creerElement(t, l.serveur, `{"type":"voie","nom":"Voie ajoutée"}`)
	l.echanger()
	l.memes()
	if _, err := l.serveur.ModifierElement(id, []byte(`{"type":"voie","nom":"Voie ajoutée","description":"Revue."}`), "mj"); err != nil {
		t.Fatal(err)
	}
	if n := compter(t, l.copie)["voie"]; n != 3 {
		t.Fatalf("avant : %d", n)
	}
	l.echanger()
	if e := element(t, l.copie, "Voie ajoutée"); e.Description != "Revue." {
		t.Fatalf("copie : %+v", e)
	}
}

// Le même élément créé des deux côtés : un seul reste, et s'ils diffèrent le MJ choisit.
func TestPackSynchroDoublon(t *testing.T) {
	for _, identiques := range []bool{true, false} {
		l := liaisonPack(t, essaiPack)
		ici := strings.Replace(voieNeuve, "CÔTÉ", "serveur", 1)
		la := ici
		if !identiques {
			la = strings.Replace(voieNeuve, "CÔTÉ", "copie", 1)
		}
		garde := creerElement(t, l.serveur, ici)
		creerElement(t, l.copie, la)
		l.echanger()
		l.stable()
		l.memes()
		if e := element(t, l.serveur, "Voie neuve"); e.ID != garde || e.Description != "serveur" || compter(t, l.copie)["voie"] != 3 {
			t.Fatalf("identiques=%v : %+v %v", identiques, e, compter(t, l.copie))
		}
		c, _ := l.copie.Conflits()
		if identiques {
			if len(c) != 0 {
				t.Fatalf("conflit pour deux éléments identiques : %+v", c)
			}
			continue
		}
		if len(c) != 1 || !strings.Contains(c[0].Raison, "Voie neuve") || !strings.Contains(string(c[0].Local), "copie") {
			t.Fatalf("conflit : %+v", c)
		}
		if err := l.copie.ResoudreConflit(c[0].ID, true, "mj"); err != nil {
			t.Fatal(err)
		}
		l.echanger()
		l.stable()
		l.memes()
		if e := element(t, l.serveur, "Voie neuve"); e.Description != "copie" || e.ID != garde {
			t.Fatalf("valeur de la copie : %+v", e)
		}
		// la bibliothèque reste modifiable
		creerElement(t, l.serveur, `{"type":"voie","nom":"Encore une"}`)
		creerElement(t, l.copie, `{"type":"voie","nom":"Une autre"}`)
	}
}

// Un pack ou un élément reçu qui rendrait la bibliothèque illisible devient un conflit, et les deux
// côtés restent utilisables et identiques.
func TestPackSynchroIncompatible(t *testing.T) {
	verifier := func(l *liaison, nom string) []Conflit {
		t.Helper()
		l.echanger()
		c, _ := l.copie.Conflits()
		l.echanger()
		l.memes()
		if len(c) == 0 {
			t.Fatalf("%s : aucun conflit visible", nom)
		}
		creerElement(t, l.serveur, `{"type":"voie","nom":"Après serveur"}`)
		creerElement(t, l.copie, `{"type":"voie","nom":"Après copie"}`)
		l.echanger()
		l.stable()
		l.memes()
		return c
	}
	// la copie retire un état qu'un élément du serveur emploie
	l := liaisonPack(t, avecEtats(brume))
	if _, err := l.copie.ImporterPack(lirePack(t, avecEtats(givre)), false, "marion"); err != nil {
		t.Fatal(err)
	}
	creerElement(t, l.serveur, voieBrume)
	verifier(l, "pack de la copie")
	if l.serveur.Pack().Combat.Etats[0].Nom != "Brume" || compter(t, l.copie)["voie"] != 3 {
		t.Fatalf("pack : %+v %v", l.serveur.Pack().Combat.Etats, compter(t, l.copie))
	}

	// le serveur retire un état qu'un élément neuf de la copie emploie
	l = liaisonPack(t, avecEtats(brume))
	if _, err := l.serveur.ImporterPack(lirePack(t, avecEtats(givre)), false, "mj"); err != nil {
		t.Fatal(err)
	}
	creerElement(t, l.copie, voieBrume)
	c := verifier(l, "élément de la copie")
	if l.serveur.Pack().Combat.Etats[0].Nom != "Givre" || compter(t, l.copie)["voie"] != 2 || !strings.Contains(c[0].Raison, "Voie des brumes") && !strings.Contains(string(c[0].Local), "Voie des brumes") {
		t.Fatalf("pack : %v, %+v", compter(t, l.copie), c)
	}

	// le pack et l'élément qui l'emploie, envoyés ensemble, passent
	l = liaisonPack(t, avecEtats(brume))
	if _, err := l.copie.ImporterPack(lirePack(t, avecEtats(brume+","+givre)), false, "marion"); err != nil {
		t.Fatal(err)
	}
	creerElement(t, l.copie, strings.ReplaceAll(voieBrume, `"etat":"brume"`, `"etat":"givre"`))
	l.echanger()
	l.stable()
	l.memes()
	if c, _ := l.copie.Conflits(); len(c) != 0 {
		t.Fatalf("conflits : %+v", c)
	}
}

// Les plafonds ne se dépassent pas en additionnant les deux côtés.
func TestPackSynchroPlafond(t *testing.T) {
	p := lirePack(t, essaiPack)
	p.Parcours.Elements = nil
	for i := range pack.ElementsMax - 1 {
		p.Parcours.Elements = append(p.Parcours.Elements, pack.Element{Type: "voie", Nom: fmt.Sprintf("Voie %d", i)})
	}
	l := nouvelleLiaison(t, func(s *Store) {
		if _, err := s.ImporterPack(p, false, "test"); err != nil {
			t.Fatal(err)
		}
	})
	creerElement(t, l.serveur, `{"type":"voie","nom":"La dernière"}`)
	creerElement(t, l.copie, `{"type":"voie","nom":"Celle de trop"}`)
	l.echanger()
	c, _ := l.copie.Conflits()
	l.echanger()
	l.memes()
	if n := compter(t, l.serveur)["voie"]; n != pack.ElementsMax || len(c) != 1 {
		t.Fatalf("%d voies, conflits %+v", n, c)
	}
}

// Le retrait du pack se confirme quand l'univers s'en sert, dans la même transaction.
func TestViderPackConfirme(t *testing.T) {
	s := ouvrir(t)
	if _, err := s.ImporterPack(lirePack(t, essaiPack), false, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO documents (id, coll, data, cree, modifie) VALUES (900,'monstres','{}',0,0)`); err != nil {
		t.Fatal(err)
	}
	var r *ErrRetraitPack
	if err := s.ViderPack(false, "test"); !errors.As(err, &r) || s.Pack().Pack == nil {
		t.Fatalf("sans confirmer : %v", err)
	}
	if err := s.ViderPack(true, "test"); err != nil || s.Pack().Pack != nil {
		t.Fatalf("confirmé : %v", err)
	}
}

// Un pack rangé illisible ne se remplace pas sans confirmer ; au même système, les éléments restent.
func TestPackIllisibleRemplace(t *testing.T) {
	for cle, restent := range map[string]int{"essai": 2, "autre": 0} {
		s := ouvrir(t)
		if _, err := s.ImporterPack(lirePack(t, essaiPack), false, "test"); err != nil {
			t.Fatal(err)
		}
		if err := s.SetMeta(MetaPack, `{"format":"cof-dm-pack","cle":"`+cle+`","inconnu":1}`); err != nil {
			t.Fatal(err)
		}
		s.oublierPack()
		n := lirePack(t, essaiPack)
		n.Parcours.Elements = nil
		var c *ErrChangementSysteme
		if _, err := s.ImporterPack(n, false, "test"); !errors.As(err, &c) {
			t.Fatalf("%s, sans confirmer : %v", cle, err)
		}
		if _, err := s.ImporterPack(n, true, "test"); err != nil {
			t.Fatalf("%s : %v", cle, err)
		}
		if got := compter(t, s)["voie"]; got != restent {
			t.Fatalf("%s : %d voies", cle, got)
		}
	}
}

// Un système que l'application ne sait pas jouer est refusé avant toute demande de confirmation.
func TestPackSystemeNonJoue(t *testing.T) {
	s := ouvrir(t)
	if _, err := s.ImporterPack(lirePack(t, essaiPack), false, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO documents (id, coll, data, cree, modifie) VALUES (900,'monstres','{}',0,0)`); err != nil {
		t.Fatal(err)
	}
	n := lirePack(t, `{"format":"cof-dm-pack","version":1,"cle":"astre","titre":"Astre",
		"caracteristiques":[{"cle":"orbe","nom":"Orbe","mod":"valeur"}]}`)
	_, err := s.ImporterPack(n, false, "test")
	var v ErrValidation
	if !errors.As(err, &v) || !strings.HasPrefix(v.Msg, "COF DM ne sait pas encore jouer ce système. caracteristiques : ") || strings.Contains(v.Msg, "famille") {
		t.Fatalf("refus : %v", err)
	}
}

// La formule d'un bonus refusée se dit simplement.
func TestPackFormuleRefusee(t *testing.T) {
	s := ouvrir(t)
	if _, err := s.ImporterPack(lirePack(t, avecEtats(brume)), false, "test"); err != nil {
		t.Fatal(err)
	}
	_, _, err := s.CreerElement([]byte(`{"type":"voie","nom":"Voie carrée","rangs":[{"nom":"Carré","bonus":[{"cible":"v.defense","valeur":"rang * rang"}]}]}`), "test")
	if err == nil || !strings.Contains(err.Error(), "nombre × rang") || strings.Contains(err.Error(), "famille") || strings.Contains(err.Error(), "ce système") {
		t.Fatalf("refus : %v", err)
	}
}

// Changer la référence d'une voie suit les feuilles et les liens.
func TestPackRefSuit(t *testing.T) {
	s := ouvrir(t)
	if _, err := s.ImporterPack(lirePack(t, essaiPack), false, "test"); err != nil {
		t.Fatal(err)
	}
	gue := element(t, s, "Voie du gué")
	lien := creerElement(t, s, `{"type":"voie","nom":"Voie liée","liens":["voie:essai-gue"]}`)
	pj := creer(t, s, "pj", "Aldric", nil)
	if _, err := s.db.Exec(`INSERT INTO feuilles (entite, data, modifie) VALUES (?, ?, 0)`, pj.ID,
		`{"voies":[{"nom":"Voie du gué","ref":"essai-gue","rang":2}]}`); err != nil {
		t.Fatal(err)
	}
	gue.Ref, gue.ID = "essai-gue-2", 0
	data, _ := json.Marshal(gue)
	id := element(t, s, "Voie du gué").ID
	if _, err := s.ModifierElement(id, data, "test"); err != nil {
		t.Fatal(err)
	}
	var feuille string
	if err := s.db.QueryRow(`SELECT data FROM feuilles WHERE entite=?`, pj.ID).Scan(&feuille); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(feuille, `"ref":"essai-gue-2"`) {
		t.Fatalf("feuille : %s", feuille)
	}
	if e := element(t, s, "Voie liée"); e.ID != lien || e.Liens[0] != "voie:essai-gue-2" {
		t.Fatalf("lien : %+v", e)
	}
}
