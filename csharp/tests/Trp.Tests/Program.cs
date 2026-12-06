using System.Diagnostics;
using System.Text;
using Trp.Abstractions;
using Trp.Host.Platform;
using Trp.Host.Plugins;
using Trp.Host.Protocol;
using Trp.Host.Registration;

namespace Trp.Tests;

internal static class Program
{
    private static int _passed;
    private static int _failed;

    public static async Task<int> Main(string[] args)
    {
        Console.OutputEncoding = Encoding.UTF8;
        string? exePath = ParseExeArg(args);

        Console.WriteLine("=== TRP Test Suite ===");

        RunUrlParserTests();
        RunNativeUiTests();
        RunRegistrarTests();
        await RunTaskLoaderTestsAsync().ConfigureAwait(false);

        if (!string.IsNullOrWhiteSpace(exePath))
        {
            await RunEndToEndTestsAsync(exePath).ConfigureAwait(false);
        }
        else
        {
            Console.WriteLine("[INFO] Kein --exe <pfad> angegeben; End-to-End-Single-File-Tests übersprungen.");
        }

        Console.WriteLine();
        Console.WriteLine($"Ergebnis: {_passed} bestanden, {_failed} fehlgeschlagen.");
        return _failed == 0 ? 0 : 1;
    }

    private static string? ParseExeArg(string[] args)
    {
        for (int i = 0; i < args.Length - 1; i++)
        {
            if (args[i].Equals("--exe", StringComparison.OrdinalIgnoreCase))
            {
                return Path.GetFullPath(args[i + 1]);
            }
        }

        return null;
    }

    private static void RunUrlParserTests()
    {
        Test("URL: test.html Play-Video Beispiel", () =>
        {
            const string raw = "trp://play-video?filepath=E%3A%5CVideos%5CFilme%5COne%20Piece%20-%20RED.mkv&fullscreen=1";
            AssertTrue(TrpUrlParser.TryParse(raw, out TrpUrl? url, out string? error), error);
            AssertEqual("trp", url!.Protocol);
            AssertEqual("play_video", url.TaskName);
            AssertEqual(@"E:\Videos\Filme\One Piece - RED.mkv", url.Arguments["filepath"]);
            AssertEqual("1", url.Arguments["fullscreen"]);
        });

        Test("URL: Trailing Slash und verschachtelter Pfad", () =>
        {
            AssertTrue(TrpUrlParser.TryParse("trp://media/play-video/?id=5", out TrpUrl? url, out string? error), error);
            AssertEqual("media.play_video", url!.TaskName);
            AssertEqual("5", url.Arguments["id"]);
        });

        Test("URL: Fehlende Query-Parameter", () =>
        {
            AssertTrue(TrpUrlParser.TryParse("trp://echo", out TrpUrl? url, out string? error), error);
            AssertEqual("echo", url!.TaskName);
            AssertEqual(0, url.Arguments.Count);
        });

        Test("URL: Doppelpunkte und '=' im Parameterwert", () =>
        {
            const string raw = @"trp://echo?path=C:\Tools\app.exe&token=abc==&empty=&flag";
            AssertTrue(TrpUrlParser.TryParse(raw, out TrpUrl? url, out string? error), error);
            AssertEqual(@"C:\Tools\app.exe", url!.Arguments["path"]);
            AssertEqual("abc==", url.Arguments["token"]);
            AssertEqual(string.Empty, url.Arguments["empty"]);
            AssertEqual(string.Empty, url.Arguments["flag"]);
        });

        Test("URL: UTF-8 Percent-Encoding und '+' als Leerzeichen", () =>
        {
            const string raw = "TRP://Echo?msg=Gr%C3%BC%C3%9Fe+aus+K%C3%B6ln%21";
            AssertTrue(TrpUrlParser.TryParse(raw, out TrpUrl? url, out string? error), error);
            AssertEqual("trp", url!.Protocol);
            AssertEqual("Echo", url.TaskName);
            AssertEqual("Grüße aus Köln!", url.Arguments["msg"]);
        });

        Test("URL: Ungültige Eingaben werden abgewiesen", () =>
        {
            string[] invalidInputs =
            [
                "",
                "   ",
                "echo",
                "http://echo",
                "trp://",
                "trp:///",
                "trp://?a=1",
                @"trp://..\..\evil",
                "trp://a/../b",
                "trp://..",
                "trp://foo..bar",
                @"trp://a\b",
                "trp://echo?x=%ZZ",
                "trp://echo?x=%2"
            ];

            foreach (string invalid in invalidInputs)
            {
                bool ok = TrpUrlParser.TryParse(invalid, out _, out _);
                AssertFalse(ok, $"Erwartete Ablehnung für '{invalid}'.");
            }
        });
    }

