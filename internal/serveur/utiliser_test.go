package serveur

import (
	"fmt"
	"strings"
	"testing"
)

// feuilleUtiliser : un PJ (PV 15, dont 8 ; PM 2 sur 6) avec une potion inventée (deux exemplaires :
// 1d8+2 PV, FOR +2 pendant 3 rounds), un objet sans fin (DEF +1 jusqu'au repos), et une voie de
// la bibliothèque dont la capacité de rang 1 a un effet, une fois par jour.
func feuilleUtiliser(t *testing.T, b *banc) (float64, string) {
	t.Helper()
	b.local("POST", "/api/pack/import", reglesEffets)
	if c, v := b.local("POST", "/api/pack/parcours", map[string]any{"nom": "Voie du saule", "etiquette": "maison", "type": "voie",
		"rangs": []any{map[string]any{"nom": "Sève vive", "texte": "RAPPEL-CAPACITE",
			"effet":        map[string]any{"immediat": []any{map[string]any{"cible": "pm", "formule": "3"}}, "bonus": []any{map[string]any{"cible": "v.initiative", "valeur": "1 * rang"}}, "duree": map[string]any{"genre": "jour"}},
			"utilisations": map[string]any{"fois": 1, "par": "jour"}},
			map[string]any{"nom": "B"}, map[string]any{"nom": "C"}, map[string]any{"nom": "D"}, map[string]any{"nom": "E"}}}); c != 201 {
		t.Fatalf("voie : %d %v", c, v)
	}
	pj := b.fiche("pj", "Aldric", map[string]any{"statut": "actif", "niveau": 2})
	u := fmt.Sprintf("/api/entites/%v/feuille", pj)
	if c, v := b.local("PUT", u, map[string]any{"ressources": map[string]any{"pv": jauge(15, 8), "pm": jauge(6, 2)},
		"carac":    map[string]any{"for": 12, "dex": 10, "con": 10, "int": 10, "sag": 10, "cha": 10},
		"attaques": []any{map[string]any{"nom": "Épée", "type": "contact", "dm": "1d8"}},
		"voies":    []any{map[string]any{"nom": "Voie du saule", "rang": 2}},
		"inventaire": []any{
			map[string]any{"nom": "Fiole d'ambre", "quantite": 2, "notes": "RAPPEL-FIOLE", "utilisation": map[string]any{"conso": "exemplaire",
				"effet": map[string]any{"immediat": []any{map[string]any{"cible": "pv", "formule": "1d8+2"}}, "bonus": []any{map[string]any{"cible": "carac.for", "valeur": 2}}, "duree": map[string]any{"genre": "rounds", "rounds": 3}}}},
			map[string]any{"nom": "Pierre d'écorce", "quantite": 1, "utilisation": map[string]any{"conso": "illimite",
				"effet": map[string]any{"bonus": []any{map[string]any{"cible": "v.defense", "valeur": 1}}, "duree": map[string]any{"genre": "repos"}}}},
		}}); c != 200 {
		t.Fatalf("feuille : %d %v", c, v)
	}
	return pj, u
}

func ligneNommee(v map[string]any, nom string) map[string]any {
	for _, x := range v["inventaire"].([]any) {
		if o := x.(map[string]any); o["nom"] == nom {
			return o
		}
	}
	return nil
}

func pvDe(v map[string]any) float64 { return res(v, "pv", "actuel").(float64) }

