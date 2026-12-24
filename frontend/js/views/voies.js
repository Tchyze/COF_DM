// Voies, profils et peuples de l'univers : liste filtrée et éditeur, dans la partie « Règles » du
// menu (et depuis Paramètres → Bestiaire et règles). Aucun contenu n'est fourni : le MJ saisit ou importe le sien. L'étiquette
// (officielle ou maison) sert à trier, elle ne verrouille rien.
import { $, $$, esc, api, toast, armer } from "../ui.js";
import { editeurEffet, texteEffet, reposDesRegles } from "../effets.js";
import { poserRegles, cibles, court, nomCible } from "../regles.js";
import { lireFormule, ecrireFormule, effetAncien, effetPack, cibleLien } from "../parcours.js";
import { cle } from "../capacites.js";
import { champsZone, lireZone, poserZone, montrerJetZone, texteZone } from "../zone.js";
import { champsDegats, lireDegats, poserDegats, selectBonus } from "../degats.js";

// genre : [nom d'un élément, titre de l'onglet, féminin]
const GENRES = { voies: ["voie", "Voies", true], profils: ["profil", "Profils", false], peuples: ["peuple", "Peuples", false] };
const ACTIONS = [["", "Pas d'action en combat"], ["sort", "Sort"], ["attaque", "Attaque spéciale"], ["soin", "Soin"], ["etat", "État"], ["autre", "Autre action"]];
const RANGS_MAX = 20;

const opts = (liste, val) => liste.map(([v, l]) => `<option value="${esc(v)}"${v === (val ?? "") ? " selected" : ""}>${esc(l)}</option>`).join("");
const pluriel = (n, mot) => `${n} ${mot}${n > 1 ? "s" : ""}`;

// le champ de la fiche PJ que remplit un type de parcours, et l'onglet qui le montre
const CHAMP = { voies: "", profils: "metier", peuples: "origine" };

