"""URL-Parser und Sicherheitsvalidierung für ``trp://``-Aufrufe."""

from __future__ import annotations

import re
from collections.abc import Mapping
from dataclasses import dataclass
from types import MappingProxyType
from urllib.parse import unquote_to_bytes

DEFAULT_PROTOCOL = "trp"
VALID_TASK_NAME_RE = re.compile(r"^[A-Za-z0-9_]+(\.[A-Za-z0-9_]+)*$")
_HEX_DIGITS = frozenset("0123456789abcdefABCDEF")


@dataclass(frozen=True)
class TrpUrl:
    """Geparste und validierte ``trp://``-URL."""

    protocol: str
    raw_task_path: str
    task_name: str
    arguments: Mapping[str, str]
    raw_url: str


def is_valid_task_name(task_name: str | None) -> bool:
    """Prüft, ob ein normalisierter Task-Name der Syntax ``^[A-Za-z0-9_]+(\\.[A-Za-z0-9_]+)*$`` entspricht."""
    return bool(task_name) and bool(VALID_TASK_NAME_RE.fullmatch(task_name))


def normalize_task_name(raw_task_path: str) -> tuple[str | None, str | None]:
    """Normalisiert den Task-Pfad aus der URL (``/`` -> ``.``, ``-`` -> ``_``) und verhindert Path Traversal."""
    if not raw_task_path or not raw_task_path.strip():
        return None, "Kein Task-Name in der URL angegeben."

    if "\\" in raw_task_path or ".." in raw_task_path:
        return None, f"Ungültiger Task-Pfad '{raw_task_path}': Path Traversal ist nicht erlaubt."

    trimmed = raw_task_path.rstrip("/")
    if not trimmed:
        return None, "Kein Task-Name in der URL angegeben."

    normalized = trimmed.replace("/", ".").replace("-", "_")
    if not is_valid_task_name(normalized):
        return (
            None,
            f"Ungültiger Task-Name '{raw_task_path}' (normalisiert: '{normalized}'). "
            "Erlaubt sind Buchstaben, Ziffern, '_', '-' und '/'.",
        )

    return normalized, None


def url_decode_strict(encoded: str) -> tuple[str | None, str | None]:
    """Dekodiert ``+`` sowie ``%XX``-UTF-8-Sequenzen und lehnt fehlerhafte Escape-Folgen strikt ab."""
    i = 0
    length = len(encoded)
    while i < length:
        if encoded[i] == "%":
            if (
                i + 2 >= length
                or encoded[i + 1] not in _HEX_DIGITS
                or encoded[i + 2] not in _HEX_DIGITS
            ):
                return None, f"Ungültige Escape-Sequenz an Position {i}."
            i += 3
        else:
            i += 1

    try:
        plus_replaced = encoded.replace("+", " ")
        decoded = unquote_to_bytes(plus_replaced).decode("utf-8", errors="strict")
        return decoded, None
    except UnicodeDecodeError as exc:
        return None, str(exc)


def _parse_arguments(raw_query: str) -> tuple[Mapping[str, str] | None, str | None]:
    if not raw_query:
        return MappingProxyType({}), None

    arguments: dict[str, str] = {}
    canonical_keys: dict[str, str] = {}

    for pair in raw_query.split("&"):
        if not pair:
            continue

        eq_index = pair.find("=")
        raw_key = pair[:eq_index] if eq_index >= 0 else pair
        raw_value = pair[eq_index + 1 :] if eq_index >= 0 else ""

        key, err = url_decode_strict(raw_key)
        if key is None:
            return None, f"Ungültige URL-Kodierung im Parameterschlüssel '{raw_key}': {err}"

        if not key:
            continue

        value, err = url_decode_strict(raw_value)
        if value is None:
            return None, f"Ungültige URL-Kodierung im Parameter '{key}': {err}"

        stored_key = canonical_keys.setdefault(key.lower(), key)
        arguments[stored_key] = value

    return MappingProxyType(arguments), None


def parse_url(
    raw_url: str | None,
    expected_protocol: str = DEFAULT_PROTOCOL,
) -> tuple[TrpUrl | None, str | None]:
    """Parst eine ``trp://``-URL und liefert ``(TrpUrl, None)`` oder ``(None, Fehlermeldung)``."""
    if raw_url is None or not raw_url.strip():
        return None, "Keine URL angegeben."

    colon_index = raw_url.find(":")
    if colon_index <= 0:
        return None, f"Ungültige URL '{raw_url}': Protokoll-Trennzeichen ':' fehlt."

    scheme = raw_url[:colon_index]
    if scheme.lower() != expected_protocol.lower():
        return None, f"Nicht unterstütztes Protokoll '{scheme}' (erwartet: '{expected_protocol}')."

    remainder = raw_url[colon_index + 1 :]
    if remainder.startswith("//"):
        remainder = remainder[2:]

    query_index = remainder.find("?")
    raw_task_path = remainder[:query_index] if query_index >= 0 else remainder
    raw_query = remainder[query_index + 1 :] if query_index >= 0 else ""

    task_name, err = normalize_task_name(raw_task_path)
    if task_name is None:
        return None, err

    arguments, err = _parse_arguments(raw_query)
    if arguments is None:
        return None, err

    return (
        TrpUrl(
            protocol=scheme.lower(),
            raw_task_path=raw_task_path,
            task_name=task_name,
            arguments=arguments,
            raw_url=raw_url,
        ),
        None,
    )
