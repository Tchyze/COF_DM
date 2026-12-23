# CLAUDE.md — COF DM

Gestionnaire de monde et de campagnes pour Chroniques Oubliées Fantasy. Application de bureau Windows / Linux (Mac mis de côté depuis la 1.6.3 ; fenêtre native autour d'une interface web embarquée), un fichier SQLite `.cofdm` par univers. Une édition serveur (image Docker) héberge plusieurs univers avec des comptes ; le bureau s'y synchronise. Le projet frère tracker_COF (bestiaire, feuilles, rencontres, combat) y est entièrement fusionné.

- **Tout en français** : code, identifiants, commentaires, commits, docs.
- **Avant de reprendre** : lire `SUIVI.md` (état, consignes du MJ, décisions), `PROJETS.md` (chantiers et priorités) et, s'il existe, `LOCAL.md` (installation du MJ, hors dépôt). Pour un gros chantier, poser les questions de fond au MJ avant de coder.

## Stack et commandes

- Go ≥ 1.26.10 (`go.mod`), **CGO obligatoire** (`mattn/go-sqlite3`).
- Tag **`sqlite_fts5` toujours** (sans lui, `internal/store/fts5_requis.go` fait échouer la compilation). Tag `nogui` : sans fenêtre (tests, CI, headless). Tag `serveur` : édition serveur.
- Fenêtre : `webview/webview_go` (WebView2 / WKWebView sur Mac / GTK 3 + WebKitGTK 4.1). Mac : barre de menus en Objective-C (`gui_darwin.go`, sans elle pas de copier-coller au clavier), compilée seulement sur un Mac ; mise à jour = l'application `.app` entière (`internal/majour/mac.go`). **Version Mac mise de côté** (décision du MJ, 7 décembre 2026) : le code reste, mais plus aucun job ne la compile ni ne la publie (jobs `macos` de *Tests* et *Release* retirés, à reprendre de la version 1.6.1 si le besoin revient).
- Frontend : HTML / CSS / JS **sans framework, sans dépendance, sans build**, embarqué par `//go:embed frontend`. Jamais de npm ni de bundler.
- `outils/` : Python 3, bibliothèque standard seulement (import d'un vault Obsidian).

```bash
gofmt -l .                                                      # doit ne rien afficher (CI)
go vet -tags "sqlite_fts5 nogui" ./...
go test -tags "sqlite_fts5 nogui" ./...
go run -tags "sqlite_fts5 nogui" . -data ./donnees              # sans fenêtre, interface dans le navigateur
go build -tags sqlite_fts5 -o cof-dm .                          # bureau
go build -tags "sqlite_fts5 nogui serveur" -o cof-dm-serveur .  # édition serveur (Docker)
```

Options : `-port` (8100), `-data`, `-univers <fichier.cofdm>`, `-headless`, `-reseau`, `-serveur` et `-proxies` (édition serveur seulement), `-mcp` (serveur MCP sur stdio).

## Où se trouve quoi

| Chemin | Rôle |
|---|---|
| `internal/modele` | **Seule source du schéma** (types, champs, relations, calendrier, validation), publié par `GET /api/schema`. |
| `internal/store` | Un univers ouvert : fiches, relations, mentions `[[Nom]]`, images, FTS5, journal, export, réparation (`reparer.go`), synchro (`sync.go`), versions. |
| `internal/serveur` | API REST (routes `METHODE /chemin`), accès (`acces.go`), comptes, page des joueurs, combats, dés, aides, multi-univers (`multi.go`), administration du serveur (`admin.go`), bureau relié (`distant.go`), fenêtre « Mes univers » du bureau (`gestion.go`, `gestion_actions.go`), afficheur de table hors combat (`montre.go` : écran d'attente, « Montrer à la table »). `univers.go` : `Application`. |
| `internal/comptes`, `internal/reglages` | Comptes du mode serveur (`comptes.json`) ; réglages de l'ordinateur (`reglages.json`). |
| `internal/pack`, `internal/formules`, `internal/fiches` | Pack système importé (`cof-dm-pack`, `docs/adr/0001-pack-systeme.md`) : format, validation, parcours, créateur, rencontres ; formules en bac à sable (jamais de boucle, tout est compilé à l'import) ; validation des monstres et feuilles. Sans pack, le combat suit le mini-pack embarqué `minimal.json`, lu par le même validateur. |
| `internal/jets`, `internal/combat`, `internal/des` | Moteur de jet du pack (dés, paliers, dépenses) ; moteur de combat, qui lit tout du pack (`regles.go`) et dit aux écrans ce qu'ils montrent (`vue.go`, champ `combat` de `GET /api/pack`) ; formules de dés. |
| `internal/agenda` | Agenda des séances (dates **réelles**, à ne pas confondre avec le calendrier du monde de `internal/modele`) : créneaux dans le fuseau de l'univers, conflits d'horaire, fichier iCalendar (`.ics`). Routes dans `internal/serveur/agenda.go`, écran `js/views/agenda.js`. Sondages de dates : `sondage.go` (collection `sondages`), routes `internal/serveur/sondages.go`, panneau `js/sondages.js` dans l'Agenda. |
| `internal/synchro`, `internal/majour` | Client de synchro du bureau ; mises à jour signées (Ed25519 sur `SHA256SUMS`, clé privée = secret `COF_DM_SIGNATURE`, jamais dans le dépôt). |
| `internal/mcp`, `internal/obsidian` | Serveur MCP ; export vers Obsidian. |
| `internal/installation` | Bureau Windows : installation pour l'utilisateur au premier lancement (`%LOCALAPPDATA%\Programs\COF DM`, raccourcis, « Applications installées », `-desinstaller`), sans CGO : ses tests se compilent pour Windows (`GOOS=windows go test -c`) et s'y lancent. Reprise de l'ancien mode portable (supprimé). Cache de WebView2 dans le dossier des données (`webview/`). |
| `frontend/` | `index.html` + `js/` (MJ et auditeur, routes `#/…`, vues dans `js/views/` ; `js/univers.js` : fenêtre « Mes univers » du bureau, `js/fichier.js` : le bouton, et le menu Fichier du MJ sur un serveur) ; `joueur.html` + `js/joueur.js` (joueurs) ; `admin.html` + `js/admin.js` (administrateur d'un serveur : seulement `/api/admin/…`, sa version et son compte) ; `afficheur.html` + `js/afficheur.js` + `afficheur.css` (afficheur de table : seconde fenêtre du MJ, pour une télé ; lecture seule, suit le combat par le même WebSocket que l'écran de combat et n'en montre que ce que la table peut voir : jamais les PV d'un adversaire ou d'un allié, jamais un jet caché ni un combattant caché ; hors combat, l'écran d'attente et ce que le MJ montre) ; `js/blocs.js` (mise en page de la feuille par le pack, `feuille.pages` : il place, `views/feuille.js` dessine ; ce qui n'est ni placé ni masqué s'affiche à la fin) ; `js/montrer.js` (« Montrer à la table » depuis une fiche) ; `style.css`, `combat.css` ; `manifest.webmanifest`, `icones/`, `js/installer.js` (installation sur une tablette) ; `sw.js` (service worker des seules notifications sur l'appareil : aucun cache, aucune requête interceptée) ; `js/cloche.js` (la cloche), `js/appareils.js` (« Notifications sur cet appareil », Mon compte). |
| `docs/API.md` | Documentation de l'API. |
| `exemples/` | Packs inventés servant de modèle, et comment écrire le sien (`README.md`) ; lus par `TestExemples` et `TestPackExemple`. |

## Invariants à ne jamais casser

### Données et univers

- **Aucune donnée des livres dans le dépôt** (code, interface, docs **et tests**) : ni liste (peuples, profils, tailles, catégories, états…), ni table chiffrée, ni nom de voie ou de capacité, ni texte, ni numéro de page. Elles viennent du pack système importé par le MJ (`internal/pack`, `GET /api/pack`) ; le code ne garde que la structure et l'évaluateur de formules. Sans pack, les textes, l'inventaire, la bourse et les notes d'une feuille restent modifiables ; ses chiffres rangés sont gardés, mais ne se saisissent ni ne se calculent, et l'écran le dit (`chiffree`). Un champ à choix venus des livres porte `Liste` (pas `Options`). Tests : règles et fiches inventées. Avant toute constante, liste ou message : vient-il d'un livre ? Si oui, pack système.
- **Feuille d'un PJ** (`internal/fiches`) : des tables par clé du pack (`carac`, `ressources`, `champs`, `competences`, `divers`) ; `valeurs` est calculée par `Deriver`, jamais lue d'un écran. Aucune clé du jeu (caractéristique, ressource, type d'attaque, cible de bonus) dans le code ni dans un écran, combat, monstres et jets compris (`TestCombatHorsCOF` : un pack étranger mène un combat complet, sans fuite). Un champ `mj` du pack, et toute valeur qui le lit, ne part jamais chez un joueur, détail et textes compris, ni rien que le pack ne déclare pas (`caches`, `internal/serveur/pack_joueurs.go` et `valeurs.go` ; `TestFeuilleChampMJSansFuite`). Seul se montre le total d'une ressource, d'une attaque ou d'une valeur visible qui en reçoit un bonus, sans formule ni montant du bonus (`TestFeuilleBonusReserve`).
- **Schéma** : tout champ ou type part de `internal/modele` ; le frontend se construit dessus, jamais de champ codé en dur.
- **Mots du pack** (`termes`) : peuple, profil et niveau d'un PJ se nomment ou se masquent (`termesDe`, `terme()` dans `js/regles.js`) ; leurs clés ne changent jamais, et un champ masqué garde sa donnée sans rien bloquer.
- **Mode libre** = pas de pack : aucun réglage ne le dit.
- **Un univers = un fichier** : tout ce qui est au monde (images comprises) va dans le `.cofdm` ; ce qui tient à l'ordinateur (mot de passe MJ, jeton, serveur relié) va dans `internal/reglages`. Journal SQLite en mode DELETE, pas de WAL.
- **Monde unique et persistant** : pas d'état par campagne.
- **Intégrité des liens** : renommer met à jour les `[[Nom]]`, supprimer retire la fiche des autres. Toute fonction touchant noms ou références le préserve, avec un test.
- **Journal** : toute écriture passe par le store, avec son auteur.
- **Données tracker_COF** : `documents` par collection (`internal/store/documents.go`), suivent les rôles. La feuille d'un PJ (`feuilles`) lit son niveau sur la fiche : ne jamais dupliquer un champ de la fiche dans la feuille. Rencontres et profils de combat désignent des monstres du bestiaire de l'univers ; difficulté dans `internal/pack/rencontres.go`.
- **Champ qui change de sens ou disparaît** : augmenter `versionDonnees` (`internal/store/reparer.go`). La reprise se fait seule à l'ouverture, après une sauvegarde automatique : le MJ ne reconvertit jamais ses univers.
- **Fonctionnalités optionnelles** (`fonctionnalites.go` dans `modele`, `store`, `serveur`) : le cœur (PNJ, lieux, factions, objets, lore, événements, campagnes, quêtes, séances, PJ, bestiaire) n'en dépend jamais. Une nouvelle se déclare (clé, défaut, types) et se branche partout : routes dans `fonctionsDeRoute` (coupée : 404), types dans `Types`, outils MCP par `Fonction`, écrans par `actif()` (`schema.js`) et `fonction()` (page des joueurs). Couper ne supprime rien. Tests `serveur` / `mcp` : tout activé (`main_test.go`) ; coupures : `TestFonctionnalites*`.

### Accès et sécurité

- **Écoute sur `127.0.0.1` par défaut.** L'ouverture au réseau reste un choix du MJ (Paramètres ou `-reseau`) : jeton pour l'API, mot de passe MJ pour l'interface. Ces réglages ne se font que sur l'ordinateur du MJ (`surPlace`).
- **Toute nouvelle route est protégée par défaut** : n'ajouter à `ouvert()` que ce que la page de connexion exige. Jamais d'écriture derrière un `GET`.
- **Toute modification de l'API** se reporte dans `docs/API.md` dans le même commit.
- **`/api/univers/gestion`** (`gardeGestion`, bureau seulement) : aucun jeton, même local ; jamais de chemin reçu, une clé désigne un univers connu (`ficheParCle`). Le bureau peut rester sans univers ouvert (`regSansUnivers`, `servirSansUnivers`). Le fichier archivé ou la copie d'un serveur ne s'y atteint que par ces routes (`dansArchives`, `lien.Archive`).
- **`/api/univers` et `/api/claude`** ne répondent qu'à l'ordinateur du MJ. `/api/claude` (bureau seulement) n'écrit que l'entrée `cof-dm` de la config Claude, le reste du fichier gardé.
- **Secrets MJ** : champs `Secret` et relations réservées ne fuitent jamais vers les joueurs (page, comptes joueurs, export Obsidian « joueurs »).
- **Bureau / serveur** : le bureau n'est qu'un éditeur, le mode serveur n'existe que dans l'édition serveur (`edition_serveur.go`). Relié à un serveur, le bureau ne répond plus au réseau local (`Options.Relie`, `msgReseauRelie`, `BureauRelie`). Connexion par nom et mot de passe échangés contre un jeton propre au poste, rendu au départ (`DELETE /api/compte/jeton`) ; jamais de mot de passe gardé.
- **Mode serveur** : derrière un reverse proxy tout vient de `127.0.0.1` → **ne jamais se fier à `local()`**. `X-Forwarded-*` ne se croit que d'un proxy déclaré (`-proxies`, `proxies.go`) : passer par `acces.adresse` et `acces.https`. Accès par `acces.entrer`, droits par `servirComptes` (`mj` : écrire ; `auditeur` : lire, toute route non-`GET` lui est refusée).
- **Administrateur** (`admin.go`, `/api/admin/…`, serveur seulement : le bureau ne sert ni ces routes ni `admin.html`, et n'accepte pas de compte administrateur) : gère le serveur (univers, comptes, rôles) **sans jamais lire le contenu d'un univers**. `Compte.Role` lui renvoie toujours `""` (toute route d'un univers : `403`, sauf `/api/sante`) ; ni rôle, ni jeton d'API ; ses routes ne lisent du store que l'identifiant et le fichier, jamais une fiche ; son passage n'entre pas au journal d'un univers. Test de non-fuite : `TestAdminNeLitAucuneFiche` (toute nouvelle route de lecture s'y ajoute). Il donne `mj` et `auditeur` ; un joueur, il l'**admet** dans un univers (`Compte.Admis`), et c'est le MJ qui l'y joint et lui donne son PJ (`/api/joueurs/comptes`).
- **Second facteur des administrateurs** (`secondfacteur.go`, `webauthn.go`, `comptes/secondfacteur.go`) : le mot de passe seul n'ouvre aucune session d'administrateur. Une session d'enrôlement n'atteint que `ouvertEnEnrolement` (`TestEnrolementFerme` essaie toutes les routes déclarées) ; ce qui donne la main sur un administrateur passe par `confirmer` ; jamais de secret, de code ni de défi au journal ; origine et domaine des clés viennent de `-origine` et `-rp-id`, jamais d'un en-tête. Rien de cela n'est rangé dans un univers.
- **Limites d'un serveur** (`limites.go`, nil sur le bureau) : traitement lourd = `placeLourde`, prise **après** la réception du corps (`recevoirFichier`) ; aucun JSON reçu n'est décodé sans plafond sur le texte (`store.LireExport`). Une sauvegarde d'avant une opération passe par `ranger` sans jamais être effacée ni refusée pour le quota.
- **Abonnement à l'agenda** (`abonnement.go`, `comptes/agenda.go`, serveur seulement) : `GET /agenda/<jeton>.ics` est servie par `Application` avant tout univers, sans session : le jeton (un par compte, chiffré et par empreinte dans `comptes.json`) est sa seule clé et n'ouvre que ce flux. Jamais le jeton dans un journal, ni dans une réponse autre qu'à son titulaire (`TestAbonnementAgenda`) ; même `404` pour toute adresse refusée, `429` au-delà des essais. Flux : joueur, la campagne de son PJ partagé ; MJ, tout l'univers ; auditeur et administrateur, rien. L'administrateur coupe une adresse sans lire d'univers ; le MJ ne la coupe pas.
- **Conflits d'agenda entre univers** (`agenda.go`, `Options.ailleurs`, serveur seulement) : un univers ne reçoit des autres que des créneaux anonymes (début, fin, comptes) ; il n'en montre qu'un conflit `ailleurs` avec les noms qu'il connaît, jamais un nom, une campagne, une heure ou un identifiant de l'autre (`TestAgendaConflitsEntreUnivers`).
- **Multi-univers** : univers visé = en-tête `X-COF-Univers`, sinon cookie, sinon premier univers du compte (un jeton multi-univers doit envoyer l'en-tête, sauf `proprePerso`). Dans `/api/univers`, jamais `a.st` : `a.vise(r)`. Rôle lu dans l'univers visé : `c.Role(s.store.ID())`.
- **MCP** (`internal/mcp`) : chaque outil passe par l'API REST avec un jeton (jamais le store) ; description en français, annotations lecture / destructif, un test ; aucun effacement définitif ; stdout réservé au protocole, traces sur stderr.

### Joueurs

- **Page des joueurs** (`pagejoueurs.go`) : seule partie sans mot de passe à la maison, quand le MJ l'a ouverte. **Liste blanche** `s.libre` (`pageJoueursOuverte()`, `routeLibre()`) : seulement des lectures faites pour les joueurs (jamais notes MJ, fiche du monde ni chiffre d'un combat en cours : `reduire`), avec test de non-fuite (`TestPageJoueursLibre`). Seules écritures : feuille déverrouillée (repos compris, `POST /api/joueur/pj/{id}/repos`), niveau accordé par le MJ (`TestMonteeAccordee*`), jet de dés (un jet caché du MJ ne part jamais : `TestDes*`), proposition de partage du pot commun, que seul le MJ valide (`TestButinJoueurs`), réponse à une séance de ses campagnes (présent, peut-être, absent : `TestReponsesJoueursLibre`), vote à un sondage de dates ouvert de ses campagnes (`TestSondagesJoueursLibre`), ses notifications marquées lues (`TestNotificationsVeilleur`). Sur un serveur, restreintes au PJ du compte (`pjDuCompte`).
- **Comptes `joueur`** (`joueur.go`) : uniquement `joueur.html`, **liste blanche** `routesJoueur` + `routesPageJoueurs`, tout le reste en 403, avec test (`TestServeurJoueur`). Écrit seulement la feuille de son PJ et les champs `Joueur: true` quand le MJ a ouvert l'édition (`edition_joueurs`), et les propositions de partage du pot pour son PJ (`TestButinCompteJoueur`) ; ne jamais marquer `Joueur` un champ `Secret`, une référence ou ce qui pèse sur le jeu (statut, niveau). Filtre `mondeJoueur` : un nouveau genre de champ reste caché tant qu'il n'est pas dans `genresJoueur` ; il sert aussi à l'export Obsidian « joueurs » (`TestExportObsidian`).
- **Montrer à la table** (`montre.go`) : les joueurs ne reçoivent que le titre choisi par le MJ, la légende, le texte remis d'une aide et l'image montrée, servie par `/api/joueur/montre/image` et elle seule ; jamais la fiche ni le fichier (`TestMontrerALaTable`).
- **Agenda des joueurs** (`agenda.go`, `/api/joueur/agenda`) : les séances de ses campagnes seulement (celle du PJ du compte sur un serveur), sans conflit (il citerait une autre campagne), ni note, ni préparation, ni lien `[[Nom]]` (`TestAgendaJoueursLibre`, `TestAgendaCompteJoueur`). Sondages de dates (`sondages.go`, `/api/joueur/sondages`) : les ouverts de ses campagnes, réponses de tous nom par nom, sans conflit, ni « noté par le MJ », ni identifiant de campagne ; vote pour son seul PJ actif dans la campagne (`TestSondagesJoueursLibre`, `TestSondagesCompteJoueur`). Le fichier `.ics` ne porte que le nécessaire, jamais un champ réservé au MJ (`TestAgendaICS`).
- **Aides de jeu** (`aides.go`) : relation réservée `recu` (jamais posée par `POST /api/relations`), jamais `partagee`. Un champ ajouté au type `aide` n'arrive aux joueurs que si `documentJoueur` le prend explicitement.
- **Notifications** (`notifications.go`, `store/notifications.go` ; sondages de dates : `sondages_notifs.go`, par le veilleur, table locale `notif_sondages`) : table locale de l'univers, hors synchronisation ; elles naissent là où l'univers fait foi, jamais sur une copie reliée (`estRelie`), qui lit celles du MJ sur le serveur (`parServeur`). Un joueur ne lit et ne marque que celles de ses PJ (`TestNotificationsCompteJoueur`) ; jamais une note du MJ dans un titre ou un texte.
- **Notifications sur les appareils** (`push.go`, `comptes/appareils.go`, serveur avec `-origine` seulement) : ce qui part chez le relais (Google, Apple, Mozilla) est neutre, par genre (`textesPush`) : jamais un nom, une date, un lieu ni un texte de la cloche (`TestNotificationsAppareils`). Envoi hors de toute requête et de tout univers (`pousseur.boucle`), seulement vers un relais connu (`relaisConnu`) ; rien de 22 h à 8 h (fuseau de l'univers). Adresse et clés d'un appareil ne reviennent à personne, ni au titulaire ni à l'administrateur ; clés VAPID du serveur dans ses réglages, jamais dans un univers.
- **Les joueurs n'agissent jamais sur un combat.**

### Combat

- Combats dans `documents` (collection `combats`). Toute action passe par `POST /api/combats/{id}/actions` ; le WebSocket `…/direct` ne fait que recevoir (vérifie `Origin`), jamais appliquer.
- **Combat et dés en direct** (`direct.go`) : copie reliée et connectée, le combat tourne sur le serveur et le bureau y relaie routes et suivi, avec le jeton du poste. Connexion perdue : `503`, rien ne continue en local, reprise seule. Lancé hors connexion : reste local, part une fois terminé.
- **Verrous de l'application** (`fermeture.go`) : `a.mu` quelques instructions seulement, jamais pendant une requête, une lecture du réseau, une sauvegarde ou une ouverture de base. `a.gestion` sérialise les opérations sur les univers et se prend avant `a.mu`. Une requête est comptée dans son univers (`requetes`), et une fermeture l'attend sans verrou (`suspendre`) ; ce qui lit une base hors d'une requête servie se compte aussi. Une route servie par un `Serveur` ne prend jamais `a.gestion`.
- Un WebSocket n'est pas compté (`servirSuivi`) : une fermeture l'attendrait sans fin. Fermer un univers coupe ses écrans (`Serveur.Fermer`). Tout WebSocket revoit ses droits par `surveiller` (`suivi.go`), PJ d'un joueur compris : un nouveau WebSocket s'y branche aussi, avec un test.
- La fiche d'un combattant est lue par le serveur (`ficheCombat`), jamais fournie par l'écran. PV et chance des PJ reportés sur la feuille hors journal (qui note début et fin).
- Écran (`views/combat.js`, `combat.css`) : styles sous `.combat`, adaptation par requêtes de conteneur sur `.combat-hote` (jamais la taille de la fenêtre), aucune valeur du jeu écrite : tout vient de `GET /api/pack`, et il reste utilisable sans.

### Synchronisation et versions

- Tout nouvel objet ou champ rangé dans l'univers passe par `aplatir` et `appliquer` (avec un test), sinon il ne voyage pas ; ce qui tient à un seul côté (réglage local, combat en cours) n'y entre pas. Identifiants par `prochainID`, jamais l'auto-incrément.
- **`VersionModele`** augmente à chaque changement de ce que l'échange transporte (type, champ, options, relation, fonctionnalité, réglage synchronisé, collection, forme d'une feuille ou des règles, hausse de `versionDonnees`) — `TestVersionModele` le vérifie. **`VersionProtocole`** quand la forme de l'échange change. Ces numéros, pas la version de l'application, décident de l'échange.

## Avant de rendre un lot

1. `gofmt -l .`, `go vet` et `go test` passent avec les tags ci-dessus.
2. Écrans touchés vérifiés dans Chrome (CDP) à 1300 et 390 px, sans erreur de console.
3. `docs/API.md` et `SUIVI.md` à jour.
4. Rien de local committé : ni `.db`, `.cofdm`, `.log`, ni médias réels, ni `donnees/`. Le dépôt et l'image Docker sont publics : aucune donnée du MJ (univers, règles, bestiaire), ni rien de son installation (machine, chemins, fichiers, sauvegardes) dans un fichier suivi ; tout cela va dans `LOCAL.md`.

## Git et publication

- Une branche et une PR vers `main` par lot (workflow *Tests* sur chaque PR). **Ne pas fusionner avant l'essai du MJ.**
- Une branche fusionnée est supprimée d'office sur GitHub. PR empilées : avant de fusionner celle du dessous, reporter celle du dessus sur `main` : `gh api -X PATCH repos/Tchyze/COF_DM/pulls/<n> -f base=main` (`gh pr edit --base` échoue).
- Faire essayer : `gh workflow run release.yml --ref <branche> -f canal=test`. Toute publication attend l'approbation du MJ sur GitHub (environnement `publication`) ; ne jamais approuver à sa place.
- Version stable : tag `vX.Y.Z` (trois nombres, rien d'autre), **jamais sans demande explicite** ; notes de version commençant par « Nouveautés » en français.
- Image Docker : le job `docker` de *Release* la construit et l'essaie à chaque passage, et ne l'envoie sur Docker Hub (`X.Y.Z` et `latest`) que pour un tag stable. Secrets `DOCKERHUB_USERNAME`, `DOCKERHUB_TOKEN`, rangés dans l'environnement `publication` seulement ; image `tchyze/cof-dm` (`<DOCKERHUB_USERNAME>/cof-dm`, ou variable `DOCKERHUB_IMAGE`). Sur une branche, le job ne voit pas ces secrets : un jeton périmé ne se découvre qu'à l'envoi d'une version stable (le job échoue ; republier ensuite). Republier une version stable déjà publiée : `gh workflow run release.yml -f docker=X.Y.Z` (image reconstruite depuis le tag ; `latest` seulement si c'est la plus récente).
- `SUIVI.md` seul : commit direct sur `main`, sans PR.
