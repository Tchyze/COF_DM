// Bestiaire de l'univers (repris de tracker_COF) : filtres, fiches officielles verrouillées, éditeur
// des monstres maison, import de fichiers.
import { $, $$, esc, api, toast, armer } from "../ui.js";
import { poserRegles, reglesCombat, caracsMonstre, chiffresMonstre, profilMonstre, propre, packLu, texteJauges } from "../regles.js";
import { texteDm, texteResistances, texteValeurs, champsDegats, lireDegats, poserDegats, champsResistances, lireResistances } from "../degats.js";
import { champsZone, lireZone, poserZone, texteZone } from "../zone.js";
import { champsMontants, lireMontants, textePertes } from "../demandes.js";

const FILTRES_VIDES = { q: "", source: "", categorie: "", taille: "", ncMin: "", ncMax: "", tri: "nc" };
const PREFS = "cof-dm-filtres-bestiaire";

export const signe = n => (n >= 0 ? "+" : "−") + Math.abs(n);
export const fmtNC = n => (n === 0.5 ? "½" : String(n ?? 0).replace(".", ","));
const verrouillee = m => m.source === "officiel" && !!m.ref;
const sup = (m, c) => (m.superieures || []).includes(c) ? "*" : "";
const opts = (liste, val) => liste.map(x => `<option${x === val ? " selected" : ""}>${esc(x)}</option>`).join("");

// Ce qui aide à jouer le monstre : clé, titre, lignes du champ (1 : une ligne).
const POUR_JOUER = [["comportement", "Comportement & tactique", 3], ["habitat", "Où le croiser", 1], ["butin", "Butin", 2], ["langues", "Langues", 1]];

const valeur = (m, cle) => propre(m.valeurs, cle) ?? 0;
const typesAttaque = () => reglesCombat()?.attaques || [];

function vide() {
  return { nom: "", source: "maison", nc: 1, categorie: "", taille: "", tags: [], superieures: [],
    pv: 8, crit: 0, valeurs: {},
    attaques: [{ nom: "Attaque", type: typesAttaque()[0]?.cle || "", bonus: 2, dm: "1d6" }], capacites: "", description: "", notes: "" };
}

/** Bloc de statistiques d'un monstre (aussi utilisé par le créateur). */
export function blocStats(m, attaques = m.attaques || []) {
  return `<div class="bst-stats">
    <div class="bst-nc">${["NC " + fmtNC(m.nc), m.categorie, m.taille && "taille " + m.taille].filter(Boolean).map(esc).join(" · ")}</div>
    <div class="bst-car">${caracsMonstre(m.valeurs).map(([c, n, cle]) => `<span><b>${esc(n)}</b> ${signe(valeur(m, cle))}${sup(m, c)}</span>`).join("")}</div>
    <div class="bst-car">${profilMonstre(m).map(([n, v]) => `<span><b>${esc(n)}</b> ${esc(v)}</span>`).join("")}</div>
    ${attaques.map(a => `<div><b>${esc(a.nom)}</b> ${signe(+a.bonus || 0)} DM ${esc([texteDm(a.dm || "—", a, a.type), texteValeurs(a)].filter(Boolean).join(", "))}${a.zone ? ` <span class="bst-zone">· ${esc(texteZone(a.zone))}</span>` : ""}${a.notes ? ` <span class="hint">${esc(a.notes)}</span>` : ""}</div>`).join("")}
    ${texteJauges(m) ? `<div class="dg-eff"><b>Jauges</b> ${esc(texteJauges(m))}</div>` : ""}
    ${m.resistances?.length ? `<div class="dg-eff"><b>Résistances</b> ${esc(texteResistances(m.resistances))}</div>` : ""}
    ${m.superieures?.length ? `<p class="hint">* Caractéristique supérieure.</p>` : ""}
  </div>`;
}

