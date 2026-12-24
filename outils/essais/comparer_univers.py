"""Compare les chiffres d'univers au format 1.7.1 avant et après leur conversion en pack système.

    python3 -I outils/essais/comparer_univers.py <dossier> [--regles regles.json] [--profils profils.json]
        [--v171 <binaire 1.7.1>] [--branche <binaire>] [--sortie <dossier du rapport>] [--garder]

Pour chaque .cofdm du dossier (format 1.7.1 : version_donnees 7, version_modele 15), l'outil travaille sur
des copies, jamais sur l'original (il en vérifie l'empreinte SHA-256 avant et après) :

  - copie A : ouverte par la 1.7.1, qui fait foi ;
  - copie R : convertie par outils/convertir_pack.py avec --regles et --profils (comme le fera le MJ) ;
  - copie U : convertie sans aucun fichier (l'univers seul). Sans --regles, R est U.

R et U sont ouvertes par la version de la branche. Tout se lit par des GET (aucune écriture) : feuilles
des PJ (bourse comprise), monstres du bestiaire, butins et pots communs. Chaque chiffre est ramené aux mêmes noms des deux côtés, puis classé :

  - défaut      : U diffère de la 1.7.1 (la conversion seule change le chiffre), ou l'élément manque ;
  - dû aux règles : U égale la 1.7.1 mais R diffère (le fichier de règles donné change le chiffre).

« Critique sur » : 0 dans le nouveau format dit « le maximum du dé », 20 en 1.7.1 ; les deux sont égaux ici.
Ce que la 1.7.1 n'avait pas (types de dégâts, parts, résistances, zones) doit manquer après la conversion :
en trouver est un défaut.

Code de sortie : 1 s'il y a au moins un défaut (ou une erreur imprévue), 2 pour une erreur d'usage, 0 sinon.
Rien n'est écrit dans <dossier>.
"""

import argparse
import contextlib
import hashlib
import json
import shutil
import socket
import sqlite3
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request
from pathlib import Path
from urllib.parse import quote

OUTILS = Path(__file__).resolve().parent.parent
RACINE = OUTILS.parent
sys.path.insert(0, str(OUTILS))

import convertir_pack as cp  # noqa: E402

ABSENT = "(absent)"
TAGS = "sqlite_fts5 nogui"
CARACS = ["FOR", "DEX", "CON", "INT", "SAG", "CHA"]
LETTRES = {"contact": "C", "distance": "D", "magie": "M"}


class Echec(Exception):
    """Une erreur propre à un univers (binaire, serveur, lecture) : il est rapporté, les autres continuent."""


# ---------------------------------------------------------------- projections

def entier(v, defaut=0):
    return v if isinstance(v, (int, float)) and not isinstance(v, bool) else defaut


def critique(x):
    """« Critique sur » tel qu'il se compare : le nouveau format range 0 pour le maximum du dé (d20)."""
    c = x.get("crit", ABSENT)
    return 20 if c == 0 and not isinstance(c, bool) else c


def nouveautes(x):
    """Ce que seul le nouveau format connaît, sur une feuille ou un monstre : rien, après une conversion."""
    p = {"resistances": x.get("resistances_effectives") or x.get("resistances") or []}
    for a in x.get("attaques") or []:
        if isinstance(a, dict):
            for k in ("type_degats", "parts", "zone"):
                if a.get(k):
                    p[f"att.{a.get('nom') or '?'}.{k}"] = a[k]
    return {k: json.dumps(v, ensure_ascii=False, sort_keys=True) for k, v in p.items() if v}


def pieces(x, prefixe="pieces"):
    """Les pièces d'une bourse, d'un pot ou d'un butin, par monnaie ; un zéro ne se compare pas."""
    return {f"{prefixe}.{k}": n for k, n in (x or {}).items() if n}


