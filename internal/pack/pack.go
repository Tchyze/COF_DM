// Package pack définit le pack système (format « cof-dm-pack ») : tout ce qui décrit un jeu, sa
// lecture stricte, sa validation, la fusion des éléments de parcours et l'export. Voir
// docs/adr/0001-pack-systeme.md. Aucun contenu de jeu n'est écrit ici.
//
// Un pack est une donnée non sûre : tout est plafonné avant d'être décodé, et chaque formule est
// compilée par internal/formules.
package pack

import "github.com/Tchyze/cof_dm/internal/des"

// Format et version du fichier.
const (
	Format  = "cof-dm-pack"
	Version = 1
)

// Plafonds d'un pack.
const (
	TailleMax    = 8 << 20 // octets du fichier
	FormulesMax  = 2000    // formules d'un pack
	ClesMax      = 200     // entrées d'une section, d'une liste ou d'une table
	ElementsMax  = 5000    // éléments de parcours
	RangsMax     = 30      // rangs d'un élément
	NiveauMax    = 100     // niveau_max d'une progression
	TailleElem   = 256 << 10
	TextesMax    = 4 << 20   // octets de tous les textes d'un pack, éléments compris
	TextesRegles = 512 << 10 // … et sans ses éléments : ce qui part avec chaque feuille
	valeursMax   = 400_000   // valeurs JSON d'un fichier : borne la mémoire du décodage
	profondeur   = 32        // imbrication JSON
	texteMax     = 20_000    // caractères d'une chaîne
	nomMax       = 100       // caractères d'un nom
	nombreAbsMax = 1_000_000
	// ExtrasMax : suppléments d'un jeu.
	ExtrasMax = 100
)

// Pack est un pack système. Seuls format, version, cle et titre sont obligatoires.
type Pack struct {
	Format   string `json:"format"`
	Version  int    `json:"version"`
	Cle      string `json:"cle"`
	Titre    string `json:"titre"`
	Revision string `json:"revision,omitempty"`

	// Termes : noms des champs de la fiche PJ (origine, metier, niveau). "" masque le champ.
	Termes map[string]string `json:"termes,omitempty"`

	// Symboles, Des : les dés propres au jeu, que toute formule de dés lance par leur clé (« 2dveille »).
	Symboles []des.Symbole `json:"symboles,omitempty"`
	Des      []des.Sorte   `json:"des,omitempty"`

	Caracteristiques  []Caracteristique `json:"caracteristiques,omitempty"`
	Ressources        []Ressource       `json:"ressources,omitempty"`
	Competences       []Competence      `json:"competences,omitempty"`
	CompetencesLibres bool              `json:"competences_libres,omitempty"`
	Champs            []Champ           `json:"champs,omitempty"`
	Derivees          []Derivee         `json:"derivees,omitempty"`
	Groupes           []GroupeCibles    `json:"groupes,omitempty"`
	Attaques          []Attaque         `json:"attaques,omitempty"`
	Jets              []Jet             `json:"jets,omitempty"`
	// Tests : ce qu'on lance d'une caractéristique ou d'une compétence, en combat ou non.
	Tests []Test `json:"tests,omitempty"`
	// Tables : des lignes tirées au sort, que le MJ lit et valide.
	Tables       []TableTirage `json:"tables,omitempty"`
	Parcours     *Parcours     `json:"parcours,omitempty"`
	Progression  *Progression  `json:"progression,omitempty"`
	Repos        []Repos       `json:"repos,omitempty"`
	Feuille      *Feuille      `json:"feuille,omitempty"`
	Emplacements []Emplacement `json:"emplacements,omitempty"`
	Monnaies     []Monnaie     `json:"monnaies,omitempty"`
	// Equipement : le catalogue du livre de base ; chaque extra a le sien.
	Equipement []ObjetCatalogue `json:"equipement,omitempty"`
	Combat     *Combat          `json:"combat,omitempty"`
	// ValeursArme : ce que porte une arme et que lisent les formules d'une attaque (« arme.<clé> »).
	ValeursArme []ValeurArme `json:"valeurs_arme,omitempty"`
	Creatures   *Creatures   `json:"creatures,omitempty"`
	Rencontre   *Rencontres  `json:"rencontre,omitempty"`
	// Textes : les textes d'aide de la feuille.
	Textes map[string]string `json:"textes,omitempty"`
	// Listes : des choix proposés en plus sur les fiches (peuples_pnj, profils_pnj).
	Listes map[string][]string `json:"listes,omitempty"`
	// Bestiaire, Extras : ce que les autres fichiers du jeu apportent, hors des éléments et des monstres,
	// rangés un par un dans l'univers.
	Bestiaire *Bestiaire `json:"bestiaire,omitempty"`
	// Exemples : les cas de contrôle du fichier des règles ; pour le MJ seul.
	Exemples []Exemple `json:"exemples,omitempty"`
	// ALaMain : les règles que le format ne décrit pas ; pour le MJ seul.
	ALaMain []ALaMain `json:"a_la_main,omitempty"`
	Extras  []Extra   `json:"extras,omitempty"`
}

