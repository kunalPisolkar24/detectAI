# Analysis Pipeline

One document: admitted, tokenized once, cut into chunks, scored in batches, aggregated into one verdict. The submitted text is never rewritten, so highlight spans point into the exact text the client sent.

## The whole path

```mermaid
graph LR
    START(["start: submitted text"]) --> A{"admissible?"}
    A -->|"blank, wrong type, too long, no tokens"| REJ["InvalidDocument"] --> END(["end: INVALID_ARGUMENT"])
    A -->|"yes"| T["tokenize once: ids + offsets"]
    T --> W["cut at sentence or line boundaries"]
    W --> C["chunks: ids, char span, scored token count"]
    C --> S["score each batch on the engine"]
    S --> G["aggregate by scored-token weight"]
    G --> END(["end: verdict + highlight spans"])
```

## Admission

```mermaid
graph TB
    START(["start: text on the use case"]) --> Q1{"is it text?"}
    Q1 -->|"no"| X["reject"] --> END(["end: INVALID_ARGUMENT"])
    Q1 -->|"yes"| Q2{"non-blank after stripping<br/>whitespace and controls?"}
    Q2 -->|"no"| X
    Q2 -->|"yes"| Q3{"within MAX_TEXT_CHARS?"}
    Q3 -->|"no"| X
    Q3 -->|"yes"| Q4{"tokenizes to at least one token?"}
    Q4 -->|"no"| X
    Q4 -->|"yes"| OK["keep the text byte-for-byte"] --> END(["end: admitted"])
```

Over-limit text is rejected, never truncated: a truncated document is a different document.

## One tokenization, aligned cuts

One tokenizer call returns content token IDs (no special tokens) and each token's character offsets. Chunk input shape:

```mermaid
graph LR
    START(["window and overlap"]) --> W["window = min(CHUNK_TOKEN_LIMIT, model ceiling)"]
    W --> S["minus 2 special tokens ([CLS], [SEP])"]
    S --> O["minus overlap (context tokens)"]
    O --> C["content tokens per chunk"]
    O --> X["context: preceding overlap tokens, unscored"]
    C --> I["input = [CLS] + context + content + [SEP]<br/>up to window tokens; first/last chunks are shorter"]
    X --> I
    I --> END(["end: one chunk"])
```

Cuts prefer a sentence end (`.`, `!`, `?` at a token's end) or a line break immediately before the next token — but only when the cut lands at or past the halfway point of the content window; otherwise the chunk would shrink too far. Scored regions are contiguous and never overlap, even when inputs carry context tokens. `scored_tokens` (the region's own token count, context excluded) is the aggregation weight.

## The two cores

**Preparation.** One tokenizer port, one facade (`DocumentPreprocessor`) owning admission and windowing.

```mermaid
classDiagram
    class Tokenizer {
        <<interface>>
        +encode(text) Encoding
        +cls_token_id
        +sep_token_id
        +pad_token_id
        +special_token_count
    }
    class FastTokenizer
    class DocumentPreprocessor {
        +prepare(text) PreparedDocument
        +split(text, encoding)
        +window_tokens
    }
    class Chunk {
        +index
        +token_ids
        +context_tokens
        +scored_tokens
        +char_start
        +char_end
    }
    Tokenizer <|.. FastTokenizer
    DocumentPreprocessor o--> Tokenizer : injected
    DocumentPreprocessor o--> Chunk : emits
    note for Chunk "scored_tokens is the aggregation weight, not the model input length"
```

**Scoring and verdict.** The engine returns one AI probability per chunk; the aggregator weighs regions into a verdict.

```mermaid
classDiagram
    class Engine {
        <<interface>>
        +score(sequences)
        +warmup(length)
    }
    class OnnxEngine
    class VerdictAggregator {
        +aggregate(regions) DocumentVerdict
    }
    class ScoredRegion {
        +char_start
        +char_end
        +scored_tokens
        +ai_probability
    }
    Engine <|.. OnnxEngine
    VerdictAggregator o--> ScoredRegion : weighs by scored_tokens
    note for OnnxEngine "logits shape [batch, 2]; two-class softmax; column 1 is AI"
```

## Engine guards

A call the session cannot hold is refused (`EngineError` → `INTERNAL`), never truncated or attempted.

```mermaid
graph TB
    START(["start: score(sequences)"]) --> E{"empty call?"}
    E -->|"yes"| NONE["return an empty tuple"] --> END(["end: nothing to score"])
    E -->|"no"| B{"wider than batch width?"}
    B -->|"yes"| ERR["EngineError"] --> END(["end: refused"])
    B -->|"no"| L{"any sequence empty<br/>or over the model ceiling?"}
    L -->|"yes"| ERR
    L -->|"no"| RUN["pad, run once, check output shape<br/>and finiteness, softmax"]
    RUN --> END(["end: one AI probability per sequence"])
```

## The verdict

`VerdictAggregator.aggregate()` computes the `scored_tokens`-weighted mean of region AI probabilities. `is_ai_generated` is true when that mean is at or above `AI_DETECTION_THRESHOLD`. Spans: one per region, in document order, never merged — each span keeps its own region's probability.

## Next

- **[Models and artifacts](models.md)** — where the session and tokenizer come from.
- **[Design: pipeline](../../specification/pipeline.md)** — the decisions behind these rules.
