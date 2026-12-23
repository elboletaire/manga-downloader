// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import "path/filepath"

// mobileEnvPlan returns the variables to set, with the folder each gets: HOME,
// XDG_CONFIG_HOME and TMPDIR, unless getenv already gives a usable folder. A
// folder under base is used for each one; usable is the check.
func mobileEnvPlan(base string, getenv func(string) string, usable func(dir string) bool) map[string]string {
	plan := map[string]string{}
	for _, v := range []struct{ name, dir string }{
		{"HOME", base},
		{"XDG_CONFIG_HOME", filepath.Join(base, "config")},
		{"TMPDIR", filepath.Join(base, "tmp")},
	} {
		if !usable(getenv(v.name)) {
			plan[v.name] = v.dir
		}
	}

	return plan
}
