package fiches

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Tchyze/cof_dm/internal/pack"
)

// Montée de niveau. Le niveau reste sur la fiche du PJ ; la feuille garde l'historique des montées
// (Niveaux), assez précis pour défaire la dernière : gains, rangs pris, points gardés avant.

// Montee : une ligne de l'historique des niveaux.
type Montee struct {
	Niveau int          `json:"niveau"` // le niveau atteint
	Quand  float64      `json:"quand"`
	Gains  []GainPris   `json:"gains,omitempty"`  // ce que gagne le maximum des ressources
	Rangs  []RangPris   `json:"rangs,omitempty"`  // rangs pris dans les voies de la feuille
	Points int          `json:"points,omitempty"` // points de capacité dépensés
	Reste  int          `json:"reste,omitempty"`  // points de capacité gardés avant cette montée
	Etapes []EtapeFaite `json:"etapes,omitempty"` // ce que le joueur a noté aux étapes en plus
}

// GainPris : ce qu'a gagné le maximum d'une ressource, et son détail (« d8[5] + 2 (CON) » ; vide :
// saisi).
type GainPris struct {
	Ressource string `json:"ressource"`
	Valeur    int    `json:"valeur"`
	Jet       string `json:"jet,omitempty"`
	Reserve   bool   `json:"reserve,omitempty"` // le jet cite une valeur réservée au MJ
}

// Gain : ce que la montée a donné à cette ressource.
func (m *Montee) Gain(ressource string) int {
	n := 0
	for _, g := range m.Gains {
		if g.Ressource == ressource {
			n += g.Valeur
		}
	}
	return n
}

// EtapeFaite : une étape en plus de la montée et ce que le joueur y a noté (ajouté aux capacités).
type EtapeFaite struct {
	Cle     string `json:"cle"`
	Libelle string `json:"libelle"`
	Texte   string `json:"texte"`
}

// ChoixMontee : ce que le joueur (ou le MJ) choisit en passant un niveau : les dés lancés en vrai
// (Des, un par gain qui en demande, dans l'ordre du pack), ou ce que gagne la ressource de vie quand
// le pack ne donne aucun gain (Vie), les rangs pris, et ce qu'il note aux étapes en plus (par clé).
type ChoixMontee struct {
	Des    []int             `json:"des"`
	Vie    *int              `json:"vie"`
	Rangs  []ChoixRang       `json:"rangs"`
	Etapes map[string]string `json:"etapes"`
}

// RangPris : une voie passée du rang De au rang A, avec les capacités débloquées.
type RangPris struct {
	Voie      string   `json:"voie"`
	Ref       string   `json:"ref,omitempty"`
	De        int      `json:"de"`
	A         int      `json:"a"`
	Capacites []string `json:"capacites,omitempty"`
}

// ChoixRang : un rang demandé à la montée : la voie (son rang dans la liste de la feuille) et le
// rang qu'elle atteint.
type ChoixRang struct {
	Voie int `json:"voie"`
	Rang int `json:"rang"`
}

// GainPrevu : un gain de la prochaine montée ; De : le dé à lancer (« » : aucun). Sans dé, Valeur
// est ce qu'il donnera.
type GainPrevu struct {
	Ressource string `json:"ressource"`
	Nom       string `json:"nom"`
	Formule   string `json:"formule"`
	De        string `json:"de,omitempty"`
	Demande   bool   `json:"demande_de"` // un dé est attendu, même si la feuille n'a pas encore le sien
	Min       int    `json:"min,omitempty"`
	Valeur    int    `json:"valeur"`
}

// RangPrevu : ce que coûte un rang, et le niveau qu'il demande (0 : aucun niveau ne le permet).
// Cout et Permis à nil : la vue d'un joueur, quand le pack les calcule avec une valeur réservée au MJ.
type RangPrevu struct {
	Rang   int   `json:"rang"`
	Cout   *int  `json:"cout,omitempty"`
	Permis *bool `json:"permis,omitempty"`
	Niveau int   `json:"niveau,omitempty"`
}

