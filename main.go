package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const walkSeconds = 667 // 10 min walk to Davis platform

type Response struct {
	Data []Prediction `json:"data"`
}

type Prediction struct {
	Attributes struct {
		DepartureTime string `json:"departure_time"`
		Status        string `json:"status"`
	} `json:"attributes"`
	Relationships struct {
		Trip struct {
			Data struct {
				ID string `json:"id"`
			} `json:"data"`
		} `json:"trip"`
	} `json:"relationships"`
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

func main() {
	url := "https://api-v3.mbta.com/predictions?filter[stop]=place-davis&filter[route]=Red&sort=departure_time"

	resp, err := http.Get(url)
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	var result Response
	json.Unmarshal(body, &result)

	walk := time.Duration(walkSeconds) * time.Second

	fmt.Println("Upcoming Red Line trains at Davis:")
	fmt.Println("train\t| leave by")
	for _, p := range result.Data {
		dep := p.Attributes.DepartureTime
		if dep == "" {
			continue
		}
		t, _ := time.Parse(time.RFC3339, dep)
		leaveBy := t.Add(-walk)
		minsUntilLeave := time.Until(leaveBy).Round(time.Minute)

		if minsUntilLeave < 0 {
			continue
		}

		fmt.Printf("%s\t| %s (%v from now)\n",
			t.Format("3:04 PM"),
			leaveBy.Format("3:04 PM"),
			formatDuration(minsUntilLeave),
		)
	}
}
