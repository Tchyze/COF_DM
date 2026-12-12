// Les propositions des joueurs (1.7.0) : un joueur propose d'utiliser un objet ou une capacité de
// son PJ ; la fenêtre s'ouvre chez le MJ, où qu'il soit dans l'application, avec le rappel, ce qui
// va se passer et le jet du joueur (qu'il peut corriger) : il valide ou refuse. Sur l'écran de
// combat (et l'écran du MJ, qui le contient), un bandeau l'annonce sans rien bloquer : la fenêtre
// ne s'ouvre que si le MJ la demande. Le serveur prévient en direct (WebSocket) ; la liste n'est
// relue de temps en temps qu'en secours : direct coupé, ou copie reliée (les joueurs proposent sur
// le serveur). Rien pour un compte qui ne fait que lire.
import { $, $$, esc, api, toast, dialogue, lien } from "./ui.js";
import { actif } from "./schema.js";
import { libelleJet, lignesAvertissements, trancheeAilleurs } from "./jets-choix.js";

const signe = n => (n >= 0 ? "+" : "−") + Math.abs(n);
const MODES = { cumuler: "Cumuler : les deux comptent", fort: "Le plus fort : garder la plus grande valeur", remplacer: "Remplacer : retirer l'autre effet" };
const cle = p => `${p.pj}:${p.id}`;
const plusTard = new Map(); // proposition → moment où la remontrer
let ouverte = null;
let enAttente = []; // les propositions à montrer, les plus anciennes d'abord
let relireListe = () => {}; // relit la liste (un signal reçu pendant que la fenêtre était ouverte)
let ouverteDOffice = false; // la fenêtre ouverte s'est ouverte d'elle-même
let replier = () => {}; // referme la fenêtre ouverte sans rien décider : elle revient en bandeau
let tour = 0; // relectures : seule la dernière partie compte
let envoi = false; // la décision du MJ part : sa réponse conclut, pas le direct

// sans fenêtre bloquante : l'écran de combat, et l'écran du MJ qui le contient
const ecranCombat = () => /^#\/(combat|table)(\/|$)/.test(location.hash);

export function initPropositions() {
  if (window.cofAcces?.lecture_seule) return;
  let direct = false, relie = false, attente = 1000;
  const relire = async () => {
    if (document.visibilityState !== "visible" || !actif("feuilles")) return;
    const n = ++tour;
    let l;
    try { l = (await api("GET", "/api/feuilles/propositions")).propositions || []; }
    catch { if (n === tour) afficher(); return; } // serveur injoignable (copie reliée) : la liste connue, et on réessaie plus tard
    if (n !== tour) return; // une relecture plus récente est partie : la sienne fait foi
    // la proposition à l'écran a été tranchée ailleurs (autre onglet, autre écran, API) : sa
    // fenêtre se ferme, et la suivante se montre
    if (trancheeAilleurs(ouverte, l, { cle, enCours: envoi })) {
      replier();
      toast("Cette proposition n'attend plus : tranchée ou retirée ailleurs.");
    }
    for (const [k, t] of plusTard) if (t < Date.now()) plusTard.delete(k);
    enAttente = l.filter(x => !plusTard.has(cle(x)));
    afficher();
  };
  relireListe = relire;
  const brancher = () => {
    if (!actif("feuilles")) return;
    const sock = new WebSocket(`${location.protocol === "https:" ? "wss" : "ws"}://${location.host}${lien("/api/feuilles/propositions/direct")}`);
    sock.onopen = () => { direct = true; attente = 1000; };
    sock.onmessage = ev => {
      let m;
      try { m = JSON.parse(ev.data); } catch { return; }
      if (m.type === "etat") { relie = !!m.relie; relire(); }
      else if (m.type === "propositions") relire();
    };
    sock.onclose = () => {
      direct = false;
      setTimeout(brancher, attente);
      attente = Math.min(attente * 2, 30000);
    };
  };
  brancher();
  // en secours seulement : sans direct, ou sur une copie reliée
  setInterval(() => { if (!direct || relie) relire(); }, 5000);
  // « Plus tard » écoulé : la proposition revient
  setInterval(() => { if (plusTard.size) relire(); }, 30000);
  document.addEventListener("visibilitychange", relire);
  window.addEventListener("hashchange", () => {
    // une fenêtre ouverte d'office se replie en bandeau sur l'écran de combat
    if (ouverte && ouverteDOffice && ecranCombat()) replier();
    afficher();
  });
}

