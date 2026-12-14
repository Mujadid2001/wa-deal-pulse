package brief

import (
	"reflect"
	"strings"
	"testing"
)

func TestBuildBriefTable(t *testing.T) {
	cases := []struct {
		name       string
		client     string
		stats      Stats
		wantText   string
		wantParams []string
	}{
		{
			name:   "full recap",
			client: "Acme",
			stats: Stats{
				New:       3,
				Hot:       2,
				Qualified: 1,
				Booked:    1,
				Silent:    4,
				TopHot: []HotLead{
					{Name: "Ali", Service: "website", Budget: "1000 USD"},
					{Name: "4567", Service: "logo", Budget: "500 USD"},
				},
			},
			wantText: "Daily recap for Acme\n" +
				"New leads: 3\n" +
				"Hot: 2\n" +
				"Booked: 1\n" +
				"Silent: 4\n" +
				"\n" +
				"Top hot leads:\n" +
				"1. Ali - website - 1000 USD\n" +
				"2. 4567 - logo - 500 USD",
			wantParams: []string{
				"New leads: 3 | Hot: 2 | Booked: 1 | Silent: 4",
				"Ali - website - 1000 USD | 4567 - logo - 500 USD",
			},
		},
		{
			name:   "no top hot leads",
			client: "Acme",
			stats:  Stats{New: 1, Silent: 2},
			wantText: "Daily recap for Acme\n" +
				"New leads: 1\n" +
				"Hot: 0\n" +
				"Booked: 0\n" +
				"Silent: 2\n" +
				"\n" +
				"Top hot leads:",
			wantParams: []string{
				"New leads: 1 | Hot: 0 | Booked: 0 | Silent: 2",
				"",
			},
		},
		{
			name:   "empty day",
			client: "Acme",
			stats:  Stats{Silent: 3},
			wantText: "Daily recap for Acme\n" +
				"No new leads today.\n" +
				"Silent: 3",
			wantParams: []string{
				"New leads: 0 | Hot: 0 | Booked: 0 | Silent: 3",
				"",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			text, params := BuildBrief(tc.client, tc.stats)
			if text != tc.wantText {
				t.Errorf("text =\n%q\nwant\n%q", text, tc.wantText)
			}
			if !reflect.DeepEqual(params, tc.wantParams) {
				t.Errorf("params = %v, want %v", params, tc.wantParams)
			}
			if len(params) != 2 {
				t.Fatalf("params length = %d, want 2", len(params))
			}
			for i, param := range params {
				if strings.Contains(param, "\n") {
					t.Errorf("param %d contains newline: %q", i, param)
				}
			}
		})
	}
}
