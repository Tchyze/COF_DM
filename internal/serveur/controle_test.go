package serveur

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Tchyze/cof_dm/internal/combat"
	"github.com/Tchyze/cof_dm/internal/des"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// Les exemples de contrôle, rejoués par le moteur sur le pack inventé des Lanternes. Les résultats attendus sont
// calculés à la main.

const garde3 = `"pj":{"niveau":3,"carac":{"carrure":16,"souplesse":12,"souffle":14},"ressources":{"vie":{"actuel":10,"max":30}},
 "parcours":[{"element":"Garde-digue"},{"element":"lanternes-digue","rang":4}]}`

const exemplesRegles = `"tests":[{"cle":"savoir_faire","nom":"Compétence","jet":"epreuve","sur":"competences"}],"exemples":[
 {"nom":"La garde","genre":"pj","origine":"livre","page":12,` + garde3 + `,"attendu":{"v.defense":12,"mod.carrure":3,"v.maitrise":2,"ressource.vie.max":38,"attaque.melee":5,"comp.sauv_carrure":5,"champ.de_vie":"d10"}},
 {"nom":"Un nœud","genre":"jet","origine":"calcule","pj":{"carac":{"souplesse":12},"competences":{"cordages":true}},"competence":"cordages","difficulte":15,"des":[12],"attendu":{"total":15,"palier":"Réussite","reussi":true}},
 {"nom":"Au mieux","genre":"jet","origine":"livre","pj":{"carac":{"flair":14}},"carac":"flair","difficulte":15,"variantes":["avantage"],"des":[12],"attendu":{"total":14,"palier":"echec","reussi":false}},
 {"nom":"Souffler","genre":"repos","origine":"livre","repos":"pause","des":[6],` + garde3 + `,"attendu":{"ressource.vie":18,"ressource.treve":2}},
 {"nom":"Deuxième niveau","genre":"niveau","origine":"calcule","des":[5],"rangs":[{"element":"Tenir la digue","rang":1}],"pj":{"carac":{"souffle":14},"parcours":[{"element":"Garde-digue"},{"element":"Tenir la digue"}]},"attendu":{"ressource.vie.max":16,"v.defense":11}},
 {"nom":"Un critique","genre":"attaque","origine":"livre","page":30,` + garde3 + `,"attaque":"melee","dm":"1d6","des":[20],"des_degats":[4],
  "cible":{"valeurs":{"v.defense":14},"resistances":[{"type":"entaille","mode":"amorti","valeur":3}]},"attendu":{"palier":"critique","total":25,"defense":14,"degats":11,"subis":8}}]`

const bestiaireLanternes = `{"format":"cof-dm-pack","version":1,"cle":"lanternes","titre":"Lanternes","partie":"bestiaire","attendus":{"monstres":1},"monstres":[
 {"nom":"Rat des cales","ref":"rat","pv":7,"valeurs":{"v.defense":13},"attaques":[{"nom":"Morsure","type":"melee","bonus":4,"dm":"1d6+1","type_degats":"entaille"}],"resistances":[{"type":"braise","mode":"tenace","valeur":0}]}],
 "exemples":[{"nom":"La morsure","genre":"attaque","origine":"livre","page":80,"monstre":"rat","attaque":"Morsure","des":[8],"des_degats":[4],"cible":{` + garde3 + `},"attendu":{"total":12,"defense":12,"palier":"touche","degats":5,"subis":5}},
  {"nom":"Le rat esquive","genre":"attaque","origine":"calcule","monstre":"rat","des":[3],"cible":{"monstre":"Rat des cales"},"attendu":{"reussi":false,"defense":13,"subis":0}}]}`

