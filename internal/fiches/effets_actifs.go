package fiches

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Tchyze/cof_dm/internal/formules"
	"github.com/Tchyze/cof_dm/internal/modele"
)

// Effets actifs (1.7.0) : les bonus et malus temporaires qui pèsent sur un PJ, rangés dans sa
// feuille (synchronisés avec elle). Ils changent la feuille en direct (Deriver, en or à l'écran),
// puis expirent : au repos, au Nouveau jour, à la fin du combat, au bout de leurs rounds, ou quand le
// MJ les arrête. Ils ne s'écrivent que par les routes du serveur, jamais par la feuille reçue.

// EffetActif : un effet temporaire posé sur la feuille. Ses valeurs sont figées au moment où il est
// posé (niveau, rang, caractéristique de ce moment-là).
type EffetActif struct {
	ID        int               `json:"id"`
	Origine   string            `json:"origine"`          // ce qui le donne : l'objet, la capacité, ou un nom saisi
	Source    string            `json:"source,omitempty"` // objet:<fiche>, ligne:<id>, capacite:<clé> ; vide : posé à la main
	Bonus     []BonusActif      `json:"bonus,omitempty"`
	Arme      *ArmeVisee        `json:"arme,omitempty"` // l'arme visée par arme.attaque et arme.degats
	Recurrent *modele.Recurrent `json:"recurrent,omitempty"`
	Duree     modele.DureeEffet `json:"duree"`
	Restant   int               `json:"restant,omitempty"` // rounds restants (durée en rounds)
	Par       string            `json:"par,omitempty"`     // qui l'a posé
	Le        float64           `json:"le,omitempty"`      // quand (secondes)
	// Cache : caché aux joueurs et à la table, qui n'en voient que « effet » et sa durée
	Cache bool `json:"cache,omitempty"`
}

// NomCache : ce que les joueurs et la table voient de l'origine d'un effet caché.
const NomCache = "effet"

// BonusActif : un bonus figé (Valeur, signée) sur une cible (modele.CibleEffet).
type BonusActif struct {
	Cible  string `json:"cible"`
	Valeur int    `json:"valeur"`
	// Nom : celui de la cible, figé à la pose (journal, combat) ; Vise : les valeurs qu'elle change,
	// quand c'est un groupe du pack
	Nom  string   `json:"nom,omitempty"`
	Vise []string `json:"vise,omitempty"`
	// Reserve : le montant vient d'une valeur réservée au MJ
	Reserve bool `json:"reserve,omitempty"`
	// Malus : un mode de résistance qui aggrave les dégâts (le joueur n'y met pas fin)
	Malus bool `json:"malus,omitempty"`
}

// EnClair : le nom de la cible.
func (b BonusActif) EnClair() string {
	if b.Nom != "" {
		return b.Nom
	}
	return modele.NomSans(b.Cible)
}

// ArmeVisee : une attaque de la feuille. Objet : la ligne d'inventaire de l'arme portée ; sinon,
// l'attaque saisie de ce nom.
type ArmeVisee struct {
	Objet int    `json:"objet,omitempty"`
	Nom   string `json:"nom"`
}

const effetsActifsMax = 50

// bonusActifMax : la borne d'un bonus figé (rang, niveau et caractéristique compris), celle que
// relit verifierEffetsActifs.
const bonusActifMax = 99

// FigerBonus : les bonus d'un effet, figés pour cette feuille : × rang (ParRang), + niveau, + le
// modificateur de la caractéristique, ou leur formule. Une cible que le pack ne connaît pas est
// refusée.
func (f *Feuille) FigerBonus(l []modele.BonusEffet, niveau, rang int, rg *Regles) ([]BonusActif, error) {
	var out []BonusActif
	for _, b := range l {
		if !rg.CibleConnue(b.Cible) {
			return nil, invalide("bonus : le pack système n'a pas de valeur « %s ».", b.Cible)
		}
		v := b.Valeur
		if b.ParRang {
			v *= max(1, rang)
		}
		if b.Niveau {
			v += niveau
		}
		if b.Carac != "" {
			if f.manque["mod."+b.Carac] {
				return nil, invalide("bonus : %s est à saisir d'abord sur la feuille.", rg.NomCible("carac."+b.Carac))
			}
			v += f.Valeurs["mod."+b.Carac]
		}
		if b.Formule != "" {
			c := f.entrees(niveau, rg, nil, nil, nil)
			delete(c, cleManque)
			for k, n := range f.Valeurs {
				if strings.HasPrefix(k, "carac.") || strings.HasPrefix(k, "mod.") || strings.HasPrefix(k, "champ.") {
					c[k] = n
				}
			}
			c["rang"] = max(1, rang)
			p := formules.Portee{}
			for k, x := range c {
				p[k] = formules.Nombre
				switch x.(type) {
				case string:
					p[k] = formules.Texte
				case bool:
					p[k] = formules.Booleen
				}
			}
			x, err := formules.Compiler(b.Formule, p)
			if err == nil {
				c[cleManque] = f.manque
				if c.depend(x) {
					return nil, invalide("bonus sur %s : il lit une valeur à saisir d'abord sur la feuille.", rg.NomCible(b.Cible))
				}
				v, err = x.Entier(c.evaluer())
			}
			if err != nil {
				return nil, invalide("bonus sur %s : %v.", rg.NomCible(b.Cible), err)
			}
		}
		if _, _, resiste := modele.CibleResistance(b.Cible); v != 0 || resiste {
			out = append(out, rg.BonusActif(b.Cible, v))
		}
	}
	return out, nil
}

