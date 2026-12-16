package report

import (
	"jira-automation/internal/atomicfile"
	"jira-automation/internal/uat"
)

// Write renders the report and writes it atomically with mode 0644.
func Write(path string, r *uat.Report) error {
	data, err := Render(r)
	if err != nil {
		return err
	}
	return atomicfile.Write(path, data, 0o644)
}
