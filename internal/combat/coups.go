package combat

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/Tchyze/cof_dm/internal/formules"
	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// Ce qu'un pack peut ajouter autour d'un coup qui porte : dés en plus du palier, jauge visée à la place de
// la vie, encaissement de la cible, effets selon ce qu'elle a subi ; et l'initiative lancée. Rien de tout
// cela dans le pack : le coup se règle comme avant, sans un geste de plus.

const msgEncaisse = "La cible a déjà encaissé ce coup : « Annuler » d'abord."

// EncaissementEnCours : ce que la cible peut faire avant de subir. Avant : les dégâts qu'elle encaisse ;
// Impossible : pourquoi elle ne le peut pas. Auto : ni jet ni choix, réglé aussitôt, payé avec les dégâts.
type EncaissementEnCours struct {
	Nom        string         `json:"nom"`
	Jet        string         `json:"jet,omitempty"`
	Facultatif bool           `json:"facultatif,omitempty"`
	Cout       map[string]int `json:"cout,omitempty"`
	CoutTexte  string         `json:"cout_texte,omitempty"`
	Avant      int            `json:"avant"`
	Fait       bool           `json:"fait,omitempty"`
	Passe      bool           `json:"passe,omitempty"`
	Auto       bool           `json:"auto,omitempty"`
	Impossible string         `json:"impossible,omitempty"`
	*Lance     `json:"lance,omitempty"`
	Permises   []DepensePermise `json:"permises,omitempty"`
}

// attend : le coup ne peut pas encore s'appliquer.
func (e *EncaissementEnCours) attend() bool {
	return e != nil && !e.Fait && !e.Passe && e.Impossible == ""
}

// decide : la cible a choisi ou lancé ; le jet de l'attaque ne change plus.
func (e *EncaissementEnCours) decide() bool { return e != nil && !e.Auto && (e.Fait || e.Passe) }

func (e *EncaissementEnCours) refus(nom string) error {
	return ErrAction(fmt.Sprintf("Réglez d'abord « %s » pour %s.", e.Nom, nom))
}

func (st *Etat) nomDe(id string) string {
	if c, ok := st.Cbts[id]; ok {
		return c.Nom
	}
	return "?"
}

// lireCoup : ce que lisent les formules d'un coup : la situation de son jet, et ce qu'il a donné.
func (r *Resultat) lireCoup() map[string]any {
	v := maps.Clone(map[string]any(r.Jet.Lus))
	v["rang_jet"], v["total"] = r.Jet.Verdict.Rang, r.Jet.Total
	v["marge"], v["ecart"] = r.Jet.Marge, r.Jet.Marge
	if r.Defense != nil {
		v["ecart"] = r.Defense.Ecart
	}
	return v
}

func (r *Resultat) oublierSuites() {
	r.DmPlus, r.DmPlusTotal, r.DmPlusDetail, r.DmALancer = "", 0, "", ""
	r.Ressource, r.Jauge, r.Encaissement, r.EffetsCoup = "", "", nil, nil
}

// duCoup : la formule de ce type d'attaque (nil : le pack n'en a pas).
func (st *Etat) duCoup(type_, reste string) *formules.Formule {
	if st.rg.Attaque(type_) == nil {
		return nil
	}
	return st.rg.prog.Formule(fmt.Sprintf("attaques.%d.%s", st.rg.place["attaque."+type_], reste))
}

func (st *Etat) contexteCoup(r *Resultat, v map[string]any) formules.Contexte {
	return formules.Contexte{Valeurs: v, ModDe: r.Jet.demande(st.rg, st.Cbts[r.Att]).ModDe}
}

// ---------------------------------------------------------------- dés en plus

// lancerPlus : les dés que le palier ajoute.
func (st *Etat) lancerPlus(r *Resultat) error {
	if r.DmPlus == "" {
		return nil
	}
	j, err := lancerDm(st.rg.jeu(), r.DmPlus, dosage{facteur: 1}, st.de(De))
	if err != nil {
		return err
	}
	r.DmPlusTotal, r.DmPlusDetail = j.Total, strings.TrimPrefix(j.Detail, "+ ")
	return nil
}

