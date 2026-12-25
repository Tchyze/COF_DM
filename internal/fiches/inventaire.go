package fiches

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// Inventaire d'un PJ : une ligne par objet (quantité, porté ou non). Un objet porté occupe un
// emplacement (pack.Pack.LesEmplacements) ; ses bonus comptent comme ceux des capacités, avec
// le même détail (« DEF 12 = 8 + 4 Casque »), et une arme portée donne sa ligne d'attaque. Les
// chiffres d'un objet sont saisis par le MJ : aucun ne vient d'un livre.

// Objet : une ligne de l'inventaire. ID : propre à la feuille, donné à l'enregistrement. Fiche : la
// fiche « Objet » du monde qu'elle désigne (0 : un objet courant) ; la ligne garde alors une copie de
// son nom et de ses chiffres, que le serveur tient à jour (internal/serveur/inventaire.go).
type Objet struct {
	ID          int          `json:"id"`
	Fiche       int64        `json:"fiche,omitempty"`
	Nom         string       `json:"nom"`
	Quantite    int          `json:"quantite"`
	Porte       bool         `json:"porte,omitempty"`
	Emplacement string       `json:"emplacement,omitempty"`
	Bonus       []BonusObjet `json:"bonus,omitempty"`
	Arme        *Arme        `json:"arme,omitempty"`
	Notes       string       `json:"notes,omitempty"`
	// Utilisation : ce que fait l'objet quand on l'utilise (effet, consommation, charges), décrit
	// par le MJ ; pour un objet du monde, une copie de sa fiche.
	Utilisation *modele.UtilisationObjet `json:"utilisation,omitempty"`
}

// BonusObjet : ce qu'un objet porté ajoute à une valeur (mêmes cibles que les bonus des capacités).
type BonusObjet struct {
	Cible  string `json:"cible"`
	Valeur int    `json:"valeur"`
}

// Arme : la ligne d'attaque qu'un objet porté ajoute à la feuille.
type Arme struct {
	Type    string `json:"type"` // clé d'une attaque du pack
	Dm      string `json:"dm"`
	Mod     int    `json:"mod"`                // bonus d'attaque
	BonusDm int    `json:"bonus_dm,omitempty"` // bonus de DM
	Portee  string `json:"portee,omitempty"`
	// TypeDegats, Parts : comme ceux d'une attaque de la feuille.
	TypeDegats string              `json:"type_degats,omitempty"`
	Parts      []modele.PartDegats `json:"parts,omitempty"`
	// Tables : palier du jet → table du pack, à la place de celle du type d'attaque.
	Tables map[string]string `json:"tables,omitempty"`
	// ValeursArme : valeur d'arme du pack → nombre (1 ou 0 pour une case) ; absente : son défaut.
	ValeursArme map[string]int `json:"valeurs_arme,omitempty"`
}

const (
	objetsMax = 200
	bonusMax  = 10
)

