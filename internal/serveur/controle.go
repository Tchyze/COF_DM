package serveur

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"math"
	"net/http"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Tchyze/cof_dm/internal/combat"
	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/pack"
	"github.com/Tchyze/cof_dm/internal/store"
)

// Les exemples de contrôle d'un jeu, rejoués par le vrai moteur : la feuille, les jets et le combat, sur des
// fiches et un état jetables. Rien n'est écrit dans l'univers, et les dés viennent tous de l'exemple.

// ecartExemple : une valeur attendue, et celle que le moteur trouve.
type ecartExemple struct {
	Cle     string `json:"cle"`
	Nom     string `json:"nom"`
	Attendu any    `json:"attendu"`
	Obtenu  any    `json:"obtenu"` // nil : le moteur ne la donne pas
}

// resultatExemple : Erreur dit pourquoi il n'a pas pu se jouer.
type resultatExemple struct {
	Fichier pack.Porteur   `json:"fichier"`
	Nom     string         `json:"nom"`
	Genre   string         `json:"genre"`
	Origine string         `json:"origine"`
	Livre   string         `json:"livre,omitempty"`
	Page    int            `json:"page,omitempty"`
	OK      bool           `json:"ok"`
	Verifie int            `json:"verifiees"` // valeurs comparées
	Ecarts  []ecartExemple `json:"ecarts"`
	Erreur  string         `json:"erreur,omitempty"`
}

// compteAttendu : ce qu'un fichier dit porter, et ce qu'il porte.
type compteAttendu struct {
	Fichier pack.Porteur `json:"fichier"`
	Quoi    string       `json:"quoi"`
	Attendu int          `json:"attendu"`
	Obtenu  int          `json:"obtenu"`
	OK      bool         `json:"ok"`
}

// controleJeu : SansExemple, les fichiers que rien ne contrôle.
type controleJeu struct {
	Exemples    []resultatExemple `json:"exemples"`
	Comptes     []compteAttendu   `json:"comptes"`
	SansExemple []pack.Porteur    `json:"sans_exemple"`
}

// dureeControle : au-delà, les exemples restants ne se rejouent pas. Sur un serveur, un contrôle occupe la place
// des traitements lourds.
var dureeControle = 20 * time.Second

// controler rejoue tous les exemples du jeu ; ctx fini : plus personne n'attend la suite.
func controler(ctx context.Context, lu store.PackLu, monstres []*fiches.Monstre) controleJeu {
	out := controleJeu{Exemples: []resultatExemple{}, Comptes: []compteAttendu{}, SansExemple: []pack.Porteur{}}
	if lu.Pack == nil || lu.Regles == nil {
		return out
	}
	k, fin := nouveauControle(lu, monstres), time.Now().Add(dureeControle)
	for _, f := range lu.Pack.Porteurs() {
		if len(f.Exemples) == 0 && (f.Sorte != pack.PartieBestiaire || len(monstres) > 0) {
			out.SansExemple = append(out.SansExemple, f)
		}
		for i := range f.Exemples {
			x := &f.Exemples[i]
			if ctx.Err() != nil || time.Now().After(fin) {
				r := nouveauResultat(f, x)
				r.Erreur = "Pas rejoué : le contrôle de ce jeu prend trop de temps. Retirez des exemples, ou allégez-les."
				out.Exemples = append(out.Exemples, r)
				continue
			}
			out.Exemples = append(out.Exemples, k.exemple(f, x))
		}
	}
	return out
}

// comptesDe compare ce que des fichiers disent porter à ce qu'ils portent.
func comptesDe(p *pack.Pack, sortes []pack.Sorte) []compteAttendu {
	out := []compteAttendu{}
	for _, s := range sortes {
		if s.Attendus == nil {
			continue
		}
		f := pack.Porteur{Sorte: s.Sorte, Extra: s.Extra, Nom: s.Nom}
		ajouter := func(quoi string, attendu *int, obtenu int) {
			if attendu != nil {
				out = append(out, compteAttendu{f, quoi, *attendu, obtenu, *attendu == obtenu})
			}
		}
		ajouter("Monstres", s.Attendus.Monstres, s.Monstres)
		ajouter("Équipement", s.Attendus.Equipement, s.Objets)
		for _, t := range slices.Sorted(maps.Keys(s.Attendus.Elements)) {
			nom, n := t, s.Attendus.Elements[t]
			if p != nil && p.Parcours != nil {
				for _, x := range p.Parcours.Types {
					if x.Cle == t {
						nom = x.Nom
						if x.Pluriel != "" {
							nom = x.Pluriel
						}
					}
				}
			}
			ajouter(nom, &n, s.Types[t])
		}
	}
	return out
}

