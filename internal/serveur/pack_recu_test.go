package serveur

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tchyze/cof_dm/exemples"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// L'import d'un pack en un ou plusieurs fichiers. Tout est inventé.

const enTeteEssai = `"format":"cof-dm-pack","version":1,"cle":"digues","titre":"Digues"`

const reglesDigues = `{` + enTeteEssai + `,"partie":"regles",
 "caracteristiques":[{"cle":"aplomb","nom":"Aplomb"}],
 "ressources":[{"cle":"seve","nom":"Sève","role":"vie","max_saisi":true},{"cle":"nerf","nom":"Nerf","max_saisi":true}],
 "derivees":[{"cle":"parade","nom":"Parade","formule":"7 + carac.aplomb"}],
 "jets":[{"cle":"assaut","des":[{"nombre":"1","faces":"12"}],"modificateur":"bonus","seuil":"defense",
   "paliers":[{"cle":"net","si":"reussi","reussite":true,"rang":1},{"cle":"nul","si":"true","reussite":false,"rang":0}]}],
 "attaques":[{"cle":"perche","nom":"Perche","jet":"assaut","bonus":"carac.aplomb","contre":"cible.v.parade"}],
 "combat":{"initiative":"carac.aplomb","types_degats":[{"cle":"eau","nom":"Eau"}],"modes_degats":[{"cle":"sec","nom":"Sec","formule":"div(degats, 2)"}]},
 "parcours":{"types":[{"cle":"guilde","nom":"Guilde"}],"elements":[{"type":"guilde","ref":"g-vanne","nom":"Vannier"}]}}`

const elementsDigues = `{` + enTeteEssai + `,"partie":"elements","parcours":{"elements":[
 {"type":"guilde","ref":"g-pompe","nom":"Pompier","rangs":[{"nom":"Jet","action":{"genre":"attaque","attaque":"perche","degats":"1d6"}}]}]}}`

const creaturesDigues = `{` + enTeteEssai + `,"partie":"creatures","monstres":[
 {"nom":"Loutre grise","ref":"c-loutre","source":"officiel","pv":9,"valeurs":{"v.parade":8,"carac.aplomb":2},
  "attaques":[{"nom":"Dents","type":"perche","bonus":2,"dm":"1d4","type_degats":"eau"}],"resistances":[{"type":"eau","mode":"sec","valeur":0}],"ressources":{"nerf":{"max":3}}},
 {"nom":"Héron","pv":4}]}`

type fichierTest struct {
	Nom   string `json:"nom"`
	Texte string `json:"texte"`
}

func fichiersTest(l ...string) map[string]any {
	out := []fichierTest{}
	for i := 0; i < len(l); i += 2 {
		out = append(out, fichierTest{l[i], l[i+1]})
	}
	return map[string]any{"fichiers": out}
}

func remplacer(t *testing.T, s string, paires ...string) string {
	t.Helper()
	for i := 0; i < len(paires); i += 2 {
		if !strings.Contains(s, paires[i]) {
			t.Fatalf("« %s » absent de l'essai", paires[i])
		}
		s = strings.Replace(s, paires[i], paires[i+1], 1)
	}
	return s
}

// erreursDe : « fichier|chemin » → message, dans l'ordre.
func erreursDe(v map[string]any) (l []string, m map[string]map[string]any) {
	m = map[string]map[string]any{}
	x, _ := v["erreurs"].([]any)
	for _, y := range x {
		e := y.(map[string]any)
		f, _ := e["fichier"].(string)
		c, _ := e["chemin"].(string)
		k := f + "|" + c
		l = append(l, k)
		m[k] = e
	}
	return l, m
}

