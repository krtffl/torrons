-- Multi-brand catalogue, first wave (Torrorèndum 2.0, phase 1).
--
-- 1. Type arenas: one voting class per like-for-like product type with at
--    least four brands in this wave (pistachio and chocolate-with-nuts wait
--    for the next catalogue wave). Their
--    pairings are cross-brand matchups seeded by the app at boot from
--    "Torrons"."Type" (see internal/api.seedArenaPairings), so Vicens'
--    existing tou, dur, crema cremada... join automatically.
-- 2. Brands: seven supermarket own-brands and six makers.
-- 3. Products and one dated price each, all from the source below. Products
--    without a photo use the neutral illustration generic.svg.
--
-- Source for every row (products, weights, prices, manufacturers):
--   Directo al Paladar, 2025-11-28, "Mercadona, Lidl, Carrefour... Quién
--   fabrica los turrones de cada supermercado esta Navidad"
--   https://www.directoalpaladar.com/consumidores/mercadona-lidl-carrefour-quien-fabrica-turrones-cada-supermercado-esta-navidad-cuales-baratos-3
-- Hacendado's manufacturer is corroborated by El Español, 2025-12-30
--   https://www.elespanol.com/alicante/vivir/20251230/marca-alicante-detras-turrones-hacendado-cuesta-euro-mercadona-trt/1003744038360_0.html
-- Maker prices are the article's indicative "from / around" 250 g prices.

ALTER TABLE "Classes"
    ADD COLUMN IF NOT EXISTS "ProductType" VARCHAR(36)
        CONSTRAINT fk_classes_product_type REFERENCES "ProductTypes" ("Id");
CREATE UNIQUE INDEX IF NOT EXISTS idx_classes_product_type
    ON "Classes" ("ProductType") WHERE "ProductType" IS NOT NULL;

INSERT INTO "Classes" ("Id", "Name", "Description", "ProductType") VALUES
    ('arena-tou',                  'Duel de marques: tou',               'El torró tou de cada marca, cara a cara.',                  'tou'),
    ('arena-dur',                  'Duel de marques: dur',               'El torró dur de cada marca, cara a cara.',                  'dur'),
    ('arena-rovell-cremat',        'Duel de marques: crema cremada',     'Rovell cremat de súper i d''obrador, cara a cara.',         'rovell-cremat'),
    ('arena-xocolata-crocant',     'Duel de marques: xocolata cruixent', 'La xocolata cruixent de cada marca, cara a cara.',         'xocolata-crocant'),
    ('arena-guirlatxe',            'Duel de marques: guirlatxe',         'El guirlatxe de cada marca, cara a cara.',                  'guirlatxe')
ON CONFLICT ("Id") DO NOTHING;

INSERT INTO "Brands" ("Id", "Name", "Kind", "Retailer", "Manufacturer", "Origin", "Website") VALUES
    ('hacendado',           'Hacendado',            'own_brand', 'Mercadona',       'Antiu Xixona (grup Sanchis Mira)',                NULL,    'https://tienda.mercadona.es'),
    ('favorina',            'Favorina',             'own_brand', 'Lidl',            'Delaviuda',                                       NULL,    'https://www.lidl.es'),
    ('carrefour-sensation', 'Carrefour Sensation',  'own_brand', 'Carrefour',       NULL,                                              NULL,    'https://www.carrefour.es'),
    ('dulce-noel',          'Dulce Noel',           'own_brand', 'Dia',             'Almendra y Miel; José Garrigós; Europraliné',     NULL,    'https://www.dia.es'),
    ('flor-de-navidad',     'Flor de Navidad',      'own_brand', 'Aldi',            'Delaviuda; José Garrigós; Chocolates del Norte',  NULL,    'https://www.aldi.es'),
    ('producto-alcampo',    'Producto Alcampo',     'own_brand', 'Alcampo',         'José Garrigós; Mira y Llorens (gamma econòmica)', NULL,    'https://www.compraonline.alcampo.es'),
    ('el-corte-ingles',     'El Corte Inglés',      'own_brand', 'El Corte Inglés', 'Almendra y Miel; Ibercacao; Lacasa',              NULL,    'https://www.elcorteingles.es'),
    ('antiu-xixona',        'Antiu Xixona',         'maker',     NULL,              NULL,                                              'Xixona', NULL),
    ('el-lobo',             'El Lobo',              'maker',     NULL,              'Almendra y Miel',                                 'Xixona', NULL),
    ('el-almendro',         'El Almendro',          'maker',     NULL,              NULL,                                              NULL,    NULL),
    ('1880',                '1880',                 'maker',     NULL,              'Almendra y Miel',                                 'Xixona', NULL),
    ('delaviuda',           'Delaviuda',            'maker',     NULL,              NULL,                                              NULL,    NULL),
    ('suchard',             'Suchard',              'maker',     NULL,              NULL,                                              NULL,    NULL)