export async function mount(el, arg) {
  const genre = GENRES[arg] ? arg : "voies", [unite, , fem] = GENRES[genre];
  const un = fem ? "une" : "un", nouv = fem ? "Nouvelle" : "Nouveau", aucun = fem ? "Aucune" : "Aucun";
  const lecture = !!window.cofAcces?.lecture_seule; // auditeur : consulter sans modifier
  let P = {};
  try { P = await api("GET", "/api/pack"); } catch { /* sans pack : rien à éditer */ }
  const pack = P.pack || null;
  poserRegles(pack, P.combat);
  const types = (pack?.parcours?.types || []).filter(t => (t.champ_pj || "") === CHAMP[genre]);
  const typesVoie = (pack?.parcours?.types || []).filter(t => !t.champ_pj);
  const typeMetier = (pack?.parcours?.types || []).find(t => t.champ_pj === "metier");
  const repos = await reposDesRegles();
  const etats = (pack?.combat?.etats || []).map(e => [e.cle, e.nom]);
  const caracs = pack?.caracteristiques || [];
  const attaques = [["", "Pas de jet d'attaque"], ...(pack?.attaques || []).map(a => [a.cle, a.nom])];
  // une action coûte la première ressource qui n'est pas la vie, plus celles qu'elle cite déjà
  const ressources = pack?.ressources || [];
  const ressourceCout = ressources.find(r => r.role !== "vie");
  // ce qu'un bonus permanent peut augmenter
  const CIBLES = cibles();
  const rangsDefaut = Math.min(RANGS_MAX, types[0]?.rang_max || 5);
  const PAR = [["combat", "par combat"], ["jour", "par jour"], ...repos.map(r => [`repos:${r.cle}`, `par ${r.nom.toLowerCase()}`]), ["main", "à remettre à zéro à la main"]];
  let tousElements = [], sel = null, filtre = { q: "", etiquette: "" };

  const vide = () => ({ type: types[0]?.cle || "", nom: "", ref: "", etiquette: "maison", description: "", livre: "", page: 0,
    rangs: genre === "voies" ? Array.from({ length: rangsDefaut }, () => ({ nom: "", texte: "" })) : [] });
  const duGenre = () => tousElements.filter(e => types.some(t => t.cle === e.type));
  const nomType = cle => (pack?.parcours?.types || []).find(t => t.cle === cle)?.nom || cle;
  const liees = x => (x.liens || []).filter(l => typesVoie.some(t => l.startsWith(t.cle + ":"))).map(cibleLien);
  const nomLie = c => tousElements.find(e => e.ref === c)?.nom || c;

  el.innerHTML = `
    <div class="entete"><h1>Voies, profils et peuples</h1><span class="sp"></span>
      ${lecture || !types.length ? "" : `<button class="primary" id="v-nouveau">＋ ${nouv} ${unite}</button>`}</div>
    <div class="ligne" role="tablist" style="margin-bottom:12px">${Object.entries(GENRES).map(([k, [, titre]]) =>
      `<a href="#/voies/${k}" role="tab" aria-selected="${k === genre}"><button class="${k === genre ? "primary" : ""}">${titre}</button></a>`).join("")}</div>
    <div class="bst">
      <section class="panneau colonne" style="gap:8px">
        <input type="search" id="v-q" placeholder="${genre === "voies" ? "Nom de la voie ou d'une capacité…" : "Nom…"}" aria-label="Rechercher">
        <select id="v-etiquette" aria-label="Étiquette"><option value="">Officielles et maison</option><option value="officielle">Officielles</option><option value="maison">Maison</option></select>
        <p class="hint" id="v-compte"></p>
        <div class="bst-liste" id="v-liste"></div>
      </section>
      <section class="panneau" id="v-fiche"><p class="vide">Choisissez ${un} ${unite} dans la liste${lecture ? "" : ` ou créez-en ${un}`}.</p></section>
    </div>`;
  const fiche = $("#v-fiche", el);
  $("#v-q", el).oninput = e => { filtre.q = e.target.value; rendreListe(); };
  $("#v-etiquette", el).onchange = e => { filtre.etiquette = e.target.value; rendreListe(); };
  if ($("#v-nouveau", el)) $("#v-nouveau", el).onclick = () => { sel = null; rendreListe(); formulaire(vide(), []); };
  if (!pack) fiche.innerHTML = `<p class="vide">Cet univers n'a pas de pack système : importez-en un dans <a href="#/parametres/biblio">Paramètres → Bestiaire et règles</a>.</p>`;

  async function charger() {
    try { tousElements = (await api("GET", "/api/pack/parcours")).elements; } catch (e) { toast(e.message, true); }
    rendreListe();
  }

  function rendreListe() {
    const tous = duGenre(), mots = filtre.q.trim().toLowerCase().split(/\s+/).filter(Boolean);
    const l = tous.filter(x => (!filtre.etiquette || x.etiquette === filtre.etiquette) &&
      mots.every(m => [x.nom, ...(x.rangs || []).map(c => c.nom)].join(" ").toLowerCase().includes(m)));
    $("#v-compte", el).textContent = `${pluriel(l.length, unite)}${l.length !== tous.length ? ` sur ${tous.length}` : ""}`;
    $("#v-liste", el).innerHTML = l.length ? l.map(x => `
      <button type="button" class="${x.id === sel ? "actif" : ""}" data-id="${x.id}">
        <span class="t"><b>${esc(x.nom)}</b> <span class="badge">${esc(x.etiquette)}</span>${genre === "voies" ? `<span class="nc">${esc(nomType(x.type))}</span>` : ""}</span>
        <span class="hint">${genre === "voies" ? (x.rangs || []).map(c => c.nom).filter(Boolean).map(esc).join(" · ") || "Aucune capacité nommée"
          : liees(x).map(nomLie).map(esc).join(" · ") || "Aucune voie"}</span>
      </button>`).join("")
      : `<p class="vide">${tous.length ? "Rien ne correspond aux filtres." : !types.length ? `${aucun} ${unite} : <a href="#/parametres/biblio">importez un pack système</a>.` : `${aucun} ${unite}. Importez un fichier depuis Paramètres → Bestiaire et règles${lecture ? "" : `, ou créez-en ${un}`}.`}</p>`;
    $$("#v-liste [data-id]", el).forEach(b => b.onclick = () => ouvrir(+b.dataset.id));
  }

  async function ouvrir(id) {
    try {
      const d = await api("GET", `/api/pack/parcours/${id}`);
      sel = id; rendreListe();
      formulaire(d.element, d.utilisee_par);
    } catch (e) { toast(e.message, true); }
  }

  // ---------------------------------------------------------------- formulaire
  const champ = (nom, html, plus = "") => `<label class="champ"${plus}><span>${nom}</span>${html}</label>`;
  const texte = (nom, k, v, plus = "") => champ(nom, `<input data-k="${k}" value="${esc(v ?? "")}" ${plus}>`);
  const zone = (nom, k, v, lignes = 3) => champ(nom, `<textarea data-k="${k}" rows="${lignes}">${esc(v ?? "")}</textarea>`);
  const choix = (nom, k, liste, v) => champ(nom, `<select data-k="${k}">${opts(liste, v)}</select>`);

  // Une ligne de bonus : des cases quand la formule se relit, sinon la formule écrite. La formule
  // d'origine est gardée tant que rien ne change.
  const lireCases = r => ({ valeur: +$("[data-b=valeur]", r).value || 0, par_rang: $("[data-b=par_rang]", r).checked,
    niveau: $("[data-b=niveau]", r).checked, carac: $("[data-b=carac]", r).value });
  const formuleLigne = r => {
    if ($("[data-b=brut]", r).checked) return $("[data-b=formule]", r).value.trim();
    const cases = lireCases(r);
    return r.dataset.formule && JSON.stringify(cases) === r.dataset.cases ? r.dataset.formule : ecrireFormule(cases);
  };

  function ligneBonus(b = { cible: CIBLES[0]?.[0] || "", valeur: "1" }) {
    const lu = lireFormule(b.valeur), v = lu || { valeur: 0, par_rang: false, niveau: false, carac: "" };
    const liste = CIBLES.some(([k]) => k === b.cible) ? CIBLES : [...CIBLES, [b.cible, nomCible(b.cible)]];
    const noms = caracs.map(c => [c.cle, `+ mod. ${court(c)}`]);
    if (v.carac && !noms.some(([k]) => k === v.carac)) noms.push([v.carac, `+ mod. ${v.carac}`]);
    return `<div class="v-bonus" data-formule="${esc(b.valeur)}" data-cases="${esc(JSON.stringify({ valeur: v.valeur, par_rang: v.par_rang, niveau: v.niveau, carac: v.carac }))}">
      ${selectBonus(`data-b="cible" aria-label="Ce qui augmente"`, liste, b.cible)}
      <span data-cases-zone${lu ? "" : " hidden"}>
        <input data-b="valeur" type="number" value="${esc(v.valeur)}" aria-label="Valeur" style="width:5em">
        <label class="hint"><input type="checkbox" data-b="par_rang"${v.par_rang ? " checked" : ""}> × rang</label>
        <label class="hint"><input type="checkbox" data-b="niveau"${v.niveau ? " checked" : ""}> + niveau</label>
        <select data-b="carac" aria-label="Plus le modificateur de">${opts([["", "+ mod. : aucun"], ...noms], v.carac)}</select></span>
      <input data-b="formule" value="${esc(b.valeur)}" aria-label="Formule du bonus" style="width:14em;max-width:100%"${lu ? " hidden" : ""}>
      <span class="hint" data-aide style="flex-basis:100%"${lu ? " hidden" : ""}>Accepté aujourd'hui : un nombre, ou un nombre × rang (2, ou 2 * rang), plus niveau et mod.${esc(caracs[0]?.cle || "x")} si voulu.</span>
      <label class="hint" title="Écrire la formule soi-même"><input type="checkbox" data-b="brut"${lu ? "" : " checked"}> formule</label>
      <button type="button" class="ghost petit" data-retirer-bonus aria-label="Retirer le bonus">✕</button></div>`;
  }

  // passer des cases à la formule et inversement, sans rien perdre
  function basculer(r) {
    const brut = $("[data-b=brut]", r), texte = $("[data-b=formule]", r);
    if (brut.checked) {
      const cases = lireCases(r);
      texte.value = r.dataset.formule && JSON.stringify(cases) === r.dataset.cases ? r.dataset.formule : ecrireFormule(cases);
    } else {
      const v = lireFormule(texte.value);
      if (!v) { brut.checked = true; toast("Les cases ne savent pas dire cette formule : elle reste écrite.", true); return; }
      const sel = $("[data-b=carac]", r);
      if (v.carac && ![...sel.options].some(o => o.value === v.carac)) sel.add(new Option("+ mod. " + v.carac, v.carac));
      $("[data-b=valeur]", r).value = v.valeur; $("[data-b=par_rang]", r).checked = v.par_rang;
      $("[data-b=niveau]", r).checked = v.niveau; sel.value = v.carac;
      r.dataset.formule = texte.value.trim(); r.dataset.cases = JSON.stringify(lireCases(r));
    }
    $("[data-cases-zone]", r).hidden = brut.checked;
    texte.hidden = !brut.checked;
    $("[data-aide]", r).hidden = !brut.checked;
  }

  function blocRang(c, r) {
    const a = c.action || {}, u = c.utilisations;
    const liste = [["", "Aucun état"], ...etats];
    if (a.etat && !etats.some(([k]) => k === a.etat)) liste.push([a.etat, a.etat]);
    const effet = texteEffet(effetAncien(c.effet), repos);
    const couts = [...new Set([...(ressourceCout ? [ressourceCout.cle] : []), ...Object.keys(a.cout || {})])];
    return `<details class="v-rang" data-r="${r}"${c.nom ? "" : " open"}>
      <summary><b>Rang ${r + 1}</b> <span class="v-rang-nom">${esc(c.nom || "")}</span></summary>
      <div class="colonne" style="gap:8px;margin-top:8px">
        <div class="ligne">${champ("Nom", `<input data-c="nom" value="${esc(c.nom || "")}">`, ' style="flex:1;min-width:12em"')}
          <label class="hint"><input type="checkbox" data-c="limitee"${c.limitee ? " checked" : ""}> Action limitée (L)</label>
          <label class="hint"><input type="checkbox" data-c="sort"${c.sort ? " checked" : ""}> Sort (*)</label></div>
        ${champ("Texte", `<textarea data-c="texte" rows="3">${esc(c.texte || "")}</textarea>`)}
        <div><b class="hint">Bonus permanents</b> <span class="hint">ajoutés à la feuille quand le PJ a ce rang</span></div>
        <div class="colonne v-bonus-liste" style="gap:4px">${(c.bonus || []).map(ligneBonus).join("")}</div>
        <div><button type="button" class="petit" data-ajouter-bonus>＋ Bonus</button></div>
        <div class="ligne">${champ("En combat", `<select data-a="genre">${opts(ACTIONS, a.genre)}</select>`)}</div>
        <div class="bst-grille v-action"${a.genre ? "" : " hidden"}>
          ${couts.map(k => champ(`Coût en ${esc(nomCible(k))}`, `<input data-cout="${esc(k)}" type="number" min="0" value="${esc(Object.hasOwn(a.cout || {}, k) ? a.cout[k] : 0)}">`)).join("")}
          ${champ("Jet d'attaque", `<select data-a="attaque">${opts(attaques, a.attaque)}</select>`)}
          ${champ("Bonus au jet", `<input data-a="bonus" type="number" value="${esc(a.bonus ?? 0)}">`)}
          ${champ("Dégâts", `<input data-a="degats" value="${esc(a.degats || "")}" placeholder="1d6">`)}
          ${champ("Soin", `<input data-a="soin" value="${esc(a.soin || "")}" placeholder="1d8">`)}
          ${champ("État", `<select data-a="etat">${opts(liste, a.etat)}</select>`)}
          <div style="grid-column:1/-1">${champsDegats(a, { p: pack, defaut: "Par défaut" })}</div>
          <div style="grid-column:1/-1">${champsZone(a.zone, { p: pack, attaque: !!a.attaque })}</div>
        </div>
        <details class="ef-details"${c.effet ? " open" : ""}><summary>Quand le PJ l'utilise${effet ? ` : ${esc(effet)}` : ` <span class="hint">effet immédiat, bonus temporaire, effet à chaque tour</span>`}</summary>
          <div data-effet></div></details>
        <div class="ligne">${champ("Utilisations", `<input data-u="fois" type="number" min="1" max="99" value="${esc(u?.fois ?? "")}" placeholder="sans limite" style="width:8em">`)}
          ${champ("fois", `<select data-u="par">${opts(PAR, u?.par || "combat")}</select>`)}</div>
      </div></details>`;
  }

  // ---------------------------------------------------------------- mentions et champs proposés
  const ligneInfo = (i = { nom: "", texte: "" }) => `<div class="v-info ligne">
      <input data-i="nom" value="${esc(i.nom)}" placeholder="Intitulé" aria-label="Intitulé de la mention" style="width:11em">
      <input data-i="texte" value="${esc(i.texte)}" aria-label="Texte de la mention" style="flex:1;min-width:10em">
      <button type="button" class="ghost petit" data-retirer-info aria-label="Retirer la mention">✕</button></div>`;

  // la valeur qu'un élément propose pour un champ de la feuille (vide : il n'en propose pas)
  function champPropose(c, v) {
    const attr = `data-f="${esc(c.cle)}"`;
    if (c.genre === "nombre") return champ(esc(c.nom), `<input ${attr} type="number" value="${esc(v ?? "")}">`);
    let choixC = null;
    if (c.genre === "de") choixC = (c.options || []).map(o => [o, o]);
    if (c.genre === "carac") choixC = (c.options?.length ? c.options : caracs.map(x => x.cle)).map(k => [k, caracs.find(x => x.cle === k)?.abrege || k]);
    if (!choixC?.length) return champ(esc(c.nom), `<input ${attr} value="${esc(v ?? "")}">`);
    if (v && !choixC.some(([k]) => k === v)) choixC.push([v, v]);
    return champ(esc(c.nom), `<select ${attr}>${opts([["", "—"], ...choixC], v)}</select>`);
  }

  function formulaire(x, utilisee) {
    const nouveau = !x.id;
    const usage = utilisee?.length ? `<p class="hint">${genre === "voies" ? "Sur la feuille de" : "Fiche de"} : ${utilisee.map(u =>
      `<a href="#/f/${u.id}">${esc(u.nom)}</a>${genre === "voies" ? ` (rang ${u.rang})` : ""}`).join(", ")}.</p>` : "";
    const commun = `
      <div class="bst-grille">${genre === "voies" ? champ("Type", `<select data-k="type"${nouveau ? "" : " disabled"}>${opts(types.map(t => [t.cle, t.nom]), x.type)}</select>`) : ""}
        ${texte("Livre", "livre", x.livre)}${texte("Page", "page", x.page || "", 'type="number" min="0"')}</div>`;
    const mentions = `
      <div><b class="hint">Mentions</b> <span class="hint">texte libre affiché avec l'élément</span></div>
      <div class="colonne" style="gap:4px" id="v-infos">${(x.infos || []).map(ligneInfo).join("")}</div>
      <div><button type="button" class="petit" id="v-info-plus">＋ Mention</button></div>`;
    const voiesLiees = zone("Voies", "voies", liees(x).join("\n"), 4).replace("<span>Voies</span>", "<span>Voies <small>une par ligne</small></span>");
    let corps;
    if (genre === "voies") corps = `${commun}
      ${typeMetier ? texte("Profils", "profils", (x.liens || []).filter(l => l.startsWith(typeMetier.cle + ":")).map(cibleLien).join(", "), 'placeholder="Séparés par des virgules"') : ""}
      ${mentions}
      ${zone("Description", "description", x.description, 2)}
      <h3>Rangs</h3>
      <div class="colonne" style="gap:6px" id="v-rangs">${(x.rangs || []).map(blocRang).join("")}</div>
      <div class="ligne"><button type="button" class="petit" id="v-rang-plus">＋ Rang</button><button type="button" class="petit ghost" id="v-rang-moins">Retirer le dernier rang</button></div>`;
    else if (genre === "profils") corps = `${commun}
      ${(pack?.champs || []).length ? `<div class="bst-grille">${pack.champs.map(c => champPropose(c, x.champs?.[c.cle])).join("")}</div>` : ""}
      ${mentions}
      ${voiesLiees}
      ${zone("Description", "description", x.description)}`;
    else corps = `
      <div><b class="hint">Modificateurs</b> <span class="hint">affichés et proposés à la création d'un PJ, jamais ajoutés d'office à une feuille</span></div>
      <div class="bst-grille">${caracs.map(c => champ(esc(c.abrege || c.nom), `<input data-m="${esc(c.cle)}" type="number" value="${esc(x.modificateurs?.[c.cle] ?? 0)}">`)).join("")}</div>
      ${commun}
      ${mentions}
      ${voiesLiees}
      ${zone("Description", "description", x.description)}`;
    fiche.innerHTML = `<form id="v-form" class="colonne" style="gap:10px" novalidate>
      <fieldset class="colonne" style="gap:10px;border:0;padding:0;margin:0"${lecture ? " disabled" : ""}>
        <div class="ligne"><h2 style="flex:1;margin:0">${nouveau ? `${nouv} ${unite}` : esc(x.nom)}</h2>${x.etiquette ? `<span class="badge">${esc(x.etiquette)}</span>` : ""}</div>
        ${usage}
        <div class="bst-grille">${texte("Nom", "nom", x.nom, "required")}${choix("Étiquette", "etiquette", [["officielle", "Officielle"], ["maison", "Maison"]], x.etiquette || "maison")}
          ${texte("Référence", "ref", x.ref, 'title="Identifiant stable, qui sert à reconnaître l\'élément d\'un fichier à l\'autre" placeholder="facultative"')}</div>
        ${corps}
      </fieldset>
      ${lecture ? "" : `<div class="ligne"><button type="submit" class="primary">Enregistrer</button>
        ${nouveau ? "" : `<button type="button" class="danger" id="v-retirer">Retirer</button>`}</div>`}
      <div id="v-msg" class="alerte" hidden></div>
    </form>`;
    if (lecture) return;
    if (genre === "voies") armerRangs(x);
    $("#v-info-plus", fiche).onclick = () => $("#v-infos", fiche).insertAdjacentHTML("beforeend", ligneInfo());
    $("#v-infos", fiche).onclick = e => e.target.closest("[data-retirer-info]")?.closest(".v-info").remove();
    const retirer = $("#v-retirer", fiche);
    if (retirer) {
      if (genre === "voies" && utilisee?.length) retirer.title = `${pluriel(utilisee.length, "feuille")} en ${utilisee.length > 1 ? "gardent" : "garde"} une copie, qui devient une voie libre.`;
      armer(retirer, genre === "voies" && utilisee?.length ? `Confirmer (${pluriel(utilisee.length, "feuille")} en ${utilisee.length > 1 ? "gardent" : "garde"} une copie)` : "Confirmer", async () => {
        try {
          await api("DELETE", `/api/pack/parcours/${x.id}`);
          toast(`« ${x.nom} » retiré${genre === "voies" ? "e" : ""} de la bibliothèque.`);
          sel = null; fiche.innerHTML = `<p class="vide">Choisissez ${un} ${unite} dans la liste.</p>`; charger();
        } catch (e) { toast(e.message, true); }
      });
    }
    $("#v-form", fiche).onsubmit = async e => {
      e.preventDefault();
      const corpsElement = lire(x);
      try {
        const d = nouveau ? await api("POST", "/api/pack/parcours", corpsElement) : await api("PUT", `/api/pack/parcours/${x.id}`, corpsElement);
        toast("Enregistré.");
        await charger();
        await ouvrir(d.element.id);
        if (d.avertissements?.length) {
          const m = $("#v-msg", fiche);
          m.hidden = false;
          m.innerHTML = `Bonus à vérifier : ces feuilles ont déjà une valeur saisie à la main au même endroit, qui risque de compter deux fois.<ul>${d.avertissements.map(a =>
            `<li><a href="#/f/${a.id}">${esc(a.nom)}</a> : « ${esc(a.capacite)} » et ${esc(a.champ)}</li>`).join("")}</ul>`;
          m.scrollIntoView({ block: "nearest" });
        }
      } catch (err) { toast(err.message, true); }
    };
  }

  // l'effet d'une capacité : sa saisie, montée dans chaque rang. initial : ce qu'elle rend sans
  // qu'on y touche, pour garder alors l'effet du pack tel quel.
  const monterEffet = (b, effet) => {
    b.effet = editeurEffet($("[data-effet]", b), effetAncien(effet), { capacite: true });
    b.effetPack = effet;
    reposDesRegles().then(() => { b.initial = JSON.stringify(b.effet.valeur()); });
  };

  function armerRangs(x) {
    const rangs = $("#v-rangs", fiche);
    const max = types.find(t => t.cle === x.type)?.rang_max || RANGS_MAX;
    $$(".v-rang", rangs).forEach((b, r) => { b.actionAvant = x.rangs?.[r]?.action; monterEffet(b, x.rangs?.[r]?.effet); });
    rangs.onclick = e => {
      if (e.target.closest("[data-ajouter-bonus]")) e.target.closest(".v-rang").querySelector(".v-bonus-liste").insertAdjacentHTML("beforeend", ligneBonus());
      const r = e.target.closest("[data-retirer-bonus]");
      if (r) r.closest(".v-bonus").remove();
    };
    rangs.onchange = e => {
      if (e.target.dataset.a === "genre") e.target.closest(".v-rang").querySelector(".v-action").hidden = !e.target.value;
      if (e.target.dataset.a === "attaque") montrerJetZone(e.target.closest(".v-rang"), !!e.target.value);
      if (e.target.dataset.b === "brut") basculer(e.target.closest(".v-bonus"));
    };
    rangs.oninput = e => {
      if (e.target.dataset.c === "nom") e.target.closest(".v-rang").querySelector(".v-rang-nom").textContent = e.target.value;
    };
    $("#v-rang-plus", fiche).onclick = () => {
      const n = $$(".v-rang", rangs).length;
      if (n >= max) { toast(`${max} rangs au plus.`, true); return; }
      rangs.insertAdjacentHTML("beforeend", blocRang({ nom: "", texte: "" }, n));
      monterEffet($$(".v-rang", rangs).at(-1));
    };
    $("#v-rang-moins", fiche).onclick = () => {
      const l = $$(".v-rang", rangs);
      if (l.length > 1) l.at(-1).remove(); else toast("Une voie a au moins un rang.", true);
    };
  }

  function lireRang(b) {
    const c = { nom: $("[data-c=nom]", b).value.trim(), texte: $("[data-c=texte]", b).value.trim(),
      limitee: $("[data-c=limitee]", b).checked, sort: $("[data-c=sort]", b).checked };
    const bonus = $$(".v-bonus", b).map(r => ({ cible: $("[data-b=cible]", r).value, valeur: formuleLigne(r) })).filter(x => x.cible);
    if (bonus.length) c.bonus = bonus;
    const genreA = $("[data-a=genre]", b).value;
    if (genreA) {
      const v = k => $(`[data-a=${k}]`, b).value.trim();
      const cout = Object.fromEntries($$("[data-cout]", b).map(i => [i.dataset.cout, +i.value]).filter(([, n]) => n));
      c.action = { genre: genreA, cout: Object.keys(cout).length ? cout : undefined, attaque: v("attaque") || undefined, bonus: +v("bonus") || 0,
        degats: v("degats") || undefined, soin: v("soin") || undefined, etat: v("etat") || undefined };
      poserDegats(Object.assign(c.action, { type_degats: b.actionAvant?.type_degats, parts: b.actionAvant?.parts }), lireDegats(b));
      poserZone(Object.assign(c.action, { zone: b.actionAvant?.zone }), lireZone(b));
    }
    const fois = +$("[data-u=fois]", b).value;
    if (fois) c.utilisations = { fois, par: $("[data-u=par]", b).value };
    const effet = b.effet?.valeur();
    if (b.effetPack && JSON.stringify(effet) === b.initial) c.effet = b.effetPack;
    else if (effet) c.effet = effetPack(effet);
    return c;
  }

  // un lien vers une voie : celui d'origine si la cible n'a pas changé, sinon le type de la voie citée
  function lienVoie(x, cible) {
    const garde = (x.liens || []).find(l => cibleLien(l) === cible && typesVoie.some(t => l.startsWith(t.cle + ":")));
    if (garde) return garde;
    const voie = tousElements.find(e => typesVoie.some(t => t.cle === e.type) && (e.ref === cible || cle(e.nom) === cle(cible)));
    return `${voie?.type || typesVoie[0].cle}:${cible}`;
  }

  // l'élément tel que le formulaire le décrit (ce que le formulaire ne montre pas est gardé)
  function lire(x) {
    const out = { ...x };
    delete out.id;
    const k = nom => $(`[data-k=${nom}]`, fiche)?.value.trim();
    for (const nom of ["nom", "ref", "etiquette", "description", "livre"]) out[nom] = k(nom) ?? out[nom];
    out.type = k("type") || out.type;
    out.page = +k("page") || 0;
    out.infos = $$(".v-info", fiche).map(l => ({ nom: $("[data-i=nom]", l).value.trim(), texte: $("[data-i=texte]", l).value.trim() })).filter(i => i.nom || i.texte);
    const liens = x.liens || [];
    if (genre === "voies") {
      if (typeMetier) {
        const prefixe = typeMetier.cle + ":";
        out.liens = [...liens.filter(l => !l.startsWith(prefixe)), ...(k("profils") || "").split(",").map(s => s.trim()).filter(Boolean).map(s => prefixe + s)];
      }
      out.rangs = $$(".v-rang", fiche).map(lireRang);
    } else {
      const voiesL = (k("voies") || "").split("\n").map(s => s.trim()).filter(Boolean);
      const autres = liens.filter(l => !typesVoie.some(t => l.startsWith(t.cle + ":")));
      out.liens = [...autres, ...(typesVoie.length ? voiesL.map(c => lienVoie(x, c)) : [])];
      if (genre === "peuples") out.modificateurs = Object.fromEntries(caracs.map(c => [c.cle, +$(`[data-m="${c.cle}"]`, fiche).value || 0]).filter(([, n]) => n));
      else {
        out.champs = { ...x.champs };
        for (const i of $$("[data-f]", fiche)) {
          const nombre = pack.champs.find(c => c.cle === i.dataset.f)?.genre === "nombre";
          if (i.value.trim() === "") delete out.champs[i.dataset.f]; else out.champs[i.dataset.f] = nombre ? +i.value : i.value.trim();
        }
      }
    }
    for (const nom of ["infos", "liens", "rangs"]) if (!out[nom]?.length) delete out[nom];
    for (const nom of ["champs", "modificateurs"]) if (out[nom] && !Object.keys(out[nom]).length) delete out[nom];
    return out;
  }

  await charger();
}
