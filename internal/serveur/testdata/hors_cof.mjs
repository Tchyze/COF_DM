// L'afficheur de table avec un pack étranger (frontend/js/afficheur-vue.js), lancé par TestCombatHorsCOF
// sur l'état d'un vrai combat. Chaque échec s'écrit sur stderr ; code de sortie 0 seulement si tout passe.
import { readFileSync } from "node:fs";
const { vueOrdre } = await import(process.argv[2]);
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
if (echecs) process.exit(1);
