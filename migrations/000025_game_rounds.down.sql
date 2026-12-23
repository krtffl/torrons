-- Drops every vote cast in the 2.0 game. "Results" is not affected.
UPDATE "ProductTypes" SET "Family" = 'xocolata' WHERE "Id" IN ('trufa', 'praline');
UPDATE "ProductTypes" SET "Family" = 'massapa'  WHERE "Id" IN ('massapa', 'fruita');

DROP TABLE IF EXISTS "UnknownBrands";
DROP TABLE IF EXISTS "RoundCards";
DROP TABLE IF EXISTS "Rounds";
DROP TABLE IF EXISTS "Seasons";
