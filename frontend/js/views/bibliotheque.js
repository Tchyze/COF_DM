// Paramètres → Bestiaire et règles : le jeu de l'univers (règles, bestiaire, extras), son import et ses
// fichiers, et la reprise de la bibliothèque d'un autre univers.
import { oublierPack } from "../regles.js";
import { chargerSchema } from "../schema.js";
import { $, $$, esc, api, toast, armer, lien } from "../ui.js";
import { lireFichiers } from "../pour-ia.js";
import { montrerRefus } from "../pack-recu.js";
import { ouvrirCatalogue } from "../catalogue.js";
import { blocControle, brancherControle } from "../controle.js";
import { listeALaMain } from "../a-la-main.js";
import { importerJeu, montrerResultat, avecConfirmation, compte, pluriel } from "../jeu-import.js";

const manques = l => l?.length ? `<div class="alerte fp-regles-manquent"><b>Feuille de personnage incomplète</b> : les feuilles de PJ le signalent.<ul>${l.map(m => `<li>${esc(m.texte)}</li>`).join("")}</ul></div>` : "";

/** Un pack rangé que l'import refuserait aujourd'hui (MJ seul : le serveur ne le dit à personne d'autre). */
export const avertissementsPack = l => l?.length ? `<div class="alerte pack-avertis"><b>Votre pack système contient ${l.length > 1 ? `${l.length} formules à corriger` : "une formule à corriger"}</b>.
    Rien ne change pour vos parties : ces formules donnent les mêmes résultats qu'avant. Mais elles lisent une valeur que l'application ne leur donne pas, et ce fichier de pack sera refusé si vous l'importez de nouveau.
    <details><summary>Voir ${l.length > 1 ? "les formules" : "la formule"} et comment ${l.length > 1 ? "les" : "la"} corriger</summary><ul>${l.map(t => `<li style="overflow-wrap:anywhere">${esc(t)}</li>`).join("")}</ul></details></div>` : "";

/** Un bouton de téléchargement d'un fichier du jeu. */
const exporter = (url, texte = "⬇ Exporter", nom = "") => `<a href="${esc(lien(url))}" download><button type="button"${nom ? ` aria-label="${esc(nom)}"` : ""}>${texte}</button></a>`;

/** Une ligne du jeu installé. contenu, notes, actions : du HTML. */
const ligneFichier = ({ titre, contenu = "", notes = "", actions = "", attrs = "" }) => `<li ${attrs}>
    <div class="jeu-quoi"><b>${titre}</b>${contenu ? `<span class="hint">${contenu}</span>` : ""}</div>
    ${actions ? `<div class="ligne">${actions}</div>` : ""}
    ${notes ? `<div class="jeu-notes">${notes}</div>` : ""}</li>`;

const revision = r => r ? `révision ${esc(r)}` : "";
const joindre = (...l) => l.filter(Boolean).join(", ");
const aLaMain = n => n ? pluriel(n, "règle à jouer à la main", "règles à jouer à la main") : "";
const controles = n => n ? pluriel(n, "exemple de contrôle", "exemples de contrôle") : "";
const objets = n => n ? pluriel(n, "objet d'équipement", "objets d'équipement") : "";