func TestPackImportPlusieurs(t *testing.T) {
	b := nouveau(t)
	nbMonstres := func() int {
		var l []any
		_, v := b.local("GET", "/api/bestiaire", nil)
		if err := json.Unmarshal([]byte(v["_liste"].(string)), &l); err != nil {
			t.Fatal(err)
		}
		return len(l)
	}
	// une faute dans chacun des trois fichiers : toutes d'un coup, chacune à sa place, et rien n'entre
	c, v := b.local("POST", "/api/pack/import", fichiersTest(
		"regles.json", remplacer(t, reglesDigues, "7 + carac.aplomb", "7 + carac.aplom", `"nom":"Sève"`, `"nom":""`),
		"voies.json", remplacer(t, elementsDigues, `"attaque":"perche"`, `"attaque":"gaffe"`),
		"bestiaire.json", remplacer(t, creaturesDigues, `"type":"perche"`, `"type":"gaffe"`, `"v.parade"`, `"v.garde"`, `"pv":4`, `"pv":0`)))
	l, m := erreursDe(v)
	if c != 422 || len(l) != 6 {
		t.Fatalf("trois fichiers en faute : %d %v", c, l)
	}
	for _, k := range []string{"regles.json|ressources.0.nom", "regles.json|derivees.0.formule", "voies.json|parcours.elements.0.rangs.0.action.attaque",
		"bestiaire.json|monstres.0.valeurs.v.garde", "bestiaire.json|monstres.0.attaques.0.type", "bestiaire.json|monstres.1.pv"} {
		if m[k] == nil {
			t.Errorf("erreur absente : %s (%v)", k, l)
		}
	}
	if e := m["regles.json|derivees.0.formule"]; e["recu"] != "carac.aplom" || !strings.Contains(e["attendu"].(string), "carac.aplomb") {
		t.Errorf("ce qui est lu et attendu : %v", e)
	}
	if !strings.HasPrefix(v["detail"].(string), "6 erreurs dans ce pack.") {
		t.Errorf("résumé : %v", v["detail"])
	}
	if _, v := b.local("GET", "/api/pack", nil); v["pack"] != nil || nbMonstres() != 0 {
		t.Fatal("un import refusé a écrit quelque chose")
	}
	// justes : tout entre, dans n'importe quel ordre
	bons := fichiersTest("c.json", creaturesDigues, "e.json", elementsDigues, "r.json", reglesDigues)
	c, v = b.local("POST", "/api/pack/import", bons)
	if c != 200 || v["total"].(map[string]any)["guilde"] != float64(2) || v["monstres"].(map[string]any)["crees"] != float64(2) || nbMonstres() != 2 {
		t.Fatalf("import de trois fichiers : %d %v", c, v)
	}
	// de nouveau : la fiche à référence est mise à jour, l'autre n'est pas doublée
	if c, v = b.local("POST", "/api/pack/import", bons); c != 200 || v["monstres"].(map[string]any)["mis_a_jour"] != float64(1) ||
		v["monstres"].(map[string]any)["deja_presents"] != float64(1) || nbMonstres() != 2 {
		t.Fatalf("réimport : %d %v", c, v)
	}
	// un autre système demande confirmation : ni pack ni créature avant
	autre := strings.NewReplacer(`"cle":"digues"`, `"cle":"ecluses"`)
	aConfirmer := fichiersTest("r.json", autre.Replace(reglesDigues), "c.json", autre.Replace(remplacer(t, creaturesDigues, "c-loutre", "c-vison", "Loutre grise", "Vison", "Héron", "Butor")))
	if c, v = b.local("POST", "/api/pack/import", aConfirmer); c != 409 || nbMonstres() != 2 {
		t.Fatalf("changement de système : %d %v", c, v)
	}
	if c, v = b.local("POST", "/api/pack/import?confirmer=1", aConfirmer); c != 200 || nbMonstres() != 4 {
		t.Fatalf("changement confirmé : %d %v", c, v)
	}
}

