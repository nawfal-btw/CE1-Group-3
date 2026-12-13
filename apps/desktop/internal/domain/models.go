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
	Incidents []Incident `json:"incidents"`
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
	ID               string    `json:"id"`
	IncidentID       string    `json:"incidentId"`
	ResourceID       string    `json:"resourceId"`
	ResourceAgencyID string    `json:"resourceAgencyId"`
	Status           string    `json:"status"`
	RequestedAt      time.Time `json:"requestedAtUtc"`
	RequestNote      *string   `json:"requestNote"`
}
type AssignmentPage struct {
	Assignments []Assignment `json:"assignments"`
}
type Resource struct {
	ID                string         `json:"id"`
	AgencyID          string         `json:"agencyId"`
	DisplayName       string         `json:"displayName"`
	CanonicalType     string         `json:"canonicalType"`
	Availability      string         `json:"availability"`
	OperationalStatus string         `json:"operationalStatus"`
	AgencyName        string         `json:"agencyName"`
	IsManned          bool           `json:"isManned"`
	MannedByUserID    *string        `json:"mannedByUserId"`
	Attributes        map[string]any `json:"attributes"`
}
type ResourcePage struct {
	Resources []Resource `json:"resources"`
}
type ResourceCatalogueEntry struct {
	ID                string `json:"id"`
	AgencyID          string `json:"agencyId"`
	AgencyName        string `json:"agencyName"`
	DisplayName       string `json:"displayName"`
	CanonicalType     string `json:"canonicalType"`
	Availability      string `json:"availability"`
	OperationalStatus string `json:"operationalStatus"`
	IsManned          bool   `json:"isManned"`
}
type ResourceCataloguePage struct {
	Resources []ResourceCatalogueEntry `json:"resources"`
}
type Operator struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Role         string `json:"role"`
	AgencyID     string `json:"agencyId"`
	Availability string `json:"availability"`
}
type OperatorPage struct {
	Operators []Operator `json:"operators"`
}
type DispatcherDirectoryEntry struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	AgencyID   string `json:"agencyId"`
	AgencyName string `json:"agencyName"`
}
type DispatcherDirectoryPage struct {
	Dispatchers []DispatcherDirectoryEntry `json:"dispatchers"`
}
type Agency struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	AgencyType  string  `json:"agencyType"`
}
