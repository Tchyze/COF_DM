// Les jets saisis, les compteurs, les avertissements et les propositions tranchées ailleurs
// (frontend/js/jets-choix.js), lancé par TestJetsChoixJS. Chaque échec s'écrit sur stderr ; code
// de sortie 0 seulement si tout passe.
const { libelleJet, texteRestantes, lignesAvertissements, trancheeAilleurs, desASaisir, lireDes, variantesAnnulees, aideDepense } = await import(process.argv[2]);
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

// 5. les vrais dés à saisir, variantes comprises
const d = (nombre, faces, garder) => ({ nombre, faces, ...(garder ? { garder: { quoi: "haut", nombre: garder } } : {}) });
const jet = { des: [d("1", "20")], sens: "au_plus", variantes: [{ cle: "plus", nom: "Plus", des: [d("2", "20", "1")], annule: ["moins"] }, { cle: "moins", des: [d("3", "6")] }, { cle: "rang", des: [d("rang", "6")] }] };
voir("un dé", desASaisir(jet), { n: 1, faces: 20 });
voir("le dé gardé", desASaisir(jet, ["plus"]), { n: 1, faces: 20 });
voir("trois dés", desASaisir(jet, ["moins"]), { n: 3, faces: 6 });
voir("nombre par formule", desASaisir(jet, ["rang"]), { n: 0, faces: 6 });
voir("total d'une poignée", desASaisir({ des: [d("3", "6")], saisie: "total" }), { n: 1, faces: 0 });
voir("chaque dé", desASaisir({ des: [d("1", "10")], saisie: "chaque" }), { n: 0, faces: 10 });
voir("pas de jet", desASaisir(undefined), { n: 0, faces: 0 });
voir("dés lus", [lireDes("12"), lireDes(" 3, 4 5"), lireDes(""), lireDes("d6"), lireDes("1.5")], [[12], [3, 4, 5], null, null, null]);
voir("elles s'annulent", [variantesAnnulees(jet, ["moins", "plus"]), variantesAnnulees(jet, ["plus"])], [["Plus", "moins"], []]);
voir("retirer aide sous la valeur", aideDepense(jet, { genre: "ajouter", valeur: "-10" }, 40, 47), { plus: -10, manque: 7, gain: 10 });
voir("ajouter aide contre un seuil", aideDepense({}, { genre: "ajouter", valeur: "10" }, 15, 12), { plus: 10, manque: 3, gain: 10 });
voir("relancer ne se chiffre pas", aideDepense({}, { genre: "relancer" }, 15, 12), null);

if (echecs) process.exit(1);
