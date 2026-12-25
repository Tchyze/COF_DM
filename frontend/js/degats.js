// Types de dégâts, résistances et vulnérabilités : saisie et texte, partagés par le bestiaire, la
// feuille, les objets, les capacités et le combat. Les types et les modes viennent du pack de
// l'univers ; sans eux, rien ne s'affiche et ce qui est rangé reste tel quel.
import { $, $$, esc } from "./ui.js";
import { packLu, reglesCombat, typesDegats, modesDegats, nomType, nomMode, estResistance } from "./regles.js";

const PARTS_MAX = 10;
// au-delà, la cible « résistance » d'un bonus se choisit en deux listes (type, puis mode)
const COMPOSEES_MAX = 40;

const opt = ([v, n], k) => `<option value="${esc(v)}"${v === k ? " selected" : ""}>${esc(n)}</option>`;
const opts = (liste, k) => liste.map(x => opt(x, k)).join("");
// les choix du pack, et la clé rangée qu'il ne connaît plus
const avec = (liste, k, nom) => [...liste.map(x => [x.cle, x.nom]), ...(k && !liste.some(x => x.cle === k) ? [[k, nom(k)]] : [])];

/** Le type de la part principale : le sien, sinon celui que donne son type d'attaque ; "" : aucun. */
export function typePrincipal(x, attaque, p = packLu()) {
  const l = p?.attaques || [];
  const t = x?.type_degats || (l.find(a => a.cle === attaque) || l[0])?.type_degats || "";
  return t === "aucun" ? "" : t;
}

/** « 1d8+2 Entaille + 1d6 Braise » (non échappé) ; attaque : le type d'attaque, pour le type par défaut. */
export function texteDm(dm, x, attaque, p = packLu()) {
  const types = typesDegats(p).length > 0;
  const nomme = (d, t) => [d, types && t && t !== "aucun" ? nomType(t, p) : ""].filter(Boolean).join(" ");
  return [dm ? nomme(dm, x?.type_degats || (attaque === undefined ? "" : typePrincipal(x, attaque, p))) : "",
    ...(x?.parts || []).map(y => nomme(y.dm, y.type_degats))].filter(Boolean).join(" + ");
}

/** « Amorti (Choc) 3, Fragile (Braise) » (non échappé). */
export const texteResistances = (l, p = packLu()) => (l || []).map(r => `${nomMode(r.mode, p)} (${nomType(r.type, p)})${r.valeur ? ` ${r.valeur}` : ""}`).join(", ");

// ---------------------------------------------------------------- saisie du type et des parts

/** La saisie du type et des dégâts en plus ("" sans types dans le pack). defaut : le libellé du type vide. */
export function champsDegats(x, { p = packLu(), defaut = "Selon le type d'attaque", tables = false } = {}) {
  const types = typesDegats(p), suite = tables ? champsTables(x) + champsValeurs(x, p) : "";
  if (!types.length) return suite;
  const nom = k => nomType(k, p);
  const part = y => `<div class="dg-part"><input data-dg-dm value="${esc(y.dm || "")}" placeholder="1d6" aria-label="Dégâts en plus" maxlength="40">
      <select data-dg-pt aria-label="Type des dégâts en plus">${opts([["", "Sans type"], ...avec(types, y.type_degats === "aucun" ? "" : y.type_degats, nom)], y.type_degats === "aucun" ? "" : y.type_degats || "")}</select>
      <button type="button" class="ghost petit" data-dg-retirer aria-label="Retirer ces dégâts">✕</button></div>`;
  const t = x?.type_degats || "";
  return `<div class="dg" data-dg>
    <div class="dg-ligne"><label class="dg-type"><small>Type de dégâts</small><select data-dg-type>${opts([["", defaut], ["aucun", "Sans type"], ...avec(types, t === "aucun" ? "" : t, nom)], t)}</select></label>
      <button type="button" class="petit" data-dg-ajout>＋ Dégâts en plus</button></div>
    <div class="dg-parts">${(x?.parts || []).map(part).join("")}</div>
    <template>${part({})}</template></div>${suite}`;
}

// les tables propres à une arme : pour chaque résultat du jet, celle qu'elle désigne à la place de
// celle de son type d'attaque. Rien quand le pack n'a pas de table.
function champsTables(x) {
  const G = reglesCombat(), tables = G?.tables || [], miennes = x?.tables || {};
  if (!tables.length) return "";
  const paliers = new Map((G.attaques || []).flatMap(a => a.paliers || []).map(y => [y.cle, y.nom]));
  for (const k of Object.keys(miennes)) if (!paliers.has(k)) paliers.set(k, `${k} (inconnu)`);
  // le type de l'attaque choisit les résultats possibles ; une arme de l'inventaire n'en a pas : tous
  const pour = k => (G.attaques || []).filter(a => (a.paliers || []).some(y => y.cle === k)).map(a => a.cle);
  const cache = k => !!x?.type && !pour(k).includes(x.type) && !Object.hasOwn(miennes, k);
  return `<details class="dg-tables" data-dg-tables${Object.keys(miennes).length ? " open" : ""}><summary>Tables propres à cette arme</summary>
    ${[...paliers].map(([k, n]) => `<label data-pour="${esc(pour(k).join(" "))}"${cache(k) ? " hidden" : ""}><small>${esc(n || k)}</small><select data-dg-table="${esc(k)}">${opts([["", "Celle du type d'attaque"], ...avec(tables, miennes[k], y => `${y} (inconnue)`)], miennes[k] || "")}</select></label>`).join("")}</details>`;
}

