/*
Interacting with Discord API
*/

package listener

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/darklab8/fl-darkbot/app/configurator"
	"github.com/darklab8/fl-darkbot/app/consoler"
	"github.com/darklab8/fl-darkbot/app/discorder"
	"github.com/darklab8/fl-darkbot/app/prometheuser"
	"github.com/darklab8/fl-darkbot/app/settings"
	"github.com/darklab8/fl-darkbot/app/settings/logus"
	"github.com/darklab8/fl-darkbot/app/settings/types"

	"github.com/darklab8/go-utils/utils"

	"github.com/bwmarrin/discordgo"
)

var (
	SlashCommandName   = settings.Env.SlashCommandRoot
	slashOptionCommand = "command"

	allowedRole  = "bot_controller"
	botCreatorID = "370435997974134785"

	discordChunkSize = 1950 // Discord message limit is 2000 chars
)
var registerOnce sync.Once

func Run() {
	dg, err := discordgo.New("Bot " + settings.Env.DiscorderBotToken)
	logus.Log.CheckFatal(err, "failed to init discord")

	if settings.Env.IsExperimental {
		dg.AddHandler(slashHandler) // Slash command (interactions are delivered regardless of intents).
		dg.AddHandler(func(s *discordgo.Session, r *discordgo.Ready) {
			registerOnce.Do(func() { registerSlashCommands(s) })
		})
	}

	is_with_intents := true
	if is_with_intents {
		dg.AddHandler(consolerHandler) // Legacy prefix commands. (Require intents)
		dg.Identify.Intents = discordgo.IntentsGuildMessages
		// dg.Identify.Intents |= discordgo.IntentsMessageContent // no idea if needed for sure. Seems to be not needed. May cause heartbeat exits
	}

	if settings.Env.IsExperimental {
		dg.LogLevel = discordgo.LogDebug
	}
	dg.AddHandler(func(s *discordgo.Session, e *discordgo.Connect) { logus.Log.Info("gateway connected") })
	dg.AddHandler(func(s *discordgo.Session, e *discordgo.Disconnect) { logus.Log.Info("gateway disconnected") })
	dg.AddHandler(func(s *discordgo.Session, e *discordgo.Ready) { logus.Log.Infoln("ready as", e.User.Username) })

	// Open a websocket connection to Discord and begin listening.
	err = dg.Open()
	logus.Log.CheckFatal(err, "error opening connection,")
	defer func() {
		err := dg.Close()
		logus.Log.CheckError(err, "listener had to be closed")
	}()

	blocked_guilds := map[string]string{}

	guilds, err := discorder.ListAllGuilds(dg)
	for _, guild := range guilds {
		if name, ok := blocked_guilds[guild.ID]; ok {
			if err := dg.GuildLeave(guild.ID); err != nil {
				logus.Log.CheckErrorln(err, "unable to leave blocked guild =", name)
			} else {
				logus.Log.Infoln("succesfully exited blocked guild =", name)
			}
		}
	}
	dg.AddHandler(func(s *discordgo.Session, g *discordgo.GuildCreate) {
		if name, ok := blocked_guilds[g.ID]; ok {
			if err := s.GuildLeave(g.ID); err != nil {
				logus.Log.CheckErrorln(err, "unable to leave blocked guild =", name)
			} else {
				logus.Log.Infoln("succesfully exited blocked guild =", name)
			}
		}
	})

	logus.Log.Info("Bot is now running.  Press CTRL-C to exit.")
	utils.SleepAwaitCtrlC()
	logus.Log.Info("gracefully closed discord conn")
}

func registerSlashCommands(dg *discordgo.Session) {
	commands := []*discordgo.ApplicationCommand{
		{
			Name:        SlashCommandName,
			Description: "Run a darkbot command (same syntax as the text prefix commands)",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionString,
					Name:        slashOptionCommand,
					Description: "Command without prefix, e.g. `base tags add foo`. Empty shows help",
					Required:    false,
				},
			},
		},
	}
	_, err := dg.ApplicationCommandBulkOverwrite(dg.State.User.ID, "", commands)
	logus.Log.CheckError(err, "failed to register slash commands")
}

// authorize is shared by prefix and slash commands.
// Returns allowed=true if the author may command the bot.
// If not allowed, deniedMsg is non empty when the user should be told about it,
// and empty when the request should be silently ignored.
func authorize(
	s *discordgo.Session,
	guildID string,
	channelID string,
	authorID string,
	member *discordgo.Member,
) (allowed bool, deniedMsg string) {
	guild, guildErr := s.Guild(guildID)

	// If not guild, then exit
	if guildErr != nil {
		return false, ""
	}
	if member == nil {
		return false, ""
	}

	isBotController := false
	gildMemberRoles, err2 := s.GuildRoles(guildID)
	if err2 == nil {
		for _, PlayerRoleID := range member.Roles {
			for _, GuildRole := range gildMemberRoles {
				if GuildRole.ID == PlayerRoleID {
					if GuildRole.Name == allowedRole {
						isBotController = true
					}
				}
			}
		}
	}

	guild_name := guild.Name

	// if not from guild owner, bot creator or person with role bot_controller, then ignore
	if guild.OwnerID != authorID &&
		botCreatorID != authorID &&
		!isBotController {
		prometheuser.ListenerIsAllowedOperations(guild_name, channelID, errors.New("not_allowed_by_listener"), "").Inc()
		return false, fmt.Sprintf("ERR access denied. You must be server owner or person with role named '%s' in order to command me!", allowedRole)
	}

	prometheuser.ListenerIsAllowedOperations(guild_name, channelID, nil, "").Inc()
	return true, ""
}

