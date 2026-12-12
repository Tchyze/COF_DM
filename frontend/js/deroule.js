// « 📖 Déroulé » : la fiche d'une séance lue comme un livre, en plein écran (vue du MJ seulement).
// Le champ « deroule » (réservé au MJ) est rendu par md.js puis mis en forme (deroule-forme.js) :
// titres de scène, encadrés à lire aux joueurs, répliques des PNJ. À côté : le résumé, la date en
// jeu, les PNJ rencontrés, les lieux et les quêtes de la séance. Lecture seule ; Échap ferme.
import { esc } from "./ui.js";
import { vignette, texteDate } from "./schema.js";
import { rendu, inline, resolveur } from "./md.js";
import { miseEnForme } from "./deroule-forme.js";

/** Les fiches désignées par un champ Refs de la séance, connues de f.refs. */
const fichesDe = (f, cle) => [].concat(f.data?.[cle] || []).map(id => f.refs?.[id]).filter(Boolean);

function liste(titre, fiches, avecVignette) {
  if (!fiches.length) return "";
  return `<section><h3>${esc(titre)}</h3><ul class="deroule-fiches">${fiches.map(x => `<li><a href="#/f/${x.id}">${avecVignette ? vignette(x, 34) : ""}<span>${esc(x.nom)}</span></a></li>`).join("")}</ul></section>`;
}

function colonne(f, res) {
  const date = f.dates?.date_jeu || texteDate(f.data?.date_jeu);
  const fin = f.dates?.date_jeu_fin || texteDate(f.data?.date_jeu_fin);
  const campagne = f.refs?.[f.data?.campagne];
  return `<aside class="deroule-colonne">
    ${f.data?.resume ? `<section><h3>En quelques mots</h3><div class="deroule-resume">${inline(f.data.resume, res)}</div></section>` : ""}
    ${date ? `<section><h3>Date en jeu</h3><p>${esc(date)}${fin ? ` — ${esc(fin)}` : ""}</p></section>` : ""}
    ${campagne ? `<section><h3>Campagne</h3><p><a href="#/f/${campagne.id}">${esc(campagne.nom)}</a></p></section>` : ""}
    ${liste("PNJ rencontrés", fichesDe(f, "pnj"), true)}
    ${liste("Lieux", fichesDe(f, "lieux"), true)}
    ${liste("Quêtes", fichesDe(f, "quetes"), false)}
  </aside>`;
}

/** Ouvre le déroulé de la séance f (fiche lue par GET /api/entites/{id}). */
export function ouvrirDeroule(f) {
  const res = resolveur(f.mentions);
  const texte = String(f.data?.deroule || "").trim();
  const avant = document.activeElement;
  const voile = document.createElement("div");
  voile.className = "deroule-voile";
  voile.innerHTML = `<div class="deroule" role="dialog" aria-modal="true" aria-label="Déroulé : ${esc(f.nom)}">
    <header class="deroule-barre">
      <span class="deroule-surtitre">Déroulé de la séance</span>
      <button type="button" class="deroule-fermer" aria-label="Fermer le déroulé" title="Fermer (Échap)">✕</button>
    </header>
    <div class="deroule-page">
      ${colonne(f, res)}
      <article class="deroule-texte">
        <h1>${esc(f.nom)}</h1>
        ${texte ? miseEnForme(rendu(texte, res))
          : `<p class="deroule-vide">Le déroulé de cette séance est vide. <a href="#/f/${f.id}/modifier">Modifier la fiche</a> pour l'écrire, dans le champ « Déroulé » : <code>## scène</code>, <code>&gt; texte à lire aux joueurs</code>, <code>[[PNJ]] : « réplique »</code>.</p>`}
      </article>
    </div>
  </div>`;
  document.body.append(voile);
  document.documentElement.classList.add("deroule-ouvert"); // la page dessous ne défile plus

  const fermer = () => {
    voile.remove();
    document.documentElement.classList.remove("deroule-ouvert");
    removeEventListener("hashchange", fermer);
    if (avant?.isConnected) avant.focus();
  };
  voile.querySelector(".deroule-fermer").onclick = fermer;
  addEventListener("hashchange", fermer); // un lien suivi (fiche, modifier) ferme le livre
  voile.onkeydown = e => {
    if (e.key === "Escape") { e.stopPropagation(); fermer(); }
    if (e.key === "Tab") { // le focus reste dans le livre
      const l = [...voile.querySelectorAll("a[href],button")].filter(x => x.getClientRects().length);
      if (!l.length) return;
      if (e.shiftKey && document.activeElement === l[0]) { e.preventDefault(); l[l.length - 1].focus(); }
      else if (!e.shiftKey && document.activeElement === l[l.length - 1]) { e.preventDefault(); l[0].focus(); }
    }
  };
  voile.querySelector(".deroule-fermer").focus();
  return fermer;
}
