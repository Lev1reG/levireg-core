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
