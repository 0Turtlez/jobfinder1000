INSERT INTO jobs (aquired_time, site_aquired_from, target_url, title)
VALUES (?, ?, ?, ?)
ON CONFLICT(target_url) DO UPDATE SET 
    aquired_time = excluded.aquired_time,
    title = excluded.title
RETURNING id;