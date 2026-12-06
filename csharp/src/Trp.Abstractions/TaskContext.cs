namespace Trp.Abstractions;

/// <summary>
/// Kontextinformationen und URL-Parameter für einen ausgeführten Task.
/// </summary>
public sealed record TaskContext(
    string Protocol,
    string TaskName,
    string RawTaskPath,
    string RawUrl,
    IReadOnlyDictionary<string, string> Arguments,
    string HostDirectory,
    Action<string> Log)
{
    /// <summary>
    /// Liefert den Wert eines URL-Parameters oder <see langword="null"/>, falls nicht vorhanden.
    /// </summary>
    public string? GetArg(string key)
    {
        ArgumentException.ThrowIfNullOrWhiteSpace(key);
        return Arguments.TryGetValue(key, out string? value) ? value : null;
    }

    /// <summary>
    /// Wertet ein Flag oder boolesches Argument aus (<c>""</c>, <c>"1"</c>, <c>"true"</c>, <c>"yes"</c>).
    /// </summary>
    public bool GetBoolArg(string key)
    {
        ArgumentException.ThrowIfNullOrWhiteSpace(key);
        if (!Arguments.TryGetValue(key, out string? value))
        {
            return false;
        }

        if (value.Length == 0)
        {
            return true;
        }

        return value.Equals("1", StringComparison.OrdinalIgnoreCase)
            || value.Equals("true", StringComparison.OrdinalIgnoreCase)
            || value.Equals("yes", StringComparison.OrdinalIgnoreCase);
    }
}
