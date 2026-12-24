#!/usr/bin/env python3
"""Convertit un univers COF DM d'ancien format en « pack système » (voir docs/adr/0001-pack-systeme.md).

    python3 outils/convertir_pack.py univers.cofdm --regles regles.json --profils profils.json --sortie dossier

Écrit dans le dossier de sortie le pack (pack.json, complet) et une COPIE convertie de l'univers, sous
le même nom de fichier. Les entrées ne sont jamais modifiées, une sortie existante n'est jamais
écrasée.

D'où vient quoi :
- personnage, combat, créateur et rencontres : le fichier de règles (--regles), champ par champ ;
  l'univers ne fournit que les champs absents ou null dans le fichier (un 0, une chaîne ou une liste
  vide du fichier est une valeur). Sans --regles, l'univers seul ;
- listes : celles du fichier, plus les noms que l'univers a en propre ;
- profils, peuples et voies : l'univers (il contient les éléments maison), --profils seulement pour
  une collection qu'il n'a pas.

Les combats terminés gardent leur bilan. Un combat en cours arrête tout avant la moindre écriture : ils
sont tous nommés, à terminer dans COF DM.

Le rapport final dit d'où vient chaque partie, ce qui est pris à l'univers, ce qu'il avait d'autre et
qui est laissé, et tout ce qui n'a pas pu être converti.

Aucune donnée de jeu n'est écrite ici : tout vient de l'univers et des fichiers donnés.
"""

import argparse
import json
import os
import re
import sqlite3
import sys
import time
import unicodedata
from pathlib import Path
from urllib.parse import quote

VERSION_DONNEES_LUE = 7
VERSION_DONNEES = 11
VERSION_MODELE_LUE = 15
VERSION_MODELE = 20

# Structure d'une feuille de la famille COF.
CARACS = [("for", "Force"), ("dex", "Dextérité"), ("con", "Constitution"),
          ("int", "Intelligence"), ("sag", "Sagesse"), ("cha", "Charisme")]
ATTAQUES = [("contact", "Contact", "C"), ("distance", "Distance", "D"), ("magie", "Magie", "M")]
TYPES_ATTAQUE = {lettre: cle for cle, _, lettre in ATTAQUES}
# Le bonus « à toutes les attaques » vise ce groupe du pack.
GROUPE_ATTAQUES = {"cle": "attaques", "nom": "ATK", "cibles": ["v.att_" + c for c, _, _ in ATTAQUES]}
NOMS_ATTAQUE = {"contact": "ATK contact", "distance": "ATK distance", "magie": "ATK magique"}
CIBLES = {"pv": "ressource.pv.max", "pm": "ressource.pm.max", "def": "v.defense",
          "init": "v.initiative", "rd": "champ.rd", "att_c": "v.att_contact",
          "att_d": "v.att_distance", "att_m": "v.att_magie", "att": "groupe.attaques",
          **{c.upper(): "carac." + c for c, _ in CARACS}}
# En plus, pour les bonus temporaires d'un effet : les dégâts d'une attaque et l'arme choisie.
CIBLES_EFFET = {"dm": "degats", "dm_c": "degats.contact", "dm_d": "degats.distance", "dm_m": "degats.magie",
                "arme_att": "arme.attaque", "arme_dm": "arme.degats"}
PARTIES = ("personnage", "creature", "rencontre", "combat")
COLLECTIONS = ("profils", "peuples", "voies")
RANGS_MAX = 30


class Impossible(Exception):
    """La conversion s'arrête : rien n'est écrit."""


class Rapport:
    def __init__(self):
        self.sources, self.comptes, self.pertes, self.notes = [], [], [], []
        self.en_cause, self.sujet = {}, None  # sujet : l'élément en cours de conversion
        self.repos, self.emplacements = {}, {}  # ancienne clé : clé du pack

    def perte(self, message, *noms):
        if message not in self.pertes:
            self.pertes.append(message)
        for nom in noms or (self.sujet,):
            if nom and nom not in self.en_cause.setdefault(message, []):
                self.en_cause[message].append(nom)

    def avec_noms(self, message):
        """La perte, et les éléments en cause : cinq noms au plus, puis le compte des autres."""
        noms = self.en_cause.get(message)
        if not noms:
            return message
        reste = f" (et {len(noms) - 5} de plus)" if len(noms) > 5 else ""
        return f"{message} : {', '.join(noms[:5])}{reste}"

    def texte(self):
        out = []
        for titre, lignes in (("Provenance", self.sources), ("Comptes", self.comptes),
                              ("Non converti ou modifié", [self.avec_noms(m) for m in self.pertes]), ("À savoir", self.notes)):
            out.append(f"== {titre} ({len(lignes)})")
            out += ["  - " + x for x in lignes] or ["  (rien)"]
        return "\n".join(out)


# ---------------------------------------------------------------- textes et clés

def sans_accents(s):
    s = s.replace("œ", "oe").replace("æ", "ae").replace("Œ", "OE").replace("Æ", "AE")
    return "".join(c for c in unicodedata.normalize("NFD", s) if not unicodedata.combining(c))


def nom_plie(s):
    """Comme pack.Cle : sans accents ni majuscules ni ponctuation de liaison."""
    return " ".join(re.sub(r"['’,\-]", " ", sans_accents(str(s).strip().lower())).split())


def slug(s):
    """Une clé de pack : ^[a-z][a-z0-9_]{0,39}$."""
    k = re.sub(r"[^a-z0-9]+", "_", sans_accents(str(s).strip().lower())).strip("_")
    if not k or not k[0].isalpha():
        k = "x_" + k
    return k[:40].rstrip("_")


def cle_unique(s, prises):
    base = k = slug(s)
    n = 1
    while k in prises:
        n += 1
        k = f"{base[:36]}_{n}"
    prises.add(k)
    return k


def propres(liste):
    """Comme l'ancien lecteur des règles : sans vides ni doublons, 80 caractères au plus."""
    out = []
    for s in liste or []:
        s = s.strip()
        if s and s not in out and len(s) <= 80:
            out.append(s)
    return out


def sans_vides(d):
    return {k: v for k, v in d.items() if v not in (None, "", 0, False, [], {})}


def rester(objet, connus, chemin, rapport):
    """Signale les champs non vides que la conversion ne lit pas."""
    for k in sorted(set(objet) - set(connus)):
        if objet[k] not in (None, "", 0, False, [], {}):
            rapport.perte(f"champ non repris : {chemin}.{k}")


def renommer(valeur, quoi, rapport, prises=None):
    """La clé du pack pour une ancienne clé ; le changement est signalé."""
    k = cle_unique(valeur, prises) if prises is not None else slug(valeur)
    if k != valeur:
        rapport.notes.append(f"{quoi} : une clé renommée pour suivre la forme des clés")
    return k


# ---------------------------------------------------------------- lecture des entrées

def lire_json(chemin, formats, quoi):
    try:
        d = json.loads(Path(chemin).read_text(encoding="utf-8-sig"))
    except (OSError, ValueError) as e:
        raise Impossible(f"{quoi} illisible : {e}") from e
    if not isinstance(d, dict) or d.get("format") not in formats:
        raise Impossible(f"{quoi} : format attendu {' ou '.join(str(f) for f in formats if f)}")
    return d


def ouvrir_copie(source, destination):
    """Copie l'univers par l'API de sauvegarde de SQLite, la source ouverte en lecture seule."""
    uri = "file:" + quote(str(Path(source).resolve())) + "?mode=ro"
    os.close(os.open(destination, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600))
    lu = sqlite3.connect(uri, uri=True)
    ecrit = sqlite3.connect(destination)
    try:
        lu.backup(ecrit)
    finally:
        lu.close()
    return ecrit


def meta(db, cle):
    ligne = db.execute("SELECT valeur FROM meta WHERE cle=?", (cle,)).fetchone()
    return ligne[0] if ligne else None


def table_existe(db, nom):
    return db.execute("SELECT 1 FROM sqlite_master WHERE type='table' AND name=?", (nom,)).fetchone() is not None


def refuser_combats_en_cours(univers):
    """Un combat en cours ne se convertit pas : tous sont nommés d'un coup, avant toute écriture."""
    db = sqlite3.connect("file:" + quote(str(Path(univers).resolve())) + "?mode=ro", uri=True)
    try:
        verifier_univers(db)
        noms = []
        for i, data in db.execute("SELECT id, data FROM documents WHERE coll='combats' ORDER BY id"):
            st = json.loads(data)
            if not st.get("termine"):
                noms.append(f"  - « {st.get('nom') or 'Combat'} » (n° {i}, round {st.get('round') or 1})")
    finally:
        db.close()
    if noms:
        raise Impossible("des combats sont encore en cours. Terminez-les ou supprimez-les dans COF DM, puis "
                         "recommencez ; rien n'a été écrit :\n" + "\n".join(noms))


