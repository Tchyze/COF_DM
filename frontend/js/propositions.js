// Les propositions des joueurs (1.7.0) : un joueur propose d'utiliser un objet ou une capacité de
// son PJ ; la fenêtre s'ouvre chez le MJ, où qu'il soit dans l'application, avec le rappel, ce qui
// va se passer et le jet du joueur (qu'il peut corriger) : il valide ou refuse. Relu toutes les
// 5 secondes tant que l'écran est visible ; rien pour un compte qui ne fait que lire.
import { $, $$, esc, api, toast, dialogue } from "./ui.js";
import { actif } from "./schema.js";

const signe = n => (n >= 0 ? "+" : "−") + Math.abs(n);
const MODES = { cumuler: "Cumuler : les deux comptent", fort: "Le plus fort : garder la plus grande valeur", remplacer: "Remplacer : retirer l'autre effet" };
const cle = p => `${p.pj}:${p.id}`;
const plusTard = new Map(); // proposition → moment où la remontrer
let ouverte = null;

export function initPropositions() {
  if (window.cofAcces?.lecture_seule) return;
  const relire = async () => {
    if (ouverte || document.visibilityState !== "visible" || !actif("feuilles")) return;
    let l;
    try { l = (await api("GET", "/api/feuilles/propositions")).propositions || []; }
    catch { return; } // serveur injoignable (copie reliée) : on réessaie plus tard
    const p = l.find(x => (plusTard.get(cle(x)) || 0) < Date.now());
    if (p) montrer(p);
  };
  relire();
  setInterval(relire, 5000);
  document.addEventListener("visibilitychange", relire);
}

function montrer(p) {
  ouverte = cle(p);
  let conflits = p.conflits || [];
  const cumulHTML = () => conflits.length ? `<fieldset class="fp-cumul"><legend>D'autres effets changent déjà ${esc(conflits.map(c => c.libelle).join(", "))}</legend>
      <p class="hint">${conflits.map(c => `${esc(c.libelle)} : ${c.actuels.map(x => `${esc(x.origine)} ${signe(x.valeur)}`).join(", ")} ; ${esc(p.nom)} ${signe(c.nouveau)}`).join("<br>")}</p>
      ${(p.modes || Object.keys(MODES)).map((m, i) => `<label class="ligne"><input type="radio" name="cumul" value="${m}"${i ? "" : " checked"}> ${esc(MODES[m] || m)}</label>`).join("")}</fieldset>` : "";
  const { voile, fermer: fermerBoite } = dialogue(`${p.pj_nom} propose : « ${p.nom} »`, `<form class="colonne fp-utiliser-boite" style="gap:8px">
      <p class="hint">${esc(p.par || "")}${p.le ? ` · ${new Date(p.le * 1000).toLocaleTimeString("fr-FR", { timeStyle: "short" })}` : ""}</p>
      ${p.absente ? `<p class="alerte">Ce qu'il propose n'est plus sur sa feuille : refusez la proposition.</p>` : ""}
      ${p.rappel ? `<p class="fp-rappel">${esc(p.rappel)}</p>` : ""}
      ${p.absente ? "" : `<p><b>Ce qui va se passer</b> : ${esc(p.resume || "rien de chiffré")}</p>`}
      ${(p.des || []).map((f, i) => `<label class="champ"><span>Jet du joueur : ${esc(f)} <small>à corriger au besoin</small></span>
        <input type="number" min="0" max="999" required data-jet="${i}" value="${esc(String(p.jets?.[i] ?? ""))}" style="width:7em"></label>`).join("")}
      ${p.veut_arme ? `<label class="champ"><span>Arme visée</span><select data-p="arme">${(p.armes || []).map((x, i) => `<option value="${i}"${x.nom === p.arme?.nom && (x.objet || 0) === (p.arme?.objet || 0) ? " selected" : ""}>${esc(x.nom)}</option>`).join("")}</select></label>` : ""}
      <div data-p="cumul">${cumulHTML()}</div>
      ${p.epuise ? `<p class="alerte">Plus rien à utiliser (${esc(p.reste)}).</p>` : ""}
      <label class="champ"><span>Motif <small>si vous refusez, le joueur le lira</small></span><input data-p="motif" maxlength="200"></label>
      <p class="alerte" data-p="err" hidden></p>
      <div class="ligne"><button type="submit" class="primary"${p.absente || p.epuise ? " disabled" : ""}>Valider</button>
        <button type="button" data-p="refuser">Refuser</button><span class="sp"></span><button type="button" class="ghost" data-p="tard">Plus tard</button></div></form>`, { piege: true, bloque: true, classe: "fp-effet-boite" });
  const q = k => $(`[data-p=${k}]`, voile);
  const base = `/api/feuilles/${p.pj}/propositions/${p.id}`;
  const fermer = () => { fermerBoite(); ouverte = null; };
  const fait = message => {
    fermer();
    toast(message);
    // la feuille de ce PJ est peut-être à l'écran : elle se relit
    if (location.hash === `#/f/${p.pj}`) window.dispatchEvent(new HashChangeEvent("hashchange"));
  };
  const echec = ex => {
    if (ex.status === 409 && ex.data?.conflits?.length && !conflits.length) { conflits = ex.data.conflits; q("cumul").innerHTML = cumulHTML(); }
    else if (ex.status === 409) { fermer(); toast("La feuille a changé entre-temps : la proposition va se rouvrir à jour.", true); return; }
    q("err").textContent = ex.message; q("err").hidden = false;
  };
  q("tard").onclick = () => { plusTard.set(cle(p), Date.now() + 120000); fermer(); };
  q("refuser").onclick = async () => {
    try { await api("POST", `${base}/refuser`, { source: p.source, modifie: p.modifie, motif: q("motif").value.trim() }); fait(`Proposition refusée : ${p.pj_nom}, « ${p.nom} ».`); }
    catch (ex) { if (ex.status === 404) fait("Cette proposition n'attend plus."); else echec(ex); }
  };
  $("form", voile).onsubmit = async e => {
    e.preventDefault();
    const arme = p.veut_arme ? (p.armes || [])[+q("arme").value] : null;
    try {
      const r = await api("POST", `${base}/valider`, { source: p.source, modifie: p.modifie,
        jets: $$("[data-jet]", voile).map(x => +x.value),
        arme: arme ? { objet: arme.objet || 0, nom: arme.nom } : undefined,
        cumul: conflits.length ? $("[name=cumul]:checked", voile)?.value : undefined });
      fait(`${p.pj_nom}, « ${p.nom} » : ${r.usage?.texte || "fait"}.`);
    } catch (ex) { if (ex.status === 404) fait("Cette proposition n'attend plus."); else echec(ex); }
  };
}
