package jets

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/des"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// preparer : les jets d'un pack inventé (« veine » : sa seule ressource).
func preparer(t *testing.T, jets string) map[string]*Jet {
	t.Helper()
	p := pack.Vide()
	p.Ressources = []pack.Ressource{{Cle: "veine", Nom: "Veine", MaxSais: true}}
	if err := json.Unmarshal([]byte(jets), &p.Jets); err != nil {
		t.Fatal(err)
	}
	prog, err := p.Compiler()
	if err != nil {
		t.Fatal(err)
	}
	return Preparer(p, prog)
}

// file : les dés à venir ; en lancer un de plus, ou en laisser un, est une erreur.
func file(t *testing.T, l ...int) func() {
	t.Helper()
	avant := des.De
	des.De = func(f int) int {
		if len(l) == 0 || l[0] > f {
			t.Fatalf("d%d non prévu (reste %v)", f, l)
		}
		v := l[0]
		l = l[1:]
		return v
	}
	return func() {
		t.Helper()
		des.De = avant
		if len(l) > 0 {
			t.Fatalf("dés non lancés : %v", l)
		}
	}
}

// Les quatre familles (d20, sous la valeur, réserve, 2d6), telles que l'ADR 0001 les écrit : chaque
// bloc y est un jet complet, et ses cas y sont notés en commentaire.
func TestCasDeLADR(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "adr", "0001-pack-systeme.md"))
	if err != nil {
		t.Fatal(err)
	}
	blocs := regexp.MustCompile("(?s)```json\n(\\{\"cle\".*?)\n```\n+<!-- cas:(\\w+)\n(.*?)\n-->").FindAllStringSubmatch(string(raw), -1)
	if len(blocs) != 5 {
		t.Fatalf("%d blocs dans l'ADR, attendu 5", len(blocs))
	}
	for _, b := range blocs {
		j := preparer(t, "["+b[1]+"]")[b[2]]
		if j == nil {
			t.Fatalf("jet %s absent", b[2])
		}
		for i, ligne := range strings.Split(b[3], "\n") {
			var cas struct {
				Variante string
				Ctx      map[string]int
				Des      [][]int
				Suite    []int
				Dizaines []int
				Total    int
				Marge    *int
				Palier   string
			}
			if err := json.Unmarshal([]byte(ligne), &cas); err != nil {
				t.Fatal(err)
			}
			d := Demande{Valeurs: map[string]any{}}
			for k, v := range cas.Ctx {
				if x, ok := strings.CutPrefix(k, "p."); ok {
					d.Parametres = map[string]int{x: v}
					continue
				}
				d.Valeurs[k] = v
			}
			if cas.Variante != "" {
				d.Variantes = []string{cas.Variante}
			}
			// un chiffre de dizaine se lance au d10 : 0 est la face « 10 »
			chiffres := []int{}
			for _, c := range cas.Dizaines {
				chiffres = append(chiffres, (c+9)%10+1)
			}
			finir := file(t, slices.Concat(cas.Des[0], chiffres, slices.Concat(cas.Des[1:]...), cas.Suite)...)
			r, err := j.Lancer(d)
			finir()
			if err != nil || r.Total != cas.Total || r.Verdict.Cle != cas.Palier || (cas.Marge != nil && r.Marge != *cas.Marge) {
				t.Errorf("%s, cas %d : %+v %v, attendu %s", b[2], i+1, r, err, ligne)
			}
		}
	}
}

