namespace Trp.Host.Protocol;

/// <summary>
/// Repräsentiert eine geparste TRP-Protokoll-URL.
/// </summary>
internal sealed record TrpUrl(
    string Protocol,
    string RawTaskPath,
    string TaskName,
    IReadOnlyDictionary<string, string> Arguments,
    string RawUrl);
