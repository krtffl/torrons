-- Multi-brand foundation (Torrorèndum 2.0, phase 1).
--
-- Adds brands and product types so the catalogue can hold every maker and
-- supermarket own-brand, and so duels can be like-for-like (same type,
-- different brands). Purely additive: existing rows are backfilled to
-- brand "vicens" and a best-effort type, no vote history changes.
--
-- Brand and type ids are human slugs (not random uuids) so they are stable
-- across environments and can appear in URLs (/marques/{id}, /tipus/{id}).

CREATE TABLE IF NOT EXISTS "Brands" (
    "Id"           VARCHAR(36)  NOT NULL CONSTRAINT pk_brands PRIMARY KEY,
    "Name"         VARCHAR(120) NOT NULL,
    -- maker: brand that makes and sells its own torró (Vicens, El Almendro)
    -- own_brand: retailer private label (Hacendado, Carrefour)
    -- artisan: small producer / pastry shop
    "Kind"         VARCHAR(16)  NOT NULL
        CONSTRAINT ck_brands_kind CHECK ("Kind" IN ('maker', 'own_brand', 'artisan')),
    -- Retailer that owns an own-brand label (e.g. 'Mercadona' for Hacendado).
    "Retailer"     VARCHAR(120),
    -- Publicly documented manufacturer of an own-brand line, if known.
    "Manufacturer" VARCHAR(160),
    "Origin"       VARCHAR(120),
    "Website"      VARCHAR(500),
    "Description"  TEXT,
    "CreatedAt"    TIMESTAMP    NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_brands_own_brand_retailer
        CHECK ("Kind" <> 'own_brand' OR "Retailer" IS NOT NULL)
);

CREATE TABLE IF NOT EXISTS "ProductTypes" (
    "Id"          VARCHAR(36)  NOT NULL CONSTRAINT pk_product_types PRIMARY KEY,
    "NameCa"      VARCHAR(120) NOT NULL,
    "NameEs"      VARCHAR(120) NOT NULL,
    "Family"      VARCHAR(16)  NOT NULL
        CONSTRAINT ck_product_types_family
        CHECK ("Family" IN ('ametlla', 'xocolata', 'crema', 'massapa', 'especialitat')),
    "SortOrder"   INT          NOT NULL DEFAULT 100,
    "Description" TEXT
);

INSERT INTO "ProductTypes" ("Id", "NameCa", "NameEs", "Family", "SortOrder", "Description") VALUES
    ('tou',               'Torró tou (de Xixona)',        'Turrón blando (de Jijona)',        'ametlla',      10, 'Ametlla mòlta amb mel i sucre, textura untuosa.'),
    ('dur',               'Torró dur (d''Alacant)',       'Turrón duro (de Alicante)',        'ametlla',      20, 'Ametlles senceres torrades amb mel, sucre i clara d''ou.'),
    ('agramunt',          'Torró d''Agramunt',            'Turrón de Agramunt',               'ametlla',      30, 'Ametlles o avellanes senceres amb mel entre neules, en rodó.'),
    ('guirlatxe',         'Guirlatxe',                    'Guirlache',                        'ametlla',      40, 'Ametlla torrada amb caramel.'),
    ('rovell-cremat',     'Crema cremada (rovell cremat)', 'Turrón de yema tostada',          'crema',        50, 'Base de massapà amb rovell d''ou, cremat per sobre.'),
    ('nata-nous',         'Nata i nous',                  'Nata con nueces',                  'crema',        60, NULL),
    ('coco',              'Torró de coco',                'Turrón de coco',                   'crema',        70, NULL),
    ('festuc',            'Torró de festuc',              'Turrón de pistacho',               'crema',        80, NULL),
    ('xocolata-crocant',  'Xocolata cruixent',            'Chocolate crujiente',              'xocolata',     90, 'Xocolata amb arròs inflat o cereal cruixent.'),
    ('xocolata-fruits-secs', 'Xocolata amb fruits secs',  'Chocolate con almendras',          'xocolata',    100, 'Xocolata amb ametlles, avellanes o festucs sencers.'),
    ('trufa',             'Torró de trufa',               'Turrón de trufa',                  'xocolata',    110, NULL),
    ('praline',           'Praliné',                      'Praliné',                          'xocolata',    120, NULL),
    ('massapa',           'Massapà',                      'Mazapán',                          'massapa',     130, NULL),
    ('fruita',            'Torró de fruites',             'Turrón de frutas',                 'massapa',     140, 'Massapà o torró amb fruita confitada (tipus Cadis).'),
    ('especialitat',      'Especialitat d''autor',        'Especialidad de autor',            'especialitat', 900, 'Sabors creatius i edicions limitades sense equivalent directe.')
ON CONFLICT ("Id") DO NOTHING;

INSERT INTO "Brands" ("Id", "Name", "Kind", "Origin", "Website", "Description") VALUES
    ('vicens', 'Torrons Vicens', 'maker', 'Agramunt', 'https://www.vicens.com',
     'Obrador d''Agramunt fundat el 1775, conegut per les col·leccions de sabors creatius.')
ON CONFLICT ("Id") DO NOTHING;