const jetD20 = `[{"cle":"attaque","des":[{"nombre":"1","faces":"20"}],"modificateur":"bonus + divers","seuil":"defense",
 "paliers":[{"cle":"maladresse","si":"nat == 1","reussite":false,"rang":0},{"cle":"critique","si":"faces == 20 && nat >= crit","reussite":true,"rang":2,"degats":{"facteur":3,"sur":"total"}},
  {"cle":"touche","si":"reussi","reussite":true,"rang":1},{"cle":"rate","si":"true","reussite":false,"rang":0}],
 "variantes":[{"cle":"avantage","nom":"Avantage","des":[{"nombre":"2","faces":"20","garder":{"quoi":"haut","nombre":"1"}}]},
  {"cle":"desavantage","des":[{"nombre":"2","faces":"20","garder":{"quoi":"bas","nombre":"1"}}]}],
 "depenses":[{"cle":"chance","ressource":"veine","genre":"ajouter","valeur":"6"},{"cle":"reprise","ressource":"veine","cout":"2","genre":"relancer","si":"!reussi"},
  {"cle":"forcer","ressource":"veine","cout":"marge + 1","genre":"palier","palier":"critique","si":"reussi"}]}]`

func demandeD20() Demande {
	return Demande{Valeurs: map[string]any{"bonus": 4, "divers": 0, "defense": 14, "crit": 19}}
}

func TestD20(t *testing.T) {
	j := preparer(t, jetD20)["attaque"]
	for _, c := range []struct {
		nom       string
		des       []int
		facesMax  int
		variantes []string
		saisie    []int
		total     int
		palier    string
		refus     bool
	}{
		{nom: "égalité", des: []int{10}, total: 14, palier: "touche"},
		{nom: "critique étendu", des: []int{19}, total: 23, palier: "critique"},
		{nom: "dé réduit, sans critique", des: []int{12}, facesMax: 12, total: 16, palier: "touche"},
		{nom: "avantage", des: []int{4, 13}, variantes: []string{"avantage"}, total: 17, palier: "touche"},
		{nom: "désavantage", des: []int{4, 13}, variantes: []string{"desavantage"}, total: 8, palier: "rate"},
		{nom: "avantage et dé réduit", des: []int{8, 3}, facesMax: 8, variantes: []string{"avantage"}, total: 12, palier: "rate"},
		{nom: "vrai dé", saisie: []int{10}, total: 14, palier: "touche"},
		{nom: "vrai dé gardé d'un avantage", saisie: []int{11}, variantes: []string{"avantage"}, total: 15, palier: "touche"},
		{nom: "vrai dé absent", saisie: []int{}, refus: true},
		{nom: "vrai dé trop grand", saisie: []int{21}, refus: true},
		{nom: "vrai dé réduit trop grand", saisie: []int{13}, facesMax: 12, refus: true},
		{nom: "variante inconnue", variantes: []string{"bénie"}, refus: true},
	} {
		d := demandeD20()
		d.FacesMax, d.Variantes, d.Saisie = c.facesMax, c.variantes, c.saisie
		finir := file(t, c.des...)
		r, err := j.Lancer(d)
		finir()
		if c.refus != (err != nil) || (!c.refus && (r.Total != c.total || r.Verdict.Cle != c.palier)) {
			t.Errorf("%s : %+v %v", c.nom, r, err)
		}
	}
	if v, ok := j.Meilleur(nil); !ok || v.Cle != "critique" || v.Degats.Facteur != 3 {
		t.Errorf("meilleur palier : %+v", v)
	}
	if v := fmt.Sprint(j.Variantes()); v != "[[avantage Avantage] [desavantage desavantage]]" {
		t.Errorf("variantes : %s", v)
	}
}

