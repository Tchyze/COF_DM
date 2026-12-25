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
- **Monnaies** : lues depuis le lot « Monnaies du pack » (plus bas) ; sans la section, `po`, `pa`, `pc`.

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
- Des dizaines en plus se lancent depuis le lot 5 (voir « Format de la bêta 2 ») : au plus 10, un dé réduit par un état qui n'est plus un d100 n'en lance pas.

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
{"cle": "sous100", "parametres": [{"cle": "des_bonus", "nom": "Dés bonus", "min": 0, "max": 10}], 
 "des": [{"nombre": "1", "faces": "100", "dizaines": {"plus": "p.des_bonus", "garder": "bas"}}],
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
{"ctx":{"valeur":60,"p.des_bonus":0},"des":[[60]],"total":60,"marge":0,"palier":"reussite"}
{"ctx":{"valeur":60,"p.des_bonus":0},"des":[[20]],"total":20,"marge":4,"palier":"nette"}
{"ctx":{"valeur":60,"p.des_bonus":0},"des":[[15]],"total":15,"palier":"exceptionnelle"}
{"ctx":{"valeur":60,"p.des_bonus":0},"des":[[61]],"total":61,"marge":0,"palier":"echec"}
{"ctx":{"valeur":99,"p.des_bonus":0},"des":[[98]],"total":98,"palier":"desastre"}
{"ctx":{"valeur":60,"p.des_bonus":1},"des":[[74]],"dizaines":[2],"total":24,"palier":"reussite"}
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

**Hors du schéma**, assumé : tirage de cartes, tables croisées à deux entrées, jets étalés sur plusieurs lancers. Rien n'est prévu d'avance pour eux. Les dés à symboles n'en font plus partie : voir « Format de la bêta 3 ».

## Format de la bêta 2 (lot 5 et projets 21, 20, monnaies)

Arrêté le 23 décembre 2026 avec le MJ, pour les quatre lots ensemble, avant tout code : le format ne change qu'une fois. **Règle commune** : une clé absente garde le comportement d'avant, donc un pack déjà rangé reste valide sans être réécrit, et les références COF ne bougent pas ; `outils/convertir_pack.py` écrit pourtant les nouvelles clés en clair. Toute nouvelle section passe par `pack.Lire` et `pack.LireRange` (mêmes plafonds : 200 clés par section, formules compilées à l'import, chemin dans chaque erreur), et une clé qui en désigne une autre (jet, ressource, sauvegarde, mode, type, variante) est vérifiée à l'import ; chaque nouveau chemin rejoint `TestPackFautifParSynchro` et `TestPackFautifParUnivers`. Une clé inconnue rangée sur une fiche (monstre, feuille, arme) après un changement de pack est gardée, signalée et sans effet.

| Lot | Branche | `VersionModele` | `versionDonnees` |
|---|---|---|---|
| 5 | `feat/moteur-d100` | 20 | 11 (« critique sur » des feuilles) |
| Projet 21 | `feat/types-degats` | 21 | 11 |
| Projet 20 | `feat/effets-zone` | 22 | 11 |
| Monnaies | `feat/monnaies-pack` | 23 | 11 |

PR empilées, chacune partant de la précédente ; la bêta 2 part de la dernière. Bureau et serveur doivent avoir la même bêta. Les extraits ci-dessous sont en `jsonc` : `TestJetsDeLADR` (`internal/pack`) et `TestCasDeLADR` (`internal/jets`) ne lisent que les blocs `json`, qui sont des jets complets.

**Ce qui part chez les joueurs** (`packPourJoueurs`, `internal/serveur/pack_joueurs.go`) : la section `combat` n'y va toujours pas, sauf `types_degats` et `modes_degats` réduits à clé et nom (projet 21) ; dans `attaques[]`, `defenses` et `degats_jet` sont vidés comme `contre` ; dans l'action d'une capacité, `zone` est vidée, et `parts[].dm` est retirée si elle cite un champ réservé (`c.cite`), comme `degats`. Chaque ajout a son marqueur dans `TestFeuilleChampMJSansFuite`. L'afficheur et la page des joueurs ne reçoivent du combat que ce que `reduire` leur laisse : ni défense choisie, ni montant de perte, ni résistance d'un adversaire.

### Lot 5 : jets, degrés, opposition, sauvegardes, pertes

**Tous les jets en combat.** Le refus des jets sans seuil, ou qui gardent plusieurs dés, disparaît : une attaque touche quand son palier est une réussite (`reussite`). Sans seuil, `contre` est facultatif (le jet ne lit pas `defense`). Le seul refus qui reste est celui d'un jet que le pack ne permet pas de calculer (une raison par attaque, comme avant).

**Dégâts selon le jet** : `attaques[].degats_jet`, formule ajoutée aux dégâts de la part principale, **après** le facteur du palier, aussi quand les dés sont saisis. Elle lit `rang_jet` (le rang du palier ; `rang` reste celui d'une capacité), `total`, et, si le jet a un seuil, `marge` et `ecart` (la marge moins celle du défenseur ; sans opposition, la marge) : sans seuil, une formule qui les lit est refusée à l'import. Absente : rien.

```jsonc
{"cle": "melee", "nom": "Mêlée", "jet": "d100_degres", "bonus": "comp.armes", "degats_jet": "max(0, ecart)"}
```

**Dizaines** (`des[].dizaines`) : elles se lancent. On compare les valeurs finales (dizaine × 10 + unité, « 00 » avec l'unité 0 valant 100) et l'on garde la plus haute ou la plus basse. `dizaine` et `unite` (0 à 9) se lisent sur le premier dé gardé ; un 100 se lit dizaine 0, unité 0. Saisie de vrais dés, une seule notation, celle des cas de l'ADR : `garde`, le résultat gardé ; `chaque`, le d100 puis le chiffre de chaque dizaine en plus (0 à 9).

```jsonc
{"cle": "d100", "parametres": [{"cle": "des_bonus", "nom": "Dés bonus", "min": 0, "max": 10}], 
 "des": [{"nombre": "1", "faces": "100", "dizaines": {"plus": "p.des_bonus", "garder": "bas"}}],
 "seuil": "valeur", "sens": "au_plus"}
```

**Localisation, seulement affichée** : `jets[].localisation`, une formule du contexte du jet (`dizaine` et `unite` comprises) et des zones par plage, sans trou ni chevauchement. Montrée après une réussite, au MJ et dans son journal ; ni armure, ni table de blessures.

```jsonc
"localisation": {"formule": "unite * 10 + dizaine == 0 ? 100 : unite * 10 + dizaine",
                 "zones": [{"de": 1, "a": 40, "nom": "Haut"}, {"de": 41, "a": 100, "nom": "Bas"}]}
```

**Opposition** (`jets[].opposition`) : enfin évaluée. Comparaisons dans l'ordre de `compare` : `rang` et `marge`, le plus grand l'emporte ; `total`, le plus grand en `au_moins`, le plus petit en `au_plus`. Égalité partout : `egalite` (défaut `defenseur`). Sans `opposition`, le test opposé garde la règle actuelle (critiques, puis total, égalité au défenseur) : COF ne bouge pas.

**Défense opposée d'une attaque** : `attaques[].defenses`, que le MJ choisit au jet (la première par défaut, « aucune » possible : le jet de l'attaquant décide seul). Il faut que le jet de l'attaque ait une `opposition`. Le défenseur lance le jet de `opposition.jet`, qui lit `valeur` et `bonus` (tous deux la formule de la défense, évaluée sur la cible) et `divers`. L'attaquant touche s'il réussit son jet **et** gagne l'opposition. Un état `critique_automatique` de la cible fait toucher sans opposition. Une riposte qui blesse l'attaquant reste au MJ (hors du format).

```jsonc
{"cle": "melee", "jet": "d100_degres", "bonus": "comp.armes",
 "defenses": [{"cle": "parade", "nom": "Parade", "valeur": "cible.comp.armes"},
              {"cle": "esquive", "nom": "Esquive", "valeur": "cible.comp.esquive"}]}
```

**Variantes choisies par le MJ.** L'écran propose toutes les variantes du jet (attaque, test, sauvegarde, perte), en cases cumulables appliquées dans l'ordre du pack ; sont précochées celles qu'imposent les états **et la fiche** (caractéristique supérieure d'un test). Le MJ coche ou décoche. Nouveau : `variantes[].annule`, les clés de variantes du même jet qu'elle annule (pas elle-même ; il suffit de le dire d'un côté). Deux variantes qui s'annulent ne s'appliquent ni l'une ni l'autre ; l'écran le dit, et le MJ peut décocher l'une pour garder l'autre. L'action reçoit `variantes` (liste de clés ; une clé inconnue du jet est refusée) ; absente : exactement le comportement d'aujourd'hui (états et fiche).

```jsonc
"variantes": [{"cle": "avantage", "des": [{"nombre": "2", "faces": "20", "garder": {"quoi": "haut", "nombre": "1"}}], "annule": ["desavantage"]},
              {"cle": "desavantage", "des": [{"nombre": "2", "faces": "20", "garder": {"quoi": "bas", "nombre": "1"}}]}]
```

**Sauvegardes** : `combat.sauvegardes`, à côté de `combat.test` qui ne change pas. `bonus` est une formule du contexte d'un combattant (celui de `combat.initiative`) ; le jet lit `bonus`, `divers` et `difficulte`. Le MJ la demande à un ou plusieurs combattants, avec une difficulté ; une ligne de journal par combattant.

```jsonc
"sauvegardes": [{"cle": "reflexes", "nom": "Réflexes", "jet": "d20", "bonus": "mod.souplesse + v.aguerri"}]
```

**Pertes de ressource** : `combat.pertes`, un jet qui fait perdre une ressource selon son verdict. `valeur` : formule du contexte du combattant (souvent la ressource elle-même), lue par le jet sous `valeur` et `bonus`. Les montants sont des formules de dés, donnés à la demande, ou repris d'un monstre (`pertes` d'une créature : clé de perte → montants) : `reussite`, `echec`, ou la clé d'un palier du jet, qui l'emporte. Une clé de perte ou de palier inconnue est refusée à la saisie du monstre (gardée et sans effet si le pack change ensuite). Une perte est refusée à un combattant qui n'a pas la ressource. La ressource ne descend pas sous 0 ; en combat, elle est suivie même hors de `combat.ressources`, et reportée sur la feuille d'un PJ comme les PV.

