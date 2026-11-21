package main

import (
	"github.com/trkl-dev/twig/cmd"
	"log/slog"
	"os"
)

func main() {
	logFile, err := os.OpenFile("app.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		panic(err)
	}
	defer func() {
		err := logFile.Close()
		if err != nil {
			panic(err)
		}
	}()

	var level = slog.LevelInfo
	if os.Getenv("TWIG_DEBUG") == "1" {
		level = slog.LevelDebug
	}
	logger := slog.New(slog.NewTextHandler(logFile, &slog.HandlerOptions{
		Level: level,
		AddSource: true,
	}))
	slog.SetDefault(logger)

	cmd.Execute()
}