function lignesDuJeu(jeu, types, lecture) {
  const vide = (n, eq) => compte(n, types) || (eq ? "" : "aucun élément");
  const lignes = [];
  if (jeu.regles) lignes.push(ligneFichier({ titre: "Règles", contenu: joindre(vide(jeu.regles.elements, jeu.regles.equipement), objets(jeu.regles.equipement), controles(jeu.regles.exemples), aLaMain(jeu.regles.a_la_main), revision(jeu.regles.revision)),
    actions: exporter("/api/pack/export/regles", "⬇ Exporter", "Exporter les règles") }));
  const hors = jeu.hors_regles || [];
  lignes.push(ligneFichier({ titre: "Bestiaire",
    contenu: joindre(`<a href="#/bestiaire">${pluriel(jeu.bestiaire.monstres, "monstre")}</a>`, controles(jeu.bestiaire.exemples), aLaMain(jeu.bestiaire.a_la_main), revision(jeu.bestiaire.revision)),
    actions: jeu.regles ? exporter("/api/pack/export/bestiaire", "⬇ Exporter", "Exporter le bestiaire") : "",
    notes: jeu.regles && hors.length ? `<div class="alerte">Avant d'exporter : ${pluriel(hors.length, "monstre cite", "monstres citent")} des valeurs que les règles n'ont plus. L'export laisse ces valeurs de côté.
      <details><summary>Voir ${hors.length > 1 ? "les monstres" : "le monstre"}</summary><ul>${hors.slice(0, 50).map(n => `<li>${esc(n)}</li>`).join("")}</ul>${hors.length > 50 ? `<p class="hint">… et ${hors.length - 50} de plus.</p>` : ""}</details></div>` : "" }));
  for (const x of jeu.extras) lignes.push(ligneFichier({ titre: `Extra « ${esc(x.nom || x.cle)} »`, contenu: joindre(vide(x.elements, x.equipement), objets(x.equipement), controles(x.exemples), aLaMain(x.a_la_main), revision(x.revision)),
    attrs: `data-extra="${esc(x.cle)}"`,
    actions: exporter(`/api/pack/export/extras/${encodeURIComponent(x.cle)}`, "⬇ Exporter", `Exporter l'extra ${x.nom || x.cle}`) +
      (lecture ? "" : `<button type="button" class="danger" data-retirer aria-label="Retirer l'extra ${esc(x.nom || x.cle)}">Retirer</button>`),
    notes: (x.orphelin ? `<div class="alerte">Les règles de cet extra sont incomplètes : elles ne le décrivent plus. Réimportez son fichier, ou retirez-le.</div>` : "") + `<div class="alerte" data-refus role="alert" hidden></div>` }));
  return `<ul class="jeu-fichiers">${lignes.join("")}</ul>`;
}

/** Le résultat de « Revérifier les exemples » ; après un retrait, le panneau se repeint et revérifie. */
function montrerControle(box, c, lecture, maj) {
  const zone = $("#bib-controle", box);
  zone.hidden = false;
  zone.innerHTML = blocControle(c, { retirer: !lecture });
  brancherControle(zone, c, { retirer: lecture ? null : async x => {
    try {
      await api("DELETE", `/api/pack/exemples?${new URLSearchParams({ sorte: x.fichier.sorte, extra: x.fichier.extra || "", nom: x.nom })}`);
      toast(`Exemple « ${x.nom} » retiré.`);
      await maj();
      montrerControle(box, await api("GET", "/api/pack/controle"), lecture, maj);
    } catch (e) { toast(e.message, true); }
  } });
  $(".ctl-bilan", zone).focus();
}

