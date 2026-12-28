//go:build linux && (amd64 || arm64 || loong64 || mips64 || ppc64le || riscv64 || s390x)

package sample

// No one can break a directive or the path of an import.
import (
	_ "embed"
	_ "example.com/organization/project/internal/generated/clients/billing/invoices"
	// want `line has 87 characters; limit is 80`
	_ "example.com/organization/project" // is here because its init function registers it
)

//go:generate go run example.com/organization/tools/generate -output invoices.go -package sample

//nolint:revive,staticcheck,errcheck,gocritic // no rule has a name for a comment that goes on

// Nor a word that fits in no line, such as this URL:
//
// See https://example.com/organization/project/blob/main/docs/architecture/decisions/0042-lines.md.

// https://example.com/organization/project/blob/main/docs/architecture/decisions/0042-lines.md

// want `line has 92 characters; limit is 80`
// The page with the decision, https://example.com/lines, says why there is a limit to them.

// want `line has 111 characters; limit is 80`
// It has much to say before https://example.com/organization/project/blob/main/docs/architecture.md and after.

// want `line has 105 characters; limit is 80`
var page = "https://example.com/organization/project/blob/main/docs/architecture/decisions/0042-lines.md"
