-- Where visitors come from: one row per visitor, day and source.
--
-- No IP address and no user agent, on purpose. See docs/TRAFFIC.md.
CREATE TABLE "Arrivals" (
    "Id"        BIGINT       GENERATED ALWAYS AS IDENTITY CONSTRAINT pk_arrivals PRIMARY KEY,
    -- SET NULL, not CASCADE: clearing out users who never voted must not
    -- lower past visitor counts.
    "UserId"    VARCHAR(36)
        CONSTRAINT fk_arrivals_user REFERENCES "Users" ("Id") ON DELETE SET NULL,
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
    -- The request looked like a real browser opening a page.
    "Confirmed" BOOLEAN      NOT NULL
);
CREATE UNIQUE INDEX idx_arrivals_once ON "Arrivals" ("UserId", "Day", "Source");
CREATE INDEX idx_arrivals_at ON "Arrivals" ("ArrivedAt");
