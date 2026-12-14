// SPDX-License-Identifier: GPL-3.0-only

package eval

// envScope is a runtime variable scope. Separate from check.Scope
// because it holds Values, not Types.
type envScope struct {
	parent *envScope
	vars   map[string]Value
	// order records first-insertion order. Map iteration is randomized, and
	// the linker reads the top-level scope to decide which of two same-named
	// targets was "declared first" - see #550.
	order []string
}

func newEnv(parent *envScope) *envScope {
	return &envScope{parent: parent, vars: make(map[string]Value)}
}

func (e *envScope) set(name string, v Value) {
	if _, exists := e.vars[name]; !exists {
		e.order = append(e.order, name)
	}
	e.vars[name] = v
}

func (e *envScope) get(name string) (Value, bool) {
	if v, ok := e.vars[name]; ok {
		return v, true
	}
	if e.parent != nil {
		return e.parent.get(name)
	}
	return nil, false
}
