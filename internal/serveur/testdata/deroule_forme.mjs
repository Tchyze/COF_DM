// La mise en forme « livre » du déroulé d'une séance (frontend/js/deroule-forme.js), lancée par
// TestDerouleFormeJS. Chaque échec s'écrit sur stderr ; code de sortie 0 seulement si tout passe.
const { miseEnForme, replique, A_LIRE } = await import(process.argv[2]);
let echecs = 0;
const voir = (quoi, obtenu, attendu) => {
  if (JSON.stringify(obtenu) !== JSON.stringify(attendu)) { echecs++; console.error(`${quoi} : ${JSON.stringify(obtenu)}, attendu ${JSON.stringify(attendu)}`); }
};
const lien = '<a class="wl" href="#/f/3" data-nom="Baron">Baron</a>';

// 1. une réplique : le lien en tête, deux-points, guillemet ouvrant
voir("réplique", replique(`${lien} : « Halte ! »`),
  `<p class="replique"><span class="replique-nom">${lien}</span> : <span class="replique-texte">« Halte ! »</span></p>`);
voir("sans espace avant les deux-points", replique(`${lien}: « Halte ! »`) !== null, true);
voir("guillemets droits échappés", replique(`${lien} : &quot;Halte !&quot;`) !== null, true);
voir("pas de guillemet", replique(`${lien} : il se tait.`), null);
voir("lien au milieu", replique(`Le ${lien} : « Halte ! »`), null);
voir("lien mort", replique('<a class="wl mort" href="#/nouveau?nom=X" title="t">X</a> : « Oui »') !== null, true);

// 2. un paragraphe de plusieurs lignes : chaque réplique devient son paragraphe, le reste est gardé
voir("lignes mêlées", miseEnForme(`<p>Le vent tombe.<br>${lien} : « Halte ! »<br>Il lève la main.</p>`),
  `<p>Le vent tombe.</p><p class="replique"><span class="replique-nom">${lien}</span> : <span class="replique-texte">« Halte ! »</span></p><p>Il lève la main.</p>`);
voir("paragraphe ordinaire", miseEnForme("<h2>Le col</h2><p>Texte.</p>"), "<h2>Le col</h2><p>Texte.</p>");

// 3. une citation devient un encadré à lire aux joueurs
voir("à lire", miseEnForme("<blockquote><p>Le vent tombe.</p></blockquote>"),
  `<blockquote class="a-lire"><div class="a-lire-titre">${A_LIRE}</div><p>Le vent tombe.</p></blockquote>`);
voir("vide", miseEnForme(""), "");

process.exit(echecs ? 1 : 0);
