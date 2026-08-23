PRAGMA foreign_keys = ON;
PRAGMA journal_mode = WAL;
PRAGMA busy_timeout = 5000;

CREATE TABLE IF NOT EXISTS schema_migrations (
    version INTEGER PRIMARY KEY,
    applied_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS tenants (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    timezone TEXT NOT NULL,
    active INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1)),
    created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS users (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id),
    username TEXT NOT NULL,
    display_name TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('commander','liaison','dispatcher','auditor')),
    active INTEGER NOT NULL CHECK (active IN (0, 1)),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE (tenant_id, username)
);

CREATE TABLE IF NOT EXISTS sessions (
    token_hash TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id),
    tenant_id TEXT NOT NULL REFERENCES tenants(id),
    role TEXT NOT NULL,
    issued_at TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    revoked_at TEXT
);
CREATE INDEX IF NOT EXISTS idx_sessions_user ON sessions(tenant_id, user_id);
CREATE INDEX IF NOT EXISTS idx_sessions_expiry ON sessions(expires_at);

CREATE TABLE IF NOT EXISTS zones (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id),
    code TEXT NOT NULL,
    name TEXT NOT NULL,
    coastal INTEGER NOT NULL CHECK (coastal IN (0, 1)),
    risk_level INTEGER NOT NULL CHECK (risk_level BETWEEN 1 AND 5),
    created_at TEXT NOT NULL,
    UNIQUE (tenant_id, code)
);

CREATE TABLE IF NOT EXISTS response_plans (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id),
    name TEXT NOT NULL,
    storm_name TEXT NOT NULL,
    level TEXT NOT NULL CHECK (level IN ('IV','III','II','I')),
    status TEXT NOT NULL CHECK (status IN ('draft','active','standby','closed')),
    starts_at TEXT NOT NULL,
    ends_at TEXT NOT NULL,
    version INTEGER NOT NULL CHECK (version > 0),
    activated_at TEXT,
    closed_at TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE (tenant_id, name)
);
CREATE INDEX IF NOT EXISTS idx_plans_status ON response_plans(tenant_id, status, updated_at, id);

CREATE TABLE IF NOT EXISTS plan_zones (
    plan_id TEXT NOT NULL REFERENCES response_plans(id) ON DELETE CASCADE,
    zone_id TEXT NOT NULL REFERENCES zones(id),
    priority INTEGER NOT NULL CHECK (priority BETWEEN 1 AND 100),
    added_at TEXT NOT NULL,
    PRIMARY KEY (plan_id, zone_id)
);

CREATE TABLE IF NOT EXISTS shelters (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id),
    zone_id TEXT NOT NULL REFERENCES zones(id),
    name TEXT NOT NULL,
    address TEXT NOT NULL,
    capacity INTEGER NOT NULL CHECK (capacity > 0),
    reserved INTEGER NOT NULL CHECK (reserved >= 0),
    occupied INTEGER NOT NULL CHECK (occupied >= 0),
    accessible INTEGER NOT NULL CHECK (accessible IN (0, 1)),
    medical_support INTEGER NOT NULL CHECK (medical_support IN (0, 1)),
    status TEXT NOT NULL CHECK (status IN ('preparing','open','full','closed')),
    version INTEGER NOT NULL CHECK (version > 0),
    opened_at TEXT,
    closed_at TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    CHECK (reserved + occupied <= capacity),
    UNIQUE (tenant_id, zone_id, name)
);
CREATE INDEX IF NOT EXISTS idx_shelters_capacity ON shelters(tenant_id, zone_id, status, accessible, medical_support);

CREATE TABLE IF NOT EXISTS shelter_applications (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id),
    plan_id TEXT NOT NULL REFERENCES response_plans(id),
    zone_id TEXT NOT NULL REFERENCES zones(id),
    shelter_id TEXT REFERENCES shelters(id),
    household_reference TEXT NOT NULL,
    people INTEGER NOT NULL CHECK (people BETWEEN 1 AND 30),
    needs_accessibility INTEGER NOT NULL CHECK (needs_accessibility IN (0, 1)),
    needs_medical_support INTEGER NOT NULL CHECK (needs_medical_support IN (0, 1)),
    status TEXT NOT NULL CHECK (status IN ('submitted','reserved','checked_in','cancelled','completed')),
    version INTEGER NOT NULL CHECK (version > 0),
    submitted_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE (tenant_id, plan_id, household_reference)
);
CREATE INDEX IF NOT EXISTS idx_applications_shelter ON shelter_applications(tenant_id, shelter_id, status);

CREATE TABLE IF NOT EXISTS depots (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id),
    zone_id TEXT NOT NULL REFERENCES zones(id),
    name TEXT NOT NULL,
    active INTEGER NOT NULL CHECK (active IN (0, 1)),
    created_at TEXT NOT NULL,
    UNIQUE (tenant_id, name)
);

