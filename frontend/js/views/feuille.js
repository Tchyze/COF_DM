// Feuille de personnage d'un PJ, dans sa fiche : caractéristiques, ressources, champs, valeurs
// dérivées, attaques, compétences, voies, inventaire. Ce qu'elle contient, ses noms et son ordre
// viennent du pack système, joint à la feuille (f.regles) ; le serveur calcule (valeurs, repos).
// Sans pack, les chiffres rangés restent en lecture.
import { $, $$, esc, api, toast, armer, dateHeure, dialogue } from "../ui.js";
import { lignesEffets, libellePar, cle, voieLiee } from "../capacites.js";
import { selecteur, optionsArmes, saisiePieces } from "../composants.js";
import { monterNiveau, annulerMontee, accorderNiveau, texteMontee } from "../niveau.js";
import { actif as fonctionActive } from "../schema.js";
import { editeurEffet, editeurUtilisation, texteActif, texteDuree, texteUtilisation } from "../effets.js";
import { desEcrits, libelleJet, lignesAvertissements, texteRestantes, desASaisir, lireDes } from "../jets-choix.js";
import { casesVariantes, champsMontants, direAnnulees, lireMontants, variantesCochees } from "../demandes.js";
import { touchee, ligneSomme } from "../valeurs-choix.js";
import { lireParcours } from "../parcours.js";
import { disposer } from "../blocs.js";
import { ouvrirCatalogue, ligneDuCatalogue, texteChiffres } from "../catalogue.js";
import { poserRegles, propre, court, nomCible, cibles, deriveeAttaque, terme, niveauN, niveauEn, lirePack, reglesCombat, estResistance, montantBonus, poserMonnaies, monnaiesEnVigueur, textePieces, texteTotal } from "../regles.js";
import { texteDm, texteResistances, texteValeurs, champsDegats, lireDegats, poserDegats, champsResistances, lireResistances, selectBonus } from "../degats.js";

const signe = n => (n >= 0 ? "+" : "−") + Math.abs(n);
const nomCap = c => c.nom ? c.nom + (c.limitee ? " (L)" : "") + (c.sort ? "*" : "") : "";

/**
 * Monte la feuille du PJ `fiche` dans `box`. `peutEcrire` : le MJ, ou le joueur de ce PJ quand
 * l'édition par les joueurs est ouverte. `joueur` : vue du joueur (pas de notes du MJ). `apres` :
 * appelé quand le niveau de la fiche change (montée de niveau, annulation), pour la repeindre.
 */
// les propositions déjà vues par le joueur (fiche → id → statut), pour annoncer la décision du MJ
const propositionsVues = new Map();
// l'onglet ouvert de chaque feuille (fiche → n° de page) : il reste quand elle se repeint
const pagesVues = new Map();

