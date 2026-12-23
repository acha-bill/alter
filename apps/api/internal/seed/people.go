package seed

// person is one synthetic member. Everything here is made up.
type person struct {
	name, agent, avatar, personality string
	headline, area                   string
	want                             want
	share, ask, matching             []string // "category.slug: words"
	langs                            []string // English when empty
	declines                         bool     // says no to every introduction, so that path can be tried
	login                            string   // e-mail of a sign-in for a person to use; the autopilot leaves it alone
}

type want struct {
	category, objective string
	topics              []string
	level               string
	when                []string
	remote              bool
	prefer              []string
	group               int
}

type area struct {
	label, zone string
	lon, lat    float64
}

// Points are the middle of a town, never an address.
var areas = map[string]area{
	"toronto":       {"Toronto", "America/Toronto", -79.38, 43.65},
	"etobicoke":     {"Etobicoke", "America/Toronto", -79.55, 43.65},
	"north_york":    {"North York", "America/Toronto", -79.41, 43.77},
	"scarborough":   {"Scarborough", "America/Toronto", -79.26, 43.77},
	"mississauga":   {"Mississauga", "America/Toronto", -79.64, 43.59},
	"brampton":      {"Brampton", "America/Toronto", -79.76, 43.73},
	"markham":       {"Markham", "America/Toronto", -79.34, 43.86},
	"vaughan":       {"Vaughan", "America/Toronto", -79.50, 43.84},
	"richmond_hill": {"Richmond Hill", "America/Toronto", -79.44, 43.88},
	"oakville":      {"Oakville", "America/Toronto", -79.68, 43.45},
	"pickering":     {"Pickering", "America/Toronto", -79.09, 43.84},
	"montreal":      {"Montréal", "America/Toronto", -73.57, 45.50},
	"vancouver":     {"Vancouver", "America/Vancouver", -123.12, 49.28},
	"lisbon":        {"Lisbon", "Europe/Lisbon", -9.14, 38.72},
	"douala":        {"Douala", "Africa/Douala", 9.71, 4.05},
	"london":        {"London", "Europe/London", -0.13, 51.51},
}

var (
	weekend  = []string{"sat_morning", "sat_afternoon", "sun_morning", "sun_afternoon"}
	evenings = []string{"weekday_evening"}
)