CREATE TABLE IF NOT EXISTS resource_lots (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id),
    depot_id TEXT NOT NULL REFERENCES depots(id),
    kind TEXT NOT NULL,
    batch_code TEXT NOT NULL,
    quantity INTEGER NOT NULL CHECK (quantity >= 0),
    reserved INTEGER NOT NULL CHECK (reserved >= 0 AND reserved <= quantity),
    expires_at TEXT,
    version INTEGER NOT NULL CHECK (version > 0),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE (tenant_id, depot_id, kind, batch_code)
);
CREATE INDEX IF NOT EXISTS idx_lots_available ON resource_lots(tenant_id, kind, expires_at, updated_at);

CREATE TABLE IF NOT EXISTS resource_tasks (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id),
    plan_id TEXT NOT NULL REFERENCES response_plans(id),
    zone_id TEXT NOT NULL REFERENCES zones(id),
    requested_by TEXT NOT NULL REFERENCES users(id),
    approved_by TEXT REFERENCES users(id),
    vehicle_id TEXT,
    priority INTEGER NOT NULL CHECK (priority BETWEEN 1 AND 100),
    status TEXT NOT NULL CHECK (status IN ('submitted','approved','queued','in_transit','delivered','failed','cancelled')),
    attempts INTEGER NOT NULL CHECK (attempts >= 0),
    maximum_attempts INTEGER NOT NULL CHECK (maximum_attempts BETWEEN 1 AND 20),
    next_attempt_at TEXT NOT NULL,
    last_error TEXT NOT NULL DEFAULT '',
    lease_token TEXT NOT NULL DEFAULT '',
    lease_expires_at TEXT,
    version INTEGER NOT NULL CHECK (version > 0),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_tasks_due ON resource_tasks(status, next_attempt_at, priority, created_at);
CREATE INDEX IF NOT EXISTS idx_tasks_tenant ON resource_tasks(tenant_id, status, updated_at, id);

CREATE TABLE IF NOT EXISTS resource_task_items (
    task_id TEXT NOT NULL REFERENCES resource_tasks(id) ON DELETE CASCADE,
    kind TEXT NOT NULL,
    quantity INTEGER NOT NULL CHECK (quantity > 0),
    allocated INTEGER NOT NULL CHECK (allocated >= 0 AND allocated <= quantity),
    PRIMARY KEY (task_id, kind)
);

CREATE TABLE IF NOT EXISTS resource_allocations (
    id TEXT PRIMARY KEY,
    task_id TEXT NOT NULL REFERENCES resource_tasks(id) ON DELETE CASCADE,
    lot_id TEXT NOT NULL REFERENCES resource_lots(id),
    quantity INTEGER NOT NULL CHECK (quantity > 0),
    created_at TEXT NOT NULL,
    UNIQUE (task_id, lot_id)
);

CREATE TABLE IF NOT EXISTS incidents (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id),
    plan_id TEXT NOT NULL REFERENCES response_plans(id),
    zone_id TEXT NOT NULL REFERENCES zones(id),
    title TEXT NOT NULL,
    description TEXT NOT NULL,
    severity TEXT NOT NULL CHECK (severity IN ('low','medium','high','critical')),
    status TEXT NOT NULL CHECK (status IN ('open','assigned','resolved','closed')),
    reporter_id TEXT NOT NULL REFERENCES users(id),
    assignee_id TEXT REFERENCES users(id),
    required_actions INTEGER NOT NULL CHECK (required_actions >= 0),
    completed_actions INTEGER NOT NULL CHECK (completed_actions >= 0 AND completed_actions <= required_actions),
    resolution TEXT NOT NULL DEFAULT '',
    version INTEGER NOT NULL CHECK (version > 0),
    reported_at TEXT NOT NULL,
    resolved_at TEXT,
    closed_at TEXT,
    updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_incidents_filter ON incidents(tenant_id, zone_id, status, updated_at, id);

CREATE TABLE IF NOT EXISTS incident_actions (
    id TEXT PRIMARY KEY,
    incident_id TEXT NOT NULL REFERENCES incidents(id) ON DELETE CASCADE,
    kind TEXT NOT NULL,
    description TEXT NOT NULL,
    assigned_to TEXT NOT NULL REFERENCES users(id),
    required INTEGER NOT NULL CHECK (required IN (0, 1)),
    completed_at TEXT,
    created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS audit_events (
    id TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL REFERENCES tenants(id),
    actor_id TEXT NOT NULL REFERENCES users(id),
    action TEXT NOT NULL,
    object_type TEXT NOT NULL,
    object_id TEXT NOT NULL,
    result TEXT NOT NULL CHECK (result IN ('succeeded','rejected','failed')),
    request_id TEXT NOT NULL,
    details BLOB NOT NULL,
    occurred_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_audit_object ON audit_events(tenant_id, object_type, object_id, occurred_at DESC);

CREATE TABLE IF NOT EXISTS idempotency_records (
    digest TEXT PRIMARY KEY,
    request_hash TEXT NOT NULL,
    status_code INTEGER NOT NULL,
    response BLOB NOT NULL,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_idempotency_expiry ON idempotency_records(expires_at);
