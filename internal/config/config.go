package config

import (
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
	"github.com/spf13/viper"

	torrons "github.com/krtffl/torro"
	"github.com/krtffl/torro/internal/logger"
)

const (
	Common string = "common"
	JSON   string = "json"
)

// DefaultTrustedProxies is used when TrustedProxies is left unset. It trusts
// loopback and private/link-local ranges only, which is correct for a reverse
// proxy running on the same host or private network: forwarding headers
// (X-Forwarded-For / X-Real-IP) are honored from those peers and ignored from
// any public client, so a client cannot spoof its IP to defeat rate limiting.
var DefaultTrustedProxies = []string{
	"127.0.0.0/8",    // IPv4 loopback
	"::1/128",        // IPv6 loopback
	"10.0.0.0/8",     // RFC1918 private
	"172.16.0.0/12",  // RFC1918 private
	"192.168.0.0/16", // RFC1918 private
	"169.254.0.0/16", // IPv4 link-local
	"fc00::/7",       // IPv6 unique-local
	"fe80::/10",      // IPv6 link-local
}

type Logger struct {
	Format string `mapstructure:"format" yaml:"format"`
	Level  string `mapstructure:"level"  yaml:"level"`
	Path   string `mapstructure:"path"   yaml:"path"`
}
type Database struct {
	Host     string `mapstructure:"host"     yaml:"host"`
	Port     uint   `mapstructure:"port"     yaml:"port"`
	User     string `mapstructure:"user"     yaml:"user"`
	Password string `mapstructure:"password" yaml:"password"`
	Name     string `mapstructure:"name"     yaml:"name"`
	SSLMode  string `mapstructure:"ssl"      yaml:"ssl"`
}

type Config struct {
	// Port is the port the HTTP server will listen to
	Port uint `mapstructure:"port" yaml:"port"`

	// AdminToken gates the bracket admin endpoints (create/advance) behind
	// a bearer token. Empty by default, which fails closed: while unset,
	// the admin endpoints reject every request rather than allowing them
	// through.
	AdminToken string `mapstructure:"admin_token" yaml:"admin_token"`

	// IndexNowKey enables IndexNow support (Bing/Yandex/etc. instant
	// indexing; Bing's index feeds ChatGPT answers). When set, the server
	// exposes /{key}.txt for endpoint verification and pings
	// api.indexnow.org daily whenever the voting data actually changed.
	// Empty (the default) disables the feature entirely.
	IndexNowKey string `mapstructure:"indexnow_key" yaml:"indexnow_key"`

	// TrustedProxies is the set of CIDR ranges whose requests are allowed to
	// set the client IP via X-Forwarded-For / X-Real-IP. Requests from any
	// other peer have those headers ignored and are keyed by their real TCP
	// peer address, so a public client cannot spoof its IP to bypass the rate
	// limiter. When unset it defaults to loopback + private ranges
	// (DefaultTrustedProxies), which is correct for a reverse proxy on the same
	// host / private network. Override via the TRUSTED_PROXIES env var
	// (comma-separated CIDRs) to match a different topology; set it to a range
	// that excludes your clients to effectively trust no forwarding headers.
	TrustedProxies []string `mapstructure:"trusted_proxies" yaml:"trusted_proxies"`

	// MetricsPort is the private listener for Prometheus /metrics. It is a
	// separate port so the public router never exposes it; 0 disables it.
	MetricsPort uint `mapstructure:"metrics_port" yaml:"metrics_port"`

	// GameEnabled serves the 2.0 game's API under /api/game. Off by default:
	// while off, those routes don't exist and nothing is written to its tables.
	GameEnabled bool `mapstructure:"game_enabled" yaml:"game_enabled"`

	// Database contains the configuration to connect to the
	// database instance
	Database Database `mapstructure:"database" yaml:"database"`

	// Logger is the logger configuration
	Logger Logger `mapstructure:"logger" yaml:"logger"`
}

