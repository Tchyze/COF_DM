# Écrire les fichiers d'un jeu

Un **pack** est un fichier JSON qui décrit un jeu : ses caractéristiques, ses calculs, ses jets, ses classes, l'allure de sa feuille. COF DM ne contient aucune règle ; sans pack, un univers est en **mode libre** (le monde, les campagnes, les dés, sans feuille chiffrée).

`lanternes.json` est un jeu inventé, complet, à d20 : bonus de maîtrise, compétences et sauvegardes cochées, classes, emplacements de sorts, avantage et désavantage. Copiez-le et changez-le. Deux autres jeux inventés, plus petits, montrent le d100 « sous la valeur » :

- `veilleurs.json` (enquête) : réussites nette et éclatante par fractions de la valeur, dés d'aide et d'entrave, défense opposée au rang puis à la marge, et une jauge, le calme, que l'effroi fait baisser ;
- `compagnie.json` (mercenaires) : degrés de réussite par dizaines, trois défenses au choix, dégâts qui grandissent avec l'écart, zone touchée, protection différente quand il n'y a pas eu de jet.

**Le faire écrire par une IA** : donnez-lui [`GUIDE-IA.md`](GUIDE-IA.md) et votre livre de règles, rien d'autre. Elle rend les fichiers du jeu, et la liste de ce que le livre ne dit pas et des chiffres à relire. L'application donne aussi ce guide (Paramètres → Bestiaire et règles). Import refusé : « Copier pour l'IA », et collez-lui le texte.

**L'essayer** : à la création d'un univers, « Importer un pack » ; ou, dans un univers existant, Paramètres → Bestiaire et règles → « Importer… ». Activez ensuite les feuilles de personnage dans Paramètres → Fonctionnalités, si elles ne le sont pas.

**Droits** : les textes et les tables d'un livre appartiennent à son éditeur. Gardez pour vous un pack qui en reprend, et n'en proposez pas dans ce dépôt : il n'accepte que des packs inventés.

## Les trois sortes de fichiers

Tous citent la même `cle`, et disent leur sorte dans `partie`.

| `partie` | Combien | Ce qu'il porte |
|---|---|---|
| `regles` (ou absente) | un par jeu | les règles ; les classes, sorts et l'équipement du livre de base |
| `bestiaire` | un par jeu | les monstres (`monstres`), écrits avec les clés des règles |
| `extra` | autant qu'on veut | les éléments et l'équipement d'un supplément, avec `"extra": {"cle": "…", "nom": "…"}` ; ni monstre, ni règle nouvelle |

