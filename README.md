<div align="center">

# Serenity

<p>
  <strong>An aggressive, no-noise and ultra fast Go linter.</strong>
</p>

<p>
  Serenity is a configurable Go code quality tool built around focused AST rules,
  fast package traversal, deterministic issue limits, inline source frames, cache
  support and automatic fixes where the rewrite is safe.
</p>

<p>
  <a href="#installation">Installation</a> ·
  <a href="#quick-start">Quick Start</a> ·
  <a href="#usage">Usage</a> ·
  <a href="#output">Output</a> ·
  <a href="#configuration">Configuration</a> ·
  <a href="#rules">Rules</a> ·
  <a href="#suppression">Suppression</a> ·
  <a href="#contributing">Contributing</a>
</p>

</div>

<div align="center">

<h2 id="why-serenity">Why Serenity?</h2>

<p>
  Serenity is designed for Go projects that want sharp defaults without a noisy
  feedback loop. It reports issues with enough context to fix them immediately,
  limits output when asked, and can apply selected rewrites directly to source
  files.
</p>

<table align="center">
  <tr>
    <th>Area</th>
    <th>What Serenity does</th>
  </tr>
  <tr>
    <td><strong>Signal</strong></td>
    <td>Runs explicit rule groups with severity levels and max issue limits.</td>
  </tr>
  <tr>
    <td><strong>Speed</strong></td>
    <td>Uses concurrent package analysis and an optional cache, with or without an issue limit. The number of threads never changes the result.</td>
  </tr>
  <tr>
    <td><strong>Fixes</strong></td>
    <td>Marks fixable diagnostics and supports safe <code>--write</code> rewrites plus explicit <code>--unsafe</code> rewrites.</td>
  </tr>
  <tr>
    <td><strong>Config</strong></td>
    <td>Loads JSON, with comments, from the current tree, an explicit path, or <code>SERENITY_CONFIG_PATH</code>.</td>
  </tr>
  <tr>
    <td><strong>Output</strong></td>
    <td>Prints severity, rule name, numeric rule id, source location, a compact code frame and a human hint.</td>
  </tr>
</table>

<h2 id="installation">Installation</h2>

<p>
  Install the latest version with the Go toolchain:
</p>

</div>

```sh
go install github.com/serenitysz/serenity@latest
```

<div align="center">

<p>
  Or build it directly from the repository:
</p>

</div>

```sh
git clone https://github.com/serenitysz/serenity.git
cd serenity
go build -o serenity .
```

<div align="center">

<p>
  Release archives are produced with GoReleaser for Linux, macOS and Windows on
  <code>amd64</code> and <code>arm64</code>.
</p>

<h2 id="quick-start">Quick Start</h2>

</div>

```sh
# Create serenity.json with the recommended preset.
serenity init

# Check the current module.
serenity check ./...

# Apply safe automatic fixes.
serenity check --write ./...

# Apply safe fixes and explicitly allowed unsafe fixes.
serenity check --write --unsafe ./...
```

<div align="center">

<p>
  For an interactive setup that can choose the path and the strict preset, run:
</p>

</div>

```sh
serenity init --interactive
```

<div align="center">

<h2 id="usage">Usage</h2>

