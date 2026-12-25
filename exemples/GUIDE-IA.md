# Écrire les fichiers d'un jeu pour COF DM : guide pour une IA

Ce guide s'adresse à toi, l'IA. Une personne te le donne avec un livre de règles (ou des extraits). Ton travail : écrire en JSON les **fichiers de ce jeu**, que l'application COF DM importera pour tenir les feuilles de personnage et mener les combats : ses **règles**, son **bestiaire**, et au besoin des **extras** (partie 3). Ce guide suffit : tu n'as pas besoin de voir l'application ni son code. Tout ce qu'il ne cite pas n'existe pas : n'invente aucune clé.

La personne n'est sans doute pas informaticienne. Parle-lui du jeu, pas du JSON. Écris les fichiers dans la langue du livre ; les clés du format, elles, sont en français et ne se traduisent pas.

## 1. Les règles à tenir

1. **N'invente rien.** Chaque nombre, chaque formule, chaque nom vient du livre fourni. Ce qui n'y est pas, ce qui est illisible ou se contredit ne se devine pas, même si tu connais le jeu par ailleurs ou si une valeur te paraît évidente.
2. **Signale ce que le livre ne dit pas.** Une question qui bloque (le jet de base, le calcul des points de vie…) : pose-la, puis attends ; si la personne ne peut pas répondre, continue sans ce qui en dépend et mets la question en tête de ton compte rendu. Le reste : laisse la valeur dehors, continue, et inscris-la dans la liste « Ce que le livre ne dit pas » de ton compte rendu (partie 15).
3. **Ne remplis pas un trou en silence.** Un champ facultatif inconnu s'omet. Un champ obligatoire inconnu : n'écris pas l'élément qui le demande, et dis-le. **Le livre donne deux valeurs différentes** : garde celle de la description complète, écris l'autre dans les `notes` ou la `description` de l'élément, et mets-la en tête de ton compte rendu.
4. **Dis ce que le format ne sait pas faire.** Une règle qui n'entre dans aucune clé de ce guide va dans **`a_la_main`** (partie 13) : un titre, deux ou trois phrases, la page. La personne la lira pendant la partie. Ne la tords pas pour la faire entrer, et **n'en laisse aucune de côté en silence**.
5. **Reformule.** Pour les capacités, états et créatures : une ou deux phrases à toi, qui gardent la règle et ses chiffres, pas le texte du livre. Les fichiers restent chez la personne, pour sa table.
6. **Relis les chiffres.** Une fois fini, reprends chaque nombre et compare-le au livre, puis donne la liste de ceux qu'un humain doit relire (partie 15).

## 2. La marche à suivre

