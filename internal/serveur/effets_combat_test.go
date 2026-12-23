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

// un combat « Au gué » : Aldric (PJ, feuille à 15/20 PV, joue le premier) contre un loup.
func (b *banc) combatAuGue() (pj any, fu string, agir func(map[string]any) (int, map[string]any), etat func() map[string]map[string]any) {
	t := b.t
	t.Helper()
	b.local("POST", "/api/pack/import", reglesEffets)
	_, v := b.local("POST", "/api/entites", map[string]any{"type": "pj", "nom": "Aldric", "data": map[string]any{"statut": "actif"}})
	pj = v["id"]
	fu = fmt.Sprintf("/api/entites/%v/feuille", pj)
	if c, v := b.local("PUT", fu, map[string]any{"ressources": vie(20, 15), "carac": map[string]any{"dex": 30},
		"inventaire": []any{map[string]any{"nom": "Fiole d'ambre", "quantite": 2, "utilisation": map[string]any{"effet": map[string]any{"immediat": []any{map[string]any{"cible": "pv", "formule": "3"}}}}}}}); c != 200 {
		t.Fatalf("feuille : %d %v", c, v)
	}
	c, v := b.local("POST", "/api/combats", map[string]any{"nom": "Au gué"})
	if c != 201 {
		t.Fatalf("combat : %d %v", c, v)
	}
	u := fmt.Sprintf("/api/combats/%v", v["combat"].(map[string]any)["id"])
	agir = func(a map[string]any) (int, map[string]any) { t.Helper(); return b.local("POST", u+"/actions", a) }
	etat = func() map[string]map[string]any { t.Helper(); _, v := b.local("GET", u, nil); return cbts(v) }
	agir(map[string]any{"type": "ajouter", "kind": "pj", "ref_id": pj})
	agir(map[string]any{"type": "ajouter", "fiche": map[string]any{"nom": "Loup", "valeurs": map[string]any{"v.initiative": 1, "v.defense": 12}, "pv": 20,
		"attaques": []any{map[string]any{"nom": "Morsure", "type": "contact", "bonus": 3, "dm": "1d6"}}}})
	_, v = b.local("GET", u, nil)
	if st := v["etat"].(map[string]any); st["ordre"].([]any)[int(st["tour"].(float64))] != cbts(v)["Aldric"]["id"] {
		t.Fatalf("Aldric (DEX 30) doit jouer le premier : %v", st["ordre"])
	}
	return
}

func resumeEffets(f map[string]any) []string {
	var out []string
	l, _ := f["effets_actifs"].([]any)
	for _, x := range l {
		e := x.(map[string]any)
		out = append(out, fmt.Sprintf("%v:%v", e["origine"], e["restant"]))
	}
	return out
}

