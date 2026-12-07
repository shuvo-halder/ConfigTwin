# **ConfigTwin — Complete OpenCode Prompt Pack**

**Self-Hosted Edition | Golang | Deployment First | A to Z Development**

এবার তোমাকে Master Prompt থেকে শুরু করে Final Release পর্যন্ত প্রতিটি phase-এর জন্য আলাদা, copy-paste-ready prompt দিচ্ছি।

এমনভাবে prompts তৈরি করছি যাতে OpenCode-এর free model দিয়েও ছোট ছোট ধাপে সম্পূর্ণ project তৈরি করতে পারো এবং নতুন session শুরু করলেও AI আগের কাজ ভুলে না যায়।

## **Project configuration**

| বিষয়              | সিদ্ধান্ত                          |
| ----------------- | ---------------------------------- |
| Project           | ConfigTwin                         |
| Product           | Server Configuration Drift Monitor |
| Edition           | Self-hosted                        |
| Backend           | Golang + Chi                       |
| Frontend          | Go Templates + HTMX                |
| Design            | Tailwind CSS + Lucide              |
| Database          | SQLite                             |
| Agent             | Native Golang                      |
| Deployment        | Docker Compose                     |
| Reverse Proxy     | Caddy                              |
| Supported OS      | Linux AMD64 ও ARM64                |
| Notification      | Telegram + Email                   |
| Development Tool  | OpenCode                           |
| AI API Dependency | None                               |

## **STEP 01 — Project Initialization**

Terminal খুলে project folder তৈরি করো।

```
mkdir configtwin
cd configtwin
git init
opencode
```

এরপর OpenCode-এর Plan mode-এ নিচের Master Prompt দাও।

# **PROMPT 00 — Master Project Instructions**

এটি সম্পূর্ণ project-এর মূল নির্দেশনা। প্রথমবারই দিতে হবে।

```
# CONFIGTWIN — MASTER PROJECT INSTRUCTIONS

## 1. YOUR ROLE

Act as a senior Golang software architect, full-stack
engineer, DevOps engineer, database engineer, UI/UX
designer, QA engineer, and defensive security reviewer.

Your responsibility is to develop ConfigTwin from an
empty repository into a secure, maintainable,
well-tested self-hosted software product.

## 2. PROJECT IDENTITY

Project Name: ConfigTwin
Tagline: Keep Every Server in Sync.
Edition: Self-Hosted
Product Type: Server Configuration Drift Monitoring
Target Market: International
Target Users:
- Hosting providers
- Internet service providers
- DevOps teams
- System administrators
- Automation agencies
- Self-hosted application owners

## 3. PRODUCT OBJECTIVE

Build a centralized monitoring platform that detects
unexpected configuration differences across authorized
Linux servers.

Administrators must be able to:

- Connect multiple Linux servers.
- Organize servers into groups.
- Define approved monitoring profiles.
- Collect safe configuration metadata.
- Create versioned approved baselines.
- Compare multiple servers.
- Detect configuration drift.
- Receive notifications.
- Investigate configuration history.
- Monitor agent connectivity.
- Back up and restore application data.

The product must not expose sensitive server secrets.

## 4. TECHNOLOGY STACK

Use:

Backend: Golang
HTTP Router: Chi
Frontend: Go HTML templates
Dynamic UI: HTMX
CSS: Tailwind CSS
Icons: Lucide
Database: SQLite
SQLite Driver: modernc.org/sqlite
Logging: Go slog
Migrations: Versioned embedded SQL
Deployment: Docker Compose
Reverse Proxy: Caddy
Linux Agent: Native Go executable
Agent Service: systemd
Notifications: SMTP and Telegram Bot API
Version Control: Git
CI/CD: GitHub Actions
Release Management: GoReleaser

Use maintained, compatible, pinned versions.

Avoid unnecessary dependencies.

Do not introduce:
- Kubernetes
- Redis
- PostgreSQL
- Microservices
- Next.js
- External AI APIs
- Node.js production runtime
- Paid third-party services required for core features

Frontend assets may use build-time tools but must
be bundled locally in the production application.

## 5. ARCHITECTURE

Use a modular monolith architecture.

Build two executables:

A. configtwin

Central server responsible for:
- Web dashboard
- REST API
- Authentication
- Database
- Server management
- Configuration snapshots
- Drift detection
- Baselines
- Notifications
- Backup and maintenance

B. configtwin-agent

Lightweight Linux agent responsible for:
- Secure enrollment
- Heartbeats
- Read-only configuration collection
- Approved metadata normalization
- Secure report submission
- Retry and recovery

Agents communicate through outbound HTTPS.

Agents do not expose inbound network services.

Support Linux AMD64 and ARM64.

Central server runs inside Docker Compose.

Support:
- Local development
- Isolated staging
- Production deployment
- Built-in Caddy reverse proxy
- Optional existing external reverse proxy

## 6. CORE FEATURES

Implement:

1. Initial administrator setup
2. Authentication and session management
3. Server registration
4. Secure agent enrollment
5. Agent credential rotation and revocation
6. Server groups
7. Agent heartbeat
8. Server online/offline detection
9. Monitoring profiles
10. Configuration collection
11. Configuration normalization
12. File metadata monitoring
13. Environment key presence monitoring
14. Snapshot management
15. Approved versioned baselines
16. Cross-server comparison
17. Drift detection
18. Drift event management
19. Drift recovery detection
20. Notification system
21. Audit logs
22. Backup and restore
23. Data retention
24. System health
25. Installation and upgrade tooling

## 7. SECURITY BOUNDARIES

This is a defensive, read-only monitoring product.

Only monitor infrastructure explicitly authorized
by its administrator.

Never implement:
- Remote shell
- Remote command execution
- Arbitrary remote file browsing
- Credential extraction
- Automatic configuration modification
- Unrestricted filesystem scanning
- Privilege escalation
- Docker socket access
- Full process environment collection

Agents must run using least-privilege service accounts.

Monitoring paths must be approved locally by the
monitored server administrator.

Central monitoring policies must never override
local security restrictions.

## 8. SECRET PROTECTION

Never transmit or persist:

- Password values
- API keys
- Private keys
- Access tokens
- Raw environment files
- Full process environments
- Unfiltered configuration contents
- Ordinary hashes of secret values

Environment monitoring must report approved key
presence or absence only.

Structured configuration collectors must use explicit
allowlists of typed, non-sensitive fields.

Unknown fields must be excluded by default.

Only fingerprint files explicitly classified as
non-sensitive.

Do not hash sensitive configuration files in full.

Prevent secret leakage through:
- HTTP payloads
- Logs
- Database records
- Notifications
- Error messages
- Debug output
- Frontend responses
- Test artifacts

Never give real production credentials to AI models.

Use synthetic fixtures for development and testing.

## 9. AGENT REQUIREMENTS

Default heartbeat interval: 30 seconds.
Default scan interval: 5 minutes.
Default offline threshold: 120 seconds.

These values must be configurable within safe limits.

Implement:
- TLS certificate verification
- Individually scoped credentials
- HTTP timeouts
- Exponential backoff with jitter
- Bounded retry queues
- Bounded concurrency
- Graceful shutdown
- Report identifiers
- Stale report protection
- Collection status reporting
- File size limits
- Scan duration limits
- Safe path validation

Distinguish:
- File missing
- Permission denied
- Invalid configuration
- Read failure
- Incomplete scan
- Successful scan

Incomplete scans must never be treated as healthy.

## 10. SERVER SECURITY

Implement:
- Argon2id password hashing
- No default administrator password
- Secure session cookies
- CSRF protection
- Session expiry
- Login rate limiting
- Strict API authorization
- Agent identity binding
- Revocable credentials
- Single-use enrollment tokens
- Request body limits
- Input validation
- Parameterized SQL
- Secure error responses
- Security headers
- Administrative audit logging

Run the application container as a non-root user.

Do not expose the application port directly
to the public internet in production.

## 11. DATABASE DESIGN

Use SQLite with:

- Foreign key enforcement
- Versioned migrations
- Appropriate indexes
- Transactions
- Controlled concurrent writes
- Busy timeout
- Consistent backup mechanisms
- Data retention policies

Design the following entities:

users
sessions
servers
server_groups
agent_credentials
enrollment_tokens
monitoring_profiles
monitoring_rules
snapshots
snapshot_items
baselines
baseline_items
drift_events
notification_channels
notification_deliveries
audit_logs
settings

Avoid storing identical full snapshots on every scan.

Use UTC for persisted timestamps.

## 12. DRIFT DETECTION

Implement detection for:

- Modified configuration
- Missing configuration
- Added monitored configuration
- Missing environment key
- Changed file permissions
- Cross-server mismatch
- Collection failure
- Configuration recovery

Use approved versioned baselines.

Support ignored host-specific settings.

Drift events must be deduplicated.

Repeated reports must not create duplicate events.

Protect against stale and out-of-order reports.

Incomplete reports must not resolve active drift.

Do not automatically approve configuration changes.

## 13. UI/UX DESIGN SYSTEM

Create a premium professional DevOps interface.

Design style:
- Modern
- Minimal
- Clean
- Technical
- Responsive
- Accessible
- Consistent

Color palette:

Background: #0B1120
Sidebar: #0F172A
Cards: #111C2E
Borders: #253247
Primary: #3B82F6
Success: #22C55E
Warning: #F59E0B
Danger: #EF4444
Primary Text: #F8FAFC
Secondary Text: #94A3B8

Use status labels alongside colors.

Use consistent typography and spacing.

Avoid excessive gradients and decorative effects.

Support desktop, tablet and mobile.

Dashboard pages:
- Login
- Overview
- Servers
- Server details
- Server groups
- Monitoring profiles
- Baselines
- Configuration comparison
- Drift events
- Notifications
- Audit logs
- Backup management
- System health
- Settings
- About

Every completed page must use real backend data.

Do not create fake functionality.

## 14. BACKUP AND RETENTION

Implement consistent SQLite backups.

Provide:
- Automatic daily backup
- Manual backup
- Backup integrity verification
- Restore procedure
- Configurable retention
- Storage monitoring
- History cleanup

Initial retention defaults:

Snapshots: 30 days
Drift events: 90 days
Audit logs: 90 days
Backups: 7 daily and 4 weekly

Never delete an active baseline or required references
during automatic cleanup.

## 15. DEPLOYMENT REQUIREMENTS

Create:
- Multi-stage Dockerfile
- Development Compose configuration
- Production Compose configuration
- Caddy configuration
- Persistent database storage
- Protected secret files
- Health checks
- Readiness checks
- Agent systemd unit
- Installation script
- Upgrade script
- Backup script
- Restore script
- Safe uninstall script

Installers must be idempotent.

Production releases must use pinned versions.

Do not use unverified latest images.

Uninstall must preserve user data by default.

Upgrades must include backup and recovery plans.

## 16. DEVELOPMENT PHASES

Phase 00: Deployment Foundation
Phase 01: Backend Foundation
Phase 02: Server Management
Phase 03: Linux Agent
Phase 04: Configuration Collection
Phase 05: Drift Detection Engine
Phase 06: Web Dashboard
Phase 07: Notification Engine
Phase 08: Backup and Maintenance
Phase 09: Security Hardening
Phase 10: Testing and Optimization
Phase 11: Installation and Release
Phase 12: Production Deployment
Phase 13: Documentation and Launch

Complete one phase at a time.

Do not implement future phases without instruction.

## 17. AI DEVELOPMENT RULES

I am using OpenCode primarily with free AI models.

Therefore:

- Work in small, manageable tasks.
- Keep repository instructions concise.
- Read existing code before modifying it.
- Never rebuild working modules without justification.
- Avoid unrelated changes.
- Preserve backward compatibility where practical.
- Never invent test results.
- Never hide errors.
- Never mark incomplete work as complete.
- Never use mock data as real production functionality.
- Fix root causes rather than suppressing errors.
- Do not disable tests to make builds pass.
- Do not remove security controls to solve bugs.
- Do not run destructive commands without approval.
- Do not access production infrastructure.

Before implementation:
1. Inspect current repository.
2. Read AGENTS.md.
3. Read docs/PROGRESS.md.
4. Identify dependencies.
5. Prepare a small implementation plan.

After implementation:
1. Format changed code.
2. Run applicable tests.
3. Fix discovered problems.
4. Review the diff.
5. Update documentation.
6. Report actual results.

## 18. REQUIRED DOCUMENTATION

Create and maintain:

AGENTS.md
README.md
docs/PRD.md
docs/ARCHITECTURE.md
docs/DATABASE.md
docs/API.md
docs/SECURITY.md
docs/ROADMAP.md
docs/PROGRESS.md
docs/DECISIONS.md
docs/DEPLOYMENT.md
docs/TESTING.md
docs/TROUBLESHOOTING.md

PROGRESS.md must record:

- Current phase
- Completed tasks
- Pending tasks
- Files changed
- Test commands executed
- Actual test results
- Known problems
- Security findings
- Technical decisions
- Next action

## 19. PERFORMANCE TARGETS

Initial engineering targets:

Agent RAM: Below 30 MB
Agent Average CPU: Below 1%
Agent Binary: Below 20 MB
Initial Load Test: 100 simulated agents
Dashboard Response: Below 500 ms under defined load

These are engineering targets, not verified claims.

Measure and document actual results.

## 20. FIRST TASK

You are currently in the planning stage.

Do not implement application code.

Inspect the current workspace and prepare:

1. Complete product requirements.
2. Final architecture.
3. Repository structure.
4. Database design.
5. Agent communication protocol.
6. Security threat model.
7. Deployment architecture.
8. Dependency selection.
9. Phase-by-phase implementation plan.
10. Acceptance criteria for every phase.
11. Testing strategy.
12. Backup and recovery strategy.

Propose the contents of AGENTS.md and all required
planning documents.

If operating in read-only Plan mode, present the
proposed documents without editing the filesystem.

Wait for the user to authorize Build mode before
creating files or implementing Phase 00.

Do not begin Phase 00 yet.
```

