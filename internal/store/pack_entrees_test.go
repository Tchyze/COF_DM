package store

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/pack"
)

// Un pack n'arrive pas que par l'import : la synchronisation, un export JSON et un fichier d'univers
// écrit à la main passent par les mêmes limites.

// fautifs : ce qu'aucun chemin ne doit laisser entrer, dans le pack ou dans un élément.
func fautifs() map[string]func(p map[string]any) {
	return map[string]func(p map[string]any){
		"niveau_max": func(p map[string]any) { p["progression"] = map[string]any{"niveau_max": 1000000} },
		"clé":        func(p map[string]any) { p["champs"].([]any)[0].(map[string]any)["cle"] = "constructor" },
		"textes":     func(p map[string]any) { p["textes"] = grosTextes(pack.TextesRegles + 1000) },
		"champ":      func(p map[string]any) { p["inconnu"] = 1 },
		"formule": func(p map[string]any) {
			p["derivees"].([]any)[0].(map[string]any)["formule"] = "v.initiative + v.defense"
		},
		// les fichiers d'un jeu
		"extra sans nom":  func(p map[string]any) { p["extras"] = []any{map[string]any{"cle": "e", "nom": ""}} },
		"extra en double": func(p map[string]any) { p["extras"] = append(grandeListe(1, "", nil), grandeListe(1, "", nil)...) },
		"trop d'extras":   func(p map[string]any) { p["extras"] = grandeListe(pack.ExtrasMax+1, "", nil) },
		"objet sans nom":  func(p map[string]any) { p["equipement"] = []any{map[string]any{"nom": " "}} },
		"objet inconnu": func(p map[string]any) {
			p["equipement"] = []any{map[string]any{"nom": "O", "emplacement": "nulle_part"}}
		},
		"objet en double": func(p map[string]any) {
			p["equipement"] = []any{map[string]any{"nom": "O"}, map[string]any{"nom": "o"}}
		},
		"trop d'objets": func(p map[string]any) {
			l := []any{}
			for i := range pack.EquipementMax {
				l = append(l, map[string]any{"nom": fmt.Sprint("o", i)})
			}
			p["equipement"], p["extras"] = l, []any{map[string]any{"cle": "e", "nom": "E", "equipement": []any{map[string]any{"nom": "un de trop"}}}}
		},
		"exemple sans genre": func(p map[string]any) { p["exemples"] = []any{exemple("A", nil)} },
		"exemple en double":  func(p map[string]any) { p["exemples"] = []any{exemple("A", "jet"), exemple("a", "jet")} },
		"exemple sans PJ": func(p map[string]any) {
			p["bestiaire"] = map[string]any{"exemples": []any{exemple("A", "pj")}}
		},
		"attendu mal nommé": func(p map[string]any) {
			x := exemple("A", "jet")
			x["attendu"] = map[string]any{"constructor": 1}
			p["extras"] = []any{map[string]any{"cle": "e", "nom": "E", "exemples": []any{x}}}
		},
		"trop d'exemples": func(p map[string]any) {
			l := []any{}
			for i := range pack.ExemplesMax {
				l = append(l, exemple(fmt.Sprint("x", i), "jet"))
			}
			p["exemples"], p["bestiaire"] = l, map[string]any{"exemples": []any{exemple("un de trop", "jet")}}
		},
		"règle à la main en double": func(p map[string]any) {
			x := map[string]any{"titre": "T", "texte": "x"}
			p["bestiaire"] = map[string]any{"a_la_main": []any{x, x}}
		},
		"règle à la main sans texte": func(p map[string]any) {
			p["extras"] = []any{map[string]any{"cle": "e", "nom": "E", "a_la_main": []any{map[string]any{"titre": "T"}}}}
		},
		"règle à la main trop longue": func(p map[string]any) {
			p["a_la_main"] = []any{map[string]any{"titre": "T", "texte": strings.Repeat("x", 2001)}}
		},
		"trop de règles à la main": func(p map[string]any) {
			l := []any{}
			for i := range pack.ALaMainMax + 1 {
				l = append(l, map[string]any{"titre": fmt.Sprint("t", i), "texte": "x"})
			}
			p["a_la_main"] = l
		},
		"clé d'extra":      func(p map[string]any) { p["extras"] = []any{map[string]any{"cle": "prototype", "nom": "E"}} },
		"révision immense": func(p map[string]any) { p["bestiaire"] = map[string]any{"revision": strings.Repeat("a", 200)} },
		// lot 5 : chaque nouveau chemin du format
		"dizaines hors d100": func(p map[string]any) {
			jet(p)["des"].([]any)[0].(map[string]any)["dizaines"] = map[string]any{"plus": "1", "garder": "bas"}
		},
		"localisation en trou": func(p map[string]any) {
			jet(p)["localisation"] = map[string]any{"formule": "nat", "zones": []any{
				map[string]any{"de": 1, "a": 10, "nom": "A"}, map[string]any{"de": 12, "a": 20, "nom": "B"}}}
		},
		"variante qui annule l'inconnue": func(p map[string]any) {
			jet(p)["variantes"] = []any{map[string]any{"cle": "aide", "annule": []any{"nulle"}}}
		},
		"degats_jet inconnue": func(p map[string]any) {
			p["attaques"].([]any)[0].(map[string]any)["degats_jet"] = "ecart + inconnu"
		},
		"défense sans opposition": func(p map[string]any) {
			p["attaques"].([]any)[0].(map[string]any)["defenses"] = []any{map[string]any{"cle": "parade", "nom": "P", "valeur": "cible.v.defense"}}
		},
		"sauvegarde inconnue": func(p map[string]any) {
			p["combat"].(map[string]any)["sauvegardes"] = []any{map[string]any{"cle": "s", "nom": "S", "jet": "nul"}}
		},
		"perte inconnue": func(p map[string]any) {
			p["combat"].(map[string]any)["pertes"] = []any{map[string]any{"cle": "e", "nom": "E", "ressource": "nulle", "jet": "attaque", "valeur": "1"}}
		},
		"réduction sans jet": func(p map[string]any) { p["combat"].(map[string]any)["reduction_sans_jet"] = "degats - nul" },
		// bêta 3 : tests, tables, effets d'un palier, réserves
		"test sur un jet inconnu": func(p map[string]any) {
			p["tests"] = []any{map[string]any{"cle": "t", "nom": "T", "jet": "nul", "sur": "caracteristiques"}}
		},
		"table en trou": func(p map[string]any) {
			p["tables"] = []any{table("t", ligne(nil, 2), ligne(4, nil))}
		},
		"table qui se chevauche": func(p map[string]any) {
			p["tables"] = []any{table("t", ligne(nil, 3), ligne(3, nil))}
		},
		"tables en rond": func(p map[string]any) {
			a, b := table("a", ligne(nil, nil)), table("b", ligne(nil, nil))
			a["lignes"].([]any)[0].(map[string]any)["table"], b["lignes"].([]any)[0].(map[string]any)["table"] = "b", "a"
			p["tables"] = []any{a, b}
		},
		"table de trop de renvois": func(p map[string]any) {
			l := []any{}
			for i := range 7 {
				x := table(fmt.Sprintf("t%d", i), ligne(nil, nil))
				if i < 6 {
					x["lignes"].([]any)[0].(map[string]any)["table"] = fmt.Sprintf("t%d", i+1)
				}
				l = append(l, x)
			}
			p["tables"] = l
		},
		"table inconnue d'une attaque": func(p map[string]any) {
			p["attaques"].([]any)[0].(map[string]any)["tables"] = map[string]any{palier(p)["cle"].(string): "nulle"}
		},
		"palier inconnu d'une attaque": func(p map[string]any) {
			p["tables"] = []any{table("t", ligne(nil, nil))}
			p["attaques"].([]any)[0].(map[string]any)["tables"] = map[string]any{"nul": "t"}
		},
		"effet sur une réserve inconnue": func(p map[string]any) {
			palier(p)["effets"] = []any{map[string]any{"reserve": "nulle", "valeur": "1"}}
		},
		"effet sans jauge":           func(p map[string]any) { palier(p)["effets"] = []any{map[string]any{"valeur": "1"}} },
		"table inconnue d'un palier": func(p map[string]any) { palier(p)["table"] = "nulle" },
		"réserve sans maximum": func(p map[string]any) {
			p["combat"].(map[string]any)["reserves"] = []any{map[string]any{"cle": "r", "nom": "R"}}
		},
		// bêta 3 : le combat
		"valeur d'arme sans genre": func(p map[string]any) { p["valeurs_arme"] = []any{map[string]any{"cle": "x", "nom": "X"}} },
		"jauge visée inconnue":     func(p map[string]any) { p["attaques"].([]any)[0].(map[string]any)["ressource"] = "nulle" },
		"encaissement sans dégâts": func(p map[string]any) {
			p["attaques"].([]any)[0].(map[string]any)["encaissement"] = map[string]any{"nom": "E"}
		},
		"effet de coup inconnu": func(p map[string]any) {
			p["attaques"].([]any)[0].(map[string]any)["effets"] = []any{map[string]any{"ressource": "nulle", "valeur": "1"}}
		},
		"initiative sur un jet inconnu": func(p map[string]any) {
			p["combat"].(map[string]any)["initiative_jet"] = map[string]any{"jet": "nul"}
		},
		"dés en plus illisibles": func(p map[string]any) {
			palier(p)["degats"] = map[string]any{"facteur": 1, "sur": "total", "plus": "plein"}
		},
		"dés de repos illisibles": func(p map[string]any) {
			p["repos"] = []any{map[string]any{"cle": "r", "nom": "R", "de": "2d6+1"}}
		},
		// bêta 3 : dés et symboles du pack
		"dé à une face": func(p map[string]any) {
			p["des"] = []any{map[string]any{"cle": "veille", "nom": "V", "faces": []any{map[string]any{}}}}
		},
		"dé de trop de faces": func(p map[string]any) {
			p["des"] = []any{map[string]any{"cle": "veille", "nom": "V", "faces": []any{map[string]any{"fois": 101}}}}
		},
		"dé au symbole inconnu": func(p map[string]any) {
			p["des"] = []any{map[string]any{"cle": "veille", "nom": "V", "faces": []any{map[string]any{"fois": 2, "symboles": map[string]any{"nul": 1}}}}}
		},
		"clé de dé ambiguë": func(p map[string]any) {
			p["des"] = []any{map[string]any{"cle": "d8", "nom": "V", "faces": []any{map[string]any{"fois": 2}}}}
		},
		"trop de sortes de dés": func(p map[string]any) {
			p["des"] = grandeListe(31, "faces", []any{map[string]any{"valeur": 1}, map[string]any{"valeur": 2}})
		},
		"trop de symboles": func(p map[string]any) { p["symboles"] = grandeListe(31, "icone", "etoile") },
		"dé de jet inconnu": func(p map[string]any) {
			jet(p)["des"] = []any{map[string]any{"nombre": "1", "de": "nul"}}
		},
		"résultat illisible": func(p map[string]any) {
			jet(p)["resultats"] = []any{map[string]any{"cle": "r", "nom": "R", "formule": "symb.nul"}}
		},
		"compte illisible": func(p map[string]any) { jet(p)["compte"] = "res.nul" },
		"choix par groupe": func(p map[string]any) {
			jet(p)["des"].([]any)[0].(map[string]any)["garder"] = map[string]any{"quoi": "choix", "nombre": "1"}
		},
		"dessin inconnu": func(p map[string]any) {
			p["symboles"] = []any{map[string]any{"cle": "lueur", "nom": "L", "icone": "<svg>"}}
		},
		// projet 21 : types de dégâts, modes et parts
		"type réservé": func(p map[string]any) {
			sectionCombat(p)["types_degats"] = []any{map[string]any{"cle": "aucun", "nom": "A"}}
		},
		"mode qui lit la cible": func(p map[string]any) {
			sectionCombat(p)["modes_degats"] = []any{map[string]any{"cle": "m", "nom": "M", "formule": "degats - cible.v.defense"}}
		},
		"attaque d'un type inconnu": func(p map[string]any) { p["attaques"].([]any)[0].(map[string]any)["type_degats"] = "nul" },
		"trop de types":             func(p map[string]any) { sectionCombat(p)["types_degats"] = grandeListe(201, "", nil) },
		"résistance inconnue": func(p map[string]any) {
			sectionCombat(p)["etats"] = []any{map[string]any{"cle": "e", "nom": "E", "bonus": []any{map[string]any{"cible": "resiste.nul.nul", "valeur": "1"}}}}
		},
		// projet 20 : zones de capacités
		"zone trop large":            zoneFautive(map[string]any{"cibles_max": 21}),
		"zone, sauvegarde inconnue":  zoneFautive(map[string]any{"sauvegarde": "nulle", "difficulte": "10"}),
		"zone, difficulté illisible": zoneFautive(map[string]any{"sauvegarde": "s", "difficulte": "10 + cible.v.defense"}),
		"zone, mode inconnu":         zoneFautive(map[string]any{"sauvegarde": "s", "difficulte": "10", "si_reussie": "nul"}),
		"monnaie sans valeur":        func(p map[string]any) { p["monnaies"] = []any{map[string]any{"cle": "bon", "nom": "Bon"}} },
		"monnaie, clé fautive":       func(p map[string]any) { p["monnaies"] = []any{map[string]any{"cle": "Bon !", "nom": "Bon", "vaut": 1}} },
		"monnaie, abrégé trop long": func(p map[string]any) {
			p["monnaies"] = []any{map[string]any{"cle": "bon", "nom": "Bon", "abrege": strings.Repeat("a", 500), "vaut": 1}}
		},
		"trop lourd":  func(p map[string]any) { p["titre"] = strings.Repeat("a", pack.TailleMax) },
		"profondeur":  func(p map[string]any) { p["textes"] = map[string]any{"a": profond(200)} },
		"énumération": func(p map[string]any) { p["ressources"] = grandeListe(5000, "max_saisi", true) },
	}
}