// MonteePrevue : ce que l'écran de montée montre avant le choix. Rangs : ceux de chaque voie de la
// feuille au-dessus de son rang actuel.
type MonteePrevue struct {
	Niveau int           `json:"niveau"`
	Gains  []GainPrevu   `json:"gains"`
	Rangs  [][]RangPrevu `json:"rangs"`
	Points int           `json:"points"` // à dépenser, points gardés compris
}

func (rg *Regles) progression() *pack.Progression {
	if rg == nil || rg.Pack.Progression == nil {
		return &pack.Progression{}
	}
	return rg.Pack.Progression
}

// contexteAu : les valeurs de la feuille, bonus compris, comme si le PJ était à ce niveau.
func (f *Feuille) contexteAu(niveau int, rg *Regles) contexte {
	bonus, _, inconnus := f.resoudre(niveau, rg)
	c, _ := f.calculer(niveau, rg, bonus, inconnus)
	return c
}

// coutRang : ce que coûte ce rang d'une voie de cette origine, et s'il est permis à ce niveau.
func (rg *Regles) coutRang(c contexte, niveau int, origine string, rang int) (cout int, permis bool, err error) {
	cout, permis = 1, true
	p := rg.progression()
	if p.CoutRang == "" && p.RangPermis == "" {
		return cout, permis, nil
	}
	x := maps.Clone(c)
	x["niveau"], x["rang"], x["origine"] = niveau, rang, origine
	if p.CoutRang != "" {
		if cout, err = rg.prog.Formule("progression.cout_rang").Entier(x.evaluer()); err != nil {
			return 0, false, err
		}
		cout = max(0, cout)
	}
	if p.RangPermis != "" {
		permis, err = rg.prog.Formule("progression.rang_permis").Booleen(x.evaluer())
	}
	return cout, permis, err
}

// niveauPour : le premier niveau, à partir de celui donné, qui permet ce rang (0 : aucun). La recherche
// s'arrête cent niveaux plus haut, quoi que dise le pack : l'écran la refait pour chaque rang.
func (rg *Regles) niveauPour(c contexte, niveau int, origine string, rang int) int {
	if rg.progression().RangPermis == "" {
		return niveau
	}
	haut := niveau + pack.NiveauMax
	if n := rg.NiveauMax(); n > 0 {
		haut = min(haut, n)
	}
	f, x := rg.prog.Formule("progression.rang_permis"), maps.Clone(c)
	x["rang"], x["origine"] = rang, origine
	for n := niveau; n <= haut; n++ {
		x["niveau"] = n
		if ok, err := f.Booleen(x.evaluer()); err == nil && ok {
			return n
		}
	}
	return 0
}

// Prevoir : ce que donnera la montée à ce niveau (nil sans règles chiffrées, ou s'il reste des valeurs à
// saisir).
func (f *Feuille) Prevoir(niveau int, rg *Regles) *MonteePrevue {
	if !rg.Chiffree() {
		return nil
	}
	p, c := rg.progression(), f.contexteAu(niveau, rg)
	if f.monteeBloquee(c, rg) {
		return nil
	}
	m := &MonteePrevue{Niveau: niveau, Gains: []GainPrevu{}, Rangs: [][]RangPrevu{}}
	if p.Points > 0 {
		m.Points = p.Points + f.PointsCapacite
	}
	for i, g := range p.Gains {
		cle, _ := ressourceDe(g.Cible)
		x := GainPrevu{Ressource: cle, Nom: rg.NomCible(cle), Formule: g.Formule, Min: g.Min, Demande: g.De != ""}
		if g.De != "" {
			x.De = f.texteChamp(rg, g.De)
		} else {
			x.Valeur = max(0, g.Min, c.entier(rg.prog.Formule(fmt.Sprintf("progression.gains.%d.formule", i)), "", nil))
		}
		m.Gains = append(m.Gains, x)
	}
	for _, v := range f.Voies {
		l := []RangPrevu{}
		haut, _ := rg.rangMax(v.Origine)
		for r := v.Rang + 1; r <= haut; r++ {
			cout, permis, err := rg.coutRang(c, niveau, v.Origine, r)
			permis = permis && err == nil
			x := RangPrevu{Rang: r, Cout: &cout, Permis: &permis, Niveau: niveau}
			if err != nil {
				x.Niveau = 0
			} else if !permis {
				x.Niveau = rg.niveauPour(c, niveau, v.Origine, r)
			}
			l = append(l, x)
		}
		m.Rangs = append(m.Rangs, l)
	}
	return m
}

