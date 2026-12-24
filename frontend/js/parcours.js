// Les éléments de parcours du pack système (voies, profils, peuples), sous la forme que lisent la
// feuille, la montée de niveau et l'arbre des voies ; les formules des bonus, lues et écrites.
// Seules les formules simples s'éditent case par case ; les autres restent en texte.
import { api } from "./ui.js";
import { poserRegles } from "./regles.js";

/** « [k | k * rang] + niveau + mod.x » → {valeur, par_rang, niveau, carac} ; null si illisible ici. */
export function lireFormule(texte) {
  let reste = String(texte ?? "").trim();
  const x = { valeur: 0, par_rang: false, niveau: false, carac: "" };
  let fixe = 0, parRang = 0, constante = false, premier = true;
  const terme = /^\s*([+-])?\s*(-?\d+\s*\*\s*rang\b|rang\s*\*\s*-?\d+|-?\d+|rang\b|niveau\b|mod\.[a-z0-9_]+)\s*/;
  while (reste) {
    const m = reste.match(terme);
    if (!m || (!premier && !m[1])) return null;
    const signe = m[1] === "-" ? -1 : 1, t = m[2];
    if (t.includes("*")) { parRang += signe * +t.match(/-?\d+/)[0]; x.par_rang = true; }
    else if (t === "rang") { parRang += signe; x.par_rang = true; }
    else if (t === "niveau") { if (signe < 0 || x.niveau) return null; x.niveau = true; }
    else if (t.startsWith("mod.")) { if (signe < 0 || x.carac) return null; x.carac = t.slice(4); }
    else { fixe += signe * +t; constante = true; }
    reste = reste.slice(m[0].length);
    premier = false;
  }
  if (premier || (x.par_rang && constante)) return null;
  x.valeur = x.par_rang ? parRang : fixe;
  return x;
}

export function ecrireFormule({ valeur = 0, par_rang, niveau, carac }) {
  const t = [];
  if (par_rang) t.push(`${valeur} * rang`);
  else if (valeur) t.push(String(valeur));
  if (niveau) t.push("niveau");
  if (carac) t.push("mod." + carac);
  return t.join(" + ") || "0";
}

/** Un bonus du pack ({cible, valeur: formule}) en cases ; formule : illisible, gardée telle quelle. */
const bonusAncien = b => {
  const x = lireFormule(b.valeur);
  return x ? { cible: b.cible, ...x } : { cible: b.cible, formule: b.valeur };
};
export const bonusAnciens = liste => (liste || []).map(bonusAncien);

export function effetAncien(e) {
  if (!e) return undefined;
  return { ...e, bonus: e.bonus ? bonusAnciens(e.bonus) : undefined };
}

export function effetPack(e) {
  if (!e) return undefined;
  const bonus = (e.bonus || []).map(b => ({ cible: b.cible, valeur: b.formule ?? ecrireFormule(b) }));
  return { ...e, bonus: bonus.length ? bonus : undefined };
}

/** La cible d'un lien « type:référence ». */
export const cibleLien = l => l.slice(l.indexOf(":") + 1);

function capacite(r, etats) {
  const a = r.action;
  return {
    nom: r.nom || "", texte: r.texte || "", limitee: !!r.limitee, sort: !!r.sort,
    bonus: r.bonus ? bonusAnciens(r.bonus) : undefined,
    action: a && { genre: a.genre, cout: a.cout, attaque: a.attaque, bonus: a.bonus, degats: a.degats, type_degats: a.type_degats, parts: a.parts, soin: a.soin,
      etat: a.etat && (etats.find(e => e.cle === a.etat)?.nom || a.etat.replace(/_/g, " ")), zone: a.zone },
    utilisations: r.utilisations,
    effet: effetAncien(r.effet),
  };
}

/**
 * La bibliothèque de l'univers : {voies, profils, peuples}. pj : le PJ dont un joueur lit les voies,
 * le profil et le peuple (le MJ reçoit tout).
 */
export async function lireParcours(pj) {
  const [d, p] = await Promise.all([api("GET", `/api/pack/parcours${pj ? `?pj=${pj}` : ""}`), api("GET", "/api/pack").catch(() => ({}))]);
  poserRegles(p.pack);
  const champ = Object.fromEntries(d.types.map(t => [t.cle, t.champ_pj || ""]));
  // un joueur reçoit les noms des états à part, le MJ les lit dans le pack
  const etats = p.etats || p.pack?.combat?.etats || [];
  const de = c => d.elements.filter(e => champ[e.type] === c);
  return {
    voies: de("").map(e => ({ id: e.id, ref: e.ref || "", nom: e.nom, type: e.type, etiquette: e.etiquette, description: e.description || "",
      rangs: (e.rangs || []).map(r => capacite(r, etats)) })),
    profils: de("metier").map(e => ({ id: e.id, nom: e.nom, champs: e.champs || {}, description: e.description || "", infos: e.infos || [],
      voies: (e.liens || []).map(cibleLien) })),
    peuples: de("origine").map(e => ({ id: e.id, nom: e.nom, description: e.description || "", infos: e.infos || [], voies: (e.liens || []).map(cibleLien) })),
  };
}
