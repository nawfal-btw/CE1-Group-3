package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	dispatcherID = "d0000000-0000-0000-0000-000000000001"
	operatorID   = "e0000000-0000-0000-0000-000000000001"
)

type apiClient struct {
	baseURL string
	userID  string
	http    *http.Client
}

type option struct {
	Code  int    `json:"code"`
	Label string `json:"label"`
}

type incidentOptions struct {
	Types      []option `json:"types"`
	Priorities []option `json:"priorities"`
}

type incident struct {
	ID          string  `json:"id"`
	Type        *int    `json:"type"`
	Status      *int    `json:"status"`
	Priority    *int    `json:"priority"`
	Description *string `json:"description"`
	Location    struct {
		Address *string `json:"address"`
	} `json:"location"`
}

type assignmentList struct {
	Assignments []assignment `json:"assignments"`
}

type assignment struct {
	ID         string `json:"id"`
	IncidentID string `json:"incidentId"`
	ResourceID string `json:"resourceId"`
	Status     string `json:"status"`
}

func newAPIClient(baseURL, userID string) *apiClient {
	return &apiClient{
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		userID:  userID,
		http:    &http.Client{Timeout: 10 * time.Second},
	}
}

func (c *apiClient) get(ctx context.Context, path string, target any) error {
	return c.request(ctx, http.MethodGet, path, nil, target)
}

func (c *apiClient) post(ctx context.Context, path string, body, target any) error {
	return c.request(ctx, http.MethodPost, path, body, target)
}

func (c *apiClient) request(ctx context.Context, method, path string, body, target any) error {
	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode request: %w", err)
		}
		payload = bytes.NewReader(encoded)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, payload)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("X-Dev-User", c.userID)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	response, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("call API: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		contents, _ := io.ReadAll(response.Body)
		var apiError struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(contents, &apiError) == nil && apiError.Error != "" {
			return fmt.Errorf("API returned %s: %s", response.Status, apiError.Error)
		}
		return fmt.Errorf("API returned %s", response.Status)
	}
	if target == nil {
		return nil
	}
	if err := json.NewDecoder(response.Body).Decode(target); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}
