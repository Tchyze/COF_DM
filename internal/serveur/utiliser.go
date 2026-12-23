package serveur

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/store"
)

// Utiliser un objet ou une capacité (1.7.0) : le MJ utilise pour un PJ un objet de son inventaire
// (potion, baguette…) ou une capacité de la bibliothèque qui a un effet. L'effet immédiat (PV, PM)
// s'applique avec le jet saisi, l'effet temporaire se pose, la consommation se fait (exemplaire,
// charge, utilisation de la capacité), tout en une écriture de la feuille, notée au journal ; la
// feuille garde de quoi l'annuler (fiches.Usage).

func (s *Serveur) routesUtiliser() {
	s.mux.HandleFunc("POST /api/feuilles/{id}/utiliser", s.utiliser)
	s.mux.HandleFunc("POST /api/feuilles/{id}/usages/{n}/annuler", s.annulerUsage)
}

// utilisable : ce que le PJ peut utiliser, tel que la feuille le montre.
type utilisable struct {
	Source string        `json:"source"` // ligne:<id> ou capacite:<clé>
	Nom    string        `json:"nom"`
	Genre  string        `json:"genre"` // objet ou capacite
	Effet  *modele.Effet `json:"effet,omitempty"`
	Texte  string        `json:"texte"`           // ce que fait l'utilisation, en clair
	Reste  string        `json:"reste,omitempty"` // ce qui reste : « ×2 », « 2 / 5 charges restantes », « 1 / 2 restante »
	Epuise bool          `json:"epuise,omitempty"`
	Des    []string      `json:"des,omitempty"` // les formules à lancer (effets immédiats avec dés)
	Arme   bool          `json:"arme,omitempty"`

	ligne    int
	fiche    int64
	util     *modele.UtilisationObjet
	cle, par string
	rang     int
	fois     int
	rappel   string
}

var reValeurFixe = regexp.MustCompile(`^\d{1,4}$`)

// desDe : les formules à lancer d'un effet (ses effets immédiats qui ne sont pas une valeur fixe).
func desDe(e *modele.Effet) []string {
	var out []string
	if e != nil {
		for _, x := range e.Immediat {
			if !reValeurFixe.MatchString(x.Formule) {
				out = append(out, x.Formule)
			}
		}
	}
	return out
}

// texteRestantes : ce qui reste, accordé (singulier pour 0 ou 1) : « 1 / 2 restante », « 2 / 2
// restantes », « 0 / 4 charge restante », « 3 / 4 charges restantes ». Comme texteRestantes de
// frontend/js/jets-choix.js.
func texteRestantes(reste, max int, unite string) string {
	s := ""
	if reste > 1 {
		s = "s"
	}
	if unite != "" {
		return fmt.Sprintf("%d / %d %s%s restante%s", reste, max, unite, s, s)
	}
	return fmt.Sprintf("%d / %d restante%s", reste, max, s)
}