Master Prompt দেওয়ার পর OpenCode যে architecture তৈরি করবে সেটি review করবে। এরপর Build mode-এ গিয়ে নিচের prompts ক্রমানুসারে ব্যবহার করবে।

# **PROMPT 01 — Phase 00: Deployment Foundation**

এই phase-এ কোনো বড় functionality বানানো হবে না। প্রথমে project-এর deployment environment প্রস্তুত হবে।

```
# PHASE 00 — DEPLOYMENT FOUNDATION

Read the approved master project instructions and
inspect the current repository.

Create the approved planning documents and AGENTS.md
if they do not already exist.

Implement Phase 00 only.

## OBJECTIVE

Create a working deployment foundation before
implementing business functionality.

## TASKS

1. Initialize the Golang module.
2. Create the approved repository directory structure.
3. Create a minimal Go HTTP application.
4. Implement /healthz and /readyz endpoints.
5. Implement basic configuration loading.
6. Implement structured slog logging.
7. Implement graceful application shutdown.
8. Create a multi-stage Dockerfile.
9. Create compose.yaml.
10. Create compose.dev.yaml.
11. Create compose.prod.yaml.
12. Create a Caddyfile template.
13. Create persistent application storage.
14. Create .env.example.
15. Create .gitignore and .dockerignore.
16. Create a Makefile.
17. Create initial CI checks.
18. Document development and staging setup.

## DEPLOYMENT REQUIREMENTS

- Run the application container as non-root.
- Keep development ports bound to localhost.
- Do not expose unauthenticated services publicly.
- Support a built-in or existing reverse proxy.
- Persist application data across restarts.
- Pin compatible dependency and image versions.
- Add container health checks.
- Configure log rotation.
- Provide appropriate resource limits.
- Never mount the Docker socket.
- Never commit secret files.

## VERIFICATION

Run where supported:

go fmt ./...
go vet ./...
go test ./...
go build ./...
docker compose config
docker compose build

Start the development stack locally if Docker
is available.

Verify:
- Container starts successfully.
- Health endpoint responds.
- Graceful shutdown works.
- Persistent storage survives container restart.
- Development services are not publicly exposed.

If Docker is unavailable, record the limitation.
Do not claim Docker tests passed without running them.

## DELIVERABLES

- Working Go application skeleton
- Docker deployment foundation
- Project documentation
- Local smoke tests
- Updated docs/PROGRESS.md

Do not implement authentication or future phases.

Stop after Phase 00 verification.
```

**Expected result:** Docker container-এর মধ্যে basic ConfigTwin application চলবে।

# **PROMPT 02 — Phase 01: Backend Foundation**

