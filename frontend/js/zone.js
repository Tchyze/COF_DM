// Effets de zone : la saisie et la mention, partagées par le bestiaire, la bibliothèque des capacités,
// la feuille et le combat. Les sauvegardes et les modes viennent du pack de l'univers ; une clé qu'il
// n'a plus reste affichée et gardée telle quelle.
import { $, esc } from "./ui.js";
import { packLu, reglesCombat, modesDegats } from "./regles.js";

/** Les résultats possibles d'une sauvegarde : ceux de son jet. */
const paliers = cle => { const C = reglesCombat(), s = C?.sauvegardes?.find(x => x.cle === cle); return C?.jets?.find(j => j.cle === s?.jet)?.paliers || []; };
const nomPalier = (cle, k) => paliers(cle).find(y => y.cle === k)?.nom || k;

/** Les cibles d'une zone, au plus (la limite de l'application). */
export const CIBLES_MAX = 20;
export const maxZone = z => z?.cibles_max || CIBLES_MAX;

/** Les sauvegardes du pack : [] quand il n'en a pas, null quand elles ne sont pas lues. */
const sauvegardes = p => reglesCombat()?.sauvegardes || (p ? p.combat?.sauvegardes || [] : null);
const nomDe = (liste, k) => liste?.find(x => x.cle === k)?.nom || `${k} (inconnu)`;

/** « zone, 4 cibles, Souffle 12, moitié » (non échappé) ; "" sans zone. */
export function texteZone(z, p = packLu()) {
  if (!z) return "";
  const l = ["zone", `${maxZone(z)} cible${maxZone(z) > 1 ? "s" : ""}`];
  if (z.sauvegarde) {
    const s = sauvegardes(p), modes = modesDegats(p);
    l.push(`${s ? nomDe(s, z.sauvegarde) : "sauvegarde"} ${z.difficulte || ""}`.trim());
    l.push(!z.si_reussie || z.si_reussie === "aucun" ? "aucun dégât si réussie" : modes.length || s ? nomDe(modes, z.si_reussie) : "dégâts réduits si réussie");
    for (const [k, m] of Object.entries(z.si_palier || {})) l.push(`${nomPalier(z.sauvegarde, k)} : ${m === "aucun" ? "aucun dégât" : nomDe(modes, m)}`);
  }
  return l.join(", ");
}

const options = (liste, val) => liste.map(([v, n]) => `<option value="${esc(v)}"${v === val ? " selected" : ""}>${esc(n)}</option>`).join("");
const avec = (liste, k) => [...liste.map(x => [x.cle, x.nom]), ...(k && !liste.some(x => x.cle === k) ? [[k, `${k} (inconnu)`]] : [])];

// une sauvegarde à plus de deux résultats (ou dont un l'a déjà) : ce que chacun fait des dégâts
function champsPaliers(cle, si, modes) {
  const l = paliers(cle).map(y => [y.cle, y.nom || y.cle]);
  for (const k of Object.keys(si)) if (!l.some(([x]) => x === k)) l.push([k, `${k} (inconnu)`]);
  if (!cle || (l.length < 3 && !Object.keys(si).length)) return "";
  return `<details${Object.keys(si).length ? " open" : ""}><summary>Selon le résultat de la sauvegarde</summary>${l.map(([k, n]) => `<label class="champ"><span>${esc(n)}</span>
    <select data-z-palier="${esc(k)}">${options([["", "Comme les autres"], ["aucun", "Aucun dégât"], ...avec(modes, si[k] === "aucun" ? "" : si[k])], si[k] || "")}</select></label>`).join("")}</details>`;
}

