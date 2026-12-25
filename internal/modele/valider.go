package modele

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Probleme décrit une valeur refusée.
type Probleme struct {
	Champ string `json:"champ"`
	Msg   string `json:"message"`
}

// ErrChamps regroupe les problèmes de validation d'une fiche.
type ErrChamps []Probleme

func (e ErrChamps) Error() string {
	var p []string
	for _, x := range e {
		if x.Champ != "" {
			p = append(p, x.Champ+" : "+x.Msg)
		} else {
			p = append(p, x.Msg)
		}
	}
	return strings.Join(p, " ; ")
}

// Fiches donne à la validation l'accès aux fiches existantes (pour les champs Ref).
type Fiches interface {
	TypeDeFiche(id int64) (string, bool)
}

// Adversaire d'une rencontre : un monstre du bestiaire de l'univers.
type Adversaire struct {
	Monstre int64  `json:"monstre"`
	Nom     string `json:"nom"`
	Qte     int    `json:"qte"`
	Camp    string `json:"camp"` // ennemi ou allie
}

// Pieces : des montants par monnaie (clé → entier). Les monnaies viennent du pack système
// (pack.LesMonnaies) : ce paquet ne vérifie que la forme.
type Pieces map[string]int

// Bornes des montants : MaxPieces pour ce qui se saisit dans un butin ; MaxTotal pour toute somme
// (bourse, pot), loin du débordement et lisible par un écran.
const (
	MaxPieces = 1_000_000_000
	MaxTotal  = 1_000_000_000_000_000
	// MonnaiesMax : les monnaies d'une table, celles d'un pack (200 au plus) et les anciennes gardées ;
	// très au-delà de ce que des changements de pack laissent, pour ne jamais rendre illisible un pot.
	MonnaiesMax = 10_000
)

// Vide : aucune pièce.
func (p Pieces) Vide() bool {
	for _, n := range p {
		if n != 0 {
			return false
		}
	}
	return true
}

// Forme : des clés valides, en nombre borné, et aucun montant négatif.
func (p Pieces) Forme() error {
	if len(p) > MonnaiesMax {
		return fmt.Errorf("pièces : %d monnaies au plus", MonnaiesMax)
	}
	for k, n := range p {
		if !CleValide(k) {
			return fmt.Errorf("pièces : « %.40s » n'est pas une clé de monnaie (minuscules, chiffres et « _ »)", k)
		}
		if n < 0 {
			return fmt.Errorf("pièces : pas de nombre négatif")
		}
	}
	return nil
}

// Completer : la forme rangée. Chaque monnaie en vigueur y est, à zéro au besoin ; une autre n'y reste
// que si elle compte des pièces.
func (p Pieces) Completer(cles []string) Pieces {
	out := Pieces{}
	for k, n := range p {
		if n != 0 {
			out[k] = n
		}
	}
	for _, k := range cles {
		out[k] = p[k]
	}
	return out
}

// Seulement : les montants des monnaies données, les autres retirés.
func (p Pieces) Seulement(cles []string) Pieces {
	out := Pieces{}
	for _, k := range cles {
		if n, ok := p[k]; ok {
			out[k] = n
		}
	}
	return out
}

// Hors : les monnaies, triées, qui comptent des pièces sans être de celles données.
func (p Pieces) Hors(cles []string) []string {
	var l []string
	for k, n := range p {
		if n != 0 && !slices.Contains(cles, k) {
			l = append(l, k)
		}
	}
	slices.Sort(l)
	return l
}

// Couvre : p a au moins chaque montant de q.
func (p Pieces) Couvre(q Pieces) bool {
	for k, n := range q {
		if n > p[k] {
			return false
		}
	}
	return true
}

// Plus : p et q ensemble ; faux si une somme dépasse MaxTotal (ni p ni q ne changent).
func (p Pieces) Plus(q Pieces) (Pieces, bool) {
	out := maps.Clone(p)
	if out == nil {
		out = Pieces{}
	}
	for k, n := range q {
		if n > 0 && out[k] > MaxTotal-n {
			return nil, false
		}
		out[k] += n
	}
	return out, true
}

// Moins : p sans q, que p couvre.
func (p Pieces) Moins(q Pieces) Pieces {
	out := maps.Clone(p)
	if out == nil {
		out = Pieces{}
	}
	for k, n := range q {
		out[k] -= n
	}
	return out
}