```
# PHASE 01 — CORE BACKEND FOUNDATION

Read AGENTS.md, docs/ARCHITECTURE.md,
docs/SECURITY.md and docs/PROGRESS.md.

Verify Phase 00 before implementing Phase 01.

Preserve the working deployment foundation.

## OBJECTIVE

Build a secure and maintainable Golang backend
with persistent SQLite storage.

## TASKS

1. Implement the Chi HTTP router.
2. Implement the application configuration package.
3. Implement SQLite database connection management.
4. Implement versioned embedded SQL migrations.
5. Enable foreign key enforcement.
6. Configure safe SQLite concurrency and busy timeout.
7. Create database repositories.
8. Implement initial administrator creation through CLI.
9. Implement Argon2id password hashing.
10. Implement login and logout.
11. Implement server-side sessions.
12. Implement session expiration and revocation.
13. Implement CSRF protection.
14. Implement login rate limiting.
15. Implement authentication middleware.
16. Implement secure error handling.
17. Implement request validation.
18. Implement basic administrative audit logging.
19. Update health and readiness checks.
20. Create a functional minimal login page.

## SECURITY REQUIREMENTS

- No default credentials.
- Read initial passwords through a protected mechanism,
  not command-line arguments or committed files.
- Never log passwords or session tokens.
- Rotate session identifiers after login.
- Use Secure, HttpOnly and appropriate SameSite cookies.
- Enforce authorization on protected routes.
- Use parameterized SQL.
- Add HTTP request size limits and timeouts.
- Validate trusted reverse proxy configuration.

Use a clearly isolated development configuration
when local HTTPS is unavailable.

## TESTING

Test:
- Initial administrator creation.
- Duplicate administrator handling.
- Correct and incorrect passwords.
- Session creation and expiration.
- Logout and session revocation.
- Unauthorized route access.
- CSRF rejection.
- Login rate limiting.
- Database migration idempotency.
- Database persistence.

Run applicable Go verification commands.

Update:
docs/DATABASE.md
docs/API.md
docs/SECURITY.md
docs/PROGRESS.md

Report actual test results.

Stop after Phase 01 verification.
```

**Expected result:** ConfigTwin-এর secure login এবং database functionality সম্পূর্ণ হবে।

# **PROMPT 03 — Phase 02: Server Management & Enrollment**

```
# PHASE 02 — SERVER MANAGEMENT AND ENROLLMENT

Read all relevant project documents.

Inspect existing database, authentication,
HTTP routing and audit logging implementations.

Implement Phase 02 only.

## OBJECTIVE

Allow administrators to register and securely
manage authorized Linux monitoring servers.

## TASKS

Create server management functionality for:

- Create server
- Edit server
- Archive server
- Server details
- Server list
- Server search
- Server filtering
- Server groups
- Group assignment
- Agent version
- Operating system
- Architecture
- Last seen
- Connectivity status

Implement secure enrollment:

1. Administrator creates a server record.
2. Generate a cryptographically random,
   short-lived enrollment token.
3. Store only a secure token verifier.
4. Display the token once.
5. Allow one successful enrollment.
6. Issue an individually scoped agent credential.
7. Bind the credential to the enrolled server.
8. Support credential rotation and revocation.
9. Record enrollment and administrative changes
   in the audit log.

## API

Implement documented API routes for:

POST /api/v1/agents/enroll
GET  /api/v1/servers
POST /api/v1/servers

Implement additional required server and group
management routes consistently.

Separate administrator authentication from
agent authentication.

Agent credentials must never grant admin access
or access to other server records.

## SECURITY

- Enforce token expiry.
- Prevent enrollment token reuse.
- Make token consumption transactional.
- Never trust client-supplied server identity alone.
- Never place credentials in URLs.
- Never log raw tokens.
- Revoke credentials when servers are archived.
- Validate and authorize every management action.

## TESTING

Test:
- Server CRUD operations.
- Server group assignment.
- Successful enrollment.
- Expired enrollment token.
- Reused enrollment token.
- Concurrent enrollment attempts.
- Invalid agent credential.
- Credential rotation.
- Credential revocation.
- Cross-server access rejection.
- Agent access to admin route rejection.

Update database migrations, API documentation,
security documentation and PROGRESS.md.

Do not implement actual Linux configuration
collection in this phase.

Stop after successful verification.
```

**Expected result:** Dashboard থেকে server register করা ও নিরাপদ agent enrollment করা যাবে।

# **PROMPT 04 — Phase 03: Golang Linux Agent**

এটি ConfigTwin-এর core module। এই phase-এ free model একবারে সব করতে না পারলে enrollment, heartbeat ও report transport আলাদা task হিসেবে চালাবে।

```
# PHASE 03 — NATIVE GOLANG LINUX AGENT

Read AGENTS.md, docs/ARCHITECTURE.md,
docs/API.md, docs/SECURITY.md and docs/PROGRESS.md.

Review the existing server enrollment implementation.

Implement Phase 03 only.

## OBJECTIVE

Build an independent, lightweight, read-only
Linux monitoring agent.

## EXECUTABLE

Name: configtwin-agent

Supported platforms:
- Linux AMD64
- Linux ARM64

## TASKS

1. Create the agent CLI application.
2. Implement version reporting.
3. Implement local configuration loading.
4. Implement secure enrollment.
5. Store agent credentials in protected local files.
6. Implement authenticated HTTPS communication.
7. Implement heartbeat reporting.
8. Implement safe system metadata reporting.
9. Implement server-side heartbeat processing.
10. Implement online/offline detection.
11. Implement configurable scan scheduling.
12. Implement bounded retry queues.
13. Implement exponential backoff with jitter.
14. Implement graceful shutdown.
15. Implement network failure recovery.
16. Create a least-privilege systemd service template.
17. Create isolated agent test fixtures.

## HEARTBEAT

Default interval: 30 seconds.

Report only:
- Agent identifier
- Agent version
- Hostname
- Operating system
- Architecture
- Safe collection status
- Heartbeat timestamp

Do not collect unnecessary host information.

## REPORT PROTOCOL

Use versioned request schemas.

Every report must have a unique identifier.

Define a durable report ordering mechanism that
remains correct across agent restarts.

Do not rely exclusively on the agent's clock.

Reject invalid, duplicated or stale reports.

## SECURITY

- Always validate TLS certificates.
- Never silently disable TLS verification.
- Do not accept remote commands.
- Do not implement remote shell access.
- Do not require unrestricted root access.
- Do not access Docker sockets.
- Do not collect full process environments.
- Respect administrator-controlled local policies.
- Bound memory usage, concurrency and queue size.

## TESTING

Use a mock HTTPS server and isolated environments.

Test:
- Enrollment.
- Heartbeat authentication.
- Invalid credentials.
- Revoked credentials.
- TLS validation failure.
- Network disconnection.
- Retry and recovery.
- Bounded queues.
- Graceful shutdown.
- Agent restart.
- Offline detection.
- Duplicate report rejection.

Build Linux AMD64 and ARM64 binaries.

Record measured binary size.

Do not claim resource usage targets are achieved
until actual measurements are completed.

Update documentation and PROGRESS.md.

Stop after Phase 03 verification.
```

**Expected result:** Linux server-এ agent চালু করলে সেটি central ConfigTwin server-এর সঙ্গে connect হবে এবং online/offline status দেখাবে।

# **PROMPT 05 — Phase 04: Configuration Collection Engine**

```
# PHASE 04 — CONFIGURATION COLLECTION ENGINE

Read all existing agent, API, database and
security documentation.

Review Phase 03 implementation and tests.

Implement Phase 04 only.

## OBJECTIVE

Collect explicitly authorized, non-sensitive
configuration information without exposing secrets.

## COLLECTORS

Implement modular collectors for:

1. File existence
2. File permissions
3. Explicitly non-sensitive file fingerprints
4. Approved JSON fields
5. Approved YAML fields
6. Approved environment key presence
7. Approved Docker Compose fields
8. Basic Nginx configuration checks
9. Basic Caddy configuration checks
10. Basic systemd configuration checks

For formats without a reliable safe parser,
limit support to approved metadata or explicitly
non-sensitive file fingerprinting.

Document all format limitations.

## MONITORING PROFILES

Support:
- Profile name
- Description
- Rule identifier
- Rule type
- Scan interval
- Required setting
- Approved local path reference
- Approved field names
- Expected field types
- Ignored host-specific fields
- Profile version

Central profiles may select locally approved
rules but cannot expand local filesystem access.

## NORMALIZATION

Implement deterministic normalization.

Handle:
- JSON and YAML field ordering
- Boolean values
- Numeric values
- Approved arrays
- Missing fields
- Invalid files
- Explicitly ignored fields

Preserve order-sensitive values.

Do not normalize semantically different
configurations into the same result.

## SECRET PROTECTION

Unknown fields must be excluded by default.

Environment values must never leave the agent.

Report environment keys as:
- Present
- Missing
- Unknown
- Collection error

Clearly distinguish file-based presence from
actual running application configuration.

Never fingerprint a sensitive raw file.

Do not upload raw configuration files.

Use only explicitly approved and validated
non-sensitive values in reports.

## FILE SECURITY

- Enforce local path allowlists.
- Prevent path traversal.
- Handle symbolic links safely.
- Prevent path resolution outside approved roots.
- Avoid time-of-check/time-of-use path races.
- Reject devices, sockets, FIFOs and unsupported files.
- Limit file size and parsing depth.
- Bound CPU time and memory usage.
- Do not perform unrestricted recursive scanning.

## SNAPSHOT STORAGE

Implement:
- Versioned snapshot schema
- Snapshot identifiers
- Safe configuration items
- Collection status per item
- Snapshot deduplication
- Snapshot ingestion validation

## TESTING

Test using synthetic fixtures:

- JSON and YAML normalization.
- Missing files.
- Missing environment keys.
- Permission errors.
- Invalid documents.
- Large file rejection.
- Unsafe path rejection.
- Symbolic link handling.
- Deterministic fingerprints.
- Duplicate snapshots.
- Incomplete snapshots.
- Secret leakage regression tests.

Verify that synthetic secrets do not appear
in reports, logs, database records or errors.

Update documentation and PROGRESS.md.

Stop after Phase 04 verification.
```