def convertir_bestiaire(source, destination):
    """Un fichier de bestiaire (un tableau de monstres, ou {"monstres": [...]}), à importer ensuite."""
    d = json.loads(Path(source).read_text(encoding="utf-8-sig"))
    liste = d.get("monstres") if isinstance(d, dict) else d
    if not isinstance(liste, list) or not all(isinstance(m, dict) for m in liste):
        raise Impossible("fichier de bestiaire : un tableau de monstres est attendu")
    t = Feuilles(Rapport())
    for m in liste:
        if "valeurs" in m:
            raise Impossible("ce bestiaire est déjà converti")
        for k, n in (("defense", 10), ("init", 10), ("rd", 0), ("crit", 0)):
            m[k] = n if m.get(k) is None else m[k]
        t.creature(m)
    with open(destination, "x", encoding="utf-8") as f:
        json.dump(d, f, ensure_ascii=False, indent=1)
    return len(liste)


def verifier_univers(db):
    if not table_existe(db, "meta") or not table_existe(db, "documents"):
        raise Impossible("ce fichier n'est pas un univers COF DM")
    donnees, modele = int(meta(db, "version_donnees") or 0), int(meta(db, "version_modele") or 0)
    if meta(db, "pack") is not None or donnees >= VERSION_DONNEES or modele > VERSION_MODELE_LUE:
        raise Impossible("cet univers est déjà converti, ou vient d'une version plus récente")
    if donnees != VERSION_DONNEES_LUE:
        raise Impossible("univers trop ancien : ouvrez-le d'abord avec COF DM 1.7, puis recommencez")


def court(v):
    """Une valeur sur une ligne du rapport."""
    t = json.dumps(v, ensure_ascii=False, separators=(", ", ": "))
    return t if len(t) <= 120 else t[:119] + "…"


def en_plus(univers, fichier, chemin=""):
    """Les sous-clés d'un champ composé que l'univers a et que le fichier n'a pas. Les éléments d'une
    liste se reconnaissent à leur clé ou à leur nom."""
    out = []
    if isinstance(univers, dict) and isinstance(fichier, dict):
        for k in sorted(univers):
            ici = f"{chemin}.{k}" if chemin else k
            if k not in fichier:
                out.append(ici)
            else:
                out += en_plus(univers[k], fichier[k], ici)
    elif isinstance(univers, list) and isinstance(fichier, list):
        def nom(x):
            if isinstance(x, dict):
                return next((str(x[k]) for k in ("cle", "nom", "libelle") if x.get(k)), None)
            return x if isinstance(x, str) else None
        connus = {nom(x): x for x in fichier if nom(x) is not None}
        for x in univers:
            n = nom(x)
            if n is None:
                continue
            ici = f"{chemin}.{n}" if chemin else n
            if n not in connus:
                out.append(ici)
            else:
                out += en_plus(x, connus[n], ici)
    return out


def fusionner_listes(univers, fichier, rapport):
    """Les listes du fichier, plus les noms que l'univers a en propre."""
    out = {}
    for k in sorted(set(univers) | set(fichier)):
        u, f = propres(univers.get(k)), propres(fichier.get(k))
        if fichier.get(k) is None:
            out[k] = u
            if u:
                rapport.sources.append(f"liste « {k} » : univers ({len(u)}), absente du fichier")
            continue
        connus = {nom_plie(n) for n in f}
        propres_univers = [n for n in u if nom_plie(n) not in connus]
        out[k] = f + propres_univers
        ligne = f"liste « {k} » : fichier de règles ({len(f)})"
        if propres_univers:
            ligne += f" ; ajoutés depuis l'univers ({len(propres_univers)}) : {', '.join(propres_univers)}"
        rapport.sources.append(ligne)
    return out


def fusionner_partie(partie, univers, fichier, rapport):
    """Champ par champ : le fichier ; l'univers pour un champ absent ou null dans le fichier. Un 0, une
    chaîne vide ou une liste vide du fichier est une valeur."""
    if univers is None and fichier is None:
        rapport.sources.append(f"partie « {partie} » : absente")
        return None
    if fichier is None:
        rapport.sources.append(f"partie « {partie} » : univers")
        return univers
    rapport.sources.append(f"partie « {partie} » : fichier de règles")
    out = dict(fichier)
    for k, u in sorted((univers or {}).items()):
        if u is None:
            continue
        if fichier.get(k) is None:
            out[k] = u
            rapport.sources.append(f"{partie}.{k} : univers (absent du fichier)")
        elif u != fichier[k]:
            ligne = f"{partie}.{k} : fichier ; l'univers avait autre chose, laissé : {court(u)}"
            plus = en_plus(u, fichier[k])
            if plus:  # en entier : c'est ce qui se perd
                ligne += f" ; en plus dans l'univers ({len(plus)}) : {', '.join(plus)}"
            rapport.sources.append(ligne)
    return out


def fusionner_regles(univers, fichier, rapport):
    """Le fichier de règles, que l'univers complète. Sans fichier, l'univers seul."""
    univers, fichier = univers or {}, fichier or {}
    out = {"titre": fichier.get("titre") or univers.get("titre") or "",
           "listes": fusionner_listes(univers.get("listes") or {}, fichier.get("listes") or {}, rapport)}
    for partie in PARTIES:
        out[partie] = fusionner_partie(partie, univers.get(partie), fichier.get(partie), rapport)
    # sans table de points, l'ancien lecteur laissait de côté toute la partie
    r = out["rencontre"]
    if r is not None and not r.get("points"):
        if any(r.values()):
            rapport.perte("rencontre sans table de points : partie non reprise")
        out["rencontre"] = None
    for source, d in (("univers", univers), ("fichier", fichier)):
        rester(d, ("format", "version", "titre", "listes") + PARTIES, "règles de l'" + source, rapport)
    return out


def lire_collections(db, fichier, rapport):
    """{collection: [(identifiant ou None, élément)]} : l'univers, sinon l'ancien réglage, sinon le fichier."""
    ancien = json.loads(meta(db, "reference") or "null") or {}
    out = {}
    for coll in COLLECTIONS:
        docs = [(i, json.loads(d)) for i, d in
                db.execute("SELECT id, data FROM documents WHERE coll=? ORDER BY id", (coll,))]
        if docs:
            source = "univers"
        elif ancien.get(coll):
            docs, source = [(None, x) for x in ancien[coll]], "univers (ancien réglage)"
        else:
            docs, source = [(None, x) for x in (fichier or {}).get(coll) or []], "fichier de profils et voies"
        out[coll] = docs
        ligne = f"{coll} : {source if docs else 'absents'}"
        du_fichier = (fichier or {}).get(coll) or []
        if docs and du_fichier and source.startswith("univers"):
            connus = {x.get("ref") or nom_plie(x.get("nom", "")) for _, x in docs}
            manquants = [x for x in du_fichier if (x.get("ref") or nom_plie(x.get("nom", ""))) not in connus]
            if manquants:
                ligne += f" ; {len(manquants)} du fichier seul, non ajoutés"
        rapport.sources.append(ligne)
    return out


# ---------------------------------------------------------------- feuille

def paliers_expr(valeurs, au_dela):
    """Une suite de valeurs par rang (1, 2…), puis au_dela, écrite en conditions sur « rang »."""
    valeurs = list(valeurs)
    while valeurs and valeurs[-1] == au_dela:
        valeurs.pop()
    out = ""
    for i, v in enumerate(valeurs):
        if i + 1 < len(valeurs) and valeurs[i + 1] == v:
            continue
        out += f"rang <= {i + 1} ? {v} : "
    return out + str(au_dela)


def cout_rang_expr(couts, par_origine):
    def un(l):
        return paliers_expr(l[:-1], l[-1]) if l else "1"

    defaut = un(couts or [])
    out = defaut
    for origine, l in reversed(sorted((par_origine or {}).items())):
        if l and un(l) != defaut:
            out = f"origine == {json.dumps(origine, ensure_ascii=False)} ? ({un(l)}) : ({out})"
    return "" if out == "1" else out


def somme_pv(termes, fixe, de):
    noms = {"dv": de, "con": "mod.con", "niveau": "niveau"}
    out = " + ".join(noms[t] for t in termes)
    if fixe:
        out = f"{out} {'+' if fixe > 0 else '-'} {abs(fixe)}" if out else str(fixe)
    return out


# les trois monnaies d'un univers de l'ancien format : sous ces clés, ses bourses et ses butins passent
# inchangés
MONNAIES = [{"cle": "po", "nom": "Pièce d'or", "abrege": "po", "vaut": 100},
            {"cle": "pa", "nom": "Pièce d'argent", "abrege": "pa", "vaut": 10},
            {"cle": "pc", "nom": "Pièce de cuivre", "abrege": "pc", "vaut": 1}]