// gains : ce que la montée au niveau donné ajoute au maximum des ressources, selon les formules du
// pack et les dés saisis ; sans formule, ce qui est saisi pour la ressource de vie.
func (f *Feuille) gains(c contexte, rg *Regles, choix ChoixMontee) ([]GainPris, error) {
	p := rg.progression()
	if len(p.Gains) == 0 {
		vie := rg.Vie()
		if vie == "" || rg.Pack.Ressources[rg.place["ressource."+vie]].Max != "" {
			return nil, nil
		}
		if choix.Vie == nil || *choix.Vie < 0 || *choix.Vie > 999 {
			return nil, invalide("%s gagnés : entre 0 et 999.", rg.NomCible(vie))
		}
		return []GainPris{{Ressource: vie, Valeur: *choix.Vie}}, nil
	}
	attendus := 0
	for _, g := range p.Gains {
		if g.De != "" {
			attendus++
		}
	}
	if len(choix.Des) != attendus {
		return nil, invalide("Dés : %d résultat%s attendu%s.", attendus, pluriel(attendus), pluriel(attendus))
	}
	var out []GainPris
	for i, g := range p.Gains {
		cle, _ := ressourceDe(g.Cible)
		formule, de := rg.prog.Formule(fmt.Sprintf("progression.gains.%d.formule", i)), ""
		if g.De != "" {
			de = f.texteChamp(rg, g.De)
			n := faces(de)
			if n == 0 {
				return nil, invalide("%s : choisissez d'abord un dé sur la feuille.", rg.NomCible(g.De))
			}
			v := choix.Des[0]
			choix.Des = choix.Des[1:]
			if v < 1 || v > n {
				return nil, invalide("%s (%s) : entre 1 et %d.", rg.NomCible(g.De), de, n)
			}
			c["de_saisi"] = v
		}
		v, err := formule.Entier(c.evaluer())
		if err != nil {
			return nil, invalide("%s : %v.", rg.NomCible(cle), err)
		}
		if v = max(0, v, g.Min); v == 0 && g.De == "" {
			continue // cette montée ne lui donne rien
		}
		x := GainPris{Ressource: cle, Valeur: v}
		if g.De != "" {
			x.Jet = rg.detailSomme(formule, c, "de_saisi", de)
			delete(c, "de_saisi")
		}
		out = append(out, x)
	}
	return out, nil
}

// ligneEtape : la ligne qu'une étape ajoute aux capacités de la feuille.
func ligneEtape(e EtapeFaite, niveau int) string {
	return fmt.Sprintf("%s (niveau %d) : %s", e.Libelle, niveau, e.Texte)
}

