// Package config loads and saves ~/.config/shrike-tui/config.toml (OS user
// config dir) and discovers the Renesas Go Configure Software Hub install.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

// Config is the user-level configuration.
type Config struct {
	GoConfigure GoConfigure       `toml:"goconfigure"`
	Tools       map[string]string `toml:"tools"` // name -> absolute path override
	Board       BoardConfig       `toml:"board"`
	Editor      string            `toml:"editor"`
	Schematic   SchematicConfig   `toml:"schematic"`
}

// GoConfigure holds paths into the proprietary Renesas toolchain. Any empty
// field is auto-discovered.
type GoConfigure struct {
	Root      string `toml:"root"` // .../bin/external (contains yosys/, verilator/, eda-placer/)
	Yosys     string `toml:"yosys"`
	Verilator string `toml:"verilator"`
	EDAPlacer string `toml:"eda_placer"`
}

// BoardConfig holds board defaults.
type BoardConfig struct {
	Default string `toml:"default"` // shrike-lite | shrike-fi | shrike-rp2350
	Port    string `toml:"port"`    // serial port override
	OTAURL  string `toml:"ota_url"` // Shrike-Fi OTA endpoint, e.g. http://192.168.4.1/upload
	Baud    int    `toml:"baud"`    // serial monitor baud
	Persist bool   `toml:"persist"` // write main.py so bitstream loads on power-up
}

// SchematicConfig holds schematic rendering preferences.
type SchematicConfig struct {
	Theme    string  `toml:"theme"`    // dark | light
	Zoom     float64 `toml:"zoom"`     // resvg --zoom
	Protocol string  `toml:"protocol"` // auto | kitty | iterm2 | sixel | chafa | none
}

// Default returns a config with sensible defaults.
func Default() Config {
	return Config{
		Tools:     map[string]string{},
		Board:     BoardConfig{Default: "shrike-lite", Baud: 115200},
		Schematic: SchematicConfig{Theme: "dark", Zoom: 2, Protocol: "auto"},
	}
}

// Dir returns the shrike-tui config directory. SHRIKE_CONFIG_DIR overrides.
func Dir() (string, error) {
	if d := os.Getenv("SHRIKE_CONFIG_DIR"); d != "" {
		return d, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "shrike-tui"), nil
}

// Path returns the config file path.
func Path() (string, error) {
	d, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "config.toml"), nil
}

// CacheDir returns the shrike-tui cache directory (schematics, firmware).
func CacheDir() (string, error) {
	if d := os.Getenv("SHRIKE_CACHE_DIR"); d != "" {
		return d, nil
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "shrike-tui"), nil
}

// Load reads the config at the default path; a missing file yields defaults.
func Load() (Config, error) {
	p, err := Path()
	if err != nil {
		return Default(), err
	}
	return LoadFile(p)
}

// LoadFile reads a config file; a missing file yields defaults.
func LoadFile(path string) (Config, error) {
	c := Default()
	_, err := toml.DecodeFile(path, &c)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return Default(), fmt.Errorf("parse %s: %w", path, err)
	}
	if c.Tools == nil {
		c.Tools = map[string]string{}
	}
	if c.Board.Baud == 0 {
		c.Board.Baud = 115200
	}
	if c.Schematic.Zoom == 0 {
		c.Schematic.Zoom = 2
	}
	if c.Schematic.Theme == "" {
		c.Schematic.Theme = "dark"
	}
	if c.Schematic.Protocol == "" {
		c.Schematic.Protocol = "auto"
	}
	return c, nil
}

// Save writes the config to the default path.
func (c Config) Save() error {
	p, err := Path()
	if err != nil {
		return err
	}
	return c.SaveFile(p)
}

// SaveFile writes the config atomically.
func (c Config) SaveFile(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if err := toml.NewEncoder(f).Encode(c); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Tool returns the override path for a tool, if any.
func (c Config) Tool(name string) string {
	if c.Tools == nil {
		return ""
	}
	return c.Tools[name]
}
