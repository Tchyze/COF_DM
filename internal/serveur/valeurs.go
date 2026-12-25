package serveur

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/pack"
	"github.com/Tchyze/cof_dm/internal/store"
)

// Ce que le pack apporte à une feuille (bonus des voies, champs que posent le métier et l'origine), et
// ce qu'un joueur en voit.

// champFiche : le champ de la fiche PJ qui porte le nom d'un élément de ce champ du pack (les champs
// de la fiche ne changent de nom qu'au lot 4 de l'ADR 0001).
var champFiche = map[string]string{"origine": "peuple", "metier": "profil"}

// apportsDe : les bonus permanents des capacités atteintes dans les voies liées à la bibliothèque
// (même ref, sinon même nom ; une voie libre n'en donne aucun), et les champs que posent les éléments
// que désigne la fiche du PJ.
func (s *Serveur) apportsDe(e store.Entite, voies []fiches.Voie) fiches.Apports {
	lu := s.store.Pack()
	var portes []pack.Element
	if lu.Pack != nil {
		for _, x := range lu.Pack.Elements() {
			if len(x.Champs) > 0 && designeParFiche(lu.Pack, x, e) {
				portes = append(portes, x)
			}
		}
	}
	return apportsDans(lu, s.cachesDe(lu.Pack), voies, portes)
}

// apportsDans : les mêmes, d'un pack lu ; portes : les éléments que le PJ a en plus de ses voies.
func apportsDans(lu store.PackLu, tus caches, voies []fiches.Voie, portes []pack.Element) fiches.Apports {
	var a fiches.Apports
	for _, v := range voies {
		lib := voieLiee(lu.Voies, v)
		if lib == nil {
			continue
		}
		for r := 0; r < v.Rang && r < len(lib.Rangs); r++ {
			for _, b := range lu.Regles.BonusDuRang(lib.Element, r) {
				b.Rang, b.Capacite, b.Voie, b.RangCapa = v.Rang, lib.Rangs[r].Nom, lib.Nom, r+1
				b.Reserve = tus.cite(b.Formule())
				a.Effets = append(a.Effets, b)
			}
		}
	}
	for _, x := range portes {
		if len(x.Champs) > 0 {
			if a.Champs == nil {
				a.Champs = map[string]any{}
			}
			maps.Copy(a.Champs, x.Champs)
		}
	}
	return a
}

// designeParFiche : la fiche du PJ porte le nom de cet élément (son métier, son origine).
func designeParFiche(p *pack.Pack, x pack.Element, e store.Entite) bool {
	v, _ := e.Data[champFiche[champPJ(p, x.Type)]].(string)
	return pack.Cle(v) != "" && pack.Cle(v) == pack.Cle(x.Nom)
}

// deriver : la feuille recalculée, avec ce que lui apportent ses voies et la fiche du PJ.
func (s *Serveur) deriver(e store.Entite, f *fiches.Feuille) {
	f.PrendreApports(s.apportsDe(e, f.Voies))
	f.Deriver(niveauDe(e), s.regles())
}

// normaliser valide une feuille reçue ou changée. voies : les siennes ; avant : celle qui est rangée
// (nil : aucune), dont ce qui manque reste à saisir.
func (s *Serveur) normaliser(e store.Entite, raw []byte, voies []fiches.Voie, avant *fiches.Feuille, garder func(*fiches.Feuille)) (*fiches.Feuille, error) {
	a := s.apportsDe(e, voies)
	a.Avant, a.Garder = avant, garder
	f, err := fiches.NormaliserFeuille(raw, niveauDe(e), s.regles(), a)
	if err != nil {
		return nil, err
	}
	if err := tablesConnues(s.store.Pack().Pack, armesDe(f), armesDe(avant)); err != nil {
		return nil, fiches.ErrValidation{Msg: err.Error()}
	}
	if err := s.desConnus(armesDe(f), armesDe(avant)); err != nil {
		return nil, fiches.ErrValidation{Msg: err.Error()}
	}
	return f, nil
}

