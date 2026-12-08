// Read-path load test for the Christmas peak (press day, Reis).
//
// Read-only on purpose: it never casts a vote, so it is safe against prod.
//
// The app rate-limits pages to 300/min per client IP, so one load generator
// hitting https://torro.cat gets 429s past ~5 req/s. Two ways to run it:
//
// 1. Through the internet, at a per-IP-safe rate (checks TLS + Traefik):
//      k6 run -e BASE=https://torro.cat -e RATE=4 test/load/peak.js
// 2. At full rate from inside the swarm, straight at the app service. The
//    app trusts X-Forwarded-For from private peers, so each request below
//    carries a random client IP and the per-IP limit behaves as it would
//    for many real visitors (one-off service on the traefik-public overlay;
//    remove it afterwards):
//      BASE=http://<stack>_torrons-api:3000 RATE=30   (docker service ls)
//
// Pass criteria mirror the plan's SLOs: p95 under 300 ms and under 0.5%
// errors at the target rate. Default target is 30 page views per second
// (~100k an hour), well above anything seen so far; raise RATE to probe.
import http from 'k6/http';
import { check } from 'k6';

const BASE = __ENV.BASE || 'http://localhost:3000';
const RATE = Number(__ENV.RATE || 30);

export const options = {
  scenarios: {
    peak: {
      executor: 'ramping-arrival-rate',
      startRate: 1,
      timeUnit: '1s',
      preAllocatedVUs: 50,
      maxVUs: 300,
      stages: [
        { target: RATE, duration: '1m' },
        { target: RATE, duration: '3m' },
        { target: 0, duration: '30s' },
      ],
    },
  },
  thresholds: {
    http_req_failed: ['rate<0.005'],
    http_req_duration: ['p(95)<300'],
  },
};

// Weighted towards what press and search traffic lands on.
const pages = [
  ['/', 20],
  ['/ranquing-torrons-nadal-2026', 15],
  ['/es/ranking-turrones-navidad-2026', 15],
  ['/supermercats', 10],
  ['/marques', 10],
  ['/tipus/tou', 8],
  ['/tipus/dur', 6],
  ['/ranquing-de-torrons', 6],
  ['/classes', 10],
];
const total = pages.reduce((s, [, w]) => s + w, 0);

function pick() {
  let r = Math.random() * total;
  for (const [path, w] of pages) {
    if ((r -= w) < 0) return path;
  }
  return '/';
}

function randomIp() {
  const o = () => 1 + Math.floor(Math.random() * 254);
  return `${o()}.${o()}.${o()}.${o()}`;
}

export default function () {
  const res = http.get(BASE + pick(), {
    headers: { 'Accept-Encoding': 'gzip', 'X-Forwarded-For': randomIp() },
  });
  check(res, { 'status 200': (r) => r.status === 200 });
}