func TestPackImportRefus(t *testing.T) {
	b := nouveau(t)
	trop := []string{}
	for i := range pack.FichiersMax + 1 {
		trop = append(trop, fmt.Sprintf("%d.json", i), elementsDigues)
	}
	gros := `{` + enTeteEssai + `,"textes":{"a":"` + strings.Repeat("a", pack.TailleMax/2) + `"}}`
	mille := []string{}
	for i := range pack.CreaturesMax + 1 {
		mille = append(mille, fmt.Sprintf(`{"nom":"C%d","pv":1}`, i))
	}
	creatures := `{` + enTeteEssai + `,"partie":"creatures","monstres":[` + strings.Join(mille, ",") + `]}`
	beaucoup := []string{}
	for i := range 250 {
		beaucoup = append(beaucoup, fmt.Sprintf(`{"cle":"d%d","nom":"D","formule":"%d +"}`, i, i))
	}
	for nom, x := range map[string]struct {
		corps any
		dit   string // dans une erreur, ou dans le détail
		n     int    // erreurs ; -1 : sans liste
	}{
		"sans règles":           {fichiersTest("e.json", elementsDigues), "il manque le fichier des règles", 1},
		"clé différente":        {fichiersTest("r.json", reglesDigues, "e.json", remplacer(t, elementsDigues, `"cle":"digues"`, `"cle":"digue"`)), "même « cle »", 1},
		"section en double":     {fichiersTest("r.json", reglesDigues, "s.json", `{`+enTeteEssai+`,"derivees":[]}`), "section déjà présente dans r.json", 1},
		"élément en double":     {fichiersTest("r.json", reglesDigues, "e.json", elementsDigues, "f.json", elementsDigues), "en double", 1},
		"règle hors des règles": {fichiersTest("r.json", reglesDigues, "e.json", remplacer(t, elementsDigues, `"partie":"elements"`, `"partie":"elements","champs":[]`)), "ne porte que « parcours.elements »", 1},
		"partie inconnue":       {fichiersTest("r.json", remplacer(t, reglesDigues, `"partie":"regles"`, `"partie":"règles"`)), "partie inconnue", 1},
		"créatures au mauvais endroit": {fichiersTest("r.json", remplacer(t, reglesDigues, `"partie":"regles"`, `"partie":"regles","monstres":[]`)),
			"les créatures du bestiaire vont dans un fichier à part", 1},
		"coupé":            {fichiersTest("r.json", reglesDigues[:len(reglesDigues)-200], "e.json", elementsDigues), "coupé", 1},
		"clé répétée":      {fichiersTest("r.json", remplacer(t, reglesDigues, `"titre":"Digues"`, `"titre":"Digues","titre":"Digues"`)), "champ en double", 1},
		"trop de fichiers": {fichiersTest(trop...), "rop de fichiers", -1},
		"trop lourd":       {fichiersTest("a.json", gros, "b.json", strings.Replace(gros, `"textes"`, `"champs"`, 1)), "8 Mo au plus", 1},
		"trop de créatures": {fichiersTest("r.json", reglesDigues, "c.json", creatures),
			fmt.Sprintf("%d", pack.CreaturesMax), 1},
		"aucun fichier":       {`{"fichiers":[]}`, "ucun fichier", 1},
		"enveloppe mal faite": {`{"fichiers":[{"nom":3}]}`, "attendu", -1},
		"enveloppe en trop":   {`{"fichiers":[],"pack":{}}`, "attendu", -1},
		"autre format":        {`{"format":"tableur"}`, "n'est pas un pack système", 1},
		"200 au plus":         {fichiersTest("r.json", `{`+enTeteEssai+`,"derivees":[`+strings.Join(beaucoup[:200], ",")+`],"champs":[`+strings.Repeat(`{"cle":"x","nom":"","genre":"nul"},`, 199)+`{}]}`), "", 0},
	} {
		c, v := b.local("POST", "/api/pack/import", x.corps)
		l, _ := erreursDe(v)
		data, _ := json.Marshal(v)
		texte := string(data)
		if c != 422 || !strings.Contains(texte, x.dit) || x.n > 0 && len(l) != x.n || x.n < 0 && len(l) != 0 || len(l) > pack.ErreursMax {
			t.Errorf("%s : %d, %d erreurs, %.600s", nom, c, len(l), texte)
		}
	}
	if _, v := b.local("GET", "/api/pack", nil); v["pack"] != nil {
		t.Fatal("un pack refusé est entré")
	}
}

// Un univers neuf avec un pack en plusieurs fichiers ; refusé, il ne laisse rien.
func TestPackPlusieursUniversNeuf(t *testing.T) {
	b := nouvelleAppli(t, t.TempDir())
	nombre := func() int {
		_, v := b.appel(false, "GET", "/api/univers/gestion", nil)
		return len(v["univers"].([]any))
	}
	avant := nombre()
	corps := fichiersTest("r.json", reglesDigues, "e.json", elementsDigues, "c.json", remplacer(t, creaturesDigues, `"type":"perche"`, `"type":"nul"`))
	corps["nom"] = "Polders"
	c, v := b.appel(false, "POST", "/api/univers/nouveau", corps)
	if l, _ := erreursDe(v); c != 422 || len(l) != 1 || l[0] != "c.json|monstres.0.attaques.0.type" || nombre() != avant {
		t.Fatalf("créature en faute : %d %v", c, v)
	}
	corps = fichiersTest("r.json", reglesDigues, "e.json", elementsDigues, "c.json", creaturesDigues)
	corps["nom"] = "Polders"
	if c, v = b.appel(false, "POST", "/api/univers/nouveau", corps); c >= 300 || nombre() != avant+1 {
		t.Fatalf("univers neuf : %d %v", c, v)
	}
	if c, v = b.appel(false, "GET", "/api/pack", nil); c != 200 || v["pack"].(map[string]any)["cle"] != "digues" {
		t.Fatalf("pack du nouvel univers : %d %v", c, v)
	}
}

