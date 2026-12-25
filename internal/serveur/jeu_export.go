package serveur

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/Tchyze/cof_dm/internal/combat"
	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/pack"
	"github.com/Tchyze/cof_dm/internal/store"
)

// Le jeu installé, tel que l'écran le montre, et ses fichiers : règles, bestiaire et extras, un chacun,
// réimportables tels quels.

type rgCombat = *combat.Regles

// monstresDe : le bestiaire de l'univers, dans son ordre.
func monstresDe(st *store.Store) ([]*fiches.Monstre, error) {
	docs, err := st.ListerDocs(collMonstres)
	var out []*fiches.Monstre
	for _, d := range docs {
		m := &fiches.Monstre{}
		if json.Unmarshal(d.Data, m) == nil {
			out = append(out, m)
		}
	}
	return out, err
}

// fichierInstalle : ce que porte un des fichiers du jeu.
type fichierInstalle struct {
	Cle      string         `json:"cle,omitempty"`
	Nom      string         `json:"nom,omitempty"`
	Revision string         `json:"revision,omitempty"`
	Elements map[string]int `json:"elements"`
	Monstres int            `json:"monstres"`
	Objets   int            `json:"equipement"`
	Exemples int            `json:"exemples"`
	ALaMain  int            `json:"a_la_main"`
	// Orphelin : des éléments disent venir de cet extra, que le pack ne connaît plus.
	Orphelin bool `json:"orphelin,omitempty"`
}

// jeuLire : les fichiers du jeu installé dans l'univers, et ce que l'export du bestiaire laisserait.
func (s *Serveur) jeuLire(w http.ResponseWriter, r *http.Request) {
	lu := s.store.Pack()
	monstres, err := monstresDe(s.store)
	if err != nil {
		erreurStore(w, err)
		return
	}
	out := map[string]any{"cle": "", "titre": "", "extras": []fichierInstalle{}, "regles": nil, "hors_regles": []string{},
		"bestiaire": fichierInstalle{Elements: map[string]int{}, Monstres: len(monstres)}}
	p := lu.Pack
	if p == nil {
		repondre(w, 200, out)
		return
	}
	compter := func(cle string) map[string]int {
		n := map[string]int{}
		for _, e := range p.Elements() {
			if e.Extra == cle {
				n[e.Type]++
			}
		}
		return n
	}
	out["cle"], out["titre"] = p.Cle, p.Titre
	out["regles"] = fichierInstalle{Revision: p.Revision, Elements: compter(""), Objets: len(p.Equipement), Exemples: len(p.Exemples), ALaMain: len(p.ALaMain)}
	b := fichierInstalle{Elements: map[string]int{}, Monstres: len(monstres)}
	if p.Bestiaire != nil {
		b.Revision, b.Exemples, b.ALaMain = p.Bestiaire.Revision, len(p.Bestiaire.Exemples), len(p.Bestiaire.ALaMain)
	}
	out["bestiaire"] = b
	extras := []fichierInstalle{}
	for _, x := range p.Extras {
		extras = append(extras, fichierInstalle{Cle: x.Cle, Nom: x.Nom, Revision: x.Revision, Elements: compter(x.Cle), Objets: len(x.Equipement), Exemples: len(x.Exemples), ALaMain: len(x.ALaMain)})
	}
	for _, e := range p.Elements() {
		if e.Extra != "" && !slices.ContainsFunc(extras, func(x fichierInstalle) bool { return x.Cle == e.Extra }) {
			extras = append(extras, fichierInstalle{Cle: e.Extra, Nom: e.Extra, Elements: compter(e.Extra), Orphelin: true})
		}
	}
	out["extras"] = extras
	hors := []string{}
	for _, m := range monstres {
		if l, _ := manquesMonstre(p, lu.Combat, m); len(l) > 0 {
			hors = append(hors, m.Nom)
		}
	}
	out["hors_regles"] = hors
	repondre(w, 200, out)
}