    private static void RunNativeUiTests()
    {
        Test("NativeUi: Ungültige Std-Handles und FILE_TYPE_UNKNOWN werden abgelehnt", () =>
        {
            AssertFalse(NativeUi.IsValidFileType(0), "FILE_TYPE_UNKNOWN (0) darf nicht gültig sein.");
            AssertFalse(NativeUi.IsValidFileType(0x8000), "High-Bit allein ohne gültigen FileType darf nicht gültig sein.");
            AssertFalse(NativeUi.IsValidStdHandle(nint.Zero, 0x0002), "Handle 0 darf nicht gültig sein.");
            AssertFalse(NativeUi.IsValidStdHandle(new nint(-1), 0x0002), "INVALID_HANDLE_VALUE (-1) darf nicht gültig sein.");
            AssertFalse(NativeUi.IsValidStdHandle(new nint(12), 0), "Handle mit FILE_TYPE_UNKNOWN darf nicht gültig sein.");
        });

        Test("NativeUi: Gültige Disk-, Char- und Pipe-Handles werden erkannt", () =>
        {
            nint validHandle = new(12);
            AssertTrue(NativeUi.IsValidStdHandle(validHandle, 0x0001), "FILE_TYPE_DISK (1) sollte gültig sein.");
            AssertTrue(NativeUi.IsValidStdHandle(validHandle, 0x0002), "FILE_TYPE_CHAR (2) sollte gültig sein.");
            AssertTrue(NativeUi.IsValidStdHandle(validHandle, 0x0003), "FILE_TYPE_PIPE (3) sollte gültig sein.");
            AssertTrue(NativeUi.IsValidStdHandle(validHandle, 0x8002), "Remote FILE_TYPE_CHAR (0x8002) sollte gültig sein.");
        });
    }

    private static void RunRegistrarTests()
    {
        Test("Registrar: FormatExecutionCommand mit Einzel-Backslashes", () =>
        {
            string cmd = ProtocolRegistrar.FormatExecutionCommand(@"D:\Tools\trp.exe");
            AssertEqual("\"D:\\Tools\\trp.exe\" \"%1\"", cmd);
        });

        Test("Registrar: Read-only GetStatus ohne Exception", () =>
        {
            RegistrationStatus status = ProtocolRegistrar.GetStatus();
            AssertTrue(status is not null, "Status darf nicht null sein.");
        });
    }

    private static async Task RunTaskLoaderTestsAsync()
    {
        string echoDll = FindEchoPluginDll();

        await TestAsync("TaskLoader: Laden aus Root-, tasks/- und tasks/<name>/-Ordner", async () =>
        {
            string[] relativeTargets =
            [
                "task.echo.dll",
                Path.Combine("tasks", "task.echo.dll"),
                Path.Combine("tasks", "echo", "task.echo.dll")
            ];

            foreach (string rel in relativeTargets)
            {
                string tempDir = CreateTempDir();
                try
                {
                    string targetPath = Path.Combine(tempDir, rel);
                    Directory.CreateDirectory(Path.GetDirectoryName(targetPath)!);
                    File.Copy(echoDll, targetPath);

                    string? resolved = TaskLoader.ResolvePluginPath(tempDir, "echo");
                    AssertEqual(Path.GetFullPath(targetPath), resolved);

                    IReadOnlyList<TaskDescriptor> discovered = TaskLoader.DiscoverTasks(tempDir);
                    AssertEqual(1, discovered.Count);
                    AssertEqual("echo", discovered[0].TaskName);
                    AssertTrue(discovered[0].LoadError is null, discovered[0].LoadError);
                    AssertTrue(!string.IsNullOrWhiteSpace(discovered[0].Description), "Beschreibung fehlt.");

                    AssertTrue(TrpUrlParser.TryParse("trp://echo?name=Welt&flag", out TrpUrl? url, out string? err), err);
                    var logs = new List<string>();
                    TaskResult result = await TaskLoader.ExecuteTaskAsync(url!, tempDir, logs.Add).ConfigureAwait(false);
                    AssertEqual(0, result.Status);
                    AssertTrue(logs.Contains("task=echo"), "task=echo Log fehlt.");
                    AssertTrue(logs.Contains("arg:name=Welt"), "arg:name=Welt Log fehlt.");
                    AssertTrue(logs.Contains("flag:True"), "flag:True Log fehlt.");
                }
                finally
                {
                    SafeDeleteDir(tempDir);
                }
            }
        }).ConfigureAwait(false);

        await TestAsync("TaskLoader: Benutzerdefinierter Exit-Code & fehlender Task", async () =>
        {
            string tempDir = CreateTempDir();
            try
            {
                string tasksDir = Path.Combine(tempDir, "tasks");
                Directory.CreateDirectory(tasksDir);
                File.Copy(echoDll, Path.Combine(tasksDir, "task.echo.dll"));

                AssertTrue(TrpUrlParser.TryParse("trp://echo?exit=42", out TrpUrl? exitUrl, out string? err1), err1);
                TaskResult exitRes = await TaskLoader.ExecuteTaskAsync(exitUrl!, tempDir, _ => { }).ConfigureAwait(false);
                AssertEqual(42, exitRes.Status);

                AssertTrue(TrpUrlParser.TryParse("trp://unknown-task", out TrpUrl? missingUrl, out string? err2), err2);
                TaskResult missingRes = await TaskLoader.ExecuteTaskAsync(missingUrl!, tempDir, _ => { }).ConfigureAwait(false);
                AssertTrue(missingRes.Status != 0, "Fehlender Task muss Status != 0 liefern.");
            }
            finally
            {
                SafeDeleteDir(tempDir);
            }
        }).ConfigureAwait(false);

        Test("TaskLoader: Defekte DLL bricht DiscoverTasks nicht ab", () =>
        {
            string tempDir = CreateTempDir();
            try
            {
                string tasksDir = Path.Combine(tempDir, "tasks");
                Directory.CreateDirectory(tasksDir);
                File.WriteAllText(Path.Combine(tasksDir, "task.broken.dll"), "not a valid dll");

                IReadOnlyList<TaskDescriptor> discovered = TaskLoader.DiscoverTasks(tempDir);
                AssertEqual(1, discovered.Count);
                AssertEqual("broken", discovered[0].TaskName);
                AssertTrue(!string.IsNullOrWhiteSpace(discovered[0].LoadError), "LoadError erwartet.");
            }
            finally
            {
                SafeDeleteDir(tempDir);
            }
        });
    }