// Caracteristique : Mod est la formule de son modificateur (« valeur » : la sienne).
type Caracteristique struct {
	Cle    string `json:"cle"`
	Nom    string `json:"nom"`
	Abrege string `json:"abrege,omitempty"`
	Min    int    `json:"min,omitempty"`
	Max    int    `json:"max,omitempty"` // 0 : pas de limite
	Defaut int    `json:"defaut,omitempty"`
	Mod    string `json:"mod,omitempty"`
}

// court : le nom abrégé, sinon le nom.
func court(abrege, nom string) string {
	if abrege != "" {
		return abrege
	}
	return nom
}

// Court : le nom court d'une caractéristique, d'une ressource, d'une valeur dérivée.
func (c Caracteristique) Court() string { return court(c.Abrege, c.Nom) }
func (r Ressource) Court() string       { return court(r.Abrege, r.Nom) }
func (d Derivee) Court() string         { return court(d.Abrege, d.Nom) }

// RoleVie : le seul rôle de ressource que le code connaît.
const RoleVie = "vie"

// Ressource : une jauge. Son maximum est calculé si Max est donné, saisi sinon.
type Ressource struct {
	Cle     string `json:"cle"`
	Nom     string `json:"nom"`
	Abrege  string `json:"abrege,omitempty"`
	Role    string `json:"role,omitempty"`
	Max     string `json:"max,omitempty"`
	MaxSais bool   `json:"max_saisi,omitempty"`
	Defaut  int    `json:"defaut,omitempty"` // maximum saisi d'une feuille neuve
	Depart  string `json:"depart,omitempty"` // « max » : l'actuel part au maximum
}

// Competence : Saisie dit ce que le joueur remplit (points, coche, aucune).
type Competence struct {
	Cle    string `json:"cle"`
	Nom    string `json:"nom"`
	Carac  string `json:"carac,omitempty"`
	Base   string `json:"base,omitempty"`
	Saisie string `json:"saisie,omitempty"`
}

// Champ : une autre saisie de la feuille. Genre : nombre, texte, choix, de, coche, carac. MJ : le
// champ est ajouté aux secrets du MJ.
type Champ struct {
	Cle     string   `json:"cle"`
	Nom     string   `json:"nom"`
	Genre   string   `json:"genre"`
	Options []string `json:"options,omitempty"`
	Vide    string   `json:"vide,omitempty"`   // libellé du choix vide
	Defaut  any      `json:"defaut,omitempty"` // nombre, texte ou booléen selon le genre
	MJ      bool     `json:"mj,omitempty"`
	// Min et Max bornent la saisie d'un champ de genre nombre ; absents : aucune borne.
	Min *int `json:"min,omitempty"`
	Max *int `json:"max,omitempty"`
}

