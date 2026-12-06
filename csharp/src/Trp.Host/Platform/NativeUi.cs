using System.Runtime.InteropServices;
using System.Text;
using Microsoft.Win32.SafeHandles;

namespace Trp.Host.Platform;

/// <summary>
/// Verbindet WinExe-Ausgaben mit einer vorhandenen Konsole (Terminal/Redirect) oder nutzt <c>MessageBoxW</c> im GUI-Kontext.
/// </summary>
internal static class NativeUi
{
    private const uint AttachParentProcess = 0xFFFFFFFF;
    private const int StdOutputHandle = -11;
    private const int StdErrorHandle = -12;

    private const uint FileTypeDisk = 0x0001;
    private const uint FileTypeChar = 0x0002;
    private const uint FileTypePipe = 0x0003;
    private const uint FileTypeMask = 0x7FFF;

    private const uint Utf8CodePage = 65001;

    private const uint GenericRead = 0x80000000;
    private const uint GenericWrite = 0x40000000;
    private const uint FileShareRead = 0x00000001;
    private const uint FileShareWrite = 0x00000002;
    private const uint OpenExisting = 3;

    private const uint MbOk = 0x00000000;
    private const uint MbIconError = 0x00000010;
    private const uint MbIconInformation = 0x00000040;

    private static bool _attachedToParentConsole;
    private static bool _wroteLeadingNewLine;

    public static bool HasConsole { get; private set; }

    public static void Initialize()
    {
        _attachedToParentConsole = false;
        _wroteLeadingNewLine = false;

        // Wichtig: Win32-Handles prüfen, bevor System.Console berührt wird.
        // Bei WinExe ohne Umleitung ist GetStdHandle == 0, wodurch Console.IsOutputRedirected fälschlich true liefert.
        bool originallyHadStdOut = HasValidStdHandle(StdOutputHandle);
        bool hasStdOut = originallyHadStdOut;
        bool hasStdErr = HasValidStdHandle(StdErrorHandle);

        if (hasStdOut && hasStdErr)
        {
            HasConsole = true;
            TryConfigureUtf8Encoding();
            return;
        }

        bool attached = AttachConsole(AttachParentProcess);
        bool hasConsoleWindow = attached || GetConsoleWindow() != nint.Zero;

        if (hasConsoleWindow)
        {
            SetConsoleOutputCP(Utf8CodePage);
            TryConfigureUtf8Encoding();

            var utf8NoBom = new UTF8Encoding(encoderShouldEmitUTF8Identifier: false);

            if (!hasStdOut)
            {
                Stream? outStream = OpenAttachedConsoleStream(StdOutputHandle);
                if (outStream is not null)
                {
                    Console.SetOut(new StreamWriter(outStream, utf8NoBom) { AutoFlush = true });
                    hasStdOut = true;
                }
            }

            if (!hasStdErr)
            {
                Stream? errStream = OpenAttachedConsoleStream(StdErrorHandle);
                if (errStream is not null)
                {
                    Console.SetError(new StreamWriter(errStream, utf8NoBom) { AutoFlush = true });
                    hasStdErr = true;
                }
            }

            _attachedToParentConsole = attached && !originallyHadStdOut;
            HasConsole = hasStdOut || hasStdErr;
            return;
        }

        HasConsole = hasStdOut || hasStdErr;
        if (HasConsole)
        {
            TryConfigureUtf8Encoding();
        }
    }

    public static void ShowInfo(string title, string message)
    {
        if (HasConsole)
        {
            EnsureLeadingNewLineIfAttached();
            Console.Out.WriteLine(message);
            Console.Out.Flush();
        }
        else
        {
            MessageBoxW(nint.Zero, message, title, MbOk | MbIconInformation);
        }
    }

    public static void ShowError(string title, string message)
    {
        if (HasConsole)
        {
            EnsureLeadingNewLineIfAttached();
            Console.Error.WriteLine(message);
            Console.Error.Flush();
        }
        else
        {
            MessageBoxW(nint.Zero, message, title, MbOk | MbIconError);
        }
    }

    public static void WriteLog(string message)
    {
        if (HasConsole)
        {
            EnsureLeadingNewLineIfAttached();
            Console.Out.WriteLine(message);
            Console.Out.Flush();
        }
    }

    internal static bool IsValidFileType(uint fileType)
    {
        uint masked = fileType & FileTypeMask;
        return masked is FileTypeDisk or FileTypeChar or FileTypePipe;
    }

    internal static bool IsValidStdHandle(nint handle, uint fileType) =>
        handle != nint.Zero && handle != new nint(-1) && IsValidFileType(fileType);

    private static bool HasValidStdHandle(int stdHandleId)
    {
        nint handle = GetStdHandle(stdHandleId);
        if (handle == nint.Zero || handle == new nint(-1))
        {
            return false;
        }

        uint fileType = GetFileType(handle);
        return IsValidStdHandle(handle, fileType);
    }

    private static Stream? OpenAttachedConsoleStream(int stdHandleId)
    {
        try
        {
            if (HasValidStdHandle(stdHandleId))
            {
                Stream stdStream = stdHandleId == StdOutputHandle
                    ? Console.OpenStandardOutput()
                    : Console.OpenStandardError();

                if (stdStream != Stream.Null)
                {
                    return stdStream;
                }
            }
        }
        catch
        {
            // Fallback über CONOUT$ verwenden.
        }

        try
        {
            SafeFileHandle handle = CreateFileW(
                "CONOUT$",
                GenericRead | GenericWrite,
                FileShareRead | FileShareWrite,
                nint.Zero,
                OpenExisting,
                0,
                nint.Zero);

            if (!handle.IsInvalid)
            {
                return new FileStream(handle, FileAccess.Write);
            }

            handle.Dispose();
        }
        catch
        {
            // Kein Konsolenausgabe-Stream verfügbar.
        }

        return null;
    }

    private static void EnsureLeadingNewLineIfAttached()
    {
        if (_attachedToParentConsole && !_wroteLeadingNewLine)
        {
            _wroteLeadingNewLine = true;
            Console.Out.WriteLine();
            Console.Out.Flush();
        }
    }

    private static void TryConfigureUtf8Encoding()
    {
        try
        {
            Console.OutputEncoding = Encoding.UTF8;
        }
        catch
        {
            // Ignorieren bei umgeleiteten oder eingeschränkten Konsolen-Handles.
        }
    }

    [DllImport("kernel32.dll", SetLastError = true)]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static extern bool AttachConsole(uint dwProcessId);

    [DllImport("kernel32.dll")]
    private static extern nint GetConsoleWindow();

    [DllImport("kernel32.dll", SetLastError = true)]
    private static extern nint GetStdHandle(int nStdHandle);

    [DllImport("kernel32.dll", SetLastError = true)]
    private static extern uint GetFileType(nint hFile);

    [DllImport("kernel32.dll", SetLastError = true)]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static extern bool SetConsoleOutputCP(uint wCodePageID);

    [DllImport("kernel32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
    private static extern SafeFileHandle CreateFileW(
        string lpFileName,
        uint dwDesiredAccess,
        uint dwShareMode,
        nint lpSecurityAttributes,
        uint dwCreationDisposition,
        uint dwFlagsAndAttributes,
        nint hTemplateFile);

    [DllImport("user32.dll", CharSet = CharSet.Unicode, EntryPoint = "MessageBoxW")]
    private static extern int MessageBoxW(nint hWnd, string text, string caption, uint type);
}
