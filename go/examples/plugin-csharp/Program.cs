using System.Text;
using System.Text.Encodings.Web;
using System.Text.Json;
using System.Text.Json.Serialization;

namespace Trp.GoPlugin.CSharpDemo;

/// <summary>
/// Sprachoffenes Subprocess-Plugin für den Go-TRP-Host (geschrieben in C# / .NET 10).
/// Zeigt den kompletten Vertrag ohne externe Abhängigkeiten:
///   1. "--trp-describe" -> Metadaten als JSON auf stdout (für "trp.exe info")
///   2. Request-JSON     -> von stdin lesen
///   3. Live-Logs        -> zeilenweise auf stderr schreiben
///   4. Result-JSON      -> auf stdout ausgeben + passenden Exit-Code liefern
/// </summary>
internal static class Program
{
    private const string TaskName = "csharp_demo";
    private const string TaskDescription =
        "Sprachoffenes C#-Plugin (.NET 10) für den Go-Host (Parameter: name, optional verbose=1, fail=1, tag=...).";

    private static readonly JsonSerializerOptions JsonOptions = new()
    {
        PropertyNameCaseInsensitive = true,
        Encoder = JavaScriptEncoder.UnsafeRelaxedJsonEscaping,
        DefaultIgnoreCondition = JsonIgnoreCondition.WhenWritingNull
    };

    public static int Main(string[] args)
    {
        // Wichtig unter Windows: UTF-8 OHNE BOM verwenden, damit Go beim JSON-Parsing
        // keine "\xEF\xBB\xBF"-Bytes vor der öffnenden geschweiften Klammer sieht.
        var utf8NoBom = new UTF8Encoding(encoderShouldEmitUTF8Identifier: false);
        Console.InputEncoding = utf8NoBom;
        Console.OutputEncoding = utf8NoBom;

        // ------------------------------------------------------------------
        // Schritt 1: Discovery-Aufruf ("trp.exe info") über "--trp-describe"
        // ------------------------------------------------------------------
        if (args.Length > 0 && args[0] == "--trp-describe")
        {
            WriteJson(new DescribeResponse(TaskName, TaskDescription));
            return 0;
        }

        // ------------------------------------------------------------------
        // Schritt 2: Aufruf-Kontext als JSON von stdin einlesen
        // ------------------------------------------------------------------
        TrpRequest? request;
        try
        {
            string rawInput = Console.In.ReadToEnd();
            request = JsonSerializer.Deserialize<TrpRequest>(rawInput, JsonOptions);
            if (request is null)
            {
                return Fail(1, "Leerer Request auf stdin.");
            }
        }
        catch (Exception ex)
        {
            return Fail(1, $"Ungültiges Request-JSON auf stdin: {ex.Message}");
        }

        // ------------------------------------------------------------------
        // Schritt 3: Live-Logs nach stderr schreiben (vom Go-Host direkt gestreamt)
        // ------------------------------------------------------------------
        if (HasBoolFlag(request.Values, "verbose"))
        {
            Console.Error.WriteLine($"[csharp_demo] RawURL:        {request.RawUrl}");
            Console.Error.WriteLine($"[csharp_demo] HostDirectory: {request.HostDirectory}");
            Console.Error.WriteLine($"[csharp_demo] Runtime:       .NET {Environment.Version}");

            if (request.Values is not null)
            {
                foreach (string key in request.Values.Keys.OrderBy(k => k, StringComparer.OrdinalIgnoreCase))
                {
                    string joined = string.Join(", ", request.Values[key]);
                    Console.Error.WriteLine($"[csharp_demo] Values['{key}'] = [{joined}]");
                }
            }
        }

        // ------------------------------------------------------------------
        // Schritt 4: Fehlerfall (Exit-Code != 0) oder Erfolgs-JSON auf stdout
        // ------------------------------------------------------------------
        if (HasBoolFlag(request.Values, "fail"))
        {
            return Fail(2, "Simulierter Fehler aus dem C#-Plugin.");
        }

        string name = GetLastArg(request.Values, "name") ?? "Welt";
        if (string.IsNullOrWhiteSpace(name))
        {
            name = "Welt";
        }

        string netVer = $"{Environment.Version.Major}.{Environment.Version.Minor}.{Environment.Version.Build}";
        WriteJson(new TrpResult(0, $"Hallo {name} aus C# (.NET {netVer}), gestartet vom Go-Host!"));
        return 0;
    }

    private static int Fail(int status, string message)
    {
        int exitCode = status == 0 ? 1 : status;
        WriteJson(new TrpResult(exitCode, message));
        return exitCode;
    }

    private static void WriteJson<T>(T value)
    {
        Console.Out.WriteLine(JsonSerializer.Serialize(value, JsonOptions));
        Console.Out.Flush();
    }

    private static string? GetLastArg(IReadOnlyDictionary<string, string[]>? values, string key)
    {
        if (values is null)
        {
            return null;
        }

        foreach ((string k, string[] vals) in values)
        {
            if (k.Equals(key, StringComparison.OrdinalIgnoreCase) && vals.Length > 0)
            {
                return vals[^1];
            }
        }

        return null;
    }

    private static bool HasBoolFlag(IReadOnlyDictionary<string, string[]>? values, string key)
    {
        string? val = GetLastArg(values, key);
        if (val is null)
        {
            return false;
        }

        if (val.Length == 0)
        {
            return true;
        }

        return val.Equals("1", StringComparison.OrdinalIgnoreCase)
            || val.Equals("true", StringComparison.OrdinalIgnoreCase)
            || val.Equals("yes", StringComparison.OrdinalIgnoreCase);
    }

    private sealed record DescribeResponse(
        [property: JsonPropertyName("name")] string Name,
        [property: JsonPropertyName("description")] string Description);

    private sealed record TrpRequest(
        [property: JsonPropertyName("protocol")] string Protocol,
        [property: JsonPropertyName("taskName")] string TaskName,
        [property: JsonPropertyName("rawTaskPath")] string RawTaskPath,
        [property: JsonPropertyName("rawUrl")] string RawUrl,
        [property: JsonPropertyName("hostDirectory")] string HostDirectory,
        [property: JsonPropertyName("values")] Dictionary<string, string[]>? Values);

    private sealed record TrpResult(
        [property: JsonPropertyName("status")] int Status,
        [property: JsonPropertyName("message")] string? Message);
}
