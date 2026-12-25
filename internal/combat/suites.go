package combat

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Tchyze/cof_dm/internal/formules"
	"github.com/Tchyze/cof_dm/internal/jets"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// Ce qui suit un jet : les dés qu'on choisit, ce que son verdict change aux jauges, les tables qu'il
// propose ; et les tests que déclare le pack.

// EffetPret : ce qu'un verdict ou une ligne de table changera, chiffré, une fois appliqué. Reserve : une
// réserve de la table (ID vide) ; sinon une ressource du combattant ID.
type EffetPret struct {
	ID      string `json:"id,omitempty"`
	Nom     string `json:"nom,omitempty"`
	Cle     string `json:"cle"`
	Jauge   string `json:"jauge"`
	Reserve bool   `json:"reserve,omitempty"`
	Valeur  int    `json:"valeur"`
}

// TirageTable : une ligne de table tirée ; rien n'est appliqué avant l'accord du MJ. ID : celui qui la
// subit (vide : personne). Suite : une autre table à lancer.
type TirageTable struct {
	Table    string      `json:"table"`
	Nom      string      `json:"nom"`
	Calc     string      `json:"calc"`
	Total    int         `json:"total"`
	Plage    string      `json:"plage"`
	Texte    string      `json:"texte"`
	ID       string      `json:"id,omitempty"`
	NomCible string      `json:"nom_cible,omitempty"`
	Att      string      `json:"att,omitempty"`
	Etat     string      `json:"etat,omitempty"`
	Duree    int         `json:"duree,omitempty"`
	Degats   string      `json:"degats,omitempty"`  // la formule
	Montant  *int        `json:"montant,omitempty"` // lancée ; absent : à saisir
	Detail   string      `json:"detail,omitempty"`
	Effets   []EffetPret `json:"effets,omitempty"`
	Suite    *Nomme      `json:"suite,omitempty"`
	Applique bool        `json:"applique"`
}

// agit : cette ligne change quelque chose.
func (t *TirageTable) agit() bool { return t.Etat != "" || t.Degats != "" || len(t.Effets) > 0 }

// Reserves : ce que la dernière action demande de changer aux réserves de la table. Elles sont à
// l'univers, pas au combat : l'appelant les change, et les rend si l'action s'annule.
func (st *Etat) Reserves() map[string]int { return st.reserves }

// ---------------------------------------------------------------- effets

func (rg *Regles) reserve(cle string) *pack.Reserve {
	if rg.Pack.Combat == nil {
		return nil
	}
	if i := slices.IndexFunc(rg.Pack.Combat.Reserves, func(r pack.Reserve) bool { return r.Cle == cle }); i >= 0 {
		return &rg.Pack.Combat.Reserves[i]
	}
	return nil
}

// effetPret : l'effet sur cbt (nil : il n'y a personne, rien à changer), ou sur une réserve.
func (st *Etat) effetPret(cbt *Combattant, ressource, reserve string, n int) (e EffetPret, ok bool) {
	if n = max(-formules.ResultatMax, min(formules.ResultatMax, n)); n == 0 {
		return e, false
	}
	if reserve != "" {
		r := st.rg.reserve(reserve)
		if r == nil {
			return e, false
		}
		return EffetPret{Cle: r.Cle, Jauge: r.Nom, Reserve: true, Valeur: n}, true
	}
	if cbt == nil {
		return e, false
	}
	return EffetPret{ID: cbt.ID, Nom: cbt.Nom, Cle: ressource, Jauge: st.rg.nomRessource(ressource), Valeur: n}, true
}

// effetsDuJet : ce que change le verdict de ce jet, lancé par soi face à cible (nil : personne).
func (st *Etat) effetsDuJet(j *JetEnCours, soi, cible *Combattant) (out []EffetPret, err error) {
	jet := st.rg.jets[j.Jet]
	if jet == nil || j.Attend() {
		return nil, nil
	}
	l, err := jet.Effets(j.demande(st.rg, soi), j.Resultat)
	if err != nil {
		return nil, refusDuJet(err)
	}
	for _, x := range l {
		c := soi
		if x.Cible {
			c = cible
		}
		if e, ok := st.effetPret(c, x.Ressource, x.Reserve, x.Valeur); ok {
			out = append(out, e)
		}
	}
	return out, nil
}