// Derivee : une valeur calculée ; Si la fait disparaître quand la condition est fausse.
type Derivee struct {
	Cle     string `json:"cle"`
	Nom     string `json:"nom"`
	Abrege  string `json:"abrege,omitempty"`
	Formule string `json:"formule"`
	Si      string `json:"si,omitempty"`
	Divers  bool   `json:"divers,omitempty"`
}

// GroupeCibles : plusieurs valeurs qu'un seul bonus change d'un coup (« groupe.<clé> »), avec une
// seule ligne de détail. Cibles : des valeurs dérivées (v.x) ou des compétences (comp.x).
type GroupeCibles struct {
	Cle    string   `json:"cle"`
	Nom    string   `json:"nom"`
	Cibles []string `json:"cibles"`
}

// Attaque : un type d'attaque.
type Attaque struct {
	Cle        string `json:"cle"`
	Nom        string `json:"nom"`
	Jet        string `json:"jet,omitempty"`
	Bonus      string `json:"bonus,omitempty"`
	DegatsPlus string `json:"degats_plus,omitempty"`
	// Contre : la valeur de la cible que vise l'attaque (« cible.v.x ») ; le jet la lit sous le nom
	// « defense ».
	Contre string `json:"contre,omitempty"`
	// DegatsJet : formule ajoutée aux dégâts de la part principale, après le facteur du palier ; elle
	// lit rang_jet, total, et marge et ecart si le jet a un seuil.
	DegatsJet string `json:"degats_jet,omitempty"`
	// Defenses : ce que le défenseur oppose, au choix du MJ ; le jet de l'attaque a une opposition.
	Defenses []Defense `json:"defenses,omitempty"`
	// TypeDegats : le type par défaut de la part principale des attaques de ce genre.
	TypeDegats string `json:"type_degats,omitempty"`
	// Tables : palier du jet → table, à la place de celle du palier. Celles d'une arme passent avant.
	Tables map[string]string `json:"tables,omitempty"`
	// Ressource : la jauge visée au lieu de la vie ; RessourceSi : une autre, à une condition.
	Ressource   string       `json:"ressource,omitempty"`
	RessourceSi *RessourceSi `json:"ressource_si,omitempty"`
	// Encaissement : ce que la cible peut faire une fois touchée, avant de subir.
	Encaissement *Encaissement `json:"encaissement,omitempty"`
	// Effets d'un coup qui porte ; ils lisent en plus « subis », les dégâts vraiment reçus.
	Effets []EffetJet `json:"effets,omitempty"`
}

// RessourceSi : la jauge visée quand Si est vrai ; il lit « degats », ce que la cible va subir.
type RessourceSi struct {
	Ressource string `json:"ressource"`
	Si        string `json:"si"`
}

// Encaissement : la cible lance Jet (qui lit Valeur sous « valeur » et « bonus »), paie Cout, ou les
// deux. Si : quand il est proposé ; Facultatif : elle peut s'en passer. Degats : ce qui reste, en lisant
// « degats » et, avec un jet, encaisse.total, .rang et .reussi. Echec : l'état que pose un jet raté.
type Encaissement struct {
	Nom        string            `json:"nom"`
	Jet        string            `json:"jet,omitempty"`
	Valeur     string            `json:"valeur,omitempty"`
	Si         string            `json:"si,omitempty"`
	Facultatif bool              `json:"facultatif,omitempty"`
	Cout       map[string]string `json:"cout,omitempty"`
	Degats     string            `json:"degats"`
	Echec      *EtatPose         `json:"echec,omitempty"`
}

// EtatPose : un état et ses rounds (0 : sans fin).
type EtatPose struct {
	Etat  string `json:"etat"`
	Duree int    `json:"duree,omitempty"`
}

// ValeurArme : un nombre, ou une case à cocher (genre « coche », rangée 1 ou 0).
type ValeurArme struct {
	Cle    string `json:"cle"`
	Nom    string `json:"nom"`
	Genre  string `json:"genre"`
	Defaut int    `json:"defaut,omitempty"`
}