// Le MJ utilise une potion : aperçu, jet exigé, PV rendus (bornés), effet posé, exemplaire
// consommé ; le dernier fait disparaître la ligne ; l'annulation défait tout.
func TestUtiliserObjet(t *testing.T) {
	b := nouveau(t)
	pj, u := feuilleUtiliser(t, b)
	url := fmt.Sprintf("/api/feuilles/%v/utiliser", pj)
	_, v := b.local("GET", u, nil)
	fiole := fmt.Sprintf("ligne:%v", ligneNommee(v, "Fiole d'ambre")["id"])
	if l, _ := v["utilisables"].([]any); len(l) != 3 {
		t.Fatalf("utilisables : %v", v["utilisables"])
	}
	c, a := b.local("POST", url, map[string]any{"source": fiole, "essai": true})
	if c != 200 || a["rappel"] != "RAPPEL-FIOLE" || fmt.Sprint(a["des"]) != "[1d8+2]" || a["reste"] != "×2" {
		t.Fatalf("aperçu : %d %v", c, a)
	}
	if _, v := b.local("GET", u, nil); pvDe(v) != 8 {
		t.Fatal("l'aperçu a écrit")
	}
	if c, _ := b.local("POST", url, map[string]any{"source": fiole}); c != 422 {
		t.Fatalf("sans jet : %d", c)
	}
	if c, _ := b.local("POST", url, map[string]any{"source": "ligne:99", "jets": []int{3}}); c != 404 {
		t.Fatalf("ligne absente : %d", c)
	}
	c, v = b.local("POST", url, map[string]any{"source": fiole, "jets": []int{5}})
	if c != 200 || pvDe(v) != 13 || ligneNommee(v, "Fiole d'ambre")["quantite"] != float64(1) || len(effetsDe(v)) != 1 || val(v, "mod.for") != float64(2) {
		t.Fatalf("première fiole : %d %v", c, v)
	}
	// la seconde : PV bornés au maximum, la ligne disparaît, l'effet se renouvelle
	c, v = b.local("POST", url, map[string]any{"source": fiole, "jets": []int{9}})
	if c != 200 || pvDe(v) != 15 || ligneNommee(v, "Fiole d'ambre") != nil || len(effetsDe(v)) != 1 {
		t.Fatalf("seconde fiole : %d %v", c, v)
	}
	usage := v["usage"].(map[string]any)
	if usage["change"].(map[string]any)["pv"] != float64(2) {
		t.Fatalf("PV vraiment rendus : %v", usage)
	}
	// annuler la seconde : la ligne revient (×1), PV 13, l'effet de la première reste
	c, v = b.local("POST", fmt.Sprintf("/api/feuilles/%v/usages/%v/annuler", pj, usage["id"]), map[string]any{})
	if c != 200 || pvDe(v) != 13 || ligneNommee(v, "Fiole d'ambre")["quantite"] != float64(1) || len(effetsDe(v)) != 1 {
		t.Fatalf("annulation : %d %v", c, v)
	}
	if c, _ := b.local("POST", fmt.Sprintf("/api/feuilles/%v/usages/%v/annuler", pj, usage["id"]), map[string]any{}); c != 404 {
		t.Fatalf("annulée deux fois : %d", c)
	}
	// annuler la première : ×2, PV 8, plus d'effet
	premier := v["usages"].([]any)[0].(map[string]any)["id"]
	c, v = b.local("POST", fmt.Sprintf("/api/feuilles/%v/usages/%v/annuler", pj, premier), map[string]any{})
	if c != 200 || pvDe(v) != 8 || ligneNommee(v, "Fiole d'ambre")["quantite"] != float64(2) || len(effetsDe(v)) != 0 {
		t.Fatalf("seconde annulation : %d %v", c, v)
	}
	// les PV retirés par une annulation ne passent jamais sous 0
	c, v = b.local("POST", url, map[string]any{"source": fiole, "jets": []int{7}})
	n := v["usage"].(map[string]any)["id"]
	_, v = b.local("GET", u, nil)
	v["ressources"].(map[string]any)["pv"].(map[string]any)["actuel"] = 2
	b.local("PUT", u, v)
	if c, v = b.local("POST", fmt.Sprintf("/api/feuilles/%v/usages/%v/annuler", pj, n), map[string]any{}); c != 200 || pvDe(v) != 0 {
		t.Fatalf("PV sous 0 : %d %v", c, res(v, "pv", "actuel"))
	}
	_, j := b.local("GET", "/api/journal", nil)
	for _, attendu := range []string{"utilisation", "Fiole d'ambre : ", "PV +5", "utilisation annulée"} {
		if !strings.Contains(j["_liste"].(string), attendu) {
			t.Fatalf("journal sans %q : %s", attendu, j["_liste"])
		}
	}
}

