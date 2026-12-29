package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Lev1reG/levireg-core/internal/db"
)

var employmentTypes = []string{"Full-Time", "Part-Time", "Internship", "Contract", "Freelance"}

// fields collects Field errors. On create every field is required; on PATCH a
// nil (omitted) field is skipped.
type fields struct {
	errs   map[string]string
	create bool
}

// text trims *s in place and requires it non-empty.
func (f fields) text(name string, s *string) {
	if s == nil {
		if f.create {
			f.errs[name] = "is required"
		}
		return
	}
	if *s = strings.TrimSpace(*s); *s == "" {
		f.errs[name] = "is required"
	} else if hasNUL(*s) {
		f.errs[name] = errNUL
	}
}

// errNUL: Postgres text cannot hold NUL, so reject it before the insert 500s.
const errNUL = "must not contain NUL characters"

func hasNUL(s string) bool { return strings.IndexByte(s, 0) >= 0 }

// link is url for the "link" field.
func (f fields) link(p **string) { f.url("link", p) }

// url trims *p and requires an absolute http(s) URL; omitted is fine. An
// empty string means "no link": it is dropped on create and clears on PATCH.
func (f fields) url(name string, p **string) {
	s := *p
	if s == nil {
		return
	}
	if *s = strings.TrimSpace(*s); *s == "" {
		if f.create {
			*p = nil
		}
		return
	}
	if u, err := url.Parse(*s); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		f.errs[name] = "must be an absolute http(s) URL"
	} else if hasNUL(*s) {
		f.errs[name] = errNUL
	}
}

func (f fields) employmentType(s *string) {
	if f.text("employment_type", s); s != nil && *s != "" && !slices.Contains(employmentTypes, *s) {
		f.errs["employment_type"] = "must be one of " + strings.Join(employmentTypes, ", ")
	}
}

func (f fields) technologies(t []string) {
	if t == nil {
		if f.create {
			f.errs["technologies"] = "is required"
		}
		return
	}
	if len(t) == 0 {
		f.errs["technologies"] = "must have at least 1 item"
	}
	for i := range t {
		if t[i] = strings.TrimSpace(t[i]); t[i] == "" {
			f.errs["technologies"] = "items must not be empty"
		} else if hasNUL(t[i]) {
			f.errs["technologies"] = errNUL
		}
	}
}

type workBody struct {
	Company        *string `json:"company"`
	Position       *string `json:"position"`
	Period         *string `json:"period"`
	Description    *string `json:"description"`
	Link           *string `json:"link"`
	EmploymentType *string `json:"employment_type"`
}

func (b *workBody) validate(f fields) {
	f.text("company", b.Company)
	f.text("position", b.Position)
	f.text("period", b.Period)
	f.text("description", b.Description)
	f.link(&b.Link)
	f.employmentType(b.EmploymentType)
}

type educationBody struct {
	University *string `json:"university"`
	Degree     *string `json:"degree"`
	Period     *string `json:"period"`
	Link       *string `json:"link"`
}

func (b *educationBody) validate(f fields) {
	f.text("university", b.University)
	f.text("degree", b.Degree)
	f.text("period", b.Period)
	f.link(&b.Link)
}

type projectBody struct {
	Title        *string  `json:"title"`
	Description  *string  `json:"description"`
	Link         *string  `json:"link"`
	Technologies []string `json:"technologies"`
}

func (b *projectBody) validate(f fields) {
	f.text("title", b.Title)
	f.text("description", b.Description)
	f.link(&b.Link)
	f.technologies(b.Technologies)
}

type milestoneBody struct {
	Title       *string `json:"title"`
	Description *string `json:"description"`
	Period      *string `json:"period"`
}

func (b *milestoneBody) validate(f fields) {
	f.text("title", b.Title)
	f.text("description", b.Description)
	f.text("period", b.Period)
}

// resource wires one Content collection's write endpoints. B is the request
// body, R the JSON item.
type resource[B any, R any] struct {
	// mu serialises creates so concurrent appends get distinct positions.
	// shortcut: process-local, fine for the single-instance deploy; use an
	// advisory lock in a tx if the backend ever runs replicated.
	mu       *sync.Mutex
	validate func(*B, fields)
	create   func(context.Context, B) (R, error)
	update   func(context.Context, pgtype.UUID, B) (R, error)
	remove   func(context.Context, pgtype.UUID) (int64, error)
	ids      func(context.Context) ([]pgtype.UUID, error)
	reorder  func(context.Context, []pgtype.UUID) error
}

type writer interface {
	Create(http.ResponseWriter, *http.Request)
	Update(http.ResponseWriter, *http.Request)
	Delete(http.ResponseWriter, *http.Request)
	Reorder(http.ResponseWriter, *http.Request)
}

func contentNotFound(w http.ResponseWriter) {
	WriteError(w, http.StatusNotFound, CodeContentNotFound, "content item not found", nil)
}

