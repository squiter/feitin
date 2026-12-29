package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
)

type multiFlag []string

func (m *multiFlag) String() string { return strings.Join(*m, ",") }
func (m *multiFlag) Set(v string) error {
	*m = append(*m, v)
	return nil
}

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "feitin-cli: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		printUsage()
		return nil
	}

	client, err := NewClient(os.Getenv("FEITIN_URL"), os.Getenv("FEITIN_TOKEN"))
	if err != nil {
		return err
	}

	cmd := args[0]
	rest := args[1:]

	switch cmd {
	case "mcp":
		return ServeMCP(ctx, client, os.Stdin, os.Stdout)

	case "me":
		fs := flag.NewFlagSet("me", flag.ContinueOnError)
		asJSON := fs.Bool("json", false, "output JSON")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		u, err := client.Me(ctx)
		if err != nil {
			return err
		}
		if *asJSON {
			return printJSON(u)
		}
		fmt.Printf("%s <%s> (role=%s, scope=%s)\n", u.DisplayName, u.Email, u.Role, u.Scope)
		return nil

	case "projects":
		fs := flag.NewFlagSet("projects", flag.ContinueOnError)
		asJSON := fs.Bool("json", false, "output JSON")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		projects, err := client.ListProjects(ctx)
		if err != nil {
			return err
		}
		if *asJSON {
			return printJSON(projects)
		}
		for _, p := range projects {
			fmt.Printf("%-36s  %-10s  %s\n", p.ID, p.Visibility, p.Name)
		}
		return nil

	case "add-project":
		fs := flag.NewFlagSet("add-project", flag.ContinueOnError)
		color := fs.String("color", "", "hex color, e.g. #b362ff")
		visibility := fs.String("visibility", "", "personal | shared (default personal)")
		asJSON := fs.Bool("json", false, "output JSON")
		if err := fs.Parse(reorderFlags(rest, map[string]bool{"color": true, "visibility": true})); err != nil {
			return err
		}
		name := strings.TrimSpace(strings.Join(fs.Args(), " "))
		if name == "" {
			return fmt.Errorf("usage: feitin-cli add-project <name> [--color #rrggbb] [--visibility personal|shared] [--json]")
		}
		project, err := client.CreateProject(ctx, CreateProjectParams{Name: name, Color: *color, Visibility: *visibility})
		if err != nil {
			return err
		}
		if *asJSON {
			return printJSON(project)
		}
		fmt.Printf("Created %s: %s\n", project.ID, project.Name)
		return nil

	case "tasks":
		fs := flag.NewFlagSet("tasks", flag.ContinueOnError)
		view := fs.String("view", "", "today | inbox | upcoming")
		project := fs.String("project", "", "project ID or name")
		completed := fs.Bool("completed", false, "include completed tasks")
		asJSON := fs.Bool("json", false, "output JSON")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		projectID := ""
		if *project != "" {
			resolved, err := client.ResolveProjectID(ctx, *project)
			if err != nil {
				return err
			}
			projectID = resolved
		}
		tasks, err := client.ListTasks(ctx, *view, projectID, *completed)
		if err != nil {
			return err
		}
		if *asJSON {
			return printJSON(tasks)
		}
		printTasks(tasks)
		return nil

	case "search":
		fs := flag.NewFlagSet("search", flag.ContinueOnError)
		completed := fs.Bool("completed", true, "include completed tasks")
		asJSON := fs.Bool("json", false, "output JSON")
		if err := fs.Parse(reorderFlags(rest, map[string]bool{})); err != nil {
			return err
		}
		query := strings.TrimSpace(strings.Join(fs.Args(), " "))
		tasks, err := client.SearchTasks(ctx, query, *completed)
		if err != nil {
			return err
		}
		if *asJSON {
			return printJSON(tasks)
		}
		printTasks(tasks)
		return nil

	case "add":
		fs := flag.NewFlagSet("add", flag.ContinueOnError)
		project := fs.String("project", "", "project ID or name")
		desc := fs.String("desc", "", "task description")
		due := fs.String("due", "", "due date YYYY-MM-DD")
		dueTime := fs.String("time", "", "due time HH:MM")
		deadline := fs.String("deadline", "", "hard deadline YYYY-MM-DD")
		priority := fs.Int("priority", 4, "priority 1..4")
		var labels multiFlag
		fs.Var(&labels, "label", "label name (repeatable)")
		asJSON := fs.Bool("json", false, "output JSON")
		valueFlags := map[string]bool{"project": true, "desc": true, "due": true, "time": true, "deadline": true, "priority": true, "label": true}
		if err := fs.Parse(reorderFlags(rest, valueFlags)); err != nil {
			return err
		}
		title := strings.TrimSpace(strings.Join(fs.Args(), " "))
		if title == "" {
			return fmt.Errorf("usage: feitin-cli add <title> [--desc ...] [--project ...] [--due YYYY-MM-DD] [--time HH:MM] [--deadline YYYY-MM-DD] [--priority 1..4] [--label tag]")
		}
		params := CreateTaskParams{
			Title:       title,
			Description: *desc,
			Priority:    *priority,
			Labels:      labels,
		}
		if *project != "" {
			resolved, err := client.ResolveProjectID(ctx, *project)
			if err != nil {
				return err
			}
			params.ProjectID = &resolved
		}
		if *due != "" {
			params.DueDate = due
		}
		if *dueTime != "" {
			params.DueTime = dueTime
		}
		if *deadline != "" {
			params.DeadlineDate = deadline
		}
		task, err := client.CreateTask(ctx, params)
		if err != nil {
			return err
		}
		if *asJSON {
			return printJSON(task)
		}
		fmt.Printf("Created %s: %s\n", task.ID, task.Title)
		return nil

	case "comments":
		fs := flag.NewFlagSet("comments", flag.ContinueOnError)
		asJSON := fs.Bool("json", false, "output JSON")
		if err := fs.Parse(reorderFlags(rest, map[string]bool{})); err != nil {
			return err
		}
		if fs.NArg() != 1 {
			return fmt.Errorf("usage: feitin-cli comments <task-id|code> [--json]")
		}
		comments, err := client.ListTaskComments(ctx, fs.Arg(0))
		if err != nil {
			return err
		}
		if *asJSON {
			return printJSON(comments)
		}
		for _, c := range comments {
			fmt.Printf("%s  %s\n%s\n\n", c.CreatedAt, c.AuthorName, c.Body)
		}
		return nil

	case "comment":
		if len(rest) < 2 {
			return fmt.Errorf("usage: feitin-cli comment <task-id|code> <text>")
		}
		comment, err := client.CreateTaskComment(ctx, rest[0], CommentParams{Body: strings.Join(rest[1:], " ")})
		if err != nil {
			return err
		}
		fmt.Printf("Commented %s\n", comment.ID)
		return nil

	case "done":
		if len(rest) == 0 {
			return fmt.Errorf("usage: feitin-cli done <task-id>")
		}
		task, err := client.CompleteTask(ctx, rest[0])
		if err != nil {
			return err
		}
		fmt.Printf("Completed %s: %s\n", task.ID, task.Title)
		return nil

	case "reopen":
		if len(rest) == 0 {
			return fmt.Errorf("usage: feitin-cli reopen <task-id>")
		}
		task, err := client.ReopenTask(ctx, rest[0])
		if err != nil {
			return err
		}
		fmt.Printf("Reopened %s: %s\n", task.ID, task.Title)
		return nil

	case "delete":
		if len(rest) == 0 {
			return fmt.Errorf("usage: feitin-cli delete <task-id>")
		}
		if err := client.DeleteTask(ctx, rest[0]); err != nil {
			return err
		}
		fmt.Printf("Deleted %s\n", rest[0])
		return nil

	default:
		printUsage()
		return fmt.Errorf("unknown command %q", cmd)
	}
}

