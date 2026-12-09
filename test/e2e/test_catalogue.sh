#!/usr/bin/env bash
# Catalogue wave 2 (migration 000023): every 2026 product, arenas from the DB,
# discontinued products out of the duels.
section "CATALOGUE — 2026 wave"

_n="$(PSQL -t -A -c 'SELECT COUNT(*) FROM "Torrons" WHERE NOT "Discontinued"' | tr -d '[:space:]')"
if (( _n >= 900 )); then _ok "[CAT01] $_n active products"; else _no "[CAT01] only $_n active products"; fi

_b="$(PSQL -t -A -c 'SELECT COUNT(DISTINCT "Brand") FROM "Torrons" WHERE NOT "Discontinued"' | tr -d '[:space:]')"
if (( _b >= 35 )); then _ok "[CAT02] $_b brands with products"; else _no "[CAT02] only $_b brands"; fi

_a="$(PSQL -t -A -c 'SELECT COUNT(*) FROM "Classes" WHERE "ProductType" IS NOT NULL' | tr -d '[:space:]')"
if [[ "$_a" == "15" ]]; then _ok "[CAT03] 15 arenas"; else _no "[CAT03] $_a arenas, want 15"; fi

_np="$(PSQL -t -A -c 'SELECT COUNT(*) FROM "Torrons" t WHERE NOT t."Discontinued" AND NOT EXISTS (SELECT 1 FROM "Pairings" p WHERE t."Id" IN (p."Torro1", p."Torro2"))' | tr -d '[:space:]')"
if [[ "$_np" == "0" ]]; then _ok "[CAT04] every active product has duels"; else _no "[CAT04] $_np active products without any pairing"; fi

_dp="$(PSQL -t -A -c 'SELECT COUNT(*) FROM "Torrons" WHERE "Discontinued" AND "Brand" = $$vicens$$' | tr -d '[:space:]')"
if (( _dp >= 15 )); then _ok "[CAT05] $_dp discontinued Vicens products kept"; else _no "[CAT05] $_dp discontinued Vicens products"; fi

# Discontinued products never come up in a duel: 30 draws from the Vicens
# "Novetats" class, where most of them were.
_disc_ids="$(PSQL -t -A -c 'SELECT "Id" FROM "Torrons" WHERE "Discontinued"' | tr '\n' ' ')"
_seen=0
for _i in $(seq 1 30); do
  _html="$(curl_body GET /classes/2/vote -b "$C_BRANDS")"
  for _d in $_disc_ids; do grep -q "$_d" <<<"$_html" && _seen=$((_seen + 1)); done
done
if [[ "$_seen" == "0" ]]; then _ok "[CAT06] no discontinued product in 30 duels"; else _no "[CAT06] discontinued product served $_seen times"; fi

assert_status CAT07 "new arena type page" 200 GET "/tipus/festuc"
assert_status CAT08 "especialitat has no type ranking" 404 GET "/tipus/especialitat"
assert_body_contains CAT09 "new own-brand in the supermarket league" 'Bonpreu' GET "/supermercats"

# 000023 is idempotent: re-applying it changes nothing.
_before="$(PSQL -t -A -c 'SELECT (SELECT COUNT(*) FROM "Torrons") || $$/$$ || (SELECT COUNT(*) FROM "ProductPrices") || $$/$$ || (SELECT COUNT(*) FROM "Brands")')"
if PSQL -q -v ON_ERROR_STOP=1 -1 -f - >/dev/null 2>&1 < "$ROOT/migrations/000023_catalogue_2026.up.sql"; then _rerun=ok; else _rerun=failed; fi
_after="$(PSQL -t -A -c 'SELECT (SELECT COUNT(*) FROM "Torrons") || $$/$$ || (SELECT COUNT(*) FROM "ProductPrices") || $$/$$ || (SELECT COUNT(*) FROM "Brands")')"
if [[ "$_rerun" == "ok" && "$_before" == "$_after" ]]; then _ok "[CAT10] 000023 re-run is a no-op ($_after)"; else _no "[CAT10] re-run $_rerun, counts $_before -> $_after"; fi
