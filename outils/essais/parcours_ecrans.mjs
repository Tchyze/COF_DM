#!/usr/bin/env node
// Parcours d'écrans de COF DM, rejoués dans un vrai navigateur (Chrome sans fenêtre, par CDP), à 1300 px
// puis 390 px. Node >= 22, aucune dépendance. Univers et règles sont inventés (exemples/lanternes.json) ;
// rien n'est lu ni écrit hors d'un dossier temporaire.
//
//   node outils/essais/parcours_ecrans.mjs [--binaire <cof-dm nogui>] [--chrome <chemin>] [--sortie <dossier>]
//                                          [--seul <parcours>] [--garder]
import { spawn, spawnSync } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { Page, lancerChrome, pause, trouverChrome } from "./cdp.mjs";

const RACINE = resolve(dirname(fileURLToPath(import.meta.url)), "../..");
const LARGEURS = [1300, 390];

// ---------------------------------------------------------------- arguments
function lireArgs(argv) {
  const o = { garder: false };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === "--garder") o.garder = true;
    else if (["--binaire", "--chrome", "--sortie", "--seul"].includes(a)) o[a.slice(2)] = argv[++i];
    else if (a === "-h" || a === "--help") { console.log("Usage : node outils/essais/parcours_ecrans.mjs [--binaire <cof-dm>] [--chrome <chemin>] [--sortie <dossier>] [--seul <parcours>] [--garder]"); process.exit(0); }
    else { console.error("Option inconnue : " + a); process.exit(2); }
  }
  return o;
}

// ---------------------------------------------------------------- l'application
const enCours = new Set();
const arreter = proc => { try { proc.kill("SIGTERM"); } catch { /* déjà arrêté */ } };
process.on("exit", () => enCours.forEach(arreter));
const aEffacer = new Set(); // dossiers de travail à retirer sur Ctrl-C (sans --garder)
for (const s of ["SIGINT", "SIGTERM"]) process.on(s, () => {
  enCours.forEach(arreter);
  aEffacer.forEach(d => { try { rmSync(d, { recursive: true, force: true }); } catch { /* tant pis */ } });
  process.exit(130); // le navigateur est arrêté par cdp.mjs à la sortie
});

function portLibre() {
  return new Promise((ok, ko) => {
    const s = createServer();
    s.on("error", ko);
    s.listen(0, "127.0.0.1", () => { const p = s.address().port; s.close(() => ok(p)); });
  });
}

async function demarrerApp(binaire, travail) {
  const donnees = join(travail, "donnees");
  mkdirSync(donnees, { recursive: true });
  const port = await portLibre();
  const journal = join(travail, "appli.log");
  const proc = spawn(binaire, ["-headless", "-data", donnees, "-port", String(port)], { stdio: ["ignore", "pipe", "pipe"] });
  enCours.add(proc);
  let sortie = "", fini = false;
  proc.stdout.on("data", d => { sortie += d; });
  proc.stderr.on("data", d => { sortie += d; });
  proc.on("exit", () => { fini = true; enCours.delete(proc); writeFileSync(journal, sortie); });
  const base = `http://127.0.0.1:${port}`;
  const fin = Date.now() + 25000;
  while (Date.now() < fin) {
    if (fini) throw new Error("L'application s'est arrêtée au démarrage :\n" + sortie.slice(-800));
    try { if ((await fetch(base + "/api/sante")).ok) break; } catch { /* pas encore prête */ }
    await pause(150);
  }
  if (Date.now() >= fin) { arreter(proc); throw new Error("L'application ne répond pas sur /api/sante."); }
  const app = {
    base, donnees, journal,
    /** Appel de l'API (écriture : en-tête X-COF-DM). Un statut autre que `attendu` lève une erreur. */
    async api(methode, url, corps, attendu) {
      const r = await fetch(base + url, { method: methode, headers: { "X-COF-DM": "1", "Content-Type": "application/json" }, body: corps === undefined ? undefined : JSON.stringify(corps) });
      let d = null;
      try { d = await r.json(); } catch { /* pas de corps */ }
      const bon = attendu ? r.status === attendu : r.status < 300;
      if (!bon) throw new Error(`${methode} ${url} : ${r.status} ${JSON.stringify(d)?.slice(0, 300)}`);
      return d;
    },
    async arreter() {
      arreter(proc);
      for (let i = 0; i < 40 && !fini; i++) await pause(100);
      if (!fini) proc.kill("SIGKILL");
    },
  };
  return app;
}

// ---------------------------------------------------------------- le contexte d'un parcours à une largeur
class Contexte {
  constructor(app, parcours, largeur, sortie) {
    Object.assign(this, { app, parcours, largeur, sortie, erreurs: [], attendus: [], captures: [], etapes: [], corps: null, n: 0 });
    this.requetes = new Map();
  }
  erreur(texte) { if (!this.erreurs.includes(texte)) this.erreurs.push(texte); }
  /** Une réponse en échec que le parcours attend (url : expression régulière, statut : code). */
  attend(url, statut) { this.attendus.push({ url, statut }); }
  attendu(url, statut) { return this.attendus.some(a => a.url.test(url) && (!a.statut || a.statut === statut)); }
  /** Garde le corps des réponses de l'API (pour y chercher ce qui ne doit pas y être). */
  collecter() { this.corps = []; }

  async ouvrir(port) {
    const p = this.page = await Page.ouvrir(port);
    await p.taille(this.largeur, this.largeur > 500 ? 900 : 844);
    await p.send("Network.setCacheDisabled", { cacheDisabled: true });
    p.ecouter((m, x) => this.evenement(m, x));
    return p;
  }
  evenement(m, x) {
    if (m === "Runtime.exceptionThrown") {
      const d = x.exceptionDetails;
      this.erreur(`exception : ${d.exception?.description?.split("\n")[0] || d.text} (${d.url || ""}:${d.lineNumber ?? ""})`);
    } else if (m === "Runtime.consoleAPICalled" && (x.type === "error" || x.type === "warning")) {
      this.erreur(`console.${x.type === "warning" ? "warn" : "error"} : ${x.args.map(a => a.value ?? a.description ?? "").join(" ").slice(0, 300)}`);
    } else if (m === "Log.entryAdded") {
      // les échecs réseau sont relevés plus bas, avec leur adresse
      const e = x.entry;
      if ((e.level === "error" || e.level === "warning") && e.source !== "network") this.erreur(`journal ${e.source} : ${e.text.slice(0, 300)} ${e.url || ""}`);
    } else if (m === "Network.requestWillBeSent") {
      this.requetes.set(x.requestId, x.request.url);
    } else if (m === "Network.responseReceived") {
      const u = x.response.url;
      if (x.response.status >= 400 && !this.attendu(u, x.response.status)) this.erreur(`requête ${x.response.status} : ${x.response.url.replace(this.app.base, "")}`);
    } else if (m === "Network.loadingFailed") {
      const u = this.requetes.get(x.requestId) || "";
      if (!x.canceled && x.errorText !== "net::ERR_ABORTED" && !this.attendu(u, 0)) this.erreur(`requête en échec : ${x.errorText} ${u.replace(this.app.base, "")}`);
    } else if (m === "Network.loadingFinished" && this.corps) {
      const u = this.requetes.get(x.requestId) || "";
      if (u.includes("/api/")) {
        this.page.send("Network.getResponseBody", { requestId: x.requestId })
          .then(r => this.corps.push({ url: u.replace(this.app.base, ""), texte: r.body }), () => {});
      }
    }
  }
  /** Une étape clé : capture, et à 390 px, contrôle du débordement horizontal. */
  async etape(nom) {
    const p = this.page;
    await pause(250);
    const fichier = join(this.sortie, `${this.parcours}-${this.largeur}-${String(++this.n).padStart(2, "0")}-${nom}.png`);
    try { await p.capture(fichier); this.captures.push(fichier); } catch (e) { this.erreur(`capture impossible (${nom}) : ${e.message}`); }
    this.etapes.push(nom);
    if (this.largeur <= 500) {
      const { sw, iw } = await p.debordement();
      if (iw !== this.largeur) this.erreur(`étape « ${nom} » : largeur effective ${iw} px au lieu de ${this.largeur}`);
      if (sw > iw) this.erreur(`étape « ${nom} » : débordement horizontal à ${this.largeur} px (scrollWidth ${sw} > ${iw})`);
    }
  }
  verifier(condition, message) { if (!condition) this.erreur(message); }
  /** Ouvre le menu latéral s'il est replié (petite largeur). */
  async menu() {
    const p = this.page;
    if (await p.eval(`${p.vu("#burger")}&&!document.querySelector("#app").classList.contains("menu-ouvert")`).catch(() => false)) await p.eval(`document.querySelector("#burger").click()`);
  }
  async aller(chemin) { await this.page.aller(this.app.base + chemin); }
}

// ---------------------------------------------------------------- données inventées
const PACK = JSON.parse(readFileSync(join(RACINE, "exemples", "lanternes.json"), "utf8"));
const MARQUEURS = { secret: "MARQSECRETMJ", note: "MARQNOTEMJ", monstre: "MARQMONSTRE", cache: "MARQCACHE" };

/** Un univers avec le pack d'exemple, un PJ à feuille enregistrée et un monstre ; rend leurs identifiants. */
async function univers(ctx, nom, { marqueurs = false } = {}) {
  const { app } = ctx;
  await app.api("POST", "/api/univers/nouveau", { nom, pack: PACK });
  const peuple = PACK.parcours.elements.find(e => e.type === "rivage")?.nom, profil = PACK.parcours.elements.find(e => e.type === "classe")?.nom;
  const pj = await app.api("POST", "/api/entites", { type: "pj", nom: "Aldric", data: { statut: "actif", niveau: 2, peuple, profil, apparence: "Un air tranquille.", ...(marqueurs ? { secrets: MARQUEURS.secret } : {}) } }, 201);
  const f = await app.api("GET", `/api/entites/${pj.id}/feuille`);
  if (marqueurs) f.notes = MARQUEURS.note;
  await app.api("PUT", `/api/entites/${pj.id}/feuille`, f);
  const monstre = await app.api("POST", "/api/bestiaire", {
    nom: "Brume-rôdeur" + (marqueurs ? " " + MARQUEURS.monstre : ""), nc: 1, pv: marqueurs ? 137 : 12,
    valeurs: { "v.defense": 11, "v.att_melee": 3 }, attaques: [{ nom: "Griffe", type: "melee", bonus: 3, dm: "1d6" }],
  }, 201);
  return { pj: pj.id, monstre: monstre.id };
}

// ---------------------------------------------------------------- 1. mode libre
async function libre(ctx) {
  const { app } = ctx, p = ctx.page;
  await app.api("POST", "/api/univers/nouveau", { nom: "Libre " + ctx.largeur, libre: true });
  await app.api("PUT", "/api/fonctionnalites", { feuilles: true });
  await ctx.aller("/#/nouveau/pj");
  await p.attendreSel("#nom");
  await ctx.etape("nouveau-pj");
  await p.saisir("#nom", "Aldric");
  await p.saisir('[data-champ="niveau"] input', "3");
  await p.cliquerTexte("#vue button.primary", "Créer");
  await p.attendre(`/^#\\/f\\/\\d+/.test(location.hash)&&document.querySelector("#vue h1")?.textContent.includes("Aldric")`, 8000, "fiche du PJ créé");
  await ctx.etape("fiche-pj");
  const fiche = await p.eval("location.hash");
  ctx.verifier((await p.texte()).includes("FEUILLE DE PERSONNAGE") || /feuille de personnage/i.test(await p.texte()), "la fiche d'un PJ en mode libre ne montre pas sa feuille");

  // feuille : textes et notes modifiables, sans pack
  await p.cliquer("#fp-modifier");
  await p.attendreSel("#fp-form");
  await p.saisir(await p.parLibelle("Capacités"), "Sait nager et lire les marées.");
  await p.saisir(await p.parLibelle("Langues"), "commun, patois des digues");
  await p.saisir(await p.parLibelle("Notes du MJ"), "À suivre à la prochaine séance.");
  await ctx.etape("feuille-edition");
  await p.eval(`document.querySelector("#fp-form button[type=submit]").click()`);
  await p.attendre(`!document.querySelector("#fp-form")&&document.body.innerText.includes("Sait nager et lire les marées.")`, 8000, "feuille enregistrée et relue");
  await ctx.etape("feuille-lue");
  const f = await app.api("GET", `/api/entites/${fiche.split("/").pop()}/feuille`);
  ctx.verifier(f.chiffree === false && f.capacites === "Sait nager et lire les marées." && f.notes === "À suivre à la prochaine séance.", "la feuille enregistrée ne garde pas ses textes : " + JSON.stringify({ chiffree: f.chiffree, capacites: f.capacites, notes: f.notes }));

  // une séance
  await ctx.aller("/#/nouveau/seance");
  await p.attendreSel("#nom");
  await p.saisir("#nom", "Séance d'essai");
  await p.cliquerTexte("#vue button.primary", "Créer");
  await p.attendre(`/^#\\/f\\/\\d+/.test(location.hash)&&document.querySelector("#vue h1")?.textContent.includes("Séance d'essai")`, 8000, "fiche de la séance créée");
  await ctx.etape("seance");

  // dés
  await p.cliquer("#des-bouton");
  await p.attendreSel(".des-form input[name=formule]");
  await p.saisir(".des-form input[name=formule]", "2d6+1");
  await ctx.etape("des-saisie");
  await p.cliquer(".des-form button[type=submit]");
  const total = await p.attendre(`document.querySelector(".des-liste li.jet .jet-total")?.textContent.trim()`, 8000, "un jet de dés affiché");
  ctx.verifier(+total >= 3 && +total <= 13, `jet 2d6+1 hors bornes : ${total}`);
  await ctx.etape("des-jet");

  // une feuille aux chiffres rangés, sans pack : l'écran le dit (pack retiré après coup). L'ancienne page est
  // fermée d'abord : elle relirait les dés d'un univers qui ne les a pas
  await p.aller("about:blank");
  await app.api("POST", "/api/univers/nouveau", { nom: "Sans pack " + ctx.largeur, pack: PACK });
  const pj = await app.api("POST", "/api/entites", { type: "pj", nom: "Orpheline", data: { statut: "actif", niveau: 1 } }, 201);
  const g = await app.api("GET", `/api/entites/${pj.id}/feuille`);
  await app.api("PUT", `/api/entites/${pj.id}/feuille`, g);
  await app.api("DELETE", "/api/pack?confirmer=1");
  await ctx.aller(`/#/f/${pj.id}`);
  await p.eval("location.reload()");
  await p.attendre(`document.querySelector("#vue h1")?.textContent.includes("Orpheline")&&document.body.innerText.includes("Pas de pack système")`, 8000, "l'écran dit qu'il n'y a pas de pack");
  await ctx.etape("sans-pack");
}

// ---------------------------------------------------------------- 2. pack d'exemple : feuille, montée, repos, bestiaire, combat
async function lanternes(ctx) {
  const { app } = ctx, p = ctx.page;
  ctx.attend(/\/api\/bestiaire\/tables$/, 404); // sonde du créateur de monstres : le pack d'exemple n'en a pas
  const ids = await univers(ctx, "Lanternes " + ctx.largeur);
  await ctx.aller(`/#/f/${ids.pj}`);
  await p.attendreSel("#fp-modifier");
  await ctx.etape("fiche-pj");

  // onglets de la mise en page du pack
  const pages = PACK.feuille.pages.map(x => x.titre);
  for (const [i, titre] of pages.entries()) {
    await p.attendre(`[...document.querySelectorAll("#vue button.petit")].some(b=>b.textContent.trim()===${JSON.stringify(titre)})`, 8000, "onglet " + titre);
    await p.eval(`[...document.querySelectorAll("#vue button.petit")].find(b=>b.textContent.trim()===${JSON.stringify(titre)}).click()`);
    await ctx.etape("onglet-" + (i + 1));
  }

  // modifier la feuille : une voie de la bibliothèque, puis enregistrer
  await p.cliquer("#fp-modifier");
  await p.attendreSel("#fp-voie-ref");
  await p.attendre(`document.querySelector("#fp-voie-ref").options.length>1`, 8000, "voies de la bibliothèque proposées");
  await p.eval(`(()=>{const s=document.querySelector("#fp-voie-ref");s.selectedIndex=1;s.dispatchEvent(new Event("change",{bubbles:true}))})()`);
  await ctx.etape("feuille-edition");
  await p.eval(`document.querySelector("#fp-form button[type=submit]").click()`);
  await p.attendreSel("#fp-niveau");

  // montée de niveau : on suit l'assistant jusqu'à la validation
  await p.cliquer("#fp-niveau");
  await p.attendreSel("#mn");
  await ctx.etape("montee-debut");
  for (let k = 0; k < 10 && await p.eval(`!!document.querySelector("#mn")`); k++) {
    await p.eval(`(()=>{for(const x of document.querySelectorAll("#mn [data-dv]")){x.value=x.max||"4";x.dispatchEvent(new Event("input",{bubbles:true}))}
      for(const x of document.querySelectorAll("#mn [data-etape]")){x.value="Un tour appris";x.dispatchEvent(new Event("input",{bubbles:true}))}
      const v=document.querySelector("#mn #mn-pv");if(v&&!v.value){v.value="4";v.dispatchEvent(new Event("input",{bubbles:true}))}})()`);
    if (k === 1) await ctx.etape("montee-etape");
    const erreur = await p.eval(`(()=>{const e=document.querySelector("#mn-err");return e&&!e.hidden?e.textContent:""})()`);
    if (erreur) ctx.erreur("montée de niveau refusée par l'écran : " + erreur);
    await p.eval(`document.querySelector("#mn-oui").click()`);
    await pause(500);
  }
  await p.attendre(`!document.querySelector("#mn")`, 8000, "assistant de montée fermé");
  await p.attendre(`document.querySelector("#vue").innerText.includes("NIVEAU\\n3")||document.querySelector("#vue").innerText.includes("niveau 3")`, 8000, "niveau 3 affiché");
  const apres = await app.api("GET", `/api/entites/${ids.pj}/feuille`);
  ctx.verifier(apres.niveau === 3, "le niveau de la feuille est " + apres.niveau + " après la montée");
  await ctx.etape("montee-faite");

  // repos : le premier du pack
  const repos = PACK.repos[0].nom;
  await p.eval(`[...document.querySelectorAll("#vue button.petit")].find(b=>b.textContent.trim()===${JSON.stringify(pages[0])})?.click()`);
  await p.cliquerTexte("#vue button.petit", repos);
  await pause(600);
  // un repos peut demander un dé : on le donne, puis on valide
  await p.eval(`(()=>{const d=document.querySelector("dialog[open], .voile");if(!d)return;for(const x of d.querySelectorAll("input[type=number]")){x.value=x.max||"3";x.dispatchEvent(new Event("input",{bubbles:true}))}
    const b=[...d.querySelectorAll("button.primary")][0];if(b)b.click()})()`);
  await pause(800);
  await ctx.etape("repos");

  // bestiaire
  await ctx.aller("/#/bestiaire");
  await p.attendre(`document.querySelector("#vue").innerText.includes("Brume-rôdeur")`, 8000, "monstre dans le bestiaire");
  await ctx.etape("bestiaire");
  await p.cliquerTexte("#vue a, #vue .carte, #vue li, #vue tr, #vue button", "Brume-rôdeur");
  await pause(700);
  await ctx.etape("bestiaire-detail");

  // combat PJ contre monstre, jusqu'au bilan
  const lance = await app.api("POST", "/api/combats", { nom: "Rixe d'essai", pj: [ids.pj] }, 201);
  const cid = lance.combat.id;
  ctx.verifier((lance.absents || []).length === 0, "des combattants n'ont pas pu entrer : " + JSON.stringify(lance.absents));
  await ctx.aller("/#/combats");
  await p.attendre(`document.querySelector("#vue").innerText.includes("Rixe d'essai")`, 8000, "liste des combats");
  await ctx.etape("combats");
  await ctx.aller(`/#/combat/${cid}`);
  await p.attendreSel("#bNext");
  // le monstre entre par l'écran : « Ajouter » → Monstre
  await p.cliquer("#vue [data-ouvre=fMenu]");
  await p.cliquer("#vue .menu-combat [data-ouvre=fAjout]");
  await p.attendre(`document.querySelector("[data-addm='${ids.monstre}']")`, 8000, "le monstre du bestiaire proposé à l'ajout");
  await pause(300);
  await ctx.etape("combat-ajouter");
  await p.eval(`(()=>{const b=document.querySelector("[data-addm='${ids.monstre}']");if(b)b.click()})()`);
  await pause(600); // l'action part en POST : la lire trop tôt ferait ajouter le monstre deux fois
  let etat = (await app.api("GET", `/api/combats/${cid}`)).etat;
  if (!Object.values(etat.cbts).some(c => c.camp !== "pj")) {
    // l'écran n'a pas posé le monstre : on le pose par la même route d'action, et on le note
    ctx.erreur("combat : « Ajouter » ne propose pas directement le monstre du bestiaire (ajout fait par l'API)");
    await app.api("POST", `/api/combats/${cid}/actions`, { type: "ajouter", kind: "monstre", ref_id: ids.monstre, qte: 1, camp: "ennemi" });
    etat = (await app.api("GET", `/api/combats/${cid}`)).etat;
  }
  await p.eval(`document.querySelectorAll(".fen:not([hidden]) .fen-tete [data-fermer]").forEach(b=>b.click())`);
  await p.attendre(`!document.querySelector(".fen:not([hidden])")`, 5000, "fenêtres du combat fermées");
  await p.attendre(`document.querySelector("#vue").textContent.includes("Brume-rôdeur")`, 8000, "le monstre est dans l'ordre d'initiative");
  await ctx.etape("combat-en-cours");

  // une attaque jouée par l'écran (dés réels), puis le tour passe
  const pjC = Object.values(etat.cbts).find(c => c.camp === "pj"), mC = Object.values(etat.cbts).find(c => c.camp !== "pj");
  if (await p.eval(p.vu("#paneSeg"))) await p.eval(`document.querySelector("#paneSeg [data-pane=action]").click()`);
  await p.attendreSel("#aAtt");
  await p.saisir("#aAtt", pjC.id);
  await p.saisir("#aTgt", mC.id);
  if (await p.eval(`!document.querySelector("#natWrap").hidden`)) await p.saisir("#aNat", "17");
  await p.saisir("#aDm", "3");
  await p.cliquer("#bAtk");
  await p.attendre(`document.querySelector("#vue").innerText.match(/Aldric.*(touche|rate|manque|DM)/i)||true`, 3000).catch(() => {});
  await ctx.etape("combat-attaque");
  await p.cliquer("#bNext");
  await pause(500);

  // les dégâts viennent par la même route d'action ; l'écran, qui suit en direct, propose la fin
  await app.api("POST", `/api/combats/${cid}/actions`, { type: "pv", id: mC.id, sens: "degats", valeur: 99 });
  await p.attendre(`document.querySelector("#dlgFin")?.open`, 8000, "le combat propose de se terminer");
  await ctx.etape("combat-fin");
  await p.cliquer("#dlgFin [data-a=finTerminer]");
  await p.attendre(`document.querySelector("#dlgFin")?.open&&/Victoire/.test(document.querySelector("#dlgFin").innerText)`, 8000, "le bilan de victoire");
  await ctx.etape("combat-bilan");
  const fin = (await app.api("GET", `/api/combats/${cid}`)).etat;
  ctx.verifier(fin.termine === true && fin.recap, "le combat n'est pas terminé avec son récapitulatif");
}

