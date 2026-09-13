UPDATE target_sites 
SET status = ?, updated_at = CURRENT_TIMESTAMP 
WHERE url = ?;