// Vérifie js/blocs.js sous node (blocs_test.go lui donne le chemin du module).
import assert from "node:assert/strict";
const { disposer } = await import(process.argv[2]);

const presents = { ressources: ["vie", "souffle"], competences: ["guet", "nage", "*"], champs: ["devise", "garde"], parcours: ["art"], inventaire: true, notes: true, monnaies: true };
assert.equal(disposer(undefined, presents), null);
assert.equal(disposer({ pages: [] }, presents), null);

// ce qui n'est pas placé revient à la fin, clé par clé ; rien ne se perd, rien ne se double
let d = disposer({ pages: [{ titre: "Un", colonnes: [[{ bloc: "ressources", cles: ["vie"] }, { bloc: "texte", champ: "devise" }], [{ bloc: "competences" }]] }] }, presents);
assert.deepEqual(d.pages[0].colonnes[1], [{ bloc: "competences", cles: ["guet", "nage", "*"] }]);
assert.deepEqual(d.reste, [{ bloc: "ressources", cles: ["souffle"] }, { bloc: "champs", cles: ["garde"] }, { bloc: "parcours", type: "art" }, { bloc: "inventaire" }, { bloc: "monnaies" }, { bloc: "notes" }]);
assert.deepEqual(d.caches, []);

// masqué : absent du reste, et signalé seulement si quelque chose y est saisi
d = disposer({ pages: [{ colonnes: [[{ bloc: "inventaire" }]] }], masques: [{ bloc: "monnaies" }, { bloc: "notes" }, { bloc: "inventaire" }, { bloc: "champs", cles: ["garde"] }, { bloc: "parcours", type: "art" }] },
  presents, { notes: true, inventaire: true, champs: ["garde", "devise"], parcours: ["art"] });
assert.deepEqual(d.reste.map(b => b.bloc), ["ressources", "champs", "competences"]);
assert.deepEqual(d.reste[1].cles, ["devise"]);
assert.deepEqual(d.caches, [{ bloc: "champs", cles: ["garde"] }, { bloc: "parcours", cles: ["art"] }, { bloc: "notes" }]);

// un bloc sans clés laisse les clés masquées (signalées) et celles d'un bloc « texte » ; nommée, une clé l'emporte
d = disposer({ pages: [{ colonnes: [[{ bloc: "champs" }, { bloc: "texte", champ: "devise" }, { bloc: "ressources", cles: ["vie"] }]] }], masques: [{ bloc: "champs", cles: ["garde"] }, { bloc: "ressources", cles: ["vie"] }] },
  { champs: ["devise", "garde", "allure"], ressources: ["vie"] }, { champs: ["garde"], ressources: ["vie"] });
assert.deepEqual(d.pages[0].colonnes[0][0].cles, ["allure"]);
assert.deepEqual(d.reste, []);
assert.deepEqual(d.caches, [{ bloc: "champs", cles: ["garde"] }]);

// une clé peut s'appeler comme une propriété d'objet
d = disposer({ pages: [{ colonnes: [[]] }] }, { champs: ["constructor"] });
assert.deepEqual(d.reste, [{ bloc: "champs", cles: ["constructor"] }]);
console.log("ok");
