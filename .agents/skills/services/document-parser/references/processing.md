# Processing: pipeline decisions

Use this file for admission, extraction, deadline, cap, and new-format decisions. Admission runs before extraction. Junk dies in admission, before format work starts.

## Pipeline order

`DocumentProcessingService.process` performs admission first, extraction second.

- On an admission verdict, record the matching `RejectionReason` on the observability seam, then re-raise the verdict unchanged.
- Time extraction only. Start the timer after admission returns the sniffed MIME.
- Wrap extraction in `track_extraction` with the sniffed MIME and the document byte length.
- Record exactly one extraction outcome per admitted document: `OK`, `TRUNCATED`, `TIMEOUT`, or `UNREADABLE`.
- Re-raise every verdict after recording. Recording never converts a verdict into a result.

## Admission registry

- Order the validation strategies PDF, DOCX, TEXT. The order is part of the contract.
- A strategy returns a `ValidationOutcome` to claim the bytes. A strategy returns `None` to decline. A decline is not a vote and not an error.
- Text registers last. A decodable UTF-8 body claims TEXT. Any decodable body reaching the text strategy leaves as TEXT.
- On a full decline, raise `UnsupportedTypeError`. Name the probable MIME from `diagnosis.classify_unknown` in the message. Diagnosis names bytes for the error message only. Diagnosis never admits a document.
- Claim by signature first, then open the container. A signature mismatch is a decline. A recognized signature with an unopenable container is `CorruptDocumentError`. A bound exceeded after opening metadata is `TooLargeError`.
- Read the DOCX uncompressed bound from zip member metadata before reading member content. Require the `word/document.xml` part. A zip without the document part is corrupt, not unsupported.

## Extraction registry

- Key the extraction registry by the sniffed `DocumentMime`. Never key extraction by declared `Content-Type`.
- On a missing strategy for an admitted MIME, raise `UnreadableDocumentError`. Admission and registry disagreeing is an error, never a decline.
- A strategy returns `RawLines`: ordered raw lines plus a `partial` flag. A strategy performs no cleaning, no capping, and no `truncated` computation.

## Deadline and caps

- Create one `Deadline` per extraction in `DocumentExtractionService`. Pass the deadline into the strategy. Strategies check the deadline; the service owns the budget.
- PDF checks the deadline before each page. DOCX checks the deadline before each paragraph element. Text checks the deadline never; one strict decode is the whole step.
- Deadline overshoot costs at most one unchecked step: one page, one paragraph element, or one decode.
- Caps bound the work independently of the clock: upload bytes, PDF pages, DOCX uncompressed bytes, output characters. Hold every cap even when the budget remains.
- Apply the output cap once, in the extraction service, after cleaning. Set `truncated` when the cap cuts the text. Set `truncated` from `RawLines.partial` otherwise. Set `truncated` nowhere else.

## Format-specific facts that constrain change

- A PDF page that throws during extraction marks the result partial and contributes no lines. A PDF with no text on any page raises `UnreadableDocumentError`. DOCX and TEXT strategies always return `partial=False`.
- `CleaningKnobs` affect PDF extraction only. The DOCX and TEXT strategy constructors accept no knobs. The shared `cleaning.normalize` pass accepts no knobs; the pass runs identically for every format.
- DOCX extraction reads only the body part. DOCX extraction streams paragraph elements and frees each element after use.
- Text extraction performs one strict UTF-8 decode. A decode failure after admission raises `UnreadableDocumentError`.

## Adding a format: decision checklist

1. Add the MIME value to `DocumentMime` in `app/processing/types.py`. The value must match the sniffed vocabulary every layer uses.
2. Add a validation strategy. Decide the claim signature, the decline condition, and the registry position. Place TEXT last if the new strategy can claim decodable bytes.
3. Add bounds for the format to `validation/constants.py`. Consume the bounds from `Settings` through `BuildValidationServiceInput`.
4. Add an extraction strategy honouring the `RawLines` contract. Decide the deadline check points from the format's step boundaries.
5. Register the extraction strategy in `build_default_extraction_service` under the new MIME. Admission without a registered strategy fails at runtime with `UnreadableDocumentError`.
6. Extend the load corpus generator for the format. The generator self-checks each generated file through the real pipeline. A format with no generated fixture has no load coverage.

[Back to the briefing](../SKILL.md)