```jsonc
"pertes": [{"cle": "effroi", "nom": "Effroi", "ressource": "sang_froid", "jet": "d100", "valeur": "ressource.sang_froid.actuel"}]
// sur un monstre : "pertes": {"effroi": {"reussite": "0", "echec": "1d6"}}
```

En combat et **hors combat, depuis la feuille, par le MJ seul** (`POST /api/feuilles/{id}/pertes`, refusée aux joueurs et aux auditeurs, hors de la page des joueurs). Le joueur voit la ressource changée sur sa feuille, jamais les montants prévus ni le jet du MJ ; le monstre et ses montants ne partent jamais chez lui. Écriture par le store, avec son auteur.

**Réduction sans jet** : `combat.reduction_sans_jet`, formule de `degats` et du contexte de la cible, comme `combat.reduction`. Pour des dégâts sans jet d'attaque (capacité, zone sans attaque), elle **remplace** `combat.reduction`, une fois sur le total. Absente : aucune réduction (comportement d'avant, référence `magie.json` intacte).

```jsonc
"combat": {"reduction": "max(0, degats - cible.champ.resistance)", "reduction_sans_jet": "max(0, degats - cible.champ.resistance)"}
```

**« Critique sur » d'une feuille** : comme pour un monstre, 0 veut dire le maximum du dé ; défaut 0, plus de borne à 20 (0, ou de 2 à 1 000). Nouvelle cible de bonus `crit`, ajoutée au « critique sur » ; sur 0, elle part du maximum du dé lancé (−1 sur un d20 : critique sur 19) ; le résultat est ramené entre 2 et le maximum du dé, comme aujourd'hui (`attaque.go`). Le champ est masqué à l'écran si aucun jet du pack ne lit `crit`, sa donnée gardée. **Reprise 10 → 11**, seule, à l'ouverture : une feuille à 20 passe à 0 (même chiffre sur un d20), les autres valeurs restent.

**Sauvegarde avant reprise.** À l'ouverture d'un univers plus ancien que `versionDonnees`, bureau et serveur en font d'abord une copie complète ; si elle échoue, l'univers ne s'ouvre pas, n'est pas modifié, et le message le dit. Rangée comme une sauvegarde d'avant opération : jamais effacée ni refusée pour le quota. Le test reprend un univers 10 et le restaure depuis cette copie.

**Tel que codé (étapes A et B, 23 décembre 2026)** — précisions tranchées en codant, qui font foi :

