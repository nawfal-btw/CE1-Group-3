package domain

import "time"

type Profile struct {
	UserName   string `json:"userName"`
	UserID     string `json:"userID"`
	Role       string `json:"role"`
	AgencyName string `json:"agencyName"`
	AgencyID   string `json:"agencyID"`
}
type Location struct {
	Latitude            *float64 `json:"latitude"`
	Longitude           *float64 `json:"longitude"`
	Address             *string  `json:"address"`
	LocationDescription *string  `json:"locationDescription"`
}
type Incident struct {
	ID          string    `json:"id"`
	OwnerUserID string    `json:"ownerUserId"`
	Status      string    `json:"status"`
	Type        string    `json:"type"`
	Priority    string    `json:"priority"`
	Description *string   `json:"description"`
	Location    Location  `json:"location"`
	CreatedAt   time.Time `json:"createdAtUtc"`
	UpdatedAt   time.Time `json:"updatedAtUtc"`
}
type IncidentPage struct {
	Incidents  []Incident `json:"incidents"`
	NextCursor *string    `json:"nextCursor"`
}
type IncidentOptions struct {
	Types      []string `json:"types"`
	Priorities []string `json:"priorities"`
}
type CreateIncident struct {
	OwnerUserID string   `json:"ownerUserId"`
	Type        string   `json:"type"`
	Priority    string   `json:"priority"`
	Description *string  `json:"description"`
	Location    Location `json:"location"`
}
type Assignment struct {
	ID               string     `json:"id"`
	IncidentID       string     `json:"incidentId"`
	ResourceID       string     `json:"resourceId"`
	ResourceAgencyID string     `json:"resourceAgencyId"`
	Status           string     `json:"status"`
	RequestedAt      time.Time  `json:"requestedAtUtc"`
	ETA              *time.Time `json:"etaUtc"`
	RequestNote      *string    `json:"requestNote"`
}
type AssignmentPage struct {
	Assignments []Assignment `json:"assignments"`
	NextCursor  *string      `json:"nextCursor"`
}
type CrewMember struct {
	UserID   string     `json:"userId"`
	JoinedAt time.Time  `json:"joinedAtUtc"`
	LeftAt   *time.Time `json:"leftAtUtc"`
}
type CrewPage struct {
	Crew       []CrewMember `json:"crew"`
	NextCursor *string      `json:"nextCursor"`
}
type Resource struct {
	ID                string         `json:"id"`
	AgencyID          string         `json:"agencyId"`
	DisplayName       string         `json:"displayName"`
	CanonicalType     string         `json:"canonicalType"`
	Availability      string         `json:"availability"`
	OperationalStatus string         `json:"operationalStatus"`
	MannedByUserID    *string        `json:"mannedByUserId"`
	Attributes        map[string]any `json:"attributes"`
}
type ResourcePage struct {
	Resources  []Resource `json:"resources"`
	NextCursor *string    `json:"nextCursor"`
}
type Operator struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Role         string `json:"role"`
	AgencyID     string `json:"agencyId"`
	Availability string `json:"availability"`
}
type OperatorPage struct {
	Operators  []Operator `json:"operators"`
	NextCursor *string    `json:"nextCursor"`
}
type Coalition struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type Agency struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Description *string     `json:"description"`
	AgencyType  string      `json:"agencyType"`
	Coalitions  []Coalition `json:"coalitions"`
}
type AgencyPage struct {
	Agencies   []Agency `json:"agencies"`
	NextCursor *string  `json:"nextCursor"`
}