// direDes : ce que la table lance pour chaque part que le palier relance.
func (st *Etat) direDes(parts []PartSubie, d *pack.Degats) {
	for i := range parts {
		parts[i].ALancer = st.aLancer(d, parts[i].Principale, parts[i].Dm)
	}
}

// plusDes ajoute aux dégâts les dés du palier.
func plusDes(brut, n int, detail, des string) (int, string) {
	if des == "" {
		return brut, detail
	}
	return brut + n, detail + " + " + des + " (palier)"
}

// tiragePlus : le rang des dés en plus d'une zone, après ceux de ses parts : les mêmes pour toutes les
// cibles qui lancent la même chose.
func tiragePlus(tirages *[]Tirage, parts int, dm string) int {
	for len(*tirages) <= parts {
		*tirages = append(*tirages, Tirage{})
	}
	for i := parts + 1; i < len(*tirages); i++ {
		if (*tirages)[i].Plus == dm {
			return i
		}
	}
	*tirages = append(*tirages, Tirage{Plus: dm})
	return len(*tirages) - 1
}

// ---------------------------------------------------------------- jauge visée

// jaugesVisees refuse une attaque sur qui n'a pas la jauge qu'elle peut viser.
func (st *Etat) jaugesVisees(k coup, t *Combattant) error {
	l := []string{k.def.Ressource}
	if k.def.RessourceSi != nil {
		l = append(l, k.def.RessourceSi.Ressource)
	}
	for _, cle := range l {
		if cle == "" || cle == st.rg.vie {
			continue
		}
		if err := st.exiger(t, "ressource."+cle+".max"); err != nil {
			return err
		}
		if st.compteur(t, cle).Max == 0 {
			return ErrAction(fmt.Sprintf("« %s » vise une jauge que %s n'a pas : %s. Donnez-la-lui d'abord dans le combat.", k.nom, t.Nom, st.rg.nomRessource(cle)))
		}
	}
	return nil
}

// viser : la jauge que v points touchent.
func (st *Etat) viser(r *Resultat, v int) error {
	def := st.rg.Attaque(r.Type)
	r.Ressource, r.Jauge = "", ""
	if def == nil {
		return nil
	}
	cle := def.Ressource
	if f := st.duCoup(r.Type, "ressource_si.si"); f != nil {
		lu := r.lireCoup()
		lu["degats"] = v
		oui, err := f.Booleen(st.contexteCoup(r, lu))
		if err != nil {
			return refusDuJet(err)
		}
		if oui {
			cle = def.RessourceSi.Ressource
		}
	}
	if cle != "" && cle != st.rg.vie {
		r.Ressource, r.Jauge = cle, st.rg.nomRessource(cle)
	}
	return nil
}

// subirCoup : v points sur la vie de la cible, ou sur la jauge visée.
func (st *Etat) subirCoup(r *Resultat, t *Combattant, v int, pourquoi string) error {
	if r.Ressource == "" {
		return st.modifierPv(t.ID, -v, pourquoi)
	}
	k := st.compteur(t, r.Ressource)
	avant := k.Actuel
	k.Actuel -= v
	st.poserCompteur(t, r.Ressource, k)
	k = st.compteur(t, r.Ressource)
	st.log(fmt.Sprintf("%s (%s %d → %d)", pourquoi, r.Jauge, avant, k.Actuel), "")
	return nil
}

// ---------------------------------------------------------------- encaissement et effets

// recevoir : les dégâts d'un coup sont connus : ce que la cible peut en encaisser, puis où ils vont.
func (st *Etat) recevoir(r *Resultat) error {
	if r.Final == nil {
		return nil
	}
	if err := st.proposerEncaissement(r); err != nil {
		return err
	}
	return st.prevoir(r)
}

