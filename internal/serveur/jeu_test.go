package serveur

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/pack"
	"github.com/Tchyze/cof_dm/internal/store"
)

// Les trois sortes de fichiers d'un jeu : import, essai, choix du MJ, retrait, export. Tout est inventé.

const bestiaireDigues = `{` + enTeteEssai + `,"partie":"bestiaire","revision":"4","monstres":[
 {"nom":"Loutre grise","ref":"c-loutre","source":"officiel","pv":9,"valeurs":{"v.parade":8,"carac.aplomb":2},
  "attaques":[{"nom":"Dents","type":"perche","bonus":2,"dm":"1d4","type_degats":"eau"}],"ressources":{"nerf":{"max":3}}},
 {"nom":"Héron","pv":4},{"nom":"Héron","pv":6}]}`

const extraDigues = `{` + enTeteEssai + `,"partie":"extra","revision":"2","extra":{"cle":"hautes_eaux","nom":"Hautes eaux"},"parcours":{"elements":[
 {"type":"guilde","ref":"x-ecluse","nom":"Éclusier","rangs":[{"nom":"Vanne","action":{"genre":"attaque","attaque":"perche","degats":"1d8"}}]}]}}`

type brut = map[string]any

func (b *banc) jeu() brut {
	b.t.Helper()
	c, v := b.local("GET", "/api/pack/jeu", nil)
	if c != 200 {
		b.t.Fatalf("jeu : %d %v", c, v)
	}
	return v
}

func (b *banc) importer(attendu int, url string, corps any) brut {
	b.t.Helper()
	c, v := b.local("POST", "/api/pack/import"+url, corps)
	if c != attendu {
		b.t.Fatalf("import%s : %d %s", url, c, toJSON(v))
	}
	return v
}

// exporter : le texte d'un fichier du jeu.
func (b *banc) exporter(url string) string {
	b.t.Helper()
	c, v := b.local("GET", url, nil)
	if c != 200 {
		b.t.Fatalf("export %s : %d %v", url, c, v)
	}
	data, _ := json.Marshal(v)
	return string(data)
}

func TestJeuTroisSortes(t *testing.T) {
	b := nouveau(t)
	// un bestiaire ou un extra seul demande les règles
	for _, f := range []string{bestiaireDigues, extraDigues} {
		if v := b.importer(422, "", fichiersTest("f.json", f)); !strings.Contains(v["detail"].(string), "manque le fichier des règles") {
			t.Fatalf("sans règles : %v", v)
		}
	}
	v := b.importer(200, "", reglesDigues)
	if s := toJSON(v["sortes"]); s != `[{"elements":1,"fichiers":1,"sorte":"regles"}]` {
		t.Fatalf("sortes : %s", s)
	}
	// l'essai compte sans rien écrire
	ensemble := fichiersTest("x.json", extraDigues, "b.json", bestiaireDigues)
	v = b.importer(200, "?essai=1", ensemble)
	if v["essai"] != true || v["monstres"].(brut)["crees"] != 3.0 || v["bilan"].(brut)["nouveaux"] != 1.0 || len(v["avertissements"].([]any)) != 1 ||
		toJSON(v["sortes"]) != `[{"elements":1,"extra":"hautes_eaux","fichiers":1,"nom":"Hautes eaux","sorte":"extra"},{"fichiers":1,"monstres":3,"sorte":"bestiaire"}]` {
		t.Fatalf("essai : %s", toJSON(v))
	}
	if j := b.jeu(); j["bestiaire"].(brut)["monstres"] != 0.0 || len(j["extras"].([]any)) != 0 {
		t.Fatalf("l'essai a écrit : %v", j)
	}
	b.importer(200, "", ensemble)
	j := b.jeu()
	if j["cle"] != "digues" || j["bestiaire"].(brut)["monstres"] != 3.0 || j["bestiaire"].(brut)["revision"] != "4" ||
		toJSON(j["extras"]) != `[{"a_la_main":0,"cle":"hautes_eaux","elements":{"guilde":1},"equipement":0,"exemples":0,"monstres":0,"nom":"Hautes eaux","revision":"2"}]` {
		t.Fatalf("jeu installé : %s", toJSON(j))
	}
	// un autre jeu, une clé inconnue
	if v := b.importer(422, "", fichiersTest("b.json", strings.Replace(bestiaireDigues, `"cle":"digues"`, `"cle":"ecluses"`, 1))); !strings.Contains(toJSON(v), "autre jeu") {
		t.Fatalf("autre jeu : %v", v)
	}
	v = b.importer(422, "", fichiersTest("b.json", strings.Replace(bestiaireDigues, `"type":"perche"`, `"type":"gaffe"`, 1)))
	if _, m := erreursDe(v); m["|monstres.0.attaques.0.type"] == nil || !strings.Contains(toJSON(m), "perche") {
		t.Fatalf("clé inconnue : %v", v)
	}
	// le pack des écrans dit les extras, sans leur contenu ; rien ne dit aux joueurs d'où vient un élément
	if _, v := b.local("GET", "/api/pack", nil); toJSON(v["pack"].(brut)["extras"]) != `[{"cle":"hautes_eaux","nom":"Hautes eaux","revision":"2"}]` {
		t.Fatalf("pack des écrans : %v", v["pack"])
	}
}

