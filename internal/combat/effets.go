package combat

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Tchyze/cof_dm/internal/fiches"
)

// Effets temporaires en combat (1.7.0). Sur un PJ relié à sa feuille, la feuille les porte : le
// combat en garde une copie (Feuille : vrai) que le serveur tient à jour, et ses valeurs (DEF,
// attaques…) viennent de la feuille, effets compris. Sur un autre combattant (PNJ, monstre, saisie
// libre), le combat les porte : leurs bonus s'ajoutent à ses valeurs à la pose et s'en retirent à
// la fin. Dans les deux cas, à la fin du tour du porteur, l'effet récurrent agit, puis la durée en
// rounds décompte (pour un PJ, sur sa feuille, par le serveur).

// EffetCombat : un effet actif sur un combattant.
type EffetCombat struct {
	fiches.EffetActif
	Feuille  bool     `json:"feuille,omitempty"`  // copie d'un effet de la feuille du PJ
	Attaques []string `json:"attaques,omitempty"` // les attaques que ses bonus ont changées (combat)
}

// effetsCombatMax : le plus d'effets que le combat porte sur un combattant.
const effetsCombatMax = 20

// CiblesCombat : ce qu'un effet porté par le combat peut changer. Une caractéristique n'y est pas :
// un PNJ ou un monstre n'en a que le modificateur ; le bonus se met sur ce qu'elle change.
var CiblesCombat = []string{"pv", "pm", "def", "init", "rd", "att", "att_c", "att_d", "att_m", "dm", "dm_c", "dm_d", "dm_m", "arme_att", "arme_dm"}

// GenresCombat : les durées d'un effet porté par le combat.
var GenresCombat = []string{"rounds", "combat", "main"}

// porteParFeuille : le combattant est un PJ de l'univers, dont la feuille porte les effets.
func (c *Combattant) porteParFeuille() bool {
	return c.Ref != nil && c.Ref.Kind == "pj" && c.Ref.ID != 0
}

// visees : les attaques du combattant que vise un bonus sur cible (nil : aucune attaque).
func (c *Combattant) visees(cible string, arme *fiches.ArmeVisee, parmi []string) []int {
	var out []int
	for i, a := range c.Attaques {
		if parmi != nil && !slices.Contains(parmi, a.Nom) {
			continue
		}
		var ok bool
		switch cible {
		case "att", "dm":
			ok = true
		case "att_c", "dm_c":
			ok = a.Type == "C"
		case "att_d", "dm_d":
			ok = a.Type == "D"
		case "att_m", "dm_m":
			ok = a.Type == "M"
		case "arme_att", "arme_dm":
			ok = arme != nil && a.Nom == arme.Nom
		}
		if ok {
			out = append(out, i)
		}
	}
	return out
}

var reTerme = regexp.MustCompile(`[+-][^+-]+`)

// ajouterDm ajoute v (signé) aux DM d'une formule ; retirerDm retire le terme qu'ajouterDm a mis,
// s'il y est encore (le MJ a pu réécrire la formule entre-temps).
func ajouterDm(f string, v int) string {
	if v == 0 {
		return f
	}
	if strings.TrimSpace(f) == "" {
		return strconv.Itoa(max(0, v))
	}
	return f + fmt.Sprintf("%+d", v)
}

func retirerDm(f string, v int) string {
	if v == 0 {
		return f
	}
	t := fmt.Sprintf("%+d", v)
	debut := reTerme.FindStringIndex(f)
	if debut == nil {
		return f
	}
	tete, termes := f[:debut[0]], reTerme.FindAllString(f[debut[0]:], -1)
	for i := len(termes) - 1; i >= 0; i-- {
		if termes[i] == t {
			return tete + strings.Join(slices.Delete(termes, i, i+1), "")
		}
	}
	return f
}

// appliquerEffet ajoute (sens 1) ou retire (sens -1) les bonus d'un effet porté par le combat. À
// la fin d'un bonus de PV ou de PM max, les valeurs actuelles sont plafonnées, jamais remontées.
func (c *Combattant) appliquerEffet(e *EffetCombat, sens int) {
	for _, b := range e.Bonus {
		v := b.Valeur * sens
		switch b.Cible {
		case "pv":
			c.PvMax = max(1, c.PvMax+v)
			c.Pv = min(c.Pv, c.PvMax)
		case "pm":
			c.PmMax = max(0, c.PmMax+v)
			c.Pm = min(c.Pm, c.PmMax)
		case "def":
			c.Defense += v
		case "init":
			c.Init += v
		case "rd":
			c.Rd += v
		default:
			var parmi []string
			if sens < 0 {
				parmi = e.Attaques
				if parmi == nil {
					parmi = []string{}
				}
			}
			for _, i := range c.visees(b.Cible, e.Arme, parmi) {
				a := &c.Attaques[i]
				if strings.HasPrefix(b.Cible, "dm") || b.Cible == "arme_dm" {
					if sens > 0 {
						a.Dm = ajouterDm(a.Dm, b.Valeur)
					} else {
						a.Dm = retirerDm(a.Dm, b.Valeur)
					}
				} else {
					a.Bonus += v
				}
				if sens > 0 && !slices.Contains(e.Attaques, a.Nom) {
					e.Attaques = append(e.Attaques, a.Nom)
				}
			}
		}
	}
}

