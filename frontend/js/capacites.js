// Capacités des voies : leurs effets en clair (bonus, action en combat, utilisations), pour la
// bulle de la feuille et l'arbre des voies de la page des joueurs.
import { packLu, nomCible, montantBonus } from "./regles.js";
import { texteDm } from "./degats.js";
import { texteZone } from "./zone.js";

/** Un nom sans accents ni majuscules, pour rapprocher deux écritures d'une voie. */
export const cle = s => (s || "").toLowerCase().normalize("NFD").replace(/[̀-ͯ]/g, "").replace(/[\s'’,-]+/g, " ").trim();

/**
 * La voie de la bibliothèque que désigne une voie de feuille, comme le serveur : même ref quand
 * les deux en ont une, sinon même nom (undefined : voie libre).
 */
export const voieLiee = (ref, v) => (ref?.voies || []).find(x => (v.ref && x.ref ? x.ref === v.ref : cle(x.nom) === cle(v.nom)));

const signe = n => (n >= 0 ? "+" : "−") + Math.abs(n);
const GENRES = { sort: "Sort", attaque: "Attaque spéciale", soin: "Soin", etat: "État", autre: "Action" };

/** « par combat », « par jour », « par nuit de repos »… ; repos : ceux des règles de la feuille. */
export function libellePar(par, repos = []) {
  if (par === "combat") return "par combat";
  if (par === "jour") return "par jour";
  if (par === "main") return "à remettre à zéro à la main";
  const c = par.slice(6);
  return `par ${(repos.find(x => x.cle === c)?.nom || c).toLowerCase()}`;
}

/** Les effets d'une capacité, une ligne par effet. */
export function lignesEffets(c, repos = []) {
  const lignes = [];
  for (const b of c.bonus || []) lignes.push(b.formule != null ? `${nomCible(b.cible)} ${b.formule}` : `${nomCible(b.cible)}${montantBonus(b.cible, b.valeur)}${b.par_rang ? " × rang" : ""}${b.niveau ? " + niveau" : ""}${b.carac ? ` + mod. ${nomCible("carac." + b.carac)}` : ""}`);
  if (c.action) {
    const a = c.action;
    lignes.push([GENRES[a.genre] || a.genre, ...Object.entries(a.cout || {}).map(([k, n]) => n && `${n} ${nomCible(k)}`), a.attaque && `attaque ${(packLu()?.attaques?.find(x => x.cle === a.attaque)?.nom || a.attaque).toLowerCase()}${a.bonus ? ` ${signe(a.bonus)}` : ""}`,
      (a.degats || a.parts?.length) && `DM ${texteDm(a.degats, a)}`, a.soin && `soigne ${a.soin}`, a.etat && `état : ${a.etat}`, a.zone && texteZone(a.zone)].filter(Boolean).join(" · "));
  }
  if (c.utilisations) lignes.push(`${c.utilisations.fois} fois ${libellePar(c.utilisations.par, repos)}`);
  if (c.limitee) lignes.push("Action limitée");
  return lignes;
}
