# Software Requirements Specification (SRS)

**Product:** WhatsApp Deal-Recovery & CRM Auto-Logger (working title) **Version:** 1.0 – Draft for Review **Date:** 22 November 2026 **Status:** MVP Scope Baseline **Prepared by:** Product & Engineering Lead

## 1. Document Control

| Item | Detail |
| --- | --- |
| Document owner | Founder / Product Lead |
| Reviewers | Engineering, First Pilot Clients |
| Related documents | Product Blueprint, 14-Day Action Plan |
| Change policy | Any change to the four MVP modules requires written approval and a version bump |

| Version | Date | Change |
| --- | --- | --- |
| 0.1 | 22 Nov 2026 | Initial draft from Product Blueprint |
| 1.0 | 22 Nov 2026 | Baseline for MVP build |

## 2. Introduction

### 2.1 Purpose

This document defines what the system must do and how well it must do it. It is the single source of truth for design, development, testing, and client acceptance of the MVP.

### 2.2 Product Vision

A 24/7 AI sales sidecar that connects to a business's existing WhatsApp number and CRM or Google Sheet. It replies to new leads within 5 seconds, follows up with silent leads, steps aside the moment a human replies, and logs structured lead data with a nightly summary for the owner.

### 2.3 Scope

**In scope (MVP, four modules only):**

1. Instant Lead Qualifier
2. Human Takeover Lock
3. Smart Follow-Up Scheduler
4. CRM / Google Sheets Sync and Nightly Owner Brief

**Out of scope (MVP):** voice calls, payments inside chat, multi-language auto-detection beyond English and one configured language, full custom CRM, Instagram/Messenger channels, mobile app, advanced analytics dashboard, outbound cold campaigns.

### 2.4 Definitions

| Term | Meaning |
| --- | --- |
| Lead | A person who messages the business's WhatsApp number |
| BYOK | Bring Your Own Key: client supplies their own Meta and LLM credentials |
| CSW | Customer Service Window: period in which free-form replies are allowed after the customer's last message |
| Template | Pre-approved WhatsApp message required to message outside the CSW |
| Takeover Lock | Redis flag that pauses AI replies for a conversation |
| CTWA | Click-to-WhatsApp ads |

## 3. Product Overview

### 3.1 Target Users

| Actor | Description | Goal |
| --- | --- | --- |
| Lead | Prospect enquiring via WhatsApp | Fast, useful answers and an easy booking |
| Business Owner | Pays for the product | Fewer lost leads, daily visibility |
| Sales Rep | Handles conversations manually | AI never interrupts; clean handover |
| Admin / Onboarding Operator (our team) | Configures client accounts | Fast, repeatable setup |
| WhatsApp Cloud API | External system | Message transport |
| LLM Provider | External system | Language understanding and extraction |
| Google Sheets / CRM | External system | Lead record storage |

### 3.2 Target Niches

Real estate, dental and aesthetic clinics, car dealerships, home renovation contractors.

### 3.3 Assumptions and Dependencies

- Client owns a Meta Business account and WhatsApp Cloud API access.
- Client supplies their own LLM API key (or uses a test key during pilot).
- Client provides FAQ, pricing, services, working hours, and booking link.
- Meta pricing, free-message allowances, and policies may change and must be verified at launch.

## 4. Use Cases

### 4.1 Use Case List

| ID | Use Case | Primary Actor | Module |
| --- | --- | --- | --- |
| UC-01 | Receive and qualify a new lead | Lead | Qualifier |
| UC-02 | Answer FAQ / pricing question | Lead | Qualifier |
| UC-03 | Offer call or booking slot | Lead | Qualifier |
| UC-04 | Human takes over conversation | Sales Rep | Takeover Lock |
| UC-05 | Resume AI on a conversation | Sales Rep / Owner | Takeover Lock |
| UC-06 | Send 24h and 72h follow-ups | System | Follow-Up |
| UC-07 | Stop follow-ups on reply | Lead | Follow-Up |
| UC-08 | Sync lead to Google Sheets / CRM | System | Sync |
| UC-09 | Receive nightly owner brief | Business Owner | Sync |
| UC-10 | Configure business knowledge base | Admin / Owner | Setup |
| UC-11 | Connect WhatsApp, LLM, and Sheet credentials | Admin | Setup |

### 4.2 Use Case Diagram

&#91;embedded content: use case diagram · 11 use cases, 8 actors and systems\]

Eleven use cases sit inside the system boundary; the WhatsApp Cloud API and LLM provider sit outside as supporting services.

