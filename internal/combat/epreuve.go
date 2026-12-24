package combat

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Tchyze/cof_dm/internal/jets"
)

// Tests de caractéristique, simples ou opposés. Le pack dit quel jet (combat.test).

type JetTest struct {
	ID       string   `json:"id"`
	Nom      string   `json:"nom"`
	Carac    string   `json:"carac"`     // sa clé
	NomCarac string   `json:"nom_carac"` // et son nom court
	De       int      `json:"de"`
	Des      []int    `json:"des"` // plusieurs quand le pack n'en garde qu'un (caractéristique supérieure)
	Nat      int      `json:"nat"`
	Mod      int      `json:"mod"`
	Divers   int      `json:"divers"`
	Depenses []string `json:"depenses,omitempty"` // ce qui a été payé après le jet
	Total    int      `json:"total"`
	// Calcul : en clair, quand le jet a des dés du pack ou plusieurs résultats
	Calcul string `json:"calcul,omitempty"`
	Palier string `json:"palier,omitempty"`
	// Variantes appliquées, et celles qui se sont annulées (leurs noms)
	Variantes []string    `json:"variantes,omitempty"`
	Annulees  []string    `json:"annulees,omitempty"`
	Mention   string      `json:"mention,omitempty"`  // celles que le MJ a choisies, pour le journal
	SansMod   bool        `json:"sans_mod,omitempty"` // le jet n'ajoute rien à ses dés
	Critique  string      `json:"critique"`           // "reussite", "echec" ou "" : le verdict ne tient qu'au dé
	Jet       *JetEnCours `json:"jet,omitempty"`
	// Test, NomTest, Competence : un test du pack ; NomCarac est alors ce qu'il vise
	Test       string `json:"test,omitempty"`
	NomTest    string `json:"nom_test,omitempty"`
	Competence string `json:"competence,omitempty"`
}

type ResultatTest struct {
	Jet          JetTest          `json:"jet"`
	Opposant     *JetTest         `json:"opposant"`
	Difficulte   int              `json:"difficulte"`
	Reussi       bool             `json:"reussi"`
	Explication  string           `json:"explication"`
	EtatEchec    string           `json:"etat_echec"`
	Duree        int              `json:"duree"`
	EtatApplique bool             `json:"etat_applique"`
	Permises     []DepensePermise `json:"permises,omitempty"`
	// Effets, Table : ce que propose le verdict (voir Resultat)
	Effets      []EffetPret `json:"effets,omitempty"`
	EffetsFaits bool        `json:"effets_faits,omitempty"`
	Table       *Nomme      `json:"table,omitempty"`
}

// lire recopie le jet du pack dans ce que montre l'écran.
func (j *JetTest) lire() {
	r := j.Jet
	j.De, j.Nat, j.Total, j.Critique = r.Faces, r.Nat, r.Total, ""
	j.Palier = r.Verdict.Nom
	j.Des = []int{}
	for _, d := range r.Des {
		j.Des = append(j.Des, d.Naturel)
	}
	if r.Verdict.DuDe {
		j.Critique = map[bool]string{true: "reussite", false: "echec"}[r.Verdict.Reussite]
	}
}

// jet : le test de caractéristique de c (combat.test), réglé par ses états et ses caractéristiques
// supérieures. cle : le jet du pack.
func (st *Etat) jet(c *Combattant, cle, carac string, saisie []int, divers, difficulte int, variantes []string, parametres map[string]int) (JetTest, error) {
	nom, _ := st.rg.nomCarac(carac)
	j := JetTest{ID: c.ID, Nom: c.Nom, Carac: carac, NomCarac: nom, Divers: divers}
	reglage := st.rg.Pack.Combat.Test
	valeur, mod, err := st.caracLue(c, carac)
	if err != nil {
		return j, err
	}
	j.Mod = mod
	var fixes []string
	if reglage.Superieure != "" && cle == reglage.Jet && slices.Contains(c.Superieures, carac) {
		fixes = []string{reglage.Superieure}
	}
	return st.lancerTest(c, j, cle, map[string]any{"valeur": valeur, "carac": valeur, "mod": mod, "bonus": mod, "divers": divers, "difficulte": difficulte},
		fixes, saisie, variantes, parametres)
}

