// L'afficheur de table avec un pack étranger (frontend/js/afficheur-vue.js), lancé par TestCombatHorsCOF
// sur l'état d'un vrai combat. Chaque échec s'écrit sur stderr ; code de sortie 0 seulement si tout passe.
import { readFileSync } from "node:fs";
const { vueJets, vueOrdre, vueReservesTable } = await import(process.argv[2]);
const { etat, afficheur } = JSON.parse(readFileSync(process.argv[3], "utf8"));
let echecs = 0;
const voir = (quoi, obtenu, attendu) => {
  if (JSON.stringify(obtenu) !== JSON.stringify(attendu)) { echecs++; console.error(`${quoi} : ${JSON.stringify(obtenu)}, attendu ${JSON.stringify(attendu)}`); }
};
const { ordre, courant, suivant } = vueOrdre(etat, afficheur);
const seve = ordre.find(p => p.nom === "Sève"), automate = ordre.find(p => p.nom === "Automate");
voir("combattants vus (le caché n'y est pas)", ordre.map(p => p.nom), ["Sève", "Automate"]);
voir("qui joue", [courant?.nom, suivant?.nom], ["Automate", "Sève"]);
voir("vie du PJ", seve?.pv, { n: 10, max: 18 });
voir("la seule ressource que le pack montre", seve?.ressources, [{ nom: "Flux", n: 6, max: 6 }]);
voir("sans indication du pack, la vie seule", vueOrdre(etat).ordre[0].ressources, []);
voir("l'adversaire, sans aucun chiffre", [automate?.pv, automate?.ressources], [null, []]);
voir("rien d'autre d'un combattant", Object.keys(automate || {}), ["id", "nom", "camp", "fiche", "courant", "tombe", "etats", "effets", "pv", "ressources"]);
// les jets : jamais un jet caché, ni ce que le serveur réserve au MJ
const jets = vueJets([{ id: 1, qui: "MJ", total: 3, cache: true, detail: "SECRET" },
  { id: 2, qui: "Sève", sans_total: true, total: 9, detail: "", remplace: 1, prive: { vue: { palier: "SECRET", seuil: 7 }, effets: [{ jauge: "SECRET" }], tirage: { texte: "SECRET" } },
    test: { juge: true, seuil: 7, des: [], resultats: ["Lueurs 2"], effets: ["SECRET +1"] } }]);
voir("les jets de la table", jets, [{ id: 2, remplace: 1, qui: "Sève", libelle: "", detail: "", total: null, juge: true, des: [], palier: "", reussi: null, resultats: ["Lueurs 2"], table: null }]);
voir("les réserves de la table", vueReservesTable([{ cle: "a", nom: "SECRET", valeur: 2, max: 9 }, { cle: "b", nom: "Élan", valeur: 1, max: 5, visible: true }]), [{ nom: "Élan", valeur: 1, max: 5 }]);
if (echecs) process.exit(1);
