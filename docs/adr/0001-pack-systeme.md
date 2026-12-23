# ADR 0001 — Pack système : ouvrir COF DM à d'autres jeux

- **Statut** : accepté par le MJ le 22 décembre 2026, avec les cinq recommandations de la fin.
- **Portée** : format des règles, feuille de personnage, moteur de jet, combat, bestiaire. Le cœur (fiches du monde, relations, agenda, joueurs, synchronisation) ne change pas.
- **Chiffres** : toutes les valeurs, clés et noms des exemples sont **inventés**. Ils montrent une mécanique, pas les règles d'un livre.

## Contexte

Les données de COF sont déjà hors du code (`cof-dm-regles`, `cof-dm-reference`), mais sa **structure** y est écrite en dur :

| Ce qui est figé | Où |
|---|---|
| Six caractéristiques, table des modificateurs | `internal/fiches/fiches.go` (`Carac`, `Modificateur`), et des copies de la liste dans `regles`, `reference`, `modele/effets.go`, `modele/valider.go` et sept fichiers du frontend |
| DEF, initiative, attaque, DM | `fiches/feuille.go` (`calculer`, `Deriver`, `degats`) |
| PV, PM, PC, PR, RD : un champ chacun | `Feuille`, `Combattant`, `viePJ` (`serveur/table.go`), `modele.CiblesBonus` |
| Trois types d'attaque (C, D, M) | `fiches`, `combat`, `feuille.js`, `combat.js` |
| d20 + bonus contre DEF, critique, chance | `combat/combat.go` (`attaquer`, `resoudre`, `chance`, `jet`) |
| Actions A, M, L d'un tour | `combat/actions.go` |
| Profil, peuple, voie et rangs | `internal/reference`, trois collections, `fiches/niveaux.go` |
| Créateur de monstre (taille, archétype, boss, voies) | `regles.Calculer` |

## Décision

