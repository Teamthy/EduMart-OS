// The rush before an exam: every second more students start a full mock, answer, hand in all
// 180 questions and read the result, while as many others practise. Each does in twenty seconds
// what takes a real student two hours, so the load per student is far heavier than life.
import http from "k6/http";
import crypto from "k6/crypto";
import encoding from "k6/encoding";
import { check, sleep } from "k6";
import { Counter } from "k6/metrics";

const API = __ENV.API || "http://localhost:8090";
const SECRET = __ENV.AUTH_JWT_SECRET || "local-only-jwt-secret-at-least-32-characters";
const ISSUER = __ENV.AUTH_ISSUER || "http://localhost:9999";
// Students starting a full mock each second. 10 is 36,000 an hour.
const RATE = Number(__ENV.RATE || 10);
const HOLD = __ENV.HOLD || "40s";
const arrivals = (exec, rate) => ({
  executor: "ramping-arrival-rate", exec, startRate: 0, timeUnit: "1s", preAllocatedVUs: rate * 30, gracefulStop: "15s",
  stages: [{ duration: "5s", target: rate }, { duration: HOLD, target: rate }],
});

const wrong = new Counter("unexpected_replies");

export const options = {
  scenarios: {
    mocks: arrivals("sitMock", RATE),
    practice: arrivals("practise", RATE),
  },
  thresholds: {
    http_req_failed: ["rate<0.001"],
    unexpected_replies: ["count==0"],
    dropped_iterations: ["count==0"],
    // The brief's budget is 200 ms at the 95th percentile for fetching questions.
    "http_req_duration{name:start mock}": ["p(95)<200"],
    "http_req_duration{name:open mock}": ["p(95)<200"],
    "http_req_duration{name:save answer}": ["p(95)<200"],
    "http_req_duration{name:save all}": ["p(95)<200"],
    "http_req_duration{name:submit mock}": ["p(95)<200"],
    "http_req_duration{name:start practice}": ["p(95)<200"],
    "http_req_duration{name:check answer}": ["p(95)<200"],
    "http_req_duration{name:catalogue}": ["p(95)<200"],
  },
  summaryTrendStats: ["med", "p(95)", "p(99)", "max"],
};

const b64 = (v) => encoding.b64encode(JSON.stringify(v), "rawurl");
function student() {
  const head = b64({ alg: "HS256", typ: "JWT" });
  const body = b64({ sub: uuid(), aud: "authenticated", iss: ISSUER, exp: Math.floor(Date.now() / 1000) + 3600, user_metadata: { first_name: "Load" } });
  const mac = crypto.hmac("sha256", SECRET, `${head}.${body}`, "base64rawurl");
  return { Authorization: `Bearer ${head}.${body}.${mac}`, "Content-Type": "application/json", "Accept-Encoding": "gzip" };
}
function uuid() {
  const b = new Uint8Array(crypto.randomBytes(16));
  b[6] = (b[6] & 0x0f) | 0x40;
  b[8] = (b[8] & 0x3f) | 0x80;
  const h = Array.from(b, (x) => x.toString(16).padStart(2, "0")).join("");
  return `${h.slice(0, 8)}-${h.slice(8, 12)}-${h.slice(12, 16)}-${h.slice(16, 20)}-${h.slice(20)}`;
}
function call(name, method, path, body, headers, want) {
  const res = http.request(method, API + path, body ? JSON.stringify(body) : null, { headers, tags: { name } });
  if (!check(res, { [`${name} is ${want}`]: (r) => r.status === want })) {
    wrong.add(1, { name, status: String(res.status) });
    return null;
  }
  return res;
}
const think = () => sleep(1 + Math.random() * 2);

export function sitMock() {
  const me = student();
  call("catalogue", "GET", "/v1/exams", null, me, 200);
  const started = call("start mock", "POST", "/v1/mock-exams", { examCode: "utme", subjectSlugs: ["english-language", "mathematics", "physics", "chemistry"] }, me, 201);
  if (!started) return;
  const mock = started.json();
  const questions = mock.questions;
  for (let i = 0; i < 8; i++) {
    think();
    const q = questions[Math.floor(Math.random() * questions.length)];
    call("save answer", "PUT", `/v1/mock-exams/${mock.id}/answers`, { answers: [{ questionId: q.id, optionId: q.options[i % 4].id, version: i + 1, timeSpentMs: 1500 }] }, me, 200);
  }
  // Hand in a finished paper: every question answered, as most students leave it.
  const rest = questions.map((q, i) => ({ questionId: q.id, optionId: q.options[i % 4].id, version: 100, timeSpentMs: 1500 }));
  call("save all", "PUT", `/v1/mock-exams/${mock.id}/answers`, { answers: rest }, me, 200);
  call("open mock", "GET", `/v1/mock-exams/${mock.id}`, null, me, 200);
  call("submit mock", "POST", `/v1/mock-exams/${mock.id}/submit`, null, me, 200);
}

export function practise() {
  const me = student();
  const made = call("start practice", "POST", "/v1/practice-sets", { examCode: "utme", subjectSlug: "biology", count: 10 }, me, 201);
  if (!made) return;
  const set = made.json();
  for (const q of set.questions) {
    think();
    call("check answer", "POST", `/v1/practice-sets/${set.id}/answers`, { questionId: q.id, optionId: q.options[0].id, timeSpentMs: 1500 }, me, 200);
  }
}