func TestDepenses(t *testing.T) {
	j, d := preparer(t, jetD20)["attaque"], demandeD20()
	lancer := func(nat int) Resultat {
		t.Helper()
		x := d
		x.Saisie = []int{nat}
		r, err := j.Lancer(x)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	r, err := j.Depenser("chance", d, lancer(5))
	if err != nil || r.Total != 15 || r.Verdict.Cle != "touche" || r.Modificateur != 4 || r.Ajout != 6 {
		t.Fatalf("chance : %+v %v", r, err)
	}
	if _, err := j.Depenser("chance", d, r); err == nil {
		t.Fatal("la même dépense deux fois")
	}
	// le total ne peut rien contre un échec qui ne tient qu'au dé, même quand le total suffisait
	haut := demandeD20()
	haut.Valeurs["bonus"], haut.Saisie = 30, []int{1}
	un, err := j.Lancer(haut)
	if err != nil || un.Verdict.Cle != "maladresse" || !un.Verdict.DuDe {
		t.Fatalf("un naturel : %+v %v", un, err)
	}
	if _, err := j.Depenser("chance", haut, un); err == nil {
		t.Fatal("chance sur un échec naturel")
	}
	// un raté ordinaire tient au total ; relancer sert aussi sur un échec naturel
	if rate := lancer(5); rate.Verdict.DuDe {
		t.Fatalf("un raté ordinaire : %+v", rate)
	}
	finir := file(t, 19)
	r, err = j.Depenser("reprise", d, lancer(1))
	finir()
	if err != nil || r.Nat != 19 || r.Verdict.Cle != "critique" {
		t.Fatalf("relance : %+v %v", r, err)
	}
	touche := lancer(12)
	if _, cout, err := j.Possible("forcer", d, touche); err != nil || cout != 3 {
		t.Fatalf("coût calculé : %d %v", cout, err)
	}
	if r, err = j.Depenser("forcer", d, touche); err != nil || r.Verdict.Cle != "critique" || r.Total != 16 {
		t.Fatalf("palier forcé : %+v %v", r, err)
	}
	if _, _, err := j.Possible("reprise", d, touche); err == nil {
		t.Fatal("« si » non respecté")
	}
	if _, _, err := j.Possible("magot", d, touche); err == nil {
		t.Fatal("dépense inconnue")
	}
}

func TestReserveEtRelances(t *testing.T) {
	l := preparer(t, `[
	 {"cle":"cumule","des":[{"nombre":"2","faces":"6","explose":{"si":"de == 6","max":2}}]},
	 {"cle":"remplace","des":[{"nombre":"2","faces":"6","relance":{"si":"de <= 2","max":1}}]},
	 {"cle":"meles","des":[{"nombre":"2","faces":"6"},{"nombre":"1","faces":"10"}],"garder":{"quoi":"haut","nombre":"2"},"saisie":"chaque"},
	 {"cle":"compte","des":[{"nombre":"carac","faces":"6"}],"vaut":"de >= 5","seuil":"difficulte","saisie":"valeur",
	  "paliers":[{"cle":"drame","si":"total == 0 && combien(1) >= 2","reussite":false,"rang":0},{"cle":"oui","si":"reussi","reussite":true,"rang":1},{"cle":"non","si":"true","reussite":false,"rang":0}]},
	 {"cle":"total","des":[{"nombre":"2","faces":"6"}],"modificateur":"carac","saisie":"total"}]`)
	lancer := func(cle string, d Demande, attendu string, des ...int) {
		t.Helper()
		finir := file(t, des...)
		r, err := l[cle].Lancer(d)
		finir()
		if s := fmt.Sprintf("%d %s", r.Total, r.Verdict.Cle); err != nil || strings.TrimSpace(s) != attendu {
			t.Errorf("%s : %q %v, attendu %q", cle, s, err, attendu)
		}
	}
	refuse := func(cle string, d Demande) {
		t.Helper()
		if r, err := l[cle].Lancer(d); err == nil {
			t.Errorf("%s : accepté, %+v", cle, r)
		}
	}
	val := func(m map[string]any, saisie ...int) Demande { return Demande{Valeurs: m, Saisie: saisie} }
	lancer("cumule", Demande{}, "21", 6, 6, 6, 3)
	lancer("remplace", Demande{}, "6", 1, 2, 4)
	lancer("meles", Demande{}, "13", 2, 5, 8)
	lancer("meles", val(nil, 2, 5, 8), "13")
	refuse("meles", val(nil, 2, 5))
	refuse("meles", val(nil, 2, 5, 8, 1))
	refuse("meles", val(nil, 2, 7, 8))
	pool := func(n int, saisie ...int) Demande { return val(map[string]any{"carac": n, "difficulte": 2}, saisie...) }
	lancer("compte", pool(3), "2 oui", 5, 6, 1)
	lancer("compte", pool(3), "0 drame", 1, 2, 1)
	lancer("compte", pool(0), "0 non")
	lancer("compte", pool(-4), "0 non")
	lancer("compte", pool(5, 3), "3 oui")
	refuse("compte", pool(101))
	refuse("compte", pool(5, 1, 2))
	lancer("total", val(map[string]any{"carac": 2}, 9), "11")
}

// Une explosion sans fin s'arrête.
func TestRelancesBornees(t *testing.T) {
	avant := des.De
	defer func() { des.De = avant }()
	des.De = func(f int) int { return f }
	for _, mode := range []string{"cumule", "ajoute"} {
		j := preparer(t, `[{"cle":"x","des":[{"nombre":"100","faces":"6","explose":{"si":"de == 6","mode":"`+mode+`"}}]}]`)["x"]
		r, err := j.Lancer(Demande{})
		attendu := map[string]int{"cumule": 100 * 21 * 6, "ajoute": 120 * 6}[mode]
		if err != nil || r.Total != attendu {
			t.Errorf("%s : %d %v, attendu %d", mode, r.Total, err, attendu)
		}
	}
}

func TestDizaines(t *testing.T) {
	j := preparer(t, `[
	 {"cle":"bas","des":[{"nombre":"1","faces":"100","dizaines":{"plus":"bonus_des","garder":"bas"}}],"seuil":"valeur","sens":"au_plus",
	  "paliers":[{"cle":"ok","si":"reussi","reussite":true,"rang":1},{"cle":"non","si":"true","reussite":false,"rang":0}],
	  "localisation":{"formule":"unite * 10 + dizaine","zones":[{"de":0,"a":49,"nom":"Haut"},{"de":50,"a":99,"nom":"Bas"}]}},
	 {"cle":"haut","des":[{"nombre":"1","faces":"100","dizaines":{"plus":"bonus_des","garder":"haut"}}],"saisie":"chaque"}]`)
	lire := func(cle string, plus int, saisie []int, des ...int) Resultat {
		t.Helper()
		finir := file(t, des...)
		r, err := j[cle].Lancer(Demande{Valeurs: map[string]any{"bonus_des": plus, "valeur": 60}, Saisie: saisie})
		finir()
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	// d100 = 74, dizaines 8 (face 8) et 0 (face 10) : 84 et « 04 » ; on garde la plus basse
	if r := lire("bas", 2, nil, 74, 8, 10); r.Total != 4 || r.Nat != 4 || r.Verdict.Cle != "ok" || r.Localisation != "Haut" {
		t.Errorf("bas : %+v", r)
	}
	// 00 avec l'unité 0 vaut 100 : jamais la plus basse
	if r := lire("bas", 1, nil, 30, 10); r.Total != 30 {
		t.Errorf("0 + unité 0 : %+v", r)
	}
	if r := lire("haut", 1, []int{50, 0}); r.Total != 100 {
		t.Errorf("« 00 » le plus haut : %+v", r)
	}
	// l'échec ne localise pas
	if r := lire("bas", 0, nil, 71); r.Total != 71 || r.Verdict.Reussite || r.Localisation != "" {
		t.Errorf("sans dizaine, échec : %+v", r)
	}
	// dizaine et unité se lisent sur le dé gardé ; un 100 se lit 0 et 0
	if r := lire("bas", 1, nil, 100, 10); r.Total != 100 {
		t.Errorf("100 : %+v", r)
	}
	// saisie « chaque » : le d100, puis le chiffre de chaque dizaine
	if r := lire("haut", 2, []int{34, 9, 2}); r.Total != 94 {
		t.Errorf("chaque : %+v", r)
	}
	for _, mal := range [][]int{{34, 9}, {34, 10, 2}, {34, 9, 2, 1}} {
		if _, err := j["haut"].Lancer(Demande{Valeurs: map[string]any{"bonus_des": 2}, Saisie: mal}); err == nil {
			t.Errorf("saisie %v acceptée", mal)
		}
	}
	// saisie « garde » : le résultat gardé, sans chiffres
	if r := lire("bas", 2, []int{24}); r.Total != 24 {
		t.Errorf("garde : %+v", r)
	}
	if _, err := j["bas"].Lancer(Demande{Valeurs: map[string]any{"bonus_des": 11, "valeur": 60}}); err == nil {
		t.Error("trop de dizaines")
	}
}

func TestOpposition(t *testing.T) {
	j := preparer(t, `[{"cle":"a","des":[{"nombre":"1","faces":"100"}],"seuil":"valeur","sens":"au_plus",
	 "opposition":{"jet":"a","compare":["rang","marge","total"]}},
	 {"cle":"b","des":[{"nombre":"1","faces":"20"}],"seuil":"valeur","opposition":{"jet":"b","compare":["total"],"egalite":"attaquant"}},
	 {"cle":"c","des":[{"nombre":"1","faces":"20"}]}]`)
	r := func(rang, marge, total int) Resultat {
		return Resultat{Verdict: Verdict{Rang: rang}, Marge: marge, Total: total}
	}
	for _, c := range []struct {
		jet     string
		a, d    Resultat
		gagnant string
		ecart   int
	}{
		{"a", r(2, 1, 10), r(1, 9, 10), "attaquant", -8},
		{"a", r(1, 5, 10), r(1, 3, 10), "attaquant", 2},
		{"a", r(1, 3, 20), r(1, 3, 10), "defenseur", 0}, // au_plus : le plus petit total
		{"a", r(1, 3, 10), r(1, 3, 10), "defenseur", 0}, // égalité : défenseur
		{"b", r(0, 0, 12), r(0, 0, 9), "attaquant", 0},
		{"b", r(0, 0, 9), r(0, 0, 12), "defenseur", 0},
		{"b", r(0, 0, 9), r(0, 0, 9), "attaquant", 0}, // égalité : l'attaquant
	} {
		o, err := j[c.jet].Opposer(c.a, c.d)
		if err != nil || o.Gagnant != c.gagnant || o.Ecart != c.ecart {
			t.Errorf("%s %+v contre %+v : %+v %v", c.jet, c.a, c.d, o, err)
		}
	}
	if _, err := j["c"].Opposer(r(0, 0, 0), r(0, 0, 0)); err == nil {
		t.Error("jet sans opposition")
	}
}

func TestVariantesQuiSAnnulent(t *testing.T) {
	j := preparer(t, `[{"cle":"a","des":[{"nombre":"1","faces":"20"}],"variantes":[
	 {"cle":"avantage","annule":["desavantage"]},{"cle":"desavantage"},{"cle":"bonus"}]}]`)["a"]
	for _, c := range []struct {
		choisies          []string
		appliquees, annul string
	}{
		{nil, "[]", "[]"},
		{[]string{"desavantage"}, "[desavantage]", "[]"},
		{[]string{"desavantage", "bonus", "avantage"}, "[bonus]", "[avantage desavantage]"},
		{[]string{"bonus", "bonus", "avantage"}, "[avantage bonus]", "[]"},
	} {
		a, n, err := j.Resoudre(c.choisies)
		if sa, sn := fmt.Sprint(a), fmt.Sprint(n); err != nil || sa != c.appliquees || sn != c.annul {
			t.Errorf("%v : %s %s %v", c.choisies, sa, sn, err)
		}
	}
	if _, _, err := j.Resoudre([]string{"inconnue"}); err == nil {
		t.Error("variante inconnue acceptée")
	}
}
