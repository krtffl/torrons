-- Antiu Xixona and La Fama: prices seen on 2026-12-23 and missing weights.
-- Source, notes and rejected candidates: tools/catalogue/data/prices-2026-12-23.psv.
-- Only adds ProductPrices rows and fills NULL weights: no Id, vote, pairing or
-- rating is touched. Re-running is a no-op.
CREATE TEMP TABLE price_update (brand TEXT, name TEXT, grams INT, price_cents INT, retailer TEXT, source TEXT) ON COMMIT DROP;
INSERT INTO price_update VALUES
    ('antiu-xixona', 'Turrón de Chocolate Crujiente Etiqueta Roja', 200, 550, 'turronesydulces.com', 'https://turronesydulces.com/antiu-xixona/catalog/product/view/id/769/s/turron-de-chocolate-crujiente-antiu-xixona-calidad-suprema-250g/'),
    ('antiu-xixona', 'Turrón Yema Tostada Etiqueta Blanca', 200, 440, 'turronesydulces.com', 'https://www.turronesydulces.com/antiu-xixona/yema-tostada-etiqueta-blanca-200g.html'),
    ('antiu-xixona', 'Turrón de Alicante Etiqueta Blanca', 200, 391, 'turronescandelaespi.com', 'https://www.turronescandelaespi.com/es/inicio/509-antiu-xixona-alicante-200-g.html'),
    ('antiu-xixona', 'Crema de Almendras Sin Azúcares Añadidos', 150, 550, 'turronescandelaespi.com', 'https://www.turronescandelaespi.com/es/inicio/523-turron-blando-sin-azucar-antiu-xixona-150g.html'),
    ('antiu-xixona', 'Turrón de Jijona Etiqueta Roja', 250, 555, 'coalimentlasecuita.com', 'https://coalimentlasecuita.com/2339-turron-xixona-etiqueta-roja-jijona-250gr.html'),
    ('antiu-xixona', 'Turrón de Alicante Etiqueta Roja', 250, 560, 'coalimentlasecuita.com', 'https://coalimentlasecuita.com/2338-turron-xixona-etiqueta-roja-alicante-250gr.html'),
    ('la-fama', 'Turrón Yema Tostada', 200, 374, 'russafasingluten.com', 'https://russafasingluten.com/es/inicio/477-turron-de-yema-tostada-sin-gluten-la-fama-200-grs-8410152050570.html'),
    ('la-fama', 'Turrón de Alicante', 150, 235, 'russafasingluten.com', 'https://russafasingluten.com/es/inicio/127-turron-de-alicante-calidad-suprema-sin-gluten-la-fama-150-grs-8410152050389.html'),
    ('la-fama', 'Turrón de Jijona', 150, 262, 'russafasingluten.com', 'https://russafasingluten.com/es/inicio/126-turron-jijona-calidad-suprema-sin-gluten-la-fama-150-grs-8410152050167.html'),
    ('la-fama', 'Turrón Mousse de Chocolate', 150, 324, 'russafasingluten.com', 'https://russafasingluten.com/es/inicio/479-turron-mousse-de-chocolate-sin-gluten-la-fama-150-grs-8410152051461.html'),
    ('antiu-xixona', 'Turrón Yema Tostada Etiqueta Roja', 250, NULL, NULL, NULL),
    ('antiu-xixona', 'Turrón Coco Etiqueta Roja', 250, NULL, NULL, NULL);

UPDATE "Torrons" t SET "WeightGrams" = u.grams
FROM price_update u
WHERE t."Brand" = u.brand AND t."Name" = u.name AND t."WeightGrams" IS NULL;

INSERT INTO "ProductPrices" ("Id", "Torro", "Retailer", "PriceCents", "WeightGrams", "ObservedAt", "SourceUrl")
SELECT gen_random_uuid(), t."Id", u.retailer, u.price_cents, u.grams, DATE '2026-12-23', u.source
FROM price_update u
JOIN "Torrons" t ON t."Brand" = u.brand AND t."Name" = u.name
WHERE u.price_cents IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM "ProductPrices" x WHERE x."Torro" = t."Id" AND x."ObservedAt" = DATE '2026-12-23');
