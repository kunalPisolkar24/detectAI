# Extraction

Admitted bytes + sniffed MIME in, cleaned text out (`app/processing/extraction/`). One pass: deadline → one strategy by MIME → `normalize()` → output cap.

No strategy re-sniffs. Dispatch uses the MIME from validation. No matching strategy (gate/registry disagreement) → `UnreadableDocumentError` (422).

## Pipeline

```mermaid
graph TB
    START(["start: admitted bytes + sniffed mime"]) --> D["deadline computed once<br/>from PROCESSING_BUDGET_SECONDS"]
    D --> W{"which strategy claims<br/>the sniffed mime?"}
    W -->|"none — gate and registry disagree"| UNREAD["422: unreadable"] --> END(["end"])
    W -->|"pdf / docx / txt"| S["the strategy reads its format,<br/>deadline in hand"]
    S -->|"deadline spent mid-read"| T504["504: budget exceeded"] --> END
    S -->|"nothing readable at all"| UNREAD
    S -->|"RawLines"| TAIL["normalize() and the cap → 200<br/>(see the tail, apart)"] --> END
```

## Per-format legs

### PDF

```mermaid
graph TB
    START(["start: admitted pdf bytes, deadline in hand"]) --> OPEN{"pymupdf<br/>opens the stream?"}
    OPEN -->|"no"| U422["422: unreadable"] --> END(["end"])
    OPEN -->|"yes"| WALK["walk text blocks page by page —<br/>each line keeps its y position"]
    WALK -->|"deadline hit between pages"| T504["504: budget exceeded"] --> END
    WALK -->|"nothing readable at all"| U422
    WALK -->|"a page unreadable"| SKIP["skip it — partial: true"] -->|"the walk continues"| WALK
    WALK -->|"all pages walked"| RULES["rules (a)/(b) judge<br/>what to delete"]
    RULES --> DONE["RawLines: ordered lines<br/>+ the partial flag — to the tail"] --> END
```

### DOCX

```mermaid
graph TB
    START(["start: admitted docx bytes, deadline in hand"]) --> STREAM["iterparse streams word/document.xml,<br/>one paragraph held at a time"]
    STREAM -->|"the body part or stream breaks"| U422["422: unreadable"] --> END(["end"])
    STREAM -->|"deadline hit between paragraphs"| T504["504: budget exceeded"] --> END
    STREAM -->|"stream exhausted"| DONE["RawLines: ordered paragraphs —<br/>to the tail"] --> END
    STREAM -->|"each paragraph end"| WHICH{"what does the<br/>paragraph hold?"}
    WHICH -->|"field instruction text"| DROP["dropped —<br/>not a line"] -->|"the stream goes on"| STREAM
    WHICH -->|"plain text<br/>or a field result"| LINE["a raw line"] -->|"the stream goes on"| STREAM
```

### TXT

```mermaid
graph TB
    START(["start: admitted txt bytes — the deadline is never checked"]) --> DEC["one strict UTF-8 decode,<br/>split into lines"]
    DEC -->|"decode fails"| U422["422: unreadable —<br/>defense in depth: the gate only<br/>admits decodable bytes"] --> END(["end"])
    DEC -->|"decoded"| DONE["RawLines: ordered lines —<br/>to the tail"] --> END
```

### Shared tail: cleaning + cap

```mermaid
graph TB
    START(["start: RawLines from any strategy"]) --> CLEAN["normalize(): one ordered pass —<br/>LF reunify · invisible drop · nbsp to space<br/>hyphen rejoin · page-marker drop · space and blank collapse"] --> CAP{"over the<br/>character cap?"}
    CAP -->|"yes"| CUT["200: the exact prefix,<br/>truncated: true"] --> END(["end"])
    CAP -->|"no"| FULL["200: full text,<br/>truncated = the partial flag"] --> END
```

## One call, in order

