INSERT INTO next_data (
    job_id, next_id, internal_job_id, requisition_id, title, company_name, 
    absolute_url, location, updated_at, first_published, language, content, 
    meta_company, meta_worksite, meta_job_field, min_salary, max_salary, bill_rate_range
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(job_id) DO UPDATE SET
    next_id = excluded.next_id,
    internal_job_id = excluded.internal_job_id,
    requisition_id = excluded.requisition_id,
    title = excluded.title,
    company_name = excluded.company_name,
    absolute_url = excluded.absolute_url,
    location = excluded.location,
    updated_at = excluded.updated_at,
    first_published = excluded.first_published,
    language = excluded.language,
    content = excluded.content,
    meta_company = excluded.meta_company,
    meta_worksite = excluded.meta_worksite,
    meta_job_field = excluded.meta_job_field,
    min_salary = excluded.min_salary,
    max_salary = excluded.max_salary,
    bill_rate_range = excluded.bill_rate_range;