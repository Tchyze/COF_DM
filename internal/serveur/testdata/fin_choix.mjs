// Les choix de la fin d'un PJ (frontend/js/fin-choix.js) : lancé par TestFinChoixJS. Chaque échec
// s'écrit sur stderr, et le code de sortie n'est 0 que si tout passe.
const { proposerPartage, actionFin, messageFin } = await import(process.argv[2]);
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
voir("« Noter sa mort… » sur un PJ déjà mort", proposerPartage({ ...serveur, avant: "mort", statut: "mort" }), false);
voir("reste actif", proposerPartage({ ...serveur, avant: "actif", statut: "absent" }), false);
voir("déjà partagé", proposerPartage({ ...serveur, partage: true, avant: "actif", statut: "mort" }), false);
voir("à la maison", proposerPartage({ ...serveur, serveur: false, avant: "actif", statut: "mort" }), false);
voir("lecture seule", proposerPartage({ ...serveur, lectureSeule: true, avant: "actif", statut: "mort" }), false);

// 2. « Plus tard » ne fait rien du tout ; « Enregistrer » : la fin, le statut s'il change, le partage
const details = { fin_date: null, fin_seance: 7, fin_circonstance: "Tombé." };
voir("Plus tard, depuis le bilan", actionFin({ bouton: "plus-tard", avant: "actif", statut: "mort", details, partager: true }), null);
voir("Plus tard, PJ déjà mort", actionFin({ bouton: "plus-tard", avant: "mort", statut: "mort", details, partager: false }), null);
voir("Enregistrer, depuis le bilan", actionFin({ bouton: "enregistrer", avant: "actif", statut: "mort", details, partager: true }),
  { data: { statut: "mort", ...details }, partager: true });
voir("Enregistrer, case décochée", actionFin({ bouton: "enregistrer", avant: "actif", statut: "mort", details, partager: false }),
  { data: { statut: "mort", ...details }, partager: false });
voir("Enregistrer, PJ déjà mort", actionFin({ bouton: "enregistrer", avant: "mort", statut: "mort", details }),
  { data: details, partager: false });

// 3. le message dit ce qui a été fait
voir("mort notée", messageFin({ statut: "mort", fin: true, partage: false }), "Mort notée.");
voir("départ noté", messageFin({ statut: "parti", fin: true, partage: false }), "Départ noté.");
voir("les deux", messageFin({ statut: "mort", fin: true, partage: true }), "Mort notée, fiche partagée avec les joueurs.");
voir("partage seul", messageFin({ partage: true }), "Fiche partagée avec les joueurs.");
voir("rien", messageFin({}), "");

if (echecs) process.exit(1);
console.log("ok");
