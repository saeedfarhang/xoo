package export

import (
	"sort"

	"github.com/xooshe/xoo/api/internal/models"
)

type Entry struct {
	Name string
	Body []byte
	Dir  bool
}

func WorkspaceTree(root models.Workspace, all []models.Workspace, notes []models.Note) []Entry {
	children := map[string][]models.Workspace{}
	for _, w := range all {
		if w.ID == root.ID {
			continue
		}
		if w.ParentID == nil {
			continue
		}
		children[*w.ParentID] = append(children[*w.ParentID], w)
	}
	for id := range children {
		sort.Slice(children[id], func(i, j int) bool {
			a, b := children[id][i], children[id][j]
			if a.Title == b.Title {
				return a.ID < b.ID
			}
			return a.Title < b.Title
		})
	}

	notesBy := map[string][]models.Note{}
	for _, n := range notes {
		if n.WorkspaceID == nil {
			continue
		}
		notesBy[*n.WorkspaceID] = append(notesBy[*n.WorkspaceID], n)
	}
	for id := range notesBy {
		sort.Slice(notesBy[id], func(i, j int) bool {
			a, b := notesBy[id][i], notesBy[id][j]
			if a.Title == b.Title {
				return a.ID < b.ID
			}
			return a.Title < b.Title
		})
	}

	var out []Entry
	var walk func(w models.Workspace, prefix string)
	walk = func(w models.Workspace, prefix string) {
		out = append(out, Entry{Name: prefix + "/", Dir: true})
		used := map[string]struct{}{}
		for _, n := range notesBy[w.ID] {
			name := Unique(used, NoteFileName(n.Title))
			out = append(out, Entry{Name: prefix + "/" + name, Body: []byte(n.Body)})
		}
		for _, child := range children[w.ID] {
			dir := Unique(used, DirName(child.Title))
			walk(child, prefix+"/"+dir)
		}
	}
	walk(root, DirName(root.Title))
	return out
}
