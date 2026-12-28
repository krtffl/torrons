#!/usr/bin/env bash
# 2.0 game API (docs/GAME.md). run.sh boots the server with GAME_ENABLED=true.
section "GAME — modes, rounds and championships"

C_GAME='torrons_user_id=e2e-user-game'
C_OTHER='torrons_user_id=e2e-user-fresh'
PSQL -q -c "DELETE FROM \"Rounds\" WHERE \"UserId\"='e2e-user-game'; DELETE FROM \"Users\" WHERE \"Id\"='e2e-user-game'; INSERT INTO \"Users\"(\"Id\") VALUES ('e2e-user-game')" >/dev/null

# game_get EXPR reads JSON on stdin and prints a Python expression over it (d).
game_get() { python3 -c "import json,sys; d=json.load(sys.stdin); print($1)"; }
game_check() { if [[ "$3" == "$4" ]]; then _ok "[$1] $2 ($3)"; else _no "[$1] $2 (got '$3', want '$4')"; fi; }
game_card='(d["cards"][0].get("torro") or d["cards"][0].get("brand"))["id"]'

assert_status G01 "modes menu"              200 GET /api/game/modes -b "$C_GAME"
game_check    G02 "first visit suggests brands" "$(curl_body GET /api/game/modes -b "$C_GAME" | game_get 'd["suggested"]["mode"]')" marques
assert_status G03 "unknown mode"            400 POST "/api/game/rounds?mode=nope" -b "$C_GAME"
assert_status G04 "creative flavours are no race" 404 POST "/api/game/rounds?mode=sabor&flavour=especialitat" -b "$C_GAME"
assert_status G05 "unknown round"           404 POST "/api/game/rounds/nope/pick?card=x" -b "$C_GAME"

_r="$(curl_body POST /api/game/rounds -b "$C_GAME" -d mode=sabor -d flavour=tou)"
_rid="$(game_get 'd["id"]' <<<"$_r")"; _card="$(game_get "$game_card" <<<"$_r")"
game_check    G10 "four cards, four brands" "$(game_get 'len({c["torro"]["brand"] for c in d["cards"]})' <<<"$_r")" 4
assert_status G11 "someone else's round"    404 POST "/api/game/rounds/${_rid}/pick?card=${_card}" -b "$C_OTHER"
assert_status G12 "card outside the round"  400 POST "/api/game/rounds/${_rid}/pick?card=nope" -b "$C_GAME"
_o="$(curl_body POST "/api/game/rounds/${_rid}/pick?card=${_card}" -b "$C_GAME")"
game_check    G13 "pick answers with the next round" "$(game_get 'd["round"]["status"], len(d["next"]["cards"])' <<<"$_o")" "picked 4"
assert_status G14 "second pick"             409 POST "/api/game/rounds/${_rid}/pick?card=${_card}" -b "$C_GAME"
assert_status G15 "undo"                    200 POST "/api/game/rounds/${_rid}/undo" -b "$C_GAME"
_s="$(curl_body POST "/api/game/rounds/${_rid}/untried?card=${_card}" -b "$C_GAME")"
game_check    G16 "untried card is swapped" "$(game_get "len(d['cards']), $game_card == '$_card'" <<<"$_s")" "4 False"
assert_body_contains G17 "and remembered"   "$_card" GET /api/game/memory -b "$C_GAME"
assert_status G18 "taken back"              204 POST "/api/game/memory?torro=${_card}&known=true" -b "$C_GAME"
assert_status G19 "pass"                    200 POST "/api/game/rounds/${_rid}/pass" -b "$C_GAME"

for _scope in season all me; do
	assert_status "G2-$_scope" "brand championship"  200 GET "/api/game/championships/brands?scope=$_scope" -b "$C_GAME"
	assert_status "G3-$_scope" "torró championship"  200 GET "/api/game/championships/torrons?scope=$_scope&flavour=dur&sugar_free=true" -b "$C_GAME"
	assert_status "G4-$_scope" "flavour race"        200 GET "/api/game/championships/flavours/tou?scope=$_scope" -b "$C_GAME"
done
assert_status G50 "own table needs a voter" 401 GET "/api/game/championships/brands?scope=me" -A 'curl/8.5.0'
assert_status G51 "bad filter"              400 GET "/api/game/championships/torrons?limit=-1" -b "$C_GAME"
assert_status G52 "unknown scope"           400 GET "/api/game/championships/brands?scope=nope" -b "$C_GAME"
assert_header G53 "never cached"            Cache-Control no-store GET /api/game/championships/brands -b "$C_GAME"
