# Plan: sensitive data and external models

| | |
|---|---|
| **Basis** | [Roadmap](../roadmap.md), §2 item 7 (the former item 23, "a local model to protect sensitive data sent to external APIs"). The compiler guards the fields a model marks `@sensitive`; free text a user types — a note, a chat message, a description — may hold a phone, a name or a card number nobody marked, and it reaches external models through the apps' assistant, the agents over MCP and the analysis of version 2 |
| **Status** | Approved by the author on 2026-12-19: Microsoft Presidio for the recognizer (D1, D5), D2–D4 as proposed. Released in 0.7.11 (2026-12-21); the egress record on a real run is plan 0057's (T6) |
| **Repositories** | `reasonr-engine` (the egress guard, the assistant, MCP, the recognizer's port and its Presidio adapter), `reasonr-compiler` (the free-text marking, the checks), `reasonr-deploy` (Presidio's analyzer as a dependency in the three ways), the pilot, `reasonr-docs` |

---

## 1. What there is, and what is missing

**There is:** `@sensitive` fields encrypted per subject, refused by the compiler wherever they would leak, forgotten by their key (plan 0004, 0040); the apps' assistant calling a configured model (`ingress[].assistant: {model, url, keyEnv, …}`, plan 0045), confirming every command that changes data; MCP for agents (plan 0013, 0040); reports' rows without sensitive fields (plan 0047).

**Missing:**
1. **Unmarked sensitive data in free text.** A `string` field the model did not mark may carry personal data; the assistant and the agents send it to an external model as it is.
2. **Marked data on the way out.** A sensitive field an authorized caller reads (the assistant acting for a user, an agent with a role) is sent in the clear to the external model in the prompt.
3. **A guarantee for the operator** that what leaves its perimeter for an external model is what its policy allows, with a record of what was masked.

## 2. The egress guard

Every call of the engine to an external model — the assistant's, an agent's tool result returned over MCP to a remote client, a future analysis agent's — passes a guard in the engine:
1. **Marked values** (`@sensitive`, by the compiler's knowledge of each value's origin) are replaced by stable placeholders (`⟨Rider.phone#3⟩`), kept in a map local to the conversation.
2. **Free text** is scanned by a **local recognizer** running inside the deployment's perimeter: [Microsoft Presidio](https://github.com/microsoft/presidio)'s analyzer (§2.1). Its findings are replaced the same way.
3. The external model's answer is **rehydrated** locally: a placeholder becomes its value again before it reaches the user or a command; a command the answer proposes is still confirmed by the user (plan 0045).
4. Each masking is **recorded** (which kinds, how many, by which rule; never the values) for the operator's audit and for tuning.

Policies per environment: `egress: {mode: mask|block|allow, kinds: [phone, email, card, …], recognizer: {type: presidio, url: …, threshold: 0.6}}`; `block` refuses a call that would send what the policy forbids.

### 2.1. The recognizer: Presidio