// Les fichiers exportés se réimportent tels quels, dans ce même univers comme dans un neuf.
func TestJeuAllerRetour(t *testing.T) {
	b, autre := nouveau(t), nouveau(t)
	b.importer(200, "", fichiersTest("r.json", reglesDigues, "e.json", elementsDigues, "x.json", extraDigues, "b.json", bestiaireDigues))
	b.local("POST", "/api/bestiaire", brut{"nom": "Du MJ", "pv": 2})
	b.local("POST", "/api/pack/parcours", brut{"type": "guilde", "nom": "Du MJ aussi"})
	fichiers := []string{"/api/pack/export/regles", "/api/pack/export/bestiaire", "/api/pack/export/extras/hautes_eaux"}
	var l []string
	for _, u := range fichiers {
		x := b.exporter(u)
		if strings.Contains(x, `"recu"`) || strings.Contains(x, `"id"`) {
			t.Fatalf("%s garde ce qui tient à l'univers : %s", u, x)
		}
		l = append(l, u, x)
	}
	v := b.importer(200, "", fichiersTest(l...))
	if v["bilan"].(brut)["identiques"] != 4.0 || v["bilan"].(brut)["nouveaux"] != 0.0 || v["monstres"].(brut)["identiques"] != 4.0 || v["monstres"].(brut)["crees"] != 0.0 {
		t.Fatalf("réimport au même endroit : %s", toJSON(v))
	}
	autre.importer(200, "", fichiersTest(l[4], l[5], l[2], l[3], l[0], l[1]))
	for _, u := range append(fichiers, "/api/pack/export") {
		if x, y := b.exporter(u), autre.exporter(u); x != y {
			t.Errorf("%s diffère :\n%s\n%s", u, x, y)
		}
	}
	// le jeu entier en un fichier, et la bibliothèque, par le même bouton
	for _, u := range []string{"/api/pack/export", "/api/bibliotheque"} {
		neuf := nouveau(t)
		neuf.importer(200, "", fichiersTest("f.json", b.exporter(u)))
		if x, y := toJSON(b.jeu()["extras"]), toJSON(neuf.jeu()["extras"]); x != y {
			t.Errorf("%s : %s, %s attendu", u, y, x)
		}
	}
	for _, u := range []string{"/api/pack/export/extras/nul", "/api/pack/export/extras/constructor"} {
		if c, _ := b.local("GET", u, nil); c != 404 {
			t.Errorf("%s : %d", u, c)
		}
	}
}

