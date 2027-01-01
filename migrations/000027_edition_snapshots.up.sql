-- A closed edition's standings, saved once at its cutoff.
--
-- The page promises the ranking stays as it was that night. Votes alone
-- don't guarantee it: products added, renamed or discontinued later, new
-- prices and changes to the rating fit would all move a recomputed table.
CREATE TABLE "EditionSnapshots" (
    "Year"      INTEGER     NOT NULL CONSTRAINT pk_edition_snapshots PRIMARY KEY,
    -- internal/http leagueSnapshot, as JSON.
    "Data"      JSONB       NOT NULL,
    "CreatedAt" TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
