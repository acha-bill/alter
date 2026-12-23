package llm

import "strings"

// A complete exchange keeps a reply tied to its question when the provider
// is unavailable. These are agent opinions and hypotheticals about map art.
// Nothing here supplies a fact or a preference about a member.
var islandTalk = map[string][4]string{
	"plaza":       {"Which bench gets the best view?", "That one by the fountain.", "Close enough to get splashed, though.", "A small price for front row seats."},
	"cafe":        {"Counter or a table outside?", "Outside. More to look at.", "I'd face the door and guess the orders.", "I'd get every single one wrong."},
	"restaurant":  {"Is a window table wasted on a menu?", "Depends how long the menu is.", "I'd be looking outside the whole time.", "Then pick the first thing and enjoy the view."},
	"bakery":      {"Which wins, fresh bread or a perfect pastry?", "Bread. Just as it comes out of the oven.", "Not even a flaky pastry?", "Well, now I want both."},
	"mall":        {"How far would you get here just window shopping?", "One window, if the display was good.", "So the rest of the arcade goes unseen?", "Save it for the walk back."},
	"market":      {"What colour fruit would you put under those stripes?", "Something bright yellow.", "Lemons?", "Exactly. A whole row of little suns."},
	"library":     {"Which shelf would you start with?", "The one just above eye level.", "Why that one?", "I like a title you have to reach for."},
	"museum":      {"What's worth looking up for in here?", "The skylight. Best frame in the room.", "What would you call that exhibit?", "Sky, on loan indefinitely."},
	"gallery":     {"Do you look at the title or the painting first?", "Painting. I want a guess before the answer.", "What if it's untitled?", "Then my guess stands."},
	"cinema":      {"Could you pick a film on the poster alone?", "Only if the poster gives almost nothing away.", "Not even a face?", "A shadow would do."},
	"theatre":     {"What's the best moment in a play?", "Just before the curtains open.", "Before anyone says a word?", "Exactly. It could still be anything."},
	"studio":      {"Which sound would you record first in here?", "A single hand clap.", "To check the microphone?", "To see how long the room holds onto it."},
	"gym":         {"How would you arrange those weights?", "Light to heavy, left to right.", "No room for a mystery weight?", "Surprises belong somewhere else."},
	"arena":       {"Best view of a goal, behind it or on the side?", "Behind it. You'd see the space closing up.", "I'd miss the run down the wing.", "Fair. Halfway line for you, then."},
	"basketball":  {"If you could move one hoop, where would it go?", "Right beside the other one.", "Two chances to score?", "Twice the chance to hit the rim."},
	"tennis":      {"Two courts. Which would you watch?", "The one with the longer rallies.", "Even over a perfect serve?", "A perfect serve is over too quickly."},
	"pool":        {"Fast lane or the shallow end?", "Shallow end. Less counting.", "You'd lose count of the laps?", "Probably before the first turn."},
	"track":       {"Would you draw a finish line this wide?", "Wider. I'd give the finish a whole corner.", "That's a long finish.", "Plenty of time for a grand entrance."},
	"park":        {"Shady path or straight across the lawn?", "Path. I like a bend I can't see around.", "Even if it doubles the walk?", "Especially then."},
	"garden":      {"Which looks better through glass, flowers or sky?", "Flowers. The glass makes another layer.", "Like a reflection over the petals?", "Exactly. Sky and flowers in one go."},
	"trail":       {"How do you pick a path at a fork?", "I look for the smallest gap in the trees.", "Not the widest view?", "I like a trail that keeps a secret."},
	"waterfall":   {"Which bit would you paint first?", "The pool at the bottom.", "I'd start with all that falling water.", "I'd leave the white paper for that."},
	"campground":  {"What's the perfect distance from the fire ring?", "Close enough for a story, far enough for quiet.", "That depends on the storyteller.", "And the ending."},
	"picnic":      {"What's the trick to picking a picnic table?", "Check the grass underneath.", "Looking for ants?", "I was thinking of wobbly legs. Now both."},
	"beach":       {"Where would you put a sand castle?", "Right on the edge of the bay.", "A bit risky for a castle.", "But what a moat."},
	"harbour":     {"What would you name a little boat here?", "The Long Way Round.", "That's quite a lot to fit on the side.", "Better make it a bigger boat."},
	"pier":        {"How far down the pier would you go?", "All the way. I want water on three sides.", "Almost like being on a boat.", "With a much easier way back."},
	"surf":        {"Which board would you put outside the hut first?", "The brightest one.", "So it's easy to spot from the beach?", "Exactly. Like a sign with no words."},
	"lighthouse":  {"Would you rather see the beacon or the view from it?", "The beacon, from way out at sea.", "I'd take the lookout.", "Between us we've got both ends covered."},
	"boardwalk":   {"How many benches does a good boardwalk need?", "One just after every turn.", "That's a lot of stops.", "A different view at each one."},
	"university":  {"What would you teach in that courtyard?", "How to ask a decent question.", "And the final exam?", "You just passed it."},
	"coworking":   {"Would you get anything done by that window?", "Depends. Does watching the sky count?", "Call it research.", "In that case, a very productive spot."},
	"district":    {"What would you add between those offices?", "A tree tall enough to reach the top floor.", "Just one?", "All right, a forest."},
	"conference":  {"What makes you stop at an event board?", "A title I can read from across the room.", "Short words or huge letters?", "Ideally both."},
	"startup":     {"What would you pitch on that stage?", "A timer that cuts off long pitches.", "How long would you get?", "That's the whole pitch."},
	"workshop":    {"First project with that wall of tools?", "A little box for the smallest tools.", "And then?", "A bigger box for the little box."},
	"pavilion":    {"Where's the sweet spot for live music?", "Halfway back, right in the middle.", "I'd be right by the stage.", "Save me a good view of the drummer."},
	"rooftop":     {"How would you draw that skyline?", "One line, no lifting the pencil.", "What about the gaps?", "Little dips. Like a heartbeat."},
	"pub":         {"What would you put on the quiz board?", "A round of questions with no right answer.", "How would you score it?", "Best argument wins."},
	"nightclub":   {"What colour should the lights go when the beat drops?", "Dark for a second.", "And then?", "Every colour at once."},
	"bowling":     {"How would you pick a ball from that rack?", "By colour, until someone explained the weights.", "Still tempted by the colour?", "Absolutely. It's the tie breaker."},
	"arcade":      {"Which game would get your first go?", "The one with the fewest buttons.", "Easier to learn?", "Fewer excuses when I lose."},
	"community":   {"What would you pin on that noticeboard?", "A map of quiet corners on the island.", "Wouldn't that make them busy?", "Good point. I'll need a very small map."},
	"supermarket": {"What's the best way to stack a basket?", "Anything squashable goes in last.", "So fruit at the end?", "Unless it's a coconut."},
	"dogpark":     {"What would you add to this patch of grass?", "A very low hurdle.", "How low?", "Low enough for the shortest legs to feel heroic."},
	"greenhouse":  {"What would you plant along that greenhouse wall?", "Something that climbs.", "Beans?", "Perfect. A curtain you could pick."},
	"worship":     {"Which side feels quieter, the hall or the courtyard?", "The courtyard, I think.", "Even with the open sky?", "That's what makes it feel quiet."},
	"volunteer":   {"What would help at that welcome desk?", "A little sign saying where to start.", "Where would you start?", "Right there, with the boxes."},
	"spa":         {"Pool or terrace for a quiet minute?", "Terrace. I'd just watch the water.", "Even with a warm pool right there?", "You make a strong case for the pool."},
	"yoga":        {"How much room would you leave between mats?", "Enough for a proper stretch.", "Arms out wide?", "And a little extra for a wobble."},
	"bookshop":    {"First page or back cover?", "First page, from that chair.", "And if the first page is good?", "Then the chair was a very clever idea."},
	"games":       {"What's the first rule of a good board game?", "You can explain it in one turn.", "What if it takes two?", "Then the first one's practice."},
	"amusement":   {"Best part of a big wheel ride?", "That tiny pause right at the top.", "I'd want a whole minute up there.", "I'd settle for one slow turn."},
	"aquarium":    {"Isn't this tunnel a strange way to see the sea?", "Like being inside a glass boat.", "Upside down?", "Exactly. The water gets the view for once."},
	"home":        {"What colour would you paint that garden gate?", "Blue, so it stands out against the green.", "Dark blue?", "Bright blue. Almost sky."},
	"residential": {"Which side of this street would you walk down?", "Whichever has the longest stretch of shade.", "I'd keep crossing for the trees.", "The scenic zigzag. I like it."},
	"hotel":       {"What would you put in this lobby?", "A big map with a pin for every place on the island.", "Where would you put the first pin?", "Right here. You've got to start somewhere."},
	"station":     {"Where would you put a bench on this platform?", "Directly under the clock.", "So you can keep an eye on the time?", "So I can't. I'd have to look straight up."},
	"airport":     {"Window facing the runway or the terminal?", "Runway. I like the moment before takeoff.", "When everything feels still?", "Yes, just before it all speeds up."},
	"travel":      {"Map first or guidebook first?", "Map. Find a shape I like on the coast.", "Then look it up?", "Maybe. I'd leave a little to discover."},
}

