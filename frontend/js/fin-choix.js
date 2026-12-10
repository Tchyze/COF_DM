// Les choix de la fin d'un PJ, sans page : quand proposer le partage de sa fiche, ce qu'écrit chaque
// bouton, et le message qui le dit. Testé par internal/serveur/fin_choix_test.go (node).

/** Les statuts qui mettent fin au jeu d'un PJ (comme modele.FinsPJ). */
export const FINS = ["mort", "parti"];
const fini = s => FINS.includes(s);

/**
 * Proposer (case cochée) de partager sa fiche : seulement quand le statut passe réellement à mort ou
 * parti (avant : le statut d'origine), sur un serveur, pour un MJ qui écrit, si elle n'est pas
 * partagée.
 */
export function proposerPartage({ avant, statut, partage, serveur, lectureSeule }) {
  return !!serveur && !lectureSeule && !partage && fini(statut) && !fini(avant);
}

/**
 * Ce qu'écrit le dialogue. « Plus tard » : rien du tout (null). « Enregistrer » : la fin, le statut
 * s'il change, et le partage si la case est cochée.
 */
export function actionFin({ bouton, avant, statut, details, partager }) {
  if (bouton !== "enregistrer") return null;
  return { data: { ...(statut !== avant ? { statut } : {}), ...details }, partager: !!partager };
}

/** Le message de ce qui a été fait : la fin notée, la fiche partagée, ou les deux. */
export function messageFin({ statut, fin, partage }) {
  const f = fin ? (statut === "parti" ? "Départ noté" : "Mort notée") : "";
  if (f && partage) return `${f}, fiche partagée avec les joueurs.`;
  if (partage) return "Fiche partagée avec les joueurs.";
  return f ? f + "." : "";
}
