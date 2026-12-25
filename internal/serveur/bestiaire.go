package serveur

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/pack"
	"github.com/Tchyze/cof_dm/internal/store"
)

// Bestiaire (repris de tracker_COF) et bibliothèque d'un univers. Les monstres, officiels et maison,
// vivent dans le fichier d'univers, avec le pack système (pack.go). Le contenu officiel n'est pas
// embarqué : il s'importe depuis les fichiers du MJ.

const (
	collMonstres  = "monstres"
	tailleImport  = 32 << 20
	formatBiblio  = "cof-dm-bibliotheque"
	versionBiblio = 3
)

func (s *Serveur) routesBestiaire() {
	m := s.mux
	m.HandleFunc("GET /api/bestiaire", s.bestiaireLister)
	m.HandleFunc("POST /api/bestiaire", s.bestiaireCreer)
	m.HandleFunc("GET /api/bestiaire/tables", s.bestiaireTables)
	m.HandleFunc("POST /api/bestiaire/calculer", s.bestiaireCalculer)
	m.HandleFunc("POST /api/bestiaire/import", s.bestiaireImporter)
	m.HandleFunc("GET /api/bestiaire/{id}", s.bestiaireLire)
	m.HandleFunc("PUT /api/bestiaire/{id}", s.bestiaireModifier)
	m.HandleFunc("DELETE /api/bestiaire/{id}", s.bestiaireSupprimer)
	m.HandleFunc("POST /api/bestiaire/{id}/dupliquer", s.bestiaireDupliquer)
	s.routesPack()
	m.HandleFunc("GET /api/bibliotheque", s.bibliothequeExporter)
	m.HandleFunc("POST /api/bibliotheque", s.bibliothequeImporter)
}

func erreurFiche(w http.ResponseWriter, err error) {
	var ev fiches.ErrValidation
	if errors.As(err, &ev) {
		erreur(w, 422, ev.Error())
		return
	}
	erreurStore(w, err)
}

// docMonstre : un monstre tel que l'API le montre, avec son identifiant et sa date de modification.
func docMonstre(d store.Document) map[string]any {
	var m map[string]any
	if err := json.Unmarshal(d.Data, &m); err != nil || m == nil {
		m = map[string]any{}
	}
	m["id"], m["modifie"] = d.ID, d.Modifie
	return m
}

// vueMonstre : docMonstre, avec « inconnues » : les types de dégâts, les résistances et ce que désignent les
// zones que le pack n'a pas, gardés et sans effet.
func (s *Serveur) vueMonstre(d store.Document) map[string]any {
	m := docMonstre(d)
	var x fiches.Monstre
	if json.Unmarshal(d.Data, &x) == nil {
		l := append(degatsInconnus(s.store.Pack().Pack, &x), s.zonesInconnues(&x)...)
		if l = append(l, s.jaugesInconnues(&x)...); len(l) > 0 {
			m["inconnues"] = l
		}
	}
	return m
}

func lireCorps(r *http.Request, max int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r.Body, max+1))
	if err == nil && int64(len(b)) > max {
		err = store.ErrValidation{Msg: "Fichier trop lourd."}
	}
	return b, err
}

func (s *Serveur) bestiaireLister(w http.ResponseWriter, r *http.Request) {
	l, err := s.store.ListerDocs(collMonstres)
	if err != nil {
		erreurStore(w, err)
		return
	}
	out := make([]map[string]any, 0, len(l))
	for _, d := range l {
		out = append(out, s.vueMonstre(d))
	}
	repondre(w, 200, out)
}

func (s *Serveur) bestiaireLire(w http.ResponseWriter, r *http.Request) {
	id, err := idDe(r)
	if err == nil {
		var d store.Document
		if d, err = s.store.LireDoc(collMonstres, id); err == nil {
			repondre(w, 200, s.vueMonstre(d))
			return
		}
	}
	erreur(w, 404, "Monstre introuvable.")
}

