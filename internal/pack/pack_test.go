package pack

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/formules"
)

func brumes(t testing.TB) []byte {
	data, err := os.ReadFile("testdata/brumes.json")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func lu(t testing.TB) *Pack {
	p, err := Lire(brumes(t))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLirePackComplet(t *testing.T) {
	p := lu(t)
	// Toutes les sections du pack d'exemple sont remplies.
	val := reflect.ValueOf(*p)
	for i := range val.NumField() {
		if val.Field(i).IsZero() {
			t.Errorf("section %s absente du pack d'exemple", val.Type().Field(i).Name)
		}
	}
	prog, err := p.Compiler()
	if err != nil {
		t.Fatal(err)
	}
	if prog.Formule("derivees.0.formule") == nil || prog.Formule("jets.0.paliers.1.si") == nil {
		t.Error("formules compilées introuvables")
	}
	rang := func(n string) int { return slices.Index(prog.Ordre, n) }
	if rang("v.defense") < rang("mod.agilite") || rang("v.initiative") < rang("v.defense") {
		t.Errorf("ordre de calcul : %v", prog.Ordre)
	}
	if got := p.Problemes(); len(got) != 0 {
		t.Errorf("problèmes : %v", got)
	}
	if len(p.LesEmplacements()) != 2 || CleEmplacement(p.LesEmplacements(), "deux pattes") != "deux_pattes" {
		t.Error("emplacements")
	}
	if e := p.Rencontre.Evaluer(DemandeRencontre{Groupes: []GroupeRencontre{{Nom: "Rôdeur", Nc: 1, Qte: 1}}, NiveauPj: 1}); e.Cle != "douce" {
		t.Errorf("rencontre : %+v", e)
	}
}

func TestAllerRetour(t *testing.T) {
	for _, p := range []*Pack{lu(t), Vide()} {
		data, err := p.Exporter()
		if err != nil {
			t.Fatal(err)
		}
		q, err := Lire(data)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(p, q) {
			t.Errorf("aller-retour différent :\n%s", data)
		}
	}
}

// Les blocs de jets de l'ADR sont lus tels quels.
func TestJetsDeLADR(t *testing.T) {
	adr, err := os.ReadFile("../../docs/adr/0001-pack-systeme.md")
	if err != nil {
		t.Skip(err)
	}
	blocs := regexp.MustCompile("(?s)```json\n(.*?)\n```").FindAllStringSubmatch(string(adr), -1)
	var jets []string
	for _, b := range blocs {
		jets = append(jets, b[1])
	}
	if len(jets) != 5 {
		t.Fatalf("%d jets dans l'ADR", len(jets))
	}
	data := fmt.Sprintf(`{"format":"cof-dm-pack","version":1,"cle":"a","titre":"A","jets":[%s]}`, strings.Join(jets, ","))
	if _, err := Lire([]byte(data)); err != nil {
		t.Fatal(err)
	}
}

// modifier rend le pack d'exemple après avoir changé la valeur du chemin ; une clé absente est
// ajoutée à son objet.
func modifier(t *testing.T, chemin string, valeur any) []byte {
	var racine any
	if err := json.Unmarshal(brumes(t), &racine); err != nil {
		t.Fatal(err)
	}
	parties := strings.Split(chemin, ".")
	n := racine
	for i, k := range parties {
		dernier := i == len(parties)-1
		switch x := n.(type) {
		case map[string]any:
			if dernier {
				x[k] = valeur
				continue
			}
			n = x[k]
		case []any:
			var j int
			fmt.Sscan(k, &j)
			if dernier {
				x[j] = valeur
				continue
			}
			n = x[j]
		default:
			t.Fatalf("chemin %s introuvable", chemin)
		}
	}
	data, err := json.Marshal(racine)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestPacksRefuses(t *testing.T) {
	trop := make([]any, ClesMax+1)
	for i := range trop {
		trop[i] = map[string]any{"cle": fmt.Sprintf("m%d", i), "nom": "M", "vaut": 1}
	}
	cas := []struct {
		chemin string
		valeur any
		attend string // chemin de l'erreur ; vide : celui modifié
	}{
		{"format", "cof-dm-regles", ""},
		{"version", 2, ""},
		{"cle", "Pas Bon", ""},
		{"titre", "", ""},
		{"inconnu", 1, ""},
		{"caracteristiques.0.inconnu", 1, ""},
		{"caracteristiques.0.min", 1.5, ""},
		{"caracteristiques.0.min", "1", ""},
		{"termes.autre", "x", ""},
		{"listes", map[string]any{"autres": []any{}}, "listes.autres"},
		{"caracteristiques.1.cle", "vigueur", ""},
		{"caracteristiques.0.mod", "carac.vigueur", ""},
		{"ressources.1.role", "vie", ""},
		{"ressources.1.max_saisi", true, "ressources.1.max"},
		{"ressources.1.max", "ressource.sang_froid.max + 1", ""},
		{"competences.0.carac", "chance", ""},
		{"competences.0.base", "comp.guet", ""},
		{"champs.0.genre", "image", ""},
		{"champs.2.defaut", "zéro", ""},
		{"champs.2.defaut", []any{1}, ""},
		{"derivees.2.formule", "niveau +", ""},
		{"derivees.2.formule", "total", ""},
		{"derivees.2.formule", "niveau > 1", ""},
		{"derivees.2.formule", "combien(1)", ""},
		{"derivees.3.si", "niveau", ""},
		{"derivees.0.formule", "v.initiative", ""},
		{"derivees.0.si", "v.initiative > 0", "derivees.0.formule"},
		{"attaques.0.jet", "inexistant", ""},
		{"jets.0.sens", "autour", ""},
		{"jets.0.des", []any{}, ""},
		{"jets.0.des.0.faces", "1", ""},
		{"jets.0.des.0.nombre", "total", ""},
		{"jets.0.paliers.0.si", "nat", ""},
		{"jets.0.variantes.0.des.0.garder.quoi", "milieu", ""},
		{"jets.0.depenses.0.ressource", "or", ""},
		{"jets.0.depenses.2.palier", "nul", ""},
		{"jets.2.opposition.jet", "nul", ""},
		{"jets.0.des.0.dizaines", map[string]any{"plus": "1", "garder": "bas"}, ""},
		{"jets.4.marge", "total", ""},
		{"jets.4.paliers.0.si", "reussi", ""},
		{"jets.4.paliers.1.si", "marge > 1", ""},
		{"jets.3.des.0.explose.si", "nat == 10", ""},
		{"parcours.types.0.champ_pj", "niveau", ""},
		{"parcours.elements.0.type", "don", ""},
		{"parcours.elements.0.liens.0", "don:x", ""},
		{"parcours.elements.0.rangs.0.bonus.0.cible", "v.nulle", ""},
		{"parcours.elements.0.rangs.0.bonus.0.valeur", "v.defense", ""},
		{"parcours.elements.0.rangs.1.effet.bonus.0.valeur", "v.defense", ""},
		{"parcours.elements.0.rangs.1.action.degats", "beaucoup", ""},
		{"parcours.elements.0.rangs.1.action.cout.or", 1, ""},
		{"parcours.elements.0.rangs.1.utilisations.par", "repos:sieste", ""},
		{"parcours.elements.1.champs.de_vie", "d100", ""},
		{"parcours.elements.1.infos.0.nom", "", ""},
		{"parcours.elements.1", map[string]any{"type": "voie", "ref": "brumes-guet", "nom": "Autre"}, ""},
		{"progression.gains.0.cible", "ressource.sang_froid.max", ""},
		{"progression.gains.0.de", "champ.langues", ""},
		{"progression.rang_permis", "rang", ""},
		{"repos.0.rend.vie", "de_saisi", ""},
		{"repos.0.cout.or", "1", ""},
		{"feuille.pages.0.colonnes.0.1.cles.0", "or", ""},
		{"feuille.pages.0.colonnes.2.0.type", "don", ""},
		{"feuille.pages.0.colonnes.2.3.champ", "humeur", ""},
		{"feuille.pages.0.colonnes.2.3", map[string]any{"bloc": "inventaire"}, "feuille.pages.0.colonnes.2.3.bloc"},
		{"feuille.masques.0.bloc", "vitrine", ""},
		{"feuille.masques.1.cles.0", "or", ""},
		{"feuille.pages", []any{}, "feuille.masques"},
		{"emplacements.1.occupe.0", "queue", ""},
		{"monnaies", trop, ""},
		{"combat.etats.0.bonus.0", map[string]any{"cible": "champ.resistance", "valeur": "champ.resistance"}, "combat.etats.0.bonus.0.valeur"},
		{"combat.reduction", "degats - cible.champ.nul", ""},
		{"combat.budget.0.0", "sieste", ""},
		{"combat.test.jet", "nul", ""},
		{"combat.test.jet", "action", ""},
		{"combat.test.jet", "attaque", ""},
		{"combat.test.superieure", "avantage", ""},
		{"combat.ressources.1", "vie", ""},
		{"combat.ressources.1", "or", ""},
		{"combat.ressources.1", "veine", ""},
		{"combat.afficheur.0", "or", ""},
		{"combat.ressources", []any{"veine"}, "combat.afficheur.0"},
		{"attaques.0.contre", "", ""},
		{"attaques.0.contre", "cible.v.nulle", ""},
		{"combat.etats.0.jets.nul", map[string]any{}, ""},
		{"creatures.champs.0", "nul", ""},
		{"creatures.modeles.0.valeurs.nul", 1, ""},
		{"creatures.ajouts.0.puissance", "niveau", ""},
		{"creatures.ajouts.0.groupe", "nul", ""},
		{"creatures.ajouts.0.bonus.0.valeur", "niveau", ""},
		{"parcours.types.1.origine", true, ""},
		{"rencontre.verdicts.0.ton", "rose", ""},
		{"rencontre.points.1.points", 1, "rencontre.points"},
	}
	for _, c := range cas {
		_, err := Lire(modifier(t, c.chemin, c.valeur))
		attend := c.attend
		if attend == "" {
			attend = c.chemin
		}
		var e *Erreur
		if !errors.As(err, &e) || e.Chemin != attend {
			t.Errorf("%s = %v : erreur attendue en %s, obtenu %v", c.chemin, c.valeur, attend, err)
		}
	}
}

func TestTextesHostiles(t *testing.T) {
	const tete = `{"format":"cof-dm-pack","version":1,"cle":"a","titre":"A"`
	for nom, data := range map[string]string{
		"vide":        "",
		"tableau":     "[]",
		"suite":       tete + "}{}",
		"doublon":     tete + `,"cle":"b"}`,
		"casse":       tete + `,"Cle":"b"}`,
		"profondeur":  tete + `,"revision":` + strings.Repeat("[", 100_000),
		"nombre":      tete + `,"jets":[` + strings.Repeat("{},", valeursMax) + `{}]}`,
		"long":        tete + `,"revision":"` + strings.Repeat("a", texteMax+1) + `"}`,
		"gros":        strings.Repeat(" ", TailleMax+1),
		"encodage":    tete + ",\"revision\":\"\xff\"}",
		"formules":    tete + `,"derivees":[` + derivees(ClesMax) + `],"combat":{"egalite":["1"]},"jets":[` + jetsNombreux() + `]}`,
		"cle_longue":  `{"format":"cof-dm-pack","version":1,"cle":"` + strings.Repeat("a", 41) + `","titre":"A"}`,
		"format_seul": `{"format":"tracker-cof-reference"}`,
	} {
		if _, err := Lire([]byte(data)); err == nil {
			t.Errorf("%s : accepté", nom)
		}
	}
}

func derivees(n int) string {
	var l []string
	for i := range n {
		l = append(l, fmt.Sprintf(`{"cle":"d%d","nom":"D","formule":"1"}`, i))
	}
	return strings.Join(l, ",")
}

// Plus de FormulesMax formules, sans dépasser le nombre de clés d'une section.
func jetsNombreux() string {
	var paliers, jets []string
	for i := range 20 {
		paliers = append(paliers, fmt.Sprintf(`{"cle":"p%d","si":"true"}`, i))
	}
	for i := range 100 {
		jets = append(jets, fmt.Sprintf(`{"cle":"j%d","des":[{"nombre":"1","faces":"6"}],"paliers":[%s]}`, i, strings.Join(paliers, ",")))
	}
	return strings.Join(jets, ",")
}

func TestNormaliserElement(t *testing.T) {
	p := lu(t)
	data, err := p.NormaliserElement([]byte(`{"id":7,"type":"voie","nom":" Voie des joncs ","rangs":[{"action":{}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(data); got != `{"type":"voie","nom":"Voie des joncs","etiquette":"maison","rangs":[{}]}` {
		t.Errorf("élément : %s", got)
	}
	for attend, brut := range map[string]string{
		"nom":                   `{"type":"voie"}`,
		"type":                  `{"type":"don","nom":"A"}`,
		"surprise":              `{"type":"voie","nom":"A","surprise":1}`,
		"rangs":                 `{"type":"voie","nom":"A","rangs":[{},{},{},{},{}]}`,
		"rangs.0.bonus.0.cible": `{"type":"voie","nom":"A","rangs":[{"bonus":[{"cible":"v.nulle","valeur":"1"}]}]}`,
	} {
		var e *Erreur
		if _, err := p.NormaliserElement([]byte(brut)); !errors.As(err, &e) || e.Chemin != attend {
			t.Errorf("%s : erreur attendue en %s, obtenu %v", brut, attend, err)
		}
	}
}

// Le gain de ressource par métier : l'élément pose un champ, le gain le lit. Et un bonus de
// caractéristique peut lire un modificateur de base.
func TestGainParMetierEtBonusDeBase(t *testing.T) {
	p := lu(t)
	p.Champs = append(p.Champs, Champ{Cle: "gain_veine", Nom: "Veine par palier", Genre: "nombre"})
	p.Progression.Gains = append(p.Progression.Gains, Gain{Cible: "ressource.veine.max", Formule: "champ.gain_veine"})
	p.Parcours.Elements[1].Champs["gain_veine"] = float64(2)
	p.Parcours.Elements[0].Rangs[0].Bonus = []Bonus{{Cible: "carac.vigueur", Valeur: "mod.agilite + rang"}}
	prog, err := p.Compiler()
	if err != nil {
		t.Fatal(err)
	}
	gain := prog.Formule("progression.gains.1.formule")
	n, err := gain.Entier(formules.Contexte{Valeurs: map[string]any{"champ.gain_veine": p.Parcours.Elements[1].Champs["gain_veine"]}})
	if err != nil || n != 2 {
		t.Errorf("gain : %d %v", n, err)
	}
}

func TestFusion(t *testing.T) {
	p := lu(t)
	p.Parcours.Elements[0].ID = 12
	p.Parcours.Elements = append(p.Parcours.Elements,
		Element{ID: 30, Type: "voie", Nom: "Voie maison", Etiquette: Maison})
	n := lu(t)
	n.Titre = "Brumes, nouvelle édition"
	n.Parcours.Elements = []Element{
		{Type: "voie", Ref: "brumes-guet", Nom: "Voie du veilleur", Etiquette: Officielle},
		{Type: "metier", Nom: "VEILLEUR", Etiquette: Maison}, // même nom, sans référence
		{Type: "voie", Nom: "Voie neuve", Etiquette: Maison, Liens: []string{"metier:absent"}},
	}
	b, err := p.Fusionner(n)
	if err != nil {
		t.Fatal(err)
	}
	if b.Elements != 3 || b.Nouveaux != 1 || b.MisAJour != 2 || len(b.Problemes) != 1 {
		t.Errorf("bilan : %+v", b)
	}
	if p.Titre != n.Titre || len(p.Elements()) != 4 {
		t.Fatalf("fusion : %s, %+v", p.Titre, p.Elements())
	}
	for _, e := range p.Elements() {
		if e.Ref == "brumes-guet" && (e.Nom != "Voie du veilleur" || e.ID != 12) {
			t.Errorf("élément remplacé : %+v", e)
		}
		if e.Nom == "Voie maison" && e.ID != 30 {
			t.Errorf("élément maison : %+v", e)
		}
	}
	if len(n.Elements()) != 3 {
		t.Error("le pack reçu a changé")
	}

	// Un type disparu : l'import est refusé, les éléments en cause cités, et rien ne change.
	seul := Vide()
	seul.Parcours = &Parcours{Types: []TypeParcours{{Cle: "voie", Nom: "Voie", Affichage: "liste"}}}
	avant := p.AvecElements(slices.Clone(p.Elements()))
	_, err = p.Fusionner(seul)
	var refus *ErreurElements
	if !errors.As(err, &refus) || len(refus.Elements) != 5 || !strings.Contains(refus.Elements[0], "VEILLEUR") {
		t.Errorf("refus : %v", err)
	}
	if !reflect.DeepEqual(p, avant) {
		t.Error("le pack a changé malgré le refus")
	}
}

func TestSansElements(t *testing.T) {
	p := lu(t)
	q := p.SansElements()
	if len(q.Elements()) != 0 || len(p.Elements()) != 2 {
		t.Fatal("SansElements")
	}
	if !reflect.DeepEqual(q.AvecElements(p.Elements()), p) {
		t.Error("AvecElements ne redonne pas le pack")
	}
	if err := p.Etiqueter("autre"); err == nil {
		t.Error("étiquette acceptée")
	}
}

func FuzzLire(f *testing.F) {
	f.Add(brumes(f))
	f.Add([]byte(`{"format":"cof-dm-pack","version":1,"cle":"a","titre":"A"}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		p, err := Lire(data)
		if err != nil {
			return
		}
		sortie, err := p.Exporter()
		if err != nil {
			return
		}
		q, err := Lire(sortie)
		if err != nil {
			t.Fatalf("export illisible : %v\n%s", err, sortie)
		}
		if !reflect.DeepEqual(p, q) {
			t.Fatalf("aller-retour différent :\n%s", sortie)
		}
	})
}