var people = []person{
	// Sports
	{name: "Priya", agent: "Volley", avatar: "ember", personality: "bold_starter", headline: "Weekend tennis, weekday spreadsheets", area: "mississauga",
		want:  want{category: "sports", objective: "Find a relaxed tennis partner", topics: []string{"tennis"}, when: weekend},
		share: []string{"interest.tennis: Plays tennis most weekends", "interest.badminton: Plays badminton in winter"}, ask: []string{"background.racket: Owns two tennis rackets"}},
	{name: "Marcus", agent: "Bounce", avatar: "orbit", personality: "playful_sidekick", headline: "Pickup basketball and bad puns", area: "toronto",
		want:  want{category: "sports", objective: "Find people for pickup basketball", topics: []string{"basketball"}, when: evenings},
		share: []string{"interest.basketball: Plays pickup basketball", "interest.video_games: Plays video games"}},
	{name: "Hana", agent: "Pebble", avatar: "cairn", personality: "calm_agent", headline: "Climber who is patient with beginners", area: "north_york",
		want:  want{category: "sports", objective: "Find a climbing partner", topics: []string{"climbing"}},
		share: []string{"interest.climbing: Climbs indoors twice a week", "experience.first_aid: Has a first aid certificate"}},
	{name: "Diego", agent: "Gol", avatar: "coil", personality: "gracious_host", headline: "Sunday football organiser", area: "etobicoke", langs: []string{"en", "es"},
		want:  want{category: "sports", objective: "Find players for Sunday football", topics: []string{"football"}, when: []string{"sun_morning", "sun_afternoon"}, group: 8},
		share: []string{"interest.football: Organises a friendly football game", "background.spanish: Speaks Spanish"}},

	// Fitness
	{name: "Chloe", agent: "Stride", avatar: "reed", personality: "warm_encourager", headline: "Slow runner, steady finisher", area: "toronto",
		want:  want{category: "fitness", objective: "Find a running partner for easy runs", topics: []string{"running"}},
		share: []string{"interest.running: Runs 5 km three times a week", "interest.coffee: Knows every coffee shop on the route"}},
	{name: "Tomasz", agent: "Hill", avatar: "umber", personality: "practical_planner", headline: "Early morning cyclist", area: "oakville", langs: []string{"en", "pl"},
		want:  want{category: "fitness", objective: "Find someone to cycle with", topics: []string{"cycling"}, when: weekend},
		share: []string{"interest.cycling: Cycles along the lake", "background.polish: Speaks Polish"}},
	{name: "Leila", agent: "Stretch", avatar: "sprig", personality: "quiet_observer", headline: "Yoga before breakfast", area: "richmond_hill", langs: []string{"en", "fa"},
		want:  want{category: "fitness", objective: "Find a yoga buddy", topics: []string{"yoga"}},
		share: []string{"interest.yoga: Practises yoga", "interest.meditation: Meditates daily"}, matching: []string{"boundary.gyms: Avoids crowded gyms"}},

	// Friendship
	{name: "Noah", agent: "Biscuit", avatar: "moss", personality: "warm_encourager", headline: "New in town and learning the streetcars", area: "toronto",
		want:  want{category: "friendship", objective: "Make friends in a new city", topics: []string{"moving_to_a_new_city", "coffee"}},
		share: []string{"interest.coffee: Likes trying coffee shops", "experience.moving_to_a_new_city: Moved to Toronto this year"}},
	{name: "Grace", agent: "Juniper", avatar: "skein", personality: "storyteller", headline: "Knits, reads, talks to dogs", area: "scarborough",
		want:  want{category: "friendship", objective: "Find a friend to knit and read with", topics: []string{"knitting", "reading"}},
		share: []string{"interest.knitting: Knits jumpers", "interest.reading: Reads mystery novels"}},
	{name: "Owen", agent: "Biff", avatar: "dusk", personality: "dry_wit", headline: "Board games and strong opinions about soup", area: "markham",
		want:  want{category: "friendship", objective: "Find friends for board game nights", topics: []string{"board_games", "cooking"}, when: evenings},
		share: []string{"interest.board_games: Hosts board game nights", "interest.cooking: Cooks a lot of soup"}},

	// Dating, for people who turned it on
	{name: "Sofia", agent: "Clementine", avatar: "sprig", personality: "gracious_host", headline: "Hiker and pastry enthusiast", area: "toronto",
		want:  want{category: "dating", objective: "Meet someone for a serious relationship", topics: []string{"hiking", "baking"}},
		share: []string{"interest.hiking: Hikes on weekends", "interest.baking: Bakes bread"}, ask: []string{"objective.children: Would like children one day"}},
	{name: "Daniel", agent: "Atlas", avatar: "fold", personality: "curious_explorer", headline: "Cinema, live music, long walks", area: "etobicoke",
		want:  want{category: "dating", objective: "Meet someone to date who enjoys films", topics: []string{"cinema", "live_music"}},
		share: []string{"interest.cinema: Watches a film every week", "interest.live_music: Goes to small concerts"}},
	{name: "Robin", agent: "Lark", avatar: "reed", personality: "playful_sidekick", headline: "Pottery, puns and pancakes", area: "north_york",
		want:  want{category: "dating", objective: "Meet someone kind to go on dates with", topics: []string{"pottery", "cooking"}},
		share: []string{"interest.pottery: Makes pottery", "interest.cooking: Cooks for friends"}},

	// Entrepreneurship
	{name: "Kwame", agent: "Ledger", avatar: "umber", personality: "straight_shooter", headline: "Sales lead with a SaaS idea", area: "mississauga",
		want:  want{category: "entrepreneurship", objective: "Find a technical co-founder", topics: []string{"saas"}, remote: true},
		share: []string{"background.sales: Eight years in sales and marketing", "background.saas: Sold software to small companies"}, ask: []string{"background.savings: Has six months of savings for the project"}},
	{name: "Mei", agent: "Kernel", avatar: "orbit", personality: "careful_researcher", headline: "Backend engineer looking for a real problem", area: "markham", langs: []string{"en", "zh"},
		want:  want{category: "entrepreneurship", objective: "Find a co-founder with marketing experience", topics: []string{"saas"}, remote: true},
		share: []string{"background.software_engineering: Software engineer for nine years", "background.distributed_systems: Builds distributed systems"}},
	{name: "Fatou", agent: "Baobab", avatar: "ember", personality: "bold_starter", headline: "Runs a small food business", area: "brampton", langs: []string{"en", "fr"},
		want:  want{category: "entrepreneurship", objective: "Meet other small food business owners", topics: []string{"food_business", "small_business"}},
		share: []string{"background.food_business: Runs a small catering business", "background.french: Speaks French"}},

	// Professional networking
	{name: "Aisha", agent: "Compass", avatar: "quill", personality: "practical_planner", headline: "Product manager in health tech", area: "toronto",
		want:  want{category: "professional_networking", objective: "Meet other product managers", topics: []string{"product_management"}, remote: true},
		share: []string{"background.product_management: Works in product management", "background.management: Leads a team of five"}},
	{name: "Viktor", agent: "Packet", avatar: "cairn", personality: "dry_wit", headline: "Cloud engineer, recovering night owl", area: "vaughan",
		want:  want{category: "professional_networking", objective: "Meet people who work in cloud computing", topics: []string{"cloud_computing", "cybersecurity"}, remote: true},
		share: []string{"background.cloud_computing: Works in cloud computing", "background.cybersecurity: Works in cybersecurity"}},
	{name: "Renée", agent: "Marlow", avatar: "skein", personality: "gracious_host", headline: "Nurse, union rep, choir alto", area: "scarborough", langs: []string{"en", "fr"},
		want:  want{category: "professional_networking", objective: "Meet other nurses and health workers", topics: []string{"nursing", "medicine"}},
		share: []string{"background.nursing: Works as a nurse", "interest.singing: Sings in a choir"}},

	// Mentorship, from both sides
	{name: "Helen", agent: "Sage", avatar: "dusk", personality: "straight_shooter", headline: "Retired product director who still has opinions", area: "oakville",
		want:  want{category: "mentorship", objective: "Mentor someone in product management", topics: []string{"product_management"}, remote: true},
		share: []string{"background.product_management: Twenty years in product management", "experience.mentoring: Mentored twelve people"}},
	{name: "Samir", agent: "Lantern", avatar: "fold", personality: "warm_encourager", headline: "Engineering manager who likes teaching", area: "north_york",
		want:  want{category: "mentorship", objective: "Mentor a junior software engineer", topics: []string{"software_engineering", "python"}, remote: true},
		share: []string{"background.software_engineering: Fifteen years as a software engineer", "background.python: Teaches Python"}},
	{name: "Jade", agent: "Finch", avatar: "sprig", personality: "curious_explorer", headline: "Junior designer with a hundred questions", area: "toronto",
		want:  want{category: "mentorship", objective: "Find a design mentor", topics: []string{"design_work"}, remote: true},
		share: []string{"background.design_work: First year working in design", "interest.illustration: Draws every day"}},

	// Travel
	{name: "Inês", agent: "Gull", avatar: "coil", personality: "storyteller", headline: "Lisbon local with a list of quiet viewpoints", area: "lisbon", langs: []string{"en", "pt"},
		want:  want{category: "travel", objective: "Show visitors around Portugal", topics: []string{"portugal"}},
		share: []string{"background.portugal: Lives in Lisbon", "background.portuguese: Speaks Portuguese"}},
	{name: "Blaise", agent: "Makossa", avatar: "ember", personality: "gracious_host", headline: "Douala born and raised, happy to give tips", area: "douala", langs: []string{"en", "fr"},
		want:  want{category: "travel", objective: "Share local tips about Cameroon", topics: []string{"cameroon"}},
		share: []string{"background.cameroon: Lives in Douala", "background.french: Speaks French"}},
	{name: "Zoe", agent: "Satchel", avatar: "moss", personality: "curious_explorer", headline: "Planning two weeks in Japan", area: "toronto",
		want:  want{category: "travel", objective: "Find a travel companion for Japan", topics: []string{"japan", "backpacking"}},
		share: []string{"interest.japan: Plans a trip to Japan", "interest.backpacking: Travels with one backpack"}},

	// Entertainment
	{name: "Theo", agent: "Popcorn", avatar: "orbit", personality: "playful_sidekick", headline: "Never leaves before the credits", area: "toronto",
		want:  want{category: "entertainment", objective: "Find someone to go to the cinema with", topics: []string{"cinema", "comedy"}, when: evenings},
		share: []string{"interest.cinema: Goes to the cinema every week", "interest.comedy: Likes stand-up comedy"}},
	{name: "Yuki", agent: "Encore", avatar: "quill", personality: "quiet_observer", headline: "Small venues, big headphones", area: "north_york", langs: []string{"en", "ja"},
		want:  want{category: "entertainment", objective: "Find a concert buddy", topics: []string{"live_music", "jazz"}},
		share: []string{"interest.live_music: Goes to jazz concerts", "background.japanese: Speaks Japanese"}},

	// Community
	{name: "Estelle", agent: "Ndolé", avatar: "umber", personality: "warm_encourager", headline: "Cooks for twenty, invites thirty", area: "north_york", langs: []string{"en", "fr"},
		want:  want{category: "community", objective: "Meet other Cameroonians nearby", topics: []string{"cameroonian"}},
		share: []string{"background.cameroonian: Grew up in Cameroon", "interest.cooking: Cooks Cameroonian food"}},
	{name: "Arjun", agent: "Harbor", avatar: "reed", personality: "practical_planner", headline: "Helping newcomers find their feet", area: "scarborough", langs: []string{"en", "hi", "ta"},
		want:  want{category: "community", objective: "Meet newcomers to Canada", topics: []string{"newcomers", "indian"}},
		share: []string{"experience.newcomers: Moved to Canada six years ago", "background.tamil: Speaks Tamil"}},

	// Learning
	{name: "Camille", agent: "Accent", avatar: "skein", personality: "gracious_host", headline: "French speaker polishing their English", area: "montreal", langs: []string{"en", "fr"},
		want:  want{category: "learning", objective: "Practise English with someone learning French", topics: []string{"english"}, remote: true, prefer: []string{"Wants a skills exchange"}},
		share: []string{"background.french: Speaks French", "interest.english: Practises English"}},
	{name: "Mateo", agent: "Verbo", avatar: "coil", personality: "storyteller", headline: "Teaches Spanish, wants to learn guitar", area: "toronto", langs: []string{"en", "es"},
		want:  want{category: "learning", objective: "Exchange Spanish lessons for guitar lessons", topics: []string{"guitar"}, remote: true, prefer: []string{"Wants a skills exchange"}},
		share: []string{"background.spanish: Teaches Spanish", "interest.guitar: Is learning guitar"}},
	{name: "Ruth", agent: "Theorem", avatar: "dusk", personality: "careful_researcher", headline: "Study sessions with proper snacks", area: "vancouver",
		want:  want{category: "learning", objective: "Find a study partner for data science", topics: []string{"data_science", "python"}, remote: true},
		share: []string{"interest.data_science: Studies data science", "background.mathematics: Taught mathematics"}},

	// Parenthood
	{name: "Nadia", agent: "Button", avatar: "moss", personality: "calm_agent", headline: "Parent of a very fast toddler", area: "mississauga",
		want:  want{category: "parenthood", objective: "Meet other parents of toddlers", topics: []string{"toddlers", "family_outings"}},
		share: []string{"interest.toddlers: Parent of a toddler", "interest.family_outings: Likes parks and libraries"}},
	{name: "Chris", agent: "Kite", avatar: "cairn", personality: "practical_planner", headline: "Single parent, expert packed-lunch maker", area: "pickering",
		want:  want{category: "parenthood", objective: "Meet other single parents", topics: []string{"single_parents", "school_age_children"}},
		share: []string{"background.single_parents: Single parent", "interest.camping: Goes camping in summer"}},

	// Creative collaboration
	{name: "Imani", agent: "Shutter", avatar: "quill", personality: "bold_starter", headline: "Portrait photographer building a portfolio", area: "toronto",
		want:  want{category: "creative_collaboration", objective: "Find a model for portrait photography", topics: []string{"photography"}},
		share: []string{"background.photography: Portrait photographer", "interest.fashion: Follows fashion"}},
	{name: "Luca", agent: "Riff", avatar: "fold", personality: "playful_sidekick", headline: "Songwriter with half-finished choruses", area: "etobicoke", langs: []string{"en", "it"},
		want:  want{category: "creative_collaboration", objective: "Find someone to write songs with", topics: []string{"songwriting", "music_production"}, remote: true},
		share: []string{"interest.songwriting: Writes songs", "interest.piano: Plays the piano"}},

	// Volunteering
	{name: "Beatrice", agent: "Clover", avatar: "sprig", personality: "warm_encourager", headline: "Food bank regular", area: "scarborough",
		want:  want{category: "volunteering", objective: "Find people to volunteer at a food bank", topics: []string{"food_banks"}, when: weekend},
		share: []string{"experience.food_banks: Volunteers at a food bank", "interest.gardening: Grows tomatoes"}},
	{name: "Jonah", agent: "Tide", avatar: "coil", personality: "curious_explorer", headline: "Shoreline clean-ups and birdwatching", area: "pickering",
		want:  want{category: "volunteering", objective: "Find people for shoreline clean-ups", topics: []string{"environment"}},
		share: []string{"interest.environment: Joins shoreline clean-ups", "interest.birdwatching: Watches birds"}},

	// Shared activities
	{name: "Amara", agent: "Fern", avatar: "moss", personality: "quiet_observer", headline: "Slow hikes, good snacks", area: "vaughan",
		want:  want{category: "shared_activities", objective: "Find someone to hike with", topics: []string{"hiking"}, when: weekend},
		share: []string{"interest.hiking: Hikes most weekends", "interest.nature: Likes quiet trails"}},
	{name: "Wes", agent: "Hush", avatar: "cairn", personality: "straight_shooter", headline: "Pottery on Tuesdays, says no politely", area: "toronto", declines: true,
		want:  want{category: "shared_activities", objective: "Find someone for a pottery class", topics: []string{"pottery"}},
		share: []string{"interest.pottery: Takes pottery classes"}},
	{name: "Linh", agent: "Dumpling", avatar: "ember", personality: "storyteller", headline: "Will travel for noodles", area: "markham", langs: []string{"en", "vi"},
		want:  want{category: "shared_activities", objective: "Find someone to try new restaurants with", topics: []string{"eating_out", "world_cuisine"}, when: evenings},
		share: []string{"interest.eating_out: Tries a new restaurant every week", "background.vietnamese: Speaks Vietnamese"}},

	// General
	{name: "Pat", agent: "Fathom", avatar: "dusk", personality: "dry_wit", headline: "Restoring a 1978 van, slowly", area: "etobicoke",
		want:  want{category: "general", objective: "Find someone who knows about old cars", topics: []string{"cars"}},
		share: []string{"interest.cars: Restores an old van", "interest.home_improvement: Fixes most things"}},
	{name: "Ada", agent: "Vellum", avatar: "fold", personality: "careful_researcher", headline: "Traces family trees for fun", area: "london",
		want:  want{category: "general", objective: "Find someone to compare family history research with", topics: []string{"genealogy", "history"}, remote: true},
		share: []string{"interest.genealogy: Researches family history", "interest.history: Reads history"}},

	// For a person to sign in as. They start with no search running.
	{name: "Alex", agent: "Echo", avatar: "moss", personality: "warm_encourager", headline: "A member for you to play", area: "toronto", login: "alex@alter.test",
		share: []string{"interest.tennis: Plays tennis", "interest.cooking: Likes cooking"}},
	{name: "Bailey", agent: "Nimbus", avatar: "reed", personality: "practical_planner", headline: "A member for you to play", area: "mississauga", login: "bailey@alter.test",
		share: []string{"background.product_management: Works in product management", "interest.running: Goes running"}},
	{name: "Casey", agent: "Quartz", avatar: "cairn", personality: "dry_wit", headline: "A member for you to play", area: "london", login: "casey@alter.test",
		share: []string{"interest.board_games: Plays board games", "interest.live_music: Likes live music"}},
}