ALTER TABLE "Torrons"
    ADD COLUMN IF NOT EXISTS "Brand"       VARCHAR(36)
        CONSTRAINT fk_torrons_brand REFERENCES "Brands" ("Id"),
    ADD COLUMN IF NOT EXISTS "Type"        VARCHAR(36)
        CONSTRAINT fk_torrons_type REFERENCES "ProductTypes" ("Id"),
    ADD COLUMN IF NOT EXISTS "WeightGrams" INT
        CONSTRAINT ck_torrons_weight CHECK ("WeightGrams" IS NULL OR "WeightGrams" > 0),
    ADD COLUMN IF NOT EXISTS "Ean"         VARCHAR(14),
    -- Protected geographical indication the product is certified under.
    ADD COLUMN IF NOT EXISTS "Igp"         VARCHAR(16)
        CONSTRAINT ck_torrons_igp CHECK ("Igp" IS NULL OR "Igp" IN ('xixona', 'alacant', 'agramunt')),
    -- Where the facts on this row came from (brand or retailer product page).
    ADD COLUMN IF NOT EXISTS "SourceUrl"   VARCHAR(500),
    ADD COLUMN IF NOT EXISTS "ImageCredit" VARCHAR(200);

-- Every existing product is a Vicens product.
UPDATE "Torrons" SET "Brand" = 'vicens' WHERE "Brand" IS NULL;
ALTER TABLE "Torrons" ALTER COLUMN "Brand" SET NOT NULL;
ALTER TABLE "Torrons" ALTER COLUMN "Brand" SET DEFAULT 'vicens';

-- Best-effort type backfill for the Vicens catalogue, by name. Ids are random
-- per database, so names are the only stable key. Anything unmatched is a
-- creative flavour and lands in 'especialitat'; every Albert Adrià product is
-- one by definition. Order matters: first match wins.
UPDATE "Torrons" SET "Type" = CASE
    WHEN "Class" = '4'                                   THEN 'especialitat'
    WHEN "Name" IN ('Tou ametlla', 'Tou cruixent')       THEN 'tou'
    WHEN "Name" = 'Dur ametlla'                          THEN 'dur'
    WHEN "Name" = 'Crema cremada'                        THEN 'rovell-cremat'
    WHEN "Name" = 'Nata i nous'                          THEN 'nata-nous'
    WHEN "Name" IN ('Coco', 'Coco xocolata')             THEN 'coco'
    WHEN "Name" = 'Festuc'                               THEN 'festuc'
    WHEN "Name" ILIKE 'Trufa %'                          THEN 'trufa'
    WHEN "Name" ILIKE 'Xocola% cruixent'                 THEN 'xocolata-crocant'
    WHEN "Name" ILIKE 'Xocola% amb llet i %'
      OR "Name" ILIKE 'Xocola% negra amb %'
      OR "Name" ILIKE 'Xocola% blanca i %'               THEN 'xocolata-fruits-secs'
    WHEN "Name" = 'Massapà fruita'
      OR "Name" ILIKE 'Màxim de fruites%'                THEN 'fruita'
    WHEN "Name" ILIKE 'Massapà%'                         THEN 'massapa'
    WHEN "Name" ILIKE 'Praliné%'                         THEN 'praline'
    ELSE 'especialitat'
END
WHERE "Type" IS NULL;

CREATE INDEX IF NOT EXISTS idx_torrons_brand ON "Torrons" ("Brand");
CREATE INDEX IF NOT EXISTS idx_torrons_type  ON "Torrons" ("Type");
CREATE UNIQUE INDEX IF NOT EXISTS idx_torrons_ean ON "Torrons" ("Ean") WHERE "Ean" IS NOT NULL;

-- Dated, sourced price observations. Prices change per retailer and season,
-- so they live in their own table instead of a single column on the product.
CREATE TABLE IF NOT EXISTS "ProductPrices" (
    "Id"          VARCHAR(36)   NOT NULL CONSTRAINT pk_product_prices PRIMARY KEY,
    "Torro"       VARCHAR(36)   NOT NULL
        CONSTRAINT fk_product_prices_torro REFERENCES "Torrons" ("Id") ON DELETE CASCADE,
    "Retailer"    VARCHAR(120)  NOT NULL,
    "PriceCents"  INT           NOT NULL CONSTRAINT ck_product_prices_price CHECK ("PriceCents" > 0),
    "WeightGrams" INT           NOT NULL CONSTRAINT ck_product_prices_weight CHECK ("WeightGrams" > 0),
    "ObservedAt"  DATE          NOT NULL,
    "SourceUrl"   VARCHAR(500)  NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_product_prices_torro ON "ProductPrices" ("Torro", "ObservedAt" DESC);

-- What a user says they have tasted. Duels can then be drawn only from
-- products the voter knows, instead of forcing guesses on untried ones.
CREATE TABLE IF NOT EXISTS "Tastings" (
    "UserId"    VARCHAR(36) NOT NULL
        CONSTRAINT fk_tastings_user REFERENCES "Users" ("Id") ON DELETE CASCADE,
    "Torro"     VARCHAR(36) NOT NULL
        CONSTRAINT fk_tastings_torro REFERENCES "Torrons" ("Id") ON DELETE CASCADE,
    "Tried"     BOOLEAN     NOT NULL,
    "UpdatedAt" TIMESTAMP   NOT NULL DEFAULT NOW(),
    CONSTRAINT pk_tastings PRIMARY KEY ("UserId", "Torro")
);
CREATE INDEX IF NOT EXISTS idx_tastings_torro ON "Tastings" ("Torro") WHERE "Tried";