**Expected result:** ConfigTwin অনুমোদিত configuration scan করে safe snapshot তৈরি ও database-এ সংরক্ষণ করতে পারবে।

# **PROMPT 06 — Phase 05: Drift Detection Engine**

এই module-টাই ConfigTwin-এর মূল selling point। প্রয়োজনে এখানে strong reasoning model ব্যবহার করতে পারো।

```
# PHASE 05 — CONFIGURATION DRIFT DETECTION ENGINE

Read the current architecture, database schema,
agent report protocol and security documentation.

Inspect existing configuration snapshots.

Implement Phase 05 only.

## OBJECTIVE

Build a deterministic configuration comparison
and drift detection engine.

## BASELINE MANAGEMENT

Implement:
- Create baseline from an approved snapshot.
- Assign baseline to a server group.
- Explicit administrator approval.
- Versioned baseline history.
- Baseline activation.
- Baseline retirement.
- Audited baseline changes.
- Comparison against an active baseline.

Reject incomplete snapshots when creating
a healthy baseline.

Do not silently overwrite previous baselines.

## DRIFT TYPES

Support:

- Configuration added
- Configuration modified
- Configuration missing
- Required environment key missing
- File permission changed
- Cross-server mismatch
- Collection failure
- Configuration recovered

## COMPARISON ENGINE

Implement:
- Snapshot-to-baseline comparison.
- Server-to-server comparison.
- Server group comparison.
- Approved ignored fields.
- Type-aware comparisons.
- Deterministic result ordering.
- Missing vs unknown state separation.
- Monitoring profile compatibility checks.

Compare only compatible profile versions.

Missing or incompatible data must be unknown,
not an automatic configuration mismatch.

## EVENT LIFECYCLE

Support:

OPEN
ACKNOWLEDGED
RESOLVED

Track:
- First detected
- Last detected
- Resolution time
- Severity
- Server
- Rule identifier
- Baseline version
- Safe expected state
- Safe observed state
- Acknowledgement information

Maintain event identity across repeated reports.

Do not create duplicate events for the same
active drift condition.

A recurring drift after resolution must create
a new event linked to prior history.

## CONSISTENCY

- Process reports transactionally.
- Prevent stale reports from replacing current state.
- Make report processing idempotent.
- Prevent duplicate events during concurrency.
- Do not resolve drift using incomplete reports.
- Do not automatically approve changes.
- Preserve historical baseline references.

## TESTING

Create table-driven tests for:
- Identical configuration.
- Modified value.
- Missing required key.
- Added monitored item.
- File permission differences.
- Ignored host-specific fields.
- Collection errors.
- Incomplete snapshot.
- Duplicate reports.
- Out-of-order reports.
- Concurrent report processing.
- Baseline version changes.
- Drift acknowledgement.
- Drift resolution.
- Recurring drift.

Include integration tests with multiple
simulated monitoring agents.

Run race detection where supported.

Update architecture, database, API documentation
and PROGRESS.md.

Stop after Phase 05 verification.
```

**Expected result:** একাধিক server-এর configuration-এর মধ্যে পার্থক্য থাকলে ConfigTwin সেটি স্বয়ংক্রিয়ভাবে শনাক্ত করবে।

# **PROMPT 07 — Phase 06: Premium Web Dashboard**

এই prompt-এ complete frontend design ও backend integration করা হবে।

## **ConfigTwin**

Overview

Servers

Baselines

Drift Events

Settings

# **Infrastructure Overview**

Configuration health across your infrastructure

Total servers

# **24**

In sync

# **20**

Drift detected

# **3**

Offline

# **1**

**Configuration activity**

Last 7 days

**Connected servers**

automation-prod-01

In sync

automation-prod-02

Drift detected

web-server-01

In sync

backup-server-01

Offline

Proposed interface · Demo data

```
# PHASE 06 — PREMIUM WEB DASHBOARD

Read all existing project documentation and
inspect implemented backend services.

Implement Phase 06 only.

## OBJECTIVE

Create a complete, premium, responsive
DevOps monitoring dashboard.

## FRONTEND STACK

- Go HTML templates
- HTMX
- Tailwind CSS
- Lucide icons
- Minimal vanilla JavaScript where necessary
- Locally bundled frontend assets

No React or Next.js.
No external CDN dependency.
No Node.js production runtime.

## DESIGN SYSTEM

Background: #0B1120
Sidebar: #0F172A
Cards: #111C2E
Borders: #253247
Primary: #3B82F6
Success: #22C55E
Warning: #F59E0B
Danger: #EF4444
Text: #F8FAFC
Muted Text: #94A3B8

Create:
- Reusable navigation
- Sidebar
- Header
- Breadcrumbs
- Metric cards
- Status indicators
- Tables
- Forms
- Dialogs
- Toast messages
- Pagination
- Empty states
- Loading states
- Error states
- Accessible confirmation dialogs

Keep the visual design professional and minimal.

## PAGE 1: LOGIN

- ConfigTwin branding
- Username and password fields
- Validation
- Secure error handling
- Responsive layout

## PAGE 2: OVERVIEW

Display real database metrics:
- Total servers
- Online servers
- Offline servers
- Healthy servers
- Servers with drift
- Unknown configuration status
- Active drift events
- Recent activity
- Drift activity chart

Connectivity and configuration health must
remain distinct status dimensions.

## PAGE 3: SERVERS

- Search
- Filter
- Sorting
- Pagination
- Register server
- Edit server
- Archive server
- Group assignment
- Connection status
- Last heartbeat

## PAGE 4: SERVER DETAILS

- Server metadata
- Agent version
- Connection history
- Monitoring profile
- Latest snapshot
- Active drift events
- Configuration history
- Credential rotation controls

## PAGE 5: SERVER GROUPS

- Create group
- Edit group
- Assign servers
- Assign approved baseline
- Group health overview

## PAGE 6: MONITORING PROFILES

- Profile management
- Version history
- Rule management
- Approved field configuration
- Local policy compatibility status

Never expose controls that bypass agent
local monitoring restrictions.

## PAGE 7: BASELINES

- Baseline list
- Create from eligible snapshot
- Preview differences
- Explicit approval
- Baseline version history

## PAGE 8: COMPARISON

Implement a side-by-side comparison table.

Show:
- Configuration item
- Approved expected state
- Server observed state
- Match or mismatch
- Missing state
- Unknown state
- Collection error

Support comparing compatible servers.

## PAGE 9: DRIFT EVENTS

- Active events
- Acknowledged events
- Resolved events
- Severity filters
- Server filters
- Date filters
- Event details
- Acknowledge action

## PAGE 10: AUDIT LOGS

- Administrative actions
- Timestamp
- Actor
- Resource
- Action type
- Pagination

## PAGE 11: SETTINGS

Implement only settings supported by the backend.

Reserve notification and backup pages for
their implementation phases.

Do not create fake functional controls.

## PAGE 12: SYSTEM HEALTH AND ABOUT

- Application version
- Database health
- Storage usage
- Agent protocol version
- Runtime information safe for administrators

## ACCESSIBILITY

- Keyboard navigation
- Visible focus states
- Accessible form labels
- Sufficient contrast
- Status text alongside color
- Mobile-responsive layouts

## SECURITY

- Automatic HTML escaping.
- CSRF protection on modifying requests.
- Strict authorization for every page and action.
- No sensitive values in HTML or frontend responses.
- Do not trust hidden form fields for authorization.

## TESTING

Test all implemented page routes and actions.

Verify:
- Real data integration.
- Empty states.
- Form validation.
- Unauthorized access rejection.
- Search and pagination.
- Desktop and mobile rendering.
- HTMX error handling.

Use browser-based smoke tests if available.

Do not claim visual verification without
actually inspecting rendered pages.

Update PROGRESS.md and UI documentation.

Stop after Phase 06 verification.
```

