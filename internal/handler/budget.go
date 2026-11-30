package handler

import (
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Lev1reG/levireg-core/internal/db"
)

// Budget serves the /budget endpoints. Every query is scoped to the signed-in
// User, so another User's rows behave exactly like missing ones.
type Budget struct {
	Q *db.Queries
}

// CategoryJSON is the public shape of a Category.
type CategoryJSON struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Direction string    `json:"direction"`
	CreatedAt time.Time `json:"created_at"`
}

func toCategoryJSON(c db.BudgetCategory) CategoryJSON {
	return CategoryJSON{ID: c.ID.String(), Name: c.Name, Direction: c.Direction, CreatedAt: c.CreatedAt.Time}
}

type categoryBody struct {
	Name      *string `json:"name"`
	Direction *string `json:"direction"`
}

// validate trims Name in place and returns Field errors. Create requires both
// fields; PATCH validates only those present.
func (b *categoryBody) validate(create bool) map[string]string {
	errs := map[string]string{}
	if b.Name == nil {
		if create {
			errs["name"] = "is required"
		}
	} else {
		n := strings.TrimSpace(*b.Name)
		b.Name = &n
		if l := utf8.RuneCountInString(n); l < 1 || l > 50 {
			errs["name"] = "must be 1 to 50 characters"
		}
	}
	if b.Direction == nil {
		if create {
			errs["direction"] = "is required"
		}
	} else if d := *b.Direction; d != "income" && d != "expense" {
		errs["direction"] = "must be income or expense"
	}
	return errs
}

func text(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}

// isNameTaken reports a unique violation on the named index.
func isNameTaken(err error, index string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == index
}

// isInUse reports a restrict or foreign-key violation: the row is still referenced.
func isInUse(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (pgErr.Code == "23001" || pgErr.Code == "23503")
}

func categoryNotFound(w http.ResponseWriter) {
	WriteError(w, http.StatusNotFound, CodeCategoryNotFound, "category not found", nil)
}

func writeCategoryInUse(w http.ResponseWriter) {
	WriteError(w, http.StatusConflict, CodeCategoryInUse, "category has transactions", nil)
}

// pathID parses the {id} path parameter; ok is false for a malformed UUID.
func pathID(r *http.Request) (id pgtype.UUID, ok bool) {
	return id, id.Scan(chi.URLParam(r, "id")) == nil
}

// ListCategories serves GET /budget/categories, unpaginated.
func (b Budget) ListCategories(w http.ResponseWriter, r *http.Request) {
	rows, err := b.Q.ListCategories(r.Context(), currentUser(r).Username)
	if err != nil {
		serverError(w, r, err)
		return
	}
	items := make([]CategoryJSON, len(rows))
	for i, c := range rows {
		items[i] = toCategoryJSON(c)
	}
	Write(w, http.StatusOK, items)
}

// CreateCategory serves POST /budget/categories.
func (b Budget) CreateCategory(w http.ResponseWriter, r *http.Request) {
	var body categoryBody
	if !decode(w, r, &body) {
		return
	}
	if errs := body.validate(true); len(errs) > 0 {
		WriteError(w, http.StatusUnprocessableEntity, CodeValidationFailed, "invalid category", errs)
		return
	}
	c, err := b.Q.CreateCategory(r.Context(), db.CreateCategoryParams{
		Username: currentUser(r).Username, Name: *body.Name, Direction: *body.Direction,
	})
	b.respondCategory(w, r, http.StatusCreated, c, err)
}

// UpdateCategory serves PATCH /budget/categories/{id}; omitted fields stay.
func (b Budget) UpdateCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		categoryNotFound(w)
		return
	}
	var body categoryBody
	if !decode(w, r, &body) {
		return
	}
	if errs := body.validate(false); len(errs) > 0 {
		WriteError(w, http.StatusUnprocessableEntity, CodeValidationFailed, "invalid category", errs)
		return
	}
	c, err := b.Q.UpdateCategory(r.Context(), db.UpdateCategoryParams{
		ID: id, Username: currentUser(r).Username, Name: text(body.Name), Direction: text(body.Direction),
	})
	b.respondCategory(w, r, http.StatusOK, c, err)
}

func (b Budget) respondCategory(w http.ResponseWriter, r *http.Request, status int, c db.BudgetCategory, err error) {
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		categoryNotFound(w)
	case isNameTaken(err, "categories_username_direction_name_key"):
		WriteError(w, http.StatusConflict, CodeCategoryNameTaken, "category name already used for this direction", nil)
	case isInUse(err):
		writeCategoryInUse(w)
	case err != nil:
		serverError(w, r, err)
	default:
		Write(w, status, toCategoryJSON(c))
	}
}

// DeleteCategory serves DELETE /budget/categories/{id}.
func (b Budget) DeleteCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		categoryNotFound(w)
		return
	}
	n, err := b.Q.DeleteCategory(r.Context(), db.DeleteCategoryParams{ID: id, Username: currentUser(r).Username})
	if isInUse(err) {
		writeCategoryInUse(w)
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	if n == 0 {
		categoryNotFound(w)
		return
	}
	WriteCode(w, http.StatusOK, CodeOK, "deleted")
}
