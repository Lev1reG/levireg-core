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
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
)

// R2 holds the bucket settings. Any empty field means unconfigured.
type R2 struct {
	Endpoint, Bucket, AccessKeyID, SecretAccessKey, PublicBaseURL string
}

var client = &http.Client{
	Timeout: time.Minute,
	// A redirect is a refusal: the signature is bound to this host and path.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (c R2) Configured() bool {
	return c.Endpoint != "" && c.Bucket != "" && c.AccessKeyID != "" && c.SecretAccessKey != "" && c.PublicBaseURL != ""
}

// URL is the public address of the object.
func (c R2) URL(key string) string {
	return strings.TrimSuffix(c.PublicBaseURL, "/") + "/" + key
}

// Put stores an immutable object. key must be URL-safe. Errors never carry
// credentials: the response body is dropped because R2 echoes the key id in it.
func (c R2) Put(ctx context.Context, key, contentType string, body []byte) error {
	if !c.Configured() {
		return errors.New("R2 is not configured")
	}
	url := strings.TrimSuffix(c.Endpoint, "/") + "/" + c.Bucket + "/" + key
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, url, bytes.NewReader(body))
	if err != nil {
		return errors.New("bad R2 endpoint")
	}
	sum := sha256.Sum256(body)
	hash := hex.EncodeToString(sum[:])
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Cache-Control", "public, max-age=31536000, immutable")
	req.Header.Set("X-Amz-Content-Sha256", hash)
	creds := aws.Credentials{AccessKeyID: c.AccessKeyID, SecretAccessKey: c.SecretAccessKey}
	if err := v4.NewSigner().SignHTTP(ctx, creds, req, hash, "s3", "auto", time.Now()); err != nil {
		return fmt.Errorf("sign: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("R2 answered %d", resp.StatusCode)
	}
	return nil
}