// controleRecu : tous les exemples du jeu après un import (ou son essai), et ce que ses fichiers disaient
// porter. Seuls les fichiers reçus sont signalés sans exemple.
func controleRecu(ctx context.Context, b store.BilanImport, sortes []pack.Sorte) controleJeu {
	var monstres []*fiches.Monstre
	for _, d := range b.Bestiaire {
		m := &fiches.Monstre{}
		if json.Unmarshal(d.Data, m) == nil {
			monstres = append(monstres, m)
		}
	}
	out := controler(ctx, b.Pack, monstres)
	out.Comptes, out.SansExemple = comptesDe(b.Pack.Pack, sortes), []pack.Porteur{}
	porteurs := b.Pack.Pack.Porteurs()
	for _, s := range sortes {
		if !slices.ContainsFunc(porteurs, func(f pack.Porteur) bool { return f.Sorte == s.Sorte && f.Extra == s.Extra && len(f.Exemples) > 0 }) {
			out.SansExemple = append(out.SansExemple, pack.Porteur{Sorte: s.Sorte, Extra: s.Extra, Nom: s.Nom})
		}
	}
	return out
}

// attendusDe : ce que porte un fichier exporté.
func attendusDe(monstres, objets int, l []pack.Element) *pack.Attendus {
	a := &pack.Attendus{}
	if monstres > 0 {
		a.Monstres = &monstres
	}
	if objets > 0 {
		a.Equipement = &objets
	}
	for _, e := range l {
		if a.Elements == nil {
			a.Elements = map[string]int{}
		}
		a.Elements[e.Type]++
	}
	return a
}

// packControler rejoue les exemples du jeu installé, à la demande. Rien ne s'écrit.
func (s *Serveur) packControler(w http.ResponseWriter, r *http.Request) {
	libere, ok := s.placeLourde(w)
	if !ok {
		return
	}
	defer libere()
	monstres, err := monstresDe(s.store)
	if err != nil {
		erreurStore(w, err)
		return
	}
	repondre(w, 200, controler(r.Context(), s.store.Pack(), monstres))
}

// exempleRetirer : ?sorte=regles|bestiaire|extra&extra=&nom= ; un exemple gardé d'un ancien fichier.
func (s *Serveur) exempleRetirer(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	err := s.store.ChangerPack(func(p *pack.Pack) *pack.Pack {
		return p.RetirerExemple(q.Get("sorte"), q.Get("extra"), q.Get("nom"))
	}, "exemple de contrôle « "+q.Get("nom")+" » retiré", auteurDe(r))
	if err != nil {
		erreurStore(w, err)
		return
	}
	repondre(w, 200, map[string]any{"ok": true})
}

// ---------------------------------------------------------------- le moteur

type controle struct {
	lu       store.PackLu
	monstres []*fiches.Monstre
	// par référence, et par nom : leurs places, dans l'ordre du pack (un même nom peut revenir)
	elements, objets, betes index
	catalogue               []*pack.ObjetCatalogue
	voies                   index
}

// index : où se trouve ce qui porte une référence ou un nom.
type index struct{ ref, nom map[string][]int }

func indexer(n int, de func(int) (ref, nom string)) index {
	x := index{map[string][]int{}, map[string][]int{}}
	for i := range n {
		ref, nom := de(i)
		if ref != "" {
			x.ref[ref] = append(x.ref[ref], i)
		}
		x.nom[pack.Cle(nom)] = append(x.nom[pack.Cle(nom)], i)
	}
	return x
}

// chercher : la première place dont la référence ou le nom est d, et que garde accepte ; -1 : aucune.
func (x index) chercher(d string, garde func(int) bool) int {
	la := -1
	for _, l := range [][]int{x.ref[d], x.nom[pack.Cle(d)]} {
		if i := slices.IndexFunc(l, garde); i >= 0 && (la < 0 || l[i] < la) {
			la = l[i]
		}
	}
	return la
}

func tout(int) bool { return true }

func nouveauControle(lu store.PackLu, monstres []*fiches.Monstre) *controle {
	k := &controle{lu: lu, monstres: monstres}
	l := lu.Pack.Elements()
	k.elements = indexer(len(l), func(i int) (string, string) { return l[i].Ref, l[i].Nom })
	k.voies = indexer(len(lu.Voies), func(i int) (string, string) { return lu.Voies[i].Ref, lu.Voies[i].Nom })
	for i := range lu.Pack.Equipement {
		k.catalogue = append(k.catalogue, &lu.Pack.Equipement[i])
	}
	for _, x := range lu.Pack.Extras {
		for i := range x.Equipement {
			k.catalogue = append(k.catalogue, &x.Equipement[i])
		}
	}
	k.objets = indexer(len(k.catalogue), func(i int) (string, string) { return k.catalogue[i].Ref, k.catalogue[i].Nom })
	k.betes = indexer(len(monstres), func(i int) (string, string) { return monstres[i].Ref, monstres[i].Nom })
	return k
}

// reduit : le pack lu, dont la bibliothèque ne garde que ces voies ; les parcourir toutes pour chaque exemple
// coûterait trop.
func (k *controle) reduit(voies []fiches.Voie) store.PackLu {
	lu := k.lu
	lu.Voies = []pack.Voie{}
	for _, v := range voies {
		i := -1
		if v.Ref != "" && len(k.voies.ref[v.Ref]) > 0 {
			i = k.voies.ref[v.Ref][0]
		} else if l := k.voies.nom[pack.Cle(v.Nom)]; len(l) > 0 {
			i = l[0]
		}
		if i >= 0 {
			lu.Voies = append(lu.Voies, k.lu.Voies[i])
		}
	}
	return lu
}