// Effets en combat : sur un PJ, sa feuille les porte et le combat suit (pose depuis la feuille ou
// depuis le combat, décompte à la fin de son tour, récurrent, fin du combat) ; sur un monstre, le
// combat les porte.
func TestEffetsCombatServeur(t *testing.T) {
	b := nouveau(t)
	pj, fu, agir, etat := b.combatAuGue()
	aldric, loup := etat()["Aldric"], etat()["Loup"]
	def0 := val(aldric, "v.defense").(float64)

	// un effet en rounds posé sur la feuille : le combat le reçoit aussitôt
	poser := func(origine string, effet map[string]any) {
		t.Helper()
		if c, v := b.local("POST", fmt.Sprintf("/api/feuilles/%v/effets", pj), map[string]any{"origine": origine, "effet": effet}); c != 200 {
			t.Fatalf("effet %s : %d %v", origine, c, v)
		}
	}
	poser("Givre", map[string]any{"bonus": []any{map[string]any{"cible": "v.defense", "valeur": -2}}, "recurrent": map[string]any{"cible": "pv", "formule": "2", "perte": true}, "duree": map[string]any{"genre": "rounds", "rounds": 2}})
	if a := etat()["Aldric"]; val(a, "v.defense") != def0-2 || len(a["effets"].([]any)) != 1 {
		t.Fatalf("effet de la feuille en combat : %v", a)
	}
	// la fin du tour d'Aldric : 2 PV en moins (combat et feuille), un round de moins sur la feuille
	agir(map[string]any{"type": "suivant"})
	_, f := b.local("GET", fu, nil)
	if res(f, "pv", "actuel") != float64(13) || fmt.Sprint(resumeEffets(f)) != "[Givre:1]" {
		t.Fatalf("fin du tour : %v %v", res(f, "pv", "actuel"), resumeEffets(f))
	}
	agir(map[string]any{"type": "suivant"}) // le loup
	agir(map[string]any{"type": "suivant"}) // Aldric : l'effet prend fin
	_, f = b.local("GET", fu, nil)
	if a := etat()["Aldric"]; res(f, "pv", "actuel") != float64(11) || f["effets_actifs"] != nil || val(a, "v.defense") != def0 || a["effets"] != nil {
		t.Fatalf("expiré : feuille %v %v, combat %v", res(f, "pv", "actuel"), f["effets_actifs"], a)
	}
	// « Annuler » défait toute la fin de tour : PV, et l'effet rendu sur la feuille et au combat
	if c, v := agir(map[string]any{"type": "annuler"}); c != 200 {
		t.Fatalf("annuler : %d %v", c, v)
	}
	_, f = b.local("GET", fu, nil)
	if a := etat()["Aldric"]; res(f, "pv", "actuel") != float64(13) || fmt.Sprint(resumeEffets(f)) != "[Givre:1]" || val(a, "v.defense") != def0-2 || len(a["effets"].([]any)) != 1 {
		t.Fatalf("fin de tour annulée : feuille %v %v, combat %v", res(f, "pv", "actuel"), resumeEffets(f), a)
	}
	agir(map[string]any{"type": "suivant"}) // de nouveau : Givre prend fin

	// une fiole bue en combat : les PV rendus paraissent dans le combat, et « Annuler » ne les défait pas
	agir(map[string]any{"type": "pv", "id": aldric["id"], "sens": "degats", "valeur": 1})
	if c, v := b.local("POST", fmt.Sprintf("/api/feuilles/%v/utiliser", pj), map[string]any{"source": "ligne:1"}); c != 200 {
		t.Fatalf("fiole : %d %v", c, v)
	}
	if pv := etat()["Aldric"]["pv"]; pv != float64(13) {
		t.Fatalf("fiole en combat : %v", pv)
	}
	agir(map[string]any{"type": "annuler"}) // les 1 DM s'annulent, pas la fiole
	if _, f = b.local("GET", fu, nil); etat()["Aldric"]["pv"] != float64(14) || res(f, "pv", "actuel") != float64(14) {
		t.Fatalf("annulé : combat %v, feuille %v", etat()["Aldric"]["pv"], res(f, "pv", "actuel"))
	}

	// la DEF que le MJ a changée en combat reste, à l'annulation comme à la pose d'un effet
	agir(map[string]any{"type": "modifier", "id": aldric["id"], "champs": map[string]any{"valeurs": map[string]any{"v.defense": 25}}})
	agir(map[string]any{"type": "pv", "id": loup["id"], "sens": "degats", "valeur": 1})
	agir(map[string]any{"type": "annuler"})
	if d := val(etat()["Aldric"], "v.defense"); d != float64(25) {
		t.Fatalf("modification du MJ perdue à l'annulation : %v", d)
	}
	// un effet posé depuis le combat sur Aldric : sur sa feuille ; « Annuler » le retire
	if c, v := agir(map[string]any{"type": "effet", "id": aldric["id"], "origine": "Poix", "effet": map[string]any{"bonus": []any{map[string]any{"cible": "v.defense", "valeur": -3}}, "duree": map[string]any{"genre": "jour"}}}); c != 200 || val(cbts(v)["Aldric"], "v.defense") != float64(22) {
		t.Fatalf("effet du combat sur un PJ : %d %v", c, cbts(v)["Aldric"])
	}
	if _, f = b.local("GET", fu, nil); fmt.Sprint(resumeEffets(f)) != "[Poix:<nil>]" {
		t.Fatalf("Poix sur la feuille : %v", resumeEffets(f))
	}
	agir(map[string]any{"type": "annuler"})
	if _, f = b.local("GET", fu, nil); f["effets_actifs"] != nil || val(etat()["Aldric"], "v.defense") != float64(25) {
		t.Fatalf("pose annulée : %v, DEF %v", resumeEffets(f), val(etat()["Aldric"], "v.defense"))
	}

	// un effet porté par le combat, sur le loup
	effet := map[string]any{"bonus": []any{map[string]any{"cible": "v.defense", "valeur": -3}}, "duree": map[string]any{"genre": "combat"}}
	if c, v := agir(map[string]any{"type": "effet", "id": loup["id"], "origine": "Poix", "effet": effet}); c != 200 || val(cbts(v)["Loup"], "v.defense") != float64(9) {
		t.Fatalf("effet sur le loup : %d %v", c, cbts(v)["Loup"])
	}
	if c, v := agir(map[string]any{"type": "effet", "id": loup["id"], "origine": "Rang", "effet": map[string]any{"bonus": []any{map[string]any{"cible": "v.defense", "valeur": 1, "niveau": true}}, "duree": map[string]any{"genre": "combat"}}}); c != 422 {
		t.Fatalf("bonus au niveau sur un monstre : %d %v", c, v)
	}

	// fin du combat : l'effet « jusqu'à la fin du combat » de la feuille prend fin, celui du loup aussi
	poser("Rage froide", map[string]any{"bonus": []any{map[string]any{"cible": "groupe.attaques", "valeur": 1}}, "duree": map[string]any{"genre": "combat"}})
	poser("Sève claire", map[string]any{"bonus": []any{map[string]any{"cible": "v.initiative", "valeur": 1}}, "duree": map[string]any{"genre": "jour"}})
	if c, v := agir(map[string]any{"type": "terminer"}); c != 200 || cbts(v)["Loup"]["effets"] != nil {
		t.Fatalf("fin du combat : %d %v", c, cbts(v)["Loup"])
	}
	if _, f = b.local("GET", fu, nil); fmt.Sprint(resumeEffets(f)) != "[Sève claire:<nil>]" {
		t.Fatalf("effets de la feuille après le combat : %v", resumeEffets(f))
	}
	_, j := b.local("GET", "/api/journal", nil)
	for _, attendu := range []string{"fin du tour en combat : Givre", "fin du combat : Rage froide", "annulation en combat"} {
		if !strings.Contains(fmt.Sprint(j), attendu) {
			t.Fatalf("journal sans %q : %v", attendu, j)
		}
	}
}