/** La saisie d'une zone. attaque : l'effet passe par un jet d'attaque. */
export function champsZone(z, { attaque = true, p = packLu() } = {}) {
  const s = sauvegardes(p) || [], modes = modesDegats(p), si = z?.si_reussie === "aucun" ? "" : z?.si_reussie || "";
  const champ = (nom, html, plus = "") => `<label class="champ"${plus}><span>${nom}</span>${html}</label>`;
  return `<div class="zone-ed" data-zone>
    <label class="zone-case"><input type="checkbox" data-z="oui"${z ? " checked" : ""}> Zone <small class="hint">vise plusieurs combattants à la fois</small></label>
    <div class="zone-champs"${z ? "" : " hidden"}>
      ${champ("Cibles au plus", `<input data-z="max" type="number" min="1" max="${CIBLES_MAX}" inputmode="numeric" placeholder="${CIBLES_MAX}" value="${esc(z?.cibles_max ?? "")}">`)}
      ${champ("Jet d'attaque", `<select data-z="jet">${options([["", "Un par cible"], ["commun", "Un seul pour toutes"]], z?.jet === "commun" ? "commun" : "")}</select>`, ` data-z-jet${attaque ? "" : " hidden"}`)}
      ${champ("Dés de dégâts", `<select data-z="degats">${options([["", "Un seul lancer"], ["chaque", "Un lancer par cible"]], z?.degats === "chaque" ? "chaque" : "")}</select>`)}
      ${s.length || z?.sauvegarde ? champ("Sauvegarde", `<select data-z="sauvegarde">${options([["", "Aucune"], ...avec(s, z?.sauvegarde)], z?.sauvegarde || "")}</select>`) : ""}
      ${champ("Difficulté <small>nombre ou formule</small>", `<input data-z="difficulte" maxlength="300" required value="${esc(z?.difficulte || "")}">`, ` data-z-dep${z?.sauvegarde ? "" : " hidden"}`)}
      ${champ("Si réussie", `<select data-z="si">${options([["", "Aucun dégât"], ...avec(modes, si)], si)}</select>`, ` data-z-dep${z?.sauvegarde ? "" : " hidden"}`)}
      <div class="zone-paliers" data-z-paliers>${champsPaliers(z?.sauvegarde, z?.si_palier || {}, modes)}</div>
    </div></div>`;
}

/** La zone saisie sous « racine » ; null : case décochée ; undefined : pas de saisie ici. */
export function lireZone(racine) {
  const b = racine && $("[data-zone]", racine);
  if (!b) return undefined;
  const v = k => $(`[data-z=${k}]`, b)?.value.trim() || "";
  if (!$("[data-z=oui]", b).checked) return null;
  const z = {}, max = v("max"), s = v("sauvegarde");
  if (max !== "") z.cibles_max = Math.trunc(+max);
  if (v("jet")) z.jet = v("jet");
  if (v("degats")) z.degats = v("degats");
  if (s) {
    z.sauvegarde = s;
    z.difficulte = v("difficulte");
    if (v("si")) z.si_reussie = v("si");
    const l = [...b.querySelectorAll("[data-z-palier]")].filter(i => i.value).map(i => [i.dataset.zPalier, i.value]);
    if (l.length) z.si_palier = Object.fromEntries(l);
  }
  return z;
}

/** Pose sur « objet » la zone lue (undefined : il garde la sienne). */
export function poserZone(objet, lu) {
  if (lu === null) delete objet.zone;
  else if (lu) objet.zone = lu;
  return objet;
}

/** Montre ou tait le choix du jet, quand l'attaque est choisie après coup. */
export function montrerJetZone(racine, attaque) {
  const c = racine && $("[data-z-jet]", racine);
  if (c) c.hidden = !attaque;
}

document.addEventListener("change", e => {
  const b = e.target.closest?.("[data-zone]");
  if (!b) return;
  if (e.target.dataset.z === "oui") $(".zone-champs", b).hidden = !e.target.checked;
  if (e.target.dataset.z === "sauvegarde") b.querySelectorAll("[data-z-dep]").forEach(x => { x.hidden = !e.target.value; });
  if (e.target.dataset.z === "sauvegarde") $("[data-z-paliers]", b).innerHTML = champsPaliers(e.target.value, {}, modesDegats());
});
