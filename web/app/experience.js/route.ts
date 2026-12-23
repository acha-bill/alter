import { readFileSync } from "node:fs";
import { join } from "node:path";

export const dynamic = "force-static";

export function GET() {
  const files = ["landscape", "nav", "island", "store", "intention", "events", "discovery", "chat", "journey"];
  const source = files.map(file =>
    readFileSync(join(process.cwd(), "public/demo", file + ".js"), "utf8")
  ).join("\n;\n");
  // The versioned synthetic journey, checked by fixtures/tennis.test.mjs.
  const fixture = readFileSync(join(process.cwd(), "../fixtures/v1/tennis.json"), "utf8");
  return new Response("const demoFixture = " + fixture + ";\n" + source, { headers: { "Content-Type": "text/javascript; charset=utf-8" } });
}