const extraLanternes = `{"format":"cof-dm-pack","version":1,"cle":"lanternes","titre":"Lanternes","partie":"extra","extra":{"cle":"large","nom":"Le large"},"attendus":{"equipement":1,"elements":{"savoir_faire":1,"classe":1}},
 "equipement":[{"nom":"Gaffe ferrée","emplacement":"deux_mains","arme":{"type":"melee","dm":"1d8","mod":1}}],
 "parcours":{"elements":[{"type":"savoir_faire","ref":"l-sel","nom":"Sel brûlant","rangs":[{"nom":"Jet de sel","sort":true,"action":{"genre":"sort","attaque":"flamme","degats":"1d10"}},{"nom":"Pluie","sort":true,"action":{"genre":"sort","degats":"3d6","type_degats":"braise","parts":[{"dm":"2d6","type_degats":"suie"}]}}]}]},
 "exemples":[{"nom":"Le sel","genre":"attaque","origine":"livre","page":4,"capacite":"Jet de sel","des":[9],"des_degats":[7],"cible":{"monstre":"rat"},
   "pj":{"carac":{"savoir":16},"parcours":[{"element":"Allumeuse"},{"element":"l-sel","rang":2}]},"attendu":{"total":14,"palier":"touche","degats":7,"subis":3}},
  {"nom":"La pluie","genre":"attaque","origine":"calcule","capacite":"Pluie","des_degats":[4,3,2,5,1],"cible":{"monstre":"rat"},"pj":{"parcours":[{"element":"l-sel","rang":2}]},"attendu":{"degats":15,"subis":10}},
  {"nom":"La gaffe","genre":"attaque","origine":"calcule","attaque":"Gaffe ferrée","des":[10],"des_degats":[5],"cible":{"valeurs":{"v.defense":10}},"pj":{"carac":{"carrure":14},"objets":["Gaffe ferrée"]},"attendu":{"total":15,"degats":7}}]}`

func reglesLanternes(t *testing.T, plus string) string {
	t.Helper()
	data, err := os.ReadFile("../../exemples/lanternes.json")
	if err != nil {
		t.Fatal(err)
	}
	return strings.Replace(string(data), "{", `{"partie":"regles",`+plus+",", 1)
}

// sansHasard rejoue les exemples sans permettre au moteur de lancer un dé.
func (b *banc) sansHasard() brut {
	b.t.Helper()
	x, y := combat.De, des.De
	defer func() { combat.De, des.De = x, y }()
	b.s.store.Pack() // vérifier un pack relu en essaie les formules
	lancer(b.t, nil)
	c, v := b.local("GET", "/api/pack/controle", nil)
	if c != 200 {
		b.t.Fatalf("contrôle : %d %v", c, v)
	}
	return v
}

func TestControle(t *testing.T) {
	b := nouveau(t)
	l := []string{"r.json", reglesLanternes(t, exemplesRegles), "b.json", bestiaireLanternes, "x.json", extraLanternes}
	juger := func(quoi string, c brut, n int) {
		t.Helper()
		if len(c["exemples"].([]any)) != n || len(c["sans_exemple"].([]any)) != 0 {
			t.Errorf("%s : %d exemples, %s", quoi, len(c["exemples"].([]any)), toJSON(c["sans_exemple"]))
		}
		for _, x := range c["exemples"].([]any) {
			if x := x.(brut); x["ok"] != true || x["verifiees"].(float64) < 1 {
				t.Errorf("%s : %s", quoi, toJSON(x))
			}
		}
	}
	journal := func() string { _, v := b.local("GET", "/api/journal", nil); return toJSON(v) }
	avant := journal()
	c := b.importer(200, "?essai=1", fichiersTest(l...))["controle"].(brut)
	juger("essai", c, 11)
	if s := toJSON(c["comptes"]); s != `[{"attendu":1,"fichier":{"nom":"","sorte":"bestiaire"},"obtenu":1,"ok":true,"quoi":"Monstres"}]` &&
		(strings.Count(s, `"ok":true`) != 3 || strings.Count(s, `"ok":false`) != 1 || !strings.Contains(s, `"obtenu":0,"ok":false,"quoi":"Classes"`)) {
		t.Errorf("comptes : %s", s)
	}
	if journal() != avant {
		t.Error("l'essai a écrit")
	}
	juger("import", b.importer(200, "", fichiersTest(l...))["controle"].(brut), 11)
	avant = journal()
	juger("à la demande", b.sansHasard(), 11)
	if _, v := b.local("GET", "/api/combats", nil); strings.Contains(toJSON(v), "contrôle") || journal() != avant {
		t.Error("le contrôle a écrit")
	}
	if j := toJSON(b.jeu()); !strings.Contains(j, `"exemples":6`) || !strings.Contains(j, `"exemples":2`) || !strings.Contains(j, `"exemples":3`) {
		t.Errorf("jeu : %s", j)
	}
	// aller-retour des trois fichiers, leurs comptes à jour
	autre := nouveau(t)
	r := []string{"r.json", b.exporter("/api/pack/export/regles"), "b.json", b.exporter("/api/pack/export/bestiaire"), "x.json", b.exporter("/api/pack/export/extras/large")}
	c = autre.importer(200, "", fichiersTest(r...))["controle"].(brut)
	juger("aller-retour", c, 11)
	if s := toJSON(c["comptes"]); strings.Contains(s, `"ok":false`) || strings.Count(s, `"ok":true`) != 6 {
		t.Errorf("comptes de l'export : %s", s)
	}
	// des règles qui changent : l'écart se dit, à l'essai comme après, et n'empêche rien
	neuves := strings.Replace(l[1], `"10 + mod.souplesse"`, `"11 + mod.souplesse"`, 1)
	c = b.importer(200, "?essai=1", fichiersTest("r.json", neuves))["controle"].(brut)
	x := c["exemples"].([]any)[0].(brut)
	if x["ok"] != false || toJSON(x["ecarts"]) != `[{"attendu":12,"cle":"v.defense","nom":"DEF","obtenu":13}]` || x["page"] != 12.0 || x["origine"] != "livre" {
		t.Errorf("écart : %s", toJSON(x))
	}
	// un exemple d'un ancien fichier reste, et se retire
	sans := reglesLanternes(t, `"tests":[{"cle":"savoir_faire","nom":"Compétence","jet":"epreuve","sur":"competences"}],"exemples":[{"nom":"Neuf","genre":"jet","origine":"livre","competence":"guet","valeur":1,"difficulte":5,"des":[5],"attendu":{"total":6}}]`)
	juger("gardés", b.importer(200, "", fichiersTest("r.json", sans))["controle"].(brut), 12)
	u := "/api/pack/exemples?sorte=regles&nom=La+garde"
	if c, v := b.local("DELETE", u, nil); c != 200 {
		t.Fatalf("retrait : %d %v", c, v)
	}
	if c, _ := b.local("DELETE", u, nil); c != 404 {
		t.Fatalf("second retrait : %d", c)
	}
	if _, c = b.local("GET", "/api/pack/controle", nil); len(c["exemples"].([]any)) != 11 {
		t.Fatalf("après retrait : %s", toJSON(c))
	}
	if _, v := b.local("GET", "/api/pack", nil); strings.Contains(toJSON(v), "Deuxième niveau") {
		t.Fatal("les exemples partent avec le pack des écrans")
	}
}