func palier(p map[string]any) map[string]any { return jet(p)["paliers"].([]any)[0].(map[string]any) }

func table(cle string, lignes ...any) map[string]any {
	return map[string]any{"cle": cle, "nom": cle, "des": "1d6", "lignes": lignes}
}

func ligne(de, a any) any {
	x := map[string]any{"texte": "x"}
	if de != nil {
		x["de"] = de
	}
	if a != nil {
		x["a"] = a
	}
	return x
}

func jet(p map[string]any) map[string]any { return p["jets"].([]any)[0].(map[string]any) }

// zoneFautive : une capacité de parcours dont la zone est celle-ci.
func zoneFautive(zone map[string]any) func(map[string]any) {
	return func(p map[string]any) {
		p["jets"] = append(p["jets"].([]any), map[string]any{"cle": "tenir", "des": []any{map[string]any{"nombre": "1", "faces": "20"}}, "seuil": "difficulte"})
		sectionCombat(p)["sauvegardes"] = []any{map[string]any{"cle": "s", "nom": "S", "jet": "tenir"}}
		p["parcours"] = map[string]any{"types": []any{map[string]any{"cle": "voie", "nom": "Voie"}},
			"elements": []any{map[string]any{"type": "voie", "nom": "V", "rangs": []any{map[string]any{"nom": "R", "action": map[string]any{"genre": "sort", "zone": zone}}}}}}
	}
}

