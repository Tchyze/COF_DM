package serveur

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/comptes"
)

// Le déroulé d'une séance (le texte lu comme un livre par le MJ) lui est réservé : il n'apparaît ni
// sur la page des joueurs, ni pour un compte joueur, ni dans l'export Obsidian « joueurs ».
func TestDerouleReserveAuMJ(t *testing.T) {
	const secret = "SECRET-DEROULE"
	deroule := "## Le col\n\n> " + secret + " : le vent tombe.\n\n[[Baron Hugues]] : « " + secret + " »"

	// à la maison : la page des joueurs, ouverte par le MJ, la séance partagée
	b, _ := bancReseau(t)
	s := b.scene()
	if c, v := b.local("PATCH", fmt.Sprintf("/api/entites/%v", s.seance), map[string]any{"data": map[string]any{
		"deroule": deroule, "date_reelle": "2099-03-06", "heure": "20:00"}}); c != 200 {
		t.Fatalf("déroulé : %d %v", c, v)
	}
	if c, v := b.local("POST", fmt.Sprintf("/api/entites/%v/partage", s.seance), map[string]any{"partage": true}); c != 200 {
		t.Fatalf("partage : %d %v", c, v)
	}
	// le MJ le lit dans la fiche
	if _, v := b.local("GET", fmt.Sprintf("/api/entites/%v", s.seance), nil); !strings.Contains(toJSON(v), secret) {
		t.Fatalf("le MJ ne lit pas le déroulé : %v", v)
	}
	b.local("POST", "/api/acces/mdp", map[string]any{"nouveau": "dragon-vert"})
	if c, v := b.local("POST", "/api/acces/joueurs", map[string]any{"active": true}); c != 200 {
		t.Fatalf("ouverture de la page : %d %v", c, v)
	}
	pj := ftoa(s.aldric)
	_, agenda := b.joueurLibre("GET", "/api/joueur/agenda?pj="+pj, nil, false)
	if !strings.Contains(agenda, "Séance 4") {
		t.Fatalf("la séance manque à l'agenda des joueurs : %s", agenda)
	}
	for _, u := range []string{"/api/joueur/etat", "/api/joueur/pj", "/api/joueur/hauts-faits", "/api/joueur/fins",
		"/api/joueur/agenda?pj=" + pj, "/api/joueur/agenda/prochaine?pj=" + pj, "/api/joueur/agenda/ics?pj=" + pj, "/api/joueur/documents?pj=" + pj} {
		if c, corps := b.joueurLibre("GET", u, nil, false); strings.Contains(corps, secret) || c >= 500 {
			t.Fatalf("GET %s, page des joueurs : %d %s", u, c, corps)
		}
	}
	if c, corps := b.joueurLibre("GET", fmt.Sprintf("/api/entites/%v", s.seance), nil, false); c != 401 || strings.Contains(corps, secret) {
		t.Fatalf("fiche de la séance sur la page des joueurs : %d %s", c, corps)
	}
	// l'export Obsidian : tout chez le MJ, rien chez les joueurs
	if mj := zipObsidian(t, b, "/api/export/obsidian"); !strings.Contains(toJSON(mj), secret) {
		t.Fatal("le déroulé manque à l'export du MJ")
	}
	joueurs := zipObsidian(t, b, "/api/export/obsidian?secrets=0")
	if !strings.Contains(toJSON(joueurs), "Séance 4") || strings.Contains(toJSON(joueurs), secret) {
		t.Fatalf("export des joueurs : %v", cles(joueurs))
	}
	if vues, err := b.s.mondeJoueur(); err != nil || strings.Contains(toJSON(vues), secret) {
		t.Fatalf("séance vue des joueurs : %v %v", err, vues)
	}

	// sur un serveur : un compte joueur ne lit pas la fiche de la séance
	bs, reg := bancServeur(t)
	meneur := bs.connecter("meneur")
	_, v, _ := bs.proxy("POST", "/api/entites", map[string]any{"type": "seance", "nom": "Séance 1", "data": map[string]any{"deroule": deroule}}, meneur)
	id := v["id"]
	bs.proxy("POST", fmt.Sprintf("/api/entites/%v/partage", id), map[string]any{"partage": true}, meneur)
	reg.Creer("joueuse", "mot-de-passe-esueuoj", false)
	reg.Modifier("joueuse", func(c *comptes.Compte) error {
		c.Admis = append(c.Admis, bs.s.store.ID())
		c.Roles[bs.s.store.ID()] = comptes.Joueur
		return nil
	})
	joueuse := bs.connecter("joueuse")
	if c, v, _ := bs.proxy("GET", fmt.Sprintf("/api/entites/%v", id), nil, joueuse); c != 403 || strings.Contains(toJSON(v), secret) {
		t.Fatalf("fiche de séance lue par la joueuse : %d %v", c, v)
	}
	if c, v, _ := bs.proxy("GET", "/api/joueur/agenda", nil, joueuse); strings.Contains(toJSON(v), secret) || c >= 500 {
		t.Fatalf("agenda de la joueuse : %d %v", c, v)
	}
	if vues, err := bs.s.mondeJoueur(); err != nil || strings.Contains(toJSON(vues), secret) {
		t.Fatalf("séance vue des joueurs (serveur) : %v %v", err, vues)
	}
}
