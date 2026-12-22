package store

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// reseau : un serveur et ses copies inscrites, où un changement peut arriver pendant un échange.
type reseau struct {
	t       *testing.T
	serveur *Store
	copies  []*Store
}

func nouveauReseau(t *testing.T, p string) *reseau {
	t.Helper()
	r := &reseau{t: t, serveur: ouvrir(t)}
	if _, err := r.serveur.ImporterPack(lirePack(t, p), false, "test"); err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *reseau) inscrire() {
	r.t.Helper()
	f := filepath.Join(r.t.TempDir(), "copie.cofdm")
	if _, err := r.serveur.Inscrire(fmt.Sprint("Poste ", len(r.copies)), "mj", f); err != nil {
		r.t.Fatal(err)
	}
	c, err := Ouvrir(f)
	if err != nil {
		r.t.Fatal(err)
	}
	r.t.Cleanup(func() { c.Fermer() })
	r.copies = append(r.copies, c)
}

// echanger : un échange de la copie i ; pendant joue entre la réponse du serveur et son intégration.
func (r *reseau) echanger(i int, pendant func()) Reponse {
	r.t.Helper()
	c := r.copies[i]
	curseur, chs, err := c.Preparer()
	if err != nil {
		r.t.Fatal(err)
	}
	jusqua := EnvoyeJusqua(chs, metaEntier(c.db, MetaSyncEnvoye))
	var envoi []Changement
	b, _ := json.Marshal(chs)
	if err := json.Unmarshal(b, &envoi); err != nil {
		r.t.Fatal(err)
	}
	rep, err := r.serveur.Recevoir(curseur, envoi)
	if err != nil {
		r.t.Fatal(err)
	}
	if pendant != nil {
		pendant()
	}
	var recue Reponse
	b, _ = json.Marshal(rep)
	if err := json.Unmarshal(b, &recue); err != nil {
		r.t.Fatal(err)
	}
	if err := c.Integrer(recue, jusqua); err != nil {
		r.t.Fatal(err)
	}
	return recue
}

// bibliothequeDe : la bibliothèque d'un côté, en un texte comparable.
func bibliothequeDe(s *Store) string {
	lu := s.Pack()
	if lu.Err != nil {
		return "ILLISIBLE " + lu.Err.Error()
	}
	b, _ := json.Marshal(lu.Pack)
	return string(b)
}

func (r *reseau) pareils() {
	r.t.Helper()
	a := bibliothequeDe(r.serveur)
	for i, c := range r.copies {
		if b := bibliothequeDe(c); a != b || strings.HasPrefix(a, "ILLISIBLE") {
			r.t.Fatalf("copie %d :\n%s\nserveur :\n%s", i, b, a)
		}
	}
}

func voieEssai(nom, texte, etat string) string {
	rangs := ""
	if etat != "" {
		rangs = fmt.Sprintf(`,"rangs":[{"nom":"V","action":{"genre":"etat","etat":%q}}]`, etat)
	}
	return fmt.Sprintf(`{"type":"voie","nom":%q,"description":%q%s}`, nom, texte, rangs)
}

