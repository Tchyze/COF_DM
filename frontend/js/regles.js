// Le pack système de l'univers tel que les écrans le lisent : noms, ordre et cibles des valeurs de la
// feuille. Aucune valeur du jeu n'est écrite ici. Un pack est une donnée non sûre : ses noms passent
// par esc() à l'affichage, et ses tables par clé se lisent avec propre().
import { api } from "./ui.js";

let P = null, G = null, M = [], attente = null;

/** Le pack déjà lu (null : pas lu, ou pas de pack). */
export const packLu = () => P;
/** Des règles reçues avec une feuille ou GET /api/pack : les noms s'en servent. */
export function poserRegles(p, combat) { if (p) P = p; if (combat) G = combat; }
/** Les règles du combat telles que GET /api/pack les donne (null : pas lues). */
export const reglesCombat = () => G;
/** Le pack de l'univers (GET /api/pack), lu une fois. */
export function lirePack() {
  attente ??= api("GET", "/api/pack").then(r => { G = r.combat || null; poserMonnaies(r.monnaies); return (P = r.pack || null); }, () => { attente = null; return P; });
  return attente;
}
/** À appeler quand le pack change (import, retrait). */
export function oublierPack() { P = null; G = null; M = []; attente = null; }

/** La valeur d'une clé du pack dans une table (« constructor » est une clé permise). */
export const propre = (t, k) => (t && Object.hasOwn(t, k) ? t[k] : undefined);
export const court = x => x?.abrege || x?.nom || x?.cle || "";

// ---------------------------------------------------------------- monnaies
// Celles en vigueur ([{cle, nom, abrege?, vaut}], dans l'ordre du pack), telles que le serveur les donne
// avec le pack, la feuille et le pot : aucune n'est écrite ici.

/** Des monnaies reçues avec une réponse de l'API. */
export function poserMonnaies(l) { if (Array.isArray(l) && l.length) M = l; }
export const monnaiesEnVigueur = () => M;
/** Relues (GET /api/pack) à chaque appel : un pack changé se voit sans recharger la page. */
export const lireMonnaies = () => api("GET", "/api/pack").then(r => { poserMonnaies(r.monnaies); return M; }, () => M);
/** Une table de pièces en une ligne : les montants suivis de leur abréviation ("" sans pièce). Un montant d'une monnaie que le
 *  pack n'a pas (le MJ seul le reçoit) se montre sous sa clé. */
export function textePieces(p, l = M) {
  const connues = l.filter(m => propre(p, m.cle)).map(m => `${p[m.cle]} ${court(m)}`);
  const autres = Object.keys(p || {}).filter(k => p[k] && !l.some(m => m.cle === k)).map(k => `${p[k]} ${k}${l.length ? " (inconnue du pack)" : ""}`);
  return [...connues, ...autres].join(", ");
}
/** Le total dans la plus petite monnaie ; "" avec une seule monnaie ou sans pièce. */
export function texteTotal(p, l = M) {
  if (l.length < 2) return "";
  const petite = l.reduce((a, b) => (b.vaut < a.vaut ? b : a));
  const total = l.reduce((n, m) => n + (propre(p, m.cle) || 0) * m.vaut, 0) / petite.vaut;
  return total ? `Total : ${Math.floor(total)} ${court(petite)}` : "";
}

// Les mots du pack pour trois champs de la fiche PJ (schéma, état de la page des joueurs).
let T = {};
export function poserTermes(t) { T = t || {}; }
/** Le nom de « origine », « metier » ou « niveau » dans l'univers ; "" : le pack le masque. */
export const terme = k => T[k] ?? { origine: "Peuple", metier: "Profil", niveau: "Niveau" }[k];
const niveauUsuel = () => terme("niveau") === "Niveau";
/** « Niveau 3 » avec le mot du pack ; au milieu d'une phrase, avec son article (« au niveau 3 »). */
export const niveauN = n => `${terme("niveau") || "Niveau"} ${n}`;
export const niveauEn = (n, article = "") => (niveauUsuel() || !terme("niveau") ? `${article}niveau ${n}` : `${article ? ": " : ""}${niveauN(n)}`);
/** « Sylve · Tisseur · niveau 3 », sans ce que le pack masque. */
export const identitePJ = p => [terme("origine") && p.peuple, terme("metier") && p.profil, terme("niveau") && p.niveau ? niveauEn(p.niveau) : ""].filter(Boolean);

