package store

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Tchyze/cof_dm/internal/pack"
)

// Des suites de gestes au hasard sur un serveur et deux copies, sur les éléments, le pack et des
// fiches, échanges et conflits compris. Chaque texte écrit est suivi : à la fin il est encore là,
// ou celui qui l'a remplacé l'avait sous les yeux, ou le MJ a tranché contre lui, ou un conflit l'a
// montré. Les trois côtés ont la même chose ; une suite sur deux résout tous les conflits.
//
// COF_HASARD=3m fait tourner d'autres graines pendant ce temps, à partir de COF_GRAINE (hors des
// essais courants).
func TestPackEchangesAuHasard(t *testing.T) {
	duree, _ := time.ParseDuration(os.Getenv("COF_HASARD"))
	premiere, _ := strconv.ParseInt(os.Getenv("COF_GRAINE"), 10, 64)
	debut := time.Now()
	// des suites qui ont trouvé un défaut, rejouées à chaque fois
	graines := []int64{50474, 60149}
	for n := int64(0); ; n++ {
		if (duree == 0 && n >= 20) || (duree > 0 && time.Since(debut) > duree) {
			t.Logf("%d suites", n)
			return
		}
		graine := premiere + n
		if duree == 0 && int(n) < len(graines) {
			graine = graines[n]
		}
		if !t.Run(strconv.FormatInt(graine, 10), func(t *testing.T) { suiteAuHasard(t, graine) }) {
			return
		}
	}
}

var texteSuivi = regexp.MustCompile(`\bm\d+\.`)

// contenu : tout ce qu'un côté a (fiches et bibliothèque), en un texte comparable.
func contenu(t *testing.T, s *Store) string {
	t.Helper()
	fiches, err := s.Toutes()
	if err != nil {
		t.Fatal(err)
	}
	var l []string
	for _, e := range fiches {
		l = append(l, fmt.Sprintf("%d:%s", e.ID, e.Nom))
	}
	slices.Sort(l)
	return bibliothequeDe(s) + "\n" + strings.Join(l, " ")
}

// textes : le texte de chaque objet suivi d'un côté, par sa clé de conflit.
func textes(t *testing.T, s *Store) map[string]string {
	t.Helper()
	out := map[string]string{}
	if p := s.Pack().Pack; p != nil {
		out[ObjReglage+"/"+MetaPack] = p.Titre
		for _, e := range p.Elements() {
			out[fmt.Sprint(ObjDocument, "/", e.ID)] = e.Description
		}
	}
	fiches, err := s.Toutes()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range fiches {
		out[fmt.Sprint(ObjFiche, "/", e.ID)] = e.Nom
	}
	return out
}

func packTitre(t *testing.T, titre, etats string) *pack.Pack {
	return lirePack(t, strings.Replace(avecEtats(etats), `"titre":"Essai"`, `"titre":"`+titre+`"`, 1))
}

