package serveur

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/pack"
	"github.com/Tchyze/cof_dm/internal/store"
)

// L'import des fichiers d'un jeu (règles, bestiaire, extras) : un seul chemin pour tout ce qu'un MJ peut
// choisir, bibliothèque d'un univers et anciens fichiers de monstres compris.

const msgElementsRefuses = " Importez ensemble les règles et les fichiers à jour de ces éléments, ou corrigez-les, ou retirez-les."

// jeuRecu : ce que portent les fichiers reçus, vérifié.
type jeuRecu struct {
	pack              *pack.Pack // nil : des monstres seuls
	creatures         []*fiches.Monstre
	sansRegles, suite bool
	entier            bool // un bestiaire, et non quelques monstres
	sortes            []pack.Sorte
	rejets            []rejetImport // d'une bibliothèque ou d'un ancien fichier de monstres : le reste entre
	avertissements    []string
	remplacer         map[string]bool
}

// importer : ce que le store en range.
func (j *jeuRecu) importer() store.Import {
	im := store.Import{Pack: j.pack, Creatures: j.creatures, SansRegles: j.sansRegles, Suite: j.suite, Entier: j.entier}
	if len(j.remplacer) > 0 {
		im.Remplacer = func(coll string, id int64) bool { return j.remplacer[coll+":"+strconv.FormatInt(id, 10)] }
	}
	return im
}

// lireJeuRecu lit le corps d'un import et le vérifie ; faux : la réponse est déjà partie. avant : ce qui précède
// un refus.
func lireJeuRecu(w http.ResponseWriter, corps []byte, installe *pack.Pack, avant string) (*jeuRecu, bool) {
	l, remplacer, err := fichiersDuPack(corps)
	if err != nil {
		erreur(w, 422, avant+majuscule(err.Error())+".")
		return nil, false
	}
	j, err := jeuSansFormat(l)
	if err != nil {
		erreur(w, 422, avant+majuscule(err.Error()))
		return nil, false
	}
	if j == nil {
		e, creatures := examinerPack(l, installe)
		if len(e.Erreurs()) > 0 {
			refusPack(w, e.Erreurs(), avant)
			return nil, false
		}
		if err := store.VerifierPack(e.Pack); err != nil {
			erreur(w, 422, avant+err.Error())
			return nil, false
		}
		j = &jeuRecu{pack: e.Pack, creatures: creatures, sansRegles: e.SansRegles, suite: e.Suite, sortes: e.Sortes,
			entier: slices.ContainsFunc(e.Sortes, func(x pack.Sorte) bool { return x.Sorte == pack.PartieBestiaire })}
		j.homonymes()
	}
	j.remplacer = map[string]bool{}
	for _, k := range remplacer {
		j.remplacer[k] = true
	}
	return j, true
}

// homonymes : des créatures de même nom sans référence se suivent dans l'ordre du fichier, ce que le MJ doit
// savoir.
func (j *jeuRecu) homonymes() {
	n, noms := map[string]int{}, []string{}
	for _, m := range j.creatures {
		if n[m.Ident()]++; m.Ref == "" && n[m.Ident()] == 2 {
			noms = append(noms, m.Nom)
		}
	}
	if len(noms) > 0 {
		j.avertissements = append(j.avertissements, fmt.Sprintf("Plusieurs monstres portent le même nom, sans « ref » pour les distinguer : %s. Un réimport les reconnaîtra par leur ordre.", strings.Join(noms[:min(len(noms), 10)], ", ")))
	}
}

// jeuSansFormat reconnaît ce qui n'est pas un pack : la bibliothèque d'un univers, un ancien fichier de
// monstres. Nil : c'est un pack, ou rien de connu.
func jeuSansFormat(l []pack.Fichier) (*jeuRecu, error) {
	for _, f := range l {
		data := []byte(strings.TrimPrefix(string(f.Data), "\ufeff"))
		var x struct {
			Format   string          `json:"format"`
			Monstres json.RawMessage `json:"monstres"`
		}
		var liste []json.RawMessage
		if json.Unmarshal(data, &x) != nil && json.Unmarshal(data, &liste) != nil {
			continue
		}
		biblio := x.Format == formatBiblio
		// un bestiaire de jeu sans son « format » : le lire comme une ancienne liste en perdrait le reste en silence
		var cles map[string]json.RawMessage
		_ = json.Unmarshal(data, &cles)
		if !biblio && slices.ContainsFunc([]string{"partie", "cle", "extra", "exemples", "a_la_main", "attendus", "equipement", "parcours"}, func(c string) bool { return cles[c] != nil }) {
			continue
		}
		if !biblio && liste == nil && (x.Format != "" || x.Monstres == nil) {
			continue
		}
		if len(l) > 1 {
			return nil, errors.New("une bibliothèque ou une liste de monstres s'importe seule, sans autre fichier.")
		}
		if biblio {
			b, err := lireBibliotheque(data)
			if err != nil {
				return nil, err
			}
			return jeuDeBibliotheque(b)
		}
		if liste == nil && json.Unmarshal(x.Monstres, &liste) != nil {
			return nil, errors.New("« monstres » doit être une liste.")
		}
		j := &jeuRecu{sansRegles: true}
		j.lireMonstres(liste)
		return j, nil
	}
	return nil, nil
}

