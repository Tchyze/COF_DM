// Les jets saisis et les propositions tranchées ailleurs (frontend/js/jets-choix.js), lancé par
// TestJetsChoixJS. Chaque échec s'écrit sur stderr ; code de sortie 0 seulement si tout passe.
const { formuleLisible, libelleJet, trancheeAilleurs } = await import(process.argv[2]);
let echecs = 0;
const voir = (quoi, obtenu, attendu) => {
  if (JSON.stringify(obtenu) !== JSON.stringify(attendu)) { echecs++; console.error(`${quoi} : ${JSON.stringify(obtenu)}, attendu ${JSON.stringify(attendu)}`); }
};

// 1. le libellé dit qu'on saisit le total, avec la formule lisible
voir("1d8+2", libelleJet("1d8+2"), "Total du jet (1d8 + 2)");
voir("1d4", libelleJet("1d4"), "Total du jet (1d4)");
voir("2d6-1", formuleLisible("2d6-1"), "2d6 − 1");
voir("espaces", formuleLisible(" 1d6 +  1d4 + 3 "), "1d6 + 1d4 + 3");
voir("déjà lisible", formuleLisible("1d8 + 2"), "1d8 + 2");

// 2. la fenêtre d'une proposition se ferme quand la liste relue ne la porte plus
const cle = p => `${p.pj}:${p.id}`;
const liste = [{ pj: 4, id: 1 }, { pj: 5, id: 2 }];
voir("toujours en attente", trancheeAilleurs("4:1", liste, { cle }), false);
voir("tranchée ailleurs", trancheeAilleurs("4:3", liste, { cle }), true);
voir("liste vide", trancheeAilleurs("4:1", [], { cle }), true);
voir("aucune fenêtre", trancheeAilleurs(null, [], { cle }), false);
voir("décision du MJ en cours", trancheeAilleurs("4:3", liste, { cle, enCours: true }), false);

if (echecs) process.exit(1);