func (st *Etat) appliquerEffets(l []EffetPret) error {
	for _, e := range l {
		if e.Reserve {
			if st.reserves == nil {
				st.reserves = map[string]int{}
			}
			st.reserves[e.Cle] += e.Valeur
			st.log(fmt.Sprintf("Réserve « %s » : %s.", e.Jauge, signe(e.Valeur)), "")
			continue
		}
		c, ok := st.Cbts[e.ID]
		if !ok {
			continue // il a quitté le combat
		}
		verbe, n := "gagne", e.Valeur
		if n < 0 {
			verbe, n = "perd", -n
		}
		if e.Cle == st.rg.vie {
			pourquoi := ""
			if e.Valeur < 0 {
				pourquoi = fmt.Sprintf("%s perd %d %s", gras(c.Nom), n, e.Jauge)
			}
			if err := st.modifierPv(c.ID, e.Valeur, pourquoi); err != nil {
				return err
			}
			continue
		}
		k := st.compteur(c, e.Cle)
		if k.Max == 0 {
			st.log(fmt.Sprintf("%s n'a pas de jauge « %s » : rien ne change.", gras(c.Nom), e.Jauge), "")
			continue
		}
		k.Actuel += e.Valeur
		st.poserCompteur(c, e.Cle, k)
		k = st.compteur(c, e.Cle)
		st.log(fmt.Sprintf("%s %s %d %s (%d / %d).", gras(c.Nom), verbe, n, e.Jauge, k.Actuel, k.Max), "")
	}
	return nil
}

// suites d'une attaque jugée : ses effets, et la table que propose son verdict (celle de l'arme, puis du
// type d'attaque, puis du palier). Une attaque contrée n'en a pas.
func (st *Etat) suites(r *Resultat) (err error) {
	r.Effets, r.Table = nil, nil
	if r.Contree || r.Jet.Attend() {
		return nil
	}
	if r.Effets, err = st.effetsDuJet(r.Jet, st.Cbts[r.Att], st.Cbts[r.Cible]); err != nil {
		return err
	}
	if r.SansDm { // aucun dégât à appliquer : ce que change le coup part avec le reste
		l, err := st.effetsDuCoup(r, 0)
		if err != nil {
			return err
		}
		r.Effets = append(r.Effets, l...)
	}
	cle := r.Tables[r.Jet.Verdict.Cle]
	if cle == "" {
		cle = r.Jet.Verdict.Table
	}
	r.Table = st.rg.nomTable(cle)
	return nil
}

