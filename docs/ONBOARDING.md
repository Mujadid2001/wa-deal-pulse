# Client Onboarding Checklist

**Total time: about 60 minutes** (plus any wait for Meta business verification or
template approval). Do the calls with the client in one session where possible.
Never paste WhatsApp tokens, app secrets, or API keys into email or chat; enter
them directly into the admin panel.

## 0–10 min: Collect business information and FAQ

- [ ] Business name, timezone, business days, business hours, and preferred
      nightly brief time.
- [ ] Services offered (for example: buy, sell, rent, property management).
- [ ] Current prices or price ranges, in the client's own words. Confirm that
      the AI must never invent a price.
- [ ] Top 10–20 FAQs: viewings/hours, location, consultation fee, documents,
      financing, parking, wait times, insurance, and so on.
- [ ] Preferred tone (for example: warm, professional, concise).
- [ ] Booking link (calendar or website URL).
- [ ] 3–6 qualifying questions the AI should ask, one per message
      (for example: "Are you looking to buy or rent?").
- [ ] Owner's WhatsApp number in international digits only, for example
      `923001234567` (no `+` or spaces needed).
- [ ] Google Sheet URL or ID and tab name (default tab: `Leads`), or CRM webhook
      URL and secret for a Growth client.
- [ ] Confirm the plan (Starter or Growth) and whether the number uses WhatsApp
      coexistence (an existing WhatsApp Business app number kept in the app).

## 10–15 min: Create the client in the admin panel

- [ ] Sign in to `/admin/login`.
- [ ] Open **Clients → New client** and create the client with its name, plan
      (`starter` or `growth`), timezone, business hours, business days, and brief
      time. Save.
- [ ] Open the new client's detail page.
- [ ] Fill **Sheet ID** and **Sheet tab** (and CRM webhook URL/secret if using a
      CRM). Save client details.
- [ ] Under **Numbers → Add number**, enter the client's `phone_number_id`,
      display phone, and owner phone now if known. Tick **Coexistence** only when
      the client keeps the number in the WhatsApp Business app.
- [ ] Keep this page open: it shows the generated **Webhook URL** and **Verify
      token** after adding the number. Copy them for the Meta step.

## 15–30 min: Client creates a Meta Business account and WhatsApp app

Ask the client (the business owner) to complete these steps in their own Meta
account, or screen-share while they do it:

- [ ] Create or open a Meta Business account at `business.facebook.com` and
      complete business verification if prompted. This can take longer than the
      onboarding call; the app can be connected once the app and number exist.
- [ ] Go to `developers.facebook.com`, create an app of type **Business**, and
      link it to the client's Meta Business account.
- [ ] Add the **WhatsApp** product to the app.
- [ ] Add and verify the business phone number under **WhatsApp → API Setup**.
      - If the client wants to keep using the WhatsApp Business app on the same
        number, choose the coexistence onboarding flow and note that the number
        uses coexistence.
      - Otherwise register a number for the Cloud API and follow Meta's display
        name and verification steps.
- [ ] Confirm the business has accepted WhatsApp Business terms and the number
      can send messages.

## 30–40 min: Get phone_number_id, token, and app secret

- [ ] Copy **Phone number ID** from **WhatsApp → API Setup**.
- [ ] In the admin panel under **Numbers**, add the number if it is not already
      there (enter the Phone number ID and owner phone) and copy the **Webhook
      URL** and **Verify token** shown for the Meta step.
- [ ] Create a **System User** in Meta Business Settings with access to the app
      and WhatsApp account, and generate a permanent token with
      `whatsapp_business_messaging` and `whatsapp_business_management`
      permissions. Copy the token once; it will not be shown again.
- [ ] Copy the **App Secret** from the app's **Settings → Basic** page.
- [ ] Get the client's Anthropic API key for the AI replies.
- [ ] In the admin panel, open **Clients → [client] → Secrets** and enter:
      - WhatsApp token
      - WhatsApp app secret
      - LLM API key

      Click **Save secrets**. Confirm the page no longer says "not set" for any
      of them. Do not store these values in a shared document.

## 40–45 min: Set the webhook in Meta