// utilisables : les objets de l'inventaire qui ont une utilisation, puis les capacités de la
// bibliothèque atteintes qui ont un effet. tus : ce que l'effet affiché ne montre pas (joueurs).
func (s *Serveur) utilisables(f *fiches.Feuille, tus caches) []utilisable {
	var out []utilisable
	noms := modele.Noms(s.regles().NomCible)
	for _, o := range f.Inventaire {
		u := o.Utilisation
		if u == nil {
			continue
		}
		vu := *u
		vu.Effet = tus.effetVisible(u.Effet)
		x := utilisable{Source: "ligne:" + strconv.Itoa(o.ID), Nom: o.Nom, Genre: "objet", Effet: vu.Effet, Texte: vu.Texte(noms),
			ligne: o.ID, fiche: o.Fiche, util: u, rappel: o.Notes}
		switch u.Conso {
		case "charges":
			if c := u.Charges; c != nil {
				x.Reste = texteRestantes(c.Restantes, c.Max, "charge")
				x.Epuise = c.Restantes <= 0
			}
		case "illimite":
		default:
			x.Reste = fmt.Sprintf("×%d", o.Quantite)
		}
		x.Des, x.Arme = desDe(u.Effet), u.Effet != nil && fiches.VeutArme(u.Effet.Bonus)
		out = append(out, x)
	}
	ref := s.store.Pack().Voies
	for _, v := range f.Voies {
		lib := voieLiee(ref, v)
		if lib == nil {
			continue
		}
		for r := 0; r < v.Rang && r < len(lib.Rangs); r++ {
			c := lib.Rangs[r]
			if c.Effet == nil || c.Nom == "" {
				continue
			}
			x := utilisable{Source: "capacite:" + fiches.CleCapacite(lib.Nom, r+1), Nom: c.Nom, Genre: "capacite", Effet: tus.effetVisible(c.Effet),
				Texte: tus.effetVisible(c.Effet).Texte(noms), cle: fiches.CleCapacite(lib.Nom, r+1), rang: v.Rang, rappel: c.Texte}
			if u := c.Utilisations; u != nil && u.Par != "combat" {
				x.fois, x.par = u.Fois, u.Par
				deja := f.Utilisations[x.cle].N
				x.Reste = texteRestantes(max(0, u.Fois-deja), u.Fois, "")
				x.Epuise = deja >= u.Fois
			}
			x.Des, x.Arme = desDe(c.Effet), fiches.VeutArme(c.Effet.Bonus)
			out = append(out, x)
		}
	}
	return out
}

// rappelDe : ce que le MJ relit avant d'utiliser : la description de la capacité, ou, pour un
// objet du monde, son résumé et ses effets écrits (sinon les notes de la ligne). Réservé au MJ.
func (s *Serveur) rappelDe(u utilisable) string {
	if u.fiche == 0 {
		return u.rappel
	}
	e, err := s.store.Lire(u.fiche)
	if err != nil {
		return u.rappel
	}
	var l []string
	for _, k := range []string{"resume", "effets"} {
		if t, _ := e.Data[k].(string); strings.TrimSpace(t) != "" {
			l = append(l, strings.TrimSpace(t))
		}
	}
	if len(l) == 0 {
		return u.rappel
	}
	return strings.Join(l, "\n\n")
}

type demandeUtiliser struct {
	Source  string            `json:"source"`
	Jets    []int             `json:"jets"`
	Arme    *fiches.ArmeVisee `json:"arme"`
	Cumul   string            `json:"cumul"`
	Essai   bool              `json:"essai"`
	Modifie float64           `json:"modifie"`
}

// utiliser : {"source", "jets", "arme", "cumul", "essai", "modifie"}. Avec "essai" : ce qui va se
// passer, sans rien écrire.
func (s *Serveur) utiliser(w http.ResponseWriter, r *http.Request) {
	var in demandeUtiliser
	if err := lireJSON(r, &in); err != nil {
		erreurStore(w, err)
		return
	}
	e, f, ok := s.pjAvecFeuille(w, r)
	if !ok || refusHorsJeu(w, e) {
		return
	}
	s.faireUtiliser(w, r, e, f, in, nil)
}

// preparer : l'effet temporaire que poserait l'utilisation u, figé sur les caractéristiques sans
// les effets actifs, les conflits avec les effets déjà là, et si l'arme visée manque.
func (s *Serveur) preparer(r *http.Request, e store.Entite, f *fiches.Feuille, u utilisable, arme *fiches.ArmeVisee) (actif *fiches.EffetActif, conflits []fiches.Conflit, armeManque bool, err error) {
	eff := u.Effet
	if eff == nil || (len(eff.Bonus) == 0 && eff.Recurrent == nil) || eff.Duree == nil {
		return nil, nil, false, nil
	}
	a := fiches.EffetActif{Origine: u.Nom, Source: u.Source, Recurrent: eff.Recurrent, Duree: *eff.Duree, Par: auteurDe(r), Le: float64(time.Now().UnixMilli()) / 1000}
	if u.fiche != 0 {
		a.Source = "objet:" + strconv.FormatInt(u.fiche, 10)
	}
	if fiches.VeutArme(eff.Bonus) {
		if x := f.TrouverArme(arme); x != nil {
			a.Arme = &fiches.ArmeVisee{Objet: x.Objet, Nom: x.Nom}
		} else {
			armeManque = true
		}
	}
	actifs := f.EffetsActifs
	f.EffetsActifs = nil
	s.deriver(e, f)
	a.Bonus, err = s.figerBonus(f, eff.Bonus, niveauDe(e), u.rang)
	f.EffetsActifs = actifs
	s.deriver(e, f)
	if err != nil {
		return nil, nil, false, err
	}
	if !armeManque {
		conflits = f.Conflits(a)
	}
	return &a, conflits, armeManque, nil
}