### 4.3 Key Use Case Specifications

**UC-01 – Receive and Qualify a New Lead**

- **Actor:** Lead. **Trigger:** Inbound WhatsApp message.
- **Preconditions:** Number connected; knowledge base configured; no active takeover lock.
- **Main flow:**
  1. System receives webhook and verifies its signature.
  2. System creates or loads the lead and conversation.
  3. System checks the takeover lock and rate limits.
  4. LLM drafts a reply using the business knowledge base.
  5. System sends the reply within 5 seconds.
  6. System asks up to 3 qualifying questions (service, budget, timeline), one at a time.
  7. System extracts structured fields after each lead message.
  8. When qualified, system offers a call or booking slot (UC-03).
- **Alternate flows:** (a) Lead asks something outside the knowledge base: the system says a team member will confirm and flags the lead for human review. (b) LLM fails or times out: send a safe fallback message and alert the admin. (c) Duplicate webhook: ignore.
- **Postconditions:** Lead record updated; conversation state saved; status set.

**UC-04 – Human Takes Over**

- **Actor:** Sales Rep. **Trigger:** Outbound human message detected on the number.
- **Main flow:** System detects the human-sent message, sets a Redis lock (default 24h, configurable 12–24h), cancels pending follow-ups, and marks the lead `human_active`.
- **Postcondition:** AI sends nothing until the lock expires or is released.

**UC-06 – Follow-Up of Silent Lead**

- **Actor:** System. **Trigger:** Timer expires with no lead reply.
- **Main flow:** At 24h, system checks the lead is qualified, not locked, and not opted out, then sends a contextual follow-up. At 72h, it sends one final polite nudge. No further messages.
- **Alternate flow:** Lead replies or a human takes over: all pending timers are cancelled instantly.

**UC-09 – Nightly Owner Brief**

- **Actor:** Business Owner. **Trigger:** Scheduled time (default 20:00 local).
- **Main flow:** System compiles the day's new leads, hot leads, silent leads, and booked calls, and sends a concise WhatsApp recap to the owner's number.

## 5. Functional Requirements

Priority: **M** = Must, **S** = Should, **C** = Could.

### 5.1 Instant Lead Qualifier

| ID | Requirement | Pri |
| --- | --- | --- |
| FR-001 | Receive inbound WhatsApp messages via a verified webhook endpoint | M |
| FR-002 | Validate Meta signature on every webhook request and reject invalid ones | M |
| FR-003 | Process messages idempotently (ignore duplicate message IDs) | M |
| FR-004 | Send the first reply within 5 seconds (p95) of receipt | M |
| FR-005 | Answer questions using only the client-supplied knowledge base (FAQ, pricing, services, hours) | M |
| FR-006 | Never invent prices, availability, or promises not in the knowledge base | M |
| FR-007 | Ask up to 3 qualifying questions: service, budget, timeline; one question per message | M |
| FR-008 | Offer a call or booking slot via configured link or time options once qualified | M |
| FR-009 | Support text messages; acknowledge media (image, voice note) and route it to a human | S |
| FR-010 | Flag low-confidence or out-of-scope questions for human follow-up | M |
| FR-011 | Honor opt-out keywords (e.g. STOP) and never message that lead again | M |
| FR-012 | Apply per-lead and per-number rate limits to prevent loops and spam | M |

### 5.2 Human Takeover Lock

| ID | Requirement | Pri |
| --- | --- | --- |
| FR-020 | Detect outbound messages sent by a human on the connected number | M |
| FR-021 | On detection, set a per-conversation Redis lock with configurable TTL (12–24h) | M |
| FR-022 | While locked, the system must not send any AI message to that lead | M |
| FR-023 | Cancel pending follow-ups for the lead when the lock is set | M |
| FR-024 | Allow manual release or resume via admin panel or a command | S |
| FR-025 | Distinguish system-sent messages from human-sent messages (no self-triggered locks) | M |
| FR-026 | Log every lock set, expire, and release event with timestamp | M |

### 5.3 Smart Follow-Up Scheduler

| ID | Requirement | Pri |
| --- | --- | --- |
| FR-030 | Schedule a follow-up 24h after the lead's last message if qualified and silent | M |
| FR-031 | Schedule one final nudge at 72h | M |
| FR-032 | Generate follow-ups referencing the lead's stated service and context | M |
| FR-033 | Cancel all pending follow-ups immediately on lead reply, human takeover, opt-out, or booking | M |
| FR-034 | Use approved message templates when the lead is outside the Customer Service Window | M |
| FR-035 | Send follow-ups only within configured business hours of the lead's time zone | S |
| FR-036 | Never send more than 2 automated follow-ups per lead | M |