    private static async Task RunEndToEndTestsAsync(string publishedExePath)
    {
        if (!File.Exists(publishedExePath))
        {
            throw new FileNotFoundException($"Publizierte Executable nicht gefunden: {publishedExePath}");
        }

        string echoDll = FindEchoPluginDll();
        string tempDir = CreateTempDir();
        try
        {
            string tempExe = Path.Combine(tempDir, "trp.exe");
            File.Copy(publishedExePath, tempExe);

            string tasksDir = Path.Combine(tempDir, "tasks");
            Directory.CreateDirectory(tasksDir);
            File.Copy(echoDll, Path.Combine(tasksDir, "task.echo.dll"));

            await TestAsync("E2E: trp.exe (ohne Argumente) zeigt Hilfe", async () =>
            {
                (int exit, string stdout, string stderr) = await RunProcessAsync(tempExe, []).ConfigureAwait(false);
                AssertEqual(0, exit, stderr);
                AssertContains(stdout, "Task Runner Protocol");
            }).ConfigureAwait(false);

            await TestAsync("E2E: trp.exe info listet Protokoll und Task-DLL", async () =>
            {
                (int exit, string stdout, string stderr) = await RunProcessAsync(tempExe, ["info"]).ConfigureAwait(false);
                AssertEqual(0, exit, stderr);
                AssertContains(stdout, "trp://");
                AssertContains(stdout, "echo");
            }).ConfigureAwait(false);

            await TestAsync("E2E: trp.exe trp://echo mit Argumenten und Flag", async () =>
            {
                (int exit, string stdout, string stderr) = await RunProcessAsync(
                    tempExe,
                    ["trp://echo?msg=Hallo+Welt%21&flag"]).ConfigureAwait(false);
                AssertEqual(0, exit, stderr);
                AssertContains(stdout, "arg:msg=Hallo Welt!");
                AssertContains(stdout, "flag:True");
            }).ConfigureAwait(false);

            await TestAsync("E2E: trp.exe propagiert Exit-Code 7", async () =>
            {
                (int exit, _, string stderr) = await RunProcessAsync(tempExe, ["trp://echo?exit=7"]).ConfigureAwait(false);
                AssertEqual(7, exit);
                AssertContains(stderr, "7");
            }).ConfigureAwait(false);

            await TestAsync("E2E: trp.exe lehnt unbekannten Task und Traversal ab", async () =>
            {
                (int exitMissing, _, string errMissing) = await RunProcessAsync(tempExe, ["trp://does-not-exist"]).ConfigureAwait(false);
                AssertTrue(exitMissing != 0, "Erwarteter Fehler-Exit-Code für unbekannten Task.");
                AssertContains(errMissing, "nicht gefunden");

                (int exitTraversal, _, string errTraversal) = await RunProcessAsync(tempExe, [@"trp://..\..\evil"]).ConfigureAwait(false);
                AssertTrue(exitTraversal != 0, "Erwarteter Fehler-Exit-Code für Path Traversal.");
                AssertContains(errTraversal, "Traversal");
            }).ConfigureAwait(false);
        }
        finally
        {
            SafeDeleteDir(tempDir);
        }
    }

