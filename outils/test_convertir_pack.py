"""Tests de convertir_pack.py, sur un univers et des règles entièrement inventés.

    python3 -m unittest discover -s outils -p 'test_convertir_pack.py'
"""

import hashlib
import json
import sqlite3
import tempfile
import unittest
from pathlib import Path

import convertir_pack as cp

UNIVERS_REGLES = {
    "format": "cof-dm-regles", "version": 1, "titre": "Brumes (inventé)",
    "listes": {"peuples": ["Vasard", "Sans fiche"], "profils": ["Tisseur"]},
    "personnage": {
        "valeur_min": 2, "valeur_max": 24, "des_de_vie": ["d6", "d8"], "de_de_vie": "d8",
        "caracs_magie": ["SAG"], "carac_magie": "SAG", "defense_base": 9, "degats": {"C": "FOR"},
        "pc_max": 2, "pr_max": 4, "rang_max": 4, "origines_voie": ["profil", "rare"],
        "repos": [{"cle": "halte", "libelle": "Halte", "cout_pr": 1, "pv": ["dv", "con"]},
                  {"cle": "grand-somme", "libelle": "Somme", "pv_max": True, "nouveau_jour": True}],
        "montee": {"pv": ["dv", "con"], "pv_fixe": 1, "pv_min": 2, "points": 3, "couts": [1, 1, 2],
                   "couts_origine": {"rare": [2]}, "niveau_min": [0, 0, 4], "report": True,
                   "pm": [{"profils": ["Tisseur", "Passeur"], "gain": 2}],
                   "etapes": [{"cle": "don", "libelle": "Don", "niveaux": [4]}]},
    },
    "combat": {"de": 20, "echec_naturel": 1, "critique_dm": 3, "chance": 6, "budget_actions": True,
               "etats": [{"nom": "Ébloui", "att": -4, "att_distance": -9, "def": -3},
                         {"nom": "Fourbu", "de": 12, "fin": "tour", "action": "A"}]},
}

# Le fichier fait foi : l'univers ne donne que « degats » (absent) et « repos » (null).
FICHIER_REGLES = {
    "format": "cof-dm-regles", "version": 1, "titre": "Fichier (inventé)",
    "listes": {"peuples": ["Vasard", "Autre"], "tailles": ["menu", "très grand"], "peuples_pnj": ["Vasard"],
               "profils": []},
    "personnage": {**{k: v for k, v in UNIVERS_REGLES["personnage"].items() if k != "degats"},
                   "defense_base": 11, "pc_max": 0, "de_de_vie": "", "repos": None},
    "combat": {**UNIVERS_REGLES["combat"], "chance": 8},
    "creature": {
        "archetypes": [{"cle": "vif", "description": "Rapide."}],
        "table": {"menu": {"unique": {"nc": 0.5, "FOR": -2, "DEX": 3, "CON": -1, "dexSup": True, "def": 14,
                                      "pv": 5, "init": 16, "att": 2, "dm": "1d3"}},
                  "très grand": {"vif": {"nc": 5, "FOR": 4, "DEX": 2, "CON": 4, "def": 16, "pv": 45,
                                         "init": 13, "att": 9, "dm": "2d4-1"}}},
        "boss": [{"cle": "meneur", "libelle": "Meneur", "att": 1, "dm": 2, "dmDes": 1, "def": 1, "pv": 9}],
        # « a-z » passe avant « a1 » : une fois les tirets remplacés, l'ordre s'inverserait
        "voies": [{"cle": "a1", "nom": "Un", "rangs": ["x", "y"], "rd": [1, 3]},
                  {"cle": "a-z", "nom": "Zed", "rangs": ["z"], "init": [2], "choix": True, "sup": ["FOR"]}],
        "mots_cles": {"INT": [{"nom": "obtus", "valeur": -3}]},
        "armes": [{"cle": "lance", "libelle": "Lance", "de": "1d8"}], "tailles_sans_arme": ["menu"],
        "nc_par_rang_boss": 1.5, "nc_par_rang_voie": 0.5, "nc_par_rang_voie_faible": 0.25, "nc_faible": 1,
        "nc_attaque_multiple": 1, "rangs_max_voie": 3, "voies_conseillees": 2,
        "textes": {"intro": "Bonjour.", "alerte_voies_nc": "Trop.", "capacite_attaque_multiple": "Deux fois."},
    },
    "rencontre": {"points": [{"nc": 1, "points": 5}], "conditions": [{"cle": "de-nuit", "libelle": "Nuit", "niveau": 1}],
                  "verdicts": [{"cle": "douce", "texte": "Douce"}]},
}