// Un exemple qui ne peut pas se jouer dit pourquoi, avec les noms possibles, et n'empêche pas d'importer.
func TestControleImpossible(t *testing.T) {
	b := nouveau(t)
	cas := []struct{ exemple, dit string }{
		{`"genre":"pj","pj":{"carac":{"force":3}},"attendu":{"v.defense":1}`, "« force » inconnue des règles ; possibles : carrure"},
		{`"genre":"pj","pj":{"parcours":[{"element":"Nul"}]},"attendu":{"v.defense":1}`, "Élément « Nul » introuvable ; possibles : Allumeuse"},
		{`"genre":"pj","pj":{"objets":["Nul"]},"attendu":{"v.defense":1}`, "Objet « Nul » introuvable"},
		{`"genre":"pj","pj":{},"attendu":{"v.zut":1}`, `"obtenu":null`},
		{`"genre":"jet","carac":"flair","difficulte":10,"attendu":{"total":1}`, "Saisissez le résultat du d20"},
		{`"genre":"jet","carac":"flair","difficulte":10,"des":[45],"attendu":{"total":1}`, "20"},
		{`"genre":"jet","competence":"zut","des":[5],"attendu":{"total":1}`, "se joue avec un des « tests »"},
		{`"genre":"repos","repos":"pause","pj":{"ressources":{"vie":{"actuel":1,"max":9}}},"attendu":{"ressource.vie":1}`, "lance un dé"},
		{`"genre":"repos","repos":"zut","pj":{},"attendu":{"ressource.vie":1}`, "erreur"},
		{`"genre":"niveau","pj":{},"attendu":{"ressource.vie.max":1}`, "erreur"},
		{`"genre":"attaque","monstre":"Rat","des":[5],"attendu":{"total":1}`, "Monstre « Rat » introuvable"},
		{`"genre":"attaque","des":[5],"attendu":{"total":1}`, "Dites qui attaque"},
		{`"genre":"attaque","pj":{},"attaque":"zut","des":[5],"attendu":{"total":1}`, "Attaque « zut » introuvable"},
		{`"genre":"attaque","pj":{},"attaque":"melee","dm":"1d6","des":[19],"cible":{"valeurs":{"v.zut":3}},"attendu":{"total":1}`, "pas de valeur « v.zut »"},
		{`"genre":"attaque","pj":{},"attaque":"melee","dm":"1d6","des":[19],"cible":{"valeurs":{"v.defense":3}},"attendu":{"degats":1}`, "0 donnés, 1 lancés. Dés lancés, dans l'ordre : d6"},
		{`"genre":"attaque","pj":{},"capacite":"Zut","attendu":{"total":1}`, "Capacité « Zut » introuvable"},
	}
	var l []string
	for i, c := range cas {
		l = append(l, fmt.Sprintf(`{"nom":"cas %d","origine":"calcule",%s}`, i, c.exemple))
	}
	b.importer(200, "", fichiersTest("r.json", reglesLanternes(t, `"exemples":[`+strings.Join(l, ",")+`]`)))
	for i, x := range b.sansHasard()["exemples"].([]any) {
		if s := toJSON(x); x.(brut)["ok"] != false || !strings.Contains(s, cas[i].dit) {
			t.Errorf("%s : %s", cas[i].exemple, s)
		} else {
			t.Log(x.(brut)["erreur"])
		}
	}
	// la forme, elle, se refuse à sa place
	v := b.importer(422, "", fichiersTest("r.json", reglesLanternes(t, `"exemples":[{"nom":"a","genre":"zut","origine":"moi","attendu":{}},{"nom":"A","genre":"pj","origine":"livre","attendu":{"x":1},"zut":1}]`)))
	_, m := erreursDe(v)
	for _, k := range []string{"|exemples.0.genre", "|exemples.0.origine", "|exemples.0.attendu", "|exemples.1.zut"} {
		if m[k] == nil {
			t.Errorf("%s manque : %s", k, toJSON(v))
		}
	}
	// sans exemple : importé, et dit
	v = nouveau(t).importer(200, "", fichiersTest("r.json", reglesDigues))
	if s := toJSON(v["controle"].(brut)["sans_exemple"]); s != `[{"sorte":"regles"}]` {
		t.Errorf("sans exemple : %s", s)
	}
}

