// Aperçu des liens : une mini-fiche au survol d'un lien [[Nom]] (ou d'un lien vers une fiche), dans
// l'interface du MJ et de l'auditeur. À la souris, elle s'ouvre après un court survol et le clic suit
// le lien ; au toucher, le premier appui sur un [[Nom]] ouvre la mini-fiche (en bas de l'écran sur un
// téléphone) avec « Ouvrir la fiche », un second appui sur le même lien le suit. Échap, un appui
// ailleurs ou un changement de page la ferment.
// La mini-fiche montre les champs réservés au MJ : ce module n'est jamais chargé par les pages des
// joueurs, de l'afficheur ni de l'administrateur (TestApercuHorsPagesJoueurs). Rien côté serveur :
// GET /api/resoudre et GET /api/entites/{id}, refusées aux joueurs.
import { $, esc, api } from "./ui.js";
import { typeDe, champDe, vignette, badgeType, valeurCourte } from "./schema.js";
import { inline, resolveur, cle } from "./md.js";
import { visibleSi, nomAdapte } from "./fin.js";
import { COURTS, RESUMES } from "./views/fiche.js";

const DELAI_OUVERTURE = 350; // survol avant d'ouvrir (ms)
const DELAI_SUIVANT = 120;   // une mini-fiche est déjà ouverte : on passe plus vite à la suivante
const DELAI_FERMETURE = 220; // le temps d'aller du lien à la mini-fiche
const MAX_CHAMPS = 6, MAX_MJ = 3, MAX_MJ_LONGS = 2;
const CIBLES = "a.wl:not(.mort), a.lien-fiche[data-id]";
const FEUILLE = "(max-width: 600px)";

// ---------------------------------------------------------------- lecture des fiches (cache)
const fiches = new Map(); // id → Promise<fiche | null>
const noms = new Map();   // clé du nom → Promise<id | 0>

/** Oublie les fiches lues (une fiche a pu changer). */
export function viderApercus() { fiches.clear(); noms.clear(); }

/** L'identifiant de la fiche visée par le lien a (0 : aucune). */
function idDuLien(a) {
  if (a.dataset.id) return Promise.resolve(+a.dataset.id || 0);
  const m = /^#\/f\/(\d+)$/.exec(a.getAttribute("href") || "");
  if (m) return Promise.resolve(+m[1]);
  const nom = a.dataset.nom;
  if (!nom) return Promise.resolve(0);
  const k = cle(nom);
  if (!noms.has(k)) {
    noms.set(k, api("GET", "/api/resoudre?nom=" + encodeURIComponent(nom))
      .then(r => +r.id || 0, () => { noms.delete(k); return 0; }));
  }
  return noms.get(k);
}

/** La fiche visée par le lien a, ou null. */
async function ficheDuLien(a) {
  const id = await idDuLien(a);
  if (!id) return null;
  if (!fiches.has(id)) fiches.set(id, api("GET", "/api/entites/" + id).catch(() => { fiches.delete(id); return null; }));
  return fiches.get(id);
}

// ---------------------------------------------------------------- contenu
const reserveMJ = c => c.groupe === "MJ" || !!c.secret;
const rempli = v => v != null && v !== "" && !(Array.isArray(v) && !v.length);
// la phrase de présentation : celle de la fiche, sinon l'accroche ou l'objectif (quête) ; jamais un champ du MJ
const PRESENTATIONS = [...RESUMES, "accroche", "objectif"];