// reorderFlags moves --flag / -flag arguments ahead of positional arguments so Go's stdlib
// flag.FlagSet parses commands like `feitin-cli add "Buy milk" --priority 1 --json` naturally.
func reorderFlags(args []string, valueFlags map[string]bool) []string {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			flags = append(flags, a)
			name := strings.TrimLeft(a, "-")
			if !strings.Contains(name, "=") && valueFlags[name] && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		pos = append(pos, a)
	}
	return append(flags, pos...)
}

func printTasks(tasks []Task) {
	if len(tasks) == 0 {
		fmt.Println("(no tasks)")
		return
	}
	for _, t := range tasks {
		check := "[ ]"
		if t.CompletedAt != nil {
			check = "[x]"
		}
		meta := ""
		if t.Priority >= 1 && t.Priority <= 3 {
			meta += fmt.Sprintf(" [P%d]", t.Priority)
		}
		if t.DueDate != nil {
			meta += " due:" + *t.DueDate
			if t.DueTime != nil {
				meta += " " + *t.DueTime
			}
		}
		if len(t.Labels) > 0 {
			for _, l := range t.Labels {
				meta += " @" + l
			}
		}
		fmt.Printf("%s %s  %-7s %s%s\n", check, t.ID, t.Code, t.Title, meta)
	}
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func printUsage() {
	fmt.Print(`feitin-cli — Feitin terminal CLI & stdio MCP server

Environment:
  FEITIN_URL    Base URL of your Feitin instance (e.g. https://feitin.example.com)
  FEITIN_TOKEN  Personal Access Token (ftn_...) created in Settings -> Tokens de API

Commands:
  me                                  Show authenticated user
  projects [--json]                   List projects/lists
  add-project <name> [--color #rrggbb] [--visibility personal|shared] [--json]
  tasks [--view today|inbox|upcoming] [--project <id|name>] [--completed] [--json]
  search <query> [--completed] [--json]
  add <title> [--project <id|name>] [--due YYYY-MM-DD] [--time HH:MM] [--priority 1..4] [--label tag] [--json]
  done <task-id|code>                 Mark task completed
  reopen <task-id|code>               Reopen completed task
  delete <task-id|code>               Delete task
  comments <task-id|code> [--json]    List task comments
  comment <task-id|code> <text>       Add a comment to a task
  mcp                                 Run stdio JSON-RPC 2.0 MCP server
`)
}
