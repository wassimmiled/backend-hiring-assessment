// Short load test shaped like the real traffic: reads dominate, writes are rare.
//
//   RATE_LIMIT_RPS=0 docker compose up -d --build   # the per-IP rate limit would otherwise answer 429
//   docker run --rm --network host -v "$PWD/loadtest":/scripts grafana/k6 run /scripts/ads.js
import http from 'k6/http';
import { check } from 'k6';
import { uuidv4 } from 'https://jslib.k6.io/k6-utils/1.4.0/index.js';

const BASE = __ENV.BASE_URL || 'http://localhost:8080';

export const options = {
  scenarios: {
    reads: { executor: 'constant-vus', vus: 40, duration: '15s', exec: 'read' },
    writes: { executor: 'constant-vus', vus: 2, duration: '15s', exec: 'write' },
  },
  thresholds: {
    'http_req_failed{scenario:reads}': ['rate<0.01'],
    'http_req_duration{scenario:reads}': ['p(95)<150'],
    'http_req_failed{scenario:writes}': ['rate<0.01'],
    'http_req_duration{scenario:writes}': ['p(95)<300'],
  },
};

const sorts = ['newest', 'price_asc', 'price_desc'];

export function read() {
  const roll = Math.random();
  let res;

  if (roll < 0.5) {
    res = http.get(`${BASE}/ads/${1 + Math.floor(Math.random() * 100)}`);
  } else if (roll < 0.85) {
    res = http.get(`${BASE}/ads?limit=20&sort=${sorts[Math.floor(Math.random() * sorts.length)]}`);
  } else {
    res = http.get(`${BASE}/ads?title=sofa&min_price=10`);
  }

  check(res, { 'status is 200': (r) => r.status === 200 });
}

export function write() {
  // A fresh user each time: the quota (5 ads per day and per user) is not what is measured here.
  const res = http.post(
    `${BASE}/ads`,
    JSON.stringify({ title: 'load test', price: 12.5, photo_url: 'https://example.com/a.jpg' }),
    { headers: { Authorization: uuidv4(), 'Content-Type': 'application/json' } },
  );

  check(res, { 'status is 201': (r) => r.status === 201 });
}
