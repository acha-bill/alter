// Generated from contracts/openapi.yaml by npm run generate. Do not edit.
export interface paths {
    "/healthz": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["healthz"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/readyz": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["readyz"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/config": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["getConfig"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/verify": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Verify the Google session with a one-use Turnstile token before the first member request. */
        post: operations["verifySession"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/places": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description GeoNames city centres as latitude and longitude pairs. Provinces and countries have empty arrays because they are searched as a whole. A label ends with the larger areas it lies in. Device coordinates stay on the device. */
        get: operations["listPlaces"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/catalog": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Personalities, avatars, categories, districts and archetype names. Never scoring weights. */
        get: operations["getCatalog"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/realtime": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description WebSocket. First client message {"type":"auth","token":"..."}. Server sends {"type","payload"}: see RealtimeEvent. */
        get: operations["realtime"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/me": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["getMe"];
        put?: never;
        post?: never;
        /** @description Irreversible. Ends access at once, then erases Auth, data, files and queued work. Safe to repeat. */
        delete: operations["deleteAccount"];
        options?: never;
        head?: never;
        patch: operations["updateMe"];
        trace?: never;
    };
    "/v1/me/eligibility": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Save a first name after email confirmation. No date of birth is collected. */
        post: operations["confirmEligibility"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/me/onboarding": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Marks the current step complete and returns the next. Steps cannot be skipped ahead of their required data. */
        post: operations["completeOnboardingStep"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/me/photo": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put: operations["confirmPhoto"];
        post: operations["createPhotoUpload"];
        delete: operations["deletePhoto"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/me/export": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["exportAccount"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/personality/next": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post: operations["nextQuestion"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/personality": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["getPersonality"];
        put: operations["savePersonality"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch: operations["editPersonalitySummary"];
        trace?: never;
    };
    "/v1/agent": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["getAgent"];
        /** @description A Premium accessory on the Free plan returns 402 with error.code `premium_required`. */
        put: operations["saveAgent"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/agent/stats": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Activity for the signed-in member’s agent. Totals cover all retained history. The daily series runs through today in UTC. */
        get: operations["getAgentStats"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/agent/preview": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description The same example update in a chosen voice. Clearly an example, never a real discovery. */
        post: operations["previewVoice"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/agent/pause": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Stops all exploration and outreach at once. */
        post: operations["pauseAgent"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/agent/resume": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post: operations["resumeAgent"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/agent/messages": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["listAgentMessages"];
        put?: never;
        /** @description The agent's reply is returned here. Drafted intentions are never activated without confirmation. */
        post: operations["sendAgentMessage"];
        delete: operations["clearAgentMessages"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/memories": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["listMemories"];
        put?: never;
        post: operations["addMemory"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/memories/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        delete: operations["deleteMemory"];
        options?: never;
        head?: never;
        patch: operations["updateMemory"];
        trace?: never;
    };
    "/v1/disclosure": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["getDisclosure"];
        put: operations["saveDisclosure"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/disclosure/preview": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Exactly what another agent could learn for this category right now. */
        get: operations["previewDisclosure"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/disclosure/requests": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["listDisclosureRequests"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/disclosure/requests/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Applies to this fact, this recipient and this purpose only. An approval can be revoked until it has been shared. */
        post: operations["decideDisclosure"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/intentions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["listIntentions"];
        put?: never;
        /** @description Always creates a draft. */
        post: operations["createIntention"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/intentions/questions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Suggest questions about this goal. No private answers are submitted and nothing is saved. */
        post: operations["suggestMatchQuestions"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/intentions/parse": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Turns a sentence into a draft and at most one clarifying question. Nothing is searched. */
        post: operations["parseIntention"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/intentions/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        get: operations["getIntention"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch: operations["updateIntention"];
        trace?: never;
    };
    "/v1/intentions/{id}/{action}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
                action: "activate" | "pause" | "resume" | "complete" | "cancel";
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Invalid transitions return 409. Activating past the plan limit returns 402. Starting a dating intention requires a verified email. */
        post: operations["changeIntention"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/intentions/{id}/history": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        get: operations["intentionHistory"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/intentions/{id}/link": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        /** @description The link to one of the caller’s goals, and what its page says or would say. */
        get: operations["getGoalLink"];
        /** @description Creates the link for an active goal. The server words the page from the goal, so there is no text to send. Changing the goal changes the page. 422 when the goal holds contact details or something else that may not be public. 409 `not_active`, `hidden` when the caller cannot be introduced, and `confirm_dating` until a dating goal is confirmed. */
        put: operations["shareGoal"];
        post?: never;
        /** @description Turns the link off for good. Sharing again makes a new one. */
        delete: operations["stopSharingGoal"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/links/{code}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                code: components["parameters"]["LinkCode"];
            };
            cookie?: never;
        };
        /** @description What anyone with the link may read. Unknown links and links that were turned off both return 404. */
        get: operations["getLinkPage"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/links/{code}/you": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                code: components["parameters"]["LinkCode"];
            };
            cookie?: never;
        };
        /** @description Where the caller stands with the person behind the link. */
        get: operations["getLinkRelation"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/me/invite": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description The shared goal the caller said yes to and has not sent their agent to yet. */
        get: operations["getInvite"];
        /** @description Keeps a link for the caller to act on. `you` says why nothing was kept when `invite` is null. */
        put: operations["saveInvite"];
        post?: never;
        /** @description Forgets it. The owner is not told. */
        delete: operations["dropInvite"];
        options?: never;
        head?: never;
        /** @description Remembers the draft the caller made for it. 409 `no_invite` when nothing is saved. */
        patch: operations["prepareInvite"];
        trace?: never;
    };
    "/v1/me/invite/send": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Starts the caller’s goal and has their agent talk to the owner’s, in one step with pausing the goals named in `pause`. 402 when the plan has no room and nothing is paused. 409 `no_invite`, `link_ended` or `different_goal`. */
        post: operations["sendInvite"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/discovery-controls": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["getDiscoveryControls"];
        put: operations["saveDiscoveryControls"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/world": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Current state for the caller only: agent, activity, and where every other active agent is. */
        get: operations["getWorld"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/world/conversations": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Visible updates for the caller’s agent. Unanswered decisions come first, followed by active island chats and then recent updates. Transcripts are fetched separately. */
        get: operations["listWorldConversations"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/world/conversations/{id}/transcript": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Published turns from a closed island conversation that the caller's agent joined. Current visibility rules apply to every participant. */
        get: operations["getWorldConversationTranscript"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/world/conversations/{id}/match-answer": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Save a private answer on the caller’s own active intention, or dismiss the question. Never post to a conversation. */
        post: operations["answerMatchQuestion"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/world/conversations/{id}/decision": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post: operations["decideIslandQuestion"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/world/events": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Oldest first after `after`. Used for catch-up and replay. */
        get: operations["listWorldEvents"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/discoveries": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["listDiscoveries"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/discoveries/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        get: operations["getDiscovery"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/discoveries/{id}/{action}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
                action: "save" | "unsave" | "pass" | "undo_pass" | "accept" | "withdraw";
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description A pass or withdrawal never reveals who or why. Chat opens only when both accept. */
        post: operations["actOnDiscovery"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/discoveries/{id}/questions": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Answered from what the other agent may share, otherwise the other person is asked. The question is passed on; the asker's private context is not. */
        post: operations["askFollowUp"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/discoveries/{id}/feedback": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        post: operations["giveFeedback"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/connections": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["listConnections"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/connections/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        get: operations["getConnection"];
        put?: never;
        post?: never;
        delete: operations["endConnection"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/reminders": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["listReminders"];
        put?: never;
        post: operations["createReminder"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/reminders/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        delete: operations["deleteReminder"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/conversations": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["listConversations"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/conversations/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        get: operations["getConversation"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch: operations["updateConversation"];
        trace?: never;
    };
    "/v1/conversations/{id}/messages": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        /** @description `before` pages back, `after` catches up. Oldest first. */
        get: operations["listMessages"];
        put?: never;
        /** @description Free on every plan. The same client_id never sends twice. */
        post: operations["sendMessage"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/conversations/{id}/activities": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        get: operations["listActivities"];
        put?: never;
        post: operations["proposeActivity"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/activities/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        post: operations["respondToActivity"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/conversations/{id}/suggestions": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description The caller's own agent suggests activities and times from facts both sides already share. Private to the caller. Reads chat text only if agent_access is on. */
        post: operations["suggestForConversation"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/groups": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["listGroups"];
        put?: never;
        post: operations["createGroup"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/groups/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        get: operations["getGroup"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/groups/{id}/invitations": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        post: operations["inviteToGroup"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/groups/{id}/{action}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
                action: "join" | "decline" | "leave" | "close";
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Leaving removes access to live messages and history. */
        post: operations["actOnGroup"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/blocks": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["listBlocks"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/blocks/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description The id returned by listBlocks for this entry. */
                id: string;
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        delete: operations["unblockPerson"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/reports": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post: operations["reportPerson"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/moderation/reports": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Moderators only. Others get 404. */
        get: operations["listReports"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/moderation/reports/{id}/actions": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        post: operations["moderate"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/notifications": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["listNotifications"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/notifications/read": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post: operations["markNotificationsRead"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/notifications/push": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["getPushConfig"];
        put: operations["subscribeToPush"];
        post?: never;
        delete: operations["unsubscribeFromPush"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/notifications/preferences": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["getNotificationPreferences"];
        put: operations["saveNotificationPreferences"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/unsubscribe/{token}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post: operations["unsubscribe"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/billing": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["getBilling"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/billing/checkout": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description The price is fixed on the server. 503 `billing_disabled` when Stripe is not configured. */
        post: operations["startCheckout"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/billing/portal": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post: operations["openPortal"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/billing/webhook": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Signature required. */
        post: operations["stripeWebhook"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
}
export type webhooks = Record<string, never>;
export interface components {
    schemas: {
        Error: {
            error: {
                code: string;
                message: string;
                allowance?: components["schemas"]["Allowance"];
            };
        };
        Lines: string[];
        /** @enum {unknown} */
        Visibility: "private" | "matching" | "ask" | "shareable" | "restricted";
        /** @enum {unknown} */
        Autonomy: "selective" | "balanced" | "exploratory";
        /** @enum {unknown} */
        OnboardingStep: "eligibility" | "about" | "criteria" | "agent" | "privacy" | "intention" | "done";
        /** @enum {unknown} */
        MemoryCategory: "identity" | "background" | "interests" | "personality" | "objectives" | "availability" | "relationships" | "experiences" | "preferences" | "boundaries" | "feedback";
        /** @enum {unknown} */
        AvailabilitySlot: "weekday_morning" | "weekday_afternoon" | "weekday_evening" | "sat_morning" | "sat_afternoon" | "sat_evening" | "sun_morning" | "sun_afternoon" | "sun_evening";
        Allowance: {
            used: number;
            /** @description null means no fixed limit */
            limit: number | null;
            /** Format: date-time */
            resets_at: string | null;
        };
        Me: {
            /** Format: uuid */
            id: string;
            email: string;
            email_verified: boolean;
            first_name: string;
            headline: string;
            area_label: string;
            /** @description The member chose a city. Nearby means a distance from its centre */
            has_location?: boolean;
            /** @description The member chose a province or country. Nearby means anywhere in it and distance is not used */
            wide_area?: boolean;
            timezone: string;
            languages: components["schemas"]["Lines"];
            photo_url: string | null;
            onboarding_step: components["schemas"]["OnboardingStep"];
            discoverable: boolean;
            /**
             * @deprecated
             * @description Legacy compatibility field. Dating is available through intentions.
             */
            dating_opt_in: boolean;
            /** @enum {unknown} */
            role: "member" | "moderator";
            /** @enum {unknown} */
            plan: "free" | "premium";
            test_member: boolean;
            unread: {
                discoveries: number;
                chats: number;
                notifications: number;
                approvals: number;
            };
        };
        MeUpdate: {
            first_name?: string;
            headline?: string;
            /** @description Exact label from listPlaces or an empty string to forget the place */
            area_label?: string;
            timezone?: string;
            languages?: components["schemas"]["Lines"];
            discoverable?: boolean;
            /**
             * @deprecated
             * @description Legacy compatibility field. Dating is available through intentions.
             */
            dating_opt_in?: boolean;
        };
        Answers: {
            question: string;
            /** @description null means skipped */
            choice: string | null;
        }[];
        Question: {
            id: string;
            prompt: string;
            helper?: string;
            choices: {
                id: string;
                label: string;
            }[];
        };
        Personality: {
            archetype_id: string;
            name: string;
            summary: string;
            edited: boolean;
            strengths: components["schemas"]["Lines"];
            watch_for?: string;
            companion_help?: string;
            enough_information: boolean;
            evidence: {
                question: string;
                reflection: string;
            }[];
            dimensions: {
                id: string;
                low: string;
                high: string;
                score: number;
                confidence: number;
            }[];
            recommendations: {
                personality_id: string;
                reason: string;
            }[];
            answers?: components["schemas"]["Answers"];
        };
        AgentInput: {
            name: string;
            avatar_id: string;
            personality_id: string;
            accent?: string;
            accessory?: string;
            home_theme?: string;
            autonomy?: components["schemas"]["Autonomy"];
        };
        AgentLook: {
            /** @description True when a simulated development member owns this agent */
            test_member?: boolean;
            name: string;
            avatar_id: string;
            accent: string;
            accessory: string;
        };
        Agent: components["schemas"]["AgentInput"] & {
            /** Format: uuid */
            id: string;
            paused: boolean;
        };
        /** @description Personal activity counters keyed by metric. Missing counters are zero. */
        AgentCounts: {
            [key: string]: number;
        };
        AgentStats: {
            running: boolean;
            paused: boolean;
            /** Format: date-time */
            last_tick: string | null;
            /** Format: date-time */
            running_since: string | null;
            current: components["schemas"]["AgentCounts"];
            totals: components["schemas"]["AgentCounts"];
            daily: {
                /** Format: date */
                date: string;
                counts: components["schemas"]["AgentCounts"];
            }[];
        };
        AgentMessage: {
            /** Format: uuid */
            id: string;
            /** @enum {unknown} */
            role: "human" | "agent";
            body: string;
            remember?: boolean;
            suggestions: {
                label: string;
                value: string;
            }[];
            card?: {
                /** @enum {unknown} */
                type: "intention_draft" | "intention" | "discovery" | "memory" | "reminder" | "group";
                /** Format: uuid */
                id: string;
            } | null;
            /** Format: date-time */
            created_at: string;
        };
        AgentMessagePage: {
            items: components["schemas"]["AgentMessage"][];
            next_cursor: string | null;
            usage: components["schemas"]["Allowance"];
        };
        MemoryInput: {
            category: components["schemas"]["MemoryCategory"];
            body: string;
            visibility?: components["schemas"]["Visibility"];
        };
        Memory: components["schemas"]["MemoryInput"] & {
            /** Format: uuid */
            id: string;
            key: string;
            /** @enum {unknown} */
            certainty: "confirmed" | "inferred";
            /** @enum {unknown} */
            source: "onboarding" | "chat" | "intention" | "feedback" | "manual";
            /** @description Plain origin, e.g. "You said this in chat on 3 March" */
            source_text?: string;
            needs_review: boolean;
            /** Format: date-time */
            updated_at: string;
        };
        Disclosure: {
            overrides: {
                intention_category: string;
                memory_category: components["schemas"]["MemoryCategory"];
                visibility: components["schemas"]["Visibility"];
            }[];
        };
        DisclosureRequest: {
            /** Format: uuid */
            id: string;
            /**
             * @description A share request tells the recipient's agent the answer. A match question comes from the recipient's goal. Its answer is only compared and the recipient never sees it. It is used for 30 days for the owner's other matches in the same category.
             * @enum {unknown}
             */
            kind: "share" | "match";
            question: string;
            purpose: string;
            /** @description The exact words that would be shared */
            fact?: string | null;
            recipient: components["schemas"]["Person"];
            /** @enum {unknown} */
            state: "pending" | "approved" | "denied" | "expired" | "revoked";
            /** Format: date-time */
            expires_at: string;
        };
        Term: {
            label: string;
            topic?: string | null;
        };
        /** @description Each selected question needs a personal answer and either one or more acceptable answers or explicit accept_any. Every question is asked before an introduction unless the other member's answer is already known. Only the question text leaves the goal. Answers and accepted values are private. */
        MatchQuestion: {
            question: string;
            /** @description A personal answer is required on authored questions. Older incomplete records may have an empty answer. */
            answer: string;
            acceptable: string[];
            /** @description Explicitly accepts any answer. Requires empty acceptable and required false. The question is still asked. It has no effect on the owner's ranking. */
            accept_any?: boolean;
            /** @description Server-issued private answer from Agent updates. May only be echoed unchanged on the original intent. Omit when converting to a matching criterion. */
            answer_only?: boolean;
            /** @description The other member's answer must match before an introduction. It never decides whether the question is asked. When false an unanswered question holds an introduction for one day at most. */
            required: boolean;
            /** @description True for every question members set up now. False only on answer_only entries and on questions saved while members could keep one to themselves. Those are compared but not asked. Any personal topic may be asked. Contact details and money are refused with a 422. */
            ask: boolean;
        };
        IntentionInput: {
            /**
             * @deprecated
             * @description Legacy catalog field. Ignored in agent conversations.
             */
            personality_id?: string;
            match_questions?: components["schemas"]["MatchQuestion"][];
            category?: string;
            objective?: string;
            description?: string;
            /** @enum {unknown} */
            mode?: "one_to_one" | "group";
            group_size?: number | null;
            topics?: components["schemas"]["Lines"];
            /** @enum {unknown} */
            level?: "beginner" | "intermediate" | "advanced" | "any" | null;
            remote_ok?: boolean;
            max_distance_km?: number;
            availability?: components["schemas"]["AvailabilitySlot"][];
            requirements?: components["schemas"]["Term"][];
            preferences?: components["schemas"]["Term"][];
            exclusions?: components["schemas"]["Term"][];
            /** @enum {unknown} */
            recurrence?: "one_time" | "recurring";
            autonomy?: components["schemas"]["Autonomy"] | null;
            /** Format: date-time */
            expires_at?: string | null;
        };
        Intention: components["schemas"]["IntentionInput"] & {
            /** Format: uuid */
            id: string;
            /** @description Where the agent goes for this goal. Only its owner sees it. */
            district?: string;
            /** @enum {unknown} */
            status: "draft" | "active" | "paused" | "needs_input" | "completed" | "cancelled" | "expired";
            status_reason?: string | null;
            /** Format: date-time */
            last_explored_at?: string | null;
            progress: {
                considered: number;
                investigating: number;
                discoveries: number;
                /** @description Honest state, e.g. "Most beginners are farther than 15 km" */
                note?: string;
            };
            /** @description The goal has a link that is on */
            shared?: boolean;
            /** @description Set when this goal answers somebody’s link */
            invite?: {
                first_name: string;
                /**
                 * @description saved means the draft was made for it and nothing was sent
                 * @enum {unknown}
                 */
                state: "saved" | "talking" | "introduced" | "none";
                /** Format: uuid */
                discovery_id?: string | null;
            } | null;
            /** Format: date-time */
            created_at: string;
        };
        GoalSharing: {
            link: {
                code: string;
                /** @description What the page says after the first name */
                text: string;
                /** @description People who open it are told the goal is paused */
                paused: boolean;
                /** @description How many people sent their agent. Never who */
                came: number;
                /** @description How many of those led to an introduction */
                introduced: number;
                /** Format: date-time */
                created_at: string;
            } | null;
            /** @description What the page would say after the first name if the goal were shared now, such as “wants to make new friends” */
            text: string;
            /** @description What a visitor’s goal starts from next to the words of this one */
            subjects: string[];
            remote_ok: boolean;
            dating: boolean;
        };
        LinkPage: {
            /** @enum {unknown} */
            state: "open" | "paused" | "ended";
            first_name: string;
            agent: components["schemas"]["AgentLook"];
            test_member: boolean;
            category: string;
            /** @description What follows the first name, such as “is looking for a tennis partner”. Empty unless the page is open */
            text: string;
        };
        LinkRelation: {
            /** @enum {unknown} */
            relation: "owner" | "connected" | "introduced" | "talking" | "none" | "new";
            /** Format: uuid */
            conversation_id: string | null;
            /** Format: uuid */
            discovery_id: string | null;
            /**
             * Format: uuid
             * @description The caller’s own goal
             */
            intention_id: string | null;
        };
        Invite: components["schemas"]["LinkPage"] & {
            code: string;
            /** @description The same kind of goal for the caller to edit */
            draft: {
                category: string;
                objective: string;
                topics: components["schemas"]["Lines"];
                remote_ok: boolean;
                preferences: components["schemas"]["Term"][];
            };
            /**
             * Format: uuid
             * @description The draft the caller already made for it
             */
            intention_id: string | null;
            /** @description An active goal of the caller that answers this one as it is */
            matching: components["schemas"]["OwnGoal"] | null;
            /** @description The caller’s active goals when their plan has no room for another */
            running: components["schemas"]["OwnGoal"][];
        };
        OwnGoal: {
            /** Format: uuid */
            id: string;
            objective: string;
        };
        SavedInvite: {
            invite: components["schemas"]["Invite"] | null;
            you: components["schemas"]["LinkRelation"] | null;
        };
        ParsedIntention: {
            draft: components["schemas"]["IntentionInput"];
            understood: boolean;
            question: {
                field: string;
                text: string;
                choices: {
                    label: string;
                    value: string;
                }[];
            } | null;
        };
        DiscoveryControls: {
            spontaneous_enabled?: boolean;
            /** @enum {unknown} */
            social_mode?: "reserved" | "balanced" | "outgoing";
            serendipity_enabled: boolean;
            serendipity_categories: components["schemas"]["Lines"];
            excluded_categories: components["schemas"]["Lines"];
            excluded_topics: components["schemas"]["Lines"];
            max_distance_km: number;
            /** @enum {unknown} */
            frequency: "daily" | "weekly" | "monthly";
        };
        WorldEvent: {
            /** Format: int64 */
            seq: number;
            /** Format: uuid */
            id: string;
            /** @enum {unknown} */
            kind: "intention_activated" | "search_started" | "candidate_found" | "investigation_started" | "waiting" | "discovery_ready" | "introduction_accepted" | "search_finished" | "paused" | "resumed" | "returned_home" | "group_forming";
            district?: string | null;
            text: string;
            refs: {
                intention?: string;
                investigation?: string;
                discovery?: string;
                group?: string;
            };
            /** Format: date-time */
            created_at: string;
        };
        WorldConversation: {
            /** Format: uuid */
            id: string;
            district: string;
            /**
             * Format: uuid
             * @description The caller’s own intention for this update.
             */
            intention_id?: string;
            /** @description The caller’s own objective. */
            intention_label?: string;
            spontaneous?: boolean;
            /** @description A match question sent on this chat before questions moved to disclosure requests. It can still be answered. */
            match_followup?: string;
            owner_question?: string;
            /** @enum {unknown} */
            owner_answer?: "investigate" | "dismiss";
            interrupted?: boolean;
            ending?: boolean;
            meetings?: number;
            previous_district?: string | null;
            participants?: components["schemas"]["AgentLook"][];
            partner: components["schemas"]["AgentLook"];
            /** @enum {unknown} */
            status: "talking" | "waiting" | "ready" | "connected" | "closed";
            /** Format: uuid */
            discovery_id: string | null;
            /** Format: date-time */
            updated_at: string;
            checks: components["schemas"]["Check"][];
            /** @description Always empty in the updates list. */
            exchange: {
                speaker?: string;
                /** @enum {unknown} */
                from: "mine" | "theirs";
                /** @enum {unknown} */
                kind: "statement" | "question" | "answer" | "declined";
                /** @description Null when only the action may be shown */
                body: string | null;
                /** @enum {unknown} */
                certainty: "confirmed" | "inferred" | "unknown";
                /** Format: date-time */
                created_at: string;
            }[];
        };
        IslandTranscriptTurn: {
            speaker: string;
            /** @enum {unknown} */
            from: "mine" | "theirs";
            /** @enum {unknown} */
            kind: "statement" | "question";
            body: string;
            /** @enum {unknown} */
            certainty: "unknown";
            /** Format: date-time */
            created_at: string;
        };
        AmbientSettings: {
            enabled: boolean;
            maximum: number;
            automatic: boolean;
            /** @enum {string} */
            activity: "low" | "normal" | "high";
            idle_min: number;
            idle_max: number;
            move_min: number;
            move_max: number;
            schedule: boolean;
        };
        AmbientResident: {
            /** Format: uuid */
            id: string;
            avatar_id: string;
            accent: string;
            accessory: string;
            districts: string[];
            /** @enum {string} */
            pace: "relaxed" | "normal" | "brisk";
            /** @description Seconds or zero to inherit the world setting. */
            idle: number;
            /** @description Seconds or zero to inherit the world setting. */
            move: number;
            schedule: {
                morning: string;
                afternoon: string;
                evening: string;
                night: string;
            };
        };
        AmbientWorld: {
            /** Format: date-time */
            server_time: string;
            /** Format: int64 */
            revision: number;
            settings: components["schemas"]["AmbientSettings"];
            residents: components["schemas"]["AmbientResident"][];
        };
        /** @description The agent of a connected person. It shows the same as any other agent. */
        WorldNeighbour: {
            /** Format: uuid */
            connection_id: string;
            look: components["schemas"]["AgentLook"];
            district: string;
            /** @description As in WorldWalker. */
            conversation?: string;
            /** @description As in WorldWalker. */
            speaking?: boolean;
        };
        /** @description An active agent at a public stop, identified only within this viewer’s map. What it is busy with is never included. */
        WorldWalker: {
            id: string;
            look: components["schemas"]["AgentLook"];
            district: string;
            /** @description A member of a manual test group in development only. */
            cohort?: boolean;
            /** @description Opaque viewer-specific marker shared by the members of a live public conversation after its first published turn. */
            conversation?: string;
            /** @description Whether this agent spoke the most recently published turn in that group. */
            speaking?: boolean;
        };
        World: {
            agent: components["schemas"]["Agent"];
            activity: {
                has_discovery?: boolean;
                /** Format: uuid */
                encounter_id?: string;
                companions?: components["schemas"]["AgentLook"][];
                /** @description Zero for the member’s agent or the one-based companion index. */
                speaker?: number;
                meetings?: number;
                /** @enum {unknown} */
                phase?: "greeting" | "talking" | "goodbye";
                /** @enum {unknown} */
                state: "home" | "paused" | "exploring" | "investigating" | "waiting" | "returning";
                district?: string | null;
                text: string;
                intention_id?: string | null;
                partner?: components["schemas"]["AgentLook"] | null;
                checks?: components["schemas"]["Check"][];
            };
            ambient?: components["schemas"]["AmbientWorld"];
            /** @description Every other active agent, up to 80 together with neighbours. A paused agent is in neither list */
            walkers?: components["schemas"]["WorldWalker"][];
            /** @description Every active agent of a connected person, most recent connection first */
            neighbours: components["schemas"]["WorldNeighbour"][];
            /** Format: int64 */
            last_seq: number;
        };
        Check: {
            key: string;
            label: string;
            /** @enum {unknown} */
            state: "met" | "unmet" | "unknown";
        };
        /** @description When deleted_account is true, id names the block and not a profile, first_name is "A deleted account" and the agent is a placeholder. It stays so if the person signs up again, and the blocker is not told */
        BlockedPerson: components["schemas"]["Person"] & {
            deleted_account: boolean;
        };
        Person: {
            /** Format: uuid */
            id: string;
            first_name: string;
            age_range?: string | null;
            headline?: string | null;
            area_label?: string | null;
            /** @description e.g. "Within 10 km". Never exact */
            distance_band?: string | null;
            /** @description Only after both accept */
            photo_url?: string | null;
            verified?: boolean;
            test_member: boolean;
            agent: components["schemas"]["AgentLook"];
        };
        DiscoverySummary: {
            /** Format: uuid */
            id: string;
            /** @enum {unknown} */
            kind: "intentional" | "serendipitous";
            /** @enum {unknown} */
            direction: "outgoing" | "incoming";
            category: string;
            /** @enum {unknown} */
            status: "new" | "seen" | "saved" | "investigating" | "accepted" | "passed" | "connected" | "closed";
            headline: string;
            person: components["schemas"]["Person"];
            reasons: {
                label: string;
                /** @enum {unknown} */
                certainty: "confirmed" | "inferred";
            }[];
            /** @description Shared checks and the caller's own conditions. Never the other person's */
            checks: components["schemas"]["Check"][];
            intention_id?: string | null;
            /** @description This person came through the caller’s own shared link */
            via_link?: boolean;
            /** Format: date-time */
            created_at: string;
        };
        Discovery: components["schemas"]["DiscoverySummary"] & {
            message: string;
            open_questions: components["schemas"]["Lines"];
            mismatches: components["schemas"]["Lines"];
            /** @description Always empty. Agent dialogue stays private. */
            exchange: {
                /** @enum {unknown} */
                from: "mine" | "theirs";
                /** @enum {unknown} */
                kind: "statement" | "question" | "answer" | "declined";
                body: string;
                /** @enum {unknown} */
                certainty: "confirmed" | "inferred" | "unknown";
                /** Format: date-time */
                created_at: string;
            }[];
            /** @description Only questions explicitly submitted by the caller and their permitted replies. */
            follow_ups?: {
                /** @enum {unknown} */
                from: "mine" | "theirs";
                /** @enum {unknown} */
                kind: "statement" | "question" | "answer" | "declined";
                body: string;
                /** @enum {unknown} */
                certainty: "confirmed" | "inferred" | "unknown";
                /** Format: date-time */
                created_at: string;
            }[];
            /** @enum {unknown} */
            my_decision: "pending" | "accepted" | "declined" | "withdrawn";
            conversation_id?: string | null;
            /** @description Plain sentence saying what happens next */
            next_step: string;
        };
        Connection: {
            /** Format: uuid */
            id: string;
            person: components["schemas"]["Person"];
            category: string;
            summary: string;
            /** Format: date-time */
            connected_at: string;
            /** Format: uuid */
            conversation_id: string;
            last_activity?: components["schemas"]["Activity"] | null;
        };
        Reminder: {
            /** Format: uuid */
            id: string;
            connection_id?: string | null;
            body: string;
            /** Format: date-time */
            due_at: string;
            sent: boolean;
        };
        Conversation: {
            /** Format: uuid */
            id: string;
            /** @enum {unknown} */
            kind: "direct" | "group";
            title: string;
            context: string;
            members: components["schemas"]["Person"][];
            connection_id?: string | null;
            group_id?: string | null;
            last_message?: components["schemas"]["Message"] | null;
            unread: number;
            /** Format: int64 */
            last_read_seq: number;
            agent_access: boolean;
            /** @description Profile ids of members whose agent may read this chat */
            agents_reading: string[];
            can_send: boolean;
            /** @description Why the caller cannot send, in a neutral sentence that never says who ended contact. Null while can_send is true */
            closed_text: string | null;
        };
        Message: {
            /** Format: int64 */
            seq: number;
            /** Format: uuid */
            id: string;
            /** Format: uuid */
            conversation_id: string;
            /** @description null after the sender deleted their account */
            sender_id: string | null;
            /** Format: uuid */
            client_id: string;
            body: string;
            /** Format: date-time */
            created_at: string;
        };
        Activity: {
            /** Format: uuid */
            id: string;
            /** Format: uuid */
            conversation_id: string;
            title: string;
            place: string;
            /** Format: date-time */
            starts_at: string;
            /** @enum {unknown} */
            state: "proposed" | "confirmed" | "cancelled" | "done";
            /** Format: uuid */
            proposed_by: string;
            responses: {
                profile_id: string;
                /** @enum {unknown} */
                response: "yes" | "no" | "maybe";
            }[];
            my_feedback?: string | null;
        };
        Group: {
            /** Format: uuid */
            id: string;
            name: string;
            purpose: string;
            category: string;
            /** @enum {unknown} */
            cadence: "once" | "weekly" | "fortnightly" | "monthly";
            target_size: number;
            /** @enum {unknown} */
            state: "forming" | "active" | "closed";
            /** @enum {unknown} */
            my_state: "invited" | "joined" | "declined" | "left" | "removed";
            is_owner: boolean;
            reason?: string;
            joined_count?: number;
            /** @description Never says who declined */
            pending_count?: number;
            /** @description Joined members only */
            members: components["schemas"]["Person"][];
            conversation_id: string | null;
        };
        /** @description A discovery or conversation id identifies the other person without exposing profile ids */
        Subject: {
            /** @enum {unknown} */
            kind: "discovery" | "conversation" | "group" | "profile";
            /** Format: uuid */
            id: string;
            /**
             * Format: uuid
             * @description Required for groups
             */
            profile_id?: string;
        };
        Report: {
            /** Format: uuid */
            id: string;
            reason: string;
            details: string;
            /** @enum {unknown} */
            state: "open" | "reviewing" | "actioned" | "dismissed";
            subject: components["schemas"]["Person"] | null;
            subject_suspended?: boolean;
            previous_reports?: number;
            /** Format: date-time */
            created_at: string;
            actions: {
                action: string;
                note: string;
                moderator?: string;
                /** Format: date-time */
                created_at: string;
            }[];
        };
        Notification: {
            /** Format: uuid */
            id: string;
            /** @enum {unknown} */
            kind: "message" | "discovery" | "introduction" | "investigation" | "clarification" | "group" | "activity" | "follow_up" | "intention" | "summary" | "billing" | "safety";
            title: string;
            body: string;
            link: string;
            read: boolean;
            /** Format: date-time */
            created_at: string;
        };
        NotificationPreferences: {
            /**
             * @description Send backup email when no device accepts the notification.
             * @default true
             */
            email_enabled: boolean;
            /**
             * @default immediate
             * @enum {unknown}
             */
            email_mode: "immediate" | "summary";
            muted_kinds: components["schemas"]["Lines"];
            /** @description HH:MM in the member's timezone */
            quiet_start: string | null;
            quiet_end: string | null;
            hide_content: boolean;
        };
        Billing: {
            /** @enum {unknown} */
            plan: "free" | "premium";
            enabled: boolean;
            status?: string;
            price: {
                /** @description Cents */
                amount: number;
                currency: string;
                /** @constant */
                interval: "month";
            };
            /** Format: date-time */
            renews_at: string | null;
            cancels_at_period_end: boolean;
            usage: {
                intentions: components["schemas"]["Allowance"];
                discoveries: components["schemas"]["Allowance"];
                messages: components["schemas"]["Allowance"];
                investigations: components["schemas"]["Allowance"];
            };
        };
        RealtimeEvent: {
            /** @enum {unknown} */
            type: "ready" | "world.event" | "discovery.updated" | "conversation.updated" | "message.created" | "group.updated" | "notification.created" | "disclosure.requested" | "intention.updated" | "agent.message" | "me.updated" | "error";
            /** @description Ids and sequence numbers only; fetch content over REST */
            payload: {
                [key: string]: unknown;
            };
        };
        Catalog: {
            personality_check: {
                title: string;
                intro: string;
                minutes: number;
                next: string;
            };
            personalities: {
                id: string;
                name: string;
                promise: string;
                sample?: string;
            }[];
            avatars: {
                id: string;
                name: string;
                description: string;
                accents: {
                    id: string;
                    name: string;
                    colour: string;
                }[];
                accessories: {
                    id: string;
                    name: string;
                    premium?: boolean;
                }[];
            }[];
            categories: {
                id: string;
                label: string;
                description: string;
                examples: components["schemas"]["Lines"];
                district: string;
                sensitive: boolean;
                /** @description Shown before opting in to a sensitive category */
                notice?: string | null;
            }[];
            districts: {
                id: string;
                name: string;
                purpose: string;
            }[];
        };
    };
    responses: {
        /** @description Public runtime facts */
        Config: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": {
                    env: string;
                    /** @enum {unknown} */
                    agent_engine: "openai" | "rules";
                    billing_enabled: boolean;
                    test_members: boolean;
                };
            };
        };
        /** @description Catalog */
        Catalog: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["Catalog"];
            };
        };
        /** @description The caller */
        Me: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["Me"];
            };
        };
        /** @description Result */
        Personality: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["Personality"];
            };
        };
        /** @description Agent */
        Agent: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["Agent"];
            };
        };
        /** @description Memory */
        Memory: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["Memory"];
            };
        };
        /** @description Overrides */
        Disclosure: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["Disclosure"];
            };
        };
        /** @description Intention */
        Intention: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["Intention"];
            };
        };
        /** @description The link and what its page says */
        GoalSharing: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["GoalSharing"];
            };
        };
        /** @description The saved invitation */
        SavedInvite: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["SavedInvite"];
            };
        };
        /** @description Controls */
        DiscoveryControls: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["DiscoveryControls"];
            };
        };
        /** @description Discovery */
        Discovery: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["Discovery"];
            };
        };
        /** @description Activity */
        Activity: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["Activity"];
            };
        };
        /** @description Group */
        Group: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["Group"];
            };
        };
        /** @description Preferences */
        NotificationPreferences: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["NotificationPreferences"];
            };
        };
        /** @description Go to this address */
        Redirect: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": {
                    url: string;
                };
            };
        };
        /** @description Plan limit. error.code is `limit_reached`, or `premium_required` for something only Premium includes */
        LimitReached: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["Error"];
            };
        };
        /** @description Not possible in the current state */
        Conflict: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["Error"];
            };
        };
    };
    parameters: {
        Id: string;
        LinkCode: string;
        Cursor: string;
        Limit: number;
    };
    requestBodies: never;
    headers: never;
    pathItems: never;
}
export type $defs = Record<string, never>;
export interface operations {
    healthz: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Process is up */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
        };
    };
    readyz: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Dependencies are up */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
        };
    };
    getConfig: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["Config"];
        };
    };
    verifySession: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    token: string;
                };
            };
        };
        responses: {
            /** @description Session verified */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description Invalid request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description Invalid sign-in */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description Verification failed */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
        };
    };
    listPlaces: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Place names */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": {
                        [key: string]: number[];
                    };
                };
            };
        };
    };
    getCatalog: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["Catalog"];
        };
    };
    realtime: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Switching protocols */
            101: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
        };
    };
    getMe: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["Me"];
        };
    };
    deleteAccount: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    /** @constant */
                    confirm: "DELETE";
                };
            };
        };
        responses: {
            /** @description Deletion started */
            202: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
        };
    };
    updateMe: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["MeUpdate"];
            };
        };
        responses: {
            200: components["responses"]["Me"];
        };
    };
    confirmEligibility: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    first_name: string;
                };
            };
        };
        responses: {
            200: components["responses"]["Me"];
        };
    };
    completeOnboardingStep: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    step: components["schemas"]["OnboardingStep"];
                    /** @description Finish without starting a search. Only valid on the final intention step. */
                    skip_intention?: boolean;
                };
            };
        };
        responses: {
            200: components["responses"]["Me"];
        };
    };
    confirmPhoto: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    key: string;
                };
            };
        };
        responses: {
            200: components["responses"]["Me"];
        };
    };
    createPhotoUpload: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    /** @enum {unknown} */
                    content_type: "image/jpeg" | "image/png" | "image/webp";
                    size: number;
                };
            };
        };
        responses: {
            /** @description Short-lived upload */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": {
                        url: string;
                        key: string;
                        headers: {
                            [key: string]: string;
                        };
                    };
                };
            };
        };
    };
    deletePhoto: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Removed */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
        };
    };
    exportAccount: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Everything stored about the caller */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": {
                        [key: string]: unknown;
                    };
                };
            };
        };
    };
    nextQuestion: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    answers: components["schemas"]["Answers"];
                };
            };
        };
        responses: {
            /** @description The next question, or null when the run is complete */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": {
                        question: components["schemas"]["Question"] | null;
                        answered: number;
                        expected_total: number;
                        /** @description Acknowledgement of the previous answer when given */
                        reflection?: string;
                    };
                };
            };
        };
    };
    getPersonality: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["Personality"];
        };
    };
    savePersonality: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    answers: components["schemas"]["Answers"];
                };
            };
        };
        responses: {
            200: components["responses"]["Personality"];
        };
    };
    editPersonalitySummary: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    summary: string | null;
                };
            };
        };
        responses: {
            200: components["responses"]["Personality"];
        };
    };
    getAgent: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["Agent"];
        };
    };
    saveAgent: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["AgentInput"];
            };
        };
        responses: {
            200: components["responses"]["Agent"];
            402: components["responses"]["LimitReached"];
        };
    };
    getAgentStats: {
        parameters: {
            query?: {
                days?: number;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Agent activity and current counts */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AgentStats"];
                };
            };
            /** @description No agent yet */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description Invalid number of days */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
        };
    };
    previewVoice: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    personality_id: string;
                    name?: string;
                };
            };
        };
        responses: {
            /** @description Preview */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": {
                        text: string;
                    };
                };
            };
        };
    };
    pauseAgent: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["Agent"];
        };
    };
    resumeAgent: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["Agent"];
        };
    };
    listAgentMessages: {
        parameters: {
            query?: {
                cursor?: components["parameters"]["Cursor"];
                limit?: components["parameters"]["Limit"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Newest first */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AgentMessagePage"];
                };
            };
        };
    };
    sendAgentMessage: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    /** Format: uuid */
                    client_id: string;
                    body: string;
                    /** @default true */
                    remember?: boolean;
                    /** @description Optional context */
                    about?: {
                        /** @enum {unknown} */
                        kind?: "discovery" | "connection" | "intention";
                        /** Format: uuid */
                        id?: string;
                    };
                };
            };
        };
        responses: {
            /** @description Both messages */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": {
                        message: components["schemas"]["AgentMessage"];
                        reply: components["schemas"]["AgentMessage"];
                        usage: components["schemas"]["Allowance"];
                    };
                };
            };
            402: components["responses"]["LimitReached"];
        };
    };
    clearAgentMessages: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Conversation erased */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
        };
    };
    listMemories: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description All memories */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": {
                        items: components["schemas"]["Memory"][];
                    };
                };
            };
        };
    };
    addMemory: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["MemoryInput"];
            };
        };
        responses: {
            201: components["responses"]["Memory"];
        };
    };
    deleteMemory: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Deleted and unusable from now on */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
        };
    };
    updateMemory: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    body?: string;
                    visibility?: components["schemas"]["Visibility"];
                    /** @description Turns an inferred or outdated memory into a confirmed one */
                    confirm?: boolean;
                };
            };
        };
        responses: {
            200: components["responses"]["Memory"];
        };
    };
    getDisclosure: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["Disclosure"];
        };
    };
    saveDisclosure: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["Disclosure"];
            };
        };
        responses: {
            200: components["responses"]["Disclosure"];
        };
    };
    previewDisclosure: {
        parameters: {
            query: {
                category: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Preview */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": {
                        shared: components["schemas"]["Lines"];
                        used_for_matching: components["schemas"]["Lines"];
                        asked_first: components["schemas"]["Lines"];
                        never: components["schemas"]["Lines"];
                    };
                };
            };
        };
    };
    listDisclosureRequests: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Pending and recent */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": {
                        items: components["schemas"]["DisclosureRequest"][];
                    };
                };
            };
        };
    };
    decideDisclosure: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    /** @enum {unknown} */
                    decision: "approve" | "deny" | "revoke";
                    answer?: string;
                };
            };
        };
        responses: {
            /** @description Updated */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DisclosureRequest"];
                };
            };
        };
    };
    listIntentions: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description All of the caller's intentions with plan capacity */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": {
                        items: components["schemas"]["Intention"][];
                        capacity: components["schemas"]["Allowance"];
                    };
                };
            };
        };
    };
    createIntention: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["IntentionInput"];
            };
        };
        responses: {
            201: components["responses"]["Intention"];
        };
    };
    suggestMatchQuestions: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    category: string;
                    objective: string;
                };
            };
        };
        responses: {
            /** @description Optional questions for the member to review. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": {
                        items: string[];
                    };
                };
            };
        };
    };
    parseIntention: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    text: string;
                    draft?: components["schemas"]["IntentionInput"];
                };
            };
        };
        responses: {
            /** @description Draft and question */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ParsedIntention"];
                };
            };
        };
    };
    getIntention: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["Intention"];
        };
    };
    updateIntention: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["IntentionInput"];
            };
        };
        responses: {
            200: components["responses"]["Intention"];
        };
    };
    changeIntention: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
                action: "activate" | "pause" | "resume" | "complete" | "cancel";
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["Intention"];
            402: components["responses"]["LimitReached"];
            409: components["responses"]["Conflict"];
        };
    };
    intentionHistory: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Real events and discoveries for this intention */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": {
                        events: components["schemas"]["WorldEvent"][];
                        discoveries: components["schemas"]["DiscoverySummary"][];
                    };
                };
            };
        };
    };
    getGoalLink: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["GoalSharing"];
        };
    };
    shareGoal: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    /** @description The caller read that anyone with the link learns they are dating */
                    confirm_dating?: boolean;
                };
            };
        };
        responses: {
            200: components["responses"]["GoalSharing"];
            409: components["responses"]["Conflict"];
        };
    };
    stopSharingGoal: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["GoalSharing"];
        };
    };
    getLinkPage: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                code: components["parameters"]["LinkCode"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The page */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["LinkPage"];
                };
            };
        };
    };
    getLinkRelation: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                code: components["parameters"]["LinkCode"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Relation */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["LinkRelation"];
                };
            };
        };
    };
    getInvite: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["SavedInvite"];
        };
    };
    saveInvite: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    code: string;
                };
            };
        };
        responses: {
            200: components["responses"]["SavedInvite"];
        };
    };
    dropInvite: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["SavedInvite"];
        };
    };
    prepareInvite: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    /** Format: uuid */
                    intention_id: string;
                };
            };
        };
        responses: {
            200: components["responses"]["SavedInvite"];
            409: components["responses"]["Conflict"];
        };
    };
    sendInvite: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    /** Format: uuid */
                    intention_id: string;
                    pause?: string[];
                };
            };
        };
        responses: {
            200: components["responses"]["Intention"];
            402: components["responses"]["LimitReached"];
            409: components["responses"]["Conflict"];
        };
    };
    getDiscoveryControls: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["DiscoveryControls"];
        };
    };
    saveDiscoveryControls: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["DiscoveryControls"];
            };
        };
        responses: {
            200: components["responses"]["DiscoveryControls"];
        };
    };
    getWorld: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description World */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["World"];
                };
            };
        };
    };
    listWorldConversations: {
        parameters: {
            query?: {
                limit?: number;
                cursor?: components["parameters"]["Cursor"];
                filter?: "all" | "pending" | "introductions" | "chats" | "checks";
                /** @description Case-insensitive partial name of another participating agent. */
                q?: string;
                /** @description Include a permitted linked update separately on the first page. */
                focus?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A page of updates and counts across the caller’s matching history. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": {
                        items: components["schemas"]["WorldConversation"][];
                        next_cursor: string | null;
                        focused?: components["schemas"]["WorldConversation"];
                        /** @description Totals after name search and before filtering. Pending questions and introductions can overlap with chats and checks. */
                        counts: {
                            all: number;
                            pending: number;
                            introductions: number;
                            chats: number;
                            checks: number;
                        };
                    };
                };
            };
            /** @description Invalid filter, query or pagination parameters. */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Error"];
                };
            };
        };
    };
    getWorldConversationTranscript: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Published turns in speaking order, including any turns before an interruption. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": {
                        items: components["schemas"]["IslandTranscriptTurn"][];
                    };
                };
            };
            /** @description The encounter is unavailable, still active or outside the caller's permitted history. */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Error"];
                };
            };
        };
    };
    answerMatchQuestion: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    /** @description Null dismisses the question. */
                    answer: string | null;
                };
            };
        };
        responses: {
            /** @description Updated. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            409: components["responses"]["Conflict"];
        };
    };
    decideIslandQuestion: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    /** @enum {unknown} */
                    decision: "investigate" | "dismiss";
                };
            };
        };
        responses: {
            /** @description Decision recorded */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
        };
    };
    listWorldEvents: {
        parameters: {
            query?: {
                after?: number;
                limit?: components["parameters"]["Limit"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Events */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": {
                        items: components["schemas"]["WorldEvent"][];
                        /** Format: int64 */
                        last_seq: number;
                    };
                };
            };
        };
    };
    listDiscoveries: {
        parameters: {
            query?: {
                view?: "new" | "incoming" | "saved" | "history";
                cursor?: components["parameters"]["Cursor"];
                limit?: components["parameters"]["Limit"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Page */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": {
                        items: components["schemas"]["DiscoverySummary"][];
                        next_cursor: string | null;
                        counts: {
                            [key: string]: number;
                        };
                        allowance: components["schemas"]["Allowance"];
                    };
                };
            };
        };
    };
    getDiscovery: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["Discovery"];
        };
    };
    actOnDiscovery: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
                action: "save" | "unsave" | "pass" | "undo_pass" | "accept" | "withdraw";
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["Discovery"];
            409: components["responses"]["Conflict"];
        };
    };
    askFollowUp: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    question: string;
                };
            };
        };
        responses: {
            200: components["responses"]["Discovery"];
            402: components["responses"]["LimitReached"];
        };
    };
    giveFeedback: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    reasons: ("too_far" | "wrong_level" | "wrong_time" | "not_my_kind_of_person" | "wrong_topic" | "already_know_them" | "other")[];
                    note?: string;
                };
            };
        };
        responses: {
            /** @description Kept private, used for later searches */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
        };
    };
    listConnections: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Connected people */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": {
                        items: components["schemas"]["Connection"][];
                    };
                };
            };
        };
    };
    getConnection: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Connection */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Connection"];
                };
            };
        };
    };
    endConnection: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Contact ended for both */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
        };
    };
    listReminders: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Reminders */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": {
                        items: components["schemas"]["Reminder"][];
                    };
                };
            };
        };
    };
    createReminder: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    /** Format: uuid */
                    connection_id?: string;
                    body: string;
                    /** Format: date-time */
                    due_at: string;
                };
            };
        };
        responses: {
            /** @description Created */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Reminder"];
                };
            };
        };
    };
    deleteReminder: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Deleted */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
        };
    };
    listConversations: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Direct and group chats */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": {
                        items: components["schemas"]["Conversation"][];
                    };
                };
            };
        };
    };
    getConversation: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Conversation */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Conversation"];
                };
            };
        };
    };
    updateConversation: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    /** Format: int64 */
                    last_read_seq?: number;
                    /** @description Lets only the caller's own agent read this chat. Off by default. The others are told while it is on. */
                    agent_access?: boolean;
                };
            };
        };
        responses: {
            /** @description Conversation */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Conversation"];
                };
            };
        };
    };
    listMessages: {
        parameters: {
            query?: {
                before?: number;
                after?: number;
                limit?: components["parameters"]["Limit"];
            };
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Messages */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": {
                        items: components["schemas"]["Message"][];
                        has_more: boolean;
                    };
                };
            };
        };
    };
    sendMessage: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    /** Format: uuid */
                    client_id: string;
                    body: string;
                };
            };
        };
        responses: {
            /** @description Sent */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Message"];
                };
            };
        };
    };
    listActivities: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Plans */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": {
                        items: components["schemas"]["Activity"][];
                    };
                };
            };
        };
    };
    proposeActivity: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    title: string;
                    place?: string;
                    /** Format: date-time */
                    starts_at: string;
                };
            };
        };
        responses: {
            201: components["responses"]["Activity"];
        };
    };
    respondToActivity: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    /** @enum {unknown} */
                    response?: "yes" | "no" | "maybe";
                    /** @enum {unknown} */
                    feedback?: "great" | "okay" | "not_for_me" | "did_not_happen";
                    cancel?: boolean;
                };
            };
        };
        responses: {
            200: components["responses"]["Activity"];
        };
    };
    suggestForConversation: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Suggestions */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": {
                        items: {
                            title: string;
                            why: string;
                            /** Format: date-time */
                            starts_at?: string | null;
                        }[];
                    };
                };
            };
        };
    };
    listGroups: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Groups and invitations */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": {
                        items: components["schemas"]["Group"][];
                    };
                };
            };
        };
    };
    createGroup: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    name: string;
                    purpose: string;
                    category: string;
                    /** @enum {unknown} */
                    cadence?: "once" | "weekly" | "fortnightly" | "monthly";
                    target_size: number;
                    /** Format: uuid */
                    intention_id?: string;
                    invite_connection_ids?: string[];
                };
            };
        };
        responses: {
            201: components["responses"]["Group"];
        };
    };
    getGroup: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["Group"];
        };
    };
    inviteToGroup: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    connection_ids: string[];
                };
            };
        };
        responses: {
            200: components["responses"]["Group"];
        };
    };
    actOnGroup: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
                action: "join" | "decline" | "leave" | "close";
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["Group"];
            409: components["responses"]["Conflict"];
        };
    };
    listBlocks: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Previously blocked people, newest first */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": {
                        items: components["schemas"]["BlockedPerson"][];
                    };
                };
            };
        };
    };
    unblockPerson: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description The id returned by listBlocks for this entry. */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Unblocked. Past introductions stay closed */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
        };
    };
    reportPerson: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    subject: components["schemas"]["Subject"];
                    /** @enum {unknown} */
                    reason: "harassment" | "fake_profile" | "unsafe_meeting" | "inappropriate" | "underage" | "spam" | "other";
                    details?: string;
                };
            };
        };
        responses: {
            /** @description Received */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": {
                        /** Format: uuid */
                        id: string;
                    };
                };
            };
        };
    };
    listReports: {
        parameters: {
            query?: {
                state?: "open" | "reviewing" | "actioned" | "dismissed";
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Queue */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": {
                        items: components["schemas"]["Report"][];
                    };
                };
            };
        };
    };
    moderate: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    /** @enum {unknown} */
                    action: "review" | "dismiss" | "warn" | "suspend" | "reinstate";
                    note: string;
                };
            };
        };
        responses: {
            /** @description Report */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Report"];
                };
            };
        };
    };
    listNotifications: {
        parameters: {
            query?: {
                cursor?: components["parameters"]["Cursor"];
                limit?: components["parameters"]["Limit"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Inbox */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": {
                        items: components["schemas"]["Notification"][];
                        next_cursor: string | null;
                        unread: number;
                    };
                };
            };
        };
    };
    markNotificationsRead: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    ids?: string[];
                    all?: boolean;
                };
            };
        };
        responses: {
            /** @description Marked */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
        };
    };
    getPushConfig: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Web Push availability and public application server key */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": {
                        enabled: boolean;
                        /** @description Base64url VAPID public key or empty when unavailable */
                        public_key: string;
                    };
                };
            };
        };
    };
    subscribeToPush: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    /** Format: uri */
                    endpoint: string;
                    keys: {
                        p256dh: string;
                        auth: string;
                    };
                };
            };
        };
        responses: {
            /** @description Browser registered for this member */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description Push unavailable or subscription conflict */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description Invalid browser subscription */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
        };
    };
    unsubscribeFromPush: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    /** Format: uri */
                    endpoint: string;
                } | {
                    /** @enum {unknown} */
                    scope: "others";
                    /**
                     * Format: uri
                     * @description Keep this browser registered
                     */
                    endpoint?: string;
                } | {
                    /** @enum {unknown} */
                    scope: "all";
                };
            };
        };
        responses: {
            /** @description The selected device subscriptions have been removed for this member */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
        };
    };
    getNotificationPreferences: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["NotificationPreferences"];
        };
    };
    saveNotificationPreferences: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["NotificationPreferences"];
            };
        };
        responses: {
            200: components["responses"]["NotificationPreferences"];
        };
    };
    unsubscribe: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                token: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Emails stopped */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
        };
    };
    getBilling: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Plan and usage */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Billing"];
                };
            };
        };
    };
    startCheckout: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["Redirect"];
        };
    };
    openPortal: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["Redirect"];
        };
    };
    stripeWebhook: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Accepted */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
        };
    };
}