**Expected result:** সম্পূর্ণ professional dashboard থাকবে, যেখান থেকে core monitoring functionality পরিচালনা করা যাবে।

# **PROMPT 08 — Phase 07: Notification Engine**

```
# PHASE 07 — NOTIFICATION AND ALERT ENGINE

Read the existing drift engine, server management,
scheduler and security implementation.

Implement Phase 07 only.

## OBJECTIVE

Deliver reliable notifications when monitored
servers experience configuration drift or
connectivity problems.

## CHANNELS

Implement:
1. Telegram Bot API
2. SMTP email

Use standard secure transport mechanisms.

## NOTIFICATION EVENTS

- Configuration drift detected
- Required environment key missing
- File permission changed
- Server offline
- Server recovered
- Collection failure
- Drift resolved

## TASKS

1. Create notification channel storage.
2. Create protected channel credential storage.
3. Create notification policy management.
4. Implement server and group targeting.
5. Implement severity filtering.
6. Implement persistent notification outbox.
7. Implement bounded delivery workers.
8. Implement retry with exponential backoff.
9. Implement alert cooldown.
10. Implement event deduplication.
11. Implement notification delivery history.
12. Implement test notification functionality.
13. Implement configurable quiet hours.
14. Integrate notification settings into dashboard.

Store integration credentials separately from
collected monitoring configuration.

Protect encryption keys outside the database.

Never display stored credentials back to the user.

## RELIABILITY

Persist notification jobs before delivery.

Notification failure must not block monitoring.

Prevent repeated scans from creating alert storms.

Document possible duplicate deliveries when
external providers do not support idempotency.

Limit retry attempts and record terminal failures.

## SECURITY

- Never include collected secrets in alerts.
- Validate notification recipients.
- Enforce TLS for SMTP.
- Do not disable certificate verification.
- Restrict provider URLs and network destinations
  according to administrator-controlled policy.
- Prevent unsafe arbitrary webhook requests.
- Redact credentials from errors and logs.

## TESTING

Use mock Telegram and SMTP services.

Test:
- Notification creation.
- Successful delivery.
- Delivery failure.
- Retry limits.
- Cooldown.
- Duplicate events.
- Offline and recovery alerts.
- Quiet hours.
- Application restart recovery.
- Secret redaction.

Real external notifications require separately
configured test credentials and user authorization.

Update API, security and deployment documentation.

Update PROGRESS.md.

Stop after Phase 07 verification.
```

**Expected result:** Server offline বা configuration change হলে Telegram এবং Email alert পাওয়া যাবে।

# **PROMPT 09 — Phase 08: Backup, Restore & Maintenance**

```
# PHASE 08 — BACKUP AND MAINTENANCE

Read the database architecture, migrations,
scheduler and security documentation.

Implement Phase 08 only.

## OBJECTIVE

Make ConfigTwin recoverable, maintainable and
safe for long-running self-hosted operation.

## BACKUP FEATURES

Implement:
- Automatic daily database backup
- Manual backup
- Consistent SQLite backup mechanism
- Backup integrity verification
- Backup metadata
- Backup retention
- Backup status history
- Backup failure reporting
- Documented restore procedure

Do not copy a live SQLite database file blindly.

Use a supported consistent backup mechanism.

## RETENTION DEFAULTS

Snapshots: 30 days
Drift events: 90 days
Audit logs: 90 days
Daily backups: 7
Weekly backups: 4

All retention values must be configurable
within documented safe limits.

Never delete:
- Active baselines
- Required baseline references
- Open drift events
- Required current snapshots
- Data needed by pending notifications

## MAINTENANCE

Implement:
- Expired session cleanup
- Expired enrollment token cleanup
- Snapshot cleanup
- Historical event cleanup
- Notification history cleanup
- Storage usage monitoring
- Scheduler status
- Backup scheduling
- Maintenance logs

Use controlled transactions and bounded jobs.

Do not perform unbounded database maintenance
during normal request handling.

## DASHBOARD

Create:
- Backup management page
- Backup history
- Last successful backup
- Next scheduled backup
- Storage utilization
- Backup download with strict authorization
- Retention settings

Restore must use a documented maintenance
workflow with explicit operator confirmation.

Do not overwrite the active database while
the application is using it.

## SECURITY

Protect all backup files.

Include a documented recovery procedure for
application encryption keys and protected
configuration files.

Keep recovery secrets separately secured.

Prevent path traversal through backup filenames.

Require authorization for backup downloads.

## TESTING

Test:
- Successful backup.
- Backup during database activity.
- Integrity verification.
- Restore into an isolated environment.
- Restored database migrations.
- Retention rules.
- Active baseline preservation.
- Failed backup reporting.
- Unauthorized backup access rejection.
- Interrupted maintenance recovery.

Measure backup and restore behavior.

Update BACKUP_RESTORE.md, DEPLOYMENT.md
and PROGRESS.md.

Stop after Phase 08 verification.
```

**Expected result:** ConfigTwin-এর database backup, restore এবং automatic maintenance ব্যবস্থা তৈরি হবে।

# **PROMPT 10 — Phase 09: Security Hardening & Audit**

এই phase বাদ দেওয়া যাবে না। কারণ ConfigTwin server configuration নিয়ে কাজ করবে।

```
# PHASE 09 — DEFENSIVE SECURITY AUDIT

Act as a defensive application security reviewer.

Read docs/SECURITY.md and inspect the complete
existing ConfigTwin implementation.

Perform security review only against the local
repository and isolated test environments.

Do not test third-party or production systems.

## OBJECTIVE

Identify and correct security weaknesses before
release.

## AUDIT SCOPE

Review:

1. Administrator authentication
2. Password hashing
3. Session management
4. CSRF protection
5. Authorization
6. Agent enrollment
7. Agent credential storage
8. Credential rotation
9. Credential revocation
10. Agent identity binding
11. Report replay and ordering protection
12. SQL query safety
13. HTML output escaping
14. Request validation
15. Rate limits
16. HTTP timeouts
17. TLS configuration
18. Secret protection
19. File collection restrictions
20. Symlink and filesystem safety
21. Notification destination restrictions
22. Backup protection
23. Container permissions
24. systemd service restrictions
25. Dependency security
26. CI/CD permissions
27. Log redaction
28. Resource exhaustion protection

## REQUIREMENTS

Verify that:
- Agents cannot access administrator routes.
- One agent cannot impersonate another agent.
- Expired enrollment tokens cannot be reused.
- Revoked credentials are rejected.
- Central policies cannot override local path limits.
- Incomplete scans are not marked healthy.
- Secret values never enter monitoring payloads.
- Raw sensitive configuration is not transmitted.
- Backup files are not publicly accessible.
- Public health endpoints reveal minimal information.
- No remote command execution capability exists.

## DEPENDENCY REVIEW

Run supported dependency vulnerability checks.

Use govulncheck for Go dependencies.

Review container image and frontend dependency
security using available tools.

Do not add unnecessary security tooling
to the production runtime.

## REPORT

Create docs/SECURITY_AUDIT.md.

For every finding record:
- Finding ID
- Severity
- Affected component
- Description
- Evidence from authorized local testing
- Recommended remediation
- Remediation status
- Verification result

Do not invent vulnerabilities or test results.

Fix confirmed issues while preserving
working functionality.

Add regression tests for every significant fix.

## RELEASE GATE

Unresolved critical or high-risk findings
must block production release.

Document lower-risk unresolved issues.

An AI-generated audit is not a substitute
for independent security assessment.

Update PROGRESS.md.

Stop after security review and verification.
```

**Expected result:** ConfigTwin-এর security weaknesses চিহ্নিত ও সংশোধন করা হবে। Independent security review-এর প্রয়োজন থাকলে সেটিও document হবে।

# **PROMPT 11 — Phase 10: Testing & Performance Optimization**

