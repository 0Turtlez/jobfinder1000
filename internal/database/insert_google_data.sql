INSERT INTO google_job_data (
    job_id, context, type, schema_id, url, title, description, 
    date_posted, employment_type, direct_apply, job_location_type, 
    applicant_location_requirements, job_location, hiring_organization, identifier
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(job_id) DO UPDATE SET
    context = excluded.context,
    type = excluded.type,
    schema_id = excluded.schema_id,
    url = excluded.url,
    title = excluded.title,
    description = excluded.description,
    date_posted = excluded.date_posted,
    employment_type = excluded.employment_type,
    direct_apply = excluded.direct_apply,
    job_location_type = excluded.job_location_type,
    applicant_location_requirements = excluded.applicant_location_requirements,
    job_location = excluded.job_location,
    hiring_organization = excluded.hiring_organization,
    identifier = excluded.identifier;