func allowedMessage(s *discordgo.Session, m *discordgo.MessageCreate) bool {
	botID := s.State.User.ID

	if m == nil {
		return false
	}
	if m.Author == nil {
		return false
	}

	messageAuthorID := m.Author.ID

	if !strings.HasPrefix(m.Content, fmt.Sprintf("%s ", settings.Env.ConsolerPrefix)) {
		return false
	}

	// TODO implement ability to allow info quering depending on some config option
	// if strings.HasPrefix(m.Content, fmt.Sprintf("%s info", settings.Env.ConsolerPrefix)) {
	// 	return true
	// }

	// Ignore all messages created by the bot itself
	// This isn't required in this specific example but it's a good practice.
	if messageAuthorID == botID {
		return false
	}

	// Bots should not command it
	if m.Author.Bot {
		return false
	}

	allowed, deniedMsg := authorize(s, m.GuildID, m.ChannelID, messageAuthorID, m.Member)
	if deniedMsg != "" {
		s.ChannelMessageSend(m.ChannelID, deniedMsg)
	}
	return allowed
}

var configur *configurator.Configurator = configurator.NewConfigurator(settings.Dbpath)

func init() {
}

func executeConsole(cmd string, channelID types.DiscordChannelID) string {
	console := consoler.NewConsoler(configur)
	return console.Execute(cmd, channelID)
}

func Chunks(s string, chunkSize int) []string {
	if len(s) == 0 {
		return nil
	}
	if chunkSize >= len(s) {
		return []string{s}
	}
	var chunks []string = make([]string, 0, (len(s)-1)/chunkSize+1)
	currentLen := 0
	currentStart := 0
	for i := range s {
		if currentLen == chunkSize {
			chunks = append(chunks, s[currentStart:i])
			currentLen = 0
			currentStart = i
		}
		currentLen++
	}
	chunks = append(chunks, s[currentStart:])
	return chunks
}

func consolerHandler(s *discordgo.Session, m *discordgo.MessageCreate) {
	prometheuser.ListenerLastUpdated = time.Now()
	is_allowed := allowedMessage(s, m)

	if !is_allowed {
		return
	}

	channelID := types.DiscordChannelID(m.ChannelID)
	rendered := executeConsole(m.Content, channelID)

	if rendered != "" {
		var err error
		chunked_strings := Chunks(rendered, discordChunkSize)
		for _, chunk_str := range chunked_strings {
			_, err := s.ChannelMessageSend(m.ChannelID, chunk_str)
			if err != nil {
				break
			}
		}
		if logus.Log.CheckWarn(err, "failed to send message of consoler") {
			s.ChannelMessageSend(m.ChannelID, fmt.Sprintln("failed to send message of consoler with reason: ", err.Error()))
		}
	}
	logus.Log.Debug("consolerHandler finished", logus.ChannelID(channelID))
}

func BuildConsoleCommand(prefix string, input string) string {
	input = strings.TrimSpace(input)
	if input == "" {
		input = "--help"
	}
	return prefix + " " + input
}

func respondEphemeral(s *discordgo.Session, i *discordgo.InteractionCreate, content string) {
	err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: content,
			Flags:   discordgo.MessageFlagsEphemeral,
		},
	})
	logus.Log.CheckWarn(err, "failed to send ephemeral slash response")
}

func slashHandler(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.Type != discordgo.InteractionApplicationCommand {
		return
	}
	data := i.ApplicationCommandData()
	if data.Name != SlashCommandName {
		return
	}
	prometheuser.ListenerLastUpdated = time.Now()

	if i.GuildID == "" || i.Member == nil || i.Member.User == nil {
		respondEphemeral(s, i, "ERR this command works only inside a server channel")
		return
	}

	allowed, deniedMsg := authorize(s, i.GuildID, i.ChannelID, i.Member.User.ID, i.Member)
	if !allowed {
		if deniedMsg == "" {
			deniedMsg = "ERR access denied"
		}
		respondEphemeral(s, i, deniedMsg)
		return
	}

	input := ""
	for _, opt := range data.Options {
		if opt.Name == slashOptionCommand {
			input = opt.StringValue()
		}
	}

	// Discord requires an answer within 3 seconds. Defer, then edit the response in place.
	// Reply stays visible to the channel, same as with prefix commands.
	err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseDeferredChannelMessageWithSource,
	})
	if logus.Log.CheckWarn(err, "failed to defer slash response") {
		return
	}

	channelID := types.DiscordChannelID(i.ChannelID)
	rendered := executeConsole(BuildConsoleCommand(settings.Env.ConsolerPrefix, input), channelID)
	if rendered == "" {
		rendered = "OK (no output)"
	}

	for index, chunk := range Chunks(rendered, discordChunkSize) {
		chunk := chunk
		var sendErr error
		if index == 0 {
			_, sendErr = s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{Content: &chunk})
		} else {
			_, sendErr = s.FollowupMessageCreate(i.Interaction, true, &discordgo.WebhookParams{Content: chunk})
		}
		if logus.Log.CheckWarn(sendErr, "failed to send slash response chunk") {
			break
		}
	}
	logus.Log.Debug("slashHandler finished", logus.ChannelID(channelID))
}
