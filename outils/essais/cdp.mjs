// Client minimal du protocole Chrome DevTools, sans dépendance (Node >= 22 : WebSocket et fetch globaux).
import { spawn } from "node:child_process";
import { existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

export const pause = ms => new Promise(r => setTimeout(r, ms));

/** Cherche un navigateur : l'option, sinon Chrome, sinon Chromium. */
export function trouverChrome(demande) {
  const choix = [demande, "/usr/bin/google-chrome", "/usr/bin/google-chrome-stable", "/usr/bin/chromium", "/usr/bin/chromium-browser"].filter(Boolean);
  const c = choix.find(existsSync);
  if (!c) throw new Error("Aucun navigateur trouvé (essayez --chrome <chemin>).");
  return c;
}

// Navigateurs encore en vie : arrêtés et profils effacés à la sortie, même sur Ctrl-C (process.exit).
const vivants = new Map();
// Chrome a son propre groupe de processus (detached) : le tuer, c'est tuer aussi ses sous-processus.
const tuer = (proc, sig) => { try { process.kill(-proc.pid, sig); } catch { try { proc.kill(sig); } catch { /* déjà arrêté */ } } };
process.on("exit", () => vivants.forEach((profil, proc) => {
  tuer(proc, "SIGKILL");
  // le navigateur tué écrit encore un instant : réessayer, une seconde au plus (attente synchrone)
  for (let i = 0; i < 20 && existsSync(profil); i++) {
    try { rmSync(profil, { recursive: true, force: true }); } catch { /* encore occupé */ }
    if (existsSync(profil)) Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, 50);
  }
}));

/** Lance un navigateur sans fenêtre, profil jetable ; rend { port, fermer }. */
export async function lancerChrome(chemin) {
  const profil = mkdtempSync(join(tmpdir(), "cofdm-chrome-"));
  const proc = spawn(chemin, ["--headless=new", `--user-data-dir=${profil}`, "--remote-debugging-port=0", "--no-first-run",
    "--no-default-browser-check", "--disable-extensions", "--disable-gpu", "--no-sandbox", "about:blank"], { stdio: "ignore", detached: true });
  let sorti = false;
  vivants.set(proc, profil);
  proc.on("exit", () => { sorti = true; });
  const fermer = async () => {
    if (!sorti) { tuer(proc, "SIGTERM"); for (let i = 0; i < 30 && !sorti; i++) await pause(100); if (!sorti) tuer(proc, "SIGKILL"); }
    for (let i = 0; i < 5; i++) { try { rmSync(profil, { recursive: true, force: true }); break; } catch { await pause(200); } }
    vivants.delete(proc);
  };
  try {
    const fichier = join(profil, "DevToolsActivePort");
    let port = 0;
    for (let i = 0; i < 100 && !port; i++) {
      if (sorti) throw new Error("Le navigateur s'est arrêté au démarrage.");
      if (existsSync(fichier)) port = +readFileSync(fichier, "utf8").split("\n")[0];
      if (!port) await pause(100);
    }
    if (!port) throw new Error("Port de débogage du navigateur introuvable.");
    return { port, fermer };
  } catch (e) { await fermer(); throw e; }
}