// Un joueur qui écrit la feuille de son PJ pendant un combat n'agit pas sur le combat : ni PV, ni
// DEF, ni effets n'y changent (la feuille, elle, garde ce qu'il a le droit d'écrire).
func TestEffetsCombatJoueurEcrit(t *testing.T) {
	b, _ := bancReseau(t)
	_, fu, _, etat := b.combatAuGue()
	if c, _ := b.local("POST", "/api/acces/joueurs", map[string]any{"active": true}); c != 200 {
		t.Fatal("page des joueurs")
	}
	if c, _ := b.local("PUT", "/api/joueurs/edition", map[string]any{"active": true}); c != 200 {
		t.Fatal("édition des joueurs")
	}
	avant := etat()["Aldric"]
	var lue map[string]any
	_, corps := b.joueurLibre("GET", fu, nil, false)
	json.Unmarshal([]byte(corps), &lue)
	lue["ressources"], lue["divers"] = vie(50, 50), map[string]any{"defense": 30}
	lue["carac"] = map[string]any{"dex": 1}
	lue["evenement"] = "jour"
	if c, corps := b.joueurLibre("PUT", fu, lue, true); c != 200 {
		t.Fatalf("écriture du joueur : %d %s", c, corps)
	}
	apres := etat()["Aldric"]
	for _, k := range []string{"pv", "pvMax", "valeurs", "ressources", "effets"} {
		if fmt.Sprint(apres[k]) != fmt.Sprint(avant[k]) {
			t.Fatalf("le joueur a changé %s dans le combat : %v → %v", k, avant[k], apres[k])
		}
	}
}

