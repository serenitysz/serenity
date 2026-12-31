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
    <td>Starts from a small set of rules that most projects want. Each rule has its own severity, and a run has a limit of issues.</td>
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
    <td>Loads JSON, with comments, from the current tree, an explicit path, or <code>SERENITY_CONFIG_PATH</code>. A config can extend others.</td>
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
  The <a href="https://github.com/serenitysz/serenity/releases">releases</a> have archives
  for Linux, macOS and Windows, on <code>amd64</code> and <code>arm64</code>. To see where
  one was built, run
  <code>gh attestation verify &lt;archive&gt; -R serenitysz/serenity</code>.
</p>

<h2 id="quick-start">Quick Start</h2>

</div>

```sh
# Create serenity.json with the recommended preset.
serenity init

# Or create it from a config of Revive or golangci-lint.
serenity migrate

# Check this folder and all the ones in it, other modules too.
serenity check ./...

# Apply safe automatic fixes.
serenity check --write ./...

# Apply safe fixes and explicitly allowed unsafe fixes.
serenity check --write --unsafe ./...

# Report only the issues that this branch adds.
serenity check --changed
```

<div align="center">

<p>
  To know why something is an issue, and what makes it one here:
</p>

</div>

```sh
# What a rule does, what its fix needs, how to set it and how to ignore it.
serenity explain max-params

# Every setting and rule that applies, and the line of the config that sets it.
serenity config

# The same for one file, with the overrides that cover it.
serenity config internal/api/handler.go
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
    <td>Create <code>serenity.json</code>. <code>--preset</code> picks <code>recommended</code> (the default), <code>strict</code>, <code>all</code> or <code>none</code>, <code>-o</code> another file, <code>--force</code> overwrites it, and <code>-i</code> asks for each. In a folder below another config of the repository, the new one <a href="#extends">extends</a> it, unless there is a <code>--preset</code>.</td>
  </tr>
  <tr>
    <td><code>serenity migrate [linter]</code></td>
    <td>Create <code>serenity.json</code> from the config of <code>revive</code> or <code>golangci</code>, and say what is not the same. See <a href="#migrate">From Revive or golangci-lint</a>.</td>
  </tr>
  <tr>
    <td><code>serenity config [file]</code></td>
    <td>Show every setting and rule that applies, and where it comes from: for the project, or for one file. <code>-f json</code> prints a <code>serenity.json</code> that says the same.</td>
  </tr>
  <tr>
    <td><code>serenity explain [rule...]</code></td>
    <td>Say what a rule does, with wrong and right code, how to set it and how to ignore it. It also takes the name of a rule of Revive or golangci-lint. Without a rule it lists all of them. Add <code>-f json</code> for scripts and agents.</td>
  </tr>
  <tr>
    <td><code>serenity schema</code></td>
    <td>Print the JSON Schema of the config.</td>
  </tr>
  <tr>
    <td><code>serenity status</code></td>
    <td>Print version, commit and platform, whether the config is valid, and whether its <code>$schema</code> is of another version.</td>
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
    <td>Use this config for all the files, instead of the <a href="#configuration">closest one</a> to each.</td>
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
    <td><code>--changed</code></td>
    <td>check</td>
    <td>Report only the issues that this branch adds. See <a href="#changed">Only new issues</a>.</td>
  </tr>
  <tr>
    <td><code>--since ref</code></td>
    <td>check</td>
    <td>Same as <code>--changed</code>, compared with another branch or commit.</td>
  </tr>
  <tr>
    <td><code>--staged</code></td>
    <td>check</td>
    <td>Report only the issues that the next commit adds. See <a href="#hooks">Before a commit</a>.</td>
  </tr>
  <tr>
    <td><code>--max-issues n</code></td>
    <td>check</td>
    <td>Report only the first <code>n</code> issues, by path and then by position. <code>0</code> means unlimited. The default is <code>issues.max</code>. A run with <code>--write</code> has no limit.</td>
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
    <td>Output format: <code>pretty</code>, <code>concise</code>, <code>json</code>, <code>sarif</code>, <code>github</code> or <code>markdown</code>. Repeatable. See <a href="#output">Output</a>.</td>
  </tr>
  <tr>
    <td><code>--fail-on level</code></td>
    <td>check</td>
    <td>Lowest severity that exits with <code>1</code>: <code>error</code>, <code>warn</code> (default), <code>info</code> or <code>never</code>. Issues fixed by <code>--write</code> never fail a run.</td>
  </tr>
  <tr>
    <td><code>--threads n</code></td>
    <td>check</td>
    <td>Use at most <code>n</code> threads instead of one for each CPU.</td>
  </tr>
</table>

<h3 id="migrate">From Revive or golangci-lint</h3>

<p>
  <code>serenity migrate</code> reads the <code>revive.toml</code> or the
  <code>.golangci.yml</code> of a project, of version 1 or 2, and creates a config that
  turns on what that one does, with the same limits and for the same files. It says
  what is not the same here and which rules only the other linter has, and it leaves
  the other config as it is.
</p>

</div>

```sh
# Create serenity.json, or only say what it would have.
serenity migrate
serenity migrate --dry-run

# And turn on the rules that most projects want.
serenity migrate --preset recommended

# Also replace the comments that hide issues: right away, or later on.
serenity migrate --comments

