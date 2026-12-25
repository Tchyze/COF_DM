// Ce que la table voit d'un combat, tiré de l'état complet que reçoit la fenêtre du MJ : sans page, pour
// être vérifié sous node (internal/serveur/testdata/hors_cof.mjs). visibles : les ressources que le pack
// met sur l'afficheur (combat.afficheur de GET /api/pack).

const etatsDe = c => Object.keys(c.etats || {}).sort((a, b) => a.localeCompare(b, "fr"));
const tombe = c => c.pv <= 0;
// effets temporaires : leur origine (« effet » s'il est caché) et les rounds restants, jamais leurs valeurs (comme pour les joueurs)
const effetsDe = c => (c.effets || []).map(e => {
  const nom = e.cache ? "effet" : e.origine; // caché : ni son nom, ni ses valeurs
  return `✦ ${nom}${e.duree?.genre === "rounds" && e.restant > 0 ? ` (${e.restant} r.)` : ""}`;
});

/** La place d'un combattant, réduite à ce qui s'affiche : jamais les PV d'un adversaire ou d'un allié. */
export function vueCombattant(c, i, st, visibles) {
  const pj = c.camp === "pj", creature = c.ref?.kind === "monstre", alias = (c.alias || "").trim();
  return {
    id: c.id,
    nom: alias || c.nom,
    camp: c.camp,
    fiche: !alias && c.ref && (c.ref.kind === "pj" || c.ref.kind === "pnj") ? c.ref.id : 0,
    courant: i === st.tour,
    tombe: tombe(c),
    etats: etatsDe(c),
    effets: effetsDe(c),
    pv: pj ? { n: Math.max(0, c.pv), max: c.pvMax } : null,
    // les ressources que le pack met sur l'afficheur, et elles seules ; jamais les jauges d'une créature, même passée du côté des PJ
    ressources: pj && !creature ? visibles.map(r => [r.nom || r.cle, c.ressources?.[r.cle]]).filter(([, r]) => r?.max > 0).map(([nom, r]) => ({ nom, n: Math.max(0, r.actuel || 0), max: r.max })) : [],
  };
}

// Ce que la table ne voit pas : un combattant caché, un sbire tombé.
const invisible = c => !c || c.cache || (c.sbire && c.camp !== "pj" && tombe(c));

/** L'ordre d'initiative tel que la table le voit, et qui joue ensuite (le premier encore debout).
 * Le tour d'un combattant invisible ne désigne personne. */
export function vueOrdre(st, visibles = []) {
  const ordre = st.ordre.map((id, i) => !invisible(st.cbts[id]) && vueCombattant(st.cbts[id], i, st, visibles)).filter(Boolean);
  const cur = ordre.findIndex(p => p.courant);
  let suivant = null;
  if (cur >= 0) {
    for (let k = 1; k < ordre.length; k++) {
      const p = ordre[(cur + k) % ordre.length];
      if (!p.tombe) { suivant = p; break; }
    }
  }
  return { ordre, courant: ordre[cur] || null, suivant };
}

/** Les jets que la table voit, du plus ancien au plus récent : jamais un jet caché, ni ce que le serveur
 * réserve au MJ (« prive »). Seuls ces champs partent à l'affichage. */
export function vueJets(l) {
  return (l || []).filter(j => !j.cache).map(j => ({ id: j.id, remplace: j.remplace || 0, qui: j.qui, libelle: j.libelle || "", detail: j.detail || "",
    total: j.sans_total ? null : j.total, juge: !!j.test?.juge, des: j.test?.des || [], palier: j.test?.palier || "", reussi: j.test?.reussi ?? null,
    resultats: j.test?.resultats || [], table: j.table ? { plage: j.table.plage, texte: j.table.texte } : null }));
}
/** Les réserves de la table montrées aux joueurs. */
export const vueReservesTable = l => (l || []).filter(r => r.visible === true).map(r => ({ nom: r.nom, valeur: r.valeur, max: r.max }));