// ---------------------------------------------------------------- 3. un pack faux
async function packFaux(ctx) {
  const { app } = ctx, p = ctx.page;
  await app.api("POST", "/api/univers/nouveau", { nom: "Garde " + ctx.largeur, libre: true });
  const avant = (await app.api("GET", "/api/univers/gestion")).univers.map(u => u.nom).sort();
  const dossier = mkdtempSync(join(tmpdir(), "cofdm-faux-"));
  try {
    const faux = join(dossier, "faux.json"), brise = join(dossier, "brise.json");
    writeFileSync(faux, JSON.stringify({ format: "cof-dm-pack", version: 1, cle: "faux", titre: "Faux", derivees: [{ cle: "a", nom: "A", formule: "nul" }] }));
    writeFileSync(brise, "{ ceci n'est pas du JSON");
    ctx.attend(/\/api\/univers\/nouveau$/, 422);
    await ctx.aller("/");
    await p.attendreSel("#fichier");
    await ctx.menu();
    await p.cliquer("#fichier");
    await p.cliquerTexte("button", "Nouvel univers");
    await p.attendreSel("#u-nom");
    await ctx.etape("nouvel-univers");
    await p.saisir("#u-nom", "Refusé");
    await p.eval(`(()=>{const r=document.querySelector("[name=u-sys][value=pack]");r.checked=true;r.dispatchEvent(new Event("change",{bubbles:true}))})()`);
    await p.joindre("#u-pack", faux);
    await p.cliquer("#u-creer");
    const raison = await p.attendre(`(()=>{const e=document.querySelector("#u-err");return e&&!e.hidden&&e.textContent.trim()})()`, 8000, "la raison du refus");
    ctx.verifier(/derivees\.0\.formule/.test(raison), "la raison du refus ne cite pas la formule fautive : " + raison);
    await ctx.etape("pack-refuse");
    // un fichier qui n'est pas du JSON : refusé par l'écran lui-même
    await p.joindre("#u-pack", brise);
    await p.cliquer("#u-creer");
    const r2 = await p.attendre(`(()=>{const e=document.querySelector("#u-err");return e&&!e.hidden&&/JSON/.test(e.textContent)&&e.textContent.trim()})()`, 8000, "refus d'un fichier qui n'est pas du JSON");
    ctx.verifier(!!r2, "pas de message pour un fichier illisible");
    await ctx.etape("json-brise");
    const apres = (await app.api("GET", "/api/univers/gestion")).univers.map(u => u.nom).sort();
    ctx.verifier(JSON.stringify(avant) === JSON.stringify(apres), `un univers a été créé malgré le refus : ${avant} -> ${apres}`);
    ctx.verifier((await app.api("GET", "/api/univers")).courant.nom === "Garde " + ctx.largeur, "l'univers ouvert a changé après un pack refusé");
    ctx.verifier(!readdirSync(join(app.donnees, "univers")).some(f => f.startsWith("Refusé")), "un fichier d'univers « Refusé » est resté sur le disque");
  } finally { rmSync(dossier, { recursive: true, force: true }); }
}

// ---------------------------------------------------------------- 4. page des joueurs
async function joueurs(ctx) {
  const { app } = ctx, p = ctx.page;
  const ids = await univers(ctx, "Joueurs " + ctx.largeur, { marqueurs: true });
  await app.api("PUT", "/api/fonctionnalites", { page_joueurs: true });
  await app.api("POST", "/api/acces/joueurs", { active: true });
  await app.api("PUT", "/api/joueurs/edition", { active: false });
  ctx.collecter();
  const sansMarqueurs = async quand => {
    const html = await p.eval("document.documentElement.outerHTML");
    for (const [nom, m] of Object.entries(MARQUEURS)) ctx.verifier(!html.includes(m), `${quand} : le marqueur « ${nom} » (${m}) est dans la page des joueurs`);
    for (const c of ctx.corps.filter(c => c.url.startsWith("/api/joueur/"))) for (const [nom, m] of Object.entries(MARQUEURS)) ctx.verifier(!c.texte.includes(m), `${quand} : le marqueur « ${nom} » est dans la réponse ${c.url}`);
  };
  await ctx.aller("/joueur.html");
  await p.attendre(`${p.vu(".carte-pj")}||${p.vu("#pj-changer")}`, 8000, "le choix du personnage");
  if (await p.eval(p.vu(".carte-pj"))) { await ctx.etape("choix-pj"); await p.cliquer(".carte-pj"); }
  await p.attendre(`document.body.innerText.includes("verrouillée")`, 8000, "la feuille verrouillée");
  ctx.verifier(await p.eval(`!document.querySelector("#fp-modifier")`), "la feuille verrouillée propose « Modifier »");
  await ctx.etape("feuille-verrouillee");
  await pause(500);
  await sansMarqueurs("feuille verrouillée");

  await app.api("PUT", "/api/joueurs/edition", { active: true });
  await p.attendreSel("#fp-modifier", 10000);
  await ctx.etape("feuille-deverrouillee");
  await p.cliquer("#fp-modifier");
  await p.attendreSel("#fp-form");
  await p.saisir(await p.parLibelle("Langues"), "patois des digues");
  await ctx.etape("feuille-edition-joueur");
  await p.eval(`document.querySelector("#fp-form button[type=submit]").click()`);
  await p.attendre(`!document.querySelector("#fp-form")&&document.querySelector("#fp-modifier")`, 8000, "feuille enregistrée par le joueur");
  await ctx.etape("feuille-enregistree");
  await sansMarqueurs("feuille déverrouillée");
  const f = await app.api("GET", `/api/entites/${ids.pj}/feuille`);
  ctx.verifier(f.notes === MARQUEURS.note, "la feuille écrite par le joueur a perdu la note du MJ");
  ctx.verifier(f.langues === "patois des digues", "la saisie du joueur n'est pas enregistrée");
}

// ---------------------------------------------------------------- 5. afficheur de table pendant un combat
async function afficheur(ctx) {
  const { app } = ctx, p = ctx.page;
  const ids = await univers(ctx, "Afficheur " + ctx.largeur, { marqueurs: true });
  const lance = await app.api("POST", "/api/combats", { nom: "Rixe d'afficheur", pj: [ids.pj] }, 201);
  const cid = lance.combat.id;
  const act = corps => app.api("POST", `/api/combats/${cid}/actions`, corps);
  const m = await act({ type: "ajouter", kind: "monstre", ref_id: ids.monstre, qte: 1, camp: "ennemi", alias: "Silhouette" });
  await act({ type: "ajouter", kind: "monstre", ref_id: ids.monstre, qte: 1, camp: "ennemi", cache: true, alias: MARQUEURS.cache });
  ctx.collecter();
  const secrets = async quand => {
    const texte = await p.eval("document.documentElement.outerHTML");
    for (const x of [MARQUEURS.monstre, MARQUEURS.cache, MARQUEURS.note, MARQUEURS.secret]) ctx.verifier(!texte.includes(x), `${quand} : « ${x} » est dans l'afficheur`);
    const t = await p.texte();
    ctx.verifier(!/\b(137|97)\b/.test(t), `${quand} : les PV d'un adversaire sont affichés (${t.match(/.{0,20}\b(137|97)\b.{0,20}/)?.[0]?.replace(/\s+/g, " ")})`);
  };
  await ctx.aller("/afficheur.html");
  await p.attendre(`document.body.innerText.includes("Silhouette")`, 10000, "l'adversaire (sous son alias) dans l'afficheur");
  await ctx.etape("afficheur");
  await secrets("au début");
  const adv = Object.values(m.etat.cbts).find(c => c.alias === "Silhouette");
  await act({ type: "pv", id: adv.id, sens: "degats", valeur: 40 });
  await act({ type: "suivant" });
  await p.attendre(`document.body.innerText.includes("Silhouette")`, 5000);
  await pause(1200);
  await ctx.etape("afficheur-apres-degats");
  await secrets("après des dégâts");
  ctx.verifier(!/\b97\b/.test(await p.texte()), "les PV restants d'un adversaire sont affichés");
  // le même combat sur l'écran du MJ montre bien les vrais PV : le contrôle porte sur le bon combat
  const etat = (await app.api("GET", `/api/combats/${cid}`)).etat;
  ctx.verifier(Object.values(etat.cbts).some(c => c.pv === 97), "le contrôle ne portait pas sur les PV attendus (97)");
}

// ---------------------------------------------------------------- 6. packs en d100
// Combat, feuille et bestiaire sur les deux packs d100 inventés : défense choisie, variantes, dégâts
// selon le jet, sauvegarde, perte en combat et depuis la feuille, montants d'une créature. L'afficheur
// n'en montre rien.
const D100 = {
  veilleurs: { attaque: "corps_a_corps", carac: { vigueur: 48, doigte: 60, tete: 50, coeur: 45 }, bete: { "comp.empoigner": 40, "comp.se_derober": 30, "v.vivacite": 40 },
    ressource: "calme", max: 45, perte: "Effroi", variante: "aide", defense: "derobade", sauvegarde: "Encaisser" },
  compagnie: { attaque: "lame", carac: { bras: 45, cran: 40, carcasse: 42, oeil: 44 }, bete: { "comp.lames": 45, "comp.bouclier": 30, "v.allant": 5, "v.cuir": 2 },
    ressource: "aplomb", max: 8, perte: "Terreur", variante: "facile", defense: "parade", sauvegarde: "Tenir bon" },
};
const d100 = nom => async ctx => {
  const { app } = ctx, p = ctx.page, x = D100[nom], pack = JSON.parse(readFileSync(join(RACINE, "exemples", nom + ".json"), "utf8"));
  const vie = pack.ressources.find(r => r.role === "vie").cle, modele = pack.combat.pertes[0];
  pack.combat.pertes.push({ ...modele, cle: "saignee", nom: "Saignée", ressource: vie }); // une perte de vie, que l'exemple n'a pas
  await app.api("POST", "/api/univers/nouveau", { nom: `${nom} ${ctx.largeur}`, pack });
  const pj = await app.api("POST", "/api/entites", { type: "pj", nom: "Ysée", data: { statut: "actif", niveau: 1 } }, 201);
  const cle = pack.pertes?.[0]?.cle || pack.combat.pertes[0].cle, res = pack.ressources.find(r => r.cle === x.ressource);
  await app.api("PUT", `/api/entites/${pj.id}/feuille`, { carac: x.carac, ressources: res.max_saisi ? { [x.ressource]: { actuel: 12, max: 12 } } : {},
    attaques: [{ nom: "Lame courte", type: x.attaque, dm: "1d6" }] });
  const bete = await app.api("POST", "/api/bestiaire", { nom: "Chose du ressac", pv: 60, valeurs: x.bete, attaques: [{ nom: "Griffes", type: x.attaque, bonus: 40, dm: "1d6" }],
    pertes: { [cle]: { reussite: "0", echec: "1d4+1" } } }, 201);

  ctx.attend(/\/api\/bestiaire\/tables$/, 404); // pas de créateur de monstre dans ces packs
  // le bestiaire : les montants se lisent, se changent et sont gardés ; pas de « critique sur »
  await ctx.aller(`/#/bestiaire/${bete.id}`);
  await p.attendreSel(`[data-perte] [data-montant=echec]`);
  ctx.verifier(await p.eval(`document.querySelector("[data-perte] [data-montant=echec]").value==="1d4+1"&&!document.querySelector("#b-form [name=crit]")`), "les montants de la créature ou le champ « critique sur » sont faux");
  await p.saisir("[data-perte] [data-montant=echec]", "3");
  await ctx.etape("bestiaire");
  await p.eval(`document.querySelector("#b-form button[type=submit]").click()`);
  await pause(700);
  ctx.verifier((await app.api("GET", `/api/bestiaire/${bete.id}`)).pertes[cle].echec === "3", "le montant modifié n'est pas enregistré");

  // la feuille : une perte demandée par le MJ, dé saisi
  await ctx.aller(`/#/f/${pj.id}`);
  await p.attendreSel("[data-perte]", 10000);
  const avant = (await app.api("GET", `/api/entites/${pj.id}/feuille`)).ressources[x.ressource]?.actuel ?? x.max;
  await p.eval(`document.querySelector("button[data-perte]").click()`);
  await p.attendreSel(".fp-effet-boite [data-montant=echec]");
  await p.saisir(".fp-effet-boite [data-montant=echec]", "2");
  await p.saisir(".fp-effet-boite [data-p=des]", "95");
  await ctx.etape("feuille-perte");
  await p.eval(`document.querySelector(".fp-effet-boite button[type=submit]").click()`);
  await p.attendre(`!document.querySelector(".fp-effet-boite")`, 5000, "la perte enregistrée");
  const apres = (await app.api("GET", `/api/entites/${pj.id}/feuille`)).ressources[x.ressource].actuel;
  ctx.verifier(apres === avant - 2, `perte depuis la feuille : ${avant} puis ${apres}`);
  await ctx.etape("feuille");

  // le combat
  const c = await app.api("POST", "/api/combats", { nom: "Au ressac", pj: [pj.id] }, 201);
  const url = `/api/combats/${c.combat.id}`;
  await app.api("POST", url + "/actions", { type: "ajouter", kind: "monstre", ref_id: bete.id, qte: 1, camp: "ennemi" });
  const e0 = (await app.api("GET", url)).etat, moi = Object.values(e0.cbts).find(y => y.camp === "pj"), elle = Object.values(e0.cbts).find(y => y.camp !== "pj");
  await ctx.aller(`/#/combat/${c.combat.id}`);
  await p.attendre(`document.querySelector("#aAtt option")`, 10000, "le combat");
  await p.eval(`document.querySelector("[data-pane=action]").click()`);
  const choisir = (sel, v) => p.eval(`(()=>{const s=document.querySelector(${JSON.stringify(sel)});s.value=${JSON.stringify(v)};s.dispatchEvent(new Event("change",{bubbles:true}))})()`);
  await choisir("#aAtt", moi.id);
  await p.attendreSel("#aDef");
  await choisir("#aDef", x.defense);
  await p.eval(`document.querySelector('.opt-att input[value=${x.variante}]').click()`);
  // un jet refusé garde la saisie
  ctx.attend(/\/actions$/, 422);
  await p.saisir("#aNat", "11"); await p.saisir("#aNatOpp", "500");
  await p.eval(`document.querySelector("#bAtk").click()`);
  await pause(600);
  ctx.verifier(await p.eval(`document.querySelector("#aNat").value==="11"&&document.querySelector('.opt-att input[value=${x.variante}]').checked`), "un jet refusé a effacé la saisie");
  await p.saisir("#aNat", "11"); await p.saisir("#aNatOpp", "94");
  await ctx.etape("combat-attaque");
  ctx.verifier(await p.eval(`(()=>{const b=document.querySelector("#bAtk").getBoundingClientRect();return b.height>0&&b.bottom<=innerHeight+1&&b.right<=innerWidth+1})()`), "le bouton « Résoudre l'attaque » sort de l'écran");
  await p.eval(`document.querySelector("#bAtk").click()`);
  await p.attendreSel("#rDes, .rPart"); // un coup typé se saisit part par part
  await ctx.etape("combat-resultat");
  let e = (await app.api("GET", url)).etat;
  ctx.verifier(e.resultat.defense?.cle === x.defense && e.resultat.defense.jet.nat === 94 && e.resultat.variantes?.length === 1, "la défense ou la variante choisie n'est pas partie");
  await p.saisir("#rDes, .rPart", "4");
  await p.eval(`document.querySelector("[data-a=applyDes]").click()`);
  await p.attendreSel("[data-a=nouvelleAttaque]");

  // sauvegarde des deux, puis perte du PJ avec les montants de la créature
  const demander = async (quoi, qui, etape) => {
    await p.eval(`(()=>{const f=document.querySelector("#fDemande");if(f.hidden){document.querySelector("[data-ouvre=fDemande]").click()}
      const s=document.querySelector("#dQuoi");s.value=[...s.options].find(o=>o.textContent===${JSON.stringify(quoi)}).value;s.dispatchEvent(new Event("change",{bubbles:true}))})()`);
    for (const id of qui) {
      await p.eval(`(()=>{const c=document.querySelector('[data-qui="${id}"]');if(!c.checked)c.click()})()`);
      await p.saisir(`[data-de="${id}"]`, "90");
    }
    await ctx.etape(etape);
    await p.eval(`document.querySelector("#bDemande").click()`);
    await p.attendre(`document.querySelector("#dRes .verdict")?.innerText.toLowerCase().includes(${JSON.stringify(quoi.toLowerCase())})`, 5000, `le résultat de « ${quoi} »`);
    await ctx.etape(etape + "-resultat");
  };
  await demander(x.sauvegarde, [moi.id, elle.id], "sauvegarde");
  ctx.verifier((await app.api("GET", url)).etat.serie.lignes.length === 2, "la sauvegarde ne porte pas sur les deux combattants");
  await p.eval(`document.querySelector('[data-qui="${elle.id}"]').click()`);
  await demander(x.perte, [moi.id], "perte");
  e = (await app.api("GET", url)).etat;
  ctx.verifier(e.serie.lignes[0].perdu === 3, `perte : ${JSON.stringify(e.serie.lignes[0].perdu)} au lieu de 3, le montant de la créature`);

  // une variante cochée remplace celles des états, et inversement
  await p.eval(`document.querySelector('#fDemande [data-variantes] input[value=${x.variante}]').click()`);
  ctx.verifier(await p.eval(`!document.querySelector("#dEtats").checked`), "une variante cochée laisse « ce que donnent les états »");
  await p.eval(`document.querySelector("#dEtats").click()`);
  ctx.verifier(await p.eval(`!document.querySelector("#fDemande [data-variantes] input:checked")`), "« ce que donnent les états » laisse une variante cochée");

  // un combattant arrive pendant la saisie : elle reste ; un double clic ne demande qu'un jet
  const lignes = async () => (await app.api("GET", url)).etat.log.filter(l => l.t.startsWith("Saignée de")).length;
  await p.eval(`(()=>{const s=document.querySelector("#dQuoi");s.value=[...s.options].find(o=>o.textContent==="Saignée").value;s.dispatchEvent(new Event("change",{bubbles:true}))})()`);
  await p.attendre(`document.querySelector('[data-qui="${moi.id}"]:not(:disabled)')`, 5000, "la perte de vie, permise au PJ");
  await p.eval(`(()=>{const c=document.querySelector('[data-qui="${moi.id}"]');if(!c.checked)c.click()})()`);
  await p.saisir(`[data-de="${moi.id}"]`, "95"); await p.saisir("#dDiv", "-1"); await p.saisir("#fDemande [data-montant=echec]", "999");
  await app.api("POST", url + "/actions", { type: "ajouter", kind: "monstre", ref_id: bete.id, qte: 1, camp: "ennemi" });
  await p.attendre(`document.querySelectorAll("#dForm [data-qui]").length===3`, 5000, "le renfort dans la demande");
  ctx.verifier(await p.eval(`document.querySelector('[data-de="${moi.id}"]').value==="95"&&document.querySelector("#dDiv").value==="-1"&&document.querySelector("#fDemande [data-montant=echec]").value==="999"`), "la saisie s'est perdue à l'arrivée d'un combattant");
  await p.eval(`document.querySelector("#bDemande").click();document.querySelector("#bDemande").click()`);
  await p.attendre(`document.querySelector("#dRes")?.innerText.toLowerCase().includes("reste 0")`, 5000, "« reste 0 » après une perte qui prend tout");
  await pause(400);
  ctx.verifier(await lignes() === 1, `double clic : ${await lignes()} jets au lieu d'un`);
  await ctx.etape("perte-de-vie");
  await app.api("POST", url + "/actions", { type: "annuler" });
  await p.eval(`document.querySelector("#fDemande [data-fermer]").click()`);

  // un test opposé avec une variante
  await p.eval(`document.querySelector("[data-ouvre=fTest]").click();document.querySelector("#tOpp").click()`);
  await p.saisir("#tNat", "20"); await p.saisir("#tNatOpp", "80");
  await ctx.etape("test-oppose");
  await p.eval(`document.querySelector("#bTest").click()`);
  await p.attendreSel("#tRes .verdict");
  await ctx.etape("test-resultat");

  await ctx.aller("/afficheur.html");
  await p.attendre(`document.body.innerText.includes("Chose du ressac")`, 10000, "l'adversaire dans l'afficheur");
  const table = await p.eval("document.documentElement.outerHTML");
  for (const s of [x.perte, x.sauvegarde, "Dérobade", "Parade", "1d4+1"]) ctx.verifier(!table.includes(s), `« ${s} » est dans l'afficheur`);
  await ctx.etape("afficheur");
};

