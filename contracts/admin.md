# Private console API

The console uses same-origin JSON at /admin-api on the admin hostname. The validated Cloudflare application assertion and an active operator grant are required for every route. A mutation also requires the exact Origin, application/json and the X-CSRF-Token value returned by the session endpoint. A 401 ends the session, 403 denies access or a stale token, 409 indicates conflicting state, 422 invalid input and 428 requires reauthentication. Errors contain a string or an object with code and message under error.

| Method and route | Contract |
|---|---|
| GET /session | id, name, email, csrf, expires_at |
| GET /check | 204 if authorized, used by the static server |
| GET /admins | items with id, name, email, granted_at |
| POST /admins | profile_id and reason of 5 to 300 characters |
| DELETE /admins/{id} | reason of 5 to 300 characters |
| GET /audit?page=1 | items with id, actor, action, target, details, created_at. Returns total and page, 30 per page |
| GET /world | revision, settings, residents and options with districts, avatars, accents and accessories |
| PUT /world | revision and complete settings |
| POST /residents | revision and resident without id |
| PUT /residents/{id} | revision and resident without id |
| DELETE /residents/{id} | revision |

All World mutations return the new World snapshot. Settings contain enabled, automatic, maximum (0 to 50), activity (low, normal, high), schedule, idle_min and idle_max (5 to 1800 seconds), move_min and move_max (15 to 3600 seconds). A resident includes name, avatar_id, accent, accessory, active, districts, pace (relaxed, normal, brisk), idle and move in seconds (0 inherits defaults), and schedule with morning, afternoon, evening and night district IDs or empty values.

## Operations

```text
GET /overview?days=1|7|30|90 -> {days, members,active_intents,open_reports,failed_jobs,current:Metrics,previous:Metrics}
Metrics={registrations,active_members,onboarded,discoveries,introductions,connections,conversations,meaningful,ai_cost_usd,emails_sent,emails_failed} window values; onboarded=completed among window registrations.
GET /members?q=&status=all|active|suspended&plan=all|free|premium&offset=0 -> {items:Member[],total,offset,limit}
GET /members/{id} -> Member including history.
Member={id,name,email,role:'member'|'moderator'|'admin',status:'active'|'suspended',created_at,last_seen_at:string|null,verified:boolean,onboarded:boolean,agent_name:string|null,agent_paused:boolean,active_intents,connections,introductions,plan:'free'|'premium',complimentary:boolean,paid:boolean,history?:{action,note,created_at}[]}
POST /members/{id}/actions {action:'suspend'|'restore'|'pause'|'resume'|'grant_moderator'|'revoke_moderator'|'grant_premium'|'revoke_premium'|'delete',reason:string (3-500),confirm?:string} delete requires exact member email as confirm. No actions on admins, no plan/deletion for paid.
GET /reports?state=open|reviewing|actioned|dismissed|all&offset=0 -> {items:Report[],total,offset,limit}
Report={id,subject_id:string|null,subject_name:string|null,subject_kind,reason,details,state,created_at,subject_suspended:boolean,history:{action,note,created_at}[]}
POST /reports/{id}/actions {action:'review'|'dismiss'|'warn'|'suspend'|'reinstate',note:string (3-1000)}
GET /notifications?days=1|7|30|90 -> {days,notifications,push_devices,push_processed,emails_sent,emails_failed,emails_queued,emails_suppressed,welcome_completed,welcome_failed,jobs:Job[],templates:{name,subject,html}[]}  push_processed = processed attempts; welcome_* = River jobs, completed may include skipped.
POST /notifications/test {} sends one test inbox notice to current administrator with existing push/email preference routing.
POST /notifications/preview {audience:'all'|'active'|'premium'|'free',title:string (1-120),body:string (1-500)} -> {count:number,token:string} active=seen in 30 days.
POST /notifications/announce {audience,title,body,token,confirm:'SEND'} send via inbox & usual notification settings.
GET /health -> {database:boolean,worker:boolean|null,api:boolean|null,version:string,checked_at,queued_jobs,running_jobs,failed_jobs,jobs:Job[],last_activity_at:string|null,checks:{name:string,status:'healthy'|'unknown'|'degraded',detail:string}[]}
Job={id,kind,attempts,failed_at:string|null,retryable:boolean}
POST /jobs/{id}/retry {reason:string (3-500)}
```
