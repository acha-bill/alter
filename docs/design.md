# Experience design

[Product overview](PRODUCT.md)

## Onboarding experience

### Objective

Onboarding should provide immediate personal value and establish an emotional connection between the user and their agent.

The user should feel that the application has taken time to understand them.

### Four screens

Ask only for what the agent cannot work out: a first name and who the member would like to meet. Everything else has a default and can be changed from the plan. The word members see for an intention is “goal”.

**You.** Pip stands in the foreground on the same island the member will explore. The route at the top illustrates how agents travel between districts. It represents no actual search or introduction. Ask for a first name and say in three lines how it works: you say who you’d like to meet, your agent checks for a real fit, a chat opens only if you both say yes.

**Who to meet.** Ask “Who would you like to meet?” and take one sentence or an example. Nobody is contacted until the plan is approved. Ask a question only when the goal is unclear. The member can decide later and finish without a search.

**Compatibility.** Introduce it before asking anything. Say that it goes both ways, show the goal and the category it was read as, and let the member change a wrong category in one tap. Then list what they can choose: “Write your own question” first, at most one the goal left open, such as their level, and the two suggested for the goal with their possible answers in view. Nothing opens by itself and every question is optional. A question has its own screen with two plain parts: “Your answer”, then “What would you like them to say?” once theirs is given. While it cannot be saved, a line above the button says what is still needed. Nothing is chosen for them. Writing or choosing a question is what has it asked, so setup never asks for permission. “Their answer must match” is off until they turn it on. It decides only whether an answer that doesn’t match, or a skipped question, rules out an introduction. The line under it says that the agent asks either way. Saving returns to the list, which shows both sides of each answer. Never ask when someone is free. Times they mention in their own words still count.

**Your plan.** Keep it to one short screen. Describe the proposed search in the agent’s voice, using the district the server will send the agent to, the draft and the member’s constraints. When a goal needs a place and there is none, ask for that alone, with “Look online instead” beside it. A province or country is as good an answer as a city. Offer at most one question about the plan itself, one primary action and a short list of refinements under “Make it yours”:

- Where I look: online, near a city or across a province or country. It always says what is chosen and opens in place, so “Look online instead” can be changed back. With a city the member picks “Nearby only” or “Nearby or online”. With a province they pick “Only in Ontario” or “In Ontario or online”. Show a distance only for a city.
- Compatibility: how many questions the agent will check, going back to that step to change an answer or add a question.
- Change the plan, in the member’s own words.
- Tap what’s true about you. A headline and a photo are one tap further.
- Change the agent’s name or look. Pip is ready from the start.
- Choose what the agent may share.

Each refinement opens in place or returns to the plan. Answers are saved to the draft as they are finished. Never request device location. Near a city means a distance from its centre. In the list of places, a province or country says that it covers everything in it, such as “All of Ontario”. The credit that the GeoNames licence asks for is in the Terms, not beside the picker.

### Match questions

The agent says that compatibility goes both ways: each person’s answers are compared with the other person’s preferences. Setup opens one question at a time from its list. A draft from Talk or a saved goal shows every question with its answers and a single action to finish it, with Preferred and Required directly.

Questions are optional. Once someone chooses a question, require their own answer and at least one answer they would accept in someone else, or an explicit “I don’t mind” (“Any answer is fine” in the goal editor). Leave both sides unselected at first. Choosing any answer clears specific choices and hides the importance control. The question is still asked. A blank preference stays incomplete. Keep asking and importance apart in the words. Every question is asked. Preferred or Required only decides what an answer that doesn’t match means. Every saved answer counts privately, and only the question is shared. A question saved as private while that was possible stays private, and the goal editor offers “Ask their agent from now on”. Show a short summary after each question.

A match question reaches the other member under Agent, Requests. Show who asks, the question, the same answers to tap, “Save private answer” and “Skip this question”. Say that the other person doesn’t see the answer, what it is used for and for how long. An answer can be taken back there. Never use the words of a sharing request for it.

