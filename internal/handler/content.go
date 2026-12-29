package handler

import (
	"errors"
	"net/http"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Lev1reG/levireg-core/internal/db"
)

// Content serves the /content endpoints. Reads are public; writes sit behind
// RequireSuperadmin.
type Content struct {
	Q       *db.Queries
	writers map[string]writer // set by NewContent
	// blogMu serialises Blog writes, so the rules are checked against the row
	// being replaced. shortcut: process-local, like resource.mu; use SELECT FOR
	// UPDATE in a tx if the backend ever runs replicated.
	blogMu *sync.Mutex
}

// HeroJSON is the public shape of the Hero.
type HeroJSON struct {
	Phrases     []string `json:"phrases"`
	Description string   `json:"description"`
}

type WorkExperienceJSON struct {
	ID             string  `json:"id"`
	Company        string  `json:"company"`
	Position       string  `json:"position"`
	Period         string  `json:"period"`
	Description    string  `json:"description"`
	Link           *string `json:"link"`
	EmploymentType string  `json:"employment_type"`
}

type EducationJSON struct {
	ID         string  `json:"id"`
	University string  `json:"university"`
	Degree     string  `json:"degree"`
	Period     string  `json:"period"`
	Link       *string `json:"link"`
}

type ProjectJSON struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Description  string   `json:"description"`
	Link         *string  `json:"link"`
	Technologies []string `json:"technologies"`
}

type MilestoneJSON struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Period      string `json:"period"`
}

// ContentJSON is the aggregate returned by GET /content.
type ContentJSON struct {
	Hero            HeroJSON             `json:"hero"`
	WorkExperiences []WorkExperienceJSON `json:"work_experiences"`
	Education       []EducationJSON      `json:"education"`
	Projects        []ProjectJSON        `json:"projects"`
	Journey         []MilestoneJSON      `json:"journey"`
}

func link(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}

// nonNil keeps empty slices serializing as [], never null.
func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func mapRows[A, B any](rows []A, f func(A) B) []B {
	out := make([]B, len(rows))
	for i, r := range rows {
		out[i] = f(r)
	}
	return out
}

func workJSON(w db.ListWorkExperiencesRow) WorkExperienceJSON {
	return WorkExperienceJSON{ID: w.ID.String(), Company: w.Company, Position: w.Position, Period: w.Period,
		Description: w.Description, Link: link(w.Link), EmploymentType: w.EmploymentType}
}

func educationJSON(e db.ListEducationRow) EducationJSON {
	return EducationJSON{ID: e.ID.String(), University: e.University, Degree: e.Degree, Period: e.Period, Link: link(e.Link)}
}

func projectJSON(p db.ListProjectsRow) ProjectJSON {
	return ProjectJSON{ID: p.ID.String(), Title: p.Title, Description: p.Description, Link: link(p.Link), Technologies: nonNil(p.Technologies)}
}

func milestoneJSON(m db.ListMilestonesRow) MilestoneJSON {
	return MilestoneJSON{ID: m.ID.String(), Title: m.Title, Description: m.Description, Period: m.Period}
}

func (c Content) hero(r *http.Request) (HeroJSON, error) {
	h, err := c.Q.GetHero(r.Context())
	return HeroJSON{Phrases: nonNil(h.Phrases), Description: h.Description}, err
}

func (c Content) workExperiences(r *http.Request) ([]WorkExperienceJSON, error) {
	rows, err := c.Q.ListWorkExperiences(r.Context())
	return mapRows(rows, workJSON), err
}

func (c Content) education(r *http.Request) ([]EducationJSON, error) {
	rows, err := c.Q.ListEducation(r.Context())
	return mapRows(rows, educationJSON), err
}

func (c Content) projects(r *http.Request) ([]ProjectJSON, error) {
	rows, err := c.Q.ListProjects(r.Context())
	return mapRows(rows, projectJSON), err
}

func (c Content) journey(r *http.Request) ([]MilestoneJSON, error) {
	rows, err := c.Q.ListMilestones(r.Context())
	return mapRows(rows, milestoneJSON), err
}

// list serves one unpaginated collection.
func list[T any](w http.ResponseWriter, r *http.Request, fetch func(*http.Request) ([]T, error)) {
	items, err := fetch(r)
	if err != nil {
		serverError(w, r, err)
		return
	}
	Write(w, http.StatusOK, items)
}

func (c Content) ListWorkExperiences(w http.ResponseWriter, r *http.Request) {
	list(w, r, c.workExperiences)
}
func (c Content) ListEducation(w http.ResponseWriter, r *http.Request) { list(w, r, c.education) }
func (c Content) ListProjects(w http.ResponseWriter, r *http.Request)  { list(w, r, c.projects) }
func (c Content) ListJourney(w http.ResponseWriter, r *http.Request)   { list(w, r, c.journey) }

// Get serves GET /content: everything, each list ordered by position.
func (c Content) Get(w http.ResponseWriter, r *http.Request) {
	var out ContentJSON
	var errs [5]error
	out.Hero, errs[0] = c.hero(r)
	out.WorkExperiences, errs[1] = c.workExperiences(r)
	out.Education, errs[2] = c.education(r)
	out.Projects, errs[3] = c.projects(r)
	out.Journey, errs[4] = c.journey(r)
	if err := errors.Join(errs[:]...); err != nil {
		serverError(w, r, err)
		return
	}
	Write(w, http.StatusOK, out)
}

// ReplaceHero serves PUT /content/hero.
func (c Content) ReplaceHero(w http.ResponseWriter, r *http.Request) {
	var body HeroJSON
	if !decode(w, r, &body) {
		return
	}
	errs := map[string]string{}
	body.Description = strings.TrimSpace(body.Description)
	if body.Description == "" {
		errs["description"] = "is required"
	}
	if len(body.Phrases) == 0 {
		errs["phrases"] = "must have at least 1 item"
	}
	for i, p := range body.Phrases {
		if body.Phrases[i] = strings.TrimSpace(p); body.Phrases[i] == "" {
			errs["phrases"] = "items must not be empty"
		}
	}
	if len(errs) > 0 {
		WriteError(w, http.StatusUnprocessableEntity, CodeValidationFailed, "invalid hero", errs)
		return
	}
	h, err := c.Q.ReplaceHero(r.Context(), db.ReplaceHeroParams{Phrases: body.Phrases, Description: body.Description})
	if err != nil {
		serverError(w, r, err)
		return
	}
	Write(w, http.StatusOK, HeroJSON{Phrases: h.Phrases, Description: h.Description})
}
