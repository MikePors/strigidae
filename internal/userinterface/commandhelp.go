package userinterface

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/MikePors/strigidae/internal/userinterface/terminaltext"
)

// CommandHelp describes a command in one view. Commands shared by views have
// one entry per view, preserving each view's description and bindings.
type CommandHelp struct {
	// Name is the command or alias, without its leading colon.
	Name string
	// Arguments is the usage suffix, including optional or required markers.
	Arguments string
	// Description is the help text from the command's registry.
	Description string
	// Keys lists the key sequences that invoke this command's action.
	Keys []string
	// View names the view in which the command works.
	View string
}

func (model *Model) allCommandHelp() []CommandHelp {
	var commands []CommandHelp
	for _, definition := range commandTable() {
		for _, name := range definition.names {
			commands = append(commands, CommandHelp{Name: name, Arguments: definition.arguments, Description: definition.description, View: "Every view"})
		}
	}
	commands = append(commands, model.commandHelp...)
	for _, plugin := range model.pluginCommands {
		description := plugin.Description
		if strings.TrimSpace(description) == "" {
			description = "run the configured plugin on " + string(plugin.Target)
		}
		commands = append(commands, CommandHelp{Name: plugin.Name, Arguments: "[arguments]", Description: description, View: "Pull request workspace"})
	}
	return commands
}

func (model *Model) commandHelpLines(width int) []string {
	var lines []string
	for _, command := range model.allCommandHelp() {
		if command.Name != model.helpCommandName {
			continue
		}
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		for _, line := range wrapWords(commandUsage(command), width) {
			lines = append(lines, model.theme.HelpKey.Render(line))
		}
		lines = append(lines, "")
		for _, line := range wrapWords(terminaltext.Clean(command.Description), width) {
			lines = append(lines, model.theme.HelpDescription.Render(line))
		}
		bound := "none"
		if len(command.Keys) > 0 {
			bound = strings.Join(command.Keys, ", ")
		}
		for _, text := range []string{"Keys: " + bound, "Views: " + command.View} {
			for _, line := range wrapWords(terminaltext.Clean(text), width) {
				lines = append(lines, model.theme.HelpDescription.Render(line))
			}
		}
	}
	return lines
}

// commandUsage is how a command is written on the command line.
func commandUsage(command CommandHelp) string {
	usage := ":" + command.Name
	if command.Arguments != "" {
		usage += " " + command.Arguments
	}
	return terminaltext.Clean(usage)
}

// commandListGap is the space between the usage column and the descriptions.
const commandListGap = 2

// commandListLines lays out every command under the name of its view, in the
// order the views first appear, each with its usage and description. With room
// for a description column of at least minimumDescriptionWidth the usages
// share one column; otherwise each description is stacked under its usage.
func (model *Model) commandListLines(width int) []string {
	var views []string
	byView := map[string][]CommandHelp{}
	usageWidth := 0
	for _, command := range model.allCommandHelp() {
		if _, seen := byView[command.View]; !seen {
			views = append(views, command.View)
		}
		byView[command.View] = append(byView[command.View], command)
		usageWidth = max(usageWidth, lipgloss.Width(commandUsage(command)))
	}
	stacked := width-usageWidth-commandListGap < minimumDescriptionWidth
	var lines []string
	for index, view := range views {
		if index > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, model.theme.HelpSection.Render(terminaltext.Clean(view)))
		for _, command := range byView[view] {
			lines = append(lines, model.commandListRow(command, usageWidth, width, stacked)...)
		}
	}
	return lines
}

// commandListRow is one command: its usage and wrapped description side by
// side, or the description on the lines under the usage when stacked.
func (model *Model) commandListRow(command CommandHelp, usageWidth, width int, stacked bool) []string {
	usage := commandUsage(command)
	description := terminaltext.Clean(command.Description)
	var lines []string
	if stacked {
		for _, line := range wrapWords(usage, width) {
			lines = append(lines, model.theme.HelpKey.Render(line))
		}
		indent := strings.Repeat(" ", stackedIndent)
		for _, line := range wrapWords(description, width-stackedIndent) {
			lines = append(lines, indent+model.theme.HelpDescription.Render(line))
		}
		return lines
	}
	descriptionLines := wrapWords(description, width-usageWidth-commandListGap)
	pad := strings.Repeat(" ", usageWidth-lipgloss.Width(usage)+commandListGap)
	lines = append(lines, model.theme.HelpKey.Render(usage)+pad+model.theme.HelpDescription.Render(descriptionLines[0]))
	indent := strings.Repeat(" ", usageWidth+commandListGap)
	for _, line := range descriptionLines[1:] {
		lines = append(lines, indent+model.theme.HelpDescription.Render(line))
	}
	return lines
}