// prevoir : la jauge et les effets du coup, tels qu'ils partiraient maintenant.
func (st *Etat) prevoir(r *Resultat) (err error) {
	r.EffetsCoup = nil
	if r.Encaissement.attend() {
		return nil
	}
	if err = st.viser(r, *r.Final); err != nil {
		return err
	}
	r.EffetsCoup, err = st.effetsDuCoup(r, *r.Final)
	return err
}

func (st *Etat) proposerEncaissement(r *Resultat) error {
	def, t := st.rg.Attaque(r.Type), st.Cbts[r.Cible]
	r.Encaissement = nil
	if def == nil || def.Encaissement == nil || t == nil {
		return nil
	}
	x, lu := def.Encaissement, r.lireCoup()
	lu["degats"] = *r.Final
	ctx := st.contexteCoup(r, lu)
	if f := st.duCoup(r.Type, "encaissement.si"); f != nil {
		oui, err := f.Booleen(ctx)
		if err != nil {
			return refusDuJet(err)
		}
		if !oui {
			return nil
		}
	}
	e := &EncaissementEnCours{Nom: x.Nom, Jet: x.Jet, Facultatif: x.Facultatif, Avant: *r.Final, Auto: x.Jet == "" && !x.Facultatif}
	var prix []string
	for _, k := range slices.Sorted(maps.Keys(x.Cout)) {
		n, err := st.duCoup(r.Type, "encaissement.cout."+k).Entier(ctx)
		if err != nil {
			return refusDuJet(err)
		}
		if n > 0 {
			if e.Cout == nil {
				e.Cout = map[string]int{}
			}
			e.Cout[k] = n
			prix = append(prix, fmt.Sprintf("%d %s", n, st.rg.nomRessource(k)))
		}
	}
	e.CoutTexte = strings.Join(prix, ", ")
	r.Encaissement = e
	if err := st.solde(t, e.Cout); err != nil {
		e.Impossible = err.Error()
		return nil
	}
	if e.Auto {
		return st.reste(r)
	}
	return nil
}

// reste : ce que la cible subit, une fois qu'elle a encaissé.
func (st *Etat) reste(r *Resultat) error {
	e, lu := r.Encaissement, r.lireCoup()
	lu["degats"] = e.Avant
	if e.Lance != nil {
		v := e.Lance.Jet.Verdict
		lu["encaisse.total"], lu["encaisse.rang"], lu["encaisse.reussi"] = e.Lance.Jet.Total, v.Rang, v.Reussite
	}
	n, err := st.duCoup(r.Type, "encaissement.degats").Entier(st.contexteCoup(r, lu))
	if err != nil {
		return refusDuJet(err)
	}
	n = max(0, n)
	e.Fait, r.Final = true, &n
	return nil
}

// surCoup : faire sur le coup affiché, ou sur celui que la zone porte à p.ID.
func (st *Etat) surCoup(p Action, faire func(*Resultat) error) error {
	if st.Zone != nil {
		z := st.Zone.copie()
		l := z.ligne(p.ID)
		if l == nil && p.ID == "" && len(z.Cibles) == 1 {
			l = &z.Cibles[0]
		}
		if l == nil || z.Applique || l.Encaissement == nil {
			return ErrAction("Ce combattant n'a rien à encaisser.")
		}
		e := *l.Encaissement
		l.Encaissement = &e
		if err := faire(&l.Resultat); err != nil {
			return err
		}
		st.noterPermises(z)
		st.Zone = z
		return nil
	}
	r := st.Resultat
	if r == nil || r.Applique != nil || r.Encaissement == nil {
		return ErrAction("Il n'y a rien à encaisser.")
	}
	return faire(r)
}

