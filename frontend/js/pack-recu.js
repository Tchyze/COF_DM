// L'import d'un pack à l'écran : ce qui l'a fait refuser, et « Copier pour l'IA ». Sert aux Paramètres et à
// la création d'un univers.
import { $, esc, toast, copier } from "./ui.js";
import { texteErreurs } from "./pour-ia.js";

const VUES = 30; // erreurs montrées ; toutes partent dans la copie

const uneErreur = e => `<li>${e.fichier ? `<b>${esc(e.fichier)}</b> ` : ""}${e.chemin ? `<code>${esc(e.chemin)}</code><br>` : ""}${esc(e.message)}${
  e.attendu ? `<br><span class="hint">Attendu : ${esc(e.attendu)}</span>` : ""}${
  e.aussi?.length ? `<br><span class="hint">Et à ${e.aussi.length >= 20 ? "au moins 20" : e.aussi.length} autre${e.aussi.length > 1 ? "s" : ""} endroit${e.aussi.length > 1 ? "s" : ""}.</span>` : ""}</li>`;

/** Montre pourquoi un pack est refusé (err d'api()), avec de quoi le faire corriger. rien : ce qui n'a pas changé. */
export function montrerRefus(box, err, rien) {
  const l = err.data?.erreurs || [];
  box.hidden = false;
  if (!l.length) {
    // ce que l'univers garde et que les règles reçues n'acceptent plus
    const e = err.data?.elements || [];
    if (!e.length) { box.textContent = err.message; return; }
    box.innerHTML = `<p><b>Import refusé.</b> ${esc(rien)}</p><p>${esc(err.message)}</p>
      <details class="pack-erreurs" open><summary>${e.length} élément${e.length > 1 ? "s" : ""} en cause</summary>
        <ul>${e.slice(0, VUES).map(x => `<li>${esc(x)}</li>`).join("")}</ul>${e.length > VUES ? `<p class="hint">Les ${VUES} premiers sur ${e.length}.</p>` : ""}</details>`;
    return;
  }
  const n = l.length >= 200 ? "au moins 200 erreurs" : l.length > 1 ? `${l.length} erreurs` : "une erreur";
  box.innerHTML = `<p><b>Pack refusé : ${n}.</b> ${esc(rien)}</p>
    <p>Une IA a écrit ce pack ? Copiez les erreurs, collez-les dans votre conversation avec elle, puis importez les fichiers qu'elle corrige.</p>
    ${boutonIA()}
    <details class="pack-erreurs"${l.length <= 3 ? " open" : ""}><summary>${l.length > 1 ? "Voir les erreurs" : "Voir l'erreur"}</summary>
      <ul>${l.slice(0, VUES).map(uneErreur).join("")}</ul>${l.length > VUES ? `<p class="hint">Les ${VUES} premières sur ${l.length}. « Copier pour l'IA » les donne toutes.</p>` : ""}</details>`;
  brancherIA(box, l);
}

export const boutonIA = () => `<div class="ligne"><button type="button" data-ia>📋 Copier pour l'IA</button></div>`;

/** Branche « Copier pour l'IA » ; sans presse-papiers, le texte s'affiche, prêt à sélectionner. */
export function brancherIA(box, erreurs, accepte = false) {
  const b = $("[data-ia]", box);
  if (b) brancherCopie(b, box, () => texteErreurs(erreurs, accepte));
}

/** Le bouton b copie texte() ; dans box, le texte à copier à la main si le navigateur refuse. */
export function brancherCopie(b, box, texte) {
  b.onclick = async () => {
    const t = texte();
    if (await copier(t)) { toast("Copié : collez-le dans la conversation avec l'IA."); return; }
    let z = $("textarea.pack-copie", box);
    if (!z) {
      z = document.createElement("textarea");
      z.className = "pack-copie"; z.readOnly = true; z.rows = 8; z.setAttribute("aria-label", "Texte pour l'IA");
      b.closest(".ligne").after(z);
    }
    z.value = t; z.focus(); z.select();
    toast("Copie impossible ici : copiez le texte affiché.", true);
  };
}
