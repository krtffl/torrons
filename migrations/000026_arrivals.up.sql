-- Where visitors come from: one row per visitor, day and source.
--
-- No IP address and no user agent, on purpose. See docs/TRAFFIC.md.
CREATE TABLE "Arrivals" (
    "Id"        BIGINT       GENERATED ALWAYS AS IDENTITY CONSTRAINT pk_arrivals PRIMARY KEY,
    -- "Users"."Id", without a foreign key: clearing out users who never
    -- voted must not change past visitor counts.
    "UserId"    VARCHAR(36)  NOT NULL,
    "ArrivedAt" TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    -- Calendar day in Catalonia.
    "Day"       DATE         NOT NULL DEFAULT (NOW() AT TIME ZONE 'Europe/Madrid')::date,
    -- search, ai, social, shared, email, link, campaign, direct.
    "Channel"   VARCHAR(16)  NOT NULL,
    -- google, whatsapp, forocoches.com...
    "Source"    VARCHAR(100) NOT NULL,
    -- Referring host only, never the full address.
    "Host"      VARCHAR(100) NOT NULL DEFAULT '',
    "Landing"   VARCHAR(200) NOT NULL,
    -- A real browser opened the page. False for likely scripts and for
    -- pages a search engine loaded ahead of a click.
    "Confirmed" BOOLEAN      NOT NULL
);
CREATE UNIQUE INDEX idx_arrivals_once ON "Arrivals" ("UserId", "Day", "Source");
CREATE INDEX idx_arrivals_at ON "Arrivals" ("ArrivedAt");