// BonusActif : un bonus figé, avec le nom de sa cible et ce qu'elle vise.
func (rg *Regles) BonusActif(cible string, v int) BonusActif {
	b := BonusActif{Cible: cible, Valeur: v, Nom: rg.NomCible(cible)}
	if l := rg.Cibles(cible); len(l) != 1 || l[0] != cible {
		b.Vise = l
	}
	b.Malus = rg.aggrave(cible, v)
	return b
}

// aggrave : la cible est un mode de résistance qui, à cette valeur, augmente les dégâts.
func (rg *Regles) aggrave(cible string, v int) bool {
	_, mode, ok := modele.CibleResistance(cible)
	if !ok || rg == nil || rg.Pack.Combat == nil {
		return false
	}
	for i, m := range rg.Pack.Combat.ModesDegats {
		if f := rg.prog.Formule(fmt.Sprintf("combat.modes_degats.%d.formule", i)); m.Cle == mode && f != nil {
			n, err := f.Entier(contexte{"degats": 100, "valeur": v}.evaluer())
			return err == nil && n > 100
		}
	}
	return false
}

// VeutArme : l'effet demande de choisir une arme.
func VeutArme(l []modele.BonusEffet) bool {
	return slices.ContainsFunc(l, func(b modele.BonusEffet) bool { return strings.HasPrefix(b.Cible, "arme.") })
}

// TrouverArme : l'attaque de la feuille que désigne v (nil : aucune).
func (f *Feuille) TrouverArme(v *ArmeVisee) *Attaque {
	for i := range f.Attaques {
		if visee(v, &f.Attaques[i]) {
			return &f.Attaques[i]
		}
	}
	return nil
}

// Poser ajoute un effet actif et lui donne son identifiant. Le même effet (même source, ou même
// origine posée à la main) déjà actif est remplacé : sa durée repart.
func (f *Feuille) Poser(e EffetActif) (EffetActif, error) {
	if len(e.Bonus) == 0 && e.Recurrent == nil {
		return e, invalide("cet effet ne change rien sur la durée.")
	}
	if !slices.Contains(modele.GenresDuree, e.Duree.Genre) {
		return e, invalide("durée : %s.", strings.Join(modele.GenresDuree, ", "))
	}
	if e.Duree.Genre == "rounds" {
		e.Restant = e.Duree.Rounds
	}
	for _, b := range e.Bonus {
		if b.Valeur < -bonusActifMax || b.Valeur > bonusActifMax {
			return e, invalide("bonus figé hors des bornes (de -%d à +%d) : %s %+d.", bonusActifMax, bonusActifMax, b.EnClair(), b.Valeur)
		}
	}
	e.Origine = strings.TrimSpace(e.Origine)
	if e.Origine == "" || len([]rune(e.Origine)) > 120 {
		return e, invalide("origine : un nom de 1 à 120 caractères.")
	}
	prochain := 1
	for _, x := range f.EffetsActifs {
		prochain = max(prochain, x.ID+1)
	}
	if i := f.indexMeme(e); i >= 0 {
		e.ID = f.EffetsActifs[i].ID
		f.EffetsActifs[i] = e
		return e, nil
	}
	if len(f.EffetsActifs) >= effetsActifsMax {
		return e, invalide("%d effets actifs au plus.", effetsActifsMax)
	}
	e.ID = prochain
	f.EffetsActifs = append(f.EffetsActifs, e)
	return e, nil
}

// indexMeme : la place d'un effet actif « le même » que e (même source, ou même origine posée à la
// main, et même arme visée), -1 sinon.
func (f *Feuille) indexMeme(e EffetActif) int {
	return slices.IndexFunc(f.EffetsActifs, func(x EffetActif) bool {
		meme := x.Source == e.Source && (e.Source != "" || x.Origine == e.Origine)
		return meme && armeEgale(x.Arme, e.Arme)
	})
}

