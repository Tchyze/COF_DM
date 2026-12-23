# Écrire son pack système

Un **pack** est un fichier JSON qui décrit un jeu : ses caractéristiques, ses calculs, ses jets, ses classes, l'allure de sa feuille. COF DM ne contient aucune règle ; sans pack, un univers est en **mode libre** (le monde, les campagnes, les dés, sans feuille chiffrée).

`lanternes.json` est un jeu inventé, complet, à d20 : bonus de maîtrise, compétences et sauvegardes cochées, classes, emplacements de sorts, avantage et désavantage. Copiez-le et changez-le.

**L'essayer** : à la création d'un univers, « Importer un pack » ; ou, dans un univers existant, Paramètres → Bestiaire et règles → « Importer un pack système ». Activez ensuite les feuilles de personnage dans Paramètres → Fonctionnalités, si elles ne le sont pas.

**Droits** : les textes et les tables d'un livre appartiennent à son éditeur. Gardez pour vous un pack qui en reprend, et n'en proposez pas dans ce dépôt : il n'accepte que des packs inventés.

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

Ajoutez une section à la fois et réimportez : un import refusé ne change rien et dit où est l'erreur (`derivees.0.formule : nom inconnu…`). Réimporter met à jour sans doublon et garde les éléments maison. Ne changez plus `cle` une fois des feuilles remplies : c'est l'identité du système.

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
| `combat` | initiative, actions, états, ressources suivies | six états, dont l'avantage |
| `emplacements`, `listes`, `creatures`, `rencontre` | où se portent les objets, choix proposés, créateur de monstre, difficulté | les deux premières |

`monnaies` est accepté mais pas encore utilisé : la bourse compte des pièces d'or, d'argent et de cuivre.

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

- En combat, un jet se compare à un seuil et ne garde qu'un dé : ni réserve de dés, ni 2d6. Ces jets se décrivent, mais leur combat viendra plus tard.
- L'écran de combat ne propose pas de choisir une variante : l'avantage s'y pose comme un état, qui règle le jet (`"jets": {"attaque": {"variante": "avantage"}}`).
- Le test du combat porte sur une caractéristique ; la maîtrise d'une sauvegarde s'ajoute dans « divers ».

Ce qu'un pack ne peut pas dépasser : 8 Mo ; 4 Mo de textes, dont 512 Ko hors des éléments de parcours ; 5 000 éléments ; niveau 100. Les caractères invisibles (souvent collés depuis un PDF) sont refusés, avec l'endroit où ils se trouvent.

Le détail du format et des jets est dans [`docs/adr/0001-pack-systeme.md`](../docs/adr/0001-pack-systeme.md).