// Un contrôle reste court et ne fait jamais tomber un import : ni la taille du jeu, ni un moteur en panne.
func TestControleBorne(t *testing.T) {
	b := nouveau(t)
	var elements, parcours, exemples []string
	for i := range 4000 {
		elements = append(elements, fmt.Sprintf(`{"type":"savoir_faire","nom":"Voie %d","rangs":[{"nom":"Rang","texte":"x"}]}`, i))
	}
	for i := range 100 {
		parcours = append(parcours, fmt.Sprintf(`{"element":"Voie %d","rang":1}`, 3999-i))
	}
	for i := range 200 {
		exemples = append(exemples, fmt.Sprintf(`{"nom":"n%d","genre":"pj","origine":"calcule","pj":{"parcours":[%s]},"attendu":{"niveau":1}}`, i, strings.Join(parcours, ",")))
	}
	extra := `{"format":"cof-dm-pack","version":1,"cle":"lanternes","titre":"Lanternes","partie":"extra","extra":{"cle":"gros","nom":"Gros"},"parcours":{"elements":[` +
		strings.Join(elements, ",") + `]},"exemples":[` + strings.Join(exemples, ",") + `]}`
	b.importer(200, "", fichiersTest("r.json", reglesLanternes(t, `"exemples":[]`), "x.json", extra))
	debut := time.Now()
	c := controler(t.Context(), b.s.store.Pack(), nil)
	t.Log("durée :", time.Since(debut))
	if d := time.Since(debut); d > 8*time.Second || len(c.Exemples) != 200 {
		t.Errorf("%d exemples en %v", len(c.Exemples), d)
	}
	fini, arreter := context.WithCancel(t.Context())
	arreter()
	avant := dureeControle
	defer func() { dureeControle = avant }()
	juger := func(quoi string, c controleJeu) {
		for _, x := range c.Exemples {
			if x.OK || !strings.HasPrefix(x.Erreur, "Pas rejoué") {
				t.Fatalf("%s : %+v", quoi, x)
			}
		}
	}
	juger("requête finie", controler(fini, b.s.store.Pack(), nil))
	dureeControle = 0
	juger("temps écoulé", controler(t.Context(), b.s.store.Pack(), nil))

	x := pack.Exemple{Nom: "panne", Genre: pack.ExemplePJ, PJ: &pack.PJExemple{}}
	if r := (&controle{}).exemple(pack.Porteur{}, &x); r.OK || !strings.HasPrefix(r.Erreur, "Erreur interne") || r.Nom != "panne" {
		t.Errorf("moteur en panne : %+v", r)
	}
}
