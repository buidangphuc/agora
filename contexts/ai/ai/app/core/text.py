import re
import unicodedata
from collections.abc import Collection, Iterable

_TONES = "\u0300\u0301\u0303\u0309\u0323"
_WORD = re.compile(r"[^\W_]+")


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


def has_phrase(
    text: str, phrases: Iterable[str], *, accented_only: Collection[str] = ()
) -> bool:
    """Whole words only; accents count unless the text was typed without them."""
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
