// Renders the static 1200x630 Open Graph cards in public/assets/og/.
// They are what WhatsApp, Telegram and X show when a link is shared, so
// each one asks the page's question rather than repeating the logo.
//
//   node tools/og/render.js        (needs playwright; run from repo root)
const { chromium } = require('playwright');
const path = require('path');

const root = path.resolve(__dirname, '../..');
const fs = require('fs');
// Inlined as data URLs: a page set via setContent can't load file:// fonts.
const font = (f) => 'data:font/woff2;base64,' + fs.readFileSync(path.join(root, 'public/fonts', f)).toString('base64');

const cards = [
  ['site', 'El referèndum del torró', 'Quin és el millor torró?', 'Vota a cegues, cara a cara. Tu tries.'],
  ['supermercats', 'Lliga dels supers, Nadal 2026', 'Quin és el millor torró de supermercat?', 'Mercadona, Lidl, Carrefour, Dia, Aldi… a cegues'],
  ['marques', 'Lliga de marques, Nadal 2026', 'Quina marca fa el millor torró?', 'Fabricants i marques de súper, cara a cara'],
  ['nadal-2026-ca', 'Rànquing Nadal 2026', 'El rànquing de torrons de la gent', 'Totes les marques, a cegues. Es tanca la nit de Reis.'],
  ['nadal-2026-es', 'Ranking Navidad 2026', 'El ranking de turrones de la gente', 'Todas las marcas, a ciegas. Se cierra la noche de Reyes.'],
  // Shown once the edition has closed.
  ['nadal-2026-ca-tancada', 'Rànquing Nadal 2026', 'El rànquing de torrons de la gent', 'Totes les marques, cara a cara. Edició tancada.'],
  ['nadal-2026-es-tancada', 'Ranking Navidad 2026', 'El ranking de turrones de la gente', 'Todas las marcas, cara a cara. Edición cerrada.'],
  ['vota', 'Vota a cegues', 'Dos torrons. Tu tries.', 'Totes les marques, cara a cara: torro.cat/vota'],
];

// Style guide v2 (direction A "Guia"): almond paper, cocoa ink, Young Serif
// headline, Instrument Sans text, burgundy only for the competition rule.
const html = (kicker, title, sub) => `<!doctype html><html><head><style>
@font-face { font-family: 'Y'; src: url(${font('young-serif-normal-latin.woff2')}); font-weight: 400 900; }
@font-face { font-family: 'I'; src: url(${font('instrument-sans-normal-latin.woff2')}); font-weight: 400 700; }
html, body { margin: 0; width: 1200px; height: 630px; }
body { background: #F6EFE2; color: #2B1D14; position: relative;
       display: flex; flex-direction: column; justify-content: center; padding: 0 96px; box-sizing: border-box;
       font-family: 'I', sans-serif; text-transform: lowercase; }
.k { color: #6B5A47; font-weight: 600; font-size: 30px; }
.t { font-family: 'Y', serif; font-weight: 400; font-size: 84px; line-height: 1.05; margin: 24px 0 32px; max-width: 980px; }
.rule { width: 120px; height: 6px; background: #7A1F2B; border-radius: 3px; margin-bottom: 28px; }
.s { font-size: 36px; color: #2B1D14; }
.brand { position: absolute; left: 96px; top: 48px; font-family: 'Y', serif; font-size: 34px; color: #2B1D14; }
.url { position: absolute; right: 96px; bottom: 48px; font-weight: 600; font-size: 26px; color: #6B5A47; }
</style></head><body>
<div class="brand">torrorèndum</div>
<div class="k">${kicker}</div><div class="t">${title}</div><div class="rule"></div><div class="s">${sub}</div>
<div class="url">torro.cat</div></body></html>`;

(async () => {
  const b = await chromium.launch();
  const p = await b.newPage({ viewport: { width: 1200, height: 630 } });
  for (const [name, k, t, s] of cards) {
    await p.setContent(html(k, t, s), { waitUntil: 'load' });
    await p.evaluate(() => document.fonts.ready);
    const out = path.join(root, 'public/assets/og', name + '.png');
    await p.screenshot({ path: out });
    console.log(out);
  }
  await b.close();
})();