func impossible(format string, a ...any) error { return combat.ErrAction(fmt.Sprintf(format, a...)) }

// unDe : « l'un de : … », les premiers seulement.
func unDe(l []string) string {
	if len(l) == 0 {
		return "il n'y en a aucun"
	}
	suite := ""
	if len(l) > 20 {
		l, suite = l[:20], "…"
	}
	return "possibles : " + strings.Join(l, ", ") + suite
}

// mesures : ce que le moteur trouve, par clé ; les clés d'attendu qui se lisent autrement passent par lire.
type mesures struct {
	valeurs map[string]any
	lire    func(cle string) (any, bool)
	nom     func(cle string) string
}

func nouveauResultat(f pack.Porteur, x *pack.Exemple) resultatExemple {
	return resultatExemple{Fichier: f, Nom: x.Nom, Genre: x.Genre, Origine: x.Origine, Livre: x.Livre, Page: x.Page, Ecarts: []ecartExemple{}}
}

func (k *controle) exemple(f pack.Porteur, x *pack.Exemple) (r resultatExemple) {
	r = nouveauResultat(f, x)
	// une erreur imprévue du moteur ne doit pas empêcher d'importer un jeu
	defer func() {
		if e := recover(); e != nil {
			log.Printf("panique sur un exemple de contrôle : %v\n%s", e, debug.Stack())
			r = nouveauResultat(f, x)
			r.Erreur = "Erreur interne de l'application sur cet exemple : signalez-la."
		}
	}()
	var m mesures
	var err error
	switch x.Genre {
	case pack.ExemplePJ:
		m, err = k.valeursDuPJ(x)
	case pack.ExempleRepos:
		m, err = k.repos(x)
	case pack.ExempleNiveau:
		m, err = k.niveau(x)
	case pack.ExempleJet:
		m, err = k.jet(x)
	case pack.ExempleAttaque:
		m, err = k.attaque(x)
	default:
		err = impossible("Genre d'exemple inconnu.")
	}
	if err != nil {
		r.Erreur = err.Error()
		if e := (fiches.ErrValidation{}); errors.As(err, &e) {
			r.Erreur = majuscule(e.Msg)
		}
		return r
	}
	for _, c := range slices.Sorted(maps.Keys(x.Attendu)) {
		attendu := x.Attendu[c]
		v, ok := m.valeurs[c]
		if !ok && m.lire != nil {
			v, ok = m.lire(c)
		}
		nom := c
		if m.nom != nil {
			nom = m.nom(c)
		}
		r.Verifie++
		if !ok {
			if m.lire == nil {
				nom += " (" + unDe(slices.Sorted(maps.Keys(m.valeurs))) + ")"
			}
			r.Ecarts = append(r.Ecarts, ecartExemple{c, nom, attendu, nil})
		} else if !memeValeur(attendu, v) {
			if l, plusieurs := v.([]string); plusieurs {
				v = l[len(l)-1]
			}
			r.Ecarts = append(r.Ecarts, ecartExemple{c, nom, attendu, v})
		}
	}
	r.OK = len(r.Ecarts) == 0
	return r
}

// memeValeur : un nombre, une case, un texte sans accents ni majuscules ; une liste donne plusieurs noms à la
// même chose (la clé et le nom d'un palier).
func memeValeur(attendu, obtenu any) bool {
	switch o := obtenu.(type) {
	case []string:
		return slices.ContainsFunc(o, func(s string) bool { return memeValeur(attendu, s) })
	case string:
		s, ok := attendu.(string)
		return ok && pack.Cle(s) == pack.Cle(o)
	case bool:
		b, ok := attendu.(bool)
		return ok && b == o
	}
	a, okA := nombreDe(attendu)
	o, okO := nombreDe(obtenu)
	return okA && okO && a == o
}

func nombreDe(v any) (float64, bool) {
	switch x := v.(type) {
	case int:
		return float64(x), true
	case float64:
		return x, !math.IsNaN(x)
	case string: // « 12 » entre guillemets
		n, err := strconv.Atoi(strings.TrimSpace(x))
		return float64(n), err == nil
	}
	return 0, false
}

