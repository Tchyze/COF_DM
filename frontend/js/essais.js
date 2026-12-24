// Les tests et les tables du pack hors combat : le formulaire d'un test (partagé par le combat, le panneau
// de dés du MJ et la page des joueurs), ce que montre un test lancé, et la partie « Tests et tables » du
// panneau de dés. Le serveur lance et juge ; rien n'est calculé ici.
import { $, $$, esc, api, toast } from "./ui.js";
import { propre, packLu, lirePack, reglesCombat } from "./regles.js";
import { casesVariantes, variantesCochees } from "./demandes.js";
import { champsParametres, lireParametres, choixDes, desSortis, lireChoix, lireFaces, poserFaces, poserRelances, lireRelances, texteEffets, vueReserves } from "./des-pack.js";
import { lireDes, desASaisir } from "./jets-choix.js";

const AUTRE = "\u0001autre";

/**
 * Le formulaire d'un test dans « box ». x : { tests, competences, caracs: [{cle, nom}], jet(cle), libres:
 * [nom], valeurs (celles du personnage ; null : inconnues), mj, id (préfixe des champs), variantesDe(cle du
 * jet) : celles que ses états cochent d'avance }. Il se refait en
 * gardant ce qui est saisi. Rend { corps(), test() } : corps() lit la saisie (null : elle est incomplète, et c'est dit).
 */
export function formulaireTest(box, x) {
  const id = x.id || "ft", v = x.valeurs, el = k => $(`#${id}-${k}`, box);
  const connue = (c, val) => (val == null ? "" : ` (${val})`);
  const comps = (x.competences || []).map(c => [c.cle, c.nom, propre(v, "comp." + c.cle)]);
  const options = l => l.map(([k, n, val]) => `<option value="${esc(k)}">${esc(n)}${connue(k, val)}</option>`).join("");
  const caracs = (x.caracs || []).map(c => [c.cle, c.nom, propre(v, "mod." + c.cle) ?? propre(v, "carac." + c.cle)]);
  const libres = (x.libres || []).map(n => [n, n, propre(v, "libre." + n)]);
  const cle = JSON.stringify([x.tests, comps, caracs, libres, x.mj, !!v]);
  if (box.dataset.cle !== cle) {
    const avant = Object.fromEntries($$("[id]", box).filter(i => "value" in i).map(i => [i.id, i.value]));
    box.dataset.cle = cle;
    box.innerHTML = `<div class="row">
        ${x.tests.length > 1 ? `<label>Test<select id="${id}-test">${options(x.tests.map(t => [t.cle, t.nom]))}</select></label>` : `<input type="hidden" id="${id}-test" value="${esc(x.tests[0].cle)}">`}
        <label data-comp>Sur<select id="${id}-comp">${comps.length ? options(comps) : ""}${options(libres)}${x.mj ? `<option value="${AUTRE}">Autre…</option>` : ""}</select></label>
        <label data-autre hidden>Laquelle<input id="${id}-autre" maxlength="120"></label>
        <label data-carac>Avec<select id="${id}-carac">${options(caracs)}</select></label>
      </div>
      <div class="row" data-reglages></div>`;
    for (const [k, val] of Object.entries(avant)) { const i = $("#" + CSS.escape(k), box); if (i && (i.tagName !== "SELECT" || [...i.options].some(o => o.value === val))) i.value = val; }
    box.oninput = box.onchange = e => { if (e.target.id?.startsWith(id)) box.regler(); };
  }
  const test = () => x.tests.find(t => t.cle === el("test").value) || x.tests[0];
  box.regler = () => {
    const t = test(), jet = x.jet(t.jet), comp = t.sur === "competences", autre = comp && el("comp").value === AUTRE;
    $("[data-comp]", box).hidden = !comp;
    $("[data-autre]", box).hidden = !autre;
    $("[data-carac]", box).hidden = comp && t.avec !== "choix";
    const sujet = comp ? el("comp").value : el("carac").value;
    const inconnue = autre || !v || (comp ? !comps.some(c => c[0] === sujet && c[2] != null) && !libres.some(l => l[0] === sujet) : !caracs.some(c => c[0] === sujet && c[2] != null));
    const etats = x.variantesDe?.(t.jet) || [];
    const z = $("[data-reglages]", box), k = JSON.stringify([t, inconnue, etats, x.qui]);
    if (z.dataset.cle !== k) {
      z.dataset.cle = k;
      z.innerHTML = `${x.mj && inconnue ? `<label class="s">Sa valeur<input type="number" id="${id}-valeur" inputmode="numeric"></label>` : ""}
        ${x.mj && t.difficulte ? `<label class="s">Difficulté<input type="number" id="${id}-diff" inputmode="numeric" placeholder="0"></label>` : ""}
        ${!t.divers ? "" : `<label class="s">Bonus divers<input type="number" id="${id}-divers" inputmode="numeric" value="0"></label>`}${champsParametres(jet)}${casesVariantes(jet, etats)}`;
    }
    x.change?.(t, jet, variantesCochees(z));
  };
  box.regler();
  return {
    test,
    corps() {
      const t = test(), comp = t.sur === "competences", autre = comp && el("comp").value === AUTRE;
      const nom = autre ? el("autre").value.trim() : el("comp").value, val = el("valeur");
      if (comp && !nom) { (autre ? el("autre") : el("comp")).focus(); toast("Choisissez ce qui est testé."); return null; }
      if (val && val.value === "") { val.focus(); toast("Saisissez sa valeur."); return null; }
      const z = $("[data-reglages]", box), vars = variantesCochees(z);
      return { test: t.cle, ...(comp ? { competence: nom } : {}), ...(!comp || t.avec === "choix" ? { carac: el("carac").value } : {}),
        ...(val ? { valeur: Math.trunc(+val.value) } : {}), difficulte: Math.trunc(+el("diff")?.value || 0), divers: Math.trunc(+el("divers")?.value || 0),
        parametres: lireParametres(z), ...(vars.length || x.variantesDe ? { variantes: vars } : {}) };
    },
  };
}