func (s *Serveur) bestiaireCreer(w http.ResponseWriter, r *http.Request) {
	corps, err := lireCorps(r, tailleMaxJSON)
	if err != nil {
		erreurStore(w, err)
		return
	}
	m, err := fiches.NormaliserMonstre(corps)
	if err != nil {
		erreurFiche(w, err)
		return
	}
	if err := s.verifierDegats(m, nil); err != nil {
		erreurStore(w, err)
		return
	}
	if err := s.verifierPertes(m, nil); err != nil {
		erreurStore(w, err)
		return
	}
	if err := s.verifierJauges(m, nil); err != nil {
		erreurStore(w, err)
		return
	}
	if err := s.verifierZones(m, nil); err != nil {
		erreurStore(w, err)
		return
	}
	data, _ := json.Marshal(m)
	d, err := s.store.CreerDoc(collMonstres, data, m.Nom, auteurDe(r))
	if err != nil {
		erreurStore(w, err)
		return
	}
	repondre(w, 201, s.vueMonstre(d))
}

// verifierPertes : ce qu'une créature fait perdre désigne une perte du pack et des paliers de son jet. Ce
// que la fiche avait déjà passe tel quel : le pack a pu changer depuis.
func (s *Serveur) verifierPertes(m, ancien *fiches.Monstre) error {
	rg := s.reglesCombat()
	for _, k := range slices.Sorted(maps.Keys(m.Pertes)) {
		if ancien != nil && maps.Equal(ancien.Pertes[k], m.Pertes[k]) {
			continue
		}
		if err := rg.VerifierMontants(k, m.Pertes[k]); err != nil {
			return store.ErrValidation{Msg: "Pertes. " + err.Error()}
		}
	}
	return nil
}

// jaugesInconnues : les jauges d'une créature que le combat ne suit pas avec ce pack.
func (s *Serveur) jaugesInconnues(m *fiches.Monstre) (out []string) {
	suivies := s.reglesCombat().Ressources()
	for _, k := range slices.Sorted(maps.Keys(m.Ressources)) {
		if !slices.Contains(suivies, k) {
			out = append(out, "ressource."+k)
		}
	}
	return out
}

// verifierJauges : les jauges saisies sont des ressources que suit le combat, sans la vie (« pv »). Ce que la
// fiche avait déjà passe tel quel : le pack a pu changer depuis.
func (s *Serveur) verifierJauges(m, ancien *fiches.Monstre) error {
	for _, x := range s.jaugesInconnues(m) {
		k := strings.TrimPrefix(x, "ressource.")
		if ancien != nil && ancien.Ressources[k] == m.Ressources[k] {
			continue
		}
		if k == s.reglesCombat().Vie() {
			return store.ErrValidation{Msg: "Jauges. La vie d'une créature se saisit dans « pv »."}
		}
		return store.ErrValidation{Msg: fmt.Sprintf("Jauges. Le combat ne suit pas de ressource « %s » avec ce pack système.", k)}
	}
	return nil
}

// verifierZones : la zone d'une attaque ne désigne que ce que le pack a. Une zone que la fiche avait déjà
// passe telle quelle : le pack a pu changer depuis.
func (s *Serveur) verifierZones(m, ancien *fiches.Monstre) error {
	rg := s.reglesCombat()
	for _, a := range m.Attaques {
		if a.Zone == nil || ancien != nil && slices.ContainsFunc(ancien.Attaques, func(x fiches.Attaque) bool { return memeSauvegarde(x.Zone, a.Zone) }) {
			continue
		}
		if err := rg.VerifierZone(a.Zone); err != nil {
			return store.ErrValidation{Msg: "Zone. " + err.Error()}
		}
	}
	return nil
}

// memeSauvegarde : ce que deux zones disent au pack est pareil.
func memeSauvegarde(a, b *modele.Zone) bool {
	return a != nil && a.Sauvegarde == b.Sauvegarde && a.Difficulte == b.Difficulte && a.SiReussie == b.SiReussie && maps.Equal(a.SiPalier, b.SiPalier)
}

// zonesInconnues : ce que les zones d'un monstre désignent et que le pack n'a pas, sans doublon.
func (s *Serveur) zonesInconnues(m *fiches.Monstre) []string {
	rg := s.reglesCombat()
	var out []string
	for _, a := range m.Attaques {
		for _, k := range rg.ZoneInconnues(a.Zone) {
			if !slices.Contains(out, k) {
				out = append(out, k)
			}
		}
	}
	return out
}

// Plier : comparaison sans accents ni casse.
func Plier(s string) string { return store.Plier(s) }