// lancerTest : le jet cle du pack, pour le test j de c, avec ces valeurs. fixes : les variantes que donne
// sa fiche ; variantes : celles que choisit le MJ (nil : aucune consigne).
func (st *Etat) lancerTest(c *Combattant, j JetTest, cle string, valeurs map[string]any, fixes []string, saisie []int, variantes []string, parametres map[string]int) (JetTest, error) {
	jet, err := st.jetDe(cle, "Test")
	if err != nil {
		return j, err
	}
	d := jets.Demande{ModDe: st.rg.modDe(c), Parametres: parametres, Valeurs: st.lus(c, nil, valeurs), Variantes: fixes}
	if err := st.reglerJet(c, cle, &d); err != nil {
		return j, err
	}
	annulees, err := reglerVariantes(jet, &d, variantes)
	if err != nil {
		return j, err
	}
	d.Saisie = saisie
	r, err := jet.Lancer(d)
	if err != nil {
		return j, ErrAction(c.Nom + " : " + refusDuJet(err).Error())
	}
	j.Variantes, j.Annulees = nomsVariantes(jet, r.Variantes), nomsVariantes(jet, annulees)
	j.Mention = mention(j.Variantes, variantes)
	j.Jet = &JetEnCours{Resultat: r, Lus: d.Valeurs, FacesMax: d.FacesMax, Plus: d.Plus}
	j.SansMod = r.Modificateur == 0 && st.rg.sansModificateur(cle)
	j.lire()
	return j, nil
}

func (st *Etat) calcul(j JetTest) string {
	des := ""
	if len(j.Des) > 1 {
		parts := make([]string, len(j.Des))
		for i, d := range j.Des {
			parts[i] = strconv.Itoa(d)
		}
		des = " [" + strings.Join(parts, ", ") + "]"
	}
	out := fmt.Sprintf("d%d %d%s", j.De, j.Nat, des)
	if j.Jet.Attend() || duPack(j.Jet.Resultat) {
		out = st.rg.montrerDes(j.Jet.Resultat)
	}
	if j.Jet.Attend() {
		return out
	}
	if j.SansMod {
		// rien ne s'ajoute au dé
	} else if j.Jet.Modificateur == j.Mod+j.Divers {
		out += " " + signe(j.Mod) + " " + j.NomCarac
		if j.Divers != 0 {
			out += " " + signe(j.Divers)
		}
	} else if j.Jet.Modificateur != 0 {
		out += " " + signe(j.Jet.Modificateur)
	}
	if len(j.Depenses) > 0 {
		out += " + " + strings.Join(j.Depenses, ", ")
	}
	return fmt.Sprintf("%s = %d%s%s", out, j.Total, suiteResultats(j.Jet.Resultat), j.Mention)
}

func (st *Etat) test(p Action) error {
	c, err := st.get(p.ID)
	if err != nil {
		return err
	}
	if p.Test == "" {
		if st.rg.Pack.Combat == nil || st.rg.Pack.Combat.Test == nil {
			return ErrAction("Le pack système de cet univers ne prévoit pas de test de caractéristique en combat.")
		}
		if _, ok := st.rg.nomCarac(p.Carac); !ok {
			return ErrAction("Choisissez une caractéristique.")
		}
	}
	if p.EtatEchec != "" {
		if p.EtatEchec, err = nomEtat(p.EtatEchec); err != nil {
			return err
		}
	}
	if p.Opposant != "" {
		p.Difficulte = 0 // les deux se jugent sur le même pied, quoi qu'envoie l'écran
	}
	cle, j := "", JetTest{}
	if p.Test != "" {
		if j, err = st.testDuPack(c, p); err == nil {
			cle = j.Jet.Jet
		}
	} else {
		cle = st.rg.Pack.Combat.Test.Jet
		j, err = st.jet(c, cle, p.Carac, p.saisie(), p.Divers, p.Difficulte, p.Variantes, p.Parametres)
	}
	if err != nil {
		return err
	}
	r := &ResultatTest{Jet: j, Difficulte: p.Difficulte, EtatEchec: p.EtatEchec, Duree: max(0, p.Duree)}
	if p.Opposant != "" {
		o, err := st.get(p.Opposant)
		if err != nil {
			return err
		}
		if o.ID == c.ID {
			return ErrAction("Choisissez un autre combattant comme opposant.")
		}
		if j.Jet.Attend() {
			return ErrAction("Ce jet laisse choisir ses dés : il ne sert pas à un test opposé.")
		}
		co := p.CaracOpp
		if co == "" {
			co = p.Carac
		}
		oppose := cle
		if x := st.rg.jets[cle].Opposant(); x != "" {
			oppose = x
		}
		var jo JetTest
		if p.Test != "" { // il répond par la même sorte de test, avec ce qu'il a
			q := Action{Test: p.Test, Carac: co, Competence: p.CompetenceOpp, Valeur: p.ValeurOpp, NatOpp: p.NatOpp, Nat: p.NatOpp, Des: p.DesOpp,
				Divers: p.DiversOpp, Variantes: p.VariantesOpp, Parametres: p.ParametresOpp, jet: oppose}
			if q.Competence == "" {
				q.Competence = p.Competence
			}
			jo, err = st.testDuPack(o, q)
		} else if _, ok := st.rg.nomCarac(co); !ok {
			return ErrAction("Choisissez la caractéristique de l'opposant.")
		} else {
			jo, err = st.jet(o, oppose, co, saisis(p.NatOpp, p.DesOpp), p.DiversOpp, 0, p.VariantesOpp, p.ParametresOpp)
		}
		if err != nil {
			return err
		}
		r.Opposant = &jo
	}
	st.Test, st.Serie, st.Zone = r, nil, nil
	return st.trancherTest()
}

