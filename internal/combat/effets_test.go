package combat

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/modele"
)

func valeur(n int) json.RawMessage { b, _ := json.Marshal(n); return b }

// Un effet porté par le combat (monstre) : ses bonus changent les valeurs à la pose, le récurrent
// agit à la fin du tour du porteur, la durée décompte puis l'effet se retire ; même origine :
// renouvelé ; fin du combat : retiré. Un PJ relié à sa feuille le reçoit par sa feuille.
func TestEffetsCombat(t *testing.T) {
	loup := F{Nom: "Loup", Init: 12, Defense: 12, Pv: 20, Attaques: []fiches.Attaque{{Nom: "Morsure", Type: "contact", Bonus: 3, Dm: "1d6"}, {Nom: "Hurlement", Type: "magie", Bonus: 1, Dm: "1d4"}}}
	heros := F{ID: 7, Nom: "Héros", Init: 15, Defense: 15, Pv: 12}
	cbts := []*Combattant{depuis(loup, "ennemi", "", "monstre"), depuis(heros, "pj", "", "pj")}
	st := Nouveau("Essai", cbts, essai)
	l, h := cbts[0], cbts[1]
	poser := func(id string, e fiches.EffetActif) error {
		return st.Appliquer(Action{Type: "effet", ID: id, Pose: &e})
	}
	// sur un PJ relié : par sa feuille
	if err := poser(h.ID, fiches.EffetActif{Origine: "Givre", Bonus: []fiches.BonusActif{bonus("def", -2)}, Duree: modele.DureeEffet{Genre: "rounds", Rounds: 2}}); err == nil {
		t.Fatal("effet posé par le combat sur un PJ relié")
	}
	// refus : caractéristique, durée hors combat, arme absente
	for _, e := range []fiches.EffetActif{
		{Origine: "Force", Bonus: []fiches.BonusActif{bonus("FOR", 2)}, Duree: modele.DureeEffet{Genre: "combat"}},
		{Origine: "Jour", Bonus: []fiches.BonusActif{bonus("def", 2)}, Duree: modele.DureeEffet{Genre: "jour"}},
		{Origine: "Croc", Bonus: []fiches.BonusActif{bonus("arme_dm", 2)}, Arme: &fiches.ArmeVisee{Nom: "Griffe"}, Duree: modele.DureeEffet{Genre: "combat"}},
	} {
		if err := poser(l.ID, e); err == nil {
			t.Fatalf("effet accepté : %+v", e)
		}
	}
	givre := fiches.EffetActif{Origine: "Givre", Bonus: []fiches.BonusActif{bonus("def", -2), bonus("dm_c", 2), bonus("pv", 5)},
		Recurrent: &modele.Recurrent{Cible: "pv", Formule: "3", Perte: true}, Duree: modele.DureeEffet{Genre: "rounds", Rounds: 2}}
	if err := poser(l.ID, givre); err != nil {
		t.Fatal(err)
	}
	if l.val("v.defense") != 10 || l.Attaques[0].Dm != "1d6+2" || l.Attaques[1].Dm != "1d4" || l.PvMax != 25 || l.Pv != 20 || len(l.Effets) != 1 || l.Effets[0].Restant != 2 {
		t.Fatalf("après la pose : DEF %d, DM %q %q, PV %d/%d, %+v", l.val("v.defense"), l.Attaques[0].Dm, l.Attaques[1].Dm, l.Pv, l.PvMax, l.Effets)
	}
	// renouvelé : rien ne s'ajoute deux fois
	if err := poser(l.ID, givre); err != nil || l.val("v.defense") != 10 || l.Attaques[0].Dm != "1d6+2" || len(l.Effets) != 1 {
		t.Fatalf("renouvelé : %v, DEF %d, DM %q", err, l.val("v.defense"), l.Attaques[0].Dm)
	}
	// le héros joue : rien ne change pour le loup ; le loup finit son tour : 3 PV, 1 round
	st.Appliquer(Action{Type: "suivant"})
	if l.Pv != 20 || l.Effets[0].Restant != 2 {
		t.Fatalf("fin du tour du héros : PV %d, %d rounds", l.Pv, l.Effets[0].Restant)
	}
	st.Appliquer(Action{Type: "suivant"})
	if l.Pv != 17 || l.Effets[0].Restant != 1 {
		t.Fatalf("fin du tour du loup : PV %d, %d rounds", l.Pv, l.Effets[0].Restant)
	}
	st.Appliquer(Action{Type: "suivant"})
	st.Appliquer(Action{Type: "suivant"})
	if l.Pv != 14 || len(l.Effets) != 0 || l.val("v.defense") != 12 || l.Attaques[0].Dm != "1d6" || l.PvMax != 20 {
		t.Fatalf("expiré : PV %d/%d, DEF %d, DM %q, %+v", l.Pv, l.PvMax, l.val("v.defense"), l.Attaques[0].Dm, l.Effets)
	}
	// le MJ a réécrit la formule entre-temps : le retrait ne touche que son terme
	st.Appliquer(Action{Type: "effet", ID: l.ID, Pose: &fiches.EffetActif{Origine: "Croc", Bonus: []fiches.BonusActif{bonus("arme_dm", 1)}, Arme: &fiches.ArmeVisee{Nom: "Morsure"}, Duree: modele.DureeEffet{Genre: "main"}}})
	l.Attaques[0].Dm = "1d6+1+12"
	if err := st.Appliquer(Action{Type: "arreter_effet", ID: l.ID, Valeur: valeur(l.Effets[0].ID)}); err != nil || l.Attaques[0].Dm != "1d6+12" {
		t.Fatalf("arrêté : %v, DM %q", err, l.Attaques[0].Dm)
	}
	// fin du combat : les effets que le combat porte s'en vont
	st.Appliquer(Action{Type: "effet", ID: l.ID, Pose: &fiches.EffetActif{Origine: "Rage", Bonus: []fiches.BonusActif{bonus("att", 2)}, Duree: modele.DureeEffet{Genre: "combat"}}})
	if l.Attaques[0].Bonus != 5 || l.Attaques[1].Bonus != 3 {
		t.Fatalf("attaque +2 : %+v", l.Attaques)
	}
	st.Appliquer(Action{Type: "terminer"})
	if len(l.Effets) != 0 || l.Attaques[0].Bonus != 3 {
		t.Fatalf("fin du combat : %+v %+v", l.Effets, l.Attaques)
	}
	journal := ""
	for _, x := range st.Log {
		journal += x.T + "\n"
	}
	for _, attendu := range []string{"**Loup** : Givre", "n'est plus sous Givre", "Rage (fin du combat)", "3 DM"} {
		if !strings.Contains(journal, attendu) {
			t.Fatalf("journal sans %q :\n%s", attendu, journal)
		}
	}
}

