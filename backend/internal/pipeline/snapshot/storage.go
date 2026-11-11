package snapshot

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Where the snapshot lives in Supabase Storage; the bucket is created by
// supabase/migrations/20261020000003_snapshot_bucket.sql.
const (
	snapshotBucket = "snapshots"
	snapshotObject = "snapshot.json.gz"
)

// Storage is the Supabase project the snapshot is uploaded to.
type Storage struct {
	ProjectURL string // project URL, https://<ref>.supabase.co
	SecretKey  string // secret (service role) key; without it nothing is uploaded
}

// publicURL is where the web app downloads the snapshot.
func (storage Storage) publicURL() string { return storage.snapshotURL("object/public") }

// snapshotURL returns the URL of the snapshot under a Storage apiRoute, e.g. "object" for
// uploads.
func (storage Storage) snapshotURL(apiRoute string) string {
	return strings.TrimSuffix(storage.ProjectURL, "/") + "/storage/v1/" + apiRoute + "/" + snapshotBucket + "/" + snapshotObject
}

// upload replaces the stored snapshot. The CDN in front of Storage may serve the previous
// one for up to the max-age below.
func (storage Storage) upload(ctx context.Context, gzippedSnapshot []byte) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, storage.snapshotURL("object"), bytes.NewReader(gzippedSnapshot))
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