// pj : la feuille d'un PJ d'exemple, calculée comme celle d'un vrai. libre : une attaque de plus.
func (k *controle) pj(x *pack.PJExemple, libre *fiches.Attaque) (*fiches.Feuille, int, error) {
	niveau := max(1, x.Niveau)
	var voies []fiches.Voie
	portes := map[int]bool{}
	types := map[string]bool{}
	if p := k.lu.Pack.Parcours; p != nil {
		for _, t := range p.Types {
			types[t.Cle] = t.ChampPJ == "" // une voie
		}
	}
	for _, d := range x.Parcours {
		i, e, err := k.element(d)
		if err != nil {
			return nil, 0, err
		}
		if !types[e.Type] {
			portes[i] = true
			continue
		}
		v := fiches.Voie{Nom: e.Nom, Ref: e.Ref, Origine: k.origine(e), Rang: d.Rang}
		for _, r := range e.Rangs {
			v.Capacites = append(v.Capacites, r.Nom)
		}
		if d.Rang > len(e.Rangs) && len(e.Rangs) > 0 {
			return nil, 0, impossible("« %s » n'a que %d rangs.", e.Nom, len(e.Rangs))
		}
		voies = append(voies, v)
	}
	var objets []map[string]any
	for _, nom := range x.Objets {
		o, err := k.objet(nom)
		if err != nil {
			return nil, 0, err
		}
		objets = append(objets, map[string]any{"nom": o.Nom, "quantite": 1, "porte": o.Emplacement != "", "emplacement": o.Emplacement, "bonus": o.Bonus, "arme": o.Arme})
	}
	competences := map[string]fiches.Competence{}
	for c, v := range x.Competences {
		switch n := v.(type) {
		case bool:
			competences[c] = fiches.Competence{Coche: n}
		case float64:
			competences[c] = fiches.Competence{Points: int(n)}
		default:
			return nil, 0, impossible("Compétence « %s » : un nombre de points, ou true pour une case.", c)
		}
	}
	if err := k.clesConnues(x); err != nil {
		return nil, 0, err
	}
	neuve := fiches.FeuilleNeuve(k.lu.Regles)
	ressources := neuve.Ressources
	for c, j := range x.Ressources {
		r := ressources[c]
		if j.Max != 0 {
			r.Max = j.Max
		}
		if r.Actuel = j.Actuel; r.Actuel == nil && neuve.Ressources[c].Actuel != nil {
			n := r.Max // un maximum saisi : pleine
			r.Actuel = &n
		}
		ressources[c] = r
	}
	feuille := map[string]any{"carac": x.Carac, "champs": x.Champs, "competences": competences, "divers": x.Divers, "ressources": ressources, "voies": voies, "inventaire": objets}
	for _, c := range []string{"carac", "champs", "divers"} { // absent, et non vide
		if s := fmt.Sprint(feuille[c]); s == "map[]" {
			delete(feuille, c)
		}
	}
	if libre != nil {
		feuille["attaques"] = []fiches.Attaque{*libre}
	}
	raw, err := json.Marshal(feuille)
	if err != nil {
		return nil, 0, err
	}
	f, err := fiches.NormaliserFeuille(raw, niveau, k.lu.Regles, k.apports(voies, portes))
	if err == nil {
		err = tablesConnues(k.lu.Pack, armesDe(f), nil)
	}
	return f, niveau, err
}

// apports : portes, les places des éléments que le PJ a par sa fiche.
func (k *controle) apports(voies []fiches.Voie, portes map[int]bool) fiches.Apports {
	var l []pack.Element
	for _, i := range slices.Sorted(maps.Keys(portes)) {
		l = append(l, k.lu.Pack.Elements()[i])
	}
	return apportsDans(k.reduit(voies), caches{}, voies, l)
}

// clesConnues : une faute de frappe dans une clé ne passe pas pour un écart.
func (k *controle) clesConnues(x *pack.PJExemple) error {
	p := k.lu.Pack
	verifier := func(quoi string, cles []string, connues []string) error {
		for _, c := range slices.Sorted(slices.Values(cles)) {
			if !slices.Contains(connues, c) {
				return impossible("%s « %s » inconnue des règles ; %s.", quoi, c, unDe(connues))
			}
		}
		return nil
	}
	var caracs, champs, comps, res, derivees []string
	for _, y := range p.Caracteristiques {
		caracs = append(caracs, y.Cle)
	}
	for _, y := range p.Champs {
		champs = append(champs, y.Cle)
	}
	for _, y := range p.Competences {
		comps = append(comps, y.Cle)
	}
	for _, y := range p.Ressources {
		res = append(res, y.Cle)
	}
	for _, y := range p.Derivees {
		derivees = append(derivees, y.Cle)
	}
	for _, y := range []struct {
		quoi          string
		cles, connues []string
	}{{"Caractéristique", slices.Collect(maps.Keys(x.Carac)), caracs}, {"Clé de champ", slices.Collect(maps.Keys(x.Champs)), champs},
		{"Compétence", slices.Collect(maps.Keys(x.Competences)), comps}, {"Ressource", slices.Collect(maps.Keys(x.Ressources)), res},
		{"Valeur (« divers »)", slices.Collect(maps.Keys(x.Divers)), derivees}} {
		if err := verifier(y.quoi, y.cles, y.connues); err != nil {
			return err
		}
	}
	return nil
}

func (k *controle) element(d pack.ElementExemple) (int, *pack.Element, error) {
	l := k.lu.Pack.Elements()
	duType := func(i int) bool { return d.Type == "" || l[i].Type == d.Type }
	if i := k.elements.chercher(d.Element, duType); i >= 0 {
		return i, &l[i], nil
	}
	var noms []string
	for i := range l {
		if duType(i) {
			noms = append(noms, l[i].Nom)
		}
	}
	return 0, nil, impossible("Élément « %s » introuvable ; %s.", d.Element, unDe(noms))
}

