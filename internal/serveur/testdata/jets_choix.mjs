// Les jets saisis, les compteurs, les avertissements et les propositions tranchées ailleurs
// (frontend/js/jets-choix.js), lancé par TestJetsChoixJS. Chaque échec s'écrit sur stderr ; code
// de sortie 0 seulement si tout passe.
const { libelleJet, texteRestantes, lignesAvertissements, trancheeAilleurs } = await import(process.argv[2]);
let echecs = 0;
const voir = (quoi, obtenu, attendu) => {
  if (JSON.stringify(obtenu) !== JSON.stringify(attendu)) { echecs++; console.error(`${quoi} : ${JSON.stringify(obtenu)}, attendu ${JSON.stringify(attendu)}`); }
};

// 1. le libellé, le même partout : le total attendu, la formule telle qu'écrite
voir("1d8+2", libelleJet("1d8+2"), "Total du jet (1d8+2)");
voir("1d4", libelleJet("1d4"), "Total du jet (1d4)");
voir("espaces autour", libelleJet(" 2d6-1 "), "Total du jet (2d6-1)");

// 2. les compteurs : ce qui reste, jamais ce qui a servi ; singulier pour 0 ou 1
voir("tout utilisé", texteRestantes(0, 2), "0 / 2 restante");
voir("une", texteRestantes(1, 1), "1 / 1 restante");
voir("rien utilisé", texteRestantes(2, 2), "2 / 2 restantes");
voir("borné", texteRestantes(-1, 2), "0 / 2 restante");

// 3. les avertissements : une ligne chacun, rien s'il n'y en a pas
voir("deux", lignesAvertissements(["PV déjà au maximum", "Effet déjà actif : ne fait que renouveler sa durée"]),
  ["⚠ PV déjà au maximum.", "⚠ Effet déjà actif : ne fait que renouveler sa durée."]);
voir("aucun", lignesAvertissements(undefined), []);

// 4. la fenêtre d'une proposition se ferme quand la liste relue ne la porte plus
const cle = p => `${p.pj}:${p.id}`;
const liste = [{ pj: 4, id: 1 }, { pj: 5, id: 2 }];
voir("toujours en attente", trancheeAilleurs("4:1", liste, { cle }), false);
voir("tranchée ailleurs", trancheeAilleurs("4:3", liste, { cle }), true);
voir("liste vide", trancheeAilleurs("4:1", [], { cle }), true);
voir("aucune fenêtre", trancheeAilleurs(null, [], { cle }), false);
voir("décision du MJ en cours", trancheeAilleurs("4:3", liste, { cle, enCours: true }), false);

if (echecs) process.exit(1);
