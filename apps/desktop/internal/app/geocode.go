package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// nominatimReverseURL is OpenStreetMap's public reverse-geocoding service. Its
// usage policy allows at most one request per second and asks every client to
// identify itself, which is why the lookup runs here and not in the webview
// (a browser cannot set its own User-Agent).
const nominatimReverseURL = "https://nominatim.openstreetmap.org/reverse"

var geocodeClient = &http.Client{Timeout: 5 * time.Second}

// ReverseGeocode turns a point picked on the map into a readable street
// address ("Street 12, 9000 Town"). It returns an empty string when the point
// has no address, so the call-taker can still type one by hand.
func (a *App) ReverseGeocode(latitude, longitude float64) (string, error) {
	query := url.Values{
		"format":         {"jsonv2"},
		"lat":            {strconv.FormatFloat(latitude, 'f', 6, 64)},
		"lon":            {strconv.FormatFloat(longitude, 'f', 6, 64)},
		"zoom":           {"18"},
		"addressdetails": {"1"},
	}
	ctx, cancel := context.WithTimeout(a.ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, nominatimReverseURL+"?"+query.Encode(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "EmergencyCoordinationPoC/1.0 (university project desktop client)")
	req.Header.Set("Accept-Language", "da,en")

	res, err := geocodeClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("address lookup failed: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("address lookup failed: %s", res.Status)
	}

	var place struct {
		DisplayName string            `json:"display_name"`
		Address     map[string]string `json:"address"`
	}
	if err := json.NewDecoder(res.Body).Decode(&place); err != nil {
		return "", fmt.Errorf("address lookup failed: %w", err)
	}
	return formatAddress(place.Address, place.DisplayName), nil
}

// formatAddress builds a short Danish-style address from Nominatim's parts and
// falls back to the full display name when there is no street.
func formatAddress(parts map[string]string, displayName string) string {
	street := firstOf(parts, "road", "pedestrian", "footway", "path", "square")
	if street == "" {
		return displayName
	}
	if number := parts["house_number"]; number != "" {
		street += " " + number
	}
	town := strings.TrimSpace(parts["postcode"] + " " + firstOf(parts, "city", "town", "village", "suburb", "municipality"))
	if town == "" {
		return street
	}
	return street + ", " + town
}

func firstOf(parts map[string]string, keys ...string) string {
	for _, key := range keys {
		if value := parts[key]; value != "" {
			return value
		}
	}
	return ""
}
