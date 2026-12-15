# WhatsApp Message Templates

Submit both templates in **Meta Business Manager → WhatsApp Manager → Message
templates** (or the WhatsApp app dashboard under **Account tools → Message
templates**). Use the exact names, category, language, and body text below.

## Template 1: followup_nudge

| Field | Value |
| --- | --- |
| Name | `followup_nudge` |
| Category | **Utility** |
| Language | **English** |
| Body | `Hi {{1}}, just checking in about {{2}}. Reply here whenever you are ready and we will pick things up from there.` |

Example values for review/testing:

- `{{1}}`: `Ayesha`
- `{{2}}`: `the 2-bed apartment`

The app uses this template for the final follow-up at 72 hours, when the 24-hour
customer-service window has closed. `{{1}}` is the lead's name and `{{2}}` is
the lead's service/topic.

## Template 2: daily_brief

| Field | Value |
| --- | --- |
| Name | `daily_brief` |
| Category | **Utility** |
| Language | **English** |
| Body | `Daily lead recap: {{1}}. Hot leads today: {{2}}. Reply here anytime to ask about a lead.` |

Example values for review/testing:

- `{{1}}`: `New leads: 3 | Hot: 1 | Booked: 0 | Silent: 2`
- `{{2}}`: `Ayesha - 2-bed apartment - $120,000`

The app uses this template when the nightly brief is sent outside the 24-hour
customer-service window. `{{1}}` is the day's lead summary and `{{2}}` is the
hot-lead list.

## Submission notes

- **Meta may recategorise templates.** After review, Meta can move a template
  from Utility to Marketing (or another category) or reject it if it considers
  the content promotional. Check the approved category before launch and resubmit
  or adjust the wording if needed.
- **Approval can take time.** Template review is not instant and can take from
  minutes to hours, and sometimes longer if Meta asks for clarification. Submit
  both templates during onboarding, not on the go-live day, and check their
  status in WhatsApp Manager before enabling live follow-ups and briefs.
- **Variables must not start or end the body.** Meta rejects templates whose
  body begins or ends with a variable placeholder. Keep fixed text before the
  first `{{n}}` and after the last `{{n}}`, as in the bodies above. Use numbered
  placeholders (`{{1}}`, `{{2}}`) in order and do not leave gaps.
- Keep the template name exactly `followup_nudge` and `daily_brief` (lowercase
  with underscores), matching the app's configuration and send code.