def pot_projeter(pot):
    """Un pot commun : ses pièces, celles de ses propositions et de son historique, ses objets."""
    p = pieces(pot.get("pieces"))
    p["objets"] = sum(entier(o.get("quantite")) for o in pot.get("objets") or [])
    for nom in ("propositions", "historique"):
        for x in pot.get(nom) or []:
            p.update(pieces(x.get("pieces"), f"{nom}.{x.get('id')}"))
    return p


def attaques_projetees(liste, lettre_de, sans_magie):
    """Les attaques par nom (le même nom revenant : nom#2), avec type, bonus et dégâts. Une attaque de
    magie d'une feuille sans caractéristique de magie ne s'emploie pas : elle n'est pas comparée."""
    out, vus = {}, {}
    for a in liste or []:
        if not isinstance(a, dict):
            continue
        lettre = lettre_de(a.get("type"))
        if sans_magie and lettre == "M":
            continue
        nom = a.get("nom") or "?"
        vus[nom] = vus.get(nom, 0) + 1
        cle = nom if vus[nom] == 1 else f"{nom}#{vus[nom]}"
        out[f"att.{cle}.type"] = lettre
        out[f"att.{cle}.bonus"] = a.get("bonus", ABSENT)
        out[f"att.{cle}.dm"] = a.get("dm_total") or a.get("dm") or ""
    return out


def feuille_avant(f):
    """La feuille de la 1.7.1 : les totaux sont ceux des routes (PvMax, PmMaxTotal, RdTotal, ValeurTotale :
    la valeur saisie plus effets.bonus)."""
    bonus = (f.get("effets") or {}).get("bonus") or {}
    valeurs = f.get("valeurs") or {}
    carac = f.get("carac") or {}
    p = {"def": f.get("defense", ABSENT), "init": f.get("init", ABSENT), "crit": critique(f),
         "rd": entier(f.get("rd")) + entier(bonus.get("rd")),
         "pv_max": entier(f.get("pv")) + entier(bonus.get("pv")),
         "pm_max": entier(f.get("pm_max")) + entier(bonus.get("pm")),
         "pc_max": f.get("pc_max", ABSENT), "pr_max": f.get("pr_max", ABSENT),
         "pv_actuel": f.get("pv_actuel", ABSENT), "pm": f.get("pm", ABSENT),
         "pc": f.get("pc", ABSENT), "pr": f.get("pr", ABSENT)}
    for k in CARACS:
        p[f"val.{k}"] = valeurs.get(k, ABSENT)
        p[f"mod.{k}"] = carac.get(k, ABSENT)
        p[f"tot.{k}"] = entier(valeurs.get(k)) + entier(bonus.get(k)) if k in valeurs else ABSENT
    base = (f.get("effets") or {}).get("base")
    if base:  # les bonus d'attaque par type ne se lisent que sur une feuille qui a des effets
        for lettre in "CDM":
            if lettre == "M" and not f.get("carac_magie"):
                continue
            n = base.get(f"att_{lettre}")
            if n is not None:
                p[f"att_{lettre}"] = entier(n) + entier(bonus.get(f"att_{lettre}"))
    p.update(attaques_projetees(f.get("attaques"), lambda t: t, not f.get("carac_magie")))
    p.update(pieces(f.get("bourse"), "bourse"))
    return p


