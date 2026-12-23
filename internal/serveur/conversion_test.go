package serveur

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Tchyze/cof_dm/internal/store"
)

// anciennePartie : l'univers d'ancien format que fabrique ce script, par le fabricant des tests de
// outils/convertir_pack.py (outils/test_convertir_pack.py), rempli ensuite : des PJ avec et sans magie
// (objets portés, effet en cours), des voies, des monstres, des rencontres, des combats terminés avec
// bilan, des fiches liées par [[Nom]] et par relations, une image. Tout est inventé.
const ancienUnivers = `
import copy, json, sqlite3, struct, sys, zlib
dossier_outils, chemin, regles, png = sys.argv[1:5]
sys.path.insert(0, dossier_outils)
import test_convertir_pack as T

T.fabriquer(chemin)
with open(regles, "w", encoding="utf-8") as f:
    json.dump(T.FICHIER_REGLES, f)

db = sqlite3.connect(chemin)
# le fabricant ne range que le strict nécessaire : on lui donne les tables d'un vrai univers
db.executescript("""
ALTER TABLE entites RENAME TO entites_stub;
DROP TABLE sync_conflits; DROP TABLE sync_recus;
CREATE TABLE entites (id INTEGER PRIMARY KEY AUTOINCREMENT, type TEXT NOT NULL, nom TEXT NOT NULL, cle_nom TEXT NOT NULL,
  data TEXT NOT NULL DEFAULT '{}', tags TEXT NOT NULL DEFAULT '[]', archive_le REAL, cree REAL NOT NULL, modifie REAL NOT NULL);
CREATE INDEX entites_type ON entites(type); CREATE INDEX entites_nom ON entites(cle_nom);
CREATE TABLE relations (id INTEGER PRIMARY KEY AUTOINCREMENT, a INTEGER NOT NULL REFERENCES entites(id) ON DELETE CASCADE,
  b INTEGER NOT NULL REFERENCES entites(id) ON DELETE CASCADE, type TEXT NOT NULL, note TEXT NOT NULL DEFAULT '', cree REAL NOT NULL);
CREATE TABLE refs (source INTEGER NOT NULL REFERENCES entites(id) ON DELETE CASCADE, champ TEXT NOT NULL, cible INTEGER NOT NULL);
CREATE TABLE mentions (source INTEGER NOT NULL REFERENCES entites(id) ON DELETE CASCADE, champ TEXT NOT NULL, cle TEXT NOT NULL, texte TEXT NOT NULL);
CREATE TABLE medias (id INTEGER PRIMARY KEY AUTOINCREMENT, entite INTEGER NOT NULL REFERENCES entites(id) ON DELETE CASCADE,
  fichier TEXT NOT NULL UNIQUE, nom_original TEXT NOT NULL DEFAULT '', legende TEXT NOT NULL DEFAULT '', principal INTEGER NOT NULL DEFAULT 0,
  cree REAL NOT NULL, contenu BLOB);
CREATE TABLE sync_conflits (id INTEGER PRIMARY KEY AUTOINCREMENT, quand REAL NOT NULL, genre TEXT NOT NULL, objet TEXT NOT NULL, cle TEXT NOT NULL,
  champ TEXT NOT NULL DEFAULT '', local TEXT NOT NULL DEFAULT 'null', serveur TEXT NOT NULL DEFAULT 'null', raison TEXT NOT NULL DEFAULT '');
CREATE TABLE sync_recus (objet TEXT NOT NULL, cle TEXT NOT NULL, champ TEXT NOT NULL, valeur TEXT NOT NULL, raison TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (objet, cle, champ));
""")

def entite(i, type_, nom, data):
    db.execute("INSERT INTO entites (id, type, nom, cle_nom, data, tags, cree, modifie) VALUES (?,?,?,?,?,'[]',1,1)",
               (i, type_, nom, nom.strip().lower(), json.dumps(data)))
# les fiches du fabricant (1 : PJ, 3 : objet) gardent leur identifiant, avec un nom
for i, type_, data in db.execute("SELECT id, type, data FROM entites_stub").fetchall():
    entite(i, type_, "PJ du fabricant" if type_ == "pj" else "Anneau d'essai", json.loads(data))
db.execute("DROP TABLE entites_stub")

# la feuille 1 du fabricant porte un objet sans emplacement : l'ancien format en donnait un
f1 = json.loads(db.execute("SELECT data FROM feuilles WHERE entite=1").fetchone()[0])
for o in f1["inventaire"]:
    o["emplacement"] = "poche"
db.execute("UPDATE feuilles SET data=? WHERE entite=1", (json.dumps(f1),))

# des PJ, avec et sans magie ; la feuille 2 du fabricant (sans fiche) trouve la sienne
entite(2, "pj", "PJ de l'avant-inventaire", {"niveau": 1, "statut": "actif"})
for n in range(10, 20):
    f = copy.deepcopy(T.FEUILLE)
    f["pv"], f["pv_actuel"] = 20 + n, 5 + n
    f["voies"] = [{"nom": "Voie des nœuds", "origine": "profil", "rang": 1 + n % 3}, {"nom": "Voie n°%d" % n, "origine": "profil", "rang": 1}]
    f["notes"] = "Notes du PJ %d" % n
    for o in f["inventaire"]:
        o["emplacement"] = "poche"
    if n % 2:  # sans magie
        f["carac_magie"], f["pm"], f["pm_max"] = "", 0, 0
        f["attaques"] = [a for a in f["attaques"] if a["type"] != "M"]
    if n % 3 == 0:  # sans effet en cours
        f["effets_actifs"] = []
    entite(n, "pj", "PJ %d" % n, {"niveau": 1 + n % 5, "statut": "actif"})
    db.execute("INSERT INTO feuilles VALUES (?,?,1)", (n, json.dumps(f)))

# fiches liées : mentions [[Nom]], références, relations, une image
entite(30, "lieu", "Port-Brume", {"categorie": "ville", "description": "Un port, voisin de [[Marais d'essai]]."})
entite(31, "lieu", "Marais d'essai", {"categorie": "region", "description": "Au-delà de [[Port-Brume]]."})
entite(32, "pnj", "Maître Bram", {"statut": "vivant", "lieu": 30, "role": "Passeur de [[Port-Brume]], ami de [[Mère Ysol]]."})
entite(33, "pnj", "Mère Ysol", {"statut": "vivant", "lieu": 31, "role": "Guérisseuse du [[Marais d'essai]]."})
entite(34, "faction", "La Fraternité des quais", {"description": "Tenue par [[Maître Bram]]."})
db.executemany("INSERT INTO refs VALUES (?,?,?)", [(32, "lieu", 30), (33, "lieu", 31)])
for source, champ, texte in [(30, "description", "Marais d'essai"), (31, "description", "Port-Brume"), (32, "role", "Port-Brume"),
                             (32, "role", "Mère Ysol"), (33, "role", "Marais d'essai"), (34, "description", "Maître Bram")]:
    db.execute("INSERT INTO mentions VALUES (?,?,?,?)", (source, champ, texte.lower(), texte))
db.executemany("INSERT INTO relations (a, b, type, note, cree) VALUES (?,?,?,?,1)",
               [(32, 34, "dirige", ""), (33, 34, "membre", "depuis longtemps")])

def png_minuscule():
    def bloc(t, d):
        c = struct.pack(">I", len(d)) + t + d
        return c + struct.pack(">I", zlib.crc32(t + d) & 0xFFFFFFFF)
    return (b"\x89PNG\r\n\x1a\n" + bloc(b"IHDR", struct.pack(">IIBBBBB", 4, 4, 8, 2, 0, 0, 0))
            + bloc(b"IDAT", zlib.compress(b"".join(b"\x00" + bytes([40 * x % 256, 90, 160]) * 4 for x in range(4)))) + bloc(b"IEND", b""))
contenu = png_minuscule()
db.execute("INSERT INTO medias (entite, fichier, nom_original, legende, principal, cree, contenu) VALUES (30, '0123456789abcdef0123.png', 'port.png', 'Le port', 1, 1, ?)", (contenu,))
open(png, "wb").write(contenu)

# des voies, des monstres, des combats terminés avec bilan
docs = lambda coll, i, data: db.execute("INSERT INTO documents VALUES (?,?,?,1,1)", (T.PLAGE + i, coll, json.dumps(data)))
for k in range(2, 7):
    v = copy.deepcopy(T.VOIES[0])
    v["ref"], v["nom"] = "v%d" % k, "Voie n°%d" % k
    docs("voies", 100 + k, v)
for k in range(1, 21):
    m = copy.deepcopy(T.MONSTRE)
    m["nom"], m["pv"], m["defense"] = "Bête n°%d" % k, 5 + k, 10 + k % 6
    docs("monstres", 200 + k, m)
for k, issue in enumerate(["victoire", "défaite", "fuite", "victoire"]):
    c = copy.deepcopy(T.COMBAT)
    c["nom"], c["recap"] = "Combat n°%d" % k, {"issue": issue, "rounds": 2 + k}
    docs("combats", 300 + k, c)
# des rencontres qui désignent des monstres du bestiaire de l'univers
for k in range(4):
    entite(40 + k, "rencontre", "Rencontre n°%d" % k, {"adversaires": [
        {"monstre": T.PLAGE + 201 + k, "nom": "Bête n°%d" % (1 + k), "qte": 1 + k}, {"monstre": T.PLAGE + 210 + k, "nom": "Bête n°%d" % (10 + k), "qte": 2}]})
db.commit()
db.close()
`