// Un élément que le serveur connaît, modifié sur une copie pendant l'échange et devenu incompatible
// avec ce qui arrive, reprend la valeur du serveur : rien n'est supprimé, et le texte local reste au
// conflit.
func TestEchangeElementConnuReprend(t *testing.T) {
	cas := map[string]struct {
		pack, etat, nom string
		avant           func(r *reseau)
	}{
		"état retiré du pack": {avecEtats(brume + "," + givre), "givre", "Partagee", func(r *reseau) {
			if _, err := r.serveur.ImporterPack(lirePack(r.t, avecEtats(brume)), false, "mj"); err != nil {
				r.t.Fatal(err)
			}
		}},
		"nom d'un élément qui arrive": {essaiPack, "", "Neuve", func(r *reseau) {
			creerElement(r.t, r.serveur, voieEssai("Neuve", "serveur", ""))
		}},
	}
	for nom, x := range cas {
		for _, mienne := range []bool{false, true} {
			r := nouveauReseau(t, x.pack)
			id := creerElement(t, r.serveur, voieEssai("Partagee", "v0", ""))
			r.inscrire()
			r.inscrire()
			x.avant(r)
			r.echanger(0, func() {
				if _, err := r.copies[0].ModifierElement(id, []byte(voieEssai(x.nom, "v1", x.etat)), "mj"); err != nil {
					t.Fatal(err)
				}
			})
			r.echanger(0, nil)
			r.echanger(1, nil)
			r.echanger(0, nil)
			r.pareils()
			if e := element(t, r.serveur, "Partagee"); e.ID != id || e.Description != "v0" {
				t.Fatalf("%s : %+v", nom, e)
			}
			c, _ := r.copies[0].Conflits()
			if len(c) != 1 || !strings.Contains(string(c[0].Local), "v1") || !strings.Contains(string(c[0].Serveur), "v0") {
				t.Fatalf("%s : conflits %+v", nom, c)
			}
			err := r.copies[0].ResoudreConflit(c[0].ID, mienne, "mj")
			reste, _ := r.copies[0].Conflits()
			// « la mienne » reste impossible tant que ce qui la contredit est là : le conflit attend
			if mienne != (err != nil) || mienne != (len(reste) == 1) {
				t.Fatalf("%s, mienne=%v : %v, %+v", nom, mienne, err, reste)
			}
			r.echanger(0, nil)
			r.echanger(1, nil)
			r.pareils()
			element(t, r.serveur, "Partagee")
		}
	}
}

// Le même élément créé pendant l'échange et reçu du serveur : un conflit sur celui qui reste, et
// « garder la mienne » écrit son contenu.
func TestEchangeJumeauPendant(t *testing.T) {
	r := nouveauReseau(t, essaiPack)
	r.inscrire()
	garde := creerElement(t, r.serveur, voieEssai("Neuve", "serveur", ""))
	r.echanger(0, func() { creerElement(t, r.copies[0], voieEssai("Neuve", "copie", "")) })
	c, _ := r.copies[0].Conflits()
	if len(c) != 1 || c[0].Genre != ConflitChamp || c[0].Cle != fmt.Sprint(garde) {
		t.Fatalf("conflits : %+v", c)
	}
	if err := r.copies[0].ResoudreConflit(c[0].ID, true, "mj"); err != nil {
		t.Fatal(err)
	}
	r.echanger(0, nil)
	r.echanger(0, nil)
	r.pareils()
	if e := element(t, r.serveur, "Neuve"); e.ID != garde || e.Description != "copie" {
		t.Fatalf("%+v", e)
	}
}

// Résoudre un conflit n'écarte rien sans le dire : un élément que la valeur choisie rend impossible
// devient à son tour un conflit.
func TestEchangeResolutionGardeTrace(t *testing.T) {
	r := nouveauReseau(t, avecEtats(brume))
	r.inscrire()
	if _, err := r.copies[0].ImporterPack(lirePack(t, avecEtats(givre)), false, "mj"); err != nil {
		t.Fatal(err)
	}
	creerElement(t, r.serveur, voieBrume)
	r.echanger(0, nil)
	refuses, _ := r.copies[0].Conflits()
	if _, err := r.copies[0].ImporterPack(lirePack(t, avecEtats(brume+","+givre)), false, "mj"); err != nil {
		t.Fatal(err)
	}
	creerElement(t, r.copies[0], voieEssai("Mienne", "à moi", "givre"))
	for _, x := range refuses {
		if err := r.copies[0].ResoudreConflit(x.ID, false, "mj"); err != nil {
			t.Fatal(err)
		}
	}
	if _, ici := compterNoms(r.copies[0])["Mienne"]; !ici {
		c, _ := r.copies[0].Conflits()
		b, _ := json.Marshal(c)
		if !strings.Contains(string(b), "à moi") {
			t.Fatalf("« Mienne » a disparu sans trace : %+v", c)
		}
	}
	r.echanger(0, nil)
	r.echanger(0, nil)
	r.pareils()
}

func compterNoms(s *Store) map[string]int {
	out := map[string]int{}
	if p := s.Pack().Pack; p != nil {
		for _, e := range p.Elements() {
			out[e.Nom]++
		}
	}
	return out
}
