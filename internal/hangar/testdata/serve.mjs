// Serves the hand-written pledges pages on this PC, for trying the hangar
// window without RSI:
//
//   node internal/hangar/testdata/serve.mjs 8790
//   go run ./cmd/spoolup --dev . --hangar-url http://127.0.0.1:8790/en/account/pledges
//
// /en/account/pledges?page=1 and 2 are the two fixture pages, any later page
// the empty list. --hangar-url http://127.0.0.1:8790/signin starts on the
// sign-in stand-in, which tries another site, then goes to the list.

import { createServer } from "node:http";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const page = (n) => readFileSync(join(here, n), "utf8");
const port = Number(process.argv[2] || 8790);

createServer((req, res) => {
  const u = new URL(req.url, "http://127.0.0.1");
  let body = null;
  if (u.pathname === "/en/account/pledges") {
    const n = Number(u.searchParams.get("page") || 1);
    body = n === 1 ? page("page1.html") : n === 2 ? page("page2.html") : page("empty.html");
  } else if (u.pathname === "/signin") {
    // "Signing in": tries to leave for another site (the window refuses it),
    // then goes on to the pledge list as RSI does after a sign-in.
    body = page("signin.html").replace("</body>", `<script>
      setTimeout(() => { location.href = "https://example.com/"; }, 300);
      setTimeout(() => { location.href = "/en/account/pledges"; }, 2000);
    </script></body>`);
  }
  console.log(req.method, req.url, body ? 200 : 404);
  res.writeHead(body ? 200 : 404, { "Content-Type": "text/html; charset=utf-8" });
  res.end(body || "not found");
}).listen(port, "127.0.0.1", () => console.log(`fixture on http://127.0.0.1:${port}/en/account/pledges`));