// resumeAncien : ce que l'original contient, lu directement dans son fichier (SQLite, sans le store).
type resumeAncien struct {
	fiches        map[string]int // par type
	feuilles      int
	docs          map[string]int // par collection
	combatsFinis  int            // terminés, avec leur bilan
	relations     int
	mentions      int
	refs          int
	medias        int
	pvActuel      map[int64]float64 // PV actuels des feuilles à l'ancien format
	voies         map[int64]int
	objetsPortes  map[int64]int
	effetsEnCours map[int64]int
}

func lireAncien(t *testing.T, chemin string) resumeAncien {
	t.Helper()
	db, err := sql.Open("sqlite3", "file:"+chemin+"?mode=ro&immutable=1")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := resumeAncien{fiches: map[string]int{}, docs: map[string]int{}, pvActuel: map[int64]float64{}, voies: map[int64]int{}, objetsPortes: map[int64]int{}, effetsEnCours: map[int64]int{}}
	compte := func(req string) int {
		var n int
		if err := db.QueryRow(req).Scan(&n); err != nil {
			t.Fatal(req, err)
		}
		return n
	}
	lignes := func(req string, f func(a, b string)) {
		rows, err := db.Query(req)
		if err != nil {
			t.Fatal(req, err)
		}
		defer rows.Close()
		for rows.Next() {
			var a, b string
			if err := rows.Scan(&a, &b); err != nil {
				t.Fatal(err)
			}
			f(a, b)
		}
	}
	lignes(`SELECT type, COUNT(*) FROM entites GROUP BY type`, func(a, b string) { var n int; fmt.Sscan(b, &n); r.fiches[a] = n })
	lignes(`SELECT coll, COUNT(*) FROM documents GROUP BY coll`, func(a, b string) { var n int; fmt.Sscan(b, &n); r.docs[a] = n })
	lignes(`SELECT 'x', data FROM documents WHERE coll='combats'`, func(_, d string) {
		var c struct {
			Termine bool           `json:"termine"`
			Recap   map[string]any `json:"recap"`
		}
		if json.Unmarshal([]byte(d), &c) != nil {
			t.Fatal("combat illisible")
		}
		if c.Termine && c.Recap != nil {
			r.combatsFinis++
		}
	})
	lignes(`SELECT entite, data FROM feuilles`, func(a, d string) {
		var id int64
		fmt.Sscan(a, &id)
		var f struct {
			PvActuel *float64         `json:"pv_actuel"`
			Inv      []map[string]any `json:"inventaire"`
			Effets   []any            `json:"effets_actifs"`
			Voies    []any            `json:"voies"`
		}
		if json.Unmarshal([]byte(d), &f) != nil {
			t.Fatal("feuille illisible")
		}
		r.feuilles++
		if f.PvActuel != nil {
			r.pvActuel[id] = *f.PvActuel
		}
		r.voies[id] = len(f.Voies)
		r.objetsPortes[id] = len(f.Inv)
		r.effetsEnCours[id] = len(f.Effets)
	})
	r.relations, r.mentions = compte(`SELECT COUNT(*) FROM relations`), compte(`SELECT COUNT(*) FROM mentions`)
	r.refs, r.medias = compte(`SELECT COUNT(*) FROM refs`), compte(`SELECT COUNT(*) FROM medias`)
	return r
}