Les deux premiers suffisent pour jouer. Chacun peut porter `exemples` (des cas au résultat connu, rejoués à l'import : « attendu / obtenu ») et `a_la_main` (les règles que le format ne décrit pas). Un exemple complet de chaque est dans [`GUIDE-IA.md`](GUIDE-IA.md), parties 6 et 13.

## Commencer petit

Seuls `format`, `version`, `cle` et `titre` sont obligatoires. Ce pack-ci a déjà une feuille et un combat :

```json
{
  "format": "cof-dm-pack", "version": 1, "cle": "mon_jeu", "titre": "Mon jeu",
  "caracteristiques": [{"cle": "adresse", "nom": "Adresse", "defaut": 10, "mod": "div(valeur - 10, 2)"}],
  "ressources": [{"cle": "vie", "nom": "Vie", "role": "vie", "max_saisi": true, "defaut": 8}],
  "derivees": [
    {"cle": "defense", "nom": "Défense", "formule": "10 + mod.adresse", "divers": true},
    {"cle": "att", "nom": "Attaque", "formule": "niveau + mod.adresse"}
  ],
  "jets": [{"cle": "d20", "des": [{"nombre": "1", "faces": "20"}], "modificateur": "bonus + divers", "seuil": "defense"}],
  "attaques": [{"cle": "arme", "nom": "Arme", "jet": "d20", "bonus": "v.att", "contre": "cible.v.defense"}],
  "combat": {"initiative": "mod.adresse"}
}
```

Ajoutez une section à la fois et réimportez : un import refusé ne change rien et dit toutes les erreurs d'un coup, chacune avec son endroit (`derivees.0.formule`). Réimporter met à jour sans doublon et garde les éléments maison. Ne changez plus `cle` une fois des feuilles remplies : c'est l'identité du système.

## Les sections

| Section | Ce qu'elle décrit | Dans `lanternes.json` |
|---|---|---|
| `termes` | le nom du peuple, du profil et du niveau sur la fiche PJ ; `""` masque le champ | Rivage, Classe |
| `caracteristiques` | valeurs saisies, et leur modificateur (`mod`) | six |
| `ressources` | jauges : maximum saisi (`max_saisi`) ou calculé (`max`) ; `role: "vie"` pour la vie | les emplacements de sorts (`huile_1`…) suivent le niveau et la classe |
| `champs` | autres saisies : `nombre`, `texte`, `choix`, `de`, `coche`, `carac` ; `"mj": true` le cache aux joueurs | `huile`, que la classe remplit |
| `derivees` | valeurs calculées ; `divers` ajoute une saisie libre, `si` les fait disparaître | la maîtrise, la défense |
| `competences` | `saisie` : `points`, `coche` ou `aucune` ; dans `base`, `saisie` vaut 1 si la case est cochée | compétences et sauvegardes |
| `groupes` | plusieurs valeurs qu'un seul bonus change | toutes les sauvegardes |
| `jets`, `attaques` | les dés, le seuil, les paliers, les variantes, les dépenses | avantage, coup critique sur les dés seuls |
| `parcours` | classes, origines, voies, et leurs capacités par rang ; `champs` remplit des champs de la feuille | trois classes, trois savoir-faire |
| `progression`, `repos` | ce que donne un niveau, ce que rend un repos | un dé de vie par niveau |
| `feuille` | la mise en page | trois onglets |
| `combat` | initiative, actions, états, ressources suivies, sauvegardes, pertes | six états, dont l'avantage ; six sauvegardes |
| `combat.types_degats`, `combat.modes_degats` | types de dégâts et ce qu'une résistance leur fait | quatre types ; amorti, tenace, fragile, insensible |
| `equipement` | le catalogue d'armes, d'armures et d'objets, copié sur la feuille quand on y choisit | voir le guide, partie 9 |
| `emplacements`, `listes`, `creatures`, `rencontre` | où se portent les objets, choix proposés, créateur de monstre, difficulté | les deux premières |

## Les monnaies

`monnaies` dit en quoi comptent la bourse, le pot commun et le butin : `cle`, `nom`, `vaut` (sa valeur dans la plus petite, 1 au moins) et, si l'on veut, `abrege`, qui suit les montants dans les textes (sinon le nom). Sans la section, ce sont `po`, `pa` et `pc`.

```jsonc
"monnaies": [{"cle": "dollar", "nom": "Dollar", "abrege": "$", "vaut": 100}, {"cle": "cent", "nom": "Cent", "abrege": "c", "vaut": 1}]
```

Les montants sont entiers et il n'y a pas de change : un partage se fait monnaie par monnaie, `vaut` ne sert qu'à afficher un total. Changer de pack ne perd rien : un montant rangé sous une monnaie disparue est gardé, signalé au MJ, et jamais montré aux joueurs.

## Un jeu en d100, ou à défense opposée

- **Sous la valeur** : `"sens": "au_plus"` et `"seuil": "valeur + divers"`. L'attaque donne `valeur` par sa formule `bonus`.
- **Degrés** : des `paliers` qui comparent `total` à `seuil` (`total <= div(seuil, 2)`), ou une `marge` écrite par vous (`div(seuil, 10) - div(total, 10)`). `dizaine` et `unite` lisent les chiffres du dé.
- **Défense opposée** : `opposition` dans le jet (ce qu'on compare, à qui va l'égalité) et `defenses` dans l'attaque. Le MJ choisit la défense, ou aucune.
- **Dégâts selon le jet** : `degats_jet` dans l'attaque lit `marge`, `ecart` ou `rang_jet`.
- **Variantes** : des cases à cocher sur chaque jet ; un état peut les cocher d'avance. `annule` nomme celles qui se neutralisent.
- **Sauvegardes** : `combat.sauvegardes`, un jet contre la difficulté que dit le MJ, demandé à plusieurs combattants à la fois.
- **Pertes** : `combat.pertes`, un jet qui fait baisser une ressource (sang-froid, moral…). Le montant n'est pas dans le pack : le MJ le saisit, ou le range sur la créature du bestiaire.

## Types de dégâts et résistances

- **Types** : `combat.types_degats` (`cle`, `nom`). **Modes** : `combat.modes_degats` (`cle`, `nom`, `formule`), appliqués dans l'ordre écrit ; la formule lit `degats` et `valeur` seulement, et le résultat ne descend pas sous 0. La clé `aucun` est réservée.
- **Attaques** : `attaques[].type_degats` donne le type par défaut. L'action d'une capacité prend `type_degats` et des dégâts en plus, `parts` (`[{"dm": "1d6", "type_degats": "suie"}]`, 10 au plus) ; `"aucun"` veut dire « sans type », même si l'attaque a un défaut.
- **Résistances** : un bonus sur `resiste.<type>.<mode>` (une capacité, un état, un objet porté, un effet), la formule donnant `valeur`. Exception au cumul : un même mode sur un même type ne compte qu'une fois, avec la plus grande valeur. Les monstres et les feuilles en saisissent aussi.
- **Calcul** : critique sur chaque part, puis les modes de son type, puis la somme, puis `combat.reduction` une seule fois.

## Effets de zone

`zone`, dans l'action d'une capacité (ou sur l'attaque d'un monstre, dans le bestiaire), vise plusieurs combattants d'un coup. Tout y est facultatif :

| Clé | Ce qu'elle dit | Sans elle |
|---|---|---|
| `cibles_max` | cibles au plus, de 1 à 20 | 20 |
| `jet` | `commun` (un jet d'attaque comparé à chaque cible) ou `chaque` ; sans attaque, ignoré | `chaque` |
| `degats` | `commun` (les dés lancés une fois) ou `chaque` | `commun` |
| `sauvegarde`, `difficulte` | une clé de `combat.sauvegardes` et une formule qui ne lit que l'attaquant (`att.…`) ; l'une ne va pas sans l'autre | pas de sauvegarde |
| `si_reussie` | un mode de `combat.modes_degats`, appliqué avec `valeur` 0 à qui réussit, ou `aucun` | `aucun` : aucun dégât |

Dans `lanternes.json`, « Brasier » : une sauvegarde pour chacun, moitié pour qui réussit. Dans `compagnie.json`, « Grand fauchage » : un seul jet, chaque cible y oppose sa défense.

## Les formules

Du texte : `+ - * /`, comparaisons, `&&`, `||`, `!`, `condition ? a : b`, et `min`, `max`, `abs`, `div` (division arrondie vers le bas), `ceil`, `mod_de`. Elles lisent `niveau`, `rang`, `carac.x`, `mod.x`, `comp.x`, `v.x` (valeur dérivée), `champ.x`, `ressource.x.max`. Le résultat est un entier.

- Un **bonus** (capacité, état) ne lit aucune valeur calculée `v.x` : récrivez-y la formule, comme le fait « Pas feutré » pour la maîtrise.
- Une valeur ne peut pas dépendre d'elle-même : un cycle est refusé à l'import.
- `mod_de(champ.x)` : le modificateur de la caractéristique que désigne un champ de genre `carac`.

## La mise en page

`feuille.pages` : des pages (en onglets s'il y en a plusieurs), faites de colonnes, faites de blocs. Sur un téléphone, les colonnes s'empilent. Elle vaut pour la lecture ; le formulaire « Modifier » garde son ordre.

| Blocs | |
|---|---|
| `caracteristiques`, `ressources`, `derivees`, `attaques`, `competences`, `champs` | `cles` : lesquels, dans quel ordre ; sans `cles`, tous |
| `parcours` | avec son `type` |
| `texte` | avec son `champ`, de genre `texte` |
| `inventaire`, `monnaies`, `identite`, `capacites`, `effets`, `utilisations`, `niveaux`, `repos`, `notes` | remplis par l'application, une fois chacun |

`titre` renomme un bloc. **Ce que vous ne placez pas s'affiche à la fin**, sauf ce que `masques` nomme (mêmes blocs, `cles` comprises). Une clé placée nommément l'emporte sur un masque ; un bloc sans `cles` laisse les clés masquées. Le MJ est prévenu quand un bloc masqué est rempli. Les notes du MJ et les champs `mj` ne partent jamais chez les joueurs, quoi que dise le pack.

## Limites actuelles

- Le test du combat porte sur une caractéristique ; pour une compétence, ajoutez la différence dans « divers », ou déclarez une sauvegarde.
- La zone touchée est donnée pour information : l'application ne retire rien par membre et ne connaît pas d'armure par zone.

Ce qu'un pack ne peut pas dépasser : 8 Mo ; 4 Mo de textes, dont 512 Ko hors des éléments, de l'équipement, des exemples et de `a_la_main` ; 5 000 éléments, 3 000 objets ; niveau 100. Les caractères invisibles (souvent collés depuis un PDF) sont refusés, avec l'endroit où ils se trouvent.

Le détail du format et des jets est dans [`docs/adr/0001-pack-systeme.md`](../docs/adr/0001-pack-systeme.md).
