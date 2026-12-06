"""URL-Parser nach EAFP-Prinzip: gibt direkt ``TrpUrl`` zurück oder wirft ``InvalidUrlError``."""

from __future__ import annotations

import re
from collections import defaultdict
from collections.abc import Mapping
from dataclasses import dataclass
from types import MappingProxyType
from urllib.parse import unquote_to_bytes

from trp.errors import InvalidUrlError

DEFAULT_PROTOCOL = "trp"
VALID_TASK_NAME_RE = re.compile(r"^[A-Za-z0-9_]+(\.[A-Za-z0-9_]+)*$")
_HEX_DIGITS = frozenset("0123456789abcdefABCDEF")


@dataclass(frozen=True, slots=True)
class TrpUrl:
    """Geparste und validierte ``trp://``-URL mit normalisierten Kleinschreib-Parametern."""

    protocol: str
    raw_task_path: str
    task_name: str
    values: Mapping[str, tuple[str, ...]]
    raw_url: str


def is_valid_task_name(task_name: str | None) -> bool:
    """Prüft die Syntax eines normalisierten Task-Namens."""
    return bool(task_name) and bool(VALID_TASK_NAME_RE.fullmatch(task_name))


def normalize_task_name(raw_task_path: str) -> str:
    """Normalisiert ``/`` -> ``.`` und ``-`` -> ``_`` und verhindert Path Traversal."""
    if not raw_task_path or not raw_task_path.strip():
        raise InvalidUrlError("Kein Task-Name in der URL angegeben.")

    if "\\" in raw_task_path or ".." in raw_task_path:
        raise InvalidUrlError(f"Ungültiger Task-Pfad '{raw_task_path}': Path Traversal ist nicht erlaubt.")

    trimmed = raw_task_path.rstrip("/")
    if not trimmed:
        raise InvalidUrlError("Kein Task-Name in der URL angegeben.")

    normalized = trimmed.replace("/", ".").replace("-", "_")
    if not is_valid_task_name(normalized):
        raise InvalidUrlError(
            f"Ungültiger Task-Name '{raw_task_path}' (normalisiert: '{normalized}'). "
            "Erlaubt sind Buchstaben, Ziffern, '_', '-' und '/'."
        )

    return normalized


def decode_strict(encoded: str) -> str:
    """Dekodiert ``+`` sowie ``%XX``-UTF-8-Sequenzen strikt oder wirft ``InvalidUrlError``."""
    i = 0
    length = len(encoded)
    while i < length:
        if encoded[i] == "%":
            if (
                i + 2 >= length
                or encoded[i + 1] not in _HEX_DIGITS
                or encoded[i + 2] not in _HEX_DIGITS
            ):
                raise InvalidUrlError(f"Ungültige Escape-Sequenz an Position {i} in '{encoded}'.")
            i += 3
        else:
            i += 1

    try:
        return unquote_to_bytes(encoded.replace("+", " ")).decode("utf-8", errors="strict")
    except UnicodeDecodeError as exc:
        raise InvalidUrlError(f"Ungültige UTF-8-Bytefolge in '{encoded}': {exc}") from exc


def _parse_query_values(raw_query: str) -> Mapping[str, tuple[str, ...]]:
    if not raw_query:
        return MappingProxyType({})

    buckets: dict[str, list[str]] = defaultdict(list)
    for pair in raw_query.split("&"):
        if not pair:
            continue

        raw_key, sep, raw_value = pair.partition("=")
        key = decode_strict(raw_key)
        if not key:
            continue

        value = decode_strict(raw_value) if sep else ""
        buckets[key.lower()].append(value)

    return MappingProxyType({k: tuple(v) for k, v in buckets.items()})


def parse_url(raw_url: str | None, expected_protocol: str = DEFAULT_PROTOCOL) -> TrpUrl:
    """Parst eine ``trp://``-URL und wirft bei Fehlern ``InvalidUrlError``."""
    if raw_url is None or not raw_url.strip():
        raise InvalidUrlError("Keine URL angegeben.")

    scheme, sep, remainder = raw_url.partition(":")
    if not sep or not scheme:
        raise InvalidUrlError(f"Ungültige URL '{raw_url}': Protokoll-Trennzeichen ':' fehlt.")

    if scheme.lower() != expected_protocol.lower():
        raise InvalidUrlError(f"Nicht unterstütztes Protokoll '{scheme}' (erwartet: '{expected_protocol}').")

    if remainder.startswith("//"):
        remainder = remainder[2:]

    raw_task_path, _, raw_query = remainder.partition("?")
    task_name = normalize_task_name(raw_task_path)
    values = _parse_query_values(raw_query)

    return TrpUrl(
        protocol=scheme.lower(),
        raw_task_path=raw_task_path,
        task_name=task_name,
        values=values,
        raw_url=raw_url,
    )
