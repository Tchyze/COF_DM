// Le catalogue d'équipement du jeu (règles et extras) : la liste avec recherche, pour en copier un objet sur
// une feuille (MJ) ou le retirer du catalogue. Rien ne relie ensuite une feuille au catalogue.
import { $, esc, api, toast, armer, dialogue } from "./ui.js";
import { lirePack, textePieces, monnaiesEnVigueur, nomCible, montantBonus } from "./regles.js";
import { texteDm, texteValeurs } from "./degats.js";
import { texteUtilisation } from "./effets.js";

const VUES = 100;
const sansAccents = s => String(s ?? "").normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();
const signe = n => (n >= 0 ? "+" : "−") + Math.abs(n);

/** « DEF +1, Mêlée 1d6 » (non échappé) : les chiffres d'un objet ou d'une ligne d'inventaire. */
export function texteChiffres(o, p) {
  const nomArme = t => p?.attaques?.find(a => a.cle === t)?.nom || t;
  const a = o.arme;
  return [...(o.bonus || []).map(b => `${nomCible(b.cible, p)}${montantBonus(b.cible, b.valeur)}`),
    a && `${nomArme(a.type)}${a.dm || a.parts?.length ? ` ${texteDm(a.dm, a, a.type, p)}` : ""}${a.mod ? ` ${signe(a.mod)}` : ""}${a.bonus_dm ? `, DM ${signe(a.bonus_dm)}` : ""}${a.portee ? ` · ${a.portee}` : ""}${texteValeurs(a, p) ? ` · ${texteValeurs(a, p)}` : ""}`].filter(Boolean).join(", ");
}

/** La copie d'un objet du catalogue, prête à être une ligne d'inventaire : la description passe en notes. */
export function ligneDuCatalogue(o) {
  const notes = (o.description || "").replace(/\s+/g, " ").trim();
  return structuredClone({ nom: o.nom, quantite: 1, emplacement: o.emplacement || "", bonus: o.bonus, arme: o.arme, utilisation: o.utilisation,
    notes: [...notes].length <= 2000 ? notes : "" });
}

/** Ouvre le catalogue. ajouter(objet) : un clic copie l'objet (le dialogue reste ouvert). retirer : le MJ
 *  peut ôter un objet du catalogue. ferme(aChange) : à la fermeture. */
export async function ouvrirCatalogue({ ajouter, retirer = false, ferme } = {}) {
  const [{ objets }, p, emplacements] = await Promise.all([api("GET", "/api/pack/equipement"), lirePack(), api("GET", "/api/emplacements").catch(() => [])]);
  const categories = [...new Set(objets.map(o => o.categorie).filter(Boolean))].sort((a, b) => a.localeCompare(b, "fr"));
  const { voile, fermer } = dialogue(ajouter ? "Ajouter du catalogue" : "Équipement du jeu", `
    ${ajouter ? `<p class="hint">Un clic ajoute une copie sur la feuille : vous pouvez ensuite la modifier, et en ajouter d'autres.</p>`
      : retirer ? `<p class="hint">Retirer un objet du catalogue ne change pas les feuilles : elles gardent leur copie.</p>` : ""}
    <div class="ligne cat-filtres"><input type="search" data-cherche placeholder="Chercher : nom, catégorie, source" aria-label="Chercher dans le catalogue">
      ${categories.length ? `<select data-categorie aria-label="Catégorie"><option value="">Toutes les catégories</option>${categories.map(c => `<option>${esc(c)}</option>`).join("")}</select>` : ""}</div>
    <p class="hint" data-compte role="status"></p>
    <div class="cat-liste" data-liste></div>
    <p class="cat-dit" data-dit role="status"></p>
    <div class="ligne"><button type="button" data-fermer>Fermer</button></div>`, { piege: true, bloque: true, classe: "boite-catalogue" });
  const cherche = $("[data-cherche]", voile), categorie = $("[data-categorie]", voile), liste = $("[data-liste]", voile);
  let change = false, ajoutes = 0;
  const clore = () => { fermer(); ferme?.(change); };
  $("[data-fermer]", voile).onclick = clore;
  voile.addEventListener("keydown", e => { if (e.key === "Escape") { e.stopPropagation(); clore(); } });
  voile.addEventListener("click", e => { if (e.target === voile) clore(); });

  const nomEmplacement = c => emplacements.find(e => e.cle === c)?.nom || c;
  const fiche = o => {
    const prix = textePieces(o.prix, monnaiesEnVigueur()), chiffres = texteChiffres(o, p);
    const livre = [o.livre, o.page ? `p. ${o.page}` : ""].filter(Boolean).join(" ");
    const details = [o.categorie, o.emplacement && nomEmplacement(o.emplacement), prix && `Prix : ${prix}`].filter(Boolean).join(" · ");
    return `<span class="cat-nom"><b>${esc(o.nom)}</b>${o.source ? ` <span class="badge">${esc(o.source)}</span>` : ""}</span>
      ${details ? `<span class="hint">${esc(details)}</span>` : ""}
      ${chiffres ? `<span>${esc(chiffres)}</span>` : ""}
      ${o.utilisation ? `<span class="hint">⚗ ${esc(texteUtilisation(o.utilisation, p?.repos))}</span>` : ""}
      ${o.description ? `<span class="hint">${esc(o.description)}</span>` : ""}
      ${livre ? `<span class="hint">${esc(livre)}</span>` : ""}`;
  };
  let vus = [];
  const peindre = () => {
    const mots = sansAccents(cherche.value).split(/\s+/).filter(Boolean), cat = categorie?.value || "";
    const trouves = objets.filter(o => (!cat || o.categorie === cat) && (t => mots.every(m => t.includes(m)))(sansAccents(`${o.nom} ${o.categorie || ""} ${o.source || ""}`)));
    vus = trouves.slice(0, VUES);
    $("[data-compte]", voile).textContent = `${trouves.length} objet${trouves.length > 1 ? "s" : ""}${trouves.length > VUES ? ` : les ${VUES} premiers sont montrés, ${trouves.length - VUES} restent. Précisez la recherche.` : ""}`;
    liste.innerHTML = vus.map((o, i) => ajouter ? `<button type="button" class="cat-ligne" data-i="${i}">${fiche(o)}</button>`
      : `<div class="cat-ligne" data-i="${i}"><div class="cat-corps">${fiche(o)}</div>${retirer ? `<button type="button" class="danger petit" data-retirer aria-label="Retirer « ${esc(o.nom)} » du catalogue">Retirer</button>` : ""}</div>`).join("")
      || `<p class="vide">Aucun objet ne correspond.</p>`;
    liste.querySelectorAll("[data-retirer]").forEach(b => {
      const o = vus[+b.closest("[data-i]").dataset.i];
      armer(b, "Confirmer", async () => {
        try {
          await api("DELETE", `/api/pack/equipement?${new URLSearchParams({ extra: o.extra || "", ident: o.ident })}`);
          objets.splice(objets.indexOf(o), 1);
          change = true;
          toast(`« ${o.nom} » retiré du catalogue.`);
          peindre(); cherche.focus();
        } catch (e) { toast(e.message, true); }
      });
    });
  };
  if (ajouter) liste.onclick = e => {
    const b = e.target.closest("[data-i]");
    if (!b) return;
    const o = vus[+b.dataset.i];
    ajouter(o);
    $("[data-dit]", voile).textContent = `« ${o.nom} » ajouté (${++ajoutes} au total). Enregistrez la feuille pour valider.`;
  };
  cherche.oninput = peindre;
  if (categorie) categorie.onchange = peindre;
  peindre();
  cherche.focus();
}