// decodeBody decodes strictly: unknown fields and trailing data are 400. sent
// holds the raw fields, so callers can tell omitted from null.
func decodeBody[B any](w http.ResponseWriter, r *http.Request, limit int64) (b B, sent map[string]json.RawMessage, ok bool) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err == nil {
		err = json.Unmarshal(raw, &sent)
	}
	if err == nil {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		err = dec.Decode(&b)
	}
	if err != nil {
		WriteError(w, http.StatusBadRequest, CodeBadRequest, "invalid JSON body: "+err.Error(), nil)
		return b, sent, false
	}
	return b, sent, true
}

// check refuses an explicit null (so it can't pass for "omitted") and a PATCH
// with no field, then writes the collected Field errors, if any.
func (f fields) check(w http.ResponseWriter, sent map[string]json.RawMessage) bool {
	for k, v := range sent {
		if string(v) == "null" {
			f.errs[k] = "must not be null"
		}
	}
	if !f.create && len(sent) == 0 {
		f.errs["body"] = "must send at least one field"
	}
	if len(f.errs) > 0 {
		WriteError(w, http.StatusUnprocessableEntity, CodeValidationFailed, "invalid content item", f.errs)
		return false
	}
	return true
}

func (x resource[B, R]) body(w http.ResponseWriter, r *http.Request, create bool) (B, bool) {
	b, sent, ok := decodeBody[B](w, r, 1<<16)
	if !ok {
		return b, false
	}
	f := fields{errs: map[string]string{}, create: create}
	x.validate(&b, f)
	return b, f.check(w, sent)
}

func (x resource[B, R]) Create(w http.ResponseWriter, r *http.Request) {
	b, ok := x.body(w, r, true)
	if !ok {
		return
	}
	x.mu.Lock()
	item, err := x.create(r.Context(), b)
	x.mu.Unlock()
	if err != nil {
		serverError(w, r, err)
		return
	}
	Write(w, http.StatusCreated, item)
}

func (x resource[B, R]) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		contentNotFound(w)
		return
	}
	b, ok := x.body(w, r, false)
	if !ok {
		return
	}
	item, err := x.update(r.Context(), id, b)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		contentNotFound(w)
	case err != nil:
		serverError(w, r, err)
	default:
		Write(w, http.StatusOK, item)
	}
}

func (x resource[B, R]) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		contentNotFound(w)
		return
	}
	x.mu.Lock() // serialise with Reorder's id check
	n, err := x.remove(r.Context(), id)
	x.mu.Unlock()
	switch {
	case err != nil:
		serverError(w, r, err)
	case n == 0:
		contentNotFound(w)
	default:
		WriteCode(w, http.StatusOK, CodeOK, "deleted")
	}
}

