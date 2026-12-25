// « À jouer à la main » : les règles du jeu que l'application n'applique pas, et que la table lit pendant la
// partie. La même liste sert à l'écran des règles et au combat.
import { $, $$, esc, armer } from "./ui.js";

const RECHERCHE_DES = 8; // au-delà, un champ de recherche
const sansAccents = s => String(s ?? "").normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();
const source = f => (f?.sorte === "extra" ? `Extra « ${f.nom || f.extra} »` : f?.sorte === "bestiaire" ? "Bestiaire" : "");

/** Dessine dans box les règles de GET /api/pack/a-la-main. retirer(regle) : le MJ peut en ôter (deux clics). */
export function listeALaMain(box, regles, { retirer } = {}) {
  box.innerHTML = `<div class="alm">
    ${regles.length > RECHERCHE_DES ? `<input type="search" data-alm-cherche placeholder="Chercher une règle" aria-label="Chercher dans les règles à jouer à la main">` : ""}
    <ul>${regles.map((r, i) => {
      const de = source(r.fichier), ou = [r.livre, r.page ? `p. ${r.page}` : ""].filter(Boolean).join(" ");
      return `<li data-i="${i}"><p class="alm-tete"><b>${esc(r.titre)}</b>${de ? ` <span class="badge">${esc(de)}</span>` : ""}${ou ? ` <span class="hint">${esc(ou)}</span>` : ""}
        ${retirer ? `<button type="button" class="danger petit" data-alm-retirer aria-label="Retirer la règle « ${esc(r.titre)} »">Retirer</button>` : ""}</p>
        <p class="alm-texte">${esc(r.texte)}</p></li>`;
    }).join("")}</ul>
    <p class="hint" data-alm-rien role="status" hidden>Aucune règle ne correspond.</p></div>`;
  const cherche = $("[data-alm-cherche]", box);
  if (cherche) cherche.oninput = () => {
    const mots = sansAccents(cherche.value).split(/\s+/).filter(Boolean);
    let vues = 0;
    $$("li[data-i]", box).forEach(li => {
      const r = regles[+li.dataset.i], t = sansAccents(`${r.titre} ${r.texte} ${source(r.fichier)}`);
      li.hidden = !mots.every(m => t.includes(m));
      if (!li.hidden) vues++;
    });
    $("[data-alm-rien]", box).hidden = vues > 0;
  };
  if (retirer) $$("[data-alm-retirer]", box).forEach(b => armer(b, "Confirmer le retrait", () => retirer(regles[+b.closest("li").dataset.i])));
}
