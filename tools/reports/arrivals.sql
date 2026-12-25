-- Where visitors came from and whether they voted. Read-only.
-- Usage: psql -v since=2026-12-25 -v until=2027-01-07 -f arrivals.sql
-- Both days are included; by default, the last 30 days. See docs/TRAFFIC.md.
\if :{?since}
\else
SELECT (NOW() AT TIME ZONE 'Europe/Madrid')::date - 29 AS since \gset
\endif
\if :{?until}
\else
\set until infinity
\endif

BEGIN READ ONLY;

\echo 'By source. A visitor counts once, under the first source that is not direct.'
WITH votes AS (
    SELECT "UserId", "Timestamp" AT TIME ZONE 'UTC' AS at FROM "Results"
    UNION ALL
    SELECT "UserId", "CreatedAt" AT TIME ZONE 'UTC' FROM "BracketMatchVotes"
    UNION ALL
    SELECT "UserId", "ClosedAt" FROM "Rounds" WHERE "Status" = 'picked'
), last_votes AS (
    SELECT "UserId", MAX(at) AS at FROM votes
    WHERE (at AT TIME ZONE 'Europe/Madrid')::date <= :'until'::date
    GROUP BY "UserId"
), arrivals AS (
    SELECT a.* FROM "Arrivals" a
    LEFT JOIN last_votes l ON l."UserId" = a."UserId"
    -- Unconfirmed arrivals only count for people who went on to vote.
    WHERE (a."Confirmed" OR l.at >= a."ArrivedAt" - INTERVAL '1 minute')
      AND "Day" BETWEEN :'since'::date AND :'until'::date
), visitors AS (
    SELECT DISTINCT ON ("UserId")
           "UserId", "Channel", "Source",
           MIN("ArrivedAt") OVER (PARTITION BY "UserId") AS first_at
    FROM arrivals
    ORDER BY "UserId", ("Channel" = 'direct'), "ArrivedAt"
), counted AS (
    SELECT v."Channel", v."Source", v."UserId", COUNT(votes.at) AS n
    FROM visitors v
    LEFT JOIN votes ON votes."UserId" = v."UserId"
        AND votes.at >= v.first_at - INTERVAL '1 minute'
        AND (votes.at AT TIME ZONE 'Europe/Madrid')::date <= :'until'::date
    GROUP BY v."Channel", v."Source", v."UserId", v.first_at
)
SELECT COALESCE("Channel", 'TOTAL') AS channel, COALESCE("Source", '') AS source,
       COUNT(*) AS visitors,
       COUNT(*) FILTER (WHERE n > 0) AS voters,
       ROUND(100.0 * COUNT(*) FILTER (WHERE n > 0) / COUNT(*), 1) AS voter_pct,
       SUM(n) AS votes
FROM counted
GROUP BY GROUPING SETS (("Channel", "Source"), ())
HAVING COUNT(*) > 0
ORDER BY GROUPING("Channel") DESC, visitors DESC, channel, source;

\echo 'Landing pages'
SELECT "Channel" AS channel, "Landing" AS landing, COUNT(*) AS arrivals
FROM "Arrivals"
WHERE "Confirmed" AND "Day" BETWEEN :'since'::date AND :'until'::date
GROUP BY 1, 2 ORDER BY 3 DESC, 1, 2 LIMIT 25;

\echo 'Arrivals per day. Unconfirmed: likely scripts, or results loaded by a search engine and maybe never opened.'
SELECT "Day" AS day, COUNT(*) FILTER (WHERE "Confirmed") AS confirmed,
       COUNT(*) FILTER (WHERE NOT "Confirmed") AS unconfirmed
FROM "Arrivals"
WHERE "Day" BETWEEN :'since'::date AND :'until'::date
GROUP BY 1 ORDER BY 1;

COMMIT;