// ciblesConnues refuse un effet qui vise une valeur ou une ressource que le pack n'a pas ; sans pack,
// rien n'est refusé. deja : les cibles que la fiche portait déjà.
func ciblesConnues(rg *fiches.Regles, eff *modele.Effet, deja map[string]bool) error {
	if eff == nil || !rg.Chiffree() {
		return nil
	}
	for _, b := range eff.Bonus {
		if !rg.CibleConnue(b.Cible) && !deja[b.Cible] {
			return fmt.Errorf("le pack système n'a pas de valeur « %s »", b.Cible)
		}
	}
	for _, i := range append(slices.Clone(eff.Immediat), recurrents(eff)...) {
		if !rg.RessourceConnue(i.Cible) && !deja[i.Cible] {
			return fmt.Errorf("le pack système n'a pas de ressource « %s »", i.Cible)
		}
	}
	return nil
}

func recurrents(e *modele.Effet) []modele.Immediat {
	if e == nil || e.Recurrent == nil {
		return nil
	}
	return []modele.Immediat{*e.Recurrent}
}

// ciblesDe : toutes les cibles et tous les types d'attaque des chiffres d'un objet.
func ciblesDe(c modele.ChiffresObjet) map[string]bool {
	out := map[string]bool{}
	for _, b := range c.Bonus {
		out[b.Cible] = true
	}
	if a := c.Arme; a != nil {
		out["attaque."+a.Type] = true
		out["type_degats."+a.TypeDegats] = true
		for _, p := range a.Parts {
			out["type_degats."+p.TypeDegats] = true
		}
	}
	if u := c.Utilisation; u != nil && u.Effet != nil {
		for _, b := range u.Effet.Bonus {
			out[b.Cible] = true
		}
		for _, i := range append(slices.Clone(u.Effet.Immediat), recurrents(u.Effet)...) {
			out[i.Cible] = true
		}
	}
	return out
}

// objetConnu refuse sur une fiche « Objet » un chiffre dont le pack n'a pas la valeur, sauf si la
// fiche le portait déjà (avant : ses données ; nil : une fiche neuve).
func (s *Serveur) objetConnu(data, avant map[string]any) error {
	rg := s.regles()
	if data["equipement"] == nil || !rg.Chiffree() {
		return nil
	}
	v, err := modele.NormaliserEquipement(data["equipement"])
	if err != nil {
		return nil // la validation de la fiche le dira
	}
	c, deja := fiches.ChiffresDe(v), ciblesDe(fiches.ChiffresDe(avant["equipement"]))
	for _, b := range c.Bonus {
		if !rg.CibleConnue(b.Cible) && !deja[b.Cible] {
			return fmt.Errorf("Chiffres : le pack système n'a pas de valeur « %s ».", b.Cible)
		}
	}
	if a := c.Arme; a != nil && a.Type != "" && !rg.AttaqueConnue(a.Type) && !deja["attaque."+a.Type] {
		return fmt.Errorf("Chiffres : le pack système n'a pas de type d'attaque « %s ».", a.Type)
	}
	if a := c.Arme; a != nil {
		types := []string{a.TypeDegats}
		for _, p := range a.Parts {
			types = append(types, p.TypeDegats)
		}
		for _, t := range types {
			if _, ok := rg.Pack.TypeDegats(t); !ok && t != "" && t != modele.SansType && !deja["type_degats."+t] {
				return fmt.Errorf("Chiffres : le pack système n'a pas de type de dégâts « %s ».", t)
			}
		}
	}
	if a := c.Arme; a != nil {
		var portees []fiches.Attaque
		if x := fiches.ChiffresDe(avant["equipement"]).Arme; x != nil {
			portees = []fiches.Attaque{{Type: x.Type, Dm: x.Dm, Parts: x.Parts, Tables: x.Tables, ValeursArme: x.ValeursArme}}
		}
		arme := []fiches.Attaque{{Nom: "Chiffres", Type: a.Type, Dm: a.Dm, Parts: a.Parts, Tables: a.Tables, ValeursArme: a.ValeursArme}}
		if err := tablesConnues(rg.Pack, arme, portees); err != nil {
			return err
		}
		if err := s.desConnus(arme, portees); err != nil {
			return err
		}
	}
	if c.Utilisation != nil {
		if err := ciblesConnues(rg, c.Utilisation.Effet, deja); err != nil {
			return fmt.Errorf("Utilisation : %v.", err)
		}
	}
	return nil
}

// ---------------------------------------------------------------- vue