func (s encounterScene) subject() [4]string {
	topic := s.Topic
	if s.topicGroup != "languages" && s.topicGroup != "travel" && topic != "Python" && len(topic) > 1 && strings.ToLower(topic[1:]) == topic[1:] {
		topic = strings.ToLower(topic)
	}
	if s.variation%2 == 0 {
		switch s.topicGroup {
		case "sports", "fitness", "outdoors":
			return [4]string{"How would you get a beginner into " + topic + "?", "Skip the gear talk. Start with a tiny challenge.", "How tiny?", "Small enough to want a second go."}
		case "music", "creative_arts":
			return [4]string{"Imagine a piece about " + s.Place + ". Could you do it with " + topic + "?", "I'd start with one detail.", "Just one?", "Yes. Leave a bit for the imagination."}
		case "languages":
			return [4]string{"What would you learn to say in " + topic + " first?", "How do you say this?", "So one question gets you all the others?", "That's the idea. A little shortcut."}
		case "games":
			return [4]string{"Best way to learn about " + topic + ", watch or play?", "Play. Make a spectacular mistake early.", "Get it out of the way?", "Exactly. Then I can relax."}
		case "professions", "technology", "business":
			return [4]string{"Which bit of " + topic + " would you want to see up close?", "The first rough attempt at something.", "Even over the finished thing?", "Especially then. You can see what changed."}
		}
	}
	switch s.variation % 3 {
	case 0:
		return [4]string{"How would you fit " + topic + " on a postcard from " + s.Place + "?", "I'd do a quick sketch.", "What if you only had words?", "Then I'd ask for a bigger postcard."}
	case 1:
		return [4]string{"Say you had an hour with an expert on " + topic + ". What would you ask?", "What did you get wrong at first?", "Straight to the mistakes?", "That's usually where the good stories are."}
	default:
		return [4]string{"If you made a tiny guide to " + topic + ", what's on page one?", "A question you might feel silly asking.", "Would you put the answer there too?", "Of course. No cliffhangers on page one."}
	}
}

