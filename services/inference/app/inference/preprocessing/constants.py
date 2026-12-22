"""Windowing bounds and admission characters, single-sourced."""

MIN_SEQUENCE_LENGTH = 64

# The chunk shape the models were trained on: [CLS] ... [SEP]. The chunk is
# built by hand so a context prefix can sit between the two, which means the
# tokenizer has to add exactly these two.
SPECIAL_TOKEN_COUNT = 2

# The characters that end a sentence: the span that ends on one is a cut point.
SENTENCE_END_CHARS = ".!?"

# Whitespace and control characters: a submission of nothing else carries no signal.
BLANK_CHARS = " " + "".join(chr(code) for code in range(0x20)) + "\x7f"
