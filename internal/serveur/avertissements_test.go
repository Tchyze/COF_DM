package serveur

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// Avertir sans bloquer (retour d'essai du MJ, 1.7.0) : l'aperçu d'une utilisation (MJ et joueur)
// et la liste des propositions disent « PV déjà au maximum » quand l'effet immédiat ne peut rien
// rendre, et « Effet déjà actif » quand l'effet temporaire ne fera que renouveler sa durée ;
// l'utilisation reste permise. Un effet caché n'est jamais cité au joueur ; un effet sur l'arme
// choisie ne compte que pour cette arme.
func TestUtiliserAvertissements(t *testing.T) {
	b, _ := bancReseau(t)
	pj, u := feuilleUtiliser(t, b)
	url := fmt.Sprintf("/api/feuilles/%v/utiliser", pj)
	_, v := b.local("GET", u, nil)
	fiole := fmt.Sprintf("ligne:%v", ligneNommee(v, "Fiole d'ambre")["id"])
	pierre := fmt.Sprintf("ligne:%v", ligneNommee(v, "Pierre d'écorce")["id"])
	avert := func(corps map[string]any) []string {
		t.Helper()
		c, a := b.local("POST", url, corps)
		if c != 200 {
			t.Fatalf("aperçu : %d %v", c, a)
		}
		var out []string
		for _, x := range orVideListe(a["avertissements"]) {
			out = append(out, x.(string))
		}
		return out
	}
	const maxPV, renouvelle = "PV déjà au maximum", "Effet déjà actif : ne fait que renouveler sa durée"

	// PV 8 / 15, rien d'actif : rien à dire
	if a := avert(map[string]any{"source": fiole, "essai": true}); len(a) != 0 {
		t.Fatalf("fiole, rien d'actif : %v", a)
	}
	if a := avert(map[string]any{"source": pierre, "essai": true}); len(a) != 0 {
		t.Fatalf("pierre, rien d'actif : %v", a)
	}
	// la pierre posée : la reprendre ne fait que renouveler sa durée (permis)
	if c, v := b.local("POST", url, map[string]any{"source": pierre}); c != 200 {
		t.Fatalf("pierre : %d %v", c, v)
	}
	if a := avert(map[string]any{"source": pierre, "essai": true}); !slices.Equal(a, []string{renouvelle}) {
		t.Fatalf("pierre déjà active : %v", a)
	}
	if c, v := b.local("POST", url, map[string]any{"source": pierre}); c != 200 {
		t.Fatalf("pierre renouvelée : %d %v", c, v)
	}
	// la fiole bue (PV au maximum, FOR +2 posé) : la suivante ne rend rien et ne fait que renouveler
	if c, v := b.local("POST", url, map[string]any{"source": fiole, "jets": []int{12}}); c != 200 || pvDe(v) != 15 {
		t.Fatalf("fiole : %d %v", c, v)
	}
	if a := avert(map[string]any{"source": fiole, "essai": true}); !slices.Equal(a, []string{maxPV, renouvelle}) {
		t.Fatalf("fiole, PV au maximum et effet actif : %v", a)
	}
	// la capacité (PM 2 / 6 rendus, INIT jusqu'au Nouveau jour) : utile, mais déjà active
	if c, v := b.local("POST", fmt.Sprintf("/api/feuilles/%v/effets", pj), map[string]any{"origine": "Sève vive",
		"effet": map[string]any{"bonus": []any{map[string]any{"cible": "v.initiative", "valeur": 1}}, "duree": map[string]any{"genre": "jour"}}}); c != 200 {
		t.Fatalf("effet à la main : %d %v", c, v)
	}
	if a := avert(map[string]any{"source": "capacite:voie du saule#1", "essai": true}); len(a) != 0 {
		t.Fatalf("un effet posé à la main n'est pas « le même » que la capacité : %v", a)
	}

	// le joueur : mêmes avertissements dans son aperçu, et sa proposition les porte chez le MJ
	b.local("POST", "/api/acces/joueurs", map[string]any{"active": true})
	urlJ := fmt.Sprintf("/api/joueur/pj/%v/utiliser", pj)
	c, corps := b.joueurLibre("POST", urlJ, map[string]any{"source": fiole, "essai": true}, true)
	var aj struct{ Avertissements []string }
	if c != 200 || json.Unmarshal([]byte(corps), &aj) != nil || !slices.Equal(aj.Avertissements, []string{maxPV, renouvelle}) {
		t.Fatalf("aperçu du joueur : %d %s", c, corps)
	}
	if c, corps := b.joueurLibre("POST", urlJ, map[string]any{"source": fiole, "jets": []int{5}}, true); c != 200 && c != 201 {
		t.Fatalf("proposition : %d %s", c, corps)
	}
	_, l := b.local("GET", "/api/feuilles/propositions", nil)
	p := l["propositions"].([]any)[0].(map[string]any)
	if fmt.Sprint(p["avertissements"]) != fmt.Sprint([]string{maxPV, renouvelle}) {
		t.Fatalf("proposition chez le MJ : %v", p["avertissements"])
	}

	// la pierre, visible : le joueur est averti comme le MJ
	c, corps = b.joueurLibre("POST", urlJ, map[string]any{"source": pierre, "essai": true}, true)
	aj.Avertissements = nil
	if c != 200 || json.Unmarshal([]byte(corps), &aj) != nil || !slices.Equal(aj.Avertissements, []string{renouvelle}) {
		t.Fatalf("pierre visible, le joueur : %d %s", c, corps)
	}
	// un effet caché de même source (la pierre, cachée par le MJ) : le MJ est averti, le joueur
	// n'en apprend rien par son aperçu
	raw, _, err := b.s.store.LireFeuille(int64(pj))
	if err != nil {
		t.Fatal(err)
	}
	var brut map[string]any
	if err := json.Unmarshal(raw, &brut); err != nil {
		t.Fatal(err)
	}
	cachee := false
	for _, x := range brut["effets_actifs"].([]any) {
		if e := x.(map[string]any); e["source"] == pierre {
			e["cache"], cachee = true, true
		}
	}
	raw, _ = json.Marshal(brut)
	if _, err := b.s.store.EcrireFeuille(int64(pj), raw, 0, "essai"); err != nil || !cachee {
		t.Fatalf("pierre cachée : %v %v", err, cachee)
	}
	if a := avert(map[string]any{"source": pierre, "essai": true}); !slices.Equal(a, []string{renouvelle}) {
		t.Fatalf("pierre cachée, le MJ : %v", a)
	}
	c, corps = b.joueurLibre("POST", urlJ, map[string]any{"source": pierre, "essai": true}, true)
	aj.Avertissements = nil
	if c != 200 || json.Unmarshal([]byte(corps), &aj) != nil || len(aj.Avertissements) != 0 || strings.Contains(corps, "déjà actif") {
		t.Fatalf("pierre cachée, le joueur : %d %s", c, corps)
	}

	// un effet sur l'arme choisie : « déjà actif » pour cette arme seulement
	_, v = b.local("GET", u, nil)
	v["attaques"] = append(v["attaques"].([]any), map[string]any{"nom": "Dague", "type": "contact", "dm": "1d4"})
	v["inventaire"] = append(v["inventaire"].([]any), map[string]any{"nom": "Huile de lame", "quantite": 1, "utilisation": map[string]any{
		"conso": "charges", "charges": map[string]any{"restantes": 2, "max": 3},
		"effet": map[string]any{"bonus": []any{map[string]any{"cible": "arme.degats", "valeur": 1}}, "duree": map[string]any{"genre": "combat"}}}})
	if c, v = b.local("PUT", u, v); c != 200 {
		t.Fatalf("huile : %d %v", c, v)
	}
	huile := ligneNommee(v, "Huile de lame")
	sh := fmt.Sprintf("ligne:%v", huile["id"])
	trouvee := false
	for _, x := range v["utilisables"].([]any) {
		if o := x.(map[string]any); o["source"] == sh {
			trouvee = true
			if o["reste"] != "2 / 3 charges restantes" {
				t.Fatalf("charges : %v", o["reste"])
			}
		}
	}
	if !trouvee {
		t.Fatalf("huile absente des utilisables : %v", v["utilisables"])
	}
	epee, dague := map[string]any{"objet": 0, "nom": "Épée"}, map[string]any{"objet": 0, "nom": "Dague"}
	if c, v := b.local("POST", url, map[string]any{"source": sh, "arme": epee}); c != 200 {
		t.Fatalf("huile sur l'épée : %d %v", c, v)
	}
	if a := avert(map[string]any{"source": sh, "essai": true, "arme": epee}); !slices.Equal(a, []string{renouvelle}) {
		t.Fatalf("huile, épée : %v", a)
	}
	if a := avert(map[string]any{"source": sh, "essai": true, "arme": dague}); len(a) != 0 {
		t.Fatalf("huile, dague : %v", a)
	}
	if a := avert(map[string]any{"source": sh, "essai": true}); len(a) != 0 {
		t.Fatalf("huile, sans arme : %v", a)
	}

}

func orVideListe(v any) []any {
	l, _ := v.([]any)
	return l
}

// Ce qui reste, accordé : singulier pour 0 ou 1, pluriel au-delà (retour d'essai du MJ).
func TestTexteRestantes(t *testing.T) {
	for _, c := range []struct {
		reste, max int
		unite      string
		attendu    string
	}{
		{0, 2, "", "0 / 2 restante"}, {1, 1, "", "1 / 1 restante"}, {2, 2, "", "2 / 2 restantes"},
		{0, 4, "charge", "0 / 4 charge restante"}, {1, 4, "charge", "1 / 4 charge restante"}, {3, 4, "charge", "3 / 4 charges restantes"},
	} {
		if s := texteRestantes(c.reste, c.max, c.unite); s != c.attendu {
			t.Errorf("%d / %d %s : %q, attendu %q", c.reste, c.max, c.unite, s, c.attendu)
		}
	}
}