// reglesDeFeuille : les parties du pack dont l'écran de la feuille se sert (nil : pas de pack).
func reglesDeFeuille(p *pack.Pack) *pack.Pack {
	if p == nil {
		return nil
	}
	x := *p.ReglesSeules()
	x.Combat, x.Creatures, x.Rencontre, x.Jets, x.Listes = degatsDuPack(p, false), nil, nil, nil, nil
	return &x
}

// joueur retire de la vue m d'une feuille tout ce qui montre un champ réservé au MJ, ou une valeur
// qui en dépend : sa valeur, ses bonus, ses textes, et le détail des valeurs qui le lisent. p nil : le
// pack a été retiré.
func (c caches) joueur(m map[string]any, p *pack.Pack) {
	table := func(v any, prefixe string) {
		t, _ := v.(map[string]any)
		for k := range t {
			if c.tue(prefixe + k) {
				delete(t, k)
			}
		}
	}
	table(m["champs"], "champ.")
	table(m["champs_effectifs"], "champ.")
	table(m["divers"], "v.")
	table(m["competences"], "comp.")
	table(m["valeurs"], "")
	table(m["bourse"], "monnaie.")
	// la somme des bonus « critique sur » n'est pas un total : elle ne sert qu'au combat
	if t, _ := m["valeurs"].(map[string]any); t != nil {
		delete(t, fiches.CleBonusCrit)
	}
	table(m["erreurs"], "")
	if t, _ := m["erreurs"].(map[string]any); t != nil {
		maps.DeleteFunc(t, func(_ string, v any) bool { x, _ := v.(string); return c.nomme(x) || c.cite(x) })
	}
	if l, _ := m["resistances"].([]any); l != nil {
		m["resistances"] = slices.DeleteFunc(l, func(x any) bool {
			r, _ := x.(map[string]any)
			return c.tue(fmt.Sprintf("resiste.%v.%v", r["type"], r["mode"]))
		})
	}
	if l, ok := m["inconnues"].([]string); ok {
		m["inconnues"] = slices.DeleteFunc(l, c.tue)
	}
	for _, k := range []string{"a_saisir", "incalculables"} {
		if l, ok := m[k].([]string); ok {
			m[k] = slices.DeleteFunc(l, c.tue)
		}
	}
	liste := func(v any) []any {
		l, _ := v.([]any)
		return slices.DeleteFunc(l, func(x any) bool {
			b, _ := x.(map[string]any)
			s, _ := b["cible"].(string)
			t, _ := b["formule"].(string)
			if r, _ := b["reserve"].(bool); r || c.tue(s) || c.cite(t) {
				return true
			}
			if l, _ := b["vise"].([]any); l != nil {
				b["vise"] = slices.DeleteFunc(l, func(k any) bool { x, _ := k.(string); return c.tue(x) })
			}
			return false
		})
	}
	bonus := func(v any) {
		if x, _ := v.(map[string]any); x["bonus"] != nil {
			x["bonus"] = liste(x["bonus"])
		}
	}
	effetDe := func(x map[string]any) {
		u, _ := x["utilisation"].(map[string]any)
		bonus(u["effet"])
	}
	// un montant tiré d'une valeur réservée se lirait aussi dans l'écart entre une valeur et sa base
	reserve := func(v any) (oui, arme bool) {
		l, _ := v.([]any)
		for _, x := range l {
			b, _ := x.(map[string]any)
			if r, _ := b["reserve"].(bool); r {
				s, _ := b["cible"].(string)
				oui, arme = true, arme || strings.HasPrefix(s, "arme.") || strings.HasPrefix(s, "degats")
			}
		}
		return oui, arme
	}
	armeReservee := false
	if l, _ := m["effets_actifs"].([]any); l != nil {
		for _, x := range l {
			a, _ := x.(map[string]any)
			_, arme := reserve(a["bonus"])
			armeReservee = armeReservee || arme
		}
	}
	if e, _ := m["effets"].(map[string]any); e != nil {
		if oui, _ := reserve(e["detail"]); oui {
			e["base"], e["bonus"], e["detail"] = map[string]any{}, map[string]any{}, []any{} // les totaux seuls
			delete(e, "sources")
		}
		table(e["base"], "")
		table(e["bonus"], "")
		table(e["sources"], "")
		e["detail"] = liste(e["detail"])
	}
	lignes := func(v any, faire func(map[string]any)) {
		l, _ := v.([]any)
		for _, x := range l {
			if y, ok := x.(map[string]any); ok {
				faire(y)
			}
		}
	}
	// les tables d'une arme ne servent qu'au combat, que mène le MJ
	sansTables := func(o map[string]any) {
		if a, _ := o["arme"].(map[string]any); a != nil {
			delete(a, "tables")
		}
	}
	lignes(m["inventaire"], func(o map[string]any) { bonus(o); effetDe(o); sansTables(o) })
	lignes(m["effets_actifs"], func(o map[string]any) { bonus(o) })
	// un texte rangé peut nommer ce qui est réservé, ou l'a été avec un autre pack
	taire := func(o map[string]any, cle string) {
		x, _ := o[cle].(string)
		if r, _ := o["reserve"].(bool); r || c.nomme(x) {
			delete(o, cle)
		}
		delete(o, "reserve")
	}
	lignes(m["propositions"], func(o map[string]any) { taire(o, "texte") })
	lignes(m["usages"], func(o map[string]any) {
		taire(o, "texte")
		if x, _ := o["ligne"].(map[string]any); x != nil {
			bonus(x)
			effetDe(x)
			sansTables(x)
		}
		lignes(o["remplaces"], func(y map[string]any) { bonus(y) })
	})
	// le détail des DM nomme la valeur qu'ajoute le type d'attaque
	parlants := map[string]bool{}
	if p != nil {
		for _, a := range p.Attaques {
			parlants[a.Cle] = !c.cite(a.DegatsPlus)
		}
	}
	lignes(m["attaques"], func(a map[string]any) {
		delete(a, "tables")
		if t, _ := a["type"].(string); !parlants[t] || armeReservee {
			delete(a, "dm_detail")
		}
		if armeReservee {
			delete(a, "temp")
			delete(a, "bonus_temp")
			delete(a, "dm_temp")
		}
	})
	// de même, le détail des gains d'une montée
	secrets := c.gains(p)
	lignes(m["niveaux"], func(n map[string]any) {
		lignes(n["gains"], func(g map[string]any) {
			if k, _ := g["ressource"].(string); secrets[k] {
				delete(g, "jet")
			}
			taire(g, "jet")
		})
	})
	// et ce que coûtent ou demandent les rangs : ni le chiffre, ni les points qui le laisseraient déduire
	coutTu, permisTu := c.rangs(p)
	if coutTu {
		delete(m, "points_capacite")
		lignes(m["niveaux"], func(n map[string]any) {
			delete(n, "points")
			delete(n, "reste")
		})
	}
	if x, ok := m["montee_prevue"].(*fiches.MonteePrevue); ok && x != nil {
		y := *x
		y.Gains = nil
		for _, g := range x.Gains {
			if secrets[g.Ressource] {
				if !g.Demande {
					continue
				}
				g.Formule = ""
			}
			y.Gains = append(y.Gains, g)
		}
		if y.Gains == nil {
			y.Gains = []fiches.GainPrevu{}
		}
		if coutTu {
			y.Points = p.Progression.Points
		}
		if coutTu || permisTu {
			y.Rangs = make([][]fiches.RangPrevu, len(x.Rangs))
			for i, l := range x.Rangs {
				y.Rangs[i] = slices.Clone(l)
				for k := range y.Rangs[i] {
					if coutTu {
						y.Rangs[i][k].Cout = nil
					}
					if permisTu {
						y.Rangs[i][k].Permis, y.Rangs[i][k].Niveau = nil, 0
					}
				}
			}
		}
		m["montee_prevue"] = &y
	}
}