// Test : un jet sur une caractéristique ou une compétence. Avec (compétence seulement) : la
// caractéristique associée, choisie en lançant, ou celle de la compétence.
type Test struct {
	Cle  string `json:"cle"`
	Nom  string `json:"nom"`
	Jet  string `json:"jet"`
	Sur  string `json:"sur"`            // competences ou caracteristiques
	Avec string `json:"avec,omitempty"` // choix ou liee ; vide : aucune
}

// EffetJet : ce qu'un verdict ou une ligne de table change à une jauge, ou à une réserve de la table.
// Valeur : une formule, négative pour retirer.
type EffetJet struct {
	Qui       string `json:"qui,omitempty"` // soi (défaut) ou cible
	Ressource string `json:"ressource,omitempty"`
	Reserve   string `json:"reserve,omitempty"`
	Valeur    string `json:"valeur"`
	Si        string `json:"si,omitempty"`
}

// TableTirage : des lignes par plage, sans trou ni chevauchement. Des : une notation. Joueurs : ils la voient.
type TableTirage struct {
	Cle          string       `json:"cle"`
	Nom          string       `json:"nom"`
	Des          string       `json:"des"`
	Modificateur string       `json:"modificateur,omitempty"`
	Joueurs      bool         `json:"joueurs,omitempty"`
	Lignes       []LigneTable `json:"lignes"`
}

// LigneTable : de De à A (inclus) ; la première et la dernière s'ouvrent si l'on omet le bout. Rien ne
// s'applique seul. Table : une autre table à lancer.
type LigneTable struct {
	De     *int       `json:"de,omitempty"`
	A      *int       `json:"a,omitempty"`
	Texte  string     `json:"texte"`
	Etat   string     `json:"etat,omitempty"`
	Duree  int        `json:"duree,omitempty"` // rounds ; 0 : sans fin
	Degats string     `json:"degats,omitempty"`
	Effets []EffetJet `json:"effets,omitempty"`
	Table  string     `json:"table,omitempty"`
}

// Reserve : un compteur commun à toute la table, un par univers. Visible : les joueurs le voient.
type Reserve struct {
	Cle     string `json:"cle"`
	Nom     string `json:"nom"`
	Max     int    `json:"max"`
	Visible bool   `json:"visible,omitempty"`
}

// Defense : un jet opposé à une attaque. Valeur est évaluée sur la cible (« cible.… »).
type Defense struct {
	Cle    string `json:"cle"`
	Nom    string `json:"nom"`
	Valeur string `json:"valeur"`
}

// ---------------------------------------------------------------- jets

// Jet : un réglage du pipeline unique (lancer, relancer, exploser, garder, valoir, sommer,
// modifier, comparer, classer). Nombre, Faces et les autres textes sont des formules.
type Jet struct {
	Cle string `json:"cle"`
	Nom string `json:"nom,omitempty"`
	// Parametres : des nombres demandés au moment du jet, que ses formules lisent sous « p.<clé> ».
	Parametres []Parametre `json:"parametres,omitempty"`
	// Resultats : ce que le jet montre en plus de son total, plusieurs à la fois ; lus « res.<clé> ».
	Resultats []ResultatJet `json:"resultats,omitempty"`
	// Compte : une formule qui remplace la somme des dés, lue alors sous « brut ».
	Compte       string      `json:"compte,omitempty"`
	Des          []De        `json:"des"`
	Garder       *Garder     `json:"garder,omitempty"` // sur l'ensemble des groupes
	Vaut         string      `json:"vaut,omitempty"`   // ce que compte un dé gardé ; vide : « de »
	Modificateur string      `json:"modificateur,omitempty"`
	Seuil        string      `json:"seuil,omitempty"`
	Sens         string      `json:"sens,omitempty"` // au_moins (défaut) ou au_plus
	Marge        string      `json:"marge,omitempty"`
	Paliers      []Palier    `json:"paliers,omitempty"` // le premier vrai l'emporte
	Opposition   *Opposition `json:"opposition,omitempty"`
	Variantes    []Variante  `json:"variantes,omitempty"`
	Depenses     []Depense   `json:"depenses,omitempty"`
	Saisie       string      `json:"saisie,omitempty"` // garde (défaut), total, valeur, chaque
	// Localisation : où porte une réussite, seulement affichée.
	Localisation *Localisation `json:"localisation,omitempty"`
}

