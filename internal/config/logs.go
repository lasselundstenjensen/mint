package config

// Log files that mint appends to, relative to the directory it runs in
// (R-CLI-10). Tests log to their own file so they never mix with real runs.
const (
	LogFile     = "mint.log"
	TestLogFile = "mint.test.log"
)

// LogFiles are the log files mint init adds to the repository's .gitignore.
var LogFiles = []string{LogFile, TestLogFile}
