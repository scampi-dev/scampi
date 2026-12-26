// SPDX-License-Identifier: GPL-3.0-only

package symlink

import "scampi.dev/scampi/internal/errs"

const (
	CodeLinkDirMissing  errs.Code = "step.symlink.LinkDirMissing"
	CodeLinkDirNotEmpty errs.Code = "step.symlink.LinkDirNotEmpty"
	CodeLinkDirRemove   errs.Code = "step.symlink.LinkDirRemove"
	CodeLinkRead        errs.Code = "step.symlink.LinkRead"
)
