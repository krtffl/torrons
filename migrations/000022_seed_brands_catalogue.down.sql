-- Removes the first-wave catalogue. Votes on these products cascade with
-- their pairings; Results rows referencing them would block the delete, so
-- this is only safe before the catalogue has been voted on.
DELETE FROM "ProductPrices" WHERE "ObservedAt" = DATE '2025-11-28';
DELETE FROM "Pairings" WHERE "Class" LIKE 'arena-%';
DELETE FROM "Torrons" WHERE "Brand" <> 'vicens';
DELETE FROM "Classes" WHERE "Id" LIKE 'arena-%';
DELETE FROM "Brands" WHERE "Id" <> 'vicens';
DROP INDEX IF EXISTS idx_classes_product_type;
ALTER TABLE "Classes" DROP COLUMN IF EXISTS "ProductType";
