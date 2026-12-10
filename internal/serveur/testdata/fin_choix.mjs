// Les choix de la fin d'un PJ (frontend/js/fin-choix.js), lancé par TestFinChoixJS : quand proposer
// le partage, ce que fait chaque bouton du dialogue et du bilan des combats (exécuté avec de fausses
// écritures), et le message. Chaque échec s'écrit sur stderr ; code de sortie 0 seulement si tout passe.
const { proposerPartage, actionFin, executerFin, messageFin, boutonsMort } = await import(process.argv[2]);
let echecs = 0;
const voir = (quoi, obtenu, attendu) => {
  if (JSON.stringify(obtenu) !== JSON.stringify(attendu)) { echecs++; console.error(`${quoi} : ${JSON.stringify(obtenu)}, attendu ${JSON.stringify(attendu)}`); }
};
const serveur = { serveur: true, lectureSeule: false, partage: false };

// 1. la case du partage : seulement quand le statut passe réellement à mort ou parti
voir("actif → mort", proposerPartage({ ...serveur, avant: "actif", statut: "mort" }), true);
voir("sans statut → parti", proposerPartage({ ...serveur, avant: undefined, statut: "parti" }), true);
voir("déjà mort, modifié", proposerPartage({ ...serveur, avant: "mort", statut: "mort" }), false);
voir("mort → parti", proposerPartage({ ...serveur, avant: "mort", statut: "parti" }), false);
voir("reste en jeu", proposerPartage({ ...serveur, avant: "actif", statut: "absent" }), false);
voir("déjà partagé", proposerPartage({ ...serveur, partage: true, avant: "actif", statut: "mort" }), false);
voir("à la maison", proposerPartage({ ...serveur, serveur: false, avant: "actif", statut: "mort" }), false);
voir("lecture seule", proposerPartage({ ...serveur, lectureSeule: true, avant: "actif", statut: "mort" }), false);

// les boutons de mort du bilan : pour un PJ encore en jeu, jamais mort ni parti
voir("bilan, actif", boutonsMort("actif"), true);
voir("bilan, sans statut", boutonsMort(undefined), true);
voir("bilan, mort", boutonsMort("mort"), false);
voir("bilan, parti", boutonsMort("parti"), false);

// 3. le message dit ce qui a été fait
voir("mort notée", messageFin({ statut: "mort", fin: true }), "Mort notée.");
voir("départ noté", messageFin({ statut: "parti", fin: true }), "Départ noté.");
voir("les deux", messageFin({ statut: "mort", fin: true, partage: true }), "Mort notée, fiche partagée avec les joueurs.");
voir("partage seul", messageFin({ partage: true }), "Fiche partagée avec les joueurs.");
voir("partage échoué", messageFin({ statut: "mort", fin: true, echec: "hors ligne" }), "Mort notée, mais le partage a échoué : hors ligne");
voir("rien", messageFin({}), "");

// 2. l'effet réel de chaque bouton : actionFin puis executerFin, avec de fausses écritures
const details = { fin_date: null, fin_seance: 7, fin_circonstance: "Tombé." };
const essai = async (bouton, entree, { rate = "", ratePartage = "" } = {}) => {
  const journal = [];
  const r = await executerFin(actionFin({ bouton, details, ...entree }), {
    statut: entree.statut,
    ecrire: async data => { if (rate) throw new Error(rate); journal.push(["ecrire", data]); },
    partager: async () => { if (ratePartage) throw new Error(ratePartage); journal.push(["partager"]); },
    fermer: () => journal.push(["fermer"]),
    dire: (texte, erreur) => journal.push(["dire", texte, !!erreur]),
  });
  return [r, journal];
};
voir("Plus tard, depuis le bilan (case cochée)", await essai("plus-tard", { avant: "actif", statut: "mort", partager: true }),
  ["rien", [["fermer"]]]);
voir("Plus tard, PJ déjà mort", await essai("plus-tard", { avant: "mort", statut: "mort" }), ["rien", [["fermer"]]]);
voir("Marquer mort sans détails", await essai("sans-details", { avant: "actif", statut: "mort", partager: true }),
  ["fait", [["ecrire", { statut: "mort" }], ["dire", "Mort notée.", false], ["fermer"]]]);
voir("Marquer mort sans détails, déjà parti", await essai("sans-details", { avant: "parti", statut: "mort" }), ["rien", [["fermer"]]]);
voir("Enregistrer, partage coché", await essai("enregistrer", { avant: "actif", statut: "mort", partager: true }),
  ["fait", [["ecrire", { statut: "mort", ...details }], ["partager"], ["dire", "Mort notée, fiche partagée avec les joueurs.", false], ["fermer"]]]);
voir("Enregistrer, case décochée", await essai("enregistrer", { avant: "actif", statut: "parti", partager: false }),
  ["fait", [["ecrire", { statut: "parti", ...details }], ["dire", "Départ noté.", false], ["fermer"]]]);
voir("Enregistrer, PJ déjà mort", await essai("enregistrer", { avant: "mort", statut: "mort" }),
  ["fait", [["ecrire", details], ["dire", "Mort notée.", false], ["fermer"]]]);
voir("Enregistrer, partage échoué", await essai("enregistrer", { avant: "actif", statut: "mort", partager: true }, { ratePartage: "hors ligne" }),
  ["fait", [["ecrire", { statut: "mort", ...details }], ["dire", "Mort notée, mais le partage a échoué : hors ligne", true], ["fermer"]]]);
voir("Enregistrer, fiche refusée : rien d'autre, le dialogue reste", await essai("enregistrer", { avant: "actif", statut: "mort", partager: true }, { rate: "conflit" }),
  ["echec", [["dire", "conflit", true]]]);

if (echecs) process.exit(1);
console.log("ok");