# The rule here that does what one of another linter does.
serenity explain argument-limit
```

<div align="center">

<table align="center">
  <tr>
    <th>Flag</th>
    <th>Description</th>
  </tr>
  <tr>
    <td><code>--path file</code></td>
    <td>Config to read. Without it, that is the one in the current folder, or in the closest one above it of the repository.</td>
  </tr>
  <tr>
    <td><code>-o, --output file</code></td>
    <td>File to create, next to the other config by default, or <code>-</code> to print it.</td>
  </tr>
  <tr>
    <td><code>--preset name</code></td>
    <td>Rules to add the migrated ones to: <code>none</code> (default), <code>recommended</code>, <code>strict</code> or <code>all</code>. What the other config turns off by its name stays off.</td>
  </tr>
  <tr>
    <td><code>--similar</code></td>
    <td>Also turn on the rules that only do something close to <code>wrapcheck</code>, <code>prealloc</code> and the check <code>unnamedResult</code> of <code>gocritic</code>.</td>
  </tr>
  <tr>
    <td><code>--comments</code></td>
    <td>Also replace the <code>//nolint</code> and <code>//revive:disable</code> comments, in the current folder and below. If there is a <code>serenity.json</code> already, only they change.</td>
  </tr>
  <tr>
    <td><code>--dry-run</code></td>
    <td>Only say what it would do.</td>
  </tr>
  <tr>
    <td><code>--force</code></td>
    <td>Overwrite the file if there is one.</td>
  </tr>
  <tr>
    <td><code>-f json</code></td>
    <td>Print the config and the report as one JSON document, for scripts and agents.</td>
  </tr>
</table>

<p>
  Some limits have another number and give the same result: the 60 lines of
  <code>funlen</code> are <code>62</code> here, as Serenity also counts the first and the
  last line of a function. Excluded paths are regular expressions there and
  <code>.gitignore</code>-style patterns here, so each one is only taken over when it
  matches the same files of your project.
</p>

<h3 id="changed">Only new issues</h3>

<p>
  In a project that already has issues, <code>--changed</code> reports only those
  that your branch adds, and only they make the command fail. It compares the files
  as they are now, with the work not committed yet and the files that git does not
  track, with the commit where the branch left the default branch of
  <code>origin</code>, or <code>git.base</code>.
</p>

</div>

```sh
# What the branch adds.
serenity check --changed

# Against another branch, or only the work not committed yet.
serenity check --since origin/develop
serenity check --since HEAD

# Fix the new issues and leave the old ones alone.
serenity check --changed --write
```

<div align="center">

<p>
  An issue is new when the package did not have it before. A function that passes
  its limit counts, even when the line that is reported did not change, and one that
  was over it already does not, even when that line did. Code that moves inside its
  package, or that gets another indentation, brings nothing new, and neither does a
  merge. When git cannot tell, such as in a shallow clone without that commit, the
  command exits with <code>2</code> and says what to do.
</p>

<h3 id="hooks">Before a commit</h3>

<p>
  <code>--staged</code> checks the code of the next commit: what git has staged, even
  when the files on the disk have changed again. It reports only the issues that the
  commit adds, and it never writes. As a git hook, in
  <code>.git/hooks/pre-commit</code>:
</p>

</div>

```sh
#!/bin/sh
exec serenity check --staged
```

<div align="center">

<p>
  The command is the same in <a href="https://typicode.github.io/husky/">husky</a> and
  <a href="https://lefthook.dev">lefthook</a>. For
  <a href="https://pre-commit.com">pre-commit</a>, this repository has the hook, which
  builds Serenity itself:
</p>

</div>

```yaml
repos:
  - repo: https://github.com/serenitysz/serenity
    rev: v0.1.0-alpha.3
    hooks:
      - id: serenity
```

<div align="center">

<p>
  To fix what a hook reports, run <code>serenity check --write --since HEAD</code> and
  stage the files again.
</p>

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
    <td>The default. Code frame, hint, a short preview of each fix and a summary for people in a terminal.</td>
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
  <tr>
    <td><code>markdown</code></td>
    <td>stdout</td>
    <td>The counts and a table with a row per issue, for a comment or a page.</td>
  </tr>
</table>

<p>
  Add <code>=file</code> to write a format to a file instead of its stream.
  At most one format can use stdout. When no <code>--format</code> is given,
  Serenity reads <code>SERENITY_FORMAT</code> (comma-separated, same syntax).
  Without that too, it writes <code>pretty</code>, plus
  <a href="#ci">annotations and a table</a> in GitHub Actions. Colors turn off when
  stderr is not a terminal, and follow <code>NO_COLOR</code>, <code>FORCE_COLOR</code>
  and <code>--no-color</code>.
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
  took, appears when something was fixed. With <code>--changed</code>,
  <code>--since</code> or <code>--staged</code>, <code>changes</code> has the name and the
  commit that the code was compared with, and how many changed <code>files</code> were
  checked.
  <code>version</code> changes only when a field changes meaning or goes away.
</p>

<p>
  A diagnostic with a <code>safe</code> or <code>unsafe</code> fix has
  <code>edits</code> in source order. Each replaces the bytes from
  <code>start</code> up to, but excluding, <code>end</code> with <code>text</code>.
  Line and byte column start at 1. Byte offset starts at 0 in the file as checked.
  In SARIF the same edits are the replacements of one fix, with UTF-16 columns.
  The edits describe the rule's changes. After applying them, <code>--write</code>
  also removes imports left unused by the fix and runs <code>gofmt</code> if
  the file was formatted before. Do the same when applying edits by hand.
</p>

</div>

```json
{"version":1,"serenity":"1.2.3","diagnostics":[
{"rule":"max-line-length","id":21,"severity":"error","path":"api/load.go","line":7,"column":51,"endColumn":55,"message":"line has 54 characters; limit is 50","fix":"none","docs":"https://serenity-website-amber.vercel.app/docs/rules/max-line-length","source":"// Load returns the thing that has an ID, or an error."},
{"rule":"use-context-first","id":7,"severity":"warn","path":"api/load.go","line":8,"column":19,"message":"parameter \"ctx\" in function \"Load\" has type context.Context and must be the first parameter","fix":"unsafe","docs":"https://serenity-website-amber.vercel.app/docs/rules/use-context-first","source":"func Load(id int, ctx context.Context) error {","edits":[{"start":{"line":8,"column":11,"offset":111},"end":{"line":8,"column":38,"offset":138},"text":"ctx context.Context, id int"}]},
{"rule":"use-inc-dec","id":27,"severity":"info","path":"api/load.go","line":9,"column":2,"message":"use ++ or -- instead of += 1 or -= 1 for \"calls\" in function \"Load\"","fix":"safe","docs":"https://serenity-website-amber.vercel.app/docs/rules/use-inc-dec","source":"\tcalls += 1","edits":[{"start":{"line":9,"column":7,"offset":154},"end":{"line":9,"column":12,"offset":159},"text":"++"}]}
],"summary":{"total":3,"errors":1,"warnings":1,"infos":1,"fixable":1,"unsafeFixable":1,"fixed":0,"suppressed":0,"failOn":"warn","failed":true,"limitReached":false}}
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
  and, when there is one, a <code>suggestion</code> to write instead. A folder that cannot
  be read is there too, with a <code>path</code> and a <code>message</code>. If all of them
  are about folders <a href="#monorepos">below</a>, the document has the diagnostics and the
  <code>summary</code> of the rest too, and then the <code>error</code>.
