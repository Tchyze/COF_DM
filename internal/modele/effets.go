package modele

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Tchyze/cof_dm/internal/des"
)

// Effets d'un objet ou d'une capacité qu'on utilise (1.7.0) : ce qui se passe tout de suite (soin,
// PM rendus), un bonus ou un malus qui dure, un effet qui revient à chaque tour du porteur. Le MJ
// les décrit (fiche Objet, ligne d'inventaire, capacité de la bibliothèque) ; aucun chiffre du jeu
// n'est écrit ici, seulement la forme.

// Effet : la description d'un effet. Durée : exigée dès qu'il y a un bonus ou un effet récurrent.
type Effet struct {
	Immediat  []Immediat   `json:"immediat,omitempty"`
	Bonus     []BonusEffet `json:"bonus,omitempty"`
	Recurrent *Recurrent   `json:"recurrent,omitempty"`
	Duree     *DureeEffet  `json:"duree,omitempty"`
}

// Immediat : une ressource rendue (ou perdue), une valeur fixe ou une formule de dés.
type Immediat struct {
	Cible   string `json:"cible"`   // clé d'une ressource
	Formule string `json:"formule"` // « 5 », « 1d8+3 »
	Perte   bool   `json:"perte,omitempty"`
}

// Recurrent : une ressource rendue (ou perdue) à chaque tour du porteur, tant que l'effet dure.
type Recurrent = Immediat

// BonusEffet : un bonus (ou un malus) temporaire. Il vaut Valeur, × le rang atteint dans la voie si
// ParRang (capacité), + le niveau si Niveau, + le modificateur de Carac ; figé au moment où l'effet
// est posé.
type BonusEffet struct {
	Cible   string `json:"cible"`
	Valeur  int    `json:"valeur"`
	ParRang bool   `json:"par_rang,omitempty"`
	Niveau  bool   `json:"niveau,omitempty"`
	Carac   string `json:"carac,omitempty"`
	// Formule : remplace tout ce qui précède, pour une capacité du pack qu'ils ne savent pas dire.
	Formule string `json:"formule,omitempty"`
}

// DureeEffet : combien de temps dure un effet. Genre : rounds (Rounds rounds, en combat), combat
// (jusqu'à la fin du combat), repos (jusqu'au prochain repos : Repos, la clé d'un repos des règles,
// vide pour n'importe lequel), jour (jusqu'au Nouveau jour), main (jusqu'à ce que le MJ l'arrête).
type DureeEffet struct {
	Genre  string `json:"genre"`
	Rounds int    `json:"rounds,omitempty"`
	Repos  string `json:"repos,omitempty"`
}

// Les genres de durée.
var GenresDuree = []string{"rounds", "combat", "repos", "jour", "main"}

// Une cible désigne une valeur de la feuille par la clé que lui donne le pack système. Ce paquet n'en
// vérifie que la forme, car il ne connaît pas l'univers : la couche serveur dit si le pack la connaît.
//
// Bonus d'un objet porté : une caractéristique (carac.x), une valeur dérivée (v.x), une compétence
// (comp.x), un champ nombre (champ.x), un groupe déclaré par le pack (groupe.x) ou le maximum d'une
// ressource (ressource.x.max), ou une résistance (resiste.type.mode, sa valeur étant celle du bonus). Un effet temporaire vise aussi les dégâts (degats : tous ; degats.x :
// ceux d'un type d'attaque) et l'arme choisie au moment de l'utilisation (arme.attaque, arme.degats).
var (
	reCle        = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
	reCibleBonus = regexp.MustCompile(`^(?:crit|(?:carac|v|comp|champ|groupe)\.[a-z][a-z0-9_]{0,39}|ressource\.[a-z][a-z0-9_]{0,39}\.max|resiste\.[a-z][a-z0-9_]{0,39}\.[a-z][a-z0-9_]{0,39})$`)
	reCibleEffet = regexp.MustCompile(`^(?:degats(?:\.[a-z][a-z0-9_]{0,39})?|arme\.(?:attaque|degats))$`)
)