/** Les vrais dés d'un jet du pack : le champ « i » et ses faces. lire : [nombres], ou null et le message est dit. */
export function poserVraisDes(i, jet, variantes = []) {
  if (poserFaces(i, jet, variantes)) return;
  const d = desASaisir(jet, variantes);
  i.placeholder = !d.faces ? "total" : `${d.n > 1 ? d.n : d.n ? "" : "…"}d${d.faces}`;
  i.title = "Les dés lancés à la table, séparés par des espaces";
}
export function lireVraisDes(i) {
  const l = lireFaces(i) || lireDes(i.value);
  if (!l) toast(i.hidden ? "Touchez la face de chaque dé lancé à la table." : "Saisissez les dés lancés à la table.");
  return l;
}

/** Un test lancé, en quelques lignes ; t : ce que donne le serveur. */
export function vueTest(t) {
  if (!t) return "";
  const l = [t.reussi === undefined ? "" : `<b class="${t.reussi ? "ok" : "rate"}">${esc(t.palier || (t.reussi ? "Réussi" : "Raté"))}</b>`, esc((t.resultats || []).join(" · ")), t.seuil != null ? `seuil ${+t.seuil}` : "", t.juge ? "Le MJ tranche" : "", esc((t.effets || []).join(", "))].filter(Boolean);
  return `${desSortis(t.des)}<span class="test-lignes">${l.join(" · ")}</span>`;
}

/** Ce qui reste à payer après un test : un bouton par dépense que le pack permet. */
export function boutonsDepenses(permises) {
  return (permises || []).map(d => `<div class="dmrow">${champMontant(d)}<button type="button" data-depense="${esc(d.cle)}">${esc(d.nom.charAt(0).toUpperCase() + d.nom.slice(1))}</button></div>`).join("");
}
export const champMontant = d => (d.max > d.min ? `<label class="s">Combien<input type="number" data-montant-libre min="${+d.min}" max="${+d.max}" value="${+d.min}" inputmode="numeric" title="De ${+d.min} à ${+d.max}"></label>` : "");
/** Le montant libre saisi à côté de ce bouton (0 : la dépense n'en a pas). */
export const lireMontant = b => Math.trunc(+$("[data-montant-libre]", b.closest(".dmrow") || b)?.value || 0);

/** Une boîte de dialogue qui demande quels dés garder ; rend { garde, des } ou null. */
export function demanderChoix(test, jet, reel) {
  return new Promise(rendre => {
    const d = document.createElement("dialog");
    d.className = "dlg-choix";
    d.innerHTML = `<form method="dialog"><h2>${esc(test.nom)}</h2>${choixDes(test.des, test.a_choisir, { jet, reel })}
      <div class="ligne"><button type="button" class="primary" data-ok>Garder ces dés</button></div></form>`;
    document.body.append(d);
    if (reel) poserRelances(d, jet);
    let choix = null;
    $("[data-ok]", d).onclick = () => { choix = { garde: lireChoix(d), des: lireRelances(d) }; d.close(); };
    d.oncancel = e => { e.preventDefault(); toast("Choisissez d'abord les dés gardés."); };
    d.onclose = () => { d.remove(); rendre(choix); };
    d.showModal();
  });
}