</p>

<h3>Coding agents</h3>

<p>
  Agents should run <code>serenity check -f json ./...</code> (or
  <code>-f concise</code> to save tokens), read <code>summary.failed</code> or
  the exit code, apply safe fixes with <code>serenity check --write ./...</code>,
  and edit the rest using <code>path</code>, <code>line</code> and
  <code>source</code>. Use <code>edits</code> to preview a fix without writing the file.
  To apply a single fix, use all its edits from last to first so the offsets stay
  valid. Check again before applying another fix, as two fixes can overlap.
  With <code>--changed</code>, they only get the issues of their
  own work, and not those that the project already had. Each diagnostic links its rule's documentation in
  <code>docs</code>, and <code>serenity explain -f json &lt;rule&gt;</code> has what
  they need to know of it without the network.
</p>

<h2 id="configuration">Configuration</h2>

<p>
  The config of a file is the closest one to it, in its folder or in one above:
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
  With <code>--config</code>, or the <code>SERENITY_CONFIG_PATH</code> environment
  variable, there is only that one, for all the files. Without any config, Serenity uses
  the recommended preset.
</p>

<h3>Format</h3>

<p>
  A config has a block for each subject. What you leave out keeps its default, so
  <code>{}</code> does the same as no config.
</p>

</div>

```json
{
	"$schema": "https://serenity-website-amber.vercel.app/schema.json",
	"linter": {
		"preset": "recommended",
		"rules": {
			"use-const": "off",
			"max-params": 4,
			"max-func-lines": { "severity": "error", "max": 60 }
		},
		"overrides": [
			{ "files": ["*_test.go"], "rules": { "max-func-lines": "off" } }
		]
	},
	"files": { "exclude": ["internal/gen"] },
	"issues": { "max": 100, "failOn": "error" }
}
```

<div align="center">

<table align="center">
  <tr>
    <th>Key</th>
    <th>Default</th>
    <th>What it does</th>
  </tr>
  <tr>
    <td><code>extends</code></td>
    <td></td>
    <td>Other configs that this one goes <a href="#extends">on top of</a>: a path, or a list of them.</td>
  </tr>
  <tr>
    <td><code>linter.preset</code></td>
    <td><code>"recommended"</code></td>
    <td>The rules to start from: <code>"recommended"</code>, <code>"strict"</code>, <code>"all"</code> or <code>"none"</code>.</td>
  </tr>
  <tr>
    <td><code>linter.rules</code></td>
    <td></td>
    <td>Rules on top of the preset, by name.</td>
  </tr>
  <tr>
    <td><code>linter.overrides</code></td>
    <td></td>
    <td>Other rules for some files.</td>
  </tr>
  <tr>
    <td><code>files.exclude</code></td>
    <td></td>
    <td><code>.gitignore</code>-style patterns, relative to the config folder, of files that are not checked, even when the command line names them. There is no <code>!</code> and no <code>{a,b}</code> in them.</td>
  </tr>
  <tr>
    <td><code>files.maxSize</code></td>
    <td><code>0</code></td>
    <td>Skip larger files, in bytes. <code>0</code> means no limit.</td>
  </tr>
  <tr>
    <td><code>files.generated</code></td>
    <td><code>"skip"</code></td>
    <td>Whether files with a <code>// Code generated ... DO NOT EDIT.</code> line are checked: <code>"skip"</code> or <code>"lint"</code>. Fixes are never written to them.</td>
  </tr>
  <tr>
    <td><code>issues.max</code></td>
    <td><code>20</code></td>
    <td>Report only the first issues. <code>0</code> means no limit, which is the default in GitHub Actions.</td>
  </tr>
  <tr>
    <td><code>issues.failOn</code></td>
    <td><code>"warn"</code></td>
    <td>The lowest severity that makes <code>serenity check</code> exit with <code>1</code>: <code>"error"</code>, <code>"warn"</code>, <code>"info"</code> or <code>"never"</code>.</td>
  </tr>
  <tr>
    <td><code>git.base</code></td>
    <td></td>
    <td>The branch that <code>--changed</code> compares with, such as <code>"origin/develop"</code>. Without it, that is the default branch of <code>origin</code>.</td>
  </tr>
  <tr>
    <td><code>cache.use</code></td>
    <td></td>
    <td><code>false</code> turns off the cache.</td>
  </tr>
</table>

<p>
  What a config has is on, so no key turns it on. <code>"use": false</code> turns
  a block, an override or a rule off without deleting it.
</p>

<h3>Schema</h3>

<p>
  Editors complete the config and check it with the JSON Schema that
  <code>$schema</code> names. Each version of Serenity has its own, at
  <code>https://serenity-website-amber.vercel.app/v1.9.3/schema.json</code>, and
  <code>/schema.json</code> is the newest one. <code>serenity init</code> writes the
  one of its version. After an update, <code>serenity status</code> and
  <code>serenity update</code> say which line to change.
</p>

<h3>Rules in the config</h3>

<p>
  A rule is a severity (<code>"error"</code>, <code>"warn"</code>,
  <code>"info"</code> or <code>"off"</code>), a number when it has a limit, or an
  object with <code>severity</code>, <a href="#autofix"><code>fix</code></a> and
  the options of the rule, such as <code>max</code> and <code>allow</code>. What the
  object leaves out comes from the preset or, when the preset does not have the
  rule, from the defaults: the severity is <code>"warn"</code>, and the options are in
  the <a href="#rules">list of rules</a>.
</p>

<p>
  <code>packages</code> is a list, or an object that says what to use instead of each
  one. As in <code>go build</code>, <code>/...</code> stands for a package and those
  below it.
</p>

</div>

