# C# reference

Namespace `PAI`. No dependencies; `netstandard2.1` and `net8.0`.

## `PaiClient`

```csharp
static Task<PaiClient> ConnectAsync(string appId = null, string bundleDir = null, bool fetch = false,
                                   TimeSpan? timeout = null, CancellationToken ct = default)
```

Same meaning as the Python `connect` ([reference-python.md](reference-python.md)). Default bundle:
`PAI_BUNDLE`, else `<AppContext.BaseDirectory>\pai`. Throws `PaiException`.

| Method | Returns |
| --- | --- |
| `ChatAsync(string prompt, ChatOptions o = null, ct)` | reply text |
| `ChatAsync(IList<ChatMessage> messages, ChatOptions o = null, ct)` | reply text |
| `StreamChatAsync(string prompt, ChatOptions o = null, IList<ChatMessage> messages = null, ct)` | `IAsyncEnumerable<string>` of pieces |
| `JsonAsync(string prompt, object schema, ChatOptions o = null, messages = null, ct)` | `Dictionary<string, object>` (MiniJson values) |
| `JsonStringAsync(...)` | the raw JSON text, for System.Text.Json / Newtonsoft |
| `ChooseAsync(string question, IList<string> options, string context = null, string system = null, ct)` | `Choice` |
| `AnswerAsync(string question, string document, string notFound = NotInDocument, bool strict = true, ct)` | `AnswerResult { string Text, bool Found, string Evidence }` |
| `CallToolsAsync(string prompt, object tools, ChatOptions o = null, bool required = true, messages = null, ct)` | `List<ToolCall>`: `string Name`, `Dictionary<string, object> Arguments` (MiniJson values), `string ArgumentsJson`, `string Id` |
| `WarmAsync(ct)` | wakes a sleeping model |
| `IsHealthyAsync(ct)` | `bool` |

Properties: `Info` (`HostInfo`), `Backend`, `GroundDates` (default `true`). `PaiClient` is thread-safe and
`IDisposable`; keep one per app.

`schema` and `tools` accept a JSON string, a `RawJson`, or MiniJson dictionaries/lists. Supported JSON Schema
keywords: [reference-python.md](reference-python.md#json-schema-support).

MiniJson value types, for `JsonAsync` results and `ToolCall.Arguments`: objects are `Dictionary<string, object>`,
arrays `List<object>`, strings `string`, numbers `double` (also for integers: use `Convert.ToInt32`),
booleans `bool`, null `null`. `AnswerResult.Evidence` is the sentence the model quoted (empty when not found).

## `ChatOptions`

| Field | Default | Meaning |
| --- | --- | --- |
| `System` | null | system prompt |
| `MaxTokens` | 256 | reply length cap (JSON/tools default to 1024/512 when no options are given) |
| `Temperature` | 0.7 | 0 for deterministic output |
| `Stop` | null | stop strings |
| `Now` | `DateTime.Now` | "now" for date grounding |
| `GroundDates` | client setting | per-call override |
| `Extra` | null | extra llama-server parameters |

## `Choice`

`Index`, `Option`, `Probability`, `Probabilities` (`double[]`), `Coverage` — as in Python.

## `Dates`

`Dates.Ground(string text, DateTime now)`, `Dates.Find(text, now)`, `Dates.TodayLine(now)`. Same rules as Python.

## `MiniJson`

`MiniJson.Parse(string)` → `Dictionary<string, object>` / `List<object>` / `string` / `double` / `bool` / `null`.
`MiniJson.Write(object)` serializes those, plus any `IDictionary` / `IEnumerable`, numbers and `RawJson`.

## `PaiHost`

Low-level: `PaiHost.Home`, `PaiHost.ReadHostFile()`, `PaiHost.EnsureAsync(...)`, `PaiHost.DefaultBundleDir()`.

## `PaiException`

Thrown for every SDK failure. `Status` holds the HTTP status when the server rejected a request, else 0.