// faireUtiliser : l'utilisation demandée (ou son aperçu), sur la feuille f du PJ e. avant, s'il
// est donné, change encore la feuille dans la même écriture (la proposition d'un joueur validée),
// et renvoie la mention du journal.
func (s *Serveur) faireUtiliser(w http.ResponseWriter, r *http.Request, e store.Entite, f *fiches.Feuille, in demandeUtiliser, avant func(*fiches.Feuille, fiches.Usage) string) {
	l := s.utilisables(f, caches{})
	i := slices.IndexFunc(l, func(u utilisable) bool { return u.Source == in.Source })
	if i < 0 {
		erreur(w, 404, "Rien à utiliser sous ce nom sur cette feuille.")
		return
	}
	u := l[i]
	if err := ciblesConnues(s.regles(), u.Effet, nil); err != nil {
		erreur(w, 422, "« "+u.Nom+" » : "+err.Error()+".")
		return
	}
	if u.Effet != nil && !s.regles().Chiffree() {
		erreur(w, 422, "Sans pack système, la feuille ne calcule rien : importez-en un pour utiliser un effet.")
		return
	}
	actif, conflits, armeManque, err := s.preparer(r, e, f, u, in.Arme)
	if err != nil {
		erreurFiche(w, err)
		return
	}
	if in.Essai {
		repondre(w, 200, map[string]any{"source": u.Source, "nom": u.Nom, "genre": u.Genre, "rappel": s.rappelDe(u), "texte": u.Texte,
			"reste": u.Reste, "epuise": u.Epuise, "des": u.Des, "arme": u.Arme, "conflits": conflits, "modes": fiches.ModesCumul,
			"avertissements": f.Avertissements(u.Effet, actif, false, s.regles())})
		return
	}
	switch {
	case u.Epuise:
		erreur(w, 422, "« "+u.Nom+" » : plus rien à utiliser ("+u.Reste+").")
		return
	case armeManque:
		erreur(w, 422, "Choisissez l'arme de la feuille que vise cet effet.")
		return
	case len(in.Jets) != len(u.Des):
		erreur(w, 422, "Saisissez le résultat de chaque jet : "+strings.Join(u.Des, ", ")+".")
		return
	case in.Cumul != "" && !slices.Contains(fiches.ModesCumul, in.Cumul):
		erreur(w, 422, "Cumul : "+strings.Join(fiches.ModesCumul, ", ")+".")
		return
	case len(conflits) > 0 && in.Cumul == "":
		repondre(w, 409, map[string]any{"detail": "D'autres effets changent déjà ces valeurs : cumuler, garder le plus fort ou remplacer ?", "conflits": conflits, "modes": fiches.ModesCumul})
		return
	}
	for _, j := range in.Jets {
		if j < 0 || j > 999 {
			erreur(w, 422, "Un jet va de 0 à 999.")
			return
		}
	}

	usage := fiches.Usage{Source: u.Source, Nom: u.Nom, Par: auteurDe(r), Le: float64(time.Now().UnixMilli()) / 1000}
	var textes []string
	// la consommation
	var chargeFiche *modele.Charges
	switch {
	case u.ligne != 0:
		o := f.Ligne(u.ligne)
		copie := copieLigne(*o)
		switch u.util.Conso {
		case "charges":
			c := *fiches.ChargesDe(o.Utilisation)
			c.Restantes--
			v := *o.Utilisation
			v.Charges = &c
			o.Utilisation = &v
			usage.Conso, usage.Ligne = "charges", &copie
			if o.Fiche != 0 {
				usage.Fiche, chargeFiche = o.Fiche, &c
			}
			textes = append(textes, fmt.Sprintf("charges : %d / %d", c.Restantes, c.Max))
			if c.Restantes <= 0 && c.Recharge == "" && !c.Vide {
				f.RetirerLigne(o.ID)
				textes = append(textes, "l'objet est épuisé")
			}
		case "illimite":
		default:
			usage.Conso, usage.Ligne = "exemplaire", &copie
			o.Quantite--
			if o.Quantite <= 0 {
				f.RetirerLigne(o.ID)
				textes = append(textes, "le dernier")
			} else {
				textes = append(textes, fmt.Sprintf("reste ×%d", o.Quantite))
			}
		}
	case u.fois > 0:
		if f.Utilisations == nil {
			f.Utilisations = map[string]fiches.Utilisation{}
		}
		n := f.Utilisations[u.cle].N + 1
		f.Utilisations[u.cle] = fiches.Utilisation{Par: u.par, N: n}
		usage.Conso, usage.Capacite = "capacite", u.cle
		textes = append(textes, fmt.Sprintf("%d / %d utilisées", n, u.fois))
	}
	// l'effet temporaire, et le cumul
	if actif != nil {
		if in.Cumul != "" {
			usage.Remplaces = f.Cumuler(actif, in.Cumul)
		}
		if len(actif.Bonus) > 0 || actif.Recurrent != nil {
			if i := slices.IndexFunc(f.EffetsActifs, func(x fiches.EffetActif) bool {
				return x.Source == actif.Source && actif.Source != "" && armeVisee(x.Arme, actif.Arme)
			}); i >= 0 {
				usage.Remplaces = append(usage.Remplaces, f.EffetsActifs[i]) // renouvelé : remis à l'annulation
			}
			pose, err := f.Poser(*actif)
			if err != nil {
				erreurFiche(w, err)
				return
			}
			usage.Effet, usage.EffetLe = pose.ID, pose.Le
			textes = append(textes, pose.TexteBonus()+", "+pose.TexteDuree(s.nomRepos))
		} else if in.Cumul != "" {
			textes = append(textes, "effet plus faible que ceux déjà actifs : non posé")
		}
	}
	s.deriver(e, f)
	// les effets immédiats, avec les jets saisis
	if u.Effet != nil {
		k := 0
		for _, x := range u.Effet.Immediat {
			v, _ := strconv.Atoi(x.Formule)
			if !reValeurFixe.MatchString(x.Formule) {
				v = in.Jets[k]
				k++
			}
			if x.Perte {
				v = -v
			}
			d := f.Changer(x.Cible, v)
			if usage.Change == nil {
				usage.Change = map[string]int{}
			}
			usage.Change[x.Cible] += d
			textes = append(textes, fmt.Sprintf("%s %+d", s.regles().NomCible(x.Cible), d))
		}
	}
	usage.Texte = strings.Join(textes, " ; ")
	usage.Reserve = champsCaches(s.store.Pack().Pack).nomme(usage.Texte) ||
		(actif != nil && slices.ContainsFunc(actif.Bonus, func(b fiches.BonusActif) bool { return b.Reserve }))
	usage = f.Noter(usage)
	mention := ""
	if avant != nil {
		mention = avant(f, usage)
	}
	s.deriver(e, f)
	modifie, err := s.store.EcrireFeuilleNotee(e.ID, f.Stockage(), in.Modifie, "utilisation", u.Nom+" : "+usage.Texte+mention, auteurDe(r))
	if err != nil {
		erreurStore(w, err)
		return
	}
	if chargeFiche != nil {
		s.chargesObjet(usage.Fiche, func(c *modele.Charges) { c.Restantes = chargeFiche.Restantes }, auteurDe(r))
	}
	var inv []fiches.Objet
	if usage.Ligne != nil {
		inv = append(slices.Clone(f.Inventaire), *usage.Ligne)
	}
	s.suivreDetenteurs(e.ID, inv, f.Inventaire, auteurDe(r))
	s.salles.recaler(e.ID, f.Utilisations)
	s.salles.recalerFeuille(e.ID, true) // en combat : PV, PM et effets
	s.joueurs.fiche(e.ID)
	v := s.vueFeuille(e, *f, modifie, true)
	v["usage"] = usage
	repondre(w, 200, v)
}

