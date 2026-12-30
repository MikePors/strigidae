package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/MikePors/strigidae/internal/github"
	"github.com/MikePors/strigidae/internal/github/fake"
	"github.com/MikePors/strigidae/internal/userinterface"
	"github.com/MikePors/strigidae/internal/userinterface/theme"
	"github.com/MikePors/strigidae/internal/userinterface/views/dashboard"
	"github.com/MikePors/strigidae/internal/userinterface/views/pullrequestlist"
	"github.com/MikePors/strigidae/internal/userinterface/views/workspace"
)

func TestEveryRegisteredCommandHasHelp(test *testing.T) {
	descriptions := viewCommandHelp()
	for _, name := range viewCommands() {
		found := false
		for _, description := range descriptions {
			if description.Name != name {
				continue
			}
			found = true
			if strings.TrimSpace(description.Description) == "" || description.View == "" {
				test.Errorf("command %s has incomplete help: %+v", name, description)
			}
		}
		if !found {
			test.Errorf("registered command %s has no help", name)
		}
	}
}

// ":help commands" is the root's page, so it must list every registered view
// command whichever view is on top.
func TestHelpCommandsListsEveryViewCommandFromEveryView(test *testing.T) {
	repository := github.Repository{Owner: "o", Name: "r"}
	views := map[string]userinterface.View{
		"list":      pullrequestlist.New(fake.New(), repository, nil, theme.Default(), pullrequestlist.Options{}),
		"dashboard": dashboard.New(fake.New(), nil, theme.Default(), dashboard.Options{}),
		"workspace": workspace.New(fake.New(), repository, 1),
	}
	for name, view := range views {
		test.Run(name, func(test *testing.T) {
			model := userinterface.New(view, theme.Default(), userinterface.Options{
				ViewCommands: viewCommands(),
				CommandHelp:  viewCommandHelp(),
			})
			model.Update(tea.WindowSizeMsg{Width: 200, Height: 400})
			for _, character := range ":help commands" {
				model.Update(tea.KeyPressMsg{Code: character, Text: string(character)})
			}
			_, command := model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
			if command == nil {
				test.Fatal("enter produced no command")
			}
			model.Update(command()) // the root opens the overlay on the help request
			text := strings.Join(strings.Fields(ansi.Strip(model.View().Content)), " ")
			if !strings.Contains(text, "Help: commands") {
				test.Fatalf("the command list did not open:\n%s", text)
			}
			// The headings are written out so that a view dropped from
			// viewCommandHelp cannot also drop out of the expectation.
			for _, heading := range []string{"Every view", "Pull request list", "Dashboard", "Pull request workspace"} {
				if !strings.Contains(text, heading) {
					test.Errorf("view %q has no group on the page", heading)
				}
			}
			for _, command := range viewCommandHelp() {
				usage := ":" + command.Name
				if command.Arguments != "" {
					usage += " " + command.Arguments
				}
				want := strings.Join(strings.Fields(usage+" "+command.Description), " ")
				if !strings.Contains(text, want) {
					test.Errorf("command %s (%s) is not listed with its usage and description", command.Name, command.View)
				}
			}
		})
	}
}