func suiteAuHasard(t *testing.T, graine int64) {
	R := rand.New(rand.NewSource(graine))
	r := nouveauReseau(t, avecEtats(brume+","+givre))
	for i := range 3 {
		creerElement(t, r.serveur, voieEssai(fmt.Sprint("N", i), fmt.Sprintf("m%d.", 900+i), ""))
	}
	creer(t, r.serveur, "pnj", "m903.", nil)
	r.inscrire()
	r.inscrire()
	ecrits := map[string]string{"m900.": "base", "m901.": "base", "m902.": "base", "m903.": "base"}
	admis := map[string]bool{} // remplacé en connaissance de cause, tranché, ou montré au conflit
	var histoire []string
	k := 0
	// l'objet que visait chaque conflit quand il est apparu (sa date de création)
	vus := []map[int64]float64{{}, {}}
	cree := func(s *Store, cle string) float64 {
		objet, id, _ := strings.Cut(cle, "/")
		table := map[string]string{ObjFiche: "entites", ObjDocument: "documents"}[objet]
		var v float64
		if table != "" {
			_ = s.db.QueryRow(`SELECT cree FROM `+table+` WHERE id=?`, id).Scan(&v)
		}
		return v
	}
	voir := func() {
		for i, c := range r.copies {
			l, err := c.Conflits()
			if err != nil {
				t.Fatal(err)
			}
			for _, x := range l {
				if _, deja := vus[i][x.ID]; !deja {
					vus[i][x.ID] = cree(c, x.Objet+"/"+x.Cle)
				}
				b, _ := json.Marshal(x)
				if strings.Contains(string(b), "collection inconnue") {
					t.Fatalf("graine %d : %s\n%s", graine, b, strings.Join(histoire, "\n"))
				}
				for _, m := range texteSuivi.FindAllString(string(b), -1) {
					admis[m] = true
				}
			}
		}
	}
	geste := func(q int) {
		s := r.serveur
		if q > 0 {
			s = r.copies[q-1]
		}
		k++
		tx := fmt.Sprintf("m%d.", k)
		etat, nom := []string{"", "", "brume", "givre"}[R.Intn(4)], fmt.Sprint("N", R.Intn(6))
		elements := s.Pack().Pack.Elements()
		fiches, err := s.Toutes()
		if err != nil {
			t.Fatal(err)
		}
		slices.SortFunc(fiches, func(a, b Entite) int { return int(a.ID - b.ID) })
		avant := textes(t, s)
		var quoi, remplace string
		switch x := R.Intn(13); {
		case x < 3:
			var id int64
			id, _, err = s.CreerElement([]byte(voieEssai(nom, tx, etat)), "mj")
			quoi = fmt.Sprintf("créer %d %s %s %s", id, nom, tx, etat)
		case x < 7 && len(elements) > 0:
			e := elements[R.Intn(len(elements))]
			_, err = s.ModifierElement(e.ID, []byte(voieEssai(nom, tx, etat)), "mj")
			quoi, remplace = fmt.Sprintf("modifier %d %s %s %s", e.ID, nom, tx, etat), avant[fmt.Sprint(ObjDocument, "/", e.ID)]
		case x < 8 && len(elements) > 0:
			e := elements[R.Intn(len(elements))]
			err = s.SupprimerElement(e.ID, "mj")
			tx, quoi, remplace = "", fmt.Sprintf("supprimer %d", e.ID), avant[fmt.Sprint(ObjDocument, "/", e.ID)]
		case x < 9:
			var e Entite
			e, err = s.Creer("pnj", tx, nil, nil, "mj")
			quoi = fmt.Sprintf("créer la fiche %d %s", e.ID, tx)
		case x < 10 && len(fiches) > 0:
			e := fiches[R.Intn(len(fiches))]
			_, err = s.Modifier(e.ID, Maj{Nom: &tx}, "mj")
			quoi, remplace = fmt.Sprintf("renommer la fiche %d %s", e.ID, tx), e.Nom
		case x < 11 && len(fiches) > 0:
			e := fiches[R.Intn(len(fiches))]
			_, err = s.Supprimer(e.ID, "mj")
			tx, quoi, remplace = "", fmt.Sprintf("supprimer la fiche %d", e.ID), e.Nom
		default:
			p := []string{brume, givre, brume + "," + givre}[R.Intn(3)]
			_, err = s.ImporterPack(packTitre(t, tx, p), false, "mj")
			quoi, remplace = "pack "+tx+" "+p, avant[ObjReglage+"/"+MetaPack]
		}
		if err != nil {
			return
		}
		admis[remplace] = true
		if tx != "" {
			ecrits[tx] = quoi
		}
		histoire = append(histoire, fmt.Sprintf("[%d] %s", q, quoi))
	}
	echange := func(i int, pendant func()) int {
		histoire = append(histoire, fmt.Sprintf("<échange %d %v>", i+1, pendant != nil))
		rep := r.echanger(i, pendant)
		histoire = append(histoire, "</échange>")
		voir()
		return len(rep.Conflits)
	}
	resoudre := func(i int, tout bool) {
		l, err := r.copies[i].Conflits()
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range l {
			if !tout && R.Intn(2) == 0 {
				continue
			}
			garder := R.Intn(2) == 0
			avant := textes(t, r.copies[i])
			vise := x.Objet + "/" + x.Cle
			ne := cree(r.copies[i], vise)
			err := r.copies[i].ResoudreConflit(x.ID, garder, "mj")
			if err != nil && garder && tout { // ce qui le contredit est toujours là
				garder = false
				err = r.copies[i].ResoudreConflit(x.ID, garder, "mj")
			}
			b, _ := json.Marshal(x)
			histoire = append(histoire, fmt.Sprintf("[%d] résoudre %s garder=%v : %v", i+1, b, garder, err))
			if err != nil {
				if tout {
					t.Fatalf("graine %d : conflit impossible à fermer\n%s", graine, strings.Join(histoire, "\n"))
				}
				continue
			}
			// la réponse ne remplace que l'élément du conflit : le reste ne change pas, sauf ce qu'un
			// nouveau conflit montre ; et son numéro, s'il est passé à un autre, ne bouge pas
			montre := ""
			l2, err := r.copies[i].Conflits()
			if err != nil {
				t.Fatal(err)
			}
			b2, _ := json.Marshal(l2)
			montre = string(b2)
			apres := textes(t, r.copies[i])
			autre := vus[i][x.ID] != ne
			for cle, v := range avant {
				if apres[cle] == v || (cle == vise && !autre) {
					continue
				}
				for _, m := range texteSuivi.FindAllString(v, -1) {
					if !strings.Contains(montre, m) {
						t.Fatalf("graine %d : la réponse remplace %s (%s), hors du conflit\n%s", graine, cle, v, strings.Join(histoire, "\n"))
					}
				}
			}
			voir()
			// le MJ a tranché : ce que l'objet visé avait ici avant n'est plus attendu
			if !autre {
				admis[avant[vise]] = true
			}
		}
	}
	pendantPermis := graine%2 == 0
	for range 14 {
		geste(R.Intn(3))
		if R.Intn(3) == 0 {
			i := R.Intn(2)
			var pendant func()
			if pendantPermis && R.Intn(2) == 0 {
				pendant = func() { geste(i + 1) }
			}
			echange(i, pendant)
		}
		if R.Intn(4) == 0 {
			resoudre(R.Intn(2), false)
		}
	}
	tour := func() {
		echange(0, nil)
		echange(1, nil)
	}
	for range 4 {
		tour()
	}
	echec := func(format string, args ...any) {
		c0, _ := r.copies[0].Conflits()
		c1, _ := r.copies[1].Conflits()
		b, _ := json.Marshal(append(c0, c1...))
		t.Fatalf("graine %d : %s\n%s\nserveur %s\ncopie 1 %s\ncopie 2 %s\nconflits %s", graine, fmt.Sprintf(format, args...),
			strings.Join(histoire, "\n"), contenu(t, r.serveur), contenu(t, r.copies[0]), contenu(t, r.copies[1]), b)
	}
	reste := func() int {
		c0, _ := r.copies[0].Conflits()
		c1, _ := r.copies[1].Conflits()
		return len(c0) + len(c1)
	}
	if graine%4 < 2 {
		for range 4 {
			resoudre(0, true)
			resoudre(1, true)
			tour()
			tour()
		}
		if reste() != 0 {
			echec("il reste des conflits")
		}
	}
	for range 2 {
		tour()
	}
	avant := reste()
	for range 3 {
		if echange(0, nil)+echange(1, nil) > 0 {
			echec("les échanges ne se calment pas")
		}
	}
	if reste() != avant {
		echec("des conflits apparaissent sans changement")
	}
	for i, c := range r.copies {
		var recus int
		if err := c.db.QueryRow(`SELECT COUNT(*) FROM sync_recus`).Scan(&recus); err != nil || recus != 0 {
			echec("copie %d : %d changements reçus jamais appliqués %v", i+1, recus, err)
		}
	}
	a := contenu(t, r.serveur)
	if strings.HasPrefix(a, "ILLISIBLE") {
		echec("illisible")
	}
	for _, c := range r.copies {
		if contenu(t, c) != a {
			echec("les côtés diffèrent")
		}
	}
	la := map[string]bool{}
	for _, v := range textes(t, r.serveur) {
		la[v] = true
	}
	for m, qui := range ecrits {
		if !la[m] && !admis[m] {
			echec("le texte %s (%s) a disparu sans conflit ni choix du MJ", m, qui)
		}
	}
}
