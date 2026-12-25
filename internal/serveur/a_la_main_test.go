package serveur

import (
	"net/url"
	"strings"
	"testing"
)

// Les règles « à jouer à la main » : dans chaque fichier, gardées d'un import à l'autre, exportées, et jamais
// chez un joueur.
func TestALaMain(t *testing.T) {
	b := nouveau(t)
	regle := func(titre, texte string) string {
		return `"a_la_main":[{"titre":"` + titre + `","texte":"` + texte + `","livre":"Lanternes","page":7}]`
	}
	dans := func(fichier, ajout string) string {
		return strings.TrimSuffix(strings.TrimSpace(fichier), "}") + "," + ajout + "}"
	}
	v := b.importer(200, "", fichiersTest("r.json", reglesLanternes(t, regle("La marée", "Elle monte.")),
		"b.json", dans(bestiaireLanternes, regle("Les nids", "Un nid par ruelle.")), "x.json", dans(extraLanternes, regle("Le vent", "Il tourne."))))
	if n := strings.Count(toJSON(v["sortes"]), `"a_la_main":1`); n != 3 {
		t.Fatalf("aperçu : %s", toJSON(v["sortes"]))
	}
	lire := func(b *banc) string {
		c, v := b.local("GET", "/api/pack/a-la-main", nil)
		if c != 200 {
			t.Fatal(c, v)
		}
		out := ""
		for _, x := range v["regles"].([]any) {
			x := x.(brut)
			out += x["fichier"].(brut)["sorte"].(string) + ":" + x["titre"].(string) + ":" + x["texte"].(string) + " "
		}
		return out
	}
	if s := lire(b); s != "regles:La marée:Elle monte. bestiaire:Les nids:Un nid par ruelle. extra:Le vent:Il tourne. " {
		t.Fatal(s)
	}
	if j := toJSON(b.jeu()); strings.Count(j, `"a_la_main":1`) != 3 {
		t.Fatal(j)
	}
	// l'aller-retour, dans un autre univers
	var l []string
	for _, u := range []string{"regles", "bestiaire", "extras/large"} {
		l = append(l, u+".json", b.exporter("/api/pack/export/"+u))
	}
	b2 := nouveau(t)
	b2.importer(200, "", fichiersTest(l...))
	if lire(b2) != lire(b) {
		t.Fatalf("aller-retour : %s", lire(b2))
	}
	// un réimport met à jour et garde le reste
	b.importer(200, "", fichiersTest("r.json", reglesLanternes(t, regle("la marée", "Elle descend."))))
	b.importer(200, "", fichiersTest("r.json", reglesLanternes(t, regle("Le froid", "Il mord."))))
	if s := lire(b); !strings.HasPrefix(s, "regles:la marée:Elle descend. regles:Le froid:Il mord. bestiaire:") {
		t.Fatal(s)
	}
	u := "/api/pack/a-la-main?sorte=regles&titre=" + url.QueryEscape("la marée")
	if c, _ := b.local("DELETE", u, nil); c != 200 || strings.Contains(lire(b), "marée") {
		t.Fatal(c, lire(b))
	}
	if c, _ := b.local("DELETE", u, nil); c != 404 {
		t.Fatal(c)
	}
	// ni dans le pack des écrans, ni dans celui des joueurs
	if _, v := b.local("GET", "/api/pack", nil); strings.Contains(toJSON(v), "Il mord") {
		t.Fatal("part avec le pack des écrans")
	}
	if strings.Contains(toJSON(b.s.filtre(b.s.store.Pack().Pack).vue), "Il mord") {
		t.Fatal("part chez les joueurs")
	}
}