// Load loads custom config from specified file or creates a new default one.
// Environment variables take precedence over config file values.
func Load(v *viper.Viper, file string) *Config {
	// Try to load .env file (ignore error if not found)
	if err := godotenv.Load(); err != nil {
		log.Printf("[Config - Load] - No .env file found, using config file and environment variables")
	}

	v.SetConfigFile(file)

	if err := v.ReadInConfig(); err != nil {
		log.Printf(
			"[Config - Load] "+
				"- Couldn't load custom config file. %v. Creating default config...",
			err,
		)

		if err := os.MkdirAll(filepath.Dir(file), 0750); err != nil {
			logger.Fatal("[Config - Load] "+
				"- Couldn't create default config dir. %v", err)
		}

		f, err := os.Create(file)
		if err != nil {
			logger.Fatal("[Config - Load] "+
				"- Couldn't create default cofig file. %v", err)
		}

		defer f.Close()
		if _, err := f.Write(torrons.DefaultConfig); err != nil {
			logger.Fatal("[Config - Load] "+
				"- Couldn't load default config file. %v", err)
		}
	}

	config := &Config{}
	if err := v.Unmarshal(&config); err != nil {
		logger.Fatal("[Config - Load] "+
			"- Couldn't unmarshall config file. %v", err)
	}

	// Override config with environment variables if they exist
	overrideWithEnvVars(config)

	// Default the trusted-proxy set to loopback + private ranges when unset, so
	// the real-IP extraction is safe out of the box behind a same-host/private
	// reverse proxy. Set TRUSTED_PROXIES explicitly to match a different
	// topology.
	if len(config.TrustedProxies) == 0 {
		config.TrustedProxies = DefaultTrustedProxies
	}

	if config.Logger.Format != Common &&
		config.Logger.Format != JSON {
		config.Logger.Format = Common
	}

	initializeLogger(config.Logger)
	return config
}

// overrideWithEnvVars overrides configuration with environment variables
// Environment variables take precedence over config file values
func overrideWithEnvVars(config *Config) {
	// Server configuration
	if port := os.Getenv("PORT"); port != "" {
		if p, err := strconv.ParseUint(port, 10, 32); err == nil {
			config.Port = uint(p)
		}
	}
	if token := secretEnv("ADMIN_TOKEN"); token != "" {
		config.AdminToken = token
	}
	if mp := os.Getenv("METRICS_PORT"); mp != "" {
		if v, err := strconv.ParseUint(mp, 10, 16); err == nil {
			config.MetricsPort = uint(v)
		} else {
			log.Printf("[Config - Load] - Ignoring invalid METRICS_PORT %q: %v", mp, err)
		}
	}
	if on := os.Getenv("GAME_ENABLED"); on != "" {
		if v, err := strconv.ParseBool(on); err == nil {
			config.GameEnabled = v
		} else {
			log.Printf("[Config - Load] - Ignoring invalid GAME_ENABLED %q: %v", on, err)
		}
	}
	if key := secretEnv("INDEXNOW_KEY"); key != "" {
		config.IndexNowKey = key
	}
	if proxies := os.Getenv("TRUSTED_PROXIES"); proxies != "" {
		var list []string
		for _, p := range strings.Split(proxies, ",") {
			if p = strings.TrimSpace(p); p != "" {
				list = append(list, p)
			}
		}
		config.TrustedProxies = list
	}

	// Database configuration
	if host := os.Getenv("DB_HOST"); host != "" {
		config.Database.Host = host
	}
	if port := os.Getenv("DB_PORT"); port != "" {
		if p, err := strconv.ParseUint(port, 10, 32); err == nil {
			config.Database.Port = uint(p)
		}
	}
	if user := os.Getenv("DB_USER"); user != "" {
		config.Database.User = user
	}
	if password := secretEnv("DB_PASSWORD"); password != "" {
		config.Database.Password = password
	}
	if dbName := os.Getenv("DB_NAME"); dbName != "" {
		config.Database.Name = dbName
	}
	if sslMode := os.Getenv("DB_SSL_MODE"); sslMode != "" {
		config.Database.SSLMode = sslMode
	}

	// Logger configuration
	if format := os.Getenv("LOGGER_FORMAT"); format != "" {
		config.Logger.Format = format
	}
	if level := os.Getenv("LOGGER_LEVEL"); level != "" {
		config.Logger.Level = level
	}
	if path := os.Getenv("LOGGER_PATH"); path != "" {
		config.Logger.Path = path
	}
}

// secretEnv reads a secret from <key>_FILE if set (Docker/Swarm secrets
// convention: value lives in a mounted file, never in the process
// environment), falling back to the plain <key> env var otherwise.
func secretEnv(key string) string {
	if path := os.Getenv(key + "_FILE"); path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			log.Printf("[Config - Load] - Could not read %s_FILE at %q: %v", key, path, err)
			return ""
		}
		return strings.TrimSpace(string(data))
	}
	return os.Getenv(key)
}

func initializeLogger(cfg Logger) {
	logConfg := logger.Configuration{
		EnableConsole: true,
		ConsoleLevel:  logger.GetLevel(cfg.Level),
		FileLevel:     logger.GetLevel(cfg.Level),
		EnableFile:    len(cfg.Path) > 0,
		FileLocation:  cfg.Path,
	}

	if cfg.Format == JSON {
		logConfg.ConsoleJSONFormat = true
		logConfg.FileJSONFormat = true
	}

	logger.NewLogger(logConfg)
}
