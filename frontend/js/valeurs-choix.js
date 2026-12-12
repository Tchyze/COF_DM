// Une valeur de la feuille changée par des bonus (capacités, objets portés, effets actifs), sans
// page : faut-il la mettre en évidence, et que dit son survol. Utilisé par views/feuille.js ;
// testé par internal/serveur/valeurs_choix_test.go (node).

const terme = n => `${n >= 0 ? "+" : "−"} ${Math.abs(n)}`;

/**
 * Mise en évidence : un bonus non nul, ou des bonus qui touchent la valeur même s'ils s'annulent
 * (FOR −2 et +2 : la valeur ne bouge pas, mais elle est touchée). Un terme qui vaut 0 seul ne
 * compte pas.
 */
export const touchee = (bonus, directs) => !!bonus || (directs || []).some(d => d.valeur);

/**
 * La première ligne du survol quand les bonus s'annulent : chaque terme avec son origine
 * (« FOR 15 = 15 − 2 Venin + 2 Potion »). nom(d) : l'origine d'un terme. autres : des termes déjà
 * écrits (« + 1 par DEX (Grâce) »), la part qui passe par une caractéristique.
 */
export function ligneSomme(libelle, base, directs, nom, affiche = String, autres = []) {
  const termes = [...(directs || []).map(d => `${terme(d.valeur)} ${nom(d)}`), ...autres];
  return `${libelle} ${affiche(base)} = ${affiche(base)} ${termes.join(" ")}`.trim();
}
