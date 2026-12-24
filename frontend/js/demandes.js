// Ce que le MJ demande à un personnage en dehors d'une attaque : les variantes d'un jet, et ce que
// coûte une perte selon son résultat. Partagé par views/combat.js, views/feuille.js et
// views/bestiaire.js. Tout vient du pack (« combat » dans GET /api/pack).
import { $$, esc } from "./ui.js";
import { propre } from "./regles.js";
import { variantesAnnulees } from "./jets-choix.js";

/** Les cases des variantes d'un jet ; cochees : celles que donnent les états. "" : il n'en a pas. */
export function casesVariantes(jet, cochees = []) {
  if (!jet?.variantes?.length) return "";
  return `<span class="variantes" data-variantes>${jet.variantes.map(v => `<label class="variante"><input type="checkbox" value="${esc(v.cle)}"${cochees.includes(v.cle) ? " checked" : ""}> ${esc(v.nom || v.cle)}</label>`).join("")}<small class="hint" data-annule>${texteAnnule(jet, cochees)}</small></span>`;
}
const texteAnnule = (jet, cochees) => { const l = variantesAnnulees(jet, cochees); return l.length ? `${esc(l.join(" et "))} s'annulent.` : ""; };
/** Les variantes cochées dans `box`. */
export const variantesCochees = box => $$("[data-variantes] input:checked", box).map(i => i.value);
/** Redit ce qui s'annule après une case touchée. */
export function direAnnulees(box, jet) {
  const p = box.querySelector("[data-annule]");
  if (p) p.innerHTML = texteAnnule(jet, variantesCochees(box));
}

/** Les champs de ce que coûte une perte : réussite, échec, et un montant propre à un résultat. */
export function champsMontants(perte, montants = {}) {
  const champ = (k, nom, aide) => `<label class="champ"><span>${esc(nom)}</span><input data-montant="${esc(k)}" value="${esc(propre(montants, k) ?? "")}" placeholder="${esc(aide)}" maxlength="40" style="width:7em"></label>`;
  const precis = (perte.paliers || []).filter(p => p.cle !== "reussite" && p.cle !== "echec");
  return `<div class="ligne montants">${champ("reussite", "Si réussi", "0")}${champ("echec", "Si raté", "1d6")}</div>
    ${precis.length ? `<details${precis.some(p => propre(montants, p.cle)) ? " open" : ""}><summary>Un montant propre à un résultat</summary><div class="ligne montants">${precis.map(p => champ(p.cle, p.nom, "comme ci-dessus")).join("")}</div></details>` : ""}`;
}
/** Les montants saisis dans `box` ; un champ vide n'y est pas. */
export const lireMontants = box => Object.fromEntries($$("[data-montant]", box).map(i => [i.dataset.montant, i.value.trim()]).filter(([, v]) => v));

/** « Effroi : réussi 0, raté 1d6 », pour lire ce que coûte une créature. */
export function textePertes(pertes, regles) {
  return (regles?.pertes || []).filter(p => propre(pertes, p.cle)).map(p => {
    const m = propre(pertes, p.cle), noms = { reussite: "réussi", echec: "raté", ...Object.fromEntries((p.paliers || []).filter(x => x.cle !== "reussite" && x.cle !== "echec").map(x => [x.cle, x.nom.toLowerCase()])) };
    return `${p.nom} (${p.ressource?.nom || ""}) : ${Object.keys(noms).filter(k => propre(m, k)).map(k => `${noms[k]} ${m[k]}`).join(", ") || "rien"}`;
  });
}
