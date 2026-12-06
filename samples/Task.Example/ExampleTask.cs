using Trp.Abstractions;

namespace Trp.Tasks.Example;

/// <summary>
/// Eigenständiges Beispiel-Plugin für den Task Runner Protocol (TRP) Host.
/// </summary>
[TrpTask("example", Description = "Beispiel-Task: gibt eine Begrüßung und alle URL-Parameter aus.")]
public sealed class ExampleTask : ITrpTask
{
    public string Description => "Beispiel-Task: gibt eine Begrüßung und alle URL-Parameter aus.";

    public Task<TaskResult> ExecuteAsync(TaskContext context, CancellationToken cancellationToken = default)
    {
        cancellationToken.ThrowIfCancellationRequested();

        string name = context.GetArg("name") ?? "Welt";
        bool verbose = context.GetBoolArg("verbose");

        context.Log($"Hallo, {name}!");
        context.Log($"Ausgeführter Task: {context.TaskName} (Protokoll: {context.Protocol}://)");

        if (verbose)
        {
            context.Log($"Host-Verzeichnis: {context.HostDirectory}");
            context.Log($"Aufgerufene URL:  {context.RawUrl}");
        }

        if (context.Arguments.Count > 0)
        {
            context.Log("Empfangene Parameter:");
            foreach (KeyValuePair<string, string> pair in context.Arguments.OrderBy(k => k.Key, StringComparer.OrdinalIgnoreCase))
            {
                context.Log($"  - {pair.Key} = {pair.Value}");
            }
        }

        if (context.GetBoolArg("fail"))
        {
            return Task.FromResult(TaskResult.Fail(1, "Beispiel-Fehler ausgelöst (?fail=1)."));
        }

        return Task.FromResult(TaskResult.Ok($"Task '{context.TaskName}' erfolgreich für '{name}' ausgeführt."));
    }
}