def feuille(p, rapport, pack):
    """Partie « personnage » (absente : {}) vers caractéristiques, ressources, champs, dérivées…"""
    p = p or {}
    rester(p, ("niveau_max", "valeur_min", "valeur_max", "des_de_vie", "de_de_vie", "caracs_magie",
               "carac_magie", "defense_base", "degats", "pc_max", "pr_max", "rang_max", "origines_voie",
               "repos", "montee", "emplacements", "textes"), "personnage", rapport)
    bornes = sans_vides({"min": p.get("valeur_min"), "max": p.get("valeur_max")})
    neutre = max(10, p.get("valeur_min") or 0)  # la valeur d'une feuille neuve
    if p.get("valeur_max"):
        neutre = min(neutre, p["valeur_max"])
    pack["caracteristiques"] = [{"cle": c, "nom": n, "abrege": c.upper(), **bornes, "defaut": neutre, "mod": "div(valeur - 10, 2)"}
                                for c, n in CARACS]
    pack["ressources"] = [
        {"cle": "pv", "nom": "Points de vie", "abrege": "PV", "role": "vie", "max_saisi": True},
        {"cle": "pm", "nom": "Points de mana", "abrege": "PM", "max_saisi": True},
        {"cle": "pc", "nom": "Points de chance", "abrege": "PC", "max_saisi": True, **sans_vides({"defaut": p.get("pc_max")})},
        {"cle": "pr", "nom": "Points de récupération", "abrege": "PR", "max_saisi": True,
         **sans_vides({"defaut": p.get("pr_max")})},
    ]
    des = propres(p.get("des_de_vie"))
    magies = [x.lower() for x in propres(p.get("caracs_magie"))]
    de, magie = p.get("de_de_vie") or "", (p.get("carac_magie") or "").lower()
    if de and des and de not in des:
        rapport.perte("personnage.de_de_vie hors de des_de_vie : ajouté aux dés permis")
        des.append(de)
    if magie and magies and magie not in magies:
        rapport.perte("personnage.carac_magie hors de caracs_magie : ajoutée aux caractéristiques permises")
        magies.append(magie)
    pack["champs"] = [
        {"cle": "dv", "nom": "Dé de vie", "genre": "de", **sans_vides({"options": des, "defaut": de})},
        {"cle": "carac_magie", "nom": "Caractéristique de magie", "genre": "carac", "vide": "sans magie",
         **sans_vides({"options": magies, "defaut": magie})},
        {"cle": "rd", "nom": "RD", "genre": "nombre", "min": 0},
        {"cle": "gain_pm", "nom": "PM par niveau", "genre": "nombre"},
    ]
    base = p.get("defense_base") or 0
    if base < 0:
        raise Impossible("personnage.defense_base est négative : à corriger dans le fichier de règles")

    def derivee(cle, nom, abrege, formule, **plus):
        return {"cle": cle, "nom": nom, "abrege": abrege, "formule": formule, "divers": True, **plus}

    pack["derivees"] = [
        derivee("defense", "Défense", "DEF", f"{base} + mod.dex"),
        derivee("initiative", "Initiative", "Init", "carac.dex"),
        derivee("att_contact", "Attaque au contact", NOMS_ATTAQUE["contact"], "niveau + mod.for"),
        derivee("att_distance", "Attaque à distance", NOMS_ATTAQUE["distance"], "niveau + mod.dex"),
        derivee("att_magie", "Attaque magique", NOMS_ATTAQUE["magie"], "niveau + mod_de(champ.carac_magie)",
                si="champ.carac_magie != ''"),
    ]
    pack["groupes"] = [GROUPE_ATTAQUES]
    degats = p.get("degats") or {}
    for t in degats:
        if t not in TYPES_ATTAQUE and degats[t]:
            rapport.perte("personnage.degats : un type d'attaque inconnu")
    pack["attaques"] = []
    for cle, nom, lettre in ATTAQUES:
        a = {"cle": cle, "nom": nom, "bonus": "v.att_" + cle}
        if degats.get(lettre):
            a["degats_plus"] = "mod." + degats[lettre].lower()
        pack["attaques"].append(a)
    textes = {}
    for k, v in (p.get("textes") or {}).items():
        textes[renommer(k, "textes de la feuille", rapport)] = v
    if textes:
        pack["textes"] = textes
    emplacements(p.get("emplacements") or [], rapport, pack)


def emplacements(liste, rapport, pack):
    prises, noms, out = set(), {}, []
    for e in liste:
        rapport.sujet = e.get("nom") or e.get("cle")
        k = cle_unique(e["cle"], prises)
        noms[e["cle"].strip()] = k
        out.append({"cle": k, "nom": e["nom"].strip(), **sans_vides({"nombre": e.get("nombre"), "occupe": e.get("occupe")})})
        rester(e, ("cle", "nom", "nombre", "occupe"), "personnage.emplacements", rapport)
    for e in out:
        if "occupe" in e:
            e["occupe"] = [noms.get(o, o) for o in e["occupe"]]
    rapport.sujet = None
    if out:
        pack["emplacements"] = out
    rapport.emplacements = noms


def repos(p, rapport, pack):
    """Rend {ancienne clé: clé du pack}."""
    prises, cles, out = set(), {}, []
    for r in (p or {}).get("repos") or []:
        rapport.sujet = r.get("libelle") or r.get("cle")
        rester(r, ("cle", "libelle", "aide", "cout_pr", "gain_pr", "pv", "pv_max", "pm_max", "nouveau_jour"),
               "personnage.repos", rapport)
        ancienne = (r.get("cle") or "").strip()
        k = cle_unique(ancienne or r.get("libelle", "repos"), prises)
        cles[ancienne] = k
        x = {"cle": k, "nom": r["libelle"].strip(), **sans_vides({"aide": r.get("aide"), "nouveau_jour": r.get("nouveau_jour")})}
        if r.get("cout_pr"):
            x["cout"] = {"pr": str(r["cout_pr"])}
        rend = {}
        if r.get("gain_pr"):
            rend["pr"] = str(r["gain_pr"])
        if r.get("pm_max"):
            rend["pm"] = "ressource.pm.max"
        termes = r.get("pv") or []
        if r.get("pv_max"):
            rend["pv"] = "ressource.pv.max"
            if termes:
                rapport.perte("un repos remet les PV au maximum et en rend par formule : seule la remise au maximum reste")
        elif termes:
            rend["pv"] = somme_pv(termes, 0, "de_lance")
            if "dv" in termes:
                x["de"] = "champ.dv"
        if rend:
            x["rend"] = rend
        out.append(x)
    rapport.sujet = None
    if out:
        pack["repos"] = out
    rapport.repos = cles
    return cles


def progression(p, rapport, pack):
    p = p or {}
    x = sans_vides({"niveau_max": p.get("niveau_max")})
    m = p.get("montee")
    if m:
        rester(m, ("pv", "pv_fixe", "pv_min", "points", "couts", "couts_origine", "niveau_min", "report",
                   "pm", "etapes", "aide"), "personnage.montee", rapport)
        gains = []
        termes, fixe = m.get("pv") or [], m.get("pv_fixe") or 0
        if termes or fixe:
            g = {"cible": "ressource.pv.max", "formule": somme_pv(termes, fixe, "de_saisi")}
            if "dv" in termes:
                g["de"] = "champ.dv"
            if m.get("pv_min"):
                g["min"] = m["pv_min"]
            gains.append(g)
        elif m.get("pv_min"):
            rapport.perte("personnage.montee.pv_min sans formule de PV : sans effet, non repris")
        if any(g.get("gain") for g in m.get("pm") or []):
            gains.append({"cible": "ressource.pm.max", "formule": "champ.gain_pm"})
        cout = cout_rang_expr(m.get("couts"), m.get("couts_origine"))
        permis = ""
        niveaux = m.get("niveau_min") or []
        if any(niveaux):
            permis = f"niveau >= ({paliers_expr(niveaux, 0)})"
        for quoi, f in (("cout_rang", cout), ("rang_permis", permis)):
            if len(f) > 300:
                rapport.perte(f"progression.{quoi} : formule de plus de 300 caractères, le pack sera refusé")
        prises, etapes = set(), []
        for e in m.get("etapes") or []:
            rapport.sujet = e.get("libelle") or e.get("cle")
            k = cle_unique(e["cle"], prises)
            if k != e["cle"]:
                rapport.perte("une étape de montée change de clé : l'historique des feuilles garde l'ancienne")
            etapes.append({"cle": k, "nom": e["libelle"], "niveaux": e["niveaux"], **sans_vides({"aide": e.get("aide")})})
        rapport.sujet = None
        x.update(sans_vides({"gains": gains, "points": m.get("points"), "cout_rang": cout, "rang_permis": permis,
                             "report": m.get("report"), "etapes": etapes, "aide": m.get("aide")}))
    if x:
        pack["progression"] = x


# ---------------------------------------------------------------- combat

