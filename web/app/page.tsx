import { readFileSync } from "node:fs";
import { join } from "node:path";
import Script from "next/script";

// Fixed local artwork and controls only. User answers never enter the HTML template.
const scene = readFileSync(join(process.cwd(), "app/scene.html"), "utf8");

export default function Home() {
  return (
    <>
      <div dangerouslySetInnerHTML={{ __html: scene }} />
      <noscript>Enable JavaScript to try the Alter local demo.</noscript>
      <Script src="/experience.js" strategy="afterInteractive" />
    </>
  );
}
