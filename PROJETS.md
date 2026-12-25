# Projets — COF DM

Les chantiers possibles pour faire de COF DM le meilleur outil de MJ pour Chroniques Oubliées Fantasy, classés par priorité. Liste établie le 16 octobre 2026, remise à jour le 15 novembre 2026 (version 1.4.0).

Rappel des règles qui s'appliquent à chaque projet (voir `CLAUDE.md`) : aucune donnée des livres dans le dépôt (les tables viennent du fichier de règles ou du MJ), un univers = un fichier, rien de secret vers les joueurs (liste blanche + test de non-fuite), tout nouvel objet pris en compte par la synchronisation (`aplatir` / `appliquer`) et par `VersionModele`.

Les numéros des projets ne changent pas (`SUIVI.md` et les PR y renvoient) ; les numéros 7 et 8, retirés, ne sont pas réattribués.

## Légende

- **Priorité** : P1 = à faire maintenant, P2 = ensuite, P3 = quand le reste tourne, P4 = un jour, si le besoin se confirme.
- **Effort** : S = un lot (une PR), M = deux ou trois lots, L = quatre lots ou plus.
- **Valeur** : ce que le MJ et les joueurs y gagnent à la table (★ à ★★★).

## Où on en est

- **Fait** : P1 entier (projets 1 à 5), projet 10 (voies et capacités), projet 11 (inventaire structuré, 1.2.5), projet 12 (montée de niveau guidée, 1.2.4), projet 14 (butin et pot commun, 1.2.5), projet 15 (afficheur de table, 1.4.0), projet 45 (agenda des séances, 1.5.0), lot 1 du projet 9 (aides de jeu), projet 33 (dépôt public), et l'installation sur tablette du projet 29 (1.3.1). Le détail, PR par PR, est dans `SUIVI.md`.
- **Hors de cette liste, aussi fait** : image Docker Hub, menu repliable, installation Windows, rôles du serveur et page d'administration, combat et dés en direct (1.3.0) ; durcissement de sécurité et double authentification des administrateurs (1.3.1) ; fenêtre « Mes univers » du bureau (1.3.2).
- **Chantier en cours** : projet 46, ouvrir COF DM à d'autres jeux (lots 1 à 4 fusionnés, bêta 1 essayée, 23 décembre 2026). Programme de la 1.8.0 ci-dessous. Le projet 41 (ambiance sonore) est conçu, puis mis de côté par le MJ (15 novembre 2026).
- **Au fil de l'eau** : projet 6, les essais qui ne se font qu'à la main.

## Vue d'ensemble