```mermaid
sequenceDiagram
    autonumber
    participant R as processing service
    participant S as extraction service
    participant X as the strategy by sniffed mime
    participant N as normalize()

    R->>S: extract(admitted bytes, mime)
    S->>S: Deadline.from_budget(budget) — computed once
    S->>X: extract(data, deadline)
    X-->>S: RawLines — ordered lines, partial flag
    S->>N: the ordered lines
    N-->>S: cleaned text, one pure pass
    S->>S: enforce the character cap once, set truncated
    S-->>R: ExtractionResult (text, truncated)
    note over X: the deadline is checked inside the strategy's loops — between pages or paragraphs
```

## Deadline

Computed once per request (`perf_counter` + budget, default 10 s), passed down as a value.

| Question | Answer |
|----------|--------|
| On expiry? | `BudgetExhaustedError` → 504 |
| Overshoot? | ≤ one page (PDF) or one paragraph (DOCX); TXT does not check |
| Termination without the clock? | Bounds: 1,000 pages, 30 MiB unpacked DOCX, 1,000,000 output chars |

## Strategies

| Strategy | Reads | Notes |
|----------|-------|-------|
| PDF (`pymupdf`) | text blocks in reading order, line y-position per page | unreadable page → skipped, `partial=true`; zero text overall → `UnreadableDocumentError`; rules (a)/(b) below |
| DOCX | streams `word/document.xml` (`iterparse`), one paragraph at a time | field *results* kept, field *instructions* dropped; tabs and hard breaks kept |
| TXT | one strict UTF-8 decode, `splitlines()` | no deadline check |

### PDF rules (a) and (b)

Both delete only in the edge zone (top/bottom band of the page) and are tuned by [Configuration](../getting-started/configuration.md) knobs.

- **Rule (a) — running headers/footers.** Same text (digits normalized to `#`) near the top or bottom edge on ≥ `HEADER_REPETITION_RATIO` (default 0.8) of pages, within `EDGE_TOLERANCE_RATIO` (0.02) vertical drift, on ≥ `REPETITION_MIN_PAGES` (4) pages. Digit-only lines (key becomes `###` etc.) are excluded — they belong to rule (b). Search band: `HEADER_EDGE_ZONE_RATIO` (0.20).
- **Rule (b) — folios (page numbers).** Line alone in its block, in the `EDGE_ZONE_RATIO` (0.10) band, shaped `- 7 -`, `7`, `vii`, or `Page 7 of 30`. Deletes only if ≥ 3 candidates exist and their values read mostly monotonic (`FOLIO_MONOTONIC_RATIO`, 0.70) in one direction (ascending or descending, by majority of adjacent pairs), restarting runs where the value drops below half. Shape + position + ordering must all agree.

## Cleaning

`normalize(lines)` is pure, same for all formats, in this order (`cleaning.py`):

1. Line endings → `\n` (`\r\n`, `\r`, U+2028, U+2029).
2. Drop control/invisible characters (zero-width, BOM, soft hyphen; tab survives).
3. Non-breaking space (`\xa0`) → space.
4. `word-\nword` → joined (hyphen removed when word characters flank the break).
5. Drop whole-line page markers: `Page N of M`, `- N -` (case-insensitive, trimmed).
6. Collapse space/tab runs per line and trim lines; collapse 3+ newlines to one blank line; strip the whole text.

## Output cap and `truncated`

`OUTPUT_CHAR_LIMIT` (default 1,000,000) enforced once, after cleaning, for all formats.

| Case | Response |
|------|----------|
| Text ≤ cap, no skipped page | full text, `truncated: false` |
| Text > cap | first 1,000,000 chars, `truncated: true` (not an error) |
| PDF page(s) skipped, some text read | readable text, `truncated: true` |

`truncated` = returned text is not the complete extractable text. One flag, one meaning.

The load corpus ([Testing](../guides/testing.md)) avoids every cleaning rule, so its expected output is the fitted text — or its exact capped prefix.