func sectionCombat(p map[string]any) map[string]any { return p["combat"].(map[string]any) }

func grosTextes(octets int) map[string]any {
	m := map[string]any{}
	for i := 0; octets > 0; i++ {
		n := min(octets, 15000)
		m[fmt.Sprintf("t%d", i)] = strings.Repeat("a", n)
		octets -= n
	}
	return m
}

func profond(n int) any {
	var v any = "x"
	for range n {
		v = []any{v}
	}
	return v
}

// grandeListe : n entrées bien formées, avec le champ que demande leur genre.
func grandeListe(n int, champ string, valeur any) []any {
	l := make([]any, n)
	for i := range l {
		x := map[string]any{"cle": fmt.Sprintf("r_%d", i), "nom": "R"}
		if champ != "" {
			x[champ] = valeur
		}
		l[i] = x
	}
	return l
}

func packFautif(t *testing.T, changer func(map[string]any)) string {
	t.Helper()
	var p map[string]any
	if err := json.Unmarshal([]byte(avecEtats("")), &p); err != nil {
		t.Fatal(err)
	}
	changer(p)
	b, _ := json.Marshal(p)
	return string(b)
}

// glisser range un pack ou un élément sans passer par le store, comme dans un fichier trafiqué.
func glisser(t *testing.T, s *Store, meta string, elements ...string) {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.oublierPack()
	if meta != "" {
		if _, err := s.db.Exec(`INSERT OR REPLACE INTO meta (cle, valeur) VALUES (?, ?)`, MetaPack, meta); err != nil {
			t.Fatal(err)
		}
	}
	for _, e := range elements {
		id, err := prochainID(s.db, "documents")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.db.Exec(`INSERT INTO documents (id, coll, data, cree, modifie) VALUES (?,?,?,1,1)`, id, CollParcours, e); err != nil {
			t.Fatal(err)
		}
	}
}

