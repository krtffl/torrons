-- Weights filled in on existing products are kept (harmless).
DELETE FROM "ProductPrices" p
USING "Torrons" t
WHERE t."Id" = p."Torro" AND t."Brand" IN ('antiu-xixona', 'la-fama')
  AND p."ObservedAt" = DATE '2026-12-23';

UPDATE "Torrons" SET "Image" = 'generic.svg' WHERE "Image" LIKE 'cataleg/%';
