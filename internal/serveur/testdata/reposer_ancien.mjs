// Joue la fonction reposer d'origine (extraite de views/feuille.js) : stdin {F, r, tirage}
import { readFileSync } from "node:fs";
const src = readFileSync(process.argv[2], "utf8");
const prendre = tete => { const i = src.indexOf(tete); if (i < 0) throw new Error(tete); return src.slice(i, src.indexOf("\n  }\n", i) + 4); };
const { F, r, de } = JSON.parse(readFileSync(0, "utf8"));
const faces = +(F.dv || "").slice(1) || 1;
Math.random = () => (de - 1) / faces + 1e-9;
let envoye = null, refuse = false;
const corps = `const signe = n => (n >= 0 ? "+" : "−") + Math.abs(n);
const E = () => F.effets || { base: {}, bonus: {}, detail: [] };
const pvMax = () => F.pv + (E().bonus.pv || 0), pmMax = () => F.pm_max + (E().bonus.pm || 0);
const pvActuel = () => F.pv_actuel ?? pvMax();
${prendre("  function remettre(f, pars) {")}
${prendre("  async function reposer(r) {")}
return reposer(r);`;
await new Function("F", "r", "toast", "enregistrer", "lire", corps)(F, r, (m, e) => { if (e) refuse = true; }, async (f, m) => { envoye = { f, m }; return false; }, () => {});
console.log(JSON.stringify({ envoye, refuse }));