def combat(c, rapport, pack):
    """Rend {nom d'état: clé}."""
    if c is None:
        return {}
    rester(c, ("de", "echec_naturel", "critique_dm", "chance", "budget_actions", "etats"), "combat", rapport)
    faces = c.get("de") or 20
    paliers = []
    if c.get("echec_naturel"):
        paliers.append({"cle": "echec_naturel", "si": f"nat == {c['echec_naturel']}", "reussite": False, "rang": 0})
    if c.get("critique_dm"):
        paliers.append({"cle": "critique", "si": f"faces == {faces} && nat >= crit", "reussite": True, "rang": 2,
                        "degats": {"facteur": c["critique_dm"], "sur": "total"}})
    paliers += [{"cle": "reussite", "si": "reussi", "reussite": True, "rang": 1},
                {"cle": "echec", "si": "true", "reussite": False, "rang": 0}]
    jet = {"cle": "attaque", "nom": "Attaque", "des": [{"nombre": "1", "faces": str(faces)}],
           "modificateur": "bonus + divers", "seuil": "defense", "sens": "au_moins", "paliers": paliers}
    # Le test de caractéristique : même dé, mais critique au seul maximum. La chance ne se dépense que
    # sur un échec, attaque comprise.
    test = {"cle": "test", "nom": "Test", "des": jet["des"], "modificateur": "bonus + divers", "seuil": "difficulte",
            "sens": "au_moins", "paliers": [{**p, "si": f"faces == {faces} && nat == {faces}"} if p["cle"] == "critique" else p
                                            for p in ({k: v for k, v in p.items() if k != "degats"} for p in paliers)],
            "variantes": [{"cle": "superieure", "nom": "Caractéristique supérieure",
                           "des": [{"nombre": "2", "faces": str(faces), "garder": {"quoi": "haut", "nombre": "1"}}]}]}
    if c.get("chance"):
        d = {"cle": "chance", "nom": "Point de chance", "ressource": "pc", "genre": "ajouter", "valeur": str(c["chance"]), "si": "!reussi"}
        jet["depenses"], test["depenses"] = [d], [dict(d)]
    pack["jets"] = [jet, test]
    for a in pack["attaques"]:
        a["jet"], a["contre"] = "attaque", "cible.v.defense"
    x = {"initiative": "v.initiative", "egalite": ["camp", "carac.sag"],
         "reduction": "max(0, degats - cible.champ.rd)", "test": {"jet": "test", "superieure": "superieure"},
         "ressources": ["pm", "pc"], "afficheur": ["pm"],
         "types_degats": [], "modes_degats": []}
    if c.get("budget_actions"):
        x["budget"] = [["limitee"], ["mouvement", "attaque"], ["mouvement", "mouvement"]]
    prises, noms, etats = set(), {}, []
    for e in c.get("etats") or []:
        rester(e, ("nom", "description", "att", "att_distance", "def", "init", "de", "bloque",
                   "critique_automatique", "une_action", "fin", "action"), "combat.etats", rapport)
        nom = rapport.sujet = e["nom"].strip()
        noms[nom] = cle_unique(nom, prises)
        y = {"cle": noms[nom], "nom": nom, **sans_vides({k: e.get(k) for k in
             ("description", "bloque", "critique_automatique", "une_action", "fin")})}
        bonus = []
        att, dist = e.get("att") or 0, e.get("att_distance") or e.get("att") or 0
        for cible, v in (("v.att_contact", att), ("v.att_magie", att), ("v.att_distance", dist),
                         ("v.defense", e.get("def")), ("v.initiative", e.get("init"))):
            if v:
                bonus.append({"cible": cible, "valeur": str(v)})
        if att and not dist:
            rapport.perte("un état annule à distance son modificateur d'attaque : non exprimable")
        if bonus:
            y["bonus"] = bonus
        de = e.get("de") or 0
        if de:
            if de >= faces:
                rapport.notes.append("un état donne un dé qui n'est pas réduit : sans effet, comme avant")
            y["jets"] = {"attaque": {"faces_max": de}, "test": {"faces_max": de}}
        if e.get("action"):
            y["action"] = {"A": "attaque", "L": "limitee"}[e["action"]]
        etats.append(y)
    rapport.sujet = None
    if etats:
        x["etats"] = etats
    pack["combat"] = x
    return noms


# ---------------------------------------------------------------- parcours

class Capacites:
    """Traduit les bonus, actions et effets des capacités ; ce qui n'a pas de place reste en mention."""

    def __init__(self, rapport, repos_cles, etats_cles):
        self.rapport, self.repos, self.etats = rapport, repos_cles, etats_cles

    def formule(self, b):
        v, out = b.get("valeur") or 0, []
        if v:
            out.append(f"{v} * rang" if b.get("par_rang") else str(v))
        if b.get("niveau"):
            out.append("niveau")
        if b.get("carac"):
            out.append("mod." + b["carac"].lower())
        return " + ".join(out) or "0"

    def bonus(self, liste, reste, temporaire=False):
        table = {**CIBLES, **(CIBLES_EFFET if temporaire else {})}
        out = []
        for b in liste or []:
            cible = b.get("cible", "")
            if cible in table:
                out.append({"cible": table[cible], "valeur": self.formule(b)})
            else:
                reste.append({"bonus": b})
        return out

    def duree(self, d):
        d = dict(d)
        if d.get("repos"):
            d["repos"] = self.repos.get(d["repos"], slug(d["repos"]))
        return sans_vides(d)

    def rang(self, c, reste):
        rester(c, ("nom", "texte", "limitee", "sort", "bonus", "action", "utilisations", "effet"),
               "voies.rangs", self.rapport)
        x = sans_vides({k: c.get(k) for k in ("nom", "texte", "limitee", "sort")})
        if isinstance(x.get("nom"), str):
            x["nom"] = x["nom"].strip()
        if b := self.bonus(c.get("bonus"), reste):
            x["bonus"] = b
        if a := c.get("action"):
            y = sans_vides({k: a.get(k) for k in ("genre", "bonus", "degats", "soin")})
            if a.get("cout_pm"):
                y["cout"] = {"pm": a["cout_pm"]}
            if a.get("attaque"):
                y["attaque"] = TYPES_ATTAQUE[a["attaque"]]
            if etat := a.get("etat"):
                if etat in self.etats:
                    y["etat"] = self.etats[etat]
                elif etat in self.etats.values():
                    y["etat"] = etat
                else:
                    reste.append({"etat_inconnu": etat})
            x["action"] = y
        if u := c.get("utilisations"):
            par = u.get("par", "")
            if par.startswith("repos:"):
                par = "repos:" + self.repos.get(par[6:], slug(par[6:]))
            x["utilisations"] = {"fois": u.get("fois"), "par": par}
        if e := c.get("effet"):
            y = {}
            if e.get("immediat"):
                y["immediat"] = [sans_vides(m) for m in e["immediat"]]
            if b := self.bonus(e.get("bonus"), reste, temporaire=True):
                y["bonus"] = b
            if e.get("recurrent"):
                y["recurrent"] = sans_vides(e["recurrent"])
            if e.get("duree"):
                y["duree"] = self.duree(e["duree"])
            if y:
                x["effet"] = y
        return x


def base_element(x, typ, chemin, champs_lus, rapport):
    rester(x, ("id", "ref", "nom", "etiquette", "description", "livre", "page") + champs_lus, chemin, rapport)
    e = {"type": typ, "nom": x.get("nom", "").strip()}
    e.update(sans_vides({k: x.get(k) for k in ("ref", "description", "livre", "page")}))
    e["etiquette"] = x.get("etiquette") or ("officielle" if x.get("ref") else "maison")
    return e


def infos(e, *couples):
    liste = [{"nom": n, "texte": t} for n, t in couples if t]
    if liste:
        e.setdefault("infos", []).extend(liste)


def modificateurs(x, rapport):
    m = x.get("modificateurs")
    if m is None:  # repris du texte libre, comme l'ancien lecteur
        m = {}
        for signe, n, k in re.findall(r"([+\-−–])\s*(\d{1,2})\s*(FOR|DEX|CON|INT|SAG|CHA)\b", x.get("caracs") or ""):
            m[k] = m.get(k, 0) + (int(n) if signe == "+" else -int(n))
    return {k.lower(): v for k, v in m.items() if v}