// PiecesSaisies lit les pièces d'un butin reçu : des nombres entiers, de 0 à MaxPieces.
func PiecesSaisies(m map[string]any) (Pieces, error) {
	out := Pieces{}
	if len(m) > MonnaiesMax {
		return nil, fmt.Errorf("pièces : %d monnaies au plus", MonnaiesMax)
	}
	for _, k := range slices.Sorted(maps.Keys(m)) {
		if m[k] == nil {
			continue
		}
		if !CleValide(k) {
			return nil, fmt.Errorf("pièces : « %.40s » n'est pas une clé de monnaie (minuscules, chiffres et « _ »)", k)
		}
		n, err := nombre(m[k])
		if err != nil || n < 0 || n != math.Trunc(n) || n > MaxPieces {
			return nil, fmt.Errorf("pièces : %s, un nombre entier positif", k)
		}
		out[k] = int(n)
	}
	return out, nil
}

// LigneButin : un objet d'un butin, fiche « Objet » du monde (Fiche, une seule) ou objet courant.
type LigneButin struct {
	Fiche    int64  `json:"fiche,omitempty"`
	Nom      string `json:"nom"`
	Quantite int    `json:"quantite"`
}

// ButinChiffre : les pièces et les objets d'une rencontre (genre Butin).
type ButinChiffre struct {
	Pieces Pieces       `json:"pieces"`
	Objets []LigneButin `json:"objets,omitempty"`
}

// Vide : ni pièce ni objet.
func (b ButinChiffre) Vide() bool { return b.Pieces.Vide() && len(b.Objets) == 0 }

// LireButin relit un butin rangé dans une fiche (vide s'il n'y en a pas).
func LireButin(v any) ButinChiffre {
	var b ButinChiffre
	if raw, err := json.Marshal(v); err == nil {
		_ = json.Unmarshal(raw, &b)
	}
	return b
}

// Etape d'une quête.
type Etape struct {
	Texte string `json:"texte"`
	Fait  bool   `json:"fait"`
}

var reDate = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// Normaliser vérifie les champs d'une fiche et les met au format de stockage. Les valeurs vides sont
// retirées. Toutes les erreurs sont renvoyées ensemble.
func Normaliser(t *Type, data map[string]any, cal Calendrier, f Fiches) (map[string]any, error) {
	out := map[string]any{}
	var errs ErrChamps
	cles := make([]string, 0, len(data))
	for k := range data {
		cles = append(cles, k)
	}
	sort.Strings(cles)
	for _, k := range cles {
		v := data[k]
		ch, ok := t.Champ(k)
		if !ok {
			var noms []string
			for _, c := range t.Champs {
				noms = append(noms, c.Cle)
			}
			errs = append(errs, Probleme{k, "champ inconnu pour « " + t.Nom + " » (champs : " + strings.Join(noms, ", ") + ")"})
			continue
		}
		if vide(v) {
			continue
		}
		val, err := normaliserValeur(ch, v, cal, f)
		if err != nil {
			errs = append(errs, Probleme{k, err.Error()})
			continue
		}
		if !vide(val) {
			out[k] = val
		}
	}
	if len(errs) > 0 {
		return nil, errs
	}
	return out, nil
}

func vide(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case []any:
		return len(x) == 0
	case []int64:
		return len(x) == 0
	case []Etape:
		return len(x) == 0
	case []Adversaire:
		return len(x) == 0
	}
	return false
}

