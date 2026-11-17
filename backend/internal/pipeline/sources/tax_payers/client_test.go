package tax_payers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"
)

type reply func(writer http.ResponseWriter, request *http.Request, cuis []int32)

// fakeService serves replies in order, repeating the last, and records each request.
type fakeService struct {
	replies []reply
	server  *httptest.Server

	mutex     sync.Mutex
	arrivals  []time.Time
	requested [][]requestItem
	headers   []http.Header
}

func (service *fakeService) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	var requestItems []requestItem
	requestBody, _ := io.ReadAll(request.Body)
	if request.Method != http.MethodPost || json.Unmarshal(requestBody, &requestItems) != nil {
		http.Error(writer, "bad request", http.StatusBadRequest)
		return
	}
	service.mutex.Lock()
	service.arrivals = append(service.arrivals, time.Now())
	service.requested = append(service.requested, requestItems)
	service.headers = append(service.headers, request.Header.Clone())
	reply := service.replies[min(len(service.arrivals), len(service.replies))-1]
	service.mutex.Unlock()
	cuis := make([]int32, len(requestItems))
	for i, item := range requestItems {
		cuis[i] = item.CUI
	}
	reply(writer, request, cuis)
}

// requestCount closes the server first, so that a request still being served is counted.
func (service *fakeService) requestCount() int {
	service.server.Close()
	service.mutex.Lock()
	defer service.mutex.Unlock()
	return len(service.arrivals)
}

func findAll(t *testing.T) reply {
	return func(writer http.ResponseWriter, _ *http.Request, cuis []int32) {
		writer.Write(answerBody(t, cuis, nil, nil))
	}
}

func newTestClient(t *testing.T, replies ...reply) (*client, *fakeService) {
	service := &fakeService{replies: replies}
	service.server = httptest.NewServer(service)
	t.Cleanup(service.server.Close)
	return &client{url: service.server.URL, requestTimeout: time.Minute}, service
}

func TestClientAsks(t *testing.T) {
	anafClient, service := newTestClient(t, findAll(t))
	if _, err := anafClient.ask(context.Background(), []int32{14399840, 1590082}); err != nil {
		t.Fatal(err)
	}
	today := bucharestDate(time.Now())
	if want := []requestItem{{14399840, today}, {1590082, today}}; !slices.Equal(service.requested[0], want) {
		t.Errorf("request %+v, want %+v", service.requested[0], want)
	}
	headers := service.headers[0]
	if headers.Get("Content-Type") != "application/json" || headers.Get("User-Agent") != userAgent {
		t.Errorf("headers %v", headers)
	}
}

func TestClientWaitsBetweenRequests(t *testing.T) {
	anafClient, service := newTestClient(t, findAll(t))
	for cui := range int32(4) {
		if _, err := anafClient.ask(context.Background(), []int32{cui + 1}); err != nil {
			t.Fatal(err)
		}
	}
	for i := 1; i < len(service.arrivals); i++ {
		if interval := service.arrivals[i].Sub(service.arrivals[i-1]); interval < minInterval {
			t.Errorf("request %d started %v after the one before, want at least %v", i+1, interval, minInterval)
		}
	}
}

func TestClientTakesNoneFoundAs404(t *testing.T) {
	anafClient, _ := newTestClient(t, func(writer http.ResponseWriter, _ *http.Request, cuis []int32) {
		writer.WriteHeader(http.StatusNotFound)
		writer.Write(answerBody(t, nil, cuis, nil))
	})
	if _, err := anafClient.ask(context.Background(), []int32{999999991, 999999992}); err != nil {
		t.Fatal(err)
	}
}

func TestClientRetries(t *testing.T) {
	serverError := func(writer http.ResponseWriter, _ *http.Request, _ []int32) {
		http.Error(writer, "overloaded", http.StatusInternalServerError)
	}
	tests := []struct {
		name  string
		reply reply
	}{
		{"a server error", serverError},
		{"an HTML page", func(writer http.ResponseWriter, _ *http.Request, _ []int32) {
			writer.Write([]byte("<html><body>The requested URL was rejected.</body></html>"))
		}},
		{"JSON that is not an answer", func(writer http.ResponseWriter, _ *http.Request, _ []int32) {
			writer.Write([]byte(`{"cod":500,"message":"eroare"}`))
		}},
		{"an answer that does not cover the request", func(writer http.ResponseWriter, _ *http.Request, cuis []int32) {
			writer.Write(answerBody(t, cuis[:1], nil, nil))
		}},
		{"a timeout", func(_ http.ResponseWriter, request *http.Request, _ []int32) {
			<-request.Context().Done()
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			anafClient, service := newTestClient(t, tt.reply, findAll(t))
			anafClient.requestTimeout = 50 * time.Millisecond
			_, err := anafClient.ask(context.Background(), []int32{14399840, 1590082})
			if requestCount := service.requestCount(); err != nil || requestCount != 2 {
				t.Errorf("%d requests, %v; want an answer at the second", requestCount, err)
			}
		})
	}

	anafClient, service := newTestClient(t, serverError)
	if _, err := anafClient.ask(context.Background(), []int32{14399840}); err == nil {
		t.Fatal("no error after the last attempt")
	}
	if requestCount := service.requestCount(); requestCount != len(retryWaits)+1 {
		t.Errorf("%d requests, want %d", requestCount, len(retryWaits)+1)
	}
}

func TestClientStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	anafClient, service := newTestClient(t, func(writer http.ResponseWriter, _ *http.Request, _ []int32) {
		cancel() // Ctrl-C while ANAF answers with an error
		http.Error(writer, "overloaded", http.StatusServiceUnavailable)
	})
	if _, err := anafClient.ask(ctx, []int32{14399840}); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want it cancelled", err)
	}
	if requestCount := service.requestCount(); requestCount != 1 {
		t.Errorf("%d requests after the cancel, want 1", requestCount)
	}
}

func TestLenientDecoding(t *testing.T) {
	body := `{"found":[{"date_generale":{"cui":"14399840","cod_CAEN":null,"stare_inregistrare":null,"statusRO_e_Factura":null},
		"inregistrare_scop_Tva":{"scpTVA":"true"},"adresa_sediu_social":{"scod_Postal":60787}}],"notFound":[]}`
	found, _, err := parseResponse([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	cuiRecord := newRecord(&found[0])
	if found[0].General.CUI != 14399840 || cuiRecord.caen != "" || cuiRecord.state != "" || cuiRecord.seat.postcode != "60787" || cuiRecord.flags != 1|2 {
		t.Errorf("record %+v", cuiRecord)
	}
}