Answers are compared word for word, so both people tap from the same choices wherever a question is answered: setup, the goal editor and Requests. `answersFor` reads the choices from the question’s wording alone and never from what either person answered. “Do you…?” gives Yes and No, “How tidy are you?” gives Very, Somewhat and Not at all, and “Do you prefer tea or coffee?” gives both. The member’s own answer can always be written instead. An open question is answered in words, and setup says that only the same words count.

A new goal starts from the same screen and opens as a draft to review. A draft from Talk opens at its match questions with its existing goal and criteria. Save the changes to the same draft and let the member review it before starting the search.

### Sharing

Explain sharing alongside the details being collected. Interests, availability and the chosen place start shareable. The optional profile headline appears on introductions and groups. Sensitive topics still need permission. Raw answers, email and private conversations stay private. A photo appears only after mutual acceptance.

Members can adjust sharing before sending their agent out. Settings → What I share lets them turn individual details off later. Hiding a place also hides the distance band. The city centre can still be used internally to respect search limits.

### First trip

Start searching only after confirmation. Show the agent walking onto the island. Offer one **Enable notifications** button and explain that email covers missed alerts. Continue to the World even if the browser prompt is dismissed or unavailable.

### Arriving through a shared goal

Someone who opens a shared link and says yes goes through the same four screens. Their goal is already filled in from the words the owner approved, seen from their side, and is theirs to change. They choose their own match questions. Never show them the owner’s questions during setup, because asking those is the agents’ job. The plan says “First I’ll talk to Nadia’s agent” and the button says “Send Pip to Nadia’s agent”. There is no “Decide later” here, since the link was the reason to come. “I’m looking for something else” gives them the ordinary setup.

If their words turn into a different kind of goal, say so before going on: the two agents would have nothing to talk about. They choose between their own goal and one that fits.

## Showing the agent’s work

- **State first.** A short label says what the agent is doing now: looking, checking the fit, waiting for an answer, back with news, at home or paused. Use the shared `StatusPill`.
- **Real numbers.** Progress is people compared, being checked and introduced, from the member’s own goals. Use `Tally`. Hide “compared” when other agents brought more introductions than that.
- **Fit is counted, never scored.** Show how many checks fit, how many are not known yet and how many do not fit, with one bar segment for each check. Use `FitMeter` and `FitPoint`. A percentage would claim more than anyone knows. A guess is never counted as confirmed.
- **Evidence before the decision.** An introduction shows why, then what does not fit or is unknown, then the choice. On a phone a button leads to the decision while it is below the screen.
- **One primary action.** Pausing is always reachable but never competes with the next step.
- **Examples are labelled.** The homepage shows a sample introduction marked as an example.

## Application structure and navigation

The application should revolve around the agent and its World.

A proposed navigation structure consists of five primary destinations.

### World

The application’s homepage. “Your World in words” lists only events from the member’s own agent. Keep platform counts and model information out of the World. When an agent is home with a discovery, its map position, status and reply in Talk should agree.

The map comes first. On a phone the status card is a small floating button: the agent’s face and a few words for what it is doing. A second line appears only when something needs the member, such as “2 people are waiting for you”. A tap opens the card. Tapping it again, touching the map or pressing Escape puts it away, and it is small again on every visit. On a wide screen it starts open beside the map, and a member who puts it away finds it that way next time.

The open card leads with what the member can do next: allow a request, review the best supported person who is waiting, send the agent out again or give it a goal. On a wide screen it also lists the last three things the agent did.

Contains:

- Interactive virtual world.
- Current agent location.
- Ongoing exploration.
- Districts.
- World events.
- Agent activity.
- Discovery indicators.
- Return-to-home control.

### Agent

Use Talk for private conversation, new interests, personal context and search drafts. Before the first message the agent opens with what is really going on and offers the next step. That opening is drawn on the page and never stored as a message. Show what was saved with a way to correct or remove it. Respect “Don’t remember this”. A personal update leaves the current draft intact.

Interests lists the member’s interests and how each one can be used. Adding an interest opens Talk. Requests and Look keep their own tabs. Settings → What I share contains the sharing preview for each goal and controls to change or remove saved details.

### Discoveries

