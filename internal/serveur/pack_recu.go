package serveur

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/Tchyze/cof_dm/internal/combat"
	"github.com/Tchyze/cof_dm/internal/des"
	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/pack"
	"github.com/Tchyze/cof_dm/internal/store"
)

// Un pack reçu, en un ou plusieurs fichiers : tout se vérifie avant d'écrire quoi que ce soit, et toutes
// les erreurs se rendent d'un coup.

// tailleFichiers : une requête {"fichiers": […]}. Le texte d'un fichier y est échappé, au pire deux fois
// plus long ; le total des fichiers, lui, se compte une fois lus.
const tailleFichiers = 2*pack.TailleMax + 1<<20

var errFichiers = errors.New(`requête illisible : {"fichiers": [{"nom": "…", "texte": "…"}]} attendu`)

// fichiersDuPack : un pack tel quel, ou {"fichiers": [{"nom", "texte"}]}.
func fichiersDuPack(corps []byte) ([]pack.Fichier, error) {
	d := json.NewDecoder(bytes.NewReader(corps))
	if t, err := d.Token(); err == nil && t == json.Delim('{') {
		if t, err := d.Token(); err == nil && t == "fichiers" {
			l, err := lireFichiers(d)
			if err != nil {
				return nil, err
			}
			if t, err := d.Token(); err != nil || t != json.Delim('}') {
				return nil, errFichiers
			}
			return l, nil
		}
	}
	return []pack.Fichier{{Data: corps}}, nil
}

// lireFichiers lit la liste un fichier à la fois : jamais plus que ce qu'un pack peut en avoir.
func lireFichiers(d *json.Decoder) (l []pack.Fichier, err error) {
	if t, err := d.Token(); err != nil || t != json.Delim('[') {
		return nil, errFichiers
	}
	for d.More() {
		if len(l) == pack.FichiersMax {
			return nil, fmt.Errorf("trop de fichiers (%d au plus)", pack.FichiersMax)
		}
		var x struct {
			Nom   string `json:"nom"`
			Texte string `json:"texte"`
		}
		if d.Decode(&x) != nil {
			return nil, errFichiers
		}
		l = append(l, pack.Fichier{Nom: x.Nom, Data: []byte(x.Texte)})
	}
	if _, err := d.Token(); err != nil {
		return nil, errFichiers
	}
	return l, nil
}

// examinerPack vérifie ensemble les fichiers d'un pack, créatures comprises.
func examinerPack(l []pack.Fichier) (*pack.Ensemble, []*fiches.Monstre) {
	e := pack.Examiner(l)
	var rg *combat.Regles
	if e.Pack != nil {
		if r, err := combat.NouvellesRegles(e.Pack); err == nil {
			rg = r
		}
	}
	creatures := make([]*fiches.Monstre, 0, e.Creatures())
	refs, noms := map[string]bool{}, map[string]bool{}
	for i := range e.Creatures() {
		data, noter := e.Creature(i, reflect.TypeFor[fiches.Monstre]())
		m, erreurs := fiches.ExaminerMonstre(data)
		for _, err := range erreurs {
			chemin, texte := situerFiche(err)
			noter(chemin, "", "%s", texte)
		}
		if m == nil {
			continue
		}
		if m.Ref != "" && refs[m.Ref] {
			noter("ref", "une référence différente pour chaque créature", "référence « %.40s » en double", m.Ref)
		} else if m.Ref == "" && m.Nom != "" && noms[Plier(m.Nom)] {
			noter("nom", "un autre nom, ou une « ref » différente pour chacune", "deux créatures du même nom, sans référence")
		}
		refs[m.Ref], noms[Plier(m.Nom)] = true, noms[Plier(m.Nom)] || m.Ref == ""
		if e.Lu != nil {
			verifierCreature(e, rg, m, noter)
		}
		creatures = append(creatures, m)
	}
	return e, creatures
}

var reCheminFiche = regexp.MustCompile(`^([a-z0-9_.]+) : `)

// situerFiche sépare le chemin et le texte d'une erreur de fiche (« attaques.0.type : … »).
func situerFiche(err error) (chemin, texte string) {
	var e fiches.ErrValidation
	texte = err.Error()
	if errors.As(err, &e) {
		texte = e.Msg
	}
	if m := reCheminFiche.FindStringSubmatch(texte); m != nil {
		chemin, texte = m[1], texte[len(m[0]):]
	}
	return chemin, strings.TrimSuffix(texte, ".")
}