/** Un onglet piloté par CDP. */
export class Page {
  constructor(ws) {
    this.ws = ws; this.n = 0; this.attente = new Map(); this.ecouteurs = [];
    ws.onmessage = ev => {
      const m = JSON.parse(ev.data);
      if (m.id && this.attente.has(m.id)) {
        const { ok, ko } = this.attente.get(m.id); this.attente.delete(m.id);
        m.error ? ko(new Error(`${m.error.message}`)) : ok(m.result);
      } else if (m.method) for (const f of this.ecouteurs) f(m.method, m.params);
    };
  }
  static async ouvrir(port) {
    const r = await fetch(`http://127.0.0.1:${port}/json/new?about:blank`, { method: "PUT" });
    const info = await r.json();
    const ws = new WebSocket(info.webSocketDebuggerUrl);
    await new Promise((ok, ko) => { ws.onopen = ok; ws.onerror = () => ko(new Error("WebSocket CDP refusé")); });
    const p = new Page(ws);
    p.id = info.id; p.port = port;
    for (const d of ["Page", "Runtime", "Network", "Log"]) await p.send(d + ".enable");
    return p;
  }
  send(method, params = {}) {
    const id = ++this.n;
    return new Promise((ok, ko) => { this.attente.set(id, { ok, ko }); this.ws.send(JSON.stringify({ id, method, params })); });
  }
  ecouter(f) { this.ecouteurs.push(f); }
  async taille(largeur, hauteur = 900) {
    await this.send("Emulation.setDeviceMetricsOverride", { width: largeur, height: hauteur, deviceScaleFactor: 1, mobile: largeur <= 500 });
  }
  /** Navigue ; attend le chargement, ou la fin d'un simple changement de fragment (#/…). */
  async aller(url) {
    const fin = Promise.race([this.evenement("Page.loadEventFired", 15000), this.evenement("Page.navigatedWithinDocument", 15000)]);
    fin.catch(() => {});
    const r = await this.send("Page.navigate", { url });
    if (r.errorText) throw new Error(`navigation vers ${url} : ${r.errorText}`);
    await fin.catch(() => {});
  }
  /** Recharge la page et attend la nouvelle : sans cela, un clic tomberait sur l'ancienne. */
  async recharger() {
    const fin = this.evenement("Page.loadEventFired", 15000);
    fin.catch(() => {});
    await this.eval("location.reload()");
    await fin;
  }
  evenement(nom, ms = 10000) {
    return new Promise((ok, ko) => {
      const t = setTimeout(() => { this.ecouteurs = this.ecouteurs.filter(x => x !== f); ko(new Error("attente de " + nom)); }, ms);
      const f = (m, p) => { if (m === nom) { clearTimeout(t); this.ecouteurs = this.ecouteurs.filter(x => x !== f); ok(p); } };
      this.ecouteurs.push(f);
    });
  }
  /** Évalue une expression (promesses attendues) ; rend la valeur JSON. */
  async eval(expr) {
    const r = await this.send("Runtime.evaluate", { expression: expr, awaitPromise: true, returnByValue: true });
    if (r.exceptionDetails) throw new Error("eval : " + (r.exceptionDetails.exception?.description || r.exceptionDetails.text));
    return r.result.value;
  }
  /** Attend qu'une expression soit vraie (boucle bornée) ; rend sa valeur. */
  async attendre(expr, ms = 8000, quoi = expr) {
    const fin = Date.now() + ms;
    let derniere = null;
    while (Date.now() < fin) {
      try { const v = await this.eval(`(()=>{try{return (${expr})}catch(e){return null}})()`); if (v) return v; } catch (e) { derniere = e; }
      await pause(80);
    }
    throw new Error(`délai dépassé : ${quoi.length > 140 ? quoi.slice(0, 140) + "…" : quoi}${derniere ? " (" + derniere.message + ")" : ""}`);
  }
  vu(sel) { return `(()=>{const e=document.querySelector(${JSON.stringify(sel)});return !!e&&!!(e.offsetWidth||e.offsetHeight||e.getClientRects().length)})()`; }
  attendreSel(sel, ms) { return this.attendre(this.vu(sel), ms, "sélecteur " + sel); }
  async cliquer(sel, ms) {
    await this.attendreSel(sel, ms);
    await this.eval(`document.querySelector(${JSON.stringify(sel)}).click()`);
  }
  /** Clique le premier élément du sélecteur dont le texte contient `texte`. */
  async cliquerTexte(sel, texte, ms = 8000) {
    const f = `[...document.querySelectorAll(${JSON.stringify(sel)})].find(e=>(e.offsetWidth||e.offsetHeight||e.getClientRects().length)&&e.textContent.includes(${JSON.stringify(texte)}))`;
    await this.attendre(`!!${f}`, ms, `${sel} contenant « ${texte} »`);
    await this.eval(`${f}.click()`);
  }
  async saisir(sel, valeur, ms) {
    await this.attendreSel(sel, ms);
    await this.eval(`(()=>{const e=document.querySelector(${JSON.stringify(sel)});e.focus();
      const proto=e instanceof HTMLTextAreaElement?HTMLTextAreaElement.prototype:e instanceof HTMLSelectElement?HTMLSelectElement.prototype:HTMLInputElement.prototype;
      Object.getOwnPropertyDescriptor(proto,"value").set.call(e,${JSON.stringify(String(valeur))});
      e.dispatchEvent(new Event("input",{bubbles:true}));e.dispatchEvent(new Event("change",{bubbles:true}));})()`);
  }
  /** Pose un fichier sur un champ de fichier (même caché). */
  async joindre(sel, chemin) {
    const r = await this.send("Runtime.evaluate", { expression: `document.querySelector(${JSON.stringify(sel)})` });
    if (!r.result.objectId) throw new Error("champ de fichier introuvable : " + sel);
    await this.send("DOM.setFileInputFiles", { files: [chemin].flat(), objectId: r.result.objectId });
    await this.eval(`document.querySelector(${JSON.stringify(sel)}).dispatchEvent(new Event("change",{bubbles:true}))`);
  }
  /** Marque (data-essai) le champ dont le libellé commence par `texte` et rend son sélecteur. */
  async parLibelle(texte, ms = 8000) {
    const marque = "l" + Math.random().toString(36).slice(2, 8);
    await this.attendre(`(()=>{const t=${JSON.stringify(texte)};const vis=e=>e.offsetWidth||e.offsetHeight||e.getClientRects().length;
      for(const l of document.querySelectorAll("label,.champ,legend,h3,h4")){
        if(!vis(l)||!l.textContent.trim().toLowerCase().startsWith(t.toLowerCase()))continue;
        const c=l.querySelector("input,textarea,select")||(l.htmlFor&&document.getElementById(l.htmlFor))||l.nextElementSibling?.querySelector?.("input,textarea,select");
        if(c){c.setAttribute("data-essai",${JSON.stringify(marque)});return true}}return false})()`, ms, "champ « " + texte + " »");
    return `[data-essai="${marque}"]`;
  }
  texte() { return this.eval("document.body.innerText"); }
  async capture(fichier) {
    const r = await this.send("Page.captureScreenshot", { format: "png" });
    writeFileSync(fichier, Buffer.from(r.data, "base64"));
  }
  async debordement() {
    return this.eval("({sw:document.documentElement.scrollWidth,iw:window.innerWidth})");
  }
  async fermer() { try { this.ws.close(); await fetch(`http://127.0.0.1:${this.port}/json/close/${this.id}`); } catch { /* déjà fermé */ } }
}
