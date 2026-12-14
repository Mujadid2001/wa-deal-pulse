package admin

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/google/uuid"
)

type numberRowData struct {
	Number   store.Number
	ClientID uuid.UUID
	CSRF     string
}

type numberCreated struct {
	WebhookURL  string
	VerifyToken string
}

type knowledgeForm struct {
	FAQ                 string
	Pricing             string
	Services            string
	Tone                string
	BookingLink         string
	QualifyingQuestions string
}

type readinessItem struct {
	Key   string
	Label string
	OK    bool
}

type clientDetailPageData struct {
	pageData
	Client       *store.Client
	Form         clientForm
	ClientErrors map[string]string
	Numbers      []numberRowData
	AddForm      addNumberForm
	AddErrors    map[string]string
	NewNumber    *numberCreated
	SecretKinds  map[string]bool
	SecretsSaved bool
	Knowledge    knowledgeForm
	Readiness    []readinessItem
	Timezones    []string
}

type detailLoaded struct {
	client   *store.Client
	numbers  []store.Number
	kb       *store.KnowledgeBase
	secretOK map[string]bool
}

type detailOverrides struct {
	form          *clientForm
	clientErrors  map[string]string
	addForm       *addNumberForm
	addErrors     map[string]string
	newNumber     *numberCreated
	secretsSaved  bool
	knowledgeForm *knowledgeForm
}

func loadDetail(ctx context.Context, db *store.DB, id uuid.UUID) (*detailLoaded, error) {
	client, err := store.GetClient(ctx, db.Pool, id)
	if err != nil {
		return nil, err
	}
	numbers, err := store.ListNumbersByClient(ctx, db.Pool, id)
	if err != nil {
		return nil, err
	}
	kb, err := store.GetKnowledgeBase(ctx, db.Pool, id)
	if err != nil {
		return nil, err
	}
	secretOK, err := store.ListSecretKinds(ctx, db.Pool, id)
	if err != nil {
		return nil, err
	}
	return &detailLoaded{client: client, numbers: numbers, kb: kb, secretOK: secretOK}, nil
}

func buildDetailPage(loaded *detailLoaded, csrf string, overrides detailOverrides) clientDetailPageData {
	form := clientFormFrom(loaded.client)
	if overrides.form != nil {
		form = *overrides.form
	}
	addForm := defaultAddNumberForm()
	if overrides.addForm != nil {
		addForm = *overrides.addForm
	}
	knowledge := knowledgeFormFrom(loaded.kb)
	if overrides.knowledgeForm != nil {
		knowledge = *overrides.knowledgeForm
	}
	rows := make([]numberRowData, 0, len(loaded.numbers))
	for _, number := range loaded.numbers {
		rows = append(rows, numberRowData{Number: number, ClientID: loaded.client.ID, CSRF: csrf})
	}
	return clientDetailPageData{
		pageData:     pageData{Title: loaded.client.Name, CSRF: csrf},
		Client:       loaded.client,
		Form:         form,
		ClientErrors: overrides.clientErrors,
		Numbers:      rows,
		AddForm:      addForm,
		AddErrors:    overrides.addErrors,
		NewNumber:    overrides.newNumber,
		SecretKinds:  loaded.secretOK,
		SecretsSaved: overrides.secretsSaved,
		Knowledge:    knowledge,
		Readiness:    readinessChecklist(loaded),
		Timezones:    timezoneOptions(form.Timezone),
	}
}

func knowledgeFormFrom(kb *store.KnowledgeBase) knowledgeForm {
	var questions []string
	_ = json.Unmarshal(kb.QualifyingQuestions, &questions)
	return knowledgeForm{
		FAQ:                 kb.FAQ,
		Pricing:             kb.Pricing,
		Services:            kb.Services,
		Tone:                kb.Tone,
		BookingLink:         kb.BookingLink,
		QualifyingQuestions: strings.Join(questions, "\n"),
	}
}

func readinessChecklist(loaded *detailLoaded) []readinessItem {
	ownerSet := false
	for _, number := range loaded.numbers {
		if strings.TrimSpace(stringValue(number.OwnerPhone)) != "" {
			ownerSet = true
			break
		}
	}
	kbFilled := strings.TrimSpace(loaded.kb.FAQ) != "" ||
		strings.TrimSpace(loaded.kb.Pricing) != "" ||
		strings.TrimSpace(loaded.kb.Services) != "" ||
		strings.TrimSpace(loaded.kb.Tone) != "" ||
		strings.TrimSpace(loaded.kb.BookingLink) != ""
	sheetSet := strings.TrimSpace(stringValue(loaded.client.SheetID)) != ""
	return []readinessItem{
		{Key: "wa_token", Label: "WhatsApp token set", OK: loaded.secretOK[store.SecretWAToken]},
		{Key: "wa_app_secret", Label: "App secret set", OK: loaded.secretOK[store.SecretWAAppSecret]},
		{Key: "llm_key", Label: "LLM key set", OK: loaded.secretOK[store.SecretLLMKey]},
		{Key: "knowledge", Label: "Knowledge base filled", OK: kbFilled},
		{Key: "sheet", Label: "Sheet configured", OK: sheetSet},
		{Key: "owner_phone", Label: "Owner phone set", OK: ownerSet},
	}
}

func timezoneOptions(current string) []string {
	for _, zone := range commonTimezones {
		if zone == current {
			return commonTimezones
		}
	}
	if current == "" {
		return commonTimezones
	}
	return append(append([]string{}, commonTimezones...), current)
}
