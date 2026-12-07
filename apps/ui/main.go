package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
)

func main() {
	a := app.New()
	w := a.NewWindow("Emergency Coordination")
	w.Resize(fyne.NewSize(900, 650))

	apiURL := widget.NewEntry()
	apiURL.SetText("http://localhost:4000")
	user := widget.NewSelect([]string{"Dispatcher (Dana)", "Operator (Oliver)"}, nil)
	user.SetSelected("Dispatcher (Dana)")
	status := widget.NewLabel("Configure the API address and connect.")

	incidents := container.NewVBox(widget.NewLabel("Connect to load incidents."))
	assignments := container.NewVBox(widget.NewLabel("Connect to load assignments."))
	refresh := func() {}

	typeSelect := widget.NewSelect(nil, nil)
	prioritySelect := widget.NewSelect(nil, nil)
	description := widget.NewMultiLineEntry()
	description.SetPlaceHolder("What happened?")
	address := widget.NewEntry()
	address.SetPlaceHolder("Incident address")
	locationDescription := widget.NewEntry()
	locationDescription.SetPlaceHolder("Optional location details")
	latitude := widget.NewEntry()
	latitude.SetPlaceHolder("Latitude")
	longitude := widget.NewEntry()
	longitude.SetPlaceHolder("Longitude")

	client := func() *apiClient {
		id := dispatcherID
		if user.Selected == "Operator (Oliver)" {
			id = operatorID
		}
		return newAPIClient(apiURL.Text, id)
	}

	loadOptions := func(c *apiClient) {
		go func() {
			var options incidentOptions
			err := c.get(context.Background(), "/api/v1/ops/incidents/options", &options)
			fyne.Do(func() {
				if err != nil {
					dialog.ShowError(err, w)
					return
				}
				typeSelect.Options = optionLabels(options.Types)
				prioritySelect.Options = optionLabels(options.Priorities)
				typeSelect.Refresh()
				prioritySelect.Refresh()
			})
		}()
	}

	refresh = func() {
		c := client()
		status.SetText("Refreshing operational data...")
		go func() {
			var loadedIncidents []incident
			var loadedAssignments assignmentList
			incidentErr := c.get(context.Background(), "/api/v1/ops/incidents", &loadedIncidents)
			assignmentErr := c.get(context.Background(), "/api/v1/ops/assignments", &loadedAssignments)
			fyne.Do(func() {
				if incidentErr != nil || assignmentErr != nil {
					status.SetText("API request failed")
					if incidentErr != nil {
						dialog.ShowError(incidentErr, w)
					} else {
						dialog.ShowError(assignmentErr, w)
					}
					return
				}
				renderIncidents(incidents, loadedIncidents)
				renderAssignments(assignments, loadedAssignments.Assignments)
				status.SetText(fmt.Sprintf("Connected as %s", user.Selected))
			})
		}()
		loadOptions(c)
	}

	var create *widget.Button
	create = widget.NewButton("Create Incident", func() {
		if typeSelect.Selected == "" || prioritySelect.Selected == "" {
			dialog.ShowInformation("Required fields", "Select an incident type and priority.", w)
			return
		}
		body := map[string]any{
			"type":     selectedCode(typeSelect.Selected),
			"priority": selectedCode(prioritySelect.Selected),
			"location": map[string]any{},
		}
		if value := strings.TrimSpace(description.Text); value != "" {
			body["description"] = value
		}
		location := body["location"].(map[string]any)
		if value := strings.TrimSpace(address.Text); value != "" {
			location["address"] = value
		}
		if value := strings.TrimSpace(locationDescription.Text); value != "" {
			location["locationDescription"] = value
		}
		if value, err := strconv.ParseFloat(strings.TrimSpace(latitude.Text), 64); err == nil && latitude.Text != "" {
			location["latitude"] = value
		}
		if value, err := strconv.ParseFloat(strings.TrimSpace(longitude.Text), 64); err == nil && longitude.Text != "" {
			location["longitude"] = value
		}

		create.Disable()
		go func() {
			var created incident
			err := client().post(context.Background(), "/api/v1/ops/incidents", body, &created)
			fyne.Do(func() {
				create.Enable()
				if err != nil {
					dialog.ShowError(err, w)
					return
				}
				description.SetText("")
				address.SetText("")
				locationDescription.SetText("")
				latitude.SetText("")
				longitude.SetText("")
				status.SetText("Incident " + created.ID + " created")
				refresh()
			})
		}()
	})

	dashboard := container.NewBorder(
		container.NewHBox(widget.NewButton("Refresh", refresh), layout.NewSpacer(), status),
		nil, nil, nil,
		container.NewGridWithColumns(2,
			container.NewBorder(widget.NewLabel("Incidents"), nil, nil, nil, container.NewVScroll(incidents)),
			container.NewBorder(widget.NewLabel("Active assignments"), nil, nil, nil, container.NewVScroll(assignments)),
		),
	)
	incidentForm := container.NewVBox(
		widget.NewForm(
			widget.NewFormItem("Type", typeSelect),
			widget.NewFormItem("Priority", prioritySelect),
			widget.NewFormItem("Description", description),
			widget.NewFormItem("Address", address),
			widget.NewFormItem("Location details", locationDescription),
			widget.NewFormItem("Latitude", latitude),
			widget.NewFormItem("Longitude", longitude),
		),
		create,
	)
	connection := container.NewVBox(
		widget.NewForm(
			widget.NewFormItem("API URL", apiURL),
			widget.NewFormItem("Development user", user),
		),
		widget.NewButton("Connect", refresh),
		widget.NewLabel("The API must be running, normally on http://localhost:4000."),
	)

	w.SetContent(container.NewAppTabs(
		container.NewTabItem("Connection", connection),
		container.NewTabItem("Operations", dashboard),
		container.NewTabItem("New Incident", incidentForm),
	))
	w.ShowAndRun()
}

func optionLabels(options []option) []string {
	labels := make([]string, 0, len(options))
	for _, option := range options {
		labels = append(labels, fmt.Sprintf("%d - %s", option.Code, option.Label))
	}
	return labels
}

func selectedCode(label string) int {
	value, _ := strconv.Atoi(strings.SplitN(label, " - ", 2)[0])
	return value
}

func renderIncidents(target *fyne.Container, incidents []incident) {
	target.RemoveAll()
	if len(incidents) == 0 {
		target.Add(widget.NewLabel("No visible incidents."))
		return
	}
	for _, incident := range incidents {
		description := "No description"
		if incident.Description != nil {
			description = *incident.Description
		}
		address := "Location unavailable"
		if incident.Location.Address != nil {
			address = *incident.Location.Address
		}
		target.Add(widget.NewLabel(fmt.Sprintf("%s\nPriority %d | %s\n%s", incident.ID, intValue(incident.Priority), address, description)))
	}
	target.Refresh()
}

func renderAssignments(target *fyne.Container, assignments []assignment) {
	target.RemoveAll()
	if len(assignments) == 0 {
		target.Add(widget.NewLabel("No active assignments."))
		return
	}
	for _, assignment := range assignments {
		target.Add(widget.NewLabel(fmt.Sprintf("%s\n%s | incident %s\nresource %s", assignment.ID, assignment.Status, assignment.IncidentID, assignment.ResourceID)))
	}
	target.Refresh()
}

func intValue(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}
