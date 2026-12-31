package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

type TaskStatus int

const (
	TaskTodo TaskStatus = iota
	TaskProgress
	TaskDone
)

func (t TaskStatus) String() string {
	switch t {
	case TaskTodo:
		return "Todo"
	case TaskProgress:
		return "In Progress"
	case TaskDone:
		return "Done"
	default:
		return "Unknown"
	}
}

type Task struct {
	ID          uuid.UUID  `json:"id"`
	Description string     `json:"description"`
	Status      TaskStatus `json:"status"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

const minIDPrefixLength = 8

const usage = `Usage: task-tracker [--file <path>] <command>
  add <description>
  list [todo|in-progress|done] [--search <text>] [--verbose]
  update <id> <description>
  delete <id>
  mark-in-progress <id>
  mark-done <id>
  mark-todo <id>

Use the full UUID or the unique ID prefix shown by list.`

func main() {
	if err := run(os.Args[1:], "todolist.json", os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, filename string, output io.Writer) error {
	options := flag.NewFlagSet("task-tracker", flag.ContinueOnError)
	options.SetOutput(io.Discard)
	options.StringVar(&filename, "file", filename, "task file")
	err := options.Parse(args)
	args = options.Args()
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(output, usage)
		return nil
	}
	if err != nil {
		return fmt.Errorf("%w; run task-tracker --help", err)
	}
	if strings.TrimSpace(filename) == "" {
		return fmt.Errorf("--file requires a non-empty path")
	}
	if len(args) == 0 {
		fmt.Fprintln(output, usage)
		return nil
	}

	command := args[0]
	switch command {
	case "add":
		if len(args) != 2 || strings.TrimSpace(args[1]) == "" {
			return fmt.Errorf("usage: task-tracker add <description>")
		}
		return addTask(filename, args[1], output)
	case "list":
		return listTasks(filename, args[1:], output)
	case "update":
		if len(args) != 3 || strings.TrimSpace(args[2]) == "" {
			return fmt.Errorf("usage: task-tracker update <id> <description>")
		}
	case "delete", "mark-in-progress", "mark-done", "mark-todo":
		if len(args) != 2 {
			return fmt.Errorf("usage: task-tracker %s <id>", command)
		}
	default:
		return fmt.Errorf("unknown command %q; run task-tracker --help", command)
	}
	return changeTask(filename, args, output)
}

func addTask(filename, description string, output io.Writer) error {
	tasks, err := loadTasks(filename)
	if err != nil {
		return err
	}
	id, err := uuid.NewRandom()
	if err != nil {
		return fmt.Errorf("generate task ID: %w", err)
	}

	now := time.Now()
	tasks = append(tasks, Task{
		ID:          id,
		Description: description,
		Status:      TaskTodo,
		CreatedAt:   now,
		UpdatedAt:   now,
	})
	if err := saveTasks(filename, tasks); err != nil {
		return err
	}

	fmt.Fprintf(output, "Task %s added\n", id)
	return nil
}

func changeTask(filename string, args []string, output io.Writer) error {
	tasks, err := loadTasks(filename)
	if err != nil {
		return err
	}
	index, err := findTask(tasks, args[1])
	if err != nil {
		return err
	}

	id := tasks[index].ID
	action := "updated"
	if args[0] == "delete" {
		tasks = slices.Delete(tasks, index, index+1)
		action = "deleted"
	} else {
		task := &tasks[index]
		switch args[0] {
		case "update":
			task.Description = args[2]
		case "mark-in-progress":
			task.Status = TaskProgress
		case "mark-done":
			task.Status = TaskDone
		case "mark-todo":
			task.Status = TaskTodo
		}
		task.UpdatedAt = time.Now()
	}
	if err := saveTasks(filename, tasks); err != nil {
		return err
	}
	fmt.Fprintf(output, "Task %s %s\n", id, action)
	return nil
}

func findTask(tasks []Task, input string) (int, error) {
	prefix := strings.ToLower(input)
	if id, err := uuid.Parse(input); err == nil {
		prefix = id.String()
	} else if len(prefix) < minIDPrefixLength || len(prefix) >= 36 ||
		strings.Trim(prefix, "0123456789abcdef-") != "" {
		return -1, fmt.Errorf("invalid task ID %q; use the ID shown by list", input)
	}

	match := -1
	for i, task := range tasks {
		if !strings.HasPrefix(task.ID.String(), prefix) {
			continue
		}
		if match != -1 {
			return -1, fmt.Errorf("task ID %q is ambiguous; use a longer ID from list", input)
		}
		match = i
	}
	if match == -1 {
		return -1, fmt.Errorf("no task matches ID %q", input)
	}
	return match, nil
}

func shortTaskIDs(tasks []Task) map[string]string {
	ids := make([]string, 0, len(tasks))
	for _, task := range tasks {
		ids = append(ids, task.ID.String())
	}
	slices.Sort(ids)

	prefixes := make(map[string]string, len(ids))
	for i, id := range ids {
		length := minIDPrefixLength
		// En orden lexicográfico, solo los vecinos pueden compartir el prefijo más largo.
		for length < len(id) {
			prefix := id[:length]
			if (i == 0 || !strings.HasPrefix(ids[i-1], prefix)) &&
				(i+1 == len(ids) || !strings.HasPrefix(ids[i+1], prefix)) {
				break
			}
			length++
		}
		prefixes[id] = id[:length]
	}
	return prefixes
}

type listOptions struct {
	status  *TaskStatus
	search  string
	verbose bool
}

func parseListOptions(args []string) (listOptions, error) {
	var options listOptions
	for i := 0; i < len(args); i++ {
		name, value, hasValue := strings.Cut(args[i], "=")
		switch name {
		case "--verbose":
			if hasValue {
				return options, fmt.Errorf("--verbose does not take a value")
			}
			options.verbose = true
		case "--search":
			if !hasValue && i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				i++
				value = args[i]
			}
			if strings.TrimSpace(value) == "" {
				return options, fmt.Errorf("--search requires text")
			}
			options.search = strings.ToLower(value)
		default:
			var status TaskStatus
			switch args[i] {
			case "todo":
				status = TaskTodo
			case "in-progress":
				status = TaskProgress
			case "done":
				status = TaskDone
			default:
				return options, fmt.Errorf("invalid list argument %q; run task-tracker --help", args[i])
			}
			if options.status != nil {
				return options, fmt.Errorf("list accepts only one status filter")
			}
			options.status = &status
		}
	}
	return options, nil
}

func listTasks(filename string, args []string, output io.Writer) error {
	const timeFormat = "Jan _2 15:04:05 2006"
	options, err := parseListOptions(args)
	if err != nil {
		return err
	}
	tasks, err := loadTasks(filename)
	if err != nil {
		return err
	}
	var prefixes map[string]string
	if !options.verbose {
		// Los prefijos se calculan con todas las tareas, incluso las ocultas por filtros.
		prefixes = shortTaskIDs(tasks)
	}
	oneLine := strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ", "\t", " ")
	for _, task := range tasks {
		if options.status != nil && task.Status != *options.status {
			continue
		}
		if options.search != "" && !strings.Contains(strings.ToLower(task.Description), options.search) {
			continue
		}
		if options.verbose {
			fmt.Fprintf(output, "ID: %s\nDescription: %s\nStatus: %s\nCreated At: %s\nUpdated At: %s\n\n",
				task.ID,
				task.Description,
				task.Status,
				task.CreatedAt.Format(timeFormat),
				task.UpdatedAt.Format(timeFormat))
		} else {
			fmt.Fprintf(output, "%s  %-11s  %s\n", prefixes[task.ID.String()], task.Status, oneLine.Replace(task.Description))
		}
	}
	return nil
}

func loadTasks(filename string) ([]Task, error) {
	data, err := os.ReadFile(filename)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", filename, err)
	}

	var tasks []Task
	if len(data) > 0 {
		if err := json.Unmarshal(data, &tasks); err != nil {
			return nil, fmt.Errorf("decode %s: %w", filename, err)
		}
	}
	return tasks, nil
}

func saveTasks(filename string, tasks []Task) error {
	data, err := json.MarshalIndent(tasks, "", "\t")
	if err != nil {
		return fmt.Errorf("encode tasks: %w", err)
	}

	file, err := os.CreateTemp(filepath.Dir(filename), ".task-tracker-*")
	if err != nil {
		return fmt.Errorf("prepare %s: %w", filename, err)
	}
	defer os.Remove(file.Name())

	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if writeErr != nil {
		return fmt.Errorf("write %s: %w", filename, writeErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close temporary file for %s: %w", filename, closeErr)
	}
	if err := os.Rename(file.Name(), filename); err != nil {
		return fmt.Errorf("replace %s: %w", filename, err)
	}
	return nil
}