// Parametre d'un jet. Defaut : une formule (vide : 0), ramenée entre Min et Max.
type Parametre struct {
	Cle    string `json:"cle"`
	Nom    string `json:"nom"`
	Defaut string `json:"defaut,omitempty"`
	Min    int    `json:"min,omitempty"`
	Max    int    `json:"max"`
}

// ResultatJet : un nombre calculé d'après les dés. Negatif : son nom quand il est sous zéro.
type ResultatJet struct {
	Cle     string `json:"cle"`
	Nom     string `json:"nom"`
	Negatif string `json:"negatif,omitempty"`
	Formule string `json:"formule"`
}

// Localisation : une formule du contexte du jet, et des zones par plage de valeurs.
type Localisation struct {
	Formule string `json:"formule"`
	Zones   []Zone `json:"zones"`
}

// Zone : de a a (inclus) ; sans trou ni chevauchement.
type Zone struct {
	De  int    `json:"de"`
	A   int    `json:"a"`
	Nom string `json:"nom"`
}

// De : un groupe de dés, d'un nombre de faces (Faces) ou d'une sorte du pack (De). Cle : son nom dans les
// formules (« des.<clé>.total »). Signe « moins » : ses dés se soustraient.
type De struct {
	Cle      string    `json:"cle,omitempty"`
	Nombre   string    `json:"nombre"`
	Faces    string    `json:"faces,omitempty"`
	De       string    `json:"de,omitempty"`
	Signe    string    `json:"signe,omitempty"`
	Relance  *Relance  `json:"relance,omitempty"`
	Explose  *Relance  `json:"explose,omitempty"`
	Garder   *Garder   `json:"garder,omitempty"`
	Dizaines *Dizaines `json:"dizaines,omitempty"` // d100 seulement
}

// Relance d'un dé (ou explosion). Mode : cumule (s'ajoute au même dé), retranche (s'en soustrait) ou
// ajoute (un dé de plus) ; vide : une relance remplace, une explosion cumule. Quand « garde » : une
// explosion attend qu'on ait gardé les dés, et n'est que pour eux. Max : 20 au plus (0 : 20).
type Relance struct {
	Si    string `json:"si"`
	Mode  string `json:"mode,omitempty"`
	Quand string `json:"quand,omitempty"`
	Max   int    `json:"max,omitempty"`
}

// Garder : les « nombre » dés les plus hauts ou les plus bas ; choix (sur tout le jet seulement) : au
// plus « nombre » dés, que le joueur choisit une fois les dés lancés.
type Garder struct {
	Quoi   string `json:"quoi"` // haut, bas ou choix
	Nombre string `json:"nombre"`
}

// Dizaines lancées en plus d'un d100.
type Dizaines struct {
	Plus   string `json:"plus"`
	Garder string `json:"garder"` // haut ou bas
}

// Palier : un verdict possible.
type Palier struct {
	Cle      string  `json:"cle"`
	Nom      string  `json:"nom,omitempty"`
	Si       string  `json:"si"`
	Reussite bool    `json:"reussite"`
	Rang     int     `json:"rang"`
	Degats   *Degats `json:"degats,omitempty"`
	// Effets : ce que ce verdict change aux jauges ; Table : celle qu'il propose de lancer.
	Effets []EffetJet `json:"effets,omitempty"`
	Table  string     `json:"table,omitempty"`
}