// Une capacité de la bibliothèque : son effet, son rang (par_rang), son utilisation comptée ;
// épuisée, elle se refuse ; l'annulation rend l'utilisation.
func TestUtiliserCapacite(t *testing.T) {
	b := nouveau(t)
	pj, _ := feuilleUtiliser(t, b)
	url := fmt.Sprintf("/api/feuilles/%v/utiliser", pj)
	source := "capacite:voie du saule#1"
	c, a := b.local("POST", url, map[string]any{"source": source, "essai": true})
	if c != 200 || a["rappel"] != "RAPPEL-CAPACITE" || a["reste"] != "1 / 1 restante" {
		t.Fatalf("aperçu : %d %v", c, a)
	}
	c, v := b.local("POST", url, map[string]any{"source": source})
	if c != 200 || res(v, "pm", "actuel") != float64(5) || val(v, "v.initiative") != float64(12) || v["utilisations"].(map[string]any)["voie du saule#1"] == nil {
		t.Fatalf("capacité : %d %v", c, v)
	}
	if c, _ := b.local("POST", url, map[string]any{"source": source}); c != 422 {
		t.Fatalf("utilisée deux fois : %d", c)
	}
	n := v["usage"].(map[string]any)["id"]
	c, v = b.local("POST", fmt.Sprintf("/api/feuilles/%v/usages/%v/annuler", pj, n), map[string]any{})
	if c != 200 || res(v, "pm", "actuel") != float64(2) || val(v, "v.initiative") != float64(10) || v["utilisations"] != nil {
		t.Fatalf("annulation : %d %v", c, v)
	}
}

// Deux effets différents sur la même valeur : le MJ choisit (cumuler, le plus fort, remplacer) ;
// l'annulation rend les effets remplacés.
func TestUtiliserCumul(t *testing.T) {
	b := nouveau(t)
	pj, u := feuilleUtiliser(t, b)
	url := fmt.Sprintf("/api/feuilles/%v/utiliser", pj)
	_, v := b.local("GET", u, nil)
	pierre := fmt.Sprintf("ligne:%v", ligneNommee(v, "Pierre d'écorce")["id"])
	poser := func(valeur int) {
		if c, v := b.local("POST", fmt.Sprintf("/api/feuilles/%v/effets", pj), map[string]any{"origine": "Égide de saule",
			"effet": map[string]any{"bonus": []any{map[string]any{"cible": "v.defense", "valeur": valeur}}, "duree": map[string]any{"genre": "main"}}}); c != 200 {
			t.Fatalf("égide : %d %v", c, v)
		}
	}
	poser(2)
	c, v := b.local("POST", url, map[string]any{"source": pierre})
	if c != 409 || !strings.Contains(fmt.Sprint(v["conflits"]), "Égide de saule") {
		t.Fatalf("conflit : %d %v", c, v)
	}
	if c, _ := b.local("POST", url, map[string]any{"source": pierre, "cumul": "tout"}); c != 422 {
		t.Fatalf("mode inconnu : %d", c)
	}
	// le plus fort : l'égide (+2) l'emporte sur la pierre (+1), qui n'est pas posée
	c, v = b.local("POST", url, map[string]any{"source": pierre, "cumul": "fort"})
	if c != 200 || len(effetsDe(v)) != 1 || val(v, "v.defense") != float64(12) {
		t.Fatalf("le plus fort : %d %v", c, v["effets_actifs"])
	}
	// remplacer : l'égide est retirée, la pierre posée ; l'annulation rend l'égide
	c, v = b.local("POST", url, map[string]any{"source": pierre, "cumul": "remplacer"})
	if c != 200 || len(effetsDe(v)) != 1 || effetsDe(v)[0]["origine"] != "Pierre d'écorce" || val(v, "v.defense") != float64(11) {
		t.Fatalf("remplacer : %d %v", c, v["effets_actifs"])
	}
	c, v = b.local("POST", fmt.Sprintf("/api/feuilles/%v/usages/%v/annuler", pj, v["usage"].(map[string]any)["id"]), map[string]any{})
	if c != 200 || len(effetsDe(v)) != 1 || effetsDe(v)[0]["origine"] != "Égide de saule" || val(v, "v.defense") != float64(12) {
		t.Fatalf("annulation du remplacement : %d %v", c, v["effets_actifs"])
	}
	// cumuler : les deux
	c, v = b.local("POST", url, map[string]any{"source": pierre, "cumul": "cumuler"})
	if c != 200 || len(effetsDe(v)) != 2 || val(v, "v.defense") != float64(13) {
		t.Fatalf("cumuler : %d %v", c, v["effets_actifs"])
	}
	// le même objet renouvelle son effet, sans conflit avec lui-même
	if c, v = b.local("POST", url, map[string]any{"source": pierre, "cumul": "cumuler"}); c != 200 || len(effetsDe(v)) != 2 {
		t.Fatalf("renouvelé : %d %v", c, v["effets_actifs"])
	}
}

