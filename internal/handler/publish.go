package handler

import (
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"go.uber.org/zap"

	"github.com/Lev1reG/levireg-core/internal/db"
	"github.com/Lev1reG/levireg-core/internal/logger"
)

// PublishStatusJSON is the data of GET /content/publish.
type PublishStatusJSON struct {
	UnpublishedChanges bool       `json:"unpublished_changes"`
	ChangedAt          *time.Time `json:"changed_at"`
	PublishedAt        *time.Time `json:"published_at"`
}

func timePtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}

// PublishStatus reports whether Content changed since the last Publish.
func PublishStatus(q *db.Queries) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s, err := q.GetPublishState(r.Context())
		if err != nil {
			serverError(w, r, err)
			return
		}
		Write(w, http.StatusOK, PublishStatusJSON{
			UnpublishedChanges: s.Version != s.PublishedVersion,
			ChangedAt:          timePtr(s.ChangedAt),
			PublishedAt:        timePtr(s.PublishedAt),
		})
	}
}

// Publish rebuilds the static site by POSTing to the Netlify build hook.
// The hook URL is a secret, so it is never logged or returned.
// On success it records the Content version read before the hook, so edits
// made during the build still count as Unpublished changes.
func Publish(q *db.Queries, hookURL string) http.HandlerFunc {
	client := &http.Client{Timeout: 10 * time.Second}
	fail := func(w http.ResponseWriter) {
		WriteError(w, http.StatusBadGateway, CodePublishFailed, "the site did not rebuild", nil)
	}
	return func(w http.ResponseWriter, r *http.Request) {
		log := logger.From(r.Context())
		if hookURL == "" {
			log.Error("publish: NETLIFY_BUILD_HOOK_URL not set")
			fail(w)
			return
		}
		state, err := q.GetPublishState(r.Context())
		if err != nil {
			serverError(w, r, err)
			return
		}
		req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, hookURL, nil)
		if err != nil {
			log.Error("publish: bad hook URL")
			fail(w)
			return
		}
		resp, err := client.Do(req)
		if err != nil {
			// url.Error embeds the hook URL; log only the cause.
			var ue *url.Error
			if errors.As(err, &ue) {
				err = ue.Err
			}
			log.Error("publish: hook unreachable", zap.Error(err))
			fail(w)
			return
		}
		_ = resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode > 299 {
			log.Error("publish: hook refused", zap.Int("status", resp.StatusCode))
			fail(w)
			return
		}
		// The site is rebuilding either way; a failed mark only leaves a false "unpublished".
		if err := q.MarkPublished(r.Context(), state.Version); err != nil {
			log.Error("publish: mark published", zap.Error(err))
		}
		WriteCode(w, http.StatusOK, CodeOK, "")
	}
}
