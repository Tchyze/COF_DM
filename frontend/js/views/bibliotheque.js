// Paramètres → Bestiaire et règles : le pack système de l'univers (règles, profils, peuples, voies)
// et la reprise de la bibliothèque (bestiaire et pack) d'un autre univers.
import { oublierPack } from "../regles.js";
import { chargerSchema } from "../schema.js";
import { $, esc, api, toast, armer, lien, dialogue } from "../ui.js";
import { lireFichiers } from "../pour-ia.js";
import { montrerRefus, boutonIA, brancherIA } from "../pack-recu.js";

/** Lit un fichier JSON choisi par l'utilisateur ; null (avec un message) s'il est illisible. */
async function lireJSON(input) {
  const fichier = input.files[0];
  input.value = "";
  if (!fichier) return null;
  try { return JSON.parse(await fichier.text()); }
  catch { toast("Ce fichier n'est pas un JSON valide.", true); return null; }
}

const bilanMonstres = m => `${m.crees} monstre${m.crees > 1 ? "s" : ""} ajouté${m.crees > 1 ? "s" : ""}, ${m.mis_a_jour} mis à jour${m.rejets.length ? `, ${m.rejets.length} rejeté${m.rejets.length > 1 ? "s" : ""}` : ""}`;

/** Dialogue d'un changement qui demande confirmation ; true si le MJ confirme. */
function confirmer(message, suite = "") {
  return new Promise(repondre => {
    const { voile, fermer } = dialogue("Confirmer", `<p>${esc(message)}</p>${suite ? `<p>${esc(suite)}</p>` : ""}
      <div class="ligne"><button type="button" class="danger" data-oui>Confirmer</button><button type="button" data-non>Annuler</button></div>`, { piege: true, bloque: true });
    const clore = v => { fermer(); repondre(v); };
    $("[data-oui]", voile).onclick = () => clore(true);
    $("[data-non]", voile).onclick = () => clore(false);
    voile.addEventListener("keydown", e => { if (e.key === "Escape") clore(false); });
  });
}

/** api(), qui demande au MJ de confirmer un 409 « confirmer » puis recommence ; null s'il renonce. */
async function avecConfirmation(methode, url, corps, suite) {
  try { return await api(methode, url, corps); }
  catch (e) {
    if (e.status !== 409 || !e.data?.confirmer) throw e;
    if (!await confirmer(e.message, suite)) return null;
    return api(methode, url + (url.includes("?") ? "&" : "?") + "confirmer=1", corps);
  }
}

/** « 12 voies, 3 profils » : les éléments par type, avec les noms que le pack leur donne. */
function compte(total, types) {
  return Object.entries(total || {}).map(([cle, n]) => {
    const t = types.find(x => x.cle === cle);
    const nom = (n > 1 && t?.pluriel) || t?.nom || cle;
    return n > 1 && !t?.pluriel ? `${esc(nom.toLowerCase())} : ${n}` : `${n} ${esc(nom.toLowerCase())}`;
  }).join(", ");
}

const manques = l => l?.length ? `<div class="alerte fp-regles-manquent"><b>Feuille de personnage incomplète</b> : les feuilles de PJ le signalent.<ul>${l.map(m => `<li>${esc(m.texte)}</li>`).join("")}</ul></div>` : "";

/** Un pack rangé que l'import refuserait aujourd'hui (MJ seul : le serveur ne le dit à personne d'autre). */
export const avertissementsPack = l => l?.length ? `<div class="alerte pack-avertis"><b>Votre pack système contient ${l.length > 1 ? `${l.length} formules à corriger` : "une formule à corriger"}</b>.
    Rien ne change pour vos parties : ces formules donnent les mêmes résultats qu'avant. Mais elles lisent une valeur que l'application ne leur donne pas, et ce fichier de pack sera refusé si vous l'importez de nouveau.
    <details><summary>Voir ${l.length > 1 ? "les formules" : "la formule"} et comment ${l.length > 1 ? "les" : "la"} corriger</summary><ul>${l.map(t => `<li style="overflow-wrap:anywhere">${esc(t)}</li>`).join("")}</ul></details></div>` : "";

