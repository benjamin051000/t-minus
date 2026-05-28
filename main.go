package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// --- Configuration ---
const (
	// Direct walk to Davis platform
	walkToPlatformSeconds = 600 // 10 min (adjust after timing yourself)

	// Bus route 87 timings
	walkToBusStopSeconds = 300 // 5 min worst case to Broadway @ Holland St (Teele Sq)
	walkToTrainSeconds   = 120 // 2 min worst case from Holland @ Dover to Davis platform

	// MBTA stop IDs
	trainStopID     = "place-davis"
	busBoardStopID  = "2577" // Broadway @ Holland St - Teele Sq
	busAlightStopID = "2581" // Holland St @ Dover St
)

// --- Types ---

type Prediction struct {
	Attributes struct {
		DepartureTime string `json:"departure_time"`
		ArrivalTime   string `json:"arrival_time"`
	} `json:"attributes"`
	Relationships struct {
		Trip struct {
			Data struct {
				ID string `json:"id"`
			} `json:"data"`
		} `json:"trip"`
	} `json:"relationships"`
}

type Response struct {
	Data []Prediction `json:"data"`
}

// --- Helpers ---

func fetchPredictions(url string) ([]Prediction, error) {
	resp, err := http.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var result Response
	json.Unmarshal(body, &result)
	return result.Data, nil
}

func parseTime(s string) (time.Time, bool) {
	if s == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, s)
	return t, err == nil
}

func formatDuration(d time.Duration) string {
	d = d.Round(time.Minute)
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	if h > 0 {
		return fmt.Sprintf("%dh %dm", h, m)
	}
	return fmt.Sprintf("%dm", m)
}

// --- Train ---

func showTrainOptions() {
	walk := time.Duration(walkToPlatformSeconds) * time.Second
	url := "https://api-v3.mbta.com/predictions?filter[stop]=" + trainStopID + "&filter[route]=Red&sort=departure_time"

	preds, err := fetchPredictions(url)
	if err != nil {
		fmt.Println("Error fetching train predictions:", err)
		return
	}

	fmt.Println("🚇 RED LINE — walking directly to Davis")
	fmt.Printf("   Walk time to platform: %s\n\n", formatDuration(walk))

	found := false
	for _, p := range preds {
		dep, ok := parseTime(p.Attributes.DepartureTime)
		if !ok {
			continue
		}
		leaveBy := dep.Add(-walk)
		untilLeave := time.Until(leaveBy).Round(time.Minute)
		if untilLeave < 0 {
			continue
		}
		fmt.Printf("   → train at %s | leave home by %s (%s from now)\n",
			dep.Format("3:04 PM"),
			leaveBy.Format("3:04 PM"),
			formatDuration(untilLeave),
		)
		found = true
	}
	if !found {
		fmt.Println("   No catchable trains right now.")
	}
}

// --- Bus ---

func showBusOptions() {
	walkToBus := time.Duration(walkToBusStopSeconds) * time.Second
	walkToTrain := time.Duration(walkToTrainSeconds) * time.Second

	boardURL := "https://api-v3.mbta.com/predictions?filter[stop]=" + busBoardStopID + "&filter[route]=87&sort=departure_time"
	alightURL := "https://api-v3.mbta.com/predictions?filter[stop]=" + busAlightStopID + "&filter[route]=87&sort=departure_time"

	boardPreds, err := fetchPredictions(boardURL)
	if err != nil {
		fmt.Println("Error fetching bus boarding predictions:", err)
		return
	}
	alightPreds, err := fetchPredictions(alightURL)
	if err != nil {
		fmt.Println("Error fetching bus alighting predictions:", err)
		return
	}

	// Build map: trip ID -> arrival time at Dover St
	doverArrival := map[string]time.Time{}
	for _, p := range alightPreds {
		tripID := p.Relationships.Trip.Data.ID
		if tripID == "" {
			continue
		}
		// Prefer arrival time, fall back to departure
		arr, ok := parseTime(p.Attributes.ArrivalTime)
		if !ok {
			arr, ok = parseTime(p.Attributes.DepartureTime)
		}
		if !ok {
			continue
		}
		doverArrival[tripID] = arr
	}

	fmt.Println()
	fmt.Println("🚌 ROUTE 87 BUS → Red Line at Davis")
	fmt.Printf("   Walk to Teele Sq stop: %s | Walk from Dover St to platform: %s\n\n",
		formatDuration(walkToBus),
		formatDuration(walkToTrain),
	)

	found := false
	for _, p := range boardPreds {
		tripID := p.Relationships.Trip.Data.ID
		dep, ok := parseTime(p.Attributes.DepartureTime)
		if !ok || tripID == "" {
			continue
		}

		arrAtDover, ok := doverArrival[tripID]
		if !ok {
			continue
		}

		leaveHome := dep.Add(-walkToBus)
		untilLeave := time.Until(leaveHome).Round(time.Minute)
		if untilLeave < 0 {
			continue
		}

		onPlatform := arrAtDover.Add(walkToTrain)

		fmt.Printf("   → bus departs %s | arrives Dover St %s | on platform ~%s | leave home by %s (%s from now)\n",
			dep.Format("3:04 PM"),
			arrAtDover.Format("3:04 PM"),
			onPlatform.Format("3:04 PM"),
			leaveHome.Format("3:04 PM"),
			formatDuration(untilLeave),
		)
		found = true
	}
	if !found {
		fmt.Println("   No catchable buses right now.")
	}
}

func main() {
	showTrainOptions()
	showBusOptions()
}
