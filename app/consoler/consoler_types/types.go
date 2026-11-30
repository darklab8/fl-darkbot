package consoler_types

import "github.com/darklab8/fl-darkbot/app/settings/types"

type ChannelParams struct {
	channelID types.DiscordChannelID
}

func (c *ChannelParams) SetChannelID(channelID types.DiscordChannelID) {
	c.channelID = channelID
}

func NewChannelParams(
	channelID types.DiscordChannelID,

) *ChannelParams {
	return &ChannelParams{channelID: channelID}
}

func (c ChannelParams) GetChannelID() types.DiscordChannelID { return c.channelID }
