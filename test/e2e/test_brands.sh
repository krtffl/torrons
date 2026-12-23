#!/usr/bin/env bash
# Multi-brand catalogue: arenas, brand display and "No l'he provat" (skip).
section "BRANDS — arenas, brand display, skip"

C_BRANDS='torrons_user_id=e2e-user-brands'
PSQL -q -c "INSERT INTO \"Users\"(\"Id\",\"VoteCount\",\"ClassVotes\") VALUES ('e2e-user-brands',0,'{}') ON CONFLICT (\"Id\") DO NOTHING" >/dev/null

assert_body_contains B01 "classes page lists brand arenas" 'href="/classes/arena-tou/vote"' GET /classes
assert_status        B02 "arena vote screen"              200 GET /classes/arena-tou/vote
# The two sides of an arena duel are different brands, so the brand is the big line.
_brands="$(PSQL -t -A -c 'SELECT "Name" FROM "Brands"')"
_title="$(curl_body GET /classes/arena-tou/vote | grep -o 'class="duel-card__title[^>]*>[^<]*' | sed 's/.*>//' | head -1)"
if [[ -n "$_title" ]] && grep -qxF "$_title" <<<"$_brands"; then _ok "[B03] duel card leads with the brand"; else _no "[B03] duel card title is not a brand ('${_title}')"; fi
assert_body_contains B04 "duel card offers skip"          "/skip?id=" GET /classes/arena-tou/vote

# Arena pairings are cross-brand only.
_same="$(PSQL -t -A -c 'SELECT count(*) FROM "Pairings" p JOIN "Torrons" a ON a."Id"=p."Torro1" JOIN "Torrons" b ON b."Id"=p."Torro2" WHERE p."Class" LIKE $$arena-%$$ AND a."Brand"=b."Brand"' | tr -d '[:space:]')"
if [[ "$_same" == "0" ]]; then _ok "[B05] no same-brand matchups in arenas"; else _no "[B05] $_same same-brand arena matchup(s)"; fi

# Skip a product, then it must not come back for that voter.
_p="$(PSQL -t -A -F'|' -c 'SELECT "Id","Torro1" FROM "Pairings" WHERE "Class"=$$arena-tou$$ LIMIT 1')"
_pid="${_p%%|*}"; _skipped="${_p##*|}"
assert_status B06 "skip a product in the duel" 200 POST "/pairings/${_pid}/skip?id=${_skipped}" -b "$C_BRANDS"
_tried="$(PSQL -t -A -c "SELECT \"Tried\" FROM \"Tastings\" WHERE \"UserId\"='e2e-user-brands' AND \"Torro\"='${_skipped}'" | tr -d '[:space:]')"
if [[ "$_tried" == "f" ]]; then _ok "[B07] skip recorded as not tried"; else _no "[B07] tasting not recorded (got '${_tried}')"; fi

_seen=0
for _ in $(seq 1 25); do
	if curl_body GET /classes/arena-tou/vote -b "$C_BRANDS" | grep -q "id=${_skipped}\""; then _seen=$((_seen + 1)); fi
done
if [[ "$_seen" == "0" ]]; then _ok "[B08] skipped product absent from 25 next duels"; else _no "[B08] skipped product served $_seen/25 times"; fi

assert_status B09 "skip with a torró outside the pairing" 400 POST "/pairings/${_pid}/skip?id=not-in-pairing" -b "$C_BRANDS"
assert_status B10 "skip on unknown pairing"               404 POST "/pairings/00000000-0000-0000-0000-000000000000/skip?id=x" -b "$C_BRANDS"

# Product page carries the real brand, in the page and in Product schema.
_hb="$(PSQL -t -A -c 'SELECT "Id" FROM "Torrons" WHERE "Brand"=$$hacendado$$ AND "Type"=$$tou$$ ORDER BY "Id" LIMIT 1' | tr -d '[:space:]')"
assert_body_contains B11 "product page brand schema" '"name": "Hacendado"' GET "/torro/${_hb}"

section "BRANDS — league, supermarket, brand and type pages"
assert_status        B20 "brand league"                 200 GET /marques
assert_body_contains B21 "league lists an own-brand"     "Hacendado" GET /marques
assert_status        B22 "supermarket league"           200 GET /supermercats
assert_body_contains B23 "supermarket league shows €/kg" "€/kg" GET /supermercats
assert_status        B24 "brand page"                   200 GET /marques/hacendado
assert_body_contains B25 "brand page names manufacturer" "Antiu Xixona" GET /marques/hacendado
assert_status        B26 "type page"                    200 GET /tipus/tou
assert_status        B27 "unknown brand -> 404"         404 GET /marques/no-such-brand
assert_status        B28 "specialty has no type page"   404 GET /tipus/especialitat
assert_body_contains B29 "sitemap lists brand pages"     "/marques/hacendado" GET /sitemap.xml
assert_body_contains B30 "sitemap lists type pages"      "/tipus/tou" GET /sitemap.xml

# With no votes the lead must not crown anyone.
assert_body_contains B31 "no winner claimed without votes" "Encara no hi ha prou duels" GET /tipus/guirlatxe

# JSON-LD on the league pages must parse.
_bad=0
for _u in /marques /supermercats /marques/vicens /tipus/dur; do
	if ! curl_body GET "$_u" | python3 -c '
import sys, re, json
for m in re.findall(r"<script type=\"application/ld\+json\">(.*?)</script>", sys.stdin.read(), re.S):
    json.loads(m)' 2>/dev/null; then _bad=$((_bad + 1)); fi
done
if [[ "$_bad" == "0" ]]; then _ok "[B32] league JSON-LD parses on 4 pages"; else _no "[B32] $_bad page(s) with invalid JSON-LD"; fi

# B33: the Vicens ranking pages stay Vicens-only (no own-brand products, no
# "Duel de marques" arena categories leaking in from ListFiltered).
_body="$(curl -s "$BASE_URL/millors-torrons-vicens")"
if grep -qiE 'Hacendado|Favorina|Duel de marques' <<<"$_body"; then
  _no "[B33] /millors-torrons-vicens lists other brands or arena categories"
else
  _ok "[B33] /millors-torrons-vicens is Vicens-only"
fi
