import { readFileSync } from "node:fs";
import { join } from "node:path";

export const dynamic = "force-static";

export function GET() {
  return new Response(readFileSync(join(process.cwd(), "node_modules/pixi.js/dist/pixi.min.js"),"utf8"), {
    headers: { "Content-Type": "text/javascript; charset=utf-8" },
  });
}
