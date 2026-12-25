package pack

import (
	"encoding/json"
	"strings"
	"testing"
)

// Un objet du catalogue ne cite que ce que le pack déclare, et porte ce qu'une ligne d'inventaire sait porter.
func TestCatalogueFautes(t *testing.T) {
	for objet, attendu := range map[string]string{
		`{"nom":"O","prix":{"liard":2}}`:                                                                     "monnaie « liard » inconnu",
		`{"nom":"O","prix":{"ecu":-1}}`:                                                                      "un nombre entier",
		`{"nom":"O","emplacement":"tete"}`:                                                                   "emplacement « tete » inconnu",
		`{"nom":"O","emplacement":"patte","bonus":[{"cible":"v.rien","valeur":1}]}`:                          "valeur dérivée « rien »",
		`{"nom":"O","emplacement":"patte","bonus":[{"cible":"v.defense","valeur":21}]}`:                      "de -20 à +20",
		`{"nom":"O","emplacement":"patte","bonus":[{"cible":"degats","valeur":1}]}`:                          "bonus_dm",
		`{"nom":"O","bonus":[{"cible":"v.defense","valeur":1}]}`:                                             "demande un emplacement",
		`{"nom":"O","arme":{"type":"contact","dm":"1d6"}}`:                                                   "demande un emplacement",
		`{"nom":"O","emplacement":"patte","arme":{"type":"fronde","dm":"1d6"}}`:                              "attaque « fronde » inconnu",
		`{"nom":"O","emplacement":"patte","arme":{"type":"contact","dm":"beaucoup"}}`:                        "arme.dm",
		`{"nom":"O","emplacement":"patte","arme":{"type":"contact","dm":"1dzut"}}`:                           "arme.dm",
		`{"nom":"O","emplacement":"patte","arme":{"type":"contact","dm":"1d6","valeurs_arme":{"poids":1}}}`:  "valeur d'arme « poids »",
		`{"nom":"O","emplacement":"patte","arme":{"type":"contact","dm":"1d6","valeurs_arme":{"legere":2}}}`: "case à cocher",
		`{"nom":"O","emplacement":"patte","arme":{"type":"contact","dm":"1d6","tables":{"zut":"eclats"}}}`:   "palier « zut »",
		`{"nom":"O","emplacement":"patte","arme":{"type":"contact","dm":"1d6","type_degats":"feu"}}`:         "type de dégâts « feu »",
		`{"nom":"O","utilisation":{"effet":{"immediat":[{"cible":"mana","formule":"3"}]}}}`:                  "ressource « mana »",
		`{"nom":"O","utilisation":{"effet":{"bonus":[{"cible":"v.defense","valeur":1}]}}}`:                   "une durée est attendue",
		`{"nom":"O","utilisation":{"conso":"charges","charges":{"max":3,"recharge":"repos:nuit"}}}`:          "repos « nuit »",
		`{"nom":"O","description":"` + strings.Repeat("a", DescriptionMax+1) + `"}`:                          "une phrase suffit",
		`{"nom":"O","poids":3}`: "champ inconnu",
	} {
		seul := modifier(t, "equipement", []any{jsonDe(t, objet)})
		if _, err := Lire(seul); err == nil || !strings.Contains(err.Error(), attendu) {
			t.Errorf("%s : « %v », %q attendu", objet, err, attendu)
		}
		if e := Examiner(seulFichier(seul)); e.Pack != nil || !strings.Contains(ResumeErreurs(e.Erreurs()), attendu) || !strings.HasPrefix(e.Erreurs()[0].Chemin, "equipement.0") {
			t.Errorf("%s : relevé « %v »", objet, ResumeErreurs(e.Erreurs()))
		}
	}
	// ce qui dépend d'une autre faute se tait
	e := Examiner(seulFichier([]byte(strings.Replace(string(brumes(t)), `"cle": "ecu"`, `"cle": ["ecu"]`, 1))))
	for _, x := range e.Erreurs() {
		if strings.HasPrefix(x.Chemin, "equipement") {
			t.Errorf("erreur dérivée : %v", x)
		}
	}
}

func jsonDe(t *testing.T, s string) (v any) {
	t.Helper()
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// Réimporter met à jour par référence ou par nom, garde les absents, et refuse des règles qu'un objet gardé
// ne suit plus.
func TestCatalogueFusion(t *testing.T) {
	p, err := Lire(brumes(t))
	if err != nil {
		t.Fatal(err)
	}
	n, err := Lire(modifier(t, "equipement", []any{jsonDe(t, `{"ref":"e-gaffe","nom":"Grande gaffe"}`), jsonDe(t, `{"nom":"Corde"}`)}))
	if err != nil {
		t.Fatal(err)
	}
	b, err := p.FusionnerAvec(n, Fusion{})
	if err != nil {
		t.Fatal(err)
	}
	if x := b.Equipement; x.Recus != 3 || x.Nouveaux != 1 || x.MisAJour != 1 || x.Identiques != 1 || len(x.Absents) != 1 || x.Absents[0] != "Tisane de veille" {
		t.Fatalf("bilan : %+v", x)
	}
	if len(p.Equipement) != 3 || p.Equipement[0].Nom != "Grande gaffe" || p.Equipement[0].Arme != nil || len(p.Extras[0].Equipement) != 1 {
		t.Fatalf("catalogue : %+v", p.Equipement)
	}
	// sans la jauge que rend la tisane : elle est citée, rien ne change
	m, err := Lire([]byte(`{"format":"cof-dm-pack","version":1,"cle":"brumes","titre":"B"}`))
	if err != nil {
		t.Fatal(err)
	}
	avant := len(p.Equipement)
	if _, err := p.SansElements().FusionnerAvec(m, Fusion{}); err == nil || !strings.Contains(err.Error(), "objet « Tisane de veille »") || !strings.Contains(err.Error(), "objet « Bottes de vase »") || len(p.Equipement) != avant {
		t.Fatalf("règles sans la jauge : %v", err)
	}
	q, nom := p.RetirerObjet("marais", "nom:bottes de vase")
	if q == nil || nom != "Bottes de vase" || len(q.Extras[0].Equipement) != 0 || len(p.Extras[0].Equipement) != 1 {
		t.Fatal("retrait d'un objet d'un extra")
	}
	if q, _ := p.RetirerObjet("", "nom:bottes de vase"); q != nil {
		t.Fatal("retiré du mauvais catalogue")
	}
}
