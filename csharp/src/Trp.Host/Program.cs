using System.Text;
using Trp.Abstractions;
using Trp.Host.Platform;
using Trp.Host.Plugins;
using Trp.Host.Protocol;
using Trp.Host.Registration;

namespace Trp.Host;

internal static class Program
{
    public static async Task<int> Main(string[] args)
    {
        NativeUi.Initialize();

        if (args.Length == 0)
        {
            NativeUi.ShowInfo("TRP - Hilfe", BuildHelpText());
            return 0;
        }

        string command = args[0];

        if (IsHelpCommand(command))
        {
            NativeUi.ShowInfo("TRP - Hilfe", BuildHelpText());
            return 0;
        }

        if (command.Equals("info", StringComparison.OrdinalIgnoreCase))
        {
            NativeUi.ShowInfo("TRP - Info", BuildInfoReport());
            return 0;
        }

        if (command.Equals("register", StringComparison.OrdinalIgnoreCase))
        {
            bool systemWide = HasSystemFlag(args.Skip(1));
            RegistrationResult regResult = ProtocolRegistrar.Register(systemWide);
            if (regResult.Success)
            {
                NativeUi.ShowInfo("TRP - Registrierung", regResult.Message);
                return 0;
            }

            NativeUi.ShowError("TRP - Registrierungsfehler", regResult.Message);
            return 1;
        }

        if (command.Equals("unregister", StringComparison.OrdinalIgnoreCase))
        {
            bool systemWide = HasSystemFlag(args.Skip(1));
            RegistrationResult unregResult = ProtocolRegistrar.Unregister(systemWide);
            if (unregResult.Success)
            {
                NativeUi.ShowInfo("TRP - Registrierung entfernt", unregResult.Message);
                return 0;
            }

            NativeUi.ShowError("TRP - Fehler beim Entfernen", unregResult.Message);
            return 1;
        }

        if (!TrpUrlParser.TryParse(command, out TrpUrl? url, out string? parseError))
        {
            NativeUi.ShowError("TRP - Ungültige URL", parseError);
            return 1;
        }

        TaskResult taskResult = await TaskLoader
            .ExecuteTaskAsync(url, AppContext.BaseDirectory, NativeUi.WriteLog)
            .ConfigureAwait(false);

        if (taskResult.Status != 0)
        {
            string message = string.IsNullOrWhiteSpace(taskResult.Message)
                ? $"Task '{url.TaskName}' wurde mit Status {taskResult.Status} beendet."
                : taskResult.Message;
            NativeUi.ShowError($"TRP - Task-Fehler ({url.TaskName})", message);
        }
        else if (!string.IsNullOrWhiteSpace(taskResult.Message) && NativeUi.HasConsole)
        {
            Console.Out.WriteLine(taskResult.Message);
        }

        return taskResult.Status;
    }

    private static bool IsHelpCommand(string command) =>
        command.Equals("help", StringComparison.OrdinalIgnoreCase)
        || command.Equals("-h", StringComparison.OrdinalIgnoreCase)
        || command.Equals("--help", StringComparison.OrdinalIgnoreCase)
        || command.Equals("/?", StringComparison.OrdinalIgnoreCase);

    private static bool HasSystemFlag(IEnumerable<string> extraArgs) =>
        extraArgs.Any(arg =>
            arg.Equals("--system", StringComparison.OrdinalIgnoreCase)
            || arg.Equals("-s", StringComparison.OrdinalIgnoreCase));

    private static string BuildHelpText()
    {
        return string.Join(
            Environment.NewLine,
            [
                "Task Runner Protocol (TRP)",
                "",
                "Verwendung:",
                "  trp.exe info                    Status, Suchpfade und gefundene Task-DLLs anzeigen",
                "  trp.exe register [--system]     trp://-Protokoll registrieren (Standard: HKCU, --system: HKCR)",
                "  trp.exe unregister [--system]   trp://-Registrierung wieder entfernen",
                "  trp.exe <trp://task?args>       Task ausführen",
                "  trp.exe help                    Diese Hilfe anzeigen"
            ]);
    }

    private static string BuildInfoReport()
    {
        string exePath = ProtocolRegistrar.GetCurrentExecutablePath() ?? "(unbekannt)";
        string baseDir = Path.GetFullPath(AppContext.BaseDirectory);
        string expectedCommand = ProtocolRegistrar.FormatExecutionCommand(exePath);
        RegistrationStatus status = ProtocolRegistrar.GetStatus();
        IReadOnlyList<string> searchDirs = TaskLoader.GetSearchDirectories(baseDir);
        IReadOnlyList<TaskDescriptor> tasks = TaskLoader.DiscoverTasks(baseDirectory: baseDir);

        var sb = new StringBuilder();
        sb.AppendLine("Task Runner Protocol (TRP) - Systeminfo");
        sb.AppendLine("========================================");
        sb.AppendLine($"Protokoll:      {ProtocolRegistrar.ProtocolName}://");
        sb.AppendLine($"Executable:     {exePath}");
        sb.AppendLine($"Basisverzeichnis: {baseDir}");
        sb.AppendLine();
        sb.AppendLine("Registrierungsstatus:");
        sb.AppendLine($"  HKCU (Benutzer): {FormatRegistrationState(status.UserCommand, expectedCommand)}");
        sb.AppendLine($"  HKLM (System):   {FormatRegistrationState(status.MachineCommand, expectedCommand)}");
        sb.AppendLine();
        sb.AppendLine("Suchpfade für Task-DLLs (task.<name>.dll):");
        foreach (string dir in searchDirs)
        {
            sb.AppendLine($"  - {dir}");
        }
        sb.AppendLine($"  - {Path.Combine(baseDir, "tasks", "<name>", "task.<name>.dll")}");
        sb.AppendLine();
        sb.AppendLine($"Gefundene Tasks ({tasks.Count}):");

        if (tasks.Count == 0)
        {
            sb.AppendLine("  (keine task.*.dll gefunden)");
        }
        else
        {
            foreach (TaskDescriptor task in tasks)
            {
                if (task.LoadError is not null)
                {
                    sb.AppendLine($"  - {task.TaskName} [FEHLER: {task.LoadError}] ({task.PluginPath})");
                }
                else if (!string.IsNullOrWhiteSpace(task.Description))
                {
                    sb.AppendLine($"  - {task.TaskName}: {task.Description} ({task.PluginPath})");
                }
                else
                {
                    sb.AppendLine($"  - {task.TaskName} ({task.PluginPath})");
                }
            }
        }

        return sb.ToString().TrimEnd();
    }

    private static string FormatRegistrationState(string? registeredCommand, string expectedCommand)
    {
        if (string.IsNullOrWhiteSpace(registeredCommand))
        {
            return "nicht registriert";
        }

        bool matchesCurrent = registeredCommand.Equals(expectedCommand, StringComparison.OrdinalIgnoreCase);
        return matchesCurrent
            ? $"aktiv (aktuell: {registeredCommand})"
            : $"aktiv, aber anderer Pfad ({registeredCommand})";
    }
}