// lireMonstres garde ceux qui se lisent ; les autres sont dits.
func (j *jeuRecu) lireMonstres(liste []json.RawMessage) {
	for i, raw := range liste {
		m, err := lireMonstre(raw)
		if err != nil {
			var x struct {
				Nom string `json:"nom"`
			}
			_ = json.Unmarshal(raw, &x)
			j.rejets = append(j.rejets, rejetImport{i + 1, x.Nom, err.Error()})
			continue
		}
		m.Recu = ""
		j.creatures = append(j.creatures, m)
	}
	j.sortes = append(j.sortes, pack.Sorte{Sorte: pack.PartieBestiaire, Fichiers: 1, Monstres: len(liste)})
}

// lireMonstre : une fiche sans « valeurs », d'avant le pack système, perdrait ses chiffres en silence.
func lireMonstre(raw []byte) (*fiches.Monstre, error) {
	var lu struct {
		Valeurs json.RawMessage `json:"valeurs"`
	}
	_ = json.Unmarshal(raw, &lu)
	m, err := fiches.NormaliserMonstre(raw)
	if err == nil && lu.Valeurs == nil {
		err = errors.New("ce monstre n'a pas de « valeurs » : convertissez d'abord le fichier (outils/convertir_pack.py --bestiaire)")
	}
	return m, err
}

func lireBibliotheque(corps []byte) (Bibliotheque, error) {
	var b Bibliotheque
	if json.Unmarshal(corps, &b) != nil || b.Format != formatBiblio || b.Version != versionBiblio {
		return b, store.ErrValidation{Msg: "Ce fichier n'est pas une bibliothèque COF DM (bestiaire et pack d'un univers) de cette version."}
	}
	return b, nil
}

func jeuDeBibliotheque(b Bibliotheque) (*jeuRecu, error) {
	j := &jeuRecu{sansRegles: true}
	if len(b.Pack) > 0 && string(b.Pack) != "null" {
		n, err := pack.Lire(b.Pack)
		if err != nil {
			return nil, store.ErrValidation{Msg: "Pack système refusé : " + err.Error()}
		}
		for i := range n.Elements() {
			n.Parcours.Elements[i].ID, n.Parcours.Elements[i].Recu = 0, ""
		}
		j.pack, j.sansRegles = n, false
		j.sortes = append(j.sortes, pack.Sorte{Sorte: pack.PartieRegles, Fichiers: 1, Elements: len(n.ElementsDe(""))})
		for _, x := range n.Extras {
			j.sortes = append(j.sortes, pack.Sorte{Sorte: pack.PartieExtra, Extra: x.Cle, Nom: x.Nom, Fichiers: 1, Elements: len(n.ElementsDe(x.Cle))})
		}
	}
	j.lireMonstres(b.Monstres)
	return j, nil
}

// recevoirBibliotheque ajoute la bibliothèque d'un univers à celui-ci, comme un import de ses fichiers.
func (s *Serveur) recevoirBibliotheque(ctx context.Context, b Bibliotheque, confirmer bool, auteur string) (map[string]any, error) {
	j, err := jeuDeBibliotheque(b)
	if err != nil {
		return nil, err
	}
	im := j.importer()
	im.Confirmer, im.Auteur = confirmer, auteur
	return s.importerJeu(ctx, j, im)
}

// importerJeu range ce qui est reçu et dit ce qui a changé (ou ce qui changerait, à l'essai).
func (s *Serveur) importerJeu(ctx context.Context, j *jeuRecu, im store.Import) (map[string]any, error) {
	im.Controler = casseParRegles
	b, err := s.store.Importer(im)
	if err != nil {
		return nil, err
	}
	if !im.Essai && im.Pack != nil {
		s.salles.packChange()
	}
	manque := manquesPack(b.Pack)
	if manque == nil {
		manque = []manqueDuPack{}
	}
	sortes := j.sortes
	if sortes == nil {
		sortes = []pack.Sorte{}
	}
	avertis := j.avertissements
	if avertis == nil {
		avertis = []string{}
	}
	out := map[string]any{"essai": im.Essai, "sortes": sortes, "total": totalElements(b.Pack.Pack), "manque": manque,
		"casse": b.Casse, "a_confirmer": b.AConfirmer, "avertissements": avertis}
	if j.pack != nil {
		out["bilan"], out["cle"], out["titre"] = b.Elements, j.pack.Cle, j.pack.Titre
	}
	if len(j.creatures)+len(j.rejets) > 0 || j.entier {
		rejets := j.rejets
		if rejets == nil {
			rejets = []rejetImport{}
		}
		out["monstres"], out["rejets"] = b.Monstres, rejets
	}
	if b.Pack.Pack != nil && len(sortes) > 0 {
		out["controle"] = controleRecu(ctx, b, sortes)
	}
	return out, nil
}