### 5.4 CRM / Sheets Sync and Nightly Brief

| ID | Requirement | Pri |
| --- | --- | --- |
| FR-040 | Extract `name`, `phone`, `service_needed`, `budget`, `urgency`, `status` into a strict JSON schema | M |
| FR-041 | Validate extraction output against the schema; retry once, then store as `needs_review` | M |
| FR-042 | Write or update one row per lead in Google Sheets (upsert by phone number) | M |
| FR-043 | Support a generic CRM webhook (JSON POST) with retry and dead-letter handling | S |
| FR-044 | Send the owner a nightly WhatsApp summary of hot leads, new leads, and booked calls | M |
| FR-045 | Score leads as hot, warm, or cold using urgency, budget fit, and engagement | S |
| FR-046 | Owner can configure brief time and recipient number | S |

### 5.5 Setup and Administration (Minimum Viable)

| ID | Requirement | Pri |
| --- | --- | --- |
| FR-050 | Admin can connect WhatsApp credentials, LLM key, and Google Sheet per client | M |
| FR-051 | Admin can edit the knowledge base, tone, qualifying questions, and business hours | M |
| FR-052 | Encrypt all stored credentials | M |
| FR-053 | Admin can view conversation logs and lead list per client | M |
| FR-054 | Admin can pause the AI per number (global kill switch) | M |

### 5.6 Lead Status Model

`new` → `qualifying` → `qualified` → `booked` | `human_active` | `follow_up_sent` | `cold` | `opted_out` | `needs_review`

## 6. Non-Functional Requirements

| ID | Category | Requirement |
| --- | --- | --- |
| NFR-01 | Performance | First reply p95 ≤ 5s; p99 ≤ 8s (excluding Meta delivery latency) |
| NFR-02 | Capacity | Support 500 leads/month per number and 3 numbers per client on the Growth plan; design headroom for 50 concurrent clients |
| NFR-03 | Availability | 99.5% monthly uptime for the webhook endpoint after pilot phase |
| NFR-04 | Reliability | Queue and retry failed sends and syncs with exponential backoff; no lost inbound messages |
| NFR-05 | Security | TLS everywhere; credentials encrypted at rest; webhook signature verification; least-privilege API scopes |
| NFR-06 | Privacy | Per-client data isolation; data retention configurable (default 12 months); deletion on request within 30 days |
| NFR-07 | Compliance | Follow WhatsApp Business and Commerce policies, opt-in and opt-out rules, GDPR and local data protection laws |
| NFR-08 | AI Safety | Hallucination guardrails; no medical, legal, or price promises beyond the knowledge base; human escalation path always available |
| NFR-09 | Observability | Structured logs, error alerts, and per-message audit trail with lead ID and message ID |
| NFR-10 | Maintainability | Modular services (webhook, worker, scheduler, sync); config-driven client setup; ≥70% unit test coverage on core logic |
| NFR-11 | Usability | Client onboarding completed in under 60 minutes with guided checklist |
| NFR-12 | Cost | Infrastructure cost per client ≤ 15% of plan price (BYOK keeps messaging and LLM cost with the client) |
| NFR-13 | Portability | Deployable on a single VM or container host; no vendor lock-in beyond Postgres and Redis |
| NFR-14 | Accuracy | Extraction field accuracy ≥ 90% on pilot conversations; zero unauthorized messages while locked |

## 7. Data Requirements

### 7.1 Core Entities

| Entity | Key Fields |
| --- | --- |
| Client | id, name, plan, timezone, business\_hours, status |
| WhatsApp Number | id, client\_id, phone\_number\_id, encrypted\_token, owner\_phone |
| Lead | id, client\_id, phone, name, service\_needed, budget, urgency, status, score, last\_message\_at |
| Conversation | id, lead\_id, state, takeover\_until, opted\_out |
| Message | id, conversation\_id, direction, sender\_type (lead / ai / human), body, wa\_message\_id, timestamp |
| FollowUp | id, lead\_id, type (24h / 72h), scheduled\_at, status |
| KnowledgeBase | id, client\_id, faq, pricing, services, tone, qualifying\_questions |
| SyncLog | id, lead\_id, target, status, attempts, error |

### 7.2 Extraction Schema

