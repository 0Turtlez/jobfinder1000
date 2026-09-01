INSERT INTO links (url, text, signature, score) 
VALUES (?, ?, ?, ?)
ON CONFLICT(url) DO UPDATE SET
    text = excluded.text,
    signature = excluded.signature,
    score = excluded.score;