// texteDuree : la durée d'un effet, en clair.
func texteDuree(e fiches.EffetActif) string {
	switch e.Duree.Genre {
	case "rounds":
		if e.Restant == 1 {
			return "1 round"
		}
		return fmt.Sprintf("%d rounds", e.Restant)
	case "combat":
		return "jusqu'à la fin du combat"
	case "main":
		return "jusqu'à ce que le MJ l'arrête"
	case "repos":
		return "jusqu'au repos"
	case "jour":
		return "jusqu'au Nouveau jour"
	}
	return ""
}

// texteEffet : ce que fait un effet, en clair (« DEF -2, retire 1d4 PV par tour »).
func texteEffet(e fiches.EffetActif) string { return e.TexteBonus() }

// poserEffet : le MJ pose un effet sur un combattant que le combat porte (pas un PJ relié à sa
// feuille). Le même effet (même origine) déjà là est remplacé : sa durée repart.
func (st *Etat) poserEffet(p Action) error {
	c, err := st.get(p.ID)
	if err != nil {
		return err
	}
	if c.porteParFeuille() {
		return ErrAction("Sur un PJ, l'effet se pose sur sa feuille : « Poser un effet » de sa fenêtre.")
	}
	if p.Pose == nil {
		return ErrAction("Décrivez l'effet : un bonus, un malus ou un effet récurrent.")
	}
	e := EffetCombat{EffetActif: *p.Pose}
	e.Origine = strings.TrimSpace(e.Origine)
	switch {
	case e.Origine == "" || len([]rune(e.Origine)) > 120:
		return ErrAction("Donnez l'origine de l'effet (120 caractères au plus).")
	case len(e.Bonus) == 0 && e.Recurrent == nil:
		return ErrAction("Cet effet ne change rien sur la durée : un bonus, un malus ou un effet récurrent est attendu.")
	case !slices.Contains(GenresCombat, e.Duree.Genre):
		return ErrAction("En combat, un effet dure des rounds, jusqu'à la fin du combat, ou jusqu'à ce que le MJ l'arrête.")
	case e.Duree.Genre == "rounds" && (e.Duree.Rounds < 1 || e.Duree.Rounds > 99):
		return ErrAction("Durée : de 1 à 99 rounds.")
	}
	for _, b := range e.Bonus {
		if !slices.Contains(CiblesCombat, b.Cible) {
			return ErrAction("Sur un PNJ ou un monstre, un bonus de caractéristique ne s'applique pas : mettez-le sur ce qu'elle change (attaque, DEF, DM…).")
		}
		if b.Valeur < -99 || b.Valeur > 99 {
			return ErrAction("Un bonus va de −99 à +99.")
		}
		if strings.HasPrefix(b.Cible, "arme_") && (e.Arme == nil || len(c.visees(b.Cible, e.Arme, nil)) == 0) {
			return ErrAction("Choisissez l'attaque de " + c.Nom + " que vise cet effet.")
		}
	}
	if r := e.Recurrent; r != nil {
		if _, err := lancerOuNombre(r.Formule); err != nil {
			return ErrAction("Effet récurrent : formule « " + r.Formule + " » illisible.")
		}
	}
	id := 1
	for i := 0; i < len(c.Effets); i++ {
		x := c.Effets[i]
		if !x.Feuille && x.Origine == e.Origine {
			st.finirEffet(c, i, "", false) // renouvelé : la pose le note
			i--
			continue
		}
		id = max(id, x.ID+1)
	}
	if len(c.Effets) >= effetsCombatMax {
		return ErrAction(fmt.Sprintf("%s porte déjà %d effets.", c.Nom, effetsCombatMax))
	}
	e.ID, e.Restant, e.Feuille, e.Attaques = id, 0, false, nil
	if e.Duree.Genre == "rounds" {
		e.Restant = e.Duree.Rounds
	}
	c.appliquerEffet(&e, 1)
	c.Effets = append(c.Effets, e)
	st.log(fmt.Sprintf("%s : %s (%s, %s).", gras(c.Nom), e.Origine, texteEffet(e.EffetActif), texteDuree(e.EffetActif)), "etat")
	return nil
}

// arreterEffet : le MJ arrête un effet porté par le combat.
func (st *Etat) arreterEffet(p Action) error {
	c, err := st.get(p.ID)
	if err != nil {
		return err
	}
	n := p.valeurInt()
	i := slices.IndexFunc(c.Effets, func(e EffetCombat) bool { return e.ID == n })
	if i < 0 {
		return ErrAction("Cet effet n'est plus actif.")
	}
	if c.Effets[i].Feuille {
		return ErrAction("Cet effet est porté par la feuille du PJ : arrêtez-le sur sa feuille.")
	}
	st.finirEffet(c, i, " (arrêté par le MJ)", true)
	return nil
}