// afficher : la fenêtre (hors combat), ou le bandeau (écran de combat)
function afficher() {
  if (ouverte) return;
  const p = enAttente[0];
  let b = $("#prop-bandeau");
  if (!p || !ecranCombat()) {
    if (b) b.remove();
    if (p) montrer(p, true);
    return;
  }
  if (!b) {
    b = document.createElement("div");
    b.id = "prop-bandeau";
    b.setAttribute("role", "status");
    document.body.append(b);
  }
  b.innerHTML = `<span>⏳ <b>${esc(p.pj_nom)}</b> propose « ${esc(p.nom)} »${enAttente.length > 1 ? ` <span class="hint">(+${enAttente.length - 1})</span>` : ""}</span>
    <button type="button" class="primary petit" data-p="voir">Voir</button><button type="button" class="ghost petit" data-p="tard">Plus tard</button>`;
  $("[data-p=voir]", b).onclick = () => { b.remove(); montrer(p); };
  $("[data-p=tard]", b).onclick = () => { plusTard.set(cle(p), Date.now() + 120000); enAttente.shift(); afficher(); };
}

// avertir sans bloquer (PV déjà au maximum, effet déjà actif), d'après le serveur
const avertHTML = l => lignesAvertissements(l).map(x => `<p class="alerte">${esc(x)}</p>`).join("");