export async function panneauBibliotheque(box, { peutReprendre }) {
  const lecture = !!window.cofAcces?.lecture_seule;
  const [P, jeu] = await Promise.all([api("GET", "/api/pack"), api("GET", "/api/pack/jeu")]);
  const pack = P.pack, listes = P.listes || {}, types = pack?.parcours?.types || [];
  const nbObjets = (jeu.regles?.equipement || 0) + jeu.extras.reduce((n, x) => n + (x.equipement || 0), 0);
  const nbMain = (jeu.regles?.a_la_main || 0) + (jeu.bestiaire.a_la_main || 0) + jeu.extras.reduce((n, x) => n + (x.a_la_main || 0), 0);
  const main = nbMain ? (await api("GET", "/api/pack/a-la-main")).regles : [];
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
    <p class="hint">Un jeu tient en trois sortes de fichiers : les <b>règles</b> (un seul, obligatoire), le <b>bestiaire</b> (un seul) et des <b>extras</b> (autant que vous voulez).
      Choisis ensemble, leur ordre ne compte pas. Un à la fois, commencez par les règles. Le contenu des livres n'est pas fourni avec l'application.</p>
    ${lecture ? "" : `
    <div class="ligne">
      <button id="bib-pack">⬆ Importer…</button><input type="file" id="bib-pack-f" accept="application/json,.json" multiple hidden>
      <select id="bib-etiquette" style="width:auto;max-width:100%" aria-label="Étiquette des éléments importés" title="Étiquette des éléments importés : une simple marque pour trier, rien n'est verrouillé">
        <option value="">Étiquette du fichier</option><option value="officielle">Tout en officielle</option><option value="maison">Tout en maison</option>
      </select>
    </div>
    <p class="hint">Un aperçu s'affiche d'abord : rien n'est écrit sans votre accord. Ce bouton reconnaît aussi une bibliothèque exportée et une ancienne liste de monstres (un seul fichier).
      Une IA peut écrire les fichiers de votre jeu : donnez-lui votre livre et le <a href="guide-ia.md" download="GUIDE-IA.md">guide pour une IA</a>.</p>`}
    <div id="bib-msg" class="alerte" role="status" hidden></div>

    <h3 style="margin-top:14px">Jeu installé</h3>
    <p class="hint">${pack ? `« <b>${esc(pack.titre || pack.cle)}</b> » (système « ${esc(pack.cle)} »). Il règle le fonctionnement de l'application.`
      : "Aucun jeu : l'univers est en <b>mode libre</b>. Le monde, les campagnes, les séances et les dés marchent. Les feuilles n'ont ni chiffre ni calcul ; peuples, profils, tailles et catégories se saisissent librement ; le combat est minimal ; le créateur de monstre et la difficulté des rencontres ne sont pas proposés."}</p>
    ${P.erreur ? `<div class="alerte">${esc(P.erreur)}</div>` : ""}
    ${manques(P.manque)}
    ${avertissementsPack(P.avertissements)}
    ${lignesDuJeu(jeu, types, lecture)}
    ${jeu.regles ? `<div class="ligne">${nbObjets ? `<button type="button" id="bib-equipement">Voir l'équipement</button>` : ""}
      <button type="button" id="bib-verifier">Revérifier les exemples</button></div>
    <div id="bib-controle" hidden></div>` : ""}
    ${main.length ? `<details id="bib-alm"><summary>À jouer à la main (${main.length})</summary>
      <p class="hint">L'application n'applique pas ces règles : c'est à la table de le faire.</p><div data-alm></div></details>` : ""}
    ${pack ? `<details><summary>Ce que les règles activent</summary>${parties}</details>` : ""}
    <p class="hint">Un jeu ne crée aucune fiche : la liste <a href="#/t/regle">Règles</a> du menu contient des fiches d'aide-mémoire, qui s'importent par « Importer des fiches », sur cette page.</p>
    <div class="ligne"><a href="#/voies"><button type="button">✎ ${lecture ? "Consulter" : "Modifier"} les voies, profils et peuples</button></a>
      ${!lecture && (pack || P.erreur) ? `<button type="button" class="danger" id="bib-vider">Retirer le pack</button>` : ""}</div>

    <h3 style="margin-top:14px">D'un univers à l'autre</h3>
    <div class="ligne">${exporter("/api/bibliotheque", "⬇ Exporter la bibliothèque")}</div>
    <p class="hint">Tout en un fichier : règles, bestiaire et extras de cet univers, pour les reprendre dans un autre.</p>
    ${lecture || !autres.length ? "" : `
    <p class="hint">Vous pouvez aussi les reprendre directement d'un autre univers. Un jeu d'un autre système remplace le vôtre, après confirmation ; sinon rien n'est retiré.</p>
    <div class="ligne"><select id="bib-source" aria-label="Univers">${autres.map(x => `<option value="${esc(x.chemin || x.id)}">${esc(x.nom)}</option>`).join("")}</select><button id="bib-reprendre">Reprendre depuis cet univers</button></div>
    <div id="bib-reprise" class="alerte" role="status" hidden></div>`}`;
  const maj = async () => { oublierPack(); await chargerSchema().catch(() => {}); return panneauBibliotheque(box, { peutReprendre }); };
  const voir = $("#bib-equipement", box);
  if (voir) voir.onclick = () => ouvrirCatalogue({ retirer: !lecture, ferme: change => { if (change) maj(); } }).catch(e => toast(e.message, true));
  const alm = $("#bib-alm", box);
  if (alm) listeALaMain($("[data-alm]", alm), main, { retirer: lecture ? null : async r => {
    try {
      await api("DELETE", `/api/pack/a-la-main?${new URLSearchParams({ sorte: r.fichier.sorte, extra: r.fichier.extra || "", titre: r.titre })}`);
      toast(`Règle « ${r.titre} » retirée.`);
      await maj();
      const d = $("#bib-alm", box); // le panneau repeint reste ouvert
      if (d) { d.open = true; $("summary", d).focus(); }
    } catch (e) { toast(e.message, true); }
  } });
  const verifier = $("#bib-verifier", box);
  if (verifier) verifier.onclick = async () => {
    verifier.disabled = true;
    try { montrerControle(box, await api("GET", "/api/pack/controle"), lecture, maj); }
    catch (e) { toast(e.message, true); }
    finally { verifier.disabled = false; }
  };
  if (lecture) return;
  // les noms des types viennent du pack reçu : l'univers n'en avait peut-être pas avant
  const resultat = async (id, d) => {
    await maj();
    const t = (await api("GET", "/api/pack")).pack?.parcours?.types || [];
    const m = $(id, box) || $("#bib-msg", box);
    montrerResultat(m, d, t);
    m.scrollIntoView({ block: "nearest" });
  };
  const refus = (id, err) => {
    montrerRefus($(id, box), err, "Rien n'a changé dans votre univers.");
    $(id, box).scrollIntoView({ block: "nearest" });
    toast("Import refusé.", true);
  };

  const choisir = $("#bib-pack", box);
  choisir.onclick = () => $("#bib-pack-f", box).click();
  $("#bib-pack-f", box).onchange = async e => {
    const choisis = [...e.target.files];
    e.target.value = "";
    if (!choisis.length) return;
    const msg = $("#bib-msg", box);
    msg.hidden = false; msg.textContent = "Vérification en cours…";
    choisir.disabled = true;
    try {
      const d = await importerJeu(await lireFichiers(choisis), { etiquette: $("#bib-etiquette", box).value, types, extras: jeu.extras });
      if (d) await resultat("#bib-msg", d);
      else { msg.textContent = "Import annulé : rien n'a changé."; }
    } catch (err) { refus("#bib-msg", err); }
    finally { choisir.disabled = false; }
  };
  const vider = $("#bib-vider", box);
  if (vider) armer(vider, "Confirmer", async () => {
    try { if (await avecConfirmation("DELETE", "/api/pack", undefined,
      "Sans le pack, les chiffres des feuilles restent ceux qui sont rangés : ils ne se calculent ni ne se saisissent. Tout revient en réimportant le pack.")) { toast("Pack système retiré."); maj(); } }
    catch (err) { toast(err.message, true); }
  });
  $$("[data-extra]", box).forEach(li => armer($("[data-retirer]", li), "Confirmer le retrait", async () => {
    try {
      const d = await api("DELETE", `/api/pack/extras/${encodeURIComponent(li.dataset.extra)}`);
      toast(`Extra retiré : ${pluriel(d.elements, "élément")}.`);
      await maj();
    } catch (err) {
      const par = err.data?.utilise_par;
      const m = $("[data-refus]", li);
      if (!par) { toast(err.message, true); return; }
      m.hidden = false;
      m.innerHTML = `<p>${esc(err.message)}</p><ul>${par.slice(0, 30).map(u => `<li><b>${esc(u.nom)}</b> : ${u.elements.map(esc).join(", ")}</li>`).join("")}</ul>${par.length > 30 ? `<p class="hint">… et ${par.length - 30} de plus.</p>` : ""}`;
    }
  }));
  const reprendre = $("#bib-reprendre", box);
  if (reprendre) reprendre.onclick = async () => {
    try {
      const d = await avecConfirmation("POST", "/api/univers/bibliotheque", window.cofAcces?.serveur ? { univers: $("#bib-source", box).value } : { source: $("#bib-source", box).value });
      if (d) await resultat("#bib-reprise", d);
    } catch (err) { refus("#bib-reprise", err); }
  };
}