// extraRetirer : refusé tant que des PJ s'en servent, avec leurs noms et ce qu'ils y prennent.
func (s *Serveur) extraRetirer(w http.ResponseWriter, r *http.Request) {
	cle := r.PathValue("cle")
	p := s.store.Pack().Pack
	if p == nil {
		erreur(w, 404, "Aucun jeu n'est installé dans cet univers.")
		return
	}
	par := map[string][]string{}
	var noms []string
	for _, e := range p.ElementsDe(cle) {
		l, err := s.utiliseePar(e)
		if err != nil {
			erreurStore(w, err)
			return
		}
		for _, u := range l {
			if par[u.Nom] == nil {
				noms = append(noms, u.Nom)
			}
			par[u.Nom] = append(par[u.Nom], e.Nom)
		}
	}
	if len(noms) > 0 {
		slices.Sort(noms)
		type usage struct {
			Nom      string   `json:"nom"`
			Elements []string `json:"elements"`
		}
		l := []usage{}
		for _, n := range noms {
			l = append(l, usage{n, par[n]})
		}
		repondre(w, 409, map[string]any{"detail": "Des PJ se servent de cet extra : " + strings.Join(noms, ", ") + ". Retirez-le d'abord de leurs fiches.", "utilise_par": l})
		return
	}
	n, err := s.store.RetirerExtra(cle, auteurDe(r))
	if errors.Is(err, store.ErrIntrouvable) {
		erreur(w, 404, "Cet univers n'a pas cet extra.")
		return
	}
	if err != nil {
		erreurStore(w, err)
		return
	}
	s.salles.packChange()
	repondre(w, 200, map[string]any{"ok": true, "elements": n})
}

// ---------------------------------------------------------------- les fichiers

// sansMarques : ces éléments, sans ce qui tient à l'univers.
func sansMarques(l []pack.Element) []pack.Element {
	l = slices.Clone(l)
	for i := range l {
		l[i].ID, l[i].Recu = 0, ""
	}
	return l
}

// fichierPack : le jeu entier en un fichier (règles et extras, sans les monstres) ; nil sans pack.
func fichierPack(lu store.PackLu) ([]byte, error) {
	if lu.Pack == nil {
		return nil, lu.Err
	}
	p := lu.Pack.AvecElements(sansMarques(lu.Pack.Elements()))
	p.Extras = slices.Clone(p.Extras)
	for _, e := range p.Elements() { // un extra que le pack ne connaît plus : sans son nom, le fichier serait refusé
		if e.Extra != "" && p.Extra(e.Extra) == nil {
			p.Extras = append(p.Extras, pack.Extra{Cle: e.Extra, Nom: e.Extra})
		}
	}
	return p.Exporter()
}

// fichierDe : un fichier du jeu : l'en-tête de sa partie, puis contenu.
type fichierDe struct {
	Format     string                `json:"format"`
	Version    int                   `json:"version"`
	Cle        string                `json:"cle"`
	Titre      string                `json:"titre"`
	Partie     string                `json:"partie"`
	Revision   string                `json:"revision,omitempty"`
	Extra      *enTeteExtra          `json:"extra,omitempty"`
	Parcours   *pack.Parcours        `json:"parcours,omitempty"`
	Equipement []pack.ObjetCatalogue `json:"equipement,omitempty"`
	Monstres   []any                 `json:"monstres,omitempty"`
	Exemples   []pack.Exemple        `json:"exemples,omitempty"`
	ALaMain    []pack.ALaMain        `json:"a_la_main,omitempty"`
	Attendus   *pack.Attendus        `json:"attendus,omitempty"`
}

type enTeteExtra struct {
	Cle string `json:"cle"`
	Nom string `json:"nom"`
}

func enTeteDe(p *pack.Pack, partie, revision string) fichierDe {
	return fichierDe{Format: pack.Format, Version: pack.Version, Cle: p.Cle, Titre: p.Titre, Partie: partie, Revision: revision}
}