func normaliserValeur(ch *Champ, v any, cal Calendrier, f Fiches) (any, error) {
	switch ch.Genre {
	case Texte:
		switch x := v.(type) {
		case string:
			return strings.TrimSpace(strings.ReplaceAll(x, "\n", " ")), nil
		case float64, int, int64, bool:
			return fmt.Sprint(x), nil
		}
		return nil, fmt.Errorf("texte attendu")
	case Long:
		if s, ok := v.(string); ok {
			return strings.TrimRight(strings.ReplaceAll(s, "\r\n", "\n"), " \n\t"), nil
		}
		return nil, fmt.Errorf("texte attendu")
	case Choix:
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("une valeur parmi : %s", strings.Join(ch.Options, ", "))
		}
		for _, o := range ch.Options {
			if strings.EqualFold(strings.TrimSpace(s), o) {
				return o, nil
			}
		}
		return nil, fmt.Errorf("« %s » n'est pas permis (valeurs : %s)", s, strings.Join(ch.Options, " · "))
	case Nombre:
		n, err := nombre(v)
		if err != nil {
			return nil, err
		}
		return n, nil
	case Booleen:
		switch x := v.(type) {
		case bool:
			return x, nil
		case string:
			switch strings.ToLower(strings.TrimSpace(x)) {
			case "oui", "true", "vrai", "1":
				return true, nil
			case "non", "false", "faux", "0":
				return false, nil
			}
		}
		return nil, fmt.Errorf("oui ou non attendu")
	case Ref:
		return reference(ch, v, f)
	case Refs:
		liste, ok := v.([]any)
		if !ok {
			if _, err := reference(ch, v, f); err == nil { // une seule valeur : tolérée
				liste = []any{v}
			} else {
				return nil, fmt.Errorf("liste d'identifiants de fiches attendue")
			}
		}
		var out []int64
		vu := map[int64]bool{}
		for _, x := range liste {
			id, err := reference(ch, x, f)
			if err != nil {
				return nil, err
			}
			if !vu[id] {
				vu[id] = true
				out = append(out, id)
			}
		}
		return out, nil
	case DateMonde:
		m, ok := v.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("date attendue sous la forme {\"an\":1216,\"mois\":1,\"jour\":1}")
		}
		var d DateJeu
		for cle, dst := range map[string]*int{"an": &d.An, "mois": &d.Mois, "jour": &d.Jour} {
			n, err := nombre(m[cle])
			if err != nil || n != math.Trunc(n) {
				return nil, fmt.Errorf("%s : entier attendu", cle)
			}
			*dst = int(n)
		}
		if err := cal.VerifierDate(d); err != nil {
			return nil, err
		}
		return d, nil
	case DateReelle:
		s, ok := v.(string)
		s = strings.TrimSpace(s)
		if ok && reDate.MatchString(s) {
			if _, err := time.Parse("2006-01-02", s); err == nil {
				return s, nil
			}
		}
		return nil, fmt.Errorf("date AAAA-MM-JJ attendue")
	case Reponses:
		return reponses(v, f)
	case Heure:
		if s, ok := v.(string); ok {
			if h, ok := LireHeure(s); ok {
				return h, nil
			}
		}
		return nil, fmt.Errorf("heure HH:MM attendue")
	case Monstre:
		n, err := nombre(v)
		if err != nil || n != math.Trunc(n) || n <= 0 {
			return nil, fmt.Errorf("identifiant d'un monstre du bestiaire attendu")
		}
		return int64(n), nil
	case Adversaires:
		liste, ok := v.([]any)
		if !ok {
			return nil, fmt.Errorf("liste attendue : [{\"monstre\":12,\"nom\":\"Créature\",\"qte\":3,\"camp\":\"ennemi\"}]")
		}
		var out []Adversaire
		for _, x := range liste {
			m, ok := x.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("adversaire illisible")
			}
			id, err := nombre(m["monstre"])
			if err != nil || id <= 0 || id != math.Trunc(id) {
				return nil, fmt.Errorf("monstre : identifiant du bestiaire attendu")
			}
			a := Adversaire{Monstre: int64(id), Qte: 1, Camp: "ennemi"}
			a.Nom, _ = m["nom"].(string)
			if q, err := nombre(m["qte"]); err == nil && q >= 1 && q <= 99 {
				a.Qte = int(q)
			}
			if c, _ := m["camp"].(string); c == "allie" || c == "allié" {
				a.Camp = "allie"
			}
			out = append(out, a)
		}
		return out, nil
	case Equipement:
		return equipement(v)
	case Butin:
		return butin(v, f)
	case Etapes:
		liste, ok := v.([]any)
		if !ok {
			return nil, fmt.Errorf("liste d'étapes attendue : [{\"texte\":\"…\",\"fait\":false}]")
		}
		var out []Etape
		for _, x := range liste {
			switch e := x.(type) {
			case string:
				if strings.TrimSpace(e) != "" {
					out = append(out, Etape{Texte: strings.TrimSpace(e)})
				}
			case map[string]any:
				t, _ := e["texte"].(string)
				fait, _ := e["fait"].(bool)
				if strings.TrimSpace(t) != "" {
					out = append(out, Etape{Texte: strings.TrimSpace(t), Fait: fait})
				}
			default:
				return nil, fmt.Errorf("étape illisible")
			}
		}
		return out, nil
	}
	return nil, fmt.Errorf("genre de champ inconnu %s", ch.Genre)
}

func nombre(v any) (float64, error) {
	switch x := v.(type) {
	case float64:
		return x, nil
	case int:
		return float64(x), nil
	case int64:
		return float64(x), nil
	case string:
		if n, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(x), ",", "."), 64); err == nil {
			return n, nil
		}
	}
	return 0, fmt.Errorf("nombre attendu")
}

