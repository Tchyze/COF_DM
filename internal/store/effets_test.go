package store

import (
	"encoding/json"
	"strings"
	"testing"
)

// Ce que le modèle 14 range dans l'univers voyage d'une copie à l'autre : l'utilisation d'un objet
// (charges structurées), l'effet d'une capacité de la bibliothèque, les effets actifs d'une feuille.
func TestSynchronisationEffets(t *testing.T) {
	var pj Entite
	p := nouvellePaire(t, func(s *Store) {
		pj = creer(t, s, "pj", "Arwen", map[string]any{"statut": "actif"})
		if _, err := s.ImporterPack(lirePack(t, essaiPack), false, "test"); err != nil {
			t.Fatal(err)
		}
	})
	objet := creer(t, p.copie, "objet", "Baguette de saule", map[string]any{"equipement": map[string]any{"utilisation": map[string]any{
		"conso": "charges", "charges": map[string]any{"restantes": 2.0, "max": 5.0, "recharge": "jour"},
		"effet": map[string]any{"bonus": []any{map[string]any{"cible": "v.defense", "valeur": 1.0}}, "duree": map[string]any{"genre": "rounds", "rounds": 3.0}}}}})
	voie := `{"type":"voie","nom":"Voie du saule","rangs":[{"nom":"Écorce","effet":{"bonus":[{"cible":"degats","valeur":"1"}],"duree":{"genre":"combat"}}}]}`
	id, _, err := p.copie.CreerElement([]byte(voie), "copie")
	if err != nil {
		t.Fatal(err)
	}
	feuille := `{"ressources":{"pv":{"max":10}},"effets_actifs":[{"id":1,"origine":"Écorce","source":"capacite:voie-du-saule#1","bonus":[{"cible":"champ.rd","valeur":1}],"duree":{"genre":"combat"}}],"usages":[{"id":4,"source":"ligne:2","nom":"Fiole d'ambre","conso":"exemplaire","ligne":{"id":2,"nom":"Fiole d'ambre","quantite":1},"change":{"pv":5}}],"propositions":[{"id":2,"source":"ligne:2","nom":"Fiole d'ambre","jets":[6],"par":"joueur de Brune"}]}`
	if _, err := p.copie.EcrireFeuille(pj.ID, []byte(feuille), 0, "copie"); err != nil {
		t.Fatal(err)
	}
	p.synchroniser()
	e := lireFiche(t, p.serveur, objet.ID)
	if b, _ := json.Marshal(e.Data["equipement"]); !strings.Contains(string(b), `"restantes":2`) || !strings.Contains(string(b), `"rounds":3`) {
		t.Fatalf("utilisation de l'objet : %s", b)
	}
	raw, _, err := p.serveur.LireFeuille(pj.ID)
	if err != nil || !strings.Contains(string(raw), `"origine":"Écorce"`) || !strings.Contains(string(raw), `"genre":"combat"`) || !strings.Contains(string(raw), `"nom":"Fiole d'ambre"`) || !strings.Contains(string(raw), `"change":{"pv":5}`) || !strings.Contains(string(raw), `"par":"joueur de Brune"`) {
		t.Fatalf("effets actifs et utilisations de la feuille : %v %s", err, raw)
	}
	doc, err := p.serveur.LireDoc(CollParcours, id)
	if err != nil || !strings.Contains(string(doc.Data), `"effet"`) {
		t.Fatalf("effet de la capacité : %v %s", err, doc.Data)
	}
}