// packImporter : ?etiquette=officielle|maison donne cette étiquette à tous les éléments du fichier ;
// sans elle, chacun garde la sienne. ?confirmer=1 accepte de changer de système, ou des règles qui n'ont plus ce
// dont l'univers se sert. ?essai=1 dit ce qui changerait, sans rien écrire. ?modifies=remplacer remplace aussi
// ce que le MJ a modifié (« remplacer », dans le corps, choisit un par un). Un fichier, ou plusieurs
// (fichiersDuPack) : tout entre, ou rien.
func (s *Serveur) packImporter(w http.ResponseWriter, r *http.Request) {
	corps, err := lireCorps(r, tailleFichiers)
	if err != nil {
		erreurStore(w, err)
		return
	}
	libere, ok := s.placeLourde(w)
	if !ok {
		return
	}
	defer libere()
	j, ok := lireJeuRecu(w, corps, s.store.Pack().Pack, "")
	if !ok {
		return
	}
	q := r.URL.Query()
	if e := q.Get("etiquette"); e != "" && j.pack != nil {
		if err := j.pack.Etiqueter(e); err != nil {
			erreur(w, 422, majuscule(err.Error())+".")
			return
		}
	}
	im := j.importer()
	im.Confirmer, im.Auteur = confirme(r), auteurDe(r)
	im.Essai, _ = strconv.ParseBool(q.Get("essai"))
	if q.Get("modifies") == "remplacer" {
		im.Remplacer = func(string, int64) bool { return true }
	}
	out, err := s.importerJeu(r.Context(), j, im)
	if err != nil {
		erreurPack(w, err)
		return
	}
	repondre(w, 200, out)
}

// ---------------------------------------------------------------- ce que de nouvelles règles casseraient

// manquesMonstre : ce que ce monstre désigne et que le pack n'a pas.
func manquesMonstre(p *pack.Pack, rg rgCombat, m *fiches.Monstre) (l []string, chemins []string) {
	e := &pack.Ensemble{Pack: p, Lu: p}
	verifierCreature(e, rg, m, func(chemin, _, format string, args ...any) {
		l = append(l, fmt.Sprintf(format, args...))
		chemins = append(chemins, chemin)
	})
	return l, chemins
}

// casseParRegles : ce que l'univers garde et que les nouvelles règles n'ont plus, sauf ce qui manquait déjà.
// Les monstres pris du même import ont été vérifiés avec lui ; ceux que le MJ garde, non.
func casseParRegles(e store.EtatImport) []string {
	out := []string{}
	ajouter := func(qui string, avant, apres []string) {
		neufs := slices.DeleteFunc(apres, func(x string) bool { return slices.Contains(avant, x) })
		slices.Sort(neufs)
		if neufs = slices.Compact(neufs); len(neufs) > 0 {
			out = append(out, qui+" : "+strings.Join(neufs, " ; "))
		}
	}
	avant, apres := store.PackPrepare(e.Avant), store.PackPrepare(e.Apres)
	for _, d := range e.Monstres {
		var m fiches.Monstre
		if json.Unmarshal(d.Data, &m) != nil || e.Recus[d.ID] {
			continue
		}
		a, _ := manquesMonstre(e.Avant, avant.Combat, &m)
		b, _ := manquesMonstre(e.Apres, apres.Combat, &m)
		ajouter("Monstre « "+m.Nom+" »", a, b)
	}
	avantFeuille, apresFeuille := clesDeFeuille(e.Avant), clesDeFeuille(e.Apres)
	for _, f := range e.Feuilles {
		var x fiches.Feuille
		if json.Unmarshal(f.Data, &x) != nil {
			continue
		}
		var perdues []string
		for _, k := range clesSaisies(&x) {
			if nom, ok := avantFeuille[k]; ok && apresFeuille[k] == "" {
				perdues = append(perdues, "« "+nom+" » n'existe plus dans les règles")
			}
		}
		ajouter("PJ « "+f.Nom+" »", nil, perdues)
	}
	return out
}