// monstre lit un monstre du bestiaire.
func (s *Serveur) monstre(id int64) (*fiches.Monstre, error) {
	d, err := s.store.LireDoc(collMonstres, id)
	if err != nil {
		return nil, err
	}
	var m fiches.Monstre
	if err := json.Unmarshal(d.Data, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

func (s *Serveur) bestiaireModifier(w http.ResponseWriter, r *http.Request) {
	id, err := idDe(r)
	if err != nil {
		erreur(w, 404, "Monstre introuvable.")
		return
	}
	corps, err := lireCorps(r, tailleMaxJSON)
	if err != nil {
		erreurStore(w, err)
		return
	}
	m, err := fiches.NormaliserMonstre(corps)
	if err != nil {
		erreurFiche(w, err)
		return
	}
	ancien, err := s.monstre(id)
	if err != nil {
		erreur(w, 404, "Monstre introuvable.")
		return
	}
	if ancien.Verrouillee() {
		// seule la case « disparaît en tombant » change sur une fiche officielle
		x := *ancien
		x.Sbire = m.Sbire
		a, _ := json.Marshal(x)
		b, _ := json.Marshal(m)
		if string(a) != string(b) {
			erreur(w, 409, "Fiche officielle verrouillée : dupliquez-la pour créer une version maison modifiable.")
			return
		}
		m = &x
	}
	if err := s.verifierDegats(m, ancien); err != nil {
		erreurStore(w, err)
		return
	}
	if err := s.verifierPertes(m, ancien); err != nil {
		erreurStore(w, err)
		return
	}
	if err := s.verifierJauges(m, ancien); err != nil {
		erreurStore(w, err)
		return
	}
	if err := s.verifierZones(m, ancien); err != nil {
		erreurStore(w, err)
		return
	}
	data, _ := json.Marshal(m)
	d, err := s.store.MajDoc(collMonstres, id, data, m.Nom, auteurDe(r))
	if err != nil {
		erreurStore(w, err)
		return
	}
	repondre(w, 200, s.vueMonstre(d))
}

func (s *Serveur) bestiaireSupprimer(w http.ResponseWriter, r *http.Request) {
	id, err := idDe(r)
	if err != nil {
		erreur(w, 404, "Monstre introuvable.")
		return
	}
	m, err := s.monstre(id)
	if err != nil {
		erreur(w, 404, "Monstre introuvable.")
		return
	}
	if l := s.usagesMonstre(id); len(l) > 0 {
		if len(l) > 5 {
			l = append(l[:5], "…")
		}
		erreur(w, 409, "Ce monstre sert à des fiches ("+strings.Join(l, ", ")+") : retirez-le d'abord de ces fiches.")
		return
	}
	if err := s.store.SupprimerDoc(collMonstres, id, m.Nom, auteurDe(r)); err != nil {
		erreurStore(w, err)
		return
	}
	repondre(w, 200, map[string]any{"supprime": true})
}

// bestiaireDupliquer fait d'un monstre (officiel ou non) une copie maison modifiable.
func (s *Serveur) bestiaireDupliquer(w http.ResponseWriter, r *http.Request) {
	id, _ := idDe(r)
	m, err := s.monstre(id)
	if err != nil {
		erreur(w, 404, "Monstre introuvable.")
		return
	}
	origine := m.Nom
	if m.Livre != "" {
		origine = fmt.Sprintf("%s (%s p. %d)", m.Nom, m.Livre, m.Page)
	}
	m.Nom += " (maison)"
	m.Source, m.Ref, m.Livre, m.Page = "maison", "", "", 0
	if m.Notes != "" {
		m.Notes += "\n"
	}
	m.Notes += "Copie de " + origine + "."
	data, _ := json.Marshal(m)
	d, err := s.store.CreerDoc(collMonstres, data, m.Nom, auteurDe(r))
	if err != nil {
		erreurStore(w, err)
		return
	}
	repondre(w, 201, s.vueMonstre(d))
}

type rejetImport struct {
	Ligne int    `json:"ligne"`
	Nom   string `json:"nom"`
	Motif string `json:"motif"`
}

type bilanMonstres struct {
	Crees    int           `json:"crees"`
	MisAJour int           `json:"mis_a_jour"`
	Rejets   []rejetImport `json:"rejets"`
}

// importerMonstres ajoute des monstres ; ceux dont la référence (« ref ») existe déjà sont mis à
// jour, les monstres maison de l'univers ne sont jamais modifiés.
func (s *Serveur) importerMonstres(liste []json.RawMessage) (bilanMonstres, error) {
	res := bilanMonstres{Rejets: []rejetImport{}}
	existants, err := s.store.ListerDocs(collMonstres)
	if err != nil {
		return res, err
	}
	parRef := map[string]int64{}
	sbires := map[string]bool{} // la case du MJ survit à la mise à jour de la fiche officielle
	for _, d := range existants {
		var m fiches.Monstre
		if json.Unmarshal(d.Data, &m) == nil && m.Ref != "" {
			parRef[m.Ref] = d.ID
			sbires[m.Ref] = m.Sbire
		}
	}
	for i, raw := range liste {
		var lu struct {
			Nom     string          `json:"nom"`
			Valeurs json.RawMessage `json:"valeurs"`
		}
		_ = json.Unmarshal(raw, &lu)
		m, err := fiches.NormaliserMonstre(raw)
		if err == nil && lu.Valeurs == nil { // une fiche d'avant le pack système perdrait ses chiffres en silence
			err = errors.New("ce monstre n'a pas de « valeurs » : convertissez d'abord le fichier (outils/convertir_pack.py --bestiaire)")
		}
		if err != nil {
			res.Rejets = append(res.Rejets, rejetImport{i + 1, lu.Nom, err.Error()})
			continue
		}
		if sbires[m.Ref] {
			m.Sbire = true
		}
		data, _ := json.Marshal(m)
		if id, ok := parRef[m.Ref]; ok && m.Ref != "" {
			if _, err := s.store.MajDoc(collMonstres, id, data, m.Nom, ""); err == nil {
				res.MisAJour++
			}
			continue
		}
		d, err := s.store.CreerDoc(collMonstres, data, m.Nom, "")
		if err != nil {
			res.Rejets = append(res.Rejets, rejetImport{i + 1, m.Nom, err.Error()})
			continue
		}
		if m.Ref != "" {
			parRef[m.Ref] = d.ID
		}
		res.Crees++
	}
	return res, nil
}

// bestiaireImporter : un tableau de monstres, ou un objet {"monstres": [...]}.
func (s *Serveur) bestiaireImporter(w http.ResponseWriter, r *http.Request) {
	corps, err := lireCorps(r, tailleImport)
	if err != nil {
		erreurStore(w, err)
		return
	}
	var liste []json.RawMessage
	if json.Unmarshal(corps, &liste) != nil {
		var obj struct {
			Monstres []json.RawMessage `json:"monstres"`
		}
		if json.Unmarshal(corps, &obj) != nil || obj.Monstres == nil {
			erreur(w, 422, "Format non reconnu : attendu un tableau de monstres ou un objet {\"monstres\": [...]}.")
			return
		}
		liste = obj.Monstres
	}
	res, err := s.importerMonstres(liste)
	if err != nil {
		erreurStore(w, err)
		return
	}
	s.store.Noter("bestiaire", fmt.Sprintf("import : %d ajoutés, %d mis à jour, %d rejetés", res.Crees, res.MisAJour, len(res.Rejets)), auteurDe(r))
	repondre(w, 200, res)
}

// ---------------------------------------------------------------- créateur de monstre

// sansCreateur : le pack de l'univers n'a pas de quoi concevoir une créature.
const sansCreateur = "Le créateur de monstre a besoin d'un pack système qui le décrit : importez-en un dans Paramètres → Bestiaire et règles."

// bestiaireTables : les tables du créateur de monstre, telles que le pack les donne.
func (s *Serveur) bestiaireTables(w http.ResponseWriter, r *http.Request) {
	p := s.store.Pack().Pack
	if p == nil || p.Creatures == nil {
		erreur(w, 404, sansCreateur)
		return
	}
	repondre(w, 200, map[string]any{"creatures": p.Creatures, "listes": listes(p)})
}

// bestiaireCalculer conçoit une créature selon le pack de l'univers : un calcul, rien n'est
// enregistré.
func (s *Serveur) bestiaireCalculer(w http.ResponseWriter, r *http.Request) {
	var d pack.DemandeCreature
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&d); err != nil {
		erreur(w, 422, "Demande illisible.")
		return
	}
	p := s.store.Pack().Pack
	if p == nil || p.Creatures == nil {
		erreur(w, 404, sansCreateur)
		return
	}
	c, err := p.CalculerCreature(d)
	if err != nil {
		erreur(w, 422, majuscule(err.Error())+".")
		return
	}
	repondre(w, 200, c)
}

// ---------------------------------------------------------------- bibliothèque d'un univers

// Bibliotheque : le bestiaire et le pack système d'un univers en un fichier, pour les reprendre
// dans un autre.
type Bibliotheque struct {
	Format   string            `json:"format"`
	Version  int               `json:"version"`
	Monstres []json.RawMessage `json:"monstres"`
	Pack     json.RawMessage   `json:"pack,omitempty"` // avec ses éléments de parcours
}

// bibliotheque rassemble le bestiaire et le pack de l'univers.
func (s *Serveur) bibliotheque() (Bibliotheque, error) { return bibliothequeDe(s.store) }

func bibliothequeDe(st *store.Store) (Bibliotheque, error) {
	b := Bibliotheque{Format: formatBiblio, Version: versionBiblio, Monstres: []json.RawMessage{}}
	data, err := fichierPack(st.Pack())
	if err != nil {
		return b, store.ErrValidation{Msg: "Pack système illisible : " + err.Error()}
	}
	b.Pack = data
	l, err := st.ListerDocs(collMonstres)
	for _, d := range l {
		b.Monstres = append(b.Monstres, d.Data)
	}
	return b, err
}

// recevoirBibliotheque ajoute une bibliothèque à l'univers : son pack d'abord (refusé pour un autre
// système sans confirmer), puis ses monstres. Les monstres officiels déjà présents (même « ref »)
// sont mis à jour ; un monstre maison du même nom n'est pas ajouté une seconde fois.
func (s *Serveur) recevoirBibliotheque(b Bibliotheque, confirmer bool, auteur string) (map[string]any, error) {
	out := map[string]any{}
	if len(b.Pack) > 0 {
		n, err := pack.Lire(b.Pack)
		if err != nil {
			return nil, store.ErrValidation{Msg: "Pack système refusé : " + err.Error()}
		}
		bilan, err := s.store.ImporterPack(n, confirmer, auteur)
		if err != nil {
			return nil, err
		}
		s.salles.packChange()
		out["pack"], out["total"] = bilan, totalElements(s.store.Pack().Pack)
	}
	existants, err := s.store.ListerDocs(collMonstres)
	if err != nil {
		return nil, err
	}
	maison := map[string]bool{}
	for _, d := range existants {
		var m fiches.Monstre
		if json.Unmarshal(d.Data, &m) == nil && m.Ref == "" {
			maison[Plier(m.Nom)] = true
		}
	}
	var liste []json.RawMessage
	deja := 0
	for _, raw := range b.Monstres {
		var m fiches.Monstre
		if json.Unmarshal(raw, &m) == nil && m.Ref == "" && maison[Plier(m.Nom)] {
			deja++
			continue
		}
		liste = append(liste, raw)
	}
	res, err := s.importerMonstres(liste)
	if err != nil {
		return nil, err
	}
	out["monstres"], out["deja_presents"] = res, deja
	s.store.Noter("bibliothèque", fmt.Sprintf("bestiaire et règles repris : %d monstres ajoutés, %d mis à jour", res.Crees, res.MisAJour), auteur)
	return out, nil
}

func (s *Serveur) bibliothequeExporter(w http.ResponseWriter, r *http.Request) {
	b, err := s.bibliotheque()
	if err != nil {
		erreurStore(w, err)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="bibliotheque-cof-dm.json"`)
	repondre(w, 200, b)
}

func (s *Serveur) bibliothequeImporter(w http.ResponseWriter, r *http.Request) {
	corps, err := lireCorps(r, tailleImport)
	if err != nil {
		erreurStore(w, err)
		return
	}
	libere, ok := s.placeLourde(w)
	if !ok {
		return
	}
	defer libere()
	var b Bibliotheque
	if json.Unmarshal(corps, &b) != nil || b.Format != formatBiblio || b.Version != versionBiblio {
		erreur(w, 422, "Ce fichier n'est pas une bibliothèque COF DM (bestiaire et pack d'un univers) de cette version.")
		return
	}
	out, err := s.recevoirBibliotheque(b, confirme(r), auteurDe(r))
	if err != nil {
		erreurPack(w, err)
		return
	}
	repondre(w, 200, out)
}
