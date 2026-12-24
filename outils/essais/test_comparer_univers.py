"""Tests de comparer_univers.py, sur un univers et des règles entièrement inventés.

    python3 -I -m unittest discover -s outils/essais -p 'test_*.py'

Les tests de bout en bout compilent la 1.7.1 (tag v1.7.1) et l'arbre courant : ils sont sautés sans `go`
ou sans `git`.
"""

import contextlib
import copy
import io
import json
import shutil
import sqlite3
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ICI = Path(__file__).resolve().parent
sys.path.insert(0, str(ICI.parent))
sys.path.insert(0, str(ICI))

import comparer_univers as cu  # noqa: E402
import convertir_pack as cp  # noqa: E402
import test_convertir_pack as tc  # noqa: E402


class Projections(unittest.TestCase):
    def test_feuille_avant_somme_les_bonus(self):
        f = {"defense": 12, "init": 10, "crit": 19, "rd": 1, "pv": 20, "pm_max": 4, "pc_max": 2, "pr_max": 3,
             "pv_actuel": 8, "pm": 3, "pc": 1, "pr": 0, "valeurs": {"FOR": 13}, "carac": {"FOR": 1},
             "effets": {"bonus": {"pv": 3, "rd": 1, "FOR": 2, "att_C": 1}, "base": {"att_C": 3, "att_D": 2}},
             "attaques": [{"nom": "Gaule", "type": "C", "bonus": 4, "dm_total": "1d6+1"}, {"nom": "Gaule", "type": "C", "bonus": 2},
                          {"nom": "Lueur", "type": "M", "bonus": 0}]}
        p = cu.feuille_avant(f)
        self.assertEqual((p["pv_max"], p["rd"], p["pm_max"], p["tot.FOR"], p["mod.FOR"]), (23, 2, 4, 15, 1))
        self.assertEqual(p["att_C"], 4)
        self.assertEqual(p["att_D"], 2)
        self.assertNotIn("att_M", p)  # sans caractéristique de magie
        self.assertEqual(p["att.Gaule.dm"], "1d6+1")
        self.assertEqual(p["att.Gaule#2.bonus"], 2)
        self.assertNotIn("att.Lueur.bonus", p)  # attaque magique d'une feuille sans magie
        self.assertEqual(p["val.DEX"], cu.ABSENT)

    def test_feuille_apres_renomme_les_cles_du_pack(self):
        f = {"crit": 19, "carac": {"for": 13}, "champs": {"carac_magie": "sag"},
             "valeurs": {"v.defense": 12, "v.initiative": 10, "champ.rd": 2, "ressource.pv.max": 23, "mod.for": 1, "carac.for": 15,
                         "v.att_contact": 4},
             "ressources": {"pv": {"actuel": 8, "max": 20}, "pm": {"actuel": 3, "max": 4}},
             "attaques": [{"nom": "Lueur", "type": "magie", "bonus": 5}]}
        p = cu.feuille_apres(f)
        self.assertEqual((p["def"], p["init"], p["rd"], p["pv_max"], p["pv_actuel"], p["pm"]), (12, 10, 2, 23, 8, 3))
        self.assertEqual((p["val.FOR"], p["mod.FOR"], p["tot.FOR"], p["att_C"]), (13, 1, 15, 4))
        self.assertEqual((p["att.Lueur.type"], p["att.Lueur.bonus"]), ("M", 5))
        self.assertEqual(p["pc"], cu.ABSENT)

    def test_monstres(self):
        avant = cu.monstre_avant({"nom": "B", "pv": 9, "defense": 12, "init": 10, "rd": 0, "crit": 20,
                                  "carac": {"FOR": 2, "DEX": 0, "CON": 0, "INT": 0, "SAG": 0, "CHA": 0}, "superieures": ["FOR"],
                                  "attaques": [{"nom": "Croc", "type": "C", "bonus": 3, "dm": "1d4"}]})
        apres = cu.monstre_apres({"nom": "B", "pv": 9, "crit": 20, "valeurs": {"v.defense": 12, "v.initiative": 10, "champ.rd": 0, "mod.for": 2, "mod.dex": 0,
                                                          "mod.con": 0, "mod.int": 0, "mod.sag": 0, "mod.cha": 0},
                                  "superieures": ["for"], "attaques": [{"nom": "Croc", "type": "contact", "bonus": 3, "dm": "1d4"}]})
        self.assertEqual(avant, apres)  
        apres["mod.DEX"] = 1
        self.assertNotEqual(avant, apres)

    def test_critique_au_maximum(self):
        self.assertEqual([20, 20, 19, cu.ABSENT], [cu.critique(x) for x in ({"crit": 0}, {"crit": 20}, {"crit": 19}, {})])

    def test_nouveautes_du_format(self):
        self.assertEqual(cu.nouveautes({"resistances": [], "attaques": [{"nom": "Croc", "type_degats": "", "parts": []}]}), {})
        p = cu.nouveautes({"resistances": [{"type": "sel"}], "attaques": [{"nom": "Croc", "zone": {}, "type_degats": "sel"}]})
        self.assertEqual(sorted(p), ["att.Croc.type_degats", "resistances"])
        self.assertEqual({x["classe"] for x in cu.classer("monstre x", {"pv": 1}, {"pv": 1, **p}, {"pv": 1, **p})}, {"defaut"})

    def test_pieces_et_pot(self):
        self.assertEqual(cu.pieces({"po": 3, "pa": 0}), cu.pieces({"po": 3}))
        pot = {"pieces": {"po": 4, "pc": 1}, "objets": [{"nom": "Corde", "quantite": 2}], "historique": [{"id": 7, "pieces": {"pa": 5}}]}
        self.assertEqual(cu.pot_projeter(pot), {"pieces.po": 4, "pieces.pc": 1, "objets": 2, "historique.7.pa": 5})

    def test_harmoniser_att(self):
        self.assertEqual(cu.harmoniser_att({"def": 1}, {"def": 1, "att_C": 3, "att_M": 2}), {"def": 1})
        self.assertEqual(cu.harmoniser_att({"att_C": 3}, {"att_C": 3, "att_M": 2}), {"att_C": 3})

    def test_egal(self):
        self.assertTrue(cu.egal(4, 4.0))
        self.assertFalse(cu.egal(0, cu.ABSENT))
        self.assertFalse(cu.egal(0, False))
        self.assertTrue(cu.egal("1d6", "1d6"))


