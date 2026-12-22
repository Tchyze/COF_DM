package serveur

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"

	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/pack"
	"github.com/Tchyze/cof_dm/internal/pack/ancien"
	"github.com/Tchyze/cof_dm/internal/store"
)

// Le pack système de l'univers : ce que le code ne contient pas (feuille, combat, créateur de
// monstre, rencontres, parcours). Il s'importe depuis le fichier du MJ ; sans lui, les fiches et les
// feuilles se saisissent librement.

func (s *Serveur) routesPack() {
	m := s.mux
	m.HandleFunc("GET /api/pack", s.packLire)
	m.HandleFunc("GET /api/pack/export", s.packExporter)
	m.HandleFunc("POST /api/pack/import", s.packImporter)
	m.HandleFunc("DELETE /api/pack", s.packVider)
	m.HandleFunc("GET /api/pack/parcours", s.parcoursLister)
	m.HandleFunc("POST /api/pack/parcours", s.elementCreer)
	m.HandleFunc("GET /api/pack/parcours/{id}", s.elementLire)
	m.HandleFunc("PUT /api/pack/parcours/{id}", s.elementModifier)
	m.HandleFunc("DELETE /api/pack/parcours/{id}", s.elementSupprimer)
	m.HandleFunc("GET /api/emplacements", s.emplacementsLire)
}

// reglesFeuille : ce que le pack dit de la feuille (nil : saisie libre).
func (s *Serveur) reglesFeuille() *ancien.Feuille { return s.store.Pack().Personnage }

// reglesCombat : ce que le pack dit du combat (nil : combat minimal).
func (s *Serveur) reglesCombat() *ancien.Combat { return s.store.Pack().Combat }

// orVide : des règles de feuille sans aucune borne quand l'univers n'en a pas.
func orVide(f *ancien.Feuille) *ancien.Feuille {
	if f == nil {
		return &ancien.Feuille{}
	}
	return f
}

// manquesFeuille : ce que le pack ne définit pas pour la feuille ; rien sans pack (saisie libre). Un
// pack illisible s'annonce ici.
func manquesFeuille(lu store.PackLu) []ancien.Manque {
	if lu.Err != nil {
		return []ancien.Manque{{Cle: "pack", Texte: "pack système illisible, la feuille est en saisie libre : " + lu.Err.Error()}}
	}
	if lu.Pack == nil {
		return nil
	}
	return lu.Personnage.Manques()
}

// listes : les choix des champs « Liste » des fiches, déduits du pack. Peuples et profils : les
// éléments des types qui remplissent ces champs du PJ ; les listes des PNJ y ajoutent les leurs.
func listes(p *pack.Pack) map[string][]string {
	l := map[string][]string{"peuples": {}, "profils": {}, "peuples_pnj": {}, "profils_pnj": {}, "tailles": {}, "categories": {}}
	if p == nil {
		return l
	}
	ajouter := func(nom, v string) {
		if v != "" && !slices.Contains(l[nom], v) {
			l[nom] = append(l[nom], v)
		}
	}
	noms := map[string]string{}
	if p.Parcours != nil {
		for _, t := range p.Parcours.Types {
			noms[t.Cle] = map[string]string{"origine": "peuples", "metier": "profils"}[t.ChampPJ]
		}
	}
	for _, e := range p.Elements() {
		if nom := noms[e.Type]; nom != "" {
			ajouter(nom, e.Nom)
		}
	}
	for _, nom := range []string{"peuples", "profils"} {
		for _, v := range l[nom] {
			ajouter(nom+"_pnj", v)
		}
	}
	for nom := range l {
		for _, v := range p.Listes[nom] {
			ajouter(nom, v)
		}
	}
	if c := p.Creatures; c != nil {
		for _, x := range c.Tailles {
			ajouter("tailles", x.Nom)
		}
		for _, x := range c.Categories {
			ajouter("categories", x.Nom)
		}
	}
	return l
}

func totalElements(p *pack.Pack) map[string]int {
	out := map[string]int{}
	if p != nil {
		for _, e := range p.Elements() {
			out[e.Type]++
		}
	}
	return out
}

// typesDeLUnivers : les types de fiches, dont les champs « Liste » reçoivent les choix du pack de
// l'univers.
func (s *Serveur) typesDeLUnivers() []modele.Type {
	l := listes(s.store.Pack().Pack)
	out := make([]modele.Type, len(modele.Types))
	for i, t := range modele.Types {
		t.Champs = append([]modele.Champ(nil), t.Champs...)
		for k := range t.Champs {
			if c := &t.Champs[k]; c.Liste != "" {
				c.Options = l[c.Liste]
			}
		}
		out[i] = t
	}
	return out
}

