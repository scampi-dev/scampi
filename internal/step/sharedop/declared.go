// SPDX-License-Identifier: GPL-3.0-only

package sharedop

import "scampi.dev/scampi/internal/spec"

// DeclaredResources turns a step config's user-written `provides` /
// `requires` strings into label resources. Every step kind merges these
// into its own Provides()/Requires(), which is what makes the fields order
// steps inside a deploy and not only deploys against each other (#563).
//
// cfg that does not implement spec.ConfigResources yields nothing, which is
// the declaration that the kind has no such fields.
func DeclaredResources(cfg any) (provides, requires []spec.Resource) {
	decl, ok := cfg.(spec.ConfigResources)
	if !ok {
		return nil, nil
	}
	p, r := decl.Resources()
	return labels(p), labels(r)
}

func labels(names []string) []spec.Resource {
	if len(names) == 0 {
		return nil
	}
	out := make([]spec.Resource, 0, len(names))
	for _, n := range names {
		out = append(out, spec.LabelResource(n))
	}
	return out
}
