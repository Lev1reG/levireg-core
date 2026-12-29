-- name: GetHero :one
SELECT phrases, description FROM content.hero;

-- name: ReplaceHero :one
INSERT INTO content.hero (phrases, description) VALUES ($1, $2)
ON CONFLICT (id) DO UPDATE SET phrases = EXCLUDED.phrases, description = EXCLUDED.description, updated_at = now()
RETURNING phrases, description;

-- name: ListWorkExperiences :many
SELECT id, company, position, period, description, link, employment_type
FROM content.work_experiences ORDER BY sort_position, id;

-- name: ListEducation :many
SELECT id, university, degree, period, link
FROM content.education ORDER BY sort_position, id;

-- name: ListProjects :many
SELECT id, title, description, link, technologies
FROM content.projects ORDER BY sort_position, id;

-- name: ListMilestones :many
SELECT id, title, description, period
FROM content.milestones ORDER BY sort_position, id;

-- name: CreateWorkExperience :one
INSERT INTO content.work_experiences (sort_position, company, position, period, description, link, employment_type)
VALUES ((SELECT COALESCE(MAX(sort_position), -1) + 1 FROM content.work_experiences), $1, $2, $3, $4, $5, $6)
RETURNING id, company, position, period, description, link, employment_type;

-- name: UpdateWorkExperience :one
UPDATE content.work_experiences
SET company = COALESCE(sqlc.narg(company), company),
    position = COALESCE(sqlc.narg(position), position),
    period = COALESCE(sqlc.narg(period), period),
    description = COALESCE(sqlc.narg(description), description),
    link = NULLIF(COALESCE(sqlc.narg(link), link), ''),
    employment_type = COALESCE(sqlc.narg(employment_type), employment_type),
    updated_at = now()
WHERE id = $1
RETURNING id, company, position, period, description, link, employment_type;

-- name: DeleteWorkExperience :execrows
DELETE FROM content.work_experiences WHERE id = $1;

-- name: CreateEducation :one
INSERT INTO content.education (sort_position, university, degree, period, link)
VALUES ((SELECT COALESCE(MAX(sort_position), -1) + 1 FROM content.education), $1, $2, $3, $4)
RETURNING id, university, degree, period, link;

-- name: UpdateEducation :one
UPDATE content.education
SET university = COALESCE(sqlc.narg(university), university),
    degree = COALESCE(sqlc.narg(degree), degree),
    period = COALESCE(sqlc.narg(period), period),
    link = NULLIF(COALESCE(sqlc.narg(link), link), ''),
    updated_at = now()
WHERE id = $1
RETURNING id, university, degree, period, link;

-- name: DeleteEducation :execrows
DELETE FROM content.education WHERE id = $1;

-- name: CreateProject :one
INSERT INTO content.projects (sort_position, title, description, link, technologies)
VALUES ((SELECT COALESCE(MAX(sort_position), -1) + 1 FROM content.projects), $1, $2, $3, $4)
RETURNING id, title, description, link, technologies;

-- name: UpdateProject :one
UPDATE content.projects
SET title = COALESCE(sqlc.narg(title), title),
    description = COALESCE(sqlc.narg(description), description),
    link = NULLIF(COALESCE(sqlc.narg(link), link), ''),
    technologies = COALESCE(sqlc.narg(technologies)::text[], technologies),
    updated_at = now()
WHERE id = $1
RETURNING id, title, description, link, technologies;

-- name: DeleteProject :execrows
DELETE FROM content.projects WHERE id = $1;

-- name: CreateMilestone :one
INSERT INTO content.milestones (sort_position, title, description, period)
VALUES ((SELECT COALESCE(MAX(sort_position), -1) + 1 FROM content.milestones), $1, $2, $3)
RETURNING id, title, description, period;

-- name: UpdateMilestone :one
UPDATE content.milestones
SET title = COALESCE(sqlc.narg(title), title),
    description = COALESCE(sqlc.narg(description), description),
    period = COALESCE(sqlc.narg(period), period),
    updated_at = now()
WHERE id = $1
RETURNING id, title, description, period;

-- name: DeleteMilestone :execrows
DELETE FROM content.milestones WHERE id = $1;

-- name: ListWorkExperiencesIDs :many
SELECT id FROM content.work_experiences;

-- name: ReorderWorkExperiences :exec
UPDATE content.work_experiences AS t SET sort_position = o.ord::int, updated_at = now()
FROM unnest($1::uuid[]) WITH ORDINALITY AS o(id, ord) WHERE t.id = o.id;

-- name: ListEducationIDs :many
SELECT id FROM content.education;

-- name: ReorderEducation :exec
UPDATE content.education AS t SET sort_position = o.ord::int, updated_at = now()
FROM unnest($1::uuid[]) WITH ORDINALITY AS o(id, ord) WHERE t.id = o.id;

-- name: ListProjectsIDs :many
SELECT id FROM content.projects;

-- name: ReorderProjects :exec
UPDATE content.projects AS t SET sort_position = o.ord::int, updated_at = now()
FROM unnest($1::uuid[]) WITH ORDINALITY AS o(id, ord) WHERE t.id = o.id;

-- name: ListMilestonesIDs :many
SELECT id FROM content.milestones;

-- name: ReorderMilestones :exec
UPDATE content.milestones AS t SET sort_position = o.ord::int, updated_at = now()
FROM unnest($1::uuid[]) WITH ORDINALITY AS o(id, ord) WHERE t.id = o.id;

-- name: GetPublishState :one
SELECT version, published_version, changed_at, published_at FROM content.publish_state;

-- name: MarkPublished :exec
UPDATE content.publish_state SET published_version = GREATEST(published_version, $1), published_at = now();

-- name: CreateBlog :one
INSERT INTO content.blogs (slug, title, tldr, body, tags, cover_image_url, cover_image_alt, reading_minutes, published_on)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: GetBlog :one
SELECT * FROM content.blogs WHERE id = $1;

-- name: UpdateBlog :one
UPDATE content.blogs
SET slug = $2, title = $3, tldr = $4, body = $5, tags = $6, cover_image_url = $7,
    cover_image_alt = $8, reading_minutes = $9, published_on = $10, status = $11,
    first_ready_at = CASE WHEN $11 = 'ready' THEN COALESCE(first_ready_at, now()) ELSE first_ready_at END,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteBlog :execrows
DELETE FROM content.blogs WHERE id = $1;

-- name: ListReadyBlogs :many
SELECT * FROM content.blogs WHERE status = 'ready'
ORDER BY published_on DESC, first_ready_at DESC, id;

-- name: ListManagedBlogs :many
-- body is blanked, not omitted, so rows convert to the table model.
SELECT id, slug, title, tldr, ''::text AS body, tags, cover_image_url, cover_image_alt,
    reading_minutes, published_on, status, first_ready_at, created_at, updated_at
FROM content.blogs ORDER BY updated_at DESC, id
LIMIT sqlc.arg(page_limit)::int OFFSET sqlc.arg(page_offset)::bigint;

-- name: CountBlogs :one
SELECT count(*) FROM content.blogs;