## Types

```mermaid
classDiagram
    class DocumentExtractionService {
        -registry
        -processingBudgetSeconds
        -outputCharLimit
        +extract(data, mime)
    }
    class DocumentExtractionStrategy {
        <<protocol>>
        +extract(data, deadline)
    }
    class PdfExtractionStrategy
    class DocxExtractionStrategy
    class TextExtractionStrategy
    class Deadline {
        +from_budget(seconds)
        +expired()
    }
    class RawLines {
        +lines
        +partial
    }
    class ExtractionResult {
        +text
        +truncated
    }
    class CleaningKnobs
    DocumentExtractionStrategy <|-- PdfExtractionStrategy
    DocumentExtractionStrategy <|-- DocxExtractionStrategy
    DocumentExtractionStrategy <|-- TextExtractionStrategy
    DocumentExtractionService o--> DocumentExtractionStrategy : mime-keyed registry
    DocumentExtractionStrategy ..> Deadline : checks between steps
    DocumentExtractionStrategy ..> RawLines : returns
    DocumentExtractionService ..> ExtractionResult : cap verdict, one owner
    note for DocumentExtractionService "the single place the character cap is enforced"
    note for PdfExtractionStrategy "the only strategy wired with CleaningKnobs"
```

```mermaid
classDiagram
    class DocumentExtractionService {
        -registry
        -processingBudgetSeconds
        -outputCharLimit
        +extract(data, mime)
    }
    class DocumentExtractionStrategy {
        <<protocol>>
        +extract(data, deadline)
    }
    class PdfExtractionStrategy {
        -knobs: CleaningKnobs
        +extract(data, deadline)
    }
    class DocxExtractionStrategy {
        +extract(data, deadline)
    }
    class TextExtractionStrategy {
        +extract(data, deadline)
    }
    class _Line {
        +text: str
        +y_top: float
        +y_bottom: float
        +alone_in_block: bool
    }
    class Deadline {
        -expires_at: float
        +from_budget(seconds)$
        +expired()
    }
    class RawLines {
        +lines: list
        +partial: bool
    }
    class ExtractionResult {
        +text: str
        +truncated: bool
    }
    class CleaningKnobs {
        +header_repetition_ratio: float
        +repetition_min_pages: int
        +header_edge_zone_ratio: float
        +edge_zone_ratio: float
        +edge_tolerance_ratio: float
        +folio_monotonic_ratio: float
    }
    DocumentExtractionStrategy <|-- PdfExtractionStrategy
    DocumentExtractionStrategy <|-- DocxExtractionStrategy
    DocumentExtractionStrategy <|-- TextExtractionStrategy
    PdfExtractionStrategy o--> CleaningKnobs
    PdfExtractionStrategy ..> _Line : one drawn line, judged in place
    DocumentExtractionStrategy ..> Deadline : carried down as a value
    DocumentExtractionStrategy ..> RawLines : returns
    DocumentExtractionService ..> ExtractionResult : returns
    note for _Line "the PDF parser's whole working vocabulary: y positions are fractions of page height"
    note for Deadline "from_budget starts the monotonic clock; expired is the only check"
    note for RawLines "partial: some document was skipped unreadable, folded into truncated later"
```

`_Line` is rule (a)/(b)'s entire input. `normalize()` is a plain function, so it appears in no class diagram.

## Errors

```mermaid
classDiagram
    class ExtractionError
    class BudgetExhaustedError
    class UnreadableDocumentError
    ExtractionError <|-- BudgetExhaustedError
    ExtractionError <|-- UnreadableDocumentError
    note for BudgetExhaustedError "the deadline spent between steps: shaped 504"
    note for UnreadableDocumentError "content that fails after admission: 422, including a gate-registry mismatch"
```

Both stay generic on the wire. Admission failures never reach this family.

Next: [Observability](observability.md) · [HTTP API](../reference/http-api.md).
