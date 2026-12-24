package checklist

import (
	"maps"
	"os"
	"strings"
	"testing"
)

// The section release-checklist.yaml writes must be the one Parse reads, so
// this test reads the workflow's heredoc and parses it.
func TestChecklistWorkflowWritesParsableSection(t *testing.T) {
	raw, err := os.ReadFile("../../../../.github/workflows/release-checklist.yaml")
	if err != nil {
		t.Fatal(err)
	}
	section := heredoc(t, string(raw), "altstore_pal() {")

	boxes, st, ok := Parse(section)
	if !ok {
		t.Fatalf("Parse of the workflow's section: ok = false\n%s", section)
	}
	want := map[string]bool{"upload": false, "submit": false, "attach": false, "website": false}
	if !maps.Equal(boxes, want) {
		t.Errorf("boxes = %v, want four unticked boxes %v", boxes, want)
	}
	if st.Hold != "" || len(st.Notified) != 0 {
		t.Errorf("state = %+v, want empty", st)
	}
	if !strings.Contains(section, "altstore-pal/SKILL.md") {
		t.Error("the section lost its link to the skill")
	}
}

// heredoc returns the 'EOF' heredoc that follows the header line, with the
// YAML indentation of the header removed.
func heredoc(t *testing.T, workflow, header string) string {
	t.Helper()
	lines := strings.Split(workflow, "\n")
	for i, line := range lines {
		if !strings.HasSuffix(line, header) {
			continue
		}
		if !strings.Contains(lines[i+1], "<<'EOF'") {
			t.Fatalf("%q isn't followed by a quoted heredoc", header)
		}
		indent := line[:len(line)-len(strings.TrimLeft(line, " "))]
		var out []string
		for _, body := range lines[i+2:] {
			if strings.TrimSpace(body) == "EOF" {
				return strings.Join(out, "\n") + "\n"
			}
			if body != "" && !strings.HasPrefix(body, indent) {
				t.Fatalf("heredoc line not indented as its header: %q", body)
			}
			out = append(out, strings.TrimPrefix(body, indent))
		}
		t.Fatal("heredoc has no EOF line")
	}
	t.Fatalf("no line ends with %q", header)
	return ""
}