// finirEffet retire l'effet i (porté par le combat) et ses bonus ; noter : au journal du combat.
func (st *Etat) finirEffet(c *Combattant, i int, pourquoi string, noter bool) {
	e := c.Effets[i]
	c.appliquerEffet(&e, -1)
	c.Effets = slices.Delete(c.Effets, i, i+1)
	if len(c.Effets) == 0 {
		c.Effets = nil
	}
	if noter {
		st.log(gras(c.Nom)+" n'est plus sous "+e.Origine+pourquoi+".", "etat")
	}
}

// effetsFinTour : à la fin du tour de c, ses effets récurrents agissent (dés lancés par le
// serveur), puis la durée des effets que le combat porte décompte.
func (st *Etat) effetsFinTour(c *Combattant) {
	for _, e := range slices.Clone(c.Effets) {
		r := e.Recurrent
		if r == nil {
			continue
		}
		res, err := lancerOuNombre(r.Formule)
		if err != nil {
			continue
		}
		n := res.Total
		if n <= 0 {
			continue
		}
		pourquoi := fmt.Sprintf("%s : %s (%s → %d)", gras(c.Nom), e.Origine, r.Formule, n)
		switch {
		case r.Cible == "pm":
			if c.PmMax <= 0 {
				continue
			}
			avant := c.Pm
			if r.Perte {
				c.Pm = max(0, c.Pm-n)
			} else {
				c.Pm = min(c.PmMax, c.Pm+n)
			}
			st.log(fmt.Sprintf("%s, PM %d → %d", pourquoi, avant, c.Pm), "")
		case r.Perte:
			src := st.source
			st.source = ""
			_ = st.modifierPv(c.ID, -n, pourquoi+", "+strconv.Itoa(n)+" DM")
			st.source = src
		default:
			_ = st.modifierPv(c.ID, n, "")
		}
	}
	for i := 0; i < len(c.Effets); i++ {
		e := &c.Effets[i]
		if e.Feuille || e.Duree.Genre != "rounds" {
			continue
		}
		if e.Restant--; e.Restant <= 0 {
			st.finirEffet(c, i, "", true)
			i--
		}
	}
}

// finEffetsCombat : à la fin du combat, les effets qu'il porte prennent fin (ceux d'un PJ, sur sa
// feuille, par le serveur).
func (st *Etat) finEffetsCombat() {
	for _, id := range st.Ordre {
		c := st.Cbts[id]
		for i := 0; i < len(c.Effets); i++ {
			if !c.Effets[i].Feuille {
				st.finirEffet(c, i, " (fin du combat)", true)
				i--
			}
		}
	}
}

// RafraichirPJ : la feuille du PJ pj vient de changer (effet posé, arrêté ou expiré, objet
// utilisé…) ; ses combattants en reprennent les valeurs (f, d'après la feuille, effets compris) et
// la copie des effets. avecPv : les PV, PM et PC aussi (sinon ils restent ceux du combat, plafonnés
// au nouveau maximum). Vrai si st change.
func (st *Etat) RafraichirPJ(pj int64, f FicheCombat, avecPv bool) bool {
	change := false
	for _, c := range st.Cbts {
		if !c.porteParFeuille() || c.Ref.ID != pj {
			continue
		}
		avant := fmt.Sprintf("%v", *c)
		pvMax := max(1, f.Pv)
		pmMax := max(0, f.PmMax, f.Pm)
		c.Init, c.Defense, c.PvMax, c.Rd, c.Crit, c.PmMax = f.Init, f.Defense, pvMax, f.Rd, f.Crit, pmMax
		c.Attaques = append([]fiches.Attaque{}, f.Attaques...)
		c.Carac = f.Carac
		if avecPv {
			c.Pv = pvMax
			if f.PvActuel != nil {
				c.Pv = *f.PvActuel
			}
			c.Pm, c.Pc = f.Pm, f.Pc
		}
		c.Pv = max(0, min(c.Pv, c.PvMax))
		c.Pm = max(0, min(c.Pm, c.PmMax))
		c.Effets = effetsDeFeuille(f.Effets)
		change = change || fmt.Sprintf("%v", *c) != avant
	}
	return change
}

// DecalerPJ : décale les PV et PM des combattants du PJ pj (un instantané de l'historique, quand
// la feuille a rendu ou retiré des PV hors du combat : « Annuler » ne les défait pas).
func (st *Etat) DecalerPJ(pj int64, pv, pm int) {
	for _, c := range st.Cbts {
		if c.porteParFeuille() && c.Ref.ID == pj {
			c.Pv = max(0, min(c.PvMax, c.Pv+pv))
			c.Pm = max(0, min(c.PmMax, c.Pm+pm))
		}
	}
}

// PvPJ : les PV et PM du premier combattant du PJ pj (ok : il se bat ici).
func (st *Etat) PvPJ(pj int64) (pv, pm int, ok bool) {
	for _, c := range st.Cbts {
		if c.porteParFeuille() && c.Ref.ID == pj {
			return c.Pv, c.Pm, true
		}
	}
	return 0, 0, false
}

func effetsDeFeuille(l []fiches.EffetActif) []EffetCombat {
	var out []EffetCombat
	for _, e := range l {
		out = append(out, EffetCombat{EffetActif: e, Feuille: true})
	}
	return out
}
