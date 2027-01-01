package daemon

import (
	"context"

	"github.com/rs/zerolog"

	"github.com/gopteran/remora/pkg/logging"
)

// serverLogger adapts the daemon's zerolog-based logger to the
// logging.LoggerInterface that server.Manager expects. A nil inner logger
// discards everything.
type serverLogger struct {
	l *logging.Logger
}

func (s serverLogger) ev(e *zerolog.Event, msg string, fields []logging.Field) {
	for _, f := range fields {
		e = e.Interface(f.Key, f.Value)
	}
	e.Msg(msg)
}

func (s serverLogger) SetLevel(level string) {
	if s.l != nil {
		s.l.SetLevel(level)
	}
}

func (s serverLogger) Debug(msg string, f ...logging.Field) {
	if s.l != nil {
		s.ev(s.l.Debug(), msg, f)
	}
}
func (s serverLogger) Info(msg string, f ...logging.Field) {
	if s.l != nil {
		s.ev(s.l.Info(), msg, f)
	}
}
func (s serverLogger) Warn(msg string, f ...logging.Field) {
	if s.l != nil {
		s.ev(s.l.Warn(), msg, f)
	}
}
func (s serverLogger) Error(msg string, f ...logging.Field) {
	if s.l != nil {
		s.ev(s.l.Error(), msg, f)
	}
}

// Fatal logs at error level; the adapter never exits the process.
func (s serverLogger) Fatal(msg string, f ...logging.Field) { s.Error(msg, f...) }

func (s serverLogger) DebugContext(_ context.Context, msg string, f ...logging.Field) {
	s.Debug(msg, f...)
}
func (s serverLogger) InfoContext(_ context.Context, msg string, f ...logging.Field) {
	s.Info(msg, f...)
}
func (s serverLogger) WarnContext(_ context.Context, msg string, f ...logging.Field) {
	s.Warn(msg, f...)
}
func (s serverLogger) ErrorContext(_ context.Context, msg string, f ...logging.Field) {
	s.Error(msg, f...)
}

func (s serverLogger) WithContext(context.Context) logging.LoggerInterface { return s }
func (s serverLogger) WithFields(...logging.Field) logging.LoggerInterface { return s }
func (s serverLogger) Close() error                                        { return nil }

var _ logging.LoggerInterface = serverLogger{}
