"""Beispiel-Plugin im Klassen-Stil für die Python-TRP-Edition."""

from __future__ import annotations

from trp.contracts import TaskContext, TaskResult, trp_task


@trp_task(
    "example",
    description="Beispiel-Plugin als Python-Klasse (Parameter: name, optional verbose=1).",
)
class ExampleTask:
    """Demonstriert ein klassenbasiertes TRP-Plugin mit Parameter- und Log-Auswertung."""

    description: str = "Beispiel-Plugin als Python-Klasse (Parameter: name, optional verbose=1)."

    def execute(self, context: TaskContext) -> TaskResult:
        raw_name = context.get_arg("name")
        name = raw_name if raw_name is not None and raw_name.strip() else "Welt"
        verbose = context.get_bool_arg("verbose")

        if verbose:
            context.log(f"[example] RawUrl: {context.raw_url}")
            context.log(f"[example] HostDirectory: {context.host_directory}")
            for key in sorted(context.arguments):
                context.log(f"[example] Arg '{key}' = '{context.arguments[key]}'")

        return TaskResult.ok(f"Hallo, {name}!")