// tablesDuCoup : celles du type d'attaque, remplacées par celles de l'arme.
func tablesDuCoup(def *pack.Attaque, arme map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range def.Tables {
		out[k] = v
	}
	for k, v := range arme {
		out[k] = v
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// effets : « effets » : applique ce que change le verdict affiché, sans dégâts à appliquer.
func (st *Etat) effets(p Action) error {
	if p.Sur == "test" {
		r := st.Test
		if r == nil || r.EffetsFaits || len(r.Effets) == 0 {
			return ErrAction("Rien à appliquer sur ce test.")
		}
		r.EffetsFaits, r.Permises = true, nil
		return st.appliquerEffets(r.Effets)
	}
	r := st.Resultat
	if r == nil || r.EffetsFaits || len(r.Effets) == 0 {
		return ErrAction("Rien à appliquer.")
	}
	r.EffetsFaits, r.Permises = true, nil
	return st.appliquerEffets(r.Effets)
}

// ---------------------------------------------------------------- dés choisis

// choisir : « choisir » : les dés que garde celui qui a lancé (leurs rangs, à partir de 0), sur l'attaque ou le
// test en cours. Des : les vrais dés de leurs explosions.
func (st *Etat) choisir(p Action) error {
	j, id := (*JetEnCours)(nil), ""
	if p.Sur == "test" {
		if st.Test != nil {
			j, id = st.Test.Jet.Jet, st.Test.Jet.ID
		}
	} else if st.Resultat != nil {
		j, id = st.Resultat.Jet, st.Resultat.Att
	}
	if j == nil || !j.Attend() {
		return ErrAction("Aucun jet n'attend de choix.")
	}
	jet, err := st.jetDe(j.Jet, "Choix")
	if err != nil {
		return err
	}
	d := j.demande(st.rg, st.Cbts[id])
	d.Saisie = p.Des
	r, err := jet.Choisir(d, j.Resultat, p.Garde)
	if err != nil {
		return refusDuJet(err)
	}
	j.Resultat = r
	if p.Sur == "test" {
		st.Test.Jet.lire()
		return st.trancherTest()
	}
	a := st.Resultat
	a.Calc = st.rg.montrerDes(r)
	if r.Modificateur != 0 || !st.rg.sansModificateur(r.Jet) {
		a.Calc += " " + signe(r.Modificateur)
	}
	if err := st.resoudre(a); err != nil {
		return err
	}
	st.recalerEvt(a, "")
	return nil
}

// recalerEvt : l'attaque a changé de verdict après son lancer ; depenses : ce qui a été payé pour cela.
func (st *Etat) recalerEvt(r *Resultat, depenses string) {
	if r.Evt > 0 && r.Evt <= len(st.Evts) {
		e := &st.Evts[r.Evt-1]
		e.V, e.Nat, e.Ec = r.Verdict, r.Nat, r.echecDuDe()
		if depenses != "" {
			e.Pc, e.Dep = true, depenses
		}
	}
}

// ---------------------------------------------------------------- dés du pack

// duPack : ce jet a des dés du pack, ou des résultats en plus de son total.
func duPack(r jets.Resultat) bool {
	return len(r.Resultats) > 0 || slices.ContainsFunc(r.Des, func(d jets.De) bool { return d.De != "" })
}

// nomDe : ce que montre un dé, en toutes lettres pour un dé du pack.
func (rg *Regles) nomDe(d jets.De) string {
	if s := rg.jeu().Sorte(d.De); d.De != "" && s != nil && d.Face > 0 {
		return s.Nom + " : " + s.Texte(d.Face)
	}
	return strconv.Itoa(d.Valeur)
}

// suiteResultats : « (Lueurs 2, Ombres 1) » ; vide quand le jet n'en a pas.
func suiteResultats(r jets.Resultat) string {
	var l []string
	for _, x := range r.Resultats {
		l = append(l, x.Texte)
	}
	if len(l) == 0 {
		return ""
	}
	return " (" + strings.Join(l, ", ") + ")"
}

// ---------------------------------------------------------------- tests du pack

// Libre : le nom sous lequel la valeur d'une compétence libre suit un PJ.
const Libre = "libre."

// TesteCompetences : un test du pack porte sur les compétences.
func (rg *Regles) TesteCompetences() bool {
	return slices.ContainsFunc(rg.Pack.Tests, func(t pack.Test) bool { return t.Sur == "competences" })
}

func (rg *Regles) test(cle string) *pack.Test {
	if i := slices.IndexFunc(rg.Pack.Tests, func(t pack.Test) bool { return t.Cle == cle }); i >= 0 {
		return &rg.Pack.Tests[i]
	}
	return nil
}

// caracDe : la caractéristique associée à un test sur cette compétence.
func (rg *Regles) caracDe(t *pack.Test, competence, choisie string) (string, error) {
	switch t.Avec {
	case "liee":
		if i, ok := rg.place["comp."+competence]; ok {
			return rg.Pack.Competences[i].Carac, nil
		}
		return "", nil // une compétence libre n'en a pas
	case "choix":
		if _, ok := rg.nomCarac(choisie); !ok {
			return "", ErrAction("Choisissez la caractéristique du test.")
		}
		return choisie, nil
	}
	return "", nil
}

// caracLue : la valeur et le modificateur d'une caractéristique, états compris.
func (st *Etat) caracLue(c *Combattant, carac string) (valeur, mod int, err error) {
	if err := st.exiger(c, "carac."+carac, "mod."+carac); err != nil {
		return 0, 0, err
	}
	valeur, mod = c.Valeurs["carac."+carac], st.rg.mod(c, carac)
	for _, b := range st.bonusEtats(c) {
		if b.cible == "carac."+carac {
			if b.inconnue != "" {
				return 0, 0, refusDuJet(b.inconnue)
			}
			valeur += b.n
			mod += st.rg.ecartMod(c, carac, b.n)
		}
	}
	return valeur, mod, nil
}

// testDuPack : le test p.Test de c. « valeur » : à la main, pour un combattant qui n'a pas cette
// compétence.
func (st *Etat) testDuPack(c *Combattant, p Action) (JetTest, error) {
	t := st.rg.test(p.Test)
	j := JetTest{ID: c.ID, Nom: c.Nom, Divers: p.Divers, Test: p.Test}
	if t == nil {
		return j, ErrAction("Le pack système de cet univers n'a pas ce test.")
	}
	j.NomTest = t.Nom
	cle := t.Jet
	if p.jet != "" {
		cle = p.jet
	}
	valeurs := map[string]any{"divers": p.Divers, "difficulte": p.Difficulte}
	var saisie *int
	if len(p.Valeur) > 0 && string(p.Valeur) != "null" {
		var n int
		if json.Unmarshal(p.Valeur, &n) != nil || n < -9999 || n > 9999 {
			return j, ErrAction("La valeur du test est un nombre entier.")
		}
		saisie = &n
	}
	if t.Sur == "caracteristiques" {
		nom, ok := st.rg.nomCarac(p.Carac)
		if !ok {
			return j, ErrAction("Choisissez une caractéristique.")
		}
		v, m, err := st.caracLue(c, p.Carac)
		if err != nil {
			return j, err
		}
		if saisie != nil {
			v, m = *saisie, *saisie
		}
		j.Carac, j.NomCarac, j.Mod = p.Carac, nom, m
		valeurs["valeur"], valeurs["carac"], valeurs["bonus"], valeurs["mod"] = v, v, m, m
		return st.lancerTest(c, j, cle, valeurs, nil, p.saisie(), p.Variantes, p.Parametres)
	}
	carac, err := st.rg.caracDe(t, p.Competence, p.Carac)
	if err != nil {
		return j, err
	}
	n, ok := c.Valeurs["comp."+p.Competence]
	i, connue := st.rg.place["comp."+p.Competence]
	switch {
	case connue:
		j.NomCarac = st.rg.Pack.Competences[i].Nom
		if err := st.exiger(c, "comp."+p.Competence); err != nil && saisie == nil {
			return j, err
		}
		if v, lue := st.effectives(c)["comp."+p.Competence].(int); ok && lue {
			n = v
		}
	default:
		if j.NomCarac = strings.TrimSpace(p.Competence); j.NomCarac == "" || len([]rune(j.NomCarac)) > 120 {
			return j, ErrAction("Choisissez une compétence.")
		}
		n, ok = c.Valeurs[Libre+j.NomCarac]
	}
	if saisie != nil {
		n, ok = *saisie, true
	}
	if !ok {
		return j, ErrAction(fmt.Sprintf("%s n'a pas « %s » : saisissez sa valeur.", c.Nom, j.NomCarac))
	}
	j.Competence, j.Carac, j.Mod = p.Competence, carac, n
	valeurs["valeur"], valeurs["bonus"] = n, n
	if carac != "" {
		v, m, err := st.caracLue(c, carac)
		if err != nil {
			return j, err
		}
		valeurs["carac"], valeurs["mod"] = v, m
		nom, _ := st.rg.nomCarac(carac)
		j.NomCarac += " (" + nom + ")"
	}
	return st.lancerTest(c, j, cle, valeurs, nil, p.saisie(), p.Variantes, p.Parametres)
}

func (p Action) saisie() []int { return saisis(p.Nat, p.Des) }

// ---------------------------------------------------------------- tables

func (rg *Regles) table(cle string) (*pack.TableTirage, int) {
	i := slices.IndexFunc(rg.Pack.Tables, func(t pack.TableTirage) bool { return t.Cle == cle })
	if i < 0 {
		return nil, -1
	}
	return &rg.Pack.Tables[i], i
}

func (rg *Regles) nomTable(cle string) *Nomme {
	if t, _ := rg.table(cle); t != nil {
		return &Nomme{t.Cle, t.Nom}
	}
	return nil
}

// Tirer lance la table cle hors de tout combat. Un modificateur qui dépend d'un combattant ne s'ajoute
// pas : saut le dit.
func (rg *Regles) Tirer(cle string, divers int, saisie *int) (t TirageTable, saut bool, err error) {
	st := Nouveau("", nil, rg)
	if t, err = st.tirer(cle, nil, nil, divers, saisie, false); err != nil {
		return t, false, err
	}
	_, i := rg.table(cle)
	return t, len(rg.prog.Noms(fmt.Sprintf("tables.%d.modificateur", i))) > 0, nil
}

func (st *Etat) tirer(cle string, a, c *Combattant, divers int, saisie *int, reel bool) (out TirageTable, err error) {
	t, i := st.rg.table(cle)
	if t == nil {
		return out, ErrAction("Le pack système de cet univers n'a pas cette table.")
	}
	out = TirageTable{Table: t.Cle, Nom: t.Nom}
	brut, calc := 0, ""
	if saisie != nil {
		if *saisie < -9999 || *saisie > 9999 {
			return out, ErrAction("Le total des dés est trop grand.")
		}
		brut, calc = *saisie, strconv.Itoa(*saisie)
	} else {
		r, err := st.rg.jeu().Lancer(t.Des)
		if err != nil {
			return out, refusDuJet(err)
		}
		brut, calc = r.Total, r.Detail
	}
	lanceur := a
	if lanceur == nil {
		lanceur = c
	}
	ctx := formules.Contexte{}
	if lanceur != nil {
		if c != nil {
			out.ID, out.NomCible = c.ID, c.Nom
		}
		if a != nil {
			out.Att = a.ID
		}
		ctx = formules.Contexte{Valeurs: st.lus(lanceur, c, nil), ModDe: st.rg.modDe(lanceur)}
	}
	total := brut + divers
	if f := st.rg.prog.Formule(fmt.Sprintf("tables.%d.modificateur", i)); f != nil && (lanceur != nil || len(f.Noms()) == 0) {
		n, err := f.Entier(ctx)
		if err != nil {
			return out, refusDuJet(err)
		}
		total += n
		if n != 0 {
			calc += " " + signe(n)
		}
	}
	if divers != 0 {
		calc += " " + signe(divers)
	}
	out.Total, out.Calc = total, calc+" = "+strconv.Itoa(total)
	k := t.LigneDe(total)
	l := t.Lignes[k]
	out.Plage, out.Texte, out.Suite = l.Plage(), l.Texte, st.rg.nomTable(l.Table)
	if c == nil {
		return out, nil // personne ne la subit : elle se lit
	}
	out.Etat, out.Duree, out.Degats = l.Etat, l.Duree, l.Degats
	if l.Etat != "" { // au combat, un état se range sous son nom
		for _, e := range st.rg.Pack.Combat.Etats {
			if e.Cle == l.Etat {
				out.Etat = e.Nom
			}
		}
	}
	if l.Degats != "" && !reel {
		r, err := lancerOuNombre(st.rg.jeu(), l.Degats)
		if err != nil {
			return out, ErrAction("Dégâts : " + err.Error())
		}
		n := max(0, r.Total)
		out.Montant, out.Detail = &n, r.Detail
	}
	if ctx.Valeurs != nil {
		ctx.Valeurs["total"] = total
	}
	for q, x := range l.Effets {
		o := fmt.Sprintf("tables.%d.lignes.%d.effets.%d", i, k, q)
		if f := st.rg.prog.Formule(o + ".si"); f != nil {
			if ok, err := f.Booleen(ctx); err != nil {
				return out, refusDuJet(err)
			} else if !ok {
				continue
			}
		}
		n, err := st.rg.prog.Formule(o + ".valeur").Entier(ctx)
		if err != nil {
			return out, refusDuJet(err)
		}
		cbt := lanceur
		if x.Qui == "cible" {
			cbt = c
		}
		if e, ok := st.effetPret(cbt, x.Ressource, x.Reserve, n); ok {
			out.Effets = append(out.Effets, e)
		}
	}
	return out, nil
}

// lancerTable : « table » : une table du pack, lancée par « att » (facultatif) sur « id » (facultatif).
func (st *Etat) lancerTable(p Action) error {
	var a, c *Combattant
	var err error
	if p.Att != "" {
		if a, err = st.get(p.Att); err != nil {
			return err
		}
	}
	if p.ID != "" {
		if c, err = st.get(p.ID); err != nil {
			return err
		}
	}
	t, err := st.tirer(p.Cle, a, c, p.Divers, p.Nat, p.Mode == "reel")
	if err != nil {
		return err
	}
	st.Tirage = &t
	st.log(fmt.Sprintf("Table « %s » : %s → %s", t.Nom, t.Calc, t.Texte), "")
	return nil
}

// appliquerTable : « table_appliquer » : ce que dit la ligne tirée, validée par le MJ. « valeur » : les
// dégâts, à la place de ceux qui sont tirés.
func (st *Etat) appliquerTable(p Action) error {
	t := st.Tirage
	if t == nil || t.Applique || !t.agit() {
		return ErrAction("Aucune ligne de table à appliquer.")
	}
	c, err := st.get(t.ID)
	if err != nil {
		return err
	}
	if t.Degats != "" {
		n, detail := 0, t.Detail
		switch {
		case len(p.Valeur) > 0 && string(p.Valeur) != "null":
			if n = p.valeurInt(); n < 0 || n > formules.ResultatMax {
				return ErrAction("Les dégâts sont un nombre, 0 au moins.")
			}
			detail = strconv.Itoa(n)
		case t.Montant != nil:
			n = *t.Montant
		default:
			return ErrAction("Saisissez les dégâts de la table.")
		}
		a := c
		if x, ok := st.Cbts[t.Att]; ok {
			a = x
		}
		if f := st.rg.prog.Formule("combat.reduction_sans_jet"); f != nil {
			v, err := f.Entier(formules.Contexte{Valeurs: st.lus(a, c, map[string]any{"degats": n}), ModDe: st.rg.modDe(a)})
			if err != nil {
				return refusDuJet(err)
			}
			if v = max(0, v); v != n {
				detail += fmt.Sprintf(", réduits de %d à %d", n, v)
			}
			n = v
		}
		if err := st.modifierPv(c.ID, -n, fmt.Sprintf("%s subit %d DM (%s : %s)", gras(c.Nom), n, t.Nom, detail)); err != nil {
			return err
		}
		t.Montant = &n
	}
	if t.Etat != "" {
		st.poserEtatCapacite(c, t.Etat, t.Duree)
	}
	t.Applique = true
	return st.appliquerEffets(t.Effets)
}

// ---------------------------------------------------------------- hors combat

// NomsAvantVerdict : les valeurs que lit un jet avant d'être jugé (dés, modificateur, résultats) : ce que
// montre un jet dont le seuil est tenu secret.
func (rg *Regles) NomsAvantVerdict(cle string) []string {
	i := slices.IndexFunc(rg.Pack.Jets, func(j pack.Jet) bool { return j.Cle == cle })
	ou := fmt.Sprintf("jets.%d.", i)
	return rg.prog.Noms(ou+"des.", ou+"modificateur", ou+"garder", ou+"compte", ou+"resultats.", ou+"variantes.")
}

// NomsDuJet : toutes celles qu'il lit.
func (rg *Regles) NomsDuJet(cle string) []string { return rg.nomsDuJet(cle) }

// CalculDuTest : le calcul du test affiché, en clair.
func (st *Etat) CalculDuTest() string { return st.calcul(st.Test.Jet) }