// Reorder sets positions from the full ordered id list. The single UPDATE is
// one statement, so a failure never leaves a half-swapped order; mu keeps a
// concurrent create or delete from slipping in between the id check and the
// update (process-local, see resource.mu).
func (x resource[B, R]) Reorder(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []string `json:"ids"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil || dec.More() {
		WriteError(w, http.StatusBadRequest, CodeBadRequest, "invalid JSON body", nil)
		return
	}
	invalid := func(msg string) {
		WriteError(w, http.StatusUnprocessableEntity, CodeValidationFailed, "invalid order", map[string]string{"ids": msg})
	}
	if body.IDs == nil {
		invalid("is required")
		return
	}
	ids := make([]pgtype.UUID, len(body.IDs))
	seen := make(map[pgtype.UUID]bool, len(ids))
	for i, s := range body.IDs {
		if ids[i].Scan(s) != nil {
			invalid("must contain only valid ids")
			return
		}
		if seen[ids[i]] {
			invalid("must not contain duplicate ids")
			return
		}
		seen[ids[i]] = true
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	current, err := x.ids(r.Context())
	if err != nil {
		serverError(w, r, err)
		return
	}
	if len(current) != len(ids) {
		invalid("must contain every current id exactly once")
		return
	}
	for _, id := range current {
		if !seen[id] {
			invalid("must contain every current id exactly once")
			return
		}
	}
	if err := x.reorder(r.Context(), ids); err != nil {
		serverError(w, r, err)
		return
	}
	WriteCode(w, http.StatusOK, CodeOK, "reordered")
}

// NewContent builds the Content handlers; the write resources (and their
// create locks) live as long as the handler.
func NewContent(q *db.Queries) Content {
	return Content{Q: q, writers: writers(q), blogMu: new(sync.Mutex)}
}

// writers maps the {collection} path segment to its write handlers.
func writers(q *db.Queries) map[string]writer {
	return map[string]writer{
		"work-experiences": resource[workBody, WorkExperienceJSON]{
			mu:       new(sync.Mutex),
			validate: (*workBody).validate,
			create: func(ctx context.Context, b workBody) (WorkExperienceJSON, error) {
				row, err := q.CreateWorkExperience(ctx, db.CreateWorkExperienceParams{Company: *b.Company, Position: *b.Position,
					Period: *b.Period, Description: *b.Description, Link: text(b.Link), EmploymentType: *b.EmploymentType})
				return workJSON(db.ListWorkExperiencesRow(row)), err
			},
			update: func(ctx context.Context, id pgtype.UUID, b workBody) (WorkExperienceJSON, error) {
				row, err := q.UpdateWorkExperience(ctx, db.UpdateWorkExperienceParams{ID: id, Company: text(b.Company), Position: text(b.Position),
					Period: text(b.Period), Description: text(b.Description), Link: text(b.Link), EmploymentType: text(b.EmploymentType)})
				return workJSON(db.ListWorkExperiencesRow(row)), err
			},
			remove:  q.DeleteWorkExperience,
			ids:     q.ListWorkExperiencesIDs,
			reorder: q.ReorderWorkExperiences,
		},
		"education": resource[educationBody, EducationJSON]{
			mu:       new(sync.Mutex),
			validate: (*educationBody).validate,
			create: func(ctx context.Context, b educationBody) (EducationJSON, error) {
				row, err := q.CreateEducation(ctx, db.CreateEducationParams{University: *b.University, Degree: *b.Degree, Period: *b.Period, Link: text(b.Link)})
				return educationJSON(db.ListEducationRow(row)), err
			},
			update: func(ctx context.Context, id pgtype.UUID, b educationBody) (EducationJSON, error) {
				row, err := q.UpdateEducation(ctx, db.UpdateEducationParams{ID: id, University: text(b.University), Degree: text(b.Degree),
					Period: text(b.Period), Link: text(b.Link)})
				return educationJSON(db.ListEducationRow(row)), err
			},
			remove:  q.DeleteEducation,
			ids:     q.ListEducationIDs,
			reorder: q.ReorderEducation,
		},
		"projects": resource[projectBody, ProjectJSON]{
			mu:       new(sync.Mutex),
			validate: (*projectBody).validate,
			create: func(ctx context.Context, b projectBody) (ProjectJSON, error) {
				row, err := q.CreateProject(ctx, db.CreateProjectParams{Title: *b.Title, Description: *b.Description, Link: text(b.Link), Technologies: b.Technologies})
				return projectJSON(db.ListProjectsRow(row)), err
			},
			update: func(ctx context.Context, id pgtype.UUID, b projectBody) (ProjectJSON, error) {
				row, err := q.UpdateProject(ctx, db.UpdateProjectParams{ID: id, Title: text(b.Title), Description: text(b.Description),
					Link: text(b.Link), Technologies: b.Technologies})
				return projectJSON(db.ListProjectsRow(row)), err
			},
			remove:  q.DeleteProject,
			ids:     q.ListProjectsIDs,
			reorder: q.ReorderProjects,
		},
		"journey": resource[milestoneBody, MilestoneJSON]{
			mu:       new(sync.Mutex),
			validate: (*milestoneBody).validate,
			create: func(ctx context.Context, b milestoneBody) (MilestoneJSON, error) {
				row, err := q.CreateMilestone(ctx, db.CreateMilestoneParams{Title: *b.Title, Description: *b.Description, Period: *b.Period})
				return milestoneJSON(db.ListMilestonesRow(row)), err
			},
			update: func(ctx context.Context, id pgtype.UUID, b milestoneBody) (MilestoneJSON, error) {
				row, err := q.UpdateMilestone(ctx, db.UpdateMilestoneParams{ID: id, Title: text(b.Title), Description: text(b.Description), Period: text(b.Period)})
				return milestoneJSON(db.ListMilestonesRow(row)), err
			},
			remove:  q.DeleteMilestone,
			ids:     q.ListMilestonesIDs,
			reorder: q.ReorderMilestones,
		},
	}
}

// dispatch routes to the {collection} writer; unknown collections 404.
func (c Content) dispatch(w http.ResponseWriter, r *http.Request, pick func(writer) http.HandlerFunc) {
	wr, ok := c.writers[chi.URLParam(r, "collection")]
	if !ok {
		contentNotFound(w)
		return
	}
	pick(wr)(w, r)
}

// Create serves POST /content/{collection}.
func (c Content) Create(w http.ResponseWriter, r *http.Request) {
	c.dispatch(w, r, func(x writer) http.HandlerFunc { return x.Create })
}

// Update serves PATCH /content/{collection}/{id}; omitted fields stay.
func (c Content) Update(w http.ResponseWriter, r *http.Request) {
	c.dispatch(w, r, func(x writer) http.HandlerFunc { return x.Update })
}

// Delete serves DELETE /content/{collection}/{id}.
func (c Content) Delete(w http.ResponseWriter, r *http.Request) {
	c.dispatch(w, r, func(x writer) http.HandlerFunc { return x.Delete })
}

// Reorder serves PUT /content/{collection}/order.
func (c Content) Reorder(w http.ResponseWriter, r *http.Request) {
	c.dispatch(w, r, func(x writer) http.HandlerFunc { return x.Reorder })
}
