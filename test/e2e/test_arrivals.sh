#!/usr/bin/env bash
# Where visitors come from (docs/TRAFFIC.md): what is stored, once, for whom.

printf '\n\033[1m[arrivals]\033[0m\n'

_UA='Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36'
_NAV=(-H 'Sec-Fetch-Mode: navigate' -H 'Sec-Fetch-Dest: document')

# arrivals_of USER -> "channel/source landing confirmed" lines
arrivals_of() {
	PSQL -t -A -c "SELECT \"Channel\"||'/'||\"Source\"||' '||\"Landing\"||' '||\"Confirmed\" FROM \"Arrivals\" WHERE \"UserId\"='$1' ORDER BY \"Id\""
}
assert_arrivals() {
	local id="$1" desc="$2" want="$3" got
	got="$(arrivals_of "$4")"
	if [[ "$got" == "$want" ]]; then _ok "[$id] $desc"; else _no "[$id] $desc (got '$got', want '$want')"; fi
}

PSQL -q -c "INSERT INTO \"Users\"(\"Id\") VALUES ('e2e-arr-1'),('e2e-arr-2'),('e2e-arr-3'),('e2e-arr-4'),('e2e-arr-5'),('e2e-arr-6') ON CONFLICT DO NOTHING; DELETE FROM \"Arrivals\" WHERE \"UserId\" LIKE 'e2e-arr-%'" >/dev/null

_c1=(-A "$_UA" -b 'torrons_user_id=e2e-arr-1' "${_NAV[@]}")
curl_code GET /marques "${_c1[@]}" -e 'https://www.google.es/' >/dev/null
curl_code GET /supermercats "${_c1[@]}" -e 'https://www.google.es/' >/dev/null
curl_code GET /sobre "${_c1[@]}"  >/dev/null
curl_code GET /marques "${_c1[@]}" -e 'https://torro.cat/' >/dev/null
assert_arrivals ARR1 "one row per day and source; later direct and internal loads add none" "search/google /marques true" e2e-arr-1

_c2=(-A "$_UA" -b 'torrons_user_id=e2e-arr-2' "${_NAV[@]}")
curl_code GET '/marques?via=whatsapp' "${_c2[@]}" >/dev/null
curl_code GET /marques "${_c2[@]}" -e 'https://www.bing.com/' >/dev/null
assert_arrivals ARR2 "a second source the same day adds a row" "$(printf 'shared/whatsapp /marques true\nsearch/bing /marques true')" e2e-arr-2

_c3=(-b 'torrons_user_id=e2e-arr-3')
curl_code GET /marques "${_c3[@]}" -A 'Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)' >/dev/null
curl_code GET /.env "${_c3[@]}" -A "$_UA" >/dev/null
curl_code GET /no-such-page "${_c3[@]}" -A "$_UA" >/dev/null
assert_arrivals ARR3 "crawlers, file probes and 404s are not stored" "" e2e-arr-3

_c4=(-A "$_UA" -b 'torrons_user_id=e2e-arr-4' "${_NAV[@]}" -e 'https://www.google.es/')
curl_code GET /marques "${_c4[@]}" -H 'Sec-Purpose: prefetch' >/dev/null
assert_arrivals ARR6 "a prefetched result is unconfirmed" "search/google /marques false" e2e-arr-4
curl_code GET /marques "${_c4[@]}" >/dev/null
assert_arrivals ARR7 "opening it confirms the same row" "search/google /marques true" e2e-arr-4

_c5=(-A "$_UA" -b 'torrons_user_id=e2e-arr-5' "${_NAV[@]}" -H 'Sec-Fetch-Site: cross-site')
curl_code GET '/marques?via=whatsapp' "${_c5[@]}" >/dev/null
curl_code GET /marques "${_c5[@]}" >/dev/null
assert_arrivals ARR8 "an unknown origin adds nothing after a known one" "shared/whatsapp /marques true" e2e-arr-5

_c6=(-A "$_UA" -b 'torrons_user_id=e2e-arr-6' "${_NAV[@]}")
curl_code GET /marques "${_c6[@]}" -H 'Sec-Purpose: prefetch;prerender' >/dev/null
curl_code GET /marques "${_c6[@]}" >/dev/null
assert_arrivals ARR9 "a real direct visit confirms a preloaded one" "direct/direct /marques true" e2e-arr-6

assert_body_contains ARR4 "share links carry their tag" 'via%3Dwhatsapp' GET /marques
assert_body_contains ARR5 "canonical address stays untagged" '<link rel="canonical" href="https://torro.cat/marques">' GET '/marques?via=whatsapp'