func armeEgale(a, b *ArmeVisee) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// Arreter retire l'effet actif n ; false s'il n'y est pas.
func (f *Feuille) Arreter(id int) (EffetActif, bool) {
	i := slices.IndexFunc(f.EffetsActifs, func(x EffetActif) bool { return x.ID == id })
	if i < 0 {
		return EffetActif{}, false
	}
	e := f.EffetsActifs[i]
	f.EffetsActifs = slices.Delete(f.EffetsActifs, i, i+1)
	if len(f.EffetsActifs) == 0 {
		f.EffetsActifs = nil
	}
	return e, true
}

// Expirer retire les effets actifs qui prennent fin à cet événement et les renvoie : « jour » (le
// Nouveau jour), « repos:<clé> » (ce repos ; nouveauJour : il vaut un nouveau jour), « combat » (la
// fin d'un combat, et les effets en rounds qui y restaient).
// benefiquesSeuls (un repos ou un Nouveau jour fait par le joueur) : seuls les effets bénéfiques
// prennent fin ; un malus reste au MJ.
func (f *Feuille) Expirer(evenement string, nouveauJour, benefiquesSeuls bool) []EffetActif {
	cle, repos := strings.CutPrefix(evenement, "repos:")
	finit := func(e EffetActif) bool {
		if benefiquesSeuls && !e.Benefique() {
			return false
		}
		switch e.Duree.Genre {
		case "jour":
			return evenement == "jour" || (repos && nouveauJour)
		case "repos":
			return repos && (e.Duree.Repos == "" || e.Duree.Repos == cle)
		case "combat", "rounds":
			return evenement == "combat"
		}
		return false
	}
	var finis, gardes []EffetActif
	for _, e := range f.EffetsActifs {
		if finit(e) {
			finis = append(finis, e)
		} else {
			gardes = append(gardes, e)
		}
	}
	f.EffetsActifs = gardes
	return finis
}

// DecompterRound : le tour du porteur s'achève en combat : les effets en rounds perdent un round ;
// ceux qui n'en ont plus prennent fin (renvoyés). change : un effet en rounds a décompté.
func (f *Feuille) DecompterRound() (finis []EffetActif, change bool) {
	var gardes []EffetActif
	for _, e := range f.EffetsActifs {
		if e.Duree.Genre == "rounds" {
			change = true
			if e.Restant--; e.Restant <= 0 {
				finis = append(finis, e)
				continue
			}
		}
		gardes = append(gardes, e)
	}
	f.EffetsActifs = gardes
	return finis, change
}

// Benefique : l'effet n'apporte que du bon (bonus tous positifs, effet récurrent qui rend) ; un
// effet mixte compte comme un malus.
func (e EffetActif) Benefique() bool {
	if len(e.Bonus) == 0 && e.Recurrent == nil {
		return false
	}
	for _, b := range e.Bonus {
		if b.Valeur < 0 || b.Malus {
			return false
		}
	}
	return e.Recurrent == nil || !e.Recurrent.Perte
}

// verifierEffetsActifs : les effets actifs d'une feuille relue ou reçue, bornés et numérotés.
func (f *Feuille) verifierEffetsActifs() error {
	if len(f.EffetsActifs) > effetsActifsMax {
		return invalide("effets_actifs : %d au plus.", effetsActifsMax)
	}
	vus, prochain := map[int]bool{}, 1
	for _, e := range f.EffetsActifs {
		prochain = max(prochain, e.ID+1)
	}
	for i := range f.EffetsActifs {
		e := &f.EffetsActifs[i]
		if e.ID <= 0 || vus[e.ID] {
			e.ID, prochain = prochain, prochain+1
		}
		vus[e.ID] = true
		if len(e.Bonus) > 10 || len([]rune(e.Origine)) > 120 || !slices.Contains(modele.GenresDuree, e.Duree.Genre) || e.Restant < 0 {
			return invalide("effets_actifs.%d : invalide.", i)
		}
		for _, b := range e.Bonus {
			if !modele.CibleEffet(b.Cible) || len(b.Vise) > 40 || len([]rune(b.Nom)) > 120 || b.Valeur < -bonusActifMax || b.Valeur > bonusActifMax {
				return invalide("effets_actifs.%d : bonus invalide.", i)
			}
		}
	}
	if len(f.EffetsActifs) == 0 {
		f.EffetsActifs = nil
	}
	return nil
}

// TexteDuree : la durée d'un effet actif, en clair (« 3 rounds », « jusqu'au repos »).
func (e EffetActif) TexteDuree(repos func(cle string) string) string {
	switch e.Duree.Genre {
	case "rounds":
		n := e.Restant
		return fmt.Sprintf("%d round%s", n, map[bool]string{true: "s"}[n > 1])
	case "combat":
		return "jusqu'à la fin du combat"
	case "repos":
		if e.Duree.Repos != "" && repos != nil {
			return "jusqu'au repos « " + repos(e.Duree.Repos) + " »"
		}
		return "jusqu'au prochain repos"
	case "jour":
		return "jusqu'au Nouveau jour"
	}
	return "jusqu'à ce que le MJ l'arrête"
}

