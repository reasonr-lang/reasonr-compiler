# Plan: sensitive data and external models

| | |
|---|---|
| **Basis** | [Roadmap](../roadmap.md), §2 item 7 (the former item 23, "a local model to protect sensitive data sent to external APIs"). The compiler guards the fields a model marks `@sensitive`; free text a user types — a note, a chat message, a description — may hold a phone, a name or a card number nobody marked, and it reaches external models through the apps' assistant, the agents over MCP and the analysis of version 2 |
| **Status** | Draft 2026-12-17. The author chose Microsoft Presidio for the recognizer on 2026-12-19 (D1, D5); the other decisions of §6 are proposals |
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

## 6. Decisions (proposed)

| # | Question | Proposal | Alternatives |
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

Not started.
