// Ce qui se décide sans page autour des jets saisis et des propositions des joueurs (1.7.0) : le
// libellé d'un champ de jet (on y saisit le total, pas la formule), les avertissements d'un aperçu
// et la fenêtre d'une proposition tranchée ailleurs. Utilisé par propositions.js, views/feuille.js (MJ et joueur) et
// views/combat.js (jets récurrents) ; testé par internal/serveur/jets_choix_test.go (node).

/** Le libellé d'un champ de jet, le même partout : le total attendu, avec la formule telle qu'écrite. */
/** « d8 » ou « 2d6 » : { n, faces } ; {0, 0} : ce ne sont pas des dés. */
export function desEcrits(s) {
  const m = /^(\d*)d(\d+)$/.exec(String(s ?? "").trim());
  return m ? { n: +(m[1] || 1), faces: +m[2] } : { n: 0, faces: 0 };
}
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

/**
 * Les vrais dés à saisir pour un jet du pack avec ces variantes : { n, faces } ; n = 0 : le nombre n'est
 * pas connu d'avance (une formule, ou chaque dé lancé). Le serveur vérifie.
 */
export function desASaisir(jet, variantes = []) {
  let { des = [], garder, saisie } = jet || {};
  for (const v of jet?.variantes || []) if (variantes.includes(v.cle)) {
    if (v.des) des = v.des;
    if (v.garder) garder = v.garder;
    if (v.saisie) saisie = v.saisie;
  }
  const nombre = x => (/^\s*\d+\s*$/.test(String(x ?? "")) ? +x : 0);
  const faces = nombre(des[0]?.faces);
  if (saisie === "chaque") return { n: 0, faces };
  const lances = des.map(d => nombre(d.garder ? d.garder.nombre : d.nombre));
  let n = lances.some(x => !x) ? 0 : lances.reduce((a, b) => a + b, 0);
  if (garder) n = nombre(garder.nombre) && n ? Math.min(n, nombre(garder.nombre)) : 0;
  // un seul nombre : le total de la poignée, plus grand que les faces d'un dé
  if (saisie === "total" || saisie === "valeur") return { n: 1, faces: n === 1 && saisie === "total" ? faces : 0 };
  return { n, faces };
}

/** Des dés saisis : « 12 », « 3 4 5 », « 3, 4 » ; null : rien, ou autre chose que des nombres. */
export function lireDes(texte) {
  const l = String(texte ?? "").split(/[\s,;+]+/).filter(Boolean).map(Number);
  return l.length && l.every(Number.isInteger) ? l : null;
}

/** Les variantes cochées qui s'annulent : ni l'une ni l'autre ne s'applique. */
export function variantesAnnulees(jet, cochees) {
  const out = new Set();
  for (const v of jet?.variantes || []) for (const k of v.annule || []) if (cochees.includes(v.cle) && cochees.includes(k)) { out.add(v.cle); out.add(k); }
  return (jet?.variantes || []).filter(v => out.has(v.cle)).map(v => v.nom || v.cle);
}

/**
 * Ce qu'une dépense « ajouter » change au jet, et s'il suffit : { plus, manque }, ou null quand ce n'est
 * pas un nombre fixe. Sous la valeur (« au plus »), c'est retirer au total qui aide.
 */
export function aideDepense(jet, depense, seuil, total) {
  const v = String(depense?.valeur ?? "").trim();
  if (depense?.genre !== "ajouter" || !/^-?\d+$/.test(v)) return null;
  const sens = jet?.sens === "au_plus" ? -1 : 1;
  return { plus: +v, manque: seuil == null ? 0 : (seuil - total) * sens, gain: +v * sens };
}
