package duckdb

// CookbookEntry is a common cleaning task written as a SQL expression, with an
// input and the output it must produce. The catalog publishes Task, Expression
// and Note; the test runs every entry through the real engine, so the cookbook
// cannot claim something the expression language cannot do.
//
// It exists because most "new cleaning steps" proposed for Phase 23 are one
// derived step with a SQL expression. A first-class step is added only where an
// expression is not enough (see docs/ROADMAP.md, Phase 23).
type CookbookEntry struct {
	Task       string
	Expression string
	Note       string
	// Filter marks a condition for filter_rows; otherwise a derived column.
	Filter bool
	// Input holds one row as SQL literals, by column name.
	Input map[string]string
	// Want is the result as text (NULL is "<null>"), or for a filter "kept" or
	// "dropped".
	Want string
}

// SQLExpressionCookbook lists the tested recipes, in the order they are shown.
func SQLExpressionCookbook() []CookbookEntry {
	return []CookbookEntry{
		{
			Task: "Keep only digits and a leading plus (phone numbers)", Expression: `regexp_replace(phone, '[^0-9+]', '', 'g')`,
			Input: map[string]string{"phone": `'+44 (20) 7946-0001'`}, Want: "+442079460001",
		},
		{
			Task: "Collapse repeated spaces", Expression: `regexp_replace(trim(name), '\s+', ' ', 'g')`,
			Note:  "trim removes spaces only; the pattern also collapses tabs and runs of spaces inside the text.",
			Input: map[string]string{"name": `'  Ada    Lovelace '`}, Want: "Ada Lovelace",
		},
		{
			Task: "First characters of a code", Expression: `left(code, 3)`,
			Input: map[string]string{"code": `'ABC-123'`}, Want: "ABC",
		},
		{
			Task: "Join columns with a separator", Expression: `concat_ws(' ', first_name, last_name)`,
			Note:  "concat_ws skips empty values; the || operator makes the whole result empty if any part is.",
			Input: map[string]string{"first_name": `'Ada'`, "last_name": `'Lovelace'`}, Want: "Ada Lovelace",
		},
		{
			Task: "Fill from another column when empty", Expression: `coalesce(nullif(trim(mobile), ''), phone)`,
			Note:  "nullif turns an empty string into NULL first, so blanks fall through to the other column too.",
			Input: map[string]string{"mobile": `''`, "phone": `'555-0100'`}, Want: "555-0100",
		},
		{
			Task: "Round a computed amount", Expression: `round(price * quantity, 2)`,
			Input: map[string]string{"price": `19.99::DOUBLE`, "quantity": `3`}, Want: "59.97",
		},
		{
			Task: "Number from text with a currency symbol", Expression: `TRY_CAST(regexp_replace(amount, '[^0-9.-]', '', 'g') AS DOUBLE)`,
			Note:  "TRY_CAST gives an empty value, not an error, when the text is not a number; the run reports how many became empty.",
			Input: map[string]string{"amount": `'$1,234.50 USD'`}, Want: "1234.5",
		},
		{
			Task: "Divide without failing on zero", Expression: `qty / nullif(total, 0)`,
			Note:  "A zero divisor gives an empty value instead of an error or infinity.",
			Input: map[string]string{"qty": `3`, "total": `0`}, Want: "<null>",
		},
		{
			Task: "Parse a day/month/year date", Expression: `CAST(try_strptime(raw, '%d/%m/%Y') AS DATE)`,
			Note:  "Name the format: 03/04/2025 is ambiguous, and the draft generator leaves such columns for you to decide.",
			Input: map[string]string{"raw": `'31/01/2025'`}, Want: "2025-01-31",
		},
		{
			Task: "Year and month of a date", Expression: `strftime(ordered, '%Y-%m')`,
			Input: map[string]string{"ordered": `DATE '2025-01-10'`}, Want: "2025-01",
		},
		{
			Task: "Days between two dates", Expression: `date_diff('day', ordered, shipped)`,
			Input: map[string]string{"ordered": `DATE '2025-01-10'`, "shipped": `DATE '2025-01-15'`}, Want: "5",
		},
		{
			Task: "Label by threshold", Expression: `CASE WHEN qty >= 100 THEN 'bulk' WHEN qty >= 10 THEN 'regular' ELSE 'small' END`,
			Input: map[string]string{"qty": `42`}, Want: "regular",
		},
		{
			Task: "Match names without accents or case", Expression: `lower(strip_accents(name))`,
			Input: map[string]string{"name": `'José Ñuñez'`}, Want: "jose nunez",
		},
		{
			Task: "Domain of an email address", Expression: `split_part(email, '@', 2)`,
			Input: map[string]string{"email": `'ada@analytical.io'`}, Want: "analytical.io",
		},
		{
			Task: "Treat empty text as missing", Expression: `nullif(trim(name), '')`,
			Input: map[string]string{"name": `'   '`}, Want: "<null>",
		},
		{
			Task: "Keep a date window", Expression: `ordered >= DATE '2025-01-01' AND ordered < DATE '2025-02-01'`, Filter: true,
			Note:  "Write dates as literals; today's date is not allowed because a replayed run must give the same result.",
			Input: map[string]string{"ordered": `DATE '2025-01-10'`}, Want: "kept",
		},
		{
			Task: "Match any of several values, ignoring case", Expression: `lower(status) IN ('paid', 'shipped')`, Filter: true,
			Input: map[string]string{"status": `'PAID'`}, Want: "kept",
		},
		{
			Task: "Keep rows where a value is present", Expression: `coalesce(trim(email), '') <> ''`, Filter: true,
			Note:  "A comparison with an empty value is not true, so written without coalesce this would also drop empties, but silently.",
			Input: map[string]string{"email": `NULL::VARCHAR`}, Want: "dropped",
		},
	}
}
