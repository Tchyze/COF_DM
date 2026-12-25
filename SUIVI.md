# Suivi du chantier — COF DM

Fichier de passation : où en est le projet, comment on y travaille, les décisions prises et ce qu'il reste à faire. À lire avant de reprendre le travail, et à tenir à jour à la fin de chaque lot. Ce fichier est public : rien sur l'installation du MJ (machine, chemins, fichiers, sauvegardes), qui va dans `LOCAL.md`, hors dépôt.

Dernière mise à jour : 25 décembre 2026 (bêta 3 : lots 1A et 1B codés ; bêtas 2 et 3 à essayer).

## Où on en est

- **Chantier en cours (22 décembre 2026) : ouvrir COF DM à d'autres jeux.** Lots 1 (PR 94), 2 (PR 95), 3 (PR 97) et 4 (PR 98) fusionnés dans `main` le 23 décembre 2026, après les essais du MJ sur la bêta 1 (`1.8.0-test.75`, « Mes essais de la bêta 1 sont bons sur mes trois univers convertis »), CI verte et références COF inchangées. Programme de la 1.8.0 arrêté par le MJ (23 décembre 2026, détail dans `PROJETS.md`) : **bêta 2** = lot 5 (`feat/moteur-d100`), puis types de dégâts (21), effets de zone (20), monnaies du pack ; **bêta 3** : programme donné le 24 décembre 2026, format proposé, voir « Bêta 3 : programme et avancement ». Format des quatre lots arrêté (ADR, « Format de la bêta 2 ») ; **lot 5 validé sur le code par le MJ** (PR 99, `feat/moteur-d100`), ses essais se feront sur la bêta 2 : voir « Bêta 2 : avancement » ci-dessous.
- **Version stable : 1.7.2** (23 décembre 2026), version de sécurité publiée à la demande du MJ : tag `v1.7.2` sur `fix/1.7.2` (1e27801, branche partie de `v1.7.1`, non fusionnée : ses changements sont dans `main` par le lot 4), approuvée par le MJ sur GitHub. Go 1.26.12 (image et binaires), `golang.org/x/net` 0.64.0 ; rien d'autre. Signature de `SHA256SUMS` vérifiée avec la clé publique de `internal/majour`, empreintes des trois fichiers bonnes ; image `tchyze/cof-dm` `1.7.2` = `latest`, démarre et annonce 1.7.2. Modèle 15, `versionDonnees` 7 : bureau et serveur 1.7.1 / 1.7.2 se synchronisent.
- Tout est dans « Chantier : ouvrir à d'autres jeux », ci-dessous. Dans `main` : `VersionModele` 19, `versionDonnees` 10 ; sur les branches de la bêta 2 : voir « Bêta 2 : avancement » (reprise seule, après copie) ; univers et exports d'avant le pack système refusés sans être modifiés. **La production du MJ est en 1.7.2** (univers au format d'avant le pack, convertis une seule fois au passage à la 1.8.0) ; un correctif urgent part du tag `v1.7.2`. Ce qui suit dans cette section décrit les versions publiées, d'avant ce chantier.
- **1.7.1** (12 décembre 2026), publiée à la demande du MJ (« fusionne et sort la version 1.7.1 ») : PR 90 (mini-fiches au survol des liens) fusionnée, tag `v1.7.1` sur `main`, approuvée par le MJ sur GitHub, run Release 49035471325 tout vert : binaires Windows et Linux (pas de Mac), image envoyée sur Docker Hub (`1.7.1` et `latest`) ; notes « Nouveautés » ajoutées en tête de la Release. Contenu : **déroulé de séance** en vue « livre » (PR 89) et **mini-fiches au survol des liens** (PR 90). **Modèle 15** : bureau et serveurs se mettent à jour ensemble. Sans version Mac.
- **1.7.0** (12 décembre 2026), publiée à la demande du MJ après son essai (« Essai de la 1.7.0 validé. Publie la 1.7.0 depuis main, sans version Mac. ») : tag `v1.7.0` sur `main` (4e3a29f), approuvée par le MJ sur GitHub, run Release 49003943177 tout vert : binaires Windows et Linux (pas de Mac), analyse Trivy à 0 faille (image Debian 12.15 et binaire), image envoyée sur Docker Hub (`1.7.0` et `latest`, même empreinte `sha256:1391f914…`) ; notes « Nouveautés » ajoutées en tête de la Release. **Modèle 14** (`versionDonnees` 7) : bureau et serveurs se mettent à jour ensemble ; le serveur du MJ est à passer sur l'image `1.7.0`. Contenu : objets et capacités utilisables, sous-lots A à F (PR 79 à 85) et retours d'essai (PR 86 à 88).
- **1.6.4** (10 décembre 2026) : PR 74 (rappel de la prochaine séance) et PR 73 (image Docker : `golang.org/x/net` 0.62.0, `apt-get upgrade` dans le Dockerfile), publiées à la demande du MJ sans préversion d'essai, **sans version Mac**. Analyse Trivy passée, image envoyée sur Docker Hub (`1.6.4` et `latest`, run Release 48623298445) : **première image au modèle 12**, les serveurs restés en 1.6.1 (modèle 11) se mettent à jour avec elle pour se synchroniser avec un bureau en 1.6.3 ou 1.6.4. Avant elle : 1.6.3 (7 décembre 2026) : PR 68 (sondage de dates, lots S1 à S3) et PR 70 (correctifs de sécurité WebSocket, Go 1.26.11), fusionnées et publiées à la demande du MJ sans préversion d'essai (modèle 12 : bureau et serveurs à mettre à jour ensemble), **sans version Mac** (mise de côté à la demande du MJ, PR 71). Son image Docker n'a jamais été envoyée : l'analyse (Trivy) l'a bloquée (deux failles de `golang.org/x/net`, six paquets Debian), corrigé par la PR 73 et publié dans la 1.6.4. Pas de 1.6.2 : son tag, posé avant le retrait du Mac, est resté sans publication (les tags `v*` ne se déplacent pas). Avant elle : 1.6.1 (22 novembre 2026), PR 66 (version Mac installable), publiée à la demande du MJ sans préversion d'essai, jamais essayée sur un vrai Mac. Avant elle : 1.6.0 (22 novembre 2026), PR 63 à 65 (notifications : cloche, téléphone, message du MJ), fusionnées et publiées à la demande du MJ sans retour sur la préversion 1.5.2-test.63. Avant elle : 1.5.1 (17 novembre 2026), PR 62 (QR code de l'abonnement à l'agenda) ; 1.5.0 (16 novembre 2026), PR 57 à 61 (agenda des séances) ; 1.4.0 (15 novembre 2026), PR 48 à 55 (afficheur de table, F-12) ; 1.3.2 (2 novembre 2026), PR 47 (fenêtre « Mes univers » du bureau) ; 1.3.1 (2 novembre 2026), PR 41 à 43 ; 1.3.0 (1er novembre 2026), PR 32 à 40.
- **Numéros d'échange** : `VersionModele` 15 dans la 1.7.1 (PR 89, déroulé d'une séance) ; 14 et `versionDonnees` 7 dans la 1.7.0 ; 13 dans la 1.6.5 (Cimetière PJ) ; 12 dans la 1.6.3 et la 1.6.4 (sondages de dates, voir versions.go ; 11 de la 1.5.0 à la 1.6.1 : agenda des séances ; 9 dans la 1.4.0 ; 8 de la 1.2.5 à la 1.3.2), `versionDonnees` 6, `VersionProtocole` 1. Un bureau et un serveur ne se synchronisent qu'au même modèle : ils se mettent à jour ensemble.
- **1.6.5** (11 décembre 2026, publiée à la demande du MJ, « tout marche, fusionne et publie ») : tag `v1.6.5`, approuvée par le MJ sur GitHub : binaires Windows et Linux, image Docker `1.6.5` et `latest` ; notes « Nouveautés » ajoutées en tête. Lots, chacun essayé par le MJ puis fusionné : **Cimetière PJ** (PR 75, modèle 13), **Avancer le temps** (PR 76, projet 25 sans les horloges), **Filtrer les listes par campagne** (PR 77), **Retours de saisie des feuilles de PJ** (PR 78). Bureau et serveurs passent ensemble au modèle 13. Sans version Mac.
- **Branches** : `main` ; `essai-complet`, qui ne sert plus que d'instance d'essai ; `fix/1.7.2`, qui porte le tag `v1.7.2` et ne se fusionne pas. Le dépôt supprime la branche d'une PR fusionnée.
- **1.7.0, publiée le 12 décembre 2026** (historique du chantier) : objets et capacités utilisables (voir « Objets et capacités utilisables » dans les décisions). `VersionModele` 14, `versionDonnees` 7. Découpage validé par le MJ : A (modèle des effets, charges, effets actifs et affichage doré, pose et arrêt par le MJ, expiration au repos, au jour, à la main), B (utilisation par le MJ, dés, consommation, recharges, cumul, journal, annulation), C (proposition du joueur, fenêtre de validation en direct), D (combat : effets sur tout combattant, rounds, récurrent, fin du combat, états visibles), E (MCP). **Pas de PR empilées** : le MJ essaie et fusionne chaque sous-lot avant le suivant, repris depuis `main` à jour. **Méthode** (décision du MJ, 11 décembre 2026) : le MJ fera tous les essais à la fin. Pour chaque sous-lot : workflow *Tests* vert et relecteur sans bloquant ni « à corriger » → fusion par Claude (merge commit), puis le sous-lot suivant depuis `main` à jour ; arrêt si une décision de fond se pose. Aucun tag ni publication : à la fin de E, la liste complète des essais au MJ. Sous-lots **fusionnés sans essai du MJ** : A (PR 79), B (PR 80), C (PR 81, suite PR 82 : direct et bandeau en combat), D (PR 83 : effets en combat), E (PR 84 : outils MCP), F (PR 85 : choix du MJ après la liste des essais), fusionnées les 11 et 12 décembre 2026. **Choix confirmés par le MJ** (12 décembre 2026) : tous les « à confirmer » de A à E sont validés, sauf quatre, repris au sous-lot F (annulation refusée pour un objet passé chez un autre PJ ; jets récurrents saisis quand les dés virtuels sont coupés ; case « effet caché » ; « cumuler » proposé par défaut face à un bonus et un malus). Chantier terminé, essayé par le MJ (liste ci-dessous, et ses retours), **publié en 1.7.0**.

  **À essayer avant publication** (complété à chaque sous-lot) :
  - A — poser un effet sur un PJ (« ＋ Effet ») : part en or, survol « FOR 16 = 14 + 2 Origine, durée », lueur immobile avec « réduire les animations » ; effet sur l'arme choisie (ATK, DM).
  - A — repos des règles et « ☀ Nouveau jour » du MJ : les effets concernés prennent fin, PV / PM plafonnés (jamais remontés) ; « Avancer le temps » : un PJ décoché garde ses effets « jusqu'au Nouveau jour ».
  - A — repos et Nouveau jour faits par le joueur : seuls les effets bénéfiques prennent fin, malus et effets mixtes restent (choix du MJ, à voir en vrai) ; le joueur, édition ouverte, peut ainsi mettre fin à ses propres bonus à tout moment, sans vrai repos (il ne fait que se pénaliser).
  - A — « Arrêter » un effet ; encart « Effets actifs » chez le joueur, sans bouton.
  - A — décrire l'utilisation d'une fiche Objet (consommation, charges, recharge) et l'effet d'une capacité de voie ; ancien texte de charges repris (« 3 / 5 », nombre seul, autre texte dans « Effets (règles) »).
  - A — à confirmer : la valeur d'un bonus est figée à la pose, sans les effets déjà actifs (un effet « fin du combat » ou en rounds prend fin en combat depuis D ; posé hors combat, il attend le prochain combat).
  - B — encart « Utiliser » de la feuille du MJ : une potion (jet à saisir, « 🎲 Lancer » seulement avec les dés virtuels), une baguette à charges (objet du monde : la charge part de sa fiche), une capacité de voie avec effet et utilisations comptées ; ce qui va se passer et le rappel dans la fenêtre ; le journal.
  - B — deux effets sur la même valeur : la fenêtre propose cumuler / le plus fort / remplacer ; avec une arme, le choix apparaît après avoir choisi l'arme.
  - B — « Dernières utilisations » → Annuler : l'exemplaire ou la charge revient (la ligne aussi), l'effet s'arrête, l'effet remplacé revient, les PV / PM rendus repartent (jamais sous 0).
  - B — recharges : repos des règles et Nouveau jour du MJ remettent les charges au maximum (« repos », « repos:<clé> », « jour »).
  - B — à confirmer : le repos noté par un **joueur** ne recharge **aucun** objet (choix prudent : il se rechargerait à volonté ; ses capacités « par repos » se remettent pourtant à zéro, comme avant) ; « le plus fort » = la plus grande valeur absolue, celle déjà là à égalité, et la capacité ou l'objet est consommé même si son effet, plus faible, n'est pas posé ; une capacité comptée « par combat » ne se compte pas hors combat ; utiliser un objet depuis la feuille pendant qu'un combat tourne : le combat le reçoit aussitôt (depuis D), et « Annuler » du combat ne le défait pas ; un bonus et un malus sur la même valeur (potion FOR +2, poison FOR −2) sont en conflit, « cumuler » proposé par défaut (sous-lot F) ; un effet remplacé revient à l'annulation même si un repos ou un Nouveau jour l'aurait arrêté entre-temps (avec ses rounds d'alors) ; « 🎲 Lancer » fait un jet visible de la table.
  - C — page des joueurs (et compte joueur sur un serveur), feuille verrouillée : « Utiliser » → fenêtre avec le rappel (seulement ce que le joueur peut lire : description de la capacité, notes de sa ligne, résumé et effets d'un objet du monde partagé, liens réduits à leur texte), son jet saisi ou « 🎲 Lancer » ; « Proposer au MJ » ; « ⏳ En attente du MJ », « Retirer ».
  - C — chez le MJ, où qu'il soit : la fenêtre « X propose : … » s'ouvre d'elle-même (rappel du MJ, ce qui va se passer, jet du joueur corrigible, cumul, arme) ; Valider, Refuser avec un motif, Plus tard (revient 2 min après). Le joueur voit « ✔ Validée » ou « ✘ Refusée » et le motif, avec un message.
  - C — feuille changée entre l'ouverture de la fenêtre et la validation (PV reportés, autre proposition) : message, et la fenêtre se rouvre à jour ; copie reliée sans connexion : message « propositions sur le serveur ».
  - C — en direct (PR 82, demande du MJ) : la proposition arrive chez le MJ dès que le joueur l'envoie (WebSocket), sans attendre ; la relecture toutes les 5 s ne sert qu'en secours (direct coupé, copie reliée : à essayer aussi depuis le bureau relié au serveur).
  - C — sur l'écran de combat et l'écran du MJ : bandeau en bas « ⏳ X propose « … » · Voir · Plus tard », qui ne bloque rien et reste au-dessus du bouton des dés ; « Voir » ouvre la fenêtre ; une fenêtre ouverte d'office ailleurs se replie en bandeau en passant au combat. Plusieurs propositions à la suite : la suivante se montre après chaque décision.
  - C — à confirmer : 5 propositions en attente au plus par PJ ; l'auditeur voit la liste sans trancher.
  - D — écran de combat, fenêtre d'un combattant → « ✦ Poser un effet » : sur un **PJ**, l'effet va sur sa feuille (toute durée, bonus au niveau ou à la caractéristique possibles) ; sur un **PNJ ou un monstre**, le combat le porte (valeurs fixes, durée en rounds, jusqu'à la fin du combat ou à la main). Puces ✦ sur la ligne et dans la fenêtre (survol : ce qu'il fait), × pour l'arrêter ; DEF, attaques, DM, PV max changent aussitôt.
  - D — fin du tour du porteur : l'effet récurrent agit (journal du combat), puis un round de moins ; à 0, l'effet prend fin (pour un PJ, sur sa feuille, journal « effets terminés »). « Terminer » : effets « fin du combat » et en rounds terminés, ceux « jusqu'au repos / Nouveau jour » restent sur la feuille.
  - D — « Annuler » défait tout : une fin de tour (PV, round, effet terminé rendu sur la feuille), une pose ou un arrêt depuis le combat ; une valeur changée par le MJ en combat (« Modifier ») reste ; ce qui s'est passé hors du combat (potion bue, effet posé depuis la feuille) n'est pas défait.
  - D — en combat, un effet posé ou une potion bue depuis la feuille du PJ paraît aussitôt dans le combat ; un joueur qui écrit sa feuille (édition ouverte) ne change jamais le combat.
  - D — afficheur de table et page des joueurs : puces avec le nom de l'effet et les rounds restants (« Poix (2 r.) »), jamais ses valeurs, rien d'un combattant caché.
  - D — bureau relié au serveur : poser un effet sur un PJ depuis l'écran de combat (le combat tourne sur le serveur).
  - D — à confirmer : un adversaire ou un allié à 0 PV n'est pas relevé par un soin récurrent (un PJ, si) ; sur un PNJ ou un monstre, ni bonus de caractéristique, ni bonus au niveau ou au rang ; une formule de DM réécrite par le MJ en combat garde sa valeur (le terme d'un effet de la feuille ne s'y ajoute plus) ; les noms des effets des adversaires sont visibles de la table, sauf effet caché (sous-lot F) ; un PJ dans deux combats en cours à la fois : l'autre combat ne suit qu'au prochain changement de la feuille par le MJ.
  - E — dans Claude (MCP) : « quels effets sont sur Aldric ? » (`effets_actifs` : effets, utilisables, dernières utilisations, propositions encore en attente) ; « pose-lui Bénédiction, DEF +2 jusqu'au repos » (`poser_effet`) ; « arrête-la » (`arreter_effet`) ; « crée une baguette à 5 charges qui rend 1d4 PV, rechargée au Nouveau jour » (fiche Objet, `equipement.utilisation`) ; l'effet d'une capacité de voie (`ecrire_element_bibliotheque`) ; « des propositions en attente ? » (`propositions_en_attente`).
  - E — à confirmer : par MCP, aucun outil ne valide ni ne refuse une proposition, ni n'utilise un objet ou une capacité (le MJ le fait dans l'application) ; `nouveau_jour` n'est pas marqué « destructif » (ce qu'il termine reste au journal).
  - F — annuler l'utilisation d'un objet du monde (épuisé, sorti de la feuille) donné entre-temps à un autre PJ : refusé, « … est maintenant chez X : l'annulation ne le reprend pas. », rien ne change ; sans détenteur, l'objet revient comme avant.
  - F — dés virtuels **coupés** (Paramètres → Fonctionnalités ; c'est le défaut d'un univers) : à la fin du tour du porteur d'un effet récurrent en dés (« 1d4 »), un bandeau « 🎲 … : 1d4 PV perdus [Jet] Appliquer » sur l'écran de combat ; une valeur fixe s'applique seule ; « Annuler » rend le bandeau ; retirer le combattant ou « Terminer » efface ses jets. Dés virtuels **actifs** : rien ne change, le serveur lance.
  - F — case « Effet caché » à la pose (feuille, écran de combat, MCP `poser_effet`) : le MJ voit le nom avec 🙈 ; le joueur (feuille, détail des valeurs et des attaques) ne voit que « ✦ effet » et sa durée, la page des joueurs et l'afficheur « ✦ effet (n r.) ». À essayer aussi : une potion qui **remplace** l'effet caché, puis la feuille vue par le joueur.
  - F — utiliser un objet (bonus) face à un malus sur la même valeur : la fenêtre l'annonce, « Cumuler » coché.
  **Essai du MJ** (12 décembre 2026, API et écran, sur un univers d'essai inventé) : tout passe, sauf deux points corrigés par la **PR 86**, fusionnée le 12 décembre 2026 (Tests vert, relecteur propre, écrans vus à 1300 et 390 px) :
  - une proposition tranchée ailleurs (autre onglet, API) laissait sa fenêtre ouverte chez le MJ (« Valider » disait « n'attend plus ») : au signal du direct, la liste relue ne la porte plus, la fenêtre se ferme avec « Cette proposition n'attend plus : tranchée ou retirée ailleurs », la suivante se montre ; le bandeau suit la liste ; rien ne se ferme pendant la décision du MJ lui-même (`jets-choix.js`, `TestJetsChoixJS`, `TestPropositionsDirect`) ;
  - le champ d'un jet attend le total : libellé « Total du jet (1d8 + 2) » chez le MJ (utiliser, valider une proposition), chez le joueur et dans le bandeau des jets récurrents.
  À revoir après fusion : ces deux points seulement.
  **Essai dans le navigateur** (12 décembre 2026) : tout passe ; trois retouches, **PR 87**, fusionnée le 12 décembre 2026 (Tests vert, relecteur propre, écrans vus à 1300 et 390 px) :
  - compteurs dans un seul sens, ce qui reste : « 0 / 2 restantes » dans l'encart « Utiliser », la section « Utilisations » de la feuille et les voies de la page des joueurs (« 2 / 4 charges restantes » pour un objet) ;
  - avertir sans bloquer dans les fenêtres d'utilisation (MJ et joueur) et de validation : « PV déjà au maximum » (ou PM) quand l'effet immédiat ne peut rien rendre, « Effet déjà actif : ne fait que renouveler sa durée » (« sa durée sera renouvelée » si l'utilisation fait autre chose d'utile) ; pour un effet sur l'arme choisie, relu à chaque choix d'arme ; jamais un effet caché cité au joueur (`avertissements` des aperçus et des propositions, `TestAvertissements`, `TestUtiliserAvertissements`) ;
  - libellé du jet le même partout, la formule telle qu'écrite : « Total du jet (1d8+2) », sans texte en plus sous le champ.
  **Essai des retouches** (PR 87, 12 décembre 2026) : OK ; deux détails, **PR 88**, fusionnée le 12 décembre 2026 (Tests vert, relecteur propre, écrans vus à 1300 et 390 px) :
  - accord : « restante » au singulier pour 0 ou 1 (« 1 / 1 restante », « 0 / 2 restante », « 1 / 4 charge restante »), pluriel au-delà, côté serveur (`reste`, `TestTexteRestantes`) et écran (`TestJetsChoixJS`) ;
  - une valeur touchée par des effets qui s'annulent (FOR −2 et +2) reste dorée, avec son détail au survol (« FOR 15 = 15 − 2 Venin de Gorgelame + 2 Potion de renfort ») ; de même une attaque ou des DM touchés par des effets sur l'arme qui s'annulent (`valeurs-choix.js`, `TestValeursChoixJS`).
- **Dernier lot d'avant ce chantier** : **mini-fiche au survol des liens** (PR 90, demande du MJ du 12 décembre 2026, fusionnée le 12 décembre 2026 à sa demande, dans la 1.7.1). Partout où l'interface du MJ et de l'auditeur montre un lien `[[Nom]]` (fiches, déroulé, préparation, après-séance, tableau, écran du MJ) ou un lien vers une fiche, une mini-fiche s'ouvre : vignette, type, nom, statut, présentation (résumé, impression, but, sinon accroche ou objectif), six champs courts au plus, puis, encadrés en pointillés « 🔒 Réservé au MJ », les champs courts du MJ et le début de ses textes (secrets, notes). Souris : après 350 ms de survol, on peut entrer dans la mini-fiche, le clic suit le lien. Toucher : le premier appui sur un `[[Nom]]` ouvre la mini-fiche (feuille en bas d'écran sous 600 px) avec « Ouvrir la fiche », un second appui suit le lien ; un appui ailleurs, Échap ou un changement de page la ferment. Module `js/apercu.js` (remplace l'ancien aperçu d'`app.js`), styles `.apercu` de `style.css`. Aucune route ni dépendance : `GET /api/resoudre` et `GET /api/entites/{id}`, déjà refusées aux joueurs. Test : `TestApercuHorsPagesJoueurs` (le module n'est atteint, même par import d'import, ni par `joueur.html`, ni par `afficheur.html`, ni par `admin.html`). Lot précédent : **déroulé de séance en vue « livre »** (PR 89, demande du MJ du 12 décembre 2026, essayé et validé par le MJ, fusionné le 12 décembre 2026, **pas encore publié**). Champ `deroule` de la séance (texte long, `Secret`, groupe MJ ; **modèle 15** : bureau et serveurs à mettre à jour ensemble), lu depuis le bouton « 📖 Déroulé » de la fiche (vue du MJ, fonctionnalité « séances ») dans une fenêtre plein écran (`js/deroule.js`, mise en forme `js/deroule-forme.js`, styles `.deroule` de `style.css`) : `## scène` = titre de scène décoré, `> …` = encadré bleuté « Lisez ceci aux joueurs », ligne `[[PNJ]] : « … »` = réplique (nom en petites capitales, texte en italique), lettrine en tête de scène ; colonne latérale (résumé, date en jeu, campagne, PNJ avec vignette, lieux, quêtes), au-dessus du texte sous 700 px ; parchemin de nuit dans le thème sombre, parchemin clair dans le thème clair ; Échap, ✕ ou un lien suivi ferment. Aucune route ni dépendance. Tests : `TestDerouleReserveAuMJ` (page des joueurs, compte joueur, export Obsidian « joueurs »), `TestSynchronisationDeroule`, `TestDerouleFormeJS` (node). Essayé par le MJ sur un univers d'essai (« impec »). Avant lui : aucun chantier ; la 1.7.0 vient d'être publiée (ci-dessus), avant elle la 1.6.5. Le prochain chantier se choisit avec le MJ (`PROJETS.md`). Le **rappel de la prochaine séance** (PR 74) est publié dans la 1.6.4 le 10 décembre 2026 : reste à l'essayer chez le MJ (voir « Rappel de la prochaine séance » dans « Ce qui a été fait »). Le serveur du MJ est à mettre à jour avec l'image 1.6.4. Le **sondage de dates** (suite des projets 45 et 29, PR 68, lots S1 à S3) est publié dans la 1.6.3 le 7 décembre 2026, à la demande du MJ, sans préversion d'essai : reste à l'essayer chez lui (voir « Sondage de dates » dans les décisions et dans « Ce qui a été fait »). Le projet 29, **notifications**, est publié dans la 1.6.0 (voir « Notifications » dans les décisions et dans « Ce qui a été fait ») ; restent à essayer chez le MJ : un vrai téléphone Android, un iPhone installé sur l'écran d'accueil, son adresse HTTPS derrière le proxy, une copie reliée. Plus tard : « C'est à vous ! », nouvelle aide de jeu, sondage de dates, planification depuis l'après-séance. Le projet 45, **agenda des séances**, est publié dans la 1.5.0 (voir « Agenda des séances » dans les décisions et dans « Ce qui a été fait ») ; ses suites (relance, rappel, sondage, planification depuis l'après-séance) iront avec les notifications (projet 29). Le projet 15, afficheur de table, est publié dans la 1.4.0 (voir « Afficheur de table » dans « Ce qui a été fait »). Le jeton Docker Hub recollé le 15 novembre 2026 a servi à l'envoi de la 1.4.0 : il marche. Projet 41, ambiance sonore : conçu avec le MJ le 15 novembre 2026 (voir « Ambiance sonore » dans les décisions), puis **mis de côté** le même jour (son application actuelle lui suffit) ; rien n'est commencé, ne le reprendre qu'à sa demande.
- **Le serveur du MJ** : voir `LOCAL.md` (hors dépôt).
- **Fusion de tracker_COF** : terminée. Le dépôt tracker_COF n'évolue plus.

## Chantier : ouvrir à d'autres jeux

Cible : D&D 5e, L'Appel de Cthulhu, Warhammer Fantasy, en gardant le nom COF DM. Personne ne joue encore : aucune rétrocompatibilité à garder, on peut casser les formats. Un « pack système » unique par jeu (`cof-dm-pack`) remplace `cof-dm-regles`, `cof-dm-reference` et `FormatAncien`. **Lire `docs/adr/0001-pack-systeme.md` avant de coder** : format, formules, moteur de jet, fichiers touchés par lot.

### Lots (une branche par lot, fusionnée quand gofmt, vet et les tests passent)

| Lot | Branche | Contenu | État |
|---|---|---|---|
| 1 | `feat/pack-systeme` | format, validation, import, suppression des anciens formats, `outils/convertir_pack.py` | fusionné (PR 94, 22 décembre 2026) |
| 2 | `feat/caracs-dynamiques` | `Carac` en table clé → valeur, valeurs dérivées par formules | fusionné (PR 95, 23 décembre 2026) |
| 3 | `feat/moteur-jets` | `internal/jets`, combat générique ; critère de fin : une feuille et un combat COF donnent exactement les mêmes chiffres qu'avant | fusionné (PR 97, 23 décembre 2026) |
| 4 | `feat/mode-libre` | mode libre (cœur et dés, sans feuille chiffrée), mise en page `feuille.pages`, pack d'exemple | fusionné (PR 98, 23 décembre 2026) |
| 5 | `feat/moteur-d100` | jet sous la valeur à degrés, opposition, sauvegardes en combat | validé sur le code par le MJ, PR 99 ouverte, essais sur la bêta 2 |

Lot 1, ce qui existe : `internal/formules` (évaluateur), `internal/pack` (format, éléments de parcours, créatures, rencontres), `internal/store/pack.go`, `internal/serveur/pack.go` (routes `/api/pack…`, voir `docs/API.md`). `internal/regles` et `internal/reference` sont supprimés.

Lot 2, ce qui existe (23 décembre 2026) : feuille rangée par clés du pack (`carac`, `ressources`, `champs`, `competences`, `divers`), valeurs calculées par le serveur (`internal/fiches/derivees.go`), compétences, groupes de cibles, bornes `min` / `max` d'un champ nombre, repos calculé par le serveur (`internal/fiches/repos.go`, `internal/serveur/repos.go`, `POST …/repos`, outil MCP `reposer`), montée de niveau (`vie`, `gains`, `montee_prevue`), bonus, effets, objets et caractéristiques des monstres par clés du pack, champs réservés au MJ retirés de ce que reçoit un joueur, écrans et convertisseur suivis. Voir `docs/API.md`.

Écrans vérifiés le 23 décembre 2026 dans un Brave sans fenêtre, à 1300 et 390 px, sur des univers inventés : feuille (modification, compétences, repos, montée et annulation), page des joueurs (compte et page libre, réponses du réseau comprises), combat et son refus, bestiaire, créateur, bibliothèque, univers sans pack. Pas vus à l'écran : un pack retiré d'un univers qui a des feuilles (couvert par les tests Go), un bureau relié à un serveur. `voies` de la feuille n'est pas encore renommé en `parcours`.

Points connus du lot 2 :
- `valeurs` (calculées) ne se synchronise pas : chaque côté les recalcule.
- La reprise de l'ancien équipement est faite par le convertisseur.
- « Nouveau jour » côté joueur est encore compté par l'écran.
- Le détail d'un gain de niveau n'est calculé à l'écran que pour une somme simple.

### Lot 3 : avancement

| Étape | Contenu | État |
|---|---|---|
| 1 | Références manquantes, sur le code d'avant | **faite** (`reference_complements_test.go` dans `internal/combat`, `reference_combat_test.go` dans `internal/serveur`) |
| 2 | `internal/jets` : les quatre familles, cas de l'ADR, dés partagés avec `internal/des` | **faite** (le combat ne s'en sert pas encore) |
| 3 | Format du pack : `combat.test`, `attaques[].contre`, ressources suivies et montrées, mini-pack (`internal/pack/minimal.json`), script de conversion | **faite** (écrit et validé ; le combat lit encore la passerelle) |
| 4 | Moteur de combat par clés du pack | **faite** (`internal/combat` seul : références inchangées ; `internal/serveur` ne compile pas encore, commit « WIP ») |
| 5 | Serveur et monstres par clés, versions (modèle 18, données 10), script (monstres, combats, `--bestiaire`), suppression de la passerelle | **faite** (références inchangées ; les écrans lisent encore l'ancienne forme) |
| 6 | Écrans : combat, afficheur, bestiaire, créateur, rencontre ; bouton des dés à 390 px | **faite** (vérifiée au Brave isolé à 1300 et 390 px, avec un pack façon COF, un pack étranger et sans pack). La capacité qui préparait la mauvaise attaque est corrigée à part |
| 7 | Pack inventé hors famille COF : combat complet, non-fuite | **faite** (`TestCombatHorsCOF`, pack `internal/serveur/testdata/etincelles.json` : d20, aucune clé commune avec COF, réduction en pourcentage, critique sur les seuls dés ; page des joueurs et afficheur vérifiés) |
| 8 | Clôture : `rg`, suite complète, écrans, docs, relecture, PR (sans fusion) | **faite** (PR 97, fusionnée) |

Depuis l'étape 1, `git diff` sur `internal/*/testdata/reference` doit rester **vide** : la projection des tests se réécrit, jamais leurs JSON. `-maj` n'est plus permis.

**Capacité qui prépare une attaque** (corrigé avec l'accord du MJ, 23 décembre 2026) : elle choisit la première attaque du type qu'elle dit ; si le PJ n'en a aucune, rien n'est choisi, l'écran le dit et l'attaque ne part pas.

Corrigé en passant : entre 1181 et 1280 px, le journal passait sous le combat et laissait une colonne vide ; « Poser un effet » ne reconnaissait plus les cibles « arme choisie » depuis le lot 2.

### Lot 4 : avancement

Fusionné (PR 98, 23 décembre 2026).

| Étape | Contenu | État |
|---|---|---|
| 0 | Réponses du MJ, ADR corrigé | **faite** |
| 1 | Feuille découpée en blocs, aspect identique | **faite** : HTML identique octet pour octet (MJ, page des joueurs, feuille verrouillée et déverrouillée, vierge, sans pack ; 1300 et 390 px) |
| 2 | Rendu de `feuille.pages` (`js/blocs.js` place, `views/feuille.js` dessine), blocs non placés à la fin, `masques`, `VersionModele` 19 | **faite** (`TestBlocsJS`, `TestMasquePackMJ`) |
| 3 | Noms du pack (`termes`) sur la fiche PJ, champs masqués | **faite** (`TestTermesDuPack`) |
| 4 | Mode libre : messages, choix à la création d'un univers (`POST /api/univers/nouveau`, `libre` ou `pack`) | **faite** (`TestSystemeALaCreation`, `TestModeLibre`) ; un pack choisi active aussi les feuilles (gardé par le MJ) |
| 5 | Pack d'exemple `exemples/lanternes.json` et `exemples/README.md` | **faite** : importé comme celui d'un utilisateur (`TestPackExemple` : feuille, montée, repos, combat, non-fuite ; `TestExemples` : les packs du README aussi). Le format a suffi |
| 6 | Suite complète, écrans, docs, relecture, PR (sans fusion) | **faite** (PR 98, fusionnée) |

**Sécurité des packs** (revue puis corrections demandées par le MJ, 23 décembre 2026, un commit et un test chacune, sur `feat/mode-libre`) :
- `niveau_max` à 100 au plus, boucle bornée dans le code (un pack à 100 000 niveaux tenait une lecture de feuille 8 s) ;
- filtre des joueurs calculé une fois par pack lu (une longue chaîne de valeurs réservées : feuille d'une joueuse de 2,3 s à 3 ms) ;
- montée de niveau : coût, permission et niveau d'un rang tus, et refus neutre, s'ils lisent un champ réservé ;
- caractères invisibles et de sens d'écriture refusés à l'import ; `constructor`, `prototype`, `__proto__` refusés comme clés ;
- textes d'un pack : 4 Mo en tout, dont 512 Ko hors des éléments de parcours ;
- politique de sécurité des pages : balises `<style>` bloquées, attributs `style` gardés ;
- pack reçu par synchronisation, fichier `.cofdm` ou export : mêmes limites ; les caractères invisibles rangés par une version plus ancienne sont retirés, sans bloquer l'échange.
- **Accepté tel quel par le MJ** : le `429` rendu au second de deux imports lancés en même temps par un même compte. Il suffit de recommencer.

### Décisions du MJ (bêta 2, 23 décembre 2026)

Format des quatre lots arrêté dans l'ADR (« Format de la bêta 2 »), avant tout code. Réponses du MJ aux questions de fond, toutes les recommandations validées :

1. « Critique sur » : 0 = maximum du dé, défaut 0 ; un bonus sur `crit` part du maximum quand la valeur est 0 ; champ masqué si aucun jet ne lit `crit`. Reprise 10 → 11 (20 → 0). **Bornes** (MJ, 23 décembre au soir) : la borne haute est le maximum du dé du pack, pris sur les jets qui lisent `crit` (100 en d100) ; 21 reste refusé en d20, et cette référence ne change pas. Références des feuilles : `crit` 20 → 0 autorisé, dans un commit à part (f6969ee).
2. Sans seuil, le palier décide du toucher ; `degats_jet` lit `rang`, `marge`, `ecart`.
3. Opposition d'une attaque : défense choisie par le MJ (première par défaut, « aucune » possible). Une riposte qui blesse l'attaquant reste au MJ, hors de ce lot.
4. Variantes : cases cumulables, précochées par les états ; `annule` entre deux variantes, montré à l'écran, le MJ garde le dernier mot.
5. Sauvegardes : `combat.sauvegardes`, à côté de `combat.test`.
6. Pertes de ressource : en combat **et** hors combat depuis la feuille, par le MJ ; le joueur voit la perte sur sa feuille, jamais le montant prévu.
7. `combat.reduction_sans_jet` ; absente pour COF tant que le MJ n'a pas vérifié la règle.
8. Localisation affichée ; sa formule lit `dizaine` et `unite`.
9. Résistances : modes déclarés ; un même mode d'un même type ne compte qu'une fois, modes différents dans l'ordre du pack ; jamais moins de 0 ; arrondi de la formule. **Confirmé par le MJ** : quand deux sources donnent le même mode avec des valeurs différentes, la plus grande l'emporte (exception au cumul des bonus).
10. Plusieurs parts de dégâts dès le projet 21 : modes part par part, puis la réduction une fois sur le total ; vrais dés part par part.
11. Zones : nombre de cibles plafonné ; une dépense sur un jet commun est recalculée pour toutes les cibles.
12. Monnaies : entiers seulement (un pack en dollars déclare dollar = 100 et cent = 1) ; le reste d'un partage reste au pot.
- **Sauvegarde avant reprise** : si elle échoue, l'univers ne s'ouvre pas et n'est pas modifié (message clair) ; bureau et serveur ; jamais effacée par les quotas ; son test restaure l'univers d'avant. Vérifier ensuite que `CLAUDE.md` dit vrai.
- **Branches** : PR empilées (`feat/moteur-d100` → `feat/types-degats` → `feat/effets-zone` → `feat/monnaies-pack`) ; la bêta 2 part de la dernière, avec l'accord du MJ. Arrêt et bilan court à la fin de chaque lot.

### Bêta 2 : avancement

Consigne du MJ (24 décembre 2026) : lot 5 validé sur le code, enchaîner les trois derniers lots sans l'attendre, une branche et une PR empilée chacun, rien de fusionné ni publié sans son accord ; s'arrêter si un lot oblige à changer le format, `versionDonnees` ou une référence COF.

| Lot | Branche | PR | État |
|---|---|---|---|
| 5 | `feat/moteur-d100` | 99 | codé, relu, validé sur le code par le MJ ; à essayer sur la bêta 2 |
| Projet 21 | `feat/types-degats` | 100 | codé (moteur, écrans, parcours `degats`), relu et corrigé, modèle 21 ; à essayer sur la bêta 2 |
| Projet 20 | `feat/effets-zone` | 101 | codé (moteur, écrans, parcours `zone`), moteur relu et corrigé, modèle 22 ; à essayer sur la bêta 2 |
| Monnaies | `feat/monnaies-pack` | 102 | codé (moteur, écrans, parcours `monnaies`), moteur relu et corrigé, modèle 23 ; à essayer sur la bêta 2 |

**Décision du MJ (24 décembre 2026)** : la bêta 2 ne se publie pas maintenant ; le travail continue et tout se publiera à la fin, à sa demande. Commande, le moment venu, depuis la dernière branche de la pile (aujourd'hui `feat/combat-du-pack`) : `gh workflow run release.yml --ref feat/combat-du-pack -f canal=test -f base=1.8.0`, approuvée par lui ; puis ses essais ci-dessous. Fusion ensuite, dans l'ordre 99, 100, 101, 102, 103, 104, chaque PR du dessus reportée sur `main` avant celle du dessous. **Prochaine étape** : la bêta 3, voir ci-dessous.

`outils/essais/comparer_univers.py` suit le nouveau format (« critique sur » 0 = maximum du dé ; bourses, butins et pots communs comparés ; un type, une résistance ou une zone apparus à la conversion est un défaut). Essayé sur un univers inventé seulement : les univers du MJ restent à comparer par lui.

#### Essais du MJ pour toute la bêta 2

Sur des **copies** de ses univers, bureau et serveur mis à jour ensemble (modèle 25 si la version essayée part de `feat/combat-du-pack`).

1. **Ouverture** d'un univers de la bêta 1 : il s'ouvre seul, une copie `reprise` est dans ses sauvegardes, les chiffres des feuilles sont les mêmes. `comparer_univers.py` sur ses univers 1.7.x : aucun défaut.
2. **Combat COF ordinaire**, vrais dés puis dés virtuels : attaque, critique, chance, capacité, « Annuler » : rien ne doit avoir changé.
3. **Pack d100** (`exemples/veilleurs.json` ou `compagnie.json`, univers neuf) : attaque avec défense opposée, sauvegarde de groupe, perte de ressource en combat puis depuis la feuille.
4. **Types de dégâts** (`exemples/lanternes.json`) : monstre avec une résistance et une vulnérabilité, arme à deux types ; total juste, rien de cela sur l'afficheur ni chez les joueurs.
5. **Zone** : une attaque de monstre sur trois PJ (elle se règle aussi dans un univers COF, sans sauvegarde), un montant corrigé, « Appliquer à tous », « Annuler » ; puis « Brasier » (lanternes, sauvegarde et moitié : elle attend « Appliquer », même aux dés virtuels, et un PJ peut dépenser sur sa sauvegarde d'ici là) et « Grand fauchage » (compagnie, un seul jet).
6. **Monnaies** : dans un univers COF, bourse, butin versé au pot, partage, annulation : tout reste en po, pa, pc. Dans un pack d'exemple, ses monnaies à la place.
7. **Bureau relié au serveur** : une perte, un repos ou un objet utilisé depuis la feuille pendant un combat du serveur s'y voit aussitôt.
8. **Tablette d'un joueur et afficheur** pendant ces combats : aucun chiffre d'adversaire, aucune mention de zone, de résistance ou de sauvegarde.

9. **Pack importé sur des feuilles qui n'ont pas ses caractéristiques** (univers libre, puis `exemples/lanternes.json`) : la feuille s'enregistre, ce qui manque est « à saisir » ; sans sa vie le PJ reste hors du combat, sinon il s'y bat et un jet qui lit ce qui manque est refusé en le nommant ; la feuille complétée, le combat suit.

Tranché par le MJ (24 décembre 2026), codé sur `feat/monnaies-pack` :
- Une zone **avec sauvegarde** attend toujours « Appliquer », dés virtuels compris, pour qu'un PJ puisse dépenser sa chance. Sans sauvegarde, rien n'a changé (`TestZoneCapaciteAttend`, parcours `zone`).
- Un joueur dont la feuille est ouverte à l'édition peut changer ses **résistances saisies**, comme ses attaques : **voulu**, à ne pas « corriger ».
- Un pack importé sur des feuilles qui n'ont pas ses caractéristiques n'empêche plus de les enregistrer : ce qui manque est « à saisir », ce qui en dépend n'est pas calculé, aucun chiffre n'est inventé ni rangé ; un combat le signale au MJ seul (`TestFeuilleASaisir`, `TestCombatASaisir`, `TestTableASaisir`, parcours `a-saisir`). La feuille enregistrée par le MJ complète le combat en cours, jamais une écriture d'un joueur.

Relecteur passé sur ces corrections et sur les écrans des zones et des monnaies (24 décembre 2026) : aucune fuite ; dix défauts, tous corrigés avec un test ou un parcours, sauf mention. Moteur : une ressource donnée au combat seul rangeait un maximum 0 sur la feuille (`TestCombatDonneSansFeuille`), un pack importé en plein combat se jouait à 0 (`TestPackImporteEnCombat`), un état lisant une valeur manquante était ignoré (`TestEtatSurValeurASaisir`), une initiative inconnue s'écrivait 0 au journal. Écrans : une zone en attente n'est plus cachée par « Viser », ni remplacée par le tour suivant ou un autre jet sans le redemander ; une dépense n'efface plus les saisies des autres cibles ; le joueur garde sa proposition quand le pot change ; plus de double envoi au pot (côté MJ, garde ajoutée sans parcours) ; une valeur refusée puis effacée ne revient pas.

Parcours d'écran rejoués le 24 décembre 2026 dans un Chrome sans fenêtre : les douze, à 1300 et 390 px, sans erreur (univers inventés). Rien vu sur les univers du MJ.

Connu, non corrigé :
- Une attaque dont le bonus est « ? », faute de caractéristiques, montre ses dégâts sans la part qui en dépend, et ne le dit pas (elle ne se joue pas en combat).
- Une valeur déjà rangée **hors des bornes** du nouveau pack reste refusée à l'enregistrement, avec ses bornes : à corriger à la main.
- Un pack qui déclare ses monnaies sans `abrege` montre leur nom entier (« 12 Pièce d'or »).
- La fiche d'un combattant ne montre pas les résistances que lui donne un état ou un effet ; elles comptent bien dans le calcul.
- L'import d'un bestiaire ne vérifie pas les clés de types et de zones : une clé inconnue est gardée, sans effet et signalée.

### Bêta 3 : programme et avancement (24 décembre 2026)

**Programme du MJ** : jouer à la majorité des grands jeux, sans éditeur de pack (les packs seront écrits par une IA à partir d'un livre scanné). Détail des lots dans `PROJETS.md`. Les projets 13, 16, 17, 18 et 19 passent en 1.9. Ses essais de la bêta 2 viendront plus tard ; aucune fusion, aucune publication d'ici là.

| Lot | Branche (empilée) | Contenu | Modèle | État |
|---|---|---|---|---|
| 1A | `feat/des-du-pack`, sur `feat/monnaies-pack` | dés et symboles du pack, tests, tables (étapes A à C) | 24 | codé, PR ouverte vers `feat/monnaies-pack`, à essayer |
| 1B | `feat/combat-du-pack` | dégâts, encaissement, initiative, seize packs d'essai (étapes D et E) | 25 | codé, PR 104 vers `feat/des-du-pack`, à essayer |
| 2 | `feat/pack-par-ia` | guide pour une IA, toutes les erreurs d'un coup, plusieurs fichiers | 25 | codé, PR vers `feat/combat-du-pack`, à essayer |
| 3 | `feat/creation-pj` | assistant de création de PJ (27) | 26 | à faire |

`versionDonnees` reste à 11 : que des ajouts, aucune reprise.

**Fait** : l'épreuve des seize jeux, les manques classés, le format des trois lots pensé en une fois, les étapes et huit questions, dans l'ADR (« Format de la bêta 3 »). « Dés à symboles » sort de ce qui est hors schéma ; les cartes y restent.

- **Résultat de l'épreuve** : douze jeux se jouent en corrigeant une partie à la main, quatre sont impossibles (Daggerheart, Genesys, Star Wars FFG, La Légende des Cinq Anneaux), aucun n'est couvert de bout en bout. Le manque le plus répandu n'était pas dans la demande : **aucun jet du pack ne se lance hors combat**, et un test ne porte que sur une caractéristique.
- **Vérifié** : la forme des jets et les refus de l'import, par des essais jetables sur le moteur (non gardés). **Non vérifié** : les règles des jeux, citées de mémoire ; les packs d'essai du lot 1 trancheront.
- **Départ sain** : Go 1.27.5, `gofmt`, `go vet` et `go test` sans erreur sur `feat/monnaies-pack` (ef25bc6), CI de la PR 102 verte.

**Réponses du MJ (24 décembre 2026)** : d'accord sur tout, avec ces changements.

- **Test lancé par un joueur** : il ne touche jamais un combat en cours ; une difficulté ou un réglage du MJ n'est montré que si le MJ l'a rendu public ; limite de fréquence, comme les dés. La nouvelle écriture va dans `CLAUDE.md` et `docs/API.md`, avec son test de non-fuite.
- **Réserve commune** : une valeur par univers, remise à zéro d'un geste par le MJ.
- **Lot 1 en deux PR empilées** : 1A « dés et tests » (étapes A à C), 1B « combat » (étapes D et E). Modèles 24 et 25, puis 26 pour le lot 2 et 27 pour le lot 3.
- **Notation** : une clé de dé ou de symbole commence par une lettre ; toute écriture ambiguë est refusée, avec un exemple correct.
- **Valeur jamais fournie** : une formule qui en lit une est refusée à l'import, jamais comptée 0. Si un pack accepté en bêta 2 devenait refusé, s'arrêter et expliquer.
- **Règles** : vérifier Naheulbeuk (naheulbeuk.com) et D&D 5e (SRD) si le réseau le permet, sans rien en copier ; les autres jeux « à confirmer avec le livre ». Fait en partie le 24 décembre 2026 (accès ouvert par le MJ ; détail dans l'ADR). La table d'un critique dépend du type d'arme dans Naheulbeuk : `attaques[].tables`, et `tables` sur une arme.
- **Packs d'essai** : strict nécessaire, un seul parcours commun ; Cthulhu, Naheulbeuk, D&D 5e, Warhammer, Genesys, Vampire, puis les autres.
- **Étape A** : l'analyseur unique donne exactement les mêmes résultats que les deux anciens, références COF comprises.
- Consigne : enchaîner A à C, ouvrir la PR 1A, s'arrêter avec un bilan court. Aucune fusion ni publication.

**Décision du MJ sur la « valeur jamais fournie » (24 décembre 2026)** : refusée à l'import, avec la formule, la valeur, celles qu'on peut lire et la correction ; un pack déjà rangé garde ses résultats (ouverture, synchronisation, sauvegarde et export JSON restaurés), avec un avertissement au MJ seul. Table de critiques : l'arme, puis le type d'attaque, puis le palier. Un pack inventé du dépôt qui ne passe plus se corrige et se note ici ; arrêt si un pack COF ou une référence COF est touché.

- Packs inventés corrigés : `internal/pack/testdata/brumes.json`, le pack de `internal/pack/lot5_test.go`, et les deux exemples de dizaines de l'ADR (`bonus_des` devient le paramètre `p.des_bonus`).
- Pour que la correction proposée existe, `jets[].parametres` est arrivé avec le refus, avant l'étape B.

**Lot 1A, ce qui existe** (écarts avec le format : ADR, « Tel que codé (1A) ») :

- A : `internal/des`, seul analyseur de la notation, dés et symboles du pack ; mêmes résultats que les deux anciens, références COF inchangées.
- B : `internal/jets`, résultats, `compte`, paramètres, dés gardés au choix, dés soustraits.
- C : tests, tables, effets, réserves et montants libres en combat (`internal/combat/suites.go`) et hors combat (`internal/serveur/essais.go`, `reserves.go`) ; écrans du combat, du lanceur du MJ, des joueurs et de l'afficheur ; parcours d'écran `des-pack`.

**À essayer par le MJ (1A)**, avec un pack qui déclare des dés, des tests et des tables (`internal/pack/testdata/brumes.json` en est un, inventé) :

- Un univers COF : feuille, combat, dés, tout comme avant.
- Paramètres : importer un pack dont un jet d'attaque lit `difficulte` : refus clair, avec quoi écrire à la place. Un univers qui avait déjà un tel pack s'ouvre, avec un avertissement sur le tableau de bord, pour vous seul.
- Bouton des dés : `2dbrume+1d6`, une écriture ambiguë (`2brume`), les dessins des faces.
- Panneau des dés du MJ : lancer un test, le cacher, le demander à un joueur, avec et sans « public » ; tirer sur une table ; changer une réserve et tout remettre à zéro.
- Page des joueurs : lancer un test pour son PJ pendant un combat (le combat ne bouge pas), aux vrais dés, garder ses dés, dépenser, « Je ne dépense rien » ; feuilles verrouillées, ce qui change est proposé au MJ.
- Combat : attaque et test aux vrais dés en touchant les faces, dés à choisir, effets avec « Appliquer » puis « Annuler », table d'un palier, puis celle d'une arme (feuille, objet, monstre).
- Afficheur : dés sortis et réserves visibles, rien d'un jet caché.
- Bureau relié, serveur coupé : changer une réserve ou demander un test dit que le serveur ne répond pas, et rien ne change.

PR 103. Relecture faite : huit points trouvés, tous corrigés (dont une fuite : un résultat du jet pouvait recopier un champ réservé au MJ). Non essayé : une vraie coupure réseau en pleine requête, les univers COF réels du MJ.

**Lot 1B, ce qui existe** (`feat/combat-du-pack`, sur `feat/des-du-pack` ; modèle 25, références COF inchangées) :

- D : moteur (`internal/pack/coups.go`, `internal/combat/coups.go`) et écrans (parcours `coups`) : réduction qui lit le palier, dés en plus d'un palier, dés de dégâts qui explosent, jauge visée, valeurs d'arme, encaissement, armure qui s'use, issues d'une zone par palier, initiative lancée, repos et montée de niveau à plusieurs dés.
- E : seize packs d'essai inventés (`internal/pack/testdata/jeux/`), joués par un seul parcours (`TestJeux`, `internal/serveur/jeux_test.go` ; les parties, dés choisis, dans `jeux_parties_test.go`). `JEUX=1 go test -tags "sqlite_fts5 nogui" -v -run TestJeux ./internal/serveur` montre chaque étape.
- **Ce qu'ils montrent** : plus aucun jeu impossible. Après les ajouts ci-dessous, neuf couverts (D&D 5e, Pathfinder 2, Cthulhu, Naheulbeuk, Daggerheart, Genesys, Star Wars FFG, L'Anneau Unique, La Légende des Cinq Anneaux) et sept avec un contournement. Six manques nouveaux (28 à 33 du tableau de l'ADR).
- **Ajouts demandés par le MJ après ces essais** (25 décembre 2026 ; `VersionModele` reste 25, `versionDonnees` 11) :
  - 28, un palier relance les dés de l'arme : `degats.relance` (`fois`, `bonus` si le bonus fixe compte aussi, `parts` si les autres dégâts sont relancés). `facteur` garde son sens. Aux vrais dés, l'écran dit quoi lancer.
  - 29, jauges d'une créature au bestiaire (`ressources`, par clé du pack), reprises au lancement du combat ; jamais chez les joueurs ni sur l'afficheur.
  - 30, le jet d'une attaque lit les valeurs de l'arme (`arme.<clé>`) ; ailleurs, refus à l'import.
- **Décision du MJ** : les manques 31, 32 et 33 vont en 1.9 (`PROJETS.md`).
- Défaut trouvé par ces essais et corrigé : avec une initiative lancée, un test ou une perte hors combat tirait un dé d'initiative pour rien.

Relecteur passé : aucune fuite, références COF inchangées. Corrigés, avec un test : dans une zone, une dépense sur une cible rouvrait l'encaissement déjà payé d'une autre (`TestEncaissementZoneDepense`) ; un pack importé pendant un encaissement pouvait bloquer le coup ou prendre la formule d'une autre attaque (`TestEncaissementPackChange`). Noms des packs d'essai trop proches de ceux des jeux : remplacés. Descriptions MCP complétées. Les 28 parcours d'écran passent (1300 et 390 px).

Ajouts 28 à 30 relus à part : aucune fuite. Corrigés, avec un test : un critique d'office pouvait donner le palier d'une autre arme (`TestCritiqueDOfficeSelonArme`) ; une dépense était refusée après l'import d'un pack qui a une valeur d'arme de plus (`TestDepenseValeurArmeNouvelle`) ; une créature passée du côté des PJ montrait ses jauges sur l'afficheur (parcours `coups`) ; deux tests de fuite prenaient parfois une heure ou un identifiant pour une fuite.

Connu, non corrigé :
- Initiative relancée à chaque round : « Précédent », au début d'un round, suit le nouvel ordre, pas celui du round d'avant. « Annuler » revient exactement en arrière.
- L'export Obsidian n'écrit pas les valeurs d'arme d'un objet.

**À essayer par le MJ (1B)** :

- Un combat COF ordinaire : mêmes clics, mêmes écrans, mêmes chiffres.
- Avec un pack qui s'en sert (ceux de `internal/pack/testdata/jeux/` s'importent dans un univers neuf) : une attaque à encaisser, le faire puis le passer ; une attaque sur une autre jauge ; une armure qui s'use ; « Annuler » après chacune.
- Saisir les valeurs d'une arme sur la feuille, sur un objet et sur l'attaque d'un monstre.
- Critique qui relance les dés de l'arme (pack `dnd5`, `cthulhu` ou `daggerheart` du même dossier), aux dés de l'application puis aux vrais dés : l'écran dit-il clairement quoi lancer et quel total saisir ?
- Bestiaire, « Jauges » d'une créature : les remplir, lancer un combat (elles y sont), l'enregistrer à nouveau ; puis une créature sans jauge.
- Une zone dont la sauvegarde a plus de deux issues ; un combat à l'initiative lancée, aux dés virtuels puis aux vrais dés ; un repos et une montée de niveau à plusieurs dés.
- Tablette d'un joueur et afficheur pendant ces combats : rien de l'encaissement, des valeurs d'arme ni des jauges d'un adversaire.
- Bureau relié au serveur : les mêmes gestes, le combat tournant sur le serveur.

**Lot 2, ce qui existe** (`feat/pack-par-ia`, sur `feat/combat-du-pack` ; modèle 26, `versionDonnees` 11 inchangé, références COF inchangées ; ADR, « Tel que codé (lot 2) » et « Les fichiers d'un jeu ») :

- **Import** : toutes les erreurs d'un coup (200 au plus), chacune avec son fichier, son endroit, ce qui a été lu et ce qui est attendu ; plusieurs fichiers vérifiés ensemble, créatures comprises (elles vont au bestiaire) : tout entre, ou rien. Aux Paramètres et à la création d'un univers.
- **« Copier pour l'IA »** sous un import refusé : un texte prêt à coller ; sans presse-papiers, il s'affiche.
- **`exemples/GUIDE-IA.md`** : à donner seul avec le livre ; l'application le donne aussi à télécharger (Paramètres → Bestiaire et règles, et fenêtre « Nouvel univers »). `TestGuideIA` importe chaque extrait et vérifie que toute clé du format y est montrée et expliquée.
- Défaut trouvé et corrigé en écrivant le guide : l'import en plusieurs fichiers refusait les valeurs d'une créature (`v.esquive`).

**Les fichiers d'un jeu, décisions du MJ (24 décembre 2026)** :

- Trois sortes de fichiers, qui citent la même `cle` : **règles** (un), **bestiaire** (un), **extras** (autant qu'on veut, un par supplément). Règles et bestiaire suffisent pour jouer. Dans un extra, jamais de monstre ni de règle nouvelle.
- Un seul bouton « Importer… », avec un aperçu avant d'écrire. Réimporter ajoute et met à jour, et ne supprime **rien** ; ce que le MJ a modifié est compté, gardé, et il choisit. Ce que de nouvelles règles casseraient est listé avant d'écrire.
- Un fichier peut venir en morceaux ; l'écran propose ensuite le fichier unique. Un export par fichier, réimportable tel quel.
- **Équipement** : un catalogue dans les règles et les extras ; sur la feuille, une copie modifiable, que le catalogue ne change plus. La saisie libre reste.
- **Exemples de contrôle** dans chaque fichier, rejoués par le vrai moteur ; « livre » ou « calculé » ; un écart n'empêche jamais d'importer.
- **« À jouer à la main »** dans chaque fichier : ce que le format ne décrit pas. Écran des règles et combat, MJ seul.

Choix faits en codant, à confirmer par le MJ :

- Le sélecteur d'équipement est sur la feuille **du MJ** seulement, pas chez les joueurs ; l'objet choisi arrive non porté.
- Le catalogue ne se modifie pas dans l'application (on réimporte), mais un objet s'en retire. L'équipement n'empêche pas de retirer un extra, puisque les feuilles en ont une copie.
- L'export du bestiaire donne tous les monstres de l'univers, les vôtres compris ; ce que les règles n'ont pas en est retiré, et l'écran le dit avant.
- « Exporter le pack » a disparu au profit d'un export par fichier et de la bibliothèque.
- Les comptes annoncés par un fichier (`attendus`) se vérifient à l'import seulement.

**Épreuve du guide** : à chaque tour, un agent neuf reçoit le guide et un livre inventé de 24 pages, avec des pièges (chiffre absent, deux chiffres contraires, règles que le format ne sait pas écrire, dé à symboles). L'import passe par la vraie application.

| Tour | Agent | Allers-retours avec les erreurs | Ce qui en ressort |
|---|---|---|---|
| 1 | le plus capable | 0 : accepté au premier import | pièges tous signalés ; un combat joué avec ce pack tombe juste. 23 remarques sur le guide, la plupart suivies |
| 2 | plus modeste | 1 (2 erreurs) | la première correction **retirait une règle** au lieu de la récrire : consigne ajoutée au guide |
| 3 | plus modeste | 0 | pièges signalés, règle gardée ; trois règles laissées en texte alors que le format sait les écrire : guide précisé |
| 4, trois sortes de fichiers | le plus capable | 0 | un livre et un supplément inventés (règle nouvelle, créatures, type de dégâts qui traverse l'armure) : règles, bestiaire et extra acceptés ensemble, chaque chose dans son fichier, 19 exemples sur 19 justes, 5 règles à la main. 21 remarques ; les utiles sont dans le guide, dont une erreur de l'exemple (« deux mains » ne prenait qu'une main) |

Les précisions des tours 3 et 4 n'ont pas été rejouées par un agent. À retenir : un pack accepté n'est pas forcément complet ; le compte rendu de l'IA se lit.

Les 36 parcours d'écran passent (18 parcours, deux largeurs) (1300 et 390 px). Relecteur passé. Corrigés, avec un test : une clé géante dans un fichier pouvait saturer la mémoire d'un serveur (`TestPackCleGeante`) ; une section à `null` était refusée par l'import seul ; quelques erreurs en cachaient d'autres sans rapport (`TestExaminerErreursIndependantes`, `TestPackCreaturesReglesFautives`) ; un fichier coupé juste après une virgule n'était pas dit coupé (`TestExaminerCoupe`) ; limites des listes fausses dans le guide.

Non essayé : un vrai livre scanné, et une IA autre que Claude.

Levé : un type de dégâts qui ignore l'armure s'écrit en faisant de l'armure une résistance aux autres types (trouvé par l'agent du tour 4, désormais dans le guide).

**Relecture des fichiers d'un jeu** (25 décembre 2026), neuf défauts corrigés, chacun avec un test :

- les exemples de contrôle d'un gros jeu pouvaient occuper un serveur plusieurs minutes : recherche par index, 20 secondes au plus (`TestControleBorne`, qui vérifie aussi qu'une panne du moteur n'empêche pas l'import) ;
- « ce qui casserait » oubliait un monstre modifié par le MJ et gardé (`TestJeuCasseMonstreGarde`), et sur une feuille les attaques saisies, résistances, bourse, emplacements, valeurs d'arme, tables, effets et recharges (`TestJeuCassePartout`) ;
- l'ancien import du Bestiaire écrasait en silence un monstre modifié : l'écran renvoie à « Importer… », la route garde la version du MJ ; exporter puis réimporter ne fait plus oublier qu'une fiche est modifiée (`TestJeuModifieApresExport`) ;
- un bestiaire sans `format` perdait ses exemples sans un mot (`TestJeuSansFormat`) ; le jeu entier importé avec un bestiaire perdait les siens (`TestJeuEntierEtBestiaire`) ; un extra dont il ne reste que les éléments rendait l'export non réimportable (`TestJeuExtraOrphelin`).

Seconde relecture, limitée à ces corrections : rien de bloquant ; quatre détails corrigés, dont un bestiaire en morceaux importé avec le jeu entier, refusé à tort.

Connu, non corrigé : une fiche modifiée par le MJ, exportée puis importée dans un **autre** univers, y passe pour la version du fichier ; si un PJ prend un élément d'un extra à l'instant même où le MJ retire cet extra, le retrait passe (la feuille garde sa copie, sans lien) ; deux postes hors connexion qui importent chacun un extra se mettent en conflit à la synchronisation (le MJ choisit).

**À essayer par le MJ (lot 2)** :

- Paramètres → Bestiaire et règles : télécharger le guide, le donner à une IA avec un livre à soi, importer ses fichiers ensemble, dans un univers neuf. Combien d'allers-retours ? Le compte rendu dit-il bien ce que le livre ne dit pas, et les chiffres à relire sont-ils les bons ?
- Import refusé : le message se comprend-il sans rien connaître au JSON ? « Copier pour l'IA », puis coller dans la conversation.
- « Nouvel univers » avec un pack fautif : rien n'est créé ; puis avec les bons fichiers : le pack et le bestiaire y sont.
- Réimporter les mêmes fichiers dans un univers qui a des feuilles : rien en double.
- Un univers COF : réimporter son pack comme avant, en un seul fichier ; mêmes chiffres.
- Le même import sur le serveur, et sur la tablette.
- **Trois fichiers** : importer règles et bestiaire, puis un extra seul. L'aperçu dit-il clairement ce qui va se passer ? Un extra sans les règles : refus compréhensible ?
- **Réimport** : modifier un monstre et une voie, réimporter ; ils sont comptés « gardés », et le choix de les remplacer se comprend.
- **Retirer un extra** dont un PJ se sert : l'écran nomme le PJ. Exporter chaque fichier et le réimporter dans un univers neuf.
- **Équipement** : sur une feuille, choisir une arme et une armure dans la liste ; attaque, dégâts et défense suivent. Le changer sur la feuille, puis réimporter : la feuille ne bouge pas.
- **Exemples de contrôle** : un écart se lit-il (attendu, obtenu, page) ? « Copier les écarts pour l'IA » donne-t-il une correction juste ? « Revérifier » après de nouvelles règles.
- **À jouer à la main** : les règles laissées de côté par l'IA sont-elles bien là, dans l'écran des règles et pendant un combat ? Rien chez les joueurs ni sur l'afficheur.

**Pour reprendre** : le lot 3 (`feat/creation-pj`, sur `feat/pack-par-ia`), à la demande du MJ. Consignes de la bêta 3 : arrêt au premier chiffre COF qui bouge ; aucune clé d'un jeu dans le code ; écrans utilisables par quelqu'un qui ne connaît rien à l'informatique ; à chaque lot, tests, parcours d'écran, docs, relecteur, CI verte, et la liste des essais du MJ à jour.

### Lot 5 : état et reprise (24 décembre 2026)

Branche `feat/moteur-d100`, partie de `main` ; PR vers `main` ouverte, à ne pas fusionner avant l'essai du MJ. Format qui fait foi : ADR, « Format de la bêta 2 », et ses paragraphes « Tel que codé ». Références COF du combat inchangées, références des feuilles changées seulement pour `crit` 20 → 0 (f6969ee).

| Étape | Contenu | État |
|---|---|---|
| A | Moteur de jet et format du pack (`internal/jets`, `internal/pack`) | **faite** |
| B | « Critique sur », reprise 10 → 11, copie obligatoire avant reprise | **faite** |
| 1 | Deux défauts : défenses et dégâts selon le jet chez les joueurs ; copie avant reprise vérifiée dans tous les cas d'erreur (`rangerCopie`, `exigerCopie`) | **faite** |
| 2 | Combat : défense opposée, `degats_jet`, variantes choisies, localisation, test opposé par le pack, sauvegardes et pertes (`internal/combat/serie.go`), réduction sans jet, `pertes` d'un monstre | **faite** (`internal/combat/lot5_test.go`) |
| 3 | Pertes hors combat (`POST /api/feuilles/{id}/pertes`, `internal/serveur/pertes.go`), non-fuite | **faite** (`TestCombatD100SansFuite`) |
| 5 | Deux packs d100 inventés : `exemples/veilleurs.json` (enquête), `exemples/compagnie.json` (mercenaires) ; `lanternes.json` a ses sauvegardes en combat | **faite** (`TestParcoursCompletPacks`, `exemples/README.md`) |
| 4 | Écrans : combat (défense, variantes, plusieurs dés, « Sauvegardes et pertes »), feuille (perte), bestiaire (montants), afficheur (noms des jauges tirés du pack) | **faite** (parcours `d100-enquete` et `d100-mercenaires`, 1300 et 390 px, sans erreur de console) |
| 6 | Docs (`docs/API.md`, ADR, README des exemples), parcours d'écrans, relecture (une fuite du bonus « critique sur » chez le joueur et dix autres points, corrigés) | **faite** |

**Vérifié ensuite sans le MJ** (24 décembre 2026) :
- un test par correction de la relecture : Go (`TestPerteDeVie`, `TestValeurLueParDegatsJet`, `TestSauvegardesIdentifiantHostile`, en plus de ceux déjà écrits) et écran (parcours `d100-…` : saisie gardée sur un refus, à l'arrivée d'un combattant, double clic, « reste 0 », états ou variantes) ;
- reprise 10 → 11 et sa copie sous Windows : job `reprise-windows` de *Tests* ;
- poste en `1.8.0-test.75` face à un serveur à jour, et l'inverse, avec les vrais programmes (`outils/essais/echange_versions.py --ref v1.8.0-test.75`) : poste ancien, tout est refusé des deux côtés, rien ne change ; poste à jour, rien ne part et le serveur ne change pas, mais le poste **reçoit** encore ses changements (règle du 20 octobre 2026) ; une fois à jour tous deux, tout s'échange sans conflit ;
- perte demandée depuis un bureau relié (`TestPerteDepuisUnBureauRelie`). **Défaut trouvé et corrigé** : depuis la feuille, elle arrivait sur le serveur mais son combat en cours l'ignorait, puis la défaisait ; de même un repos, un effet ou un objet utilisé depuis un bureau relié (`recalerRecues`).

Reste : l'essai du MJ (sur la bêta 2), dont la reprise 10 → 11 de ses univers réels, puis la fusion.

### Décisions du MJ (lot 4, 23 décembre 2026)

1. **Pas de renommage** des données, définitivement : `peuple`, `profil` et `voies` gardent leur clé. Le pack renomme ou masque à l'écran `peuple`, `profil` **et** `niveau` (`termes`). Masqué, un champ garde sa donnée et ne bloque aucun calcul ni écran.
2. **Mode libre = absence de pack**, sans réglage rangé. Le combat minimal du lot 3 (décision 7) y reste.
3. **Mise en page** : un bloc que `feuille.pages` ne place pas s'affiche à la fin, sauf si le pack le masque explicitement (`feuille.masques`). Un bloc masqué qui contient des données est signalé au MJ. Les filtres des joueurs restent dans le code, quoi que dise le pack.
4. La mise en page ne vaut que pour la **lecture** ; le formulaire « Modifier » garde son ordre.
5. **Création d'un univers** : sur le bureau, « Mode libre » (défaut, dés activés) ou « Importer un pack ». Sur un serveur, l'administrateur crée un univers vide et le MJ importe le pack dans Paramètres.
6. **Monnaies du pack** : pas dans ce lot ; l'ADR dit comment les ajouter sans conversion.
7. **Sauvegardes en combat** : au **lot 5**. Le test du combat ne lit que les caractéristiques ; d'ici là, la maîtrise s'ajoute dans « divers ».

Relevé au lot 4, à reprendre :

- **Choisir l'avantage d'un jet** : l'écran de combat ne propose pas les variantes d'un jet, alors que l'ADR le prévoit (« choisis par le MJ, un état ou la fiche »). Seul un état les règle ; le pack d'exemple fait ainsi. À voir au lot 5, avec les sauvegardes.
- Des aides du formulaire « Modifier » disent encore « voie » pour tous les jeux ; les titres et boutons suivent le pack s'il donne le pluriel de son type.
- Noms de champs d'un pack affichés sans échappement dans l'identité d'une feuille (défaut d'avant le lot 3) : corrigé à l'étape 2.

**Règle pour le lot 5 et la suite** : toute évolution du format rangé se fait **seule, à l'ouverture de l'univers, après une sauvegarde automatique**, sans repasser par le script de conversion. Vaut d'abord pour le « critique sur » d'une feuille (« Reste pour le lot 5 », ci-dessous). Le MJ ne convertit ses univers qu'une fois.

### Décisions du MJ (lot 3, 23 décembre 2026)

1. **Monstres** : défense, vie, initiative et réduction passent en valeurs par clés du pack, dans ce lot (une seule conversion).
2. **Tests de caractéristique** : le pack déclare leur jet (`combat.test`) et la variante « caractéristique supérieure » ; le script l'écrit.
3. **Ce que vise une attaque** : `attaques[].contre` (par exemple `cible.v.defense`).
4. **Ressources en combat** : le pack les liste, et dit à part lesquelles vont sur l'afficheur ; sans indication, l'afficheur ne montre que la vie des PJ. COF : mana et chance chez le MJ, mana seul sur la télé, comme avant.
5. **Chance sur un échec naturel** : règle générale du code, une dépense qui ajoute au total est refusée si l'échec ne tient qu'au dé. (Refus déjà dans `main` depuis le lot 1 : aucun chiffre ne change donc dans ce lot.)
6. **Jets en combat** : ceux à seuil où l'on garde un seul dé. Réserve et 2d6 : dans le moteur, avec leurs tests, mais leur combat attend le lot 5. Une attaque non gérée est refusée seule, le combat s'ouvre.
7. **Univers sans pack** : combat minimal gardé, mêmes chiffres, par un mini-pack neutre : un **fichier JSON embarqué**, lu par le même validateur que les autres, sans clé écrite en Go.
8. **Combats en cours à la conversion** : le script les liste **tous** d'un coup et s'arrête avant d'écrire quoi que ce soit, l'original intact. Les combats terminés sont convertis avec leur bilan.

Précisions prises à l'étape 5 :

- `GET /api/pack` donne aux écrans `combat` (`internal/combat/vue.go`) : attaques, ressources, valeurs, caractéristiques, états, sous leurs clés et leurs noms.
- Un pack qui a une feuille mais pas de section `combat` prend celui du mini-pack si ses formules s'y prêtent (initiative et réduction comme avant).
- Le pack change en plein combat : le combat garde la clé de vie du lancement (`vie`) ; rien d'étranger ne s'écrit sur une feuille.
- Un monstre sans `valeurs` est rejeté à l'import (ancien fichier) ; la bibliothèque passe en version 3. Un univers converti pendant l'essai du lot 2 (données 9) ne s'ouvre plus : reconvertir depuis l'original.

Méthode : la capacité magique qui prépare une attaque de contact se corrige dans un commit à part (si un chiffre change, montrer l'avant / après et attendre l'accord du MJ) ; aux étapes 4 et 5, un commit « WIP » qui ne compile pas peut être poussé sur la branche ; la PR ne s'ouvre qu'au vert ; finir et pousser une étape avant la suivante.

### Comportements relevés à l'étape 1, tranchés par le MJ (23 décembre 2026)

**Corrigés**, un commit chacun ; seules références régénérées : `opposition.json` et `chance.json`, pour ces seuls cas.

- **Échec naturel de l'opposant** : il perd le test opposé. Deux échecs naturels : les totaux départagent (égalité : le défenseur).
- **Point de chance sur une attaque déjà réussie** : refusé, rien n'est dépensé, les dégâts ne sont pas relancés. C'est une condition du pack (`"si": "!reussi"`), écrite par `outils/convertir_pack.py` : un pack converti avant ce jour l'accepte encore, le reconvertir. Vaut aussi pour un critique d'office.

**Voulus, à garder** (ne pas « corriger ») :

- **Critique d'office et 1 naturel** : contre une cible dont l'état donne un critique d'office, un 1 naturel reste un critique.
- **Point de chance d'un PJ à 0 PV** : accepté sur son attaque ratée encore affichée.
- **Dégâts d'une attaque sans formule, avec de vrais dés** : ils se saisissent quand même.

**En attente** : les dégâts d'une capacité sans jet d'attaque ignorent la réduction de la cible (`magie.json`). Le MJ vérifie la règle dans le livre ; ne rien changer d'ici là.

**Reste pour le lot 5** : le « critique sur » d'une feuille de PJ est borné à 20 et vaut 20 par défaut (`internal/fiches/feuille.go`) ; avec un d100, un jet qui lit `crit` serait critique dès 20. Les monstres ont déjà 0 = maximum du dé. À reprendre avec une hausse de version.

### Bêta 1.8.0 (décisions du MJ, 23 décembre 2026)

- **Bêta 1** : `1.8.0-test.N`, publiée sur le canal Test depuis `feat/mode-libre` (lots 3, 4 et sécurité), sans fusion ni image Docker. Le MJ fait ses essais (liste ci-dessous) sur cette bêta, avec des copies converties.
- **Pendant la bêta 1** : retours du MJ, `outils/essais/comparer_univers` (feuilles et monstres comparés à la 1.7.1), tests automatiques de bout en bout, relecture des dernières corrections de sécurité.
- **Bêta 2** (programme du MJ, 23 décembre 2026) : une branche et une PR par lot, dans l'ordre : lot 5 (d100 et d20 sous la valeur, degrés, dizaines, opposition, pertes de ressource, réserve et 2d6 en combat, sauvegardes, choix de l'avantage, « critique sur » sans borne, deux packs d'exemple inventés en d100, réduction d'une capacité sans jet déclarée par le pack) ; types de dégâts, résistances et vulnérabilités (21) ; effets de zone (20) ; monnaies du pack (po, pa, pc gardées pour COF). Format des quatre lots pensé ensemble, changé une fois.
  - Règles : tout vient du pack ; références COF inchangées (au premier chiffre qui bouge, arrêt) ; un univers en `versionDonnees` 10 se met à niveau seul à l'ouverture, après sauvegarde, avec un test ; le script de conversion écrit directement le nouveau format ; non-fuite et limites du pack à chaque ajout ; à chaque lot, tests de bout en bout et parcours d'écran complétés, relecture, CI verte, commits poussés à chaque étape verte ; PR ouvertes, non fusionnées ; aucune publication sans accord.
- **Étapes demandées par le MJ** (23 décembre 2026, pendant l'essai de `1.8.0-test.75`) :
  - **1.7.2 de sécurité** sur `fix/1.7.2`, depuis le tag `v1.7.1` (rien des packs) : Dockerfile à Go 1.26.12, `golang.org/x/net` ≥ 0.64.0 (Trivy : CVE-2026-97044, 97048, 97049, 97053), rien d'autre ; govulncheck sur la 1.7.1 ; tests complets ; *Release* `canal=aucun` (job `docker` vert) ; `VersionModele` et `versionDonnees` inchangés ; notes « Nouveautés ». **Arrêt** : le tag `v1.7.2` attend l'accord du MJ.
  - **Bêta 1** sur `feat/mode-libre` : mêmes mises à jour ; `outils/essais/comparer_univers` (copie de chaque `.cofdm` 1.7.1, conversion, comparaison des feuilles et des monstres avec la 1.7.1, `--regles`, `--profils`, écarts dus aux règles séparés des défauts) ; tests de bout en bout (packs d'exemple, COF inventé, mode libre, conversion d'un univers inventé très rempli, bureau relié avec conflits et compte joueur, fuzzing court, `-race`, gitleaks) ; parcours d'écran rejouables dans `outils/essais/` (Node sans dépendance, navigateur à profil jetable, 1300 et 390 px) ; un défaut = un test puis sa correction, un commit chacun.
  - Interdits : changer une référence COF sans accord, reconvertir les univers du MJ, données des livres, fusion, tag, publication ; le lot 5 ne commence pas.
- **Fait le 23 décembre 2026** :
  - `fix/1.7.2` poussée (depuis `v1.7.1`, seulement Dockerfile, `go.mod`, `go.sum` : x/net 0.64.0 tire x/crypto 0.60.0 et x/sys 0.50.0). Tests complets verts ; *Release* `canal=aucun` vert, job `docker` et analyse Trivy compris. `VersionModele` 15 et `versionDonnees` 7 inchangés. govulncheck sur la 1.7.1 (Go 1.26.11) : 5 failles de la bibliothèque standard atteintes par le code (envoi de fichiers `ajouterMedia` → multipart ; client HTTP de `majour.Chercher` et de la synchro), aucune dans les modules. Tag `v1.7.2` posé avec l'accord du MJ, publiée le 23 décembre 2026.
  - Bêta 1 : mêmes mises à jour ; `outils/essais/comparer_univers.py` (voir `outils/essais/README.md`) ; tests `TestParcoursCompletPacks`, `TestConversionBoutEnBout`, `TestBureauRelieFeuilleConflit` ; `outils/essais/parcours_ecrans.mjs` (6 parcours, 1300 et 390 px, 12/12) ; `go test -race` vert ; fuzzing 60 s des trois cibles sans faille ; gitleaks sans fuite.
  - Défaut corrigé : en mode libre, la fin d'un combat écrivait des PV (max 0) sur une feuille de textes (`reporterSurFeuilles`).
  - Restes : `comparer_univers` n'a tourné que sur un univers inventé ; la page des joueurs n'est vérifiée à l'écran que depuis l'ordinateur du MJ (la non-fuite réseau reste couverte par les tests Go) ; `FuzzFichierRecu` est lent (≈ 250 essais par minute).

### À essayer par le MJ avant conversion

Une seule série d'essais, à la fin du lot 3, avant de convertir les univers (décision du MJ, 23 décembre 2026). Une ligne par geste ; chaque lot complète la liste.

| Lot | Geste | Résultat attendu |
|---|---|---|
| 1 | Convertir une copie d'un univers avec `outils/convertir_pack.py`, puis l'ouvrir | L'univers s'ouvre ; fiches, voies, bestiaire et rencontres au complet ; l'original n'a pas changé |
| 1 | Ouvrir un univers d'avant la conversion | Refusé avec un message clair, sans être modifié |
| 1 | Paramètres → importer le pack système, puis le réimporter | Bilan affiché ; au second import, rien en double |
| 2 | Comparer trois feuilles converties avec la 1.7.1 (avec et sans magie, objets portés, effet en cours) | Mêmes défense, initiative, attaques, DM, PV, mana, chance et récupération |
| 2 | Feuille → Modifier → changer une caractéristique, enregistrer | Les valeurs qui en dépendent suivent ; un clic sur une valeur montre son détail |
| 2 | Porter puis ranger un objet à bonus | Son bonus s'ajoute puis disparaît ; un seul objet par emplacement |
| 2 | Repos avec un vrai dé saisi, puis en laissant le dé vide | PV rendus selon le dé, coût retiré ; sans dé, l'application le lance et le montre |
| 2 | Repos quand il ne reste rien à dépenser | Refus qui dit ce qui manque ; la feuille ne change pas |
| 2 | Monter un PJ d'un niveau, puis annuler | Gains affichés avant de valider ; après l'annulation, la feuille d'avant |
| 2 | Accorder un niveau, puis le prendre depuis la page du joueur | Le joueur lance son dé et choisit ses rangs ; le MJ voit le nouveau niveau |
| 2 | Page des joueurs, feuilles verrouillées puis déverrouillées | Verrouillée : lecture seule. Déverrouillée : modification et repos possibles ; jamais les notes du MJ |
| 2 | Utiliser un objet depuis la page du joueur, puis valider côté MJ | La proposition arrive chez le MJ ; une fois validée, l'effet est sur la feuille |
| 2 | Lancer un combat avec des PJ convertis, blesser un PJ, terminer | Mêmes chiffres que la feuille ; les PV perdus reviennent sur la feuille |
| 2 | Créer un monstre selon les règles et l'enregistrer | Mêmes chiffres qu'en 1.7.1 pour les mêmes choix |
| 2 | Univers sans pack : ouvrir une feuille et la modifier | L'écran le dit ; textes, inventaire, bourse et notes se modifient, les chiffres non |
| 2 | Bureau relié au serveur : modifier une feuille des deux côtés, puis synchroniser | Les deux changements sont là ; un conflit est signalé, rien n'est perdu en silence |
| 2 | **Non vérifié au lot 2** : ouvrir les vrais univers convertis (tous, sur des copies), parcourir feuilles, voies, bestiaire et combats | Tout s'ouvre sans erreur ; mêmes chiffres qu'en 1.7.1 |
| 2 | **Non vérifié à l'écran** : retirer le pack d'une copie d'univers qui a des feuilles, ouvrir une feuille, puis réimporter le pack | L'écran dit que le pack manque ; chiffres gardés, ni saisis ni calculés ; tout revient après le réimport |
| 2 | **Non vérifié à l'écran** : bureau relié à un serveur, ouvrir une feuille, faire un repos, monter un niveau, lancer un combat | Mêmes écrans et mêmes chiffres des deux côtés ; le combat tourne sur le serveur |
| 3 | Convertir un univers qui a un combat en cours | Le script liste tous les combats en cours et s'arrête sans rien écrire |
| 3 | Rejouer un même combat en 1.7.1 et sur la copie convertie, avec les mêmes dés réels (touché, raté, critique, capacité à mana) | Mêmes totaux, mêmes verdicts, mêmes dégâts |
| 3 | Rater d'un point, puis dépenser un point de chance ; faire un 1 naturel | Le raté est rattrapé ; sur le 1, la dépense n'est pas proposée |
| 3 | Toucher une capacité à attaque d'un PJ qui a plusieurs types d'attaque | L'attaque du bon type est choisie, avec son bonus ; coût et DM de la capacité |
| 3 | La même, pour un PJ sans attaque de ce type | « Aucune : à choisir » et un message ; rien ne part tant qu'une attaque n'est pas choisie |
| 3 | Test opposé avec des dés réels : 1 naturel de l'opposant, puis 1 des deux côtés | L'opposant perd, même avec un plus grand total ; sur deux 1, le plus grand total gagne |
| 3 | Réussir une attaque avec un PJ qui a des points de chance | Aucune dépense proposée ; chance et dégâts inchangés |
| 3 | Poser un état du pack, un état libre et un effet sur l'arme choisie, puis passer les tours | Bonus et malus comptés, durées qui baissent ; l'état libre reste une note |
| 3 | Menu du combat → Rappel des règles appliquées | Règles conformes au livre : le texte est écrit d'après le pack |
| 3 | Terminer le combat, lire le bilan, rouvrir les feuilles | PV, mana et chance restants sur les feuilles |
| 3 | Afficheur sur la télé et page des joueurs pendant le combat | PV et mana des PJ sur la télé ; aucun chiffre d'un adversaire, aucun combattant caché |
| 3 | Bestiaire : modifier un monstre maison, en dupliquer un officiel | Défense, vie, initiative, réduction et attaques gardées |
| 3 | Lancer un combat dans un univers sans pack | Combat minimal : attaques et dégâts, sans critique, ni chance, ni budget d'actions |
| 4 | Ouvrir une feuille COF convertie, chez le MJ et sur la page du joueur | Même aspect qu'à la fin du lot 3 |
| 4 | Mes univers → Nouvel univers → « Mode libre », puis créer un PJ, une séance, lancer des dés | Tout marche, dés activés, aucune alerte de pack |
| 4 | Nouvel univers → « Importer un pack » avec `exemples/lanternes.json` | Univers prêt, feuilles activées, feuille en trois onglets |
| 4 | Le même avec un fichier faux | La raison s'affiche, aucun univers n'est créé |
| 4 | Pack d'exemple : créer une Allumeuse de niveau 3, la monter, prendre une nuit, mener un combat | Maîtrise, sauvegardes et huile suivent le niveau ; l'avantage se pose comme un état |
| 4 | Changer `termes` d'un pack (renommer, puis masquer le niveau) et réimporter | Fiche, feuille, écran du MJ et page du joueur suivent ; la donnée revient quand on ne masque plus |
| 4 | **Non vérifié à l'écran** : mise en page d'un pack sur la page d'un compte joueur (édition serveur) | Mêmes onglets, rien de réservé au MJ |
| 3 | **Non vérifié à l'écran** : combat d'un bureau relié, connexion coupée puis rendue | Le combat s'arrête à la coupure et reprend seul |

### Décisions du MJ (22 décembre 2026)

- ADR 0001 accepté (« Je valide tout »).
- **Moteur de jet** : des familles paramétrables (dé, sens de comparaison, paliers, réserve, explosion), pas un moteur par jeu ; l'ADR couvre d20 + mod, jet sous la valeur (d20 et d100), réserve de dés, 2d6 à paliers.
- **Conversion et gel** : une seule conversion des univers du MJ (bureau et serveur ensemble, liaison refaite), au passage à la 1.8.0 ; d'ici là, sa production reste en 1.7.2.
- **Champs du PJ** : `peuple` et `profil` deviennent `origine` et `metier` ; `niveau` reste. Le pack donne leur nom ou les masque, le schéma reste dans `internal/modele`.
- **Pack D&D 5e du lot 4** : hors du dépôt, avec les fichiers du MJ. Le dépôt reçoit un pack inventé de même mécanique.
- **Lot 5** : jets, degrés, opposition et pertes de ressource. La localisation est seulement affichée.
- **Tests de référence** : au début du lot 1.
- La règle « aucune donnée des livres » vaut aussi pour les packs : le dépôt ne contient que le format et des packs inventés.

### Décisions du MJ (lot 2, 23 décembre 2026)

- **Sans pack** (ou pack sans feuille) : les chiffres rangés sont gardés, mais ni saisis ni calculés.
- **Groupe « attaques »** (un bonus sur toutes les attaques) : déclaré par le pack (`groupes`), plus écrit dans le code.
- **Compétences** faites au lot 2 ; la **mise en page** de la feuille (`feuille.pages`) va au **lot 4**.
- **Combat** et attaques C, D, M : au **lot 3**.
- **Essais du MJ** : en une fois, à la fin du lot 3, avant la conversion (liste ci-dessus, complétée à chaque lot). **Aucune version ni image Docker publiée avant ces essais.** Les écrans restent vérifiés à chaque lot dans un navigateur isolé, sur des univers inventés.
- **Fusion de la PR du lot 2** sans essai du MJ, si la CI est verte, les références inchangées, les écrans vérifiés et la relecture sans point bloquant.
- Un champ réservé au MJ ne peut pas servir de dé au joueur ; le total d'une ressource ou d'une attaque qui en dépend, ou d'une valeur visible qui en reçoit un bonus, se montre, sans formule ni montant (**confirmé par le MJ**). Un champ vraiment secret ne doit donc entrer dans aucune valeur visible : c'est à l'auteur du pack d'y veiller (ADR 0001).
- Un univers converti au lot 1 est **refusé** et se reconvertit depuis l'original (`VersionModele` 17, `versionDonnees` 9).

### Tests de référence

Chiffres figés avant la refonte : `reference_chiffres_test.go` dans `internal/fiches`, `internal/combat` et `internal/serveur`, sorties dans leurs `testdata/reference/` (données inventées). Le créateur de monstre a les siennes dans `internal/pack/testdata/reference/`. Le lot 2 ajoute la référence des repos, relevée sur l'ancien calcul du navigateur (`internal/serveur/reference_repos_test.go`).

- Un écart est une régression tant qu'il n'est pas voulu. `-maj` régénère les fichiers : `go test -tags "sqlite_fts5 nogui" ./internal/fiches/ -run <Test> -maj`. Ne jamais l'employer pour faire passer un test.
- Sur les univers du MJ : `COFDM_REFERENCE_MJ=<dossier de .cofdm> go test -tags "sqlite_fts5 nogui" ./internal/serveur/ -run TestReferenceMJ` (ajouter `-maj` la première fois). Les univers sont lus sur une copie ; les références se rangent dans `<dossier>/references`, jamais dans le dépôt. Depuis le lot 1, un univers d'ancien format est refusé : **le convertir d'abord**.

### Script de conversion

```
python3 -I outils/convertir_pack.py <univers.cofdm> --regles <regles.json> --profils <profils.json> --sortie <dossier>
```

Écrit `pack.json` et une **copie** convertie de l'univers, sans toucher aux entrées ni écraser une sortie. Règles : le fichier fait foi champ par champ, l'univers ne donne que ce qui y manque. Profils, peuples et voies : l'univers l'emporte. Lire le rapport final (provenance, comptes, pertes). `--cle` et `--titre` au besoin.

- **Synchroniser avant de convertir** : la copie convertie repart sans liaison ; les changements non envoyés, conflits et changements reçus en attente sont perdus.
- **Liaison à refaire** : retirer la liaison sur le bureau (Mes univers) avant d'y ouvrir le fichier converti ; le serveur se convertit de son côté.
- Le format bouge jusqu'au lot 3 : le script suit chaque lot, et la conversion pour de bon ne se fait **qu'une fois, après le lot 3**, depuis les originaux.

### Restes connus

- **Défauts de la 1.7.1, corrigés au lot 1** : régler un vieux conflit par « valeur du serveur » laissait une valeur périmée sur la copie ; une fiche supprimée sur le serveur et modifiée pendant l'échange pouvait se perdre ; un champ dont la valeur du serveur avait été refusée, puis retouché, l'écrasait sans conflit. Une 1.7.2 est à décider par le MJ.
- Supprimer sur la copie une fiche dont une valeur attend dans `sync_recus` : la suppression part encore sans conflit (lu, non reproduit).
- À reprendre au lot 2 : le calcul des repos est dans le navigateur (`views/feuille.js`, `reposer`), sans test de référence ; une voie libre sans texte de capacité au rang 1 est refusée (« voies.0.rang : entre 0 et 0 »). **Réglés au lot 2** (23 décembre 2026) : le repos est calculé par le serveur, avec sa référence ; une voie libre au rang 1 est acceptée.
- À reprendre au lot 3 : une capacité à attaque magique prépare une attaque de contact ; à 390 px, le bouton des dés couvre « Journal ».
- Pas essayé à l'écran : bureau relié à un vrai serveur (synchronisation, conflits).

### Tranché par le MJ (22 décembre 2026)

- **Formules** : calculées en Go (`internal/formules`), `expr` ne sert qu'à l'analyse. Limites : 300 caractères, 100 nœuds, 20 parenthèses imbriquées, résultat dans ±1 000 000, avec une erreur claire à chaque fois.
- **Règles de l'univers du MJ** : la conversion part de son fichier de règles ; l'univers ne fournit que ce qui y manque.
- **Point de chance sur une attaque en échec naturel** : refusé et gardé, comme pour un test de caractéristique. C'est la **seule exception** au critère « mêmes chiffres qu'avant » du lot 3 (`TestPointDeChanceApresLeJet` ; référence `attaques.json` régénérée pour ce seul cas et ses suites).
- **Aperçu des dégâts recouvert par une bulle vide** (combat avec de vrais dés, depuis la 1.7.1) : corrigé sur `main` dans un commit à part (pas dans la 1.7.2, de sécurité seulement).

## Façon de travailler (consignes du MJ)

- **Une branche par lot**, PR vers `main`. **Ne pas fusionner avant que le MJ l'ait essayée** (chantier « ouvrir à d'autres jeux » : essais en une fois à la fin du lot 3, voir « Décisions du MJ (lot 2) » ; pour fusionner le lot 3, demander au MJ). Plusieurs lots d'un même chantier : PR empilées, chacune sur la précédente.
- **Faire essayer** : `gh workflow run release.yml --ref <branche> -f canal=test` (`-f base=1.8.0` pour viser une version : `1.8.0-test.N`) ; la préversion `X.Y.(Z+1)-test.N` arrive dans l'application de qui suit le canal Test.
- **PR empilées** : une branche fusionnée est supprimée d'office sur GitHub (réglage du dépôt, depuis le 2 novembre 2026) ; avant de fusionner celle du dessous, reporter celle du dessus sur `main` par l'API REST (`gh api -X PATCH repos/Tchyze/COF_DM/pulls/<n> -f base=main` ; `gh pr edit --base` échoue). Sinon GitHub ferme la PR du dessus.
- **Version stable** : seulement à la demande du MJ, par un tag `vX.Y.Z` (trois nombres : `internal/majour` et le workflow *Release* ne lisent rien d'autre ; « 1.2.2.1 » a été écarté pour cette raison). En tête des notes de version, un résumé « Nouveautés » en français, ajouté à la main.
- **SUIVI.md** : commit direct sur `main`, sans PR. Le tenir à jour à la fin de chaque lot.
- **Écrans** : vérifiés dans Chrome (CDP), à 1300 et 390 px, sans erreur de console.
- **Questions de fond avant de coder** un gros chantier ; tout en **français** (code, commits, docs).
- **Aucune donnée des livres** dans le dépôt (code, interface, doc, tests) : voir `CLAUDE.md`.

## Dépôt et publication

- `Tchyze/COF_DM` est **public** depuis le 18 octobre 2026, reparti d'un commit unique. L'ancien dépôt, avec tout l'historique et ses PR 1 à 54, est gardé à part, privé (voir `LOCAL.md`). Les numéros de PR de ce fichier renvoient au dépôt public, sauf dans la section « Avant le dépôt public ».
- **Protection de la publication** (F-12) : signer une version (préversion comprise) ou envoyer une image sur Docker Hub attend l'approbation du MJ sur GitHub (environnement `publication`) : il reçoit une notification et valide d'un clic. En place depuis la PR 50 (15 novembre 2026), essayée sur la préversion 1.3.3-test.50. `main` ne peut être ni supprimée ni réécrite, et un tag `v*` ni supprimé ni déplacé. Les secrets Docker Hub ne sont rangés que dans l'environnement : une branche ne les voit pas. Pour plus tard : clé distincte pour le canal Test, version dans le fichier signé, signature de l'image.
- **Clé de publication** : hors dépôt (voir `LOCAL.md`), aussi en secret `COF_DM_SIGNATURE` de l'environnement `publication`. À sauvegarder ailleurs : sans elle, plus de mise à jour automatique (il faudrait changer la clé publique de `internal/majour`, et chacun réinstallerait à la main).
- **Versions publiées** : 1.2.0 (première publique) ; 1.2.2 (19 octobre 2026 : PR 3 à 6) ; 1.2.3 (21 octobre 2026 : PR 7 à 16, modèle 4) ; 1.2.4 (22 octobre 2026 : PR 17, 19 à 22, modèle 5) ; 1.2.5 (31 octobre 2026 : PR 23 à 26, 28 à 31, modèle 8) ; 1.3.0 (1er novembre 2026 : PR 32 à 40) ; 1.3.1 (2 novembre 2026 : PR 41 à 43) ; 1.3.2 (2 novembre 2026 : PR 47) ; 1.4.0 (15 novembre 2026 : PR 48 à 55, modèle 9) ; 1.5.0 (16 novembre 2026 : PR 57 à 61, modèle 11) ; 1.5.1 (17 novembre 2026 : PR 62) ; 1.6.0 (22 novembre 2026 : PR 63 à 65) ; 1.6.1 (22 novembre 2026 : PR 66, Mac) ; 1.6.3 (7 décembre 2026 : PR 68, 70 et 71, modèle 12, sans Mac, image Docker bloquée) ; 1.6.4 (10 décembre 2026 : PR 73 et 74, sans Mac, première image Docker au modèle 12) ; 1.7.0 et 1.7.1 (12 décembre 2026) ; 1.7.2 (23 décembre 2026 : sécurité, Go 1.26.12 et x/net 0.64.0).
- **Version affichée** : en petit à côté de « Thème » (une version d'essai en pastille ; « dev <commit> » pour une compilation de développement), lue dans `GET /api/sante` ; sur le bureau, elle mène à Paramètres → Mises à jour.

## Pour reprendre sur un autre poste

1. **Cloner le dépôt** `COF_DM`.
2. **Outils** : Go 1.26.10 au moins (fixé par `go.mod`) et un compilateur C pour SQLite (CGO). Commandes dans `CLAUDE.md`.
3. **Copier à la main les fichiers hors dépôt** et `LOCAL.md`, qui les liste : ils ne sont dans aucun dépôt, volontairement.
4. Vérifier que tout passe : `gofmt -l .`, `go vet -tags "sqlite_fts5 nogui" ./...`, `go test -tags "sqlite_fts5 nogui" ./...`.

### Fichiers hors dépôt

Le fichier de règles, le bestiaire et les profils et voies du MJ, et la clé de publication : listés dans `LOCAL.md`. Sans fichier de règles, le créateur de monstre, les repos et les listes de choix (peuples, profils, tailles, catégories) ne sont pas proposés ; tout le reste marche en saisie libre.

**Depuis le 22 décembre 2026** (branche `feat/pack-systeme`) : le fichier de règles et les profils et voies ne s'importent plus ; un pack système les remplace, et sans pack vaut ce que la phrase précédente dit du fichier de règles. Les anciens fichiers servent encore à `outils/convertir_pack.py` : les garder. (Depuis le lot 2, 23 décembre 2026, « tout le reste marche en saisie libre » ne vaut plus pour les chiffres des feuilles : sans pack, ils sont gardés, mais ni saisis ni calculés.)

## Décisions prises (à respecter)

### Aucune donnée des livres dans le dépôt

Exigence ferme, pour que le logiciel se distribue sans problème. Ni liste, ni table chiffrée, ni nom de capacité ou de voie, ni texte, ni numéro de page — dans le code, l'interface, la documentation **et les tests** (qui utilisent des règles et des fiches inventées). Ces données viennent du **fichier de règles** et de la bibliothèque (profils, peuples, voies) importés ou saisis par le MJ et rangés dans l'univers. Le logiciel reste pensé pour COF : la structure des fiches et les formules restent du code. Le nom « COF DM » est gardé. Règle détaillée dans `CLAUDE.md`.

**Mise à jour du 22 décembre 2026** : « fichier de règles » et « bibliothèque » désignent désormais le **pack système**, à qui la règle s'applique aussi ; « le logiciel reste pensé pour COF : la structure des fiches et les formules restent du code » est **caduc** (chantier « ouvrir à d'autres jeux » : structure et formules passent dans le pack). Le nom « COF DM » reste gardé.

### Cartes : hors du projet (22 octobre 2026)

Les cartes (plans, marqueurs, carte montrée aux joueurs) sont retirées du projet : le MJ utilise un logiciel à part. Les images d'une fiche (portraits, illustrations) restent.

### Mode serveur et comptes

- Derrière un reverse proxy nginx qui porte le HTTPS ; seulement dans l'édition serveur (image Docker). Rien n'est accordé aux requêtes venues de la machine.
- Comptes (nom d'utilisateur, mot de passe), jetons d'API par compte. **Plusieurs univers ouverts à la fois** ; chacun choisit le sien, onglet par onglet.
- **Rôles** : administrateur pour tout le serveur ; MJ, auditeur et joueur **univers par univers** (refonte du 31 octobre 2026 : voir « Rôles du serveur »).
  - Auditeur : lit tout, secrets compris, ne modifie rien.
  - Joueur (21 octobre 2026) : n'a que sa page de joueur (plus de vue filtrée de l'application, ni par l'API) ; un compte à plusieurs rôles passe d'un univers à l'autre depuis sa page ou l'application. Lecture seule, sauf si le MJ de l'univers ouvre l'**édition par les joueurs** (Paramètres, ou options de l'écran du MJ ; réglage synchronisé) : toute la feuille de son PJ sauf les notes du MJ, et l'apparence, l'historique et les objectifs. Ajouter une voie de la bibliothèque reste au MJ.
- L'application de bureau reste sans compte.

### Bureau et serveur (18 octobre 2026)

- **Le bureau n'est qu'un éditeur** : le mode serveur n'existe que dans l'image Docker (étiquette de compilation `serveur`) ; le bureau refuse `-serveur`.
- **Deux modes de travail** du bureau : **local** (client seul) ou **serveur** (relié, connecté ou hors connexion). Une zone en bas à gauche le dit ; un clic ouvre le panneau (se connecter, changer de serveur, client seul, copier, envoyer, synchroniser).
- **Réseau local seulement en mode local** : tablette du MJ et page des joueurs à la maison. Relié, le bureau ne répond plus au réseau.
- **Authentification** : nom et mot de passe, échangés aussitôt contre un jeton propre au poste, retiré quand le poste quitte le serveur. Jamais de mot de passe gardé.
- **Quitter un serveur** : les copies restent, **en pause** ; « Détacher » en fait des univers locaux.

### Bureau et serveur de versions différentes (20 octobre 2026)

- Ce qui décide d'un échange : **protocole** et **modèle**, pas la version de l'application.
- **Serveur plus récent** : échange bloqué, la copie reste utilisable ; tout reprend après la mise à jour du bureau.
- **Bureau plus récent** : **réception seule** ; ses changements attendent la mise à jour du serveur.
- Le bureau propose de se mettre à jour ; l'administrateur voit la version de chaque poste relié (Paramètres → Version du serveur). Le serveur Docker annonce les versions publiées sans rien installer.
- Un univers ouvert par un modèle plus récent ne s'ouvre plus dans une version plus ancienne (même refus pour un export).
- Ce que l'autre côté refuse ou ne sait pas appliquer est gardé et repasse plus tard.

### Fenêtre « Mes univers » (2 novembre 2026)

- **Bouton** : « Mes univers » sur le bureau (pas seulement « Univers », à côté de « Univers du serveur »). Sur un serveur, rien ne change : l'administrateur garde sa page, le MJ son bouton « Fichier ».
- **Liste** : l'univers ouvert, le dossier des univers, les récents, les copies reliées, les archivés. Une clé (empreinte du chemin) désigne un fichier : l'identifiant ne suffit pas, une copie porte celui de l'original. Aucune route ne reçoit de chemin.
- **Fichier rangé ailleurs** : il s'ouvre, se renomme sur place, s'oublie et se supprime ; il ne s'archive pas (il faudrait le déplacer, parfois d'un disque à l'autre).
- **Archivé** : un fichier du dossier `archives`, sans registre ; il ne s'ouvre plus jusqu'au désarchivage.
- **Suppression** : nom retapé ; sauvegarde relue avant, sinon rien ne part. Un fichier abîmé se supprime, sa sauvegarde n'étant qu'une copie non vérifiée. L'univers ouvert demande quoi ouvrir ensuite.
- **Dernier univers** : il peut être supprimé ou archivé. L'application reste alors sans univers, y compris au lancement suivant, et propose d'en créer un ; seule une première installation en crée un d'office.
- **Copie reliée** : seule la copie locale est touchée, jamais le serveur. Changements non envoyés, conflits et combat lancé ici se confirment, et un bilan qui a grandi depuis est refusé.
- **Clavier et jeton** : la fenêtre se mène au clavier ; ces routes refusent tout jeton, même local : Claude et le MCP n'effacent rien.

### Synchronisation

- Fusion **champ par champ** ; si le même champ a changé des deux côtés, la valeur du serveur reste partout et la locale attend dans « Conflits ».
- Archivage et suppression se propagent, sauf si la fiche a été modifiée de l'autre côté (gardée et signalée).
- En continu (toutes les 30 secondes), pour l'administrateur et le MJ. Tout voyage (fiches, relations, images, feuilles, bestiaire, règles, bibliothèque, calendrier, fonctionnalités, édition par les joueurs, journal, combats terminés), **sauf un combat en cours**.
- Chaque copie tire ses identifiants dans sa propre plage (`internal/store/identifiants.go`) ; la plage 8191 reçoit les profils, peuples et voies repris de l'ancien réglage `reference`.

### Fonctionnalités optionnelles (19 octobre 2026)

- Le cœur reste toujours là : PNJ, lieux, factions, objets, lore, événements, campagnes, quêtes, séances, PJ, bestiaire.
- **Coupés par défaut** : dés virtuels, aides de jeu, feuilles de personnage, page des joueurs. **Activés par défaut** : combat, rencontres, secrets, écran du MJ, préparation et après-séance, fiches de règles, graphe, chronologie, organigrammes, export Obsidian.
- Réglage **rangé dans l'univers** (synchronisé) ; une fonctionnalité coupée est **cachée et fermée** (API et MCP compris), **sans rien effacer** ; un univers d'avant garde ce dont il se sert.

### Voies, capacités, profils et peuples (20 octobre 2026)

- Le code ne garde qu'un **modèle vide** ; le MJ saisit (page « Voies et profils », menu Règles) ou importe tout le contenu, rangé **un par un** dans l'univers. Étiquette **officielle / maison** pour trier, rien de verrouillé.
- **Bonus permanents** d'une capacité (PV max, PM max, DEF, initiative, attaque, RD, caractéristique ; fixe, × rang, + niveau, + modificateur) ajoutés à la feuille quand le PJ a le rang, affichés **« A + b »** (b en vert, détail au survol). Les « divers » saisis ne sont jamais modifiés d'office ; un avertissement les signale.
- **En combat**, seuls les PJ ont des capacités : elles préremplissent l'action, le MJ valide.
- **Utilisations** : « x fois par » combat, jour, repos ou à la main ; « Nouveau jour » sur la feuille et l'écran du MJ ; un repos des règles peut valoir un nouveau jour.
- **Joueurs** : l'arbre de leurs voies en lecture (« Mes voies ») ; feuille déverrouillée, ils montent de rang ou écrivent une voie libre ; ajouter une voie de la bibliothèque reste au MJ.
- **Voie retirée** de la bibliothèque : les feuilles en gardent une copie (voie libre). Peuples : modificateurs affichés, jamais ajoutés d'office.
- **Claude** : lire, créer et modifier voies, profils et peuples ; aucun outil pour les retirer.

### Montée de niveau (22 octobre 2026)

- **Le MJ la lance** (depuis la feuille du PJ et l'onglet Joueurs de l'écran du MJ), **le joueur fait ses choix** (précisé le 22 octobre 2026) : le MJ accorde le niveau, et un **assistant s'ouvre seul** sur la page du joueur (et à chaque visite tant qu'il n'est pas pris ; « Plus tard » le referme pour la visite), même feuille verrouillée, une seule fois. Le MJ peut aussi faire la montée lui-même (joueur absent), avec le même assistant, ou retirer l'accord.
- **Assistant, fenêtre par fenêtre** : dés de vie → rangs de voie → PM du profil (s'il en gagne) → étapes en plus prévues par les règles à ce niveau → récapitulatif à valider. Le niveau reste lu sur la fiche ; le saisir à la main sur la fiche reste permis, sans historique.
- **Un niveau à la fois.** La seule baisse : « Annuler la dernière montée », qui défait exactement ce qu'elle avait fait (niveau, PV, rangs).
- **PV gagnés** : une formule du fichier de règles (dé de vie, mod. CON, valeur fixe…) ; **le dé de vie est lancé en vrai et saisi** (MJ comme joueur), borné par le dé de la feuille, le reste s'ajoute seul. **Rien n'est annoncé à la table** : le détail n'est que dans l'historique. Sans règles : PV saisis.
- **Règles officielles** : lues dans le livre de base et rangées dans le fichier de règles du MJ, hors dépôt (détail dans `LOCAL.md`).
- **Rangs** : des points par niveau, le coût de chaque rang et le niveau minimal d'un rang, décrits par le fichier de règles, répartis dans les voies **déjà sur la feuille** (ajouter une voie de la bibliothèque se fait avant, en édition). Sans règles : rangs libres, sans contrôle. Les capacités débloquées sont rappelées.
- **Historique** rangé dans la feuille (synchronisé) : une ligne par niveau (date, PV gagnés et le jet, rangs pris).

### Inventaire (28 octobre 2026)

- **Une ligne par objet** sur la feuille : nom, quantité, porté ou non, emplacement, notes ; les objets courants restent des lignes libres. Le texte « Équipement », l'armure et le bouclier des anciennes feuilles sont **repris à l'ouverture** (une ligne par ligne de texte ; armure et bouclier portés, avec leur bonus de DEF).
- **Emplacements** : une liste générique dans le code (tête, cou, épaules, corps, mains, taille, pieds, deux anneaux, main principale, main secondaire, deux mains qui prend les deux), que le fichier de règles peut remplacer (`personnage.emplacements`). **Un seul objet porté par emplacement** (ou son nombre de places) : porter un second casque est refusé.
- **Chiffres sur l'objet**, saisis par le MJ : des bonus (mêmes valeurs que les capacités : DEF, Init, RD, attaques, caractéristiques, PV, PM) et une arme (type, DM, bonus, portée). Ils ne comptent **que portés** ; une arme portée ajoute sa ligne d'attaque.
- **Affichage** : une valeur changée par un objet a sa part **en bleu** (les capacités restent en vert), et **la formule au survol** : « DEF 12 = base 8 + 4 Casque du guerrier ».
- **Joueurs** (édition ouverte) : ils cochent « porté », comptent leurs objets (−/+), ajoutent ou retirent des objets courants ; les chiffres d'un objet et son emplacement restent au MJ.
- **Objets du monde** (lot 2) : une ligne peut désigner une fiche « Objet », dont elle prend le nom et les chiffres (champ « Chiffres » de la fiche : emplacement, bonus, arme). Le **Détenteur suit dans les deux sens** : donné à un PJ, l'objet entre dans son inventaire (et quitte celui d'un autre PJ) ; donné ailleurs ou ôté de l'inventaire, il n'y est plus / n'a plus de détenteur. Fiche effacée : la ligne reste, en objet courant. Lier ou retirer un objet du monde reste au MJ. Rien ne suit quand les feuilles de personnage sont coupées.

### Installation Windows (31 octobre 2026, lot C)

- **Exe qui s'installe seul** au premier lancement (pas d'installeur à part), sans droits d'administrateur, dans `%LOCALAPPDATA%\Programs\COF DM` ; raccourcis « COF DM » sur le Bureau **et** dans le menu Démarrer ; entrée dans **« Applications installées »** avec désinstallation (données gardées, sauf demande).
- **Reprise** d'une installation existante : l'exe posé sur le Bureau (ou dans les Téléchargements) est **retiré** après l'installation ; une copie plus ancienne que l'installé n'écrase jamais l'installé.
- **Le mode portable est supprimé** : un dossier « COF DM - données » à côté du programme est repris au lancement dans le dossier de données de l'utilisateur, sans rien perdre.
- Données toujours dans `%APPDATA%\COF DM` ; l'AppImage Linux se lance d'où elle est.

### Rôles du serveur (31 octobre 2026, lot D)

- **Administrateur** : compte du serveur seulement, **jamais MJ** (un ou plusieurs comptes bien distincts). Crée, renomme, archive et supprime les univers (pas leur contenu), crée les comptes, change leurs mots de passe, les lie aux univers (MJ, auditeur), décide à quels univers un compte **peut** être joint comme joueur, règle le serveur. D'un univers il ne voit que nom, dates, taille, état et comptes liés : **aucune fiche** (test de non-fuite). Connexion par mot de passe seulement, sans jeton d'API.
- **MJ** : le contenu des univers auxquels il est lié. Y joint (ou non) les comptes que l'administrateur a admis comme joueurs de cet univers, et lie chacun à son PJ : plusieurs groupes bien distincts sur une même instance. Importe et exporte les **données** (un import remplace le contenu, après une sauvegarde automatique ; nom, comptes et rôles restent ceux de l'administrateur). Sauvegardes et restauration de ses univers. Plusieurs MJ possibles dans un univers.
- **Joueur** : inchangé (sa page, son affichage). **Auditeur** : garde son nom ; lecture seule, sur les univers choisis par l'administrateur.
- **Archiver** : l'univers sort de toutes les listes et n'est plus accessible, fichier et rôles gardés ; seul l'administrateur le désarchive. **Supprimer** : sauvegarde automatique, puis nom de l'univers retapé pour confirmer.
- **Passage** : les comptes administrateurs actuels restent administrateurs (sans plus aucun accès au contenu) ; le MJ recrée lui-même ses comptes MJ.

### Client, tablettes et combat en direct (1er novembre 2026, lot E)

- Le **mode local reste** : un MJ sans serveur peut ouvrir son PC aux tablettes. Idée d'un client seulement relié à un serveur écartée ; les univers locaux ne changent pas.
- **E1, ouverture du réseau sans relance** (Paramètres → Tablette et réseau) : cocher ouvre aussitôt, décocher referme et coupe les tablettes ; mot de passe MJ exigé et QR code gardés ; relié à un serveur, le réseau reste fermé.
- **E2, combat et dés en direct** : client connecté, le combat tourne sur le serveur et le client y transmet chaque action (écran gardé dans le client, joueurs à jour aussitôt). Au lancement, le client envoie d'abord ses changements ; à la fin, synchro immédiate (PV, chance, récapitulatif).
  - Connexion perdue en plein combat : « connexion perdue », actions bloquées, reprise seule au retour du serveur ; pas de continuation en local.
  - Combat lancé hors connexion : reste local, invisible des joueurs, envoyé une fois terminé (comme aujourd'hui).
  - Jets de dés : même chemin ; les jets cachés restent invisibles des joueurs.
- E1 et E2 partent de `main` une fois les lots A à D fusionnés, après l'essai du MJ.

### Butin et pot commun (31 octobre 2026, projet 14, avant le code)

- **Butin de la rencontre en lignes chiffrées** : pièces (po / pa / pc) et objets (fiche « Objet » ou objet courant, quantité). Le texte libre « Butin » reste pour la description.
- **Pot commun par campagne** : il reçoit le butin d'un combat (versé par le MJ au bilan) et ce que le MJ y ajoute (récompense de quête, trésor trouvé hors combat). Les joueurs n'y déposent rien.
- **Partage par les joueurs, validé par le MJ** : depuis leur page, les joueurs proposent un partage (pièces, objets) ; le MJ valide ou refuse ; validé, les pièces vont dans la bourse et les objets dans l'inventaire. C'est compatible avec « les joueurs n'agissent jamais sur un combat » : ils ne touchent qu'au pot, après le combat.
- **Partage annulable par le MJ** : pièces et objets reviennent au pot, tant que le PJ les a encore.
- **Trace** : le champ « Butin & récompenses » de la séance se remplit, le journal note ce que chaque PJ reçoit, et la rencontre passe à « jouée », avec son butin marqué versé (il ne se verse pas deux fois).

### Afficheur de table (15 novembre 2026, projet 15, avant le code)

- **Une seconde fenêtre de COF DM**, que le MJ place sur une télé branchée en HDMI à l'ordinateur et met en plein écran. **Rien ne passe par le réseau** : ni lien, ni compte, ni appareil à part.
- **En combat** : ordre d'initiative, round, qui joue et qui joue ensuite, portraits quand la fiche en a une ; gros caractères, thème sombre, lisible de loin.
  - **PJ** : PV et PM en chiffres (« 12 / 20 »), et leurs états.
  - **Adversaires** : seulement vivant ou hors de combat, et leurs états (renversé, gelé…). **Aucun indice sur leur santé.**
  - **Un adversaire tombé** reste grisé, sauf les « petits » (invocations, sbires) : une case « disparaît en tombant » sur la fiche du monstre du bestiaire, reprise d'office au combat et modifiable pendant le combat.
  - **Nom d'affichage** d'un combattant, et **combattant caché** tant que le MJ ne l'a pas révélé (embuscade, PJ surpris). Les deux valent aussi pour la page des joueurs (téléphones).
  - Ajouter des combattants en plein combat existe déjà (un nécromancien qui invoque des squelettes).
- **Dés** : les jets publics de la table, seulement si la fonctionnalité des dés virtuels est activée.
- **Hors combat** : un écran d'attente (campagne, date en jeu, lieu du groupe), et « Montrer à la table » (image d'une fiche, portrait, aide de jeu), sur la télé et aussi sur les téléphones des joueurs.
- **Lots** : 1. l'afficheur de combat (fenêtre, ordre, PJ, adversaires grisés, portraits, dés) ; 2. nom d'affichage, combattants cachés et « disparaît en tombant », télé et téléphones ; 3. écran d'attente et « Montrer à la table ».

### Agenda des séances (16 novembre 2026, projet 45, avant le code)

Les dates **réelles** où la table se retrouve. Le mot « calendrier » reste au monde du jeu : partout ailleurs (code, écran, API), c'est l'**agenda**.

- **Ce qu'on planifie** : des fiches « séance » (pas d'objet à part), avec une **nature** au menu déroulant (séance, séance zéro, création de personnages, autre), une date, une heure de début, une **durée** au menu (de 30 min en 30 min, jusqu'à 12 h), un lieu réel et un lien de visio (facultatifs), un texte pour les joueurs. Pas de « pause » : sans séance, il n'y a rien à dire. Pas de répétition automatique : un bouton **Dupliquer** (dans 1 ou 2 semaines, ou à une date choisie, numéro suivant).
- **Annuler** : la séance reste visible, **barrée** (« ANNULÉE — » dans les agendas des joueurs). Modifier et déplacer : par l'agenda ou la fiche.
- **Qui voit quoi** : le MJ gère (chaque MJ d'un univers peut modifier) ; l'auditeur voit l'agenda mais **ne s'y abonne pas** ; un joueur ne voit **que les séances de ses campagnes**, sans pouvoir les modifier. Le fichier importé dans Google, Apple, Proton… ne porte que le nécessaire : nom, date, heures, participants, lieu, visio, texte pour les joueurs ; jamais une note du MJ.
- **Abonnement** : une adresse par compte (tous ses univers et campagnes), serveur seulement ; le MJ ne la coupe pas, l'administrateur oui. Le retard de Google à relire un abonnement et la présence de l'adresse dans le journal du proxy sont acceptés. **À la maison**, sans serveur : un fichier `.ics` à télécharger (à réimporter à chaque changement).
- **Conflits** : qui est attendu = les **PJ actifs** de la campagne (un PJ mort remplacé ne change rien) et le MJ. La personne se reconnaît à son compte sur un serveur, sinon au champ « Joueur » du PJ. Deux séances qui se chevauchent : **alerte** ; à **moins d'une heure** l'une de l'autre : **message**. Jamais de blocage. L'alerte s'affiche pendant la planification (fenêtre de l'agenda, formulaire de la fiche), puis **en orange** dans l'agenda du MJ et sur la fiche. **Entre deux univers** d'un serveur, le MJ voit seulement qu'il y a un conflit, rien de sa nature.
- **Fuseau horaire** : un réglage de l'univers (synchronisé), Europe/Paris par défaut ; le fichier `.ics` donne les heures en UTC, justes chez chacun, heure d'été comprise.
- **Fonctionnalité** « Agenda des séances », activée par défaut. Pas d'outil pour Claude : c'est un humain qui gère l'agenda.
- **Rappels** : aucun par défaut, chacun règle les siens dans son agenda ; pas de rappel envoyé par COF DM pour l'instant.
- **Trace** : une séance jouée garde les PJ qui étaient prévus (PJ actifs au moment où elle passe « jouée »), à côté des présents.
- **Plus tard, avec les notifications** (décision du MJ, 16 novembre 2026, projet 29) : relance des joueurs qui n'ont pas répondu, rappel de la prochaine séance sur le tableau de bord et l'écran du MJ, sondage de dates (« Sondage » ou « Vote »), planification depuis l'après-séance. Pas d'indisponibilités déclarées : elles se discutent autour de la table.
- **Page des joueurs** (lot 2) : onglet « Agenda », les séances pas encore finies de ses campagnes (celles du PJ de son compte sur un serveur ; à la maison, celles de tous les PJ actifs au même nom de joueur), annulées comprises (barrées), avec lieu, visio, participants et texte du MJ ; un bouton télécharge le `.ics`. Ni conflit, ni note du MJ.
- **Abonnement** (lot 3) : l'adresse `…/agenda/<jeton>.ics`, créée par chacun depuis l'onglet Agenda (joueur) ou l'agenda du MJ ; boutons Google Agenda, Apple, Outlook, « Copier l'adresse », aide pour Proton et Android. Le jeton est gardé chiffré : la page peut le remontrer pour un second appareil. « Changer d'adresse » coupe l'ancienne. Un MJ reçoit toutes les séances de ses univers, un joueur celles de la campagne de son PJ ; jamais rien de réservé au MJ. L'administrateur voit qui est abonné et coupe une adresse (« Couper l'agenda »), sans lire d'univers. Sur le serveur du MJ, l'adresse prend `COF_DM_ORIGINE`.
- **Conflits entre univers** (lot 4) : sur un serveur, une séance d'un autre univers qui gêne un même compte (joueur ou MJ) donne une alerte orange « Conflit avec un autre univers du serveur : Léa a déjà quelque chose à ce moment-là », aussi pendant la planification. Rien d'autre ne passe d'un univers à l'autre : ni nom, ni campagne, ni heure. Un MJ de deux univers y est compté (« le MJ »).
- **Réponses des joueurs** (lot 5) : sur la page des joueurs, « Je viens ? ✓ Présent · ? Peut-être · ✗ Absent » sous chaque séance à venir (recliquer retire la réponse) ; à la maison, Léa répond pour le PJ qu'elle joue dans la campagne de la séance. Le MJ voit ✓ / ? / ✗ à côté de chaque participant et le compte (« 2 présents · 1 sans réponse ») ; le fichier `.ics` les cite. Un joueur absent ne compte plus dans les conflits de cette séance. Rangées dans la séance (`reponses`, modèle 11), notées au journal, sans changer sa date de modification.
- **Lots prévus** : 1. l'agenda du MJ (champs de la séance, fuseau, écran Agenda en liste et par mois, conflits dans un univers, fichier `.ics`) ; 2. l'agenda sur la page des joueurs, avec son `.ics` ; 3. l'abonnement par adresse secrète (serveur) ; 4. les conflits entre univers, cloisonnés ; 5. les réponses des joueurs.

### Notifications (18 novembre 2026, projet 29, avant le code)

- **Deux canaux** : une **cloche** dans l'application (compteur, liste lue ou non lue), chez le MJ et les joueurs, qui passe par le direct et marche aussi à la maison ; la **notification du téléphone** en veille (Web Push, par l'application installée), sur un serveur en HTTPS seulement. Ni Discord ni e-mail.
- **Téléphones** : Android et iPhone. Sur iPhone, l'application doit d'abord être installée sur l'écran d'accueil (règle d'Apple) : l'écran le dit. Chaque appareil donne son accord (« Recevoir les notifications ») ; l'administrateur voit les appareils inscrits et en retire.
- **Texte neutre** sur le téléphone (« COF DM — Rappel de séance », « COF DM — Message du MJ ») : le détail ne se lit qu'en ouvrant l'application. Les notifications passent par les serveurs de Google, Apple ou Mozilla, chiffrées.
- **Heures calmes**, de 22 h à 8 h (fuseau de l'univers) : rien ne sonne ; la cloche se remplit tout de suite, le téléphone est prévenu à 8 h.
- **Agenda, côté joueurs** : rappel de la séance **la veille au soir** (seulement aux attendus qui n'ont pas répondu « absent ») ; séance déplacée ou annulée. **Relance** des joueurs sans réponse **seulement quand le MJ clique sur « Relancer »**, jamais d'elle-même.
- **Agenda, côté MJ** : les réponses des joueurs (présent, peut-être, absent).
- **Message du MJ** : à sens unique, à **tous les joueurs** de la campagne ; pas de réponse.
- **Plus tard** : « C'est à vous ! », nouvelle aide de jeu, sondage de dates, planification depuis l'après-séance.
- **Lots prévus** : N1. la cloche ; N2. le téléphone en veille (service worker, clés du serveur gardées dans les données, réglages par appareil, vue de l'administrateur) ; N3. l'agenda (rappel, déplacée ou annulée, relance, réponses vers le MJ) ; N4. le message du MJ. Une version d'essai par lot.

### Objets et capacités utilisables (11 décembre 2026, 1.7.0, avant le code)

Des objets (potion, livre d'incantation…) et des capacités (une bénédiction sur une arme…) qui s'utilisent : un effet immédiat (soin, PM…) et/ou un effet temporaire (bonus ou malus) qui change la feuille en direct, puis expire. Demande du MJ du 11 décembre 2026 ; ses réponses aux questions de fond :

- **Jet de dés** : celui qui propose (le joueur) saisit son jet réel ; la fenêtre du MJ le montre et **le MJ peut le corriger** avant de valider. Quand le MJ utilise lui-même, il saisit. Bouton « Lancer » seulement si les dés virtuels sont activés.
- **Cible** : **tout combattant**, PJ, PNJ ou monstre (poison, etc.). Sur un PJ, l'effet est porté par sa feuille ; sur un autre combattant, par le combat.
- **Rounds** : décomptés à la **fin du tour du porteur**, comme les états du combat.
- **PV max** : quand un effet sur les PV max expire, les PV actuels qui dépassent sont **ramenés au maximum**.
- **Effet récurrent** (dégâts ou soins à chaque tour du porteur, « 1d4 DM par round, 3 rounds ») : **dans ce chantier**.
- **« Jusqu'au Nouveau jour »** : s'arrête quand « ☀ Nouveau jour » est appliqué à la feuille du porteur (bouton, ou proposé par « Avancer le temps ») ; un PJ décoché garde l'effet.
- **Repos** : l'effet (ou la recharge) désigne **un repos des règles**, ou « n'importe quel repos » ; sans fichier de règles, seul « n'importe quel repos » existe.
- **Annuler une utilisation** défait **tout** : la consommation revient (exemplaire, charge, utilisation de capacité), l'effet temporaire s'arrête s'il dure encore, les PV ou PM rendus sont retirés (jamais sous 0).

Précisions du MJ en validant le découpage :

- À l'expiration d'un effet sur les PV max ou les PM max, les PV / PM actuels sont **plafonnés** au nouveau maximum, **jamais remontés** (8/20 avec +5 qui expire : 8/15). Test explicite (`TestEffetsActifsExpirationPlafonne`).
- Sous-lot C : le rappel montré au joueur ne vient que de champs non secrets (description publique de l'objet ou de la capacité), jamais des notes du MJ ni d'un champ réservé. Test à marqueurs.
- Pas de PR empilées (voir « Où on en est »).

Choix faits au sous-lot A (annoncés au MJ) :

- Un seul format d'effet (`modele.Effet`) pour un objet, une ligne d'inventaire et une capacité de la bibliothèque (seules celles-ci portent un effet ; une voie libre n'en a pas).
- La valeur d'un bonus (rang, niveau, caractéristique) est **figée** quand l'effet est posé.
- Les charges d'une ligne liée à une fiche Objet sont rangées sur la fiche ; celles d'une ligne libre, sur la ligne.
- Reprise de l'ancien champ texte `charges` : « 3 / 5 » → 3 sur 5 sans recharge ; un nombre seul → plein ; sinon le texte part en tête de « Effets (règles) ».
- « Même effet » (qui renouvelle sa durée) : même source (ou même origine pour un effet posé à la main) et même arme.
- En combat, utiliser ne consomme pas d'action d'office.
- Les effets actifs ne s'écrivent que par leurs routes : ceux reçus dans un `PUT` de la feuille sont ignorés (le MJ comme le joueur).
- **Repos des joueurs** (décision du MJ, 11 décembre 2026) : un repos ou un Nouveau jour fait par un joueur retire les effets **bénéfiques** concernés de son PJ (bonus tous positifs, récurrent qui rend), jamais un malus ; un effet **mixte compte comme malus**. Les malus restent au MJ (son repos, son Nouveau jour, « Arrêter »). Tests : `TestEffetsActifsBenefiques`, `TestEffetsActifsJoueurs`, `TestEffetsActifsCompteJoueur`.
- La valeur figée d'un bonus se calcule sur les caractéristiques **sans** les effets déjà actifs (sinon un effet qui augmente sa propre caractéristique gonflerait à chaque renouvellement) ; rang de 0 à 20, valeur figée de −99 à +99.
- Un effet « jusqu'à la fin du combat » ou en rounds, posé à la main dans ce sous-lot, ne s'arrête qu'à la main : la fin du combat et le décompte arrivent au sous-lot D.
- Un combattant déjà en combat garde la copie de sa feuille prise au début : l'effet posé pendant le combat n'y paraît qu'au sous-lot D.

Choix faits au sous-lot D (PR 83, après deux relectures) :

- Sur un PJ, le combat ne prend que l'**écart** que les effets de sa feuille produisent (une valeur changée par le MJ en combat reste) ; il suit la feuille quand le **MJ** la change (effet, utilisation, repos, Nouveau jour), jamais quand un joueur l'écrit (les joueurs n'agissent jamais sur un combat).
- Un effet posé sur un PJ depuis l'écran de combat est une **action du combat** (relayée au serveur pour un bureau relié) qui l'écrit sur sa feuille ; « Annuler » défait ce que chaque action a fait aux effets des feuilles (pose, arrêt, round, fin), en reconnaissant un effet à son numéro, sa pose et son origine.
- Les deux points d'A ci-dessus (effet de fin de combat ou en rounds arrêté à la main ; copie prise au début du combat) sont levés par D.

### Cimetière PJ (10 décembre 2026, lot de la 1.6.5, PR 75, fusionnée le 11 décembre 2026)

Un PJ **mort** ou **parti** reste accessible à son joueur, en lecture seule. Remplace le correctif « PJ mort » noté plus bas (un PJ mort choisi sur l'appareil restait « son PJ » dans l'agenda).

- **Lisible** : fiche, feuille, inventaire, aides reçues ; agenda, sondages et cloche se lisent.
- **Plus aucune action en son nom**, refusée par le serveur (403) : feuille (même avec l'édition ouverte), réponse aux séances, vote aux sondages, partage du pot, jets de dés, notifications marquées lues, montée de niveau, et accord d'un niveau par le MJ (le retirer reste permis). Les **champs « Joueur »** de la fiche (apparence, historique…) **restent modifiables**. Le rappel de la prochaine séance ne propose plus de répondre.
- **Fin du PJ** (modèle 13) : un seul jeu de champs pour mort et parti (date du monde, séance, circonstance avec liens `[[Nom]]`), libellés adaptés à l'écran, montrés seulement pour un PJ mort ou parti (attribut de schéma `si`). Le MJ se voit proposer de les remplir (fiche, bilan des combats : « Marquer mort… » pour un PJ à 0 PV), jamais imposer. Côté joueurs, liens réduits à leur texte, la séance nommée seulement si elle est de sa campagne.
- **Page des joueurs** : onglet **« Mémoire »** (fonctionnalité `feuilles`), sections « Cimetière » et « Partis » des PJ de ses campagnes. Le sien : fiche, feuille, aides reçues ; celui d'un **autre joueur : la fiche seulement** (champs du récit et fin). À la maison, un PJ mort ou parti choisi sur l'appareil s'affiche en lecture seule, avec « Choisir un autre personnage ».
- **Serveur** : le compte garde l'**historique** de ses PJ (`anciens` dans `comptes.json`), **seulement** pour un PJ mort ou parti que le MJ remplace (un PJ vivant retiré ou confié à un autre ne laisse rien, constaté à la relecture) ; un ancien PJ ne se relit que **mort ou parti et partagé** ; l'historique part quand le compte n'est plus joueur de l'univers. Sur un serveur, la Mémoire ne montre que des PJ **partagés** (choix fait à la relecture, **validé par le MJ** le 10 décembre 2026 : une fiche non partagée n'en dit rien), et répond à un compte sans PJ actuel. Pour ne pas l'oublier, quand le MJ passe un PJ à mort ou parti (dialogue de la fin, formulaire de la fiche), une case **« Partager sa fiche avec les joueurs »**, cochée par défaut, le propose sans l'imposer (sur un serveur, si la fiche ne l'est pas déjà).
- **Cloche** : marquer ses notifications lues reste permis pour un PJ mort ou parti, ce n'est pas une action de jeu (correction demandée par le MJ, 10 décembre 2026).
- **Gardé tel quel (décision du MJ, 10 décembre 2026)** : à la maison, la page libre n'a pas d'identité : « fiche seulement » vaut pour la Mémoire, mais la feuille du PJ d'un autre reste lisible par la route libre `GET /api/entites/{id}/feuille`, comme avant le lot.
- **Validé par le MJ** : le bouton « ⬆ Niveau » du MJ est masqué pour un PJ mort ou parti (l'accord de niveau y est proposé, et le serveur le refuse).
- **Retours de l'essai du MJ, suite** (PR 75, commits `aba8c4c`, `b9e4c21`, `1aac15d`) : marquer ses notifications lues reste permis pour un PJ mort ou parti ; la case « Partager sa fiche avec les joueurs » n'est proposée qu'au passage réel à mort ou parti ; « Plus tard » ne note rien ; bilan des combats : « Marquer mort… » et « Marquer mort sans détails », aucun bouton pour un PJ déjà mort ou parti. Les choix vivent dans `js/fin-choix.js`, testé par `TestFinChoixJS` (node ; échoue en CI si node manque, sauté sur un poste).
- **Défauts mineurs, à reprendre plus tard** (relecture du dernier commit, aucun bloquant ; branche laissée telle quelle à la demande du MJ) :
  - le test couvre `actionFin` et `executerFin`, pas leur branchement : rebrancher « Plus tard » directement sur la fermeture, ou remettre un `PATCH` direct dans « Marquer mort sans détails » (`panneaux.js`), ne ferait échouer aucun test (vérifié seulement dans Chrome) ;
  - le formulaire de la fiche reprend les décisions et le message de `fin-choix.js`, pas son exécution (`executerFin`) ; le commentaire d'en-tête de `fin-choix.js` le dit trop largement ;
  - `fin_choix_test.go` construit l'URL `file://` à la main : un dossier temporaire au chemin avec `#`, `?` ou `%` casserait l'import (passer par `url.URL`) ;
  - seul `fin-choix.js` est copié pour le test : il doit rester sans import (à noter dans son en-tête) ;
  - « Enregistrer » du dialogue de la fin n'est pas désactivé pendant l'écriture : un double clic envoie deux fois les mêmes écritures et deux messages (sans dégât) ;
  - `executerFin` n'a pas de message de repli si l'écriture de la fiche échoue sans texte (le partage en a un).
- **Essayé** : tests (`TestPJHorsJeuLectureSeule`, `TestFinsJoueursLibre`, `TestFinsCompteJoueur`, `TestAnciensPJ`, `TestSynchronisationFinPJ`, `TestConditionsAffichage`), relecture par l'agent `relecteur` (fuite d'un ancien PJ vivant réattribué, noms des livres dans un test, promotion en administrateur bloquée : corrigés), écrans à 1300 et 390 px sans erreur de console. **Pas vu à l'écran** : la ligne « PJ tombés à 0 PV » du bilan des combats. **Pas essayé chez le MJ.**
- `PROJETS.md`, projet 23 : fait le « Marquer mort » d'un PJ et sa fin ; restent seuil et règles de la mort, blessures graves et séquelles.

### Filtrer les listes par campagne (11 décembre 2026, lot de la 1.6.5, PR 77, fusionnée)

- **Demande du MJ** : dans la barre de filtres des listes, « Toutes les campagnes », chaque campagne, « Sans campagne » ; seulement pour les types qui ont un champ `campagne` ou `campagnes` (lu dans le schéma) ; choix retenu pour la session et pour tous les types ; `VersionModele` inchangé ; rien ne change pour les joueurs.
- **Fait ainsi** : paramètre existant `campagne=<id>` et nouveau `sans_campagne=1` de `GET /api/entites` (ignoré avec `campagne`) ; choix gardé dans la session de l'onglet (`sessionStorage`), une campagne disparue revenant à « toutes » ; le choix ne s'affiche que s'il existe au moins une campagne.
- **Décision du MJ** (11 décembre 2026) : les campagnes archivées ne sont proposées dans le choix que si « archives » est coché (marquées « (archivée) », elles filtrent comme les autres). Décocher « archives », ou passer à une liste où il n'est pas coché, alors qu'une campagne archivée est choisie : le choix revient à « Toutes » et il est oublié (pas de retour à la campagne archivée en revenant à la liste d'avant).
- **Retenue par univers** : le nom de la campagne est gardé avec son identifiant ; le choix n'est repris que si les deux se retrouvent dans l'univers ouvert (chaque univers numérote ses fiches).
- Une session précédente, interrompue faute de jetons, n'avait rien laissé de ce lot (ni branche, ni modification) : il a été fait en entier le 11 décembre 2026.

### Retours de saisie des feuilles de PJ (11 décembre 2026, lot de la 1.6.5, PR 78, fusionnée le 11 décembre 2026)

- **Constats** (saisie de cinq PJ par MCP, règles de feuille vides) : DEF de base à 0 sans avertissement ; bonus de DM d'une arme écrit en dur dans la formule (« 1d8+3 ») ; attaque magique à +niveau pour un non-lanceur ; armes non portées absentes des attaques (voulu, inchangé).
- **Choix du MJ** : l'avertissement « règles de feuille incomplètes » se montre **au MJ et aux joueurs** ; pas de reprise des formules déjà saisies (la feuille avertit, le MJ corrige) ; une feuille sans caractéristique de magie est **sans magie** (« – », pas d'attaque magique en combat) ; la caractéristique ajoutée aux DM se règle **par type d'attaque** dans le fichier de règles, pas arme par arme.
- **Fait ainsi** :
  - `regles.Feuille.Manques()` : défense de base, dé de vie, caractéristique de magie non définis ; `regles_manquent` dans la réponse d'une feuille, `personnage_manque` dans `GET /api/regles` (calculés, jamais rangés) ; encart sur la feuille (MJ : lien vers Paramètres → Bestiaire et règles ; joueurs : « le MJ ne les a pas encore définies ») et dans la Bibliothèque. Le calcul ne change pas, aucun chiffre dans le code.
  - DM : `personnage.degats` des règles (`{"C": "FOR"}`, facultatif) ; `bonus_dm` sur une attaque saisie et sur l'arme d'un objet (inventaire et fiche Objet) ; `mod` reste le bonus d'attaque (« Att. » à l'écran) ; `dm_total` et `dm_detail` calculés (« 1d8+4 », « 1d8 + FOR (+3) + 1 »), jamais rangés ; le combat lance `dm_total`. Une formule qui porte déjà un bonus fixe alors que les règles ajoutent une caractéristique est signalée « À vérifier » sur la feuille.
  - Magie : `carac_magie` vide = sans magie, toujours acceptée (même avec `caracs_magie`) ; « — sans magie — » dans le choix ; appliquer un profil sans caractéristique de magie la vide.
- **Après relecture** : onglet Dés des joueurs, DM entiers (`dm_total`) et pas d'attaque magique sans magie ; une caractéristique de magie hors de la liste des règles reste choisie (« CHA (hors des règles) », le serveur répond `422`) au lieu de devenir « sans magie » sans rien dire ; bonus de DM dans l'export Obsidian ; tests : objet du monde → DM, joueur qui ne change pas le bonus de DM d'une arme du MJ, compte joueur d'un serveur, vraie attaque en combat.
- **Décisions du MJ sur les remarques du relecteur** (11 décembre 2026) :
  - **sans aucun fichier de règles importé, pas d'encart** (saisie libre assumée) : il ne paraît que si des règles sont importées et que leur partie feuille est incomplète (`Regles.ManquesFeuille`, testé dans les deux cas) ;
  - à reprendre plus tard : `degats` ne sait pas dire « la caractéristique de magie de la feuille » pour le type M (seulement l'une des six) ;
  - laissé noté : la détection « À vérifier » d'une formule à bonus fixe (`dmFixes`, frontend) ne voit pas un bonus en tête (« 3+1d8 »). Laissé pour une raison fausse (« pas d'outillage JavaScript ») : le dépôt teste déjà du JavaScript avec node (`TestFinChoixJS`) ; à reprendre dans un petit lot, en sortant `dmFixes` dans un module sans import comme `fin-choix.js` ;
  - gardé tel quel : un joueur qui peut modifier sa feuille peut mettre un bonus de DM sur une attaque saisie (comme déjà `mod`) ;
  - rien à faire : les postes d'essai se mettent à jour ensemble (un poste au modèle 13 sans ce lot perdrait `bonus_dm` en réécrivant une feuille).
- **Autres réserves** : un monstre importé avec `bonus_dm` le garde sans effet ; `defense_base` à 0 vaut « non définie ».
- **Synchro** : `bonus_dm` et `degats` voyagent dans la feuille, les chiffres d'un objet et les règles ; `VersionModele` reste 13 (déjà monté pour la 1.6.5, non publiée). Pas de hausse de `versionDonnees` : aucune donnée n'est réécrite ; une feuille existante sans caractéristique de magie affiche désormais « – » au lieu de +niveau (voulu).

### Avancer le temps (10 décembre 2026, projet 25, lot de la 1.6.5, PR 76, fusionnée le 11 décembre 2026)

- **Périmètre** : sans les horloges de faction (projet 24, qui s'y branchera). Aucun champ nouveau : la date est `date_actuelle` de la campagne ; `VersionModele` inchangé par ce lot.
- **Choix du MJ** : un combat de la campagne en cours demande **confirmation** (pas de refus) ; événements montrés : **ceux de la campagne et de l'histoire du monde** (sans campagne), dont la date ou la fin tombe dans l'intervalle franchi ; « ☀ Nouveau jour » proposé aux PJ **actifs et absents** qui ont une feuille, une fois, sans être imposé ; outil MCP **`avancer_temps`** (sans nouveau jour).
- **Fait ainsi** : « +1 jour », « +1 semaine » (la semaine du calendrier du monde, 10 jours par défaut) et « +n jours » (1 à 999), sur la fiche de la campagne et sur l'écran du MJ (⏩ près de la date, dans une fenêtre). Route `POST /api/campagnes/{id}/temps`, journal « temps ». Pas d'annulation générale dans l'application : annulation propre (`…/temps/annuler`), qui ne remet l'ancienne date que si la campagne y est encore ; le nouveau jour ne s'annule pas. Sans date actuelle : message et lien vers la modification. Le dernier pas reste affiché le temps de la session, tant que la date n'a pas bougé.
- **Après relecture et essai du MJ** :
  - écritures simultanées refusées (`409`, la date de la campagne doit être restée telle qu'elle a été lue) ;
  - sur une copie reliée et connectée, les combats qui tournent sur le serveur comptent ;
  - **décision du MJ à l'essai** : un combat en cours **sans campagne** (lancé de « Tous les combats ») demande aussi confirmation ; ceux d'une autre campagne, non ;
  - campagne archivée : `422` ;
  - `POST /api/feuilles/nouveau-jour` ne touche jamais la feuille d'un PJ mort, parti ou archivé, même désigné (aussi par l'outil MCP `nouveau_jour`) ;
  - dans la fenêtre ⏩ de l'écran du MJ, un lien ferme la fenêtre et ouvre la fiche dans le tiroir.
- **Réserves laissées** (remarques du relecteur) : deux lignes au journal par pas (modification de la fiche et ligne « temps ») ; après un `409` de conflit, le panneau garde l'ancienne date jusqu'au rechargement, avec le message générique « Cette fiche a été modifiée ailleurs… » ; pas d'annulation par l'outil MCP (corriger la date par `modifier_fiche`) ; sur une copie reliée, un refus du serveur pendant la vérification des combats n'est pas signalé (seuls les combats du bureau comptent alors) ; Ctrl-clic sur un lien de la fenêtre ⏩ la ferme aussi ; « +1 semaine » garde l'ancienne longueur de semaine si le calendrier change pendant la session (la date reste juste, calculée par le serveur).

### Sondage de dates (6 décembre 2026, suite des projets 45 et 29, avant le code)

Les joueurs votent pour la date de la prochaine séance.

- **Dates** : proposées par le **MJ seul** : plusieurs créneaux (date, heure, durée, comme une séance), pour une campagne, avec un texte pour les joueurs. Les conflits de l'agenda s'affichent déjà sur chaque créneau proposé (même règle : alerte, jamais de blocage).
- **Réponses** : pour chaque créneau, **Oui / Peut-être / Non** (✓ ? ✗, comme les réponses aux séances) ; recliquer retire la réponse. Votent les PJ actifs de la campagne (sur un serveur, le PJ du compte ; à la maison, le joueur répond pour le PJ qu'il joue dans la campagne).
- **Visibilité** : chacun voit les réponses des autres **nom par nom**, comme un Doodle ; le MJ voit en plus le décompte par créneau et qui n'a pas voté.
- **Date limite** : **facultative et indicative** (« répondez avant le… ») ; rien ne se ferme tout seul.
- **Clôture** : le **MJ choisit** le créneau retenu ; la **fiche séance est créée** dans l'agenda (participants, texte repris) et les joueurs sont prévenus. Le MJ peut aussi clore ou supprimer un sondage sans choisir.
- **Nombre** : **plusieurs sondages ouverts** à la fois par campagne (pour planifier deux séances d'avance).
- **Notifications** (cloche et téléphone, heures calmes comprises) : nouveau sondage, aux joueurs ; bouton **« Relancer »** du MJ vers ceux qui n'ont pas voté, jamais de lui-même ; **chaque vote**, au MJ ; **tous ont voté**, au MJ ; date retenue, aux joueurs. Texte neutre sur le téléphone, comme les autres.
- **Pas d'outil pour Claude** (comme l'agenda) ; fait partie de la fonctionnalité « Agenda des séances ».
- **Précisions du lot S1** (choix faits en codant, à confirmer à l'essai) : le MJ peut **noter lui-même** la réponse d'un joueur (dite à la table) en cliquant dans le tableau (✓ → ? → ✗ → vide), marquée « notée par le MJ » ; changer le jour ou l'heure d'un créneau efface ses réponses (pas la durée) ; un sondage clos sans date peut être rouvert ; le meilleur créneau (le plus de oui, puis de peut-être) est surligné ; la séance créée s'appelle « Séance n » (numéro suivant), nom modifiable au moment de retenir. Seuls les PJ actifs de la campagne votent et comptent.
- **Précisions du lot S2** (choix faits en codant, à confirmer à l'essai) : dans l'onglet Agenda des joueurs, au-dessus des prochaines séances, une carte par sondage ouvert de ses campagnes : titre, campagne, date limite, texte du MJ (liens `[[Nom]]` réduits à leur texte), puis **ses réponses**, une ligne par date avec ✓ Oui / ? Peut-être / ✗ Non (recliquer retire), et le tableau **« Réponses de chacun »** (joueur et PJ, nom par nom, total par date), sa ligne surlignée. À la maison, s'il répond pour un autre de ses PJ (celui de la campagne), la carte le dit (« Vous répondez pour Brom ») ; un PJ inactif voit le sondage sans voter. Un sondage clos disparaît. Le vote n'est **pas noté au journal** (les réponses aux séances, elles, le sont) ; un vote du joueur remplace une réponse notée par le MJ. Les cartes gardent l'ordre d'ouverture (une réponse ne les déplace pas). Ni conflit, ni « noté par le MJ », ni identifiant de campagne ou de séance n'arrivent aux joueurs (`TestSondagesJoueursLibre`, `TestSondagesCompteJoueur`).
- **Notifications, précisions du MJ pour S3** (7 décembre 2026) : **chaque vote** arrive au MJ **regroupé par joueur** : une seule notification quelques minutes après son dernier clic, avec ses réponses. **A voté** = a répondu à **toutes** les dates : c'est ce qui déclenche « tous ont voté » et ce qui décide à qui part « Relancer ». Une date **ajoutée ou déplacée** dans un sondage ouvert prévient les joueurs de la campagne (« Sondage modifié ») ; un titre, un texte ou une date limite changés, non. Un sondage **clos sans date ou supprimé** : rien n'est envoyé (seule la date retenue prévient).
- **Précisions du lot S3** (choix faits en codant, à confirmer à l'essai) : un veilleur passe chaque minute sur les sondages (comme pour les séances) et compare chacun à ce qu'il en a retenu (table locale `notif_sondages`, non synchronisée) : un sondage créé sur une copie reliée est annoncé par le serveur une fois reçu. Réponses d'un joueur : une notification au MJ quand il n'a plus rien changé depuis 2 minutes (soit 2 à 4 minutes après son dernier clic), avec ses réponses (« ✓ sam. 9 janv. 14 h · ✗ dim. 10 janv. ») ; seulement celles qu'il a données lui-même : une réponse notée par le MJ, une date retirée ou déplacée, un PJ qui redevient actif ne disent rien ; s'il décoche puis recoche, rien. « Tout le monde a voté » donne la date qui réunit le plus de monde ; une seule fois, de nouveau seulement après une date ajoutée. Rouvrir un sondage ne prévient personne. Un sondage vu pour la première fois n'est annoncé que s'il a moins de 48 heures (un univers importé, restauré ou délié ne réannonce rien). Le compteur du tableau du MJ dit maintenant « n/m ont voté » (toutes les dates), comme la relance. Nouvelles sortes de notification, chacune à couper sur son téléphone : « Sondage de dates » (nouveau ou nouvelles dates), « Date retenue » (joueurs), « Tout le monde a voté » (MJ) ; les réponses et la relance reprennent celles des séances. Reste à savoir : un MJ qui efface lui-même la réponse d'un joueur reçoit « X a retiré ses réponses » (rien ne distingue cet effacement de celui du joueur).
- **Lots prévus** : S1. le sondage côté MJ (créneaux, réponses, décompte, choix qui crée la séance ; rangé dans l'univers et synchronisé : `VersionModele` 12, bureau et serveurs se mettent à jour ensemble) ; S2. le vote sur la page des joueurs ; S3. les notifications (point d'accroche : `apresVoteSondage`, `internal/serveur/sondages.go`). Tous dans la PR 68, une seule version d'essai à la fin (décision du MJ, 7 décembre 2026).

### Ambiance sonore (15 novembre 2026, projet 41, avant le code)

Conçue avec le MJ, puis **mise de côté** le même jour : son application actuelle lui suffit. Rien n'est codé ; ne la reprendre qu'à sa demande, et reposer la question si un point manque.

- **Où sort le son** : de l'application de bureau, sur l'ordinateur qui la fait tourner. Le serveur ne joue rien ; les téléphones des joueurs non plus. Jeu en présentiel seulement : rien à diffuser à des joueurs à distance.
- **Ambiances toutes prêtes**, lancées d'un clic depuis un **lieu**, une **rencontre** ou l'écran du MJ. Une ambiance a trois couches :
  - **musique** : une liste de morceaux, à la suite ou au hasard, fondu entre deux morceaux ;
  - **fond** : jusqu'à 4 sons en boucle en même temps (feu, bavardages, pluie…), chacun avec son volume, enregistré ou généré ;
  - **bruitages** : des sons joués une fois.
- **Touches du clavier, propres à chaque ambiance**, de deux sortes : celles qui **règlent une couche** du fond (monter, baisser, couper : le feu sur 2, les bavardages sur 3) et celles qui jouent un **bruit unique** (tonnerre, porte qui claque, chaise). Quelques touches **communes** à toutes les ambiances (0 : Silence, qui coupe tout en fondu). Volume général.
- **Transitions** : fondu enchaîné d'une ambiance à l'autre, et retour à l'ambiance d'avant après une interruption.
- **Sons générés par calcul** (Web Audio, dans la page) : pluie, vent, orage, feu, eau, grotte, nuit en forêt. Chacun **varie seul** (option) ou se règle à la main par les touches (intensité, et bruits uniques comme un coup de tonnerre). Le calcul ne sait pas bien faire la musique, les voix ni la foule : celles-là viennent d'enregistrements.
- **Fichiers son hors univers** : une bibliothèque dans un dossier de l'ordinateur (jusqu'à une dizaine de Go), classée par **lieu, humeur, type et étiquettes libres**, avec **licence et auteur** de chaque son. L'univers ne garde que les ambiances et la liste de leurs sons ; elles se synchronisent, pas les fichiers. Un son absent sur un poste est signalé, pas bloquant.
- **Libre et partageable** : chacun importe ce qu'il veut, mais seuls les sons **CC0 et CC-BY** (auteur crédité dans l'application) se partagent. Le logiciel ne fournit aucun son : un bouton télécharge un **pack de sons libres**, publié à part du programme (licence vérifiée son par son, crédits), avec des ambiances prêtes. Les MJ s'échangent leurs ambiances **par un fichier** (voir le projet 44) : seuls les sons libres partent avec.
- **Écartée** : la génération par IA (droits des sons produits flous ou non commerciaux, modèles lourds) ; les liens YouTube ou Spotify.
- **Télécommande** : le téléphone du MJ, lui seul, pilote l'ordinateur **en passant par le serveur** (le bureau relié ne répond pas au réseau local, et cela ne change pas).
- **Plus tard** : les automatismes (ambiance de combat au début d'un combat, ambiance du lieu ouvert…).
- **Lots prévus** : 1. bibliothèque (importer, classer, licence et auteur, écouter) ; 2. ambiances, trois couches et fondus, rattachées à un lieu ou une rencontre ; 3. touches ; 4. sons générés ; 5. pack de sons libres et partage d'ambiances ; 6. télécommande ; 7. automatismes. Les lots 1 à 3 font déjà un outil utilisable avec ses propres sons.

### Schéma des fiches (31 octobre 2026)

- **Inventaire des champs** fait type par type ; corrigé en une PR (28) : cinq incohérences, puis les champs utiles en jeu.
- **Incohérences** : tactique d'une rencontre réservée au MJ (et notes du MJ) ; attitude du PNJ envers les PJ ; campagnes sur lieux, factions, objets, lore ; dirigeant d'un lieu = PNJ, PJ ou faction, d'une faction = PNJ ou PJ ; « Connu du MJ seulement » du lore **supprimé** (doublait le partage ; cochée sur une fiche partagée, la fiche n'est plus partagée à l'ouverture, `versionDonnees` 6).
- **Pas de champ « contrôlé par » sur le lieu** : le dirigeant peut être une faction. **Pas d'XP** sur la séance (COF n'en a pas). La récompense d'une quête est un texte long.
- **Laissé pour plus tard** : résumé des joueurs sur la séance (projet 30) ; résumé en une ligne du lore, de l'événement, de la campagne et de l'aide ; l'après-séance ne remplit pas encore les quêtes, lieux et PNJ de la séance.

### Aides de jeu (19 octobre 2026)

- Un **type de fiche** ; l'envoi est une relation `recu` d'un PJ vers l'aide, avec la séance. Le joueur voit **la version à jour** ; le MJ peut **retirer** un envoi.
- Indice d'un secret : l'envoi passe un secret **caché à soupçonné** ; la révélation reste un geste du MJ.
- Une aide n'apparaît **que dans les documents** du joueur, jamais comme fiche partagée. À la maison, table de confiance (qui choisit un PJ lit ses documents) ; sur un serveur, chaque compte ne voit que ceux de son PJ.

### Page des joueurs et combat

- Un joueur voit du combat **l'ordre d'initiative et les états**, sans aucun chiffre ; **les joueurs n'agissent jamais sur un combat**.
- À la maison, la page s'ouvre par un **interrupteur séparé**, éteint par défaut, réglé sur l'ordinateur du MJ ; chacun y choisit son PJ. Sur un serveur, par compte, restreinte au PJ du compte.
- Sans fichier de règles, **combat minimal** (initiative, PV, attaque contre la DEF, dégâts, états libres). PV, points de chance, PM et utilisations des PJ sont écrits en direct sur leur feuille. Un PNJ tombé n'est **jamais marqué mort d'office** : le bilan le propose. Un combat est rattaché d'office à la séance de la campagne.

### Serveur MCP et dés

- `cof-dm -mcp` (stdio), qui joint l'application lancée par son API avec un jeton. Écritures **directes et journalisées** (auteur `claude`) ; pas d'effacement définitif. Branché d'un clic par Paramètres → Claude (bureau). ChatGPT : écarté (19 octobre 2026).
- Les jets des joueurs et les jets publics du MJ se voient de **toute la table** ; le MJ a en plus des jets cachés.

### Paramètres (21 octobre 2026)

- Mêmes réglages, en quatre groupes : **Univers** (fonctionnalités, bestiaire et règles, calendrier), **Sauvegardes et exports**, **Joueurs et accès** (tablette et réseau, mon compte, comptes du serveur), **Application** (mises à jour, version du serveur, Claude, API).
- Titres seuls, description au survol ; un clic étend le bloc sur place, **un seul ouvert à la fois** ; le bloc ouvert se retient et a son lien direct `#/parametres/<bloc>`.

## Ce qui a été fait

### Dépôt public

| PR | Contenu |
|---|---|
| 1, 2 | Suivi de la publication ; version affichée à côté de « Thème ». |
| 3 | **Port du serveur MCP** : l'application publie le port qu'elle a réellement pris (`port.json`), que `-mcp` lit avant `config.json`. |
| 4 | **Aides de jeu** (projet 9, lot 1) : type `aide`, relation réservée `recu`, envoi depuis la fiche et l'écran du MJ, onglet « Documents » de la page des joueurs, indices dans « qui sait quoi », outils MCP, tests de non-fuite. |
| 5 | **Fonctionnalités optionnelles**, réglées par univers (Paramètres → Fonctionnalités) ; coupées : routes en `404`, types et écrans masqués, outils MCP retirés, rien d'effacé. |
| 6 | **Paramètres → Claude** : brancher COF DM dans Claude Desktop et Claude Code d'un clic. |
| 7 à 9 | **Versions** : numéros de protocole et de modèle ; échange selon les numéros (serveur plus récent : bloqué ; plus ancien : réception seule) ; deux pertes de données corrigées ; écrans (zone en bas à gauche, Paramètres → Version du serveur). |
| 10 à 15 | **Voies et capacités** (projet 10) : rangement un par un (modèle 2) ; grille des voies sur la feuille ; éditeur « Voies et profils » ; bonus « A + b » ; capacités en combat et utilisations, « Nouveau jour » (modèle 3) ; « Mes voies » sur la page des joueurs. |
| 16 | **Comptes joueurs** : un compte joueur n'a que sa page (récit du PJ, date en jeu, onglet Compte, choix d'univers) ; case « Édition par les joueurs » dans les options de l'écran du MJ, réglée par le MJ, synchronisée (modèle 4). |
| 17 | **Paramètres en accordéon** : quatre groupes, titres seuls, un bloc ouvert à la fois, lien direct par bloc. |
| 19 | **Montée de niveau, serveur** (projet 12, lot 1) : partie `personnage.montee` des règles ; `POST /api/feuilles/{id}/niveau` et `…/niveau/annuler` (MJ) ; niveau de la fiche et feuille en une écriture ; PV lancés au lanceur de la table ; historique `niveaux` et `points_capacite` dans la feuille ; outils MCP ; modèle 5. |
| 20 | **Montée de niveau, écrans** (lot 2) : dialogue « ⬆ Niveau » (feuille, onglet Joueurs de l'écran du MJ), historique et annulation sur la feuille, historique en lecture sur la page des joueurs. |
| 21 | **Montée de niveau accordée** (lot 3) : le MJ accorde le niveau (`…/niveau/accorder`, `niveau_accorde`), le joueur le prend depuis sa page (`POST /api/joueur/pj/{id}/niveau`) ; badge et retrait côté MJ ; outil MCP `accorder_niveau`. |
| 22 | **Montée de niveau en assistant** (lot 4) : fenêtres dés saisis → rangs → PM → étapes → récapitulatif ; ouverture automatique sur la page des joueurs ; règles `couts_origine`, `pm`, `etapes` ; plus de jet à la table. |
| 23 | `CLAUDE.md` réorganisé et resserré. |
| 24 | **Corrections rapides** : « ☀ Nouveau jour » et repos pendant un combat (les combats en cours reprennent les utilisations de la feuille) ; dés coupés depuis un autre appareil ; tiroir du menu en grand écran. |
| 25 | **Inventaire, lot 1** (projet 11) : inventaire sur la feuille, emplacements, bonus et armes des objets portés (en bleu, formule au survol), reprise de l'ancien équipement ; modèle 6, `versionDonnees` 5. |
| 26 | **Inventaire, lot 2** : lignes liées aux fiches « Objet » (nom et chiffres de la fiche), Détenteur suivi dans les deux sens, emplacements reconnus par leur nom, total affiché avec sa formule au survol. |
| 28 | **Schéma des fiches** (fusionnée sans essai) : 5 incohérences corrigées (tactique MJ, attitude du PNJ, campagnes, dirigeant, « Connu du MJ seulement » retiré) et champs utiles en jeu sur presque tous les types et le bestiaire ; modèle 7, `versionDonnees` 6. |
| 29 | **Butin, lot 1** : butin chiffré des rencontres, pot commun par campagne (versement, ajouts, retraits, propositions validées par le MJ, partage direct, annulation), fonctionnalité `butin`, outils MCP ; modèle 8. |
| 30 | **Butin, lot 2** : saisie et versement du butin d'une rencontre, bouton au bilan du combat, panneau du pot sur la campagne (propositions, partage, retrait, ajout, historique et annulation), pot dans la barre de l'écran du MJ ; champs du butin masqués quand la fonctionnalité est coupée. |
| 31 | **Butin, lot 3** : onglet « Pot commun » de la page des joueurs (le pot de leur campagne, propositions de partage pour leur PJ, retrait, historique sans nom de rencontre), en direct ; rôle « joueur » restreint à son PJ. |
| 32 | **Docker Hub** (lot A, en PR) : job `docker` du workflow Release (image construite et essayée à chaque passage, envoyée en `X.Y.Z` et `latest` pour un tag stable seulement ; secrets `DOCKERHUB_USERNAME`, `DOCKERHUB_TOKEN`) ; README : image publiée, `image:` à la place de `build:`. |
| 33 | **Installation du MJ hors dépôt** (en PR) : `LOCAL.md`, ignoré par git, reçoit ce qui décrit l'installation du MJ ; CLAUDE.md demande de le lire. |
| 34 | **Menu repliable** (lot B, en PR) : catégories du menu de gauche repliables (clic, Entrée, Espace), gardées sur l'appareil (`localStorage` sous try/catch) ; la catégorie de la page ouverte se déplie le temps qu'on y est. |
| 35 | **Mise à jour fiable** (lot C1, en PR) : le programme d'avant (`.ancien`) est retiré en fond avec réessais pendant une minute (il tournait encore quand le nouveau le retirait) ; un `.ancien` encore tenu ne bloque plus la mise à jour suivante (`.ancien-2`) ; renommages réessayés (antivirus) ; dossier non modifiable vérifié avant de télécharger (`modifiable` dans l'état, message à l'écran). |
| 36 | **Installation Windows** (lot C2, en PR, empilée sur la 35) : l'exe s'installe seul pour l'utilisateur (`%LOCALAPPDATA%\Programs\COF DM`, raccourcis Bureau et menu Démarrer, « Applications installées », `-desinstaller`) ; copie du Bureau retirée ; Claude suit ; mode portable supprimé, ses données reprises au lancement. Paquet `internal/installation`, testé sur le vrai Windows. |

### Rappel de la prochaine séance (10 décembre 2026, PR 74, version 1.6.4)

Suite des projets 45 et 29 (décision du 16 novembre 2026). Un encart « Prochaine séance » donne la date, les heures, la séance, la campagne et le décompte des réponses (présent, peut-être, absent, sans réponse), avec un lien vers l'agenda. Il apparaît à trois endroits :

- en tête du tableau de bord ;
- en haut de la colonne des joueurs de l'écran du MJ, limité à sa campagne ;
- sur la page des joueurs, limité à ses campagnes et avec sa réponse, en tête de l'onglet d'arrivée (« Ma fiche », ou « Combat » quand les feuilles sont coupées), jamais dans l'onglet Agenda.

Aucune séance à venir : rien ne s'affiche. Une séance est **finie dès que son heure de fin est passée** (fuseau de l'univers), même sans après-séance (précision du MJ, 10 décembre 2026). Une séance en cours s'affiche (« en cours »).

Une séance sans heure (toute la journée) porte « aujourd'hui » au lieu de « en cours » (demande du MJ après la relecture). Routes : `GET /api/agenda/prochaine` et `GET /api/joueur/agenda/prochaine`, en lecture seule. Aucun changement de schéma : modèle 12.

- **Essayé** : tests (`TestProchaineSeance`, `TestProchaineSeanceJoueursLibre`, `TestProchaineSeanceCompteJoueur`), deux relectures (agent généraliste, puis l'agent `relecteur` du projet : rien de bloquant), écrans dans Chrome à 1300 et 390 px sans erreur de console.
- **Choix du MJ** : l'auditeur voit le rappel ; à la maison, un joueur à plusieurs PJ voit la prochaine séance de toutes ses campagnes, avec la réponse du PJ qui y joue.
- **Pas essayé chez le MJ.**
- **Constaté en passant, pas corrigé** :
  - Dans la liste des participants de l'agenda (`texteParticipants`), la couleur des réponses « présent » et « peut-être » ne s'applique pas : la classe perd ses accents (`rep-prsent`).
  - À la maison, un PJ mort choisi sur l'appareil reste « son PJ » dans `GET /api/joueur/agenda`. **Repris par le lot Cimetière PJ** (PR 75) : il s'y lit en lecture seule, sans répondre.

### Sondage de dates (7 décembre 2026, PR 68, version 1.6.3)

Demande du MJ : « si tes test son bon fusione directe sur la version 1.6.2 ». Publiée en **1.6.3** : le tag `v1.6.2` était déjà posé sur le code d'avant le retrait du Mac, et la règle « Protéger les versions » interdit de déplacer ou supprimer un tag `v*` ; sa publication a été annulée avant l'approbation, et le MJ a choisi la 1.6.3 (1.6.2 : tag sans version publiée). Une seule PR pour les trois lots (voir « Sondage de dates » dans les décisions), fusionnée et publiée sans préversion d'essai, avec la PR 70 (correctifs de sécurité WebSocket, Go 1.26.11).

- **S1, côté MJ** (Agenda) : sondage par campagne, créneaux proposés, date limite, réponses notées par le MJ, conflits d'horaire, date retenue qui devient une séance ; collection `sondages`, modèle 12.
- **S2, les joueurs** (onglet Agenda de leur page) : les sondages ouverts de leurs campagnes, réponses de tous nom par nom, vote oui / peut-être / non pour leur PJ actif ; jamais de conflit, de note du MJ ni de lien `[[Nom]]` (`TestSondagesJoueursLibre`, `TestSondagesCompteJoueur`).
- **S3, les notifications** (`sondages_notifs.go`, veilleur chaque minute, table locale `notif_sondages`) : nouveau sondage ou nouvelles dates aux joueurs, réponses regroupées au MJ, « tout le monde a voté », date retenue, bouton « Relancer » ; textes neutres sur les téléphones.
- **Pas essayé chez le MJ** : seulement les tests et les écrans dans Chrome à 1300 et 390 px.
- **Version Mac mise de côté** (PR 71, demande du MJ le même jour : « supprime également la version mac pour l'instant, on verra si le besoin se fait sentir plus tard ») : jobs `macos` retirés de *Tests* et *Release* ; le code (`gui_darwin.go`, `internal/majour/mac.go`, `build/macos/`) reste ; la 1.6.1 reste la seule version Mac publiée et ne reçoit plus de mise à jour. Pour la reprendre : remettre les deux jobs tels qu'ils étaient dans la 1.6.1.

### Version Mac (22 novembre 2026, PR 66, version 1.6.1)

Demande du MJ, qui a un Mac : « j'aurais besoin de la version mac installable, sors la version 1.6.1 ». Choix : sans compte développeur Apple (payant), signature « ad hoc » ; au premier lancement, Réglages Système → Confidentialité et sécurité → « Ouvrir quand même », une fois.

- **Publication** (job `macos` de *Release*, sur `macos-latest`) : un seul programme pour Apple Silicon et Intel (`lipo`), macOS 11 et plus ; essai sans fenêtre (`/api/sante` dans la bonne version) ; `COF DM.app` (`build/macos/Info.plist`, icône tirée de `build/icon.png`), signée ad hoc en entier (sans signature, macOS la dirait « endommagée ») ; `COF-DM-x.y.z-macOS.dmg` (glisser dans Applications) et `COF-DM-x.y.z-macOS.zip` (mises à jour). *Tests* compile aussi le bureau sur un Mac.
- **Programme** : barre de menus native (`gui_darwin.go`, Objective-C) : sans menu Édition, ⌘C / ⌘V / ⌘X / ⌘A / ⌘Z ne marchent pas dans les champs ; ⌘Q et ⌘W ferment la fenêtre (l'univers est sauvegardé et fermé). Données dans `~/Library/Application Support/COF DM`. Boîtes Ouvrir / Enregistrer et alertes par `osascript`. Mise à jour : l'application entière, dépliée à côté puis renommée (`internal/majour/mac.go`, zip refusé s'il sort de l'application, porte un lien ou est démesuré), l'ancienne retirée au lancement suivant ; hors d'Applications (lancée depuis l'image disque ou les Téléchargements, macOS la déplace en lecture seule), pas de mise à jour seule.
- **Limites connues** : la fenêtre (WKWebView) n'ouvre pas de seconde fenêtre : l'afficheur de table et les liens externes se rabattent sur le message existant (ouvrir l'adresse dans Safari) ; même chose sous Linux. **Pas essayé sur un vrai Mac** : seulement compilé, assemblé et lancé sans fenêtre sur les Mac de GitHub ; premier essai réel chez le MJ.

### Notifications (novembre 2026, projet 29, PR 63 à 65, version 1.6.0)

- **Lot N1, la cloche et l'agenda** : une cloche 🔔 avec le nombre de non lues, dans le menu du MJ (point doré sur le bouton ☰ quand le menu est replié) et dans la barre de la page des joueurs ; un clic ouvre la liste, une notification cliquée est lue et mène à l'agenda, « Tout marquer comme lu ». Rangées dans une table locale de l'univers (hors synchronisation), 100 par destinataire. Un veilleur passe chaque minute : **rappel** la veille à 19 h (fuseau de l'univers), sauf aux absents, une fois par date ; séance **déplacée**, **annulée** ou **rétablie**, à tous les attendus. Le MJ est prévenu de chaque **réponse** (« Hugo (Brom) : absent à Séance 13 »). Bouton **❓ Relancer** sur les séances à venir où quelqu'un n'a pas répondu (agenda du MJ). Copie reliée : rien n'y naît, le serveur s'en charge et le bureau lit la cloche du MJ sur lui. La cloche du MJ se relit toutes les 30 s ; celle des joueurs arrive par le direct.
- **Essayé** : tests (`TestNotifications*` : veilleur heure par heure, absents, déplacement, annulation, retour, séance passée, agenda coupé, relance, compte joueur, page libre) ; écrans dans Chrome à 1300 et 390 px sur une instance jetable, sans erreur de console : rappel arrivé à la première minute après 19 h. **Pas essayé** : une copie reliée à un vrai serveur (lecture de la cloche du MJ par le serveur).
- **Lot N2, le téléphone en veille** (serveur avec `COF_DM_ORIGINE` en HTTPS) : dans « Mon compte », **Recevoir les notifications sur cet appareil** (aide pour l'iPhone : installer d'abord sur l'écran d'accueil), **Envoyer un essai**, la liste de ses appareils (retirer), les genres reçus (cases à cocher). Service worker `sw.js` pour les seules notifications, sans cache. Texte neutre (« COF DM — Rappel de séance ») ; un toucher ouvre l'agenda du bon univers. Rien de 22 h à 8 h : un seul message à 8 h. Appareil désinstallé : retiré au premier refus du relais. L'administrateur voit les appareils de chaque compte (nom et dates) et en retire. Dépendance `SherClockHolmes/webpush-go` (licence MIT, acceptée par le MJ le 18 novembre 2026), avec `golang-jwt/jwt` 5.3.1 (MIT, faille de la 5.2.1 corrigée). Clés d'envoi du serveur tirées au premier lancement, dans `reglages.json`.
- **Essayé** : tests (`TestNotificationsAppareils` : relais connus seulement, texte neutre sans nom ni lieu, lien vers la bonne page, heures calmes et message groupé, genre coupé, abonnement périmé, vue de l'administrateur ; sans adresse publique) ; dans Chrome (Windows) sur une instance jetable en `http://localhost` : inscription, **message d'essai reçu par le vrai relais de Google et affiché**, sans erreur de console. **Pas essayé** : un vrai téléphone Android, un iPhone, l'adresse HTTPS réelle derrière le proxy.
- **Lot N3, le message du MJ** : dans la cloche du MJ, **📣 Écrire aux joueurs** : une campagne, un texte (500 caractères au plus), à sens unique. Il arrive dans la cloche de chaque PJ actif de la campagne et sonne sur leurs appareils (« Message du MJ »). Noté au journal ; pas de copie dans la cloche du MJ. Copie reliée : il part par le serveur.
- **Essayé** : `TestNotificationsMessage` (PJ actifs seulement, vide, trop long, pas une campagne, page libre), refus au compte joueur ; écrans dans Chrome à 1300 et 390 px, sans erreur de console.

### QR code de l'abonnement à l'agenda (17 novembre 2026, PR 62, version 1.5.1)

Demande du MJ : s'abonner depuis un téléphone. Bouton « Afficher le QR code » dans le cadre d'abonnement, pour le MJ et le joueur ; le QR code porte l'adresse `webcal://` et est fait par le serveur (`qr` dans `GET /api/compte/agenda`). Un iPhone s'y abonne directement ; sur Android, l'application Google Agenda ne s'abonne à aucune adresse (limite de Google) : passer par le site en « Version pour ordinateur », ou une application comme ICSx⁵. Pas de changement de modèle.

### Agenda des séances (novembre 2026, PR 57 à 61, version 1.5.0)

Projet 45, essayé par le MJ sur une instance serveur d'essai (deux univers, comptes inventés). Lot 1 (PR 57) : champs de la séance (nature, statut « annulée », heure, durée, lieu réel, visio, texte pour les joueurs, PJ prévus), fuseau de l'univers synchronisé, écran « Agenda des séances » (liste, mois, planifier, dupliquer, annuler), conflits dans un univers (chevauchement, moins d'une heure), fichier `.ics` (`internal/agenda`), modèle 10. Lot 2 (PR 58) : onglet Agenda de la page des joueurs, `.ics` du joueur. Lot 3 (PR 59) : abonnement par adresse secrète, un jeton par compte (chiffré et par empreinte dans `comptes.json`), `/agenda/<jeton>.ics` servie avant tout univers, coupée par l'administrateur. Lot 4 (PR 60) : conflits entre univers d'un serveur, par créneaux anonymes (`Options.ailleurs`). Lot 5 (PR 61) : réponses des joueurs (présent, peut-être, absent), modèle 11. L'abonnement réel dans Google, Apple ou Proton reste à essayer sur le serveur du MJ, en HTTPS.

### Afficheur de table (novembre 2026, PR 53 à 55, version 1.4.0)

Essayé par le MJ sur un univers de test (préversions 1.3.3-test.51 à 54). Lot 1 (PR 53) : bouton « 📺 Afficheur » de l'écran de combat, qui ouvre `afficheur.html` dans une seconde fenêtre (le canal `cof-afficheur` lui fait suivre le combat que l'écran ouvre ; sans combat désigné, le plus récent en cours) ; PJ avec PV et PM, adversaires et alliés sans chiffre (tombés : grisés), états, portraits des PJ et PNJ (les monstres du bestiaire n'ont pas d'image), jets publics si les dés virtuels sont activés ; lignes resserrées au-delà de 8 combattants, deux colonnes au-delà de 12. Rien côté serveur : aucune route nouvelle. À vérifier dans la vraie fenêtre WebView2 : l'ouverture de la seconde fenêtre et le plein écran.

Lot 2, noms d'affichage, combattants cachés et sbires : PR 54. Un combattant a un nom vu par la table (`alias`, numéroté dans un groupe ; il masque aussi le portrait), peut être caché aux joueurs (`cache` : ni afficheur, ni page des joueurs ; son tour n'y désigne personne ; révélé d'un clic sur son badge « 🙈 Caché », noté au journal) et être sbire (`sbire` : disparaît en tombant). La fenêtre d'ajout a « Caché aux joueurs » et « Nom vu par la table » ; la fiche d'édition, les trois. Le bestiaire a la case « Disparaît en tombant », la seule modifiable sur une fiche officielle verrouillée, gardée par l'import. Modèle 9 : un serveur plus ancien perdrait ces champs et montrerait un combattant caché ; à numéros différents, le combat reste local.

Lot 3, hors combat : PR 55. Écran d'attente de l'afficheur (`GET /api/afficheur/attente` : campagne, date en jeu en toutes lettres, lieu du groupe et son image en fond) ; « 📺 Montrer à la table » sur une fiche qui a une image, ou une aide de jeu (`montre.go`, `js/montrer.js`) : une image au choix, un titre modifiable ou vide, le texte remis d'une aide ; sur l'afficheur par-dessus tout, et sur la page des joueurs (`/api/joueur/montre/image`, message `montre`), jusqu'au retrait ; pastille « 📺 Montré : … ✕ » sur l'écran du MJ. L'afficheur s'ouvre aussi hors combat : bouton 📺 de l'écran du MJ et de la liste des combats. Tenu en mémoire, comme les dés ; relié, tenu par le serveur (`desDirect`). Pas de changement de modèle.

Autres PR de la 1.4.0 : 48 et 49 (dépendances), 50 et 52 (F-12 : publication protégée, secrets dans l'environnement `publication`), 51 (`TestEchecMemeCout` sans chronomètre).

### Durcissement de sécurité (novembre 2026, PR 41, version 1.3.1)

Lot 1, avant la mise en ligne :

- Go 1.26.10.
- **Proxys de confiance** (`-proxies`, `COF_DM_PROXIES`) : `X-Forwarded-*` ne se croit que d'une adresse déclarée, par défaut la machine elle-même.
- **Inventaire** : contrôle du joueur indépendant de l'écriture de la clé ; plus aucun corps renvoyé tel quel.
- **Limite d'essais** : par nom et adresse, quota par adresse (IPv6 par `/64`), simple ralentissement par nom : plus aucun blocage d'un compte par un tiers.
- **Sessions** liées à une graine propre au compte. **Tout le monde se reconnecte une fois** à la mise à jour.
- **Jetons** : retirés par une réinitialisation de l'administrateur, au choix du titulaire quand il change son mot de passe (case cochée par défaut) ; date de dernière utilisation. Un poste de bureau au jeton retiré demande de se reconnecter.
- **Journal de sécurité** au format stable (`securite evenement=…`), filtre fail2ban d'exemple.
- **Déploiement** : `docker-compose.npm.yml`, section « Derrière Nginx Proxy Manager et Portainer » du README, configuration nginx revue. Essayés sur un NPM et un nginx réels, en local ; pas de stack Portainer réelle ni de vrai certificat.

**Lot 2, avant d'accueillir d'autres groupes.**

- **Verrous (F-05)** : le verrou de l'application ne couvre plus les requêtes, seulement le choix de l'univers ; un second verrou sérialise les opérations sur les univers. Chaque univers compte son travail en cours, et une fermeture l'attend 30 secondes au plus, sinon `409` et rien ne change. Pendant ce temps, l'univers répond `503`, et aucun autre ne prend sa place. Conception et tests dans `fermeture.go`.
- **Écrans en direct (F-07)** : les trois WebSockets revoient leurs droits toutes les 30 secondes (`suivi.go`), PJ d'un joueur compris.
- **Imports et sauvegardes (F-09)** : limite de traitements lourds, corps reçus sur disque, texte plafonné avant décodage, images lues une à une ; quotas et purge sur un serveur (`limites.go`), rien sur le bureau.
- **Débit (F-10)** : propositions de partage plafonnées par PJ, débit des jets de dés.
- **Mots de passe (F-11, F-15)** : règle des nouveaux mots de passe, comptes existants non bloqués ; mot de passe initial à changer d'abord, ou donné par un secret Docker.

**Lot 3, durcissement.**

- **Comptes (F-13, F-14)** : empreinte versionnée à 600 000 itérations, migrée à la connexion réussie ; session d'administrateur de 12 heures ; son propre mot de passe passe par « Mon compte ». Le TOTP : voir « Double authentification » ci-dessous.
- **En-têtes (F-17, F-20)** : images en cache privé, JSON en `no-store`, `Permissions-Policy`.
- **Dépôt (F-21, F-22)** : Dependabot, govulncheck, gitleaks et analyse de l'image en CI ; secrets exclus de Git et de l'image.
- **Serveur (F-23, F-24, F-26)** : pot et documents suivent le partage du PJ ; erreurs de fichiers au journal ; dossiers non listés.
- **Documentation (F-27)** : ce que voient l'administrateur et l'hébergeur, conservation des sauvegardes.
- **Vérifications** : V-01, charges dans les champs des joueurs, sans injection dans les écrans parcourus ; V-02, aucune faille prouvée, fichiers reçus durcis et cible de fuzzing `FuzzFichierRecu`.
- **F-25** : historique non réécrit, conformément à la consigne. **F-12** : changement du workflow préparé, pas appliqué, en attente des réglages GitHub.

### Double authentification des administrateurs (novembre 2026, PR 42, version 1.3.1)

**Lot 1, TOTP** :

- **Connexion en deux étapes** : le mot de passe d'un administrateur ne donne qu'une preuve de cinq minutes (`secondfacteur.go`), ou une session d'enrôlement de trente minutes s'il n'a aucun facteur. Les autres comptes ne changent pas.
- **Session d'administrateur à niveau** : les sessions d'avant et celles d'un compte promu ne valent plus rien. **Les administrateurs se reconnectent une fois.**
- **TOTP** (RFC 6238, bibliothèque standard), secret chiffré avec une clé rangée à côté (`comptes.cle`), aucun code réutilisable. Dix codes de secours, sous forme d'empreinte.
- **Limites** : sans la preuve, aucun compteur n'est atteint ; par compte, seul le TOTP s'arrête.
- **Actions confirmées** par le mot de passe et un second facteur : facteurs, codes de secours, création et promotion d'un administrateur, mot de passe, suppression et réinitialisation d'un autre.
- **Réinitialisation** par un autre administrateur, ou commande locale `-reinitialiser-second-facteur`, serveur arrêté (verrou de fichier).
- **Essayé** : suite de tests et `-race`, écrans dans Chrome à 1300 et 390 px, HTTPS derrière un vrai NPM sur un banc jetable (par l'API, pas par les écrans), commande locale dans Docker.

**Lot 2, WebAuthn et clés de sécurité** :

- **Clés FIDO2** par `go-webauthn/webauthn` (`webauthn.go`), dépendance acceptée par le MJ. Toute clé FIDO2, sans attestation. Plusieurs clés, nommées et retirables, une deuxième conseillée à l'écran.
- **Configuration** : `-origine` (`COF_DM_ORIGINE`), et `-rp-id` (`COF_DM_RP_ID`) pour lier les clés à un domaine parent ; jamais d'en-tête. Sans `-origine`, le TOTP reste seul.
- **Vérifications** : origine, domaine, signature, présence, défi à usage unique de deux minutes, compteur incohérent refusé (la bibliothèque ne fait que le signaler). Une clé peut aussi confirmer une action.
- **Essayé** : authentificateur logiciel dans les tests, authentificateur virtuel du CDP dans Chrome à 1300 et 390 px ; en HTTPS derrière un vrai NPM sur un banc jetable, certificat de test accepté par une option de Chrome : clé, TOTP et WebSocket d'un joueur. 
- **Essai du MJ** : une vraie clé et une vraie application d'authentification, sous Windows dans Chrome, sur une instance en `localhost` : enregistrement, connexion, un simple toucher sans PIN. Pas encore essayé en vrai : l'adresse HTTPS réelle, les autres navigateurs, fail2ban, Portainer.

### Installation sur tablette (novembre 2026, PR 43, version 1.3.1)

- **Application installable** : manifeste, icônes (dont une masquable pour Android), bouton « Installer sur cet appareil » sur la page de connexion, dans le menu du MJ, la page des joueurs et l'administration. Plein écran, dans le navigateur qui l'a installée. Une seule application : le rôle du compte mène à la bonne page.
- **Sans service worker** : rien ne reste sur l'appareil, et il faut le réseau. Sans HTTPS, pas d'installation ni de bouton.
- **Essayé** : Chrome la juge installable en contexte sûr, et non en `http` (CDP) ; bouton à 1300, 800 et 390 px, invitation du navigateur simulée. **Pas essayé** : une vraie tablette Android, l'affichage plein écran réel, les encoches.

- **Corrections avant la version** : l'image contient les certificats racines (le serveur ne joignait pas GitHub pour chercher les versions) ; une clé refusée pour son adresse dit quel domaine est attendu.

### Avant le dépôt public (ancien dépôt privé, PR 1 à 54)

| PR | Contenu |
|---|---|
| 1 à 5 | Fiches, liens, relations, recherche, graphe, chronologie, images, API, organigrammes, secrets et « qui sait quoi », lanceurs Windows et Linux. |
| 6 à 8, 30, 31, 33 | Audit de sécurité et corrections : réglages réservés à l'ordinateur du MJ, Go et SQLite à jour, limite d'essais, sessions révocables, restauration validée, actions GitHub épinglées, pilote SQLite défensif. |
| 9 à 13 | Mode serveur : comptes, rôles par univers, jetons, rôle joueur, plusieurs univers à la fois. |
| 14 à 22 | Fusion de tracker_COF : bestiaire, fichier de règles, feuille de personnage, rencontres et difficulté, moteur et écrans de combat, page des joueurs ; retrait du pont vers l'ancien tracker. |
| 23, 26 | Image Docker et cache de compilation. |
| 24, 25, 27, 28 | Retours d'usage : panneau des règles, bestiaire, graphe (liens élastiques). |
| 32 | Revue des écrans dans Chrome sans fenêtre. |
| 35, 36 | Dépôt d'un univers sur le serveur ; choix d'univers par onglet. |
| 37 à 41 | Synchronisation hors ligne : identifiants par plage, relevé champ par champ, protocole, bureau, écrans et conflits. |
| 42 | Export vers Obsidian. |
| 43 à 48 | P1 : serveur MCP, lanceur de dés, sorts et PM en combat, préparation de séance, après-séance, restes à vérifier. |
| 49 à 54 | Bureau et serveur : édition serveur, mode de travail du bureau, univers du serveur, port de la fenêtre, un jeton par poste, mises à jour signées du bureau. |

## Ce qu'il reste à faire

### Chantier en cours

Ouvrir COF DM à d'autres jeux : voir « Bêta 2 : avancement ».

### Ensuite

À choisir avec le MJ dans `PROJETS.md`. Le sondage de dates est publié dans la 1.6.3 ; la planification depuis l'après-séance viendra après. Le projet 41 (ambiance sonore) est conçu mais mis de côté (voir « Ambiance sonore » dans les décisions). Le projet 14 (butin et pot commun) est publié dans la 1.2.5. Le fichier de règles du MJ (hors dépôt) porte sa partie `personnage.montee`, à réimporter dans chaque univers. (Caduc avec le pack système, 22 décembre 2026 : après le lot 3, la conversion reprend ces règles dans le pack.)

### Défauts connus

Aucun. Les trois notés jusqu'au 22 octobre 2026 sont corrigés (PR des corrections rapides) : « ☀ Nouveau jour » (ou un repos) pendant un combat n'est plus défait par l'action suivante ni par une annulation (les combats en cours adoptent les utilisations de la feuille : `recaler`) ; une page qui relit les dés s'arrête et retire le bouton quand ils sont coupés ailleurs ; le tiroir du menu ouvert ne casse plus la mise en page en grand écran (la classe `menu` de `#app` touchait tous les boutons par la règle `.menu button` : renommée `menu-ouvert`).

### À vérifier à la main (projet 6)

- **Exe Windows et AppImage** dans leur vraie fenêtre (WebView2, WebKitGTK) : seul Chrome a servi aux vérifications.
- **Serveur derrière un vrai nginx** (HTTPS) : l'exemple du README et NPM sont essayés en local avec un certificat de test, pas encore sur Internet ; synchronisation sur une vraie coupure, et avec deux copies hors ligne en même temps.
- **Export vers Obsidian** ouvert dans le vrai vault (propriétés, tableaux, liens).
- **Serveur MCP** : essayé dans Claude Desktop sous Windows (19 octobre 2026) ; reste Claude Code.
- La reprise des anciens liens de tracker_COF sur un vrai univers ancien.

### Points en attente d'une décision

- **Objet donné à un PJ sans feuille** (lot 2 de l'inventaire) : la feuille est aujourd'hui créée d'office, vierge (PV 1), avec cette seule ligne (`mettreDansInventaire`). Le garder, ou attendre que la feuille existe ? Question posée au MJ le 29 octobre 2026 ; fusionné en l'état (création d'office) en attendant sa réponse.
- **Script d'import Obsidian** : en faire un vrai aller-retour (projet 31) ? Aujourd'hui, `vault_vers_cofdm.py` reste un import unique, taillé pour un vault particulier.