// encaisser : « encaisser » : la cible lance, paie, ou passe (cle « passer »).
func (st *Etat) encaisser(p Action) error {
	return st.surCoup(p, func(r *Resultat) error {
		e := r.Encaissement
		t, err := st.get(r.Cible)
		if err != nil {
			return err
		}
		if !e.attend() {
			return ErrAction("C'est déjà réglé : « Annuler » pour reprendre.")
		}
		if st.duCoup(r.Type, "encaissement.degats") == nil || e.Jet != "" && st.rg.jets[e.Jet] == nil {
			e.Passe, r.Permises = true, nil // un autre pack importé entre-temps : le coup ne reste pas bloqué
			st.log(fmt.Sprintf("Le pack système n'a plus « %s » : %s subit le coup tel quel.", e.Nom, gras(t.Nom)), "")
			return st.prevoir(r)
		}
		if p.Cle == "passer" {
			if !e.Facultatif {
				return ErrAction(fmt.Sprintf("« %s » n'est pas facultatif.", e.Nom))
			}
			e.Passe, r.Permises = true, nil
			st.log(fmt.Sprintf("%s passe « %s ».", gras(t.Nom), e.Nom), "")
			return st.prevoir(r)
		}
		if err := st.solde(t, e.Cout); err != nil {
			return err
		}
		calc := ""
		if e.Jet != "" {
			saisie := p.saisie()
			if r.DmReel && !p.OppAuto && saisie == nil {
				return ErrAction(fmt.Sprintf("Saisissez le jet de « %s » de %s, lancé à la table.", e.Nom, t.Nom))
			}
			n := 0
			if f := st.duCoup(r.Type, "encaissement.valeur"); f != nil {
				lu := r.lireCoup()
				lu["degats"] = e.Avant
				if n, err = f.Entier(st.contexteCoup(r, lu)); err != nil {
					return refusDuJet(err)
				}
			}
			l, err := st.lancerPour(t, st.Cbts[r.Att], e.Jet, e.Nom, map[string]any{"valeur": n, "bonus": n, "divers": p.Divers}, p.Variantes, p.Parametres, saisie)
			if err != nil {
				return err
			}
			e.Lance = &l
			calc = " : " + l.Calc + " → " + strings.ToLower(l.Palier)
		}
		if err := st.reste(r); err != nil {
			return err
		}
		st.log(fmt.Sprintf("%s, « %s »%s ; dégâts %d → %d.", gras(t.Nom), e.Nom, calc, e.Avant, *r.Final), "etat")
		st.payer(t, e.Cout)
		r.Permises = nil
		if e.Lance != nil {
			e.Permises = st.permises(t, e.Lance.Jet)
		}
		return st.prevoir(r)
	})
}

// depenseEncaissement : la cible paie sur son jet d'encaissement.
func (st *Etat) depenseEncaissement(p Action) error {
	return st.surCoup(p, func(r *Resultat) error {
		e := r.Encaissement
		if e.Lance == nil {
			return ErrAction("Aucun jet d'encaissement.")
		}
		t, err := st.get(r.Cible)
		if err != nil {
			return err
		}
		l, j := *e.Lance, *e.Lance.Jet
		if err := st.depenser(t, &j, p); err != nil {
			return err
		}
		l.Jet = &j
		st.lireLance(&l)
		e.Lance, e.Permises = &l, st.permises(t, &j)
		if err := st.reste(r); err != nil {
			return err
		}
		st.log(fmt.Sprintf("%s dépense %s : %s → %s ; dégâts %d → %d.", gras(t.Nom), strings.Join(l.Depenses, ", "), l.Calc, strings.ToLower(l.Palier), e.Avant, *r.Final), "etat")
		return st.prevoir(r)
	})
}

// effetsDuCoup : ce que le coup lui-même change, une fois v points subis.
func (st *Etat) effetsDuCoup(r *Resultat, v int) (out []EffetPret, err error) {
	def := st.rg.Attaque(r.Type)
	if def == nil || len(def.Effets) == 0 || r.Jet == nil {
		return nil, nil
	}
	lu := r.lireCoup()
	lu["subis"] = v
	ctx := st.contexteCoup(r, lu)
	for i, x := range def.Effets {
		ou := fmt.Sprintf("effets.%d.", i)
		if f := st.duCoup(r.Type, ou+"si"); f != nil {
			oui, err := f.Booleen(ctx)
			if err != nil {
				return nil, refusDuJet(err)
			}
			if !oui {
				continue
			}
		}
		n, err := st.duCoup(r.Type, ou+"valeur").Entier(ctx)
		if err != nil {
			return nil, refusDuJet(err)
		}
		c := st.Cbts[r.Att]
		if x.Qui == "cible" {
			c = st.Cbts[r.Cible]
		}
		if e, ok := st.effetPret(c, x.Ressource, x.Reserve, n); ok {
			out = append(out, e)
		}
	}
	return out, nil
}

