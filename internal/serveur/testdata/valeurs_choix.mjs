// La mise en évidence d'une valeur de la feuille (frontend/js/valeurs-choix.js), lancé par
// TestValeursChoixJS. Chaque échec s'écrit sur stderr ; code de sortie 0 seulement si tout passe.
const { touchee, ligneSomme } = await import(process.argv[2]);
let echecs = 0;
const voir = (quoi, obtenu, attendu) => {
  if (JSON.stringify(obtenu) !== JSON.stringify(attendu)) { echecs++; console.error(`${quoi} : ${JSON.stringify(obtenu)}, attendu ${JSON.stringify(attendu)}`); }
};
const venin = { cible: "FOR", valeur: -2, actif: 1, effet: "Venin de Gorgelame" };
const potion = { cible: "FOR", valeur: 2, actif: 2, effet: "Potion de renfort" };

// 1. touchée : un bonus non nul, ou des effets qui s'annulent ; rien sinon
voir("bonus", touchee(2, [potion]), true);
voir("effets qui s'annulent", touchee(0, [venin, potion]), true);
voir("rien", touchee(0, []), false);
voir("rien du tout", touchee(undefined, undefined), false);

// 2. le survol quand la somme fait 0 : chaque terme avec son origine
voir("somme nulle", ligneSomme("FOR", 15, [venin, potion], d => d.effet), "FOR 15 = 15 − 2 Venin de Gorgelame + 2 Potion de renfort");

if (echecs) process.exit(1);