// fichierRegles : les règles, avec leurs éléments et ceux du MJ.
func fichierRegles(p *pack.Pack) ([]byte, error) {
	elements := sansMarques(p.ElementsDe(""))
	q := p.AvecElements(elements)
	q.Bestiaire, q.Extras = nil, nil
	data, err := q.Exporter()
	if err != nil || len(elements)+len(q.Equipement) == 0 {
		return data, err
	}
	// ce que le fichier porte se dit à la fin, hors du pack
	a, err := json.Marshal(attendusDe(0, len(q.Equipement), elements))
	return slices.Concat(bytes.TrimRight(bytes.TrimSuffix(bytes.TrimSpace(data), []byte("}")), " \n"), []byte(",\n  \"attendus\": "), a, []byte("\n}\n")), err
}

func fichierExtra(p *pack.Pack, cle string) (fichierDe, bool) {
	x, elements := p.Extra(cle), sansMarques(p.ElementsDe(cle))
	if x == nil {
		if cle == "" || len(elements) == 0 {
			return fichierDe{}, false
		}
		x = &pack.Extra{Cle: cle, Nom: cle}
	}
	for i := range elements {
		elements[i].Extra = "" // l'en-tête le dit
	}
	f := enTeteDe(p, pack.PartieExtra, x.Revision)
	f.Extra, f.Equipement = &enTeteExtra{x.Cle, x.Nom}, x.Equipement
	if len(elements) > 0 {
		f.Parcours = &pack.Parcours{Elements: elements}
	}
	f.Exemples, f.ALaMain = x.Exemples, x.ALaMain
	f.Attendus = attendusDe(0, len(x.Equipement), elements)
	return f, true
}

// fichierBestiaire : tous les monstres de l'univers, chacun tel que les règles l'acceptent.
func fichierBestiaire(p *pack.Pack, rg rgCombat, monstres []*fiches.Monstre) fichierDe {
	revision := ""
	if p.Bestiaire != nil {
		revision = p.Bestiaire.Revision
	}
	f := enTeteDe(p, pack.PartieBestiaire, revision)
	if p.Bestiaire != nil {
		f.Exemples, f.ALaMain = p.Bestiaire.Exemples, p.Bestiaire.ALaMain
	}
	f.Attendus = attendusDe(len(monstres), 0, nil)
	f.Monstres = []any{}
	for _, m := range monstres {
		x := conforme(p, rg, m)
		x.Recu = ""
		f.Monstres = append(f.Monstres, x)
	}
	return f
}

// conforme : une copie de ce monstre sans ce que les règles n'ont pas, qu'un réimport refuserait. Une attaque
// d'un type inconnu ne se jouerait pas : elle passe dans ses notes.
func conforme(p *pack.Pack, rg rgCombat, m *fiches.Monstre) *fiches.Monstre {
	for range 20 { // ce qui reste après un retrait se vérifie encore
		_, chemins := manquesMonstre(p, rg, m)
		if len(chemins) == 0 {
			return m
		}
		data, _ := json.Marshal(m)
		var x map[string]any
		_ = json.Unmarshal(data, &x)
		// les derniers rangs d'abord : retirer une ligne déplace les suivantes
		slices.SortFunc(chemins, func(a, b string) int { return compareChemins(b, a) })
		for _, c := range slices.Compact(chemins) {
			l := strings.Split(c, ".")
			if len(l) == 3 && l[0] == "attaques" && l[2] == "type" {
				i, _ := strconv.Atoi(l[1])
				if i < len(m.Attaques) {
					a := m.Attaques[i]
					note, _ := x["notes"].(string)
					x["notes"] = strings.TrimSpace(note + fmt.Sprintf("\nAttaque hors des règles : %s, bonus %+d, dégâts %s.", a.Nom, a.Bonus, a.Dm))
				}
				l = l[:2]
			}
			if l[0] == "valeurs" || l[0] == "resistances" && len(l) > 2 {
				l = append(l[:1], strings.Join(l[1:], "."))
				if l[0] == "resistances" {
					l[1], _, _ = strings.Cut(l[1], ".")
				}
			}
			if l[0] == "attaques" && len(l) > 4 && l[2] == "parts" {
				l = l[:4]
			}
			retirerDe(x, l)
		}
		data, _ = json.Marshal(x)
		y, err := fiches.NormaliserMonstre(data)
		if err != nil {
			return m
		}
		m = y
	}
	return m
}

