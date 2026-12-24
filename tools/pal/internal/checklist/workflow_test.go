package checklist

import (
	"maps"
	"os"
	"strings"
	"testing"
)

// The section release-checklist.yaml writes must be the one Parse reads, so
// these tests read the workflow's heredoc and parse it.
func TestChecklistWorkflowWritesParsableSection(t *testing.T) {
	section := workflowSection(t)

	boxes, st, ok := Parse(section)
	if !ok {
		t.Fatalf("Parse of the workflow's section: ok = false\n%s", section)
	}
	want := map[string]bool{BoxUpload: false, BoxSubmit: false, BoxAttach: false, BoxWebsite: false}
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

// A change to the heading, the status line or a marker must fail the drift
// check, which it does because Parse then refuses the section.
func TestChecklistDriftIsCaught(t *testing.T) {
	section := workflowSection(t)
	changes := map[string]string{
		"heading":       strings.Replace(section, sectionHeading, "## AltStore", 1),
		"status line":   strings.Replace(section, "Status: ", "State: ", 1),
		"status marker": strings.Replace(section, statusMark, "<!-- pal:state -->", 1),
		"box marker":    strings.Replace(section, "<!-- pal:"+BoxAttach+" -->", "<!-- pal:attached -->", 1),
	}
	for name, changed := range changes {
		if changed == section {
			t.Fatalf("%s: the test changed nothing", name)
		}
		if _, _, ok := Parse(changed); ok {
			t.Errorf("Parse accepts a section with a changed %s", name)
		}
	}
}

// workflowSection returns the PAL section that altstore_pal() writes.
func workflowSection(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("../../../../.github/workflows/release-checklist.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return heredoc(t, string(raw), "altstore_pal() {")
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
