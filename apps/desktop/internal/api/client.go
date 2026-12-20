package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/nawfal-btw/CE1-Group-3/apps/desktop/internal/domain"
	"io"
	"net/http"
	"net/url"
	"strings"
)

type TokenSource func(context.Context) (string, error)
type Client struct {
	baseURL        string
	http           *http.Client
	token          TokenSource
	terminalSecret string
}

type IncidentEvent struct {
	Type        string `json:"type"`
	IncidentID  string `json:"incidentId,omitempty"`
	ActorUserID string `json:"actorUserId,omitempty"`
	Change      string `json:"change,omitempty"`
}

// Request is the generic authenticated bridge used by the Wails frontend.
func (c *Client) Request(ctx context.Context, method, path string, query url.Values, body json.RawMessage) (json.RawMessage, error) {
	var result json.RawMessage
	var payload any
	if body != nil {
		payload = body
	}
	if err := c.do(ctx, method, path, query, payload, &result); err != nil {
		return nil, err
	}
	return result, nil
}

func New(baseURL string, token TokenSource, terminalSecret string) *Client {
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), http: http.DefaultClient, token: token, terminalSecret: terminalSecret}
}
func (c *Client) Profile(x context.Context) (domain.Profile, error) {
	var v domain.Profile
	return v, c.do(x, "GET", "/me", nil, nil, &v)
}

