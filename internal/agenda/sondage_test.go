package agenda

import (
	"strings"
	"testing"
)

func TestSondageNormaliser(t *testing.T) {
	x, err := NormaliserSondage([]byte(`{"campagne":3,"titre":"  Prochaine  ","creneaux":[{"id":1,"date":"2027-03-06","heure":"20h30","duree":"4 h"},{"id":4,"date":"2027-03-13"}],
		"votes":[{"creneau":1,"pj":7,"reponse":"oui"},{"creneau":1,"pj":7,"reponse":"non"},{"creneau":9,"pj":7,"reponse":"oui"},{"creneau":4,"pj":8,"reponse":"bof"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if x.Titre != "Prochaine" || x.Statut != SondageOuvert || x.Suivant != 4 || x.Creneaux[0].Heure != "20:30" {
		t.Fatalf("remise en forme : %+v", x)
	}
	if len(x.Votes) != 1 || x.Votes[0].Reponse != "non" {
		t.Fatalf("votes : %+v", x.Votes)
	}
	for _, mauvais := range []string{
		`{"creneaux":[{"id":1,"date":"2027-03-06"}]}`,                                           // sans campagne
		`{"campagne":3,"creneaux":[]}`,                                                          // sans date
		`{"campagne":3,"creneaux":[{"id":1,"date":"6 mars"}]}`,                                  // date illisible
		`{"campagne":3,"creneaux":[{"id":1,"date":"2027-03-06","heure":"25:00"}]}`,              // heure
		`{"campagne":3,"creneaux":[{"id":1,"date":"2027-03-06"},{"id":1,"date":"2027-03-07"}]}`, // numéro en double
		`{"campagne":3,"statut":"perdu","creneaux":[{"id":1,"date":"2027-03-06"}]}`,
		`{"campagne":3,"retenu":2,"creneaux":[{"id":1,"date":"2027-03-06"}]}`,
		`{"campagne":3,"limite":"bientôt","creneaux":[{"id":1,"date":"2027-03-06"}]}`,
	} {
		if _, err := NormaliserSondage([]byte(mauvais)); err == nil {
			t.Fatalf("accepté : %s", mauvais)
		}
	}
}

func TestSondageVoterEtCreneaux(t *testing.T) {
	x, _ := NormaliserSondage([]byte(`{"campagne":3,"creneaux":[{"id":1,"date":"2027-03-06","heure":"20:00"},{"id":2,"date":"2027-03-13","heure":"20:00"}]}`))
	if _, err := x.Voter(1, 7, "oui", "", 1); err != nil {
		t.Fatal(err)
	}
	x.Voter(2, 7, "peut-être", "MJ", 2)
	if avant, _ := x.Voter(1, 7, "non", "", 3); avant != "oui" || len(x.Votes) != 2 {
		t.Fatalf("revote : %q %+v", avant, x.Votes)
	}
	if _, err := x.Voter(1, 7, "bof", "", 4); err == nil {
		t.Fatal("réponse inconnue acceptée")
	}
	if _, err := x.Voter(5, 7, "oui", "", 4); err == nil {
		t.Fatal("créneau inconnu accepté")
	}
	// le créneau 2 change d'heure : nouveau numéro, ses réponses tombent ; le 1 reste ; un nouveau arrive
	if err := x.RemplacerCreneaux([]CreneauSondage{{ID: 1, Date: "2027-03-06", Heure: "20:00", Duree: "3 h"}, {ID: 2, Date: "2027-03-13", Heure: "14:00"}, {Date: "2027-03-20"}}); err != nil {
		t.Fatal(err)
	}
	if ids := []int{x.Creneaux[0].ID, x.Creneaux[1].ID, x.Creneaux[2].ID}; ids[0] != 1 || ids[1] != 3 || ids[2] != 4 {
		t.Fatalf("numéros : %v", ids)
	}
	if len(x.Votes) != 1 || x.Votes[0].Creneau != 1 {
		t.Fatalf("votes après changement : %+v", x.Votes)
	}
	if err := x.RemplacerCreneaux([]CreneauSondage{{ID: 99, Date: "2027-03-06"}}); err == nil {
		t.Fatal("créneau inconnu accepté")
	}
	if !x.RetirerPJ(7) || len(x.Votes) != 0 {
		t.Fatal("votes du PJ effacé")
	}
	x.Statut = SondageClos
	if _, err := x.Voter(1, 7, "oui", "", 5); err == nil || !strings.Contains(err.Error(), "clos") {
		t.Fatalf("vote sur un sondage clos : %v", err)
	}
}
