// L'import des fichiers d'un jeu (règles, bestiaire, extras) : un essai qui n'écrit rien, un aperçu où le MJ
// choisit ce qu'il garde, puis l'import. Sert à « Paramètres → Bestiaire et règles ».
import { $, $$, esc, api, lien, dialogue } from "./ui.js";
import { boutonIA, brancherIA } from "./pack-recu.js";
import { blocControle, brancherControle } from "./controle.js";

const VUES = 20;     // lignes montrées dans une longue liste
const CHOIX = 100;   // éléments modifiés proposés un par un

export const pluriel = (n, un, des = un + "s") => `${n} ${n > 1 ? des : un}`;

/** « 12 voies, 3 profils » : les éléments par type, avec les noms que le pack leur donne. */
export function compte(total, types) {
  return Object.entries(total || {}).map(([cle, n]) => {
    const t = types.find(x => x.cle === cle);
    const nom = (n > 1 && t?.pluriel) || t?.nom || cle;
    return n > 1 && !t?.pluriel ? `${esc(nom.toLowerCase())} : ${n}` : `${n} ${esc(nom.toLowerCase())}`;
  }).join(", ");
}

/** Une liste tronquée, avec le compte de ce qui n'est pas montré. lignes : du HTML. */
const liste = lignes => `<ul>${lignes.slice(0, VUES).map(l => `<li>${l}</li>`).join("")}</ul>${
  lignes.length > VUES ? `<p class="hint">… et ${lignes.length - VUES} de plus (${lignes.length} en tout).</p>` : ""}`;

const repli = (titre, lignes, ouvert = false) => lignes.length ? `<details${ouvert ? " open" : ""}><summary>${titre}</summary>${liste(lignes)}</details>` : "";

/** Ce que les fichiers choisis portent : une ligne par sorte reconnue. */
const sortesLues = sortes => sortes.map(s => {
  const contenu = [s.sorte === "bestiaire" ? pluriel(s.monstres || 0, "monstre") : "",
    s.elements ? pluriel(s.elements, "élément") : "", s.equipement ? pluriel(s.equipement, "objet") : "",
    s.exemples ? pluriel(s.exemples, "exemple de contrôle", "exemples de contrôle") : "",
    s.a_la_main ? pluriel(s.a_la_main, "règle à jouer à la main", "règles à jouer à la main") : ""].filter(Boolean).join(", ");
  const nom = s.sorte === "regles" ? "Règles" : s.sorte === "bestiaire" ? "Bestiaire" : `Extra « ${esc(s.nom || s.extra)} »`;
  return `<li><b>${nom}</b>${contenu ? ` : ${contenu}` : ""}${s.fichiers > 1 ? ` <span class="hint">(en ${s.fichiers} morceaux)</span>` : ""}</li>`;
}).join("");

function comptes(b, monstres) {
  const de = x => [pluriel(x.nouveaux ?? x.crees, "ajouté"), `${x.mis_a_jour} mis à jour`, pluriel(x.identiques, "identique"),
    pluriel(x.gardes.length, "gardé"), ...(x.remplaces ? [pluriel(x.remplaces, "remplacé")] : [])].join(", ");
  const q = b?.equipement;
  return (b && (b.elements || b.gardes.length) ? `<p><b>Éléments</b> : ${de(b)}.</p>` : "") +
    (q?.recus || q?.absents?.length ? `<p><b>Équipement</b> : ${[pluriel(q.nouveaux, "ajouté"), `${q.mis_a_jour} mis à jour`, pluriel(q.identiques, "identique")].join(", ")}.</p>` : "") +
    (monstres ? `<p><b>Bestiaire</b> : ${de(monstres)}.</p>` : "");
}

/** Ce qui mérite d'être corrigé, pour « Copier pour l'IA ». */
function aCorriger(d) {
  return [
    ...(d.bilan?.problemes || []),
    ...(d.manque || []).map(m => m.texte),
    ...(d.rejets || []).map(x => `Monstre « ${x.nom || "sans nom"} » (ligne ${x.ligne}) : ${x.motif}`),
  ].map(message => ({ message }));
}

/** Les objets du catalogue que les fichiers n'ont plus : ils restent. */
const objetsAbsents = d => {
  const l = d.bilan?.equipement?.absents || [];
  return repli(`${pluriel(l.length, "objet absent", "objets absents")} du fichier, gardé${l.length > 1 ? "s" : ""} dans le catalogue`, l.map(esc));
};

const soucis = d => {
  const b = d.bilan;
  return (d.avertissements?.length ? `<div class="alerte">${liste(d.avertissements.map(esc))}</div>` : "") +
    repli(pluriel(d.rejets?.length || 0, "monstre refusé, le reste entre", "monstres refusés, le reste entre"),
      (d.rejets || []).map(x => `ligne ${esc(x.ligne)} ${esc(x.nom || "")} : ${esc(x.motif)}`), true) +
    repli(`${pluriel(b?.problemes?.length || 0, "problème")} de liens`, (b?.problemes || []).map(esc), true) +
    repli(`Il manque à ce jeu (${d.manque?.length || 0})`, (d.manque || []).map(m => esc(m.texte)), true);
};

