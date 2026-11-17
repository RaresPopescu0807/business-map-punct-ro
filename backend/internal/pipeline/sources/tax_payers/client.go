package tax_payers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"time"
	_ "time/tzdata" // Europe/Bucharest on any system
)

// ANAF's public taxpayer service (PlatitorTvaRest v9) allows at most one request a second.
const (
	serviceURL = "https://webservicesp.anaf.ro/api/PlatitorTvaRest/v9/tva"
	maxBatch   = 100
	userAgent  = "taxpayer-status-client/1.0"
)

// Variables so that the tests can make them short.
var (
	minInterval = 1100 * time.Millisecond
	retryWaits  = []time.Duration{5 * time.Second, 15 * time.Second, time.Minute, 5 * time.Minute}
)

// bucharest is ANAF's time zone: the status is asked for the day it is there.
var bucharest = func() *time.Location {
	location, err := time.LoadLocation("Europe/Bucharest")
	if err != nil {
		panic(err)
	}
	return location
}()

func bucharestDate(moment time.Time) string {
	return moment.In(bucharest).Format(time.DateOnly)
}

// fetcher is the client, or a fake in tests.
type fetcher interface {
	ask(ctx context.Context, cuis []int32) (answer, error)
}

type answer struct {
	askedAt time.Time
	body    []byte
}

// client is used by one goroutine at a time.
type client struct {
	url            string
	requestTimeout time.Duration
	lastStart      time.Time
}

func newClient() *client {
	return &client{url: serviceURL, requestTimeout: time.Minute}
}

// ask retries anything that is not a full answer: an HTTP error, a timeout, ANAF's firewall
// page instead of JSON, or an answer about other CUIs.
func (client *client) ask(ctx context.Context, cuis []int32) (answer, error) {
	for attempt := 0; ; attempt++ {
		cuiAnswer, err := client.askOnce(ctx, cuis)
		if err == nil {
			return cuiAnswer, nil
		}
		if ctx.Err() != nil {
			return answer{}, ctx.Err()
		}
		if attempt == len(retryWaits) {
			return answer{}, fmt.Errorf("%d attempts, the last: %w", attempt+1, err)
		}
		fmt.Printf("    ANAF: %v; trying again in %v\n", err, retryWaits[attempt])
		if err := sleep(ctx, retryWaits[attempt]); err != nil {
			return answer{}, err
		}
	}
}

type requestItem struct {
	CUI  int32  `json:"cui"`
	Date string `json:"data"`
}

func (client *client) askOnce(ctx context.Context, cuis []int32) (answer, error) {
	if err := sleep(ctx, time.Until(client.lastStart.Add(minInterval))); err != nil {
		return answer{}, err
	}
	askedAt := time.Now()
	client.lastStart = askedAt

	today := bucharestDate(askedAt)
	requestItems := make([]requestItem, len(cuis))
	for i, cui := range cuis {
		requestItems[i] = requestItem{CUI: cui, Date: today}
	}
	requestBody, err := json.Marshal(requestItems)
	if err != nil {
		return answer{}, err
	}
	requestCtx, cancel := context.WithTimeout(ctx, client.requestTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(requestCtx, http.MethodPost, client.url, bytes.NewReader(requestBody))
	if err != nil {
		return answer{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", userAgent)
	httpResponse, err := http.DefaultClient.Do(request)
	if err != nil {
		return answer{}, err
	}
	defer httpResponse.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(httpResponse.Body, 16<<20))
	if err != nil {
		return answer{}, err
	}
	// ANAF answers 404 when it knows none of the CUIs.
	if httpResponse.StatusCode != http.StatusOK && httpResponse.StatusCode != http.StatusNotFound {
		return answer{}, fmt.Errorf("HTTP %s", httpResponse.Status)
	}
	if err := checkAnswer(responseBody, cuis); err != nil {
		return answer{}, fmt.Errorf("HTTP %d: %w", httpResponse.StatusCode, err)
	}
	return answer{askedAt: askedAt, body: responseBody}, nil
}

// checkAnswer checks that a response body answers about exactly cuis.
func checkAnswer(responseBody []byte, cuis []int32) error {
	found, notFound, err := parseResponse(responseBody)
	if err != nil {
		return err
	}
	answeredCUIs := slices.Clone(notFound)
	for _, taxpayer := range found {
		answeredCUIs = append(answeredCUIs, int32(taxpayer.General.CUI))
	}
	slices.Sort(answeredCUIs)
	askedCUIs := slices.Sorted(slices.Values(cuis))
	if !slices.Equal(slices.Compact(askedCUIs), slices.Compact(answeredCUIs)) {
		return errors.New("the answer does not cover the CUIs asked about")
	}
	return nil
}

func sleep(ctx context.Context, duration time.Duration) error {
	if duration <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
