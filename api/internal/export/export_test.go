package export

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/xooshe/xoo/api/internal/models"
)

func TestSafeSegment(t *testing.T) {
	if g := SafeSegment("Home", "Workspace"); g != "Home" {
		t.Fatalf("got %q", g)
	}
	if g := SafeSegment("a/b\\c:d", "Workspace"); g != "a-b-c-d" {
		t.Fatalf("slash: %q", g)
	}
	if g := SafeSegment("  ..  ", "Workspace"); g != "Workspace" {
		t.Fatalf("dot: %q", g)
	}
	if g := SafeSegment("CON", "Workspace"); g != "_CON" {
		t.Fatalf("reserved: %q", g)
	}
	long := strings.Repeat("ن", 90)
	if g := SafeSegment(long, "Workspace"); len([]rune(g)) != 80 {
		t.Fatalf("trunc %d", len([]rune(g)))
	}
}

func TestUnique(t *testing.T) {
	used := map[string]struct{}{}
	a := Unique(used, "Soup.md")
	b := Unique(used, "Soup.md")
	c := Unique(used, "soup.md")
	if a != "Soup.md" || b != "Soup 2.md" || c != "soup 3.md" {
		t.Fatalf("%q %q %q", a, b, c)
	}
}

func TestWorkspaceTreeAndZip(t *testing.T) {
	homeID, kitchenID, recipesID := "h", "k", "r"
	home := models.Workspace{ID: homeID, Title: "Home"}
	kitchen := models.Workspace{ID: kitchenID, Title: "Kitchen", ParentID: &homeID}
	recipes := models.Workspace{ID: recipesID, Title: "Recipes", ParentID: &kitchenID}
	loose := models.Workspace{ID: "other", Title: "Other"}

	hello := "# Hello\n\nworld"
	soup := "broth"
	notes := []models.Note{
		{ID: "n1", Title: "Hello", Body: hello, WorkspaceID: &homeID},
		{ID: "n2", Title: "Soup", Body: soup, WorkspaceID: &kitchenID},
		{ID: "n3", Title: "Soup", Body: "also soup", WorkspaceID: &kitchenID},
		{ID: "n4", Title: "Unfiled", Body: "nope", WorkspaceID: nil},
		{ID: "n5", Title: "Elsewhere", Body: "nope", WorkspaceID: ptr("other")},
	}

	entries := WorkspaceTree(home, []models.Workspace{home, kitchen, recipes, loose}, notes)
	paths := map[string]string{}
	dirs := map[string]bool{}
	for _, e := range entries {
		if e.Dir {
			dirs[e.Name] = true
			continue
		}
		paths[e.Name] = string(e.Body)
	}
	if !dirs["Home/"] || !dirs["Home/Kitchen/"] || !dirs["Home/Kitchen/Recipes/"] {
		t.Fatalf("dirs: %v", dirs)
	}
	if paths["Home/Hello.md"] != hello {
		t.Fatalf("hello body %q", paths["Home/Hello.md"])
	}
	if paths["Home/Kitchen/Soup.md"] != soup {
		t.Fatalf("soup %q", paths["Home/Kitchen/Soup.md"])
	}
	if paths["Home/Kitchen/Soup 2.md"] != "also soup" {
		t.Fatalf("soup 2")
	}
	for p := range paths {
		if strings.Contains(p, "Unfiled") || strings.Contains(p, "Elsewhere") || strings.Contains(p, "Other") {
			t.Fatalf("leaked %s", p)
		}
	}

	var buf bytes.Buffer
	if err := WriteZip(&buf, entries); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "/") {
			got[f.Name] = ""
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		got[f.Name] = string(body)
	}
	if got["Home/Hello.md"] != hello {
		t.Fatalf("zip hello %q", got["Home/Hello.md"])
	}
	if _, ok := got["Home/Kitchen/Recipes/"]; !ok {
		t.Fatalf("missing empty dir: %v", got)
	}
}

func TestContentDisposition(t *testing.T) {
	d := ContentDisposition("خانه.md")
	if !strings.Contains(d, "filename*=UTF-8''") {
		t.Fatalf("%s", d)
	}
	if !strings.Contains(d, "%") {
		t.Fatalf("expected percent encoding: %s", d)
	}
}

func ptr(s string) *string { return &s }