def feuille_apres(f):
    """La feuille au format du pack : ce que fait `vueFeuille` (valeurs calculées, ressources, attaques)."""
    v = f.get("valeurs") or {}
    r = f.get("ressources") or {}

    def ressource(cle, champ):
        return (r.get(cle) or {}).get(champ, ABSENT) if cle in r else ABSENT

    p = {"def": v.get("v.defense", ABSENT), "init": v.get("v.initiative", ABSENT), "crit": critique(f),
         "rd": v.get("champ.rd", ABSENT), "pv_max": v.get("ressource.pv.max", ABSENT),
         "pm_max": v.get("ressource.pm.max", ABSENT), "pc_max": v.get("ressource.pc.max", ABSENT),
         "pr_max": v.get("ressource.pr.max", ABSENT), "pv_actuel": ressource("pv", "actuel"),
         "pm": ressource("pm", "actuel"), "pc": ressource("pc", "actuel"), "pr": ressource("pr", "actuel")}
    for k in CARACS:
        m = k.lower()
        p[f"val.{k}"] = (f.get("carac") or {}).get(m, ABSENT)
        p[f"mod.{k}"] = v.get(f"mod.{m}", ABSENT)
        p[f"tot.{k}"] = v.get(f"carac.{m}", ABSENT)
    for lettre, cle in (("C", "contact"), ("D", "distance"), ("M", "magie")):
        p[f"att_{lettre}"] = v.get(f"v.att_{cle}", ABSENT)
    sans_magie = not (f.get("champs") or {}).get("carac_magie")
    p.update(attaques_projetees(f.get("attaques"), lambda t: LETTRES.get(t, t), sans_magie))
    p.update(pieces(f.get("bourse"), "bourse"))
    p.update(nouveautes(f))
    return p


def feuille_projeter(f, avant):
    return feuille_avant(f) if avant else feuille_apres(f)


def harmoniser_att(pa, pb):
    """Les bonus d'attaque par type (att_C…) ne se lisent côté 1.7.1 que sur une feuille à effets : sans eux,
    le chiffre n'a de sens que d'un côté et n'est pas comparé."""
    for lettre in "CDM":
        if f"att_{lettre}" not in pa:
            pb.pop(f"att_{lettre}", None)
    return pb


def monstre_avant(m):
    """Un monstre du bestiaire tel que la route le rend : un chiffre absent reste absent des deux côtés (les
    monstres rangés par l'API ont tous leurs chiffres)."""
    c = m.get("carac") or {}
    p = {"pv": m.get("pv", ABSENT), "crit": critique(m), "def": m.get("defense", ABSENT),
         "init": m.get("init", ABSENT), "rd": m.get("rd", ABSENT),
         "superieures": ",".join(sorted(str(x).upper() for x in m.get("superieures") or []))}
    for k in CARACS:
        p[f"mod.{k}"] = c.get(k, ABSENT)
    p.update(attaques_projetees(m.get("attaques"), lambda t: t, False))
    return p


def monstre_apres(m):
    v = m.get("valeurs") or {}
    p = {"pv": m.get("pv", ABSENT), "crit": critique(m), "def": v.get("v.defense", ABSENT),
         "init": v.get("v.initiative", ABSENT), "rd": v.get("champ.rd", ABSENT),
         "superieures": ",".join(sorted(str(x).upper() for x in m.get("superieures") or []))}
    for k in CARACS:
        p[f"mod.{k}"] = v.get(f"mod.{k.lower()}", ABSENT)
    p.update(attaques_projetees(m.get("attaques"), lambda t: LETTRES.get(t, t), False))
    p.update(nouveautes(m))
    return p


# ---------------------------------------------------------------- classement

def egal(a, b):
    if isinstance(a, (int, float)) and isinstance(b, (int, float)) and not isinstance(a, bool) and not isinstance(b, bool):
        return a == b
    return type(a) is type(b) and a == b


def classer(element, p171, pr, pu):
    """Les écarts d'un élément. Chaque projection est un dict de chiffres, ou None si l'élément manque de ce
    côté (son chiffre vaut alors « (élément absent) »)."""
    if p171 is None:
        return []  # absent de la 1.7.1 : rien à comparer
    ecarts = []
    manque = "(élément absent)"
    cles = sorted({k for p in (p171, pr, pu) if p for k in p})
    for k in cles:
        a = p171.get(k, ABSENT)
        r = manque if pr is None else pr.get(k, ABSENT)
        u = manque if pu is None else pu.get(k, ABSENT)
        if egal(u, a) and egal(r, a):
            continue
        classe = "regles" if egal(u, a) else "defaut"
        ecarts.append({"element": element, "chiffre": k, "v171": a, "R": r, "U": u, "classe": classe})
    return ecarts


