package userinterface

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/MikePors/strigidae/internal/config"
	"github.com/MikePors/strigidae/internal/golden"
)

func TestCommandHelp(test *testing.T) {
	for _, testCase := range []struct {
		name string
		want string
	}{
		{"set", ":set [option ... | all]"},
		{"quit", "close the current view"},
		{":quit", "close the current view"},
		{"edit-comment", "Keys: e"},
		{"config", "wrapscan"},
		{":config", "describe this plugin"},
		{"ask", "run the configured plugin on lines"},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			model := sizedModel(100, 24)
			model.commandHelp = []CommandHelp{{Name: "edit-comment", Description: "edit the selected comment", Keys: []string{"e"}, View: "Pull request workspace"}}
			model.pluginCommands = []PluginCommand{{Name: "config", Description: "describe this plugin"}, {Name: "ask", Target: config.TargetLines}}
			enterLine(model, "help "+testCase.name)
			if !model.showHelp || !strings.Contains(screen(model), testCase.want) {
				test.Fatalf("wanted %q in help:\n%s", testCase.want, screen(model))
			}
			if testCase.name == "edit-comment" {
				golden.Assert(test, "help_command", screen(model), false)
			}
		})
	}
}

func TestCommandHelpCompletionAcrossViews(test *testing.T) {
	model := sizedModel(100, 24)
	model.commandHelp = []CommandHelp{{Name: "merge"}, {Name: "copy-url"}, {Name: "copy-url"}}
	model.pluginCommands = []PluginCommand{{Name: "config"}, {Name: "ask"}}
	_, candidates, _ := model.completionCandidates("help ")
	for _, name := range []string{"merge", "copy-url", "config", ":config", "ask", "quit"} {
		if !slices.Contains(candidates, name) {
			test.Errorf("missing %s from %v", name, candidates)
		}
	}
	count := 0
	for _, candidate := range candidates {
		if candidate == "copy-url" {
			count++
		}
	}
	if count != 1 {
		test.Errorf("copy-url appears %d times, want once: %v", count, candidates)
	}
	if slices.Contains(candidates, ":copy-url") {
		test.Errorf("duplicate view created a false topic clash: %v", candidates)
	}
	typeKeys(model, "help :conf", "tab")
	if got := model.commandLine.input.Value(); got != "help :config" {
		test.Errorf("completion = %q", got)
	}
}

func TestCommandHelpWrapsAndCleansPluginText(test *testing.T) {
	model := sizedModel(100, 30)
	model.pluginCommands = []PluginCommand{{Name: "ask", Description: "Explain \x1b[31mthis long plugin description with several words and no terminal escapes"}}
	enterLine(model, "help ask")
	wide := len(model.helpLines())
	model.Update(tea.WindowSizeMsg{Width: 30, Height: 30})
	if len(model.helpLines()) <= wide {
		test.Fatal("description did not wrap on resize")
	}
	for _, line := range model.helpLines() {
		if strings.Contains(line, "\x1b[31m") {
			test.Fatal("plugin injected styling")
		}
		if lipgloss.Width(line) > 28 {
			test.Errorf("line overflows: %q", ansi.Strip(line))
		}
	}
	golden.Assert(test, "help_plugin_narrow", screen(model), false)
	// Search is shared with the other help pages.
	press(model, "/")
	for _, character := range "plugin" {
		press(model, string(character))
	}
	follow(model, press(model, "enter"))
	if !strings.Contains(screen(model), "plugin") {
		test.Fatal("search lost the help body")
	}
	press(model, "esc")
	if !model.showHelp {
		test.Fatal("first escape should clear the search")
	}
	press(model, "esc")
	if model.showHelp {
		test.Fatal("second escape should close help")
	}
}

func TestShellCommandHelpIsComplete(test *testing.T) {
	for _, definition := range commandTable() {
		if strings.TrimSpace(definition.description) == "" {
			test.Errorf("command %v has no help text", definition.names)
		}
		for _, name := range definition.names {
			model := sizedModel(120, 30)
			enterLine(model, "help "+name)
			if !model.showHelp || model.helpContent != helpCommandPage {
				test.Errorf("command %s did not open command help", name)
			}
		}
	}
}

