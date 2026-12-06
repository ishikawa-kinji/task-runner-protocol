namespace Trp.Abstractions;

/// <summary>
/// Deklariert den Task-Namen und eine optionale Beschreibung für eine <see cref="ITrpTask"/>-Implementierung.
/// </summary>
[AttributeUsage(AttributeTargets.Class, Inherited = false, AllowMultiple = false)]
public sealed class TrpTaskAttribute(string name) : Attribute
{
    /// <summary>
    /// Normalisierter oder roher Task-Name (z. B. <c>play_video</c>).
    /// </summary>
    public string Name { get; } = name;

    /// <summary>
    /// Menschenlesbare Beschreibung für <c>trp info</c>.
    /// </summary>
    public string? Description { get; init; }
}
