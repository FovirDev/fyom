package app

// RunMode represents the application run mode.
type RunMode string

const (
	// RunModeServer is the primary server mode that listens for HTTP requests.
	RunModeServer RunMode = "server"
)

// RunOptions holds the configuration for running the application.
type RunOptions struct {
	Mode      RunMode
	DBPath    string // raw --db-path flag value; empty means "use koanf/env/default"
	LogLevel  string // raw --log-level flag value; empty means "use koanf/env/default"
	LogFormat string // raw --log-format flag value; empty means "use koanf/env/default"
}

// DefaultRunOptions returns the default run options for server mode.
func DefaultRunOptions() RunOptions {
	return RunOptions{
		Mode:      RunModeServer,
		DBPath:    "",
		LogLevel:  "",
		LogFormat: "",
	}
}

