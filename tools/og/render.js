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
  ['supermercats', 'LLIGA DELS SUPERS · NADAL 2026', 'Quin és el millor torró de supermercat?', 'Mercadona, Lidl, Carrefour, Dia, Aldi… a cegues'],
  ['marques', 'LLIGA DE MARQUES · NADAL 2026', 'Quina marca fa el millor torró?', 'Fabricants i marques de súper, cara a cara'],
  ['nadal-2026-ca', 'RÀNQUING NADAL 2026', 'El rànquing de torrons de la gent', 'Totes les marques, a cegues. Es tanca la nit de Reis.'],
  ['nadal-2026-es', 'RANKING NAVIDAD 2026', 'El ranking de turrones de la gente', 'Todas las marcas, a ciegas. Se cierra la noche de Reyes.'],
  ['vota', 'VOTA A CEGUES', 'Dos torrons. Tu tries.', 'Totes les marques, cara a cara · torro.cat/vota'],
];

const html = (kicker, title, sub) => `<!doctype html><html><head><style>
@font-face { font-family: 'B'; src: url(${font('bricolage-grotesque-normal-latin.woff2')}); font-weight: 500 800; }
@font-face { font-family: 'N'; src: url(${font('newsreader-italic-latin.woff2')}); font-style: italic; }
html, body { margin: 0; width: 1200px; height: 630px; }
body { background: linear-gradient(180deg, #231816 0%, #4A1F2E 100%); color: #FFFAF1;
       display: flex; flex-direction: column; justify-content: center; padding: 0 96px; box-sizing: border-box;
       font-family: 'B', sans-serif; }
.k { color: #EFC26E; letter-spacing: 0.18em; font-weight: 700; font-size: 28px; }
.t { font-weight: 800; font-size: 84px; line-height: 1.02; margin: 28px 0 32px; letter-spacing: -0.01em; }
.rule { width: 120px; height: 6px; background: #EFC26E; margin-bottom: 28px; }
.s { font-family: 'N', serif; font-style: italic; font-size: 38px; color: #EFC26E; }
.brand { position: absolute; right: 96px; bottom: 48px; font-weight: 700; font-size: 28px; color: #D8C7A8; }
</style></head><body>
<div class="k">${kicker}</div><div class="t">${title}</div><div class="rule"></div><div class="s">${sub}</div>
<div class="brand">torrorèndum · torro.cat</div></body></html>`;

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