// Monter fait passer la feuille au niveau donné (le nouveau) : gains des ressources (dés saisis), rangs
// choisis dans ses voies au prix que disent les règles, étapes en plus. Elle renvoie la ligne ajoutée
// à l'historique ; en cas d'erreur, la feuille n'a pas changé.
func (f *Feuille) Monter(niveau int, c ChoixMontee, rg *Regles, quand float64) (*Montee, error) {
	p, ctx := rg.progression(), contexte{}
	var gains []GainPris
	if rg.Chiffree() {
		var err error
		ctx = f.contexteAu(niveau, rg)
		if f.monteeBloquee(ctx, rg) {
			return nil, f.exigerSaisie(rg)
		}
		if gains, err = f.gains(ctx, rg, c); err != nil {
			return nil, err
		}
	}
	ligne := &Montee{Niveau: niveau, Quand: quand, Gains: gains, Reste: f.PointsCapacite}
	for _, e := range p.Etapes {
		if !slices.Contains(e.Niveaux, niveau) {
			continue
		}
		t := strings.Join(strings.Fields(c.Etapes[e.Cle]), " ")
		if t == "" || len([]rune(t)) > 200 {
			return nil, invalide("%s : à noter (200 caractères au plus).", e.Nom)
		}
		ligne.Etapes = append(ligne.Etapes, EtapeFaite{Cle: e.Cle, Libelle: e.Nom, Texte: t})
	}
	vues := map[int]bool{}
	cout := 0
	for _, ch := range c.Rangs {
		if ch.Voie < 0 || ch.Voie >= len(f.Voies) || vues[ch.Voie] {
			return nil, invalide("Rangs : une voie inconnue ou choisie deux fois.")
		}
		vues[ch.Voie] = true
		v := f.Voies[ch.Voie]
		if ch.Rang <= v.Rang {
			return nil, invalide("%s : déjà au rang %d.", v.Nom, v.Rang)
		}
		if haut, _ := rg.rangMax(v.Origine); ch.Rang > haut {
			return nil, invalide("%s : rang %d au plus.", v.Nom, haut)
		}
		pris := RangPris{Voie: v.Nom, Ref: v.Ref, De: v.Rang, A: ch.Rang}
		for r := v.Rang + 1; r <= ch.Rang; r++ {
			prix, permis, err := rg.coutRang(ctx, niveau, v.Origine, r)
			switch {
			case err != nil:
				return nil, invalide("%s, rang %d : %v.", v.Nom, r, err)
			case !permis:
				if n := rg.niveauPour(ctx, niveau, v.Origine, r); n > 0 {
					return nil, invalide("%s : le rang %d demande le niveau %d.", v.Nom, r, n)
				}
				return nil, invalide("%s : le rang %d n'est pas permis.", v.Nom, r)
			}
			cout += prix
			if r <= len(v.Capacites) && strings.TrimSpace(v.Capacites[r-1]) != "" {
				pris.Capacites = append(pris.Capacites, v.Capacites[r-1])
			}
		}
		ligne.Rangs = append(ligne.Rangs, pris)
	}
	if p.Points > 0 {
		dispo := p.Points + f.PointsCapacite
		if cout > dispo {
			return nil, invalide("Rangs : %d point%s de capacité, il y en a %d.", cout, pluriel(cout), dispo)
		}
		ligne.Points = cout
		f.PointsCapacite = 0
		if p.Report {
			f.PointsCapacite = dispo - cout
		}
	}
	for _, ch := range c.Rangs {
		v := &f.Voies[ch.Voie]
		for len(v.Capacites) < ch.Rang {
			v.Capacites = append(v.Capacites, "")
		}
		v.Rang = ch.Rang
	}
	for _, g := range ligne.Gains {
		f.gagner(g.Ressource, g.Valeur)
	}
	for _, e := range ligne.Etapes {
		if f.Capacites != "" {
			f.Capacites += "\n"
		}
		f.Capacites += ligneEtape(e, niveau)
	}
	f.Niveaux = append(f.Niveaux, *ligne)
	f.NiveauAccorde = 0
	return ligne, nil
}

// gagner ajoute v (négatif : retire) au maximum saisi d'une ressource, et à sa valeur actuelle.
func (f *Feuille) gagner(cle string, v int) {
	x := f.Ressources[cle]
	x.Max += v
	if x.Actuel != nil {
		n := max(0, *x.Actuel+v)
		x.Actuel = &n
	}
	f.Ressources[cle] = x
}