// Les charges d'un objet du monde se rangent sur sa fiche : une de moins à chaque utilisation,
// refus à 0, recharge au repos prévu ; sans recharge, la dernière fait disparaître l'objet de
// l'inventaire (il n'a plus de détenteur), sauf s'il reste vide.
func TestUtiliserCharges(t *testing.T) {
	b, _ := bancReseau(t)
	pj, u := feuilleUtiliser(t, b)
	url := fmt.Sprintf("/api/feuilles/%v/utiliser", pj)
	charges := func(id float64) map[string]any {
		_, e := b.local("GET", fmt.Sprintf("/api/entites/%v", id), nil)
		return e["data"].(map[string]any)["equipement"].(map[string]any)["utilisation"].(map[string]any)["charges"].(map[string]any)
	}
	baguette := b.fiche("objet", "Baguette de saule", map[string]any{"detenteur": pj, "effets": "RAPPEL-BAGUETTE", "secrets": "SECRET-BAGUETTE",
		"equipement": map[string]any{"utilisation": map[string]any{"conso": "charges", "charges": map[string]any{"restantes": 2, "max": 3, "recharge": "repos:nuit"},
			"effet": map[string]any{"immediat": []any{map[string]any{"cible": "pm", "formule": "1"}}}}}})
	_, v := b.local("GET", u, nil)
	ligne := ligneNommee(v, "Baguette de saule")
	if ligne == nil {
		t.Fatalf("baguette absente : %v", v["inventaire"])
	}
	source := fmt.Sprintf("ligne:%v", ligne["id"])
	if c, a := b.local("POST", url, map[string]any{"source": source, "essai": true}); c != 200 || a["rappel"] != "RAPPEL-BAGUETTE" || strings.Contains(fmt.Sprint(a), "SECRET") {
		t.Fatalf("aperçu : %d %v", c, a)
	}
	for i := 0; i < 2; i++ {
		if c, v := b.local("POST", url, map[string]any{"source": source}); c != 200 {
			t.Fatalf("utilisation %d : %d %v", i, c, v)
		}
	}
	if ch := charges(baguette); ch["restantes"] != float64(0) {
		t.Fatalf("charges de la fiche : %v", ch)
	}
	if c, _ := b.local("POST", url, map[string]any{"source": source}); c != 422 {
		t.Fatalf("vide : %d", c)
	}
	// annuler la dernière : une charge revient, sur la fiche aussi
	_, v = b.local("GET", u, nil)
	l := v["usages"].([]any)
	if c, v := b.local("POST", fmt.Sprintf("/api/feuilles/%v/usages/%v/annuler", pj, l[len(l)-1].(map[string]any)["id"]), map[string]any{}); c != 200 {
		t.Fatalf("annulation : %d %v", c, v)
	}
	if ch := charges(baguette); ch["restantes"] != float64(1) {
		t.Fatalf("charge rendue à la fiche : %v", ch)
	}
	// le repos d'un joueur ne recharge pas ; la halte du MJ non plus, sa nuit oui
	b.local("POST", "/api/acces/joueurs", map[string]any{"active": true})
	b.local("PUT", "/api/joueurs/edition", map[string]any{"active": true})
	if c, corps := b.joueurLibre("PUT", u, map[string]any{"ressources": vie(10), "evenement": "repos:nuit"}, true); c != 200 || charges(baguette)["restantes"] != float64(1) {
		t.Fatalf("rechargée par le joueur : %d %s %v", c, corps, charges(baguette))
	}
	_, v = b.local("GET", u, nil)
	v["evenement"] = "repos:halte"
	b.local("PUT", u, v)
	if ch := charges(baguette); ch["restantes"] != float64(1) {
		t.Fatalf("rechargée à la halte : %v", ch)
	}
	_, v = b.local("GET", u, nil)
	v["evenement"] = "repos:nuit"
	if c, v := b.local("PUT", u, v); c != 200 || ligneNommee(v, "Baguette de saule")["utilisation"].(map[string]any)["charges"].(map[string]any)["restantes"] != float64(3) {
		t.Fatalf("ligne rechargée : %d %v", c, v["inventaire"])
	}
	if ch := charges(baguette); ch["restantes"] != float64(3) {
		t.Fatalf("fiche rechargée : %v", ch)
	}
	// sans recharge : la dernière charge fait disparaître l'objet
	cierge := b.fiche("objet", "Cierge d'aube", map[string]any{"detenteur": pj,
		"equipement": map[string]any{"utilisation": map[string]any{"conso": "charges", "charges": map[string]any{"restantes": 1, "max": 2},
			"effet": map[string]any{"immediat": []any{map[string]any{"cible": "pv", "formule": "1"}}}}}})
	_, v = b.local("GET", u, nil)
	c, v := b.local("POST", url, map[string]any{"source": fmt.Sprintf("ligne:%v", ligneNommee(v, "Cierge d'aube")["id"])})
	if c != 200 || ligneNommee(v, "Cierge d'aube") != nil {
		t.Fatalf("cierge épuisé : %d %v", c, v["inventaire"])
	}
	if _, e := b.local("GET", fmt.Sprintf("/api/entites/%v", cierge), nil); e["data"].(map[string]any)["detenteur"] != nil {
		t.Fatalf("détenteur du cierge : %v", e["data"])
	}
	// le cierge passe ensuite chez un autre PJ : l'annulation est refusée, rien n'est repris
	var usage any
	for _, x := range v["usages"].([]any) {
		if x.(map[string]any)["nom"] == "Cierge d'aube" {
			usage = x.(map[string]any)["id"]
		}
	}
	_, autre := b.local("POST", "/api/entites", map[string]any{"type": "pj", "nom": "Brune", "data": map[string]any{"statut": "actif"}})
	b.local("PATCH", fmt.Sprintf("/api/entites/%v", cierge), map[string]any{"data": map[string]any{"detenteur": autre["id"]}})
	annuler := fmt.Sprintf("/api/feuilles/%v/usages/%v/annuler", pj, usage)
	if c, r := b.local("POST", annuler, map[string]any{}); c != 422 || !strings.Contains(fmt.Sprint(r["detail"]), "chez Brune") {
		t.Fatalf("annulation d'un objet donné depuis : %d %v", c, r)
	}
	if _, e := b.local("GET", fmt.Sprintf("/api/entites/%v", cierge), nil); e["data"].(map[string]any)["detenteur"] != autre["id"] {
		t.Fatalf("le cierge a été repris : %v", e["data"])
	}
	// sans détenteur, l'annulation le rend
	b.local("PATCH", fmt.Sprintf("/api/entites/%v", cierge), map[string]any{"data": map[string]any{"detenteur": nil}})
	if c, r := b.local("POST", annuler, map[string]any{}); c != 200 || ligneNommee(r, "Cierge d'aube") == nil {
		t.Fatalf("annulation sans détenteur : %d %v", c, r["inventaire"])
	}
}

