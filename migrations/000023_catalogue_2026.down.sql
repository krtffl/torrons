-- Reverts what can be reverted without losing votes. Renames of 2025-seeded
-- products and weights set on existing products are kept (harmless).
DELETE FROM "ProductPrices" WHERE "ObservedAt" = DATE '2026-12-09';

UPDATE "Torrons" SET "Discontinued" = false WHERE "Brand" = 'vicens' AND "Name" IN (
    'Café ristretto - Adrià Natura',
    'Cervesa - Adrià Natura',
    'Coco thai - Adrià Natura',
    'Pinya colada - Adrià Natura',
    'Curry i maduixa - Adrià Natura',
    'Vi - Adrià Natura',
    'Pipes de carbassa - Adrià Natura',
    'Donuts',
    'Massapà "Fruit explosion" - Tea Shop',
    'Te negre "Christmas Tea" - Tea Shop',
    'Vermut Miró',
    'Massapà músic',
    'Reus',
    'Màxim de fruites i massapà',
    'Picant "Brutal" - Marc Ribas',
    'Tou cruixent',
    'Massapà amb cabell àngel',
    'Crema cremada amb cireres al Kirsch',
    'Massapà amb praliné',
    'Cremós de ratafia "Brutal" - Marc Ribas',
    'Crema a la canyella');

-- New products and arenas go only where nobody has voted on them yet.
DELETE FROM "Pairings" p
WHERE (p."Class" IN ('arena-agramunt', 'arena-nata-nous', 'arena-coco', 'arena-festuc', 'arena-xocolata-fruits-secs', 'arena-trufa', 'arena-praline', 'arena-massapa', 'arena-fruita', 'arena-especialitat')
       OR p."Torro1" IN (SELECT "Id" FROM "Torrons" WHERE "YearAdded" = 2026)
       OR p."Torro2" IN (SELECT "Id" FROM "Torrons" WHERE "YearAdded" = 2026))
  AND NOT EXISTS (SELECT 1 FROM "Results" r WHERE r."Pairing" = p."Id");

DELETE FROM "Torrons" t
WHERE t."YearAdded" = 2026
  AND NOT EXISTS (SELECT 1 FROM "Pairings" p WHERE t."Id" IN (p."Torro1", p."Torro2"));

DELETE FROM "Classes" c
WHERE c."Id" IN ('arena-agramunt', 'arena-nata-nous', 'arena-coco', 'arena-festuc', 'arena-xocolata-fruits-secs', 'arena-trufa', 'arena-praline', 'arena-massapa', 'arena-fruita', 'arena-especialitat')
  AND NOT EXISTS (SELECT 1 FROM "Pairings" p WHERE p."Class" = c."Id")
  AND NOT EXISTS (SELECT 1 FROM "Torrons" t WHERE t."Class" = c."Id");

DELETE FROM "Brands" b
WHERE b."Id" IN ('alemany', 'ametller-origen', 'artesania', 'berclau', 'bonpreu', 'caprabo', 'carrefour', 'coloma-garcia', 'consum', 'cudie', 'dona-jimena', 'eroski', 'eukarya', 'la-fama', 'lacasa', 'marcona', 'nestle', 'pico', 'sant-tomas', 'simon-coll', 'torrons-felix', 'virginias')
  AND NOT EXISTS (SELECT 1 FROM "Torrons" t WHERE t."Brand" = b."Id");

UPDATE "Brands" SET "Name" = 'Flor de Navidad', "Description" = NULL WHERE "Id" = 'flor-de-navidad' AND "Name" = 'Seasons Best';
UPDATE "Brands" SET "Name" = 'Dulce Noel' WHERE "Id" = 'dulce-noel' AND "Name" = 'Dia Dulce Noel';