// ce que l'arme porte de plus et que lisent les règles : un nombre ou une case par valeur du pack ; vide,
// celle du pack. Rien quand il n'en déclare pas.
function champsValeurs(x, p) {
  const miennes = x?.valeurs_arme || {}, l = [...(p?.valeurs_arme || reglesCombat()?.valeurs_arme || [])];
  for (const k of Object.keys(miennes)) if (!l.some(v => v.cle === k)) l.push({ cle: k, nom: `${k} (inconnue)`, genre: "nombre" });
  if (!l.length) return "";
  return `<div class="dg-valeurs" data-dg-valeurs>${l.map(v => {
    const n = Object.hasOwn(miennes, v.cle) ? miennes[v.cle] : undefined, defaut = v.defaut || 0;
    return v.genre === "coche" ? `<label class="case"><input type="checkbox" data-dg-valeur="${esc(v.cle)}" data-defaut="${defaut}"${(n ?? defaut) ? " checked" : ""}> ${esc(v.nom)}</label>`
      : `<label><small>${esc(v.nom)}</small><input type="number" data-dg-valeur="${esc(v.cle)}" min="-9999" max="9999" inputmode="numeric" value="${esc(n ?? "")}" placeholder="${esc(defaut)}"></label>`;
  }).join("")}</div>`;
}

/** « Percement 2, Légère » (non échappé) : les valeurs d'une arme, sans celles qui sont à zéro. */
export const texteValeurs = (x, p = packLu()) => (p?.valeurs_arme || reglesCombat()?.valeurs_arme || []).map(v => [v, x?.valeurs_arme?.[v.cle] ?? v.defaut ?? 0]).filter(([, n]) => n)
  .map(([v, n]) => (v.genre === "coche" ? v.nom : `${v.nom} ${n}`)).join(", ");

/** Ce qu'un palier relance des dés d'un coup, en mots ; "" : rien. */
export const texteRelance = d => (d?.relance ? `dés de l'arme${d.relance.parts ? " et des dégâts en plus" : ""} relancés${d.relance.fois > 1 ? ` ${d.relance.fois} fois` : ""}${d.relance.bonus ? ", bonus compris" : ""}` : "");

/** {type_degats, parts, tables, valeurs_arme} saisis sous « racine » ; null : rien à saisir ici (garder ce qui est rangé). */
export function lireDegats(racine) {
  const z = racine && $("[data-dg]", racine), y = racine && $("[data-dg-tables]", racine);
  const l = y ? $$("[data-dg-table]", y).filter(i => i.value && !i.closest("label").hidden).map(i => [i.dataset.dgTable, i.value]) : [];
  const w = racine && $("[data-dg-valeurs]", racine), tables = y ? { tables: l.length ? Object.fromEntries(l) : undefined } : {};
  if (w) {
    const v = $$("[data-dg-valeur]", w).map(i => [i.dataset.dgValeur, i.type === "checkbox" ? (+i.checked === +i.dataset.defaut ? "" : +i.checked) : i.value]).filter(([, n]) => n !== "").map(([k, n]) => [k, Math.trunc(+n)]);
    tables.valeurs_arme = v.length ? Object.fromEntries(v) : undefined;
  }
  if (!z) return y || w ? tables : null;
  const parts = $$(".dg-part", z).map(l => ({ dm: $("[data-dg-dm]", l).value.trim(), type_degats: $("[data-dg-pt]", l).value || undefined })).filter(y => y.dm || y.type_degats);
  return { type_degats: $("[data-dg-type]", z).value || undefined, parts: parts.length ? parts : undefined, ...tables };
}

/** Pose sur « objet » le type et les parts lus (lu nul : il garde les siens). */
export function poserDegats(objet, lu) {
  if (lu) Object.assign(objet, lu);
  return objet;
}

// ---------------------------------------------------------------- saisie des résistances

/** La liste des résistances à saisir ("" sans types ni modes dans le pack). */
export function champsResistances(liste, p = packLu()) {
  const types = typesDegats(p), modes = modesDegats(p);
  if (!types.length || !modes.length) return "";
  const ligne = r => `<div class="dg-res">
      <select data-res-type aria-label="Type de dégâts">${opts(avec(types, r.type, k => nomType(k, p)), r.type)}</select>
      <select data-res-mode aria-label="Résistance ou vulnérabilité">${opts(avec(modes, r.mode, k => nomMode(k, p)), r.mode)}</select>
      <input data-res-valeur type="number" min="0" max="9999" inputmode="numeric" value="${esc(r.valeur || 0)}" aria-label="Valeur" title="Valeur ; 0 si le mode n'en a pas besoin">
      <button type="button" class="ghost petit" data-res-retirer aria-label="Retirer cette résistance">✕</button></div>`;
  return `<div class="dg-resistances" data-resistances><div class="dg-liste">${(liste || []).map(ligne).join("")}</div>
    <div><button type="button" class="petit" data-res-ajout>＋ Résistance</button></div>
    <template>${ligne({ type: types[0].cle, mode: modes[0].cle })}</template></div>`;
}

