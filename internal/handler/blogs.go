package handler

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Lev1reG/levireg-core/internal/db"
)

const (
	blogBodyLimit = 1 << 20
	maxSlugLen    = 200 // keeps the unique index entry within Postgres limits
	statusDraft   = "draft"
	statusReady   = "ready"
)

var (
	slugPattern   = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	slugSeparator = regexp.MustCompile(`[^a-z0-9]+`)
)

// BlogJSON is the public shape of a Blog. Body is nil only in the managed list.
type BlogJSON struct {
	ID             string   `json:"id"`
	Slug           string   `json:"slug"`
	Title          string   `json:"title"`
	TLDR           string   `json:"tldr"`
	Body           *string  `json:"body,omitempty"`
	Tags           []string `json:"tags"`
	CoverImageURL  *string  `json:"cover_image_url"`
	CoverImageAlt  *string  `json:"cover_image_alt"`
	ReadingMinutes *int32   `json:"reading_minutes"`
	PublishedOn    *string  `json:"published_on"`
	Status         string   `json:"status"`
}

// ManagedBlogJSON is what a Superadmin sees.
type ManagedBlogJSON struct {
	BlogJSON
	SlugLocked bool      `json:"slug_locked"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func blogJSON(b db.ContentBlog) BlogJSON {
	j := BlogJSON{ID: b.ID.String(), Slug: b.Slug, Title: b.Title, TLDR: b.Tldr, Body: &b.Body, Tags: nonNil(b.Tags),
		CoverImageURL: nonEmpty(b.CoverImageUrl), CoverImageAlt: nonEmpty(b.CoverImageAlt), Status: b.Status}
	if b.ReadingMinutes.Valid {
		j.ReadingMinutes = &b.ReadingMinutes.Int32
	}
	if b.PublishedOn.Valid {
		d := b.PublishedOn.Time.Format(time.DateOnly)
		j.PublishedOn = &d
	}
	return j
}

func managedBlogJSON(b db.ContentBlog) ManagedBlogJSON {
	return ManagedBlogJSON{BlogJSON: blogJSON(b), SlugLocked: b.FirstReadyAt.Valid,
		CreatedAt: b.CreatedAt.Time, UpdatedAt: b.UpdatedAt.Time}
}

// blogBody is the create and PATCH body; a nil field was omitted.
type blogBody struct {
	Slug           *string  `json:"slug"`
	Title          *string  `json:"title"`
	TLDR           *string  `json:"tldr"`
	Body           *string  `json:"body"`
	Tags           []string `json:"tags"`
	CoverImageURL  *string  `json:"cover_image_url"`
	CoverImageAlt  *string  `json:"cover_image_alt"`
	ReadingMinutes *int32   `json:"reading_minutes"`
	PublishedOn    *string  `json:"published_on"`
	Status         *string  `json:"status"` // PATCH only

	publishedOn pgtype.Date // parsed by validate
}

// optional trims *s (except the Markdown body, stored as written) and refuses NUL.
func (f fields) optional(name string, s *string, trim bool) {
	if s == nil {
		return
	}
	if trim {
		*s = strings.TrimSpace(*s)
	}
	if hasNUL(*s) {
		f.errs[name] = errNUL
	}
}

func (b *blogBody) validate(f fields) {
	if b.Title != nil || f.create {
		f.text("title", b.Title)
	}
	if b.Slug != nil && (len(*b.Slug) > maxSlugLen || !slugPattern.MatchString(*b.Slug)) {
		f.errs["slug"] = "must be up to 200 lowercase letters, digits and single hyphens"
	}
	f.optional("tldr", b.TLDR, true)
	f.optional("body", b.Body, false)
	f.optional("cover_image_alt", b.CoverImageAlt, true)
	if b.CoverImageURL != nil {
		// Not f.url's create branch: "" must stay "" to clear on PATCH.
		fields{errs: f.errs}.url("cover_image_url", &b.CoverImageURL)
	}
	for i := range b.Tags {
		if b.Tags[i] = strings.TrimSpace(b.Tags[i]); b.Tags[i] == "" {
			f.errs["tags"] = "items must not be empty"
		} else if hasNUL(b.Tags[i]) {
			f.errs["tags"] = errNUL
		}
	}
	if b.ReadingMinutes != nil && *b.ReadingMinutes < 1 {
		f.errs["reading_minutes"] = "must be at least 1"
	}
	if b.PublishedOn != nil {
		d, err := time.Parse(time.DateOnly, *b.PublishedOn)
		if err != nil || d.Year() < 1 {
			f.errs["published_on"] = "must be a date as YYYY-MM-DD"
		}
		b.publishedOn = pgtype.Date{Time: d, Valid: err == nil}
	}
	if b.Status != nil && *b.Status != statusDraft && *b.Status != statusReady {
		f.errs["status"] = "must be draft or ready"
	}
}

func set(dst, src *string) {
	if src != nil {
		*dst = *src
	}
}

// apply overlays the sent fields on the Blog.
func (b *blogBody) apply(row *db.ContentBlog) {
	set(&row.Slug, b.Slug)
	set(&row.Title, b.Title)
	set(&row.Tldr, b.TLDR)
	set(&row.Body, b.Body)
	set(&row.CoverImageUrl, b.CoverImageURL)
	set(&row.CoverImageAlt, b.CoverImageAlt)
	set(&row.Status, b.Status)
	if b.Tags != nil {
		row.Tags = b.Tags
	}
	if b.ReadingMinutes != nil {
		row.ReadingMinutes = pgtype.Int4{Int32: *b.ReadingMinutes, Valid: true}
	}
	if b.publishedOn.Valid {
		row.PublishedOn = b.publishedOn
	}
}

// readyErrors reports what a Ready Blog is missing.
func readyErrors(b db.ContentBlog) map[string]string {
	errs := map[string]string{}
	const msg = "is required for a Ready Blog"
	if b.Tldr == "" {
		errs["tldr"] = msg
	}
	if strings.TrimSpace(b.Body) == "" {
		errs["body"] = msg
	}
	if !b.ReadingMinutes.Valid {
		errs["reading_minutes"] = msg
	}
	if b.CoverImageUrl != "" && b.CoverImageAlt == "" {
		errs["cover_image_alt"] = msg
	}
	return errs
}

func slugify(title string) string {
	s := strings.Trim(slugSeparator.ReplaceAllString(strings.ToLower(title), "-"), "-")
	return strings.TrimRight(s[:min(len(s), maxSlugLen)], "-")
}

func (c Content) blogBody(w http.ResponseWriter, r *http.Request, create bool) (blogBody, bool) {
	b, sent, ok := decodeBody[blogBody](w, r, blogBodyLimit)
	if !ok {
		return b, false
	}
	// Checked on the decoded field: JSON keys match ignoring case.
	if create && b.Status != nil {
		WriteError(w, http.StatusBadRequest, CodeBadRequest, `invalid JSON body: unknown field "status"`, nil)
		return b, false
	}
	f := fields{errs: map[string]string{}, create: create}
	b.validate(f)
	return b, f.check(w, sent)
}

func invalidBlog(w http.ResponseWriter, errs map[string]string) {
	WriteError(w, http.StatusUnprocessableEntity, CodeValidationFailed, "invalid blog", errs)
}

// respondBlog maps the outcome of an insert or update.
func respondBlog(w http.ResponseWriter, r *http.Request, status int, row db.ContentBlog, err error) {
	switch {
	case isNameTaken(err, "blogs_slug_key"):
		WriteError(w, http.StatusConflict, CodeSlugTaken, "slug already used", nil)
	case err != nil:
		serverError(w, r, err)
	default:
		Write(w, status, managedBlogJSON(row))
	}
}

// CreateBlog serves POST /content/blogs. The new Blog is a Draft.
func (c Content) CreateBlog(w http.ResponseWriter, r *http.Request) {
	b, ok := c.blogBody(w, r, true)
	if !ok {
		return
	}
	row := db.ContentBlog{Tags: []string{}}
	b.apply(&row)
	if b.Slug == nil {
		if row.Slug = slugify(row.Title); row.Slug == "" {
			invalidBlog(w, map[string]string{"slug": "cannot be derived from the title, send one"})
			return
		}
	}
	row, err := c.Q.CreateBlog(r.Context(), db.CreateBlogParams{Slug: row.Slug, Title: row.Title, Tldr: row.Tldr,
		Body: row.Body, Tags: row.Tags, CoverImageUrl: row.CoverImageUrl, CoverImageAlt: row.CoverImageAlt,
		ReadingMinutes: row.ReadingMinutes, PublishedOn: row.PublishedOn})
	respondBlog(w, r, http.StatusCreated, row, err)
}

// UpdateBlog serves PATCH /content/blogs/{id}. The Ready rules apply to the
// Blog as it would be after the change.
func (c Content) UpdateBlog(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		contentNotFound(w)
		return
	}
	b, ok := c.blogBody(w, r, false)
	if !ok {
		return
	}
	c.blogMu.Lock()
	defer c.blogMu.Unlock()
	row, err := c.Q.GetBlog(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		contentNotFound(w)
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	locked := b.Slug != nil && *b.Slug != row.Slug && row.FirstReadyAt.Valid
	b.apply(&row)
	errs := map[string]string{}
	if row.Status == statusReady {
		errs = readyErrors(row)
	}
	if locked {
		errs["slug"] = "is locked since the Blog was first Ready"
	}
	if len(errs) > 0 {
		invalidBlog(w, errs)
		return
	}
	if row.Status == statusReady {
		if !row.PublishedOn.Valid {
			y, m, d := time.Now().In(jakarta).Date()
			row.PublishedOn = pgtype.Date{Time: time.Date(y, m, d, 0, 0, 0, 0, time.UTC), Valid: true}
		}
	}
	row, err = c.Q.UpdateBlog(r.Context(), db.UpdateBlogParams{ID: id, Slug: row.Slug, Title: row.Title, Tldr: row.Tldr,
		Body: row.Body, Tags: row.Tags, CoverImageUrl: row.CoverImageUrl, CoverImageAlt: row.CoverImageAlt,
		ReadingMinutes: row.ReadingMinutes, PublishedOn: row.PublishedOn, Status: row.Status})
	respondBlog(w, r, http.StatusOK, row, err)
}

// GetBlog serves GET /content/blogs/{id}, Draft or Ready.
func (c Content) GetBlog(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		contentNotFound(w)
		return
	}
	row, err := c.Q.GetBlog(r.Context(), id)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		contentNotFound(w)
	case err != nil:
		serverError(w, r, err)
	default:
		Write(w, http.StatusOK, managedBlogJSON(row))
	}
}

// DeleteBlog serves DELETE /content/blogs/{id}.
func (c Content) DeleteBlog(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		contentNotFound(w)
		return
	}
	c.blogMu.Lock()
	defer c.blogMu.Unlock()
	n, err := c.Q.DeleteBlog(r.Context(), id)
	switch {
	case err != nil:
		serverError(w, r, err)
	case n == 0:
		contentNotFound(w)
	default:
		WriteCode(w, http.StatusOK, CodeOK, "deleted")
	}
}

// ListBlogs serves the public GET /content/blogs: Ready Blogs with bodies.
func (c Content) ListBlogs(w http.ResponseWriter, r *http.Request) {
	list(w, r, func(r *http.Request) ([]BlogJSON, error) {
		rows, err := c.Q.ListReadyBlogs(r.Context())
		return mapRows(rows, blogJSON), err
	})
}

// ListManagedBlogs serves GET /content/blogs/manage: every Blog, without bodies.
func (c Content) ListManagedBlogs(w http.ResponseWriter, r *http.Request) {
	p, errs := ParsePagination(r)
	if len(errs) > 0 {
		WriteError(w, http.StatusUnprocessableEntity, CodeValidationFailed, "invalid query", errs)
		return
	}
	total, err := c.Q.CountBlogs(r.Context())
	if err != nil {
		serverError(w, r, err)
		return
	}
	rows, err := c.Q.ListManagedBlogs(r.Context(), db.ListManagedBlogsParams{PageLimit: int32(p.PerPage), PageOffset: int64(p.Offset())})
	if err != nil {
		serverError(w, r, err)
		return
	}
	items := mapRows(rows, func(row db.ListManagedBlogsRow) ManagedBlogJSON {
		j := managedBlogJSON(db.ContentBlog(row))
		j.Body = nil
		return j
	})
	WriteList(w, items, Meta{Page: p.Page, PerPage: p.PerPage, Total: int(total)})
}