// Ce que la table voit des effets en combat : leur origine et les rounds restants, jamais leurs
// valeurs ni ce qu'ils touchent ; rien d'un combattant caché.
func TestEffetsCombatJoueurs(t *testing.T) {
	effets := []combat.EffetCombat{
		{EffetActif: fiches.EffetActif{Origine: "Poix", Bonus: []fiches.BonusActif{{Cible: "v.defense", Valeur: -3}}, Duree: modele.DureeEffet{Genre: "rounds", Rounds: 4}, Restant: 2}},
		{EffetActif: fiches.EffetActif{Origine: "Rage", Bonus: []fiches.BonusActif{{Cible: "groupe.attaques", Valeur: 7}}, Duree: modele.DureeEffet{Genre: "combat"}}},
	}
	loup := &combat.Combattant{ID: "l", Nom: "Loup", Camp: "ennemi", Pv: 9, PvMax: 20, Etats: map[string]combat.Duree{}, Effets: effets}
	ombre := &combat.Combattant{ID: "o", Nom: "Ombre", Camp: "ennemi", Pv: 9, PvMax: 20, Etats: map[string]combat.Duree{}, Cache: true,
		Effets: []combat.EffetCombat{{EffetActif: fiches.EffetActif{Origine: "Voile secret", Duree: modele.DureeEffet{Genre: "combat"}}}}}
	st := combat.Nouveau("Essai", []*combat.Combattant{loup, ombre}, nil)
	b, _ := json.Marshal(reduire(st))
	vu := string(b)
	if !strings.Contains(vu, `"effets":["Poix (2 r.)","Rage"]`) {
		t.Fatalf("effets vus : %s", vu)
	}
	for _, x := range []string{"v.defense", "attaques", "-3", "7", "bonus", "valeur", "Voile", "Ombre"} {
		if strings.Contains(vu, x) {
			t.Fatalf("la table voit %q : %s", x, vu)
		}
	}
}

// « Annuler » ne défait que ce que l'action a fait, même quand la feuille a repris depuis le numéro
// d'un effet (arrêté, puis un autre posé) : l'autre effet reste, et un effet remis dont le numéro
// est pris en reçoit un libre.
func TestEffetsCombatDefaire(t *testing.T) {
	poix := fiches.EffetActif{ID: 1, Origine: "Poix", Le: 10}
	rage := fiches.EffetActif{ID: 1, Origine: "Rage", Le: 20}
	// l'action annulée avait posé Poix ; Poix arrêté depuis, Rage posé avec son numéro
	x := ecartEffets{Avant: nil, Apres: []fiches.EffetActif{poix}}
	if l := x.defaire([]fiches.EffetActif{rage}); len(l) != 1 || l[0].Origine != "Rage" {
		t.Fatalf("Rage retiré à la place de Poix : %+v", l)
	}
	// l'action annulée avait terminé Givre (n° 2) ; Sève a pris le n° 2 depuis : Givre revient en n° 3
	givre := fiches.EffetActif{ID: 2, Origine: "Givre", Le: 5, Restant: 1}
	seve := fiches.EffetActif{ID: 2, Origine: "Sève", Le: 30}
	x = ecartEffets{Avant: []fiches.EffetActif{givre}, Apres: nil}
	if l := x.defaire([]fiches.EffetActif{seve}); len(l) != 2 || l[0].Origine != "Sève" || l[1].Origine != "Givre" || l[1].ID != 3 {
		t.Fatalf("Givre non rétabli : %+v", l)
	}
	// un round décompté : rendu
	x = ecartEffets{Avant: []fiches.EffetActif{givre}, Apres: []fiches.EffetActif{{ID: 2, Origine: "Givre", Le: 5, Restant: 0}}}
	if l := x.defaire([]fiches.EffetActif{{ID: 2, Origine: "Givre", Le: 5, Restant: 0}}); len(l) != 1 || l[0].Restant != 1 {
		t.Fatalf("round non rendu : %+v", l)
	}
}

