# Validation

Admission gate (`app/processing/validation/`): decide from the bytes alone whether the upload is an accepted type, within bounds. Admission ≠ readability — an admitted PDF may still yield no text (see [Extraction](extraction.md)).

## Rule: bytes vote, headers don't

`Content-Type` and `filename` are metadata only. Each strategy sniffs a signature, opens the recognized container, then checks one bound. The sniffed MIME is the response `content_type` and the extraction dispatch key.

| Strategy | Sniff | Container | Bound (default) |
|----------|-------|-----------|-----------------|
| PDF | `%PDF-` | `pypdf` opens it | ≤ 1,000 pages (`MAX_PDF_PAGES`) |
| DOCX | `PK\x03\x04` zip header | zip opens, `word/document.xml` present | ≤ 30 MiB total unpacked size (`DOCX_MAX_UNCOMPRESSED_BYTES`) |
| TXT | strict UTF-8 decode | — (decode is everything) | upload limit only (3 MiB) |

- Order is PDF → DOCX → TXT. TXT is last: almost any text decodes as UTF-8 and would otherwise claim other formats' bytes.
- DOCX unpacked size is summed from zip member metadata before any content byte is read.
- Recognizable container that won't open → corrupt (422), not unsupported (415).

## The walk

First claim wins. A typed verdict stops the walk. No claim → 415.

```mermaid
graph TB
    START(["start: bytes on the wire"]) --> W{"the strategy walk, in order"}
    W -->|"a claim: pdf, docx,<br/>or text/plain"| ADM["admitted — the mime keys<br/>the extraction pipeline"] --> END(["end"])
    W -->|"a typed verdict inside<br/>an attempt"| V["413 or 422"] --> END
    W -->|"every attempt passed"| D415["415: unsupported type,<br/>detail names the sniffed guess"] --> END
```

No claim raises `UnsupportedTypeError`; its detail names a best-effort guess from a magic table in `diagnosis.py` (PNG, JPEG, GIF, legacy MS Word, gzip, zip, …). Diagnosis never admits anything.

## Per-strategy attempts

### PDF

```mermaid
graph TB
    START(["start: bytes meet the pdf attempt"]) --> SIG{"starts with<br/>%PDF- ?"}
    SIG -->|"no"| MISS["none of mine —<br/>the docx attempt starts"]
    SIG -->|"yes"| OPEN["pypdf opens the container"]
    OPEN -->|"unreadable"| O1["422: corrupt"]
    OPEN -->|"over the page bound"| O2["413: too large"]
    OPEN -->|"within the 1,000-page bound"| O3["admitted: application/pdf —<br/>the pipeline takes over"]
    MISS --> END(["end"])
    O1 --> END
    O2 --> END
    O3 --> END
```

### DOCX

```mermaid
graph TB
    START(["start: bytes meet the docx attempt"]) --> SIG{"zip magic?"}
    SIG -->|"no"| MISS["none of mine —<br/>the txt attempt starts"]
    SIG -->|"yes"| OPEN["zip opens, the word/document.xml body part required,<br/>the 30 MiB unpack sum read from metadata only"]
    OPEN -->|"broken or no body part"| O1["422: corrupt"]
    OPEN -->|"over the unpack bound"| O2["413: too large"]
    OPEN -->|"within bounds"| O3["admitted: the docx mime —<br/>the pipeline takes over"]
    MISS --> END(["end"])
    O1 --> END
    O2 --> END
    O3 --> END
```

### TXT

```mermaid
graph TB
    START(["start: bytes meet the txt attempt"]) --> SIG{"strict<br/>UTF-8 decode?"}
    SIG -->|"not decodable"| O1["415: unsupported type —<br/>every attempt has passed, so the<br/>detail names the sniffed guess"]
    SIG -->|"decodable"| O2["admitted: text/plain —<br/>the pipeline takes over"]
    O1 --> END(["end"])
    O2 --> END
```

## Walk as calls

```mermaid
sequenceDiagram
    autonumber
    participant R as processing service<br/>(DocumentProcessingService._admit)
    participant S as validation service
    participant P as pdf strategy
    participant D as docx strategy
    participant T as txt strategy

    R->>S: validate(bytes)
    S->>P: validate(bytes)
    P-->>S: a claim, a typed verdict, or none-of-mine
    S->>D: validate(bytes) — only if pdf passed on
    D-->>S: a claim, a typed verdict, or none-of-mine
    S->>T: validate(bytes) — only if docx passed on
    T-->>S: a claim, or none-of-mine
    alt a claim landed
        S-->>R: ValidationOutcome(sniffed mime)
    else every strategy passed
        S-->>R: UnsupportedTypeError — the 415
    end
```

## Registry

```mermaid
classDiagram
    class DocumentValidationService {
        +validate(data)
    }
    class DocumentValidationStrategy {
        <<protocol>>
        +validate(data)
    }
    class PdfValidationStrategy
    class DocxValidationStrategy
    class TextValidationStrategy
    class ValidationOutcome {
        +mime
    }
    DocumentValidationStrategy <|-- PdfValidationStrategy
    DocumentValidationStrategy <|-- DocxValidationStrategy
    DocumentValidationStrategy <|-- TextValidationStrategy
    DocumentValidationService o--> DocumentValidationStrategy : ordered registry, first claim wins
    DocumentValidationStrategy ..> ValidationOutcome : claims a type or passes
    note for TextValidationStrategy "registered last: decodable bytes must never shadow the others"
```

```mermaid
classDiagram
    class DocumentValidationStrategy {
        <<protocol>>
        +validate(data)
    }
    class PdfValidationStrategy {
        -max_pages: int
        +validate(data)
    }
    class DocxValidationStrategy {
        -max_uncompressed_bytes: int
        +validate(data)
    }
    class TextValidationStrategy {
        +validate(data)
    }
    class ValidationOutcome {
        +mime: DocumentMime
    }
    DocumentValidationStrategy <|-- PdfValidationStrategy
    DocumentValidationStrategy <|-- DocxValidationStrategy
    DocumentValidationStrategy <|-- TextValidationStrategy
    DocumentValidationStrategy ..> ValidationOutcome : claims its type or returns nothing
    note for PdfValidationStrategy "signature, pypdf container open, page-count check"
    note for DocxValidationStrategy "zip signature, body part required, metadata-only unpack sum"
    note for TextValidationStrategy "no state: the strict decode is sniff, container check, and bound in one"
```

Each strategy's only state is its bound, set at boot. Bounds are env-configurable and fail closed to defaults ([Configuration](../getting-started/configuration.md)). The 3 MiB transport bound fires earlier, in the handler's bounded read ([HTTP API](../reference/http-api.md)).

## Errors

```mermaid
classDiagram
    class DocumentValidationError
    class UnsupportedTypeError
    class TooLargeError
    class CorruptDocumentError
    DocumentValidationError <|-- UnsupportedTypeError
    DocumentValidationError <|-- TooLargeError
    DocumentValidationError <|-- CorruptDocumentError
    note for UnsupportedTypeError "no strategy claimed the bytes: 415, detail names the sniffed best guess"
    note for TooLargeError "a bound was breached: 413, detail names the limit"
    note for CorruptDocumentError "recognized container that will not open: 422, generic detail"
```

| Error | HTTP | Wire detail |
|-------|------|-------------|
| `UnsupportedTypeError` | 415 | `unsupported document type: <sniffed guess>` |
| `TooLargeError` | 413 | names the breached limit |
| `CorruptDocumentError` | 422 | generic `corrupt or unsupported upload` |

Next: [Extraction](extraction.md) · [Testing](../guides/testing.md) (load-rig invalid set).
