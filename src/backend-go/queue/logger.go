package queue

import (
	"fmt"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

// Logger sends Asynq's own log lines to zerolog, tagged with the process.
type Logger struct{ l zerolog.Logger }

func NewLogger(process string) Logger {
	return Logger{l: log.With().Str("component", "asynq").Str("process", process).Logger()}
}

func (l Logger) Debug(args ...any) { l.l.Debug().Msg(fmt.Sprint(args...)) }
func (l Logger) Info(args ...any)  { l.l.Info().Msg(fmt.Sprint(args...)) }
func (l Logger) Warn(args ...any)  { l.l.Warn().Msg(fmt.Sprint(args...)) }
func (l Logger) Error(args ...any) { l.l.Error().Msg(fmt.Sprint(args...)) }

// Fatal logs at error level and does not exit: a process stops through its
// own shutdown, never from inside Asynq.
func (l Logger) Fatal(args ...any) { l.l.Error().Bool("fatal", true).Msg(fmt.Sprint(args...)) }