def rapprocher(avant, apres):
    """Les éléments d'un côté vus de l'autre : par identifiant, sinon par nom s'il est unique."""
    out = {}
    noms = {}
    for i, x in apres.items():
        noms.setdefault(x["nom"], []).append(i)
    for i, x in avant.items():
        if i in apres:
            out[i] = apres[i]
        elif len(noms.get(x["nom"], [])) == 1:
            out[i] = apres[noms[x["nom"]][0]]
        else:
            out[i] = None
    return out


# ---------------------------------------------------------------- serveurs

def port_libre():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


def http_get(base, chemin):
    try:
        with urllib.request.urlopen(base + chemin, timeout=60) as r:
            return json.loads(r.read().decode("utf-8"))
    except urllib.error.HTTPError as e:
        raise Echec(f"GET {chemin} : {e.code} {e.read()[:200].decode('utf-8', 'replace')}") from None
    except (urllib.error.URLError, OSError, ValueError) as e:
        raise Echec(f"GET {chemin} : {e}") from None


@contextlib.contextmanager
def serveur(binaire, univers, dossier):
    """Lance le binaire sur 127.0.0.1 et l'arrête toujours, même en cas d'erreur."""
    dossier = Path(dossier)
    (dossier / "donnees").mkdir(parents=True)
    port = port_libre()
    base = f"http://127.0.0.1:{port}"
    journal = open(dossier / "serveur.log", "wb")
    proc = None
    try:
        proc = subprocess.Popen([str(binaire), "-headless", "-data", str(dossier / "donnees"), "-univers", str(univers),
                                 "-port", str(port)], stdin=subprocess.DEVNULL, stdout=journal, stderr=journal)
        limite = time.time() + 60
        while True:
            if proc.poll() is not None:
                journal.flush()
                raise Echec(f"{Path(binaire).name} s'est arrêté : " + (dossier / "serveur.log").read_text("utf-8", "replace")[-300:].strip())
            try:
                with urllib.request.urlopen(base + "/api/sante", timeout=2) as r:
                    if r.status == 200:
                        break
            except (urllib.error.URLError, OSError):
                pass
            if time.time() > limite:
                raise Echec(f"{Path(binaire).name} ne répond pas sur le port {port}")
            time.sleep(0.2)
        yield base
    finally:
        if proc is not None:
            proc.terminate()
            try:
                proc.wait(15)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()
        journal.close()


def lire_univers_ouvert(base, avant):
    """Feuilles des PJ, monstres, butins et pots, projetés : {"pj": {id: {nom, chiffres}}, "monstres": {…},
    "butins": {…}, "pots": {…}}. Seulement des GET."""
    pjs = {}
    for e in http_get(base, "/api/entites?type=pj"):
        f = http_get(base, f"/api/entites/{e['id']}/feuille")
        if f.get("existe") is False:
            continue  # un PJ sans feuille n'a rien à comparer
        pjs[e["id"]] = {"nom": e["nom"], "chiffres": feuille_projeter(f, avant)}
    monstres = {}
    for m in http_get(base, "/api/bestiaire"):
        d = http_get(base, f"/api/bestiaire/{m['id']}")
        monstres[d["id"]] = {"nom": d.get("nom", ""), "chiffres": (monstre_avant if avant else monstre_apres)(d)}
    butins, pots = {}, {}
    if any(x["cle"] == "butin" and x["active"] for x in http_get(base, "/api/fonctionnalites")):
        for t in http_get(base, "/api/schema")["types"]:
            champs = [c["cle"] for c in t.get("champs") or [] if c.get("genre") == "butin"]
            for e in http_get(base, f"/api/entites?type={quote(t['cle'])}") if champs else []:
                data = http_get(base, f"/api/entites/{e['id']}").get("data") or {}
                p = {}
                for c in champs:
                    b = data.get(c) or {}
                    p.update(pieces(b.get("pieces"), c))
                    p[f"{c}.objets"] = sum(entier(o.get("quantite"), 1) for o in b.get("objets") or [])
                butins[e["id"]] = {"nom": e["nom"], "chiffres": p}
        for e in http_get(base, "/api/entites?type=campagne"):
            pots[e["id"]] = {"nom": e["nom"], "chiffres": pot_projeter(http_get(base, f"/api/campagnes/{e['id']}/pot"))}
    return {"pj": pjs, "monstres": monstres, "butins": butins, "pots": pots}


