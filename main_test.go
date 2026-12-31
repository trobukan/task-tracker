package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestAddReportsSavedID(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "todolist.json")
	var output bytes.Buffer
	if err := run([]string{"add", "Buy groceries"}, filename, &output); err != nil {
		t.Fatal(err)
	}

	tasks, err := loadTasks(filename)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 || tasks[0].Description != "Buy groceries" {
		t.Fatalf("unexpected saved tasks: %+v", tasks)
	}
	if want := "Task " + tasks[0].ID.String() + " added\n"; output.String() != want {
		t.Fatalf("got %q, want %q", output.String(), want)
	}
}

func TestAddDoesNotReportSuccessOnSaveFailure(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "missing", "todolist.json")
	var output bytes.Buffer
	if err := run([]string{"add", "Buy groceries"}, filename, &output); err == nil {
		t.Fatal("expected a save error")
	}
	if output.Len() != 0 {
		t.Fatalf("unexpected output on save failure: %q", output.String())
	}
}

func TestExistingTaskKeepsIDAfterDeletion(t *testing.T) {
	const firstID = "3c4666bf-d83a-4cb2-8bc5-596c6c24847e"
	const secondID = "5d0eb473-f734-45d9-bd18-cdb72b5e94cf"

	filename := filepath.Join(t.TempDir(), "todolist.json")
	data := `[
		{"id":"` + firstID + `","description":"First","status":0},
		{"id":"` + secondID + `","description":"Second","status":1,
		 "createdAt":"2020-01-01T00:00:00Z","updatedAt":"2020-01-01T00:00:00Z"}
	]`
	if err := os.WriteFile(filename, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}

	var output bytes.Buffer
	for _, args := range [][]string{
		{"delete", firstID},
		{"mark-done", secondID},
	} {
		if err := run(args, filename, &output); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}

	tasks, err := loadTasks(filename)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 || tasks[0].ID.String() != secondID || tasks[0].Status != TaskDone {
		t.Fatalf("unexpected saved tasks: %+v", tasks)
	}
	if !tasks[0].UpdatedAt.After(tasks[0].CreatedAt) {
		t.Fatalf("status change did not advance UpdatedAt: %+v", tasks[0])
	}

	output.Reset()
	if err := run([]string{"list", "done", "--verbose"}, filename, &output); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "ID: "+secondID) {
		t.Fatalf("list does not show the stable ID: %q", output.String())
	}
}

func TestRunRejectsInvalidArguments(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "todolist.json")
	for _, args := range [][]string{
		{"unknown"},
		{"list", "don"},
		{"list", "todo", "done"},
		{"list", "--search", "--verbose"},
		{"add", " "},
		{"delete", "1"},
		{"--file=", "list"},
	} {
		var output bytes.Buffer
		if err := run(args, filename, &output); err == nil {
			t.Errorf("%v: expected a validation error", args)
		}
		if output.Len() != 0 {
			t.Errorf("%v: unexpected output %q", args, output.String())
		}
	}
}

func TestTaskIDPrefixes(t *testing.T) {
	const firstID = "3c4666bf-d83a-4cb2-8bc5-596c6c24847e"
	const secondID = "3c4666bf-d83b-4cb2-8bc5-596c6c24847e"
	filename := filepath.Join(t.TempDir(), "todolist.json")
	if err := saveTasks(filename, []Task{
		{ID: uuid.MustParse(firstID), Description: "First", Status: TaskTodo},
		{ID: uuid.MustParse(secondID), Description: "Second", Status: TaskDone},
	}); err != nil {
		t.Fatal(err)
	}

	var output bytes.Buffer
	if err := run([]string{"list", "todo"}, filename, &output); err != nil {
		t.Fatal(err)
	}
	if want := "3c4666bf-d83a  Todo         First\n"; output.String() != want {
		t.Fatalf("got %q, want %q", output.String(), want)
	}

	for _, tc := range []struct{ id, wantError string }{
		{id: "3c4666bf", wantError: "ambiguous"},
		{id: "00000000", wantError: "no task matches"},
	} {
		output.Reset()
		err := run([]string{"delete", tc.id}, filename, &output)
		if err == nil || !strings.Contains(err.Error(), tc.wantError) {
			t.Fatalf("delete %s: got %v, want error containing %q", tc.id, err, tc.wantError)
		}
		if output.Len() != 0 {
			t.Fatalf("delete %s: unexpected output %q", tc.id, output.String())
		}
	}

	if err := run([]string{"delete", "3C4666BF-D83A"}, filename, &output); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"mark-todo", "3c4666bf"}, filename, &output); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"update", secondID, "Renamed"}, filename, &output); err != nil {
		t.Fatal(err)
	}
	tasks, err := loadTasks(filename)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 || tasks[0].ID.String() != secondID ||
		tasks[0].Status != TaskTodo || tasks[0].Description != "Renamed" {
		t.Fatalf("unexpected saved tasks: %+v", tasks)
	}
}

func TestListSearchAndFileSelection(t *testing.T) {
	dir := t.TempDir()
	defaultFile := filepath.Join(dir, "todolist.json")
	alternate := filepath.Join(dir, "work.json")
	if err := saveTasks(alternate, []Task{
		{ID: uuid.MustParse("3c4666bf-d83a-4cb2-8bc5-596c6c24847e"), Description: "COMPRÁS\nda semana", Status: TaskTodo},
		{ID: uuid.MustParse("5d0eb473-f734-45d9-bd18-cdb72b5e94cf"), Description: "comprás concluídas", Status: TaskDone},
		{ID: uuid.MustParse("613baa7a-cc8d-4939-9cb0-1ac619523a7f"), Description: "Other", Status: TaskTodo},
	}); err != nil {
		t.Fatal(err)
	}

	var output bytes.Buffer
	if err := run([]string{"--file", alternate, "list", "todo", "--search", "comprás"}, defaultFile, &output); err != nil {
		t.Fatal(err)
	}
	if want := "3c4666bf  Todo         COMPRÁS da semana\n"; output.String() != want {
		t.Fatalf("got %q, want %q", output.String(), want)
	}

	output.Reset()
	if err := run([]string{"list"}, defaultFile, &output); err != nil {
		t.Fatal(err)
	}
	if output.Len() != 0 {
		t.Fatalf("default list read the alternate file: %q", output.String())
	}
	if err := run([]string{"--file", alternate, "delete", "3c4666bf"}, defaultFile, &output); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(defaultFile); !os.IsNotExist(err) {
		t.Fatalf("default file should not have been created: %v", err)
	}
	tasks, err := loadTasks(alternate)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 2 {
		t.Fatalf("expected two tasks left in alternate file, got %+v", tasks)
	}
}