// rangs : le coût d'un rang, ou le niveau qu'il demande, dépend d'une valeur réservée.
func (c caches) rangs(p *pack.Pack) (cout, permis bool) {
	if p == nil || p.Progression == nil {
		return false, false
	}
	return c.cite(p.Progression.CoutRang), c.cite(p.Progression.RangPermis)
}

// gains : les ressources dont un gain de niveau lit un champ réservé.
func (c caches) gains(p *pack.Pack) map[string]bool {
	out := map[string]bool{}
	if p != nil && p.Progression != nil {
		for _, g := range p.Progression.Gains {
			if c.cite(g.Formule) {
				out[strings.TrimSuffix(strings.TrimPrefix(g.Cible, "ressource."), ".max")] = true
			}
		}
	}
	return out
}

// effetVisible : l'effet sans ses bonus sur une valeur réservée (eff ne change pas).
func (c caches) effetVisible(eff *modele.Effet) *modele.Effet {
	if eff == nil || !slices.ContainsFunc(eff.Bonus, func(b modele.BonusEffet) bool { return c.tue(b.Cible) || c.cite(b.Formule) }) {
		return eff
	}
	x := *eff
	x.Bonus = slices.DeleteFunc(slices.Clone(eff.Bonus), func(b modele.BonusEffet) bool { return c.tue(b.Cible) || c.cite(b.Formule) })
	return &x
}

