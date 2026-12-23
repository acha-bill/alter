package llm

import (
	"strings"
	"testing"
)

func TestPreferenceAnswersAndRecall(t *testing.T) {
	// A provider that misunderstands a negative must not change its meaning.
	provider := newStub(t, says(reply("Noted.", map[string]any{"kind": "remember", "memory_category": "interests", "text": "Enjoys hot chocolate", "certainty": "confirmed"})))
	for _, engine := range []Engine{NewRules(testCatalog(t)), provider.OpenAI} {
		in := talk("No, I don’t.")
		in.Window = []Turn{{Role: "agent", Body: "Do you like hot chocolate?"}}
		for i, answer := range []string{"No, I don’t.", "Not really", "Nope", "I don’t like hot chocolate.", "No, I don’t like hot chocolate."} {
			in.Message = answer
			out := converseWith(t, engine, in)
			if len(out.Proposals) != 1 || out.Proposals[0].MemoryCategory != "preferences" || out.Proposals[0].MemoryBody != "Doesn't like hot chocolate" || out.Proposals[0].Certainty != "confirmed" {
				t.Fatalf("agent missed or reversed a negative %d %d", i, len(out.Proposals))
			}
		}
		in.Window = []Turn{{Role: "agent", Body: "What's a drink you don't like?"}}
		in.Message = "Hot chocolate"
		if out := converseWith(t, engine, in); len(out.Proposals) != 1 || !out.Proposals[0].PrivatePreference || out.Proposals[0].MemoryBody != "Doesn't like Hot chocolate" {
			t.Fatal("lost the stated subject of a direct dislike question")
		}
		in.Window = nil
		in.Memories = []Memory{{ID: "1", Category: "preferences", Body: "Doesn't like hot chocolate", Certainty: "confirmed"}}
		for _, question := range []string{"Do I like hot chocolate?", "What did I tell you about hot chocolate?", "What do you remember about hot chocolate?", "How do I feel about hot chocolate?"} {
			in.Message = question
			out := converseWith(t, engine, in)
			if len(out.Proposals) != 0 || !strings.Contains(out.Reply, "don't like hot chocolate") {
				t.Fatal("lost saved preference on direct recall")
			}
		}
		in.Message = "Actually, I like hot chocolate now."
		out := converseWith(t, engine, in)
		if len(out.Proposals) != 1 || out.Proposals[0].Kind != ProposeCorrectMemory || out.Proposals[0].MemoryID != "1" || out.Proposals[0].MemoryBody != "Enjoys hot chocolate" {
			t.Fatal("change of mind left a stale note")
		}
	}
}

func TestPreferenceAnswerRequiresClearQuestion(t *testing.T) {
	engine := NewRules(testCatalog(t))
	in := talk("No")
	for _, prev := range []Turn{{Role: "agent", Body: "Do you like chocolate or coffee?"}, {Role: "agent", Body: "Would you like hot chocolate?"}, {Role: "agent", Body: "Do you like it?"}, {Role: "agent", Body: "Do you like tea? Do you like coffee?"}, {Role: "human", Body: "Do you like hot chocolate?"}} {
		in.Window = []Turn{prev}
		if out := converseWith(t, engine, in); len(out.Proposals) > 0 {
			t.Fatal("inferred a preference from an ambiguous answer")
		}
	}
	in.Window = []Turn{{Role: "agent", Body: "Do you like hot chocolate?"}}
	in.NoRemember = true
	if out := converseWith(t, engine, in); len(out.Proposals) > 0 {
		t.Fatal("learned an off-record preference")
	}
}