func empreinteFichier(t *testing.T, chemin string) [32]byte {
	t.Helper()
	b, err := os.ReadFile(chemin)
	if err != nil {
		t.Fatal(err)
	}
	return sha256.Sum256(b)
}

// Un univers inventé d'ancien format, très rempli, passe par outils/convertir_pack.py puis s'ouvre dans
// le serveur : rien ne se perd, chaque feuille se lit et se calcule, les liens et l'image tiennent.
func TestConversionBoutEnBout(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 introuvable")
	}
	outils, err := filepath.Abs("../../outils")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	ancien, regles, sortie, png := filepath.Join(dir, "monde.cofdm"), filepath.Join(dir, "regles.json"), filepath.Join(dir, "sortie"), filepath.Join(dir, "image.png")
	if out, err := exec.Command(python, "-I", "-c", ancienUnivers, outils, ancien, regles, png).CombinedOutput(); err != nil {
		t.Fatalf("fabrication de l'univers d'essai : %v\n%s", err, out)
	}
	avant := lireAncien(t, ancien)
	if avant.feuilles < 12 || avant.docs["monstres"] < 20 || avant.fiches["pj"] < 12 || avant.combatsFinis < 5 || avant.medias != 1 {
		t.Fatalf("l'univers d'essai est trop pauvre : %+v", avant)
	}
	empAvant := empreinteFichier(t, ancien)

	convertir := func() ([]byte, error) {
		return exec.Command(python, "-I", filepath.Join(outils, "convertir_pack.py"), ancien, "--regles", regles, "--sortie", sortie).CombinedOutput()
	}
	if out, err := convertir(); err != nil {
		t.Fatalf("conversion : %v\n%s", err, out)
	}
	copie := filepath.Join(sortie, "monde.cofdm")
	if empreinteFichier(t, ancien) != empAvant {
		t.Fatal("la conversion a modifié l'original")
	}
	empCopie, empPack := empreinteFichier(t, copie), empreinteFichier(t, filepath.Join(sortie, "pack.json"))
	if out, err := convertir(); err == nil {
		t.Fatalf("une seconde conversion a écrasé la sortie : %s", out)
	}
	if empreinteFichier(t, copie) != empCopie || empreinteFichier(t, filepath.Join(sortie, "pack.json")) != empPack || empreinteFichier(t, ancien) != empAvant {
		t.Fatal("le refus d'écraser a tout de même touché un fichier")
	}

	// la copie s'ouvre
	st, err := store.Ouvrir(copie)
	if err != nil {
		t.Fatalf("ouverture de la copie : %v", err)
	}
	t.Cleanup(func() { st.Fermer() })
	s := Nouveau(st, Options{Version: "test", DossierDon: dir, Frontend: fstest.MapFS{"index.html": {Data: []byte("<html>")}}})
	b := &banc{t, s, "", nil}
	liste := func(url string) []map[string]any {
		t.Helper()
		c, v := b.local("GET", url, nil)
		if c != 200 {
			t.Fatalf("GET %s : %d %v", url, c, v)
		}
		var l []map[string]any
		if err := json.Unmarshal([]byte(fmt.Sprint(v["_liste"])), &l); err != nil {
			t.Fatalf("GET %s : %v (%v)", url, err, v)
		}
		return l
	}
	lire := func(url string) map[string]any {
		t.Helper()
		c, v := b.local("GET", url, nil)
		if c != 200 {
			t.Fatalf("GET %s : %d %v", url, c, v)
		}
		return v
	}

	// les mêmes nombres qu'à l'origine
	for typ, n := range avant.fiches {
		if l := liste("/api/entites?type=" + typ); len(l) != n {
			t.Errorf("fiches « %s » : %d, il y en avait %d", typ, len(l), n)
		}
	}
	if l := liste("/api/bestiaire"); len(l) != avant.docs["monstres"] {
		t.Errorf("monstres : %d, il y en avait %d", len(l), avant.docs["monstres"])
	}
	voies := 0
	for _, e := range lire("/api/pack/parcours")["elements"].([]any) {
		if e.(map[string]any)["rangs"] != nil {
			voies++
		}
	}
	if voies != avant.docs["voies"] {
		t.Errorf("voies : %d, il y en avait %d", voies, avant.docs["voies"])
	}
	combats := liste("/api/combats")
	finis := 0
	for _, c := range combats {
		e, _ := lire(fmt.Sprintf("/api/combats/%.0f", c["id"]))["etat"].(map[string]any)
		if e["termine"] == true && e["recap"] != nil {
			finis++
		}
	}
	if len(combats) != avant.docs["combats"] || finis != avant.combatsFinis {
		t.Errorf("combats : %d dont %d terminés avec bilan, il y en avait %d dont %d", len(combats), finis, avant.docs["combats"], avant.combatsFinis)
	}
	// les rencontres désignent toujours des monstres du bestiaire
	monstres := map[float64]bool{}
	for _, m := range liste("/api/bestiaire") {
		monstres[m["id"].(float64)] = true
	}
	for _, r := range liste("/api/entites?type=rencontre") {
		adv, _ := lire(fmt.Sprintf("/api/entites/%.0f", r["id"]))["data"].(map[string]any)["adversaires"].([]any)
		if len(adv) != 2 {
			t.Errorf("rencontre %v : %d adversaires", r["nom"], len(adv))
		}
		for _, a := range adv {
			if !monstres[a.(map[string]any)["monstre"].(float64)] {
				t.Errorf("rencontre %v : le monstre %v n'est plus au bestiaire", r["nom"], a)
			}
		}
	}
	apres := lireAncien(t, copie)
	if apres.relations != avant.relations || apres.mentions != avant.mentions || apres.refs != avant.refs || apres.medias != avant.medias || apres.feuilles != avant.feuilles {
		t.Errorf("liens : relations %d/%d, mentions %d/%d, refs %d/%d, images %d/%d, feuilles %d/%d (copie/original)",
			apres.relations, avant.relations, apres.mentions, avant.mentions, apres.refs, avant.refs, apres.medias, avant.medias, apres.feuilles, avant.feuilles)
	}

	// chaque feuille se lit, calculée, avec ses PV, ses voies, ses objets et son effet en cours
	vie := lire("/api/pack")["combat"].(map[string]any)["vie"].(map[string]any)["cle"].(string)
	lues := 0
	for id, pv := range avant.pvActuel {
		f := lire(fmt.Sprintf("/api/entites/%d/feuille", id))
		lues++
		if f["erreurs"] != nil || f["inconnues"] != nil || f["chiffree"] != true {
			t.Errorf("feuille %d : erreurs %v, inconnues %v, chiffrée %v", id, f["erreurs"], f["inconnues"], f["chiffree"])
		}
		if v, _ := f["valeurs"].(map[string]any); len(v) == 0 || v["v.defense"] == nil {
			t.Errorf("feuille %d : valeurs calculées %v", id, f["valeurs"])
		}
		if res(f, vie, "actuel") != pv {
			t.Errorf("feuille %d : PV actuels %v, il y en avait %v", id, res(f, vie, "actuel"), pv)
		}
		if n := len(listeDe(f["voies"])); n != avant.voies[id] {
			t.Errorf("feuille %d : %d voies, il y en avait %d", id, n, avant.voies[id])
		}
		if n := len(listeDe(f["inventaire"])); n != avant.objetsPortes[id] {
			t.Errorf("feuille %d : %d objets, il y en avait %d", id, n, avant.objetsPortes[id])
		}
		if n := len(listeDe(f["effets_actifs"])); n != avant.effetsEnCours[id] {
			t.Errorf("feuille %d : %d effets en cours, il y en avait %d", id, n, avant.effetsEnCours[id])
		}
	}
	if lues < 11 {
		t.Errorf("seulement %d feuilles lues", lues)
	}
	// la feuille d'avant l'inventaire se lit aussi
	if f := lire("/api/entites/2/feuille"); f["erreurs"] != nil || len(listeDe(f["inventaire"])) != 4 {
		t.Errorf("feuille de l'avant-inventaire : %v", f)
	}

	// mentions et relations lisibles
	bram := lire("/api/entites/32")
	if m, _ := bram["mentions"].(map[string]any); len(m) != 2 || len(listeDe(bram["relations"])) != 1 {
		t.Errorf("Maître Bram : mentions %v, relations %v", bram["mentions"], bram["relations"])
	}
	// l'intégrité des liens tient sur la copie : renommer met à jour les [[Nom]] qui y renvoient
	if c, v := b.local("PATCH", "/api/entites/30", map[string]any{"nom": "Port-Écume"}); c != 200 {
		t.Fatalf("renommer : %d %v", c, v)
	}
	for id, champ := range map[int]string{31: "description", 32: "role"} {
		d := lire(fmt.Sprintf("/api/entites/%d", id))["data"].(map[string]any)[champ].(string)
		if !strings.Contains(d, "[[Port-Écume]]") || strings.Contains(d, "[[Port-Brume]]") {
			t.Errorf("fiche %d après le renommage : %q", id, d)
		}
	}

	// l'image est servie, octet pour octet
	voulu, err := os.ReadFile(png)
	if err != nil {
		t.Fatal(err)
	}
	medias := listeDe(lire("/api/entites/30")["medias"])
	if len(medias) != 1 {
		t.Fatalf("images de Port-Brume : %v", medias)
	}
	r := httptest.NewRequest("GET", "/medias/"+medias[0]["fichier"].(string), nil)
	r.Host, r.RemoteAddr = "127.0.0.1:8100", "127.0.0.1:5000"
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), voulu) {
		t.Errorf("image servie : %d, %d octets pour %d", w.Code, w.Body.Len(), len(voulu))
	}
}
