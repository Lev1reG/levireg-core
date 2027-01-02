// Package storage talks to Cloudflare R2 through its S3-compatible API.
package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
)

// R2 holds the bucket settings. Any empty field means unconfigured.
type R2 struct {
	Endpoint, Bucket, AccessKeyID, SecretAccessKey, PublicBaseURL string
}

func (c R2) Configured() bool {
	return c.Endpoint != "" && c.Bucket != "" && c.AccessKeyID != "" && c.SecretAccessKey != "" && c.PublicBaseURL != ""
}

// URL is the public address of the object.
func (c R2) URL(key string) string {
	return strings.TrimSuffix(c.PublicBaseURL, "/") + "/" + key
}

// Put stores an immutable object. key must be URL-safe.
func (c R2) Put(ctx context.Context, key, contentType string, body []byte) error {
	header := http.Header{}
	header.Set("Content-Type", contentType)
	header.Set("Cache-Control", "public, max-age=31536000, immutable")
	return c.do(ctx, http.MethodPut, key, header, body, http.StatusOK)
}

// Delete removes an object. A key that was never stored is not an error.
func (c R2) Delete(ctx context.Context, key string) error {
	return c.do(ctx, http.MethodDelete, key, http.Header{}, nil, http.StatusNoContent, http.StatusOK)
}

// do sends one signed request for the object. Errors never carry credentials:
// the response body is dropped because R2 echoes the key id in it.
func (c R2) do(ctx context.Context, method, key string, header http.Header, body []byte, ok ...int) error {
	url := strings.TrimSuffix(c.Endpoint, "/") + "/" + c.Bucket + "/" + key
	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(body))
	if err != nil {
		return errors.New("bad R2 endpoint")
	}
	sum := sha256.Sum256(body)
	hash := hex.EncodeToString(sum[:])
	req.Header = header
	req.Header.Set("X-Amz-Content-Sha256", hash)
	creds := aws.Credentials{AccessKeyID: c.AccessKeyID, SecretAccessKey: c.SecretAccessKey}
	if err := v4.NewSigner().SignHTTP(ctx, creds, req, hash, "s3", "auto", time.Now()); err != nil {
		return fmt.Errorf("sign: %w", err)
	}
	client := &http.Client{
		Timeout: time.Minute,
		// A redirect is a refusal: the signature is bound to this host and path.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	if !slices.Contains(ok, resp.StatusCode) {
		return fmt.Errorf("R2 answered %d", resp.StatusCode)
	}
	return nil
}