export async function panneauBibliotheque(box, { peutReprendre }) {
  const lecture = !!window.cofAcces?.lecture_seule;
  const [P, monstres] = await Promise.all([api("GET", "/api/pack"), api("GET", "/api/bestiaire")]);
  const pack = P.pack, listes = P.listes || {}, types = pack?.parcours?.types || [];
  const elements = compte(P.total, types);
  const nbListes = Object.values(listes).reduce((n, l) => n + (l?.length || 0), 0);
  // ce que le pack apporte, partie par partie : il ne crée aucune fiche, on ne le voit qu'ici
  const partie = (presente, nom) => `<li>${presente ? "✔" : "✗"} ${nom}</li>`;
  const etats = P.combat?.etats?.length || 0;
  const parties = `<ul class="acces-etat">
      ${partie(nbListes > 0, `Listes de choix des fiches${nbListes ? ` : ${listes.peuples?.length || 0} peuples, ${listes.profils?.length || 0} profils, ${listes.tailles?.length || 0} tailles, ${listes.categories?.length || 0} catégories` : ""}`)}
      ${partie(!!pack?.creatures?.modeles?.length, `Créateur de monstre`)}
      ${partie(!!(pack?.caracteristiques?.length || pack?.ressources?.length), `Feuille de personnage${pack?.repos?.length ? ` : bornes, ${pack.repos.length} repos` : ""}`)}
      ${partie(!!pack?.rencontre, `Difficulté des rencontres`)}
      ${partie(!!P.combat, `Combat${P.combat ? ` : ${etats} état${etats > 1 ? "s" : ""}` : ""}`)}
    </ul>`;
  let autres = [];
  if (peutReprendre && !lecture) {
    const u = await api("GET", "/api/univers").catch(() => null);
    if (u) autres = [...(u.recents || []), ...(u.autres || [])].filter(x => x.present);
  }
  box.innerHTML = `<h3>Bestiaire et règles</h3>
    <p class="hint">Rangés dans cet univers : <b>${monstres.length}</b> monstre${monstres.length > 1 ? "s" : ""} (<a href="#/bestiaire">bestiaire</a>)${elements ? ` ; ${elements}` : ""}.
      Le contenu des livres n'est pas fourni avec l'application : il s'importe depuis vos fichiers.</p>
    <p class="hint"><b>Pack système</b> : ${pack ? `« ${esc(pack.titre || pack.cle)} » (système « ${esc(pack.cle)} »). Il règle le fonctionnement de l'application :`
      : "aucun, l'univers est en <b>mode libre</b>. Le monde, les campagnes, les séances et les dés marchent. Les feuilles n'ont ni chiffre ni calcul ; peuples, profils, tailles et catégories se saisissent librement ; le combat est minimal ; le créateur de monstre et la difficulté des rencontres ne sont pas proposés."}</p>
    ${P.erreur ? `<div class="alerte">${esc(P.erreur)}</div>` : ""}
    ${pack ? parties : ""}
    ${manques(P.manque)}
    ${avertissementsPack(P.avertissements)}
    <p class="hint">Le pack ne crée aucune fiche : la liste <a href="#/t/regle">Règles</a> du menu contient des fiches d'aide-mémoire, qui s'importent par « Importer des fiches », sur cette page. Les monstres s'importent depuis le <a href="#/bestiaire">bestiaire</a>.</p>
    <div class="ligne"><a href="#/voies"><button>✎ ${lecture ? "Consulter" : "Modifier"} les voies, profils et peuples</button></a></div>
    ${lecture ? "" : `
    <div class="ligne">
      <button id="bib-pack">⬆ Importer un pack système (JSON)…</button><input type="file" id="bib-pack-f" accept="application/json,.json" multiple hidden>
      <select id="bib-etiquette" style="width:auto;max-width:100%" aria-label="Étiquette des éléments importés" title="Étiquette des éléments importés : une simple marque pour trier, rien n'est verrouillé">
        <option value="">Étiquette du fichier</option><option value="officielle">Tout en officielle</option><option value="maison">Tout en maison</option>
      </select>
      ${pack || P.erreur ? `<a href="${lien("/api/pack/export")}" download><button>⬇ Exporter le pack</button></a>
      <button class="danger" id="bib-vider">Retirer le pack</button>` : ""}
    </div>
    <p class="hint">Un pack en plusieurs fichiers ? Choisissez-les tous ensemble : ils se vérifient d'un coup, et tout entre ou rien. Les créatures d'un tel pack vont au bestiaire.
      Une IA peut écrire le pack de votre jeu : donnez-lui votre livre et le <a href="guide-ia.md" download="GUIDE-IA.md">guide pour une IA</a> (un fichier à télécharger).</p>
    <h3 style="margin-top:14px">D'un univers à l'autre</h3>
    <p class="hint">Reprend le bestiaire et le pack système d'un autre univers. Un pack d'un autre système remplace le vôtre, après confirmation ; sinon rien n'est retiré : les fiches officielles déjà présentes sont mises à jour, un monstre maison du même nom n'est pas ajouté deux fois.</p>
    ${autres.length ? `<div class="ligne"><select id="bib-source" aria-label="Univers">${autres.map(x => `<option value="${esc(x.chemin || x.id)}">${esc(x.nom)}</option>`).join("")}</select><button id="bib-reprendre">Reprendre depuis cet univers</button></div>` : ""}
    <div class="ligne">
      <a href="${lien("/api/bibliotheque")}" download><button>⬇ Exporter la bibliothèque</button></a>
      <button id="bib-imp">⬆ Importer une bibliothèque…</button><input type="file" id="bib-imp-f" accept="application/json,.json" hidden>
    </div>`}
    <div id="bib-msg" class="alerte" hidden></div>`;
  if (lecture) return;
  const maj = async () => { oublierPack(); await chargerSchema().catch(() => {}); return panneauBibliotheque(box, { peutReprendre }); };
  const dire = async html => { await maj(); const m = $("#bib-msg", box); m.hidden = false; m.innerHTML = html; };
  const problemes = b => b?.problemes?.length ? `<br>${b.problemes.length} problème${b.problemes.length > 1 ? "s" : ""} :<br>${b.problemes.slice(0, 10).map(esc).join("<br>")}` : "";
  // les noms des types viennent du pack reçu : l'univers n'en avait peut-être pas avant la reprise
  const recu = async d => {
    const t = d.pack ? (await api("GET", "/api/pack")).pack?.parcours?.types || [] : [];
    return `${esc(bilanMonstres(d.monstres))}${d.deja_presents ? `, ${d.deja_presents} déjà présent${d.deja_presents > 1 ? "s" : ""}` : ""}.` +
    (d.pack ? ` Pack système repris${d.total && Object.keys(d.total).length ? ` : ${compte(d.total, t)}` : ""}.${problemes(d.pack)}` : "");
  };
  // un refus reste à l'écran : il donne le chemin de l'erreur dans le fichier
  const refus = err => { const m = $("#bib-msg", box); m.hidden = false; m.textContent = err.message; toast("Import refusé.", true); };

  $("#bib-pack", box).onclick = () => $("#bib-pack-f", box).click();
  $("#bib-pack-f", box).onchange = async e => {
    const choisis = [...e.target.files];
    e.target.value = "";
    if (!choisis.length) return;
    try {
      const contenu = { fichiers: await lireFichiers(choisis) };
      const etiquette = $("#bib-etiquette", box).value;
      const d = await avecConfirmation("POST", `/api/pack/import${etiquette ? `?etiquette=${etiquette}` : ""}`, contenu);
      if (!d) return;
      const t = (await api("GET", "/api/pack")).pack?.parcours?.types || [];
      const n = d.bilan;
      const aVoir = [...(n.problemes || []), ...(d.manque || []).map(m => m.texte)].map(message => ({ message }));
      await dire(`Pack système importé : « ${esc(d.titre || d.cle)} » (système « ${esc(d.cle)} »).<br>` +
        (Object.keys(d.total || {}).length ? `Éléments : ${compte(d.total, t)} (${n.nouveaux} nouveaux, ${n.mis_a_jour} mis à jour).` : "Aucun élément de parcours.") +
        (d.monstres ? `<br>Bestiaire : ${d.monstres.crees} ajouté${d.monstres.crees > 1 ? "s" : ""}, ${d.monstres.mis_a_jour} mis à jour${d.monstres.deja_presents ? `, ${d.monstres.deja_presents} déjà là (même nom, sans référence)` : ""}.` : "") +
        problemes(n) + (d.manque?.length ? `<br>Il manque à ce pack :<br>${d.manque.map(m => esc(m.texte)).join("<br>")}` : "") + (aVoir.length ? boutonIA() : ""));
      if (aVoir.length) brancherIA($("#bib-msg", box), aVoir);
    } catch (err) { montrerRefus($("#bib-msg", box), err, "Rien n'a changé dans votre univers."); toast("Import refusé.", true); }
  };
  const vider = $("#bib-vider", box);
  if (vider) armer(vider, "Confirmer", async () => {
    try { if (await avecConfirmation("DELETE", "/api/pack", undefined,
      "Sans le pack, les chiffres des feuilles restent ceux qui sont rangés : ils ne se calculent ni ne se saisissent. Tout revient en réimportant le pack.")) { toast("Pack système retiré."); maj(); } }
    catch (err) { toast(err.message, true); }
  });
  $("#bib-imp", box).onclick = () => $("#bib-imp-f", box).click();
  $("#bib-imp-f", box).onchange = async e => {
    const contenu = await lireJSON(e.target);
    if (!contenu) return;
    try { const d = await avecConfirmation("POST", "/api/bibliotheque", contenu); if (d) dire(await recu(d)); }
    catch (err) { refus(err); }
  };
  const reprendre = $("#bib-reprendre", box);
  if (reprendre) reprendre.onclick = async () => {
    try {
      const d = await avecConfirmation("POST", "/api/univers/bibliotheque", window.cofAcces?.serveur ? { univers: $("#bib-source", box).value } : { source: $("#bib-source", box).value });
      if (d) dire(await recu(d));
    } catch (err) { refus(err); }
  };
}