// Les effets de la feuille d'un PJ : copiés sur son combattant ; leur récurrent agit en combat ;
// RafraichirPJ reprend les valeurs de la feuille, PV compris ou non.
func TestEffetsCombatFeuille(t *testing.T) {
	pv := 10
	poison := fiches.EffetActif{ID: 1, Origine: "Venin", Recurrent: &modele.Recurrent{Cible: "pv", Formule: "2", Perte: true}, Duree: modele.DureeEffet{Genre: "rounds", Rounds: 3}, Restant: 3}
	f := F{ID: 7, Nom: "Héros", Init: 15, Defense: 15, Pv: 12, PvActuel: &pv, Effets: []fiches.EffetActif{poison}}
	h := depuis(f, "pj", "", "pj")
	st := Nouveau("Essai", []*Combattant{h}, essai)
	if len(h.Effets) != 1 || !h.Effets[0].Feuille {
		t.Fatalf("copie des effets de la feuille : %+v", h.Effets)
	}
	if err := st.Appliquer(Action{Type: "arreter_effet", ID: h.ID, Valeur: valeur(1)}); err == nil {
		t.Fatal("effet de la feuille arrêté par le combat")
	}
	st.Appliquer(Action{Type: "suivant"})
	if h.Pv != 8 || h.Effets[0].Restant != 3 {
		t.Fatalf("fin du tour : PV %d, %d rounds (le serveur décompte sur la feuille)", h.Pv, h.Effets[0].Restant)
	}
	// le MJ a mis la DEF à 30 en combat ; la feuille perd l'effet et gagne DEF +2 : le combat prend
	// l'écart (32), et la copie des effets
	h.Valeurs["v.defense"] = 30
	apres := f
	apres.Defense, apres.Effets = 17, nil
	pv = 11
	if !st.RafraichirPJ(7, *f.fiche(), *apres.fiche(), false) || h.val("v.defense") != 32 || h.Pv != 8 || len(h.Effets) != 0 {
		t.Fatalf("rafraîchi sans PV : DEF %d, PV %d, %+v", h.val("v.defense"), h.Pv, h.Effets)
	}
	if !st.RafraichirPJ(7, *apres.fiche(), *apres.fiche(), true) || h.Pv != 11 {
		t.Fatalf("rafraîchi avec PV : %d", h.Pv)
	}
	moins := apres
	moins.Pv = 9 // PV max en baisse de 3 : 9, PV plafonnés
	st.RafraichirPJ(7, *apres.fiche(), *moins.fiche(), false)
	if h.Pv != 9 || h.PvMax != 9 {
		t.Fatalf("plafonnés : %d/%d", h.Pv, h.PvMax)
	}
}