PROFILS = [{"ref": "p1", "nom": "Tisseur", "etiquette": "officielle", "dv": "d6", "carac_magie": "SAG",
            "armes": "Aiguille.", "voies": ["v1", "Voie absente"]}]
PEUPLES = [{"ref": "o1", "nom": "Vasard", "etiquette": "officielle", "caracs": "+2 DEX, −2 CON", "voies": []}]
VOIES = [{"ref": "v1", "nom": "Voie des nœuds", "etiquette": "officielle", "type": "profil", "profils": ["Tisseur"],
          "prerequis": "Savoir nouer.",
          "rangs": [{"nom": "Nœud", "texte": "…", "limitee": True,
                     "bonus": [{"cible": "att", "valeur": 1, "par_rang": True},
                               {"cible": "def", "valeur": -2, "niveau": True, "carac": "SAG"}],
                     "action": {"genre": "attaque", "attaque": "M", "cout_pm": 2, "etat": "Ébloui"},
                     "utilisations": {"fois": 1, "par": "repos:grand-somme"},
                     "effet": {"bonus": [{"cible": "dm_c", "valeur": 2}, {"cible": "arme_att", "valeur": 1}],
                               "duree": {"genre": "rounds", "rounds": 2}}},
                    {"nom": "Lien", "texte": "…"}, {}, {}, {}]}]

SCHEMA = """
CREATE TABLE meta (cle TEXT PRIMARY KEY, valeur TEXT);
CREATE TABLE documents (id INTEGER PRIMARY KEY AUTOINCREMENT, coll TEXT, data TEXT, cree REAL, modifie REAL);
CREATE TABLE entites (id INTEGER PRIMARY KEY, type TEXT, data TEXT, modifie REAL);
CREATE TABLE feuilles (entite INTEGER PRIMARY KEY, data TEXT, modifie REAL);
CREATE TABLE journal (id INTEGER PRIMARY KEY, quand REAL, action TEXT, entite INTEGER, nom TEXT, detail TEXT, auteur TEXT);
CREATE TABLE sync_etat (objet TEXT, cle TEXT, champ TEXT, valeur TEXT, seq INTEGER);
CREATE TABLE sync_conflits (id INTEGER PRIMARY KEY);
CREATE TABLE sync_recus (objet TEXT);
"""
PLAGE = 1 << 40
FEUILLE = {
    "voies": [{"nom": "Voie des nœuds", "origine": "profil", "rang": 1}], "notes": "à garder", "crit": 19,
    "valeurs": {"FOR": 13, "SAG": 15}, "carac": {"FOR": 1}, "dv": "d6", "pv": 21, "pv_actuel": 8, "rd": 1, "defense": 12, "init": 10,
    "def_divers": 2, "init_divers": 0, "att_divers": {"C": 0, "D": 1, "M": 0}, "carac_magie": "SAG",
    "pc": 1, "pc_max": 2, "pr": 0, "pr_max": 4, "pm": 3, "pm_max": 5, "bourse": {"po": 3, "pa": 0, "pc": 7},
    "attaques": [{"nom": "Gaule", "type": "C", "dm": "1d6"}, {"nom": "Lueur", "type": "M"}],
    "inventaire": [{"id": 1, "nom": "Fronde", "porte": True, "bonus": [{"cible": "att", "valeur": 1}, {"cible": "pv", "valeur": 3}],
                    "arme": {"type": "D", "dm": "1d4"},
                    "utilisation": {"effet": {"immediat": [{"cible": "pv", "formule": "1d4"}], "bonus": [{"cible": "DEX", "valeur": 1, "carac": "SAG"}],
                                              "duree": {"genre": "repos", "repos": "grand-somme"}},
                                    "conso": "charges", "charges": {"max": 2, "recharge": "repos:grand-somme"}}}],
    "effets_actifs": [{"id": 1, "origine": "Brume", "duree": {"genre": "combat"}, "bonus": [{"cible": "att", "valeur": -1}, {"cible": "arme_dm", "valeur": 2}]}],
    "utilisations": {"voie|1": {"par": "repos:grand-somme", "n": 1}},
    "usages": [{"id": 1, "nom": "Fiole", "pv": 4}],
    "niveaux": [{"niveau": 2, "quand": 5, "pv": 6, "jet": "d6[4] + 2", "pm": 2}]}
