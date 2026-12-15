package sync

import (
	"context"
	"encoding/base64"
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/option"
	"google.golang.org/api/sheets/v4"
)

const (
	defaultSheetTab  = "Leads"
	sheetColumns     = 8
	sheetLastColumn  = "H"
	sheetHTTPTimeout = 15 * time.Second
)

var (
	sheetHeader = []string{
		"phone", "name", "service_needed", "budget", "urgency", "status", "score", "updated_at",
	}
	cellRowPattern = regexp.MustCompile(`[A-Za-z]+(\d+)`)
)

// SheetsWriter upserts a lead into a spreadsheet and returns the row it lives in.
type SheetsWriter interface {
	UpsertLead(ctx context.Context, sheetID, tab string, row int, lead store.Lead) (newRow int, err error)
}

// LiveSheets writes to Google Sheets through the Sheets API.
type LiveSheets struct {
	service *sheets.Service
}

// NewLiveSheets builds a Sheets client from a base64 encoded service account JSON.
func NewLiveSheets(ctx context.Context, saJSONB64 string) (*LiveSheets, error) {
	encoded := strings.TrimSpace(saJSONB64)
	if encoded == "" {
		return nil, fmt.Errorf("sync: GOOGLE_SA_JSON_B64 is empty")
	}

	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("sync: decode google service account: %w", err)
	}

	creds, err := google.CredentialsFromJSON(ctx, raw, sheets.SpreadsheetsScope)
	if err != nil {
		return nil, fmt.Errorf("sync: load google credentials: %w", err)
	}

	service, err := sheets.NewService(ctx, option.WithHTTPClient(newSheetsHTTPClient(ctx, creds)))
	if err != nil {
		return nil, fmt.Errorf("sync: create sheets service: %w", err)
	}

	return &LiveSheets{service: service}, nil
}

func newSheetsHTTPClient(ctx context.Context, creds *google.Credentials) *http.Client {
	tokenClient := &http.Client{Timeout: sheetHTTPTimeout}
	tokenCtx := context.WithValue(ctx, oauth2.HTTPClient, tokenClient)
	client := oauth2.NewClient(tokenCtx, creds.TokenSource)
	client.Timeout = sheetHTTPTimeout
	return client
}

func (l *LiveSheets) UpsertLead(ctx context.Context, sheetID, tab string, row int, lead store.Lead) (int, error) {
	if l == nil || l.service == nil {
		return 0, fmt.Errorf("sync: live sheets is not configured")
	}
	if strings.TrimSpace(sheetID) == "" {
		return 0, fmt.Errorf("sync: sheet id is empty")
	}

	tab = normalizeTab(tab)
	if err := l.ensureHeader(ctx, sheetID, tab); err != nil {
		return 0, err
	}

	values := &sheets.ValueRange{Values: [][]interface{}{leadRow(lead)}}

	if row <= 0 {
		response, err := l.service.Spreadsheets.Values.
			Append(sheetID, tab+"!A:"+sheetLastColumn, values).
			ValueInputOption("USER_ENTERED").
			InsertDataOption("INSERT_ROWS").
			Context(ctx).
			Do()
		if err != nil {
			return 0, fmt.Errorf("sync: append sheet row: %w", err)
		}
		if response.Updates == nil {
			return 0, fmt.Errorf("sync: append response missing updates")
		}
		return parseRowFromRange(response.Updates.UpdatedRange)
	}

	cellRange := fmt.Sprintf("%s!A%d:%s%d", tab, row, sheetLastColumn, row)
	if _, err := l.service.Spreadsheets.Values.
		Update(sheetID, cellRange, values).
		ValueInputOption("USER_ENTERED").
		Context(ctx).
		Do(); err != nil {
		return 0, fmt.Errorf("sync: update sheet row: %w", err)
	}
	return row, nil
}

