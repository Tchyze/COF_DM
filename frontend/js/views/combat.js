// Combat (repris de tracker_COF) : liste des combats et écran de jeu, suivi en temps réel. Le
// serveur fait foi : chaque action part en POST, l'état revient par la réponse et par le WebSocket.
// Tout ce qui est du jeu (dés, attaques, valeurs, ressources, états, dépenses) vient de « combat » dans
// GET /api/pack ; sans pack, l'application en donne une version minimale.
import { $, $$, esc, api, toast, armer, lien, dialogue, copier } from "../ui.js";
import { editeurEffet, texteActif, texteDuree } from "../effets.js";
import { poserRegles, propre, caracsMonstre, profilMonstre, nomAttaque, typesDegats, nomType, lireMonnaies } from "../regles.js";
import { texteDm, texteRelance, texteResistances, texteValeurs } from "../degats.js";
import { maxZone, texteZone } from "../zone.js";
import { zoneCombat, signature } from "../zone-combat.js";
import { formulaireTest, champMontant, lireMontant, corpsReserve } from "../essais.js";
import { aDesFaces, choixDes, champsParametres, desSortis, lireChoix, lireFaces, lireParametres, lireRelances, poserFaces, poserRelances, texteEffets, vueReserves } from "../des-pack.js";
import { libelleJet, desASaisir, lireDes, aideDepense } from "../jets-choix.js";
import { casesVariantes, champsMontants, direAnnulees, lireMontants, variantesCochees } from "../demandes.js";
import { recapHTML, recapMarkdown } from "../recap.js";
import { actif as fonctionActive } from "../schema.js";
import { texteButin } from "../composants.js";
import { listeALaMain } from "../a-la-main.js";

const md = s => esc(s).replace(/\*\*(.+?)\*\*/g, "<b>$1</b>");
const CAMP = { pj: "PJ", allie: "Allié", ennemi: "Ennemi" };
const signe = n => (n >= 0 ? "+" : "−") + Math.abs(n);
const lectureSeule = () => !!window.cofAcces?.lecture_seule;

/** Remplace le contenu d'un élément en gardant la saisie et le focus des champs qui ont un id. */
function patch(el, html) {
  const vals = {};
  $$("input[id],select[id],textarea[id]", el).forEach(i => { vals[i.id] = i.type === "checkbox" ? i.checked : i.value; });
  const focus = document.activeElement && el.contains(document.activeElement) ? document.activeElement.id : null;
  el.innerHTML = html;
  for (const [id, v] of Object.entries(vals)) {
    const i = el.querySelector("#" + CSS.escape(id));
    if (!i || i.dataset.keep === "no") continue;
    if (i.type === "checkbox") i.checked = v; else if (i.tagName !== "SELECT") i.value = v;
  }
  if (focus) { const f = el.querySelector("#" + CSS.escape(focus)); if (f) f.focus(); }
}

/** Lance un combat et dit ce qui n'a pas pu y entrer. Renvoie son résumé. */
export async function lancerCombat(corps) {
  const r = await api("POST", "/api/combats", corps);
  if (r.absents?.length) toast("Restés hors du combat : " + r.absents.join(" ; ") + ".", true);
  return r.combat;
}

export async function mount(el, arg) {
  if (arg) {
    el.innerHTML = `<div class="combat-hote page"></div>`;
    return ecran($(".combat-hote", el), +arg);
  }
  return liste(el);
}

/* ------------------------------------------------------------ liste */
async function liste(el) {
  let combats = [], rencontres = [], campagnes = [];
  try {
    [combats, rencontres, campagnes] = await Promise.all([api("GET", "/api/combats"), api("GET", "/api/entites?type=rencontre"), api("GET", "/api/entites?type=campagne")]);
  } catch (e) { toast(e.message, true); }
  const date = t => t ? new Date(t * 1000).toLocaleString("fr-FR", { dateStyle: "short", timeStyle: "short" }) : "";
  const lecture = lectureSeule();
  el.innerHTML = `
    <div class="combat liste"><div class="col">
      ${lecture ? "" : `<section class="panel">
        <h1>Nouveau combat</h1>
        <div class="row">
          <label>Rencontre préparée<select id="nRen"><option value="">Aucune : combat improvisé</option>${rencontres.map(r => `<option value="${r.id}">${esc(r.nom)}</option>`).join("")}</select></label>
          <label>PJ de la campagne<select id="nCamp"><option value="">Celle de la rencontre, sinon aucun PJ</option>${campagnes.map(c => `<option value="${c.id}">${esc(c.nom)}</option>`).join("")}</select></label>
          <label>Nom (facultatif)<input id="nNom" placeholder="Nom de la rencontre par défaut"></label>
        </div>
        <p class="hint">Une rencontre amène ses créatures, ses PNJ présents qui ont un profil de combat et les PJ en jeu de sa campagne. Un PJ entre en combat avec sa feuille de personnage.</p>
        <div><button class="primary big" id="nGo">Lancer le combat</button></div>
      </section>`}
      <section class="panel">
        <div class="panel-head"><h2>Combats</h2><button class="ghost" id="lAff" title="Afficheur de table : une seconde fenêtre à placer sur la télé">📺 Afficheur</button></div>
        <div class="cards" id="cards">${combats.length ? combats.map(c => `
          <article class="ccard${c.termine ? " done" : ""}">
            <h3>${esc(c.nom)}</h3>
            <p class="hint">${c.termine ? ({ victoire: "Victoire", defaite: "Défaite" }[c.issue] || "Terminé") : "En cours"} · round ${c.round} · ${c.pj} PJ, ${c.ennemis} adversaire${c.ennemis > 1 ? "s" : ""} debout</p>
            <p class="hint">Dernière action : ${date(c.updated)}</p>
            <div class="actions-bar"><button class="${c.termine ? "" : "primary"}" data-open="${c.id}">${c.termine ? "Revoir" : lecture ? "Suivre" : "Reprendre"}</button><span class="sp"></span>${lecture ? "" : `<button class="danger" data-del="${c.id}">Supprimer</button>`}</div>
          </article>`).join("") : `<p class="empty">Aucun combat pour l'instant.</p>`}</div>
      </section>
    </div></div>`;
  $$("[data-del]", el).forEach(b => armer(b, "Confirmer", async () => {
    try { await api("DELETE", `/api/combats/${b.dataset.del}`); b.closest(".ccard").remove(); toast("Combat supprimé."); }
    catch (e) { toast(e.message, true); }
  }));
  $$("[data-open]", el).forEach(b => { b.onclick = () => { location.hash = `#/combat/${b.dataset.open}`; }; });
  $("#lAff", el).onclick = () => ouvrirAfficheur();
  if ($("#nGo", el)) $("#nGo", el).onclick = async () => {
    const ren = +$("#nRen", el).value, camp = +$("#nCamp", el).value;
    try {
      const cb = await lancerCombat({ nom: $("#nNom", el).value, ...(ren ? { rencontre: ren } : {}), ...(camp ? { campagne: camp } : {}) });
      location.hash = `#/combat/${cb.id}`;
    } catch (e) { toast(e.message, true); }
  };
}

/* ------------------------------------------------------------ afficheur de table */
// Une seconde fenêtre (afficheur.html), que le MJ place sur la télé. Elle suit le combat que cet écran
// ouvre : déjà ouverte, elle change de combat par le canal ; sinon, elle s'ouvre sur celui-ci.
const CANAL_AFFICHEUR = "cof-afficheur";
function annoncerAfficheur(cid) {
  try { const c = new BroadcastChannel(CANAL_AFFICHEUR); c.postMessage({ combat: cid }); c.close(); } catch { /* navigateur sans canal */ }
}
/** Ouvre l'afficheur de table (ou le ramène devant) ; cid : le combat à y suivre (0 : il choisit seul). */
export function ouvrirAfficheur(cid = 0) {
  const adresse = lien(cid ? `/afficheur.html?combat=${cid}` : "/afficheur.html");
  const f = window.open(adresse, "cof-afficheur", "popup=yes,width=1280,height=720");
  if (f) { f.focus?.(); if (cid) annoncerAfficheur(cid); return; }
  toast(`Cette fenêtre ne peut pas en ouvrir une autre : ouvrez ${location.origin}${adresse} dans un navigateur, sur cet ordinateur.`, true);
}

/* ------------------------------------------------------------ écran */
// Dés réels (lancés à la table, saisis ici) ou virtuels : réglage gardé sur l'appareil.
const CLE_DES = "cof-des";
function modeDes() {
  try { const v = localStorage.getItem(CLE_DES); return ["reels", "pnj", "tous"].includes(v) ? v : "reels"; }
  catch { return "reels"; }
}