- [ ] In Meta App Dashboard, open **WhatsApp → Configuration → Webhook → Edit**.
- [ ] Set **Callback URL** to the **Webhook URL** shown in the admin panel:
      `https://<PUBLIC_BASE_URL>/webhooks/whatsapp/<webhook_token>`.
- [ ] Set **Verify Token** to the **Verify token** shown in the admin panel.
- [ ] Click **Verify and save**. Meta should immediately call the app and succeed.
- [ ] Under **Webhook fields**, subscribe to:
      - `messages` — always.
      - `smb_message_echoes` — when the number uses coexistence, so messages sent
        from the WhatsApp Business app are seen as human replies.
- [ ] Make sure the webhook subscription is active after any later changes.

## 45–49 min: Share the Google Sheet

- [ ] If the client uses Google Sheets, open their Google Sheet (or create one
      with a `Leads` tab).
- [ ] Copy the **Sheet ID** from the URL between `/d/` and `/edit`, and confirm
      the tab name. Enter both in the admin client details and save.
- [ ] Find the service account email in the service account JSON (the
      `client_email` field; this is the deployment's `GOOGLE_SA_JSON_B64`
      account). Share the Sheet with that address as **Editor**.
- [ ] If the client is on Growth with a CRM webhook instead, enter the CRM
      webhook URL and secret in the admin and send a test event if the CRM
      provides a test option.

## 49–54 min: Fill the knowledge base

- [ ] In the admin panel, open the client's **Knowledge base** section.
- [ ] Fill every field:
      - **FAQ**: paste the approved question-and-answer list.
      - **Pricing**: exact prices or ranges from the client; no guesses.
      - **Services**: what the business offers.
      - **Tone**: short description of how replies should sound.
      - **Booking link**: the client's URL.
      - **Qualifying questions**: one question per line.
- [ ] Click **Save knowledge base**. Check the character counters and keep each
      field under the 8,000-character warning threshold.
- [ ] Review a sample reply with the client: answers must come from this
      knowledge base, ask one question per message, and never invent prices.

## 54–57 min: Set the owner phone

- [ ] In the client's **Numbers** section, confirm the **Owner phone** is set
      to the owner's WhatsApp number in international format, for example
      `923001234567`.
- [ ] The owner receives the nightly brief and can control takeover by sending
      `/pause <lead phone>` or `/resume <lead phone>` to the business number
      from this phone. Confirm the owner understands these commands are sent to
      the business number, not typed into the customer chat.

## 57–60 min: Test with a real message and go-live check

- [ ] From a different phone, send a real WhatsApp message to the client's
      business number, for example: "Hi, what is the price of your basic
      service?"
- [ ] Confirm:
      - [ ] The AI replies within about 5 seconds.
      - [ ] The answer matches the knowledge base and does not invent prices.
      - [ ] The AI asks one question in the reply.
      - [ ] The lead and messages appear in the admin panel under the client.
      - [ ] A row appears in the Google Sheet (or CRM) with the lead details.
- [ ] Reply from the business WhatsApp app (or the client replies from their
      phone). Confirm the takeover is recorded, the lead becomes human-active,
      the bot stops replying, and the admin lead page shows **Locked until**.
      To release the conversation, send `/resume <lead phone>` from the owner
      phone to the business number. Test `/pause <lead phone>` as well if the
      client wants manual control.
- [ ] Ask the owner to confirm the nightly brief recipient; trigger or wait for
      the scheduled brief time and check the message arrives at the owner phone.
- [ ] Confirm the two Meta templates from `docs/TEMPLATES.md` (`followup_nudge`
      and `daily_brief`) are submitted/approved for the live follow-up and brief.
- [ ] Go-live check:
      - [ ] Admin **Readiness checklist** shows OK for: WhatsApp token set, App
            secret set, LLM key set, Knowledge base filled, Sheet configured,
            Owner phone set.
      - [ ] `/healthz` returns `{"status":"ok"}` on the public URL.
      - [ ] Webhook fields `messages` (and `smb_message_echoes` for coexistence)
            are subscribed.
      - [ ] A real reply, a human takeover, and a sheet/CRM row have all been
            observed.
      - [ ] Client knows how to pause AI, resume takeover, and contact support.
- [ ] Record the go-live date, plan, and any open Meta verification or template
      approval items in the handoff notes. Keep test leads clearly labelled.
