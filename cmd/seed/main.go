package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/crypto"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/google/uuid"
)

const (
	demoClientName    = "Demo Realty"
	demoTimezone      = "Asia/Karachi"
	demoSheetID       = "demo-sheet"
	demoPhoneNumberID = "100000000000001"
	demoDisplayPhone  = "923000000002"
	demoWebhookToken  = "demo-token"
	demoVerifyToken   = "demo-verify"
	demoOwnerPhone    = "923000000001"
	demoWAAppSecret   = "demo-secret"
	demoWAToken       = "demo"
	demoLLMKey        = "demo"
	demoBookingLink   = "https://example.com/book"
	demoTone          = "warm, professional"
	demoServices      = "buy, sell, rent, property management"
	demoPricing       = "2-bed apartments from $120,000. 3-bed apartments from $180,000. Villas from $350,000."
	demoFAQ           = "When can I view a property? Viewings are available Mon to Sat, 10am to 6pm.\n" +
		"Is the consultation free? Yes, the initial consultation is free.\n" +
		"What documents do I need? Please bring a valid ID, proof of income, and proof of address.\n" +
		"What financing options are available? We offer mortgage referrals, installment plans, and bank financing."
	defaultBaseURL = "http://localhost:8080"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := run(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "seed failed: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dbURL == "" {
		return fmt.Errorf("DATABASE_URL is not set")
	}
	masterKey := strings.TrimSpace(os.Getenv("MASTER_KEY"))
	if masterKey == "" {
		return fmt.Errorf("MASTER_KEY is not set")
	}

	keyring, err := crypto.NewKeyring(masterKey)
	if err != nil {
		return fmt.Errorf("init keyring: %w", err)
	}
	if err := store.Migrate(ctx, dbURL); err != nil {
		return fmt.Errorf("migrate database: %w", err)
	}
	db, err := store.Connect(ctx, dbURL)
	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}
	defer db.Close()

	if _, _, err := seedDemo(ctx, db, keyring); err != nil {
		return err
	}
	base := strings.TrimSpace(os.Getenv("PUBLIC_BASE_URL"))
	if base == "" {
		base = defaultBaseURL
	}
	fmt.Printf("Seeded %s (%s)\n", demoClientName, demoTimezone)
	fmt.Printf("Webhook URL: %s\n", webhookURL(base))
	return nil
}

func seedDemo(ctx context.Context, db *store.DB, keyring *crypto.Keyring) (*store.Client, *store.Number, error) {
	client, err := ensureDemoClient(ctx, db)
	if err != nil {
		return nil, nil, err
	}
	if err := store.SaveSecret(ctx, db.Pool, keyring, client.ID, store.SecretWAAppSecret, demoWAAppSecret); err != nil {
		return nil, nil, fmt.Errorf("seed app secret: %w", err)
	}
	if err := store.SaveSecret(ctx, db.Pool, keyring, client.ID, store.SecretWAToken, demoWAToken); err != nil {
		return nil, nil, fmt.Errorf("seed whatsapp token: %w", err)
	}
	if err := store.SaveSecret(ctx, db.Pool, keyring, client.ID, store.SecretLLMKey, demoLLMKey); err != nil {
		return nil, nil, fmt.Errorf("seed llm key: %w", err)
	}
	if err := store.UpsertKnowledgeBase(ctx, db.Pool, &store.KnowledgeBase{
		ClientID:    client.ID,
		FAQ:         demoFAQ,
		Pricing:     demoPricing,
		Services:    demoServices,
		Tone:        demoTone,
		BookingLink: demoBookingLink,
	}); err != nil {
		return nil, nil, fmt.Errorf("seed knowledge base: %w", err)
	}
	number, err := ensureDemoNumber(ctx, db, client.ID)
	if err != nil {
		return nil, nil, err
	}
	return client, number, nil
}

func ensureDemoClient(ctx context.Context, db *store.DB) (*store.Client, error) {
	clients, err := store.ListClients(ctx, db.Pool)
	if err != nil {
		return nil, fmt.Errorf("list clients: %w", err)
	}
	sheetID := demoSheetID
	var existing *store.Client
	for i := range clients {
		if clients[i].Name == demoClientName {
			existing = &clients[i]
			break
		}
	}
	if existing == nil {
		client := &store.Client{
			Name:      demoClientName,
			Timezone:  demoTimezone,
			SheetID:   &sheetID,
			SheetTab:  "Leads",
			Status:    "active",
			BriefTime: "20:00",
		}
		if err := store.CreateClient(ctx, db.Pool, client); err != nil {
			return nil, fmt.Errorf("create demo client: %w", err)
		}
		return client, nil
	}

	existing.Name = demoClientName
	existing.Timezone = demoTimezone
	existing.SheetID = &sheetID
	if len(existing.BusinessHours) == 0 {
		existing.BusinessHours = json.RawMessage(`{"start":"09:00","end":"18:00","days":[1,2,3,4,5,6]}`)
	}
	if err := store.UpdateClient(ctx, db.Pool, existing); err != nil {
		return nil, fmt.Errorf("update demo client: %w", err)
	}
	return existing, nil
}

func ensureDemoNumber(ctx context.Context, db *store.DB, clientID uuid.UUID) (*store.Number, error) {
	_, err := db.Pool.Exec(ctx,
		`INSERT INTO whatsapp_numbers
			(client_id, phone_number_id, display_phone, webhook_token, verify_token, owner_phone, kill_switch)
		 VALUES ($1, $2, $3, $4, $5, $6, false)
		 ON CONFLICT (phone_number_id) DO UPDATE SET
			client_id = EXCLUDED.client_id,
			display_phone = EXCLUDED.display_phone,
			webhook_token = EXCLUDED.webhook_token,
			verify_token = EXCLUDED.verify_token,
			owner_phone = EXCLUDED.owner_phone,
			kill_switch = false`,
		clientID, demoPhoneNumberID, demoDisplayPhone, demoWebhookToken, demoVerifyToken, demoOwnerPhone,
	)
	if err != nil {
		return nil, fmt.Errorf("upsert demo number: %w", err)
	}
	number, err := store.GetNumberByPhoneNumberID(ctx, db.Pool, demoPhoneNumberID)
	if err != nil {
		return nil, fmt.Errorf("load demo number: %w", err)
	}
	return number, nil
}

func webhookURL(base string) string {
	return strings.TrimRight(strings.TrimSpace(base), "/") + "/webhooks/whatsapp/" + demoWebhookToken
}
