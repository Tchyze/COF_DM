"""Essaie l'échange entre un poste et un serveur de versions différentes, avec les vrais programmes.

    python3 -I outils/essais/echange_versions.py --ref v1.8.0-test.75
    python3 -I outils/essais/echange_versions.py --ancien <bureau> <serveur> --neuf <bureau> <serveur>

--ref compile l'ancienne version depuis cette étiquette git (dans un dossier temporaire), et la version de
la branche. Tout se passe sur 127.0.0.1, dans un dossier jetable, avec un univers et un pack inventés.

  A. poste ancien, serveur à jour : l'échange, une nouvelle copie et l'envoi d'un univers sont refusés, des
     deux côtés, avec un message qui dit quoi mettre à jour ; rien ne change ni ici ni là-bas.
  B. poste à jour, serveur ancien : rien ne part du poste, l'envoi est refusé ; le poste reçoit seulement
     (règle de CLAUDE.md et de SUIVI.md, « Bureau et serveur de versions différentes »).
  Puis, dans les deux cas, le côté en retard se met à jour : ce qui attendait part, sans conflit.

Code de sortie : 1 au premier écart.
"""

import argparse
import hashlib
import http.cookiejar
import json
import os
import shutil
import socket
import sqlite3
import subprocess
import tempfile
import time
import urllib.error
import urllib.request
from pathlib import Path

RACINE = Path(__file__).resolve().parent.parent.parent
MDP = "essai-de-versions-ruenem"
TABLES = ("entites", "relations", "feuilles", "documents")


class Echec(Exception):
    pass


def verifier(vrai, texte):
    if not vrai:
        raise Echec(texte)
    print("  OK    " + texte.split(" : ")[0])


def compiler(dossier, sortie, version):
    faits = []
    for nom, tags in (("bureau", "sqlite_fts5 nogui"), ("serveur", "sqlite_fts5 nogui serveur")):
        f = sortie / nom
        subprocess.run(["go", "build", "-tags", tags, "-ldflags", f"-X main.version={version}", "-o", str(f), "."],
                       cwd=dossier, check=True)
        faits.append(f)
    return faits


class Programme:
    """Un COF DM lancé sur ce dossier de données ; il garde ses cookies d'un appel à l'autre."""

    def __init__(self, binaire, donnees, port, serveur=False):
        donnees.mkdir(parents=True, exist_ok=True)
        self.base, self.donnees = f"http://127.0.0.1:{port}", donnees
        self.http = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
        secret = donnees.parent / "mdp-admin"
        secret.write_text("gué-brumeux-quatorze-lanternes")
        self.journal = open(donnees.parent / f"{donnees.name}.log", "ab")
        self.proc = subprocess.Popen([str(binaire), "-headless", "-data", str(donnees), "-port", str(port)] + (["-serveur"] if serveur else []),
                                     stdout=self.journal, stderr=self.journal, env={**os.environ, "COF_DM_ADMIN_MDP_FICHIER": str(secret)})
        for _ in range(150):
            if self.proc.poll() is not None:
                raise Echec(f"{binaire} s'est arrêté au démarrage (voir {self.journal.name})")
            try:
                code, _ = self.appel("GET", "/api/acces")
                if code < 500:
                    return
            except OSError:
                pass
            time.sleep(0.1)
        raise Echec(f"{binaire} ne répond pas")

    def appel(self, methode, url, corps=None, entetes=None):
        r = urllib.request.Request(self.base + url, method=methode, data=None if corps is None else json.dumps(corps).encode(),
                                   headers={"X-COF-DM": "1", "Content-Type": "application/json", **(entetes or {})})
        try:
            with self.http.open(r, timeout=30) as rep:
                brut, code = rep.read(), rep.status
        except urllib.error.HTTPError as e:
            brut, code = e.read(), e.code
        try:
            return code, json.loads(brut)
        except ValueError:
            return code, {}

    def ok(self, methode, url, corps=None):
        code, v = self.appel(methode, url, corps)
        if code >= 300:
            raise Echec(f"{methode} {url} : {code} {v}")
        return v

    def arreter(self):
        if self.proc.poll() is None:
            self.proc.terminate()
            try:
                self.proc.wait(10)
            except subprocess.TimeoutExpired:
                self.proc.kill()
                self.proc.wait()
        self.journal.close()


def port_libre():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


def fichiers(donnees):
    return sorted(p for p in donnees.rglob("*.cofdm") if "sauvegardes" not in p.parts)


def lire(f, requete, *args):
    with sqlite3.connect(f"file:{f}?mode=ro", uri=True) as db:
        return db.execute(requete, args).fetchall()


def fichier_de(donnees, univers):
    for f in fichiers(donnees):
        if lire(f, "SELECT valeur FROM meta WHERE cle='univers_id'") == [(univers,)]:
            return f
    raise Echec(f"univers {univers} introuvable dans {donnees}")