| # | Projet | Priorité | Effort | Valeur | Dépend de | État |
|---|---|---|---|---|---|---|
| 1 | Serveur MCP pour Claude | P1 | S | ★★★ | — | fait |
| 2 | Préparation de séance générée | P1 | M | ★★★ | — | fait |
| 3 | Routine d'après-séance | P1 | M | ★★★ | 2 | fait |
| 4 | Lanceur de dés général (MJ et joueurs) | P1 | S | ★★★ | — | fait |
| 5 | Sorts et points de mana en combat | P1 | M | ★★★ | — | fait |
| 6 | Restes à vérifier à la main | P1 | S | ★★ | — | en cours |
| 9 | Aides de jeu poussées aux joueurs | P2 | M | ★★★ | — | lot 1 fait |
| 10 | Voies et capacités utilisables | P2 | L | ★★★ | 5 | fait |
| 11 | Inventaire structuré relié aux objets | P2 | M | ★★ | — | fait |
| 12 | Montée de niveau guidée | P2 | M | ★★ | 10 | fait |
| 13 | Impression et export PDF | P2 | M | ★★ | — | 1.9 |
| 14 | Butin et récompenses de fin de combat | P2 | S | ★★ | 11 | fait |
| 15 | Afficheur de table (télé) | P2 | S | ★★ | — | fait |
| 16 | Générateurs et tables aléatoires du MJ | P2 | M | ★★ | — | 1.9 (les tables du pack : bêta 3) |
| 17 | PNJ express en jeu | P2 | S | ★★ | 16 (conseillé) | 1.9 |
| 18 | Notes rapides de séance | P2 | S | ★★ | — | 1.9 |
| 19 | Groupes de sbires en combat | P3 | M | ★★ | — | 1.9 |
| 20 | Effets de zone (plusieurs cibles) | P3 | S | ★★ | — | |
| 21 | Résistances et vulnérabilités par type de dégâts | P3 | S | ★ | — | |
| 22 | Initiative variable (option des règles) | P3 | S | ★ | — | |
| 23 | Mort, blessures graves et séquelles | P3 | S | ★★ | — | |
| 24 | Horloges et comptes à rebours de faction | P3 | M | ★★ | — | |
| 25 | Avancer le temps (+1 jour) et événements prévus | P3 | S | ★★ | 24 (conseillé) | fait (1.6.5), sans les horloges |
| 26 | Réputation des factions par PJ | P3 | S | ★★ | — | |
| 27 | Assistant de création de PJ | P3 | M | ★★ | 12 | bêta 3, lot 3 |
| 28 | Annuler / rétablir depuis le journal | P3 | M | ★★ | — | |
| 29 | Notifications et page des joueurs installable (PWA) | P3 | S | ★★ | — | installation faite |
| 30 | Journal de campagne côté joueurs | P3 | M | ★★ | 3 | |
| 31 | Aller-retour Obsidian complet | P3 | M | ★ | — | |
| 32 | Tests automatisés de l'interface (CDP en CI) | P3 | M | ★★ | — | |
| 33 | Nettoyage avant publication du dépôt | P3 | S | ★★ | — | fait |
| 34 | Joueurs actifs en combat (option) | P4 | M | ★★ | décision de fond | |
| 35 | Compagnons, montures, familiers | P4 | M | ★ | 11 | |
| 36 | Commerce et boutiques | P4 | M | ★ | 11 | |
| 37 | Monnaie et dépenses (conversion, journal) | P4 | S | ★ | 11 | |
| 38 | Champs personnalisés et modèles de fiche | P4 | L | ★★ | — | |
| 39 | Fil de campagne (frise séances et quêtes) | P4 | S | ★ | — | |
| 40 | Défis de compétences et poursuites | P4 | M | ★ | — | |
| 41 | Ambiance sonore par scène | P4 | M | ★ | — | conçu, mis de côté |
| 42 | Accessibilité (clavier, contrastes, lecteurs d'écran) | P4 | M | ★ | — | |
| 43 | Version macOS, installeur Windows signé | P4 | M | ★ | — | |
| 44 | Paquets communautaires (bestiaires, aventures maison) | P4 | M | ★ | 38 (conseillé) | |
| 45 | Agenda des séances (dates réelles, abonnement iCal, conflits) | P2 | L | ★★★ | — | fait (1.5.0) |
| 46 | Ouvrir COF DM à d'autres jeux (pack système) | P2 | L | ★★★ | — | en cours (lot 5 sur 5) |

## Programme de la 1.8.0 (décision du MJ, 23 décembre 2026)

Bêtas sur le canal Test (`canal=test`, base 1.8.0), chacune avec l'accord du MJ. Une branche et une PR par lot.

- **Bêta 1** : lots 1 à 4 du projet 46, fusionnés ; essais du MJ bons.
- **Bêta 2** (codée le 24 décembre 2026, PR 99 à 102, à essayer par le MJ), dans cet ordre, en PR empilées (`feat/moteur-d100` → `feat/types-degats` → `feat/effets-zone` → `feat/monnaies-pack`), la bêta partant de la dernière ; format des quatre lots dans l'ADR (« Format de la bêta 2 »), état au jour dans `SUIVI.md` :
  1. Lot 5 du projet 46 (`feat/moteur-d100`) : jet sous la valeur en d20 et d100, degrés, dizaines, opposition, pertes de ressource, réserve et 2d6 en combat, sauvegardes, choix de l'avantage, « critique sur » sans borne à 20 ; deux packs d'exemple inventés en d100 ; réduction d'une capacité sans jet déclarée par le pack (COF inchangé).
  2. Projet 21 : types de dégâts déclarés par le pack, résistances et vulnérabilités.
  3. Projet 20 : effets de zone, plusieurs cibles, un jet commun ou un par cible selon le pack.
  4. Monnaies déclarées par le pack (projet 37 en partie) ; un univers COF garde po, pa et pc.
- **Bêta 3** (programme du MJ, 24 décembre 2026) : jouer à la majorité des grands jeux. Pas d'éditeur de pack : une IA écrit le pack à partir d'un livre scanné. Une branche et une PR empilée par lot, à la suite de la bêta 2 ; format proposé dans l'ADR (« Format de la bêta 3 »), accepté par le MJ le 24 décembre 2026 :
  1. En deux PR empilées. **1A** `feat/des-du-pack` (codée, à essayer) : dés et symboles du pack, une seule notation, dé soustrait, dés gardés au choix, tests hors combat, effets d'un palier, tables, réserves de la table, dépense d'un montant libre. **1B** `feat/combat-du-pack` (codée, à essayer) : réduction qui lit le palier, dégâts qui explosent, valeurs d'arme, encaissement, initiative lancée, un pack d'essai inventé par jeu ; puis, demandés par le MJ après ces essais : dés de l'arme relancés par un palier, jauges d'une créature au bestiaire, jet d'une attaque qui lit les valeurs de l'arme.
  2. `feat/pack-par-ia` (codée, à essayer) : `exemples/GUIDE-IA.md`, toutes les erreurs d'import d'un coup, « Copier pour l'IA », import des fichiers d'un jeu (règles, bestiaire, extras), catalogue d'équipement, exemples de contrôle, règles « à jouer à la main ».
  3. `feat/creation-pj` : assistant de création de PJ (27), guidé par le pack.
- **Version 1.9** : impression et PDF (13), tables aléatoires du MJ (16), PNJ express (17), notes rapides (18), groupes de sbires (19) (reportés de la bêta 3 par le MJ, 24 décembre 2026) ; annuler / rétablir (28), aller-retour Obsidian (31), joueurs actifs en combat (34, à rediscuter). Trois manques du format, trouvés avec les packs d'essai de la bêta 3 et reportés ici par le MJ (numéros du tableau de l'ADR, pas de cette liste) : jauge visée selon les dégâts d'avant l'encaissement (manque 31, Shadowrun), relancer une partie des dés au choix (manque 32, Vampire), encaissement à plusieurs choix (manque 33, FATE).