func TestSharedCommandHelpShowsEveryView(test *testing.T) {
	model := sizedModel(100, 30)
	model.commandHelp = []CommandHelp{
		{Name: "copy-url", Description: "copy the selected row", View: "Dashboard"},
		{Name: "copy-url", Description: "copy the open pull request", View: "Pull request workspace"},
	}
	enterLine(model, "help copy-url")
	for _, want := range []string{"copy the selected row", "copy the open pull request", "Views: Dashboard", "Views: Pull request workspace"} {
		if !strings.Contains(screen(model), want) {
			test.Errorf("help lacks %q", want)
		}
	}
}

// commandListFixture is a model with commands in two views, a command shared
// by both and a configured plugin.
func commandListFixture(width, height int) *Model {
	model := sizedModel(width, height)
	model.commandHelp = []CommandHelp{
		{Name: "merge", Arguments: "[method]", Description: "merge the pull request", View: "Pull request workspace"},
		{Name: "copy-url", Description: "copy the selected row", View: "Dashboard"},
		{Name: "copy-url", Description: "copy the open pull request", View: "Pull request workspace"},
	}
	model.pluginCommands = []PluginCommand{{Name: "ask", Description: "ask a question about the lines", Target: config.TargetLines}}
	return model
}

func TestHelpCommandsListsEveryCommandOncePerView(test *testing.T) {
	model := commandListFixture(120, 80)
	enterLine(model, "help commands")
	if !model.showHelp || model.helpContent != helpCommands {
		test.Fatal("help commands did not open the command list")
	}
	text := screen(model)
	if !strings.HasPrefix(strings.Join(strings.Fields(strings.Split(text, "\n")[0]), " "), "Help: commands ?") {
		test.Errorf("title line = %q", strings.Split(text, "\n")[0])
	}
	body := ansi.Strip(strings.Join(model.helpLines(), "\n"))
	flat := strings.Join(strings.Fields(body), " ") // a description may wrap
	for _, command := range model.allCommandHelp() {
		if !strings.Contains(flat, commandUsage(command)+" "+command.Description) {
			test.Errorf("command %q (%s) is not listed with its description", commandUsage(command), command.View)
		}
	}
	if got := strings.Count(body, ":copy-url"); got != 2 {
		test.Errorf(":copy-url listed %d times, want once per view (2)", got)
	}
	for _, heading := range []string{"Every view", "Dashboard", "Pull request workspace"} {
		if got := strings.Count(body, heading+"\n"); got != 1 {
			test.Errorf("heading %q appears %d times, want 1", heading, got)
		}
	}
	if !strings.Contains(body, ":ask [arguments]") {
		test.Errorf("the configured plugin is not listed:\n%s", body)
	}
}

func TestHelpListsTheCommandsTopic(test *testing.T) {
	model := commandListFixture(120, 40)
	enterLine(model, "help")
	if !strings.Contains(screen(model), "commands") {
		test.Errorf(":help does not list the commands topic:\n%s", screen(model))
	}
}

// Plugin text is configured by the user and reaches the page through the
// command list, so it must not carry an escape to the terminal.
func TestHelpCommandsCleansUntrustedText(test *testing.T) {
	model := commandListFixture(120, 80)
	model.pluginCommands = []PluginCommand{{Name: "ask", Description: "explain \x1b[31mthis"}}
	model.commandHelp = append(model.commandHelp, CommandHelp{Name: "x\x1b[31my", Arguments: "[a\x1b[32mb]", Description: "d", View: "View\x1b[33mName"})
	enterLine(model, "help commands")
	// Clean turns the escape byte into a space, leaving the rest as plain text.
	text := strings.Join(strings.Fields(screen(model)), " ")
	for _, want := range []string{"explain [31mthis", ":x [31my [a [32mb]", "View [33mName"} {
		if !strings.Contains(text, want) {
			test.Errorf("page lacks the cleaned text %q:\n%s", want, screen(model))
		}
	}
	for _, line := range model.helpLines() {
		for _, injected := range []string{"\x1b[31m", "\x1b[32m", "\x1b[33m"} {
			if strings.Contains(line, injected) {
				test.Errorf("untrusted styling reached the page: %q", line)
			}
		}
	}
}

func TestHelpCommandsGoldens(test *testing.T) {
	for _, size := range []struct{ width, height int }{{100, 24}, {40, 30}} {
		model := commandListFixture(size.width, size.height)
		enterLine(model, "help commands")
		golden.Assert(test, fmt.Sprintf("help_commands_%d", size.width), screen(model), false)
	}
}
