namespace Trp.Host.Plugins;

/// <summary>
/// Metadaten zu einer entdeckten Task-Plugin-DLL für die Anzeige in <c>trp info</c>.
/// </summary>
internal sealed record TaskDescriptor(
    string TaskName,
    string PluginPath,
    string? TypeName,
    string? Description,
    string? LoadError = null);
