package serveur

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/pack"
)

// packNonFourni : le pack d'essai, dont l'attaque lit une valeur que rien ne lui donne.
func packNonFourni(t *testing.T) []byte {
	t.Helper()
	var p map[string]any
	if err := json.Unmarshal([]byte(packEssai()), &p); err != nil {
		t.Fatal(err)
	}
	j := p["jets"].([]any)[0].(map[string]any)
	j["modificateur"] = "bonus + divers + difficulte"
	out, _ := json.Marshal(p)
	return out
}

// L'import refuse la formule et ne change rien ; un univers qui la porte déjà avertit son MJ, et lui seul.
func TestPackAvertissementMJSeul(t *testing.T) {
	b, _ := bancServeur(t)
	mj, audit := b.connecter("meneur"), b.connecter("audit")
	brut := packNonFourni(t)
	c, v, _ := b.proxy("POST", "/api/pack/import", json.RawMessage(brut), mj)
	if c != 422 || !strings.Contains(v["detail"].(string), "que rien ne donne à une attaque") {
		t.Fatalf("import : %d %v", c, v)
	}
	if b.s.store.Pack().Pack != nil {
		t.Fatal("le pack refusé est rangé")
	}
	p, err := pack.LireRange(brut)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.s.store.ImporterPack(p, true, "test"); err != nil {
		t.Fatal(err)
	}
	if _, v, _ := b.proxy("GET", "/api/pack", nil, mj); len(v["avertissements"].([]any)) != 1 {
		t.Fatalf("le MJ n'est pas averti : %v", v["avertissements"])
	}
	if c, v, _ := b.proxy("GET", "/api/pack", nil, audit); c != 200 || v["avertissements"] != nil {
		t.Fatalf("l'auditeur : %d %v", c, v["avertissements"])
	}
	data, _ := json.Marshal(b.s.filtre(p))
	if strings.Contains(string(data), "que rien ne donne") {
		t.Fatal("l'avertissement part chez les joueurs")
	}
}

// Ce que convertir_pack.py écrit passe toujours l'import, quelles que soient les règles d'origine.
func TestConversionJamaisRefusee(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 introuvable")
	}
	outils, _ := filepath.Abs("../../outils")
	dir := t.TempDir()
	ancien, regles := filepath.Join(dir, "monde.cofdm"), filepath.Join(dir, "regles.json")
	if out, err := exec.Command(python, "-I", "-c", ancienUnivers, outils, ancien, regles, filepath.Join(dir, "image.png")).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	brut, err := os.ReadFile(regles)
	if err != nil {
		t.Fatal(err)
	}
	for nom, changer := range map[string]func(r, combat map[string]any){
		"tel quel":           func(_, _ map[string]any) {},
		"sans critique":      func(_, c map[string]any) { delete(c, "critique_dm") },
		"sans échec naturel": func(_, c map[string]any) { delete(c, "echec_naturel") },
		"sans chance":        func(_, c map[string]any) { delete(c, "chance") },
		"autre dé":           func(_, c map[string]any) { c["de"] = 12 },
		"sans états":         func(_, c map[string]any) { delete(c, "etats") },
		"sans règles combat": func(r, _ map[string]any) { delete(r, "combat") },
	} {
		t.Run(nom, func(t *testing.T) {
			t.Parallel()
			var r map[string]any
			if err := json.Unmarshal(brut, &r); err != nil {
				t.Fatal(err)
			}
			combat, ok := r["combat"].(map[string]any)
			if !ok {
				t.Fatal("les règles d'essai n'ont pas de combat")
			}
			changer(r, combat)
			d := t.TempDir()
			data, _ := json.Marshal(r)
			f := filepath.Join(d, "regles.json")
			if err := os.WriteFile(f, data, 0o600); err != nil {
				t.Fatal(err)
			}
			sortie := filepath.Join(d, "sortie")
			if out, err := exec.Command(python, "-I", filepath.Join(outils, "convertir_pack.py"), ancien, "--regles", f, "--sortie", sortie).CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			p, err := os.ReadFile(filepath.Join(sortie, "pack.json"))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := pack.Lire(p); err != nil {
				t.Fatalf("pack converti refusé à l'import : %v", err)
			}
		})
	}
}