<table align="center">
  <tr>
    <th>Command</th>
    <th>Description</th>
  </tr>
  <tr>
    <td><code>serenity check [path...]</code></td>
    <td>Analyze one or more files or directories. Defaults to the current directory.</td>
  </tr>
  <tr>
    <td><code>serenity init</code></td>
    <td>Create a default <code>serenity.json</code> configuration.</td>
  </tr>
  <tr>
    <td><code>serenity init -i</code></td>
    <td>Interactively choose the config path and the strict preset.</td>
  </tr>
  <tr>
    <td><code>serenity status</code></td>
    <td>Print version, commit and platform, and check that the config is valid.</td>
  </tr>
  <tr>
    <td><code>serenity suppressions [path...]</code></td>
    <td>List the comments that suppress issues, with their scope and reason. Add <code>--rule</code> to see one rule, or <code>-f json</code> for scripts.</td>
  </tr>
  <tr>
    <td><code>serenity cache dir</code></td>
    <td>Print the directory of the lint cache.</td>
  </tr>
  <tr>
    <td><code>serenity cache info</code></td>
    <td>Print the size of the cache and what it holds. Add <code>-f json</code> for scripts.</td>
  </tr>
  <tr>
    <td><code>serenity cache clean [path...]</code></td>
    <td>Remove the whole cache, or only the packages at or below some directories. Add <code>--dry-run</code> to only see what would go.</td>
  </tr>
  <tr>
    <td><code>serenity docs</code></td>
    <td>Open the Serenity documentation site in the default browser.</td>
  </tr>
  <tr>
    <td><code>serenity update [version]</code></td>
    <td>Replace the binary with the latest release, or with the version given, after checking its checksum. <code>--check</code> only tells whether there is a newer one. With Homebrew, <code>go install</code> or <code>go tool</code>, it prints the command to run instead.</td>
  </tr>
</table>

<h3>Common flags</h3>

<table align="center">
  <tr>
    <th>Flag</th>
    <th>Scope</th>
    <th>Description</th>
  </tr>
  <tr>
    <td><code>--config path</code></td>
    <td>global/check</td>
    <td>Load a specific config file instead of auto-discovery.</td>
  </tr>
  <tr>
    <td><code>--no-color</code></td>
    <td>global</td>
    <td>Disable ANSI colors in output.</td>
  </tr>
  <tr>
    <td><code>--verbose</code></td>
    <td>global</td>
    <td>Enable additional diagnostics where supported.</td>
  </tr>
  <tr>
    <td><code>--max-issues n</code></td>
    <td>check</td>
    <td>Report only the first <code>n</code> issues, by path and then by position. <code>0</code> means unlimited.</td>
  </tr>
  <tr>
    <td><code>--max-file-size bytes</code></td>
    <td>check</td>
    <td>Skip files larger than the provided byte limit.</td>
  </tr>
  <tr>
    <td><code>--write</code></td>
    <td>check</td>
    <td>Apply safe automatic fixes and format changed files.</td>
  </tr>
  <tr>
    <td><code>--unsafe</code></td>
    <td>check</td>
    <td>Allow unsafe fixes. Must be used with <code>--write</code>.</td>
  </tr>
  <tr>
    <td><code>-f, --format fmt[=file]</code></td>
    <td>check</td>
    <td>Output format: <code>pretty</code>, <code>concise</code>, <code>json</code>, <code>sarif</code> or <code>github</code>. Repeatable. See <a href="#output">Output</a>.</td>
  </tr>
  <tr>
    <td><code>--fail-on level</code></td>
    <td>check</td>
    <td>Lowest severity that exits with <code>1</code>: <code>error</code>, <code>warn</code> (default), <code>info</code> or <code>never</code>.</td>
  </tr>
</table>

<h2 id="output">Output</h2>

<p>
  <code>serenity check</code> lints once and can write the result in several
  formats in the same run. Issues are always sorted by path, line, column and
  rule, so the output is stable across runs.
</p>

<table align="center">
  <tr>
    <th>Format</th>
    <th>Stream</th>
    <th>Use it for</th>
  </tr>
  <tr>
    <td><code>pretty</code></td>
    <td>stderr</td>
    <td>The default. Code frame, hint and summary for people in a terminal.</td>
  </tr>
  <tr>
    <td><code>concise</code></td>
    <td>stdout</td>
    <td>One <code>path:line:col: severity rule: message</code> line per issue, for editors, <code>grep</code> and agents on a token budget.</td>
  </tr>
  <tr>
    <td><code>json</code></td>
    <td>stdout</td>
    <td>One JSON document with every diagnostic and a summary, for scripts and coding agents.</td>
  </tr>
  <tr>
    <td><code>sarif</code></td>
    <td>stdout</td>
    <td>SARIF 2.1.0 for GitHub code scanning and other SARIF viewers.</td>
  </tr>
  <tr>
    <td><code>github</code></td>
    <td>stdout</td>
    <td>GitHub Actions annotations on the pull request diff.</td>
  </tr>