export async function mount(el, arg) {
  const lecture = !!window.cofAcces?.lecture_seule; // auditeur : consulter sans modifier
  let filtres = { ...FILTRES_VIDES }, sel = null, data = [];
  try { filtres = { ...FILTRES_VIDES, ...JSON.parse(localStorage.getItem(PREFS) || "{}") }; } catch { /* stockage indisponible */ }
  // tailles et catégories : celles du pack de l'univers, complétées par celles des fiches
  let listes = {};
  try { const P = await api("GET", "/api/pack"); listes = P.listes || {}; poserRegles(P.pack, P.combat); } catch { /* sans pack : saisie libre */ }
  let TAILLES = listes.tailles || [], CATEGORIES = listes.categories || [];
  const proposer = (id, liste) => `<datalist id="${id}">${liste.map(x => `<option value="${esc(x)}">`).join("")}</datalist>`;
  const garder = () => { try { localStorage.setItem(PREFS, JSON.stringify(filtres)); } catch { /* stockage indisponible */ } };

  el.innerHTML = `
    <div class="entete"><h1>Bestiaire</h1><span class="sp"></span>
      ${lecture ? "" : `<a href="#/createur" id="b-createur" hidden><button>Créer selon les règles</button></a><button class="primary" id="b-nouveau">＋ Nouveau monstre</button>`}</div>
    <div class="bst">
      <section class="panneau colonne" style="gap:8px">
        <input type="search" id="f-q" placeholder="Nom, capacité, description, tag…" aria-label="Rechercher">
        <div class="ligne">
          <select id="f-source" aria-label="Source"><option value="">Toutes sources</option><option value="officiel">Officiels</option><option value="maison">Maison</option></select>
          <select id="f-categorie" aria-label="Catégorie"></select>
          <select id="f-taille" aria-label="Taille"></select>
        </div>
        <div class="ligne">
          <label class="hint">NC de <input type="number" id="f-ncMin" min="0" step="0.5" style="width:70px"></label>
          <label class="hint">à <input type="number" id="f-ncMax" min="0" step="0.5" style="width:70px"></label>
          <select id="f-tri" aria-label="Trier"><option value="nc">Tri par NC</option><option value="nom">Tri par nom</option><option value="page">Tri par page</option></select>
          <button class="ghost petit" id="f-raz">Effacer les filtres</button>
        </div>
        <p class="hint" id="b-compte"></p>
        <div class="bst-liste" id="b-liste"></div>
        ${lecture ? "" : `<details><summary>Importer des monstres</summary>
          <div class="colonne" style="gap:8px;margin-top:8px">
            <p class="hint">Fichier JSON : un tableau de fiches, ou un objet <code>{"monstres": [...]}</code>. Une fiche dont la référence (<code>ref</code>) existe déjà est mise à jour ; les autres sont ajoutées. Les monstres maison ne sont jamais modifiés.</p>
            <p class="hint">Le bestiaire d'un jeu s'importe dans <a href="#/parametres/biblio">Paramètres</a>.</p>
            <input type="file" id="b-fichier" accept=".json,application/json">
            <div><button id="b-importer">Importer</button></div>
            <p class="hint" id="b-import-msg" role="status"></p>
          </div></details>`}
      </section>
      <section class="panneau" id="b-fiche"><p class="vide">Choisissez un monstre dans la liste${lecture ? "" : " ou créez-en un"}.</p></section>
    </div>`;
  const fiche = $("#b-fiche", el);
  // le créateur de monstre n'existe que si le pack le décrit
  if (!lecture) api("GET", "/api/bestiaire/tables").then(() => { $("#b-createur", el).hidden = false; }, () => {});
  const aller = id => history.replaceState(null, "", id ? `#/bestiaire/${id}` : "#/bestiaire");

  for (const k of Object.keys(FILTRES_VIDES)) {
    const i = $("#f-" + k, el);
    if (i.tagName !== "SELECT" || i.options.length) i.value = filtres[k];
    i.addEventListener("input", () => { filtres[k] = i.value; garder(); rendreListe(); });
  }
  $("#f-raz", el).onclick = () => { filtres = { ...FILTRES_VIDES }; for (const k of Object.keys(filtres)) $("#f-" + k, el).value = filtres[k]; garder(); rendreListe(); };

  // les filtres proposent les valeurs des règles puis celles que portent les fiches
  function rendreFiltres() {
    const avec = (liste, cle) => [...new Set([...liste, ...data.map(m => m[cle]).filter(Boolean)])];
    TAILLES = avec(listes.tailles || [], "taille"); CATEGORIES = avec(listes.categories || [], "categorie");
    for (const [id, tous, liste, k] of [["f-categorie", "Toutes catégories", CATEGORIES, "categorie"], ["f-taille", "Toutes tailles", TAILLES, "taille"]]) {
      if (!liste.includes(filtres[k])) filtres[k] = "";
      $("#" + id, el).innerHTML = `<option value="">${tous}</option>${opts(liste, filtres[k])}`;
    }
  }

  async function charger() {
    try { data = await api("GET", "/api/bestiaire"); } catch (e) { toast(e.message, true); data = []; }
    rendreFiltres();
    rendreListe();
  }

  function filtrees() {
    const f = filtres, mots = f.q.trim().toLowerCase().split(/\s+/).filter(Boolean);
    let l = data.filter(m => (!f.source || m.source === f.source) && (!f.categorie || m.categorie === f.categorie) && (!f.taille || m.taille === f.taille) &&
      (f.ncMin === "" || m.nc >= +f.ncMin) && (f.ncMax === "" || m.nc <= +f.ncMax));
    if (mots.length) l = l.filter(m => {
      const t = [m.nom, m.categorie, m.taille, m.capacites, m.description, m.comportement, m.habitat, m.butin, m.langues, m.notes, ...(m.tags || []), ...(m.attaques || []).map(a => a.nom)].join(" ").toLowerCase();
      return mots.every(w => t.includes(w));
    });
    const cmp = { nc: (a, b) => a.nc - b.nc || a.nom.localeCompare(b.nom, "fr"), nom: (a, b) => a.nom.localeCompare(b.nom, "fr", { numeric: true }),
      page: (a, b) => (a.livre || "~").localeCompare(b.livre || "~") || (a.page || 0) - (b.page || 0) }[f.tri] || (() => 0);
    return l.sort(cmp);
  }

  function rendreListe() {
    const l = filtrees(), n = data.length;
    $("#b-compte", el).textContent = `${l.length} monstre${l.length > 1 ? "s" : ""}${l.length !== n ? ` sur ${n}` : ""}`;
    $("#b-liste", el).innerHTML = l.length ? l.slice(0, 400).map(m => `
      <button type="button" class="${m.id === sel ? "actif" : ""}" data-id="${m.id}">
        <span class="t"><b>${esc(m.nom)}</b> <span class="badge">${esc(m.source)}</span>${verrouillee(m) ? ` <span title="Fiche officielle verrouillée">🔒</span>` : ""}<span class="nc">NC ${fmtNC(m.nc)}</span></span>
        <span class="hint">${[m.taille, m.categorie].filter(Boolean).map(x => esc(x) + " · ").join("")}${profilMonstre(m).map(([n, v]) => `${esc(n)} ${esc(v)}`).join(" · ")}${m.page ? ` · p. ${esc(m.page)}` : ""}</span>
      </button>`).join("")
      : `<p class="vide">${n ? "Aucun monstre ne correspond aux filtres." : "Le bestiaire est vide. Importez un fichier de monstres ou créez-en un."}</p>`;
  }

  // ---------------------------------------------------------------- lecture (fiche officielle, ou auditeur)
  function afficher(m) {
    sel = m.id; rendreListe();
    fiche.innerHTML = `
      <div class="ligne"><h2 style="flex:1;margin:0">${esc(m.nom)}</h2><span class="badge">${esc(m.source)}</span></div>
      ${verrouillee(m) ? `<p class="hint">${esc(m.livre || "")}${m.page ? `, page ${esc(m.page)}` : ""} · fiche verrouillée. Dupliquez-la pour en faire une version maison modifiable.</p>` : ""}
      ${blocStats(m)}
      ${textePertes(m.pertes, reglesCombat()).map(t => `<p class="hint">${esc(t)}</p>`).join("")}
      ${lecture ? (m.sbire ? `<p class="hint">Disparaît en tombant (sbire, invocation).</p>` : "") : `<form id="b-sbire"><label class="bst-case"><input type="checkbox" name="sbire"${m.sbire ? " checked" : ""}> Disparaît en tombant <small>(sbire, invocation : il quitte l'afficheur de table et la page des joueurs dès qu'il tombe, au lieu d'y rester grisé)</small></label></form>`}
      ${m.capacites ? `<h3>Capacités</h3><div class="bst-texte">${esc(m.capacites)}</div>` : ""}
      ${m.description ? `<h3>Description</h3><div class="bst-texte">${esc(m.description)}</div>` : ""}
      ${POUR_JOUER.filter(([k]) => m[k]).map(([k, t]) => `<h3>${t}</h3><div class="bst-texte">${esc(m[k])}</div>`).join("")}
      ${m.notes ? `<p class="hint bst-texte">${esc(m.notes)}</p>` : ""}
      ${lecture ? "" : `<div class="ligne" style="margin-top:12px"><button class="primary" id="b-dup">Dupliquer pour personnaliser</button><span style="flex:1"></span><button class="danger" id="b-suppr">Supprimer</button></div>`}`;
    if (lecture) return;
    // la seule case qui change sur une fiche officielle verrouillée
    $("#b-sbire", fiche).sbire.onchange = async e => {
      const d = { ...m, sbire: e.target.checked };
      delete d.id; delete d.modifie; delete d.inconnues;
      try { const r = await api("PUT", `/api/bestiaire/${m.id}`, d); Object.assign(m, r); toast(r.sbire ? "Il disparaîtra en tombant." : "Il restera grisé en tombant."); await charger(); }
      catch (err) { e.target.checked = !e.target.checked; toast(err.message, true); }
    };
    $("#b-dup", fiche).onclick = async () => {
      try { const c = await api("POST", `/api/bestiaire/${m.id}/dupliquer`); toast("Copie maison créée : vous pouvez la modifier."); await charger(); ouvrir(c); aller(c.id); }
      catch (e) { toast(e.message, true); }
    };
    armer($("#b-suppr", fiche), "Confirmer la suppression", () => supprimer(m));
  }

  async function supprimer(m) {
    try { await api("DELETE", `/api/bestiaire/${m.id}`); toast("Monstre supprimé."); sel = null; fiche.innerHTML = `<p class="vide">Monstre supprimé.</p>`; aller(); await charger(); }
    catch (e) { toast(e.message, true); }
  }

  // ---------------------------------------------------------------- éditeur (monstres maison)
  function ouvrir(f, estNouveau = false) {
    if (lecture || (!estNouveau && verrouillee(f))) return afficher(f);
    sel = f.id ?? null; rendreListe();
    const caracs = caracsMonstre(f.valeurs), chiffres = chiffresMonstre(), superieures = reglesCombat()?.superieures !== false;
    const critique = (reglesCombat()?.attaques || []).some(a => a.critique), pertes = reglesCombat()?.pertes || [], jauges = reglesCombat()?.ressources || [];
    const nombre = (nom, libelle, valeur, plus = "") => `<label class="champ"><span>${libelle}</span><input name="${nom}" type="number" value="${esc(valeur)}" ${plus}></label>`;
    fiche.innerHTML = `
      <form id="b-form" class="colonne" style="gap:12px" novalidate>
        <h2 style="margin:0">${estNouveau ? "Nouveau monstre" : esc(f.nom)}</h2>
        <div class="bst-grille">
          <label class="champ" style="grid-column:span 2"><span>Nom</span><input name="nom" required value="${esc(f.nom)}"></label>
          ${nombre("nc", "NC", f.nc, 'step="0.5" min="0"')}
          <label class="champ"><span>Catégorie</span><input name="categorie" list="b-categories" value="${esc(f.categorie)}">${proposer("b-categories", CATEGORIES)}</label>
          <label class="champ"><span>Taille</span><input name="taille" list="b-tailles" value="${esc(f.taille)}">${proposer("b-tailles", TAILLES)}</label>
          <label class="champ" style="grid-column:1/-1"><span>Tags <small>séparés par des virgules</small></span><input name="tags" value="${esc((f.tags || []).join(", "))}"></label>
        </div>
        <h3>Combat</h3>
        <div class="bst-grille">
          ${nombre("pv", esc(reglesCombat()?.vie?.nom || "PV"), f.pv, 'min="1"')}${chiffres.map(v => nombre("v_" + v.cle, esc(v.nom), valeur(f, v.cle), v.cle.startsWith("champ.") ? 'min="0"' : "")).join("")}${critique ? nombre("crit", "Critique sur <small>vide : maximum du dé</small>", f.crit || "", 'min="2"') : ""}
        </div>
        <label class="bst-case"><input type="checkbox" name="sbire"${f.sbire ? " checked" : ""}> Disparaît en tombant <small>(sbire, invocation : il quitte l'afficheur de table et la page des joueurs dès qu'il tombe, au lieu d'y rester grisé)</small></label>
        <div class="bst-grille">${caracs.map(([k, n, cle]) => `<label class="champ"><span>${esc(n)}${superieures ? ` <small><input type="checkbox" name="s_${esc(k)}"${sup(f, k) ? " checked" : ""}> sup.</small>` : ""}</span><input name="v_${esc(cle)}" type="number" value="${esc(valeur(f, cle))}"></label>`).join("")}</div>
        ${caracs.length ? `<p class="hint">${caracs.some(([, , c]) => c.startsWith("mod.")) ? "Modificateurs (−2, +1, +3…). " : ""}${superieures ? "« sup. » : caractéristique supérieure." : ""}</p>` : ""}
        <h3>Attaques</h3>
        <div class="colonne" style="gap:6px" id="b-atks"></div>
        <div><button type="button" class="petit" id="b-atk">＋ Attaque</button></div>
        ${jauges.length ? `<details class="bst-jauges"${jauges.some(j => propre(f.ressources, j.cle)) ? " open" : ""}><summary>Jauges <small>reprises en entrant en combat ; maximum vide : elle n'a pas cette jauge</small></summary>
          <div class="bst-grille">${jauges.map(j => { const x = propre(f.ressources, j.cle); return `<fieldset class="bst-perte" data-jauge="${esc(j.cle)}"><legend>${esc(j.nom)}</legend>
            <label class="champ"><span>Actuelle</span><input data-j="actuel" type="number" min="0" max="9999" value="${x ? x.actuel : ""}" placeholder="pleine"></label>
            <label class="champ"><span>Maximum</span><input data-j="max" type="number" min="0" max="9999" value="${x ? x.max : ""}"></label></fieldset>`; }).join("")}</div></details>` : ""}
        ${champsResistances(f.resistances, packLu()) ? `<h3>Résistances et vulnérabilités</h3>${champsResistances(f.resistances, packLu())}` : ""}
        ${pertes.map(p => `<fieldset class="bst-perte" data-perte="${esc(p.cle)}"><legend>${esc(p.nom)} <small>ce que l'affronter coûte en ${esc(p.ressource?.nom || "")}, selon le jet ; vide : rien</small></legend>${champsMontants(p, propre(f.pertes, p.cle) || {})}</fieldset>`).join("")}
        <label class="champ"><span>Capacités <small>affichées pendant le combat</small></span><textarea name="capacites" rows="5">${esc(f.capacites)}</textarea></label>
        <label class="champ"><span>Description</span><textarea name="description" rows="3">${esc(f.description)}</textarea></label>
        ${POUR_JOUER.map(([k, t, n]) => `<label class="champ"><span>${t}</span>${n > 1 ? `<textarea name="${k}" rows="${n}">${esc(f[k] || "")}</textarea>` : `<input name="${k}" value="${esc(f[k] || "")}">`}</label>`).join("")}
        <label class="champ"><span>Notes du MJ</span><textarea name="notes" rows="2">${esc(f.notes)}</textarea></label>
        <div class="ligne"><button type="submit" class="primary">Enregistrer</button>${estNouveau ? "" : `<button type="button" id="b-dup">Dupliquer</button><span style="flex:1"></span><button type="button" class="danger" id="b-suppr">Supprimer</button>`}</div>
      </form>`;
    const atks = $("#b-atks", fiche);
    const ligneAtk = (a, i) => `<div class="bst-atk" data-i="${i}">
        <input data-k="nom" value="${esc(a.nom)}" placeholder="Nom de l'attaque" aria-label="Nom de l'attaque">
        <select data-k="type" aria-label="Type">${[...typesAttaque().map(t => [t.cle, t.nom]), ...(a.type && !typesAttaque().some(t => t.cle === a.type) ? [[a.type, a.type]] : [])].map(([k, v]) => `<option value="${esc(k)}"${a.type === k ? " selected" : ""}>${esc(v)}</option>`).join("")}</select>
        <input data-k="bonus" type="number" value="${esc(a.bonus)}" aria-label="Bonus d'attaque">
        <input data-k="dm" value="${esc(a.dm)}" placeholder="1d8+2" aria-label="Dégâts">
        <button type="button" class="ghost petit" data-retirer aria-label="Retirer cette attaque">✕</button>${champsDegats(a, { p: packLu(), tables: true })}${champsZone(a.zone, { p: packLu() })}</div>`;
    atks.innerHTML = (f.attaques || []).map((a, i) => ligneAtk(a, i)).join("");
    $("#b-atk", fiche).onclick = () => { atks.insertAdjacentHTML("beforeend", ligneAtk({ nom: "", type: typesAttaque()[0]?.cle || "", bonus: 0, dm: "" }, -1)); atks.lastElementChild.querySelector("input").focus(); };
    atks.onclick = e => { if (e.target.closest("[data-retirer]")) e.target.closest(".bst-atk").remove(); };
    const form = $("#b-form", fiche);
    // celles que le pack ne connaît plus sont gardées telles quelles
    const lirePertes = () => {
      const l = { ...f.pertes };
      for (const x of $$("[data-perte]", form)) { const m = lireMontants(x); if (Object.keys(m).length) l[x.dataset.perte] = m; else delete l[x.dataset.perte]; }
      return Object.keys(l).length ? l : undefined;
    };
    const lireJauges = () => {
      const l = { ...f.ressources };
      for (const x of $$("[data-jauge]", form)) {
        const lu = k => $(`[data-j=${k}]`, x).value.trim(), max = Math.max(0, +lu("max") || 0);
        if (max) l[x.dataset.jauge] = { actuel: lu("actuel") === "" ? max : Math.max(0, +lu("actuel") || 0), max };
        else delete l[x.dataset.jauge];
      }
      return Object.keys(l).length ? l : undefined;
    };
    const lire = () => {
      const fd = new FormData(form), g = k => fd.get(k);
      return {
        ...f, nom: (g("nom") || "").trim(), source: "maison", ref: undefined, nc: Math.max(0, +g("nc") || 0), categorie: (g("categorie") || "").trim(), taille: (g("taille") || "").trim(),
        tags: g("tags").split(",").map(s => s.trim()).filter(Boolean),
        pv: Math.max(1, +g("pv") || 1), crit: !critique ? f.crit || 0 : +g("crit") ? Math.max(2, +g("crit")) : 0, pertes: lirePertes(), ressources: lireJauges(),
        valeurs: { ...f.valeurs, ...Object.fromEntries([...chiffres.map(v => v.cle), ...caracs.map(c => c[2])].map(k => [k, +g("v_" + k) || 0])) },
        superieures: superieures ? caracs.map(([k]) => k).filter(k => fd.get("s_" + k)) : f.superieures,
        attaques: $$(".bst-atk", atks).map(r => poserZone(poserDegats({ ...f.attaques?.[r.dataset.i], nom: $("[data-k=nom]", r).value.trim() || "Attaque", type: $("[data-k=type]", r).value,
          bonus: +$("[data-k=bonus]", r).value || 0, dm: $("[data-k=dm]", r).value.trim() }, lireDegats(r)), lireZone(r))),
        resistances: lireResistances(form) ?? f.resistances,
        capacites: g("capacites") || "", description: g("description") || "", notes: g("notes") || "", sbire: fd.get("sbire") === "on",
        ...Object.fromEntries(POUR_JOUER.map(([k]) => [k, (g(k) || "").trim()])),
      };
    };
    form.onsubmit = async e => {
      e.preventDefault();
      const d = lire();
      if (!d.nom) { toast("Le nom est obligatoire.", true); form.nom.focus(); return; }
      const pleine = jauges.find(j => { const x = d.ressources?.[j.cle]; return x && x.actuel > x.max; });
      if (pleine) { toast(`Jauge « ${pleine.nom} » : la valeur actuelle dépasse le maximum.`, true); return; }
      const sansDiff = d.attaques.find(a => a.zone?.sauvegarde && !a.zone.difficulte);
      if (sansDiff) { toast(`Zone de « ${sansDiff.nom} » : donnez la difficulté de la sauvegarde.`, true); return; }
      delete d.id; delete d.modifie; delete d.inconnues;
      try {
        const r = estNouveau ? await api("POST", "/api/bestiaire", d) : await api("PUT", `/api/bestiaire/${f.id}`, d);
        toast(estNouveau ? "Monstre créé." : "Monstre enregistré."); await charger(); ouvrir(r); aller(r.id);
      } catch (err) { toast(err.message, true); }
    };
    if (!estNouveau) {
      $("#b-dup", fiche).onclick = () => ouvrir({ ...lire(), id: undefined, nom: lire().nom + " (copie)" }, true);
      armer($("#b-suppr", fiche), "Confirmer la suppression", () => supprimer(f));
    } else form.nom.focus();
  }

  // ---------------------------------------------------------------- import
  const importer = $("#b-importer", el);
  if (importer) importer.onclick = async () => {
    const fichier = $("#b-fichier", el).files[0], msg = $("#b-import-msg", el);
    if (!fichier) { toast("Choisissez d'abord un fichier.", true); return; }
    let contenu;
    try { contenu = JSON.parse(await fichier.text()); } catch { toast("Ce fichier n'est pas un JSON valide.", true); return; }
    msg.textContent = "Import en cours…";
    try {
      const d = await api("POST", "/api/bestiaire/import", contenu);
      msg.innerHTML = `${d.crees} ajouté${d.crees > 1 ? "s" : ""}, ${d.mis_a_jour} mis à jour${d.rejets.length ? `, ${d.rejets.length} rejeté${d.rejets.length > 1 ? "s" : ""} :<br>` + d.rejets.slice(0, 10).map(x => `ligne ${esc(x.ligne)} ${esc(x.nom || "")} : ${esc(x.motif)}`).join("<br>") : "."}`;
      toast("Import terminé.");
      await charger();
    } catch (e) { msg.textContent = ""; toast(e.message, true); }
  };

  const nouveau = $("#b-nouveau", el);
  if (nouveau) nouveau.onclick = () => { ouvrir(vide(), true); aller(); };
  $("#b-liste", el).onclick = e => {
    const b = e.target.closest("[data-id]");
    const m = b && data.find(x => x.id === +b.dataset.id);
    if (m) { ouvrir(m); aller(m.id); }
  };

  await charger();
  if (arg === "nouveau" && !lecture) ouvrir(vide(), true);
  else if (arg) { const m = data.find(x => x.id === +arg); if (m) ouvrir(m); }
}
