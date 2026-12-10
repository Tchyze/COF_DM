// La fin d'un PJ (mort ou parti) : conditions d'affichage des champs (« si » du schéma), libellés
// adaptés au statut, et le dialogue que le MJ ouvre quand un PJ meurt ou part (fiche, bilan d'un
// combat). Rien n'y est imposé : « Plus tard » laisse les champs vides.
import { $, esc, api, toast, dialogue } from "./ui.js";
import { typeDe } from "./schema.js";
import { selecteur, saisieDate, completerLiens, hauteurAuto } from "./composants.js";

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
 * poser ("mort" ou "parti"), s'il ne l'est pas encore. seance : la séance proposée (id), sinon la
 * dernière de sa campagne. apres() : rappelée une fois enregistré.
 */
export async function dialogueFin(pj, { statut = pj.data?.statut, seance = 0, apres } = {}) {
  const champs = Object.fromEntries(typeDe("pj").champs.filter(c => c.cle.startsWith("fin_")).map(c => [c.cle, c]));
  if (!champs.fin_date || !champs.fin_seance || !champs.fin_circonstance) return;
  const m = motsFin(statut);
  const camp = Array.isArray(pj.data?.campagne) ? pj.data.campagne[0] : pj.data?.campagne;
  const refs = { ...(pj.refs || {}) };
  let preset = pj.data?.fin_seance || seance || 0;
  if (!preset) {
    const s = await derniereSeance(camp);
    if (s) { preset = s.id; refs[s.id] = s; }
  }
  const { voile, fermer } = dialogue(`${m.titre} ${pj.nom}`, `
    <p class="hint">Facultatif : ce que les joueurs en verront au ${statut === "parti" ? "registre des Partis" : "Cimetière"}. Vous pourrez le compléter plus tard sur la fiche.</p>
    <div class="champ"><label class="champ" for="fin-date-j"><span>${esc(nomAdapte(champs.fin_date.nom, statut))} <small>au calendrier du monde</small></span></label><div id="fin-date"></div></div>
    <div class="champ"><label class="champ"><span>${esc(nomAdapte(champs.fin_seance.nom, statut))}</span></label><div id="fin-seance"></div></div>
    <label class="champ"><span>${esc(champs.fin_circonstance.nom)} <small>${esc(champs.fin_circonstance.aide || "")}</small></span><textarea id="fin-circ" spellcheck="true">${esc(pj.data?.fin_circonstance || "")}</textarea></label>
    ${proposerPartage(pj) ? `<label class="ligne"><input type="checkbox" id="fin-partager" checked> Partager sa fiche avec les joueurs <small class="hint">pour qu'ils le retrouvent ${statut === "parti" ? "parmi les Partis" : "au Cimetière"}</small></label>` : ""}
    <div class="ligne"><button class="primary" id="fin-ok">Enregistrer</button><span style="flex:1"></span><button class="ghost" id="fin-plus-tard">Plus tard</button></div>`,
    { piege: true, classe: "dialogue-fin" });
  const date = saisieDate($("#fin-date", voile), pj.data?.fin_date);
  $("#fin-date input", voile).id = "fin-date-j";
  const sel = selecteur($("#fin-seance", voile), { cibles: ["seance"], multiple: false, valeur: preset || null, refs });
  const ta = $("#fin-circ", voile);
  hauteurAuto(ta); completerLiens(ta);
  // enregistrer : la fin (ou, « Plus tard », le seul statut s'il change), et le partage si coché
  const enregistrer = async data => {
    try {
      if (Object.keys(data).length) await api("PATCH", "/api/entites/" + pj.id, { data });
      if ($("#fin-partager", voile)?.checked) await api("POST", `/api/entites/${pj.id}/partage`, { partage: true });
      toast(statut === "parti" ? "Départ noté." : "Mort notée.");
      window.dispatchEvent(new Event("cof-change"));
      fermer();
      apres?.();
    } catch (e) { toast(e.message, true); }
  };
  $("#fin-plus-tard", voile).onclick = () => {
    if (statut === pj.data?.statut && !$("#fin-partager", voile)?.checked) { fermer(); return; }
    enregistrer(statut === pj.data?.statut ? {} : { statut });
  };
  $("#fin-ok", voile).onclick = () => enregistrer({ statut, fin_date: date.valeur(), fin_seance: sel.valeur() || null, fin_circonstance: ta.value.trim() || null });
}

/** Proposer de partager la fiche (sur un serveur, où le MJ choisit ce que voient les joueurs). */
export function proposerPartage(f) {
  return !!window.cofAcces?.serveur && !window.cofAcces.lecture_seule && !f.partage;
}