/** Le HTML de la mini-fiche de f (fiche complète de GET /api/entites/{id}). Tout texte est échappé. */
export function contenuApercu(f) {
  const t = typeDe(f.type);
  const data = f.data || {};
  const refs = f.refs || {};
  const statut = data.statut;
  // le statut va dans l'en-tête, sauf s'il est réservé au MJ (il reste alors dans son encadré)
  const chStatut = champDe(f.type, "statut");
  const statutTete = rempli(statut) && chStatut && !reserveMJ(chStatut);
  const presentation = PRESENTATIONS.map(k => champDe(f.type, k)).find(c => c && !reserveMJ(c) && rempli(data[c.cle]));
  const resume = presentation ? data[presentation.cle] : "";
  const champs = (t?.champs || []).filter(c => COURTS.has(c.genre) && !c.masque && (!c.auto || c.genre === "refs")
    && !RESUMES.includes(c.cle) && c !== presentation && !(statutTete && c.cle === "statut") && rempli(data[c.cle]) && visibleSi(c, data));
  const publics = champs.filter(c => !reserveMJ(c)).slice(0, MAX_CHAMPS);
  const reserves = champs.filter(reserveMJ).slice(0, MAX_MJ);
  // les textes du MJ (secrets, notes) : leur premier paragraphe, dans l'encadré du MJ
  const longsMJ = (t?.champs || []).filter(c => c.genre === "long" && reserveMJ(c) && rempli(data[c.cle]) && visibleSi(c, data)).slice(0, MAX_MJ_LONGS);
  const res = resolveur(f.mentions);
  const ligne = c => `<div><dt>${esc(c.si ? nomAdapte(c.nom, statut) : c.nom)}</dt><dd>${f.dates?.[c.cle] ? esc(f.dates[c.cle]) : valeurCourte(f.type, c.cle, data[c.cle], refs)}</dd></div>`;
  const texte = resume ? premierParagraphe(resume) : "";
  return `<div class="apercu-tete">${vignette(f, 54)}<div class="apercu-titre">
      <div class="ligne">${badgeType(f.type)}${statutTete ? `<span class="badge">${valeurCourte(f.type, "statut", statut)}</span>` : ""}${f.archive ? `<span class="badge archive">archivée</span>` : ""}</div>
      <b class="apercu-nom">${esc(f.nom)}</b></div></div>
    ${texte ? `<p class="apercu-resume">${inline(texte, res)}</p>` : ""}
    ${publics.length ? `<dl class="apercu-champs">${publics.map(ligne).join("")}</dl>` : ""}
    ${reserves.length || longsMJ.length ? `<div class="apercu-mj"><small>🔒 Réservé au MJ</small>
      ${reserves.length ? `<dl class="apercu-champs">${reserves.map(ligne).join("")}</dl>` : ""}
      ${longsMJ.map(c => `<p class="apercu-texte-mj"><b>${esc(c.nom)}</b> ${inline(premierParagraphe(data[c.cle]), res)}</p>`).join("")}</div>` : ""}`;
}

/** Le premier paragraphe d'un texte, sur une ligne. */
const premierParagraphe = v => String(v).trim().split(/\n\s*\n/)[0].replace(/\s*\n\s*/g, " ");

// ---------------------------------------------------------------- affichage
let boite = null;
let vise = null;     // lien dont la mini-fiche est ouverte ou attendue
let mode = "";       // "survol" (souris) ou "toucher"
let jeton = 0;       // change à chaque ouverture ou fermeture : une réponse arrivée trop tard est jetée
let tOuvrir = 0, tFermer = 0;
let passer = null;   // lien dont le prochain clic suit son cours (« Ouvrir la fiche »)
let pointeur = "mouse";

/** Ferme la mini-fiche. */
export function fermerApercu() {
  clearTimeout(tOuvrir); clearTimeout(tFermer);
  jeton++;
  vise = null; mode = "";
  if (!boite) return;
  boite.hidden = true;
  boite.innerHTML = "";
  boite.classList.remove("feuille", "toucher");
  boite.removeAttribute("role"); boite.removeAttribute("aria-label");
}

async function ouvrir(a, m) {
  clearTimeout(tOuvrir);
  if (m === "toucher") clearTimeout(tFermer); // à la souris, une fermeture programmée (pointeur parti) tient
  vise = a; mode = m;
  const n = ++jeton;
  if (m === "toucher") peindre(a, `<p class="hint">Chargement…</p>`);
  const f = await ficheDuLien(a);
  if (n !== jeton) return; // un autre lien entre-temps, ou fermée
  if (!a.isConnected) { fermerApercu(); return; } // la page a été repeinte : plus de lien où la placer
  if (f) peindre(a, contenuApercu(f), f.nom);
  else if (m === "toucher") peindre(a, `<p class="hint">Aperçu indisponible : « Ouvrir la fiche » suit le lien.</p>`);
  else fermerApercu();
}

function peindre(a, html, nom = "") {
  const toucher = mode === "toucher";
  const feuille = toucher && matchMedia(FEUILLE).matches;
  boite.innerHTML = html + (toucher ? `<div class="apercu-actions"><button type="button" class="primary petit" data-ouvrir>Ouvrir la fiche</button><button type="button" class="ghost petit" data-fermer aria-label="Fermer l'aperçu">✕</button></div>` : "");
  boite.classList.toggle("toucher", toucher);
  boite.classList.toggle("feuille", feuille);
  boite.setAttribute("role", toucher ? "dialog" : "tooltip");
  if (nom) boite.setAttribute("aria-label", "Aperçu : " + nom); else boite.removeAttribute("aria-label");
  boite.style.left = boite.style.top = "";
  boite.hidden = false;
  if (!feuille) placer(a);
}

/** Sous le lien, au-dessus s'il n'y a pas la place dessous ; toujours dans la fenêtre. */
function placer(a) {
  const r = a.getClientRects()[0] || a.getBoundingClientRect();
  const w = boite.offsetWidth, h = boite.offsetHeight;
  boite.style.left = Math.max(8, Math.min(r.left, innerWidth - w - 8)) + "px";
  const dessous = r.bottom + 6, dessus = r.top - h - 6;
  const top = dessous + h + 8 <= innerHeight || dessus < 8 ? Math.min(dessous, innerHeight - h - 8) : dessus;
  boite.style.top = Math.max(8, top) + "px";
}

