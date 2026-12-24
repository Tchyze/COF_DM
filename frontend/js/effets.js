// Effets des objets et des capacités qu'on utilise (1.7.0) : la saisie d'un effet (immédiat,
// bonus ou malus temporaires, effet récurrent, durée), celle de l'utilisation d'un objet
// (consommation, charges), et leur texte en clair. Aucune valeur du jeu n'est écrite ici : les
// repos viennent du pack système de l'univers, tout le reste est saisi par le MJ.
import { $, $$, esc } from "./ui.js";
import { lirePack, packLu, cibles, nomCible, court, estResistance, montantBonus } from "./regles.js";
import { selectBonus, remplirBonus } from "./degats.js";

const DUREES = { rounds: "rounds", combat: "jusqu'à la fin du combat", repos: "jusqu'au prochain repos", jour: "jusqu'au Nouveau jour", main: "jusqu'à ce que le MJ l'arrête" };
const CONSOS = { exemplaire: "Un exemplaire en moins", charges: "Une charge en moins", illimite: "Sans limite" };

const signe = n => (n >= 0 ? "+" : "−") + Math.abs(n);
const opts = (liste, v) => liste.map(([k, n]) => `<option value="${esc(k)}"${k === v ? " selected" : ""}>${esc(n)}</option>`).join("");

/** Les repos des règles de l'univers ([] sans règles) ; une fois lus, les textes s'en servent. */
export const reposDesRegles = () => lirePack().then(p => p?.repos || []);

const nomRepos = (cle, repos) => (repos || packLu()?.repos || []).find(r => r.cle === cle)?.nom || cle;

/** Une durée en clair (« 3 rounds », « jusqu'au repos « Halte » »). restant : rounds restants. */
export function texteDuree(d, repos, restant) {
  if (!d) return "";
  if (d.genre === "rounds") { const n = restant ?? d.rounds; return `${n} round${n > 1 ? "s" : ""}`; }
  if (d.genre === "repos" && d.repos) return `jusqu'au repos « ${nomRepos(d.repos, repos)} »`;
  return DUREES[d.genre] || d.genre;
}

const texteImmediat = i => `${i.perte ? "retire" : "rend"} ${i.formule} ${nomCible(i.cible)}`;

/** Un bonus en clair (« FOR +2 », « DEF +1 × rang + niveau »). */
export function texteBonus(b) {
  if (b.formule != null) return `${nomCible(b.cible)} ${b.formule}`;
  return `${nomCible(b.cible)}${montantBonus(b.cible, b.valeur || 0)}${b.par_rang ? " × rang" : ""}${b.niveau ? " + niveau" : ""}${b.carac ? ` + mod. ${nomCible("carac." + b.carac)}` : ""}`;
}

/** Un effet en clair (« rend 1d8+3 PV ; FOR +2, jusqu'au prochain repos »). */
export function texteEffet(e, repos) {
  if (!e) return "";
  const l = (e.immediat || []).map(texteImmediat);
  const b = (e.bonus || []).map(texteBonus);
  if (e.recurrent) b.push(texteImmediat(e.recurrent) + " à chaque tour");
  if (b.length) l.push(`${b.join(", ")}, ${texteDuree(e.duree, repos)}`);
  return l.join(" ; ");
}

/** L'utilisation d'un objet en clair. */
export function texteUtilisation(u, repos) {
  if (!u) return "";
  let conso = { exemplaire: "un exemplaire par utilisation", illimite: "sans limite" }[u.conso] || "";
  const c = u.charges;
  if (u.conso === "charges" && c) {
    conso = `charges : ${c.restantes} / ${c.max}`;
    if (c.recharge === "jour") conso += ", rechargées au Nouveau jour";
    else if (c.recharge === "repos") conso += ", rechargées au repos";
    else if (c.recharge?.startsWith("repos:")) conso += `, rechargées au repos « ${nomRepos(c.recharge.slice(6), repos)} »`;
    else if (c.vide) conso += ", reste vide à la fin";
  }
  const t = texteEffet(u.effet, repos);
  return t ? `${t} (${conso})` : conso;
}

