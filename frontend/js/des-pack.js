// Les dés et les symboles que déclare le pack : leur dessin, les faces à toucher quand on lance de vrais
// dés, le choix des dés gardés, les paramètres d'un jet et ce qu'il montre. Partagé par le combat, le
// panneau de dés du MJ et la page des joueurs. Les dessins sont ceux de l'application (le pack n'en donne
// que le nom) ; tout texte du pack passe par esc().
import { $, $$, esc } from "./ui.js";
import { packLu } from "./regles.js";

// 24 × 24, à la couleur du texte
const DESSINS = {
  cercle: `<circle cx="12" cy="12" r="8"/>`,
  carre: `<rect x="4.5" y="4.5" width="15" height="15" rx="1.5"/>`,
  triangle: `<path d="M12 3.5 21.5 20h-19z"/>`,
  losange: `<path d="M12 2.5 20 12l-8 9.5L4 12z"/>`,
  croix: `<path d="m6.2 3.4 5.8 5.8 5.8-5.8 2.8 2.8-5.8 5.8 5.8 5.8-2.8 2.8-5.8-5.8-5.8 5.8-2.8-2.8L9.2 12 3.4 6.2z"/>`,
  coche: `<path d="m9.3 19.5-6.7-6.7 2.9-2.9 3.8 3.8L18.5 4.5l2.9 2.9z"/>`,
  etoile: `<path d="m12 2 3 6.5 7 .8-5.2 4.8L18.2 21 12 17.5 5.8 21l1.4-6.9L2 9.3l7-.8z"/>`,
  soleil: `<circle cx="12" cy="12" r="4.6"/><path d="M11 1h2v4h-2zM11 19h2v4h-2zM1 11h4v2H1zM19 11h4v2h-4zM3.5 5l1.5-1.5 2.8 2.8-1.5 1.5zM16.2 17.7l1.5-1.5 2.8 2.8-1.5 1.5zM3.5 19l2.8-2.8 1.5 1.5L5 20.5zM16.2 6.3 19 3.5 20.5 5l-2.8 2.8z"/>`,
  lune: `<path d="M20.5 14.8A9 9 0 1 1 9.2 3.5a7.2 7.2 0 0 0 11.3 11.3z"/>`,
  eclair: `<path d="M13.5 1.5 4 13.5h6L8.5 22.5 20 9.5h-6.8z"/>`,
  flamme: `<path d="M12.5 1.5c.8 4-4.5 6.3-6 10.3C4.5 17 8 22 12 22s7.5-3.5 7-8.5c-.3-2.5-1.7-4-2.5-6-.8 1.5-1.5 2.3-2.5 3 .3-3.5-.2-6.5-1.5-9z"/>`,
  goutte: `<path d="M12 2c4 5.3 6.8 8.7 6.8 12.7a6.8 6.8 0 0 1-13.6 0C5.2 10.7 8 7.3 12 2z"/>`,
  onde: `<path d="M2 9.5c3.3-4.5 6.7-4.5 10-1.5s5.5 2.5 8.5-1l1.5 2.2c-4 4.6-7.6 5-11.3 1.8C8 8.7 6 9 3.8 11.8zM2 16.5c3.3-4.5 6.7-4.5 10-1.5s5.5 2.5 8.5-1l1.5 2.2c-4 4.6-7.6 5-11.3 1.8-2.7-2.3-4.7-2-6.9.8z"/>`,
  feuille: `<path d="M20.5 3.5C10 3 4 7.5 4 14c0 1.5.3 2.8.8 3.9L3 21l1.7 1 2-3.3C13.5 21 21 15.5 20.5 3.5zM8 16.5c1.5-3.5 4-6 7.5-8-2.5 3-4.5 5.5-6 8.7z"/>`,
  coeur: `<path d="M12 21C6 16 2.5 12.8 2.5 8.8A5 5 0 0 1 12 6.5a5 5 0 0 1 9.5 2.3C21.5 12.8 18 16 12 21z"/>`,
  crane: `<path fill-rule="evenodd" d="M12 2a8.5 8.5 0 0 0-8.5 8.5c0 3 1.5 5.3 3.5 6.7V21h10v-3.8c2-1.4 3.5-3.7 3.5-6.7A8.5 8.5 0 0 0 12 2zM8.5 9a2.2 2.2 0 1 1 0 4.4 2.2 2.2 0 0 1 0-4.4zm7 0a2.2 2.2 0 1 1 0 4.4 2.2 2.2 0 0 1 0-4.4zM12 14l1.3 2.5h-2.6z"/>`,
  oeil: `<path fill-rule="evenodd" d="M12 5c5 0 8.8 3.3 10.5 7-1.7 3.7-5.5 7-10.5 7S3.2 15.7 1.5 12C3.2 8.3 7 5 12 5zm0 3a4 4 0 1 0 0 8 4 4 0 0 0 0-8zm0 2.2a1.8 1.8 0 1 1 0 3.6 1.8 1.8 0 0 1 0-3.6z"/>`,
  main: `<path d="M7 11V5.2a1.3 1.3 0 0 1 2.6 0V10h.6V3.3a1.3 1.3 0 0 1 2.6 0V10h.6V4.2a1.3 1.3 0 0 1 2.6 0V11h.6V7a1.3 1.3 0 0 1 2.6 0v8c0 4-2.6 7-6.6 7-3 0-4.6-1.3-6-3.8L3.3 13c-.8-1.5 1.2-2.7 2.2-1.5z"/>`,
  couronne: `<path d="m2.5 6.5 5 4L12 4l4.5 6.5 5-4L19.5 17h-15zM4.5 18.5h15V21h-15z"/>`,
  bouclier: `<path d="m12 2 8.5 3v6.5c0 5-3.5 8.5-8.5 10.5-5-2-8.5-5.5-8.5-10.5V5z"/>`,
  epee: `<path d="M21.5 2.5 20.7 7 10.8 16.9l2 2-1.7 1.7-2.9-2.9-3.7 3.8-2-2 3.8-3.7-2.9-2.9 1.7-1.7 2 2L17 3.3z"/>`,
  clef: `<path fill-rule="evenodd" d="M7.5 6.5A5.5 5.5 0 0 1 12.8 10.5H22V14h-2v3h-3v-3h-4.2A5.5 5.5 0 1 1 7.5 6.5zm0 3.5a2 2 0 1 0 0 4 2 2 0 0 0 0-4z"/>`,
  spirale: `<path fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" d="M12 12.5c0-1.5 2.5-1.3 2.5.8 0 2.7-4.8 3-5.5-.3C8.2 9 12.5 7 15.5 8.8c4 2.5 3 8.8-1.5 10.2C8 20.8 3.8 16.5 4.5 11 5 7 8.5 4 12.5 3.8"/>`,
  fleche: `<path d="M13 4.5 21.5 12 13 19.5V15H2.5V9H13z"/>`,
};