// L'arme visée est exigée ; un PJ mort ne s'utilise pas.
func TestUtiliserArme(t *testing.T) {
	b := nouveau(t)
	pj, u := feuilleUtiliser(t, b)
	_, v := b.local("GET", u, nil)
	inv := v["inventaire"].([]any)
	inv = append(inv, map[string]any{"nom": "Huile d'aube", "quantite": 1, "utilisation": map[string]any{
		"effet": map[string]any{"bonus": []any{map[string]any{"cible": "arme.degats", "valeur": 1}}, "duree": map[string]any{"genre": "combat"}}}})
	v["inventaire"] = inv
	_, v = b.local("PUT", u, v)
	source := fmt.Sprintf("ligne:%v", ligneNommee(v, "Huile d'aube")["id"])
	url := fmt.Sprintf("/api/feuilles/%v/utiliser", pj)
	if c, a := b.local("POST", url, map[string]any{"source": source, "essai": true}); c != 200 || a["arme"] != true {
		t.Fatalf("aperçu : %d %v", c, a)
	}
	if c, _ := b.local("POST", url, map[string]any{"source": source}); c != 422 {
		t.Fatalf("sans arme : %d", c)
	}
	if c, v := b.local("POST", url, map[string]any{"source": source, "arme": map[string]any{"nom": "Épée"}}); c != 200 || attaque(v, "Épée")["dm_total"] != "1d8+1" {
		t.Fatalf("avec l'arme : %d %v", c, v["attaques"])
	}
	b.local("PATCH", fmt.Sprintf("/api/entites/%v", pj), map[string]any{"data": map[string]any{"statut": "mort"}})
	if c, _ := b.local("POST", url, map[string]any{"source": "ligne:1", "jets": []int{1}}); c != 403 {
		t.Fatalf("PJ mort : %d", c)
	}
}