func armeVisee(a, b *fiches.ArmeVisee) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// copieLigne : une ligne d'inventaire, sans rien partager avec l'originale.
func copieLigne(o fiches.Objet) fiches.Objet {
	o.Bonus = slices.Clone(o.Bonus)
	if o.Arme != nil {
		a := *o.Arme
		o.Arme = &a
	}
	if o.Utilisation != nil {
		u := *o.Utilisation
		if u.Charges != nil {
			c := *u.Charges
			u.Charges = &c
		}
		o.Utilisation = &u
	}
	return o
}

// chargesObjet change les charges rangées sur la fiche d'un objet du monde (sa ligne d'inventaire
// les copie), au journal de la fiche.
func (s *Serveur) chargesObjet(id int64, changer func(*modele.Charges), auteur string) {
	e, err := s.store.Lire(id)
	if err != nil || e.Type != "objet" {
		return
	}
	eq, _ := e.Data["equipement"].(map[string]any)
	u, _ := eq["utilisation"].(map[string]any)
	util, err := modele.NormaliserUtilisation(u)
	if err != nil || util == nil || util.Charges == nil {
		return
	}
	changer(util.Charges)
	util.Charges.Restantes = min(max(0, util.Charges.Restantes), util.Charges.Max)
	b, _ := json.Marshal(util)
	var m map[string]any
	if json.Unmarshal(b, &m) != nil {
		return
	}
	eq["utilisation"] = m
	if _, err := s.store.Modifier(id, store.Maj{Data: map[string]any{"equipement": eq}}, auteur); err != nil {
		log.Printf("charges de l'objet n°%d : %v", id, err)
	}
}