/** Un effet actif (sur la feuille) en clair : ses bonus figés, l'arme visée, l'effet récurrent. */
export function texteActif(a) {
  const l = (a.bonus || []).map(b => `${b.cible.startsWith("arme.") && a.arme ? (b.cible === "arme.attaque" ? "ATK" : "DM") : b.nom || nomCible(b.cible)}${montantBonus(b.cible, b.valeur)}${b.cible.startsWith("arme.") && a.arme ? ` (${a.arme.nom})` : ""}`);
  if (a.recurrent) l.push(texteImmediat(a.recurrent) + " à chaque tour");
  return l.join(", ");
}

// ---------------------------------------------------------------- saisie d'un effet

/**
 * Saisie d'un effet dans `conteneur`. capacite : les bonus peuvent valoir × rang (rang atteint dans
 * la voie). immediat : false pour ne saisir que ce qui dure (effet posé à la main). fixe : des valeurs
 * seulement (ni niveau ni caractéristique : effet sur un PNJ ou un monstre en combat) ; durees : les
 * genres de durée proposés (tous par défaut). valeur() : null si rien.
 */
export function editeurEffet(conteneur, valeur, { capacite = false, immediat = true, fixe = false, durees = null, auChangement } = {}) {
  const v = valeur || {};
  // les cibles viennent du pack : la cible déjà choisie reste proposée même s'il ne la connaît pas
  const choixCibles = () => cibles({ effet: true, fixe });
  const choixRessources = () => (packLu()?.ressources || []).map(x => [x.cle, court(x)]);
  const vie = () => { const l = packLu()?.ressources || []; return (l.find(x => x.role === "vie") || l[0])?.cle || ""; };
  const avec = (liste, k) => (!k || liste.some(([x]) => x === k) ? liste : [...liste, [k, nomCible(k)]]);
  const caracs = k => avec([["", "+ mod. : aucun"], ...(packLu()?.caracteristiques || []).map(c => [c.cle, `+ mod. ${court(c)}`])], k);
  const selCible = (attr, label, liste, k) => `<select ${attr} aria-label="${label}">${opts(avec(liste, k), k)}</select>`;
  const ligneImm = (i = { cible: vie(), formule: "", perte: false }) => `<div class="ef-imm ligne">
      <select data-i="perte" aria-label="Rendre ou retirer">${opts([["", "Rend"], ["1", "Retire"]], i.perte ? "1" : "")}</select>
      <input data-i="formule" value="${esc(i.formule || "")}" placeholder="5 ou 1d8+3" aria-label="Valeur ou formule de dés" style="width:9em">
      ${selCible('data-i="cible"', "Ressource", choixRessources(), i.cible)}
      <button type="button" class="ghost petit" data-retirer aria-label="Retirer">✕</button></div>`;
  const selBonus = k => selectBonus('data-b="cible" aria-label="Ce qui change"', avec(choixCibles(), k), k);
  const ligneBonus = (b = { cible: choixCibles()[0]?.[0] || "", valeur: 1 }) => b.formule != null ? `<div class="ef-bonus ligne">
      ${selBonus(b.cible)}
      <input data-b="formule" value="${esc(b.formule)}" aria-label="Formule du bonus" style="width:14em">
      <button type="button" class="ghost petit" data-retirer aria-label="Retirer">✕</button></div>` : `<div class="ef-bonus ligne">
      ${selBonus(b.cible)}
      <input data-b="valeur" type="number" min="-20" max="20" value="${esc(b.valeur ?? 0)}" aria-label="Bonus (négatif : malus)" style="width:5em">
      ${capacite ? `<label class="hint"><input type="checkbox" data-b="par_rang"${b.par_rang ? " checked" : ""}> × rang</label>` : ""}
      ${fixe ? "" : `<label class="hint"><input type="checkbox" data-b="niveau"${b.niveau ? " checked" : ""}> + niveau</label>
      <select data-b="carac" aria-label="Plus le modificateur de">${opts(caracs(b.carac), b.carac || "")}</select>`}
      <button type="button" class="ghost petit" data-retirer aria-label="Retirer">✕</button></div>`;
  // les listes déjà dessinées, remplies une fois le pack lu (la valeur choisie reste)
  const remplir = () => {
    $$("[data-i=cible], [data-r=cible]", conteneur).forEach(s => { const k = s.value || vie() || ""; s.innerHTML = opts(avec(choixRessources(), k), k); });
    $$("[data-b=cible]", conteneur).forEach(s => { const k = s.value || choixCibles()[0]?.[0] || ""; remplirBonus(s, avec(choixCibles(), k), k); });
    $$("[data-b=carac]", conteneur).forEach(s => { const k = s.value; s.innerHTML = opts(caracs(k), k); });
  };
  const r = v.recurrent, d = v.duree || { genre: "combat" };
  conteneur.innerHTML = `<div class="colonne ef-editeur" style="gap:6px">
      ${immediat ? `<div><b class="hint">Tout de suite</b> <span class="hint">ressource rendue (soin) ou retirée</span></div>
      <div class="colonne" data-liste="imm" style="gap:4px">${(v.immediat || []).map(ligneImm).join("")}</div>
      <div><button type="button" class="petit" data-ajout="imm">＋ Effet immédiat</button></div>` : ""}
      <div><b class="hint">Pendant un temps</b> <span class="hint">bonus ou malus (valeur négative) ; l'arme se choisit à l'utilisation</span></div>
      <div class="colonne" data-liste="bonus" style="gap:4px">${(v.bonus || []).map(ligneBonus).join("")}</div>
      <div><button type="button" class="petit" data-ajout="bonus">＋ Bonus ou malus</button></div>
      <div class="ligne ef-rec"><label class="t-coche"><input type="checkbox" data-r="on"${r ? " checked" : ""}> À chaque tour du porteur</label>
        <select data-r="perte" aria-label="Rendre ou retirer">${opts([["", "rend"], ["1", "retire"]], r?.perte ? "1" : "")}</select>
        <input data-r="formule" value="${esc(r?.formule || "")}" placeholder="1d4" aria-label="Valeur ou formule de dés" style="width:7em">
        ${selCible('data-r="cible"', "Ressource", choixRessources(), r?.cible || vie())}</div>
      <div class="ligne ef-duree"><label class="champ"><span>Durée</span><select data-d="genre">${opts(Object.entries(DUREES).filter(([k]) => !durees || durees.includes(k)).map(([k, n]) => [k, k === "rounds" ? "un nombre de rounds" : n]), d.genre)}</select></label>
        <label class="champ" data-si="rounds"><span>Rounds</span><input data-d="rounds" type="number" min="1" max="999" value="${esc(d.rounds || 3)}" style="width:6em"></label>
        <label class="champ" data-si="repos"><span>Repos</span><select data-d="repos"><option value="">n'importe lequel</option></select></label></div>
      <p class="hint" data-si="rounds">En rounds, il ne compte qu'en combat, à la fin du tour du porteur, et prend fin avec le combat ; posé hors combat, il attend le prochain.</p>
    </div>`;
  const genre = $("[data-d=genre]", conteneur);
  const montrer = () => $$("[data-si]", conteneur).forEach(x => { x.hidden = x.dataset.si !== genre.value; });
  montrer();
  reposDesRegles().then(l => {
    remplir();
    const sel = $("[data-d=repos]", conteneur);
    sel.insertAdjacentHTML("beforeend", l.map(x => `<option value="${esc(x.cle)}">${esc(x.nom)}</option>`).join("")
      + (d.repos && !l.some(x => x.cle === d.repos) ? `<option value="${esc(d.repos)}">${esc(d.repos)}</option>` : ""));
    sel.value = d.repos || "";
  });
  conteneur.addEventListener("click", e => {
    const ajout = e.target.closest("[data-ajout]");
    if (ajout) {
      $(`[data-liste=${ajout.dataset.ajout}]`, conteneur).insertAdjacentHTML("beforeend", ajout.dataset.ajout === "imm" ? ligneImm() : ligneBonus());
      auChangement?.();
    }
    const ret = e.target.closest("[data-retirer]");
    if (ret && conteneur.contains(ret) && ret.closest(".ef-imm, .ef-bonus")) { ret.closest(".ef-imm, .ef-bonus").remove(); auChangement?.(); }
  });
  genre.addEventListener("change", montrer);
  return {
    valeur() {
      const imm = $$(".ef-imm", conteneur).map(x => ({ cible: $("[data-i=cible]", x).value, formule: $("[data-i=formule]", x).value.trim(), perte: !!$("[data-i=perte]", x).value || undefined })).filter(i => i.cible && i.formule);
      const bonus = $$(".ef-bonus", conteneur).map(x => $("[data-b=formule]", x) ? { cible: $("[data-b=cible]", x).value, formule: $("[data-b=formule]", x).value } : ({ cible: $("[data-b=cible]", x).value, valeur: +$("[data-b=valeur]", x).value || 0,
        par_rang: $("[data-b=par_rang]", x)?.checked || undefined, niveau: $("[data-b=niveau]", x)?.checked || undefined, carac: $("[data-b=carac]", x)?.value || undefined }))
        .filter(b => b.cible && (b.formule || b.valeur || b.niveau || b.carac || estResistance(b.cible)));
      const rec = $("[data-r=on]", conteneur).checked && $("[data-r=cible]", conteneur).value && $("[data-r=formule]", conteneur).value.trim()
        ? { cible: $("[data-r=cible]", conteneur).value, formule: $("[data-r=formule]", conteneur).value.trim(), perte: !!$("[data-r=perte]", conteneur).value || undefined } : undefined;
      const e = {};
      if (imm.length) e.immediat = imm;
      if (bonus.length) e.bonus = bonus;
      if (rec) e.recurrent = rec;
      if (bonus.length || rec) {
        e.duree = { genre: genre.value };
        if (genre.value === "rounds") e.duree.rounds = Math.max(1, Math.trunc(+$("[data-d=rounds]", conteneur).value || 1));
        if (genre.value === "repos" && $("[data-d=repos]", conteneur).value) e.duree.repos = $("[data-d=repos]", conteneur).value;
      }
      return Object.keys(e).length ? e : null;
    },
  };
}