// verifierInventaire valide les lignes et leur donne un identifiant. emplacements : nil pour une
// feuille relue sans règles, dont on ne contrôle pas ce qui est porté ensemble.
func (f *Feuille) verifierInventaire(rg *Regles, emplacements []pack.Emplacement) error {
	if f.Inventaire == nil {
		f.Inventaire = []Objet{}
	}
	if len(f.Inventaire) > objetsMax {
		return invalide("inventaire : %d objets au plus.", objetsMax)
	}
	vus, fichesVues, prochain := map[int]bool{}, map[int64]bool{}, 1
	for _, o := range f.Inventaire {
		prochain = max(prochain, o.ID+1)
	}
	for i := range f.Inventaire {
		o := &f.Inventaire[i]
		if o.ID <= 0 || vus[o.ID] {
			o.ID, prochain = prochain, prochain+1
		}
		vus[o.ID] = true
		if o.Fiche < 0 || (o.Fiche > 0 && fichesVues[o.Fiche]) {
			return invalide("inventaire.%d : la fiche n°%d est déjà dans l'inventaire.", i, o.Fiche)
		}
		fichesVues[o.Fiche] = true
		o.Nom, o.Emplacement = strings.TrimSpace(o.Nom), strings.TrimSpace(o.Emplacement)
		if o.Nom == "" || len([]rune(o.Nom)) > 120 || len([]rune(o.Notes)) > 2000 || len(o.Emplacement) > 40 {
			return invalide("inventaire.%d : un nom de 1 à 120 caractères.", i)
		}
		if o.Quantite < 1 {
			o.Quantite = 1
		}
		if o.Quantite > 9999 {
			return invalide("inventaire.%d.quantite : 9999 au plus.", i)
		}
		if o.Porte && o.Emplacement == "" {
			return invalide("« %s » : sans emplacement, il ne se porte pas.", o.Nom)
		}
		if len(o.Bonus) > bonusMax {
			return invalide("« %s » : %d bonus au plus.", o.Nom, bonusMax)
		}
		for _, b := range o.Bonus {
			if !modele.CibleBonus(b.Cible) || b.Valeur < -20 || b.Valeur > 20 {
				return invalide("« %s » : bonus de -20 à +20 sur une valeur du pack.", o.Nom)
			}
		}
		if a := o.Arme; a != nil {
			if a.Type != "" && !modele.CleValide(a.Type) {
				return invalide("« %s » : arme de type inconnu.", o.Nom)
			}
			if a.Type == "" && rg.Chiffree() && len(rg.Pack.Attaques) > 0 {
				a.Type = rg.Pack.Attaques[0].Cle
			}
			if len(a.Dm) > 40 || len(a.Portee) > 40 || a.Mod < -20 || a.Mod > 20 || a.BonusDm < -20 || a.BonusDm > 20 {
				return invalide("« %s » : DM et portée de 40 caractères au plus, bonus d'attaque et de DM de -20 à +20.", o.Nom)
			}
		}
		if a := o.Arme; a != nil {
			if err := modele.VerifierParts(a.TypeDegats, a.Parts); err != nil {
				return invalide("« %s » : %v.", o.Nom, err)
			}
			if err := modele.VerifierTables(a.Tables); err != nil {
				return invalide("« %s » : %v.", o.Nom, err)
			}
			if err := modele.VerifierValeursArme(a.ValeursArme); err != nil {
				return invalide("« %s » : %v.", o.Nom, err)
			}
		}
		u, err := modele.ValiderUtilisation(o.Utilisation)
		if err != nil {
			return invalide("« %s » : %v.", o.Nom, err)
		}
		o.Utilisation = u
	}
	if emplacements != nil {
		// « Tête » ou « tête » désignent l'emplacement « tete » : deux casques ne s'y portent pas
		for i := range f.Inventaire {
			if c := pack.CleEmplacement(emplacements, f.Inventaire[i].Emplacement); c != "" {
				f.Inventaire[i].Emplacement = c
			}
		}
		return verifierPortes(f.Inventaire, emplacements)
	}
	return nil
}

// verifierPortes refuse deux objets portés au même emplacement (ou plus que son Nombre). Un
// emplacement que les règles ne connaissent plus compte pour lui-même, avec une place.
func verifierPortes(objets []Objet, emplacements []pack.Emplacement) error {
	parCle := map[string]pack.Emplacement{}
	for _, e := range emplacements {
		parCle[e.Cle] = e
	}
	nom := func(cle string) string {
		if e, ok := parCle[cle]; ok {
			return e.Nom
		}
		return cle
	}
	pris := map[string][]string{}
	for _, o := range objets {
		if !o.Porte {
			continue
		}
		occupe := []string{o.Emplacement}
		if e, ok := parCle[o.Emplacement]; ok && len(e.Occupe) > 0 {
			occupe = e.Occupe
		}
		for _, c := range occupe {
			pris[c] = append(pris[c], o.Nom)
			if places := max(1, parCle[c].Nombre); len(pris[c]) > places {
				return invalide("%s : « %s » ne se porte pas avec « %s ».", nom(c), o.Nom, strings.Join(pris[c][:len(pris[c])-1], " », « "))
			}
		}
	}
	return nil
}

// effetsObjets : les bonus des objets portés, à résoudre avec ceux des capacités.
func (f *Feuille) effetsObjets() []EffetVoie {
	var out []EffetVoie
	for _, o := range f.Inventaire {
		if !o.Porte {
			continue
		}
		for _, b := range o.Bonus {
			out = append(out, EffetVoie{Cible: b.Cible, Valeur: b.Valeur, Objet: o.Nom})
		}
	}
	return out
}

// attaquesObjets : une ligne d'attaque par arme portée (Objet : l'identifiant de la ligne).
func (f *Feuille) attaquesObjets() []Attaque {
	var out []Attaque
	for _, o := range f.Inventaire {
		if o.Porte && o.Arme != nil {
			out = append(out, Attaque{Nom: o.Nom, Type: o.Arme.Type, Dm: o.Arme.Dm, Mod: o.Arme.Mod, BonusDm: o.Arme.BonusDm, Portee: o.Arme.Portee, TypeDegats: o.Arme.TypeDegats, Parts: o.Arme.Parts, Tables: o.Arme.Tables, ValeursArme: o.Arme.ValeursArme, Objet: o.ID})
		}
	}
	return out
}

// sansAttaquesObjets : les attaques saisies, sans celles des armes portées (recalculées).
func sansAttaquesObjets(l []Attaque) []Attaque {
	return slices.DeleteFunc(l, func(a Attaque) bool { return a.Objet != 0 })
}