/**
 * Lance un test, demande les dés gardés s'il en faut, et rend la dernière réponse du serveur. Un choix
 * refusé (dé relancé oublié) se redemande.
 */
export async function lancerTest(url, corps, jet) {
  let r = await api("POST", url, corps);
  while (r.attend) {
    const choix = await demanderChoix(r.test, jet, !!corps.des);
    if (!choix) return null;
    try { r = await api("POST", url, { essai: r.essai, ...choix }); } catch (e) {
      if (e.status === 404) throw new Error("Ce test n'attend plus : relancez-le."); // l'application a redémarré entre-temps
      toast(e.message, true);
    }
  }
  return r;
}

// ---------------------------------------------------------------- panneau du MJ

/** Ce que le MJ seul voit d'un jet : le verdict, ce qu'il reste à appliquer, la table proposée. */
export function vuePrive(j) {
  const p = j.prive;
  if (!p) return "";
  const t = p.tirage, l = [];
  if (j.test && JSON.stringify({ ...p.vue, permises: undefined }) !== JSON.stringify(j.test)) l.push(`<span class="hint">Pour vous :</span> ${vueTest(p.vue)}`);
  if (p.effets?.length) l.push(p.fait ? `<span class="hint">Appliqué : ${esc(texteEffets(p.effets))}</span>` : `<button type="button" class="petit" data-essai="${+p.essai}">Appliquer : ${esc(texteEffets(p.effets))}</button>`);
  if (p.table) l.push(`<button type="button" class="petit" data-table="${esc(p.table.cle)}">Lancer la table « ${esc(p.table.nom)} »</button>`);
  if (t) {
    const suite = [t.etat && `état : ${t.etat}`, t.degats && `dégâts : ${t.degats}`, t.effets?.length && texteEffets(t.effets)].filter(Boolean).join(" · ");
    if (suite) l.push(`<span class="hint">À appliquer vous-même : ${esc(suite)}</span>`);
    if (t.suite) l.push(`<button type="button" class="petit" data-table="${esc(t.suite.cle)}">Puis « ${esc(t.suite.nom)} »</button>`);
  }
  return l.length ? `<span class="jet-prive">${l.map(x => `<span>${x}</span>`).join("")}</span>` : "";
}

/**
 * La partie « Tests, tables et réserves » du panneau de dés du MJ, dans « box » ; apres(jet) : un jet vient
 * de partir. Rien quand le pack n'en a pas.
 */
