package crier

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Zhuym07/crier/internal/spool"
	"github.com/Zhuym07/crier/internal/ticket"
)

// DefaultQueueLimit is how many tickets may wait for an offline printer before
// the oldest are dropped.
const DefaultQueueLimit = 10

type Config struct {
	Printer string `json:"printer"`
	// Paper is the printable width in dots: 384 for 58 mm rolls, 576 for 80 mm.
	// Zero keeps the 58 mm default so existing settings files stay valid.
	Paper int `json:"paper,omitempty"`
	// Cutter and Beeper are pointers so an older settings file without them
	// keeps the previous behaviour: cut the ticket, do not beep.
	Cutter *bool `json:"cutter,omitempty"`
	Beeper *bool `json:"beeper,omitempty"`
	// WebPassword protects the browser interface served by crierd. The desktop
	// build ignores it; it exists so a LAN deployment is not wide open.
	WebPassword string `json:"webPassword,omitempty"`
	// QueueLimit caps how many tickets may wait for an offline printer. Zero
	// keeps the default; the oldest tickets beyond the cap are dropped.
	QueueLimit int            `json:"queueLimit,omitempty"`
	Email      EmailConfig    `json:"email"`
	AI         AIConfig       `json:"ai"`
	Telegram   TelegramConfig `json:"telegram"`
	SetupDone  bool           `json:"setupDone"`
	AutoStart  bool           `json:"autoStart"`
}

type EmailConfig struct {
	Address  string `json:"address"`
	Username string `json:"username"`
	Password string `json:"secret"`
	Mailbox  string `json:"mailbox"`
	Enabled  bool   `json:"enabled"`
}

type TelegramConfig struct {
	Enabled     bool   `json:"enabled"`
	Token       string `json:"token"`
	ProxyURL    string `json:"proxy_url"`
	AdminIDs    string `json:"adminIDs"`
	LogChannel  string `json:"logChannel"`
	TodoChannel string `json:"todoChannel"`
}

type AIConfig struct {
	URL     string `json:"url"`
	Key     string `json:"key"`
	Model   string `json:"model"`
	Enabled bool   `json:"enabled"`
}

type Entry struct {
	ID    string    `json:"id"`
	Title string    `json:"title"`
	State string    `json:"state"`
	Time  time.Time `json:"time"`
}

type queueItem struct {
	Entry
	Data          []byte `json:"data,omitempty"`
	SpoolID       uint32 `json:"spoolId,omitempty"`
	Printer       string `json:"printer,omitempty"`
	TelegramBot   string `json:"telegramBot,omitempty"`
	TelegramChat  int64  `json:"telegramChat,omitempty"`
	TodoText      string `json:"todoText,omitempty"`
	NotifiedState string `json:"notifiedState,omitempty"`
}

type queue struct {
	Cursors map[string]string `json:"cursors"`
	Items   []queueItem       `json:"items"`
}

type Service struct {
	dir       string
	mu        sync.Mutex
	check     sync.Mutex
	config    Config
	lastError string
	queue     queue
}

func Open() (*Service, error) {
	root, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(root, "Crier")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	s := &Service{dir: dir, config: Config{Email: EmailConfig{Mailbox: "INBOX"}, AI: AIConfig{URL: "https://api.deepseek.com/v1", Model: "deepseek-chat"}}, queue: queue{Cursors: make(map[string]string)}}
	if err := readJSON(filepath.Join(dir, "settings.json"), &s.config); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read settings: %w", err)
	}
	for _, secret := range []*string{&s.config.AI.Key, &s.config.Email.Password, &s.config.Telegram.Token, &s.config.Telegram.ProxyURL, &s.config.WebPassword} {
		if err := decrypt(secret); err != nil {
			return nil, fmt.Errorf("read credentials: %w", err)
		}
	}
	if err := readJSON(filepath.Join(dir, "queue.json"), &s.queue); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read print history: %w", err)
	}
	if s.queue.Cursors == nil {
		s.queue.Cursors = make(map[string]string)
	}
	return s, nil
}

func (s *Service) Config() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg := s.config
	if cfg.Paper == 0 {
		cfg.Paper = ticket.Paper58
	}
	if cfg.QueueLimit <= 0 {
		cfg.QueueLimit = DefaultQueueLimit
	}
	if cfg.Cutter == nil {
		enabled := true
		cfg.Cutter = &enabled
	}
	if cfg.Beeper == nil {
		enabled := false
		cfg.Beeper = &enabled
	}
	return cfg
}

// QueueLimitValue is the effective backlog cap, defaulting to ten tickets.
func (c Config) QueueLimitValue() int {
	if c.QueueLimit <= 0 {
		return DefaultQueueLimit
	}
	return c.QueueLimit
}

// CutterEnabled reports whether finished tickets should be cut.
func (c Config) CutterEnabled() bool { return c.Cutter == nil || *c.Cutter }

// BeeperEnabled reports whether the printer should beep after a ticket.
func (c Config) BeeperEnabled() bool { return c.Beeper != nil && *c.Beeper }

func (s *Service) Save(c Config) error {
	s.check.Lock()
	defer s.check.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	c.Printer = strings.TrimSpace(c.Printer)
	if c.Paper != 0 && c.Paper != ticket.Paper58 && c.Paper != ticket.Paper80 {
		return errors.New("纸张宽度只能是 58 mm 或 80 mm")
	}
	if c.QueueLimit != 0 && (c.QueueLimit < 1 || c.QueueLimit > 100) {
		return errors.New("排队上限只能是 1 到 100 张")
	}
	// Windows queue names cannot contain ':' or '/', so anything with one is
	// meant as a network address and must parse before it reaches the printer.
	if strings.ContainsAny(c.Printer, ":/") {
		if _, ok := spool.Target(c.Printer); !ok {
			return errors.New("网络打印机地址无效，请填 IP，例如 192.168.31.121")
		}
	}
	if c.SetupDone && c.Printer == "" {
		return errors.New("请选择打印机")
	}
	if c.Email.Enabled && (c.Email.Address == "" || c.Email.Username == "" || c.Email.Password == "") {
		return errors.New("请填写 IMAP 地址、账号和密码")
	}
	if c.Telegram.Enabled {
		if _, err := telegramPlugin(c.Telegram, ticket.PaperFor(c.Paper)); err != nil {
			return err
		}
	}
	if c.AI.Enabled {
		if err := validateAI(c.AI); err != nil {
			return err
		}
	}
	disk := c
	for _, secret := range []*string{&disk.AI.Key, &disk.Email.Password, &disk.Telegram.Token, &disk.Telegram.ProxyURL, &disk.WebPassword} {
		if err := encrypt(secret); err != nil {
			return err
		}
	}
	if err := setAutoStart(c.AutoStart); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(s.dir, "settings.json"), disk); err != nil {
		return errors.Join(err, setAutoStart(s.config.AutoStart))
	}
	s.config = c
	return nil
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

func writeJSON(path string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".crier-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return replaceFile(file.Name(), path)
}