ON CONFLICT ("Id") DO NOTHING;

CREATE TEMP TABLE seed_catalogue (
    brand       VARCHAR(36),
    name        VARCHAR(255),
    type        VARCHAR(36),
    grams       INT,
    igp         VARCHAR(16),
    price_cents INT,
    retailer    VARCHAR(120)
) ON COMMIT DROP;

INSERT INTO seed_catalogue VALUES
    -- Mercadona / Hacendado
    ('hacendado', 'Turrón blando',                     'tou',              250, NULL,      295, 'Mercadona'),
    ('hacendado', 'Turrón duro',                       'dur',              250, NULL,      295, 'Mercadona'),
    ('hacendado', 'Turrón de yema tostada',            'rovell-cremat',    250, NULL,      275, 'Mercadona'),
    ('hacendado', 'Turrón de chocolate crujiente',     'xocolata-crocant', 250, NULL,      240, 'Mercadona'),
    ('hacendado', 'Turrón de guirlache',               'guirlatxe',        150, NULL,      250, 'Mercadona'),
    -- Lidl / Favorina
    ('favorina', 'Turrón blando',                      'tou',              250, NULL,      279, 'Lidl'),
    ('favorina', 'Turrón de almendra duro',            'dur',              250, NULL,      279, 'Lidl'),
    ('favorina', 'Turrón Tradicional de Alicante IGP', 'dur',              250, 'alacant', 399, 'Lidl'),
    ('favorina', 'Turrón de yema tostada',             'rovell-cremat',    250, NULL,      269, 'Lidl'),
    ('favorina', 'Turrón de chocolate con leche crujiente clásico', 'xocolata-crocant', 200, NULL, 189, 'Lidl'),
    ('favorina', 'Turrón de chocolate negro crujiente', 'xocolata-crocant', 200, NULL,     299, 'Lidl'),
    -- Carrefour / Sensation
    ('carrefour-sensation', 'Turrón blando',           'tou',              250, NULL,      295, 'Carrefour'),
    ('carrefour-sensation', 'Turrón duro',             'dur',              250, NULL,      295, 'Carrefour'),
    ('carrefour-sensation', 'Turrón de yema tostada',  'rovell-cremat',    250, NULL,      275, 'Carrefour'),
    ('carrefour-sensation', 'Turrón de chocolate con leche crujiente', 'xocolata-crocant', 250, NULL, 235, 'Carrefour'),
    ('carrefour-sensation', 'Turrón de guirlache',     'guirlatxe',        200, NULL,      335, 'Carrefour'),
    -- Dia / Dulce Noel
    ('dulce-noel', 'Turrón de Jijona',                 'tou',              150, NULL,      249, 'Dia'),
    ('dulce-noel', 'Turrón de Alicante',               'dur',              150, NULL,      249, 'Dia'),
    ('dulce-noel', 'Turrón de Jijona artesano',        'tou',              240, NULL,      449, 'Dia'),
    ('dulce-noel', 'Turrón de yema tostada suprema',   'rovell-cremat',    150, NULL,      199, 'Dia'),
    ('dulce-noel', 'Turrón de chocolate crujiente',    'xocolata-crocant', 140, NULL,      134, 'Dia'),
    -- Aldi / Flor de Navidad
    ('flor-de-navidad', 'Turrón blando',               'tou',              250, NULL,      279, 'Aldi'),
    ('flor-de-navidad', 'Turrón duro',                 'dur',              250, NULL,      279, 'Aldi'),
    ('flor-de-navidad', 'Turrón de Jijona calidad suprema IGP', 'tou',     250, 'xixona',  399, 'Aldi'),
    ('flor-de-navidad', 'Turrón de Alicante calidad suprema IGP', 'dur',   250, 'alacant', 399, 'Aldi'),
    ('flor-de-navidad', 'Turrón de yema tostada',      'rovell-cremat',    250, NULL,      269, 'Aldi'),
    ('flor-de-navidad', 'Turrón de chocolate con leche crujiente', 'xocolata-crocant', 200, NULL, 189, 'Aldi'),
    -- Alcampo
    ('producto-alcampo', 'Turrón blando',              'tou',              250, NULL,      294, 'Alcampo'),
    ('producto-alcampo', 'Turrón duro',                'dur',              250, NULL,      294, 'Alcampo'),
    ('producto-alcampo', 'Turrón de yema tostada',     'rovell-cremat',    250, NULL,      279, 'Alcampo'),
    ('producto-alcampo', 'Turrón de chocolate crujiente', 'xocolata-crocant', 250, NULL,   239, 'Alcampo'),
    ('producto-alcampo', 'Turrón de guirlache',        'guirlatxe',        200, NULL,      299, 'Alcampo'),
    ('producto-alcampo', 'Turrón de Jijona Gourmet IGP', 'tou',            250, 'xixona',  399, 'Alcampo'),
    ('producto-alcampo', 'Turrón de Alicante Gourmet IGP', 'dur',          250, 'alacant', 399, 'Alcampo'),
    -- El Corte Inglés
    ('el-corte-ingles', 'Turrón blando',               'tou',              250, NULL,      295, 'El Corte Inglés'),
    ('el-corte-ingles', 'Turrón duro',                 'dur',              250, NULL,      295, 'El Corte Inglés'),
    ('el-corte-ingles', 'Turrón de yema tostada',      'rovell-cremat',    250, NULL,      275, 'El Corte Inglés'),
    ('el-corte-ingles', 'Turrón de chocolate crujiente', 'xocolata-crocant', 250, NULL,    240, 'El Corte Inglés'),
    ('el-corte-ingles', 'Turrón de guirlache',         'guirlatxe',        200, NULL,      330, 'El Corte Inglés'),
    ('el-corte-ingles', 'Turrón de Jijona Selection',  'tou',              250, 'xixona',  495, 'El Corte Inglés'),
    ('el-corte-ingles', 'Turrón duro de Alicante Selection', 'dur',        250, 'alacant', 495, 'El Corte Inglés'),
    -- Makers (indicative 250 g prices)
    ('antiu-xixona', 'Turrón blando de Jijona',        'tou',              250, NULL,      425, 'Preu orientatiu'),
    ('el-lobo',      'Turrón blando',                  'tou',              250, NULL,      699, 'Preu orientatiu'),
    ('el-lobo',      'Turrón duro',                    'dur',              250, NULL,      699, 'Preu orientatiu'),
    ('el-almendro',  'Turrón blando',                  'tou',              250, NULL,      484, 'Preu orientatiu'),
    ('el-almendro',  'Turrón duro',                    'dur',              250, NULL,      484, 'Preu orientatiu'),
    ('1880',         'Turrón blando',                  'tou',              250, NULL,     1188, 'Preu orientatiu'),
    ('1880',         'Turrón duro',                    'dur',              250, NULL,     1188, 'Preu orientatiu'),
    ('delaviuda',    'Turrón blando',                  'tou',              250, NULL,      569, 'Preu orientatiu'),
    ('delaviuda',    'Turrón duro',                    'dur',              250, NULL,      569, 'Preu orientatiu'),
    ('suchard',      'Turrón de chocolate crujiente clásico', 'xocolata-crocant', 230, NULL, 474, 'Preu orientatiu');