```json
{
	"linter": {
		"rules": {
			"no-restricted-imports": { "packages": { "log": "use log/slog", "github.com/pkg/errors/...": "use errors" } },
			"no-bare-returns": { "max": 30 },
			"no-magic-numbers": { "allow": [2, 10, 100] }
		}
	}
}
```

<div align="center">

<h3>Rules for some files</h3>

<p>
  An override changes the rules of the files that one of its patterns matches. The
  patterns are like those of <code>files.exclude</code>. When several overrides
  match a file, they apply in order, one key at a time. An override also turns on
  the rules that it mentions, unless it says <code>"off"</code>.
</p>

</div>

```json
{
	"linter": {
		"overrides": [
			{ "files": ["*_test.go"], "rules": { "max-params": "off" } },
			{ "files": ["internal/api/**"], "rules": { "no-unwrapped-errors": "error", "max-params": 3 } }
		]
	}
}
```

<div align="center">

<h3 id="extends">A config on top of others</h3>

<p>
  <code>extends</code> has the path of another config, from the folder of the file that
  names it, or a list of paths. The file goes on top of what it extends, key by key and
  rule by rule. In a list, each one goes on top of the one before it.
</p>

</div>

```json
{
	"extends": "../../serenity.json",
	"linter": { "rules": { "max-params": 3 } },
	"files": { "exclude": ["/internal/mocks"] }
}
```

<div align="center">

<p>
  The two lists, <code>files.exclude</code> and <code>linter.overrides</code>, add up:
  first those of the other config, then those of the file. A pattern starts from the
  folder of the file that has it, so <code>internal/gen</code> in the config of the root
  is always that of the root. When that folder is not above the code, as with
  <code>../shared/go.json</code>, the pattern would match nothing, which is an error:
  <code>**/internal/gen</code> works everywhere.
</p>

<p>
  <code>serenity config</code> shows the file and the line that each value comes from.
</p>

<h3 id="monorepos">Monorepos</h3>

<p>
  <code>./...</code> goes into every folder, also into those that are another Go module,
  with or without a <code>go.work</code>. Any of them can have a config of its own, which
  is for the files there and below, wherever you run Serenity:
</p>

</div>

```text
serenity.json                 # for all that has no config of its own
services/api/serenity.json    # { "extends": "../../serenity.json", ... }
services/api/api.go           # goes by services/api/serenity.json
services/web/web.go           # goes by serenity.json
```

<div align="center">

<p>
  A config has nothing of the one above it, unless it <a href="#extends">extends</a> it:
  <code>serenity init</code> in a folder below another config writes one that does. What
  <code>files.exclude</code> leaves out is not checked, even where there is another config.
</p>

<p>
  What is about the whole run comes from the config of the folder where it starts:
  <code>issues.max</code>, <code>issues.failOn</code> and <code>git.base</code>.
</p>

<p>
  If the config in a folder has a mistake, or the folder cannot be read, nothing in it is
  checked. The rest is, and then the run says what is wrong and exits with <code>2</code>.
</p>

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
  serenity.json:3:13: unknown value "stric" for linter.preset; did you mean "strict"?
  serenity.json:4:3: "max-params" goes in linter.rules
  serenity.json:5:14: unknown rule "max-func-line"; did you mean "max-func-lines"?