[Presidio](https://github.com/microsoft/presidio) (MIT) finds personal data in text. Its analyzer combines several methods:
- rules and checksums: cards by Luhn, IBANs, e-mails, phones, document numbers;
- context words that raise a finding's score;
- named-entity recognition by an NLP model (spaCy by default, a transformers model optionally) for names, places and organizations.

- **A service, not a library.** The analyzer runs as its own container (`presidio-analyzer`, a REST API) beside the engine, inside the perimeter; the engine calls `POST /analyze` with the text, the language and the kinds, and gets the findings' kinds, offsets and scores. The engine's own placeholders and their map do the masking and the rehydration: Presidio's anonymizer is not needed, since the guard must give a value back after the answer.
- **Behind a port.** The engine talks to a recognizer through a port of its own (`PIIRecognizer`), Presidio its first adapter, so another recognizer can replace it without changing the guard.
- **The kinds** of `egress.kinds` map to Presidio's entities: `phone` to `PHONE_NUMBER`, `email` to `EMAIL_ADDRESS`, `card` to `CREDIT_CARD`, `iban` to `IBAN_CODE`, `person` to `PERSON`, `location` to `LOCATION`, `document` to the passport and identity numbers of the languages configured, and so on. A finding below `threshold` is not masked.
- **The model's own recognizers.** Formats a model knows (a booking reference, a member number) are sent as ad-hoc recognizers with the request: a pattern declared on the field (`@freetext(patterns: [...])`) or a type's format the compiler knows.
- **Languages.** Each language needs its NLP model in the analyzer's configuration: English and German first, as the apps speak them. The text's language is the user's language of the call.
- **Deployment.** `reasonr-deploy` places `presidio-analyzer` as a dependency `presidio`, in one instance or several, with its NLP models in the image, and in the three ways. No call leaves the perimeter to find personal data.

## 3. In the model

- `@freetext` on a `string` field the model knows to be user-typed text (a note, a message), so the guard scans it and the compiler warns when such a field flows to an external request (W) as it does for sensitive ones; a field may be declared `@freetext(sensitive)` — encrypted as sensitive, scanned on the way out.
- `reasonr check --suggest-sensitive` runs Presidio (`--presidio URL`, or the container it starts) over the model's tests and demo data and lists the fields whose values look personal.

## 4. Stages

| Stage | Content | Done when |
|---|---|---|
| **K1** | The guard for marked values: placeholders, rehydration, the record; the assistant and MCP through it | The pilot's assistant answers about a rider without the rider's phone in the prompt |
| **K2** | The recognizer: the port, the Presidio adapter, the kinds' mapping, the ad-hoc recognizers, the languages, its deployment | A note with a phone and a card number typed in the pilot's dispatch, masked before the assistant's model sees it |
| **K3** | Policies, `block`, the audit record | A policy blocking card numbers refuses the call and records it |
| **K4** | `@freetext`, its checks, `--suggest-sensitive` | The pilot's free-text fields marked; its demo data's personal-looking fields listed |

## 5. The pilot

Its assistant and its agents work through the guard with Presidio in every environment; its dispatch notes and rider messages masked on the way out; the record shows what was masked in a week.

## 6. Decisions (taken 2026-12-19)

| # | Question | Decision | Alternatives |
|---|---|---|---|
| D1 | What the recognizer is | **Decided 2026-12-19: Microsoft Presidio** — rules, checksums, context and NER (spaCy, a transformers model optionally) | A recognizer of our own; a local LLM only: heavier, slower, harder to test |
| D2 | Masking | **Reversible placeholders kept locally for the conversation** | Irreversible redaction: the answer cannot refer to the value |
| D3 | The default policy | **`mask` for marked and recognized kinds** | `allow` (today's behaviour) or `block` |
| D4 | Where the guard runs | **In the engine, for every external model call it makes or serves** | In each client: the operator cannot rely on it |
| D5 | How it runs | **Decided 2026-12-19:** Presidio's analyzer as a service in the perimeter, behind the engine's recognizer port | Embedded in `reasonrd`: Presidio is Python, the binary would carry a runtime and its models |

## 7. Risks

| Risk | Answer |
|---|---|
| The recognizer misses a value | Marked fields never depend on it; the model's ad-hoc recognizers, Presidio's context words and `threshold` tuned by the record and `--suggest-sensitive`; a transformers model where spaCy's recall is not enough; `block` for the kinds an operator cannot risk |
| Presidio's latency | Short texts only (the free-text fields, not whole records); the analyzer's instances scaled by the deployment; measured on the assistant's p95 |
| Presidio unavailable | The policy decides: `mask` refuses the free text it cannot scan (its field replaced by a placeholder of an unscanned text), `block` refuses the call; never sent unscanned |
| Placeholders confuse the external model | Typed placeholders (`⟨phone⟩`) it can reason about; tested on the pilot's assistant's evaluation set |

## 8. Progress

Done 2026-12-20, nothing released yet: the compiler and the engine on their branches `apps` (this item follows item 6 there), `reasonr-deploy` on `local-model`, the pilot on `apps`. Presidio's analyzer of the image `mcr.microsoft.com/presidio-analyzer` (its English model) ran in Docker for the checks.

| Stage | Done | Shown |
|---|---|---|
| K1 | `internal/egress`: placeholders ⟨Type.field#n⟩ stable in a conversation's session (an MCP session's across its calls), rehydrated in the model's answer and in the arguments of the calls it asks for; the assistant (the history, the question, the tools' answers) and MCP's tool results through it; the record (`msg=egress`: the way, the tenant, the kinds and their counts, never a value) and `reasonr_egress_masked_total`. The compiler knows which fields of a query's answer carry sensitive data whatever the value type marks (`MethodInfo.SensitiveResult`, a public query given its private one's) | The taxi's assistant answers "Your phone is +79990000000" while the model saw ⟨phone#1⟩ in the question and in the profile; an agent over MCP gets ⟨CustomerRow.phone#1⟩, passes it back, and the search finds the customer |
| K2 | The recognizer port (the engine's own, internal: no module outside implements one), its Presidio adapter (`POST /analyze`, the kinds as Presidio's entities, code points to bytes, the analyzer's languages), `egress.recognizer: {type: presidio, url, languages}`; `@freetext` fields and parameters and the answers' fields taken from them (`MethodInfo.FreeTextResult`) scanned, with the model's own patterns; Presidio as a dependency of `reasonr-deploy` in Compose, as a Linux service and on Kubernetes | A dispatcher's note "Maria Lopez complained: call her at +1 512-555-0101, she paid with card 4111 1111 1111 1111" reached the pilot's assistant's model as "⟨person#1⟩ complained: call her at ⟨phone#2⟩, she paid with card ⟨card#3⟩"; the person read the note as written |
| K3 | `egress: {mode: mask\|block\|allow, kinds, threshold}`: mask by default (allow in test mode without a policy), block refuses a call that would send what it forbids, free text no recognizer scanned is never sent | `mode: block, kinds: [card]`: the assistant answers that the policy forbids sending card, the model got no tool result, the record says `blocked=card` |
| K4 | `@freetext`, `@freetext(sensitive)`, `@freetext(patterns: […])` (E1244), W1022 for free text to an external request; `reasonr check --suggest-sensitive --presidio URL` | The pilot's notes, the ride's note and the chat marked; the suggestions: 20 parameters, first the names of people the pilot does not mark (`riderName`, `driverName`, `employeeName`, `personName`, `traineeName`) |

Deviations: Presidio scores a phone without context words 0.4, so the default threshold is 0.35 (the plan's example said 0.6); the ad-hoc recognizers go as the model's patterns applied by the guard, not with Presidio's request; German's NLP model is not in the image (English only), so the deployment's languages name what its image carries; `--suggest-sensitive` needs an analyzer's address (it starts no container); the week's record is the log and the metric, no report of its own; the pilot's assistant was checked with a scripted model, not Claude; the names the suggestions list are not marked in the pilot (the author's call).
