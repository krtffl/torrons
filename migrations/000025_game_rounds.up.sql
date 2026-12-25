-- 2.0 game: rounds of up to four cards in four modes, and seasons.
--
-- Additive: "Pairings" and "Results" are untouched and keep feeding the
-- torró ratings next to the new rounds. Nothing here is written to until the
-- game is switched on (GAME_ENABLED).

CREATE TABLE "Seasons" (
    "Id"       VARCHAR(36)  NOT NULL CONSTRAINT pk_seasons PRIMARY KEY,
    "Name"     VARCHAR(120) NOT NULL,
    "StartsAt" TIMESTAMPTZ  NOT NULL,
    -- Exclusive: the first moment that no longer counts.
    "EndsAt"   TIMESTAMPTZ  NOT NULL,
    CONSTRAINT ck_seasons_range CHECK ("StartsAt" < "EndsAt")
);

INSERT INTO "Seasons" ("Id", "Name", "StartsAt", "EndsAt") VALUES
    ('nadal-2026', 'Nadal 2026', '2026-11-01 00:00 Europe/Madrid', '2027-01-07 00:00 Europe/Madrid');

-- One question put to one voter. The cards are stored when the round is
-- drawn, so a pick can only ever be for something that was really offered.
CREATE TABLE "Rounds" (
    "Id"         VARCHAR(36) NOT NULL CONSTRAINT pk_rounds PRIMARY KEY,
    "UserId"     VARCHAR(36)
        CONSTRAINT fk_rounds_user REFERENCES "Users" ("Id") ON DELETE SET NULL,
    -- marques: brand vs brand. sabor: one flavour. marca: one brand's range.
    -- tots: any torró.
    "Mode"       VARCHAR(16) NOT NULL
        CONSTRAINT ck_rounds_mode CHECK ("Mode" IN ('marques', 'sabor', 'marca', 'tots')),
    "Flavour"    VARCHAR(36)
        CONSTRAINT fk_rounds_flavour REFERENCES "ProductTypes" ("Id"),
    "Brand"      VARCHAR(36)
        CONSTRAINT fk_rounds_brand REFERENCES "Brands" ("Id"),
    "Status"     VARCHAR(16) NOT NULL DEFAULT 'open'
        CONSTRAINT ck_rounds_status CHECK ("Status" IN ('open', 'picked', 'passed')),
    "PickedSlot" SMALLINT,
    "CreatedAt"  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    "ClosedAt"   TIMESTAMPTZ,
    CONSTRAINT ck_rounds_context CHECK (
        ("Flavour" IS NOT NULL) = ("Mode" = 'sabor') AND
        ("Brand" IS NOT NULL) = ("Mode" = 'marca')),
    CONSTRAINT ck_rounds_picked CHECK (("PickedSlot" IS NOT NULL) = ("Status" = 'picked')),
    CONSTRAINT ck_rounds_closed CHECK (("ClosedAt" IS NULL) = ("Status" = 'open'))
);
-- A voter has one open round per question; reloading brings the same cards.
CREATE UNIQUE INDEX idx_rounds_open
    ON "Rounds" ("UserId", "Mode", COALESCE("Flavour", ''), COALESCE("Brand", ''))
    WHERE "Status" = 'open';
CREATE INDEX idx_rounds_user ON "Rounds" ("UserId", "ClosedAt" DESC);
CREATE INDEX idx_rounds_picked ON "Rounds" ("ClosedAt") WHERE "Status" = 'picked';

CREATE TABLE "RoundCards" (
    "Id"      BIGINT      GENERATED ALWAYS AS IDENTITY CONSTRAINT pk_round_cards PRIMARY KEY,
    "Round"   VARCHAR(36) NOT NULL
        CONSTRAINT fk_round_cards_round REFERENCES "Rounds" ("Id") ON DELETE CASCADE,
    "Slot"    SMALLINT    NOT NULL CONSTRAINT ck_round_cards_slot CHECK ("Slot" BETWEEN 1 AND 4),
    "Torro"   VARCHAR(36)
        CONSTRAINT fk_round_cards_torro REFERENCES "Torrons" ("Id") ON DELETE CASCADE,
    "Brand"   VARCHAR(36)
        CONSTRAINT fk_round_cards_brand REFERENCES "Brands" ("Id") ON DELETE CASCADE,
    -- Swapped out by the voter ("no l'he tastat"): kept for the record, never
    -- counted as a loss.
    "Untried" BOOLEAN     NOT NULL DEFAULT FALSE,
    CONSTRAINT ck_round_cards_subject CHECK (("Torro" IS NULL) <> ("Brand" IS NULL))
);
CREATE UNIQUE INDEX idx_round_cards_slot ON "RoundCards" ("Round", "Slot") WHERE NOT "Untried";
-- A card appears once per round, even after being swapped out.
CREATE UNIQUE INDEX idx_round_cards_torro_once ON "RoundCards" ("Round", "Torro");
CREATE UNIQUE INDEX idx_round_cards_brand_once ON "RoundCards" ("Round", "Brand");
CREATE INDEX idx_round_cards_torro ON "RoundCards" ("Torro");

-- Brands a voter has said they don't know; "Tastings" for brands.
CREATE TABLE "UnknownBrands" (
    "UserId"    VARCHAR(36) NOT NULL
        CONSTRAINT fk_unknown_brands_user REFERENCES "Users" ("Id") ON DELETE CASCADE,
    "Brand"     VARCHAR(36) NOT NULL
        CONSTRAINT fk_unknown_brands_brand REFERENCES "Brands" ("Id") ON DELETE CASCADE,
    "CreatedAt" TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT pk_unknown_brands PRIMARY KEY ("UserId", "Brand")
);

-- Four browsing families: clàssics (ametlla), cremosos (crema), xocolata and
-- creatius (especialitat). "Family" is not shown anywhere before this.
UPDATE "ProductTypes" SET "Family" = 'crema'
 WHERE "Id" IN ('trufa', 'praline', 'massapa', 'fruita');