def parcours(p, collections, listes, rapport, traduire, pack):
    """Types et éléments. Rend [(identifiant ou None, élément)]."""
    p = p or {}
    rang_max = p.get("rang_max") or 0
    origines = propres(p.get("origines_voie"))
    voies = collections["voies"]
    presentes = [v.get("type") or "profil" for _, v in voies]
    ordre = ["profil", "peuple", "prestige", "autre"]
    supplementaires = sorted(set(presentes) - set(origines), key=lambda t: ordre.index(t) if t in ordre else 9)
    noms_types = {"profil": "Voie de profil", "peuple": "Voie de peuple", "prestige": "Voie de prestige",
                  "autre": "Autre voie"}
    cle_type, types, prises = {}, [], {"metier", "origine"}
    for o in origines + supplementaires or ["voie"]:
        k = cle_unique(o, prises)
        if k != o:
            rapport.perte("une origine de voie change de clé : les feuilles gardent l'ancienne", o)
        cle_type[o] = k
        types.append(sans_vides({"cle": k, "nom": noms_types.get(o, o if o != "voie" else "Voie"), "pluriel": "",
                                 "rang_max": rang_max, "plusieurs": True, "affichage": "grille",
                                 "origine": o in origines}))
    types.append({"cle": "metier", "nom": "Profil", "pluriel": "Profils", "champ_pj": "metier", "affichage": "liste"})
    types.append({"cle": "origine", "nom": "Peuple", "pluriel": "Peuples", "champ_pj": "origine", "affichage": "liste"})

    # les voies, pour résoudre les liens des profils et des peuples (référence, sinon nom)
    par_ref, par_nom = {}, {}
    for _, v in voies:
        t = cle_type[v.get("type") or "profil"]
        if v.get("ref"):
            par_ref[v["ref"]] = t
        par_nom.setdefault(nom_plie(v.get("nom", "")), t)

    def liens_voies(e, liste):
        out = []
        for cible in liste or []:
            t = par_ref.get(cible) or par_nom.get(nom_plie(cible))
            if not t:
                rapport.perte("un profil ou un peuple cite une voie absente : le lien est gardé tel quel")
                t = types[0]["cle"]
            out.append(f"{t}:{cible}")
        if out:
            e["liens"] = out

    gains = {}
    montee = p.get("montee") or {}
    for g in montee.get("pm") or []:
        for n in g.get("profils") or []:
            if g.get("gain"):
                gains.setdefault(n.strip().casefold(), g["gain"])  # le premier l'emporte, comme avant
    gains_servis = set()
    des_permis = next(c for c in pack["champs"] if c["cle"] == "dv").get("options")
    magies = next(c for c in pack["champs"] if c["cle"] == "carac_magie").get("options")
    elements = []

    def profil_element(i, x):
        rapport.sujet = x.get("nom", "").strip()
        e = base_element(x, "metier", "profils", ("famille", "dv", "carac_magie", "armes", "armures",
                                                   "equipement", "voies"), rapport)
        champs = {}
        if d := x.get("dv"):
            if not des_permis or d in des_permis:
                champs["dv"] = d
            else:
                rapport.perte("un profil a un dé de vie non permis : gardé en mention")
                infos(e, ("Dé de vie", d))
        if m := x.get("carac_magie"):
            if not magies or m.lower() in magies:
                champs["carac_magie"] = m.lower()
            else:
                rapport.perte("un profil a une caractéristique de magie non permise : gardée en mention")
                infos(e, ("Caractéristique de magie", m))
        nom = e["nom"].casefold()
        if nom in gains:
            champs["gain_pm"] = gains[nom]
            gains_servis.add(nom)
        if champs:
            e["champs"] = champs
        infos(e, ("Famille", x.get("famille")), ("Armes", x.get("armes")), ("Armures", x.get("armures")),
              ("Équipement", x.get("equipement")))
        liens_voies(e, x.get("voies"))
        elements.append((i, e))
        rapport.sujet = None

    for i, x in collections["profils"]:
        profil_element(i, x)
    for i, x in collections["peuples"]:
        rapport.sujet = x.get("nom", "").strip()
        e = base_element(x, "origine", "peuples", ("caracs", "modificateurs", "voies"), rapport)
        if m := modificateurs(x, rapport):
            e["modificateurs"] = m
        infos(e, ("Caractéristiques", x.get("caracs")))
        liens_voies(e, x.get("voies"))
        elements.append((i, e))

    rapport.sujet = None

    # les noms proposés aux PJ que la bibliothèque n'a pas, et les profils qui ne gagnent que des PM
    ajoutes = 0
    for typ, liste in (("metier", listes.get("profils")), ("origine", listes.get("peuples"))):
        connus = {nom_plie(e["nom"]) for _, e in elements if e["type"] == typ}
        noms = list(liste or [])
        if typ == "metier":
            noms += [n.strip() for g in montee.get("pm") or [] for n in g.get("profils") or []]
        for n in noms:
            if nom_plie(n) not in connus:
                connus.add(nom_plie(n))
                ajoutes += 1
                if typ == "metier":
                    profil_element(None, {"nom": n})
                else:
                    elements.append((None, {"type": typ, "nom": n, "etiquette": "maison"}))
    if ajoutes:
        rapport.comptes.append(f"{ajoutes} éléments « nom seul » créés pour des noms des listes ou des gains de PM "
                               "absents de la bibliothèque")
    if set(gains) - gains_servis:
        rapport.perte("des gains de PM sans profil correspondant", *sorted(set(gains) - gains_servis))

    for i, v in voies:
        rapport.sujet = v.get("nom", "").strip()
        e = base_element(v, cle_type[v.get("type") or "profil"], "voies", ("type", "profils", "prerequis", "rangs"),
                         rapport)
        if v.get("profils"):
            e["liens"] = [f"metier:{n}" for n in v["profils"]]
        infos(e, ("Prérequis", v.get("prerequis")))
        rangs = []
        for n, c in enumerate(v.get("rangs") or [], 1):
            reste = []
            rangs.append(traduire.rang(c, reste))
            if reste:
                rapport.perte("une capacité a un bonus ou une action sans équivalent : gardé en mention sur la voie")
                infos(e, (f"Non converti (rang {n})", json.dumps(reste, ensure_ascii=False)))
        maxi = rang_max or RANGS_MAX
        while len(rangs) > maxi and not rangs[-1]:
            rangs.pop()
        if len(rangs) > maxi:
            rapport.perte("une voie a plus de rangs que le maximum : le pack sera refusé")
        if any(rangs):
            e["rangs"] = rangs
        elements.append((i, e))

    rapport.sujet = None
    vus = set()
    for _, e in elements:
        ident = (e["type"], "ref:" + e["ref"] if e.get("ref") else "nom:" + nom_plie(e["nom"]))
        if ident in vus:
            rapport.perte("deux éléments de même identité : le pack exporté serait refusé", e["nom"])
        vus.add(ident)
        if len(e["nom"]) > 100 or any(len(l) > 100 for l in e.get("liens", [])) or len(e.get("infos", [])) > 20:
            rapport.perte("un élément dépasse les limites du pack (nom, lien ou mentions) : il sera refusé", e["nom"][:100])
    pack["parcours"] = {"types": types}
    return elements


# ---------------------------------------------------------------- créatures et rencontres