export async function panneauEssais(box, { cache, apres, lecture }) {
  await lirePack();
  const G = reglesCombat() || {}, P = packLu(), tests = G.tests || [], tables = G.tables || [], reserves = G.reserves || [];
  if (!tests.length && !tables.length && !reserves.length) { box.hidden = true; return; }
  box.hidden = false;
  if (box.dataset.pret) { relireReserves(); return; }
  box.dataset.pret = "1";
  const jet = cle => (G.jets || []).find(j => j.cle === cle);
  const pjs = tests.length && !lecture ? (await api("GET", "/api/entites?type=pj").catch(() => [])).filter(p => !["mort", "parti"].includes(p.data?.statut)) : [];
  box.innerHTML = `<div data-reserves></div>
    ${tests.length && !lecture ? `<details class="essai-mj" open><summary>Faire un test</summary>
      <div class="col"><label>Pour<select data-pour>${pjs.map(p => `<option value="${p.id}">${esc(p.nom)}</option>`).join("")}<option value="">Quelqu'un d'autre</option></select></label>
        <div data-form></div>
        <details><summary>Ses vrais dés</summary><input data-vrais aria-label="Vrais dés"></details>
        <label class="des-cache"><input type="checkbox" data-public checked> Montrer la difficulté et les réglages</label>
        <div class="ligne"><button type="button" class="primary" data-lancer>Lancer</button><button type="button" data-demander title="Le joueur lance lui-même, depuis sa page">Demander au joueur</button><button type="button" data-tous title="Chaque joueur lance pour son personnage">À tous les PJ</button></div>
        <div data-attendus></div></div></details>` : ""}
    ${tables.length && !lecture ? `<div class="row"><label>Table<select data-choix-table>${tables.map(t => `<option value="${esc(t.cle)}">${esc(t.nom)}${t.joueurs ? "" : " 🔒"}</option>`).join("")}</select></label>
      <label class="s">Modificateur<input type="number" data-table-divers value="0" inputmode="numeric"></label><button type="button" data-tirer>Lancer la table</button></div>` : ""}`;

  async function relireReserves() {
    if (!reserves.length) return;
    try { $("[data-reserves]", box).innerHTML = vueReserves((await api("GET", "/api/reserves")).reserves, !lecture); } catch { /* hors ligne */ }
  }
  relireReserves();
  if (lecture) return;
  let F = null, change = 0;
  const pour = $("[data-pour]", box);
  const montrerForm = async () => {
    const n = ++change, pj = +pour?.value || 0;
    const f = pj ? await api("GET", `/api/entites/${pj}/feuille`).catch(() => null) : null;
    if (n !== change) return; // un autre a été choisi entre-temps
    const valeurs = f?.existe ? { ...f.valeurs, ...Object.fromEntries((f.competences_libres || []).map(c => ["libre." + c.nom, c.valeur])) } : null;
    F = formulaireTest($("[data-form]", box), { id: "mjt", tests, competences: P?.competences, caracs: (P?.caracteristiques || []).map(c => ({ cle: c.cle, nom: c.nom })), jet, valeurs, mj: true,
      libres: (f?.competences_libres || []).map(c => c.nom), change: (t, j, v) => poserVraisDes($("[data-vrais]", box), j, v) });
    $("[data-demander]", box).disabled = !pj;
  };
  if (pour) { pour.onchange = montrerForm; await montrerForm(); }
  const attendus = async () => {
    const z = $("[data-attendus]", box);
    if (!z) return;
    const l = (await api("GET", "/api/tests/demandes").catch(() => ({ demandes: [] }))).demandes;
    const nom = id => pjs.find(p => p.id === id)?.nom || "PJ";
    z.innerHTML = l.map(d => {
      const reste = d.pj.filter(p => !d.faits.includes(p));
      return `<div class="attendu"><span>${esc(tests.find(t => t.cle === d.test)?.nom || d.test)} : ${reste.length ? `attend ${esc(reste.map(nom).join(", "))}` : "tous ont lancé"}</span><button type="button" class="ghost petit" data-retirer-demande="${+d.id}" aria-label="Retirer cette demande">✕</button></div>`;
    }).join("");
  };
  box.attendus = attendus;
  attendus();
  const faire = async f => { try { await f(); } catch (e) { toast(e.message, true); } };
  const demander = pj => faire(async () => {
    const c = F.corps();
    if (!c) return;
    delete c.valeur;
    await api("POST", "/api/tests/demandes", { ...c, pj, public: $("[data-public]", box).checked });
    toast("Test demandé : il s'affiche sur la page des joueurs.");
    attendus();
  });
  box.onclick = e => {
    const b = e.target.closest("button");
    if (!b) return;
    if (b.matches("[data-lancer]")) faire(async () => {
      const c = F.corps(), i = $("[data-vrais]", box), reel = i.closest("details").open;
      if (!c) return;
      const des = reel ? lireVraisDes(i) : null;
      if (reel && !des) return;
      const pj = +pour.value || 0, j = await lancerTest("/api/tests", { ...c, ...(des ? { des } : {}), pj, cache: cache(), public: $("[data-public]", box).checked }, jet(F.test().jet));
      i.value = ""; F && $("[data-form]", box).regler();
      if (j) { apres(j); relireReserves(); }
    });
    else if (b.matches("[data-demander]")) demander([+pour.value]);
    else if (b.matches("[data-tous]")) demander(pjs.map(p => p.id));
    else if (b.dataset.retirerDemande) faire(async () => { await api("DELETE", "/api/tests/demandes/" + b.dataset.retirerDemande); attendus(); });
    else if (b.matches("[data-tirer]")) tirer($("[data-choix-table]", box).value, +$("[data-table-divers]", box).value || 0);
    else if (b.dataset.reserve || b.matches("[data-reserves-zero]")) faire(async () => { $("[data-reserves]", box).innerHTML = vueReserves((await api("POST", "/api/reserves", corpsReserve(b))).reserves, true); });
  };
  const tirer = (cle, divers = 0) => faire(async () => {
    const r = await api("POST", "/api/tables/" + encodeURIComponent(cle), { divers, cache: cache() });
    if (r.avertissement) toast(r.avertissement);
    apres(r.jet);
  });
  box.tirer = tirer;
  box.relire = () => { relireReserves(); attendus(); };
}
/** Ce que demande un bouton de vueReserves. */
export const corpsReserve = b => (b.dataset.reserve ? { cle: b.dataset.reserve, ecart: +b.dataset.ecart } : { zero: true });
