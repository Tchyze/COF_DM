package serveur

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
)

// Une perte de ressource demandée depuis un bureau relié pendant que le combat tourne sur le serveur :
// par l'écran de combat (relayée), puis depuis la feuille (écrite ici, envoyée par la synchronisation).
// Dans les deux cas, le combat et les deux feuilles disent la même chose, et une action suivante du
// combat ne rend pas ce qui a été perdu.
func TestPerteDepuisUnBureauRelie(t *testing.T) {
	d := nouveauBancDirect(t)
	raw, err := os.ReadFile("../../exemples/veilleurs.json")
	if err != nil {
		t.Fatal(err)
	}
	bureau := func(attendu int, m, u string, corps any) map[string]any {
		t.Helper()
		c, v := d.b.local(m, u, corps)
		if c != attendu {
			t.Fatalf("bureau %s %s : %d %v", m, u, c, v)
		}
		return v
	}
	bureau(200, "POST", "/api/pack/import", json.RawMessage(raw))
	pj := int64(bureau(201, "POST", "/api/entites", map[string]any{"type": "pj", "nom": "Maud"})["id"].(float64))
	feuille := fmt.Sprintf("/api/entites/%d/feuille", pj)
	bureau(200, "PUT", feuille, map[string]any{"carac": map[string]any{"vigueur": 48, "doigte": 60, "tete": 50, "coeur": 45},
		"ressources": map[string]any{"calme": jauge(45, 45)}})
	id := idLance(bureau(201, "POST", "/api/combats", map[string]any{"nom": "Au phare", "pj": []int64{pj}}))
	if d.combatLocalExiste(id) {
		t.Fatal("le combat doit tourner sur le serveur")
	}
	url := fmt.Sprintf("/api/combats/%d", id)
	maud := cbts(bureau(200, "GET", url, nil))["Maud"]["id"].(string)
	calmes := func(quand string, attendu float64) {
		t.Helper()
		if _, err := d.b.a.echanger(); err != nil {
			t.Fatal(err)
		}
		_, sv := d.mj.faire("GET", url, nil)
		combat := cbts(sv)["Maud"]["ressources"].(map[string]any)["calme"].(map[string]any)["actuel"]
		_, fs := d.mj.faire("GET", feuille, nil)
		if s, b := res(fs, "calme", "actuel"), res(bureau(200, "GET", feuille, nil), "calme", "actuel"); combat != attendu || s != attendu || b != attendu {
			t.Fatalf("%s : combat %v, feuille du serveur %v, feuille du bureau %v ; attendu %v partout", quand, combat, s, b, attendu)
		}
	}
	calmes("au départ", 45)

	bureau(200, "POST", url+"/actions", map[string]any{"type": "perte", "cle": "effroi", "cibles": []string{maud},
		"montants": map[string]any{"echec": "6"}, "saisies": map[string]any{maud: []int{80}}})
	calmes("perte en combat, relayée", 39)

	perte := fmt.Sprintf("/api/feuilles/%d/pertes", pj)
	bureau(200, "POST", perte, map[string]any{"cle": "effroi", "montants": map[string]any{"echec": "4"}, "des": []int{80}})
	calmes("perte depuis la feuille", 35)
	bureau(200, "POST", url+"/actions", map[string]any{"type": "suivant"})
	calmes("après l'action suivante", 35)

	bureau(200, "POST", url+"/actions", map[string]any{"type": "perte", "cle": "effroi", "cibles": []string{maud},
		"montants": map[string]any{"echec": "5"}, "saisies": map[string]any{maud: []int{80}}})
	calmes("seconde perte en combat", 30)
	bureau(200, "POST", url+"/actions", map[string]any{"type": "annuler"})
	calmes("annulée : la perte de la feuille reste", 35)
	bureau(200, "POST", url+"/actions", map[string]any{"type": "terminer"})
	calmes("combat terminé", 35)
	if _, v := d.b.local("GET", "/api/conflits", nil); len(v["conflits"].([]any)) != 0 {
		t.Fatalf("conflits : %v", v)
	}
}