// verifierCreature : tout ce qu'une créature désigne est dans le pack. Règles en faute (rg nil) : seulement ce
// que jugent leurs sections justes (les formules et les paliers cités attendent).
func verifierCreature(e *pack.Ensemble, rg *combat.Regles, m *fiches.Monstre, noter func(chemin, attendu, format string, args ...any)) {
	p := e.Lu
	une := func(l []string) string {
		if len(l) == 0 {
			return "ce pack n'en a aucun : retirez ce renvoi, ou déclarez-le dans les règles"
		}
		return "l'une de : " + strings.Join(l[:min(len(l), 40)], ", ")
	}
	valeurs := valeursDuPack(p)
	sures := e.Sure("derivees") && e.Sure("champs") && e.Sure("caracteristiques") && e.Sure("competences")
	for _, k := range slices.Sorted(maps.Keys(m.Valeurs)) {
		if sures && !slices.Contains(valeurs, k) {
			noter("valeurs."+k, une(valeurs), "le pack n'a pas de valeur « %.60s »", k)
		}
	}
	var types, modes, caracs, sauvegardes, pertes []string
	if c := p.Combat; c != nil {
		for _, x := range c.Sauvegardes {
			sauvegardes = append(sauvegardes, x.Cle)
		}
		for _, x := range c.Pertes {
			pertes = append(pertes, x.Cle)
		}
		for _, x := range c.TypesDegats {
			types = append(types, x.Cle)
		}
		for _, x := range c.ModesDegats {
			modes = append(modes, x.Cle)
		}
	}
	for _, x := range p.Caracteristiques {
		caracs = append(caracs, x.Cle)
	}
	for i, k := range m.Superieures {
		if e.Sure("caracteristiques") && !slices.Contains(caracs, k) {
			noter(fmt.Sprintf("superieures.%d", i), une(caracs), "le pack n'a pas de caractéristique « %.40s »", k)
		}
	}
	typeDegats := func(chemin, k string) {
		if k != "" && k != modele.SansType && e.Sure("combat.types_degats") && !slices.Contains(types, k) {
			noter(chemin, une(types), "le pack n'a pas de type de dégâts « %.40s »", k)
		}
	}
	degats := func(chemin, dm string) {
		var jeu *des.Jeu // les dés ordinaires
		if rg != nil {
			jeu = rg.Jeu()
		} else if len(p.Des) > 0 || !e.Sure("des") {
			return
		}
		if strings.TrimSpace(dm) == "" {
			return
		}
		if err := jeu.Verifier(dm, des.Degats); err != nil {
			noter(chemin, "une formule de dés comme 1d8+2", "%v", err)
		}
	}
	var attaques []string
	for _, a := range p.Attaques {
		attaques = append(attaques, a.Cle)
	}
	for i, a := range m.Attaques {
		ou := fmt.Sprintf("attaques.%d.", i)
		if !slices.Contains(attaques, a.Type) {
			if e.Sure("attaques") {
				noter(ou+"type", une(attaques), "le pack n'a pas de type d'attaque « %.40s »", a.Type)
			}
		} else if !e.Intacte("attaques") || !e.Intacte("jets") || !e.Intacte("tables") {
			// les tables et les paliers se vérifient avec des jets et des tables justes
		} else if k := p.TableInconnue(a.Type, a.Tables); k != "" {
			noter(ou+"tables", "", "le pack n'a pas de table ou de palier « %.40s » pour ce type d'attaque", k)
		}
		degats(ou+"dm", a.Dm)
		typeDegats(ou+"type_degats", a.TypeDegats)
		for j, x := range a.Parts {
			degats(fmt.Sprintf("%sparts.%d.dm", ou, j), x.Dm)
			typeDegats(fmt.Sprintf("%sparts.%d.type_degats", ou, j), x.TypeDegats)
		}
		for _, k := range slices.Sorted(maps.Keys(a.ValeursArme)) {
			if x, ok := p.ValeurDArme(k); !ok && !e.Sure("valeurs_arme") {
				continue
			} else if !ok {
				noter(ou+"valeurs_arme."+k, "", "le pack n'a pas de valeur d'arme « %.40s »", k)
			} else if n := a.ValeursArme[k]; x.Genre == "coche" && n != 0 && n != 1 {
				noter(ou+"valeurs_arme."+k, "1 ou 0", "« %s » est une case à cocher", x.Nom)
			}
		}
		if rg != nil {
			if err := rg.VerifierZone(a.Zone); err != nil {
				noter(ou+"zone", "", "%s", strings.TrimSuffix(err.Error(), "."))
			}
		} else if z := a.Zone; z != nil {
			if z.Sauvegarde != "" && e.Sure("combat.sauvegardes") && !slices.Contains(sauvegardes, z.Sauvegarde) {
				noter(ou+"zone.sauvegarde", une(sauvegardes), "le pack n'a pas la sauvegarde « %.40s »", z.Sauvegarde)
			}
			if z.SiReussie != "" && z.SiReussie != modele.SansType && e.Sure("combat.modes_degats") && !slices.Contains(modes, z.SiReussie) {
				noter(ou+"zone.si_reussie", une(modes), "le pack n'a pas le mode de dégâts « %.40s »", z.SiReussie)
			}
		}
	}
	for i, r := range m.Resistances {
		ou := fmt.Sprintf("resistances.%d", i)
		typeDegats(ou+".type", r.Type)
		if e.Sure("combat.modes_degats") && !slices.Contains(modes, r.Mode) {
			noter(ou+".mode", une(modes), "le pack n'a pas de mode de dégâts « %.40s »", r.Mode)
		}
	}
	vie, suivies := "", []string{}
	if rg != nil {
		vie, suivies = rg.Vie(), rg.Ressources()
	} else {
		for _, x := range p.Ressources {
			if x.Role == pack.RoleVie {
				vie = x.Cle
			} else {
				suivies = append(suivies, x.Cle)
			}
		}
	}
	for _, k := range slices.Sorted(maps.Keys(m.Ressources)) {
		if rg == nil && !e.Sure("ressources") {
			break
		}
		if k == vie {
			noter("ressources."+k, "", "la vie d'une créature s'écrit dans « pv »")
		} else if !slices.Contains(suivies, k) {
			noter("ressources."+k, une(suivies), "le combat ne suit pas de ressource « %.40s » (« combat.ressources »)", k)
		}
	}
	for _, k := range slices.Sorted(maps.Keys(m.Pertes)) {
		if rg == nil { // le reste d'une perte se vérifie avec des règles justes
			if e.Sure("combat.pertes") && !slices.Contains(pertes, k) {
				noter("pertes."+k, une(pertes), "le pack n'a pas la perte « %.40s »", k)
			}
			continue
		}
		if err := rg.VerifierMontants(k, m.Pertes[k]); err != nil {
			noter("pertes."+k, "", "%s", strings.TrimSuffix(err.Error(), "."))
		}
	}
}