## Ordre conseillé

**D'abord la bêta 3 ci-dessus.** Ensuite :

1. Les petits lots visibles à la table, au choix : **18** (notes rapides, 1.9), **9** (suite des aides de jeu).
2. **13** (impression), puis **16** et **17** (tables aléatoires, PNJ express).
3. Le P3 par valeur, puis le P4 à la demande. Le **41** (ambiance sonore) attend que le MJ le reprenne.
4. **Projet 6** au fil de l'eau, avant chaque version stable.

---

## P1 — Fait

### 1. Serveur MCP pour Claude — fait
`cof-dm -mcp` : les outils de Claude, traduits en appels de l'API, avec ses droits et son journal ; branché d'un clic par Paramètres → Claude.

### 2. Préparation de séance générée — fait
Page « Préparer » d'une séance : quêtes en cours, secrets à semer, PNJ probables, rencontres prêtes, versés dans la préparation.

### 3. Routine d'après-séance — fait
« Après la séance » : résumé, présents, date et lieu du groupe, quêtes, secrets appris, PNJ morts, rencontres, séance suivante, en une fois.

### 4. Lanceur de dés général — fait
Formules libres, jets cachés du MJ, tests tout faits sur la page des joueurs, jets de toute la table en direct.

### 5. Sorts et points de mana en combat — fait
PM des PJ reportés sur la feuille, coût d'un sort, capacités à usage limité suivies pendant le combat.