- Dizaines : 10 au plus (0 ou moins : aucune) ; seulement sur un dé de 100 faces exactement. Au lancer, une dizaine est un d10 lu modulo 10 (la face 10 donne 0) ; en saisie `chaque`, le chiffre 0 à 9 (les cas de l'ADR donnent 0 comme face 10). `dizaine` et `unite` se lisent sur `nat`.
- Localisation : 50 zones au plus, bornes à ±100 000, sans trou ni chevauchement ; recalculée après une dépense « palier » ; `Resultat.Localisation`, vide sur un échec.
- `Jet.Opposer(attaquant, defenseur) (Issue{Gagnant, Ecart}, error)` : compare selon `opposition`, avec le `sens` du jet de l'attaquant pour `total` ; ne juge pas la réussite de chacun (au combat de le faire) ; refuse un jet sans `opposition`.
- `Jet.Resoudre(choisies) (appliquees, annulees, err)` : retire les paires qui s'annulent, clés dans l'ordre du pack, clé inconnue refusée. `Lancer` ne l'appelle pas : le combat le fait avant.
- `degats_jet` exige que l'attaque ait un `jet` ; `rang_jet` et `ecart` n'existent que dans sa portée. Une sauvegarde exige un jet à seuil ; sauvegarde et perte refusent un jet qui lit `defense`.
- « Critique sur » d'une feuille : 0, ou de 2 au **maximum du dé des jets du pack qui lisent `crit`** (variantes comprises ; si aucun ne le lit, tous les jets ; sans jet, ou faces en formule : 1 000). Décision du MJ : 21 reste refusé sur un pack en d20, 100 permis en d100. La somme des bonus `crit` est dans `valeurs["bonus.crit"]` (`fiches.CleBonusCrit`) et arrive au combat par `bonus_crit` ; le combat calcule `min(faces, max(2, base + bonus))`, la base 0 valant le maximum du dé lancé. L'écran sait si le champ se montre par `combat.attaques[].critique` de `GET /api/pack`.
- Copie avant reprise : `store.Ouvrir(chemin, OptionsOuverture{Sauvegardes, SansSauvegarde})`, `VACUUM INTO` depuis le fichier ouvert en lecture seule, vers `<dossier des sauvegardes de l'univers>/<date>_reprise.cofdm` (0600), avant toute écriture ; motif `reprise` épargné par `Limites.ranger`. La copie s'écrit sous un nom provisoire, est relue (`integrity_check`, mêmes tables, mêmes nombres de lignes, même version, même identifiant), puis renommée ; toute erreur, à n'importe quelle étape, refuse l'ouverture sans rien écrire dans l'univers.

**Tel que codé (combat, pertes et écrans, 24 décembre 2026)** :

- Tous les jets se jouent en combat : plusieurs dés gardés se saisissent (`des`), un jet sans seuil se juge par ses paliers. `NonGerees` ne refuse plus qu'une attaque sans jet.
- Défense : la première du type d'attaque par défaut, ou celle que le MJ choisit, ou aucune. Elle est lancée par le jet `opposition.jet` avec `valeur` = sa formule, même si l'attaque a raté (l'écran la montre) ; une attaque ratée n'est jamais « contrée ». Une cible touchée d'office (`critique_automatique`) n'oppose rien. Une dépense rejuge l'opposition avec le même jet de défense.
- `ecart` vaut la différence des marges quand la cible se défend, sinon la marge de l'attaque. `degats_jet` s'ajoute après le facteur du palier, et aussi au total de vrais dés saisi.
- Test opposé : si le jet du test a une `opposition`, elle seule départage (l'un des deux l'emporte même si les deux ratent) ; sinon, la règle d'avant.
- Les variantes que choisit le MJ remplacent celles des états et de la fiche ; les paires qui s'annulent valent pour les unes comme pour les autres.
- Une sauvegarde donne sa formule `bonus` au jet sous les deux noms `bonus` et `valeur` ; une perte, sa `valeur`, de même. Un PJ peut dépenser sur sa sauvegarde ; pas sur une perte, déjà retirée : « Annuler », puis redemander.
- La ressource d'une perte est suivie en combat même si `combat.ressources` ne la cite pas. L'afficheur ne montre que `combat.afficheur`.
- `pertes` d'un monstre : `{perte: {palier, reussite ou echec: montant}}`, vérifié contre le pack à l'enregistrement (une clé déjà rangée et inchangée reste). `reussite` et `echec` sont réservés : un palier de ce nom se confond avec eux.
- Hors combat, `POST /api/feuilles/{id}/pertes` joue la perte par le même moteur, sur le PJ seul.

### Projet 21 : types de dégâts, résistances et vulnérabilités

**Types et modes**, dans `combat` : `types_degats` (clé, nom) et `modes_degats` (clé, nom, formule de `degats` et `valeur`). La clé `aucun` est réservée. L'ordre de `modes_degats` est l'ordre d'application ; chaque résultat est ramené à 0 au moins, l'arrondi est celui de la formule (`div`, `ceil`).

```jsonc
"types_degats": [{"cle": "braise", "nom": "Braise"}, {"cle": "taille", "nom": "Taille"}],
"modes_degats": [{"cle": "amorti", "nom": "Amorti", "formule": "degats - valeur"},
                 {"cle": "tenace", "nom": "Tenace", "formule": "div(degats, 2)"},
                 {"cle": "fragile", "nom": "Fragile", "formule": "degats * 2"},
                 {"cle": "insensible", "nom": "Insensible", "formule": "0"}]
```

**Parts de dégâts.** Une attaque (de monstre, d'une feuille, d'une arme de l'inventaire) et l'action d'une capacité gardent leur formule (`dm`, `degats`) et prennent `type_degats` : c'est la part principale. S'y ajoutent des `parts` `{dm, type_degats}`. Les attaques du pack donnent un `type_degats` par défaut. Sans type : la part ne subit aucun mode. Le facteur du palier (`sur` : `total`, `des` ou `max`) porte sur chaque part ; `degats_plus` et `degats_jet` vont à la part principale. Les vrais dés se saisissent part par part.

```jsonc
{"nom": "Lame couvante", "type": "contact", "dm": "1d8", "type_degats": "taille", "parts": [{"dm": "1d6", "type_degats": "braise"}]}
```

**Résistances d'un combattant** : `resistances`, une liste `{type, mode, valeur}` (valeur 0 si le mode ne la lit pas). Monstre : rangées sur la créature. PJ : saisies sur la feuille, et données par un objet, un effet ou une capacité (cible de bonus `resiste.<type>.<mode>`, la formule donnant `valeur`). **Exception au cumul des bonus** (décision du MJ) : quand plusieurs sources (saisie comprise) donnent le même mode au même type, il ne compte qu'une fois, avec la plus grande valeur ; des modes différents s'appliquent dans l'ordre du pack. Une valeur qui lit un champ réservé ne se montre au joueur qu'en total.

**Calcul** : facteur du palier ; puis, part par part, les modes de son type ; puis la somme ; puis `combat.reduction` (ou `reduction_sans_jet`) une seule fois sur le total. Le journal du MJ donne le détail. Les résistances d'un adversaire ne partent jamais chez les joueurs ni sur l'afficheur (ni le mot, ni le mode) ; un joueur voit celles de son PJ sur sa feuille, avec les noms de types et de modes.

**Tel que codé.**

- `aucun` dit « sans type », même si le type d'attaque a un défaut. Un `type_degats` vide sur la part principale prend ce défaut ; une part de `parts` sans type n'en a pas.
- Capacité employée : si son action a des `degats`, son type et ses parts remplacent ceux de l'arme (parts retirées si le MJ vide les dégâts) ; sinon son type, s'il en a un, l'emporte et ses parts s'ajoutent. Ce que le MJ envoie passe en dernier.
- `brut` d'un résultat est la somme des parts après leurs modes ; la valeur brute de chaque part est dans `degats_parts`.
- La feuille garde un type ou un mode inconnu et le signale (`inconnues`) sans le refuser ; la créature et l'objet du monde refusent un inconnu nouveau. L'import d'un bestiaire ne vérifie pas les clés, comme pour `pertes`.
- Un bonus `resiste.…` garde la valeur 0. Il compte comme un malus si son mode augmente les dégâts : un repos demandé par un joueur ne le termine pas.
- `combat.cibles` ne liste pas les résistances : un écran compose `resiste.<type>.<mode>` à partir des types et des modes.
- Deux effets qui donnent la même résistance n'ouvrent pas le choix du cumul : la plus grande valeur compte.
- Un joueur ne reçoit pas une résistance dont le pack n'a plus la clé ; elle est gardée à l'écriture.
- Une formule de dés ne lit aucun champ : retirer une part qui citerait un champ réservé n'est qu'une précaution.

### Projet 20 : effets de zone

**`zone`** sur l'action d'une capacité (`rangs[].action.zone`) et sur l'attaque d'un monstre :

| Clé | Sens | Défaut |
|---|---|---|
| `cibles_max` | entier, cibles au plus ; au-delà de 20, refusé à l'import | 20 |
| `jet` | `commun` (un jet d'attaque, comparé à chaque cible) ou `chaque` ; ignoré sans attaque | `chaque` |
| `degats` | `commun` (un seul lancer) ou `chaque` | `commun` |
| `sauvegarde` | clé de `combat.sauvegardes` que chaque cible lance, contre `difficulte`, formule du contexte de l'attaquant (`att.…`) | aucune |
| `si_reussie` | clé d'un mode de `modes_degats` appliqué (avec `valeur` 0) à toute cible qui réussit, ou `aucun` : aucun dégât | `aucun` |

```jsonc
"action": {"genre": "sort", "degats": "4d6", "type_degats": "braise",
           "zone": {"cibles_max": 6, "degats": "commun", "sauvegarde": "reflexes",
                    "difficulte": "10 + att.mod.esprit", "si_reussie": "tenace"}}
```

L'action reçoit `cibles` (liste d'identifiants, au plus `cibles_max`) ; `cible` seule reste lue. Avec `jet: commun` et des `defenses` opposées, chaque cible oppose la sienne au même jet. Une seule action au journal du combat, une ligne par cible ; « Annuler » rend tout. Une dépense (chance) sur un jet commun le recalcule pour toutes les cibles. L'afficheur n'en montre que ce qu'il montre déjà d'une attaque.

**Tel que codé.**

- Le résultat est `etat.zone`, une ligne par cible ; il exclut `resultat`, `test` et `serie`. Une zone visée par `cible` seule reste une zone.
- `si_reussie` sans `sauvegarde` est refusé. `cibles_max` absent vaut 20 ; écrit, de 1 à 20.
- La difficulté est lue une fois, sur le lanceur, états compris ; `cible.…` y est refusé.
- Jet commun : les dés sont ceux de la première cible, rejugés pour les autres (le nombre et les faces des dés ne changent pas d'une cible à l'autre).
- La sauvegarde réussie s'applique à chaque part avant les modes de son type ; avec `aucun`, ni dégât ni réduction, et l'état de la capacité n'est pas posé. Avec un mode, l'état est posé à tous ceux que l'effet atteint.
- L'état d'une attaque de zone (`etat`, `duree` de l'action) se pose à l'application.
- Dégâts communs : mêmes dés pour toutes les cibles, facteur de chaque palier. Vrais dés : un total par part pour toutes ; quand des cibles n'ont pas le même facteur sur les dés (`des`, `max`), celles qui l'ont ont leur propre total.
- Une zone sans attaque ni sauvegarde s'applique aussitôt, sauf si des dégâts sont à saisir. Avec une sauvegarde, elle attend « Appliquer », même aux dés virtuels : un PJ peut dépenser sur la sienne (décision du MJ, 24 décembre 2026).
- Sauvegarde, difficulté ou mode que le pack n'a plus : la zone se joue sans sauvegarde et le dit.
- Une feuille de PJ ne porte pas de zone (ses capacités en portent).

### Monnaies du pack

`monnaies` (`cle`, `nom`, `vaut` : sa valeur dans la plus petite ; nouveau, facultatif : `abrege`) devient lue. **Absente : `po`, `pa`, `pc`**, que `minimal.json` déclare désormais ; d'où aucune reprise pour un univers COF, et le script les écrit. Entiers seulement, sans règle de centimes : un pack en dollars déclare deux pièces.

```jsonc
"monnaies": [{"cle": "dollar", "nom": "Dollar", "abrege": "$", "vaut": 100}, {"cle": "cent", "nom": "Cent", "abrege": "c", "vaut": 1}]
```

Bourse, pot commun, butin (`internal/modele`, qui n'en vérifie que la forme : clés et entiers positifs ; les clés sont vérifiées contre le pack par `serveur`) et propositions de partage deviennent une table clé → entier positif ; la bourse rangée avait déjà cette forme, donc rien ne change dans le fichier. Plus aucune clé de monnaie dans le code (`modele/valider.go`, `fiches/pot.go`, `composants.js`, `joueur.js`, `schema.js`, `mcp/outils.go`). Une clé que le pack ne déclare pas est gardée et signalée, jamais effacée. Partage du pot : monnaie par monnaie, sans conversion ; ce qui ne se divise pas reste au pot. `vaut` ne sert qu'à afficher un total ; pas de change automatique.

**Tel que codé.**

- `pack.LesMonnaies()` donne les monnaies en vigueur (celles du pack, sinon celles de `minimal.json`). Validation : clé, unicité, 200 au plus, `nom`, `vaut` ≥ 1, `abrege` facultatif (longueur d'un nom) ; rien d'autre, pour qu'aucun pack rangé ne devienne illisible.
- `modele.Pieces` est la table ; la forme rangée garde chaque monnaie en vigueur, zéro compris, et une autre seulement si son montant n'est pas nul. Une bourse `{"po":3,"pa":0,"pc":0}` se relit et se récrit à l'identique ; la relecture (synchronisation, restauration) ne complète rien.
- Un montant inconnu : nouveau ou changé, `422` ; omis ou renvoyé tel quel, gardé ; à zéro, retiré par le MJ. Le pot le laisse retirer et partager, pas ajouter. Joueurs : jamais montré, jamais accepté, jamais effacé.
- Textes : « montant `abrege` », sinon le nom ; une clé inconnue, sous sa clé.
- Bornes : 1 000 000 000 à la saisie d'un butin, 10^15 pour toute somme, 400 clés par table, 40 caractères par clé.

## Format de la bêta 3 (dés du pack, génération par une IA, création)

**Statut : accepté par le MJ le 24 décembre 2026, avec ses changements (reportés ici). Lot 1 codé (étapes A à E).** Même principe que pour la bêta 2 : les trois lots se pensent ensemble, avant tout code, pour ne changer le format qu'une fois. But : jouer à la majorité des grands jeux, avec des packs écrits par une IA à partir d'un livre ; pas d'éditeur de pack.

### Épreuve des grands jeux

Ce que le format de la bêta 2 sait faire de chaque jeu, avant tout ajout. ✔ couvert ; ◐ contournement (le MJ corrige ou calcule une partie à la main) ; ✖ impossible (l'application ne peut pas donner le résultat que le jeu attend). « Aujourd'hui » : la plus mauvaise des quatre colonnes. Édition retenue quand le nom ne la dit pas : la plus récente ; pour Shadowrun, une édition à réserve de dés et encaissement ; pour L'Anneau Unique, la deuxième ; pour La Légende des Cinq Anneaux, celle à dés spéciaux.

| Jeu | Feuille | Jet | Combat | Repos | Aujourd'hui | Ce qui manquait (numéros du classement) | Après le lot 1, essai joué |
|---|---|---|---|---|---|---|---|
| D&D 5e | ✔ | ✔ | ◐ | ✔ | **◐** | 7 | ✔ |
| Pathfinder 2 | ✔ | ✔ | ◐ | ✔ | **◐** | 4, 7, 15, 24 | ✔ (une arme qui ajoute son propre dé au critique : un palier qui lit `arme.…`, pas essayé) |
| Cthulhu 7 | ✔ | ✔ | ◐ | ◐ | **◐** | 3, 4, 5, 13, 15, 17 | ✔ |
| Warhammer Fantasy 4 | ✔ | ✔ | ◐ | ◐ | **◐** | 3, 4, 5, 6, 13, 19, 21 | ◐ armure par zone (21) |
| Naheulbeuk | ✔ | ✔ | ◐ | ◐ | **◐** | 5, 13, 19 | ✔ (règles à confirmer avec le livre) |
| Savage Worlds | ✔ | ✔ | ◐ | ✔ | **◐** | 3, 4, 5, 11, 12, 15, 22, 27 | ◐ ordre des cartes saisi (27) |
| Shadowrun | ✔ | ✔ | ◐ | ◐ | **◐** | 3, 4, 6, 7, 8, 11, 13, 17, 25 | ◐ tours en plus (25), dégâts de l'arme saisis deux fois (31) |
| Vampire V5 | ✔ | ◐ | ◐ | ✔ | **◐** | 3, 5, 6, 8, 9, 10 | ◐ relancer quelques dés au choix (32) |
| Cyberpunk RED | ✔ | ◐ | ◐ | ✔ | **◐** | 3, 4, 5, 7, 16, 17, 18, 20, 21, 26 | ◐ armure par zone (21), doubles aux dégâts (26) |
| Daggerheart | ✔ | ✖ | ◐ | ✔ | **✖** | 6, 8, 10, 11, 12, 14, 15, 18, 20 | ✔ tour mené par le MJ |
| FATE | ✔ | ✔ | ◐ | ✔ | **◐** | 3, 8, 9, 12, 14 | ◐ une seule taille de séquelle proposée (33) ; tour mené par le MJ |
| Blades in the Dark | ✔ | ✔ | ◐ | ◐ | **◐** | 3, 6, 11, 13, 14 | ◐ pas d'adversaire chiffré : sa vie sert d'horloge (projet 24) |
| Genesys | ✔ | ✖ | ✖ | ✔ | **✖** | 3, 4, 5, 6, 7, 8, 9, 10, 12, 14, 16 | ✔ tour mené par le MJ, symboles en trop dépensés à la main |
| Star Wars FFG | ✔ | ✖ | ✖ | ✔ | **✖** | 3, 4, 5, 6, 7, 8, 9, 10, 12, 14, 16 | ✔ comme Genesys |
| L'Anneau Unique | ✔ | ◐ | ◐ | ✔ | **◐** | 3, 4, 9, 10, 11, 12 | ✔ |
| La Légende des Cinq Anneaux | ✔ | ✖ | ✖ | ✔ | **✖** | 3, 4, 5, 6, 7, 9, 10, 11, 23 | ✔ dépense des symboles gardés à la main |

- **Avant la bêta 3**, douze jeux se jouaient avec contournements, quatre étaient impossibles (Daggerheart, Genesys, Star Wars FFG, La Légende des Cinq Anneaux). Aucun n'était couvert sans rien corriger à la main.
- Les manques 1 et 2 touchent tous les jeux et ne sont pas répétés dans la colonne « Ce qui manque ».
- **Après le lot 1** : plus aucun jeu impossible. Neuf sont couverts (D&D 5e, Pathfinder 2, Cthulhu, Naheulbeuk, Daggerheart, Genesys, Star Wars FFG, L'Anneau Unique, La Légende des Cinq Anneaux) et sept gardent un contournement (Warhammer, Savage Worlds, Shadowrun, Vampire, Cyberpunk RED, FATE, Blades in the Dark). D&D 5e, Cthulhu et Daggerheart le sont grâce aux ajouts 28 et 30, demandés par le MJ après les premiers essais. Restent hors de ce compte la création guidée (2, lot 3) et l'expérience dépensée (3, reportée en 1.9).
- **Ce que ces essais prouvent, et pas plus** : seize packs inventés, réduits au strict nécessaire (`internal/pack/testdata/jeux/`), importés sans avertissement puis joués par un seul parcours (`TestJeux`, `internal/serveur/jeux_test.go` : feuille, test, combat, repos) aux dés choisis. Ils montrent que la **mécanique** s'écrit et se calcule, avec des chiffres inventés ; ni qu'un vrai livre s'y transcrit en entier, ni que nos souvenirs de ses règles sont justes.
- **Ce qui est vérifié** : la forme des jets, par des essais jetables sur le moteur (dé qui explose et meilleur de deux dés, meilleur dé avec double, dés à −1 / 0 / +1, paires, quatre degrés, dé soustrait), et les refus de l'import (test sans seuil, réduction qui lit le palier, repos à dé direct). **Ce qui ne l'est pas** : les règles des autres jeux sont citées de mémoire : **à confirmer avec le livre**.
- **Deux jeux vérifiés en ligne, en partie** (24 décembre 2026, rien n'en est copié ici). *D&D 5e*, dans son SRD : avantage et désavantage, dés de dégâts doublés au critique, résistance, initiative lancée, repos court qui dépense un ou plusieurs dés, repos long qui n'en rend qu'une partie, jet de survie sans caractéristique. *Naheulbeuk*, dans son guide du débutant et son écran de combat : jet sous la caractéristique, attaque puis parade, critique et maladresse aux deux bouts du dé, critique qui ignore l'armure, armure abîmée, tables de critiques et de maladresses. **À confirmer avec le livre** pour Naheulbeuk : le repos et l'encaissement ordinaire des dégâts.
- **Manque trouvé en vérifiant** : le critique de Naheulbeuk tire dans une table différente selon le type d'arme, alors que `paliers[].table` n'en désigne qu'une. Décision du MJ : `attaques[].tables` la remplace pour un type d'attaque, et une arme (feuille, objet, attaque de monstre) peut désigner la sienne.

### Les manques, par nombre de jeux

| # | Manque | Jeux | Aujourd'hui | Réponse proposée |
|---|---|---|---|---|
| 1 | Test du pack hors combat, et test d'une compétence | 16 | aucune route ne lance un jet du pack hors combat ; en combat, caractéristiques seules (`combat.test`), ou une sauvegarde par compétence si le jet a un seuil | lot 1, `tests` |
| 2 | Création guidée | 16 | tout se saisit à la main sur la feuille | lot 3, `creation` |
| 3 | Expérience dépensée pour progresser, sans niveau | 12 | une ressource « expérience », le reste à la main | reporté en 1.9 (décision du MJ) |
| 4 | Valeurs propres à une arme, lues par les règles | 10 | un type d'attaque par sorte d'arme, ou un calcul à la main | lot 1, `valeurs_arme` |
| 5 | Tables du pack (critiques, maladresses, blessures) | 9 | dé lancé à part, livre ouvert | lot 1, demandé (b) |
| 6 | Jet qui change une jauge selon son verdict | 8 | jauge corrigée à la main | lot 1, `effets` d'un palier |
| 7 | Initiative lancée | 7 | calculée ; un résultat lancé se saisit combattant par combattant | lot 1, `initiative_jet` (projet 22) |
| 8 | Dégâts vers une autre jauge que la vie | 6 | une perte demandée à part | lot 1, `ressource` d'un type d'attaque |
| 9 | Dés à symboles, plusieurs résultats à la fois | 6 | impossible (seul un dé à −1 / 0 / +1 s'écrit dans un jet, pas au lanceur) | lot 1, demandé (a) |
| 10 | Lire à part chaque sorte de dé du même jet | 6 | impossible quand deux sortes ont autant de faces | lot 1, demandé (a) |
| 11 | Encaissement après la touche (jet, ou jauge payée) | 6 | calcul à la main, montant corrigé avant « Appliquer » | lot 1, demandé (d) |
| 12 | Réserve commune de la table ou du MJ | 6 | papier | lot 1, `combat.reserves` |
| 13 | Repos qui lance des dés libres ou un jet | 5 | un champ « dé » de la feuille, un seul dé | lot 1, demandé (a) : une notation dans `repos[].de` ; un jet, par `tests` et `effets` |
| 14 | Tour sans ordre fixe | 5 | l'ordre s'affiche, le MJ l'ignore | reste au MJ |
| 15 | Dés de dégâts en plus selon le palier | 4 | ajoutés à la main | lot 1, `degats.plus` |
| 16 | Réglage chiffré au moment du jet, autre que « divers » | 3 | rien, sinon une variante par valeur | lot 1, `parametres` |
| 17 | Dépense d'un montant libre | 3 | une dépense par montant | lot 1, demandé (d) |
| 18 | Armure qui s'use | 2 | jauge corrigée à la main | lot 1, `effets` sur la cible |
| 19 | Réduction qui lit le verdict | 2 | montant corrigé à la main | lot 1, demandé (c) |
| 20 | Dé qui se soustrait | 2 | possible seulement si ce dé a un nombre de faces à lui | lot 1, demandé (d) |
| 21 | Armure par zone touchée | 2 | zone affichée, calcul à la main | reste au MJ (décision du 22 décembre) |
| 22 | Dés de dégâts qui explosent | 1 | vrais dés, total saisi | lot 1, demandé (d) |
| 23 | Dés gardés au choix du joueur | 1 | impossible aux dés de l'application | lot 1, demandé (a) |
| 24 | Zone à plus de deux issues par sauvegarde | 1 | montant corrigé cible par cible | lot 1, `si_palier` |
| 25 | Plusieurs tours dans un round | 1 | à la main | reste au MJ |
| 26 | Dégâts qui lisent leurs propres dés (doubles) | 1 | à la main | reste au MJ ; `degats.plus` et la table se lancent à la main |
| 27 | Initiative tirée aux cartes | 1 | ordre saisi | hors du schéma |

**Manques nouveaux, trouvés en jouant les packs d'essai** (étape E). 28, 29 et 30 sont codés, à la demande du MJ ; 31, 32 et 33 sont reportés en 1.9.

| # | Manque | Jeux | État |
|---|---|---|---|
| 28 | Critique qui relance les dés de l'arme elle-même | D&D 5e, Cthulhu, Daggerheart, et certaines armes de Pathfinder 2 | **codé** : `degats.relance`. `facteur` garde son sens : il multiplie le résultat des dés déjà lancés |
| 29 | Jauges d'un monstre autres que la vie | Shadowrun, Vampire, Cyberpunk, Genesys, Star Wars FFG | **codé** : `ressources` d'un monstre, reprises au lancement du combat. Sans elles, une attaque qui vise une jauge absente est refusée en le disant ; un effet sur elle est ignoré, et le journal le dit |
| 30 | Un jet qui lit `arme.<clé>` | Cthulhu | **codé** pour le jet d'une attaque ; ailleurs, refusé à l'import |
| 31 | Jauge visée selon les dégâts **avant** l'encaissement | Shadowrun | 1.9. `ressource_si` lit ce qui reste après l'encaissement. Contournement joué : les dégâts de l'arme saisis aussi en valeur d'arme, et `arme.force + ecart` |
| 32 | Relancer une partie des dés, au choix | Vampire | 1.9. Une dépense relance tout le jet |
| 33 | Encaissement à plusieurs choix (payer peu ou beaucoup) | FATE | 1.9. Un seul par type d'attaque : le prendre ou non ; le MJ corrige le montant |

Déjà possible, contrairement à ce qu'on pouvait croire : le dé de caractéristique avec dé joker qui explose, la réserve dont on garde le meilleur dé avec un double qui compte, les quatre degrés décalés par le dé naturel, les paires qui valent plus (`marge` lit `combien`), les seuils de blessure (`combat.reduction` rend un nombre de cases).

### Lot 1 : dés, tables, dégâts

**Tel que codé (1A, étapes A à C, modèle 24).** Les dés, symboles, jets, tests, effets d'un palier, tables, réserves et montants libres ci-dessous. Écarts et précisions :

- Aux vrais dés, on touche la face sortie de **chaque** dé du pack, jamais les symboles un par un : une seule saisie pour tous les jets.
- `garder` haut ou bas est refusé sur un dé dont un symbole n'a pas de valeur : il faut `choix`. La `cle` d'un groupe ne peut pas être celle d'un dé. Un groupe soustrait n'est pas permis avec un `garder` d'ensemble.
- Un effet vise `ressource` (une jauge) ou `reserve` (celles de la table), deux clés distinctes. `combat.reserves` : `{"cle", "nom", "max", "visible"}`, une valeur par univers.
- Un jet dont on choisit les dés est refusé pour une défense, un test opposé, une sauvegarde, une perte ou une zone.
- Les dégâts d'une ligne de table passent par `combat.reduction_sans_jet`.
- Aux joueurs partent aussi, pour les jets des tests seulement, les dés, les noms des paramètres et des variantes, et leurs bornes, sans aucune formule (un défaut calculé s'écrit « ? »).
- Test d'un joueur hors combat : ses effets s'appliquent quand il dit avoir fini de dépenser ; une réserve est toujours validée par le MJ. Une demande non publique est refusée si le jet est à choix et qu'un réglage s'y lirait.

**Tel que codé (1B, étapes D et E, modèle 25).** La réduction qui lit le jet, `degats.plus`, la jauge visée, `zone.si_palier`, `valeurs_arme`, l'encaissement, `initiative_jet`, `attaques[].effets` et `subis`, la notation de dés dans les repos et la montée de niveau, et les seize packs d'essai. Précisions :

- Ordre d'un coup : dés et palier, dés en plus, modes, réduction, encaissement, puis jauge visée et effets, sur ce qui reste.
- L'encaissement et les valeurs d'arme d'un adversaire ne partent ni chez les joueurs ni sur l'afficheur.
- Les formules du jet d'une attaque lisent `arme.…` ; partout ailleurs, l'import les refuse. Un critique d'office (`critique_automatique`) donne le meilleur palier que l'arme permet.
- Un monstre range ses jauges par clé du pack, `ressources` : `{"<clé>": {"actuel", "max"}}` (`actuel` absent : pleine). Le combat les prend au lancement ; à la saisie, une clé que le pack n'a pas est refusée, la vie aussi (elle a ses PV) ; un import la garde et la signale. Elles ne partent ni chez les joueurs ni sur l'afficheur. Un monstre qui n'en a pas se comporte comme avant.
- Un test ou une perte hors combat ne lance pas d'initiative.

**Symboles et dés** (`symboles`, `des`, à la racine du pack). Une face porte `valeur`, `symboles` (combien de chaque), les deux, ou rien ; `fois` répète une face. `icone` : un nom d'une liste fermée de dessins neutres fournis par l'application (jamais d'image ni de SVG du pack) ; un nom hors de la liste est refusé avec la liste.

```jsonc
"symboles": [
  {"cle": "lueur", "nom": "Lueur", "icone": "etoile", "vaut": 1},
  {"cle": "ombre", "nom": "Ombre", "icone": "lune", "vaut": -1},
  {"cle": "echo", "nom": "Écho", "icone": "onde", "vaut": 0}
],
"des": [
  {"cle": "veille", "nom": "Dé de veille", "couleur": "#c9a227", "faces": [
    {"fois": 2}, {"symboles": {"lueur": 1}, "fois": 3}, {"symboles": {"lueur": 1, "echo": 1}}]},
  {"cle": "brume", "nom": "Dé de brume", "couleur": "#5b6b8c", "faces": [
    {}, {"symboles": {"ombre": 1}, "fois": 2}, {"valeur": 3, "symboles": {"echo": 2}}]}
]
```

**Une seule notation**, celle qu'on tape déjà : `d`, puis un nombre de faces **ou la clé d'un dé du pack**.

| On écrit | On lance |
|---|---|
| `2d6+3`, `2d20kh1`, `-1d6` | comme aujourd'hui (le dé soustrait existe déjà dans cette notation) |
| `2dveille` | deux dés de veille |
| `1d8+2dveille-1dbrume` | mêlés, brume soustraite |
| `2d6!` | des dés qui explosent sur leur plus haute face, 20 fois au plus par dé ; dés ordinaires seulement |

Majuscules et accents sont ignorés. La clé d'un dé ou d'un symbole commence par une lettre et a 20 caractères au plus ; une clé de dé qui se lirait comme un dé ordinaire (`d8`) ou comme un suffixe (`kh1`), ou deux clés que `kh` ou `kl` confondraient, sont refusées. **Toute écriture ambiguë est refusée, avec un exemple correct** (`2veille` : « écrivez 2dveille » ; `2d6kh1!` : « écrivez 2d6!kh1 »). Un dé inconnu donne une erreur qui cite les clés possibles, à la saisie d'une fiche comme à l'import. La même notation vaut pour les armes, capacités, monstres, objets, effets, pertes, tables, repos, montée de niveau, et le lanceur du MJ et des joueurs. Elle est lue par **un seul analyseur** (`internal/des`), qui remplace les deux d'aujourd'hui (`internal/des`, `internal/combat/des.go`) et le contrôle écrit en JavaScript. Le champ de genre `de` et `repos[].de` acceptent aussi une notation (`"de": "2d6"`).

**Là où un nombre est attendu** (dégâts, points de vie, repos…), une face compte sa `valeur` plus la somme de ses symboles × leur `vaut`. Un dé n'y est admis que si **chacun** de ses symboles déclare `vaut` (0 permis) : sinon refus à l'import, ou à l'enregistrement d'une fiche, en nommant le symbole. Jamais un symbole compté 0 en silence.

**Dans un jet**, un groupe prend `faces` (comme aujourd'hui) **ou** `de` (la clé d'un dé). Nouveaux noms lus par les formules :

| Nom | Sens |
|---|---|
| `symb.<symbole>` | combien de ce symbole sur les dés gardés |
| `des.<clé>.total`, `.haut`, `.bas`, `.nombre` | le résultat d'une sorte de dé ; `<clé>` : celle du dé, ou la `cle` facultative du groupe, pour distinguer deux groupes de mêmes faces, déclarés ou non |
| `res.<clé>` | un résultat calculé (ci-dessous) |
| `p.<clé>` | un paramètre du jet |

- `resultats` : ce qui s'affiche, plusieurs à la fois, chacun avec son nom, et un autre nom quand il est négatif.
- `compte` : une formule qui remplace la somme des dés (réussites nettes, plafond, le plus haut dé). Absent : `vaut` et la somme, comme aujourd'hui.
- `parametres` : des nombres demandés au moment du jet, avec leur défaut (formule) et leurs bornes.

```jsonc
{"cle": "epreuve", "nom": "Épreuve",
 "parametres": [{"cle": "obstacles", "nom": "Dés de brume", "defaut": "2", "min": 0, "max": 8}],
 "des": [{"nombre": "valeur", "de": "veille"}, {"nombre": "p.obstacles", "de": "brume"}],
 "resultats": [{"cle": "lueurs", "nom": "Lueurs", "negatif": "Ombres", "formule": "symb.lueur - symb.ombre"},
               {"cle": "echos", "nom": "Échos", "formule": "symb.echo"}],
 "compte": "res.lueurs",
 "paliers": [{"cle": "eclat", "si": "res.lueurs >= 3", "reussite": true, "rang": 2, "table": "eclats"},
             {"cle": "reussite", "si": "res.lueurs > 0", "reussite": true, "rang": 1},
             {"cle": "echec", "si": "true", "reussite": false, "rang": 0}]}
```

**Dés gardés au choix du joueur** : `garder.quoi` prend `choix`, avec `nombre` pour maximum. Le jet se fait alors en deux temps : lancer, puis choisir ; il n'a pas de verdict entre les deux. Une explosion peut attendre le choix (`"quand": "garde"`) ; son `si` lit aussi `symb.…`.

```jsonc
"des": [{"nombre": "carac.souffle", "de": "veille", "explose": {"si": "symb.echo > 0", "mode": "ajoute", "quand": "garde"}}],
"garder": {"quoi": "choix", "nombre": "carac.souffle"}
```

**Dé soustrait** : `"signe": "moins"` sur un groupe, et le mode `retranche` (pour `relance` comme pour `explose`), à côté de `cumule` et `ajoute`.

```jsonc
"des": [{"nombre": "1", "faces": "10", "relance": {"si": "de == 2", "mode": "retranche", "max": 1}},
        {"nombre": "p.genes", "faces": "4", "signe": "moins"}]
```

**Pipeline**, toujours unique : lancer → relancer → exploser → garder (ou choisir) → valoir → sommer **ou `compte`** → modificateur → seuil → palier → **effets, table**. Un jet qui n'emploie aucune nouveauté suit exactement le chemin d'aujourd'hui.

**Vrais dés.** On touche la face sortie de chaque dé, avec le dessin **et** le nom de ses symboles. L'application refuse ce que les dés ne peuvent pas donner. Rien ne dépend de la couleur : le nom du dé est toujours écrit.

**Tests** (`tests`, à la racine), en combat et hors combat. `sur` : ce qu'on teste ; `avec` : une caractéristique, choisie (`choix`) ou celle de la compétence (`liee`). Le jet lit `valeur` et `bonus` (la compétence, ou la caractéristique), `carac` et `mod` (la caractéristique associée), `divers`, `difficulte`. Il n'a pas besoin de seuil. `combat.test` reste lu ; sans `tests`, rien ne change. Un joueur en lance depuis la feuille de son PJ, en jet public, à la même fréquence limitée que les dés ; ce test **ne touche jamais un combat en cours**. Une difficulté ou un réglage fixé par le MJ ne lui est montré que si le MJ l'a rendu public. Ce que le verdict change à une jauge ne s'écrit que si sa feuille est déverrouillée ; sinon, c'est proposé au MJ.

```jsonc
"tests": [{"cle": "talent", "nom": "Test de talent", "jet": "epreuve", "sur": "competences", "avec": "choix"},
          {"cle": "nerf", "nom": "Test de nerf", "jet": "epreuve", "sur": "caracteristiques"}]
```

**Effets d'un palier** : ce que le verdict change aux jauges. `qui` : `soi` (défaut) ou `cible` ; `si` facultatif ; `valeur` négative pour retirer. En combat, ils partent avec « Appliquer » et reviennent avec « Annuler ». `attaques[].effets` a la même forme et lit en plus `subis`, les dégâts vraiment reçus (armure qui s'use).

```jsonc
{"cle": "eclat", "si": "res.lueurs >= 3", "reussite": true, "rang": 2, "effets": [{"ressource": "elan", "valeur": "1"}]}
// attaques[] : "effets": [{"qui": "cible", "ressource": "blindage", "valeur": "-1", "si": "subis > 0"}]
```

**Tables** (`tables`). `des` : une notation ; `modificateur` : une formule ; des lignes par plage, sans trou ni chevauchement (les extrêmes s'ouvrent si on omet `de` ou `a`). Une ligne porte un `texte`, et au besoin `etat` (et `duree`), `degats`, `effets`, ou `table` (une autre table, 5 renvois au plus, cycle refusé à l'import). Un palier l'appelle par `table` ; `attaques[].tables` la remplace pour un type d'attaque, et `tables` sur une arme (ligne d'attaque de la feuille, objet, attaque d'un monstre) pour elle seule : l'arme d'abord, puis le type d'attaque, puis le palier ; une clé de palier ou de table inconnue est refusée. Le MJ la lance aussi à la main, avec un « divers ». **Rien ne s'applique seul** : la ligne sort, le MJ valide. Réservée au MJ, sauf `"joueurs": true`.

```jsonc
"tables": [{"cle": "eclats", "nom": "Coups d'éclat", "des": "1d6", "lignes": [
  {"a": 3, "texte": "La cible recule d'un pas."},
  {"de": 4, "a": 5, "texte": "Elle perd l'équilibre.", "etat": "sonne", "duree": 1},
  {"de": 6, "texte": "Le coup porte deux fois.", "degats": "1d4"}]}]
// attaques[] : "tables": {"eclat": "eclats_tranchants"}
```

**Dégâts.**

- `combat.reduction` lit aussi `rang_jet`, `marge`, `ecart`, `total` et `arme.…`, avec les mêmes règles que `degats_jet`. `reduction_sans_jet` ne les lit pas.
- `paliers[].degats.plus` : une notation de dés ajoutée après le facteur, jamais multipliée. Avec `"sur": "max"`, un dé qui explose vaut son maximum, sans exploser.
- `paliers[].degats.relance` : les dés de l'arme se lancent `fois` fois de plus (1 à 10), après le facteur et jamais multipliés. `bonus` : ses nombres fixes comptent à chaque fois (absent : une seule). `parts` : les dés des dégâts en plus (feu…) se relancent aussi. `facteur` garde son sens : `{"facteur": 1, "sur": "total", "relance": {"fois": 1}}` double les dés sans doubler le bonus, `{"facteur": 1, "sur": "max", "relance": {"fois": 1}}` ajoute au maximum un nouveau lancer. Refusé avec un total multiplié. Aux vrais dés, l'écran dit quoi lancer.
- `attaques[].ressource` : la jauge visée au lieu de la vie ; `attaques[].ressource_si` la choisit par une condition (`{"ressource": "souffle", "si": "degats < cible.v.garde"}`). L'attaque d'un combattant sans cette jauge est refusée en le disant.
- `zone.si_palier` : un mode par palier de la sauvegarde (`{"parfaite": "aucun", "ratee_net": "fragile"}`) ; `si_reussie` vaut pour les paliers réussis qu'il ne cite pas.

```jsonc
"combat": {"reduction": "rang_jet >= 3 ? degats : max(0, degats - cible.champ.protection + arme.percement)"}
// un palier : {"cle": "eclat", "si": "nat == 7", "reussite": true, "rang": 3, "degats": {"facteur": 1, "sur": "max", "plus": "1d6!"}}
```

**Valeurs d'arme** (`valeurs_arme`) : nombres ou cases à cocher, saisis sur l'attaque d'un monstre, l'arme d'une feuille ou l'objet, et lus sous `arme.<clé>` par les formules d'une attaque : dégâts du jet, réduction, jauge visée, encaissement, effets, et par celles de son jet (dés, modificateur, seuil, paliers, `vaut`, dépenses, et le modificateur qu'un état y ajoute). Le jet d'un test, d'une défense, d'un encaissement, d'une initiative, d'une sauvegarde ou d'une perte n'a pas d'arme : une formule qui y lit `arme.…` est refusée à l'import (écrire un jet à part) ; un pack déjà rangé garde ses résultats, avec la valeur par défaut, et le MJ est averti.

```jsonc
"valeurs_arme": [{"cle": "percement", "nom": "Percement", "genre": "nombre", "defaut": 0}, {"cle": "legere", "nom": "Légère", "genre": "coche"}]
```

**Encaissement** (`attaques[].encaissement`), après la touche, les modes et la réduction : la cible lance un `jet`, ou paie seulement (`cout`), ou les deux. `si` dit quand il est proposé, `facultatif` si on peut le passer. `degats` donne ce qui reste, en lisant `degats` et `encaisse.total`, `.rang`, `.reussi`. `echec` pose un état. L'attaque attend alors, comme une zone avec sauvegarde ; sans jet ni choix à faire, elle se règle aussitôt.

```jsonc
"encaissement": {"nom": "Tenir bon", "jet": "reserve", "valeur": "cible.carac.vigueur", "si": "degats > 0",
                 "facultatif": true, "cout": {"elan": "1"}, "degats": "max(0, degats - encaisse.total)", "echec": {"etat": "sonne", "duree": 1}}
```

**Dépense d'un montant libre** : `montant` donne ses bornes ; `cout` et `valeur` le lisent.

```jsonc
{"cle": "fortune", "nom": "Forcer le sort", "ressource": "veine", "genre": "ajouter", "montant": {"min": "1", "max": "ressource.veine.actuel"}, "cout": "montant", "valeur": "-montant"}
```

**Initiative lancée** (projet 22) : `combat.initiative_jet` `{"jet": "eveil", "chaque_round": false}`. Le jet lit `bonus` (la formule `combat.initiative`) ; l'ordre se fait sur son total. Absente : l'initiative calculée d'aujourd'hui.

**Limites** : 30 sortes de dés, 30 symboles, de 2 à 100 faces (répétitions comprises), 6 symboles différents par face et 10 de chaque, valeurs à ±1 000, 100 dés par lancer, 12 paramètres et 12 résultats par jet, 50 tables de 200 lignes, 12 valeurs d'arme, 6 effets par palier. Les plafonds généraux (8 Mo, 2 000 formules, textes) ne bougent pas. L'ordre des sections ne compte pas : toutes les clés sont relevées avant la première vérification, comme aujourd'hui.

**Non-fuite.** Partent chez les joueurs et sur l'afficheur : `symboles` et `des` (il faut les dessiner), le nom des `tests`, les tables `joueurs`. Restent chez le MJ : les autres tables et leurs lignes, `effets`, `encaissement`, `parametres` d'une attaque, `valeurs_arme` d'un adversaire, et `combat` comme aujourd'hui. Un jet caché ne part toujours pas. L'afficheur montre les dés et résultats d'un jet public ; jamais l'encaissement chiffré d'un adversaire. Un marqueur par ajout dans `TestFeuilleChampMJSansFuite`, et un test sur l'afficheur.

**Valeur jamais fournie** (décision du MJ). Une formule qui lit une valeur que rien ne donne à cet endroit (`difficulte` dans une attaque) est refusée à l'import, jamais comptée 0. Ce que chaque endroit donne à son jet :

| Endroit | Valeurs données |
|---|---|
| attaque | `bonus`, `valeur`, `divers`, `crit`, `defense` (avec `contre`) |
| défense opposée | `bonus`, `valeur`, `divers` |
| test | `bonus`, `valeur`, `divers`, `difficulte` ; `carac` et `mod` s'il a une caractéristique associée (`avec`, ou `sur` les caractéristiques ; `liee` : si chaque compétence déclarée a la sienne) |
| sauvegarde, perte | `bonus`, `valeur`, `divers`, `difficulte` |

`comp` et `bonus_des` ne sont donnés nulle part : pour des dés en plus, un **paramètre du jet** (`parametres`, lu sous `p.<clé>`), comme dans les exemples de dizaines de ce document, corrigés. Le message de refus donne la formule, la valeur, celles qu'on peut lire à cet endroit et la correction.

Seul l'**import d'un pack** refuse (fichier, univers créé avec un pack, pack repris d'un autre univers). Un pack déjà rangé garde exactement ses résultats et ses octets, à l'ouverture, par la synchronisation, par une sauvegarde ou un export JSON restaurés ; le MJ seul en est averti (tableau de bord et bibliothèque). Un test par chemin (`TestPackAverti*`). `outils/convertir_pack.py` n'écrit jamais une telle formule (`TestConversionJamaisRefusee`).

### Lot 2 : génération par une IA

Aucune clé nouvelle dans le pack, seulement son import.

- **`exemples/GUIDE-IA.md`**, à donner seul avec le livre : format complet, marche à suivre chapitre par chapitre, relevé des faces de dés (compter les faces, vérifier leur somme), questions à poser plutôt que deviner, descriptions courtes et reformulées, contrôle des chiffres en fin de travail. Un test vérifie que chaque extrait est un pack accepté et que toute clé du format y figure : le guide ne peut pas prendre de retard.
- **Toutes les erreurs d'un coup** (200 au plus), au lieu de la première. Une erreur qui découle d'une autre n'est pas répétée. Un JSON mal formé reste une erreur seule : rien ne se lit après.

```jsonc
// POST /api/pack/import → 422
{"detail": "3 erreurs dans ce pack.", "erreurs": [
  {"fichier": "regles.json", "chemin": "jets.0.des.1.de", "message": "dé « brumes » inconnu", "attendu": "une clé de « des » : brume, veille", "recu": "brumes"}]}
```

- **« Copier pour l'IA »** : un texte prêt à coller (consigne, puis chaque erreur avec son endroit, ce qui a été lu et ce qui est attendu).
- **Plusieurs fichiers** : chacun est un `cof-dm-pack` avec la même `cle` et une `partie`, `regles`, `elements` ou `creatures` (le bestiaire, importé séparément jusqu'ici). Une section présente deux fois est refusée, sauf `parcours.elements` et les créatures, qui s'ajoutent. L'ensemble est vérifié avant d'écrire quoi que ce soit : tout entre, ou rien. 20 fichiers et 8 Mo en tout.

```jsonc
{"format": "cof-dm-pack", "version": 1, "cle": "brumes", "titre": "Brumes", "partie": "elements", "parcours": {"elements": []}}
```

**Tel que codé (lot 2, modèle 25).** Écarts et précisions :

- **Un seul validateur** : `pack.Lire` et `pack.Examiner` suivent le même chemin ; le premier s'arrête à la première erreur, le second les relève toutes (`internal/pack/releve.go`, `ensemble.go`). `TestExaminerCommeLire` : ce que l'un refuse, l'autre aussi, et un pack accepté donne les mêmes octets. Un pack déjà rangé passe toujours par `LireRange`.
- **Erreur dérivée** : une clé, une section ou une valeur en faute est notée une fois ; ce qui la cite ensuite se tait. La même faute à plusieurs endroits est groupée (`aussi`, 20 au plus).
- **Créatures** vérifiées contre les règles, même si celles-ci ont des erreurs : seules les sections en faute ne servent pas à les juger (`Ensemble.Sure`). Restent pour l'import suivant, dans ce cas : les paliers et les formules d'une perte ou d'une difficulté de zone, et les tables d'une attaque si les jets ou les tables ont une faute. Elles sont plus strictes qu'à l'import d'un bestiaire seul : un type d'attaque, une valeur ou une jauge que le pack ne connaît pas est refusé, au lieu d'être gardé sans effet.
- **Enveloppe** `{"fichiers": [{"nom", "texte"}]}` : les textes voyagent tels quels, pour nommer le fichier illisible et relever une clé en double.
- **Le guide** est servi par l'application (`GET /guide-ia.md`), celui de sa version. `TestGuideIA` importe chaque extrait et vérifie, par réflexion sur le format, que toute clé est montrée et nommée.

**Les fichiers d'un jeu (suite du lot 2, modèle 26, décisions du MJ du 24 décembre 2026).**

| Fichier | `partie` | Combien | Contenu |
|---|---|---|---|
| Règles | `regles` | un par jeu | toutes les règles, les éléments et l'équipement du livre de base |
| Bestiaire | `bestiaire` | un par jeu | les monstres de tous les livres, écrits avec les clés des règles |
| Extra | `extra` | libre | éléments et équipement d'un supplément ; jamais un monstre (bestiaire), jamais une règle nouvelle (règles) |

```jsonc
{"format": "cof-dm-pack", "version": 1, "cle": "jeu", "titre": "Jeu", "partie": "extra", "extra": {"cle": "suppl", "nom": "Supplément"},
 "parcours": {"elements": []},
 "equipement": [{"ref": "…", "nom": "Gaffe", "categorie": "Armes", "prix": {"<monnaie>": 4}, "description": "…", "livre": "…", "page": 9,
                 "emplacement": "…", "bonus": [], "arme": {"type": "<attaque>", "dm": "1d8"}}],
 "exemples": [{"nom": "…", "genre": "pj|jet|attaque|repos|niveau", "origine": "livre|calcule", "page": 12, "pj": {}, "attendu": {"v.x": 12}}],
 "a_la_main": [{"titre": "…", "texte": "…", "page": 13}],
 "attendus": {"equipement": 1}}
```

- **Rangement** : tout reste dans le pack de l'univers (`bestiaire`, `extras`, `equipement`, `exemples`, `a_la_main` dans le réglage `pack` ; éléments et monstres un par un, avec leur extra et l'empreinte reçue). La synchronisation, les limites et le validateur unique les comprennent donc d'office. `partie` ne se lit qu'à l'import ; les anciennes parties `elements` et `creatures` sont toujours acceptées.
- **Réimport** : ajoute, met à jour par `ref` sinon par nom, ne retire rien. L'empreinte du contenu reçu dit ce que le MJ a changé depuis : gardé, sauf s'il choisit de remplacer. Sans empreinte (importé avant le modèle 26), « peut-être modifié », gardé aussi.
- **Règles remplacées** : bestiaire, extras et PJ restent. Une clé dont un monstre ou une feuille se sert et qui disparaît : liste, puis confirmation. Un élément ou un objet gardé que les nouvelles règles n'acceptent plus : refus, avec la liste.
- **Extra retiré** seulement si aucun PJ ne s'en sert. L'équipement d'une feuille est une copie : il ne retient rien.
- **Exemples** (`internal/serveur/controle.go`) : rejoués par la vraie feuille, le vrai jet et le vrai combat sur des états jetables, aux dés donnés (`combat.Etat.Tireur`) ; un dé en trop ou manquant se dit. Seules leur forme et leurs limites peuvent faire refuser un fichier ; une clé inconnue ou un écart, jamais.
- **Exemples et `a_la_main`** : au MJ (et à l'auditeur, en lecture) seulement, absents du pack envoyé aux joueurs et de `GET /api/pack`.
- **Limites** : 100 extras, 3 000 objets, 500 exemples, 500 règles à la main. Les exemples ne jouent ni les dés qu'on choisit, ni un encaissement obligatoire ; une zone, sur une cible à la fois.
- **Conflit connu** : deux postes hors connexion qui importent chacun un extra se heurtent sur le réglage « pack » ; le MJ choisit l'un des deux, puis réimporte l'autre.

### Lot 3 : création d'un personnage

`creation.etapes`, dans l'ordre voulu. Sans la section, l'assistant en déduit de quoi remplir la feuille : parcours, caractéristiques, champs, compétences, récapitulatif.

| `genre` | Ce qu'on y fait |
|---|---|
| `parcours` | choisir un ou plusieurs éléments d'un `type` ; leurs `champs` se posent, leurs `modificateurs` sont proposés |
| `caracteristiques` | par une des `methodes` : `tirage` (notation, `repartir`), `tableau` (valeurs à placer), `points` (`budget`, `cout`), `saisie` |
| `competences`, `rangs` | dépenser un `budget`, avec `cout` et `max` par valeur |
| `champs`, `textes` | remplir les champs cités par `cles` |
| `equipement` | des objets et une bourse, donnés ou au choix |

```jsonc
"creation": {"etapes": [
  {"cle": "lignee", "nom": "D'où venez-vous ?", "genre": "parcours", "type": "origine", "nombre": 1, "aide": "Votre lignée change deux caractéristiques."},
  {"cle": "forces", "nom": "Vos forces", "genre": "caracteristiques", "methodes": [
    {"cle": "des", "nom": "Lancer les dés", "genre": "tirage", "des": "2d6+4", "repartir": true},
    {"cle": "points", "nom": "Répartir des points", "genre": "points", "budget": "20", "cout": "valeur - 6", "min": 6, "max": 16}]},
  {"cle": "talents", "nom": "Vos talents", "genre": "competences", "budget": "4 + mod.esprit", "cout": "1", "max": "3"},
  {"cle": "sac", "nom": "Votre équipement", "genre": "equipement", "bourse": {"ecu": "2d6"}, "choix": [{"nombre": 1, "objets": ["Lanterne", "Corde"]}]}]}
```

Le serveur calcule et vérifie chaque étape ; l'écran n'évalue rien. Rien ne s'écrit avant la fin. Une étape peut toujours être passée ou corrigée à la main par le MJ, qui a le dernier mot. Un champ `mj` n'apparaît jamais à un joueur, budget compris.

### Versions et reprise

| Lot | Branche | `VersionModele` | `versionDonnees` |
|---|---|---|---|
| 1A « dés et tests » (étapes A à C) | `feat/des-du-pack` | 24 (pack, réserve commune) | 11 |
| 1B « combat » (étapes D et E) | `feat/combat-du-pack` | 25 (`valeurs_arme` des attaques et des objets) | 11 |
| 2 | `feat/pack-par-ia` | 26 (extras, équipement, exemples, à la main) | 11 |
| 3 | `feat/creation-pj` | 27 (section `creation`) | 11 |

`versionDonnees` ne monte pas : tout est ajout, une clé absente garde le comportement d'avant, aucune donnée rangée ne change de sens. Pas de reprise, donc pas de copie avant reprise pour la bêta 3 elle-même ; un univers de la bêta 1 garde la sienne (10 → 11). Le `version` du pack reste 1. Si un ajout obligeait à changer une donnée rangée, ce serait un arrêt et une question. Un pack de la bêta 3 est refusé par un poste en bêta 2 (modèle plus récent), des deux côtés, sans rien changer.

La réserve commune (`combat.reserves`) voyage avec l'univers : une valeur par univers, que le MJ remet à zéro d'un geste. Elle entre dans le modèle 24.

### Étapes

Commit poussé, CI verte et références COF inchangées à chaque étape ; au premier chiffre qui bouge, arrêt.

1. **Lot 1, A** : un seul analyseur de notation, qui donne exactement les résultats des deux anciens (références COF comprises, et comparaison avec une copie des anciens gardée dans les tests), puis dés du pack, `!`, conversions.
2. **Lot 1, B** : le moteur de jet : `symb`, `des`, `resultats`, `compte`, `parametres`, choix, dé soustrait, montant libre.
3. **Lot 1, C** : `tests` hors combat et en combat ; `effets` ; tables ; lanceur du MJ et des joueurs, afficheur.
4. **Lot 1, D** : dégâts, valeurs d'arme, encaissement, initiative lancée, repos et montée de niveau.
5. **Lot 1, E** : seize packs d'essai inventés, réduits au strict nécessaire (`internal/pack/testdata/jeux/`, clés neutres), joués par un seul parcours de test commun (création de la feuille, test, combat, repos), dans cet ordre : Cthulhu, Naheulbeuk, D&D 5e, Warhammer, Genesys, Vampire, puis les autres. La PR 1A s'ouvre après l'étape C, la 1B après l'étape E, chacune avec écrans, documentation et relecture.
6. **Lot 2** : toutes les erreurs, plusieurs fichiers, écran d'import, puis le guide, essayé en écrivant un pack inventé avec lui seul.
7. **Lot 3** : moteur de création, écran, étape `creation` ajoutée aux packs d'essai et au guide.

### Questions au MJ

**Réponses du 24 décembre 2026** : toutes les recommandations acceptées, sauf ce qui suit, déjà reporté ci-dessus : 2 (combat jamais touché, difficulté montrée seulement si publique, fréquence limitée), 3 (remise à zéro d'un geste), 7 (deux PR empilées, 1A et 1B).

1. **Ajouts au-delà de la demande.** L'épreuve en montre dix qui reviennent souvent : `tests` (16 jeux), `valeurs_arme` (10), `effets` d'un palier (8), initiative lancée (7), jauge visée par une attaque (6), dés en plus par palier (4), paramètres du jet (3), armure qui s'use, `si_palier`, `compte`. *Recommandation : tous les prendre dans le lot 1. Sans `tests`, un jeu d'enquête ou narratif n'a rien à lancer hors combat.*
2. **Test lancé par un joueur** depuis sa feuille. *Recommandation : oui, comme un jet de dés public. Sans difficulté annoncée, il montre le résultat et laisse le MJ juger ; ce que le verdict change à une jauge s'applique seulement si sa feuille est déverrouillée, sinon c'est proposé au MJ. C'est une écriture de plus ouverte aux joueurs.*
3. **Réserve commune de la table ou du MJ** (6 jeux). *Recommandation : oui, en petit : `combat.reserves` (nom, maximum, visible des joueurs ou non), une valeur par univers, que les effets d'un palier peuvent changer. Une valeur par univers et non par campagne, pour respecter « pas d'état par campagne ».*
4. **Expérience dépensée** (12 jeux). *Recommandation : 1.9. Une jauge « expérience » et la saisie à la main suffisent pour jouer ; l'assistant du lot 3 donnera la mécanique des budgets, à reprendre alors.*
5. **Qui utilise l'assistant de création.** *Recommandation : le MJ toujours ; un joueur seulement pour le PJ que le MJ lui a donné, avec l'édition ouverte et une feuille encore vide, comme pour ses écritures actuelles.*
6. **Effets et tables : appliqués seuls ou validés.** *Recommandation : un effet de palier part avec « Appliquer », une ligne de table est toujours validée par le MJ. « Annuler » rend tout.*
7. **Taille du lot 1.** *Recommandation : une seule branche et une seule PR, comme demandé, mais livrée en cinq étapes relisables une par une. Elle sera nettement plus grosse que les PR 99 à 102 ; la couper en deux PR (dés et tests, puis combat) se ferait entre les étapes 3 et 4.*
8. **Éditions** : celles retenues ci-dessus conviennent-elles ? *Recommandation : oui ; le format vise des mécaniques, une autre édition ne changerait que le pack d'essai.*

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
| **5. `feat/moteur-d100`** | deux packs inventés d100 dans `exemples/` | `internal/jets` (`dizaines`, `opposition`, localisation), `pack/{pack,jets,valider}.go`, `combat/{attaque,epreuve,regles,vue,combat,des}.go`, `fiches/feuille.go` (crit), `store/{reparer,versions,store}.go`, `serveur/{combats,feuille,pack,pagejoueurs}.go`, `outils/convertir_pack.py` ; `views/combat.js`, `afficheur.js`, `feuille.js` | |

Le pipeline du lot 3 est complet dès le départ, sauf `dizaines` et `opposition`, qui n'ont d'usage qu'au lot 5. Les quatre familles y ont chacune un test, même si seul le d20 sert alors en combat.

**Fait au lot 2** (23 décembre 2026, à essayer) : la feuille range ses valeurs par clés du pack et le serveur les calcule (`fiches/derivees.go`) ; compétences, groupes de cibles et bornes de champ ; repos calculé par le serveur ; bonus, effets, objets et caractéristiques des monstres désignés par ces clés ; `FeuilleAncienne` supprimée ; `VersionModele` 17, `versionDonnees` 9. La mise en page `feuille.pages` (et `js/blocs.js`) passe au **lot 4**. Le combat et les attaques C, D, M restent au lot 3 : un pack hors famille COF a sa feuille, pas de combat.

**Passerelle provisoire.** `internal/regles` et `internal/reference` disparaissent au lot 1. La feuille et le combat ne passent aux tables qu'aux lots 2 et 3 : d'ici là, `FeuilleAncienne` et `CombatAncien` déduisent du pack les structures qu'ils lisent (`internal/pack/ancien`). Elles ne valent que pour un pack de la famille COF, et refusent toute formule que l'ancien code ne sait pas calculer à l'identique. `FeuilleAncienne` disparaît au lot 2, `CombatAncien` et le paquet `ancien` au lot 3.

**Fait au lot 3** (23 décembre 2026, à essayer) : la passerelle a disparu (`CombatAncien`, `internal/pack/ancien`, `passerelle*.go`) ; jets par `internal/jets` ; combat, monstres et écrans par clés du pack ; `combat.test`, `attaques[].contre`, `combat.ressources`, `combat.afficheur` ; mini-pack embarqué pour un univers sans pack ; `VersionModele` 18, `versionDonnees` 10. En combat, un jet doit avoir un seuil et garder un seul dé : une autre attaque est refusée seule, avec sa raison. Le dégât d'un palier porte sur le total, les dés ou leur maximum.

**Critère de fin du lot 3** : les références du préalable passent à l'identique, chiffres et verdicts. Seule exception, voulue par le MJ : un point de chance est refusé sur une attaque en échec naturel. Le texte du journal peut changer de mots, pas de nombres.

## Conversion des univers existants

Un univers et le fichier de règles dont il vient peuvent avoir divergé, chacun avec des parties que l'autre n'a pas. Le script lit donc **les deux sources** : pour les règles, le fichier l'emporte champ par champ et l'univers ne donne que ce qui y manque (décision du MJ) ; pour les profils, peuples et voies, l'univers l'emporte, car il porte les éléments maison. Son rapport dit d'où vient chaque champ.

`outils/convertir_pack.py` (bibliothèque standard) lit l'univers et le fichier de règles **sans les modifier**. Il écrit un pack, puis une **copie** convertie du `.cofdm` (pack, parcours, feuilles, bonus des objets). Il marche pour tout univers. L'application, elle, ne convertit rien : un univers ancien est refusé avec un message clair, sans être modifié.

Le format bouge aux lots 1, 2 et 3. Le script suit chaque lot, mais la conversion pour de bon ne se fait **qu'une fois, après le lot 3**, depuis les originaux. D'ici là, sa production reste en 1.7.2.

**Après cette conversion**, toute évolution du format rangé se fait seule à l'ouverture de l'univers, après une sauvegarde automatique, sans repasser par le script (décision du MJ, 23 décembre 2026).

## Conséquences

- **Gagné** : un jeu de plus est un fichier. Les listes de caractéristiques recopiées disparaissent, les sept du frontend comprises.
- **Perdu** : le typage. Une faute de clé se voit à l'import du pack, plus à la compilation. D'où une validation stricte, avec chemins, et un pack inventé qui exerce toutes les sections.
- **Dépendance ajoutée** : `expr-lang/expr` 1.18.2 (MIT ; elle n'a tiré aucun autre module dans un projet d'essai), au cœur d'un serveur qui reçoit des fichiers. Ses failles deviennent les nôtres : la suivre.
- Un correctif urgent de la version stable part du tag `v1.7.2` (`main` porte déjà le pack système).

## Écarté

- **Un moteur par jeu, ou un par famille** : la chance, l'avantage, les états, la saisie de vrais dés et l'annulation seraient à refaire à chaque fois.
- **Des formules évaluées aussi dans le navigateur** : deux évaluateurs à garder d'accord.
- **Un langage de script embarqué** (Lua, JavaScript, Starlark) : plus puissant, mais des boucles, donc des délais à imposer.
- **Garder COF en dur à côté des packs** : deux chemins pour chaque écran et chaque calcul.

## Décisions du MJ (22 décembre 2026)

1. **Conversion et gel** : le MJ garde sa version stable (1.7.2) jusqu'à la 1.8.0, puis convertit une fois ses univers (bureau et serveur ensemble, liaison refaite).
2. **Champs du PJ** : le pack donne leur nom ou les masque (`niveau` compris), le schéma reste dans `internal/modele`. Le renommage des clés `peuple` et `profil` en `origine` et `metier`, d'abord prévu, est **abandonné** (23 décembre 2026) : `termes.origine` nomme `peuple`, `termes.metier` nomme `profil`. De même, `voies` ne devient pas `parcours`.
3. **Pack D&D 5e du lot 4** : hors du dépôt, avec les fichiers du MJ. Le dépôt reçoit un pack inventé de même mécanique.
4. **Lot 5** : jets, degrés, opposition et pertes de ressource. La localisation est seulement affichée ; ni armure par localisation, ni table de blessures critiques.
5. **Tests de référence** : au début du lot 1.
