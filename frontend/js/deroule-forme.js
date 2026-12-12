// Mise en forme « livre » du déroulé d'une séance, sur le HTML déjà rendu par md.js (texte échappé,
// liens [[Nom]] résolus). Sans import ni DOM : TestDerouleFormeJS la vérifie sous node.
//  - une citation (« > ») devient un encadré à lire aux joueurs ;
//  - une ligne qui commence par un lien [[PNJ]] suivi de « : « … » » devient une réplique de PNJ.
// Les titres (« ## scène ») restent des titres : le style les décore.

export const A_LIRE = "Lisez ceci aux joueurs";

// lien interne en tête de ligne, deux-points, puis le guillemet ouvrant de la réplique
const RE_REPLIQUE = /^\s*(<a class="wl[^"]*"[^>]*>[^<]*<\/a>)\s*(?:&nbsp;| | )?:\s*((?:«|“|&quot;)[\s\S]*)$/;

/** Une ligne de paragraphe : réplique de PNJ (HTML) ou null. */
export function replique(ligne) {
  const m = RE_REPLIQUE.exec(ligne);
  if (!m) return null;
  return `<p class="replique"><span class="replique-nom">${m[1]}</span> : <span class="replique-texte">${m[2].trim()}</span></p>`;
}

/** Un paragraphe découpé : chaque ligne qui est une réplique devient son propre paragraphe. */
function paragraphe(contenu) {
  const lignes = contenu.split("<br>");
  let html = "";
  let courant = [];
  const vider = () => { if (courant.length) html += `<p>${courant.join("<br>")}</p>`; courant = []; };
  for (const l of lignes) {
    const r = replique(l);
    if (r) { vider(); html += r; } else courant.push(l);
  }
  vider();
  return html;
}

/** Le HTML d'un déroulé, mis en forme comme un livre. */
export function miseEnForme(html) {
  let s = String(html || "");
  s = s.replace(/<p>([\s\S]*?)<\/p>/g, (_, contenu) => paragraphe(contenu));
  s = s.replace(/<blockquote>/g, `<blockquote class="a-lire"><div class="a-lire-titre">${A_LIRE}</div>`);
  return s;
}
