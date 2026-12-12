package serveur

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/combat"
	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/modele"
)

// Effets en combat : sur un PJ, sa feuille les porte et le combat suit (pose, décompte à la fin
// de son tour, récurrent, fin du combat) ; sur un monstre, le combat les porte.
func TestEffetsCombatServeur(t *testing.T) {
	b := nouveau(t)
	_, v := b.local("POST", "/api/entites", map[string]any{"type": "pj", "nom": "Aldric", "data": map[string]any{"statut": "actif"}})
	pj := v["id"]
	fu := fmt.Sprintf("/api/entites/%v/feuille", pj)
	if c, v := b.local("PUT", fu, map[string]any{"pv": 20, "pv_actuel": 15, "valeurs": map[string]any{"DEX": 30},
		"inventaire": []any{map[string]any{"nom": "Fiole d'ambre", "quantite": 2, "utilisation": map[string]any{"effet": map[string]any{"immediat": []any{map[string]any{"cible": "pv", "formule": "3"}}}}}}}); c != 200 {
		t.Fatalf("feuille : %d %v", c, v)
	}
	c, v := b.local("POST", "/api/combats", map[string]any{"nom": "Au gué"})
	if c != 201 {
		t.Fatalf("combat : %d %v", c, v)
	}
	u := fmt.Sprintf("/api/combats/%v", v["combat"].(map[string]any)["id"])
	agir := func(a map[string]any) (int, map[string]any) { t.Helper(); return b.local("POST", u+"/actions", a) }
	agir(map[string]any{"type": "ajouter", "kind": "pj", "ref_id": pj})
	agir(map[string]any{"type": "ajouter", "fiche": map[string]any{"nom": "Loup", "init": 1, "defense": 12, "pv": 20,
		"attaques": []any{map[string]any{"nom": "Morsure", "type": "C", "bonus": 3, "dm": "1d6"}}}})
	_, v = b.local("GET", u, nil)
	l := cbts(v)
	aldric, loup := l["Aldric"], l["Loup"]
	def0 := aldric["defense"].(float64)
	if st := v["etat"].(map[string]any); st["ordre"].([]any)[int(st["tour"].(float64))] != aldric["id"] {
		t.Fatalf("Aldric (DEX 30) doit jouer le premier : %v", st["ordre"])
	}

	// un effet en rounds sur la feuille : le combat le reçoit aussitôt
	poser := func(origine string, effet map[string]any) {
		t.Helper()
		if c, v := b.local("POST", fmt.Sprintf("/api/feuilles/%v/effets", pj), map[string]any{"origine": origine, "effet": effet}); c != 200 {
			t.Fatalf("effet %s : %d %v", origine, c, v)
		}
	}
	poser("Givre", map[string]any{"bonus": []any{map[string]any{"cible": "def", "valeur": -2}}, "recurrent": map[string]any{"cible": "pv", "formule": "2", "perte": true}, "duree": map[string]any{"genre": "rounds", "rounds": 2}})
	_, v = b.local("GET", u, nil)
	if a := cbts(v)["Aldric"]; a["defense"] != def0-2 || len(a["effets"].([]any)) != 1 {
		t.Fatalf("effet de la feuille en combat : %v", a)
	}
	// la fin du tour d'Aldric : 2 PV en moins (combat et feuille), un round de moins sur la feuille
	agir(map[string]any{"type": "suivant"})
	_, f := b.local("GET", fu, nil)
	if f["pv_actuel"] != float64(13) || f["effets_actifs"].([]any)[0].(map[string]any)["restant"] != float64(1) {
		t.Fatalf("fin du tour : %v %v", f["pv_actuel"], f["effets_actifs"])
	}
	agir(map[string]any{"type": "suivant"}) // le loup
	agir(map[string]any{"type": "suivant"}) // Aldric : l'effet prend fin
	_, f = b.local("GET", fu, nil)
	_, v = b.local("GET", u, nil)
	if f["pv_actuel"] != float64(11) || f["effets_actifs"] != nil || cbts(v)["Aldric"]["defense"] != def0 || cbts(v)["Aldric"]["effets"] != nil {
		t.Fatalf("expiré : feuille %v %v, combat %v", f["pv_actuel"], f["effets_actifs"], cbts(v)["Aldric"])
	}

	// une fiole bue en combat : les PV rendus paraissent dans le combat, et « Annuler » ne les défait pas
	agir(map[string]any{"type": "pv", "id": aldric["id"], "sens": "degats", "valeur": 1})
	if c, v := b.local("POST", fmt.Sprintf("/api/feuilles/%v/utiliser", pj), map[string]any{"source": "ligne:1"}); c != 200 {
		t.Fatalf("fiole : %d %v", c, v)
	}
	_, v = b.local("GET", u, nil)
	if cbts(v)["Aldric"]["pv"] != float64(13) {
		t.Fatalf("fiole en combat : %v", cbts(v)["Aldric"]["pv"])
	}
	agir(map[string]any{"type": "annuler"}) // les 1 DM s'annulent, pas la fiole
	_, v = b.local("GET", u, nil)
	if _, f = b.local("GET", fu, nil); cbts(v)["Aldric"]["pv"] != float64(14) || f["pv_actuel"] != float64(14) {
		t.Fatalf("annulé : combat %v, feuille %v", cbts(v)["Aldric"]["pv"], f["pv_actuel"])
	}

	// un effet porté par le combat, sur le loup ; refusé sur Aldric
	effet := map[string]any{"bonus": []any{map[string]any{"cible": "def", "valeur": -3}}, "duree": map[string]any{"genre": "combat"}}
	if c, v := agir(map[string]any{"type": "effet", "id": aldric["id"], "origine": "Poix", "effet": effet}); c != 422 || !strings.Contains(fmt.Sprint(v["detail"]), "feuille") {
		t.Fatalf("effet du combat sur un PJ : %d %v", c, v)
	}
	if c, v := agir(map[string]any{"type": "effet", "id": loup["id"], "origine": "Poix", "effet": effet}); c != 200 || cbts(v)["Loup"]["defense"] != float64(9) {
		t.Fatalf("effet sur le loup : %d %v", c, cbts(v)["Loup"])
	}
	if c, v := agir(map[string]any{"type": "effet", "id": loup["id"], "origine": "Rang", "effet": map[string]any{"bonus": []any{map[string]any{"cible": "def", "valeur": 1, "niveau": true}}, "duree": map[string]any{"genre": "combat"}}}); c != 422 {
		t.Fatalf("bonus au niveau sur un monstre : %d %v", c, v)
	}

	// fin du combat : l'effet « jusqu'à la fin du combat » de la feuille prend fin, celui du loup aussi
	poser("Rage froide", map[string]any{"bonus": []any{map[string]any{"cible": "att", "valeur": 1}}, "duree": map[string]any{"genre": "combat"}})
	poser("Sève claire", map[string]any{"bonus": []any{map[string]any{"cible": "init", "valeur": 1}}, "duree": map[string]any{"genre": "jour"}})
	if c, v := agir(map[string]any{"type": "terminer"}); c != 200 || cbts(v)["Loup"]["effets"] != nil {
		t.Fatalf("fin du combat : %d %v", c, cbts(v)["Loup"])
	}
	_, f = b.local("GET", fu, nil)
	if l := f["effets_actifs"].([]any); len(l) != 1 || l[0].(map[string]any)["origine"] != "Sève claire" {
		t.Fatalf("effets de la feuille après le combat : %v", l)
	}
	_, j := b.local("GET", "/api/journal", nil)
	for _, attendu := range []string{"fin du tour en combat : Givre", "fin du combat : Rage froide"} {
		if !strings.Contains(j["_liste"].(string), attendu) {
			t.Fatalf("journal sans %q : %s", attendu, j["_liste"])
		}
	}
}

