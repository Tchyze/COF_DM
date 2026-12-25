package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// outil : un outil MCP, traduit en un ou plusieurs appels de l'API (docs/API.md).
type outil struct {
	Nom         string
	Titre       string
	Description string
	Proprietes  map[string]any // propriétés du schéma JSON des arguments
	Requis      []string
	Lecture     bool   // ne modifie rien
	Destructif  bool   // peut effacer ou remplacer quelque chose
	Fonction    string // fonctionnalité optionnelle dont il dépend (internal/modele) ; coupée, il n'est pas proposé
	Faire       func(c *Client, a arguments) (any, error)
}

func (o outil) description() map[string]any {
	schema := map[string]any{"type": "object", "properties": o.Proprietes}
	if o.Proprietes == nil {
		schema["properties"] = map[string]any{}
	}
	if len(o.Requis) > 0 {
		schema["required"] = o.Requis
	}
	return map[string]any{
		"name": o.Nom, "title": o.Titre, "description": o.Description, "inputSchema": schema,
		"annotations": map[string]any{"title": o.Titre, "readOnlyHint": o.Lecture,
			"destructiveHint": o.Destructif, "idempotentHint": o.Lecture, "openWorldHint": false},
	}
}

// Propriétés du schéma des arguments.
func entier(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}
func texte(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
func booleen(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}
func objet(desc string) map[string]any { return map[string]any{"type": "object", "description": desc} }
func entiers(desc string) map[string]any {
	return map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": desc}
}
func textes(desc string) map[string]any {
	return map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": desc}
}
func choix(desc string, valeurs ...string) map[string]any {
	return map[string]any{"type": "string", "enum": valeurs, "description": desc}
}

// arguments : les arguments d'un appel d'outil, tels que le client les envoie.
type arguments map[string]any

func (a arguments) a(cle string) bool { v, ok := a[cle]; return ok && v != nil }

// entier : un nombre entier (un nombre écrit en chaîne est accepté).
func (a arguments) entier(cle string) (int64, bool, error) {
	v, ok := a[cle]
	if !ok || v == nil {
		return 0, false, nil
	}
	switch n := v.(type) {
	case float64:
		if n != math.Trunc(n) {
			return 0, true, fmt.Errorf("%s : un nombre entier est attendu", cle)
		}
		return int64(n), true, nil
	case string:
		i, err := strconv.ParseInt(strings.TrimSpace(n), 10, 64)
		if err != nil {
			return 0, true, fmt.Errorf("%s : un nombre entier est attendu", cle)
		}
		return i, true, nil
	}
	return 0, true, fmt.Errorf("%s : un nombre entier est attendu", cle)
}

func (a arguments) id(cle string) (int64, error) {
	n, ok, err := a.entier(cle)
	if err != nil {
		return 0, err
	}
	if !ok || n <= 0 {
		return 0, fmt.Errorf("%s : identifiant obligatoire", cle)
	}
	return n, nil
}

func (a arguments) texte(cle string) string {
	switch v := a[cle].(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return ""
}

func (a arguments) booleen(cle string) (bool, bool) {
	switch v := a[cle].(type) {
	case bool:
		return v, true
	case string:
		return v == "true" || v == "1" || v == "oui", true
	}
	return false, false
}

// params : la requête d'une liste, avec les arguments donnés.
func (a arguments) params(cles ...string) url.Values {
	q := url.Values{}
	for _, c := range cles {
		if v, estBool := a[c].(bool); estBool {
			if v {
				q.Set(c, "1")
			}
			continue
		}
		if s := a.texte(c); s != "" {
			q.Set(c, s)
		}
	}
	return q
}

// copier : les clés données des arguments, telles quelles, pour le corps d'une requête.
func (a arguments) copier(cles ...string) map[string]any {
	m := map[string]any{}
	for _, c := range cles {
		if a.a(c) {
			m[c] = a[c]
		}
	}
	return m
}

func chemin(format string, ids ...int64) string {
	v := make([]any, len(ids))
	for i, id := range ids {
		v[i] = id
	}
	return fmt.Sprintf(format, v...)
}

// idFiche : la fiche désignée par « id », sinon par son nom exact (« nom »).
func idFiche(c *Client, a arguments) (int64, error) {
	if a.a("id") {
		return a.id("id")
	}
	nom := a.texte("nom")
	if nom == "" {
		return 0, errors.New("donner l'identifiant de la fiche (id) ou son nom exact (nom)")
	}
	b, err := c.appel("GET", "/api/resoudre", url.Values{"nom": {nom}}, nil)
	if err != nil {
		return 0, err
	}
	var r struct {
		ID int64 `json:"id"`
	}
	if json.Unmarshal(b, &r) != nil || r.ID == 0 {
		return 0, fmt.Errorf("aucune fiche « %s »", nom)
	}
	return r.ID, nil
}

// ciblesPack : ce qu'un bonus peut changer, par les clés du pack système (feuille_personnage les donne
// dans « regles »).
const ciblesPack = "carac.<clé>, v.<valeur dérivée>, comp.<compétence>, champ.<clé>, groupe.<clé>, ressource.<clé>.max, resiste.<type de dégâts>.<mode> (la valeur est celle de la résistance, 0 si le mode ne la lit pas)"

// formeEffet : la forme d'un effet (objet, ligne d'inventaire, capacité, effet posé), pour les
// descriptions des outils qui en écrivent.
const formeEffet = "effet : {immediat: [{cible (la clé d'une ressource du pack, ex. pv), formule (5 ou 1d8+3), perte (vrai : retire)}] (4 au plus), " +
	"bonus: [{cible (" + ciblesPack + ", et pour un effet degats, degats.<type d'attaque>, arme.attaque, arme.degats), valeur (−20 à +20, négative : malus), " +
	"par_rang (vrai : × le rang de la capacité), niveau (vrai : + le niveau du PJ), carac (la clé d'une caractéristique : + son modificateur)}] (10 au plus), " +
	"recurrent: {cible (clé de ressource), formule, perte} (à la fin de chaque tour du porteur en combat), " +
	"duree: {genre (rounds, combat, repos, jour, main), rounds (1 à 999), repos (clé d'un repos du pack, vide : n'importe lequel)} (exigée avec un bonus ou un effet récurrent)}"

// formeUtilisation : la forme de l'utilisation d'un objet.
const formeUtilisation = "utilisation : {" + formeEffet + ", conso (exemplaire par défaut, charges, illimite), charges: {restantes, max, recharge (jour, repos, repos:<clé>, vide : aucune), vide (vrai : l'objet reste à 0 charge)}}"

var proprieteFiche = map[string]any{
	"id":  entier("Identifiant de la fiche"),
	"nom": texte("Nom exact de la fiche, à défaut de l'identifiant"),
}

func outils() []outil {
	lire := func(chemin string, cles ...string) func(*Client, arguments) (any, error) {
		return func(c *Client, a arguments) (any, error) { return c.appel("GET", chemin, a.params(cles...), nil) }
	}
	return []outil{
		// Lecture
		{
			Nom: "schema", Titre: "Schéma de l'univers", Lecture: true,
			Description: "Les types de fiches, leurs champs (genre, valeurs permises, types de fiches visés par une référence, champs réservés au MJ), les types de relations et le calendrier. À lire avant de créer ou de modifier une fiche.",
			Faire:       lire("/api/schema"),
		},
		{
			Nom: "statistiques", Titre: "Vue d'ensemble", Lecture: true,
			Description: "L'univers en chiffres : fiches par type, campagnes, séances, quêtes en cours, liens morts, dernières modifications.",
			Faire:       lire("/api/stats"),
		},
		{
			Nom: "chercher", Titre: "Chercher des fiches", Lecture: true,
			Description: "Liste des fiches (résumés), filtrée. q : recherche plein texte sans accents, tolérante aux fautes, \"phrase exacte\", #tag.",
			Proprietes: map[string]any{
				"q":        texte("Texte cherché dans les noms et tous les textes"),
				"type":     texte("Type de fiche : pnj, lieu, faction, objet, lore, evenement, campagne, quete, rencontre, seance, pj, secret, regle"),
				"tag":      texte("Tag"),
				"campagne": entier("Identifiant d'une campagne : ses fiches seulement"),
				"archives": booleen("Inclure les fiches archivées"),
				"limite":   entier("Nombre maximum de résultats (50 par défaut)"),
			},
			Faire: func(c *Client, a arguments) (any, error) {
				q := a.params("q", "type", "tag", "campagne", "archives", "limite")
				if q.Get("limite") == "" {
					q.Set("limite", "50")
				}
				return c.appel("GET", "/api/entites", q, nil)
			},
		},
		{
			Nom: "lire_fiche", Titre: "Lire une fiche", Lecture: true,
			Description: "Une fiche complète : ses champs, ses relations, ce qui la cite, les fiches qu'elle mentionne, ses images, ses dates en toutes lettres.",
			Proprietes:  proprieteFiche,
			Faire: func(c *Client, a arguments) (any, error) {
				id, err := idFiche(c, a)
				if err != nil {
					return nil, err
				}
				return c.appel("GET", chemin("/api/entites/%d", id), nil, nil)
			},
		},
		{
			Nom: "graphe", Fonction: "graphe", Titre: "Fiches liées", Lecture: true,
			Description: "Les fiches liées à une fiche (relations, champs de référence, mentions), jusqu'à 3 niveaux : nœuds et arêtes.",
			Proprietes: map[string]any{
				"id":         entier("Fiche de départ"),
				"profondeur": entier("1 à 3 (2 par défaut)"),
			},
			Requis: []string{"id"},
			Faire:  lire("/api/graphe", "id", "profondeur"),
		},
		{
			Nom: "chronologie", Fonction: "chronologie", Titre: "Chronologie", Lecture: true,
			Description: "Toutes les dates en jeu, dans l'ordre. Avec une campagne : la campagne et l'histoire du monde.",
			Proprietes:  map[string]any{"campagne": entier("Identifiant d'une campagne")},
			Faire:       lire("/api/chronologie", "campagne"),
		},
		{
			Nom: "qui_sait_quoi", Fonction: "secrets", Titre: "Qui sait quoi", Lecture: true,
			Description: "Les secrets, et qui (PJ, PNJ, faction) sait chacun : séance où il l'a appris et comment ; les indices (aides de jeu envoyées) que chaque PJ a reçus.",
			Proprietes:  map[string]any{"campagne": entier("Identifiant d'une campagne")},
			Faire:       lire("/api/secrets", "campagne"),
		},
		{
			Nom: "organigramme", Fonction: "organigramme", Titre: "Organigramme d'une faction", Lecture: true,
			Description: "L'arbre d'une faction : dirigeants, membres et leurs rangs, qui répond à qui, appartenances secrètes.",
			Proprietes:  map[string]any{"id": entier("Identifiant de la faction")},
			Requis:      []string{"id"},
			Faire: func(c *Client, a arguments) (any, error) {
				id, err := a.id("id")
				if err != nil {
					return nil, err
				}
				return c.appel("GET", chemin("/api/entites/%d/organigramme", id), nil, nil)
			},
		},
		{
			Nom: "partie_en_cours", Fonction: "ecran_mj", Titre: "Partie en cours", Lecture: true,
			Description: "Ce que montre l'écran du MJ : quêtes en cours, la quête choisie, sa campagne, la prochaine séance, les PJ et leur santé, la scène (fiches liées à la quête), les rencontres.",
			Proprietes:  map[string]any{"quete": entier("Identifiant d'une quête en cours (la dernière modifiée par défaut)")},
			Faire:       lire("/api/table", "quete"),
		},
		{
			Nom: "preparer_seance", Fonction: "seances", Titre: "Préparer une séance", Lecture: true,
			Description: "Ce que la campagne d'une séance a en cours : séance précédente et son résumé, où est le groupe, PJ, fils rouges, quêtes en cours et étapes restantes, secrets non révélés avec leurs indices et les PJ qui les ignorent, PNJ probables, rencontres prêtes. Pour écrire la préparation, modifier le champ « preparation » de la séance (réservé au MJ).",
			Proprietes:  proprieteFiche,
			Faire: func(c *Client, a arguments) (any, error) {
				id, err := idFiche(c, a)
				if err != nil {
					return nil, err
				}
				return c.appel("GET", chemin("/api/entites/%d/preparation", id), nil, nil)
			},
		},
		{
			Nom: "feuille_personnage", Fonction: "feuilles", Titre: "Feuille de personnage", Lecture: true,
			Description: "La feuille de personnage d'un PJ. Tout y va par les clés du pack système (« regles » les décrit) : « carac » (valeurs saisies), « ressources » ({clé: {actuel, max}}, actuel null : au maximum), « champs », « competences », « divers » ; « valeurs » : tout ce qui est calculé (carac.x, mod.x, v.x, ressource.x.max). Aussi attaques (avec « type_degats » et « parts » [{dm, type_degats}] : les dégâts en plus ; « valeurs_arme » : {clé de valeurs_arme du pack: nombre}), voies, inventaire, bourse, effets actifs, notes du MJ ; « resistances » [{type, mode, valeur}] : les résistances saisies, et « resistances_effectives » (calculées : objets, effets et capacités compris). « chiffree » faux : sans pack, les chiffres rangés ne se calculent ni ne se changent.",
			Proprietes:  proprieteFiche,
			Faire: func(c *Client, a arguments) (any, error) {
				id, err := idFiche(c, a)
				if err != nil {
					return nil, err
				}
				return c.appel("GET", chemin("/api/entites/%d/feuille", id), nil, nil)
			},
		},
		{
			Nom: "bestiaire", Titre: "Bestiaire", Lecture: true,
			Description: "Les monstres du bestiaire de l'univers, en résumé (id, nom, NC, catégorie, taille, DEF, PV, source). Lire un monstre en entier avec « monstre ».",
			Proprietes: map[string]any{
				"q":      texte("Texte cherché dans le nom, la catégorie et les tags"),
				"nc_min": entier("NC minimum"),
				"nc_max": entier("NC maximum"),
			},
			Faire: bestiaire,
		},
		{
			Nom: "monstre", Titre: "Lire un monstre", Lecture: true,
			Description: "Un monstre du bestiaire en entier : PV, « valeurs » (sous leurs noms dans le pack système : v.…, champ.…, mod.…), attaques (« type_degats », « parts » [{dm, type_degats}] et « valeurs_arme » {clé du pack: nombre} ; « zone » : {cibles_max, jet, degats, sauvegarde, difficulte, si_reussie, si_palier {clé de palier: mode}}, quand l'attaque vise plusieurs combattants), « resistances » [{type, mode, valeur}] (types et modes du pack), « ressources » {clé du pack: {actuel, max}} (ses jauges, à ne jamais dire aux joueurs), capacités, description.",
			Proprietes:  map[string]any{"id": entier("Identifiant du monstre")},
			Requis:      []string{"id"},
			Faire: func(c *Client, a arguments) (any, error) {
				id, err := a.id("id")
				if err != nil {
					return nil, err
				}
				return c.appel("GET", chemin("/api/bestiaire/%d", id), nil, nil)
			},
		},
		{
			Nom: "elements_parcours", Titre: "Éléments de parcours", Lecture: true,
			Description: "Les éléments de parcours du pack système de l'univers (voies, métiers, origines… selon ses types), en résumé : id, type, nom, étiquette, capacités rang par rang, liens. Lire un élément en entier avec « element_parcours ».",
			Proprietes: map[string]any{
				"type":      texte("Clé d'un type de parcours (sinon tous ; « types » dans la réponse les donne)"),
				"q":         texte("Texte cherché dans le nom et le nom des capacités"),
				"etiquette": choix("Seulement les éléments de cette étiquette", "officielle", "maison"),
			},
			Faire: elementsParcours,
		},
		{
			Nom: "element_parcours", Titre: "Lire un élément de parcours", Lecture: true,
			Description: "Un élément de parcours en entier (ses rangs : texte, bonus, action en combat, utilisations, effet), et les PJ qui s'en servent.",
			Proprietes:  map[string]any{"id": entier("Identifiant de l'élément")},
			Requis:      []string{"id"},
			Faire: func(c *Client, a arguments) (any, error) {
				id, err := a.id("id")
				if err != nil {
					return nil, err
				}
				return c.appel("GET", chemin("/api/pack/parcours/%d", id), nil, nil)
			},
		},
		{
			Nom: "ecrire_element_parcours", Titre: "Créer ou modifier un élément de parcours",
			Description: "Sans « id », crée l'élément ; avec, le remplace en entier (lire d'abord avec « element_parcours » et renvoyer tous ses champs). Il faut un pack système dans l'univers. " +
				"Élément : type (clé d'un type de parcours, qui ne change pas), nom, etiquette (officielle ou maison), ref, description, liens ([\"type:nom\"]), infos ([{nom, texte}]), " +
				"champs (valeurs proposées pour des champs de la feuille), modificateurs ({clé de caractéristique: nombre}), " +
				"rangs : [{nom, texte, limitee, sort, bonus: [{cible (carac.<clé>, v.<valeur dérivée>, champ.<clé>, ressource.<clé>.max), valeur (formule en texte, ex. \"1 * rang\")}], " +
				"action: {genre (sort, attaque, soin, etat, autre), cout ({clé de ressource: nombre}), attaque (clé d'une attaque), bonus, degats, type_degats (clé de combat.types_degats, ou aucun), parts ([{dm, type_degats}] : dégâts en plus, 10 au plus), soin, etat (clé d'un état du pack), zone (la capacité vise plusieurs combattants : {cibles_max (1 à 20), jet (commun ou chaque), degats (commun ou chaque), sauvegarde (clé de combat.sauvegardes), difficulte (formule de l'attaquant, att.…), si_reussie (clé de combat.modes_degats, ou aucun), si_palier ({clé d'un palier du jet de sauvegarde: mode})})}, utilisations: {fois, par (combat, jour, repos:<clé>, main)}, " +
				"effet: {immediat: [{cible (clé de ressource), formule, perte}], bonus: [{cible, valeur}], recurrent, duree: {genre (rounds, combat, repos, jour, main), rounds, repos}}}]. " +
				"Renommer une voie la renomme aussi sur les feuilles et dans les liens. N'utiliser que ce que le MJ fournit : aucun texte des livres.",
			Proprietes: map[string]any{
				"id":      entier("Identifiant de l'élément à remplacer (absent : création)"),
				"element": objet("L'élément en entier"),
			},
			Requis: []string{"element"},
			Faire:  ecrireElementParcours,
		},
		{
			Nom: "difficulte_rencontre", Fonction: "rencontres", Titre: "Difficulté d'une rencontre", Lecture: true,
			Description: "Les créatures d'une rencontre et sa difficulté face aux PJ de sa campagne (selon le pack système de l'univers).",
			Proprietes: map[string]any{
				"id":        entier("Identifiant de la rencontre"),
				"condition": texte("Clé d'une condition du pack (terrain, obscurité…)"),
				"nb_pj":     entier("Évaluer face à ce nombre de PJ"),
				"niveau_pj": entier("Évaluer face à ce niveau moyen"),
			},
			Requis: []string{"id"},
			Faire: func(c *Client, a arguments) (any, error) {
				id, err := a.id("id")
				if err != nil {
					return nil, err
				}
				return c.appel("GET", chemin("/api/entites/%d/difficulte", id), a.params("condition", "nb_pj", "niveau_pj"), nil)
			},
		},
		{
			Nom: "combats", Fonction: "combat", Titre: "Combats", Lecture: true,
			Description: "Les combats de l'univers (en cours d'abord) : round, PJ, ennemis, issue, rencontre, séance.",
			Proprietes: map[string]any{
				"seance":   entier("Ceux d'une séance"),
				"en_cours": booleen("Seulement ceux qui ne sont pas terminés"),
			},
			Faire: lire("/api/combats", "seance", "en_cours"),
		},
		{
			Nom: "combat", Fonction: "combat", Titre: "Lire un combat", Lecture: true,
			Description: "Un combat en entier : ordre d'initiative, combattants, journal, récapitulatif s'il est terminé.",
			Proprietes:  map[string]any{"id": entier("Identifiant du combat")},
			Requis:      []string{"id"},
			Faire: func(c *Client, a arguments) (any, error) {
				id, err := a.id("id")
				if err != nil {
					return nil, err
				}
				return c.appel("GET", chemin("/api/combats/%d", id), nil, nil)
			},
		},
		{
			Nom: "journal", Titre: "Journal des modifications", Lecture: true,
			Description: "Les dernières modifications de l'univers, avec leur auteur.",
			Proprietes:  map[string]any{"limite": entier("Nombre de lignes (100 par défaut)")},
			Faire:       lire("/api/journal", "limite"),
		},
		{
			Nom: "jets", Fonction: "des", Titre: "Jets de dés de la table", Lecture: true,
			Description: "Les derniers jets de dés de la partie (MJ et joueurs, jets cachés du MJ compris), gardés tant que l'application tourne.",
			Proprietes:  map[string]any{"depuis": entier("Seulement les jets après cet identifiant")},
			Faire:       lire("/api/des", "depuis"),
		},
		{
			Nom: "liens_morts", Titre: "Liens morts", Lecture: true,
			Description: "Les [[Nom]] qui ne mènent à aucune fiche, et les fiches où ils sont.",
			Faire:       lire("/api/liens-morts"),
		},

		// Écriture
		{
			Nom: "creer_fiche", Titre: "Créer une fiche",
			Description: "Crée une fiche. data : les champs du type (voir « schema ») ; une référence se donne par l'identifiant de la fiche visée ; dans un texte long, [[Nom]] crée un lien. Rien n'est créé si un champ est refusé : l'erreur dit lequel et pourquoi. Fiche Objet utilisable (potion, baguette à charges…) : data.equipement.utilisation, " + formeUtilisation + ".",
			Proprietes: map[string]any{
				"type": texte("Type de fiche (voir « schema »)"),
				"nom":  texte("Nom de la fiche"),
				"data": objet("Champs du type"),
				"tags": textes("Tags"),
			},
			Requis: []string{"type", "nom"},
			Faire: func(c *Client, a arguments) (any, error) {
				return c.appel("POST", "/api/entites", nil, a.copier("type", "nom", "data", "tags"))
			},
		},
		{
			Nom: "modifier_fiche", Titre: "Modifier une fiche",
			Description: "Modifie une fiche en partie : seuls les champs donnés dans data changent ; un champ à null est effacé. Renommer une fiche réécrit les [[Ancien nom]] des autres fiches. tags remplace tous les tags. modifie (facultatif) : la valeur lue, pour refuser si la fiche a changé entre-temps. Fiche Objet utilisable : data.equipement.utilisation (donner tout equipement), " + formeUtilisation + ".",
			Proprietes: map[string]any{
				"id":      entier("Identifiant de la fiche"),
				"nom":     texte("Nouveau nom"),
				"data":    objet("Champs à changer"),
				"tags":    textes("Tous les tags de la fiche"),
				"modifie": map[string]any{"type": "number", "description": "Champ « modifie » de la fiche lue"},
			},
			Requis: []string{"id"},
			Faire: func(c *Client, a arguments) (any, error) {
				id, err := a.id("id")
				if err != nil {
					return nil, err
				}
				corps := a.copier("nom", "data", "tags", "modifie")
				if len(corps) == 0 {
					return nil, errors.New("rien à modifier : donner nom, data ou tags")
				}
				return c.appel("PATCH", chemin("/api/entites/%d", id), nil, corps)
			},
		},
		{
			Nom: "archiver_fiche", Titre: "Archiver une fiche", Destructif: true,
			Description: "Archive une fiche (masquée, récupérable) ou la restaure (archive: false). Une fiche ne s'efface pas d'ici : l'effacement définitif reste au MJ, dans l'application.",
			Proprietes: map[string]any{
				"id":      entier("Identifiant de la fiche"),
				"archive": booleen("true : archiver (par défaut) ; false : restaurer"),
			},
			Requis: []string{"id"},
			Faire: func(c *Client, a arguments) (any, error) {
				id, err := a.id("id")
				if err != nil {
					return nil, err
				}
				archive, ok := a.booleen("archive")
				if !ok {
					archive = true
				}
				return c.appel("POST", chemin("/api/entites/%d/archive", id), nil, map[string]any{"archive": archive})
			},
		},
		{
			Nom: "avancer_temps", Titre: "Avancer le temps d'une campagne",
			Description: "Avance de « jours » jours (1 à 999) la date actuelle (en jeu) d'une campagne, selon le calendrier du monde, et le note au journal. Rend l'ancienne et la nouvelle date, les événements du monde franchis (de la campagne et de l'histoire du monde) et les PJ à qui proposer un nouveau jour (rien n'est fait sur leurs feuilles). Refusé si la campagne n'a pas de date actuelle. Si un combat est en cours (de la campagne, ou sans campagne), l'outil s'arrête et demande confirmation : ne passer confirmer: true que si le MJ le veut. À ne faire que si le MJ le demande.",
			Proprietes: map[string]any{
				"campagne":  entier("Identifiant de la campagne"),
				"jours":     entier("Nombre de jours (1 à 999 ; une semaine : le nombre de jours de la semaine du calendrier)"),
				"confirmer": booleen("true : avancer même si un combat est en cours"),
			},
			Requis: []string{"campagne", "jours"},
			Faire: func(c *Client, a arguments) (any, error) {
				id, err := a.id("campagne")
				if err != nil {
					return nil, err
				}
				return c.appel("POST", chemin("/api/campagnes/%d/temps", id), nil, a.copier("jours", "confirmer"))
			},
		},
		{
			Nom: "partager_fiche", Titre: "Partager avec les joueurs",
			Description: "Rend une fiche visible des joueurs (sans ses champs réservés au MJ), ou la leur retire (partage: false). Une fiche « Secret » ne se partage pas.",
			Proprietes: map[string]any{
				"id":      entier("Identifiant de la fiche"),
				"partage": booleen("true : partager (par défaut) ; false : retirer"),
			},
			Requis: []string{"id"},
			Faire: func(c *Client, a arguments) (any, error) {
				id, err := a.id("id")
				if err != nil {
					return nil, err
				}
				partage, ok := a.booleen("partage")
				if !ok {
					partage = true
				}
				return c.appel("POST", chemin("/api/entites/%d/partage", id), nil, map[string]any{"partage": partage})
			},
		},
		{
			Nom: "relier", Titre: "Créer une relation",
			Description: "Crée une relation de la fiche a vers la fiche b (types dans « schema » : membre, allie, ennemi, famille…). rang et superieur servent aux membres d'une faction ; secrete : connue du MJ seulement ; contexte : une fiche qui situe la relation (pour « sait » : la séance) ; note : précision, ou libellé pour le type « autre ».",
			Proprietes: map[string]any{
				"a":         entier("Fiche de départ"),
				"b":         entier("Fiche d'arrivée"),
				"type":      texte("Type de relation"),
				"rang":      texte("Rang dans la faction"),
				"superieur": entier("Supérieur dans la faction (fiche)"),
				"secrete":   booleen("Connue du MJ seulement"),
				"contexte":  entier("Fiche qui situe la relation"),
				"note":      texte("Note"),
			},
			Requis: []string{"a", "b", "type"},
			Faire: func(c *Client, a arguments) (any, error) {
				return c.appel("POST", "/api/relations", nil, a.copier("a", "b", "type", "rang", "superieur", "secrete", "contexte", "note"))
			},
		},
		{
			Nom: "modifier_relation", Titre: "Modifier une relation",
			Description: "Modifie une relation (identifiant lu dans les relations d'une fiche). superieur ou contexte à 0 les retire.",
			Proprietes: map[string]any{
				"id":        entier("Identifiant de la relation"),
				"type":      texte("Type de relation"),
				"rang":      texte("Rang"),
				"superieur": entier("Supérieur (0 : aucun)"),
				"secrete":   booleen("Connue du MJ seulement"),
				"contexte":  entier("Fiche qui situe la relation (0 : aucune)"),
				"note":      texte("Note"),
			},
			Requis: []string{"id"},
			Faire: func(c *Client, a arguments) (any, error) {
				id, err := a.id("id")
				if err != nil {
					return nil, err
				}
				corps := a.copier("type", "rang", "superieur", "secrete", "contexte", "note")
				if len(corps) == 0 {
					return nil, errors.New("rien à modifier")
				}
				return c.appel("PATCH", chemin("/api/relations/%d", id), nil, corps)
			},
		},
		{
			Nom: "supprimer_relation", Titre: "Supprimer une relation", Destructif: true,
			Description: "Supprime une relation. Pour « ne sait plus un secret », supprimer la relation « sait ». Les subordonnés d'un membre retiré passent sous son propre supérieur.",
			Proprietes:  map[string]any{"id": entier("Identifiant de la relation")},
			Requis:      []string{"id"},
			Faire: func(c *Client, a arguments) (any, error) {
				id, err := a.id("id")
				if err != nil {
					return nil, err
				}
				return c.appel("DELETE", chemin("/api/relations/%d", id), nil, nil)
			},
		},
		{
			Nom: "reveler_secret", Fonction: "secrets", Titre: "Révéler un secret",
			Description: "Ces fiches (PJ, PNJ, factions) apprennent le secret. Le statut du secret passe à « révélé » quand tous les PJ de la campagne le savent, « en partie révélé » sinon.",
			Proprietes: map[string]any{
				"id":     entier("Identifiant du secret"),
				"qui":    entiers("Fiches qui l'apprennent"),
				"seance": entier("Séance de la révélation"),
				"note":   texte("Comment ils l'ont appris"),
			},
			Requis: []string{"id", "qui"},
			Faire: func(c *Client, a arguments) (any, error) {
				id, err := a.id("id")
				if err != nil {
					return nil, err
				}
				return c.appel("POST", chemin("/api/secrets/%d/reveler", id), nil, a.copier("qui", "seance", "note"))
			},
		},
		{
			Nom: "aides_de_jeu", Fonction: "aides", Titre: "Aides de jeu", Lecture: true,
			Description: "Les aides de jeu (lettres, images, indices à remettre aux joueurs), avec le secret dont chacune est l'indice, la séance pour laquelle elle est prévue et les PJ qui l'ont déjà reçue. Le texte se lit avec lire_fiche.",
			Proprietes:  map[string]any{"campagne": entier("Identifiant d'une campagne (ses aides et celles sans campagne)")},
			Faire:       lire("/api/aides", "campagne"),
		},
		{
			Nom: "envoyer_aide", Fonction: "aides", Titre: "Envoyer une aide de jeu",
			Description: "Envoie une aide de jeu à des PJ (ou à tous ceux de sa campagne) : elle arrive aussitôt sur leur page des joueurs, onglet Documents. Un PJ qui l'a déjà reçue est passé. Si l'aide est l'indice d'un secret « caché », il passe à « soupçonné ». À ne faire que si le MJ le demande.",
			Proprietes: map[string]any{
				"id":     entier("Identifiant de l'aide de jeu"),
				"qui":    entiers("PJ qui la reçoivent"),
				"tous":   booleen("Tous les PJ de la campagne de l'aide (au lieu de qui)"),
				"seance": entier("Séance de l'envoi"),
			},
			Requis: []string{"id"},
			Faire: func(c *Client, a arguments) (any, error) {
				id, err := a.id("id")
				if err != nil {
					return nil, err
				}
				return c.appel("POST", chemin("/api/aides/%d/envoyer", id), nil, a.copier("qui", "tous", "seance"))
			},
		},
		{
			Nom: "pot_commun", Fonction: "butin", Titre: "Pot commun d'une campagne", Lecture: true,
			Description: "Le pot commun d'une campagne : ce que le groupe a gagné et pas encore partagé (pièces, objets avec leur numéro de ligne), les propositions de partage en attente du MJ et l'historique (versements, ajouts, retraits, partages). « noms » donne le nom des PJ, rencontres et objets désignés.",
			Proprietes:  map[string]any{"campagne": entier("Identifiant de la campagne")},
			Requis:      []string{"campagne"},
			Faire: func(c *Client, a arguments) (any, error) {
				id, err := a.id("campagne")
				if err != nil {
					return nil, err
				}
				return c.appel("GET", chemin("/api/campagnes/%d/pot", id), nil, nil)
			},
		},
		{
			Nom: "verser_butin", Fonction: "butin", Titre: "Verser le butin d'une rencontre",
			Description: "Verse au pot commun de sa campagne le butin chiffré d'une rencontre (champ butin_chiffre) : la rencontre passe à « jouée », son butin est marqué versé (il ne se verse pas deux fois) et la séance l'ajoute à « Butin & récompenses ». À ne faire que si le MJ le demande.",
			Proprietes: map[string]any{
				"id":     entier("Identifiant de la rencontre"),
				"seance": entier("Séance du combat (par défaut : celle de la rencontre)"),
			},
			Requis: []string{"id"},
			Faire: func(c *Client, a arguments) (any, error) {
				id, err := a.id("id")
				if err != nil {
					return nil, err
				}
				return c.appel("POST", chemin("/api/entites/%d/verser-butin", id), nil, a.copier("seance"))
			},
		},
		{
			Nom: "ajouter_au_pot", Fonction: "butin", Titre: "Ajouter au pot commun",
			Description: "Ajoute au pot commun d'une campagne des pièces et des objets (récompense de quête, trésor trouvé hors combat). Un objet du monde se désigne par sa fiche, un objet courant par son nom et sa quantité.",
			Proprietes: map[string]any{
				"campagne": entier("Identifiant de la campagne"),
				"pieces":   objet("{clé de monnaie: nombre} ; les clés sont celles de « monnaies » (pot_commun, lire_feuille)"),
				"objets":   map[string]any{"type": "array", "description": "[{\"fiche\": id d'un objet du monde} ou {\"nom\", \"quantite\"}]", "items": map[string]any{"type": "object"}},
				"libelle":  texte("D'où cela vient"),
			},
			Requis: []string{"campagne"},
			Faire:  potAction("ajouter", "pieces", "objets", "libelle"),
		},
		{
			Nom: "retirer_du_pot", Fonction: "butin", Titre: "Retirer du pot commun", Destructif: true,
			Description: "Ôte du pot commun des pièces et des objets sans les donner à un PJ (vendus, perdus, dépensés pour le groupe). Les objets se désignent par leur numéro de ligne (pot_commun).",
			Proprietes: map[string]any{
				"campagne": entier("Identifiant de la campagne"),
				"pieces":   objet("{clé de monnaie: nombre} ; les clés sont celles de « monnaies » (pot_commun, lire_feuille)"),
				"objets":   map[string]any{"type": "array", "description": "[{\"ligne\", \"quantite\"}]", "items": map[string]any{"type": "object"}},
				"libelle":  texte("Pourquoi"),
			},
			Requis: []string{"campagne"},
			Faire:  potAction("retirer", "pieces", "objets", "libelle"),
		},
		{
			Nom: "partager_pot", Fonction: "butin", Titre: "Partager le pot commun",
			Description: "Donne à un PJ une part du pot commun : les pièces vont dans sa bourse, les objets dans son inventaire (feuilles de personnage nécessaires). Les objets se désignent par leur numéro de ligne (pot_commun). À ne faire que si le MJ le demande.",
			Proprietes: map[string]any{
				"campagne": entier("Identifiant de la campagne"),
				"pj":       entier("PJ qui reçoit"),
				"pieces":   objet("{clé de monnaie: nombre} ; les clés sont celles de « monnaies » (pot_commun, lire_feuille)"),
				"objets":   map[string]any{"type": "array", "description": "[{\"ligne\", \"quantite\"}]", "items": map[string]any{"type": "object"}},
				"note":     texte("Note du partage"),
			},
			Requis: []string{"campagne", "pj"},
			Faire:  potAction("partager", "pj", "pieces", "objets", "note"),
		},
		{
			Nom: "traiter_partage", Fonction: "butin", Titre: "Valider ou refuser un partage proposé",
			Description: "Valide (le PJ reçoit sa part) ou refuse une proposition de partage du pot commun (numéro dans pot_commun, « propositions »). À ne faire que si le MJ le demande.",
			Proprietes: map[string]any{
				"campagne":    entier("Identifiant de la campagne"),
				"proposition": entier("Numéro de la proposition"),
				"decision":    choix("Ce que décide le MJ", "valider", "refuser"),
			},
			Requis: []string{"campagne", "proposition", "decision"},
			Faire: func(c *Client, a arguments) (any, error) {
				id, err := a.id("campagne")
				if err != nil {
					return nil, err
				}
				n, err := a.id("proposition")
				if err != nil {
					return nil, err
				}
				d := a.texte("decision")
				if d != "valider" && d != "refuser" {
					return nil, fmt.Errorf("decision : valider ou refuser")
				}
				return c.appel("POST", chemin("/api/campagnes/%d/pot/propositions/%d/", id, n)+d, nil, map[string]any{})
			},
		},
		{
			Nom: "annuler_partage", Fonction: "butin", Titre: "Annuler un partage du pot", Destructif: true,
			Description: "Annule un partage validé (numéro dans l'historique de pot_commun) : pièces et objets quittent la feuille du PJ et reviennent au pot, seulement s'il les a encore. À ne faire que si le MJ le demande.",
			Proprietes: map[string]any{
				"campagne": entier("Identifiant de la campagne"),
				"partage":  entier("Numéro du partage"),
			},
			Requis: []string{"campagne", "partage"},
			Faire: func(c *Client, a arguments) (any, error) {
				id, err := a.id("campagne")
				if err != nil {
					return nil, err
				}
				n, err := a.id("partage")
				if err != nil {
					return nil, err
				}
				return c.appel("POST", chemin("/api/campagnes/%d/pot/partages/%d/annuler", id, n), nil, map[string]any{})
			},
		},
		{
			Nom: "lancer_des", Fonction: "des", Titre: "Lancer des dés",
			Description: "Lance des dés pour le MJ : formule comme 1d20+3, 2d6-1, 2d20kh1 (garder le meilleur de deux), 2d20kl1 (le pire). Le jet s'affiche sur la page des joueurs, sauf s'il est caché.",
			Proprietes: map[string]any{
				"formule": texte("Formule de dés"),
				"libelle": texte("Pour quoi (facultatif)"),
				"cache":   booleen("Jet caché : vu du MJ seulement (true par défaut)"),
			},
			Requis: []string{"formule"},
			Faire: func(c *Client, a arguments) (any, error) {
				cache, ok := a.booleen("cache")
				if !ok {
					cache = true // un assistant lance pour le MJ : rien ne s'affiche à la table sans le demander
				}
				return c.appel("POST", "/api/des", nil, map[string]any{"formule": a.texte("formule"), "libelle": a.texte("libelle"), "cache": cache})
			},
		},
		{
			Nom: "clore_seance", Fonction: "seances", Titre: "Clore une séance",
			Description: "Reporte en une fois ce qui s'est passé pendant une séance : la séance passe « jouée », avec son résumé, ses PJ présents et sa date en jeu (qui devient aussi celle de la campagne) ; le lieu du groupe ; les étapes faites (une valeur par étape, dans l'ordre de la fiche) et le statut des quêtes ; les secrets appris (qui) ; les PNJ morts ; les rencontres jouées ou évitées ; et, si demandé, la séance suivante est créée (prévue). Tout est contrôlé avant d'écrire : une valeur refusée n'en laisse passer aucune.",
			Proprietes: map[string]any{
				"id":          entier("Identifiant de la séance"),
				"resume":      texte("Résumé de la séance"),
				"presents":    entiers("PJ présents"),
				"date_jeu":    objet("Date en jeu à la fin : {\"an\", \"mois\", \"jour\"}"),
				"lieu_groupe": entier("Lieu où se trouve le groupe"),
				"quetes":      map[string]any{"type": "array", "description": "[{\"id\", \"etapes\": [true, false…], \"statut\"}]", "items": map[string]any{"type": "object"}},
				"secrets":     map[string]any{"type": "array", "description": "[{\"id\", \"qui\": [ids], \"note\"}]", "items": map[string]any{"type": "object"}},
				"morts":       entiers("PNJ morts"),
				"rencontres":  map[string]any{"type": "array", "description": "[{\"id\", \"statut\": \"jouée\" ou \"évitée\"}]", "items": map[string]any{"type": "object"}},
				"suivante":    booleen("Créer la séance suivante"),
			},
			Requis: []string{"id"},
			Faire: func(c *Client, a arguments) (any, error) {
				id, err := a.id("id")
				if err != nil {
					return nil, err
				}
				return c.appel("POST", chemin("/api/entites/%d/apres-seance", id), nil,
					a.copier("resume", "presents", "date_jeu", "lieu_groupe", "quetes", "secrets", "morts", "rencontres", "suivante"))
			},
		},
		{
			Nom: "nouveau_jour", Fonction: "feuilles", Titre: "Nouveau jour",
			Description: "Un nouveau jour commence : les capacités « par jour » des PJ redeviennent utilisables (leurs compteurs sur la feuille sont remis à zéro), leurs effets actifs « jusqu'au Nouveau jour » prennent fin et les charges de leurs objets qui se rechargent au jour reviennent. Sans « pj », tous les PJ en jeu ; un PJ mort, parti ou archivé n'est jamais touché.",
			Proprietes:  map[string]any{"pj": entiers("Identifiants des PJ (absent : tous)")},
			Faire: func(c *Client, a arguments) (any, error) {
				return c.appel("POST", "/api/feuilles/nouveau-jour", nil, a.copier("pj"))
			},
		},
		{
			Nom: "effets_actifs", Fonction: "feuilles", Titre: "Effets actifs d'un PJ", Lecture: true,
			Description: "Ce qui agit sur un PJ et ce qu'il peut utiliser : ses effets actifs (origine, bonus figés, arme visée, effet récurrent, durée, rounds restants), " +
				"ses utilisables (objets de l'inventaire et capacités de ses voies qui ont un effet : ce qu'ils font, ce qui reste), ses dernières utilisations, et les propositions de son joueur encore en attente du MJ (celles déjà validées ou refusées n'y sont pas).",
			Proprietes: proprieteFiche,
			Faire: func(c *Client, a arguments) (any, error) {
				id, err := idFiche(c, a)
				if err != nil {
					return nil, err
				}
				b, err := c.appel("GET", chemin("/api/entites/%d/feuille", id), nil, nil)
				if err != nil {
					return nil, err
				}
				var f map[string]any
				if err := json.Unmarshal(b, &f); err != nil {
					return nil, err
				}
				out := map[string]any{"pj": id}
				for _, k := range []string{"effets_actifs", "utilisables", "usages"} {
					if v, ok := f[k]; ok && v != nil {
						out[k] = v
					}
				}
				// seulement celles qui attendent le MJ (une proposition tranchée a un statut)
				l, _ := f["propositions"].([]any)
				var attente []any
				for _, x := range l {
					if p, ok := x.(map[string]any); ok && (p["statut"] == nil || p["statut"] == "") {
						attente = append(attente, p)
					}
				}
				if attente != nil {
					out["propositions_en_attente"] = attente
				}
				return out, nil
			},
		},
		{
			Nom: "propositions_en_attente", Fonction: "feuilles", Titre: "Propositions des joueurs en attente", Lecture: true,
			Description: "Les objets et capacités que les joueurs proposent d'utiliser, en attente du MJ (PJ, ce qui va se passer, jet du joueur). Seul le MJ les valide ou les refuse, dans l'application : aucun outil ne le fait à sa place.",
			Faire:       lire("/api/feuilles/propositions"),
		},
		{
			Nom: "poser_effet", Fonction: "feuilles", Titre: "Poser un effet sur un PJ",
			Description: "Pose à la main un effet temporaire sur la feuille d'un PJ (un sort d'un PNJ, une potion déjà bue…), noté au journal ; en combat, le combat le reçoit aussitôt. " +
				"origine : ce qui le donne ; " + formeEffet + ", sans « immediat » (ignoré : un soin se fait sur les ressources de la feuille) ; au moins un bonus ou un effet récurrent. " +
				"arme : {objet, nom}, une attaque de la feuille, exigée pour arme.attaque et arme.degats ; rang : le rang pour par_rang. Les valeurs sont figées à la pose. Le même effet (même origine, même arme) renouvelle sa durée.",
			Proprietes: map[string]any{
				"id":      entier("Identifiant du PJ"),
				"origine": texte("Ce qui donne l'effet (120 caractères au plus)"),
				"effet":   objet("L'effet : bonus, recurrent, duree"),
				"arme":    objet("L'attaque visée : {objet : l'id de la ligne d'inventaire de l'arme (absent pour une attaque sans objet), nom : le nom de l'attaque}"),
				"rang":    entier("Rang, pour un bonus par_rang (0 à 20)"),
				"cache":   booleen("Effet caché : le joueur et la table n'en voient que « effet » et sa durée"),
			},
			Requis: []string{"id", "origine", "effet"},
			Faire: func(c *Client, a arguments) (any, error) {
				id, err := a.id("id")
				if err != nil {
					return nil, err
				}
				return c.appel("POST", chemin("/api/feuilles/%d/effets", id), nil, a.copier("origine", "effet", "arme", "rang", "cache"))
			},
		},
		{
			Nom: "arreter_effet", Fonction: "feuilles", Titre: "Arrêter un effet actif", Destructif: true,
			Description: "Arrête avant son terme l'effet actif « effet » (son id, voir « effets_actifs ») d'un PJ, noté au journal ; ses bonus cessent (PV et PM plafonnés au nouveau maximum, jamais remontés).",
			Proprietes: map[string]any{
				"id":    entier("Identifiant du PJ"),
				"effet": entier("Identifiant de l'effet actif"),
			},
			Requis: []string{"id", "effet"},
			Faire: func(c *Client, a arguments) (any, error) {
				id, err := a.id("id")
				if err != nil {
					return nil, err
				}
				n, err := a.id("effet")
				if err != nil {
					return nil, err
				}
				return c.appel("POST", chemin("/api/feuilles/%d/effets/%d/arreter", id, n), nil, map[string]any{})
			},
		},
		{
			Nom: "modifier_feuille", Fonction: "feuilles", Titre: "Modifier une feuille de personnage",
			Description: "Modifie la feuille de personnage d'un PJ : seuls les champs donnés changent (ressources, carac, champs, inventaire, bourse, attaques, voies…). Dans carac, ressources, champs, competences, divers et bourse, seules les clés données changent, ex. {\"ressources\": {\"pv\": {\"actuel\": 5}}} ; une liste (attaques, voies, inventaire) se donne en entier. Inventaire : [{id, fiche, nom, quantite, porte, emplacement, bonus: [{cible, valeur}], arme: {type, dm, mod, bonus_dm, portee, type_degats, parts}, notes}] ; garder l'id d'un objet existant ; « fiche » : une fiche Objet du monde, dont la ligne prend le nom et les chiffres (champ « equipement » de la fiche) et dont le PJ devient le détenteur (changer le détenteur de la fiche Objet la met dans l'inventaire de ce PJ, ou l'en retire) ; un objet porté a un emplacement (« emplacements » de la feuille), un seul par emplacement ; une ligne sans fiche peut porter son " + formeUtilisation + " (une ligne liée à une fiche Objet prend l'utilisation de la fiche) ; ses bonus (cibles : " + ciblesPack + ") et son arme (ligne d'attaque) ne comptent que porté. Le niveau se change sur la fiche du PJ, pas ici. Bourse : {clé de monnaie: nombre}, les clés de « monnaies » (lire_feuille). Attaque ou arme : type, la clé d'un type d'attaque (regles.attaques) ; dm, les dés seuls (1d8) ; mod, le bonus d'attaque ; bonus_dm, le bonus de DM ; type_degats, le type des DM (clé de combat.types_degats ; vide : celui du type d'attaque ; aucun : sans type) ; parts, les DM en plus [{dm, type_degats}] ; valeurs_arme, {clé de valeurs_arme du pack: nombre, 1 ou 0 pour une coche} ; « resistances » de la feuille : [{type, mode, valeur}], la liste se donne en entier ; la caractéristique que le pack ajoute aux DM s'ajoute d'elle-même (dm_total, dm_detail). Les valeurs dérivées sont recalculées ; « inconnues » dit ce que la feuille porte et que le pack n'a pas. Pour un repos : « reposer ».",
			Proprietes: map[string]any{
				"id":     entier("Identifiant du PJ"),
				"champs": objet("Champs de la feuille à changer"),
			},
			Requis: []string{"id", "champs"},
			Faire:  modifierFeuille,
		},
		{
			Nom: "reposer", Fonction: "feuilles", Titre: "Faire reposer un PJ",
			Description: "Le PJ prend un repos du pack système (« regles.repos » de sa feuille : clé, coût, ce qu'il rend) : ressources, capacités de nouveau utilisables, effets qui prennent fin, objets rechargés, le tout noté au journal. « de » : le résultat du dé lancé en vrai ; absent, l'application le lance. Refusé si une ressource manque pour le coût.",
			Proprietes: map[string]any{
				"id":  entier("Identifiant du PJ"),
				"cle": texte("Clé du repos"),
				"de":  entier("Résultat du dé lancé en vrai (facultatif)"),
			},
			Requis: []string{"id", "cle"},
			Faire: func(c *Client, a arguments) (any, error) {
				id, err := a.id("id")
				if err != nil {
					return nil, err
				}
				return c.appel("POST", chemin("/api/feuilles/%d/repos", id), nil, a.copier("cle", "de"))
			},
		},
		{
			Nom: "monter_niveau", Fonction: "feuilles", Titre: "Faire monter un PJ de niveau",
			Description: "Le PJ passe au niveau suivant (un seul à la fois) : le niveau de sa fiche augmente ; ses ressources gagnent ce que donnent les formules du pack, avec les « des » (résultats des dés lancés en vrai, dans l'ordre de montee_prevue.gains qui en demandent) ; sans formule pour la ressource de vie, les points de « vie » donnés ; « rangs » : les rangs pris dans les voies déjà sur sa feuille ({\"voie\": indice de la voie dans la feuille, \"rang\": rang atteint}), au prix en points de capacité que fixent les règles ; « etapes » : ce qui est noté aux étapes en plus que les règles prévoient à ce niveau ({\"<clé>\": \"texte\"}). La montée est notée dans l'historique des niveaux de la feuille.",
			Proprietes: map[string]any{
				"id":  entier("Identifiant du PJ"),
				"des": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "Résultats des dés de vie lancés en vrai"},
				"rangs": map[string]any{"type": "array", "description": "Rangs pris : indice de la voie sur la feuille (à partir de 0) et rang atteint",
					"items": map[string]any{"type": "object", "properties": map[string]any{"voie": entier("Indice de la voie"), "rang": entier("Rang atteint")}, "required": []string{"voie", "rang"}}},
				"vie":    entier("Points de vie gagnés, seulement si le pack n'en donne pas la formule"),
				"etapes": objet("Ce qui est noté aux étapes en plus, par clé d'étape"),
			},
			Requis: []string{"id"},
			Faire: func(c *Client, a arguments) (any, error) {
				id, err := a.id("id")
				if err != nil {
					return nil, err
				}
				return c.appel("POST", chemin("/api/feuilles/%d/niveau", id), nil, a.copier("des", "rangs", "vie", "etapes"))
			},
		},
		{
			Nom: "accorder_niveau", Fonction: "feuilles", Titre: "Accorder un niveau à un PJ",
			Description: "Accorde au PJ le niveau suivant : son joueur fera lui-même ses choix (dés de vie, rangs de voie) depuis sa page de joueur. « accorde » false retire l'accord. Pour faire la montée soi-même, utiliser monter_niveau.",
			Proprietes:  map[string]any{"id": entier("Identifiant du PJ"), "accorde": booleen("true : accorder (défaut) ; false : retirer l'accord")},
			Requis:      []string{"id"},
			Faire: func(c *Client, a arguments) (any, error) {
				id, err := a.id("id")
				if err != nil {
					return nil, err
				}
				oui, donne := a.booleen("accorde")
				return c.appel("POST", chemin("/api/feuilles/%d/niveau/accorder", id), nil, map[string]any{"accorde": oui || !donne})
			},
		},
		{
			Nom: "annuler_montee", Fonction: "feuilles", Titre: "Annuler la dernière montée de niveau", Destructif: true,
			Description: "Défait la dernière montée de niveau d'un PJ : niveau, PV max et rangs reviennent à ce qu'ils étaient, la ligne quitte l'historique. Refusé si la fiche ou les voies ont changé depuis.",
			Proprietes:  map[string]any{"id": entier("Identifiant du PJ")},
			Requis:      []string{"id"},
			Faire: func(c *Client, a arguments) (any, error) {
				id, err := a.id("id")
				if err != nil {
					return nil, err
				}
				return c.appel("POST", chemin("/api/feuilles/%d/niveau/annuler", id), nil, map[string]any{})
			},
		},
	}
}

// potAction : une écriture du pot commun de la campagne (argument « campagne »), avec ces arguments.
func potAction(action string, cles ...string) func(c *Client, a arguments) (any, error) {
	return func(c *Client, a arguments) (any, error) {
		id, err := a.id("campagne")
		if err != nil {
			return nil, err
		}
		return c.appel("POST", chemin("/api/campagnes/%d/pot/", id)+action, nil, a.copier(cles...))
	}
}

// elementsParcours : les éléments de parcours en résumé, filtrés ici.
func elementsParcours(c *Client, a arguments) (any, error) {
	b, err := c.appel("GET", "/api/pack/parcours", nil, nil)
	if err != nil {
		return nil, err
	}
	var x struct {
		Types    []map[string]any
		Elements []map[string]any
	}
	if err := json.Unmarshal(b, &x); err != nil {
		return nil, errors.New("éléments de parcours illisibles")
	}
	q, etiquette, typ := sansAccents(a.texte("q")), a.texte("etiquette"), a.texte("type")
	liste := []map[string]any{}
	for _, el := range x.Elements {
		nom, _ := el["nom"].(string)
		cherche := nom
		noms := []string{}
		rangs, _ := el["rangs"].([]any)
		for _, r := range rangs {
			rang, _ := r.(map[string]any)
			n, _ := rang["nom"].(string)
			noms = append(noms, n)
			cherche += " " + n
		}
		if (typ != "" && el["type"] != typ) || (q != "" && !strings.Contains(sansAccents(cherche), q)) || (etiquette != "" && el["etiquette"] != etiquette) {
			continue
		}
		r := map[string]any{"id": el["id"], "type": el["type"], "nom": nom, "etiquette": el["etiquette"]}
		if len(noms) > 0 {
			r["capacites"] = noms
		}
		for _, k := range []string{"liens", "modificateurs"} {
			if el[k] != nil {
				r[k] = el[k]
			}
		}
		liste = append(liste, r)
	}
	return map[string]any{"types": x.Types, "elements": liste}, nil
}

// ecrireElementParcours : création (sans id) ou remplacement d'un élément.
func ecrireElementParcours(c *Client, a arguments) (any, error) {
	el, ok := a["element"].(map[string]any)
	if !ok {
		return nil, errors.New("« element » : un objet attendu")
	}
	if !a.a("id") {
		return c.appel("POST", "/api/pack/parcours", nil, el)
	}
	id, err := a.id("id")
	if err != nil {
		return nil, err
	}
	return c.appel("PUT", chemin("/api/pack/parcours/%d", id), nil, el)
}

// bestiaire : les monstres en résumé, filtrés ici (l'API les rend tous, en entier).
func bestiaire(c *Client, a arguments) (any, error) {
	b, err := c.appel("GET", "/api/bestiaire", nil, nil)
	if err != nil {
		return nil, err
	}
	var monstres []map[string]any
	if err := json.Unmarshal(b, &monstres); err != nil {
		return nil, errors.New("bestiaire illisible")
	}
	q := sansAccents(a.texte("q"))
	ncMin, avecMin, err := a.entier("nc_min")
	if err != nil {
		return nil, err
	}
	ncMax, avecMax, err := a.entier("nc_max")
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, m := range monstres {
		nc, _ := m["nc"].(float64)
		if (avecMin && nc < float64(ncMin)) || (avecMax && nc > float64(ncMax)) {
			continue
		}
		if q != "" {
			tags, _ := json.Marshal(m["tags"])
			foin := sansAccents(fmt.Sprint(m["nom"], " ", m["categorie"], " ", string(tags)))
			if !strings.Contains(foin, q) {
				continue
			}
		}
		r := map[string]any{}
		for _, k := range []string{"id", "nom", "nc", "categorie", "taille", "valeurs", "pv", "source"} {
			if v, ok := m[k]; ok {
				r[k] = v
			}
		}
		out = append(out, r)
	}
	return out, nil
}

var accents = strings.NewReplacer("à", "a", "â", "a", "ä", "a", "é", "e", "è", "e", "ê", "e", "ë", "e",
	"î", "i", "ï", "i", "ô", "o", "ö", "o", "ù", "u", "û", "u", "ü", "u", "ç", "c", "œ", "oe", "æ", "ae")

func sansAccents(s string) string { return accents.Replace(strings.ToLower(strings.TrimSpace(s))) }

// modifierFeuille lit la feuille, y reporte les champs donnés et l'enregistre, en refusant si elle
// a changé entre la lecture et l'écriture (combat en cours, joueur qui tient sa feuille).
func modifierFeuille(c *Client, a arguments) (any, error) {
	id, err := a.id("id")
	if err != nil {
		return nil, err
	}
	champs, ok := a["champs"].(map[string]any)
	if !ok || len(champs) == 0 {
		return nil, errors.New("champs : les champs de la feuille à changer")
	}
	b, err := c.appel("GET", chemin("/api/entites/%d/feuille", id), nil, nil)
	if err != nil {
		return nil, err
	}
	var f map[string]any
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, errors.New("feuille illisible")
	}
	for _, k := range []string{"entite", "niveau", "existe", "regles"} {
		delete(f, k)
	}
	for k, v := range champs {
		switch k {
		case "entite", "niveau", "existe", "regles", "modifie":
			return nil, fmt.Errorf("%s : ne se change pas par la feuille", k)
		}
		// une table (caractéristiques, ressources…) garde les clés que l'appel ne donne pas
		if t, ok := v.(map[string]any); ok && slices.Contains(tablesFeuille, k) {
			v = fusionner(f[k], t)
		}
		f[k] = v
	}
	return c.appel("PUT", chemin("/api/entites/%d/feuille", id), nil, f)
}

var tablesFeuille = []string{"carac", "ressources", "champs", "competences", "divers", "bourse"}

// fusionner : la table avant, où plus change ses clés (et celles de ses tables).
func fusionner(avant any, plus map[string]any) map[string]any {
	out := map[string]any{}
	if t, ok := avant.(map[string]any); ok {
		maps.Copy(out, t)
	}
	for k, v := range plus {
		if t, ok := v.(map[string]any); ok {
			v = fusionner(out[k], t)
		}
		out[k] = v
	}
	return out
}