### 6. Restes à vérifier à la main — en cours
Ce qui ne s'essaie pas dans Chrome sur le poste de développement :
- l'exe Windows (WebView2) et l'AppImage (WebKitGTK) dans leur vraie fenêtre ;
- le serveur derrière un vrai nginx en HTTPS ; la synchronisation sur une vraie coupure, et avec deux copies hors ligne en même temps ;
- l'export Obsidian ouvert dans le vrai vault ;
- Claude Code branché par Paramètres → Claude (Claude Desktop est essayé).

## P2 — Ensuite

### 9. Aides de jeu poussées aux joueurs — lot 1 fait
Lettre, image, indice : envoyés en direct depuis la fiche ou l'écran du MJ, rangés dans l'onglet « Documents » de la page des joueurs, reliés au secret dont c'est l'indice.
- Suite possible : cocher les aides dans la préparation de séance ; les aides reçues dans l'export Obsidian « joueurs » ; envoi rapide à la volée (image collée) ; impression (projet 13).

### 10. Voies et capacités utilisables — fait
Voies, capacités, profils et peuples saisis ou importés par le MJ, un par un ; bonus des capacités sur la feuille (« A + b ») ; capacités en combat et leurs utilisations (par combat, jour, repos) ; arbre des voies sur la page des joueurs. Aucune donnée des livres : le code n'a que le modèle.

### 11. Inventaire structuré — fait (1.2.5)
Une liste d'objets (quantité, porté ou non, emplacement) au lieu du texte `Équipement`. Lot 1 : l'inventaire sur la feuille, un objet par emplacement, bonus et armes des objets portés comptés (en bleu, formule au survol), reprise de l'ancien équipement. Lot 2 : une ligne pointe vers une fiche « Objet », dont elle prend les chiffres, et le « Détenteur » suit dans les deux sens. Décisions dans `SUIVI.md`.