def contenu(donnees, univers):
    """Tout ce qui est au monde dans cet univers (ni les numéros de copie, ni l'heure du dernier échange)."""
    f, out = fichier_de(donnees, univers), {}
    for t in TABLES:
        out[t] = sorted(map(repr, lire(f, f'SELECT * FROM "{t}"')))
    return out


def crit(donnees, univers, pj):
    return json.loads(lire(fichier_de(donnees, univers), "SELECT data FROM feuilles WHERE entite=?", pj)[0][0]).get("crit", 0)


def compte_mj(donnees, univers):
    """Un compte MJ de l'univers, écrit serveur arrêté : le donner par l'administrateur demanderait son second facteur."""
    f = donnees / "comptes.json"
    l = json.loads(f.read_text())
    sel = os.urandom(16)
    k = hashlib.pbkdf2_hmac("sha256", MDP.encode(), sel, 600000, 32)
    l.append({"nom": "meneur", "mdp": f"pbkdf2-sha256$600000${sel.hex()}${k.hex()}", "roles": {u: "mj" for u in univers},
              "version": 1, "cree": time.time(), "graine": os.urandom(8).hex()})
    f.write_text(json.dumps(l))


def essai(binaires, travail, neuf_dabord):
    (vb, vs), (nb, ns) = binaires
    vus, p_srv, p_bur = [], port_libre(), port_libre()
    d_srv, d_bur = travail / "serveur", travail / "bureau"

    def lancer(binaire, donnees, port, serveur=False):
        x = Programme(binaire, donnees, port, serveur)
        vus.append(x)
        if serveur and any(c["nom"] == "meneur" for c in json.loads((donnees / "comptes.json").read_text())):
            x.ok("POST", "/api/acces/connexion", {"nom": "meneur", "mdp": MDP})
        return x

    try:
        # deux univers sur l'ancien serveur : l'un en service, l'autre vide, pour l'envoi
        s = lancer(vs, d_srv, p_srv, True)
        s.arreter()
        plein = lire(fichiers(d_srv)[0], "SELECT valeur FROM meta WHERE cle='univers_id'")[0][0]
        compte_mj(d_srv, [plein])
        s = lancer(vs, d_srv, p_srv, True)
        pack = json.loads((RACINE / "internal/serveur/testdata/etincelles.json").read_text())
        s.ok("PUT", "/api/fonctionnalites", {"feuilles": True})
        s.ok("POST", "/api/pack/import", pack)
        pj = s.ok("POST", "/api/entites", {"type": "pj", "nom": "Aubin"})["id"]
        s.ok("PUT", f"/api/entites/{pj}/feuille", {"crit": 20})
        b = lancer(vb, d_bur, p_bur)
        cnx = {"url": s.base, "nom": "meneur", "mdp": MDP}
        b.ok("POST", "/api/univers/serveur/connexion", cnx)
        b.ok("POST", "/api/univers/serveur/relier", {"univers": plein, "copie": "Portable"})
        verifier(crit(d_srv, plein, pj) == 20 and contenu(d_bur, plein)["entites"] == contenu(d_srv, plein)["entites"],
                 "deux côtés à l'ancienne version, copie reliée")

        # l'un des deux se met à jour, l'autre reste
        if neuf_dabord == "serveur":
            s.arreter()
            s = lancer(ns, d_srv, p_srv, True)
            copies = list((d_srv / "sauvegardes" / plein).glob("*_reprise.cofdm"))
            cote = d_srv
        else:
            b.arreter()
            b = lancer(nb, d_bur, p_bur)
            b.ok("GET", "/api/univers")
            copies = list((d_bur / "sauvegardes" / plein).glob("*_reprise.cofdm"))
            cote = d_bur
        verifier(len(copies) == 1 and crit(cote, plein, pj) == 0 and json.loads(lire(copies[0], "SELECT data FROM feuilles WHERE entite=?", pj)[0][0])["crit"] == 20,
                 "le côté à jour a repris ses données, après sa copie")

        s.ok("POST", "/api/entites", {"type": "lieu", "nom": "Le Gué"})
        b.ok("POST", "/api/entites", {"type": "lieu", "nom": "Fort Boueux"})
        srv, bur = contenu(d_srv, plein), contenu(d_bur, plein)
        code, v = b.appel("POST", "/api/univers/serveur/synchroniser")
        print("        message : " + (v.get("erreur") or v.get("message") or str(v)))
        verifier(contenu(d_srv, plein) == srv, "le serveur n'a pas changé")
        if neuf_dabord == "serveur":
            verifier(code == 200 and v["etat"] == "version" and v["ecart"] == "serveur_recent" and "mettez-la à jour" in v["erreur"], f"l'échange est refusé, dit par le poste : {code} {v}")
            verifier(contenu(d_bur, plein) == bur, "le poste n'a pas changé")
            # le serveur refuse aussi de lui-même, si un poste envoyait sans regarder les numéros
            code, v = s.appel("POST", "/api/sync", {"replique": 1, "curseur": 0, "changements": [{"objet": "entite", "cle": "9", "champ": "*", "valeur": True}]},
                              {"X-COF-Version": "1.8.0-test.75", "X-COF-Protocole": "1", "X-COF-Modele": "19"})
            verifier(code in (409, 426) and contenu(d_srv, plein) == srv, f"l'échange est refusé, dit par le serveur : {code} {v}")
            print(f"        message : {code} {v.get('detail')}")
            autre = lancer(vb, travail / "autre", port_libre())
            autre.ok("POST", "/api/univers/serveur/connexion", cnx)
            code, v = autre.appel("POST", "/api/univers/serveur/relier", {"univers": plein, "copie": "Tour"})
            verifier(code == 409 and "plus récent" in v["detail"], f"une nouvelle copie est refusée : {code} {v}")
        else:
            verifier(code == 200 and v["ecart"] == "bureau_recent" and v["bilan"]["envoyes"] == 0 and v["bilan"]["en_attente"] > 0 and "plus ancien" in v["message"],
                     f"rien ne part du poste, et il le dit : {code} {v}")
            noms = {n for (n,) in lire(fichier_de(d_bur, plein), "SELECT nom FROM entites")}
            verifier({"Le Gué", "Fort Boueux", "Aubin"} <= noms, "le poste reçoit, sans rien perdre des siens")
            code, v = s.appel("POST", "/api/sync", {"replique": 1, "curseur": 0, "changements": [{"objet": "entite", "cle": "9", "champ": "*", "valeur": True}]},
                              {"X-COF-Version": "1.8.0-test.76", "X-COF-Protocole": "1", "X-COF-Modele": "20"})
            verifier(code == 409 and contenu(d_srv, plein) == srv, f"le serveur refuse ce qu'on lui enverrait : {code} {v}")
            print(f"        message : {code} {v.get('detail')}")
        b2 = lancer(vb if neuf_dabord == "serveur" else nb, travail / "envoi", port_libre())
        b2.ok("POST", "/api/univers/serveur/connexion", cnx)
        code, v = b2.appel("POST", "/api/univers/serveur/envoyer", {"univers": plein, "remplacer": True})
        verifier(code == 409 and contenu(d_srv, plein) == srv, f"l'envoi d'un univers est refusé : {code} {v}")
        print(f"        message : {code} {v.get('detail')}")

        # le côté en retard se met à jour : ce qui attendait part
        if neuf_dabord == "serveur":
            b.arreter()
            b = lancer(nb, d_bur, p_bur)
        else:
            s.arreter()
            s = lancer(ns, d_srv, p_srv, True)
        b.ok("POST", "/api/univers/serveur/connexion", cnx)  # les autres postes d'essai, de même nom, ont pris son jeton
        v = b.ok("POST", "/api/univers/serveur/synchroniser")
        noms = {n for (n,) in lire(fichier_de(d_srv, plein), "SELECT nom FROM entites")}
        verifier(v["etat"] == "a_jour" and not v["bilan"].get("conflits") and {"Le Gué", "Fort Boueux"} <= noms and
                 crit(d_srv, plein, pj) == crit(d_bur, plein, pj) == 0, f"une fois tous deux à jour, tout s'échange, sans conflit : {v} {noms}")
    finally:
        for x in vus:
            if not x.journal.closed:
                x.arreter()