func reference(ch *Champ, v any, f Fiches) (int64, error) {
	n, err := nombre(v)
	if err != nil || n != math.Trunc(n) || n <= 0 {
		return 0, fmt.Errorf("identifiant de fiche attendu (%s)", strings.Join(ch.Cibles, " ou "))
	}
	id := int64(n)
	typ, ok := f.TypeDeFiche(id)
	if !ok {
		return 0, fmt.Errorf("aucune fiche n°%d", id)
	}
	for _, c := range ch.Cibles {
		if c == typ {
			return id, nil
		}
	}
	return 0, fmt.Errorf("la fiche n°%d est de type %s ; attendu : %s", id, typ, strings.Join(ch.Cibles, " ou "))
}

// ChiffresObjet : les chiffres d'un objet (genre Equipement), que l'inventaire d'un PJ reprend quand
// il le porte (internal/fiches/inventaire.go).
type ChiffresObjet struct {
	Emplacement string       `json:"emplacement,omitempty"`
	Bonus       []BonusObjet `json:"bonus,omitempty"`
	Arme        *ArmeObjet   `json:"arme,omitempty"`
	// Utilisation : ce que fait l'objet quand on l'utilise (effets.go), et ce qu'il en coûte.
	Utilisation *UtilisationObjet `json:"utilisation,omitempty"`
}

type BonusObjet struct {
	Cible  string `json:"cible"`
	Valeur int    `json:"valeur"`
}

type ArmeObjet struct {
	Type    string `json:"type"`
	Dm      string `json:"dm"`
	Mod     int    `json:"mod"`                // bonus d'attaque
	BonusDm int    `json:"bonus_dm,omitempty"` // bonus de DM
	Portee  string `json:"portee,omitempty"`
	// TypeDegats : le type de la part principale (Dm) ; Parts : les dégâts en plus.
	TypeDegats string       `json:"type_degats,omitempty"`
	Parts      []PartDegats `json:"parts,omitempty"`
	// Tables : palier du jet → table du pack, à la place de celle du type d'attaque.
	Tables map[string]string `json:"tables,omitempty"`
	// ValeursArme : valeur d'arme du pack → nombre (1 ou 0 pour une case) ; absente : son défaut.
	ValeursArme map[string]int `json:"valeurs_arme,omitempty"`
}

// NormaliserEquipement : les chiffres d'une fiche « Objet » (son champ « equipement »), vérifiés.
func NormaliserEquipement(v any) (any, error) { return equipement(v) }

