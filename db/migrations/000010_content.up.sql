CREATE SCHEMA content;

-- Exactly one row: id is pinned to true.
CREATE TABLE content.hero (
    id          BOOLEAN     PRIMARY KEY DEFAULT true CHECK (id),
    phrases     TEXT[]      NOT NULL CHECK (cardinality(phrases) >= 1),
    description TEXT        NOT NULL CHECK (description <> ''),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- sort_position is the explicit display order; period is free text, never sorted on.
CREATE TABLE content.work_experiences (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    sort_position   INTEGER     NOT NULL,
    company         TEXT        NOT NULL,
    position        TEXT        NOT NULL,
    period          TEXT        NOT NULL,
    description     TEXT        NOT NULL,
    link            TEXT,
    employment_type TEXT        NOT NULL CHECK (employment_type IN ('Full-Time', 'Part-Time', 'Internship', 'Contract', 'Freelance')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE content.education (
    id            UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    sort_position INTEGER     NOT NULL,
    university    TEXT        NOT NULL,
    degree        TEXT        NOT NULL,
    period        TEXT        NOT NULL,
    link          TEXT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE content.projects (
    id            UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    sort_position INTEGER     NOT NULL,
    title         TEXT        NOT NULL,
    description   TEXT        NOT NULL,
    link          TEXT,
    technologies  TEXT[]      NOT NULL DEFAULT '{}',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE content.milestones (
    id            UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    sort_position INTEGER     NOT NULL,
    title         TEXT        NOT NULL,
    description   TEXT        NOT NULL,
    period        TEXT        NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
