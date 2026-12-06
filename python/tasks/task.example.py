"""Idiomatisches Beispiel-Plugin (Parameter: name, optional verbose=1, Mehrfachwerte z. B. tag=a&tag=b)."""

from __future__ import annotations

from trp import TaskContext


def run(ctx: TaskContext) -> str:
    raw_name = ctx.arg("name")
    name = raw_name if raw_name is not None and raw_name.strip() else "Welt"

    if ctx.bool_arg("verbose"):
        ctx.logger.info("[example] RawURL: %s", ctx.raw_url)
        ctx.logger.info("[example] HostDirectory: %s", ctx.host_directory)
        for key in sorted(ctx.values):
            ctx.logger.info("[example] Values['%s'] = %r", key, ctx.values[key])

    return f"Hallo, {name}!"