// Un bonus borné à la pose (PV max, PM max, RD) se retire de ce qu'il a vraiment changé ; une
// formule de DM vide n'est pas touchée ; deux effets de même origine sur deux armes coexistent.
func TestEffetsCombatBornes(t *testing.T) {
	loup := F{Nom: "Loup", Init: 12, Defense: 12, Pv: 3, Rd: 1, Attaques: []fiches.Attaque{{Nom: "Morsure", Type: "contact", Bonus: 3, Dm: "1d6"}, {Nom: "Griffe", Type: "contact", Bonus: 2}}}
	l := depuis(loup, "ennemi", "", "monstre")
	st := Nouveau("Essai", []*Combattant{l}, essai)
	e := fiches.EffetActif{Origine: "Fange", Bonus: []fiches.BonusActif{bonus("pv", -5), bonus("pm", -2), bonus("rd", -4), bonus("dm", 2)}, Duree: modele.DureeEffet{Genre: "main"}}
	if err := st.Appliquer(Action{Type: "effet", ID: l.ID, Pose: &e}); err != nil {
		t.Fatal(err)
	}
	if l.PvMax != 1 || l.res("pm").Max != 0 || l.val("champ.rd") != 0 || l.Attaques[0].Dm != "1d6+2" || l.Attaques[1].Dm != "" {
		t.Fatalf("posé : PV %d, PM %d, RD %d, %+v", l.PvMax, l.res("pm").Max, l.val("champ.rd"), l.Attaques)
	}
	st.Appliquer(Action{Type: "arreter_effet", ID: l.ID, Valeur: valeur(l.Effets[0].ID)})
	if l.PvMax != 3 || l.res("pm").Max != 0 || l.val("champ.rd") != 1 || l.Attaques[0].Dm != "1d6" || l.Attaques[1].Dm != "" {
		t.Fatalf("arrêté : PV %d, PM %d, RD %d, %+v", l.PvMax, l.res("pm").Max, l.val("champ.rd"), l.Attaques)
	}
	for _, arme := range []string{"Morsure", "Griffe", "Morsure"} {
		b := fiches.EffetActif{Origine: "Aiguisé", Bonus: []fiches.BonusActif{bonus("arme_att", 1)}, Arme: &fiches.ArmeVisee{Nom: arme}, Duree: modele.DureeEffet{Genre: "combat"}}
		st.Appliquer(Action{Type: "effet", ID: l.ID, Pose: &b})
	}
	if len(l.Effets) != 2 || l.Attaques[0].Bonus != 4 || l.Attaques[1].Bonus != 3 {
		t.Fatalf("même origine, deux armes : %+v %+v", l.Effets, l.Attaques)
	}
}

// Dés virtuels coupés : le jet d'un effet récurrent (formule de dés) se saisit ; une valeur fixe
// s'applique seule ; « terminer » efface les jets encore attendus.
func TestEffetsCombatJetSaisi(t *testing.T) {
	l := depuis(F{Nom: "Loup", Init: 12, Defense: 12, Pv: 20}, "ennemi", "", "monstre")
	st := Nouveau("Essai", []*Combattant{l}, essai)
	st.SaisirDes(true)
	for _, x := range []struct{ o, f string }{{"Poison", "1d4"}, {"Braise", "2"}} {
		e := fiches.EffetActif{Origine: x.o, Recurrent: &modele.Recurrent{Cible: "pv", Formule: x.f, Perte: true}, Duree: modele.DureeEffet{Genre: "combat"}}
		if err := st.Appliquer(Action{Type: "effet", ID: l.ID, Pose: &e}); err != nil {
			t.Fatal(err)
		}
	}
	st.Appliquer(Action{Type: "suivant"})
	if l.Pv != 18 || len(st.Jets) != 1 || st.Jets[0].Origine != "Poison" || st.Jets[0].Formule != "1d4" {
		t.Fatalf("fin du tour : PV %d, jets %+v", l.Pv, st.Jets)
	}
	if err := st.Appliquer(Action{Type: "jet_recurrent", Cle: "9", Valeur: valeur(3)}); err == nil {
		t.Fatal("jet inconnu accepté")
	}
	if err := st.Appliquer(Action{Type: "jet_recurrent", Cle: strconv.Itoa(st.Jets[0].ID), Valeur: valeur(3)}); err != nil || l.Pv != 15 || st.Jets != nil {
		t.Fatalf("jet saisi : %v, PV %d, %+v", err, l.Pv, st.Jets)
	}
	st.Appliquer(Action{Type: "suivant"})
	st.Appliquer(Action{Type: "terminer"})
	if st.Jets != nil {
		t.Fatalf("jets après la fin : %+v", st.Jets)
	}
}