// emplacementsLire : où se portent les objets (ceux du pack, sinon ceux par défaut), pour les
// chiffres d'une fiche « Objet ».
func (s *Serveur) emplacementsLire(w http.ResponseWriter, r *http.Request) {
	repondre(w, 200, s.reglesFeuille().LesEmplacements())
}

// packLire : le pack sans ses éléments, avec ce que les écrans en lisent.
func (s *Serveur) packLire(w http.ResponseWriter, r *http.Request) {
	lu := s.store.Pack()
	var p *pack.Pack
	if lu.Pack != nil {
		p = lu.Pack.SansElements()
	}
	manque := manquesFeuille(lu)
	if manque == nil {
		manque = []ancien.Manque{}
	}
	out := map[string]any{"pack": p, "personnage": lu.Personnage, "combat": lu.Combat, "listes": listes(lu.Pack),
		"personnage_manque": manque, "total": totalElements(lu.Pack)}
	if lu.Err != nil {
		out["erreur"] = lu.Err.Error()
	}
	repondre(w, 200, out)
}

// packJoueur : GET /api/pack pour un joueur (compte joueur, ou page des joueurs à la maison).
func (s *Serveur) packJoueur(w http.ResponseWriter, r *http.Request) {
	lu := s.store.Pack()
	repondre(w, 200, map[string]any{"pack": packPourJoueurs(lu.Pack), "personnage": reglesPourJoueur(lu.Personnage),
		"etats": s.etatsDesPJ(r)})
}

// fichierPack : le pack entier en un fichier, sans les identifiants de l'univers ; nil sans pack.
func fichierPack(lu store.PackLu) ([]byte, error) {
	if lu.Pack == nil {
		return nil, lu.Err
	}
	elements := slices.Clone(lu.Pack.Elements())
	for i := range elements {
		elements[i].ID = 0
	}
	return lu.Pack.AvecElements(elements).Exporter()
}