class Classement(unittest.TestCase):
    def test_identique(self):
        p = {"def": 10, "pv_max": 20}
        self.assertEqual(cu.classer("PJ x", p, dict(p), dict(p)), [])

    def test_defaut_quand_la_conversion_seule_change(self):
        e = cu.classer("PJ x", {"def": 10}, {"def": 10}, {"def": 11})
        self.assertEqual([(x["chiffre"], x["classe"]) for x in e], [("def", "defaut")])
        self.assertEqual((e[0]["v171"], e[0]["R"], e[0]["U"]), (10, 10, 11))

    def test_regles_quand_seul_le_fichier_change(self):
        e = cu.classer("PJ x", {"def": 10, "rd": 1}, {"def": 12, "rd": 1}, {"def": 10, "rd": 1})
        self.assertEqual([(x["chiffre"], x["classe"]) for x in e], [("def", "regles")])

    def test_defaut_si_u_differe_meme_si_r_aussi(self):
        e = cu.classer("PJ x", {"def": 10}, {"def": 12}, {"def": 11})
        self.assertEqual(e[0]["classe"], "defaut")

    def test_chiffre_d_un_seul_cote_est_un_ecart(self):
        e = cu.classer("PJ x", {"def": 10}, {"def": 10, "pm": 3}, {"def": 10, "pm": 3})
        self.assertEqual([(x["chiffre"], x["classe"], x["v171"]) for x in e], [("pm", "defaut", cu.ABSENT)])
        e = cu.classer("PJ x", {"def": 10, "pm": 3}, {"def": 10, "pm": 3}, {"def": 10})
        self.assertEqual([(x["chiffre"], x["classe"], x["U"]) for x in e], [("pm", "defaut", cu.ABSENT)])

    def test_element_manquant(self):
        e = cu.classer("PJ x", {"def": 10}, {"def": 10}, None)
        self.assertEqual([(x["chiffre"], x["classe"], x["U"]) for x in e], [("def", "defaut", "(élément absent)")])

    def test_rapprocher_par_id_puis_par_nom(self):
        avant = {1: {"nom": "A"}, 2: {"nom": "B"}, 3: {"nom": "C"}, 4: {"nom": "C"}}
        apres = {1: {"nom": "autre"}, 20: {"nom": "B"}, 30: {"nom": "C"}, 40: {"nom": "C"}}
        r = cu.rapprocher(avant, apres)
        self.assertIs(r[1], apres[1])
        self.assertIs(r[2], apres[20])
        self.assertIsNone(r[3])  # deux homonymes : pas de rapprochement par le nom
        self.assertIsNone(r[4])


