INSERT INTO memes (title, image_url, is_active)
SELECT
    'E2E meme ' || n,
    '/static/placeholder/d9ff43/E2E-' || n,
    TRUE
FROM generate_series(1, 48) AS n;

INSERT INTO situations (text, is_active)
SELECT 'E2E situation ' || n, TRUE
FROM generate_series(1, 6) AS n;
