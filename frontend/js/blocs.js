// La mise en page d'une feuille par le pack système (feuille.pages) : quel bloc va où, et ce qui reste.
// Sans dépendance ni page : ce module décide, views/feuille.js dessine. Sans feuille.pages, la feuille
// garde sa disposition par défaut (defautHTML). Ce qui est réservé au MJ ne se décide pas ici : le
// serveur ne l'envoie pas aux joueurs.

/** Les blocs, dans l'ordre où s'affiche ce que le pack ne place pas. */
export const BLOCS = ["ressources", "derivees", "champs", "caracteristiques", "attaques", "competences", "repos", "effets",
  "parcours", "utilisations", "niveaux", "capacites", "inventaire", "monnaies", "identite", "notes"];
const A_CLES = new Set(["ressources", "derivees", "champs", "caracteristiques", "attaques", "competences"]);
const liste = x => (Array.isArray(x) ? x : []);
// un bloc « texte » est un champ, un bloc « parcours » un type de parcours : [bloc, clés] (null : tout)
const vise = b => (b.bloc === "texte" ? ["champs", [b.champ]] : b.bloc === "parcours" ? ["parcours", b.type ? [b.type] : null]
  : [b.bloc, A_CLES.has(b.bloc) && b.cles?.length ? b.cles : null]);

/**
 * feuille : celle du pack. presents : ce que cette feuille a à montrer, par bloc (liste de clés, ou
 * vrai) ; remplis : ce où quelqu'un a saisi quelque chose. Rend null sans mise en page, sinon
 * {pages: [{titre, colonnes: [[bloc]]}], reste: [bloc], caches: [{bloc, cles}]} ; caches : ce que le
 * pack masque alors que la feuille le porte. Un bloc à clés dit toujours les siennes. Ce qui est placé
 * nommément l'emporte sur un masque.
 */
export function disposer(feuille, presents, remplis = {}) {
  if (!liste(feuille?.pages).length) return null;
  const tout = {}, pris = {}, masque = {}, toutMasque = {};
  const noter = (entier, cles, b) => {
    const [bloc, l] = vise(b);
    if (l) for (const k of l) (cles[bloc] ??= new Set()).add(k); else entier[bloc] = true;
  };
  for (const b of liste(feuille.masques)) noter(toutMasque, masque, b);
  // un bloc sans clés prend tout, sauf les clés masquées ou placées dans un bloc « texte »
  const textes = new Set(feuille.pages.flatMap(p => liste(p.colonnes).flatMap(liste)).filter(b => b.bloc === "texte").map(b => b.champ));
  const toutes = bloc => liste(presents[bloc]).filter(k => !masque[bloc]?.has(k) && !(bloc === "champs" && textes.has(k)));
  const pages = feuille.pages.map(p => ({
    titre: p.titre || "",
    colonnes: liste(p.colonnes).map(c => liste(c).map(b => {
      noter(tout, pris, b);
      return A_CLES.has(b.bloc) && !b.cles?.length ? { ...b, cles: toutes(b.bloc) } : b;
    })),
  }));
  const libres = (source, bloc) => liste(source[bloc]).filter(k => !pris[bloc]?.has(k));
  const reste = [], caches = [];
  for (const bloc of BLOCS) {
    if (!A_CLES.has(bloc) && bloc !== "parcours") {
      if (tout[bloc]) continue;
      if (!toutMasque[bloc]) { if (presents[bloc]) reste.push({ bloc }); } else if (remplis[bloc]) caches.push({ bloc });
      continue;
    }
    const estMasque = k => toutMasque[bloc] || masque[bloc]?.has(k);
    const l = tout[bloc] ? [] : libres(presents, bloc).filter(k => !estMasque(k));
    const c = libres(remplis, bloc).filter(k => (tout[bloc] ? masque[bloc]?.has(k) : estMasque(k)));
    if (bloc === "parcours") reste.push(...l.map(type => ({ bloc, type })));
    else if (l.length) reste.push({ bloc, cles: l });
    if (c.length) caches.push({ bloc, cles: c });
  }
  return { pages, reste, caches };
}
