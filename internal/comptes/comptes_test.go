package comptes

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRegistre(t *testing.T) {
	chemin := filepath.Join(t.TempDir(), "comptes.json")
	r, err := Ouvrir(chemin)
	if err != nil || !r.Vide() {
		t.Fatalf("registre neuf : %v", err)
	}
	// un compte ordinaire peut exister et changer avant tout administrateur
	if _, err := r.Creer("Aline", "un-bon-mot-de-passe", false); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Modifier("aline", func(c *Compte) error { c.Roles["u1"] = Auditeur; return nil }); err != nil {
		t.Fatalf("rôle sans administrateur : %v", err)
	}
	for nom, attendu := range map[string]error{"ab": ErrNom, "avec espace": ErrNom, "a.b.c": ErrNom, "aline": ErrExiste} {
		if _, err := r.Creer(nom, "un-bon-mot-de-passe", false); !errors.Is(err, attendu) {
			t.Fatalf("création de %q : %v", nom, err)
		}
	}
	if _, err := r.Creer("court", "trop-court", false); !errors.Is(err, ErrMdp) && len("trop-court") < MdpMin {
		t.Fatalf("mot de passe court : %v", err)
	}
	r.Creer("chef", "mot-de-passe-du-fehc", true)
	if _, err := r.Modifier("aline", func(c *Compte) error { c.Roles["u1"] = "roi"; return nil }); !errors.Is(err, ErrRole) {
		t.Fatalf("rôle inconnu : %v", err)
	}
	// le dernier administrateur actif reste
	if _, err := r.Modifier("chef", func(c *Compte) error { c.Inactif = true; return nil }); !errors.Is(err, ErrDernierAdmin) {
		t.Fatalf("dernier administrateur désactivé : %v", err)
	}
	if err := r.Supprimer("chef"); !errors.Is(err, ErrDernierAdmin) {
		t.Fatalf("dernier administrateur supprimé : %v", err)
	}
	// mot de passe : vérifié, jamais écrit en clair, lisible du seul propriétaire
	if _, ok := r.Verifier("ALINE", "un-bon-mot-de-passe"); !ok {
		t.Fatal("bon mot de passe refusé")
	}
	if _, ok := r.Verifier("aline", "un-mauvais-mot-de-passe"); ok {
		t.Fatal("mauvais mot de passe accepté")
	}
	if _, ok := r.Verifier("personne", ""); ok {
		t.Fatal("compte inconnu accepté")
	}
	clair, j, err := r.NouveauJeton("aline", "script")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(chemin)
	if strings.Contains(string(b), "un-bon-mot-de-passe") || strings.Contains(string(b), clair) {
		t.Fatal("secret en clair dans le fichier")
	}
	if fi, _ := os.Stat(chemin); fi.Mode().Perm() != 0o600 {
		t.Fatalf("droits du fichier : %v", fi.Mode().Perm())
	}
	// relu, le registre retrouve comptes, rôles et jetons
	r2, err := Ouvrir(chemin)
	if err != nil {
		t.Fatal(err)
	}
	c, ok := r2.ParJeton(clair)
	if !ok || c.Nom != "aline" || c.Role("u1") != Auditeur || c.Role("u2") != "" {
		t.Fatalf("compte du jeton : %+v", c)
	}
	if chef, _ := r2.Lire("chef"); chef.Role("u2") != "" {
		t.Fatal("l'administrateur a un rôle dans un univers")
	}
	v := c.Version
	if err := r2.DefinirMdp("aline", "un-autre-mot-de-passe"); err != nil {
		t.Fatal(err)
	}
	if c, _ := r2.Lire("aline"); c.Version == v {
		t.Fatal("la version n'a pas changé avec le mot de passe")
	}
	r2.Modifier("aline", func(c *Compte) error { c.Inactif = true; return nil })
	if _, ok := r2.ParJeton(clair); ok {
		t.Fatal("jeton d'un compte inactif accepté")
	}
	if _, ok := r2.Verifier("aline", "un-autre-mot-de-passe"); ok {
		t.Fatal("compte inactif accepté")
	}
	if err := r2.RetirerJeton("aline", j.ID); err != nil {
		t.Fatal(err)
	}
}