1. **Un pack par univers**, un seul fichier JSON (`"format": "cof-dm-pack"`), remplace `cof-dm-regles`, `cof-dm-reference` et `FormatAncien`. Pas de lecture des anciens formats.
2. **Les formules sont du texte** dans le pack, dans un sous-langage restreint d'`expr-lang/expr`. La bibliothèque ne sert qu'à l'**analyse** ; le calcul est en Go (`internal/formules`), car sa machine virtuelle laisse déborder les entiers en silence et n'arrête pas une division par zéro intermédiaire (décision du MJ, 22 décembre 2026).
3. **Un seul moteur de jet**, paramétré par le pack (dés, explosion, dés gardés, valeur d'un dé, sens de comparaison, paliers). Ni moteur par jeu, ni moteur par famille : « d20 + mod » et « d100 sous la valeur » sont deux réglages du même pipeline.
4. **Les valeurs sont des tables clé → nombre** (caractéristiques, ressources, compétences, valeurs dérivées), plus des champs Go.
5. **Mode libre = pas de pack**, sans réglage rangé. Le cœur et les dés marchent, sans feuille chiffrée ; le combat reste possible, minimal, par le mini-pack embarqué (décisions du MJ, lots 3 et 4).

## Le pack

Toutes les sections sont facultatives, sauf `format`, `version`, `cle` et `titre`. Une clé suit `^[a-z][a-z0-9_]{0,39}$`.

```jsonc
{
  "format": "cof-dm-pack", "version": 1,
  "cle": "brumes",               // identité stable du système
  "titre": "Brumes (exemple inventé)",
  "revision": "3",

  // Mots du jeu : noms des champs de la fiche PJ (peuple, profil, niveau). "" masque le champ, dont
  // la donnée reste.
  "termes": {"origine": "Lignée", "metier": "Voie d'arme", "niveau": "Palier"},

  "caracteristiques": [
    {"cle": "vigueur", "nom": "Vigueur", "abrege": "VIG", "min": 2, "max": 24, "defaut": 12,
     "mod": "div(valeur - 12, 3)"}          // facultatif ; « valeur » : celle de la caractéristique
  ],

  // Jauges : actuel et maximum. Le maximum est saisi, ou calculé si « max » est donné.
  "ressources": [
    {"cle": "vie", "nom": "Vie", "abrege": "PV", "role": "vie", "max_saisi": true, "defaut": 1},
    {"cle": "sang_froid", "nom": "Sang-froid", "max": "carac.volonte * 4", "depart": "max"},
    {"cle": "veine", "nom": "Veine", "max_saisi": true, "defaut": 3}
  ],
  // « role » : vie. Seul rôle que le code connaît : PV de l'afficheur, mise hors de combat, récap.

  "competences": [
    {"cle": "guet", "nom": "Guet", "carac": "acuite", "base": "carac.acuite * 2",
     "saisie": "points"}                   // points | coche | aucune : ce que le joueur remplit
  ],
  "competences_libres": true,              // en ajouter sur une feuille

  // Autres saisies de la feuille : nombre, texte, choix, dé, coche.
  "champs": [
    {"cle": "de_vie", "nom": "Dé de vie", "genre": "de", "options": ["d6", "d9"]},
    {"cle": "carac_magie", "nom": "Magie", "genre": "carac", "vide": "sans magie"},
    {"cle": "resistance", "nom": "Résistance", "genre": "nombre", "defaut": 0,
     "min": 0, "max": 30}                  // facultatifs, genre « nombre » seulement
  ],

  // Valeurs calculées. À chacune s'ajoutent d'office son « divers » saisi et ses bonus.
  "derivees": [
    {"cle": "defense", "nom": "Défense", "abrege": "DEF", "formule": "11 + mod.agilite", "divers": true},
    {"cle": "att_contact", "nom": "Contact", "formule": "niveau + mod.vigueur", "divers": true},
    {"cle": "att_magie", "nom": "Magie", "si": "champ.carac_magie != ''",
     "formule": "niveau + mod_de(champ.carac_magie)"}
  ],

  // Groupes de cibles : un seul bonus change plusieurs valeurs (« groupe.<clé> »).
  "groupes": [{"cle": "attaques", "nom": "Attaques", "cibles": ["v.att_contact", "v.att_magie"]}],

  // Types d'attaque : remplacent C, D et M.
  "attaques": [
    {"cle": "contact", "nom": "Contact", "jet": "attaque", "bonus": "v.att_contact",
     "degats_plus": "mod.vigueur", "contre": "cible.v.defense"}
  ],

  "jets": [ /* voir « Le moteur de jet » */ ],

  // Parcours : profils et voies, classes, carrières, occupations.
  "parcours": {
    "types": [
      {"cle": "voie", "nom": "Voie", "pluriel": "Voies", "rang_max": 4, "plusieurs": true,
       "affichage": "grille"},             // grille | liste | texte
      {"cle": "metier", "nom": "Métier", "champ_pj": "metier", "plusieurs": false}
      // "origine": true : la clé du type est une origine des voies d'une feuille
    ],
    "elements": [
      {"type": "voie", "ref": "brumes-guet", "nom": "Voie du guetteur", "liens": ["metier:veilleur"],
       "rangs": [{"nom": "Œil ouvert", "texte": "…", "bonus": [{"cible": "v.defense", "valeur": "1 + rang"}],
                  "action": {}, "utilisations": {"fois": 1, "par": "jour"}}]}
    ]
  },

  "progression": {                          // absente : saisie libre
    "niveau_max": 9,
    "gains": [{"cible": "ressource.vie.max", "formule": "de_saisi + mod.vigueur", "de": "champ.de_vie", "min": 1}],
    "points": 2, "cout_rang": "rang <= 2 ? 1 : 2", "rang_permis": "rang <= niveau", "report": true,
    "etapes": [{"cle": "don", "nom": "Un don", "niveaux": [4, 8]}]
  },

  "repos": [{"cle": "halte", "nom": "Halte", "cout": {"veine": "1"}, "rend": {"vie": "de_lance + niveau"},
             "de": "champ.de_vie", "nouveau_jour": false}],

  // Mise en page : colonnes de blocs. Le frontend n'a qu'un rendu par genre de bloc.
  "feuille": {"pages": [{"titre": "Personnage", "colonnes": [
    [{"bloc": "caracteristiques"}, {"bloc": "ressources", "cles": ["vie", "veine"]}],
    [{"bloc": "derivees"}, {"bloc": "attaques"}, {"bloc": "competences"}],
    [{"bloc": "parcours", "type": "voie"}, {"bloc": "inventaire"}, {"bloc": "texte", "champ": "langues"}]
  ]}], "masques": [{"bloc": "niveaux"}]},   // ni placé ni masqué : affiché à la fin
  "emplacements": [], "monnaies": [{"cle": "ecu", "nom": "Écu", "vaut": 1}],
  "textes": {},                             // textes d'aide de la feuille
  "listes": {"profils_pnj": []},            // choix en plus sur les fiches : peuples_pnj, profils_pnj

  "combat": {
    "initiative": "v.initiative", "egalite": ["camp", "carac.acuite"],
    "budget": [["limitee"], ["mouvement", "attaque"], ["mouvement", "mouvement"]], // absent : libre
    "reduction": "max(0, degats - cible.champ.resistance)",
    "test": {"jet": "sous20"},              // test de caractéristique ; "superieure": une variante
    "ressources": ["veine", "sang_froid"],  // suivies en combat, en plus de la vie ; absent : toutes
    "afficheur": ["sang_froid"],            // montrées à la table ; absent : la vie seule
    "etats": [{"cle": "sonne", "nom": "Sonné", "bonus": [{"cible": "v.defense", "valeur": "-3"}],
               "jets": {"attaque": {"modificateur": "-2", "faces_max": 12}}, "bloque": false, "fin": "tour"}]
  },

  "creatures": {                            // bestiaire et créateur, voir « Les créatures »
    "champs": ["vigueur", "vie", "defense"], // valeurs d'une créature
    "tailles": [{"cle": "moyenne", "nom": "Moyenne"}], "categories": [], "archetypes": [],
    "modeles": [{"cle": "rodeur", "taille": "moyenne", "valeurs": {"vie": 14, "defense": 13}, "degats": "1d6", "puissance": 1}],
    "groupes": [{"cle": "rang_chef", "exclusif": true, "puissance": "rang * 0.5"}],
    "ajouts": [{"cle": "chef", "nom": "Chef", "groupe": "rang_chef", "rang_max": 3,
                "bonus": [{"cible": "ressource.vie.max", "valeur": "rang * 8"}]}]
  },
  "rencontre": { /* points, conditions, verdicts, alertes : forme actuelle de regles.Rencontres */ }
}
```

Le bestiaire lui-même (les créatures) garde son import séparé. Le pack n'en porte que les tables et la forme.

Précisions de schéma : un champ de genre `carac` restreint ses choix par `options` ; `progression` et `repos` ont une `aide` ; un élément porte aussi `etiquette`, `description`, `champs` (valeurs qu'il pose sur des champs de la feuille), `modificateurs`, `infos` (`{nom, texte}` : prérequis, équipement…), `livre`, `page` ; un rang, `limitee`, `sort`, `effet` ; un état, `description`, `critique_automatique`, `une_action`, `action`.

- **Attaque `contre`** : la valeur de la cible que vise l'attaque ; son jet la lit sous le nom `defense`. Obligatoire dès qu'il y a une section `combat` et que le jet lit `defense`.
- **`combat.test`** : son jet a un seuil, et lit `valeur` (la caractéristique), `bonus` (son modificateur, ou sa valeur sans modificateur), `divers` et `difficulte`.
- **`combat.ressources`** : une liste vide veut dire aucune. La vie y est toujours, et ne s'y écrit pas.
- **Sans pack** : le combat se joue avec `internal/pack/minimal.json`, un pack embarqué, lu et validé comme les autres.

- **Coût des rangs** : `cout_rang` et `rang_permis` lisent aussi `origine` (texte), l'origine de la voie sur la feuille.
- **Gain par métier** : le métier pose un champ (`"champs": {"gain_mana": 2}`), le gain le lit (`"formule": "champ.gain_mana"`).
- **Bonus** : aucun ne lit une valeur calculée. Sur une caractéristique, il lit `niveau`, `rang` et `mod.x` au sens du modificateur **de base, sans effet** (la première passe de la feuille) ; sur un champ nombre, les caractéristiques mais aucun autre champ nombre. Aucun cycle possible.
- **Réimport** : un élément gardé que le nouveau pack n'accepte plus bloque l'import, qui les cite tous ; rien n'est modifié.

- **Groupes** : `cibles` ne prend que des valeurs dérivées (`v.x`) ou des compétences (`comp.x`), 40 au plus, sans doublon. Un bonus sur `groupe.<clé>` s'ajoute à chacune, avec une seule ligne de détail.
- **Compétence `saisie`** : `points` (défaut : les points saisis s'ajoutent), `coche` (la `base` lit `saisie`, 1 si la case est cochée), `aucune`.
- **Champ `min` / `max`** : bornes de la saisie et du `defaut` d'un champ `nombre`.

- **Mise en page** (`feuille`) : elle ne vaut que pour la lecture. Blocs à clés : `caracteristiques`, `ressources`, `derivees`, `attaques`, `competences`, `champs` (`cles` : lesquelles, et dans quel ordre ; absent : toutes). `parcours` demande un `type`, `texte` un `champ`. Blocs que le code remplit, une seule fois chacun : `inventaire`, `monnaies`, `identite`, `capacites`, `effets`, `utilisations`, `niveaux`, `repos`, `notes`. `titre` renomme un bloc. Plusieurs pages : des onglets. Ce qui n'est ni placé ni nommé dans `masques` (mêmes blocs, `cles` comprises) s'affiche à la fin, clé par clé ; ce qui est placé nommément l'emporte sur un masque, un bloc sans `cles` laisse les clés masquées. Un bloc masqué qui contient des données est signalé au MJ. Ce qui est réservé au MJ reste filtré par le code, quoi que dise le pack.
- **Monnaies** : `monnaies` est validé mais pas encore lu ; la bourse et le pot commun ne connaissent que `po`, `pa`, `pc`. Pour les ouvrir **sans conversion** : la bourse rangée est déjà un objet JSON clé → nombre ; il suffit de remplacer les trois champs Go par une table, en gardant ces trois clés par défaut sans pack. Un pack qui veut reprendre les bourses existantes déclare `po`, `pa`, `pc` ; une clé qu'il ne déclare pas est gardée et signalée, comme toute clé inconnue. `VersionModele` augmente, pas `versionDonnees`.

### Les créatures

Un **modèle** donne les valeurs de départ (`valeurs`, `degats`, `puissance`, `superieures`) ; sans `archetype`, il est le seul de sa `taille`. Des **ajouts** par rangs les modifient, réunis en **groupes** appliqués dans l'ordre :

| Partie | Clés |
|---|---|
| `groupes[]` | `exclusif` (un seul à la fois ; inconnu : le premier), `rang_max`, `puissance` (formule de `rang`, `puissance` du modèle, `rangs.<groupe>`), `detail` (valeurs citées), `capacites` |
| `ajouts[]` | `groupe`, `rang_max`, `puissance`, `bonus` (formules de `rang` ; cible `degats` : ajout aux dégâts), `des_degats` `{nombre, faces}`, `tables` `{cible, valeurs par rang, cumul: somme ou max, resume}`, `superieures`, `superieures_choix`, `capacites`, `page`, `remarque` |
| `options[]` | case à cocher : `puissance`, `texte` ajouté aux capacités |
| `alertes[]` | `{si, texte}` ; noms : `puissance`, `rangs.<groupe>`, `nombre.<groupe>` |
| `detail[]` | valeurs de la ligne de détail du modèle `{cible, nom, signe}` |
| Pour l'écran | `armes` `{cle, nom, de}`, `tailles_sans_arme`, `mots_cles`, `textes` |

`pack.CalculerCreature` redonne à l'identique, détail et alertes compris, les sorties figées de l'ancien créateur (`internal/pack/testdata/reference/`).

## Les formules

**Contexte**, le même partout ; un nom inconnu est refusé à l'import :

| Nom | Sens |
|---|---|
| `niveau`, `rang` | niveau du PJ ; rang atteint dans le parcours |
| `origine` | dans `cout_rang` et `rang_permis` seulement |
| `carac.x`, `mod.x`, `comp.x`, `v.x`, `champ.x` | caractéristique, son modificateur, compétence, valeur dérivée, saisie |
| `ressource.x.actuel`, `ressource.x.max` | jauge |
| `att.…`, `cible.…` | en combat, le même contexte pour chaque combattant |
| `total`, `brut`, `nat`, `faces`, `de`, `seuil`, `marge`, `reussi`, `divers` | dans un jet seulement |
| `min`, `max`, `abs`, `div` (arrondi vers le bas), `ceil`, `mod_de`, `combien` | seules fonctions |

**Bac à sable.** Relevé dans la source de la version 1.18.2 : `MaxNodes` (10 000 par défaut), imbrication limitée à 10 000, budget mémoire de la machine virtuelle ; **aucune limite de temps** ni annulation dans sa boucle. On ne s'appuie donc pas sur un délai, mais sur un coût borné par construction :

- `DisableAllBuiltins`, puis nos seules fonctions ; 300 caractères, 100 nœuds et 20 parenthèses imbriquées au plus par formule, chaque dépassement ayant son message ;
- **liste blanche des nœuds** de l'arbre : nombres, chaînes, booléens, noms, accès à un champ, opérateurs unaires et binaires, condition, appel de nos fonctions. Ni boucle, ni prédicat, ni tableau, ni `let`. Opérateurs permis : `+ - * /`, comparaisons, `&& || !`. Pas de `**`, `..`, `matches`, ni concaténation ;
- sans boucle, une formule s'évalue en un temps proportionnel à sa taille. S'y ajoutent des plafonds par pack : 2 000 formules, 8 Mo, 200 clés par section, `niveau_max` à 100, et pour les textes 4 Mo en tout (éléments compris, en UTF-8), dont 512 Ko hors des éléments, cette part repartant avec chaque feuille ;
- un pack reçu avec un caractère invisible ou qui renverse le sens d'écriture est refusé (accents, emojis, retours à la ligne permis) ; `constructor`, `prototype` et `__proto__` ne sont pas des clés. Un pack déjà rangé, synchronisé ou restauré passe par les mêmes limites, mais ses caractères invisibles sont retirés au lieu de tout bloquer (`LireRange`) ;
- résultat ramené à un entier (arrondi vers le bas ; seule la `puissance` d'une créature garde ses décimales), refusé hors de ±1 000 000, non fini, ou en cas de division par zéro ;
- tout est **compilé à l'import**, une erreur citant le chemin (`derivees.2.formule`). Les dépendances entre valeurs forment un graphe : un cycle est refusé, l'ordre de calcul en découle ;
- sur un serveur, la compilation prend une `placeLourde` après réception du corps ; les programmes compilés sont gardés par univers.

Le lot 1 doit le prouver : fuzz de l'analyse et de l'évaluation, formules hostiles, mesure du pire pack permis. **Mesuré au lot 1** : 2 000 formules de 300 caractères compilées en 0,16 s au plus, 1,33 µs pour la pire évaluation, aucun échec en 20 s de fuzz.

**Le frontend n'évalue rien.** Le serveur renvoie chaque valeur avec son détail (termes, bonus, origine). C'est lui qui donne l'affichage « A + b », que `feuille.js` reconstitue aujourd'hui en sachant que la DEF dépend de la DEX.

## Le moteur de jet

Un paquet, `internal/jets`, et **un seul pipeline** :

> lancer → relancer → exploser → garder → **valoir** (ce que compte chaque dé) → sommer → ajouter le modificateur → comparer au seuil → classer en palier

| Paramètre | Rôle | Défaut |
|---|---|---|
| `des[]` : `nombre`, `faces` | groupes de dés ; formules, donc réserve variable et dés mêlés | obligatoire |
| `des[].relance`, `des[].explose` | `{"si", "mode", "max"}`. Mode `cumule` : s'ajoute au même dé ; `ajoute` : un dé de plus dans la réserve. 20 au plus | aucun |
| `des[].garder`, `garder` | `{"quoi": "haut" ou "bas", "nombre"}`, par groupe, puis sur l'ensemble | tous |
| `des[].dizaines` | d100 seulement : dizaines lancées en plus, on garde la plus haute ou la plus basse avec la même unité | aucune |
| `vaut` | ce que compte un dé gardé. `de` : une somme ; une condition : un décompte de réussites | `de` |
| `modificateur` | ajouté au total | 0 |
| `seuil`, `sens` | ce qu'il faut atteindre ; `au_moins` ou `au_plus`. Sans seuil, seuls les paliers jugent | aucun, `au_moins` |
| `marge` | écart, positif en cas de réussite | selon `sens` |
| `paliers[]` | dans l'ordre, **le premier vrai l'emporte** : `si`, `reussite`, `rang`, `degats` | réussite / échec |
| `opposition` | second jet, comparaison dans l'ordre (`rang`, puis `marge`), qui gagne à égalité | aucune |
| `variantes` | réglages nommés (avantage, dé réduit, caractéristique supérieure) choisis par le MJ, un état ou la fiche | aucune |
| `depenses` | après le jet : payer une ressource pour ajouter, relancer ou changer de palier | aucune |
| `saisie` | ce que le MJ tape avec de vrais dés : `garde`, `total`, `valeur` (nombre de réussites) ou `chaque` | `garde` |

`nat` est le premier dé gardé, `faces` son nombre de faces, `combien(n)` le nombre de dés gardés qui montrent `n`. Un `palier.degats` donne `{"facteur": 2, "sur": "total" | "des" | "max"}`.

**Précisions du lot 3** (`internal/jets`) :

- `nat` et `combien` lisent ce que le dé **montre**, sans ses explosions cumulées. Un dé ajouté peut lui-même se relancer ou exploser ; `max` borne les dés ajoutés d'un groupe, ou les relances d'un même dé.
- Plusieurs variantes s'appliquent dans l'ordre, chacune remplaçant les parties qu'elle donne. Un état peut en plus réduire les faces (`faces_max`).
- Saisie `garde` : les dés gardés, dans l'ordre des groupes ; `chaque` : tous les dés dans l'ordre où ils sont lancés, relances comprises.
- Dans `depenses[].si`, `reussi` est le **verdict** du jet, pas la seule comparaison au seuil. Chaque dépense sert une fois par jet, et le seuil reste celui du jet.
- Une dépense `ajouter` est refusée par le code quand l'échec ne tient qu'aux dés : ni son palier ni ceux d'avant ne lisent `total`, `marge` ou `reussi` (décision du MJ).
- Des dizaines en plus sont refusées au lancer jusqu'au lot 5.

### Couverture vérifiée

Chaque bloc est un jet complet. Les cas sous chaque bloc sont rejoués par `TestCasDeLADR` (`internal/jets`), qui lit ces blocs dans ce document même.

**1. d20 + modificateur, contre une difficulté**

```json
{"cle": "attaque", "des": [{"nombre": "1", "faces": "20"}],
 "modificateur": "bonus + divers", "seuil": "defense", "sens": "au_moins",
 "paliers": [
   {"cle": "maladresse", "si": "nat == 2", "reussite": false, "rang": 0},
   {"cle": "critique", "si": "faces == 20 && nat >= crit", "reussite": true, "rang": 2, "degats": {"facteur": 3, "sur": "total"}},
   {"cle": "touche", "si": "reussi", "reussite": true, "rang": 1},
   {"cle": "rate", "si": "true", "reussite": false, "rang": 0}],
 "variantes": [{"cle": "avantage", "des": [{"nombre": "2", "faces": "20", "garder": {"quoi": "haut", "nombre": "1"}}]}]}
```

<!-- cas:attaque
{"ctx":{"bonus":5,"defense":15,"crit":19,"divers":0},"des":[[10]],"total":15,"palier":"touche"}
{"ctx":{"bonus":5,"defense":15,"crit":19,"divers":0},"des":[[9]],"total":14,"palier":"rate"}
{"ctx":{"bonus":50,"defense":15,"crit":19,"divers":0},"des":[[2]],"total":52,"palier":"maladresse"}
{"ctx":{"bonus":0,"defense":99,"crit":19,"divers":0},"des":[[19]],"total":19,"palier":"critique"}
{"variante":"avantage","ctx":{"bonus":1,"defense":15,"crit":19,"divers":0},"des":[[4,14]],"total":15,"palier":"touche"}
-->
Cas : égalité, juste en dessous, échec naturel malgré un gros bonus, critique malgré la défense, avantage. L'ordre des paliers remplace l'ordre des `case` de `resoudre`, et `faces` garde la règle « pas de critique avec un dé réduit ».

**2a. d20 sous la valeur**

```json
{"cle": "sous20", "des": [{"nombre": "1", "faces": "20"}],
 "seuil": "valeur + divers", "sens": "au_plus",
 "paliers": [
   {"cle": "eclat", "si": "nat <= 2", "reussite": true, "rang": 2},
   {"cle": "reussite", "si": "reussi", "reussite": true, "rang": 1},
   {"cle": "echec", "si": "true", "reussite": false, "rang": 0}]}
```

<!-- cas:sous20
{"ctx":{"valeur":12,"divers":0},"des":[[12]],"total":12,"marge":0,"palier":"reussite"}
{"ctx":{"valeur":12,"divers":-3},"des":[[10]],"total":10,"marge":-1,"palier":"echec"}
{"ctx":{"valeur":1,"divers":0},"des":[[2]],"total":2,"palier":"eclat"}
-->
**2b. d100 sous la valeur, à degrés**

```json
{"cle": "sous100", "des": [{"nombre": "1", "faces": "100", "dizaines": {"plus": "bonus_des", "garder": "bas"}}],
 "seuil": "valeur", "sens": "au_plus",
 "marge": "div(seuil, 10) - div(total, 10)",
 "paliers": [
   {"cle": "desastre", "si": "nat >= 98", "reussite": false, "rang": 0},
   {"cle": "exceptionnelle", "si": "total <= div(seuil, 4)", "reussite": true, "rang": 3},
   {"cle": "nette", "si": "total <= div(seuil, 3)", "reussite": true, "rang": 2},
   {"cle": "reussite", "si": "reussi", "reussite": true, "rang": 1},
   {"cle": "echec", "si": "true", "reussite": false, "rang": 0}],
 "opposition": {"jet": "sous100", "compare": ["rang", "marge"], "egalite": "defenseur"}}
```

<!-- cas:sous100
{"ctx":{"valeur":60,"bonus_des":0},"des":[[60]],"total":60,"marge":0,"palier":"reussite"}
{"ctx":{"valeur":60,"bonus_des":0},"des":[[20]],"total":20,"marge":4,"palier":"nette"}
{"ctx":{"valeur":60,"bonus_des":0},"des":[[15]],"total":15,"palier":"exceptionnelle"}
{"ctx":{"valeur":60,"bonus_des":0},"des":[[61]],"total":61,"marge":0,"palier":"echec"}
{"ctx":{"valeur":99,"bonus_des":0},"des":[[98]],"total":98,"palier":"desastre"}
{"ctx":{"valeur":60,"bonus_des":1},"des":[[74]],"dizaines":[2],"total":24,"palier":"reussite"}
-->
Les **deux façons de compter les degrés** passent : par fraction du seuil (des paliers), par écart des dizaines (`marge`). Les dizaines en plus ne se ramènent pas à « garder le plus bas de 2d100 », car l'unité est commune : d'où un paramètre à part. Une localisation lue sur les chiffres inversés s'écrit `(total - div(total, 10) * 10) * 10 + div(total, 10)`.

**3. Réserve de dés, avec explosion**

```json
{"cle": "reserve", "des": [{"nombre": "carac + comp", "faces": "10", "explose": {"si": "de == 10", "mode": "ajoute", "max": 20}}],
 "vaut": "de >= 7 ? 1 : 0", "seuil": "difficulte", "sens": "au_moins", "saisie": "valeur",
 "paliers": [
   {"cle": "drame", "si": "total == 0 && combien(1) > 0", "reussite": false, "rang": 0},
   {"cle": "brillante", "si": "marge >= 3", "reussite": true, "rang": 2},
   {"cle": "reussite", "si": "reussi", "reussite": true, "rang": 1},
   {"cle": "echec", "si": "true", "reussite": false, "rang": 0}]}
```

<!-- cas:reserve
{"ctx":{"carac":3,"comp":2,"difficulte":2},"des":[[10,7,3,1,6]],"suite":[8],"total":3,"marge":1,"palier":"reussite"}
{"ctx":{"carac":2,"comp":1,"difficulte":1},"des":[[1,4,6]],"total":0,"palier":"drame"}
{"ctx":{"carac":2,"comp":1,"difficulte":1},"des":[[2,4,6]],"total":0,"palier":"echec"}
{"ctx":{"carac":2,"comp":0,"difficulte":1},"des":[[10,10]],"suite":[10,9,2],"total":4,"marge":3,"palier":"brillante"}
-->
Un dé qui compte double ou qui retire une réussite reste dans `vaut` : `de == 10 ? 2 : (de >= 7 ? 1 : (de == 1 ? -1 : 0))`.

**4. 2d6 à paliers, sans difficulté**

```json
{"cle": "action", "des": [{"nombre": "2", "faces": "6"}], "modificateur": "carac + divers",
 "paliers": [
   {"cle": "franche", "si": "total >= 11", "reussite": true, "rang": 2},
   {"cle": "partielle", "si": "total >= 8", "reussite": true, "rang": 1},
   {"cle": "echec", "si": "true", "reussite": false, "rang": 0}]}
```

<!-- cas:action
{"ctx":{"carac":1,"divers":0},"des":[[4,6]],"total":11,"palier":"franche"}
{"ctx":{"carac":1,"divers":0},"des":[[4,3]],"total":8,"palier":"partielle"}
{"ctx":{"carac":-1,"divers":0},"des":[[5,3]],"total":7,"palier":"echec"}
-->
Pas de `seuil`, donc ni `marge` ni `reussi` : un palier qui les emploie est refusé à l'import.

| Famille | Dé | Sens | Paliers | Réserve | Explosion |
|---|---|---|---|---|---|
| d20 + mod | ✔ | `au_moins` | ordonnés, dé naturel | avantage : 2 gardés 1 | — |
| d20 sous la valeur | ✔ | `au_plus` | dé naturel | — | — |
| d100 sous la valeur | ✔ + dizaines | `au_plus` | fractions du seuil ou `marge` | — | — |
| Réserve | nombre calculé | `au_moins` sur les réussites | `marge`, `combien` | ✔ `vaut` | ✔ `ajoute` |
| 2d6 à paliers | ✔ | sans seuil | bornes du total | — | — |

**Hors du schéma**, assumé : dés à symboles (faces non numériques, deux axes de résultat), tirage de cartes, tables croisées à deux entrées, jets étalés sur plusieurs lancers. Rien n'est prévu d'avance pour eux.

## Où vit quoi

| Dans le pack | Dans le code |
|---|---|
| Caractéristiques, ressources, compétences, valeurs dérivées, bornes, formules | Évaluateur, graphe de dépendances, empilement des bonus et des « divers » |
| Paramètres des jets, paliers, variantes, dépenses | Pipeline de jet, tirage, saisie de vrais dés, journal des dés |
| Types et contenu des parcours, progression, repos | Montée accordée par le MJ, un niveau à la fois, annulation, historique |
| États, budget d'actions, initiative, réduction des dégâts | Déroulement du combat, annulation, direct, récap, effets temporaires et durées |
| Ordre et contenu des blocs de la feuille | Un rendu par genre de bloc, verrou, **ce qui est réservé au MJ** |
| Tables du créateur, points de rencontre | Validation des créatures, calcul d'une rencontre |

**La confidentialité ne dépend jamais du pack** : notes du MJ, chiffres des adversaires et jets cachés restent filtrés par le code. Un champ peut être *ajouté* aux secrets (`"mj": true`), jamais en être retiré. Ce qui en dépend l'est aussi (valeur dérivée, compétence, bonus, texte rangé), comme tout ce que le pack ne déclare pas ; le total d'une ressource, d'une attaque, ou d'une valeur visible qui reçoit un bonus tiré d'un champ réservé se montre, sans formule, montant ni détail. **Un champ vraiment secret ne doit donc entrer dans aucune valeur visible** (dérivée, compétence, ressource, attaque, ni bonus sur l'une d'elles) : le joueur qui connaît le reste du calcul le déduirait du total. Un dé que le joueur lance (`de` d'un repos ou d'un gain) ne peut pas être un champ `mj` : le pack est refusé. Un pack est une donnée non sûre : ses textes sont échappés, aucun HTML.

**Rangement.** Le pack sans `parcours.elements` va dans `meta` (`pack`). Les éléments restent des documents un par un (collection `parcours`, champ `type`), donc modifiables et synchronisés un par un. Exporter réassemble un fichier complet. Réimporter met à jour par `ref` et garde les éléments maison. Changer de système (`cle` différente) est refusé tant qu'il existe des feuilles, des monstres ou un combat en cours, sauf confirmation explicite.

**Feuille rangée** : `carac`, `ressources` (`{"actuel", "max"}`), `competences`, `champs`, `divers` : des tables ; `voies` : les parcours suivis (nom gardé, décision du MJ). Une clé inconnue du pack est gardée et signalée, jamais effacée. Les cibles de bonus sont des clés (`v.defense`, `carac.vigueur`) vérifiées contre le pack par la couche `serveur` ; `modele` n'en vérifie que la forme, car il ne connaît pas l'univers.

## Lots et fichiers touchés

Chaque lot : `VersionModele` augmentée, `docs/API.md`, `SUIVI.md`, `CLAUDE.md` là où un invariant change de nom. Les tests touchés ne sont pas détaillés.

**Préalable du lot 1 : les tests de référence.** Le lot 2 réécrit déjà les valeurs dérivées : ils s'écrivent donc **tout au début du lot 1**, avant tout autre changement : sorties JSON figées, prises sur `main`, avec des règles inventées et des dés fixés (feuilles avec bonus, objets, effets, sans magie ; montée ; repos ; combat complet avec critique, échec, chance, états, dé réduit, RD, budget d'actions). Un test facultatif rejoue la même chose avec les vrais fichiers du MJ, par une variable d'environnement, sans rien mettre au dépôt.

| Lot | Nouveaux | Modifiés | Supprimés |
|---|---|---|---|
| **1. `feat/pack-systeme`** | `internal/formules/` (évaluateur), `internal/pack/` (format, validation, fusion), `internal/pack/ancien/` et `pack/passerelle.go` (provisoires), `internal/store/pack.go`, `internal/serveur/pack.go`, `outils/convertir_pack.py`, un pack inventé dans `internal/pack/testdata/`, références dans `testdata/` | `go.mod`, `store/{export,sync,reparer,versions}.go`, `serveur/{bestiaire,feuille,effets,inventaire,rencontres,combats}.go`, `mcp/outils.go`, `obsidian/obsidian.go` ; `voies.js`, `bibliotheque.js`, `createur.js`, `panneaux.js`, `capacites.js` | `internal/regles`, `internal/reference`, `store/reference.go` |
| **2. `feat/caracs-dynamiques`** | `fiches/derivees.go`, `js/blocs.js` (blocs de la feuille) | `fiches/*.go` sauf `pot.go` (monnaies seulement), `modele/{effets,valider,modele}.go`, `store/{reparer,export}.go`, `serveur/{feuille,table,effets,utiliser,propositions,inventaire,butin,pagejoueurs}.go`, `mcp/outils.go`, `combat/{combat,effets}.go` (type `Carac`) ; `feuille.js`, `niveau.js`, `effets.js`, `composants.js`, `monstres.js`, `valeurs-choix.js`, `joueur.js`, `table.js`, `bestiaire.js` | `Carac`, `Modificateur`, `AttDivers`, `CiblesBonus` ; `FeuilleAncienne` |
| **3. `feat/moteur-jets`** | `internal/jets/` | `des/des.go` (dés partagés), `combat/{combat,actions,effets,recap,des}.go`, `serveur/{combats,effets_combat,des,montre}.go` ; `views/combat.js`, `afficheur.js`, `joueur.js`, `jets-choix.js`, `outils.js` | `attaquer`, `resoudre` et `jet` dans leur forme actuelle ; `CombatAncien` et `internal/pack/ancien` |
| **4. `feat/mode-libre`** | choix du système à la création d'un univers | `modele/fonctionnalites.go`, `serveur/{fonctionnalites,gestion_actions,feuille,combats}.go` ; `schema.js`, `univers.js`, `fiche.js`, `views/panneaux.js` | |
| **5. `feat/moteur-d100`** | un pack inventé d100 | `internal/jets` (`dizaines`, `opposition`), `combat/combat.go`, `serveur/des.go` ; `views/combat.js`, `feuille.js` (compétences) | |

Le pipeline du lot 3 est complet dès le départ, sauf `dizaines` et `opposition`, qui n'ont d'usage qu'au lot 5. Les quatre familles y ont chacune un test, même si seul le d20 sert alors en combat.

**Fait au lot 2** (23 décembre 2026, à essayer) : la feuille range ses valeurs par clés du pack et le serveur les calcule (`fiches/derivees.go`) ; compétences, groupes de cibles et bornes de champ ; repos calculé par le serveur ; bonus, effets, objets et caractéristiques des monstres désignés par ces clés ; `FeuilleAncienne` supprimée ; `VersionModele` 17, `versionDonnees` 9. La mise en page `feuille.pages` (et `js/blocs.js`) passe au **lot 4**. Le combat et les attaques C, D, M restent au lot 3 : un pack hors famille COF a sa feuille, pas de combat.

**Passerelle provisoire.** `internal/regles` et `internal/reference` disparaissent au lot 1. La feuille et le combat ne passent aux tables qu'aux lots 2 et 3 : d'ici là, `FeuilleAncienne` et `CombatAncien` déduisent du pack les structures qu'ils lisent (`internal/pack/ancien`). Elles ne valent que pour un pack de la famille COF, et refusent toute formule que l'ancien code ne sait pas calculer à l'identique. `FeuilleAncienne` disparaît au lot 2, `CombatAncien` et le paquet `ancien` au lot 3.

**Fait au lot 3** (23 décembre 2026, à essayer) : la passerelle a disparu (`CombatAncien`, `internal/pack/ancien`, `passerelle*.go`) ; jets par `internal/jets` ; combat, monstres et écrans par clés du pack ; `combat.test`, `attaques[].contre`, `combat.ressources`, `combat.afficheur` ; mini-pack embarqué pour un univers sans pack ; `VersionModele` 18, `versionDonnees` 10. En combat, un jet doit avoir un seuil et garder un seul dé : une autre attaque est refusée seule, avec sa raison. Le dégât d'un palier porte sur le total, les dés ou leur maximum.

**Critère de fin du lot 3** : les références du préalable passent à l'identique, chiffres et verdicts. Seule exception, voulue par le MJ : un point de chance est refusé sur une attaque en échec naturel. Le texte du journal peut changer de mots, pas de nombres.

## Conversion des univers existants

Un univers et le fichier de règles dont il vient peuvent avoir divergé, chacun avec des parties que l'autre n'a pas. Le script lit donc **les deux sources** : pour les règles, le fichier l'emporte champ par champ et l'univers ne donne que ce qui y manque (décision du MJ) ; pour les profils, peuples et voies, l'univers l'emporte, car il porte les éléments maison. Son rapport dit d'où vient chaque champ.

`outils/convertir_pack.py` (bibliothèque standard) lit l'univers et le fichier de règles **sans les modifier**. Il écrit un pack, puis une **copie** convertie du `.cofdm` (pack, parcours, feuilles, bonus des objets). Il marche pour tout univers. L'application, elle, ne convertit rien : un univers ancien est refusé avec un message clair, sans être modifié.

Le format bouge aux lots 1, 2 et 3. Le script suit chaque lot, mais la conversion pour de bon ne se fait **qu'une fois, après le lot 3**, depuis les originaux. D'ici là, le MJ reste en 1.7.1.

**Après cette conversion**, toute évolution du format rangé se fait seule à l'ouverture de l'univers, après une sauvegarde automatique, sans repasser par le script (décision du MJ, 23 décembre 2026).

## Conséquences

- **Gagné** : un jeu de plus est un fichier. Les listes de caractéristiques recopiées disparaissent, les sept du frontend comprises.
- **Perdu** : le typage. Une faute de clé se voit à l'import du pack, plus à la compilation. D'où une validation stricte, avec chemins, et un pack inventé qui exerce toutes les sections.
- **Dépendance ajoutée** : `expr-lang/expr` 1.18.2 (MIT ; elle n'a tiré aucun autre module dans un projet d'essai), au cœur d'un serveur qui reçoit des fichiers. Ses failles deviennent les nôtres : la suivre.
- **`main` n'est pas publiable entre les lots 1 et 3.** Un correctif urgent partirait du tag `v1.7.1`.

## Écarté

- **Un moteur par jeu, ou un par famille** : la chance, l'avantage, les états, la saisie de vrais dés et l'annulation seraient à refaire à chaque fois.
- **Des formules évaluées aussi dans le navigateur** : deux évaluateurs à garder d'accord.
- **Un langage de script embarqué** (Lua, JavaScript, Starlark) : plus puissant, mais des boucles, donc des délais à imposer.
- **Garder COF en dur à côté des packs** : deux chemins pour chaque écran et chaque calcul.

## Décisions du MJ (22 décembre 2026)

1. **Conversion et gel** : le MJ reste en 1.7.1 jusqu'à la fin du lot 3, puis convertit une fois ses univers (bureau et serveur ensemble, liaison refaite).
2. **Champs du PJ** : le pack donne leur nom ou les masque (`niveau` compris), le schéma reste dans `internal/modele`. Le renommage des clés `peuple` et `profil` en `origine` et `metier`, d'abord prévu, est **abandonné** (23 décembre 2026) : `termes.origine` nomme `peuple`, `termes.metier` nomme `profil`. De même, `voies` ne devient pas `parcours`.
3. **Pack D&D 5e du lot 4** : hors du dépôt, avec les fichiers du MJ. Le dépôt reçoit un pack inventé de même mécanique.
4. **Lot 5** : jets, degrés, opposition et pertes de ressource. La localisation est seulement affichée ; ni armure par localisation, ni table de blessures critiques.
5. **Tests de référence** : au début du lot 1.