// StreamIncidents keeps the bearer token in Go and forwards only invalidation events.
func (c *Client) StreamIncidents(ctx context.Context, incidentID string, receive func(IncidentEvent)) error {
	path := "/ops/incidents/stream"
	if incidentID != "" {
		path = "/ops/incidents/" + url.PathEscape(incidentID) + "/stream"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return err
	}
	token, err := c.token(ctx)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "text/event-stream")
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return fmt.Errorf("incident stream failed: %s", res.Status)
	}

	scanner := bufio.NewScanner(res.Body)
	scanner.Buffer(make([]byte, 1024), 64*1024)
	var eventType string
	var data string
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			if eventType == "ready" {
				receive(IncidentEvent{Type: eventType})
			} else if eventType != "" && data != "" {
				var payload struct {
					IncidentID  string `json:"incidentId"`
					ActorUserID string `json:"actorUserId"`
					Change      string `json:"change"`
				}
				if json.Unmarshal([]byte(data), &payload) == nil {
					receive(IncidentEvent{Type: eventType, IncidentID: payload.IncidentID, ActorUserID: payload.ActorUserID, Change: payload.Change})
				}
			}
			eventType, data = "", ""
			continue
		}
		if strings.HasPrefix(line, "event:") {
			eventType = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		} else if strings.HasPrefix(line, "data:") {
			data = strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		}
	}
	return scanner.Err()
}
func (c *Client) Incident(x context.Context, id string) (domain.Incident, error) {
	var v domain.Incident
	return v, c.do(x, "GET", "/ops/incidents/"+url.PathEscape(id), nil, nil, &v)
}
func (c *Client) CreateIncident(x context.Context, v domain.CreateIncident) (domain.Incident, error) {
	var r domain.Incident
	return r, c.do(x, "POST", "/ops/incidents", nil, v, &r)
}
func (c *Client) PatchIncident(x context.Context, id string, v any) (domain.Incident, error) {
	var r domain.Incident
	return r, c.do(x, "PATCH", "/ops/incidents/"+url.PathEscape(id), nil, v, &r)
}
func (c *Client) TransitionIncident(x context.Context, id, action string) (domain.Incident, error) {
	var r domain.Incident
	return r, c.do(x, "POST", "/ops/incidents/"+url.PathEscape(id)+"/transition", nil, map[string]string{"action": action}, &r)
}
func (c *Client) Assignments(x context.Context, q url.Values) (domain.AssignmentPage, error) {
	var v domain.AssignmentPage
	return v, c.do(x, "GET", "/ops/assignments", q, nil, &v)
}
func (c *Client) IncidentAssignments(x context.Context, id string) (domain.AssignmentPage, error) {
	var v domain.AssignmentPage
	return v, c.do(x, "GET", "/ops/incidents/"+url.PathEscape(id)+"/assignments", nil, nil, &v)
}
func (c *Client) RequestAssignment(x context.Context, incident, resource, note string) (domain.Assignment, error) {
	var v domain.Assignment
	return v, c.do(x, "POST", "/ops/incidents/"+url.PathEscape(incident)+"/assignments", nil, map[string]any{"resourceId": resource, "requestNote": nullable(note)}, &v)
}
func (c *Client) AcceptAssignment(x context.Context, id string) (domain.Assignment, error) {
	return c.TransitionAssignment(x, id, "accept")
}
func (c *Client) TransitionAssignment(x context.Context, id, action string) (domain.Assignment, error) {
	var v domain.Assignment
	return v, c.do(x, "POST", "/ops/assignments/"+url.PathEscape(id)+"/transition", nil, map[string]string{"action": action}, &v)
}
func (c *Client) ResourceCatalogue(x context.Context) (domain.ResourceCataloguePage, error) {
	var v domain.ResourceCataloguePage
	return v, c.do(x, "GET", "/ops/resources", nil, nil, &v)
}
func (c *Client) Man(x context.Context, id string, on bool) error {
	m := "PUT"
	if !on {
		m = "DELETE"
	}
	return c.do(x, m, "/ops/resources/"+url.PathEscape(id)+"/manning", nil, nil, nil)
}
func (c *Client) Dispatchers(x context.Context) (domain.DispatcherDirectoryPage, error) {
	var v domain.DispatcherDirectoryPage
	return v, c.do(x, "GET", "/ops/dispatchers", nil, nil, &v)
}
func (c *Client) AdminAgency(x context.Context) (domain.Agency, error) {
	var v domain.Agency
	return v, c.do(x, "GET", "/site-admin/agency", nil, nil, &v)
}
func (c *Client) PatchAdminAgency(x context.Context, v any) error {
	return c.do(x, "PATCH", "/site-admin/agency", nil, v, nil)
}
func (c *Client) AdminResources(x context.Context, archived bool) (domain.ResourcePage, error) {
	var v domain.ResourcePage
	return v, c.do(x, "GET", "/site-admin/agency/resources", url.Values{"includeArchived": {fmt.Sprint(archived)}}, nil, &v)
}
func (c *Client) CreateResource(x context.Context, v any) error {
	return c.do(x, "POST", "/site-admin/agency/resources", nil, v, nil)
}
func (c *Client) AdminResourceAction(ctx context.Context, id, action string, v any) error {
	return c.do(ctx, "POST", "/site-admin/agency/resources/"+url.PathEscape(id)+"/"+action, nil, v, nil)
}
func (c *Client) AdminOperators(x context.Context, archived bool) (domain.OperatorPage, error) {
	var v domain.OperatorPage
	return v, c.do(x, "GET", "/site-admin/agency/operators", url.Values{"includeArchived": {fmt.Sprint(archived)}}, nil, &v)
}
func (c *Client) CreateOperator(x context.Context, v any) error {
	return c.do(x, "POST", "/site-admin/agency/operators", nil, v, nil)
}
func (c *Client) AdminOperatorAction(ctx context.Context, id, action string, v any) error {
	return c.do(ctx, "POST", "/site-admin/agency/operators/"+url.PathEscape(id)+"/"+action, nil, v, nil)
}
func nullable(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}
func (c *Client) do(ctx context.Context, method, path string, q url.Values, body, target any) error {
	raw := c.baseURL + path
	if len(q) > 0 {
		raw += "?" + q.Encode()
	}
	var rd io.Reader
	if body != nil {
		b, e := json.Marshal(body)
		if e != nil {
			return e
		}
		rd = bytes.NewReader(b)
	}
	r, e := http.NewRequestWithContext(ctx, method, raw, rd)
	if e != nil {
		return e
	}
	r.Header.Set("Accept", "application/json")
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	t, e := c.token(ctx)
	if e != nil {
		return e
	}
	r.Header.Set("Authorization", "Bearer "+t)
	if c.vehicleRequest(method, path) && c.terminalSecret != "" {
		r.Header.Set("X-Emergency-Terminal-Secret", c.terminalSecret)
	}
	res, e := c.http.Do(r)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		var x struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(res.Body).Decode(&x)
		if x.Error == "" {
			x.Error = res.Status
		}
		return fmt.Errorf("API request failed: %s", x.Error)
	}
	if target != nil {
		if e = json.NewDecoder(res.Body).Decode(target); e != nil {
			return fmt.Errorf("decode API response: %w", e)
		}
	}
	return nil
}

func (c *Client) vehicleRequest(method, path string) bool {
	if (method == http.MethodPut || method == http.MethodDelete) && strings.HasPrefix(path, "/ops/resources/") && strings.HasSuffix(path, "/manning") {
		return true
	}
	return method == http.MethodPost && strings.HasPrefix(path, "/ops/assignments/") && strings.HasSuffix(path, "/transition")
}
