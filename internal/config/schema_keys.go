package config

// keySpec describes the keys valid at one nesting level of tinkit.config, and
// how to descend into nested mappings. Design doc §12 requires that an
// unrecognized key hard-fail with the complete list of valid keys *at that
// level* — so the level structure has to be data the validator can walk, not
// something implied by the Go struct tags.
type keySpec struct {
	// valid lists every key accepted at this level, in the order the design doc
	// presents them. This is the list echoed back in the error message.
	valid []string
	// children maps a key to the spec for the mapping nested under it.
	children map[string]*keySpec
	// element is the spec for each item of a sequence-valued level.
	element *keySpec
}

func (k *keySpec) validKeys() []string {
	return k.valid
}

// configKeySpec mirrors the tinkit.config shape in design doc §12.
var configKeySpec = &keySpec{
	valid: ValidTopLevelKeys,
	children: map[string]*keySpec{
		"stages":      {valid: ValidStagesKeys},
		"security":    {valid: ValidSecurityKeys},
		"call_graph":  {valid: ValidCallGraphKeys},
		"codeql":      {valid: ValidCodeQLKeys},
		"concurrency": {valid: ValidConcurrencyKeys},
		"timeouts":    {valid: ValidTimeoutsKeys},
		"incremental": {valid: ValidIncrementalKeys},
		"custom_detectors": {
			element: &keySpec{valid: ValidCustomDetectorKeys},
		},
	},
}