func (s *Serveur) packExporter(w http.ResponseWriter, r *http.Request) {
	data, err := fichierPack(s.store.Pack())
	if err != nil {
		erreur(w, 422, majuscule(err.Error())+".")
		return
	}
	if data == nil {
		erreur(w, 404, "Aucun pack système dans cet univers.")
		return
	}
	enTetes(w)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="pack-cof-dm.json"`)
	_, _ = w.Write(data)
}

// confirme : la requête confirme un changement de système.
func confirme(r *http.Request) bool {
	ok, _ := strconv.ParseBool(r.URL.Query().Get("confirmer"))
	return ok
}

// erreurPack : un changement ou un retrait de système non confirmé répond 409, avec « confirmer ».
func erreurPack(w http.ResponseWriter, err error) {
	var c *store.ErrChangementSysteme
	var retrait *store.ErrRetraitPack
	if errors.As(err, &c) || errors.As(err, &retrait) {
		repondre(w, 409, map[string]any{"detail": err.Error(), "confirmer": true})
		return
	}
	erreurStore(w, err)
}

// packImporter : ?etiquette=officielle|maison donne cette étiquette à tous les éléments du fichier ;
// sans elle, chacun garde la sienne. ?confirmer=1 accepte de changer de système.
func (s *Serveur) packImporter(w http.ResponseWriter, r *http.Request) {
	corps, err := lireCorps(r, pack.TailleMax)
	if err != nil {
		erreurStore(w, err)
		return
	}
	libere, ok := s.placeLourde(w)
	if !ok {
		return
	}
	defer libere()
	n, err := pack.Lire(corps)
	if err != nil {
		erreur(w, 422, majuscule(err.Error())+".")
		return
	}
	if e := r.URL.Query().Get("etiquette"); e != "" {
		if err := n.Etiqueter(e); err != nil {
			erreur(w, 422, majuscule(err.Error())+".")
			return
		}
	}
	bilan, err := s.store.ImporterPack(n, confirme(r), auteurDe(r))
	if err != nil {
		erreurPack(w, err)
		return
	}
	lu := s.store.Pack()
	manque := manquesFeuille(lu)
	if manque == nil {
		manque = []ancien.Manque{}
	}
	repondre(w, 200, map[string]any{"bilan": bilan, "cle": n.Cle, "titre": n.Titre, "total": totalElements(lu.Pack), "personnage_manque": manque})
}

// packVider retire le pack : les fiches et les feuilles gardent leurs valeurs, leurs champs se
// saisissent librement. Comme un changement de système, se confirme quand l'univers s'en sert.
func (s *Serveur) packVider(w http.ResponseWriter, r *http.Request) {
	if err := s.store.ViderPack(confirme(r), auteurDe(r)); err != nil {
		erreurPack(w, err)
		return
	}
	repondre(w, 200, map[string]bool{"ok": true})
}

// ---------------------------------------------------------------- éléments de parcours

const msgElementIntrouvable = "Élément introuvable dans la bibliothèque."

// vueParcours : les types et des éléments du pack.
func vueParcours(p *pack.Pack, elements []pack.Element) map[string]any {
	types := []pack.TypeParcours{}
	if p != nil && p.Parcours != nil && p.Parcours.Types != nil {
		types = p.Parcours.Types
	}
	if elements == nil {
		elements = []pack.Element{}
	}
	return map[string]any{"types": types, "elements": elements}
}

// parcoursLister : ?type=<clé> ne garde qu'un type.
func (s *Serveur) parcoursLister(w http.ResponseWriter, r *http.Request) {
	p := s.store.Pack().Pack
	var elements []pack.Element
	if p != nil {
		t := r.URL.Query().Get("type")
		for _, e := range p.Elements() {
			if t == "" || e.Type == t {
				elements = append(elements, e)
			}
		}
	}
	repondre(w, 200, vueParcours(p, elements))
}

// champPJ : le champ de la fiche PJ que remplit ce type (« » : une voie).
func champPJ(p *pack.Pack, typ string) string {
	if p != nil && p.Parcours != nil {
		for _, t := range p.Parcours.Types {
			if t.Cle == typ {
				return t.ChampPJ
			}
		}
	}
	return ""
}

// champFiche : le champ de la fiche PJ qui porte le nom d'un élément de ce champ du pack (les champs
// de la fiche ne changent de nom qu'avec les caractéristiques en table).
var champFiche = map[string]string{"origine": "peuple", "metier": "profil"}

// parcoursDuPJ : ce que le joueur d'un PJ lit des parcours : les voies de sa feuille, son profil et
// son peuple, rien d'autre.
func (s *Serveur) parcoursDuPJ(e store.Entite) (map[string]any, error) {
	f, _, _, err := s.feuilleDe(e)
	if err != nil {
		return nil, err
	}
	p := s.store.Pack().Pack
	var out []pack.Element
	if p != nil {
		for _, x := range p.Elements() {
			if champ := champPJ(p, x.Type); champ != "" {
				v, _ := e.Data[champFiche[champ]].(string)
				if pack.Cle(v) != "" && pack.Cle(v) == pack.Cle(x.Nom) {
					out = append(out, x)
				}
				continue
			}
			for _, v := range f.Voies {
				if pack.Cle(v.Nom) == pack.Cle(x.Nom) || (x.Ref != "" && v.Ref == x.Ref) {
					out = append(out, x)
					break
				}
			}
		}
	}
	if p != nil {
		c := champsCaches(p)
		for i := range out {
			out[i] = c.element(out[i])
		}
	}
	return vueParcours(p, out), nil
}

// parcoursJoueur : GET /api/pack/parcours?pj=<id> pour un joueur : la part qui concerne ce PJ ;
// sans PJ, rien.
func (s *Serveur) parcoursJoueur(pjDe func(http.ResponseWriter, *http.Request) (store.Entite, bool)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("pj") == "" {
			repondre(w, 200, vueParcours(nil, nil))
			return
		}
		r.SetPathValue("id", r.URL.Query().Get("pj"))
		e, ok := pjDe(w, r)
		if !ok {
			return
		}
		out, err := s.parcoursDuPJ(e)
		if err != nil {
			erreurFiche(w, err)
			return
		}
		repondre(w, 200, out)
	}
}

// elementDe : un élément rangé, avec son identifiant, prêt à répondre.
func elementDe(id int64, data []byte) pack.Element {
	var e pack.Element
	_ = json.Unmarshal(data, &e)
	e.ID = id
	return e
}

// utiliseePar : les PJ dont la feuille a cette voie, ou dont la fiche a ce profil ou ce peuple.
func (s *Serveur) utiliseePar(x pack.Element) ([]store.Utilisation, error) {
	champ := champPJ(s.store.Pack().Pack, x.Type)
	if champ == "" {
		return s.store.UtilisationsVoie(x.ID)
	}
	liste, err := s.store.Lister(store.Filtre{Type: "pj"})
	if err != nil {
		return nil, err
	}
	out := []store.Utilisation{}
	for _, r := range liste {
		e, err := s.store.Lire(r.ID)
		if err != nil {
			continue
		}
		if v, _ := e.Data[champFiche[champ]].(string); v != "" && pack.Cle(v) == pack.Cle(x.Nom) {
			out = append(out, store.Utilisation{ID: e.ID, Nom: e.Nom})
		}
	}
	return out, nil
}

func (s *Serveur) elementLire(w http.ResponseWriter, r *http.Request) {
	id, _ := idDe(r)
	d, err := s.store.LireDoc(store.CollParcours, id)
	if err != nil {
		erreur(w, 404, msgElementIntrouvable)
		return
	}
	x := elementDe(id, d.Data)
	par, err := s.utiliseePar(x)
	if err != nil {
		erreurStore(w, err)
		return
	}
	repondre(w, 200, map[string]any{"element": x, "utilisee_par": par})
}

// recevoirElement : le corps d'un élément, puis une place lourde pour vérifier le pack entier.
func (s *Serveur) recevoirElement(w http.ResponseWriter, r *http.Request) ([]byte, func(), bool) {
	corps, err := lireCorps(r, pack.TailleElem)
	if err != nil {
		erreurStore(w, err)
		return nil, nil, false
	}
	libere, ok := s.placeLourde(w)
	if !ok {
		return nil, nil, false
	}
	return corps, libere, true
}

func (s *Serveur) elementCreer(w http.ResponseWriter, r *http.Request) {
	corps, libere, ok := s.recevoirElement(w, r)
	if !ok {
		return
	}
	defer libere()
	id, data, err := s.store.CreerElement(corps, auteurDe(r))
	if err != nil {
		erreurStore(w, err)
		return
	}
	repondre(w, 201, map[string]any{"element": elementDe(id, data)})
}

// elementModifier : la réponse signale les feuilles dont un bonus de la voie (DEF, initiative,
// attaque) pourrait compter deux fois avec ce que le MJ y a saisi à la main (« divers »).
func (s *Serveur) elementModifier(w http.ResponseWriter, r *http.Request) {
	id, _ := idDe(r)
	corps, libere, ok := s.recevoirElement(w, r)
	if !ok {
		return
	}
	defer libere()
	data, err := s.store.ModifierElement(id, corps, auteurDe(r))
	if errors.Is(err, store.ErrIntrouvable) {
		erreur(w, 404, msgElementIntrouvable)
		return
	}
	if err != nil {
		erreurStore(w, err)
		return
	}
	out := map[string]any{"element": elementDe(id, data), "avertissements": []avertissementDivers{}}
	for _, v := range s.store.Pack().Voies {
		if v.ID == id {
			par, err := s.store.UtilisationsVoie(id)
			if err != nil {
				erreurStore(w, fmt.Errorf("utilisations de la voie : %w", err))
				return
			}
			out["avertissements"] = avertissementsDivers(v, par)
		}
	}
	repondre(w, 200, out)
}

type avertissementDivers struct {
	ID       int64  `json:"id"`
	Nom      string `json:"nom"`
	Capacite string `json:"capacite"`
	Champ    string `json:"champ"`
}

// avertissementsDivers : pour chaque PJ qui a atteint le rang d'une capacité à bonus de DEF,
// d'initiative ou d'attaque, et dont le « divers » de ce champ n'est pas nul.
func avertissementsDivers(v ancien.Voie, par []store.Utilisation) []avertissementDivers {
	out := []avertissementDivers{}
	for _, u := range par {
		vus := map[string]bool{}
		for r, c := range v.Rangs {
			if r >= u.Rang {
				break
			}
			for _, b := range c.Bonus {
				var champ string
				switch {
				case b.Cible == "def" && u.DefDivers != 0:
					champ = "DEF, divers"
				case b.Cible == "init" && u.InitDivers != 0:
					champ = "Init, divers"
				case b.Cible == "att" && (u.AttDivers["C"] != 0 || u.AttDivers["D"] != 0 || u.AttDivers["M"] != 0):
					champ = "Attaques, divers"
				case b.Cible == "att_c" && u.AttDivers["C"] != 0:
					champ = "Contact, divers"
				case b.Cible == "att_d" && u.AttDivers["D"] != 0:
					champ = "Distance, divers"
				case b.Cible == "att_m" && u.AttDivers["M"] != 0:
					champ = "Magique, divers"
				}
				if champ != "" && !vus[champ] {
					vus[champ] = true
					out = append(out, avertissementDivers{ID: u.ID, Nom: u.Nom, Capacite: c.Nom, Champ: champ})
				}
			}
		}
	}
	return out
}

// elementSupprimer : les feuilles gardent leur copie de la voie, devenue voie libre.
func (s *Serveur) elementSupprimer(w http.ResponseWriter, r *http.Request) {
	id, _ := idDe(r)
	if err := s.store.SupprimerElement(id, auteurDe(r)); err != nil {
		if errors.Is(err, store.ErrIntrouvable) {
			erreur(w, 404, msgElementIntrouvable)
			return
		}
		erreurStore(w, err)
		return
	}
	repondre(w, 200, map[string]bool{"ok": true})
}
