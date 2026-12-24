// Montée de niveau d'un PJ, en assistant : dés (lancés en vrai, saisis), rangs de voie, autres gains,
// étapes en plus que prévoient les règles à ce niveau, récapitulatif. Le MJ la lance : il la
// fait lui-même, ou l'accorde et le joueur la prend depuis sa page (la fenêtre s'y ouvre seule).
// Tout ce qui tient au jeu vient du pack système (progression) et de ce que le serveur prévoit
// (montee_prevue) ; sans formule, le gain de vie est saisi et les rangs sont libres. Le serveur vérifie tout : l'assistant ne fait que préparer.
import { $, $$, esc, api, toast, dialogue } from "./ui.js";
import { voieLiee } from "./capacites.js";
import { actif } from "./schema.js";
import { lireParcours } from "./parcours.js";
import { desEcrits } from "./jets-choix.js";
import { poserRegles, packLu, propre, court, nomCible, niveauN, niveauEn } from "./regles.js";

const signe = n => (n >= 0 ? "+" : "−") + Math.abs(n);
const terme = n => `${n >= 0 ? "+" : "−"} ${Math.abs(n)}`;
const pluriel = n => (n > 1 ? "s" : "");

/** Une ligne de l'historique en clair : ce que les ressources ont gagné, rangs pris, capacités, étapes. */
export function texteMontee(m, R = packLu()) {
  const morceaux = (m.gains || []).map(g => `${signe(g.valeur)} ${nomCible(g.ressource, R)}${g.jet ? ` (${g.jet})` : ""}`);
  for (const r of m.rangs || []) morceaux.push(`${r.voie} rang ${r.de} → ${r.a}${r.capacites?.length ? ` (${r.capacites.join(", ")})` : ""}`);
  if (m.points) morceaux.push(`${m.points} point${pluriel(m.points)} de capacité dépensé${pluriel(m.points)}`);
  for (const e of m.etapes || []) morceaux.push(`${e.libelle} : ${e.texte}`);
  return morceaux.join(" ; ");
}

// une formule faite de termes additionnés (dé saisi, niveau, modificateur, champ, nombre) se calcule
// ici pour le détail ; toute autre s'affiche telle quelle (le serveur calcule)
function termesSimples(formule) {
  const bruts = String(formule || "").replace(/\s+/g, "").split(/(?=[+-])/);
  const l = bruts.map(b => b.match(/^([+-]?)(de_saisi|niveau|\d+|(?:mod|champ)\.[a-z0-9_]+)$/));
  return formule && l.every(Boolean) ? l.map(m => ({ signe: m[1] === "-" ? -1 : 1, t: m[2] })) : null;
}

/**
 * Ouvre l'assistant de montée de niveau du PJ `id` (nom : pour le titre). `apres(feuille)` est
 * appelé une fois la montée faite (ou accordée), avec la feuille renvoyée par le serveur. `joueur` :
 * le joueur prend le niveau que le MJ lui a accordé ; `plusTard` : appelé s'il remet à plus tard.
 */