# ---------------------------------------------------------------- compilation

def compiler_v171(cache):
    """Compile le tag v1.7.1 dans un arbre séparé, retiré ensuite."""
    arbre, binaire = Path(cache) / "arbre-v171", Path(cache) / "cof-dm-v171"
    git = subprocess.run(["git", "-C", str(RACINE), "worktree", "add", "--detach", str(arbre), "v1.7.1"],
                         capture_output=True, text=True)
    if git.returncode:
        raise Echec("git worktree add v1.7.1 : " + git.stderr.strip()[-300:])
    try:
        compiler(arbre, binaire)
    finally:
        subprocess.run(["git", "-C", str(RACINE), "worktree", "remove", "--force", str(arbre)], capture_output=True)
        subprocess.run(["git", "-C", str(RACINE), "worktree", "prune"], capture_output=True)
    return binaire


def compiler(source, binaire):
    r = subprocess.run(["go", "build", "-tags", TAGS, "-o", str(binaire), "."], cwd=source, capture_output=True, text=True)
    if r.returncode:
        raise Echec("go build : " + (r.stderr or r.stdout).strip()[-600:])
    return binaire


# ---------------------------------------------------------------- un univers

def empreinte(chemin):
    h = hashlib.sha256()
    with open(chemin, "rb") as f:
        for bloc in iter(lambda: f.read(1 << 20), b""):
            h.update(bloc)
    return h.hexdigest()


def lire_versions(chemin):
    """(version_donnees, version_modele) lues en lecture seule, ou une raison de l'ignorer."""
    uri = "file:" + quote(str(Path(chemin).resolve())) + "?mode=ro"
    try:
        db = sqlite3.connect(uri, uri=True)
        try:
            def meta(c):
                ligne = db.execute("SELECT valeur FROM meta WHERE cle=?", (c,)).fetchone()
                return ligne[0] if ligne else None
            return int(meta("version_donnees") or 0), int(meta("version_modele") or 0), meta("pack") is not None
        finally:
            db.close()
    except (sqlite3.Error, ValueError) as e:
        raise Echec(f"fichier illisible : {e}") from None


def convertir_dans(copie, sortie, regles, profils):
    """Convertit une copie ; rend (chemin de l'univers converti, rapport)."""
    rapport = cp.convertir(copie, sortie, regles, profils)
    return Path(sortie) / Path(copie).name, rapport


def rapport_json(r):
    return {"sources": list(r.sources), "pertes": [r.avec_noms(m) for m in r.pertes], "notes": list(r.notes)}


