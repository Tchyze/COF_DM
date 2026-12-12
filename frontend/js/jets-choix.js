// Ce qui se décide sans page autour des jets saisis et des propositions des joueurs (1.7.0) : le
// libellé d'un champ de jet (on y saisit le total, pas la formule) et la fenêtre d'une proposition
// tranchée ailleurs. Utilisé par propositions.js, views/feuille.js (MJ et joueur) et
// views/combat.js (jets récurrents) ; testé par internal/serveur/jets_choix_test.go (node).

/** Une formule de dés lisible : « 1d8+2 » → « 1d8 + 2 », « 2d6-1 » → « 2d6 − 1 ». */
export function formuleLisible(f) {
  return String(f ?? "").trim()
    .replace(/\s*\+\s*/g, " + ")
    .replace(/(\S)\s*[-−]\s*/g, "$1 − ")
    .replace(/\s+/g, " ");
}

/** Le libellé d'un champ de jet : le total attendu, avec la formule. */
export const libelleJet = f => `Total du jet (${formuleLisible(f)})`;

/**
 * La fenêtre ouverte (sa clé « pj:id ») montre une proposition qui n'attend plus : elle a été
 * validée, refusée ou retirée ailleurs (autre onglet, autre écran, API). La liste relue ne la porte
 * plus. Pendant l'envoi de la décision du MJ lui-même (enCours), on laisse sa réponse conclure.
 */
export function trancheeAilleurs(ouverte, liste, { cle, enCours = false }) {
  if (!ouverte || enCours) return false;
  return !(liste || []).some(p => cle(p) === ouverte);
}
