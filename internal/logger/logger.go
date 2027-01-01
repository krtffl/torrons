package logger

import (
	"strings"
)

// Level represents the log level.
type Level string

const (
	// DebugLevel has verbose message
	DebugLevel Level = "debug"
	// InfoLevel is default log level
	InfoLevel Level = "info"
	// WarnLevel is for logging messages about possible issues
	WarnLevel Level = "warn"
	// TraceLevel is for finer-grained informational events than the Debug.
	TraceLevel Level = "trace"
	// ErrorLevel is for logging errors
	ErrorLevel Level = "error"
	// FatalLevel is for logging fatal messages. The system shutdown after logging the message.
	FatalLevel Level = "fatal"
)

var log Logger

func init() {
	defaultConf := Configuration{
		EnableConsole:     true,
		ConsoleJSONFormat: false,
		ConsoleLevel:      InfoLevel,
		EnableFile:        false,
	}
	// log = newZapLogger(defaultConf)
	log = newLogrusLogger(defaultConf)
}

// Logger is our contract for the logger
type Logger interface {
	Debugf(format string, args ...interface{})

	Infof(format string, args ...interface{})

	Warnf(format string, args ...interface{})

	Errorf(format string, args ...interface{})

	Fatalf(format string, args ...interface{})

	// Log writes one structured entry at level with the given fields, so
	// Loki can filter on them (route, status, request_id) instead of
	// parsing free text.
	Log(level Level, msg string, fields map[string]interface{})
}

// Configuration contains all parameters for the logger.
type Configuration struct {
	// Console
	EnableConsole     bool
	ConsoleJSONFormat bool
	ConsoleLevel      Level

	// Files
	EnableFile     bool
	FileJSONFormat bool
	FileLevel      Level
	FileLocation   string
}

// GetLevel returns the log level by string.
func GetLevel(l string) Level {
	switch strings.ToLower(l) {
	case "debug":
		return DebugLevel
	case "info":
		return InfoLevel
	case "warn":
		return WarnLevel
	case "error":
		return ErrorLevel
	case "trace":
		return TraceLevel
	case "fatal":
		return FatalLevel
	default:
		return InfoLevel
	}
}

// NewLogger returns an instance of logger
func NewLogger(config Configuration) {
	// log = newZapLogger(config)
	log = newLogrusLogger(config)
}

// Info logs a message at info level. The message includes any fields passed.
func Info(format string, args ...interface{}) {
	log.Infof(format, args...)
}

// Warn logs a message at warn level. The message includes any fields passed.
func Warn(format string, args ...interface{}) {
	log.Warnf(format, args...)
}

// Debug logs a message at debug level. The message includes any fields passed.
func Debug(format string, args ...interface{}) {
	log.Debugf(format, args...)
}

// Error logs a message at error level. The message includes any fields passed.
func Error(format string, args ...interface{}) {
	log.Errorf(format, args...)
}

// Fatal logs a message at fatal level. The message includes any fields passed.
func Fatal(format string, args ...interface{}) {
	log.Fatalf(format, args...)
}

// InfoFields logs msg at info level with structured fields.
func InfoFields(msg string, fields map[string]interface{}) { log.Log(InfoLevel, msg, fields) }

// WarnFields logs msg at warn level with structured fields.
func WarnFields(msg string, fields map[string]interface{}) { log.Log(WarnLevel, msg, fields) }

// ErrorFields logs msg at error level with structured fields.
func ErrorFields(msg string, fields map[string]interface{}) { log.Log(ErrorLevel, msg, fields) }