func (l *LiveSheets) ensureHeader(ctx context.Context, sheetID, tab string) error {
	cellRange := tab + "!A1:" + sheetLastColumn + "1"
	response, err := l.service.Spreadsheets.Values.Get(sheetID, cellRange).Context(ctx).Do()
	if err != nil {
		return fmt.Errorf("sync: read sheet header: %w", err)
	}
	if len(response.Values) > 0 && len(response.Values[0]) > 0 {
		return nil
	}

	header := make([]interface{}, len(sheetHeader))
	for i, name := range sheetHeader {
		header[i] = name
	}
	if _, err := l.service.Spreadsheets.Values.
		Update(sheetID, cellRange, &sheets.ValueRange{Values: [][]interface{}{header}}).
		ValueInputOption("RAW").
		Context(ctx).
		Do(); err != nil {
		return fmt.Errorf("sync: write sheet header: %w", err)
	}
	return nil
}

// FakeSheets writes rows to tmp/sheets-<sheetID>.csv so demos can open them in Excel.
type FakeSheets struct {
	Dir string

	mu sync.Mutex
}

func (f *FakeSheets) UpsertLead(ctx context.Context, sheetID, tab string, row int, lead store.Lead) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if strings.TrimSpace(sheetID) == "" {
		return 0, fmt.Errorf("sync: sheet id is empty")
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	records, err := readFakeSheet(f.path(sheetID))
	if err != nil {
		return 0, err
	}
	if len(records) == 0 {
		records = append(records, append([]string(nil), sheetHeader...))
	}

	newRow := row
	if newRow <= 0 {
		newRow = len(records) + 1
	}
	for len(records) < newRow {
		records = append(records, make([]string, sheetColumns))
	}
	records[newRow-1] = fakeRow(lead)

	if err := writeFakeSheet(f.path(sheetID), records); err != nil {
		return 0, err
	}
	return newRow, nil
}

func (f *FakeSheets) path(sheetID string) string {
	dir := f.Dir
	if dir == "" {
		dir = "tmp"
	}
	safe := strings.NewReplacer("/", "_", "\\", "_").Replace(sheetID)
	return filepath.Join(dir, "sheets-"+safe+".csv")
}

func readFakeSheet(path string) ([][]string, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("sync: open fake sheet: %w", err)
	}
	defer file.Close()

	records, err := csv.NewReader(file).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("sync: read fake sheet: %w", err)
	}
	return records, nil
}

func writeFakeSheet(path string, records [][]string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("sync: create fake sheet dir: %w", err)
	}
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("sync: create fake sheet: %w", err)
	}
	defer file.Close()

	writer := csv.NewWriter(file)
	if err := writer.WriteAll(records); err != nil {
		return fmt.Errorf("sync: write fake sheet: %w", err)
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return fmt.Errorf("sync: write fake sheet: %w", err)
	}
	return nil
}

func leadRow(lead store.Lead) []interface{} {
	return []interface{}{
		"'" + lead.Phone,
		derefString(lead.Name),
		derefString(lead.ServiceNeeded),
		derefString(lead.Budget),
		derefString(lead.Urgency),
		lead.Status,
		lead.Score,
		lead.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func fakeRow(lead store.Lead) []string {
	return []string{
		lead.Phone,
		derefString(lead.Name),
		derefString(lead.ServiceNeeded),
		derefString(lead.Budget),
		derefString(lead.Urgency),
		lead.Status,
		lead.Score,
		lead.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func normalizeTab(tab string) string {
	tab = strings.TrimSpace(tab)
	if tab == "" {
		return defaultSheetTab
	}
	return tab
}

func parseRowFromRange(updatedRange string) (int, error) {
	ref := updatedRange
	if index := strings.LastIndex(ref, "!"); index >= 0 {
		ref = ref[index+1:]
	}

	match := cellRowPattern.FindStringSubmatch(ref)
	if len(match) != 2 {
		return 0, fmt.Errorf("sync: cannot parse row from range %q", updatedRange)
	}
	row, err := strconv.Atoi(match[1])
	if err != nil {
		return 0, fmt.Errorf("sync: parse row from range %q: %w", updatedRange, err)
	}
	return row, nil
}