/** Saisie de l'utilisation d'un objet : consommation, charges, effet. valeur() : null si rien. */
export function editeurUtilisation(conteneur, valeur, auChangement) {
  const v = valeur || {}, c = v.charges || { restantes: 1, max: 1 };
  conteneur.innerHTML = `<div class="colonne ef-util" style="gap:6px">
      <div class="ligne"><label class="champ"><span>Quand on l'utilise</span><select data-u="conso">${opts(Object.entries(CONSOS), v.conso || "exemplaire")}</select></label></div>
      <div class="ligne ef-charges" data-si-conso="charges">
        <label class="champ"><span>Charges</span><span class="ligne" style="gap:4px"><input data-c="restantes" type="number" min="0" max="999" value="${esc(c.restantes)}" aria-label="Charges restantes" style="width:5em"> / <input data-c="max" type="number" min="1" max="999" value="${esc(c.max)}" aria-label="Charges au plus" style="width:5em"></span></label>
        <label class="champ"><span>Recharge</span><select data-c="recharge"><option value="">jamais</option><option value="jour">au Nouveau jour</option><option value="repos">à n'importe quel repos</option></select></label>
        <label class="t-coche" data-si-recharge=""><input type="checkbox" data-c="vide"${c.vide ? " checked" : ""}> À 0, reste dans l'inventaire, vide <small>(sinon il disparaît)</small></label>
      </div>
      <div data-effet></div></div>`;
  const conso = $("[data-u=conso]", conteneur), recharge = $("[data-c=recharge]", conteneur);
  const montrer = () => {
    $("[data-si-conso]", conteneur).hidden = conso.value !== "charges";
    $("[data-si-recharge]", conteneur).hidden = recharge.value !== "";
  };
  reposDesRegles().then(l => {
    recharge.insertAdjacentHTML("beforeend", l.map(x => `<option value="repos:${esc(x.cle)}">au repos « ${esc(x.nom)} »</option>`).join("")
      + (c.recharge?.startsWith("repos:") && !l.some(x => `repos:${x.cle}` === c.recharge) ? `<option value="${esc(c.recharge)}">${esc(c.recharge)}</option>` : ""));
    recharge.value = c.recharge || "";
    montrer();
  });
  montrer();
  conteneur.addEventListener("change", montrer);
  const effet = editeurEffet($("[data-effet]", conteneur), v.effet, { auChangement });
  return {
    valeur() {
      const u = { conso: conso.value, effet: effet.valeur() || undefined };
      if (u.conso === "charges") {
        const max = Math.max(1, Math.trunc(+$("[data-c=max]", conteneur).value || 1));
        u.charges = { max, restantes: Math.min(max, Math.max(0, Math.trunc(+$("[data-c=restantes]", conteneur).value || 0))),
          recharge: recharge.value || undefined, vide: (!recharge.value && $("[data-c=vide]", conteneur).checked) || undefined };
      }
      return u.effet || u.conso !== "exemplaire" ? u : null;
    },
  };
}