// trancherTest : test simple (le verdict du jet), ou en opposition : ce que dit l'« opposition » du jet
// du pack (qui l'emporte, même si les deux échouent) ; s'il n'en a pas : une réussite qui ne tient qu'au dé
// l'emporte si l'autre n'en a pas, un échec qui ne tient qu'au dé perd si l'autre n'en a pas, d'un côté
// comme de l'autre ; sinon le plus grand total ;
// égalité : le défenseur.
func (st *Etat) trancherTest() error {
	r := st.Test
	j := r.Jet
	sorte := "Test"
	if j.NomTest != "" {
		sorte = j.NomTest + " :"
	}
	if j.Jet.Attend() {
		st.log(fmt.Sprintf("%s %s de %s : dés à choisir.", sorte, j.NomCarac, gras(j.Nom)), "etat")
		return nil
	}
	for _, x := range []*JetTest{&r.Jet, r.Opposant} {
		if x != nil && duPack(x.Jet.Resultat) {
			x.Calcul = st.calcul(*x)
		}
	}
	verdict := &r.Jet.Jet.Verdict
	palier := func(x JetTest) string {
		if x.Palier != "" {
			return x.Palier
		}
		return map[bool]string{true: "réussi", false: "raté"}[x.Jet.Verdict.Reussite]
	}
	// un jet qui ne se compare pas à la difficulté (sous la valeur, réserve) se dit par son palier
	seuil := r.Jet.Jet.Seuil
	propre := seuil == nil || *seuil != r.Difficulte
	jet := st.rg.jets[r.Jet.Jet.Jet]
	if r.Opposant == nil && propre {
		r.Reussi, r.Explication = verdict.Reussite, palier(j)+fmt.Sprintf(" : %d", j.Total)
		if seuil != nil {
			r.Explication += fmt.Sprintf(" contre %d", *seuil)
		}
		r.Explication += "."
	} else if r.Opposant != nil && jet != nil && jet.Opposant() != "" {
		o := *r.Opposant
		issue, err := jet.Opposer(j.Jet.Resultat, o.Jet.Resultat)
		if err != nil {
			return refusDuJet(err)
		}
		r.Reussi = issue.Gagnant == "attaquant"
		gagnant := map[bool]string{true: j.Nom, false: o.Nom}[r.Reussi]
		r.Explication = fmt.Sprintf("%s (%d) contre %s (%d) : %s l'emporte.", palier(j), j.Total, palier(o), o.Total, gagnant)
	} else if r.Opposant == nil {
		r.Reussi = verdict.Reussite
		switch {
		case j.Critique == "reussite":
			r.Explication = fmt.Sprintf("Réussite critique (%d naturel).", j.Nat)
		case j.Critique == "echec":
			r.Explication = fmt.Sprintf("Échec critique (%d naturel).", j.Nat)
		default:
			r.Explication = fmt.Sprintf("%d contre une difficulté de %d.", j.Total, r.Difficulte)
		}
	} else {
		o := *r.Opposant
		switch {
		case j.Critique == "reussite" && o.Critique != "reussite":
			r.Reussi, r.Explication = true, "Réussite critique : remporte l'opposition."
		case o.Critique == "reussite" && j.Critique != "reussite":
			r.Reussi, r.Explication = false, o.Nom+" obtient une réussite critique et l'emporte."
		case j.Critique == "echec" && o.Critique != "echec":
			r.Reussi, r.Explication = false, fmt.Sprintf("Échec critique (%d naturel).", j.Nat)
		case o.Critique == "echec" && j.Critique != "echec":
			r.Reussi, r.Explication = true, fmt.Sprintf("%s fait un échec critique (%d naturel) et perd l'opposition.", o.Nom, o.Nat)
		case j.Total > o.Total:
			r.Reussi, r.Explication = true, fmt.Sprintf("%d contre %d.", j.Total, o.Total)
		case j.Total == o.Total:
			r.Reussi, r.Explication = false, fmt.Sprintf("Égalité à %d : le défenseur (%s) l'emporte.", j.Total, o.Nom)
		default:
			r.Reussi, r.Explication = false, fmt.Sprintf("%d contre %d.", j.Total, o.Total)
		}
		if verdict.Reussite != r.Reussi { // c'est l'opposition qui décide, plus le dé
			verdict.Reussite, verdict.DuDe = r.Reussi, false
		}
	}
	libelle := "réussi"
	if !r.Reussi {
		libelle = "raté"
	}
	contre := fmt.Sprintf("difficulté %d", r.Difficulte)
	if propre {
		contre = "sa valeur"
		if seuil != nil {
			contre = fmt.Sprintf("seuil %d", *seuil)
		}
	}
	if r.Opposant != nil {
		contre = fmt.Sprintf("%s de %s (%s)", r.Opposant.NomCarac, gras(r.Opposant.Nom), st.calcul(*r.Opposant))
	}
	if j.Test == "" {
		sorte = "Test de"
	}
	if j.Palier != "" && j.Test != "" {
		libelle = strings.ToLower(j.Palier)
	}
	if contre = " contre " + contre; j.Test != "" && seuil == nil && r.Opposant == nil {
		contre = ""
	}
	st.log(fmt.Sprintf("%s %s de %s%s : %s → %s", sorte, j.NomCarac, gras(j.Nom), contre, st.calcul(j), libelle), "etat")
	if !r.Reussi && r.EtatEchec != "" && !r.EtatApplique {
		if c, ok := st.Cbts[j.ID]; ok {
			c.Etats[r.EtatEchec] = Duree(r.Duree)
			r.EtatApplique = true
			suffixe := "."
			if r.Duree == 1 {
				suffixe = " (1 round)."
			} else if r.Duree > 1 {
				suffixe = fmt.Sprintf(" (%d rounds).", r.Duree)
			}
			st.log(gras(c.Nom)+" est "+strings.ToLower(r.EtatEchec)+suffixe, "etat")
		}
	}
	r.Permises = st.permises(st.Cbts[j.ID], r.Jet.Jet)
	var opposant *Combattant
	if r.Opposant != nil {
		opposant = st.Cbts[r.Opposant.ID]
	}
	effets, err := st.effetsDuJet(r.Jet.Jet, st.Cbts[j.ID], opposant)
	r.Effets, r.Table = effets, st.rg.nomTable(verdict.Table)
	return err
}

// depenseTest : une dépense sur le test en cours.
func (st *Etat) depenseTest(p Action) error {
	r := st.Test
	if r == nil || r.Jet.Jet == nil {
		return ErrAction("Aucun test en cours.")
	}
	if r.EffetsFaits {
		return ErrAction("Les effets de ce test sont déjà appliqués : « Annuler » d'abord.")
	}
	c := st.Cbts[r.Jet.ID]
	if err := st.depenser(c, r.Jet.Jet, p); err != nil {
		return err
	}
	r.Jet.Depenses = st.nomsDepenses(r.Jet.Jet)
	r.Jet.lire()
	// l'état infligé par l'échec est retiré si le test devient une réussite
	if r.EtatApplique {
		delete(c.Etats, r.EtatEchec)
		r.EtatApplique = false
	}
	st.log(gras(c.Nom)+" dépense "+strings.Join(r.Jet.Depenses, ", ")+" sur son test.", "etat")
	if err := st.trancherTest(); err != nil {
		return err
	}
	if r.Reussi && r.EtatEchec != "" {
		st.log(gras(c.Nom)+" évite finalement l'état "+strings.ToLower(r.EtatEchec)+".", "etat")
	}
	return nil
}