// GarderChiffres : ce qu'un joueur ne change pas dans l'inventaire de son PJ, appliqué à la feuille
// qu'il envoie (raw), avant qu'elle soit validée. Une ligne qui existait (même id) garde sa fiche, ses
// bonus, son arme et son emplacement (et le nom d'un objet du monde) ; une ligne qu'il ajoute n'a ni
// fiche, ni bonus, ni arme, et recevra un nouvel identifiant. Une feuille sans inventaire garde les
// lignes d'avant, sans rien reprendre de son ancien texte d'équipement.
//
// La clé se cherche sans tenir compte de la casse et se lit par une structure, comme la feuille le
// sera ensuite : aucune écriture de la clé ne passe à côté de ce contrôle. Le résultat ne porte plus
// que la clé « inventaire », contrôlée ; un corps illisible est une erreur, jamais renvoyé tel quel.
func GarderChiffres(raw []byte, ancienne *Feuille) ([]byte, error) {
	var champs map[string]json.RawMessage
	if err := decoder(raw, &champs); err != nil {
		return nil, err
	}
	if champs == nil {
		return nil, invalide("JSON illisible.")
	}
	var recue struct {
		Inventaire []Objet `json:"inventaire"`
	}
	if err := decoder(raw, &recue); err != nil {
		return nil, err
	}
	objets, present := recue.Inventaire, false
	for cle := range champs {
		if strings.EqualFold(cle, "inventaire") {
			present = true
			delete(champs, cle)
		}
	}
	if !present {
		objets = []Objet{}
		if ancienne != nil {
			objets = append(objets, ancienne.Inventaire...)
		}
	}
	avant := map[int]Objet{}
	if ancienne != nil {
		for _, o := range ancienne.Inventaire {
			avant[o.ID] = o
		}
	}
	pris := map[int]bool{}
	for i := range objets {
		o := &objets[i]
		if a, ok := avant[o.ID]; ok && o.ID > 0 && !pris[o.ID] {
			pris[o.ID] = true
			o.Fiche, o.Bonus, o.Arme, o.Emplacement, o.Utilisation = a.Fiche, a.Bonus, a.Arme, a.Emplacement, a.Utilisation
			if a.Fiche != 0 {
				o.Nom = a.Nom // le nom d'un objet du monde est celui de sa fiche
			}
		} else {
			o.ID, o.Fiche, o.Bonus, o.Arme, o.Utilisation = 0, 0, nil, nil, nil
		}
	}
	var err error
	if champs["inventaire"], err = json.Marshal(objets); err != nil {
		return nil, err
	}
	return json.Marshal(champs)
}

// LiesAjoutes : f porte un objet du monde que l'ancienne feuille n'avait pas. Un joueur n'en lie pas.
func (f *Feuille) LiesAjoutes(ancienne *Feuille) bool {
	avant := map[int64]bool{}
	if ancienne != nil {
		for _, o := range ancienne.Inventaire {
			avant[o.Fiche] = true
		}
	}
	for _, o := range f.Inventaire {
		if o.Fiche != 0 && !avant[o.Fiche] {
			return true
		}
	}
	return false
}

// LiesRetires : les objets du monde (lignes liées à une fiche) de l'ancienne feuille qui ne sont plus
// dans f. Un joueur ne les retire pas : leur détenteur change, c'est au MJ.
func (f *Feuille) LiesRetires(ancienne *Feuille) []string {
	garde := map[int64]bool{}
	for _, o := range f.Inventaire {
		garde[o.Fiche] = true
	}
	var out []string
	if ancienne != nil {
		for _, o := range ancienne.Inventaire {
			if o.Fiche != 0 && !garde[o.Fiche] {
				out = append(out, o.Nom)
			}
		}
	}
	return out
}

// PrendreFiche : la ligne prend le nom et les chiffres de la fiche « Objet » qu'elle désigne. Un
// objet porté dont l'emplacement change est ôté : sa nouvelle place peut être prise.
func (o *Objet) PrendreFiche(nom string, c modele.ChiffresObjet) {
	if o.Porte && c.Emplacement != o.Emplacement {
		o.Porte = false
	}
	o.Nom, o.Emplacement, o.Bonus, o.Arme, o.Utilisation = nom, c.Emplacement, nil, nil, c.Utilisation
	for _, b := range c.Bonus {
		o.Bonus = append(o.Bonus, BonusObjet{Cible: b.Cible, Valeur: b.Valeur})
	}
	if a := c.Arme; a != nil {
		o.Arme = &Arme{Type: a.Type, Dm: a.Dm, Mod: a.Mod, BonusDm: a.BonusDm, Portee: a.Portee, TypeDegats: a.TypeDegats, Parts: a.Parts, Tables: a.Tables, ValeursArme: a.ValeursArme}
	}
}

// ChiffresDe : les chiffres rangés dans le champ « equipement » d'une fiche « Objet ».
func ChiffresDe(v any) modele.ChiffresObjet {
	var c modele.ChiffresObjet
	b, _ := json.Marshal(v)
	_ = json.Unmarshal(b, &c)
	return c
}