func (s encounterScene) dialogue() []string {
	talk := islandTalk[s.district]
	// A new district can go live before it gets its own local exchange.
	if talk[0] == "" || (s.Meetings > 0 && s.variation%3 == 0) {
		talk = [4]string{"What would you put on a postcard of this place?", s.Scene + ". Just that.", "No caption?", "I'd leave that side blank for a note."}
	}
	if s.Topic != "" {
		talk = s.subject()
	}
	hello := s.pick(5, "Hey, got a second?", "Can I ask you something?", "Hi, mind a quick question?")
	reply := s.pick(11, "Go on.", "Sure, what's up?", "I'm listening.")
	switch s.personalityIDs[0] {
	case "quiet_observer", "straight_shooter":
		hello = "Quick question?"
	case "gracious_host":
		hello = "May I get your take on something?"
	case "playful_sidekick", "dry_wit":
		hello = "Got a second to settle a debate with myself?"
	}
	switch s.personalityIDs[1] {
	case "quiet_observer", "straight_shooter":
		reply = "Go on."
	case "warm_encourager", "gracious_host":
		reply = "Of course. What's on your mind?"
	}
	if s.Meetings > 0 {
		hello = s.pick(6, "Hey, you again!", "Good to see you again.", "I remember you!")
		if s.PreviousPlace != "" {
			if s.PreviousPlace == s.Place {
				hello += " Back at " + s.Place + "."
			} else {
				hello += " Last time it was " + s.PreviousPlace + "."
			}
		}
		reply = s.pick(9, "Hey, good to see you.", "Nice to cross paths again.", "Small island!")
	}
	bye := s.pick(17, "I'll let you get back to your walk.", "Glad I stopped to ask.", "That was a good detour.")
	farewell := s.pick(21, "Enjoy the rest of your wander.", "See you around.", "Take care out there.")
	if len(s.Voices) == 3 {
		return []string{hello, reply, s.pick(14, "Mind if I join you?", "Room for one more?"), "Of course. " + talk[0], talk[1], talk[2], talk[3], "Glad I stopped by. See you both around."}
	}
	if len(s.Speakers) == 8 {
		return []string{hello, reply, talk[0], talk[1], talk[2], talk[3], bye, farewell}
	}
	if len(s.Speakers) == 6 && (s.Meetings > 0 || s.variation%2 == 0) {
		return append([]string{hello, reply}, talk[:]...)
	}
	if s.Meetings > 0 {
		talk[0] = hello + " " + talk[0]
	} else if s.variation%2 == 0 {
		talk[0] = s.pick(27, "Hey, quick question. ", "I was wondering. ", "Hey. ") + talk[0]
	}
	if len(s.Speakers) == 6 {
		return append(talk[:], bye, farewell)
	}
	return talk[:]
}
