package baseserver

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"server-greate/internal/config"
)

// TestSignedReadUsesBucket checks the direct endpoint and ensures credentials are not included as plaintext secrets.
func TestSignedReadUsesBucket(t *testing.T) {
	cfg := config.Storage{Region: "cn-south-1", S3Bucket: "s3-bucket", Bucket: "bucket", AccessKey: "access", SecretKey: "test-secret", BaseURL: "http://localhost:8000", AppID: "test"}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	target, err := signDownload(t.Context(), cfg, "forklane/test/test.png", time.Unix(123456789, 0))
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(target)
	if err != nil || u.Host != "s3.cn-south-1.qiniucs.com" || u.Path != "/s3-bucket/forklane/test/test.png" || strings.Contains(target, cfg.SecretKey) || u.Query().Get("X-Amz-Expires") != "900" || u.Query().Get("X-Amz-Signature") == "" {
		t.Fatal("unexpected signed URL")
	}
	cfg.SecretKey = ""
	if cfg.Validate() == nil {
		t.Fatal("missing signing configuration accepted")
	}
}