// TexteBonus : les bonus d'un effet actif, en clair (« FOR +2, DM +1 (Épée) »).
func (e EffetActif) TexteBonus() string {
	var l []string
	for _, b := range e.Bonus {
		s := fmt.Sprintf("%s %+d", b.EnClair(), b.Valeur)
		if _, _, resiste := modele.CibleResistance(b.Cible); resiste && b.Valeur == 0 {
			s = b.EnClair()
		}
		if strings.HasPrefix(b.Cible, "arme.") && e.Arme != nil {
			s += " (" + e.Arme.Nom + ")"
		}
		l = append(l, s)
	}
	if r := e.Recurrent; r != nil {
		sens := "rend"
		if r.Perte {
			sens = "retire"
		}
		l = append(l, fmt.Sprintf("%s %s %s par tour", sens, r.Formule, strings.ToUpper(r.Cible)))
	}
	return strings.Join(l, ", ")
}

// effetsTemporaires : les bonus des effets actifs sur les valeurs de la feuille, à résoudre avec
// ceux des capacités et des objets portés. Ceux des DM et de l'arme visée vont aux attaques.
func (f *Feuille) effetsTemporaires() []EffetVoie {
	var out []EffetVoie
	for _, e := range f.EffetsActifs {
		for _, b := range e.Bonus {
			if modele.CibleBonus(b.Cible) {
				out = append(out, EffetVoie{Cible: b.Cible, Valeur: b.Valeur, Actif: e.ID, Effet: e.Origine, Reserve: b.Reserve})
			}
		}
	}
	return out
}

// BonusTemp : ce qu'un effet actif ajoute aux DM d'une attaque.
type BonusTemp struct {
	Valeur  int
	Origine string
}

// visee : l'attaque a est l'arme que v désigne.
func visee(v *ArmeVisee, a *Attaque) bool {
	if v == nil {
		return false
	}
	if v.Objet > 0 {
		return a.Objet == v.Objet
	}
	return a.Objet == 0 && a.Nom == v.Nom
}

// temporairesArme : ce que les effets actifs ajoutent à l'attaque a : à son jet (a.BonusTemp, pour
// l'arme visée ; ceux d'une famille passent par les valeurs de la feuille) et à ses DM (renvoyés, et
// comptés dans a.DmTemp) ; a.Temp en garde le détail.
func (f *Feuille) temporairesArme(a *Attaque) []BonusTemp {
	var dm []BonusTemp
	famille := "degats." + a.Type
	for _, e := range f.EffetsActifs {
		for _, b := range e.Bonus {
			switch {
			case b.Cible == "arme.attaque" && visee(e.Arme, a):
				a.BonusTemp += b.Valeur
				a.Temp = append(a.Temp, fmt.Sprintf("ATK %+d %s", b.Valeur, e.Origine))
			case b.Cible == "degats" || b.Cible == famille || (b.Cible == "arme.degats" && visee(e.Arme, a)):
				a.DmTemp += b.Valeur
				dm = append(dm, BonusTemp{b.Valeur, e.Origine})
				a.Temp = append(a.Temp, fmt.Sprintf("DM %+d %s", b.Valeur, e.Origine))
			}
		}
	}
	return dm
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// Avertissements : ce que le MJ (et le joueur qui propose) doit savoir avant d'utiliser eff, sans
// rien bloquer : une ressource rendue alors qu'elle est déjà au maximum, un effet temporaire
// (actif, nil s'il n'y en a pas) déjà en cours, que l'utilisation ne fera que renouveler. La feuille
// est dérivée (maximums avec les bonus). pourJoueur : un effet caché n'est jamais cité.
func (f *Feuille) Avertissements(eff *modele.Effet, actif *EffetActif, pourJoueur bool, rg *Regles) []string {
	if eff == nil {
		return nil
	}
	var out []string
	utile := false
	for _, x := range eff.Immediat {
		if x.Perte {
			utile = true
			continue
		}
		var a string
		if f.manque["ressource."+x.Cible+".max"] {
			a = rg.NomCible(x.Cible) + " à saisir sur la feuille : rien ne lui sera rendu"
		} else if haut := f.MaxDe(x.Cible); haut > 0 && f.ActuelDe(x.Cible) >= haut {
			a = rg.NomCible(x.Cible) + " déjà au maximum"
		}
		if a == "" {
			utile = true
		} else if !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	if actif != nil {
		if i := f.indexMeme(*actif); i >= 0 && !(pourJoueur && f.EffetsActifs[i].Cache) {
			if utile {
				out = append(out, "Effet déjà actif : sa durée sera renouvelée")
			} else {
				out = append(out, "Effet déjà actif : ne fait que renouveler sa durée")
			}
		}
	}
	return out
}
