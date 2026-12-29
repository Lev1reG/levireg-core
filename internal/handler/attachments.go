package handler

import (
	"bytes"
	"crypto/rand"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/Lev1reG/levireg-core/internal/db"
	"github.com/Lev1reG/levireg-core/internal/logger"
	"github.com/Lev1reG/levireg-core/internal/storage"
)

const maxAttachment = 5 << 20

// attachmentTypes maps each accepted content type to its key extension. SVG is
// absent on purpose: it can carry scripts.
var attachmentTypes = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
	"image/gif":  ".gif",
}

// AttachmentJSON is the data of POST /attachments.
type AttachmentJSON struct {
	URL string `json:"url"`
}

// UploadAttachment stores one picture in R2 and answers with its public address.
// The type comes from the bytes, never from the file name or declared type.
func UploadAttachment(q *db.Queries, r2 storage.R2) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// The server's global timeouts are too short for 5 MB on a slow link.
		// Unsupported only under httptest recorders, hence the ignored errors.
		rc := http.NewResponseController(w)
		_ = rc.SetReadDeadline(time.Now().Add(3 * time.Minute))
		_ = rc.SetWriteDeadline(time.Now().Add(5 * time.Minute))

		data, ok := readFile(w, r)
		if !ok {
			return
		}
		contentType := http.DetectContentType(data)
		ext, ok := attachmentTypes[contentType]
		if !ok {
			invalidFile(w, "must be a JPEG, PNG, WebP or GIF picture")
			return
		}

		fail := func(err error) {
			logger.From(r.Context()).Error("attachment upload", zap.Error(err))
			WriteError(w, http.StatusBadGateway, CodeUploadFailed, "the file was not stored", nil)
		}
		if !r2.Configured() {
			fail(errors.New("R2 is not configured"))
			return
		}
		key := strings.ToLower(rand.Text()) + ext
		// Recorded first, so a failed or half-done upload is visible to cleanup.
		if err := q.CreateAttachment(r.Context(), key); err != nil {
			serverError(w, r, err)
			return
		}
		if err := r2.Put(r.Context(), key, contentType, data); err != nil {
			fail(err)
			return
		}
		Write(w, http.StatusCreated, AttachmentJSON{URL: r2.URL(key)})
	}
}

func invalidFile(w http.ResponseWriter, msg string) {
	WriteError(w, http.StatusUnprocessableEntity, CodeValidationFailed, "invalid file", map[string]string{"file": msg})
}

// readFile returns the bytes of the single multipart part, named "file".
func readFile(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	const tooBig = "must be at most 5 MB"
	// The extra 64 KiB covers the multipart framing around the file.
	r.Body = http.MaxBytesReader(w, r.Body, maxAttachment+1<<16)
	bad := func(err error) ([]byte, bool) {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			invalidFile(w, tooBig)
		} else {
			WriteError(w, http.StatusBadRequest, CodeBadRequest, "invalid multipart body", nil)
		}
		return nil, false
	}
	mr, err := r.MultipartReader()
	if err != nil {
		return bad(err)
	}
	part, err := mr.NextPart()
	if errors.Is(err, io.EOF) || err == nil && part.FormName() != "file" {
		invalidFile(w, "is required")
		return nil, false
	}
	if err != nil {
		return bad(err)
	}
	var buf bytes.Buffer
	// Sized once from Content-Length to avoid regrowing a multi-megabyte buffer.
	if n := r.ContentLength; n > 0 {
		buf.Grow(int(min(n, maxAttachment)) + bytes.MinRead)
	}
	if _, err := buf.ReadFrom(io.LimitReader(part, maxAttachment+1)); err != nil {
		return bad(err)
	}
	if buf.Len() > maxAttachment {
		invalidFile(w, tooBig)
		return nil, false
	}
	if _, err := mr.NextPart(); !errors.Is(err, io.EOF) {
		if err != nil {
			return bad(err)
		}
		invalidFile(w, "send exactly one file")
		return nil, false
	}
	return buf.Bytes(), true
}