// Un pack hostile ne coûte ni temps ni mémoire : des fautes partout, jusqu'aux limites.
func TestPackHostileRapide(t *testing.T) {
	var s strings.Builder
	s.WriteString(`{` + enTeteEssai + `,"parcours":{"types":[{"cle":"g","nom":"G"}],"elements":[`)
	for i := range pack.ElementsMax {
		if i > 0 {
			s.WriteString(",")
		}
		fmt.Fprintf(&s, `{"type":"h%d","nom":"","liens":["x","y"],"rangs":[{"bonus":[{"cible":"v.nul","valeur":"nul_%d + autre + encore"}],"action":{"genre":"?","degats":"3dnul","cout":{"nul":-1}}}]}`, i, i)
	}
	s.WriteString(`]}}`)
	debut := time.Now()
	e, _ := examinerPack([]pack.Fichier{{Nom: "h.json", Data: []byte(s.String())}})
	if n := len(e.Erreurs()); n == 0 || n > pack.ErreursMax {
		t.Fatalf("%d erreurs", n)
	}
	if d := time.Since(debut); d > 5*time.Second {
		t.Fatalf("%v pour relever les erreurs", d)
	}
}

// Une clé géante ne se recopie ni dans chaque chemin, ni dans la réponse.
func TestPackCleGeante(t *testing.T) {
	var s strings.Builder
	s.WriteString(`{` + enTeteEssai + `,"` + strings.Repeat("K", 800_000) + `":[`)
	for i := range 20_000 {
		if i > 0 {
			s.WriteString(",")
		}
		fmt.Fprintf(&s, `{"É%d":1}`, i)
	}
	s.WriteString(`]}`)
	debut := time.Now()
	e, _ := examinerPack([]pack.Fichier{{Nom: "h.json", Data: []byte(s.String())}})
	sortie, _ := json.Marshal(e.Erreurs())
	if len(e.Erreurs()) == 0 || len(sortie) > 1<<20 || time.Since(debut) > 3*time.Second {
		t.Fatalf("%d erreurs, %d octets, %v", len(e.Erreurs()), len(sortie), time.Since(debut))
	}
}

// Des règles en faute n'empêchent pas de vérifier ce que les créatures citent dans leurs sections justes.
func TestPackCreaturesReglesFautives(t *testing.T) {
	c := remplacer(t, creaturesDigues, `"nerf":{"max":3}`, `"nerfs":{"max":3}`, `"type_degats":"eau"}`, `"type_degats":"eau","tables":{"net":"nulle"},"zone":{"cibles_max":2,"sauvegarde":"nulle","difficulte":"9"}}`,
		`"pv":9`, `"pv":9,"pertes":{"nulle":{"echec":"1"}}`, `"mode":"sec"`, `"mode":"nul"`)
	e, _ := examinerPack([]pack.Fichier{{Nom: "r", Data: []byte(remplacer(t, reglesDigues, `"nom":"Aplomb"`, `"nom":""`))}, {Nom: "c", Data: []byte(c)}})
	var l []string
	for _, x := range e.Erreurs() {
		l = append(l, x.Chemin)
	}
	for _, x := range []string{"caracteristiques.0.nom", "monstres.0.ressources.nerfs", "monstres.0.attaques.0.tables", "monstres.0.attaques.0.zone.sauvegarde", "monstres.0.pertes.nulle", "monstres.0.resistances.0.mode"} {
		if !slices.Contains(l, x) {
			t.Errorf("absente : %s (%v)", x, l)
		}
	}
}

// Le guide pour une IA se télécharge depuis l'application, tel qu'il est pour cette version.
func TestGuideServi(t *testing.T) {
	b := nouvelleAppli(t, t.TempDir())
	w := b.demande("GET", "/guide-ia.md", "127.0.0.1:8100", "127.0.0.1:5000", nil)
	if w.Code != 200 || w.Body.String() != exemples.GuideIA || !strings.Contains(w.Header().Get("Content-Disposition"), "GUIDE-IA.md") {
		t.Fatalf("guide : %d, %d octets", w.Code, w.Body.Len())
	}
}

// Le texte de « Copier pour l'IA » et la lecture des fichiers choisis (frontend/js/pour-ia.js), par node.
func TestPourIAJS(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("node introuvable en CI : le texte pour l'IA ne serait pas vérifié")
		}
		t.Skip("node introuvable : texte pour l'IA non vérifié")
	}
	src, err := os.ReadFile("../../frontend/js/pour-ia.js")
	if err != nil {
		t.Fatal(err)
	}
	module := filepath.Join(t.TempDir(), "pour-ia.mjs")
	if err := os.WriteFile(module, src, 0o644); err != nil {
		t.Fatal(err)
	}
	chemin := filepath.ToSlash(module)
	if runtime.GOOS == "windows" {
		chemin = "/" + chemin
	}
	if sortie, err := exec.Command(node, "testdata/pour_ia.mjs", "file://"+chemin).CombinedOutput(); err != nil {
		t.Fatalf("texte pour l'IA : %v\n%s", err, sortie)
	}
}