</table>

<p>
  Add <code>=file</code> to write a format to a file instead of its stream.
  At most one format can use stdout. When no <code>--format</code> is given,
  Serenity reads <code>SERENITY_FORMAT</code> (comma-separated, same syntax).
  Colors turn off when stderr is not a terminal, and follow
  <code>NO_COLOR</code>, <code>FORCE_COLOR</code> and <code>--no-color</code>.
</p>

<p>
  In a terminal with hyperlinks, <code>pretty</code> and <code>concise</code> link
  each rule to its page and each path to the file. Set <code>SERENITY_EDITOR</code> to
  <code>vscode</code>, <code>cursor</code>, <code>zed</code> or <code>idea</code> to open
  files in that editor, at the line. <code>SERENITY_HYPERLINKS=0</code> turns links off
  and <code>1</code> turns them on.
</p>

</div>

```sh
# One line per issue.
serenity check -f concise ./...

# JSON for a script or an agent.
serenity check -f json ./... | jq '.diagnostics[] | select(.fix == "safe")'

# Annotations in the job log and a SARIF file for code scanning, from one run.
serenity check -f github -f sarif=serenity.sarif ./...

# Same, configured from the environment.
SERENITY_FORMAT=github,sarif=serenity.sarif serenity check ./...
```

<div align="center">

<h3>JSON document</h3>

<p>
  Fixed issues stay in the JSON with <code>"fix": "fixed"</code>; the other
  machine formats leave them out. Columns are 1-based bytes, as in
  <code>go vet</code>. <code>endColumn</code> appears only when the rule knows
  where the problem ends. <code>source</code> is the line's text, left out for
  lines over 1 KiB. <code>limitReached</code> means <code>--max-issues</code>
  may have cut the list. <code>fixPasses</code>, how many passes the fixes
  took, appears when something was fixed. <code>version</code> changes only when a field changes
  meaning or goes away.
</p>

</div>

```json
{"version":1,"serenity":"1.0.0","diagnostics":[
{"rule":"no-unwrapped-errors","id":2,"severity":"error","path":"api/user.go","line":42,"column":10,"message":"error value \"err\" in function \"Load\" should be wrapped before it is returned","fix":"unsafe","docs":"https://serenity-website-amber.vercel.app/docs/rules/no-unwrapped-errors","source":"\t\treturn err"},
{"rule":"no-magic-numbers","id":9,"severity":"warn","path":"api/user.go","line":57,"column":18,"message":"extract magic number \"3\" into a named constant in function \"Load\"","fix":"none","docs":"https://serenity-website-amber.vercel.app/docs/rules/no-magic-numbers","source":"\tfor i := 0; i < 3; i++ {"}
],"summary":{"total":2,"errors":1,"warnings":1,"infos":0,"fixable":0,"unsafeFixable":1,"fixed":0,"failOn":"warn","failed":true,"limitReached":false}}
```

<div align="center">

<p>
  When the run itself fails (bad flag, missing path, invalid config), the JSON
  output is still one document, and the message also goes to stderr:
</p>

</div>

```json
{"version":1,"serenity":"1.0.0","error":{"kind":"config","message":"config file \"x.json\" does not exist","hint":"run serenity init to create one, or drop --config to use the recommended preset"}}
```

<div align="center">

<p>
  <code>kind</code> is <code>usage</code>, <code>config</code> or
  <code>internal</code>. A SARIF output reports the same failure in
  <code>invocations[0].toolExecutionNotifications</code>. When the config has
  mistakes, <code>problems</code> lists them, each with <code>path</code>,
  <code>line</code>, <code>column</code>, <code>key</code>, <code>message</code>
  and, when there is one, a <code>suggestion</code> to write instead.
</p>

<h3>Coding agents</h3>

<p>
  Agents should run <code>serenity check -f json ./...</code> (or
  <code>-f concise</code> to save tokens), read <code>summary.failed</code> or
  the exit code, apply safe fixes with <code>serenity check --write ./...</code>,
  and edit the rest using <code>path</code>, <code>line</code> and
  <code>source</code>. Each diagnostic links its rule's documentation in
  <code>docs</code>.
