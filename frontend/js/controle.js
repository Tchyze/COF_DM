// Les exemples de contrôle d'un jeu : des cas au résultat connu, que l'application rejoue avec les règles.
// Le même dessin sert à l'aperçu d'un import, à son résultat et au « Jeu installé ».
import { $, $$, esc, armer } from "./ui.js";
import { texteControle, fichierDit } from "./pour-ia.js";
import { brancherCopie } from "./pack-recu.js";

const pluriel = (n, un, des = un + "s") => `${n} ${n > 1 ? des : un}`;
const valeur = v => v === null || v === undefined ? `<i>rien : les règles ne la donnent pas</i>` : v === true ? "oui" : v === false ? "non" : esc(v);
const ou = x => [x.livre, x.page ? `p. ${x.page}` : ""].filter(Boolean).join(" ");

export function bilanControle(exemples) {
  const n = exemples.length, justes = exemples.filter(x => x.ok).length;
  if (!n) return "Aucun exemple de contrôle : rien n'est vérifié.";
  if (justes === n) return n > 1 ? `Les ${n} exemples tombent juste.` : "L'exemple tombe juste.";
  return `${pluriel(justes, "exemple")} sur ${n} ${justes > 1 ? "tombent juste" : "tombe juste"}.`;
}

function exemple(x, i, retirer) {
  const source = ou(x);
  const tete = `<p class="ctl-tete"><b>${esc(x.nom)}</b> <span class="badge">${x.origine === "livre" ? "Livre" : "Calculé"}</span>
      <span class="hint">${esc(fichierDit(x.fichier))}${source ? `, ${esc(source)}` : ""}</span>
      ${retirer ? `<button type="button" class="danger petit" data-ctl-retirer="${i}" aria-label="Retirer l'exemple « ${esc(x.nom)} »">Retirer</button>` : ""}</p>`;
  const erreur = x.erreur ? `<p>L'exemple n'a pas pu se jouer : ${esc(x.erreur)}</p>` : "";
  const ecarts = x.ecarts?.length ? `<table class="ctl-table"><thead><tr><th scope="col">Valeur</th><th scope="col">Attendu</th><th scope="col">Obtenu</th></tr></thead>
    <tbody>${x.ecarts.map(e => `<tr><th scope="row">${esc(e.nom || e.cle)}</th><td>${valeur(e.attendu)}</td><td>${valeur(e.obtenu)}</td></tr>`).join("")}</tbody></table>` : "";
  return `<li>${tete}${erreur}${ecarts}</li>`;
}

/** L'objet « controle » en HTML ; "" s'il n'y en a pas. retirer : le MJ peut ôter un exemple (jeu installé). */
export function blocControle(c, { retirer = false } = {}) {
  if (!c) return "";
  const exemples = c.exemples || [], faux = (c.comptes || []).filter(x => !x.ok), sans = c.sans_exemple || [];
  const tous = exemples.map((x, i) => [x, i]);
  const rates = tous.filter(([x]) => !x.ok), justes = tous.filter(([x]) => x.ok);
  const ecart = rates.length || faux.length || sans.length;
  return `<section class="ctl" aria-label="Exemples de contrôle">
    <h4>Exemples de contrôle</h4>
    <p class="ctl-bilan" tabindex="-1"><b>${esc(bilanControle(exemples))}</b></p>
    ${exemples.length ? `<p class="hint">« Livre » : le résultat est écrit dans le livre. « Calculé » : l'IA l'a déduit des règles, et peut répéter la même erreur de lecture.</p>` : ""}
    ${ecart ? `<p class="hint">Un écart n'empêche jamais d'importer : il signale ce qu'il faut relire.</p>` : ""}
    ${faux.length ? `<ul>${faux.map(x => `<li><b>${esc(x.quoi)}</b> (${esc(fichierDit(x.fichier))}) : ${pluriel(x.attendu, "attendu")}, ${pluriel(x.obtenu, "trouvé")}</li>`).join("")}</ul>` : ""}
    ${sans.length ? `<div class="alerte">${sans.map(f => `<p>Rien ne contrôle le ${esc(fichierDit(f, true))}.</p>`).join("")}</div>` : ""}
    ${rates.length ? `<ul class="ctl-liste">${rates.map(([x, i]) => exemple(x, i, retirer)).join("")}</ul>` : ""}
    ${justes.length ? `<details><summary>${pluriel(justes.length, "exemple juste", "exemples justes")}</summary><ul class="ctl-liste">${justes.map(([x, i]) => exemple(x, i, retirer)).join("")}</ul></details>` : ""}
    ${ecart ? `<div class="ligne"><button type="button" data-ia-controle>📋 Copier les écarts pour l'IA</button></div>` : ""}
  </section>`;
}

/** Branche la copie et, avec retirer(exemple), les boutons « Retirer » (deux clics). */
export function brancherControle(box, c, { retirer } = {}) {
  const bloc = $(".ctl", box);
  if (!bloc) return;
  const copie = $("[data-ia-controle]", bloc);
  if (copie) brancherCopie(copie, bloc, () => texteControle(c));
  if (retirer) $$("[data-ctl-retirer]", bloc).forEach(b => armer(b, "Confirmer le retrait", () => retirer(c.exemples[+b.dataset.ctlRetirer])));
}
