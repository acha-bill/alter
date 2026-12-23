import { expect, test, type Page } from "@playwright/test";
import { enterWorld, guard } from "./journey";

// The agent's steps play in real time, so allow for a busy machine.
test.describe.configure({ timeout: 90_000 });

const request = "I'd like to learn tennis and make friends on Saturday mornings";
const sheet = (page: Page) => page.locator("#stage section");
const heading = (page: Page, name: string) => page.getByRole("heading", { name, exact: true });
const nav = (page: Page) => page.getByRole("navigation", { name: "Primary" });
const newest = (page: Page) => page.getByRole("log").locator("p").last();

/** Presses exactly one visible button, by touch on the phone and by mouse on the desktop. */
const presser = (page: Page, isMobile: boolean) => async (name: string | RegExp, within = page.locator("body")) => {
  // Buttons may end with a decorative arrow or tick, which is part of the accessible name.
  const whole = typeof name === "string" ? new RegExp(`^${name.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}\\s*[→↗✓]?$`) : name;
  const button = within.getByRole("button", { name: whole });
  if (isMobile) await button.tap({ timeout: 20_000 });
  else await button.click({ timeout: 20_000 });
};

/** Blocks other hosts, and reports anything except a GET to the server under test. */
async function localOnly(page: Page, baseURL: string) {
  const clean = await guard(page);
  const { origin, host } = new URL(baseURL);
  const sent: string[] = [];
  page.on("request", request => {
    const url = new URL(request.url());
    if (!url.protocol.startsWith("http")) return;
    if (request.method() !== "GET" || url.origin !== origin) sent.push(`${request.method()} ${url}`);
  });
  page.on("websocket", socket => {
    if (new URL(socket.url()).host !== host) sent.push(`WebSocket ${socket.url()}`);
  });
  return () => {
    clean();
    expect(sent).toEqual([]);
  };
}

test("a fresh session reaches a demo discovery without external services", async ({ page, isMobile, baseURL }, info) => {
  const local = await localOnly(page, baseURL!);
  const press = presser(page, isMobile);
  const tab = (name: string) => press(name, nav(page));

  await test.step("personality check and results", async () => {
    await page.goto("/");
    await expect(page.getByRole("heading", { name: /Your world is/ })).toBeVisible();
    await press("Start personality check");
    await press("Just the two of us");
    await press("I ask a question");
    await press("A clear plan");
    await page.getByLabel("Your name").fill("Bill");
    await press("See my results");
    await expect(heading(page, "The quiet adventurer")).toBeVisible();
    await expect(page.locator("#reflection")).toContainText("You start with curiosity.");
  });

  await test.step("companion and name", async () => {
    await press("Meet your companion");
    await expect(heading(page, "Hello, Bill!")).toBeVisible();
    await press("Give me a name");
    await page.getByLabel("Agent name").fill("Milo");
    await press("That’s your name");
  });

  await test.step("privacy review keeps its private defaults", async () => {
    await expect(heading(page, "I’m Milo!")).toBeVisible();
    for (const detail of ["Your name", "About you", "How you like to meet"]) {
      await expect(page.getByRole("button", { name: `Private. Change who can see: ${detail}` })).toBeVisible();
    }
    await expect(sheet(page)).toContainText("Never shared, at any level: our private chat.");
    await press("Keep these settings");
  });

  await test.step("a written request becomes an editable plan", async () => {
    await page.getByLabel("Or describe it in your own words").fill(request);
    await press("Make a plan");
    await expect(heading(page, "Here’s our plan")).toBeVisible();
    await expect(sheet(page)).toContainText(`You wrote: “${request}”`);
    const row = (key: string) => page.locator(`.plan-row[data-key=${key}]`);
    await expect(row("goal")).toContainText("Find a beginner tennis partner");
    await expect(row("time")).toContainText("Saturday mornings");
    await expect(row("meeting")).toContainText("Just the two of us");
    await press("Change: When you’re free");
    await press("Weekday evenings");
    await expect(row("time").locator(".detail p")).toHaveText("Weekday evenings");
    await press("Change: When you’re free");
    await press("Saturday mornings");
    await expect(row("time").locator(".detail p")).toHaveText("Saturday mornings");
    for (const detail of ["Activity", "When you’re free"]) {
      await expect(page.getByRole("button", { name: `Matching only. Change who can see: ${detail}` })).toBeVisible();
    }
  });

  await test.step("the agent searches, talks and pauses", async () => {
    await press("Enter the World");
    await expect(nav(page).getByRole("button", { name: "World", exact: true })).toHaveAttribute("aria-current", "page");
    await expect(sheet(page)).toContainText("The Arena. I’ll look for someone to play tennis with on Saturday mornings.");
    await press("Follow Milo");
    await expect(sheet(page)).toContainText("Simulated journey · Searching");
    await press("Skip walk");
    await expect(sheet(page)).toContainText("I’ve met Daniel’s agent.");
    await press(/^Talking · See details/);
    const talk = page.getByRole("dialog", { name: "Milo is talking to Daniel’s agent" });
    await expect(talk).toContainText("Known: You’re both free on Saturday mornings.");
    await expect(talk).toContainText("No one has been contacted.");
    await press("Back", talk);
    await expect(sheet(page)).toContainText("I’ve paused to check with you.", { timeout: 20_000 });
    await press("Come home and tell me");
    await press("Skip walk");
  });

  await test.step("the discovery shows what fits and what is unknown", async () => {
    await expect(heading(page, "I’m back, Bill!")).toBeVisible();
    await expect(sheet(page)).toContainText("Daniel");
    await expect(sheet(page)).toContainText("The plan: play tennis on Saturday mornings.");
    await expect(page.locator(".discovery-fits")).toContainText("You’re both free on Saturday mornings.");
    await expect(page.locator(".discovery-unknown")).toContainText("I don’t know which court works for him.");
    const path = info.outputPath("discovery.png");
    await page.screenshot({ path, animations: "disabled" });
    await info.attach("discovery", { path, contentType: "image/png" });

    await press("Ask a follow-up");
    await press("Where would we meet?");
    await expect(page.getByRole("status")).toContainText("I’d need to ask Daniel, and this demo contacts no one.");
    await press("Back to the update");
    await press("Ask for an introduction");
    await expect(heading(page, "Waiting for mutual consent")).toBeVisible();
    await expect(sheet(page)).toContainText("No one has been contacted.");
  });

  await test.step("every tab agrees", async () => {
    await tab("Discoveries");
    await expect(page.locator(".discovery-status")).toHaveText("Waiting for mutual consent in this demo");
    await expect(sheet(page)).toContainText("1 follow-up question asked.");
    await tab("Agent");
    await expect(newest(page)).toContainText("Hi Bill, I’m Milo.");
    await page.getByLabel("Message to Milo").fill("I want to learn tennis");
    await press("Send");
    await expect(newest(page)).toContainText("which of these times are you free?");
    await press("Saturday mornings");
    await expect(newest(page)).toContainText("That’s the plan we already had, so nothing changed.");
    await tab("Chats");
    await expect(heading(page, "No chats yet")).toBeVisible();
    await tab("Intentions");
    await expect(page.locator("#plan-note")).toContainText("I found Daniel for this plan.");
  });

  await test.step("a reload keeps the name and the discovery", async () => {
    await page.reload();
    await expect(page.getByRole("heading", { name: /Welcome back,\s*Bill/ })).toBeVisible();
    await press("Continue with Milo");
    await expect(sheet(page)).toContainText("Home · Milo");
    // Opening the kept discovery during a repeat search brings the agent home first.
    await press("Follow Milo");
    await press("Skip walk");
    await expect(page.locator(".partner")).toHaveCount(1);
    await tab("Discoveries");
    await expect(heading(page, "What Milo found")).toBeVisible();
    await expect(page.locator(".discovery-status")).toHaveText("Waiting for mutual consent in this demo");
    await press("Open this discovery");
    await expect(heading(page, "I’m back, Bill!")).toBeVisible();
    await expect(page.locator(".partner")).toHaveCount(0);
  });
  local();
});