FEUILLE_AVANT_INVENTAIRE = {"pv": 9, "pv_actuel": None, "equipement": "- 3 torches\nCorde x2\n\nLanterne", "armure": {"nom": "", "bonus": 2},
                            "bouclier": {"nom": "", "bonus": 0}}
OBJET = {"resume": "Un anneau.", "equipement": {"bonus": [{"cible": "def", "valeur": 1}], "arme": {"type": "M", "dm": "1d4"}}}
MONSTRE = {"nom": "Bête", "pv": 9, "defense": 12, "init": 8, "rd": 2, "carac": {"FOR": 2, "DEX": -1}, "superieures": ["FOR"], "attaques": [{"nom": "Croc", "type": "C"}]}
COMBAT = {"nom": "Halte", "termine": True, "recap": {"issue": "victoire"}, "resultat": {"nat": 3},
          "evts": [{"t": "atk", "v": "miss", "nat": 1}, {"t": "atk", "v": "miss", "nat": 4}],
          "cbts": {"a": {"nom": "Ida", "sag": 12, "defense": 13, "init": 9, "rd": 1, "pc": 2, "pm": 3, "pmMax": 5, "carac": {"FOR": 1}, "attaques": [{"type": "D"}],
                                         "actives": [{"cle": "x", "action": {"attaque": "M", "cout_pm": 2, "etat": "Ébloui"}}],
                                         "effets": [{"id": 1, "bonus": [{"cible": "def", "valeur": 1}]}]}}}


def fabriquer(chemin, **metas):
    db = sqlite3.connect(chemin)
    db.executescript(SCHEMA)
    base = {"version_donnees": "7", "version_modele": "15", "univers_id": "abc", "replique": "1",
            "regles": json.dumps(UNIVERS_REGLES), "sync_curseur": "9", "sync_envoye": "1", "sync_seq": "2", **metas}
    db.executemany("INSERT INTO meta VALUES (?,?)", base.items())
    i = PLAGE
    for coll, liste in (("profils", PROFILS), ("peuples", PEUPLES), ("voies", VOIES), ("monstres", [MONSTRE]), ("combats", [COMBAT])):
        for x in liste:
            i += 1
            db.execute("INSERT INTO documents VALUES (?,?,?,1,1)", (i, coll, json.dumps(x)))
    db.executemany("INSERT INTO feuilles VALUES (?,?,1)", [(1, json.dumps(FEUILLE)), (2, json.dumps(FEUILLE_AVANT_INVENTAIRE))])
    db.executemany("INSERT INTO entites VALUES (?,?,?,1)", [(1, "pj", json.dumps({"niveau": 2})), (3, "objet", json.dumps(OBJET))])
    db.execute("INSERT INTO sync_etat VALUES ('entite','1','nom','\"x\"',2)")
    db.commit()
    db.close()


def empreinte(chemin):
    return hashlib.sha256(Path(chemin).read_bytes()).hexdigest()