    private static string FindEchoPluginDll()
    {
        string repoRoot = FindRepoRoot();
        string config = AppContext.BaseDirectory.Contains($"{Path.DirectorySeparatorChar}Release{Path.DirectorySeparatorChar}", StringComparison.OrdinalIgnoreCase)
            ? "Release"
            : "Debug";

        string[] candidates =
        [
            Path.Combine(repoRoot, "tests", "Task.Echo", "bin", config, "net10.0-windows", "task.echo.dll"),
            Path.Combine(repoRoot, "tests", "Task.Echo", "bin", "Release", "net10.0-windows", "task.echo.dll"),
            Path.Combine(repoRoot, "tests", "Task.Echo", "bin", "Debug", "net10.0-windows", "task.echo.dll")
        ];

        string? found = candidates.FirstOrDefault(File.Exists);
        return found ?? throw new FileNotFoundException(
            $"task.echo.dll nicht gefunden. Geprüfte Pfade: {string.Join(", ", candidates)}");
    }

    private static string FindRepoRoot()
    {
        var dir = new DirectoryInfo(AppContext.BaseDirectory);
        while (dir is not null)
        {
            if (File.Exists(Path.Combine(dir.FullName, "TaskRunnerProtocol.slnx")))
            {
                return dir.FullName;
            }
            dir = dir.Parent;
        }

        throw new DirectoryNotFoundException("Repository-Wurzel (TaskRunnerProtocol.slnx) nicht gefunden.");
    }

    private static async Task<(int ExitCode, string Stdout, string Stderr)> RunProcessAsync(
        string exePath,
        IEnumerable<string> arguments)
    {
        var psi = new ProcessStartInfo
        {
            FileName = exePath,
            WorkingDirectory = Path.GetDirectoryName(exePath)!,
            UseShellExecute = false,
            RedirectStandardOutput = true,
            RedirectStandardError = true,
            StandardOutputEncoding = Encoding.UTF8,
            StandardErrorEncoding = Encoding.UTF8
        };

        foreach (string arg in arguments)
        {
            psi.ArgumentList.Add(arg);
        }

        using Process process = Process.Start(psi)
            ?? throw new InvalidOperationException($"Prozess '{exePath}' konnte nicht gestartet werden.");

        Task<string> stdoutTask = process.StandardOutput.ReadToEndAsync();
        Task<string> stderrTask = process.StandardError.ReadToEndAsync();

        await process.WaitForExitAsync().ConfigureAwait(false);
        string stdout = await stdoutTask.ConfigureAwait(false);
        string stderr = await stderrTask.ConfigureAwait(false);
        return (process.ExitCode, stdout, stderr);
    }

    private static string CreateTempDir()
    {
        string path = Path.Combine(Path.GetTempPath(), "trp-tests-" + Guid.NewGuid().ToString("N"));
        Directory.CreateDirectory(path);
        return path;
    }

    private static void SafeDeleteDir(string path)
    {
        try
        {
            GC.Collect();
            GC.WaitForPendingFinalizers();
            if (Directory.Exists(path))
            {
                Directory.Delete(path, recursive: true);
            }
        }
        catch
        {
            // Temporäre Dateien werden ggf. kurzzeitig noch von OS-Handles freigegeben.
        }
    }

    private static void Test(string name, Action body)
    {
        try
        {
            body();
            _passed++;
            Console.WriteLine($"[PASS] {name}");
        }
        catch (Exception ex)
        {
            _failed++;
            Console.WriteLine($"[FAIL] {name}: {ex.Message}");
        }
    }

    private static async Task TestAsync(string name, Func<Task> body)
    {
        try
        {
            await body().ConfigureAwait(false);
            _passed++;
            Console.WriteLine($"[PASS] {name}");
        }
        catch (Exception ex)
        {
            _failed++;
            Console.WriteLine($"[FAIL] {name}: {ex.Message}");
        }
    }

    private static void AssertTrue(bool condition, string? message = null)
    {
        if (!condition)
        {
            throw new InvalidOperationException(message ?? "Bedingung war false.");
        }
    }

    private static void AssertFalse(bool condition, string? message = null)
    {
        if (condition)
        {
            throw new InvalidOperationException(message ?? "Bedingung war true.");
        }
    }

    private static void AssertEqual<T>(T expected, T actual, string? details = null)
    {
        if (!EqualityComparer<T>.Default.Equals(expected, actual))
        {
            string suffix = string.IsNullOrEmpty(details) ? string.Empty : $" ({details})";
            throw new InvalidOperationException($"Erwartet: '{expected}', aber erhalten: '{actual}'{suffix}.");
        }
    }

    private static void AssertContains(string haystack, string needle)
    {
        if (!haystack.Contains(needle, StringComparison.Ordinal))
        {
            throw new InvalidOperationException($"Text '{needle}' nicht gefunden in:{Environment.NewLine}{haystack}");
        }
    }
}