-- Products. Re-running is a no-op: a (brand, name, weight) already present is skipped.
INSERT INTO "Torrons" ("Id", "Name", "Image", "Class", "Brand", "Type",
                       "WeightGrams", "Igp", "SourceUrl", "YearAdded")
SELECT gen_random_uuid(), s.name, 'generic.svg', 'arena-' || s.type, s.brand, s.type,
       s.grams, s.igp,
       'https://www.directoalpaladar.com/consumidores/mercadona-lidl-carrefour-quien-fabrica-turrones-cada-supermercado-esta-navidad-cuales-baratos-3',
       2025
FROM seed_catalogue s
WHERE NOT EXISTS (
    SELECT 1 FROM "Torrons" t
    WHERE t."Brand" = s.brand AND t."Name" = s.name AND t."WeightGrams" = s.grams
);

INSERT INTO "ProductPrices" ("Id", "Torro", "Retailer", "PriceCents", "WeightGrams", "ObservedAt", "SourceUrl")
SELECT gen_random_uuid(), t."Id", s.retailer, s.price_cents, s.grams, DATE '2025-11-28',
       'https://www.directoalpaladar.com/consumidores/mercadona-lidl-carrefour-quien-fabrica-turrones-cada-supermercado-esta-navidad-cuales-baratos-3'
FROM seed_catalogue s
JOIN "Torrons" t ON t."Brand" = s.brand AND t."Name" = s.name AND t."WeightGrams" = s.grams
WHERE NOT EXISTS (
    SELECT 1 FROM "ProductPrices" p
    WHERE p."Torro" = t."Id" AND p."ObservedAt" = DATE '2025-11-28'
);