/** Les résistances saisies ; null : rien à saisir ici (garder ce qui est rangé). */
export function lireResistances(racine) {
  const z = racine && $("[data-resistances]", racine);
  return z ? $$(".dg-res", z).map(l => ({ type: $("[data-res-type]", l).value, mode: $("[data-res-mode]", l).value,
    valeur: Math.max(0, Math.trunc(+$("[data-res-valeur]", l).value || 0)) })) : null;
}

// ---------------------------------------------------------------- cible d'un bonus

const deuxListes = liste => liste.filter(([k]) => estResistance(k)).length > COMPOSEES_MAX;

// les options d'une cible de bonus : les résistances dans un groupe à part, ou sous un seul choix
function optionsBonus(liste, k) {
  const autres = liste.filter(([c]) => !estResistance(c)), res = liste.filter(([c]) => estResistance(c));
  if (!res.length) return opts(liste, k);
  if (deuxListes(liste)) {
    const valeur = estResistance(k) ? k : res[0][0];
    return `${opts(autres, k)}<option value="${esc(valeur)}" data-resiste${valeur === k ? " selected" : ""}>Résistance…</option>`;
  }
  return `${opts(autres, k)}<optgroup label="Résistances">${opts(res, k)}</optgroup>`;
}

function listesResistance(cible) {
  const [, type, mode] = (estResistance(cible) ? cible : "resiste..").split(".");
  const types = typesDegats(), modes = modesDegats();
  return `<select data-rt aria-label="Type de dégâts">${opts(avec(types, type, k => nomType(k)), type)}</select>
    <select data-rm aria-label="Résistance ou vulnérabilité">${opts(avec(modes, mode, k => nomMode(k)), mode)}</select>`;
}

/** La liste « ce qui change » d'un bonus ; liste : cibles(), avec la cible choisie. */
export function selectBonus(attrs, liste, k) {
  const res = deuxListes(liste);
  return `<select ${attrs} data-bonus-cible>${optionsBonus(liste, k)}</select><span class="dg-cible"${res && estResistance(k) ? "" : " hidden"}>${res ? listesResistance(k) : ""}</span>`;
}

/** Refait une liste posée par selectBonus (le pack vient d'être lu). */
export function remplirBonus(select, liste, k) {
  select.innerHTML = optionsBonus(liste, k);
  const z = select.nextElementSibling;
  if (!z?.classList.contains("dg-cible")) return;
  const res = deuxListes(liste);
  z.innerHTML = res ? listesResistance(k) : "";
  z.hidden = !(res && estResistance(select.value));
}

// les boutons « ajouter » et « retirer », et les deux listes d'une résistance : partout pareil
document.addEventListener("click", e => {
  const b = e.target.closest?.("[data-dg-ajout], [data-dg-retirer], [data-res-ajout], [data-res-retirer]");
  if (!b) return;
  if (b.matches("[data-dg-retirer]")) b.closest(".dg-part").remove();
  else if (b.matches("[data-res-retirer]")) b.closest(".dg-res").remove();
  else {
    const zone = b.closest("[data-dg], [data-resistances]"), liste = $(".dg-parts, .dg-liste", zone);
    if (liste.classList.contains("dg-parts") && liste.children.length >= PARTS_MAX) return;
    liste.append($("template", zone).content.cloneNode(true));
    $("input, select", liste.lastElementChild).focus();
  }
});
// en capture : la cible composée est posée avant que l'écran ne lise la liste
document.addEventListener("change", e => {
  const t = e.target;
  const z = t.closest?.(".dg-cible");
  if (z) {
    const s = z.previousElementSibling, o = $("option[data-resiste]", s);
    o.value = `resiste.${$("[data-rt]", z).value}.${$("[data-rm]", z).value}`;
    s.value = o.value;
  } else if (t.matches?.("select[data-bonus-cible]")) {
    const s = t.nextElementSibling;
    if (s?.classList.contains("dg-cible") && s.innerHTML) {
      s.hidden = !t.selectedOptions[0]?.hasAttribute("data-resiste");
      if (!s.hidden) { const [, type, mode] = t.value.split("."); $("[data-rt]", s).value = type; $("[data-rm]", s).value = mode; }
    }
  }
}, true);

// le type d'une attaque change : ses tables ne proposent que les résultats de ce type
document.addEventListener("change", e => {
  const l = e.target.matches?.("select[data-k=type]") && e.target.closest(".fp-atk, .bst-atk");
  if (l) $$("[data-dg-tables] [data-pour]", l).forEach(x => { x.hidden = !x.dataset.pour.split(" ").includes(e.target.value); });
});