def creatures(c, listes, rapport, pack):
    tailles_liste = listes.get("tailles") or []
    categories = listes.get("categories") or []
    out = {}

    def choix(noms):
        prises, l, cles = set(), [], {}
        for n in noms:
            k = cle_unique(n, prises)
            cles[n] = k
            l.append({"cle": k, "nom": n})
        return l, cles

    c = c or {}
    table = c.get("table") or {}
    noms_tailles = list(tailles_liste)
    connues = {slug(n) for n in noms_tailles}
    noms_tailles += [t for t in table if slug(t) not in connues]
    # une taille de la table écrite autrement que dans la liste : le nom de la table, qu'elle cite
    ecrits = {slug(t): t for t in table}
    tailles, _ = choix([ecrits.get(slug(n), n) for n in noms_tailles])
    cle_taille = {x["nom"]: x["cle"] for x in tailles}
    out["tailles"] = tailles
    out["categories"] = choix(categories)[0]
    if not c:
        if out := sans_vides(out):
            pack["creatures"] = out
        return
    rester(c, ("archetypes", "table", "boss", "voies", "mots_cles", "armes", "tailles_sans_arme",
               "nc_par_rang_boss", "nc_par_rang_voie", "nc_par_rang_voie_faible", "nc_faible",
               "nc_attaque_multiple", "rangs_max_voie", "voies_conseillees", "textes"), "creature", rapport)
    out["champs"] = [k for k, _ in CARACS] + ["defense", "pv", "initiative", "att_contact", "rd"]

    descriptions = {a["cle"]: a.get("description", "") for a in c.get("archetypes") or []}
    noms_arch = list(descriptions)
    for t in table.values():
        noms_arch += [a for a in t if a != "unique" and a not in noms_arch]
    archetypes, cle_arch = choix(noms_arch)
    for a in archetypes:
        if descriptions.get(a["nom"]):
            a["description"] = descriptions[a["nom"]]
    out["archetypes"] = archetypes

    modeles, prises = [], set()
    for taille, profils in table.items():
        if "unique" in profils and len(profils) > 1:
            rapport.perte("une taille a un profil unique et d'autres archétypes : seuls ces derniers étaient ignorés", taille)
            profils = {"unique": profils["unique"]}
        rapport.sujet = taille
        for arch, x in profils.items():
            rester(x, ("nc", "FOR", "DEX", "CON", "dexSup", "forSup", "def", "pv", "init", "att", "dm"),
                   "creature.table", rapport)
            unique = arch == "unique"
            modeles.append(sans_vides({
                "cle": cle_unique(taille if unique else f"{taille}_{arch}", prises),
                "taille": cle_taille[taille], "archetype": "" if unique else cle_arch[arch],
                "valeurs": {"for": x.get("FOR", 0), "dex": x.get("DEX", 0), "con": x.get("CON", 0),
                            "defense": x.get("def", 0), "pv": x.get("pv", 0), "initiative": x.get("init", 0),
                            "att_contact": x.get("att", 0)},
                "degats": x.get("dm"), "puissance": x.get("nc"),
                "superieures": [k for k, sup in (("dex", "dexSup"), ("for", "forSup")) if x.get(sup)]}))
    rapport.sujet = None
    out["modeles"] = modeles

    bosses, voies = c.get("boss") or [], c.get("voies") or []
    detail = [{"cible": "v.att_contact", "nom": "attaque"}, {"cible": "v.defense", "nom": "DEF"},
              {"cible": "ressource.pv.max", "nom": "PV"}, {"cible": "degats", "nom": "DM"}]
    rangs_voie = max(1, c.get("rangs_max_voie") or 1)
    if rangs_voie > RANGS_MAX:
        rapport.perte(f"creature.rangs_max_voie ramené à {RANGS_MAX}")
        rangs_voie = RANGS_MAX
    par_rang, faible = c.get("nc_par_rang_voie") or 0, c.get("nc_par_rang_voie_faible") or 0
    condition = f"puissance <= {c.get('nc_faible') or 0}" + (" && rangs.boss == 0" if bosses else "")
    groupes = []
    if bosses:
        groupes.append(sans_vides({"cle": "boss", "exclusif": True,
                                   "puissance": f"rang * {c.get('nc_par_rang_boss') or 0}", "detail": detail}))
    if voies:
        groupes.append({"cle": "voie", "rang_max": rangs_voie, "capacites": True,
                        "puissance": f"rang * {par_rang}" if par_rang == faible
                        else f"{condition} ? rang * {faible} : rang * {par_rang}"})
    out["groupes"] = groupes

    # Les voies s'appliquent dans l'ordre de leurs clés : les nouvelles gardent cet ordre.
    ordonnees = sorted(v["cle"].strip() for v in voies)
    cles = [slug(k) for k in ordonnees]
    if any(a >= b for a, b in zip(cles, cles[1:])):
        cles = [f"o{i:03d}_{k}"[:40] for i, k in enumerate(cles)]
    cle_voie = dict(zip(ordonnees, cles))
    if any(a != b for a, b in cle_voie.items()):
        rapport.notes.append("des clés de voies de créature sont renommées, sans changer leur ordre d'application")
    prises = set(cles)
    ajouts = []
    for b in bosses:
        rester(b, ("cle", "libelle", "att", "dm", "dmDes", "def", "pv", "description"), "creature.boss", rapport)
        a = {"cle": renommer(b["cle"].strip(), "boss", rapport, prises), "nom": b.get("libelle") or b["cle"],
             "groupe": "boss", **sans_vides({"description": b.get("description")}),
             "bonus": [{"cible": cible, "valeur": f"rang * {b.get(k) or 0}"} for cible, k in
                       (("v.att_contact", "att"), ("v.defense", "def"), ("ressource.pv.max", "pv"), ("degats", "dm"))]}
        if b.get("dmDes"):
            a["des_degats"] = {"nombre": f"rang * {b['dmDes']}", "faces": 6}
        ajouts.append(a)
    for v in voies:
        rapport.sujet = v.get("nom") or v["cle"]
        rester(v, ("cle", "nom", "page", "sup", "choix", "rangs", "rd", "init", "remarque"), "creature.voies", rapport)
        a = {"cle": cle_voie[v["cle"].strip()], "nom": v.get("nom") or v["cle"], "groupe": "voie"}
        a.update(sans_vides({"capacites": v.get("rangs"), "page": v.get("page"), "remarque": v.get("remarque"),
                             "superieures": [s.lower() for s in v.get("sup") or []],
                             "superieures_choix": ["int", "sag", "cha"] if v.get("choix") else []}))
        tables = []
        if any(v.get("rd") or []):
            tables.append({"cible": "champ.rd", "valeurs": v["rd"][:RANGS_MAX], "cumul": "max",
                           "resume": "RD {n} apportée par les voies"})
        if any(v.get("init") or []):
            tables.append({"cible": "v.initiative", "valeurs": v["init"][:RANGS_MAX]})
        if tables:
            a["tables"] = tables
        ajouts.append(a)
    rapport.sujet = None
    out["ajouts"] = ajouts

    textes = dict(c.get("textes") or {})
    multiple, voies_nc, trop = (textes.pop(k, "") for k in
                                ("capacite_attaque_multiple", "alerte_voies_nc", "alerte_trop_de_voies"))
    out["options"] = [sans_vides({"cle": "attaque_multiple", "nom": "Attaque multiple",
                                  "puissance": c.get("nc_attaque_multiple"), "texte": multiple})]
    alertes = []
    if voies and voies_nc:
        alertes.append({"si": "rangs.voie > 0 && rangs.voie > puissance / 2", "texte": voies_nc})
    if voies and trop and (c.get("voies_conseillees") or 0) > 0:
        alertes.append({"si": f"nombre.voie > {c['voies_conseillees']}", "texte": trop})
    if not voies and (voies_nc or trop):
        rapport.perte("des alertes du créateur portent sur les voies, et il n'y en a pas")
    out["alertes"] = alertes
    out["detail"] = [{"cible": "v.defense", "nom": "DEF"}, {"cible": "ressource.pv.max", "nom": "PV"},
                     {"cible": "v.initiative", "nom": "Init"},
                     {"cible": "v.att_contact", "nom": "attaque", "signe": True}, {"cible": "degats", "nom": "DM"}]
    prises = set()
    out["armes"] = [sans_vides({"cle": renommer(a["cle"], "armes du créateur", rapport, prises),
                                "nom": a.get("libelle") or a["cle"], "de": a.get("de")}) for a in c.get("armes") or []]
    sans_arme = []
    for t in c.get("tailles_sans_arme") or []:
        k = next((x["cle"] for x in tailles if slug(x["nom"]) == slug(t)), None)
        if k:
            sans_arme.append(k)
        else:
            rapport.perte("une taille sans arme n'existe pas : non reprise")
    out["tailles_sans_arme"] = sans_arme
    out["mots_cles"] = [{"cle": slug(k), "mots": v} for k, v in (c.get("mots_cles") or {}).items()]
    out["textes"] = {renommer(k, "textes du créateur", rapport): v for k, v in textes.items()}
    pack["creatures"] = sans_vides(out)


def rencontre(r, rapport, pack):
    if r is None:
        return
    rester(r, ("points", "points_au_dela", "groupe_reference", "conditions", "verdicts", "alertes"),
           "rencontre", rapport)
    x = {k: r.get(k) for k in ("points", "points_au_dela", "groupe_reference")}
    for quoi in ("conditions", "verdicts"):
        prises, out = set(), []
        for y in r.get(quoi) or []:
            z = dict(y)
            z["cle"] = renommer(y["cle"].strip(), "rencontre." + quoi, rapport, prises)
            out.append(z)
        x[quoi] = out
    x["alertes"] = r.get("alertes")
    pack["rencontre"] = {k: v for k, v in x.items() if v not in (None, [])}


# ---------------------------------------------------------------- assemblage

def construire(regles, collections, cle, titre, rapport):
    """Le pack (sans éléments) et les éléments, avec leur identifiant d'origine."""
    listes = regles["listes"]
    p = regles.get("personnage")
    pack = {"format": "cof-dm-pack", "version": 1, "cle": cle,
            "titre": (titre or regles["titre"] or "Règles converties")[:100],
            "termes": {"origine": "Peuple", "metier": "Profil", "niveau": "Niveau"}}
    feuille(p, rapport, pack)
    pack["monnaies"] = [dict(m) for m in MONNAIES]
    repos_cles = repos(p, rapport, pack)
    progression(p, rapport, pack)
    etats_cles = combat(regles.get("combat"), rapport, pack)
    elements = parcours(p, collections, listes, rapport, Capacites(rapport, repos_cles, etats_cles), pack)
    creatures(regles.get("creature"), listes, rapport, pack)
    rencontre(regles.get("rencontre"), rapport, pack)
    pnj = {k: listes[k] for k in ("peuples_pnj", "profils_pnj") if listes.get(k)}
    if pnj:
        pack["listes"] = pnj
    for k in sorted(set(listes) - {"peuples", "profils", "peuples_pnj", "profils_pnj", "tailles", "categories"}):
        if listes[k]:
            rapport.perte(f"liste inconnue non reprise : {k}")
    return pack, elements


def compact(x):
    return json.dumps(x, ensure_ascii=False, separators=(",", ":"))


# ---------------------------------------------------------------- feuilles, objets, monstres, combats