// Degats : ce qu'un palier fait aux dégâts.
type Degats struct {
	Facteur int    `json:"facteur"`
	Sur     string `json:"sur"` // total, des ou max
	// Plus : des dés ajoutés à la part principale après le facteur, jamais multipliés.
	Plus string `json:"plus,omitempty"`
	// Relance : les dés du coup se relancent, après le facteur.
	Relance *RelanceDegats `json:"relance,omitempty"`
}

// RelanceDegats : les dés de l'arme lancés Fois fois de plus, jamais multipliés. Bonus : ses nombres fixes
// comptent à chaque fois ; Parts : les dés des dégâts en plus (feu…) se relancent aussi.
type RelanceDegats struct {
	Fois  int  `json:"fois"`
	Bonus bool `json:"bonus,omitempty"`
	Parts bool `json:"parts,omitempty"`
}

// relancesMax : fois qu'un palier relance les dés d'un coup.
const relancesMax = 10

// Opposition : un second jet ; Compare donne l'ordre des comparaisons.
type Opposition struct {
	Jet     string   `json:"jet"`
	Compare []string `json:"compare"`           // rang, marge, total
	Egalite string   `json:"egalite,omitempty"` // attaquant ou defenseur
}

// Variante : un réglage nommé ; ce qu'elle donne remplace la partie correspondante du jet.
type Variante struct {
	Cle          string   `json:"cle"`
	Nom          string   `json:"nom,omitempty"`
	Des          []De     `json:"des,omitempty"`
	Garder       *Garder  `json:"garder,omitempty"`
	Vaut         string   `json:"vaut,omitempty"`
	Modificateur string   `json:"modificateur,omitempty"`
	Seuil        string   `json:"seuil,omitempty"`
	Sens         string   `json:"sens,omitempty"`
	Marge        string   `json:"marge,omitempty"`
	Paliers      []Palier `json:"paliers,omitempty"`
	Saisie       string   `json:"saisie,omitempty"`
	// Annule : les variantes du même jet qu'elle annule (pas elle-même) ; il suffit de le dire d'un côté.
	Annule []string `json:"annule,omitempty"`
}

// Depense : après le jet, payer une ressource. Genre : ajouter (Valeur au total), relancer, ou
// palier (passer au palier Palier).
type Depense struct {
	Cle       string `json:"cle"`
	Nom       string `json:"nom,omitempty"`
	Ressource string `json:"ressource"`
	Cout      string `json:"cout,omitempty"` // vide : 1
	Genre     string `json:"genre"`
	Valeur    string `json:"valeur,omitempty"`
	Palier    string `json:"palier,omitempty"`
	Si        string `json:"si,omitempty"`
	// Montant : un nombre choisi en payant, que Cout et Valeur lisent sous « montant ».
	Montant *Montant `json:"montant,omitempty"`
}

// Montant : les bornes d'une dépense libre (deux formules).
type Montant struct {
	Min string `json:"min,omitempty"` // vide : 1
	Max string `json:"max"`
}

// ---------------------------------------------------------------- progression, repos, feuille

// Progression ; absente : saisie libre.
type Progression struct {
	NiveauMax  int     `json:"niveau_max,omitempty"`
	Gains      []Gain  `json:"gains,omitempty"`
	Points     int     `json:"points,omitempty"`
	CoutRang   string  `json:"cout_rang,omitempty"`
	RangPermis string  `json:"rang_permis,omitempty"`
	Report     bool    `json:"report,omitempty"`
	Aide       string  `json:"aide,omitempty"`
	Etapes     []Etape `json:"etapes,omitempty"`
}

// Gain à chaque niveau. De désigne un champ de genre « de », ou donne les dés (« 2d6 ») ; la formule lit
// alors « de_saisi ».
type Gain struct {
	Cible   string `json:"cible"` // ressource.<cle>.max
	Formule string `json:"formule"`
	De      string `json:"de,omitempty"` // champ.<cle> ou des dés
	Min     int    `json:"min,omitempty"`
}

// Etape : un écran de plus de la montée aux niveaux donnés.
type Etape struct {
	Cle     string `json:"cle"`
	Nom     string `json:"nom"`
	Aide    string `json:"aide,omitempty"`
	Niveaux []int  `json:"niveaux"`
}

