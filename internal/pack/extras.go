package pack

import "slices"

// Les fichiers d'un jeu : ses règles et son bestiaire, un de chaque, et autant d'extras (suppléments) qu'on
// veut. Tous citent la même « cle ».

// Bestiaire : ce que le fichier du bestiaire apporte en plus de ses monstres.
type Bestiaire struct {
	Revision string    `json:"revision,omitempty"`
	Exemples []Exemple `json:"exemples,omitempty"`
	ALaMain  []ALaMain `json:"a_la_main,omitempty"`
}

// Extra : un supplément. Ses éléments sont avec ceux des règles, chacun portant sa clé.
type Extra struct {
	Cle      string `json:"cle"`
	Nom      string `json:"nom"`
	Revision string `json:"revision,omitempty"`
	// Equipement : son catalogue.
	Equipement []ObjetCatalogue `json:"equipement,omitempty"`
	Exemples   []Exemple        `json:"exemples,omitempty"`
	ALaMain    []ALaMain        `json:"a_la_main,omitempty"`
}

func (v *validation) lesExtras() {
	if b := v.p.Bestiaire; b != nil {
		v.court("bestiaire.revision", b.Revision)
	}
	v.taille("extras", len(v.p.Extras), ExtrasMax)
	v.section("extras", len(v.p.Extras), func(i int) string { return v.p.Extras[i].Cle })
	for i := range v.p.Extras {
		x, ou := &v.p.Extras[i], joindre("extras", i)
		v.nom(ou+".nom", &x.Nom)
		v.court(ou+".revision", x.Revision)
	}
}

// Extra : le supplément de cette clé ; nil : aucun.
func (p *Pack) Extra(cle string) *Extra {
	if p == nil {
		return nil
	}
	if i := slices.IndexFunc(p.Extras, func(x Extra) bool { return x.Cle == cle }); i >= 0 {
		return &p.Extras[i]
	}
	return nil
}

// ReglesSeules : une copie du pack sans éléments, ni rien de ce que portent le bestiaire et les extras.
func (p *Pack) ReglesSeules() *Pack {
	q := p.SansElements()
	q.Equipement, q.Bestiaire, q.Extras, q.Exemples, q.ALaMain = nil, nil, nil, nil, nil
	return q
}

// Leger : une copie du pack sans ce que les écrans lisent à part ; des extras, il reste le nom.
func (p *Pack) Leger() *Pack {
	q := p.ReglesSeules()
	for _, x := range p.Extras {
		q.Extras = append(q.Extras, Extra{Cle: x.Cle, Nom: x.Nom, Revision: x.Revision})
	}
	return q
}

// ElementsDe : les éléments de cet extra (« » : ceux des règles et du MJ).
func (p *Pack) ElementsDe(extra string) []Element {
	return slices.DeleteFunc(slices.Clone(p.Elements()), func(e Element) bool { return e.Extra != extra })
}

// nettoyer retire de ce qui vient d'un fichier ce que seul le serveur pose.
func (p *Pack) nettoyer() {
	for i := range p.Elements() {
		e := &p.Parcours.Elements[i]
		e.ID, e.Recu = 0, ""
	}
}