```

<div align="center">

<h3>Presets</h3>

<table align="center">
  <tr>
    <th>Preset</th>
    <th>What it has</th>
  </tr>
  <tr>
    <td><code>"recommended"</code></td>
    <td>The rules that most projects want. It is the default. The <a href="#rules">list of rules</a> has its severities.</td>
  </tr>
  <tr>
    <td><code>"strict"</code></td>
    <td>Those and the ones that find more bugs, simplify code and keep names as Go has them, all as <code>"error"</code>. <code>max-params</code> allows 4.</td>
  </tr>
  <tr>
    <td><code>"all"</code></td>
    <td>Those and the ones about comments, sizes and style, all as <code>"error"</code>. Only the rules that need to be told what to do, such as <code>no-restricted-imports</code>, are not here.</td>
  </tr>
  <tr>
    <td><code>"none"</code></td>
    <td>No rule: only those of <code>linter.rules</code> run.</td>
  </tr>
</table>

<h3>Cache</h3>

<p>
  The cache is one file per project and configuration, and a new Serenity build
  starts it over. A file whose size and timestamps did not change is not opened
  again. Nothing removes old caches on its own: <code>serenity cache info</code>
  shows their size and <code>serenity cache clean</code> removes them.
</p>

<h2 id="rules">Rules</h2>

<p>
  The names are the same in the config, in the output and in suppression comments.
  <code>no-</code> forbids something, <code>use-</code> asks for it, and
  <code>max-</code> and <code>min-</code> limit it.
  <code>serenity explain &lt;rule&gt;</code> shows wrong and right code for each one.
</p>

<!-- rules: go test ./internal/rules -update writes this table -->
<table>
  <tr><th align="left">Errors</th><th align="left">What it asks for</th><th>Preset</th><th>Options</th><th>Fix</th></tr>
  <tr><td><code>use-error-string-format</code></td><td>Start error messages in lower case and end them without punctuation, to read well inside longer ones.</td><td>strict</td><td><code>functions</code></td><td>safe</td></tr>
  <tr><td><code>no-unwrapped-errors</code></td><td>Wrap an error with fmt.Errorf and %w before returning it, so that its message can say where it came from.</td><td>strict</td><td></td><td>unsafe</td></tr>
  <tr><td><code>use-error-last</code></td><td>Return an error after the other results, where callers look for it.</td><td>strict</td><td></td><td></td></tr>
  <tr><td><code>use-errorf</code></td><td>Use fmt.Errorf, or the Errorf of a test, instead of formatting the message first.</td><td>strict</td><td></td><td>safe</td></tr>
  <tr><td><code>no-redundant-if-return</code></td><td>Return the error of the last call as it is, instead of looking whether there is one.</td><td>strict</td><td></td><td>safe or unsafe</td></tr>
  <tr><td><code>use-errors-new</code></td><td>Use errors.New for a message that has nothing to format.</td><td>strict</td><td></td><td>safe</td></tr>
  <tr><th align="left">Imports</th><th align="left">What it asks for</th><th>Preset</th><th>Options</th><th>Fix</th></tr>
  <tr><td><code>no-dot-imports</code></td><td>Keep the package name at each call, so that readers can tell where a name comes from.</td><td>recommended (error)</td><td><code>allow</code></td><td></td></tr>
  <tr><td><code>no-restricted-imports</code></td><td>Block the imports that your team agreed not to use.</td><td>none</td><td><code>packages</code>, <code>allow</code></td><td></td></tr>
  <tr><td><code>no-redundant-import-alias</code></td><td>Remove an import alias that repeats the name of the package.</td><td>strict</td><td></td><td>safe or unsafe</td></tr>
  <tr><td><code>no-duplicate-imports</code></td><td>Import a package once, under one name.</td><td>strict</td><td></td><td></td></tr>
  <tr><td><code>no-blank-imports</code></td><td>Import a package only for its effects in package main or in a test, or say why in a comment.</td><td>strict</td><td></td><td></td></tr>
  <tr><th align="left">Best practices</th><th align="left">What it asks for</th><th>Preset</th><th>Options</th><th>Fix</th></tr>
  <tr><td><code>no-defer-in-loop</code></td><td>Do not defer inside a loop: the calls only run when the function returns, not after each turn.</td><td>recommended (error)</td><td></td><td></td></tr>
  <tr><td><code>use-context-first</code></td><td>Put context.Context first among the parameters, as the standard library does.</td><td>recommended (warn)</td><td><code>allow</code></td><td>unsafe</td></tr>
  <tr><td><code>no-bare-returns</code></td><td>Write the values of each return, even when the results have names.</td><td>recommended (error)</td><td><code>max</code></td><td></td></tr>
  <tr><td><code>no-magic-numbers</code></td><td>Give numbers a name that says what they mean.</td><td>all</td><td><code>allow</code>, <code>allowIn</code></td><td></td></tr>
  <tr><td><code>no-repeated-strings</code></td><td>Make constants of the strings that a file repeats.</td><td>all</td><td><code>max: 2</code>, <code>allow</code>, <code>allowIn</code></td><td></td></tr>
  <tr><td><code>use-slice-capacity</code></td><td>Create a slice with its final capacity when a loop appends one element per turn.</td><td>recommended (warn)</td><td></td><td>safe or unsafe</td></tr>
  <tr><td><code>max-params</code></td><td>Group parameters in a struct when a function takes too many.</td><td>recommended (warn)</td><td><code>max: 5</code></td><td></td></tr>
  <tr><td><code>no-empty-structs</code></td><td>Question named types that hold no data.</td><td>recommended (warn)</td><td></td><td></td></tr>
  <tr><td><code>use-const</code></td><td>Declare a value as a constant when nothing changes it.</td><td>recommended (warn)</td><td></td><td></td></tr>
  <tr><td><code>use-getter-return</code></td><td>Return something other than an error from a function whose name starts with Get.</td><td>strict</td><td></td><td></td></tr>
  <tr><td><code>no-unexported-returns</code></td><td>Return types that callers can name from exported functions.</td><td>strict</td><td></td><td></td></tr>
  <tr><td><code>no-unused-params</code></td><td>Remove the parameters that a function does not use, or call them _ when its type asks for them.</td><td>strict</td><td><code>allow</code></td><td></td></tr>
  <tr><td><code>no-unused-receivers</code></td><td>Leave out the name of a receiver that the method does not use.</td><td>all</td><td><code>allow</code></td><td>safe</td></tr>
  <tr><td><code>no-flag-params</code></td><td>Write two functions instead of one whose bool parameter chooses between two bodies.</td><td>all</td><td></td><td></td></tr>
  <tr><td><code>no-param-reassign</code></td><td>Keep the value that the caller passes: put another one in a new variable, and not in the parameter.</td><td>strict</td><td></td><td></td></tr>
  <tr><td><code>no-deep-exit</code></td><td>End the program in main or init only, and return an error everywhere else.</td><td>all</td><td><code>allow</code></td><td></td></tr>
  <tr><td><code>no-deferred-call-chains</code></td><td>Do not defer what a call returns in the same line: the first call is not deferred.</td><td>all</td><td></td><td></td></tr>
  <tr><td><code>no-explicit-gc</code></td><td>Let the runtime choose when to collect garbage.</td><td>all</td><td></td><td></td></tr>
  <tr><td><code>no-insecure-urls</code></td><td>Use https:// and wss:// for the servers that are not on this machine or its network.</td><td>strict</td><td><code>allow</code></td><td></td></tr>
  <tr><td><code>no-unchecked-type-assertions</code></td><td>Ask whether a type assertion holds: without a second value, it panics when it does not.</td><td>all</td><td><code>allow</code></td><td></td></tr>
  <tr><td><code>use-decimal-dates</code></td><td>Write the numbers of a date in decimal digits, without a zero in front: that makes them octal.</td><td>strict</td><td></td><td>safe</td></tr>
  <tr><td><code>use-cheap-operand-first</code></td><td>Compare variables before calling a function that goes through a text or a list.</td><td>all</td><td></td><td></td></tr>
  <tr><td><code>use-fmt-print</code></td><td>Use fmt to print: print and println are for the runtime of Go, and may leave the language.</td><td>strict</td><td></td><td>safe or unsafe</td></tr>
  <tr><td><code>use-string-patterns</code></td><td>Give some functions only texts that look as your team agreed.</td><td>none</td><td><code>patterns</code></td><td></td></tr>
  <tr><th align="left">Correctness</th><th align="left">What it asks for</th><th>Preset</th><th>Options</th><th>Fix</th></tr>
  <tr><td><code>no-empty-blocks</code></td><td>Remove empty blocks, or write what they were meant to do.</td><td>strict</td><td></td><td></td></tr>
  <tr><td><code>no-ambiguous-returns</code></td><td>Name results that share a type, so that callers can tell them apart.</td><td>strict</td><td><code>max: 1</code></td><td></td></tr>
  <tr><td><code>no-bool-literal-compare</code></td><td>Drop comparisons with true and false.</td><td>strict</td><td></td><td>safe or unsafe</td></tr>
  <tr><td><code>no-basic-context-keys</code></td><td>Give context keys a type of their own, so that no other package can use the same one.</td><td>strict</td><td></td><td></td></tr>
  <tr><td><code>no-unreachable-code</code></td><td>Remove code that never runs, such as what comes after a return.</td><td>strict</td><td></td><td></td></tr>
  <tr><td><code>no-exit-after-defer</code></td><td>Do not end the program in a function that has deferred something: it does not run.</td><td>strict</td><td></td><td></td></tr>
  <tr><td><code>no-identical-branches</code></td><td>Do not write the same code in two branches of an if or a switch.</td><td>strict</td><td><code>allow</code></td><td></td></tr>
  <tr><td><code>no-identical-conditions</code></td><td>Do not ask the same twice in a chain of else if, or in a switch.</td><td>recommended (error)</td><td></td><td></td></tr>
  <tr><td><code>no-identical-operands</code></td><td>Do not give an operator the same on both sides.</td><td>recommended (error)</td><td></td><td></td></tr>
  <tr><td><code>no-invalid-dates</code></td><td>Give time.Date numbers that a date can have: it makes another date of the others.</td><td>strict</td><td></td><td></td></tr>
  <tr><td><code>no-invalid-struct-tags</code></td><td>Write struct tags that the packages which read them understand: they ignore the others.</td><td>strict</td><td><code>allow</code></td><td></td></tr>
  <tr><td><code>no-recover-outside-defer</code></td><td>Call recover in a function that is deferred: it does nothing anywhere else.</td><td>recommended (error)</td><td></td><td></td></tr>
  <tr><td><code>no-return-in-defer</code></td><td>Do not return a value from a deferred function: nothing gets it.</td><td>recommended (error)</td><td></td><td></td></tr>
  <tr><td><code>no-unconditional-recursion</code></td><td>Do not write a function that calls itself every time that it runs: it never ends.</td><td>recommended (error)</td><td></td><td></td></tr>
  <tr><td><code>no-value-receiver-changes</code></td><td>Give a method that changes its receiver a pointer: any other receiver is a copy.</td><td>recommended (error)</td><td></td><td></td></tr>
  <tr><td><code>no-wrong-marshal-receiver</code></td><td>Give methods such as MarshalJSON a value receiver, and those such as UnmarshalJSON a pointer.</td><td>all</td><td></td><td></td></tr>
  <tr><td><code>no-redundant-bool-if</code></td><td>Use a condition as it is instead of an if that turns it into true or false.</td><td>strict</td><td></td><td>safe or unsafe</td></tr>
  <tr><th align="left">Concurrency</th><th align="left">What it asks for</th><th>Preset</th><th>Options</th><th>Fix</th></tr>
  <tr><td><code>no-atomic-assign</code></td><td>Do not assign the result of a function of sync/atomic to the variable that it changes.</td><td>recommended (error)</td><td></td><td>safe</td></tr>
  <tr><td><code>no-captured-results</code></td><td>Do not share a named result with a goroutine that can run after the function returns.</td><td>recommended (error)</td><td></td><td></td></tr>
  <tr><td><code>no-sync-by-value</code></td><td>Pass a lock, and what has one, by pointer: a copy is another lock.</td><td>recommended (error)</td><td></td><td></td></tr>
  <tr><td><code>no-waitgroup-go-misuse</code></td><td>Do not call Done, or panic, in a function given to the Go method of a sync.WaitGroup.</td><td>strict</td><td></td><td></td></tr>
  <tr><td><code>use-waitgroup-go</code></td><td>Start a goroutine with the Go method of a sync.WaitGroup, which calls Add and Done itself.</td><td>strict</td><td></td><td>safe</td></tr>
  <tr><th align="left">Complexity</th><th align="left">What it asks for</th><th>Preset</th><th>Options</th><th>Fix</th></tr>
  <tr><td><code>max-cognitive-complexity</code></td><td>Split functions with nested and mixed conditions, which are hard to follow.</td><td>all</td><td><code>max: 7</code></td><td></td></tr>
  <tr><td><code>max-cyclomatic-complexity</code></td><td>Split functions with many paths, since each one needs a test.</td><td>all</td><td><code>max: 10</code></td><td></td></tr>
  <tr><td><code>max-exported-structs</code></td><td>Split files with many exported structs by what these are about.</td><td>all</td><td><code>max: 5</code></td><td></td></tr>
  <tr><td><code>max-file-lines</code></td><td>Split long files by what their parts are about.</td><td>all</td><td><code>max: 500</code>, <code>skip</code></td><td></td></tr>
  <tr><td><code>max-func-lines</code></td><td>Split long functions into steps with clear names.</td><td>all</td><td><code>max: 40</code>, <code>skip</code></td><td></td></tr>
  <tr><td><code>max-func-statements</code></td><td>Split functions that do many things into steps with clear names.</td><td>all</td><td><code>max: 50</code></td><td></td></tr>
  <tr><td><code>max-line-length</code></td><td>Wrap long lines, so that they fit in reviews and split panes.</td><td>all</td><td><code>max: 80</code>, <code>tabWidth</code>, <code>allow</code></td><td></td></tr>
  <tr><td><code>max-nesting</code></td><td>Return early, or move code to a function, instead of nesting control flow deeply.</td><td>all</td><td><code>max: 5</code></td><td></td></tr>
  <tr><td><code>max-results</code></td><td>Return a struct when a function has many results.</td><td>all</td><td><code>max: 3</code></td><td></td></tr>
  <tr><td><code>min-comment-density</code></td><td>Write comments in files that have few of them.</td><td>none</td><td><code>min</code></td><td></td></tr>
  <tr><th align="left">Naming</th><th align="left">What it asks for</th><th>Preset</th><th>Options</th><th>Fix</th></tr>
  <tr><td><code>max-receiver-name-length</code></td><td>Use short receiver names, as is usual in Go.</td><td>strict</td><td><code>max: 1</code></td><td></td></tr>
  <tr><td><code>use-exported-name-pattern</code></td><td>Use exported names that match a pattern.</td><td>all</td><td><code>pattern</code></td><td></td></tr>
  <tr><td><code>use-import-alias-pattern</code></td><td>Use import aliases that match a pattern.</td><td>strict</td><td><code>pattern</code>, <code>deny</code></td><td></td></tr>
  <tr><td><code>no-builtin-shadowing</code></td><td>Keep the names of the language, such as len and error, for what they are.</td><td>strict</td><td><code>allow</code></td><td></td></tr>
  <tr><td><code>no-duration-unit-suffix</code></td><td>Leave units of time out of the name of a time.Duration, which is the same in all of them.</td><td>strict</td><td></td><td></td></tr>
  <tr><td><code>no-generic-receiver-names</code></td><td>Name a receiver after its type, not this or self, and leave it out when the method does not use it.</td><td>strict</td><td></td><td>safe</td></tr>
  <tr><td><code>no-repeated-package-name</code></td><td>Leave the name of the package out of what it exports, since callers write it anyway.</td><td>strict</td><td></td><td></td></tr>
  <tr><td><code>use-consistent-receiver-names</code></td><td>Give the receiver the same name in all the methods of a type.</td><td>strict</td><td></td><td></td></tr>
  <tr><td><code>use-error-naming</code></td><td>Start the names of error variables with Err, or with err when only the package uses them.</td><td>strict</td><td></td><td></td></tr>
  <tr><td><code>use-go-naming</code></td><td>Write names in camel case, as Go does, and not with underscores.</td><td>strict</td><td><code>allow</code></td><td></td></tr>
  <tr><td><code>use-initialisms</code></td><td>Write initialisms such as ID and URL in one case, as the standard library does.</td><td>strict</td><td><code>allow</code>, <code>words</code></td><td></td></tr>
  <tr><td><code>no-confusing-names</code></td><td>Give functions, methods and fields names that differ in more than capital letters.</td><td>strict</td><td></td><td></td></tr>
  <tr><td><code>no-import-shadowing</code></td><td>Give a variable another name than a package that the file imports, which it would hide.</td><td>strict</td><td></td><td></td></tr>
  <tr><td><code>no-std-package-names</code></td><td>Give a package another name than those of the standard library, so that a file can use both.</td><td>strict</td><td><code>allow</code>, <code>kinds</code></td><td></td></tr>
  <tr><td><code>no-vague-package-names</code></td><td>Name a package after what it is for, and not util or common.</td><td>strict</td><td><code>allow</code>, <code>words</code></td><td></td></tr>
  <tr><td><code>use-epoch-unit-suffix</code></td><td>End the name of a Unix time with its unit, since the number does not say which one it is in.</td><td>strict</td><td></td><td></td></tr>
  <tr><td><code>use-file-name-pattern</code></td><td>Use file names that match a pattern.</td><td>strict</td><td><code>pattern</code></td><td></td></tr>
  <tr><td><code>use-lowercase-locals</code></td><td>Start the names of parameters, results and local variables with a lower-case letter.</td><td>strict</td><td></td><td></td></tr>
  <tr><td><code>use-matching-package-name</code></td><td>Give a package the name of its folder, which is what people see when they import it.</td><td>strict</td><td><code>allow</code></td><td></td></tr>
  <tr><td><code>use-package-name-format</code></td><td>Write the name of a package in lower case and without underscores.</td><td>strict</td><td><code>pattern</code></td><td></td></tr>
  <tr><td><code>no-restricted-characters</code></td><td>Write names without the characters that your team agreed to avoid.</td><td>none</td><td><code>characters</code></td><td></td></tr>
  <tr><th align="left">Comments</th><th align="left">What it asks for</th><th>Preset</th><th>Options</th><th>Fix</th></tr>
  <tr><td><code>use-doc-comment-format</code></td><td>Start the comment on an exported name with that name, so that go doc and searches read well.</td><td>all</td><td><code>kinds</code></td><td></td></tr>
  <tr><td><code>use-exported-comments</code></td><td>Say what each exported name is for in a comment.</td><td>all</td><td><code>kinds</code></td><td></td></tr>
  <tr><td><code>use-package-comments</code></td><td>Say what a package is for in a comment on its package clause, in one of its files.</td><td>all</td><td></td><td>safe</td></tr>
  <tr><td><code>use-comment-spacing</code></td><td>Put a space between the // of a comment and its text.</td><td>all</td><td><code>allow</code></td><td>safe</td></tr>
  <tr><td><code>use-file-header</code></td><td>Start each file with the same comment, such as a copyright.</td><td>none</td><td><code>pattern</code></td><td></td></tr>
  <tr><th align="left">Style</th><th align="left">What it asks for</th><th>Preset</th><th>Options</th><th>Fix</th></tr>
  <tr><td><code>use-inc-dec</code></td><td>Use ++ and -- to change a value by one.</td><td>strict</td><td></td><td>safe</td></tr>
  <tr><td><code>no-blank-range-value</code></td><td>Leave _ out of a range that does not use the value.</td><td>strict</td><td></td><td>safe</td></tr>
  <tr><td><code>no-redundant-var-declarations</code></td><td>Leave out the zero value of a variable, and a type that its value has already.</td><td>strict</td><td></td><td>safe</td></tr>
  <tr><td><code>no-superfluous-else</code></td><td>Drop an else after a block that always leaves, to keep the usual path at the left.</td><td>strict</td><td><code>keepScope</code></td><td>safe</td></tr>
  <tr><td><code>no-single-case-switch</code></td><td>Use an if instead of a switch with one case.</td><td>strict</td><td></td><td>safe</td></tr>
  <tr><td><code>no-useless-break</code></td><td>Leave out a break at the end of a case: a case ends there anyway.</td><td>strict</td><td></td><td>safe or unsafe</td></tr>
  <tr><td><code>no-useless-fallthrough</code></td><td>List the values of a case that only falls through in the next one.</td><td>strict</td><td></td><td>safe</td></tr>
  <tr><td><code>no-useless-return</code></td><td>Leave out a return at the end of a function without results: it ends there anyway.</td><td>strict</td><td></td><td>safe</td></tr>
  <tr><td><code>use-default-last</code></td><td>Put the default of a switch after its cases, where readers look for it.</td><td>all</td><td></td><td>safe</td></tr>
  <tr><td><code>use-early-return</code></td><td>Leave early when a condition does not hold, to keep the usual path at the left.</td><td>strict</td><td><code>keepScope</code>, <code>max</code></td><td>safe or unsafe</td></tr>
  <tr><td><code>use-switch-default</code></td><td>Say with a default what a switch does when no case matches.</td><td>all</td><td></td><td></td></tr>
  <tr><td><code>use-any</code></td><td>Write any, the short name of interface{}.</td><td>strict</td><td></td><td>safe</td></tr>
  <tr><td><code>use-new</code></td><td>Use new to get the address of a value, not a variable or a function that is only there for that.</td><td>strict</td><td></td><td>safe or unsafe</td></tr>
  <tr><td><code>no-redundant-build-tags</code></td><td>Do not say when to build a file when go knows it from another line, the file name or go.mod.</td><td>strict</td><td></td><td>safe or unsafe</td></tr>
  <tr><td><code>no-redundant-test-main-exit</code></td><td>Do not call os.Exit with the result of m.Run: the test program does it, and after the deferred functions.</td><td>strict</td><td></td><td>safe or unsafe</td></tr>
  <tr><td><code>use-slices-concat</code></td><td>Join slices with slices.Concat instead of an append for each: it is easier to read, and allocates once.</td><td>strict</td><td></td><td>safe or unsafe</td></tr>
  <tr><td><code>use-slices-sort</code></td><td>Sort with the package slices: it is faster than sort, and the compiler checks what it compares.</td><td>strict</td><td></td><td>safe</td></tr>
  <tr><td><code>no-redundant-format</code></td><td>Do not call a function that formats, such as fmt.Printf, for a text that has nothing to format.</td><td>strict</td><td></td><td>safe</td></tr>
  <tr><td><code>no-padded-blocks</code></td><td>Start and end a block with code, and not with an empty line.</td><td>all</td><td></td><td>safe</td></tr>
  <tr><td><code>no-multiline-if-init</code></td><td>Write a statement of several lines above an if, and not before its condition.</td><td>all</td><td></td><td></td></tr>
  <tr><td><code>no-nested-structs</code></td><td>Give the struct in a field a name, so that other code can use its type.</td><td>all</td><td></td><td></td></tr>
  <tr><td><code>use-map-style</code></td><td>Write all empty maps the same: with make, or as a literal.</td><td>none</td><td><code>style</code></td><td>safe</td></tr>
  <tr><td><code>use-slice-style</code></td><td>Write all empty slices the same: with make, as a literal, or as nil.</td><td>none</td><td><code>style</code></td><td>safe</td></tr>
  <tr><td><code>use-param-type-style</code></td><td>Write the type of parameters that share it the same everywhere: once, or after each name.</td><td>none</td><td><code>style</code></td><td>safe</td></tr>
  <tr><td><code>use-result-type-style</code></td><td>Write the type of results that share it the same everywhere: once, or after each name.</td><td>none</td><td><code>style</code></td><td>safe</td></tr>
</table>
<!-- /rules -->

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
			"use-error-string-format": { "fix": "unsafe" },
			"no-unwrapped-errors": { "severity": "error", "fix": "none" },
			"use-slice-capacity": { "fix": "safe" }
		}
	}
}
```

