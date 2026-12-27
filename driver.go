package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const defaultEndpoint = "https://api.open-meteo.com/v1/forecast"
const currentFields = "temperature_2m,relative_humidity_2m,apparent_temperature,is_day,precipitation,rain,showers,snowfall,weather_code,cloud_cover,pressure_msl,surface_pressure,wind_speed_10m,wind_direction_10m,wind_gusts_10m"

var newWeatherHTTPClient = func() *http.Client {
	return &http.Client{CheckRedirect: checkWeatherRedirect}
}

func checkWeatherRedirect(req *http.Request, via []*http.Request) error {
	if req.URL.Scheme != "https" && !(allowInsecureEndpoint && req.URL.Scheme == "http") {
		return errors.New("Open-Meteo redirect must remain HTTPS")
	}
	if len(via) >= 5 {
		return errors.New("too many Open-Meteo redirects")
	}
	return nil
}

type location struct {
	latitude, longitude float64
	id, name            string
}

func Schema() map[string]any {
	return map[string]any{
		"type": "object", "title": "Open-Meteo 气象位置",
		"required": []string{"latitude", "longitude"},
		"properties": map[string]any{
			"source_id":     map[string]any{"type": "string", "title": "接入点唯一编号", "default": "open-meteo-default"},
			"latitude":      map[string]any{"type": "number", "title": "纬度", "minimum": -90, "maximum": 90},
			"longitude":     map[string]any{"type": "number", "title": "经度", "minimum": -180, "maximum": 180},
			"location_name": map[string]any{"type": "string", "title": "位置名称", "default": "气象位置"},
			"timezone":      map[string]any{"type": "string", "title": "时区", "default": "UTC"},
			"endpoint":      map[string]any{"type": "string", "title": "API 地址（默认 Open-Meteo HTTPS）", "default": defaultEndpoint},
			"timeout_ms":    map[string]any{"type": "integer", "title": "请求超时（毫秒）", "default": 5000, "minimum": 250, "maximum": 30000},
		},
	}
}

func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	loc, err := parseLocation(cfg)
	if err != nil {
		return nil, err
	}
	if _, err = fetchCurrent(ctx, cfg, loc); err != nil {
		return nil, err
	}
	return []Device{{ID: loc.id, Name: loc.name, Description: fmt.Sprintf("Open-Meteo 当前天气（%.4f, %.4f）", loc.latitude, loc.longitude)}}, nil
}

func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	loc, err := parseLocation(cfg)
	if err != nil {
		return nil, err
	}
	data, err := fetchCurrent(ctx, cfg, loc)
	if err != nil {
		return nil, err
	}
	return map[string]map[string]any{loc.id: data}, nil
}

func parseLocation(cfg map[string]any) (location, error) {
	lat, ok1 := number(cfg["latitude"])
	lon, ok2 := number(cfg["longitude"])
	if !ok1 || !ok2 || lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return location{}, errors.New("latitude and longitude must be valid numbers in range")
	}
	if math.IsNaN(lat) || math.IsInf(lat, 0) || math.IsNaN(lon) || math.IsInf(lon, 0) {
		return location{}, errors.New("coordinates must be finite")
	}
	latS, lonS := strconv.FormatFloat(lat, 'f', 4, 64), strconv.FormatFloat(lon, 'f', 4, 64)
	name := strings.TrimSpace(text(cfg["location_name"]))
	if name == "" {
		name = "气象位置"
	}
	return location{latitude: lat, longitude: lon, id: "weather-" + strings.ReplaceAll(latS, ".", "p") + "-" + strings.ReplaceAll(lonS, ".", "p"), name: name}, nil
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, e := n.Float64()
		return f, e == nil
	case string:
		f, e := strconv.ParseFloat(strings.TrimSpace(n), 64)
		return f, e == nil
	default:
		return 0, false
	}
}
func text(v any) string { s, _ := v.(string); return s }

func fetchCurrent(ctx context.Context, cfg map[string]any, loc location) (map[string]any, error) {
	endpoint := strings.TrimSpace(text(cfg["endpoint"]))
	if endpoint == "" {
		endpoint = defaultEndpoint
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" {
		return nil, errors.New("endpoint must be an absolute HTTP(S) URL without user info or fragment")
	}
	if u.Scheme != "https" && !(allowInsecureEndpoint && u.Scheme == "http") {
		return nil, errors.New("endpoint must use HTTPS (HTTP is available only in tpsim builds)")
	}
	q := u.Query()
	q.Set("latitude", strconv.FormatFloat(loc.latitude, 'f', -1, 64))
	q.Set("longitude", strconv.FormatFloat(loc.longitude, 'f', -1, 64))
	q.Set("current", currentFields)
	tz := strings.TrimSpace(text(cfg["timezone"]))
	if tz == "" {
		tz = "UTC"
	}
	q.Set("timezone", tz)
	u.RawQuery = q.Encode()
	timeout := 5000.0
	if n, ok := number(cfg["timeout_ms"]); ok {
		timeout = n
	}
	if timeout < 250 || timeout > 30000 {
		return nil, errors.New("timeout_ms must be between 250 and 30000")
	}
	callCtx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(callCtx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("build Open-Meteo request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "ThingsPanel-open-meteo-connector/1.0")
	resp, err := newWeatherHTTPClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("Open-Meteo request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("Open-Meteo returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20+1))
	if err != nil {
		return nil, fmt.Errorf("read Open-Meteo response: %w", err)
	}
	if len(body) > 1<<20 {
		return nil, errors.New("Open-Meteo response exceeds 1 MiB")
	}
	var envelope struct {
		Current map[string]json.RawMessage `json:"current"`
		Units   map[string]string          `json:"current_units"`
		Error   bool                       `json:"error"`
		Reason  string                     `json:"reason"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, fmt.Errorf("invalid Open-Meteo JSON: %w", err)
	}
	if envelope.Error {
		return nil, fmt.Errorf("Open-Meteo API error: %s", envelope.Reason)
	}
	if len(envelope.Current) == 0 {
		return nil, errors.New("Open-Meteo response has no current weather data")
	}
	out := map[string]any{"latitude": loc.latitude, "longitude": loc.longitude}
	for _, key := range strings.Split(currentFields, ",") {
		raw, ok := envelope.Current[key]
		if !ok {
			return nil, fmt.Errorf("Open-Meteo response is missing %s", key)
		}
		var decoded any
		decoder := json.NewDecoder(strings.NewReader(string(raw)))
		decoder.UseNumber()
		if err := decoder.Decode(&decoded); err != nil {
			return nil, fmt.Errorf("Open-Meteo field %s must be a finite number", key)
		}
		n, ok := number(decoded)
		if !ok || math.IsNaN(n) || math.IsInf(n, 0) {
			return nil, fmt.Errorf("Open-Meteo field %s must be a finite number", key)
		}
		out[key] = n
	}
	var observed string
	if raw, ok := envelope.Current["time"]; ok {
		if err := json.Unmarshal(raw, &observed); err != nil || observed == "" {
			return nil, errors.New("Open-Meteo current.time is invalid")
		}
	}
	if observed == "" {
		return nil, errors.New("Open-Meteo response is missing current.time")
	}
	out["observed_at"] = observed
	for k, v := range envelope.Units {
		if _, exists := out[k]; exists && v != "" {
			out[k+"_unit"] = v
		}
	}
	return out, nil
}