// ---------------------------------------------------------------- 7. types de dégâts et résistances
// Saisie au bestiaire, sur la feuille, sur un objet et une capacité, attaque aux vrais dés à deux parts
// sur une créature fragile ; l'afficheur n'en dit rien.
async function degats(ctx) {
  const { app } = ctx, p = ctx.page;
  ctx.attend(/\/api\/bestiaire\/tables$/, 404);
  const ids = await univers(ctx, "Dégâts " + ctx.largeur);
  const valider = async (sel, quoi) => { await p.eval(`document.querySelector(${JSON.stringify(sel)}).click()`); await pause(700); await ctx.etape(quoi); };

  // bestiaire : type, dégâts en plus, résistance
  await ctx.aller(`/#/bestiaire/${ids.monstre}`);
  await p.attendreSel("#b-form .bst-atk [data-dg-type]");
  await p.saisir("#b-form [data-dg-type]", "choc");
  await p.cliquer("#b-form [data-dg-ajout]");
  await p.saisir("#b-form .dg-part [data-dg-dm]", "1d4");
  await p.saisir("#b-form .dg-part [data-dg-pt]", "suie");
  await p.cliquer("#b-form [data-res-ajout]");
  await p.saisir("#b-form .dg-res [data-res-type]", "braise");
  await p.saisir("#b-form .dg-res [data-res-mode]", "fragile");
  await ctx.etape("bestiaire-saisie");
  await valider("#b-form button[type=submit]", "bestiaire-enregistre");
  const m = await app.api("GET", `/api/bestiaire/${ids.monstre}`);
  ctx.verifier(m.attaques[0].type_degats === "choc" && m.attaques[0].parts?.[0]?.dm === "1d4" && m.attaques[0].parts[0].type_degats === "suie", "attaque du monstre mal enregistrée : " + JSON.stringify(m.attaques));
  ctx.verifier(m.resistances?.length === 1 && m.resistances[0].mode === "fragile" && m.resistances[0].type === "braise" && m.resistances[0].valeur === 0, "résistances du monstre : " + JSON.stringify(m.resistances));

  // feuille : une attaque à deux parts et une résistance saisie
  await ctx.aller(`/#/f/${ids.pj}`);
  await p.cliquer("#fp-modifier");
  await p.attendreSel("#fp-atk");
  await p.cliquer("#fp-atk");
  await p.saisir(".fp-atk:last-child [data-k=nom]", "Lame couvante");
  await p.saisir(".fp-atk:last-child [data-k=type]", "melee");
  await p.saisir(".fp-atk:last-child [data-k=dm]", "1d6");
  await p.cliquer(".fp-atk:last-child [data-dg-ajout]");
  await p.saisir(".fp-atk:last-child [data-dg-dm]", "1d4");
  await p.saisir(".fp-atk:last-child [data-dg-pt]", "braise");
  await p.cliquer("#fp-form [data-res-ajout]");
  await p.saisir("#fp-form .dg-res [data-res-type]", "choc");
  await p.saisir("#fp-form .dg-res [data-res-mode]", "amorti");
  await p.saisir("#fp-form .dg-res [data-res-valeur]", "3");
  await p.eval(`document.querySelector("#fp-form .dg-res").scrollIntoView({block:"center"})`);
  await ctx.etape("feuille-saisie");
  await p.eval(`document.querySelector("#fp-form button[type=submit]").click()`);
  await p.attendre(`!document.querySelector("#fp-form")&&document.querySelector(".dg-eff")?.textContent.includes("Amorti (Choc) 3")`, 8000, "la résistance du PJ sur sa feuille");
  const f = await app.api("GET", `/api/entites/${ids.pj}/feuille`);
  const lame = f.attaques.find(a => a.nom === "Lame couvante");
  ctx.verifier(lame?.parts?.[0]?.type_degats === "braise" && f.resistances?.[0]?.valeur === 3, "feuille mal enregistrée : " + JSON.stringify([f.attaques, f.resistances]));
  ctx.verifier((await p.texte()).includes("1d4 Braise"), "la feuille ne dit pas les dégâts en plus");
  await p.eval(`document.querySelector(".dg-eff").scrollIntoView({block:"center"})`);
  await ctx.etape("feuille-lue");

  // un objet du monde : son arme
  const objet = await app.api("POST", "/api/entites", { type: "objet", nom: "Brandon", data: { equipement: { arme: { type: "melee", dm: "1d4", type_degats: "braise" } } } }, 201);
  await ctx.aller(`/#/f/${objet.id}`);
  await p.attendre(`document.querySelector("#vue").innerText.includes("1d4 Braise")`, 8000, "le type sur la fiche de l'objet");
  await ctx.etape("objet");

  // le combat : deux totaux, un par part, sur la créature fragile à la braise
  delete m.id; delete m.modifie;
  await app.api("PUT", `/api/bestiaire/${ids.monstre}`, { ...m, pv: 40 }); // elle survit : le résultat reste à l'écran
  const c = await app.api("POST", "/api/combats", { nom: "Au feu", pj: [ids.pj] }, 201);
  const url = `/api/combats/${c.combat.id}`;
  await app.api("POST", url + "/actions", { type: "ajouter", kind: "monstre", ref_id: ids.monstre, qte: 1, camp: "ennemi" });
  const e0 = (await app.api("GET", url)).etat, moi = Object.values(e0.cbts).find(y => y.camp === "pj"), elle = Object.values(e0.cbts).find(y => y.camp !== "pj");
  await ctx.aller(`/#/combat/${c.combat.id}`);
  await p.attendre(`document.querySelector("#aAtt option")`, 10000, "le combat");
  await p.eval(`document.querySelector("[data-pane=action]").click()`);
  await p.saisir("#aAtt", moi.id);
  await p.saisir("#aTgt", elle.id);
  await p.saisir("#aAtk", String(moi.attaques.findIndex(a => a.nom === "Lame couvante")));
  await p.attendre(`document.querySelector("#aDg").textContent.includes("Braise")`, 5000, "les parts annoncées avant le jet");
  if (await p.eval(`!document.querySelector("#natWrap").hidden`)) await p.saisir("#aNat", "15");
  await ctx.etape("combat-attaque");
  ctx.verifier(await p.eval(`(()=>{const b=document.querySelector("#bAtk").getBoundingClientRect();return b.height>0&&b.bottom<=innerHeight+1&&b.right<=innerWidth+1})()`), "le bouton « Résoudre l'attaque » sort de l'écran");
  await p.eval(`document.querySelector("#bAtk").click()`);
  await p.attendre(`document.querySelectorAll("#result .rPart").length===2`, 5000, "un champ par part");
  const champs = await p.eval(`[...document.querySelectorAll("#result .parts label")].map(l=>l.textContent).join("|")`);
  ctx.verifier(/Entaille.*Braise/.test(champs), "libellés des parts : " + champs);
  await p.saisir("#result .rPart", "5");
  await p.eval(`document.querySelector("[data-a=applyDes]").click()`);
  await pause(500);
  ctx.verifier((await app.api("GET", url)).etat.resultat.applique === null, "une part non saisie a été comptée 0");
  await p.eval(`(()=>{const i=document.querySelectorAll("#result .rPart")[1];i.value="4";i.dispatchEvent(new Event("input",{bubbles:true}))})()`);
  await ctx.etape("combat-saisie");
  await p.eval(`document.querySelector("[data-a=applyDes]").click()`);
  await p.attendre(`document.querySelector("#result").innerText.includes("Fragile → 8")`, 5000, "le détail par part");
  const r = (await app.api("GET", url)).etat.resultat;
  ctx.verifier(r.brut === 13 && r.applique === 13, `dégâts : brut ${r.brut}, appliqués ${r.applique} au lieu de 13`);
  await ctx.etape("combat-resultat");
  await p.eval(`document.querySelector("[data-ouvre=fTous]").click();document.querySelector('#orderTous [data-a=fiche][data-id="${elle.id}"]').click()`);
  await p.attendre(`document.querySelector("#ficheCbt").innerText.includes("Fragile (Braise)")`, 5000, "les résistances dans la fiche du combattant");
  await ctx.etape("combattant");

  await ctx.aller("/afficheur.html");
  await p.attendre(`document.body.innerText.includes("Brume-rôdeur")`, 10000, "l'adversaire dans l'afficheur");
  const table = await p.eval("document.documentElement.outerHTML");
  for (const s of ["Fragile", "Amorti", "Braise", "Suie", "resiste."]) ctx.verifier(!table.includes(s), `« ${s} » est dans l'afficheur`);
  await ctx.etape("afficheur");

  // beaucoup de types : la résistance d'un bonus se choisit en deux listes, et la valeur 0 est gardée
  const gros = structuredClone(PACK);
  for (let i = 1; i <= 10; i++) gros.combat.types_degats.push({ cle: "t" + i, nom: "Essai " + i });
  for (const [pack, suite] of [[PACK, "groupe"], [gros, "deux-listes"]]) {
    await app.api("POST", "/api/univers/nouveau", { nom: `Bonus ${suite} ${ctx.largeur}`, pack });
    const o = await app.api("POST", "/api/entites", { type: "objet", nom: "Manteau", data: {} }, 201);
    await ctx.aller(`/#/f/${o.id}`);
    await p.eval("location.reload()");
    await pause(400);
    await p.cliquerTexte("#vue button", "Modifier");
    await p.attendre(`document.querySelector("[data-ajout-bonus]:not([hidden])")`, 8000, "les bonus d'un objet");
    await p.cliquer("[data-ajout-bonus]");
    if (suite === "groupe") await p.saisir(".fp-inv-bonus [data-b=cible]", "resiste.choc.tenace");
    else {
      await p.saisir(".fp-inv-bonus [data-b=cible]", await p.eval(`document.querySelector(".fp-inv-bonus option[data-resiste]").value`));
      await p.saisir(".fp-inv-bonus [data-rt]", "choc");
      await p.saisir(".fp-inv-bonus [data-rm]", "tenace");
    }
    await p.saisir(".fp-inv-bonus [data-b=valeur]", "0");
    await p.eval(`document.querySelector("[data-ajout-bonus]").scrollIntoView({block:"center"})`);
    await ctx.etape("bonus-" + suite);
    await p.cliquerTexte("#vue button.primary", "Enregistrer");
    await pause(700);
    const b = (await app.api("GET", `/api/entites/${o.id}`)).data.equipement?.bonus?.[0];
    ctx.verifier(b?.cible === "resiste.choc.tenace" && !b.valeur, `bonus (${suite}) : ${JSON.stringify(b)}`);
    ctx.verifier((await p.texte()).includes("Tenace (Choc)"), `bonus (${suite}) : pas dit sur la fiche`);
  }

  // la bibliothèque : le type et les parts d'une capacité sont gardés à l'enregistrement
  await ctx.aller("/#/voies/voies");
  await p.cliquer("#v-liste [data-id]");
  await p.attendre(`!!document.querySelector(".v-rang [data-dg-type]")`, 8000, "le type de dégâts d'une capacité");
  await p.eval(`(()=>{const r=document.querySelector(".v-rang");r.open=true;const s=r.querySelector("[data-a=genre]");s.value=s.options[1].value;s.dispatchEvent(new Event("change",{bubbles:true}))})()`);
  await p.saisir(".v-rang [data-a=degats]", "2d6");
  await p.saisir(".v-rang [data-dg-type]", "braise");
  await p.cliquer(".v-rang [data-dg-ajout]");
  await p.saisir(".v-rang .dg-part [data-dg-dm]", "1d6");
  await p.saisir(".v-rang .dg-part [data-dg-pt]", "suie");
  await p.eval(`document.querySelector(".v-rang .dg").scrollIntoView({block:"center"})`);
  await ctx.etape("capacite");
  await p.eval(`document.querySelector("#v-form button[type=submit]").click()`);
  await pause(800);
  const voies = (await app.api("GET", "/api/pack/parcours")).elements;
  ctx.verifier(voies.some(v => v.rangs?.some(x => x.action?.type_degats === "braise" && x.action.parts?.[0]?.type_degats === "suie")), "la capacité ne garde pas son type et ses parts");
}

// ---------------------------------------------------------------- 9. effets de zone
// Un monstre à attaque de zone (saisi au bestiaire), une capacité avec sauvegarde (lanternes) et une à
// jet commun (compagnie), aux dés virtuels puis réels ; la table et les joueurs n'en voient rien.
async function zone(ctx) {
  const { app } = ctx, p = ctx.page;
  ctx.attend(/\/api\/bestiaire\/tables$/, 404);
  const ids = await univers(ctx, "Zone " + ctx.largeur);
  const pj = [ids.pj];
  for (const nom of ["Bérénice", "Colin", "Dorothée"]) {
    const x = await app.api("POST", "/api/entites", { type: "pj", nom, data: { statut: "actif", niveau: 2 } }, 201);
    await app.api("PUT", `/api/entites/${x.id}/feuille`, await app.api("GET", `/api/entites/${x.id}/feuille`));
    pj.push(x.id);
  }
  // un lanceur : la voie des flammes au rang du « Brasier »
  const mage = await app.api("POST", "/api/entites", { type: "pj", nom: "Ombeline", data: { statut: "actif", niveau: 6 } }, 201);
  const f = await app.api("GET", `/api/entites/${mage.id}/feuille`);
  f.champs = { ...f.champs, huile: "pleine" };
  f.voies = [{ nom: "Parler aux flammes", ref: "lanternes-flamme", rang: 4 }];
  await app.api("PUT", `/api/entites/${mage.id}/feuille`, f);
  const table = () => p.eval("document.documentElement.outerHTML");
  const des = async v => { await p.eval(`localStorage.setItem("cof-des",${JSON.stringify(v)});location.reload()`); await pause(700); };
  const cocher = (id, boite = "#aZone") => p.eval(`(()=>{const c=document.querySelector('${boite} [data-zc="${id}"]');if(!c.checked)c.click()})()`);
  const voir = sel => p.eval(`document.querySelector(${JSON.stringify(sel)})?.scrollIntoView({block:"center"})`);
  const fiche = id => p.eval(`document.querySelector("[data-ouvre=fTous]").click();document.querySelector('#orderTous [data-a=fiche][data-id="${id}"]').click()`);

  // bestiaire : un monstre avec une zone, relu après enregistrement
  await ctx.aller("/#/bestiaire");
  await p.cliquer("#b-nouveau");
  await p.attendreSel("#b-form .bst-atk [data-z=oui]");
  await p.saisir("#b-form [name=nom]", "Soufre ancien");
  await p.saisir("#b-form [name=pv]", "60");
  await p.saisir("#b-form .bst-atk [data-k=nom]", "Haleine");
  await p.saisir("#b-form .bst-atk [data-k=bonus]", "40");
  await p.saisir("#b-form .bst-atk [data-k=dm]", "2d4");
  await p.cliquer("#b-form [data-z=oui]");
  await p.saisir("#b-form [data-z=max]", "3");
  await p.saisir("#b-form [data-z=sauvegarde]", "souffle");
  await p.saisir("#b-form [data-z=difficulte]", "12");
  await p.saisir("#b-form [data-z=si]", "tenace");
  await voir("#b-form [data-zone]");
  await ctx.etape("bestiaire-saisie");
  await p.eval(`document.querySelector("#b-form button[type=submit]").click()`);
  await p.attendre(`/^#\\/bestiaire\\/\\d+/.test(location.hash)`, 8000, "monstre créé");
  const mid = +(await p.eval(`location.hash.split("/").pop()`));
  const voulu = JSON.stringify({ cibles_max: 3, difficulte: "12", sauvegarde: "souffle", si_reussie: "tenace" });
  const zoneDe = async () => { const z = (await app.api("GET", `/api/bestiaire/${mid}`)).attaques[0].zone; return JSON.stringify(z && Object.fromEntries(Object.entries(z).sort())); };
  ctx.verifier(await zoneDe() === voulu, "zone du monstre mal enregistrée : " + await zoneDe());
  await p.eval("location.reload()");
  await pause(700); // la page d'avant ne doit pas répondre à sa place
  await p.attendreSel("#b-form [data-z=max]");
  ctx.verifier(await p.eval(`["max","sauvegarde","difficulte","si","jet","degats"].map(k=>document.querySelector("#b-form [data-z="+k+"]").value).join("|")`) === "3|souffle|12|tenace||", "la zone relue est fausse");
  await p.eval(`document.querySelector("#b-form button[type=submit]").click()`);
  await pause(700);
  ctx.verifier(await zoneDe() === voulu, "un second enregistrement change la zone : " + await zoneDe());
  await voir("#b-form [data-zone]");
  await ctx.etape("bestiaire-relu");

  // bibliothèque : la zone d'une capacité est montrée et gardée à l'enregistrement
  await ctx.aller("/#/voies/voies");
  await p.cliquerTexte("#v-liste [data-id]", "Parler aux flammes");
  await p.attendre(`!!document.querySelector(".v-rang[data-r='3'] [data-z=max]")`, 8000, "la zone du Brasier");
  await p.eval(`(()=>{const r=document.querySelector(".v-rang[data-r='3']");r.open=true;r.querySelector("[data-zone]").scrollIntoView({block:"center"})})()`);
  ctx.verifier(await p.eval(`document.querySelector(".v-rang[data-r='3'] [data-z-jet]").hidden`), "le choix du jet est montré sans jet d'attaque");
  await ctx.etape("capacite");
  const brasier = async () => (await app.api("GET", "/api/pack/parcours")).elements.find(v => v.nom === "Parler aux flammes").rangs[3].action.zone;
  // une valeur par défaut écrite par le pack ne se récrit pas
  const sansDefaut = z => JSON.stringify(z && Object.fromEntries(Object.entries(z).filter(([k, v]) => !(k === "degats" && v === "commun")).sort()));
  const avant = sansDefaut(await brasier());
  await p.eval(`document.querySelector("#v-form button[type=submit]").click()`);
  await pause(800);
  ctx.verifier(sansDefaut(await brasier()) === avant, `la zone du Brasier a changé : ${avant} -> ${sansDefaut(await brasier())}`);
  await p.eval("location.reload()");
  await pause(700); // la page d'avant ne doit pas répondre à sa place
  await p.cliquerTexte("#v-liste [data-id]", "Parler aux flammes");
  await p.attendre(`document.querySelector(".v-rang[data-r='3'] [data-z=max]")?.value==="4"&&document.querySelector(".v-rang[data-r='3'] [data-z=oui]").checked`, 8000, "la zone du Brasier relue");

  // le combat : l'attaque de zone du monstre sur trois PJ, dés virtuels
  const c = await app.api("POST", "/api/combats", { nom: "Sous l'haleine", pj: [...pj, mage.id] }, 201);
  const url = `/api/combats/${c.combat.id}`, act = x => app.api("POST", url + "/actions", x);
  const etat = async () => (await app.api("GET", url)).etat;
  await act({ type: "ajouter", kind: "monstre", ref_id: mid, qte: 2, camp: "ennemi" });
  let e = await etat();
  const cbts = Object.values(e.cbts), betes = cbts.filter(x => x.camp !== "pj"), gens = cbts.filter(x => x.camp === "pj" && !x.nom.startsWith("Ombeline"));
  const moi = cbts.find(x => x.nom.startsWith("Ombeline"));
  const pret = async () => {
    await p.attendre(`document.querySelector("#aAtt option")`, 10000, "le combat");
    await p.eval(`document.querySelector("[data-pane=action]").click()`);
  };
  await ctx.aller(`/#/combat/${c.combat.id}`);
  await des("tous");
  await pret();
  await p.saisir("#aAtt", betes[0].id);
  await p.attendreSel("#aZone [data-zc]");
  ctx.verifier(await p.eval(`document.querySelector("#aTgt").closest("label").hidden`), "le choix d'une seule cible reste affiché");
  for (const g of gens.slice(0, 3)) await cocher(g.id);
  ctx.verifier(await p.eval(`document.querySelector("#aZone .zone-compte").textContent`) === "3 / 3", "compteur faux");
  ctx.verifier(await p.eval(`[...document.querySelectorAll("#aZone [data-zc]:not(:checked)")].every(x=>x.disabled)&&!document.querySelector("#aZone [data-ztous]")`), "le dépassement n'est pas bloqué");
  await voir("#aZone");
  await ctx.etape("choix-des-cibles");
  let l = [];
  for (let k = 0; k < 4; k++) {
    await p.eval(`document.querySelector("#bAtk").click()`);
    await p.attendreSel("#result .zone-res");
    l = (await etat()).zone.cibles;
    if (l.some(x => x.touche && x.final > 0)) break;
    await act({ type: "annuler" });
    await p.attendre(`!document.querySelector("#result .zone-res")`, 5000);
    for (const g of gens.slice(0, 3)) await cocher(g.id);
  }
  ctx.verifier(l.length === 3 && await p.eval(`document.querySelectorAll("#result .zone-ligne").length`) === 3, "trois lignes attendues");
  const pvAvant = Object.fromEntries(Object.values((await etat()).cbts).map(x => [x.id, x.pv]));
  const premier = l.find(x => x.touche && x.final > 0);
  await p.saisir(`#result [data-zm="${premier.cible}"]`, "1");
  await ctx.etape("zone-resultat");
  // le montant saisi résiste à un changement venu d'ailleurs
  await act({ type: "etat", id: betes[1].id, etat: "Gris" });
  await pause(600);
  ctx.verifier(await p.eval(`document.querySelector('#result [data-zm="${premier.cible}"]').value`) === "1", "le montant saisi s'est perdu");
  await p.eval(`document.querySelector("#result [data-a=zAppliquer]").click()`);
  await p.attendre(`document.querySelector("#result [data-a=zFermer]")`, 5000, "la zone appliquée");
  e = await etat();
  ctx.verifier(e.zone.applique === true && e.cbts[premier.cible].pv === pvAvant[premier.cible] - 1, "le montant modifié n'est pas appliqué");
  for (const x of e.zone.cibles.filter(x => x.cible !== premier.cible && x.touche)) ctx.verifier(e.cbts[x.cible].pv === Math.max(0, pvAvant[x.cible] - x.final), `dégâts de ${x.nom} faux`);
  await ctx.etape("zone-appliquee");
  await p.eval(`document.querySelector("#bUndo").click()`);
  await p.attendre(`document.querySelector("#result [data-a=zAppliquer]")`, 5000, "l'annulation rend la zone");
  ctx.verifier((await etat()).cbts[premier.cible].pv === pvAvant[premier.cible], "« Annuler » ne rend pas les PV");
  await p.eval(`document.querySelector("#result [data-a=skipDm]").click()`);
  await p.attendre(`!document.querySelector("#atkForm").hidden`, 5000, "la zone ignorée");

  // la capacité avec sauvegarde, dés virtuels : elle attend « Appliquer »
  const capacite = async () => {
    await fiche(moi.id);
    await p.cliquerTexte("#ficheCbt [data-a=capa]", "Brasier");
    await p.attendreSel("#cpZone [data-zc]");
  };
  await capacite();
  for (const b of betes) await cocher(b.id, "#cpZone");
  await ctx.etape("capacite-cibles");
  await p.eval(`document.querySelector("#cpOk").click()`);
  await p.attendreSel("#result .zone-res");
  e = await etat();
  ctx.verifier(e.zone?.applique === false && e.zone.cibles.length === 2 && e.zone.cibles.every(x => x.sauvegarde), "le Brasier n'attend pas, ou n'a pas ses deux sauvegardes : " + JSON.stringify(e.zone?.cibles));
  const pvBrasier = Object.fromEntries(betes.map(b => [b.id, e.cbts[b.id].pv]));
  await ctx.etape("capacite-resultat");
  await p.eval(`document.querySelector("#result [data-a=zAppliquer]").click()`);
  await p.attendre(`document.querySelector("#result [data-a=zFermer]")`, 5000, "le Brasier appliqué");
  e = await etat();
  for (const x of e.zone.cibles) ctx.verifier(e.cbts[x.cible].pv === Math.max(0, pvBrasier[x.cible] - x.final), `Brasier : dégâts de ${x.nom} faux`);
  await ctx.etape("capacite-appliquee");
  await p.eval(`document.querySelector("#result [data-a=zFermer]").click()`);

  // vrais dés : une saisie refusée reste, puis les dégâts communs en deux parts
  await des("reels");
  await pret();
  await capacite();
  for (const b of betes) await cocher(b.id, "#cpZone");
  await p.saisir(`#cpZone [data-zs="${betes[0].id}"]`, "12");
  ctx.attend(/\/actions$/, 422);
  await p.eval(`document.querySelector("#cpOk").click()`);
  await pause(700);
  ctx.verifier(await p.eval(`!document.querySelector("#fCapa").hidden&&document.querySelector('#cpZone [data-zs="${betes[0].id}"]').value==="12"`), "un refus a fermé la fenêtre ou effacé la saisie");
  await p.saisir(`#cpZone [data-zs="${betes[1].id}"]`, "3");
  await ctx.etape("vrais-des-saisie");
  await p.eval(`document.querySelector("#cpOk").click()`);
  await p.attendreSel("#result .zone-communs [data-zv]");
  ctx.verifier(await p.eval(`document.querySelectorAll("#result .zone-communs [data-zv]").length`) === 2, "deux parts communes attendues");
  const pvBetes = (await etat()).cbts[betes[0].id].pv;
  await p.eval(`document.querySelector("#result [data-a=zAppliquer]").click()`);
  await pause(400);
  ctx.verifier((await etat()).zone.applique === false, "des dés non saisis ont été comptés");
  await p.eval(`document.querySelectorAll("#result .zone-communs [data-zv]").forEach((i,k)=>{i.value=String(9-k*4);i.dispatchEvent(new Event("input",{bubbles:true}))})`);
  await ctx.etape("vrais-des-degats");
  await p.eval(`document.querySelector("#result [data-a=zAppliquer]").click()`);
  await p.attendre(`document.querySelector("#result [data-a=zFermer]")`, 5000, "la zone appliquée");
  ctx.verifier((await etat()).cbts[betes[0].id].pv < pvBetes, "les dégâts saisis ne sont pas appliqués");
  await p.eval(`document.querySelector("#result [data-a=zFermer]").click()`);
  // et une attaque de zone aux vrais dés : un dé d'attaque et une sauvegarde par cible
  await p.saisir("#aAtt", betes[0].id);
  await p.attendreSel("#aZone [data-zc]");
  ctx.verifier(await p.eval(`document.querySelector("#natWrap").hidden`), "un dé d'attaque commun est demandé pour un jet par cible");
  for (const g of gens.slice(0, 2)) { await cocher(g.id); await p.saisir(`#aZone [data-zn="${g.id}"]`, "18"); await p.saisir(`#aZone [data-zs="${g.id}"]`, "2"); }
  await voir("#aZone .zone-saisies");
  await ctx.etape("vrais-des-attaque");
  await p.eval(`document.querySelector("#bAtk").click()`);
  await p.attendreSel("#result .zone-communs [data-zv]");
  await p.saisir("#result .zone-communs [data-zv]", "6");
  await p.eval(`document.querySelector("#result [data-a=zAppliquer]").click()`);
  await p.attendre(`document.querySelector("#result [data-a=zFermer]")`, 5000, "l'attaque de zone appliquée");
  await ctx.etape("vrais-des-attaque-appliquee");

  // la table n'en voit rien
  await ctx.aller("/afficheur.html");
  await p.attendre(`document.body.innerText.includes("Soufre ancien")`, 10000, "le combat sur l'afficheur");
  for (const s of ["Haleine", "Brasier", "Souffle", "Appliquer à tous", "zone, "]) ctx.verifier(!(await table()).includes(s), `« ${s} » est dans l'afficheur`);
  await ctx.etape("afficheur");
  await app.api("PUT", "/api/fonctionnalites", { page_joueurs: true });
  await app.api("POST", "/api/acces/joueurs", { active: true });
  await ctx.aller("/joueur.html");
  await p.attendre(`${p.vu(".carte-pj")}||${p.vu("#pj-changer")}`, 8000, "le choix du personnage");
  // l'appareil a pu garder le personnage d'un autre parcours : on repasse par le choix
  if (!(await p.eval(p.vu(".carte-pj")))) await p.cliquer("#pj-changer");
  await p.cliquerTexte(".carte-pj", "Ombeline");
  await p.attendre(`document.body.innerText.includes("Ombeline")`, 8000, "la feuille d'Ombeline");
  await pause(800);
  for (const s of ["zone, ", "Appliquer à tous", "cibles_max", "Haleine"]) ctx.verifier(!(await table()).includes(s), `« ${s} » est sur la page des joueurs`);
  await ctx.etape("page-joueurs");

  // jet commun : « Grand fauchage » (compagnie)
  const autre = JSON.parse(readFileSync(join(RACINE, "exemples", "compagnie.json"), "utf8"));
  await app.api("POST", "/api/univers/nouveau", { nom: "Fauchage " + ctx.largeur, pack: autre });
  const y = await app.api("POST", "/api/entites", { type: "pj", nom: "Ysée", data: { statut: "actif", niveau: 3 } }, 201);
  await app.api("PUT", `/api/entites/${y.id}/feuille`, { carac: D100.compagnie.carac, attaques: [{ nom: "Sabre", type: "lame", dm: "1d6" }], voies: [{ nom: "Art du feu", rang: 3 }] });
  const bete = await app.api("POST", "/api/bestiaire", { nom: "Rat de cale", pv: 30, valeurs: D100.compagnie.bete, attaques: [{ nom: "Crocs", type: "lame", bonus: 40, dm: "1d4" }] }, 201);
  const d = await app.api("POST", "/api/combats", { nom: "Dans la cale", pj: [y.id] }, 201);
  const url2 = `/api/combats/${d.combat.id}`;
  await app.api("POST", url2 + "/actions", { type: "ajouter", kind: "monstre", ref_id: bete.id, qte: 4, camp: "ennemi" });
  const e2 = (await app.api("GET", url2)).etat, ysee = Object.values(e2.cbts).find(x => x.camp === "pj"), rats = Object.values(e2.cbts).filter(x => x.camp !== "pj");
  await ctx.aller(`/#/combat/${d.combat.id}`);
  await pret();
  await fiche(ysee.id);
  await p.cliquerTexte("#ficheCbt [data-a=capa]", "Grand fauchage");
  await p.attendreSel("#aZone [data-zc]");
  ctx.verifier(!(await p.eval(`!!document.querySelector("#aZone [data-ztous]")`)), "« Tous les adversaires » proposé alors qu'ils sont quatre pour trois");
  for (const r of rats.slice(0, 3)) { await cocher(r.id); await p.saisir(`#aZone [data-zo="${r.id}"]`, "97"); }
  await p.saisir(`#aZone [data-zdef="${rats[1].id}"]`, "");
  ctx.verifier(await p.eval(`!document.querySelector('#aZone [data-zo="${rats[1].id}"]')&&document.querySelector('#aZone [data-zo="${rats[0].id}"]').value==="97"`), "la défense par cible est mal saisie");
  ctx.verifier(await p.eval(`!document.querySelector("#natWrap").hidden&&!document.querySelector("#aZone [data-zn]")`), "le jet commun ne demande pas un seul dé");
  await p.saisir("#aNat", "13");
  await voir("#aZone");
  await ctx.etape("jet-commun-saisie");
  await p.eval(`document.querySelector("#bAtk").click()`);
  await p.attendreSel("#result .zone-res");
  const z = (await app.api("GET", url2)).etat.zone;
  const de = i => z.cibles.find(x => x.cible === rats[i].id);
  ctx.verifier(z.jet === "commun" && z.cibles.length === 3 && z.cibles.every(x => x.nat === 13) && !de(1).defense && de(0).defense?.jet.nat === 97, "jet commun ou défenses mal partis : " + JSON.stringify(z.cibles.map(x => [x.nat, x.defense?.jet.nat])));
  await p.saisir("#result .zone-communs [data-zv]", "5");
  await ctx.etape("jet-commun-resultat");
  await p.eval(`document.querySelector("#result [data-a=zAppliquer]").click()`);
  await p.attendre(`document.querySelector("#result [data-a=zFermer]")`, 5000, "le fauchage appliqué");
  await ctx.etape("jet-commun-applique");

  // vingt cibles : le choix et le résultat restent lisibles
  await app.api("POST", url2 + "/actions", { type: "ajouter", kind: "monstre", ref_id: bete.id, qte: 16, camp: "ennemi" });
  const large = await app.api("POST", "/api/bestiaire", { nom: "Marée", pv: 30, valeurs: D100.compagnie.bete, attaques: [{ nom: "Déferlante", type: "lame", bonus: 90, dm: "1d4", zone: { jet: "commun" } }] }, 201);
  await app.api("POST", url2 + "/actions", { type: "ajouter", kind: "monstre", ref_id: large.id, qte: 1, camp: "allie" });
  const maree = Object.values((await app.api("GET", url2)).etat.cbts).find(x => x.nom.startsWith("Marée"));
  await des("tous");
  await pret();
  await p.saisir("#aAtt", maree.id);
  await p.attendreSel("#aZone [data-ztous]");
  await p.eval(`document.querySelector("#aZone [data-ztous]").click()`);
  ctx.verifier(await p.eval(`document.querySelector("#aZone .zone-compte").textContent`) === "20 / 20", "vingt cibles attendues");
  await voir("#aZone");
  await ctx.etape("vingt-cibles");
  await p.eval(`document.querySelector("#bAtk").click()`);
  await p.attendre(`document.querySelectorAll("#result .zone-ligne").length===20`, 8000, "vingt lignes");
  await ctx.etape("vingt-lignes");
  ctx.verifier(await p.eval(`(()=>{const b=document.querySelector("#result [data-a=zAppliquer]")?.getBoundingClientRect();return !b||(b.height>0&&b.bottom<=innerHeight+1&&b.right<=innerWidth+1)})()`), "« Appliquer à tous » sort de l'écran");
  await depensesDeZone(ctx);
  await p.eval(`localStorage.removeItem("cof-des")`);
}