func compareChemins(a, b string) int {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range min(len(x), len(y)) {
		n, errN := strconv.Atoi(x[i])
		m, errM := strconv.Atoi(y[i])
		if errN == nil && errM == nil && n != m {
			return n - m
		}
		if c := strings.Compare(x[i], y[i]); c != 0 {
			return c
		}
	}
	return len(x) - len(y)
}

// retirerDe ôte de v ce qui se trouve à ce chemin.
func retirerDe(v any, l []string) any {
	switch x := v.(type) {
	case map[string]any:
		if len(l) == 1 {
			delete(x, l[0])
		} else if y, ok := x[l[0]]; ok {
			x[l[0]] = retirerDe(y, l[1:])
		}
		return x
	case []any:
		i, err := strconv.Atoi(l[0])
		if err != nil || i < 0 || i >= len(x) {
			return x
		}
		if len(l) == 1 {
			return slices.Delete(x, i, i+1)
		}
		x[i] = retirerDe(x[i], l[1:])
		return x
	}
	return v
}

// envoyerFichier : un fichier JSON à enregistrer ; lisible, ou serré s'il dépasserait ce qu'un import accepte.
func envoyerFichier(w http.ResponseWriter, nom string, data []byte) {
	enTetes(w)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+nom+`"`)
	_, _ = w.Write(data)
}

func (f fichierDe) texte() ([]byte, error) {
	data, err := json.MarshalIndent(f, "", "  ")
	if err == nil && len(data) > pack.TailleMax {
		data, err = json.Marshal(f)
	}
	return data, err
}

// packPourExport : le pack de l'univers ; nil : la réponse est partie.
func (s *Serveur) packPourExport(w http.ResponseWriter) (store.PackLu, bool) {
	lu := s.store.Pack()
	if lu.Pack != nil {
		return lu, true
	}
	if lu.Err != nil {
		erreur(w, 422, majuscule(lu.Err.Error())+".")
	} else {
		erreur(w, 404, "Aucun pack système dans cet univers.")
	}
	return lu, false
}

func (s *Serveur) packExporter(w http.ResponseWriter, r *http.Request) {
	lu, ok := s.packPourExport(w)
	if !ok {
		return
	}
	data, err := fichierPack(lu)
	if err != nil {
		erreur(w, 422, majuscule(err.Error())+".")
		return
	}
	envoyerFichier(w, "pack-cof-dm.json", data)
}

func (s *Serveur) reglesExporter(w http.ResponseWriter, r *http.Request) {
	lu, ok := s.packPourExport(w)
	if !ok {
		return
	}
	data, err := fichierRegles(lu.Pack)
	if err != nil {
		erreur(w, 422, majuscule(err.Error())+".")
		return
	}
	envoyerFichier(w, "regles-"+lu.Pack.Cle+".json", data)
}

func (s *Serveur) bestiaireExporter(w http.ResponseWriter, r *http.Request) {
	lu, ok := s.packPourExport(w)
	if !ok {
		return
	}
	monstres, err := monstresDe(s.store)
	if err != nil {
		erreurStore(w, err)
		return
	}
	s.envoyerPartie(w, "bestiaire-"+lu.Pack.Cle+".json", fichierBestiaire(lu.Pack, lu.Combat, monstres))
}

func (s *Serveur) extraExporter(w http.ResponseWriter, r *http.Request) {
	lu, ok := s.packPourExport(w)
	if !ok {
		return
	}
	f, ok := fichierExtra(lu.Pack, r.PathValue("cle"))
	if !ok {
		erreur(w, 404, "Cet univers n'a pas cet extra.")
		return
	}
	s.envoyerPartie(w, "extra-"+lu.Pack.Cle+"-"+f.Extra.Cle+".json", f)
}

func (s *Serveur) envoyerPartie(w http.ResponseWriter, nom string, f fichierDe) {
	data, err := f.texte()
	if err != nil {
		erreurStore(w, err)
		return
	}
	envoyerFichier(w, nom, data)
}
