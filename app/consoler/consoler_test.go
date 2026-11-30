package consoler

import (
	"testing"

	"github.com/darklab8/fl-darkbot/app/configurator"
	"github.com/darklab8/fl-darkbot/app/settings"
	"github.com/darklab8/fl-darkbot/app/settings/types"

	"github.com/stretchr/testify/assert"
)

func TestGettingOutput(t *testing.T) {
	configurator.FixtureMigrator(func(dbpath types.Dbpath) {
		channelID, _ := configurator.FixtureChannel(dbpath)

		assert.Contains(t, NewConsoler(configurator.NewConfigurator(dbpath)).Execute(settings.Env.ConsolerPrefix+" ping", channelID), "Pong!")
	})
}

func TestGrabStdout(t *testing.T) {
	configurator.FixtureMigrator(func(dbpath types.Dbpath) {
		channelID, _ := configurator.FixtureChannel(dbpath)
		c := NewConsoler(configurator.NewConfigurator(dbpath))
		result := c.Execute(settings.Env.ConsolerPrefix+" ping --help", channelID)

		assert.Contains(t, result, "\nFlags:\n  -h, --help   ")
	})
}

func TestAddBaseTag(t *testing.T) {
	configurator.FixtureMigrator(func(dbpath types.Dbpath) {
		channelID, _ := configurator.FixtureChannel(dbpath)
		assert.Contains(t, NewConsoler(configurator.NewConfigurator(dbpath)).Execute(settings.Env.ConsolerPrefix+` base tags add "bla bla" sdf`, channelID), "OK tags are added")
	})
}

func TestSystemCommands(t *testing.T) {
	configurator.FixtureMigrator(func(dbpath types.Dbpath) {
		channelID, _ := configurator.FixtureChannel(dbpath)
		cons := NewConsoler(configurator.NewConfigurator(dbpath))
		result := cons.Execute(settings.Env.ConsolerPrefix+` base --help`, channelID)
		_ = result
		assert.Contains(t, result, "Base commands")
	})
}

func TestAddForumIgnore(t *testing.T) {
	configurator.FixtureMigrator(func(dbpath types.Dbpath) {
		channelID, _ := configurator.FixtureChannel(dbpath)
		configur := configurator.NewConfigurator(dbpath)
		response := NewConsoler(configur).Execute(settings.Env.ConsolerPrefix+` forum thread ignore add Soundtrack`, channelID)
		response2 := NewConsoler(configur).Execute(settings.Env.ConsolerPrefix+` forum thread watch list`, channelID)

		_ = response
		_ = response2
		// assert.Contains(t, )
	})
}