</p>

<h2 id="configuration">Configuration</h2>

<p>
  Serenity auto-discovers one of these files from the current working directory
  upward:
</p>

<p>
  <code>serenity.json</code> · <code>serenity.jsonc</code>
</p>

<p>
  Both can have <code>//</code> and <code>/* */</code> comments and trailing
  commas. A folder with both files is a configuration error, and so is one with
  a <code>serenity.yaml</code>, <code>serenity.yml</code> or
  <code>serenity.toml</code>, which Serenity no longer reads.
</p>

<p>
  Discovery order can be bypassed with <code>--config</code> or with the
  <code>SERENITY_CONFIG_PATH</code> environment variable. If no config is found,
  Serenity runs with the generated default configuration and applies the
  recommended preset.
</p>

<h3>Minimal JSON config</h3>

<p>
  A key that you leave out keeps its default, so <code>{}</code> does the same
  as no config. The recommended preset, the cache and a limit of 20 issues are
  on until you turn them off.
</p>

</div>

```json
{
	"$schema": "https://serenity-website-amber.vercel.app/schema.json",
	"linter": {
		"rules": {
			"recommended": true
		}
	}
}
```

<div align="center">

<h3>Rule group config</h3>

<p>
  Rules are grouped by domain. A rule is a severity (<code>"error"</code>,
  <code>"warn"</code>, <code>"info"</code> or <code>"off"</code>), or an object
  when it has more settings, such as <code>max</code>, <code>pattern</code>,
  <code>packages</code>, <code>maxSize</code>, <code>maxUnnamedSameType</code>,
  <code>exclude</code> or <a href="#autofix"><code>fix</code></a>.
  <code>"off"</code> also turns off one rule of the recommended preset.
</p>

</div>

```json
{
	"linter": {
		"rules": {
			"recommended": false,
			"imports": {
				"noDotImports": "error",
				"redundantImportAlias": "warn",
				"disallowedPackages": {
					"severity": "warn",
					"packages": ["log", "log/slog"]
				}
			},
			"bestPractices": {
				"useContextInFirstParam": "warn",
				"useSliceCapacity": "warn",
				"noMagicNumbers": {
					"severity": "warn",
					"exclude": ["*_test.go"]
				}
			},
			"complexity": {
				"maxLineLength": { "severity": "warn", "max": 100 }
			}
		},
		"issues": { "max": 100 }
	},
	"go": {
		"exclude": ["internal/gen"]
	}
}
```

<div align="center">

<h3>Mistakes in the config</h3>

<p>
  An unknown key, a value of the wrong type or outside its list, a duplicate
  key and a pattern that can match nothing are errors (exit code
  <code>2</code>). All of them are reported at once, each with its position and,
  when Serenity can tell, what you meant:
</p>

</div>

```text
config error: 3 problems in the config file
  serenity.json:3:13: unknown value "warning" for linter.failOn; did you mean "warn"?
  serenity.json:5:20: unknown key "maxFuncLine"; did you mean "maxFuncLines"?
  serenity.json:5:43: "maxParams" goes in linter.rules.bestPractices
```

<div align="center">

<h3>Presets</h3>

<table align="center">
  <tr>
    <th>Preset</th>
    <th>How to enable</th>
    <th>Behavior</th>
  </tr>
  <tr>
    <td><strong>Recommended</strong></td>
    <td><code>"recommended": true</code> or <code>serenity init</code></td>
    <td>Turns on a balanced set of import, best-practice and complexity rules with a default max issue count.</td>
  </tr>
  <tr>
    <td><strong>Strict</strong></td>
    <td><code>serenity init --interactive</code> and answer yes to strict mode</td>
    <td>Creates an explicit config with stricter severities and lower limits for teams that want tighter gates.</td>
  </tr>
</table>

<h3>Skipped files</h3>

<p>
  <code>go.exclude</code> takes <code>.gitignore</code>-style patterns, relative
  to the config folder, of files that are not checked, even when the command
  line names them. <code>go.maxFileSize</code> skips larger files, in bytes.