// Annuler défait la dernière montée, si la fiche est encore au niveau qu'elle avait atteint et
// si ses voies n'ont pas bougé depuis. Elle renvoie la ligne retirée de l'historique.
func (f *Feuille) Annuler(niveau int, rg *Regles) (*Montee, error) {
	if len(f.Niveaux) == 0 {
		return nil, invalide("Aucune montée de niveau à annuler.")
	}
	m := f.Niveaux[len(f.Niveaux)-1]
	if m.Niveau != niveau {
		return nil, invalide("La dernière montée menait au niveau %d, la fiche est au niveau %d : corrigez à la main.", m.Niveau, niveau)
	}
	for _, g := range m.Gains {
		bas := 0
		if g.Ressource == rg.Vie() {
			bas = 1
		}
		if f.Ressources[g.Ressource].Max-m.Gain(g.Ressource) < bas {
			return nil, invalide("%s : le maximum a changé depuis la montée, corrigez à la main.", rg.NomCible(g.Ressource))
		}
	}
	idx := make([]int, len(m.Rangs))
	for i, r := range m.Rangs {
		idx[i] = -1
		for j, v := range f.Voies {
			if (r.Ref != "" && v.Ref == r.Ref) || (r.Ref == "" && pack.Cle(v.Nom) == pack.Cle(r.Voie)) {
				idx[i] = j
				break
			}
		}
		if idx[i] < 0 || f.Voies[idx[i]].Rang != r.A {
			return nil, invalide("%s a changé depuis la montée : corrigez à la main.", r.Voie)
		}
	}
	for i, r := range m.Rangs {
		f.Voies[idx[i]].Rang = r.De
	}
	for _, g := range m.Gains {
		f.gagner(g.Ressource, -g.Valeur)
	}
	// les lignes que ses étapes ont ajoutées aux capacités, si elles y sont encore
	for i := len(m.Etapes) - 1; i >= 0; i-- {
		l := ligneEtape(m.Etapes[i], m.Niveau)
		if k := strings.LastIndex(f.Capacites, l); k >= 0 {
			f.Capacites = strings.TrimRight(f.Capacites[:k], "\n") + f.Capacites[k+len(l):]
		}
	}
	f.PointsCapacite = m.Reste
	f.Niveaux = f.Niveaux[:len(f.Niveaux)-1]
	if len(f.Niveaux) == 0 {
		f.Niveaux = nil
	}
	return &m, nil
}

// verifierNiveaux : l'historique et les points gardés d'une feuille reçue.
func (f *Feuille) verifierNiveaux() error {
	if f.PointsCapacite < 0 || f.PointsCapacite > 999 {
		return invalide("points_capacite : entre 0 et 999.")
	}
	if f.NiveauAccorde < 0 || f.NiveauAccorde > 999 {
		return invalide("niveau_accorde : entre 0 et 999.")
	}
	if len(f.Niveaux) > 100 {
		return invalide("niveaux : cent montées au plus.")
	}
	for i, m := range f.Niveaux {
		if m.Niveau < 1 || len(m.Gains) > pack.ClesMax || m.Points < 0 || m.Reste < 0 || len(m.Rangs) > 40 || len(m.Etapes) > 12 {
			return invalide("niveaux.%d : invalide.", i)
		}
		for _, g := range m.Gains {
			if g.Valeur < 0 || len(g.Jet) > 2000 || len(g.Ressource) > 60 {
				return invalide("niveaux.%d.gains : invalide.", i)
			}
		}
		for _, r := range m.Rangs {
			if r.De < 0 || r.A < r.De || len(r.Voie) > 200 || len(r.Capacites) > 20 {
				return invalide("niveaux.%d.rangs : invalide.", i)
			}
		}
	}
	if len(f.Niveaux) == 0 {
		f.Niveaux = nil
	}
	return nil
}

func pluriel(n int) string {
	if n > 1 {
		return "s"
	}
	return ""
}
