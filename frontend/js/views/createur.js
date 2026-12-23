// Créateur de monstre. Tout ce qu'il affiche et calcule vient du pack système de l'univers
// (GET /api/bestiaire/tables) : tailles, archétypes, modèles, groupes d'ajouts, textes. Le calcul
// est fait par le serveur (POST /api/bestiaire/calculer).
import { $, $$, esc, api, toast } from "../ui.js";
import { signe, blocStats } from "./bestiaire.js";
import { poserRegles, propre } from "../regles.js";

export async function mount(el) {
  if (window.cofAcces?.lecture_seule) { location.replace("#/bestiaire"); return; }
  let T, P, caracs = [];
  try {
    [T, P] = await Promise.all([api("GET", "/api/bestiaire/tables"), api("GET", "/api/pack")]);
    caracs = P.pack?.caracteristiques || [];
    poserRegles(P.pack, P.combat);
  } catch (e) {
    el.innerHTML = `<div class="entete"><h1>Créer un monstre selon les règles</h1><span class="sp"></span><a href="#/bestiaire"><button>◀ Bestiaire</button></a></div>
      <div class="panneau"><p class="alerte">${esc(e.message)}</p></div>`;
    return;
  }
  const attaques = P.combat?.attaques || [];
  // où va, sur une fiche de monstre, une valeur calculée par le créateur (« defense » → « v.defense »)
  const vie = P.combat?.vie?.cle;
  const place = k => {
    const c = caracs.find(x => x.cle === k);
    if (c) return (c.mod ? "mod." : "carac.") + k;
    if (P.pack?.derivees?.some(x => x.cle === k)) return "v." + k;
    return P.pack?.champs?.some(x => x.cle === k) ? "champ." + k : "";
  };
  const C = T.creatures, texte = C.textes || {};
  const tailles = C.tailles?.length ? C.tailles.filter(t => (C.modeles || []).some(m => m.taille === t.cle)) : [];
  const archetypes = C.archetypes || [], armes = C.armes || [], ajouts = C.ajouts || [], categories = C.categories || [];
  const unique = t => (C.modeles || []).some(m => m.taille === t && !m.archetype);
  const nomTaille = k => (C.tailles || []).find(t => t.cle === k)?.nom || k;
  const nomCarac = k => caracs.find(c => c.cle === k)?.abrege || k.toUpperCase();
  // les caractéristiques qu'aucun modèle ne donne : le MJ les saisit
  const saisies = (C.champs || []).filter(k => caracs.some(c => c.cle === k) && !(C.modeles || []).some(m => k in (m.valeurs || {})));
  const mots = Object.fromEntries((C.mots_cles || []).map(g => [g.cle, g.mots || []]));
  // les groupes d'ajouts, et ceux qui n'en ont pas
  const groupes = [...(C.groupes || []), { cle: "" }].map(g => ({ ...g, ajouts: ajouts.filter(a => (a.groupe || "") === g.cle) })).filter(g => g.ajouts.length);
  const rangMax = (g, a) => a.rang_max || g.rang_max || (g.exclusif ? 10 : Math.max(1, a.capacites?.length || a.tables?.[0]?.valeurs?.length || 1));
  const auChoix = [...new Set(ajouts.flatMap(a => a.superieures_choix || []))];
  const choisis = {}; // "groupe/ajout" → rang, pour les groupes non exclusifs
  let res = null, demande = null;
  const opts = (liste, val) => liste.map(([v, l]) => `<option value="${esc(v)}"${String(v) === String(val) ? " selected" : ""}>${esc(l)}</option>`).join("");
  let numero = 1;
  const titre = (cle, defaut) => `<h3>${++numero}. ${esc(texte[cle] || defaut)}</h3>`;
  const caracLibre = k => mots[k]?.length
    ? `<select id="c-${esc(k)}">${opts(mots[k].map(m => [m.valeur, `${m.nom} (${signe(m.valeur)})`]), 0)}</select>`
    : `<input type="number" id="c-${esc(k)}" value="0">`;
  const premiere = tailles.find(t => !unique(t.cle)) || tailles[0];
  const titresGroupe = { boss: ["titre_boss", "Rangs de boss"], voie: ["titre_voies", "Voies de créature"] };

  function blocGroupe(g) {
    const [cleT, defaut] = titresGroupe[g.cle] || ["titre_" + g.cle, g.nom || "Ajouts"];
    if (g.exclusif) return `${titre(cleT, g.nom || defaut)}
      <div class="bst-grille" data-exclusif="${esc(g.cle)}">
        <label class="champ"><span>Rangs</span><input type="number" data-rangs min="0" max="${Math.max(...g.ajouts.map(a => rangMax(g, a)))}" value="0"></label>
        <label class="champ" style="grid-column:span 2"><span>Type</span><select data-type>${opts(g.ajouts.map(a => [a.cle, a.nom]), g.ajouts[0].cle)}</select></label>
      </div>
      <p class="hint" data-desc="${esc(g.cle)}"></p>`;
    return `${titre(cleT, g.nom || defaut)}
      <div class="colonne" style="gap:8px">${g.ajouts.map(a => `
        <div class="bst-voie"><div><b>${esc(a.nom)}</b> <span class="hint">${a.page ? `p. ${esc(a.page)}` : ""}${a.superieures?.length ? " · " + esc(a.superieures.map(nomCarac).join(", ")) + " sup." : a.superieures_choix?.length ? " · " + esc(a.superieures_choix.map(nomCarac).join(", ")) + " sup. au choix" : ""}</span>
          <div class="hint">${a.description ? esc(a.description) + " " : ""}${(a.capacites || []).map((r, i) => `${i + 1}. ${esc(r)}`).join(" · ")}</div></div>
          <div class="ligne" data-ajout="${esc(g.cle)}" data-cle="${esc(a.cle)}" style="gap:2px">${Array.from({ length: rangMax(g, a) + 1 }, (_, r) => `<button type="button" class="petit" data-r="${r}" aria-pressed="${r === 0}">${r}</button>`).join("")}</div>
        </div>`).join("")}</div>`;
  }
  const options = (C.options || []).filter(o => o.puissance || o.texte);

  el.innerHTML = `
    <div class="entete"><h1>Créer un monstre selon les règles</h1><span class="sp"></span><a href="#/bestiaire"><button>◀ Bestiaire</button></a></div>
    <div class="bst">
      <section class="panneau colonne" style="gap:12px">
        ${texte.intro ? `<p class="hint">${esc(texte.intro)}</p>` : ""}
        <h3>1. Concept</h3>
        <div class="bst-grille">
          <label class="champ" style="grid-column:span 2"><span>Nom</span><input id="nom"></label>
          <label class="champ"><span>Catégorie</span><input id="categorie" list="c-categories" value="${esc(categories[0]?.nom || "")}"><datalist id="c-categories">${(T.listes.categories || []).map(c => `<option value="${esc(c)}">`).join("")}</datalist></label>
        </div>
        ${titre("titre_archetype", "Taille et archétype")}
        <div class="bst-grille">
          <label class="champ"><span>Taille</span><select id="taille">${opts(tailles.map(t => [t.cle, t.nom]), premiere?.cle)}</select></label>
          <label class="champ" style="grid-column:span 2"><span>Archétype</span><select id="archetype">${opts(archetypes.map(a => [a.cle, a.nom]), archetypes[0]?.cle)}</select></label>
        </div>
        <p class="hint" id="arch-desc"></p>
        ${saisies.length ? `${titre("titre_mots_cles", saisies.map(nomCarac).join(", "))}
        <div class="bst-grille">${saisies.map(k => `<label class="champ" style="grid-column:span 2"><span>${esc(nomCarac(k))}</span>${caracLibre(k)}</label>`).join("")}</div>` : ""}
        ${groupes.map(blocGroupe).join("")}
        ${auChoix.length ? `<label class="champ" id="sup-zone" hidden><span>Caractéristique supérieure au choix</span><select id="superieure">${opts(auChoix.map(k => [k, nomCarac(k)]), auChoix[0])}</select></label>` : ""}
        ${options.map(o => `<label class="t-coche"><input type="checkbox" data-option="${esc(o.cle)}"><span>${esc(texte[o.cle] || o.nom)}</span></label>`).join("")}
        ${titre("titre_attaque", "Attaque")}
        <div class="bst-grille">
          <label class="champ" style="grid-column:span 2"><span>Nom de l'attaque</span><input id="nomAtk"></label>
          <label class="champ"><span>Type</span><select id="typeAtk">${opts(attaques.map(a => [a.cle, a.nom]), attaques[0]?.cle)}</select></label>
          ${armes.length ? `<label class="champ" style="grid-column:1/-1"><span>Dégâts</span><select id="arme">${opts(armes.map(a => [a.cle, a.nom]), armes[0].cle)}</select></label>` : ""}
        </div>
        ${texte.aide_armes ? `<p class="hint">${esc(texte.aide_armes)}</p>` : ""}
      </section>
      <section class="panneau" id="c-res"><p class="vide">Calcul…</p></section>
    </div>`;

  const val = (id, defaut = "") => $("#" + id, el)?.value ?? defaut;

  function lireDemande() {
    const categorie = val("categorie").trim();
    const pris = Object.entries(choisis).map(([k, rang]) => { const [groupe, cle] = k.split("/"); return { groupe, cle, rang }; });
    for (const bloc of $$("[data-exclusif]", el)) {
      const rang = Math.max(0, +$("[data-rangs]", bloc).value || 0);
      if (rang) pris.push({ groupe: bloc.dataset.exclusif, cle: $("[data-type]", bloc).value, rang });
    }
    return {
      taille: val("taille"), archetype: val("archetype"), categorie: categories.find(c => c.nom === categorie)?.cle || "",
      valeurs: Object.fromEntries(saisies.map(k => [k, +val("c-" + k) || 0])), ajouts: pris, superieure: val("superieure"),
      options: $$("[data-option]", el).filter(x => x.checked).map(x => x.dataset.option),
    };
  }

  // le dé de l'arme choisie remplace celui du modèle, sauf pour les tailles qui gardent le leur
  const dmFinal = dm => {
    const de = armes.find(a => a.cle === val("arme"))?.de;
    if (!de || (C.tailles_sans_arme || []).includes(val("taille"))) return dm;
    const m = dm.match(/^\d+d\d+(.*)$/);
    return de + (m ? m[1] : "");
  };

  // la créature calculée, sous la forme d'une fiche de monstre
  const fiche = () => ({
    nc: res.puissance, categorie: val("categorie").trim(), taille: nomTaille(val("taille")),
    superieures: res.superieures || [], pv: propre(res.valeurs, vie) || 0,
    valeurs: Object.fromEntries(Object.entries(res.valeurs).filter(([k]) => k !== vie && place(k)).map(([k, n]) => [place(k), n])),
  });
  // la valeur qui fait le bonus de l'attaque choisie, sinon la première que donne le créateur
  const bonusAttaque = () => {
    const lit = t => (attaques.find(a => a.cle === t)?.lit || []).map(k => k.slice(2));
    const k = [...lit(val("typeAtk")), ...attaques.flatMap(a => lit(a.cle))].find(x => Object.hasOwn(res.valeurs, x));
    return k ? res.valeurs[k] : 0;
  };
  const attaque = () => ({ nom: val("nomAtk").trim() || "Attaque", type: val("typeAtk"), bonus: bonusAttaque(), dm: dmFinal(res.degats) });

  async function calculer() {
    demande = lireDemande();
    const u = unique(demande.taille);
    $("#archetype", el).disabled = u;
    $("#arch-desc", el).textContent = u ? (texte.archetype_unique || "") : (archetypes.find(a => a.cle === demande.archetype)?.description || "");
    for (const g of groupes.filter(x => x.exclusif)) {
      const p = demande.ajouts.find(x => x.groupe === g.cle);
      $(`[data-desc="${g.cle}"]`, el).textContent = p ? (g.ajouts.find(a => a.cle === p.cle)?.description || "") : (g.cle === "boss" ? texte.sans_rang_boss || "" : "");
    }
    const zoneSup = $("#sup-zone", el);
    if (zoneSup) zoneSup.hidden = !demande.ajouts.some(x => ajouts.find(a => a.cle === x.cle)?.superieures_choix?.length);
    const zone = $("#c-res", el);
    try { res = await api("POST", "/api/bestiaire/calculer", demande); }
    catch (e) { res = null; zone.innerHTML = `<p class="alerte">${esc(e.message)}</p>`; return; }
    zone.innerHTML = `
      <h2 style="margin-top:0">${esc(val("nom").trim() || "Nouvelle créature")}</h2>
      <p class="hint">[${esc(res.conception)}]</p>
      ${blocStats(fiche(), [attaque()])}
      ${res.capacites ? `<div class="bst-texte">${esc(res.capacites)}</div>` : ""}
      ${res.alertes.length ? `<div class="alerte">${res.alertes.map(esc).join("<br>")}</div>` : ""}
      <details><summary>Détail du calcul</summary><ul>${res.detail.map(x => `<li>${esc(x)}</li>`).join("")}</ul></details>
      ${texte.aide_capacites ? `<p class="hint">${esc(texte.aide_capacites)}</p>` : ""}
      <div><button class="primary" id="c-enregistrer">Enregistrer dans le bestiaire</button></div>`;
    $("#c-enregistrer", zone).onclick = enregistrer;
  }

  async function enregistrer() {
    const nom = val("nom").trim();
    if (!nom) { toast("Donnez un nom à la créature.", true); $("#nom", el).focus(); return; }
    const monstre = {
      ...fiche(), nom, source: "maison", tags: ["créé selon les règles"], crit: 0, attaques: [attaque()],
      capacites: res.capacites, description: "", notes: `Conception : ${res.conception}`,
    };
    try {
      const m = await api("POST", "/api/bestiaire", monstre);
      toast("Créature ajoutée au bestiaire.");
      location.hash = `#/bestiaire/${m.id}`;
    } catch (e) { toast(e.message, true); }
  }

  el.addEventListener("input", e => { if (e.target.closest("input,select")) calculer(); });
  el.addEventListener("click", e => {
    const b = e.target.closest("[data-ajout] button");
    if (!b) return;
    const seg = b.parentElement, r = +b.dataset.r, k = `${seg.dataset.ajout}/${seg.dataset.cle}`;
    $$("button", seg).forEach(x => x.setAttribute("aria-pressed", x === b));
    if (r) choisis[k] = r; else delete choisis[k];
    calculer();
  });
  calculer();
}