```json
{
  "name": "string | null",
  "phone": "string (E.164)",
  "service_needed": "string | null",
  "budget": "string | null",
  "urgency": "low | medium | high | null",
  "status": "new | qualifying | qualified | booked | needs_review"
}
```

### 7.3 State Stores

- **PostgreSQL:** leads, conversations, message logs, configuration (system of record).
- **Redis:** takeover locks, rate limits, follow-up timers, webhook de-duplication keys.

## 8. External Interface Requirements

| Interface | Requirement |
| --- | --- |
| WhatsApp Cloud API | Inbound webhooks, outbound text and template messages, delivery status events |
| LLM API | Client-supplied key; replaceable provider via abstraction layer; timeout 4s with fallback |
| Google Sheets API | OAuth or service account; upsert by phone number |
| CRM Webhook | Configurable URL, JSON payload, shared-secret header |
| Admin UI | Minimal web interface (Cloudflare Pages) for setup, logs, and kill switch |

## 9. Constraints, Risks, and Mitigations

| # | Risk / Constraint | Impact | Mitigation |
| --- | --- | --- | --- |
| R1 | **Human-message detection:** the Cloud API does not natively report messages a rep types in the WhatsApp Business app unless the number uses Meta's coexistence/echo feature | Core feature may not work for some clients | Validate during Days 1–2; support coexistence setup, or provide a rep inbox / `/pause` command as fallback |
| R2 | **24-hour window:** follow-ups at 24h and 72h may fall outside the free-form window and need paid, pre-approved templates (CTWA entry windows may extend this) | Follow-ups fail or cost extra | Pre-approve generic follow-up templates; send at \~22h where possible; verify current Meta rules before launch |
| R3 | Meta pricing and free-tier rules change | Cost model shifts | Treat as BYOK; re-verify at launch; state it in the client contract |
| R4 | LLM hallucination or wrong pricing | Reputation damage | Knowledge-base-only answers, escalation on low confidence, conversation review in the pilot |
| R5 | Client onboarding friction (Meta Business verification) | Slow time-to-value | White-glove setup for the first 10 clients; onboarding checklist |
| R6 | Local-laptop hosting | Downtime during pilots | Move to a low-cost VM before first paying client goes live |
| R7 | Spam or ban risk on WhatsApp | Number blocked | Strict opt-out handling, 2-follow-up cap, rate limits, quality-rating monitoring |

## 10. Acceptance Criteria (MVP Exit)

1. A new lead message receives an accurate reply in ≤ 5s (p95) across 50 test conversations.
2. Lead is asked service, budget, and timeline and offered a booking slot.
3. When a human replies, the AI sends zero further messages during the lock period.
4. A silent qualified lead receives exactly one 24h and one 72h follow-up; both cancel on reply or takeover.
5. Each lead appears in Google Sheets with all six fields correctly populated.
6. Owner receives the nightly brief at the configured time with accurate counts.
7. Opt-out is honored 100% of the time.
8. At least 3 pilot clients run for 7 days without critical defects.

## 11. Delivery Plan and Commercial Notes

| Phase | Days | Deliverable |
| --- | --- | --- |
| Core build | 1–4 | Webhook, qualifier, takeover lock, extractor |
| Automation | 5–6 | Follow-up worker, Sheets/CRM sync, nightly brief |
| Demo | 7 | 45-second demo video |
| Go-to-market | 8–14 | Outreach to 50 businesses; close first paying clients |

**Pricing (reference):** Starter $149/month (1 number, 500 leads). Growth $249/month (3 numbers, follow-ups, sync, nightly brief). Founding clients: $149/month or $299 for 3 months upfront with white-glove setup. Payments via a Merchant of Record (Paddle).

## 12. Requirements Traceability

| Blueprint Feature | Use Cases | Requirements |
| --- | --- | --- |
| Instant Lead Qualifier | UC-01, 02, 03 | FR-001 to FR-012 |
| Human Takeover Lock | UC-04, 05 | FR-020 to FR-026 |
| Smart Follow-Up Scheduler | UC-06, 07 | FR-030 to FR-036 |
| CRM Sync and Nightly Brief | UC-08, 09 | FR-040 to FR-046 |
| Setup and Admin | UC-10, 11 | FR-050 to FR-054 |

## 13. Approval

| Role | Name | Signature | Date |
| --- | --- | --- | --- |
| Product Owner |  |  |  |
| Technical Lead |  |  |  |
| Pilot Client Representative |  |  |  |
