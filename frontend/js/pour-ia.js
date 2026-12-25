// Les erreurs d'un pack refusé, en un texte prêt à coller à l'IA qui l'a écrit, et la lecture des
// fichiers choisis. Sans page ni autre module : node le vérifie (TestPourIAJS).

export const TAILLE_PACK = 8 * 1024 * 1024, FICHIERS_PACK = 20;

/** Le texte à coller : la consigne, puis chaque erreur avec son endroit, ce qui a été lu et ce qui est attendu.
 *  accepte : le pack n'est pas refusé, ce sont des points à corriger. */
export function texteErreurs(erreurs, accepte = false) {
  const n = erreurs.length, fichiers = [...new Set(erreurs.map(e => e.fichier || ""))];
  const l = [
    accepte ? "J'importe dans COF DM le pack système que tu as écrit. L'application l'accepte, mais signale les points ci-dessous."
      : "J'ai importé dans COF DM le pack système que tu as écrit. L'application l'a refusé : rien n'a été importé.",
    "",
    "Corrige toutes les erreurs ci-dessous, puis rends-moi en entier chaque fichier que tu changes : du JSON strict, sans texte autour, sans « … » à la place d'un passage.",
    "- Garde ce qui n'est pas en faute, et suis le guide que je t'ai donné (GUIDE-IA.md).",
    "- N'invente rien : si une correction demande une règle ou un chiffre que le livre ne donne pas, dis-le-moi au lieu de le deviner.",
    "- Dans un endroit comme « jets.0.des.1 », les lignes d'une liste se comptent à partir de 0.",
    "- Cherche si la même faute se répète ailleurs, et corrige-la partout.",
    "",
    accepte ? "Ce qui est signalé :" : n >= 200 ? "Les 200 premières erreurs (il y en a d'autres) :" : n > 1 ? `Les ${n} erreurs :` : "L'erreur :",
  ];
  let numero = 0;
  for (const f of fichiers) {
    if (f) l.push("", `Fichier ${f}`);
    for (const e of erreurs.filter(x => (x.fichier || "") === f)) {
      l.push("", `${++numero}. ${e.chemin ? `À « ${e.chemin} » : ` : ""}${e.message}`);
      if (e.recu) l.push(`   Lu : ${e.recu}`);
      if (e.attendu) l.push(`   Attendu : ${e.attendu}`);
      if (e.aussi?.length) l.push(`   Même erreur à : ${e.aussi.join(", ")}${e.aussi.length >= 20 ? "… et peut-être ailleurs" : ""}`);
    }
  }
  return l.join("\n") + "\n";
}

/** Lit les fichiers choisis, tels quels : le serveur vérifie le JSON et dit où il ne se lit pas. */
export async function lireFichiers(liste) {
  const l = [...liste];
  if (l.length > FICHIERS_PACK) throw new Error(`${FICHIERS_PACK} fichiers au plus pour un pack.`);
  // seule, une bibliothèque exportée (pack et bestiaire) peut être plus grosse
  const [max, quoi] = l.length === 1 ? [3 * TAILLE_PACK, "Ce fichier est trop gros : 24 Mo au plus."] : [TAILLE_PACK, "Ces fichiers sont trop gros : 8 Mo au plus en tout."];
  if (l.reduce((n, f) => n + f.size, 0) > max) throw new Error(quoi);
  const out = [];
  for (const f of l) {
    let texte;
    try { texte = new TextDecoder("utf-8", { fatal: true }).decode(await f.arrayBuffer()); }
    catch { throw new Error(`« ${f.name} » ne se lit pas comme du texte. Un pack est un fichier JSON, enregistré en UTF-8.`); }
    out.push({ nom: f.name, texte });
  }
  return out;
}