func brutPack(t *testing.T, s *Store) string {
	t.Helper()
	v, _ := s.Meta(MetaPack)
	return v
}

func TestPackFautifParSynchro(t *testing.T) {
	for nom, changer := range fautifs() {
		t.Run(nom, func(t *testing.T) {
			l := liaisonPack(t, avecEtats(""))
			avant := brutPack(t, l.serveur)
			glisser(t, l.copie, packFautif(t, changer))
			if _, chs, err := l.copie.Preparer(); err != nil || !slices.ContainsFunc(chs, func(c Changement) bool { return c.Objet == ObjReglage && c.Cle == MetaPack }) {
				t.Fatalf("le pack fautif ne part pas : l'essai ne prouve rien (%v)", err)
			}
			l.echanger()
			if brutPack(t, l.serveur) != avant || l.serveur.Pack().Err != nil {
				t.Fatalf("pack fautif rangé au serveur : %v", l.serveur.Pack().Err)
			}
			if lu := l.copie.Pack(); lu.Regles != nil && lu.Err == nil && brutPack(t, l.copie) != avant {
				t.Fatal("la copie calcule avec un pack fautif")
			}
		})
	}
	// des éléments qui passent un par un, mais dont le total dépasse
	l := liaisonPack(t, avecEtats(""))
	gros := []string{}
	for i := range 440 {
		gros = append(gros, fmt.Sprintf(`{"type":"voie","nom":"Voie %d","description":%q}`, i, strings.Repeat("a", 10_000)))
	}
	glisser(t, l.copie, "", gros...)
	l.echanger()
	if lu := l.serveur.Pack(); lu.Err != nil || len(lu.Pack.Elements()) != 0 {
		t.Fatalf("total dépassé par la synchronisation : %v, %d éléments", lu.Err, len(lu.Pack.Elements()))
	}
}

