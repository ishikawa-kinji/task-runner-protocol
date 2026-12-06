namespace Trp.Abstractions;

/// <summary>
/// Vertrag für dynamisch nachladbare TRP-Task-Plugins.
/// </summary>
public interface ITrpTask
{
    /// <summary>
    /// Optionale Kurzbeschreibung des Tasks für die Anzeige in <c>trp info</c>.
    /// </summary>
    string Description => string.Empty;

    /// <summary>
    /// Führt den Task asynchron mit dem übergebenen Aufrufkontext aus.
    /// </summary>
    Task<TaskResult> ExecuteAsync(TaskContext context, CancellationToken cancellationToken = default);
}
