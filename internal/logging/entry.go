package logging

import "time"

type Entry struct {
	Timestamp time.Time `json:"timestamp"`
	Source    string    `json:"source"`
	Level     string    `json:"level"`
	Message   string    `json:"message"`
}

func (e Entry) IsError() bool {
	return e.Level == "error" || e.Level == "stderr"
}