```
# PHASE 10 — QA, RELIABILITY AND PERFORMANCE

Act as a senior software QA and Go performance
engineer.

Read docs/TESTING.md, docs/SECURITY_AUDIT.md
and docs/PROGRESS.md.

Implement Phase 10 only.

## OBJECTIVE

Verify the complete ConfigTwin workflow and
measure actual reliability and performance.

## TEST ENVIRONMENT

Create isolated development fixtures representing:

- Healthy Linux server
- Server with configuration drift
- Server with missing configuration
- Server with collection errors
- Offline server

Use synthetic credentials and configuration.

Never use live customer infrastructure.

## END-TO-END SCENARIO

1. Start ConfigTwin.
2. Create administrator.
3. Log in.
4. Register simulated servers.
5. Enroll agents.
6. Receive heartbeats.
7. Receive configuration snapshots.
8. Create approved baseline.
9. Change a synthetic monitored setting.
10. Detect drift.
11. Deliver mock notification.
12. Acknowledge drift.
13. Restore expected synthetic configuration.
14. Verify drift resolution.
15. Simulate agent disconnect.
16. Verify offline detection.
17. Reconnect agent.
18. Verify recovery.
19. Create backup.
20. Restore backup into isolated environment.

## AUTOMATED CHECKS

Run applicable commands:

go fmt ./...
go vet ./...
go test ./...
go test -race ./...
go build ./...
govulncheck ./...

Run integration and browser tests.

Report exact commands, exit status and failures.

## LOAD TEST

Use a local simulator with:
- 10 agents
- 25 agents
- 50 agents
- 100 agents

Test heartbeat and snapshot ingestion.

Measure:
- Application CPU
- Application RAM
- Agent CPU
- Agent RAM
- API response latency
- Dashboard response latency
- SQLite write latency
- Database growth
- Notification queue behavior
- Error rates

Document hardware and workload conditions.

## ENGINEERING TARGETS

Agent RAM: Below 30 MB
Agent average CPU: Below 1%
Agent binary: Below 20 MB
Dashboard response: Below 500 ms under defined load

These are goals, not mandatory fabricated results.

## OPTIMIZATION RULES

- Profile before optimizing.
- Fix measured bottlenecks.
- Avoid premature complexity.
- Preserve correctness and security.
- Keep resource use bounded.
- Do not remove validation to improve benchmarks.
- Do not weaken authentication.
- Do not skip failing tests.

## DELIVERABLES

Create:
docs/QA_REPORT.md
docs/PERFORMANCE_REPORT.md
docs/KNOWN_ISSUES.md

Record actual benchmark measurements.

Update PROGRESS.md.

Stop after verification.
```

**Expected result:** সম্পূর্ণ system integration test হবে এবং কতগুলো server পর্যন্ত বাস্তবে handle করতে পারে, তার measured report পাওয়া যাবে।

# **PROMPT 12 — Phase 11: Installer, Updater & Release System**

এই phase শেষ হলে ConfigTwin অন্য user-দের জন্য installable software হিসেবে release করার প্রস্তুতি সম্পন্ন হবে।

```
# PHASE 11 — INSTALLATION AND RELEASE ENGINEERING

Read all architecture, deployment, QA and
security documentation.

Implement Phase 11 only.

## OBJECTIVE

Package ConfigTwin as a versioned, installable
self-hosted software product.

## CENTRAL SERVER PACKAGE

Create:

release/
  compose.yaml
  Caddyfile
  .env.example
  install.sh
  update.sh
  backup.sh
  restore.sh
  uninstall.sh
  README.md

## AGENT PACKAGES

Build:

configtwin-agent-linux-amd64
configtwin-agent-linux-arm64

Provide:
- Version information
- Configuration example
- systemd service unit
- Installation instructions
- Upgrade instructions
- Uninstall instructions

## INSTALLER REQUIREMENTS

The central installer must:
- Validate supported Linux environment.
- Check required dependencies.
- Check available storage.
- Detect port conflicts.
- Prepare protected application directories.
- Prepare persistent storage.
- Configure the selected reverse proxy mode.
- Generate required application secrets securely.
- Start the approved versioned Compose deployment.
- Guide initial administrator creation.
- Verify application health.

Do not silently modify unrelated system services.

Do not disable existing firewalls or security controls.

Do not overwrite an existing reverse proxy.

Do not execute unverified downloaded scripts.

## AGENT INSTALLER

The agent installer must:
- Validate supported architecture.
- Verify release artifact integrity.
- Create a dedicated restricted service account.
- Install the approved agent binary.
- Create protected configuration directories.
- Install the systemd unit.
- Provide secure enrollment instructions.

Do not automatically grant unrestricted root access
or broad filesystem read permissions.

## UPDATE SYSTEM

Implement:
- Current version detection
- Target version validation
- Pre-upgrade health checks
- Verified database backup
- Configuration backup
- Migration compatibility checks
- Pinned image or binary replacement
- Post-upgrade health checks
- Documented recovery procedure

Do not promise automatic rollback across
incompatible database migrations.

## UNINSTALL SYSTEM

Require explicit confirmation.

Preserve databases, configuration files and
backups by default.

Offer data removal only as a separately
confirmed destructive operation.

## CI/CD

Create GitHub Actions workflows for:

- Go formatting checks
- Unit tests
- Integration tests
- Race detection
- Vulnerability checks
- Linux AMD64 builds
- Linux ARM64 builds
- Versioned Docker image builds
- Release artifacts
- SHA-256 checksums
- Software bill of materials
- Release notes

Use least-privilege CI permissions.

Protect release credentials.

Pin action versions appropriately.

Use authenticated release distribution and
document artifact verification.

## TESTING

Verify in clean isolated Linux environments:

- Fresh installation.
- Repeated installation.
- Agent installation.
- Upgrade.
- Failed upgrade recovery.
- Backup and restore.
- Safe uninstall.
- Installation documentation.

Do not publish public releases without
explicit user authorization.

Update documentation and PROGRESS.md.

Stop after Phase 11 verification.
```

**Expected result:** ConfigTwin-এর versioned Docker image, agent binaries, installation scripts এবং GitHub release workflow প্রস্তুত হবে।

# **PROMPT 13 — Phase 12: Production Deployment**

এই prompt দেওয়ার আগে staging environment-এর সব গুরুত্বপূর্ণ test সম্পন্ন থাকতে হবে।

```
# PHASE 12 — PRODUCTION DEPLOYMENT PREPARATION

Act as a senior DevOps and site reliability engineer.

Read:
docs/DEPLOYMENT.md
docs/SECURITY_AUDIT.md
docs/QA_REPORT.md
docs/PERFORMANCE_REPORT.md
docs/KNOWN_ISSUES.md
docs/PROGRESS.md

## OBJECTIVE

Prepare and validate the production deployment
procedure for ConfigTwin Self-Hosted Edition.

Do not access or modify a real production server
without explicit operator authorization.

## PRODUCTION ARCHITECTURE

Recommended starting environment:

- Supported Ubuntu LTS or compatible Linux
- 2 vCPU
- 2 GB RAM
- Persistent SSD storage
- Docker Engine
- Docker Compose
- Caddy or existing external reverse proxy
- HTTPS
- Protected application storage

Treat resource specifications as starting
recommendations based on measured test results.

## DEPLOYMENT MODES

Support:

Mode A:
ConfigTwin with bundled Caddy.

Mode B:
ConfigTwin behind an existing reverse proxy.

Prevent port conflicts and duplicate TLS management.

## PRE-DEPLOYMENT CHECKLIST

Validate:
- Release artifacts
- Release version
- Image or binary integrity
- Supported operating system
- Available resources
- DNS requirements
- HTTPS requirements
- Reverse proxy configuration
- Persistent volume paths
- Database permissions
- Secret file permissions
- Backup destination
- Existing service conflicts

## DEPLOYMENT RUNBOOK

Document step-by-step procedures for:

1. Prepare dedicated Linux VPS.
2. Install required supported dependencies.
3. Obtain and verify versioned release artifacts.
4. Configure application storage.
5. Configure protected secret files.
6. Configure domain and HTTPS.
7. Validate Compose configuration.
8. Start ConfigTwin.
9. Verify application health.
10. Create initial administrator.
11. Register first authorized monitored server.
12. Install and enroll the restricted agent.
13. Configure local monitoring permissions.
14. Create monitoring profile.
15. Receive first successful snapshot.
16. Approve initial baseline.
17. Configure notifications.
18. Verify backup.
19. Verify restoration in an isolated environment.

## ACCEPTANCE TEST

Verify using staging or explicitly authorized
deployment infrastructure:

- HTTPS works.
- Login works.
- Direct application access is restricted.
- Administrator session security works.
- Agent enrollment works.
- Heartbeat processing works.
- Configuration snapshot ingestion works.
- Baseline comparison works.
- Drift detection works using synthetic fixtures.
- Notification delivery works.
- Backup works.
- Restart preserves data.
- Recovery procedure works.

Do not change real monitored application
configuration merely to demonstrate drift.

## RECOVERY RUNBOOK

Document:
- Failed startup
- Database migration failure
- Incorrect reverse proxy configuration
- TLS certificate failure
- Agent enrollment failure
- Agent offline
- Database restoration
- Failed upgrade
- Credential rotation

## DELIVERABLES

Create:
docs/PRODUCTION_RUNBOOK.md
docs/PRODUCTION_CHECKLIST.md
docs/RECOVERY_RUNBOOK.md
docs/OPERATIONS.md

Validate deployment in staging where available.

Report actual test results.

If live deployment has not been authorized,
mark production deployment as pending.

Stop after deployment preparation and
authorized staging verification.
```

