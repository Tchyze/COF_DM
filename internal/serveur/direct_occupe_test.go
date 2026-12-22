package serveur

import (
	"encoding/json"
	"testing"
	"time"
)

// Un serveur occupé : le suivi d'une bibliothèque n'attend pas sa place, et un combat ne se lance
// jamais en local quand le serveur est joignable.
func TestDirectServeurOccupe(t *testing.T) {
	d := nouveauBancDirect(t)
	l := NouvellesLimites(1, 0, 0, 0)
	d.a.srv.opt.Limites = l
	_, v := d.b.local("POST", "/api/entites", map[string]any{"type": "pj", "nom": "Aldric"})
	pj := int64(v["id"].(float64))
	d.pjPret(pj)
	if _, err := d.b.a.echanger(); err != nil {
		t.Fatal(err)
	}
	libere, ok := l.prendre()
	if !ok {
		t.Fatal("la place doit être libre")
	}
	// sans changement de bibliothèque, l'échange passe et le combat part sur le serveur
	c, v := d.b.local("POST", "/api/combats", map[string]any{"nom": "Au gué", "pj": []int64{pj}})
	if c >= 300 || d.combatLocalExiste(idLance(v)) {
		t.Fatalf("serveur occupé : %d %v", c, v)
	}
	// avec un changement de bibliothèque à envoyer, l'échange attend une place : « occupé »
	poser := func() {
		if c, v := d.b.local("POST", "/api/pack/import", json.RawMessage(packEssai(`{"parcours":{`+typesEssai+`,"elements":[{"type":"voie","nom":"Voie du bac"}]}}`))); c != 200 {
			t.Fatalf("import : %d %v", c, v)
		}
	}
	poser()
	debut := time.Now()
	c, v = d.b.local("POST", "/api/combats", map[string]any{"nom": "Au pont", "pj": []int64{pj}})
	if c != 429 || time.Since(debut) > 10*time.Second {
		t.Fatalf("occupé : %d %v", c, v)
	}
	// la place rendue pendant l'attente : le combat part
	go func() { time.Sleep(300 * time.Millisecond); libere() }()
	c, v = d.b.local("POST", "/api/combats", map[string]any{"nom": "Au pont", "pj": []int64{pj}})
	if c >= 300 || d.combatLocalExiste(idLance(v)) {
		t.Fatalf("place rendue : %d %v", c, v)
	}
}