export async function panneauFeuille(box, fiche, { peutEcrire, joueur, apres, fige = false, proposer = false, desJoueur = false }) {
  let F, REF = { profils: [], peuples: [], voies: [] };
  const url = `/api/entites/${fiche.id}/feuille`;
  try { F = await api("GET", url); }
  catch (e) { box.innerHTML = `<h3>Feuille de personnage</h3><p class="alerte">${esc(e.message)}</p>`; return; }
  poserRegles(F.regles);
  poserMonnaies(F.monnaies);
  // le MJ lit toute la bibliothèque ; un joueur, les voies de ce PJ, son profil et son peuple
  let enLecture = false; // la vue de lecture est affichée (et non le formulaire)
  if (!joueur && peutEcrire && !reglesCombat()) lirePack().then(() => { if (enLecture && reglesCombat()?.pertes?.length) lire(); });
  lireParcours(fiche.id).then(r => { REF = r; if (enLecture) lire(); }, () => {});
  const R = () => F.regles || {};
  // bonus calculés par le serveur, des capacités atteintes et des objets portés : la valeur totale, en
  // bleu si un objet y est pour quelque chose (en vert sinon) ; au survol, la formule sur une ligne
  // (« DEF 16 = 10 + 6 ») et ce qui la change sur la suivante (« + 1 Anneau, + 5 Casque »)
  const E = () => F.effets || { base: {}, bonus: {}, detail: [] };
  // ce qui change la valeur k : un bonus sur elle, ou sur un groupe qui la compte
  const touche = k => d => d.cible === k || !!R().groupes?.find(g => "groupe." + g.cle === d.cible)?.cibles.includes(k);
  const termeSigne = n => `${n >= 0 ? "+" : "−"} ${Math.abs(n)}`;
  // un effet actif (temporaire) : son origine et le temps qui lui reste
  const actif = n => (F.effets_actifs || []).find(a => a.id === n);
  const dureeActif = a => (a ? texteDuree(a.duree, R().repos, a.restant) : "");
  const nomSource = d => d.actif ? `${d.effet}, ${dureeActif(actif(d.actif))}` : d.objet || `${d.capacite} (${d.voie}, rang ${d.rang})`;
  const bonusDe = k => propre(E().bonus, k) || 0;
  function avecBonus(k, base = propre(E().base, k) ?? 0, affiche = String) {
    const b = bonusDe(k);
    const directs = E().detail.filter(touche(k));
    // des bonus qui s'annulent (FOR −2 et +2) touchent quand même la valeur : elle reste en évidence
    if (!touchee(b, directs)) return esc(affiche(base));
    const sources = directs.map(d => `${termeSigne(d.valeur)} ${nomSource(d)}`);
    // le reste vient de la caractéristique dont la valeur dépend, augmentée par un objet ou une capacité
    const reste = b - directs.reduce((n, d) => n + d.valeur, 0);
    const lues = propre(E().sources, k) || [];
    const parCarac = E().detail.filter(d => lues.includes(d.cible));
    const parLaCarac = reste ? `${termeSigne(reste)} par ${lues.map(c => nomCible(c, R())).join(", ") || "une caractéristique"}${parCarac.length ? ` (${[...new Set(parCarac.map(d => d.effet || d.objet || d.capacite))].join(", ")})` : ""}` : "";
    if (parLaCarac) sources.push(parLaCarac);
    // la couleur : or si un effet temporaire y est pour quelque chose, sinon bleu (objet), sinon vert
    const temp = directs.some(d => d.actif) || (reste && parCarac.some(d => d.actif));
    const objet = directs.some(d => d.objet) || (reste && parCarac.some(d => d.objet));
    const nom = nomCible(k, R());
    const titre = b ? `${nom} ${affiche(base + b)} = ${affiche(base)} ${termeSigne(b)}\n${sources.join(", ")}`
      : `${ligneSomme(nom, base, directs, d => d.effet || d.objet || d.capacite, affiche, parLaCarac ? [parLaCarac] : [])}\n${sources.join(", ")}`;
    return `<span class="fp-avec ${temp ? "fp-temp" : objet ? "fp-objet" : "fp-bonus"}" title="${esc(titre)}">${esc(affiche(base + b))}</span>`;
  }
  // le jet d'une attaque ; un effet sur l'arme choisie le met en or, avec son origine au survol
  const tempsArme = (a, genre) => (a.temp || []).filter(t => t.startsWith(genre + " ")).join("\n");
  function jetAttaque(a) {
    const k = deriveeAttaque(a.type, R()), bt = a.bonus_temp || 0;
    // un effet sur l'arme, même s'il s'annule avec un autre, la met en or
    if (!bt && !tempsArme(a, "ATK")) return k ? avecBonus(k, a.bonus - bonusDe(k), signe) : esc(signe(a.bonus || 0));
    return `<span class="fp-avec fp-temp" title="${esc(`ATK ${signe(a.bonus)} = ${signe(a.bonus - bt)}${bt ? ` ${termeSigne(bt)}` : ""}\n${tempsArme(a, "ATK")}`)}">${esc(signe(a.bonus))}</span>`;
  }
  const AB = (k, total) => (touchee(bonusDe(k), E().detail.filter(touche(k))) ? avecBonus(k) : esc(total));

  // ---------------------------------------------------------------- ce que la feuille porte
  // la liste du pack ; sans lui, les clés rangées sur la feuille
  const rangees = (liste, table, plus = () => ({})) => liste || Object.keys(table || {}).map(k => ({ cle: k, nom: k.toUpperCase(), ...plus(table[k]) }));
  const caracs = () => rangees(R().caracteristiques, F.carac);
  const ressources = () => rangees(R().ressources, F.ressources);
  const champs = () => rangees(R().champs, F.champs, v => ({ genre: typeof v === "number" ? "nombre" : typeof v === "boolean" ? "coche" : "texte" }));
  const derivees = () => R().derivees || Object.keys(F.valeurs || {}).filter(k => k.startsWith("v.")).map(k => ({ cle: k.slice(2), nom: k.slice(2).toUpperCase() }));
  const deAttaque = d => (R().attaques || []).some(a => deriveeAttaque(a.cle, R()) === "v." + d.cle);
  const laVie = () => ressources().find(r => r.role === "vie");
  const val = k => propre(F.valeurs, k);
  // ce que le pack demande et que la feuille n'a jamais eu, et ce qui n'est donc pas calculé : dit tel quel, jamais 0
  const aSaisir = k => (F.a_saisir || []).includes(k);
  const inconnue = k => aSaisir(k) || (F.incalculables || []).includes(k);
  const nomsASaisir = () => (F.a_saisir || []).map(k => nomCible(k, R())).join(", ");
  const manqueHTML = k => (aSaisir(k) ? `<span class="fp-manque">à saisir</span>`
    : `<span class="fp-manque" title="${esc(`Ne se calcule pas encore. À saisir : ${nomsASaisir()}`)}">?</span>`);
  const maxDe = r => val(`ressource.${r.cle}.max`) ?? propre(F.ressources, r.cle)?.max ?? 0;
  const actuelDe = r => propre(F.ressources, r.cle)?.actuel ?? maxDe(r);
  const effectif = c => propre(F.champs_effectifs, c.cle) ?? propre(F.champs, c.cle) ?? c.defaut;
  // un bonus de capacité et un « divers » saisi à la main au même endroit : à vérifier
  function doublons() {
    const parCapacite = k => E().detail.some(x => !x.objet && !x.actif && touche(k)(x));
    return derivees().filter(d => d.divers && propre(F.divers, d.cle) && parCapacite("v." + d.cle)).map(d => `${court(d)}, divers (${signe(F.divers[d.cle])})`);
  }

  // ce que les règles de la feuille ne définissent pas : la feuille calcule sans
  function manquent() {
    const l = F.regles_manquent || [];
    if (!l.length) return "";
    return `<div class="alerte fp-regles-manquent"><b>Règles de feuille incomplètes</b><ul>${l.map(m => `<li>${esc(m.texte)}</li>`).join("")}</ul>${mj ? `<span class="hint">À compléter dans le pack système : <a href="#/parametres/biblio">Paramètres → Bestiaire et règles</a>.</span>` : `<span class="hint">Le MJ ne les a pas encore définies.</span>`}</div>`;
  }
  // les attaques dont la formule porte déjà un bonus fixe (« 1d8+3 ») alors que les règles ajoutent une
  // caractéristique à leurs DM
  const plusDm = type => R().attaques?.find(a => a.cle === type)?.degats_plus || "";
  const nomFormule = f => (/^[a-z]+\.[a-z0-9_]+$/.test(f) ? nomCible(f, R()) : f);
  function dmFixes() {
    return F.attaques.filter(a => plusDm(a.type) && /\d\s*[+-]\s*\d+\s*$/.test(a.dm || "") && /d/i.test(a.dm || "")).map(a => `${a.nom} (DM ${a.dm} + ${nomFormule(plusDm(a.type))})`);
  }
  // ce que la feuille porte et que le pack ne connaît pas (gardé), et les formules en échec
  function signaler() {
    const inc = F.inconnues || [], err = Object.entries(F.erreurs || {});
    return (F.a_saisir?.length ? `<p class="hint fp-doublon fp-a-saisir">⚠ À saisir : ${esc(nomsASaisir())}. Le pack système les demande et cette feuille ne les a pas ; ce qui en dépend n'est pas calculé.</p>` : "")
      + (inc.length ? `<p class="hint fp-doublon">⚠ Gardé sans effet, le pack système ne le connaît pas : ${inc.map(k => esc(nomCible(k, R()))).join(", ")}.</p>` : "")
      + (err.length ? `<p class="hint fp-doublon">⚠ Formule en échec, la valeur vaut 0 : ${err.map(([k, m]) => `${esc(nomCible(k, R()))} (${esc(m)})`).join(", ")}.</p>` : "");
  }

  async function enregistrer(feuille, message) {
    try {
      F = await api("PUT", url, { ...feuille, regles: undefined, modifie: F.modifie || undefined });
      if (message) toast(message);
      return true;
    } catch (e) {
      toast(e.status === 409 ? "La feuille a été modifiée ailleurs : elle est rechargée." : e.message, true);
      if (e.status === 409) { F = await api("GET", url); lire(); }
      return false;
    }
  }

  // ---------------------------------------------------------------- voies
  // Une grille comme sur la feuille papier : une colonne par voie (trois par bloc, une seule en
  // étroit), une ligne par rang. Une voie liée à la bibliothèque (même ref, sinon même nom) en
  // montre les capacités ; une voie libre, celles saisies sur la feuille. Au survol (ou au toucher),
  // le texte du rang et ses effets.
  const voieDeRef = v => voieLiee(REF, v);
  const capacitesDe = v => voieDeRef(v)?.rangs || v.capacites.map(nom => ({ nom }));
  const parBloc = () => (box.clientWidth && box.clientWidth < 560 ? 1 : 3);
  let blocAffiche = 0;

  // grille de voies (lecture ou édition) : tete, sous et cellule donnent le contenu de l'en-tête,
  // de la ligne sous l'en-tête et d'une case (i : la voie, r : le rang, c : sa capacité)
  function grilleVoies(voies, { tete, sous, cellule }, k = parBloc()) {
    blocAffiche = parBloc();
    const caps = voies.map(capacitesDe);
    let html = "";
    for (let d = 0; d < voies.length; d += k) {
      const idx = [...Array(k).keys()].map(i => d + i); // un bloc incomplet garde ses colonnes vides, comme sur papier
      const nbRangs = Math.max(rangMaxVoies(), ...idx.filter(i => i < voies.length).map(i => {
        const c = caps[i]; let n = c.length; while (n && !c[n - 1]?.nom) n--; return n;
      }));
      html += `<div class="fp-vbloc" style="grid-template-columns:1.8em repeat(${idx.length},minmax(0,1fr))">
        <div class="fp-vcoin"></div>${idx.map(i => i < voies.length ? tete(i) : `<div class="fp-vtete"></div>`).join("")}
        <div class="fp-vcoin2"></div>${idx.map(i => i < voies.length ? sous(i) : `<div class="fp-vsous"></div>`).join("")}
        ${[...Array(nbRangs).keys()].map(r => `<div class="fp-vrang">${r + 1}</div>${idx.map(i => i < voies.length ? cellule(i, r, caps[i][r]) : `<div class="fp-vcase vide"></div>`).join("")}`).join("")}
      </div>`;
    }
    return `<div class="fp-voies">${html}</div>`;
  }
  const typesParcours = () => R().parcours?.types || [];
  // le mot du pack pour les voies : son premier type suivi rang par rang, s'il en donne le pluriel
  const typeVoies = () => typesParcours().find(t => !t.champ_pj && t.pluriel);
  const nomVoies = () => typeVoies()?.pluriel || "Voies";
  const rangMaxVoies = () => Math.max(0, ...typesParcours().filter(t => !t.champ_pj).map(t => t.rang_max || 0)) || 5;
  const nomOrigine = o => typesParcours().find(t => t.cle === o)?.nom || o;
  const origineRang = v => `${esc(nomOrigine(v.origine || ""))}${v.origine ? " · " : ""}rang ${v.rang}`;
  // voies : celles que montre ce bloc ; data-v reste leur place sur la feuille
  const grilleLecture = (voies = F.voies, k = undefined) => grilleVoies(voies, {
    tete: i => `<div class="fp-vtete">${esc(voies[i].nom)}</div>`,
    sous: i => `<div class="fp-vsous">${origineRang(voies[i])}</div>`,
    cellule: (i, r, c) => c?.nom ? `<div class="fp-vcase${r < voies[i].rang ? " acquise" : ""}" tabindex="0" data-v="${F.voies.indexOf(voies[i])}" data-r="${r}">${esc(nomCap(c))}</div>` : `<div class="fp-vcase vide"></div>`,
  }, k);
  let redessiner = null; // ce qu'il faut repeindre quand la grille change de nombre de colonnes

  function detail(c, voie, r) {
    const lignes = lignesEffets(c, R().repos);
    return `<b>${esc(c.nom)}</b> <span class="hint">${esc(voie.nom)}, rang ${r + 1}${r < voie.rang ? " · acquis" : ""}</span>
      ${c.texte ? `<div class="bst-texte">${esc(c.texte)}</div>` : ""}
      ${lignes.length ? `<ul>${lignes.map(l => `<li>${esc(l)}</li>`).join("")}</ul>` : ""}`;
  }
  // une seule bulle pour la page, placée sous la case (au-dessus si la place manque), dans l'écran
  function bulle() {
    let b = document.getElementById("fp-bulle");
    if (!b) { b = document.createElement("div"); b.id = "fp-bulle"; b.className = "fp-bulle"; b.hidden = true; b.setAttribute("role", "tooltip"); document.body.append(b); }
    return b;
  }
  function armerBulles(voies) {
    const cacher = () => { bulle().hidden = true; };
    $$(".fp-vcase[data-v][data-r]", box).forEach(el => {
      const montrer = () => {
        const v = voies[+el.dataset.v], r = +el.dataset.r, b = bulle();
        b.innerHTML = detail(capacitesDe(v)[r], v, r);
        b.hidden = false;
        const c = el.getBoundingClientRect(), l = Math.min(360, innerWidth - 16);
        b.style.width = l + "px";
        b.style.left = Math.max(8, Math.min(c.left, innerWidth - l - 8)) + "px";
        const h = b.offsetHeight;
        b.style.top = (c.bottom + 6 + h > innerHeight && c.top - 6 - h > 0 ? c.top - 6 - h : c.bottom + 6) + "px";
      };
      el.addEventListener("pointerenter", montrer);
      el.addEventListener("focus", montrer);
      el.addEventListener("pointerleave", () => { if (document.activeElement !== el) cacher(); });
      el.addEventListener("blur", cacher);
    });
    addEventListener("scroll", cacher, { capture: true, passive: true, once: true });
  }
  // en passant de large à étroit (ou l'inverse), la grille change de nombre de colonnes
  new ResizeObserver(() => { if (redessiner && box.isConnected && blocAffiche && parBloc() !== blocAffiche) redessiner(); }).observe(box);

  // ---------------------------------------------------------------- lecture
  // Les blocs de la feuille : un rendu par genre, "" quand il n'y a rien à montrer. Leur place vient de
  // js/blocs.js : la disposition par défaut, ou celle du pack.
  const boutons = () => peutEcrire && F.chiffree !== false;
  const compteur = r => inconnue(`ressource.${r.cle}.max`) ? `<span class="fp-res" data-manque="${esc(r.cle)}"><b>${esc(court(r))}</b> ${manqueHTML(aSaisir("ressource." + r.cle) ? "ressource." + r.cle : `ressource.${r.cle}.max`)}</span>` : `<span class="fp-res" data-res="${esc(r.cle)}"><b>${esc(court(r))}</b> ${boutons() ? `<button class="ghost petit" data-d="-1" aria-label="${esc(court(r))} −1">−</button>` : ""}<span>${esc(actuelDe(r))}/${AB(`ressource.${r.cle}.max`, maxDe(r))}</span>${boutons() ? `<button class="ghost petit" data-d="1" aria-label="${esc(court(r))} +1">+</button>` : ""}</span>`;
  const valeurHTML = d => `<span><b>${esc(court(d))}</b> ${inconnue("v." + d.cle) ? manqueHTML("v." + d.cle) : AB("v." + d.cle, val("v." + d.cle))}</span>`;
  const caracHTML = c => inconnue("carac." + c.cle) ? `<span><small>${esc(court(c))}</small>${manqueHTML("carac." + c.cle)}</span>` : `<span><small>${esc(court(c))}</small>${AB("carac." + c.cle, val("carac." + c.cle) ?? propre(F.carac, c.cle) ?? 0)}${val("mod." + c.cle) === undefined ? "" : ` (${signe(val("mod." + c.cle))})`}</span>`;
  // un champ court (nombre, dé) ; les autres genres se lisent dans l'identité
  const enLigne = c => c.genre === "nombre" || c.genre === "de";
  function champCourt(c) {
    const v = c.genre === "nombre" ? val("champ." + c.cle) ?? effectif(c) : effectif(c);
    return v || bonusDe("champ." + c.cle) ? `<span><b>${esc(court(c))}</b> ${c.genre === "nombre" ? AB("champ." + c.cle, v ?? 0) : esc(v)}</span>` : "";
  }
  const valeursVues = () => derivees().filter(d => !deAttaque(d) && (val("v." + d.cle) !== undefined || inconnue("v." + d.cle)));
  function champsVus() {
    // les champs qui ne servent qu'à calculer un gain de niveau ne se montrent pas en jeu
    const gains = (R().progression?.gains || []).map(g => g.formule || "").join(" ");
    return champs().filter(c => !enLigne(c) || !new RegExp(`champ\\.${c.cle}(?![a-z0-9_])`).test(gains));
  }
  const autresRessources = () => ressources().filter(r => r !== laVie() && (maxDe(r) || actuelDe(r) || inconnue(`ressource.${r.cle}.max`)));
  const listeComps = () => R().competences || Object.keys(F.competences || {}).map(k => ({ cle: k, nom: k.toUpperCase() }));
  // le type des DM d'une attaque, et ses dégâts en plus
  const typeDm = a => texteDm("x", { type_degats: a.type_degats }, a.type, R()).slice(1);
  const partsDm = a => { const t = texteDm("", { parts: a.parts }, undefined, R()); return t && (a.dm_total || a.dm ? " + " : " ") + t; };
  const resistancesHTML = () => (F.resistances_effectives?.length ? `<p class="dg-eff"><b>Résistances</b> ${esc(texteResistances(F.resistances_effectives, R()))}</p>` : "");
  const attaquesHTML = (l = F.attaques) => (l.length ? `<ul class="attaques">${l.map(a => `<li><b>${esc(a.nom)}</b>${a.objet ? ` <span class="hint" title="Arme portée, dans l'inventaire">🗡</span>` : ""} ${inconnue("attaque." + a.type) ? manqueHTML("attaque." + a.type) : a.indisponible ? `<span title="Ce type d'attaque ne s'emploie pas">–</span>` : jetAttaque(a)}${a.dm_total || a.dm || a.parts?.length ? `, DM ${a.dm_temp || tempsArme(a, "DM") ? `<span class="fp-avec fp-temp" title="${esc(tempsArme(a, "DM"))}">${esc(a.dm_total)}</span>` : esc(a.dm_total || a.dm || "")}${esc(typeDm(a))}${a.dm_detail ? ` <span class="hint">(${esc(a.dm_detail)})</span>` : ""}${esc(partsDm(a))}` : ""}${a.portee ? ` · ${esc(a.portee)}` : ""}${texteValeurs(a, R()) ? ` · ${esc(texteValeurs(a, R()))}` : ""}${a.notes ? ` <span class="hint">${esc(a.notes)}</span>` : ""}</li>`).join("")}</ul>` : "");
  const competencesHTML = (comps, libres) => (comps.length || libres.length ? `<ul class="fp-comps">${comps.map(c => `<li>${propre(F.competences, c.cle)?.coche ? "✔ " : ""}${esc(c.nom)} <b>${inconnue("comp." + c.cle) ? manqueHTML("comp." + c.cle) : AB("comp." + c.cle, val("comp." + c.cle) ?? propre(F.competences, c.cle)?.points ?? 0)}</b></li>`).join("")}${libres.map(c => `<li>${esc(c.nom)} <b>${esc(c.valeur)}</b></li>`).join("")}</ul>` : "");
  const dmFixesHTML = () => (peutEcrire && dmFixes().length ? `<p class="hint fp-doublon">⚠ À vérifier : ${dmFixes().map(esc).join(", ")}. Les règles ajoutent déjà une caractéristique aux DM : un bonus écrit dans la formule compterait deux fois. Mettez les dés seuls dans « DM » et le reste dans le bonus de DM de l'arme.</p>` : "");
  const doublonsHTML = () => (peutEcrire && doublons().length ? `<p class="hint fp-doublon">⚠ À vérifier : ${doublons().map(esc).join(", ")} s'ajoute${doublons().length > 1 ? "nt" : ""} aux bonus des capacités. Un bonus saisi à la main pour la même capacité compterait deux fois.</p>` : "");
  // les pertes du pack (une ressource qui baisse selon un jet) : demandées par le MJ seul
  const lesPertes = () => (peutEcrire && !joueur && F.existe && F.chiffree !== false && reglesCombat()?.pertes || []);
  const reposHTML = () => (peutEcrire && (R().repos?.length || lesPertes().length || comptees().length || effetsJour()) ? `<div class="ligne">${(F.existe && R().repos || []).map((r, i) => `<button class="petit" data-repos="${i}" title="${esc(r.aide || "")}">${esc(r.nom)}</button>`).join("")}
          ${lesPertes().map((p, i) => `<button class="petit" data-perte="${i}" title="Un jet qui peut faire perdre : ${esc(p.ressource?.nom || "")}">🎲 ${esc(p.nom)}</button>`).join("")}
          ${comptees().some(x => x.par === "jour") || effetsJour() ? `<button class="petit" id="fp-jour" title="Les capacités « par jour » redeviennent utilisables ; les effets « jusqu'au Nouveau jour » prennent fin">☀ Nouveau jour</button>` : ""}</div>` : "");
  const voiesHTML = () => (F.voies.length ? `<h3 style="margin-top:12px">${esc(nomVoies())}</h3>${grilleLecture()}` : "");
  const capacitesHTML = () => (F.capacites ? `<h3 style="margin-top:12px">Capacités</h3><div class="bst-texte">${esc(F.capacites)}</div>` : "");
  const lesMonnaies = () => F.monnaies || monnaiesEnVigueur();
  const bourseTexte = () => textePieces(F.bourse, lesMonnaies());
  const totalHTML = () => { const t = texteTotal(F.bourse, lesMonnaies()); return t ? `<p class="hint pieces-total">${esc(t)}</p>` : ""; };
  function inventaireBloc() {
    const bourse = bourseTexte();
    return inventaire().length || bourse ? `<h3 style="margin-top:12px">Inventaire</h3>${inventaireHTML()}${bourse ? `<p class="hint">Bourse : ${esc(bourse)}</p>${totalHTML()}` : ""}` : "";
  }
  const champLong = c => { const v = effectif(c); return [c.nom, c.genre === "coche" ? (v ? "oui" : "") : c.genre === "carac" && v ? nomCible("carac." + v, R()) : v]; };
  const etatCivil = () => [["Sexe", F.sexe], ["Âge", F.age], ["Taille", F.taille_physique], ["Poids", F.poids], ["Divinité", F.divinite], ["Langues", F.langues]];
  function proprietesHTML(l) {
    l = l.filter(x => x[1]);
    return l.length ? `<dl class="proprietes" style="margin-top:12px">${l.map(([n, v]) => `<div><dt>${esc(n)}</dt><dd>${esc(v)}</dd></div>`).join("")}</dl>` : "";
  }
  const identiteHTML = () => proprietesHTML([...champs().filter(c => ["texte", "choix", "coche"].includes(c.genre)).map(champLong), ...etatCivil()]);
  const notesHTML = () => (!joueur && F.notes ? `<h3 style="margin-top:12px">Notes du MJ</h3><div class="bst-texte">${esc(F.notes)}</div>` : "");

  // ---------------------------------------------------------------- mise en page du pack
  const parCle = (l, cles) => cles.map(k => l.find(x => x.cle === k)).filter(Boolean);
  // le type de parcours d'une voie : son origine si le pack en fait un type, sinon le premier type de voie
  const typeDeVoie = v => (typesParcours().find(t => t.cle === v.origine && !t.champ_pj) || typesParcours().find(t => !t.champ_pj))?.cle || "";
  const TITRES = { caracteristiques: "Caractéristiques", ressources: "Ressources", derivees: "Valeurs", attaques: "Attaques", competences: "Compétences",
    champs: "Autres champs", repos: "Repos", effets: "Effets", utilisations: "Utilisations", niveaux: "Niveaux", capacites: "Capacités",
    inventaire: "Inventaire", monnaies: "Bourse", identite: "Identité", notes: "Notes du MJ" };
  // ce que cette feuille a à montrer, bloc par bloc (« * » : les compétences ajoutées à la main)
  function presents() {
    return {
      ressources: [laVie(), ...autresRessources()].filter(Boolean).map(r => r.cle), derivees: valeursVues().map(d => d.cle),
      champs: champsVus().filter(c => (enLigne(c) ? champCourt(c) : champLong(c)[1])).map(c => c.cle), caracteristiques: caracs().map(c => c.cle),
      attaques: [...new Set(F.attaques.map(a => a.type))], competences: [...listeComps().map(c => c.cle), ...(F.competences_libres?.length ? ["*"] : [])],
      repos: !!reposHTML(), effets: !!effetsHTML(), parcours: [...new Set(F.voies.map(typeDeVoie))], utilisations: comptees().length > 0,
      niveaux: !!niveauxHTML(), capacites: !!F.capacites, inventaire: inventaire().length > 0, monnaies: !!bourseTexte(),
      identite: etatCivil().some(x => x[1]), notes: !joueur && !!F.notes,
    };
  }
  // ce que quelqu'un y a saisi : masqué par le pack, le MJ en est prévenu
  function remplis() {
    const cles = (t, plein) => Object.keys(t || {}).filter(k => plein(t[k]));
    return { ...presents(), ressources: cles(F.ressources, x => x.max || x.actuel), derivees: cles(F.divers, Boolean), champs: cles(F.champs, Boolean),
      caracteristiques: cles(F.carac, Boolean), competences: [...cles(F.competences, x => x.points || x.coche), ...(F.competences_libres?.length ? ["*"] : [])],
      repos: false, effets: !!F.effets_actifs?.length };
  }
  const PREFIXE = { ressources: "ressource.", derivees: "v.", champs: "champ.", caracteristiques: "carac.", competences: "comp.", attaques: "attaque." };
  function cachesHTML(caches) {
    if (!mj || !caches.length) return "";
    const nom = ({ bloc, cles }) => (!cles ? TITRES[bloc] : cles.map(k => (k === "*" ? "compétences ajoutées" : bloc === "parcours" ? nomOrigine(k) : nomCible(PREFIXE[bloc] + k, R()))).join(", "));
    return `<p class="hint fp-doublon">⚠ Masqué par le pack système, mais rempli : ${caches.map(c => esc(nom(c))).join(", ")}. Ces données sont gardées.</p>`;
  }
  // l'élément que désigne un champ de la fiche (le métier, l'origine)
  function elementPJ(t) {
    const nom = t.champ_pj === "metier" ? fiche.data?.profil : fiche.data?.peuple;
    if (!nom) return "";
    const e = (t.champ_pj === "metier" ? REF.profils : REF.peuples).find(x => cle(x.nom) === cle(nom));
    return `<p><b>${esc(nom)}</b></p>${e?.description ? `<div class="bst-texte">${esc(e.description)}</div>` : ""}${proprietesHTML((e?.infos || []).map(i => [i.nom, i.texte]))}`;
  }
  const RENDUS = {
    // une jauge vide (un emplacement que ce PJ n'a pas) ne se montre pas ; la vie, toujours
    ressources: b => { const l = parCle(ressources(), b.cles).filter(x => x.role === "vie" || maxDe(x) || actuelDe(x) || inconnue(`ressource.${x.cle}.max`)); return l.length ? `<div class="ligne fp-chiffres">${l.map(compteur).join("")}</div>` : ""; },
    derivees: b => { const l = parCle(derivees(), b.cles).filter(d => val("v." + d.cle) !== undefined || inconnue("v." + d.cle)); return l.length ? `<div class="ligne fp-chiffres">${l.map(valeurHTML).join("")}</div>` : ""; },
    champs: b => { const l = parCle(champs(), b.cles), c = l.filter(enLigne).map(champCourt).join(""); return (c ? `<div class="ligne fp-chiffres">${c}</div>` : "") + proprietesHTML(l.filter(x => !enLigne(x)).map(champLong)); },
    caracteristiques: b => `<div class="carac">${parCle(caracs(), b.cles).map(caracHTML).join("")}</div>`,
    attaques: b => attaquesHTML(F.attaques.filter(a => b.cles.includes(a.type))),
    competences: b => competencesHTML(parCle(listeComps(), b.cles), b.cles.includes("*") ? F.competences_libres || [] : []),
    repos: reposHTML, effets: effetsHTML, utilisations: utilisationsHTML, niveaux: niveauxHTML, capacites: capacitesHTML, notes: notesHTML,
    inventaire: () => (inventaire().length ? inventaireHTML() : ""),
    monnaies: () => (bourseTexte() ? `<p>${esc(bourseTexte())}</p>${totalHTML()}` : ""),
    identite: () => proprietesHTML(etatCivil()),
    texte: b => { const c = champs().find(x => x.cle === b.champ), v = c && effectif(c); return v ? `<div class="bst-texte">${esc(v)}</div>` : ""; },
    parcours: (b, seule) => {
      const t = typesParcours().find(x => x.cle === b.type), voies = t?.champ_pj ? [] : F.voies.filter(v => typeDeVoie(v) === (b.type || ""));
      return t?.champ_pj ? elementPJ(t) : voies.length ? grilleLecture(voies, seule ? undefined : 1) : "";
    },
  };
  function blocHTML(b, seule) {
    const html = Object.hasOwn(RENDUS, b.bloc) ? RENDUS[b.bloc](b, seule) : "";
    if (!html || (Array.isArray(b.cles) && !b.cles.length)) return "";
    const t = b.bloc === "parcours" ? typesParcours().find(x => x.cle === b.type) : null;
    const defaut = b.bloc === "texte" ? champs().find(c => c.cle === b.champ)?.nom : b.bloc === "parcours" ? (t?.champ_pj ? t.nom : t?.pluriel || t?.nom || "Voies") : TITRES[b.bloc];
    // un rendu qui a déjà son titre le garde, renommé si le pack le veut
    const corps = html.startsWith("<h3") ? (b.titre ? html.replace(/^(<h3[^>]*>)[^<]*/, (_, h) => h + esc(b.titre)) : html) : `<h3>${esc(b.titre || defaut || "")}</h3>${html}`;
    return `<section class="fp-bloc" data-bloc="${esc(b.bloc)}">${corps}</section>`;
  }
  // les pages du pack, en onglets s'il y en a plusieurs ; ce qu'il ne place pas vient à la fin
  function pagesHTML(mise) {
    const pages = mise.pages.map(p => {
      const cols = p.colonnes.filter(c => c.length);
      return { titre: p.titre, cols: cols.map(c => c.map(b => blocHTML(b, cols.length < 2)).join("")).filter(Boolean) };
    }).filter(p => p.cols.length);
    const reste = mise.reste.map(b => blocHTML(b, true)).join("");
    const onglets = pages.length > 1;
    if (onglets && reste) pages.push({ titre: "Autres", cols: [reste] });
    const vue = Math.min(pagesVues.get(fiche.id) || 0, Math.max(0, pages.length - 1));
    return `${onglets ? `<div class="fp-onglets" role="tablist">${pages.map((p, i) => `<button type="button" role="tab" class="petit" data-page="${i}" aria-selected="${i === vue}">${esc(p.titre || `Page ${i + 1}`)}</button>`).join("")}</div>` : ""}
      <div class="fp-pages">${pages.map((p, i) => `<div class="fp-page" ${onglets ? `role="tabpanel" aria-label="${esc(p.titre || `Page ${i + 1}`)}"` : ""} data-cols="${Math.min(p.cols.length, 4)}"${onglets && i !== vue ? " hidden" : ""}>${p.cols.map(c => `<div class="fp-col">${c}</div>`).join("")}</div>`).join("")}</div>
      ${onglets ? "" : reste}`;
  }
  function armerOnglets() {
    const l = $$(".fp-onglets [data-page]", box);
    l.forEach((b, n) => {
      b.onclick = () => {
        pagesVues.set(fiche.id, n);
        l.forEach((x, i) => x.setAttribute("aria-selected", i === n));
        $$(".fp-page", box).forEach((p, i) => { p.hidden = i !== n; });
      };
    });
  }

  // mode libre (pas de pack) : rien à dire, sauf si la feuille porte des chiffres d'un pack retiré
  const sansPack = () => F.chiffree === false && [F.carac, F.ressources, F.champs, F.divers, F.competences, F.valeurs].some(t => Object.values(t || {})
    .some(x => (x && typeof x === "object" ? Object.values(x).some(Boolean) : x)));

  // le titre, les boutons de niveau et ce qui est à signaler : toujours en tête, hors mise en page
  const teteHTML = () => `<h3 style="flex-wrap:wrap;row-gap:6px">Feuille de personnage <span class="sp"></span><span class="hint" style="text-transform:none;letter-spacing:0">${terme("niveau") ? esc(niveauEn(F.niveau)) : ""}</span>
        ${accorde() && !joueur ? `<span class="badge" title="Le joueur fera ses choix depuis sa page">⏳ ${esc(niveauEn(F.niveau + 1))} accordé</span>${mj ? `<button class="ghost petit" id="fp-retirer-accord" title="Retirer l'accord" aria-label="${esc(`Retirer l'accord ${niveauEn(F.niveau + 1, "du ")}`)}">✕</button>` : ""}` : ""}
        ${accorde() && joueur && !fige ? `<button class="petit primary" id="fp-prendre">⬆ Passer ${esc(niveauEn(F.niveau + 1, "au "))}</button>` : ""}
        ${mj && F.existe && terme("niveau") && !["mort", "parti"].includes(fiche.data?.statut) && !(R().progression?.niveau_max && F.niveau >= R().progression.niveau_max) ? `<button class="petit" id="fp-niveau" title="Passer ${esc(niveauEn(F.niveau + 1, "au "))} : gains, rangs de voie">⬆ ${esc(niveauN(F.niveau + 1))}</button>` : ""}
        ${peutEcrire ? `<button class="petit" id="fp-modifier">✎ Modifier</button>` : ""}</h3>
      ${accorde() && joueur && !fige ? `<p class="alerte">Le MJ vous accorde ${esc(niveauEn(F.niveau + 1, "le "))} : lancez vos dés et choisissez vos rangs de voie.</p>` : ""}
      ${manquent()}
      ${F.existe ? "" : `<p class="vide">Feuille vierge${peutEcrire ? " : cliquez sur « Modifier » pour la remplir" : ""}.</p>`}
      ${sansPack() ? `<p class="alerte">Pas de pack système : les chiffres rangés sont gardés, mais ne se calculent ni ne se saisissent sans lui.</p>` : ""}
      ${resistancesHTML()}
      ${signaler()}`;
  // la disposition par défaut : les chiffres dans un cadre, puis chaque partie sous son titre
  function defautHTML() {
    const vie = laVie();
    return `<div class="bloc-combat">
        <div class="ligne" style="gap:6px 14px">
          ${vie ? compteur(vie) : ""}
          ${valeursVues().map(valeurHTML).join("")}${champsVus().filter(enLigne).map(champCourt).join("")}
          ${autresRessources().map(compteur).join("")}
        </div>
        <div class="carac">${caracs().map(caracHTML).join("")}</div>
        ${attaquesHTML()}
        ${competencesHTML(listeComps(), F.competences_libres || [])}
        ${dmFixesHTML()}
        ${doublonsHTML()}
        ${reposHTML()}
      </div>
      ${effetsHTML()}
      ${voiesHTML()}
      ${utilisationsHTML()}
      ${niveauxHTML()}
      ${capacitesHTML()}
      ${inventaireBloc()}
      ${identiteHTML()}
      ${notesHTML()}`;
  }

  function lire() {
    enLecture = true;
    redessiner = lire;
    const mise = disposer(R().feuille, presents(), remplis());
    box.innerHTML = `${teteHTML()}
      ${mise ? `${cachesHTML(mise.caches)}${dmFixesHTML()}${doublonsHTML()}${pagesHTML(mise)}` : defautHTML()}`;
    const chiffres = $(".bloc-combat", box);
    if (chiffres) chiffres.hidden = !chiffres.textContent.trim(); // sans pack ni chiffre rangé : pas de cadre vide
    armerOnglets();
    armerBulles(F.voies);
    // montée de niveau et annulation : le niveau de la fiche change, toute la fiche se repeint
    const change = r => { F = r; if (apres) apres(); else lire(); };
    const prendre = $("#fp-prendre", box);
    if (prendre) prendre.onclick = () => monterNiveau(fiche.id, fiche.nom, change, { joueur: true });
    if (peutEcrire || proposer) armerEffets();
    if (!peutEcrire) return;
    // les tables d'une arme se choisissent parmi celles du pack : il faut l'avoir lu
    $("#fp-modifier", box).onclick = async () => { if (!joueur && !reglesCombat()) await lirePack(); if (enLecture) editer(); };
    const retirer = $("#fp-retirer-accord", box);
    if (retirer) retirer.onclick = () => accorderNiveau(fiche.id, fiche.nom, false, F.modifie, change);
    const niv = $("#fp-niveau", box);
    if (niv) niv.onclick = () => monterNiveau(fiche.id, fiche.nom, change);
    const defaire = $("#fp-annuler-niveau", box);
    if (defaire) armer(defaire, `Confirmer : retour ${niveauEn(F.niveau - 1, "au ")}`, () => annulerMontee(fiche.id, F.modifie, change));
    // PV et ressources : un clic, enregistré aussitôt
    $$(".fp-res button", box).forEach(b => b.onclick = async () => {
      const x = ressources().find(r => r.cle === b.closest(".fp-res").dataset.res);
      const f = structuredClone(F);
      const actuel = Math.max(0, Math.min(maxDe(x), actuelDe(x) + +b.dataset.d));
      f.ressources = { ...f.ressources, [x.cle]: { max: 0, ...propre(f.ressources, x.cle), actuel } };
      if (await enregistrer(f)) lire();
    });
    $$("[data-repos]", box).forEach(b => b.onclick = () => reposer(R().repos[+b.dataset.repos]));
    $$("[data-perte]", box).forEach(b => b.onclick = () => perdre(lesPertes()[+b.dataset.perte]));
    const jour = $("#fp-jour", box);
    if (jour) jour.onclick = async () => {
      const f = structuredClone(F), n = effetsJour();
      const servi = Object.values(F.utilisations || {}).some(u => u.par === "jour");
      if (!servi && !n) { toast("Aucune capacité « par jour » n'avait servi."); return; }
      const fait = `Nouveau jour : capacités « par jour » rendues${n ? `, ${n} effet${n > 1 ? "s" : ""} terminé${n > 1 ? "s" : ""}` : ""}.`;
      if (mj) { // le serveur rend les capacités, termine les effets et recharge les objets
        try {
          await api("POST", "/api/feuilles/nouveau-jour", { pj: [fiche.id] });
          F = await api("GET", url);
          toast(fait);
          lire();
        } catch (e) { toast(e.message, true); }
        return;
      }
      f.utilisations = Object.fromEntries(Object.entries(f.utilisations || {}).filter(([, u]) => u.par !== "jour"));
      f.evenement = "jour"; // le serveur retire les effets « jusqu'au Nouveau jour »
      if (await enregistrer(f, fait)) lire();
    };
    // une capacité utilisée hors combat, ou remise à zéro
    $$("[data-util]", box).forEach(b => b.onclick = async () => {
      const x = comptees().find(c => c.cle === b.dataset.cle), f = structuredClone(F);
      f.utilisations = { ...(f.utilisations || {}) };
      const n = (f.utilisations[x.cle]?.n || 0) + (b.dataset.util === "plus" ? 1 : -Infinity);
      if (n > 0) f.utilisations[x.cle] = { par: x.par, n: Math.min(n, x.fois) }; else delete f.utilisations[x.cle];
      if (await enregistrer(f, b.dataset.util === "plus" ? `« ${x.nom} » utilisée.` : `« ${x.nom} » remise à zéro.`)) lire();
    });
    // l'inventaire : porter ou ôter un objet, en compter un de plus ou de moins, d'un clic
    $$("[data-porte]", box).forEach(c => c.onchange = async () => {
      const f = structuredClone(F), o = f.inventaire.find(x => x.id === +c.dataset.porte);
      o.porte = c.checked;
      await enregistrer(f, `« ${o.nom} » ${o.porte ? "porté" : "ôté"}.`);
      lire(); // refusé (emplacement pris) : la case revient
    });
    $$("[data-qte]", box).forEach(b => {
      const changer = async () => {
        const f = structuredClone(F), i = f.inventaire.findIndex(x => x.id === +b.dataset.qte), o = f.inventaire[i];
        o.quantite += +b.dataset.d;
        if (o.quantite < 1) f.inventaire.splice(i, 1);
        if (await enregistrer(f, o.quantite < 1 ? `« ${o.nom} » retiré de l'inventaire.` : "")) lire();
      };
      // le dernier exemplaire : deux clics, il quitte l'inventaire
      if (b.dataset.d === "-1" && F.inventaire.find(x => x.id === +b.dataset.qte)?.quantite === 1) armer(b, "Retirer ?", changer);
      else b.onclick = changer;
    });
  }

  // ---------------------------------------------------------------- effets actifs
  // Les bonus et malus temporaires posés sur le PJ : le MJ en ajoute à la main et les arrête ; le
  // joueur les voit. Leur part s'affiche en or sur la feuille, leur origine et leur durée au survol.
  const effetsJour = () => (F.effets_actifs || []).filter(a => a.duree?.genre === "jour").length;
  function effetsHTML() {
    const l = F.effets_actifs || [];
    return (l.length || (mj && F.existe && F.chiffree !== false) ? effetsActifsHTML(l) : "") + (mj && F.existe ? utiliserHTML() : "") + (joueur && proposer && F.existe ? proposerHTML() : "");
  }
  // le joueur propose d'utiliser un objet ou une capacité ; il voit ce qui attend le MJ et ce que
  // le MJ a décidé
  function proposerHTML() {
    const u = F.utilisables || [], props = F.propositions || [];
    annoncerDecisions(props);
    const attente = props.filter(p => !p.statut), tranchees = props.filter(p => p.statut).slice(-3).reverse();
    if (!u.length && !props.length) return "";
    return `${u.length ? `<h3 style="margin-top:12px">Utiliser <small class="hint">le MJ valide</small></h3><div class="fp-utiliser">${u.map(x => `<button class="petit" data-proposer="${esc(x.source)}"${x.epuise ? " disabled" : ""}
        title="${esc(x.texte)}">${x.genre === "capacite" ? "✦" : "⚗"} ${esc(x.nom)}${x.reste ? ` <span class="hint">${esc(x.reste)}</span>` : ""}</button>`).join("")}</div>` : ""}
      ${attente.length || tranchees.length ? `<ul class="fp-propositions">${attente.map(p => `<li><span class="fp-prop-attente">⏳ En attente du MJ</span> <b>${esc(p.nom)}</b>${p.jets?.length ? ` <span class="hint">jet : ${p.jets.join(", ")}</span>` : ""}
          <button class="ghost petit" data-retirer-prop="${p.id}">Retirer</button></li>`).join("")}
        ${tranchees.map(p => `<li class="${p.statut === "validee" ? "fp-prop-ok" : "fp-prop-non"}">${p.statut === "validee" ? "✔ Validée" : "✘ Refusée"} : <b>${esc(p.nom)}</b>${p.texte ? ` <span class="hint">${esc(p.texte)}</span>` : ""}</li>`).join("")}</ul>` : ""}`;
  }
  function annoncerDecisions(props) {
    const avant = propositionsVues.get(fiche.id), maintenant = new Map(props.map(p => [p.id, p.statut || ""]));
    propositionsVues.set(fiche.id, maintenant);
    if (!avant) return;
    for (const p of props) {
      if (p.statut && avant.get(p.id) === "") toast(p.statut === "validee" ? `Le MJ a validé « ${p.nom} »${p.texte ? ` : ${p.texte}` : ""}.` : `Le MJ a refusé « ${p.nom} »${p.texte ? ` : ${p.texte}` : ""}.`, p.statut !== "validee");
    }
  }
  // ce que le MJ peut utiliser pour le PJ (objets, capacités qui ont un effet), et les dernières
  // utilisations, qu'il annule
  function utiliserHTML() {
    const u = F.utilisables || [], d = (F.usages || []).slice(-5).reverse();
    if (!u.length && !d.length) return "";
    return `${u.length ? `<h3 style="margin-top:12px">Utiliser</h3><div class="fp-utiliser">${u.map(x => `<button class="petit" data-utiliser="${esc(x.source)}"${x.epuise ? " disabled" : ""}
        title="${esc(x.texte)}">${x.genre === "capacite" ? "✦" : "⚗"} ${esc(x.nom)}${x.reste ? ` <span class="hint">${esc(x.reste)}</span>` : ""}</button>`).join("")}</div>` : ""}
      ${d.length ? `<details class="fp-usages"><summary>Dernières utilisations (${(F.usages || []).length})</summary><ul>${d.map(x => `<li><b>${esc(x.nom)}</b>
        <span>${esc(x.texte || "")}</span> <span class="hint">${x.le ? esc(dateHeure(x.le)) : ""}</span>
        <button class="ghost petit" data-annuler-usage="${x.id}" title="Défaire : consommation, effet, ressources">Annuler</button></li>`).join("")}</ul></details>` : ""}`;
  }
  function effetsActifsHTML(l) {
    return `<h3 style="margin-top:12px" class="fp-effets-titre">Effets actifs${mj && F.existe && F.chiffree !== false ? ` <span class="sp"></span><button class="petit" id="fp-effet-ajout" title="Poser à la main un bonus ou un malus temporaire">＋ Effet</button>` : ""}</h3>
      ${l.length ? `<ul class="fp-effets">${l.map(a => `<li><span class="fp-temp-pastille" aria-hidden="true"></span>${a.cache && !mj ? `<b>✦ effet</b>` : `<b>${esc(a.origine)}</b>${a.cache ? ` <span class="hint" title="Caché aux joueurs et à la table : ils n'en voient que « effet » et sa durée">🙈 caché</span>` : ""} <span>${esc(texteActif(a))}</span>`}
        <span class="hint">${esc(dureeActif(a))}</span>${mj ? `<button class="ghost petit" data-arreter="${a.id}" title="Arrêter cet effet maintenant">Arrêter</button>` : ""}</li>`).join("")}</ul>` : `<p class="hint">Aucun effet en cours.</p>`}`;
  }
  function armerEffets() {
    const changer = r => { F = r; lire(); };
    $$("[data-arreter]", box).forEach(b => armer(b, "Confirmer l'arrêt", async () => {
      try { changer(await api("POST", `/api/feuilles/${fiche.id}/effets/${b.dataset.arreter}/arreter`, { modifie: F.modifie })); toast("Effet arrêté."); }
      catch (e) { toast(e.message, true); }
    }));
    const ajout = $("#fp-effet-ajout", box);
    if (ajout) ajout.onclick = () => poserEffet(changer);
    $$("[data-utiliser]", box).forEach(b => { b.onclick = () => utiliser(b.dataset.utiliser, changer).catch(e => toast(e.message, true)); });
    $$("[data-proposer]", box).forEach(b => { b.onclick = () => proposerUsage(b.dataset.proposer, changer).catch(e => toast(e.message, true)); });
    $$("[data-retirer-prop]", box).forEach(b => armer(b, "Confirmer", async () => {
      try { changer(await api("POST", `/api/joueur/pj/${fiche.id}/propositions/${b.dataset.retirerProp}/retirer`, {})); toast("Proposition retirée."); }
      catch (e) { toast(e.message, true); }
    }));
    $$("[data-annuler-usage]", box).forEach(b => armer(b, "Confirmer l'annulation", async () => {
      try { changer(await api("POST", `/api/feuilles/${fiche.id}/usages/${b.dataset.annulerUsage}/annuler`, { modifie: F.modifie })); toast("Utilisation annulée."); }
      catch (e) { toast(e.message, true); }
    }));
  }
  // avertir sans bloquer (PV déjà au maximum, effet déjà actif), d'après l'aperçu du serveur
  const avertHTML = l => lignesAvertissements(l).map(x => `<p class="alerte">${esc(x)}</p>`).join("");
  // un effet sur l'arme choisie : « déjà actif » dépend de l'arme ; l'aperçu se relit à chaque choix
  function suivreArme(voile, a, armes, url, corps) {
    const sel = $("[data-p=arme]", voile);
    if (!a.arme || !sel) return;
    const relire = async () => {
      const choisie = sel.value, x = armes[+choisie];
      if (!x) return;
      try {
        const b = await api("POST", url, { ...corps, essai: true, arme: { objet: x.objet || 0, nom: x.nom } });
        if (sel.value !== choisie) return; // une autre arme choisie entre-temps : sa réponse fait foi
        $("[data-p=avert]", voile).innerHTML = avertHTML(b.avertissements);
      } catch { /* l'aperçu d'avant reste */ }
    };
    sel.addEventListener("change", relire);
    relire();
  }
  // la fenêtre du joueur : le rappel, ce qui se passera si le MJ valide, son jet réel à saisir
  // (« Lancer » si les dés virtuels sont là), l'arme visée
  async function proposerUsage(source, changer) {
    const url = `/api/joueur/pj/${fiche.id}/utiliser`;
    const a = await api("POST", url, { source, essai: true });
    const armes = F.attaques || [];
    const ligne = source.startsWith("ligne:") ? inventaire().find(o => String(o.id) === source.slice(6)) : null;
    const texte = ligne?.utilisation ? texteUtilisation(ligne.utilisation, R().repos) : a.texte;
    const { voile, fermer } = dialogue(`Utiliser « ${a.nom} »`, `<form class="colonne fp-utiliser-boite" style="gap:8px">
        ${a.rappel ? `<p class="fp-rappel">${esc(a.rappel)}</p>` : ""}
        <p><b>Si le MJ valide</b> : ${esc(texte || "rien de chiffré")}</p>
        <div data-p="avert">${avertHTML(a.avertissements)}</div>
        ${(a.des || []).map((f, i) => `<label class="champ"><span>${esc(libelleJet(f))}</span>
          <span class="ligne"><input type="number" min="0" max="999" required data-jet="${i}" style="width:7em">${desJoueur ? `<button type="button" class="petit" data-lancer="${i}" data-formule="${esc(f)}">🎲 Lancer</button>` : ""}</span></label>`).join("")}
        ${a.arme ? `<label class="champ"><span>Arme visée</span><select data-p="arme">${armes.map((x, i) => `<option value="${i}">${esc(x.nom)}</option>`).join("")}</select></label>` : ""}
        ${a.epuise ? `<p class="alerte">Plus rien à utiliser (${esc(a.reste)}).</p>` : ""}
        <p class="alerte" data-p="err" hidden></p>
        <div class="ligne"><button type="submit" class="primary"${a.epuise ? " disabled" : ""}>Proposer au MJ</button><button type="button" class="ghost" data-p="annuler">Annuler</button></div></form>`, { piege: true, croix: true, classe: "fp-effet-boite" });
    const q = k => $(`[data-p=${k}]`, voile);
    q("annuler").onclick = fermer;
    suivreArme(voile, a, armes, url, { source });
    $$("[data-lancer]", voile).forEach(b => {
      b.onclick = async () => {
        try { $(`[data-jet="${b.dataset.lancer}"]`, voile).value = (await api("POST", "/api/joueur/des", { formule: b.dataset.formule, libelle: a.nom, pj: fiche.id })).total; }
        catch (e) { toast(e.message, true); }
      };
    });
    $("form", voile).onsubmit = async e => {
      e.preventDefault();
      const arme = a.arme ? armes[+q("arme").value] : null;
      try {
        const r = await api("POST", url, { source, jets: $$("[data-jet]", voile).map(x => +x.value), arme: arme ? { objet: arme.objet || 0, nom: arme.nom } : undefined });
        fermer();
        toast("Proposé au MJ : il valide ou refuse.");
        changer(r);
      } catch (ex) { q("err").textContent = ex.message; q("err").hidden = false; }
    };
  }
  // la fenêtre « Utiliser » : le rappel, ce qui va se passer, le jet réel de chaque dé à saisir
  // (« Lancer » si les dés virtuels sont là), l'arme visée, et le choix quand un autre effet change
  // déjà la même valeur
  const MODES = { cumuler: "Cumuler : les deux comptent", fort: "Le plus fort : garder la plus grande valeur", remplacer: "Remplacer : retirer l'autre effet" };
  async function utiliser(source, changer) {
    const a = await api("POST", `/api/feuilles/${fiche.id}/utiliser`, { source, essai: true });
    const armes = F.attaques || [], des = fonctionActive("des");
    let conflits = a.conflits || [];
    // le texte, avec le nom des repos des règles
    const ligne = source.startsWith("ligne:") ? inventaire().find(o => String(o.id) === source.slice(6)) : null;
    const texteDe = () => ligne?.utilisation ? texteUtilisation(ligne.utilisation, R().repos) : a.texte;
    const cumulHTML = () => conflits.length ? `<fieldset class="fp-cumul"><legend>D'autres effets changent déjà ${esc(conflits.map(c => c.libelle).join(", "))}</legend>
          <p class="hint">${conflits.map(c => `${esc(c.libelle)} : ${c.actuels.map(x => `${esc(x.origine)} ${signe(x.valeur)}`).join(", ")} ; ${esc(a.nom)} ${signe(c.nouveau)}`).join("<br>")}</p>
          ${conflits.some(c => c.oppose) ? `<p class="hint">Un bonus face à un malus : « Cumuler » les fait compter tous les deux.</p>` : ""}
      ${(a.modes || Object.keys(MODES)).map(m => `<label class="ligne"><input type="radio" name="cumul" value="${m}"${m === "cumuler" ? " checked" : ""}> ${esc(MODES[m] || m)}</label>`).join("")}</fieldset>` : "";
    const { voile, fermer } = dialogue(`Utiliser « ${a.nom} »`, `<form class="colonne fp-utiliser-boite" style="gap:8px">
        ${a.rappel ? `<p class="fp-rappel">${esc(a.rappel)}</p>` : ""}
        <p><b>Ce qui va se passer</b> : ${esc(texteDe() || "rien de chiffré")}${a.genre === "capacite" && a.reste ? ` <span class="hint">(${esc(a.reste)})</span>` : ""}</p>
        <div data-p="avert">${avertHTML(a.avertissements)}</div>
        ${(a.des || []).map((f, i) => `<label class="champ"><span>${esc(libelleJet(f))}</span>
          <span class="ligne"><input type="number" min="0" max="999" required data-jet="${i}" style="width:7em">${des ? `<button type="button" class="petit" data-lancer="${i}" data-formule="${esc(f)}">🎲 Lancer</button>` : ""}</span></label>`).join("")}
        ${a.arme ? `<label class="champ"><span>Arme visée</span><select data-p="arme">${armes.map((x, i) => `<option value="${i}">${esc(x.nom)}</option>`).join("")}</select></label>` : ""}
        <div data-p="cumul">${cumulHTML()}</div>
        ${a.epuise ? `<p class="alerte">Plus rien à utiliser (${esc(a.reste)}).</p>` : ""}
        <p class="alerte" data-p="err" hidden></p>
        <div class="ligne"><button type="submit" class="primary"${a.epuise ? " disabled" : ""}>Utiliser</button><button type="button" class="ghost" data-p="annuler">Annuler</button></div></form>`, { piege: true, croix: true, classe: "fp-effet-boite" });
    const q = k => $(`[data-p=${k}]`, voile);
    q("annuler").onclick = fermer;
    suivreArme(voile, a, armes, `/api/feuilles/${fiche.id}/utiliser`, { source });
    $$("[data-lancer]", voile).forEach(b => {
      b.onclick = async () => {
        try {
          const r = await api("POST", "/api/des", { formule: b.dataset.formule, libelle: a.nom });
          $(`[data-jet="${b.dataset.lancer}"]`, voile).value = r.total;
        } catch (e) { toast(e.message, true); }
      };
    });
    $("form", voile).onsubmit = async e => {
      e.preventDefault();
      const arme = a.arme ? armes[+q("arme").value] : null;
      try {
        // l'arme choisie peut croiser un autre effet : le choix du cumul apparaît d'abord
        if (arme && !conflits.length) {
          const b = await api("POST", `/api/feuilles/${fiche.id}/utiliser`, { source, essai: true, arme: { objet: arme.objet || 0, nom: arme.nom } });
          if (b.conflits?.length) { conflits = b.conflits; q("cumul").innerHTML = cumulHTML(); return; }
        }
        const r = await api("POST", `/api/feuilles/${fiche.id}/utiliser`, { source, modifie: F.modifie,
          jets: $$("[data-jet]", voile).map(x => +x.value),
          arme: arme ? { objet: arme.objet || 0, nom: arme.nom } : undefined,
          cumul: conflits.length ? $("[name=cumul]:checked", voile)?.value : undefined });
        fermer();
        toast(`${a.nom} : ${r.usage?.texte || "utilisé"}.`);
        changer(r);
      } catch (ex) {
        // l'arme choisie croise un autre effet : le choix du cumul apparaît
        if (ex.status === 409 && ex.data?.conflits?.length && !conflits.length) { conflits = ex.data.conflits; q("cumul").innerHTML = cumulHTML(); }
        q("err").textContent = ex.message; q("err").hidden = false;
      }
    };
  }
  // la fenêtre « Poser un effet » : son origine, ce qu'il change, sa durée, l'arme visée s'il le faut
  function poserEffet(changer) {
    const armes = F.attaques || [];
    const { voile, fermer } = dialogue("Poser un effet", `<form class="colonne" style="gap:8px">
        <label class="champ"><span>Origine <small>ce qui le donne : un sort, une potion…</small></span><input data-p="origine" required maxlength="120"></label>
        <div data-p="effet"></div>
        <label class="champ" data-p="arme-zone" hidden><span>Arme visée</span><select data-p="arme">${armes.map((a, i) => `<option value="${i}">${esc(a.nom)}</option>`).join("")}</select></label>
        <label class="t-coche"><input type="checkbox" data-p="cache"> Effet caché</label>
        <p class="hint" style="margin:-4px 0 0">Caché : le joueur et la table n'en voient que « effet » et sa durée.</p>
        <p class="alerte" data-p="err" hidden></p>
        <div class="ligne"><button type="submit" class="primary">Poser</button><button type="button" class="ghost" data-p="annuler">Annuler</button></div></form>`, { piege: true, croix: true, classe: "fp-effet-boite" });
    const q = k => $(`[data-p=${k}]`, voile);
    const ed = editeurEffet(q("effet"), { duree: { genre: "combat" } }, { immediat: false });
    const veutArme = () => (ed.valeur()?.bonus || []).some(b => b.cible.startsWith("arme."));
    voile.addEventListener("change", () => { q("arme-zone").hidden = !veutArme(); });
    voile.addEventListener("click", () => setTimeout(() => { q("arme-zone").hidden = !veutArme(); }));
    q("annuler").onclick = fermer;
    q("origine").focus();
    $("form", voile).onsubmit = async e => {
      e.preventDefault();
      const effet = ed.valeur(), err = q("err");
      const a = armes[+q("arme").value];
      try {
        const r = await api("POST", `/api/feuilles/${fiche.id}/effets`, { origine: q("origine").value.trim(), effet: effet || {},
          arme: veutArme() && a ? { objet: a.objet || 0, nom: a.nom } : undefined, cache: q("cache").checked || undefined, modifie: F.modifie });
        fermer();
        toast("Effet posé.");
        changer(r);
      } catch (ex) { err.textContent = ex.message; err.hidden = false; }
    };
  }

  // ---------------------------------------------------------------- inventaire
  const inventaire = () => F.inventaire || [];
  const emplacements = () => F.emplacements || [];
  const nomEmplacement = c => emplacements().find(e => e.cle === c)?.nom || c;
  const chiffres = o => texteChiffres(o, R());
  function inventaireHTML() {
    // ce qui est porté d'abord, dans l'ordre des emplacements ; puis le reste, dans l'ordre saisi
    const rang = o => (o.porte ? 0 : 1) * 1000 + Math.max(0, emplacements().findIndex(e => e.cle === o.emplacement));
    const l = inventaire().map((o, i) => [o, i]).sort((a, b) => rang(a[0]) - rang(b[0]) || a[1] - b[1]).map(x => x[0]);
    return `<ul class="fp-inv">${l.map(o => `<li class="${o.porte ? "porte" : ""}">
        ${o.emplacement && peutEcrire ? `<label class="fp-porte" title="${o.porte ? "Ôter" : "Porter"} (${esc(nomEmplacement(o.emplacement))})"><input type="checkbox" data-porte="${o.id}"${o.porte ? " checked" : ""} aria-label="Porter « ${esc(o.nom)} »"></label>` : `<span class="fp-porte">${o.porte ? "✔" : ""}</span>`}
        <span class="fp-inv-nom">${o.fiche && !joueur ? `<a href="#/f/${o.fiche}" title="Objet du monde : sa fiche"><b>${esc(o.nom)}</b> 🔗</a>` : `<b>${esc(o.nom)}</b>`}${o.quantite > 1 ? ` <span class="num">×${o.quantite}</span>` : ""}
          ${o.emplacement ? `<span class="hint">${esc(nomEmplacement(o.emplacement))}</span>` : ""}
          ${chiffres(o) ? `<span class="${o.porte ? "fp-objet" : "hint"}">${esc(chiffres(o))}</span>` : ""}
          ${o.utilisation ? `<span class="hint fp-inv-util" title="Quand on l'utilise">⚗ ${esc(texteUtilisation(o.utilisation, R().repos))}</span>` : ""}
          ${o.notes ? `<span class="hint">${esc(o.notes)}</span>` : ""}</span>
        ${peutEcrire ? `<span class="fp-qte"><button class="ghost petit" data-qte="${o.id}" data-d="-1" aria-label="« ${esc(o.nom)} » −1">−</button><button class="ghost petit" data-qte="${o.id}" data-d="1" aria-label="« ${esc(o.nom)} » +1">+</button></span>` : ""}
      </li>`).join("")}</ul>`;
  }

  // historique des montées de niveau, la plus récente d'abord ; le MJ peut annuler la dernière
  const mj = peutEcrire && !joueur;
  const accorde = () => !!terme("niveau") && F.niveau_accorde === F.niveau + 1; // un niveau accordé par le MJ, que le joueur n'a pas pris
  function niveauxHTML() {
    const l = F.niveaux || [];
    if (!l.length || !terme("niveau")) return "";
    const derniere = l.at(-1);
    return `<h3 style="margin-top:12px">${terme("niveau") === "Niveau" ? "Niveaux" : esc(terme("niveau"))}${F.points_capacite ? ` <span class="sp"></span><span class="hint" style="text-transform:none;letter-spacing:0">${F.points_capacite} point${F.points_capacite > 1 ? "s" : ""} de capacité gardé${F.points_capacite > 1 ? "s" : ""}</span>` : ""}</h3>
      <ul class="fp-niveaux">${l.slice().reverse().map(m => `<li><b>${esc(niveauN(m.niveau))}</b> <span class="hint">${esc(dateHeure(m.quand))}</span> · ${esc(texteMontee(m, R()))}</li>`).join("")}</ul>
      ${mj && derniere.niveau === F.niveau ? `<div class="ligne"><button class="petit ghost" id="fp-annuler-niveau" title="Défait la montée ${esc(niveauEn(derniere.niveau, "au "))} : niveau, gains et rangs reviennent à ce qu'ils étaient">↶ Annuler la montée ${esc(niveauEn(derniere.niveau, "au "))}</button></div>` : ""}`;
  }

  // capacités dont les utilisations se comptent (calculées par le serveur), et leur remise à zéro
  const comptees = () => F.comptees || [];
  const libPar = p => libellePar(p, R().repos);
  function utilisationsHTML() {
    const l = comptees();
    if (!l.length) return "";
    return `<h3 style="margin-top:12px">Utilisations</h3><ul class="fp-utils">${l.map(x => {
      const n = x.par === "combat" ? null : (F.utilisations?.[x.cle]?.n || 0);
      return `<li><b>${esc(x.nom)}</b> <span class="hint">${esc(x.voie)}, rang ${x.rang}</span> ·
        ${n === null ? `${x.fois} ${libPar(x.par)} <span class="hint">(comptées dans le combat)</span>` : `<span class="${n >= x.fois ? "fp-epuise" : ""}">${texteRestantes(x.fois - n, x.fois)}</span> ${esc(libPar(x.par))}`}
        ${peutEcrire && n !== null ? `${n < x.fois ? `<button class="ghost petit" data-util="plus" data-cle="${esc(x.cle)}" title="Utilisée hors combat">＋1</button>` : ""}${n ? `<button class="ghost petit" data-util="zero" data-cle="${esc(x.cle)}" title="Remettre à zéro">↺</button>` : ""}` : ""}</li>`;
    }).join("")}</ul>`;
  }

  // un repos des règles : le serveur calcule ce qu'il coûte et ce qu'il rend ; son dé se lance par
  // l'application, ou se saisit s'il a été lancé à la table
  async function reposer(r) {
    const faire = async de => {
      const avant = (F.effets_actifs || []).length;
      const rep = await api("POST", joueur ? `/api/joueur/pj/${fiche.id}/repos` : `/api/feuilles/${fiche.id}/repos`, { cle: r.cle, de, modifie: F.modifie || undefined });
      F = rep;
      const finis = avant - (F.effets_actifs || []).length;
      toast(`${rep.message}${finis > 0 ? ` ; ${finis} effet${finis > 1 ? "s" : ""} terminé${finis > 1 ? "s" : ""}` : ""}`);
      lire();
    };
    const refus = async e => {
      toast(e.status === 409 ? "La feuille a été modifiée ailleurs : elle est rechargée." : e.message, true);
      if (e.status === 409) { F = await api("GET", url); lire(); }
    };
    const champ = r.de ? champs().find(c => c.cle === r.de.slice(6)) : null;
    const de = champ ? String(effectif(champ) || "") : r.de || "", { n, faces } = desEcrits(de), max = n * faces;
    if (!faces) { await faire().catch(refus); return; }
    const { voile, fermer } = dialogue(r.nom, `<form class="colonne" style="gap:8px">
        ${r.aide ? `<p class="hint">${esc(r.aide)}</p>` : ""}
        <label class="champ"><span>${esc(libelleJet(/^d/.test(de) ? "1" + de : de))}</span><input type="number" data-p="de" min="${n}" max="${max}" inputmode="numeric" placeholder="${n} à ${max}" style="width:8em"></label>
        <p class="hint">${n > 1 ? "Entrez le total de vos dés, ou laissez vide : l'application les lance." : "Entrez le résultat de votre dé, ou laissez vide : l'application le lance."}</p>
        <p class="alerte" data-p="err" hidden></p>
        <div class="ligne"><button type="submit" class="primary">Valider</button><button type="button" class="ghost" data-p="annuler">Annuler</button></div></form>`, { piege: true, croix: true, classe: "fp-effet-boite" });
    const q = k => $(`[data-p=${k}]`, voile);
    q("annuler").onclick = fermer;
    q("de").focus();
    $("form", voile).onsubmit = async e => {
      e.preventDefault();
      try { await faire(q("de").value === "" ? undefined : +q("de").value); fermer(); }
      catch (ex) {
        if (ex.status === 409) { fermer(); await refus(ex); return; }
        q("err").textContent = ex.message; q("err").hidden = false;
      }
    };
  }

  // une perte du pack : le MJ dit ce que coûte la scène, le serveur lance (ou lit le dé saisi) et retire
  function perdre(p) {
    const jet = reglesCombat()?.jets?.find(j => j.cle === p.jet), d0 = desASaisir(jet);
    const { voile, fermer } = dialogue(`${p.nom} : ${fiche.nom}`, `<form class="colonne" style="gap:8px">
        <p class="hint">Ce que coûte la scène en ${esc(p.ressource?.nom || "")}, selon le jet : un nombre ou des dés. Le joueur voit ce qui lui reste, jamais ce jet ni ces montants.</p>
        ${champsMontants(p)}
        ${casesVariantes(jet)}
        <div class="ligne"><label class="champ"><span>Bonus divers</span><input type="number" data-p="divers" value="0" style="width:6em"></label>
        <label class="champ"><span data-p="lib">Dé lancé</span><input data-p="des" inputmode="numeric" autocomplete="off" style="width:8em"></label></div>
        <p class="hint">Dé vide : l'application le lance.</p>
        <p class="alerte" data-p="err" hidden></p>
        <div class="ligne"><button type="submit" class="primary">Valider</button><button type="button" class="ghost" data-p="annuler">Annuler</button></div></form>`, { piege: true, croix: true, classe: "fp-effet-boite" });
    const q = k => $(`[data-p=${k}]`, voile), form = $("form", voile);
    const dire = () => { const d = jet ? desASaisir(jet, variantesCochees(form)) : d0; q("lib").textContent = d.n === 1 ? "Dé lancé" : "Dés gardés"; q("des").placeholder = d.faces ? `${d.n > 1 ? d.n : ""}d${d.faces}` : ""; direAnnulees(form, jet); };
    form.addEventListener("change", dire); dire();
    q("annuler").onclick = fermer;
    $("[data-montant]", form).focus();
    form.onsubmit = async e => {
      e.preventDefault();
      const saisi = q("des").value.trim(), des = lireDes(saisi);
      try {
        if (saisi && !des) throw new Error("Le dé lancé est un nombre.");
        const rep = await api("POST", `/api/feuilles/${fiche.id}/pertes`, { cle: p.cle, montants: lireMontants(form), variantes: variantesCochees(form),
          divers: Math.trunc(+q("divers").value) || 0, ...(saisi ? { des } : {}), modifie: F.modifie || undefined });
        F = rep; fermer(); toast(rep.message.replace(/\*\*/g, "")); lire();
      } catch (ex) {
        if (ex.status === 409) { fermer(); toast("La feuille a été modifiée ailleurs : elle est rechargée.", true); F = await api("GET", url); lire(); return; }
        q("err").textContent = ex.message; q("err").hidden = false;
      }
    };
  }

  // ---------------------------------------------------------------- édition
  function editer() {
    enLecture = false;
    bulle().hidden = true;
    const f = structuredClone(F), rg = R();
    // à côté d'un champ saisi, ce que les capacités et les objets portés y ajoutent
    const chiffree = F.chiffree !== false;
    const nomB = (nom, k) => {
      const b = bonusDe(k), d = E().detail.filter(touche(k));
      if (!b || !d.length) return esc(nom);
      const qui = [d.some(x => !x.objet) && "capacités", d.some(x => x.objet) && "objets"].filter(Boolean).join(" et ");
      return `${esc(nom)} <small class="${d.every(x => x.objet) ? "fp-objet" : "fp-bonus"}">${signe(b)} ${qui}</small>`;
    };
    // les tables par clé du pack : data-t (la table) et data-k (la clé) ; vide, la valeur est retirée
    const saisie = (nom, t, k, v, plus = "") => `<label class="champ"><span>${nom}</span><input data-t="${t}" data-k="${esc(k)}" value="${esc(v ?? "")}" ${plus}></label>`;
    const VIDE = ' placeholder="à saisir" data-manque'; // laissé vide, il reste à saisir
    const borne = (min, max) => `${min != null ? `min="${esc(min)}"` : ""} ${max != null ? `max="${esc(max)}"` : ""}`;
    const nombre = (nom, chemin, plus = "") => `<label class="champ"><span>${nom}</span><input type="number" data-p="${chemin}" value="${esc(chemin.split(".").reduce((x, k) => x?.[k], f) ?? 0)}" ${plus}></label>`;
    // un champ du pack selon son genre ; sans saisie, il montre sa valeur effective (et ne l'écrit pas)
    function champHTML(c) {
      const v = effectif(c), nom = nomB(c.nom, "champ." + c.cle), attr = `data-t="champs" data-k="${esc(c.cle)}" data-genre="${esc(c.genre)}"${propre(f.champs, c.cle) === undefined ? ` data-avant="${esc(c.genre === "coche" ? !!v : v ?? "")}"` : ""}`;
      if (c.genre === "coche") return `<label class="t-coche"><input type="checkbox" ${attr}${v ? " checked" : ""}> ${nom}</label>`;
      let choix = null;
      if (c.genre === "choix" || (c.genre === "de" && c.options?.length)) choix = (c.options || []).map(o => [o, o]);
      if (c.genre === "carac") choix = (c.options?.length ? c.options : (R().caracteristiques || []).map(x => x.cle)).map(k => [k, court(R().caracteristiques?.find(x => x.cle === k) || { cle: k })]);
      if (!choix) return `<label class="champ"><span>${nom}</span><input ${attr} type="${c.genre === "nombre" ? "number" : "text"}" value="${esc(v ?? "")}" ${c.genre === "nombre" ? borne(c.min, c.max) : ""}></label>`;
      if (c.genre !== "de" || !v) choix.unshift(["", `— ${c.vide || "aucun"} —`]);
      if (v && !choix.some(([k]) => k === v)) choix.push([v, `${v} (hors des règles)`]);
      return `<label class="champ"><span>${nom}</span><select ${attr}>${choix.map(([k, n]) => `<option value="${esc(k)}"${k === (v ?? "") ? " selected" : ""}>${esc(n)}</option>`).join("")}</select></label>`;
    }
    const texte = (nom, chemin, plus = "") => `<label class="champ"><span>${nom}</span><input data-p="${chemin}" value="${esc(chemin.split(".").reduce((x, k) => x?.[k], f) ?? "")}" ${plus}></label>`;
    const profil = terme("metier") && REF.profils.find(p => cle(p.nom) === cle(fiche.data.profil));
    const vie = laVie(), listeRes = chiffree ? [...(vie ? [vie] : []), ...ressources().filter(r => r !== vie)].filter(r => !r.max) : [];
    const resHTML = r => saisie(nomB(`${court(r)} max`, `ressource.${r.cle}.max`), "ressources", r.cle, aSaisir("ressource." + r.cle) ? "" : propre(f.ressources, r.cle)?.max ?? 0, `type="number" min="${r.role === "vie" ? 1 : 0}"${aSaisir("ressource." + r.cle) ? VIDE : ""}`);
    const listeChamps = chiffree ? champs() : [];
    const enListe = c => c.genre === "nombre" || c.genre === "de";
    const diversHTML = l => l.map(d => saisie(nomB(`${court(d)}, divers`, "v." + d.cle), "divers", d.cle, propre(f.divers, d.cle) ?? 0, 'type="number"')).join("");
    const defense = chiffree ? derivees().filter(d => d.divers && !deAttaque(d)) : [], attaques = chiffree ? derivees().filter(d => d.divers && deAttaque(d)) : [];
    const comps = chiffree ? (R().competences || []).filter(c => c.saisie === "points" || c.saisie === "coche") : [];
    const plus = (R().attaques || []).filter(a => a.degats_plus).map(a => `${nomFormule(a.degats_plus)} (${a.nom})`);
    const resistances = chiffree ? champsResistances(f.resistances, rg) : "";
    const libre = (c = { nom: "", valeur: 0 }) => `<div class="fp-libre ligne"><input data-l="nom" value="${esc(c.nom)}" placeholder="Compétence" aria-label="Compétence" maxlength="120">
        <input data-l="valeur" type="number" value="${esc(c.valeur)}" aria-label="Valeur" style="width:6em"><button type="button" class="ghost petit" data-retirer aria-label="Retirer">✕</button></div>`;
    box.innerHTML = `<h3>Feuille de personnage</h3>
      <form id="fp-form" class="colonne" style="gap:12px" novalidate>
        ${chiffree ? `
        <div class="bst-grille">${caracs().map(c => saisie(nomB(court(c), "carac." + c.cle), "carac", c.cle, propre(f.carac, c.cle) ?? (aSaisir("carac." + c.cle) ? "" : 0), `type="number" ${borne(c.min || null, c.max || null)}${aSaisir("carac." + c.cle) ? VIDE : ""}`)).join("")}</div>
        <div class="bst-grille">
          ${listeRes.filter(r => r === vie).map(resHTML).join("")}${listeChamps.filter(enListe).map(champHTML).join("")}${F.critique === false ? "" : nombre("Critique sur <small>0 : le maximum du dé</small>", "crit", 'min="0"')}
          ${listeRes.filter(r => r !== vie).map(resHTML).join("")}${listeChamps.filter(c => !enListe(c)).map(champHTML).join("")}
        </div>
        ${defense.length ? `<h3>${esc(defense.map((d, i) => (i ? d.nom.toLowerCase() : d.nom)).join(" et "))}</h3>
        <div class="bst-grille">${diversHTML(defense)}</div>
        <p class="hint">Les objets qui protègent se portent dans l'inventaire : leurs bonus s'y saisissent.</p>` : ""}
        <h3>Attaques</h3>
        ${attaques.length ? `<div class="bst-grille">${diversHTML(attaques)}</div>` : ""}
        <div class="colonne" style="gap:6px" id="fp-atks"></div>
        <div><button type="button" class="petit" id="fp-atk">＋ Attaque</button></div>
        <p class="hint">Le bonus d'attaque est calculé par les règles, plus le bonus d'attaque de l'arme. Les DM : les dés de l'arme${plus.length ? ` + ${esc(plus.join(", "))}` : ""} + bonus de DM de l'arme. Une arme portée de l'inventaire ajoute sa ligne d'elle-même.</p>
        ${resistances ? `<h3>Résistances et vulnérabilités</h3>
        <p class="hint">Celles des objets portés, des effets et des capacités s'ajoutent d'elles-mêmes.</p>${resistances}` : ""}
        ${comps.length || R().competences_libres ? `<h3>Compétences</h3>
        <div class="bst-grille">${comps.map(c => c.saisie === "coche"
          ? `<label class="t-coche"><input type="checkbox" data-comp="${esc(c.cle)}" data-s="coche"${propre(f.competences, c.cle)?.coche ? " checked" : ""}> ${esc(c.nom)}</label>`
          : `<label class="champ"><span>${nomB(c.nom, "comp." + c.cle)}</span><input type="number" data-comp="${esc(c.cle)}" data-s="points" value="${esc(propre(f.competences, c.cle)?.points ?? 0)}"></label>`).join("")}</div>
        ${R().competences_libres ? `<div class="colonne" style="gap:6px" id="fp-libres">${(f.competences_libres || []).map(libre).join("")}</div>
        <div><button type="button" class="petit" id="fp-libre">＋ Compétence</button></div>` : ""}` : ""}` : sansPack() ? `<p class="alerte">Pas de pack système : les chiffres rangés sont gardés, mais ne se saisissent pas sans lui.</p>` : ""}
        <h3>${esc(nomVoies())}</h3>
        <p class="hint">Une voie de la bibliothèque montre ses capacités : un clic sur une case fixe le rang. Une voie libre se remplit rang par rang.${joueur ? " Ajouter une voie de la bibliothèque reste au MJ." : ""}</p>
        <div id="fp-voies"></div>
        <div class="ligne"><button type="button" class="petit" id="fp-voie">＋ ${esc(typeVoies()?.nom || "Voie")}</button>
          ${REF.voies.length && !joueur ? `<select id="fp-voie-ref" aria-label="Voie de la bibliothèque"><option value="">＋ Voie de la bibliothèque…</option>${REF.voies.map((v, i) => `<option value="${i}">${esc(v.nom)}</option>`).join("")}</select>` : ""}
          ${profil && !joueur ? `<button type="button" class="petit" id="fp-profil">Appliquer ${terme("metier") === "Profil" ? "le profil " : ""}« ${esc(profil.nom)} »</button>` : ""}</div>
        <label class="champ"><span>Capacités <small>hors voies</small></span><textarea data-p="capacites" rows="3">${esc(f.capacites)}</textarea></label>
        <h3>Inventaire</h3>
        <p class="hint">Un objet porté occupe son emplacement (un seul casque, une seule armure…).${joueur ? " Ses chiffres (bonus, arme) sont ceux du MJ." : " Ses bonus et son arme ne comptent que s'il est porté."}</p>
        <div class="colonne" style="gap:6px" id="fp-inv"></div>
        <div class="ligne"><button type="button" class="petit" id="fp-objet">＋ Objet</button>
          ${joueur ? "" : `<button type="button" class="petit" id="fp-catalogue" hidden>＋ Du catalogue…</button>`}
          ${joueur ? "" : `<div id="fp-objet-monde" style="flex:1;min-width:220px" title="Une fiche « Objet » : le PJ en devient le détenteur"></div>`}</div>
        <h3>Bourse</h3>
        <div id="fp-bourse"></div>
        <div class="bst-grille">${texte("Sexe", "sexe")}${texte("Âge", "age")}${texte("Taille", "taille_physique")}${texte("Poids", "poids")}${texte("Divinité", "divinite")}${texte("Langues", "langues")}</div>
        ${joueur ? "" : `<label class="champ"><span>Notes du MJ <small>jamais montrées au joueur</small></span><textarea data-p="notes" rows="3">${esc(f.notes)}</textarea></label>`}
        <div class="ligne"><button type="submit" class="primary">Enregistrer</button><button type="button" id="fp-annuler">Annuler</button></div>
      </form>`;
    const bourse = saisiePieces($("#fp-bourse", box), f.bourse, undefined, { monnaies: lesMonnaies() });
    const atks = $("#fp-atks", box), voies = $("#fp-voies", box), inv = $("#fp-inv", box);
    const ligneAtk = (a, i) => `<div class="fp-atk" data-i="${i}">
        <input data-k="nom" value="${esc(a.nom)}" placeholder="Nom" aria-label="Nom de l'attaque">
        <select data-k="type" aria-label="Type">${optionsArmes(a.type)}</select>
        <label class="fp-mini fp-att" title="Bonus d'attaque propre à l'arme"><small>Att.</small><input data-k="mod" type="number" value="${esc(a.mod ?? 0)}" aria-label="Bonus d'attaque propre à l'arme"></label>
        <input data-k="dm" value="${esc(a.dm)}" placeholder="DM : 1d8" aria-label="Dégâts (dés de l'arme)" title="Dégâts : les dés de l'arme ; la caractéristique que les règles ajoutent et le bonus de DM s'ajoutent d'eux-mêmes">
        <label class="fp-mini fp-bdm" title="Bonus de DM propre à l'arme"><small>DM</small><input data-k="bonus_dm" type="number" min="-20" max="20" value="${esc(a.bonus_dm ?? 0)}" aria-label="Bonus de DM propre à l'arme"></label>
        <input data-k="portee" value="${esc(a.portee)}" placeholder="Portée" aria-label="Portée">
        <input data-k="notes" value="${esc(a.notes)}" placeholder="Notes" aria-label="Notes">
        <button type="button" class="ghost petit" data-retirer aria-label="Retirer">✕</button>${champsDegats(a, { p: rg, tables: true })}</div>`;
    // les voies en grille, comme en lecture : ed garde ce qui est saisi entre deux dessins
    const ed = f.voies.map(v => ({ ...v, capacites: [...(v.capacites || [])] }));
    const origines = typesParcours().filter(t => t.origine).map(t => t.cle);
    const nouvelleVoie = (nom = "") => ({ nom, origine: origines[0] || "", rang: 0, capacites: [] });
    const depuisRef = v => ({ nom: v.nom, origine: origines.includes(v.type) ? v.type : (origines[0] || v.type || ""), rang: 0, capacites: (v.rangs || []).map(nomCap), ref: v.ref || "" });
    const origine = (v, i) => origines.length
      ? `<select data-origine="${i}" aria-label="Origine">${origines.map(o => `<option value="${esc(o)}"${o === v.origine ? " selected" : ""}>${esc(nomOrigine(o))}</option>`).join("")}</select>`
      : `<input data-origine="${i}" value="${esc(v.origine)}" placeholder="Origine" aria-label="Origine">`;
    function peindreVoies() {
      redessiner = peindreVoies;
      voies.innerHTML = ed.length ? grilleVoies(ed, {
        tete: i => `<div class="fp-vtete fp-vtete-ed"><input data-nom="${i}" value="${esc(ed[i].nom)}" placeholder="Nom de la voie" aria-label="Nom de la voie">
          <button type="button" class="ghost petit" data-retirer-voie="${i}" aria-label="Retirer la voie" title="Retirer la voie">✕</button></div>`,
        sous: i => `<div class="fp-vsous fp-vsous-ed">${voieDeRef(ed[i]) ? `<span title="Capacités de la bibliothèque">📖</span>` : ""}${origine(ed[i], i)}
          <label>rang <input data-rang="${i}" type="number" min="0" max="20" value="${esc(ed[i].rang)}"></label></div>`,
        cellule: (i, r, c) => {
          const acq = r < ed[i].rang ? " acquise" : "";
          if (voieDeRef(ed[i])) return c?.nom ? `<button type="button" class="fp-vcase${acq}" data-v="${i}" data-r="${r}" data-fixer="${i}:${r}" title="Rang ${r + 1}">${esc(nomCap(c))}</button>` : `<div class="fp-vcase vide"></div>`;
          return `<div class="fp-vcase fp-vcase-ed${acq}"><input data-cap="${i}:${r}" value="${esc(ed[i].capacites[r] || "")}" placeholder="Rang ${r + 1}" aria-label="${esc(ed[i].nom || "Voie")}, rang ${r + 1}"></div>`;
        },
      }) : `<p class="vide">Aucune voie.</p>`;
      armerBulles(ed);
    }
    voies.oninput = e => {
      const t = e.target, d = t.dataset;
      if (d.nom != null) ed[+d.nom].nom = t.value;
      else if (d.origine != null) ed[+d.origine].origine = t.value;
      else if (d.rang != null) ed[+d.rang].rang = Math.max(0, +t.value || 0);
      else if (d.cap != null) { const [i, r] = d.cap.split(":").map(Number); ed[i].capacites[r] = t.value; }
    };
    // un nom changé peut lier ou délier la voie de la bibliothèque ; un rang change la surbrillance
    voies.onchange = e => { if (e.target.dataset.nom != null || e.target.dataset.rang != null) peindreVoies(); };
    voies.onclick = e => {
      const x = e.target.closest("[data-retirer-voie], [data-fixer]");
      if (!x) return;
      if (x.dataset.retirerVoie != null) ed.splice(+x.dataset.retirerVoie, 1);
      else { const [i, r] = x.dataset.fixer.split(":").map(Number); ed[i].rang = ed[i].rang === r + 1 ? r : r + 1; }
      bulle().hidden = true;
      peindreVoies();
    };
    if (atks) atks.innerHTML = f.attaques.map((a, i) => (a.objet ? "" : ligneAtk(a, i))).join(""); // celles des armes portées se recalculent

    // l'inventaire : une ligne par objet ; ses chiffres (bonus, arme) dans un volet, pour le MJ
    const optionsEmpl = c => `<option value="">— aucun —</option>${emplacements().map(e => `<option value="${esc(e.cle)}"${e.cle === c ? " selected" : ""}>${esc(e.nom)}</option>`).join("")}${c && !emplacements().some(e => e.cle === c) ? `<option value="${esc(c)}" selected>${esc(c)}</option>` : ""}`;
    const ajoutables = cibles({}, R());
    const avecCible = k => (!k || ajoutables.some(([x]) => x === k) ? ajoutables : [...ajoutables, [k, nomCible(k, R())]]);
    const ligneBonus = b => `<span class="fp-inv-bonus">${selectBonus(`data-b="cible" aria-label="Valeur augmentée"`, avecCible(b.cible), b.cible)}<input data-b="valeur" type="number" min="-20" max="20" value="${esc(b.valeur ?? 1)}" aria-label="Bonus"><button type="button" class="ghost petit" data-retirer-bonus aria-label="Retirer le bonus">✕</button></span>`;
    // un objet du monde (lié à une fiche « Objet ») : son nom et ses chiffres sont ceux de la fiche ;
    // l'ôter de l'inventaire lui retire son détenteur, ce qui reste au MJ
    const ligneObjet = o => `<div class="fp-inv-ed" data-id="${o.id || ""}" data-fiche="${o.fiche || ""}">
        <div class="fp-inv-ligne">
          <input data-o="nom" value="${esc(o.nom)}" placeholder="Objet" aria-label="Objet"${o.fiche ? ` readonly title="Le nom de la fiche de l'objet"` : ""}>
          <input data-o="quantite" type="number" min="1" value="${esc(o.quantite || 1)}" aria-label="Quantité" title="Quantité">
          <select data-o="emplacement" aria-label="Emplacement" title="Emplacement"${(joueur && o.id) || o.fiche ? " disabled" : ""}>${optionsEmpl(o.emplacement)}</select>
          <label class="t-coche"><input type="checkbox" data-o="porte"${o.porte ? " checked" : ""}> porté</label>
          ${joueur && o.fiche ? `<span></span>` : `<button type="button" class="ghost petit" data-retirer-objet aria-label="Retirer l'objet"${o.fiche ? ` title="Il n'aura plus de détenteur"` : ""}>✕</button>`}
        </div>
        ${o.fiche ? `<p class="hint">🔗 Objet du monde${joueur ? "" : ` : chiffres de <a href="#/f/${o.fiche}">sa fiche</a>`}${chiffres(o) ? ` · ${esc(chiffres(o))}` : ""}${o.utilisation ? ` · ⚗ ${esc(texteUtilisation(o.utilisation, R().repos))}` : ""}</p>`
        : joueur ? (chiffres(o) ? `<p class="hint">${esc(chiffres(o))}</p>` : "") : `<details class="fp-inv-chiffres"><summary>Chiffres${chiffres(o) ? ` : ${esc(chiffres(o))}` : ""}</summary>
          <div class="ligne" data-bonus>${(o.bonus || []).map(ligneBonus).join("")}${ajoutables.length ? `<button type="button" class="petit" data-ajout-bonus>＋ Bonus</button>` : ""}</div>
          <div class="ligne fp-inv-arme${o.arme ? " on" : ""}"><label class="t-coche"><input type="checkbox" data-a="arme"${o.arme ? " checked" : ""}> Arme</label>
            <select data-a="type" aria-label="Type d'attaque">${optionsArmes(o.arme?.type)}</select>
            <input data-a="dm" value="${esc(o.arme?.dm || "")}" placeholder="DM : 1d8" aria-label="Dégâts">
            <label class="fp-mini" title="Bonus d'attaque propre à l'arme"><small>Att.</small><input data-a="mod" type="number" value="${esc(o.arme?.mod || 0)}" aria-label="Bonus d'attaque propre à l'arme"></label>
            <label class="fp-mini" title="Bonus de DM propre à l'arme"><small>DM</small><input data-a="bonus_dm" type="number" min="-20" max="20" value="${esc(o.arme?.bonus_dm || 0)}" aria-label="Bonus de DM propre à l'arme"></label>
            <input data-a="portee" value="${esc(o.arme?.portee || "")}" placeholder="Portée" aria-label="Portée">${champsDegats(o.arme, { p: rg, tables: true })}</div>
          <div class="fp-inv-utilisation" data-util-objet></div>
        </details>`}
        <input data-o="notes" value="${esc(o.notes || "")}" placeholder="Notes" aria-label="Notes">
      </div>`;
    inv.innerHTML = (f.inventaire || []).map(ligneObjet).join("");
    // l'utilisation d'une ligne libre (potion, parchemin…), saisie par le MJ
    // une ligne neuve porte son objet de départ (l.depart) ; les autres, celui de la feuille
    const origineLigne = l => l.depart || (f.inventaire || []).find(o => String(o.id) === l.dataset.id);
    const monterUtil = l => { const z = $("[data-util-objet]", l); if (z && !l.util) l.util = editeurUtilisation(z, origineLigne(l)?.utilisation); };
    $$(".fp-inv-ed", inv).forEach(monterUtil);
    inv.onchange = e => { if (e.target.dataset.a === "arme") e.target.closest(".fp-inv-arme").classList.toggle("on", e.target.checked); };
    inv.onclick = e => {
      const t = e.target;
      if (t.closest("[data-retirer-objet]")) t.closest(".fp-inv-ed").remove();
      else if (t.closest("[data-retirer-bonus]")) t.closest(".fp-inv-bonus").remove();
      else if (t.closest("[data-ajout-bonus]")) t.closest("[data-ajout-bonus]").insertAdjacentHTML("beforebegin", ligneBonus({ cible: ajoutables[0]?.[0], valeur: 1 }));
    };
    const ajouterLigne = o => {
      inv.insertAdjacentHTML("beforeend", ligneObjet(o));
      const l = inv.lastElementChild;
      l.depart = o;
      monterUtil(l);
      return l;
    };
    $("#fp-objet", box).onclick = () => $("[data-o=nom]", ajouterLigne({ nom: "", quantite: 1 })).focus();
    // le catalogue du jeu : le MJ seul (la route est fermée aux joueurs), et s'il n'est pas vide
    const duCatalogue = $("#fp-catalogue", box);
    if (duCatalogue) {
      api("GET", "/api/pack/jeu").then(j => { duCatalogue.hidden = !((j.regles?.equipement || 0) + j.extras.reduce((n, x) => n + (x.equipement || 0), 0)); }, () => {});
      duCatalogue.onclick = () => ouvrirCatalogue({ ajouter: o => ajouterLigne(ligneDuCatalogue(o)) }).catch(e => toast(e.message, true));
    }
    // un objet du monde : choisi parmi les fiches « Objet » ; ses chiffres arrivent à l'enregistrement
    const zoneMonde = $("#fp-objet-monde", box);
    const armerMonde = () => { // un sélecteur vide, refait après chaque choix
      const choix = selecteur(zoneMonde, { cibles: ["objet"], multiple: false, auChangement: async () => {
        const id = choix.valeur();
        if (!id) return;
        if ($(`.fp-inv-ed[data-fiche="${id}"]`, inv)) toast("Cet objet est déjà dans l'inventaire.", true);
        else {
          try {
            const o = await api("GET", `/api/entites/${id}`);
            inv.insertAdjacentHTML("beforeend", ligneObjet({ fiche: o.id, nom: o.nom, quantite: 1, ...(o.data.equipement || {}) }));
          } catch (e) { toast(e.message, true); }
        }
        armerMonde();
      } });
      $("input", zoneMonde).placeholder = "＋ Objet du monde…";
    };
    if (zoneMonde) armerMonde();
    const lireInventaire = () => $$(".fp-inv-ed", inv).map(l => {
      const v = k => $(`[data-o=${k}]`, l), a = k => $(`[data-a=${k}]`, l);
      const ancien = origineLigne(l) || {};
      const o = { ...ancien, id: +l.dataset.id || 0, fiche: +l.dataset.fiche || undefined, nom: v("nom").value.trim(), quantite: Math.max(1, +v("quantite").value || 1),
        emplacement: v("emplacement").value, porte: v("porte").checked, notes: v("notes").value.trim() };
      if (!joueur && !o.fiche) {
        o.bonus = $$(".fp-inv-bonus", l).map(b => ({ cible: $("[data-b=cible]", b).value, valeur: +$("[data-b=valeur]", b).value || 0 })).filter(b => b.cible && (b.valeur || estResistance(b.cible)));
        o.arme = a("arme").checked ? { type_degats: ancien.arme?.type_degats, parts: ancien.arme?.parts, tables: ancien.arme?.tables, valeurs_arme: ancien.arme?.valeurs_arme, type: a("type").value, dm: a("dm").value.trim(), mod: +a("mod").value || 0, bonus_dm: +a("bonus_dm").value || 0, portee: a("portee").value.trim() } : undefined;
        if (o.arme) poserDegats(o.arme, lireDegats(l));
        o.utilisation = l.util?.valeur() || undefined;
      }
      return o;
    }).filter(o => o.nom);
    peindreVoies();
    if (atks) {
      atks.onclick = e => { const b = e.target.closest("[data-retirer]"); if (b) b.closest(".fp-atk").remove(); };
      $("#fp-atk", box).onclick = () => atks.insertAdjacentHTML("beforeend", ligneAtk({ nom: "", type: "", mod: 0, dm: "", bonus_dm: 0, portee: "", notes: "" }, -1));
    }
    const libres = $("#fp-libres", box);
    if (libres) {
      libres.onclick = e => { const b = e.target.closest("[data-retirer]"); if (b) b.closest(".fp-libre").remove(); };
      $("#fp-libre", box).onclick = () => { libres.insertAdjacentHTML("beforeend", libre()); $(".fp-libre:last-child input", libres).focus(); };
    }
    $("#fp-voie", box).onclick = () => { ed.push(nouvelleVoie()); peindreVoies(); $(`[data-nom="${ed.length - 1}"]`, voies)?.focus(); };
    const selRef = $("#fp-voie-ref", box);
    if (selRef) selRef.onchange = () => { if (selRef.value !== "") { ed.push(depuisRef(REF.voies[+selRef.value])); peindreVoies(); } selRef.value = ""; };
    const btnProfil = $("#fp-profil", box);
    if (btnProfil) btnProfil.onclick = () => {
      // le profil de la bibliothèque pose ses valeurs sur les champs de la feuille, et ses voies (au rang 0)
      for (const c of champs()) {
        const i = $(`[data-t=champs][data-k="${CSS.escape(c.cle)}"]`, box);
        // un profil qui ne désigne pas de caractéristique la laisse vide
        const v = propre(profil.champs, c.cle) ?? (c.genre === "carac" ? "" : undefined);
        if (!i || v === undefined) continue;
        if (c.genre === "coche") i.checked = !!v;
        else if (i.tagName !== "SELECT" || [...i.options].some(o => o.value === String(v))) i.value = v;
      }
      const deja = new Set(ed.map(v => cle(v.nom)));
      let n = 0;
      for (const nom of profil.voies || []) {
        const v = REF.voies.find(x => cle(x.nom) === cle(nom) || (x.ref && x.ref === nom));
        if (!deja.has(cle(v?.nom || nom))) { ed.push(v ? depuisRef(v) : nouvelleVoie(nom)); n++; }
      }
      peindreVoies();
      toast(`Profil appliqué : ${n} voie${n > 1 ? "s" : ""} ajoutée${n > 1 ? "s" : ""}. Enregistrez pour valider.`);
    };
    $("#fp-annuler", box).onclick = () => { bulle().hidden = true; lire(); };
    $("#fp-form", box).onsubmit = async e => {
      e.preventDefault();
      for (const i of $$("[data-p]", box)) {
        const ks = i.dataset.p.split("."), dernier = ks.pop();
        const cible = ks.reduce((x, k) => (x[k] ??= {}), f);
        cible[dernier] = i.type === "number" ? (+i.value || 0) : i.value;
      }
      // les tables complètes, par clé du pack (les clés qu'il ne connaît pas restent)
      const table = t => new Map(Object.entries(f[t] || {}));
      const carac = table("carac"), res = table("ressources"), ch = table("champs"), divers = table("divers"), comp = table("competences");
      for (const i of $$("[data-t]", box)) {
        const k = i.dataset.k;
        if ("manque" in i.dataset && i.value.trim() === "") { ({ carac, ressources: res })[i.dataset.t]?.delete(k); continue; } // même après un refus
        if (i.dataset.t === "carac") carac.set(k, +i.value || 0);
        else if (i.dataset.t === "divers") divers.set(k, +i.value || 0);
        else if (i.dataset.t === "ressources") res.set(k, { actuel: null, ...res.get(k), max: +i.value || 0 });
        else {
          const g = i.dataset.genre, v = g === "coche" ? i.checked : i.value.trim();
          if (String(v) === i.dataset.avant) ch.delete(k); // resté tel qu'effectif
          else if (v === "" && (g === "nombre" || g === "de")) ch.delete(k);
          else ch.set(k, g === "nombre" ? +v : v);
        }
      }
      for (const i of $$("[data-comp]", box)) {
        const x = { ...comp.get(i.dataset.comp) };
        if (i.dataset.s === "coche") x.coche = i.checked; else x.points = +i.value || 0;
        comp.set(i.dataset.comp, x);
      }
      Object.assign(f, { carac: Object.fromEntries(carac), ressources: Object.fromEntries(res), champs: Object.fromEntries(ch), divers: Object.fromEntries(divers), competences: Object.fromEntries(comp) });
      if (libres) f.competences_libres = $$(".fp-libre", libres).map(l => ({ nom: $("[data-l=nom]", l).value.trim(), valeur: +$("[data-l=valeur]", l).value || 0 })).filter(c => c.nom);
      if (atks) f.attaques = $$(".fp-atk", atks).map(r => {
        const avant = F.attaques[r.dataset.i];
        return poserDegats({ type_degats: avant?.type_degats, parts: avant?.parts, tables: avant?.tables, valeurs_arme: avant?.valeurs_arme, nom: $("[data-k=nom]", r).value.trim(), type: $("[data-k=type]", r).value, mod: +$("[data-k=mod]", r).value || 0,
          dm: $("[data-k=dm]", r).value.trim(), bonus_dm: +$("[data-k=bonus_dm]", r).value || 0, portee: $("[data-k=portee]", r).value.trim(), notes: $("[data-k=notes]", r).value.trim() }, lireDegats(r));
      });
      f.resistances = lireResistances(box) ?? f.resistances;
      f.inventaire = lireInventaire();
      f.bourse = { ...f.bourse, ...bourse.lire() };
      // une voie liée garde une copie des noms de la bibliothèque, lisible sans elle
      f.voies = ed.filter(v => v.nom.trim()).map(v => {
        const lib = voieDeRef(v);
        return { nom: v.nom.trim(), origine: (v.origine || "").trim(), rang: v.rang, ref: v.ref || undefined,
          capacites: lib ? lib.rangs.map(nomCap) : v.capacites.map(c => (c || "").trim()) };
      });
      for (const v of f.voies) while (v.capacites.length > v.rang && !v.capacites.at(-1)) v.capacites.pop();
      if (await enregistrer(f, "Feuille enregistrée.")) lire();
    };
  }

  lire();
}