test("a changed plan discards the old discovery everywhere and finds its own person", async ({ page, isMobile, baseURL }) => {
  const local = await localOnly(page, baseURL!);
  const press = presser(page, isMobile);
  const tab = (name: string) => press(name, nav(page));
  const meet = async (place: string, person: string) => {
    await expect(sheet(page)).toContainText(`follow me to ${place}.`);
    await press("Follow Milo");
    await press("Skip walk");
    await expect(sheet(page)).toContainText(`I’ve met ${person}’s agent.`);
  };
  const bringHome = async (person: string) => {
    await press("Come home and tell me");
    await press("Skip walk");
    await expect(heading(page, "I’m back, Bill!")).toBeVisible();
    await expect(sheet(page)).toContainText(person);
  };
  const discarded = async (person: string) => {
    await tab("Discoveries");
    await expect(heading(page, "No discoveries yet")).toBeVisible();
    await expect(sheet(page)).not.toContainText(person);
    await tab("Intentions");
    await expect(page.locator("#plan-note")).toContainText("I’ll start a new search from Home.");
    await tab("World");
    await expect(sheet(page)).not.toContainText(person);
  };

  await enterWorld(page);
  await meet("The Arena", "Daniel");
  await bringHome("Daniel");

  await tab("Agent");
  await press("I’d like to meet for coffee");
  await press("Sunday afternoons");
  await expect(newest(page)).toContainText("I removed the Daniel discovery because it was for the old plan.");
  await discarded("Daniel");
  await meet("The Café", "Maya");
  await bringHome("Maya");

  await tab("Intentions");
  await press("Change: Activity");
  await press("Find a sketching buddy");
  await expect(page.locator(".plan-card").getByRole("status")).toContainText("I removed the Maya discovery");
  await discarded("Maya");

  // The chat was about coffee, but the time now belongs to the plan made in Intentions.
  await tab("Agent");
  await press("Change the time");
  await press("Weekday evenings");
  await expect(page.getByRole("log")).toContainText("Recorded. Activity: sketch outdoors. Availability: Weekday evenings.");
  await press("Open the World");
  await meet("The Studio", "Sam");
  local();
});

test("a new name, a paused search and browser Back carry across tabs", async ({ page, isMobile, baseURL }) => {
  const local = await localOnly(page, baseURL!);
  const press = presser(page, isMobile);
  const tab = (name: string) => press(name, nav(page));
  const dialog = page.getByRole("dialog");
  await enterWorld(page);

  await tab("Agent");
  await press("Change my name or look");
  await page.getByLabel("Companion name").fill("Quill");
  await press("Save changes", dialog);
  await expect(newest(page)).toContainText("Quill: Hi Bill, I’m Quill.");

  await tab("Intentions");
  await press("Matching only. Change who can see: When you’re free");
  await press(/^Private Only you and I/);
  await tab("Agent");
  await press("I want to learn tennis");
  await press("Weekday evenings");
  await expect(newest(page)).toContainText("My search is paused because when you’re free is Private.");
  await expect(newest(page)).not.toContainText("Follow");
  await tab("World");
  await expect(sheet(page)).toContainText("Home · Search paused");

  await press("Notebook");
  await expect(dialog).toBeVisible();
  await page.goBack();
  await expect(dialog).toBeHidden();
  await expect(page.getByLabel("Message to Quill")).toBeVisible();
  local();
});
