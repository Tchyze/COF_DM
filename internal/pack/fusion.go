package pack

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

// Le réimport des fichiers d'un jeu : il ajoute et met à jour, sans jamais rien retirer. Ce que le MJ a
// modifié n'est remplacé que s'il le demande.

// Fusion : comment un pack reçu entre dans celui de l'univers.
type Fusion struct {
	// SansRegles : le pack reçu ne porte pas de règles, celles de l'univers restent.
	SansRegles bool
	// Suite : ses éléments ne sont qu'une suite des règles ; ceux qui y manquent ne s'annoncent pas.
	Suite bool
	// Remplacer dit d'un élément que le MJ a modifié s'il prend la version du fichier (nil : jamais).
	Remplacer func(*Element) bool
}

// Touche : un élément ou un monstre de l'univers cité par un bilan.
type Touche struct {
	ID    int64  `json:"id"`
	Genre string `json:"genre,omitempty"` // type d'élément
	Nom   string `json:"nom"`
	// Incertain : il était là avant que l'import ne marque ce qu'il apporte ; rien ne dit s'il a été modifié.
	Incertain bool `json:"incertain,omitempty"`
	// Extra : le supplément qui l'a déjà.
	Extra string `json:"extra,omitempty"`
}

func touche(e *Element) Touche {
	return Touche{ID: e.ID, Genre: e.Type, Nom: e.Nom, Incertain: e.Recu == "", Extra: e.Extra}
}

// Bilan d'une fusion.
type Bilan struct {
	Elements   int `json:"elements"` // reçus
	Nouveaux   int `json:"nouveaux"`
	MisAJour   int `json:"mis_a_jour"`
	Identiques int `json:"identiques"`
	// Gardes : modifiés par le MJ, et laissés tels quels. Remplaces : modifiés, mais remplacés à sa demande.
	Gardes    []Touche `json:"gardes"`
	Remplaces int      `json:"remplaces"`
	// Absents du fichier, et gardés. Ailleurs : déjà dans l'univers par les règles, le MJ ou un autre extra ;
	// ils y restent tels quels.
	Absents    []Touche    `json:"absents"`
	Ailleurs   []Touche    `json:"ailleurs"`
	Equipement BilanObjets `json:"equipement"`
	// Problemes : liens sans cible.
	Problemes []string `json:"problemes"`
}

// ErreurElements : des éléments gardés que le nouveau pack n'accepte plus.
type ErreurElements struct {
	Elements []string `json:"elements"`
}

func (e *ErreurElements) Error() string {
	const montres = 20
	l, reste := e.Elements, ""
	if len(l) > montres {
		l, reste = l[:montres], fmt.Sprintf(" ; … et %d autres", len(e.Elements)-montres)
	}
	return "import refusé, des éléments gardés ne conviennent plus au nouveau pack : " + strings.Join(l, " ; ") + reste
}

// Fusionner réimporte n, déjà lu, dans p, en remplaçant aussi ce que le MJ a modifié (voir FusionnerAvec).
func (p *Pack) Fusionner(n *Pack) (Bilan, error) {
	return p.FusionnerAvec(n, Fusion{Remplacer: func(*Element) bool { return true }})
}