class Usage(unittest.TestCase):
    def appeler(self, *args):
        sortie, erreur = io.StringIO(), io.StringIO()
        with contextlib.redirect_stdout(sortie), contextlib.redirect_stderr(erreur):
            try:
                code = cu.main(list(args))
            except SystemExit as e:
                code = e.code
        return code, sortie.getvalue(), erreur.getvalue()

    def test_dossier_introuvable(self):
        self.assertEqual(self.appeler("/inexistant/xyz")[0], 2)

    def test_dossier_sans_univers(self):
        with tempfile.TemporaryDirectory() as d:
            self.assertEqual(self.appeler(d)[0], 2)

    def test_fichier_donne_introuvable(self):
        with tempfile.TemporaryDirectory() as d:
            self.assertEqual(self.appeler(d, "--regles", d + "/absent.json")[0], 2)

    def test_univers_hors_format_ignore_sans_binaire(self):
        with tempfile.TemporaryDirectory() as d:
            u = Path(d) / "neuf.cofdm"
            tc.fabriquer(u, version_donnees="10", version_modele="18")
            avant = cu.empreinte(u)
            r = cu.comparer_un(u, Path(d) / "travail", {"regles": None, "profils": None, "v171": "x", "branche": "x"})
            self.assertEqual(r["statut"], "ignore")
            self.assertIn("1.7.1", r["raison"])
            self.assertEqual(cu.empreinte(u), avant)

    def test_combat_en_cours_non_converti(self):
        with tempfile.TemporaryDirectory() as d:
            u = Path(d) / "combat.cofdm"
            tc.fabriquer(u)
            db = sqlite3.connect(u)
            db.execute("UPDATE documents SET data=? WHERE coll='combats'", (json.dumps({**tc.COMBAT, "termine": False}),))
            db.commit()
            db.close()
            r = cu.comparer_un(u, Path(d) / "travail", {"regles": None, "profils": None, "v171": "x", "branche": "x"})
            self.assertEqual(r["statut"], "non_converti")
            self.assertIn("en cours", r["raison"])


# ---------------------------------------------------------------- bout en bout

OUTILLE = bool(shutil.which("go") and shutil.which("git")) and subprocess.run(
    ["git", "-C", str(Path(__file__).resolve().parents[2]), "rev-parse", "-q", "--verify", "v1.7.1^{commit}"],
    capture_output=True).returncode == 0
