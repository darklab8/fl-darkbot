/*
interface
- to capture message history from channel (internal)
- to create or replace message in channel (public?)
- delete message from channel (public?)
*/

package discorder

import (
	"fmt"
	"time"

	"github.com/darklab8/fl-darkbot/app/scrappy/player"
	"github.com/darklab8/fl-darkbot/app/settings"
	"github.com/darklab8/fl-darkbot/app/settings/logus"
	"github.com/darklab8/fl-darkbot/app/settings/types"
	"github.com/darklab8/go-utils/utils/timeit"

	"github.com/bwmarrin/discordgo"
)

type Discorder struct {
	dg             *discordgo.Session
	with_websocket bool
}

func (d *Discorder) GetDiscordSession() *discordgo.Session {
	return d.dg
}

type DiscorderOption func(d *Discorder)

func WithWebSocket() DiscorderOption {
	return func(d *Discorder) {
		d.with_websocket = true
	}
}

func NewClient(opts ...DiscorderOption) *Discorder {
	d := &Discorder{}
	for _, opt := range opts {
		opt(d)
	}

	dg, err := discordgo.New("Bot " + settings.Env.DiscorderBotToken)
	logus.Log.CheckFatal(err, "failed to init discord")

	// May be not necessary
	dg.Identify.Presence = discordgo.GatewayStatusUpdate{
		Status: "online",
		Game: discordgo.Activity{
			Type: discordgo.ActivityTypeGame,
			Name: "Init",
		},
	}

	if d.with_websocket {
		// Open a websocket connection to Discord and begin listening.
		err = dg.Open()
		logus.Log.CheckFatal(err, "error opening connection,")
		defer dg.Close()
	}

	d.dg = dg
	return d
}

func (d *Discorder) SengMessage(channelID types.DiscordChannelID, content string) error {
	_, err := d.dg.ChannelMessageSend(string(channelID), content)
	logus.Log.Debug("sending msg to channe",
		logus.MsgContent(content),
		logus.ChannelID(channelID),
	)
	logus.Log.CheckWarn(err, "failed sending message in discorder", logus.ChannelID(channelID))
	return err
}

func (d *Discorder) EditMessage(channelID types.DiscordChannelID, messageID types.DiscordMessageID, content string) error {
	var err error
	timeit.NewTimerMFL(fmt.Sprintf("Discorder.EditMessage content=%s", content), func() {
		msg, err := d.dg.ChannelMessageEdit(string(channelID), string(messageID), content)
		logus.Log.CheckWarn(err, "failed editing message in discorder", logus.ChannelID(channelID))
		logus.Log.Debug(fmt.Sprintf("Discorder.EditMessage.msg=%v", msg))
	}, logus.ChannelID(channelID), logus.MessageID(messageID))
	return err
}

func (d *Discorder) DeleteMessage(channelID types.DiscordChannelID, messageID types.DiscordMessageID) error {
	err := d.dg.ChannelMessageDelete(string(channelID), string(messageID))
	logus.Log.CheckWarn(err, "failed deleting message in discorder", logus.ChannelID(channelID))
	return err
}

type DiscordMessage struct {
	ID               types.DiscordMessageID
	Content          string
	Timestamp        time.Time
	Embeds           []*discordgo.MessageEmbed
	RequiresRecreate bool
}

/* 0 msg returns is the most new, 100 is the most ancient*/
func (d *Discorder) GetLatestMessages(channelID types.DiscordChannelID) ([]*DiscordMessage, error) {
	messagesLimitToGrab := 100 // max 100
	messages, err := d.dg.ChannelMessages(string(channelID), messagesLimitToGrab, "", "", "")
	if logus.Log.CheckWarn(err, "Unable to get messages from channelId=", logus.ChannelID(channelID)) {
		return []*DiscordMessage{}, err
	}

	result := []*DiscordMessage{}

	for _, msg := range messages {
		result = append(result, &DiscordMessage{
			ID:        types.DiscordMessageID(msg.ID),
			Content:   msg.Content,
			Timestamp: msg.Timestamp,
			Embeds:    msg.Embeds,
		})
	}

	return result, nil
}

func (d *Discorder) SetPressence(msg string) {
	err := d.dg.UpdateGameStatus(0, msg)
	logus.Log.CheckWarn(err, "unable to set presence")
}

func (d *Discorder) ReceivePlayers(p *player.PlayerStorage) {
	latest_record, err := p.GetLatestRecord()
	if logus.Log.CheckWarn(err, "failed to get record for pressence update") {
		return
	}
	d.SetPressence(fmt.Sprintf("with %d/255 players", len(latest_record.List)))
}

func (d *Discorder) GetOwnerID(channelID types.DiscordChannelID) (types.DiscordOwnerID, error) {
	channel, err := d.dg.Channel(string(channelID))
	if logus.Log.CheckError(err, "discord is not connected") {
		return types.DiscordOwnerID(""), err
	}
	channel_owner := types.DiscordOwnerID(channel.OwnerID)

	logus.Log.Debug("channel.OwnerID=", logus.OwnerID(channel_owner))
	guildID := channel.GuildID

	guild, err := d.dg.Guild(guildID)

	if logus.Log.CheckWarn(err, "unable to get Guild Owner", logus.ChannelID(channelID)) {
		return "", err
	}
	logus.Log.CheckWarn(err, "Failed getting Guild ID")
	guild_owner_id := types.DiscordOwnerID(guild.OwnerID)
	logus.Log.Debug("guild.OwnerID=", logus.OwnerID(guild_owner_id))

	return guild_owner_id, nil
}

type Deduplicator struct {
	dupCheckers []func() bool
}

type DuplicatedError struct {
}

func (d DuplicatedError) Error() string { return "This msg is duplicated" }

func NewDeduplicator(isDuplicaters ...func() bool) *Deduplicator {
	d := &Deduplicator{
		dupCheckers: isDuplicaters,
	}
	return d
}

func (d *Deduplicator) isDuplicated() bool {
	for _, isDup := range d.dupCheckers {
		if isDup() {
			return true
		}
	}
	return false
}

func (d *Discorder) SendDeduplicatedMsg(
	deduplicator *Deduplicator,
	channel types.DiscordChannelID,
	send_callback func(channel types.DiscordChannelID, dg *discordgo.Session) error,
) error {
	if deduplicator.isDuplicated() {
		logus.Log.Debug("not sending duplicated", logus.ChannelID(channel))
		return DuplicatedError{}
	}

	err := send_callback(channel, d.dg)
	logus.Log.CheckWarn(err, "failed sending message in discorder", logus.ChannelID(channel))
	return err
}

func ListAllGuilds(s *discordgo.Session) ([]*discordgo.UserGuild, error) {
	var all []*discordgo.UserGuild
	afterID := ""
	for {
		// limit max is 200
		page, err := s.UserGuilds(200, "", afterID, true) // true = with_counts
		if err != nil {
			return nil, err
		}
		all = append(all, page...)
		if len(page) < 200 {
			break
		}
		afterID = page[len(page)-1].ID
	}
	return all, nil
}
