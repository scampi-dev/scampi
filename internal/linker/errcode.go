// SPDX-License-Identifier: GPL-3.0-only

package linker

import "scampi.dev/scampi/internal/errs"

// Diagnostic codes for linker-specific errors.
const (
	CodeUnresolved            errs.Code = "link.Unresolved"
	CodeAttributeViolation    errs.Code = "linker.AttributeViolation"
	CodeAttributeDeprecated   errs.Code = "linker.AttributeDeprecated"
	CodeSecretKeyNotFound     errs.Code = "linker.SecretKeyNotFound"
	CodeSecretKeyLookupFailed errs.Code = "linker.SecretKeyLookupFailed"
	CodeBrokenSibling         errs.Code = "linker.BrokenSibling"
	CodeConfigRead            errs.Code = "linker.ConfigRead"
	CodeDuplicateTarget       errs.Code = "linker.DuplicateTarget"
)