// CleValide : s a la forme d'une clé de pack.
func CleValide(s string) bool { return reCle.MatchString(s) }

// CibleBonus : s a la forme d'une cible de bonus permanent.
func CibleBonus(s string) bool { return reCibleBonus.MatchString(s) }

// CibleEffet : s a la forme d'une cible d'effet temporaire.
func CibleEffet(s string) bool { return CibleBonus(s) || reCibleEffet.MatchString(s) }

const formeCible = "carac.x, v.x, comp.x, champ.x, groupe.x, ressource.x.max, resiste.type.mode ou crit"

// formuleBonusMax : la longueur d'une formule de bonus (en octets), avant sa compilation.
const formuleBonusMax = 1200

// Consommations d'un objet : un exemplaire en moins, une charge en moins, ou rien.
var Consommations = []string{"exemplaire", "charges", "illimite"}

// UtilisationObjet : ce que fait un objet quand on l'utilise, et ce qu'il en coûte.
type UtilisationObjet struct {
	Effet   *Effet   `json:"effet,omitempty"`
	Conso   string   `json:"conso"` // exemplaire (défaut), charges, illimite
	Charges *Charges `json:"charges,omitempty"`
}

// Charges : les charges d'un objet. Recharge : jamais (vide), jour (Nouveau jour), repos (n'importe
// quel repos) ou repos:<clé> (un repos des règles). À 0 sans recharge, l'objet quitte l'inventaire,
// sauf Vide : il reste, vide.
type Charges struct {
	Restantes int    `json:"restantes"`
	Max       int    `json:"max"`
	Recharge  string `json:"recharge,omitempty"`
	Vide      bool   `json:"vide,omitempty"`
}

// ChargesMax : le plus de charges qu'un objet peut avoir.
const ChargesMax = 999

var reValeurFixe = regexp.MustCompile(`^\d{1,4}$`)

var reCleRepos = regexp.MustCompile(`^[^\x00-\x1f]{1,60}$`)

// entierDe : un nombre entier de JSON (nil : 0), dans [min, max].
func entierDe(x any, min, max int) (int, bool) {
	if x == nil {
		return 0, true
	}
	n, err := nombre(x)
	return int(n), err == nil && n == math.Trunc(n) && n >= float64(min) && n <= float64(max)
}

// formuleEffet : une valeur fixe ou une formule de dés, écrite proprement.
func formuleEffet(v any) (string, error) {
	var s string
	switch x := v.(type) {
	case string:
		s = strings.TrimSpace(x)
	case float64:
		s = strconv.FormatFloat(x, 'f', -1, 64)
	case int:
		s = strconv.Itoa(x)
	}
	if s == "" || strings.HasPrefix(s, "-") {
		return "", fmt.Errorf("formule : une valeur positive ou des dés, comme 5 ou 1d8+3")
	}
	if reValeurFixe.MatchString(s) { // une valeur fixe, sans dé
		n, _ := strconv.Atoi(s)
		return strconv.Itoa(n), nil
	}
	if err := des.Syntaxe(s); err != nil { // un dé du pack ne se vérifie que par le pack
		return "", fmt.Errorf("formule « %s » : %v", s, err)
	}
	return strings.ToLower(strings.Join(strings.Fields(s), "")), nil
}

func immediat(v any) (Immediat, error) {
	m, _ := v.(map[string]any)
	var x Immediat
	x.Cible, _ = m["cible"].(string)
	if !CleValide(x.Cible) {
		return x, fmt.Errorf("cible : la clé d'une ressource")
	}
	f, err := formuleEffet(m["formule"])
	if err != nil {
		return x, err
	}
	x.Formule = f
	x.Perte, _ = m["perte"].(bool)
	return x, nil
}