export async function monterNiveau(id, nom, apres, { joueur = false, plusTard } = {}) {
  if (document.getElementById("mn")) return; // déjà ouvert
  let F, REF;
  try { [F, REF] = await Promise.all([api("GET", `/api/entites/${id}/feuille`), lireParcours(id).catch(() => ({ voies: [] }))]); }
  catch (e) { toast(e.message, true); return; }
  if (!F.existe) { toast("Ce PJ n'a pas encore de feuille : remplissez-la d'abord.", true); return; }
  poserRegles(F.regles);
  const R = F.regles || {}, M = R.progression || {}, MP = F.montee_prevue || {}, niveau = F.niveau + 1;
  if (F.a_saisir?.length && !F.montee_prevue) { toast(`À saisir d'abord sur la feuille : ${F.a_saisir.map(k => nomCible(k, R)).join(", ")}.`, true); return; }
  if (M.niveau_max && niveau > M.niveau_max) { toast(`${niveauN(M.niveau_max)} au plus.`, true); return; }
  if (document.getElementById("mn")) return;
  const parPoints = M.points > 0, dispo = parPoints ? MP.points || 0 : 0;
  const prevus = j => MP.rangs?.[j] || [];
  const capacites = v => voieLiee(REF, v)?.rangs || v.capacites.map(nom => ({ nom }));
  // le rang le plus haut montré d'une voie : celui que fixe son type, sinon les lignes habituelles
  const rangMax = (v, j) => {
    const fixe = R.parcours?.types?.find(t => t.cle === v.origine)?.rang_max;
    const haut = fixe || Math.max(5, v.capacites.length, v.rang + 1);
    return prevus(j).length ? Math.min(haut, v.rang + prevus(j).length) : haut;
  };
  const prevu = (j, rang) => prevus(j).find(x => x.rang === rang);
  // le pack calcule le coût des rangs avec une valeur du MJ : le joueur ne le reçoit pas, le serveur vérifie
  const coutTu = (MP.rangs || []).flat().some(x => x.cout === undefined);
  const coutRang = (j, rang) => prevu(j, rang)?.cout ?? 1;
  const bloque = (j, rang) => prevu(j, rang)?.permis === false;
  const demande = (j, rang) => (prevu(j, rang)?.niveau ? `demande ${niveauEn(prevu(j, rang).niveau, "le ")}` : "n'est pas permis");

  // les gains : ceux qui demandent un dé, et ceux que le pack fixe ; sans aucun, la vie est saisie
  const gains = MP.gains || [];
  const avecDe = gains.filter(g => g.demande_de), fixes = gains.filter(g => !g.demande_de && g.valeur);
  const vie = R.ressources?.find(r => r.role === "vie");
  const nomVie = court(vie);
  const saisieVie = !!vie && !vie.max && !gains.length && !M.gains?.length;
  const champDe = g => {
    const cle = M.gains?.find(x => x.cible === `ressource.${g.ressource}.max` && x.de)?.de?.slice(6);
    return R.champs?.find(c => c.cle === cle);
  };
  const nomDe = g => champDe(g)?.nom || "Dé";
  const min = g => desEcrits(g.de).n, faces = g => min(g) * desEcrits(g.de).faces; // le plus petit et le plus grand total
  const extra = (M.etapes || []).filter(e => e.niveaux.includes(niveau));

  // ce que le joueur choisit, d'une fenêtre à l'autre
  const choix = { des: Array(avecDe.length).fill(""), vie: "", vise: F.voies.map(v => v.rang), etapes: Object.fromEntries(extra.map(e => [e.cle, ""])) };
  const etapes = [
    ...(avecDe.length || saisieVie ? [{ cle: "des", titre: avecDe.length ? nomDe(avecDe[0]) : vie.nom }] : []),
    { cle: "rangs", titre: "Rangs de voie" },
    ...(fixes.length ? [{ cle: "fixes", titre: [...new Set(fixes.map(g => g.nom))].join(", ") }] : []),
    ...extra.map(e => ({ cle: "etape", etape: e, titre: e.nom })),
    { cle: "recap", titre: "Récapitulatif" },
  ];
  let i = 0;

  // le détail du gain du k-ième dé : { total (null : formule que seul le serveur calcule), detail, ajoute }
  function gainDe(k) {
    const g = avecDe[k], termes = termesSimples(g.formule), saisi = choix.des[k];
    const lisible = String(g.formule || "").replace(/\bde_saisi\b/g, g.de || "dé").replace(/\b(?:mod|champ)\.[a-z0-9_]+/g, x => nomCible(x, R));
    if (!termes) return { total: null, detail: lisible, ajoute: lisible };
    let total = 0;
    const det = [], ajoute = [];
    for (const { signe: sg, t } of termes) {
      if (t === "de_saisi") { total += sg * +saisi; det.push(`${g.de}[${saisi}]`); continue; }
      const n = sg * (t === "niveau" ? niveau : /^\d+$/.test(t) ? +t : +(propre(F.valeurs, t) ?? propre(F.champs_effectifs, t.slice(6)) ?? 0));
      const texte = `${terme(n)}${/^\d+$/.test(t) ? "" : ` (${t === "niveau" ? "niveau" : nomCible(t, R)})`}`;
      total += n; det.push(texte); ajoute.push(texte);
    }
    return { total: Math.max(0, total, g.min || 0), detail: det.join(" ").replace(/^\+ /, ""), ajoute: ajoute.join(" ") };
  }
  const cout = j => { let c = 0; for (let r = F.voies[j].rang + 1; r <= choix.vise[j]; r++) c += coutRang(j, r); return c; };
  const depense = () => F.voies.reduce((s, _, j) => s + cout(j), 0);
  const nouvelles = j => { const v = F.voies[j], caps = capacites(v); return [...Array(choix.vise[j] - v.rang).keys()].map(k => ({ r: v.rang + k + 1, c: caps[v.rang + k] || {} })); };
  const lignesGain = () => [
    ...(saisieVie ? [`${signe(+choix.vie)} ${esc(nomVie)}`] : []),
    ...avecDe.map((g, k) => { const x = gainDe(k); return `${x.total === null ? "" : `${signe(x.total)} `}${esc(court(R.ressources?.find(r => r.cle === g.ressource)) || g.nom)} <span class="hint">(${esc(x.detail)})</span>`; }),
  ];

  // le MJ peut laisser le joueur faire ses choix depuis sa page
  const accorde = F.niveau_accorde === niveau;
  const accord = joueur || !actif("page_joueurs") ? "" : `<div class="mn-accord">
      <p>${accorde ? `${esc(niveauN(niveau))} accordé : le joueur fait ses choix depuis sa page.` : "Laissez le joueur faire ses choix depuis sa page :"}</p>
      <button type="button" id="mn-accorder"${accorde ? ` class="ghost"` : ""}>${accorde ? "Retirer l'accord" : `Accorder ${esc(niveauEn(niveau, "le "))}`}</button></div>
    <p class="hint">Ou faites la montée vous-même :</p>`;

  const corps = {
    des() {
      const tete = M.aide ? `<p class="hint">${esc(M.aide)}</p>` : "";
      if (saisieVie) return tete + `<p>Les règles de l'univers ne donnent pas la formule du gain : ${joueur ? "entrez ce que le MJ vous accorde" : "saisissez-le"} (${esc(nomVie)}).</p>
        <label class="champ"><span>${esc(nomVie)} gagnés</span><input type="number" id="mn-pv" min="0" max="999" inputmode="numeric" value="${esc(choix.vie)}"></label>`;
      const sans = avecDe.find(g => !faces(g));
      if (sans) return tete + `<p class="alerte">La feuille n'a pas de ${esc(nomDe(sans).toLowerCase())}${joueur ? " : demandez au MJ de le choisir." : " : choisissez-le d'abord en la modifiant."}</p>`;
      const un = avecDe.length === 1;
      return tete + `<p>Lancez ${un ? (min(avecDe[0]) > 1 ? "vos dés" : "votre dé") : avecDe.some(g => min(g) > 1) ? "ces dés" : `${avecDe.length} dés`} et entrez le ${avecDe.some(g => min(g) > 1) ? "total" : "résultat"}.</p>
        <div class="mn-des">${avecDe.map((g, k) => `<label class="champ"><span>${esc(nomDe(g))}${un ? "" : ` ${k + 1}`} (${esc(g.de)})</span>
          <input type="number" data-dv="${k}" min="${min(g)}" max="${faces(g)}" inputmode="numeric" value="${esc(choix.des[k])}" placeholder="${min(g)} à ${faces(g)}"></label>`).join("")}</div>`
        + avecDe.map((g, k) => { const a = gainDe(k).ajoute; return a ? `<p class="hint">Ajouté au dé : ${esc(a)}${g.min ? `, au moins ${g.min} ${esc(g.nom)}` : ""}.</p>` : ""; }).join("")
        + `<p class="mn-total" id="mn-total"></p>`;
    },
    rangs() {
      if (!F.voies.length) return `<p class="vide">Aucune voie sur la feuille${joueur ? " : demandez au MJ d'en ajouter." : " : ajoutez-en d'abord en la modifiant."}</p>`;
      return `${parPoints ? `<p>${M.points} point${pluriel(M.points)} de capacité à ce niveau${F.points_capacite ? `, plus ${F.points_capacite} gardé${pluriel(F.points_capacite)}` : ""}${M.report ? " ; ce qui n'est pas dépensé se garde." : "."} <b id="mn-points"></b></p>${coutTu ? `<p class="hint">Le MJ connaît le coût de ces rangs : la montée est refusée si les points ne suffisent pas.</p>` : ""}` : `<p class="hint">Les règles ne comptent pas de points : prenez les rangs librement.</p>`}
        <p class="hint">Touchez une case pour prendre la capacité (et celles d'avant dans la voie) ; touchez-la de nouveau pour y renoncer.</p>
        <div id="mn-grille"></div><p class="hint" id="mn-detail"></p>`;
    },
    fixes: () => fixes.map(g => {
      const max = propre(F.valeurs, `ressource.${g.ressource}.max`) ?? propre(F.ressources, g.ressource)?.max ?? 0;
      return `<p>Vous gagnez <b>${signe(g.valeur)} ${esc(g.nom)} max</b> à ce niveau : ${max} → ${max + g.valeur}.</p>`;
    }).join(""),
    etape: e => `${e.aide ? `<p class="hint">${esc(e.aide)}</p>` : ""}
      <label class="champ"><span>${esc(e.nom)}</span><textarea data-etape="${esc(e.cle)}" maxlength="200" rows="3">${esc(choix.etapes[e.cle])}</textarea></label>
      <p class="hint">Noté dans les capacités de la feuille.</p>`,
    recap() {
      const lignes = [`<b>${esc(niveauN(F.niveau))} → ${niveau}</b>`, ...lignesGain()];
      for (const g of fixes) lignes.push(`${signe(g.valeur)} ${esc(g.nom)} max`);
      F.voies.forEach((v, j) => { if (choix.vise[j] > v.rang) lignes.push(`${esc(v.nom)} : rang ${v.rang} → ${choix.vise[j]}${nouvelles(j).length ? ` <span class="hint">(${nouvelles(j).map(x => esc(x.c.nom || `rang ${x.r}`)).join(", ")})</span>` : ""}`); });
      if (parPoints && !coutTu) { const reste = dispo - depense(); lignes.push(`${depense()} point${pluriel(depense())} de capacité dépensé${pluriel(depense())}${M.report && reste ? `, ${reste} gardé${pluriel(reste)}` : !M.report && reste ? ` <span class="fp-epuise">(${reste} perdu${pluriel(reste)})</span>` : ""}`); }
      for (const e of extra) lignes.push(`${esc(e.nom)} : ${esc(choix.etapes[e.cle])}`);
      return `<ul class="mn-recap">${lignes.map(l => `<li>${l}</li>`).join("")}</ul>`;
    },
  };

  const { voile, fermer } = dialogue(joueur ? `Passer ${niveauEn(niveau, "au ")}` : `${nom} passe ${niveauEn(niveau, "au ")}`, `
    <form class="mn" id="mn" novalidate>
      <div class="mn-fil" id="mn-fil"></div>
      <div id="mn-corps"></div>
      <p class="alerte" id="mn-err" hidden></p>
      <div class="ligne"><button type="button" class="ghost" id="mn-non">${joueur ? "Plus tard" : "Annuler"}</button><span class="sp"></span>
        <button type="button" id="mn-prec">← Précédent</button><button class="primary" type="submit" id="mn-oui"></button></div>
    </form>`);
  // fermer, d'une façon ou d'une autre (bouton, clic à côté, Échap), c'est remettre à plus tard
  const quitter = () => { fermer(); if (joueur) plusTard?.(); };
  voile.onclick = e => { if (e.target === voile) quitter(); };
  voile.onkeydown = e => { if (e.key === "Escape") quitter(); };
  $("#mn-non", voile).onclick = quitter;
  const err = $("#mn-err", voile), boite = $("#mn-corps", voile);
  const erreurDe = m => { err.textContent = m; err.hidden = !m; };

  // ce qui empêche de passer à la fenêtre suivante
  function bloquant() {
    const e = etapes[i];
    if (e.cle === "des") {
      if (saisieVie) return choix.vie === "" || +choix.vie < 0 || +choix.vie > 999 ? `Entrez les ${nomVie} gagnés (0 à 999).` : "";
      for (const [k, g] of avecDe.entries()) {
        if (!faces(g)) return `La feuille n'a pas de ${nomDe(g).toLowerCase()}.`;
        const v = choix.des[k];
        if (v === "" || !Number.isInteger(+v) || +v < 1 || +v > faces(g)) return `Entrez le résultat (${nomDe(g)}) : de 1 à ${faces(g)}.`;
      }
    }
    if (e.cle === "rangs" && parPoints && !coutTu && depense() > dispo) return `Trop de rangs : ${depense()} points pour ${dispo}.`;
    if (e.cle === "etape" && !choix.etapes[e.etape.cle].trim()) return `${e.etape.nom} : à remplir.`;
    return "";
  }
  function majDes() {
    const t = $("#mn-total", voile);
    if (t) t.innerHTML = choix.des.every(v => v !== "") ? avecDe.map((g, k) => { const x = gainDe(k); return x.total === null ? "" : `${esc(g.nom)} gagnés : <b>${x.total}</b> <span class="hint">(${esc(x.detail)})</span>`; }).join("<br>") : "";
  }
  // le tableau des voies, comme sur la feuille : une colonne par voie, une ligne par rang ; les rangs
  // acquis en surbrillance, ceux choisis à ce niveau marqués, ceux qu'interdit le niveau grisés
  function grille() {
    const parBloc = boite.clientWidth && boite.clientWidth < 520 ? 2 : 3;
    const caps = F.voies.map(capacites);
    let html = "";
    for (let d = 0; d < F.voies.length; d += parBloc) {
      const idx = [...Array(parBloc).keys()].map(k => d + k);
      const nb = Math.max(...idx.filter(j => j < F.voies.length).map(j => rangMax(F.voies[j], j)));
      const cellule = (j, r) => {
        if (j >= F.voies.length) return `<div class="fp-vcase vide"></div>`;
        const v = F.voies[j], c = caps[j][r] || {}, rang = r + 1;
        if (rang > rangMax(v, j)) return `<div class="fp-vcase vide"></div>`;
        const etat = rang <= v.rang ? "acquise" : rang <= choix.vise[j] ? "choisie" : bloque(j, rang) ? "bloquee" : "";
        const aide = [c.nom || `Rang ${rang}`, c.texte, etat === "bloquee" ? `Ce rang ${demande(j, rang)}.` : parPoints && !coutTu && etat !== "acquise" ? `${coutRang(j, rang)} point${pluriel(coutRang(j, rang))}` : ""].filter(Boolean).join("\n");
        return `<button type="button" class="fp-vcase ${etat}" data-v="${j}" data-r="${r}" title="${esc(aide)}"${etat === "acquise" || etat === "bloquee" ? ` aria-disabled="true"` : ""}>${esc(c.nom || "")}</button>`;
      };
      html += `<div class="fp-vbloc" style="grid-template-columns:1.8em repeat(${idx.length},minmax(0,1fr))">
        <div class="fp-vcoin"></div>${idx.map(j => `<div class="fp-vtete">${j < F.voies.length ? esc(F.voies[j].nom) : ""}</div>`).join("")}
        <div class="fp-vcoin2"></div>${idx.map(j => `<div class="fp-vsous">${j < F.voies.length ? `rang ${F.voies[j].rang}${choix.vise[j] > F.voies[j].rang ? ` → <b>${choix.vise[j]}</b>` : ""}` : ""}</div>`).join("")}
        ${[...Array(nb).keys()].map(r => `<div class="fp-vrang">${r + 1}</div>${idx.map(j => cellule(j, r)).join("")}`).join("")}
      </div>`;
    }
    return `<div class="fp-voies">${html}</div>`;
  }
  function majRangs() {
    const g = $("#mn-grille", voile);
    if (g) g.innerHTML = grille();
    const p = $("#mn-points", voile);
    if (p && !coutTu) { p.textContent = `${depense()} / ${dispo} point${pluriel(dispo)}`; p.classList.toggle("fp-epuise", depense() > dispo); }
  }
  // une case touchée : on prend ce rang (et ceux d'avant), ou on y renonce s'il était choisi
  function toucher(j, r) {
    const v = F.voies[j], rang = r + 1, c = capacites(v)[r] || {};
    const d = $("#mn-detail", voile);
    if (d) d.innerHTML = `<b>${esc(c.nom || `Rang ${rang}`)}</b>${c.texte ? ` : ${esc(c.texte)}` : ""}`;
    if (rang <= v.rang) return;
    if (rang <= choix.vise[j]) choix.vise[j] = rang - 1;
    else {
      const refuse = [...Array(rang - v.rang).keys()].map(k => v.rang + k + 1).find(x => bloque(j, x));
      if (refuse) { erreurDe(`Le rang ${refuse} ${demande(j, refuse)}.`); return; }
      choix.vise[j] = rang;
    }
    erreurDe("");
    majRangs();
  }
  function peindre() {
    const e = etapes[i];
    $("#mn-fil", voile).innerHTML = `<span class="hint">Étape ${i + 1} sur ${etapes.length}</span> <b>${esc(e.titre)}</b>`;
    boite.innerHTML = (i === 0 ? accord : "") + (e.cle === "etape" ? corps.etape(e.etape) : corps[e.cle]());
    $("#mn-prec", voile).hidden = i === 0;
    $("#mn-oui", voile).textContent = e.cle === "recap" ? `Valider ${niveauEn(niveau, "le ")}` : "Suivant →";
    erreurDe("");
    boite.oninput = () => erreurDe(""); // une correction efface le message
    const bAccord = $("#mn-accorder", voile);
    if (bAccord) bAccord.onclick = async () => { if (await accorderNiveau(id, nom, !accorde, F.modifie, apres)) fermer(); };
    $$("[data-dv]", voile).forEach(x => x.oninput = () => { choix.des[+x.dataset.dv] = x.value; majDes(); });
    const pv = $("#mn-pv", voile);
    if (pv) pv.oninput = () => { choix.vie = pv.value; };
    const g = $("#mn-grille", voile);
    if (g) g.onclick = ev => { const x = ev.target.closest("[data-v][data-r]"); if (x) toucher(+x.dataset.v, +x.dataset.r); };
    $$("[data-etape]", voile).forEach(x => x.oninput = () => { choix.etapes[x.dataset.etape] = x.value; });
    majDes(); majRangs();
    ($("input, textarea", boite) || $("#mn-oui", voile)).focus();
  }
  $("#mn-prec", voile).onclick = () => { if (i > 0) { i--; peindre(); } };
  $("#mn", voile).onsubmit = async ev => {
    ev.preventDefault();
    const b = bloquant();
    if (b) { erreurDe(b); return; }
    if (etapes[i].cle !== "recap") { i++; peindre(); return; }
    const envoi = { rangs: F.voies.map((v, j) => ({ voie: j, rang: choix.vise[j] })).filter((x, j) => x.rang > F.voies[j].rang), modifie: F.modifie || undefined };
    if (avecDe.length) envoi.des = choix.des.map(Number);
    if (saisieVie) envoi.vie = +choix.vie;
    if (extra.length) envoi.etapes = Object.fromEntries(extra.map(e => [e.cle, choix.etapes[e.cle].trim()]));
    $("#mn-oui", voile).disabled = true;
    try {
      const r = await api("POST", joueur ? `/api/joueur/pj/${id}/niveau` : `/api/feuilles/${id}/niveau`, envoi);
      fermer();
      toast(`${joueur ? "Vous passez" : `${nom} passe`} ${niveauEn(r.niveau, "au ")} : ${texteMontee(r.montee, r.regles || R)}.`);
      apres?.(r);
    } catch (x) {
      erreurDe(x.status === 409 ? "La feuille a été modifiée ailleurs : fermez et recommencez." : x.message);
      $("#mn-oui", voile).disabled = false;
    }
  };
  peindre();
}

/** Accorde au PJ `id` le niveau suivant (`oui`), ou retire l'accord ; `apres(feuille)` une fois fait. */
export async function accorderNiveau(id, nom, oui, modifie, apres) {
  try {
    const r = await api("POST", `/api/feuilles/${id}/niveau/accorder`, { accorde: oui, modifie: modifie || undefined });
    toast(oui ? `${niveauN(r.niveau_accorde)} accordé : ${nom} fera ses choix depuis sa page.` : "Accord retiré.");
    apres?.(r);
    return true;
  } catch (e) { toast(e.message, true); return false; }
}

/** Annule la dernière montée du PJ `id` ; `apres(feuille)` une fois faite. */
export async function annulerMontee(id, modifie, apres) {
  try {
    const r = await api("POST", `/api/feuilles/${id}/niveau/annuler`, { modifie: modifie || undefined });
    toast(`Montée ${niveauEn(r.annulee.niveau, "au ")} annulée : retour ${niveauEn(r.niveau, "au ")}.`);
    apres?.(r);
  } catch (e) { toast(e.message, true); }
}
