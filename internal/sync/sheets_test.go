package sync

import (
	"context"
	"encoding/csv"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
)

func TestParseRowFromRange(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{in: "Leads!A2:H2", want: 2},
		{in: "Sheet1!A10:H10", want: 10},
		{in: "A5:H5", want: 5},
		{in: "'My Sheet'!A123:H123", want: 123},
	}

	for _, tc := range cases {
		got, err := parseRowFromRange(tc.in)
		if err != nil {
			t.Fatalf("parseRowFromRange(%q): %v", tc.in, err)
		}
		if got != tc.want {
			t.Errorf("parseRowFromRange(%q) = %d, want %d", tc.in, got, tc.want)
		}
	}
}

func TestLeadRowWritesPhoneAsText(t *testing.T) {
	lead := store.Lead{
		Phone:         "+923001234567",
		Status:        store.LeadQualified,
		Score:         "hot",
		UpdatedAt:     time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC),
		ServiceNeeded: ptr("website"),
	}
	row := leadRow(lead)

	if row[0] != "'+923001234567" {
		t.Errorf("phone cell = %v, want leading apostrophe", row[0])
	}
	if len(row) != sheetColumns {
		t.Errorf("row has %d cells, want %d", len(row), sheetColumns)
	}
}

func TestFakeSheetsAppendThenUpdate(t *testing.T) {
	dir := t.TempDir()
	writer := &FakeSheets{Dir: dir}
	ctx := context.Background()

	first := store.Lead{
		Phone:         "+923001234567",
		Name:          ptr("Ali"),
		Status:        store.LeadNew,
		Score:         "warm",
		UpdatedAt:     time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC),
		ServiceNeeded: ptr("website"),
	}
	row, err := writer.UpsertLead(ctx, "sheet-1", "Leads", 0, first)
	if err != nil {
		t.Fatalf("first upsert: %v", err)
	}
	if row != 2 {
		t.Fatalf("first upsert row = %d, want 2", row)
	}

	records := readRecords(t, dir, "sheet-1")
	if len(records) != 2 {
		t.Fatalf("records after append = %d, want 2", len(records))
	}
	if !reflect.DeepEqual(records[0], sheetHeader) {
		t.Errorf("header = %v, want %v", records[0], sheetHeader)
	}
	if records[1][0] != "+923001234567" {
		t.Errorf("phone = %q, want +923001234567", records[1][0])
	}

	second := first
	second.Phone = "+923009999999"
	row, err = writer.UpsertLead(ctx, "sheet-1", "Leads", row, second)
	if err != nil {
		t.Fatalf("second upsert: %v", err)
	}
	if row != 2 {
		t.Fatalf("second upsert row = %d, want 2", row)
	}

	records = readRecords(t, dir, "sheet-1")
	if len(records) != 2 {
		t.Fatalf("records after update = %d, want 2", len(records))
	}
	if records[1][0] != "+923009999999" {
		t.Errorf("phone after update = %q, want +923009999999", records[1][0])
	}
}

func TestFakeSheetsHeaderWrittenOnce(t *testing.T) {
	dir := t.TempDir()
	writer := &FakeSheets{Dir: dir}
	ctx := context.Background()

	lead := store.Lead{Phone: "+923001234567", Status: store.LeadNew, Score: "cold"}
	if _, err := writer.UpsertLead(ctx, "sheet-2", "Leads", 0, lead); err != nil {
		t.Fatalf("first upsert: %v", err)
	}
	if _, err := writer.UpsertLead(ctx, "sheet-2", "Leads", 0, lead); err != nil {
		t.Fatalf("second upsert: %v", err)
	}

	records := readRecords(t, dir, "sheet-2")
	headers := 0
	for _, record := range records {
		if reflect.DeepEqual(record, sheetHeader) {
			headers++
		}
	}
	if headers != 1 {
		t.Fatalf("header rows = %d, want 1", headers)
	}
	if len(records) != 3 {
		t.Fatalf("records = %d, want 3", len(records))
	}
}

func readRecords(t *testing.T, dir, sheetID string) [][]string {
	t.Helper()

	file, err := os.Open(filepath.Join(dir, "sheets-"+sheetID+".csv"))
	if err != nil {
		t.Fatalf("open fake sheet: %v", err)
	}
	defer file.Close()

	records, err := csv.NewReader(file).ReadAll()
	if err != nil {
		t.Fatalf("read fake sheet: %v", err)
	}
	return records
}