// Ce que le MJ a modifié reste, sauf s'il choisit la version du fichier, un par un ou en bloc.
func TestJeuModifies(t *testing.T) {
	b := nouveau(t)
	tout := []string{"r.json", reglesDigues, "x.json", extraDigues, "b.json", bestiaireDigues}
	b.importer(200, "", fichiersTest(tout...))
	var monstres []brut
	_, v := b.local("GET", "/api/bestiaire", nil)
	_ = json.Unmarshal([]byte(v["_liste"].(string)), &monstres)
	i := slices.IndexFunc(monstres, func(m brut) bool { return m["pv"] == 6.0 })
	heron := monstres[i]
	heron["pv"], heron["recu"] = 60, "" // la marque ne se saisit pas
	if c, v := b.local("PUT", fmt.Sprintf("/api/bestiaire/%v", heron["id"]), heron); c != 200 {
		t.Fatalf("modifier : %d %v", c, v)
	}
	_, v = b.local("GET", "/api/pack/parcours", nil)
	eclusier := v["elements"].([]any)[slices.IndexFunc(v["elements"].([]any), func(x any) bool { return x.(brut)["nom"] == "Éclusier" })].(brut)
	eclusier["description"] = "Le mien."
	if c, v := b.local("PUT", fmt.Sprintf("/api/pack/parcours/%v", eclusier["id"]), eclusier); c != 200 {
		t.Fatalf("modifier : %d %v", c, v)
	}
	v = b.importer(200, "", fichiersTest(tout...))
	if len(v["bilan"].(brut)["gardes"].([]any)) != 1 || len(v["monstres"].(brut)["gardes"].([]any)) != 1 || strings.Contains(toJSON(v), `"incertain":true`) {
		t.Fatalf("gardés : %s", toJSON(v))
	}
	pv := func() any {
		_, v := b.local("GET", fmt.Sprintf("/api/bestiaire/%v", heron["id"]), nil)
		return v["pv"]
	}
	if pv() != 60.0 {
		t.Fatal("la version du MJ est écrasée")
	}
	corps := fichiersTest(tout...)
	corps["remplacer"] = []string{fmt.Sprintf("monstres:%v", heron["id"])}
	v = b.importer(200, "", corps)
	if len(v["bilan"].(brut)["gardes"].([]any)) != 1 || v["monstres"].(brut)["remplaces"] != 1.0 || pv() != 6.0 {
		t.Fatalf("un seul remplacé : %s", toJSON(v))
	}
	v = b.importer(200, "?modifies=remplacer", fichiersTest(tout...))
	if v["bilan"].(brut)["remplaces"] != 1.0 {
		t.Fatalf("tout remplacé : %s", toJSON(v))
	}
	corps["remplacer"] = "tout"
	b.importer(422, "", corps)
}

// De nouvelles règles sans une clé dont l'univers se sert : dit avant d'écrire, et rien n'est effacé.
func TestJeuCasse(t *testing.T) {
	b := nouveau(t)
	b.importer(200, "", fichiersTest("r.json", reglesDigues, "b.json", bestiaireDigues))
	pj := b.fiche("pj", "Sève-Vive", brut{})
	f := fmt.Sprintf("/api/entites/%v/feuille", pj)
	if c, v := b.local("PUT", f, brut{"ressources": brut{"seve": brut{"actuel": 4, "max": 5}, "nerf": brut{"actuel": 1, "max": 2}}}); c != 200 {
		t.Fatalf("feuille : %d %v", c, v)
	}
	neuves := fichiersTest("r.json", remplacer(t, reglesDigues, `,{"cle":"nerf","nom":"Nerf","max_saisi":true}`, "", `{"cle":"eau","nom":"Eau"}`, `{"cle":"boue","nom":"Boue"}`))
	v := b.importer(200, "?essai=1", neuves)
	casse := toJSON(v["casse"])
	if len(v["casse"].([]any)) != 2 || !strings.Contains(casse, "Loutre grise") || !strings.Contains(casse, "« eau »") || !strings.Contains(casse, "PJ « Sève-Vive » : « Nerf »") || len(v["a_confirmer"].([]any)) != 1 {
		t.Fatalf("essai : %s", toJSON(v))
	}
	if v = b.importer(409, "", neuves); v["confirmer"] != true || len(v["casse"].([]any)) != 2 {
		t.Fatalf("sans confirmer : %v", v)
	}
	if _, v := b.local("GET", "/api/pack", nil); len(v["pack"].(brut)["ressources"].([]any)) != 2 {
		t.Fatal("les règles ont changé sans confirmation")
	}
	b.importer(200, "?confirmer=1", neuves)
	// l'univers le dit, garde tout, et l'export du bestiaire reste réimportable
	if j := b.jeu(); toJSON(j["hors_regles"]) != `["Loutre grise"]` {
		t.Fatalf("hors des règles : %v", j)
	}
	if !strings.Contains(b.exporter("/api/bibliotheque"), `"nerf"`) {
		t.Fatal("la valeur du monstre est perdue")
	}
	x := b.exporter("/api/pack/export/bestiaire")
	if strings.Contains(x, `"nerf"`) || strings.Contains(x, `"eau"`) || !strings.Contains(x, "Dents") {
		t.Fatalf("export du bestiaire : %s", x)
	}
	b.importer(200, "?essai=1", fichiersTest("b.json", x))
	// déjà signalé : le même import ne le redit pas
	if v := b.importer(200, "", neuves); len(v["casse"].([]any)) != 0 {
		t.Fatalf("redit : %v", v["casse"])
	}
	// les attaques d'un type disparu passent dans les notes à l'export ; un élément qui ne tient plus est refusé
	sans := remplacer(t, reglesDigues, `"cle":"perche","nom":"Perche"`, `"cle":"gaffe","nom":"Gaffe"`)
	b.importer(200, "?confirmer=1", fichiersTest("r.json", sans))
	if x := b.exporter("/api/pack/export/bestiaire"); strings.Contains(x, `"perche"`) || !strings.Contains(x, "hors des règles : Dents") {
		t.Fatalf("attaque hors des règles : %s", x)
	}
	b.importer(200, "?confirmer=1", fichiersTest("r.json", reglesDigues, "x.json", extraDigues))
	if v := b.importer(422, "?essai=1", fichiersTest("r.json", sans)); !strings.Contains(toJSON(v["elements"]), "Éclusier") || !strings.Contains(v["detail"].(string), "Importez ensemble") {
		t.Fatalf("élément qui ne tient plus : %v", v)
	}
	b.importer(200, "?essai=1", fichiersTest("r.json", sans, "x.json", strings.Replace(extraDigues, `"attaque":"perche"`, `"attaque":"gaffe"`, 1)))
}

