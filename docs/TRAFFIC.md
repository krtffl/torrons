# Where visitors come from

The app records each visit that starts outside torro.cat in `Arrivals`
(migration 26), next to the anonymous visitor id that votes already use. That
is what makes "do people from Google vote?" answerable.

## Reading it

```bash
psql -v since=2026-12-25 -v until=2027-01-07 -f tools/reports/arrivals.sql
```

It is read-only and lists visitors, voters and votes by source, the landing
pages, and arrivals per day. Without dates it covers the last 30 days.

For a live view, Prometheus has `torro_arrivals_total{channel,visitor}`.

## Channels

| Channel | What it is |
|---|---|
| `search` | Google, Bing, DuckDuckGo... The words searched are never sent; Search Console has those. |
| `ai` | ChatGPT, Perplexity, Gemini... |
| `social` | Facebook, Instagram, X, Telegram web... |
| `shared` | Our own share buttons (`?via=whatsapp`, `copy`, `leaderboard`...) and friend invites |
| `email` | Gmail, Outlook, Yahoo on the web |
| `link` | Any other site, by host. `hidden` = a site that doesn't say which it is. `widget` = our embed. |
| `campaign` | Links we tag ourselves with `?utm_source=name` |
| `direct` | Typed, bookmarked, or opened from an app that says nothing |

WhatsApp messages carry no origin, so a link pasted by hand counts as
`direct`. Tag any link sent out on purpose: `https://torro.cat/?utm_source=press-ara`.

## People and bots

- **Bots** that name themselves, and uptime probes, are never stored. They only
  count in the metric, per request, as `visitor="bot"`.
- **Confirmed** arrivals carry the `Sec-Fetch-*` headers that browsers send
  when opening a page (Chrome, Firefox, and Safari since 16.4, 2023).
- **Unconfirmed** ones claim to be a browser without them: mostly scripts,
  plus a few old phones. Also pages a search engine or browser loads ahead of a
  click: the click then sends nothing, so it can't be told from no click. The source table counts
  unconfirmed arrivals only when that visitor voted, so visitors are
  undercounted, mostly from search; voters are not.
- A bot driving a real browser under a normal name still passes. Voters are
  the number to trust.

A visitor counts once per day and source. Clearing cookies or changing device
makes a new visitor.

## What is stored

The visitor id, time, channel, source, referring host, landing page and the
confirmed flag. No IP address, no user agent, no full referring address, and
the code in a friend invite link is dropped. No new cookie is set and no
analytics service is involved. Rows are deleted after 14 months; the encrypted
off-site database backups keep them a little longer, until they expire.
`/sobre` tells visitors about it.

This describes the table. Traefik's access log is separate, and records IP
addresses for a short time.

Anyone can invent a `via` or `utm_source` value, so be wary of unfamiliar
source names with many visitors and no votes.
