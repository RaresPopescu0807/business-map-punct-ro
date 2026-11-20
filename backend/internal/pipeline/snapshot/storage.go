package snapshot

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// Where the snapshots live in storage: the most recent year's, and each past year's next
// to it (see yearName). On Supabase the bucket is created by
// supabase/migrations/20261020000003_snapshot_bucket.sql.
const (
	snapshotBucket = "snapshots"
	snapshotObject = "snapshot.json.gz"
)

// Storage is where the snapshots are uploaded for the web app to download.
type Storage interface {
	// Upload replaces the stored snapshot named object.
	Upload(ctx context.Context, object string, gzippedSnapshot []byte) error
	// PublicURL is where the web app downloads the snapshot named object.
	PublicURL(object string) string
}

// SupabaseStorage is the Supabase project the snapshot is uploaded to.
type SupabaseStorage struct {
	ProjectURL string // project URL, https://<ref>.supabase.co
	SecretKey  string // secret (service role) key
}

func (storage SupabaseStorage) PublicURL(object string) string {
	return storage.snapshotURL("object/public", object)
}

// snapshotURL returns the URL of the snapshot named object under a Storage apiRoute, e.g.
// "object" for uploads.
func (storage SupabaseStorage) snapshotURL(apiRoute, object string) string {
	return strings.TrimSuffix(storage.ProjectURL, "/") + "/storage/v1/" + apiRoute + "/" + snapshotBucket + "/" + object
}

// Upload replaces the stored snapshot. The CDN in front of Storage may serve the previous
// one for up to the max-age below.
func (storage SupabaseStorage) Upload(ctx context.Context, object string, gzippedSnapshot []byte) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, storage.snapshotURL("object", object), bytes.NewReader(gzippedSnapshot))
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+storage.SecretKey)
	request.Header.Set("apikey", storage.SecretKey)
	request.Header.Set("Content-Type", "application/gzip")
	request.Header.Set("Cache-Control", "max-age=3600")
	request.Header.Set("x-upsert", "true")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return fmt.Errorf("upload snapshot: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode/100 != 2 {
		errorBody, _ := io.ReadAll(io.LimitReader(response.Body, 1024))
		return fmt.Errorf("upload snapshot: %s: %s", response.Status, errorBody)
	}
	return nil
}

// S3Storage is an S3-compatible bucket the snapshot is uploaded to, such as Neon's object
// storage (the AWS_* variables of neon/.env).
type S3Storage struct {
	Endpoint        string // AWS_ENDPOINT_URL_S3
	Region          string // AWS_REGION
	AccessKeyID     string // AWS_ACCESS_KEY_ID
	SecretAccessKey string // AWS_SECRET_ACCESS_KEY
}

// PublicURL is where a public_read bucket serves the snapshot named object.
func (storage S3Storage) PublicURL(object string) string {
	return strings.TrimSuffix(storage.Endpoint, "/") + "/" + snapshotBucket + "/" + object
}

func (storage S3Storage) Upload(ctx context.Context, object string, gzippedSnapshot []byte) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	client := s3.New(s3.Options{
		BaseEndpoint: aws.String(storage.Endpoint),
		Region:       storage.Region,
		Credentials:  credentials.NewStaticCredentialsProvider(storage.AccessKeyID, storage.SecretAccessKey, ""),
		UsePathStyle: true, // Neon only supports path-style addressing
		// Send the body as is, without the SDK's default checksum trailer.
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
	})
	_, err := client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:       aws.String(snapshotBucket),
		Key:          aws.String(object),
		Body:         bytes.NewReader(gzippedSnapshot),
		ContentType:  aws.String("application/gzip"),
		CacheControl: aws.String("max-age=3600"),
	})
	if err != nil {
		return fmt.Errorf("upload snapshot: %w", err)
	}
	return nil
}