class Conversion(unittest.TestCase):
    def setUp(self):
        self.dossier = tempfile.TemporaryDirectory()
        self.addCleanup(self.dossier.cleanup)
        d = Path(self.dossier.name)
        self.univers, self.regles, self.sortie = d / "monde.cofdm", d / "regles.json", d / "sortie"
        fabriquer(self.univers)
        self.regles.write_text(json.dumps(FICHIER_REGLES), encoding="utf-8-sig")

    def convertir(self):
        rapport = cp.convertir(self.univers, self.sortie, self.regles)
        pack = json.loads((self.sortie / "pack.json").read_text(encoding="utf-8"))
        db = sqlite3.connect(self.sortie / "monde.cofdm")
        self.addCleanup(db.close)
        return rapport, pack, db

    def test_entrees_intactes_et_sorties_jamais_ecrasees(self):
        avant = empreinte(self.univers), empreinte(self.regles)
        self.convertir()
        self.assertEqual(avant, (empreinte(self.univers), empreinte(self.regles)))
        apres = empreinte(self.sortie / "monde.cofdm")
        with self.assertRaises(cp.Impossible):
            cp.convertir(self.univers, self.sortie, self.regles)
        self.assertEqual(apres, empreinte(self.sortie / "monde.cofdm"))
        # le dossier de l'univers comme sortie : sa copie l'écraserait
        with self.assertRaises(cp.Impossible):
            cp.convertir(self.univers, self.univers.parent, self.regles)
        self.assertEqual(avant[0], empreinte(self.univers))

    def test_rangement_dans_l_univers(self):
        _, pack, db = self.convertir()
        metas = dict(db.execute("SELECT cle, valeur FROM meta"))
        self.assertNotIn("regles", metas)
        self.assertEqual(("11", "20", "abc"), (metas["version_donnees"], metas["version_modele"], metas["univers_id"]))
        range_ = json.loads(metas["pack"])
        self.assertNotIn("elements", range_["parcours"])
        self.assertEqual(range_["parcours"]["types"], pack["parcours"]["types"])
        docs = list(db.execute("SELECT id, coll, data FROM documents ORDER BY id"))
        self.assertEqual({"parcours", "monstres", "combats"}, {c for _, c, _ in docs})
        elements = [json.loads(d) for _, c, d in docs if c == "parcours"]
        self.assertEqual(len(elements), len(pack["parcours"]["elements"]))
        self.assertTrue(all(e["type"] and "id" not in e for e in elements))
        # les éléments repris gardent leur identifiant ; les nouveaux, eux, sont numérotés hors de l'ancienne copie
        self.assertEqual([PLAGE + 1, PLAGE + 2, PLAGE + 3], [i for i, c, _ in docs if c == "parcours" and i > PLAGE])

    def test_feuilles_sous_les_cles_du_pack(self):
        rapport, pack, db = self.convertir()
        f, avant = (json.loads(d) for (d,) in db.execute("SELECT data FROM feuilles ORDER BY entite"))
        self.assertEqual({"for": 13, "dex": 0, "con": 0, "int": 0, "sag": 15, "cha": 0}, f["carac"])
        self.assertEqual({"pv": {"actuel": 8, "max": 21}, "pm": {"actuel": 3, "max": 5}, "pc": {"actuel": 1, "max": 2},
                          "pr": {"actuel": 0, "max": 4}}, f["ressources"])
        self.assertEqual({"dv": "d6", "carac_magie": "sag", "rd": 1}, f["champs"])
        self.assertEqual({"defense": 2, "att_distance": 1}, f["divers"])
        self.assertEqual(FEUILLE["bourse"], f["bourse"])  # la bourse passe inchangée, sous les clés du pack
        self.assertEqual([("po", 100), ("pa", 10), ("pc", 1)], [(m["cle"], m["vaut"]) for m in pack["monnaies"]])
        self.assertEqual(["contact", "magie"], [a["type"] for a in f["attaques"]])
        self.assertEqual((19, "à garder", FEUILLE["voies"]), (f["crit"], f["notes"], f["voies"]))
        objet = f["inventaire"][0]
        self.assertEqual(["groupe.attaques", "ressource.pv.max"], [b["cible"] for b in objet["bonus"]])
        self.assertEqual("distance", objet["arme"]["type"])
        effet = objet["utilisation"]["effet"]
        self.assertEqual(([{"cible": "pv", "formule": "1d4"}], [{"cible": "carac.dex", "valeur": 1, "carac": "sag"}], "grand_somme"),
                         (effet["immediat"], effet["bonus"], effet["duree"]["repos"]))
        self.assertEqual("repos:grand_somme", objet["utilisation"]["charges"]["recharge"])
        self.assertEqual("repos:grand_somme", f["utilisations"]["voie|1"]["par"])
        self.assertEqual([{"cible": "groupe.attaques", "valeur": -1, "nom": "ATK", "vise": ["v.att_contact", "v.att_distance", "v.att_magie"]},
                          {"cible": "arme.degats", "valeur": 2, "nom": "DM de l'arme choisie"}], f["effets_actifs"][0]["bonus"])
        self.assertEqual({"pv": 4}, f["usages"][0]["change"])
        self.assertEqual([{"ressource": "pv", "valeur": 6, "jet": "d6[4] + 2"}, {"ressource": "pm", "valeur": 2}], f["niveaux"][0]["gains"])
        # rien ne reste sous un ancien nom
        for x in (f, avant):
            self.assertFalse(set(x) & {"valeurs", "pv", "pv_actuel", "pm", "pm_max", "pc", "pc_max", "pr", "pr_max", "dv", "rd", "defense",
                                       "init", "def_divers", "init_divers", "att_divers", "carac_magie", "armure", "bouclier", "equipement"})
        self.assertEqual([(1, "Armure", 1), (2, "torches", 3), (3, "Corde", 2), (4, "Lanterne", 1)],
                         [(o["id"], o["nom"], o["quantite"]) for o in avant["inventaire"]])
        self.assertEqual([{"cible": "v.defense", "valeur": 2}], avant["inventaire"][0]["bonus"])
        self.assertIsNone(avant["ressources"]["pv"]["actuel"])
        self.assertIn("2 feuilles sous les clés du pack", rapport.comptes)
        self.assertEqual([cp.GROUPE_ATTAQUES], pack["groupes"])

    def test_objets_monstres_et_combats(self):
        _, _, db = self.convertir()
        o = json.loads(db.execute("SELECT data FROM entites WHERE type='objet'").fetchone()[0])
        self.assertEqual({"bonus": [{"cible": "v.defense", "valeur": 1}], "arme": {"type": "magie", "dm": "1d4"}}, o["equipement"])
        m, c = (json.loads(db.execute("SELECT data FROM documents WHERE coll=?", (x,)).fetchone()[0]) for x in ("monstres", "combats"))
        self.assertEqual(({"v.defense": 12, "v.initiative": 8, "champ.rd": 2, "mod.for": 2, "mod.dex": -1}, ["for"], "contact", 9),
                         (m["valeurs"], m["superieures"], m["attaques"][0]["type"], m["pv"]))
        self.assertFalse({"defense", "init", "rd", "carac"} & set(m))
        ida = c["cbts"]["a"]
        self.assertEqual({"v.defense": 13, "v.initiative": 9, "champ.rd": 1, "carac.sag": 12, "mod.for": 1}, ida["valeurs"])
        self.assertEqual({"pc": {"actuel": 2, "max": 2}, "pm": {"actuel": 3, "max": 5}}, ida["ressources"])
        self.assertEqual({"attaque": "magie", "cout": {"pm": 2}, "etat": "Ébloui"}, ida["actives"][0]["action"])
        self.assertEqual("distance", ida["attaques"][0]["type"])
        self.assertFalse({"defense", "init", "rd", "carac", "sag", "pc", "pm", "pmMax"} & set(ida))
        # le bilan reste, le dernier jet non ; l'échec naturel est noté sur son coup
        self.assertEqual(({"issue": "victoire"}, None, "pv"), (c["recap"], c["resultat"], c["vie"]))
        self.assertEqual([True, None], [e.get("ec") for e in c["evts"]])
        self.assertEqual([{"cible": "v.defense", "valeur": 1, "nom": "DEF"}], ida["effets"][0]["bonus"])

    def test_combats_en_cours_tous_nommes_sans_rien_ecrire(self):
        db = sqlite3.connect(self.univers)
        for i, nom in enumerate(("Au gué", "Dans la tour")):
            db.execute("INSERT INTO documents VALUES (?,?,?,1,1)", (900 + i, "combats", json.dumps({"nom": nom, "round": 3})))
        db.commit()
        db.close()
        avant = empreinte(self.univers)
        with self.assertRaises(cp.Impossible) as e:
            self.convertir()
        self.assertIn("Au gué", str(e.exception))
        self.assertIn("Dans la tour", str(e.exception))
        self.assertNotIn("Halte", str(e.exception))
        self.assertFalse(self.sortie.exists())
        self.assertEqual(avant, empreinte(self.univers))

    def test_critique_sur_de_la_feuille(self):
        """Un « critique sur » de 20 devient 0 (le maximum du dé) ; les autres valeurs restent."""
        for avant, apres in ((20, 0), (19, 19), (0, 0)):
            f = cp.Feuilles(cp.Rapport())
            feuille = {"crit": avant, "valeurs": {}, "inventaire": [], "attaques": []}
            f.feuille(feuille)
            self.assertEqual(apres, feuille["crit"])

    def test_fichier_de_bestiaire(self):
        f = self.univers.with_name("monstres.json")
        f.write_text(json.dumps({"monstres": [MONSTRE, {"nom": "Ver"}]}), encoding="utf-8")
        cp.convertir(self.univers, self.sortie, self.regles, bestiaire=f)
        bete, ver = json.loads((self.sortie / "bestiaire.json").read_text(encoding="utf-8"))["monstres"]
        self.assertEqual(("contact", 12), (bete["attaques"][0]["type"], bete["valeurs"]["v.defense"]))
        self.assertEqual((0, {"v.defense": 10, "v.initiative": 10, "champ.rd": 0}), (ver["crit"], ver["valeurs"]))

    def test_liaison_retiree(self):
        rapport, _, db = self.convertir()
        cles = {c for (c,) in db.execute("SELECT cle FROM meta")}
        self.assertFalse(cles & {"replique", "sync_curseur", "sync_envoye", "sync_seq", "sync_repliques"})
        self.assertEqual(0, db.execute("SELECT COUNT(*) FROM sync_etat").fetchone()[0])
        self.assertTrue(any("n'avaient pas été envoyés" in n for n in rapport.notes))

    def test_le_fichier_fait_foi(self):
        rapport, pack, _ = self.convertir()
        self.assertEqual("Fichier (inventé)", pack["titre"])
        self.assertEqual("11 + mod.dex", pack["derivees"][0]["formule"])
        champs = {c["cle"]: c for c in pack["champs"]}
        self.assertNotIn("defaut", champs["dv"])  # chaîne vide du fichier : une valeur
        self.assertNotIn("defaut", next(r for r in pack["ressources"] if r["cle"] == "pc"))  # 0 aussi
        self.assertEqual(("8", "!reussi"), tuple(pack["jets"][0]["depenses"][0][k] for k in ("valeur", "si")))
        test = pack["jets"][1]
        self.assertEqual(("test", "8", "!reussi"), (test["cle"], test["depenses"][0]["valeur"], test["depenses"][0]["si"]))
        self.assertEqual(["nat == 1", "faces == 20 && nat == 20", "reussi", "true"], [p["si"] for p in test["paliers"]])
        self.assertFalse(any("degats" in p for p in test["paliers"]))
        self.assertEqual({"cible.v.defense"}, {a["contre"] for a in pack["attaques"]})
        self.assertEqual((["pm", "pc"], ["pm"]), (pack["combat"]["ressources"], pack["combat"]["afficheur"]))
        # absent (degats) et null (repos) : pris à l'univers
        self.assertEqual("mod.for", pack["attaques"][0]["degats_plus"])
        self.assertEqual(["halte", "grand_somme"], [r["cle"] for r in pack["repos"]])
        sources = "\n".join(rapport.sources)
        self.assertIn("personnage.degats : univers (absent du fichier)", sources)
        self.assertIn("personnage.repos : univers (absent du fichier)", sources)
        self.assertIn("personnage.defense_base : fichier ; l'univers avait autre chose, laissé : 9", sources)
        self.assertIn("personnage.pc_max : fichier ; l'univers avait autre chose, laissé : 2", sources)
        self.assertIn("combat.chance : fichier", sources)
        self.assertNotIn("personnage.niveau_min", sources)

    def test_listes_du_fichier_et_noms_propres_de_l_univers(self):
        rapport, pack, _ = self.convertir()
        types = {(e["type"], e["nom"]) for e in pack["parcours"]["elements"]}
        for nom in ("Vasard", "Autre", "Sans fiche"):
            self.assertIn(("origine", nom), types)
        self.assertIn("liste « peuples » : fichier de règles (2) ; ajoutés depuis l'univers (1) : Sans fiche",
                      rapport.sources)
        # liste vide du fichier : une valeur, à laquelle s'ajoutent les noms de l'univers
        self.assertIn("liste « profils » : fichier de règles (0) ; ajoutés depuis l'univers (1) : Tisseur",
                      rapport.sources)
        self.assertEqual({"peuples_pnj": ["Vasard"]}, pack["listes"])

    def test_sans_fichier_de_regles_l_univers_seul(self):
        rapport = cp.convertir(self.univers, self.sortie)
        pack = json.loads((self.sortie / "pack.json").read_text(encoding="utf-8"))
        self.assertEqual("Brumes (inventé)", pack["titre"])
        self.assertEqual("9 + mod.dex", pack["derivees"][0]["formule"])
        self.assertNotIn("creatures", pack)
        self.assertNotIn("rencontre", pack)
        self.assertIn("partie « personnage » : univers", rapport.sources)

    def test_parcours_et_capacites(self):
        rapport, pack, _ = self.convertir()
        par_nom = {e["nom"]: e for e in pack["parcours"]["elements"]}
        types = {t["cle"]: t for t in pack["parcours"]["types"]}
        self.assertEqual(["profil", "rare", "metier", "origine"], list(types))
        self.assertTrue(types["rare"]["origine"])
        tisseur = par_nom["Tisseur"]
        self.assertEqual({"dv": "d6", "carac_magie": "sag", "gain_pm": 2}, tisseur["champs"])
        self.assertEqual(["profil:v1", "profil:Voie absente"], tisseur["liens"])
        self.assertEqual({"gain_pm": 2}, par_nom["Passeur"]["champs"])  # cité par les seuls gains de PM
        self.assertEqual({"dex": 2, "con": -2}, par_nom["Vasard"]["modificateurs"])
        voie = par_nom["Voie des nœuds"]
        self.assertEqual(["metier:Tisseur"], voie["liens"])
        self.assertEqual(4, len(voie["rangs"]))  # rang_max : le cinquième, vide, est retiré
        rang = voie["rangs"][0]
        self.assertEqual(["groupe.attaques", "v.defense"], [b["cible"] for b in rang["bonus"]])
        self.assertEqual("-2 + niveau + mod.sag", rang["bonus"][1]["valeur"])
        self.assertEqual({"genre": "attaque", "attaque": "magie", "cout": {"pm": 2}, "etat": "ebloui"}, rang["action"])
        self.assertEqual("repos:grand_somme", rang["utilisations"]["par"])
        self.assertEqual(["degats.contact", "arme.attaque"], [b["cible"] for b in rang["effet"]["bonus"]])
        self.assertTrue(any("voie absente" in x for x in rapport.pertes))

    def test_progression_repos_et_combat(self):
        _, pack, _ = self.convertir()
        p = pack["progression"]
        self.assertEqual("origine == \"rare\" ? (2) : (rang <= 2 ? 1 : 2)", p["cout_rang"])
        self.assertEqual("niveau >= (rang <= 2 ? 0 : rang <= 3 ? 4 : 0)", p["rang_permis"])
        self.assertEqual({"cible": "ressource.pv.max", "formule": "de_saisi + mod.con + 1", "de": "champ.dv", "min": 2},
                         p["gains"][0])
        self.assertEqual(["halte", "grand_somme"], [r["cle"] for r in pack["repos"]])
        self.assertEqual({"pv": "de_lance + mod.con"}, pack["repos"][0]["rend"])
        # COF n'a ni type de dégâts ni mode de résistance : les listes sont écrites vides
        self.assertEqual(([], []), (pack["combat"]["types_degats"], pack["combat"]["modes_degats"]))
        ebloui, fourbu = pack["combat"]["etats"]
        self.assertEqual({"v.att_contact": "-4", "v.att_magie": "-4", "v.att_distance": "-9", "v.defense": "-3"},
                         {b["cible"]: b["valeur"] for b in ebloui["bonus"]})
        self.assertEqual(({"attaque": {"faces_max": 12}, "test": {"faces_max": 12}}, "attaque"), (fourbu["jets"], fourbu["action"]))

    def test_createur_de_creatures(self):
        _, pack, _ = self.convertir()
        c = pack["creatures"]
        self.assertEqual(["menu", "tres_grand"], [t["cle"] for t in c["tailles"]])
        self.assertEqual(["menu", "tres_grand_vif"], [m["cle"] for m in c["modeles"]])
        voies = {a["nom"]: a["cle"] for a in c["ajouts"] if a["groupe"] == "voie"}
        self.assertLess(voies["Zed"], voies["Un"])  # « a-z » avant « a1 », comme avant
        self.assertEqual("puissance <= 1 && rangs.boss == 0 ? rang * 0.25 : rang * 0.5", c["groupes"][1]["puissance"])
        self.assertEqual({"intro": "Bonjour."}, c["textes"])
        self.assertEqual("Deux fois.", c["options"][0]["texte"])
        self.assertEqual("de_nuit", pack["rencontre"]["conditions"][0]["cle"])

    def test_rien_ne_se_perd_en_silence(self):
        regles = json.loads(json.dumps(FICHIER_REGLES))
        regles["creature"]["nouveaute"] = 3
        self.regles.write_text(json.dumps(regles), encoding="utf-8")
        rapport, _, _ = self.convertir()
        self.assertIn("champ non repris : creature.nouveaute", rapport.pertes)

    def test_les_sous_cles_en_plus_sont_toutes_nommees(self):
        rapport = cp.Rapport()
        ajouts = {f"ajout_{i:02}": i for i in range(30)}
        cp.fusionner_partie("personnage",
                            {"montee": {"points": 3, "dedans": {"a": 1, "b": 2}, **ajouts},
                             "repos": [{"cle": "halte", "cout": 1}, {"cle": "veillee"}]},
                            {"montee": {"points": 2, "dedans": {"a": 1}}, "repos": [{"cle": "halte"}]}, rapport)
        texte = rapport.texte()
        self.assertIn("en plus dans l'univers (31) : ", texte)
        for nom in [*ajouts, "dedans.b", "halte.cout", "veillee"]:
            self.assertIn(nom, texte)
        self.assertNotIn("en plus dans l'univers (31) : points", texte)

    def test_une_perte_nomme_les_elements(self):
        rapport = cp.Rapport()
        for i in range(7):
            rapport.perte("une chose perdue", f"Nom {i}")
        rapport.perte("une chose perdue", "Nom 0")
        rapport.sujet = "Sujet"
        rapport.perte("une autre")
        rapport.sujet = None
        texte = rapport.texte()
        self.assertIn("une chose perdue : Nom 0, Nom 1, Nom 2, Nom 3, Nom 4 (et 2 de plus)", texte)
        self.assertIn("une autre : Sujet", texte)
        rapport, _, _ = self.convertir()
        self.assertIn("le lien est gardé tel quel : Tisseur", rapport.texte())

    def test_refus_sans_rien_ecrire(self):
        for nom, metas in (("converti", {"version_donnees": "8", "version_modele": "16"}),
                           ("vieux", {"version_donnees": "6"})):
            chemin = self.univers.with_name(nom + ".cofdm")
            fabriquer(chemin, **metas)
            with self.assertRaises(cp.Impossible):
                cp.convertir(chemin, self.sortie, self.regles)
            self.assertFalse(self.sortie.exists())


class Formules(unittest.TestCase):
    def test_paliers(self):
        self.assertEqual("1", cp.paliers_expr([1, 1], 1))
        self.assertEqual("rang <= 2 ? 1 : 2", cp.paliers_expr([1, 1], 2))
        self.assertEqual("", cp.cout_rang_expr([1], {}))
        self.assertEqual("", cp.cout_rang_expr(None, {"x": []}))

    def test_cles(self):
        self.assertEqual("tres_petit", cp.slug("Très petit"))
        self.assertEqual("x_2_mains", cp.slug("2 mains"))
        prises = set()
        self.assertEqual(["a_b", "a_b_2"], [cp.cle_unique(x, prises) for x in ("a-b", "a b")])


if __name__ == "__main__":
    unittest.main()