// montrer : la fenêtre de validation ; dOffice : ouverte sans que le MJ l'ait demandée
function montrer(p, dOffice = false) {
  ouverte = cle(p);
  ouverteDOffice = dOffice;
  let conflits = p.conflits || [];
  const cumulHTML = () => conflits.length ? `<fieldset class="fp-cumul"><legend>D'autres effets changent déjà ${esc(conflits.map(c => c.libelle).join(", "))}</legend>
      <p class="hint">${conflits.map(c => `${esc(c.libelle)} : ${c.actuels.map(x => `${esc(x.origine)} ${signe(x.valeur)}`).join(", ")} ; ${esc(p.nom)} ${signe(c.nouveau)}`).join("<br>")}</p>
      ${conflits.some(c => c.oppose) ? `<p class="hint">Un bonus face à un malus : « Cumuler » les fait compter tous les deux.</p>` : ""}
      ${(p.modes || Object.keys(MODES)).map(m => `<label class="ligne"><input type="radio" name="cumul" value="${m}"${m === "cumuler" ? " checked" : ""}> ${esc(MODES[m] || m)}</label>`).join("")}</fieldset>` : "";
  const { voile, fermer: fermerBoite } = dialogue(`${p.pj_nom} propose : « ${p.nom} »`, `<form class="colonne fp-utiliser-boite" style="gap:8px">
      <p class="hint">${esc(p.par || "")}${p.le ? ` · ${new Date(p.le * 1000).toLocaleTimeString("fr-FR", { timeStyle: "short" })}` : ""}</p>
      ${p.absente ? `<p class="alerte">Ce qu'il propose n'est plus sur sa feuille : refusez la proposition.</p>` : ""}
      ${p.rappel ? `<p class="fp-rappel">${esc(p.rappel)}</p>` : ""}
      ${p.absente ? "" : `<p><b>Ce qui va se passer</b> : ${esc(p.resume || "rien de chiffré")}</p>`}
      <div data-p="avert">${p.absente ? "" : avertHTML(p.avertissements)}</div>
      ${p.des?.length ? `<p class="hint">Le jet du joueur est déjà saisi : corrigez-le au besoin.</p>` : ""}
      ${(p.des || []).map((f, i) => `<label class="champ"><span>${esc(libelleJet(f))}</span>
        <input type="number" min="0" max="999" required data-jet="${i}" value="${esc(String(p.jets?.[i] ?? ""))}" style="width:7em"></label>`).join("")}
      ${p.veut_arme ? `<label class="champ"><span>Arme visée</span><select data-p="arme">${(p.armes || []).map((x, i) => `<option value="${i}"${x.nom === p.arme?.nom && (x.objet || 0) === (p.arme?.objet || 0) ? " selected" : ""}>${esc(x.nom)}</option>`).join("")}</select></label>` : ""}
      <div data-p="cumul">${cumulHTML()}</div>
      ${p.epuise ? `<p class="alerte">Plus rien à utiliser (${esc(p.reste)}).</p>` : ""}
      <label class="champ"><span>Motif <small>si vous refusez, le joueur le lira</small></span><input data-p="motif" maxlength="200"></label>
      <p class="alerte" data-p="err" hidden></p>
      <div class="ligne"><button type="submit" class="primary"${p.absente || p.epuise ? " disabled" : ""}>Valider</button>
        <button type="button" data-p="refuser">Refuser</button><span class="sp"></span><button type="button" class="ghost" data-p="tard">Plus tard</button></div></form>`, { piege: true, bloque: true, classe: "fp-effet-boite" });
  const q = k => $(`[data-p=${k}]`, voile);
  const base = `/api/feuilles/${p.pj}/propositions/${p.id}`;
  // le MJ change l'arme visée : « effet déjà actif » dépend de l'arme, l'aperçu se relit
  const relireArme = async () => {
    const choisie = q("arme")?.value, x = (p.armes || [])[+choisie];
    if (!x) return;
    try {
      const b = await api("POST", `/api/feuilles/${p.pj}/utiliser`, { source: p.source, essai: true, arme: { objet: x.objet || 0, nom: x.nom } });
      if (q("arme")?.value === choisie) q("avert").innerHTML = avertHTML(b.avertissements);
    } catch { /* l'aperçu d'avant reste */ }
  };
  if (p.veut_arme && !p.absente && q("arme")) {
    q("arme").addEventListener("change", relireArme);
    // l'arme du joueur n'est plus sur la feuille : la fenêtre montre la première, l'aperçu la suit
    if (!(p.armes || []).some(x => x.nom === p.arme?.nom && (x.objet || 0) === (p.arme?.objet || 0))) relireArme();
  }
  // la liste se relit, puis la suivante se montre : un signal reçu pendant que la fenêtre était
  // ouverte n'est pas perdu
  const fermer = () => { fermerBoite(); ouverte = null; enAttente = enAttente.filter(x => cle(x) !== cle(p)); relireListe(); };
  replier = () => { fermerBoite(); ouverte = null; };
  const fait = message => {
    fermer();
    toast(message);
    // la feuille de ce PJ est peut-être à l'écran : elle se relit
    if (location.hash === `#/f/${p.pj}`) window.dispatchEvent(new HashChangeEvent("hashchange"));
  };
  const echec = ex => {
    if (ex.status === 409 && ex.data?.conflits?.length && !conflits.length) { conflits = ex.data.conflits; q("cumul").innerHTML = cumulHTML(); }
    else if (ex.status === 409) { fermer(); toast("La feuille a changé entre-temps : la proposition va se rouvrir à jour.", true); return; }
    q("err").textContent = ex.message; q("err").hidden = false;
  };
  q("tard").onclick = () => { plusTard.set(cle(p), Date.now() + 120000); fermer(); };
  q("refuser").onclick = async () => {
    envoi = true;
    try { await api("POST", `${base}/refuser`, { source: p.source, modifie: p.modifie, motif: q("motif").value.trim() }); fait(`Proposition refusée : ${p.pj_nom}, « ${p.nom} ».`); }
    catch (ex) { if (ex.status === 404) fait("Cette proposition n'attend plus."); else echec(ex); }
    finally { envoi = false; }
  };
  $("form", voile).onsubmit = async e => {
    e.preventDefault();
    const arme = p.veut_arme ? (p.armes || [])[+q("arme").value] : null;
    envoi = true;
    try {
      const r = await api("POST", `${base}/valider`, { source: p.source, modifie: p.modifie,
        jets: $$("[data-jet]", voile).map(x => +x.value),
        arme: arme ? { objet: arme.objet || 0, nom: arme.nom } : undefined,
        cumul: conflits.length ? $("[name=cumul]:checked", voile)?.value : undefined });
      fait(`${p.pj_nom}, « ${p.nom} » : ${r.usage?.texte || "fait"}.`);
    } catch (ex) { if (ex.status === 404) fait("Cette proposition n'attend plus."); else echec(ex); }
    finally { envoi = false; }
  };
}