// FusionnerAvec réimporte n, déjà lu, dans p : les règles deviennent celles de n ; ses éléments remplacent
// ceux de même identité (référence, sinon nom), les autres sont gardés, maison compris. Si un élément gardé
// ne convient plus, rien n'est modifié : *ErreurElements les cite tous.
func (p *Pack) FusionnerAvec(n *Pack, f Fusion) (Bilan, error) {
	b := Bilan{Elements: len(n.Elements()), Gardes: []Touche{}, Absents: []Touche{}, Ailleurs: []Touche{}, Equipement: BilanObjets{Absents: []string{}}}
	elements := slices.Clone(p.Elements())
	parIdent, parMarque := map[string]int{}, map[string]int{}
	for i := range elements {
		parIdent[elements[i].Ident()] = i
		if _, ident := LireMarque(elements[i].Recu); ident != "" {
			parMarque[ident] = i
		}
	}
	anciens := len(elements)
	recus := map[string]bool{}
	for _, e := range n.Elements() {
		recus[e.Ident()] = true
	}
	vus, pris := map[int]bool{}, map[int]bool{} // retrouvés dans le fichier ; tels que le fichier les donne
	for _, e := range n.Elements() {
		k := e.Ident()
		empreinte := e.empreinte()
		e.Recu = Marque(empreinte, k)
		i, connu := parIdent[k]
		if !connu {
			// renommé par le MJ : c'est toujours lui, sauf si le fichier a aussi son nouveau nom
			i, connu = parMarque[k]
			connu = connu && !recus[elements[i].Ident()]
		}
		if !connu {
			parIdent[k] = len(elements)
			pris[len(elements)] = true
			e.ID = 0
			elements = append(elements, e)
			b.Nouveaux++
			continue
		}
		la := &elements[i]
		if la.Extra != e.Extra {
			b.Ailleurs = append(b.Ailleurs, touche(la))
			continue
		}
		vus[i] = true
		range_ := la.empreinte()
		recue, _ := LireMarque(la.Recu)
		switch modifie := recue != range_; {
		case range_ == empreinte:
			// la version du MJ, exportée puis reprise, reste la sienne : l'ancienne marque le dit encore
			if la.Recu == "" && la.Etiquette != Maison {
				la.Recu = e.Recu
			}
			b.Identiques++
		case modifie && (f.Remplacer == nil || !f.Remplacer(la)):
			b.Gardes = append(b.Gardes, touche(la))
		default:
			e.ID = la.ID
			elements[i] = e
			pris[i] = true
			b.MisAJour++
			if modifie {
				b.Remplaces++
			}
		}
	}
	entiers := map[string]bool{"": !f.SansRegles && !f.Suite}
	for _, x := range n.Extras {
		entiers[x.Cle] = true
	}
	for i := range elements[:anciens] {
		if !vus[i] && entiers[elements[i].Extra] {
			b.Absents = append(b.Absents, touche(&elements[i]))
		}
	}
	q := *n
	if f.SansRegles {
		q = *p
	}
	verifier := q.verificateur()
	var refus []string
	for i := range elements {
		if pris[i] {
			continue
		}
		e := elements[i] // déjà normalisé : la vérification n'y change rien
		if err := verifier(&e); err != nil {
			refus = append(refus, fmt.Sprintf("%s « %s » (%v)", e.Type, e.Nom, err))
		}
	}
	q.fusionnerContenu(p, n, entiers[""], &b)
	if refus = append(refus, q.objetsRefuses()...); len(refus) > 0 {
		return Bilan{}, &ErreurElements{refus}
	}
	sort.SliceStable(elements, func(i, j int) bool { return Cle(elements[i].Nom) < Cle(elements[j].Nom) })
	r := q.AvecElements(elements)
	b.Problemes = r.Problemes()
	*p = *r
	return b, nil
}

// fusionnerContenu : l'équipement, le bestiaire et les extras de p, complétés par ceux de n. entier : n est
// tout le fichier des règles.
func (q *Pack) fusionnerContenu(p, n *Pack, entier bool, b *Bilan) {
	q.Equipement = b.Equipement.fusionnerObjets(p.Equipement, n.Equipement, entier)
	q.Exemples = ajouterNommes(p.Exemples, n.Exemples, nomExemple)
	q.ALaMain = ajouterNommes(p.ALaMain, n.ALaMain, titreALaMain)
	q.Bestiaire = p.Bestiaire
	if n.Bestiaire != nil {
		b := *n.Bestiaire
		if p.Bestiaire != nil {
			b.Exemples = ajouterNommes(p.Bestiaire.Exemples, b.Exemples, nomExemple)
			b.ALaMain = ajouterNommes(p.Bestiaire.ALaMain, b.ALaMain, titreALaMain)
		}
		q.Bestiaire = &b
	}
	q.Extras = slices.Clone(p.Extras)
	for _, x := range n.Extras {
		if la := q.Extra(x.Cle); la != nil {
			x.Equipement = b.Equipement.fusionnerObjets(la.Equipement, x.Equipement, true)
			x.Exemples = ajouterNommes(la.Exemples, x.Exemples, nomExemple)
			x.ALaMain = ajouterNommes(la.ALaMain, x.ALaMain, titreALaMain)
			*la = x
		} else {
			x.Equipement = b.Equipement.fusionnerObjets(nil, x.Equipement, true)
			q.Extras = append(q.Extras, x)
		}
	}
}

// RetirerExtra : le pack sans cet extra ni ses éléments, et combien il en avait.
func (p *Pack) RetirerExtra(cle string) (*Pack, int) {
	garde := slices.DeleteFunc(slices.Clone(p.Elements()), func(e Element) bool { return e.Extra == cle })
	q := p.AvecElements(garde)
	q.Extras = slices.DeleteFunc(slices.Clone(p.Extras), func(x Extra) bool { return x.Cle == cle })
	return q, len(p.Elements()) - len(garde)
}