// finirCoup : v points sont subis : ce que coûtait un encaissement sans choix, l'état d'un encaissement
// raté, et les effets du coup, recalculés sur ce qui est vraiment subi.
func (st *Etat) finirCoup(r *Resultat, t *Combattant, v int) (err error) {
	if e := r.Encaissement; e != nil {
		if e.Auto && e.Impossible == "" {
			st.payer(t, e.Cout)
		}
		if x := st.rg.Attaque(r.Type); e.Lance != nil && !e.Reussi && x != nil && x.Encaissement != nil && x.Encaissement.Echec != nil {
			st.poserEtatCapacite(t, st.rg.nomEtatDe(x.Encaissement.Echec.Etat), x.Encaissement.Echec.Duree)
		}
		if e.Permises != nil {
			y := *e
			y.Permises = nil
			r.Encaissement = &y
		}
	}
	if r.SansDm && r.EffetsFaits { // déjà partis avec ceux du palier
		r.EffetsCoup = nil
		return nil
	}
	if r.SansDm && r.Jet != nil { // ils s'y montraient comme si rien n'était subi
		if r.Effets, err = st.effetsDuJet(r.Jet, st.Cbts[r.Att], t); err != nil {
			return err
		}
	}
	r.EffetsCoup, err = st.effetsDuCoup(r, v)
	return err
}

// nomEtatDe : le nom d'un état du pack.
func (rg *Regles) nomEtatDe(cle string) string {
	if c := rg.Pack.Combat; c != nil {
		for _, x := range c.Etats {
			if x.Cle == cle {
				return x.Nom
			}
		}
	}
	return cle
}

// ---------------------------------------------------------------- zone, par palier

// ModePalier : ce qu'un palier de la sauvegarde fait des dégâts d'une zone.
type ModePalier struct {
	Palier Nomme `json:"palier"`
	Mode   Nomme `json:"mode"`
}

// siPalier : les modes par palier d'une zone, dans l'ordre du jet.
func (rg *Regles) siPalier(z *modele.Zone, jet string) (out []ModePalier) {
	for _, p := range rg.paliers(jet) {
		k, ok := z.SiPalier[p.Cle]
		if !ok {
			continue
		}
		m := Nomme{k, "aucun dégât"}
		if x, i := rg.modeDegats(k); i >= 0 {
			m.Nom = x.Nom
		}
		out = append(out, ModePalier{p, m})
	}
	return out
}

// issue : le mode que sa sauvegarde donne à cette cible (« aucun » : elle ne subit rien ; vide : tout), et
// comment le dire.
func (z *ResultatZone) issue(l *LigneZone) (mode, titre string) {
	if z.Sauvegarde == nil || l.Sauvegarde == nil {
		return "", ""
	}
	if j := l.Sauvegarde.Jet; j != nil {
		for _, x := range z.Sauvegarde.SiPalier {
			if x.Palier.Cle == j.Verdict.Cle {
				return x.Mode.Cle, "Sauvegarde, " + x.Palier.Nom
			}
		}
	}
	if l.Sauvegarde.Reussi {
		return z.Sauvegarde.SiReussie, "Sauvegarde réussie"
	}
	return "", ""
}

// ---------------------------------------------------------------- initiative lancée

// JetInitiative : l'initiative d'un combattant, telle qu'elle est sortie ou que le MJ l'a donnée.
type JetInitiative struct {
	Total int    `json:"total"`
	Calc  string `json:"calc,omitempty"`
}

func (rg *Regles) jetInitiative() *pack.InitiativeJet {
	if rg.Pack.Combat == nil {
		return nil
	}
	return rg.Pack.Combat.InitiativeJet
}