### 12. Montée de niveau guidée — fait
Le MJ lance la montée (feuille du PJ, onglet Joueurs de l'écran du MJ) : il l'accorde et un assistant s'ouvre sur la page du joueur, ou il la fait lui-même. Fenêtres : dés de vie saisis, rangs dans le tableau des voies (coût et niveau minimal des règles), PM du profil, étapes en plus, récapitulatif. Historique des niveaux sur la feuille, annulation de la dernière montée. Tout vient de la partie `personnage.montee` du fichier de règles ; sans elle, saisie libre.

### 45. Agenda des séances — fait (1.5.0)
Les dates réelles des séances (heure, durée, lieu, visio), gérées par le MJ et vues des joueurs ; abonnement iCal pour Google, Apple, Proton, Outlook (serveur), fichier `.ics` à la maison ; alerte quand une même personne a deux séances qui se chevauchent ou sont à moins d'une heure. Décisions et lots dans `SUIVI.md` (« Agenda des séances »).

### 13. Impression et export PDF
Mise en page imprimable (feuille de style `@media print`, sans dépendance) : feuille de personnage, fiche, préparation de séance, rencontre, bloc d'un monstre, aide de jeu.

### 14. Butin et récompenses de fin de combat — fait (1.2.5)
Butin noté dans la rencontre, proposé au bilan du combat et réparti entre les PJ (bourse, objets de l'inventaire).

### 15. Afficheur de table — fait (1.4.0)
Une seconde fenêtre du MJ pour une télé en HDMI : ordre d'initiative, round, PV et PM des PJ, adversaires sans aucun indice de santé (vivants ou grisés), états, portraits, jets publics ; noms d'affichage, combattants cachés, sbires qui disparaissent en tombant ; hors combat, l'écran d'attente et « Montrer à la table » (aussi sur la page des joueurs). Décisions dans `SUIVI.md`.

### 16. Générateurs et tables aléatoires
Une fiche « Table aléatoire » que le MJ remplit (noms, rumeurs, rencontres par zone, trésors), avec pondération et tables imbriquées. Tirage depuis l'écran du MJ. Aucune table des livres dans le dépôt : elles viennent du MJ ou du fichier de règles.

### 17. PNJ express en jeu
Créer un PNJ en quelques secondes pendant la séance (nom tiré, trait, lieu courant, campagne en cours), marqué « à compléter » pour l'après-séance.

### 18. Notes rapides de séance
Un bloc-notes horodaté dans l'écran du MJ, avec `[[liens]]`, versé dans le résumé de la séance par la routine d'après-séance.

### 46. Ouvrir COF DM à d'autres jeux — en cours
D&D 5e, L'Appel de Cthulhu, Warhammer Fantasy, en gardant le nom COF DM. Un « pack système » par jeu ; un seul moteur de jet, paramétré par le pack. Aucune rétrocompatibilité à garder. Format et décisions : `docs/adr/0001-pack-systeme.md`. État : `SUIVI.md`.

| Lot | Branche | Contenu | État |
|---|---|---|---|
| 1 | `feat/pack-systeme` | Format, import, suppression des anciens formats, script de conversion | fait |
| 2 | `feat/caracs-dynamiques` | Caractéristiques en table, valeurs dérivées par formules | fait |
| 3 | `feat/moteur-jets` | Moteur de jet et combat générique ; chiffres COF identiques | fait |
| 4 | `feat/mode-libre` | Mode libre, puis un pack d'exemple | fait |
| 5 | `feat/moteur-d100` | Jet sous la valeur à degrés, opposition | codé et relu (bêta 2), PR à essayer par le MJ |

---

## P3 — Quand le reste tourne

### 19. Groupes de sbires
Plusieurs créatures identiques sur une ligne (PV de chacune), attaque de groupe, retrait de ceux qui tombent.

### 20. Effets de zone
Une attaque ou un sort sur plusieurs cibles : un jet, dégâts et tests de chaque cible.

### 21. Résistances et vulnérabilités
Par type de dégâts, au-delà de la seule RD ; types décrits dans le fichier de règles.

### 22. Initiative variable
Option du fichier de règles : initiative au dé en plus de la valeur fixe, relancée ou non à chaque round.

### 23. Mort, blessures graves et séquelles
Seuil et règles décrits dans le fichier de règles ; séquelles notées sur la feuille ; « Marquer mort » proposé pour un PJ comme pour un PNJ.

**Fait (lot « Cimetière PJ », 1.6.5)** : « Marquer mort… » pour un PJ tombé à 0 PV dans le bilan des combats d'une séance, avec la fin du PJ (date du monde, séance, circonstance) proposée sans être imposée ; PJ mort ou parti en lecture seule pour son joueur ; Cimetière et Partis sur la page des joueurs. **Reste** : seuil et règles de la mort dans le fichier de règles, blessures graves et séquelles sur la feuille.

### 24. Horloges de faction
Des compteurs (« le rituel dans 6 jours », « 3 segments sur 8 ») attachés à une faction, une quête ou un secret, qui avancent avec la date en jeu et alertent sur l'écran du MJ.

### 25. Avancer le temps — fait (1.6.5), sans les horloges
Bouton « +1 jour / +1 semaine » sur la campagne : date en jeu, horloges, événements prévus à cette date proposés au MJ ; il pourrait déclencher le « Nouveau jour » des feuilles.

Fait (1.6.5) : « +1 jour », « +1 semaine » (la semaine du calendrier du monde) et « +n jours » sur la fiche de la campagne et sur l'écran du MJ ; événements de la campagne et de l'histoire du monde franchis ; « ☀ Nouveau jour » proposé une fois aux PJ en jeu (actifs et absents) qui ont une feuille ; confirmation si un combat est en cours (de la campagne, ou sans campagne) ; journal et annulation de la date ; outil MCP `avancer_temps`. Les horloges attendent le projet 24, qui s'y branchera.

### 26. Réputation des factions par PJ
Attitude de chaque faction envers chaque PJ, avec l'historique (séance, raison), en plus de l'attitude envers le groupe.

### 27. Assistant de création de PJ
Peuple, profil, caractéristiques, voies de départ, équipement, tirés du fichier de règles et des profils saisis par le MJ ; sans eux, saisie libre.

### 28. Annuler / rétablir
Revenir sur une modification depuis le journal (qui garde déjà l'avant/après) ; Ctrl+Z dans la fiche ouverte.

### 29. Notifications et PWA joueurs — installation faite (1.3.1)
Page des joueurs installable, notifications « C'est à vous ! » et « nouvelle aide de jeu » quand le téléphone est en veille. L'installation est faite (toute l'application, en HTTPS) ; restent les notifications. Avec elles (décision du MJ, 16 novembre 2026) : relance des joueurs qui n'ont pas répondu à une séance, rappel de la prochaine séance, sondage de dates, planification depuis l'après-séance (suites du projet 45).

### 30. Journal de campagne côté joueurs
Résumé public de chaque séance (distinct du résumé du MJ), lu et complété par les joueurs sur leur page (champ `Joueur: true`).

### 31. Aller-retour Obsidian complet
`vault_vers_cofdm.py` relit tout l'export : objets, lore, règles, rencontres, événements, catégories exactes.

### 32. Tests de l'interface
Quelques parcours rejoués dans Chrome sans fenêtre (CDP) en CI : connexion, fiche, Paramètres, combat, page des joueurs, 390 px, sans erreur de console.

### 33. Nettoyage avant publication — fait
Dépôt neuf et public depuis le 18 octobre 2026 ; l'ancien, avec son historique, est gardé à part (privé).

## P4 — Un jour, si le besoin se confirme

### 34. Joueurs actifs en combat
Le joueur dont c'est le tour déclare son jet sur son téléphone, le MJ valide. **Contraire à une décision prise** (« les joueurs n'agissent jamais sur un combat ») : à rediscuter avant tout code.

### 35. Compagnons, montures, familiers
Mini-feuille rattachée au PJ, qui entre en combat avec lui.

### 36. Commerce et boutiques
Inventaire de marchand sur un lieu ou un PNJ, prix et stock, achat qui débite la bourse.

### 37. Monnaie et dépenses
Conversion pc / pa / po, journal des gains et dépenses par PJ et pour le groupe.

### 38. Champs personnalisés et modèles
Champs ajoutés par le MJ à un type de fiche (dans l'univers, publiés par `/api/schema`), modèles de fiche pré-remplis. Gros chantier : touche validation, synchronisation, export et filtres des joueurs.

### 39. Fil de campagne
Frise des séances, quêtes et arcs, à côté de la chronologie en jeu.

### 40. Défis de compétences et poursuites
Suivi de réussites et d'échecs sur plusieurs tests, hors combat.

### 41. Ambiance sonore — conçu, mis de côté
Ambiances toutes prêtes liées à un lieu ou une rencontre, en trois couches (musique, fond, bruitages) pilotées au clavier, sons générés par calcul, fichiers hors univers, sons libres (CC0, CC-BY) partageables. Conçu avec le MJ le 15 novembre 2026, puis mis de côté : son application actuelle lui suffit. Décisions et lots prévus dans `SUIVI.md` (« Ambiance sonore »).

### 42. Accessibilité
Navigation au clavier, contrastes, rôles ARIA des dialogues et de l'écran de combat.

### 43. macOS et installeur Windows signé
Pour diffuser au-delà de la table du MJ.

### 44. Paquets communautaires
Exporter et importer des bestiaires, tables, voies et aventures maison (sans contenu des livres) en un fichier.