// garderReserves : ce qu'un joueur ne voit pas de sa feuille y reste tel qu'avant quand il l'écrit.
func (c caches) garderReserves(f, avant *fiches.Feuille) {
	if avant == nil {
		avant = fiches.FeuilleNeuve(nil)
	}
	garderTables(f, avant)
	f.Champs = garder(c, "champ.", f.Champs, avant.Champs)
	f.Divers = garder(c, "v.", f.Divers, avant.Divers)
	f.Competences = garder(c, "comp.", f.Competences, avant.Competences)
	tue := func(r modele.Resistance) bool { return c.tue("resiste." + r.Type + "." + r.Mode) }
	f.Resistances = slices.DeleteFunc(slices.Clone(f.Resistances), tue)
	for _, r := range avant.Resistances {
		if tue(r) {
			f.Resistances = append(f.Resistances, r)
		}
	}
}

// garderTables : un joueur ne voit pas les tables de ses armes ; elles suivent la ligne de même rang et de
// même nom, sinon la seule de ce nom.
func garderTables(f, avant *fiches.Feuille) {
	f.Attaques = slices.Clone(f.Attaques)
	for i := range f.Attaques {
		a := &f.Attaques[i]
		a.Tables = nil
		if i < len(avant.Attaques) && avant.Attaques[i].Nom == a.Nom {
			a.Tables = avant.Attaques[i].Tables
			continue
		}
		var memes []fiches.Attaque
		for _, x := range avant.Attaques {
			if x.Nom == a.Nom {
				memes = append(memes, x)
			}
		}
		if len(memes) == 1 {
			a.Tables = memes[0].Tables
		}
	}
}

// garder : la table reçue, où les clés non montrées ont leur valeur d'avant.
func garder[M ~map[string]V, V any](c caches, genre string, recue, avant M) M {
	out := M{}
	for k, v := range recue {
		if !c.tue(genre + k) {
			out[k] = v
		}
	}
	for k, v := range avant {
		if c.tue(genre + k) {
			out[k] = v
		}
	}
	return out
}

// msgReserve remplace un refus qui citerait une valeur réservée au MJ.
const msgReserve = "Ce n'est pas possible avec cette feuille : voyez avec le MJ."

// erreurJoueur : un refus de la feuille répondu à un joueur, sans rien de réservé. tait : ce que le
// refus chiffre dépend d'une valeur réservée.
func (s *Serveur) erreurJoueur(w http.ResponseWriter, err error, tait bool) {
	var ev fiches.ErrValidation
	if c := s.cachesDe(s.store.Pack().Pack); errors.As(err, &ev) && (tait || c.nomme(ev.Error()) || c.cite(ev.Error())) {
		erreur(w, 422, msgReserve)
		return
	}
	erreurFiche(w, err)
}

// figerBonus : les bonus de l'effet, chiffrés pour ce PJ ; ceux dont la formule lit une valeur
// réservée au MJ sont marqués, pour que le joueur n'en voie pas le montant.
func (s *Serveur) figerBonus(f *fiches.Feuille, l []modele.BonusEffet, niveau, rang int) ([]fiches.BonusActif, error) {
	lu := s.store.Pack()
	tus := s.cachesDe(lu.Pack)
	var out []fiches.BonusActif
	for _, b := range l {
		x, err := f.FigerBonus([]modele.BonusEffet{b}, niveau, rang, s.regles())
		if err != nil {
			return nil, err
		}
		for i := range x {
			x[i].Reserve = tus.cite(b.Formule)
		}
		out = append(out, x...)
	}
	return out, nil
}
