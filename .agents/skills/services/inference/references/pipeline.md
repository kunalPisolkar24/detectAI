# Pipeline: analysis decisions

Use this file for admission, chunking, scoring, shedding, engine-guard, and aggregation decisions. One document enters preparation once. One document holds one permit until its stream ends.

## Pipeline order

`DocumentAnalysis.stream` performs these steps in this order:

1. Resolve the model runtime. An unknown model raises `UnknownModelError` before any span annotation.
2. Annotate the live span with model id, revision, and provider. A shed request still carries its model.
3. Refuse when the service drains. Raise `OverloadedError`.
4. Refuse when the model semaphore is locked. Raise `OverloadedError`. Acquire the permit otherwise.
5. Prepare the document inside `track_document`.
6. Yield `AnalysisStarted` with total chars and total chunks.
7. Score batches. Yield `AnalysisProgress` after each batch.
8. Aggregate all regions. Yield `AnalysisFinished` last.

The unary `analyze` drains the same stream. The unary path closes the stream in a `finally` block. The permit returns only when the stream ends. A stream ending without a verdict raises `InferenceError`.

## Admission

`DocumentPreprocessor._admit` rejects in this order:

- A non-string submission raises `InvalidDocument`.
- A submission with no non-blank character raises `InvalidDocument`. Blank means whitespace plus control characters in `BLANK_CHARS`.
- A submission longer than `max_text_chars` raises `InvalidDocument`. The message names the length and the bound.

Admission never rewrites the text. Admission never truncates the text. An over-limit document dies in admission, before tokenization.

A tokenization with zero tokens raises `InvalidDocument` after admission.
## Tokenization and windowing

- The preprocessor tokenizes once per document. The tokenizer adapter calls the tokenizer with special tokens off, offsets on, and truncation off.
- The window is `min(chunk_token_limit, model_max_sequence_length)`, computed at construction.
- Construction refuses a window below 64 tokens. Construction refuses a tokenizer special-token count other than 2.
- Content tokens per chunk equal `window − special_token_count − chunk_token_overlap`. Construction refuses content below 1.
- A chunk is `[CLS]`, context tokens, scored tokens, `[SEP]`. The context prefix carries preceding tokens. The scored region excludes the context prefix.
- `char_start` and `char_end` come from the scored tokens only. Context tokens contribute no span.

## Cut points

- A token whose scored text ends in `.`, `!`, or `?` is a cut point.
- A token is a cut point when the next token starts at a newline character.
- The aligned cut is the last cut inside the window. The cut counts only when the cut lands in the upper half of the window: the scored span from chunk start reaches at least half of `content_tokens`.
- The next chunk starts after the cut. Chunks never overlap in scored tokens. Overlap exists only as unscored context.

## Scoring batches and executors

- Batches slice one prepared document by the model batch size. A batch never mixes documents.
- Preparation runs on the per-model preparation executor. Scoring runs on the per-model engine executor. Both calls leave the event loop.
- The service sets no `max_workers` bound on the preparation executor.
- The engine executor width is the `max_concurrent_batches` knob. `BuildRuntimeInput` names the field `max_inflight` and wiring passes `settings.max_concurrent_batches` into it. The field is not the `max_inflight_requests` knob.
- The per-model semaphore width equals the engine executor width. One admitted document occupies one permit for the whole stream.
- A locked semaphore sheds the request immediately. The service waits for no permit and queues no document.
- `record_engine_duration` runs in a `finally` block per batch. A scoring failure still records the duration. The record carries the model id.

## Engine guards

`OnnxEngine.score` refuses faults. The engine truncates nothing and attempts nothing on a refused call.

- An empty sequence list returns an empty result.
- A call wider than the model batch size raises `EngineError`.
- An empty sequence raises `EngineError`. A sequence past the model ceiling raises `EngineError`.
- Padding uses the pad token id and a zero attention mask. Width equals the longest sequence in the call.
- The session receives only `input_ids` and `attention_mask`.
- Output must have shape `(batch, 2)` with finite values. Any other shape raises `EngineError`.
- The AI probability is the softmax column at index 1. Column order is the artifact contract.

## Aggregation

- The document probability is the `scored_tokens`-weighted mean of region probabilities.
- `is_ai_generated` holds when the document probability is greater than or equal to the threshold. The comparison is inclusive.
- `human_probability` equals `1.0 − document probability`.
- One highlight span per scored region, in region order. Spans never merge.
- Aggregation refuses a region with a non-finite probability, a probability outside `[0, 1]`, zero scored tokens, or `char_end <= char_start`. Refusal raises `PostprocessingError`.
- Aggregation refuses an empty region list. The aggregator constructor refuses a non-numeric threshold and a threshold outside `[0, 1]`.

## Adding a model: decision checklist

1. Add the model key to `MODEL_KEYS` in `app/config/constants.py`, per-model fields to `Settings`, and the file set to `MODEL_FILE_NAMES` in `app/models/pulling/constants.py`. The file set must match the artifact build.
2. Decide the repo, the pinned revision, and the artifact directory per model in `Settings` defaults.
3. Confirm the sequence ceiling per model. The loader checks the ceiling against the artifact declaration.
4. Confirm tokenizer special-token count equals 2 for the artifact tokenizer. Construction refuses any other count at boot.

[Back to the briefing](../SKILL.md)
