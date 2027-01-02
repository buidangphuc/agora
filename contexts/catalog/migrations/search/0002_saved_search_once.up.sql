UPDATE saved_searches SET query = btrim(left(btrim(query, E' \t\r\n'), 200), E' \t\r\n')
WHERE query <> btrim(query, E' \t\r\n') OR char_length(query) > 200;

DELETE FROM saved_searches s USING saved_searches o
WHERE o.user_id = s.user_id AND lower(o.query) = lower(s.query) AND o.filters = s.filters
    AND (o.created_at, o.id) < (s.created_at, s.id);

ALTER TABLE saved_searches ADD CONSTRAINT saved_searches_query_check CHECK (char_length(query) <= 200);

CREATE UNIQUE INDEX saved_searches_once_key ON saved_searches (user_id, lower(query), md5(filters::text));