/** Les dépenses, un refus qui nomme une cible, une zone sans formule de dégâts et des clés disparues,
 * sur une variante du pack d'exemple faite ici. */
async function depensesDeZone(ctx) {
  const { app } = ctx, p = ctx.page;
  const pack = structuredClone(PACK);
  const eclat = pack.ressources.find(r => r.cle === "eclat");
  Object.assign(eclat, { max: "5", depart: "max" });
  const jet = cle => pack.jets.find(j => j.cle === cle);
  const ajout = (cle, nom) => ({ cle, nom, ressource: "eclat", cout: "1", genre: "ajouter", valeur: "100", si: "!reussi" });
  jet("attaque").depenses.push(ajout("coup", "un coup de reins"));
  jet("epreuve").depenses = [ajout("sursaut", "un sursaut")];
  const voie = pack.parcours.elements.find(e => e.nom === "Parler aux flammes");
  const salve = (nom, mode) => ({ nom, texte: "Une gerbe de flammes.", action: { genre: "sort", attaque: "melee", degats: "2d6", zone: { cibles_max: 4, jet: mode, sauvegarde: "souffle", difficulte: "12", si_reussie: "tenace" } } });
  voie.rangs[0] = salve("Gerbe", "chaque");
  voie.rangs[1] = salve("Nappe", "commun");
  await app.api("POST", "/api/univers/nouveau", { nom: "Dépenses " + ctx.largeur, pack });
  const mage = await app.api("POST", "/api/entites", { type: "pj", nom: "Ombeline", data: { statut: "actif", niveau: 6 } }, 201);
  const f = await app.api("GET", `/api/entites/${mage.id}/feuille`);
  f.champs = { ...f.champs, huile: "pleine" };
  f.ressources = { ...f.ressources, vie: { actuel: 60, max: 60 }, eclat: { actuel: 5, max: 0 } };
  f.attaques = [{ nom: "Lame", type: "melee", dm: "1d4" }];
  f.voies = [{ nom: "Parler aux flammes", ref: "lanternes-flamme", rang: 4 }];
  await app.api("PUT", `/api/entites/${mage.id}/feuille`, f);
  const bete = await app.api("POST", "/api/bestiaire", { nom: "Cendreux", pv: 80, valeurs: { "v.defense": 25 }, attaques: [{ nom: "Souffle noir", type: "melee", bonus: 40, dm: "2d6", zone: { sauvegarde: "souffle", difficulte: "40", si_reussie: "tenace" } }] }, 201);

  let url, moi, betes;
  const etat = async () => (await app.api("GET", url)).etat;
  const ouvrir = async nom => {
    const c = await app.api("POST", "/api/combats", { nom, pj: [mage.id] }, 201);
    url = `/api/combats/${c.combat.id}`;
    await app.api("POST", url + "/actions", { type: "ajouter", kind: "monstre", ref_id: bete.id, qte: 2, camp: "ennemi" });
    const l = Object.values((await etat()).cbts);
    moi = l.find(x => x.camp === "pj"); betes = l.filter(x => x.camp !== "pj");
    await ctx.aller(`/#/combat/${c.combat.id}`);
    await p.attendre(`document.querySelector("#aAtt option")`, 10000, "le combat");
    await p.eval(`document.querySelector("[data-pane=action]").click()`);
  };
  const des = async v => { await p.eval(`localStorage.setItem("cof-des",${JSON.stringify(v)});location.reload()`); await pause(700); await p.attendre(`document.querySelector("#aAtt option")`, 10000); await p.eval(`document.querySelector("[data-pane=action]").click()`); };
  const fiche = () => p.eval(`document.querySelector("[data-ouvre=fTous]").click();document.querySelector('#orderTous [data-a=fiche][data-id="${moi.id}"]').click()`);
  const capacite = async (nom, boite = "#aZone") => { await fiche(); await p.cliquerTexte("#ficheCbt [data-a=capa]", nom); await p.attendreSel(`${boite} [data-zc]`); };
  const cocher = (id, boite = "#aZone") => p.eval(`(()=>{const c=document.querySelector('${boite} [data-zc="${id}"]');if(!c.checked)c.click()})()`);
  const dansLigne = (id, sel) => `#result .zone-ligne[data-zl="${id}"] ${sel}`;
  const lancer = async () => { await p.eval(`document.querySelector("#bAtk").click()`); await p.attendreSel("#result .zone-res"); };
  const ligne = (e, id) => e.zone.cibles.find(x => x.cible === id);
  const reste = e => e.cbts[moi.id].ressources.eclat.actuel;

  // 1. une dépense sur une seule cible (un jet par cible), dés virtuels
  await ouvrir("Gerbe");
  await des("tous");
  await capacite("Gerbe");
  for (const b of betes) await cocher(b.id);
  // un 20 toucherait malgré la défense : on relance jusqu'à deux ratés
  let e;
  for (let k = 0; k < 10; k++) {
    await lancer();
    e = await etat();
    if (e.zone.cibles.every(x => x.verdict === "miss" && x.nat > 1)) break; // sur un 1, seule la relance est permise
    await app.api("POST", url + "/actions", { type: "annuler" });
    await p.attendre(`!document.querySelector("#result .zone-res")`, 5000);
    await capacite("Gerbe"); // lancée, la capacité n'est plus préparée
    for (const b of betes) await cocher(b.id);
  }
  let avant = reste(e);
  const autre = ligne(e, betes[1].id).calc;
  await ctx.etape("depense-par-cible");
  await p.cliquer(dansLigne(betes[0].id, "[data-cle=coup]"));
  await p.attendre(`!document.querySelector('${dansLigne(betes[0].id, "[data-cle=coup]")}')`, 5000, "la dépense sur la première cible");
  e = await etat();
  ctx.verifier(ligne(e, betes[0].id).touche && ligne(e, betes[0].id).sauvegarde && !ligne(e, betes[1].id).touche && ligne(e, betes[1].id).calc === autre && reste(e) === avant - 1, "dépense sur une cible : " + JSON.stringify([e.zone.cibles.map(x => [x.verdict, x.depenses]), avant, reste(e)]));
  await ctx.etape("depense-par-cible-faite");
  await p.eval(`document.querySelector("#result [data-a=skipDm]").click()`);
  await p.attendre(`!document.querySelector("#atkForm").hidden`, 5000);

  // puis sur le jet commun (autre combat : l'action d'attaque du tour est prise)
  await ouvrir("Nappe");
  await capacite("Nappe");
  for (const b of betes) await cocher(b.id);
  for (let k = 0; k < 10; k++) {
    await lancer();
    e = await etat();
    if (e.zone.cibles.every(x => x.verdict === "miss" && x.nat > 1)) break; // sur un 1, seule la relance est permise
    await app.api("POST", url + "/actions", { type: "annuler" });
    await p.attendre(`!document.querySelector("#result .zone-res")`, 5000);
    await capacite("Nappe"); // lancée, la capacité n'est plus préparée
    for (const b of betes) await cocher(b.id);
  }
  avant = reste(e);
  await ctx.etape("depense-commune");
  await p.cliquer("#result [data-a=zDep][data-cle=coup]");
  await p.attendre(`!document.querySelector("#result [data-a=zDep]")`, 5000, "la dépense sur le jet commun");
  e = await etat();
  ctx.verifier(e.zone.cibles.every(x => x.touche && x.sauvegarde) && e.zone.depenses?.length === 1 && reste(e) === avant - 1, "dépense commune : " + JSON.stringify([e.zone.cibles.map(x => x.verdict), e.zone.depenses, avant, reste(e)]));
  await ctx.etape("depense-commune-faite");

  // 2. un PJ paie sur sa propre sauvegarde : ses dégâts se recalculent
  await ouvrir("Souffle noir");
  await p.saisir("#aAtt", betes[0].id);
  await p.attendreSel("#aZone [data-zc]");
  // un 1 à l'attaque rate, un 20 peut réussir la sauvegarde : on relance alors
  for (let k = 0; k < 10; k++) {
    await cocher(moi.id);
    await lancer();
    e = await etat();
    if (ligne(e, moi.id).touche && !ligne(e, moi.id).sauvegarde.reussi) break;
    await app.api("POST", url + "/actions", { type: "annuler" });
    await p.attendre(`!document.querySelector("#result .zone-res")`, 5000);
  }
  const plein = ligne(e, moi.id).final;
  avant = reste(e);
  ctx.verifier(ligne(e, moi.id).touche && !ligne(e, moi.id).sauvegarde.reussi, "la sauvegarde devait échouer");
  await ctx.etape("depense-sauvegarde");
  await p.cliquer(dansLigne(moi.id, "[data-a=zDepSauv][data-cle=sursaut]"));
  await p.attendre(`!document.querySelector("#result [data-a=zDepSauv]")`, 5000, "la dépense sur la sauvegarde");
  e = await etat();
  const l = ligne(e, moi.id);
  ctx.verifier(l.sauvegarde.reussi && l.final === Math.floor(plein / 2) && reste(e) === avant - 1, `sauvegarde payée : ${plein} puis ${l.final}, ${avant} puis ${reste(e)}`);
  ctx.verifier(await p.eval(`document.querySelector("#result [data-zm]").value`) === String(l.final), "le montant à appliquer n'est pas recalculé");
  await ctx.etape("depense-sauvegarde-faite");

  // la même dépense sur une capacité sans jet d'attaque : la zone attend « Appliquer », dés virtuels compris
  await ouvrir("Brasier sur soi");
  for (let k = 0; k < 10; k++) {
    await capacite("Brasier", "#cpZone");
    await cocher(moi.id, "#cpZone");
    await cocher(betes[0].id, "#cpZone");
    await p.eval(`document.querySelector("#cpOk").click()`);
    await p.attendreSel("#result .zone-res");
    e = await etat();
    if (!ligne(e, moi.id).sauvegarde.reussi) break;
    await app.api("POST", url + "/actions", { type: "annuler" });
    await p.attendre(`!document.querySelector("#result .zone-res")`, 5000);
  }
  avant = reste(e);
  const pvMoi = e.cbts[moi.id].pv;
  ctx.verifier(e.zone.applique === false && !ligne(e, moi.id).sauvegarde.reussi, "la capacité avec sauvegarde devait attendre");
  // rien ne la remplace par mégarde, viser ne la cache pas, et le montant corrigé d'une autre cible reste
  const montant = dansLigne(betes[0].id, "[data-zm]");
  await p.saisir(montant, "7");
  await p.eval(`document.querySelector("#bNext").click()`);
  await p.attendre(`document.body.innerText.includes("n'est pas encore appliquée")`, 5000, "la zone en attente retient le tour suivant");
  await p.eval(`document.querySelector('[data-a=viser][data-id="${betes[0].id}"]').click()`);
  ctx.verifier((await etat()).zone?.applique === false && await p.eval(`!!document.querySelector("#result .zone-res")`), "la zone en attente a disparu");
  await p.cliquer(dansLigne(moi.id, "[data-a=zDepSauv][data-cle=sursaut]"));
  await p.attendre(`!document.querySelector("#result [data-a=zDepSauv]")`, 5000, "la dépense sur la sauvegarde de la capacité");
  ctx.verifier(await p.eval(`document.querySelector(${JSON.stringify(montant)}).value`) === "7", "la dépense d'une cible efface la saisie d'une autre");
  e = await etat();
  ctx.verifier(ligne(e, moi.id).sauvegarde.reussi && e.cbts[moi.id].pv === pvMoi && reste(e) === avant - 1, "la dépense devait précéder les dégâts");
  await ctx.etape("capacite-depense");
  await p.eval(`document.querySelector("#result [data-a=zAppliquer]").click()`);
  await p.attendre(`document.querySelector("#result [data-a=zFermer]")`, 5000, "la capacité appliquée");
  ctx.verifier((await etat()).cbts[moi.id].pv === Math.max(0, pvMoi - ligne(e, moi.id).final), "dégâts de la capacité faux");

  // 3. vrais dés : la sauvegarde se saisit avant la dépense qui fait toucher
  await ouvrir("Gerbe aux dés");
  await des("reels");
  await capacite("Gerbe");
  for (const b of betes) await cocher(b.id);
  for (const b of betes) await p.saisir(`#aZone [data-zn="${b.id}"]`, "2");
  await lancer();
  await p.attendreSel(dansLigne(betes[0].id, "[data-zd]"));
  avant = reste(await etat());
  ctx.attend(/\/actions$/, 422);
  await p.cliquer(dansLigne(betes[0].id, "[data-cle=coup]"));
  await pause(700);
  e = await etat();
  ctx.verifier(!ligne(e, betes[0].id).touche && reste(e) === avant, "une dépense sans la sauvegarde est passée");
  await p.saisir(dansLigne(betes[0].id, "[data-zd]"), "7");
  await ctx.etape("sauvegarde-avant-depense");
  await p.cliquer(dansLigne(betes[0].id, "[data-cle=coup]"));
  await p.attendre(`!document.querySelector('${dansLigne(betes[0].id, "[data-zd]")}')`, 5000, "la dépense aux vrais dés");
  e = await etat();
  ctx.verifier(ligne(e, betes[0].id).touche && ligne(e, betes[0].id).sauvegarde?.nat === 7 && !ligne(e, betes[1].id).touche && reste(e) === avant - 1, "vrais dés, sauvegarde avant dépense : " + JSON.stringify([ligne(e, betes[0].id).sauvegarde?.nat, reste(e)]));
  await ctx.etape("sauvegarde-avant-depense-faite");

  // 4. le serveur refuse en nommant une cible : sa case s'ouvre, le reste de la saisie demeure. L'écran
  // demande de lui-même ce que le serveur exige : on lui ôte ici le total commun pour provoquer le refus.
  await ouvrir("Refus");
  await capacite("Brasier", "#cpZone");
  for (const b of betes) await cocher(b.id, "#cpZone");
  for (const b of betes) await p.saisir(`#cpZone [data-zs="${b.id}"]`, "2");
  await p.eval(`document.querySelector("#cpOk").click()`);
  await p.attendreSel("#result .zone-communs [data-zv]");
  await p.eval(`document.querySelectorAll("#result .zone-communs [data-zv]").forEach((i,k)=>{i.value=String(9-k*4)})`);
  await p.eval(`(()=>{const f=window.fetch;window.fetch=(u,o)=>{const c=JSON.parse(o?.body||"{}");if(c.type==="appliquer_dm"){window.fetch=f;delete c.valeurs;o={...o,body:JSON.stringify(c)}}return f(u,o)}})()`);
  await p.eval(`document.querySelector("#result [data-a=zAppliquer]").click()`);
  await p.attendre(`document.querySelectorAll("#result .zone-ligne [data-zv]").length===2`, 5000, "la case de la cible nommée");
  ctx.verifier(await p.eval(`[...document.querySelectorAll("#result .zone-communs [data-zv]")].map(i=>i.value).join()`) === "9,5", "la saisie commune s'est perdue après le refus");
  const nommee = await p.eval(`document.querySelector("#result .zone-ligne [data-zv]").closest("[data-zl]").dataset.zl`);
  await p.eval(`document.querySelectorAll("#result .zone-ligne [data-zv]").forEach((i,k)=>{i.value=String(2+k)})`);
  await p.eval(`document.querySelector("#result .zone-ligne [data-zv]").scrollIntoView({block:"center"})`);
  await ctx.etape("refus-case-ouverte");
  await p.eval(`document.querySelector("#result [data-a=zAppliquer]").click()`);
  await p.attendre(`document.querySelector("#result [data-a=zFermer]")`, 5000, "la zone appliquée après le refus");
  e = await etat();
  ctx.verifier(ligne(e, nommee).brut < ligne(e, betes.find(b => b.id !== nommee).id).brut, "les totaux propres à la cible n'ont pas servi : " + JSON.stringify(e.zone.cibles.map(x => x.brut)));

  // 5. une zone sans formule de dégâts : un montant sur une seule cible
  await ouvrir("Sans formule");
  await des("tous");
  await capacite("Brasier", "#cpZone");
  for (const b of betes) await cocher(b.id, "#cpZone");
  await p.saisir("#cpDm", "");
  await p.eval(`document.querySelector("#cpOk").click()`);
  await p.attendreSel("#result [data-zm]");
  ctx.verifier(await p.eval(`[...document.querySelectorAll("#result [data-zm]")].map(i=>i.value).join("|")`) === "|", "deux montants vides attendus");
  const pv = (await etat()).cbts;
  await p.saisir(dansLigne(betes[0].id, "[data-zm]"), "6");
  await ctx.etape("sans-formule");
  await p.eval(`document.querySelector("#result [data-a=zAppliquer]").click()`);
  await p.attendre(`document.querySelector("#result [data-a=zFermer]")`, 5000, "le montant appliqué");
  e = await etat();
  ctx.verifier(e.cbts[betes[0].id].pv === pv[betes[0].id].pv - 6 && e.cbts[betes[1].id].pv === pv[betes[1].id].pv, "le montant à la main n'est pas allé à la seule cible saisie");
  await ctx.etape("sans-formule-appliquee");

  // 5 bis. un raté qui a un effet et une table : on peut appliquer même si personne n'est touché
  const rates = structuredClone(pack);
  rates.tables = [{ cle: "flammeches", nom: "Flammèches", des: "1d6", lignes: [{ texte: "Des étincelles, sans plus." }] }];
  for (const x of rates.jets.find(j => j.cle === "attaque").paliers) if (!x.reussite) Object.assign(x, { effets: [{ ressource: "eclat", valeur: "-1" }], table: "flammeches" });
  await app.api("POST", "/api/pack/import", rates);
  const pleine = await app.api("GET", `/api/entites/${mage.id}/feuille`);
  pleine.ressources.eclat.actuel = 5;
  await app.api("PUT", `/api/entites/${mage.id}/feuille`, pleine);
  await ouvrir("Ratés");
  await des("tous");
  for (let k = 0; k < 10; k++) {
    await capacite("Gerbe");
    for (const b of betes) await cocher(b.id);
    await lancer();
    e = await etat();
    if (e.zone.cibles.every(x => x.verdict === "miss")) break;
    await app.api("POST", url + "/actions", { type: "annuler" });
    await p.attendre(`!document.querySelector("#result .zone-res")`, 5000);
  }
  avant = reste(e);
  await ctx.etape("rates-effets");
  await p.eval(`document.querySelector("#result [data-a=zAppliquer]").click()`);
  await p.attendre(`document.querySelector("#result [data-a=zFermer]")`, 5000, "les effets des ratés appliqués");
  e = await etat();
  ctx.verifier(e.zone.cibles.every(x => x.effets_faits) && avant >= 2 && reste(e) === avant - 2, `effets des ratés : ${avant} puis ${reste(e)}`);
  await p.eval(`document.querySelector("#result .zone-ligne [data-a=table]").click()`);
  await p.attendre(`document.querySelector("#result")?.textContent.includes("Des étincelles")||document.body.innerText.includes("Des étincelles")`, 5000, "la table d'un raté");
  await ctx.etape("rates-table");

  // 6. le pack n'a plus la sauvegarde ni le mode : « (inconnu) », gardés à l'enregistrement
  const sans = structuredClone(pack);
  sans.combat.sauvegardes = sans.combat.sauvegardes.filter(s => s.cle !== "souffle");
  sans.combat.modes_degats = sans.combat.modes_degats.filter(m => m.cle !== "tenace");
  for (const el of sans.parcours.elements) for (const r of el.rangs || []) delete r.action?.zone;
  const texte = JSON.stringify(sans, (k, v) => (v === "tenace" ? "amorti" : v));
  await app.api("POST", "/api/pack/import?confirmer=1", JSON.parse(texte)); // le bestiaire perd ce dont il se sert
  await ctx.aller(`/#/bestiaire/${bete.id}`);
  await p.eval("location.reload()");
  await pause(700); // la page d'avant ne doit pas répondre à sa place
  await p.attendreSel("#b-form [data-z=sauvegarde]");
  ctx.verifier(await p.eval(`["sauvegarde","si"].map(k=>document.querySelector("#b-form [data-z="+k+"]").selectedOptions[0].textContent).join("|")`) === "souffle (inconnu)|tenace (inconnu)", "les clés disparues ne sont pas dites");
  await p.eval(`document.querySelector("#b-form [data-zone]").scrollIntoView({block:"center"})`);
  await ctx.etape("cles-inconnues");
  await p.eval(`document.querySelector("#b-form button[type=submit]").click()`);
  await pause(800);
  const z = (await app.api("GET", `/api/bestiaire/${bete.id}`)).attaques[0].zone;
  ctx.verifier(z?.sauvegarde === "souffle" && z.si_reussie === "tenace" && z.difficulte === "40", "les clés disparues sont perdues : " + JSON.stringify(z));
}

