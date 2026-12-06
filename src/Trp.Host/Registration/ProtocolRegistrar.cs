using System.Security.Principal;
using Microsoft.Win32;
using Trp.Host.Protocol;

namespace Trp.Host.Registration;

internal sealed record RegistrationResult(bool Success, string Message, string? Command = null);

internal sealed record RegistrationStatus(string? UserCommand, string? MachineCommand);

/// <summary>
/// Verwaltet die Windows-Registry-Registrierung des <c>trp://</c>-URL-Protokolls (HKCU standardmäßig, HKCR optional).
/// </summary>
internal static class ProtocolRegistrar
{
    public const string ProtocolName = TrpUrlParser.DefaultProtocol;

    private static string UserProtocolSubKey => $@"Software\Classes\{ProtocolName}";
    private static string UserCommandSubKey => $@"{UserProtocolSubKey}\shell\open\command";
    private static string MachineCommandSubKey => $@"SOFTWARE\Classes\{ProtocolName}\shell\open\command";
    private static string ClassesRootCommandSubKey => $@"{ProtocolName}\shell\open\command";

    public static string FormatExecutionCommand(string executablePath)
    {
        ArgumentException.ThrowIfNullOrWhiteSpace(executablePath);
        return $"\"{executablePath}\" \"%1\"";
    }

    public static string? GetCurrentExecutablePath() => Environment.ProcessPath;

    public static bool IsAdministrator()
    {
        using WindowsIdentity identity = WindowsIdentity.GetCurrent();
        var principal = new WindowsPrincipal(identity);
        return principal.IsInRole(WindowsBuiltInRole.Administrator);
    }

    public static RegistrationResult Register(bool systemWide, string? executablePathOverride = null)
    {
        string? exePath = executablePathOverride ?? GetCurrentExecutablePath();
        if (string.IsNullOrWhiteSpace(exePath))
        {
            return new RegistrationResult(false, "Der Pfad zur aktuellen Executable konnte nicht ermittelt werden.");
        }

        string command = FormatExecutionCommand(exePath);

        if (systemWide)
        {
            if (!IsAdministrator())
            {
                return new RegistrationResult(
                    false,
                    "Für die systemweite Registrierung (HKEY_CLASSES_ROOT) sind Administratorrechte erforderlich. Starten Sie das Terminal als Administrator oder verwenden Sie 'trp register' ohne '--system'.",
                    command);
            }

            try
            {
                using RegistryKey protoKey = Registry.ClassesRoot.CreateSubKey(ProtocolName, writable: true);
                protoKey.SetValue(string.Empty, $"URL:{ProtocolName} Protocol", RegistryValueKind.String);
                protoKey.SetValue("URL Protocol", string.Empty, RegistryValueKind.String);

                using RegistryKey cmdKey = Registry.ClassesRoot.CreateSubKey(ClassesRootCommandSubKey, writable: true);
                cmdKey.SetValue(string.Empty, command, RegistryValueKind.String);

                return new RegistrationResult(
                    true,
                    $"Protokoll '{ProtocolName}://' systemweit in HKEY_CLASSES_ROOT\\{ProtocolName} registriert.{Environment.NewLine}Befehl: {command}",
                    command);
            }
            catch (Exception ex)
            {
                return new RegistrationResult(false, $"Fehler bei der systemweiten Registrierung: {ex.Message}", command);
            }
        }

        try
        {
            using RegistryKey protoKey = Registry.CurrentUser.CreateSubKey(UserProtocolSubKey, writable: true);
            protoKey.SetValue(string.Empty, $"URL:{ProtocolName} Protocol", RegistryValueKind.String);
            protoKey.SetValue("URL Protocol", string.Empty, RegistryValueKind.String);

            using RegistryKey cmdKey = Registry.CurrentUser.CreateSubKey(UserCommandSubKey, writable: true);
            cmdKey.SetValue(string.Empty, command, RegistryValueKind.String);

            return new RegistrationResult(
                true,
                $"Protokoll '{ProtocolName}://' für den aktuellen Benutzer in HKEY_CURRENT_USER\\{UserProtocolSubKey} registriert.{Environment.NewLine}Befehl: {command}",
                command);
        }
        catch (Exception ex)
        {
            return new RegistrationResult(false, $"Fehler bei der Benutzer-Registrierung: {ex.Message}", command);
        }
    }

    public static RegistrationResult Unregister(bool systemWide)
    {
        if (systemWide)
        {
            if (!IsAdministrator())
            {
                return new RegistrationResult(
                    false,
                    "Für das Entfernen der systemweiten Registrierung (HKEY_CLASSES_ROOT) sind Administratorrechte erforderlich.");
            }

            try
            {
                using RegistryKey? existing = Registry.ClassesRoot.OpenSubKey(ProtocolName, writable: false);
                if (existing is null)
                {
                    return new RegistrationResult(true, $"Kein systemweiter Eintrag unter HKEY_CLASSES_ROOT\\{ProtocolName} vorhanden.");
                }

                Registry.ClassesRoot.DeleteSubKeyTree(ProtocolName, throwOnMissingSubKey: false);
                return new RegistrationResult(true, $"Systemweite Registrierung HKEY_CLASSES_ROOT\\{ProtocolName} entfernt.");
            }
            catch (Exception ex)
            {
                return new RegistrationResult(false, $"Fehler beim Entfernen der systemweiten Registrierung: {ex.Message}");
            }
        }

        try
        {
            using RegistryKey? existing = Registry.CurrentUser.OpenSubKey(UserProtocolSubKey, writable: false);
            if (existing is null)
            {
                return new RegistrationResult(true, $"Kein Benutzereintrag unter HKEY_CURRENT_USER\\{UserProtocolSubKey} vorhanden.");
            }

            Registry.CurrentUser.DeleteSubKeyTree(UserProtocolSubKey, throwOnMissingSubKey: false);
            return new RegistrationResult(true, $"Benutzer-Registrierung HKEY_CURRENT_USER\\{UserProtocolSubKey} entfernt.");
        }
        catch (Exception ex)
        {
            return new RegistrationResult(false, $"Fehler beim Entfernen der Benutzer-Registrierung: {ex.Message}");
        }
    }

    public static RegistrationStatus GetStatus()
    {
        string? userCmd = ReadCommandValue(Registry.CurrentUser, UserCommandSubKey);
        string? machineCmd = ReadCommandValue(Registry.LocalMachine, MachineCommandSubKey);
        return new RegistrationStatus(userCmd, machineCmd);
    }

    private static string? ReadCommandValue(RegistryKey hive, string subKeyPath)
    {
        try
        {
            using RegistryKey? key = hive.OpenSubKey(subKeyPath, writable: false);
            return key?.GetValue(string.Empty) as string;
        }
        catch
        {
            return null;
        }
    }
}