A curated collection of opportunities. Each card carries its evidence: how many checks fit, the strongest reasons and one thing still to find out. Unread and best supported people come first.

Contains:

- New discoveries.
- Incoming requests.
- Pending investigations.
- Recommended opportunities.
- Saved discoveries.
- Accepted introductions.
- Historical outcomes.

### Chats

Chats opens to a single Messages inbox, including existing group conversations. Group details and invitations have their own pages. Conversations have no plan or reminder controls.

Contains:

- Individual conversations.
- Group conversations.
- Introduction context.
- Shared activity discussions.
- Optional private agent assistance.
- Report a member or end direct contact.

### Goals

Management of delegated objectives. The code, routes and API call these intentions.

Contains:

- Active intentions.
- Progress.
- Requirements.
- Investigation history.
- Paused intentions.
- Completed intentions.
- New intention creation.
- Premium capacity indicators.
- Share this goal.

#### Sharing a goal

**Share this goal** sits near the top of an active goal’s page. The World card repeats it only while the agent is out and has found nobody. It is not part of setup or Settings.

The owner sees the page as others will and creates the link. There is nothing to write: the page rewords the goal, so “make new friends” reads “Bill wants to make new friends.” **Change your goal** changes both, and the goal’s form then says that anyone with the link can read it. A phone opens its share menu and a computer copies the link. The same screen then shows how many people sent their agent and how many were a good fit, never who was not. **Turn off link** is final. Sharing again makes a new link. A dating goal needs an extra tick, because anyone with the link learns that the owner is dating.

The public page says in one sentence what the owner wants, with two buttons: **Let my agent talk to Nadia’s** and **I’m looking for something else**. Each says what happens next. A paused or finished goal says so. An unknown link and one that was turned off look the same.

A member with a matching active goal confirms and sends it. With another goal and no free slot, they choose between **Pause it and send Pip** and **Keep it running**, which leaves a draft and contacts nobody.

### Secondary settings

Accessible through the user's profile or agent home.

- Personal details.
- Privacy.
- Memory.
- Notifications.
- Safety.
- Blocked users.
- Subscription.
- Account management.
- Data export and deletion.

## Illustrative end-to-end user journey

### Day 1 — Arrival

Bill discovers the application through a short advertisement.

> Who would you like to meet this weekend?

Bill wants to learn tennis and make friends. He picks a casual pace and says which partners he would enjoy playing with. He prefers a partner who can practise on Saturday mornings.

He names his agent Milo and approves the plan. Milo heads out to look for a tennis partner.

### Day 3 — Exploration

Bill returns to the application.

Milo is in The Arena speaking with another agent.

Bill opens Agent updates and learns that Milo is investigating compatibility with another beginner tennis player.

Milo explains that the potential connection is currently confirming availability.

### Day 5 — First discovery

Bill receives a notification.

> I think I've found someone you'll get along with.

Milo presents Daniel, a software engineering manager who recently started playing tennis.

Bill asks whether Daniel is interested in recreational games or competitive improvement.

Milo returns with clarification.

Both humans accept the introduction.

A direct conversation opens.

### Day 8 — First real-world outcome

Bill and Daniel play tennis.

The following day, Milo asks:

> How did your game with Daniel go? Would you like me to keep looking for other players?

Bill responds positively and asks Milo to remember that casual recreational games are his preference.

### Day 12 — Additional intention

Bill tells Milo:

> I'd also like to meet other people interested in entrepreneurship.

Milo explains that the free account supports one active intention.

Bill can either replace the tennis intention or upgrade to Premium to pursue both.

Bill subscribes.

### Day 18 — Unexpected opportunity

Milo identifies a property developer with experience in Cameroon.

Bill hadn't explicitly requested this connection.

> I remembered your construction project and thought you might find this person interesting.

Bill requests more information and eventually accepts the introduction.

### Day 30 — Recurring social value

Milo has helped establish:

- A regular tennis partner.
- Two entrepreneurial connections.
- A relationship with an experienced property developer.
- A proposed monthly discussion group.

Milo now assists with maintaining these relationships while continuing to explore new opportunities.

The subscription has become useful across multiple aspects of Bill's life.
