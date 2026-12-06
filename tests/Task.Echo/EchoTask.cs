using Trp.Abstractions;

namespace Trp.Tasks.Echo;

/// <summary>
/// Minimales Test-Plugin für Unit- und End-to-End-Tests.
/// </summary>
[TrpTask("echo", Description = "Test-Plugin: gibt Argumente aus und liefert optional ?exit=<code> zurück.")]
public sealed class EchoTask : ITrpTask
{
    public string Description => "Test-Plugin: gibt Argumente aus und liefert optional ?exit=<code> zurück.";

    public Task<TaskResult> ExecuteAsync(TaskContext context, CancellationToken cancellationToken = default)
    {
        context.Log($"task={context.TaskName}");

        foreach (KeyValuePair<string, string> pair in context.Arguments.OrderBy(k => k.Key, StringComparer.OrdinalIgnoreCase))
        {
            context.Log($"arg:{pair.Key}={pair.Value}");
        }

        if (context.Arguments.ContainsKey("flag"))
        {
            context.Log($"flag:{context.GetBoolArg("flag")}");
        }

        int exitCode = 0;
        string? rawExit = context.GetArg("exit");
        if (!string.IsNullOrWhiteSpace(rawExit) && int.TryParse(rawExit, out int parsedExit))
        {
            exitCode = parsedExit;
        }

        string? message = exitCode == 0 ? null : $"Echo-Task beendet mit Exit-Code {exitCode}.";
        return Task.FromResult(new TaskResult(exitCode, message));
    }
}