def comparer_un(chemin, travail, ctx):
    """Le résultat d'un univers : {"statut": "compare"|"ignore"|"non_converti"|"erreur", …}."""
    chemin = Path(chemin)
    res = {"univers": chemin.name}
    try:
        donnees, modele, avec_pack = lire_versions(chemin)
    except Echec as e:
        return {**res, "statut": "ignore", "raison": str(e)}
    if donnees != cp.VERSION_DONNEES_LUE or modele != cp.VERSION_MODELE_LUE or avec_pack:
        return {**res, "statut": "ignore",
                "raison": f"pas au format 1.7.1 (données {donnees}, modèle {modele}"
                          f"{', pack déjà présent' if avec_pack else ''} ; attendu {cp.VERSION_DONNEES_LUE} et {cp.VERSION_MODELE_LUE})"}
    avant_sha = empreinte(chemin)
    travail = Path(travail)
    copie = travail / "A" / chemin.name
    copie.parent.mkdir(parents=True)
    shutil.copyfile(chemin, copie)
    try:
        sortie_u = travail / "U"
        univers_u, rapport_u = convertir_dans(copie, sortie_u, None, None)
        if ctx["regles"] or ctx["profils"]:
            univers_r, rapport_r = convertir_dans(copie, travail / "R", ctx["regles"], ctx["profils"])
        else:
            univers_r, rapport_r = univers_u, rapport_u
    except cp.Impossible as e:
        return {**res, "statut": "non_converti", "raison": str(e)}
    except (OSError, ValueError, sqlite3.Error) as e:
        return {**res, "statut": "non_converti", "raison": f"conversion impossible : {e}"}
    try:
        with serveur(ctx["v171"], copie, travail / "s171") as base:
            lu_a = lire_univers_ouvert(base, True)
        with serveur(ctx["branche"], univers_u, travail / "sU") as base:
            lu_u = lire_univers_ouvert(base, False)
        if univers_r == univers_u:
            lu_r = lu_u
        else:
            with serveur(ctx["branche"], univers_r, travail / "sR") as base:
                lu_r = lire_univers_ouvert(base, False)
    except Echec as e:
        return {**res, "statut": "erreur", "raison": str(e)}
    if empreinte(chemin) != avant_sha:
        return {**res, "statut": "erreur", "raison": "l'original a changé pendant la comparaison"}
    ecarts, comptes = [], {}
    for genre, etiquette in (("pj", "PJ"), ("monstres", "monstre"), ("butins", "butin de"), ("pots", "pot de")):
        vus_r, vus_u = rapprocher(lu_a[genre], lu_r[genre]), rapprocher(lu_a[genre], lu_u[genre])
        comptes[genre] = len(lu_a[genre])
        for i, x in lu_a[genre].items():
            r, u = vus_r[i], vus_u[i]
            pu = harmoniser_att(x["chiffres"], u["chiffres"]) if u else None
            pr = harmoniser_att(x["chiffres"], r["chiffres"]) if r else None
            ecarts += classer(f"{etiquette} {x['nom']} (n° {i})", x["chiffres"], pr, pu)
    regles = [e for e in ecarts if e["classe"] == "regles"]
    if regles:
        provenances = [s for s in rapport_r.sources if "fichier" in s]
        for e in regles:
            e["provenances"] = provenances
    return {**res, "statut": "compare", "feuilles": comptes["pj"], "monstres": comptes["monstres"],
            "butins": comptes["butins"], "pots": comptes["pots"],
            "defauts": [e for e in ecarts if e["classe"] == "defaut"], "regles": regles,
            "rapport_conversion": {"R": rapport_json(rapport_r), "U": rapport_json(rapport_u)}}


# ---------------------------------------------------------------- sortie

def texte(resultats, sortie):
    lignes = []
    for r in resultats:
        if r["statut"] == "compare":
            lignes.append(f"{r['univers']} : {r['feuilles']} feuilles, {r['monstres']} monstres, "
                          f"{r['butins']} butins, {r['pots']} pots comparés ; "
                          f"{len(r['defauts'])} défauts, {len(r['regles'])} écarts dus aux règles")
            for e in r["defauts"]:
                lignes.append(f"  DÉFAUT {e['element']} / {e['chiffre']} : 1.7.1={e['v171']} R={e['R']} U={e['U']}")
            for e in r["regles"]:
                lignes.append(f"  règles {e['element']} / {e['chiffre']} : 1.7.1={e['v171']} R={e['R']}")
            if r["regles"]:
                for s in dict.fromkeys(s for e in r["regles"] for s in e["provenances"]):
                    lignes.append(f"    provenance : {s}")
        elif r["statut"] == "ignore":
            lignes.append(f"{r['univers']} : ignoré, {r['raison']}")
        elif r["statut"] == "non_converti":
            lignes.append(f"{r['univers']} : non converti, {r['raison']}")
        else:
            lignes.append(f"{r['univers']} : ERREUR, {r['raison']}")
    lignes.append(f"Rapport complet : {Path(sortie) / 'rapport.json'}")
    return "\n".join(lignes)