// L'administrateur n'entre dans aucun univers ; un compte n'y est joueur qu'une fois admis par lui.
func TestAdminEtAdmis(t *testing.T) {
	r, _ := Ouvrir(filepath.Join(t.TempDir(), "comptes.json"))
	r.Creer("chef", "mot-de-passe-du-fehc", true)
	r.Creer("lea", "mot-de-passe-de-ael", false)
	if _, err := r.Modifier("chef", func(c *Compte) error { c.Roles["u1"] = MJ; return nil }); !errors.Is(err, ErrAdmin) {
		t.Fatalf("rôle d'un administrateur : %v", err)
	}
	if _, _, err := r.NouveauJeton("chef", "script"); !errors.Is(err, ErrAdmin) {
		t.Fatalf("jeton d'un administrateur : %v", err)
	}
	if _, err := r.Modifier("lea", func(c *Compte) error { c.Roles["u1"] = Joueur; return nil }); !errors.Is(err, ErrNonAdmis) {
		t.Fatalf("joueur sans admission : %v", err)
	}
	r.Modifier("lea", func(c *Compte) error { c.Admis = append(c.Admis, "u1", "u1", "u2"); return nil })
	c, err := r.Modifier("lea", func(c *Compte) error { c.Roles["u1"] = Joueur; c.Persos["u1"] = 7; c.Persos["u2"] = 8; return nil })
	if err != nil || c.Role("u1") != Joueur || !c.PeutJouer("u2") || len(c.Admis) != 2 || c.Persos["u2"] != 0 {
		t.Fatalf("joueur admis : %+v %v", c, err)
	}
	// plus admise : elle quitte l'univers, et son PJ avec
	c, err = r.Modifier("lea", func(c *Compte) error { c.Admis = []string{"u2"}; return nil })
	if err != nil || c.Role("u1") != "" || c.Persos["u1"] != 0 {
		t.Fatalf("admission retirée : %+v %v", c, err)
	}
	if _, err := r.Modifier("lea", func(c *Compte) error { c.Admin = true; return nil }); !errors.Is(err, ErrAdmin) {
		t.Fatalf("administrateur encore admis : %v", err)
	}
	r.Modifier("lea", func(c *Compte) error { c.Roles["u3"] = MJ; return nil })
	if err := r.OublierUnivers("u3"); err != nil {
		t.Fatal(err)
	}
	if err := r.OublierUnivers("u2"); err != nil {
		t.Fatal(err)
	}
	if c, _ := r.Lire("lea"); len(c.Roles) != 0 || len(c.Admis) != 0 {
		t.Fatalf("univers supprimés gardés : %+v", c)
	}
}

// Un fichier d'avant la séparation des rôles : l'administrateur y était MJ partout, avec rôles et
// jetons ; le joueur n'avait pas d'admission.
func TestReprendreAnciensComptes(t *testing.T) {
	chemin := filepath.Join(t.TempDir(), "comptes.json")
	os.WriteFile(chemin, []byte(`[
  {"nom": "chef", "mdp": "x:y", "admin": true, "roles": {"u1": "mj"}, "jetons": [{"id": "a", "empreinte": "b"}], "version": 1},
  {"nom": "lea", "mdp": "x:y", "roles": {"u1": "joueur", "u2": "auditeur"}, "persos": {"u1": 4}, "version": 1}
]`), 0o600)
	r, err := Ouvrir(chemin)
	if err != nil {
		t.Fatal(err)
	}
	if c, _ := r.Lire("chef"); !c.Admin || len(c.Roles)+len(c.Jetons) != 0 {
		t.Fatalf("administrateur repris : %+v", c)
	}
	if c, _ := r.Lire("lea"); !c.PeutJouer("u1") || c.PeutJouer("u2") || c.Role("u1") != Joueur || c.Persos["u1"] != 4 {
		t.Fatalf("joueur repris : %+v", c)
	}
	if b, _ := os.ReadFile(chemin); strings.Contains(string(b), `"jetons"`) || !strings.Contains(string(b), `"admis"`) {
		t.Fatalf("reprise non enregistrée : %s", b)
	}
}

