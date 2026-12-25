// Effets de zone en combat : le choix des cibles, les vrais dés de chacune et le résultat à appliquer
// en une fois. Tout ce qui est du jeu vient de « combat » dans GET /api/pack ; le serveur juge.
import { $, $$, esc, toast } from "./ui.js";
import { propre, nomType } from "./regles.js";
import { maxZone, texteZone } from "./zone.js";
import { texteEffets } from "./des-pack.js";
import { texteRelance } from "./degats.js";

const signe = n => (n >= 0 ? "+" : "−") + Math.abs(n);
const empreinte = s => { let h = 0; for (let i = 0; i < s.length; i++) h = (h * 31 + s.charCodeAt(i)) | 0; return (h >>> 0).toString(36); };

/** Ce qui distingue l'effet de zone affiché d'un autre (les saisies en dépendent). */
export const signature = z => (z ? empreinte(JSON.stringify([z.att, z.attaque, z.cibles.map(l => [l.cible, l.evt, l.calc, l.sauvegarde?.calc])])) : "");

// Les saisies d'une cible ne dépendent que d'elle : une dépense sur une autre ne les efface pas.
const effet = z => empreinte(JSON.stringify([z.att, z.attaque, z.cibles.map(l => [l.cible, l.evt])]));
const signeCible = (z, l) => empreinte(JSON.stringify([z.att, z.attaque, l.cible, l.evt, l.calc, l.sauvegarde?.calc]));

/**
 * Les fonctions de l'écran de combat : st(), V, jetDe(cle), virtuel(c), foes(a, b), etats(c) (leurs
 * définitions), champDes, saisirDes, variantesDe, facesMax, depenses, patch.
 */
