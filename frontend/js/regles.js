// Le pack système de l'univers tel que les écrans le lisent : noms, ordre et cibles des valeurs de la
// feuille. Aucune valeur du jeu n'est écrite ici. Un pack est une donnée non sûre : ses noms passent
// par esc() à l'affichage, et ses tables par clé se lisent avec propre().
import { api } from "./ui.js";

let P = null, attente = null;

/** Le pack déjà lu (null : pas lu, ou pas de pack). */
export const packLu = () => P;
/** Des règles reçues avec une feuille ou GET /api/pack : les noms s'en servent. */
export function poserRegles(p) { if (p) P = p; }
/** Le pack de l'univers (GET /api/pack), lu une fois. */
export function lirePack() {
  attente ??= api("GET", "/api/pack").then(r => (P = r.pack || null), () => { attente = null; return P; });
  return attente;
}
/** À appeler quand le pack change (import, retrait). */
export function oublierPack() { P = null; attente = null; }

/** La valeur d'une clé du pack dans une table (« constructor » est une clé permise). */
export const propre = (t, k) => (t && Object.hasOwn(t, k) ? t[k] : undefined);
export const court = x => x?.abrege || x?.nom || x?.cle || "";

const enMajuscules = c => String(c ?? "").replace(/_/g, " ").toUpperCase();

/** Le nom en clair d'une cible (« carac.x », « v.x », « ressource.x.max »…), comme le serveur. */
export function nomCible(c, p = P) {
  c = String(c ?? "");
  if (c === "arme.attaque") return "ATK de l'arme";
  if (c === "arme.degats") return "DM de l'arme";
  if (c === "degats") return "DM";
  const i = c.indexOf("."), genre = i < 0 ? "" : c.slice(0, i), reste = i < 0 ? c : c.slice(i + 1);
  const max = reste.endsWith(".max"), k = max ? reste.slice(0, -4) : reste;
  const liste = { carac: p?.caracteristiques, mod: p?.caracteristiques, "": p?.ressources, ressource: p?.ressources,
    v: p?.derivees, comp: p?.competences, champ: p?.champs, groupe: p?.groupes, attaque: p?.attaques, degats: p?.attaques }[genre];
  const x = liste?.find(y => y.cle === k);
  const nom = x ? court(x) : enMajuscules(k);
  if (genre === "degats") return "DM " + nom.toLowerCase();
  return max ? nom + " max" : nom;
}

/** La valeur dérivée qui fait le bonus d'un type d'attaque (« v.x » ; null : autre formule). */
export function deriveeAttaque(type, p = P) {
  const b = p?.attaques?.find(a => a.cle === type)?.bonus?.trim() || "";
  return /^v\.[a-z0-9_]+$/.test(b) ? b : null;
}

/**
 * Ce qu'un bonus peut changer : [[cible, nom]]. effet : avec les DM et l'arme choisie (effets
 * temporaires), les caractéristiques en tête ; fixe : sans caractéristiques.
 */
export function cibles({ effet = false, fixe = false } = {}, p = P) {
  if (!p) return [];
  const caracs = fixe ? [] : (p.caracteristiques || []).map(c => "carac." + c.cle);
  const attaques = new Set((p.attaques || []).map(a => deriveeAttaque(a.cle, p)));
  const derivees = (p.derivees || []).map(d => "v." + d.cle);
  const l = [
    ...derivees.filter(d => !attaques.has(d)),
    ...(p.ressources || []).map(r => `ressource.${r.cle}.max`),
    ...(p.champs || []).filter(c => c.genre === "nombre").map(c => "champ." + c.cle),
    ...(p.groupes || []).map(g => "groupe." + g.cle),
    ...derivees.filter(d => attaques.has(d)),
    ...(p.competences || []).map(c => "comp." + c.cle),
  ];
  const degats = effet && p.attaques?.length ? ["degats", ...p.attaques.map(a => "degats." + a.cle), "arme.attaque", "arme.degats"] : [];
  const noms = { "arme.attaque": "ATK de l'arme choisie", "arme.degats": "DM de l'arme choisie", degats: "DM (toutes)" };
  return (effet ? [...caracs, ...l, ...degats] : [...l, ...caracs]).map(c => [c, noms[c] || nomCible(c, p)]);
}

/** Les caractéristiques d'un monstre : [[clé, nom]], celles du pack puis celles qu'il porte en plus. */
export function caracsMonstre(table, p = P) {
  const l = (p?.caracteristiques || []).map(c => [c.cle, court(c)]);
  for (const k of Object.keys(table || {})) if (!l.some(([x]) => x === k)) l.push([k, enMajuscules(k)]);
  return l;
}