// Un joueur n'utilise rien par ces routes (page libre, compte) et ne réécrit pas les utilisations
// gardées ; feuilles coupées : 404.
func TestUtiliserJoueurs(t *testing.T) {
	b, _ := bancReseau(t)
	pj, u := feuilleUtiliser(t, b)
	url := fmt.Sprintf("/api/feuilles/%v/utiliser", pj)
	c, v := b.local("POST", url, map[string]any{"source": "capacite:voie du saule#1"})
	if c != 200 {
		t.Fatalf("MJ : %d %v", c, v)
	}
	b.local("POST", "/api/acces/joueurs", map[string]any{"active": true})
	b.local("PUT", "/api/joueurs/edition", map[string]any{"active": true})
	if c, _ := b.joueurLibre("POST", url, map[string]any{"source": "ligne:1", "jets": []int{8}}, true); c == 200 {
		t.Fatal("utilisation par la page des joueurs")
	}
	if c, _ := b.joueurLibre("POST", fmt.Sprintf("/api/feuilles/%v/usages/1/annuler", pj), map[string]any{}, true); c == 200 {
		t.Fatal("annulation par la page des joueurs")
	}
	for _, faux := range []any{[]any{}, []any{map[string]any{"id": 9, "source": "ligne:1", "nom": "Triche", "pv": -50}}} {
		c, corps := b.joueurLibre("PUT", u, map[string]any{"ressources": vie(15), "USAGES": faux, "usages": faux}, true)
		if c != 200 || strings.Contains(corps, "Triche") || !strings.Contains(corps, `"usages":[{`) {
			t.Fatalf("usages réécrits par le joueur : %d %s", c, corps)
		}
	}
	if c, v := b.local("PUT", "/api/fonctionnalites", map[string]any{"feuilles": false}); c != 200 {
		t.Fatalf("coupure : %d %v", c, v)
	}
	if c, _ := b.local("POST", url, map[string]any{"source": "ligne:1"}); c != 404 {
		t.Fatalf("feuilles coupées : %d", c)
	}
	if c, _ := b.local("POST", fmt.Sprintf("/api/feuilles/%v/usages/1/annuler", pj), map[string]any{}); c != 404 {
		t.Fatalf("feuilles coupées (annuler) : %d", c)
	}
}

