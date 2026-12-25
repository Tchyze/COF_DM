# Essais de bout en bout

Trois outils, sans dépendance à installer (Node et Python 3 seuls). Ils travaillent sur des univers et des règles inventés, dans des dossiers temporaires, et ne touchent à aucun univers du MJ.

## `parcours_ecrans.mjs` : les écrans dans un vrai navigateur

Node 22 ou plus (`WebSocket` et `fetch` sont intégrés), Chrome ou Chromium. L'outil compile l'application (`go build -tags "sqlite_fts5 nogui"`), la lance sur `127.0.0.1` avec un dossier de données jetable, pilote Chrome sans fenêtre par le protocole de débogage (`cdp.mjs`), puis arrête tout, même en cas d'erreur.

```
node outils/essais/parcours_ecrans.mjs [--binaire <cof-dm nogui>] [--chrome <chemin>] [--sortie <dossier>] [--seul <parcours>] [--garder]
```

- `--binaire` : un binaire déjà compilé (sinon compilation depuis la racine du dépôt).
- `--chrome` : le navigateur (sinon `/usr/bin/google-chrome`, puis Chromium).
- `--sortie` : dossier des captures PNG et de `rapport.json` (sinon un dossier temporaire, affiché et gardé).
- `--seul` : un seul parcours parmi `libre`, `lanternes`, `pack-faux`, `joueurs`, `afficheur`, `d100-enquete`, `d100-mercenaires`, `degats`, `zone`, `fichier`, `monnaies`, `a-saisir`, `des-pack`, `coups`, `pack-ia`, `equipement`, `controle`, `a-la-main`.
- `--garder` : garde le dossier de travail (données, journal de l'application).

Chaque parcours tourne à 1300 px puis à 390 px. Sont relevés comme défauts : exceptions JavaScript, `console.error` et `console.warn`, requêtes en échec ou en 4xx/5xx (sauf celles qu'un parcours attend), débordement horizontal à 390 px. Une ligne `OK` ou `ÉCHEC` par parcours et par largeur, le détail à la fin, code de sortie 1 s'il y a un échec. Un passage complet dure environ une minute.

Les parcours : mode libre (PJ, feuille de textes, séance, dés), pack d'exemple `exemples/lanternes.json` (onglets de la feuille, montée de niveau, repos, bestiaire, combat jusqu'au bilan), pack faux refusé, page des joueurs (feuille verrouillée puis déverrouillée, sans fuite de notes du MJ ni de secret), afficheur de table (aucun PV d'adversaire, aucun combattant caché), les deux packs d100 (`d100-enquete`, `d100-mercenaires` : combat, sauvegardes, pertes), types de dégâts et résistances (`degats` : bestiaire, feuille, objet, capacité, attaque aux vrais dés à deux parts, afficheur sans fuite), effets de zone (`zone` : monstre et capacité avec zone saisis et relus, attaque de zone aux dés virtuels et réels, montant modifié et annulé, capacité avec sauvegarde qui attend « Appliquer », jet commun, dépassement bloqué, vingt cibles, afficheur et page des joueurs sans rien ; puis, sur une variante du pack faite dans le parcours : dépense sur une cible, sur le jet commun et sur sa propre sauvegarde, sauvegarde saisie avant une dépense aux vrais dés, refus qui nomme une cible, montant sans formule de dégâts, effets et table d'un raté, sauvegarde et mode disparus gardés), fenêtre « Mes univers » (liste, renommer), monnaies (`monnaies` : sans pack, butin, versement, pot, partage à trois PJ avec reste et annulation, bourse ; puis le pack d'exemple : anciennes pièces gardées, signalées et mises à zéro, saisie et partage dans les nouvelles, proposition sur la page des joueurs sans trace des anciennes), pack importé sur une feuille qui n'a pas ses caractéristiques (`a-saisir` : feuille signalée et enregistrée sans rien inventer, montée de niveau et jet de combat refusés en nommant ce qui manque, puis feuille complétée que le combat suit), dés du pack (`des-pack` : table propre à une arme, avertissement du MJ sur un pack à corriger, attaque aux vrais dés dont on touche les faces, dés gardés au choix, effets, tables et réserves en combat, tests lancés par le MJ et par un joueur, demande du MJ, afficheur), ce qu'un pack ajoute autour d'un coup (`coups` : valeurs d'arme sur la feuille et le bestiaire, repos et niveau à deux dés, zone à issues par palier, initiative donnée, dés en plus et encaissement aux vrais dés, encaissement passé dans une zone, afficheur et page des joueurs sans rien de tout cela), pack en plusieurs fichiers (`pack-ia` : à la création d'un univers puis dans les Paramètres, refus avec toutes les erreurs, texte de « Copier pour l'IA », copie à la main sans presse-papiers, aperçu puis import réussi avec ses créatures, fichier coupé, guide téléchargé ; puis les trois sortes de fichiers d'un jeu : aperçu annulé sans rien écrire, fichier unique proposé, créatures modifiées gardées ou remplacées, règles qui cassent le bestiaire, extra dont un PJ se sert puis retiré, vue d'un auditeur), catalogue d'équipement (`equipement` : objets dans les règles et dans un extra, aperçu qui les compte, choix par la recherche sur une feuille, objet modifié puis enregistré, catalogue réimporté sans que la feuille bouge, objet absent gardé, retrait à deux clics, vue d'un auditeur), exemples de contrôle (`controle` : les fichiers du guide avec un écart, un compte faux et un extra sans exemple ; aperçu, texte pour l'IA, import quand même, revérification, retrait, auditeur), règles à jouer à la main (`a-la-main` : comptées à l'aperçu, cherchées et retirées dans les Paramètres, panneau replié du combat qu'une action ne referme pas, rien sans jeu ni sur l'afficheur).

Limite : l'application n'écoute que sur `127.0.0.1`, donc le navigateur est « l'ordinateur du MJ » et la page des joueurs reçoit les routes du MJ. Le parcours `joueurs` vérifie ce que l'écran affiche ; ce que le serveur renvoie à un vrai joueur du réseau relève des tests Go (`TestPageJoueursLibre`, `TestFeuilleChampMJSansFuite`).

## `comparer_univers.py` : chiffres avant et après conversion

```
python3 -I outils/essais/comparer_univers.py <dossier> [--regles r.json] [--profils p.json]
```

Compare les chiffres des univers au format 1.7.1 avec ceux de la version de la branche après leur conversion en pack système (voir l'en-tête du fichier pour toutes les options). Il lit les feuilles (bourse comprise), les monstres, les butins et les pots communs. « Critique sur » 0 (le maximum du dé) vaut le 20 d'avant ; un type de dégâts, une résistance ou une zone apparus à la conversion sont des défauts. Il travaille sur des copies. Code de sortie 1 s'il y a un défaut.

## `echange_versions.py` : un poste et un serveur de versions différentes

```
python3 -I outils/essais/echange_versions.py --ref v1.8.0-test.75
```

Compile l'ancienne version et celle de la branche, relie un poste à un serveur, puis met à jour l'un des deux : l'échange, une nouvelle copie et l'envoi d'un univers sont refusés avec un message clair, le serveur ne change pas, et tout repart sans conflit une fois l'autre côté à jour.
