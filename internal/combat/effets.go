package combat

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/modele"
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
	// Ecarts : ce que ses bonus ont vraiment changé aux valeurs bornées (maximum d'une ressource, champ
	// qui a un minimum), retiré tel quel à la fin
	Ecarts map[string]int `json:"ecarts,omitempty"`
}

// effetsCombatMax : le plus d'effets que le combat porte sur un combattant.
const effetsCombatMax = 20

// GenresCombat : les durées d'un effet porté par le combat.
var GenresCombat = []string{"rounds", "combat", "main"}

// PorteParFeuille : le combattant est un PJ de l'univers, dont la feuille porte les effets.
func (c *Combattant) PorteParFeuille() bool {
	return c.Ref != nil && c.Ref.Kind == "pj" && c.Ref.ID != 0
}

func (c *Combattant) porteParFeuille() bool { return c.PorteParFeuille() }

// Noter ajoute une ligne au journal du combat (une action que le serveur a faite sur une feuille).
func (st *Etat) Noter(texte string) { st.log(texte, "etat") }

// visees : les attaques du combattant que vise un bonus sur cible (nil : aucune attaque).
func (rg *Regles) visees(c *Combattant, cible string, arme *fiches.ArmeVisee, parmi []string) []int {
	var out []int
	for i, a := range c.Attaques {
		if parmi != nil && !slices.Contains(parmi, a.Nom) {
			continue
		}
		var ok bool
		switch {
		case cible == "degats":
			ok = true
		case surArme(cible):
			ok = arme != nil && a.Nom == arme.Nom
		case surDegats(cible):
			ok = "degats."+a.Type == cible
		default:
			ok = rg.viseAttaque(a.Type, cible)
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
// la fin d'un bonus au maximum d'une ressource, sa valeur actuelle est plafonnée, jamais remontée.
func (st *Etat) appliquerEffet(c *Combattant, e *EffetCombat, sens int) {
	// borné à la pose ; retiré tel qu'il a été appliqué
	borner := func(cible string, val, v, plancher int) int {
		if sens > 0 {
			n := max(plancher, val+v) - val
			if e.Ecarts == nil {
				e.Ecarts = map[string]int{}
			}
			e.Ecarts[cible] += n
			return val + n
		}
		n, ok := e.Ecarts[cible]
		if !ok {
			n = v
		}
		delete(e.Ecarts, cible)
		return max(plancher, val-n)
	}
	for _, b := range e.Bonus {
		cibles, _ := st.rg.ciblesDe(b)
		for _, k := range cibles {
			if r, ok := strings.CutPrefix(k, "ressource."); ok {
				r = strings.TrimSuffix(r, ".max")
				x, bas := st.compteur(c, r), 0
				if r == st.rg.vie {
					bas = 1
				}
				x.Max = borner(k, x.Max, b.Valeur, bas)
				st.poserCompteur(c, r, x)
				continue
			}
			if slices.Contains(st.rg.valeurs, k) {
				if c.Valeurs == nil {
					c.Valeurs = map[string]int{}
				}
				if bas, ok := st.rg.plancher(k); ok {
					c.Valeurs[k] = borner(k, c.Valeurs[k], b.Valeur, bas)
				} else {
					c.Valeurs[k] += b.Valeur * sens
				}
			}
			var parmi []string
			if sens < 0 {
				parmi = append([]string{}, e.Attaques...)
			}
			for _, i := range st.rg.visees(c, k, e.Arme, parmi) {
				a := &c.Attaques[i]
				switch {
				case surDegats(k) && sens > 0:
					if strings.TrimSpace(a.Dm) == "" {
						continue // pas de formule : rien à quoi ajouter un terme
					}
					a.Dm = ajouterDm(a.Dm, b.Valeur)
				case surDegats(k):
					a.Dm = retirerDm(a.Dm, b.Valeur)
				case surArme(k):
					a.Bonus += b.Valeur * sens
				default:
					a.Bonus += st.ecartAttaque(c, a.Type, []bonusEtat{{cible: k, n: b.Valeur * sens}})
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
// feuille). Le même effet (même origine, même arme) déjà là est remplacé : sa durée repart.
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
	case e.Duree.Genre == "rounds" && (e.Duree.Rounds < 1 || e.Duree.Rounds > 999):
		return ErrAction("Durée : de 1 à 999 rounds.")
	}
	for _, b := range e.Bonus {
		cibles, ok := st.rg.ciblesDe(b)
		if !ok {
			return ErrAction("Sur un PNJ ou un monstre, ce bonus ne s'applique pas : mettez-le sur ce qu'il change en combat (attaque, défense, dégâts…).")
		}
		if b.Valeur < -99 || b.Valeur > 99 {
			return ErrAction("Un bonus va de −99 à +99.")
		}
		if surArme(cibles[0]) && (e.Arme == nil || len(st.rg.visees(c, cibles[0], e.Arme, nil)) == 0) {
			return ErrAction("Choisissez l'attaque de " + c.Nom + " que vise cet effet.")
		}
	}
	if r := e.Recurrent; r != nil {
		if !st.rg.suivie(r.Cible) {
			return ErrAction("En combat, un effet récurrent rend ou retire une ressource que le combat suit.")
		}
		if _, err := lancerOuNombre(st.rg.jeu(), r.Formule); err != nil {
			return ErrAction("Effet récurrent : formule « " + r.Formule + " » illisible.")
		}
	}
	e.Bonus = slices.Clone(e.Bonus)
	for i, b := range e.Bonus {
		if _, _, ok := modele.CibleResistance(b.Cible); ok && b.Nom == "" {
			e.Bonus[i].Nom = st.rg.Pack.NomCible(b.Cible)
		}
	}
	id := 1
	for i := 0; i < len(c.Effets); i++ {
		x := c.Effets[i]
		if !x.Feuille && x.Origine == e.Origine && nomArme(x.Arme) == nomArme(e.Arme) {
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
	st.appliquerEffet(c, &e, 1)
	c.Effets = append(c.Effets, e)
	st.log(fmt.Sprintf("%s : %s (%s, %s).", gras(c.Nom), e.Origine, texteEffet(e.EffetActif), texteDuree(e.EffetActif)), "etat")
	return nil
}

func nomArme(a *fiches.ArmeVisee) string {
	if a == nil {
		return ""
	}
	return a.Nom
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
	st.appliquerEffet(c, &e, -1)
	c.Effets = slices.Delete(c.Effets, i, i+1)
	if len(c.Effets) == 0 {
		c.Effets = nil
	}
	if noter {
		st.log(gras(c.Nom)+" n'est plus sous "+e.Origine+pourquoi+".", "etat")
	}
}

// JetAttendu : le jet d'un effet récurrent que le MJ saisit (dés virtuels coupés).
type JetAttendu struct {
	ID      int    `json:"id"`
	Cbt     string `json:"cbt"`     // le porteur
	Origine string `json:"origine"` // l'effet
	Formule string `json:"formule"`
	Cible   string `json:"cible"` // la ressource
	Perte   bool   `json:"perte"`
}

// effetsFinTour : à la fin du tour de c, ses effets récurrents agissent (dés lancés par le
// serveur, ou jet à saisir quand les dés virtuels sont coupés ; une valeur fixe s'applique
// seule), puis la durée des effets que le combat porte décompte.
func (st *Etat) effetsFinTour(c *Combattant) {
	for _, e := range slices.Clone(c.Effets) {
		r := e.Recurrent
		if r == nil {
			continue
		}
		if _, err := strconv.Atoi(strings.TrimSpace(r.Formule)); err != nil && st.saisie {
			st.JetsN++ // un numéro jamais repris : un écran en retard ne saisit pas un autre jet
			st.Jets = append(st.Jets, JetAttendu{ID: st.JetsN, Cbt: c.ID, Origine: e.Origine, Formule: r.Formule, Cible: r.Cible, Perte: r.Perte})
			st.log(fmt.Sprintf("%s : %s (%s), jet à saisir.", gras(c.Nom), e.Origine, r.Formule), "etat")
			continue
		}
		res, err := lancerOuNombre(st.rg.jeu(), r.Formule)
		if err != nil {
			continue
		}
		st.appliquerRecurrent(c, e.Origine, *r, res.Total, r.Formule)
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

// appliquerRecurrent : l'effet récurrent origine de c agit avec le total n (formule : pour le
// journal).
func (st *Etat) appliquerRecurrent(c *Combattant, origine string, r modele.Recurrent, n int, formule string) {
	if n <= 0 {
		return
	}
	if !st.rg.suivie(r.Cible) {
		return // le combat ne suit pas cette ressource : elle attend sur la feuille
	}
	pourquoi := fmt.Sprintf("%s : %s (%s → %d)", gras(c.Nom), origine, formule, n)
	switch {
	case r.Cible != st.rg.vie:
		k := st.compteur(c, r.Cible)
		if k.Max <= 0 {
			return
		}
		avant := k.Actuel
		if r.Perte {
			n = -n
		}
		k.Actuel += n
		st.poserCompteur(c, r.Cible, k)
		st.log(fmt.Sprintf("%s, %s %d → %d", pourquoi, st.rg.nomRessource(r.Cible), avant, c.Ressources[r.Cible].Actuel), "")
	case r.Perte:
		src := st.source
		st.source = ""
		_ = st.modifierPv(c.ID, -n, pourquoi+", "+strconv.Itoa(n)+" DM")
		st.source = src
	case c.Pv <= 0 && c.Camp != "pj":
		// un adversaire ou un allié hors de combat ne se relève pas seul
	default:
		_ = st.modifierPv(c.ID, n, pourquoi)
	}
}

// jetRecurrent : le MJ saisit le jet attendu (cle : son numéro ; valeur : le total, 0 à 999).
func (st *Etat) jetRecurrent(p Action) error {
	n, err := strconv.Atoi(p.Cle)
	i := slices.IndexFunc(st.Jets, func(j JetAttendu) bool { return j.ID == n })
	if err != nil || i < 0 {
		return ErrAction("Ce jet n'est plus attendu.")
	}
	v := p.valeurInt()
	if v < 0 || v > 999 {
		return ErrAction("Le jet va de 0 à 999.")
	}
	j := st.Jets[i]
	st.Jets = slices.Delete(st.Jets, i, i+1)
	if len(st.Jets) == 0 {
		st.Jets = nil
	}
	c := st.Cbts[j.Cbt]
	if c == nil {
		return nil // le porteur a quitté le combat
	}
	st.appliquerRecurrent(c, j.Origine, modele.Recurrent{Cible: j.Cible, Formule: j.Formule, Perte: j.Perte}, v, j.Formule)
	return nil
}

// finEffetsCombat : à la fin du combat, les effets qu'il porte prennent fin (ceux d'un PJ, sur sa
// feuille, par le serveur).
func (st *Etat) finEffetsCombat() {
	st.Jets = nil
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

// RafraichirPJ : les effets de la feuille du PJ pj ont changé (posé, arrêté, expiré…) ; avant et
// apres : ses valeurs de combat d'après la feuille avec l'ancienne copie de ses effets, puis avec
// les nouveaux. Ses combattants prennent l'écart (une valeur que le MJ a changée en combat le
// garde) et la nouvelle copie des effets. avecPv : les ressources de la feuille aussi (sinon ils
// restent ceux du combat, plafonnés au nouveau maximum). Vrai si st change.
func (st *Etat) RafraichirPJ(pj int64, avant, apres FicheCombat, avecPv bool) bool {
	change := false
	for _, c := range st.Cbts {
		if !c.porteParFeuille() || c.Ref.ID != pj {
			continue
		}
		etait := fmt.Sprintf("%v", *c)
		c.PvMax = max(1, c.PvMax+apres.Pv-avant.Pv)
		c.Valeurs, c.Ressources = maps.Clone(c.Valeurs), maps.Clone(c.Ressources) // peut-être partagées avec la fiche
		if c.Valeurs == nil {
			c.Valeurs = map[string]int{}
		}
		if c.Ressources == nil {
			c.Ressources = map[string]Compteur{}
		}
		connues := c.completer(apres) // déjà avec les effets de sa feuille
		for k, v := range apres.Valeurs {
			if d := v - avant.Valeurs[k]; d != 0 && !slices.Contains(connues, k) {
				c.Valeurs[k] += d
				if bas, ok := st.rg.plancher(k); ok {
					c.Valeurs[k] = max(bas, c.Valeurs[k])
				}
			}
		}
		for k := range avant.Valeurs {
			if _, ok := apres.Valeurs[k]; !ok {
				delete(c.Valeurs, k) // sa condition (« si ») n'est plus remplie
			}
		}
		c.Textes = maps.Clone(apres.Textes)
		c.Resistances = slices.Clone(apres.Resistances)
		ressources := map[string]Compteur{}
		for k, x := range c.Ressources {
			if slices.Contains(connues, "ressource."+k+".max") || c.Inconnue("ressource."+k+".max") {
				ressources[k] = x
				continue
			}
			x.Max = max(0, x.Max+apres.Ressources[k].Max-avant.Ressources[k].Max)
			if avecPv {
				x.Actuel = apres.Ressources[k].Actuel
			}
			ressources[k] = x.borner()
		}
		for k, x := range apres.Ressources {
			if _, ok := c.Ressources[k]; !ok {
				ressources[k] = x.borner()
			}
		}
		c.Ressources = ressources
		for i, ap := range apres.Attaques {
			k, m := memeAttaque(avant.Attaques, apres.Attaques, i), memeAttaque(c.Attaques, apres.Attaques, i)
			if k < 0 || m < 0 || slices.Contains(connues, "attaque."+ap.Type) {
				continue
			}
			av, a := avant.Attaques[k], &c.Attaques[m]
			a.Bonus += ap.Bonus - av.Bonus
			if ap.TypeDegats != av.TypeDegats && a.TypeDegats == av.TypeDegats {
				a.TypeDegats = ap.TypeDegats
			}
			if !slices.Equal(ap.Parts, av.Parts) && slices.Equal(a.Parts, av.Parts) {
				a.Parts = ap.Parts
			}
			if !maps.Equal(ap.Tables, av.Tables) && maps.Equal(a.Tables, av.Tables) {
				a.Tables = ap.Tables
			}
			if ap.Dm != av.Dm && a.Dm == av.Dm {
				a.Dm = ap.Dm // réécrite par le MJ en combat : gardée
			}
		}
		if avecPv {
			c.Pv = c.PvMax
			if apres.PvActuel != nil {
				c.Pv = *apres.PvActuel
			}
		}
		c.Pv = max(0, min(c.Pv, c.PvMax))
		c.Effets = effetsDeFeuille(apres.Effets)
		change = change || fmt.Sprintf("%v", *c) != etait
	}
	return change
}

// EffetsPJ : la copie des effets de la feuille du PJ pj dans ce combat (ok : il s'y bat).
func (st *Etat) EffetsPJ(pj int64) (l []fiches.EffetActif, ok bool) {
	for _, c := range st.Cbts {
		if c.porteParFeuille() && c.Ref.ID == pj {
			for _, e := range c.Effets {
				if e.Feuille {
					l = append(l, e.EffetActif)
				}
			}
			return l, true
		}
	}
	return nil, false
}

// DecalerPJ : décale les ressources (la vie comprise, par clé du pack) des combattants du PJ pj : un
// instantané de l'historique, quand la feuille en a rendu ou retiré hors du combat (« Annuler » ne le
// défait pas).
func (st *Etat) DecalerPJ(pj int64, ecarts map[string]int) {
	for _, c := range st.Cbts {
		if !c.porteParFeuille() || c.Ref.ID != pj {
			continue
		}
		for k, n := range ecarts {
			if !st.rg.suivie(k) || n == 0 {
				continue
			}
			x := st.compteur(c, k)
			x.Actuel += n
			st.poserCompteur(c, k, x)
		}
	}
}

// RessourcesPJ : les ressources du premier combattant du PJ pj, la vie comprise (ok : il se bat ici).
func (st *Etat) RessourcesPJ(pj int64) (l map[string]int, ok bool) {
	for _, c := range st.Cbts {
		if c.porteParFeuille() && c.Ref.ID == pj {
			l = map[string]int{}
			for k, x := range c.Ressources {
				l[k] = x.Actuel
			}
			if st.rg.vie != "" {
				l[st.rg.vie] = c.Pv
			}
			return l, true
		}
	}
	return nil, false
}

// PJASaisir : le combattant du PJ pj attend ce qui manque à sa feuille.
func (st *Etat) PJASaisir(pj int64) bool {
	for _, c := range st.Cbts {
		if c.porteParFeuille() && c.Ref.ID == pj && len(c.Inconnues) > 0 {
			return true
		}
	}
	return false
}

func effetsDeFeuille(l []fiches.EffetActif) []EffetCombat {
	var out []EffetCombat
	for _, e := range l {
		out = append(out, EffetCombat{EffetActif: e, Feuille: true})
	}
	return out
}

// Entier : la valeur de l'action, en nombre entier (l'identifiant d'un effet à arrêter).
func (p Action) Entier() int { return p.valeurInt() }

// memeAttaque : la place dans l de l'attaque n°i de source : le même nom et le même objet, au même rang
// parmi ses homonymes ; à défaut, le premier de ce nom. -1 : aucune.
func memeAttaque(l, source []fiches.Attaque, i int) int {
	a, rang := source[i], 0
	meme := func(x fiches.Attaque) bool { return x.Nom == a.Nom && x.Objet == a.Objet }
	for _, x := range source[:i] {
		if meme(x) {
			rang++
		}
	}
	for j, x := range l {
		if meme(x) {
			if rang == 0 {
				return j
			}
			rang--
		}
	}
	return slices.IndexFunc(l, func(x fiches.Attaque) bool { return x.Nom == a.Nom })
}