// origine : celle qu'aurait cette voie posée par l'écran de la feuille.
func (k *controle) origine(e *pack.Element) string {
	premiere := ""
	for _, t := range k.lu.Pack.Parcours.Types {
		if t.Origine && t.Cle == e.Type {
			return t.Cle
		}
		if t.Origine && premiere == "" {
			premiere = t.Cle
		}
	}
	if premiere == "" {
		return e.Type
	}
	return premiere
}

func (k *controle) objet(nom string) (*pack.ObjetCatalogue, error) {
	if i := k.objets.chercher(nom, tout); i >= 0 {
		return k.catalogue[i], nil
	}
	var noms []string
	for _, x := range k.catalogue {
		noms = append(noms, x.Nom)
	}
	return nil, impossible("Objet « %s » introuvable dans « equipement » ; %s.", nom, unDe(noms))
}

func (k *controle) monstre(nom string) (*fiches.Monstre, error) {
	if i := k.betes.chercher(nom, tout); i >= 0 {
		return k.monstres[i], nil
	}
	var noms []string
	for _, m := range k.monstres {
		noms = append(noms, m.Nom)
	}
	return nil, impossible("Monstre « %s » introuvable au bestiaire ; %s.", nom, unDe(noms))
}

// deFeuille : ce qui se lit d'une feuille : ses valeurs, ses ressources, ses champs, et ses attaques.
func (k *controle) deFeuille(f *fiches.Feuille) mesures {
	rg := k.lu.Regles
	return mesures{nom: func(c string) string { return k.nomme(c) }, lire: func(c string) (any, bool) {
		if e, ok := f.Erreurs[c]; ok {
			return "ne se calcule pas : " + e, true
		}
		if n, ok := f.Valeurs[c]; ok {
			return n, true
		}
		genre, cle, _ := strings.Cut(c, ".")
		switch genre {
		case "ressource":
			cle, plus, _ := strings.Cut(cle, ".")
			if !rg.RessourceConnue(cle) {
				return nil, false
			}
			switch plus {
			case "max":
				return f.MaxDe(cle), true
			case "":
				return f.ActuelDe(cle), true
			}
		case "champ":
			if v := f.Champ(rg, cle); v != nil {
				return v, true
			}
		case "attaque", "degats": // d'un type d'attaque, ou d'un objet porté (attaque.longue_perche)
			for _, a := range f.Attaques {
				if a.Type == cle || enCle(a.Nom) == cle {
					if genre == "attaque" {
						return a.Bonus, true
					}
					return a.DmTotal, true
				}
			}
		}
		return nil, false
	}}
}

