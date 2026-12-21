package baseserver

import (
	"context"
	"net/http"
	"net/url"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"server-greate/internal/config"
)

// NewStorage enables server-side signed reads for a configured Qiniu region.
func NewStorage(cfg config.Storage) *Client {
	c := New(cfg.BaseURL, cfg.AppID)
	if cfg.Region != "" {
		c.sign = func(ctx context.Context, key string) (string, error) {
			return signDownload(ctx, cfg, key, time.Now())
		}
	}
	return c
}

// signDownload creates a short-lived GET URL for a registered key on the bucket's S3 endpoint.
func signDownload(ctx context.Context, cfg config.Storage, key string, now time.Time) (string, error) {
	bucket := cfg.S3Bucket
	if bucket == "" {
		bucket = cfg.Bucket
	}
	target := url.URL{Scheme: "https", Host: "s3." + cfg.Region + ".qiniucs.com", Path: "/" + bucket + "/" + key, RawQuery: "X-Amz-Expires=900"}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return "", ErrUnavailable
	}
	credentials := aws.Credentials{AccessKeyID: cfg.AccessKey, SecretAccessKey: cfg.SecretKey}
	signed, _, err := v4.NewSigner().PresignHTTP(ctx, credentials, req, "UNSIGNED-PAYLOAD", "s3", cfg.Region, now.UTC(), func(o *v4.SignerOptions) { o.DisableURIPathEscaping = true })
	if err != nil {
		return "", ErrUnavailable
	}
	return signed, nil
}