const sorte = (cle, p) => (p?.des || []).find(d => d.cle === cle);
const symbole = (cle, p) => (p?.symboles || []).find(s => s.cle === cle);

/** Un symbole : son dessin, ou son nom quand il n'en a pas. */
export function dessinSymbole(cle, p = packLu()) {
  const s = symbole(cle, p), d = Object.hasOwn(DESSINS, s?.icone ?? "") ? DESSINS[s.icone] : "";
  return d ? `<svg class="symb" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">${d}</svg>` : `<span class="symb-nom">${esc(s?.nom || cle)}</span>`;
}

// les faces d'un dé, répétitions comprises : la face de rang n est la n-ième
const faces = d => (d?.faces || []).flatMap(f => Array(Math.max(1, f.fois || 1)).fill(f));
/** Une face en toutes lettres : « 3, Ombre × 2 ». */
export function texteFace(f, p = packLu()) {
  const l = [f?.valeur != null ? String(f.valeur) : "", ...Object.entries(f?.symboles || {}).map(([k, n]) => (symbole(k, p)?.nom || k) + (n > 1 ? ` × ${n}` : ""))].filter(Boolean);
  return l.join(", ") || "vide";
}
function dessinFace(f, p) {
  const l = Object.entries(f?.symboles || {}).flatMap(([k, n]) => (n > 3 ? [dessinSymbole(k, p), `<small>×${+n}</small>`] : Array(n).fill(dessinSymbole(k, p))));
  return (f?.valeur != null ? `<b class="num">${+f.valeur}</b>` : "") + l.join("") || `<span class="face-vide">–</span>`;
}
// le contour du dé, à la couleur que donne le pack (la couleur seule ne dit jamais rien : le nom suit)
const contour = d => (/^#[0-9a-f]{6}$/i.test(d?.couleur || "") ? ` style="--de:${d.couleur}"` : "");

/** Les dés lancés d'un jet qui a des dés du pack, en dessins ; "" s'il n'en a pas. */
export function desSortis(l, p = packLu()) {
  if (!(l || []).some(x => x.de)) return "";
  return `<span class="des-sortis">${l.map(x => dessinDe(x, p)).join("")}</span>`;
}
function dessinDe(x, p, garder = -1) {
  const d = sorte(x.de, p), f = d && faces(d)[(x.face || 1) - 1];
  const nom = d ? `${d.nom} : ${texteFace(f, p)}` : `d${x.faces} : ${x.valeur ?? x.nat}`;
  const corps = d ? dessinFace(f, p) : `<b class="num">${esc(x.valeur ?? x.nat)}</b>`;
  if (garder >= 0) return `<button type="button" class="de-face"${contour(d)} data-garder="${garder}" aria-pressed="false" aria-label="${esc(nom)}" title="${esc(nom)}">${corps}</button>`;
  return `<span class="de-face${x.garde ? "" : " ecarte"}"${contour(d)} role="img" aria-label="${esc(nom)}${x.garde ? "" : " (écarté)"}" title="${esc(nom)}${x.garde ? "" : " (écarté)"}">${corps}</span>`;
}

// ---------------------------------------------------------------- vrais dés, une face par appui

/** Les groupes de dés d'un jet avec ces variantes, s'il en a du pack ; sinon null (des nombres suffisent). */
export function groupesFaces(jet, variantes = [], p = packLu()) {
  let { des = [], saisie } = jet || {};
  for (const v of jet?.variantes || []) if (variantes.includes(v.cle)) { if (v.des) des = v.des; if (v.saisie) saisie = v.saisie; }
  if (saisie === "total" || saisie === "valeur" || !des.some(d => d.de)) return null;
  return des.map(d => ({ d: d.de ? sorte(d.de, p) || { nom: d.de, faces: [] } : null, faces: +d.faces || 0, n: /^\s*\d+\s*$/.test(String(d.nombre ?? "")) ? +d.nombre : 0, relance: !!d.explose || !!d.relance }));
}

// la valeur du champ : les faces touchées, groupe par groupe, « 3,6;1 »
const lireValeur = (v, n) => Array.from({ length: n }, (_, i) => (String(v || "").split(";")[i] || "").split(",").map(Number).filter(x => x > 0));

/**
 * Remplace le champ « i » par les faces à toucher quand le jet a des dés du pack ; rend vrai si c'est le
 * cas. Le champ garde la saisie : elle survit à un écran refait.
 */
export function poserFaces(i, jet, variantes, p = packLu()) {
  const g = groupesFaces(jet, variantes, p);
  let box = i.nextElementSibling?.matches("[data-faces]") ? i.nextElementSibling : null;
  if (!g) {
    if (box) { box.remove(); i.hidden = false; i.value = ""; }
    return false;
  }
  const cle = JSON.stringify([jet.cle, variantes]);
  if (!box) {
    box = document.createElement("div");
    box.dataset.faces = ""; box.className = "faces";
    i.after(box);
  }
  if (i.type !== "text") i.type = "text";
  i.hidden = true; i.dataset.n = 0;
  if (box.dataset.cle !== cle) { if (box.dataset.cle) i.value = ""; box.dataset.cle = cle; }
  else if (box.dataset.v === i.value) return true;
  box.dataset.v = i.value;
  const vus = lireValeur(i.value, g.length);
  box.innerHTML = g.map((x, k) => {
    const liste = x.d ? faces(x.d) : Array.from({ length: Math.min(x.faces, 20) }, (_, n) => ({ valeur: n + 1 }));
    const uniques = liste.map((f, n) => [f, n + 1]).filter(([f], n) => !x.d || x.d.faces.some(y => y === f) && liste.indexOf(f) === n);
    const nom = x.d ? x.d.nom : x.faces ? "d" + x.faces : "Dé";
    return `<div class="faces-groupe"${contour(x.d)}><span class="faces-nom"><b>${esc(nom)}</b>${x.n ? ` × ${x.n}` : ""} <span class="hint">touchez la face de chaque dé${x.relance ? ", puis celle de son dé relancé" : ""}</span></span>
      <span class="faces-choix">${uniques.map(([f, n]) => `<button type="button" class="de-face" data-face="${n}" data-groupe="${k}" title="${esc(texteFace(f, p))}" aria-label="${esc(nom)}, face ${esc(texteFace(f, p))}">${dessinFace(f, p)}</button>`).join("")}</span>
      <span class="faces-vues" aria-live="polite">${vus[k].map((n, r) => `<button type="button" class="de-face sorti" data-oter="${r}" data-groupe="${k}" title="Retirer : ${esc(texteFace(liste[n - 1], p))}" aria-label="Retirer la face ${esc(texteFace(liste[n - 1], p))}">${dessinFace(liste[n - 1], p)}</button>`).join("") || `<span class="hint">Aucun dé touché.</span>`}</span></div>`;
  }).join("");
  box.faces = { jet, variantes, p, n: g.length };
  return true;
}
/** Les faces touchées, dans l'ordre des groupes ; null : aucune, ou ce champ n'a pas de faces. */
export function lireFaces(i) {
  const box = i.nextElementSibling;
  if (!box?.matches("[data-faces]")) return null;
  const l = lireValeur(i.value, box.faces.n).flat();
  return l.length ? l : null;
}
export const aDesFaces = i => !!i.nextElementSibling?.matches("[data-faces]");

document.addEventListener("click", e => {
  const b = e.target.closest?.("[data-faces] [data-face], [data-faces] [data-oter]");
  if (!b) return;
  e.preventDefault(); // le champ est souvent dans un <label>
  const box = b.closest("[data-faces]"), i = box.previousElementSibling, vus = lireValeur(i.value, box.faces.n), k = +b.dataset.groupe;
  if (b.dataset.face) { if (vus.flat().length >= 100) return; vus[k].push(+b.dataset.face); } else vus[k].splice(+b.dataset.oter, 1);
  i.value = vus.some(l => l.length) ? vus.map(l => l.join(",")).join(";") : "";
  const suite = b.dataset.face ? `[data-face="${b.dataset.face}"][data-groupe="${k}"]` : `[data-groupe="${k}"][data-face]`;
  poserFaces(i, box.faces.jet, box.faces.variantes, box.faces.p);
  $(suite, box)?.focus();
});

// ---------------------------------------------------------------- dés gardés au choix

/**
 * Les dés lancés parmi lesquels choisir. reel : de vrais dés ; si un dé gardé se relance, sa face se touche
 * aussi (à poser ensuite avec poserRelances).
 */
export function choixDes(l, max, { p = packLu(), jet = null, reel = false } = {}) {
  return `<div class="choix-des" data-choix-des="${+max}"><p class="hint">Touchez ${max > 1 ? `les dés à garder (${+max} au plus)` : "le dé à garder"}.</p>
    <div class="faces-choix">${l.map((x, n) => dessinDe(x, p, n)).join("")}</div>
    ${reel && relances(jet).length ? `<div><p class="hint">Un dé gardé se relance ? Touchez aussi la face du dé relancé.</p><input data-relances aria-label="Dés relancés"></div>` : ""}</div>`;
}
const relances = jet => (jet?.des || []).filter(d => d.explose?.quand === "garde");
export function poserRelances(box, jet, p = packLu()) {
  const i = $("[data-relances]", box);
  if (i) poserFaces(i, { cle: jet.cle + " relances", des: relances(jet).map(d => ({ de: d.de, faces: d.faces })) }, [], p);
}
/** Les faces des dés relancés ; undefined : l'application les lance. */
export function lireRelances(box) {
  const i = $("[data-relances]", box);
  return i ? lireFaces(i) || (i.value.trim() ? i.value.split(/[\s,;]+/).map(Number) : []) : undefined;
}
/** Les rangs gardés. */
export const lireChoix = box => $$("[data-garder][aria-pressed=true]", box).map(b => +b.dataset.garder);
document.addEventListener("click", e => {
  const b = e.target.closest?.("[data-garder]");
  if (!b) return;
  const z = b.closest("[data-choix-des]"), max = +z.dataset.choixDes, oui = b.getAttribute("aria-pressed") !== "true";
  if (oui && lireChoix(z).length >= max) { // le plus ancien laisse sa place quand il n'y en a qu'un à garder
    if (max !== 1) return;
    $$("[data-garder]", z).forEach(x => x.setAttribute("aria-pressed", "false"));
  }
  b.setAttribute("aria-pressed", oui);
});

// ---------------------------------------------------------------- paramètres, montant libre, réserves

/** Les paramètres d'un jet ; valeurs : ceux que le MJ a fixés. Un champ vide garde le défaut du pack. */
export function champsParametres(jet, valeurs = {}) {
  if (!jet?.parametres?.length) return "";
  return `<span class="parametres" data-parametres>${jet.parametres.map(x => `<label class="s">${esc(x.nom)}<input type="number" data-parametre="${esc(x.cle)}" min="${+x.min || 0}" max="${+x.max}" inputmode="numeric" value="${valeurs[x.cle] ?? ""}" placeholder="${/^\s*-?\d+\s*$/.test(x.defaut || "0") ? +(x.defaut || 0) : "auto"}" title="De ${+x.min || 0} à ${+x.max}"></label>`).join("")}</span>`;
}
export const lireParametres = box => Object.fromEntries($$("[data-parametre]", box).filter(i => i.value !== "").map(i => [i.dataset.parametre, Math.trunc(+i.value)]));

/** « Présages +1, Veine −2 ». */
export const texteEffets = l => (l || []).map(e => `${e.nom ? e.nom + " : " : ""}${e.jauge} ${e.valeur >= 0 ? "+" : "−"}${Math.abs(e.valeur)}`).join(", ");

/** Les réserves de la table ; modifiable : les boutons du MJ. */
export function vueReserves(l, modifiable) {
  if (!l?.length) return "";
  return `<div class="reserves">${l.map(r => `<span class="reserve"><b>${esc(r.nom)}</b> ${modifiable ? `<button type="button" class="icon petit" data-reserve="${esc(r.cle)}" data-ecart="-1" aria-label="Retirer 1 à ${esc(r.nom)}"${r.valeur <= 0 ? " disabled" : ""}>−</button>` : ""}<span class="num">${+r.valeur} / ${+r.max}</span>${modifiable ? `<button type="button" class="icon petit" data-reserve="${esc(r.cle)}" data-ecart="1" aria-label="Ajouter 1 à ${esc(r.nom)}"${r.valeur >= r.max ? " disabled" : ""}>+</button>${r.visible ? "" : ` <span class="hint" title="Les joueurs ne la voient pas">🔒</span>`}` : ""}</span>`).join("")}${modifiable && l.some(r => r.valeur) ? `<button type="button" class="icon petit" data-reserves-zero>Tout à zéro</button>` : ""}</div>`;
}