<div align="center">

<h2 id="suppression">Suppression</h2>

<p>
  A comment turns a rule off where it does not fit. It has the name of the rule,
  a colon and the reason. Separate several rules with commas. What is only for a
  while can have a last day: write <code>until</code> and the date before the colon.
</p>

</div>

```go
// @serenity-ignore-file no-dot-imports: the test DSL reads better without a prefix
package fixture

var port = 8080 // @serenity-ignore no-magic-numbers: part of the protocol

// @serenity-ignore no-magic-numbers until 2027-03-01: legacy pricing table
var prices = map[string]float64{"basic": 9.9, "pro": 29.9}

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
    <td>The whole file. To skip every rule in a file, use <code>files.exclude</code> in the config.</td>
  </tr>
</table>

<p>
  Comments are checked too. <code>invalid-suppression</code> warns about an unknown
  rule, a missing reason, a range without its end or a comment in the wrong place,
  and says how to fix it. <code>unused-suppression</code> warns about a comment that
  hides nothing. The day after the last one of a comment, in UTC,
  <code>expired-suppression</code> is an issue at it, as severe as what it hides.
  <code>serenity suppressions</code> lists them all, with their dates and reasons, and
  the summary of <code>serenity check</code> counts the issues they hide.
</p>

<h2 id="ci">CI</h2>

<p>
  The <a href="https://github.com/serenitysz/action">GitHub Action</a> installs a
  release and runs <code>serenity check ./...</code>. It needs neither Go nor a token:
</p>

</div>

```yaml
name: Serenity