// clesDeFeuille : ce qui se saisit sur une feuille, avec son nom.
func clesDeFeuille(p *pack.Pack) map[string]string {
	out := map[string]string{}
	for _, x := range p.Caracteristiques {
		out["carac."+x.Cle] = x.Nom
	}
	for _, x := range p.Ressources {
		out["ressource."+x.Cle] = x.Nom
	}
	for _, x := range p.Champs {
		out["champ."+x.Cle] = x.Nom
	}
	for _, x := range p.Competences {
		out["comp."+x.Cle] = x.Nom
	}
	for _, x := range p.Derivees {
		out["v."+x.Cle] = x.Nom
	}
	for _, x := range p.Attaques {
		out["attaque."+x.Cle] = x.Nom
	}
	for _, x := range p.Groupes {
		out["groupe."+x.Cle] = x.Nom
	}
	for _, x := range p.LesMonnaies() {
		out["monnaie."+x.Cle] = x.Nom
	}
	for _, x := range p.LesEmplacements() {
		out["emplacement."+x.Cle] = x.Nom
	}
	for _, x := range p.ValeursArme {
		out["arme."+x.Cle] = x.Nom
	}
	for _, x := range p.Tables {
		out["table."+x.Cle] = x.Nom
	}
	for _, x := range p.Repos {
		out["repos."+x.Cle] = x.Nom
	}
	if c := p.Combat; c != nil {
		for _, x := range c.TypesDegats {
			out["type."+x.Cle] = x.Nom
		}
		for _, x := range c.ModesDegats {
			out["mode."+x.Cle] = x.Nom
		}
	}
	return out
}

// clesSaisies : ce que cette feuille porte vraiment.
func clesSaisies(f *fiches.Feuille) (l []string) {
	for k, v := range f.Carac {
		if v != 0 {
			l = append(l, "carac."+k)
		}
	}
	for k, v := range f.Ressources {
		if v.Actuel != nil && *v.Actuel != 0 || v.Max != 0 {
			l = append(l, "ressource."+k)
		}
	}
	for k, v := range f.Champs {
		if v != nil && v != "" && v != float64(0) && v != false {
			l = append(l, "champ."+k)
		}
	}
	l = append(l, prefixer("comp.", slices.Collect(maps.Keys(f.Competences)))...)
	for k, v := range f.Divers {
		if v != 0 {
			l = append(l, "v."+k)
		}
	}
	arme := func(attaque, degats string, parts []modele.PartDegats, tables map[string]string, valeurs map[string]int) {
		l = append(l, "attaque."+attaque, "type."+degats)
		for _, x := range parts {
			l = append(l, "type."+x.TypeDegats)
		}
		l = append(l, prefixer("table.", slices.Collect(maps.Values(tables)))...)
		for k, n := range valeurs {
			if n != 0 {
				l = append(l, "arme."+k)
			}
		}
	}
	cible := func(c string) {
		if x, ok := strings.CutPrefix(c, "resiste."); ok {
			t, m, _ := strings.Cut(x, ".")
			l = append(l, "type."+t, "mode."+m)
			return
		}
		if x, ok := strings.CutPrefix(c, "degats."); ok {
			c = "attaque." + x
		}
		l = append(l, strings.TrimSuffix(c, ".max"))
	}
	for _, x := range f.Attaques {
		arme(x.Type, x.TypeDegats, x.Parts, x.Tables, x.ValeursArme)
	}
	for _, x := range f.Resistances {
		l = append(l, "type."+x.Type, "mode."+x.Mode)
	}
	for k, n := range f.Bourse {
		if n != 0 {
			l = append(l, "monnaie."+k)
		}
	}
	for _, x := range f.EffetsActifs {
		for _, b := range x.Bonus {
			cible(b.Cible)
		}
		if x.Recurrent != nil {
			cible("ressource." + x.Recurrent.Cible)
		}
		l = append(l, "repos."+x.Duree.Repos)
	}
	for _, o := range f.Inventaire {
		if o.Porte {
			l = append(l, "emplacement."+o.Emplacement)
		}
		if a := o.Arme; a != nil {
			arme(a.Type, a.TypeDegats, a.Parts, a.Tables, a.ValeursArme)
		}
		for _, b := range o.Bonus {
			cible(b.Cible)
		}
		if u := o.Utilisation; u != nil {
			if u.Charges != nil {
				if c, ok := strings.CutPrefix(u.Charges.Recharge, "repos:"); ok {
					l = append(l, "repos."+c)
				}
			}
			if e := u.Effet; e != nil {
				for _, x := range e.Immediat {
					l = append(l, "ressource."+x.Cible)
				}
				for _, b := range e.Bonus {
					cible(b.Cible)
				}
			}
		}
	}
	return l
}

func prefixer(p string, l []string) []string {
	for i := range l {
		l[i] = p + l[i]
	}
	return l
}
