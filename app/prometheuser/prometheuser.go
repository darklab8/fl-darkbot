package prometheuser

import (
	"fmt"
	"html"
	"net/http"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/darklab8/fl-darkbot/app/configurator"
	"github.com/darklab8/fl-darkbot/app/discorder"
	"github.com/darklab8/fl-darkbot/app/settings"
	"github.com/darklab8/fl-darkbot/app/settings/logus"
	"github.com/darklab8/go-utils/typelog"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/collectors/version"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	ver "github.com/prometheus/common/version"
)

var (
	channelsPerGuilds *prometheus.GaugeVec = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "darkbot_guilds_channels_gauge",
		Help: "The total number of channels used per guild",
	}, []string{"guild_name", "channel_id"})
	guildAppriximateMembersCount *prometheus.GaugeVec = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "darkbot_guilds_members_approximate_total_count",
		Help: "Member count per guild",
	}, []string{"guild_name"})
	guildAppriximatePressenceCount *prometheus.GaugeVec = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "darkbot_guilds_pressence_approximate_count",
		Help: "Member count per guild",
	}, []string{"guild_name"})

	listenerAllowedOperations *prometheus.CounterVec = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "darkbot_listener_allowed_requests_count",
		Help: "Requests incoming to listener from Discord. Contains error if not allowed",
	}, []string{"guild_name", "channel_id", "error", "command"})
	ListenerKindOperation *prometheus.CounterVec = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "darkbot_listener_kind_operation",
		Help: "Which commands are invoked",
	}, []string{"channel_id", "command"})

	viewerOperations *prometheus.CounterVec = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "darkbot_viewer_requests_count",
		Help: "Requests sent by viewer to handle table renderings. Contain error if smth went wrong",
	}, []string{"guild_name", "channel_id", "error"})

	upTime prometheus.Counter = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "darkbot_uptime_seconds",
		Help: "Uptime in seconds",
	})
)

func init() {
	// Create non-global registry.
	newreg := prometheus.NewRegistry()
	reg := prometheus.WrapRegistererWith(
		prometheus.Labels{
			"environment": settings.Env.Environment,
			"version_id":  ver.Version,
			"project":     "darkbot",
		}, newreg)
	reg.MustRegister(
		channelsPerGuilds,
		guildAppriximateMembersCount,
		guildAppriximatePressenceCount,
		listenerAllowedOperations,
		ListenerKindOperation,
		viewerOperations,
		upTime,
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		version.NewCollector("darkbot"),
		typelog.MetricMsgsTotal,
	)

	http.Handle(
		"/metrics", promhttp.HandlerFor(
			newreg,
			promhttp.HandlerOpts{}),
	)
}

func ChannelsPerGuild(GuildID string, ChannelID string) prometheus.Gauge {
	return channelsPerGuilds.WithLabelValues(GuildID, ChannelID)
}
func ListenerIsAllowedOperations(GuildID string, ChannelID string, Error error, command string) prometheus.Counter {
	var StrError string
	if Error != nil {
		StrError = Error.Error()
	}
	return listenerAllowedOperations.WithLabelValues(GuildID, ChannelID, StrError, command)
}
func ViewerOperations(GuildID string, ChannelID string, Error error) prometheus.Counter {
	var StrError string
	if Error != nil {
		StrError = Error.Error()
	}
	return viewerOperations.With(prometheus.Labels{
		"guild_name": GuildID,
		"channel_id": ChannelID,
		"error":      StrError,
	})
}

func addMapGuildChannelValue(a_map map[string]map[string]int, guild string, channel_id string, value int) {
	guild_map, ok := a_map[guild]

	if !ok {
		guild_map = make(map[string]int)
		a_map[guild] = guild_map
	}

	guild_map[channel_id] += value
}

func listAllGuilds(s *discordgo.Session) ([]*discordgo.UserGuild, error) {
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

func Update(dg *discorder.Discorder, channels configurator.ConfiguratorChannel) {
	var members_count_by_guild map[string]int = make(map[string]int)
	var pressence_count_by_guild map[string]int = make(map[string]int)
	var channels_count_by_guild map[string]map[string]int = make(map[string]map[string]int)

	guilds, err := listAllGuilds(dg.GetDiscordSession())
	if !logus.Log.CheckError(err, "unable to get all guilds") {
		for _, guild := range guilds {
			if guild, err := dg.GetDiscordSession().GuildWithCounts(guild.ID); err == nil {
				members_count_by_guild[guild.Name] = guild.ApproximateMemberCount
				pressence_count_by_guild[guild.Name] = guild.ApproximatePresenceCount
			}
		}
	}

	channelIDs, _ := channels.List()

	for _, channel := range channelIDs {
		_, err := dg.GetLatestMessages(channel)
		logus.Log.CheckError(err, "prometheuser: unable to get msgs")

		if ch, err := dg.GetDiscordSession().Channel(string(channel)); err == nil {
			if guild, err := dg.GetDiscordSession().Guild(ch.GuildID); err == nil {
				addMapGuildChannelValue(channels_count_by_guild, guild.Name, string(channel), 1)
			}
		}
		if err != nil {
			addMapGuildChannelValue(channels_count_by_guild, "unknown", string(channel), 1)
		}

		time.Sleep(time.Second * 3)
	}

	channelsPerGuilds.Reset()
	for guild_name, channels := range channels_count_by_guild {
		for channel_id, count := range channels {
			ChannelsPerGuild(guild_name, channel_id).Set(float64(count))
		}
	}

	guildAppriximateMembersCount.Reset()
	for guild_name, member_count := range members_count_by_guild {
		guildAppriximateMembersCount.WithLabelValues(guild_name).Set(float64(member_count))
	}
	guildAppriximatePressenceCount.Reset()
	for guild_name, member_count := range pressence_count_by_guild {
		guildAppriximatePressenceCount.WithLabelValues(guild_name).Set(float64(member_count))
	}
}

func Prometheuser(dg *discorder.Discorder) {
	channels := configurator.NewConfiguratorChannel(configurator.NewConfigurator(settings.Dbpath))

	go func() {
		for {
			Update(dg, channels)
			time.Sleep(time.Minute)
		}
	}()

	go func() {
		for {
			upTime.Add(60)
			time.Sleep(time.Minute)
		}
	}()

	// http.Handle("/metrics", promhttp.Handler())
	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {

		if time.Since(ScrappyLastUpdated) > time.Minute*60 {
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprintf(w, "scrappy last update was too long ago")
			return
		}

		if time.Since(ForumerLastUpdated) > time.Minute*60 {
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprintf(w, "forumer last update1 was too long ago")
			return
		}
		if time.Since(ForumerLastUpdated2) > time.Minute*60 {
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprintf(w, "forumer last update2 was too long ago")
			return
		}

		if time.Since(ViewerLastUpdated) > time.Minute*180 {
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprintf(w, "viewer last update was too long ago")
			return
		}

		if time.Since(ListenerLastUpdated) > time.Minute*180 {
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprintf(w, "listener last update was too long ago")
			return
		}

		fmt.Fprintf(w, "ok, %q", html.EscapeString(r.URL.Path))
	})

	err := http.ListenAndServe("0.0.0.0:8000", nil)
	logus.Log.CheckPanic(err, "unable to serve http server prometheuser")
}

var (
	ForumerLastUpdated  = time.Now()
	ForumerLastUpdated2 = time.Now()
	ViewerLastUpdated   = time.Now()
	ScrappyLastUpdated  = time.Now()
	ListenerLastUpdated = time.Now()
)
