// Les choix de la fin d'un PJ, sans page : quand proposer le partage de sa fiche, ce que fait chaque
// bouton, son exécution (les écritures lui sont passées) et le message qui le dit. Le dialogue de la
// fin (fin.js), le formulaire de la fiche et le bilan des combats passent tous par ici ; testé par
// internal/serveur/fin_choix_test.go (node).

/** Les statuts qui mettent fin au jeu d'un PJ (comme modele.FinsPJ). */
export const FINS = ["mort", "parti"];
const fini = s => FINS.includes(s);

/** Le statut passe réellement à mort ou parti (avant : le statut d'origine). */
export const passeAFin = (avant, statut) => fini(statut) && !fini(avant);

/**
 * Proposer (case cochée) de partager sa fiche : seulement quand le statut passe réellement à mort ou
 * parti, sur un serveur, pour un MJ qui écrit, si elle n'est pas partagée.
 */
export function proposerPartage({ avant, statut, partage, serveur, lectureSeule }) {
  return !!serveur && !lectureSeule && !partage && passeAFin(avant, statut);
}

/** Les boutons de mort du bilan des combats : pour un PJ encore en jeu seulement. */
export const boutonsMort = statut => !fini(statut);

/**
 * Ce que fait un bouton (null : rien du tout).
 * - « plus-tard » : rien, pas même la mort (un PJ à 0 PV n'est pas forcément mort) ;
 * - « enregistrer » : la fin (details), le statut s'il change, le partage si la case est cochée ;
 * - « sans-details » (bilan des combats) : le seul statut « mort », sans partage.
 */
export function actionFin({ bouton, avant, statut, details = {}, partager }) {
  if (bouton === "sans-details") return passeAFin(avant, "mort") ? { data: { statut: "mort" }, partager: false } : null;
  if (bouton !== "enregistrer") return null;
  return { data: { ...(statut !== avant ? { statut } : {}), ...details }, partager: !!partager };
}

/**
 * Le message de ce qui a été fait : la fin notée, la fiche partagée, ou les deux ; echec : le
 * partage tenté après la fin notée a échoué.
 */
export function messageFin({ statut, fin, partage, echec = "" }) {
  const f = fin ? (statut === "parti" ? "Départ noté" : "Mort notée") : "";
  if (f && echec) return `${f}, mais le partage a échoué : ${echec}`;
  if (echec) return `Le partage a échoué : ${echec}`;
  if (f && partage) return `${f}, fiche partagée avec les joueurs.`;
  if (partage) return "Fiche partagée avec les joueurs.";
  return f ? f + "." : "";
}

/**
 * Exécute une action de actionFin. ecrire(data) : la fiche ; partager() : son partage ; fermer() :
 * le dialogue ; dire(texte, erreur) : le message. Renvoie "rien", "fait" ou "echec" (rien d'écrit :
 * le dialogue reste ouvert).
 */
export async function executerFin(action, { statut, ecrire, partager, fermer = () => {}, dire }) {
  if (!action) { fermer(); return "rien"; }
  try { await ecrire(action.data); } catch (e) { dire(e.message, true); return "echec"; }
  let echec = "";
  if (action.partager) { try { await partager(); } catch (e) { echec = e.message || "erreur"; } }
  const fin = "statut" in action.data ? action.data.statut : statut;
  dire(messageFin({ statut: fin, fin: true, partage: action.partager && !echec, echec }), !!echec);
  fermer();
  return "fait";
}