// Un effet caché : le joueur (sa feuille lue, la réponse de son écriture, l'historique d'une
// utilisation qui l'a remplacé) et la table (combat réduit) n'en voient que « effet » et sa durée,
// jamais son nom ni qui l'a posé ; le MJ voit tout. Posé depuis la feuille ou depuis le combat.
func TestEffetCache(t *testing.T) {
	b, _ := bancReseau(t)
	pj, fu, agir, etat := b.combatAuGue()
	_, v := b.local("GET", fu, nil)
	inv := append(v["inventaire"].([]any), map[string]any{"nom": "Plaque de saule", "quantite": 1,
		"utilisation": map[string]any{"effet": map[string]any{"bonus": []any{map[string]any{"cible": "v.defense", "valeur": 2}}, "duree": map[string]any{"genre": "combat"}}}})
	b.local("PUT", fu, map[string]any{"attaques": []any{map[string]any{"nom": "Épée", "type": "contact", "dm": "1d8"}}, "inventaire": inv})
	poser := func(origine string, def int) {
		t.Helper()
		if c, v := b.local("POST", fmt.Sprintf("/api/feuilles/%v/effets", pj), map[string]any{"origine": origine, "cache": true,
			"effet": map[string]any{"bonus": []any{map[string]any{"cible": "v.defense", "valeur": def}, map[string]any{"cible": "degats", "valeur": 1}}, "duree": map[string]any{"genre": "rounds", "rounds": 3}}}); c != 200 {
			t.Fatalf("effet caché : %d %v", c, v)
		}
	}
	poser("Marque du Veilleur", -1)
	// une utilisation remplace la marque : sa copie part dans l'historique (pour l'annulation)
	_, v = b.local("GET", fu, nil)
	plaque := fmt.Sprintf("ligne:%v", ligneNommee(v, "Plaque de saule")["id"])
	if c, v := b.local("POST", fmt.Sprintf("/api/feuilles/%v/utiliser", pj), map[string]any{"source": plaque, "cumul": "remplacer"}); c != 200 {
		t.Fatalf("plaque : %d %v", c, v)
	}
	poser("Marque du Veilleur", -1)
	// posés depuis le combat : sur le PJ (sa feuille le porte) et sur le loup
	for nom, origine := range map[string]string{"Aldric": "Voile de suie", "Loup": "Souffle de cendre"} {
		if c, v := agir(map[string]any{"type": "effet", "id": etat()[nom]["id"], "origine": origine, "cache": true,
			"effet": map[string]any{"bonus": []any{map[string]any{"cible": "v.defense", "valeur": -1}}, "duree": map[string]any{"genre": "combat"}}}); c != 200 {
			t.Fatalf("effet caché sur %s : %d %v", nom, c, v)
		}
	}
	_, f := b.local("GET", fu, nil)
	for _, x := range []string{"Marque du Veilleur", "Voile de suie"} {
		if !strings.Contains(fmt.Sprint(f), x) {
			t.Fatalf("le MJ ne voit pas « %s » : %v", x, f["effets_actifs"])
		}
	}
	if !strings.Contains(fmt.Sprint(f["usages"]), "Marque du Veilleur") {
		t.Fatalf("le MJ n'a plus de quoi annuler : %v", f["usages"])
	}
	b.local("POST", "/api/acces/joueurs", map[string]any{"active": true})
	b.local("PUT", "/api/joueurs/edition", map[string]any{"active": true})
	_, feuille := b.joueurLibre("GET", fu, nil, false)
	if strings.Count(feuille, `"origine":"effet"`) != 2 {
		t.Fatalf("feuille du joueur sans les effets cachés : %s", feuille)
	}
	var lue map[string]any
	json.Unmarshal([]byte(feuille), &lue)
	c, ecrit := b.joueurLibre("PUT", fu, lue, true)
	if c != 200 {
		t.Fatalf("écriture du joueur : %d %s", c, ecrit)
	}
	// le joueur a renvoyé « effet » : la feuille garde les vrais noms
	if _, f := b.local("GET", fu, nil); !strings.Contains(fmt.Sprint(f["effets_actifs"]), "Voile de suie") {
		t.Fatalf("noms perdus après l'écriture du joueur : %v", f["effets_actifs"])
	}
	vu, _ := json.Marshal(b.s.combatJoueurs(0, false))
	for _, x := range []string{feuille, ecrit, string(vu)} {
		for _, secret := range []string{"Marque", "Veilleur", "Voile", "suie", "Souffle", "cendre"} {
			if strings.Contains(x, secret) {
				t.Fatalf("« %s » vu par les joueurs : %s", secret, x)
			}
		}
	}
	if !strings.Contains(string(vu), `"effet (3 r.)"`) || !strings.Contains(string(vu), `"effet"`) {
		t.Fatalf("combat vu par la table : %s", vu)
	}
}

