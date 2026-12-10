// Avancer le temps d'une campagne (fiche de la campagne, écran du MJ) : +1 jour, +1 semaine (la
// semaine du calendrier du monde) ou +n jours. Le serveur calcule la date (POST
// /api/campagnes/{id}/temps) ; l'écran montre ensuite les événements du monde franchis, propose
// (sans l'imposer) le « ☀ Nouveau jour » des feuilles des PJ en jeu, une seule fois, et l'annulation
// de la date tant que personne n'y a touché. Le dernier pas de chaque campagne reste en mémoire le
// temps de la session, pour survivre au rechargement de la fiche.
import { $, $$, api, esc, toast } from "./ui.js";
import { schema, texteDate, actif } from "./schema.js";

const derniers = new Map(); // campagne → { r : réponse du serveur, jour : nouveau jour donné, annule }

/** Nombre de jours d'une semaine du calendrier du monde (7 s'il n'en a pas). */
export const joursSemaine = () => schema?.calendrier?.semaine?.length || 7;

/** Le panneau « Temps en jeu » de la campagne camp (sa fiche, avec data) dans box. */
export function panneauTemps(box, camp, { apres = () => {}, titre = true } = {}) {
  const semaine = joursSemaine();
  let brut = camp.data?.date_actuelle || null; // la date rangée, {an, mois, jour}
  let date = brut ? texteDate(brut) : "";
  const meme = (a, b) => !!a && !!b && a.an === b.an && a.mois === b.mois && a.jour === b.jour;
  let attente = null; // nombre de jours en attente de confirmation (combat en cours)

  function peindre() {
    // le dernier pas ne se montre que si la date n'a pas bougé depuis
    let pas = derniers.get(camp.id);
    if (pas && !meme(brut, pas.annule ? pas.r.avant : pas.r.apres)) pas = null;
    box.innerHTML = `${titre ? `<h3>Temps en jeu <span class="sp"></span><span class="hint" style="text-transform:none;letter-spacing:0">${esc(date)}</span></h3>` : ""}
      ${!date ? `<p class="hint">Donnez une date actuelle (en jeu) à la campagne pour avancer le temps. <a href="#/f/${camp.id}/modifier">Modifier la campagne</a></p>` : `
      ${titre ? "" : `<p>Nous sommes le <b>${esc(date)}</b>.</p>`}
      <div class="ligne temps-boutons">
        <button type="button" class="petit" data-jours="1">+1 jour</button>
        <button type="button" class="petit" data-jours="${semaine}" title="La semaine du calendrier du monde : ${semaine} jours">+1 semaine${semaine !== 7 ? ` <span class="hint">(${semaine} j)</span>` : ""}</button>
        <span class="ligne temps-libre"><input type="number" min="1" max="999" step="1" inputmode="numeric" aria-label="Nombre de jours" placeholder="n" style="width:5.5em">
        <button type="button" class="petit ghost" data-libre>+n jours</button></span>
      </div>
      ${attente ? `<div class="temps-res"><p class="alerte">Un combat de la campagne est encore en cours (${esc(attente.combats.join(", "))}) : avancer le temps de ${attente.jours} jour${attente.jours > 1 ? "s" : ""} quand même ?</p>
        <div class="ligne"><button type="button" class="petit primary" data-confirmer>Avancer quand même</button><button type="button" class="petit ghost" data-non>Non</button></div></div>` : ""}
      ${pas ? resultat(pas) : ""}`}`;
    $$("[data-jours]", box).forEach(b => b.onclick = () => avancer(+b.dataset.jours));
    const champ = $(".temps-libre input", box);
    const libre = () => {
      const n = +champ.value;
      if (!Number.isInteger(n) || n < 1 || n > 999) { toast("Nombre de jours : de 1 à 999.", true); champ.focus(); return; }
      avancer(n);
    };
    if (champ) {
      $("[data-libre]", box).onclick = libre;
      champ.onkeydown = e => { if (e.key === "Enter") { e.preventDefault(); libre(); } };
    }
    if ($("[data-confirmer]", box)) {
      $("[data-confirmer]", box).onclick = () => avancer(attente.jours, true);
      $("[data-non]", box).onclick = () => { attente = null; peindre(); };
    }
    if ($("[data-annuler-temps]", box)) $("[data-annuler-temps]", box).onclick = annuler;
    if ($("[data-jour]", box)) $("[data-jour]", box).onclick = nouveauJour;
  }

  function resultat(pas) {
    const r = pas.r;
    if (pas.annule) return `<div class="temps-res"><p class="hint">Annulé : la campagne est revenue au ${esc(r.avant_texte)}.</p></div>`;
    const evts = r.evenements.map(e => `<li><a href="#/f/${e.id}">${esc(e.nom)}</a> <span class="hint">${esc(e.date || "")}${e.fin ? ` → ${esc(e.fin)}` : ""}${e.statut ? ` · ${esc(e.statut)}` : ""}${e.monde ? " · histoire du monde" : ""}</span></li>`).join("");
    const noms = r.pj.map(p => p.nom).join(", ");
    const jour = !actif("feuilles") || !r.pj.length ? ""
      : pas.jour ? `<p class="hint">☀ Nouveau jour donné à ${esc(noms)}.</p>`
      : `<div class="ligne"><button type="button" class="petit" data-jour title="Les capacités « par jour » de ${esc(noms)} redeviennent utilisables (ne s'annule pas)">☀ Nouveau jour pour les PJ (${r.pj.length})</button><span class="hint">proposé, pas imposé : ${esc(noms)}</span></div>`;
    return `<div class="temps-res">
      <p>+${r.jours} jour${r.jours > 1 ? "s" : ""} : du ${esc(r.avant_texte)} au <b>${esc(r.apres_texte)}</b>.
        <button type="button" class="petit ghost" data-annuler-temps title="Remet la campagne au ${esc(r.avant_texte)} (un nouveau jour donné aux feuilles reste)">↶ Annuler</button></p>
      ${evts ? `<p class="hint">Événements du monde dans l'intervalle :</p><ul class="temps-evts">${evts}</ul>` : `<p class="hint">Aucun événement du monde daté dans l'intervalle.</p>`}
      ${jour}</div>`;
  }

  const occupe = v => $$("button, input", box).forEach(b => b.disabled = v);

  async function avancer(jours, confirmer = false) {
    occupe(true);
    try {
      const r = await api("POST", `/api/campagnes/${camp.id}/temps`, { jours, ...(confirmer ? { confirmer: true } : {}) });
      attente = null;
      derniers.set(camp.id, { r });
      brut = r.apres;
      date = r.apres_texte;
      peindre();
      toast(`Nous sommes le ${r.apres_texte}.`);
      apres();
    } catch (e) {
      if (e.status === 409 && e.data?.combats) { attente = { jours, combats: e.data.combats }; peindre(); return; }
      occupe(false);
      toast(e.message, true);
    }
  }

  async function annuler() {
    const pas = derniers.get(camp.id);
    occupe(true);
    try {
      const r = await api("POST", `/api/campagnes/${camp.id}/temps/annuler`, { avant: pas.r.avant, apres: pas.r.apres });
      pas.annule = true;
      brut = r.date;
      date = r.date_texte;
      peindre();
      toast(`Annulé : retour au ${r.date_texte}.`);
      apres();
    } catch (e) { occupe(false); toast(e.message, true); }
  }

  async function nouveauJour() {
    const pas = derniers.get(camp.id);
    occupe(true);
    try {
      const r = await api("POST", "/api/feuilles/nouveau-jour", { pj: pas.r.pj.map(p => p.id) });
      pas.jour = true;
      peindre();
      toast(r.feuilles ? `Nouveau jour : capacités « par jour » rendues sur ${r.feuilles} feuille${r.feuilles > 1 ? "s" : ""}.` : "Nouveau jour : aucune capacité « par jour » n'avait servi.");
    } catch (e) { occupe(false); toast(e.message, true); }
  }

  peindre();
}
