# Load test

`exam-spike.js` (k6) is the rush before an exam. Every second ten more students start a full
180-question mock, answer, hand in every question and read the result, and ten more practise. It
runs against a million past answers. It fails if any reply is unexpected or if any step passes
200 ms at the 95th percentile.

Never point it at staging or production: it invents students and leaves their exams behind.

It needs [k6](https://k6.io) and the local stack (`docker compose up`). It uses a database of
its own, so your local data is not touched:

```bash
./load/run.sh
```

It takes about a minute. `RATE=20 ./load/run.sh` doubles the arrivals, `DB_MAX_CONNS=8` tries
another pool size and `FRESH=1` rebuilds the filled database.

## Results, December 2026

On one 4-core machine running the API (10 connections), Postgres, Redis and k6 itself, 95th
percentile in milliseconds:

| Step | 10 new mocks a second (36,000 an hour) | 20 a second |
|---|---|---|
| Start a full mock | 80 | 3,520 |
| Save one answer | 15 | 522 |
| Save all 180 answers | 31 | 535 |
| Open the mock again | 26 | 711 |
| Submit and see the result | 58 | 564 |
| Start practice | 33 | 1,650 |
| Check a practice answer | 19 | 626 |

At 10 a second every step is inside the 200 ms budget with room to spare. At 20 the machine is
full: replies are slow, but none failed and no answer was lost. The work is spread between the
API and the database, so more of either raises the limit. These are not figures for the hosted
service, which has its own machine sizes and network; measure those before a real exam season.

What the first runs found and what changed (each figure is for the same load):

- Drawing questions counted a student's history once for every question in the bank. It is now
  gathered once and the draw reads an index only: 17 ms to 2 ms a subject.
- Saving an answer read and decoded the whole exam. It now reads one small row.
- Submitting ran two queries for each answered question, 360 for a full paper. It now runs three.
