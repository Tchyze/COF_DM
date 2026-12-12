// Ce qui se décide sans page autour des jets saisis et des propositions des joueurs (1.7.0) : le
// libellé d'un champ de jet (on y saisit le total, pas la formule), les avertissements d'un aperçu
// et la fenêtre d'une proposition tranchée ailleurs. Utilisé par propositions.js, views/feuille.js (MJ et joueur) et
// views/combat.js (jets récurrents) ; testé par internal/serveur/jets_choix_test.go (node).

/** Le libellé d'un champ de jet, le même partout : le total attendu, avec la formule telle qu'écrite. */
export const libelleJet = f => `Total du jet (${String(f ?? "").trim()})`;

/**
 * Un compteur, toujours dans le même sens : ce qui reste, accordé comme le serveur (singulier pour
 * 0 ou 1) : « 1 / 2 restante », « 2 / 2 restantes ».
 */
export function texteRestantes(reste, fois) {
  const n = Math.max(0, Math.min(fois, reste));
  return `${n} / ${fois} restante${n > 1 ? "s" : ""}`;
}

/** Les avertissements d'un aperçu (sans rien bloquer), en lignes à afficher. */
export const lignesAvertissements = l => (Array.isArray(l) ? l : []).filter(x => typeof x === "string" && x).map(x => `⚠ ${x}.`);

/**
 * La fenêtre ouverte (sa clé « pj:id ») montre une proposition qui n'attend plus : elle a été
 * validée, refusée ou retirée ailleurs (autre onglet, autre écran, API). La liste relue ne la porte
 * plus. Pendant l'envoi de la décision du MJ lui-même (enCours), on laisse sa réponse conclure.
 */
export function trancheeAilleurs(ouverte, liste, { cle, enCours = false }) {
  if (!ouverte || enCours) return false;
  return !(liste || []).some(p => cle(p) === ouverte);
}