// ---------------------------------------------------------------- 8. Mes univers
async function fichier(ctx) {
  const { app } = ctx, p = ctx.page;
  const a = "Alpha" + ctx.largeur, b = "Beta" + ctx.largeur;
  await app.api("POST", "/api/univers/nouveau", { nom: a, libre: true });
  await app.api("POST", "/api/univers/nouveau", { nom: b, libre: true });
  await ctx.aller("/");
  await p.attendreSel("#fichier");
  await ctx.menu();
  await p.cliquer("#fichier");
  await p.attendre(`document.querySelector(".boite-univers, dialog[open]")?.innerText.includes(${JSON.stringify(a)})`, 8000, "la liste des univers");
  const liste = await p.eval(`document.querySelector(".boite-univers, dialog[open]").innerText`);
  ctx.verifier(liste.includes(b) && liste.includes("ouvert"), "la liste ne montre pas l'univers ouvert");
  await ctx.etape("mes-univers");

  // action sur une ligne : sur petite largeur, elle se déplie d'abord
  const action = async (nom, act) => {
    const ligne = `[...document.querySelectorAll(".uv-ligne")].find(l=>l.querySelector(".uv-nom b")?.textContent===${JSON.stringify(nom)})`;
    await p.attendre(`!!${ligne}`, 8000, "ligne de " + nom);
    await p.eval(`(()=>{const l=${ligne};const plus=l.querySelector(".uv-plus");if(plus&&plus.offsetWidth&&!l.classList.contains("deplie"))plus.click()})()`);
    await p.attendre(`(()=>{const b=${ligne}.querySelector("[data-a=${act}]");return b&&b.offsetWidth})()`, 5000, `bouton ${act} de ${nom}`);
    await p.eval(`${ligne}.querySelector("[data-a=${act}]").click()`);
  };
  await action(a, "renommer");
  await p.attendreSel("#u-nom");
  await ctx.etape("renommer-dialogue");
  await p.saisir("#u-nom", a + " renommé");
  await p.cliquer("#u-ok");
  await p.attendre(`document.querySelector(".boite-univers, dialog[open]")?.innerText.includes(${JSON.stringify(a + " renommé")})`, 8000, "la liste repeinte avec le nouveau nom");
  await ctx.etape("renomme");
  const noms = readdirSync(join(app.donnees, "univers"));
  ctx.verifier(noms.includes(a + " renommé.cofdm") && !noms.includes(a + ".cofdm"), "le fichier n'a pas changé de nom : " + noms.join(", "));
  const g = (await app.api("GET", "/api/univers/gestion")).univers;
  ctx.verifier(g.some(u => u.nom === a + " renommé") && !g.some(u => u.nom === a), "la gestion ne connaît pas le nouveau nom");

  // l'univers ouvert : l'application se recharge sous son nouveau nom
  await action(b, "renommer");
  await p.attendreSel("#u-nom");
  await p.saisir("#u-nom", b + " renommé");
  await p.cliquer("#u-ok");
  await p.attendre(`document.querySelector("#fichier")?.innerText.includes(${JSON.stringify(b + " renommé")})`, 10000, "l'univers ouvert renommé dans la barre latérale");
  await ctx.etape("ouvert-renomme");
  ctx.verifier((await app.api("GET", "/api/univers")).courant.nom === b + " renommé", "l'univers ouvert n'a pas été renommé");
}

// ---------------------------------------------------------------- monnaies : sans pack, puis celles d'un pack
async function monnaies(ctx) {
  const { app } = ctx, p = ctx.page;
  await app.api("POST", "/api/univers/nouveau", { nom: "Monnaies " + ctx.largeur, libre: true });
  await app.api("PUT", "/api/fonctionnalites", { feuilles: true, butin: true, page_joueurs: true });
  const camp = (await app.api("POST", "/api/entites", { type: "campagne", nom: "Les Brumes" }, 201)).id;
  const pjs = [];
  for (const nom of ["Aldric", "Brune", "Corin"]) pjs.push((await app.api("POST", "/api/entites", { type: "pj", nom, data: { statut: "actif", campagne: camp } }, 201)).id);
  const rencontre = async (nom, pieces) => (await app.api("POST", "/api/entites", { type: "rencontre", nom, data: { campagne: camp, butin_chiffre: { pieces, objets: [{ nom: "Torche", quantite: 2 }] } } }, 201)).id;
  const gue = await rencontre("Gué", { po: 20, pa: 4, pc: 1 }), pont = await rencontre("Pont", { po: 2, pa: 3 });
  const lePot = () => app.api("GET", `/api/campagnes/${camp}/pot`);
  const labourse = async pj => (await app.api("GET", `/api/entites/${pj}/feuille`)).bourse;
  const texteDe = sel => p.eval(`document.querySelector(${JSON.stringify(sel)})?.innerText || ""`);
  const cases = racine => p.eval(`[...document.querySelectorAll(${JSON.stringify(racine + " .pieces input[data-m]")})].map(i => i.dataset.m).join()`);
  const piece = (racine, cle) => `${racine} input[data-m="${cle}"]`;
  const confirmer = async sel => { await p.cliquer(sel); await p.cliquer(sel); };

  // --- sans pack : butin d'une rencontre, versement, pot, partage à trois avec reste
  await ctx.aller(`/#/f/${gue}/modifier`);
  await p.attendreSel(piece('[data-champ="butin_chiffre"]', "po"));
  ctx.verifier(await cases('[data-champ="butin_chiffre"]') === "po,pa,pc", "sans pack : le butin n'a pas les cases po, pa, pc");
  await p.saisir(piece('[data-champ="butin_chiffre"]', "pc"), "1");
  await ctx.etape("butin-edition");
  await p.cliquerTexte("#vue button.primary", "Enregistrer");
  await p.attendreSel("#verser");
  ctx.verifier((await p.texte()).includes("20 po, 4 pa, 1 pc, 2 × Torche"), "le butin de la rencontre n'est pas écrit « 20 po, 4 pa, 1 pc »");
  await confirmer("#verser");
  await p.attendre(`document.body.innerText.includes("versé au pot")`, 8000, "butin versé");

  await ctx.aller(`/#/f/${camp}`);
  await p.attendreSel("#pot .pot-pieces");
  ctx.verifier(await texteDe("#pot .pot-pieces") === "20 po, 4 pa, 1 pc", "pot : " + await texteDe("#pot .pot-pieces"));
  ctx.verifier(await texteDe("#pot .pieces-total") === "Total : 2041 pc", "total du pot : " + await texteDe("#pot .pieces-total"));
  await ctx.etape("pot");
  const partager = async (i, parts) => {
    await p.eval(`document.querySelector("#pot-partage").open = true`);
    await p.saisir("#pot-partage [data-pj]", pjs[i]);
    for (const [k, n] of Object.entries(parts)) await p.saisir(piece("#pot-partage", k), n);
    if (i === 0) await ctx.etape("partage-saisie-" + Object.keys(parts)[0]);
    const avant = (await lePot()).historique.length;
    await p.cliquer("#pot-partage [data-donner]");
    for (let n = 0; n < 40 && (await lePot()).historique.length === avant; n++) await pause(100);
    await p.attendre(`!document.querySelector("#pot-partage")?.open`, 8000, "le pot repeint après le partage");
    await pause(200);
  };
  for (let i = 0; i < 3; i++) await partager(i, { po: 6, pa: 1 });
  ctx.verifier(await texteDe("#pot .pot-pieces") === "2 po, 1 pa, 1 pc", "reste après le partage à trois : " + await texteDe("#pot .pot-pieces"));
  await p.eval(`document.querySelectorAll("#pot details.pot-volet").forEach(d => d.open = true)`);
  await confirmer("#pot [data-annuler]");
  await p.attendre(`document.querySelector("#pot .pot-pieces")?.innerText === "8 po, 2 pa, 1 pc"`, 8000, "le dernier partage annulé revient au pot");
  await ctx.etape("partage-annule");

  // --- la bourse d'un PJ
  await ctx.aller(`/#/f/${pjs[0]}`);
  await p.attendreSel("#p-feuille .pieces-total");
  ctx.verifier((await texteDe("#p-feuille")).includes("6 po, 1 pa") && (await texteDe("#p-feuille")).includes("Total : 610 pc"), "la bourse d'Aldric n'est pas « 6 po, 1 pa » (total 610 pc)");
  await ctx.etape("bourse");
  await p.cliquer("#fp-modifier");
  await p.attendreSel("#fp-form");
  ctx.verifier(await cases("#fp-bourse") === "po,pa,pc", "sans pack : la bourse n'a pas les cases po, pa, pc");
  await p.saisir(piece("#fp-bourse", "pc"), "7");
  await p.eval(`document.querySelector("#fp-form button[type=submit]").click()`);
  await p.attendre(`!document.querySelector("#fp-form")`, 8000, "bourse enregistrée");
  ctx.verifier((await labourse(pjs[0])).pc === 7, "les pièces de cuivre saisies ne sont pas enregistrées");

  // --- un pack avec ses monnaies, sans recharger la page
  await app.api("POST", "/api/pack/import?confirmer=1", PACK);
  await p.eval(`window.__sansRecharger = 1`);
  const va = async (hash, sel) => { await p.eval(`location.hash = ${JSON.stringify(hash)}`); await p.attendreSel(sel); };

  await va(`#/f/${camp}`, "#pot .pot-pieces");
  await p.attendre(`document.querySelector("#pot .pot-pieces")?.innerText.includes("inconnue du pack")`, 8000, "anciennes pièces signalées au pot");
  await va(`#/f/${pjs[0]}`, "#p-feuille #fp-modifier");
  // le pack range la bourse dans un onglet de la feuille
  const ongletBourse = async () => {
    await p.attendre(`!!document.querySelector('#p-feuille [data-bloc="monnaies"]')`, 8000, "le bloc de la bourse");
    await p.eval(`(()=>{const page=document.querySelector('#p-feuille [data-bloc="monnaies"]').closest(".fp-page");document.querySelectorAll("#p-feuille [data-page]")[[...page.parentNode.children].indexOf(page)]?.click()})()`);
  };
  await ongletBourse();
  await p.attendre(`document.querySelector("#p-feuille").innerText.includes("6 po (inconnue du pack)")`, 8000, "anciennes pièces signalées sur la feuille");
  await p.cliquer("#fp-modifier");
  await p.attendreSel("#fp-bourse [data-inconnue]");
  ctx.verifier(await cases("#fp-bourse") === "lune,meche,goutte", "les cases de la bourse ne sont pas celles du pack : " + await cases("#fp-bourse"));
  // les caractéristiques et les ressources du nouveau pack ont un minimum : la feuille d’avant ne les a pas
  await p.eval(`document.querySelectorAll('#fp-form [data-t="carac"], #fp-form [data-t="ressources"]').forEach(i => { i.value = 10; })`);
  await p.saisir(piece("#fp-bourse", "lune"), "2");
  await p.saisir(piece("#fp-bourse", "meche"), "3");
  await p.saisir(piece("#fp-bourse", "goutte"), "4");
  await confirmer('#fp-bourse [data-inconnue="pc"] button');
  await p.eval(`document.querySelector("#fp-bourse").scrollIntoView({ block: "center" })`);
  await ctx.etape("bourse-nouvelle-edition");
  await p.eval(`document.querySelector("#fp-form button[type=submit]").click()`);
  await p.attendre(`!document.querySelector("#fp-form")`, 8000, "bourse enregistrée");
  const b = await labourse(pjs[0]);
  ctx.verifier(b.po === 6 && b.pa === 1 && !("pc" in b) && b.lune === 2 && b.meche === 3 && b.goutte === 4, "bourse après enregistrement : " + JSON.stringify(b));
  await ongletBourse();
  const lue = await texteDe("#p-feuille");
  ctx.verifier(lue.includes("2 ln, 3 Mèche tressée, 4 gt, ") && lue.includes("Total : 328 gt"), "bourse dans les nouvelles monnaies mal écrite");
  await p.eval(`document.querySelector("#p-feuille .pieces-total").scrollIntoView({ block: "center" })`);
  await ctx.etape("bourse-nouvelle");
  // une case vidée met sa monnaie à zéro, les autres ne bougent pas
  await p.cliquer("#fp-modifier");
  await p.attendreSel("#fp-form");
  await p.saisir(piece("#fp-bourse", "goutte"), "");
  await p.eval(`document.querySelector("#fp-form button[type=submit]").click()`);
  await p.attendre(`!document.querySelector("#fp-form")`, 8000, "bourse enregistrée, une case vidée");
  const v = await labourse(pjs[0]);
  ctx.verifier(!v.goutte && v.lune === 2 && v.po === 6 && v.pa === 1, "bourse après une case vidée : " + JSON.stringify(v));

  // le butin d'une rencontre : anciennes pièces en lecture, l'une mise à zéro
  await va(`#/f/${pont}/modifier`, '[data-champ="butin_chiffre"] [data-inconnue]');
  await p.saisir(piece('[data-champ="butin_chiffre"]', "goutte"), "10");
  await confirmer('[data-champ="butin_chiffre"] [data-inconnue="pa"] button');
  await p.eval(`document.querySelector('[data-champ="butin_chiffre"]').scrollIntoView({ block: "center" })`);
  await ctx.etape("butin-anciennes");
  await p.cliquerTexte("#vue button.primary", "Enregistrer");
  await p.attendreSel("#verser");
  const butin = (await app.api("GET", `/api/entites/${pont}`)).data.butin_chiffre.pieces;
  ctx.verifier(butin.po === 2 && !("pa" in butin) && butin.goutte === 10, "butin après enregistrement : " + JSON.stringify(butin));
  await confirmer("#verser");
  await p.attendre(`document.body.innerText.includes("versé au pot")`, 8000, "second butin versé");

  // le pot : partage à trois dans la nouvelle monnaie, puis d'une ancienne
  await va(`#/f/${camp}`, "#pot-partage");
  for (let i = 0; i < 3; i++) await partager(i, { goutte: 3 });
  await partager(0, { po: 4 });
  let pot = await lePot();
  ctx.verifier(pot.pieces.goutte === 1 && pot.pieces.po === 6 && pot.pieces.pa === 2, "pot après les partages : " + JSON.stringify(pot.pieces));
  await p.eval(`document.querySelector("#pot-partage").open = true`);
  await ctx.etape("pot-nouvelles");
  await p.saisir(piece("#pot-partage", "pc"), "1");
  await confirmer("#pot-partage [data-retirer]");
  await p.attendre(`!document.querySelector("#pot .pot-pieces")?.innerText.includes(" pc")`, 8000, "ancienne monnaie retirée du pot");

  ctx.verifier(await p.eval(`window.__sansRecharger === 1`), "la page du MJ a été rechargée après le changement de pack");

  // --- page des joueurs : proposition de partage, sans trace des anciennes monnaies
  ctx.collecter();
  await ctx.aller("/joueur.html#/pot");
  await p.attendre(`${p.vu(".carte-pj")}||${p.vu(".pot-form")}`, 8000, "page des joueurs");
  if (await p.eval(p.vu(".carte-pj"))) { await p.cliquer(".carte-pj"); await p.eval(`location.hash = "#/pot"`); }
  await p.attendreSel(".pot-form .pieces input");
  ctx.verifier(await cases(".pot-form") === "lune,meche,goutte", "page des joueurs : cases " + await cases(".pot-form"));
  const page = await texteDe(".pot-joueur");
  ctx.verifier(!/inconnue|\d (po|pa|pc)\b/.test(page), "page des joueurs : une ancienne monnaie se voit : " + page);
  await p.saisir(piece(".pot-form", "goutte"), "1");
  await p.saisir(".pot-form [data-note]", "Pour la corde");
  // le pot change pendant la saisie : elle reste ; un double clic ne propose qu'une fois
  await app.api("POST", `/api/campagnes/${camp}/pot/ajouter`, { pieces: { goutte: 5 }, libelle: "Trouvé en route" });
  await p.attendre(`document.querySelector(".pot-joueur").textContent.includes("Trouvé en route")`, 8000, "le pot suit chez le joueur");
  ctx.verifier(await p.eval(`document.querySelector(${JSON.stringify(piece(".pot-form", "goutte"))}).value+"|"+document.querySelector(".pot-form [data-note]").value`) === "1|Pour la corde", "la saisie du joueur s'efface quand le pot change");
  await ctx.etape("joueur-proposition");
  await p.eval(`{const b=document.querySelector(".pot-form button[type=submit]");b.click();b.click()}`);
  await p.attendreSel(".pot-attente");
  await ctx.etape("joueur-en-attente");
  await pause(500);
  const recues = ctx.corps.filter(c => c.url.startsWith("/api/joueur/pot"));
  ctx.verifier(recues.length > 0, "aucune réponse du pot relevée sur la page des joueurs");
  for (const c of recues) ctx.verifier(!/"(po|pa|pc)"/.test(c.texte), "une ancienne monnaie part chez le joueur : " + c.url);
  pot = await lePot();
  ctx.verifier(pot.propositions.length === 1 && pot.propositions[0].pieces.goutte === 1 && pot.pieces.po === 6, "proposition : " + JSON.stringify(pot.propositions));
}

// ---------------------------------------------------------------- 12. à saisir
// Un pack importé sur des feuilles qui n'ont pas ses caractéristiques : elles s'enregistrent, ce qui
// manque est « à saisir » et ce qui en dépend « ? », jamais 0 ; le combat le dit aussi.
async function aSaisir(ctx) {
  const { app } = ctx, p = ctx.page;
  ctx.attend(/\/api\/bestiaire\/tables$/, 404);
  await app.api("POST", "/api/univers/nouveau", { nom: "À saisir " + ctx.largeur, libre: true });
  await app.api("PUT", "/api/fonctionnalites", { feuilles: true, combat: true });
  const pj = await app.api("POST", "/api/entites", { type: "pj", nom: "Orpheline", data: { statut: "actif", niveau: 2 } }, 201);
  const url = `/api/entites/${pj.id}/feuille`;
  await app.api("PUT", url, { notes: "d'avant le pack", capacites: "Sait nager." });
  await app.api("POST", "/api/pack/import", PACK);
  const monstre = await app.api("POST", "/api/bestiaire", { nom: "Brume-rôdeur", nc: 1, pv: 12, valeurs: { "v.defense": 11, "v.att_melee": 3 }, attaques: [{ nom: "Griffe", type: "melee", bonus: 3, dm: "1d6" }] }, 201);
  const vue = () => p.eval(`document.querySelector("#vue").innerText`);
  const fiche = async () => {
    await ctx.aller(`/#/f/${pj.id}`);
    await p.eval("location.reload()");
    await pause(500);
    await p.attendreSel("#fp-modifier");
  };
  const editer = async () => {
    await p.cliquer("#fp-modifier");
    await p.attendreSel("#fp-form [data-t=carac]");
  };
  const enregistrer = async () => {
    await p.eval(`document.querySelector("#fp-form button[type=submit]").click()`);
    await p.attendre(`!document.querySelector("#fp-form")`, 8000, "la feuille enregistrée");
  };

  // sans sa vie, il reste hors du combat, et l'écran dit pourquoi
  const refus = await app.api("POST", "/api/combats", { nom: "Trop tôt", pj: [pj.id] }, 201);
  ctx.verifier(refus.absents.length === 1 && refus.absents[0].includes("Orpheline") && refus.absents[0].includes("PV"), "absent sans raison : " + JSON.stringify(refus.absents));

  // la feuille : signalée, rien d'inventé
  await fiche();
  await p.attendreSel(".fp-a-saisir");
  ctx.verifier(await p.eval(`[...document.querySelectorAll("#vue .carac .fp-manque")].filter(x=>x.textContent==="à saisir").length`) === PACK.caracteristiques.length, "les caractéristiques ne sont pas toutes « à saisir »");
  ctx.verifier(await p.eval(`!!document.querySelector('.fp-res[data-manque="vie"]')&&!document.querySelector('.fp-res[data-res="vie"]')`), "la vie a une jauge alors qu'elle est à saisir");
  await ctx.etape("feuille-signalee");

  // le bouton de niveau dit ce qu'il attend
  await p.eval(`document.querySelector("#fp-niveau").click()`);
  await p.attendre(`document.body.innerText.includes("À saisir d'abord sur la feuille")`, 8000, "la montée de niveau dit ce qui manque");
  ctx.verifier(!await p.eval(`!!document.querySelector("#mn")`), "la montée s'ouvre sans les valeurs qu'elle lit");

  // l'enregistrement passe sans rien saisir, et ne range aucun chiffre
  await editer();
  ctx.verifier(await p.eval(`[...document.querySelectorAll("#fp-form [data-t=carac]")].every(i=>i.value===""&&i.placeholder==="à saisir")`), "le formulaire propose une valeur pour ce qui manque");
  await p.saisir("#fp-form [data-p=capacites]", "Sait nager et lire les marées.");
  await ctx.etape("feuille-edition");
  await enregistrer();
  let f = await app.api("GET", url);
  ctx.verifier(f.capacites === "Sait nager et lire les marées." && f.a_saisir?.length === PACK.caracteristiques.length + 1 && !Object.keys(f.carac).length, "enregistrement sans saisie : " + JSON.stringify([f.capacites, f.a_saisir, f.carac]));

  // une valeur refusée, puis effacée, ne revient pas
  ctx.attend(new RegExp(url + "$"), 422);
  await editer();
  await p.saisir('#fp-form [data-t=carac][data-k="carrure"]', "40");
  await p.eval(`document.querySelector("#fp-form").noValidate=true;document.querySelector("#fp-form button[type=submit]").click()`);
  await pause(600);
  ctx.verifier(await p.eval(`!!document.querySelector("#fp-form")`), "une caractéristique hors bornes est acceptée");
  await p.saisir('#fp-form [data-t=carac][data-k="carrure"]', "");
  await enregistrer();
  ctx.verifier(!Object.keys((await app.api("GET", url)).carac).length, "une valeur effacée est restée");

  // la vie et une attaque seules : il peut se battre
  await editer();
  await p.saisir('#fp-form [data-t=ressources][data-k="vie"]', "14");
  await p.cliquer("#fp-atk");
  await p.saisir("#fp-atks [data-k=nom]", "Gaffe");
  await p.saisir("#fp-atks [data-k=type]", "melee");
  await p.saisir("#fp-atks [data-k=dm]", "1d6");
  await enregistrer();
  f = await app.api("GET", url);
  ctx.verifier(f.a_saisir.length === PACK.caracteristiques.length && f.ressources.vie.max === 14 && f.valeurs["v.defense"] === undefined, "la vie saisie seule : " + JSON.stringify([f.a_saisir, f.ressources.vie, f.valeurs]));
  await ctx.etape("vie-saisie");

  // le combat : ce qui manque se lit « ? », et le jet qui en a besoin est refusé en le nommant
  const c = await app.api("POST", "/api/combats", { nom: "Dans la brume", pj: [pj.id] }, 201);
  ctx.verifier(c.absents.length === 0, "absent malgré sa vie : " + c.absents);
  const uc = `/api/combats/${c.combat.id}`;
  await app.api("POST", uc + "/actions", { type: "ajouter", kind: "monstre", ref_id: monstre.id, qte: 1, camp: "ennemi" });
  const etat = async () => (await app.api("GET", uc)).etat;
  const cbt = async () => Object.values((await etat()).cbts).find(x => x.camp === "pj");
  let moi = await cbt();
  const bete = Object.values((await etat()).cbts).find(x => x.camp !== "pj");
  await ctx.aller(`/#/combat/${c.combat.id}`);
  await p.eval(`localStorage.setItem("cof-des","tous");location.reload()`);
  await pause(700);
  await p.attendre(`document.querySelector("#aAtt option")`, 10000, "le combat");
  await p.eval(`document.querySelector("[data-ouvre=fTous]").click();document.querySelector('#orderTous [data-a=fiche][data-id="${moi.id}"]').click()`);
  await p.attendre(`document.querySelector("#ficheCbt .warnbox")?.textContent.includes("À saisir")`, 8000, "la fiche du combattant dit ce qui manque");
  ctx.verifier(/Défense \?|DEF \?/i.test(await p.eval(`document.querySelector("#ficheCbt .stats").textContent`)), "la défense inconnue ne se lit pas « ? » : " + await p.eval(`document.querySelector("#ficheCbt .stats").textContent`));
  await ctx.etape("combattant-signale");
  // « Modifier » sans rien donner : ce qui manque manque toujours
  await p.eval(`document.querySelector("#ficheCbt [data-a=edit]").click()`);
  await p.attendre(`document.querySelector('#dlgForm [data-valeur="v.defense"]')?.placeholder==="à saisir"`, 8000, "« Modifier » dit ce qui manque");
  await ctx.etape("combattant-modifier");
  await p.eval(`document.querySelector('#dlgForm button[value=ok]').click()`);
  await pause(500);
  ctx.verifier((await cbt()).inconnues.includes("v.defense"), "« Modifier » a donné 0 à ce qui manque");
  // l'attaque du monstre
  ctx.attend(new RegExp(uc + "/actions$"), 422);
  await p.eval(`document.querySelector("[data-pane=action]").click()`);
  await p.saisir("#aAtt", bete.id);
  await p.saisir("#aTgt", moi.id);
  await p.attendre(`document.querySelector("#vs").textContent.includes("?")`, 5000, "la cible montre « ? »");
  await p.eval(`document.querySelector("#bAtk").click()`);
  await p.attendre(`document.body.innerText.includes("manque à Orpheline")`, 8000, "le jet refusé nomme ce qui manque");
  await ctx.etape("jet-refuse");
  ctx.verifier(!(await etat()).resultat, "une attaque contre une défense inconnue a un résultat");

  // le MJ complète la feuille : le combat suit
  await fiche();
  await editer();
  for (const x of PACK.caracteristiques) await p.saisir(`#fp-form [data-t=carac][data-k="${x.cle}"]`, "12");
  await enregistrer();
  ctx.verifier(!await p.eval(`!!document.querySelector(".fp-manque, .fp-a-saisir")`), "la feuille complète signale encore : " + await vue());
  await ctx.etape("feuille-complete");
  moi = await cbt();
  ctx.verifier(!moi.a_saisir && !moi.inconnues && moi.valeurs["v.defense"] === 11 && moi.attaques.length === 1, "le combat n'a pas suivi la feuille : " + JSON.stringify(moi));
  await ctx.aller(`/#/combat/${c.combat.id}`);
  await p.attendre(`document.querySelector("#aAtt option")`, 10000, "le combat");
  await p.eval(`document.querySelector("[data-pane=action]").click()`);
  await p.saisir("#aAtt", bete.id);
  await p.saisir("#aTgt", moi.id);
  await p.eval(`document.querySelector("#bAtk").click()`);
  await p.attendre(`document.querySelector("#result").textContent.trim()`, 8000, "l'attaque se joue");
  await ctx.etape("combat-complet");
}