func TestPackFautifParUnivers(t *testing.T) {
	for nom, changer := range fautifs() {
		t.Run(nom, func(t *testing.T) {
			p := packFautif(t, changer)
			// l'import le refuse, seul ou avec d'autres fichiers
			suite := pack.Fichier{Nom: "suite.json", Data: []byte(`{"format":"cof-dm-pack","version":1,"cle":"essai","titre":"Essai","partie":"elements"}`)}
			for _, l := range [][]pack.Fichier{{{Nom: "regles.json", Data: []byte(p)}}, {{Nom: "regles.json", Data: []byte(p)}, suite}} {
				if e := pack.Examiner(l); e.Pack != nil || len(e.Erreurs()) == 0 {
					t.Errorf("pack fautif accepté à l'import (%d fichiers)", len(l))
				}
			}
			// fichier .cofdm ouvert tel quel : il s'ouvre, sans rien calculer de ce pack
			chemin := filepath.Join(t.TempDir(), "piege.cofdm")
			s, err := Ouvrir(chemin)
			if err != nil {
				t.Fatal(err)
			}
			glisser(t, s, p)
			s.Fermer()
			if s, err = Ouvrir(chemin); err != nil {
				t.Fatal(err)
			}
			defer s.Fermer()
			if lu := s.Pack(); lu.Err == nil || lu.Regles != nil || lu.Pack != nil {
				t.Errorf("pack fautif lu dans un fichier ouvert : %v", lu.Err)
			}
			// restauré dans un autre univers, depuis ce fichier ou depuis un export JSON
			autre := ouvrir(t)
			if _, _, err := autre.RestaurerDepuis(s, "test"); err == nil && brutPack(t, autre) != "" {
				t.Error("pack fautif restauré depuis un fichier")
			}
			x, err := autre.Exporter()
			if err != nil {
				t.Fatal(err)
			}
			x.Pack = json.RawMessage(p)
			if err := autre.Restaurer(x, "test"); err == nil || brutPack(t, autre) != "" {
				t.Errorf("pack fautif restauré depuis un export : %v", err)
			}
		})
	}
}