</p>

<h3>Generated files</h3>

<p>
  Files with a <code>// Code generated ... DO NOT EDIT.</code> line before the
  <code>package</code> clause are skipped without being parsed. Set
  <code>go.generated</code> to <code>"lint"</code> to check them
  (<code>"skip"</code> is the default). Fixes are never written to them.
</p>

<h3>Performance config</h3>

<p>
  <code>performance.caching</code> enables the local lint cache. The cache is
  one file per project and configuration, and a new Serenity build starts it
  over. A file whose size and timestamps did not change is not opened again.
  Nothing removes old caches on its own: <code>serenity cache info</code> shows
  their size and <code>serenity cache clean</code> removes them.
  <code>performance.threads</code> overrides the default worker count, which
  otherwise follows <code>GOMAXPROCS</code>.
</p>

<h3>Failing the run</h3>

<p>
  <code>linter.failOn</code> sets the lowest severity that makes
  <code>serenity check</code> exit with <code>1</code>: <code>error</code>,
  <code>warn</code> (default), <code>info</code> or <code>never</code>. Issues
  fixed by <code>--write</code> never fail the run. <code>--fail-on</code>
  overrides it for one run.
</p>

</div>

```json
{
	"linter": {
		"failOn": "error"
	}
}
```

<div align="center">

<h2 id="rules">Rules</h2>

<p>
  The table below lists the rules wired into the current runner. The names match
  CLI output and suppression comments.
</p>

<table align="center">
  <tr>
    <th>Group</th>
    <th>Config key</th>
    <th>Rule name</th>
    <th>Fix support</th>
  </tr>
  <tr>
    <td>Errors</td>
    <td><code>errorStringFormat</code></td>
    <td><code>use-error-string-format</code></td>
    <td>Safe</td>
  </tr>
  <tr>
    <td>Errors</td>
    <td><code>errorNotWrapped</code></td>
    <td><code>no-unwrapped-errors</code></td>
    <td>Unsafe</td>
  </tr>
  <tr>
    <td>Imports</td>
    <td><code>noDotImports</code></td>
    <td><code>no-dot-imports</code></td>
    <td>No</td>
  </tr>
  <tr>
    <td>Imports</td>
    <td><code>disallowedPackages</code></td>
    <td><code>no-restricted-imports</code></td>
    <td>No</td>
  </tr>
  <tr>
    <td>Imports</td>
    <td><code>redundantImportAlias</code></td>
    <td><code>no-redundant-import-alias</code></td>
    <td>Safe</td>
  </tr>
  <tr>
    <td>Best practices</td>
    <td><code>maxParams</code></td>
    <td><code>max-params</code></td>
    <td>No</td>
  </tr>
  <tr>
    <td>Best practices</td>
    <td><code>useContextInFirstParam</code></td>
    <td><code>use-context-first</code></td>
    <td>Unsafe</td>
  </tr>
  <tr>
    <td>Best practices</td>
    <td><code>avoidEmptyStructs</code></td>
    <td><code>no-empty-structs</code></td>
    <td>No</td>
  </tr>
  <tr>
    <td>Best practices</td>
    <td><code>noMagicNumbers</code></td>
    <td><code>no-magic-numbers</code></td>
    <td>No</td>
  </tr>
  <tr>
    <td>Best practices</td>
    <td><code>alwaysPreferConst</code></td>
    <td><code>use-const</code></td>
    <td>No</td>
  </tr>
  <tr>
    <td>Best practices</td>
    <td><code>noDeferInLoop</code></td>
    <td><code>no-defer-in-loop</code></td>
    <td>No</td>
  </tr>
  <tr>
    <td>Best practices</td>
    <td><code>useSliceCapacity</code></td>
    <td><code>use-slice-capacity</code></td>
    <td>Safe</td>
  </tr>
  <tr>
    <td>Best practices</td>
    <td><code>noBareReturns</code></td>
    <td><code>no-bare-returns</code></td>
    <td>No</td>
  </tr>
  <tr>
    <td>Best practices</td>
    <td><code>getMustReturnValue</code></td>
    <td><code>use-getter-return</code></td>
    <td>No</td>
  </tr>
  <tr>
    <td>Correctness</td>
    <td><code>emptyBlock</code></td>
    <td><code>no-empty-blocks</code></td>
    <td>No</td>
  </tr>
  <tr>
    <td>Correctness</td>
    <td><code>ambiguousReturns</code></td>
    <td><code>no-ambiguous-returns</code></td>
    <td>No</td>
  </tr>
  <tr>
    <td>Correctness</td>
    <td><code>boolLiteralExpressions</code></td>
    <td><code>no-bool-literal-compare</code></td>
    <td>Safe; unsafe when the operand may not be a <code>bool</code></td>
  </tr>
  <tr>
    <td>Complexity</td>
    <td><code>maxFuncLines</code></td>
    <td><code>max-func-lines</code></td>
    <td>No</td>
  </tr>
  <tr>
    <td>Complexity</td>
    <td><code>maxLineLength</code></td>
    <td><code>max-line-length</code></td>
    <td>No</td>
  </tr>
  <tr>
    <td>Naming</td>
    <td><code>receiverNames</code></td>
    <td><code>max-receiver-name-length</code></td>
    <td>No</td>
  </tr>
  <tr>
    <td>Naming</td>
    <td><code>exportedIdentifiers</code></td>
    <td><code>use-exported-name-pattern</code></td>
    <td>No</td>
  </tr>
  <tr>
    <td>Naming</td>
    <td><code>importedIdentifiers</code></td>
    <td><code>use-import-alias-pattern</code></td>
    <td>No</td>
  </tr>
  <tr>
    <td>Style</td>
    <td><code>preferIncDec</code></td>
    <td><code>use-inc-dec</code></td>
    <td>Safe</td>
  </tr>
