INSERT INTO memes (title, image_url)
SELECT
    'E2E meme ' || n,
    '/static/placeholder/d9ff43/E2E-' || n
FROM generate_series(1, 48) AS n;

INSERT INTO situations (text)
SELECT 'E2E situation ' || n
FROM generate_series(1, 6) AS n;
