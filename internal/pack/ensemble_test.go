package pack

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func seulFichier(data []byte) []Fichier { return []Fichier{{Nom: "pack.json", Data: data}} }

// packsConnus : tous les packs du dépôt.
func packsConnus(t testing.TB) map[string][]byte {
	out := map[string][]byte{}
	for _, motif := range []string{"testdata/*.json", "testdata/jeux/*.json", "../../exemples/*.json", "minimal.json"} {
		l, _ := filepath.Glob(motif)
		for _, f := range l {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			out[f] = data
		}
	}
	return out
}

// Un pack accepté par Lire l'est par Examiner, et rend le même pack.
func TestExaminerCommeLire(t *testing.T) {
	for nom, data := range packsConnus(t) {
		p, err := Lire(data)
		if err != nil {
			t.Fatalf("%s : %v", nom, err)
		}
		e := Examiner(seulFichier(data))
		if len(e.Erreurs()) > 0 || !reflect.DeepEqual(p, e.Pack) {
			t.Errorf("%s : %v", nom, ResumeErreurs(e.Erreurs()))
		}
	}
}

// noeud : un endroit de l'arbre d'un pack, et de quoi le changer.
type noeud struct {
	chemin string
	v      any
	mettre func(any)
	oter   func()
}

func noeuds(v any, chemin string, out *[]noeud) {
	switch x := v.(type) {
	case map[string]any:
		cles := make([]string, 0, len(x))
		for k := range x {
			cles = append(cles, k)
		}
		slices.Sort(cles)
		for _, k := range cles {
			*out = append(*out, noeud{joindre(chemin, k), x[k], func(y any) { x[k] = y }, func() { delete(x, k) }})
			noeuds(x[k], joindre(chemin, k), out)
		}
	case []any:
		for i := range x {
			*out = append(*out, noeud{joindre(chemin, i), x[i], func(y any) { x[i] = y }, func() { x[i] = map[string]any{} }})
			noeuds(x[i], joindre(chemin, i), out)
		}
	}
}

func abimer(r *rand.Rand, n noeud) {
	switch r.IntN(7) {
	case 0:
		n.oter()
	case 1:
		n.mettre("xyz")
	case 2:
		n.mettre(json.Number("-7"))
	case 3:
		n.mettre([]any{n.v})
	case 4:
		n.mettre(map[string]any{"cle": n.v})
	case 5:
		if s, ok := n.v.(string); ok {
			n.mettre(s + "x")
		} else {
			n.mettre(true)
		}
	case 6:
		if s, ok := n.v.(string); ok {
			n.mettre(strings.ReplaceAll(s, ".", "_"))
		} else {
			n.mettre(json.Number("99999"))
		}
	}
}

// Des packs abîmés au hasard : jamais de panique, et Examiner refuse exactement ce que Lire refuse.
func TestExaminerRobuste(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	packs := packsConnus(t)
	noms := make([]string, 0, len(packs))
	for n := range packs {
		noms = append(noms, n)
	}
	slices.Sort(noms)
	tours := 60
	if testing.Short() {
		tours = 10
	}
	seules, relevees := 0, 0
	for _, nom := range noms {
		for tour := range tours {
			var v any
			d := json.NewDecoder(strings.NewReader(string(packs[nom])))
			d.UseNumber()
			if err := d.Decode(&v); err != nil {
				t.Fatal(err)
			}
			fautes := 1 + tour%4*3
			var ou []string
			for range fautes {
				var l []noeud
				noeuds(v, "", &l)
				l = slices.DeleteFunc(l, func(n noeud) bool { return n.chemin == "format" || n.chemin == "version" })
				n := l[r.IntN(len(l))]
				abimer(r, n)
				ou = append(ou, n.chemin)
			}
			data, _ := json.Marshal(v)
			_, err := Lire(data)
			e := Examiner(seulFichier(data))
			if (err == nil) != (len(e.Erreurs()) == 0) || (e.Pack == nil) != (err != nil) {
				t.Errorf("%s, %v : Lire dit %v, Examiner %q", nom, ou, err, ResumeErreurs(e.Erreurs()))
			}
			if fautes == 1 && err != nil {
				seules++
				relevees += len(e.Erreurs())
				if os.Getenv("BAVARD") != "" && len(e.Erreurs()) > 1 {
					fmt.Println("—", nom, ou)
					for _, x := range e.Erreurs() {
						fmt.Printf("    %s : %s [attendu %s] [reçu %s] +%d\n", x.Chemin, x.Msg, x.Attendu, x.Recu, len(x.Aussi))
					}
				}
			}
		}
	}
	t.Logf("%d fautes seules, %d erreurs relevées", seules, relevees)
	if relevees > seules*3 {
		t.Errorf("trop d'erreurs qui découlent d'une autre : %d pour %d fautes", relevees, seules)
	}
}
