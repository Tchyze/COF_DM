package pack

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

const teteJeu = `"format":"cof-dm-pack","version":1,"cle":"berges","titre":"Berges"`

const reglesBerges = `{` + teteJeu + `,"partie":"regles","caracteristiques":[{"cle":"aplomb","nom":"Aplomb"}],
 "parcours":{"types":[{"cle":"guilde","nom":"Guilde"}],"elements":[{"type":"guilde","nom":"Passeur"}]}}`

func fichiersDe(l ...string) (out []Fichier) {
	for i, x := range l {
		out = append(out, Fichier{Nom: string(rune('a'+i)) + ".json", Data: []byte(x)})
	}
	return out
}

func extraDe(cle, suite string) string {
	return `{` + teteJeu + `,"partie":"extra","revision":"3","extra":{"cle":"` + cle + `","nom":"` + cle + `"}` + suite + `}`
}

// Chaque erreur se dit dans son fichier, au chemin qu'elle y a.
func TestExaminerSortes(t *testing.T) {
	gens := func(l string) string { return `,"parcours":{"elements":[` + l + `]}` }
	installe := Examiner(seulFichier([]byte(reglesBerges))).Pack
	for nom, x := range map[string]struct {
		installe *Pack
		fichiers []string
		ou, dit  string // « » : accepté
	}{
		"ordre libre":           {nil, []string{extraDe("ile", gens(`{"type":"guilde","nom":"Pêcheur"}`)), reglesBerges}, "", ""},
		"règles installées":     {installe, []string{extraDe("ile", gens(`{"type":"guilde","nom":"Pêcheur"}`))}, "", ""},
		"suite des règles":      {installe, []string{`{` + teteJeu + `,"partie":"elements"` + gens(`{"type":"guilde","nom":"Pêcheur"}`) + `}`}, "", ""},
		"extra en morceaux":     {installe, []string{extraDe("ile", gens(`{"type":"guilde","nom":"A"}`)), extraDe("ile", gens(`{"type":"guilde","nom":"B"}`))}, "", ""},
		"sans règles":           {nil, []string{extraDe("ile", "")}, "a.json ", "manque le fichier des règles"},
		"autre jeu":             {installe, []string{strings.Replace(extraDe("ile", ""), `"berges"`, `"dunes"`, 1)}, "a.json cle", "autre jeu"},
		"clé inconnue":          {installe, []string{extraDe("cap", ""), extraDe("ile", gens(`{"type":"guilde","nom":"A"},{"type":"gilde","nom":"B"}`))}, "b.json parcours.elements.1.type", "gilde"},
		"monstre dans un extra": {installe, []string{extraDe("ile", `,"monstres":[]`)}, "a.json monstres", "jamais de monstre"},
		"règle dans un extra":   {installe, []string{extraDe("ile", `,"champs":[]`)}, "a.json champs", "règle nouvelle"},
		"type dans un extra":    {installe, []string{extraDe("ile", `,"parcours":{"types":[]}`)}, "a.json parcours.types", "règle nouvelle"},
		"extra sans clé":        {installe, []string{`{` + teteJeu + `,"partie":"extra"}`}, "a.json extra", "sa clé et son nom"},
		"clé d'extra fausse":    {installe, []string{extraDe("Île", "")}, "a.json extra.cle", "clé attendue"},
		"révision d'extra":      {installe, []string{strings.Replace(extraDe("ile", ""), `"revision":"3"`, `"revision":[3]`, 1)}, "a.json revision", "texte attendu"},
		"nom qui change":        {installe, []string{extraDe("ile", ""), strings.Replace(extraDe("ile", ""), `"nom":"ile"`, `"nom":"cap"`, 1)}, "b.json extra.nom", "même nom"},
		"en double entre deux":  {installe, []string{extraDe("ile", gens(`{"type":"guilde","nom":"A"}`)), extraDe("cap", gens(`{"type":"guilde","nom":"A"}`))}, "b.json parcours.elements.0", "en double"},
		"règle au bestiaire":    {installe, []string{`{` + teteJeu + `,"partie":"bestiaire","champs":[]}`}, "a.json champs", "que « monstres »"},
		"section suivie":        {nil, []string{reglesBerges, `{` + teteJeu + `,"caracteristiques":[{"cle":"fougue","nom":"Fougue"}],"parcours":{"types":[{"cle":"rive","nom":"Rive"}]}}`}, "", ""},
		"suite fautive":         {nil, []string{reglesBerges, `{` + teteJeu + `,"caracteristiques":[{"cle":"aplomb","nom":"Aplomb"}]}`}, "b.json caracteristiques.0.cle", "en double"},
		"élément d'un inconnu":  {nil, []string{strings.Replace(reglesBerges, `"nom":"Passeur"`, `"nom":"Passeur","extra":"ile"`, 1)}, "a.json parcours.elements.0.extra", "extra inconnu"},
	} {
		e := ExaminerAvec(append(fichiersDe(x.fichiers...), Fichier{Nom: "z.json", Data: []byte(`{` + teteJeu + `,"partie":"bestiaire"}`)}), x.installe)
		l := e.Erreurs()
		if x.dit == "" {
			if e.Pack == nil || e.SansRegles != (x.installe != nil) {
				t.Errorf("%s : %v", nom, ResumeErreurs(l))
			}
			continue
		}
		if len(l) != 1 || !strings.Contains(l[0].Msg, x.dit) || nom != "sans règles" && l[0].Fichier+" "+l[0].Chemin != x.ou {
			t.Errorf("%s : %v", nom, ResumeErreurs(l))
		}
	}
	e := ExaminerAvec(fichiersDe(extraDe("ile", gens(`{"type":"guilde","nom":"Pêcheur","recu":"faux","id":7}`))), installe)
	if x := e.Pack.Elements(); len(x) != 1 || x[0].Extra != "ile" || x[0].Recu != "" || x[0].ID != 0 || e.Pack.Extra("ile").Revision != "3" {
		t.Errorf("élément de l'extra : %+v", x)
	}
}

// Une empreinte ne change ni avec un champ vide, ni avec ce qui tient à l'univers.
func TestEmpreinte(t *testing.T) {
	a := Element{Type: "voie", Nom: "A", Rangs: []Rang{{Nom: "R"}, {}}}
	b := a
	b.ID, b.Recu, b.Extra, b.Liens = 4, "x", "e", []string{}
	if a.empreinte() != b.empreinte() {
		t.Error("empreintes différentes")
	}
	b.Nom = "B"
	if a.empreinte() == b.empreinte() {
		t.Error("même empreinte pour deux noms")
	}
}

// Un pack coupé en deux fichiers rend le même que d'un bloc.
func TestExaminerMorceaux(t *testing.T) {
	data, err := os.ReadFile("testdata/facon-cof.json")
	if err != nil {
		t.Fatal(err)
	}
	entier := Examiner(seulFichier(data))
	if entier.Pack == nil {
		t.Fatal(ResumeErreurs(entier.Erreurs()))
	}
	p := *entier.Pack
	suite := &Pack{Format: p.Format, Version: p.Version, Cle: p.Cle, Titre: p.Titre, Champs: p.Champs[1:], Derivees: p.Derivees}
	p.Champs, p.Derivees = p.Champs[:1], nil
	x, _ := p.Exporter()
	y, _ := suite.Exporter()
	e := Examiner(fichiersDe(string(x), string(y)))
	if e.Pack == nil || !reflect.DeepEqual(e.Pack, entier.Pack) {
		t.Errorf("morceaux : %v", ResumeErreurs(e.Erreurs()))
	}
}