const enMajuscules = c => String(c ?? "").replace(/_/g, " ").toUpperCase();

// Les types de dégâts et les modes (résistances, vulnérabilités) du pack : [] quand il n'en a pas.
export const typesDegats = (p = P) => p?.combat?.types_degats || G?.types_degats || [];
export const modesDegats = (p = P) => p?.combat?.modes_degats || G?.modes_degats || [];
export const nomType = (k, p = P) => typesDegats(p).find(x => x.cle === k)?.nom || `${k} (inconnu)`;
export const nomMode = (k, p = P) => modesDegats(p).find(x => x.cle === k)?.nom || `${k} (inconnu)`;
/** La cible d'un bonus qui donne une résistance : « resiste.<type>.<mode> ». */
export const estResistance = c => String(c ?? "").startsWith("resiste.");
/** Ce qui suit le nom d'une cible : « +2 » ; une résistance n'a pas de signe, et rien à 0. */
export const montantBonus = (cible, n) => (estResistance(cible) ? (n ? ` ${n}` : "") : ` ${n >= 0 ? "+" : "−"}${Math.abs(n)}`);

/** Le nom en clair d'une cible (« carac.x », « v.x », « ressource.x.max »…), comme le serveur. */
export function nomCible(c, p = P) {
  c = String(c ?? "");
  if (c === "arme.attaque") return "ATK de l'arme";
  if (c === "arme.degats") return "DM de l'arme";
  if (c === "degats") return "DM";
  if (c.startsWith("monnaie.")) return `monnaie « ${c.slice(8)} »`;
  if (estResistance(c)) { const [, t, m] = c.split("."); return `${nomMode(m, p)} (${nomType(t, p)})`; }
  if (c.startsWith("type_degats.")) return "type de dégâts " + enMajuscules(c.slice(12));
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
  const resistances = typesDegats(p).flatMap(t => modesDegats(p).map(m => `resiste.${t.cle}.${m.cle}`));
  return [...(effet ? [...caracs, ...l, ...degats] : [...l, ...caracs]), ...resistances].map(c => [c, noms[c] || nomCible(c, p)]);
}

const nue = k => k.slice(k.indexOf(".") + 1);

/**
 * Les caractéristiques d'un monstre ou d'un combattant : [[clé, nom, valeur lue]], celles du pack puis
 * celles qu'il porte en plus. La valeur se lit dans « valeurs » (« mod.x », ou « carac.x » sans
 * modificateur).
 */
export function caracsMonstre(valeurs) {
  const l = (G?.caracs || []).map(c => [nue(c.cle), c.nom, c.cle]);
  for (const k of Object.keys(valeurs || {})) if (k.startsWith("mod.") && !l.some(([x]) => x === nue(k))) l.push([nue(k), enMajuscules(nue(k)), k]);
  return l;
}

/** Les autres chiffres d'un monstre que lit le combat (défense, initiative, réduction…) : [{cle, nom}]. */
export function chiffresMonstre() {
  const caracs = new Set((G?.caracs || []).map(c => c.cle));
  const l = (G?.valeurs || []).filter(v => !caracs.has(v.cle));
  return [...l.filter(v => v.cle !== G.initiative), ...l.filter(v => v.cle === G.initiative)];
}
/** Ces chiffres et la vie, à montrer : [[nom, valeur]] ; un champ nul (pas de réduction) est tu. */
export function profilMonstre(m) {
  const l = chiffresMonstre().map(v => [v.nom, propre(m.valeurs, v.cle) ?? 0, v.cle]).filter(([, n, k]) => n || !k.startsWith("champ."));
  l.splice(Math.min(1, l.length), 0, [G?.vie?.nom || "PV", m.pv ?? 0, ""]);
  return l;
}
/** Les jauges d'un monstre que suit le combat, en clair : « Élan 2 / 5 » ; "" : aucune. */
export const texteJauges = m => (G?.ressources || []).filter(r => propre(m.ressources, r.cle)).map(r => `${r.nom} ${m.ressources[r.cle].actuel} / ${m.ressources[r.cle].max}`).join(", ");
/** Le nom d'un type d'attaque du pack. */
export const nomAttaque = t => G?.attaques?.find(a => a.cle === t)?.nom || t || "?";