**Expected result:** Production VPS-এ ConfigTwin install ও maintain করার সম্পূর্ণ runbook প্রস্তুত হবে। বাস্তবে live deployment আলাদা অনুমোদন নিয়ে করতে হবে।

# **PROMPT 14 — Phase 13: Documentation & Final Launch**

```
# PHASE 13 — FINAL DOCUMENTATION AND LAUNCH

Act as a technical writer, software release manager
and product quality reviewer.

Inspect the entire ConfigTwin repository.

Read all implementation, security, QA,
performance and deployment documents.

## OBJECTIVE

Prepare ConfigTwin Self-Hosted Edition for
a documented and maintainable public release.

## README

Create a professional README containing:

- Project logo or text branding
- Project name
- Product description
- Problem statement
- Main features
- Architecture overview
- Dashboard screenshots
- System requirements
- Quick-start instructions
- Installation documentation
- Agent setup instructions
- Security principles
- Backup and restore
- Upgrade instructions
- Known limitations
- Contribution information
- License information

Only advertise implemented and verified features.

Use actual screenshots of the working application.

Clearly identify demo data.

## USER DOCUMENTATION

Finalize:

docs/GETTING_STARTED.md
docs/INSTALLATION.md
docs/AGENT_SETUP.md
docs/MONITORING_PROFILES.md
docs/BASELINES.md
docs/NOTIFICATIONS.md
docs/BACKUP_RESTORE.md
docs/UPGRADE.md
docs/TROUBLESHOOTING.md
docs/API.md
docs/SECURITY.md
docs/OPERATIONS.md

Verify every documented command against
the implemented application.

## DEVELOPER DOCUMENTATION

Finalize:

AGENTS.md
docs/ARCHITECTURE.md
docs/DATABASE.md
docs/DECISIONS.md
docs/TESTING.md
CONTRIBUTING.md

Explain how future developers can safely
maintain and extend the project.

## RELEASE DOCUMENTATION

Create:
CHANGELOG.md
RELEASE_NOTES.md
SECURITY.md
docs/RELEASE_CHECKLIST.md

Propose a suitable license.

Do not select or apply a final software license
without owner approval.

Review dependency license compatibility.

## PRODUCT POSITIONING

Product name: ConfigTwin

Tagline:
Keep Every Server in Sync.

Primary positioning:
A lightweight, self-hosted configuration drift
monitoring platform for Linux infrastructure.

Do not claim:
- Zero security risks
- Unlimited scalability
- Verified performance without measurements
- Guaranteed compatibility with every Linux server
- Features that remain incomplete

## FINAL REVIEW

Check:

- All advertised features work.
- Installation instructions are accurate.
- Application builds successfully.
- Required tests pass.
- No real credentials exist in the repository.
- No unresolved critical or high-risk security
  findings remain.
- Production deployment limitations are documented.
- Backups and recovery have been tested.
- Known issues are documented.
- Version numbers are consistent.
- Release artifacts are complete.

## RELEASE DECISION

Recommend one status:

READY FOR RELEASE
READY FOR BETA ONLY
RELEASE BLOCKED

Provide evidence supporting the decision.

Do not publish or tag a public release
without owner authorization.

Update PROGRESS.md with final status.

Stop after completing the release report.
```

**Expected result:** ConfigTwin v1.0-এর documentation, installation guide, release notes এবং final release assessment তৈরি হবে।

# **অতিরিক্ত ৬টি গুরুত্বপূর্ণ OpenCode Prompt**

Free model ব্যবহার করার সময় context limit, repeated bugs এবং unnecessary code changes-এর সমস্যা হতে পারে। সেজন্য নিচের prompts সংরক্ষণ করে রাখবে।

## **BONUS PROMPT 01 — নতুন Session থেকে Project Continue**

OpenCode বন্ধ করে পরের দিন আবার কাজ শুরু করলে এই prompt দেবে।

```
# CONTINUE EXISTING CONFIGTWIN PROJECT

You are continuing an existing software project.

Do not rebuild or reinitialize the project.

Read:
- AGENTS.md
- README.md
- docs/ARCHITECTURE.md
- docs/ROADMAP.md
- docs/PROGRESS.md
- docs/DECISIONS.md
- docs/SECURITY.md

Inspect the current Git status and repository.

Identify:
1. Last completed phase.
2. Current unfinished phase.
3. Working functionality.
4. Existing problems.
5. Failed or missing tests.
6. Next required task.

Compare documentation against actual code.

Do not assume documentation is always accurate.

Preserve existing working features.

Continue only the first unfinished task within
the current approved phase.

Run applicable tests after implementation.

Update PROGRESS.md with actual results.

Do not implement future phases.
```

## **BONUS PROMPT 02 — Bug Fixing**

```
# CONFIGTWIN ROOT CAUSE BUG FIX

Act as a senior Golang debugging engineer.

Read AGENTS.md and relevant project documentation.

Investigate the reported bug before editing code.

Follow this process:

1. Reproduce the issue using a safe test environment.
2. Identify the affected component.
3. Inspect relevant logs and tests.
4. Identify the underlying root cause.
5. Explain the proposed minimal fix.
6. Implement the fix.
7. Add a regression test.
8. Run related existing tests.
9. Verify that working functionality remains intact.
10. Update PROGRESS.md.

Do not rebuild unrelated modules.
Do not introduce unnecessary dependencies.
Do not suppress errors.
Do not remove validation or security controls.
Do not disable failing tests.
Do not expose secrets in debugging output.

If reproduction is unavailable, clearly distinguish
confirmed evidence from hypotheses.

BUG DESCRIPTION:

[PASTE ERROR MESSAGE AND SAFE LOGS HERE]
```

## **BONUS PROMPT 03 — Phase Completion Audit**

প্রতিটি phase শেষ হওয়ার পরে পরবর্তী phase শুরু করার আগে এটি দেওয়া ভালো।

```
# CONFIGTWIN PHASE COMPLETION AUDIT

Review the current development phase.

Do not implement the next phase.

Compare:
- Approved phase requirements
- Acceptance criteria
- Actual code
- Existing tests
- Documentation

Identify:
- Missing functionality
- Incomplete implementation
- Placeholder logic
- Security problems
- Regression risks
- Unverified claims
- Documentation mismatches

Run applicable verification commands.

Fix confirmed issues within the current phase scope.

Do not hide failures.

Create a final phase report:

Phase:
Requirements completed:
Requirements pending:
Tests passed:
Tests failed:
Security findings:
Known limitations:
Release blockers:

Final status:
PASS / PARTIAL / FAIL

Only recommend the next phase if all mandatory
acceptance criteria are satisfied.

Update docs/PROGRESS.md.
```

## **BONUS PROMPT 04 — Context Limit & AI Handover**

Free model-এর context শেষ হয়ে গেলে অথবা model পরিবর্তন করলে ব্যবহার করবে।

```
# CONFIGTWIN SESSION HANDOVER

Prepare a concise, accurate handover for the next
AI coding session.

Inspect actual code and Git changes.

Update docs/PROGRESS.md with:

1. Current project state.
2. Current development phase.
3. Completed functionality.
4. Files created or modified.
5. Important architectural decisions.
6. Database changes.
7. API changes.
8. Commands executed.
9. Actual test results.
10. Unresolved errors.
11. Security considerations.
12. Exact next development task.

Create docs/HANDOVER.md if useful.

Keep the handover concise but sufficient
for another coding model to continue.

Do not include credentials or sensitive data.

Do not invent completed work.

Do not implement additional features.
```

## **BONUS PROMPT 05 — Premium UI/UX Refinement**