// NormaliserEffet valide la description d'un effet (nil : aucun effet).
func NormaliserEffet(v any) (*Effet, error) {
	if v == nil {
		return nil, nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf(`effet attendu : {"immediat":[{"cible":"pv","formule":"1d8+3"}],"bonus":[{"cible":"v.defense","valeur":2}],"duree":{"genre":"repos"}}`)
	}
	e := &Effet{}
	imm, _ := m["immediat"].([]any)
	if len(imm) > 4 {
		return nil, fmt.Errorf("effet immédiat : quatre au plus")
	}
	for _, x := range imm {
		i, err := immediat(x)
		if err != nil {
			return nil, fmt.Errorf("effet immédiat : %v", err)
		}
		e.Immediat = append(e.Immediat, i)
	}
	bonus, _ := m["bonus"].([]any)
	if len(bonus) > 10 {
		return nil, fmt.Errorf("effet : dix bonus au plus")
	}
	for _, x := range bonus {
		b, _ := x.(map[string]any)
		var y BonusEffet
		y.Cible, _ = b["cible"].(string)
		n, ok := entierDe(b["valeur"], -20, 20)
		if !ok || !CibleEffet(y.Cible) {
			return nil, fmt.Errorf("bonus : de -20 à +20 sur %s, degats, degats.x, arme.attaque ou arme.degats", formeCible)
		}
		if y.Formule, _ = b["formule"].(string); y.Formule != "" {
			if len(y.Formule) > formuleBonusMax {
				return nil, fmt.Errorf("bonus : formule trop longue")
			}
			e.Bonus = append(e.Bonus, BonusEffet{Cible: y.Cible, Formule: y.Formule})
			continue
		}
		y.Valeur = n
		y.ParRang, _ = b["par_rang"].(bool)
		y.Niveau, _ = b["niveau"].(bool)
		y.Carac, _ = b["carac"].(string)
		if y.Carac != "" && !CleValide(y.Carac) {
			return nil, fmt.Errorf("bonus : la clé d'une caractéristique")
		}
		// une résistance à 0 compte : son mode ne lit pas toujours la valeur
		if _, _, resiste := CibleResistance(y.Cible); !resiste && y.Valeur == 0 && !y.Niveau && y.Carac == "" {
			continue
		}
		e.Bonus = append(e.Bonus, y)
	}
	if r, ok := m["recurrent"].(map[string]any); ok {
		x, err := immediat(r)
		if err != nil {
			return nil, fmt.Errorf("effet récurrent : %v", err)
		}
		e.Recurrent = &x
	}
	if d, ok := m["duree"].(map[string]any); ok {
		x := DureeEffet{}
		x.Genre, _ = d["genre"].(string)
		if !slices.Contains(GenresDuree, x.Genre) {
			return nil, fmt.Errorf("durée : %s", strings.Join(GenresDuree, ", "))
		}
		switch x.Genre {
		case "rounds":
			n, ok := entierDe(d["rounds"], 1, 999)
			if !ok || n < 1 {
				return nil, fmt.Errorf("durée : de 1 à 999 rounds")
			}
			x.Rounds = n
		case "repos":
			x.Repos, _ = d["repos"].(string)
			if x.Repos != "" && !reCleRepos.MatchString(x.Repos) {
				return nil, fmt.Errorf("durée : clé de repos illisible")
			}
		}
		e.Duree = &x
	}
	if (len(e.Bonus) > 0 || e.Recurrent != nil) && e.Duree == nil {
		return nil, fmt.Errorf("effet : une durée est attendue pour un bonus ou un effet récurrent")
	}
	if len(e.Bonus) == 0 && e.Recurrent == nil {
		e.Duree = nil // un effet seulement immédiat ne dure pas
	}
	if len(e.Immediat) == 0 && e.Duree == nil {
		return nil, nil
	}
	return e, nil
}

// ValiderEffet valide un effet déjà décodé (bibliothèque, inventaire), en le récrivant proprement.
func ValiderEffet(e *Effet) (*Effet, error) {
	if e == nil {
		return nil, nil
	}
	return NormaliserEffet(versCarte(e))
}

