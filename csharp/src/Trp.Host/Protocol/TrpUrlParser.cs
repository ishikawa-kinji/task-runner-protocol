using System.Diagnostics.CodeAnalysis;
using System.Text.RegularExpressions;

namespace Trp.Host.Protocol;

/// <summary>
/// Parst <c>trp://</c>-URLs inklusive Task-Normalisierung, URL-Dekodierung und Path-Traversal-Validierung.
/// </summary>
internal static partial class TrpUrlParser
{
    public const string DefaultProtocol = "trp";

    [GeneratedRegex(@"^[A-Za-z0-9_]+(\.[A-Za-z0-9_]+)*$", RegexOptions.CultureInvariant)]
    private static partial Regex ValidTaskNameRegex();

    public static bool IsValidTaskName(string? taskName) =>
        !string.IsNullOrEmpty(taskName) && ValidTaskNameRegex().IsMatch(taskName);

    public static bool TryParse(
        string? rawUrl,
        [NotNullWhen(true)] out TrpUrl? result,
        [NotNullWhen(false)] out string? error,
        string expectedProtocol = DefaultProtocol)
    {
        result = null;

        if (string.IsNullOrWhiteSpace(rawUrl))
        {
            error = "Keine URL angegeben.";
            return false;
        }

        int colonIndex = rawUrl.IndexOf(':');
        if (colonIndex <= 0)
        {
            error = $"Ungültige URL '{rawUrl}': Protokoll-Trennzeichen ':' fehlt.";
            return false;
        }

        string scheme = rawUrl[..colonIndex];
        if (!scheme.Equals(expectedProtocol, StringComparison.OrdinalIgnoreCase))
        {
            error = $"Nicht unterstütztes Protokoll '{scheme}' (erwartet: '{expectedProtocol}').";
            return false;
        }

        string remainder = rawUrl[(colonIndex + 1)..];
        if (remainder.StartsWith("//", StringComparison.Ordinal))
        {
            remainder = remainder[2..];
        }

        int queryIndex = remainder.IndexOf('?');
        string rawTaskPath = queryIndex >= 0 ? remainder[..queryIndex] : remainder;
        string rawQuery = queryIndex >= 0 ? remainder[(queryIndex + 1)..] : string.Empty;

        if (!TryNormalizeTaskName(rawTaskPath, out string taskName, out error))
        {
            return false;
        }

        if (!TryParseArguments(rawQuery, out Dictionary<string, string> arguments, out error))
        {
            return false;
        }

        result = new TrpUrl(
            Protocol: scheme.ToLowerInvariant(),
            RawTaskPath: rawTaskPath,
            TaskName: taskName,
            Arguments: arguments,
            RawUrl: rawUrl);
        return true;
    }

    public static bool TryNormalizeTaskName(
        string rawTaskPath,
        out string taskName,
        [NotNullWhen(false)] out string? error)
    {
        taskName = string.Empty;

        if (string.IsNullOrWhiteSpace(rawTaskPath))
        {
            error = "Kein Task-Name in der URL angegeben.";
            return false;
        }

        if (rawTaskPath.Contains('\\') || rawTaskPath.Contains("..", StringComparison.Ordinal))
        {
            error = $"Ungültiger Task-Pfad '{rawTaskPath}': Path Traversal ist nicht erlaubt.";
            return false;
        }

        string trimmed = rawTaskPath.TrimEnd('/');
        if (string.IsNullOrEmpty(trimmed))
        {
            error = "Kein Task-Name in der URL angegeben.";
            return false;
        }

        string normalized = trimmed.Replace('/', '.').Replace('-', '_');
        if (!IsValidTaskName(normalized))
        {
            error = $"Ungültiger Task-Name '{rawTaskPath}' (normalisiert: '{normalized}'). Erlaubt sind Buchstaben, Ziffern, '_', '-' und '/'.";
            return false;
        }

        taskName = normalized;
        error = null;
        return true;
    }

    private static bool TryParseArguments(
        string rawQuery,
        out Dictionary<string, string> arguments,
        [NotNullWhen(false)] out string? error)
    {
        arguments = new Dictionary<string, string>(StringComparer.OrdinalIgnoreCase);

        if (string.IsNullOrEmpty(rawQuery))
        {
            error = null;
            return true;
        }

        string[] pairs = rawQuery.Split('&', StringSplitOptions.RemoveEmptyEntries);
        foreach (string pair in pairs)
        {
            int eqIndex = pair.IndexOf('=');
            string rawKey = eqIndex >= 0 ? pair[..eqIndex] : pair;
            string rawValue = eqIndex >= 0 ? pair[(eqIndex + 1)..] : string.Empty;

            if (!TryUrlDecode(rawKey, out string key, out error))
            {
                error = $"Ungültige URL-Kodierung im Parameterschlüssel '{rawKey}': {error}";
                return false;
            }

            if (string.IsNullOrEmpty(key))
            {
                continue;
            }

            if (!TryUrlDecode(rawValue, out string value, out error))
            {
                error = $"Ungültige URL-Kodierung im Parameter '{key}': {error}";
                return false;
            }

            arguments[key] = value;
        }

        error = null;
        return true;
    }

    internal static bool TryUrlDecode(
        string encoded,
        out string decoded,
        [NotNullWhen(false)] out string? error)
    {
        decoded = string.Empty;

        for (int i = 0; i < encoded.Length; i++)
        {
            if (encoded[i] == '%')
            {
                if (i + 2 >= encoded.Length ||
                    !Uri.IsHexDigit(encoded[i + 1]) ||
                    !Uri.IsHexDigit(encoded[i + 2]))
                {
                    error = $"Ungültige Escape-Sequenz an Position {i}.";
                    return false;
                }

                i += 2;
            }
        }

        try
        {
            string plusReplaced = encoded.Replace('+', ' ');
            decoded = Uri.UnescapeDataString(plusReplaced);
            error = null;
            return true;
        }
        catch (UriFormatException ex)
        {
            error = ex.Message;
            return false;
        }
    }
}