1. **Survole tout le livre.** Note où sont : les caractéristiques, le jet de base, les compétences, la santé, le combat, les états, les classes ou métiers, les capacités, la progression, le repos, l'équipement, les créatures.
2. **Réponds pour toi à cinq questions** : quels dés lance-t-on ? réussit-on en montant ou en descendant ? contre quoi (nombre fixe, valeur de la cible, jet opposé, nombre de succès) ? combien de degrés de réussite ? comment baisse la santé ? Si l'une reste sans réponse, demande.
3. **Écris d'abord le fichier de règles**, dans cet ordre : en-tête, `caracteristiques`, `ressources`, `champs`, `competences`, `derivees`, `jets`, `tests`, `attaques`, `combat`, `progression`, `repos`, `emplacements`, `monnaies`, `equipement` (**tout** celui du livre), `feuille`, puis `parcours` (classes, peuples, métiers, sorts, capacités, chapitre par chapitre), et ses `exemples` et `a_la_main` (partie 13). Peu de sections justes valent mieux que toutes à moitié.
4. **Puis le bestiaire et les extras, le fichier de règles sous les yeux** : ils n'emploient que ses clés, copiées à la lettre. Si tu ne l'as plus, demande-le à la personne (dans l'application, « Exporter » à côté de « Règles ») : n'en devine aucune.
5. **Donne à chaque fichier ses exemples de contrôle** (partie 13), et refais-en les calculs.
6. **Fais les contrôles de la partie 14**, puis rends les fichiers et le compte rendu de la partie 15.
7. **Si l'import est refusé, ou si un exemple ne tombe pas juste**, la personne te colle ce que dit l'application : voir la partie 16.

## 3. Les fichiers

Un jeu tient dans trois sortes de fichiers `.json`, en UTF-8. Les deux premières suffisent pour jouer.

| Sorte | `partie` | Combien | Ce qu'il porte |
|---|---|---|---|
| **Règles** | `regles` | une par jeu | les dés, les jets, le combat, les caractéristiques des personnages et des créatures ; les classes, peuples, métiers, sorts et capacités, et l'équipement **du livre de base** |
| **Bestiaire** | `bestiaire` | un par jeu | les créatures, de tous les livres, écrites avec les clés du fichier de règles |
| **Extra** | `extra` | autant qu'on veut, un par supplément | les classes, peuples, métiers, sorts, capacités et l'équipement **d'un supplément** |

Chacun commence par le même en-tête :

| Clé | |
|---|---|
| `format` | toujours `"cof-dm-pack"` |
| `version` | toujours `1` |
| `cle` | l'identité du jeu : la même dans tous ses fichiers, et à chaque nouvelle version |
| `titre` | le nom du jeu |
| `partie` | `regles`, `bestiaire` ou `extra` |
| `revision` | facultatif, texte : ta version de ce fichier |
| `extra` | dans un extra seulement : `{"cle": "passeurs", "nom": "Les Passeurs"}`, l'identité et le nom du supplément |

- **Règles** : toutes les sections de ce guide, sauf `monstres`.
- **Bestiaire** : l'en-tête, `"monstres": [ … ]`, ses `exemples` et `a_la_main`. Rien d'autre.
- **Extra** : l'en-tête, `"parcours": {"elements": [ … ]}`, `equipement`, ses `exemples` et `a_la_main`. Rien d'autre : les types d'éléments (`types`) sont ceux des règles.

**Un supplément apporte souvent de tout. Range chaque chose à sa place :**

- ses classes, peuples, sorts, objets : dans un **extra** à lui ;
- ses **créatures** : dans le **bestiaire** du jeu, jamais dans un extra. Rends un fichier `bestiaire` avec les seules créatures nouvelles : l'import les ajoute aux autres ;
- une **règle nouvelle** (une caractéristique, un jet, un type d'attaque ou de dégâts, un état, un type d'élément, une monnaie…) : dans le fichier de **règles**. Demande-le à la personne s'il te manque, complète-le, et rends-le en entier avec l'extra qui s'en sert. Un extra qui cite une clé absente des règles est refusé. Dis à la personne que cette règle vaudra pour tout le jeu (une jauge nouvelle apparaît sur toutes les feuilles). Ce que le supplément laisse à la table va dans l'`a_la_main` de l'extra.

La personne choisit ses fichiers **ensemble** dans l'application, dans n'importe quel ordre : tout est vérifié d'un coup, et tout entre ou rien. Un bestiaire ou un extra peut aussi venir seul, une fois les règles installées. Réimporter met à jour ce qui a la même `ref`, ajoute le reste, et **n'efface rien**.

**Ta réponse est trop courte pour un fichier ?** Rends-le en plusieurs morceaux, chacun un JSON complet avec le même en-tête (`extra` compris) : la personne les choisit ensemble, et l'application les réunit.

- Règles : des sections entières dans chaque morceau (`"partie": "regles"`), une section jamais coupée en deux. Seuls les éléments, l'équipement, les exemples et `a_la_main` se partagent, dans des morceaux `"partie": "elements"`, qui ne portent rien d'autre.
- Bestiaire, extra : les listes se suivent d'un morceau à l'autre.

Dis ce que le fichier porte en tout avec **`attendus`**, dans un seul de ses morceaux : `{"monstres": 42}` pour un bestiaire, `{"equipement": 60, "elements": {"<type>": 12}}` pour des règles ou un extra. L'application compare, et dit ce qui manque. Compte dans le livre, pas dans ton fichier.

**JSON strict** : guillemets droits `"`, pas de virgule finale, pas de commentaire, pas de `…` à la place d'un passage. Un nombre s'écrit sans guillemets, **mais une formule est toujours un texte**, même quand c'est un nombre : `"nombre": "1"` dans un jet. Retire les caractères invisibles et les traits d'union de coupure hérités d'un PDF. Un champ facultatif sans valeur s'omet ; pas de `null`.

**Une clé** (`cle`, et tout ce qui la cite) : minuscules sans accent, chiffres et `_`, en commençant par une lettre, 40 caractères au plus (20 pour un dé, un symbole ou un groupe de dés) ; ni `constructor`, ni `prototype`. Elle est unique dans sa liste. Les noms affichés (`nom`), eux, gardent accents et majuscules : 100 caractères au plus.

**Limites** : 20 fichiers et 8 Mo en tout ; 100 extras ; 5 000 éléments, 5 000 créatures, 500 exemples, 500 règles `a_la_main` ; 2 000 formules, bonus et effets compris ; 4 Mo de textes, dont 512 Ko hors des éléments, de l'équipement, des exemples et de `a_la_main` ; 20 000 caractères par texte. Une liste a 200 entrées au plus, sauf :

| Liste | Au plus |
|---|---|
| `equipement`, règles et suppléments ensemble | 3 000 |
| `tables`, zones d'une `localisation` | 50 |
| `des`, `symboles` | 30 |
| groupes de dés d'un jet | 10 |
| `parametres`, `resultats` d'un jet ; `valeurs_arme` ; `combat.reserves` | 12 |
| `effets` d'un palier, d'une attaque ou d'une ligne ; `occupe` | 6 |
| `parts` de dégâts, `combat.egalite`, `combat.budget` | 10 |
| `bonus` d'un rang ou d'un état, `cibles` d'un groupe | 40 |
| `infos` d'un élément ; `immediat` ; `feuille.pages` | 20 |
| `rangs` d'un élément | 30 |

Une notation de dés : 60 caractères, 100 dés. Une table en appelle une autre, cinq à la suite au plus.

## 4. Les formules

Une formule est un texte : `"10 + mod.agilite"`. Elle donne un nombre, ou vrai/faux pour une condition (`si`).

- **Opérateurs** : `+ - * /`, `< <= > >= == !=`, `&&` (et), `||` (ou), `!` (non), `condition ? a : b`, parenthèses. Pas de `%`, de `^` ni de `if`.
- **Fonctions, et aucune autre** : `min(a, b)`, `max(a, b)`, `abs(a)`, `div(a, b)` (division arrondie vers le bas), `ceil(a)` (arrondi vers le haut), `mod_de(champ.x)` (modificateur de la caractéristique que désigne un champ de genre `carac`), `combien(n)` (dés gardés qui montrent `n` ; seulement dans `resultats`, `compte`, `marge`, `paliers` et `depenses` d'un jet).
- Le résultat est arrondi vers le bas. Des textes se comparent entre apostrophes : `champ.style == 'lourd'`. Une case à cocher vaut vrai ou faux : `champ.maudit ? 2 : 0`.
- 300 caractères, 20 parenthèses imbriquées et une centaine de noms, nombres et opérateurs au plus. **Pas de dés dans une formule** : `"1d6 + 2"` n'est pas une formule, c'est une *notation de dés* (partie 5).
- Pour lire un palier dans une table du livre, enchaîne : `"niveau >= 9 ? 3 : niveau >= 5 ? 2 : 1"`.

**Ce qu'une formule peut lire.** Le « contexte de la feuille », commun à presque toutes :

| Nom | |
|---|---|
| `niveau` | le niveau du personnage |
| `carac.x` | la caractéristique de clé `x` |
| `mod.x` | son modificateur ; seulement si elle a une formule `mod` |
| `comp.x`, `v.x`, `champ.x` | une compétence, une valeur dérivée, un champ |
| `ressource.x.actuel`, `ressource.x.max` | une jauge |

Un nom que rien ne déclare est refusé. Selon l'endroit, s'ajoutent ou se retirent :

| Endroit | Ce qu'il lit |
|---|---|
| `caracteristiques[].mod` | `valeur` seulement |
| `competences[].base` | la feuille ; et `saisie` (1 ou 0) si `"saisie": "coche"` |
| `derivees`, `ressources[].max`, `combat.initiative`, `egalite`, `sauvegardes[].bonus`, `pertes[].valeur` | la feuille |
| un **bonus** permanent, d'état ou d'effet | `niveau`, `rang`, `carac.x`, `mod.x`, `champ.x` ; **jamais** `v.x`, `comp.x` ni `ressource.x`. Sur `carac.x` : `niveau`, `rang`, `mod.x` seulement. Sur `champ.x` : aucun champ de genre `nombre` |
| `progression.cout_rang`, `rang_permis` | la feuille, `rang`, `origine` |
| `progression.gains[].formule` | la feuille ; `de_saisi` si `de` est donné |
| `repos[].cout`, `rend` | la feuille ; `de_lance` si `de` est donné |
| `attaques[].bonus`, `degats_plus`, `contre`, `defenses[].valeur` | la feuille (de l'attaquant), `att.…` (attaquant) et `cible.…` (cible), par exemple `cible.v.defense` ; `arme.x` |
| `attaques[].degats_jet` | comme au-dessus, et `rang_jet`, `total` ; `marge`, `ecart` si le jet a un seuil |
| `combat.reduction` | comme `degats_jet`, et `degats` |
| `combat.reduction_sans_jet` | la feuille, `att.…`, `cible.…`, `degats` |
| `zone.difficulte` | la feuille et `att.…`, jamais `cible.…` |
| `modes_degats[].formule` | `degats`, `valeur` seulement |
| `tables[].modificateur` | la feuille, `att.…`, `cible.…` |

Deux valeurs ne peuvent pas dépendre l'une de l'autre en rond.

**Ce que le format ne sait pas compter**, à signaler sans chercher de clé : le maximum d'une compétence ou les points dépensés pour elle, la répartition des points à la création, une dépense permise une seule fois par jet, une liste de difficultés types, la durée d'un combat en temps réel, les montures et véhicules, la fabrication.

## 5. Les notations de dés

Ailleurs que dans `jets`, des dés s'écrivent comme on les dit : `1d8+2`, `2d6-1`, `2d20kh1` (garder le plus haut ; `kl1` : le plus bas), `2d6!` (chaque dé au maximum se relance et s'ajoute), `1d8+2dveille` (un dé propre au jeu, par sa clé). Un nombre seul convient aussi : `"3"`. Jamais de nom de valeur (`1d6+mod.force` est refusé) : la part calculée va dans `degats_plus` de l'attaque ou dans un bonus.

C'est la forme attendue par : `dm`, `degats`, `soin`, `parts[].dm`, `effet.immediat[].formule`, `effet.recurrent.formule`, `tables[].des`, `lignes[].degats`, `paliers[].degats.plus`, et les montants d'une perte.

## 6. Un petit jeu complet

Ce jeu est inventé : pars de cette forme, pas de ses règles. Voici ses trois fichiers. Les extraits des parties suivantes s'ajoutent à eux.

### `regles.json`

```json
{
  "format": "cof-dm-pack", "version": 1, "cle": "verriers", "titre": "Les Verriers de Sel (exemple inventé)", "partie": "regles", "revision": "1",
  "termes": {"origine": "Rive", "metier": "Atelier", "niveau": "Rang"},
  "caracteristiques": [
    {"cle": "poigne", "nom": "Poigne", "abrege": "POI", "min": 1, "max": 9, "defaut": 3},
    {"cle": "doigte", "nom": "Doigté", "abrege": "DOI", "min": 1, "max": 9, "defaut": 3},
    {"cle": "flamme", "nom": "Flamme", "abrege": "FLA", "min": 1, "max": 9, "defaut": 3}
  ],
  "ressources": [
    {"cle": "sante", "nom": "Santé", "abrege": "SA", "role": "vie", "max": "8 + carac.poigne * 2 + niveau * 3", "depart": "max"},
    {"cle": "braise", "nom": "Braise", "max": "carac.flamme", "depart": "max"}
  ],
  "champs": [
    {"cle": "cuirasse", "nom": "Cuirasse", "genre": "nombre", "defaut": 0, "min": 0, "max": 6},
    {"cle": "serment", "nom": "Serment", "genre": "texte"}
  ],
  "competences": [
    {"cle": "soufflage", "nom": "Soufflage", "carac": "flamme"},
    {"cle": "escalade", "nom": "Escalade", "carac": "poigne"},
    {"cle": "guet", "nom": "Guet", "carac": "doigte"}
  ],
  "derivees": [
    {"cle": "esquive", "nom": "Esquive", "abrege": "ESQ", "formule": "8 + carac.doigte", "divers": true},
    {"cle": "att_lame", "nom": "Attaque à la lame", "formule": "carac.poigne + niveau", "divers": true},
    {"cle": "att_jet", "nom": "Attaque de jet", "formule": "carac.doigte + niveau", "divers": true}
  ],
  "jets": [
    {"cle": "attaque", "nom": "Attaque", "des": [{"nombre": "2", "faces": "10"}],
     "modificateur": "bonus + divers", "seuil": "defense",
     "paliers": [
       {"cle": "eclat", "nom": "Coup d'éclat", "si": "marge >= 8", "reussite": true, "rang": 2, "degats": {"facteur": 2, "sur": "des"}},
       {"cle": "touche", "nom": "Touché", "si": "reussi", "reussite": true, "rang": 1},
       {"cle": "rate", "nom": "Raté", "si": "true", "reussite": false, "rang": 0}]},
    {"cle": "epreuve", "nom": "Épreuve", "des": [{"nombre": "2", "faces": "10"}],
     "modificateur": "bonus + divers", "seuil": "difficulte",
     "paliers": [
       {"cle": "reussite", "nom": "Réussite", "si": "reussi", "reussite": true, "rang": 1},
       {"cle": "echec", "nom": "Échec", "si": "true", "reussite": false, "rang": 0}],
     "depenses": [{"cle": "attiser", "nom": "Attiser", "ressource": "braise", "cout": "1", "genre": "ajouter", "valeur": "3", "si": "!reussi"}]},
    {"cle": "epreuve_metier", "nom": "Épreuve de métier", "des": [{"nombre": "2", "faces": "10"}],
     "modificateur": "bonus + carac + divers", "seuil": "difficulte",
     "paliers": [
       {"cle": "reussite", "nom": "Réussite", "si": "reussi", "reussite": true, "rang": 1},
       {"cle": "echec", "nom": "Échec", "si": "true", "reussite": false, "rang": 0}]}
  ],
  "tests": [
    {"cle": "caracteristique", "nom": "Épreuve", "jet": "epreuve", "sur": "caracteristiques"},
    {"cle": "competence", "nom": "Épreuve de métier", "jet": "epreuve_metier", "sur": "competences", "avec": "liee"}
  ],
  "attaques": [
    {"cle": "lame", "nom": "Lame", "jet": "attaque", "bonus": "v.att_lame", "degats_plus": "carac.poigne", "contre": "cible.v.esquive"},
    {"cle": "jet", "nom": "Jet", "jet": "attaque", "bonus": "v.att_jet", "contre": "cible.v.esquive"}
  ],
  "combat": {
    "initiative": "carac.doigte + niveau", "egalite": ["camp", "carac.doigte"],
    "budget": [["attaque", "mouvement"], ["limitee"]],
    "reduction": "max(0, degats - cible.champ.cuirasse)",
    "test": {"jet": "epreuve"}, "ressources": ["braise"],
    "etats": [
      {"cle": "ebloui", "nom": "Ébloui", "description": "Voit mal : -2 en esquive et à l'attaque, jusqu'à la fin de son tour.",
       "bonus": [{"cible": "v.esquive", "valeur": "-2"}], "jets": {"attaque": {"modificateur": "-2"}}, "fin": "tour"}
    ]
  },
  "parcours": {
    "types": [
      {"cle": "rive", "nom": "Rive", "pluriel": "Rives", "champ_pj": "origine"},
      {"cle": "atelier", "nom": "Atelier", "pluriel": "Ateliers", "champ_pj": "metier"},
      {"cle": "geste", "nom": "Geste", "pluriel": "Gestes", "rang_max": 3, "plusieurs": true, "affichage": "grille"}
    ],
    "elements": [
      {"type": "rive", "ref": "rive-haute", "nom": "Rive haute", "description": "Ceux des falaises.", "modificateurs": {"poigne": 1, "flamme": -1}},
      {"type": "atelier", "ref": "atelier-souffleur", "nom": "Souffleur", "description": "Il façonne le verre brûlant.",
       "liens": ["geste:geste-four"], "champs": {"cuirasse": 1}, "infos": [{"nom": "Équipement", "texte": "Une canne, un tablier de cuir."}]},
      {"type": "geste", "ref": "geste-four", "nom": "Geste du four", "livre": "Livre inventé", "page": 12, "rangs": [
        {"nom": "Peau tannée", "texte": "+1 en cuirasse par rang.", "bonus": [{"cible": "champ.cuirasse", "valeur": "rang"}]},
        {"nom": "Crachat de verre", "texte": "Attaque de jet, 2d6 dégâts, pour 1 braise.", "limitee": true,
         "action": {"genre": "attaque", "cout": {"braise": 1}, "attaque": "jet", "degats": "2d6"}},
        {"nom": "Second souffle", "texte": "Une fois par jour, rend 1d10 de santé.",
         "utilisations": {"fois": 1, "par": "jour"}, "effet": {"immediat": [{"cible": "sante", "formule": "1d10"}]}}]}
    ]
  },
  "progression": {"niveau_max": 10, "points": 1, "cout_rang": "rang", "rang_permis": "rang * 3 - 2 <= niveau", "aide": "Un point de geste par rang."},
  "repos": [{"cle": "nuit", "nom": "Nuit de repos", "rend": {"sante": "5 + carac.poigne", "braise": "carac.flamme"}, "nouveau_jour": true}],
  "emplacements": [{"cle": "main", "nom": "Main", "nombre": 2}, {"cle": "deux_mains", "nom": "Deux mains", "occupe": ["main", "main"]}, {"cle": "corps", "nom": "Corps"}],
  "monnaies": [{"cle": "perle", "nom": "Perle", "abrege": "pl", "vaut": 10}, {"cle": "grain", "nom": "Grain", "abrege": "gr", "vaut": 1}],
  "equipement": [
    {"ref": "eq-couteau", "nom": "Couteau de verrier", "categorie": "Armes", "prix": {"grain": 4}, "livre": "Livre inventé", "page": 30, "emplacement": "main", "arme": {"type": "lame", "dm": "1d6"}},
    {"ref": "eq-corde", "nom": "Corde de chanvre", "categorie": "Voyage", "prix": {"grain": 2}, "description": "Dix mètres.", "livre": "Livre inventé", "page": 32}
  ],
  "feuille": {"pages": [
    {"titre": "Personnage", "colonnes": [
      [{"bloc": "caracteristiques"}, {"bloc": "ressources"}],
      [{"bloc": "derivees"}, {"bloc": "attaques"}, {"bloc": "competences"}]]},
    {"titre": "Gestes et sac", "colonnes": [
      [{"bloc": "parcours", "type": "geste"}, {"bloc": "capacites"}],
      [{"bloc": "inventaire"}, {"bloc": "monnaies"}, {"bloc": "texte", "champ": "serment"}]]}]},
  "a_la_main": [
    {"titre": "Le verre qui casse", "texte": "Sur un double 1 au souffle, la pièce éclate : chacun autour du four perd 1 de santé, et l'ouvrage est à refaire.", "livre": "Livre inventé", "page": 15},
    {"titre": "Poursuites", "texte": "Chacun lance une épreuve d'escalade par tour ; trois réussites d'avance, et le fuyard s'échappe.", "livre": "Livre inventé", "page": 23}
  ],
  "attendus": {"equipement": 2, "elements": {"rive": 1, "atelier": 1, "geste": 1}},
  "exemples": [
    {"nom": "La souffleuse du chapitre 1", "genre": "pj", "origine": "livre", "livre": "Livre inventé", "page": 8,
     "pj": {"niveau": 2, "carac": {"poigne": 4, "doigte": 3, "flamme": 3}, "parcours": [{"element": "atelier-souffleur"}, {"element": "geste-four", "rang": 1}]},
     "attendu": {"ressource.sante.max": 22, "v.esquive": 11, "v.att_lame": 6, "champ.cuirasse": 2}},
    {"nom": "Souffler une coupe", "genre": "jet", "origine": "livre", "livre": "Livre inventé", "page": 14,
     "pj": {"carac": {"flamme": 3}, "competences": {"soufflage": 2}}, "test": "competence", "competence": "soufflage", "difficulte": 15, "des": [7, 6],
     "attendu": {"total": 18, "palier": "reussite"}},
    {"nom": "Un coup d'éclat", "genre": "attaque", "origine": "livre", "livre": "Livre inventé", "page": 21,
     "pj": {"niveau": 2, "carac": {"poigne": 4}, "objets": ["eq-couteau"]}, "attaque": "Couteau de verrier", "des": [9, 8], "des_degats": [5],
     "cible": {"valeurs": {"v.esquive": 12, "champ.cuirasse": 2}}, "attendu": {"total": 23, "palier": "eclat", "degats": 14, "subis": 12}},
    {"nom": "Une nuit au sec", "genre": "repos", "origine": "calcule", "page": 26, "repos": "nuit",
     "pj": {"niveau": 2, "carac": {"poigne": 4}, "ressources": {"sante": {"actuel": 5}}}, "attendu": {"ressource.sante": 14}},
    {"nom": "Passer au rang 2", "genre": "niveau", "origine": "calcule", "page": 28, "rangs": [{"element": "geste-four", "rang": 1}],
     "pj": {"carac": {"poigne": 4}, "parcours": [{"element": "geste-four"}]}, "attendu": {"ressource.sante.max": 22, "champ.cuirasse": 1}}
  ]
}
```

### `bestiaire.json`

```json
{
  "format": "cof-dm-pack", "version": 1, "cle": "verriers", "titre": "Les Verriers de Sel (exemple inventé)", "partie": "bestiaire",
  "attendus": {"monstres": 1},
  "a_la_main": [{"titre": "La marée des crabes", "texte": "La nuit, 1d6 crabes de plus arrivent à chaque heure passée sur la plage.", "livre": "Livre inventé", "page": 40}],
  "monstres": [
    {"nom": "Crabe de sel", "ref": "verriers-crabe", "source": "officiel", "pv": 14, "nc": 1, "categorie": "Bête", "taille": "Petite",
     "valeurs": {"v.esquive": 10, "champ.cuirasse": 2, "carac.poigne": 4, "carac.doigte": 2, "carac.flamme": 1},
     "attaques": [{"nom": "Pince", "type": "lame", "bonus": 4, "dm": "1d6+4"}],
     "capacites": "Carapace : sa cuirasse est déjà comptée.", "description": "Un crabe gros comme un chien.", "livre": "Livre inventé", "page": 40}
  ],
  "exemples": [
    {"nom": "Le crabe pince la souffleuse", "genre": "attaque", "origine": "livre", "livre": "Livre inventé", "page": 40,
     "monstre": "verriers-crabe", "attaque": "Pince", "des": [6, 5], "des_degats": [3],
     "cible": {"pj": {"carac": {"doigte": 3}, "champs": {"cuirasse": 2}}}, "attendu": {"total": 15, "defense": 11, "palier": "touche", "degats": 7, "subis": 5}},
    {"nom": "Frapper le crabe", "genre": "attaque", "origine": "calcule", "page": 40,
     "pj": {"carac": {"poigne": 4}}, "attaque": "lame", "dm": "1d6", "des": [2, 6], "des_degats": [5], "cible": {"monstre": "verriers-crabe"},
     "attendu": {"total": 13, "defense": 10, "degats": 9, "subis": 7}}
  ]
}
```

### `extra-passeurs.json`

Un supplément : un atelier, un geste et une arme de plus, avec les clés des règles.

```json
{
  "format": "cof-dm-pack", "version": 1, "cle": "verriers", "titre": "Les Verriers de Sel (exemple inventé)", "partie": "extra",
  "extra": {"cle": "passeurs", "nom": "Les Passeurs"},
  "attendus": {"equipement": 1, "elements": {"atelier": 1, "geste": 1}},
  "a_la_main": [{"titre": "Payer le passage", "texte": "Un passeur ne prend jamais d'argent d'un naufragé ; il demande un service, que la table choisit.", "livre": "Les Passeurs", "page": 4}],
  "parcours": {"elements": [
    {"type": "atelier", "ref": "passeurs-passeur", "nom": "Passeur", "description": "Il connaît les bancs de sable.", "liens": ["geste:passeurs-rame"], "livre": "Les Passeurs", "page": 3},
    {"type": "geste", "ref": "passeurs-rame", "nom": "Geste de la rame", "livre": "Les Passeurs", "page": 5, "rangs": [
      {"nom": "Bras solides", "texte": "+1 en escalade par rang.", "bonus": [{"cible": "comp.escalade", "valeur": "rang"}]},
      {"nom": "Coup de rame", "texte": "Une attaque à la lame, 2d6 dégâts, pour 1 braise.", "action": {"genre": "attaque", "attaque": "lame", "degats": "2d6", "cout": {"braise": 1}}}]}
  ]},
  "equipement": [
    {"ref": "passeurs-gaffe", "nom": "Gaffe de passeur", "categorie": "Armes", "prix": {"perle": 1}, "livre": "Les Passeurs", "page": 9, "emplacement": "deux_mains", "arme": {"type": "lame", "dm": "1d8", "mod": 1}}
  ],
  "exemples": [
    {"nom": "Un passeur", "genre": "pj", "origine": "calcule", "livre": "Les Passeurs", "page": 5,
     "pj": {"carac": {"poigne": 4}, "competences": {"escalade": 1}, "parcours": [{"element": "passeurs-passeur"}, {"element": "passeurs-rame", "rang": 2}], "objets": ["passeurs-gaffe"]},
     "attendu": {"comp.escalade": 3, "attaque.gaffe_de_passeur": 6}},
    {"nom": "Le coup de rame de Maëlle", "genre": "attaque", "origine": "livre", "livre": "Les Passeurs", "page": 6,
     "pj": {"carac": {"poigne": 4}, "parcours": [{"element": "passeurs-rame", "rang": 2}]}, "capacite": "Coup de rame", "des": [5, 5], "des_degats": [4, 2],
     "cible": {"valeurs": {"v.esquive": 12, "champ.cuirasse": 1}}, "attendu": {"palier": "touche", "degats": 6, "subis": 5}}
  ]
}
```

## 7. La feuille de personnage

Seules les clés marquées * sont obligatoires.

**`termes`** : le nom, dans ce jeu, de trois champs de la fiche : `origine` (peuple), `metier` (profil, classe), `niveau`. `""` masque un champ que le jeu n'a pas.

**`caracteristiques[]`** : `cle`*, `nom`*, `abrege`, `min`, `max`, `defaut` (nombres ; sans `defaut`, une feuille neuve part de `min`, sinon de 0), `mod` (formule de `valeur`, si le jeu a des modificateurs : `"div(valeur - 10, 2)"`). Pour une table de modificateurs, une formule à étages.

**`ressources[]`**, les jauges qui montent et descendent : `cle`*, `nom`*, `abrege` ; `role` : `"vie"` pour celle qui tombe quand on est blessé (une seule, et il en faut une pour le combat) ; **soit** `max` (formule), **soit** `"max_saisi": true` avec `defaut` (le maximum d'une feuille neuve ; sans lui, 0, ou 1 pour la vie), quand le maximum se lance ou se note ; `"depart": "max"` pour partir plein (sinon, à 0). Le combat compte de haut en bas : si le jeu compte des blessures qui montent, déclare le nombre de blessures supportées comme maximum, et signale-le. Une jauge qui part de 0 et monte (fatigue, corruption) : un `max`, pas de `depart` ; ce qui l'efface est un repos dont le `cout` est `"ressource.x.actuel"`.

**`competences[]`** : `cle`*, `nom`*, `carac` (celle qui lui est liée), `base` (formule du départ), `saisie` : `points` (défaut : ce que le joueur ajoute à la base), `coche` (une case ; `base` lit `saisie`) ou `aucune`. `comp.x` vaut le total. `"competences_libres": true`, à la racine, laisse chacun en ajouter.

**`champs[]`**, toute autre chose à noter : `cle`*, `nom`*, `genre`* : `nombre` (avec `min`, `max`), `texte`, `choix` (avec `options`), `de` (un dé, `options` : `["d6", "d8"]`), `coche`, `carac` (désigne une caractéristique ; `options` restreint aux clés données). `defaut` : un nombre, un texte ou `true`/`false`. `vide` : le mot du choix vide. `"mj": true` : caché aux joueurs, avec tout ce qui le lit.

**`derivees[]`**, ce qui se calcule : `cle`*, `nom`*, `abrege`, `formule`*, `si` (condition, sinon la valeur n'existe pas), `"divers": true` (une case pour ajouter à la main).

**`groupes[]`** : plusieurs valeurs qu'un même bonus change. `cle`*, `nom`*, `cibles`* (`v.x` ou `comp.x`).

```json
{
  "competences_libres": true,
  "competences": [{"cle": "endurance", "nom": "Endurance", "carac": "poigne", "base": "carac.poigne + (saisie == 1 ? 3 : 0)", "saisie": "coche"}],
  "ressources": [{"cle": "chance", "nom": "Chance", "max_saisi": true, "defaut": 2, "depart": "max"}],
  "caracteristiques": [{"cle": "souplesse", "nom": "Souplesse", "min": 3, "max": 18, "defaut": 10, "mod": "div(valeur - 10, 2)"}],
  "champs": [
    {"cle": "de_sang", "nom": "Dé de sang", "genre": "de", "options": ["d6", "d8"], "defaut": "d6"},
    {"cle": "carac_art", "nom": "Caractéristique d'art", "genre": "carac", "options": ["doigte", "flamme"], "vide": "aucun art"},
    {"cle": "style", "nom": "Style", "genre": "choix", "options": ["leger", "lourd"], "defaut": "leger"},
    {"cle": "maudit", "nom": "Maudit", "genre": "coche", "defaut": false, "mj": true}
  ],
  "derivees": [{"cle": "art", "nom": "Art", "si": "champ.carac_art != ''", "formule": "champ.carac_art == 'flamme' ? carac.flamme : carac.doigte"}],
  "groupes": [{"cle": "toutes_attaques", "nom": "Toutes les attaques", "cibles": ["v.att_lame", "v.att_jet"]}]
}
```

**`feuille`**, facultative : `pages` (`titre`, `colonnes` : une liste de colonnes, chacune une liste de blocs) et `masques`. Un bloc a une clé `bloc`, et au besoin `titre` :

- `caracteristiques`, `ressources`, `derivees`, `attaques`, `competences`, `champs` : `cles` choisit lesquelles et leur ordre ;
- `parcours` : `type`, la clé d'un type ; `texte` : `champ`, un champ de genre `texte` ;
- `inventaire`, `monnaies`, `identite`, `capacites`, `effets`, `utilisations`, `niveaux`, `repos`, `notes` : tels quels, une fois chacun.

Ce que tu ne places pas s'affiche à la fin ; `masques` (une liste de blocs) le cache. Trois colonnes par page suffisent.

**`emplacements[]`** : où se porte un objet : `cle`*, `nom`*, `nombre` (combien à la fois, 1 par défaut), `occupe` (les emplacements pris à la place ; une clé répétée en prend deux : `["main", "main"]` si `main` a `nombre` 2). Un objet qui a un bonus « quand on le porte » sans que le livre dise où : ajoute un emplacement « Sur soi » assez grand, et dis-le dans le compte rendu.
**`monnaies[]`** : `cle`*, `nom`*, `abrege`, `vaut`* (sa valeur dans la plus petite, entier).
**`textes`** : une table clé → texte, gardée avec le pack mais que l'application ne montre pas encore : n'y mets rien d'utile au jeu. **`listes`** : `peuples_pnj` et `profils_pnj`, des noms proposés sur les fiches des personnages du MJ.

```json
{
  "feuille": {"masques": [{"bloc": "champs", "cles": ["cuirasse"]}, {"bloc": "notes", "titre": "Notes"}]},
  "textes": {"aide_feuille": "Notez votre serment avant de commencer."},
  "listes": {"peuples_pnj": ["Riverain", "Insulaire"], "profils_pnj": ["Marchand de sable", "Passeur"]}
}
```

## 8. Les jets

Un **jet** (`jets[]`) dit une seule fois comment on lance et comment on juge. Les tests, attaques, sauvegardes le citent par sa clé. L'application suit toujours cet ordre :

> lancer → relancer → exploser → garder → compter chaque dé (`vaut`) → additionner (ou `compte`) → `modificateur` → comparer au `seuil` → classer dans un palier

| Clé | |
|---|---|
| `cle`*, `nom` | |
| `des`* | les groupes de dés, au moins un (voir plus bas) |
| `garder` | sur tous les dés ensemble : `{"quoi": "haut", "nombre": "2"}` ; `quoi` : `haut`, `bas`, ou `choix` (le joueur choisit après avoir lancé, `nombre` dés au plus) |
| `vaut` | ce que compte un dé gardé, en lisant `de` et `faces`. Un nombre s'additionne ; une condition compte les réussites (`"de >= 7"`). Absent : la valeur du dé |
| `compte` | une formule qui remplace l'addition (le plus haut dé, des symboles…) |
| `modificateur` | ajouté au total |
| `seuil`, `sens` | ce qu'il faut atteindre. `au_moins` (défaut : faire autant ou plus) ou `au_plus` (faire autant ou moins) |
| `marge` | l'écart, positif en cas de réussite ; calculé tout seul, sauf si le livre le compte autrement |
| `paliers` | les verdicts, dans l'ordre : **le premier dont `si` est vrai l'emporte** |
| `parametres` | des nombres demandés au moment de lancer (dés de bonus…), lus sous `p.x` |
| `resultats` | des nombres à montrer en plus du total, lus sous `res.x` |
| `variantes` | des réglages à cocher (avantage, dé réduit…) |
| `depenses` | ce qu'on peut payer après le jet |
| `opposition` | un second jet qui s'oppose à celui-ci |
| `localisation` | où porte le coup, seulement affiché |
| `saisie` | ce que tape celui qui lance de vrais dés : `garde` (défaut : les dés gardés), `total`, `valeur` (le nombre de réussites), `chaque`. Omets-la dans le doute |

**Ce que chaque endroit donne à son jet.** Un jet ne lit que ce que son usage lui fournit, sinon l'import refuse. C'est l'erreur la plus fréquente :

| Usage | Noms fournis (en plus de la feuille, `att.…` et `cible.…`) |
|---|---|
| attaque | `bonus` et `valeur` (tous deux `attaques[].bonus`), `divers`, `crit`, `defense` (= `attaques[].contre`), `arme.x` |
| défense opposée | `bonus` et `valeur` (tous deux `defenses[].valeur`), `divers` |
| encaissement, initiative lancée | `bonus` et `valeur` (tous deux leur formule), `divers` |
| `tests` sur une caractéristique, `combat.test` | `valeur` (la caractéristique), `bonus` (son modificateur, ou sa valeur si elle n'en a pas), `carac`, `mod`, `divers`, `difficulte` |
| `tests` sur une compétence | `valeur` et `bonus` (la compétence), `divers`, `difficulte` ; `carac` et `mod` seulement avec `avec` |
| sauvegarde, perte | `bonus` et `valeur` (leur formule), `divers`, `difficulte` |

Donc **un jet d'attaque a pour seuil `defense`, un jet de test `difficulte`** : ce sont deux jets, même si les dés sont les mêmes. `divers` est la case libre du MJ : ajoute-la au `modificateur` (ou au `seuil` en `au_plus`). `crit` est le plus petit résultat du dé qui fait un critique (celui de l'arme ou du personnage ; le maximum du dé, sinon).

**Ce que lisent les étapes**, en plus : relance, explosion, `vaut` : `de`, `faces`. `marge` : `total`, `brut` (la somme sans modificateur), `nat` (le premier dé gardé), `faces`, `seuil`, et pour un d100 `dizaine` et `unite`. `paliers`, `depenses`, `localisation` : les mêmes, et `marge`, `reussi`. Sans `seuil`, ni `seuil`, ni `marge`, ni `reussi` : les paliers lisent `total`.

**Un groupe de dés** : `nombre`* (formule), `faces`* (formule) **ou** `de` (la clé d'un dé du jeu), et au besoin `cle` (pour lire ce groupe seul), `"signe": "moins"` (ses dés se soustraient), `garder` (`haut` ou `bas`, dans ce groupe), `relance` et `explose` (`si`*, `mode`, `max` : 20 au plus), `dizaines` (d100 seulement : `plus`*, dizaines lancées en plus, et `garder`* : `haut` ou `bas`).

- `mode` : `cumule` (le nouveau résultat s'ajoute au dé), `ajoute` (un dé de plus dans la réserve), `retranche` (il se soustrait). Sans `mode`, une relance remplace, une explosion cumule. `"quand": "garde"`, sur `explose` : seulement les dés gardés, après le choix.
- `des.x.total`, `.haut`, `.bas`, `.nombre` : le résultat d'un groupe par sa `cle`, ou d'un dé du jeu par la sienne, dés gardés seulement ; se lit dans `resultats`, `compte`, `marge`, `paliers`, `depenses`, `localisation` ; pas dans `modificateur` ni `seuil`, calculés avant le lancer.
- Garder plus de dés qu'on n'en lance est permis : on garde tout. Un `nombre` de dés peut tomber à zéro : écris `max(1, …)` si le livre en veut toujours un.
- **Le nombre de dés et le bonus viennent de deux valeurs** (autant de dés que la caractéristique, plus la compétence) : `bonus` ne porte que la seconde, et le jet lit la première lui-même (`"nombre": "max(1, carac.poigne)"`). Il faut alors un jet par caractéristique d'attaque. Dans un test sur une compétence, `"avec": "liee"` donne les deux : `carac` et `bonus`. Pour une sauvegarde : `"bonus": "comp.escalade"`, et un jet à elle qui lance `"max(1, carac.poigne)"` dés.

**Un paramètre** : `cle`*, `nom`*, `min`, `max`* (nombres), `defaut` (formule). **Un résultat** : `cle`*, `nom`*, `formule`*, `negatif` (son nom quand il est sous zéro). **La localisation** : `formule`* et `zones`*, chacune `de`*, `a`*, `nom`*, sans trou ni chevauchement.

**Un palier** : `cle`*, `nom`, `si`*, `reussite`* (`true` ou `false`), `rang`* (plus grand = meilleur, 0 pour un échec), `degats`, `effets`, `table` (partie 9). Finis toujours par un palier `"si": "true"`.

**Une variante** : `cle`*, `nom`, `annule` (les variantes qu'elle neutralise), et les clés du jet qu'elle **remplace** : `des`, `garder`, `vaut`, `modificateur`, `seuil`, `sens`, `marge`, `paliers`, `saisie`.

**Une dépense** : `cle`*, `nom`, `ressource`*, `cout` (1 par défaut), `genre`* : `ajouter` (avec `valeur`, ajoutée au total), `relancer`, ou `palier` (avec `palier`, celui qu'on obtient) ; `si` (quand elle est permise) ; `montant` (`min`, `max`*) quand on choisit combien payer : `cout` et `valeur` lisent alors `montant`.

**L'opposition** : `jet`* (celui que lance l'autre), `compare`* : dans l'ordre, `rang`, `marge`, `total` ; `egalite` : `attaquant` ou `defenseur` (défaut).

### Les formes courantes

Un d20 à atteindre, avec avantage et critique sur le dé :

```json
{"jets": [
  {"cle": "d20", "nom": "Attaque au d20", "des": [{"nombre": "1", "faces": "20"}], "modificateur": "bonus + divers", "seuil": "defense",
   "paliers": [
     {"cle": "maladresse", "nom": "Maladresse", "si": "nat == 1", "reussite": false, "rang": 0},
     {"cle": "critique", "nom": "Critique", "si": "nat >= crit", "reussite": true, "rang": 2, "degats": {"facteur": 2, "sur": "des"}},
     {"cle": "touche", "nom": "Touché", "si": "reussi", "reussite": true, "rang": 1},
     {"cle": "rate", "nom": "Raté", "si": "true", "reussite": false, "rang": 0}],
   "variantes": [
     {"cle": "avantage", "nom": "Avantage", "des": [{"nombre": "2", "faces": "20", "garder": {"quoi": "haut", "nombre": "1"}}], "annule": ["desavantage"]},
     {"cle": "desavantage", "nom": "Désavantage", "des": [{"nombre": "2", "faces": "20", "garder": {"quoi": "bas", "nombre": "1"}}]}],
   "depenses": [{"cle": "forcer", "nom": "Forcer", "ressource": "braise", "cout": "2", "genre": "palier", "palier": "touche", "si": "!reussi && nat > 1"}]}
]}
```

Un d100 à faire sous sa valeur, avec degrés, dizaines en plus et localisation, et une défense opposée :

```json
{
  "jets": [
    {"cle": "cent", "nom": "Attaque au d100", "parametres": [{"cle": "dizaines", "nom": "Dizaines en plus", "defaut": "0", "min": 0, "max": 3}],
     "des": [{"nombre": "1", "faces": "100", "dizaines": {"plus": "p.dizaines", "garder": "bas"}}],
     "seuil": "valeur + divers", "sens": "au_plus", "marge": "div(seuil, 10) - div(total, 10)",
     "paliers": [
       {"cle": "desastre", "nom": "Désastre", "si": "total >= 96", "reussite": false, "rang": 0},
       {"cle": "brillante", "nom": "Brillante", "si": "total <= div(seuil, 5)", "reussite": true, "rang": 2},
       {"cle": "reussite", "nom": "Réussite", "si": "reussi", "reussite": true, "rang": 1},
       {"cle": "echec", "nom": "Échec", "si": "true", "reussite": false, "rang": 0}],
     "opposition": {"jet": "cent", "compare": ["rang", "marge"], "egalite": "defenseur"},
     "localisation": {"formule": "unite", "zones": [{"de": 0, "a": 3, "nom": "Jambes"}, {"de": 4, "a": 9, "nom": "Buste"}]}}
  ],
  "attaques": [{"cle": "corps_a_corps", "nom": "Corps à corps", "jet": "cent", "bonus": "carac.poigne * 10", "degats_jet": "max(0, ecart)",
    "defenses": [{"cle": "parade", "nom": "Parade", "valeur": "cible.carac.poigne * 10"}, {"cle": "retrait", "nom": "Retrait", "valeur": "cible.carac.doigte * 10"}]}]
}
```

Une réserve de dés dont on compte les réussites, avec des 10 qui relancent un dé (la variante montre tout ce qu'elle peut remplacer ; n'écris que ce qui change) :

```json
{
  "jets": [{"cle": "reserve", "nom": "Réserve", "des": [{"nombre": "max(1, valeur + carac + divers)", "faces": "10", "explose": {"si": "de == 10", "mode": "ajoute", "max": 10}}],
    "vaut": "de >= 7", "seuil": "difficulte", "saisie": "valeur",
    "paliers": [
      {"cle": "drame", "nom": "Drame", "si": "total == 0 && combien(1) > 0", "reussite": false, "rang": 0},
      {"cle": "reussite", "nom": "Réussite", "si": "reussi", "reussite": true, "rang": 1},
      {"cle": "echec", "nom": "Échec", "si": "true", "reussite": false, "rang": 0}],
    "depenses": [{"cle": "volonte", "nom": "Puiser", "ressource": "braise", "genre": "ajouter", "montant": {"min": "1", "max": "ressource.braise.actuel"}, "cout": "montant", "valeur": "montant"}],
    "variantes": [{"cle": "difficile", "nom": "Mauvaises conditions", "vaut": "de >= 8", "modificateur": "-1", "seuil": "difficulte + 1", "sens": "au_moins", "marge": "total - seuil", "saisie": "valeur",
      "paliers": [{"cle": "reussite", "nom": "Réussite", "si": "reussi", "reussite": true, "rang": 1}, {"cle": "echec", "nom": "Échec", "si": "true", "reussite": false, "rang": 0}]}]}],
  "tests": [{"cle": "test_reserve", "nom": "Test de réserve", "jet": "reserve", "sur": "competences", "avec": "choix"}]
}
```

Le plus haut dé d'une poignée, sans seuil : `"compte": "des.poignee.haut"`, et des paliers qui lisent `total` :

```json
{"jets": [{"cle": "poignee", "nom": "Poignée", "des": [{"cle": "poignee", "nombre": "max(1, valeur)", "faces": "6"}, {"cle": "gene", "nombre": "1", "faces": "4", "signe": "moins", "relance": {"si": "de == 4", "max": 1}}],
  "compte": "des.poignee.haut", "paliers": [
    {"cle": "pleine", "nom": "Pleine réussite", "si": "total == 6", "reussite": true, "rang": 2},
    {"cle": "partielle", "nom": "Réussite partielle", "si": "total >= 4", "reussite": true, "rang": 1},
    {"cle": "echec", "nom": "Échec", "si": "true", "reussite": false, "rang": 0}]}]}
```

### Les dés propres au jeu

Un jeu qui a ses dés à symboles les déclare dans `symboles` et `des`, à la racine.

- **`symboles[]`** : `cle`*, `nom`*, `icone` (l'un de : cercle, carre, triangle, losange, croix, coche, etoile, soleil, lune, eclair, flamme, goutte, onde, feuille, coeur, crane, oeil, main, couronne, bouclier, epee, clef, spirale, fleche), `vaut` (ce qu'il compte là où un nombre est attendu ; omets-le s'il n'en compte aucun).
- **`des[]`** : `cle`* (pas `d8` ni `kh1`, qui se liraient autrement), `nom`*, `couleur` (`"#c9a227"`), `faces`* : chacune a une `valeur`, des `symboles` (`{"eclat": 2}`), les deux, ou rien (`{}`) ; `fois` : combien de faces pareilles.

Le lanceur de dés de l'application accepte tout de suite ces dés (`2dveille`) : un dé que le meneur lance sans caractéristique ni compétence n'a pas besoin d'un test, seulement d'être déclaré. Un `jets` que rien ne cite ne se lance pas.

**Relève les faces ainsi** : écris la liste des faces du livre, compte-les, vérifie que la somme des `fois` (1 quand elle manque) donne le nombre de faces du dé, puis recompte chaque symbole sur le dé entier. Si le livre ne montre pas toutes les faces, demande-les.

Un jet lit `symb.x` : combien de symboles `x` sur les dés gardés (dans `relance`, `explose` et `vaut` : sur ce dé). Si un symbole n'a pas de `vaut`, le jet doit dire ce qu'il compte, avec `compte` ou `vaut`, et ne lit ni `nat` ni `garder` `haut` ou `bas`.

```json
{
  "symboles": [
    {"cle": "eclat", "nom": "Éclat", "icone": "etoile"},
    {"cle": "fumee", "nom": "Fumée", "icone": "onde", "vaut": -1}
  ],
  "des": [
    {"cle": "verre", "nom": "Dé de verre", "couleur": "#4a90a4", "faces": [{"fois": 2}, {"symboles": {"eclat": 1}, "fois": 3}, {"symboles": {"eclat": 2, "fumee": 1}}]},
    {"cle": "suie", "nom": "Dé de suie", "couleur": "#444444", "faces": [{"valeur": 0, "fois": 3}, {"valeur": 1, "symboles": {"fumee": 1}, "fois": 3}]}
  ],
  "jets": [{"cle": "ouvrage", "nom": "Ouvrage", "parametres": [{"cle": "suie", "nom": "Dés de suie", "defaut": "1", "min": 0, "max": 5}],
    "des": [{"nombre": "max(1, valeur)", "de": "verre", "explose": {"si": "symb.eclat == 2", "mode": "ajoute", "quand": "garde", "max": 3}}, {"nombre": "p.suie", "de": "suie"}],
    "garder": {"quoi": "choix", "nombre": "3"},
    "resultats": [{"cle": "net", "nom": "Éclats", "negatif": "Fumées", "formule": "symb.eclat - symb.fumee"}],
    "compte": "res.net",
    "paliers": [
      {"cle": "beau", "nom": "Bel ouvrage", "si": "res.net >= 1", "reussite": true, "rang": 1},
      {"cle": "fendu", "nom": "Ouvrage fendu", "si": "true", "reussite": false, "rang": 0}]}],
  "tests": [{"cle": "ouvrage", "nom": "Ouvrage", "jet": "ouvrage", "sur": "caracteristiques"}]
}
```

**`tests[]`** : ce qu'on lance depuis la feuille : `cle`*, `nom`*, `jet`*, `sur`* (`competences` ou `caracteristiques`), et pour une compétence `avec` : `liee` (sa caractéristique ; toutes doivent alors en avoir une) ou `choix` (choisie en lançant).

## 9. Les attaques et les dégâts

**`attaques[]`**, un type d'attaque (mêlée, tir, magie), pas une arme : `cle`*, `nom`*, `jet`, `bonus` (formule), `contre` (la valeur visée : `cible.v.esquive` ; obligatoire si le jet lit `defense`), `degats_plus` (ajouté aux dés de l'arme), `degats_jet` (dégâts que donne le jet lui-même : la marge…), `type_degats` (le type par défaut), `defenses` (`cle`*, `nom`*, `valeur`* : ce que la cible oppose ; le jet a une `opposition`).

Les armes, elles, vont dans `equipement` (fin de cette partie). `degats_plus` s'ajoute tout seul aux dés d'une arme de la feuille ; jamais aux `dm` d'une créature, ni aux `degats` d'une capacité (partie 11).

**Ce qu'un palier fait aux dégâts** (`degats`) : `facteur`* (1 : inchangé) et `sur`* : `total` (tout), `des` (les dés de dégâts, pas leurs bonus) ou `max` (les dés à leur maximum) ; `plus` (des dés ajoutés ensuite, `"1d6"`), `relance` (`fois`* : lancer les dés de l'arme autant de fois en plus ; `"bonus": true` : ses nombres fixes aussi ; `"parts": true` : les dégâts en plus aussi).

« Double les dés » : `"facteur": 2, "sur": "des"` multiplie leur résultat par deux ; `relance` avec `"fois": 1` lance deux fois plus de dés. Suis les mots du livre ; s'il n'est pas clair, prends le premier et signale-le.

**Une armure qui ne compte pas contre un type de dégâts** : `reduction` ne lit pas le type. Écris alors l'armure comme une **résistance** (partie 10), sans `reduction` : un mode `"armure"` de formule `max(0, degats - valeur)`, un type pour les dégâts ordinaires, et l'armure de chacun en résistance à ce type, jamais à celui qui la traverse (une créature : `resistances` ; un objet ou une capacité : un bonus sur `resiste.<type>.armure`). Si un coup porte deux types (`parts`), chaque part se réduit à part. Si c'est l'arme, et non le type, qui traverse : une case `valeurs_arme` que `reduction` lit (`arme.x ? degats : max(0, degats - …)`).

**`effets`**, sur un palier, une attaque ou une ligne de table : ce qui change une jauge. `ressource` **ou** `reserve` (compteur commun de la table), `valeur`* (formule ; négative pour retirer), `qui` : `soi` (défaut) ou `cible`, `si`. Sur une attaque, `valeur` et `si` lisent aussi `subis`, les dégâts vraiment reçus.

**Plus rare**, sur une attaque : `ressource` (la jauge frappée au lieu de la vie) ; `ressource_si` (`ressource`*, `si`* : une autre, à une condition qui lit `degats`) ; `tables` (palier → table) ; `encaissement`, ce que la cible fait une fois touchée : `nom`*, `jet`, `valeur` (ce que lit ce jet), `si` (quand on le propose), `"facultatif": true`, `cout` (ressource → formule), `degats`* (ce qui reste, en lisant `degats` et, avec un jet, `encaisse.total`, `encaisse.rang`, `encaisse.reussi`), `echec` (`etat`*, `duree` en rounds).

**`valeurs_arme[]`** : ce qu'une arme porte en plus de ses dés et que lisent les formules d'une attaque, sous `arme.x` : `cle`*, `nom`*, `genre`* (`nombre` ou `coche`), `defaut` (un nombre ; pour une case, 1 ou 0). `arme.x` d'une case est vrai ou faux.

**`tables[]`**, des lignes tirées au sort (critiques, incidents, rencontres) : `cle`*, `nom`*, `des`* (une notation), `modificateur` (formule), `"joueurs": true` (ils la voient), `lignes`* : `de` et `a` (bornes incluses ; `de` s'omet sur la première, `a` sur la dernière ; ni trou ni chevauchement), `texte`*, `etat` et `duree` (rounds), `degats` (dés), `effets`, `table` (une autre à lancer). Une table que rien ne cite se lance aussi, du panneau de dés.

```json
{
  "valeurs_arme": [{"cle": "percant", "nom": "Perçant", "genre": "nombre", "defaut": 0}, {"cle": "lourde", "nom": "Lourde", "genre": "coche"}],
  "tables": [
    {"cle": "bris", "nom": "Bris", "des": "1d6", "lignes": [
      {"a": 3, "texte": "La cible recule."},
      {"de": 4, "a": 5, "texte": "Des éclats dans les yeux.", "etat": "ebloui", "duree": 1},
      {"de": 6, "texte": "Entaille profonde.", "degats": "1d6", "effets": [{"qui": "cible", "ressource": "braise", "valeur": "-1"}], "table": "sang"}]},
    {"cle": "sang", "nom": "Le sang coule", "des": "1d4", "modificateur": "0", "joueurs": true, "lignes": [{"a": 2, "texte": "Une égratignure."}, {"de": 3, "texte": "Il faut un pansement."}]}],
  "jets": [{"cle": "frappe", "nom": "Frappe", "des": [{"nombre": "2", "faces": "10"}], "modificateur": "bonus + divers - (arme.lourde ? 1 : 0)", "seuil": "defense", "paliers": [
    {"cle": "brisant", "nom": "Coup brisant", "si": "marge >= 10", "reussite": true, "rang": 2, "table": "bris",
     "degats": {"facteur": 1, "sur": "max", "plus": "1d6", "relance": {"fois": 1, "bonus": false, "parts": true}},
     "effets": [{"ressource": "braise", "valeur": "1", "si": "marge >= 12"}]},
    {"cle": "touche", "nom": "Touché", "si": "reussi", "reussite": true, "rang": 1},
    {"cle": "rate", "nom": "Raté", "si": "true", "reussite": false, "rang": 0}]},
    {"cle": "encaisser", "nom": "Encaisser", "des": [{"nombre": "1", "faces": "10"}], "modificateur": "valeur + divers", "seuil": "11"}],
  "attaques": [{"cle": "masse", "nom": "Masse", "jet": "frappe", "bonus": "v.att_lame", "contre": "cible.v.esquive", "tables": {"brisant": "sang"},
    "ressource_si": {"ressource": "braise", "si": "degats < 3"},
    "effets": [{"qui": "cible", "ressource": "braise", "valeur": "-1", "si": "subis >= 10"}],
    "encaissement": {"nom": "Serrer les dents", "jet": "encaisser", "valeur": "cible.carac.poigne", "si": "degats > 0", "facultatif": true, "cout": {"braise": "1"},
      "degats": "encaisse.reussi ? div(degats, 2) : degats", "echec": {"etat": "ebloui", "duree": 1}}}],
  "combat": {"reduction": "max(0, degats - max(0, cible.champ.cuirasse - arme.percant))"}
}
```

### L'équipement : `equipement`

Le catalogue d'armes, d'armures et d'objets du livre. Sur une feuille, on y choisit un objet, et sa ligne se remplit ; elle se corrige ensuite à la main. **Relève tout l'équipement du livre**, tableau par tableau, objets ordinaires compris : un objet sans chiffre n'a qu'un nom, une catégorie et un prix.

| Clé | |
|---|---|
| `nom`* | |
| `ref` | référence stable et unique, comme pour un élément |
| `categorie` | un titre de liste : « Armes de mêlée », « Armures », « Voyage » ; celui du livre |
| `prix` | clé d'une monnaie → nombre entier : `{"perle": 2, "grain": 5}` |
| `description` | une phrase à toi, 600 caractères au plus |
| `livre`, `page` | d'où il vient |
| `emplacement` | où il se porte (clé d'`emplacements`) ; obligatoire avec `bonus` ou `arme` |
| `bonus` | ce qu'il ajoute quand il est porté : `cible`* (`v.x`, `champ.x`, `carac.x`, `comp.x`, `ressource.x.max`, `resiste.<type>.<mode>`), `valeur`* (**un nombre**, de -20 à 20). 10 au plus |
| `arme` | `type`* (la clé d'une de tes `attaques`), `dm` (ses dés seuls, sans ce qu'ajoute `degats_plus`), `mod` (bonus à l'attaque, un nombre), `bonus_dm` (nombre ajouté aux dégâts), `portee` (texte), `type_degats`, `parts`, `tables` (palier → table), `valeurs_arme` (clé → nombre, 1 ou 0 pour une case) |
| `utilisation` | ce qu'il fait quand on s'en sert : `effet`, `conso` (`exemplaire` : il disparaît, le défaut ; `charges` ; `illimite`), et pour `charges` : `charges` (`max`*, `restantes`, `recharge` : `jour`, `repos` ou `repos:<clé>`, `"vide": true` s'il reste une fois vide) |

L'`effet` d'un objet a la forme de celui d'un rang (partie 11), sauf ses `bonus` : `valeur` y est un nombre, auquel s'ajoutent le niveau (`"niveau": true`) ou le modificateur d'une caractéristique (`carac`). Un pouvoir qu'aucune clé ne décrit se résume dans `description`.

```json
{
  "equipement": [
    {"ref": "eq-canne", "nom": "Canne de souffleur", "categorie": "Armes", "prix": {"perle": 1, "grain": 5}, "description": "Longue et creuse ; se tient à deux mains.", "livre": "Livre inventé", "page": 30,
     "emplacement": "deux_mains", "arme": {"type": "lame", "dm": "1d8", "mod": 0, "bonus_dm": 1, "portee": "2 m"}},
    {"ref": "eq-eclat", "nom": "Éclat de vitrail", "categorie": "Armes", "prix": {"grain": 2}, "emplacement": "main",
     "arme": {"type": "jet", "dm": "1d4", "mod": 1, "portee": "10 m", "parts": [{"dm": "1"}]}},
    {"ref": "eq-tablier", "nom": "Tablier de cuir", "categorie": "Protections", "prix": {"grain": 8}, "emplacement": "corps", "bonus": [{"cible": "champ.cuirasse", "valeur": 1}]},
    {"ref": "eq-baume", "nom": "Baume de sel", "categorie": "Remèdes", "prix": {"grain": 3},
     "utilisation": {"effet": {"immediat": [{"cible": "sante", "formule": "1d6", "perte": false}]}, "conso": "exemplaire"}},
    {"ref": "eq-lanterne", "nom": "Lanterne de braise", "categorie": "Voyage", "prix": {"perle": 3},
     "utilisation": {"conso": "charges", "charges": {"max": 3, "restantes": 3, "recharge": "repos:nuit", "vide": true},
       "effet": {"bonus": [{"cible": "comp.guet", "valeur": 2, "niveau": false}], "recurrent": {"cible": "braise", "formule": "1", "perte": true}, "duree": {"genre": "rounds", "rounds": 5}}}},
    {"ref": "eq-corde", "nom": "Corde", "categorie": "Voyage", "prix": {"grain": 1}}
  ]
}
```

## 10. Le combat

**`combat`**, tout est facultatif :

| Clé | |
|---|---|
| `initiative` | formule ; `initiative_jet` (`jet`*, `"chaque_round": true`) si elle se lance : ce jet lit la formule sous `bonus` |
| `egalite` | qui passe d'abord à égalité, une liste dans l'ordre : `"camp"` (les joueurs) ou une formule : `["camp"]`, `["carac.doigte", "camp"]` |
| `budget` | les tours possibles, chacun une liste de `attaque`, `mouvement`, `limitee` : `[["attaque", "mouvement"], ["limitee"]]`. `limitee` : une action qui prend tout le tour |
| `reduction`, `reduction_sans_jet` | ce que la cible subit vraiment, à partir de `degats` : avec un jet d'attaque, et sans |
| `test` | le test de caractéristique : `jet`* (il a un seuil `difficulte`) ; `superieure`, la variante d'une créature dont la caractéristique est supérieure |
| `sauvegardes` | un jet que le MJ demande contre une difficulté : `cle`*, `nom`*, `jet`* (avec un seuil), `bonus` (la seule valeur donnée au jet ; le reste, il le lit lui-même : `carac.x`) |
| `pertes` | un jet qui fait baisser une autre jauge que la vie (peur, folie…) : `cle`*, `nom`*, `ressource`*, `jet`*, `valeur`*. Le montant n'est pas ici : le MJ le dit, ou chaque créature porte le sien, en dés (`"pertes": {"effroi": {"echec": "1d6"}}`). Difficulté toujours la même : un jet à part, avec ce nombre pour `seuil` (`"seuil": "9"`) ; sinon `difficulte`, que le MJ donne |
| `ressources` | les jauges suivies en combat, sans la vie. Absent : toutes ; `[]` : aucune |
| `afficheur` | parmi elles, celles que montre l'écran de la table |
| `reserves` | des compteurs communs à la table : `cle`*, `nom`*, `max`*, `"visible": true` pour les joueurs |
| `types_degats`, `modes_degats` | feu, froid… (`cle`*, `nom`*) ; et ce qu'une résistance fait (`cle`*, `nom`*, `formule`* de `degats` et `valeur`), dans l'ordre où elles s'appliquent. La clé `aucun` est réservée |
| `etats` | voir dessous |

**Un état** : `cle`*, `nom`*, `description`, `bonus` (`cible`*, `valeur`*), `jets` (clé d'un jet → `modificateur`, `variante` cochée d'office : c'est ainsi qu'un état ôte ou ajoute un dé, avec une variante du jet qui redonne `des` ; `faces_max` : le dé ne dépasse pas ce nombre de faces), `"bloque": true` (n'agit pas), `"une_action": true` (une seule action), `"critique_automatique": true` (l'attaquer touche au mieux), `action` (`attaque` ou `limitee` : ce que coûte de prendre cet état soi-même), `fin`, pour un état qui se retire toujours seul : `round` (au round suivant) ou `tour` (au prochain tour de celui qui l'a) ; sans `fin`, il dure le nombre de rounds donné en le posant (`duree` d'une table), ou jusqu'à ce que le MJ l'ôte. Un état dont le jeu ne chiffre rien n'a qu'une `description`.

```json
{
  "jets": [
    {"cle": "eveil", "nom": "Éveil", "des": [{"nombre": "1", "faces": "10"}], "modificateur": "bonus + divers"},
    {"cle": "resister", "nom": "Résister", "des": [{"nombre": "2", "faces": "10"}], "modificateur": "bonus + divers", "seuil": "difficulte",
     "variantes": [{"cle": "aide", "nom": "Aidé", "des": [{"nombre": "3", "faces": "10"}], "garder": {"quoi": "haut", "nombre": "2"}}]}],
  "combat": {
    "initiative_jet": {"jet": "eveil", "chaque_round": false},
    "reduction_sans_jet": "max(0, degats - cible.champ.cuirasse)",
    "test": {"jet": "resister", "superieure": "aide"},
    "sauvegardes": [{"cle": "sang_froid", "nom": "Sang-froid", "jet": "resister", "bonus": "carac.flamme + div(niveau, 2)"}],
    "pertes": [{"cle": "effroi", "nom": "Effroi", "ressource": "braise", "jet": "resister", "valeur": "carac.flamme"}],
    "afficheur": ["braise"],
    "reserves": [{"cle": "maree", "nom": "Marée", "max": 12, "visible": true}],
    "types_degats": [{"cle": "chaleur", "nom": "Chaleur"}, {"cle": "sel", "nom": "Sel"}],
    "modes_degats": [
      {"cle": "protege", "nom": "Protégé", "formule": "max(0, degats - valeur)"},
      {"cle": "resistant", "nom": "Résistant", "formule": "div(degats, 2)"},
      {"cle": "vulnerable", "nom": "Vulnérable", "formule": "degats * 2"},
      {"cle": "immunise", "nom": "Immunisé", "formule": "0"}],
    "etats": [
      {"cle": "a_terre", "nom": "À terre", "description": "Au sol.", "une_action": true, "jets": {"resister": {"faces_max": 8, "variante": "aide", "modificateur": "-1"}}},
      {"cle": "petrifie", "nom": "Changé en sel", "description": "Ne peut rien faire.", "bloque": true, "critique_automatique": true},
      {"cle": "en_garde", "nom": "En garde", "description": "+2 en esquive.", "bonus": [{"cible": "v.esquive", "valeur": "2"}], "action": "attaque", "fin": "round"}]
  },
  "attaques": [{"cle": "cri", "nom": "Cri", "jet": "attaque", "bonus": "carac.flamme", "contre": "cible.v.esquive", "type_degats": "sel", "ressource": "braise",
    "effets": [{"reserve": "maree", "valeur": "1", "si": "subis > 0"}]}]
}
```

## 11. Classes, peuples, voies et capacités

**`parcours`** a deux listes : `types` et `elements`.

**`types`** : les sortes d'éléments du jeu (peuple, classe, voie, école, don…) : `cle`*, `nom`*, `pluriel`, `rang_max` (30 au plus), `"plusieurs": true` (un personnage en a plusieurs), `affichage` : `grille` (rangs à cocher), `liste` (défaut) ou `texte` ; `champ_pj` : `origine` ou `metier`, si l'élément remplit ce champ de la fiche ; `"origine": true` : ce type est une origine possible des voies, que `cout_rang` et `rang_permis` lisent sous `origine` (sa clé).

**`elements`** :

| Clé | |
|---|---|
| `type`*, `nom`* | la clé d'un type ; le nom du livre |
| `ref` | une référence stable et unique, à toi (`"jeu-voie-du-four"`) : c'est elle qui met à jour au lieu de doubler. Donne-la toujours |
| `description`, `livre`, `page` | courte et reformulée ; d'où cela vient |
| `liens` | d'autres éléments, sous la forme `"type:ref"` : proposés avec celui-ci, sans rien interdire |
| `infos` | des mentions libres : `nom`*, `texte`* |
| `champs` | des valeurs posées sur des `champs` de la feuille (dé de vie, armure…) |
| `modificateurs` | caractéristique → nombre, **montré** à la création, jamais ajouté d'office à la feuille : la personne le reporte |
| `rangs` | les capacités, dans l'ordre des rangs |
| `etiquette` | `officielle` (défaut avec une `ref`) ou `maison` |

**Un rang** : `nom`, `texte`, `"limitee": true` (prend tout le tour), `"sort": true` (signalé comme un sort, rien de plus), `bonus`, `action`, `utilisations`, `effet`. Ne chiffre que ce que l'application peut compter ; le reste se lit dans `texte`.

- **`bonus`** : permanent, compté dès que le rang est pris. `cible`* : `carac.x`, `comp.x`, `v.x`, `champ.x` (genre `nombre`), `groupe.x`, `ressource.x.max`, `degats` (tous), `crit`, `resiste.<type>.<mode>` ; `valeur`* : une formule (rappel : `niveau`, `rang`, `carac`, `mod`, `champ`, **jamais `v.x`**). `rang` est le rang atteint dans cet élément : « +1 par rang » s'écrit `"valeur": "rang"`, une seule fois. Un bonus qui ne vaut que dans certains cas (« contre les morts-vivants ») n'est pas un bonus : laisse-le dans `texte`. Pour `resiste.…` dont le mode ne lit pas `valeur`, écris `"1"`.
- **`action`**, ce qu'on fait en combat : `genre`* : `sort`, `attaque`, `soin`, `etat`, `autre` ; `cout` (ressource → nombre) ; `attaque` (la clé d'un type d'attaque, s'il y a un jet) ; `bonus` (nombre) ; `degats`, `soin` (dés). Avec `attaque`, `degats` **remplace** les dés de l'arme et ce que `degats_plus` y ajoutait : si le livre veut qu'on l'ajoute quand même, dis-le dans `texte` ; sans `degats`, l'arme garde les siens ; `etat` (clé, posé sur la cible) ; `type_degats` ; `parts` (`dm`*, `type_degats` : des dégâts d'un autre type en plus) ; `zone`.
- **`zone`**, si l'action vise plusieurs cibles : `cibles_max` (1 à 20), `jet` : `chaque` (défaut : un jet d'attaque par cible) ou `commun`, `degats` : `commun` (défaut : lancés une fois) ou `chaque`, `sauvegarde` avec `difficulte` (l'une ne va pas sans l'autre), `si_reussie` (un mode de dégâts, ou `aucun` : pas de dégâts), `si_palier` (palier de la sauvegarde → mode).
- **`utilisations`** : `fois`*, `par`* : `combat`, `jour`, `repos` (n'importe lequel), `repos:<clé>`, `main`.
- **`effet`**, ce que reçoit celui qui l'utilise (pour soigner un autre : `action` avec `soin`) : `immediat` (`cible`* : la clé d'une ressource, `formule`* : des dés et un nombre fixe, jamais `rang` ni une caractéristique (« 1d10 + rang » : mets `1d10`, et la part à ajouter dans `texte`), `"perte": true` pour retirer), `bonus` (comme ci-dessus ; et `degats.x` pour un type d'attaque, `arme.attaque`, `arme.degats` pour l'arme choisie), `recurrent` (comme un `immediat`, à chaque tour), `duree` (obligatoire avec `bonus` ou `recurrent`) : `genre`* `rounds` (avec `rounds`), `combat`, `repos` (avec `repos`, la clé, ou rien pour tous), `jour`, `main`.

```json
{
  "parcours": {
    "types": [{"cle": "ecole", "nom": "École", "rang_max": 5, "plusieurs": true, "affichage": "texte", "origine": true}],
    "elements": [
      {"type": "ecole", "ref": "ecole-brasier", "nom": "École du brasier", "etiquette": "officielle", "rangs": [
        {"nom": "Vague ardente", "texte": "Trois cibles au plus : 3d6 de chaleur et 1d4 de sel ; sang-froid pour l'éviter.", "limitee": true, "sort": true,
         "action": {"genre": "sort", "cout": {"braise": 2}, "degats": "3d6", "type_degats": "chaleur", "parts": [{"dm": "1d4", "type_degats": "sel"}],
           "zone": {"cibles_max": 3, "jet": "chaque", "degats": "commun", "sauvegarde": "sang_froid", "difficulte": "10 + att.carac.flamme", "si_reussie": "aucun", "si_palier": {"presque": "resistant"}}}},
        {"nom": "Peau de braise", "texte": "Protégé de la chaleur : 1 par rang.", "bonus": [{"cible": "resiste.chaleur.protege", "valeur": "rang"}]},
        {"nom": "Aveugler", "texte": "Une attaque de jet à +1 qui éblouit.", "action": {"genre": "etat", "attaque": "jet", "bonus": 1, "etat": "ebloui"}},
        {"nom": "Panser", "texte": "Rend 1d6+1 de santé à un allié.", "action": {"genre": "soin", "soin": "1d6+1"}, "utilisations": {"fois": 2, "par": "repos:nuit"}},
        {"nom": "Transe", "texte": "Pendant 3 rounds : +2 à l'arme choisie, +1 dégât à la lame, 1 de santé perdue par tour.",
         "effet": {"bonus": [{"cible": "arme.attaque", "valeur": "2"}, {"cible": "degats.lame", "valeur": "1"}], "recurrent": {"cible": "sante", "formule": "1", "perte": true}, "duree": {"genre": "rounds", "rounds": 3}}}]},
      {"type": "geste", "ref": "geste-veille", "nom": "Geste de la veille", "rangs": [
        {"nom": "Vigile", "texte": "Jusqu'à la nuit de repos, +2 en guet.", "effet": {"bonus": [{"cible": "comp.guet", "valeur": "2"}], "duree": {"genre": "repos", "repos": "nuit"}}}]}]
  },
  "jets": [{"cle": "tenir", "nom": "Tenir", "des": [{"nombre": "2", "faces": "10"}], "modificateur": "bonus + divers", "seuil": "difficulte", "paliers": [
    {"cle": "tenu", "nom": "Tenu", "si": "reussi", "reussite": true, "rang": 2}, {"cle": "presque", "nom": "Presque", "si": "marge >= -3", "reussite": false, "rang": 1}, {"cle": "cede", "nom": "Cède", "si": "true", "reussite": false, "rang": 0}]}],
  "combat": {"types_degats": [{"cle": "chaleur", "nom": "Chaleur"}, {"cle": "sel", "nom": "Sel"}],
    "modes_degats": [{"cle": "protege", "nom": "Protégé", "formule": "max(0, degats - valeur)"}, {"cle": "resistant", "nom": "Résistant", "formule": "div(degats, 2)"}],
    "sauvegardes": [{"cle": "sang_froid", "nom": "Sang-froid", "jet": "tenir", "bonus": "carac.flamme"}]}
}
```

Un gros livre : les éléments peuvent se suivre dans des morceaux à part, réunis à l'import (partie 3).

```json
{
  "format": "cof-dm-pack", "version": 1, "cle": "verriers", "titre": "Les Verriers de Sel (exemple inventé)", "partie": "elements",
  "parcours": {"elements": [
    {"type": "atelier", "ref": "atelier-passeur", "nom": "Passeur", "description": "Il connaît les bancs de sable.", "liens": ["geste:geste-rame"]},
    {"type": "geste", "ref": "geste-rame", "nom": "Geste de la rame", "rangs": [{"nom": "Bras solides", "texte": "+1 en escalade par rang.", "bonus": [{"cible": "comp.escalade", "valeur": "rang"}]}]}
  ]}
}
```

**`progression`** : `niveau_max` (100 au plus), `points` (points de capacité reçus à chaque niveau **gagné** ; ceux du départ se notent à la main), `cout_rang` (formule de `rang` et `origine`), `rang_permis` (condition), `"report": true` (les points non dépensés se gardent ; sinon ils sont perdus), `aide`, `gains` et `etapes`.

- `gains[]`, ce qu'un niveau ajoute à un maximum **saisi** : `cible`* (`ressource.x.max`, d'une ressource à `max_saisi`), `formule`*, `de` (`champ.x` de genre `de`, ou des dés `"1d6"` ; la formule lit alors `de_saisi`), `min` (le gain le plus petit possible). Un maximum calculé n'a pas de gain : sa formule lit `niveau`. Un maximum qui se calcule au départ puis se lance ensuite reste **saisi** : ajoute une dérivée qui donne le nombre à noter (`"si": "niveau == 1"`), et signale-le.
- `etapes[]`, un rappel à certains niveaux : `cle`*, `nom`*, `aide`, `niveaux`* (liste).

**`repos[]`** : `cle`*, `nom`*, `aide`, `cout` et `rend` (ressource → formule ; pour tout rendre, `ressource.x.max`), `de` (`champ.x` ou `"1d6"`, lu sous `de_lance`), `"nouveau_jour": true` (rend les utilisations par jour).

```json
{
  "ressources": [{"cle": "souffle", "nom": "Souffle", "max_saisi": true, "defaut": 6}],
  "champs": [{"cle": "de_souffle", "nom": "Dé de souffle", "genre": "de", "options": ["d6", "d8"], "defaut": "d6"}],
  "progression": {"report": true, "gains": [{"cible": "ressource.souffle.max", "formule": "max(1, de_saisi + carac.poigne)", "de": "champ.de_souffle", "min": 1}],
    "etapes": [{"cle": "chef_oeuvre", "nom": "Chef-d'œuvre", "aide": "Choisissez un ouvrage qui vous rendra célèbre.", "niveaux": [4, 8]}]},
  "repos": [{"cle": "pause", "nom": "Pause", "aide": "Une heure au calme.", "cout": {"braise": "1"}, "rend": {"souffle": "de_lance + carac.poigne", "sante": "2"}, "de": "1d6"}]
}
```

## 12. Les créatures

### Le bestiaire : `monstres`, dans un fichier `"partie": "bestiaire"`

| Clé | |
|---|---|
| `nom`* | |
| `ref` | référence stable et unique. Donne-la toujours, avec `"source": "officiel"` si la créature vient du livre (`"maison"` sinon) : une nouvelle version du bestiaire la mettra à jour au lieu de la doubler |
| `pv`* | ses points de vie (1 au moins) : la vie s'écrit ici, jamais dans `ressources` |
| `valeurs` | ses chiffres, sous le nom qu'ils ont dans une formule : `"v.esquive": 12`, `"champ.cuirasse": 2`, `"carac.x"`, `"mod.x"`, `"comp.x"` |
| `attaques` | `nom`*, `type`* (la clé d'une de tes `attaques`), `bonus` (**un nombre**, tout compris), `dm` (dés, tout compris : `"1d6+4"`), `notes`, `type_degats`, `parts`, `zone`, `tables`, `valeurs_arme` (clé → nombre) |
| `nc` | son niveau de puissance, si le jeu en a un (nombre, `0.5` permis) |
| `ressources` | ses autres jauges suivies en combat : `{"braise": {"max": 5}}` (`actuel`, si elle n'est pas pleine) |
| `resistances` | `type`*, `mode`*, `valeur` (0 si le mode ne la lit pas) |
| `pertes` | ce qu'elle fait perdre : clé d'une perte → `reussite`, `echec` ou un palier → dés |
| `crit` | le plus petit résultat du dé qui est un critique (0 ou absent : le maximum) |
| `superieures` | les caractéristiques « supérieures », si `combat.test.superieure` existe |
| `categorie`, `taille`, `tags`, `capacites`, `notes`, `description`, `comportement`, `habitat`, `butin`, `langues`, `livre`, `page` | des textes (`tags` : une liste ; `page` : un nombre) |
| `sbire` | `true` : simple figurant, qui disparaît une fois tombé |

**Donne à chaque créature toutes les `valeurs` que le combat lit** : ce que visent les attaques (`contre`, `defenses`), ce que lisent `combat.initiative`, `egalite`, `reduction`, les sauvegardes et les pertes. Une valeur absente du livre ne s'invente pas : omets-la et signale-la (l'application la compte pour 0). Si tes jets lisent une caractéristique que les créatures n'ont pas, mais que le livre donne leurs dés (« 4 dés, +2 »), écris ces nombres là où le jet les lit (`"carac.poigne": 4`, `"comp.escalade": 2`) et dis-le dans le compte rendu. Si une formule lit `carac.x` mais que le livre ne donne que le total, préfère une valeur dérivée (`v.initiative`), que la créature peut porter directement.

```json
{
  "format": "cof-dm-pack", "version": 1, "cle": "verriers", "titre": "Les Verriers de Sel (exemple inventé)", "partie": "bestiaire",
  "monstres": [
    {"nom": "Veilleur de cendre", "ref": "verriers-veilleur", "source": "officiel", "pv": 30, "nc": 2.5, "crit": 19, "sbire": false,
     "valeurs": {"v.esquive": 12, "champ.cuirasse": 1, "carac.poigne": 5, "carac.doigte": 3, "carac.flamme": 6}, "superieures": ["flamme"],
     "ressources": {"braise": {"actuel": 4, "max": 6}},
     "attaques": [{"nom": "Jet de braises", "type": "jet", "bonus": 7, "dm": "2d6", "notes": "Portée 10 m.", "parts": [{"dm": "1d4"}], "zone": {"cibles_max": 2, "jet": "chaque"}}],
     "categorie": "Esprit", "taille": "Grande", "tags": ["feu"], "capacites": "Ne dort jamais.", "notes": "", "description": "Une silhouette de suie.",
     "comportement": "Garde un seuil.", "habitat": "Fours éteints.", "butin": "Une perle noire.", "langues": "Aucune.", "livre": "Livre inventé", "page": 41}
  ]
}
```

Avec les types, modes et pertes de la partie 10, elle porterait aussi : `"resistances": [{"type": "chaleur", "mode": "immunise", "valeur": 0}]` et `"pertes": {"effroi": {"echec": "1d4"}}`.

### Le créateur de créatures : `creatures`, dans les règles

À n'écrire que si le livre donne une **méthode** pour fabriquer une créature (un tableau par niveau ou par taille). `champs` : les clés que porte une créature (caractéristiques, ressources, dérivées, champs) ; `tailles`, `categories`, `archetypes` (`cle`*, `nom`*, `description`) ; `modeles` : `cle`*, `nom`, `taille`, `categorie`, `archetype`, `valeurs` (clé de `champs` → nombre), `degats` (`"1d8+2"`), `superieures`, `puissance` ; `ajouts`, ce qui modifie un modèle par rangs : `cle`*, `nom`*, `groupe`, `description`, `rang_max`, `puissance` (formule de `rang`, `puissance`, `rangs.<groupe>`), `bonus` (formules de `rang` seul), `des_degats` (`nombre`* formule de `rang`, `faces`* nombre), `tables` (`cible`*, `valeurs`* par rang, `cumul` : `somme` ou `max`, `resume` : un texte où `{n}` est la valeur), `superieures`, `superieures_choix`, `capacites` (un nom par rang), `page`, `remarque` ; `groupes` d'ajouts : `cle`*, `nom`, `"exclusif": true`, `rang_max`, `puissance`, `detail`, `"capacites": true` ; `options` : `cle`*, `nom`*, `puissance`, `texte` ; `alertes` : `si`* (lit `puissance`, `rangs.x`, `nombre.x`), `texte`* ; `detail` : `cible`*, `nom`*, `signe` ; `armes` : `cle`*, `nom`*, `de` ; `tailles_sans_arme` ; `mots_cles` : `cle`*, `nom`, `mots` (`nom`*, `valeur`*) ; `textes`.

```json
{
  "creatures": {
    "champs": ["poigne", "doigte", "flamme", "sante", "esquive", "cuirasse"],
    "tailles": [{"cle": "petite", "nom": "Petite"}, {"cle": "grande", "nom": "Grande", "description": "Plus haute qu'un homme."}],
    "categories": [{"cle": "bete", "nom": "Bête"}], "archetypes": [{"cle": "rapide", "nom": "Rapide"}, {"cle": "robuste", "nom": "Robuste"}],
    "modeles": [{"cle": "petite_rapide", "nom": "Petite et rapide", "taille": "petite", "categorie": "bete", "archetype": "rapide",
      "valeurs": {"poigne": 2, "doigte": 5, "sante": 9, "esquive": 13}, "degats": "1d6+2", "superieures": ["doigte"], "puissance": 0.5}],
    "groupes": [{"cle": "grade", "nom": "Grade", "exclusif": true, "rang_max": 3, "puissance": "rang", "detail": [{"cible": "v.esquive", "nom": "ESQ", "signe": true}], "capacites": true}],
    "ajouts": [{"cle": "ancien", "nom": "Ancien", "groupe": "grade", "description": "Un vieux solitaire.", "rang_max": 3, "puissance": "rang * 0.5",
      "bonus": [{"cible": "ressource.sante.max", "valeur": "rang * 6"}, {"cible": "degats", "valeur": "rang"}], "des_degats": {"nombre": "rang", "faces": 4},
      "tables": [{"cible": "champ.cuirasse", "valeurs": [1, 1, 2], "cumul": "max", "resume": "cuirasse {n}"}], "superieures": ["poigne"], "superieures_choix": ["doigte", "flamme"],
      "capacites": ["Rusé", "Increvable", "Terrifiant"], "page": 52, "remarque": "Jamais plus d'un par scène."}],
    "options": [{"cle": "nocturne", "nom": "Nocturne", "puissance": 0.5, "texte": "Voit dans le noir."}],
    "alertes": [{"si": "rangs.grade > 2 || nombre.grade > 1 || puissance > 8", "texte": "Créature hors norme."}],
    "detail": [{"cible": "ressource.sante.max", "nom": "SA"}],
    "armes": [{"cle": "griffe", "nom": "Griffes"}, {"cle": "harpon", "nom": "Harpon", "de": "1d10"}], "tailles_sans_arme": ["petite"],
    "mots_cles": [{"cle": "esprit", "nom": "Esprit", "mots": [{"nom": "stupide", "valeur": 1}, {"nom": "rusé", "valeur": 5}]}],
    "textes": {"aide": "Choisissez un modèle, puis un grade."}
  }
}
```

### La difficulté d'une rencontre : `rencontre`

À n'écrire que si le livre la calcule. `points`* : ce que vaut une créature selon son `nc` (`nc`, `points`, croissants) ; `points_au_dela` (par niveau après la dernière ligne) ; `groupe_reference` (le nombre de personnages visé par le livre) ; `conditions` (`cle`*, `libelle`*, `niveau`, `detail`) ; `verdicts`, du plus facile au plus dur : `cle`*, `texte`*, `jusqu_a` (écart maximal entre le niveau de la rencontre et celui du groupe ; absent sur le dernier), `inclus`, `ton` (`ok`, `warn`, `danger`) ; `alertes` : `quand`* (`nc` : le plus fort ; `ecart_nc` : l'écart entre le plus fort et le plus faible), `seuil`*, `texte`*.

```json
{
  "rencontre": {
    "points": [{"nc": 0.5, "points": 5}, {"nc": 1, "points": 10}, {"nc": 2, "points": 25}], "points_au_dela": 20, "groupe_reference": 4,
    "conditions": [{"cle": "maree_haute", "libelle": "À marée haute", "niveau": 1, "detail": "on se bat dans l'eau"}],
    "verdicts": [{"cle": "facile", "texte": "Facile", "jusqu_a": 0, "inclus": true, "ton": "ok"}, {"cle": "rude", "texte": "Rude", "jusqu_a": 2, "ton": "warn"}, {"cle": "mortelle", "texte": "Mortelle", "ton": "danger"}],
    "alertes": [{"quand": "nc", "seuil": 5, "texte": "Une créature à craindre."}, {"quand": "ecart_nc", "seuil": 3, "texte": "Des forces très inégales."}]
  }
}
```

## 13. Vérifier et ne rien oublier : `exemples` et `a_la_main`

### Les exemples de contrôle : `exemples`

Des cas dont on connaît le résultat, dans **chaque** fichier. À l'import, l'application les rejoue avec tes règles et montre « attendu / obtenu » : c'est ainsi qu'on voit une formule mal lue. Un écart n'empêche pas d'importer. Un exemple ne crée rien chez la personne.

- **Règles** : au moins **cinq**, de genres différents : les valeurs calculées d'un personnage, le palier d'un jet, des dégâts après réduction, un repos, une montée de niveau.
- **Bestiaire** : au moins un : une créature du fichier, une de ses attaques, et ce qu'elle oppose quand on l'attaque.
- **Extra** : au moins un : un personnage qui a un élément de l'extra, et les dégâts d'un sort ou d'une arme de l'extra.

**D'où vient le résultat, `origine`** : `livre` si le résultat est **écrit dans le livre** (un personnage tout prêt, un combat raconté, un exemple de jet) ; `calcule` si tu l'as déduit des règles. Cherche d'abord ceux du livre : un exemple calculé peut répéter ta propre erreur de lecture. Ne marque jamais `livre` un résultat que tu as calculé. Le livre donne un total sans les dés (« elle grimpe à +5 ») : vérifie cette valeur par un exemple `pj`, sans inventer de dé. Si un exemple du livre ne tombe pas juste, cherche ton erreur ; ne change pas l'attendu pour qu'il passe.

| Clé | |
|---|---|
| `nom`*, `genre`*, `origine`* | un nom différent pour chacun ; `pj`, `jet`, `attaque`, `repos` ou `niveau` ; `livre` ou `calcule` |
| `livre`, `page` | où se lit l'exemple, ou la règle qu'il vérifie. Donne toujours la page |
| `attendu`* | ce qu'on doit trouver : clé → nombre, texte ou `true` / `false` |
| `pj` | un personnage (ci-dessous) ; ce qu'il ne dit pas est celui d'une feuille neuve |
| `monstre` | à la place de `pj` pour un `jet` ou une `attaque` : la `ref` ou le nom d'une créature du bestiaire. Dans les règles et les extras, préfère des chiffres (`cible.valeurs`) : sans le bestiaire, l'exemple ne se jouerait pas |
| `des` | les dés du jet, dans l'ordre des groupes, **sans ceux qu'on ne garde pas** ; pour un repos ou un niveau, le dé qu'il lance |

**`pj`** : `niveau` (1 par défaut) ; `carac`, `champs`, `divers` (clé → valeur) ; `competences` (clé → points, ou `true` pour une case) ; `ressources` (clé → `{"actuel": 5, "max": 20}`, `max` seulement si elle se saisit) ; `parcours` : ses éléments, `element`* (leur `ref` ou leur nom), `rang` atteint, `type` si deux portent le même nom ; `objets` : du catalogue, par leur `ref` ou leur nom, portés.

Selon le `genre` :

- **`pj`** : rien d'autre. `attendu` lit `v.x`, `carac.x`, `mod.x`, `comp.x`, `champ.x`, `ressource.x` (ce qu'il en a), `ressource.x.max`, `attaque.x` (le bonus d'un type d'attaque ; ou d'un objet porté, son nom écrit comme une clé : `attaque.gaffe_de_passeur`).
- **`jet`** : `test` (la clé d'un de tes `tests`) avec `competence` ou `carac` ; sans `test`, le `combat.test`, avec `carac`. Et `difficulte`, `divers`, `parametres`, `variantes`, ou `valeur` à la place de celle de la fiche. `attendu` lit `total`, `palier` (sa clé), `reussi`, `seuil`, `marge`, `localisation`, `res.x` (un des `resultats`).
- **`attaque`** : l'attaquant (`pj` ou `monstre`), et `attaque` : le nom d'une attaque de la créature ou d'un objet du personnage, ou bien la clé d'un type d'attaque, avec `dm` (les dés de l'arme) ; ou `capacite`, le nom d'un rang qui a une `action`. `cible` : `{"valeurs": {"v.x": 12}, "resistances": [ … ], "pv": 20}`, `{"monstre": "…"}` ou `{"pj": { … }}`. `des_degats` : **chaque dé** de dégâts, dans l'ordre, ceux de `parts` après les autres (une seule fois, même si le palier les double). Si la cible lance une défense : `defense` (sa clé) et `des_defense`. `attendu` lit ce que lit un jet, plus `defense` (ce qu'il fallait atteindre), `degats` (tout compris, avant ce que la cible retire) et `subis` (après).
- **`repos`** : `repos` (sa clé). `attendu` lit la feuille après le repos.
- **`niveau`** : le personnage passe au niveau suivant ; `rangs` : les rangs qu'il prend, comme `parcours` (l'élément y est déjà, au rang 0 s'il commence). `attendu` lit la feuille après.

```json
{
  "exemples": [
    {"nom": "Grimper sous la pluie", "genre": "jet", "origine": "calcule", "page": 14, "test": "caracteristique", "carac": "poigne", "valeur": 4, "difficulte": 16, "divers": -2, "des": [8, 5],
     "pj": {"champs": {"serment": "Ne jamais reculer"}}, "attendu": {"total": 15, "reussi": false, "marge": -1}},
    {"nom": "Vif comme l'eau", "genre": "pj", "origine": "calcule", "page": 9, "pj": {"carac": {"doigte": 5}, "divers": {"esquive": 1}, "ressources": {"braise": {"actuel": 1}}},
     "attendu": {"v.esquive": 14, "ressource.braise": 1, "attaque.jet": 6}}
  ]
}
```

### « À jouer à la main » : `a_la_main`

Les règles que le format ne décrit pas (poursuites, folie, voyage, vieillissement, un effet qu'aucune clé ne porte…), dans le fichier du livre d'où elles viennent. Chacune : `titre`* (différent des autres), `texte`* (2 000 caractères au plus, mais vise deux ou trois phrases : ce qui déclenche la règle, ce qu'on lance, ce qui se passe), `livre`, `page`. La personne les voit dans l'écran des règles et pendant un combat ; l'application ne les applique pas. Ce qui ne concerne qu'une capacité, un état ou une créature reste dans son texte à elle.

## 14. Les contrôles, avant de rendre

- Le JSON est complet et se lit : si tu peux exécuter du code, analyse chaque fichier avec un lecteur JSON.
- **Toute clé citée existe** : reprends chaque `jet`, `ressource`, `etat`, `table`, `type`, `carac`, chaque `v.x`, `champ.x`, `comp.x` d'une formule, et retrouve sa déclaration. `mod.x` : la caractéristique a une formule `mod`.
- Chaque jet ne lit que ce que son usage lui donne (tableau de la partie 8) : `defense` pour une attaque, `difficulte` pour un test, une sauvegarde ou une perte.
- Aucun bonus ne lit `v.x`, `comp.x` ni `ressource.x`.
- Les formules sont des textes ; les nombres (`defaut`, `rang`, `pv`, `bonus` d'une créature, `cout` d'une action…) n'ont pas de guillemets.
- Chaque liste de `paliers` finit par `"si": "true"` ; les plages d'une table n'ont ni trou ni chevauchement ; les faces de chaque dé sont comptées.
- **Refais à la main le calcul de chaque exemple** avec tes formules. S'il ne tombe pas juste, cherche pourquoi ; si c'est le livre qui se contredit, signale-le.
- Bestiaire et extras : chaque clé citée est dans le fichier de règles, écrite pareil. Aucune créature dans un extra, aucune règle hors des règles.
- Reprends la table des matières et les tableaux du livre, un par un : tout l'équipement, tous les éléments, toutes les créatures y sont-ils ? Chaque règle du livre est-elle dans une clé, dans un texte ou dans `a_la_main` ? `attendus` dit le nombre compté dans le livre.

## 15. Ce que tu rends

1. **Chaque fichier en entier**, avec son nom (`regles.json`, `bestiaire.json`, `extra-passeurs.json`), en pièce jointe si tu le peux, sinon chacun dans son bloc de code.
2. Un **compte rendu**, en phrases simples, qui commence par les **questions à trancher** (ce qui empêche ou fausse le jeu, un prix ou un coût absent, une contradiction du livre), puis ces quatre listes. Une liste vide se dit : « rien à signaler ».
   - **Ce que le livre ne dit pas** : chaque manque, l'endroit où tu l'as cherché, et ce que cela change (« Le livre ne donne pas la défense du loup : il n'en a pas dans le bestiaire, à compléter »).
   - **Ce que j'ai dû interpréter** : chaque lecture incertaine d'une règle, et ton choix.
   - **Ce que l'application ne fera pas seule** : les titres de `a_la_main`, et les capacités ou états dont une partie ne se lit que dans le texte.
   - **Les chiffres à relire par un humain** : un tableau `Quoi | Valeur dans le pack | Page du livre`. Au moins : le jet de base et ses paliers, les formules de vie, de défense, d'attaque et d'initiative, les faces des dés du jeu, le coût des rangs, les repos, et tout nombre lu dans un tableau ou sur une image. Pour les capacités et les créatures, une ligne par chiffre qui t'a fait hésiter, et dis combien il y en a en tout.
3. La marche à suivre pour la personne : dans COF DM, « Paramètres → Bestiaire et règles → Importer… », ou « Importer un pack » à la création d'un univers, en choisissant tous les fichiers ensemble. Un aperçu dit ce qui a été compris avant d'écrire. En cas de refus, le bouton « Copier pour l'IA » donne le texte à te coller.

## 16. Quand l'import est refusé, ou qu'un exemple ne tombe pas juste

La personne te colle une liste d'erreurs. Chacune dit le fichier, l'**endroit** (`jets.0.des.1.nombre` : dans le premier jet, le deuxième groupe de dés, sa clé `nombre` ; on compte à partir de 0), ce qui a été lu et ce qui est attendu.

- Corrige **toutes** les erreurs, et cherche si la même faute se répète ailleurs. Toutes sont données d'un coup, jusqu'à 200 ; un JSON illisible les cache, corrige-le d'abord.
- **Corriger une clé n'est pas retirer une règle.** « Champ inconnu » : la valeur va sans doute ailleurs (dans le jet, dans une formule) ; cherche où dans ce guide. Si le format ne sait vraiment pas l'écrire, mets la règle dans `a_la_main`, et dis-le.
- Avant d'ajouter ce qui manque, demande-toi si le renvoi n'a pas simplement une faute de frappe. **Une erreur ne se corrige jamais en inventant une règle** : si le livre ne dit rien, retire l'élément et signale-le.
- Refais les contrôles de la partie 14, puis rends en entier les fichiers changés, et ton compte rendu mis à jour.
- Ne change jamais `cle`, ni les `ref`.

**Un exemple qui ne tombe pas juste** arrive sous la forme « attendu / obtenu », avec sa page. Relis d'abord la règle dans le livre, puis cherche dans cet ordre : ta formule, ton exemple (un dé oublié, une valeur de la fiche), la règle que le format ne sait pas dire. Un exemple d'origine `livre` a raison contre ta formule. Rends le fichier corrigé en entier, et dis ce que tu as changé.
