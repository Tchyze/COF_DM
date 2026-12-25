// Vérifie frontend/js/pour-ia.js (lancé par TestPourIAJS).
import assert from "node:assert/strict";
const { texteErreurs, lireFichiers, FICHIERS_PACK, TAILLE_PACK } = await import(process.argv[2]);

const e = [
  { fichier: "regles.json", chemin: "jets.0.des.1.de", message: "dé « brume » inconnu", attendu: "l'une de : veille", recu: "brume", aussi: ["jets.2.des.0.de"] },
  { fichier: "voies.json", chemin: "parcours.elements.3.nom", message: "nom manquant" },
];
const t = texteErreurs(e);
for (const x of ["Les 2 erreurs :", "Fichier regles.json", "1. À « jets.0.des.1.de » : dé « brume » inconnu", "   Lu : brume", "   Attendu : l'une de : veille",
  "   Même erreur à : jets.2.des.0.de", "Fichier voies.json", "2. À « parcours.elements.3.nom » : nom manquant", "N'invente rien"]) assert.ok(t.includes(x), x + "\n" + t);
assert.ok(!t.includes("undefined"));
const un = texteErreurs([{ message: "le fichier s'arrête avant la fin" }]);
assert.ok(un.includes("L'erreur :") && un.includes("1. le fichier s'arrête") && !un.includes("Fichier "), un);
assert.ok(texteErreurs(Array.from({ length: 200 }, () => e[1])).includes("Les 200 premières erreurs"));

const fichier = (name, texte, size) => { const o = typeof texte === "string" ? new TextEncoder().encode(texte) : texte; return { name, size: size ?? o.length, arrayBuffer: async () => o.buffer }; };
assert.deepEqual(await lireFichiers([fichier("é.json", "{\"a\":\"œ\"}"), fichier("b.json", "{")]), [{ nom: "é.json", texte: "{\"a\":\"œ\"}" }, { nom: "b.json", texte: "{" }]);
await assert.rejects(lireFichiers([fichier("photo.png", new Uint8Array([0x89, 0x50, 0xff, 0xfe]))]), /photo\.png.*UTF-8/);
await assert.rejects(lireFichiers(Array.from({ length: FICHIERS_PACK + 1 }, () => fichier("a", "{}"))), /20 fichiers/);
await assert.rejects(lireFichiers([fichier("a", "{}", TAILLE_PACK), fichier("b", "{}", 1)]), /8 Mo/);