func TestJeuRetirerExtra(t *testing.T) {
	b := nouveau(t)
	b.importer(200, "", fichiersTest("r.json", reglesDigues, "x.json", extraDigues))
	pj := b.fiche("pj", "Sève-Vive", brut{})
	f := fmt.Sprintf("/api/entites/%v/feuille", pj)
	if c, v := b.local("PUT", f, brut{"voies": []any{brut{"nom": "Éclusier", "ref": "x-ecluse", "rang": 1}}}); c != 200 {
		t.Fatalf("feuille : %d %v", c, v)
	}
	c, v := b.local("DELETE", "/api/pack/extras/hautes_eaux", nil)
	if c != 409 || toJSON(v["utilise_par"]) != `[{"elements":["Éclusier"],"nom":"Sève-Vive"}]` || v["confirmer"] != nil {
		t.Fatalf("extra dont un PJ se sert : %d %v", c, v)
	}
	b.local("PUT", f, brut{"voies": []any{}})
	if c, v := b.local("DELETE", "/api/pack/extras/hautes_eaux", nil); c != 200 || v["elements"] != 1.0 || len(b.jeu()["extras"].([]any)) != 0 {
		t.Fatalf("retrait : %d %v", c, v)
	}
	if c, _ := b.local("DELETE", "/api/pack/extras/hautes_eaux", nil); c != 404 {
		t.Fatalf("second retrait : %d", c)
	}
}

// Une liste de monstres d'avant s'importe par le même bouton ; un bestiaire trop vieux est rejeté, ligne à ligne.
func TestJeuAnciensMonstres(t *testing.T) {
	b := nouveau(t)
	v := b.importer(200, "", fichiersTest("m.json", `{"monstres":[{"nom":"Loup","pv":3,"valeurs":{}},{"nom":"Vieux","pv":3}]}`))
	if v["monstres"].(brut)["crees"] != 1.0 || len(v["rejets"].([]any)) != 1 || v["bilan"] != nil {
		t.Fatalf("liste de monstres : %s", toJSON(v))
	}
	b.importer(422, "", fichiersTest("m.json", `[]`, "r.json", reglesDigues))
}