// Un compte d'avant la graine en reçoit une à l'ouverture, écrite aussitôt et gardée ensuite ; un
// compte recréé sous le même nom en tire une autre, et elle ne change pas avec le mot de passe.
func TestGraineDuCompte(t *testing.T) {
	chemin := filepath.Join(t.TempDir(), "comptes.json")
	if err := os.WriteFile(chemin, []byte(`[{"nom":"ancien","mdp":"aa:bb","version":3,"cree":1}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := Ouvrir(chemin)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := r.Lire("ancien")
	if c.Graine == "" || c.Version != 3 {
		t.Fatalf("reprise : %+v", c)
	}
	r2, err := Ouvrir(chemin)
	if err != nil {
		t.Fatal(err)
	}
	if c2, _ := r2.Lire("ancien"); c2.Graine != c.Graine {
		t.Fatal("la graine doit rester la même d'une ouverture à l'autre")
	}
	n1, err := r.Creer("neuf", "mot-de-passe-fuen", false)
	if err != nil || n1.Graine == "" {
		t.Fatalf("%+v %v", n1, err)
	}
	if err := r.DefinirMdp("neuf", "autre-mot-de-passe"); err != nil {
		t.Fatal(err)
	}
	if x, _ := r.Lire("neuf"); x.Graine != n1.Graine {
		t.Fatal("la graine ne suit pas le mot de passe")
	}
	if err := r.Supprimer("neuf"); err != nil {
		t.Fatal(err)
	}
	n2, err := r.Creer("neuf", "mot-de-passe-fuen", false)
	if err != nil || n2.Graine == n1.Graine {
		t.Fatalf("compte recréé : %+v %v", n2, err)
	}
}

// La date d'utilisation d'un jeton s'écrit à l'heure près, et survit à une réouverture.
func TestJetonUtilise(t *testing.T) {
	chemin := filepath.Join(t.TempDir(), "comptes.json")
	r, _ := Ouvrir(chemin)
	r.Creer("aline", "un-bon-mot-de-passe", false)
	clair, j, err := r.NouveauJeton("aline", "poste")
	if err != nil || j.Utilise != 0 {
		t.Fatalf("%+v %v", j, err)
	}
	if _, ok := r.ParJeton(clair); !ok {
		t.Fatal("jeton refusé")
	}
	c, _ := r.Lire("aline")
	premiere := c.Jetons[0].Utilise
	if premiere == 0 {
		t.Fatal("utilisation non notée")
	}
	avant, _ := os.Stat(chemin)
	r.ParJeton(clair)
	if apres, _ := os.Stat(chemin); !apres.ModTime().Equal(avant.ModTime()) {
		t.Fatal("le fichier s'écrit à chaque requête")
	}
	if c, _ = r.Lire("aline"); c.Jetons[0].Utilise != premiere {
		t.Fatal("date changée dans l'heure")
	}
	r2, _ := Ouvrir(chemin)
	if c, _ = r2.Lire("aline"); c.Jetons[0].Utilise != premiere {
		t.Fatal("date perdue à la réouverture")
	}
}

// ChangerMdp : trop court, rien ne change ; ReinitialiserMdp retire tout.
func TestChangerMdpJetons(t *testing.T) {
	r, _ := Ouvrir(filepath.Join(t.TempDir(), "comptes.json"))
	r.Creer("aline", "un-bon-mot-de-passe", false)
	clair, _, _ := r.NouveauJeton("aline", "poste")
	if n, err := r.ChangerMdp("aline", "court", true); !errors.Is(err, ErrMdp) || n != 0 {
		t.Fatalf("%d %v", n, err)
	}
	if _, ok := r.ParJeton(clair); !ok {
		t.Fatal("jeton retiré par un changement refusé")
	}
	if n, err := r.ChangerMdp("aline", "deuxieme-mot-de-passe", false); err != nil || n != 0 {
		t.Fatalf("%d %v", n, err)
	}
	if _, ok := r.ParJeton(clair); !ok {
		t.Fatal("jeton retiré sans le demander")
	}
	if err := r.ReinitialiserMdp("aline", "troisieme-mot-de-passe"); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.ParJeton(clair); ok {
		t.Fatal("jeton gardé après la réinitialisation")
	}
}

// Le PJ qu'un compte jouait, remplacé par le MJ ou retiré, rejoint ses anciens PJ : il en garde la
// lecture. Jamais de doublon, jamais le PJ actuel ; oubliés avec l'univers.
func TestAnciensPJ(t *testing.T) {
	r, _ := Ouvrir(filepath.Join(t.TempDir(), "comptes.json"))
	r.Creer("lea", "mot-de-passe-de-ael", false)
	r.Modifier("lea", func(c *Compte) error {
		c.Admis = []string{"u1", "u2"}
		c.Roles["u1"] = Joueur
		c.Persos["u1"] = 7
		return nil
	})
	// changer de PJ ne range rien de soi-même : le serveur range un PJ mort ou parti (AjouterAncien)
	c, _ := r.Modifier("lea", func(c *Compte) error { c.Persos["u1"] = 9; return nil })
	if len(c.Anciens) != 0 {
		t.Fatalf("PJ changé : %+v", c.Anciens)
	}
	c, _ = r.Modifier("lea", func(c *Compte) error { c.Persos["u1"] = 7; return nil })
	c, _ = r.Modifier("lea", func(c *Compte) error {
		c.AjouterAncien("u1", 7)
		c.AjouterAncien("u1", 7)
		c.Persos["u1"] = 9
		return nil
	}) // Arwen (7) est morte : Brom (9)
	if c.Persos["u1"] != 9 || !slices.Equal(c.Anciens["u1"], []int64{7}) || !c.AJoue("u1", 7) || !c.AJoue("u1", 9) || c.AJoue("u1", 8) || c.AJoue("u2", 7) {
		t.Fatalf("après remplacement : %+v", c)
	}
	c, _ = r.Modifier("lea", func(c *Compte) error { c.Persos["u1"] = 0; return nil }) // plus de PJ : Arwen reste
	if !slices.Equal(c.Anciens["u1"], []int64{7}) || c.AJoue("u1", 0) {
		t.Fatalf("sans PJ : %+v", c.Anciens)
	}
	// relu depuis le fichier
	r2, _ := Ouvrir(filepath.Join(filepath.Dir(r.chemin), "comptes.json"))
	if c, _ := r2.Lire("lea"); !c.AJoue("u1", 7) {
		t.Fatalf("anciens PJ relus : %+v", c.Anciens)
	}
	// plus joueur de l'univers (non admis) : ses anciens PJ partent avec, et il peut devenir administrateur
	c, _ = r.Modifier("lea", func(c *Compte) error { c.Admis = []string{"u2"}; return nil })
	if len(c.Anciens) != 0 {
		t.Fatalf("plus joueur de u1 : %+v", c.Anciens)
	}
	if _, err := r.Modifier("lea", func(c *Compte) error { c.Admis = nil; c.Admin = true; return nil }); err != nil {
		t.Fatalf("ancien joueur promu administrateur : %v", err)
	}
	r.Creer("hugo", "mot-de-passe-de-oguh", false)
	r.Modifier("hugo", func(c *Compte) error {
		c.Admis = []string{"u1"}
		c.Roles["u1"] = Joueur
		c.AjouterAncien("u1", 3)
		return nil
	})
	if err := r.OublierUnivers("u1"); err != nil {
		t.Fatal(err)
	}
	if c, _ := r.Lire("hugo"); len(c.Anciens) != 0 {
		t.Fatalf("univers oublié : %+v", c.Anciens)
	}
}
