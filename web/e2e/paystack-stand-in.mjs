// A stand-in for Paystack, for tests and for trying top-ups on one machine. It is not Paystack
// and takes no money: it answers the two calls the API makes and draws a checkout page with a
// button to pay and a button to decline. Everything is forgotten when it stops.
//
//   node e2e/paystack-stand-in.mjs
//
// PORT        where it listens (4010)
// PUBLIC_URL  the address the browser reaches it at (http://localhost:PORT)
import { createServer } from "node:http";

const port = Number(process.env.PORT ?? 4010);
const publicUrl = (process.env.PUBLIC_URL ?? `http://localhost:${port}`).replace(/\/$/, "");

/** @type {Map<string, { reference: string, amount: number, currency: string, callback: string, status: string, paidAt: string | null }>} */
const transactions = new Map();

function json(res, status, body) {
  res.writeHead(status, { "Content-Type": "application/json" });
  res.end(JSON.stringify(body));
}

async function read(req) {
  let text = "";
  for await (const chunk of req) text += chunk;
  return text;
}

function escape(text) {
  return String(text).replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`);
}

function page(t) {
  const amount = `₦${(t.amount / 100).toLocaleString("en-NG")}`;
  return `<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Test checkout</title>
<style>body{font:16px system-ui;max-width:22rem;margin:2rem auto;padding:0 1rem}button{display:block;width:100%;min-height:3rem;margin:.75rem 0;font:inherit}</style>
<h1>Test checkout</h1><p>This is a stand-in for Paystack. No money moves.</p><p>Amount: <strong>${escape(amount)}</strong></p>
<form method="post"><button name="answer" value="pay">Pay</button><button name="answer" value="decline">Decline</button></form></html>`;
}

const server = createServer(async (req, res) => {
  const { pathname } = new URL(req.url ?? "/", publicUrl);
  try {
    if (req.method === "GET" && pathname === "/health") return json(res, 200, { ok: true });

    if (pathname.startsWith("/transaction/")) {
      if (!/^Bearer sk_test_/.test(req.headers.authorization ?? "")) return json(res, 401, { status: false, message: "Invalid key" });
      if (req.method === "POST" && pathname === "/transaction/initialize") {
        const { reference, amount, currency, email, callback_url: callback } = JSON.parse(await read(req));
        if (!reference || !email || !Number.isInteger(amount) || amount <= 0) return json(res, 400, { status: false, message: "Invalid request" });
        if (transactions.has(reference)) return json(res, 400, { status: false, message: "Duplicate Transaction Reference" });
        transactions.set(reference, { reference, amount, currency, callback, status: "abandoned", paidAt: null });
        return json(res, 200, {
          status: true,
          message: "Authorization URL created",
          data: { authorization_url: `${publicUrl}/checkout/${encodeURIComponent(reference)}`, access_code: reference, reference },
        });
      }
      const wanted = pathname.match(/^\/transaction\/verify\/([^/]+)$/);
      if (req.method === "GET" && wanted) {
        const t = transactions.get(decodeURIComponent(wanted[1]));
        if (!t) return json(res, 404, { status: false, message: "Transaction reference not found." });
        const gateway = { success: "Successful", failed: "Declined" }[t.status] ?? "The transaction was not completed";
        return json(res, 200, {
          status: true,
          message: "Verification successful",
          data: { status: t.status, reference: t.reference, amount: t.amount, currency: t.currency, channel: "card", gateway_response: gateway, paid_at: t.paidAt },
        });
      }
    }

    const checkout = pathname.match(/^\/checkout\/([^/]+)$/);
    const t = checkout && transactions.get(decodeURIComponent(checkout[1]));
    if (t && req.method === "GET") {
      res.writeHead(200, { "Content-Type": "text/html; charset=utf-8" });
      return res.end(page(t));
    }
    if (t && req.method === "POST") {
      const answer = new URLSearchParams(await read(req)).get("answer");
      if (t.status !== "success") {
        t.status = answer === "pay" ? "success" : "failed";
        t.paidAt = answer === "pay" ? new Date().toISOString() : null;
      }
      const back = new URL(t.callback);
      back.searchParams.set("trxref", t.reference);
      back.searchParams.set("reference", t.reference);
      res.writeHead(303, { Location: back.toString() });
      return res.end();
    }
    json(res, 404, { status: false, message: "Not found" });
  } catch (err) {
    json(res, 400, { status: false, message: err instanceof Error ? err.message : "Bad request" });
  }
});

server.listen(port, () => console.log(`Paystack stand-in on ${publicUrl}`));
for (const signal of ["SIGINT", "SIGTERM"]) process.on(signal, () => process.exit(0));