// Ce que l'export d'un monstre retire ne dépend pas de l'ordre des fautes.
func TestConforme(t *testing.T) {
	e, _ := examinerPack([]pack.Fichier{{Data: []byte(reglesDigues)}}, nil)
	b := nouveau(t)
	b.importer(200, "", reglesDigues)
	m, err := fiches.NormaliserMonstre([]byte(`{"nom":"Pieuvre","pv":4,"valeurs":{"v.nulle":1,"v.parade":3},"superieures":["zut","aplomb","nul"],"pertes":{"p":{"net":"1"}},
	 "ressources":{"zut":{"max":2},"nerf":{"max":1}},"resistances":[{"type":"eau","mode":"nul","valeur":0},{"type":"eau","mode":"sec","valeur":0},{"type":"feu","mode":"zut","valeur":0}],
	 "attaques":[{"nom":"A","type":"nul","dm":"1d4"},{"nom":"B","type":"perche","dm":"1d4","type_degats":"feu","valeurs_arme":{"x":1},"tables":{"net":"t"},"parts":[{"dm":"1d4","type_degats":"eau"},{"dm":"1d6","type_degats":"feu"}]},{"nom":"C","type":"zut","dm":"1"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	x := conforme(e.Pack, b.s.store.Pack().Combat, m)
	if l, _ := manquesMonstre(e.Pack, b.s.store.Pack().Combat, x); len(l) > 0 || len(x.Attaques) != 1 || x.Attaques[0].Nom != "B" || len(x.Resistances) != 1 ||
		len(x.Superieures) != 1 || len(x.Valeurs) != 1 || len(x.Ressources) != 1 || x.Attaques[0].TypeDegats != "" || !strings.Contains(x.Notes, "C") {
		t.Fatalf("%v\n%s", l, toJSON(x))
	}
}

// L'équipement voyage dans les fichiers des règles et des extras ; le MJ le lit en entier, un joueur jamais.
func TestJeuEquipement(t *testing.T) {
	b, autre := nouveau(t), nouveau(t)
	regles := strings.Replace(reglesDigues, `"parcours":`, `"equipement":[{"ref":"e1","nom":"Longue perche","categorie":"Armes","prix":{"po":2},"emplacement":"deux_mains","arme":{"type":"perche","dm":"1d6"}}],"parcours":`, 1)
	extra := strings.Replace(extraDigues, `"parcours":`, `"equipement":[{"nom":"Cirage","description":"Pour les bottes."}],"parcours":`, 1)
	suite := `{` + enTeteEssai + `,"partie":"elements","equipement":[{"nom":"Corde"}]}`
	v := b.importer(200, "", fichiersTest("r.json", regles, "x.json", extra, "s.json", suite))
	if x := v["bilan"].(brut)["equipement"].(brut); x["nouveaux"] != 3.0 {
		t.Fatalf("bilan : %v", x)
	}
	if s := toJSON(v["sortes"]); !strings.Contains(s, `"equipement":2`) || !strings.Contains(s, `"equipement":1`) {
		t.Fatalf("sortes : %s", s)
	}
	if j := toJSON(b.jeu()); !strings.Contains(j, `"equipement":2`) || !strings.Contains(j, `"equipement":1`) {
		t.Fatalf("jeu : %s", j)
	}
	lire := func(b *banc) []any {
		c, v := b.local("GET", "/api/pack/equipement", nil)
		if c != 200 {
			t.Fatalf("catalogue : %d", c)
		}
		return v["objets"].([]any)
	}
	l := lire(b)
	if len(l) != 3 || l[0].(brut)["ident"] != "ref:e1" || l[0].(brut)["arme"].(brut)["dm"] != "1d6" || l[2].(brut)["source"] != "Hautes eaux" || l[2].(brut)["extra"] != "hautes_eaux" {
		t.Fatalf("catalogue : %s", toJSON(l))
	}
	autre.importer(200, "", fichiersTest("r.json", b.exporter("/api/pack/export/regles"), "x.json", b.exporter("/api/pack/export/extras/hautes_eaux")))
	if x, y := toJSON(l), toJSON(lire(autre)); x != y {
		t.Fatalf("aller-retour :\n%s\n%s", x, y)
	}
	// le pack des écrans n'en dit rien
	if _, v := b.local("GET", "/api/pack", nil); strings.Contains(toJSON(v), "Longue perche") || strings.Contains(toJSON(v), "Cirage") {
		t.Fatal("le catalogue part avec le pack")
	}
	// une clé inconnue se dit dans son fichier
	v = b.importer(422, "", fichiersTest("x.json", strings.Replace(extra, `"nom":"Cirage"`, `"nom":"Cirage","prix":{"liard":1}`, 1)))
	if _, m := erreursDe(v); m["|equipement.0.prix.liard"] == nil {
		t.Fatalf("erreur : %v", v)
	}
	if c, _ := b.local("DELETE", "/api/pack/equipement?extra=hautes_eaux&ident=nom:cirage", nil); c != 200 || len(lire(b)) != 2 {
		t.Fatalf("retrait : %d", c)
	}
	if c, _ := b.local("DELETE", "/api/pack/equipement?ident=nom:cirage", nil); c != 404 {
		t.Fatalf("second retrait : %d", c)
	}
}

// Une feuille garde sa copie d'un objet : ni un catalogue changé, ni un objet retiré n'y touchent.
func TestJeuEquipementCopie(t *testing.T) {
	b := nouveau(t)
	avec := func(dm string) string {
		return strings.Replace(reglesDigues, `"parcours":`, `"equipement":[{"nom":"Longue perche","emplacement":"main_principale","arme":{"type":"perche","dm":"`+dm+`"}}],"parcours":`, 1)
	}
	b.importer(200, "", avec("1d6"))
	f := fmt.Sprintf("/api/entites/%v/feuille", b.fiche("pj", "Sève-Vive", brut{}))
	_, v := b.local("GET", "/api/pack/equipement", nil)
	o := v["objets"].([]any)[0].(brut)
	if c, v := b.local("PUT", f, brut{"inventaire": []any{brut{"nom": o["nom"], "quantite": 1, "porte": true, "emplacement": o["emplacement"], "arme": o["arme"]}}}); c != 200 {
		t.Fatalf("feuille : %d %v", c, v)
	}
	inventaire := func() string { _, v := b.local("GET", f, nil); return toJSON(v["inventaire"]) + toJSON(v["attaques"]) }
	avant := inventaire()
	if !strings.Contains(avant, "1d6") {
		t.Fatalf("copie : %s", avant)
	}
	b.importer(200, "", avec("2d6"))
	if x := inventaire(); x != avant {
		t.Fatalf("le catalogue a changé la feuille : %s", x)
	}
	if c, _ := b.local("DELETE", "/api/pack/equipement?ident=nom:longue+perche", nil); c != 200 || inventaire() != avant {
		t.Fatalf("retrait : %d", c)
	}
}

// Tout ce que porte une feuille et que les règles n'ont plus se dit, une fois chacun.
func TestJeuCassePartout(t *testing.T) {
	b := nouveau(t)
	plus := `"valeurs_arme":[{"cle":"poids","nom":"Poids","genre":"nombre","defaut":1}],"tables":[{"cle":"chocs","nom":"Chocs","des":"1d6","lignes":[{"de":1,"a":6,"texte":"Rien."}]}]`
	b.importer(200, "", reglesLanternes(t, plus))
	pj := b.fiche("pj", "Mèche-Vive", brut{})
	bonus := func(c string) any { return []any{brut{"cible": c, "valeur": 1}} }
	c, v := b.local("PUT", fmt.Sprintf("/api/entites/%v/feuille", pj), brut{
		"bourse":      brut{"meche": 3},
		"attaques":    []any{brut{"nom": "Croc", "type": "flamme", "dm": "1d6", "type_degats": "choc", "valeurs_arme": brut{"poids": 2}, "tables": brut{"critique": "chocs"}}},
		"resistances": []any{brut{"type": "suie", "mode": "fragile"}},
		"inventaire": []any{brut{"nom": "Charme", "porte": true, "emplacement": "breloque", "bonus": bonus("resiste.braise.tenace"),
			"utilisation": brut{"conso": "charges", "charges": brut{"restantes": 1, "max": 1, "recharge": "repos:nuit"}}}}})
	if c != 200 {
		t.Fatalf("feuille : %d %v", c, v)
	}
	u := fmt.Sprintf("/api/feuilles/%v/effets", pj)
	if c, v := b.local("POST", u, brut{"origine": "Voile", "effet": brut{"bonus": bonus("degats.jet"), "duree": brut{"genre": "repos", "repos": "pause"}}}); c != 200 {
		t.Fatalf("effet : %d %v", c, v)
	}
	var avant pack.Pack
	_ = json.Unmarshal([]byte(b.exporter("/api/pack/export")), &avant)
	vide := avant
	vide.Attaques, vide.ValeursArme, vide.Monnaies, vide.Emplacements, vide.Repos, vide.Combat, vide.Tables = nil, nil, nil, nil, nil, nil, nil
	f, _, err := b.s.store.LireFeuille(int64(pj))
	if err != nil {
		t.Fatal(err)
	}
	feuilles := []store.FeuilleRangee{{Nom: "Mèche-Vive", Data: f}}
	l := strings.Join(casseParRegles(store.EtatImport{Avant: &avant, Apres: &vide, Feuilles: feuilles}), "\n")
	for _, nom := range []string{"Flamme", "Choc", "Chocs", "Poids", "Mèche tressée", "Suie", "Fragile", "Breloque", "Braise", "Tenace", "Nuit complète", "Jet et tir", "Pause"} {
		if strings.Count(l, "« "+nom+" »") != 1 {
			t.Errorf("« %s » n'est pas dit une fois : %s", nom, l)
		}
	}
}

// Un monstre que le MJ garde n'est pas vérifié avec le bestiaire reçu : ce qu'il perd se dit.
func TestJeuCasseMonstreGarde(t *testing.T) {
	b := nouveau(t)
	b.importer(200, "", fichiersTest("r.json", reglesDigues, "b.json", strings.Replace(bestiaireDigues, `"source":"officiel",`, "", 1)))
	loutre := b.monstreNomme("Loutre grise")
	loutre["pv"] = 90
	if c, v := b.local("PUT", fmt.Sprintf("/api/bestiaire/%v", loutre["id"]), loutre); c != 200 {
		t.Fatalf("modifier : %d %v", c, v)
	}
	r := remplacer(t, reglesDigues, `{"cle":"eau","nom":"Eau"}`, `{"cle":"boue","nom":"Boue"}`)
	neufs := fichiersTest("r.json", r, "b.json", strings.NewReplacer(`"type_degats":"eau"`, `"type_degats":"boue"`, `"source":"officiel",`, "").Replace(bestiaireDigues))
	if v := b.importer(409, "", neufs); len(v["casse"].([]any)) != 1 || !strings.Contains(toJSON(v["casse"]), "Loutre grise") {
		t.Fatalf("monstre gardé : %s", toJSON(v))
	}
	neufs["remplacer"] = []string{fmt.Sprintf("monstres:%v", loutre["id"])}
	if v := b.importer(200, "", neufs); len(v["casse"].([]any)) != 0 {
		t.Fatalf("monstre remplacé : %s", toJSON(v))
	}
}

func (b *banc) monstreNomme(nom string) brut {
	b.t.Helper()
	var l []brut
	_, v := b.local("GET", "/api/bestiaire", nil)
	_ = json.Unmarshal([]byte(v["_liste"].(string)), &l)
	i := slices.IndexFunc(l, func(m brut) bool { return m["nom"] == nom })
	if i < 0 {
		b.t.Fatalf("« %s » n'est pas au bestiaire", nom)
	}
	return l[i]
}

// Ce que le MJ a modifié le reste après un export repris tel quel, et par l'ancienne route du bestiaire.
func TestJeuModifieApresExport(t *testing.T) {
	b := nouveau(t)
	sans := strings.Replace(bestiaireDigues, `"source":"officiel",`, "", 1)
	tout := fichiersTest("r.json", reglesDigues, "x.json", extraDigues, "b.json", sans)
	b.importer(200, "", tout)
	loutre := b.monstreNomme("Loutre grise")
	loutre["pv"] = 90
	b.local("PUT", fmt.Sprintf("/api/bestiaire/%v", loutre["id"]), loutre)
	_, v := b.local("GET", "/api/pack/parcours", nil)
	e := v["elements"].([]any)[slices.IndexFunc(v["elements"].([]any), func(x any) bool { return x.(brut)["nom"] == "Éclusier" })].(brut)
	e["description"] = "Le mien."
	b.local("PUT", fmt.Sprintf("/api/pack/parcours/%v", e["id"]), e)
	b.importer(200, "", fichiersTest("b.json", b.exporter("/api/pack/export/bestiaire"), "x.json", b.exporter("/api/pack/export/extras/hautes_eaux")))
	if v := b.importer(200, "?essai=1", tout); len(v["bilan"].(brut)["gardes"].([]any)) != 1 || len(v["monstres"].(brut)["gardes"].([]any)) != 1 {
		t.Fatalf("après un export repris : %s", toJSON(v))
	}
	var x brut
	_ = json.Unmarshal([]byte(sans), &x)
	c, v := b.local("POST", "/api/bestiaire/import", brut{"monstres": x["monstres"]})
	if c != 200 || len(v["gardes"].([]any)) != 1 || b.monstreNomme("Loutre grise")["pv"] != 90.0 {
		t.Fatalf("route du bestiaire : %d %s", c, toJSON(v))
	}
	if _, v := b.local("POST", "/api/bestiaire/import", `[{"nom":"Loup","pv":3,"valeurs":{}}]`); toJSON(v["rejets"]) != "[]" {
		t.Fatalf("sans rejet : %s", toJSON(v))
	}
}

// Un bestiaire de jeu sans « format » n'est pas une ancienne liste : le reste s'y perdrait sans un mot.
func TestJeuSansFormat(t *testing.T) {
	b := nouveau(t)
	b.importer(200, "", reglesDigues)
	v := b.importer(422, "", fichiersTest("b.json", strings.Replace(bestiaireDigues, `"format":"cof-dm-pack",`, "", 1)))
	if !strings.Contains(toJSON(v), "format") || b.jeu()["bestiaire"].(brut)["monstres"] != 0.0 {
		t.Fatalf("bestiaire sans format : %s", toJSON(v))
	}
}

// Le jeu entier et un bestiaire ensemble : leurs exemples et leurs règles à la main se suivent.
func TestJeuEntierEtBestiaire(t *testing.T) {
	porte := func(n string) string {
		return strings.Replace(bestiaireDigues, `"revision":"4"`, `"exemples":[{"nom":"`+n+`","genre":"attaque","origine":"calcule","monstre":"Héron","des":[3],"attendu":{"total":3}}],"a_la_main":[{"titre":"`+n+`","texte":"Au choix."}]`, 1)
	}
	b, neuf := nouveau(t), nouveau(t)
	b.importer(200, "", fichiersTest("r.json", reglesDigues, "b.json", porte("Un")))
	entier := b.exporter("/api/pack/export")
	neuf.importer(200, "", fichiersTest("r.json", entier, "b.json", porte("Deux")))
	j := neuf.jeu()["bestiaire"].(brut)
	if j["exemples"] != 2.0 || j["a_la_main"] != 2.0 {
		t.Fatalf("jeu entier et bestiaire : %s", toJSON(j))
	}
	// un bestiaire en morceaux, dont seul le second reprend un nom
	neuf = nouveau(t)
	neuf.importer(200, "", fichiersTest("r.json", entier, "b1.json", bestiaireDigues, "b2.json", `{`+enTeteEssai+`,"partie":"bestiaire","a_la_main":[{"titre":"Un","texte":"Neuf."}]}`))
	if j := neuf.jeu()["bestiaire"].(brut); j["exemples"] != 1.0 || j["a_la_main"] != 1.0 {
		t.Fatalf("en morceaux : %s", toJSON(j))
	}
	// une faute garde son fichier et son rang
	r := strings.Replace(reglesDigues, "{", `{"partie":"regles","bestiaire":{"a_la_main":[{"titre":"Un","texte":"x"},{"titre":"Deux","texte":""}]},`, 1)
	v := neuf.importer(422, "", fichiersTest("r.json", r, "b.json", porte("Un")))
	if _, m := erreursDe(v); m["r.json|bestiaire.a_la_main.1.texte"] == nil && m["|bestiaire.a_la_main.1.texte"] == nil {
		t.Fatalf("faute mal située : %s", toJSON(v))
	}
	// le même des deux côtés : une seule fois
	neuf = nouveau(t)
	neuf.importer(200, "", fichiersTest("r.json", entier, "b.json", porte("Un")))
	if j := neuf.jeu()["bestiaire"].(brut); j["exemples"] != 1.0 || j["a_la_main"] != 1.0 {
		t.Fatalf("le même deux fois : %s", toJSON(j))
	}
}

// Des éléments d'un extra que le pack ne connaît plus : l'export le nomme par sa clé et se réimporte.
func TestJeuExtraOrphelin(t *testing.T) {
	b := nouveau(t)
	b.importer(200, "", fichiersTest("r.json", reglesDigues, "x.json", extraDigues))
	if err := b.s.store.ChangerPack(func(p *pack.Pack) *pack.Pack { q := *p; q.Extras = nil; return &q }, "", ""); err != nil {
		t.Fatal(err)
	}
	neuf := nouveau(t)
	neuf.importer(200, "", b.exporter("/api/pack/export"))
	if x := toJSON(neuf.jeu()["extras"]); !strings.Contains(x, `"nom":"hautes_eaux"`) {
		t.Fatalf("extra orphelin : %s", x)
	}
}

// Un univers créé avec une liste dont un monstre ne se lit pas : il existe, et le MJ sait ce qui manque.
func TestJeuNouvelUniversRejets(t *testing.T) {
	b := nouvelleAppli(t, t.TempDir())
	c, v := b.local("POST", "/api/univers/nouveau", brut{"nom": "Neuf", "fichiers": []any{
		brut{"nom": "m.json", "texte": `{"monstres":[{"nom":"Loup","pv":3,"valeurs":{}},{"nom":"Vieux","pv":3}]}`}}})
	if x, _ := v["avertissement"].(string); c != 200 || !strings.Contains(x, "Vieux") || strings.Contains(x, "Loup") {
		t.Fatalf("univers neuf : %d %s", c, toJSON(v))
	}
}