// enCle : un nom écrit comme une clé : « Gaffe ferrée » → gaffe_ferree.
func enCle(nom string) string {
	return strings.Join(strings.FieldsFunc(pack.Cle(nom), func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') }), "_")
}

func (k *controle) nomme(c string) string {
	if n := k.lu.Regles.NomCible(c); n != "" && n != c {
		return n
	}
	if cle, ok := strings.CutPrefix(c, "ressource."); ok {
		return k.lu.Regles.NomCible("ressource." + strings.TrimSuffix(cle, ".max") + ".max")
	}
	return c
}

// avecAttaques : une ligne nue par type d'attaque, pour en lire le bonus sans arme.
func (k *controle) avecAttaques(x *pack.Exemple) *fiches.Attaque {
	for c := range x.Attendu {
		if cle, ok := strings.CutPrefix(c, "attaque."); ok && k.lu.Regles.AttaqueConnue(cle) {
			return &fiches.Attaque{Nom: cle, Type: cle}
		}
	}
	return nil
}

func (k *controle) valeursDuPJ(x *pack.Exemple) (mesures, error) {
	f, _, err := k.pj(x.PJ, k.avecAttaques(x))
	if err != nil {
		return mesures{}, err
	}
	return k.deFeuille(f), nil
}

func (k *controle) repos(x *pack.Exemple) (mesures, error) {
	f, niveau, err := k.pj(x.PJ, nil)
	if err != nil {
		return mesures{}, err
	}
	var de *int
	if len(x.Des) > 0 {
		n := 0
		for _, d := range x.Des {
			n += d
		}
		de = &n
	}
	sansDe := false
	if _, err := f.Reposer(x.Repos, de, func(int) int { sansDe = true; return 1 }, niveau, k.lu.Regles); err != nil {
		return mesures{}, err
	}
	if sansDe {
		return mesures{}, impossible("Ce repos lance un dé : donnez son résultat dans « des ».")
	}
	f.Deriver(niveau, k.lu.Regles)
	return k.deFeuille(f), nil
}

// niveau : le PJ passe au niveau suivant.
func (k *controle) niveau(x *pack.Exemple) (mesures, error) {
	f, niveau, err := k.pj(x.PJ, nil)
	if err != nil {
		return mesures{}, err
	}
	choix := fiches.ChoixMontee{Des: x.Des, Etapes: map[string]string{}}
	if p := k.lu.Pack.Progression; p != nil {
		for _, e := range p.Etapes {
			choix.Etapes[e.Cle] = "exemple"
		}
	}
	if (k.lu.Pack.Progression == nil || len(k.lu.Pack.Progression.Gains) == 0) && len(x.Des) == 1 {
		choix.Vie, choix.Des = &x.Des[0], nil
	}
	for _, d := range x.Rangs {
		_, e, err := k.element(d)
		if err != nil {
			return mesures{}, err
		}
		i := slices.IndexFunc(f.Voies, func(v fiches.Voie) bool { return pack.Cle(v.Nom) == pack.Cle(e.Nom) })
		if i < 0 {
			return mesures{}, impossible("« %s » n'est pas dans « parcours » du PJ : ajoutez-le, au rang 0 s'il commence.", d.Element)
		}
		choix.Rangs = append(choix.Rangs, fiches.ChoixRang{Voie: i, Rang: d.Rang})
	}
	if _, err := f.Monter(niveau+1, choix, k.lu.Regles, 0); err != nil {
		return mesures{}, err
	}
	portes := map[int]bool{}
	for _, d := range x.PJ.Parcours {
		if i, _, err := k.element(d); err == nil {
			portes[i] = true
		}
	}
	f.PrendreApports(k.apports(f.Voies, portes))
	f.Deriver(niveau+1, k.lu.Regles)
	return k.deFeuille(f), nil
}

// combattant : un PJ, un monstre, ou un inconnu. libre : voir pj.
func (k *controle) combattant(id string, x *pack.PJExemple, monstre string, c *pack.CibleExemple, libre *fiches.Attaque) (*combat.Combattant, error) {
	var f combat.FicheCombat
	kind := "monstre"
	switch {
	case x != nil:
		fe, niveau, err := k.pj(x, libre)
		if err != nil {
			return nil, err
		}
		f, kind = ficheDeFeuille(k.reduit(fe.Voies), 1, "le PJ", niveau, fe), "pj"
		f.Nom = "le PJ"
	case monstre != "":
		m, err := k.monstre(monstre)
		if err != nil {
			return nil, err
		}
		f = ficheDeMonstre(k.lu.Combat, 1, m)
		f.Attaques = slices.Clone(f.Attaques)
		for i := range f.Attaques {
			f.Attaques[i].Zone = nil // une cible à la fois
		}
	default:
		f = combat.FicheCombat{Nom: "La cible", Pv: 1000}
		if id == "a" {
			f.Nom = "Le jet"
		}
		if c != nil {
			if c.Pv > 0 {
				f.Pv = c.Pv
			}
			connues := valeursDuPack(k.lu.Pack)
			for _, v := range slices.Sorted(maps.Keys(c.Valeurs)) {
				if !slices.Contains(connues, v) {
					return nil, impossible("Cible : les règles n'ont pas de valeur « %s » ; %s.", v, unDe(connues))
				}
			}
			f.Valeurs, f.Resistances = c.Valeurs, c.Resistances
		}
	}
	return deFiche(id, f, kind), nil
}

func deFiche(id string, f combat.FicheCombat, kind string) *combat.Combattant {
	c := combat.DepuisFiche(f, "", "", kind)
	c.ID = id
	return c
}

// tireur donne au moteur les dés de l'exemple, dans l'ordre où il les demande.
type tireur struct {
	des    []int
	lus    int
	faute  string
	voulus []int // les faces demandées
}

func (t *tireur) de(faces int) int {
	t.voulus = append(t.voulus, faces)
	if t.lus < len(t.des) {
		n := t.des[t.lus]
		if t.lus++; n >= 1 && n <= faces {
			return n
		}
		t.faute = fmt.Sprintf("%d ne se tire pas sur un d%d", n, faces)
	}
	return 1
}

// verdict : les dés donnés sont ceux que le moteur a demandés.
func (t *tireur) verdict() error {
	var l []string
	for _, f := range t.voulus {
		l = append(l, fmt.Sprintf("d%d", f))
	}
	if t.faute == "" && len(t.des) != len(t.voulus) {
		t.faute = fmt.Sprintf("%d donnés, %d lancés", len(t.des), len(t.voulus))
	}
	if t.faute != "" {
		return impossible("« des_degats » : %s. Dés lancés, dans l'ordre : %s.", t.faute, orAucun(strings.Join(l, ", ")))
	}
	return nil
}

func orAucun(s string) string {
	if s == "" {
		return "aucun"
	}
	return s
}

func sansNil(l []int) []int {
	if l == nil {
		return []int{}
	}
	return l
}

func (k *controle) jet(x *pack.Exemple) (mesures, error) {
	c, err := k.combattant("a", x.PJ, x.Monstre, nil, nil)
	if err != nil {
		return mesures{}, err
	}
	test := x.Test
	var tests []string
	for _, t := range k.lu.Pack.Tests {
		tests = append(tests, t.Cle)
		if test == "" && x.Competence != "" && t.Sur != "caracteristiques" {
			test = t.Cle
		}
	}
	if test != "" && !slices.Contains(tests, test) || test == "" && (x.Competence != "" || x.Valeur != nil) {
		return mesures{}, impossible("Une compétence, ou une « valeur », se joue avec un des « tests » des règles ; %s.", unDe(tests))
	}
	a := combat.Action{Type: "test", ID: "a", Test: test, Competence: x.Competence, Carac: x.Carac, Difficulte: x.Difficulte, Divers: x.Divers,
		Parametres: x.Parametres, Variantes: x.Variantes, Des: sansNil(x.Des)}
	if x.Valeur != nil {
		a.Valeur, _ = json.Marshal(*x.Valeur)
	}
	st := combat.NouveauDe("contrôle", []*combat.Combattant{c}, k.lu.Combat, true)
	if err := st.Appliquer(a); err != nil {
		return mesures{}, err
	}
	j := st.Test.Jet.Jet
	if j.Attend() {
		return mesures{}, impossible("Ce jet laisse choisir les dés à garder : un exemple ne sait pas le jouer.")
	}
	if err := desDonnes(j, x.Des, "des"); err != nil {
		return mesures{}, err
	}
	v := duJet(j)
	v["reussi"] = st.Test.Reussi
	return mesures{valeurs: v}, nil
}

// desDonnes : un jet qui lance des dés les reçoit de l'exemple, jamais du hasard.
func desDonnes(j *combat.JetEnCours, l []int, champ string) error {
	if len(j.Des) > 0 && len(l) == 0 {
		return impossible("Donnez les dés du jet dans « %s ».", champ)
	}
	return nil
}

// duJet : ce qui se lit d'un jet.
func duJet(j *combat.JetEnCours) map[string]any {
	v := map[string]any{"total": j.Total, "palier": []string{j.Verdict.Cle, j.Verdict.Nom}, "reussi": j.Verdict.Reussite, "marge": j.Marge}
	if j.Verdict.Nom == "" {
		v["palier"] = []string{j.Verdict.Cle}
	}
	if j.Seuil != nil {
		v["seuil"] = *j.Seuil
	}
	if j.Localisation != "" {
		v["localisation"] = j.Localisation
	}
	for _, r := range j.Resultats {
		v["res."+r.Cle] = r.Valeur
	}
	return v
}

// attaque : un coup contre la cible, dés donnés, jusqu'aux dégâts subis.
func (k *controle) attaque(x *pack.Exemple) (mesures, error) {
	if x.PJ == nil && x.Monstre == "" {
		return mesures{}, impossible("Dites qui attaque : « pj » ou « monstre ».")
	}
	if x.Capacite != "" {
		return k.capacite(x)
	}
	var libre *fiches.Attaque
	if x.PJ != nil && k.lu.Regles.AttaqueConnue(x.Attaque) {
		libre = &fiches.Attaque{Nom: x.Attaque, Type: x.Attaque, Dm: x.Dm}
	}
	st, rang, err := k.duel(x, libre, x.Attaque)
	if err != nil {
		return mesures{}, err
	}
	a := actionExemple(x, rang)
	if x.Dm != "" && libre == nil {
		a.Dm = &x.Dm
	}
	return k.coup(st, a, x)
}

func actionExemple(x *pack.Exemple, rang int) combat.Action {
	defense := x.Defense
	return combat.Action{Type: "attaque", Att: "a", Cible: "c", Attaque: rang, Act: "G", Mode: "manuel", Divers: x.Divers, Des: sansNil(x.Des),
		Variantes: x.Variantes, Parametres: x.Parametres, Defense: &defense, DesOpp: sansNil(x.DesDefense)}
}

// duel : l'attaquant et la cible, et le rang de l'attaque de ce nom chez l'attaquant.
func (k *controle) duel(x *pack.Exemple, libre *fiches.Attaque, nom string) (*combat.Etat, int, error) {
	a, err := k.combattant("a", x.PJ, x.Monstre, nil, libre)
	if err != nil {
		return nil, 0, err
	}
	cible := x.Cible
	if cible == nil {
		cible = &pack.CibleExemple{}
	}
	c, err := k.combattant("c", cible.PJ, cible.Monstre, cible, nil)
	if err != nil {
		return nil, 0, err
	}
	rang := 0
	if nom != "" || len(a.Attaques) > 1 {
		var noms []string
		for _, y := range a.Attaques {
			noms = append(noms, y.Nom)
		}
		if o, err := k.objet(nom); err == nil && x.PJ != nil {
			nom = o.Nom // donné par sa référence
		}
		if rang = slices.IndexFunc(a.Attaques, func(y fiches.Attaque) bool { return pack.Cle(y.Nom) == pack.Cle(nom) }); rang < 0 {
			return nil, 0, impossible("Attaque « %s » introuvable ; %s.", nom, unDe(noms))
		}
	}
	return combat.NouveauDe("contrôle", []*combat.Combattant{a, c}, k.lu.Combat, true), rang, nil
}

func (k *controle) coup(st *combat.Etat, a combat.Action, x *pack.Exemple) (mesures, error) {
	t := &tireur{des: x.DesDegats}
	st.Tireur = t.de
	if err := st.Appliquer(a); err != nil {
		return mesures{}, err
	}
	r := st.Resultat
	if r.Jet == nil || r.Jet.Attend() {
		return mesures{}, impossible("Ce jet laisse choisir les dés à garder : un exemple ne sait pas le jouer.")
	}
	if err := desDonnes(r.Jet, x.Des, "des"); err != nil {
		return mesures{}, err
	}
	v := duJet(r.Jet)
	v["reussi"] = r.Verdict != "miss"
	if r.Defense != nil {
		if err := desDonnes(r.Defense.Jet, x.DesDefense, "des_defense"); err != nil {
			return mesures{}, err
		}
		v["defense"] = r.Defense.Total
	} else if r.Jet.Seuil != nil {
		v["defense"] = *r.Jet.Seuil
	}
	if r.Verdict == "miss" {
		v["degats"], v["subis"] = 0, 0
		return mesures{valeurs: v}, nil
	}
	_, degats := x.Attendu["degats"]
	_, subis := x.Attendu["subis"]
	if !degats && !subis && len(x.DesDegats) == 0 {
		return mesures{valeurs: v}, nil // ses dégâts n'intéressent pas l'exemple
	}
	if err := t.verdict(); err != nil {
		return mesures{}, err
	}
	if r.Brut == nil {
		return mesures{}, impossible("Cette attaque n'a pas de formule de dégâts.")
	}
	if e := r.Encaissement; e != nil && r.Applique == nil {
		if !e.Facultatif {
			if subis {
				return mesures{}, impossible("La cible doit encaisser (« %s ») : un exemple ne sait pas le jouer. Retirez « subis ».", e.Nom)
			}
		} else if err := st.Appliquer(combat.Action{Type: "encaisser", Cle: "passer"}); err != nil {
			return mesures{}, err
		}
	}
	v["degats"] = *r.Brut
	if len(r.DegatsParts) > 0 { // avant ce que les résistances en laissent
		n := 0
		for _, p := range r.DegatsParts {
			n += *p.Brut
		}
		v["degats"] = n
	}
	if r.Final != nil {
		v["subis"] = *r.Final
	}
	return mesures{valeurs: v}, nil
}

// capacite : un sort ou une capacité du PJ ; avec un jet d'attaque si les règles en demandent un.
func (k *controle) capacite(x *pack.Exemple) (mesures, error) {
	if x.PJ == nil {
		return mesures{}, impossible("Une capacité est celle d'un PJ : donnez « pj » avec l'élément dans « parcours ».")
	}
	c, err := k.combattant("a", x.PJ, "", nil, nil)
	if err != nil {
		return mesures{}, err
	}
	var noms []string
	i := slices.IndexFunc(c.Actives, func(y combat.CapaciteActive) bool {
		noms = append(noms, y.Nom)
		return pack.Cle(y.Nom) == pack.Cle(x.Capacite)
	})
	if i < 0 {
		return mesures{}, impossible("Capacité « %s » introuvable parmi celles que ce PJ a atteintes et qui ont une « action » ; %s.", x.Capacite, unDe(noms))
	}
	act := c.Actives[i].Action
	if act == nil {
		return mesures{}, impossible("La capacité « %s » n'a pas d'« action » à jouer.", x.Capacite)
	}
	if act.Attaque != "" {
		st, rang, err := k.duel(x, &fiches.Attaque{Nom: act.Attaque, Type: act.Attaque, Mod: act.Bonus}, act.Attaque)
		if err != nil {
			return mesures{}, err
		}
		a := actionExemple(x, rang)
		type_, parts := act.TypeDegats, act.Parts
		if type_ != "" {
			a.TypeDegats = &type_
		}
		if parts == nil {
			parts = []modele.PartDegats{}
		}
		a.Dm, a.Parts = &act.Degats, &parts
		return k.coup(st, a, x)
	}
	if act.Degats == "" && len(act.Parts) == 0 {
		return mesures{}, impossible("La capacité « %s » n'inflige pas de dégâts.", x.Capacite)
	}
	jouer := func(x *pack.Exemple) (int, error) {
		st, _, err := k.duel(x, &fiches.Attaque{Nom: "?"}, "?")
		if err != nil {
			return 0, err
		}
		t := &tireur{des: x.DesDegats}
		st.Tireur = t.de
		c := st.Cbts["a"]
		c.Actives = slices.Clone(c.Actives)
		seul := *act
		seul.Zone = nil // une cible à la fois
		c.Actives[i].Action = &seul
		a := combat.Action{Type: "capacite", ID: "a", Cible: "c", Capacite: c.Actives[i].Cle, Dm: &act.Degats, Parts: &act.Parts, TypeDegats: &act.TypeDegats}
		cible := st.Cbts["c"]
		cible.PvMax += 1_000_000 // tout ce qu'il subit se compte, même au-delà de sa vie
		cible.Pv += 1_000_000
		avant := cible.Pv
		if err := st.Appliquer(a); err != nil {
			return 0, err
		}
		return avant - cible.Pv, t.verdict()
	}
	subis, err := jouer(x)
	if err != nil {
		return mesures{}, err
	}
	nue := *x
	nue.Cible = nil // les dégâts, contre une cible que rien ne protège
	degats, err := jouer(&nue)
	return mesures{valeurs: map[string]any{"degats": degats, "subis": subis}}, err
}