def code_sortie(resultats):
    return 1 if any(r["statut"] == "erreur" or (r["statut"] == "compare" and r["defauts"]) for r in resultats) else 0


def main(argv=None):
    a = argparse.ArgumentParser(description="Compare les chiffres de la 1.7.1 et de la conversion en pack, univers par univers.")
    a.add_argument("dossier", help="dossier des .cofdm au format 1.7.1 (lus sur des copies)")
    a.add_argument("--regles", help="fichier cof-dm-regles donné à la conversion R")
    a.add_argument("--profils", help="fichier de profils et voies donné à la conversion R")
    a.add_argument("--v171", help="binaire de la 1.7.1 (sinon compilé depuis le tag v1.7.1)")
    a.add_argument("--branche", help="binaire de la branche (sinon compilé depuis l'arbre courant)")
    a.add_argument("--sortie", help="dossier du rapport (sinon le dossier temporaire)")
    a.add_argument("--garder", action="store_true", help="garder le dossier temporaire (copies, journaux, binaires)")
    o = a.parse_args(argv)
    dossier = Path(o.dossier)
    if not dossier.is_dir():
        print(f"{dossier} : dossier introuvable", file=sys.stderr)
        return 2
    for nom in ("regles", "profils", "v171", "branche"):
        if getattr(o, nom) and not Path(getattr(o, nom)).is_file():
            print(f"--{nom} : {getattr(o, nom)} introuvable", file=sys.stderr)
            return 2
    univers = sorted(dossier.glob("*.cofdm"))
    if not univers:
        print(f"aucun fichier .cofdm dans {dossier}", file=sys.stderr)
        return 2
    temp = Path(tempfile.mkdtemp(prefix="comparer_univers_"))
    sortie = Path(o.sortie) if o.sortie else temp / "rapport"
    sortie.mkdir(parents=True, exist_ok=True)
    print(f"Dossier de travail : {temp}")
    try:
        try:
            ctx = {"regles": o.regles, "profils": o.profils, "v171": o.v171, "branche": o.branche}
            if not ctx["v171"]:
                print("Compilation de la 1.7.1…")
                (temp / "bin").mkdir(exist_ok=True)
                ctx["v171"] = compiler_v171(temp / "bin")
            if not ctx["branche"]:
                print("Compilation de la branche…")
                (temp / "bin").mkdir(exist_ok=True)
                ctx["branche"] = compiler(RACINE, temp / "bin" / "cof-dm-branche")
        except Echec as e:
            print(f"Compilation impossible : {e}", file=sys.stderr)
            return 1
        resultats = []
        for i, chemin in enumerate(univers):
            try:
                resultats.append(comparer_un(chemin, temp / f"u{i}", ctx))
            except Exception as e:  # une erreur imprévue sur un univers ne coupe pas les autres
                resultats.append({"univers": chemin.name, "statut": "erreur", "raison": f"{type(e).__name__} : {e}"})
        (sortie / "rapport.json").write_text(json.dumps(resultats, ensure_ascii=False, indent=1), encoding="utf-8")
        print(texte(resultats, sortie))
        return code_sortie(resultats)
    finally:
        if not o.garder:
            for x in temp.iterdir():
                if x != sortie:
                    shutil.rmtree(x, ignore_errors=True)
        else:
            print(f"Dossier de travail gardé : {temp}")


if __name__ == "__main__":
    sys.exit(main())
