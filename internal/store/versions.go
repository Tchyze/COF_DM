package store

import "strconv"

// Versions de l'échange et du modèle, distinctes de la version de l'application : deux versions de
// COF DM qui ont les mêmes numéros se synchronisent sans rien perdre, quelles que soient leurs
// versions.
//
// VersionProtocole change quand la forme de l'échange change (routes /api/sync, Reponse, Conflit).
//
// VersionModele change à chaque ajout ou changement de ce qu'un univers contient et que la
// synchronisation transporte : type de fiche, champ, options d'un choix, relation, fonctionnalité,
// réglage synchronisé, collection de documents, forme d'une feuille, et toute hausse de
// versionDonnees. Le test TestVersionModele garde une empreinte du modèle : il échoue tant qu'elle
// change sans que VersionModele augmente.
//
// Modèle 1 : celui de la version 1.2.2 (aides de jeu, fonctionnalités optionnelles). Un serveur ou
// un bureau qui ne publie pas ses numéros est plus ancien que cette règle : 1 depuis la 1.2.2, 0
// avant (internal/synchro).
//
// Modèle 2 : les profils, peuples et voies sont rangés un par un (collections « profils »,
// « peuples », « voies ») et non plus dans le réglage « reference » ; ils portent une étiquette
// (officielle ou maison), et les capacités leurs bonus, leur action en combat et leurs utilisations.
//
// Modèle 3 : la feuille compte les utilisations des capacités (« utilisations ») ; un repos des
// règles peut valoir un nouveau jour (« nouveau_jour »).
//
// Modèle 4 : l'édition par les joueurs (réglage « edition_joueurs ») se synchronise, pour que le MJ
// la règle depuis un bureau relié au serveur.
//
// Modèle 5 : la feuille garde l'historique des montées de niveau (« niveaux ») et les points de
// capacité en réserve (« points_capacite ») ; le fichier de règles décrit la montée de niveau
// (« personnage.montee »).
//
// Modèle 6 : la feuille range son équipement dans un inventaire (« inventaire » : objets, quantités,
// portés, bonus, armes ; versionDonnees 5) au lieu des champs « equipement », « armure » et
// « bouclier » ; le fichier de règles décrit les emplacements (« personnage.emplacements »). Une
// ligne de l'inventaire peut désigner une fiche « Objet » (« fiche »), qui porte ses chiffres (champ
// « equipement », genre du même nom).
//
// Modèle 7 : le PNJ a une attitude envers les PJ ; lieux, factions, objets et lore ont leurs
// campagnes ; un lieu peut être dirigé par un PJ ou une faction, une faction par un PJ ; la tactique
// d'une rencontre est réservée au MJ, à côté de nouvelles notes du MJ ; le lore perd « Connu du MJ
// seulement » (versionDonnees 6). Des champs s'ajoutent pour le jeu sur presque tous les types (motivation,
// métier et voix du PNJ, état d'un lieu, branches d'une faction, sous-quêtes, échéances, dates de fin,
// quêtes, lieux et PNJ d'une séance…) ; la récompense d'une quête devient un texte long ; le
// monstre a son comportement, son habitat, son butin et ses langues.
//
// Modèle 8 : le butin chiffré d'une rencontre (« butin_chiffre », genre « butin » ; « butin_verse »),
// le pot commun de chaque campagne (collection « pots ») et la fonctionnalité « butin ».
//
// Modèle 9 : l'afficheur de table. Un monstre du bestiaire peut être « sbire » (il disparaît en
// tombant) ; un combattant a un nom d'affichage (« alias »), peut être caché aux joueurs (« cache »)
// et être « sbire ». Un serveur plus ancien les perdrait, et montrerait aux joueurs un combattant caché.
//
// Modèle 10 : l'agenda des séances. Une séance a sa nature, le statut « annulée », son heure de
// début (genre « heure »), sa durée, son lieu réel, son lien de visio, ce qui est dit aux joueurs et
// les PJ prévus ; l'univers a son fuseau horaire (réglage « fuseau ») et la fonctionnalité « agenda ».
//
// Modèle 11 : les réponses des joueurs à une séance (« reponses », genre du même nom : présent,
// peut-être, absent).
//
// Modèle 12 : les sondages de dates (collection « sondages ») : un serveur plus ancien les refuserait.
//
// Modèle 13 : la fin d'un PJ (« fin_date », « fin_seance », « fin_circonstance ») et la condition
// d'affichage d'un champ (« si »).
//
// Modèle 14 : objets et capacités utilisables (1.7.0). Les chiffres d'un objet ont leur utilisation
// (effet, consommation, charges structurées, qui remplacent le texte « charges » : versionDonnees 7),
// une ligne d'inventaire aussi, une capacité de la bibliothèque son effet ; la feuille range ses
// effets actifs (« effets_actifs », qu'un « cache » réduit à « effet » pour les joueurs), ses dernières
// utilisations, pour les annuler (« usages »), et les utilisations proposées par le joueur
// (« propositions »).
//
// Modèle 15 : le déroulé d'une séance (« deroule », réservé au MJ), lu comme un livre depuis sa fiche.
//
// Modèle 16 : le pack système (réglage « pack », collection « parcours ») remplace le fichier de
// règles (réglage « regles ») et les profils, peuples et voies (collections « profils »,
// « peuples », « voies ») ; versionDonnees 8, et rien d'antérieur ne s'ouvre plus.
//
// Modèle 17 : la feuille range ses valeurs par clés du pack (« carac », « ressources », « champs »,
// « competences », « divers »), chacune voyageant seule ; les bonus, les effets, les armes et les
// monstres désignent les valeurs par ces clés ; le pack a des groupes de cibles et des bornes de
// champ. versionDonnees 9, et rien d'antérieur ne s'ouvre plus.
//
// Modèle 18 : le combat vient du pack. Un monstre range ses chiffres dans « valeurs », sous leur nom
// dans une formule (« v.x », « champ.x », « mod.x »), et ses attaques portent la clé de leur type ; un
// combattant aussi, avec ses « ressources » ; le pack dit ce que vise une attaque (« contre »), le jet
// d'un test, les ressources du combat et celles de l'afficheur. versionDonnees 10, et rien d'antérieur
// ne s'ouvre plus.
//
// Modèle 19 : la mise en page de la feuille (« feuille.pages ») connaît d'autres blocs et des
// « masques ». Rien de rangé ne change de forme : un univers au modèle 18 s'ouvre tel quel.
//
// Modèle 20 : le « critique sur » d'une feuille vaut 0 pour le maximum du dé (versionDonnees 11) et la
// cible de bonus « crit » s'y ajoute ; un monstre porte « pertes » ; le pack connaît l'opposition, les
// défenses, les dégâts selon le jet, la localisation, les sauvegardes, les pertes et « annule ».
//
// Modèle 21 : types de dégâts et résistances. Le pack connaît « types_degats », « modes_degats », le
// « type_degats » d'un type d'attaque et d'une action, et les « parts » ; les attaques (feuille,
// monstre, arme) portent « type_degats » et « parts » ; feuilles et monstres, « resistances » ; les
// bonus, la cible « resiste.<type>.<mode> ».
//
// Modèle 22 : effets de zone. L'action d'une capacité et l'attaque d'un monstre portent « zone ».
//
// Modèle 23 : monnaies du pack. Bourse, pot commun, butin et propositions de partage sont des tables
// clé de monnaie → nombre ; le pack porte « abrege ». Rien de rangé ne change de forme.
//
// Modèle 24 : dés et tests. Le pack a ses dés, ses symboles, des tests, des tables, des résultats de jet,
// des effets de verdict et des réserves communes (réglage « reserves » de l'univers) ; une arme (feuille,
// objet, monstre) porte « tables ». Rien de rangé ne change de forme.
//
// Modèle 25 : le combat. Une arme (feuille, objet, monstre) porte « valeurs_arme », une zone
// « si_palier », un combattant son initiative lancée ; le pack décrit la jauge visée, l'encaissement et les
// effets d'un coup, les dés qu'un palier relance, et des dés écrits (« 2d6 ») pour un repos ou un niveau ; un
// monstre porte « ressources » (ses jauges). Rien de rangé ne change de forme.
//
// Modèle 26 : les fichiers d'un jeu. Le pack a un bestiaire et des extras ; un élément de parcours porte
// « extra », un élément et un monstre « recu » (ce que le dernier fichier importé en disait). Rien de rangé ne
// change de forme.
const (
	VersionProtocole = 1
	VersionModele    = 26
)

