# Task Tracker CLI

A command-line application built in Go for managing a personal todo list.
It stores tasks in `todolist.json` in the current directory.

## Installation

Clone the repository and build the executable:

```sh
git clone git@github.com:trobukan/task-tracker.git
cd task-tracker
go build -o task-tracker
```

Run `./task-tracker --help` to see the available commands.

## Usage

#### Add a task

```sh
./task-tracker add "Buy groceries"
```

`add` prints the full UUID. `list` shows a shorter ID starting at eight
characters. Use either one for updates, status changes, or deletion. If two
tasks share a prefix, `list` shows longer IDs and the CLI rejects ambiguous
prefixes.

#### List tasks

By default, `list` shows one line per task with its short ID, status, and
description:

```sh
./task-tracker list
# 3c4666bf  Todo         Buy groceries
```

Filter by status, search descriptions (case-insensitively), or show the full
UUID and timestamps with `--verbose`:

```sh
./task-tracker list done
./task-tracker list in-progress
./task-tracker list todo --search groceries
./task-tracker list --verbose
```

#### Update a task

Replace `3c4666bf` with the ID from your list:

```sh
./task-tracker update 3c4666bf "New description"
```

#### Modify task status

```sh
./task-tracker mark-done 3c4666bf
./task-tracker mark-in-progress 3c4666bf
./task-tracker mark-todo 3c4666bf
```

#### Delete a task

```sh
./task-tracker delete 3c4666bf
```

#### Use a different task file

Place `--file` before the command to use another list:

```sh
./task-tracker --file work.json add "Review pull request"
./task-tracker --file work.json list
```

## Checks

GitHub Actions runs `go vet ./...` and `go test -race ./...` on pushes and pull
requests. You can run the same commands locally.
