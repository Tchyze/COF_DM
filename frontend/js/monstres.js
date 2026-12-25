// Monstres du bestiaire de l'univers : lecture et bloc de profil.
import { api, esc } from "./ui.js";
import { texteZone } from "./zone.js";
import { lirePack, caracsMonstre, profilMonstre, propre, reglesCombat, texteJauges } from "./regles.js";
import { textePertes } from "./demandes.js";
import { texteDm, texteResistances, texteValeurs } from "./degats.js";

let liste = null, lue = 0;
/** Le bestiaire, relu au plus toutes les cinq secondes (plusieurs sélecteurs le demandent à la fois). */
export function listerMonstres() {
  if (!liste || Date.now() - lue > 5000) {
    lue = Date.now();
    liste = api("GET", "/api/bestiaire").catch(e => { liste = null; throw e; });
  }
  return liste;
}
export const lireMonstre = async id => (await Promise.all([api("GET", "/api/bestiaire/" + id), lirePack()]))[0];

export const signe = n => (n >= 0 ? "+" : "−") + Math.abs(n);
export const nc = n => (n === 0.5 ? "½" : String(n ?? 0).replace(".", ","));
export const libelleMonstre = m => m.nom + (m.nc != null ? ` · NC ${nc(m.nc)}` : "");

/** Bloc de profil d'un monstre. */
export function blocMonstre(m) {
  const att = (m.attaques || []).map(a => `<li><b>${esc(a.nom)}</b> ${signe(a.bonus || 0)}${a.dm || a.parts?.length ? `, DM ${esc(texteDm(a.dm, a, a.type))}` : ""}${texteValeurs(a) ? `, ${esc(texteValeurs(a))}` : ""}${a.zone ? ` · ${esc(texteZone(a.zone))}` : ""}${a.notes ? ` <span class="hint">${esc(a.notes)}</span>` : ""}</li>`).join("");
  return `<div class="bloc-combat">
    <div class="ligne" style="gap:6px 14px">
      <span><b>NC</b> ${nc(m.nc)}</span>${profilMonstre(m).map(([n, v]) => `<span><b>${esc(n)}</b> ${esc(v)}</span>`).join("")}
      <span class="hint">${esc(m.categorie || "")} · ${esc(m.taille || "")}${m.source === "officiel" ? " · officiel" : ""}</span>
    </div>
    <div class="carac">${caracsMonstre(m.valeurs).map(([k, n, cle]) => `<span><small>${esc(n)}</small>${signe(propre(m.valeurs, cle) || 0)}${(m.superieures || []).includes(k) ? "*" : ""}</span>`).join("")}</div>
    ${att ? `<ul class="attaques">${att}</ul>` : ""}
    ${texteJauges(m) ? `<p class="dg-eff"><b>Jauges</b> ${esc(texteJauges(m))}</p>` : ""}
    ${m.resistances?.length ? `<p class="dg-eff"><b>Résistances</b> ${esc(texteResistances(m.resistances))}</p>` : ""}
    ${textePertes(m.pertes, reglesCombat()).map(t => `<p class="hint">${esc(t)}</p>`).join("")}
    ${m.capacites ? `<p class="hint" style="white-space:pre-line">${esc(m.capacites)}</p>` : ""}
  </div>`;
}