</table>

<h2 id="autofix">Autofix</h2>

<p>
  A check changes files only with <code>--write</code>. Serenity separates safe
  and unsafe rewrites: <code>--write</code> applies the safe ones, and
  <code>--write --unsafe</code> applies both.
</p>

<p>
  A fix replaces only the code it is about: the rest of the file, its comments
  and its line breaks stay as they are. A file formatted with
  <code>gofmt</code> stays formatted. Serenity applies fixes until none is
  left, up to 10 passes, and does not offer one that would drop a comment.
</p>

<table align="center">
  <tr>
    <th>Mode</th>
    <th>Command</th>
    <th>Effect</th>
  </tr>
  <tr>
    <td>Report only</td>
    <td><code>serenity check</code></td>
    <td>Shows diagnostics and marks fixable issues.</td>
  </tr>
  <tr>
    <td>Safe rewrite</td>
    <td><code>serenity check --write</code></td>
    <td>Applies safe fixes. The rest of each file stays as it is.</td>
  </tr>
  <tr>
    <td>Unsafe rewrite</td>
    <td><code>serenity check --write --unsafe</code></td>
    <td>Also applies fixes that can change public signatures or call contracts.</td>
  </tr>
</table>

<p>
  <code>fix</code> changes that for one rule. With <code>"safe"</code>,
  <code>--write</code> applies all its fixes. With <code>"unsafe"</code>, all of
  them need <code>--unsafe</code> too. With <code>"none"</code>, its issues are
  only reported. The labels, the counts and the <code>fix</code> field of the
  JSON output follow the config.
</p>

</div>

```json
{
	"linter": {
		"rules": {
			"errors": {
				"errorStringFormat": { "severity": "warn", "fix": "unsafe" },
				"errorNotWrapped": { "severity": "warn", "fix": "none" }
			},
			"bestPractices": {
				"useSliceCapacity": { "fix": "safe" }
			}
		}
	}
}
```

<div align="center">

<h2 id="suppression">Suppression</h2>

<p>
  A comment turns a rule off where it does not fit. It has the name of the rule,
  a colon and the reason. Separate several rules with commas.
</p>

</div>

