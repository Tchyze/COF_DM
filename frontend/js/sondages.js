// Sondages de dates (dans l'Agenda du MJ) : le MJ propose plusieurs créneaux pour la prochaine séance
// d'une campagne ; chaque joueur répond oui, peut-être ou non à chacun ; le MJ retient un créneau et
// la séance est créée dans l'agenda. Le MJ peut aussi noter lui-même la réponse d'un joueur.
import { $, $$, esc, api, toast, dialogue, delai, armer, dateReelle } from "./ui.js";
import { texteJour, horaires, texteConflits } from "./views/agenda.js";

const lecture = () => !!window.cofAcces?.lecture_seule;
const MARQUES = { "oui": "✓", "peut-être": "?", "non": "✗" };
const SUITE = { "": "oui", "oui": "peut-être", "peut-être": "non", "non": "" };
const classeVote = r => ({ "oui": "vote-oui", "peut-être": "vote-peutetre", "non": "vote-non" })[r] || "";
const aujourdhui = () => { const d = new Date(); d.setMinutes(d.getMinutes() - d.getTimezoneOffset()); return d.toISOString().slice(0, 10); };
const plusJours = (d, n) => { const x = new Date(d + "T12:00:00Z"); x.setUTCDate(x.getUTCDate() + n); return x.toISOString().slice(0, 10); };

/** Le créneau qui réunit le plus de monde : des « oui » d'abord, puis des « peut-être ». */
function meilleur(s) {
  let m = null, score = 0;
  for (const c of s.creneaux) {
    const v = c.oui * 2 + c.peut_etre;
    if (c.oui > 0 && v > score) { m = c.id; score = v; }
  }
  return m;
}

const quand = c => `${texteJour(c.date, true)}${c.jour_entier ? "" : ` · ${horaires(c)}`}`;

/**
 * Le panneau des sondages dans l'agenda. camp : la campagne affichée (0 : toutes) ; apres : recharger
 * l'agenda quand une séance est créée.
 */