func equipement(v any) (any, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf(`chiffres attendus : {"emplacement":"tete","bonus":[{"cible":"v.defense","valeur":2}],"arme":{"type":"contact","dm":"1d8","mod":0}}`)
	}
	entier := func(x any, min, max int) (int, bool) {
		if x == nil {
			return 0, true
		}
		n, err := nombre(x)
		return int(n), err == nil && n == math.Trunc(n) && n >= float64(min) && n <= float64(max)
	}
	var c ChiffresObjet
	c.Emplacement, _ = m["emplacement"].(string)
	if c.Emplacement = strings.TrimSpace(c.Emplacement); len(c.Emplacement) > 40 {
		return nil, fmt.Errorf("emplacement : 40 caractères au plus")
	}
	bonus, _ := m["bonus"].([]any)
	if len(bonus) > 10 {
		return nil, fmt.Errorf("dix bonus au plus")
	}
	for _, x := range bonus {
		b, _ := x.(map[string]any)
		cible, _ := b["cible"].(string)
		n, ok := entier(b["valeur"], -20, 20)
		if !ok || !CibleBonus(cible) {
			return nil, fmt.Errorf("bonus : de -20 à +20 sur %s", formeCible)
		}
		if _, _, resiste := CibleResistance(cible); n != 0 || resiste {
			c.Bonus = append(c.Bonus, BonusObjet{cible, n})
		}
	}
	if a, ok := m["arme"].(map[string]any); ok {
		var x ArmeObjet
		x.Type, _ = a["type"].(string) // la clé d'une attaque du pack ; vide : la première
		x.Dm, _ = a["dm"].(string)
		x.Portee, _ = a["portee"].(string)
		x.Dm, x.Portee = strings.TrimSpace(x.Dm), strings.TrimSpace(x.Portee)
		mod, ok := entier(a["mod"], -20, 20)
		bdm, okDm := entier(a["bonus_dm"], -20, 20)
		if !ok || !okDm || (x.Type != "" && !CleValide(x.Type)) || len(x.Dm) > 40 || len(x.Portee) > 40 {
			return nil, fmt.Errorf("arme : type (la clé d'une attaque du pack), DM et portée de 40 caractères au plus, bonus d'attaque et de DM de -20 à +20")
		}
		x.Mod, x.BonusDm = mod, bdm
		x.TypeDegats, _ = a["type_degats"].(string)
		if parts, present := a["parts"]; present && parts != nil {
			b, err := json.Marshal(parts)
			if err != nil || json.Unmarshal(b, &x.Parts) != nil {
				return nil, fmt.Errorf(`arme : parts, une liste {"dm","type_degats"}`)
			}
		}
		if err := VerifierParts(x.TypeDegats, x.Parts); err != nil {
			return nil, fmt.Errorf("arme : %v", err)
		}
		if len(x.Parts) == 0 {
			x.Parts = nil
		}
		if t, present := a["tables"]; present && t != nil {
			b, err := json.Marshal(t)
			if err != nil || json.Unmarshal(b, &x.Tables) != nil {
				return nil, fmt.Errorf(`arme : tables, un objet {"palier": "table"}`)
			}
		}
		if err := VerifierTables(x.Tables); err != nil {
			return nil, fmt.Errorf("arme : %v", err)
		}
		if len(x.Tables) == 0 {
			x.Tables = nil
		}
		if t, present := a["valeurs_arme"]; present && t != nil {
			b, err := json.Marshal(t)
			if err != nil || json.Unmarshal(b, &x.ValeursArme) != nil {
				return nil, fmt.Errorf(`arme : valeurs_arme, un objet {"valeur d'arme": nombre entier}`)
			}
		}
		if err := VerifierValeursArme(x.ValeursArme); err != nil {
			return nil, fmt.Errorf("arme : %v", err)
		}
		if len(x.ValeursArme) == 0 {
			x.ValeursArme = nil
		}
		c.Arme = &x
	}
	u, err := NormaliserUtilisation(m["utilisation"])
	if err != nil {
		return nil, fmt.Errorf("utilisation : %v", err)
	}
	c.Utilisation = u
	if c.Emplacement == "" && c.Bonus == nil && c.Arme == nil && c.Utilisation == nil {
		return nil, nil
	}
	return c, nil
}

// MaxQuantite : la quantité la plus grande d'un objet dans un butin, un pot ou un partage.
const MaxQuantite = 9999

// butin valide les pièces et les objets d'un butin ; vide, il disparaît de la fiche.
func butin(v any, f Fiches) (any, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf(`butin attendu : {"pieces":{"<clé de monnaie>":10},"objets":[{"fiche":12},{"nom":"Torche","quantite":3}]}`)
	}
	b := ButinChiffre{Pieces: Pieces{}}
	if p, ok := m["pieces"].(map[string]any); ok {
		var err error
		if b.Pieces, err = PiecesSaisies(p); err != nil {
			return nil, err
		}
	}
	objets, _ := m["objets"].([]any)
	for i, x := range objets {
		o, ok := x.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("objet %d illisible", i+1)
		}
		l := LigneButin{Quantite: 1}
		l.Nom, _ = o["nom"].(string)
		l.Nom = strings.TrimSpace(l.Nom)
		if o["fiche"] != nil {
			id, err := nombre(o["fiche"])
			if err != nil || id <= 0 || id != math.Trunc(id) {
				return nil, fmt.Errorf("objet %d : identifiant de fiche attendu", i+1)
			}
			if typ, ok := f.TypeDeFiche(int64(id)); !ok || typ != "objet" {
				return nil, fmt.Errorf("objet %d : la fiche n°%d n'est pas un objet du monde", i+1, int64(id))
			}
			l.Fiche = int64(id) // un objet du monde est unique
		} else {
			if l.Nom == "" {
				return nil, fmt.Errorf("objet %d : un nom, ou une fiche « Objet »", i+1)
			}
			if o["quantite"] != nil {
				q, err := nombre(o["quantite"])
				if err != nil || q < 1 || q > MaxQuantite || q != math.Trunc(q) {
					return nil, fmt.Errorf("objet %d : quantité de 1 à %d", i+1, MaxQuantite)
				}
				l.Quantite = int(q)
			}
		}
		b.Objets = append(b.Objets, l)
	}
	if b.Vide() {
		return nil, nil
	}
	return b, nil
}