// annulerUsage défait l'utilisation n : la consommation revient, l'effet posé s'arrête s'il dure
// encore (et ceux qu'il avait remplacés reviennent), les PV et PM rendus sont retirés (jamais sous 0).
func (s *Serveur) annulerUsage(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Modifie float64 `json:"modifie"`
	}
	if err := lireJSON(r, &in); err != nil {
		erreurStore(w, err)
		return
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil {
		erreurStore(w, store.ErrIntrouvable)
		return
	}
	e, f, ok := s.pjAvecFeuille(w, r)
	if !ok {
		return
	}
	u, ok := f.Oublier(n)
	if !ok {
		erreur(w, 404, "Cette utilisation ne s'annule plus.")
		return
	}
	// un objet du monde passé depuis chez un autre PJ : l'annulation ne le lui reprend pas (choix du MJ)
	if (u.Conso == "exemplaire" || u.Conso == "charges") && u.Ligne != nil && u.Ligne.Fiche != 0 && f.Ligne(u.Ligne.ID) == nil {
		if x, err := s.store.Lire(u.Ligne.Fiche); err == nil && x.Type == "objet" {
			if d := detenteurDe(x); d != 0 && d != e.ID {
				nom := "un autre PJ"
				if p, err := s.store.Lire(d); err == nil {
					nom = p.Nom
				}
				erreur(w, 422, fmt.Sprintf("« %s » est maintenant chez %s : l'annulation ne le reprend pas.", x.Nom, nom))
				return
			}
		}
	}
	avantInv := slices.Clone(f.Inventaire)
	// les effets renouvelés ou remplacés que d'autres utilisations remettraient à leur annulation :
	// celui-ci n'a plus lieu d'être, aucune ne le fera revenir
	if u.Effet != 0 {
		for i := range f.Usages {
			f.Usages[i].Remplaces = slices.DeleteFunc(f.Usages[i].Remplaces, func(x fiches.EffetActif) bool { return x.ID == u.Effet && x.Le == u.EffetLe })
		}
	}
	var rendreCharge bool
	if (u.Conso == "exemplaire" || u.Conso == "charges") && u.Ligne != nil {
		// un objet du monde effacé depuis : sa ligne est restée en objet courant (ou se remet ainsi)
		lie := u.Ligne.Fiche != 0
		if lie {
			if x, err := s.store.Lire(u.Ligne.Fiche); err != nil || x.Type != "objet" {
				lie = false
			}
		}
		o := f.Ligne(u.Ligne.ID)
		if o != nil && (o.Nom != u.Ligne.Nom || (lie && o.Fiche != u.Ligne.Fiche) || (!lie && o.Fiche != 0)) {
			o = nil
		}
		switch {
		case u.Conso == "exemplaire" && o != nil:
			o.Quantite++
		case u.Conso == "charges" && o != nil:
			if c := fiches.ChargesDe(o.Utilisation); c != nil {
				x := copieLigne(*o)
				x.Utilisation.Charges.Restantes = min(c.Restantes+1, c.Max)
				*o = x
			}
		default:
			// la ligne avait disparu : elle revient avec un exemplaire ou une charge (celle-ci), même
			// si d'autres utilisations d'avant sont annulées dans le désordre
			x := copieLigne(*u.Ligne)
			x.Quantite = 1
			if !lie {
				x.Fiche = 0
			}
			if c := fiches.ChargesDe(x.Utilisation); c != nil {
				c.Restantes = min(1, c.Max)
			}
			f.RemettreLigne(x)
		}
		rendreCharge = u.Conso == "charges" && lie
	}
	switch u.Conso {
	case "capacite":
		if x, ok := f.Utilisations[u.Capacite]; ok {
			if x.N <= 1 {
				delete(f.Utilisations, u.Capacite)
			} else {
				x.N--
				f.Utilisations[u.Capacite] = x
			}
		}
	}
	if u.Effet != 0 {
		f.ArreterPose(u.Effet, u.EffetLe)
	}
	f.Remettre(u.Remplaces)
	s.deriver(e, f)
	for k, v := range u.Change {
		f.Changer(k, -v)
	}
	s.deriver(e, f)
	modifie, err := s.store.EcrireFeuilleNotee(e.ID, f.Stockage(), in.Modifie, "utilisation annulée", u.Nom+" : "+u.Texte, auteurDe(r))
	if err != nil {
		erreurStore(w, err)
		return
	}
	if rendreCharge {
		// la fiche de l'objet du monde reprend les charges de sa ligne
		if c := fiches.ChargesDe(ligneDeFiche(f, u.Ligne.Fiche).Utilisation); c != nil {
			s.chargesObjet(u.Ligne.Fiche, func(x *modele.Charges) { x.Restantes = c.Restantes }, auteurDe(r))
		}
	}
	s.suivreDetenteurs(e.ID, avantInv, f.Inventaire, auteurDe(r))
	s.salles.recaler(e.ID, f.Utilisations)
	s.salles.recalerFeuille(e.ID, true) // en combat : PV, PM et effets
	s.joueurs.fiche(e.ID)
	s.repondreFeuille(w, e, *f, modifie, true)
}

// ligneDeFiche : la ligne d'un objet du monde (vide s'il n'est plus dans l'inventaire).
func ligneDeFiche(f *fiches.Feuille, fiche int64) fiches.Objet {
	for _, o := range f.Inventaire {
		if o.Fiche == fiche {
			return o
		}
	}
	return fiches.Objet{}
}
