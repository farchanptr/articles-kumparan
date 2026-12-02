CREATE TABLE authors (
	id 		TEXT PRIMARY KEY,
	name 		TEXT NOT NULL
);

CREATE TABLE articles (
	id 		TEXT PRIMARY KEY,
	author_id 	TEXT NOT NULL REFERENCES authors(id),
	title		TEXT NOT NULL,
	body		TEXT NOT NULL DEFAULT '',
	created_at	TIMESTAMPTZ NOT NULL DEFAULT now()
);
