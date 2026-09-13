INSERT INTO site_signatures (site_url, signature, score) 
VALUES (?, ?, ?) 
ON CONFLICT(site_url, signature) DO UPDATE SET score = excluded.score