// L'écran tient dans la fenêtre, sans défilement de page : ordre d'initiative et action en cours
// restent sous les yeux ; tout le reste (test, états, ajout, journal, fiche d'un combattant, règles,
// options) s'ouvre dans une fenêtre secondaire.
// integre : l'écran est logé dans une autre page (écran du MJ) ; auRetour y remplace le lien vers
// la liste des combats.
export async function ecran(el, cid, { integre = false, auRetour = null } = {}) {
  const PACK = await api("GET", "/api/pack").catch(() => ({}));
  const V = { attaques: [], ressources: [], valeurs: [], caracs: [], budget: [], etats: [], jets: [], egalite: [], sauvegardes: [], pertes: [], vie: { cle: "", nom: "PV" }, ...PACK.combat };
  poserRegles(PACK.pack, PACK.combat); // les noms des caractéristiques et des cibles d'effets
  const PV = V.vie.nom || "PV", DE = V.de || 20, BUDGET = V.budget;
  const ETATS = Object.fromEntries(V.etats.map(e => [e.nom, e]));
  const jetDe = cle => V.jets.find(j => j.cle === cle);
  const typeAtk = t => V.attaques.find(a => a.cle === t);
  // le dé d'un test, et celui qui reste sous un état qui le réduit
  const DE_TEST = +jetDe(V.test)?.des?.[0]?.faces || DE;
  const facesMax = (c, jet, de) => Math.min(de, ...etatsDe(c).map(e => ETATS[e]?.jets?.[jet]?.faces_max || de));
  // un jet « sous la valeur » : son bonus est la valeur à ne pas dépasser, sans signe
  const auPlus = cle => jetDe(cle)?.sens === "au_plus";
  const bonusAtk = a => (auPlus(typeAtk(a.type)?.jet) ? String(a.bonus) : signe(a.bonus));
  // les variantes que les états d'un combattant donnent à un jet : cochées d'avance
  const variantesDe = (c, jet) => [...new Set(etatsDe(c).map(e => ETATS[e]?.jets?.[jet]?.variante).filter(Boolean))];
  // Un champ de vrais dés : un seul, ou plusieurs séparés par des espaces.
  function champDes(i, jet, variantes, max = 0) {
    const faces = poserFaces(i, jet, variantes);
    i.closest("label")?.classList.toggle("avec-faces", faces);
    if (faces) return;
    const d = desASaisir(jet, variantes), f = max ? Math.min(max, d.faces || max) : d.faces, seul = d.n === 1;
    if (i.type !== (seul ? "number" : "text")) { i.type = seul ? "number" : "text"; i.inputMode = seul ? "numeric" : "text"; }
    if (seul && f) i.max = f; else i.removeAttribute("max");
    i.placeholder = !f ? "total" : seul ? "d" + f : `${d.n || ""}d${f}`;
    i.title = seul ? "" : `${d.n ? `Les ${d.n} dés gardés` : "Les dés lancés"}, séparés par des espaces`;
    i.dataset.n = d.n;
  }
  // Ce qui y est saisi : null (rien, ou incomplet, et le message est dit).
  function saisirDes(i, quoi) {
    if (aDesFaces(i)) {
      const l = lireFaces(i);
      if (!l) { i.nextElementSibling.querySelector("button")?.focus(); toast(`Touchez la face de chaque dé lancé à la table${quoi}.`); }
      return l;
    }
    const l = lireDes(i.value), n = +i.dataset.n;
    if (l && (!n || l.length === n)) return l;
    i.focus();
    toast(n === 1 || !l ? `Saisissez ${n === 1 ? "le dé lancé" : "les dés lancés"} à la table${quoi}.` : `Saisissez les ${n} dés gardés${quoi}, séparés par des espaces.`);
    return null;
  }
  const CRIT = V.attaques.some(a => a.critique);
  // « critique sur » d'un combattant, bonus de ses capacités compris
  const critDe = c => Math.min(DE, Math.max(2, (c.crit >= 2 ? c.crit : DE) + (c.bonus_crit || 0)));
  // Les ressources d'un combattant : celles qu'il a ; coutables : celles qu'une capacité dépense, et pas
  // seulement un jet déjà lancé (un point de chance) ou une perte
  const inconnue = (c, k) => (c?.inconnues || []).includes(k);
  const reserves = c => V.ressources.filter(r => !inconnue(c, `ressource.${r.cle}.max`)).map(r => ({ ...r, ...(c?.ressources?.[r.cle] || { actuel: 0, max: 0 }) })).filter(r => r.max > 0);
  const apresJet = new Set([...V.jets.flatMap(j => (j.depenses || []).map(d => d.ressource)), ...V.pertes.map(p => p.ressource?.cle)]);
  const coutables = (c, cout) => reserves(c).filter(r => !apresJet.has(r.cle) || propre(cout, r.cle));
  const valeur = (c, k) => propre(c.valeurs, k) ?? 0;
  // un PJ dont la feuille n'a pas tout ce que demande le pack : ce qui en dépend se lit « ? », jamais 0
  const vue = (c, k) => (inconnue(c, k) ? "?" : valeur(c, k));
  const nomsASaisir = c => (c.a_saisir || []).map(x => x.nom).join(", ");
  // « DEF 14 · RD 2 » : ses valeurs, sans l'initiative ni les caractéristiques ; un champ nul est tu
  const caracs = new Set(V.caracs.map(c => c.cle));
  const chiffres = c => V.valeurs.filter(v => v.cle !== V.initiative && !caracs.has(v.cle) && (valeur(c, v.cle) || inconnue(c, v.cle) || !v.cle.startsWith("champ."))).map(v => `${esc(v.nom)} ${vue(c, v.cle)}`);
  // l'initiative : lancée si le pack le demande (« ? » : à saisir), sinon la valeur du combattant
  const init = c => V.jet_initiative ? c.init?.total ?? "?" : V.initiative ? vue(c, V.initiative) : "–";
  const enReserve = c => V.ressources.filter(r => inconnue(c, `ressource.${r.cle}.max`)).map(r => `<span class="pm">${esc(r.nom)} ?</span>`)
    .concat(reserves(c).map(r => `<span class="pm">${esc(r.nom)} ${r.actuel}/${r.max}</span>`));
  const LETTRE = { attaque: "A", mouvement: "M", limitee: "L" };
  const POSTURES = V.etats.filter(e => e.action);
  const libres = Object.keys(ETATS).filter(e => !ETATS[e].action); // les états qui se posent sur un combattant
  const uneAction = c => etatsDe(c).some(e => ETATS[e]?.une_action);
  const retour = () => { if (auRetour) auRetour(); else location.hash = "#/combat"; };
  let st = null, annulable = 0, ws = null, retry = 0, ferme = false, cleTour = null;
  let monstres = [], pjs = [], pnjs = [];
  const ui = { tMode: "diff", tWho: null, tOpp: null, att: null, tgt: null, atk: 0, act: "A", actAuto: true, pane: "ordre", fiche: null, capa: null, resFerme: 0, addTab: "monstre", delArm: null, dmAuto: true, des: modeDes(), demande: "", dCibles: new Set(), zSel: new Set(), zDef: new Map(), zFerme: null, capaZone: null };
  // Qui lance les dés d'un combattant : la table (dés réels, saisis ici) ou l'application.
  const virtuel = c => ui.des === "tous" || (ui.des === "pnj" && c?.camp !== "pj");
  const fenetre = (id, titre, corps) => `<div class="fen" id="${id}" hidden><div class="fen-boite" role="dialog" aria-label="${titre}">
      <div class="fen-tete"><h2>${titre}</h2><button type="button" class="icon ghost" data-fermer aria-label="Fermer">✕</button></div>
      <div class="fen-corps">${corps}</div></div></div>`;

  // Le rappel des règles, écrit d'après le pack.
  function reglesAttaque() {
    const l = [];
    for (const [cle, attaques] of Object.entries(Object.groupBy ? Object.groupBy(V.attaques, a => a.jet) : { [V.attaques[0]?.jet]: V.attaques })) {
      const j = jetDe(cle);
      if (!j) continue;
      const cibles = [...new Set(attaques.map(a => a.contre).filter(Boolean))].join(" ou ");
      l.push([j.nom || "Attaque", `${j.sens === "au_plus" ? `d${j.des?.[0]?.faces || DE}, sous la valeur de l'attaque.` : `d${j.des?.[0]?.faces || DE} + bonus${cibles ? ` contre ${cibles} de la cible` : ""}.`}${V.reduction ? ` Sa ${V.reduction} est soustraite aux dégâts.` : ""}`]);
      const opp = [...new Set(attaques.flatMap(a => (a.defenses || []).map(d => d.nom)))];
      if (opp.length) l.push(["Défense", `La cible peut opposer : ${opp.join(", ")}. Le MJ choisit ; le pack dit qui l'emporte.`]);
      for (const p of j.paliers || []) {
        const n = /^\s*nat\s*==\s*(\d+)\s*$/.exec(p.si)?.[1];
        const dm = !p.degats ? "" : p.degats.sur === "max" ? "dégâts au maximum" : p.degats.relance && !(p.degats.facteur > 1) ? "" : p.degats.sur === "des" ? `dés de dégâts × ${p.degats.facteur}` : `dégâts × ${p.degats.facteur}, bonus inclus`;
        const effet = [dm, texteRelance(p.degats)].filter(Boolean).join(", ");
        if (n && !p.reussite) l.push([`${n} naturel`, `${p.nom || "Échec critique"} : l'action échoue même si le total suffit.`]);
        else if (effet) l.push([p.nom || "Critique", `${attaques.some(a => a.critique) ? "Le maximum du dé (ou dès « critique sur ») : touche, " : "Touche, "}${effet}.`]);
      }
      for (const d of j.depenses || []) l.push([d.nom || nomRessource(d.ressource), `${d.genre === "ajouter" ? `+${d.valeur} au total` : "Change le résultat"}, à dépenser après avoir vu le jet.`]);
    }
    for (const a of V.attaques) {
      if (a.ressource) l.push([a.nom, `Vise ${a.ressource.nom}, pas ${PV}.`]);
      if (a.encaissement) l.push([a.encaissement, `Quand « ${a.nom} » touche, la cible peut réduire ce qu'elle subit${a.jet_encaissement ? " par un jet" : ""}, avant « Appliquer ».`]);
    }
    if (V.jet_initiative) l.push(["Initiative", `${jetDe(V.jet_initiative)?.nom || "Un jet"} donne l'ordre ; le menu « Initiative » la relance ou la corrige.`]);
    if (BUDGET.length) l.push(["Tour", majuscule(BUDGET.map(texteActions).join(", ou ")) + "."]);
    const couts = V.ressources.filter(r => !apresJet.has(r.cle)).map(r => r.nom);
    if (couts.length) l.push([couts.join(", "), "Une capacité dépense son coût au moment où elle est lancée, qu'elle touche ou non ; « Annuler » le rend. Ce qui reste à un PJ est reporté sur sa feuille."]);
    return l.map(([t, x]) => `<b>${esc(t)}</b><span>${esc(x)}</span>`).join("");
  }
  function nomRessource(k) { return V.ressources.find(r => r.cle === k)?.nom || k; }
  const majuscule = x => x.charAt(0).toUpperCase() + x.slice(1);
  // « 1 attaque et 1 mouvement » : une combinaison d'actions du budget
  function texteActions(l) {
    const NOMS = [["attaque", "attaque"], ["mouvement", "mouvement"], ["limitee", "action limitée"]];
    return NOMS.map(([k, n]) => [l.filter(x => x === k).length, n]).filter(([n]) => n).map(([n, x]) => `${n} ${n > 1 ? x.split(" ").map(m => m + "s").join(" ") : x}`).join(" et ");
  }

  // les sauvegardes et les pertes que le pack prévoit
  const DEMANDES = [...V.sauvegardes, ...V.pertes];
  const TESTS = V.tests || [], TABLES = V.tables || [];
  if (TESTS.length) ui.tMode = "pack";
  const TITRE_DEMANDES = [V.sauvegardes.length && "Sauvegardes", V.pertes.length && "Pertes"].filter(Boolean).join(" et ").replace(" et P", " et p");

  el.innerHTML = `<div class="combat">
    <div class="ctop">
      <a href="#/combat" class="hint" id="cRetour" title="Liste des combats">◀<span class="lib"> Combats</span></a>
      <h1 id="cNom">Chargement…</h1>
      <span class="conn" id="conn" hidden></span>
      <div class="round"><span class="lbl">Round</span><span class="n num" id="roundN">–</span></div>
      <div class="tools">
        <button id="bUndo" class="ghost" title="Annuler la dernière action">↶<span class="lib"> Annuler</span><span class="kbd">Z</span></button>
        <button id="bPrev" class="ghost" title="Revenir au tour précédent">◀<span class="lib"> Précédent</span></button>
        <button id="bNext" class="primary big">Fin du tour ▶<span class="kbd">N</span></button>
        <button id="bAff" class="ghost" title="Afficheur de table : une seconde fenêtre à placer sur la télé">📺<span class="lib"> Afficheur</span></button>
        <button class="ghost" data-ouvre="fMenu" title="Ajouter, test, état, journal, options…">☰<span class="lib"> Menu</span></button>
      </div>
    </div>
    <div id="banner"></div>
    <div id="jetsRec"></div>
    <div id="tirage"></div>
    <div id="reserves"></div>
    <div class="panes"><div class="seg" role="tablist" id="paneSeg">
      <button data-pane="ordre" aria-pressed="true">Ordre</button><button data-pane="tour" aria-pressed="false">Tour</button><button data-pane="action" aria-pressed="false">Action</button>
    </div></div>
    <div class="cgrid" id="grid" data-pane="ordre">
      <section class="col c-ordre">
        <div class="panel p-ordre">
          <div class="panel-head"><h2>Ordre d'initiative</h2><span class="hint" id="countInfo"></span></div>
          ${V.jet_initiative ? `<button type="button" class="primary" id="bInitManque" data-ouvre="fInit" hidden>Saisir l'initiative</button>` : ""}
          <ol class="order" id="order"></ol>
          <button type="button" class="ghost" id="bTous" data-ouvre="fTous" hidden></button>
        </div>
      </section>
      <section class="col c-act">
        <div class="panel p-carte"><div id="activeCard" class="active-card"></div></div>
        <div class="panel p-atk">
          <div class="panel-head"><h2>Résoudre une attaque</h2><button type="button" class="ghost icon" id="modeInfo" data-ouvre="fOptions" title="Changer dans les options"></button></div>
          <div id="atkForm" class="col">
            <div class="selecteurs">
              <div class="row deux">
                <label>Attaquant<select id="aAtt"></select></label>
                <label>Cible<select id="aTgt"></select></label>
              </div>
              <div id="aZone" class="zone-cibles" data-zcibles hidden></div>
              <div class="row deux">
                <label>Attaque<select id="aAtk"></select></label>
                <label>Action<select id="aAct">
                  <option value="A">Attaque (A)</option>
                  <option value="L">Capacité limitée (L)</option>
                  <option value="LS">Suite de la capacité (L)</option>
                  <option value="G">Gratuite (riposte, capacité…)</option>
                </select></label>
              </div>
            </div>
            <div class="row trois">
              <label class="s" id="natWrap">Dé lancé<input id="aNat" type="number" min="1" max="${DE}" inputmode="numeric" placeholder="d${DE}"></label>
              <label class="s">Bonus divers<input id="aDiv" type="number" value="0"></label>
              <span id="aCouts"></span>
              <label>Dégâts<input id="aDm" placeholder="1d8+2"></label>
            </div>
            <p class="hint ligne2" id="aDg" hidden></p>
            <div id="aOpt" class="options-jet" hidden></div>
            <div class="vs" id="vs"></div>
            <p class="hint ligne2" id="mods"></p>
            <p class="hint ligne1" id="actInfo"></p>
            <p class="hint" id="aCapa" hidden></p>
            <div><button type="button" class="primary big" id="bAtk">Lancer l'attaque</button></div>
          </div>
          <div id="result"></div>
        </div>
        <div class="raccourcis">
          <button type="button" data-ouvre="fTest">🎲 Test</button><button type="button" data-ouvre="fEtat">État</button>
          ${TABLES.length ? `<button type="button" data-ouvre="fTable">Table</button>` : ""}
          ${DEMANDES.length ? `<button type="button" data-ouvre="fDemande">${esc(TITRE_DEMANDES)}</button>` : ""}
          <button type="button" data-ouvre="fAjout">＋ Ajouter</button><button type="button" class="b-journal" data-ouvre="fJournal">Journal</button>
        </div>
      </section>
      <section class="col c-log">
        <div class="panel p-log">
          <div class="panel-head"><h2>Journal</h2><button type="button" class="icon ghost" data-ouvre="fJournal">Tout voir</button></div>
          <div class="logapercu" id="logApercu"></div>
        </div>
      </section>
    </div>

    ${fenetre("fMenu", "Menu du combat", `<div class="menu-combat">
        <button type="button" data-ouvre="fAjout">＋ Ajouter au combat</button>
        <button type="button" data-ouvre="fTest">🎲 ${TESTS.length ? "Faire un test" : "Test de caractéristique"}</button>
        ${TABLES.length ? `<button type="button" data-ouvre="fTable">Lancer une table</button>` : ""}
        <button type="button" data-ouvre="fEtat">Appliquer un état</button>
        ${DEMANDES.length ? `<button type="button" data-ouvre="fDemande">🎲 ${esc(TITRE_DEMANDES)}</button>` : ""}
        <button type="button" data-ouvre="fJournal">Journal du combat</button>
        <button type="button" data-ouvre="fTous">Tous les combattants</button>
        ${V.jet_initiative ? `<button type="button" data-ouvre="fInit">🎲 Initiative</button>` : ""}
        <button type="button" id="bSort" data-fermer>Trier par initiative</button>
        <button type="button" data-ouvre="fRegles">Rappel des règles appliquées</button>
        <button type="button" data-ouvre="fOptions">Options : dés réels ou virtuels</button>
        <button type="button" id="bEnd" data-fermer>Terminer le combat</button>
      </div>`)}
    ${fenetre("fTous", "Tous les combattants", `<ol class="order" id="orderTous"></ol>`)}
    ${V.jet_initiative ? fenetre("fInit", "Initiative", `<div class="col"><p class="hint">Tapez le total de chacun, ou touchez le dé : l'application le lance.</p>
        <ol class="init-liste" id="initListe"></ol><div class="row"><button type="button" id="bInitTous">🎲 Relancer pour tous</button></div></div>`) : ""}
    ${fenetre("fCbt", "Combattant", `<div id="ficheCbt" class="col"></div>`)}
    ${fenetre("fCapa", "Capacité", `<div id="capaBox" class="col"></div>`)}
    ${TABLES.length ? fenetre("fTable", "Lancer une table", `<div class="col">
        <label>Table<select id="bTable">${TABLES.map(t => `<option value="${esc(t.cle)}">${esc(t.nom)}</option>`).join("")}</select></label>
        <div class="row"><label>Pour<select id="bTableQui"></select></label><label>Causé par<select id="bTablePar"></select></label></div>
        <div class="row"><label class="s">Modificateur<input type="number" id="bTableDiv" value="0" inputmode="numeric"></label>
          <label class="s">Total des dés<input type="number" id="bTableNat" inputmode="numeric" placeholder="lancé ici" title="Vide : l'application lance les dés"></label></div>
        <div><button type="button" class="primary" id="bTirer">Lancer la table</button></div>
      </div>`) : ""}
    ${fenetre("fTest", TESTS.length ? "Test" : "Test de caractéristique", `<div class="col" id="testPanel">
        <div class="seg" aria-label="Type de test">${TESTS.length ? `<button type="button" id="tPack" aria-pressed="false">Tests du jeu</button>` : ""}<button type="button" id="tDiff" aria-pressed="true">${TESTS.length ? "Caractéristique" : "Difficulté"}</button><button type="button" id="tOpp" aria-pressed="false">Opposition</button></div>
        <div class="row">
          <label>Combattant<select id="tWho"></select></label>
          <label class="s" id="tCarWrap">Carac.<select id="tCar"></select></label>
          <label class="s" id="tDiffWrap">Difficulté<input type="number" id="tDiffV" value="10" min="0" inputmode="numeric"></label>
        </div>
        ${TESTS.length ? `<div id="tForm"></div>
        <label class="case" id="tContreWrap"><input type="checkbox" id="tContre"> Contre un adversaire qui lance aussi</label>` : ""}
        <div class="row" id="tOppWrap" hidden>
          <label>Opposant (défenseur)<select id="tOppWho"></select></label>
          <label class="s" id="tOppCarWrap">Carac.<select id="tOppCar"></select></label>
        </div>
        <div id="tFormOpp"></div>
        <div class="row">
          <label>En cas d'échec<input id="tEtat" list="dlEtats" maxlength="40" placeholder="Aucun état"></label>
          <label class="s">Durée<input type="number" id="tDuree" min="1" placeholder="∞" inputmode="numeric"></label>
          <label class="s" id="tNatWrap" hidden><span>Dé gardé</span><input type="number" id="tNat" min="1" max="${DE_TEST}" inputmode="numeric" placeholder="d${DE_TEST}"></label>
          <label class="s" id="tNatOppWrap" hidden><span>Dé opposant</span><input type="number" id="tNatOpp" min="1" max="${DE_TEST}" inputmode="numeric" placeholder="d${DE_TEST}"></label>
        </div>
        <div id="tVar" class="options-jet" hidden></div>
        <p class="hint" id="tInfo"></p>
        <div><button type="button" class="primary" id="bTest">Lancer le test</button></div>
        <div id="tRes"></div>
      </div>`)}
    ${DEMANDES.length ? fenetre("fDemande", TITRE_DEMANDES, `<div class="col">
        <label>À lancer<select id="dQuoi">${[["Sauvegardes", V.sauvegardes, "s"], ["Pertes", V.pertes, "p"]].filter(([, l]) => l.length).map(([n, l, g]) => `<optgroup label="${n}">${l.map(x => `<option value="${g}:${esc(x.cle)}">${esc(x.nom)}</option>`).join("")}</optgroup>`).join("")}</select></label>
        <div id="dForm" class="col"></div>
        <div><button type="button" class="primary" id="bDemande">Lancer</button></div>
        <div id="dRes"></div>
      </div>`) : ""}
    ${fenetre("fEtat", "Appliquer un état", `<div class="col">
        <div class="row">
          <label>Combattant<select id="eWho"></select></label>
          <label>État<input id="eWhat" list="dlEtats" maxlength="40" placeholder="${libres.length ? "Choisir ou saisir" : "Nom de l'état"}"></label>
          <label class="s">Durée (rounds)<input id="eDur" type="number" min="1" placeholder="∞"></label>
        </div>
        <p class="hint" id="eDesc"></p>
        <div><button type="button" class="primary" id="bEtat">Appliquer</button></div>
      </div>`)}
    ${fenetre("fAjout", "Ajouter au combat", `<div class="col" id="addBox">
        <div class="seg" id="addSeg"><button data-t="monstre" aria-pressed="true">Monstre</button><button data-t="pj" aria-pressed="false">Personnage</button><button data-t="libre" aria-pressed="false">Libre</button></div>
        <div id="addBody"></div>
        <div class="row add-table">
          <label class="case"><input type="checkbox" id="adCache"> Caché aux joueurs <span class="hint">(embuscade : à révéler ensuite)</span></label>
          <label class="s" style="flex:1">Nom vu par la table<input id="adAlias" placeholder="Le vrai nom"></label>
        </div>
      </div>`)}
    ${fenetre("fJournal", "Journal du combat", `<div class="row"><button type="button" id="bCopy" class="icon">Copier pour Obsidian</button><button type="button" id="bClear" class="icon ghost">Vider</button></div>
      <div class="logwrap" id="log"></div>`)}
    ${fenetre("fRegles", "Règles appliquées", `<div class="ref">
        <b>Initiative</b><span>La plus haute d'abord.${V.egalite.length ? ` À égalité : ${esc(V.egalite.join(" ; "))}.` : ""}</span>
        ${reglesAttaque()}
        <b>0 ${esc(PV)}</b><span>Inconscient, ne peut plus agir : ses tours sont sautés jusqu'à ce qu'il soit soigné.</span>
        <b>États</b><span>Leurs effets s'appliquent seuls ; la durée baisse à la fin du tour du combattant. Un état saisi librement n'a pas d'effet : c'est une note.</span>
        ${V.etats.map(e => `<b>${esc(e.nom)}</b><span>${esc(e.description || "")}</span>`).join("")}
      </div>
      ${V.regles ? "" : `<p class="hint">Cet univers n'a pas de règles de combat : ni états prédéfinis, ni critique, ni dépense après un jet, ni budget d'actions. Importez un pack système dans Paramètres → Bestiaire et règles.</p>`}`)}
    ${fenetre("fOptions", "Options du combat", `<div class="col" id="optDes">
        <p class="hint">Qui lance les dés ? Avec les dés réels, vous saisissez ce que la table a lancé : le dé d'attaque, puis le total des dés de dégâts. L'application fait le reste (bonus, états, critique, réduction).</p>
        ${[["reels", "Dés réels pour tous", "Joueurs et MJ lancent leurs dés à la table."],
           ["pnj", "Dés virtuels pour les adversaires et les alliés", "Les joueurs lancent leurs dés ; l'application lance ceux des autres."],
           ["tous", "Dés virtuels pour tous", "L'application lance tous les dés."]].map(([v, t, d]) =>
          `<label class="choix"><input type="radio" name="des" value="${v}"><span><b>${t}</b><small>${d}</small></span></label>`).join("")}
        <p class="hint">Réglage propre à cet appareil.</p>
      </div>`)}
    <datalist id="dlEtats">${libres.map(e => `<option value="${esc(e)}">`).join("")}</datalist>
    <dialog id="dlg"><form method="dialog" id="dlgForm"></form></dialog>
    <dialog id="dlgFin" class="dlg-recap"><div id="finBody"></div></dialog>
  </div>`;

  const $e = s => $(s, el);
  if (integre) $e("#cRetour").innerHTML = "◀";
  $e("#cRetour").onclick = e => { e.preventDefault(); retour(); };
  function fermerFenetres() { $$(".fen", el).forEach(f => { f.hidden = true; }); ui.fiche = null; }
  function ouvrir(id) {
    fermerFenetres();
    $e("#" + id).hidden = false;
    if (id === "fAjout") rendreAjout();
    if (id === "fTous") rendreOrdre();
    if (id === "fDemande") rendreDemande();
    if (id === "fTable") rendreTable();
  }
  // Une action part en POST ; le nouvel état revient dans la réponse (et par le WebSocket, pour les
  // autres écrans). Elles se suivent une à une, dans l'ordre où elles ont été tapées.
  let timerReco = null, timerPing = null, dernierPong = Date.now(), file = Promise.resolve();
  let perdue = false, timerRetour = null;
  const MSG_PERDUE = "Connexion perdue : le combat reprendra dès le retour du serveur.";
  // Ce qui remplacerait une zone pas encore appliquée ne part qu'une fois redemandé : son coût est payé.
  const REMPLACE_ZONE = ["suivant", "precedent", "attaque", "capacite", "test", "sauvegarde", "perte"];
  let zPasse = null;
  const zoneOubliee = a => {
    if (!REMPLACE_ZONE.includes(a.type) || !Z.enAttente()) return false;
    const sig = signature(st.zone), meme = zPasse?.sig === sig && zPasse.type === a.type, t = Date.now() - (zPasse?.le || 0);
    if (meme && t > 600 && t < 10000) { zPasse = null; return false; }
    if (!meme || t > 600) zPasse = { sig, type: a.type, le: Date.now() }; // un double clic ne vaut pas confirmation
    toast(`« ${st.zone.attaque} » n'est pas encore appliquée : « Appliquer à tous » ou « Ignorer ». Recommencez pour passer outre.`, true);
    return true;
  };
  // refus(message) : l'écran peut répondre à ce que le serveur refuse
  const send = (a, refus) => {
    if (ferme) return Promise.resolve(false);
    if (lectureSeule()) { toast("Votre compte suit ce combat sans pouvoir y agir.", true); return Promise.resolve(false); }
    if (perdue) { toast(MSG_PERDUE, true); return Promise.resolve(false); }
    return file = file.then(async () => {
      if (perdue) { toast(MSG_PERDUE, true); return false; }
      if (zoneOubliee(a)) return false;
      try { recevoir(await api("POST", `/api/combats/${cid}/actions`, a)); return true; }
      catch (e) {
        if (ferme) return false;
        if (e.status === 503) connexionPerdue();
        else { toast(e.message, true); refus?.(e.message); }
        return false;
      }
    });
  };
  // Un jet saisi : un seul à la fois (double clic), et la saisie ne s'efface que s'il est accepté.
  let jetParti = false;
  const lancerJet = async (a, vider) => {
    if (jetParti) return;
    jetParti = true;
    try { if (await send(a) && !ferme) vider(); } finally { jetParti = false; }
  };
  // Un effet sur un PJ va sur sa feuille (le serveur l'y pose, et le combat suit) ; sur un autre
  // combattant, le combat le porte : bonus en valeurs fixes, durée de combat seulement. Dans les
  // deux cas, c'est une action du combat (« Annuler » la défait).
  const arreterEffet = (id, n) => send({ type: "arreter_effet", id, valeur: n });
  function poserEffet(id) {
    const c = st.cbts[id];
    if (!c) return;
    const pj = pjFeuille(c), armes = c.attaques || [];
    const { voile, fermer } = dialogue(`Poser un effet : ${c.nom}`, `<form class="colonne" style="gap:8px">
        <p class="hint">${pj ? "Sur un PJ, l'effet va sur sa feuille : il dure au-delà du combat si sa durée le dit (en rounds, il prend fin avec le combat)." : "Le combat porte cet effet : il prend fin avec le combat au plus tard."}</p>
        <label class="champ"><span>Origine <small>ce qui le donne : un sort, une potion…</small></span><input data-p="origine" required maxlength="120"></label>
        <div data-p="effet"></div>
        <label class="champ" data-p="arme-zone" hidden><span>Arme visée</span><select data-p="arme">${armes.map((a, i) => `<option value="${i}">${esc(a.nom)}</option>`).join("")}</select></label>
        <label class="t-coche"><input type="checkbox" data-p="cache"> Effet caché</label>
        <p class="hint" style="margin:-4px 0 0">Caché : la table et les joueurs n'en voient que « effet » et sa durée.</p>
        <p class="alerte" data-p="err" hidden></p>
        <div class="ligne"><button type="submit" class="primary">Poser</button><button type="button" class="ghost" data-p="annuler">Annuler</button></div></form>`, { piege: true, croix: true, classe: "fp-effet-boite" });
    const q = k => $(`[data-p=${k}]`, voile);
    const ed = editeurEffet(q("effet"), { duree: { genre: "rounds", rounds: 3 } }, { immediat: false, fixe: !pj, durees: pj ? null : ["rounds", "combat", "main"] });
    const veutArme = () => (ed.valeur()?.bonus || []).some(b => b.cible.startsWith("arme."));
    const majArme = () => { q("arme-zone").hidden = !veutArme(); };
    voile.addEventListener("change", majArme);
    voile.addEventListener("click", () => setTimeout(majArme));
    q("annuler").onclick = fermer;
    q("origine").focus();
    $("form", voile).onsubmit = ev => {
      ev.preventDefault();
      const effet = ed.valeur(), origine = q("origine").value.trim(), arme = veutArme() ? armes[+q("arme").value] : null;
      if (!effet) { q("err").textContent = "Décrivez l'effet : un bonus, un malus ou un effet récurrent."; q("err").hidden = false; return; }
      fermer();
      send({ type: "effet", id, origine, effet, arme: arme?.nom || "", cache: q("cache").checked });
    };
  }

  // Combat joué sur le serveur, connexion perdue : les actions sont bloquées, rien ne continue ici,
  // et l'écran reprend seul quand le serveur répond de nouveau.
  function connexionPerdue() {
    if (ferme) return;
    if (!perdue) toast(MSG_PERDUE, true);
    perdue = true;
    const c = $e("#conn"); c.hidden = false; c.textContent = MSG_PERDUE;
    clearTimeout(timerRetour);
    timerRetour = setTimeout(async () => {
      try { const m = await api("GET", `/api/combats/${cid}`); if (!ferme) { connexionRetablie(); recevoir(m); } }
      catch (e) { if (!ferme && e.status === 503) connexionPerdue(); }
    }, 3000);
  }
  function connexionRetablie() {
    clearTimeout(timerRetour);
    if (!perdue) return;
    perdue = false;
    $e("#conn").hidden = true;
    toast("Connexion rétablie.");
  }
  function reconnecterVite() {
    if (ferme || (ws && ws.readyState <= 1)) return;
    clearTimeout(timerReco); retry = 0; connecter();
  }
  const cur = () => st && st.ordre.length ? st.cbts[st.ordre[st.tour]] : null;
  const foes = (a, b) => (a.camp === "ennemi") !== (b.camp === "ennemi");
  const etatsDe = c => Object.keys(c.etats || {});
  // effets temporaires (1.7.0) : une puce par effet, ce qu'il fait en survol ; arret : le bouton ×
  const pjFeuille = c => c.ref?.kind === "pj" && c.ref.id;
  const effetsChips = (c, arret) => (c.effets || []).map(e => `<span class="chip effet" title="${esc(texteActif(e))} · ${esc(texteDuree(e.duree, null, e.restant))}${e.cache ? " · caché à la table" : ""}">✦ ${e.cache ? "🙈 " : ""}${esc(e.origine)}${e.duree?.genre === "rounds" && e.restant ? " " + e.restant + "r" : ""}${arret ? `<button data-a="rmEffet" data-id="${esc(c.id)}" data-n="${e.id}" aria-label="Arrêter ${esc(e.origine)}">×</button>` : ""}</span>`).join("");

  /* --- connexion temps réel --- */
  function connecter() {
    const proto = location.protocol === "https:" ? "wss" : "ws";
    const sock = new WebSocket(`${proto}://${location.host}${lien(`/api/combats/${cid}/direct`)}`);
    ws = sock;
    sock.onopen = () => { retry = 0; dernierPong = Date.now(); if (!perdue) $e("#conn").hidden = true; };
    sock.onmessage = e => {
      if (ws !== sock) return;
      const m = JSON.parse(e.data);
      dernierPong = Date.now();
      if (m.type === "etat") recevoir(m);
      else if (m.type === "reserves") rendreReserves(m.reserves);
      else if (m.type === "connexion") { if (m.etat === "perdue") connexionPerdue(); else connexionRetablie(); }
      else if (m.type === "supprime") { ferme = true; toast("Ce combat n'existe plus.", true); retour(); }
    };
    sock.onclose = () => {
      if (ferme || ws !== sock) return;
      const c = $e("#conn"); c.hidden = false; c.textContent = perdue ? MSG_PERDUE : "Reconnexion…";
      clearTimeout(timerReco);
      timerReco = setTimeout(connecter, Math.min(3000, 300 * 2 ** retry++));
    };
  }
  // Une connexion peut mourir sans prévenir (tablette en veille, Wi-Fi qui décroche) :
  // on interroge le serveur régulièrement et on se reconnecte s'il ne répond plus.
  timerPing = setInterval(() => {
    if (!ws || ws.readyState !== 1) return;
    if (Date.now() - dernierPong > 45000) { try { ws.close(); } catch { /* rien */ } ws.onclose?.(); return; }
    ws.send(JSON.stringify({ type: "ping" }));
  }, 15000);
  const reveil = () => { if (document.visibilityState === "visible") { if (ws && ws.readyState === 1) ws.send(JSON.stringify({ type: "ping" })); else reconnecterVite(); } };
  document.addEventListener("visibilitychange", reveil);
  window.addEventListener("online", reconnecterVite);
  window.addEventListener("focus", reveil);

  function recevoir(m) {
    // à l'ouverture, une attaque déjà réglée ne masque pas le formulaire ; des dégâts en attente, si
    if (!st && m.etat.resultat && (m.etat.resultat.verdict === "miss" || m.etat.resultat.applique !== null)) ui.resFerme = m.etat.resultat.evt;
    if (!st && m.etat.zone?.applique) ui.zFerme = signature(m.etat.zone);
    st = m.etat; annulable = m.annulable;
    const c = cur();
    const cle = `${st.round}:${st.tour}:${c ? c.id : ""}`;
    if (cle !== cleTour) { cleTour = cle; defautsAttaque(); }
    rendre();
    if (ui.addTab === "pj" && !$e("#fAjout").hidden) rendreAjout();
  }

  function defautsAttaque() {
    const c = cur(); if (!c) return;
    ui.zSel.clear(); ui.zDef.clear();
    ui.att = c.id; ui.atk = 0; ui.dmAuto = true; ui.tgtAuto = true; ui.actAuto = true;
    const t = st.cbts[c.cible];
    if (t && t.pv > 0) ui.tgt = t.id;
    else { const f = st.ordre.map(i => st.cbts[i]).find(o => foes(c, o) && o.pv > 0); ui.tgt = f ? f.id : null; }
  }

  /* --- budget d'actions, si le pack en a un : les combinaisons qu'il permet ; le serveur fait foi --- */
  const nb = (c, k) => { let n = 0; while (c.act?.[n ? k + (n + 1) : k]) n++; return n; };
  const maxi = k => Math.max(0, ...BUDGET.map(l => l.filter(x => LETTRE[x] === k).length));
  const permis = (c, k) => BUDGET.some(l => ["A", "M", "L"].every(x => nb(c, x) + (x === k ? 1 : 0) <= l.filter(y => LETTRE[y] === x).length));
  function empeche(c) {
    if (c.pv <= 0) return c.camp === "pj" ? `${c.nom} est inconscient.` : `${c.nom} est hors de combat.`;
    const b = etatsDe(c).find(e => ETATS[e]?.bloque);
    return b ? `${c.nom} est ${b.toLowerCase()} : aucune action.` : "";
  }
  function possible(c, k) {
    const r = empeche(c); if (r) return r;
    if (!BUDGET.length) return "";
    if (uneAction(c) && (k === "L" || nb(c, "A") + nb(c, "M") + nb(c, "L"))) return "Une seule action ce tour, attaque ou mouvement.";
    return permis(c, k) ? "" : nb(c, k) && nb(c, k) >= maxi(k) ? "Déjà fait ce tour." : "Plus possible après ce qui a été fait ce tour.";
  }
  function resteActions(c) {
    if (empeche(c)) return "aucune action";
    if (!BUDGET.length) return "libre";
    if (uneAction(c)) return ["A", "M"].filter(k => !possible(c, k)).map(k => k === "A" ? "1 attaque" : "1 mouvement").join(", ou ") || "tour complet";
    const suites = BUDGET.map(l => {
      const reste = [...l];
      for (const k of ["A", "M", "L"]) for (let i = nb(c, k); i > 0; i--) {
        const j = reste.findIndex(x => LETTRE[x] === k);
        if (j < 0) return "";
        reste.splice(j, 1);
      }
      return texteActions(reste);
    }).filter(Boolean);
    return [...new Set(suites)].join(", ou ") || "tour complet";
  }
  // type d'action d'une attaque : raison du refus, ou ""
  function possibleAttaque(A, k) {
    const c = cur();
    if (k === "G") return empeche(A);
    if (!c || c.id !== A.id) return `Ce n'est pas le tour de ${A.nom} : attaque hors tour = action gratuite.`;
    if (!BUDGET.length) return k === "A" ? empeche(A) : "Sans budget d'actions dans les règles, toute attaque est une simple attaque.";
    if (k === "LS") return empeche(A) || (A.act?.LA ? "" : "Aucune capacité limitée en cours.");
    return possible(A, k);
  }
  function choisirAction(A) {
    if (!A) return;
    const ok = k => !possibleAttaque(A, k);
    if (ui.actAuto || !ok(ui.act)) ui.act = ["A", "LS", "L"].find(ok) || (cur()?.id === A.id ? "A" : "G"), ui.actAuto = true;
  }

  /* --- rendu --- */
  /* --- fin de combat : cadre de récap --- */
  let finVue = null, etaitTermine = null;
  function ouvrirFin(mode) {
    const d = $e("#dlgFin");
    const boutons = mode === "proposition"
      ? `<button type="button" class="primary big" data-a="finTerminer">Terminer le combat</button>
         <button type="button" class="ghost" data-a="finContinuer">Continuer (fuite, renforts, soins…)</button>`
      : `<button type="button" class="ghost" data-a="copierRecap">Copier pour Obsidian</button><button type="button" class="primary" data-a="finFermer">Fermer</button>`;
    $e("#finBody").innerHTML = `${mode === "proposition" ? `<p class="hint">${st.fin === "victoire" ? "Tous les adversaires sont à terre." : "Tous les PJ sont à terre."} Le combat peut s'arrêter ici : le récap sera enregistré.</p>` : ""}
      ${recapHTML(st.recap)}
      ${mode === "proposition" ? "" : `<div id="finButin"></div>`}
      <div class="row fin-actions">${boutons}</div>`;
    if (!d.open) d.showModal();
    if (mode !== "proposition") peindreButin();
  }
  // le butin chiffré de la rencontre jouée, à verser au pot commun de sa campagne
  async function peindreButin() {
    const z = $e("#finButin");
    if (!z || !st.rencontre_id || lectureSeule() || !fonctionActive("butin")) return;
    let r;
    try { r = await api("GET", "/api/entites/" + st.rencontre_id); } catch { return; }
    const b = r.data.butin_chiffre;
    if (!b) return;
    await lireMonnaies();
    z.innerHTML = r.data.butin_verse ? `<p class="hint">💰 Le butin de « ${esc(r.nom)} » est versé au pot commun.</p>`
      : `<div class="row fin-butin"><span>💰 Butin de « ${esc(r.nom)} » : <b>${esc(texteButin(b, r.refs))}</b></span><button type="button" class="primary" data-a="verserButin">Verser au pot commun</button></div>`;
  }
  function gererFin() {
    const d = $e("#dlgFin");
    if (st.fin && !st.termine) {
      const cle = st.fin + ":" + (st.recap?.date || "");
      if (finVue !== cle) { finVue = cle; ouvrirFin("proposition"); }
      else if (d.open) ouvrirFin("proposition");
    } else if (st.termine && st.recap && etaitTermine === false) {
      ouvrirFin("final"); // vient d'être terminé sur cet écran ou un autre
    } else if (d.open && !st.termine) {
      d.close();
    }
    if (!st.fin) finVue = null;
    etaitTermine = st.termine;
  }

  function rendre() {
    if (!st) return;
    $e("#cNom").textContent = st.nom;
    $e("#roundN").textContent = st.round;
    $e("#bUndo").disabled = !annulable;
    for (const id of ["#bPrev", "#bNext", "#bSort", "#bAtk", "#bEtat"]) $e(id).disabled = st.termine;
    $e("#bEnd").textContent = st.termine ? "Rouvrir le combat" : "Terminer le combat";
    $e("#banner").innerHTML = st.termine
      ? `<div class="banner">Combat terminé. Les PV et les points de chance des PJ sont sur leur feuille.${st.recap ? ` <button type="button" class="ghost" data-a="voirRecap">Voir le récap</button>` : ""}</div>`
      : st.fin ? `<div class="banner fin ${st.fin}">${st.fin === "victoire" ? "Tous les adversaires sont à terre." : "Tous les PJ sont à terre."}
          <button type="button" class="primary" data-a="finTerminer">Terminer le combat</button><button type="button" class="ghost" data-a="finContinuer">Continuer</button></div>` : "";
    gererFin();
    rendreJets();
    rendreOrdre(); rendreActif(); rendreSelects(); rendreVs(); rendreResultat(); rendreTest(); rendreTirage(); rendreJournal();
    if (ui.capaZone && !$e("#fCapa").hidden) rendreCapaZone();
    if (DEMANDES.length && !$e("#fDemande").hidden) rendreDemande();
  }

  // Dés virtuels coupés : le jet d'un effet récurrent attend que le MJ le saisisse (fin du tour du
  // porteur). Le bandeau ne se refait que s'il change, pour ne pas effacer un jet en cours de saisie.
  let jetsHTML = "";
  function rendreJets() {
    const l = st.termine ? [] : (st.jets || []);
    const html = l.map(j => {
      const c = st.cbts[j.cbt], quoi = `${j.cible.toUpperCase()} ${j.perte ? "perdus" : "rendus"}`;
      return `<div class="banner jet-rec" data-n="${j.id}">🎲 <b>${esc(j.origine)}</b> sur ${esc(c?.nom || "?")} : ${esc(j.formule)} ${quoi}
        <label class="jet-saisie">${esc(libelleJet(j.formule))}
        <input type="number" min="0" max="999" inputmode="numeric" class="q" id="jr-${j.id}" aria-label="${esc(libelleJet(j.formule))} pour ${esc(j.origine)}"></label>
        <button type="button" class="primary" data-a="jetRec" data-n="${j.id}">Appliquer</button></div>`;
    }).join("");
    if (html !== jetsHTML) { $e("#jetsRec").innerHTML = jetsHTML = html; }
  }

  // Une ligne par combattant, de hauteur constante. Le détail (attaques, capacités, états à retirer,
  // déplacement dans l'ordre) est dans sa fenêtre, ouverte en touchant son nom.
  function ligne(id) {
    const c = st.cbts[id], courant = st.ordre[st.tour] === id, down = c.pv <= 0;
    const [, base, numero] = /^(.*?)(\s+\d+)?$/.exec(c.nom);
    const pct = Math.round(c.pv / c.pvMax * 100), cls = pct <= 25 ? "low" : pct <= 50 ? "mid" : "";
    const chips = etatsDe(c).map(e => `<span class="chip" title="${esc(ETATS[e]?.description || "")}">${esc(e)}${typeof c.etats[e] === "number" ? " " + c.etats[e] + "r" : ""}</span>`).join("") + effetsChips(c, false);
    return `<li class="cbt ${c.camp}${courant ? " current" : ""}${down ? " down" : ""}" data-pv>
      <div class="init num">${init(c)}</div>
      <div class="main">
        <div class="name"><button data-a="fiche" data-id="${id}" title="${esc(c.nom)} (${CAMP[c.camp]}) : attaques, capacités, états…"><span class="base">${esc(base)}</span>${numero ? `<span>${esc(numero)}</span>` : ""}</button>${courant ? `<span class="flag">Joue</span>` : ""}${down ? `<span class="tag">${c.camp === "pj" ? "Inconscient" : "Hors combat"}</span>` : ""}${vuTable(c, id)}${chips}</div>
        <div class="hp"><div class="bar"><i class="${cls}" style="width:${pct}%"></i></div><span class="val">${c.pv} / ${c.pvMax}</span><span class="stats">${[...chiffres(c), ...coutables(c).map(r => `<span class="pm">${esc(r.nom)} ${r.actuel}/${r.max}</span>`)].join(" · ")}</span></div>
      </div>
      <span class="quick"><input type="number" min="1" inputmode="numeric" class="q" placeholder="${esc(PV.length > 4 ? "±" : PV)}" aria-label="Valeur pour ${esc(c.nom)}"><button class="icon" data-a="dmg" data-id="${id}" title="Infliger des dégâts" aria-label="Dégâts">−</button><button class="icon" data-a="heal" data-id="${id}" title="Soigner" aria-label="Soins">+</button></span>
      <button class="icon ghost" data-a="viser" data-id="${id}" title="Choisir comme cible" aria-label="Cibler ${esc(c.nom)}">🎯</button>
    </li>`;
  }
  // Remplace les lignes en gardant ce qui est en cours de saisie dans une case de PV.
  function poserLignes(ol, liste) {
    const saisie = {}, actif = document.activeElement;
    let focus = null;
    $$("li.cbt", ol).forEach(li => {
      const q = $(".q", li), id = $("[data-a=fiche]", li)?.dataset.id;
      if (q?.value) saisie[id] = q.value;
      if (q && q === actif) focus = id;
    });
    ol.innerHTML = liste.map(ligne).join("") || `<li class="empty">Aucun combattant : ajoutez-en par le menu.</li>`;
    $$("li.cbt", ol).forEach(li => {
      const id = $("[data-a=fiche]", li).dataset.id, q = $(".q", li);
      if (saisie[id]) q.value = saisie[id];
      if (focus === id) q.focus();
    });
  }
  // Combien de lignes tiennent dans la hauteur du panneau.
  function capacite(ol) {
    const h = ol.querySelector("li.cbt")?.offsetHeight || 54, ecart = 6;
    return Math.max(1, Math.floor((ol.clientHeight + ecart) / (h + ecart)));
  }
  function rendreInitiative() {
    if (!V.jet_initiative) return;
    const tous = st.ordre.map(i => st.cbts[i]);
    $e("#bInitManque").hidden = st.termine || tous.every(c => c.init);
    patch($e("#initListe"), tous.map(c => `<li><span>${esc(c.nom)}</span><input type="number" id="ini-${esc(c.id)}" data-ini="${esc(c.id)}" value="${esc(c.init?.total ?? "")}" inputmode="numeric" aria-label="Initiative de ${esc(c.nom)}">
      <button type="button" class="icon" data-a="initiative" data-id="${esc(c.id)}" title="Lancer pour ${esc(c.nom)}" aria-label="Lancer l'initiative de ${esc(c.nom)}">🎲</button></li>`).join(""));
  }
  function rendreOrdre() {
    rendreInitiative();
    const ids = st.ordre, ol = $e("#order"), plus = $e("#bTous");
    const debout = ids.filter(i => st.cbts[i].pv > 0 || st.cbts[i].camp === "pj").length;
    $e("#countInfo").textContent = ids.length ? `${debout} en lice sur ${ids.length}` : "";
    // Tout tient : l'ordre d'initiative tel quel. Sinon : sans les adversaires à terre ; et s'il en
    // reste trop, à partir de celui qui joue. La liste complète est dans sa fenêtre.
    let liste = ids;
    plus.hidden = true;
    if (!ol.querySelector("li.cbt") && ids.length) poserLignes(ol, ids.slice(0, 1)); // une ligne pour la mesurer
    if (ids.length > capacite(ol)) {
      plus.hidden = false;
      const n = capacite(ol), utiles = ids.filter(i => st.cbts[i].pv > 0 || st.cbts[i].camp === "pj");
      liste = utiles.length <= n ? utiles : [...ids.slice(st.tour), ...ids.slice(0, st.tour)].filter(i => utiles.includes(i) || i === ids[st.tour]).slice(0, n);
      plus.textContent = `＋ ${ids.length - liste.length} autre${ids.length - liste.length > 1 ? "s" : ""} · tout voir`;
    }
    poserLignes(ol, liste);
    if (!$e("#fTous").hidden) poserLignes($e("#orderTous"), ids);
    if (ui.fiche) rendreFiche();
  }

  // Capacités de la bibliothèque (PJ) : ce qu'il en reste, et leur utilisation validée par le MJ.
  function restantes(c, x) {
    if (!x.fois) return -1;
    const n = (c.usages?.[x.cle] || 0) + (x.par !== "combat" ? x.deja || 0 : 0);
    return Math.max(0, x.fois - n);
  }
  // La zone de l'attaque préparée : celle de la capacité passe avant celle de l'arme.
  const zoneAttaque = a => (ui.capa && a?.actives?.find(x => x.cle === ui.capa)?.action?.zone) || (ui.atk >= 0 && a?.attaques?.[ui.atk]?.zone) || null;
  const Z = zoneCombat({
    V, jetDe, virtuel: c => virtuel(c), foes: (a, b) => foes(a, b), champDes, saisirDes, variantesDe, facesMax, patch,
    st: () => st, camp: c => CAMP[c.camp], etats: c => etatsDe(c).map(e => ETATS[e]).filter(Boolean),
    depenses: (...x) => depenses(...x), encaissement: (...x) => encaissement(...x),
  });
  // le choix des cibles d'une capacité sans jet d'attaque, dans sa fenêtre
  function rendreCapaZone() {
    const box = $e("#cpZone"), k = ui.capaZone, c = k && st.cbts[k.id], x = c?.actives?.find(a => a.cle === k.cle);
    if (!box || !x?.action?.zone) return;
    Z.cibles(box, { att: c, zone: x.action.zone, typ: null, sel: k.sel, def: new Map(), variantes: () => [], refaire: rendreCapaZone });
  }
  const parLib = p => p === "combat" ? "par combat" : p === "jour" ? "par jour" : p === "main" ? "avant remise à zéro" : "par repos";
  const AUCUNE = -2; // aucune attaque choisie
  function ouvrirCapa(id, cle) {
    const c = st.cbts[id], x = c?.actives?.find(a => a.cle === cle);
    if (!x) return;
    const a = x.action || {};
    if (a.attaque) { // un jet d'attaque : l'attaque se prépare, le MJ la lance
      fermerFenetres();
      ui.att = id; ui.capa = cle; ui.tgtAuto = true;
      // la première attaque du type que dit la capacité ; le PJ n'en a pas : au MJ de choisir
      const i = (c.attaques || []).findIndex(y => y.type === a.attaque);
      ui.atk = i < 0 ? AUCUNE : i; ui.dmAuto = !a.degats;
      if (x.limitee) { ui.act = "L"; ui.actAuto = false; }
      rendreSelects();
      poserCouts(a.cout);
      $e("#aDiv").value = a.bonus || 0;
      if (a.degats) $e("#aDm").value = a.degats;
      rendreCapaAtk(); rendreVs(); setPane("action");
      return;
    }
    ouvrir("fCapa");
    const cibles = st.ordre.map(i => st.cbts[i]);
    const defaut = a.soin ? id : st.cbts[c.cible] ? c.cible : cibles.find(o => o.camp !== c.camp)?.id || id;
    $e("#capaBox").innerHTML = `<p><b>${esc(x.nom)}</b> <span class="hint">${esc(x.voie)}, rang ${x.rang}${x.fois ? ` · reste ${restantes(c, x)}/${x.fois} ${parLib(x.par)}` : ""}</span></p>
      ${x.texte ? `<p class="hint">${esc(x.texte)}</p>` : ""}
      ${a.zone ? `<div id="cpZone" class="zone-cibles" data-zcibles></div>` : `<label>Cible<select id="cpCible">${cibles.map(o => `<option value="${esc(o.id)}"${o.id === defaut ? " selected" : ""}>${esc(o.nom)}</option>`).join("")}</select></label>`}
      <div class="row deux">
        ${coutables(c, a.cout).map(r => `<label class="s">Coût ${esc(r.nom)}<input data-cout="${esc(r.cle)}" type="number" min="0" inputmode="numeric" value="${esc(propre(a.cout, r.cle) || 0)}"></label>`).join("")}
        <label>Dégâts<input id="cpDm" value="${esc(a.degats || "")}" placeholder="aucun"></label>
        <label>Soin<input id="cpSoin" value="${esc(a.soin || "")}" placeholder="aucun"></label>
        <label>État<input id="cpEtat" list="cpEtats" value="${esc(a.etat || "")}" placeholder="aucun"></label>
        <label class="s">Durée (rounds)<input id="cpDuree" type="number" min="0" inputmode="numeric" placeholder="∞"></label>
      </div>
      <datalist id="cpEtats">${Object.keys(ETATS).map(e => `<option value="${esc(e)}">`).join("")}</datalist>
      ${typesDegats().length && (a.degats || a.parts?.length) ? `<p class="hint">Dégâts de la capacité : ${esc(texteDm(a.degats, a))}. La case « Dégâts » change la part principale.</p>` : ""}
      <p class="hint">Les valeurs de la capacité, modifiables. Valider dépense le coût et compte l'utilisation.</p>
      <div class="row"><button type="button" class="primary" id="cpOk">Valider</button><button type="button" class="ghost" data-fermer>Annuler</button></div>`;
    ui.capaZone = a.zone ? { id, cle, sel: new Set() } : null;
    if (ui.capaZone) rendreCapaZone();
    $e("#cpOk").onclick = () => {
      const corps = { type: "capacite", id, capacite: cle, cout: lireCouts($e("#capaBox")),
        dm: $e("#cpDm").value.trim(), soin: $e("#cpSoin").value.trim(), etat: $e("#cpEtat").value.trim(), duree: +$e("#cpDuree").value || 0 };
      if (!a.zone) {
        send({ ...corps, cible: $e("#cpCible").value });
        fermerFenetres();
        return;
      }
      const z = Z.lire($e("#cpZone"));
      if (!z) return;
      ui.zFerme = null;
      // refusée, la fenêtre reste, avec sa saisie
      lancerJet({ ...corps, ...z, mode: virtuel(st.cbts[id]) ? "auto" : "reel" }, () => { ui.capaZone = null; fermerFenetres(); setPane("action"); });
    };
  }
  // l'attaque préparée par une capacité : elle comptera une utilisation
  function rendreCapaAtk() {
    const box = $e("#aCapa"), x = ui.capa && st?.cbts[ui.att]?.actives?.find(a => a.cle === ui.capa);
    if (!x) ui.capa = null;
    box.hidden = !x;
    box.innerHTML = x ? `Capacité : <b>${esc(x.nom)}</b> (compte une utilisation)${x.action?.zone ? ` · ${esc(texteZone(x.action.zone))}` : ""}${ui.atk === AUCUNE ? ` · <b>${esc(st.cbts[ui.att].nom)} n'a aucune attaque « ${esc(nomAttaque(x.action?.attaque))} » : choisissez l'attaque.</b>` : ""} <button type="button" class="ghost petit" data-a="sansCapa" aria-label="Attaque sans la capacité">✕</button>` : "";
  }

  // Fenêtre d'un combattant : tout ce que sa ligne ne montre pas.
  function rendreFiche() {
    const c = st.cbts[ui.fiche];
    if (!c) { fermerFenetres(); return; }
    const id = c.id, t = st.cbts[c.cible];
    const by = st.ordre.map(i => st.cbts[i]).filter(o => o.cible === id && o.pv > 0).map(o => o.nom);
    const chips = etatsDe(c).map(e => `<span class="chip" title="${esc(ETATS[e]?.description || "")}">${esc(e)}${typeof c.etats[e] === "number" ? " " + c.etats[e] + "r" : ""}<button data-a="rmEtat" data-id="${id}" data-e="${esc(e)}" aria-label="Retirer ${esc(e)}">×</button></span>`).join("") + effetsChips(c, true);
    $e("#fCbt h2").textContent = c.nom;
    patch($e("#ficheCbt"), `<div class="table-vue">${c.cache ? `<button data-a="reveler" data-id="${id}" class="primary">👁 Révéler aux joueurs</button>` : `<button data-a="cacher" data-id="${id}" class="ghost">🙈 Cacher aux joueurs</button>`}${c.alias ? ` <span class="hint">À la table : « ${esc(c.alias)} »</span>` : ""}${c.sbire ? ` <span class="hint">· disparaît en tombant</span>` : ""}</div>
      <div class="stats">${CAMP[c.camp]} · ${[`${esc(V.valeurs.find(v => v.cle === V.initiative)?.nom || "Init")} ${init(c)}`, `${c.pv} / ${c.pvMax} ${esc(PV)}`, ...chiffres(c), ...enReserve(c)].join(" · ")}${CRIT && critDe(c) < DE ? ` · critique sur ${critDe(c)}–${DE}` : ""}</div>
      ${c.a_saisir?.length ? `<div class="warnbox">À saisir sur sa feuille : ${esc(nomsASaisir(c))}. Un jet qui en a besoin est refusé. Complétez et enregistrez <a href="#/f/${c.ref.id}">sa feuille</a>, ou donnez ici, par « Modifier », une valeur pour ce combat (jamais une caractéristique).</div>` : ""}
      <div class="quick" data-pv><input type="number" min="1" inputmode="numeric" class="q" id="fichePv" placeholder="${esc(PV.length > 4 ? "±" : PV)}" aria-label="Valeur pour ${esc(c.nom)}"><button data-a="dmg" data-id="${id}">− Dégâts</button><button data-a="heal" data-id="${id}">+ Soins</button></div>
      ${reserves(c).map(r => `<div class="quick" data-pm><input type="number" min="1" inputmode="numeric" class="q" id="ficheRes-${esc(r.cle)}" placeholder="${esc(r.nom)}" aria-label="${esc(r.nom)} pour ${esc(c.nom)}"><button data-a="resMoins" data-res="${esc(r.cle)}" data-id="${id}">− ${esc(r.nom)}</button><button data-a="resPlus" data-res="${esc(r.cle)}" data-id="${id}">+ ${esc(r.nom)}</button></div>`).join("")}
      ${chips ? `<div class="chips">${chips}</div>` : ""}
      ${t || by.length ? `<div class="target">${t ? `Dernière cible : <b>${esc(t.nom)}</b>` : ""}${t && by.length ? " · " : ""}${by.length ? `Ciblé par <b>${esc(by.join(", "))}</b>` : ""}</div>` : ""}
      <div class="stats">${(c.attaques || []).map(a => `${esc(a.nom)} (${esc(nomAttaque(a.type))}) ${bonusAtk(a)} · DM ${esc(texteDm(a.dm || "—", a, a.type))}${texteValeurs(a) ? ` · ${esc(texteValeurs(a))}` : ""}${a.zone ? ` · ${esc(texteZone(a.zone))}` : ""}`).join("<br>") || "Aucune attaque"}</div>
      ${c.resistances?.length ? `<div class="stats dg-eff"><b>Résistances</b> ${esc(texteResistances(c.resistances))}</div>` : ""}
      ${c.capacites ? `<div class="capa">${esc(c.capacites)}</div>` : ""}
      <div class="usages">
        <span class="hint">Capacités à usage limité : touchez celle qui vient d'être utilisée dans ce combat.</span>
        <div class="chips">${[...new Set([...(c.voies || []).filter(n => !(c.actives || []).some(x => n.startsWith(x.nom))), ...(c.utilise || [])])].map(n => {
          const u = (c.utilise || []).includes(n);
          return `<button type="button" class="ghost${u ? " used" : ""}" data-a="usage" data-id="${id}" data-cap="${esc(n)}" data-u="${u ? 1 : 0}" title="${u ? "Utilisée : toucher pour la rendre" : "Marquer comme utilisée"}">${u ? "✓ " : ""}${esc(n)}</button>`;
        }).join("")}</div>
        <div class="row"><input id="ficheCap" maxlength="80" placeholder="Autre capacité utilisée" aria-label="Autre capacité utilisée"><button type="button" data-a="usageLibre" data-id="${id}">Noter</button></div>
      </div>
      ${c.actives?.length ? `<div class="usages">
        <span class="hint">Capacités de ses voies : touchez pour les utiliser (le MJ valide).</span>
        <div class="chips">${c.actives.map(x => {
          const r = restantes(c, x);
          return `<button type="button" class="ghost${r === 0 ? " used" : ""}" data-a="capa" data-id="${id}" data-cle="${esc(x.cle)}" title="${esc(x.texte || "")}"${r === 0 ? " disabled" : ""}>${esc(x.nom)}${x.fois ? ` · ${r}/${x.fois} ${parLib(x.par)}` : ""}</button>`;
        }).join("")}</div>
      </div>` : ""}
      <div class="menu-combat deux">
        <button type="button" data-a="viser" data-id="${id}">🎯 Prendre pour cible</button>
        <button type="button" data-a="tester" data-id="${id}">🎲 ${TESTS.length ? "Faire un test" : "Test de caractéristique"}</button>
        ${DEMANDES.length ? `<button type="button" data-a="demander" data-id="${id}">🎲 ${esc(TITRE_DEMANDES)}</button>` : ""}
        <button type="button" data-a="etatPour" data-id="${id}">Appliquer un état</button>
        <button type="button" data-a="effetPour" data-id="${id}">✦ Poser un effet</button>
        <button type="button" data-a="edit" data-id="${id}">✎ Modifier</button>
        <button type="button" data-a="up" data-id="${id}">▲ Monter dans l'ordre</button>
        <button type="button" data-a="down" data-id="${id}">▼ Descendre dans l'ordre</button>
      </div>`);
  }

  function rendreActif() {
    const c = cur(), box = $e("#activeCard");
    if (!c) { box.className = "active-card"; box.innerHTML = `<p class="empty">Ajoutez des combattants pour commencer.</p>`; return; }
    box.className = "active-card " + c.camp;
    const ee = etatsDe(c), warn = [];
    if (c.a_saisir?.length) warn.push(`À saisir sur sa feuille : ${nomsASaisir(c)}.`);
    if (c.pv <= 0) warn.push(c.camp === "pj" ? "Inconscient : aucune action." : "Hors de combat.");
    const bloq = ee.filter(e => ETATS[e]?.bloque);
    if (bloq.length) warn.push(`${bloq.join(", ")} : ne peut pas agir ce tour.`);
    ee.filter(e => ETATS[e]?.description && !ETATS[e].bloque && !ETATS[e].action).forEach(e => warn.push(`${e} : ${ETATS[e].description}`));
    const by = st.ordre.map(i => st.cbts[i]).filter(o => o.cible === c.id && o.pv > 0).map(o => o.nom);
    const t = st.cbts[c.cible];
    const L = { A: "Attaque (A)", M: "Mouvement (M)", L: "Limitée (L)" };
    box.innerHTML = `<div class="active-tete"><button type="button" class="active-name" data-a="fiche" data-id="${c.id}" title="Attaques, capacités, états…">${esc(c.nom)}</button>
        <span class="stats">${[CAMP[c.camp], `${c.pv}/${c.pvMax} ${esc(PV)}`, ...chiffres(c), ...enReserve(c)].join(" · ")}</span></div>
      ${warn.length ? `<div class="warnbox">${warn.map(esc).join("<br>")}</div>` : ""}
      <div class="acts">${["A", "M", "L"].filter(k => !BUDGET.length || maxi(k)).map(k => {
        const used = nb(c, k), r = possible(c, k), sur = BUDGET.length ? maxi(k) : 2;
        const lbl = k === "M" ? `<span class="long">Mouvement</span><span class="court">Mouv.</span> (M)${used ? ` ${used}/${sur}` : ""}` : L[k];
        return `<button type="button" class="act${used ? " used" : ""}" data-act="${k}"${r || st.termine ? " disabled" : ""} title="${esc(r || "Marquer cette action comme utilisée")}">${used && k !== "M" ? "✓ " : ""}${lbl}</button>`;
      }).join("")}
        ${POSTURES.map(p => `<button class="act" data-a="defense" data-e="${esc(p.nom)}"${st.termine || possible(c, LETTRE[p.action]) || ee.includes(p.nom) ? " disabled" : ""} title="${esc(possible(c, LETTRE[p.action]) || p.description || "")}">${esc(p.nom)}${Object.values(p.modifs || {}).slice(0, 1).map(n => " " + signe(n)).join("")} (${LETTRE[p.action]})</button>`).join("")}
      </div>
      <p class="hint ligne2 reste" title="Une action utilisée ne se rend pas : « Annuler » corrige une erreur.">Reste : <b>${esc(resteActions(c))}</b>${t ? ` · dernière cible : <b>${esc(t.nom)}</b>` : ""}${by.length ? ` · ciblé par <b>${esc(by.join(", "))}</b>` : ""}</p>`;
  }

  const option = (c, sel) => `<option value="${c.id}"${c.id === sel ? " selected" : ""}>${esc(c.nom)}${c.pv <= 0 ? " (à terre)" : ""} — ${CAMP[c.camp]}</option>`;

  function rendreSelects() {
    const tous = st.ordre.map(i => st.cbts[i]);
    if (!st.cbts[ui.att]) ui.att = cur()?.id ?? null;
    const A = st.cbts[ui.att];
    $e("#aAtt").innerHTML = tous.map(c => option(c, ui.att)).join("");
    const cand = A ? tous.filter(o => o.id !== A.id).sort((x, y) => foes(A, y) - foes(A, x)) : tous;
    // cible choisie automatiquement : on préfère toujours un adversaire debout s'il en existe un
    const T = st.cbts[ui.tgt];
    const adversaire = A && cand.find(o => foes(A, o) && o.pv > 0);
    if (!T || ui.tgt === ui.att || (ui.tgtAuto && adversaire && !foes(A, T))) { ui.tgt = adversaire ? adversaire.id : cand[0]?.id ?? null; ui.tgtAuto = true; }
    $e("#aTgt").innerHTML = cand.map(c => option(c, ui.tgt)).join("");
    const atks = A?.attaques || [];
    if (ui.atk >= atks.length) ui.atk = atks.length ? 0 : -1;
    $e("#aAtk").innerHTML = (ui.atk === AUCUNE ? `<option value="${AUCUNE}" selected disabled>Aucune : à choisir</option>` : "") + atks.map((a, i) => `<option value="${i}"${i === ui.atk ? " selected" : ""}>${esc(a.nom)} (${esc(nomAttaque(a.type))} ${bonusAtk(a)})</option>`).join("")
      + `<option value="-1"${ui.atk === -1 ? " selected" : ""}>Attaque libre (bonus via « divers »)</option>`;
    if (ui.dmAuto) { $e("#aDm").value = atks[ui.atk]?.dm || ""; ui.dmAuto = false; }
    if (A) {
      choisirAction(A);
      [...$e("#aAct").options].forEach(o => { const r = possibleAttaque(A, o.value); o.disabled = !!r; o.title = r; });
      $e("#aAct").value = ui.act;
      const r = possibleAttaque(A, ui.act);
      $e("#actInfo").textContent = r || (!BUDGET.length ? "" : { A: "Consomme l'action d'attaque du tour.", L: "Consomme tout le tour (capacité limitée).", LS: "Attaque supplémentaire de la capacité limitée déjà lancée ce tour.", G: "Ne consomme rien : à réserver aux attaques gratuites prévues par une capacité ou une règle (riposte…)." }[ui.act]);
      $e("#bAtk").disabled = !!r || st.termine;
    }
    const eWho = $e("#eWho"), ew = st.cbts[eWho.value] ? eWho.value : ui.tgt;
    eWho.innerHTML = tous.map(c => option(c, ew)).join("");
    const reel = !virtuel(A);
    const zone = zoneAttaque(A);
    $e("#natWrap").hidden = !reel || (!!zone && zone.jet !== "commun");
    rendreCouts(A);
    $e("#modeInfo").textContent = reel ? "🎲 dés réels" : "dés virtuels";
    $e("#bAtk").textContent = reel ? "Résoudre l'attaque" : "Lancer l'attaque";
    $e("#eDesc").textContent = descEtat($e("#eWhat").value);
  }
  // une case de coût par ressource que l'attaquant peut dépenser ; la saisie survit aux rendus
  function rendreCouts(A) {
    const box = $e("#aCouts"), l = coutables(A, A?.actives?.find(x => x.cle === ui.capa)?.action?.cout), cle = (A?.id || "") + l.map(r => r.cle).join();
    if (box.dataset.cle !== cle) {
      box.dataset.cle = cle;
      box.innerHTML = l.map(r => `<label class="s">Coût ${esc(r.nom)}<input data-cout="${esc(r.cle)}" type="number" min="0" value="0" inputmode="numeric"></label>`).join("");
    }
    $$("label", box).forEach((x, i) => { x.title = `${A.nom} : ${l[i].actuel} ${l[i].nom} sur ${l[i].max}`; });
  }
  const lireCouts = box => Object.fromEntries($$("[data-cout]", box).map(i => [i.dataset.cout, Math.max(0, +i.value || 0)]).filter(([, n]) => n));
  const poserCouts = couts => $$("[data-cout]", $e("#aCouts")).forEach(i => { i.value = propre(couts, i.dataset.cout) || 0; });
  const descEtat = nom => !nom.trim() ? "" : ETATS[nom.trim()] ? ETATS[nom.trim()].description || "" : "État libre : il n'a pas d'effet, c'est une note sur le combattant.";

  // Les réglages du jet que le pack propose : variantes de l'attaquant, défense de la cible. Ils se
  // refont quand l'attaque, la cible ou leurs états changent ; sinon, ce que le MJ a choisi reste.
  function rendreOptions(a, t, typ, autoCrit) {
    const box = $e("#aOpt"), jet = jetDe(typ?.jet), jetD = jetDe(typ?.jet_defense), defenses = autoCrit ? [] : typ?.defenses || [];
    const va = variantesDe(a, typ?.jet), vd = variantesDe(t, typ?.jet_defense), reel = !virtuel(t);
    const cle = JSON.stringify([a.id, t.id, ui.atk, typ?.cle, va, vd, defenses.length, reel]);
    if (box.dataset.cle !== cle) {
      box.dataset.cle = cle; box.dataset.varA = box.dataset.varD = "";
      const cases = casesVariantes(jet, va) + champsParametres(jet), casesD = defenses.length ? casesVariantes(jetD, vd) : "";
      box.innerHTML = (cases ? `<div class="opt-att">${cases}</div>` : "") + (defenses.length ? `<div class="opt-def">
          <label>Défense<select id="aDef" aria-label="Défense de la cible" title="Ce que la cible oppose">${defenses.map(d => `<option value="${esc(d.cle)}">${esc(d.nom)}</option>`).join("")}<option value="">Aucune</option></select></label>
          <span class="opt-des"><label class="s"${reel ? "" : " hidden"}>Son dé<input id="aNatOpp" type="number" min="1" inputmode="numeric"></label>
          <label class="s">Son bonus<input id="aDivOpp" type="number" value="0"></label></span>
          ${casesD}</div>` : "");
      box.hidden = !box.innerHTML;
    }
    const att = $(".opt-att", box), def = $(".opt-def", box);
    if (att) direAnnulees(att, jet);
    champDes($e("#aNat"), jet, att ? variantesCochees(att) : [], facesMax(a, typ?.jet, DE));
    if (def) {
      const oppose = !!$e("#aDef").value;
      $$(".opt-des,[data-variantes]", def).forEach(x => { x.hidden = !oppose; });
      if (jetD) { direAnnulees(def, jetD); champDes($e("#aNatOpp"), jetD, variantesCochees(def), facesMax(t, typ.jet_defense, 1000)); }
    }
  }

  // le type des dégâts et les dégâts en plus du coup préparé, comme le serveur les retient
  function rendreDegats(a) {
    const box = $e("#aDg"), atk = a?.attaques?.[ui.atk] || {}, x = ui.capa && a?.actives?.find(y => y.cle === ui.capa)?.action;
    const dm = $e("#aDm").value.trim();
    let type = atk.type_degats, parts = atk.parts || [];
    if (x?.degats) { type = x.type_degats; parts = dm ? x.parts || [] : []; }
    else if (x) { type = x.type_degats || type; parts = [...parts, ...(x.parts || [])]; }
    const valeurs = texteValeurs(atk);
    const t = a && typesDegats().length ? texteDm(dm, { type_degats: type, parts }, atk.type || "") : "";
    const montre = t && (parts.length || t !== dm);
    box.hidden = !montre && !valeurs;
    box.textContent = [montre && `Dégâts : ${t}`, valeurs].filter(Boolean).join(" · ");
    box.title = box.textContent;
  }

  function rendreVs() {
    const a = st?.cbts[ui.att], t = st?.cbts[ui.tgt];
    rendreDegats(a);
    const zone = zoneAttaque(a), liste = $e("#aZone");
    liste.hidden = !zone;
    $e("#aTgt").closest("label").hidden = !!zone;
    $e("#atkForm").classList.toggle("zone", !!zone);
    if (a) $e("#natWrap").hidden = virtuel(a) || (!!zone && zone.jet !== "commun");
    if (!zone) liste.zone = null;
    if (!a || (!t && !zone)) { $e("#vs").innerHTML = ""; $e("#mods").textContent = ""; return; }
    const atk = a.attaques?.[ui.atk];
    const typ = typeAtk(atk?.type) || V.attaques[0], jet = typ?.jet, sorte = (typ?.nom || "").toLowerCase();
    const m = [];
    let malusA = 0, malusT = 0, autoCrit = false;
    etatsDe(a).forEach(e => {
      const E = ETATS[e] || {};
      const v = (typ?.lit || []).reduce((n, k) => n + (propre(E.modifs, k) || 0), 0);
      if (v) { malusA += v; m.push(`${a.nom} ${e.toLowerCase()} : ${signe(v)} en attaque (${sorte})`); }
      const f = E.jets?.[jet]?.faces_max;
      if (f && f < DE) m.push(`${a.nom} ${e.toLowerCase()} : d${f} au lieu du d${DE}`);
    });
    (zone ? [] : etatsDe(t)).forEach(e => {
      const E = ETATS[e] || {}, v = typ?.valeur && propre(E.modifs, typ.valeur) || 0;
      if (v) { malusT += v; m.push(`${t.nom} ${e.toLowerCase()} : ${signe(v)} en ${typ.contre}`); }
      if (E.critique_automatique) { autoCrit = true; m.push(`${t.nom} ${e.toLowerCase()} : touché d'office, au mieux`); }
    });
    const de = facesMax(a, jet, DE);
    const tot = (atk?.bonus || 0) + malusA + (+$e("#aDiv").value || 0);
    if (zone) { // chaque cible a sa défense et sa sauvegarde : restent les réglages de l'attaquant
      rendreOptions(a, a, typ, true);
      const variantes = () => { const o = $(".opt-att", $e("#aOpt")); return o ? variantesCochees(o) : variantesDe(a, jet); };
      Z.cibles(liste, { att: a, zone, typ: typ || {}, sel: ui.zSel, def: ui.zDef, variantes, refaire: rendreVs });
      $e("#vs").innerHTML = `<div><span class="who">${esc(a.nom)}</span> <span class="num hint">d${de} ${auPlus(jet) ? `sous ${tot}` : signe(tot)}</span></div>
        <div class="arrow">→</div><div><span class="who">Zone</span> <span class="num hint">${ui.zSel.size} cible${ui.zSel.size > 1 ? "s" : ""}</span></div>`;
      $e("#mods").textContent = m.join(" · ");
      return;
    }
    rendreOptions(a, t, typ, autoCrit);
    const vise = V.valeurs.filter(v => v.cle !== V.initiative && !caracs.has(v.cle)).map(v => [v, inconnue(t, v.cle) ? "?" : valeur(t, v.cle) + (v.cle === typ?.valeur ? malusT : 0)])
      .filter(([v, n]) => n || v.cle === typ?.valeur).map(([v, n]) => `${esc(v.nom)} ${n}`);
    $e("#vs").innerHTML = `<div><span class="who">${esc(a.nom)}</span> <span class="num hint">d${de} ${auPlus(jet) ? `sous ${tot}` : signe(tot)}</span></div>
      <div class="arrow">→</div>
      <div><span class="who">${esc(t.nom)}</span> <span class="num hint">${[...vise, `${t.pv} ${esc(PV)}`].join(" · ")}</span></div>`;
    if (typ?.critique && critDe(a) < DE && de === DE && !autoCrit) m.push(`Critique sur ${critDe(a)}–${DE}`);
    if (a.camp === "pj") for (const r of reserves(a).filter(r => apresJet.has(r.cle) && r.actuel > 0 && (jetDe(jet)?.depenses || []).some(d => d.ressource === r.cle))) m.push(`${r.nom} : ${r.actuel}, à dépenser après le jet si besoin`);
    if (typ?.ressource) m.push(`Vise ${typ.ressource.nom}, pas ${PV}`);
    $e("#mods").textContent = m.join(" · ");
  }

  // Le résultat prend la place du formulaire : ni fenêtre, ni hauteur en plus. En dés réels, on y
  // saisit le total des dés de dégâts ; critique et RD sont appliqués par le moteur.
  function rendreResultat() {
    const r = st.resultat, box = $e("#result");
    if (st.zone) {
      const montreZone = ui.zFerme !== signature(st.zone);
      $e("#atkForm").hidden = montreZone;
      if (montreZone) { Z.resultat(box); poserEncaisse(box); } else box.innerHTML = "";
      return;
    }
    ui.zFerme = null;
    const montre = !!r && ui.resFerme !== r.evt;
    $e("#atkForm").hidden = montre;
    if (!montre) { box.innerHTML = ""; return; }
    const t = st.cbts[r.cible], a = st.cbts[r.att];
    const titre = { hit: "Touché", crit: "Coup critique !", miss: st.evts?.[r.evt - 1]?.ec ? "Échec critique" : "Raté" }[r.verdict];
    // les dégâts du palier : × 2 sur le total, sur les dés, ou au maximum
    const degats = r.jet?.verdict?.degats, mult = degats?.sur === "total" ? Math.max(1, degats.facteur) : 1, reduction = V.reduction || "réduction";
    const consigne = [!degats || (degats.sur !== "max" && degats.facteur <= 1) ? "" : degats.sur === "max" ? "dés au maximum" : `${degats.sur === "des" ? "dés" : "total"} × ${degats.facteur}`, texteRelance(degats)].filter(Boolean).join(", ");
    if (r.jet?.a_choisir) { // rien n'est jugé tant que les dés gardés ne sont pas choisis
      if (box.dataset.choix === String(r.evt)) return;
      box.dataset.choix = r.evt;
      box.innerHTML = `<div class="result"><div class="verdict">Dés à choisir</div><div class="calc">${esc(a?.nom || "?")} → ${esc(t?.nom || "?")} · ${esc(r.attaque)}</div>${vueChoix(r.jet, !virtuel(a), "")}</div>`;
      poserRelances(box, jetDe(r.jet.jet));
      return;
    }
    delete box.dataset.choix;
    const attente = r.verdict !== "miss" && t && r.applique === null;
    const d = r.defense, variantes = l => (l?.length ? ` · ${esc(l.join(", "))}` : ""), annulees = l => (l?.length ? ` · s'annulent : ${esc(l.join(" et "))}` : "");
    let h = `<div class="result ${r.verdict}"><div class="verdict">${esc(r.contree ? `Contré : ${d.nom}` : r.palier || titre)}${r.localisation ? ` <small>· ${esc(r.localisation)}</small>` : ""}</div>
      <div class="calc">${esc(a?.nom || "?")} → ${esc(t?.nom || "?")} · ${esc(r.attaque)}</div><div class="calc">${esc(r.calc)}${r.contree ? ` · ${esc(r.palier)}` : ""}${r.calc.includes(", avec ") ? "" : variantes(r.variantes)}${annulees(r.annulees)}</div>
      ${desSortis(r.jet?.des)}
      ${d ? `<div class="calc">${esc(t?.nom || "?")}, ${esc(d.nom)} : ${esc(d.jet.calc)} · ${esc(d.jet.palier)}${d.jet.calc.includes(", avec ") ? "" : variantes(d.jet.variantes)}${annulees(d.jet.annulees)}</div>` : ""}`;
    // un coup typé ou à plusieurs parts : le détail part par part
    const parts = r.degats_parts || [], nomPart = x => x.nom || (x.type_degats ? nomType(x.type_degats) : "Sans type");
    // à saisir : les parts du coup, et les dés en plus du palier, jamais multipliés
    const plus = r.dm_plus ? [{ nom: "En plus", dm: r.dm_plus }] : [];
    const aSaisir = parts.length ? [...parts, ...plus] : plus.length ? [{ nom: "Dégâts", dm: r.dm_a_lancer || r.dm_expr }, ...plus] : [];
    // ce qui reste après la réduction, avant que la cible encaisse
    const net = r.encaissement?.avant ?? r.final, ou = r.jauge ? ` (${r.jauge})` : "";
    if (r.verdict !== "miss" && t) {
      if (r.dm_reel && attente && aSaisir.length && r.final == null) {
        h += `<div class="calc">Dégâts à lancer, part par part${consigne ? ` · critique : ${consigne}` : ""}${r.dm_jet ? ` · le jet ajoute ${signe(r.dm_jet)} à la part principale` : ""}${r.retire ? ` · ${esc(reduction)} ${r.retire}` : ""}</div>
          <div class="dmrow des parts">${aSaisir.map((x, i) => `<label class="s">${esc(nomPart(x))} <small>${esc(x.a_lancer || x.dm || "sans formule")}</small><input type="number" min="0" class="rPart" id="rPart-${r.evt}-${i}" data-nom="${esc(nomPart(x))}" inputmode="numeric"></label>`).join("")}
            <button class="primary big" data-a="applyDes" title="Appliquer à ${esc(t.nom)}">Appliquer</button><button class="ghost" data-a="skipDm">Ignorer</button>
            <span class="num calcul-dm" id="rApercu"></span></div>`;
      } else if (r.dm_reel && attente && r.final == null) {
        h += `<div class="calc">Dégâts à lancer : ${esc(r.dm_a_lancer || r.dm_expr || "pas de formule")}${consigne ? ` · critique : ${consigne}` : ""}${r.dm_jet ? ` · le jet ajoute ${signe(r.dm_jet)}` : ""}${r.retire ? ` · ${esc(reduction)} ${r.retire}` : ""}</div>
          <div class="dmrow des"><label class="s">Total des dés<input type="number" min="0" id="rDes" data-keep="no" inputmode="numeric" aria-label="Total des dés de dégâts, bonus compris"></label>
            <button class="primary big" data-a="applyDes" title="Appliquer à ${esc(t.nom)}">Appliquer</button><button class="ghost" data-a="skipDm">Ignorer</button>
            <span class="num calcul-dm" id="rApercu"></span></div>`;
      } else {
        if (r.sans_dm) h += `<p class="hint">Pas de formule de dégâts : saisissez les DM à appliquer.</p>`;
        else if (r.brut !== null && parts.some(x => x.apres != null)) {
          h += parts.map(x => `<div class="calc dg-subie">${esc(nomPart(x))} ${x.brut}${(x.modes || []).map(m => `, ${esc(m.nom)}${m.valeur ? ` ${m.valeur}` : ""} → ${m.apres}`).join("")}${x.des && x.des !== String(x.brut) ? ` <small>(${esc(x.des)})</small>` : ""}</div>`).join("")
            + `<div class="calc">Total ${r.brut}${net !== r.brut ? ` − ${esc(reduction)} ${r.brut - net} = ${net}` : ""}</div>`;
        } else if (r.brut !== null) h += `<div class="calc">DM ${esc(r.dm_detail)} = ${r.brut}${net !== r.brut ? ` − ${esc(reduction)} ${r.brut - net} = ${net}` : ""}</div>`;
        if (r.encaissement) h += encaissement(r, t, attente && !st.termine);
        if (r.applique !== null) h += `<p class="hint">${r.applique} DM appliqués à ${esc(t.nom)}${esc(ou)}.</p>`;
        else if (!aEncaisser(r)) h += `<div class="dmrow"><input type="number" min="0" id="rDm" data-keep="no" value="${r.final ?? ""}" aria-label="Dégâts à appliquer"><button class="primary big" data-a="applyDm">Appliquer à ${esc(t.nom)}${esc(ou)}</button><button class="ghost" data-a="skipDm">Ignorer</button></div>`;
      }
    }
    if (r.verdict === "miss" && !st.termine) h += depenses(r.permises, r.jet, "depense", a, r.contree);
    if (r.effets?.length && !r.effets_faits && attente) h += `<p class="hint">Avec les dégâts : ${esc(texteEffets(r.effets))}.</p>`;
    if (r.effets_coup?.length) h += `<p class="hint">${attente ? "Avec les dégâts" : "Appliqué"} : ${esc(texteEffets(r.effets_coup))}.</p>`;
    h += suites(r, "", attente);
    if (!attente) h += `<div><button type="button" class="${r.verdict === "miss" ? "" : "primary"}" data-a="nouvelleAttaque">Nouvelle attaque</button></div>`;
    const avant = box.innerHTML;
    patch(box, h + `</div>`);
    poserEncaisse(box);
    const des = $e("#rDes");
    if (des) {
      const apercu = () => {
        const v = des.value === "" ? null : Math.max(0, +des.value || 0);
        const brut = v === null ? null : Math.max(0, v * mult + (r.dm_jet || 0));
        $e("#rApercu").textContent = brut === null ? "" : `${mult > 1 || r.dm_jet ? `${v}${mult > 1 ? ` × ${mult}` : ""}${r.dm_jet ? ` ${signe(r.dm_jet)}` : ""} = ${brut}` : brut}${r.retire ? ` − ${reduction} ${r.retire}` : ""}${r.retire || !PACK.pack?.combat?.reduction ? ` → ${Math.max(0, brut - (r.retire || 0))} DM` : " DM"}`;
      };
      des.oninput = apercu;
      des.onkeydown = e => { if (e.key === "Enter") { e.preventDefault(); appliquerDes(); } };
      apercu();
      if (!avant.includes('id="rDes"')) des.focus(); // le résultat vient d'arriver : prêt à saisir
    }
    const saisies = $$(".rPart", box);
    if (saisies.length) {
      // avec un type, ce que la cible y oppose n'est su qu'à la validation
      const apercu = () => {
        const v = saisies.map(i => (i.value === "" ? null : Math.max(0, +i.value || 0)));
        const brut = v.includes(null) ? null : v.reduce((n, x, i) => n + x * (i < aSaisir.length - plus.length ? mult : 1), 0) + (r.dm_jet || 0);
        $e("#rApercu").textContent = brut === null ? "" : parts.some(x => x.type_degats) ? `${brut} avant résistances : le résultat dépend de chaque part`
          : `${brut}${r.retire ? ` − ${reduction} ${r.retire}` : ""} → ${Math.max(0, brut - (r.retire || 0))} DM`;
      };
      saisies.forEach(i => {
        i.oninput = apercu;
        i.onkeydown = e => { if (e.key === "Enter") { e.preventDefault(); appliquerDes(); } };
      });
      apercu();
      if (!avant.includes(`id="${saisies[0].id}"`)) saisies[0].focus();
    }
  }
  /* L'encaissement : ce que la cible fait d'un coup avant de le subir, seulement si le pack le prévoit. */
  const aEncaisser = r => { const e = r.encaissement; return !!e && !e.fait && !e.passe && !e.impossible; };
  function encaissement(r, t, ouvert) {
    const e = r.encaissement, prix = e.cout_texte ? ` (coûte ${e.cout_texte})` : "";
    if (e.impossible) return `<div class="calc">${esc(e.nom)} : ${esc(e.impossible)}</div>`;
    if (e.passe) return `<div class="calc">${esc(e.nom)} : passé.</div>`;
    if (e.fait) return `<div class="calc">${esc(e.nom)}${e.lance ? ` : ${esc(e.lance.calc)} · ${esc(e.lance.palier)}` : ""} · ${e.avant} → ${r.final} DM</div>`
      + (ouvert ? depenses(e.permises, e.lance?.jet, "depenseEnc", t) : "");
    if (!ouvert) return "";
    const jet = jetDe(e.jet), id = `enc-${r.evt}`;
    return `<div class="encaisse" data-encaisse="${esc(r.cible)}"><p><b>${esc(t.nom)}</b> : ${e.avant} DM à encaisser.</p><div class="dmrow">
      ${jet ? `${r.dm_reel && !virtuel(t) ? `<label class="s">Son dé<input type="number" id="${id}-de" data-enc-de="${esc(e.jet)}" inputmode="numeric"></label>` : ""}<label class="s">Bonus divers<input type="number" id="${id}-div" data-enc-div value="0" inputmode="numeric"></label>${champsParametres(jet)}` : ""}
      <button type="button" class="primary big" data-a="encaisser" data-id="${esc(r.cible)}">${esc(e.nom)}${esc(prix)}</button>${e.facultatif ? `<button type="button" data-a="passer" data-id="${esc(r.cible)}">Passer</button>` : ""}</div></div>`;
  }
  const poserEncaisse = box => $$("[data-enc-de]", box).forEach(i => {
    const t = st.cbts[i.closest("[data-encaisse]").dataset.encaisse];
    champDes(i, jetDe(i.dataset.encDe), variantesDe(t, i.dataset.encDe), facesMax(t, i.dataset.encDe, 1000));
  });
  function encaisser(b) {
    const z = b.closest("[data-encaisse]"), i = $("[data-enc-de]", z), t = st.cbts[b.dataset.id];
    const des = i ? saisirDes(i, ` par ${t.nom}`) : null;
    if (i && !des) return;
    send({ type: "encaisser", id: b.dataset.id, ...(des ? { des } : { opp_auto: true }), divers: Math.trunc(+$("[data-enc-div]", z)?.value || 0), parametres: lireParametres(z) });
  }
  // Ce que le pack permet de payer après ce jet (un point de chance…) ; oppose : le seuil ne décide pas seul.
  // le choix des dés gardés ; sur : "" pour l'attaque, "test"
  const vueChoix = (j, reel, sur) => `${choixDes(j.des, j.a_choisir, { jet: jetDe(j.jet), reel })}<div class="dmrow"><button type="button" class="primary big" data-a="garder" data-sur="${sur}">Garder ces dés</button></div>`;
  // ce que propose un verdict : ses effets, puis la table à lancer
  function suites(r, sur, attente = false) {
    if (st.termine) return "";
    const cible = sur ? r.jet.id : r.cible, att = sur ? "" : r.att;
    return (r.effets?.length && !attente ? (r.effets_faits ? `<p class="hint">Appliqué : ${esc(texteEffets(r.effets))}.</p>` : `<div class="dmrow"><button type="button" data-a="effets" data-sur="${sur}">Appliquer : ${esc(texteEffets(r.effets))}</button></div>`) : "")
      + (r.table ? `<div class="dmrow"><button type="button" data-a="table" data-cle="${esc(r.table.cle)}" data-id="${esc(cible)}" data-att="${esc(att)}">Lancer la table « ${esc(r.table.nom)} »</button></div>` : "");
  }
  function rendreReserves(l) { $e("#reserves").innerHTML = vueReserves(l, !lectureSeule()); }
  // La ligne tirée d'une table : elle se lit, et rien ne change avant « Appliquer ».
  function rendreTirage() {
    const t = st.tirage, box = $e("#tirage");
    if (!t) { box.innerHTML = ""; return; }
    const quoi = [t.etat && `état ${t.etat}${t.duree ? ` (${t.duree} round${t.duree > 1 ? "s" : ""})` : ""}`, t.degats && `dégâts ${t.degats}${t.montant != null ? ` = ${t.montant}` : ""}`, t.effets?.length && texteEffets(t.effets)].filter(Boolean).join(" · ");
    patch(box, `<div class="result tirage"><div class="tirage-tete"><b>${esc(t.nom)}</b> <span class="num hint">${esc(t.calc)}</span><button type="button" class="icon ghost" data-a="tableFermer" aria-label="Fermer la table">✕</button></div>
      <p>${esc(t.texte)}</p>${quoi ? `<div class="dmrow"><span class="calc">${esc(t.nom_cible || "")} : ${esc(quoi)}</span>${t.applique ? `<span class="hint">Appliqué.</span>` : `${t.degats && t.montant == null ? `<label class="s">Total des dés<input type="number" min="0" id="tirageDm" inputmode="numeric"></label>` : ""}<button type="button" class="primary" data-a="tableAppliquer">Appliquer</button>`}</div>` : ""}
      ${t.suite ? `<div class="dmrow"><button type="button" data-a="table" data-cle="${esc(t.suite.cle)}" data-id="${esc(t.id || "")}" data-att="${esc(t.att || "")}">Puis lancer « ${esc(t.suite.nom)} »</button></div>` : ""}</div>`);
  }
  function rendreTable() {
    if (!TABLES.length || !st) return;
    const tous = st.ordre.map(i => st.cbts[i]);
    for (const [k, vide, v] of [["#bTableQui", "Personne : lire seulement", ui.tgt], ["#bTablePar", "Personne", ui.att]]) {
      const s = $e(k), avant = s.options.length ? s.value : v;
      s.innerHTML = `<option value="">${vide}</option>` + tous.map(c => option(c, avant)).join("");
    }
  }
  function depenses(permises, lance, action, c, oppose = false, pour = c?.id) {
    const jet = jetDe(lance?.jet);
    return (permises || []).map(x => {
      const d = aideDepense(jet, jet?.depenses?.find(y => y.cle === x.cle), oppose ? null : lance.seuil, lance.total);
      const plus = d?.plus || 0, manque = d?.manque || 0;
      const reste = c?.ressources?.[x.ressource]?.actuel ?? 0;
      const aide = plus && manque > 0 ? (manque <= d.gain ? `Il manque ${manque} : la dépense suffit. ` : `Il manque ${manque} : même avec ${signe(plus)}, le jet échoue. `) : "";
      return `<div class="dmrow">${champMontant(x)}<button data-a="${action}" data-cle="${esc(x.cle)}" data-id="${esc(pour || "")}">Dépenser : ${esc(majuscule(x.nom))}${plus ? ` (${signe(plus)})` : ""}${x.cout > 1 ? `, ${x.cout} ${esc(nomRessource(x.ressource))}` : ""}</button><span class="hint">${aide}Reste ${reste} ${esc(nomRessource(x.ressource))}.</span></div>`;
    }).join("");
  }
  function appliquerDes() {
    const parts = $$(".rPart", $e("#result"));
    if (parts.length) { // un total par part : une case vide n'est jamais comptée 0
      const vide = parts.find(i => i.value === "" || +i.value < 0);
      if (vide) { vide.focus(); toast(`Saisissez les dés de dégâts « ${vide.dataset.nom} » lancés à la table.`); return; }
      send({ type: "appliquer_dm", cle: "des", valeurs: parts.map(i => Math.floor(+i.value)) });
      return;
    }
    const des = $e("#rDes");
    if (!des || des.value === "" || +des.value < 0) { des?.focus(); toast("Saisissez le total des dés de dégâts lancés à la table."); return; }
    send({ type: "appliquer_dm", cle: "des", valeur: Math.floor(+des.value) });
  }

  function rendreTest() {
    const tous = st.ordre.map(i => st.cbts[i]);
    const w = $e("#tWho"); let who = st.cbts[ui.tWho] ? ui.tWho : (st.cbts[ui.tgt] ? ui.tgt : cur()?.id);
    w.innerHTML = tous.map(c => option(c, who)).join("");
    const o = $e("#tOppWho"); let opp = st.cbts[ui.tOpp] && ui.tOpp !== who ? ui.tOpp : (tous.find(c => c.id !== who && st.cbts[who] && foes(st.cbts[who], c))?.id || tous.find(c => c.id !== who)?.id);
    o.innerHTML = tous.filter(c => c.id !== who).map(c => option(c, opp)).join("");
    if (ui.tMode === "pack") { rendreTestPack(tous, st.cbts[who], st.cbts[opp]); return; }
    for (const k of ["#tForm", "#tFormOpp", "#tContreWrap"]) if ($e(k)) $e(k).hidden = true;
    $e("#tCarWrap").hidden = $e("#tOppCarWrap").hidden = false;
    const opposition = ui.tMode === "opp";
    $e("#tPack")?.setAttribute("aria-pressed", false);
    $e("#tNatWrap span").textContent = "Dé gardé"; $e("#tNatOppWrap span").textContent = "Dé opposant";
    $e("#tDiff").setAttribute("aria-pressed", !opposition); $e("#tOpp").setAttribute("aria-pressed", opposition);
    $e("#tDiffWrap").hidden = opposition; $e("#tOppWrap").hidden = !opposition;
    const C = st.cbts[who], O = st.cbts[opp];
    // les caractéristiques du pack ; sans lui, celles que portent les combattants
    const cles = caracsMonstre(Object.assign({}, ...tous.map(c => c.valeurs)));
    const options = cles.map(([k, n]) => `<option value="${esc(k)}">${esc(n)}</option>`).join("");
    for (const sel of [$e("#tCar"), $e("#tOppCar")]) if (sel.dataset.l !== options) {
      const v = sel.value;
      sel.innerHTML = options; sel.dataset.l = options;
      if (cles.some(([k]) => k === v)) sel.value = v;
    }
    $e("#tNatWrap").hidden = virtuel(C); $e("#tNatOppWrap").hidden = !opposition || virtuel(O);
    if (C) {
      const car = $e("#tCar").value, m = propre(C.valeurs, cles.find(([k]) => k === car)?.[2]) ?? 0, s = V.superieures && (C.superieures || []).includes(car);
      const reduit = facesMax(C, V.test, DE_TEST);
      const jet = jetDe(V.test), jetO = jetDe(jet?.opposition?.jet) || jet;
      const va = [...new Set([...variantesDe(C, V.test), ...(s && V.superieure ? [V.superieure] : [])])], vo = opposition && O ? variantesDe(O, jetO?.cle) : [];
      const boxV = $e("#tVar"), cleV = JSON.stringify([C.id, opposition && O?.id, car, va, vo]);
      if (boxV.dataset.cle !== cleV) {
        boxV.dataset.cle = cleV; boxV.dataset.varA = boxV.dataset.varD = "";
        const a = casesVariantes(jet, va), b = opposition && O ? casesVariantes(jetO, vo) : "";
        boxV.innerHTML = (a ? `<div class="opt-att">${b ? `<b>${esc(C.nom)}</b> ` : ""}${a}</div>` : "") + (b ? `<div class="opt-def"><b>${esc(O.nom)}</b> ${b}</div>` : "");
        boxV.hidden = !boxV.innerHTML;
      }
      const vA = $(".opt-att", boxV), vO = $(".opt-def", boxV);
      if (vA) direAnnulees(vA, jet);
      if (vO) direAnnulees(vO, jetO);
      if (jet) champDes($e("#tNat"), jet, vA ? variantesCochees(vA) : [], reduit);
      if (jetO && O) champDes($e("#tNatOpp"), jetO, vO ? variantesCochees(vO) : [], facesMax(O, jetO.cle, 1000));
      $e("#tInfo").textContent = `${C.nom} : ${cles.find(([k]) => k === car)?.[1] || car} ${["carac.", "mod."].some(p => inconnue(C, p + car)) ? "à saisir sur sa feuille" : auPlus(V.test) ? m : signe(m)}${s ? " (supérieure)" : ""}${reduit !== DE_TEST ? ` · d${reduit} à cause de son état` : ""}.${opposition && jetDe(V.test)?.opposition?.egalite !== "attaquant" ? " Égalité : le défenseur l'emporte." : ""}${virtuel(C) ? "" : " Dés réels : saisissez le dé conservé."}`;
    }
    resultatTest();
  }
  /* Un test du pack : la compétence ou la caractéristique, et ce que son jet demande. */
  let FT = null, FTO = null;
  function rendreTestPack(tous, C, O) {
    $e("#tPack").setAttribute("aria-pressed", true); $e("#tDiff").setAttribute("aria-pressed", false); $e("#tOpp").setAttribute("aria-pressed", false);
    $e("#tDiff").hidden = $e("#tOpp").hidden = !V.test;
    $e("#tPack").parentElement.hidden = !V.test;
    for (const k of ["#tDiffWrap", "#tCarWrap", "#tOppCarWrap", "#tVar"]) $e(k).hidden = true;
    $e("#tForm").hidden = false; $e("#tInfo").textContent = "";
    $e("#tNatWrap span").textContent = "Dés lancés"; $e("#tNatOppWrap span").textContent = "Dés de l'adversaire";
    if (C) {
      const reel = !virtuel(C), reelO = O && !virtuel(O), contre = $e("#tContre");
      const pour = (c, x) => ({ competences: V.competences, caracs: V.caracs.map(k => ({ cle: k.cle.replace(/^(carac|mod)\./, ""), nom: k.nom })), jet: jetDe, mj: true, qui: c.id,
        valeurs: Object.fromEntries(Object.entries(c.valeurs || {}).filter(([k]) => !inconnue(c, k))), libres: Object.keys(c.valeurs || {}).filter(k => k.startsWith("libre.")).map(k => k.slice(6)), variantesDe: j => variantesDe(c, j), ...x });
      let t = null;
      FT = formulaireTest($e("#tForm"), pour(C, { id: "tp", tests: TESTS.map(x => (contre.checked ? { ...x, difficulte: false } : x)),
        change: (x, jet, v) => {
          const autre = t && t !== x.cle;
          t = x.cle;
          const peut = !!jet?.opposition && !!O;
          $e("#tContreWrap").hidden = !peut;
          if (!peut) contre.checked = false;
          if (jet) champDes($e("#tNat"), jet, v, facesMax(C, jet.cle, 1000));
          if (autre) setTimeout(rendreTest); // l'adversaire répond par la même sorte de test
        } }));
      const oppose = contre.checked, x = FT.test(), jetO = jetDe(jetDe(x.jet)?.opposition?.jet) || jetDe(x.jet);
      $e("#tOppWrap").hidden = $e("#tFormOpp").hidden = !oppose;
      if (oppose) FTO = formulaireTest($e("#tFormOpp"), pour(O, { id: "tpo", tests: [{ ...x, jet: jetO.cle, difficulte: false, divers: false }], change: (_, j, v) => champDes($e("#tNatOpp"), j, v, facesMax(O, j.cle, 1000)) }));
      $e("#tNatWrap").hidden = !reel; $e("#tNatOppWrap").hidden = !oppose || !reelO;
    }
    resultatTest();
  }
  const testerPack = () => {
    const C = st.cbts[$e("#tWho").value], O = $e("#tContre").checked ? st.cbts[$e("#tOppWho").value] : null;
    const c = FT?.corps(), o = c && O ? FTO.corps() : null;
    if (!c || (O && !o)) return;
    const des = virtuel(C) ? null : saisirDes($e("#tNat"), ""), desOpp = O && !virtuel(O) ? saisirDes($e("#tNatOpp"), " par l'adversaire") : null;
    if ((!virtuel(C) && !des) || (O && !virtuel(O) && !desOpp)) return;
    lancerJet({ type: "test", id: C.id, ...c, ...(des ? { des } : {}),
      ...(O ? { opposant: O.id, competence_opp: o.competence, carac_opp: o.carac, valeur_opp: o.valeur, parametres_opp: o.parametres, variantes_opp: o.variantes, ...(desOpp ? { des_opp: desOpp } : {}) } : {}),
      etat_echec: $e("#tEtat").value.trim(), duree: +$e("#tDuree").value || 0 }, () => { $e("#tNat").value = ""; $e("#tNatOpp").value = ""; rendreTest(); });
  };
  function resultatTest() {
    $e("#bTest").disabled = st.termine;
    const r = st.test, box = $e("#tRes");
    if (!r) { box.innerHTML = ""; return; }
    const j = r.jet, cj = st.cbts[j.id];
    if (j.jet?.a_choisir) {
      const k = JSON.stringify([j.id, j.jet.des]);
      if (box.dataset.choix === k && box.innerHTML) return;
      box.dataset.choix = k;
      box.innerHTML = `<div class="result"><div class="verdict">Dés à choisir</div><div class="calc">${esc(j.nom)} · ${esc(j.nom_test || "")} ${esc(j.nom_carac)}</div>${vueChoix(j.jet, !virtuel(cj), "test")}</div>`;
      poserRelances(box, jetDe(j.jet.jet));
      return;
    }
    delete box.dataset.choix;
    const calc = x => x.calcul || x.nom_test ? x.calcul ? `${x.nom_test ? x.nom_test + ", " : ""}${x.nom_carac} : ${x.calcul}` : `${x.nom_test}, ${x.nom_carac} ${x.mod} : d${x.de} ${x.nat}${x.des.length > 1 ? ` [${x.des.join(", ")}]` : ""}${x.jet.modificateur ? ` ${signe(x.jet.modificateur)}` : ""} = ${x.total}${x.palier ? ` · ${x.palier}` : ""}` : `d${x.de} ${x.nat}${x.des.length > 1 ? ` [${x.des.join(", ")}]` : ""} ${x.sans_mod ? `(${x.nom_carac || x.carac} ${x.mod})` : `${signe(x.mod)} ${x.nom_carac || x.carac}`}${x.divers ? " " + signe(x.divers) : ""}${x.jet?.ajout ? ` ${signe(x.jet.ajout)} (${(x.depenses || []).join(", ")})` : ""} = ${x.total}${x.palier ? ` · ${x.palier}` : ""}${x.variantes?.length ? ` · ${x.variantes.join(", ")}` : ""}${x.annulees?.length ? ` · s'annulent : ${x.annulees.join(" et ")}` : ""}`;
    let h = `<div class="result ${r.reussi ? "hit" : "miss"}"><div class="verdict">${j.nom_test && j.palier && !r.opposant ? esc(j.palier) : r.reussi ? "Test réussi" : "Test raté"}${j.critique === "reussite" ? " (critique)" : j.critique === "echec" ? " (échec critique)" : ""}</div>
      ${desSortis(j.jet?.des)}<div class="calc">${esc(j.nom)} · ${esc(calc(j))}</div>
      ${r.opposant ? `${desSortis(r.opposant.jet?.des)}<div class="calc">${esc(r.opposant.nom)} · ${esc(calc(r.opposant))}</div>` : ""}
      <div class="hint">${esc(r.explication)}${r.etat_applique ? ` ${esc(j.nom)} est ${esc(r.etat_echec.toLowerCase())}${r.duree ? ` (${r.duree} round${r.duree > 1 ? "s" : ""})` : ""}.` : ""}</div>`;
    if (!st.termine) h += depenses(r.permises, j.jet, "depenseTest", cj, !!r.opposant) + suites(r, "test");
    h += `<div><button class="ghost icon" data-a="fermerTest">Fermer</button></div>`;
    patch(box, h + `</div>`);
  }

  /* --- sauvegardes et pertes --- */
  const demandeChoisie = () => { const [g, ...k] = ($e("#dQuoi")?.value || "").split(":"), cle = k.join(":"); return { perte: g === "p", ...((g === "p" ? V.pertes : V.sauvegardes).find(x => x.cle === cle) || {}) }; };
  // la créature dont on reprend les montants : la première qui en a pour cette perte
  // ce qu'il a de la ressource d'une perte (la vie n'est pas rangée avec les autres) ; null : il n'en a pas
  const jaugeDe = (c, r) => { const j = r?.cle === V.vie.cle ? { actuel: c.pv, max: c.pvMax } : c.ressources?.[r?.cle]; return j?.max > 0 ? j : null; };
  const sources = cle => st.ordre.map(i => st.cbts[i]).filter(c => propre(c.pertes, cle));
  function rendreDemande() {
    if (!DEMANDES.length || !st) return;
    const d = demandeChoisie(), tous = st.ordre.map(i => st.cbts[i]), box = $e("#dForm"), jet = jetDe(d.jet);
    // le formulaire se refait quand la demande ou les combattants changent
    const cle = JSON.stringify([d.perte, d.cle, tous.map(c => [c.id, c.nom, virtuel(c), d.perte && !jaugeDe(c, d.ressource)]), sources(d.cle).map(c => c.id)]);
    if (box.dataset.cle !== cle) {
      const quoi = JSON.stringify([d.perte, d.cle]), meme = box.dataset.quoi === quoi, garde = meme ? lireMontants(box) : null;
      // un combattant entre ou sort : ce qui est déjà saisi reste
      const saisi = meme ? { ids: $$("input[id]", box).map(i => [i.id, i.type === "checkbox" ? i.checked : i.value]), des: $$("[data-de]", box).map(i => [i.dataset.de, i.value]), v: variantesCochees(box) } : null;
      box.dataset.cle = cle; box.dataset.quoi = quoi;
      const src = d.perte ? sources(d.cle) : [];
      box.innerHTML = `<div class="demande-qui">${tous.map(c => {
          const j = d.perte ? jaugeDe(c, d.ressource) : null, sans = d.perte && !j, v = variantesDe(c, d.jet).map(k => jet?.variantes?.find(x => x.cle === k)?.nom || k);
          return `<div class="demande-un"><label class="case" title="${sans ? `N'a pas de ${esc(d.ressource?.nom || "")}` : ""}"><input type="checkbox" data-qui="${esc(c.id)}"${ui.dCibles.has(c.id) && !sans ? " checked" : ""}${sans ? " disabled" : ""}> ${esc(c.nom)}${j ? ` <span class="hint">${j.actuel}/${j.max}</span>` : ""}${v.length ? ` <span class="hint" title="Donné par ses états">· ${esc(v.join(", "))}</span>` : ""}</label>${virtuel(c) || sans ? "" : `<input data-de="${esc(c.id)}" type="number" min="1" inputmode="numeric" aria-label="Dé de ${esc(c.nom)}">`}</div>`;
        }).join("")}</div>
        <div class="row">${d.perte ? "" : `<label class="s">Difficulté<input type="number" id="dDiff" value="10" inputmode="numeric"></label>`}<label class="s">Bonus divers<input type="number" id="dDiv" value="0"></label></div>
        ${jet?.variantes?.length ? `<div class="options-jet"><label class="variante"><input type="checkbox" id="dEtats" checked> Ce que donnent les états de chacun</label>${casesVariantes(jet)}</div>` : ""}
        ${d.perte ? `${src.length ? `<label>Montants de<select id="dSource"><option value="">À saisir</option>${src.map((c, i) => `<option value="${esc(c.id)}"${!garde && !i ? " selected" : ""}>${esc(c.nom)}</option>`).join("")}</select></label>` : ""}<div id="dMontants">${champsMontants(d, garde || (src[0] && propre(src[0].pertes, d.cle)) || {})}</div>` : ""}
        <p class="hint">${jet?.variantes?.length ? "Une variante cochée vaut pour tous et remplace ce que donnent les états. " : ""}${d.perte ? `Le jet retire du ${esc(d.ressource?.nom || "")} à chacun, jamais sous 0 ; « Annuler » le rend.` : "Un jet par combattant coché."}</p>`;
      if (saisi) {
        for (const [i, v] of saisi.ids) { const x = $("#" + i, box); if (x) x[x.type === "checkbox" ? "checked" : "value"] = v; }
        for (const [id, v] of saisi.des) { const x = $$("[data-de]", box).find(y => y.dataset.de === id); if (x) x.value = v; }
        $$("[data-variantes] input", box).forEach(i => { i.checked = saisi.v.includes(i.value); });
      }
    }
    direDes();
    $e("#bDemande").disabled = st.termine;
    const s = st.serie, res = $e("#dRes");
    res.innerHTML = !s ? "" : `<div class="result demande-res"><div class="verdict">${esc(s.nom)}${s.genre === "sauvegarde" ? ` <small>· difficulté ${s.difficulte}</small>` : ""}</div>
      ${s.lignes.map(l => `<div class="demande-ligne ${l.reussi ? "hit" : "miss"}"><b>${esc(l.nom)}</b> : ${esc(l.palier)}${s.genre === "perte" ? (l.perdu ? `, perd <b>${l.perdu}</b> ${esc(s.ressource)} (reste ${l.reste})` : ", rien de perdu") : ""}
        <div class="calc">${esc(l.calc)}${l.variantes?.length && !l.calc.includes(", avec ") ? ` · ${esc(l.variantes.join(", "))}` : ""}${l.annulees?.length ? ` · s'annulent : ${esc(l.annulees.join(" et "))}` : ""}${l.perdu && l.detail ? ` · ${esc(l.montant)} : ${esc(l.detail)}` : ""}</div>
        ${st.termine ? "" : depenses(l.permises, l.jet, "depenseSerie", st.cbts[l.id])}</div>`).join("")}
      <div><button class="ghost icon" data-a="fermerTest">Fermer</button></div></div>`;
  }
  function direDes() {
    const d = demandeChoisie(), box = $e("#dForm"), jet = jetDe(d.jet), choix = variantesCochees(box);
    direAnnulees(box, jet);
    $$("[data-de]", box).forEach(i => champDes(i, jet, !$e("#dEtats")?.checked ? choix : variantesDe(st.cbts[i.dataset.de], d.jet), facesMax(st.cbts[i.dataset.de], d.jet, 1000)));
  }
  function demander() {
    const d = demandeChoisie(), box = $e("#dForm"), cibles = $$("[data-qui]:checked", box).map(i => i.dataset.qui), saisies = {}, choix = variantesCochees(box);
    if (!cibles.length) { toast("Cochez au moins un combattant."); return; }
    for (const id of cibles) {
      const i = $$("[data-de]", box).find(x => x.dataset.de === id);
      if (!i) continue;
      const l = saisirDes(i, ` par ${st.cbts[id].nom}`);
      if (!l) return;
      saisies[id] = l;
    }
    lancerJet({ type: d.perte ? "perte" : "sauvegarde", cle: d.cle, cibles, saisies, divers: +$e("#dDiv").value || 0,
      ...($e("#dEtats") && !$e("#dEtats").checked ? { variantes: choix } : {}), ...(d.perte ? { montants: lireMontants(box) } : { difficulte: +$e("#dDiff").value || 0 }) }, () => $$("[data-de]", box).forEach(i => { i.value = ""; }));
  }

  // Journal complet dans sa fenêtre ; à côté, sur un grand écran, les dernières lignes seulement.
  function rendreJournal() {
    const L = st.log;
    if (!L.length) { $e("#log").innerHTML = $e("#logApercu").innerHTML = `<p class="empty">Les attaques, dégâts et états apparaîtront ici.</p>`; return; }
    let h = "", r = null;
    for (let i = L.length - 1; i >= 0; i--) {
      const e = L[i];
      if (e.r !== r) { h += `<div class="logr">Round ${e.r}</div>`; r = e.r; }
      h += `<div class="loge ${e.k}">${md(e.t)}</div>`;
    }
    $e("#log").innerHTML = h;
    $e("#logApercu").innerHTML = L.slice(-14).reverse().map(e => `<div class="loge ${e.k}">${md(e.t)}</div>`).join("");
  }

  /* --- ce que la table voit (afficheur, page des joueurs) --- */
  // Badge d'un combattant caché (un clic le révèle) et nom d'affichage, sur sa ligne.
  function vuTable(c, id) {
    return (c.cache ? `<button class="tag cache" data-a="reveler" data-id="${id}" title="Caché aux joueurs : touchez pour le révéler">🙈 Caché</button>` : "")
      + (c.alias ? `<span class="tag alias" title="Nom vu par la table">« ${esc(c.alias)} »</span>` : "");
  }
  // Options de la fenêtre d'ajout ; le nom d'affichage ne sert qu'une fois.
  function pourLaTable() {
    const alias = $e("#adAlias").value.trim();
    $e("#adAlias").value = "";
    return { cache: $e("#adCache").checked, ...(alias ? { alias } : {}) };
  }

  /* --- panneau d'ajout --- */
  function rendreAjout() {
    $$("#addSeg button", el).forEach(b => b.setAttribute("aria-pressed", b.dataset.t === ui.addTab));
    const body = $e("#addBody");
    if (ui.addTab === "monstre") {
      body.innerHTML = `<div class="row"><input type="search" id="adQ" placeholder="Rechercher dans le bestiaire…" aria-label="Rechercher un monstre" style="flex:1">
          <label class="s">Qté<input type="number" id="adN" min="1" max="30" value="1"></label>
          <label class="s">Camp<select id="adC"><option value="ennemi">Ennemi</option><option value="allie">Allié</option></select></label></div>
        <div class="picker" id="adList"></div>`;
      const liste = () => {
        const q = $e("#adQ").value.trim().toLowerCase();
        const l = monstres.filter(m => !q || [m.nom, m.categorie, ...(m.tags || [])].join(" ").toLowerCase().includes(q)).sort((a, b) => a.nc - b.nc || a.nom.localeCompare(b.nom, "fr"));
        if (!monstres.length) { $e("#adList").innerHTML = `<p class="empty">Le bestiaire de cet univers est vide.</p>`; return; }
        $e("#adList").innerHTML = l.slice(0, 50).map(m => `<div class="pick"><span>${esc(m.nom)} <span class="hint num">NC ${m.nc} · ${profilMonstre(m).map(([n, v]) => `${esc(n)} ${esc(v)}`).join(" · ")}</span></span><button class="icon" data-addm="${m.id}">Ajouter</button></div>`).join("") || `<p class="empty">Aucun monstre trouvé.</p>`;
      };
      $e("#adQ").oninput = liste; liste();
    } else if (ui.addTab === "pj") {
      const presents = k => new Set(Object.values(st?.cbts || {}).filter(c => c.ref?.kind === k).map(c => c.ref.id));
      const ici = presents("pj"), la = presents("pnj");
      const l = pjs.filter(p => !ici.has(p.id)), n = pnjs.filter(p => !la.has(p.id));
      const q0 = $e("#adPnj")?.value || "";
      body.innerHTML = (l.length ? `<div class="picker">${l.map(p => `<div class="pick"><span>${esc(p.nom)} <span class="hint">PJ${p.carte?.statut && p.carte.statut !== "actif" ? " · " + esc(p.carte.statut) : ""}</span></span><button class="icon" data-addp="${p.id}">Ajouter</button></div>`).join("")}</div>`
        : `<p class="empty">Tous les PJ sont déjà dans le combat.</p>`)
        + `<p class="hint">Un PJ entre avec sa feuille de personnage. Un PNJ du monde entre avec son profil de combat et garde son nom.</p>
        <div class="row"><input type="search" id="adPnj" placeholder="Chercher un PNJ…" aria-label="Chercher un PNJ" style="flex:1">
          <label class="s">Camp<select id="adPnjC"><option value="ennemi">Ennemi</option><option value="allie">Allié</option></select></label></div>
        <div class="picker" id="adPnjList"></div>`;
      const listePnj = () => {
        const q = $e("#adPnj").value.trim().toLowerCase();
        $e("#adPnjList").innerHTML = !q ? "" : n.filter(p => p.nom.toLowerCase().includes(q)).slice(0, 20).map(p => `<div class="pick"><span>${esc(p.nom)} <span class="hint">PNJ</span></span><button class="icon" data-addn="${p.id}">Ajouter</button></div>`).join("") || `<p class="empty">Aucun PNJ de ce nom.</p>`;
      };
      $e("#adPnj").value = q0; $e("#adPnj").oninput = listePnj; listePnj();
    } else {
      const libresAjout = V.valeurs.filter(v => !caracs.has(v.cle));
      body.innerHTML = `<div class="formgrid">
          <label class="w2">Nom<input id="lNom" placeholder="Garde de la ville"></label>
          <label>Camp<select id="lCamp"><option value="ennemi">Ennemi</option><option value="allie">Allié</option><option value="pj">PJ</option></select></label>
          <label>Qté<input id="lQte" type="number" min="1" max="30" value="1"></label>
          ${libresAjout.map(v => `<label>${esc(v.nom)}<input data-valeur="${esc(v.cle)}" type="number" value="${v.cle === V.initiative ? 10 : v.cle === V.attaques[0]?.valeur ? 12 : 0}"></label>`).join("")}
          <label>${esc(PV)}<input id="lPv" type="number" min="1" value="8"></label>
          <label>Bonus att.<input id="lAtt" type="number" value="2"></label>
          ${V.attaques.length > 1 ? `<label>Type<select id="lType">${V.attaques.map(a => `<option value="${esc(a.cle)}">${esc(a.nom)}</option>`).join("")}</select></label>` : ""}
          <label class="w2">Dégâts<input id="lDm" value="1d6"></label>
        </div><div><button class="primary" id="lGo">Ajouter</button></div>`;
      $e("#lGo").onclick = () => {
        const nom = $e("#lNom").value.trim();
        if (!nom) { toast("Donnez un nom au combattant.", true); return; }
        send({ type: "ajouter", camp: $e("#lCamp").value, qte: +$e("#lQte").value || 1, ...pourLaTable(), fiche: {
          nom, valeurs: Object.fromEntries($$("[data-valeur]", body).map(i => [i.dataset.valeur, +i.value || 0])), pv: Math.max(1, +$e("#lPv").value || 1),
          attaques: [{ nom: "Attaque", type: $e("#lType")?.value || V.attaques[0]?.cle || "", bonus: +$e("#lAtt").value || 0, dm: $e("#lDm").value.trim() }] } });
        $e("#lNom").value = "";
      };
    }
  }

  /* --- édition d'un combattant --- */
  function editer(id) {
    const c = st.cbts[id]; if (!c) return;
    const f = $e("#dlgForm"), valeurs = V.valeurs.filter(v => !caracs.has(v.cle));
    const VIDE = 'value="" placeholder="à saisir" data-manque'; // laissé vide, il reste à saisir
    f.innerHTML = `<h2>Modifier ${esc(c.nom)}</h2>
      <div class="formgrid">
        <label class="w2">Nom<input name="nom" value="${esc(c.nom)}"></label>
        <label>Camp<select name="camp">${Object.entries(CAMP).map(([k, v]) => `<option value="${k}"${c.camp === k ? " selected" : ""}>${v}</option>`).join("")}</select></label>
        ${valeurs.map(v => `<label>${esc(v.nom)}<input data-valeur="${esc(v.cle)}" type="number" ${inconnue(c, v.cle) ? VIDE : `value="${valeur(c, v.cle)}"`}></label>`).join("")}
        <label>${esc(PV)}<input name="pv" type="number" min="0" value="${c.pv}"></label>
        <label>${esc(PV)} max<input name="pvMax" type="number" min="1" value="${c.pvMax}"></label>
        ${CRIT ? `<label>Critique sur<input name="crit" type="number" min="0" max="${DE}" value="${c.crit || ""}" placeholder="${DE}"></label>` : ""}
        ${V.ressources.map(r => { const vide = inconnue(c, `ressource.${r.cle}.max`), x = c.ressources?.[r.cle] || { actuel: 0, max: 0 }; return `<label>${esc(r.nom)}<input data-actuel="${esc(r.cle)}" type="number" min="0" ${vide ? VIDE : `value="${x.actuel}"`}></label>
        <label>${esc(r.nom)} max<input data-max="${esc(r.cle)}" type="number" min="0" ${vide ? VIDE : `value="${x.max}"`}></label>`; }).join("")}
        <label class="w2">Nom vu par la table<input name="alias" value="${esc(c.alias || "")}" placeholder="${esc(c.nom)}"></label>
      </div>
      <div class="row">
        <label class="case"><input type="checkbox" name="cache"${c.cache ? " checked" : ""}> Caché aux joueurs</label>
        <label class="case"><input type="checkbox" name="sbire"${c.sbire ? " checked" : ""}> Disparaît en tombant <span class="hint">(sbire, invocation)</span></label>
      </div>
      <label>Capacités<textarea name="capacites" rows="3">${esc(c.capacites)}</textarea></label>
      <p class="hint">Les modifications ne concernent que ce combat, pas la fiche du monstre ni la feuille du personnage (sauf la vie et les ressources d'un PJ, reportées sur sa feuille).</p>
      <div class="actions-bar"><button value="ok" class="primary">Enregistrer</button><button value="annuler" formnovalidate>Fermer</button><span class="sp"></span><button type="button" class="danger" id="dDel">Retirer du combat</button></div>`;
    armer($("#dDel", f), "Confirmer le retrait", () => { send({ type: "retirer", id }); $e("#dlg").close(); });
    const dlg = $e("#dlg");
    dlg.onclose = () => {
      if (dlg.returnValue !== "ok") return;
      const g = n => f.elements[n].value;
      const dit = i => !("manque" in i.dataset) || i.value.trim() !== ""; // ce qui manque ne devient jamais 0
      const max = i => $(`[data-max="${CSS.escape(i.dataset.actuel)}"]`, f);
      send({ type: "modifier", id, champs: { nom: g("nom").trim() || c.nom, camp: g("camp"),
        valeurs: Object.fromEntries($$("[data-valeur]", f).filter(dit).map(i => [i.dataset.valeur, +i.value || 0])),
        ressources: Object.fromEntries($$("[data-actuel]", f).filter(i => dit(max(i))).map(i => [i.dataset.actuel, { actuel: +(dit(i) ? i : max(i)).value || 0, max: +max(i).value || 0 }])),
        pv: +g("pv"), pvMax: +g("pvMax"), crit: CRIT ? +g("crit") || 0 : c.crit || 0, capacites: g("capacites"),
        alias: g("alias").trim(), cache: f.elements.cache.checked, sbire: f.elements.sbire.checked } });
    };
    dlg.returnValue = "";
    dlg.showModal();
  }

  function journalMarkdown() {
    let out = `## ${st.nom}\n`, r = null;
    for (const e of st.log) {
      if (e.r !== r) { out += `\n### Round ${e.r}\n`; r = e.r; }
      out += e.k === "turn" ? `*${e.t.replace(/\*\*/g, "")}*\n` : `- ${e.t}\n`;
    }
    return out;
  }

  /* --- événements --- */
  el.addEventListener("click", e => {
    const b = e.target.closest("[data-a]"); if (!b || !st) return;
    const id = b.dataset.id, a = b.dataset.a;
    if (a === "dmg" || a === "heal") {
      const q = b.closest("[data-pv]").querySelector(".q"), v = +q.value;
      if (!v || v < 0) { q.focus(); toast("Tapez d'abord le nombre de PV dans la case, puis − ou +."); return; }
      send({ type: "pv", id, valeur: v, sens: a === "dmg" ? "degats" : "soins" });
      q.value = "";
    } else if (a === "resMoins" || a === "resPlus") {
      const q = b.closest("[data-pm]").querySelector(".q"), v = +q.value;
      if (!v || v < 0) { q.focus(); toast("Tapez d'abord le nombre dans la case, puis − ou +."); return; }
      send({ type: "ressource", cle: b.dataset.res, id, valeur: v, sens: a === "resMoins" ? "depense" : "gain" });
      q.value = "";
    } else if (a === "usage") send({ type: "usage", id, cle: b.dataset.cap, valeur: b.dataset.u !== "1" });
    else if (a === "capa") ouvrirCapa(id, b.dataset.cle);
    else if (a === "sansCapa") { ui.capa = null; if (ui.atk === AUCUNE) { ui.atk = 0; ui.dmAuto = true; } rendreSelects(); rendreCapaAtk(); rendreVs(); }
    else if (a === "usageLibre") {
      const q = $e("#ficheCap");
      if (!q.value.trim()) { q.focus(); toast("Nommez la capacité utilisée."); return; }
      send({ type: "usage", id, cle: q.value.trim(), valeur: true });
      q.value = "";
    } else if (a === "up" || a === "down") send({ type: "deplacer", id, sens: a === "up" ? "haut" : "bas" });
    else if (a === "edit") { fermerFenetres(); editer(id); }
    else if (a === "reveler" || a === "cacher") send({ type: "modifier", id, champs: { cache: a === "cacher" } });
    else if (a === "fiche") { ouvrir("fCbt"); ui.fiche = id; rendreFiche(); }
    else if (a === "etatPour") { ouvrir("fEtat"); $e("#eWho").value = id; }
    else if (a === "viser") { fermerFenetres(); ui.tgt = id; ui.tgtAuto = false; ui.resFerme = st.resultat?.evt || 0; if (st.zone && !Z.enAttente()) ui.zFerme = signature(st.zone); if (ui.att === id) ui.att = cur()?.id;
      const zone = zoneAttaque(st.cbts[ui.att]); if (zone && ui.zSel.size < maxZone(zone)) ui.zSel.add(id); rendreSelects(); rendreVs(); rendreResultat(); setPane("action"); toast(`Cible : ${st.cbts[id].nom}`); }
    else if (a === "rmEtat") send({ type: "retirer_etat", id, etat: b.dataset.e });
    else if (a === "effetPour") poserEffet(id);
    else if (a === "jetRec") {
      const q = $e("#jr-" + b.dataset.n);
      if (q.value === "") { q.focus(); toast("Saisissez le jet."); return; }
      send({ type: "jet_recurrent", cle: b.dataset.n, valeur: Math.trunc(+q.value) });
    }
    else if (a === "rmEffet") arreterEffet(id, +b.dataset.n);
    else if (a === "applyDm") send({ type: "appliquer_dm", valeur: +$e("#rDm").value || 0 });
    else if (a === "applyDes") appliquerDes();
    else if (a === "nouvelleAttaque") { ui.resFerme = st.resultat?.evt || 0; rendreResultat(); (virtuel(st.cbts[ui.att]) ? $e("#bAtk") : $e("#aNat")).focus(); }
    else if (a === "skipDm") send({ type: "ignorer_dm" });
    // refusé pour une cible dont les dés comptent autrement : sa saisie s'ouvre, les autres restent
    else if (a === "zAppliquer") { const corps = Z.appliquer($e("#result")); if (corps) send(corps, m => { if (st.zone && Z.reclamer(m)) rendreResultat(); }); }
    else if (a === "zDep" || a === "zDepCible" || a === "zDepSauv") { const corps = Z.depense($e("#result"), a, b.dataset.cle, a === "zDep" ? "" : id); if (corps) send(corps); }
    else if (a === "zFermer") { ui.zFerme = signature(st.zone); ui.zSel.clear(); rendreResultat(); rendreVs(); }
    else if (a === "depense") send({ type: "depense", cle: b.dataset.cle, montant: lireMontant(b) });
    else if (a === "encaisser") encaisser(b);
    else if (a === "passer") send({ type: "encaisser", id, cle: "passer" });
    else if (a === "depenseEnc") send({ type: "depense", cle: b.dataset.cle, sur: "encaissement", id, montant: lireMontant(b) });
    else if (a === "initiative") send({ type: "initiative", id });
    else if (a === "depenseTest") send({ type: "depense", cle: b.dataset.cle, sur: "test", montant: lireMontant(b) });
    else if (a === "garder") { const z = b.closest(".result"); send({ type: "choisir", sur: b.dataset.sur, garde: lireChoix(z), des: lireRelances(z) }); }
    else if (a === "effets") send({ type: "effets", sur: b.dataset.sur });
    else if (a === "table") tirer(b.dataset.cle, id, b.dataset.att);
    else if (a === "tableAppliquer") { const i = $e("#tirageDm"); if (i && i.value === "") { i.focus(); toast("Saisissez le total des dés de dégâts."); return; } send({ type: "table_appliquer", ...(i ? { valeur: Math.trunc(+i.value) } : {}) }); }
    else if (a === "tableFermer") send({ type: "table_fermer" });
    else if (a === "depenseSerie") send({ type: "depense", cle: b.dataset.cle, sur: "sauvegarde", id });
    else if (a === "demander") { ui.dCibles = new Set([id]); $e("#dForm").dataset.cle = ""; ouvrir("fDemande"); }
    else if (a === "fermerTest") send({ type: "fermer_test" });
    else if (a === "tester") { ui.tWho = id; ouvrir("fTest"); rendreTest(); }
    else if (a === "defense") send({ type: "defense", etat: b.dataset.e });
    else if (a === "finTerminer") { $e("#dlgFin").close(); send({ type: "terminer" }); }
    else if (a === "finContinuer") { $e("#dlgFin").close(); send({ type: "continuer" }); }
    else if (a === "finFermer") $e("#dlgFin").close();
    else if (a === "verserButin") {
      b.disabled = true;
      api("POST", `/api/entites/${st.rencontre_id}/verser-butin`, { seance: st.seance || 0 })
        .then(() => { toast("Butin versé au pot commun de la campagne."); peindreButin(); })
        .catch(err => { toast(err.message, true); b.disabled = false; });
    }
    else if (a === "voirRecap") ouvrirFin("final");
    else if (a === "copierRecap") copier(recapMarkdown(st.recap)).then(ok => toast(ok ? "Récap copié en Markdown : collez-le dans une note Obsidian." : "Copie impossible depuis ce navigateur."));
  });
  el.addEventListener("click", e => {
    const b = e.target.closest("button[data-act]");
    if (b && !b.disabled) send({ type: "action_utilisee", cle: b.dataset.act, valeur: true });
  });
  const tirer = (cle, id, att, plus = {}) => send({ type: "table", cle, id, att, mode: virtuel(st.cbts[att || id]) ? "auto" : "reel", ...plus });
  if (TABLES.length) $e("#bTirer").onclick = () => {
    const n = $e("#bTableNat").value;
    tirer($e("#bTable").value, $e("#bTableQui").value, $e("#bTablePar").value, { divers: Math.trunc(+$e("#bTableDiv").value || 0), ...(n === "" ? {} : { nat: Math.trunc(+n) }) })
      .then(ok => { if (ok) { $e("#bTableNat").value = ""; fermerFenetres(); } });
  };
  $e("#reserves").addEventListener("click", async e => {
    const b = e.target.closest("button");
    if (!b) return;
    try { rendreReserves((await api("POST", "/api/reserves", corpsReserve(b))).reserves); } catch (err) { toast(err.message, true); }
  });
  // fenêtres secondaires : un bouton les ouvre, ✕, Échap ou un clic à côté les ferment
  el.addEventListener("click", e => {
    const o = e.target.closest("[data-ouvre]");
    if (o) { ouvrir(o.dataset.ouvre); return; }
    if (e.target.closest("[data-fermer]") || e.target.classList.contains("fen")) fermerFenetres();
  });
  $$("#optDes input", el).forEach(i => { i.checked = i.value === ui.des; });
  $e("#optDes").onchange = e => {
    ui.des = e.target.value;
    try { localStorage.setItem(CLE_DES, ui.des); } catch { /* stockage indisponible */ }
    if (st) { rendreSelects(); rendreVs(); rendreTest(); }
  };
  $e("#addBody").addEventListener("click", e => {
    const m = e.target.closest("[data-addm]"), p = e.target.closest("[data-addp]"), n = e.target.closest("[data-addn]");
    if (m) send({ type: "ajouter", kind: "monstre", ref_id: +m.dataset.addm, qte: +$e("#adN").value || 1, camp: $e("#adC").value, ...pourLaTable() });
    if (p) send({ type: "ajouter", kind: "pj", ref_id: +p.dataset.addp, camp: "pj", ...pourLaTable() });
    if (n) send({ type: "ajouter", kind: "pnj", ref_id: +n.dataset.addn, camp: $e("#adPnjC").value, ...pourLaTable() });
  });
  $e("#addSeg").onclick = e => { const b = e.target.closest("button"); if (b) { ui.addTab = b.dataset.t; rendreAjout(); } };

  Z.ecouter(el);
  $e("#aZone").addEventListener("keydown", e => { if (e.key === "Enter" && e.target.matches("input[type=text],input[type=number]")) { e.preventDefault(); attaquer(); } });
  $e("#aAtt").onchange = e => {
    ui.zSel.clear(); ui.zDef.clear();
    ui.att = e.target.value; ui.atk = 0; ui.dmAuto = true; ui.actAuto = true; ui.capa = null; rendreCapaAtk();
    const A = st.cbts[ui.att], t = A && st.cbts[A.cible];
    ui.tgt = t && t.pv > 0 && t.id !== A.id ? t.id : null; ui.tgtAuto = !ui.tgt;
    rendreSelects(); rendreVs();
  };
  $e("#aTgt").onchange = e => { ui.tgt = e.target.value; ui.tgtAuto = false; rendreVs(); };
  $e("#aAct").onchange = e => { ui.act = e.target.value; ui.actAuto = false; rendreSelects(); };
  $e("#aAtk").onchange = e => { ui.dmAuto = ui.atk !== AUCUNE || !$e("#aDm").value; ui.atk = +e.target.value; rendreSelects(); rendreCapaAtk(); rendreVs(); };
  $e("#aDiv").oninput = rendreVs;
  $e("#aDm").oninput = () => rendreDegats(st?.cbts[ui.att]);
  const attaquer = () => {
    if (ui.atk === AUCUNE) { $e("#aAtk").focus(); toast("Choisissez l'attaque de cette capacité."); return; }
    const A = st?.cbts[ui.att], T = st?.cbts[ui.tgt], zone = zoneAttaque(A);
    if (!A || (!T && !zone)) return;
    const reel = !virtuel(A), commun = !zone || zone.jet === "commun", des = reel && commun ? saisirDes($e("#aNat"), "") : null;
    if (reel && commun && !des) return;
    // la défense de la cible : absente quand le pack n'en prévoit pas
    const att = $e("#aOpt .opt-att"), def = $e("#aOpt .opt-def"), choix = def ? $e("#aDef").value : undefined, opp = {};
    if (def) {
      opp.defense = choix;
      if (choix && !virtuel(T)) { opp.des_opp = saisirDes($e("#aNatOpp"), ` par ${T.nom}`); if (!opp.des_opp) return; } else opp.opp_auto = true;
      if (choix) { opp.divers_opp = +$e("#aDivOpp").value || 0; if ($e("#aOpt").dataset.varD) opp.variantes_opp = variantesCochees(def); }
    }
    if (att && $e("#aOpt").dataset.varA) opp.variantes = variantesCochees(att);
    let vise = { cible: ui.tgt };
    if (zone) {
      vise = Z.lire($e("#aZone"));
      if (!vise) return;
      const x = ui.capa && A.actives?.find(y => y.cle === ui.capa)?.action;
      if (x?.etat) vise.etat = x.etat; // posé à l'application
    }
    ui.resFerme = 0; ui.zFerme = null;
    lancerJet({ type: "attaque", att: ui.att, ...vise, attaque: ui.atk, mode: reel ? "reel" : "auto", ...(des ? { des } : {}), ...opp,
      parametres: lireParametres($e("#aOpt")), divers: +$e("#aDiv").value || 0, dm: $e("#aDm").value.trim(), act: ui.act, cout: lireCouts($e("#aCouts")), capacite: ui.capa || "" }, () => {
      $e("#aNat").value = ""; poserCouts({}); ui.zSel.clear(); ui.zDef.clear(); $e("#aZone").innerHTML = ""; oublierOptions();
      if (ui.capa) { ui.capa = null; $e("#aDiv").value = "0"; ui.dmAuto = true; rendreCapaAtk(); }
    });
  };
  // après un jet, les réglages repartent de ce que disent les états
  function oublierOptions() { const o = $e("#aOpt"); o.dataset.cle = ""; o.dataset.varA = o.dataset.varD = ""; rendreVs(); }
  $e("#aOpt").addEventListener("change", e => {
    const o = $e("#aOpt");
    if (e.target.closest("[data-variantes]")) o.dataset[e.target.closest(".opt-att") ? "varA" : "varD"] = "1";
    rendreVs();
  });
  $e("#aOpt").addEventListener("keydown", e => { if (e.key === "Enter" && e.target.id === "aNatOpp") { e.preventDefault(); attaquer(); } });
  if (DEMANDES.length) {
    $e("#dQuoi").onchange = rendreDemande;
    $e("#dForm").addEventListener("change", e => {
      const i = e.target;
      // les variantes choisies remplacent celles des états, et inversement
      if (i.closest("[data-variantes]") && i.checked) $e("#dEtats").checked = false;
      if (i.id === "dEtats" && i.checked) $$("[data-variantes] input", $e("#dForm")).forEach(x => { x.checked = false; });
      if (i.dataset.qui) ui.dCibles[i.checked ? "add" : "delete"](i.dataset.qui);
      if (i.id === "dSource") $e("#dMontants").innerHTML = champsMontants(demandeChoisie(), propre(st.cbts[i.value]?.pertes, demandeChoisie().cle) || {});
      direDes();
    });
    $e("#bDemande").onclick = demander;
  }
  $e("#bAtk").onclick = attaquer;
  $e("#aNat").addEventListener("keydown", e => { if (e.key === "Enter") { e.preventDefault(); attaquer(); } });
  $e("#eWhat").oninput = () => { $e("#eDesc").textContent = descEtat($e("#eWhat").value); };
  $e("#bEtat").onclick = () => {
    if (!$e("#eWhat").value.trim()) { $e("#eWhat").focus(); toast("Choisissez ou saisissez un état."); return; }
    send({ type: "etat", id: $e("#eWho").value, etat: $e("#eWhat").value.trim(), duree: +$e("#eDur").value || 0 });
    $e("#eDur").value = ""; $e("#eWhat").value = ""; $e("#eDesc").textContent = "";
  };

  $e("#tDiff").onclick = () => { ui.tMode = "diff"; rendreTest(); };
  $e("#tOpp").onclick = () => { ui.tMode = "opp"; rendreTest(); };
  $e("#tWho").onchange = e => { ui.tWho = e.target.value; rendreTest(); };
  $e("#tOppWho").onchange = e => { ui.tOpp = e.target.value; rendreTest(); };
  $e("#tCar").onchange = () => { if (!ui.tOppCarManuel) $e("#tOppCar").value = $e("#tCar").value; rendreTest(); };
  $e("#tOppCar").onchange = () => { ui.tOppCarManuel = true; };
  if (TESTS.length) { $e("#tPack").onclick = () => { ui.tMode = "pack"; rendreTest(); }; $e("#tContre").onchange = () => rendreTest(); }
  $e("#bTest").onclick = () => {
    if (ui.tMode === "pack") { testerPack(); return; }
    const opp = ui.tMode === "opp";
    // dés réels : sans le dé saisi, le moteur lancerait un dé virtuel
    const reel = !virtuel(st.cbts[$e("#tWho").value]), reelOpp = opp && !virtuel(st.cbts[$e("#tOppWho").value]);
    const des = reel ? saisirDes($e("#tNat"), "") : null;
    if (reel && !des) return;
    const desOpp = reelOpp ? saisirDes($e("#tNatOpp"), " par l'opposant") : null;
    if (reelOpp && !desOpp) return;
    const boxV = $e("#tVar"), vA = $(".opt-att", boxV), vO = $(".opt-def", boxV);
    lancerJet({ type: "test", id: $e("#tWho").value, carac: $e("#tCar").value, difficulte: +$e("#tDiffV").value || 0,
      opposant: opp ? $e("#tOppWho").value : "", carac_opp: $e("#tOppCar").value,
      ...(des ? { des } : {}), ...(desOpp ? { des_opp: desOpp } : {}),
      ...(vA && boxV.dataset.varA ? { variantes: variantesCochees(vA) } : {}), ...(vO && boxV.dataset.varD ? { variantes_opp: variantesCochees(vO) } : {}),
      etat_echec: $e("#tEtat").value.trim(), duree: +$e("#tDuree").value || 0 }, () => {
      $e("#tNat").value = ""; $e("#tNatOpp").value = "";
      boxV.dataset.cle = boxV.dataset.varA = boxV.dataset.varD = "";
      rendreTest();
    });
  };
  $e("#tVar").onchange = e => { $e("#tVar").dataset[e.target.closest(".opt-att") ? "varA" : "varD"] = "1"; rendreTest(); };
  $e("#bNext").onclick = () => send({ type: "suivant" });
  $e("#bAff").onclick = () => ouvrirAfficheur(cid);
  annoncerAfficheur(cid);
  $e("#bPrev").onclick = () => send({ type: "precedent" });
  if (V.jet_initiative) {
    $e("#bInitTous").onclick = () => send({ type: "initiative" });
    $e("#initListe").onchange = e => { const i = e.target.closest("[data-ini]"); if (i && i.value !== "") send({ type: "initiative", id: i.dataset.ini, valeur: Math.trunc(+i.value) }); };
  }
  $e("#bSort").onclick = () => send({ type: "trier" });
  $e("#bUndo").onclick = () => send({ type: "annuler" });
  $e("#bEnd").onclick = () => send({ type: st?.termine ? "rouvrir" : "terminer" });
  $e("#bCopy").onclick = async () => { if (st) toast(await copier(journalMarkdown()) ? "Journal copié en Markdown." : "Copie impossible depuis ce navigateur.", false); };
  armer($e("#bClear"), "Confirmer", () => send({ type: "vider_journal" }));

  function setPane(p) {
    ui.pane = p;
    $e("#grid").dataset.pane = p;
    $$("#paneSeg button", el).forEach(b => b.setAttribute("aria-pressed", b.dataset.pane === p));
  }
  $e("#paneSeg").onclick = e => { const b = e.target.closest("button"); if (b) setPane(b.dataset.pane); };

  const clavier = e => {
    const ouverte = $$(".fen", el).some(f => !f.hidden);
    if (e.key === "Escape" && ouverte) { fermerFenetres(); return; }
    if (e.target.closest("input,select,textarea") || e.ctrlKey || e.metaKey || e.altKey || $e("#dlg").open || ouverte) return;
    if (e.key === "n" || e.key === "N") { e.preventDefault(); send({ type: "suivant" }); }
    else if (e.key === "z" || e.key === "Z") { e.preventDefault(); send({ type: "annuler" }); }
  };
  document.addEventListener("keydown", clavier);
  // la hauteur disponible change (fenêtre, onglet, rotation de la tablette) : on recompte les lignes
  let trame = 0;
  const mesure = new ResizeObserver(() => { cancelAnimationFrame(trame); trame = requestAnimationFrame(() => { if (st && !ferme) rendreOrdre(); }); });
  mesure.observe($e("#order"));

  try { [monstres, pjs, pnjs] = await Promise.all([api("GET", "/api/bestiaire"), api("GET", "/api/entites?type=pj"), api("GET", "/api/entites?type=pnj")]); }
  catch (e) { toast(e.message, true); }
  // les règles que la table applique elle-même : lues une fois, hors du rendu du combat ; sans elles, rien
  if (PACK.pack) api("GET", "/api/pack/a-la-main").then(({ regles }) => {
    if (ferme || !regles?.length) return;
    const d = document.createElement("details");
    d.className = "alm-combat";
    d.innerHTML = `<summary>À jouer à la main (${regles.length})</summary><div class="alm-corps"></div>`;
    listeALaMain($(".alm-corps", d), regles);
    $e("#grid").after(d);
  }, () => { /* le combat se passe de cette liste */ });
  if (V.reserves?.length) api("GET", "/api/reserves").then(r => rendreReserves(r.reserves), () => { /* hors ligne */ });
  connecter();

  return () => {
    ferme = true; clearInterval(timerPing); clearTimeout(timerReco); clearTimeout(timerRetour);
    document.removeEventListener("visibilitychange", reveil); window.removeEventListener("online", reconnecterVite); window.removeEventListener("focus", reveil);
    document.removeEventListener("keydown", clavier); try { ws?.close(); } catch { /* rien */ }
    mesure.disconnect(); cancelAnimationFrame(trame); };
}
