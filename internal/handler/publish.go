package handler

import (
	"errors"
	"net/http"
	"net/url"
	"time"

	"go.uber.org/zap"

	"github.com/Lev1reG/levireg-core/internal/logger"
)

// Publish rebuilds the static site by POSTing to the Netlify build hook.
// The hook URL is a secret, so it is never logged or returned.
func Publish(hookURL string) http.HandlerFunc {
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
		WriteCode(w, http.StatusOK, CodeOK, "")
	}
}
