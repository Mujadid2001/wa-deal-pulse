# 45-Second Demo Script

## Pre-recording setup (not part of the 45 seconds)

Use the demo client seeded by `make seed` (Demo Realty, timezone Asia/Karachi,
fake WhatsApp/LLM/Sheets modes). Start from a clean demo state so the lead and
sheet row are fresh:

```sh
make up
make migrate-up
make seed
make run
```

Open two browser tabs/windows:

- Admin panel: `http://localhost:8080/admin` (signed in, on the Demo Realty
  client page or leads page).
- Terminal, ready to run the `simulate chat` command:

```sh
go run ./cmd/simulate chat --url http://localhost:8080/webhooks/whatsapp/demo-token --secret demo-secret --from 923001111111 --name Ayesha
```

Keep the terminal input visible so the chat lines can be typed live. If the
fake sheet file already exists from a previous take, remove
`tmp/sheets-demo-sheet.csv` before recording. Have a blank editor or the CSV
open for the Sheet shot, and have a note with the nightly brief text ready for
the owner-brief shot. Do not show `.env`, tokens, or terminal output containing
the app secret.

## Shot-by-shot timing (total 45 seconds)

| Time | Length | Shot | On screen | Action / voiceover |
| --- | --- | --- | --- | --- |
| 0:00–0:04 | 4s | Title + admin panel | Admin dashboard showing **Demo Realty**. Overlay title: "Never lose a WhatsApp lead again". | "A lead messages your WhatsApp business number. Watch what happens next." |
| 0:04–0:14 | 10s | `simulate chat` | Terminal with the chat running. Type the lead's first message: `Hi, what is the price of a 2-bed apartment?` Wait ~2s for `AI>`. Show the answer naming the price and asking one qualifying question, then type: `To buy. Can I view this weekend?` Wait for `AI>` showing viewing hours and a follow-up qualifying question. | "The AI answers in about five seconds from the client's knowledge base, then asks one qualifying question at a time. It never invents a price." |
| 0:14–0:22 | 8s | Human reply pauses the bot | Split screen: terminal and admin lead detail. In a second terminal send a human reply: `go run ./cmd/simulate echo --url http://localhost:8080/webhooks/whatsapp/demo-token --secret demo-secret --to 923001111111 --text "Hi Ayesha, this is Bilal from Demo Realty. I'll take it from here."` Wait for the echo takeover to process (~5–7s), refresh the admin lead page, and highlight **Conversation state → Locked until** and **Status: human_active**. (On a live coexistence number, replying from the business WhatsApp app does the same; an owner can also send `/pause +923001111111` from the owner phone.) In the chat terminal type: `Are you free tomorrow morning?` and show `AI> (no reply yet)`. | "As soon as a human replies, the AI steps aside. It will not message over your team." |
| 0:22–0:30 | 8s | Sheet row appears | Open `tmp/sheets-demo-sheet.csv` (or the connected Google Sheet, tab **Leads**) and highlight the header and Ayesha's row: phone ending, name, service needed, budget, urgency, status, score, updated time. | "Every lead is logged to the client's Google Sheet or CRM — automatically and without copy-paste." |
| 0:30–0:40 | 10s | Nightly owner brief | Cut to the owner's WhatsApp chat (or a clean overlay styled like a WhatsApp message). Show the nightly brief text for Demo Realty: `Daily recap for Demo Realty` / `New leads: 1` / `Hot: 1` / `Booked: 0` / `Silent: 0` / `Top hot leads:` / `1. Ayesha - 2-bed apartment - $120,000`. Also show the approved template rendering line: `Daily lead recap: New leads: 1 | Hot: 1 | Booked: 0 | Silent: 0. Hot leads today: Ayesha - 2-bed apartment - $120,000. Reply here anytime to ask about a lead.` | "At the end of the day the owner gets a short brief: new leads, hot leads, booked, and silent — right in WhatsApp." |
| 0:40–0:45 | 5s | Close | Return to admin lead detail with the conversation paused and the lead row visible. Overlay end card: "Replies in 5 seconds. Follows up automatically. Steps aside for your team. Logs every lead." plus `<YOUR EMAIL>` placeholder. | "That is the whole sidecar: fast replies, automatic follow-ups, human takeover, and a clean record of every lead." |

## Recording tips

- Type slowly enough to read; the terminal's `AI>` line appears after the
  `simulate chat` delay (2 seconds by default). Pause briefly on each `AI>` line.
- For a cleaner echo shot, send the human reply before moving to the admin tab;
  the classifier may retry once after about 5 seconds before recording the
  human takeover.
- On a live WhatsApp demo instead of `simulate chat`, record the real phone
  screen for replies, then cut to the admin panel and Google Sheet for the same
  proof points.
- The nightly brief is sent at the client's configured **Brief time**; for the
  recording, use the seeded Demo Realty output text or show the message from
  the owner chat without waiting for the scheduled time.
- Keep the total tightly edited to 45 seconds: the timings above are the target
  durations of the final cut.
