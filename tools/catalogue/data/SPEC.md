# Catalogue 2026 research spec (torro.cat)

Goal: EVERY turrón flavour/variety each brand has ON SALE for Christmas 2026 (today is 2026-12-09).
Scope: turrones/torrons only (tou, dur, guirlache, yema, chocolate turrones, filled/creative turrones,
Agramunt, coco, frutas, mazapán TABLETS sold as turrón). Exclude polvorones, mantecados, bombones,
gift boxes/lotes that only bundle other listed bars, chocolates that aren't turrón, catering sizes > 1 kg.
Sugar-free versions ARE separate products. Different weights of the same recipe: keep ONE row,
preferring the 250 g (else the most common) size; list other sizes in notes.

Sources, in order of preference:
1. The retailer's own online shop / brand's own online shop page fetched NOW (gives current range + price).
2. A 2026 article (Sept–Dec 2026) listing the range.
Do NOT use 2024/2025-only sources as proof a product is on sale in 2026. If a product is only seen in an
older source, put it in a separate section "UNCONFIRMED" at the end of the file, not in the main table.
Never invent prices, weights or names. Leave a field empty if not shown.

Output: one file per brand group at /home/claude/catalogue-2026/<group>.psv, pipe-separated, header line:
brand_id|brand_name|kind|retailer|product_name|type|weight_g|igp|price_eur|price_retailer|source_url|notes

- brand_id: lowercase slug. Existing ids (reuse exactly): vicens, hacendado, favorina, carrefour-sensation,
  dulce-noel, flor-de-navidad, producto-alcampo, el-corte-ingles, antiu-xixona, el-lobo, el-almendro, 1880,
  delaviuda, suchard. If a retailer's own brand has a different name in 2026 (e.g. Aldi or Dia renamed it),
  say so in notes and still use the existing id. New brands: new slug (e.g. bonpreu, consum, eroski, pico,
  dona-jimena, lacasa, alemany).
- kind: maker | own_brand | artisan
- retailer: for own_brand the supermarket; else empty
- product_name: exactly as sold (Spanish or Catalan as on the source), without the brand name and without weight.
- type: one of tou, dur, agramunt, guirlatxe, rovell-cremat, nata-nous, coco, festuc, xocolata-crocant,
  xocolata-fruits-secs, trufa, praline, massapa, fruita, especialitat.
  Guide: blando/Jijona/Xixona=tou; duro/Alicante/Alacant=dur; yema tostada/crema cremada/crema catalana=rovell-cremat;
  chocolate crujiente/arroz inflado=xocolata-crocant; chocolate con almendras/avellanas enteras=xocolata-fruits-secs;
  pistacho/festuc=festuc; trufa=trufa; praliné/avellana crema=praline; mazapán/massapà=massapa;
  frutas/Cádiz=fruita; nata-nueces=nata-nous; coco=coco; Agramunt=agramunt; guirlache=guirlatxe.
  Sugar-free blando is still tou etc. Anything creative (cookies, cheesecake, lemon, tiramisu...) = especialitat.
- igp: xixona | alacant | agramunt only if the pack says IGP/Indicación Geográfica Protegida; else empty.
- price_eur: decimal with dot, as shown on the fetched page (regular price if on offer; note the offer).
- price_retailer: shop where the price was seen.

Finish with a 5-line summary: product counts per brand, sources that failed (blocked sites), and doubts.
Rules: read-only research; don't edit anything outside your output file; no git.