```
# CONFIGTWIN UI/UX QUALITY IMPROVEMENT

Act as a senior SaaS product designer and
frontend engineer.

Inspect the existing ConfigTwin dashboard.

Improve the visual quality without changing
working backend functionality.

Maintain the approved dark navy design system.

Review:
- Typography
- Spacing
- Alignment
- Visual hierarchy
- Sidebar
- Header
- Metric cards
- Tables
- Forms
- Dialogs
- Charts
- Empty states
- Error states
- Loading states
- Mobile responsiveness
- Accessibility

Create consistent reusable components.

Avoid:
- Excessive gradients
- Unnecessary animations
- Oversized typography
- Visual clutter
- Generic AI-looking designs
- Fake statistics
- Decorative elements without purpose

Preserve:
- Existing routes
- Authentication
- CSRF protection
- HTMX functionality
- Real database integration
- Working form submissions

Verify actual rendered pages where possible.

Do not redesign the entire application unnecessarily.

Document UI changes and actual verification results.

Update PROGRESS.md.
```

## **BONUS PROMPT 06 — Final Independent Code Review**

যদি পরবর্তীতে paid model কিনতে চাও, এই কাজটির জন্য strong reasoning model ব্যবহার করতে পারো।

```
# CONFIGTWIN INDEPENDENT FINAL CODE REVIEW

Act as an independent senior Golang architect
and defensive security reviewer.

Assume the application was implemented by
another development team.

Do not trust existing completion claims.

Inspect:
- Complete repository
- Architecture
- Database schema
- Agent implementation
- Authentication
- Authorization
- Drift engine
- Deployment configuration
- Backup system
- Frontend
- Automated tests
- Release workflow

Review for:

1. Incorrect business logic.
2. Concurrency problems.
3. Resource leaks.
4. Database consistency problems.
5. Incomplete error handling.
6. Authentication weaknesses.
7. Authorization weaknesses.
8. Secret leakage.
9. Unsafe filesystem access.
10. Incorrect drift resolution.
11. Report ordering problems.
12. Notification duplication.
13. Data loss risks.
14. Deployment problems.
15. Unnecessary complexity.
16. Missing regression tests.
17. Documentation inaccuracies.

Rank confirmed findings by severity:

Critical
High
Medium
Low

For each finding provide:
- Affected file and function
- Evidence
- Root cause
- Potential impact
- Recommended minimal fix
- Suggested regression test

Do not invent findings.

Use only local code and authorized isolated tests.

First create docs/FINAL_CODE_REVIEW.md.

Do not make a large automatic rewrite.

Recommend whether the software is:
- Ready for release
- Suitable for beta testing only
- Blocked from release

Wait for an approved remediation task before
making significant architectural changes.
```

# **Complete Project Development Tracker**

নিচের checklist অনুসরণ করলে কোনো phase বাদ পড়বে না।

ConfigTwin v1.0 progress

# **0%**

0/16 completed

**Master** — Project planning

**Phase 00** — Deployment foundation

**Phase 01** — Backend & authentication

**Phase 02** — Server management

**Phase 03** — Golang Linux agent

**Phase 04** — Configuration collectors

**Phase 05** — Drift detection engine

**Phase 06** — Premium web dashboard

**Phase 07** — Telegram & email alerts

**Phase 08** — Backup & maintenance

**Phase 09** — Security hardening

**Phase 10** — QA & performance testing

**Phase 11** — Installer & release system

**Phase 12** — Production deployment

**Phase 13** — Documentation & launch

**Final review** — Independent code review

&#x20;Copy project progress

# **Free Model দিয়ে কোন Phase করবে?**

| Phase                | Free model      | Paid model          |
| -------------------- | --------------- | ------------------- |
| Master Planning      | ব্যবহার করো     | Optional            |
| Deployment           | ব্যবহার করো     | প্রয়োজন নেই         |
| Backend              | ব্যবহার করো     | Optional            |
| Server Management    | ব্যবহার করো     | প্রয়োজন নেই         |
| Linux Agent          | ব্যবহার করো     | প্রয়োজনে            |
| Configuration Engine | ব্যবহার করো     | উপকারী              |
| Drift Engine         | ব্যবহার করো     | উপকারী              |
| Dashboard            | ব্যবহার করো     | Optional            |
| Notifications        | ব্যবহার করো     | প্রয়োজন নেই         |
| Backup               | ব্যবহার করো     | Optional            |
| Security Audit       | প্রাথমিক review | Strong model উপকারী |
| Performance          | ব্যবহার করো     | প্রয়োজনে            |
| Installer            | ব্যবহার করো     | Optional            |
| Documentation        | ব্যবহার করো     | প্রয়োজন নেই         |
| Final Code Review    | প্রাথমিক review | Strong model উপকারী |

# **প্রতিদিন কীভাবে কাজ করবে?**

প্রতিটি phase সফল হওয়ার পরে Git commit করার আগে পরিবর্তনগুলো review করবে।

```
git status
git diff
```

শুধু অনুমোদিত project files stage করবে এবং কোনো secret বা `.env` file commit হচ্ছে কি না যাচাই করবে।

Commit message-এর উদাহরণ:

```
feat: complete phase 00 deployment foundation
feat: complete phase 01 backend authentication
feat: complete phase 02 server management
feat: complete phase 03 linux monitoring agent
feat: complete phase 04 configuration collectors
feat: complete phase 05 drift detection engine
feat: complete phase 06 web dashboard
feat: complete phase 07 notification engine
feat: complete phase 08 backup maintenance
security: complete phase 09 security hardening
test: complete phase 10 quality assurance
build: complete phase 11 release tooling
docs: complete production deployment runbook
docs: complete release documentation
```

# **Final Project Folder Structure**

সব phase শেষ হলে project structure মোটামুটি এমন হবে:

```
configtwin/
├── AGENTS.md
├── README.md
├── LICENSE
├── CHANGELOG.md
├── SECURITY.md
├── CONTRIBUTING.md
├── RELEASE_NOTES.md
├── go.mod
├── go.sum
├── Makefile
├── Dockerfile
├── Caddyfile
├── compose.yaml
├── compose.dev.yaml
├── compose.prod.yaml
├── .env.example
├── .gitignore
├── .dockerignore
├── .goreleaser.yaml
│
├── cmd/
│   ├── configtwin/
│   └── configtwin-agent/
│
├── internal/
│   ├── config/
│   ├── api/
│   ├── auth/
│   ├── agent/
│   ├── enrollment/
│   ├── collector/
│   ├── normalizer/
│   ├── fingerprint/
│   ├── snapshot/
│   ├── baseline/
│   ├── drift/
│   ├── storage/
│   ├── scheduler/
│   ├── notification/
│   ├── dashboard/
│   ├── audit/
│   ├── backup/
│   └── security/
│
├── migrations/
│
├── web/
│   ├── templates/
│   └── static/
│       ├── css/
│       ├── js/
│       └── icons/
│
├── deployments/
│   ├── docker/
│   └── systemd/
│
├── scripts/
│   ├── install.sh
│   ├── update.sh
│   ├── backup.sh
│   ├── restore.sh
│   └── uninstall.sh
│
├── tests/
│   ├── integration/
│   ├── fixtures/
│   ├── security/
│   ├── e2e/
│   └── load/
│
├── docs/
│   ├── PRD.md
│   ├── ARCHITECTURE.md
│   ├── DATABASE.md
│   ├── API.md
│   ├── SECURITY.md
│   ├── ROADMAP.md
│   ├── PROGRESS.md
│   ├── DECISIONS.md
│   ├── HANDOVER.md
│   ├── DEPLOYMENT.md
│   ├── INSTALLATION.md
│   ├── AGENT_SETUP.md
│   ├── SECURITY_AUDIT.md
│   ├── QA_REPORT.md
│   ├── PERFORMANCE_REPORT.md
│   └── FINAL_CODE_REVIEW.md
│
└── .github/
    └── workflows/
```

# **এখন কোন Prompt দিয়ে শুরু করবে?**

তোমাকে মোট **২১টি prompt** দিলাম।

# **1**

Master Prompt

# **14**

Development Prompts

# **6**

Bonus Prompts

**এখন শুধু PROMPT 00 — Master Project Instructions দিয়ে শুরু করো।** Planning শেষ হলে PROMPT 01 দিয়ে deployment foundation তৈরি করাবে। একসঙ্গে সব prompt OpenCode-এ দেবে না।

নিজের n8n বা ISP production server ব্যবহার না করে প্রথমে local Docker environment-এ development করবে।

আপাতত কোনো paid model কেনার প্রয়োজন নেই। Free model দিয়েই যতদূর সম্ভব এগিয়ে যাও। এই prompt pack-এ self-hosted architecture, SQLite, read-only agent এবং deployment-first workflow নির্ধারণ করা হয়েছে। তবে actual application এখনো তৈরি বা পরীক্ষা করা হয়নি, আর performance targets অর্জন হয়েছে কি না তা development-এর পর যাচাই করতে হবে।