// MetaModele : le modèle le plus récent qui a ouvert cet univers. Une application plus ancienne
// refuse de l'ouvrir : elle perdrait ce qu'elle ne connaît pas.
const MetaModele = "version_modele"

// MsgTropRecent : un univers ou un export venu d'une version plus récente de COF DM.
const MsgTropRecent = "Cet univers vient d'une version plus récente de COF DM : mettez l'application à jour pour l'ouvrir."

// verifierVersions refuse un univers plus récent que l'application (modèle ou forme des données ; les plus anciens le sont par refuserAncien),
// puis y note le modèle de l'application s'il est plus ancien.
func verifierVersions(q execer) error {
	if metaEntier(q, MetaModele) > VersionModele || metaEntier(q, "version_donnees") > donneesCourantes() {
		return ErrValidation{Msg: MsgTropRecent}
	}
	if metaEntier(q, MetaModele) == VersionModele {
		return nil
	}
	_, err := q.Exec(`INSERT OR REPLACE INTO meta (cle, valeur) VALUES (?, ?)`, MetaModele, strconv.Itoa(VersionModele))
	return err
}

func donneesCourantes() int64 {
	n, _ := strconv.ParseInt(versionDonnees, 10, 64)
	return n
}

// Modele : le modèle noté dans cet univers.
func (s *Store) Modele() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return metaEntier(s.db, MetaModele)
}

// verifierExport refuse un export plus récent que l'application.
func verifierExport(x Export) error {
	donnees, _ := strconv.ParseInt(x.Donnees, 10, 64)
	if donnees < donneesMin {
		return invalide("Cet export vient d'une version plus ancienne de COF DM, que celle-ci ne sait plus lire.")
	}
	if x.Modele > VersionModele || donnees > donneesCourantes() {
		return invalide("Cet export vient d'une version plus récente de COF DM : mettez l'application à jour avant de le restaurer.")
	}
	return nil
}