// Repos : ce qu'il coûte et ce qu'il rend, par ressource. Avec De, les formules lisent « de_lance ».
type Repos struct {
	Cle         string            `json:"cle"`
	Nom         string            `json:"nom"`
	Aide        string            `json:"aide,omitempty"`
	Cout        map[string]string `json:"cout,omitempty"`
	Rend        map[string]string `json:"rend,omitempty"`
	De          string            `json:"de,omitempty"` // champ.<cle> ou des dés
	NouveauJour bool              `json:"nouveau_jour,omitempty"`
}

// Feuille : sa mise en page, pour la lecture. Ce qu'elle ne place pas s'affiche à la fin, sauf ce que
// Masques nomme (le MJ est prévenu si la feuille le porte). Sans pages : la disposition par défaut.
type Feuille struct {
	Pages   []Page `json:"pages,omitempty"`
	Masques []Bloc `json:"masques,omitempty"`
}

// Page de la feuille : des colonnes de blocs.
type Page struct {
	Titre    string   `json:"titre,omitempty"`
	Colonnes [][]Bloc `json:"colonnes"`
}

// Bloc : Cles restreint ce qu'il montre ; Type, le type de parcours ; Champ, le champ d'un texte.
type Bloc struct {
	Bloc  string   `json:"bloc"`
	Titre string   `json:"titre,omitempty"`
	Cles  []string `json:"cles,omitempty"`
	Type  string   `json:"type,omitempty"`
	Champ string   `json:"champ,omitempty"`
}

// Monnaie : Vaut est sa valeur dans la plus petite (pour afficher un total, jamais pour changer) ;
// Abrege, ce qui suit un montant dans un texte (sinon le nom).
type Monnaie struct {
	Cle    string `json:"cle"`
	Nom    string `json:"nom"`
	Abrege string `json:"abrege,omitempty"`
	Vaut   int    `json:"vaut"`
}

// ---------------------------------------------------------------- combat

// Combat : ce que le pack dit du déroulement.
type Combat struct {
	Initiative string `json:"initiative,omitempty"`
	// InitiativeJet : le jet qui donne l'ordre ; il lit Initiative sous « bonus ».
	InitiativeJet *InitiativeJet `json:"initiative_jet,omitempty"`
	Egalite       []string       `json:"egalite,omitempty"` // « camp » ou une formule
	Budget        [][]string     `json:"budget,omitempty"`  // attaque, mouvement, limitee ; absent : libre
	Reduction     string         `json:"reduction,omitempty"`
	// ReductionSansJet : remplace Reduction pour des dégâts sans jet d'attaque ; absente : aucune.
	ReductionSansJet string `json:"reduction_sans_jet,omitempty"`
	// Sauvegardes : jets demandés par le MJ à des combattants, avec une difficulté.
	Sauvegardes []Sauvegarde `json:"sauvegardes,omitempty"`
	// Pertes : jets qui font perdre une ressource selon leur verdict.
	Pertes []Perte `json:"pertes,omitempty"`
	Etats  []Etat  `json:"etats,omitempty"`
	// TypesDegats : les types de dégâts ; ModesDegats : ce qu'une résistance leur fait, appliqués
	// dans cet ordre.
	TypesDegats []TypeDegats `json:"types_degats,omitempty"`
	ModesDegats []ModeDegats `json:"modes_degats,omitempty"`
	// Test : le test de caractéristique ; absent : aucun.
	Test *TestCarac `json:"test,omitempty"`
	// Ressources : celles que le combat montre et dépense, en plus de la vie ; absent : toutes, vide :
	// aucune. Afficheur : celles que la télé de la table montre pour les PJ ; absent : la vie seule.
	Ressources []string `json:"ressources,omitzero"`
	Afficheur  []string `json:"afficheur,omitempty"`
	// Reserves : les compteurs communs de la table.
	Reserves []Reserve `json:"reserves,omitempty"`
}

