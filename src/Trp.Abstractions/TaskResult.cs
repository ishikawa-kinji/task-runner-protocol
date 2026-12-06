namespace Trp.Abstractions;

/// <summary>
/// Ergebnis der Ausführung eines TRP-Tasks inklusive Exit-Code und optionaler Meldung.
/// </summary>
public sealed record TaskResult(int Status, string? Message = null)
{
    /// <summary>
    /// Erzeugt ein erfolgreiches Ergebnis mit Status <c>0</c>.
    /// </summary>
    public static TaskResult Ok(string? message = null) => new(0, message);

    /// <summary>
    /// Erzeugt ein Fehlerergebnis mit einem Exit-Code ungleich <c>0</c>.
    /// </summary>
    public static TaskResult Fail(int status = 1, string? message = null) =>
        new(status == 0 ? 1 : status, message);
}