// NormaliserUtilisation valide ce que fait un objet quand on l'utilise (nil : rien).
func NormaliserUtilisation(v any) (*UtilisationObjet, error) {
	if v == nil {
		return nil, nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf(`utilisation attendue : {"effet":{…},"conso":"charges","charges":{"restantes":3,"max":5,"recharge":"jour"}}`)
	}
	u := &UtilisationObjet{Conso: "exemplaire"}
	var err error
	if u.Effet, err = NormaliserEffet(m["effet"]); err != nil {
		return nil, err
	}
	if c, _ := m["conso"].(string); c != "" {
		if !slices.Contains(Consommations, c) {
			return nil, fmt.Errorf("consommation : %s", strings.Join(Consommations, ", "))
		}
		u.Conso = c
	}
	if u.Conso == "charges" {
		c, ok := m["charges"].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("charges attendues : restantes, max")
		}
		x := Charges{}
		mx, okM := entierDe(c["max"], 1, ChargesMax)
		r, okR := entierDe(c["restantes"], 0, ChargesMax)
		if !okM || !okR || mx < 1 || r > mx {
			return nil, fmt.Errorf("charges : de 1 à %d au plus, restantes entre 0 et le maximum", ChargesMax)
		}
		x.Max, x.Restantes = mx, r
		x.Recharge, _ = c["recharge"].(string)
		if x.Recharge != "" && x.Recharge != "jour" && x.Recharge != "repos" &&
			!(strings.HasPrefix(x.Recharge, "repos:") && reCleRepos.MatchString(strings.TrimPrefix(x.Recharge, "repos:"))) {
			return nil, fmt.Errorf("recharge : jour, repos ou repos:<clé> (vide : jamais)")
		}
		x.Vide, _ = c["vide"].(bool)
		u.Charges = &x
	}
	if u.Effet == nil && u.Conso == "exemplaire" {
		return nil, nil // rien à utiliser
	}
	return u, nil
}

// ValiderUtilisation valide une utilisation déjà décodée (ligne d'inventaire).
func ValiderUtilisation(u *UtilisationObjet) (*UtilisationObjet, error) {
	if u == nil {
		return nil, nil
	}
	return NormaliserUtilisation(versCarte(u))
}

var reCharges = regexp.MustCompile(`^\s*(\d{1,3})\s*(?:/|sur)\s*(\d{1,3})\s*$`)
var reChargesSeul = regexp.MustCompile(`^\s*(\d{1,3})\s*$`)

// LireCharges reprend un ancien texte de charges (« 3 / 5 », « 3/5 », « 4 ») ; ok : false s'il ne
// se lit pas.
func LireCharges(texte string) (Charges, bool) {
	if m := reCharges.FindStringSubmatch(texte); m != nil {
		r, _ := strconv.Atoi(m[1])
		mx, _ := strconv.Atoi(m[2])
		if mx >= 1 && r <= mx {
			return Charges{Restantes: r, Max: mx}, true
		}
		return Charges{}, false
	}
	if m := reChargesSeul.FindStringSubmatch(texte); m != nil {
		n, _ := strconv.Atoi(m[1])
		if n >= 1 {
			return Charges{Restantes: n, Max: n}, true
		}
	}
	return Charges{}, false
}

// versCarte : une valeur déjà décodée, remise sous la forme de JSON lu (pour la revalider).
func versCarte(v any) any {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var m any
	_ = json.Unmarshal(b, &m)
	return m
}

// Noms rend le nom d'une cible (ou d'une ressource) en clair ; le pack le donne.
type Noms func(cible string) string

