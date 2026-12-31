import re
import unicodedata
from collections.abc import Collection, Iterable

_TONES = "\u0300\u0301\u0303\u0309\u0323"
_WORD = re.compile(r"[^\W_]+")
_TYPED_WORD = re.compile(r"\d+|[^\W\d_]+")
_CLAUSE_END = re.compile(r"(?:[^\w\s]|[\n\r])+")


def strip_accents(text: str) -> str:
    decomposed = unicodedata.normalize("NFKD", text)
    base = "".join(c for c in decomposed if not unicodedata.combining(c))
    return base.replace("đ", "d").replace("Đ", "D").lower().strip()


def _tone_last(word: str) -> str:
    decomposed = unicodedata.normalize("NFD", word)
    letters = "".join(c for c in decomposed if c not in _TONES)
    return letters + "".join(c for c in decomposed if c in _TONES)


def _words(text: str) -> str:
    composed = unicodedata.normalize("NFC", text).lower()
    return " ".join(_WORD.findall(composed))


def _has_accents(text: str) -> bool:
    return any(unicodedata.combining(c) for c in unicodedata.normalize("NFD", text))


def _typed_words(text: str) -> list[str]:
    composed = unicodedata.normalize("NFC", text).lower()
    return _TYPED_WORD.findall(composed)


def clauses(text: str) -> list[str]:
    return _CLAUSE_END.split(unicodedata.normalize("NFC", text))


def _typed_as(typed: str, wanted: str) -> bool:
    if strip_accents(typed) == typed:
        return typed == strip_accents(wanted)
    return _tone_last(typed) == _tone_last(wanted)


def _starts_with(words: list[str], wanted: list[str]) -> bool:
    return len(words) >= len(wanted) and all(map(_typed_as, words, wanted))


def without_typed_phrases(text: str, phrases: Iterable[str]) -> str:
    words = _typed_words(text)
    for phrase in phrases:
        wanted = _typed_words(phrase)
        i = 0
        while i < len(words):
            if _starts_with(words[i:], wanted):
                del words[i : i + len(wanted)]
            else:
                i += 1
    return " ".join(words)


def has_typed_phrase(text: str, phrases: Iterable[str]) -> bool:
    words = _typed_words(text)
    return any(
        _starts_with(words[i:], _typed_words(phrase))
        for phrase in phrases
        for i in range(len(words))
    )


def has_phrase(
    text: str, phrases: Iterable[str], *, accented_only: Collection[str] = ()
) -> bool:
    words = _words(text)
    if _has_accents(words):
        typed = f" {' '.join(map(_tone_last, words.split()))} "
        return any(
            f" {' '.join(map(_tone_last, _words(p).split()))} " in typed
            for p in phrases
        )
    typed = f" {strip_accents(words)} "
    return any(
        f" {strip_accents(_words(p))} " in typed
        for p in phrases
        if p not in accented_only
    )