```go
// @serenity-ignore-file no-dot-imports: the test DSL reads better without a prefix
package fixture

const port = 8080 // @serenity-ignore no-magic-numbers: part of the protocol

// @serenity-ignore max-func-lines, max-params: one case per opcode
func decode(op byte, a, b, c, d, e int) int {
	// ...
}

// @serenity-ignore-start no-magic-numbers: table from RFC 1951
var lengths = []int{3, 4, 5, 6, 7, 8, 9, 10}
var extra = []int{0, 0, 0, 0, 1, 1, 2, 2}
// @serenity-ignore-end
```

<div align="center">

<table>
  <tr>
    <th>Comment</th>
    <th>Covers</th>
  </tr>
  <tr>
    <td><code>@serenity-ignore</code> at the end of a line</td>
    <td>That line.</td>
  </tr>
  <tr>
    <td><code>@serenity-ignore</code> above code</td>
    <td>The whole declaration, statement or element below it.</td>
  </tr>
  <tr>
    <td><code>@serenity-ignore-start</code> and <code>@serenity-ignore-end</code></td>
    <td>The lines between them. The end can name the rules that it closes.</td>
  </tr>
  <tr>
    <td><code>@serenity-ignore-file</code> before <code>package</code></td>
    <td>The whole file. To skip every rule in a file, use <code>go.exclude</code> in the config.</td>
  </tr>
</table>

<p>
  Comments are checked too. <code>invalid-suppression</code> warns about an unknown
  rule, a missing reason, a range without its end or a comment in the wrong place,
  and says how to fix it. <code>unused-suppression</code> warns about a comment that
  hides nothing. <code>serenity suppressions</code> lists them all, and the summary of
  <code>serenity check</code> counts the issues they hide.
</p>

<h2 id="ci">CI</h2>

<p>
  Serenity works well as a focused CI gate. A minimal GitHub Actions job can
  install the CLI and run it against the repository:
</p>

</div>

```yaml
name: Serenity

on:
  pull_request:
  push:

jobs:
  lint:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: stable
      - run: go install github.com/serenitysz/serenity@latest
      - run: serenity check -f github ./...
```

<div align="center">

<p>
  <code>-f github</code> turns each issue into an annotation on the pull
  request. To also send results to GitHub code scanning, write SARIF in the
  same run and upload it:
</p>

</div>

```yaml
    permissions:
      contents: read
      security-events: write
    steps:
      # ...checkout, setup-go and install as above
      - run: serenity check -f github -f sarif=serenity.sarif ./...
      - if: always()
        uses: github/codeql-action/upload-sarif@v3
        with:
          sarif_file: serenity.sarif
          category: serenity
```

<div align="center">

<h2 id="exit-codes">Exit Codes</h2>

<table align="center">
  <tr>
    <th>Code</th>
    <th>Meaning</th>
  </tr>
  <tr>
    <td><code>0</code></td>
    <td>No issues at or above <code>--fail-on</code>; command completed.</td>
  </tr>
  <tr>
    <td><code>1</code></td>
    <td>Issues at or above <code>--fail-on</code> (default <code>warn</code>).</td>
  </tr>
  <tr>
    <td><code>2</code></td>
    <td>Usage or configuration error: unknown flag or format, missing path, invalid config file.</td>
  </tr>
  <tr>
    <td><code>3</code></td>
    <td>Internal error inside Serenity.</td>
  </tr>
</table>

<h2 id="development">Development</h2>

</div>

```sh
go test ./...
gofmt -w .
go run . check ./...
```

<div align="center">

<p>
  The repository uses Go tests for the linter, config loading, output rendering,
  exception handling and rule messages. Release artifacts are built through the
  release workflow and GoReleaser configuration in this repository.
</p>

<h2 id="contributing">Contributing</h2>

<p>
  Contributions are welcome. Please read
  <a href="CONTRIBUTING.md">CONTRIBUTING.md</a> before opening a pull request,
  and use the issue templates for bug reports or feature requests.
</p>

<p>
  Security reports should follow <a href="SECURITY.md">SECURITY.md</a>.
</p>

<h2 id="license">License</h2>

<p>
  Serenity is released under the <a href="LICENSE">MIT License</a>.
</p>

</div>