export function panneauSondages(el, { campagnes, apres }) {
  let camp = 0, tour = 0;
  const charger = async () => {
    const t = ++tour;
    let r;
    try { r = await api("GET", "/api/sondages" + (camp ? "?campagne=" + camp : "")); } catch (e) { el.innerHTML = ""; return; }
    if (t !== tour) return;
    dessiner(r.sondages);
  };
  const dessiner = sondages => {
    const ouverts = sondages.filter(s => s.statut === "ouvert"), clos = sondages.filter(s => s.statut !== "ouvert");
    if (!sondages.length) { el.innerHTML = ""; el.hidden = true; return; }
    el.hidden = false;
    el.innerHTML = `
      <h2 class="sondages-titre">🗳 Sondages de dates</h2>
      ${ouverts.map(carte).join("") || `<p class="hint">Aucun sondage ouvert.</p>`}
      ${clos.length ? `<details class="sondages-clos"><summary>Sondages clos (${clos.length})</summary>${clos.map(ligneClos).join("")}</details>` : ""}`;
    brancher(sondages);
  };
  const carte = s => {
    const best = meilleur(s), modif = !lecture();
    const conflits = s.creneaux.filter(c => c.conflits?.length);
    return `
    <article class="sondage-carte" data-id="${s.id}">
      <div class="ligne sondage-tete"><b class="sondage-nom">${esc(s.titre || "Sondage de dates")}</b>
        ${s.campagne ? `<span class="badge">${esc(s.campagne.nom)}</span>` : ""}
        ${s.limite ? `<span class="hint">répondre avant le ${esc(dateReelle(s.limite))}${s.limite < aujourdhui() ? " (passé)" : ""}</span>` : ""}
        <span class="sp"></span>
        <span class="hint" title="Ont répondu à toutes les dates">${s.complets}/${s.participants.length} ont voté</span></div>
      ${s.texte ? `<p class="hint sondage-texte">${esc(s.texte)}</p>` : ""}
      <div class="sondage-hote"><table class="sondage-tableau">
        <thead><tr><th scope="col" class="sondage-coin">Joueur</th>${s.creneaux.map(c => `
          <th scope="col" class="${c.id === best ? "meilleur" : ""}${c.conflits?.length ? " a-conflit" : ""}"><b>${esc(texteJour(c.date, true))}</b>
            <span>${esc(c.jour_entier ? "toute la journée" : horaires(c))}</span>${c.conflits?.length ? `<span class="sondage-alerte" title="Conflit d'horaire : voir sous le tableau">⚠</span>` : ""}</th>`).join("")}</tr></thead>
        <tbody>${s.participants.length ? s.participants.map(p => `<tr><th scope="row">${esc(p.joueur ? `${p.joueur} (${p.nom})` : p.nom)}</th>${s.creneaux.map(c => {
          const r = p.votes[c.id] || "", mj = p.par_mj?.includes(c.id);
          const titre = (r ? r : "pas encore répondu") + (mj ? " (noté par le MJ)" : "") + (modif ? " — cliquer pour changer" : "");
          return `<td class="${c.id === best ? "meilleur" : ""}">${modif
            ? `<button type="button" class="vote ${classeVote(r)}${mj ? " par-mj" : ""}" data-pj="${p.pj}" data-c="${c.id}" data-r="${esc(r)}" title="${esc(titre)}" aria-label="${esc(`${p.nom}, ${quand(c)} : ${titre}`)}">${MARQUES[r] || "·"}</button>`
            : `<span class="vote ${classeVote(r)}" title="${esc(titre)}">${MARQUES[r] || "·"}</span>`}</td>`;
        }).join("")}</tr>`).join("") : `<tr><td colspan="${s.creneaux.length + 1}" class="hint">Aucun PJ actif dans cette campagne.</td></tr>`}</tbody>
        <tfoot><tr><th scope="row">Total</th>${s.creneaux.map(c => `<td class="${c.id === best ? "meilleur" : ""}">
          <span class="sondage-compte"><span class="vote-oui">✓ ${c.oui}</span> <span class="vote-peutetre">? ${c.peut_etre}</span> <span class="vote-non">✗ ${c.non}</span></span>
          ${modif ? `<button type="button" class="petit${c.id === best ? " primary" : ""}" data-retenir="${c.id}">Retenir</button>` : ""}</td>`).join("")}</tr></tfoot>
      </table></div>
      ${conflits.map(c => `<div class="sondage-conflit"><b>${esc(quand(c))}</b>${texteConflits(c.conflits)}</div>`).join("")}
      ${modif ? `<div class="sondage-actions">
        <button type="button" class="petit" data-action="modifier">✎ Modifier</button>
        ${s.participants.some(p => s.creneaux.some(c => !p.votes[c.id])) ? `<button type="button" class="petit ghost" data-action="relancer" title="Prévenir ceux qui n'ont pas répondu à toutes les dates">❓ Relancer</button>` : ""}
        <button type="button" class="petit ghost" data-action="clore" title="Fermer le sondage sans retenir de date">Clore sans choisir</button>
        <button type="button" class="petit ghost" data-action="supprimer">🗑 Supprimer</button>
      </div>` : ""}
    </article>`;
  };
  const ligneClos = s => {
    const c = s.creneaux.find(x => x.id === s.retenu);
    return `<div class="sondage-ligne" data-id="${s.id}">
      <span><b>${esc(s.titre || "Sondage de dates")}</b>${s.campagne ? ` · ${esc(s.campagne.nom)}` : ""} —
      ${c ? `retenu : ${esc(quand(c))}${s.seance ? ` → <a href="#/f/${s.seance.id}">${esc(s.seance.nom)}</a>` : ""}` : "clos sans date retenue"}</span>
      ${lecture() ? "" : `<span class="sp"></span>${s.retenu ? "" : `<button type="button" class="petit ghost" data-action="rouvrir">Rouvrir</button>`}
      <button type="button" class="petit ghost" data-action="supprimer">🗑</button>`}
    </div>`;
  };
  const brancher = sondages => {
    const de = b => sondages.find(x => x.id === +b.closest("[data-id]").dataset.id);
    $$("button.vote", el).forEach(b => b.onclick = async () => {
      const s = de(b);
      try {
        await api("POST", `/api/sondages/${s.id}/votes`, { pj: +b.dataset.pj, creneau: +b.dataset.c, reponse: SUITE[b.dataset.r] });
        charger();
      } catch (e) { toast(e.message, true); }
    });
    $$("[data-retenir]", el).forEach(b => b.onclick = () => retenir(de(b), +b.dataset.retenir));
    $$("[data-action]", el).forEach(b => {
      const s = de(b), a = b.dataset.action;
      if (a === "supprimer") {
        armer(b, "Confirmer ?", async () => {
          try { await api("DELETE", `/api/sondages/${s.id}`); toast("Sondage supprimé."); charger(); } catch (e) { toast(e.message, true); }
        });
        return;
      }
      b.onclick = async () => {
        if (a === "modifier") return editer(s, campagnes, charger);
        if (a === "relancer") {
          try {
            const r = await api("POST", `/api/sondages/${s.id}/relance`);
            toast(r.relances ? `Relance envoyée à ${r.noms.join(", ")}.` : "Tout le monde a déjà répondu à toutes les dates.");
          } catch (e) { toast(e.message, true); }
          return;
        }
        try {
          await api("POST", `/api/sondages/${s.id}/${a}`);
          toast(a === "clore" ? "Sondage clos, sans date retenue." : "Sondage rouvert.");
          charger();
        } catch (e) { toast(e.message, true); }
      };
    });
  };
  const retenir = (s, id) => {
    const c = s.creneaux.find(x => x.id === id);
    const { voile, fermer } = dialogue("Retenir cette date", `
      <p>Retenir <b>${esc(texteJour(c.date))}${c.jour_entier ? "" : `, ${esc(horaires(c))}`}</b> ?</p>
      <p class="hint">La séance est créée dans l'agenda${s.campagne ? ` de « ${esc(s.campagne.nom)} »` : ""}, avec le numéro suivant${s.texte ? " et votre texte pour les joueurs" : ""} ; le sondage se clôt.</p>
      ${c.non ? `<p class="hint">✗ ${c.non} joueur${c.non > 1 ? "s ont" : " a"} répondu non à cette date.</p>` : ""}
      <label class="champ"><span>Nom de la séance <small>facultatif</small></span><input name="nom" placeholder="Séance n" autocomplete="off"></label>
      <div class="erreur" hidden></div>
      <div class="barre-form"><button type="button" class="ghost" data-fermer>Annuler</button><button type="button" class="primary" data-ok>Retenir et créer la séance</button></div>`,
    { piege: true, croix: true, classe: "agenda" });
    $("[data-fermer]", voile).onclick = fermer;
    $("[data-ok]", voile).onclick = async () => {
      try {
        const r = await api("POST", `/api/sondages/${s.id}/choisir`, { creneau: id, nom: $("[name=nom]", voile).value.trim() });
        fermer();
        toast(`« ${r.seance?.nom || "Séance"} » planifiée le ${texteJour(c.date)}.`);
        window.dispatchEvent(new Event("cof-change"));
        charger();
        apres?.();
      } catch (e) { const x = $(".erreur", voile); x.textContent = e.message; x.hidden = false; }
    };
  };
  return {
    charger,
    campagne(c) { camp = c; return charger(); },
    nouveau: () => editer({ campagne: camp ? { id: camp } : null }, campagnes, charger),
  };
}

