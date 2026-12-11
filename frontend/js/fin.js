// La fin d'un PJ (mort ou parti) : conditions d'affichage des champs (« si » du schéma), libellés
// adaptés au statut, et le dialogue que le MJ ouvre quand un PJ meurt ou part (fiche, bilan d'un
// combat). Rien n'y est imposé : « Plus tard » ferme sans rien noter, pas même la mort. Ce que fait
// chaque bouton se décide et s'exécute dans fin-choix.js (testé).
import { $, esc, api, toast, dialogue } from "./ui.js";
import { typeDe } from "./schema.js";
import { selecteur, saisieDate, completerLiens, hauteurAuto } from "./composants.js";
import { proposerPartage, actionFin, executerFin, passeAFin } from "./fin-choix.js";

/** Les données de partage d'une fiche pour proposerPartage (fin-choix.js), le statut d'origine compris. */
export const contextePartage = (f, statut, avant = f.data?.statut) =>
  ({ avant, statut, partage: !!f.partage, serveur: !!window.cofAcces?.serveur, lectureSeule: !!window.cofAcces?.lecture_seule });

/** Le champ c s'affiche-t-il pour ces données (attribut « si » du schéma) ? */
export function visibleSi(c, data) {
  return !c.si || c.si.valeurs.includes(data?.[c.si.champ]);
}

/** Les mots de la fin, selon le statut du PJ. */
export function motsFin(statut) {
  return statut === "parti" ? { groupe: "Départ", de: "du départ", titre: "Départ de" } : { groupe: "Mort", de: "de la mort", titre: "Mort de" };
}

/** Le nom d'un champ ou d'un groupe de la fin, adapté au statut (« Date de la mort », « Départ »). */
export function nomAdapte(nom, statut) {
  if (!statut || !["mort", "parti"].includes(statut)) return nom;
  const m = motsFin(statut);
  return nom === "Fin" ? m.groupe : nom.replace("de la fin", m.de);
}

/** La dernière séance d'une campagne (jouée de préférence, la plus récente), ou null. */
export async function derniereSeance(campagne) {
  if (!campagne) return null;
  try {
    const l = await api("GET", `/api/entites?type=seance&campagne=${campagne}&limite=200`);
    const cle = s => s.carte?.date_reelle || "";
    const tri = [...l].sort((a, b) => cle(b).localeCompare(cle(a)) || b.id - a.id);
    const aujourdhui = new Date().toISOString().slice(0, 10);
    return tri.find(s => s.carte?.statut === "jouée") || tri.find(s => cle(s) && cle(s) <= aujourdhui) || null;
  } catch { return null; }
}

/**
 * Le dialogue de la fin d'un PJ. pj : la fiche (avec data, refs, modifie). statut : le statut à
 * poser ("mort" ou "parti"), s'il ne l'est pas encore. seance : la séance proposée (sa fiche
 * {id, nom}), sinon la dernière de sa campagne. apres() : rappelée une fois enregistré.
 */
export async function dialogueFin(pj, { statut = pj.data?.statut, seance = null, apres } = {}) {
  const champs = Object.fromEntries(typeDe("pj").champs.filter(c => c.cle.startsWith("fin_")).map(c => [c.cle, c]));
  if (!champs.fin_date || !champs.fin_seance || !champs.fin_circonstance) return;
  const m = motsFin(statut);
  const camp = Array.isArray(pj.data?.campagne) ? pj.data.campagne[0] : pj.data?.campagne;
  const refs = { ...(pj.refs || {}) };
  if (seance?.id) refs[seance.id] ||= { id: seance.id, nom: seance.nom, type: "seance" };
  let preset = pj.data?.fin_seance || seance?.id || 0;
  if (!preset) {
    const s = await derniereSeance(camp);
    if (s) { preset = s.id; refs[s.id] = s; }
  }
  const { voile, fermer } = dialogue(`${m.titre} ${pj.nom}`, `
    <p class="hint">Facultatif : ce que les joueurs en verront au ${statut === "parti" ? "registre des Partis" : "Cimetière"}.
      ${passeAFin(pj.data?.statut, statut) ? `« Plus tard » ne note rien, pas même ${statut === "parti" ? "son départ" : "sa mort"}.` : "« Plus tard » ne change rien à la fiche."}</p>
    <div class="champ"><label class="champ" for="fin-date-j"><span>${esc(nomAdapte(champs.fin_date.nom, statut))} <small>au calendrier du monde</small></span></label><div id="fin-date"></div></div>
    <div class="champ"><label class="champ"><span>${esc(nomAdapte(champs.fin_seance.nom, statut))}</span></label><div id="fin-seance"></div></div>
    <label class="champ"><span>${esc(champs.fin_circonstance.nom)} <small>${esc(champs.fin_circonstance.aide || "")}</small></span><textarea id="fin-circ" spellcheck="true">${esc(pj.data?.fin_circonstance || "")}</textarea></label>
    ${proposerPartage(contextePartage(pj, statut)) ? casePartage() : ""}
    <div class="ligne"><button class="primary" id="fin-ok">Enregistrer</button><span style="flex:1"></span><button class="ghost" id="fin-plus-tard">Plus tard</button></div>`,
    { piege: true, classe: "dialogue-fin" });
  const date = saisieDate($("#fin-date", voile), pj.data?.fin_date);
  $("#fin-date input", voile).id = "fin-date-j";
  const sel = selecteur($("#fin-seance", voile), { cibles: ["seance"], multiple: false, valeur: preset || null, refs });
  const ta = $("#fin-circ", voile);
  hauteurAuto(ta); completerLiens(ta);
  // les deux boutons passent par actionFin et executerFin (fin-choix.js) : « Plus tard » ne fait rien
  const clic = async bouton => {
    const action = actionFin({ bouton, avant: pj.data?.statut, statut, partager: $("#fin-partager", voile)?.checked,
      details: { fin_date: date.valeur(), fin_seance: sel.valeur() || null, fin_circonstance: ta.value.trim() || null } });
    const r = await executerFin(action, { statut, fermer, ...ecrituresFin(pj.id) });
    if (r === "fait") { window.dispatchEvent(new Event("cof-change")); apres?.(); }
  };
  $("#fin-plus-tard", voile).onclick = () => clic("plus-tard");
  $("#fin-ok", voile).onclick = () => clic("enregistrer");
}

/** Les écritures de executerFin (fin-choix.js) pour la fiche id : la fiche, son partage, le message. */
export const ecrituresFin = id => ({
  ecrire: data => api("PATCH", "/api/entites/" + id, { data }),
  partager: () => api("POST", `/api/entites/${id}/partage`, { partage: true }),
  dire: (texte, erreur) => toast(texte, erreur),
});

/** La case du partage, cochée par défaut (le MJ la décoche s'il veut). */
export const casePartage = () =>
  `<label class="ligne pleine"><input type="checkbox" id="fin-partager" checked> Partager sa fiche avec les joueurs <small class="hint">pour qu'ils le retrouvent dans leur Mémoire</small></label>`;
