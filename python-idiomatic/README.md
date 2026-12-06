# Task Runner Protocol (TRP) — Idiomatische Python-Implementierung

Diese Variante setzt denselben Funktionsumfang wie [../python/](../python/README.md) bewusst nach Python-Konventionen (*EAFP*, Standardbibliothek-Integration, *„one obvious way“*) um.

## Was hier anders gelöst ist als im 1:1-Port (`python/`)

- **EAFP statt `TryParse`-Tupeln:** `parse_url`, `resolve_plugin_path` und `register_protocol` liefern direkt den Zielwert oder lösen `TrpError`-Exceptions (`InvalidUrlError`, `TaskNotFoundError`, `TaskExecutionError`, `RegistrationError`) aus — abgefangen an genau einer Stelle in `cli.py`.
- **Statische, nebenwirkungsfreie Discovery via `ast`:** `trp info` liest Modul-Docstring und prüft auf `def run(ctx)` per `ast.parse` + `ast.get_docstring`, ohne beim Auflisten fremden Plugin-Code auszuführen.
- **Ein klarer Plugin-Vertrag:** Jede `task.<name>.py` braucht lediglich einen optionalen Modul-Docstring und `def run(ctx: TaskContext) -> int | str | None:` (keine doppelten Klassen-/Dekorator-/Konstanten-Konventionen).
- **Injizierbare UI & echtes `logging`:** `ConsoleUI` und `MessageBoxUI` ersetzen die globale `static class NativeUi`; Tasks loggen über `ctx.logger` (`logging.Logger`) statt über einen `Action`-Callback.
- **`argparse` & `pyproject.toml`:** Standard-Argumentparser, PEP-621-Metadaten (`pyproject.toml`) und kleingeschriebene Mehrfach-Parameter (`ctx.args("tag")`).

## Bauen & Testen

```powershell
# zipapp bauen und alle Tests ausführen
.\build.ps1 -RunTests

# CLI testen
.\dist\trp.ps1 info
.\dist\trp.ps1 "trp://example?name=Steve&verbose&tag=py&tag=idiomatic"
```