// NomSans : le nom d'une cible sans pack pour la nommer, tiré de sa clé.
func NomSans(c string) string {
	switch c {
	case "degats", "arme.degats":
		return "DM"
	case "arme.attaque":
		return "ATK"
	case "crit":
		return "Critique sur"
	}
	if r, ok := strings.CutPrefix(c, "ressource."); ok {
		return strings.ToUpper(strings.TrimSuffix(r, ".max")) + " max"
	}
	if type_, mode, ok := CibleResistance(c); ok {
		return strings.ToUpper(strings.ReplaceAll(mode+" ("+type_+")", "_", " "))
	}
	genre, cle, ok := strings.Cut(c, ".")
	if !ok {
		cle = c
	}
	cle = strings.ToUpper(strings.ReplaceAll(cle, "_", " "))
	if genre == "degats" {
		return "DM " + strings.ToLower(cle)
	}
	return cle
}

func (n Noms) de(c string) string {
	if n == nil {
		return NomSans(c)
	}
	return n(c)
}

// Texte : un effet en clair, sans le nom des repos (« rend 1d8+3 PV ; FOR +2, jusqu'au prochain
// repos »).
func (e *Effet) Texte(noms Noms) string {
	if e == nil {
		return ""
	}
	var l []string
	sens := func(i Immediat) string {
		if i.Perte {
			return "retire " + i.Formule + " " + noms.de(i.Cible)
		}
		return "rend " + i.Formule + " " + noms.de(i.Cible)
	}
	for _, i := range e.Immediat {
		l = append(l, sens(i))
	}
	var b []string
	for _, x := range e.Bonus {
		nom := noms.de(x.Cible)
		if strings.HasPrefix(x.Cible, "arme.") {
			nom += " de l'arme choisie"
		}
		if x.Formule != "" {
			b = append(b, nom+" + ("+x.Formule+")")
			continue
		}
		v := fmt.Sprintf("%s %+d", nom, x.Valeur)
		if _, _, resiste := CibleResistance(x.Cible); resiste && x.Valeur == 0 {
			v = nom
		}
		if x.ParRang {
			v += " × rang"
		}
		if x.Niveau {
			v += " + niveau"
		}
		if x.Carac != "" {
			v += " + mod. " + noms.de("carac."+x.Carac)
		}
		b = append(b, v)
	}
	if e.Recurrent != nil {
		b = append(b, sens(*e.Recurrent)+" à chaque tour")
	}
	if len(b) > 0 && e.Duree != nil {
		l = append(l, strings.Join(b, ", ")+", "+e.Duree.Texte())
	}
	return strings.Join(l, " ; ")
}

// Texte : une durée en clair (« 3 rounds », « jusqu'au prochain repos »).
func (d DureeEffet) Texte() string {
	switch d.Genre {
	case "rounds":
		return fmt.Sprintf("%d round%s", d.Rounds, map[bool]string{true: "s"}[d.Rounds > 1])
	case "combat":
		return "jusqu'à la fin du combat"
	case "repos":
		if d.Repos != "" {
			return "jusqu'au repos « " + d.Repos + " »"
		}
		return "jusqu'au prochain repos"
	case "jour":
		return "jusqu'au Nouveau jour"
	}
	return "jusqu'à ce que le MJ l'arrête"
}

// Texte : la consommation d'un objet en clair (« charges : 2 / 5, rechargées au Nouveau jour »).
func (u *UtilisationObjet) Texte(noms Noms) string {
	if u == nil {
		return ""
	}
	conso := map[string]string{"exemplaire": "un exemplaire par utilisation", "illimite": "sans limite"}[u.Conso]
	if c := u.Charges; u.Conso == "charges" && c != nil {
		conso = fmt.Sprintf("charges : %d / %d", c.Restantes, c.Max)
		switch {
		case c.Recharge == "jour":
			conso += ", rechargées au Nouveau jour"
		case c.Recharge == "repos":
			conso += ", rechargées au repos"
		case strings.HasPrefix(c.Recharge, "repos:"):
			conso += ", rechargées au repos « " + strings.TrimPrefix(c.Recharge, "repos:") + " »"
		case c.Vide:
			conso += ", reste vide à la fin"
		}
	}
	if t := u.Effet.Texte(noms); t != "" {
		return t + " (" + conso + ")"
	}
	return conso
}