def nom_cible(cible):
    """Le nom qu'un bonus figé garde de sa cible (journal, combat)."""
    table, _, cle = cible.partition(".")
    cle = cle.removesuffix(".max")
    if table == "carac":
        return cle.upper()
    if table == "ressource":
        return cle.upper() + " max"
    return {"v.defense": "DEF", "v.initiative": "Init", "champ.rd": "RD", "groupe.attaques": GROUPE_ATTAQUES["nom"],
            "degats": "DM", "arme.attaque": "ATK de l'arme choisie", "arme.degats": "DM de l'arme choisie",
            **{"v.att_" + c: n for c, n in NOMS_ATTAQUE.items()},
            **{"degats." + c: "DM" + n[3:] for c, n in NOMS_ATTAQUE.items()}}[cible]


class Feuilles:
    """Traduit ce que les feuilles, les objets, les monstres et les combats rangent sous les anciens noms."""

    def __init__(self, rapport, echec_naturel=0):
        self.rapport, self.echec_naturel = rapport, echec_naturel

    def bonus(self, liste, fige=False):
        for b in liste or []:
            cible = {**CIBLES, **CIBLES_EFFET}.get(b.get("cible"))
            if cible is None:
                self.rapport.perte("un bonus vise une valeur inconnue : gardé tel quel, sans effet", str(b.get("cible")))
                continue
            b["cible"] = cible
            if b.get("carac"):
                b["carac"] = b["carac"].lower()
            if fige:
                b["nom"] = nom_cible(cible)
                if cible == "groupe.attaques":
                    b["vise"] = list(GROUPE_ATTAQUES["cibles"])

    def quand(self, par):
        """« repos:<clé> », sous la clé que ce repos a dans le pack."""
        if isinstance(par, str) and par.startswith("repos:"):
            return "repos:" + self.rapport.repos.get(par[6:], par[6:])
        return par

    def effet(self, e, fige=False):
        self.bonus(e.get("bonus"), fige)
        if (d := e.get("duree")) and d.get("repos"):
            d["repos"] = self.rapport.repos.get(d["repos"], d["repos"])

    def chiffres(self, o):
        """Une ligne d'inventaire, ou les chiffres d'une fiche « Objet »."""
        if o.get("emplacement"):
            o["emplacement"] = self.rapport.emplacements.get(o["emplacement"], o["emplacement"])
        self.bonus(o.get("bonus"))
        if a := o.get("arme"):
            a["type"] = TYPES_ATTAQUE.get(a.get("type") or "C", a.get("type"))
        u = o.get("utilisation") or {}
        if u.get("effet"):
            self.effet(u["effet"])
        if (c := u.get("charges")) and c.get("recharge"):
            c["recharge"] = self.quand(c["recharge"])

    def feuille(self, f):
        self.reprendre_equipement(f)
        valeurs = f.pop("valeurs", None) or {}
        if f.get("crit") == 20:  # « critique sur » : 0 est le maximum du dé, quel qu'il soit (donnees 11)
            f["crit"] = 0
        f["carac"] = {c: valeurs.get(c.upper()) or 0 for c, _ in CARACS}
        f["ressources"] = {"pv": {"actuel": f.pop("pv_actuel", None), "max": f.pop("pv", None) or 0},
                           **{k: {"actuel": f.pop(k, None) or 0, "max": f.pop(k + "_max", None) or 0}
                              for k in ("pm", "pc", "pr")}}
        f["champs"] = {"dv": f.pop("dv", None) or "", "carac_magie": (f.pop("carac_magie", None) or "").lower(),
                       "rd": f.pop("rd", None) or 0}
        attaques = f.pop("att_divers", None) or {}
        f["divers"] = sans_vides({"defense": f.pop("def_divers", None), "initiative": f.pop("init_divers", None),
                                  **{"att_" + c: attaques.get(lettre) for c, _, lettre in ATTAQUES}})
        for k in ("defense", "init", "effets"):
            f.pop(k, None)
        for a in f.get("attaques") or []:
            a["type"] = TYPES_ATTAQUE.get(a.get("type") or "C", a.get("type"))
        for o in f.get("inventaire") or []:
            self.chiffres(o)
        for e in f.get("effets_actifs") or []:
            self.effet(e, fige=True)
        for u in (f.get("utilisations") or {}).values():
            u["par"] = self.quand(u.get("par"))
        for u in f.get("usages") or []:
            if change := sans_vides({k: u.pop(k, None) for k in ("pv", "pm")}):
                u["change"] = change
            if u.get("ligne"):
                self.chiffres(u["ligne"])
            for e in u.get("remplaces") or []:
                self.effet(e, fige=True)
        for m in f.get("niveaux") or []:
            pv, jet, pm = m.pop("pv", None) or 0, m.pop("jet", None), m.pop("pm", None)
            m["gains"] = [{"ressource": "pv", "valeur": pv, **sans_vides({"jet": jet})}]
            if pm:
                m["gains"].append({"ressource": "pm", "valeur": pm})

    def reprendre_equipement(self, f):
        """Avant l'inventaire (modèle 5 et avant) : un texte d'équipement, une armure et un bouclier."""
        texte, armure, bouclier = (f.pop(k, None) for k in ("equipement", "armure", "bouclier"))
        if "inventaire" in f:
            return
        lignes = []
        for p, nom, place in ((armure, "Armure", "corps"), (bouclier, "Bouclier", "main_secondaire")):
            if p and ((p.get("nom") or "").strip() or p.get("bonus")):
                o = {"nom": (p.get("nom") or "").strip() or nom, "quantite": 1, "porte": True, "emplacement": place}
                if p.get("bonus"):
                    o["bonus"] = [{"cible": "def", "valeur": min(20, max(-20, p["bonus"]))}]
                lignes.append(o)
        for ligne in (texte or "").split("\n"):
            ligne = re.sub(r"^[-*•·]\s*", "", ligne.strip()).strip()
            if not ligne:
                continue
            nom, quantite = ligne, 1
            if m := re.match(r"^([0-9]{1,4})\s*[x×]?\s+(.+)$", ligne):
                quantite, nom = int(m[1]), m[2]
            elif m := re.match(r"^(.+?)\s*\(?[x×]\s*([0-9]{1,4})\)?$", ligne):
                nom, quantite = m[1], int(m[2])
            o = {"nom": nom[:120], "quantite": quantite}
            if len(nom) > 120:
                o["notes"] = ligne
            lignes.append(o)
        f["inventaire"] = [{"id": i, **o} for i, o in enumerate(lignes, 1)]

    def creature(self, m):
        """Un monstre du bestiaire, ou un combattant : ses chiffres vont dans « valeurs », sous leur nom
        dans une formule du pack ; ses attaques prennent la clé de leur type."""
        v = m.setdefault("valeurs", {})
        for k, cle in (("defense", "v.defense"), ("init", "v.initiative"), ("rd", "champ.rd"), ("sag", "carac.sag")):
            if (n := m.pop(k, None)) is not None:
                v[cle] = n
        for k, n in (m.pop("carac", None) or {}).items():
            v["mod." + k.lower()] = n
        if m.get("superieures"):
            m["superieures"] = [k.lower() for k in m["superieures"]]
        for a in m.get("attaques") or []:
            a["type"] = TYPES_ATTAQUE.get(a.get("type") or "C", a.get("type"))

    def combat(self, st):
        """Un combat terminé : son bilan reste tel quel ; le dernier jet affiché ne se reprend pas."""
        st["vie"] = "pv"
        st["resultat"] = st["test"] = None
        for c in (st.get("cbts") or {}).values():
            self.creature(c)
            r = c["ressources"] = {}
            for k, haut in (("pc", None), ("pm", "pmMax")):
                n = c.pop(k, None) or 0
                r[k] = {"actuel": n, "max": max(n, c.pop(haut, None) or 0) if haut else n}
            for a in c.get("actives") or []:
                if a.get("par"):
                    a["par"] = self.quand(a["par"])
                x = a.get("action")
                if x:
                    if n := x.pop("cout_pm", None):
                        x["cout"] = {"pm": n}
                    if x.get("attaque"):
                        x["attaque"] = TYPES_ATTAQUE.get(x["attaque"], x["attaque"])
            for e in c.get("effets") or []:
                self.effet(e, fige=True)
        for e in st.get("evts") or []:
            if e.get("t") == "atk" and e.get("v") == "miss" and self.echec_naturel and e.get("nat") == self.echec_naturel:
                e["ec"] = True


def reecrire(db, table, cle, changer, ou="", *valeurs):
    """Repasse chaque JSON « data » de la table par changer ; rend leur nombre."""
    lignes = db.execute(f"SELECT {cle}, data FROM {table} {ou}", valeurs).fetchall()
    for i, data in lignes:
        x = json.loads(data)
        changer(x)
        db.execute(f"UPDATE {table} SET data=? WHERE {cle}=?", (compact(x), i))
    return len(lignes)