/** L'identifiant de la fiche d'un lien #/f/<id> (pas /modifier), pour le tiroir de l'écran du MJ ; sinon 0. */
const idTiroir = a => window.cofOuvrirFiche ? +(/^#\/f\/(\d+)$/.exec(a?.getAttribute("href") || "")?.[1] || 0) : 0;

function suivre(a) {
  fermerApercu();
  if (!a) return;
  if (a.isConnected) { passer = a; a.click(); } // le clic suit son cours : tiroir de l'écran du MJ ou page de la fiche
  else if (idTiroir(a)) window.cofOuvrirFiche(idTiroir(a)); // lien repeint entre-temps : l'écran du MJ reste ouvert
  else location.hash = a.getAttribute("href");
}

/** Branche l'aperçu des liens sur la page (une fois, au démarrage de l'interface du MJ). */
export function initApercu() {
  if (boite) return;
  boite = $("#apercu");
  if (!boite) { boite = document.createElement("div"); boite.id = "apercu"; boite.hidden = true; document.body.append(boite); }
  boite.classList.add("apercu");

  document.addEventListener("pointerdown", e => {
    pointeur = e.pointerType || "mouse";
    // un appui ailleurs ferme ; au toucher, un appui sur un autre lien en ouvre l'aperçu (voir click)
    if (!boite.hidden && !boite.contains(e.target) && !(mode === "toucher" && e.target.closest?.(CIBLES))) fermerApercu();
  }, true);

  document.addEventListener("pointerover", e => {
    if (e.pointerType === "touch" || mode === "toucher") return;
    if (boite.contains(e.target)) { clearTimeout(tFermer); return; }
    const a = e.target.closest?.(CIBLES);
    if (!a) return;
    clearTimeout(tFermer);
    if (a === vise) return;
    clearTimeout(tOuvrir);
    jeton++; // une réponse attendue pour l'ancien lien ne s'affichera pas
    vise = a;
    tOuvrir = setTimeout(() => ouvrir(a, "survol"), boite.hidden ? DELAI_OUVERTURE : DELAI_SUIVANT);
  });

  document.addEventListener("pointerout", e => {
    if (e.pointerType === "touch" || mode === "toucher" || !vise) return;
    if (!boite.contains(e.target) && !vise.contains(e.target)) return;
    const vers = e.relatedTarget;
    if (vers && (boite.contains(vers) || vise.contains(vers))) return;
    if (!boite.contains(e.target)) { clearTimeout(tOuvrir); jeton++; } // pas encore ouverte : elle ne s'ouvrira pas
    if (boite.hidden) { vise = null; return; }
    clearTimeout(tFermer);
    tFermer = setTimeout(fermerApercu, DELAI_FERMETURE);
  });

  // capture : le premier appui sur un [[Nom]] ouvre l'aperçu avant tout autre gestionnaire (tiroir de l'écran du MJ)
  document.addEventListener("click", e => {
    if (boite.contains(e.target)) return;
    const a = e.target.closest?.(CIBLES);
    if (!a) return;
    if (a === passer) { passer = null; return; }
    if ((e.pointerType || pointeur) !== "touch" || !a.matches("a.wl")) { fermerApercu(); return; }
    if (mode === "toucher" && vise === a && !boite.hidden) { fermerApercu(); return; } // second appui : suit le lien
    e.preventDefault(); e.stopPropagation();
    ouvrir(a, "toucher");
  }, true);

  boite.addEventListener("click", e => {
    if (e.target.closest("[data-fermer]")) { fermerApercu(); return; }
    if (e.target.closest("[data-ouvrir]")) { suivre(vise); return; }
    const a = e.target.closest("a");
    if (!a) return;
    // sur l'écran du MJ, une fiche s'ouvre dans son tiroir (comme depuis la fenêtre « Temps en jeu »)
    if (idTiroir(a) && !e.ctrlKey && !e.metaKey && !e.shiftKey) { e.preventDefault(); const id = idTiroir(a); fermerApercu(); window.cofOuvrirFiche(id); return; }
    setTimeout(fermerApercu); // un autre lien : la mini-fiche se ferme une fois suivi
  });

  document.addEventListener("keydown", e => {
    pointeur = "mouse"; // au clavier, Entrée sur un lien le suit
    if (e.key === "Escape" && boite && !boite.hidden) { e.stopPropagation(); fermerApercu(); }
  }, true);
  // la mini-fiche suit le lien : un défilement (hors d'elle) ou un redimensionnement la ferme
  document.addEventListener("scroll", e => { if (mode === "survol" && !boite.contains(e.target)) fermerApercu(); }, true);
  window.addEventListener("resize", () => { if (mode === "survol") fermerApercu(); });
  window.addEventListener("hashchange", () => { fermerApercu(); viderApercus(); });
  window.addEventListener("cof-change", viderApercus);
}
