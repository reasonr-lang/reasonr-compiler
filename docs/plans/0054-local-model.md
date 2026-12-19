# Plan: sensitive data and external models

| | |
|---|---|
| **Basis** | [Roadmap](../roadmap.md), §2 item 7 (the former item 23, "a local model to protect sensitive data sent to external APIs"). The compiler guards the fields a model marks `@sensitive`; free text a user types — a note, a chat message, a description — may hold a phone, a name or a card number nobody marked, and it reaches external models through the apps' assistant, the agents over MCP and the analysis of version 2 |
| **Status** | Draft 2026-12-17; the decisions of §6 are proposals for the author |
| **Repositories** | `reasonr-engine` (the egress guard, the assistant, MCP), `reasonr-compiler` (the free-text marking, the checks), a new adapter module for the local model's runtime, `reasonr-deploy` (the model's server in the three ways), the pilot, `reasonr-docs` |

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
2. **Free text** is scanned by a **local model** running inside the deployment's perimeter — a named-entity recognizer for personal data (names, phones, e-mails, addresses, card and account numbers, document numbers) and, optionally, a small language model for what a recognizer misses — and its findings are replaced the same way.
3. The external model's answer is **rehydrated** locally: a placeholder becomes its value again before it reaches the user or a command; a command the answer proposes is still confirmed by the user (plan 0045).
4. Each masking is **recorded** (which kinds, how many, by which rule; never the values) for the operator's audit and for tuning.

Policies per environment: `egress: {mode: mask|block|allow, kinds: [phone, email, card, …], localModel: {type: …, url: …}}`; `block` refuses a call that would send what the policy forbids.

## 3. In the model

- `@freetext` on a `string` field the model knows to be user-typed text (a note, a message), so the guard scans it and the compiler warns when such a field flows to an external request (W) as it does for sensitive ones; a field may be declared `@freetext(sensitive)` — encrypted as sensitive, scanned on the way out.
- `reasonr check --suggest-sensitive` runs the local model over the model's tests and demo data and lists the fields whose values look personal.

## 4. Stages

| Stage | Content | Done when |
|---|---|---|
| **K1** | The guard for marked values: placeholders, rehydration, the record; the assistant and MCP through it | The pilot's assistant answers about a rider without the rider's phone in the prompt |
| **K2** | The local model: the adapter, the recognizer, its deployment | A note with a phone and a card number typed in the pilot's dispatch, masked before the assistant's model sees it |
| **K3** | Policies, `block`, the audit record | A policy blocking card numbers refuses the call and records it |
| **K4** | `@freetext`, its checks, `--suggest-sensitive` | The pilot's free-text fields marked; its demo data's personal-looking fields listed |

## 5. The pilot

Its assistant and its agents work through the guard with the local model in every environment; its dispatch notes and rider messages masked on the way out; the record shows what was masked in a week.

## 6. Decisions (proposed)

| # | Question | Proposal | Alternatives |
|---|---|---|---|
| D1 | What the local model is | **A personal-data recognizer by default (rules and a small NER model), a local language model optional** | A local LLM only: heavier, slower, harder to test |
| D2 | Masking | **Reversible placeholders kept locally for the conversation** | Irreversible redaction: the answer cannot refer to the value |
| D3 | The default policy | **`mask` for marked and recognized kinds** | `allow` (today's behaviour) or `block` |
| D4 | Where the guard runs | **In the engine, for every external model call it makes or serves** | In each client: the operator cannot rely on it |
| D5 | The model's runtime | **An adapter over an OpenAI-compatible local server** (llama.cpp, Ollama, vLLM) and a built-in recognizer | A fixed embedded model in `reasonrd`: the binary grows, updates need our releases |

## 7. Risks

| Risk | Answer |
|---|---|
| The recognizer misses a value | Marked fields never depend on it; `--suggest-sensitive` and the record tune the kinds; `block` for the kinds an operator cannot risk |
| Latency of the local model | A recognizer in milliseconds; the language model only when the policy asks; measured on the assistant's p95 |
| Placeholders confuse the external model | Typed placeholders (`⟨phone⟩`) it can reason about; tested on the pilot's assistant's evaluation set |

## 8. Progress

Not started.