// InitiativeJet : lancé au début du combat, et à chaque round si ChaqueRound.
type InitiativeJet struct {
	Jet         string `json:"jet"`
	ChaqueRound bool   `json:"chaque_round,omitempty"`
}

// TypeDegats : un type de dégâts.
type TypeDegats struct {
	Cle string `json:"cle"`
	Nom string `json:"nom"`
}

// ModeDegats : un mode de résistance ; Formule lit « degats » et « valeur » et donne les dégâts.
type ModeDegats struct {
	Cle     string `json:"cle"`
	Nom     string `json:"nom"`
	Formule string `json:"formule,omitempty"`
}

// Sauvegarde : un jet que lit « bonus » (formule du contexte d'un combattant), « divers » et « difficulte ».
type Sauvegarde struct {
	Cle   string `json:"cle"`
	Nom   string `json:"nom"`
	Jet   string `json:"jet"`
	Bonus string `json:"bonus,omitempty"`
}

// Perte : un jet qui fait perdre une ressource ; Valeur (formule du contexte du combattant) est lue
// par le jet sous « valeur » et « bonus ».
type Perte struct {
	Cle       string `json:"cle"`
	Nom       string `json:"nom"`
	Ressource string `json:"ressource"`
	Jet       string `json:"jet"`
	Valeur    string `json:"valeur"`
}

// TestCarac : le jet d'un test de caractéristique. Il lit « valeur » (la caractéristique), « bonus »
// (son modificateur, ou sa valeur si elle n'en a pas), « divers » et « difficulte ». Superieure : la
// variante d'un combattant dont la caractéristique est supérieure.
type TestCarac struct {
	Jet        string `json:"jet"`
	Superieure string `json:"superieure,omitempty"`
}

// Etat d'un combattant.
type Etat struct {
	Cle          string             `json:"cle"`
	Nom          string             `json:"nom"`
	Description  string             `json:"description,omitempty"`
	Bonus        []Bonus            `json:"bonus,omitempty"`
	Jets         map[string]EtatJet `json:"jets,omitempty"` // par clé de jet
	Bloque       bool               `json:"bloque,omitempty"`
	CritiqueAuto bool               `json:"critique_automatique,omitempty"`
	UneAction    bool               `json:"une_action,omitempty"`
	Action       string             `json:"action,omitempty"` // coût pour prendre l'état : attaque ou limitee
	Fin          string             `json:"fin,omitempty"`    // round ou tour
}

// EtatJet : ce qu'un état change à un jet du porteur.
type EtatJet struct {
	Modificateur string `json:"modificateur,omitempty"`
	FacesMax     int    `json:"faces_max,omitempty"`
	Variante     string `json:"variante,omitempty"`
}

// Bonus : Cible est carac.x, comp.x, v.x, champ.x, ressource.x.max ou « degats » ; Valeur une
// formule.
type Bonus struct {
	Cible  string `json:"cible"`
	Valeur string `json:"valeur"`
}

// Vide : un pack sans rien, valide.
func Vide() *Pack {
	return &Pack{Format: Format, Version: Version, Cle: "vide", Titre: "Pack vide"}
}

// AUneFeuille : le pack décrit une feuille chiffrée ; sans cela, la feuille n'a que ses textes, son
// inventaire et sa bourse.
func (p *Pack) AUneFeuille() bool {
	return p != nil && len(p.Caracteristiques)+len(p.Ressources)+len(p.Competences)+len(p.Champs)+len(p.Derivees)+len(p.Attaques) > 0
}

// RessourcesCombat : les ressources que le combat suit, sans celle de la vie.
func (p *Pack) RessourcesCombat() []string {
	if p.Combat != nil && p.Combat.Ressources != nil {
		return p.Combat.Ressources
	}
	out := []string{}
	for _, r := range p.Ressources {
		if r.Role != RoleVie {
			out = append(out, r.Cle)
		}
	}
	return out
}
