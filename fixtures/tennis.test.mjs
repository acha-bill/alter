import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

const fixture = JSON.parse(readFileSync(new URL("./v1/tennis.json", import.meta.url), "utf8"));
const sequence = [
  "intention_activated", "search_started", "candidate_identified", "investigating",
  "waiting_for_information", "discovery_established", "discovery_ready",
];

// Verify this specific demo journey, not every valid application transition.
function validate({ schemaVersion, demo, onboarding, intention, worldEvents, discovery }) {
  assert.equal(schemaVersion, 1);
  assert.equal(demo, true);
  const ids = [onboarding.id, onboarding.agentId, intention.id, discovery.id,
    discovery.candidateId, ...worldEvents.map(event => event.id)];
  for (const id of ids) assert.match(id, /^demo-[a-z0-9-]+$/);
  assert.equal(new Set(ids).size, ids.length);
  assert.equal(onboarding.state, "complete");
  assert.equal(onboarding.defaultDisclosure, "private");
  assert.equal(intention.ownerId, onboarding.id);
  assert.equal(intention.state, "active");
  assert.equal(intention.activity, "tennis");
  assert.equal(intention.level, "beginner");
  assert.equal(intention.availability, "Saturday mornings");
  assert.deepEqual(worldEvents.map(event => event.state), sequence);
  for (const event of worldEvents) {
    assert.equal(event.intentionId, intention.id);
    assert.equal(event.agentId, onboarding.agentId);
    if (event.state.startsWith("discovery_")) assert.equal(event.discoveryId, discovery.id);
  }
  assert.equal(discovery.intentionId, intention.id);
  assert.equal(discovery.state, "presented");
  assert.equal(discovery.label, "Demo discovery");
  assert.equal(discovery.mutualConsent, false);
}

test("v1 tennis journey ends at a demo discovery before consent", () => validate(fixture));

function records(data) {
  return [data.onboarding, data.intention, ...data.worldEvents, data.discovery];
}

test("rejects each missing identifier and reference", () => {
  for (const [index, record] of records(fixture).entries()) {
    for (const key of Object.keys(record).filter(key => key === "id" || key.endsWith("Id"))) {
      const copy = structuredClone(fixture);
      delete records(copy)[index][key];
      assert.throws(() => validate(copy), assert.AssertionError, `record ${index} missing ${key}`);
    }
  }
});

test("rejects unknown states on every payload", () => {
  for (const index of records(fixture).keys()) {
    const copy = structuredClone(fixture);
    records(copy)[index].state = "unknown";
    assert.throws(() => validate(copy), assert.AssertionError);
  }
});

test("rejects mismatched references, duplicate events, reordered activity and unlabelled data", () => {
  for (const change of [
    data => { data.discovery.intentionId = "demo-other"; },
    data => { data.worldEvents[1].id = data.worldEvents[0].id; },
    data => data.worldEvents.reverse(),
    data => { data.demo = false; },
    data => { delete data.discovery.label; },
  ]) {
    const copy = structuredClone(fixture);
    change(copy);
    assert.throws(() => validate(copy), assert.AssertionError);
  }
});