// Ce que la table voit des effets en combat : leur origine et les rounds restants, jamais leurs
// valeurs ni ce qu'ils touchent.
func TestEffetsCombatJoueurs(t *testing.T) {
	loup := &combat.Combattant{ID: "l", Nom: "Loup", Camp: "ennemi", Pv: 9, PvMax: 20, Etats: map[string]combat.Duree{},
		Effets: []combat.EffetCombat{
			{EffetActif: fiches.EffetActif{Origine: "Poix", Bonus: []fiches.BonusActif{{Cible: "def", Valeur: -3}}, Duree: modele.DureeEffet{Genre: "rounds", Rounds: 4}, Restant: 2}},
			{EffetActif: fiches.EffetActif{Origine: "Rage", Bonus: []fiches.BonusActif{{Cible: "att", Valeur: 7}}, Duree: modele.DureeEffet{Genre: "combat"}}},
		}}
	st := combat.Nouveau("Essai", []*combat.Combattant{loup}, nil)
	b, _ := json.Marshal(reduire(st))
	vu := string(b)
	if !strings.Contains(vu, `"effets":["Poix (2 r.)","Rage"]`) {
		t.Fatalf("effets vus : %s", vu)
	}
	for _, x := range []string{"def", "att", "-3", "7", "bonus", "valeur"} {
		if strings.Contains(vu, x) {
			t.Fatalf("la table voit %q : %s", x, vu)
		}
	}
}
