using System.Globalization;

namespace OpenIDE.Sas;

// SAS dates count days from 1960-01-01. Datetimes count seconds from that
// midnight and times count seconds within a day. No local time zone is involved.
internal static class SasTemporal
{
    private enum Unit { Number, Date, Time, DateTime }
    private static readonly DateTime Epoch = new(1960, 1, 1);
    private static readonly CultureInfo Invariant = CultureInfo.InvariantCulture;
    private const string DatePattern = "yyyy-MM-dd";
    private const string TimePattern = "HH:mm:ss";
    private const string DateTimePattern = DatePattern + " " + TimePattern;

    private static Unit FormatUnit(string format)
    {
        // Strip an optional width and precision. Keep digits inside names
        // such as E8601DT, and avoid classifying user formats by a prefix.
        var name = format.Trim().ToUpperInvariant();
        int dot = name.IndexOf('.');
        if (dot >= 0)
        {
            if (name.AsSpan(dot + 1).ContainsAnyExceptInRange('0', '9')) return Unit.Number;
            name = name[..dot];
        }
        int width = name.Length;
        while (width > 0 && char.IsAsciiDigit(name[width - 1])) width--;
        name = name[..width];
        if (name.Length > 1 && "BCDNPS".Contains(name[^1]) &&
            name[..^1] is "DDMMYY" or "MMDDYY" or "YYMMDD" or "MMYY" or "YYMM" or "YYQ" or "YYQR")
            return Unit.Date;
        return name switch
        {
            "DATE" or "DAY" or "DOWNAME" or "JULDAY" or "JULIAN" or "MONNAME" or "MONTH" or "MONYY" or
            "QTR" or "QTRR" or "WEEKDATE" or "WEEKDATX" or "WEEKDAY" or "WEEKU" or "WEEKV" or "WEEKW" or
            "WORDDATE" or "WORDDATX" or "YEAR" or "YYMON" or "E8601DA" or "B8601DA" or "IS8601DA" or
            "NLDATE" or "DDMMYY" or "MMDDYY" or "YYMMDD" or "MMYY" or "YYMM" or "YYQ" or "YYQR" => Unit.Date,
            "TIME" or "TIMEAMPM" or "HHMM" or "HOUR" or "MMSS" or "TOD" or "E8601TM" or "B8601TM" or
            "IS8601TM" or "NLTIME" => Unit.Time,
            "DATETIME" or "DATEAMPM" or "MDYAMPM" or "DTDATE" or "DTMONYY" or "DTMONTH" or "DTWKDATX" or
            "DTYEAR" or "E8601DT" or "B8601DT" or "IS8601DT" or "NLDATM" => Unit.DateTime,
            _ => Unit.Number
        };
    }

    internal static bool TryParse(string format, string value, out long result)
    {
        result = 0;
        var unit = FormatUnit(format);
        if (unit == Unit.Number) return false;
        var pattern = unit switch { Unit.Date => DatePattern, Unit.Time => TimePattern, _ => DateTimePattern };
        if (!DateTime.TryParseExact(value, pattern, Invariant, DateTimeStyles.NoCurrentDateDefault, out var date))
            return false;
        // Some runtimes accept 24:00:00 as the next midnight. SAS time of day
        // stops at 23:59:59, so the formatted value must be the original text.
        if (date.ToString(pattern, Invariant) != value) return false;
        result = unit switch
        {
            Unit.Date => (date - Epoch).Days,
            Unit.Time => date.TimeOfDay.Ticks / TimeSpan.TicksPerSecond,
            _ => (date - Epoch).Ticks / TimeSpan.TicksPerSecond
        };
        return true;
    }

    // The SQL substring search must use the same bounds as the returned
    // choices, including the numeric fallback for dates outside ISO years.
    private static (long Min, long Max) Bounds(Unit unit) => unit switch
    {
        Unit.Date => ((DateTime.MinValue - Epoch).Days, (DateTime.MaxValue - Epoch).Days),
        Unit.Time => (0, 86399),
        Unit.DateTime => ((DateTime.MinValue - Epoch).Ticks / TimeSpan.TicksPerSecond,
            (DateTime.MaxValue - Epoch).Ticks / TimeSpan.TicksPerSecond),
        _ => throw new ArgumentOutOfRangeException(nameof(unit))
    };

    internal static string Choice(string format, double value)
    {
        // Preserve fractional days/seconds and durations outside one day
        // as round-trippable numbers instead of losing precision to a label.
        var unit = FormatUnit(format);
        if (unit != Unit.Number && double.IsInteger(value))
        {
            var (min, max) = Bounds(unit);
            if (value >= min && value <= max)
            {
                if (unit == Unit.Date) return Epoch.AddDays(value).ToString(DatePattern, Invariant);
                return Epoch.AddSeconds(value).ToString(unit == Unit.Time ? TimePattern : DateTimePattern, Invariant);
            }
        }
        return value.ToString("R", Invariant);
    }

    internal static string SearchText(string format, string name)
    {
        var number = $"strip(put({name},best32.))";
        var unit = FormatUnit(format);
        if (unit == Unit.Number) return number;
        var rendered = unit switch
        {
            Unit.Date => $"put({name},yymmdd10.)",
            Unit.Time => $"put({name},e8601tm8.)",
            _ => $"translate(put({name},e8601dt19.),' ','T')"
        };
        var (min, max) = Bounds(unit);
        return FormattableString.Invariant($"case when {name}=int({name}) and {name} >= {min} and {name} <= {max} then {rendered} else {number} end");
    }
}