REGLES = copy.deepcopy(tc.UNIVERS_REGLES)
REGLES["personnage"]["emplacements"] = [{"cle": "main", "nom": "Main"}]
IDA = copy.deepcopy(tc.FEUILLE)
IDA["voies"][0]["capacites"] = ["Nœud", "Lien", "", ""]
IDA["valeurs"] = {"FOR": 13, "DEX": 12, "CON": 11, "INT": 10, "SAG": 15, "CHA": 9}
IDA["inventaire"][0]["emplacement"] = "main"
BOB = {"pv": 14, "pv_actuel": 10, "pm_max": 0, "valeurs": {"FOR": 16, "DEX": 8, "CON": 14, "INT": 10, "SAG": 10, "CHA": 12},
       "pc": 1, "pc_max": 2, "pr": 2, "pr_max": 4, "att_divers": {"C": 1, "D": 0, "M": 0},
       "attaques": [{"nom": "Masse", "type": "C", "dm": "1d8"}, {"nom": "Étincelle", "type": "M", "dm": "1d4"}],
       "equipement": "- 3 torches", "armure": {"nom": "", "bonus": 2}, "bouclier": {"nom": "", "bonus": 1}}
GOBELIN = {"nom": "Rôdeur des tourbes", "pv": 4, "attaques": [{"nom": "Lame", "type": "C", "bonus": 2, "dm": "1d4"}]}
BUTIN = {"pieces": {"po": 30, "pa": 0, "pc": 4}, "objets": [{"nom": "Torche", "quantite": 3}]}
POT = {"campagne": 3, "pieces": {"po": 11, "pa": 2, "pc": 0}, "objets": [{"id": 1, "nom": "Corde", "quantite": 2}], "propositions": [],
       "historique": [{"id": 2, "genre": "entree", "le": 1, "par": "MJ", "pieces": {"po": 11, "pa": 2, "pc": 0}}], "suivant": 2}
FICHIER_REGLES = copy.deepcopy(REGLES)
FICHIER_REGLES["personnage"]["defense_base"] = 12  # la DEF de base de l'univers est 9


