## v26.3.210 (2026-12-28)
 * Fix deadlock between ticket replies and ticket changes (#1515)

## v26.3.209 (2026-12-23)
 * Limit how long IVR callbacks wait for recordings to download
 * Keep IVR callback logs linked when providers disconnect
 * Retry template sync persistence once on PostgreSQL deadlock

## v26.3.208 (2026-12-21)
 * Store sessions suspended at a service request as suspended
 * Update to goflow v0.310.0 and load agents into org assets
 * Don't load agents whose LLM has been deleted

## v26.3.207 (2026-12-17)
 * Carry sprint state across async service requests
 * Report contacts whose changes rolled back as skipped, and as import errors
 * Return committed scenes from BulkCommit so callers only report on those
 * Fix scheduled broadcast audiences, broadcast creators, per-contact broadcast evaluation and past next fires
 * Fix last-seen campaign fires, flow start queuing, call status writes and bulk commit retries
 * Complete batch sets on failure, release locks after timeouts and retry every throttled call
 * Fix IVR resumes, Bandwidth parsing, Azure empty responses and Twilio received templates
 * Require a token for org metrics and fix client errors, Android sync failures and FCM token handling
 * Fail starts and broadcasts with a failed batch, and only treat answered Bandwidth transfers as answered
 * Don't report an unregistered FCM token as an error
 * Regenerate test database dump for AI agents
 * Update gocommon to v1.102.2 and phonenumbers to v2.1.2

## v26.3.206 (2026-12-17)
 * Limit the permissions of workflow tokens
 * Update to goflow v0.309.1 and gocommon v1.102.1
 * Update dependencies

## v26.3.205 (2026-12-17)
 * Send Android relayer syncs with a direct FCM v1 client and forget unregistered tokens
 * Retry transient FCM send failures and bound the size of logged error bodies
 * Keep the FCM error when clearing a token fails
 * Stop reading the handle_contact_event task type

## v26.3.204 (2026-12-16)
 * Queue the contact queue task as process_contact_queue
 * Pull CI images through mirror.gcr.io

## v26.3.203 (2026-12-16)
 * Accept process_contact_queue as a name for the contact queue task

## v26.3.202 (2026-12-16)
 * Make service requests asynchronously, for the request types and orgs configured
 * Keep background flows' requests inline, carry bulk-ness with requests, and queue them more robustly
 * Find the session a service response is for by its UUID

## v26.3.201 (2026-12-16)
 * Carry service responses on the task which drains a contact's queue, and park the queue while a session is suspended at a service request
 * Keep a service response when failing its session errors, retrying up to a limit
 * Count response tries before making them, and retry putting back parked tasks
 * Drain a contact's queue when their session is interrupted while suspended at a service request, returning the contacts as a set
 * Abandon a service request whose response hasn't arrived after an hour

## v26.3.200 (2026-12-15)
 * Truncate non-persistent broadcasts to 1000 contacts
 * Add a task which makes a session's service request and queues its response
 * Respond to a request which panics, and test responding after cancellation
 * Update to latest goflow

## v26.3.199 (2026-12-15)
 * Don't hang up ended calls when expiring voice sessions, and tolerate rejected hangups

## v26.3.198 (2026-12-15)
 * Add a contact task which continues a session with a service response
 * Fail a voice session given a response, and test sessions whose flow is gone
 * Update test database dump

## v26.3.197 (2026-12-15)
 * Store sessions suspended at service requests as active
 * Restore the stubbed respond with t.Cleanup in tests
 * Update test database dump

## v26.3.196 (2026-12-14)
 * Make service requests that sessions suspend at as tasks, within the same sprint
 * Respond with an error when a service response can't be read, and test requests across a resume
 * Regenerate test database dump without msgs_broadcast.is_active

## v26.3.195 (2026-12-14)
 * Stop writing is_active on broadcasts

## v26.3.194 (2026-12-14)
 * Make service requests for real sessions as tasks would, but within the sprint

## v26.3.193 (2026-12-14)
 * Update to goflow v0.306.1

## v26.3.192 (2026-12-14)
 * Set deleted_on on broadcasts deactivated when their one-off schedule fires

## v26.3.191 (2026-12-11)
 * Drop handling of the old form of daily msgsin flow tallies

## v26.3.190 (2026-12-10)
 * Only nudge a contact's queue once per drain

## v26.3.189 (2026-12-10)
 * Drain contact queues with gocommon's ContactsV1

## v26.3.188 (2026-12-10)
 * Add daily per-flow tallies of runs started and msgsin, using @ to separate the day
 * Rename UserRoleAgent to UserRoleOperator

## v26.3.187 (2026-12-10)
 * Use gocommon's FairV3 for task queues

## v26.3.186 (2026-12-10)
 * Update to goflow v0.306.0
 * Use a GitHub App token for CLA signatures

## v26.3.185 (2026-12-08)
 * Update to goflow v0.305.0 and reference the call on messages received during it
 * Update dependencies
 * Stop setting is_active in test data for triggers, campaign events and resthook subscribers and regenerate test dump

## v26.3.184 (2026-12-08)
 * Stop writing is_active on triggers, campaign events and resthook subscribers

## v26.3.183 (2026-12-07)
 * Read deleted_on for triggers, campaign events and resthook subscribers and write it on soft delete

## v26.3.182 (2026-12-07)
 * Make time span webhook config fields durations and reject bare durations without a unit
 * Remove unread webhook config fields

## v26.3.181 (2026-12-07)
 * Match IVR callbacks whose UUID isn't one of our calls by the provider's id
 * Remove mNotify IVR service
 * Let Code Review run on PRs opened by the Roost agents
 * Update test database dump for dropped is_active columns

## v26.3.180 (2026-12-04)
 * Stop writing is_active for channels, groups and flows

## v26.3.179 (2026-12-03)
 * Update to goflow v0.304.3

## v26.3.178 (2026-12-03)
 * Read deleted_on for channels, groups and flows and write it on Android channel release

## v26.3.177 (2026-12-03)
 * Cap flow starts from start_session actions at 100 contacts, keeping queries at 1
 * Update test database dump for native contact uuid column

## v26.3.176 (2026-12-03)
 * Add inbox_only option to msg/handle to handle messages without flows
 * Limit flow starts from start_session actions to a single contact

## v26.3.175 (2026-12-02)
 * Stop special-casing Android messages stored as sent or delivered before segments
 * Regenerate test database dump

## v26.3.174 (2026-12-02)
 * Stop writing contacts_contact.is_active

## v26.3.173 (2026-12-02)
 * Stop writing webhook call logs to Postgres and keep only the DynamoDB write
 * Drop flow lookup no longer needed by webhook called handler

## v26.3.172 (2026-12-02)
 * Accept mNotify callbacks as a POST with parameters in the body and tighten how they are read
 * Limit the size of IVR callback bodies
 * Tally campaign fires per day by point type

## v26.3.171 (2026-12-02)
 * Add mNotify IVR service
 * Match mNotify callback parameters ignoring case and underscores
 * Keep mNotify callback secrets out of request logs and don't restart calls on repeated callbacks
 * Request each mNotify call as its own batch
 * Flag unconfirmed mNotify provider assumptions and log skips as warnings
 * Read contact deleted_on instead of is_active

## v26.3.170 (2026-12-01)
 * Record sent and delivered reports from Android relayers on a message segment rather than the message
 * Clear a message's segments when it's resent and don't let reports take messages stored before segments backwards
 * Update test database dump and stop inserting is_active for knowledge tests

## v26.3.169 (2026-12-01)
 * Use deleted_on to load knowledge sources, articles and shortcuts
 * Update test database dump and stop inserting is_active for globals, labels, topics, LLMs, fields, campaigns and resthooks

## v26.3.168 (2026-12-01)
 * Use deleted_on to load globals, labels, topics, LLMs, fields, campaigns and resthooks
 * Test that deleted campaigns and fields aren't loaded with campaigns

## v26.3.167 (2026-11-30)
 * Also write webhook call logs to DynamoDB
 * Update test database dump

## v26.3.166 (2026-11-30)
 * Use deleted_on to tell whether a workspace is active
 * Record a relayer sync even when its request context has been canceled

## v26.3.165 (2026-11-26)
 * Return query errors from contact search for non-integer ids and unknown sorts
 * Update test database dump

## v26.3.164 (2026-11-25)
 * Write airtime transfer logs to DynamoDB instead of request_logs_httplog
 * Regenerate test database dump without api_apitoken.is_active
 * Regenerate test database dump without channels_syncevent

## v26.3.163 (2026-11-24)
 * Stop writing Android syncs as SyncEvent rows (#1424)
 * Interrupt IVR sessions when the contact hangs up mid-flow (#1426)

## v26.3.162 (2026-11-24)
 * Add templates services to sync channel templates from their providers

## v26.3.161 (2026-11-24)
 * Add each Android sync to its channel's sync history in DynamoDB, keyed under the channel's cha# partition

## v26.3.160 (2026-11-24)
 * Record each Android channel's latest sync in sync_state.android
 * Update test database dump to drop orgs_org.is_flagged

## v26.3.159 (2026-11-24)
 * Read org metrics from the readonly database
 * Update test database dump
 * Only sweep pending, failed and stuck knowledge sources

## v26.3.158 (2026-11-23)
 * Let channel interrupts say why the channel's messages are failed

## v26.3.157 (2026-11-23)
 * Stop running flows for suspended workspaces
 * Update phonenumbers to v2.1.0
 * Regenerate test database dump without orgs_org.is_flagged

## v26.3.156 (2026-11-23)
 * Use v7 UUIDs for flow starts

## v26.3.155 (2026-11-20)
 * Discard database connections that get read-only errors
 * Claim contact fires in a transaction before queuing their tasks
 * Run CI against PostgreSQL 18 and regenerate the test database dump with pg_dump 18

## v26.3.154 (2026-11-19)
 * Publish tickets_changed events to an org tickets socket channel from each ticket handler
 * Don't send flow emails or make outgoing calls for suspended workspaces

## v26.3.153 (2026-11-19)
 * Flush help site article tallies to knowledge_articletally

## v26.3.152 (2026-11-19)
 * Stop writing ticket daily counts

## v26.3.151 (2026-11-19)
 * Tally ticket openings by opened_on, assignments, replies and response times
 * Stop writing contacts_contact.current_flow_id

## v26.3.150 (2026-11-18)
 * Read contacts_contact.current_flow_uuid instead of current_flow_id and resolve current flow IDs for indexing with one batched query
 * Regenerate test dump without legacy org status columns

## v26.3.149 (2026-11-18)
 * Write contacts_contact.current_flow_uuid alongside current_flow_id
 * Regenerate test dump for new org status fields and constraint

## v26.3.148 (2026-11-18)
 * Tally the runs in each status of each flow

## v26.3.147 (2026-11-17)
 * Read org status instead of is_suspended
 * Update test database dump for latest schema

## v26.3.146 (2026-11-16)
 * Tally call minutes by org and channel
 * Lock the contact when handling IVR callbacks, loading it from the primary database
 * Mark calls failed when the contact lock can't be taken and don't lock for status updates

## v26.3.145 (2026-11-16)
 * Tally the runs at each flow node

## v26.3.144 (2026-11-13)
 * Tally calls by org, channel and direction

## v26.3.143 (2026-11-12)
 * Load channel TPS as stored instead of defaulting NULL to 10
 * Set tps when inserting test channels and regenerate test dump for non-null channel tps

## v26.3.142 (2026-11-12)
 * Expire new contact and flow daily tallies after 400 days
 * Split user-created contacts into ui and api in the daily new contact tally

## v26.3.141 (2026-11-12)
 * Add daily per-workspace tally of new contacts by how they were created, counting them even if the creating context is cancelled

## v26.3.140 (2026-11-12)
 * Add contact_created contact task to evaluate query groups for externally created contacts
 * Accept contact_created as an alias of new_contact in msg_received and event_received tasks

## v26.3.139 (2026-11-11)
 * Write per-channel message tallies as channel tallies

## v26.3.138 (2026-11-11)
 * Flush channel tallies to channels_channeltally
 * Update to gocommon v1.100.2
 * Regenerate test database dump

## v26.3.137 (2026-11-11)
 * Write flow segment tally scopes as base64url of the raw exit and node UUIDs
 * Stop writing segment counts to flow activity counts

## v26.3.136 (2026-11-10)
 * Tally messages which failed for having no destination
 * Stop inheriting the shared_email feature from the parent org
 * Update dependencies

## v26.3.135 (2026-11-10)
 * Only use the shared email configuration for workspaces with the shared_email feature

## v26.3.134 (2026-11-10)
 * Stop setting tps_cost on messages queued for courier

## v26.3.133 (2026-11-10)
 * Expire daily flow msgs in tallies after 365 days

## v26.3.132 (2026-11-10)
 * Tally incoming messages handled by flows, including IVR messages, to flows_flowtally

## v26.3.131 (2026-11-09)
 * Require owner prefixes on tally fields
 * Write flow segment tallies to flows_flowtally
 * Drop tallies for owner ids beyond int32 range
 * Regenerate test database dump

## v26.3.130 (2026-11-09)
 * Write O prefix on org in tally fields
 * Don't keep zero tallies and count expiries from the tally's day

## v26.3.129 (2026-11-09)
 * Accept O prefix on org in tally fields

## v26.3.128 (2026-11-06)
 * Stop writing tallies to orgs_tally
 * Report channel msg counts in org metrics as always 0

## v26.3.127 (2026-11-05)
 * Write tally batches to orgs_orgtally as well as orgs_tally

## v26.3.126 (2026-11-05)
 * Use gocommon's MsgsV2 queue to push and clear courier queues

## v26.3.125 (2026-11-04)
 * Queue messages to courier in its per-channel queue layout and add tests for pushes within one server second and for pushes and clears that leave a channel ready or waiting

## v26.3.124 (2026-11-04)
 * Use vkutil tallies with org fields built by models.TallyField and keep per-channel message tallies for 400 days and channel logs for 1 week
 * Stop the review workflow adding Claude Code attribution

## v26.3.123 (2026-11-04)
 * Flush tallies in batches across orgs and apply retention when writing them
 * Regenerate test database dump and give closed test tickets an outcome

## v26.3.122 (2026-11-03)
 * Move tallies instance onto the runtime
 * Give each tally writer its own retention
 * Update to gocommon v1.98.2

## v26.3.121 (2026-11-03)
 * Tally messages with a channel by channel, type, direction and day
 * Skip tallying when there's nothing to count
 * Update to gocommon v1.98.1

## v26.3.120 (2026-11-02)
 * Leave tallying of LLM usage to LLM services

## v26.3.119 (2026-11-02)
 * Use gocommon's tallies package with an orgs_tally store
 * Reject the reserved generation scope in TallyStore.Write
 * Tally LLM usage by the time of the call and keep daily tallies for 90 days

## v26.3.118 (2026-11-02)
 * Add Valkey-buffered tallies and count emails sent with the shared configuration

## v26.3.117 (2026-11-02)
 * Record outcome of closed tickets
 * Test that flow replies are queued with the contact's updated last seen on

## v26.3.116 (2026-10-30)
 * Stop writing tickets count to contact search docs and remove tickets from test contacts index mapping

## v26.3.115 (2026-10-29)
 * Update to goflow v0.303.3
 * Use ticket condition instead of deprecated tickets in ticket handler tests

## v26.3.114 (2026-10-29)
 * Remove ticket closed trigger dedupe for contacts with multiple open tickets
 * Stop writing contacts_contact.ticket_count when inserting contacts
 * Regenerate test database dump and keep test contacts to one open ticket each

## v26.3.113 (2026-10-29)
 * Update to goflow v0.303.2 and map pending tickets to the engine's pending status
 * Only exclude explicit contacts with open tickets

## v26.3.112 (2026-10-29)
 * Add --tickets flag to mrelastic index contacts to only re-index contacts with active tickets

## v26.3.111 (2026-10-29)
 * Write active ticket status to contact docs as ticket field
 * Reindex contacts when their tickets are opened, closed or reopened

## v26.3.110 (2026-10-28)
 * Load contacts' pending and open tickets with their real status
 * Update to goflow v0.303.1 and update other dependencies

## v26.3.109 (2026-10-27)
 * Exclude contacts with open tickets from non-background flow starts

## v26.3.108 (2026-10-22)
 * Classify with OpenAI's Decisions API for models which support it

## v26.3.107 (2026-10-22)
 * Remove polling auto-close of inactive tickets

## v26.3.106 (2026-10-22)
 * Close inactive tickets via per-ticket contact fires using each workspace's idle limit

## v26.3.105 (2026-10-22)
 * Add ticket_triggers org feature to let triggers fire for contacts with open tickets

## v26.3.104 (2026-10-21)
 * Default TicketMaxIdleDays to 30

## v26.3.103 (2026-10-21)
 * Fire closed ticket triggers only once per contact, running background flows only for automatic closes and excluding those closes from counting as activity
 * Ignore triggers for contacts with open tickets
 * Update to goflow v0.302.0
 * Let the clock be offset in a testing environment

## v26.3.102 (2026-10-21)
 * Record skipped campaign points in contact history and recent fires

## v26.3.101 (2026-10-20)
 * Bound the worker's queue operations with deadlines and update to vkutil v0.30.0 for pool timeouts
 * Strip /* */ author notes from articles before chunking them for the index

## v26.3.100 (2026-10-19)
 * Auto-close tickets that have been inactive for a configured number of days
 * Record ticket replies in the msg scene transaction, only for open tickets
 * Don't bump ticket last activity on topic changes or notes, and never let it move backwards when updating tickets
 * Don't report a request failing because its client went away as an error

## v26.3.99 (2026-10-15)
 * Extend task leases while workers are still running them, and shorten the lease duration to 5 minutes

## v26.3.98 (2026-10-15)
 * Extract the first complete JSON object from model output so braces in surrounding text don't break scored classification
 * Give scored classify room for a preamble and ask for no text besides the JSON

## v26.3.97 (2026-10-15)
 * Add cron to reconcile task queues' active counts with their leases, reporting slots released and claimed separately

## v26.3.96 (2026-10-14)
 * Skip prompt-based translation to unrecognized languages and special codes like und and zxx, and accept quoted or fenced <CANT>
 * Share code fence stripping across model output parsing and export it as StripFence for reuse by other services

## v26.3.95 (2026-10-14)
 * Update gocommon and OpenTelemetry SDK dependencies

## v26.3.94 (2026-10-14)
 * Set reasoning effort for every offered OpenAI model and classify by prompt when reasoning can't be turned off

## v26.3.93 (2026-10-13)
 * Turn off reasoning for known OpenAI reasoning models and error on empty truncated output
 * Stop sending temperature to OpenAI LLM services
 * Update to latest goflow

## v26.3.92 (2026-10-13)
 * Export runtime.NewServicesClient

## v26.3.91 (2026-10-13)
 * Accept typing publications from webchat visitors on their chat sockets
 * Mask expressions as placeholders when translating

## v26.3.90 (2026-10-12)
 * Name languages in translate prompts

## v26.3.89 (2026-10-05)
 * Stop referencing removed audit fields on contact imports and boundary aliases
 * Disable review progress tracking and bump the review model to Opus 5.5

## v26.3.88 (2026-10-01)
 * Support email field in contact creation and imports

## v26.3.87 (2026-09-30)
 * Update to goflow v0.297.1

## v26.3.86 (2026-09-30)
 * Update to goflow v0.297.0 and map classifier confidence onto levels

## v26.3.85 (2026-09-30)
 * Add support for contact email addresses, including the email modifier and contact_email_changed events (bump goflow to v0.296.1)
 * Include contact email in messages queued to courier

## v26.3.84 (2026-09-29)
 * Parse translate output wrapped in code fences

## v26.3.83 (2026-09-29)
 * Turn off thinking on Claude Sonnet 5.5 with between_tools

## v26.3.82 (2026-09-29)
 * Update to goflow v0.295.2 which adds the 14.6.0 flow migration
 * Update test database dump for new contact email fields
 * Lease popped tasks so slots held by dead workers are released
 * Vendor the fair queue implementation into utils/queues

## v26.3.81 (2026-09-29)
 * Update to goflow v0.295.1

## v26.3.80 (2026-09-28)
 * Drop support for legacy F LLM role code
 * Claim test valkey databases per test with assertvk.ClaimDB, coordinated across other projects' tests
 * Update test database dump for temba v26.3.114

## v26.3.79 (2026-09-28)
 * Update to goflow v0.295.0, noting the F role code will be replaced by GC
 * Remove the android-credentials-file setting

## v26.3.78 (2026-09-24)
 * Classify by prompt with stated probabilities and never error when no option fits
 * Allow FCM service account credentials to be given inline as JSON

## v26.3.77 (2026-09-24)
 * Add ai.ClassifyByPrompt for services without logprobs

## v26.3.76 (2026-09-23)
 * Update to goflow v0.294.1 and implement model classification
 * Lower embeddings request batch size to 8

## v26.3.75 (2026-09-23)
 * Add knowledge indexing and search for shortcuts and helpdesk articles
 * Allow knowledge searches to be limited to specific sources
 * Rename Knowledge to KnowledgeSource and knowledge_uuid to source_uuid

## v26.3.74 (2026-09-23)
 * Remove Google LLM service
 * Disable thinking for Anthropic models which think by default

## v26.3.73 (2026-09-23)
 * Give the LLM translate endpoint its own write deadline so slow models get more time

## v26.3.72 (2026-09-23)
 * Publish flow start progress to the flow's socket as batches complete, but only for starts users can see and only when someone is watching

## v26.3.71 (2026-09-17)
 * Parse phone URNs with the org's default country in the URNs endpoint and contact imports

## v26.3.70 (2026-09-17)
 * Add a shutdown watchdog that exits hard if graceful shutdown wedges
 * Give LLM translate calls a deadline below the server write timeout
 * Update test database dump for the rename of knowledge sources

## v26.3.69 (2026-09-15)
 * Write msg_uuid when adding labels to messages

## v26.3.68 (2026-09-15)
 * Add internal endpoint to add or remove a label on incoming messages

## v26.3.67 (2026-09-15)
 * Run tests against SeaweedFS instead of localstack

## v26.3.66 (2026-09-14)
 * Keep next_attempt set only whilst a message awaits a retry

## v26.3.65 (2026-09-14)
 * Select old Android messages to fail by folder rather than by status and visibility
 * Update to goflow v0.293.6

## v26.3.64 (2026-09-14)
 * Remove support for broadcasts to contacts at a flow node

## v26.3.63 (2026-09-14)
 * Stop writing archived visibility on messages and let the folder column be the only record of a message being archived
 * Don't move a deleted message between folders whatever its folder says

## v26.3.62 (2026-09-11)
 * Write each outgoing message status to the history table as its own immutable item
 * Record messages failed by channel removal or a failed resend in contact history
 * Delete a message's previous failed and errored history items when it's resent

## v26.3.61 (2026-09-11)
 * Move config loading into cmd.LoadConfig so apps built on top of mailroom can embed runtime.Config
 * Update to gocommon v1.95.1 and goflow v0.293.5

## v26.3.60 (2026-09-09)
 * Lower the default contact limit to 10 million
 * Update to gocommon v1.95.0 and goflow v0.293.4

## v26.3.59 (2026-09-09)
 * Add enforcement of per-workspace contact limit, falling back to a configured default when a workspace has no explicit limit
 * Make Android sync endpoint a no-op for channels without an FCM registration id
 * Update to goflow v0.293.3

## v26.3.58 (2026-09-08)
 * Load members of an org's admin groups as administrators of that org
 * Update from Go 1.26 to 1.27

## v26.3.57 (2026-09-04)
 * Read archived state of messages from folder rather than visibility

## v26.3.56 (2026-09-02)
 * Fail messages for a removed channel by folder so the query is served by the folder index
 * Update to gocommon v1.94.4

## v26.3.55 (2026-09-01)
 * Don't let message status updates clobber messages which have been deleted
 * Fix mrelastic flags never being seen because the config loader parses the command line first
 * Remove mrelastic's -start-uuid flag
 * Update dependencies
 * Remove internal Android endpoints that are no longer called

## v26.3.54 (2026-08-31)
 * Move relayer sync endpoint to web/public with the other internet-facing endpoints

## v26.3.53 (2026-08-27)
 * Add endpoint for Android relayer syncs
 * Add endpoint for applying message status changes reported by Android relayers
 * Move test phone numbers onto the range reserved for fiction
 * Update to goflow v0.293.1

## v26.3.52 (2026-08-26)
 * Add cron to fail old Android messages that are still waiting to be sent
 * Reduce Android give-up age from 7 days to 72 hours
 * Update to gocommon v1.94.2

## v26.3.51 (2026-08-26)
 * Add msg/archive and msg/restore endpoints

## v26.3.50 (2026-08-25)
 * Fix resent messages reporting pending status instead of queued
 * Write and maintain the denormalized folder column on messages

## v26.3.49 (2026-08-25)
 * Remove Sentry in favor of a panic handler hook and pluggable log handler

## v26.3.48 (2026-08-24)
 * Delete channel logs of deleted messages from DynamoDB
 * Restructure mrindex command into mrelastic and add contacts prune mode

## v26.3.47 (2026-08-19)
 * Add an index of in-flight batch task sets, readable via tasks.GetBatchTasks
 * Refresh batch tracker keys as batches complete so sets which outlive the tracker TTL aren't re-marked as started
 * Index contacts created from URN recipients even when excluded by not_seen_since
 * Fix indexing of contacts created by sending a broadcast to raw URNs
 * Index created contacts via a contact_created pseudo event to avoid duplicate ES writes
 * Index contacts created by an import which produce no change events

## v26.3.46 (2026-08-17)
 * Update to goflow v0.293.0 and block webhook calls to configured domains instead of allowing them with a warning
 * Allow orgs with the unrestricted_webhooks feature to call otherwise blocked domains
 * Rename WebhooksRestrictedDomains config to WebhooksBlockedDomains
 * Add uuid field to Trigger model

## v26.3.45 (2026-08-17)
 * Update to goflow v0.292.0 and compact sessions before persisting output
 * Add engine limit on runs per session and make engine limits non-configurable

## v26.3.44 (2026-08-13)
 * Don't attach calls to non-voice sessions started by incoming call triggers
 * Ignore calls attached to non-voice sessions when reading them

## v26.3.43 (2026-08-12)
 * Always construct LLM services with the runtime's services client
 * Download IVR media with the service's own HTTP client

## v26.3.42 (2026-08-12)
 * Use shared svclogs package and context-scoped HTTP tracing from gocommon

## v26.3.41 (2026-08-12)
 * Add embeddings service and text chunker for the knowledge base
 * Require an embeddings service to be configured
 * Move service lifecycle and task workers out of the root package
 * Fix flaky de-indexing test by waiting for asynchronous message deletion

## v26.3.40 (2026-08-11)
 * Use dynamodb-local instead of localstack for DynamoDB in tests
 * Update dependencies

## v26.3.39 (2026-08-05)
 * Re-index shell contact in Elastic after its URN is reassigned
 * Update to goflow v0.290.1
 * Run test packages in parallel, giving each test binary its own isolated valkey, elastic, dynamo and S3 state

## v26.3.38 (2026-08-05)
 * Remove support for opt-in/opt-out triggers, channel events, and opt-ins on broadcasts and messages
 * Update to goflow v0.290.0
 * Claim WhatsApp BSUID URNs from shell contacts when appending to another contact
 * Rework tests to use per-binary databases cloned from a template to prevent shared state issues

## v26.3.37 (2026-08-04)
 * Change WrapEventHandler to pass the wrapped handler as the final arg of the new handler

## v26.3.36 (2026-08-03)
 * Remove unused tracking of deprecated context usage and make warning event handling a noop

## v26.3.35 (2026-08-03)
 * Add runner.WrapEventHandler to allow extending of event handling

## v26.3.34 (2026-08-03)
 * Update to goflow v0.289.1
 * Add WebhooksRestrictedDomains config option for webhook domains that should generate warnings
 * Allow cmd entry points to take customized config defaults

## v26.3.33 (2026-08-03)
 * Fix import records being dropped when two records resolve to the same contact
 * Remove transitional batch tracker code no longer needed post deploy
 * Update test database dump for latest rapidpro schema
 * Update to phonenumbers v2.0.6

## v26.3.32 (2026-07-30)
 * Make batch trackers also count completions recorded under pre-rename keys
 * Update to goflow v0.288.3

## v26.3.31 (2026-07-30)
 * Rework batch trackers to use per-owner started and batches keys
 * Remove legacy batch completion mechanisms replaced by batch trackers
 * Add workspace realtime socket for asset name changes

## v26.3.30 (2026-07-30)
 * Use batch trackers to make completion decisions for starts, broadcasts, imports and group populations

## v26.3.29 (2026-07-29)
 * Update to goflow v0.288.2

## v26.3.28 (2026-07-29)
 * Add batch trackers which record batch task completion but aren't yet read

## v26.3.27 (2026-07-29)
 * Pass queued task IDs into task Perform methods and add owner UUIDs to batch tasks
 * Publish flow activity change notifications to per-flow sockets
 * Update to goflow v0.288.1
 * Update test database dump for latest rapidpro schema

## v26.3.26 (2026-07-28)
 * Update to goflow v0.287.0 and remove handling of removed optin_requested event type
 * Remove unreachable opt-in request handling from courier message creation
 * Update to vkutil v0.22.0 and gocommon v1.92.0 which now provides the fair queue as queues.FairV2
 * Update test database dump for latest rapidpro schema

## v26.3.25 (2026-07-27)
 * Update to goflow v0.286.1 and pass payload of incoming messages to the engine
 * Fix contact imports being marked complete even when batches failed
 * Improve logging of contact import batch failures
 * Report all modifier errors against contact import records

## v26.3.24 (2026-07-27)
 * Update to goflow v0.285.0 and gocommon v1.91.1
 * Update dependencies including golang-jwt/jwt v5 and openai-go v3
 * Use distinct log message for webhook request size limit errors

## v26.3.23 (2026-07-23)
 * Update to goflow v0.284.3
 * Report webhook size limit errors for operator visibility

## v26.3.22 (2026-07-22)
 * Remove unused PO translation import/export endpoints

## v26.3.21 (2026-07-22)
 * Update to goflow v0.284.1

## v26.3.20 (2026-07-22)
 * Update to goflow v0.284.0

## v26.3.19 (2026-07-21)
 * Update to goflow v0.283.4

## v26.3.18 (2026-07-21)
 * Update to goflow v0.283.3

## v26.3.17 (2026-07-21)
 * Update to goflow v0.283.1 and report expression:too_complex errors to Sentry
 * Update to gocommon v1.89.7
 * Publish ephemeral contact events to history sockets, incl new contact_flow_changed event
 * Guard against warning events without a step in handleWarning

## v26.3.16 (2026-07-16)
 * Accept typing_stopped publications on history sockets
 * Resolve typing indicator channel and URN server-side like reply routing, so clients only send the event type and msg external ID

## v26.3.15 (2026-07-16)
 * Add internal socket publish endpoint which authorizes agent typing publications as a centrifugo publish proxy and sends them to courier
 * Update to goflow v0.281.0 which adds routing fields to typing events
 * Update to gocommon v1.89.5

## v26.3.14 (2026-07-14)
 * Update to goflow v0.280.0
 * Use consistent naming for model vs engine contacts
 * Replace patrickmn/go-cache with gocommon's cache.Local for org assets
 * Stop building darwin release binaries

## v26.3.13 (2026-07-13)
 * Remove unused web endpoints

## v26.3.12 (2026-07-13)
 * Update to goflow v0.279.1
 * Update test database dump for latest rapidpro migrations
 * Resolve testsuite testdata paths relative to the testsuite package

## v26.3.11 (2026-07-09)
 * Update to goflow v0.278.4
 * Update to gocommon v1.89.4 which resolves AWS region for S3 URLs internally

## v26.3.10 (2026-07-07)
 * Fail fast when no AWS region is resolved and use it for S3 object URLs

## v26.3.9 (2026-07-07)
 * Update to gocommon v1.88.0 which reworks spools
 * Fail startup if postgres or valkey are unreachable
 * Also report tasks that reach 75% of their own timeout
 * Use fixed 120s threshold for reporting slow tasks

## v26.3.8 (2026-07-06)
 * Remove InstanceID config setting
 * Publish instance level metrics without a Host dimension
 * Remove app node registry
 * Remove allInstances option from crons

## v26.3.7 (2026-07-06)
 * Rename PublicAddress/PublicPort config to InternetAddress/InternetPort
 * Change default internal address to bind all interfaces
 * Update gocommon to v1.86.2

## v26.3.6 (2026-07-06)
 * Address notification sockets by user UUID when publishing external notifications
 * Update to goflow v0.278.1
 * Use gocommon centrifugo client so tests can use a mock instead of a real server

## v26.3.5 (2026-07-02)
 * Resolve single UUID contact queries from the database instead of Elastic

## v26.3.4 (2026-07-01)
 * Update dependencies
 * Add endpoint to publish externally-created notifications to realtime sockets
 * Resolve AWS credentials and region from standard AWS SDK chain

## v26.3.3 (2026-07-01)
 * Run a real Centrifugo in tests instead of mocking it
 * Publish notifications to realtime sockets

## v26.3.2 (2026-06-25)
 * Route per-ticket history events to ticket-scoped realtime channels
 * Remove subscribe/sub_refresh proxy endpoints, now only read subscription presence keys
 * Make centrifugo required, assuming credentials are always configured
 * Publish engine events to a contact's history channel when it has live subscribers

## v26.3.1 (2026-06-24)
 * Rename client-subscribable channel namespace from "chat" to "history"

## v26.3.0 (2026-06-22)
 * Default to empty public bind host
 * Add realtime subscribe/sub_refresh proxy endpoints

## v26.2.0 (2026-06-15)
 * Update dependencies including phonenumbers to v2.0.1

## v26.1.132 (2026-06-04)
 * Update to goflow v0.277.3 and gocommon v1.83.0 and rework HTTP clients

## v26.1.131 (2026-06-03)
 * Update goflow to v0.277.1

## v26.1.130 (2026-06-02)
 * Update phonenumbers to v1.8.0

## v26.1.129 (2026-06-01)
 * Add OrgID to LLM model

## v26.1.128 (2026-06-01)
 * Rename clogs package to svclogs

## v26.1.127 (2026-05-28)
 * Move airtime transfers to an async lifecycle driven by provider status callbacks
 * Record airtime status changes as event tags in contact history

## v26.1.126 (2026-05-27)
 * Set ExternalID on simulator airtime transfers
 * Update to goflow v0.276.1 which adds flow spec 14.4.1 to fix broken resthook actions

## v26.1.125 (2026-05-26)
 * Change default cloudwatch namespace to Mailroom
 * Update to goflow v0.275.0 and remove classifier support

## v26.1.124 (2026-05-25)
 * Update deps and fix disallowed network list

## v26.1.123 (2026-05-25)
 * Expand default DisallowedNetworks (full loopback, IPv4-mapped IPv6, ULA, CGNAT, and more)

## v26.1.122 (2026-05-20)
 * Trim webhook User-Agent to avoid leaking build details

## v26.1.121 (2026-05-20)
 * Route user-controlled webhook calls through optional outbound HTTP proxy
 * Drop /ping back-compat alias

## v26.1.120 (2026-05-19)
 * Serve health response at /, alias /ping for back-compat

## v26.1.119 (2026-05-19)
 * Drop deprecated temperature param from Anthropic LLM calls

## v26.1.118 (2026-05-18)
 * Expose internal /mi/* routes only on the internal listener

## v26.1.117 (2026-05-18)
 * Add /ping liveness endpoint on both listeners

## v26.1.116 (2026-05-18)
 * Rename Config.Address/Port to PublicAddress/PublicPort
 * Renumber listener ports: 80xx prod, 81xx tests
 * Expose internal endpoints on separate listener port

## v26.1.115 (2026-05-14)
 * Remove plaintext webhook logging

## v26.1.114 (2026-05-13)
 * Detach context when recording LLM call counts
 * Log warning when /mr/* request arrives over plaintext HTTP

## v26.1.113 (2026-05-13)
 * Rename Elastic config field to ElasticEndpoint

## v26.1.112 (2026-05-13)
 * Add MAILROOM_COURIER_ENDPOINT config for calls to courier

## v26.1.111 (2026-05-12)
 * Drop /mr/ backwards-compat mounts for internal endpoints

## v26.1.110 (2026-05-12)
 * Use new /ci/attachment/fetch courier endpoint instead of deprecated /c/_fetch-attachment
 * Use separate valkey DB for tests to avoid interference from local courier

## v26.1.109 (2026-05-04)
 * Allow disabling task processing per queue by setting workers to zero

## v26.1.108 (2026-05-04)
 * Record daily LLM call and token counts

## v26.1.107 (2026-04-30)
 * Record LLM input and output tokens separately

## v26.1.106 (2026-04-29)
 * Index urn_path on message documents

## v26.1.105 (2026-04-28)
 * Log raw LLM output when /llm/translate fails to parse it

## v26.1.104 (2026-04-28)
 * Reduce LLM max_output_tokens cap to 16000
 * Update go-elasticsearch to v9 and gocommon to v1.80.0

## v26.1.103 (2026-04-28)
 * Update goflow to v0.274.0 and rename LLM roles translation/flows to editing/engine

## v26.1.102 (2026-04-28)
 * Update dependencies

## v26.1.101 (2026-04-28)
 * Cap LLM max_output_tokens at 32000

## v26.1.100 (2026-04-27)
 * Use System field for Anthropic instructions, clean output once

## v26.1.99 (2026-04-27)
 * Reject /llm/translate requests with LLMs lacking the translation role
 * Update to goflow v0.273.10 and load LLM roles from database

## v26.1.98 (2026-04-24)
 * Load LLM max_output_tokens from db and use it for translate calls
 * Translate all items in a single LLM call

## v26.1.97 (2026-04-23)
 * Return 422 when LLM service call fails in translate endpoint

## v26.1.96 (2026-04-23)
 * Add case preservation and length limits to translate prompts
 * Bump gocommon to v1.79.0 and use writer for message deindexing
 * Batch translation in /llm/translate endpoint

## v26.1.95 (2026-04-22)
 * Remove pauses in Twilio IVR
 * Support templates on message-type campaign events

## v26.1.94 (2026-04-22)
 * Add short pause to initial inbound IVR TwiML response
 * Update test database

## v26.1.93 (2026-04-15)
 * Do no wait for messages ES deletion by contact synchronously

## v26.1.92 (2026-04-13)
 * Index newly created contacts in Elasticsearch (#1042)

## v26.1.91 (2026-04-08)
 * Update to latest goflow

## v26.1.90 (2026-04-08)
 * Fix TestEventReceived and TestMsgReceivedTask after goflow scheme check

## v26.1.89 (2026-04-08)
 * Update to latest goflow

## v26.1.88 (2026-04-07)
 * Update to latest goflow that fixes routes modifier in set mode

## v26.1.87 (2026-04-07)
 * Update dependencies

## v26.1.86 (2026-04-07)
 * Use goflow routes modifier to save channel affinity for new URNs on msg_received

## v26.1.85 (2026-04-06)
 * Add /v26 major version suffix to module path

## v26.1.84 (2026-04-06)
 * Add config to exclude specific orgs from latency metrics

## v26.1.83 (2026-04-02)
 * Update export test snapshots for changed contact UUIDs

## v26.1.82 (2026-04-02)
 * Add other_urns to courier send message payload

## v26.1.81 (2026-04-02)
 * Validate contact tasks after deserializing from Valkey
 * Add contact_changed task type for handling contact modifications from courier
 * Update to latest phonenumbers

## v26.1.80 (2026-04-01)
 * Read from Org.root_location instead of Org.country
 * De-index deleted messages from Elasticsearch
 * Use contact UUIDs instead of IDs in contact/export endpoint

## v26.1.79 (2026-03-31)
 * Use contact UUIDs instead of IDs in contact/reindex endpoint
 * Update gocommon and phonenumbers
 * Use UUID-based ES search for recipient resolution

## v26.1.78 (2026-03-31)
 * Change /contact/search to return contact_uuids instead of contact_ids
 * Simplify message indexing criteria to contact last_seen_on + text length

## v26.1.77 (2026-03-31)
 * Change /contact/search to use exclude_uuids instead of exclude_ids
 * Add new_urn append support to msg_received task
 * Bump valkey from 8.0 to 8.1 in CI

## v26.1.76 (2026-03-27)
 * Update to latest gocommon which adds bsuid URNs
 * Update deps including goflow that relaxes restrictions on flow types on enter flow actions
 * Add optional centrifugo support
 * Remove support for legacy rp-indexer contacts index

## v26.1.75 (2026-03-25)
 * Remove fuzziness on message searches
 * Update ordering for message search for contact-specific queries

## v26.1.74 (2026-03-24)
 * Use contact UUID as _id in new contacts ES index

## v26.1.73 (2026-03-24)
 * CI releasing tweaks

## v26.1.72 (2026-03-24)
 * Update goflow to v0.272.0 and use new es.Converter API
 * Update to go 1.26
 * Even more test cleanup

## v26.1.71 (2026-03-23)
 * Make tests always use v2 contacts index and remove rp-indexer dependency
 * Use config toggle to switch contact search between v1 and v2 index

## v26.1.70 (2026-03-19)
 * Move message indexing from OpenSearch to Elasticsearch

## v26.1.69 (2026-03-19)
 * Update goflow to v0.271.0 which adds flow spec 14.4.0
 * Internalize v1/v2 ES index comparison into search functions

## v26.1.68 (2026-03-18)
 * Add messages mode to mrindex command

## v26.1.67 (2026-03-18)
 * Reduce elastic writer batch size to 250
 * Tweak OS message index

## v26.1.66 (2026-03-18)
 * Switch contact indexing from OpenSearch to Elastic v2 index

## v26.1.65 (2026-03-12)
 * Change some contact index fields to be keyword
 * Deindex contacts from OpenSearch as well as Elastic

## v26.1.64 (2026-03-12)
 * Rename db_id to id to match ES index
 * Use database ID as _id in OpenSearch contacts index

## v26.1.63 (2026-03-12)
 * Use docvalue_fields instead of _source for OS contact search

## v26.1.62 (2026-03-12)
 * Use filter context instead of must in contact search queries

## v26.1.61 (2026-03-11)
 * Use background context for deferred PIT cleanup
 * Fix requeuing of failed contact tasks
 * Fix PIT leak on error and enforce limit in paginated contact search

## v26.1.60 (2026-03-11)
 * Add metrics reporting for contact search duration by backend (ES/OS)
 * Add config to control proportion of searches verified against OpenSearch
 * Run contact search against both ES and OpenSearch, log mismatches

## v26.1.59 (2026-03-10)
 * Update to latest goflow and gocommon

## v26.1.58 (2026-03-10)
 * Fix GetContactIDsPage passing NilContactID as NULL to SQL

## v26.1.57 (2026-03-10)
 * Fix goreleaser config

## v26.1.56 (2026-03-09)
 * Use contacts as name of index (can be alias for contacts-v1 in prod)
 * Add mrindex command to re-index all contacts
 * Rename legacy_id to db_id in OpenSearch contacts index
 * Add OpenSearch backend support for contact search queries

## v26.1.55 (2026-03-09)
 * Rename legacy_id in context index since it will always be needed for ref in queries

## v26.1.54 (2026-03-05)
 * Enable contact indexing to OpenSearch generally
 * Add contact reindex endpoint

## v26.1.53 (2026-03-04)
 * Add new Counter util for tracking progress of batch tasks
 * Rework populate_group task to use batch sub-tasks

## v26.1.52 (2026-03-03)
 * Flow spec v14.3.1

## v26.1.51 (2026-03-03)
 * Update to latest goflow

## v26.1.50 (2026-03-03)
 * Update to latest goflow
 * Convert query group population to use event pipeline
 * Start indexing contacts - skipping flow_history_ids for now
 * Make OpenSearch required in config

## v26.1.49 (2026-03-02)
 * Tweak format of response from system/latency

## v26.1.48 (2026-03-02)
 * Add system/latencies endpoint to expose this info to RapidPro
 * Start recording org specific ctask latencies to Valkey

## v26.1.47 (2026-02-27)
 * Improve experimental message search

## v26.1.46 (2026-02-26)
 * Add doc_values=false to messages index template
 * Add in_ticket boolean field to message docs

## v26.1.45 (2026-02-26)
 * Remove total from message search results

## v26.1.44 (2026-02-26)
 * Exclude IVR messages from OpenSearch indexing
 * Add optional contact_uuid filter to /msg/search endpoint
 * Index all messages that are not from flows or broadcasts
 * Deindex contact messages when deindexing a contact

## v26.1.43 (2026-02-25)
 * Rework OpenSearch experiment to work against a regular cluster

## v26.1.42 (2026-02-24)
 * Revert change to make OpenSearch required

## v26.1.41 (2026-02-24)
 * Make OpenSearch config required and report spool size to Cloudwatch

## v26.1.40 (2026-02-24)
 * Tweak OpenSearch env names and runtime struct

## v26.1.39 (2026-02-23)
 * Add messages search endpoint

## v26.1.38 (2026-02-23)
 * Make messages index name configurable
 * Update to latest gocommon

## v26.1.37 (2026-02-22)
 * Update to latest goflow

## v26.1.36 (2026-02-19)
 * Fix startup check for opensearch

## v26.1.35 (2026-02-19)
 * Create regular index for messages instead of template

## v26.1.34 (2026-02-18)
 * Start indexing messages associated with tickets to opensearch
 * Update dependencies

## v26.1.33 (2026-02-18)
 * Update to latest goflow that adds ticket_uuid to msg_received events
 * Add OpenSearch writer and spool to runtime

## v26.1.32 (2026-02-16)
 * OpenSearch config needs to be collection specific

## v26.1.31 (2026-02-16)
 * When campaign points are flow events, use smaller batches
 * Add optional OpenSearch client (not yet used)

## v26.1.30 (2026-02-16)
 * Don't create wait timeout fires if they'd occur after the wait expiration
 * Ensure that contacts are properly locked when for campaign events that use skip mode

## v26.1.29 (2026-02-12)
 * Tweaks to GetContactWaitingSession.. should log error if contact's current session no longer exists or is not waiting

## v26.1.28 (2026-02-11)
 * Get rid of ever using the read replica to load contacts for realtime tasks.
 * Simplify insertDatabaseSessions

## v26.1.27 (2026-02-11)
 * Simplify GetWaitingSessionForContact
 * Wait expiration and timeout events should noop if the contact's current session has already changed

## v26.1.26 (2026-02-10)
 * Completely remove old Msg.quick_replies field

## v26.1.25 (2026-02-10)
 * Fix handling of lock grabs that timeout
 * Set a redis key to track progress of flow interruption

## v26.1.24 (2026-02-09)
 * Update phonenumbers
 * Stop writing Msg.quick_replies to the DB

## v26.1.23 (2026-02-05)
 * Start reading from Msg.quickreplies when set

## v26.1.22 (2026-02-05)
 * Start writing Msg.quickreplies
 * Update URN affinity via scene and modifier
 * Update test database
 * Update goflow which tweaks truncation of quick replies

## v26.1.21 (2026-02-04)
 * Tweak updating of last seen to use value from event

## v26.1.20 (2026-02-03)
 * Update goflow which adds type field to QuickReply
 * Do last_seen_on update within the scene

## v26.1.19 (2026-02-03)
 * Do initialization of new contacts and unstopping of stopped contacts within the scene
 * Rely on UpdateContactModifiedOn hook to update modified_on instead of updating directly

## v26.1.18 (2026-01-29)
 * Replace final usage of ExitSessions

## v26.1.17 (2026-01-28)
 * interrupt_channel task should defer to interrupt_session_batch task for session interruption
 * Remove no longer used bulk_session_expire task

## v26.1.16 (2026-01-27)
 * Fix using InterruptSessionBatch to expire sessions

## v26.1.15 (2026-01-27)
 * Use interrupt session batch task for session expiration fires

## v26.1.14 (2026-01-27)
 * Use new interrupt_contacts task type for contact/interrupt endpoint
 * Make status required on InterruptSessionBatch task

## v26.1.13 (2026-01-27)
 * Add status to interrupt_session_batch tasks
 * Add new interrupt_contacts task to replace interrupt_sessions

## v26.1.12 (2026-01-27)
 * Use new interrupt_flow task for flow/interrupt endpoint

## v26.1.11 (2026-01-26)
 * Update deps including goflow
 * Rework session interruption
 * Remove deprecated fields from modify endpoint responses
 * Use panic instead of error for missing event handler
 * Return even non-persisted events from endpoints
 * Use runner.LockAndLoad for flow starts as well

## v26.1.10 (2026-01-22)
 * Contact modify endpoint should only return contacts in testing mode

## v26.1.9 (2026-01-22)
 * Add events to modify responses to match other endpoints
 * Interrupt endpoint should return history events
 * Rework locking for contact modification and interruption

## v26.1.8 (2026-01-19)
 * Rework interrput_channel task so interrupted contacts go thru proper event pipelines
 * Remove no longer used code for overriding flow definitions in simulations
 * Remove use of Msg.external_id

## v26.1.7 (2026-01-19)
 * Add via on ticket endpoints as well
 * Add via field to contact create and modify endpoints

## v26.1.6 (2026-01-15)
 * Never credit error events to users
 * Don't persist URN-taken error events that occur via imports
 * Record on events if they happened via import

## v26.1.5 (2026-01-15)
 * Persist URN taken error events
 * Update to latest goflow which improves more error events

## v26.1.4 (2026-01-14)
 * Update to latest goflow which improves failure events
 * Increase max steps per sprint to 250
 * Persist failure events from failed sessions

## v26.1.3 (2026-01-13)
 * Ignore created_on on event_received tasks and just use now

## v26.1.2 (2026-01-13)
 * Prevent URN stealing
 * Update to latest goflow
 * Revert to testing on PG15

## v26.1.1 (2026-01-08)
 * Add Msg.external_identifier field

## v26.1.0 (2026-01-06)
 * Add ordering by id to LoadContacts
 * Update test database
 * Remove support for sessions with output in S3
 * Test against Postgresql 17

## v26.0.0 (2026-01-05)
 * Update README

## v10.3.107 (2025-12-15)
 * Don't run release job in container

## v10.3.106 (2025-12-15)
 * Track deprecated context usage in Valkey hash
 * Add devcontainer configuration and switch to localstack for dev and CI
 * Remove ID from event_received tasks

## v10.3.105 (2025-12-03)
 * Only use UUID handling channel events

## v10.3.104 (2025-12-03)
 * Queue event received tasks with event UUID
 * Handle message labeling using UUID so ID can be removed from the handle task
 * Mark messages as handled using UUID instead of ID

## v10.3.103 (2025-12-02)
 * Include msg UUID in requests to courier to fetch attachments

## v10.3.102 (2025-12-01)
 * Fix crediting of users to events from modifiers

## v10.3.101 (2025-12-01)
 * Remove support for writing sessions to S3

## v10.3.100 (2025-12-01)
 * Update to latest goflow that simplifies locating events

## v10.3.99 (2025-11-27)
 * Update to latest goflow that changes how events marshal
 * Ticket endpoints should return events by contact

## v10.3.98 (2025-11-20)
 * Update deps
 * Remove deprecated fields from msg/send responses

## v10.3.97 (2025-11-18)
 * Return msg_created event from msg/send endpoint

## v10.3.96 (2025-11-17)
 * Update to latest gocommon that simplifies how we use DynamoDB

## v10.3.95 (2025-11-14)
 * Tweak format of message deletion tags

## v10.3.94 (2025-11-13)
 * Fix not sending URN auth tokens for messages with optins

## v10.3.93 (2025-11-12)
 * Reinstate writing message event deletion tags but also write msg_deleted events

## v10.3.92 (2025-11-11)
 * Disable writing delete tags for messages
 * Remove msg ID from courier payloads

## v10.3.91 (2025-11-05)
 * Queue messages to courier with new prev_attempts field
 * Update to latest goflow that changes URN creation

## v10.3.90 (2025-10-27)
 * Update other deps
 * Update to latest goflow that uses identity URNs for messages

## v10.3.89 (2025-10-21)
 * Tweak creation of outgoing messages to save URN on MsgOut
 * Update unsendable_reason constants
 * Remove fields from courier payload that are no longer used

## v10.3.88 (2025-10-14)
 * Update retries and resends to fetch contact info
 * Tweak courier payload adding contact UUID

## v10.3.87 (2025-10-13)
 * Fix fetching of open incidents

## v10.3.86 (2025-10-13)
 * Switch to vinovest/sqlx fork of jmoiron/sqlx
 * Add event "tags" to history table and save for message deletion

## v10.3.85 (2025-10-07)
 * Should unstop a contact on new conversation event

## v10.3.84 (2025-10-07)
 * Rework msg/resend endpoint to use UUIDs
 * Return uuid from msg/send endpoint

## v10.3.83 (2025-10-06)
 * Rework msg/handle endpoint to take UUIDs
 * Add msg/delete endpoint to delete messages

## v10.3.82 (2025-10-06)
 * Update how URNs are fetched and updated to avoid having to pass URN id around in query strings

## v10.3.81 (2025-10-03)
 * Bump to go 1.25
 * Update to latest goflow which tweaks airtime_transferred events
 * Tweak runner.BulkModify so we never create scenes without a DB contact
 * Simplify bulk updating of contact urns
 * Perform additional message sendability checks via engine callback

## v10.3.80 (2025-09-30)
 * Tweak msg loop detection to allow 20 repetitions
 * Update msg event when message is unsendable

## v10.3.79 (2025-09-29)
 * Persist all message events
 * Use event handling to send broadcast messages

## v10.3.78 (2025-09-25)
 * Handle chat message sending via msg_created event handling

## v10.3.77 (2025-09-25)
 * Start writing msg.ticket_uuid instead of ticket_id

## v10.3.76 (2025-09-25)
 * Don't save empty messages for IVR timeouts

## v10.3.75 (2025-09-24)
 * Start writing Broadcast.uuid

## v10.3.74 (2025-09-23)
 * Fix not creating IVR messages with their flow
 * msg_received events generated by IVR calls should be handled (fixes not setting last_seen_on)

## v10.3.73 (2025-09-23)
 * Stop writing legacy ticket events to database
 * Rewrite of a lot of tests to be snapshot based

## v10.3.72 (2025-09-18)
 * Use user refs for events credited to users

## v10.3.71 (2025-09-16)
 * Persist optin_requestesd events

## v10.3.70 (2025-09-15)
 * Save events with user UUID instead of id
 * Start persisting ticket events

## v10.3.69 (2025-09-12)
 * Update to latest goflow which removes ticket from ticket_closed events

## v10.3.68 (2025-09-12)
 * Rework close and reopen ticket endpoints to use modifiers
 * Reduce wait time for locks during flow starts to 1 minute

## v10.3.67 (2025-09-11)
 * Update to latest goflow which changes ticket modifiers to operate on a single ticket
 * Use modifier to close tickets
 * Use topic UUID in ticket/change_topic requests

## v10.3.66 (2025-09-10)
 * Change ticket/assign endpoint to ticket/change_assignee
 * Load tickets by their UUID instead of ID
 * Include tickets from bulk ticket operations on the contact

## v10.3.65 (2025-09-09)
 * Update to latest goflow and change how messages are associated with tickets
 * Limit crediting of modifier events to users based on types

## v10.3.64 (2025-09-09)
 * Tweak loading contacts to load all open tickets
 * Switch to ticket modifiers in goflow itself

## v10.3.63 (2025-09-08)
 * Update to latest goflow that deprecates contact.id

## v10.3.62 (2025-09-08)
 * Rework config loading so that parsing of derived values happens at load time

## v10.3.61 (2025-09-05)
 * Support contact queries by ref

## v10.3.60 (2025-09-03)
 * Introducing ticket modifiers

## v10.3.59 (2025-09-02)
 * Do ticket assignment, note adding and topic changing via event handling
 * Create legacy ticket opened events with engine event UUID

## v10.3.58 (2025-09-01)
 * Update ticket topics by event handling
 * Update to latest goflow that changes ticket triggers

## v10.3.57 (2025-08-28)
 * Persist contact_status_changed events
 * Use modifier to stop contacts when handling stop events

## v10.3.56 (2025-08-28)
 * Fix handling channel events that don't match triggers so that events are still persisted
 * Tweak handling of channel events so that all event types update last_seen_on

## v10.3.55 (2025-08-26)
 * Remove time gating on chat_started / call_missed events
 * Include channel on call_missed events

## v10.3.54 (2025-08-26)
 * Persist call_missed and chat_started events

## v10.3.53 (2025-08-26)
 * Update to latest goflow which adds new event types for channel "events"
 * Remove time gating of call/optin events and tweak eventDataGZThreshold

## v10.3.52 (2025-08-25)
 * Start persisting call and optin events

## v10.3.51 (2025-08-25)
 * Start writing TicketEvent.uuid

## v10.3.50 (2025-08-22)
 * Use CallCreated events when starting outgoing calls
 * Rework event received tasks to use new call trigger and include trigger event in scene
 * Use runner.Interrupt for IVR expirations as well

## v10.3.49 (2025-08-21)
 * Add runner.Interrupt and use anywhere we interrupt by contact

## v10.3.48 (2025-08-21)
 * Use run_ended events to interrupt runs
 * Remove time gating of persisting run_started / run_ended events

## v10.3.47 (2025-08-19)
 * Persisted run_started / run_ended events have no TTLs

## v10.3.46 (2025-08-19)
 * Always include event type in uncompressed Data attribute

## v10.3.45 (2025-08-19)
 * Persist run_started / run_ended events
 * Update to latest goflow that adds run_started and run_ended events

## v10.3.44 (2025-08-18)
 * Update to latest goflow that removes Run.events altogether

## v10.3.43 (2025-08-18)
 * Update to latest goflow that limits events on runs
 * Refactor models.Session so that it's independent of storage and use new envelope type for Postgres storage

## v10.3.42 (2025-08-14)
 * Clear session.output_url when storage mode changes to db

## v10.3.41 (2025-08-14)
 * Allow metrics reporting to be off, basic or advanced

## v10.3.40 (2025-08-13)
 * Stop writing Session.call_id completely
 * Stop including connection ID in IRV callback URLs

## v10.3.39 (2025-08-13)
 * Start using call UUID from IVR callback URLs instead of connection id

## v10.3.38 (2025-08-13)
 * Start including call UUID in IVR callbacks and remove urn since it's not used

## v10.3.37 (2025-08-13)
 * Start writing Session.call_uuid
 * Stop writing Session.current_flow_id

## v10.3.36 (2025-08-12)
 * Start reading from Session.current_flow_uuid instead of current_flow_id

## v10.3.35 (2025-08-12)
 * Start writing current_flow_uuid for sessions

## v10.3.34 (2025-08-12)
 * Use /mi/ prefix for internal endpoints with /mr/ maintained for now for backward compatibility
 * Stop writing session.contact_id

## v10.3.33 (2025-08-11)
 * Allow events to have per type TTLs for dynamo persistence
 * Persist airtime_transferred events

## v10.3.32 (2025-08-08)
 * Fix setting created by ID for flow start

## v10.3.31 (2025-08-07)
 * Use contact UUID rather than ID to check waiting session ownership
 * Add Session.contact_uuid and start writing

## v10.3.30 (2025-08-07)
 * Update deps including goflow which has fix for URNs modifier

## v10.3.29 (2025-08-05)
 * Add count of spooled items as metric
 * Start persisting some event types to DynamoDB

## v10.3.28 (2025-08-04)
 * Use DynamoDB writer to write IVR channel logs

## v10.3.27 (2025-08-04)
 * Explicity register web routes as internal vs public
 * Add Runtime.Writers and split mailroom waitgroup into workers and services
 * Make the percentage of workers available to each task owner configurable

## v10.3.26 (2025-08-02)
 * Maybe fix concurrency issue in flow loading

## v10.3.25 (2025-08-01)
 * Move /test_errors to /system/errors and fix not importing system/ endpoints

## v10.3.24 (2025-08-01)
 * Record clean shutdowns
 * Add endpoint to dump queue data

## v10.3.23 (2025-08-01)
 * Fix loading flows during simulation
 * Remove duplicate logging of long running tasks

## v10.3.22 (2025-07-31)
 * Update goflow
 * Even more logging of task workers

## v10.3.21 (2025-07-31)
 * Update to latest vkutil which adds task ids
 * Simplify use of runtime in tests

## v10.3.20 (2025-07-30)
 * Refactor Runtime so that clients are created in NewRuntime and only tested in Mailroom.Start
 * Update to latest gocommon dynamo package

## v10.3.19 (2025-07-30)
 * Update config vars for worker counts
 * Remove old handler queue and foreman

## v10.3.18 (2025-07-28)
 * Rename handler queue to realtime
 * Switch to new queue type for handler tasks

## v10.3.17 (2025-07-28)
 * Rework throttling of task owners to be more efficient
 * Switch to new queue type for throttled tasks

## v10.3.16 (2025-07-28)
 * Increase default batch workers to 8
 * Start queueing to new batch queue

## v10.3.15 (2025-07-24)
 * Remove contacts from invalid groups too
 * Add new group status to model groups with invalid queries

## v10.3.14 (2025-07-24)
 * Only use read replica for loading assets if no refresh requested

## v10.3.13 (2025-07-24)
 * Update goflow

## v10.3.12 (2025-07-24)
 * Update goflow

## v10.3.11 (2025-07-24)
 * Tweak error message

## v10.3.10 (2025-07-23)
 * Update to latest goflow

## v10.3.9 (2025-07-23)
 * Tweak import endpoint to work with imports with status=processing

## v10.3.8 (2025-07-23)
 * Add endpoint to start contact import
 * Simplify loading of contact imports and include batch ids

## v10.3.7 (2025-07-22)
 * Tweak contact/interrupt endpoint to support multiple contacts
 * Update phonenumbers library
 * Add endpoint to interrupt a flow

## v10.3.6 (2025-07-21)
 * Update deps
 * Add endpoint to interrupt a channel

## v10.3.5 (2025-07-17)
 * Add params field to flow start endpoint
 * Don't persist flow starts from flow actions to IVR flows

## v10.3.4 (2025-07-17)
 * Refresh groups on populate endpoint
 * Add endpoint to create flow start and rework flow start creation to save raw URNs

## v10.3.3 (2025-07-09)
 * Update to latest vkutil

## v10.3.2 (2025-07-09)
 * Add endpoint to populate dynamic group
 * Refactor queues so they're created with the config and passed via the runtime

## v10.3.1 (2025-07-08)
 * Update to latest vkutil and add fair queue implementation (not yet used)
 * Reduce size of flow start batches to 25
 * Record when any task takes 75% of its timeout

## v10.3.0 (2025-07-07)
 * Add context to all queue calls
 * Disable retrying of webhook calls

## v10.2.0 (2025-07-01)
 * Update dependencies

## v10.1.158 (2025-07-01)
 * Fix foreman still assigning jobs after workers have been stopped

## v10.1.157 (2025-06-30)
 * Update to latest goflow that adds UUIDs to events

## v10.1.156 (2025-06-30)
 * Add is_import field to inspect endpoint force assets refresh

## v10.1.155 (2025-06-27)
 * The great refactor of session starting and resuming completed

## v10.1.154 (2025-06-25)
 * Insert and interrupt sessions via hook

## v10.1.153 (2025-06-25)
 * Refactor runner.Scene to carry the DB contact
 * Refactor flow starting and resuming to take a scene
 * Update to latest goflow

## v10.1.152 (2025-06-24)
 * Update to latest goflow which converts resumes to use events

## v10.1.151 (2025-06-23)
 * Update to latest goflow that no longer persists contact, env or call on the session

## v10.1.150 (2025-06-23)
 * Return simulator contact separately

## v10.1.149 (2025-06-23)
 * Fix not actually writing IVR call UUIDs

## v10.1.148 (2025-06-23)
 * Revert "Fix race condition in worker shutdown to prevent 'send on closed channel' panic"

## v10.1.147 (2025-06-20)
 * Update deps (includes go-chi security fix)
 * Start writing ivr_call.uuid and passing that to engine
 * Remove old campaign task and endpoint

## v10.1.146 (2025-06-19)
 * Create bulk campaign trigger tasks with new field

## v10.1.145 (2025-06-19)
 * Rename campaign event to point
 * Update to latest goflow that changes campaign triggers
 * Campaigns are now flow engine assets
 * Only accept sprint contact changes if sprint didn't fail

## v10.1.144 (2025-06-18)
 * Update to latest goflow which changes ticket and optin triggers
 * Update deps

## v10.1.143 (2025-06-18)
 * Update to latest goflow which changes msg triggers and resumes to take events

## v10.1.142 (2025-06-17)
 * Tweak msg_received logging
 * Update names of valkey metrics

## v10.1.141 (2025-06-16)
 * Temporary logging

## v10.1.140 (2025-06-16)
 * Temporary logging

## v10.1.139 (2025-06-16)
 * Temporary logging changes

## v10.1.138 (2025-06-13)
 * Never use readonly DB connection for event_received or msg_received task handling

## v10.1.137 (2025-06-13)
 * Add metrics for handler tasks that fail to get contact lock and tasks that error

## v10.1.136 (2025-06-13)
 * Update name of valkey config var

## v10.1.135 (2025-06-12)
 * Switch to Valkey

## v10.1.134 (2025-06-10)
 * Rework how we do message retries
 * Update to latest redisx that requires passing of context

## v10.1.133 (2025-06-04)
 * Update gocommon
 * Fix prometheus endpoint to match channel count changes
 * Fix race condition in worker shutdown to prevent 'send on closed channel' panic

## v10.1.132 (2025-06-03)
 * Stop writing channel logs to database and add is_error data field
 * Rename testdata package to testdb

## v10.1.131 (2025-05-29)
 * Create and delete session contact fires via hook

## v10.1.130 (2025-05-28)
 * Write channel logs to new DynamoDB table

## v10.1.129 (2025-05-26)
 * Remove no longer used code for calls with starts

## v10.1.128 (2025-05-22)
 * Fix not loading trigger on calls being retried

## v10.1.127 (2025-05-22)
 * Rework campaign events for IVR flows to use calls with triggers rather than starts

## v10.1.126 (2025-05-22)
 * Create calls with triggers instead of start references in flow batch starts
 * Modify StartFlowBatch task to handle voice flows as well

## v10.1.125 (2025-05-22)
 * Support IVR retries for outgoing calls without starts

## v10.1.124 (2025-05-22)
 * Update call status to in progress via sprint_ended handler+hook

## v10.1.123 (2025-05-21)
 * Fix IVR incoming triggers
 * Update runner Start/Resume functions to return scenes and remove Session.sprint transient field

## v10.1.122 (2025-05-20)
 * Move flow stat saving out of session model functions and into runner hook
 * Add check that contacts in StartSessions are locked

## v10.1.121 (2025-05-20)
 * Use events to handle message that triggers voice flow

## v10.1.120 (2025-05-19)
 * Update to latest goflow

## v10.1.119 (2025-05-19)
 * Update to latest goflow

## v10.1.118 (2025-05-19)
 * Rework runner.Start* functions to not take contacrt specific args
 * Use Call.Trigger instead of Call.Start for calls triggered by incoming messages
 * Remove support for FB topics
 * Move things out of the start/resume tx that don't need to be there
 * Mark messages handled via event and hook

## v10.1.117 (2025-05-16)
 * Change MsgOut.session to be the flow session
 * Replace Session.timeout transient field

## v10.1.116 (2025-05-15)
 * Fix wait expirations in IVR flows
 * More refactoring away of transient properties on session and msg

## v10.1.115 (2025-05-14)
 * Update to latest goflow that changes user references to be by UUID
 * Add UUID field to User

## v10.1.114 (2025-05-13)
 * Fix not setting call_id on sessions
 * More refactoring of event processing code

## v10.1.113 (2025-05-09)
 * Refactoring of session vs scene with less transient fields on session

## v10.1.112 (2025-05-08)
 * Cleanup scene event hooks
 * Update to latest goflow which removes id from MsgIn

## v10.1.111 (2025-05-08)
 * Always attach contact modified on hook as pre-commit hook
 * Add ordering to scene hooks

## v10.1.110 (2025-05-07)
 * Convert HandleSceneEvents function into Scene.AddEvents method
 * Remove unused tx param from event handlers
 * For messages to URNs added during flow sprint, defer URN creation to hook
 * Don't use pointer for Msg.ContactURNID

## v10.1.109 (2025-05-07)
 * Fix returning LLM errors from translate endpoint

## v10.1.108 (2025-05-06)
 * Some refactoring of scene event handling code

## v10.1.107 (2025-05-06)
 * Use v7 UUIDs for more things: channel events, sessions, tickets, airtime transfers etc

## v10.1.106 (2025-05-05)
 * Update to latest goflow that switches to v7 UUIDs for runs and messages

## v10.1.105 (2025-05-05)
 * Fix Flow.Definition

## v10.1.104 (2025-05-05)
 * Update to latest goflow that relaxes version requirements on UUID fields
 * Improve reporting of errors from LLM services

## v10.1.103 (2025-04-30)
 * Fix gemini LLM service

## v10.1.102 (2025-04-30)
 * Update to latest goflow
 * Rework all LLM services to take http.Client as a parameter

## v10.1.101 (2025-04-29)
 * Update to latest goflow that adds flow spec 14.3
 * Use go-genai instead of generative-ai-go
 * Only allow getting org id for active orgs
 * Update to latest goflow (adds locals inspection) and gocommon (updated locale data)

## v10.1.100 (2025-04-25)
 * Update to latest goflow

## v10.1.99 (2025-04-23)
 * Update dependencies including goflow and phonenumbers

## v10.1.98 (2025-04-23)
 * Track tickets opened by topic

## v10.1.97 (2025-04-23)
 * Update goflow which augmentas 14.2 migration to fix invalid languages

## v10.1.96 (2025-04-22)
 * Read from Flow.ivr_retry instead of Flow.metadata

## v10.1.95 (2025-04-22)
 * Only record ticket response time at workspace level and against day ticket was opened

## v10.1.94 (2025-04-22)
 * Update to latest goflow that add counts to inspection
 * Update to latest goflow that adds 14.2 flow migration
 * Update to latest goflow that changes behavior of open_ticket actions

## v10.1.93 (2025-04-21)
 * Stop writing old ticket daily counts and timings

## v10.1.92 (2025-04-21)
 * Fix flakey test

## v10.1.91 (2025-04-21)
 * Fix flakey test

## v10.1.90 (2025-04-21)
 * Fix Whatsapp template variables with expressions when used from a broadcast

## v10.1.89 (2025-04-16)
 * Start recording ticket daily counts in new model

## v10.1.88 (2025-04-15)
 * Update to latest goflow that adds trimming of quick replies to the 14.1 migration

## v10.1.87 (2025-04-14)
 * Flow spec 14.1.0

## v10.1.86 (2025-04-14)
 * Update to latest goflow

## v10.1.85 (2025-04-11)
 * Update to latest goflow

## v10.1.84 (2025-04-10)
 * Move DTOne airtime service implementation into this repo
 * Update to latest goflow that removes all classification serivces besides wit
 * Update to latest goflow that changes webhook services

## v10.1.83 (2025-04-09)
 * Update deps including goflow

## v10.1.82 (2025-04-08)
 * Fix categorize LLM prompt

## v10.1.81 (2025-04-08)
 * Improvements to LLM tests command
 * Add support for Google GenAI as LLM service

## v10.1.80 (2025-04-08)
 * Read model from LLM.model instead of config and send model with metrics

## v10.1.79 (2025-04-08)
 * Record LLM calls by type in metrics
 * Rename config for BW voice application ID

## v10.1.78 (2025-04-08)
 * Update to latest goflow
 * Add DeepSeek as LLM type

## v10.1.77 (2025-04-07)
 * Tweak temperature on all LLM services to be non-zero
 * Tweak LLM prompts and add cmd line tool to test them against real LLMs

## v10.1.76 (2025-04-07)
 * Update to latest goflow that adds support for LLM actions

## v10.1.75 (2025-04-02)
 * Use channel config max_concurent_calls key

## v10.1.74 (2025-04-02)
 * Add Bandwidth as IVR service

## v10.1.73 (2025-04-01)
 * Add LLM service implementation for OpenAI+Azure

## v10.1.72 (2025-04-01)
 * Specify max_tokens for LLM translation requets
 * Stop writing http logs for all classifier requests
 * Reorganze LLM service code so all service specific stuff is in the service package

## v10.1.71 (2025-03-31)
 * Update to latest goflow
 * Use temperature zero for LLM calls

## v10.1.70 (2025-03-29)
 * Handle cases where LLM can't translate input
 * Update to latest goflow
 * Add special translation handling for und and mul source languages

## v10.1.69 (2025-03-27)
 * Add endpoint to translate using LLM
 * Implement LLMService for OpenAI and Anthropic
 * Update deps including goflow which adds LLMs

## v10.1.68 (2025-03-20)
 * Actually fix IVR

## v10.1.67 (2025-03-20)
 * Update incoming IVR call with session UUID

## v10.1.66 (2025-03-19)
 * Improve error messages when loading contact sessions

## v10.1.65 (2025-03-19)
 * Record count and avergage duration of webhook calls as metrics
 * Load waiting session by explicit UUID for timed events and IVR

## v10.1.64 (2025-03-18)
 * Use constant time check for shared secret with rapidpro

## v10.1.63 (2025-03-12)
 * Send message type campaign events as non-persistent broadcasts
 * Update to latest goflow

## v10.1.62 (2025-03-04)
 * Mark campaign events as READY when scheduling task completes
 * No-op campaign trigger tasks where fire version doesn't match current model

## v10.1.61 (2025-03-04)
 * Remove deletion of campaign event fires by event id only

## v10.1.60 (2025-03-04)
 * Create campaign event fires with fire version in scope

## v10.1.59 (2025-03-03)
 * Delete campaign fires with and without fire version when re-scheduling

## v10.1.58 (2025-02-28)
 * Add missing import in mailroom cmd for new web package

## v10.1.57 (2025-02-28)
 * Add endpoint to schedule fires for a new campaign event
 * Ensure that campaign event fires are inserted in batches
 * Add support for extra field on quick replies
 * Update all dependencies
 * Stop using flowsession.id completely

## v10.1.56 (2025-02-26)
 * Stop writing flowrun.session_id
 * Remove final code exiting sessions by id

## v10.1.55 (2025-02-26)
 * Reorganize cron tasks into a crons package

## v10.1.54 (2025-02-26)
 * Add random time component to session expiration fires
 * Start writing session expiration contact fires

## v10.1.53 (2025-02-25)
 * Add bulk_session_expire task type to handle session expiration (S) contact fires
 * Use more session UUID based exiting of sessions
 * Tweak event handlers to log session UUID instead of ID
 * Use Call.session_uuid to interrupt by channel

## v10.1.52 (2025-02-24)
 * Lookup system user by email instead of username

## v10.1.51 (2025-02-24)
 * Start writing Call.session_uuid

## v10.1.50 (2025-02-24)
 * Rework interrupting by channel as well
 * Replace last places that we fetch sessions by contact and status=W

## v10.1.49 (2025-02-21)
 * Reduce webhook service fetch limit to 256KiB
 * Switch how we interrupt by flow to use run.session_uuid instead of run.session_id
 * Queue messages to courier with rich quick replies

## v10.1.48 (2025-02-19)
 * Stop writing contactfire.extra so we can drop it
 * Remove old IVR hangup task
 * Clamp flow expires after values to 2 weeks instead of 30 days

## v10.1.47 (2025-02-19)
 * Hangup expired voice sessions via regular expire task

## v10.1.46 (2025-02-19)
 * Don't error when contact current session isn't right but instead log and ignore
 * Add channel is_enabled field and only load channels with that set to TRUE
 * Update to go 1.24

## v10.1.45 (2025-02-18)
 * Tweak handling of session.call_id
 * Add support to wait_expired ctask for voice sessions
 * Remove aliases for old task names

## v10.1.44 (2025-02-18)
 * Tweak task names used for wait expirations and timeouts

## v10.1.43 (2025-02-18)
 * Get waiting session from Contact.current_session_uuid

## v10.1.42 (2025-02-17)
 * Stop writing FlowSession.org

## v10.1.41 (2025-02-17)
 * Stop reading FlowSession.org

## v10.1.40 (2025-02-17)
 * Use system user for created contacts that don't have an explicit user

## v10.1.39 (2025-02-14)
 * Update to latest goflow that marshals quick replies as objects
 * Start writing channel event UUID
 * Add delete_contact channel event and handle as noop for now

## v10.1.38 (2025-02-13)
 * Update to latest goflow which uses structs for quick replies

## v10.1.37 (2025-02-13)
 * Start updating current_session_uuid on contacts

## v10.1.36 (2025-02-13)
 * Add quick replies to msg send endpoint

## v10.1.35 (2025-02-12)
 * Remove workaround for loading users

## v10.1.34 (2025-02-11)
 * Allow reading of users from auth_user or users_user temporarily

## v10.1.33 (2025-02-10)
 * Store last 10 contacts triggered by a campaign event in redis
 * Remove support for triggering campaigns from old event fires

## v10.1.32 (2025-02-06)
 * Start inserting new fires for campaign events

## v10.1.31 (2025-02-06)
 * Implement triggering of campaign events from new contact fires model
 * Remove legacy ctask names

## v10.1.30 (2025-02-05)
 * Report handler task metrics with type as dimension

## v10.1.29 (2025-02-05)
 * New ctask names with support for legacy ones
 * Remove optional cron to retry pending messages

## v10.1.28 (2025-02-05)
 * Stop writing from session.responded and session.modified_on

## v10.1.27 (2025-02-04)
 * Stop reading from session.responded and session.modified_on

## v10.1.26 (2025-02-04)
 * Stop clearing session.timeout_on and wait_expires_on
 * Remove no longer needed fields from task payloads

## v10.1.25 (2025-02-04)
 * Use sprint UUID to validate session timed events instead of session id/modified_on

## v10.1.24 (2025-02-04)
 * Only delete session fires for contacts which have waiting sessions

## v10.1.23 (2025-02-04)
 * Start writing session UUID on flow runs
 * Remove no longer used crons for session waits
 * Start including session and sprint UUIDs on timed task payloads

## v10.1.22 (2025-02-03)
 * Delete session wait contact fires before inserting new ones for new sessions

## v10.1.21 (2025-01-29)
 * Add new session fields to message payloads queued to courier

## v10.1.20 (2025-01-29)
 * Start writing ContactFire.session_uuid and ContactFire.sprint_uuid
 * Attempt number 5 to fix session modified on checking
 * Start writing FlowSession.last_sprint_uuid

## v10.1.19 (2025-01-29)
 * Fix (third time!) how session modified_on is checked for session wait expirations and timeouts

## v10.1.18 (2025-01-29)
 * Add more debug level logging

## v10.1.17 (2025-01-28)
 * Fix (again) how session modified_on is checked for session wait expirations and timeouts

## v10.1.16 (2025-01-28)
 * Fix contact fires being created before sessions have ids
 * Run contact fire cron every 30 secs

## v10.1.15 (2025-01-28)
 * Fix how session modified_on is checked for session wait expirations and timeouts

## v10.1.14 (2025-01-28)
 * Use new contact fire system to set session wait expirations/timeouts

## v10.1.13 (2025-01-27)
 * Stop writing session.wait_resume_on_expire and let engine figure it out

## v10.1.12 (2025-01-27)
 * Stop writing session.wait_started_on

## v10.1.11 (2025-01-27)
 * Update to latest goflow which has some changes to wait expirations
 * Fix sentry initialization
 * Add support for IVR session expires to new contact fire cron

## v10.1.10 (2025-01-24)
 * Merge the crons for expiring message and voice sessions

## v10.1.9 (2025-01-23)
 * Queue courier messages with session_modified_on

## v10.1.8 (2025-01-23)
 * Implement new cron to turn contact fires into bulk tasks for session expirations and timeouts

## v10.1.7 (2025-01-22)
 * Add new tasks for bulk session expires and timeouts

## v10.1.6 (2025-01-21)
 * Simplify timeout handling to match expiration handling

## v10.1.5 (2025-01-21)
 * Handle non-resumable expirations in the contact handler task to ensure correct locking

## v10.1.4 (2025-01-20)
 * Use session.modified_on to determine if a timed task is still valid

## v10.1.3 (2025-01-20)
 * Assume session.modified_on non-null and include on timed tasks

## v10.1.2 (2025-01-20)
 * Start writing FlowSession.modified_on
 * Test without postgis

## v10.1.1 (2025-01-09)
 * Remove viewer users
 * Remove force option from ticket clsoe endpoint which was only used for ext services
 * Add support for new category count model

## v10.1.0 (2025-01-08)
 * Update to latest goflow
 * Add support for yearly schedules

## v10.0.0 (2025-01-07)
 * Update README.md

## v9.3.72 (2025-01-06)
 * Update deps including goflow and phonenumbers

## v9.3.71 (2024-12-18)
 * Fix integer rounding in duration metrics

## v9.3.70 (2024-12-18)
 * Fix initializing stats collector

## v9.3.69 (2024-12-18)
 * Use same approach to metrics as courier - record events in stats, convert to metrics and send every minute

## v9.3.68 (2024-12-16)
 * Fix cloudwatch service stopping before tasks are stopped

## v9.3.67 (2024-12-16)
 * Update to latest gocommon and goflow
 * Tweak metrics cron so that instead of sleeping there is an offset added to the next time

## v9.3.66 (2024-12-13)
 * Convert all remaining metrics to cloudwatch

## v9.3.65 (2024-12-13)
 * Add cloudwatch and start sending cron times there

## v9.3.64 (2024-12-12)
 * Update to latest goflow

## v9.3.63 (2024-12-11)
 * Update to latest goflow

## v9.3.62 (2024-12-11)
 * Update to latest goflow

## v9.3.61 (2024-12-11)
 * Read outbox size check from new msg folder counts

## v9.3.60 (2024-12-10)
 * Stop writing flowrun.path

## v9.3.59 (2024-12-09)
 * Always migrate to latest patch version of flow spec

## v9.3.58 (2024-12-09)
 * Update goflow which has new 13.6.1 flow migration

## v9.3.57 (2024-12-09)
 * Update deps including goflow

## v9.3.56 (2024-12-05)
 * Update to latest goflow

## v9.3.55 (2024-12-04)
 * Start writing new flow run path fields (path_nodes and path_times)

## v9.3.54 (2024-12-03)
 * Update to latest goflow that adds flow spec 13.6

## v9.3.53 (2024-12-02)
 * Update to latest goflow

## v9.3.52 (2024-11-29)
 * Update to latest gocommon that fixes country parsing from phone numbers

## v9.3.51 (2024-11-27)
 * Start recording flow segment counts in flow activity table

## v9.3.50 (2024-11-20)
 * Simplify FlowRun struct
 * Only set start_id on first run of a session

## v9.3.49 (2024-11-20)
 * Update deps
 * Add task to handle throttled expirations

## v9.3.48 (2024-11-19)
 * Add new task to handle bulk session timeouts
 * Create absraction for fair queues

## v9.3.47 (2024-11-13)
 * Update to match goflow changes to airtime transfers

## v9.3.46 (2024-11-05)
 * More logging for invalid locales
 * Update deps

## v9.3.45 (2024-10-16)
 * Fix metrics endpoint to strip \ from group names
 * Read user team from orgmembership instead of usersettings

## v9.3.44 (2024-10-07)
 * Replace status groups with status condition when searching in Elastic
 * Don't include db-trigger maintained status groups in engine assets or contact groups

## v9.3.43 (2024-10-01)
 * Include flow UUID when logging URN stealing

## v9.3.42 (2024-10-01)
 * Update deps including goflow to get group search fix

## v9.3.41 (2024-09-30)
 * Log instances of flows stealing URNs
 * Call sentry directly from panic recovery

## v9.3.40 (2024-09-30)
 * Include stack explicitly in panic recovery log

## v9.3.39 (2024-09-30)
 * Change test_errors endpoint to POST

## v9.3.38 (2024-09-30)
 * Make panic recovery code consistent
 * Add endpoint for testing error handling and sentry integration

## v9.3.37 (2024-09-26)
 * Remove check in deindex contact for contact being inactive.. so that it can be run before deletion actually occurs

## v9.3.36 (2024-09-26)
 * Add endpoint to de-index specific contacts

## v9.3.35 (2024-09-26)
 * Add web endpoint to queue org for de-indexing

## v9.3.34 (2024-09-25)
 * Re-introduce queued status for broadcasts and flow starts

## v9.3.33 (2024-09-24)
 * Re-evaluate dynamic groups of contacts who have had URNs stolen from them
 * Remove unused broadcast task fields

## v9.3.32 (2024-09-23)
 * Fix broadcast endpoint creating broadcasts with empty status

## v9.3.31 (2024-09-23)
 * Mark broadcasts as started once recipients are known and update contact_count
 * Fix loading broadcasts from batch tasks

## v9.3.30 (2024-09-23)
 * Use broadcast field on batch tasks

## v9.3.29 (2024-09-22)
 * Fix trigger_session actions with IVR flows

## v9.3.28 (2024-09-20)
 * Add more info to error log when writing ivr channel log fails

## v9.3.27 (2024-09-20)
 * Add .broadcast field to broadcast batch tasks

## v9.3.26 (2024-09-20)
 * Add warning for non-persistent broadcasts to more than 100 contacts

## v9.3.25 (2024-09-19)
 * Stop creating starts in the database for trigger_session flow actions
 * Use status=(C)OMPLETE for sent broadcasts instead of (S)ENT

## v9.3.24 (2024-09-19)
 * Rework broadcasts to follow more similar pattern as starts
 * Add support for non-persisted starts

## v9.3.23 (2024-09-18)
 * Rework flow start batch processing so that we check the start status in case it's interrupted

## v9.3.22 (2024-09-18)
 * Change channel log TTL to be 1 week
 * Stop writing channel logs to S3

## v9.3.21 (2024-09-17)
 * Update deps including goflow

## v9.3.20 (2024-09-16)
 * Tweak error messages and add temp workaround for invalid msg locales

## v9.3.19 (2024-09-16)
 * Rework clogs util package based on latest gocommon
 * Fix error handling on contact batch import

## v9.3.18 (2024-09-16)
 * Rework clogs package to provide get/put DynamoDB operations

## v9.3.17 (2024-09-13)
 * Move core channel log stuff into clogs utility package we could potentially share with courier
 * Start writing channel logs to DynamoDB
 * Fix go version in DockerFile

## v9.3.16 (2024-09-12)
 * Remove old task queues

## v9.3.15 (2024-09-12)
 * Add new prefixed queues for batch and handler whilst retaining previous ones
 * Remove starts queue that was replaced by tasks:throttled

## v9.3.14 (2024-09-12)
 * Throttle broadcasts by outbox size too

## v9.3.13 (2024-09-11)
 * Fix throttle queue task
 * Update to go 1.23

## v9.3.12 (2024-09-10)
 * Add dedicated starts queue and a cron to throttle it based on outbox counts

## v9.3.11 (2024-08-22)
 * Always strip / from session object keys

## v9.3.10 (2024-08-22)
 * Tweak error message when loading session from S3

## v9.3.9 (2024-08-22)
 * Add test of dynamodb reachability to mailroom startup

## v9.3.8 (2024-08-22)
 * Add Dynamo client to runtime

## v9.3.7 (2024-08-22)
 * Delete unused test-smtp command
 * Update to aws-sdk-go-v2

## v9.3.6 (2024-08-21)
 * Update to latest goflow (with phone parsing workaround)

## v9.3.5 (2024-08-19)
 * Fix ticket modifier test

## v9.3.4 (2024-08-19)
 * Update to latest goflow

## v9.3.3 (2024-08-08)
 * Don't try to load ticket body when loading tickets with a contact
 * Authenticate metrics endpoint using org.prometheus_token instead of an API token

## v9.3.2 (2024-08-08)
 * Update test database
 * Replace ticket bodies with notes on the open event

## v9.3.1 (2024-08-02)
 * Update to latest goflow/gocommon

## v9.3.0 (2024-07-29)
 * Add S3 to runtime, replace storages
 * Use minio for local dev and tests

## v9.2.2 (2024-07-23)
 * Simplify config param name to configure FCM relayer syncing
 * Fix search endpoint docs

## v9.2.1 (2024-07-18)
 * Fix ignoring limit on contact search endpoint and improve tests

## v9.2.0 (2024-07-17)
 * Update README

## v9.1.87 (2024-07-16)
 * Update goflow which adds validation of attachments in flow definitions

## v9.1.86 (2024-07-16)
 * Update goflow

## v9.1.85 (2024-07-16)
 * Fix sending broadcast with template

## v9.1.84 (2024-07-16)
 * Remove special error case for broadcast with no recipients since this is no longer a thing we can resolve at request time

## v9.1.83 (2024-07-15)
 * Fix creating broadcasts to a flow node so that we don't save all contact ids onto the broadcast

## v9.1.82 (2024-07-15)
 * Refresh fields when running schedule campaign events task

## v9.1.81 (2024-07-15)
 * Update deps

## v9.1.80 (2024-07-15)
 * Use new boolean fields on template translations

## v9.1.79 (2024-07-12)
 * Add FCM token IDs verification
 * Add android sync endpoint

## v9.1.78 (2024-07-10)
 * Stop reading from TemplateTranslation.is_active which we're going to drop

## v9.1.77 (2024-07-05)
 * Start populating Msg.is_android for new messages

## v9.1.76 (2024-07-04)
 * Add support for templates on broadcasts

## v9.1.75 (2024-07-03)
 * Update to latest goflow which removes namespace from assets.TemplateTranslation
 * Remove deprecated Broadcast.template_state

## v9.1.74 (2024-07-03)
 * Deprecate broadcast.template_state and add broadcast.expressions

## v9.1.73 (2024-07-03)
 * Update goflow which changes how broadcast translations are selected
 * Add cron to trigger sync for old seen android channels
 * Simplify getting single channel by ID

## v9.1.72 (2024-07-02)
 * Fix creating broadcast to node with more than 65K contacts

## v9.1.71 (2024-07-02)
 * Update deps
 * Add initial support for templates on broadcasts
 * Replace JSONMap with JSONB generic type

## v9.1.70 (2024-06-25)
 * Add support for exclusions on broadcasts

## v9.1.69 (2024-06-20)
 * Add support for creating broadcasts with schedules

## v9.1.68 (2024-06-19)
 * Return no recipients case as 422 status with error code
 * Add node UUID param to msg/broadcast endpoint

## v9.1.67 (2024-06-19)
 * Update FCM client

## v9.1.66 (2024-06-17)
 * Switch to official Elastic v8 client library

## v9.1.65 (2024-06-14)
 * Fix clearing wait timeouts

## v9.1.64 (2024-06-14)
 * Update goflow

## v9.1.63 (2024-06-12)
 * Update goflow
 * Rename config setting InstanceName to InstanceID

## v9.1.62 (2024-06-12)
 * Update airtime to save transfer UUIDs and transaction ID as external_id

## v9.1.61 (2024-06-11)
 * Update goflow

## v9.1.60 (2024-06-10)
 * Update to latest goflow

## v9.1.59 (2024-06-06)
 * Add endpoint to validate and resolve URNs

## v9.1.58 (2024-06-06)
 * Update goflow

## v9.1.57 (2024-06-05)
 * Update goflow

## v9.1.56 (2024-06-04)
 * Replace usage of deprecated elastic scroll API
 * Run tests on port 8091 to avoid conflicts with local dev server

## v9.1.55 (2024-05-27)
 * Android endpoint should return 422 for invalid phone number

## v9.1.54 (2024-05-24)
 * Actually update goflow

## v9.1.53 (2024-05-24)
 * Update deps including goflow

## v9.1.52 (2024-05-22)
 * Rework handling of urn, flow and query errors so they all get returned as 422s from web endpoints
 * Use std library errors
 * Remove unused contact/bulk_create endpoint

## v9.1.51 (2024-05-20)
 * Update to latest goflow and rework calling ES

## v9.1.50 (2024-05-17)
 * Update to latest goflow that fixes multi-version flow migrations

## v9.1.49 (2024-05-16)
 * Update to latest goflow

## v9.1.48 (2024-05-16)
 * Use is_proxy column on contact fields instead of is_system

## v9.1.47 (2024-05-15)
 * Update to latest goflow which normalizes search props with type prefixes
 * Remove no longer used params on parse_query endpoint

## v9.1.46 (2024-05-15)
 * Update to latest goflow

## v9.1.45 (2024-05-09)
 * Update goflow and gocommon

## v9.1.44 (2024-05-09)
 * Update to latest goflow

## v9.1.43 (2024-05-09)
 * Update gocommon
 * Remove support for urn field on android endpoints

## v9.1.42 (2024-05-08)
 * Support either urn or phone on android endpoints

## v9.1.41 (2024-05-08)
 * Update to latest goflow

## v9.1.40 (2024-05-01)
 * Update to latest goflow with flow spec 13.5

## v9.1.39 (2024-04-24)
 * Add contact/export endpoint so RP deosn't have to talk to elastic directly

## v9.1.38 (2024-04-18)
 * Update to latest goflow that removes params from templating

## v9.1.37 (2024-04-17)
 * Stop writing templating into msg.metadata

## v9.1.36 (2024-04-16)
 * Write templating to new msg.templating field
 * Update to latest goflow

## v9.1.35 (2024-04-15)
 * Add support for variables on templates as separate list
 * Update to latest indexer (used for testing)
 * Update test database

## v9.1.34 (2024-04-08)
 * Revert changes to make Msg.created_on be db time because for contact history ordering we need it be event time

## v9.1.33 (2024-04-08)
 * Make Msg.created_on always be db insertion time and stop writing queued_on which isn't meaningful
 * Resolve external ID for template translations

## v9.1.32 (2024-04-03)
 * Update channel event status when handling
 * Remove no longer used contact/resolve endpoint

## v9.1.31 (2024-04-02)
 * Fix import

## v9.1.30 (2024-04-01)
 * Add endpoints to support Android relayer syncing
 * Add endpoint to retry handling of an incoming message

## v9.1.29 (2024-04-01)
 * Consolidate code in handler tasks for loading the contact
 * Drop support for handler tasks using event_type as task type

## v9.1.28 (2024-03-28)
 * Merge stop_contact event handling into channel_event handler

## v9.1.27 (2024-03-28)
 * Consolidate channel event tasks into one task type
 * Rework batch tasks to take org assets and specify what asset refresh they need for that

## v9.1.26 (2024-03-26)
 * Rework handler tasks

## v9.1.25 (2024-03-21)
 * Update to latest goflow

## v9.1.24 (2024-03-20)
 * Update to latest goflow

## v9.1.23 (2024-03-20)
 * Read template components from components list field

## v9.1.22 (2024-03-19)
 * Read template translation components from temporary comps_as_dict field

## v9.1.21 (2024-03-18)
 * Fix getting group count for export preview

## v9.1.20 (2024-03-15)
 * Update to latest goflow
 * Fix printing queue names in logs

## v9.1.19 (2024-03-14)
 * Update to latest goflow
 * Refactor queues

## v9.1.18 (2024-03-13)
 * Update to latest redisx
 * Refactor queue package and move from core to utils

## v9.1.17 (2024-03-07)
 * Add export preview endpoint

## v9.1.16 (2024-03-05)
 * Tweak logging of warning events
 * Update to latest goflow and flow spec 13.4

## v9.1.15 (2024-03-05)
 * Update to latest goflow that lets us hide deprecated values from context explorer

## v9.1.14 (2024-03-04)
 * Update goflow

## v9.1.13 (2024-03-04)
 * Update to latest goflow which adds spec version 13.3

## v9.1.12 (2024-03-04)
 * Update to chi v5 and go 1.22

## v9.1.11 (2024-02-27)
 * Update to latest goflow
 * Fix template loading SQL

## v9.1.10 (2024-02-23)
 * Update deps
 * Cleanup leftover surveyor code

## v9.1.9 (2024-02-22)
 * Limit warning events that we log to sentry

## v9.1.8 (2024-02-20)
 * Fix use of context with engine service factory methods
 * Add handler for warning events that logs to sentry

## v9.1.7 (2024-02-12)
 * Use template translations components field

## v9.1.6 (2024-02-06)
 * Email service construction should back down to parent org SMTP settings

## v9.1.5 (2024-02-06)
 * Read SMTP settings from org.flow_smtp instead of org.config

## v9.1.4 (2024-02-05)
 * Remove unused config setting and update some deps
 * Update to latest goflow

## v9.1.3 (2024-01-25)
 * Revert previous change to include user name and email in messages queued to courier
 * Update to latest goflow and start loading template translation params

## v9.1.2 (2024-01-23)
 * Queue messages to courier with user email and name instead of just id
 * Update to latest goflow

## v9.1.1 (2024-01-16)
 * Fix queueing templating with no params
 * Update to latest ezconf which includes support for slog.Level fields

## v9.1.0 (2024-01-16)
 * Convert templating variables to body component params
 * Use redisx.NewPool
 * Update to latest gocommon

## v9.0.1 (2024-01-05)
 * Fix interrupting with background flows

## v9.0.0 (2024-01-05)
 * Update test database

## v8.3.55 (2024-01-02)
 * Fix last seen on for channel events
 * Remove ticketers

## v8.3.54 (2023-12-12)
 * Update deps

## v8.3.53 (2023-12-08)
 * Fix recording cron times

## v8.3.52 (2023-12-06)
 * Don't include templating variables if empty

## v8.3.51 (2023-12-05)
 * Save msg templating metdata with original template language

## v8.3.50 (2023-12-05)
 * Always use created_on rather than occured_on when updating last_seen on based on a channel event

## v8.3.49 (2023-12-04)
 * Change ChannelEvent.created_on to be db time
 * Refactor cron jobs to use an interface

## v8.3.48 (2023-11-28)
 * Use TemplateTranslation.locale instead of language and country
 * Simplify loading of templates
 * Update to latest goflow/gocommon/phonenumbers

## v8.3.47 (2023-11-20)
 * Update deps
 * Write cron results to redis

## v8.3.46 (2023-11-13)
 * Update to latest goflow
 * Remove no longer used endpoint alias

## v8.3.45 (2023-11-13)
 * Rework cron functions to return results and do consistent logging
 * Add URNs to broadcast endpoint

## v8.3.44 (2023-11-10)
 * Rename preview_start to start_preview for consistency

## v8.3.43 (2023-11-10)
 * Rename preview_broadcast to broadcast_preview
 * Add web endpoint to create and send a broadcast

## v8.3.42 (2023-11-10)
 * Tweak logging in schedules cron
 * Support is_paused on schedules

## v8.3.41 (2023-11-08)
 * Stop reading from Schedule.is_active which is no longer used

## v8.3.40 (2023-11-07)
 * Add medium field to notifications and start writing
 * Update test database

## v8.3.39 (2023-11-07)
 * Actually delete schedule objects instead of soft deletes

## v8.3.38 (2023-11-06)
 * Deactivate schedules along with their broadcast/trigger if they have no more firing to do

## v8.3.37 (2023-11-03)
 * Rework schedule firing so that we load the trigger

## v8.3.36 (2023-11-02)
 * Rework flow start tasks to not require flow_type

## v8.3.35 (2023-11-01)
 * Remove logrus usage and hook sentry to slog
 * Update to latest gocommon

## v8.3.34 (2023-10-27)
 * Update to latest goflow
 * Replace more logrus use by slog

## v8.3.33 (2023-10-13)
 * Read from Trigger.keywords instead of keyword
 * Update deps
 * Replace more logrus use with slog

## v8.3.32 (2023-10-10)
 * Update to latest goflow
 * Fix filtering by trigger optional channel
 * Use more slog, replacing logrus

## v8.3.31 (2023-10-05)
 * Update test database

## v8.3.30 (2023-10-04)
 * Add optin to channelevent

## v8.3.29 (2023-10-02)
 * Fix loading of scheduled broadcast with optin

## v8.3.28 (2023-10-02)
 * Ensure child broadcasts are saved with parent's optin

## v8.3.27 (2023-10-02)
 * Update to latest goflow
 * Fix scheduled broadcasts and optins

## v8.3.26 (2023-09-27)
 * Simplify where we load a single contact and ignore events rather than error where contact no longer exists

## v8.3.25 (2023-09-27)
 * Update to latest goflow
 * Simplify queuing of optin requests to courier

## v8.3.24 (2023-09-26)
 * Update to latest goflow

## v8.3.23 (2023-09-25)
 * Fix loading of channel features and queuing of optin messages
 * Use optin msg type
 * Update to latest goflow
 * Simplify loading org assets of different types
 * Replace more logrus with slog
 * Use optin on broadcast to set urn_auth when queueing to courier

## v8.3.22 (2023-09-22)
 * Switch to go 1.21 and start switching to slog

## v8.3.21 (2023-09-21)
 * Switch to using optin ids instead of UUIDs
 * Update to latest goflow
 * Handle optin_requested events

## v8.3.20 (2023-09-19)
 * Add NOOP handler for optin_created events and queue messages to courier with type
 * Cleanup functions use to load org assets
 * Tweak waiting for locks for contacts
 * Create optin flow triggers for optin channel events
 * Implement loading optin assets

## v8.3.19 (2023-09-14)
 * Fix stop contact task name

## v8.3.18 (2023-09-14)
 * Add support for optin/optout triggers and channel events

## v8.3.17 (2023-09-12)
 * Fix not supporting channel events with extra with non-string values
 * Update test database based on https://github.com/nyaruka/rapidpro/pull/4819

## v8.3.16 (2023-09-12)
 * Stop reading ContactURN.auth and remove from model

## v8.3.15 (2023-09-11)
 * Start reading and writing ContactURN.auth_tokens

## v8.3.14 (2023-09-11)
 * Remove support for delegate channels

## v8.3.13 (2023-09-11)
 * Just noop if trying to sync an Android channel that doesn't have an FM ID

## v8.3.12 (2023-09-11)
 * Remove encoding URN priority in URN strings as it's not used
 * Remove having auth as a URN param
 * Rework message sending so that URNs are loaded before queueing
 * Update to latest null library and use Map[string] for channel events extra

## v8.3.11 (2023-09-05)
 * Update to latest goflow

## v8.3.10 (2023-09-04)
 * Update Twilio's list of supported language codes for IVR and do a better job of picking one
 * Update to latest goflow
 * More simplification of db/tx params

## v8.3.9 (2023-08-30)
 * Make it easier to create messages in tests
 * Add contact task to delete a message

## v8.3.8 (2023-08-29)
 * Use less sqlx and tidy up use of interfaces where functions can take a DB or Tx

## v8.3.7 (2023-08-23)
 * Use input_collation when matching msg triggers

## v8.3.6 (2023-08-23)
 * Use input_collation set on org

## v8.3.5 (2023-08-21)
 * Use low priority tasks for batches of big blasts

## v8.3.4 (2023-08-21)
 * Update to latest goflow that replaces input_cleaners with input_collation
 * Test on Postgres 15

## v8.3.3 (2023-08-17)
 * Read input cleaners from org
 * Update to latest goflow which changes some stuff about environments

## v8.3.2 (2023-08-11)
 * Update to latest goflow

## v8.3.1 (2023-08-10)
 * Always use main db to load contacts for msg events from new contacts

## v8.3.0 (2023-08-09)
 * Update to latest goflow
 * Update to go 1.20

## v8.2.0 (2023-07-31)
 * Add dockerfile for dev

## v8.1.66 (2023-07-20)
 * Update deps including gocommon which changes requirement for storage paths to start with slash

## v8.1.65 (2023-07-18)
 * Limit how old surveyor submissions can be

## v8.1.64 (2023-07-10)
 * Update goflow

## v8.1.63 (2023-07-03)
 * Support requesting recordings for Twilio with basic auth

## v8.1.62 (2023-06-29)
 * Fix session storage path generation

## v8.1.61 (2023-06-28)
 * Write channel logs with channels/ key prefex

## v8.1.60 (2023-06-28)
 * Tweak channel log creation to prevent nil slices

## v8.1.59 (2023-06-28)
 * Update README

## v8.1.58 (2023-06-28)
 * Rename sessions bucket config setting for clarity and remove unused sessions prefix setting
 * Write attached call logs only to S3

## v8.1.57 (2023-06-20)
 * Fix redaction of twiml IVR channel logs

## v8.1.56 (2023-06-08)
 * Support importing of contacts with non-active statuses
 * Use the user that created an import when applying its modifiers

## v8.1.55 (2023-06-05)
 * Stop writing ChannelLog.call
 * Stop returning sample contacts on preview endpoints which now only need to return total count

## v8.1.54 (2023-05-25)
 * Add endpoint to generate broadcast preview

## v8.1.53 (2023-05-25)
 * Rework firing campaign events so that skipping happens outside of runner

## v8.1.52 (2023-05-24)
 * Update to latest goflow

## v8.1.51 (2023-05-24)
 * Remove applying started-previously exclusion in runner now that it's applied at batch creation stage
 * Refresh elastic indexes after changes in tests instead of waiting for a second
 * Optimize case when recipients is only specific contacts and no exclusions
 * Rework ResolveRecipients to use elastic

## v8.1.50 (2023-05-23)
 * Remove support for passing URNs to flow/preview_start as that's not a thing we do
 * Make the name of the ES index for contacts configurable

## v8.1.49 (2023-05-18)
 * Remove support for ticket assignment with a note
 * Add contact/bulk_create endpoint

## v8.1.48 (2023-05-15)
 * Fix loading of scheduled triggers
 * Update test database

## v8.1.47 (2023-05-11)
 * Still queue a courier message even if fetching the flow fails
 * Stop writing old FlowStart fields

## v8.1.46 (2023-05-10)
 * Update to latest null library
 * Read from new flow start fields

## v8.1.45 (2023-05-09)
 * Always write new FlowStart fields
 * Flow start batches should read from exclusions and remove legacy fields

## v8.1.44 (2023-05-08)
 * Start writing exclusions blob on start batch tasks

## v8.1.43 (2023-05-08)
 * Add contact locking to ticket/reopen endpoint

## v8.1.42 (2023-05-03)
 * Update to latest goflow which fixes parsing locations with non-ASCII chars

## v8.1.41 (2023-05-01)
 * Add contact locking to modify endpoint

## v8.1.40 (2023-05-01)
 * Add context paramter to LockContacts so it can error if context is done

## v8.1.39 (2023-04-27)
 * Refactor how we lock and unlock contacts

## v8.1.38 (2023-04-27)
 * Handled incoming messages should be associated with any open ticket
 * Only load the last opened open ticket for a contact

## v8.1.37 (2023-04-20)
 * Add contact/inspect endpoint to return all URNs with channel if there is one

## v8.1.36 (2023-04-19)
 * Fix not queuing chat messages as high priority and add contact_last_seen_on
 * Use services for github actions

## v8.1.35 (2023-04-18)
 * Fix goreleaser changelog generation and use latest action

## v8.1.34 (2023-04-17)
 * Add ticket_id to msg and use to set origin on messages queued to courier
 * Remove fields from courier payload that it doesn't use

## v8.1.33 (2023-04-13)
 * Use envelope struct for marshalling courier messages and remove unused fields

## v8.1.32 (2023-04-03)
 * Fix not logging bodies of incoming IVR requests

## v8.1.31 (2023-03-16)
 * Remove no longer used exit type constants
 * Remove support for broadcasts with an associated ticket

## v8.1.30 (2023-03-14)
 * Bump courier http client timeout
 * Use Org.config and Channel.config as JSONB columns
 * Fix YYYY-MM-DD date formats

## v8.1.29 (2023-03-13)
 * Don't set msg_type when handling messages as courier is already setting it

## v8.1.28 (2023-03-08)
 * Remove msg_type values INBOX and FLOW
 * Re-organize web endpoints so each endpoint is in its own file

## v8.1.27 (2023-03-06)
 * Add Msg.created_by and populate for chat and broadcast messages

## v8.1.26 (2023-02-27)
 * Update goflow
 * Improve detection of repeated outgoing messages

## v8.1.25 (2023-02-22)
 * Support Msg.status = I for outgoing messages that should be retried

## v8.1.24 (2023-02-22)
 * Update to latest goflow

## v8.1.23 (2023-02-20)
 * Use msg_type = T|V for outgoing messages

## v8.1.22 (2023-02-16)
 * Use generics to remove repeated code in server endpoints

## v8.1.21 (2023-02-15)
 * Cleanup server and http wrappers

## v8.1.20 (2023-02-15)
 * Add endpoint to send a single message
 * Cleanup broadcasts and starts
 * Update test database

## v8.1.19 (2023-02-13)
 * Stop writing Broadcast.send_all

## v8.1.18 (2023-02-13)
 * Update to latest goflow
 * Support contact query based broadcasts by consolidating broadcast and flow start task code
 * Remove support for sending broadcasts to specific URNs

## v8.1.17 (2023-02-09)
 * Update how we create messages from broadcasts and resolve translations

## v8.1.16 (2023-02-07)
 * Update to latest goflow

## v8.1.15 (2023-02-07)
 * Refactor so that web doesn't import testsuite
 * Test queuing and popping of start flow tasks
 * Convert FlowStart to basic struct for simpler marshalling etc

## v8.1.14 (2023-02-06)
 * Simplify FlowStartBatch

## v8.1.13 (2023-02-06)
 * Fix unmarshalling start tasks

## v8.1.12 (2023-02-06)
 * Refactor tasks

## v8.1.11 (2023-02-02)
 * Stop writing quick replies to metadata and fix not writing them to the db

## v8.1.10 (2023-02-02)
 * Fix test

## v8.1.9 (2023-02-02)
 * Update to latest goflow which updates ANTLR
 * Ensure quick replies are included with retries and resends

## v8.1.8 (2023-02-02)
 * Start writing Msg.quick_replies as well as writing them to Msg.metadata

## v8.1.7 (2023-02-01)
 * Don't send machine_detection param to Nexmo if empty

## v8.1.6 (2023-02-01)
 * Update to nyaruka/null v2 and validator v10

## v8.1.5 (2023-01-31)
 * Rework more task types to use tasks package
 * Stop adding language and country to msg.metadata.templating

## v8.1.4 (2023-01-26)
 * Start writing msgs_msg.locale

## v8.1.3 (2023-01-24)
 * Update test database
 * Stop writing msgs_broadcast.text

## v8.1.2 (2023-01-24)
 * Stop reading from Broadcast.text

## v8.1.1 (2023-01-19)
 * Write new translations JSONB column when saving child broadcasts
 * Remove support for legacy expressions in broadcasts

## v8.1.0 (2023-01-18)
 * Update to latest goflow which moves to flow spec version 13.2
 * Tweak fetching contacts eligible for a new campaign event

## v8.0.0 (2023-01-09)
 * Update test database to latest schema

## v7.5.36 (2023-01-02)
 * Update to latest goflow which adds locale field to MsgOut
 * Improve error reporting when courier call fails

## v7.5.35 (2022-12-05)
 * Retry messages which fail to queue to courier

## v7.5.34 (2022-11-30)
 * Update deps including new goflow which adds legacy_vars issues
 * Fix test and cleanup msg status constants
 * Add basic auth for Elastic

## v7.5.33 (2022-11-16)
 * Test with only redis 6.2
 * Don't filter labels by label_type which is being removed

## v7.5.32 (2022-11-14)
 * Send msg id to fetch-attachments endpoint and clean up flows.MsgID vs models.MsgID
 * Revert "Remove rocketchat as ticketer"
 * Don't include unavailable attachments in flows but do save them

## v7.5.31 (2022-11-07)
 * Set server idle timeout to 90 seconds
 * Test against redis 6.2 and postgres 14

## v7.5.30 (2022-11-03)
 * Add workaround to contact resolve endpoint to deal with invalid phone numbers

## v7.5.29 (2022-10-31)
 * Update to latest gocommon and goflow
 * Remove rocketchat as ticketer

## v7.5.28 (2022-10-27)
 * Update deps

## v7.5.27 (2022-10-24)
 * Remove legacy functionality to look for missed call trigger if there's no incoming call trigger

## v7.5.26 (2022-10-21)
 * Update to latest goflow

## v7.5.25 (2022-10-21)
 * Update to latest goflow

## v7.5.24 (2022-10-21)
 * Update to latest goflow
 * Remove some leftover references to topups

## v7.5.23 (2022-10-20)
 * Remove topups

## v7.5.22 (2022-10-18)
 * Set is_active=TRUE on new broadcasts

## v7.5.21 (2022-10-17)
 * Update to latest goflow

## v7.5.20 (2022-10-17)
 * Remove unused created_on field from msg events
 * Rename media config vars
 * Update to latest gocommon

## v7.5.19 (2022-10-12)
 * Add channel removed failed reason for msgs
 * Call courier endpoint to fetch attachments if they're raw URLs

## v7.5.18 (2022-10-11)
 * Move interrupt_channel task into tasks/interrupts
 * Tweak msg retries to ignore deleted channels
 * Remove no longer used channels option from interrupt_sessions task

## v7.5.17 (2022-10-11)
 * Update to latest goflow
 * Add interrupt channel task

## v7.5.16 (2022-09-30)
 * If starting a message flow from an ivr trigger, send reject response

## v7.5.15 (2022-09-30)
 * Update to latest goflow which changes expirations for dial waits
 * Add support for time limits on dial waits
 * Rework message events to use channel UUID and include channel type
 * Simplify getting active call count
 * Allow incoming call triggers to take message flows

## v7.5.14 (2022-09-22)
 * Switch to new ivr_call table

## v7.5.13 (2022-09-19)
 * Update test database
 * Rename channelconnection to call
 * Don't read or write connection_type
 * Attach channel logs to channel connections

## v7.5.12 (2022-09-14)
 * Add redaction to IVR channel logging

## v7.5.11 (2022-09-12)
 * Use MsgOut.UnsendableReason instead of checking contact status
 * Restructure channel logs like how they are in courier
 * Update to latest goflow and gocommon

## v7.5.10 (2022-09-07)
 * Bump default steps per sprint limit to 200
 * Use go 1.19

## v7.5.9 (2022-09-05)
 * Add channel log UUID field
 * Add codecov token to ci.yml

## v7.5.8 (2022-08-26)
 * Update to latest goflow and gocommon

## v7.5.7 (2022-08-22)
 * Update to latest gocommon

## v7.5.6 (2022-08-22)
 * Update to latest gocommon and goflow
 * Save IVR channel logs in new format
 * Upgrade dependencies

## v7.5.5 (2022-08-09)
 * Update to latest goflow and gocommon
 * Add support for AWS Cred Chains

## v7.5.4 (2022-07-25)
 * Add test utility to make it easier to test with imported flows
 * Failed sessions should be saved with ended_on set

## v7.5.3 (2022-07-25)
 * Add endpoint to do synchronous interrupt of a single contact

## v7.5.2 (2022-07-21)
 * Update to latest goflow
 * Set opened_by_id on the open ticket event as well as the ticket itself

## v7.5.1 (2022-07-21)
 * Add Ticket.opened_by and opened_in and set when opening tickets

## v7.5.0 (2022-07-20)
 * Update to latest goflow with support for ticket modifier
 * Update to latest goflow which removes sessions from engine services

## v7.4.1 (2022-07-09)
 * Update to latest goflow

## v7.4.0 (2022-07-08)
 * Update README

## v7.3.20 (2022-06-30)
 * Use proper query construction for preview_start endpoint and return search errors for invalid user queries

## v7.3.19 (2022-06-29)
 * Update dependencies
 * Log version at startup

## v7.3.18 (2022-06-16)
 * Use new orgmembership table to load users
 * Update to latest goflow

## v7.3.17 (2022-06-14)
 * Update to latest goflow and simplify code for exiting session runs
 * Add support for excluding contacts already in a flow in start_session actions
 * Don't blow up in msg_created handler if flow has been deleted
 * Use analytics package from gocommon instead of librato directly

## v7.3.16 (2022-05-26)
 * Update to latest goflow

## v7.3.15 (2022-05-18)
 * Simplify BroadcastBatch
 * Record first-reply timings for tickets
 * Add arm64 as a build target

## v7.3.14 (2022-05-11)
 * Update to latest goflow which fixes contact query bug

## v7.3.13 (2022-05-10)
 * Update to latest goflow which fixes contact query simplification
 * Record ticket daily counts when opening, assigning and replying to tickets
 * Update to latest gocommon, phonenumbers, jsonparser

## v7.3.12 (2022-04-28)
 * Update to go 1.18 and use some generics

## v7.3.11 (2022-04-27)
 * Rework flow/preview_start endpoint to take a number of days since last seen on
 * Update to latest goflow that has fix for whatsapp template selection

## v7.3.10 (2022-04-25)
 * Changes to preview_start endpoint - 1) rename count to total to match other search endpoints, 2) add 
query inspection metadata to preview_start endpoint response 3) switch to UUIDs for contacts and groups

## v7.3.9 (2022-04-20)
 * Move search into its own package and add more tests
 * Add endpoint to generate a flow start preview

## v7.3.8 (2022-04-18)
 * Use new contactfield.name and is_system fields

## v7.3.7 (2022-04-12)
 * Update to latest goflow and start using httpx.DetectContentType

## v7.3.6 (2022-04-11)
 * Update modified_on for flow history changes  by handling flow entered and sprint ended 
events

## v7.3.5 (2022-04-06)
 * Update to latest goflow which requires mapping groups and flows to ids for ES queries

## v7.3.4 (2022-04-04)
 * Fix unstopping of contacts who message in

## v7.3.3 (2022-03-29)
 * ContactGroup.group_type can no longer be 'U'
 * Clear session timeout if timeout resume rejected by wait
 * Update golang.org/x/sys

## v7.3.2 (2022-03-22)
 * Add is_system to contact groups, filter groups by group_type = M|Q|U

## v7.3.1 (2022-03-21)
 * Simplify cron jobs and add them to the main mailroom waitgroup
 * Allow expirations and timeouts to resume sessions for stopped, blocked and archived contacts
 * Messages to stopped, blocked or archived contacts should immediately fail

## v7.3.0 (2022-03-18)
 * Update to latest goflow
 * Replace last usages of old locker code
 * Cleanup some SQL variables

## v7.2.6 (2022-03-17)
 * Batch calls to delete event fires

## v7.2.5 (2022-03-16)
 * Fix resend reponses when not all messages could be resent

## v7.2.4 (2022-03-16)
 * Improve logging on session resume
 * Fix example session storage path
 * Use redis 5.x for CI
 * Improve configuration section of README

## v7.2.3 (2022-03-10)
 * Rework resending to fail messages with no destination

## v7.2.2 (2022-03-08)
 * Tweak log messages for expirations and timeouts
 * Don't try to resume expired session if contact isn't active

## v7.2.1 (2022-03-08)
 * Improve logging of expirations task and fix logging on ticket opening
 * CI with latest go 1.17.x

## v7.2.0 (2022-03-07)
 * Add missing config options to README

## v7.1.45 (2022-03-03)
 * Update to latest goflow

## v7.1.44 (2022-02-28)
 * Remove references to flows_flowrun.exit_type and is_active which are no longer used

## v7.1.43 (2022-02-23)
 * Flow starts from start_session actions in flows should only match single contacts
 * Fix panic when resuming IVR flow

## v7.1.42 (2022-02-16)
 * When fetching flows by name, prefer latest saved

## v7.1.41 (2022-02-15)
 * Add support for querying by flow

## v7.1.40 (2022-02-14)
 * Implement setting contact.current_flow_id as pseudo event and hook

## v7.1.39 (2022-02-08)
 * Change StartOption fields to match excludes that we use in RP UI
 * Skipping or interrupting waiting sessions should happen across all flow types

## v7.1.38 (2022-02-05)
 * Update to latest goflow that fixes group removal on contact stop and resuming with wrong type of resume
 * Resolve endpoint should return error if given invalid URN
 * If handling timed event finds different session, don't fail event session as it should have already been interrupted

## v7.1.37 (2022-02-01)
 * Update to goflow 0.149.1
 * Add _import_row to contact spec so that we can reliably generate import errors with row numbers

## v7.1.36 (2022-01-27)
 * Remove expires_on, parent_uuid and connection_id fields from FlowRun

## v7.1.35 (2022-01-27)
 * Use sessions only for voice session expiration
 * FlowSession.wait_resume_on_expire now non-null and don't set to true for IVR flows

## v7.1.34 (2022-01-26)
 * Update modified_on for contacts in batches of 100
 * Rework expiring messaging sessions to be session based

## v7.1.33 (2022-01-25)
 * Set wait fields on sessions for dial waits as well
 * Create completed sessions with wait_resume_on_expire = false
 * Reduce exit sessions batch size to 100
 * Clear contact.current_flow_id when exiting sessions

## v7.1.32 (2022-01-24)
 * Rework expirations to use ExitSessions

## v7.1.31 (2022-01-24)
 * Consolidate how we interrupt sessions
 * Tweak mailroom shutdown to only stop ES client if there is one

## v7.1.30 (2022-01-19)
 * Remove deprecated fields on search endpoint
 * Include flow reference when queuing messages
 * Tweak coureier payload to not include unused fields

## v7.1.29 (2022-01-18)
 * Update to latest goflow (fixes allowing bad URNs in start_session actions and adds @trigger.campaign)
 * Commit modified_on changes outside of transaction

## v7.1.28 (2022-01-17)
 * Include redis stats in analytics cron job
 * Update wait_resume_on_expire on session writes

## v7.1.27 (2022-01-17)
 * Always read run status instead of is_active
 * Rename Session.TimeoutOn to WaitTimeoutOn
 * Add flow_id to msg and record for flow messages

## v7.1.26 (2022-01-13)
 * Add testdata functions for testing campaigns and events
 * Use models.FireID consistently
 * Replace broken redigo dep version and anything that was depending on it
 * Simplify how we queue event fire tasks and improve logging

## v7.1.25 (2022-01-11)
 * Update to latest gocommon
 * Stop writing events on flow runs

## v7.1.24 (2022-01-10)
 * Switch to dbutil package in gocommon
 * Always exclude router arguments from PO file extraction

## v7.1.23 (2022-01-06)
 * Session.CurrentFlowID whould be cleared when session exits
 * Start writing FlowSession.wait_expires_on
 * Update to latest goflow which removes activated waits
 * Clamp flow expiration values to valid ranges when loading flows

## v7.1.22 (2022-01-03)
 * Replace redisx package with new dependency
 * Update test database to use big ids for flow run and session ids
 * Move session storage mode to the runtime.Config instead of an org config value

## v7.1.21 (2021-12-17)
 * Update to latest gocommon to get instagram scheme

## v7.1.20 (2021-12-17)
 * Update to latest gocommon and goflow to get fix for random.IntN concurrency

## v7.1.19 (2021-12-16)
 * Update to latest goflow

## v7.1.18 (2021-12-15)
 * Fix not logging details of query errors
 * CI with go 1.17.5

## v7.1.17 (2021-12-14)
 * Include segments in simulation responses

## v7.1.16 (2021-12-14)
 * Record recent contacts for all segments
 * Allow cron jobs to declare that they can run on all instances at same time - needed for analytics job
 * Write failed messages when missing channel or URNs
 * Switch to redisx.Locker for cron job locking
 * Update goflow
 * Rename redisx structs and remove legacy support from IntervalSet

## v7.1.15 (2021-12-08)
 * Update goflow
 * Use new key format with redisx.Marker but also use legacy key format for backwards compatibility

## v7.1.14 (2021-12-08)
 * Update to latest goflow
 * Add failed_reason to msg and set when failing messages due to looping or org suspension
 * Simplify cron functions by not passing lock name and value which aren't used
 * Stop writing msgs_msg.connection_id
 * Stop writing msgs_msg.response_to

## v7.1.13 (2021-12-06)
 * Replace trackers with series to determine unhealthy webhooks
 * Correct use of KEYS vs ARGV in redisx scripts
 * Rework how we create outgoing messages, and fix retries of high priority messages

## v7.1.12 (2021-12-02)
 * Move msg level loop detection from courier

## v7.1.11 (2021-12-02)
 * Add imports for missing task packages

## v7.1.10 (2021-12-01)
 * Add redisx.Cacher util

## v7.1.9 (2021-12-01)
 * Don't include response_to_id in courier payloads
 * Add logging for ending webhook incidents

## v7.1.8 (2021-11-29)
 * Update sessions and runs in batches when exiting

## v7.1.7 (2021-11-29)
 * Fix handling of add label actions after msg resumes in IVR flows
 * Add cron job to end webhook incidents when nodes are no longer unhealthy
 * Re-add new locker code but this time don't let locking code hold redis connections for any length of time
 * Create incident once org has had unhealthy webhooks for 20 minutes

## v7.1.6 (2021-11-24)
 * Revert "Rework locker code for reusablity"

## v7.1.5 (2021-11-23)
 * Pin to go 1.17.2

## v7.1.4 (2021-11-22)
 * Rework redis marker and locker code for reusablity
 * Test with Redis 3.2.4
 * Add util class to track the state of something in redis over a recent time period
 * Remove unneeded check for RP's celery task to retry messages

## v7.1.3 (2021-11-18)
 * Add logging to msg retry task

## v7.1.2 (2021-11-17)
 * Add task to retry errored messages

## v7.1.1 (2021-11-17)
 * Remove notification.channel_id

## v7.1.0 (2021-11-15)
 * Update to latest goflow with expression changes
 * Make LUA script to queue messages to courier easier to understand
 * Explicitly exclude msg fields from marshalling that courier doesn't use
 * Remove unused code for looking up msgs by UUID

## v7.0.1 (2021-11-09)
 * Update to latest goflow

## v7.0.0 (2021-11-01)
 * Tweak README

## v6.5.43 (2021-10-28)
 * Update to latest goflow which adds reverse function

## v6.5.42 (2021-10-27)
 * Change default resumes per session limit from 500 to 250
 * Update to latest goflow

## v6.5.41 (2021-10-26)
 * Update to latest goflow which adds sort function

## v6.5.40 (2021-10-25)
 * Add config option for maximum resumes per session

## v6.5.39 (2021-10-12)
 * Add notification.email_status

## v6.5.38 (2021-10-12)
 * Update to latest goflow which simplifies contactql queries after parsing
 * Load contacts for flow starts from readonly database
 * CI testing on PG12 and 13

## v6.5.37 (2021-10-06)
 * Look for From param if Caller param not found in incoming IVR call request
 * Update to latest gocommon and go 1.17

## v6.5.36 (2021-10-05)
 * Drop ticket.subject
 * Remove no longer used FlowStart.CreatedBy

## v6.5.35 (2021-09-30)
 * Tweak mailroom startup to show warning if no distinct readonly DB configured

## v6.5.34 (2021-09-30)
 * Switch to readonly database for asset loading

## v6.5.33 (2021-09-28)
 * Add support for READONLY_DB config setting that opens a new readonly database connection
 * Finish the runtime.Runtime refactor

## v6.5.32 (2021-09-27)
 * Refactor more code to use runtime.Runtime instead of passing db instances and using the global config
 * Update to latest goflow with doc fixes

## v6.5.31 (2021-09-23)
 * Recalculate dynamic groups after closing and reopening tickets
 * Stop writing webhook results

## v6.5.30 (2021-09-21)
 * Fix handling webhook called events on resumes

## v6.5.29 (2021-09-21)
 * Add new fields to HTTPLog and save for webhook called events
 * Stop writing ticket subjects

## v6.5.28 (2021-09-15)
 * Add warning log entry when task takes longer than 1 minute

## v6.5.27 (2021-09-14)
 * Update to latest goflow (fixes word_slice)

## v6.5.26 (2021-09-10)
 * Update to latest goflow

## v6.5.25 (2021-09-09)
 * Add notifications for contact imports and set contact import status

## v6.5.24 (2021-09-09)
 * Fix IVR for orgs using S3 sessions
 * Ticket notifications (opened and activity)

## v6.5.23 (2021-09-07)
 * Add force param to close tickets endpoint to let us ignore errors on external ticket service when removing a ticketer

## v6.5.22 (2021-09-07)
 * Support Spanish status names passed back from Zendesk targets

## v6.5.21 (2021-09-02)
 * Read sessions from db or s3 depending on whether output_url is set
 * Don't write output in db when writing to s3

## v6.5.20 (2021-08-26)
 * Add endpoint to change ticket topic
 * Update to latest goflow/gocommon/phonenumbers

## v6.5.19 (2021-08-25)
 * Update to latest goflow to get ticket topic changes there
 * Add ticket topics

## v6.5.18 (2021-08-24)
 * Switch to synchronous answering machine detection for Twilio channels

## v6.5.15 (2021-08-18)
 * Make IVR machine detection an option in channel config

## v6.5.14 (2021-08-17)
 * Stop reading/writing channelconnection.retry_count so that it can be dropped

## v6.5.13 (2021-08-16)
 * Don't let IVR status callbacks overwrite error status (otherwise calls aren't retried)

## v6.5.12 (2021-08-16)
 * Revert previous to query to fetch calls to retry so we only look as statuses Q and E
 * Add ChannelConnection.errorReason and start populating
 * Reinstate channel connection error_count and write it
 * Fix retrying of calls where answering machine was detected

## v6.5.11 (2021-08-11)
 * Implement asynchronous AMD for Twilio IVR
 * Enable answering machine detection for Vonage IVR

## v6.5.10 (2021-08-09)
 * Fix requests to twilio to start calls with machine detection

## v6.5.9 (2021-08-09)
 * Add support for answering machine detection on Twilio calls
 * Update to latest goflow

## v6.5.8 (2021-08-05)
 * Use new config keys for LUIS classifiers

## v6.5.7 (2021-08-03)
 * Switch from abandoned dgrijalva/jwt-go to golang-jwt/jwt
 * Update to latest goflow (adds support for queries on tickets, fixes LUIS classifiers)

## v6.5.6 (2021-07-30)
 * Update to latest goflow and add parse_only as param to parse_query to allow us to extract field dependencies even when they don't yet exist in the database

## v6.5.5 (2021-07-28)
 * Fix tests broken by recent db changes to msgs and broadcasts
 * Populate ticket_count when creating new contacts

## v6.5.4 (2021-07-26)
 * Actually save IVR messages with sent_on set

## v6.5.3 (2021-07-26)
 * Update contact modified_on after populate dynamic group task
 * Update to latest goflow

## v6.5.2 (2021-07-21)
 * Set sent_on for outgoing IVR messages

## v6.5.1 (2021-07-21)
 * Support flow config ivr_retry values of -1 meaning no retry
 * Log error if marking event fire as fired fails

## v6.5.0 (2021-07-19)
 * Update to latest goflow and gocommon

## v6.4.3 (2021-07-13)
 * Fix triggering new IVR flow from a simulation resume so that it includes connection to test channel

## v6.4.2 (2021-07-12)
 * Latest goflow with latest localization

## v6.4.1 (2021-07-09)
 * Update to latest goflow to get fixes for nulls in webhook responses
 * Add new error type for failed SQL queries

## v6.4.0 (2021-07-06)
 * move s3 session config error to a warning for the time being since not strictly required yet

## v6.3.31 (2021-07-05)
 * Support ticket open events with assignees
 * Add endpoints for ticket assignment and adding notes

## v6.3.30 (2021-07-05)
 * Update to latest goflow

## v6.3.29 (2021-07-02)
 * Include args in BulkQuery error output

## v6.3.28 (2021-07-02)
 * Return more SQL when BulkQuery errors
 * Update to latest goflow/gocommon

## v6.3.27 (2021-07-01)
 * Fix handling of inbox messages to also update open tickets

## v6.3.26 (2021-06-29)
 * Stop writing broadcast.is_active which is now nullable

## v6.3.25 (2021-06-28)
 * Update to latest goflow

## v6.3.24 (2021-06-23)
 * Update to latest goflow
 * Load org users as assets and use for ticket assignees and manual trigger users
 * Add ticket to broadcasts and update last_activity_on after creating messages for a broadcast with a ticket

## v6.3.23 (2021-06-21)
 * Add support for exclusion groups on scheduled triggers

## v6.3.22 (2021-06-17)
 * Update ticket last_activity_on when opening/closing and for incoming messages
 * Set contact_id when creating new tickets events

## v6.3.21 (2021-06-17)
 * Update to latest goflow and which no longer takes default_language

## v6.3.20 (2021-06-15)
 * Have our session filename lead with timestamp so other objects can exist in contact dirs

## v6.3.19 (2021-06-15)
 * Parse URL to get path out for sessions

## v6.3.18 (2021-06-15)
 * Use s3 session prefix when building s3 paths, default to /
 * Throw error upwards if we have no DB backdown
 * Read session files from storage when org configured to do so

## v6.3.17 (2021-06-15)
 * Ignore contact tickets on ticketers which have been deleted

## v6.3.16 (2021-06-14)
 * Add ticket closed triggers and use to handle close ticket events
 * Add ticket events and insert when opening/closing/reopening tickets

## v6.3.15 (2021-06-09)
 * Fix test which modifies org
 * Update to latest goflow as last release was broken

## v6.3.14 (2021-06-09)
 * Update to latest goflow
 * Write sessions to s3 on resumes (optionally)
 * Add support for exclusion groups on triggers and generalize trigger matching

## v6.3.13 (2021-06-04)
 * Introduce runtime.Runtime
 * Simplify testdata functions
 * Various fixes from linter
 * Simplify use of test contacts in handler tests
 * Move test constants out of models package
 * Remove reduntant resend_msgs task

## v6.3.12 (2021-05-19)
 * Update to latest goflow (legacy_extra is no longer an issue)
 * Make Msg.next_attempt nullable
 * Add web endpoint for msg resends so they can be a synchronous operation

## v6.3.11 (2021-05-13)
 * Expose open tickets as @contact.tickets

## v6.3.9 (2021-05-11)
 * Fix queueing of resent messages to courier and improve testing of queueing
 * Update to latest goflow
 * Add WA template translation namespace

## v6.3.8 (2021-05-10)
 * Add task to resend messages

## v6.3.7 (2021-04-21)
 * Update to latest goflow
 * Update test database and rename Nexmo to Vonage

## v6.3.6 (2021-03-30)
 * Update to latest goflow

## v6.3.5 (2021-03-30)
 * Update to latest goflow

## v6.3.4 (2021-03-29)
 * Update to latest goflow
 * Smarter loading for cache misses on org assets

## v6.3.3 (2021-03-26)
 * Update to latest goflow

## v6.3.2 (2021-03-17)
 * Simplify caching, keep orgs for 5s, reload everything

## v6.3.1 (2021-03-17)
 * Update to latest goflow

## v6.3.0 (2021-03-17)
 * Fail expirations that are no longer the active session

## v6.2.3 (2021-03-09)
 * Update to latest goflow with completed es and pt-BR translations

## v6.2.2 (2021-03-03)
 * Update to latest goflow

## v6.2.1 (2021-03-02)
 * use SaveRequest() so our ivr logs always have bodies

## v6.2.0 (2021-03-01)
 * 6.2.0 Release Candidate

## v6.2.0 (2021-03-01)
 * 6.2.0 Release Candidate

## v6.1.19 (2021-02-26)
 * Fix campaign even firing for background flows
 * IVR forwards for Nexmo and Twilio

## v6.1.18 (2021-02-25)
 * Update to latest goflow
 * Rename tickets/internal package

## v6.1.17 (2021-02-11)
 * Should match referral trigger with case insensitive

## v6.1.16 (2021-02-08)
 * Update to latest goflow
 * Add link local ips to default disallowed networks config

## v6.1.15 (2021-02-03)
 * Update phonenumbers lib
 * Decrease locations cache timeout to 1 minute

## v6.1.14 (2021-01-21)
 * Support ElasticSearch 7.2 (backwards incompatible to Elastic 6.*)

## v6.1.13 (2021-01-19)
 * Update to latest goflow

## v6.1.12 (2021-01-15)
 * Update to latest goflow v0.110.0

## v6.1.11 (2021-01-15)
 * Update to latest goflow v0.109.4

## v6.1.10 (2021-01-14)
 * Simplify FCM client code
 * Fix updating message status when id column is bigint
 * Ensure courier messages are always queued for a single contact
 * Fix not triggering FCM syncs for broadcasts and ticket reply messages

## v6.1.9 (2021-01-12)
 * Update to goflow v0.109.0

## v6.1.8 (2021-01-07)
 * Update to latest goflow 0.108.0

## v6.1.7 (2021-01-07)
 * Use background instead of passive

## v6.1.6 (2021-01-07)
 * Update to latest goflow v0.107.2
 * Add support for passive flows

## v6.1.5 (2020-12-17)
 * Update to goflow v0.107.1

## v6.1.4 (2020-12-15)
 * Variable timeout for fire campaign task

## v6.1.3 (2020-12-14)
 * Fix misreporting created contacts as updated during imports

## v6.1.2 (2020-12-10)
 * Ensure field and group assets used for imports are fresh
 * Add support for internal type ticketers

## v6.1.1 (2020-12-03)
 * Update to latest goflow v0.106.3

## v6.1.0 (2020-11-23)
 * Configure engine to disallow HTTP requests to private networks

## v6.0.3 (2020-11-18)
 * correct name for completion.json in release

## v6.0.2 (2020-11-18)
 * pin goreleaser, explicit inclusion of /docs/*, completions and functions

## v6.0.1 (2020-11-18)
 * add log when queuing to courier

## v6.0.0 (2020-11-05)
 * Update test database

## v5.7.44 (2020-11-05)
 * Add ticket service for Rocket.Chat

## v5.7.43 (2020-10-30)
 * Update to latest goflow v0.106.1

## v5.7.42 (2020-10-30)
 * Prevent importing invalid URNs during import

## v5.7.41 (2020-10-29)
 * Update to latest goflow v0.106.0
 * Don't write to flows_flowrun.timeout_on so it can be dropped

## v5.7.40 (2020-10-27)
 * Update to goflow v0.105.5

## v5.7.39 (2020-10-26)
 * Fix input_labels_added event handling when session input ID isn't set

## v5.7.38 (2020-10-23)
 * Always request Mp3 files from Twilio IVR recordings

## v5.7.37 (2020-10-21)
 * Add support for outgoing mailgun ticket attachments

## v5.7.36 (2020-10-21)
 * Incoming attachments for mailgun ticketers

## v5.7.33 (2020-10-16)
 * Update to goflow v0.105.4
 * Fix cloning of flows during simulation so that ignore keyword triggers is cloned too

## v5.7.32 (2020-10-14)
 * Update to goflow v0.105.3 to get support for arabic numerals in has_number tests

## v5.7.31 (2020-10-12)
 * Update to latest goflow to get for normalizing numbers from The Gambia
 * Enable retrying on the elastic client

## v5.7.30 (2020-10-07)
 * Reorganization of core packages

## v5.7.29 (2020-10-05)
 * Fix race condition when bulk getting/creating contacts

## v5.7.28 (2020-10-02)
 * Add contact/resolve endpoint to assist with channel events still handled in RP

## v5.7.27 (2020-10-01)
 * If a flow start task creates new contacts, save those back to the start

## v5.7.26 (2020-09-30)
 * Add mockable DB to enable testing database errors
 * CreateContact also should do lookup before trying to create new contact with URNs
 * Imports 2.0

## v5.7.25 (2020-09-22)
 * Pass org from the base task to task structs to remove need for duplicating it in the task body

## v5.7.24 (2020-09-14)
 * Add SessionStatus to messages queued to courier

## v5.7.23 (2020-09-11)
 * Make defining new task types easier and drier
 * Better locking when handling
 * Fix and simplify creation of channel logs in IVR handlers

## v5.7.22 (2020-09-10)
 * Update to latest goflow v0.104.1

## v5.7.21 (2020-09-09)
 * Simplify test-smtp cmd using smtpx package
 * Create new dbutil package with generic DB stuff
 * Add task to calculate fires for new campaign event

## v5.7.20 (2020-09-07)
 * Fix incoming attachments from Zendesk

## v5.7.19 (2020-09-04)
 * Update to latest goflow
 * Empty contact names and languages should be saved as NULL
 * Delete no longer used utils/celery package

## v5.7.18 (2020-09-03)
 * Update to latest goflow
 * Add support for incoming attachments on ticketing services

## v5.7.17 (2020-09-02)
 * Use status for elastic queries that need to filter out non-active contacts

## v5.7.16 (2020-09-01)
 * Add support for excluding contacts from searches by ids
 * Rework utils/storage to be generic and moveable to gocommon

## v5.7.15 (2020-08-31)
 * Add create contact endpoint which uses modifiers to add fields and groups to contacts
 * Rework contact creation functions to support creation with multiple URNs

## v5.7.14 (2020-08-25)
 * Stop writing is_blocked and is_stopped

## v5.7.13 (2020-08-25)
 * Read from contact.status intead of is_stopped/is_blocked
 * Implement saving of zendesk ticket files as attachments
 * Abstract S3 code so tests and dev envs can use file storage

## v5.7.12 (2020-08-21)
 * Fix inserting channel logs and add test

## v5.7.11 (2020-08-20)
 * Always write contact.status when writing is_blocked or is_stopped
 * Convert IVR code to use goflow's httpx package

## v5.7.10 (2020-08-13)
 * Tweak goreleaser config to include subdirectories inside docs folder

## v5.7.9 (2020-08-13)
 * Update to goflow v0.101.2
 * Bundle localized goflow docs in release

## v5.7.8 (2020-08-13)
 * Recalculate event fires for campaign events based on last_seen_on

## v5.7.7 (2020-08-11)
 * Update to latest goflow v0.100.0

## v5.7.6 (2020-08-06)
 * Remove protection for overwriting last_seen_on with older values

## v5.7.5 (2020-08-06)
 * Update last_seen_on when handling certain channel events
 * Update last_seen_on when we receive a message from a contact

## v5.7.4 (2020-07-31)
 * Fail outgoing messages for suspended orgs
 * Refresh groups as well as fields for contact query parsing

## v5.7.3 (2020-07-30)
 * Update to goflow v0.99.0

## v5.7.2 (2020-07-29)
 * Update to latest goflow v0.98.0
 * Render rich errors with code and extra field

## v5.7.1 (2020-07-24)
 * Update to latest goflow v0.96.0
 * Add loop protection by passing session history to new flow action triggers

## v5.7.0 (2020-07-20)
 * Set user and origin on manual triggers
 * Switch to trigger builders

## v5.6.1 (2020-07-14)
 * expire runs that have no session, just warn while doing so

## v5.6.0 (2020-07-06)
 * 5.6.0 Release Candidate

## v5.5.38 (2020-07-03)
 * Varible naming consistency

## v5.5.37 (2020-07-02)
 * Fix reading of modifiers so always ignore modifier that becomes noop

## v5.5.36 (2020-07-01)
 * Sead country from templates
 * Ignore missing assets when reading modifiers
 * Fail flow starts which can't be started

## v5.5.35 (2020-06-29)
 * Update to latest goflow and add tests for field modifiers

## v5.5.34 (2020-06-25)
 * Fix detaching URNs

## v5.5.33 (2020-06-24)
 * Update to latest goflow v0.93.0

## v5.5.32 (2020-06-23)
 * When blocking contacts archive any triggers which only apply to them

## v5.5.31 (2020-06-18)
 * Messages without topups should be queued
 * Continue handling as normal for suspended orgs

## v5.5.30 (2020-06-18)
 * Org being suspended should stop message handling
 * Make decrementing org credit optional

## v5.5.29 (2020-06-16)
 * Return query inspection results as new metadata field in responses
 * Update to latest goflow v0.92.0

## v5.5.28 (2020-06-12)
 * Don't do any decoration of email ticket subjects

## v5.5.27 (2020-06-11)
 * Allow searching by UUID, as well != matches on ID and UUID
 * Update to latest goflow v0.91.1 to fix clearing fields
 * Maybe fix intermittently failing test

## v5.5.26 (2020-06-08)
 * Update to goflow v0.89.0

## v5.5.25 (2020-06-05)
 * Add endpoint to change a flow language

## v5.5.24 (2020-06-04)
 * Tickets fixes and improvements
 * Update to goflow v0.87.0

## v5.5.17 (2020-05-26)
 * Send email when reopening mailgun ticket

## v5.5.16 (2020-05-25)
 * Implement closing of tickets in zendesk from mailroom

## v5.5.15 (2020-05-22)
 * Send close notification emails in mailgun tickets
 * Reply back to users who replies aren't permitted to go to the ticket
 * Simplify sharing of HTTP configuration between services
 * Add simulator ticket service to fake creating tickets
 * Fix verifying sender when receiving mailgun reply

## v5.5.14 (2020-05-20)
 * Basic handling of tickets (mailgun and zendesk ticketer types)

## v5.5.13 (2020-05-05)
 * Update to goflow v0.85.0
 * Use go 1.14 and do some minor dep updatse
 * Bump max request bytes to 32MB for web server
 * Implement hooks for status modifier events

## v5.5.12 (2020-04-21)
 * Update to goflow v0.83.1

## v5.5.11 (2020-04-20)
 * Update to goflow v0.83.0
 * Don't blow up if flow is deleted during simulation

## v5.5.10 (2020-04-16)
 * Update to goflow v0.82.0
 * Populate flows_flowstart.start_type

## v5.5.9 (2020-04-13)
 * Set org on new flow starts
 * Allow for seeded UUID generation in testing environments with -uuid-seed switch
 * Set language attribute from ivr_created_event on TwiML say action

## v5.5.8 (2020-04-10)
 * Update flow start modified_on when making changes
 * Add method to set modified_by on contacts

## v5.5.7 (2020-04-07)
 * Update to latest goflow v0.81.0

## v5.5.6 (2020-04-02)
 * Update to latest goflow v0.79.1

## v5.5.5 (2020-04-01)
 * Update mailroom test db
 * Only Prometheus group can access metrics

## v5.5.4 (2020-03-31)
 * Drop no longer used validate_with_org_id param on inspect endpoint
 * Add endpoints to export and import PO files from flows

## v5.5.3 (2020-03-27)
 * Add decode_html Excellent function

## v5.5.2 (2020-03-24)
 * Change to using basic auth for org specific prom metrics endpoint

## v5.5.1 (2020-03-23)
 * Update to latest goflow v0.78.0

## v5.5.0 (2020-03-20)
 * Add prometheus endpoint for org level metrics

## v5.4.4 (2020-03-16)
 * Update to latest goflow v0.77.4

## v5.4.3 (2020-03-10)
 * Update to goflow v0.77.1

## v5.4.2 (2020-03-09)
 * Add noop handler for failure events
 * Update to latest goflow v0.77.0

## v5.4.1 (2020-03-02)
 * Fix @legacy_extra NPE on router operands

## v5.4.0 (2020-03-02)
 * Touch readme for 5.4 release

## v5.3.44 (2020-02-27)
 * Update to goflow v0.76.2

## v5.3.43 (2020-02-26)
 * Update to goflow v0.76.1

## v5.3.42 (2020-02-25)
 * Contact search endpoint should also return whether query can be used as group

## v5.3.41 (2020-02-24)
 * Update to goflow v0.76.0
 * Add support for searching by group

## v5.3.40 (2020-02-19)
 * Update to goflow v0.74.0

## v5.3.39 (2020-02-18)
 * Update to goflow v0.72.2
 * Add modify contact endpoint
 * Refactor hooks to allow session-less use

## v5.3.38 (2020-02-14)
 * Update to goflow v0.72.0

## v5.3.37 (2020-02-14)
 * Better asset caching
 * Convert flow and expression endpoint testing to be snapshot based

## v5.3.36 (2020-02-12)
 * allow globals with empty values

## v5.3.35 (2020-02-11)
 * Update to goflow v0.71.2

## v5.3.34 (2020-02-11)
 * Read allow_international from channel config
 * Add elastic query to parse query responses
 * Update to goflow v0.71.1

## v5.3.33 (2020-02-07)
 * add != operator for numbers, dates, created_on

## v5.3.32 (2020-02-06)
 * Update to goflow v0.70.0

## v5.3.31 (2020-02-06)
 * Add urn =, !=, ~ support
 * Fix name sorting on queries
 * Update to latest goflow v0.69.0

## v5.3.30 (2020-02-04)
 * Sort locations fields by keyword value
 * Update to latest goflow

## v5.3.29 (2020-02-04)
 * Fix > query on numbers, never use cached orgs
 * Update gocommon for v1.2.0
 * Remove superfulous legacy_definition fields on endpoints

## v5.3.28 (2020-02-01)
 * Allow dynamic group population within mailroom

## v5.3.27 (2020-01-31)
 * Update to latest goflow v0.67.0

## v5.3.26 (2020-01-28)
 * Update to goflow v0.66.3

## v5.3.25 (2020-01-28)
 * Update to latest goflow

## v5.3.24 (2020-01-24)
 * Update to latest goflow v0.66.0

## v5.3.23 (2020-01-24)
 * Update to latest goflow v0.65.0

## v5.3.22 (2020-01-23)
 * Make default for MaxBodyBytes 1MB
 * Allow search endpoint to return results without a query
 * Add endpoint to parse contactql query
 * Add config option to max bytes of a webhook call response body

## v5.3.21 (2020-01-22)
 * Return field dependencies with queries on contact search endpoint
 * Latest goflow, larger webhook bodies, trim expressions

## v5.3.20 (2020-01-21)
 * Update to latest goflow v0.64.9
 * Add contact search web endpoint

## v5.3.19 (2020-01-17)
 * Update to goflow v0.64.8

## v5.3.18 (2020-01-16)
 * Update to goflow v0.64.7

## v5.3.17 (2020-01-16)
 * Include evaluation context with simulation requests

## v5.3.16 (2020-01-09)
 * Update to goflow v0.64.2

## v5.3.15 (2020-01-09)
 * Update to new goreleaser.yml format

## v5.3.14 (2020-01-08)
 * Make webhooks timeout configurable
 * Update to goflow v0.64.0
 * Fix elastic query evaluation when contact field doesn't exist

## v5.3.13 (2019-12-20)
 * Update to latest goflow v0.63.1

## v5.3.12 (2019-12-19)
 * Still do validation even when migrating to less than the current engine version

## v5.3.11 (2019-12-19)
 * Update to latest goflow to add support for flow migrations

## v5.3.10 (2019-12-06)
 * Update CreateBroadcastMessages to include globals in context

## v5.3.9 (2019-12-02)
 * Update to goflow v0.61.0 and provide email service to engine

## v5.3.8 (2019-11-27)
 * Update to goflow v0.60.1

## v5.3.7 (2019-11-25)
 * Add support for message topics

## v5.3.6 (2019-11-22)
 * Load global assets from database

## v5.3.5 (2019-11-22)
 * Update to goflow v0.59.0

## v5.3.4 (2019-11-20)
 * Update to goflow v0.58.0

## v5.3.3 (2019-11-15)
 * Update to goflow v0.56.3

## v5.3.2 (2019-11-07)
 * Update to goflow v0.56.2

## v5.3.1 (2019-11-06)
 * Update to latest goflow

## v5.3.0 (2019-11-05)
 * Use github actions

## v5.2.4 (2019-11-04)
 * Add new dump file with bothub instead of bh

## v5.2.3 (2019-11-04)
 * collect queue size 15 seconds after the minute

## v5.2.2 (2019-10-31)
 * Update to goflow v0.55.0

## v5.2.1 (2019-10-29)
 * Fix NPE when IVR channel not found

## v5.2.0 (2019-10-28)
 * RapidPro 5.2 release

## v2.1.0 (2019-10-28)
 * Update to goflow v0.54.1

## v2.0.44 (2019-10-23)
 * fail calls that have missing channels when retrying them

## v2.0.43 (2019-10-22)
 * Simulation should use a different engine instance with a fake airtime service
 * Add bothub classifier service factory

## v2.0.42 (2019-10-21)
 * Update to goflow v0.54.0

## v2.0.41 (2019-10-21)
 * only release on PG10

## v2.0.40 (2019-10-18)
 * Implement hook for airtime_transferred event
 * Use DTOne for airtime service if configured

## v2.0.39 (2019-10-16)
 * Update to latest Librato library
 * Audit closing HTTP bodies
 * Add smtp-test command

## v2.0.38 (2019-10-15)
 * Latest GoFlow
 * Add Classifier / NLU support for LUIS and Wit.ai

## v2.0.37 (2019-10-07)
 * Schedules fired in Mailroom

## v2.0.36 (2019-10-07)
 * Fire schedules from Mailroom

## v2.0.35 (2019-09-30)
 * Log query execution and elapsed time
 * Update to goflow v0.50.4

## v2.0.34 (2019-09-25)
 * Update to latest goflow v0.50.2
 * Add support for triggering sessions via query within a flow

## v2.0.33 (2019-09-23)
 * Stop writing to legacy engine fields on flows_flowrun
 * Move tasks into their own package
 * Add ElasticSearch URL to README

## v2.0.32 (2019-08-29)
 * Add expression/migrate endpoint

## v2.0.31 (2019-08-28)
 * Allow interrupting sessions by flow
 * Update to goflow v0.49.0

## v2.0.30 (2019-08-23)
 * Update to goflow v0.47.3

## v2.0.29 (2019-08-20)
 * Expire runs and sessions in a transaction to guarantee they are always in sync

## v2.0.28 (2019-08-19)
 * Remove debug error message

## v2.0.27 (2019-08-19)
 * Remove references to trigger_count in unit tests
 * Fix create contact failing to start

## v2.0.26 (2019-08-15)
 * Start writing flows_flowrun.status alongside exit_type

## v2.0.25 (2019-08-15)
 * Handle FlowRun having nil Flow, use FlowReference instead

## v2.0.24 (2019-08-14)
 * Enable interrupt_sessions task

## v2.0.23 (2019-08-13)
 * Use ExitSession when stopping a session due to missing flow
 * Add new interrupt sessions task, use more specific exit for missing flows
 * Deal with handles for contacts that no longer have a URN

## v2.0.22 (2019-08-09)
 * Populate context with urns and fields when evaluating broadcast templates

## v2.0.21 (2019-08-08)
 * Change default port for Elastic to 9200 and use HTTP.
 * Don't try to sniff cluster (doesn't with with cloud elastic)

## v2.0.20 (2019-08-08)
 * fix empty starts not being marked as complete
 * allow flow starts to specify query for contacts to start

## v2.0.19 (2019-08-01)
 * Update to goflow v0.45.2

## v2.0.18 (2019-07-31)
 * Make FlowSession.uuid nullable for now

## v2.0.17 (2019-07-31)
 * Update to goflow v0.45.0
 * Write UUID field on flows_flowsession

## v2.0.16 (2019-07-25)
 * write/read parent summary on flow starts
 * fix IVR starts not being able to reference parent

## v2.0.15 (2019-07-19)
 * Update to goflow v0.42.0
 * Update test db to remove msgs_broadcast.purged

## v2.0.14 (2019-07-17)
 * load extra for start and include when starting IVR calls

## v2.0.13 (2019-07-15)
 * fix leaking DB connections causing mailroom deadlock under certain loads

## v2.0.12 (2019-07-12)
 * Update to goflow v0.41.18

## v2.0.11 (2019-07-11)
 * deal with brand new URNs when sending messages

## v2.0.10 (2019-07-05)
 * Update to goflow v0.41.16
 * Fix endpoints so we don't hard error for expected requests

## v2.0.9 (2019-07-01)
 * Update to goflow v0.41.14

## v2.0.8 (2019-07-01)
 * Update to goflow v0.41.13

## v2.0.7 (2019-06-24)
 * Update to goflow v0.41.12

## v2.0.6 (2019-06-20)
 * Update to goflow v0.41.11

## v2.0.5 (2019-06-20)
 * Update to goflow v0.41.10

## v2.0.4 (2019-06-19)
 * Update to goflow v0.41.9

## v2.0.3 (2019-06-18)
 * Update to goflow v0.41.8

## v2.0.2 (2019-06-17)
 * override default max digits of 4 for nexmo gathers

## v2.0.1 (2019-06-16)
 * change missing dependencies to a warning instead of an error (that is logged to sentry)

## v2.0.0 (2019-06-13)
 * remove references to unused fields

## v1.0.7 (2019-06-11)
 * update to latest gocommon, check channel is nil when determining what to send

## v1.0.6 (2019-06-09)
 * evaluate templates in broadcasts, including legacy ones
 * mark broadcast as sent when the last batch is sent

## v1.0.5 (2019-06-06)
 * SignalWire IVR handling

## v1.0.4 (2019-06-06)
 * also treat initiated as in progress

## v1.0.3 (2019-06-05)
 * handle signalwire and twiml IVR calls

## v1.0.2 (2019-06-04)
 * Make max number of steps configurable

## v1.0.1 (2019-06-04)
 * Update to latest goflow v0.41.7

## v1.0.0 (2019-06-03)
 * Update to goflow v0.41.6

## v0.0.208 (2019-05-31)
 * latest goflow with UI cloning fix

## v0.0.207 (2019-05-31)
 * latest goflow with has phone test

## v0.0.206 (2019-05-30)
 * Update to goflow v0.41.3

## v0.0.205 (2019-05-29)
 * update test for endpoint

## v0.0.204 (2019-05-29)
 * latest goflow, fixing migration for relative attachments with no media

## v0.0.203 (2019-05-28)
 * Update to goflow v0.41.1
 * The /flow/inspect endpoint should do optional validation

## v0.0.202 (2019-05-27)
 * Update to goflow v0.41.0
 * Add /flow/clone and /flow/inspect endpoints

## v0.0.201 (2019-05-21)
 * Update to goflow v0.39.3 to handle malformed single message flows from campaign events

## v0.0.200 (2019-05-10)
 * adjust test for not stripping slashes

## v0.0.199 (2019-05-10)
 * deal with non-slash ending docs urls

## v0.0.198 (2019-05-10)
 * add docs webapp

## v0.0.197 (2019-05-10)
 * tweak tar arguments

## v0.0.196 (2019-05-10)
 * test build with docs

## v0.0.195 (2019-05-09)
 * Update to goflow v0.38.3 and remove satori/uuid dependency

## v0.0.194 (2019-05-07)
 * Update to goflow v0.38.2

## v0.0.193 (2019-05-06)
 * Update to goflow v0.38.0

## v0.0.192 (2019-05-01)
 * latest goflow engine

## v0.0.191 (2019-04-26)
 * override name and uuid in definition with db settings

## v0.0.190 (2019-04-24)
 * goflow v37.2, fixes text_slice unicode issues

## v0.0.189 (2019-04-24)
 * Update to goflow v0.37.1

## v0.0.188 (2019-04-22)
 * latest goflow, accept text/javascript webhooks

## v0.0.187 (2019-04-21)
 * override expire_after_minutes on saved definition with flow setting

## v0.0.186 (2019-04-18)
 * Update to goflow v0.36.0
 * Dont apply events on errored sessions

## v0.0.185 (2019-04-17)
 * assign topups to broadcast messages

## v0.0.184 (2019-04-16)
 * Update to goflow v0.34.1

## v0.0.183 (2019-04-15)
 * Update to goflow v0.34.0

## v0.0.182 (2019-04-12)
 * Update to goflow v0.33.9

## v0.0.181 (2019-04-11)
 * Update to goflow v0.33.8 (expressions refactor)

## v0.0.180 (2019-04-11)
 * Update to goflow v0.33.7

## v0.0.179 (2019-04-08)
 * Update to goflow v0.33.6

## v0.0.178 (2019-04-07)
 * add option to enable / disable retrying pending messages

## v0.0.177 (2019-04-05)
 * dont migrate flows that are version 12 or above

## v0.0.176 (2019-04-05)
 * fix issue with timeouts and followup splits

## v0.0.175 (2019-04-05)
 * latest goflow, log all errors to session

## v0.0.174 (2019-04-04)
 * fix dot lookup on nil values

## v0.0.173 (2019-04-04)
 * better logging in case of panic

## v0.0.172 (2019-04-04)
 * latest goflow, add support for templates

## v0.0.171 (2019-04-03)
 * latest gocommon, phonenumbers

## v0.0.170 (2019-04-03)
 * switch to using generic map interface for extra on channel events

## v0.0.169 (2019-04-03)
 * move to using our own null.StringMap so channel events are decoded properly

## v0.0.168 (2019-04-03)
 * print extra when ignoring event

## v0.0.167 (2019-04-02)
 * better testing of ivr for nexmo and twitter

## v0.0.166 (2019-04-01)
 * don't log to sentry on failed call starts (channellog created anyways), deal with channels disappering before handling

## v0.0.165 (2019-03-29)
 * fix for referral triggers with specific referrers matching others

## v0.0.164 (2019-03-29)
 * for nexmo, first look at URL param to see if call is ongong

## v0.0.163 (2019-03-29)
 * update method for nexmo call creation

## v0.0.162 (2019-03-27)
 * Latest goflow

## v0.0.161 (2019-03-27)
 * latest goflow

## v0.0.160 (2019-03-27)
 * properly start IVR flows on msg triggers

## v0.0.159 (2019-03-27)
 * update to version 31

## v0.0.158 (2019-03-27)
 * fix campaigns based on created_on, fix panic when batch starts on archived flow

## v0.0.157 (2019-03-25)
 * Latest goflow

## v0.0.156 (2019-03-22)
 * only interrupt sessions of the same type

## v0.0.155 (2019-03-22)
 * Update to latest goflow

## v0.0.154 (2019-03-22)
 * more verbose logging when failing on run insert

## v0.0.153 (2019-03-21)
 * remove all unfired campaign event fires when stopping contacts

## v0.0.152 (2019-03-21)
 * send messages for IVR flows as well

## v0.0.151 (2019-03-20)
 * retry unhandled messages only once an hour

## v0.0.150 (2019-03-20)
 * latest goflow, don't try to validate missing flows

## v0.0.149 (2019-03-20)
 * add cron to retry unhandled messages
 * validate flows before resume or start

## v0.0.148 (2019-03-20)
 * dont log email sending errors to sentry

## v0.0.147 (2019-03-20)
 * better sentry logging on task fails
 * deal with inactive and archived flows in the same way
 * latest goflow

## v0.0.146 (2019-03-14)
 * Latest goflow

## v0.0.145 (2019-03-13)
 * Update to latest goflow

## v0.0.144 (2019-03-11)
 * latest goflow, fix date addition

## v0.0.143 (2019-03-11)
 * add support to handle welcome message event as noop

## v0.0.142 (2019-03-09)
 * don't throw error when channel doesn't have FCM id

## v0.0.141 (2019-03-08)
 * latest goflow, pass in attachment domain

## v0.0.140 (2019-03-08)
 * latest goflow, deal with missed mos

## v0.0.139 (2019-03-08)
 * Proper parameters for FCM syncing

## v0.0.138 (2019-03-07)
 * sync android channels when creating messages, refactor clearing timeouts
 * dont create outgoing ivr messages (internally) when resuming a completed call

## v0.0.137 (2019-03-06)
 * Update to latest goflow

## v0.0.136 (2019-03-05)
 * Make org_id optional on /mr/flow/validate to validate a flow without assets

## v0.0.135 (2019-03-05)
 * properly set priority on outgoing messages
 * update to latest goflow
 * add flow validation endpoint

## v0.0.134 (2019-03-04)
 * log channellogs even when we don't have a connection

## v0.0.133 (2019-03-01)
 * mark fires as skipped when skipping

## v0.0.132 (2019-02-28)
 * GC db connections after 30m, keep 8 around

## v0.0.131 (2019-02-28)
 * give ourselves 15 minutes per start

## v0.0.130 (2019-02-28)
 * retry transaction on failures

## v0.0.129 (2019-02-28)
 * trim contact names to 128 chars

## v0.0.128 (2019-02-28)
 * up to 36 redis connections

## v0.0.127 (2019-02-27)
 * add db in use metric to librato

## v0.0.126 (2019-02-27)
 * create start objects for trigger sessions

## v0.0.125 (2019-02-27)
 * mention error count in error
 * retry contact events up to three times
 * remove use of is_active on channel connection

## v0.0.124 (2019-02-27)
 * use primary_language_id instead of interface language, allow empty runs

## v0.0.123 (2019-02-26)
 * latest goflow, deal with datetime + time additions

## v0.0.122 (2019-02-23)
 * fix for PROPER
 * better time addition
 * keep punctuation in remove_first_word

## v0.0.121 (2019-02-23)
 * proper settings for skip campaigns

## v0.0.120 (2019-02-22)
 * latest goflow, fix date arith
 * include queued on on self queued tasksk

## v0.0.119 (2019-02-22)
 * log relative wait and wait_ms to librato, not total
 * record task latency to librato

## v0.0.118 (2019-02-22)
 * latest goflow nil is zero, text() for results
 * tweaks to default connection / queue size, better stats

## v0.0.117 (2019-02-22)
 * add stats package to log queue size, db connections every minute

## v0.0.116 (2019-02-22)
 * audit transaction rollbacks, bit less logging

## v0.0.115 (2019-02-22)
 * allow resumes on completed sessions (noops if msg isn't trigger)

## v0.0.114 (2019-02-22)
 * latest goflow, more date migrations

## v0.0.113 (2019-02-21)
 * latest goflow, fix migration for DAYS

## v0.0.112 (2019-02-21)
 * dont trigger on catch alls if we are in a flow

## v0.0.111 (2019-02-21)
 * process triggers in simulation

## v0.0.110 (2019-02-21)
 * latest goflow, more date tweaks

## v0.0.109 (2019-02-21)
 * latest goflow
 * add xdate type
 * fix NPE when referencing @child or @parent

## v0.0.108 (2019-02-20)
 * allow resume when we have completed connection status (due to race)

## v0.0.107 (2019-02-20)
 * process incoming TWIML events even if a call is completed

## v0.0.106 (2019-02-20)
 * more travis attempts

## v0.0.105 (2019-02-20)
 * try different condition

## v0.0.104 (2019-02-20)
 * use env for testing

## v0.0.103 (2019-02-20)
 * test release

## v0.0.102 (2019-02-20)
 * try only releasing on 9.6 matrix

## v0.0.101 (2019-02-20)
 * use lowercase smtp_config org config

## v0.0.100 (2019-02-20)
 * latest goflow with tls renegotation

## v0.0.99 (2019-02-19)
 * latest goflow, make sure expirations aren't honored for inactive runs in cases of races

## v0.0.98 (2019-02-19)
 * latest goflow engine, change invalid urns to warn
 * add test for IVR timeouts

## v0.0.97 (2019-02-18)
 * allow missed calls to start ivr calls
 * refactor queue constants

## v0.0.96 (2019-02-16)
 * set timeout when no message has been sent in a session

## v0.0.95 (2019-02-15)
 * latest goflow

## v0.0.94 (2019-02-15)
 * fix for duplicate fields deletion in single flow only applying one

## v0.0.93 (2019-02-14)
 * dont queue messages with no topup assigned, latest goflow
 * try to derive content type for webhook payloads

## v0.0.92 (2019-02-13)
 * reset db between tests

## v0.0.91 (2019-02-13)
 * mark event fires as fired when starting ivr flows

## v0.0.90 (2019-02-13)
 * allow ivr flows to be started via campaigns

## v0.0.89 (2019-02-13)
 * fix contact stopping, fix error on status for missed calls

## v0.0.88 (2019-02-12)
 * better logging of event in case of error during handling

## v0.0.87 (2019-02-12)
 * fix ContactID mismatch

## v0.0.86 (2019-02-12)
 * grab contact locks when starting
 * move to nyaruka/null null ints and strings

## v0.0.85 (2019-02-11)
 * allow channels to be set in simulations

## v0.0.84 (2019-02-11)
 * write webhook events even in simulation case
 * add max value to env
 * add models and tests for webhook events, update libs

## v0.0.83 (2019-02-08)
 * associate webhook results with resthook ids

## v0.0.82 (2019-02-06)
 * add extra to starts, pass into trigger, add test

## v0.0.81 (2019-02-06)
 * log requests when throwing ivr errors
 * don't add attachment domain to geo msg attachments

## v0.0.80 (2019-02-06)
 * pass pointer for run insertion

## v0.0.79 (2019-02-05)
 * use xml comments in twilio responses for info messages instead of xml element

## v0.0.78 (2019-02-05)
 * update tests

## v0.0.77 (2019-02-05)
 * add session type to session
 * write both incoming and outgoing surveyor messages
 * newest goflow
 * encapsulate flowrun and flowsession
 * deal with missing fields and groups in surveyor submissions

## v0.0.76 (2019-01-30)
 * write webhook results for webhook/resthook actions

## v0.0.75 (2019-01-29)
 * use nyaruka sentry so we get breadcrumbs
 * add http_request to errors in web tier so we get more context
 * allow submission of surveyor flows
 * pg 10 support

## v0.0.74 (2019-01-26)
 * add nexmo and twilio ivr support

## v0.0.73 (2018-12-18)
 * fix location selecting using mptt model

## v0.0.72 (2018-12-12)
 * update to latest goflow

## v0.0.71 (2018-12-11)
 * optimize getting flow definition

## v0.0.70 (2018-12-11)
 * add timings for flow loading

## v0.0.69 (2018-12-11)
 * add timings for loading org assets
 * add unit tests for expirations and timeouts

## v0.0.68 (2018-12-06)
 * make sure we filter by org id when looking up flows from asserts
 * update msg payload to be in sync with db and courier
 * add timeout and wait_started_on fields to msg sent to courier and session

## v0.0.67 (2018-11-28)
 * move to latest goflow
 * update test sql to latest from rapidpro

## v0.0.66 (2018-11-06)
 * flush cache before each set of tests
 * more tests, tweaks to timed events

## v0.0.65 (2018-11-02)
 * add contact locking when processing contact events

## v0.0.64 (2018-11-02)
 * add tests for broadcast batching
 * dont log requests to index page (usually from health checker)

## v0.0.63 (2018-11-01)
 * latest goflow, fixes @parent.contact.urn

## v0.0.62 (2018-11-01)
 * dont require authorization for / and /mr for status checks
 * mailroom tweaks in support of simulation

## v0.0.61 (2018-10-31)
 * fix for single URN broadcasts not sending

## v0.0.60 (2018-10-31)
 * v1 of broadcast support
 * lastest goflow

## v0.0.59 (2018-10-29)
 * fix datediff units, add session trigger support

## v0.0.58 (2018-10-29)
 * add session trigger action

## v0.0.57 (2018-10-26)
 * latest goflow, fixes migration of webhook action

## v0.0.56 (2018-10-26)
 * update calls to NewMsgIn

## v0.0.55 (2018-10-26)
 * latest goflow, fixes case issues

## v0.0.54 (2018-10-26)
 * goflow fix for looping

## v0.0.53 (2018-10-25)
 * add support for input_labels_added event

## v0.0.52 (2018-10-25)
 * latest goflow

## v0.0.51 (2018-10-25)
 * add migrate endpoint
 * better status codes in webserver
 * graceful exits

## v0.0.50 (2018-10-24)
 * more optimizations for campaign calculations, fix null value case

## v0.0.49 (2018-10-24)
 * derive default country from channel countries
 * v1 of simulation endpoint

## v0.0.48 (2018-10-23)
 * add support for contact urn changed event, unify updating appropriately

## v0.0.47 (2018-10-22)
 * set exited_on and ended_on based on server clock

## v0.0.46 (2018-10-22)
 * only wait for sigquit

## v0.0.45 (2018-10-22)
 * refactor starts so they pass through same codepath in all cases

## v0.0.44 (2018-10-21)
 * correct handling of catch all triggers
 * add support for email created event
 * ignore msg created events that have no urns

## v0.0.43 (2018-10-18)
 * mark events as fired even if we end up not creating any sessions

## v0.0.42 (2018-10-18)
 * add support for campaign start modes

## v0.0.41 (2018-10-17)
 * less logging, only look at expired runs with sessions

## v0.0.40 (2018-10-17)
 * latest goflow

## v0.0.39 (2018-10-17)
 * change to pkg/errors instead of juju

## v0.0.38 (2018-10-16)
 * full handling of timeouts, expirations, handling for flow_server_enabled orgs (alpha)

## v0.0.37 (2018-10-11)
 * calculate real tps cost when building messages

## v0.0.36 (2018-10-10)
 * update tests for quick replies

## v0.0.35 (2018-10-10)
 * proper encoding of quick replies

## v0.0.34 (2018-10-10)
 * deal with case of attachment URL not having leading /

## v0.0.33 (2018-10-10)
 * resolve relative URLs to absolute URLs

## v0.0.32 (2018-10-10)
 * migrate date tests properly in routers

## v0.0.31 (2018-10-03)
 * increase our rate of flushing to librato

## v0.0.30 (2018-10-03)
 * ignore flow triggered events

## v0.0.29 (2018-10-02)
 * remove use of models.ContactID, updated modified_on for contacts that change groups

## v0.0.28 (2018-10-02)
 * set status of start to starting after queuing subtasks, update contact count

## v0.0.27 (2018-10-02)
 * allow flows to be started through mailroom

## v0.0.26 (2018-09-28)
 * fix tests

## v0.0.25 (2018-09-28)
 * optimize contact loading queries

## v0.0.24 (2018-09-27)
 * ignore (but log) invalid contact urns

## v0.0.23 (2018-09-27)
 * more better logging

## v0.0.22 (2018-09-27)
 * fix for empty query case, better logging, json env

## v0.0.21 (2018-09-26)
 * correct queue names

## v0.0.20 (2018-09-26)
 * proper config options

## v0.0.19 (2018-09-26)
 * add session commit hook, configurable number of threads

## v0.0.18 (2018-09-26)
 * enable mailroom campaigns on all flow_server_enabled flows

## v0.0.17 (2018-09-26)
 * add support for group, field, name and language changes
 * add support for recalculating campaign events

## v0.0.16 (2018-09-21)
 * correct redaction policy for urns

## v0.0.15 (2018-09-21)
 * better logging

## v0.0.14 (2018-09-21)
 * more logging of event fires

## v0.0.13 (2018-09-21)
 * better elapsed units

## v0.0.12 (2018-09-21)
 * tweak librato event names

## v0.0.11 (2018-09-21)
 * add librato library
 * add librato logging, catch panics in cron and workers
 * better testing of end state of runner

## v0.0.10 (2018-09-20)
 * use bulk inserts for all sessions / runs / messages
 * use same redis caching of topups as rapidpro
 * more tests, updated temba.dump, add testsuite package

## v0.0.9 (2018-09-14)
 * deal with no locations for org

## v0.0.8 (2018-09-14)
 * clear queuing if there is an error starting task

## v0.0.7 (2018-09-14)
 * fire crons one second after the minute, fix multiple contact fires

## v0.0.6 (2018-09-14)
 * update goreleaser

## v0.0.5 (2018-09-14)
 * full support for simple flows

## v0.0.4 (2018-09-07)
 * remove contact fields for now

## v0.0.3 (2018-09-07)
 * tweak readme

## v0.0.2 (2018-09-07)
 * fix binding
 * queue all messages for contact at once
 * fix broken uuid import