// Annuler dans le désordre : une ligne disparue revient avec une seule charge, et un effet
// renouvelé ne revient pas quand l'utilisation qui l'avait posé est déjà annulée.
func TestUtiliserAnnulerDesordre(t *testing.T) {
	b := nouveau(t)
	pj, u := feuilleUtiliser(t, b)
	url := fmt.Sprintf("/api/feuilles/%v/utiliser", pj)
	annuler := func(n any) map[string]any {
		t.Helper()
		c, v := b.local("POST", fmt.Sprintf("/api/feuilles/%v/usages/%v/annuler", pj, n), map[string]any{})
		if c != 200 {
			t.Fatalf("annulation %v : %d %v", n, c, v)
		}
		return v
	}
	// la fiole, deux fois, puis les annulations dans l'ordre : plus aucun effet
	_, v := b.local("GET", u, nil)
	fiole := fmt.Sprintf("ligne:%v", ligneNommee(v, "Fiole d'ambre")["id"])
	_, v1 := b.local("POST", url, map[string]any{"source": fiole, "jets": []int{1}})
	_, v2 := b.local("POST", url, map[string]any{"source": fiole, "jets": []int{1}})
	annuler(v1["usage"].(map[string]any)["id"])
	v = annuler(v2["usage"].(map[string]any)["id"])
	if len(effetsDe(v)) != 0 || ligneNommee(v, "Fiole d'ambre")["quantite"] != float64(2) || pvDe(v) != 8 {
		t.Fatalf("fiole : %v %v %v", v["effets_actifs"], v["inventaire"], res(v, "pv", "actuel"))
	}
	// une ligne à charges sans recharge : vidée, elle disparaît ; annulée dans l'ordre, 1 puis 2
	v["inventaire"] = append(v["inventaire"].([]any), map[string]any{"nom": "Cierge de cendre", "quantite": 1, "utilisation": map[string]any{"conso": "charges",
		"charges": map[string]any{"restantes": 2, "max": 2}, "effet": map[string]any{"immediat": []any{map[string]any{"cible": "pv", "formule": "1"}}}}})
	_, v = b.local("PUT", u, v)
	cierge := fmt.Sprintf("ligne:%v", ligneNommee(v, "Cierge de cendre")["id"])
	_, v1 = b.local("POST", url, map[string]any{"source": cierge})
	_, v2 = b.local("POST", url, map[string]any{"source": cierge})
	if ligneNommee(v2, "Cierge de cendre") != nil {
		t.Fatal("cierge vide resté")
	}
	restantes := func(v map[string]any) any {
		return ligneNommee(v, "Cierge de cendre")["utilisation"].(map[string]any)["charges"].(map[string]any)["restantes"]
	}
	if v = annuler(v1["usage"].(map[string]any)["id"]); restantes(v) != float64(1) {
		t.Fatalf("première annulée : %v", restantes(v))
	}
	if v = annuler(v2["usage"].(map[string]any)["id"]); restantes(v) != float64(2) {
		t.Fatalf("seconde annulée : %v", restantes(v))
	}
}