const PARCOURS = { libre, lanternes, "pack-faux": packFaux, joueurs, afficheur, "d100-enquete": d100("veilleurs"), "d100-mercenaires": d100("compagnie"), degats, zone, fichier, monnaies, "a-saisir": aSaisir, "des-pack": desPack, coups, "pack-ia": packIA, equipement, controle, "a-la-main": aLaMain };

// ---------------------------------------------------------------- 14. un pack en plusieurs fichiers, et « Copier pour l'IA »
async function packIA(ctx) {
  const { app } = ctx, p = ctx.page;
  // les deux premiers extraits du guide : un pack complet et ses créatures
  const [regles, creatures] = [...readFileSync(join(RACINE, "exemples", "GUIDE-IA.md"), "utf8").matchAll(/```json\n([\s\S]*?)\n```/g)].map(m => JSON.parse(m[1]));
  const dossier = mkdtempSync(join(tmpdir(), "cofdm-ia-"));
  const ecrire = (nom, x) => { const f = join(dossier, nom); writeFileSync(f, typeof x === "string" ? x : JSON.stringify(x)); return f; };
  const faux = structuredClone(regles);
  faux.derivees[0].formule = "8 + carac.doigt"; faux.jets[0].seuil = "defence"; faux.caracteristiques[1].nom = "";
  faux.champs.push(...Array.from({ length: 40 }, (_, i) => ({ cle: "c" + i, nom: "Champ au nom interminable ".repeat(3) + i, genre: "genre_qui_n_existe_pas_" + i })));
  const creaturesFausses = structuredClone(creatures);
  creaturesFausses.monstres[0].attaques[0].type = "griffe";
  const texteCopie = () => p.eval(`window.__copie||""`);
  try {
    await app.api("POST", "/api/univers/nouveau", { nom: "Verre " + ctx.largeur, libre: true });
    await p.send("Page.addScriptToEvaluateOnNewDocument", { source: `Object.defineProperty(navigator,"clipboard",{configurable:true,value:{writeText:async t=>{if(window.__refus)throw new Error("non");window.__copie=t}}})` });
    // à la création d'un univers
    ctx.attend(/\/api\/univers\/nouveau$/, 422);
    ctx.attend(/\/api\/pack\/import/, 422);
    await ctx.aller("/");
    await p.eval("location.reload()");
    await p.attendreSel("#fichier");
    await ctx.menu();
    await p.cliquer("#fichier");
    await p.cliquerTexte("button", "Nouvel univers");
    await p.attendreSel("#u-nom");
    await p.saisir("#u-nom", "Verriers " + ctx.largeur);
    await p.eval(`(()=>{const r=document.querySelector("[name=u-sys][value=pack]");r.checked=true;r.dispatchEvent(new Event("change",{bubbles:true}))})()`);
    await p.joindre("#u-pack", [ecrire("regles.json", faux), ecrire("creatures.json", creaturesFausses)]);
    await p.cliquer("#u-creer");
    await p.attendreSel("#u-err [data-ia]");
    const dit = await p.eval(`document.querySelector("#u-err").textContent`);
    ctx.verifier(/Pack refusé : 44 erreurs/.test(dit) && /Aucun univers n'a été créé/.test(dit), "refus mal dit : " + dit.slice(0, 200));
    await ctx.etape("creation-refusee");
    await p.eval(`document.querySelector("#u-err details").open=true`);
    await ctx.etape("creation-erreurs");
    await p.cliquer("#u-err [data-ia]");
    await p.attendre("window.__copie", 4000, "le texte copié");
    const copie = await texteCopie();
    ctx.verifier(["Les 44 erreurs", "Fichier regles.json", "carac.doigt", "carac.doigte", "defence", "Fichier creatures.json", "griffe", "N'invente rien"].every(x => copie.includes(x)), "texte pour l'IA incomplet : " + copie.slice(0, 500));
    // sans presse-papiers : le texte s'affiche, prêt à copier
    await p.eval(`window.__refus=true;document.execCommand=()=>false`);
    await p.cliquer("#u-err [data-ia]");
    await p.attendre(`document.querySelector("#u-err textarea")?.value.includes("carac.doigt")`, 4000, "le texte à copier à la main");
    await ctx.etape("copie-a-la-main");
    // corrigé : l'univers se crée avec son pack et ses créatures
    await p.joindre("#u-pack", [ecrire("regles.json", regles), ecrire("creatures.json", creatures)]);
    await p.cliquer("#u-creer");
    await p.attendre(`!document.querySelector("#u-nom")&&document.querySelector("#fichier")`, 10000, "l'univers créé");
    ctx.verifier((await app.api("GET", "/api/pack")).pack?.cle === "verriers", "le pack n'est pas dans le nouvel univers");
    ctx.verifier((await app.api("GET", "/api/bestiaire")).length === 1, "la créature n'est pas au bestiaire");
    // dans les Paramètres
    await ctx.aller("/#/parametres/biblio");
    await p.attendreSel("#bib-pack");
    ctx.verifier(await p.eval(`fetch(document.querySelector("a[download='GUIDE-IA.md']").href).then(r=>r.text()).then(t=>t.startsWith("# Écrire les fichiers d'un jeu"))`), "le guide ne se télécharge pas");
    await p.joindre("#bib-pack-f", [ecrire("regles.json", faux), ecrire("creatures.json", creaturesFausses)]);
    await p.attendreSel("#bib-msg [data-ia]");
    await p.eval(`document.querySelector("#bib-msg").scrollIntoView({block:"center"})`);
    await ctx.etape("import-refuse");
    await p.joindre("#bib-pack-f", [ecrire("regles.json", regles), ecrire("creatures.json", creatures)]);
    await p.attendreSel(".boite-jeu [data-oui]");
    await ctx.etape("apercu");
    await p.cliquer(".boite-jeu [data-oui]");
    await p.attendre(`/Import terminé/.test(document.querySelector("#bib-msg")?.textContent)`, 8000, "l'import réussi");
    const bilan = await p.eval(`document.querySelector("#bib-msg").textContent`);
    ctx.verifier(/Bestiaire : 0 ajouté, 0 mis à jour, 1 identique/.test(bilan), "bilan des créatures : " + bilan);
    await p.eval(`document.querySelector("#bib-msg").scrollIntoView({block:"center"})`);
    await ctx.etape("import-reussi");
    // un JSON coupé : une seule erreur, qui le dit
    await p.joindre("#bib-pack-f", [ecrire("coupe.json", JSON.stringify(regles).slice(0, 900))]);
    await p.attendre(`/coupé/.test(document.querySelector("#bib-msg")?.textContent)`, 8000, "le fichier coupé");
    await ctx.etape("fichier-coupe");
    await troisSortes(ctx, ecrire);
  } finally { rmSync(dossier, { recursive: true, force: true }); }
}

/** Règles, bestiaire et extra d'un jeu : aperçu, choix sur ce qui a été modifié, jeu installé, retrait. */
async function troisSortes(ctx, ecrire) {
  const { app } = ctx, p = ctx.page;
  const tete = { format: "cof-dm-pack", version: 1, cle: "digues", titre: "Digues" };
  const regles = { ...tete, partie: "regles",
    caracteristiques: [{ cle: "aplomb", nom: "Aplomb" }],
    ressources: [{ cle: "seve", nom: "Sève", role: "vie", max_saisi: true }],
    derivees: [{ cle: "parade", nom: "Parade", formule: "7 + carac.aplomb" }],
    jets: [{ cle: "assaut", des: [{ nombre: "1", faces: "12" }], modificateur: "bonus", seuil: "defense",
      paliers: [{ cle: "net", si: "reussi", reussite: true, rang: 1 }, { cle: "nul", si: "true", reussite: false, rang: 0 }] }],
    attaques: [{ cle: "perche", nom: "Perche", jet: "assaut", bonus: "carac.aplomb", contre: "cible.v.parade" }],
    combat: { initiative: "carac.aplomb", types_degats: [{ cle: "eau", nom: "Eau" }] },
    parcours: { types: [{ cle: "guilde", nom: "Guilde" }], elements: [{ type: "guilde", ref: "g-vanne", nom: "Vannier" }] } };
  const suite = { ...tete, partie: "elements", parcours: { elements: [{ type: "guilde", ref: "g-pompe", nom: "Pompier" }] } };
  const extra = { ...tete, partie: "extra", revision: "2", extra: { cle: "hautes_eaux", nom: "Hautes eaux" },
    parcours: { elements: [{ type: "guilde", ref: "x-ecluse", nom: "Éclusier" }] } };
  const bete = (nom, pv, plus) => ({ nom, ref: "c-" + pv, pv, ...plus });
  const bestiaire = { ...tete, partie: "bestiaire", revision: "4", monstres: [
    bete("Loutre grise à la très longue queue rayée des marais du levant", 9, { valeurs: { "v.parade": 8 }, attaques: [{ nom: "Dents", type: "perche", bonus: 2, dm: "1d4", type_degats: "eau" }] }),
    ...Array.from({ length: 7 }, (_, i) => bete("Héron " + (i + 1), 20 + i))] };
  const fichiers = () => [ecrire("regles.json", regles), ecrire("suite.json", suite), ecrire("hautes-eaux.json", extra), ecrire("betes.json", bestiaire)];
  const attendreImport = () => p.attendre(`/Import terminé/.test(document.querySelector("#bib-msg")?.textContent)`, 8000, "l'import terminé");
  const voir = sel => p.eval(`document.querySelector(${JSON.stringify(sel)}).scrollIntoView({block:"start"})`);
  const texte = sel => p.eval(`document.querySelector(${JSON.stringify(sel)}).textContent`);

  await app.api("POST", "/api/univers/nouveau", { nom: "Digues " + ctx.largeur, libre: true });
  await app.api("PUT", "/api/fonctionnalites", { feuilles: true });
  await ctx.aller("/#/parametres/biblio");
  await p.eval("location.reload()");
  await p.attendreSel("#bib-pack");
  await ctx.etape("jeu-vide");
  // l'essai n'écrit rien ; Échap renonce
  await p.joindre("#bib-pack-f", fichiers());
  await p.attendreSel(".boite-jeu [data-oui]");
  const vu = await texte(".boite-jeu");
  ctx.verifier(["Règles : 2 éléments", "(en 2 morceaux)", "Extra « Hautes eaux » : 1 élément", "Bestiaire : 8 monstres"].every(x => vu.includes(x)), "aperçu incomplet : " + vu);
  await ctx.etape("apercu-trois-sortes");
  await p.eval(`document.querySelector(".boite-jeu [data-non]").dispatchEvent(new KeyboardEvent("keydown",{key:"Escape",bubbles:true}))`);
  await p.attendre(`!document.querySelector(".boite-jeu")`, 4000, "l'aperçu fermé");
  ctx.verifier((await app.api("GET", "/api/bestiaire")).length === 0, "un import annulé a écrit");
  await p.joindre("#bib-pack-f", fichiers());
  await p.attendreSel(".boite-jeu [data-oui]");
  await p.cliquer(".boite-jeu [data-oui]");
  await attendreImport();
  ctx.verifier(await p.eval(`!!document.querySelector("#bib-msg a[href*='/api/pack/export/regles']")`), "pas de fichier unique des règles");
  await voir("#bib-msg");
  await ctx.etape("importes");
  await voir(".jeu-fichiers");
  await ctx.etape("jeu-installe");

  // ce que le MJ a modifié : gardé, sauf choix ligne par ligne ou en bloc
  const monstres = await app.api("GET", "/api/bestiaire");
  for (const m of monstres.filter(m => m.nom.startsWith("Héron"))) await app.api("PUT", `/api/bestiaire/${m.id}`, { ...m, pv: m.pv + 100 });
  await p.joindre("#bib-pack-f", fichiers());
  await p.attendreSel(".boite-jeu .jeu-gardes");
  await p.eval(`document.querySelector(".jeu-unparun").closest("details").open=true;document.querySelector(".jeu-unparun input").click()`);
  ctx.verifier(/1 sur 7/.test(await texte(".boite-jeu [data-pris]")), "le choix d'une ligne n'est pas dit");
  await p.eval(`document.querySelector(".jeu-gardes").scrollIntoView({block:"start"})`);
  await ctx.etape("modifies");
  await p.cliquer(".boite-jeu [data-oui]");
  await attendreImport();
  const apres = await app.api("GET", "/api/bestiaire");
  ctx.verifier(apres.filter(m => m.pv >= 100).length === 6, "une seule créature devait reprendre la version du fichier");

  // des règles qui n'ont plus ce dont le bestiaire se sert : dit, et à confirmer
  regles.combat.types_degats = [{ cle: "sel", nom: "Sel" }];
  await p.joindre("#bib-pack-f", [ecrire("regles.json", regles), ecrire("suite.json", suite)]);
  await p.attendreSel(".boite-jeu .jeu-casse");
  ctx.verifier(/Loutre/.test(await texte(".boite-jeu .jeu-casse")) && /Importer quand même/.test(await texte(".boite-jeu [data-oui]")), "ce qui casserait n'est pas dit");
  await ctx.etape("casse");
  await p.cliquer(".boite-jeu [data-oui]");
  await attendreImport();
  await p.attendre(`/Avant d'exporter/.test(document.querySelector(".jeu-fichiers")?.textContent)`, 8000, "le bestiaire hors des règles");
  await p.eval(`document.querySelector(".jeu-fichiers details").open=true`);
  await voir(".jeu-fichiers");
  await ctx.etape("hors-regles");

  // un extra dont un PJ se sert ne se retire pas
  const pj = await app.api("POST", "/api/entites", { type: "pj", nom: "Sève-Vive", data: { statut: "actif", niveau: 1 } }, 201);
  await app.api("PUT", `/api/entites/${pj.id}/feuille`, { voies: [{ nom: "Éclusier", ref: "x-ecluse", rang: 1 }] });
  ctx.attend(/\/api\/pack\/extras\//, 409);
  const retirer = () => p.eval(`(()=>{const b=document.querySelector("[data-extra] [data-retirer]");b.click();b.click()})()`);
  await retirer();
  await p.attendre(`/Sève-Vive/.test(document.querySelector("[data-extra] [data-refus]")?.textContent)`, 8000, "le refus qui nomme le PJ");
  await voir("[data-extra]");
  await ctx.etape("extra-utilise");
  await app.api("PUT", `/api/entites/${pj.id}/feuille`, { voies: [] });
  await retirer();
  await p.attendre(`!document.querySelector("[data-extra]")`, 8000, "l'extra retiré");

  // la bibliothèque exportée et une ancienne liste de monstres passent par le même bouton
  const biblio = await app.api("GET", "/api/bibliotheque");
  for (const [nom, contenu] of [["biblio.json", biblio], ["anciens.json", [{ nom: "Butor", pv: 3, valeurs: {} }]]]) {
    await p.joindre("#bib-pack-f", [ecrire(nom, contenu)]);
    await p.attendreSel(".boite-jeu [data-oui]");
    await p.cliquer(".boite-jeu [data-oui]");
    await p.attendre(`!document.querySelector(".boite-jeu")`, 4000, "l'aperçu fermé");
    await attendreImport();
  }
  ctx.verifier((await app.api("GET", "/api/bestiaire")).some(m => m.nom === "Butor"), "l'ancienne liste de monstres n'est pas entrée");
  // la reprise d'un autre univers, d'un autre jeu : à confirmer
  ctx.attend(/\/api\/univers\/bibliotheque$/, 409);
  await p.eval(`(()=>{const s=document.querySelector("#bib-source");s.value=[...s.options].find(o=>o.textContent==="Verriers ${ctx.largeur}").value;document.querySelector("#bib-reprendre").click()})()`);
  await p.attendreSel(".voile [data-oui]");
  await ctx.etape("reprise-a-confirmer");
  await p.cliquer(".voile [data-oui]");
  await p.attendre(`/Import terminé/.test(document.querySelector("#bib-reprise")?.textContent)`, 8000, "la reprise");
  await voir("#bib-reprise");
  await ctx.etape("reprise");

  // un auditeur lit, sans bouton d'écriture
  await p.eval(`window.cofAcces={...(window.cofAcces||{}),lecture_seule:true};location.hash="#/parametres"`);
  await p.attendre(`!document.querySelector("#bib-pack")`, 4000, "l'écran quitté");
  await p.eval(`location.hash="#/parametres/biblio"`);
  await p.attendreSel(".jeu-fichiers");
  ctx.verifier(await p.eval(`!document.querySelector("#bib-pack,#bib-vider,[data-retirer],#bib-reprendre")`), "un auditeur voit des boutons d'écriture");
  await ctx.etape("auditeur");
}

// ---------------------------------------------------------------- 12. dés, tests, tables et réserves du pack
async function desPack(ctx) {
  const { app } = ctx, p = ctx.page;
  const brumes = JSON.parse(readFileSync(join(RACINE, "internal", "pack", "testdata", "brumes.json"), "utf8"));
  brumes.attaques.push({ cle: "elan", nom: "Élan", jet: "epreuve", bonus: "1" });
  await app.api("POST", "/api/univers/nouveau", { nom: "Dés du pack " + ctx.largeur, pack: brumes });
  await app.api("PUT", "/api/fonctionnalites", { feuilles: true, page_joueurs: true, des: true, combat: true });
  await app.api("POST", "/api/acces/joueurs", { active: true });
  await app.api("PUT", "/api/joueurs/edition", { active: true });
  const pj = await app.api("POST", "/api/entites", { type: "pj", nom: "Ael", data: { statut: "actif", niveau: 1 } }, 201);
  await app.api("PUT", `/api/entites/${pj.id}/feuille`, { carac: { vigueur: 10, agilite: 10, acuite: 5, volonte: 10 },
    ressources: { vie: { actuel: 14, max: 20 }, veine: { actuel: 2, max: 5 }, sang_froid: { actuel: 20, max: 40 } }, competences_libres: [{ nom: "Pêche", valeur: 5 }],
    attaques: [{ nom: "Lame de brume", type: "elan", dm: "1d6", mod: 0 }] });
  // l'arme désigne sa propre table, sur la feuille
  await ctx.aller(`/#/f/${pj.id}`);
  await p.cliquer("#fp-modifier");
  await p.attendreSel("#fp-form");
  await p.attendre(`document.querySelector("#fp-form [data-dg-tables]")`, 8000, "les tables d'une arme");
  await p.eval(`(()=>{const d=document.querySelector("#fp-form [data-dg-tables]");d.open=true;const s=d.querySelector("[data-dg-table=eclat]");s.value="eclats";d.scrollIntoView({block:"center"})})()`);
  await ctx.etape("feuille-tables");
  await p.eval(`document.querySelector("#fp-form button[type=submit]").click()`);
  await p.attendre(`!document.querySelector("#fp-form")`, 8000, "la feuille enregistrée");
  const arme = (await app.api("GET", `/api/entites/${pj.id}/feuille`)).attaques[0];
  ctx.verifier(arme.tables?.eclat === "eclats", "la table de l'arme n'est pas enregistrée : " + JSON.stringify(arme));

  // un pack déjà rangé qu'il faudrait corriger : le MJ est averti (réponse de l'API complétée ici)
  const { identifier } = await p.send("Page.addScriptToEvaluateOnNewDocument", { source: `const f0=window.fetch;window.fetch=async(u,o)=>{const r=await f0(u,o);if(!String(u).endsWith("/api/pack"))return r;const d=await r.json();d.avertissements=["jets.0.modificateur : « difficulte » n'est pas fourni ici."];return new Response(JSON.stringify(d),{status:200,headers:{"Content-Type":"application/json"}})}` });
  await ctx.aller("/#/");
  await p.eval("location.reload()");
  await p.attendreSel(".pack-avertis");
  await ctx.etape("pack-averti");
  await p.send("Page.removeScriptToEvaluateOnNewDocument", { identifier });

  const choisir = (sel, v) => p.eval(`(()=>{const s=document.querySelector(${JSON.stringify(sel)});if(![...s.options].some(o=>o.value===${JSON.stringify(v)}))throw new Error("choix absent : ${v}");s.value=${JSON.stringify(v)};s.dispatchEvent(new Event("input",{bubbles:true}));s.dispatchEvent(new Event("change",{bubbles:true}))})()`);
  const toucher = (sel, n) => p.eval(`for(let i=0;i<${n};i++)document.querySelector(${JSON.stringify(sel)}).click()`);

  // combat, vrais dés : les faces se touchent ; un test à choix ; une table ; les réserves
  const cid = (await app.api("POST", "/api/combats", { nom: "Dés", pj: [pj.id] }, 201)).combat.id;
  await app.api("POST", `/api/combats/${cid}/actions`, { type: "ajouter", camp: "ennemi", qte: 1, fiche: { nom: "Ombre", pv: 12, valeurs: { "v.defense": 11 } } });
  await ctx.aller(`/#/combat/${cid}`);
  await p.attendreSel("#bNext");
  const des = v => p.eval(`(()=>{const r=document.querySelector("#optDes input[value=${v}]");r.checked=true;r.dispatchEvent(new Event("change",{bubbles:true}))})()`);
  await des("reels"); // le réglage est gardé d'une largeur à l'autre
  await p.attendre(`document.querySelectorAll("#reserves .reserve").length===2`, 8000, "les réserves au combat");
  await p.eval(`document.querySelector("#reserves [data-reserve=presages][data-ecart='1']").click()`);
  await p.attendre(`document.querySelector("#reserves").innerText.includes("1 / 10")`, 8000, "la réserve à 1");
  // une attaque aux dés du pack : un dé à écho et son dé relancé, puis le dé de brume
  if (ctx.largeur < 500) await p.eval(`document.querySelector("#paneSeg [data-pane=action]").click()`);
  await p.attendreSel("#natWrap [data-faces]");
  await toucher("#natWrap [data-groupe='0'][data-face='6']", 1);
  await toucher("#natWrap [data-groupe='0'][data-face='3']", 1);
  await toucher("#natWrap [data-groupe='1'][data-face='1']", 1);
  await ctx.etape("combat-attaque-faces");
  await p.eval(`document.querySelector("#bAtk").click()`);
  await p.attendre(`document.querySelector("#result .verdict")?.textContent.includes("Éclat")`, 8000, "l'attaque jugée sur ses symboles");
  await p.saisir("#rDes", "3");
  await ctx.etape("combat-attaque-resultat");
  await p.eval(`document.querySelector("#result [data-a=applyDes]").click()`);
  await p.attendre(`document.querySelector("#reserves").innerText.includes("2 / 10")`, 8000, "la réserve gagnée par l'écho");
  ctx.verifier(await p.eval(`!!document.querySelector("#result [data-a=table]")`), "la table du verdict n'est pas proposée");
  await ctx.etape("combat-attaque-appliquee");
  const test = async () => { await p.cliquer("#vue [data-ouvre=fMenu]"); await p.cliquer("#vue .menu-combat [data-ouvre=fTest]"); await p.attendreSel("#tForm select"); };
  await test();
  await p.eval(`(()=>{const s=document.querySelector("#tWho");s.value=[...s.options].find(o=>o.text.includes("Ael")).value;s.dispatchEvent(new Event("change",{bubbles:true}))})()`);
  await choisir("#tp-comp", "guet");
  await p.attendreSel("#tNatWrap [data-faces]");
  await ctx.etape("combat-test-faces");
  await p.cliquer("#bTest");
  await p.attendre(`document.body.innerText.includes("Touchez la face de chaque dé")`, 5000, "dés réels : la saisie est demandée");
  await toucher("#tNatWrap [data-groupe='0'][data-face='3']", 1);
  ctx.verifier(await p.eval(`document.querySelectorAll("#tNatWrap .sorti").length===1`), "la face touchée ne s'affiche pas");
  await ctx.etape("combat-face-touchee");
  await des("tous");
  await p.cliquer("#bTest");
  await p.attendreSel("#tRes .result .de-face");
  await ctx.etape("combat-test-resultat");
  await choisir("#tp-test", "souffle");
  await choisir("#tp-comp", "Pêche");
  await p.cliquer("#bTest");
  await p.attendreSel("#tRes [data-choix-des] [data-garder]");
  await p.cliquer("#tRes [data-garder='0']");
  await ctx.etape("combat-choix");
  await p.cliquer("#tRes [data-a=garder]");
  await p.attendre(`!document.querySelector("#tRes [data-garder]")&&document.querySelector("#tRes .verdict")`, 8000, "le test jugé après le choix");
  await ctx.etape("combat-choisi");
  await p.eval(`document.querySelectorAll(".fen:not([hidden]) .fen-tete [data-fermer]").forEach(b=>b.click())`);
  await p.cliquer("#vue [data-ouvre=fMenu]");
  await p.cliquer("#vue .menu-combat [data-ouvre=fTable]");
  await choisir("#bTable", "eclats");
  await p.eval(`(()=>{const s=document.querySelector("#bTableQui");s.value=[...s.options].find(o=>o.text.includes("Ombre")).value})()`);
  await p.saisir("#bTableNat", "6");
  await ctx.etape("combat-table");
  await p.cliquer("#bTirer");
  await p.attendre(`document.querySelector("#tirage").innerText.includes("Le coup porte deux fois")`, 8000, "la ligne tirée");
  await ctx.etape("combat-tirage");
  await p.cliquer("#tirage [data-a=tableAppliquer]");
  await p.attendre(`document.querySelector("#tirage").innerText.includes("Appliqué")`, 8000, "la table appliquée");
  await app.api("POST", `/api/combats/${cid}/actions`, { type: "terminer" });

  // panneau du MJ : un test demandé au joueur, difficulté gardée ; une table cachée
  await ctx.aller("/#/");
  await p.cliquer("#des-bouton");
  await p.attendreSel("#mjt-comp");
  await p.attendre(`document.querySelector("#mjt-comp").innerText.includes("Pêche")`, 8000, "les compétences du PJ");
  await choisir("#mjt-comp", "guet");
  await p.eval(`document.querySelector("[data-public]").click()`);
  await ctx.etape("mj-panneau");
  await p.cliquer("[data-lancer]");
  await p.attendreSel(".des-liste .jet .de-face");
  await ctx.etape("mj-test");
  await p.cliquer("[data-demander]");
  await p.attendre(`document.querySelector("[data-attendus]").innerText.includes("attend Ael")`, 8000, "la demande en attente");
  await choisir("[data-choix-table]", "bruits");
  await p.eval(`document.querySelector(".des-form [name=cache]").checked=true`);
  await p.cliquer("[data-tirer]");
  await p.attendreSel(".des-liste .jet-table");
  await ctx.etape("mj-table");
  const bruits = (await app.api("GET", "/api/des")).jets.at(-1).table.texte;

  // la page du joueur : la demande, un test aux vrais dés
  ctx.collecter();
  await ctx.aller("/joueur.html#/des");
  await p.attendre(`${p.vu(".carte-pj")}||${p.vu("#pj-changer")}`, 8000, "le choix du personnage");
  if (await p.eval(p.vu(".carte-pj"))) { await p.cliquer(".carte-pj"); await p.cliquer("[data-nav=des]"); }
  await p.attendreSel("#jt-comp");
  await p.attendreSel("[data-demande]");
  ctx.verifier(await p.eval(`document.querySelector(".reserves").innerText.includes("Présages")&&!document.body.innerText.includes("Menace")`), "réserves du joueur : la visible, et elle seule");
  await ctx.etape("joueur-demande");
  await p.cliquer("[data-demande]");
  await p.attendreSel("#resultat-test .result");
  await p.attendre(`!document.querySelector("[data-demande]")`, 8000, "la demande remplie disparaît");
  await ctx.etape("joueur-lance");
  await choisir("#jt-comp", "guet");
  await p.cliquer("#vrais-des");
  await p.attendreSel("#vrais [data-face]");
  await toucher("#vrais [data-groupe='0'][data-face='3']", 1);
  await ctx.etape("joueur-vrais-des");
  const html = await p.eval("document.documentElement.outerHTML");
  for (const x of ["Menace", bruits]) ctx.verifier(!html.includes(x), `« ${x} » est dans la page du joueur`);
  for (const c of ctx.corps.filter(c => c.url.startsWith("/api/joueur/"))) for (const x of ["Menace", '"prive"', bruits, "symb."]) ctx.verifier(!c.texte.includes(x), `« ${x} » est dans la réponse ${c.url}`);

  // l'afficheur : les jets publics et la réserve visible
  await ctx.aller("/afficheur.html");
  await p.attendre(`document.querySelectorAll("#jets .de-face").length>0`, 10000, "les dés dessinés sur l'afficheur");
  await p.attendre(`document.querySelector("#reserves").innerText.includes("Présages")`, 8000, "la réserve visible");
  const aff = await p.texte();
  for (const x of ["Menace", bruits, "Appliquer", "Pour vous"]) ctx.verifier(!aff.includes(x), `« ${x} » est sur l'afficheur`);
  await ctx.etape("afficheur");
  const c2 = (await app.api("POST", "/api/combats", { nom: "Gué", pj: [pj.id] }, 201)).combat.id;
  await app.api("POST", `/api/combats/${c2}/actions`, { type: "ajouter", camp: "ennemi", qte: 7, fiche: { nom: "Ombre", pv: 12, valeurs: { "v.defense": 11 } } });
  await p.attendreSel(".aff-combat", 10000);
  await ctx.etape("afficheur-combat");
}

// ---------------------------------------------------------------- 13. ce qu'un pack ajoute autour d'un coup
/** « Brumes », avec valeurs d'arme lues, dés en plus, dés de l'arme relancés, jauges d'une créature, encaissement, issues par palier, initiative lancée, repos et niveau à plusieurs dés. */
function packCoups() {
  const b = JSON.parse(readFileSync(join(RACINE, "internal", "pack", "testdata", "brumes.json"), "utf8"));
  const issue = (cle, nom, si, reussite, rang) => ({ cle, nom, si, reussite, rang });
  b.jets.push({ cle: "eveil", nom: "Éveil", des: [{ nombre: "1", faces: "20" }], modificateur: "bonus" },
    { cle: "tenir", nom: "Tenir", des: [{ nombre: "1", faces: "20" }], modificateur: "valeur + divers", seuil: "12", sens: "au_moins",
      paliers: [issue("tenu", "Tenu", "reussi", true, 1), issue("cede", "Cède", "true", false, 0)] },
    { cle: "plonge", nom: "Plonge", des: [{ nombre: "1", faces: "20" }], seuil: "difficulte", sens: "au_moins",
      paliers: [issue("parfait", "Parfait", "marge >= 5", true, 2), issue("passe", "Passé", "reussi", true, 1), issue("noye", "Noyé", "true", false, 0)] });
  b.jets.find(j => j.cle === "attaque").paliers.find(y => y.cle === "critique").degats = { facteur: 1, sur: "max", plus: "1d6!", relance: { fois: 1, parts: true } };
  Object.assign(b.attaques[0], { encaissement: { nom: "Tenir bon", jet: "tenir", valeur: "0", facultatif: true, si: "degats > 0", degats: "encaisse.reussi ? div(degats, 2) : degats", echec: { etat: "sonne", duree: 1 } },
    effets: [{ qui: "cible", ressource: "sang_froid", valeur: "-1", si: "subis > 0" }] });
  Object.assign(b.combat, { initiative_jet: { jet: "eveil" }, reduction: "max(0, degats - max(0, cible.champ.resistance - arme.percement))",
    types_degats: [{ cle: "sel", nom: "Sel" }], modes_degats: [{ cle: "moitie", nom: "Moitié", formule: "div(degats, 2)" }], sauvegardes: [{ cle: "plonger", nom: "Plonger", jet: "plonge" }] });
  b.repos[0].de = "2d6";
  b.progression.gains[0].de = "2d4";
  return b;
}
async function coups(ctx) {
  const { app } = ctx, p = ctx.page;
  ctx.attend(/\/api\/bestiaire\/tables$/, 404);
  await app.api("POST", "/api/univers/nouveau", { nom: "Coups " + ctx.largeur, pack: packCoups() });
  await app.api("PUT", "/api/fonctionnalites", { feuilles: true, page_joueurs: true, des: true, combat: true });
  const pj = await app.api("POST", "/api/entites", { type: "pj", nom: "Ael", data: { statut: "actif", niveau: 1 } }, 201);
  await app.api("PUT", `/api/entites/${pj.id}/feuille`, { carac: { vigueur: 10, agilite: 10, acuite: 5, volonte: 10 }, champs: { de_vie: "d6" },
    ressources: { vie: { actuel: 14, max: 60 }, veine: { actuel: 2, max: 5 }, sang_froid: { actuel: 20, max: 40 } }, attaques: [{ nom: "Gaffe", type: "contact", dm: "1d6", mod: 40 }] });
  const poser = (sel, v) => p.eval(`(()=>{const i=document.querySelector(${JSON.stringify(sel)});if(!i)throw new Error("absent : "+${JSON.stringify(sel)});if(i.type==="checkbox")i.checked=${JSON.stringify(v)};else i.value=${JSON.stringify(v)};i.dispatchEvent(new Event("input",{bubbles:true}));i.dispatchEvent(new Event("change",{bubbles:true}))})()`);
  const voir = sel => p.eval(`document.querySelector(${JSON.stringify(sel)}).scrollIntoView({block:"center"})`);
  const dit = (sel, texte) => p.attendre(`document.querySelector(${JSON.stringify(sel)})?.innerText.includes(${JSON.stringify(texte)})`, 8000, `« ${texte} » dans ${sel}`);

  // la feuille : valeurs de l'arme, repos et niveau à deux dés
  await ctx.aller(`/#/f/${pj.id}`);
  await p.cliquer("#fp-modifier");
  await p.attendreSel("#fp-form [data-dg-valeurs]");
  await poser("#fp-form [data-dg-valeur=percement]", "3");
  await poser("#fp-form [data-dg-valeur=legere]", true);
  await voir("#fp-form [data-dg-valeurs]");
  await ctx.etape("feuille-arme");
  await p.eval(`document.querySelector("#fp-form button[type=submit]").click()`);
  await p.attendre(`!document.querySelector("#fp-form")`, 8000, "la feuille enregistrée");
  await dit("#vue", "Percement 3, Légère");
  const arme = (await app.api("GET", `/api/entites/${pj.id}/feuille`)).attaques[0];
  ctx.verifier(arme.valeurs_arme?.percement === 3 && arme.valeurs_arme?.legere === 1, "valeurs d'arme mal enregistrées : " + JSON.stringify(arme));
  await p.cliquerTexte("#vue button.petit", "Halte");
  await p.attendreSel("[data-p=de]");
  ctx.verifier(await p.eval(`document.querySelector("[data-p=de]").placeholder`) === "2 à 12", "le repos à 2d6 n'annonce pas ses bornes");
  await p.saisir("[data-p=de]", "7");
  await ctx.etape("repos-deux-des");
  await p.eval(`document.querySelector("[data-p=de]").closest("form").querySelector("[type=submit]").click()`);
  await p.attendre(`!document.querySelector("[data-p=de]")`, 8000, "le repos pris");
  ctx.verifier((await app.api("GET", `/api/entites/${pj.id}/feuille`)).ressources.vie.actuel === 22, "14 + 7 + 1 niveau = 22 après le repos");
  await p.cliquer("#fp-niveau");
  await p.attendreSel("#mn [data-dv]");
  ctx.verifier(await p.eval(`document.querySelector("#mn [data-dv]").placeholder`) === "2 à 8", "le niveau à 2d4 n'annonce pas ses bornes");
  await ctx.etape("niveau-deux-des");

  // le bestiaire : valeurs de l'arme d'un monstre, issues d'une zone par palier
  await ctx.aller("/#/bestiaire");
  await p.eval("location.reload()");
  await p.cliquer("#b-nouveau");
  await p.attendreSel("#b-form .bst-atk [data-z=oui]");
  await p.saisir("#b-form [name=nom]", "Ombre du gué");
  await p.saisir("#b-form [name=pv]", "40");
  await p.saisir("#b-form .bst-atk [data-k=nom]", "Remous");
  await p.saisir("#b-form .bst-atk [data-k=bonus]", "40");
  await p.saisir("#b-form .bst-atk [data-k=dm]", "2d4+8");
  await poser("#b-form .bst-atk [data-dg-valeur=percement]", "4242");
  await p.eval(`document.querySelector("#b-form .bst-jauges").open=true`);
  await poser("#b-form [data-jauge=sang_froid] [data-j=max]", "4343");
  await voir("#b-form .bst-jauges");
  await ctx.etape("bestiaire-jauges");
  await p.cliquer("#b-form [data-z=oui]");
  await poser("#b-form [data-z=sauvegarde]", "plonger");
  await p.saisir("#b-form [data-z=difficulte]", "12");
  await p.attendreSel("#b-form [data-z-paliers] details");
  await p.eval(`document.querySelector("#b-form [data-z-paliers] details").open=true`);
  await poser("#b-form [data-z-palier=passe]", "moitie");
  await poser("#b-form [data-z-palier=parfait]", "aucun");
  await voir("#b-form [data-z-paliers]");
  await ctx.etape("bestiaire-zone-paliers");
  await p.eval(`document.querySelector("#b-form button[type=submit]").click()`);
  await p.attendre(`/^#\\/bestiaire\\/\\d+/.test(location.hash)`, 8000, "monstre créé");
  const mid = +(await p.eval(`location.hash.split("/").pop()`)), m = await app.api("GET", `/api/bestiaire/${mid}`);
  ctx.verifier(m.attaques[0].valeurs_arme?.percement === 4242 && JSON.stringify(Object.entries(m.attaques[0].zone.si_palier).sort()) === '[["parfait","aucun"],["passe","moitie"]]', "monstre mal enregistré : " + JSON.stringify(m.attaques[0]));
  ctx.verifier(m.ressources?.sang_froid?.max === 4343, "jauges du monstre mal enregistrées : " + JSON.stringify(m.ressources));

  // le combat aux vrais dés : initiative, dés en plus, encaissement
  const cid = (await app.api("POST", "/api/combats", { nom: "Au gué", pj: [pj.id] }, 201)).combat.id, uc = `/api/combats/${cid}`;
  const agir = corps => app.api("POST", uc + "/actions", corps);
  await agir({ type: "ajouter", kind: "monstre", ref_id: mid, camp: "ennemi", qte: 1 });
  const l = Object.values((await app.api("GET", uc)).etat?.cbts || (await app.api("GET", uc)).cbts), ael = l.find(c => c.nom === "Ael").id, ombre = l.find(c => c.nom.startsWith("Ombre")).id;
  await ctx.aller(`/#/combat/${cid}`);
  await p.attendreSel("#bNext");
  const des = v => p.eval(`(()=>{const r=document.querySelector("#optDes input[value=${v}]");r.checked=true;r.dispatchEvent(new Event("change",{bubbles:true}))})()`);
  await des("reels");
  await p.cliquer("#vue [data-ouvre=fMenu]");
  await p.cliquer("#vue .menu-combat [data-ouvre=fInit]");
  await poser(`#initListe [data-ini="${ael}"]`, "33");
  await p.attendre(`document.querySelector("#order .cbt .init").textContent.trim()==="33"`, 8000, "l'initiative donnée passe en tête");
  await ctx.etape("initiative");
  await p.eval(`document.querySelectorAll(".fen:not([hidden]) .fen-tete [data-fermer]").forEach(b=>b.click())`);
  if (ctx.largeur < 500) await p.eval(`document.querySelector("#paneSeg [data-pane=action]").click()`);
  await poser("#aAct", "G");
  await p.saisir("#aNat", "20");
  await p.eval(`document.querySelector("#bAtk").click()`);
  await p.attendre(`document.querySelectorAll("#result .rPart").length===2`, 8000, "les dés en plus se saisissent à part");
  await p.attendre(`document.querySelector("#result .rPart").closest("label").textContent.includes("(dés au maximum), plus 1d6")`, 8000, "les dés à relancer sont dits"); // les dés de l'arme : au maximum, puis relancés une fois
  await ctx.etape("des-en-plus");
  await p.eval(`document.querySelectorAll("#result .rPart").forEach((i,k)=>{i.value=[6,9][k]})`);
  await p.eval(`document.querySelector("#result [data-a=applyDes]").click()`);
  await p.attendreSel("#result [data-a=encaisser]");
  ctx.verifier(!(await p.eval(`!!document.querySelector("#result [data-a=applyDm]")`)), "« Appliquer » est proposé avant l'encaissement");
  await dit("#result .encaisse", "15 DM à encaisser");
  await p.saisir("#result [data-enc-de]", "15");
  await voir("#result .encaisse");
  await ctx.etape("encaisser");
  await p.eval(`document.querySelector("#result [data-a=encaisser]").click()`);
  await dit("#result", "15 → 7 DM");
  await ctx.etape("encaisse");
  await p.eval(`document.querySelector("#result [data-a=applyDm]").click()`);
  await dit("#result", "7 DM appliqués");
  const oc = (await app.api("GET", uc)), froid = Object.values(oc.etat?.cbts || oc.cbts).find(c => c.id === ombre).ressources?.sang_froid;
  ctx.verifier(froid?.actuel === 4342 && froid.max === 4343, "la jauge du bestiaire n'est pas suivie en combat : " + JSON.stringify(froid));

  // dés de l'application : la zone de l'adversaire, chaque cible encaisse, puis « Appliquer à tous »
  await des("tous");
  await agir({ type: "suivant" });
  await agir({ type: "attaque", att: ombre, cibles: [ael], attaque: 0, act: "G" });
  await p.attendreSel("#result .zone-res");
  await voir("#result .zone-res");
  await ctx.etape("zone");
  if (await p.eval(`!!document.querySelector("#result [data-a=passer]")`)) {
    ctx.verifier(await p.eval(`document.querySelector("#result").innerText.includes("Reste à régler : Ael")`), "la zone ne dit pas qui doit encaisser");
    await p.eval(`document.querySelector("#result [data-a=passer]").click()`);
    await p.attendreSel("#result [data-a=zAppliquer]");
    await ctx.etape("zone-passee");
    await p.eval(`document.querySelector("#result [data-a=zAppliquer]").click()`);
    await dit("#result", "Appliqué");
  }

  // un coup sur le PJ, laissé en attente : l'afficheur et la page des joueurs n'en disent rien
  await agir({ type: "attaque", att: ael, cible: ombre, attaque: 0, act: "G" });
  // la créature passée du côté des PJ : ses jauges ne se montrent pas pour autant
  await agir({ type: "modifier", id: ombre, champs: { camp: "pj" } });
  for (const [nom, url, pret] of [["afficheur", "/afficheur.html", ".aff-combat"], ["joueur", "/joueur.html", "body"]]) {
    await ctx.aller(url);
    await p.attendreSel(pret, 10000);
    await pause(800);
    const html = await p.eval("document.documentElement.outerHTML");
    for (const x of ["4242", "4342", "4343", "Tenir bon", "ncaiss", "En plus"]) ctx.verifier(!html.includes(x), `« ${x} » est sur la page « ${nom} »`);
    await ctx.etape(nom);
  }
}

// ---------------------------------------------------------------- exécution
async function main() {
  const args = lireArgs(process.argv.slice(2));
  const noms = args.seul ? [args.seul] : Object.keys(PARCOURS);
  if (args.seul && !PARCOURS[args.seul]) { console.error(`Parcours inconnu : ${args.seul} (${Object.keys(PARCOURS).join(", ")})`); process.exit(2); }
  const travail = mkdtempSync(join(tmpdir(), "cofdm-essai-"));
  if (!args.garder) aEffacer.add(travail);
  const sortie = args.sortie ? resolve(args.sortie) : mkdtempSync(join(tmpdir(), "cofdm-captures-"));
  mkdirSync(sortie, { recursive: true });
  const debut = Date.now();
  let app = null, chrome = null;
  const resultats = [];
  try {
    let binaire = args.binaire && resolve(args.binaire);
    if (!binaire) {
      binaire = join(travail, "cof-dm");
      console.log("Compilation de l'application (tags sqlite_fts5 nogui)…");
      const r = spawnSync("go", ["build", "-tags", "sqlite_fts5 nogui", "-o", binaire, "."], { cwd: RACINE, stdio: "inherit" });
      if (r.status !== 0) throw new Error("go build a échoué.");
    }
    if (!existsSync(binaire)) throw new Error("Binaire introuvable : " + binaire);
    const exe = trouverChrome(args.chrome);
    app = await demarrerApp(binaire, travail);
    chrome = await lancerChrome(exe);
    console.log(`Application : ${app.base}\nNavigateur : ${exe}\nCaptures : ${sortie}\n`);
    for (const nom of noms) {
      for (const largeur of LARGEURS) {
        const ctx = new Contexte(app, nom, largeur, sortie);
        const t0 = Date.now();
        try {
          await ctx.ouvrir(chrome.port);
          await Promise.race([PARCOURS[nom](ctx), pause(120000).then(() => { throw new Error("parcours trop long (120 s)"); })]);
          await pause(300);
        } catch (e) {
          ctx.erreur(`ÉCHEC du parcours : ${e.message}`);
          try { await ctx.etape("echec"); } catch { /* page perdue */ }
        }
        await ctx.page?.fermer();
        const ok = ctx.erreurs.length === 0;
        resultats.push({ parcours: nom, largeur, ok, erreurs: ctx.erreurs, captures: ctx.captures, etapes: ctx.etapes, duree_ms: Date.now() - t0 });
        console.log(`${ok ? "OK    " : "ÉCHEC"}  ${nom.padEnd(10)} ${String(largeur).padStart(4)} px  ${String(ctx.erreurs.length).padStart(2)} erreur(s)  ${ctx.captures.length} capture(s) ${join(sortie, `${nom}-${largeur}-*.png`)}  (${((Date.now() - t0) / 1000).toFixed(1)} s)`);
      }
    }
  } catch (e) {
    console.error("Essai interrompu : " + e.message);
    resultats.push({ parcours: "(préparation)", largeur: 0, ok: false, erreurs: [e.message], captures: [], etapes: [], duree_ms: 0 });
  } finally {
    if (chrome) await chrome.fermer();
    if (app) await app.arreter();
    if (args.garder) console.log("\nDossier de travail gardé : " + travail);
    else rmSync(travail, { recursive: true, force: true });
  }
  const echecs = resultats.filter(r => !r.ok);
  if (echecs.length) {
    console.log("\nDétail des erreurs :");
    for (const r of echecs) { console.log(`\n${r.parcours} @ ${r.largeur} px`); for (const e of r.erreurs) console.log("  - " + e); }
  }
  const duree = Date.now() - debut;
  writeFileSync(join(sortie, "rapport.json"), JSON.stringify({ date: new Date().toISOString(), duree_ms: duree, ok: echecs.length === 0, resultats }, null, 2));
  console.log(`\n${resultats.length - echecs.length}/${resultats.length} OK en ${(duree / 1000).toFixed(1)} s. Rapport : ${join(sortie, "rapport.json")}`);
  process.exit(echecs.length ? 1 : 0);
}

main();

// ---------------------------------------------------------------- 15. le catalogue d'équipement d'un jeu
async function equipement(ctx) {
  const { app } = ctx, p = ctx.page;
  const tete = { format: "cof-dm-pack", version: 1, cle: "digues", titre: "Digues" };
  const regles = { ...tete, partie: "regles",
    caracteristiques: [{ cle: "aplomb", nom: "Aplomb" }],
    ressources: [{ cle: "seve", nom: "Sève", role: "vie", max_saisi: true }],
    derivees: [{ cle: "parade", nom: "Parade", formule: "7 + carac.aplomb" }],
    jets: [{ cle: "assaut", des: [{ nombre: "1", faces: "12" }], modificateur: "bonus", seuil: "defense",
      paliers: [{ cle: "net", si: "reussi", reussite: true, rang: 1 }, { cle: "nul", si: "true", reussite: false, rang: 0 }] }],
    attaques: [{ cle: "perche", nom: "Perche", jet: "assaut", bonus: "carac.aplomb", contre: "cible.v.parade" }],
    monnaies: [{ cle: "galet", nom: "Galets", abrege: "gal", vaut: 1 }],
    combat: { initiative: "carac.aplomb" },
    equipement: [
      { ref: "e-gaffe", nom: "Gaffe d'éclusier", categorie: "Armes", prix: { galet: 12 }, emplacement: "main_principale", page: 12, livre: "Carnet des digues",
        arme: { type: "perche", dm: "1d6", mod: 1, portee: "allonge" }, description: "Une longue perche ferrée, que les éclusiers gardent près de la vanne." },
      { nom: "Gourde de sève", categorie: "Provisions", prix: { galet: 3 }, description: "Rend un peu de souffle.",
        utilisation: { conso: "charges", charges: { restantes: 3, max: 3, recharge: "jour" }, effet: { immediat: [{ cible: "seve", formule: "1d4" }] } } },
      ...Array.from({ length: 110 }, (_, i) => ({ nom: "Cordage numéro " + String(i + 1).padStart(3, "0"), categorie: "Cordages", prix: { galet: 1 } })),
    ] };
  const extra = { ...tete, partie: "extra", revision: "1", extra: { cle: "hautes_eaux", nom: "Hautes eaux" },
    equipement: [{ ref: "x-casque", nom: "Casque de crue", categorie: "Armures", prix: { galet: 30 }, emplacement: "tete", bonus: [{ cible: "v.parade", valeur: 2 }],
      description: "Un casque rembourré au nom interminable de la grande crue des marais du levant." }] };
  const dossier = mkdtempSync(join(tmpdir(), "cofdm-eq-"));
  const ecrire = (nom, x) => { const f = join(dossier, nom); writeFileSync(f, JSON.stringify(x)); return f; };
  const texte = sel => p.eval(`document.querySelector(${JSON.stringify(sel)}).textContent`);
  const importer = async etape => {
    await p.joindre("#bib-pack-f", [ecrire("regles.json", regles), ecrire("hautes-eaux.json", extra)]);
    await p.attendreSel(".boite-jeu [data-oui]");
    if (etape) await ctx.etape(etape);
    const vu = await texte(".boite-jeu");
    await p.cliquer(".boite-jeu [data-oui]");
    await p.attendre(`/Import terminé/.test(document.querySelector("#bib-msg")?.textContent)`, 8000, "l'import terminé");
    return vu;
  };
  const chercher = v => p.saisir(".boite-catalogue [data-cherche]", v);
  try {
    await app.api("POST", "/api/univers/nouveau", { nom: "Équipement " + ctx.largeur, libre: true });
    await app.api("PUT", "/api/fonctionnalites", { feuilles: true });
    await ctx.aller("/#/parametres/biblio");
    await p.eval("location.reload()");
    await p.attendreSel("#bib-pack");
    const apercu = await importer("apercu");
    ctx.verifier(/112 objets/.test(apercu) && /Équipement : 113 ajoutés/.test(apercu), "l'aperçu ne compte pas les objets : " + apercu);
    await p.attendreSel("#bib-equipement");
    ctx.verifier(/112 objets d'équipement/.test(await texte(".jeu-fichiers")) && /1 objet d'équipement/.test(await texte(".jeu-fichiers")), "le jeu installé ne compte pas les objets");

    // une feuille : choisir par la recherche, sans accents ni casse
    const pj = await app.api("POST", "/api/entites", { type: "pj", nom: "Sève-Vive", data: { statut: "actif", niveau: 1 } }, 201);
    await app.api("PUT", `/api/entites/${pj.id}/feuille`, { carac: { aplomb: 2 }, ressources: { seve: { actuel: 5, max: 9 } } });
    await ctx.aller(`/#/f/${pj.id}`);
    await p.cliquer("#fp-modifier");
    await p.attendre(`document.querySelector("#fp-catalogue")&&!document.querySelector("#fp-catalogue").hidden`, 8000, "le bouton du catalogue");
    await p.cliquer("#fp-catalogue");
    await p.attendreSel(".boite-catalogue .cat-ligne");
    ctx.verifier(/113 objets : les 100 premiers sont montrés, 13 restent/.test(await texte(".boite-catalogue [data-compte]")), "liste tronquée mal dite");
    await ctx.etape("catalogue");
    await chercher("ECLUSIER gaffe");
    const ligne = await texte(".boite-catalogue .cat-liste");
    ctx.verifier(["Gaffe d'éclusier", "12 gal", "Perche 1d6", "Carnet des digues p. 12"].every(x => ligne.includes(x)), "objet mal montré : " + ligne);
    await p.cliquer(".boite-catalogue .cat-ligne");
    await chercher("hautes eaux");
    await p.cliquer(".boite-catalogue .cat-ligne");
    await chercher("gourde");
    await p.cliquer(".boite-catalogue .cat-ligne");
    ctx.verifier(/3 au total/.test(await texte(".boite-catalogue [data-dit]")), "les ajouts ne sont pas comptés");
    await chercher("sève");
    await ctx.etape("catalogue-recherche");
    await p.cliquer(".boite-catalogue [data-fermer]");
    // l'objet ajouté se modifie
    await p.eval(`(()=>{const l=[...document.querySelectorAll(".fp-inv-ed")];const n=l[0].querySelector("[data-o=nom]");n.value="Gaffe de Sève-Vive";l[0].querySelector("details").open=true;l[0].querySelector("[data-a=dm]").value="1d8";l[0].scrollIntoView({block:"start"})})()`);
    await ctx.etape("lignes-ajoutees");
    await p.eval(`document.querySelector("#fp-form button[type=submit]").click()`);
    await p.attendre(`!document.querySelector("#fp-form")`, 8000, "la feuille enregistrée");
    const inv = () => app.api("GET", `/api/entites/${pj.id}/feuille`).then(f => f.inventaire);
    const [gaffe, casque, gourde] = await inv();
    ctx.verifier(gaffe.nom === "Gaffe de Sève-Vive" && gaffe.arme.dm === "1d8" && gaffe.arme.mod === 1 && gaffe.arme.portee === "allonge" && /longue perche/.test(gaffe.notes), "l'arme copiée : " + JSON.stringify(gaffe));
    ctx.verifier(casque.emplacement === "tete" && casque.bonus?.[0]?.cible === "v.parade" && casque.bonus[0].valeur === 2, "le casque copié : " + JSON.stringify(casque));
    ctx.verifier(gourde.utilisation?.charges?.max === 3 && gourde.utilisation.charges.recharge === "jour" && gourde.utilisation.effet?.immediat?.[0]?.formule === "1d4", "l'utilisation copiée : " + JSON.stringify(gourde));
    await p.eval(`document.querySelector(".fp-inv").scrollIntoView({block:"center"})`);
    await ctx.etape("feuille-lue");

    // le catalogue change : la feuille garde sa copie
    const avant = JSON.stringify(await inv());
    regles.equipement[0].arme.dm = "2d6";
    extra.equipement[0].bonus[0].valeur = 5;
    regles.equipement.splice(2, 1); // un objet que le fichier n'a plus reste
    await ctx.aller("/#/parametres/biblio");
    await p.attendreSel("#bib-pack");
    const second = await importer();
    ctx.verifier(/1 objet absent du fichier, gardé/.test(second) && /2 mis à jour/.test(second), "le réimport mal dit : " + second);
    ctx.verifier(JSON.stringify(await inv()) === avant, "la feuille a bougé avec le catalogue");
    await p.eval(`document.querySelector("#bib-msg").scrollIntoView({block:"start"})`);
    await ctx.etape("reimport");

    // retirer un objet, à deux clics
    await p.cliquer("#bib-equipement");
    await p.attendreSel(".boite-catalogue [data-retirer]");
    await chercher("casque");
    await p.cliquer(".boite-catalogue [data-retirer]");
    await ctx.etape("retrait-a-confirmer");
    await p.cliquer(".boite-catalogue [data-retirer]");
    await p.attendre(`/Aucun objet/.test(document.querySelector(".boite-catalogue .cat-liste")?.textContent)`, 8000, "l'objet retiré");
    await p.cliquer(".boite-catalogue [data-fermer]");
    await p.attendre(`!document.querySelector("[data-extra] .jeu-quoi")?.textContent.includes("équipement")`, 8000, "le compte à jour");
    ctx.verifier(!(await app.api("GET", "/api/pack/equipement")).objets.some(o => o.nom === "Casque de crue"), "l'objet n'est pas retiré");
    ctx.verifier(JSON.stringify(await inv()) === avant, "la feuille a perdu son objet");

    // un auditeur voit, sans retirer
    await p.eval(`window.cofAcces={...(window.cofAcces||{}),lecture_seule:true};location.hash="#/parametres"`);
    await p.attendre(`!document.querySelector("#bib-pack")`, 4000, "l'écran quitté");
    await p.eval(`location.hash="#/parametres/biblio"`);
    await p.attendreSel("#bib-equipement");
    await p.cliquer("#bib-equipement");
    await p.attendreSel(".boite-catalogue .cat-ligne");
    ctx.verifier(await p.eval(`!document.querySelector(".boite-catalogue [data-retirer]")`), "un auditeur peut retirer un objet");
    await ctx.etape("auditeur");
    await p.cliquer(".boite-catalogue [data-fermer]");
  } finally { rmSync(dossier, { recursive: true, force: true }); }
}

// ---------------------------------------------------------------- 16. les exemples de contrôle d'un jeu
async function controle(ctx) {
  const { app } = ctx, p = ctx.page;
  // les trois fichiers complets du guide, dont les exemples tombent justes ; on y glisse un écart
  const [regles, bestiaire, extra] = [...readFileSync(join(RACINE, "exemples", "GUIDE-IA.md"), "utf8").matchAll(/```json\n([\s\S]*?)\n```/g)].slice(0, 3).map(m => JSON.parse(m[1]));
  const rate = regles.exemples[0], total = regles.exemples.length + bestiaire.exemples.length;
  rate.attendu["v.esquive"] = 17;
  bestiaire.attendus.monstres = 3;
  delete extra.exemples;
  const dossier = mkdtempSync(join(tmpdir(), "cofdm-ctl-"));
  const fichiers = [["regles.json", regles], ["bestiaire.json", bestiaire], ["extra-passeurs.json", extra]]
    .map(([nom, x]) => { const f = join(dossier, nom); writeFileSync(f, JSON.stringify(x)); return f; });
  const texte = sel => p.eval(`document.querySelector(${JSON.stringify(sel)}).textContent.replace(/\\s+/g, " ")`);
  const voir = sel => p.eval(`document.querySelector(${JSON.stringify(sel)}).scrollIntoView({block:"start"})`);
  const bilan = `${total - 1} exemples sur ${total} tombent juste`;
  try {
    await app.api("POST", "/api/univers/nouveau", { nom: "Contrôle " + ctx.largeur, libre: true });
    await p.send("Page.addScriptToEvaluateOnNewDocument", { source: `Object.defineProperty(navigator,"clipboard",{configurable:true,value:{writeText:async t=>{window.__copie=t}}})` });
    await ctx.aller("/#/parametres/biblio");
    await p.eval("location.reload()");
    await p.attendreSel("#bib-pack");
    await p.joindre("#bib-pack-f", fichiers);
    await p.attendreSel(".boite-jeu .ctl");
    const vu = await texte(".boite-jeu .ctl");
    ctx.verifier([bilan, rate.nom, "ESQ", "17", "11", "Monstres (Bestiaire) : 3 attendus, 1 trouvé", "Rien ne contrôle le fichier de l'extra « Les Passeurs »", "n'empêche jamais d'importer"].every(x => vu.includes(x)), "aperçu des écarts : " + vu);
    ctx.verifier(await p.eval(`!document.querySelector(".boite-jeu [data-ctl-retirer]")&&!document.querySelector(".boite-jeu .ctl details").open&&document.querySelector(".boite-jeu [data-oui]").textContent==="Importer"`), "l'aperçu propose de retirer, déplie les justes ou bloque l'import");
    await voir(".boite-jeu .ctl");
    await ctx.etape("apercu");
    await p.cliquer(".boite-jeu [data-ia-controle]");
    await p.attendre("window.__copie", 4000, "le texte copié");
    const copie = await p.eval("window.__copie");
    ctx.verifier([rate.nom, "fichier des règles", "origine : livre", "page 8", "v.esquive (ESQ) : attendu 17, obtenu 11", "Monstres : attendus 3, trouvés 1", "l'extra « Les Passeurs » (clé passeurs)", "Relis d'abord la règle"].every(x => copie.includes(x)), "texte pour l'IA : " + copie);
    // un écart n'empêche pas d'importer
    await p.cliquer(".boite-jeu [data-oui]");
    await p.attendre(`/Import terminé/.test(document.querySelector("#bib-msg")?.textContent)`, 8000, "l'import terminé");
    ctx.verifier((await texte("#bib-msg .ctl")).includes(bilan), "le résultat ne dit pas les écarts");
    await voir("#bib-msg .ctl");
    await ctx.etape("resultat");
    const jeu = await texte(".jeu-fichiers");
    ctx.verifier(jeu.includes(`${regles.exemples.length} exemples de contrôle`) && jeu.includes(`${bestiaire.exemples.length} exemples de contrôle`), "le jeu installé ne compte pas les exemples : " + jeu);

    await p.cliquer("#bib-verifier");
    await p.attendreSel("#bib-controle .ctl");
    ctx.verifier((await texte("#bib-controle")).includes(bilan), "revérification");
    await voir("#bib-controle");
    await ctx.etape("reverifie");
    await p.eval(`document.querySelector("#bib-controle details").open=true`);
    await ctx.etape("justes-deplies");
    // retirer, à deux clics
    await p.cliquer("#bib-controle [data-ctl-retirer]");
    ctx.verifier((await app.api("GET", "/api/pack/jeu")).regles.exemples === regles.exemples.length, "retiré sans confirmation");
    await ctx.etape("retrait-a-confirmer");
    await p.cliquer("#bib-controle [data-ctl-retirer]");
    await p.attendre(`/Les ${total - 1} exemples tombent juste/.test(document.querySelector("#bib-controle")?.textContent)`, 8000, "l'exemple retiré");
    ctx.verifier((await app.api("GET", "/api/pack/jeu")).regles.exemples === regles.exemples.length - 1, "l'exemple est toujours là");
    await voir("#bib-controle");
    await ctx.etape("apres-retrait");

    // un auditeur revérifie, sans retirer
    await p.eval(`window.cofAcces={...(window.cofAcces||{}),lecture_seule:true};location.hash="#/parametres"`);
    await p.attendre(`!document.querySelector("#bib-pack")`, 4000, "l'écran quitté");
    await p.eval(`location.hash="#/parametres/biblio"`);
    await p.attendreSel("#bib-verifier");
    await p.cliquer("#bib-verifier");
    await p.attendreSel("#bib-controle .ctl");
    ctx.verifier(await p.eval(`!document.querySelector("[data-ctl-retirer]")`), "un auditeur peut retirer un exemple");
    await ctx.etape("auditeur");
  } finally { rmSync(dossier, { recursive: true, force: true }); }
}

// ---------------------------------------------------------------- 17. les règles à jouer à la main
async function aLaMain(ctx) {
  const { app } = ctx, p = ctx.page;
  const fichiers = [...readFileSync(join(RACINE, "exemples", "GUIDE-IA.md"), "utf8").matchAll(/```json\n([\s\S]*?)\n```/g)].slice(0, 3).map(m => JSON.parse(m[1]));
  const [regles] = fichiers;
  // assez de règles pour que la recherche apparaisse, dont une sur deux lignes au titre interminable
  regles.a_la_main.push({ titre: "Une règle au titre interminable sur la conduite des barques de sel par gros temps", texte: "Première ligne.\nSeconde ligne.", page: 50 },
    ...Array.from({ length: 6 }, (_, i) => ({ titre: "Coutume " + (i + 1), texte: "La table en décide.", page: 60 + i })));
  const total = fichiers.reduce((n, f) => n + f.a_la_main.length, 0);
  const dossier = mkdtempSync(join(tmpdir(), "cofdm-alm-"));
  const chemins = fichiers.map((x, i) => { const f = join(dossier, i + ".json"); writeFileSync(f, JSON.stringify(x)); return f; });
  const texte = sel => p.eval(`document.querySelector(${JSON.stringify(sel)}).textContent.replace(/\\s+/g, " ")`);
  const voir = sel => p.eval(`document.querySelector(${JSON.stringify(sel)}).scrollIntoView({block:"start"})`);
  const visibles = sel => p.eval(`[...document.querySelectorAll(${JSON.stringify(sel + " .alm li")})].filter(x=>x.getClientRects().length).length`);
  try {
    await app.api("POST", "/api/univers/nouveau", { nom: "À la main " + ctx.largeur, libre: true });
    await app.api("PUT", "/api/fonctionnalites", { feuilles: true, combat: true });
    // un combat sans pack : rien à ajouter
    const vide = (await app.api("POST", "/api/combats", { nom: "Sans jeu" }, 201)).combat.id;
    await ctx.aller(`/#/combat/${vide}`);
    await p.eval("location.reload()");
    await p.attendreSel("#bNext");
    await pause(500);
    ctx.verifier(await p.eval(`!document.querySelector(".alm-combat")`), "panneau présent sans jeu");

    await ctx.aller("/#/parametres/biblio");
    await p.attendreSel("#bib-pack");
    await p.joindre("#bib-pack-f", chemins);
    await p.attendreSel(".boite-jeu [data-oui]");
    const apercu = await texte(".jeu-sortes");
    ctx.verifier(apercu.includes("9 règles à jouer à la main") && apercu.includes("1 règle à jouer à la main") && /exemples de contrôle/.test(apercu), "l'aperçu ne compte pas : " + apercu);
    await ctx.etape("apercu");
    await p.cliquer(".boite-jeu [data-oui]");
    await p.attendreSel("#bib-alm");
    ctx.verifier((await texte("#bib-alm summary")).includes(`(${total})`), "le nombre de règles");
    await p.cliquer("#bib-alm > summary");
    const dit = await texte("#bib-alm");
    ctx.verifier(["c'est à la table de le faire", "Poursuites", "Extra « Les Passeurs »", "Bestiaire", "Livre inventé p. 23"].every(x => dit.includes(x)), "liste incomplète : " + dit);
    ctx.verifier(await p.eval(`[...document.querySelectorAll("#bib-alm .alm-texte")].some(x=>getComputedStyle(x).whiteSpace==="pre-wrap"&&x.textContent.includes("\\n"))`), "les sauts de ligne sont perdus");
    await voir("#bib-alm");
    await ctx.etape("regles");
    await p.saisir("#bib-alm [data-alm-cherche]", "BARQUES premiere");
    ctx.verifier(await visibles("#bib-alm") === 1, "la recherche");
    await p.cliquer("#bib-alm li:not([hidden]) [data-alm-retirer]");
    await ctx.etape("retrait-a-confirmer");
    await p.cliquer("#bib-alm li:not([hidden]) [data-alm-retirer]");
    await p.attendre(`document.querySelector("#bib-alm summary")?.textContent.includes("(${total - 1})")`, 8000, "la règle retirée");
    ctx.verifier(await p.eval(`document.querySelector("#bib-alm").open`), "la section s'est refermée");

    // en combat : replié, puis ouvert, et une action ne le referme pas
    const pj = await app.api("POST", "/api/entites", { type: "pj", nom: "Maëlle", data: { statut: "actif", niveau: 1 } }, 201);
    await app.api("PUT", `/api/entites/${pj.id}/feuille`, { carac: { poigne: 4, doigte: 3, flamme: 3 } });
    const cid = (await app.api("POST", "/api/combats", { nom: "Sur la plage", pj: [pj.id] }, 201)).combat.id;
    const monstre = (await app.api("GET", "/api/bestiaire"))[0];
    await app.api("POST", `/api/combats/${cid}/actions`, { type: "ajouter", kind: "monstre", ref_id: monstre.id, qte: 1, camp: "ennemi" });
    await ctx.aller(`/#/combat/${cid}`);
    await p.attendreSel(".alm-combat");
    ctx.verifier(await p.eval(`!document.querySelector(".alm-combat").open`), "le panneau n'est pas replié");
    ctx.verifier((await texte(".alm-combat summary")).includes(`(${total - 1})`), "le nombre en combat");
    await ctx.etape("combat-replie");
    await p.cliquer(".alm-combat > summary");
    ctx.verifier(await p.eval(`!document.querySelector(".alm-combat [data-alm-retirer]")`), "on retire depuis le combat");
    await p.saisir(".alm-combat [data-alm-cherche]", "coutume");
    await ctx.etape("combat-ouvert");
    const tour = () => app.api("GET", `/api/combats/${cid}`).then(r => `${r.etat.round}:${r.etat.tour}`);
    const avant = await tour();
    await p.cliquer("#bNext");
    for (let i = 0; i < 50 && await tour() === avant; i++) await pause(100);
    await pause(400);
    ctx.verifier(await tour() !== avant, "le tour n'a pas avancé");
    ctx.verifier(await p.eval(`document.querySelector(".alm-combat").open&&document.querySelector(".alm-combat [data-alm-cherche]").value==="coutume"`) && await visibles(".alm-combat") === 6, "l'action a refermé le panneau ou perdu la recherche");
    ctx.verifier(await p.eval(`document.documentElement.scrollHeight<=innerHeight+1`), "l'écran de combat défile");
    await ctx.etape("combat-apres-action");

    // rien chez les joueurs ni sur l'afficheur
    await ctx.aller("/afficheur.html");
    await pause(800);
    ctx.verifier(await p.eval(`!/jouer à la main/i.test(document.body.textContent)`), "l'afficheur les montre");
  } finally { rmSync(dossier, { recursive: true, force: true }); }
}
