INSERT INTO target_sites (url, status, updated_at) 
VALUES (?, 'pending', CURRENT_TIMESTAMP)
ON CONFLICT(url) DO UPDATE SET status = 'pending', updated_at = CURRENT_TIMESTAMP;