// Un élément trafiqué dans un fichier : clé réservée, champ inconnu, poids. Les autres restent.
func TestElementFautifDansUnUnivers(t *testing.T) {
	s := ouvrir(t)
	if _, err := s.ImporterPack(lirePack(t, avecEtats("")), false, "test"); err != nil {
		t.Fatal(err)
	}
	glisser(t, s, "",
		`{"type":"voie","nom":"Voie saine"}`,
		`{"type":"voie","nom":"Voie A","champs":{"constructor":1}}`,
		`{"type":"voie","nom":"Voie B","inconnu":1}`,
		`{"type":"voie","nom":"Voie C","description":"`+strings.Repeat("a", pack.TailleElem)+`"}`)
	lu := s.Pack()
	if lu.Err != nil || len(lu.Pack.Elements()) != 1 || lu.Pack.Elements()[0].Nom != "Voie saine" {
		t.Fatalf("éléments relus : %v %v", lu.Err, lu.Pack.Elements())
	}
	trop := []string{}
	for i := range pack.ElementsMax + 1 {
		trop = append(trop, fmt.Sprintf(`{"type":"voie","nom":"V%d"}`, i))
	}
	glisser(t, s, "", trop...)
	if lu := s.Pack(); lu.Err == nil || lu.Regles != nil {
		t.Fatal("plus d'éléments que le plafond")
	}
}

// Des caractères invisibles rangés par une version plus ancienne partent à l'échange, et les deux côtés
// finissent pareils ; à la restauration aussi.
func TestInvisiblesNettoyes(t *testing.T) {
	l := liaisonPack(t, avecEtats(""))
	glisser(t, l.copie, strings.Replace(brutPack(t, l.copie), `"titre":"Essai"`, `"titre":"Es\u202esai"`, 1), `{"type":"voie","nom":"Voie\u200b du gué"}`)
	if p := l.copie.Pack(); p.Err != nil || p.Pack.Titre != "Essai" {
		t.Fatalf("relecture : %v", p.Err)
	}
	rep := l.echanger()
	if len(rep.Conflits) > 0 {
		t.Fatalf("échange refusé : %+v", rep.Conflits)
	}
	l.echanger()
	l.memes()
	if x, err := l.copie.Exporter(); err != nil {
		t.Fatal(err)
	} else if err := l.serveur.Restaurer(x, "test"); err != nil {
		t.Fatal(err)
	}
	for nom, s := range map[string]*Store{"serveur": l.serveur} {
		v := brutPack(t, s) + toJSONElements(s)
		if strings.ContainsAny(v, "\u202e\u200b") || strings.Contains(v, `\u20`) || !strings.Contains(v, "Voie du gué") {
			t.Errorf("%s : %.200s", nom, v)
		}
	}
}

// Deux noms que seul un caractère invisible distinguait : la bibliothèque reste lisible.
func TestInvisiblesDoublon(t *testing.T) {
	s := ouvrir(t)
	if _, err := s.ImporterPack(lirePack(t, avecEtats("")), false, "test"); err != nil {
		t.Fatal(err)
	}
	glisser(t, s, "", `{"type":"voie","nom":"Voie\u200b du gué"}`, `{"type":"voie","nom":"Voie du gué"}`, `{"type":"voie","nom":"Voie du\u200b gué"}`)
	lu := s.Pack()
	if lu.Err != nil || lu.Regles == nil {
		t.Fatal(lu.Err)
	}
	noms := []string{}
	for _, e := range lu.Pack.Elements() {
		noms = append(noms, e.Nom)
	}
	if strings.Join(noms, ", ") != "Voie du gué, Voie du gué (2), Voie du gué (3)" {
		t.Fatalf("noms : %v", noms)
	}
}

func toJSONElements(s *Store) string {
	b, _ := json.Marshal(s.Pack().Pack.Elements())
	return string(b)
}

// Chaque pack fautif l'est pour ce qu'annonce son cas : une limite de nombre se dit comme telle.
func TestPacksFautifsRaison(t *testing.T) {
	for nom, attendu := range map[string]string{"trop de sortes de dés": "des : 30 entrées", "trop de symboles": "symboles : 30 entrées", "trop de types": "types_degats : ", "énumération": "ressources : 200 entrées"} {
		if _, err := pack.Lire([]byte(packFautif(t, fautifs()[nom]))); err == nil || !strings.Contains(err.Error(), attendu) {
			t.Errorf("%s : %v", nom, err)
		}
	}
}

func exemple(nom string, genre any) map[string]any {
	return map[string]any{"nom": nom, "genre": genre, "origine": "livre", "attendu": map[string]any{"total": 1}}
}
