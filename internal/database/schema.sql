PRAGMA foreign_keys = ON;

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