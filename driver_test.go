package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const goodPayload = `{"current":{"time":"2026-12-27T12:00","temperature_2m":23.4,"relative_humidity_2m":56,"apparent_temperature":23.1,"is_day":1,"precipitation":0,"rain":0,"showers":0,"snowfall":0,"weather_code":2,"cloud_cover":25,"pressure_msl":1012.4,"surface_pressure":1008.7,"wind_speed_10m":8.2,"wind_direction_10m":135,"wind_gusts_10m":12.6},"current_units":{"temperature_2m":"°C"}}`

func testConfig(endpoint string) map[string]any {
	return map[string]any{"latitude": 39.9, "longitude": 116.4, "location_name": "模拟北京", "timezone": "Asia/Shanghai", "endpoint": endpoint, "timeout_ms": 1000}
}

func testHTTPClient(s *httptest.Server) func() *http.Client {
	return func() *http.Client {
		client := s.Client()
		client.CheckRedirect = checkWeatherRedirect
		return client
	}
}

func TestDiscoverAndCollect(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/forecast" || r.URL.Query().Get("current") != currentFields {
			t.Errorf("unexpected request %s", r.URL.String())
		}
		fmt.Fprint(w, goodPayload)
	}))
	defer s.Close()
	oldClient := newWeatherHTTPClient
	newWeatherHTTPClient = testHTTPClient(s)
	defer func() { newWeatherHTTPClient = oldClient }()
	cfg := testConfig(s.URL + "/v1/forecast")
	devices, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].ID != "weather-39p9000-116p4000" {
		t.Fatalf("unexpected discovery: %#v", devices)
	}
	readings, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	got := readings[devices[0].ID]
	if got["temperature_2m"] != 23.4 || got["relative_humidity_2m"] != float64(56) {
		t.Fatalf("unexpected readings: %#v", got)
	}
}

func TestRejectsInvalidConfigAndResponses(t *testing.T) {
	cases := []struct {
		name   string
		cfg    map[string]any
		body   string
		status int
		want   string
	}{
		{"bad latitude", testConfig("https://example.test/v1/forecast"), goodPayload, 200, "range"},
		{"missing field", testConfig(""), `{"current":{"time":"2026-12-27T12:00"}}`, 200, "missing temperature_2m"},
		{"nonfinite field", testConfig(""), strings.Replace(goodPayload, `23.4`, `null`, 1), 200, "finite number"},
		{"server error", testConfig(""), `oops`, 503, "HTTP 503"},
	}
	cases[0].cfg["latitude"] = 91
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(tc.status); fmt.Fprint(w, tc.body) }))
			defer s.Close()
			oldClient := newWeatherHTTPClient
			newWeatherHTTPClient = testHTTPClient(s)
			defer func() { newWeatherHTTPClient = oldClient }()
			tc.cfg["endpoint"] = s.URL + "/v1/forecast"
			_, err := Collect(context.Background(), tc.cfg)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestRequestHonorsContextDeadline(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer s.Close()
	oldClient := newWeatherHTTPClient
	newWeatherHTTPClient = testHTTPClient(s)
	defer func() { newWeatherHTTPClient = oldClient }()
	cfg := testConfig(s.URL + "/v1/forecast")
	cfg["timeout_ms"] = 250
	started := time.Now()
	_, err := Collect(context.Background(), cfg)
	if err == nil {
		t.Fatal("expected timeout")
	}
	if time.Since(started) > time.Second {
		t.Fatalf("timeout took too long: %s", time.Since(started))
	}
}

func TestProductionRejectsHTTPEndpoint(t *testing.T) {
	if allowInsecureEndpoint {
		t.Skip("HTTP is allowed only by explicit tpsim build tag")
	}
	_, err := Collect(context.Background(), testConfig("http://127.0.0.1:1/v1/forecast"))
	if err == nil || !strings.Contains(err.Error(), "HTTPS") {
		t.Fatalf("expected HTTPS restriction, got %v", err)
	}
}

func TestRejectsHTTPSDowngradeRedirect(t *testing.T) {
	if allowInsecureEndpoint {
		t.Skip("HTTP redirect is permitted only by explicit tpsim build tag")
	}
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, goodPayload) }))
	defer plain.Close()
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", plain.URL)
		w.WriteHeader(http.StatusFound)
	}))
	defer secure.Close()
	oldClient := newWeatherHTTPClient
	newWeatherHTTPClient = testHTTPClient(secure)
	defer func() { newWeatherHTTPClient = oldClient }()
	_, err := Collect(context.Background(), testConfig(secure.URL))
	if err == nil || !strings.Contains(err.Error(), "redirect must remain HTTPS") {
		t.Fatalf("expected HTTPS downgrade rejection, got %v", err)
	}
}
