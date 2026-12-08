package handler

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"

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
	}
}

// link trims *s in place and requires an absolute http(s) URL; omitted is fine.
func (f fields) link(s *string) {
	if s == nil {
		return
	}
	*s = strings.TrimSpace(*s)
	if u, err := url.Parse(*s); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		f.errs["link"] = "must be an absolute http(s) URL"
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
	f.link(b.Link)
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
	f.link(b.Link)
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
	f.link(b.Link)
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
	validate func(*B, fields)
	create   func(context.Context, B) (R, error)
	update   func(context.Context, pgtype.UUID, B) (R, error)
	remove   func(context.Context, pgtype.UUID) (int64, error)
}

type writer interface {
	Create(http.ResponseWriter, *http.Request)
	Update(http.ResponseWriter, *http.Request)
	Delete(http.ResponseWriter, *http.Request)
}

func contentNotFound(w http.ResponseWriter) {
	WriteError(w, http.StatusNotFound, CodeContentNotFound, "content item not found", nil)
}

func (x resource[B, R]) body(w http.ResponseWriter, r *http.Request, create bool) (b B, ok bool) {
	if !decode(w, r, &b) {
		return b, false
	}
	f := fields{errs: map[string]string{}, create: create}
	x.validate(&b, f)
	if len(f.errs) > 0 {
		WriteError(w, http.StatusUnprocessableEntity, CodeValidationFailed, "invalid content item", f.errs)
		return b, false
	}
	return b, true
}

func (x resource[B, R]) Create(w http.ResponseWriter, r *http.Request) {
	b, ok := x.body(w, r, true)
	if !ok {
		return
	}
	item, err := x.create(r.Context(), b)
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
	n, err := x.remove(r.Context(), id)
	switch {
	case err != nil:
		serverError(w, r, err)
	case n == 0:
		contentNotFound(w)
	default:
		WriteCode(w, http.StatusOK, CodeOK, "deleted")
	}
}

// writers maps the {collection} path segment to its write handlers.
func (c Content) writers() map[string]writer {
	q := c.Q
	return map[string]writer{
		"work-experiences": resource[workBody, WorkExperienceJSON]{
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
			remove: q.DeleteWorkExperience,
		},
		"education": resource[educationBody, EducationJSON]{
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
			remove: q.DeleteEducation,
		},
		"projects": resource[projectBody, ProjectJSON]{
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
			remove: q.DeleteProject,
		},
		"journey": resource[milestoneBody, MilestoneJSON]{
			validate: (*milestoneBody).validate,
			create: func(ctx context.Context, b milestoneBody) (MilestoneJSON, error) {
				row, err := q.CreateMilestone(ctx, db.CreateMilestoneParams{Title: *b.Title, Description: *b.Description, Period: *b.Period})
				return milestoneJSON(db.ListMilestonesRow(row)), err
			},
			update: func(ctx context.Context, id pgtype.UUID, b milestoneBody) (MilestoneJSON, error) {
				row, err := q.UpdateMilestone(ctx, db.UpdateMilestoneParams{ID: id, Title: text(b.Title), Description: text(b.Description), Period: text(b.Period)})
				return milestoneJSON(db.ListMilestonesRow(row)), err
			},
			remove: q.DeleteMilestone,
		},
	}
}

// dispatch routes to the {collection} writer; unknown collections 404.
func (c Content) dispatch(w http.ResponseWriter, r *http.Request, pick func(writer) http.HandlerFunc) {
	wr, ok := c.writers()[chi.URLParam(r, "collection")]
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