def main():
    p = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    p.add_argument("--ref")
    p.add_argument("--ancien", nargs=2, type=Path)
    p.add_argument("--neuf", nargs=2, type=Path)
    a = p.parse_args()
    if not a.ref and not a.ancien:
        p.error("donnez --ref ou --ancien")
    travail = Path(tempfile.mkdtemp(prefix="cofdm-versions-"))
    bon = False
    try:
        for d in ("v", "n"):
            (travail / d).mkdir()
        ancien = a.ancien
        if not ancien:
            source = travail / "source"
            source.mkdir()
            archive = subprocess.run(["git", "archive", a.ref], cwd=RACINE, check=True, capture_output=True).stdout
            subprocess.run(["tar", "x", "-C", str(source)], input=archive, check=True)
            ancien = compiler(source, travail / "v", a.ref.lstrip("v"))
        neuf = a.neuf or compiler(RACINE, travail / "n", "1.8.0-test.9999")
        binaires = [[x.resolve() for x in ancien], [x.resolve() for x in neuf]]
        for lettre, neuf_dabord, titre in (("A", "serveur", "poste ancien, serveur à jour"), ("B", "bureau", "poste à jour, serveur ancien")):
            print(f"{lettre}. {titre}")
            (travail / lettre).mkdir()
            essai(binaires, travail / lettre, neuf_dabord)
        bon = True
    except Echec as e:
        print(f"  ÉCHEC {e}\nJournaux gardés dans {travail}")
    finally:
        if bon:
            shutil.rmtree(travail, ignore_errors=True)
    return 0 if bon else 1


if __name__ == "__main__":
    raise SystemExit(main())