/** Affiche dans box le résultat d'un import (ou d'une reprise). morceaux : les sortes venues en plusieurs
 *  fichiers donnent le lien du fichier unique. */
export function montrerResultat(box, d, types) {
  const aVoir = aCorriger(d), b = d.bilan;
  const reunis = (d.sortes || []).filter(s => s.fichiers > 1).map(s => {
    const [url, nom] = s.sorte === "regles" ? ["regles", "les règles"] : s.sorte === "bestiaire" ? ["bestiaire", "le bestiaire"]
      : [`extras/${encodeURIComponent(s.extra)}`, `l'extra « ${esc(s.nom || s.extra)} »`];
    return `<a href="${esc(lien(`/api/pack/export/${url}`))}" download><button type="button">⬇ Enregistrer ${nom}</button></a>`;
  });
  const total = Object.keys(d.total || {}).length ? `<p>Le jeu compte maintenant : ${compte(d.total, types)}.</p>` : "";
  box.hidden = false;
  box.innerHTML = `<p><b>Import terminé</b>${d.titre || d.cle ? ` : « ${esc(d.titre || d.cle)} » (système « ${esc(d.cle)} »)` : ""}.</p>
    ${comptes(b, d.monstres)}${total}${blocControle(d.controle)}${objetsAbsents(d)}${soucis(d)}
    ${reunis.length ? `<p>Vos morceaux ne font plus qu'un : enregistrez le fichier complet.</p><div class="ligne">${reunis.join("")}</div>` : ""}
    ${aVoir.length ? boutonIA() : ""}`;
  if (aVoir.length) brancherIA(box, aVoir, true);
  brancherControle(box, d.controle);
}

/** Dialogue d'un changement qui demande confirmation ; true si le MJ confirme. */
export function confirmer(message, suite = "", casse = []) {
  return new Promise(repondre => {
    const { voile, fermer } = dialogue("Confirmer", `<p>${esc(message)}</p>${casse.length ? `<div class="alerte jeu-casse">${liste(casse.map(esc))}</div>` : ""}${suite ? `<p>${esc(suite)}</p>` : ""}
      <div class="ligne"><button type="button" class="danger" data-oui>Confirmer</button><button type="button" data-non>Annuler</button></div>`, { piege: true, bloque: true });
    const clore = v => { fermer(); repondre(v); };
    $("[data-oui]", voile).onclick = () => clore(true);
    $("[data-non]", voile).onclick = () => clore(false);
    voile.addEventListener("keydown", e => { if (e.key === "Escape") clore(false); });
    $("[data-non]", voile).focus();
  });
}

/** api(), qui demande au MJ de confirmer un 409 « confirmer » puis recommence ; null s'il renonce. */
export async function avecConfirmation(methode, url, corps, suite) {
  try { return await api(methode, url, corps); }
  catch (e) {
    if (e.status !== 409 || !e.data?.confirmer) throw e;
    if (!await confirmer(e.message, suite, e.data.casse || [])) return null;
    return api(methode, url + (url.includes("?") ? "&" : "?") + "confirmer=1", corps);
  }
}

/** L'aperçu de l'essai ; rend les « remplacer » choisis, ou null si le MJ renonce. */
function apercu(d, types, extras) {
  const b = d.bilan, m = d.monstres;
  const nomType = cle => (types.find(t => t.cle === cle)?.nom || cle || "").toLowerCase();
  const nomExtra = cle => d.sortes.find(s => s.extra === cle)?.nom || extras.find(x => x.cle === cle)?.nom || cle;
  const gardes = [
    ...(b?.gardes || []).map(x => ({ cle: `parcours:${x.id}`, x, genre: nomType(x.genre) })),
    ...(m?.gardes || []).map(x => ({ cle: `monstres:${x.id}`, x, genre: "monstre" })),
  ];
  const nomme = x => `${esc(x.nom)}${x.genre ? ` <span class="hint">(${esc(nomType(x.genre))})</span>` : ""}`;
  const absents = [...(b?.absents || []), ...(m?.absents || [])].map(nomme);
  const ailleurs = (b?.ailleurs || []).map(x => `${nomme(x)} : ${x.extra ? `déjà apporté par l'extra « ${esc(nomExtra(x.extra))} »` : "déjà apporté par les règles ou par vous"}`);
  const danger = d.a_confirmer?.length > 0, aVoir = aCorriger(d);
  const choix = gardes.length ? `<fieldset class="jeu-gardes"><legend>Ce que vous avez modifié (${gardes.length})</legend>
      <label class="t-coche"><input type="radio" name="jeu-tout" value="garder" checked> <span><b>Garder ma version</b></span></label>
      <label class="t-coche"><input type="radio" name="jeu-tout" value="prendre"> <span><b>Prendre celle du fichier</b></span></label>
      <p class="hint" data-pris role="status"></p>
      <details${gardes.length > 5 ? "" : " open"}><summary>Choisir un par un (cochez pour prendre celle du fichier)</summary>
        <div class="jeu-unparun">${gardes.slice(0, CHOIX).map(g => `<label class="t-coche"><input type="checkbox" value="${esc(g.cle)}"> <span>${esc(g.x.nom)}
          <small>${esc(g.genre)}${g.x.incertain ? ", peut-être modifié" : ""}</small></span></label>`).join("")}</div>
        ${gardes.length > CHOIX ? `<p class="hint">Les ${CHOIX} premiers sur ${gardes.length}. Les autres suivent le choix du dessus.</p>` : ""}</details></fieldset>` : "";
  return new Promise(repondre => {
    const { voile, fermer } = dialogue("Aperçu de l'import", `<p class="hint">Rien n'est encore écrit.${d.titre || d.cle ? ` Jeu : « ${esc(d.titre || d.cle)} » (système « ${esc(d.cle)} »).` : ""}</p>
      <ul class="jeu-sortes">${sortesLues(d.sortes)}</ul>
      ${danger ? `<div class="alerte jeu-casse" role="alert"><b>À lire avant d'importer</b>${liste(d.a_confirmer.map(esc))}${d.casse?.length ? `<b>Ce qui resterait sans effet :</b>${liste(d.casse.map(esc))}` : ""}</div>` : ""}
      ${comptes(b, m)}${blocControle(d.controle)}${choix}
      ${repli(`Absents du fichier, gardés dans votre univers (${absents.length})`, absents)}${objetsAbsents(d)}
      ${repli(`Déjà là d'ailleurs, laissés tels quels (${ailleurs.length})`, ailleurs)}
      ${soucis(d)}
      ${aVoir.length ? boutonIA() : ""}
      <div class="ligne jeu-pied"><button type="button" class="${danger ? "danger" : "primary"}" data-oui>${danger ? "Importer quand même" : "Importer"}</button><button type="button" data-non>Annuler</button></div>`,
    { piege: true, bloque: true, classe: "boite-jeu" });
    if (aVoir.length) brancherIA(voile, aVoir, true);
    brancherControle(voile, d.controle);
    const pris = new Set();
    const cases = $$(".jeu-unparun input", voile), tout = $$("[name=jeu-tout]", voile);
    const dire = () => {
      cases.forEach(c => { c.checked = pris.has(c.value); });
      tout.forEach(r => { r.checked = r.value === "garder" ? !pris.size : pris.size === gardes.length; });
      const s = $("[data-pris]", voile);
      if (s) s.textContent = pris.size ? `${pris.size} sur ${gardes.length} : la version du fichier remplacera la vôtre.` : "Vos versions sont gardées.";
    };
    tout.forEach(r => { r.onchange = () => { pris.clear(); if (r.value === "prendre") gardes.forEach(g => pris.add(g.cle)); dire(); }; });
    cases.forEach(c => { c.onchange = () => { if (c.checked) pris.add(c.value); else pris.delete(c.value); dire(); }; });
    dire();
    const clore = v => { fermer(); repondre(v); };
    $("[data-oui]", voile).onclick = () => clore([...pris]);
    $("[data-non]", voile).onclick = () => clore(null);
    voile.addEventListener("keydown", e => { if (e.key === "Escape") clore(null); });
    $(danger ? "[data-non]" : "[data-oui]", voile).focus({ preventScroll: true });
    $(".boite-corps", voile).scrollTop = 0;
  });
}

/** Importe les fichiers lus (lireFichiers) : essai, aperçu, puis import. null si le MJ renonce ; un refus du
 *  serveur est levé tel quel. types, extras : ceux du jeu installé, pour nommer ce que le bilan cite. */
export async function importerJeu(fichiers, { etiquette = "", types = [], extras = [] } = {}) {
  const url = "/api/pack/import" + (etiquette ? `?etiquette=${encodeURIComponent(etiquette)}` : "");
  const essai = await api("POST", url + (etiquette ? "&" : "?") + "essai=1", { fichiers });
  const remplacer = await apercu(essai, types, extras);
  if (!remplacer) return null;
  const corps = remplacer.length ? { fichiers, remplacer } : { fichiers }; // « fichiers » d'abord : le serveur le veut
  const confirme = essai.a_confirmer?.length ? (url.includes("?") ? "&" : "?") + "confirmer=1" : "";
  return avecConfirmation("POST", url + confirme, corps);
}
