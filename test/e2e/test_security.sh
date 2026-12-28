#!/usr/bin/env bash
# Security regression guards: rate limiting, admin auth, identity, injection safety.
section "SECURITY — rate limiting, auth, identity, injection"

# --- admin token gate (fail-closed) ---
assert_status SEC01 "bracket create, no token -> 401"    401 POST /bracket/1/create
assert_status SEC02 "bracket create, wrong token -> 401" 401 POST /bracket/1/create -H "Authorization: Bearer wrong-token"
assert_status SEC03 "bracket advance, no token -> 401"   401 POST /bracket/00000000-0000-0000-0000-000000000000/advance
assert_header  SEC04 "401 sets WWW-Authenticate"         "www-authenticate" "Bearer" POST /bracket/1/create

# --- injection safety: metacharacter ids must behave like unknown ids, never 500-by-injection ---
assert_status SEC05 "SQL-metachar torró id is inert -> 404" \
	404 GET "/torro/x%27%3B%20DROP%20TABLE%20%22Torrons%22%3B--"
# prove the table still exists afterwards by hitting a route that reads it
assert_status SEC05b "Torrons table intact after injection attempt" 200 GET /classes/1/vote

# --- global per-IP rate limit works for a FIXED ip ---
# The page limit in internal/http/server.go. Bursts go 60 over it, because the
# limiter's window slides while they run.
RATE_LIMIT=300
_burst=$((RATE_LIMIT + 60))

# _first_429 PORT IP-FUNCTION -> number of the first blocked request, 0 if none
_first_429() {
	local port="$1" ip_of="$2" i code
	for i in $(seq 1 "$_burst"); do
		code=$(curl -s -o /dev/null -w '%{http_code}' -H "X-Forwarded-For: $("$ip_of" "$i")" "http://localhost:${port}/api/campaign/countdown")
		[[ "$code" == "429" ]] && { echo "$i"; return; }
	done
	echo 0
}
_fixed_ip() { echo 203.0.113.77; }
_rotating_ip() { echo "10.10.$(($1 / 256)).$(($1 % 256))"; }

_n="$(_first_429 "${BASE_URL##*:}" _fixed_ip)"
if ((_n > RATE_LIMIT)); then
	_ok "[SEC06] rate limit fires for a fixed IP, and only past $RATE_LIMIT/min (request $_n)"
else
	_no "[SEC06] rate limit for a fixed IP: first 429 at request $_n of $_burst, want one past $RATE_LIMIT"
fi

# --- FIXED (Batch 3): X-Forwarded-For is only honored from a trusted proxy ---
# The main suite server runs with the default trusted set (loopback trusted), so
# its XFF rotation is honored — that's why the functional tests can dodge the
# per-IP limit. To prove the bypass is CLOSED for an untrusted peer, boot a
# second instance with TRUSTED_PROXIES set to a range that EXCLUDES loopback:
# now the loopback test client is untrusted, its spoofed XFF is ignored, and all
# requests key on the real ::1 peer -> the rotation no longer bypasses the limit.
if [[ -n "${SERVER_BIN:-}" ]]; then
	_sec_port=8479
	_host="$(sed -E 's|.*@([^:/]+):.*|\1|' <<<"$DB_URL")"
	_dbport="$(sed -E 's|.*:([0-9]+)/.*|\1|' <<<"$DB_URL")"
	env -C "$ROOT" DB_HOST="$_host" DB_PORT="$_dbport" DB_USER=myUser DB_PASSWORD=myPassword \
		DB_NAME=databaseName DB_SSL_MODE=disable PORT="$_sec_port" LOGGER_LEVEL=error LOGGER_PATH= \
		ADMIN_TOKEN="$ADMIN_TOKEN" TRUSTED_PROXIES="203.0.113.0/24" \
		"$SERVER_BIN" >/dev/null 2>&1 &
	_sec_pid=$!
	disown "$_sec_pid" 2>/dev/null || true
	for _i in $(seq 1 40); do curl -s -o /dev/null "http://localhost:${_sec_port}/healthcheck" 2>/dev/null && break; sleep 0.5; done
	_n="$(_first_429 "$_sec_port" _rotating_ip)"
	kill -9 "$_sec_pid" 2>/dev/null
	# The /healthcheck poll above spent a request or two of the budget.
	if ((_n > RATE_LIMIT - 5)); then
		_ok "[SEC07] untrusted peer: spoofed rotating X-Forwarded-For ignored, rate limit enforced (request $_n)"
	else
		_no "[SEC07] untrusted peer with rotating X-Forwarded-For: first 429 at request $_n of $_burst, want one near $RATE_LIMIT"
	fi
else
	printf '  \033[36minfo\033[0m  [SEC07] skipped (SERVER_BIN not exported; run via run.sh)\n'
fi

# --- identity model: an unknown-UUID cookie is treated as anonymous (new user),
#     and /api/user/stats reflects whatever cookie is presented. This documents
#     that user identity is an unauthenticated bearer of the UUID (by design);
#     the guard exists so any future hardening (signed cookies) is noticed. ---
_forged="torrons_user_id=e2e-user-unlocked"
assert_body_contains SEC08 "user stats keyed purely off cookie UUID" \
	'"total_votes":60' GET /api/user/stats -b "$_forged"