// Un objet du monde effacé après son utilisation : l'annulation rend la charge à la ligne restée
// en objet courant (ou la remet sans lien), et la feuille s'enregistre encore.
func TestUtiliserAnnulerObjetEfface(t *testing.T) {
	b := nouveau(t)
	pj, u := feuilleUtiliser(t, b)
	url := fmt.Sprintf("/api/feuilles/%v/utiliser", pj)
	objet := func(nom string, restantes int) (float64, string) {
		id := b.fiche("objet", nom, map[string]any{"detenteur": pj, "equipement": map[string]any{"utilisation": map[string]any{"conso": "charges",
			"charges": map[string]any{"restantes": restantes, "max": 3}, "effet": map[string]any{"immediat": []any{map[string]any{"cible": "pm", "formule": "1"}}}}}})
		_, v := b.local("GET", u, nil)
		return id, fmt.Sprintf("ligne:%v", ligneNommee(v, nom)["id"])
	}
	compter := func(v map[string]any, nom string) (n int, ligne map[string]any) {
		for _, x := range v["inventaire"].([]any) {
			if o := x.(map[string]any); o["nom"] == nom {
				n, ligne = n+1, o
			}
		}
		return
	}
	for _, cas := range []struct {
		nom       string
		restantes int
		attendu   float64
	}{{"Baguette de saule", 2, 2}, {"Cierge d'aube", 1, 1}} {
		id, source := objet(cas.nom, cas.restantes)
		_, v := b.local("POST", url, map[string]any{"source": source})
		n := v["usage"].(map[string]any)["id"]
		if c, _ := b.local("DELETE", fmt.Sprintf("/api/entites/%v?definitif=1", id), nil); c != 200 {
			t.Fatalf("%s effacé : %d", cas.nom, c)
		}
		c, v := b.local("POST", fmt.Sprintf("/api/feuilles/%v/usages/%v/annuler", pj, n), map[string]any{})
		k, o := compter(v, cas.nom)
		if c != 200 || k != 1 || o["fiche"] != nil || o["utilisation"].(map[string]any)["charges"].(map[string]any)["restantes"] != cas.attendu {
			t.Fatalf("%s : %d, %d lignes, %v", cas.nom, c, k, o)
		}
		if c, v := b.local("PUT", u, v); c != 200 {
			t.Fatalf("%s : feuille refusée après l'annulation : %d %v", cas.nom, c, v)
		}
	}
}

// Le Nouveau jour du MJ recharge les objets « jour », liés (sur leur fiche) ou non ; un PJ non
// désigné garde ses charges.
func TestUtiliserNouveauJourRecharge(t *testing.T) {
	b := nouveau(t)
	pj, u := feuilleUtiliser(t, b)
	autre := b.fiche("pj", "Brune", map[string]any{"statut": "actif", "niveau": 1})
	ua := fmt.Sprintf("/api/entites/%v/feuille", autre)
	jour := func(restantes int) map[string]any {
		return map[string]any{"conso": "charges", "charges": map[string]any{"restantes": restantes, "max": 3, "recharge": "jour"},
			"effet": map[string]any{"immediat": []any{map[string]any{"cible": "pv", "formule": "1"}}}}
	}
	if c, v := b.local("PUT", ua, map[string]any{"ressources": vie(10), "inventaire": []any{map[string]any{"nom": "Lanterne", "quantite": 1, "utilisation": jour(0)}}}); c != 200 {
		t.Fatalf("autre feuille : %d %v", c, v)
	}
	_, v := b.local("GET", u, nil)
	v["inventaire"] = append(v["inventaire"].([]any), map[string]any{"nom": "Lanterne", "quantite": 1, "utilisation": jour(1)})
	b.local("PUT", u, v)
	baguette := b.fiche("objet", "Baguette de saule", map[string]any{"detenteur": pj, "equipement": map[string]any{"utilisation": jour(0)}})
	if c, v := b.local("POST", "/api/feuilles/nouveau-jour", map[string]any{"pj": []any{pj}}); c != 200 || v["feuilles"] != float64(1) {
		t.Fatalf("nouveau jour : %d %v", c, v)
	}
	charges := func(o map[string]any) any {
		return o["utilisation"].(map[string]any)["charges"].(map[string]any)["restantes"]
	}
	_, v = b.local("GET", u, nil)
	if charges(ligneNommee(v, "Lanterne")) != float64(3) || charges(ligneNommee(v, "Baguette de saule")) != float64(3) {
		t.Fatalf("lignes rechargées : %v", v["inventaire"])
	}
	_, e := b.local("GET", fmt.Sprintf("/api/entites/%v", baguette), nil)
	if charges(e["data"].(map[string]any)["equipement"].(map[string]any)) != float64(3) {
		t.Fatalf("fiche rechargée : %v", e["data"])
	}
	if _, v = b.local("GET", ua, nil); charges(ligneNommee(v, "Lanterne")) != float64(0) {
		t.Fatalf("PJ non désigné rechargé : %v", v["inventaire"])
	}
	_, j := b.local("GET", "/api/journal", nil)
	if !strings.Contains(j["_liste"].(string), "objets rechargés : Lanterne") {
		t.Fatalf("journal : %s", j["_liste"])
	}
}
