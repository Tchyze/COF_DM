package store

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/pack"
)

func fauxMonstre(nom, ref string, pv int) *fiches.Monstre {
	m := &fiches.Monstre{Nom: nom, Ref: ref, Pv: pv, Source: "maison", Valeurs: fiches.Table{}, Attaques: []fiches.Attaque{}, Tags: []string{}, Superieures: []string{}}
	if ref != "" {
		m.Source = "officiel"
	}
	return m
}

func monstresRanges(t *testing.T, s *Store) map[string]fiches.Monstre {
	t.Helper()
	l, err := s.ListerDocs("monstres")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]fiches.Monstre{}
	for _, d := range l {
		var m fiches.Monstre
		if err := json.Unmarshal(d.Data, &m); err != nil {
			t.Fatal(err)
		}
		out[m.Nom] = m
	}
	return out
}

// Un réimport reconnaît ce que le MJ a modifié ou renommé, ne l'écrase que s'il le demande, et ne double rien.
func TestImportMonstresModifies(t *testing.T) {
	s := ouvrir(t)
	importer := func(im Import) BilanImport {
		t.Helper()
		im.Auteur, im.Entier = "test", true
		b, err := s.Importer(im)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	jeu := func(pv int) []*fiches.Monstre {
		return []*fiches.Monstre{fauxMonstre("Loutre", "", pv), fauxMonstre("Rat", "", pv), fauxMonstre("Rat", "", pv+1), fauxMonstre("Héron", "h", pv)}
	}
	if b := importer(Import{Creatures: jeu(5)}).Monstres; b.Creees != 4 {
		t.Fatalf("premier import : %+v", b)
	}
	if b := importer(Import{Creatures: jeu(5)}).Monstres; b.Identiques != 4 || b.Creees != 0 {
		t.Fatalf("deux monstres du même nom se doublent : %+v", b)
	}
	// le MJ renomme et change la loutre, coche la case du héron, et ajoute le sien
	l, _ := s.ListerDocs("monstres")
	var loutre int64
	for _, d := range l {
		var m fiches.Monstre
		_ = json.Unmarshal(d.Data, &m)
		switch m.Nom {
		case "Loutre":
			m.Nom, m.Pv, loutre = "Loutre du bief", 30, d.ID
		case "Héron":
			m.Sbire = true
		default:
			continue
		}
		data, _ := json.Marshal(m)
		if _, err := s.MajDoc("monstres", d.ID, data, m.Nom, "test"); err != nil {
			t.Fatal(err)
		}
	}
	data, _ := json.Marshal(fauxMonstre("Bête du MJ", "", 1))
	if _, err := s.CreerDoc("monstres", data, "Bête du MJ", "test"); err != nil {
		t.Fatal(err)
	}
	b := importer(Import{Creatures: jeu(8), Essai: true}).Monstres
	if b.MisesAJour != 3 || len(b.Gardes) != 1 || b.Gardes[0].ID != loutre || b.Gardes[0].Incertain || len(b.Absents) != 1 || b.Absents[0].Nom != "Bête du MJ" {
		t.Fatalf("essai : %+v", b)
	}
	if m := monstresRanges(t, s); m["Héron"].Pv != 5 {
		t.Fatal("un essai a écrit")
	}
	importer(Import{Creatures: jeu(8)})
	m := monstresRanges(t, s)
	if len(m) != 4 || m["Loutre du bief"].Pv != 30 || m["Héron"].Pv != 8 || !m["Héron"].Sbire || m["Bête du MJ"].Pv != 1 {
		t.Fatalf("réimport : %+v", m)
	}
	// il demande la version du fichier
	b = importer(Import{Creatures: jeu(8), Remplacer: func(coll string, id int64) bool { return coll == "monstres" && id == loutre }}).Monstres
	if m = monstresRanges(t, s); b.Remplaces != 1 || m["Loutre"].Pv != 8 || len(m) != 4 {
		t.Fatalf("remplacée : %+v %+v", b, m)
	}
	// une fiche d'avant la marque : rien ne dit si elle a été modifiée
	if _, err := s.db.Exec(`UPDATE documents SET data=json_remove(data, '$.recu') WHERE coll='monstres'`); err != nil {
		t.Fatal(err)
	}
	b = importer(Import{Creatures: jeu(9)}).Monstres
	if len(b.Gardes) != 3 || !b.Gardes[0].Incertain || b.MisesAJour != 1 { // le héron, verrouillé, n'a pas pu l'être
		t.Fatalf("sans marque : %+v", b)
	}
}

// deuxFichiers : les règles et un extra, vérifiés ensemble.
func examiner(t *testing.T, installe *pack.Pack, fichiers ...string) *pack.Ensemble {
	t.Helper()
	var l []pack.Fichier
	for _, f := range fichiers {
		l = append(l, pack.Fichier{Data: []byte(f)})
	}
	e := pack.ExaminerAvec(l, installe)
	if e.Pack == nil {
		t.Fatalf("refusé : %s", pack.ResumeErreurs(e.Erreurs()))
	}
	return e
}

func extraEssai(cle, elements string) string {
	return `{"format":"cof-dm-pack","version":1,"cle":"essai","titre":"Essai","partie":"extra","extra":{"cle":"` + cle + `","nom":"Extra ` + cle + `"},
	 "parcours":{"elements":[` + elements + `]}}`
}

func TestImportExtras(t *testing.T) {
	s := ouvrir(t)
	mettre := func(im Import, fichiers ...string) BilanImport {
		t.Helper()
		e := examiner(t, s.Pack().Pack, fichiers...)
		im.Pack, im.SansRegles, im.Suite, im.Auteur = e.Pack, e.SansRegles, e.Suite, "test"
		b, err := s.Importer(im)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	marais := extraEssai("marais", `{"type":"voie","ref":"m-brume","nom":"Voie de la brume"},{"type":"voie","nom":"Voie du jonc"}`)
	mettre(Import{}, essaiPack)
	b := mettre(Import{}, marais).Elements
	if b.Nouveaux != 2 || len(b.Absents) != 0 {
		t.Fatalf("extra : %+v", b)
	}
	if e := element(t, s, "Voie du jonc"); e.Extra != "marais" || e.Recu == "" || s.Pack().Pack.Extra("marais") == nil {
		t.Fatalf("élément de l'extra : %+v", e)
	}
	// le MJ change une voie de l'extra : ni le type, ni sa provenance ne se saisissent
	jonc := element(t, s, "Voie du jonc")
	if _, err := s.ModifierElement(jonc.ID, []byte(`{"type":"voie","nom":"Voie du roseau","extra":"autre","recu":"x","description":"Ici."}`), "test"); err != nil {
		t.Fatal(err)
	}
	if e := element(t, s, "Voie du roseau"); e.Extra != "marais" || e.Recu != jonc.Recu {
		t.Fatalf("provenance saisie : %+v", e)
	}
	b = mettre(Import{}, strings.Replace(marais, `{"type":"voie","ref":"m-brume","nom":"Voie de la brume"},`, "", 1)).Elements
	if len(b.Gardes) != 1 || b.Gardes[0].Nom != "Voie du roseau" || len(b.Absents) != 1 || b.Absents[0].Nom != "Voie de la brume" || b.Nouveaux != 0 {
		t.Fatalf("réimport de l'extra : %+v", b)
	}
	// réimporter les règles garde l'extra ; un élément qu'un autre fichier a déjà n'est pas pris
	b = mettre(Import{}, essaiPack).Elements
	if b.Identiques != 4 || len(b.Absents) != 0 || element(t, s, "Voie du roseau").Extra != "marais" {
		t.Fatalf("réimport des règles : %+v", b)
	}
	b = mettre(Import{}, extraEssai("dunes", `{"type":"voie","ref":"m-brume","nom":"Voie de la brume"}`)).Elements
	if len(b.Ailleurs) != 1 || b.Ailleurs[0].Extra != "marais" || element(t, s, "Voie de la brume").Extra != "marais" {
		t.Fatalf("élément d'un autre extra : %+v", b)
	}
	// il demande la version du fichier : le nom revient
	b = mettre(Import{Remplacer: func(coll string, id int64) bool { return coll == CollParcours && id == jonc.ID }}, marais).Elements
	if e := element(t, s, "Voie du jonc"); b.Remplaces != 1 || e.ID != jonc.ID || e.Description != "" {
		t.Fatalf("rendu au fichier : %+v %+v", b, e)
	}
	n, err := s.RetirerExtra("marais", "test")
	if err != nil || n != 2 || s.Pack().Pack.Extra("marais") != nil || len(s.Pack().Pack.ElementsDe("marais")) != 0 || len(s.Pack().Pack.ElementsDe("")) != 4 {
		t.Fatalf("retrait : %d %v", n, err)
	}
	if _, err := s.RetirerExtra("marais", "test"); !errors.Is(err, ErrIntrouvable) {
		t.Fatalf("retrait d'un extra absent : %v", err)
	}
}

// Les extras et ce qui marque un import voyagent avec la synchronisation.
func TestExtrasSynchro(t *testing.T) {
	l := liaisonPack(t, essaiPack)
	e := examiner(t, l.serveur.Pack().Pack, extraEssai("marais", `{"type":"voie","nom":"Voie du jonc"}`))
	e.Pack.Extras[0].Exemples = []pack.Exemple{{Nom: "Un essai", Genre: pack.ExemplePJ, Origine: pack.OrigineLivre, PJ: &pack.PJExemple{}, Attendu: map[string]any{"ressource.vie.max": 9.0}}}
	e.Pack.Extras[0].ALaMain = []pack.ALaMain{{Titre: "La nuit", Texte: "Tout est plus dur."}}
	if _, err := l.copie.Importer(Import{Pack: e.Pack, SansRegles: true, Creatures: []*fiches.Monstre{fauxMonstre("Loutre", "", 3)}, Auteur: "mj"}); err != nil {
		t.Fatal(err)
	}
	l.echanger()
	l.memes()
	if x := l.serveur.Pack().Pack.Extras[0].ALaMain; len(x) != 1 || x[0].Titre != "La nuit" {
		t.Fatalf("règles à la main de l'extra : %+v", x)
	}
	if x := l.serveur.Pack().Pack.Extras[0].Exemples; len(x) != 1 || x[0].Attendu["ressource.vie.max"] != 9.0 {
		t.Fatalf("exemples de l'extra : %+v", x)
	}
	if x := element(t, l.serveur, "Voie du jonc"); x.Extra != "marais" || x.Recu == "" || monstresRanges(t, l.serveur)["Loutre"].Recu == "" {
		t.Fatalf("arrivé au serveur : %+v", x)
	}
	if _, err := l.serveur.RetirerExtra("marais", "mj"); err != nil {
		t.Fatal(err)
	}
	l.echanger()
	l.memes()
	if len(l.copie.Pack().Pack.Extras) != 0 {
		t.Fatal("extra retiré, encore sur la copie")
	}
}
