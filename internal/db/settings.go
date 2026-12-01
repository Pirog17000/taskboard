package db

import (
	"database/sql"
	"errors"
	"strings"
)

// Keys of the settings table.
const (
	SettingUserName = "userName"
	// DefaultUserName is the author of comments written in the web UI until the user sets a name.
	DefaultUserName = "Пользователь"
	// DefaultAgentName is the author of comments written through MCP unless the caller names one.
	DefaultAgentName = "Агент"
	maxUserNameLen   = 100
)

// ErrBadUserName means the name is blank or too long.
var ErrBadUserName = errors.New("user name must be 1 to 100 characters")

// GetSetting returns the value of a setting, or "" when it is not set.
func (s *Store) GetSetting(key string) (string, error) {
	var value string
	err := s.db.QueryRow("SELECT value FROM settings WHERE key = ?", key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return value, err
}

// SetSetting stores a value under key, replacing the old one.
func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(
		"INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value",
		key, value,
	)
	return err
}

// UserName returns the name of the user for comments, DefaultUserName when it was never set.
func (s *Store) UserName() (string, error) {
	name, err := s.GetSetting(SettingUserName)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(name) == "" {
		return DefaultUserName, nil
	}
	return name, nil
}

// SetUserName validates and stores the user's name for comments.
func (s *Store) SetUserName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > maxUserNameLen {
		return "", ErrBadUserName
	}
	return name, s.SetSetting(SettingUserName, name)
}