export function zoneCombat(E) {
  const { V, jetDe, virtuel, foes, champDes, saisirDes, variantesDe, facesMax, patch } = E;
  const sauvegardeDe = z => z.sauvegarde && V.sauvegardes.find(s => s.cle === z.sauvegarde);
  const defensesDe = (o, c) => (o.typ && !E.etats(c).some(e => e.critique_automatique) ? o.typ.defenses || [] : []);
  const candidats = o => {
    const st = E.st(), l = st.ordre.map(i => st.cbts[i]).filter(c => !o.typ || c.id !== o.att.id);
    return l.sort((x, y) => foes(o.att, y) - foes(o.att, x));
  };

  /* ---------------------------------------------------------- le choix des cibles
     o : {att, zone, typ (null : sans jet d'attaque), sel : Set, def : Map, variantes() de l'attaquant,
     refaire()} ; il est gardé sur la boîte, qui s'en sert quand on coche. */
  function cibles(box, o) {
    box.zone = o;
    const l = candidats(o), max = maxZone(o.zone), reel = !virtuel(o.att), p = box.id;
    for (const id of [...o.sel]) if (!l.some(c => c.id === id)) o.sel.delete(id);
    const n = o.sel.size, adversaires = l.filter(c => foes(o.att, c) && c.pv > 0), save = sauvegardeDe(o.zone);
    const saisie = (cle, c, nom) => `<label class="s">${esc(nom)}<input type="text" inputmode="numeric" id="${p}-${cle}-${esc(c.id)}" data-${cle}="${esc(c.id)}" aria-label="${esc(nom)} de ${esc(c.nom)}"></label>`;
    const ligne = c => {
      const coche = o.sel.has(c.id);
      let h = "";
      if (coche) {
        if (o.typ && o.zone.jet !== "commun" && reel) h += saisie("zn", c, "Dé d'attaque");
        const defs = defensesDe(o, c), choix = o.def.get(c.id) ?? defs[0]?.cle;
        if (defs.length > 1) h += `<label class="s">Défense<select data-zdef="${esc(c.id)}" id="${p}-zdef-${esc(c.id)}" aria-label="Défense de ${esc(c.nom)}">${defs.map(d => `<option value="${esc(d.cle)}"${d.cle === choix ? " selected" : ""}>${esc(d.nom)}</option>`).join("")}<option value=""${choix === "" ? " selected" : ""}>Aucune</option></select></label>`;
        if (defs.length && choix !== "" && !virtuel(c)) h += saisie("zo", c, `Dé de ${defs.find(d => d.cle === choix)?.nom || "défense"}`);
        if (save && !virtuel(c)) h += saisie("zs", c, "Dé de sauvegarde");
      }
      return `<li><label class="case"><input type="checkbox" data-zc="${esc(c.id)}" id="${p}-zc-${esc(c.id)}" data-keep="no"${coche ? " checked" : ""}${!coche && n >= max ? " disabled" : ""}> <span>${esc(c.nom)}${c.pv <= 0 ? " (à terre)" : ""} <small class="hint">${esc(E.camp(c))}</small></span></label>${h ? `<div class="zone-saisies">${h}</div>` : ""}</li>`;
    };
    patch(box, `<div class="zone-tete"><b>Cibles de la zone</b> <span class="zone-compte num${n > max ? " trop" : ""}">${n} / ${max}</span><span class="sp"></span>
        ${adversaires.length && adversaires.length <= max ? `<button type="button" class="ghost" data-ztous>Tous les adversaires</button>` : ""}
        ${n ? `<button type="button" class="ghost" data-zrien>Aucune</button>` : ""}</div>
      <p class="hint">${esc(texteZone(o.zone))}${n > max ? " · trop de cibles : décochez-en" : n === max ? " · maximum atteint" : ""}</p>
      <ul class="zone-liste">${l.map(ligne).join("")}</ul>`);
    // les champs des dés prennent la forme de leur jet
    for (const id of o.sel) {
      const c = E.st().cbts[id], champ = cle => box.querySelector(`[data-${cle}="${CSS.escape(id)}"]`);
      const a = champ("zn"), d = champ("zo"), s = champ("zs");
      if (a) champDes(a, jetDe(o.typ.jet), o.variantes(), facesMax(o.att, o.typ.jet, V.de || 20));
      if (d && jetDe(o.typ.jet_defense)) champDes(d, jetDe(o.typ.jet_defense), variantesDe(c, o.typ.jet_defense), facesMax(c, o.typ.jet_defense, 1000));
      if (s && jetDe(save.jet)) champDes(s, jetDe(save.jet), variantesDe(c, save.jet), facesMax(c, save.jet, 1000));
    }
  }

  /** Ce qui part avec l'action : {cibles, par_cible, saisies, opp_auto?} ; null : il manque quelque chose. */
  function lire(box) {
    const o = box.zone, st = E.st(), ids = candidats(o).map(c => c.id).filter(id => o.sel.has(id));
    if (!ids.length) { toast("Cochez au moins une cible."); box.querySelector("[data-zc]")?.focus(); return null; }
    if (ids.length > maxZone(o.zone)) { toast(`Cette zone vise ${maxZone(o.zone)} cibles au plus.`); return null; }
    const par = {}, saisies = {}, auto = ids.some(id => virtuel(st.cbts[id])), reel = !virtuel(o.att);
    const de = (id, k, v) => { (par[id] ||= {})[k] = v; };
    for (const id of ids) {
      const c = st.cbts[id], champ = cle => box.querySelector(`[data-${cle}="${CSS.escape(id)}"]`);
      const a = champ("zn"), d = champ("zo"), s = champ("zs"), defs = defensesDe(o, c);
      if (a) { const l = saisirDes(a, ` pour ${c.nom}`); if (!l) return null; de(id, "des", l); }
      if (defs.length > 1) de(id, "defense", o.def.get(id) ?? defs[0].cle);
      if (d) { const l = saisirDes(d, ` par ${c.nom}`); if (!l) return null; de(id, "des_opp", l); }
      // tout en vrais dés, la sauvegarde n'est due que si la cible est atteinte : le serveur le dit
      if (s && (s.value.trim() || !reel || auto)) { const l = saisirDes(s, ` par ${c.nom} (sauvegarde)`); if (!l) return null; saisies[id] = l; }
    }
    return { cibles: ids, par_cible: par, saisies, ...(auto ? { opp_auto: true } : {}) };
  }

  /** Les cases cochées et les défenses choisies, sous « racine ». */
  function ecouter(racine) {
    racine.addEventListener("change", e => {
      const box = e.target.closest("[data-zcibles]"), o = box?.zone;
      if (!o) return;
      const { zc, zdef } = e.target.dataset;
      if (zc) {
        if (!e.target.checked) o.sel.delete(zc);
        else if (o.sel.size < maxZone(o.zone)) o.sel.add(zc);
      } else if (zdef) o.def.set(zdef, e.target.value);
      else return;
      o.refaire();
    });
    racine.addEventListener("click", e => {
      const b = e.target.closest("[data-ztous],[data-zrien]"), o = b?.closest("[data-zcibles]")?.zone;
      if (!o) return;
      o.sel.clear();
      if (b.matches("[data-ztous]")) candidats(o).filter(c => foes(o.att, c) && c.pv > 0).slice(0, maxZone(o.zone)).forEach(c => o.sel.add(c.id));
      o.refaire();
    });
  }

  /* ---------------------------------------------------------- le résultat */
  const aDesDegats = z => !!(z.dm_expr || "").trim() || !!z.parts?.length;
  // ce que sa sauvegarde laisse à cette cible : un mode, « aucun » (rien), "" (tout)
  const issue = (z, l) => {
    const s = l.sauvegarde, x = s && z.sauvegarde.si_palier?.find(y => y.palier.cle === s.jet?.verdict?.cle);
    return x ? x.mode.cle : s?.reussi ? z.sauvegarde.si_reussie : "";
  };
  const poseEtat = (z, l) => !!z.etat && issue(z, l) !== "aucun";
  const aEncaisser = l => { const e = l.encaissement; return !!e && !e.fait && !e.passe && !e.impossible; };
  const agit = (z, l) => l.touche && (aDesDegats(z) || poseEtat(z, l) || !!z.soin);
  const attend = l => !!l.degats_parts?.length && l.final == null;
  // ce que la table doit faire de ses dés pour un critique : "" rien de particulier
  const critique = (z, l) => {
    const d = z.type && l.jet?.verdict?.degats;
    return [!d ? "" : d.sur === "max" ? "dés au maximum" : d.sur === "des" && d.facteur !== 1 ? `dés × ${d.facteur}` : "", d ? texteRelance(d) : "", l.dm_plus && issue(z, l) !== "aucun" ? `${l.dm_plus} en plus` : ""].filter(Boolean).join(", ");
  };
  // sans formule de dégâts, un montant peut se saisir sur toute cible atteinte
  const agira = z => z.cibles.some(l => agit(z, l) || attend(l) || l.effets?.length || (l.touche && !aDesDegats(z)));
  /** L'effet affiché attend encore « Appliquer à tous » ou « Ignorer ». */
  const enAttente = () => { const st = E.st(), z = st?.zone; return !!z && !z.applique && !st.termine && agira(z); };
  // les cibles dont le serveur a réclamé les dégâts à part, pour l'effet affiché
  let reclamees = { sig: "", ids: new Set() };
  const reclamee = (z, l) => reclamees.sig === effet(z) && reclamees.ids.has(l.cible);
  /** Le refus du serveur nomme-t-il une cible qui attend ses dés ? Sa saisie s'ouvre alors. */
  function reclamer(message) {
    const z = E.st().zone;
    if (!z) return false;
    const sig = effet(z), { communs } = partage(z);
    const l = communs.filter(x => message.includes(x.nom)).sort((a, b) => b.nom.length - a.nom.length)[0];
    if (!l) return false;
    if (reclamees.sig !== sig) reclamees = { sig, ids: new Set() };
    reclamees.ids.add(l.cible);
    return true;
  }
  /** Les lignes qui attendent leurs propres dés ; les autres partagent la saisie commune. */
  function partage(z) {
    const attentes = z.cibles.filter(attend), sortes = new Set(attentes.map(l => critique(z, l)));
    const siens = attentes.filter(l => z.degats === "chaque" || (sortes.size > 1 && critique(z, l)) || reclamee(z, l));
    return { attentes, siens, communs: attentes.filter(l => !siens.includes(l)) };
  }
  const nomPart = x => x.nom || (x.type_degats ? nomType(x.type_degats) : "Sans type");
  const consigne = (z, l) => {
    const d = z.type && l.jet?.verdict?.degats;
    return [critique(z, l) ? `critique : ${critique(z, l)}` : d?.sur === "total" && d.facteur > 1 ? `critique : total × ${d.facteur} (l'application le compte)` : "",
      l.dm_jet ? `le jet ajoute ${signe(l.dm_jet)}` : "", l.retire ? `${V.reduction || "réduction"} ${l.retire}` : ""].filter(Boolean).join(" · ");
  };
  // les parts à saisir : celles du coup, et les dés en plus du palier
  const partsDe = l => [...l.degats_parts, ...(l.dm_plus ? [{ nom: "En plus", dm: l.dm_plus }] : [])];
  const champsParts = (id, parts) => parts.map((x, i) => `<label class="s">${esc(nomPart(x))} <small>${esc(x.a_lancer || x.dm || "sans formule")}</small><input type="number" min="0" id="${id}-${i}" data-zv="${i}" inputmode="numeric"></label>`).join("");
  const suite = (l, sep) => (l?.length ? sep + esc(l.join(", ")) : "");

  function detail(z, l) {
    const reduction = V.reduction || "réduction", parts = l.degats_parts || [];
    if (!l.touche || attend(l) || !aDesDegats(z)) return "";
    const net = l.encaissement?.avant ?? l.final;
    const fin = l.brut != null && net !== l.brut ? (l.final === 0 && issue(z, l) === "aucun" ? ` → aucun dégât` : ` − ${esc(reduction)} ${l.brut - net} = ${net}`) : "";
    if (parts.some(x => x.apres != null)) return parts.map(x => `<div class="calc dg-subie">${esc(nomPart(x))} ${x.brut}${(x.modes || []).map(m => `, ${esc(m.nom)}${m.valeur ? ` ${m.valeur}` : ""} → ${m.apres}`).join("")}${x.des && x.des !== String(x.brut) ? ` <small>(${esc(x.des)})</small>` : ""}</div>`).join("")
      + `<div class="calc">Total ${l.brut}${fin}</div>`;
    return l.brut != null ? `<div class="calc">DM ${esc(l.dm_detail)} = ${l.brut}${fin}</div>` : "";
  }

  // une cible qui a encaissé, ou passé : son coup ne se rejoue plus
  const regle = l => !!l.encaissement && !l.encaissement.auto && !!(l.encaissement.fait || l.encaissement.passe);

  function ligne(z, l, siens) {
    const sig = signeCible(z, l), st = E.st(), t = st.cbts[l.cible], a = st.cbts[z.att], s = l.sauvegarde, d = l.defense, ouvert = !z.applique && !st.termine;
    const titre = { hit: "Touché", crit: "Coup critique !", miss: st.evts?.[l.evt - 1]?.ec ? "Échec critique" : "Raté" }[l.verdict];
    const verdict = z.type ? (l.contree ? `Contré : ${d.nom}` : l.palier || titre) : s ? (s.reussi ? "Sauvegarde réussie" : "Sauvegarde ratée") : "Atteint";
    const total = l.applique != null ? `${l.applique} DM appliqués${l.jauge ? ` (${l.jauge})` : ""}` : !l.touche ? "" : attend(l) ? "dés à saisir" : aDesDegats(z) && l.final != null ? `${l.final} DM` : "";
    const bon = z.type ? (l.touche ? "hit" : "miss") : s?.reussi ? "miss" : "hit";
    let h = `<li class="zone-ligne ${bon}" data-zl="${esc(l.cible)}"><div class="zl-tete"><b>${esc(l.nom)}</b> <span class="zl-verdict">${esc(verdict)}${l.localisation ? ` · ${esc(l.localisation)}` : ""}</span><span class="zl-total num">${esc(total)}</span></div>`;
    if (z.type) h += `<div class="calc">${esc(l.calc)}${l.calc.includes(", avec ") ? "" : suite(l.variantes, " · ")}${l.annulees?.length ? ` · s'annulent : ${esc(l.annulees.join(" et "))}` : ""}</div>`;
    if (d) h += `<div class="calc">${esc(d.nom)} : ${esc(d.jet.calc)} · ${esc(d.jet.palier)}</div>`;
    if (s) h += `<div class="calc">${esc(z.sauvegarde.nom)} : ${esc(s.calc)} · ${esc(s.palier)}${s.calc.includes(", avec ") ? "" : suite(s.variantes, " · ")}</div>`;
    h += detail(z, l);
    if (l.sans_dm) h += `<div class="calc">Pas de formule de dégâts.</div>`;
    if (z.soin && l.touche) h += `<div class="calc">${z.applique ? "Soigné de" : "Soin"} ${l.soin || 0}</div>`;
    if (z.etat && poseEtat(z, l) && l.touche) h += `<div class="calc">${z.applique ? "État posé" : "État"} : ${esc(z.etat)}</div>`;
    if (attend(l)) {
      const c = consigne(z, l);
      if (c) h += `<div class="calc">${esc(c)}</div>`;
      if (siens && ouvert) h += `<div class="dmrow des parts">${champsParts(`zv-${sig}-${esc(l.cible)}`, partsDe(l))}</div>`;
    } else if (l.encaissement) h += E.encaissement(l, t, ouvert);
    if (!attend(l) && !aEncaisser(l) && ouvert && l.touche && (!aDesDegats(z) || l.final != null)) {
      h += `<label class="zl-montant">DM à appliquer${l.jauge ? ` (${esc(l.jauge)})` : ""}<input type="number" min="0" id="zm-${sig}-${esc(l.cible)}-${l.final}" data-zm="${esc(l.cible)}" value="${l.final ?? ""}" inputmode="numeric" aria-label="Dégâts à appliquer à ${esc(l.nom)}"></label>`;
    }
    if (ouvert && z.type) {
      if (l.verdict === "miss") h += E.depenses(l.permises, l.jet, "zDepCible", a, l.contree, l.cible);
      // une dépense qui la ferait toucher lance sa sauvegarde : en vrais dés, elle se saisit d'abord
      const save = z.sauvegarde && V.sauvegardes.find(x => x.cle === z.sauvegarde.cle);
      if (z.dm_reel && save && !l.touche && t && !virtuel(t) && (l.permises?.length || z.permises?.length)) h += `<label class="zl-montant">Sa sauvegarde, si la dépense la touche<input type="text" inputmode="numeric" id="zd-${sig}-${esc(l.cible)}" data-zd="${esc(l.cible)}" aria-label="Dé de sauvegarde de ${esc(l.nom)}"></label>`;
    }
    if (l.effets?.length) h += `<div class="calc">${l.effets_faits ? "Appliqué" : "Avec « Appliquer à tous »"} : ${esc(texteEffets(l.effets))}</div>`;
    if (l.effets_coup?.length) h += `<div class="calc">${z.applique ? "Appliqué" : "Avec « Appliquer à tous »"} : ${esc(texteEffets(l.effets_coup))}</div>`;
    if (l.table && !st.termine) h += `<button type="button" class="petit" data-a="table" data-cle="${esc(l.table.cle)}" data-id="${esc(l.cible)}" data-att="${esc(z.att)}">Lancer la table « ${esc(l.table.nom)} »</button>`;
    if (ouvert && s && !s.reussi && l.touche && !regle(l)) h += E.depenses(s.permises, s.jet, "zDepSauv", t, false, l.cible);
    return h + `</li>`;
  }

  /** Dessine etat.zone dans « box » ; appliquee ou non. */
  function resultat(box) {
    const st = E.st(), z = st.zone, a = st.cbts[z.att], sig = signature(z), s = z.sauvegarde, ouvert = !z.applique && !st.termine;
    const { siens, communs } = partage(z), n = z.cibles.length;
    const reussie = s && (s.si_reussie === "aucun" ? "aucun dégât" : s.si_reussie_nom || s.si_reussie);
    const jet = z.type && z.jet === "commun" ? `un seul jet pour toutes (${z.cibles[0].nat} au dé)` : "";
    let h = `<div class="result zone-res" data-sig="${sig}"><div class="verdict">${esc(z.attaque)} <small>· zone</small></div>
      <div class="calc">${[esc(a?.nom || "?"), `${n} cible${n > 1 ? "s" : ""}`, jet, s ? `${esc(s.nom)}, difficulté ${s.difficulte}, réussie : ${esc(reussie)}${(s.si_palier || []).map(x => `, ${esc(x.palier.nom || x.palier.cle)} : ${esc(x.mode.nom)}`).join("")}` : ""].filter(Boolean).join(" · ")}</div>
      ${z.avertissement ? `<div class="warnbox">${esc(z.avertissement)}</div>` : ""}`;
    if (ouvert && z.permises?.length && !z.cibles.some(regle) && z.cibles.some(l => l.verdict === "miss")) h += E.depenses(z.permises, z.cibles[0].jet, "zDep", a, true);
    if (ouvert && communs.length) {
      const c = communs[0], quoi = communs.every(l => critique(z, l)) ? `, ${critique(z, c)}` : "";
      h += `<div class="zone-communs"><div class="calc">Dégâts à lancer une fois${siens.length ? ` pour ${communs.map(l => esc(l.nom)).join(", ")}` : ""}${esc(quoi)}</div>
        <div class="dmrow des parts">${champsParts(`zv-${effet(z)}-commun`, partsDe(c))}</div></div>`;
    }
    h += `<ol class="zone-lignes">${z.cibles.map(l => ligne(z, l, siens.includes(l))).join("")}</ol>`;
    const agissent = agira(z), restent = ouvert ? z.cibles.filter(aEncaisser) : [];
    if (z.applique) reclamees = { sig: "", ids: new Set() };
    h += `<div class="zone-actions">${ouvert && agissent ? `${restent.length ? `<span class="hint">Reste à régler : ${restent.map(l => esc(l.nom)).join(", ")}.</span>` : `<button type="button" class="primary big" data-a="zAppliquer">Appliquer à tous</button>`}<button type="button" class="ghost" data-a="skipDm">Ignorer</button>` : ""}
      ${z.applique ? `<span class="hint">Appliqué.</span>` : ""}
      ${z.applique || !agissent || st.termine ? `<button type="button" class="${z.applique ? "primary" : ""}" data-a="zFermer">Nouvelle attaque</button>` : ""}</div></div>`;
    const nouveau = box.querySelector(".zone-res")?.dataset.sig !== sig;
    patch(box, h);
    if (nouveau) box.querySelector(".zone-res").scrollIntoView({ block: "nearest" });
  }

  /** L'action « appliquer_dm » de la zone affichée ; null : il manque une saisie. */
  function appliquer(box) {
    const z = E.st().zone, { attentes, siens, communs } = partage(z), par = {};
    const de = (id, k, v) => { (par[id] ||= {})[k] = v; };
    const lireParts = (prefixe, parts, qui) => {
      const champs = parts.map((x, i) => box.querySelector("#" + CSS.escape(`${prefixe}-${i}`)));
      const vide = champs.findIndex(i => !i || i.value === "" || +i.value < 0);
      if (vide >= 0) { champs[vide]?.focus(); toast(`Saisissez les dés de dégâts « ${nomPart(parts[vide])} »${qui} lancés à la table.`); return null; }
      return champs.map(i => Math.floor(+i.value));
    };
    let valeurs;
    if (communs.length) { valeurs = lireParts(`zv-${effet(z)}-commun`, partsDe(communs[0]), ""); if (!valeurs) return null; }
    for (const l of siens) {
      const v = lireParts(`zv-${signeCible(z, l)}-${l.cible}`, partsDe(l), ` pour ${l.nom}`);
      if (!v) return null;
      de(l.cible, "valeurs", v);
    }
    for (const i of $$("[data-zm]", box)) {
      if (i.value === "") continue;
      if (+i.value < 0) { i.focus(); toast("Des dégâts ne peuvent pas être négatifs."); return null; }
      de(i.dataset.zm, "montant", Math.floor(+i.value));
    }
    return { type: "appliquer_dm", par_cible: par, ...(attentes.length ? { cle: "des", ...(valeurs ? { valeurs } : {}) } : {}) };
  }

  /** Une dépense : sur le jet commun (zDep), sur celui d'une cible, ou sur la sauvegarde d'un PJ. */
  function depense(box, quoi, cle, id) {
    if (quoi === "zDepSauv") return { type: "depense", sur: "sauvegarde", id, cle };
    const st = E.st(), saisies = {};
    let auto = false;
    for (const i of $$("[data-zd]", box)) {
      if (quoi === "zDepCible" && i.dataset.zd !== id) continue;
      if (!i.value.trim()) continue;
      const l = saisirDes(i, ` par ${st.cbts[i.dataset.zd]?.nom} (sauvegarde)`);
      if (!l) return null;
      saisies[i.dataset.zd] = l;
    }
    if (st.zone.dm_reel) auto = st.zone.cibles.some(l => !l.touche && (quoi !== "zDepCible" || l.cible === id) && virtuel(st.cbts[l.cible]));
    return { type: "depense", cle, ...(id ? { id } : {}), saisies, ...(auto ? { opp_auto: true } : {}) };
  }

  return { cibles, enAttente, lire, ecouter, resultat, appliquer, depense, reclamer };
}