@unittest.skipUnless(OUTILLE, "go, git et le tag v1.7.1 requis")
class BoutEnBout(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.racine = Path(tempfile.mkdtemp(prefix="test_comparer_"))
        cls.addClassCleanup(shutil.rmtree, cls.racine, True)
        (cls.racine / "bin").mkdir()
        cls.v171 = cu.compiler_v171(cls.racine / "bin")
        cls.branche = cu.compiler(cu.RACINE, cls.racine / "bin" / "branche")

    def univers_vide(self, chemin):
        """Un vrai univers 1.7.1 vide : la 1.7.1 le crée, puis le test le remplit avec des données inventées."""
        with cu.serveur(self.v171, chemin, self.racine / f"vide{chemin.stem}"):
            pass

    def fabriquer(self, dossier):
        chemin = Path(dossier) / "monde.cofdm"
        self.univers_vide(chemin)
        db = sqlite3.connect(chemin)
        db.execute("INSERT OR REPLACE INTO meta VALUES ('regles', ?)", (json.dumps(REGLES),))
        for i, (nom, niveau, f) in enumerate([("Ida", 2, IDA), ("Bob", 3, BOB)], 1):
            db.execute("INSERT INTO entites (id, type, nom, cle_nom, data, cree, modifie) VALUES (?,?,?,?,?,1,1)",
                       (i, "pj", nom, nom.lower(), json.dumps({"niveau": niveau})))
            db.execute("INSERT INTO feuilles VALUES (?,?,1)", (i, json.dumps(f)))
        for i, typ, nom, data in ((3, "campagne", "Les tourbes", {}), (4, "rencontre", "Au gué", {"butin_chiffre": BUTIN})):
            db.execute("INSERT INTO entites (id, type, nom, cle_nom, data, cree, modifie) VALUES (?,?,?,?,?,1,1)",
                       (i, typ, nom, nom.lower(), json.dumps(data)))
        i = tc.PLAGE
        for coll, liste in (("profils", tc.PROFILS), ("peuples", tc.PEUPLES), ("voies", tc.VOIES),
                            ("monstres", [tc.MONSTRE, GOBELIN]), ("pots", [POT])):
            for x in liste:
                i += 1
                db.execute("INSERT INTO documents VALUES (?,?,?,1,1)", (i, coll, json.dumps(x)))
        db.commit()
        db.close()
        return chemin

    def lancer(self, dossier, *plus):
        sortie, erreur = io.StringIO(), io.StringIO()
        rapport = self.racine / "rapport"
        shutil.rmtree(rapport, ignore_errors=True)
        with contextlib.redirect_stdout(sortie), contextlib.redirect_stderr(erreur):
            code = cu.main([str(dossier), "--v171", str(self.v171), "--branche", str(self.branche), "--sortie", str(rapport), *plus])
        return code, sortie.getvalue(), json.loads((rapport / "rapport.json").read_text("utf-8"))

    def test_conversion_sans_defaut_puis_ecart_du_aux_regles(self):
        with tempfile.TemporaryDirectory() as d:
            monde = self.fabriquer(d)
            ancien = Path(d) / "ancien.cofdm"
            tc.fabriquer(ancien, version_donnees="10", version_modele="18")
            avant, avant_ancien = cu.empreinte(monde), cu.empreinte(ancien)
            contenu = sorted(p.name for p in Path(d).iterdir())

            code, texte, rapport = self.lancer(d)
            par_nom = {r["univers"]: r for r in rapport}
            self.assertEqual(par_nom["ancien.cofdm"]["statut"], "ignore", texte)
            r = par_nom["monde.cofdm"]
            self.assertEqual(r["statut"], "compare", r)
            self.assertEqual((r["feuilles"], r["monstres"], r["pots"]), (2, 2, 1))
            self.assertGreaterEqual(r["butins"], 1)
            self.assertEqual(r["defauts"], [], texte)
            self.assertEqual(r["regles"], [])
            self.assertEqual(code, 0, texte)

            # les montants sont bien lus, pas seulement égaux parce que vides
            copie = Path(d + ".copie") / monde.name
            copie.parent.mkdir()
            self.addCleanup(shutil.rmtree, copie.parent, True)
            shutil.copyfile(monde, copie)
            with cu.serveur(self.v171, copie, copie.parent / "s") as base:
                lu = cu.lire_univers_ouvert(base, True)
            self.assertEqual({3: "bourse.po", 7: "bourse.pc"}, {v: k for k, v in lu["pj"][1]["chiffres"].items() if k.startswith("bourse")})
            self.assertEqual((30, 3), tuple(lu["butins"][4]["chiffres"][f"butin_chiffre.{k}"] for k in ("po", "objets")))
            self.assertEqual((11, 2, 2), tuple(lu["pots"][3]["chiffres"][k] for k in ("pieces.po", "pieces.pa", "objets")))

            fichier = Path(d + ".regles.json")
            self.addCleanup(fichier.unlink, True)
            fichier.write_text(json.dumps(FICHIER_REGLES), encoding="utf-8")
            code, texte, rapport = self.lancer(d, "--regles", str(fichier))
            r = {x["univers"]: x for x in rapport}["monde.cofdm"]
            self.assertEqual(r["defauts"], [], texte)
            self.assertEqual(code, 0)
            self.assertTrue(r["regles"], texte)
            self.assertEqual({e["chiffre"] for e in r["regles"]} & {"def"}, {"def"})
            for e in r["regles"]:
                self.assertEqual(e["classe"], "regles")
                self.assertNotEqual(e["R"], e["v171"])
                self.assertEqual(e["U"], e["v171"])
                self.assertTrue(any("fichier de règles" in s for s in e["provenances"]), e)
            defense = [e for e in r["regles"] if e["chiffre"] == "def" and e["element"].startswith("PJ Ida")][0]
            self.assertEqual(defense["R"] - defense["v171"], 3)  # 12 au lieu de 9

            # l'original n'est ni ouvert en écriture ni modifié ; rien n'est écrit dans le dossier
            self.assertEqual((cu.empreinte(monde), cu.empreinte(ancien)), (avant, avant_ancien))
            self.assertEqual(sorted(p.name for p in Path(d).iterdir()), contenu)


if __name__ == "__main__":
    unittest.main()
