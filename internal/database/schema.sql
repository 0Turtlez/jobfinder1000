PRAGMA foreign_keys = ON;


CREATE TABLE IF NOT EXISTS target_sites (
    url TEXT PRIMARY KEY,
    status TEXT NOT NULL DEFAULT 'pending',
    updated_at DATETIME
);

CREATE TABLE IF NOT EXISTS jobs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    aquired_time DATETIME,
    site_aquired_from TEXT,
    target_url TEXT UNIQUE,
    title TEXT
);

CREATE TABLE IF NOT EXISTS google_job_data (
    job_id INTEGER PRIMARY KEY,
    context TEXT,
    type TEXT,
    schema_id TEXT,
    url TEXT,
    title TEXT,
    description TEXT,
    date_posted TEXT,
    employment_type TEXT, 
    direct_apply BOOLEAN,
    job_location_type TEXT,
    applicant_location_requirements TEXT,
    job_location TEXT,
    hiring_organization TEXT,
    identifier TEXT,
    FOREIGN KEY(job_id) REFERENCES jobs(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS next_data (
    job_id INTEGER PRIMARY KEY,
    -- [ADDED MISSED FIELD]
    next_id INTEGER,
    internal_job_id INTEGER,
    requisition_id TEXT,
    title TEXT,
    company_name TEXT,
    absolute_url TEXT,
    location TEXT,
    updated_at TEXT,
    first_published TEXT,
    language TEXT,
    content TEXT,
    meta_company TEXT,
    meta_worksite TEXT,
    meta_job_field TEXT,
    min_salary TEXT,
    max_salary TEXT,
    bill_rate_range TEXT,
    FOREIGN KEY(job_id) REFERENCES jobs(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS links (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    url TEXT UNIQUE,
    text TEXT,
    signature TEXT,
    score INTEGER
);

CREATE TABLE IF NOT EXISTS extraction_tasks (
    url TEXT PRIMARY KEY,
    base_url TEXT NOT NULL,
    link_text TEXT,
    signature TEXT,
    category TEXT,
    priority INTEGER NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending', -- 'pending', 'in_progress', 'completed', 'failed'
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_extraction_tasks_prio ON extraction_tasks(status, priority DESC);

CREATE TABLE IF NOT EXISTS site_signatures (
    site_url TEXT,
    signature TEXT,
    score INTEGER,
    PRIMARY KEY(site_url, signature)
);

CREATE TABLE IF NOT EXISTS blocked_domains (
    domain TEXT PRIMARY KEY,
    reason TEXT,
    blocked_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

-- Query-path indexes used by the dashboard and filter API. These are safe to
-- apply to existing databases because schema.sql runs with IF NOT EXISTS.
CREATE INDEX IF NOT EXISTS idx_jobs_acquired ON jobs(aquired_time DESC);
CREATE INDEX IF NOT EXISTS idx_jobs_source ON jobs(site_aquired_from);
CREATE INDEX IF NOT EXISTS idx_jobs_title ON jobs(title);
CREATE INDEX IF NOT EXISTS idx_next_company ON next_data(company_name);
CREATE INDEX IF NOT EXISTS idx_next_worksite ON next_data(meta_worksite);
CREATE INDEX IF NOT EXISTS idx_next_job_field ON next_data(meta_job_field);
CREATE INDEX IF NOT EXISTS idx_next_language ON next_data(language);
CREATE INDEX IF NOT EXISTS idx_next_published ON next_data(first_published DESC);
CREATE INDEX IF NOT EXISTS idx_google_employment ON google_job_data(employment_type);
CREATE INDEX IF NOT EXISTS idx_google_posted ON google_job_data(date_posted DESC);
CREATE INDEX IF NOT EXISTS idx_google_direct_apply ON google_job_data(direct_apply);