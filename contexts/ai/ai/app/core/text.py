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


def _keys(words: str, accented: bool) -> list[str]:
    if accented:
        return [_tone_last(w) for w in words.split()]
    return strip_accents(words).split()


def without_phrases(text: str, phrases: Iterable[str]) -> str:
    words = _words(text)
    accented = _has_accents(words)
    kept = words.split()
    keys = _keys(words, accented)
    for phrase in phrases:
        target = _keys(_words(phrase), accented)
        i = 0
        while i <= len(keys) - len(target):
            if keys[i : i + len(target)] == target:
                del keys[i : i + len(target)]
                del kept[i : i + len(target)]
            else:
                i += 1
    return " ".join(kept)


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