// Dés virtuels coupés : le jet d'un effet récurrent sur un PJ attend le MJ (jets), qui le saisit ;
// les PV vont sur la feuille ; « terminer » efface les jets encore attendus.
func TestEffetsCombatJetSaisiServeur(t *testing.T) {
	b := nouveau(t)
	_, fu, agir, etat := b.combatAuGue()
	if c, _ := b.local("PUT", "/api/fonctionnalites", map[string]bool{"des": false}); c != 200 {
		t.Fatal("dés virtuels")
	}
	if c, v := agir(map[string]any{"type": "effet", "id": etat()["Aldric"]["id"], "origine": "Sève claire",
		"effet": map[string]any{"recurrent": map[string]any{"cible": "pv", "formule": "1d4"}, "duree": map[string]any{"genre": "combat"}}}); c != 200 {
		t.Fatalf("effet : %d %v", c, v)
	}
	c, v := agir(map[string]any{"type": "suivant"})
	jets, _ := v["etat"].(map[string]any)["jets"].([]any)
	if c != 200 || len(jets) != 1 || etat()["Aldric"]["pv"] != float64(15) {
		t.Fatalf("fin du tour : %d jets %v, PV %v", c, jets, etat()["Aldric"]["pv"])
	}
	n := jets[0].(map[string]any)["id"]
	if c, v := agir(map[string]any{"type": "jet_recurrent", "cle": fmt.Sprint(n), "valeur": 3}); c != 200 || etat()["Aldric"]["pv"] != float64(18) {
		t.Fatalf("jet saisi : %d %v", c, v)
	}
	if _, f := b.local("GET", fu, nil); res(f, "pv", "actuel") != float64(18) {
		t.Fatalf("PV de la feuille : %v", res(f, "pv", "actuel"))
	}
	if c, _ := agir(map[string]any{"type": "jet_recurrent", "cle": fmt.Sprint(n), "valeur": 3}); c == 200 {
		t.Fatal("jet appliqué deux fois")
	}
	agir(map[string]any{"type": "suivant"})
	agir(map[string]any{"type": "suivant"})
	_, v = agir(map[string]any{"type": "terminer"})
	if j := v["etat"].(map[string]any)["jets"]; j != nil {
		t.Fatalf("jets après la fin : %v", j)
	}
}
