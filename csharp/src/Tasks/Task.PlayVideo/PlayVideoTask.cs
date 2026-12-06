using System.Diagnostics;
using System.Text.Json;
using Microsoft.Win32;
using Trp.Abstractions;

namespace Trp.Tasks.PlayVideo;

/// <summary>
/// Portierung von <c>task.play_video.lua</c>: startet VLC über Registry-Erkennung mit direktem Pfad oder Metadaten-Lookup.
/// </summary>
[TrpTask("play_video", Description = "Spielt ein Video in VLC ab (Parameter: filepath oder type+id, optional fullscreen=1).")]
public sealed class PlayVideoTask : ITrpTask
{
    private const string DefaultMovieMetaPath = @"E:\Videos\Filme\_meta.json";

    public string Description =>
        "Spielt ein Video in VLC ab (Parameter: filepath oder type+id, optional fullscreen=1).";

    public async Task<TaskResult> ExecuteAsync(TaskContext context, CancellationToken cancellationToken = default)
    {
        string? vlcPath = FindVlcExecutable();
        if (vlcPath is null)
        {
            return TaskResult.Fail(
                1,
                @"VLC wurde nicht gefunden (geprüft: HKLM\SOFTWARE\VideoLAN\VLC sowie Standard-Installationspfade).");
        }

        (string? mediaPath, string? resolveError) = ResolveMediaPath(context);
        if (mediaPath is null)
        {
            return TaskResult.Fail(1, resolveError ?? "Keine gültige Videodatei angegeben.");
        }

        bool fullscreen = context.GetBoolArg("fullscreen");

        var startInfo = new ProcessStartInfo
        {
            FileName = vlcPath,
            UseShellExecute = false
        };
        startInfo.ArgumentList.Add(mediaPath);
        if (fullscreen)
        {
            startInfo.ArgumentList.Add("--fullscreen");
        }

        context.Log($"Starte VLC: \"{vlcPath}\" \"{mediaPath}\"{(fullscreen ? " --fullscreen" : string.Empty)}");

        using Process? process = Process.Start(startInfo);
        if (process is null)
        {
            return TaskResult.Fail(1, "VLC-Prozess konnte nicht gestartet werden.");
        }

        await process.WaitForExitAsync(cancellationToken).ConfigureAwait(false);
        return new TaskResult(process.ExitCode);
    }

    private static string? FindVlcExecutable()
    {
        foreach (RegistryView view in new[] { RegistryView.Registry64, RegistryView.Registry32 })
        {
            try
            {
                using RegistryKey baseKey = RegistryKey.OpenBaseKey(RegistryHive.LocalMachine, view);
                using RegistryKey? vlcKey = baseKey.OpenSubKey(@"SOFTWARE\VideoLAN\VLC", writable: false);
                if (vlcKey is null)
                {
                    continue;
                }

                if (vlcKey.GetValue(string.Empty) is string defaultValue && !string.IsNullOrWhiteSpace(defaultValue))
                {
                    if (File.Exists(defaultValue))
                    {
                        return defaultValue;
                    }

                    string candidate = Path.Combine(defaultValue, "vlc.exe");
                    if (File.Exists(candidate))
                    {
                        return candidate;
                    }
                }

                if (vlcKey.GetValue("InstallDir") is string installDir && !string.IsNullOrWhiteSpace(installDir))
                {
                    string candidate = Path.Combine(installDir, "vlc.exe");
                    if (File.Exists(candidate))
                    {
                        return candidate;
                    }
                }
            }
            catch
            {
                // Registry-Zugriff auf nicht verfügbare View ignorieren.
            }
        }

        string[] fallbackPaths =
        [
            Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.ProgramFiles), "VideoLAN", "VLC", "vlc.exe"),
            Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.ProgramFilesX86), "VideoLAN", "VLC", "vlc.exe")
        ];

        return fallbackPaths.FirstOrDefault(File.Exists);
    }

    private static (string? MediaPath, string? Error) ResolveMediaPath(TaskContext context)
    {
        string? directFilePath = context.GetArg("filepath");
        if (!string.IsNullOrWhiteSpace(directFilePath))
        {
            return (directFilePath, null);
        }

        string? mediaType = context.GetArg("type");
        string? mediaId = context.GetArg("id");
        if (string.IsNullOrWhiteSpace(mediaType) || string.IsNullOrWhiteSpace(mediaId))
        {
            return (null, "Bitte entweder 'filepath' oder beide Parameter 'type' und 'id' angeben.");
        }

        string? metaPath = context.GetArg("meta");
        if (string.IsNullOrWhiteSpace(metaPath))
        {
            if (mediaType.Equals("movie", StringComparison.OrdinalIgnoreCase))
            {
                metaPath = DefaultMovieMetaPath;
            }
            else
            {
                return (null, $"Unbekannter Medientyp '{mediaType}' ohne 'meta'-Pfad.");
            }
        }

        if (!File.Exists(metaPath))
        {
            return (null, $"Metadaten-Datei nicht gefunden: {metaPath}");
        }

        try
        {
            using FileStream stream = File.OpenRead(metaPath);
            using JsonDocument doc = JsonDocument.Parse(stream);

            if (doc.RootElement.ValueKind != JsonValueKind.Object)
            {
                return (null, $"Ungültiges JSON-Format in '{metaPath}' (erwartet Objekt).");
            }

            if (!doc.RootElement.TryGetProperty(mediaId, out JsonElement entry))
            {
                return (null, $"Media-ID '{mediaId}' nicht in '{metaPath}' gefunden.");
            }

            if (entry.TryGetProperty("file", out JsonElement fileProp) && fileProp.ValueKind == JsonValueKind.String)
            {
                string? file = fileProp.GetString();
                if (!string.IsNullOrWhiteSpace(file))
                {
                    return (file, null);
                }
            }

            return (null, $"Eintrag '{mediaId}' in '{metaPath}' enthält kein gültiges 'file'-Feld.");
        }
        catch (Exception ex)
        {
            return (null, $"Fehler beim Lesen von '{metaPath}': {ex.Message}");
        }
    }
}