/** Fenêtre « Nouveau sondage » ou « Modifier » : les créneaux proposés, avec leurs conflits en direct. */
async function editer(s, campagnes, apres) {
  const reglages = await api("GET", "/api/agenda/reglages");
  const nouveau = !s.id;
  const camp = s.campagne?.id || 0;
  const ligne = (c = {}) => `
    <div class="sondage-creneau" data-id="${c.id || ""}">
      <div class="sondage-creneau-champs">
        <label class="champ"><span>Date</span><input type="date" name="date" value="${esc(c.date || "")}"></label>
        <label class="champ"><span>Heure</span><input type="time" name="heure" step="300" value="${esc(c.heure || "")}"></label>
        <label class="champ"><span>Durée</span><select name="duree">${reglages.durees.map(d => `<option ${d === (c.duree || reglages.duree_defaut) ? "selected" : ""}>${esc(d)}</option>`).join("")}</select></label>
        <button type="button" class="ghost petit" data-retirer aria-label="Retirer cette date">✕</button>
      </div>
      <div class="sondage-verif" aria-live="polite"></div>
    </div>`;
  const { voile, fermer } = dialogue(nouveau ? "Nouveau sondage de dates" : "Modifier le sondage", `
    <form class="formulaire agenda-form" novalidate>
      <div class="erreur" hidden></div>
      <p class="hint">Proposez quelques dates : les joueurs répondent oui, peut-être ou non à chacune, puis vous retenez la meilleure et la séance est créée dans l'agenda.</p>
      <div class="grille2">
        <label class="champ"><span>Campagne</span><select name="campagne" ${nouveau ? "" : "disabled"}><option value="0">—</option>${campagnes.map(c => `<option value="${c.id}" ${c.id === camp ? "selected" : ""}>${esc(c.nom)}</option>`).join("")}</select></label>
        <label class="champ"><span>Titre <small>facultatif</small></span><input name="titre" value="${esc(s.titre || "")}" placeholder="Prochaine séance" autocomplete="off"></label>
      </div>
      <fieldset class="sondage-creneaux"><legend>Dates proposées</legend>
        <div class="liste">${(s.creneaux?.length ? s.creneaux : [{}]).map(ligne).join("")}</div>
        <div><button type="button" class="ghost petit" data-ajouter>+ Ajouter une date</button></div>
      </fieldset>
      <div class="grille2">
        <label class="champ"><span>Répondre avant le <small>facultatif, indicatif</small></span><input type="date" name="limite" value="${esc(s.limite || "")}"></label>
      </div>
      <label class="champ"><span>Pour les joueurs <small>repris dans la séance créée</small></span><textarea name="texte" rows="2">${esc(s.texte || "")}</textarea></label>
      ${nouveau ? "" : `<p class="hint">Changer le jour ou l'heure d'une date efface les réponses déjà données à celle-ci.</p>`}
      <div class="barre-form"><button type="button" class="ghost" data-fermer>Annuler</button><button type="submit" class="primary">${nouveau ? "Ouvrir le sondage" : "Enregistrer"}</button></div>
    </form>`, { piege: true, croix: true, classe: "agenda" });
  const f = $("form", voile), liste = $(".liste", voile);
  $("[data-fermer]", voile).onclick = fermer;
  const verifier = delai(async () => {
    const campagne = f.elements.campagne.value;
    for (const l of $$(".sondage-creneau", liste)) {
      const zone = $(".sondage-verif", l), date = $("[name=date]", l).value;
      if (!date) { zone.innerHTML = ""; continue; }
      const q = new URLSearchParams({ date, heure: $("[name=heure]", l).value, duree: $("[name=duree]", l).value, campagne });
      try {
        const c = await api("GET", "/api/agenda/conflits?" + q);
        zone.innerHTML = c.length ? texteConflits(c) : "";
      } catch (e) { zone.innerHTML = `<p class="hint">${esc(e.message)}</p>`; }
    }
  }, 300);
  const brancherLignes = () => $$("[data-retirer]", liste).forEach(b => b.onclick = () => {
    if ($$(".sondage-creneau", liste).length > 1) b.closest(".sondage-creneau").remove(); else $$("input", b.closest(".sondage-creneau")).forEach(i => { i.value = ""; });
    verifier();
  });
  $("[data-ajouter]", voile).onclick = () => {
    const l = $$(".sondage-creneau", liste), der = l[l.length - 1];
    const date = $("[name=date]", der)?.value;
    liste.insertAdjacentHTML("beforeend", ligne({ date: date ? plusJours(date, 7) : "", heure: $("[name=heure]", der)?.value, duree: $("[name=duree]", der)?.value }));
    brancherLignes();
    verifier();
    $$("[name=date]", liste).pop().focus();
  };
  brancherLignes();
  f.addEventListener("input", verifier);
  f.addEventListener("change", verifier);
  verifier();
  f.onsubmit = async e => {
    e.preventDefault();
    const err = $(".erreur", f);
    err.hidden = true;
    const creneaux = $$(".sondage-creneau", liste).filter(l => $("[name=date]", l).value).map(l => {
      const c = { date: $("[name=date]", l).value, heure: $("[name=heure]", l).value || "", duree: $("[name=duree]", l).value || "" };
      if (l.dataset.id) c.id = +l.dataset.id;
      return c;
    });
    const campagne = +f.elements.campagne.value;
    if (!campagne) { err.textContent = "Choisissez la campagne."; err.hidden = false; return; }
    if (!creneaux.length) { err.textContent = "Proposez au moins une date."; err.hidden = false; return; }
    const corps = { campagne, titre: f.elements.titre.value.trim(), texte: f.elements.texte.value.trim(), limite: f.elements.limite.value, creneaux };
    try {
      if (nouveau) await api("POST", "/api/sondages", corps); else await api("PUT", `/api/sondages/${s.id}`, corps);
      toast(nouveau ? "Sondage ouvert." : "Sondage enregistré.");
      fermer();
      apres?.();
    } catch (ex) { err.textContent = ex.message; err.hidden = false; }
  };
}