// lancerInitiative : celle de c. saisie : ses vrais dés (nil : lancés ici).
func (st *Etat) lancerInitiative(c *Combattant, saisie []int, p Action) error {
	n := 0
	if f := st.rg.prog.Formule("combat.initiative"); f != nil {
		var err error
		if n, err = f.Entier(formules.Contexte{Valeurs: st.effectives(c), ModDe: st.rg.modDe(c)}); err != nil {
			return refusDuJet(err)
		}
	}
	l, err := st.lancerPour(c, nil, st.rg.jetInitiative().Jet, "Initiative", map[string]any{"valeur": n, "bonus": n, "divers": p.Divers}, p.Variantes, p.Parametres, saisie)
	if err != nil {
		return err
	}
	if l.Jet.Attend() {
		return ErrAction("Ce jet laisse choisir ses dés : il ne sert pas à l'initiative.")
	}
	calc := st.rg.montrerDes(l.Jet.Resultat)
	if l.Jet.Modificateur != 0 {
		calc += " " + signe(l.Jet.Modificateur)
	}
	c.Init = &JetInitiative{Total: l.Total, Calc: calc}
	return nil
}

// lancerInitiatives : celles de ces combattants, et la ligne du journal (vide : le pack n'en demande pas).
// Dés virtuels coupés, ou valeur inconnue : elle reste à saisir.
func (st *Etat) lancerInitiatives(cbts []*Combattant) string {
	if st.rg.jetInitiative() == nil || len(cbts) == 0 {
		return ""
	}
	var l []string
	for _, c := range cbts {
		c.Init = nil
		if !st.saisie {
			_ = st.lancerInitiative(c, nil, Action{}) // refusée : elle reste à saisir
		}
		l = append(l, c.texteInitiative())
	}
	return "Initiative : " + strings.Join(l, ", ") + "."
}

func (c *Combattant) texteInitiative() string {
	if c.Init == nil {
		return gras(c.Nom) + " à saisir"
	}
	s := fmt.Sprintf("%s %d", gras(c.Nom), c.Init.Total)
	if c.Init.Calc != "" && c.Init.Calc != strconv.Itoa(c.Init.Total) {
		s += " (" + c.Init.Calc + ")"
	}
	return s
}

// relancerInitiative : « initiative » : celle d'un combattant (id), relancée, saisie dé par dé, ou donnée
// (valeur) ; sans id, celle de tous. L'ordre suit ; le tour en cours reste.
func (st *Etat) relancerInitiative(p Action) error {
	if st.rg.jetInitiative() == nil {
		return ErrAction("L'initiative ne se lance pas avec les règles de cet univers.")
	}
	var l []*Combattant
	if p.ID != "" {
		c, err := st.get(p.ID)
		if err != nil {
			return err
		}
		l = []*Combattant{c}
	} else {
		for _, id := range st.Ordre {
			l = append(l, st.Cbts[id])
		}
	}
	var dit []string
	for _, c := range l {
		saisie := p.Saisies[c.ID]
		if p.ID != "" && saisie == nil {
			saisie = p.saisie()
		}
		var err error
		switch {
		case p.ID != "" && len(p.Valeur) > 0 && string(p.Valeur) != "null":
			var n int
			if json.Unmarshal(p.Valeur, &n) != nil || n < -9999 || n > 9999 {
				return ErrAction("L'initiative est un nombre entier.")
			}
			c.Init = &JetInitiative{Total: n}
		case st.saisie && saisie == nil:
			return ErrAction("Saisissez l'initiative de " + c.Nom + ", lancée à la table.")
		default:
			err = st.lancerInitiative(c, saisie, p)
		}
		if err != nil {
			return err
		}
		dit = append(dit, c.texteInitiative())
	}
	if len(st.Ordre) > 0 {
		st.Trier()
	}
	st.log("Initiative : "+cmp.Or(strings.Join(dit, ", "), "personne")+".", "")
	return nil
}