// valeursDuPack : les noms qu'une créature peut donner dans « valeurs ».
func valeursDuPack(p *pack.Pack) (l []string) {
	for _, x := range p.Derivees {
		l = append(l, "v."+x.Cle)
	}
	for _, x := range p.Champs {
		if x.Genre == "nombre" || x.Genre == "coche" { // une créature ne porte que des nombres
			l = append(l, "champ."+x.Cle)
		}
	}
	for _, x := range p.Caracteristiques {
		if l = append(l, "carac."+x.Cle); x.Mod != "" {
			l = append(l, "mod."+x.Cle)
		}
	}
	for _, x := range p.Competences {
		l = append(l, "comp."+x.Cle)
	}
	return l
}

// refusPack répond 422 avec toutes les erreurs ; avant : ce qui précède la phrase qui les résume.
func refusPack(w http.ResponseWriter, l []*pack.Erreur, avant string) {
	detail := pack.ResumeErreurs(l)
	if avant == "" && l[0].Fichier == "" {
		detail = majuscule(detail)
	}
	repondre(w, 422, map[string]any{"detail": avant + strings.TrimSuffix(detail, ".") + ".", "erreurs": l})
}

// lirePackRecu lit le corps d'un import et le vérifie ; faux : la réponse est déjà partie.
func lirePackRecu(w http.ResponseWriter, corps []byte, avant string) (*pack.Pack, []*fiches.Monstre, bool) {
	l, err := fichiersDuPack(corps)
	if err != nil {
		erreur(w, 422, avant+majuscule(err.Error())+".")
		return nil, nil, false
	}
	e, creatures := examinerPack(l)
	if len(e.Erreurs()) > 0 {
		refusPack(w, e.Erreurs(), avant)
		return nil, nil, false
	}
	if err := store.VerifierPack(e.Pack); err != nil {
		erreur(w, 422, avant+err.Error())
		return nil, nil, false
	}
	return e.Pack, creatures, true
}