on:
  pull_request:
  push:
    branches: [main]

permissions:
  contents: read

jobs:
  lint:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
      - uses: serenitysz/action@v0
```

<div align="center">

<p>
  It uses the version of your project, from <code>go.mod</code> or from the
  <code>$schema</code> of <code>serenity.json</code>. See its
  <a href="https://github.com/serenitysz/action#inputs">inputs</a> to choose the version,
  the arguments or the folder. In a project that already has issues,
  <code>only-new: true</code> reports only those that a pull request adds.
</p>

<p>
  In GitHub Actions, with or without the action, <code>serenity check</code> writes all
  issues to the log, annotates the lines of the pull request and adds a table with links
  to the page of the run. GitHub shows up to 10 annotations of each severity for a step;
  the log and the table have the others. With <code>-f</code> or
  <code>SERENITY_FORMAT</code>, it writes only the formats that they name.
</p>

<p>
  To send the results to GitHub code scanning, which then decides whether the pull request
  passes, write SARIF and upload it:
</p>

</div>

```yaml
    permissions:
      contents: read
      security-events: write
    steps:
      - uses: actions/checkout@v7
      - uses: serenitysz/action@v0
        with:
          args: check --fail-on never -f sarif=serenity.sarif ./...
      - uses: github/codeql-action/upload-sarif@v4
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
    <td>It could not run, or not in every folder: unknown flag or format, missing path, invalid config file, or something that the system refuses, such as writing to a full disk.</td>
  </tr>
  <tr>
    <td><code>3</code></td>
    <td>A bug of Serenity. Please <a href="https://github.com/serenitysz/serenity/issues">report it</a>.</td>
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
