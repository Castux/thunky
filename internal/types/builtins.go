package types

// builtinSchemes types the primitives from their bodiless signatures in the
// builtin module (core/builtin.þ), where the reasoning behind the structural
// builtins' types is written down.
func (c *Checker) builtinSchemes() {
	c.builtins = make(map[string]*Scheme, len(c.res.Builtins))
	for name, sig := range c.res.Builtins {
		name, sig := name, sig
		c.builtins[name] = errorScheme
		c.guard(func() {
			if hasHoles(sig.Type) {
				c.fail(sig.Name.Pos, "the signature of a primitive cannot have holes")
			}
			c.level++
			t, _ := c.signatureType(sig.Type)
			c.level--
			c.builtins[name] = c.generalize(t)
		})
	}
}