def convertir_feuilles(db, pack, rapport, echec_naturel=0):
    """Feuilles, fiches « Objet », monstres et combats : les anciens noms deviennent les clés du pack."""
    t = Feuilles(rapport, echec_naturel)
    origines = {x["cle"] for x in pack["parcours"]["types"] if not x.get("champ_pj")}
    imposees = any(x.get("origine") for x in pack["parcours"]["types"])
    inconnues = []

    def feuille(f):
        for v in f.get("voies") or []:
            if imposees and v.get("origine") and v["origine"] not in origines:
                inconnues.append(v.get("nom") or v["origine"])
        t.feuille(f)

    def objet(data):
        if isinstance(data.get("equipement"), dict):
            t.chiffres(data["equipement"])

    comptes = []
    if table_existe(db, "feuilles"):
        comptes.append((reecrire(db, "feuilles", "entite", feuille), "feuilles"))
    if table_existe(db, "entites"):
        comptes.append((reecrire(db, "entites", "id", objet, "WHERE type='objet'"), "objets"))
    comptes.append((reecrire(db, "documents", "id", t.creature, "WHERE coll=?", "monstres"), "monstres"))
    comptes.append((reecrire(db, "documents", "id", t.combat, "WHERE coll=?", "combats"), "combats"))
    rapport.comptes += [f"{n} {quoi} sous les clés du pack" for n, quoi in comptes]
    if inconnues:
        rapport.perte(f"{len(inconnues)} voies de feuilles ont une origine absente du pack", *inconnues)


def etat_de_synchro(db, rapport):
    """La copie convertie repart sans liaison : les champs relevés ne correspondent plus à l'univers, le
    serveur sera converti de son côté et la liaison refaite. Les identifiants sont gardés tels quels."""
    def entier(cle):
        return int(meta(db, cle) or 0)

    if table_existe(db, "sync_etat") and meta(db, "sync_envoye") is not None:
        n = db.execute("SELECT COUNT(*) FROM sync_etat WHERE seq > ?", (entier("sync_envoye"),)).fetchone()[0]
        if n:
            rapport.notes.append(f"ATTENTION : {n} changements relevés n'avaient pas été envoyés au serveur")
    for table, quoi in (("sync_conflits", "conflits non tranchés"), ("sync_recus", "changements reçus en attente")):
        if table_existe(db, table):
            n = db.execute(f"SELECT COUNT(*) FROM {table}").fetchone()[0]
            if n:
                rapport.perte(f"{n} {quoi} : abandonnés avec la liaison (ils restent dans l'original)")
    relie = meta(db, "replique") is not None or meta(db, "sync_repliques") is not None
    for table in ("sync_etat", "sync_conflits", "sync_recus"):
        if table_existe(db, table):
            db.execute(f"DELETE FROM {table}")
    db.execute("DELETE FROM meta WHERE cle IN ('replique','sync_curseur','sync_envoye','sync_seq','sync_repliques')")
    if relie:
        rapport.notes.append("liaison retirée (numéro de copie, curseurs, copies inscrites, relevé). Synchronisez "
                             "AVANT de convertir ; l'identifiant de l'univers est gardé : retirez la liaison sur le "
                             "bureau (Mes univers) avant d'y ouvrir ce fichier")


def ecrire_univers(db, pack, elements, rapport):
    anciens = {i for (i,) in db.execute("SELECT id FROM documents WHERE coll IN (?,?,?)", COLLECTIONS)}
    replique = int(meta(db, "replique") or 0)
    etat_de_synchro(db, rapport)
    maintenant = time.time()
    base, taille = 0, 1 << 40

    def prochain(table):
        m = db.execute(f"SELECT COALESCE(MAX(id), ?) FROM {table} WHERE id > ? AND id < ?",
                       (base, base, base + taille)).fetchone()[0]
        return m + 1

    for i, e in elements:
        if i is not None:
            db.execute("UPDATE documents SET coll='parcours', data=?, modifie=? WHERE id=?",
                       (compact(e), maintenant, i))
            anciens.discard(i)
        else:
            db.execute("INSERT INTO documents (id, coll, data, cree, modifie) VALUES (?,?,?,?,?)",
                       (prochain("documents"), "parcours", compact(e), maintenant, maintenant))
    if anciens:
        raise Impossible("des éléments de la bibliothèque n'ont pas été repris")
    db.execute("DELETE FROM meta WHERE cle IN ('regles','reference')")
    for k, v in (("pack", compact(pack)), ("version_donnees", str(VERSION_DONNEES)),
                 ("version_modele", str(VERSION_MODELE))):
        db.execute("INSERT OR REPLACE INTO meta (cle, valeur) VALUES (?,?)", (k, v))
    if table_existe(db, "journal"):
        db.execute("INSERT INTO journal (id, quand, action, entite, nom, detail, auteur) VALUES (?,?,?,NULL,?,?,?)",
                   (prochain("journal"), maintenant, "conversion", "",
                    "règles, profils et voies convertis en pack système", "convertir_pack"))
    if replique:
        rapport.notes.append("les identifiants créés par l'ancienne copie sont gardés (plage inchangée)")


def convertir(univers, sortie, regles=None, profils=None, cle="cof", titre="", bestiaire=None):
    """Écrit sortie/pack.json et sortie/<nom de l'univers> ; rend le rapport."""
    univers, sortie = Path(univers), Path(sortie)
    if not univers.is_file():
        raise Impossible("univers introuvable")
    if not re.fullmatch(r"[a-z][a-z0-9_]{0,39}", cle):
        raise Impossible("clé du pack mal formée")
    refuser_combats_en_cours(univers)
    fichier_regles = lire_json(regles, ("cof-dm-regles",), "fichier de règles") if regles else None
    fichier_profils = None
    if profils:
        fichier_profils = lire_json(profils, ("cof-dm-reference", "tracker-cof-reference", None),
                                    "fichier de profils et voies")
    sortie.mkdir(parents=True, exist_ok=True)
    chemin_pack, chemin_univers = sortie / "pack.json", sortie / univers.name
    chemin_bestiaire = sortie / "bestiaire.json"
    for c in (chemin_pack, chemin_univers, *([chemin_bestiaire] if bestiaire else [])):
        if os.path.lexists(c):
            raise Impossible(f"{c} existe déjà : rien n'est écrasé")
    rapport = Rapport()
    ecrits, db = [], None
    try:
        db = ouvrir_copie(univers, chemin_univers)
        ecrits.append(chemin_univers)
        verifier_univers(db)
        regles_univers = json.loads(meta(db, "regles") or "null")
        fusion = fusionner_regles(regles_univers, fichier_regles, rapport)
        collections = lire_collections(db, fichier_profils, rapport)
        pack, elements = construire(fusion, collections, cle, titre, rapport)
        convertir_feuilles(db, pack, rapport, (fusion.get("combat") or {}).get("echec_naturel") or 0)
        complet = dict(pack, parcours=dict(pack["parcours"], elements=[e for _, e in elements]))
        ecrire_univers(db, pack, elements, rapport)
        db.commit()
        db.execute("VACUUM")
        for t in [x["cle"] for x in pack["parcours"]["types"]]:
            rapport.comptes.append(f"éléments de type « {t} » : {sum(e['type'] == t for _, e in elements)}")
        rapport.comptes.append(f"états de combat : {len((pack.get('combat') or {}).get('etats', []))}")
        c = pack.get("creatures") or {}
        rapport.comptes.append(f"créateur : {len(c.get('modeles', []))} modèles, {len(c.get('ajouts', []))} ajouts")
        with open(chemin_pack, "x", encoding="utf-8") as f:
            ecrits.append(chemin_pack)
            json.dump(complet, f, ensure_ascii=False, indent=1)
        if bestiaire:
            n = convertir_bestiaire(bestiaire, chemin_bestiaire)
            ecrits.append(chemin_bestiaire)
            rapport.comptes.append(f"{n} monstres du fichier de bestiaire")
    except BaseException:
        if db:
            db.close()
        for c in ecrits:
            c.unlink(missing_ok=True)
        raise
    db.close()
    return rapport


def main(argv=None):
    a = argparse.ArgumentParser(description="Convertit un univers COF DM en pack système (les entrées ne sont pas modifiées).")
    a.add_argument("univers", help="fichier .cofdm d'ancien format")
    a.add_argument("--regles", help="fichier cof-dm-regles : il fait foi, l'univers ne fait que compléter")
    a.add_argument("--profils", help="fichier de profils et voies (s'ils manquent à l'univers)")
    a.add_argument("--bestiaire", help="fichier de monstres à importer ensuite : converti dans bestiaire.json")
    a.add_argument("--sortie", required=True, help="dossier où écrire le pack et la copie convertie")
    a.add_argument("--cle", default="cof", help="identité du système dans le pack (cof)")
    a.add_argument("--titre", default="", help="titre du pack (celui du fichier de règles)")
    o = a.parse_args(argv)
    try:
        rapport = convertir(o.univers, o.sortie, o.regles, o.profils, o.cle, o.titre, o.bestiaire)
    except (Impossible, OSError, ValueError, sqlite3.Error) as e:
        print(f"Conversion impossible : {e}", file=sys.stderr)
        return 1
    print(rapport.texte())
    return 0


if __name__ == "__main__":
    sys.exit(main())
